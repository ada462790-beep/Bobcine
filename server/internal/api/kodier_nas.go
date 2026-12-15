// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Das NAS rechnet selbst (Einstellung nasRechnet: nie | nachts | immer) —
// nur Aufträge, die kein bereiter Helfer (online, nicht pausiert) nehmen
// könnte: Ziel-Codec, Platz beim letzten Holen, dort nicht schon sicher
// gescheitert. Es nimmt Aufträge unter der Helfer-Kennung „nas", kodiert
// mit internal/kodieren (Verfahren aus kodieren.Erkennen, Hardware nur mit
// Plus und wenn die Hardware-Beschleunigung nicht aus ist), mit niedriger
// Priorität, nie neben Umpacken und Scheiben (schwerMu), „nachts" im
// selben Fenster wie die Vorspann-Erkennung (01–07 Uhr). Kommt ein Helfer
// online, der ihn nehmen könnte, gibt das NAS den laufenden Auftrag ab (zurück in die
// Warteschlange, ohne Versuch zu zählen): Ein PC mit Grafikkarte ist um
// ein Vielfaches schneller, und sein „fertig" müsste sonst auf schwerMu
// warten, bis das NAS durch ist.
//
// Kein Pollen im Leerlauf: Ohne wartende Aufträge läuft nichts. Wartet
// einer auf die Nacht, steht ein Wecker auf deren Beginn; ist ein Helfer
// bereit, einer auf den Moment, ab dem er als offline gilt.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
	"bobcine/internal/lizenz"
	"bobcine/internal/store"
	"bobcine/internal/stream"
	"bobcine/internal/umpacken"
)

// errNasOhneKodierer: Das NAS kann den Ziel-Codec nicht kodieren (kein
// Kodierer erkannt). Bis die Einstellungen sich ändern, nimmt es keine
// Aufträge mit diesem Ziel mehr.
var errNasOhneKodierer = errors.New("kein kodierer auf dem nas")

// nasPruefAbstand: so oft sieht das NAS während eines Auftrags nach, ob er
// abgebrochen wurde oder ein Helfer bereit ist.
var nasPruefAbstand = 30 * time.Second

// bereiterHelfer: ein Helfer, der jetzt Aufträge annimmt.
type bereiterHelfer struct {
	id     string
	faehig helferapi.Faehigkeiten
}

// helferBereit: die Helfer, die jetzt Aufträge annehmen (online, nicht
// pausiert, mit einem Kodierer). bis: wann der letzte davon ohne neue
// Meldung als offline gilt.
func (s *Server) helferBereit(ctx context.Context) ([]bereiterHelfer, time.Time) {
	liste, err := s.st.HelferListe(ctx)
	if err != nil {
		return nil, time.Time{}
	}
	jetzt := s.kodierJetzt()
	var bis int64
	var out []bereiterHelfer
	for i := range liste {
		h := &liste[i]
		if h.PausiertHier || h.PausiertDort || !helferOnline(h, jetzt) {
			continue
		}
		f := helferFaehigkeiten(h)
		if !helferKann(f, helferapi.CodecHEVC) && !helferKann(f, helferapi.CodecH264) {
			continue
		}
		out = append(out, bereiterHelfer{id: h.ID, faehig: f})
		bis = max(bis, h.Zuletzt+2*helferapi.HalloSek+1)
	}
	return out, time.Unix(bis, 0)
}

// helferKoennte: Könnte einer der bereiten Helfer den Auftrag nehmen
// (Ziel-Codec, Platz beim letzten Holen, nicht schon dort gescheitert)?
// Nur dann lässt das NAS ihn liegen. Aufrufer hält k.mu nicht.
func (s *Server) helferKoennte(bereit []bereiterHelfer, a *store.KodierAuftrag) bool {
	k := &s.kodier
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, h := range bereit {
		if !helferKann(h.faehig, a.Ziel) || k.nichtBei[a.ID][h.id] {
			continue
		}
		if frei, bekannt := k.frei[h.id]; bekannt && frei < kodierPlatzNoetig(a) {
			continue
		}
		return true
	}
	return false
}

// nasDarf: Darf das NAS jetzt rechnen (Einstellung, Nachtfenster)? Sonst:
// bis wann warten (Null = gar nicht, bis sich etwas ändert). Ob ein Helfer
// den einzelnen Auftrag nehmen könnte, entscheidet nasArbeiter.
func (s *Server) nasDarf(ctx context.Context) (bool, time.Time) {
	if s.ff == nil || !s.ff.Available() || ctx.Err() != nil {
		return false, time.Time{}
	}
	modus := s.kodierEinstellungen(ctx).NasRechnet
	if modus == "nie" {
		return false, time.Time{}
	}
	if jetzt := s.uhr(); modus == "nachts" && !dlImNachtfenster(jetzt) {
		return false, dlNaechsteNacht(jetzt)
	}
	return true, time.Time{}
}

// nasPlanen: nach jeder Änderung, die das NAS betrifft (eingereiht,
// Einstellung, Helfer pausiert oder entfernt, Lease abgelaufen). Startet
// den Arbeiter oder stellt höchstens einen Wecker.
func (s *Server) nasPlanen() {
	k := &s.kodier
	k.mu.Lock()
	if k.nasLaeuft {
		k.mu.Unlock()
		return
	}
	if k.nasWecker != nil {
		k.nasWecker.Stop()
		k.nasWecker = nil
	}
	k.mu.Unlock()
	ctx := s.hintergrund()
	if ctx.Err() != nil {
		return
	}
	if n, err := s.st.KodierWartende(ctx); err != nil || n == 0 {
		return
	}
	darf, bis := s.nasDarf(ctx)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.nasLaeuft {
		return
	}
	if !darf {
		if !bis.IsZero() {
			k.nasWecker = time.AfterFunc(max(bis.Sub(s.uhr()), time.Second), s.nasPlanen)
		}
		return
	}
	k.nasLaeuft = true
	s.begleitet(s.nasArbeiter)
}

// nasArbeiter: ein Auftrag nach dem anderen, solange das NAS darf.
func (s *Server) nasArbeiter(ctx context.Context) {
	k := &s.kodier
	// Nur nach getaner Arbeit neu planen: Passt kein wartender Auftrag
	// (kein Kodierer für den Ziel-Codec), stiesse sich der Arbeiter sonst
	// immer wieder selbst an.
	gearbeitet := false
	var helferBis time.Time
	defer func() {
		k.mu.Lock()
		k.nasLaeuft, k.nasAuftrag, k.nasAbbrechen = false, "", nil
		k.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if gearbeitet {
			s.nasPlanen()
			return
		}
		// Alles Wartende könnte ein bereiter Helfer nehmen: noch einmal
		// nachsehen, wenn der letzte davon als offline gilt.
		if !helferBis.IsZero() {
			k.mu.Lock()
			if k.nasWecker == nil && !k.nasLaeuft {
				k.nasWecker = time.AfterFunc(max(helferBis.Sub(s.uhr()), time.Second), s.nasPlanen)
			}
			k.mu.Unlock()
		}
	}()
	for ctx.Err() == nil {
		if darf, _ := s.nasDarf(ctx); !darf {
			return
		}
		bereit, bis := s.helferBereit(ctx)
		if len(bereit) > 0 {
			helferBis = bis
		}
		jetzt := s.kodierJetzt()
		a, err := s.st.KodierVergeben(ctx, store.NASHelfer, jetzt, 0, func(a *store.KodierAuftrag) bool {
			k.mu.Lock()
			nein := k.nichtBei[a.ID][store.NASHelfer] || k.nasOhne[a.Ziel]
			k.mu.Unlock()
			// Einen Auftrag, den ein bereiter Helfer nehmen kann, lässt das
			// NAS ihm (der PC ist um ein Vielfaches schneller).
			return !nein && !s.helferKoennte(bereit, a)
		})
		if err != nil || a == nil {
			return
		}
		gearbeitet = true
		s.nasEinAuftrag(ctx, a)
	}
}

// nasEinAuftrag kodiert einen Auftrag auf dem NAS und tauscht aus.
func (s *Server) nasEinAuftrag(ctx context.Context, a *store.KodierAuftrag) {
	k := &s.kodier
	jobCtx, abbrechen := context.WithCancel(ctx)
	defer abbrechen()
	var abgeben bool
	var abgebenMu sync.Mutex
	k.mu.Lock()
	k.nasAuftrag, k.nasAbbrechen = a.ID, abbrechen
	k.mu.Unlock()

	// Wächter: abgebrochen? Helfer bereit? Dann aufhören.
	fertig := make(chan struct{})
	defer close(fertig)
	go func() {
		t := time.NewTicker(nasPruefAbstand)
		defer t.Stop()
		for {
			select {
			case <-fertig:
				return
			case <-jobCtx.Done():
				return
			case <-t.C:
			}
			if b, err := s.st.KodierLesen(ctx, a.ID); err != nil || b.HelferID != store.NASHelfer || !store.KodierLaeuft(b.Status) {
				abbrechen()
				return
			}
			if bereit, _ := s.helferBereit(ctx); s.helferKoennte(bereit, a) {
				abgebenMu.Lock()
				abgeben = true
				abgebenMu.Unlock()
				abbrechen()
				return
			}
		}
	}()

	err := s.nasKodieren(jobCtx, a)
	abgebenMu.Lock()
	gibAb := abgeben
	abgebenMu.Unlock()
	jetzt := s.kodierJetzt()
	switch {
	case err == nil:
	case gibAb && ctx.Err() == nil:
		_, _ = s.st.KodierZurueck(ctx, a.ID, store.NASHelfer, false, "", kodierZuOftText, jetzt)
		s.st.Log(ctx, "info", "umwandlung", "Ein Helfer ist bereit — das NAS gibt den Auftrag ab")
	case ctx.Err() != nil:
		// Bobcine fährt herunter: Der Neustart setzt den Auftrag zurück.
	case errors.Is(err, context.Canceled):
		// In der Verwaltung abgebrochen (Zustand steht schon).
	case errors.Is(err, errNasOhneKodierer):
		// Kein Fehler der Datei: Der Auftrag wartet auf einen Helfer.
		_, _ = s.st.KodierZurueck(ctx, a.ID, store.NASHelfer, false, kodierFehlerText(&apiFehler{
			text: kodierKeinKodiererText, werte: []any{"codec", zielName(a.Ziel)}}), kodierZuOftText, jetzt)
		k.mu.Lock()
		if k.nasOhne == nil {
			k.nasOhne = map[string]bool{}
		}
		k.nasOhne[a.Ziel] = true
		k.mu.Unlock()
		s.st.Log(ctx, "warn", "umwandlung", "Auf dem NAS ist kein Kodierer für "+zielName(a.Ziel)+
			" zu finden — die Aufträge warten auf einen Helfer")
	default:
		_, _ = s.st.KodierStatus(ctx, a.ID, store.NASHelfer, store.KodierFehler, kodierFehlerText(err), jetzt)
		s.st.Log(ctx, "error", "umwandlung", "Neu kodieren auf dem NAS gescheitert: "+stream.Bereinigt(fehlerTextVon(err)))
	}
}

// nasKodierer: womit das NAS kodiert — einmal erkannt, dann gemerkt.
func (s *Server) nasKodierer(ctx context.Context, w kodieren.Werkzeuge, ziel string) (helferapi.Kodierer, []helferapi.Kodierer, bool) {
	k := &s.kodier
	k.mu.Lock()
	erkannt := k.nasErkannt
	k.mu.Unlock()
	if len(erkannt) == 0 {
		ectx, ab := context.WithTimeout(ctx, time.Minute)
		liste, err := kodierErkennen(ectx, w)
		ab()
		if err != nil || len(liste) == 0 {
			return helferapi.Kodierer{}, nil, false
		}
		erkannt = liste
		k.mu.Lock()
		k.nasErkannt = liste
		k.mu.Unlock()
	}
	// Hardware nur mit Plus und wenn die Beschleunigung nicht aus ist.
	if !s.darf(lizenz.HardwareUmwandlung) || s.ff.HW.Wahl() == stream.HWAus {
		var nurSoftware []helferapi.Kodierer
		for _, e := range erkannt {
			if e.Verfahren == helferapi.VerfahrenSoftware {
				nurSoftware = append(nurSoftware, e)
			}
		}
		erkannt = nurSoftware
	}
	gewaehlt, ok := kodierWaehlen(erkannt, "auto", ziel)
	return gewaehlt, erkannt, ok
}

// nasWerkzeuge: ffmpeg und ffprobe des Servers. Die Priorität senkt
// kodieren.Ausfuehren selbst (Linux: nice 19 und IO-Klasse idle, wie
// stream.Niedrig beim Umpacken).
func (s *Server) nasWerkzeuge() kodieren.Werkzeuge {
	return s.kodierWerkzeuge()
}

// nasKodieren: der Ablauf für einen Auftrag auf dem NAS.
func (s *Server) nasKodieren(ctx context.Context, a *store.KodierAuftrag) error {
	if !sperreMitKontext(ctx, &schwerMu) {
		return context.Canceled
	}
	defer schwerMu.Unlock()
	f, err := s.kodierDateiUnveraendert(ctx, a)
	if err != nil {
		return err
	}
	plan, err := s.kodierSpurplan(ctx, f.Path)
	if err != nil {
		return err
	}
	w := s.nasWerkzeuge()
	kod, erkannt, okKod := s.nasKodierer(ctx, w, a.Ziel)
	if !okKod {
		if ctx.Err() != nil {
			return context.Canceled
		}
		return errNasOhneKodierer
	}
	bctx, bab := context.WithTimeout(ctx, 2*time.Minute)
	bild, err := kodierBildLesen(bctx, w, f.Path, plan.bild)
	bab()
	if err != nil {
		if ctx.Err() != nil {
			return context.Canceled
		}
		return &apiFehler{status: 400, text: "die datei lässt sich nicht lesen: {grund}",
			werte: []any{"grund", stream.Bereinigt(err.Error())}}
	}
	// Der Name der neuen Datei wird erst beim Austausch gewählt
	// (kodierEinsetzen); die vorläufige Datei trägt die Kennung des Auftrags.
	tmp := umpacken.TempFuer(f.Path, a.ID)
	if err := zielOrdnerPruefen(tmp, a.Groesse); err != nil {
		return err
	}
	_ = os.Remove(tmp) // Rest eines früheren Versuchs desselben Auftrags
	if err := s.kodierVermerkSchreiben(a.ID, kodierVermerkDaten{tmp: tmp}); err != nil {
		return err
	}
	defer os.Remove(s.kodierVermerk(a.ID))
	defer os.Remove(tmp) // nach dem Austausch gibt es sie unter diesem Namen nicht mehr

	var zuletzt time.Time
	melden := func(anteil float64, restSek int) {
		if time.Since(zuletzt) < 5*time.Second {
			return
		}
		zuletzt = time.Now()
		_, _ = s.st.KodierPuls(s.hintergrund(), a.ID, store.NASHelfer, store.KodierKodiert, anteil, restSek,
			kod.Verfahren, 0, s.kodierJetzt())
	}
	beginn := time.Now()
	e := kodieren.Einstellung{Quelle: f.Path, Eingang: stream.Eingang(f.Path), Ziel: tmp, Spuren: plan.spuren,
		Bild: bild, Codec: a.Ziel, Qualitaet: s.kodierEinstellungen(ctx).Qualitaet, Kodierer: kod}
	melden(0, 0)
	err = kodierAusfuehren(ctx, w, e, plan.dauerMS, melden)
	var gs *kodieren.Gescheitert
	if err != nil && ctx.Err() == nil && errors.As(err, &gs) && kod.Verfahren != helferapi.VerfahrenSoftware {
		// Die Hardware kennt den Codec der Quelle nicht: mit Software noch einmal.
		if sw, okSw := kodierWaehlen(nurVerfahren(erkannt, helferapi.VerfahrenSoftware), "auto", a.Ziel); okSw {
			kod, e.Kodierer = sw, sw
			zuletzt = time.Time{}
			_ = os.Remove(tmp)
			err = kodierAusfuehren(ctx, w, e, plan.dauerMS, melden)
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return context.Canceled
		}
		if errors.As(err, &gs) {
			return &apiFehler{status: 500, text: "neu kodieren gescheitert: {grund}",
				werte: []any{"grund", stream.Bereinigt(lastLineOf(gs.Protokoll))}}
		}
		return err
	}
	// Kurz vor dem Austausch: Ab hier zählt kein Abbruch durch einen
	// Helfer mehr — die Arbeit ist getan.
	if ctx.Err() != nil {
		return context.Canceled
	}
	eigen, err := os.Lstat(tmp)
	if err != nil {
		return &apiFehler{status: http.StatusConflict, text: kodierTmpWegText}
	}
	if ok, err := s.st.KodierUebergang(s.hintergrund(), a.ID, store.NASHelfer, store.KodierHelferLaufend,
		store.KodierPruefen, "", s.kodierJetzt()); err != nil || !ok {
		return context.Canceled
	}
	err = s.kodierEinsetzen(s.hintergrund(), a, store.NASHelfer, f, plan, tmp, eigen, kod.Verfahren,
		int(time.Since(beginn).Seconds()))
	if errors.Is(err, errKodierAbgebrochen) {
		return context.Canceled // in der Verwaltung abgebrochen: Zustand steht schon
	}
	return err
}

func nurVerfahren(liste []helferapi.Kodierer, verfahren string) []helferapi.Kodierer {
	var out []helferapi.Kodierer
	for _, k := range liste {
		if k.Verfahren == verfahren {
			out = append(out, k)
		}
	}
	return out
}

// zielOrdnerPruefen: Der Medienordner ist beschreibbar und hat Platz für
// das Ergebnis (geschätzt wie beim Helfer: 60 % der Quelle).
func zielOrdnerPruefen(ziel string, quelle int64) error {
	probe, err := os.CreateTemp(filepath.Dir(ziel), ".bobcine-probe-*")
	if err != nil {
		return ordnerFehler(err)
	}
	probe.Close()
	_ = os.Remove(probe.Name())
	return platzPruefen(filepath.Dir(ziel), quelle*6/10, platzMedienText)
}

// nasStand: für Tests und die Übersicht — rechnet das NAS gerade?
func (s *Server) nasStand() (bool, string) {
	k := &s.kodier
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.nasLaeuft, k.nasAuftrag
}
