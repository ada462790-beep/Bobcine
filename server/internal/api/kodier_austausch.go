// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Neu kodierte Filme prüfen und austauschen — für Helfer (helfer.go) und
// für das NAS selbst (kodier_nas.go). Bauweise wie das Umpacken in MKV
// (mkv_umpacken.go):
//
//  1. Das Ergebnis liegt im Datenordner (helfer-eingang/<auftrag>.mkv).
//     SHA-256 prüfen, dann als versteckte „.Name.<auftrag>.bobcine-tmp.mkv"
//     neben das Original (nie über eine vorhandene Datei: harter Verweis,
//     auf einem anderen Volume Kopie mit O_EXCL). Die Kennung des Auftrags
//     im Namen trennt „Film.avi" und „Film.mp4" im selben Ordner. Ein
//     Vermerk im Datenordner nennt die Datei; nach einem Absturz räumt der
//     Start sie weg (kodierVerwaisteAufraeumen).
//  2. Unter schwerMu (nie neben Umpacken, Scheiben, dem NAS-Kodieren)
//     kodieren.PruefenMitQuelle: Spuren, Codec, Laufzeit, jede Bild- und
//     Tonspur bis ans Ende, bis zum Ende lesbar. Erst jetzt wird der Name
//     der neuen Datei gewählt — zwei Aufträge mit demselben Ziel kommen so
//     nacheinander dran, der zweite bekommt einen freien Namen.
//  3. Unter der Arbeitssperre (Nacheinander) den Zustand der Datei noch
//     einmal prüfen (Pfad, Grösse, Änderungszeit), ob die vorläufige Datei
//     noch die eigene ist (os.SameFile) und ob der Auftrag noch gewollt ist
//     (in einem Schritt von „pruefen" auf „fertig" — ein Abbrechen davor
//     verhindert den Austausch). Dann den Vermerk um Original, Papierkorb
//     und Ziel ergänzen und austauschen:
//     „ersetzen": die MKV an den Platz, die Datei in der Datenbank
//     umhängen (Kennung, Gesehen-Status, Bewertung, Listen bleiben), das
//     Original als „Name.<auftrag>.avi" nach „.bobcine-papierkorb/" im
//     selben Ordner. Der Scanner liest versteckte Ordner nicht; der
//     Hausmeister leert den Papierkorb nach kodieren.papierkorb_tage —
//     nur die vermerkte Datei (Grösse und Zeit).
//     „fassung": die neue Datei „Name - HEVC.mkv" daneben, gleich am
//     selben Titel eingetragen; ein Durchlauf der Bibliothek bestätigt sie
//     als zweite Fassung (scan: gleicher Titel nach dem Namen).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
	"bobcine/internal/scan"
	"bobcine/internal/store"
	"bobcine/internal/stream"
	"bobcine/internal/umgebung"
	"bobcine/internal/umpacken"
)

// Was in Tests ersetzbar ist (die Umsetzung von internal/kodieren kommt
// aus einem eigenen Zweig).
var (
	kodierBraucht    = kodieren.BrauchtNeukodieren
	kodierPruefen    = kodieren.PruefenMitQuelle
	kodierErkennen   = kodieren.Erkennen
	kodierWaehlen    = kodieren.Waehlen
	kodierBildLesen  = kodieren.BildLesen
	kodierAusfuehren = kodieren.Ausfuehren
)

// kodierPapierkorb: hierhin kommt das Original nach „ersetzen".
const kodierPapierkorb = ".bobcine-papierkorb"

// Meldungen, die beim Auftrag stehen (Katalog: sprache).
const (
	kodierVeraendertText   = "die datei hat sich in der zwischenzeit verändert – bitte die liste neu laden"
	kodierWegText          = "die datei ist nicht mehr da"
	kodierPruefsummeText   = "Die hochgeladene Datei ist unvollständig oder beschädigt (Prüfsumme stimmt nicht)."
	kodierLeaseText        = "Der Helfer hat sich nicht mehr gemeldet."
	kodierZuOftText        = "Zu oft gescheitert. Bitte die Datei prüfen und neu starten."
	kodierNeustartText     = "Bobcine wurde mitten im Auftrag neu gestartet."
	kodierPrueffehlerText  = "die neue datei hat die prüfung nicht bestanden: {grund} – das original bleibt unverändert"
	kodierKeinNameText     = "Für die neue Datei ist kein freier Name zu finden."
	kodierKeinKodiererText = "Auf dem NAS ist kein Kodierer für {codec} zu finden."
	kodierAbgebrochenText  = "Der Auftrag wurde inzwischen abgebrochen – nichts ausgetauscht."
	kodierZielBelegtText   = "Am Ziel liegt inzwischen schon eine Datei – nichts ausgetauscht."
	kodierTmpWegText       = "Die vorläufige Datei wurde verändert oder entfernt – nichts ausgetauscht."
)

// kodierFehlerText macht aus einem Fehler den Text, der beim Auftrag
// steht. Meldungen mit Werten stehen als JSON da, damit die Verwaltung sie
// in ihrer Sprache zeigen kann (kodierFehlerAnzeigen).
func kodierFehlerText(err error) string {
	var af *apiFehler
	if !errors.As(err, &af) {
		return stream.Bereinigt(err.Error())
	}
	if len(af.werte) == 0 {
		return af.text
	}
	werte := make([]string, len(af.werte))
	for i, v := range af.werte {
		werte[i] = fmt.Sprint(v)
	}
	b, _ := json.Marshal(struct {
		T string   `json:"t"`
		W []string `json:"w"`
	}{af.text, werte})
	return string(b)
}

// kodierFehlerAnzeigen: der Text eines Auftrags in der Sprache der Antwort.
func kodierFehlerAnzeigen(w http.ResponseWriter, text string) string {
	if text == "" {
		return ""
	}
	if strings.HasPrefix(text, `{"t":`) {
		var m struct {
			T string   `json:"t"`
			W []string `json:"w"`
		}
		if json.Unmarshal([]byte(text), &m) == nil {
			werte := make([]any, len(m.W))
			for i, v := range m.W {
				werte[i] = v
			}
			return satzAnfang(tr(w, m.T, werte...))
		}
	}
	return satzAnfang(tr(w, text))
}

// kodierDateiUnveraendert: Steht die Datei noch so da wie beim Einreihen
// (Pfad in der Datenbank, Grösse, Änderungszeit)?
func (s *Server) kodierDateiUnveraendert(ctx context.Context, a *store.KodierAuftrag) (*store.MediaFile, error) {
	f, err := s.st.File(ctx, a.FileID)
	if err != nil || f.Missing {
		return nil, &apiFehler{status: http.StatusGone, text: kodierWegText}
	}
	if f.Path != a.Pfad {
		return nil, &apiFehler{status: http.StatusConflict, text: kodierVeraendertText}
	}
	info, err := os.Stat(a.Pfad)
	if err != nil || !info.Mode().IsRegular() {
		return nil, &apiFehler{status: http.StatusGone, text: kodierWegText}
	}
	if info.Size() != a.Groesse || info.ModTime().Unix() != a.MTime {
		return nil, &apiFehler{status: http.StatusConflict, text: kodierVeraendertText}
	}
	return f, nil
}

// kodierPlan: der Spurplan einer Quelle.
type kodierPlan struct {
	spuren  []helferapi.Spur
	dauerMS int64
	bild    int // Index der Bildspur
}

// kodierSpurplan liest die Spuren mit ffprobe und plant sie wie beim
// Umpacken (umpacken.Planen). XSUB passt nicht in eine MKV: dann bleibt
// die Datei, wie sie ist.
func (s *Server) kodierSpurplan(ctx context.Context, pfad string) (*kodierPlan, error) {
	if s.ff == nil || !s.ff.Available() {
		return nil, &apiFehler{status: http.StatusServiceUnavailable, text: "ohne FFmpeg geht das nicht"}
	}
	pctx, pab := context.WithTimeout(ctx, 5*time.Minute)
	bestand, err := umpacken.Lesen(pctx, s.ff.FFprobePath, pfad, stream.Eingang(pfad))
	pab()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &apiFehler{status: http.StatusBadRequest, text: "die datei lässt sich nicht lesen: {grund}",
			werte: []any{"grund", stream.Bereinigt(err.Error())}}
	}
	plan, err := umpacken.Planen(pfad, bestand)
	if err != nil {
		var pn *umpacken.SpurPasstNicht
		switch {
		case errors.As(err, &pn):
			return nil, &apiFehler{status: http.StatusBadRequest,
				text:  "die datei enthält untertitel im format {codec}, die nicht in eine mkv passen – sie bleibt, wie sie ist",
				werte: []any{"codec", pn.Codec}}
		case errors.Is(err, umpacken.ErrKeinBild):
			return nil, &apiFehler{status: http.StatusBadRequest, text: "in der datei ist kein bild zu finden"}
		}
		return nil, err
	}
	out := &kodierPlan{dauerMS: bestand.DauerMS, bild: -1}
	for _, sp := range plan.Spuren {
		hs := helferapi.Spur{Index: sp.Index, Art: sp.Art, Codec: sp.Codec, Neu: sp.Neu}
		if sp.Art == "video" {
			hs.Neu = "" // das Bild wird nach Auftrag.Ziel neu kodiert
			if out.bild < 0 {
				out.bild = sp.Index
			}
		}
		out.spuren = append(out.spuren, hs)
	}
	return out, nil
}

// kodierScheitert: Ein Auftrag lässt sich so nicht ausführen (Datei weg,
// verändert, XSUB). Er bleibt als Fehler stehen.
func (s *Server) kodierScheitert(ctx context.Context, a *store.KodierAuftrag, helferID string, err error) {
	_, _ = s.st.KodierStatus(ctx, a.ID, helferID, store.KodierFehler, kodierFehlerText(err), s.kodierJetzt())
	s.kodierEingangWeg(a.ID)
	s.st.Log(ctx, "warn", "umwandlung", "Neu kodieren nicht möglich: "+stream.Bereinigt(fehlerTextVon(err)))
}

// fehlerTextVon: der deutsche Text eines Fehlers samt Werten (Protokoll).
func fehlerTextVon(err error) string {
	var af *apiFehler
	if errors.As(err, &af) {
		return fehlerText(af)
	}
	return err.Error()
}

// kodierWerkzeuge: ffmpeg und ffprobe des Servers.
func (s *Server) kodierWerkzeuge() kodieren.Werkzeuge {
	return kodieren.Werkzeuge{FFmpeg: s.ff.FFmpegPath, FFprobe: s.ff.FFprobePath,
		VAAPIGeraet: umgebung.Wert("BOBCINE_VAAPI_GERAET")}
}

// kodierVermerk: Datei im Datenordner, die nennt, was ein Auftrag gerade
// im Medienordner angelegt oder verschoben hat — damit der Start nach
// einem Absturz aufräumen und zurückrollen kann (kodierVerwaisteAufraeumen).
func (s *Server) kodierVermerk(id string) string {
	return strings.TrimSuffix(s.kodierEingang(id), ".mkv") + ".offen"
}

// kodierVermerkDaten: was im Vermerk steht. Jede Zeile „Schlüssel<TAB>Wert";
// eine Zeile ohne Tab ist die vorläufige Datei (ältere Form).
type kodierVermerkDaten struct {
	tmp      string // die vorläufige MKV (eindeutig je Auftrag)
	original string // das Original
	korb     string // wohin das Original im Papierkorb kommt
	ziel     string // wohin die neue Datei kommt
	datei    string // Kennung der Datei in der Datenbank
	neuGr    int64  // Grösse der neuen Datei (erkennen nach dem Umbenennen)
	neuZeit  int64  // Änderungszeit der neuen Datei, ns
}

func (v kodierVermerkDaten) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "tmp\t%s\n", v.tmp)
	if v.korb != "" {
		fmt.Fprintf(&b, "original\t%s\nkorb\t%s\nziel\t%s\ndatei\t%s\nneu\t%d\t%d\n",
			v.original, v.korb, v.ziel, v.datei, v.neuGr, v.neuZeit)
	}
	return b.String()
}

func kodierVermerkLesen(roh string) kodierVermerkDaten {
	var v kodierVermerkDaten
	for _, z := range strings.Split(roh, "\n") {
		z = strings.TrimRight(z, "\r")
		k, wert, mitTab := strings.Cut(z, "\t")
		if !mitTab {
			if z = strings.TrimSpace(z); z != "" && v.tmp == "" {
				v.tmp = z
			}
			continue
		}
		switch k {
		case "tmp":
			v.tmp = wert
		case "original":
			v.original = wert
		case "korb":
			v.korb = wert
		case "ziel":
			v.ziel = wert
		case "datei":
			v.datei = wert
		case "neu":
			gr, zeit, _ := strings.Cut(wert, "\t")
			v.neuGr, _ = strconv.ParseInt(gr, 10, 64)
			v.neuZeit, _ = strconv.ParseInt(zeit, 10, 64)
		}
	}
	return v
}

// kodierVermerkSchreiben schreibt den Vermerk atomar (temporäre Datei,
// umbenennen) — ein halber Vermerk nach einem Stromausfall wäre schlimmer
// als keiner.
func (s *Server) kodierVermerkSchreiben(id string, v kodierVermerkDaten) error {
	p := s.kodierVermerk(id)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".neu"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(v.text()); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// gleicheDatei: Ist unter pfad (ohne Verweise zu folgen) noch die Datei
// mit dieser Grösse und Änderungszeit (ns)?
func gleicheDatei(pfad string, groesse, zeitNs int64) bool {
	info, err := os.Lstat(pfad)
	return err == nil && info.Mode().IsRegular() && info.Size() == groesse && info.ModTime().UnixNano() == zeitNs
}

func gibtEsDatei(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// kodierVerwaisteAufraeumen: Brach Bobcine mitten im Austausch ab, liegen
// Reste im Medienordner. Beim Start (New):
//   - Die vorläufige MKV des Auftrags weg (ihr Name gehört nur ihm).
//   - Stand der Austausch schon im Vermerk (Original → Papierkorb, neue
//     Datei → Ziel): Ist er durch — die Datenbank nennt das Ziel, oder die
//     neue, geprüfte Datei liegt schon am Platz des Originals —, kommt das
//     Original in die Liste des Papierkorbs. Sonst zurückrollen: das
//     Original an seinen Platz, wenn dort nichts liegt; die neue Datei am
//     Ziel nur löschen, wenn das Original wieder da ist.
func (s *Server) kodierVerwaisteAufraeumen() {
	ctx := context.Background()
	vermerke, _ := filepath.Glob(filepath.Join(filepath.Dir(s.kodierEingang("x")), "*.offen"))
	for _, p := range vermerke {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		id := strings.TrimSuffix(filepath.Base(p), ".offen")
		v := kodierVermerkLesen(string(b))
		if v.korb != "" && filepath.IsAbs(v.korb) && filepath.IsAbs(v.original) && filepath.IsAbs(v.ziel) && imPapierkorb(v.korb) {
			s.kodierAustauschNachholen(ctx, id, v)
		}
		if v.tmp != "" && filepath.IsAbs(v.tmp) && umpacken.IstTemp(v.tmp) {
			_ = os.Remove(v.tmp)
		}
		_ = os.Remove(p)
	}
}

// kodierAustauschNachholen: siehe kodierVerwaisteAufraeumen.
func (s *Server) kodierAustauschNachholen(ctx context.Context, id string, v kodierVermerkDaten) {
	neuAmZiel := gleicheDatei(v.ziel, v.neuGr, v.neuZeit)
	durch := false
	if neuAmZiel {
		if v.ziel == v.original {
			durch = true // die neue Datei steht schon am Platz des Originals
		} else if s.st != nil {
			if f, err := s.st.File(ctx, v.datei); err == nil && f.Path == v.ziel {
				durch = true
			}
		}
	}
	jetzt := s.kodierJetzt()
	if durch {
		if gibtEsDatei(v.korb) {
			s.kodierPapierkorbVermerken(v.korb)
		}
		if s.st != nil {
			_, _ = s.st.KodierUebergang(ctx, id, "", []string{store.KodierPruefen, store.KodierFertig}, store.KodierFertig, "", jetzt)
			s.st.Log(ctx, "info", "umwandlung", "Neu kodieren: ein unterbrochener Austausch wurde beim Start abgeschlossen")
		}
		return
	}
	if !gibtEsDatei(v.original) && gibtEsDatei(v.korb) {
		_ = os.Rename(v.korb, v.original)
		_ = os.Remove(filepath.Dir(v.korb)) // nur, wenn leer
	}
	if v.ziel != v.original && neuAmZiel && gibtEsDatei(v.original) && !gibtEsDatei(v.korb) {
		_ = os.Remove(v.ziel)
	}
	if s.st != nil {
		// Zurück auf „pruefen": der Start setzt ihn dann in die Warteschlange.
		_, _ = s.st.KodierUebergang(ctx, id, "", []string{store.KodierFertig}, store.KodierPruefen, "", jetzt)
		s.st.Log(ctx, "warn", "umwandlung", "Neu kodieren: ein unterbrochener Austausch wurde beim Start zurückgerollt")
	}
}

// errKodierAbgebrochen: Der Auftrag wurde abgebrochen (oder gehört nicht
// mehr diesem Helfer), bevor ausgetauscht wurde — nichts verändert.
var errKodierAbgebrochen = &apiFehler{status: http.StatusConflict, text: kodierAbgebrochenText}

// kodierFertig: der Helfer meldet „fertig" — prüfen und austauschen.
func (s *Server) kodierFertig(ctx context.Context, a *store.KodierAuftrag, helferID string, in helferapi.FertigAnfrage) error {
	jetzt := s.kodierJetzt()
	// Nur aus einem laufenden Zustand: Ein zweites „fertig" gleichzeitig
	// findet den Auftrag schon in „pruefen" und läuft nicht los.
	if okStatus, err := s.st.KodierUebergang(ctx, a.ID, helferID, store.KodierHelferLaufend, store.KodierPruefen, "", jetzt); err != nil || !okStatus {
		if err == nil {
			err = &apiFehler{status: http.StatusConflict, text: helferNichtMehrText}
		}
		return err
	}
	eingang := s.kodierEingang(a.ID)
	scheitern := func(err error) error {
		if errors.Is(err, errKodierAbgebrochen) {
			s.kodierEingangWeg(a.ID)
			return err
		}
		_, _ = s.st.KodierStatus(ctx, a.ID, helferID, store.KodierFehler, kodierFehlerText(err), s.kodierJetzt())
		s.kodierEingangWeg(a.ID)
		s.st.Log(ctx, "error", "umwandlung", "Neu kodieren gescheitert: "+stream.Bereinigt(fehlerTextVon(err)))
		return err
	}
	// Bis die Datei unter ihrem vorläufigen Namen liegt, hängt niemand mehr
	// etwas an: Ein Stück, das gerade noch ankommt, wird erst zu Ende
	// geschrieben und dann mitgeprüft. Sonst schriebe es nach der Prüfsumme
	// (und nach der Prüfung) weiter in dieselbe Datei.
	sperre := s.hochladeSperre(a.ID)
	sperre.Lock()
	entsperren := sync.OnceFunc(sperre.Unlock)
	defer entsperren()
	// Übertragung kaputt: noch einmal versuchen (zählt als Versuch).
	summe, groesse, err := sha256Von(eingang)
	if err != nil || groesse != in.Bytes || !strings.EqualFold(summe, strings.TrimSpace(in.SHA256)) {
		s.kodierEingangWeg(a.ID)
		_, _ = s.st.KodierZurueck(ctx, a.ID, helferID, true, kodierPruefsummeText, kodierPruefsummeText, s.kodierJetzt())
		s.st.Log(ctx, "warn", "umwandlung", "Neu kodiert, aber die Übertragung war beschädigt — der Auftrag kommt noch einmal")
		s.nasPlanen()
		return &apiFehler{status: http.StatusUnprocessableEntity, text: kodierPruefsummeText}
	}
	f, err := s.kodierDateiUnveraendert(ctx, a)
	if err != nil {
		return scheitern(err)
	}
	plan, err := s.kodierSpurplan(ctx, f.Path)
	if err != nil {
		return scheitern(err)
	}
	// Die vorläufige Datei trägt die Kennung des Auftrags: Kein anderer
	// Auftrag (gleicher Stamm, anderes Format) und kein Umpacken benutzt
	// denselben Namen. Ein Rest unter diesem Namen stammt von einem
	// früheren Versuch desselben Auftrags.
	tmp := umpacken.TempFuer(f.Path, a.ID)
	_ = os.Remove(tmp)
	if err := s.kodierVermerkSchreiben(a.ID, kodierVermerkDaten{tmp: tmp}); err != nil {
		return scheitern(err)
	}
	defer os.Remove(s.kodierVermerk(a.ID))
	if err := dateiAblegen(eingang, tmp); err != nil {
		if pe := (*os.PathError)(nil); errors.As(err, &pe) {
			err = ordnerFehler(err)
		}
		return scheitern(err)
	}
	s.kodierEingangWeg(a.ID)
	entsperren()
	eigen, err := os.Lstat(tmp)
	if err != nil {
		return scheitern(err)
	}
	defer eigeneWeg(tmp, eigen) // nach dem Austausch gibt es sie unter diesem Namen nicht mehr

	// Nie neben Umpacken, Scheiben oder dem NAS-Kodieren.
	if !sperreMitKontext(ctx, &schwerMu) {
		return context.Canceled // Bobcine fährt herunter: der Neustart setzt zurück
	}
	defer schwerMu.Unlock()
	err = s.kodierEinsetzen(ctx, a, helferID, f, plan, tmp, eigen, in.Verfahren, in.Sekunden)
	if err != nil && !errors.Is(err, context.Canceled) {
		return scheitern(err)
	}
	return err
}

// eigeneWeg löscht pfad nur, wenn dort noch die eigene Datei liegt.
func eigeneWeg(pfad string, eigen os.FileInfo) {
	if info, err := os.Lstat(pfad); err == nil && os.SameFile(info, eigen) {
		_ = os.Remove(pfad)
	}
}

// sperreMitKontext wartet auf m, bis ctx endet. false: nicht bekommen.
func sperreMitKontext(ctx context.Context, m interface {
	Lock()
	Unlock()
}) bool {
	warten := make(chan struct{})
	go func() { m.Lock(); close(warten) }()
	select {
	case <-warten:
		return true
	case <-ctx.Done():
		go func() { <-warten; m.Unlock() }()
		return false
	}
}

// sha256Von: Prüfsumme und Grösse einer Datei.
func sha256Von(pfad string) (string, int64, error) {
	f, err := os.Open(pfad)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// dateiAblegen legt von unter dem Namen nach ab — nur, wenn dort nichts
// liegt (nie überschreiben): als harter Verweis und dann von weg, auf
// einem anderen Volume als Kopie (O_EXCL). Kennt das Dateisystem keine
// Verweise, umbenennen, wenn der Name frei ist.
func dateiAblegen(von, nach string) error {
	err := os.Link(von, nach)
	if err == nil {
		return os.Remove(von)
	}
	if errors.Is(err, os.ErrExist) {
		return err
	}
	if !errors.Is(err, syscall.EXDEV) {
		if gibtEsDatei(nach) {
			return os.ErrExist
		}
		return os.Rename(von, nach)
	}
	info, err := os.Stat(von)
	if err != nil {
		return err
	}
	if err := platzPruefen(filepath.Dir(nach), info.Size(), platzMedienText); err != nil {
		return err
	}
	q, err := os.Open(von)
	if err != nil {
		return err
	}
	defer q.Close()
	z, err := os.OpenFile(nach, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(z, q); err != nil {
		z.Close()
		_ = os.Remove(nach)
		return err
	}
	if err := z.Sync(); err != nil {
		z.Close()
		_ = os.Remove(nach)
		return err
	}
	if err := z.Close(); err != nil {
		_ = os.Remove(nach)
		return err
	}
	return os.Remove(von)
}

// umbenennenWennFrei: von nach nach, aber nie über eine Datei, die dort
// schon liegt (harter Verweis, dann von weg; ohne Verweise: umbenennen,
// wenn der Name frei ist). Beides im selben Ordner.
func umbenennenWennFrei(von, nach string) error {
	err := os.Link(von, nach)
	if err == nil {
		return os.Remove(von)
	}
	if errors.Is(err, os.ErrExist) {
		return err
	}
	if gibtEsDatei(nach) {
		return os.ErrExist
	}
	return os.Rename(von, nach)
}

// zielZeichen: „HEVC" oder „H264" im Namen der neuen Datei.
func zielZeichen(ziel string) string {
	if ziel == helferapi.CodecH264 {
		return "H264"
	}
	return "HEVC"
}

// kodierZielName: wie die neue MKV heisst. „ersetzen": derselbe Name mit
// .mkv — ist das Original schon eine MKV, genau sein Platz (es kommt
// vorher in den Papierkorb). „fassung", oder wenn der Name belegt ist:
// „Name - HEVC.mkv". Gewählt wird ein freier Name, den der Scanner als
// denselben Film (gleicher Titel, Jahr, Teil, Folge, Ausgabe) liest —
// sonst wäre die neue Datei nach dem nächsten Durchlauf ein eigener Film.
// Findet sich keiner, der so gelesen wird, der erste freie: Die Datei
// steht dann schon am Titel (eingetragen, nicht erst gescannt).
func (s *Server) kodierZielName(ctx context.Context, f *store.MediaFile, ziel, original string) (string, error) {
	ordner := filepath.Dir(f.Path)
	stamm := strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
	tag := zielZeichen(ziel)
	// Platz für „ - HEVC (3).mkv" und die vorläufige „.….bobcine-tmp.mkv".
	stamm = aufBytesKuerzen(stamm, maxNamenBytes-len(" - HEVC (3)")-len(umpacken.TempEndung)-1)
	var kandidaten []string
	if original == "ersetzen" {
		kandidaten = append(kandidaten, stamm+".mkv")
	}
	kandidaten = append(kandidaten, stamm+" - "+tag+".mkv", stamm+" ["+tag+"].mkv",
		stamm+" - "+tag+" (2).mkv", stamm+" - "+tag+" (3).mkv")
	dirs := s.ordnerUeber(ctx, f)
	soll := scan.Parse(f.Path, dirs)
	frei := func(p string) bool {
		if p == f.Path {
			return original == "ersetzen"
		}
		_, err := os.Lstat(p)
		return errors.Is(err, os.ErrNotExist)
	}
	for _, k := range kandidaten {
		p := filepath.Join(ordner, k)
		if frei(p) && gleicherFilm(soll, scan.Parse(p, dirs)) {
			return p, nil
		}
	}
	for _, k := range kandidaten {
		if p := filepath.Join(ordner, k); frei(p) {
			return p, nil
		}
	}
	return "", &apiFehler{status: http.StatusConflict, text: kodierKeinNameText}
}

// gleicherFilm: Liest der Scanner zwei Namen als denselben Film, dieselbe
// Folge, denselben Teil?
func gleicherFilm(a, b scan.Guess) bool {
	return strings.EqualFold(a.Title, b.Title) && a.Year == b.Year && a.PartNo == b.PartNo &&
		a.SeasonNo == b.SeasonNo && a.EpisodeNo == b.EpisodeNo && a.Edition == b.Edition
}

// kodierEinsetzen: die fertige MKV (tmp, die eigene Datei eigen) prüfen
// und austauschen. Der Aufrufer hält schwerMu; der Auftrag steht auf
// „pruefen". Den Namen der neuen Datei erst hier wählen: Zwei Aufträge
// mit demselben Ziel (Film.avi und Film.mp4 → Film.mkv) laufen unter
// schwerMu nacheinander, der zweite bekommt einen freien Namen. Zurück
// kommt nil, context.Canceled (nichts verändert) oder ein Fehler (nichts
// verändert; bei errKodierAbgebrochen steht der Zustand schon).
func (s *Server) kodierEinsetzen(ctx context.Context, a *store.KodierAuftrag, helferID string, f *store.MediaFile,
	plan *kodierPlan, tmp string, eigen os.FileInfo, verfahren string, sekunden int) error {
	// Die neue Datei bekommt die Rechte des Originals: Auf einem NAS liest
	// oft eine eigene Gruppe die Medienordner (Freigabe, andere Programme);
	// eine Datei mit 0600 sähe dort niemand mehr.
	rechteWieOriginal(tmp, f.Path)
	kctx, kab := context.WithTimeout(ctx, 15*time.Minute)
	err := kodierPruefen(kctx, s.kodierWerkzeuge(), plan.spuren, a.Ziel, plan.dauerMS, f.Path, tmp)
	kab()
	if err != nil {
		if ctx.Err() != nil {
			return context.Canceled
		}
		grund := stream.Bereinigt(err.Error())
		var ab *kodieren.Abweichung
		if errors.As(err, &ab) {
			grund = ab.Beschreibung
		}
		return &apiFehler{status: http.StatusInternalServerError, text: kodierPrueffehlerText, werte: []any{"grund", grund}}
	}
	// Nach dem Prüfen (Chmod ändert die Zeit nicht, aber sicher ist sicher):
	// die eigene Datei, wie sie jetzt dasteht.
	if info, err := os.Lstat(tmp); err != nil || !os.SameFile(info, eigen) {
		return &apiFehler{status: http.StatusConflict, text: kodierTmpWegText}
	} else {
		eigen = info
	}
	ziel, err := s.kodierZielName(ctx, f, a.Ziel, a.Original)
	if err != nil {
		return err
	}
	neu := s.mkvMessen(ctx, tmp, ziel)
	var beiseite string
	var neueDatei *store.MediaFile
	gelaufen := false
	s.Nacheinander(ctx, func(bg context.Context) {
		gelaufen = true
		beiseite, neueDatei, err = s.kodierAustauschen(bg, a, helferID, tmp, eigen, ziel, neu)
	})
	if !gelaufen {
		return context.Canceled
	}
	if err != nil {
		return err
	}
	if v := helferName(verfahren); v != "" && len(v) <= 20 {
		_ = s.st.KodierVerfahren(ctx, a.ID, v)
	}
	k := &s.kodier
	k.mu.Lock()
	delete(k.nichtBei, a.ID)
	k.mu.Unlock()
	if a.Original == "fassung" {
		s.kodierDurchlauf(f)
	} else {
		s.kodierPapierkorbVermerken(beiseite)
		s.kodierVorbereitetesNachziehen(f, neueDatei)
	}
	was := fmt.Sprintf("%s → %s", codecName(a.Von), zielName(a.Ziel))
	if v := helferName(verfahren); v != "" {
		was += ", " + v
	}
	if sekunden > 0 {
		was += ", " + dauerText(sekunden)
	}
	if a.Original == "fassung" {
		was += ", als weitere Fassung"
	}
	// Ins Protokoll ohne Titel und Pfad (Datenschutz).
	s.st.Log(ctx, "info", "umwandlung", "Neu kodiert ("+was+")")
	return nil
}

// kodierPapierkorbName: wohin das Original im Papierkorb kommt. Der Name
// trägt die Kennung des Auftrags und wird nie wiederverwendet — sonst
// hielte der Papierkorb ein späteres Original für das frühere und löschte
// es zu früh.
func kodierPapierkorbName(korb, pfad, kennung string) (string, error) {
	endung := filepath.Ext(pfad)
	stamm := strings.TrimSuffix(filepath.Base(pfad), endung)
	stamm = aufBytesKuerzen(stamm, maxNamenBytes-len(endung)-len(kennung)-len(". (1000)"))
	ziel := filepath.Join(korb, stamm+"."+kennung+endung)
	for n := 2; n <= 1000; n++ {
		_, err := os.Lstat(ziel)
		if errors.Is(err, os.ErrNotExist) {
			return ziel, nil
		}
		if err != nil {
			return "", err
		}
		ziel = filepath.Join(korb, fmt.Sprintf("%s.%s (%d)%s", stamm, kennung, n, endung))
	}
	return "", errors.New("kein freier name im papierkorb")
}

// kodierAustauschen: unter der Arbeitssperre, nach einer letzten Prüfung
// der Datei, der vorläufigen Datei und des Auftrags. Zurück kommen der Ort
// des Originals im Papierkorb („ersetzen") und die neue Datei, wie sie in
// der Datenbank steht.
func (s *Server) kodierAustauschen(ctx context.Context, a *store.KodierAuftrag, helferID, tmp string, eigen os.FileInfo,
	ziel string, neu *store.MediaFile) (string, *store.MediaFile, error) {
	f, err := s.kodierDateiUnveraendert(ctx, a)
	if err != nil {
		return "", nil, err
	}
	if ziel != f.Path && gibtEsDatei(ziel) {
		// Nicht überschreiben, falls inzwischen jemand eine Datei dorthin
		// gelegt hat. Der Name geht weder an den Helfer noch ins Protokoll.
		return "", nil, &apiFehler{status: http.StatusConflict, text: kodierZielBelegtText}
	}
	if info, err := os.Lstat(tmp); err != nil || !os.SameFile(info, eigen) {
		return "", nil, &apiFehler{status: http.StatusConflict, text: kodierTmpWegText}
	}
	// Noch gewollt? In einem Schritt von „pruefen" auf „fertig": Ein
	// Abbrechen in der Verwaltung ab jetzt findet ihn erledigt. War er
	// schon abgebrochen, wird nichts geschrieben.
	ok, err := s.st.KodierUebergang(ctx, a.ID, helferID, []string{store.KodierPruefen}, store.KodierFertig, "", s.kodierJetzt())
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", nil, errKodierAbgebrochen
	}
	misslungen := func(err error) error {
		_, _ = s.st.KodierUebergang(ctx, a.ID, helferID, []string{store.KodierFertig}, store.KodierFehler,
			kodierFehlerText(err), s.kodierJetzt())
		return err
	}

	if a.Original == "fassung" {
		if err := umbenennenWennFrei(tmp, ziel); err != nil {
			if errors.Is(err, os.ErrExist) {
				return "", nil, misslungen(&apiFehler{status: http.StatusConflict, text: kodierZielBelegtText})
			}
			return "", nil, misslungen(ordnerFehler(err))
		}
		info, err := os.Stat(ziel)
		if err != nil {
			_ = os.Remove(ziel)
			return "", nil, misslungen(err)
		}
		neu.ID, neu.ItemID, neu.PartNo, neu.Edition = "", f.ItemID, f.PartNo, f.Edition
		neu.SizeBytes, neu.MTime = info.Size(), info.ModTime().Unix()
		if err := s.st.UpsertFile(ctx, neu); err != nil {
			_ = os.Remove(ziel)
			return "", nil, misslungen(err)
		}
		return "", neu, nil
	}

	ordner := filepath.Join(filepath.Dir(f.Path), kodierPapierkorb)
	if err := os.MkdirAll(ordner, 0o755); err != nil {
		return "", nil, misslungen(ordnerFehler(err))
	}
	beiseite, err := kodierPapierkorbName(ordner, f.Path, a.ID)
	if err != nil {
		_ = os.Remove(ordner) // nur, wenn leer
		return "", nil, misslungen(ordnerFehler(err))
	}
	// Vor dem ersten Umbenennen festhalten, was geschieht: Bricht Bobcine
	// mittendrin ab, rollt der Start zurück oder schliesst ab.
	if err := s.kodierVermerkSchreiben(a.ID, kodierVermerkDaten{tmp: tmp, original: f.Path, korb: beiseite,
		ziel: ziel, datei: f.ID, neuGr: eigen.Size(), neuZeit: eigen.ModTime().UnixNano()}); err != nil {
		_ = os.Remove(ordner)
		return "", nil, misslungen(err)
	}
	// Zurückrollen: Original an seinen Platz, neue Datei zurück nach tmp.
	zurueck := func() bool {
		if info, err := os.Lstat(ziel); err == nil && os.SameFile(info, eigen) {
			_ = os.Rename(ziel, tmp)
		}
		e := os.Rename(beiseite, f.Path)
		_ = os.Remove(ordner)
		return e == nil
	}
	if ziel == f.Path {
		// Das Original ist schon eine MKV: erst beiseite, dann an seinen Platz.
		if err := os.Rename(f.Path, beiseite); err != nil {
			_ = os.Remove(ordner)
			return "", nil, misslungen(ordnerFehler(err))
		}
		if err := umbenennenWennFrei(tmp, ziel); err != nil {
			_ = os.Rename(beiseite, f.Path)
			_ = os.Remove(ordner)
			return "", nil, misslungen(ordnerFehler(err))
		}
	} else {
		if err := umbenennenWennFrei(tmp, ziel); err != nil {
			_ = os.Remove(ordner)
			if errors.Is(err, os.ErrExist) {
				return "", nil, misslungen(&apiFehler{status: http.StatusConflict, text: kodierZielBelegtText})
			}
			return "", nil, misslungen(ordnerFehler(err))
		}
		if err := os.Rename(f.Path, beiseite); err != nil {
			_ = os.Rename(ziel, tmp)
			_ = os.Remove(ordner)
			return "", nil, misslungen(ordnerFehler(err))
		}
	}
	info, err := os.Stat(ziel)
	if err != nil {
		zurueck()
		return "", nil, misslungen(err)
	}
	neu.SizeBytes, neu.MTime = info.Size(), info.ModTime().Unix()
	if err := s.st.DateiUmhaengen(ctx, f.ID, f.Path, neu); err != nil {
		if !zurueck() {
			// Dann bleibt die neue Datei — sie ist der ganze Film; der
			// nächste Durchlauf nimmt sie auf.
			return "", nil, misslungen(fmt.Errorf("datenbank: %v — das original liegt in %s", err, kodierPapierkorb))
		}
		if errors.Is(err, store.ErrDateiVeraendert) {
			return "", nil, misslungen(&apiFehler{status: http.StatusConflict, text: kodierVeraendertText})
		}
		return "", nil, misslungen(err)
	}
	neu.ID, neu.ItemID = f.ID, f.ItemID
	return beiseite, neu, nil
}

// kodierDurchlauf: Nach „fassung" liest ein Durchlauf der Bibliothek die
// neue Datei ein (sie steht schon am Titel; der Durchlauf misst sie wie
// jede andere und räumt danach auf).
func (s *Server) kodierDurchlauf(f *store.MediaFile) {
	it, err := s.st.Item(s.hintergrund(), f.ItemID)
	if err != nil {
		return
	}
	libs, _ := s.st.Libraries(s.hintergrund())
	for _, l := range libs {
		if l.ID == it.LibraryID {
			s.begleitet(func(ctx context.Context) { s.Durchlauf(ctx, l, true) })
		}
	}
}

// kodierVorbereitetesNachziehen: Vorschaubilder und Standbild hängen an
// der Fassung der Datei (Kennung, Grösse, Zeit). Anders als beim Umpacken
// ist das Bild nach dem Neu-Kodieren nicht mehr Byte für Byte dasselbe —
// aber es zeigt dieselben Szenen an denselben Stellen, solange Laufzeit
// (±1 s) und Bildgrösse gleich sind. Dann gelten Vorschaubilder und
// Standbild weiter, und das NAS spart sich das Neurechnen über den ganzen
// Film. Weicht eines ab (anderes Seitenverhältnis, beschnitten, andere
// Laufzeit), stimmen die Stellen nicht mehr: Sie bleiben mit der alten
// Kennung liegen, gelten damit als veraltet und werden im Hintergrund neu
// gerechnet. Den Untertitel-Vorrat zieht mkvKennungenNachziehen in jedem
// Fall neu (Spurnummern).
func (s *Server) kodierVorbereitetesNachziehen(alt, neu *store.MediaFile) {
	if neu == nil {
		return
	}
	gleich := alt.Width > 0 && alt.Width == neu.Width && alt.Height == neu.Height &&
		alt.DurationMS > 0 && neu.DurationMS > 0 && abs64(alt.DurationMS-neu.DurationMS) <= 1000
	if gleich {
		s.mkvKennungenNachziehen(alt, neu)
		return
	}
	if s.dataDir != "" && gueltigeKennung(alt.ID) {
		alte, _ := filepath.Glob(filepath.Join(s.untertitelVorrat(), alt.ID+"-*.vtt"))
		for _, p := range alte {
			_ = os.Remove(p)
		}
		_ = os.Remove(s.vorratVermerk(alt.ID))
	}
	s.hintergrundAnstossen()
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// codecNamen: wie die Verwaltung und das Protokoll einen Bildcodec nennen.
var codecNamen = map[string]string{
	"mpeg4": "DivX/XviD", "msmpeg4v1": "MS-MPEG4 v1", "msmpeg4v2": "MS-MPEG4 v2", "msmpeg4v3": "DivX 3",
	"wmv1": "WMV 7", "wmv2": "WMV 8", "wmv3": "WMV 9", "vc1": "VC-1", "mpeg1video": "MPEG-1",
	"mpeg2video": "MPEG-2", "h263": "H.263", "h263p": "H.263+", "flv1": "Sorenson (FLV)",
	"rv10": "RealVideo 1", "rv20": "RealVideo 2", "rv30": "RealVideo 3", "rv40": "RealVideo 4",
	"theora": "Theora", "vp6": "VP6", "vp6f": "VP6", "vp8": "VP8", "cinepak": "Cinepak",
	"indeo3": "Indeo 3", "indeo4": "Indeo 4", "indeo5": "Indeo 5", "svq1": "Sorenson 1", "svq3": "Sorenson 3",
	"mjpeg": "Motion JPEG", "h264": "H.264", "hevc": "HEVC", "av1": "AV1", "vp9": "VP9",
}

func codecName(c string) string {
	if n, ok := codecNamen[strings.ToLower(c)]; ok {
		return n
	}
	if c == "" {
		return "?"
	}
	return c
}

func zielName(z string) string {
	if z == helferapi.CodecH264 {
		return "H.264"
	}
	return "HEVC"
}

// dauerText: „45 s", „12 min", „1 h 5 min".
func dauerText(sek int) string {
	switch {
	case sek < 60:
		return strconv.Itoa(sek) + " s"
	case sek < 3600:
		return strconv.Itoa((sek+30)/60) + " min"
	}
	m := (sek + 30) / 60
	if m%60 == 0 {
		return strconv.Itoa(m/60) + " h"
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

// ---------------------------------------------------------------- Papierkorb

// kodierPapierkorbListe: was im Papierkorb liegt, je Zeile
// „Unix-Zeit<TAB>Pfad<TAB>Grösse<TAB>Änderungszeit in ns".
func (s *Server) kodierPapierkorbListe() string {
	basis := s.dataDir
	if basis == "" {
		basis = os.TempDir()
	}
	return filepath.Join(basis, "kodieren-papierkorb.liste")
}

// kodierPapierkorbVermerken trägt ein Original im Papierkorb ein — mit
// Grösse und Änderungszeit: Gelöscht wird später nur genau diese Datei.
func (s *Server) kodierPapierkorbVermerken(pfad string) {
	if pfad == "" {
		return
	}
	info, err := os.Lstat(pfad)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	k := &s.kodier
	k.papierkorbMu.Lock()
	defer k.papierkorbMu.Unlock()
	f, err := os.OpenFile(s.kodierPapierkorbListe(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%d\t%s\t%d\t%d\n", s.kodierJetzt(), pfad, info.Size(), info.ModTime().UnixNano())
}

// imPapierkorb: liegt pfad wirklich in einem Papierkorb-Ordner?
func imPapierkorb(pfad string) bool {
	return filepath.IsAbs(pfad) && filepath.Base(filepath.Dir(pfad)) == kodierPapierkorb
}

// kodierPapierkorbLeeren löscht, was länger als papierkorbTage im
// Papierkorb liegt (Hausmeister). Steht ein Pfad mehrmals in der Liste,
// zählt nur der jüngste Eintrag; und gelöscht wird nur, wenn dort noch
// dieselbe Datei liegt (Grösse und Änderungszeit). Leere Papierkorb-Ordner
// verschwinden.
func (s *Server) kodierPapierkorbLeeren(ctx context.Context) int {
	tage := s.kodierEinstellungen(ctx).PapierkorbTage
	grenze := s.kodierJetzt() - int64(tage)*86400
	k := &s.kodier
	k.papierkorbMu.Lock()
	defer k.papierkorbMu.Unlock()
	b, err := os.ReadFile(s.kodierPapierkorbListe())
	if err != nil {
		return 0
	}
	type eintrag struct {
		zeile      string
		zeit       int64
		pfad       string
		gr, zeitNs int64
		mitDatei   bool
	}
	var liste []eintrag
	juengster := map[string]int64{}
	for _, z := range strings.Split(string(b), "\n") {
		teile := strings.Split(strings.TrimSpace(z), "\t")
		if len(teile) < 2 {
			continue
		}
		t, err := strconv.ParseInt(teile[0], 10, 64)
		if err != nil || !imPapierkorb(teile[1]) {
			continue
		}
		e := eintrag{zeile: strings.TrimSpace(z), zeit: t, pfad: teile[1]}
		if len(teile) >= 4 {
			gr, e1 := strconv.ParseInt(teile[2], 10, 64)
			ns, e2 := strconv.ParseInt(teile[3], 10, 64)
			e.gr, e.zeitNs, e.mitDatei = gr, ns, e1 == nil && e2 == nil
		}
		liste = append(liste, e)
		if t >= juengster[e.pfad] {
			juengster[e.pfad] = t
		}
	}
	var bleibt []string
	erledigt := map[string]bool{}
	n := 0
	for _, e := range liste {
		if e.zeit != juengster[e.pfad] || erledigt[e.pfad] {
			continue // ein älterer Eintrag für denselben Namen: nicht mehr gültig
		}
		erledigt[e.pfad] = true
		if e.zeit > grenze {
			bleibt = append(bleibt, e.zeile)
			continue
		}
		if e.mitDatei && !gleicheDatei(e.pfad, e.gr, e.zeitNs) {
			continue // dort liegt nicht mehr das vermerkte Original
		}
		if err := os.Remove(e.pfad); err == nil || errors.Is(err, os.ErrNotExist) {
			if err == nil {
				n++
			}
			_ = os.Remove(filepath.Dir(e.pfad)) // nur, wenn leer
			continue
		}
		bleibt = append(bleibt, e.zeile) // Platte weg, keine Rechte: später noch einmal
	}
	neu := strings.Join(bleibt, "\n")
	if neu != "" {
		neu += "\n"
	}
	tmp := s.kodierPapierkorbListe() + ".neu"
	if os.WriteFile(tmp, []byte(neu), 0o600) == nil {
		_ = os.Rename(tmp, s.kodierPapierkorbListe())
	}
	if n > 0 {
		s.st.Log(ctx, "info", "umwandlung", fmt.Sprintf("Papierkorb geleert: %d alte Originale gelöscht", n))
	}
	return n
}

// kodierAufbewahren: so lange bleiben erledigte Aufträge in der Liste.
const kodierAufbewahren = 30 * 24 * time.Hour

// kodierWartung: Papierkorb leeren, alte Aufträge löschen (Hausmeister,
// nach einem Durchlauf, und beim Start).
func (s *Server) kodierWartung(ctx context.Context) {
	s.kodierPapierkorbLeeren(ctx)
	_, _ = s.st.KodierAufraeumen(ctx, s.kodierJetzt()-int64(kodierAufbewahren/time.Second))
}

// ---------------------------------------------------------------- Lease

// kodierWeckerStellen stellt den Wecker auf die nächste Lease-Frist — oder
// gar keinen, wenn kein Helfer einen Auftrag hält.
func (s *Server) kodierWeckerStellen() {
	frist, err := s.st.KodierNaechsteFrist(s.hintergrund())
	k := &s.kodier
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.wecker != nil {
		k.wecker.Stop()
		k.wecker = nil
	}
	if err != nil || frist == 0 || s.hintergrund().Err() != nil {
		return
	}
	d := time.Duration(frist+1-s.kodierJetzt()) * time.Second
	k.wecker = time.AfterFunc(max(d, time.Second), s.kodierFristen)
}

// kodierFristen: abgelaufene Leases zurück in die Warteschlange (ein
// Versuch mehr, nach dem dritten Fehler), halbe Uploads weg.
func (s *Server) kodierFristen() {
	ctx := s.hintergrund()
	if ctx.Err() != nil {
		return
	}
	ids, err := s.st.KodierAbgelaufen(ctx, s.kodierJetzt(), kodierLeaseText, kodierZuOftText)
	if err == nil && len(ids) > 0 {
		for _, id := range ids {
			s.kodierEingangWeg(id)
		}
		s.st.Log(ctx, "info", "umwandlung",
			fmt.Sprintf("%d Auftrag/Aufträge zurück in der Warteschlange (Helfer meldete sich nicht mehr)", len(ids)))
	}
	s.kodierWeckerStellen()
	if len(ids) > 0 {
		s.nasPlanen()
	}
}

// kodierenEinrichten: beim Start (UmwandlungEinrichten). Was beim
// Herunterfahren geprüft oder vom NAS gerechnet wurde, kommt zurück in die
// Warteschlange; die Leases der Helfer laufen weiter.
func (s *Server) kodierenEinrichten(ctx context.Context) {
	// Während Bobcine stand, konnte kein Helfer einen Puls loswerden: Jede
	// laufende Lease bekommt zuerst eine frische Frist.
	_ = s.st.KodierLeasesErneuern(ctx, s.kodierJetzt()+helferapi.LeaseSek)
	ids, err := s.st.KodierNachNeustart(ctx, kodierNeustartText, kodierZuOftText, s.kodierJetzt())
	if err == nil {
		for _, id := range ids {
			s.kodierEingangWeg(id)
		}
	}
	// Eingangsdateien ohne laufenden Auftrag (Absturz beim Hochladen).
	reste, _ := filepath.Glob(filepath.Join(filepath.Dir(s.kodierEingang("x")), "*.mkv"))
	for _, p := range reste {
		id := strings.TrimSuffix(filepath.Base(p), ".mkv")
		if a, err := s.st.KodierLesen(ctx, id); err != nil || !store.KodierLaeuft(a.Status) {
			_ = os.Remove(p)
		}
	}
	s.kodierWartung(ctx)
	s.kodierWeckerStellen()
	s.nasPlanen()
}
