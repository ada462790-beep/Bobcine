// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

// Ein Auftrag: laden, kodieren, hochladen, fertig melden.
//
// Neben dem Ablauf läuft ein Wächter: Er meldet alle PulsSek den
// Fortschritt (und verlängert so die Lease), bricht ab, wenn der Server
// „nicht weiter" sagt, und hält an, sobald ein Pausen-Grund eintritt oder
// der Helfer beendet wird. Abgebrochen wird über den Kontext des Auftrags
// — ffmpeg und laufende Übertragungen enden damit sofort; der Grund steht
// in context.Cause.
//
// Netz und Lease: Scheitert ein Puls am Netz (keine Verbindung, Zeitlimit,
// 5xx), rechnet der Helfer einfach weiter — meist ist das Netz beim
// nächsten Puls wieder da und die Lease (LeaseSek) noch nicht verfallen.
// Ist sie doch verfallen, hat der Server den Auftrag inzwischen wieder
// freigegeben und antwortet 409: Dann ist die Arbeit verloren und der
// Helfer hört auf — gewollt, denn der Auftrag kann schon bei einem anderen
// Helfer liegen. Nur 409/404 (gehört nicht mehr uns), Weiter=false und 401
// brechen ab.
//
// Während „fertig" pulst der Helfer nicht mehr: Der Server rechnet dann
// die Prüfsumme über die ganze Datei, prüft und tauscht aus — das kann
// länger dauern als ein Pulsabstand, und ein 409 in dieser Zeit hiesse
// nur, dass der Auftrag gerade abgeschlossen wird.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
)

// Gründe für den Abbruch eines Auftrags (context.Cause).
var (
	errBeendet     = errors.New("Helfer beendet")
	errAbgebrochen = errors.New("auftrag vom server abgebrochen")
	errZuGross     = errors.New("ergebnis zu gross")
	errKeinPlatz   = errors.New("platte voll")
)

// Grenzen gegen einen kaputten (oder bösartigen) Server, der sonst die
// Platte des Helfers füllen könnte.
const (
	// maxQuelleBytes: grösser ist kein Film (auch kein UHD-Remux).
	maxQuelleBytes = 1 << 40
	// ergebnisFaktor: das Ergebnis darf höchstens so viel mal grösser
	// werden als die Quelle — dieselbe Grenze wie beim Server (Bauplan,
	// „Gesamtgrösse höchstens Quelle × 3").
	ergebnisFaktor = 3
	// minFreiKodieren: fällt der freie Platz beim Kodieren darunter, hört
	// der Helfer auf, bevor die Platte ganz voll ist.
	minFreiKodieren = 256 << 20
)

// platzVorher: so viel Platz braucht ein Auftrag vor dem Laden — Quelle
// plus geschätztes Ergebnis (60 %) plus 10 % Rand, wie der Server rechnet.
// platzKodieren: so viel braucht es nach dem Laden noch. QuelleBytes ist
// vorher auf maxQuelleBytes begrenzt, die Rechnung kann nicht überlaufen.
func platzVorher(q int64) int64   { return q * 176 / 100 }
func platzKodieren(q int64) int64 { return q * 66 / 100 }

// pauseFehler: ein Pausen-Grund hat den Auftrag angehalten.
type pauseFehler struct{ grund string }

func (p *pauseFehler) Error() string { return "Helfer pausiert" }

// auftragFehler: der Auftrag ist hier gescheitert; geht so an den Server.
type auftragFehler struct {
	text         string
	protokoll    string
	wiederholbar bool
}

func (f *auftragFehler) Error() string { return f.text }

// Anteile der Schritte am ganzen Auftrag (für Puls und Anzeige).
const (
	anteilLaden    = 0.05
	anteilKodieren = 0.85
)

// lauf: ein Auftrag in Arbeit.
type lauf struct {
	h *Helfer
	a *helferapi.Auftrag
	w kodieren.Werkzeuge

	mu        sync.Mutex
	schritt   string
	anteil    float64
	restSek   int
	verfahren string
	sekunden  int // reine Kodierzeit
}

func (l *lauf) setzen(schritt string, anteil float64, rest int) {
	l.mu.Lock()
	l.schritt, l.anteil, l.restSek = schritt, anteil, rest
	v := l.verfahren
	l.mu.Unlock()
	l.h.stand.aendern(func(s *Stand) {
		s.Zustand, s.Grund = ZustandArbeitet, ""
		s.Auftrag = &StandAuftrag{ID: l.a.ID, Titel: l.a.Titel, Schritt: schritt, Anteil: runden(anteil), RestSek: rest, Verfahren: v}
	})
}

func runden(f float64) float64 { return float64(int(f*1000+0.5)) / 1000 }

func (l *lauf) schrittJetzt() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.schritt
}

func (l *lauf) puls() helferapi.PulsAnfrage {
	l.mu.Lock()
	defer l.mu.Unlock()
	return helferapi.PulsAnfrage{Schritt: l.schritt, Anteil: runden(l.anteil), RestSek: l.restSek, Verfahren: l.verfahren}
}

// sicherName: die Auftragskennung als Ordnername (nie ein Pfad vom
// Server).
var unsicher = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func sicherName(id string) string {
	s := unsicher.ReplaceAllString(id, "_")
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" || s == "_" {
		s = "auftrag"
	}
	return s
}

// sichereEndung: „.avi" bleibt, alles Seltsame wird „.bin".
var endungMuster = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

func sichereEndung(e string) string {
	e = strings.ToLower(strings.TrimSpace(e))
	if !strings.HasPrefix(e, ".") {
		e = "." + e
	}
	if endungMuster.MatchString(e) {
		return e
	}
	return ".bin"
}

// bearbeiten führt einen Auftrag aus und meldet das Ergebnis. Nur
// ErrEntkoppelt geht an die Hauptschleife zurück; alles andere ist mit
// dem Server geklärt (Fertig, Fehler) oder kommt über die Lease zurück.
func (h *Helfer) bearbeiten(ctx context.Context, a *helferapi.Auftrag) error {
	k := h.konfigJetzt()
	l := &lauf{h: h, a: a, w: Werkzeuge(k)}
	h.log.Printf("Auftrag %s: %s → %s", a.ID, bildCodec(a), a.Ziel)
	dir := h.auftragOrdner(a.ID)
	_ = auftragOrdnerLoeschen(dir)
	defer func() {
		if err := auftragOrdnerLoeschen(dir); err != nil {
			h.log.Printf("Auftrag %s: Arbeitsdateien bleiben liegen (%v)", a.ID, err)
		}
	}()
	l.setzen("laden", 0, 0)

	// Eigener Kontext: Er endet nicht mit ctx, damit nach dem Beenden noch
	// „Fehler" an den Server gehen kann. Der Wächter verbindet beide.
	jctx, abbrechen := context.WithCancelCause(context.Background())
	defer abbrechen(nil)
	var wg sync.WaitGroup
	wg.Go(func() { h.waechter(ctx, jctx, abbrechen, l) })

	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		err = l.ablauf(jctx, dir)
	}
	ursache := context.Cause(jctx)
	abbrechen(nil)
	wg.Wait()
	l.mu.Lock()
	beimFertig := l.schritt == "fertig"
	l.mu.Unlock()

	if ursache != nil {
		err = ursache
	}
	c := h.clientJetzt()
	melden := func(f helferapi.FehlerAnfrage) {
		// Kurz: Beim Herunterfahren lässt Windows nur ein paar Sekunden.
		mctx, ab := context.WithTimeout(context.Background(), 3*time.Second)
		defer ab()
		if e := c.Fehler(mctx, a.ID, f); e != nil && statusVon(e) != http.StatusConflict {
			h.log.Printf("Auftrag %s: Rückgabe an den Server ging nicht (%v) — er kommt nach der Lease von selbst zurück", a.ID, e)
		}
	}
	var pf *pauseFehler
	var af *auftragFehler
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errBeendet) && beimFertig:
		// Das Ergebnis ist schon gemeldet; der Server tauscht vielleicht
		// gerade aus. Nichts zurückgeben — er klärt es selbst (Lease).
		h.log.Printf("Auftrag %s: beendet, während der Server das Ergebnis prüfte", a.ID)
	case errors.Is(err, errBeendet):
		h.log.Printf("Auftrag %s: zurückgegeben (Helfer beendet)", a.ID)
		melden(helferapi.FehlerAnfrage{Text: "Helfer beendet", Wiederholbar: true})
	case errors.As(err, &pf):
		h.log.Printf("Auftrag %s: zurückgegeben (Pause: %s)", a.ID, pf.grund)
		melden(helferapi.FehlerAnfrage{Text: "Helfer pausiert", Wiederholbar: true})
		h.zustand(ZustandPausiert, pf.grund)
	case errors.Is(err, errAbgebrochen), statusVon(err) == http.StatusConflict, statusVon(err) == http.StatusNotFound,
		statusVon(err) == http.StatusGone:
		h.log.Printf("Auftrag %s: vom Server abgebrochen", a.ID)
	case errors.Is(err, ErrEntkoppelt), statusVon(err) == http.StatusUnauthorized:
		return ErrEntkoppelt
	case errors.As(err, &af):
		h.log.Printf("Auftrag %s: %s", a.ID, af.text)
		jetzt := h.jetzt()
		h.stand.aendern(func(s *Stand) {
			s.Fehler = af.text
			s.Zuletzt = &StandZuletzt{Titel: a.Titel, Zeit: jetzt.Unix(), Fehler: af.text}
		})
		melden(helferapi.FehlerAnfrage{Text: af.text, Protokoll: af.protokoll, Wiederholbar: af.wiederholbar})
	default:
		h.log.Printf("Auftrag %s: %v", a.ID, err)
		h.stand.aendern(func(s *Stand) { s.Fehler = kurz(err.Error()) })
		melden(helferapi.FehlerAnfrage{Text: kurz(kodieren.Bereinigen(err.Error(), dir)), Wiederholbar: true})
	}
	return nil
}

func bildCodec(a *helferapi.Auftrag) string {
	for _, s := range a.Spuren {
		if s.Art == "video" {
			return s.Codec
		}
	}
	return "?"
}

// waechter: Puls, Pausen, Beenden — siehe oben.
func (h *Helfer) waechter(ctx, jctx context.Context, abbrechen context.CancelCauseFunc, l *lauf) {
	puls := time.NewTicker(h.takt.puls)
	defer puls.Stop()
	pause := time.NewTicker(h.takt.pause)
	defer pause.Stop()
	netzFehler := 0
	pruefen := func() bool {
		g := h.pauseGrund(h.konfigJetzt())
		if g == "" {
			return false
		}
		l.mu.Lock()
		schritt := l.schritt
		l.mu.Unlock()
		if schritt == "hochladen" || schritt == "fertig" {
			// Das Rechnen ist vorbei, Hochladen belastet den PC kaum —
			// fertig machen statt die Arbeit wegzuwerfen. Die Pause
			// beginnt danach.
			return false
		}
		abbrechen(&pauseFehler{grund: g})
		return true
	}
	for {
		select {
		case <-jctx.Done():
			return
		case <-ctx.Done():
			abbrechen(errBeendet)
			return
		case <-h.geaendert:
			if pruefen() {
				return
			}
		case <-pause.C:
			if pruefen() {
				return
			}
		case <-puls.C:
			if l.schrittJetzt() == "fertig" {
				continue // siehe oben: der Server schliesst gerade ab
			}
			pctx, ab := context.WithTimeout(jctx, 20*time.Second)
			ant, err := h.clientJetzt().Puls(pctx, l.a.ID, l.puls())
			ab()
			switch {
			case jctx.Err() != nil:
				return
			case l.schrittJetzt() == "fertig":
				// Die Antwort kam, als Fertig schon unterwegs war: nicht
				// mehr massgebend.
				continue
			case err == nil:
				netzFehler = 0
				if !ant.Weiter {
					abbrechen(errAbgebrochen)
					return
				}
			case statusVon(err) == http.StatusConflict, statusVon(err) == http.StatusNotFound:
				abbrechen(errAbgebrochen)
				return
			case statusVon(err) == http.StatusUnauthorized:
				abbrechen(ErrEntkoppelt)
				return
			default:
				// Netz weg, Server startet neu (5xx), Zeitlimit:
				// weiterrechnen. Kommt es rechtzeitig zurück, verlängert
				// der nächste Puls die Lease.
				netzFehler++
				if netzFehler == 1 || netzFehler%10 == 0 {
					h.log.Printf("Auftrag %s: Puls ging nicht (%v) — rechne weiter", l.a.ID, err)
				}
			}
		}
	}
}

// ablauf: die vier Schritte.
func (l *lauf) ablauf(ctx context.Context, dir string) error {
	a, h := l.a, l.h
	if a.Ziel != helferapi.CodecHEVC && a.Ziel != helferapi.CodecH264 {
		return &auftragFehler{text: "Ziel-Codec „" + a.Ziel + "“ kennt dieser Helfer nicht"}
	}
	if err := spurplanPruefen(a); err != nil {
		return err
	}
	bildIndex := -1
	for _, s := range a.Spuren {
		if s.Art == "video" {
			bildIndex = s.Index
			break
		}
	}
	if bildIndex < 0 {
		return &auftragFehler{text: "Der Spurplan hat keine Bildspur"}
	}
	alle := h.kodiererJetzt()
	k, ok := kodieren.Waehlen(alle, h.konfigJetzt().Verfahren, a.Ziel)
	if !ok {
		k, ok = kodieren.Waehlen(alle, "auto", a.Ziel)
	}
	if !ok {
		return &auftragFehler{text: "Kein Kodierer für " + strings.ToUpper(a.Ziel) + " auf diesem Helfer"}
	}
	l.mu.Lock()
	l.verfahren = k.Verfahren
	l.mu.Unlock()
	if a.QuelleBytes <= 0 || a.QuelleBytes > maxQuelleBytes {
		return &auftragFehler{text: fmt.Sprintf("Der Server nennt keine brauchbare Grösse der Quelle (%d Bytes)", a.QuelleBytes)}
	}
	if frei := h.freiBytes(); frei >= 0 && frei < platzVorher(a.QuelleBytes) {
		return &auftragFehler{text: "Zu wenig Platz auf dem Helfer", wiederholbar: true}
	}

	// 1. Laden.
	quelle := filepath.Join(dir, "quelle"+sichereEndung(a.Endung))
	l.setzen("laden", 0, 0)
	if err := l.laden(ctx, quelle); err != nil {
		return err
	}

	// 2. Kodieren. Der Platz kann beim Laden knapp geworden sein (andere
	// Programme schreiben auch).
	if frei := h.freiBytes(); frei >= 0 && frei < platzKodieren(a.QuelleBytes) {
		return &auftragFehler{text: "Zu wenig Platz auf dem Helfer", wiederholbar: true}
	}
	l.setzen("kodieren", anteilLaden, 0)
	bild, err := kodieren.BildLesen(ctx, l.w, quelle, bildIndex)
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return &auftragFehler{text: "Die Quelle ist nicht lesbar", protokoll: kodieren.Bereinigen(err.Error(), quelle)}
	}
	ziel := filepath.Join(dir, "ergebnis.mkv")
	e := kodieren.Einstellung{Quelle: quelle, Ziel: ziel, Spuren: a.Spuren, Bild: bild, Codec: a.Ziel,
		Qualitaet: a.Qualitaet, Kodierer: k}
	start := time.Now()
	melden := func(anteil float64, rest int) {
		l.setzen("kodieren", anteilLaden+anteil*anteilKodieren, rest)
	}
	grenze := l.ergebnisGrenze()
	err = l.kodierenBegrenzt(ctx, e, grenze, melden)
	var g *kodieren.Gescheitert
	if errors.As(err, &g) && k.Verfahren != helferapi.VerfahrenSoftware {
		// Die Hardware kann diese Datei nicht (Grösse, Profil, Treiber):
		// dann eben der Prozessor.
		if sw, ok := kodieren.Waehlen(alle, helferapi.VerfahrenSoftware, a.Ziel); ok {
			h.log.Printf("Auftrag %s: %s gescheitert, weiter mit Software", a.ID, k.Verfahren)
			l.mu.Lock()
			l.verfahren = sw.Verfahren
			l.mu.Unlock()
			e.Kodierer = sw
			start = time.Now()
			l.setzen("kodieren", anteilLaden, 0)
			err = l.kodierenBegrenzt(ctx, e, grenze, melden)
		}
	}
	switch {
	case errors.Is(err, errZuGross):
		return &auftragFehler{text: fmt.Sprintf("Das Ergebnis würde grösser als %d× die Quelle", ergebnisFaktor)}
	case errors.Is(err, errKeinPlatz):
		return &auftragFehler{text: "Die Platte des Helfers ist beim Kodieren voll geworden", wiederholbar: true}
	}
	if errors.As(err, &g) {
		return &auftragFehler{text: "Kodieren mit " + g.Verfahren + " gescheitert", protokoll: g.Protokoll}
	}
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return err
	}
	l.mu.Lock()
	l.sekunden = int(time.Since(start).Seconds() + 0.5)
	l.mu.Unlock()
	// Selbst prüfen, bevor hochgeladen wird: Was der Server ohnehin
	// ablehnen würde, muss nicht erst übers Netz.
	// Mit der Quelle: eine Tonspur, die schon im Original kürzer ist (alte
	// AVI), ist kein Fehler.
	if err := kodieren.PruefenMitQuelle(ctx, l.w, a.Spuren, a.Ziel, a.DauerMS, quelle, ziel); err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return &auftragFehler{text: "Das Ergebnis besteht die Prüfung nicht: " + kodieren.Bereinigen(err.Error(), ziel)}
	}

	// 3. Hochladen.
	l.setzen("hochladen", anteilLaden+anteilKodieren, 0)
	summe, groesse, err := pruefsumme(ziel)
	if err != nil {
		return err
	}
	if groesse > grenze {
		return &auftragFehler{text: fmt.Sprintf("Das Ergebnis ist grösser als %d× die Quelle", ergebnisFaktor)}
	}
	if err := l.hochladen(ctx, ziel, groesse); err != nil {
		return err
	}

	// 4. Fertig. Ab hier kein Puls mehr (siehe oben); Client.Fertig wartet
	// bis zu fertigZeit auf die Antwort.
	l.setzen("fertig", 1, 0)
	l.mu.Lock()
	f := helferapi.FertigAnfrage{Bytes: groesse, SHA256: summe, Verfahren: l.verfahren, Sekunden: l.sekunden}
	l.mu.Unlock()
	for versuch := 1; ; versuch++ {
		ant, err := h.clientJetzt().Fertig(ctx, a.ID, f)
		if err == nil {
			jetzt := h.jetzt()
			if ant.Ergebnis == "fertig" {
				h.log.Printf("Auftrag %s: fertig (%s, %d s)", a.ID, f.Verfahren, f.Sekunden)
				h.stand.aendern(func(s *Stand) {
					s.Fehler = ""
					s.Zuletzt = &StandZuletzt{Titel: a.Titel, Zeit: jetzt.Unix(), Ok: true}
					s.fertigZaehlen(jetzt)
				})
			} else {
				h.log.Printf("Auftrag %s: der Server lehnt das Ergebnis ab: %s", a.ID, ant.Fehler)
				h.stand.aendern(func(s *Stand) {
					s.Fehler = kurz(ant.Fehler)
					s.Zuletzt = &StandZuletzt{Titel: a.Titel, Zeit: jetzt.Unix(), Fehler: kurz(ant.Fehler)}
				})
			}
			return nil
		}
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if versuch > 1 && statusVon(err) == http.StatusConflict {
			// Der erste Versuch kam an, nur die Antwort nicht (Netz): Der
			// Server hat den Auftrag schon abgeschlossen.
			h.log.Printf("Auftrag %s: der Server hat das Ergebnis schon übernommen", a.ID)
			return nil
		}
		if !voruebergehend(err) || versuch >= 6 {
			return err
		}
		schlafen(ctx, h.abstand(versuch))
	}
}

// ergebnisGrenze: so gross darf das Ergebnis höchstens werden.
func (l *lauf) ergebnisGrenze() int64 {
	if l.h.takt.ergebnisMax > 0 {
		return l.h.takt.ergebnisMax
	}
	return l.a.QuelleBytes * ergebnisFaktor
}

// kodierenBegrenzt: kodieren.Ausfuehren, aber ffmpeg endet, sobald das
// Ergebnis die Grenze überschreitet oder die Platte fast voll ist —
// beides kann nur ein kaputter Auftrag oder ein volles Laufwerk sein.
func (l *lauf) kodierenBegrenzt(ctx context.Context, e kodieren.Einstellung, grenze int64, melden kodieren.Fortschritt) error {
	kctx, ab := context.WithCancelCause(ctx)
	defer ab(nil)
	fertig := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		t := time.NewTicker(max(l.h.takt.groesse, time.Millisecond))
		defer t.Stop()
		for {
			select {
			case <-fertig:
				return
			case <-t.C:
			}
			if dateiGroesse(e.Ziel) > grenze {
				ab(errZuGross)
				return
			}
			if frei := l.h.freiBytes(); frei >= 0 && frei < minFreiKodieren {
				ab(errKeinPlatz)
				return
			}
		}
	})
	err := kodieren.Ausfuehren(kctx, l.w, e, l.a.DauerMS, melden)
	close(fertig)
	wg.Wait()
	if c := context.Cause(kctx); ctx.Err() == nil && (errors.Is(c, errZuGross) || errors.Is(c, errKeinPlatz)) {
		_ = os.Remove(e.Ziel)
		return c
	}
	return err
}

func pruefsumme(pfad string) (string, int64, error) {
	f, err := os.Open(pfad)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	s := sha256.New()
	n, err := io.Copy(s, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(s.Sum(nil)), n, nil
}

// laden holt die Quelle — fortsetzbar über Range, bis sie vollständig
// ist oder es zu oft scheitert.
func (l *lauf) laden(ctx context.Context, pfad string) error {
	a := l.a
	for versuch := 0; ; {
		hat := dateiGroesse(pfad)
		if hat == a.QuelleBytes {
			return nil
		}
		if hat > a.QuelleBytes {
			if err := os.Truncate(pfad, 0); err != nil {
				return err
			}
			hat = 0
		}
		fertig, err := l.ladenVersuch(ctx, pfad, hat)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err == nil && fertig {
			if dateiGroesse(pfad) == a.QuelleBytes {
				return nil
			}
		}
		if c := statusVon(err); c != 0 && !voruebergehend(err) && c != http.StatusRequestedRangeNotSatisfiable {
			return err // 401, 409, 404 …
		}
		if dateiGroesse(pfad) > hat {
			// Es ging voran: Nur Versuche ohne Fortschritt zählen. Sonst gäbe
			// der Helfer einen grossen Film an einem wackligen WLAN nach
			// insgesamt acht Abrissen auf, egal wie viel schon da war.
			versuch = 0
		}
		versuch++
		if versuch > 8 {
			if err == nil {
				err = errors.New("unvollständig")
			}
			return &auftragFehler{text: "Die Quelle liess sich nicht laden: " + kurz(err.Error()), wiederholbar: true}
		}
		if err != nil {
			l.h.log.Printf("Auftrag %s: Laden unterbrochen (%v), setze fort", a.ID, err)
		}
		schlafen(ctx, l.h.abstand(versuch))
	}
}

// ladenVersuch: ein GET ab Byte hat. fertig = der Server hat bis zum Ende
// geliefert.
func (l *lauf) ladenVersuch(ctx context.Context, pfad string, hat int64) (fertig bool, err error) {
	a := l.a
	ctx, weiter, ende := beiStille(ctx, stilleLaden)
	defer func() { err = ende(err) }()
	resp, err := l.h.clientJetzt().Quelle(ctx, a.ID, hat)
	if err != nil {
		if statusVon(err) == http.StatusRequestedRangeNotSatisfiable {
			// Der Server hat weniger, als wir zu haben glauben: von vorn.
			_ = os.Truncate(pfad, 0)
		}
		return false, err
	}
	defer leeren(resp.Body)
	flags := os.O_WRONLY | os.O_CREATE
	switch resp.StatusCode {
	case http.StatusPartialContent:
		if start, ok := rangeStart(resp.Header.Get("Content-Range")); !ok || start != hat {
			_ = os.Truncate(pfad, 0)
			return false, fmt.Errorf("unerwarteter bereich %q", resp.Header.Get("Content-Range"))
		}
		flags |= os.O_APPEND
	default: // 200: alles von vorn
		flags |= os.O_TRUNC
		hat = 0
	}
	gesamt := a.QuelleBytes
	if resp.ContentLength > gesamt-hat {
		_ = os.Truncate(pfad, 0)
		return false, errors.New("der server liefert mehr als angekündigt")
	}
	f, err := os.OpenFile(pfad, flags, 0o600)
	if err != nil {
		return false, err
	}
	// Nie mehr schreiben als angekündigt; ob noch mehr käme, zeigt ein
	// Byte Vorschau danach.
	r := io.LimitReader(resp.Body, gesamt-hat)
	puffer := make([]byte, 256<<10)
	geladen := hat
	letzte := time.Now()
	for {
		n, rerr := r.Read(puffer)
		if n > 0 {
			weiter()
			if _, werr := f.Write(puffer[:n]); werr != nil {
				f.Close()
				return false, werr
			}
			geladen += int64(n)
			if time.Since(letzte) > 500*time.Millisecond {
				l.setzen("laden", anteilLaden*float64(geladen)/float64(gesamt), 0)
				letzte = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return false, rerr
		}
	}
	if err := f.Close(); err != nil {
		return false, err
	}
	if n, _ := resp.Body.Read(make([]byte, 1)); n > 0 {
		_ = os.Truncate(pfad, 0)
		return false, errors.New("der server liefert mehr als angekündigt")
	}
	if resp.ContentLength >= 0 && geladen-hat < resp.ContentLength {
		return false, io.ErrUnexpectedEOF
	}
	return true, nil
}

// rangeStart: „bytes 100-999/1000" → 100.
func rangeStart(s string) (int64, bool) {
	s, ok := strings.CutPrefix(strings.TrimSpace(s), "bytes ")
	if !ok {
		return 0, false
	}
	von, _, ok := strings.Cut(s, "-")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(von), 10, 64)
	return n, err == nil
}

func dateiGroesse(pfad string) int64 {
	info, err := os.Stat(pfad)
	if err != nil {
		return 0
	}
	return info.Size()
}

// hochladen schickt das Ergebnis in Stücken. Bei 409 (der Server hat einen
// anderen Stand) und nach Netzfehlern fragt er mit GET nach, wie viel
// angekommen ist, und macht dort weiter.
func (l *lauf) hochladen(ctx context.Context, pfad string, gesamt int64) error {
	a, h := l.a, l.h
	f, err := os.Open(pfad)
	if err != nil {
		return err
	}
	defer f.Close()
	var ab int64
	fehlschlaege := 0
	for ab < gesamt {
		n := min(h.takt.stueck, gesamt-ab)
		st, err := h.clientJetzt().ErgebnisSenden(ctx, a.ID, io.NewSectionReader(f, ab, n), ab, n, gesamt)
		if err == nil {
			if st.Empfangen < 0 || st.Empfangen > gesamt {
				return &auftragFehler{text: fmt.Sprintf("Der Server meldet %d von %d Bytes", st.Empfangen, gesamt), wiederholbar: true}
			}
			if st.Empfangen <= ab {
				fehlschlaege++ // kein Fortschritt
			} else {
				fehlschlaege = 0
			}
			ab = st.Empfangen
			l.setzen("hochladen", anteilLaden+anteilKodieren+(1-anteilLaden-anteilKodieren)*float64(ab)/float64(gesamt), 0)
			if fehlschlaege > 10 {
				return &auftragFehler{text: "Das Hochladen kommt nicht voran", wiederholbar: true}
			}
			continue
		}
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		code := statusVon(err)
		if code != http.StatusConflict && !voruebergehend(err) {
			if code == http.StatusUnauthorized || code == http.StatusNotFound || code == http.StatusGone {
				return err
			}
			return &auftragFehler{text: "Der Server nimmt das Ergebnis nicht an: " + kurz(err.Error()), wiederholbar: true}
		}
		fehlschlaege++
		if fehlschlaege > 10 {
			return &auftragFehler{text: "Das Hochladen scheitert immer wieder: " + kurz(err.Error()), wiederholbar: true}
		}
		if code != http.StatusConflict {
			h.log.Printf("Auftrag %s: Hochladen unterbrochen (%v), setze fort", a.ID, err)
			schlafen(ctx, h.abstand(fehlschlaege))
		}
		st, err2 := h.clientJetzt().ErgebnisStand(ctx, a.ID)
		switch {
		case err2 == nil:
			if st.Empfangen < 0 || st.Empfangen > gesamt {
				st.Empfangen = 0
			}
			if st.Empfangen > ab {
				// Auch ein abgerissenes Stück hat den Server weitergebracht.
				fehlschlaege = 0
			}
			ab = st.Empfangen
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case !voruebergehend(err2):
			return err2 // 409: der Auftrag gehört nicht mehr uns
		}
		// Netz noch weg: nächste Runde, mit dem alten Stand.
	}
	return nil
}

// spurplanPruefen: Was vom Server kommt, landet als Argumente bei FFmpeg.
// Der Helfer traut ihm darum nur halb: nur bekannte Spurarten, Nummern im
// üblichen Rahmen und jede nur einmal, beim Wandeln nur die Codecs, die
// der Server je verlangt (srt, flac), wenige Bildspuren und eine
// Qualitätsstufe von 0 bis 5. Ein Wert wie „-filter_complex" oder ein
// fremder Kodierer kommt so gar nicht erst bis zu FFmpeg.
func spurplanPruefen(a *helferapi.Auftrag) error {
	if len(a.Spuren) == 0 || len(a.Spuren) > maxSpuren {
		return &auftragFehler{text: fmt.Sprintf("Der Spurplan hat %d Spuren", len(a.Spuren))}
	}
	if a.Qualitaet < 0 || a.Qualitaet > 5 {
		return &auftragFehler{text: fmt.Sprintf("Unbekannte Qualitätsstufe %d", a.Qualitaet)}
	}
	gesehen := make(map[int]bool, len(a.Spuren))
	bilder := 0
	for _, s := range a.Spuren {
		if s.Index < 0 || s.Index >= maxSpurIndex || gesehen[s.Index] {
			return &auftragFehler{text: fmt.Sprintf("Spur %d im Spurplan ist ungültig", s.Index)}
		}
		gesehen[s.Index] = true
		switch s.Art {
		case "video":
			bilder++
			if s.Neu != "" {
				return &auftragFehler{text: "Die Bildspur hat eine Angabe zum Wandeln"}
			}
		case "audio", "subtitle", "attachment":
		default:
			return &auftragFehler{text: "Unbekannte Spurart im Spurplan"}
		}
		switch s.Neu {
		case "", "srt", "flac":
		default:
			return &auftragFehler{text: "Unbekannter Codec zum Wandeln im Spurplan"}
		}
	}
	if bilder == 0 || bilder > maxBildspuren {
		return &auftragFehler{text: fmt.Sprintf("Der Spurplan hat %d Bildspuren", bilder)}
	}
	return nil
}

// Grenzen für den Spurplan: So viele Spuren hat keine echte Datei.
const (
	maxSpuren     = 256
	maxSpurIndex  = 4096
	maxBildspuren = 8
)
