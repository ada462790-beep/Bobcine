// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Neu kodieren in der Verwaltung (nur der Besitzer): Helfer koppeln,
// umbenennen, anhalten, entfernen; Aufträge einreihen, ordnen, neu
// starten, abbrechen; Kandidaten und Einstellungen. Die JSON-Formen stehen
// im Bauplan (docs/entwicklung/umwandlungs-helfer.md) — die
// Web-Oberfläche (web/helfer.js) liest genau diese Felder.
//
// Einreihen entscheidet je Datei: Bild alt (kodieren.BrauchtNeukodieren)
// → Kodier-Auftrag; Bild modern, aber Behälter alt (AVI mit H.264) → an
// das verlustfreie Umpacken (mkv_umpacken.go); sonst nichts.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/lizenz"
	"bobcine/internal/scan"
	"bobcine/internal/store"
	"bobcine/internal/umpacken"
)

// Schlüssel in der Tabelle setting.
const (
	einstKodierAuto       = "kodieren.auto"
	einstKodierAutoCodecs = "kodieren.auto_codecs"
	einstKodierZiel       = "kodieren.ziel"
	einstKodierQualitaet  = "kodieren.qualitaet"
	einstKodierOriginal   = "kodieren.original"
	einstKodierPapierkorb = "kodieren.papierkorb_tage"
	einstKodierNAS        = "kodieren.nas_rechnet"
)

// kodierAutoVorgabe: die Codecs, die „automatisch" ohne eigene Wahl einreiht.
var kodierAutoVorgabe = []string{"mpeg4", "msmpeg4v3", "wmv3", "mpeg2video"}

// kodierListeErledigt: so viele erledigte Aufträge zeigt die Liste.
const kodierListeErledigt = 50

// Meldungen der Verwaltung.
const (
	kodierZielWahlText      = "ziel: hevc oder h264"
	kodierOriginalWahlText  = "original: ersetzen oder fassung"
	kodierQualitaetText     = "qualitaet: 0 bis 5"
	kodierPapierkorbText    = "papierkorbTage: 1 bis 365"
	kodierNASWahlText       = "nasRechnet: nie, nachts oder immer"
	kodierCodecsText        = "autoCodecs: höchstens 40 Codec-Namen wie mpeg4 oder wmv3"
	kodierPrioritaetText    = "prioritaet: -100 bis 100"
	kodierCodecWahlText     = "codec nur zusammen mit alle und einem Codec-Namen wie mpeg4"
	kodierNichtErledigtText = "Neu starten geht nur bei gescheiterten oder abgebrochenen Aufträgen."
	kodierSchonOffenText    = "Für diese Datei gibt es schon einen offenen Auftrag."
)

// kodierEinst: die Einstellungen zum Neu-Kodieren.
type kodierEinst struct {
	Auto           bool     `json:"auto"`
	AutoCodecs     []string `json:"autoCodecs"`
	Ziel           string   `json:"ziel"`
	Qualitaet      int      `json:"qualitaet"`
	Original       string   `json:"original"`
	PapierkorbTage int      `json:"papierkorbTage"`
	NasRechnet     string   `json:"nasRechnet"`
}

func (s *Server) kodierEinstellungen(ctx context.Context) kodierEinst {
	e := kodierEinst{
		Auto:       s.st.Setting(ctx, einstKodierAuto, "0") == "1",
		Ziel:       s.st.Setting(ctx, einstKodierZiel, helferapi.CodecHEVC),
		Original:   s.st.Setting(ctx, einstKodierOriginal, "ersetzen"),
		NasRechnet: s.st.Setting(ctx, einstKodierNAS, "nachts"),
	}
	if roh := s.st.Setting(ctx, einstKodierAutoCodecs, ""); roh == "-" {
		e.AutoCodecs = []string{}
	} else if roh != "" {
		e.AutoCodecs = strings.Split(roh, ",")
	} else {
		e.AutoCodecs = append([]string(nil), kodierAutoVorgabe...)
	}
	e.Qualitaet, _ = strconv.Atoi(s.st.Setting(ctx, einstKodierQualitaet, "0"))
	e.PapierkorbTage, _ = strconv.Atoi(s.st.Setting(ctx, einstKodierPapierkorb, "14"))
	if e.PapierkorbTage < 1 {
		e.PapierkorbTage = 14
	}
	if e.Ziel != helferapi.CodecH264 {
		e.Ziel = helferapi.CodecHEVC
	}
	if e.Original != "fassung" {
		e.Original = "ersetzen"
	}
	switch e.NasRechnet {
	case "nie", "nachts", "immer":
	default:
		e.NasRechnet = "nachts"
	}
	return e
}

// adminKodierEinstellungen: GET /admin/kodieren/einstellungen.
func (s *Server) adminKodierEinstellungen(w http.ResponseWriter, r *http.Request) {
	ok(w, s.kodierEinstellungen(r.Context()))
}

var codecNameMuster = regexp.MustCompile(`^[a-z0-9_]{1,30}$`)

// adminKodierEinstellungenSetzen: PUT /admin/kodieren/einstellungen — nur, was mitkommt.
func (s *Server) adminKodierEinstellungenSetzen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Auto           *bool     `json:"auto"`
		AutoCodecs     *[]string `json:"autoCodecs"`
		Ziel           *string   `json:"ziel"`
		Qualitaet      *int      `json:"qualitaet"`
		Original       *string   `json:"original"`
		PapierkorbTage *int      `json:"papierkorbTage"`
		NasRechnet     *string   `json:"nasRechnet"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	setzen := map[string]string{}
	if in.Ziel != nil {
		if *in.Ziel != helferapi.CodecHEVC && *in.Ziel != helferapi.CodecH264 {
			fail(w, http.StatusBadRequest, kodierZielWahlText)
			return
		}
		setzen[einstKodierZiel] = *in.Ziel
	}
	if in.Original != nil {
		if *in.Original != "ersetzen" && *in.Original != "fassung" {
			fail(w, http.StatusBadRequest, kodierOriginalWahlText)
			return
		}
		setzen[einstKodierOriginal] = *in.Original
	}
	if in.Qualitaet != nil {
		if *in.Qualitaet < 0 || *in.Qualitaet > 5 {
			fail(w, http.StatusBadRequest, kodierQualitaetText)
			return
		}
		setzen[einstKodierQualitaet] = strconv.Itoa(*in.Qualitaet)
	}
	if in.PapierkorbTage != nil {
		if *in.PapierkorbTage < 1 || *in.PapierkorbTage > 365 {
			fail(w, http.StatusBadRequest, kodierPapierkorbText)
			return
		}
		setzen[einstKodierPapierkorb] = strconv.Itoa(*in.PapierkorbTage)
	}
	if in.NasRechnet != nil {
		switch *in.NasRechnet {
		case "nie", "nachts", "immer":
		default:
			fail(w, http.StatusBadRequest, kodierNASWahlText)
			return
		}
		setzen[einstKodierNAS] = *in.NasRechnet
	}
	if in.AutoCodecs != nil {
		var codecs []string
		gesehen := map[string]bool{}
		for _, c := range *in.AutoCodecs {
			c = strings.ToLower(strings.TrimSpace(c))
			if !codecNameMuster.MatchString(c) {
				fail(w, http.StatusBadRequest, kodierCodecsText)
				return
			}
			if !gesehen[c] {
				gesehen[c] = true
				codecs = append(codecs, c)
			}
		}
		if len(codecs) > 40 {
			fail(w, http.StatusBadRequest, kodierCodecsText)
			return
		}
		// Leer heisst „keiner" — nicht die Vorgabe.
		if len(codecs) == 0 {
			codecs = []string{"-"}
		}
		setzen[einstKodierAutoCodecs] = strings.Join(codecs, ",")
	}
	vorher := s.kodierEinstellungen(ctx).Auto
	if in.Auto != nil {
		setzen[einstKodierAuto] = map[bool]string{true: "1", false: "0"}[*in.Auto]
	}
	for k, v := range setzen {
		if err := s.st.SetSetting(ctx, k, v); err != nil {
			failErr(w, err)
			return
		}
	}
	// Neue Einstellungen: Das NAS erkennt seine Kodierer beim nächsten
	// Auftrag neu (etwa nach dem Freischalten von Plus).
	k := &s.kodier
	k.mu.Lock()
	k.nasErkannt, k.nasOhne = nil, nil
	k.mu.Unlock()
	// Eben eingeschaltet (oder bei laufender Automatik ein Format dazu):
	// nicht bis zum nächsten Durchlauf warten — und sagen, wie viele
	// Dateien jetzt in der Warteschlange stehen, damit man sieht, dass
	// etwas passiert.
	eingereiht := 0
	jetztAuto := s.kodierEinstellungen(ctx).Auto
	if jetztAuto && ((in.Auto != nil && *in.Auto && !vorher) || in.AutoCodecs != nil) {
		eingereiht = s.kodierAutoEinreihen(ctx, "")
	}
	s.nasPlanen()
	ok(w, kodierEinstAntwort{kodierEinst: s.kodierEinstellungen(ctx), Eingereiht: eingereiht})
}

// kodierEinstAntwort: die Einstellungen nach dem Speichern, dazu, wie viele
// Dateien die Automatik eben eingereiht hat.
type kodierEinstAntwort struct {
	kodierEinst
	Eingereiht int `json:"eingereiht"`
}

// kodierErlaubt: Stücke einer DVD, Blu-ray-Ordner und Dateien im
// Datenordner rührt das Neu-Kodieren nicht an (wie das Umpacken).
func kodierErlaubt(pfad string) bool {
	return !scan.InDatenordner(pfad) && !scan.DVDTeil(pfad) && !scan.ScheibenOrdner(pfad)
}

// kodierErlaubtListe: dasselbe für die Liste zum Anzeigen — den Datenordner
// nur nach dem Namen, ohne Verweise auf der Platte aufzulösen (siehe
// mkvDateien). Eingereiht wird nur, was kodierErlaubt besteht.
func kodierErlaubtListe(pfad string) bool {
	return !scan.InDatenordnerNachName(pfad) && !scan.DVDTeil(pfad) && !scan.ScheibenOrdner(pfad)
}

// kodierKandidatCodecs: die Bildcodecs der Mediathek, die neu kodiert
// werden sollten.
func (s *Server) kodierKandidatCodecs(ctx context.Context) ([]string, error) {
	alle, err := s.st.BildCodecs(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, c := range alle {
		if kodierBraucht(c) {
			out = append(out, c)
		}
	}
	return out, nil
}

// kodierTitel: „Der Film (1999)" oder „Serie – S01E02".
func kodierTitel(kind, titel string, jahr int, serie string, staffel, folge int) string {
	if kind == "episode" {
		if serie == "" {
			serie = titel
		}
		return fmt.Sprintf("%s – S%02dE%02d", serie, staffel, folge)
	}
	if jahr > 0 {
		return fmt.Sprintf("%s (%d)", titel, jahr)
	}
	return titel
}

// adminKodierKandidaten: GET /admin/kodieren/kandidaten.
func (s *Server) adminKodierKandidaten(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	codecs, err := s.kodierKandidatCodecs(ctx)
	if err != nil {
		failErr(w, err)
		return
	}
	dateien, err := s.st.DateienMitBildcodec(ctx, store.CodecAuswahl{Codecs: codecs})
	if err != nil {
		failErr(w, err)
		return
	}
	type codecZeile struct {
		Codec  string `json:"codec"`
		Name   string `json:"name"`
		Anzahl int    `json:"anzahl"`
		Bytes  int64  `json:"bytes"`
	}
	type dateiZeile struct {
		FileID string `json:"fileId"`
		ItemID string `json:"itemId"`
		Titel  string `json:"titel"`
		Name   string `json:"name"`
		Codec  string `json:"codec"`
		Bytes  int64  `json:"bytes"`
	}
	je := map[string]*codecZeile{}
	zeilen := []dateiZeile{}
	gesamt := 0
	for _, d := range dateien {
		if !kodierErlaubtListe(d.Pfad) {
			continue
		}
		gesamt++
		c := je[d.Codec]
		if c == nil {
			c = &codecZeile{Codec: d.Codec, Name: codecName(d.Codec)}
			je[d.Codec] = c
		}
		c.Anzahl++
		c.Bytes += d.Groesse
		if len(zeilen) < mkvZeilenGrenze {
			zeilen = append(zeilen, dateiZeile{FileID: d.FileID, ItemID: d.ItemID,
				Titel: kodierTitel(d.Kind, d.Titel, d.Jahr, d.Serie, d.Staffel, d.Folge),
				Name:  dateiName(d.Pfad), Codec: d.Codec, Bytes: d.Groesse})
		}
	}
	liste := []codecZeile{}
	for _, c := range je {
		liste = append(liste, *c)
	}
	sort.Slice(liste, func(i, j int) bool {
		if liste[i].Anzahl != liste[j].Anzahl {
			return liste[i].Anzahl > liste[j].Anzahl
		}
		return liste[i].Codec < liste[j].Codec
	})
	ok(w, map[string]any{"gesamt": gesamt, "codecs": liste, "dateien": zeilen})
}

func dateiName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// adminKodierenEinreihen: POST /admin/kodieren.
func (s *Server) adminKodierenEinreihen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FileIDs []string `json:"fileIds"`
		ItemID  string   `json:"itemId"`
		Alle    bool     `json:"alle"`
		// Codec: mit alle nur Dateien mit diesem Bildcodec („mpeg4").
		Codec    string `json:"codec"`
		Ziel     string `json:"ziel"`
		Original string `json:"original"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	in.Codec = strings.ToLower(strings.TrimSpace(in.Codec))
	if in.Codec != "" && (!in.Alle || !codecNameMuster.MatchString(in.Codec)) {
		fail(w, http.StatusBadRequest, kodierCodecWahlText)
		return
	}
	e := s.kodierEinstellungen(ctx)
	switch in.Ziel {
	case "":
		in.Ziel = e.Ziel
	case helferapi.CodecHEVC, helferapi.CodecH264:
	default:
		fail(w, http.StatusBadRequest, kodierZielWahlText)
		return
	}
	switch in.Original {
	case "":
		in.Original = e.Original
	case "ersetzen", "fassung":
	default:
		fail(w, http.StatusBadRequest, kodierOriginalWahlText)
		return
	}
	wahl := 0
	for _, b := range []bool{len(in.FileIDs) > 0, in.ItemID != "", in.Alle} {
		if b {
			wahl++
		}
	}
	if wahl != 1 || len(in.FileIDs) > 10000 {
		fail(w, http.StatusBadRequest, "entweder dateien, ein titel oder alle")
		return
	}
	if s.ff == nil || !s.ff.Available() {
		fail(w, http.StatusServiceUnavailable, "ohne FFmpeg geht das nicht")
		return
	}
	// Welche Dateien: immer aus der Datenbank — nie ein Pfad vom Gerät.
	var auswahl store.CodecAuswahl
	switch {
	case len(in.FileIDs) > 0:
		auswahl.FileIDs = in.FileIDs
	case in.ItemID != "":
		if _, err := s.visibleItem(r, in.ItemID); err != nil {
			failErr(w, err)
			return
		}
		auswahl.ItemID = in.ItemID
	case in.Codec != "":
		auswahl.Codecs = []string{in.Codec}
	default:
		codecs, err := s.kodierKandidatCodecs(ctx)
		if err != nil {
			failErr(w, err)
			return
		}
		auswahl.Codecs = codecs
	}
	dateien, err := s.st.DateienMitBildcodec(ctx, auswahl)
	if err != nil {
		failErr(w, err)
		return
	}
	if len(dateien) == 0 && !in.Alle {
		failErr(w, store.ErrNotFound)
		return
	}
	neu, umgepackt, nichts := s.kodierEinreihenDateien(ctx, dateien, in.Ziel, in.Original, false)
	writeJSON(w, http.StatusAccepted, map[string]int{"neu": neu, "umpacken": umgepackt, "nichts": nichts})
}

// kodierEinreihenDateien reiht ein, was neu kodiert werden muss, reicht
// Dateien mit modernem Bild in altem Behälter an das Umpacken weiter und
// zählt den Rest. Pfad, Grösse und Änderungszeit werden jetzt gemessen —
// daran erkennt der Austausch später, ob sich die Datei verändert hat.
func (s *Server) kodierEinreihenDateien(ctx context.Context, dateien []store.CodecDatei, ziel, original string,
	auto bool) (neu, umgepackt, nichts int) {
	var umpacken_ []store.EndungDatei
	for _, d := range dateien {
		if !kodierErlaubt(d.Pfad) {
			nichts++
			continue
		}
		switch {
		case d.Codec != "" && kodierBraucht(d.Codec):
			info, err := os.Stat(d.Pfad)
			if err != nil || !info.Mode().IsRegular() {
				nichts++
				continue
			}
			a := &store.KodierAuftrag{FileID: d.FileID, ItemID: d.ItemID, LibraryID: d.LibraryID, Pfad: d.Pfad,
				Groesse: info.Size(), MTime: info.ModTime().Unix(), Ziel: ziel, Original: original, Auto: auto,
				Von: d.Codec}
			if ja, err := s.st.KodierEinreihen(ctx, a); err == nil && ja {
				neu++
			}
		case d.Codec != "" && umpacken.Endung(d.Pfad) != "":
			umpacken_ = append(umpacken_, d.EndungDatei)
		default:
			nichts++
		}
	}
	if len(umpacken_) > 0 {
		// „fassung": das Original bleibt (in .lumen-original); „ersetzen":
		// wie beim Umpacken üblich weg, sobald die MKV geprüft ist — das
		// Bild ist ja dasselbe.
		umgepackt = s.mkvEinreihen(umpacken_, original == "fassung", false)
	}
	if neu > 0 {
		s.st.Log(ctx, "info", "umwandlung", fmt.Sprintf("Neu kodieren: %d Datei(en) eingereiht", neu))
		s.nasPlanen()
	}
	return neu, umgepackt, nichts
}

// kodierAutoEinreihen: die Regel „automatisch" (Bauweise wie vob_auto.go).
// Nach jedem Durchlauf kommen Filme und Folgen mit einem der gewählten
// Codecs in die Warteschlange — nur einmal: Hatte eine Datei schon einen
// Auftrag (auch einen gescheiterten, 30 Tage lang), oder hat ihr Titel
// schon eine Fassung mit modernem Bild („fassung"), bleibt sie draussen.
func (s *Server) kodierAutoEinreihen(ctx context.Context, libID string) int {
	e := s.kodierEinstellungen(ctx)
	if !e.Auto || s.ff == nil || !s.ff.Available() {
		return 0
	}
	var codecs []string
	for _, c := range e.AutoCodecs {
		if kodierBraucht(c) {
			codecs = append(codecs, c)
		}
	}
	if len(codecs) == 0 {
		return 0
	}
	alle, err := s.st.DateienMitBildcodec(ctx, store.CodecAuswahl{Codecs: codecs})
	if err != nil || len(alle) == 0 {
		return 0
	}
	schon, err := s.st.KodierDateienMitAuftrag(ctx)
	if err != nil {
		return 0
	}
	modern := map[string]bool{} // Titel → hat schon eine moderne Fassung
	auswahl := alle[:0]
	for _, d := range alle {
		if (libID != "" && d.LibraryID != libID) || (d.Kind != "movie" && d.Kind != "episode") || schon[d.FileID] {
			continue
		}
		m, gefragt := modern[d.ItemID]
		if !gefragt {
			dateien, _ := s.st.FilesFor(ctx, d.ItemID)
			for _, f := range dateien {
				if f.ID != d.FileID && !f.Missing && f.VideoCodec != "" && !kodierBraucht(strings.ToLower(f.VideoCodec)) {
					m = true
				}
			}
			modern[d.ItemID] = m
		}
		if !m {
			auswahl = append(auswahl, d)
		}
	}
	if len(auswahl) == 0 {
		return 0
	}
	n, _, _ := s.kodierEinreihenDateien(ctx, auswahl, e.Ziel, e.Original, true)
	return n
}

// kodierAuftragJSON: eine Zeile von GET /admin/kodieren.
type kodierAuftragJSON struct {
	ID         string  `json:"id"`
	FileID     string  `json:"fileId"`
	ItemID     string  `json:"itemId"`
	Titel      string  `json:"titel"`
	Name       string  `json:"name"`
	Von        string  `json:"von"`
	Ziel       string  `json:"ziel"`
	Original   string  `json:"original"`
	Status     string  `json:"status"`
	Anteil     float64 `json:"anteil"`
	RestSek    int     `json:"restSek"`
	Helfer     string  `json:"helfer"`
	Verfahren  string  `json:"verfahren"`
	Fehler     string  `json:"fehler"`
	Prioritaet int     `json:"prioritaet"`
	Erstellt   int64   `json:"erstellt"`
	// Versuche: so oft ist der Auftrag schon gescheitert und kam zurück
	// (Fehler sagt dann, warum der letzte Versuch scheiterte).
	Versuche int `json:"versuche"`
}

// adminKodieren: GET /admin/kodieren.
func (s *Server) adminKodieren(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	zeilen, err := s.st.KodierListe(ctx, kodierListeErledigt)
	if err != nil {
		failErr(w, err)
		return
	}
	out := []kodierAuftragJSON{}
	for _, z := range zeilen {
		helfer := z.HelferName
		if z.HelferID == store.NASHelfer {
			helfer = "NAS"
		}
		out = append(out, kodierAuftragJSON{ID: z.ID, FileID: z.FileID, ItemID: z.ItemID,
			Titel: kodierTitel(z.Kind, z.Titel, z.Jahr, z.Serie, z.Staffel, z.Folge), Name: dateiName(z.Pfad),
			Von: z.Von, Ziel: z.Ziel, Original: z.Original, Status: z.Status, Anteil: z.Anteil, RestSek: z.RestSek,
			Helfer: helfer, Verfahren: z.Verfahren, Fehler: kodierFehlerAnzeigen(w, z.Fehler),
			Prioritaet: z.Prioritaet, Erstellt: z.Erstellt, Versuche: z.Versuche})
	}
	z, err := s.st.KodierZaehler(ctx)
	if err != nil {
		failErr(w, err)
		return
	}
	laeuft := 0
	for st, n := range z {
		if store.KodierLaeuft(st) {
			laeuft += n
		}
	}
	ok(w, map[string]any{"auftraege": out, "zaehler": map[string]int{
		"wartet": z[store.KodierWartet], "laeuft": laeuft, "fertig": z[store.KodierFertig], "fehler": z[store.KodierFehler]},
		"schreibgeschuetzt": s.kodierSchreibgeschuetzt(ctx)})
}

// Schreibprobe: Darf Bobcine in den Ordnern der Bibliotheken schreiben?
// Sonst rechnet ein Helfer stundenlang, und am Ende lässt sich der Film
// nicht einsetzen (Medien mit :ro eingebunden, NAS-Gruppe nur mit
// Leserecht). Gemerkt für ein paar Minuten — die Seite fragt oft.
var schreibprobe struct {
	mu  sync.Mutex
	bis map[string]time.Time
	ok  map[string]bool
}

const schreibprobeDauer = 5 * time.Minute

// ordnerBeschreibbar legt eine versteckte Probedatei an und löscht sie
// gleich wieder. Nur ein klares „schreibgeschützt" oder „keine Rechte"
// zählt; fehlt der Ordner (Platte weg), sagt das der Scan.
func ordnerBeschreibbar(dir string) bool {
	f, err := os.CreateTemp(dir, ".bobcine-schreibprobe-*")
	if err != nil {
		return !(errors.Is(err, syscall.EROFS) || errors.Is(err, os.ErrPermission))
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// kodierSchreibgeschuetzt: die Namen der Bibliotheken, in deren Ordner
// Bobcine nicht schreiben darf.
func (s *Server) kodierSchreibgeschuetzt(ctx context.Context) []string {
	libs, err := s.st.Libraries(ctx)
	out := []string{}
	if err != nil {
		return out
	}
	jetzt := time.Now()
	schreibprobe.mu.Lock()
	defer schreibprobe.mu.Unlock()
	if schreibprobe.bis == nil {
		schreibprobe.bis, schreibprobe.ok = map[string]time.Time{}, map[string]bool{}
	}
	for _, l := range libs {
		if l.Path == "" {
			continue
		}
		if jetzt.After(schreibprobe.bis[l.Path]) {
			schreibprobe.ok[l.Path] = ordnerBeschreibbar(l.Path)
			schreibprobe.bis[l.Path] = jetzt.Add(schreibprobeDauer)
		}
		if !schreibprobe.ok[l.Path] {
			out = append(out, l.Name)
		}
	}
	return out
}

// adminKodierAendern: PATCH /admin/kodieren/{id} {"prioritaet": 1}.
func (s *Server) adminKodierAendern(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Prioritaet *int `json:"prioritaet"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Prioritaet == nil || *in.Prioritaet < -100 || *in.Prioritaet > 100 {
		fail(w, http.StatusBadRequest, kodierPrioritaetText)
		return
	}
	if err := s.st.KodierPrioritaet(r.Context(), r.PathValue("id"), *in.Prioritaet, s.kodierJetzt()); err != nil {
		failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminKodierNeu: POST /admin/kodieren/{id}/neu.
func (s *Server) adminKodierNeu(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.st.KodierNeuStarten(r.Context(), id, s.kodierJetzt())
	switch {
	case errors.Is(err, store.ErrKodierNichtErledigt):
		fail(w, http.StatusConflict, kodierNichtErledigtText)
		return
	case errors.Is(err, store.ErrKodierSchonOffen):
		fail(w, http.StatusConflict, kodierSchonOffenText)
		return
	case err != nil:
		failErr(w, err)
		return
	}
	// Ein neuer Anlauf: Vielleicht hat der Helfer inzwischen ein neueres FFmpeg.
	k := &s.kodier
	k.mu.Lock()
	delete(k.nichtBei, id)
	k.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
	s.nasPlanen()
}

// adminKodierEntfernen: DELETE /admin/kodieren/{id} — abbrechen (wartet,
// läuft) bzw. aus der Liste entfernen (erledigt). Ein Helfer erfährt es
// beim nächsten Puls (weiter=false).
func (s *Server) adminKodierEntfernen(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a, err := s.st.KodierLesen(ctx, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	if store.KodierErledigt(a.Status) {
		if err := s.st.KodierLoeschen(ctx, a.ID); err != nil {
			failErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, err := s.st.KodierStatus(ctx, a.ID, "", store.KodierAbgebrochen, "", s.kodierJetzt()); err != nil {
		failErr(w, err)
		return
	}
	s.kodierEingangWeg(a.ID)
	k := &s.kodier
	k.mu.Lock()
	if k.nasAuftrag == a.ID && k.nasAbbrechen != nil {
		k.nasAbbrechen()
	}
	k.mu.Unlock()
	s.st.Log(ctx, "info", "umwandlung", "Neu kodieren abgebrochen")
	s.kodierWeckerStellen()
	w.WriteHeader(http.StatusNoContent)
}

// helferJSONZeile: ein Helfer in GET /admin/helfer.
type helferJSONZeile struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	System       string               `json:"system"`
	Version      string               `json:"version"`
	Docker       bool                 `json:"docker"`
	Online       bool                 `json:"online"`
	Zuletzt      int64                `json:"zuletzt"`
	Pausiert     bool                 `json:"pausiert"`
	PausiertHier bool                 `json:"pausiertHier"`
	Grund        string               `json:"grund"`
	Gewaehlt     string               `json:"gewaehlt"`
	Kodierer     []helferapi.Kodierer `json:"kodierer"`
	// Fehlversuche: Grafikkarten, die da sind, aber nicht kodieren (Grund).
	Fehlversuche []helferapi.Fehlversuch `json:"fehlversuche"`
	Auftrag      string                  `json:"auftrag"`
}

// adminHelfer: GET /admin/helfer.
func (s *Server) adminHelfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	liste, err := s.st.HelferListe(ctx)
	if err != nil {
		failErr(w, err)
		return
	}
	jetzt := s.kodierJetzt()
	out := []helferJSONZeile{}
	for i := range liste {
		h := &liste[i]
		f := helferFaehigkeiten(h)
		z := helferJSONZeile{ID: h.ID, Name: h.Name, System: f.System, Version: f.Version, Docker: f.Docker,
			Online: helferOnline(h, jetzt), Zuletzt: h.Zuletzt, Pausiert: h.PausiertHier || h.PausiertDort,
			PausiertHier: h.PausiertHier, Grund: h.Grund, Gewaehlt: f.Gewaehlt, Kodierer: f.Kodierer, Fehlversuche: f.Fehlversuche}
		if z.Kodierer == nil {
			z.Kodierer = []helferapi.Kodierer{}
		}
		if z.Fehlversuche == nil {
			z.Fehlversuche = []helferapi.Fehlversuch{}
		}
		if a, err := s.st.KodierLaufendVon(ctx, h.ID); err == nil && a != nil {
			z.Auftrag = a.ID
		}
		out = append(out, z)
	}
	ok(w, map[string]any{"helfer": out, "plus": s.darf(lizenz.Helfer)})
}

// adminHelferCode: POST /admin/helfer/code — ein Kopplungscode, 10 Minuten gültig.
func (s *Server) adminHelferCode(w http.ResponseWriter, r *http.Request) {
	c, bis := s.kodierCodeAusstellen()
	ok(w, map[string]any{"code": codeAnzeige(c), "gueltigBis": bis.Unix()})
}

// adminHelferAendern: PATCH /admin/helfer/{id} {"name": "…"} und/oder {"pausiert": true}.
func (s *Server) adminHelferAendern(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     *string `json:"name"`
		Pausiert *bool   `json:"pausiert"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	if _, err := s.st.HelferLesen(ctx, id); err != nil {
		failErr(w, err)
		return
	}
	if in.Name != nil {
		n := helferName(*in.Name)
		if n == "" || len([]rune(strings.TrimSpace(*in.Name))) > helferNameMax {
			fail(w, http.StatusBadRequest, helferNameText)
			return
		}
		if err := s.st.HelferUmbenennen(ctx, id, n); err != nil {
			failErr(w, err)
			return
		}
	}
	if in.Pausiert != nil {
		if err := s.st.HelferPausieren(ctx, id, *in.Pausiert); err != nil {
			failErr(w, err)
			return
		}
		s.nasPlanen()
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminHelferEntfernen: DELETE /admin/helfer/{id}.
func (s *Server) adminHelferEntfernen(w http.ResponseWriter, r *http.Request) {
	if err := s.helferEntfernen(r.Context(), r.PathValue("id")); err != nil {
		failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
