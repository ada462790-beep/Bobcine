// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Umwandlungs-Helfer: Dieser PC rechnet für einen Bobcine-Server alte
// Filme neu (DivX/XviD, MPEG-2, WMV …), am liebsten mit der Grafikkarte.
// Bauplan: docs/entwicklung/umwandlungs-helfer.md, Abschnitt
// „Helfer-Programm bobcine-helfer".
//
// Die App rechnet nicht selbst. Sie bringt bobcine-helfer.exe mit (dazu
// ffmpeg.exe und ffprobe.exe, alles neben Bobcine.exe), schreibt dessen
// Konfiguration nach %LOCALAPPDATA%\Bobcine\Helfer\helfer.json, startet
// ihn als Kindprozess ohne Konsolenfenster und liest seinen Stand aus
// <konfig>.stand.json. Pause, Zeitfenster und Verfahren steuert sie nur
// über die Konfiguration — der Helfer liest sie bei jeder Änderung neu.
//
// Entscheidung „Infobereich": Bobcine für Windows hat kein Symbol im
// Infobereich (Tray), und dafür gibt es hier auch keines. Ein Tray-Symbol
// wäre eine zweite Oberfläche mit eigenem Lebenslauf (Fenster zu, App
// läuft weiter, Beenden nur über das Symbol) — das ändert, wie sich die
// ganze App verhält, und gehört in einen eigenen Schritt. Darum gilt:
// Der Helfer läuft, solange die App läuft. Fenster zu heisst App beendet,
// und der Helfer hört sauber auf (Strg+Pause, er gibt seinen Auftrag
// zurück). Wer den PC durchgehend helfen lassen will, schaltet „Mit
// Windows starten" ein: Dann startet die App bei der Anmeldung minimiert
// in der Taskleiste (--hintergrund), ohne sich nach vorn zu drängen.
//
// Entscheidung „Pause beim Abspielen": Spielt der eigene Player (mpv)
// einen Film, setzt die App in der Konfiguration das eigene Feld
// pauseWiedergabe — nicht pausiert. pausiert gehört allein dem Menschen
// („Pausieren" auf der Seite der App); so kann das Ende eines Films nie
// eine Pause von Hand aufheben, und eine Pause von Hand nie das Ende
// eines Films abwarten müssen. Der Helfer ruht, wenn eines der beiden
// gesetzt ist, und meldet dann den Grund „hand" bzw. „wiedergabe".
// Stürzt die App mitten im Film ab, nimmt der nächste Start das Feld
// zurück.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- Konfiguration

// HelferZeitfenster: nur in dieser Zeit arbeiten (über Mitternacht erlaubt).
type HelferZeitfenster struct {
	An  bool   `json:"an"`
	Von string `json:"von"`
	Bis string `json:"bis"`
}

// HelferKonfig: was die App in helfer.json liest und schreibt. Felder, die
// sie nicht kennt (das Helfer-Programm kann eigene haben), bleiben beim
// Schreiben erhalten (konfigSchreiben).
type HelferKonfig struct {
	Server            string            `json:"server"`
	HelferID          string            `json:"helferId"`
	Schluessel        string            `json:"schluessel"`
	Name              string            `json:"name"`
	Arbeitsordner     string            `json:"arbeitsordner"`
	Verfahren         string            `json:"verfahren"`
	FFmpeg            string            `json:"ffmpeg"`
	FFprobe           string            `json:"ffprobe"`
	Zeitfenster       HelferZeitfenster `json:"zeitfenster"`
	PauseBeiBenutzung bool              `json:"pauseBeiBenutzung"`
	PauseBeiVollbild  bool              `json:"pauseBeiVollbild"`
	// Pausiert: von Hand angehalten (Seite der App). Nur der Mensch setzt
	// und löscht es.
	Pausiert bool `json:"pausiert"`
	// PauseWiedergabe (neu, nicht im ersten Bauplan): Der eigene Player der
	// App spielt gerade einen Film. Setzt und löscht nur die App; der
	// Helfer ruht, solange es gesetzt ist (Grund „wiedergabe").
	PauseWiedergabe bool `json:"pauseWiedergabe"`
}

// Gekoppelt: der Helfer hat einen Schlüssel für einen Server.
func (k HelferKonfig) Gekoppelt() bool {
	return k.Server != "" && k.HelferID != "" && k.Schluessel != ""
}

// konfigVorgabe: so fängt ein neuer Helfer an (wie im Bauplan).
func konfigVorgabe(arbeitsordner string) HelferKonfig {
	return HelferKonfig{Arbeitsordner: arbeitsordner, Verfahren: "auto",
		Zeitfenster: HelferZeitfenster{Von: "22:00", Bis: "07:00"}, PauseBeiVollbild: true}
}

// konfigLesen liest helfer.json. Fehlt die Datei, kommt vorgabe zurück.
// roh enthält alle Felder der Datei, auch die unbekannten.
func konfigLesen(pfad string, vorgabe HelferKonfig) (HelferKonfig, map[string]json.RawMessage, error) {
	k := vorgabe
	roh := map[string]json.RawMessage{}
	b, err := os.ReadFile(pfad)
	if errors.Is(err, os.ErrNotExist) {
		return k, roh, nil
	}
	if err != nil {
		return k, roh, err
	}
	if err := json.Unmarshal(b, &roh); err != nil {
		return k, map[string]json.RawMessage{}, err
	}
	if err := json.Unmarshal(b, &k); err != nil {
		return k, roh, err
	}
	return k, roh, nil
}

// konfigSchreiben legt k über roh (die Felder, die schon in der Datei
// standen) und schreibt das Ganze atomar, nur für den Benutzer lesbar.
func konfigSchreiben(pfad string, k HelferKonfig, roh map[string]json.RawMessage) error {
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	neu := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &neu); err != nil {
		return err
	}
	ganz := map[string]json.RawMessage{}
	for n, v := range roh {
		ganz[n] = v
	}
	for n, v := range neu {
		ganz[n] = v
	}
	return jsonSchreiben(pfad, ganz)
}

var uhrzeitMuster = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// gueltigeUhrzeit: „HH:MM", 00:00 bis 23:59.
func gueltigeUhrzeit(s string) bool { return uhrzeitMuster.MatchString(s) }

// ---------------------------------------------------------------- Stand

// HelferKodierer: ein Verfahren, das der Helfer erkannt hat (wie
// helferapi.Kodierer im Server-Modul).
type HelferKodierer struct {
	Verfahren string   `json:"verfahren"`
	Geraet    string   `json:"geraet,omitempty"`
	Codecs    []string `json:"codecs"`
	Tempo     float64  `json:"tempo,omitempty"`
}

// HelferFehlversuch: eine Grafikkarte, die da ist, aber beim
// Probe-Kodieren scheiterte (wie helferapi.Fehlversuch im Server-Modul).
type HelferFehlversuch struct {
	Verfahren string `json:"verfahren"`
	Geraet    string `json:"geraet,omitempty"`
	Grund     string `json:"grund"`
	Treiber   string `json:"treiber,omitempty"`
	Text      string `json:"text,omitempty"`
}

// HelferAuftragStand: der Auftrag, an dem der Helfer gerade rechnet. Ohne
// Titel — den kennt der Helfer nicht.
type HelferAuftragStand struct {
	ID        string  `json:"id"`
	Titel     string  `json:"titel,omitempty"` // vom Server, nur zur Anzeige
	Schritt   string  `json:"schritt"`
	Anteil    float64 `json:"anteil"`
	RestSek   int     `json:"restSek"`
	Verfahren string  `json:"verfahren"`
}

// HelferZuletzt: der zuletzt abgeschlossene Auftrag.
type HelferZuletzt struct {
	Titel  string `json:"titel,omitempty"`
	Zeit   int64  `json:"zeit"`
	Ok     bool   `json:"ok"`
	Fehler string `json:"fehler,omitempty"`
}

// HelferStand: was der Helfer höchstens jede Sekunde nach
// <konfig>.stand.json schreibt.
type HelferStand struct {
	Zustand   string           `json:"zustand"` // bereit, arbeitet, pausiert, getrennt, entkoppelt
	Grund     string           `json:"grund"`
	Verbunden bool             `json:"verbunden"`
	Server    string           `json:"server"`
	Name      string           `json:"name"`
	Kodierer  []HelferKodierer `json:"kodierer"`
	Gewaehlt  string           `json:"gewaehlt"`
	// Fehlversuche: Karten, die nicht kodieren konnten, mit Grund.
	Fehlversuche []HelferFehlversuch `json:"fehlversuche,omitempty"`
	Auftrag      *HelferAuftragStand `json:"auftrag"`
	Fehler       string              `json:"fehler"`
	Zuletzt      *HelferZuletzt      `json:"zuletzt,omitempty"`
	FertigHeute  int                 `json:"fertigHeute,omitempty"`
	HeuteTag     string              `json:"heuteTag,omitempty"`
	Zeit         int64               `json:"zeit"`
}

// standPfade: wo der Stand liegt. Der Bauplan sagt „<konfig>.stand.json" —
// gemeint ist die Konfigurationsdatei mit angehängtem .stand.json
// (helfer.json.stand.json). Zur Sicherheit auch helfer.stand.json.
func standPfade(konfig string) []string {
	return []string{konfig + ".stand.json", strings.TrimSuffix(konfig, ".json") + ".stand.json"}
}

// standLesen liest den neuesten Stand. ok=false: keiner da oder unlesbar.
func standLesen(konfig string) (HelferStand, bool) {
	var beste HelferStand
	ok := false
	for _, p := range standPfade(konfig) {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var s HelferStand
		if json.Unmarshal(b, &s) != nil || s.Zustand == "" {
			continue
		}
		if !ok || s.Zeit > beste.Zeit {
			beste, ok = s, true
		}
	}
	return beste, ok
}

// standAlt: Der Helfer schreibt mindestens alle paar Sekunden; ein Stand,
// der älter ist als das, stammt von einem Lauf, der nicht mehr lebt.
const standFrist = 20 * time.Second

func standAlt(s HelferStand, jetzt time.Time) bool {
	return s.Zeit == 0 || jetzt.Sub(time.Unix(s.Zeit, 0)) > standFrist
}

// pauseAnzeige: ob der Helfer ruht, und warum — so, wie die App es zeigt.
// Die Konfiguration geht vor (sie gilt sofort, der Stand kommt erst beim
// nächsten Schreiben nach): erst die Pause von Hand, dann die Wiedergabe,
// dann, was der Helfer selbst meldet (Zeitfenster, Benutzung …).
func pauseAnzeige(k HelferKonfig, s *HelferStand) (bool, string) {
	switch {
	case k.Pausiert:
		return true, "hand"
	case k.PauseWiedergabe:
		return true, "wiedergabe"
	case s != nil && s.Zustand == "pausiert":
		return true, s.Grund
	}
	return false, ""
}

// ---------------------------------------------------------------- Neustart

// neustartAbstand: wie lange nach dem n-ten Absturz in Folge gewartet
// wird — 2 s, 4 s, 8 s … höchstens 5 Minuten.
func neustartAbstand(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	d := 2 * time.Second
	for i := 1; i < n && d < 5*time.Minute; i++ {
		d *= 2
	}
	if d > 5*time.Minute {
		d = 5 * time.Minute
	}
	return d
}

// Lief der Helfer so lange, zählt ein Absturz wieder als erster.
const stabilNach = 2 * time.Minute

// ---------------------------------------------------------------- System

// helferProzess: ein laufender bobcine-helfer.
type helferProzess interface {
	// Warten kehrt zurück, wenn der Prozess endet.
	Warten() error
	// Anhalten bittet um ein sauberes Ende (Strg+Pause), wartet höchstens
	// frist und beendet den Prozess sonst hart.
	Anhalten(frist time.Duration)
}

// helferSystem: was vom Betriebssystem abhängt (helfer_windows.go; in den
// Tests eine Attrappe).
type helferSystem interface {
	Starten(exe string, args []string, protokoll string) (helferProzess, error)
	Ausfuehren(ctx context.Context, exe string, args []string) (string, error)
	AutostartLesen() bool
	AutostartSetzen(an bool) error
}

// ---------------------------------------------------------------- Dienst

// helferAppDatei: was nur die App wissen muss (%APPDATA%\Bobcine\helfer.json
// wäre verwechselbar, darum ein eigener Name).
type helferAppDatei struct {
	An bool `json:"an"`
}

// HelferDienst verwaltet den Helfer dieses PCs.
type HelferDienst struct {
	sys      helferSystem
	appPfad  string // %APPDATA%\Bobcine\helfer-app.json
	ordner   string // %LOCALAPPDATA%\Bobcine\Helfer
	konfig   string // …\Helfer\helfer.json
	programm string // bobcine-helfer.exe
	jetzt    func() time.Time
	abstand  func(n int) time.Duration // bis zum Neustart nach dem n-ten Absturz

	// schreibMu: immer nur ein Lesen-Ändern-Schreiben der Konfiguration
	// zugleich (Seite und Player ändern sie nebeneinander).
	schreibMu sync.Mutex

	mu         sync.Mutex
	an         bool
	stopp      chan struct{} // offen, solange der Aufseher läuft
	fertig     chan struct{}
	laeuft     bool // gerade ein Prozess da
	abstuerze  int
	wiedergabe bool // was zuletzt gemeldet wurde
}

func neuerHelferDienst(sys helferSystem, ordner, lokal, programm string) *HelferDienst {
	d := &HelferDienst{sys: sys, appPfad: filepath.Join(ordner, "helfer-app.json"),
		ordner: filepath.Join(lokal, "Helfer"), programm: programm, jetzt: time.Now, abstand: neustartAbstand}
	d.konfig = filepath.Join(d.ordner, "helfer.json")
	var a helferAppDatei
	_ = jsonLesen(d.appPfad, &a)
	d.an = a.An
	return d
}

// helferProgramm: bobcine-helfer.exe neben Bobcine.exe; BOBCINE_HELFER
// nimmt eine andere (beim Entwickeln).
func helferProgramm() string {
	if p := umgebung("BOBCINE_HELFER"); p != "" {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return "bobcine-helfer.exe"
	}
	return filepath.Join(filepath.Dir(exe), "bobcine-helfer.exe")
}

func (d *HelferDienst) vorhanden() bool {
	st, err := os.Stat(d.programm)
	return err == nil && !st.IsDir()
}

func (d *HelferDienst) lesen() (HelferKonfig, map[string]json.RawMessage, error) {
	return konfigLesen(d.konfig, konfigVorgabe(d.ordner))
}

// aendern liest die Konfiguration frisch, ändert sie und schreibt sie nur,
// wenn sich etwas geändert hat.
func (d *HelferDienst) aendern(f func(*HelferKonfig)) (HelferKonfig, error) {
	d.schreibMu.Lock()
	defer d.schreibMu.Unlock()
	k, roh, err := d.lesen()
	if err != nil {
		return k, err
	}
	vorher := k
	f(&k)
	if k == vorher {
		return k, nil
	}
	return k, konfigSchreiben(d.konfig, k, roh)
}

// werkzeugeSetzen: ffmpeg.exe und ffprobe.exe neben dem Helfer, wenn nichts
// anderes eingetragen ist.
func (d *HelferDienst) werkzeugeSetzen(k *HelferKonfig) {
	dir := filepath.Dir(d.programm)
	for _, w := range []struct {
		feld *string
		name string
	}{{&k.FFmpeg, "ffmpeg.exe"}, {&k.FFprobe, "ffprobe.exe"}} {
		if *w.feld != "" {
			continue
		}
		if p := filepath.Join(dir, w.name); dateiDa(p) {
			*w.feld = p
		}
	}
}

func dateiDa(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Starten: beim Start der App. Räumt eine liegengebliebene Wiedergabe-
// Pause weg (Absturz mitten im Film) und startet den Helfer, wenn er an
// und gekoppelt ist.
func (d *HelferDienst) Starten() {
	if k, _, err := d.lesen(); err == nil && k.PauseWiedergabe {
		if _, err := d.aendern(func(k *HelferKonfig) { k.PauseWiedergabe = false }); err != nil {
			log.Printf("Helfer: Konfiguration: %v", err)
		}
	}
	d.mu.Lock()
	an := d.an
	d.mu.Unlock()
	if an {
		d.aufseherStarten()
	}
}

// Beenden: beim Ende der App. Wartet, bis der Helfer weg ist.
func (d *HelferDienst) Beenden() { d.aufseherStoppen() }

func (d *HelferDienst) aufseherStarten() {
	k, _, err := d.lesen()
	if err != nil || !k.Gekoppelt() || !d.vorhanden() {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopp != nil {
		return
	}
	d.stopp, d.fertig = make(chan struct{}), make(chan struct{})
	d.abstuerze = 0
	go d.aufseher(d.stopp, d.fertig)
}

func (d *HelferDienst) aufseherStoppen() {
	d.mu.Lock()
	stopp, fertig := d.stopp, d.fertig
	d.stopp, d.fertig = nil, nil
	d.mu.Unlock()
	if stopp == nil {
		return
	}
	close(stopp)
	<-fertig
}

// aufseher startet den Helfer und startet ihn nach einem Absturz mit
// wachsendem Abstand neu — bis stopp zugeht.
func (d *HelferDienst) aufseher(stopp, fertig chan struct{}) {
	defer close(fertig)
	args := []string{"laufen", "--konfig", d.konfig}
	protokoll := filepath.Join(d.ordner, "helfer.log")
	for {
		beginn := d.jetzt()
		p, err := d.sys.Starten(d.programm, args, protokoll)
		if err == nil {
			d.setzeLaeuft(true)
			ende := make(chan error, 1)
			go func() { ende <- p.Warten() }()
			select {
			case <-stopp:
				p.Anhalten(15 * time.Second)
				<-ende
				d.setzeLaeuft(false)
				log.Printf("Helfer: beendet")
				return
			case err = <-ende:
				d.setzeLaeuft(false)
			}
		}
		// Schlüssel widerrufen (in der Verwaltung entfernt): nicht immer
		// wieder starten — die Seite zeigt es, und Koppeln fängt neu an.
		if s, ok := standLesen(d.konfig); ok && s.Zustand == "entkoppelt" {
			log.Printf("Helfer: auf dem Server entfernt, startet nicht neu")
			d.mu.Lock()
			if d.stopp == stopp {
				d.stopp, d.fertig = nil, nil
			}
			d.mu.Unlock()
			return
		}
		d.mu.Lock()
		if d.jetzt().Sub(beginn) > stabilNach {
			d.abstuerze = 0
		}
		d.abstuerze++
		n := d.abstuerze
		d.mu.Unlock()
		warte := d.abstand(n)
		log.Printf("Helfer: beendet (%v), neuer Start in %s", err, warte)
		select {
		case <-stopp:
			return
		case <-time.After(warte):
		}
	}
}

func (d *HelferDienst) setzeLaeuft(an bool) {
	d.mu.Lock()
	d.laeuft = an
	d.mu.Unlock()
}

// WiedergabeSetzen: Der eigene Player spielt (an) oder nicht mehr. Nur
// pauseWiedergabe ändert sich, nie die Pause von Hand.
//
// Kommen Start und Ende schnell nacheinander, schreibt jeder Aufruf den
// dann gültigen Wert (gelesen unter schreibMu) — der letzte gewinnt, nie
// ein veralteter.
func (d *HelferDienst) WiedergabeSetzen(an bool) {
	if d.wiedergabeMerken(an) {
		d.wiedergabeSchreiben()
	}
}

// wiedergabeMerken hält fest, was gilt (sofort, im Thread des Aufrufers);
// true, wenn sich etwas geändert hat.
func (d *HelferDienst) wiedergabeMerken(an bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.wiedergabe == an {
		return false
	}
	d.wiedergabe = an
	return true
}

// wiedergabeSchreiben schreibt, was jetzt gilt, in die Konfiguration.
func (d *HelferDienst) wiedergabeSchreiben() {
	if _, err := d.aendern(func(k *HelferKonfig) {
		if !k.Gekoppelt() {
			return
		}
		d.mu.Lock()
		k.PauseWiedergabe = d.wiedergabe
		d.mu.Unlock()
	}); err != nil {
		log.Printf("Helfer: Pause beim Abspielen: %v", err)
	}
}

// ---------------------------------------------------------------- Seite

// HelferAnsicht: was die eingebaute Seite zeigt.
type HelferAnsicht struct {
	Vorhanden   bool              `json:"vorhanden"`
	An          bool              `json:"an"`
	Gekoppelt   bool              `json:"gekoppelt"`
	Server      string            `json:"server"`
	Name        string            `json:"name"`
	Laeuft      bool              `json:"laeuft"`
	Abstuerze   int               `json:"abstuerze"`
	Pausiert    bool              `json:"pausiert"`
	Grund       string            `json:"grund"`
	HandPause   bool              `json:"handPause"`
	Stand       *HelferStand      `json:"stand"`
	StandAlt    bool              `json:"standAlt"`
	Zeitfenster HelferZeitfenster `json:"zeitfenster"`
	Benutzung   bool              `json:"pauseBeiBenutzung"`
	Vollbild    bool              `json:"pauseBeiVollbild"`
	Verfahren   string            `json:"verfahren"`
	Ordner      string            `json:"arbeitsordner"`
	Autostart   bool              `json:"autostart"`
	Rechner     string            `json:"rechner"`
}

func (d *HelferDienst) Ansicht() HelferAnsicht {
	k, _, _ := d.lesen()
	d.mu.Lock()
	a := HelferAnsicht{An: d.an, Laeuft: d.laeuft, Abstuerze: d.abstuerze}
	d.mu.Unlock()
	a.Vorhanden = d.vorhanden()
	a.Gekoppelt = k.Gekoppelt()
	a.Server, a.Name = k.Server, k.Name
	a.Zeitfenster, a.Benutzung, a.Vollbild = k.Zeitfenster, k.PauseBeiBenutzung, k.PauseBeiVollbild
	a.Verfahren, a.Ordner, a.HandPause = k.Verfahren, k.Arbeitsordner, k.Pausiert
	if s, ok := standLesen(d.konfig); ok {
		a.Stand = &s
		a.StandAlt = standAlt(s, d.jetzt())
	}
	var st *HelferStand
	if a.Stand != nil && !a.StandAlt {
		st = a.Stand
	}
	a.Pausiert, a.Grund = pauseAnzeige(k, st)
	a.Autostart = d.sys.AutostartLesen()
	a.Rechner, _ = os.Hostname()
	return a
}

// HelferAenderung: was die Seite ändern will; nil = bleibt.
type HelferAenderung struct {
	An                *bool              `json:"an"`
	Pausiert          *bool              `json:"pausiert"`
	Zeitfenster       *HelferZeitfenster `json:"zeitfenster"`
	PauseBeiBenutzung *bool              `json:"pauseBeiBenutzung"`
	PauseBeiVollbild  *bool              `json:"pauseBeiVollbild"`
	Verfahren         *string            `json:"verfahren"`
	Arbeitsordner     *string            `json:"arbeitsordner"`
	Autostart         *bool              `json:"autostart"`
}

var verfahrenErlaubt = map[string]bool{"auto": true, "nvenc": true, "qsv": true, "amf": true, "vaapi": true, "software": true}

// Fehlercodes für die Seite (seite.js übersetzt sie).
const (
	fehlerHelferFehlt   = "helfer_fehlt"
	fehlerCodeUngueltig = "code_ungueltig"
	fehlerPlusNoetig    = "plus_noetig"
	fehlerVeraltet      = "veraltet"
	fehlerHelferZeit    = "zeit"
	fehlerBremse        = "bremse" // 429: zu viele Versuche, später noch einmal
	fehlerHelfer        = "helfer_fehler"
	fehlerEingabe       = "eingabe"
)

func (d *HelferDienst) Aendern(a HelferAenderung) error {
	if a.Zeitfenster != nil && (!gueltigeUhrzeit(a.Zeitfenster.Von) || !gueltigeUhrzeit(a.Zeitfenster.Bis)) {
		return codeFehler{fehlerEingabe}
	}
	if a.Verfahren != nil && !verfahrenErlaubt[*a.Verfahren] {
		return codeFehler{fehlerEingabe}
	}
	if a.Arbeitsordner != nil {
		o := strings.TrimSpace(*a.Arbeitsordner)
		if o == "" || !filepath.IsAbs(o) {
			return codeFehler{fehlerEingabe}
		}
		*a.Arbeitsordner = filepath.Clean(o)
	}
	if a.Autostart != nil {
		if err := d.sys.AutostartSetzen(*a.Autostart); err != nil {
			log.Printf("Helfer: Mit Windows starten: %v", err)
			return codeFehler{fehlerUnbekannt}
		}
	}
	konfigAendern := a.Pausiert != nil || a.Zeitfenster != nil || a.PauseBeiBenutzung != nil ||
		a.PauseBeiVollbild != nil || a.Verfahren != nil || a.Arbeitsordner != nil
	if konfigAendern {
		if _, err := d.aendern(func(k *HelferKonfig) {
			if a.Pausiert != nil {
				k.Pausiert = *a.Pausiert
			}
			if a.Zeitfenster != nil {
				k.Zeitfenster = *a.Zeitfenster
			}
			if a.PauseBeiBenutzung != nil {
				k.PauseBeiBenutzung = *a.PauseBeiBenutzung
			}
			if a.PauseBeiVollbild != nil {
				k.PauseBeiVollbild = *a.PauseBeiVollbild
			}
			if a.Verfahren != nil {
				k.Verfahren = *a.Verfahren
			}
			if a.Arbeitsordner != nil {
				k.Arbeitsordner = *a.Arbeitsordner
			}
		}); err != nil {
			log.Printf("Helfer: Konfiguration: %v", err)
			return codeFehler{fehlerUnbekannt}
		}
	}
	if a.An != nil {
		if err := d.anSetzen(*a.An); err != nil {
			return err
		}
	}
	return nil
}

func (d *HelferDienst) anSetzen(an bool) error {
	d.mu.Lock()
	d.an = an
	d.mu.Unlock()
	if err := jsonSchreiben(d.appPfad, helferAppDatei{An: an}); err != nil {
		log.Printf("Helfer: Einstellung nicht gespeichert: %v", err)
	}
	if an {
		d.aufseherStarten()
	} else {
		d.aufseherStoppen()
	}
	return nil
}

// Koppeln meldet diesen PC mit einem Kopplungscode beim Server an
// (bobcine-helfer koppeln …) und startet ihn danach. Zurück kommt bei
// einem Fehler ein Code für die Seite und der Satz des Helfers.
func (d *HelferDienst) Koppeln(ctx context.Context, server, code, name string) (fehler, text string) {
	if !d.vorhanden() {
		return fehlerHelferFehlt, ""
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if n := strings.ReplaceAll(code, "-", ""); len(n) != 8 || strings.ContainsAny(n, " \t") {
		return fehlerCodeUngueltig, ""
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name, _ = os.Hostname()
	}
	d.aufseherStoppen()
	// Die Einstellungen von vorher (und die Vorgaben) stehen in der Datei,
	// bevor der Helfer seinen Schlüssel dazuschreibt.
	vorher, _, _ := d.lesen()
	if _, err := d.aendern(func(k *HelferKonfig) {
		k.Name = name
		k.Pausiert = false
		k.PauseWiedergabe = false
		d.werkzeugeSetzen(k)
	}); err != nil {
		log.Printf("Helfer: Konfiguration: %v", err)
		return fehlerHelfer, err.Error()
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	args := []string{"koppeln", "--server", server, "--code", code, "--name", name, "--konfig", d.konfig}
	ausgabe, err := d.sys.Ausfuehren(ctx, d.programm, args)
	if err != nil {
		f, t := koppelFehler(ausgabe, err, ctx.Err())
		log.Printf("Helfer: Koppeln mit %s gescheitert: %s %s", server, f, t)
		return f, t
	}
	// Die Einstellungen gehören der App (der Helfer hat keine Oberfläche):
	// Was er beim Koppeln geschrieben hat, behält er — Server, Kennung,
	// Schlüssel —, alles andere kommt aus der Zeit davor zurück, falls er
	// die Datei neu angelegt hat.
	if _, err := d.aendern(func(k *HelferKonfig) {
		k.Arbeitsordner, k.Verfahren, k.Zeitfenster = vorher.Arbeitsordner, vorher.Verfahren, vorher.Zeitfenster
		k.PauseBeiBenutzung, k.PauseBeiVollbild = vorher.PauseBeiBenutzung, vorher.PauseBeiVollbild
		if k.Name == "" {
			k.Name = name
		}
		d.werkzeugeSetzen(k)
	}); err != nil {
		log.Printf("Helfer: Konfiguration: %v", err)
	}
	if k, _, _ := d.lesen(); !k.Gekoppelt() {
		return fehlerHelfer, letzteZeile(ausgabe)
	}
	// Ein Stand aus der Zeit davor (etwa „entkoppelt") gilt nicht mehr.
	for _, p := range standPfade(d.konfig) {
		_ = os.Remove(p)
	}
	log.Printf("Helfer: mit %s gekoppelt", server)
	_ = d.anSetzen(true)
	return "", ""
}

// Abmelden trennt den Helfer vom Server (bobcine-helfer abmelden) und
// schaltet ihn hier aus. Klappt das Abmelden beim Server nicht (offline),
// wird der Schlüssel trotzdem vergessen — in der Verwaltung lässt sich der
// Helfer dann von Hand entfernen.
func (d *HelferDienst) Abmelden(ctx context.Context) error {
	d.aufseherStoppen()
	if d.vorhanden() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if aus, err := d.sys.Ausfuehren(ctx, d.programm, []string{"abmelden", "--konfig", d.konfig}); err != nil {
			log.Printf("Helfer: Abmelden beim Server: %v %s", err, letzteZeile(aus))
		}
	}
	if _, err := d.aendern(func(k *HelferKonfig) {
		k.HelferID, k.Schluessel, k.Server = "", "", ""
		k.Pausiert, k.PauseWiedergabe = false, false
	}); err != nil {
		return err
	}
	for _, p := range standPfade(d.konfig) {
		_ = os.Remove(p)
	}
	return d.anSetzen(false)
}

// koppelFehler ordnet die Ausgabe von „bobcine-helfer koppeln" einem Code
// für die Seite zu. Der Helfer schreibt Fehler als Text (Deutsch oder
// Englisch) samt Status des Servers.
func koppelFehler(ausgabe string, err, ctxErr error) (string, string) {
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		return fehlerHelferZeit, ""
	}
	// Zuerst die maschinenlesbare Zeile „fehlerart=…" (helfer.Fehlerart);
	// die Stichworte unten nur für ältere Fassungen des Helfers.
	for _, z := range strings.Split(ausgabe, "\n") {
		art, ok := strings.CutPrefix(strings.TrimSpace(z), "fehlerart=")
		if !ok {
			continue
		}
		switch art {
		case "code":
			return fehlerCodeUngueltig, ""
		case "plus":
			return fehlerPlusNoetig, ""
		case "veraltet":
			return fehlerVeraltet, ""
		case "erreichbar":
			return fehlerErreichbar, ""
		case "bremse":
			return fehlerBremse, ""
		}
		return fehlerHelfer, letzteZeile(ohneFehlerart(ausgabe))
	}
	t := strings.ToLower(ausgabe + " " + fmt.Sprint(err))
	enthaelt := func(w ...string) bool {
		for _, x := range w {
			if strings.Contains(t, x) {
				return true
			}
		}
		return false
	}
	switch {
	case enthaelt("429", "too many", "zu viele"):
		return fehlerBremse, ""
	case enthaelt("402", "plus_noetig", "bobcine plus"):
		return fehlerPlusNoetig, ""
	case enthaelt("426", "vertrag", "aktualisier", "update"):
		return fehlerVeraltet, ""
	case enthaelt("connection refused", "no such host", "i/o timeout", "unreachable", "nicht erreichbar",
		"dial tcp", "verbindung", "actively refused"):
		return fehlerErreichbar, ""
	case enthaelt("401", "403", "404", "410", "code", "abgelaufen", "expired", "ungültig", "ungueltig", "invalid"):
		return fehlerCodeUngueltig, ""
	}
	return fehlerHelfer, letzteZeile(ausgabe)
}

// ohneFehlerart: die Ausgabe ohne die Zeile „fehlerart=…" (für die Anzeige).
func ohneFehlerart(s string) string {
	var rest []string
	for _, z := range strings.Split(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(z), "fehlerart=") {
			rest = append(rest, z)
		}
	}
	return strings.Join(rest, "\n")
}

// letzteZeile: die letzte nicht leere Zeile, gekürzt — für die Anzeige.
func letzteZeile(s string) string {
	zeilen := strings.Split(strings.TrimSpace(s), "\n")
	z := strings.TrimSpace(zeilen[len(zeilen)-1])
	return kuerzen(z, 200)
}

// ---------------------------------------------------------------- Brücke

// helferNachricht: Nachrichten der eingebauten Seite zum Helfer (die
// Herkunft hat App.Nachricht schon geprüft).
func (a *App) helferNachricht(art string, daten json.RawMessage, antworte func(any, error)) {
	d := a.helfer
	switch art {
	case "helferStand":
		antworte(d.Ansicht(), nil)
	case "helferSetzen":
		var aend HelferAenderung
		if err := json.Unmarshal(daten, &aend); err != nil {
			antworte(nil, codeFehler{fehlerEingabe})
			return
		}
		go func() {
			if err := d.Aendern(aend); err != nil {
				antworte(nil, err)
				return
			}
			antworte(d.Ansicht(), nil)
		}()
	case "helferKoppeln":
		var k struct {
			ServerID string `json:"serverId"`
			Code     string `json:"code"`
			Name     string `json:"name"`
		}
		_ = json.Unmarshal(daten, &k)
		server, _ := a.liste.Kopie()
		adresse := ""
		for _, s := range server {
			if s.ID == k.ServerID {
				adresse = s.Adresse
			}
		}
		if adresse == "" {
			antworte(nil, codeFehler{fehlerUnbekannt})
			return
		}
		go func() {
			f, t := d.Koppeln(context.Background(), adresse, k.Code, k.Name)
			antworte(map[string]any{"fehler": f, "text": t, "helfer": d.Ansicht()}, nil)
		}()
	case "helferAbmelden":
		go func() {
			if err := d.Abmelden(context.Background()); err != nil {
				antworte(nil, codeFehler{fehlerUnbekannt})
				return
			}
			antworte(d.Ansicht(), nil)
		}()
	default:
		antworte(nil, codeFehler{fehlerUnbekannt})
	}
}

// WiedergabeLaeuft: der eigene Player spielt einen Film (an) oder nicht
// mehr. Kommt aus dem Fenster-Thread: Was gilt, steht sofort fest (in der
// Reihenfolge der Aufrufe); die Datei schreibt eine Goroutine.
func (a *App) WiedergabeLaeuft(an bool) {
	if a == nil || a.helfer == nil {
		return
	}
	if a.helfer.wiedergabeMerken(an) {
		go a.helfer.wiedergabeSchreiben()
	}
}
