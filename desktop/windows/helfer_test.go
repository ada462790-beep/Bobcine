// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------- Attrappe

type helferAttrappe struct {
	mu        sync.Mutex
	starts    int
	laufend   []*prozessAttrappe
	befehle   [][]string
	koppeln   func(args []string) (string, error) // was „koppeln" tut
	autostart bool
}

type prozessAttrappe struct {
	ende       chan error
	angehalten bool
	once       sync.Once
}

func (p *prozessAttrappe) Warten() error { return <-p.ende }
func (p *prozessAttrappe) Anhalten(time.Duration) {
	p.angehalten = true
	p.beenden(nil)
}
func (p *prozessAttrappe) beenden(err error) { p.once.Do(func() { p.ende <- err }) }

func (h *helferAttrappe) Starten(exe string, args []string, protokoll string) (helferProzess, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.starts++
	p := &prozessAttrappe{ende: make(chan error, 1)}
	h.laufend = append(h.laufend, p)
	return p, nil
}
func (h *helferAttrappe) Ausfuehren(ctx context.Context, exe string, args []string) (string, error) {
	h.mu.Lock()
	h.befehle = append(h.befehle, args)
	f := h.koppeln
	h.mu.Unlock()
	if args[0] == "koppeln" && f != nil {
		return f(args)
	}
	return "", nil
}
func (h *helferAttrappe) AutostartLesen() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.autostart }
func (h *helferAttrappe) AutostartSetzen(an bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.autostart = an
	return nil
}
func (h *helferAttrappe) anzahlStarts() int { h.mu.Lock(); defer h.mu.Unlock(); return h.starts }
func (h *helferAttrappe) letzter() *prozessAttrappe {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.laufend[len(h.laufend)-1]
}

// neuerTestDienst: ein Dienst mit Attrappe und einem „Programm", das es gibt.
func neuerTestDienst(t *testing.T) (*HelferDienst, *helferAttrappe) {
	t.Helper()
	dir := t.TempDir()
	prog := filepath.Join(dir, "programm", "bobcine-helfer.exe")
	os.MkdirAll(filepath.Dir(prog), 0o700)
	os.WriteFile(prog, []byte("x"), 0o700)
	os.WriteFile(filepath.Join(filepath.Dir(prog), "ffmpeg.exe"), []byte("x"), 0o700)
	sys := &helferAttrappe{}
	d := neuerHelferDienst(sys, filepath.Join(dir, "einstellungen"), filepath.Join(dir, "lokal"), prog)
	d.abstand = func(int) time.Duration { return 10 * time.Millisecond }
	return d, sys
}

// koppelnWieDerHelfer: so schreibt bobcine-helfer nach dem Koppeln seine
// Konfiguration — liest sie, setzt Server und Schlüssel, und ein eigenes Feld.
func koppelnWieDerHelfer(args []string) (string, error) {
	var server, konfig string
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--server":
			server = args[i+1]
		case "--konfig":
			konfig = args[i+1]
		}
	}
	roh := map[string]any{}
	if b, err := os.ReadFile(konfig); err == nil {
		json.Unmarshal(b, &roh)
	}
	roh["server"], roh["helferId"], roh["schluessel"] = server, "h1", "geheim"
	roh["eigenesFeld"] = 7
	b, _ := json.Marshal(roh)
	return "gekoppelt", os.WriteFile(konfig, b, 0o600)
}

// ---------------------------------------------------------------- Konfiguration

// Felder, die die App nicht kennt, überleben jedes Schreiben; fehlt die
// Datei, gelten die Vorgaben aus dem Bauplan.
func TestHelferKonfigLesenSchreiben(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "Helfer", "helfer.json")
	k, roh, err := konfigLesen(pfad, konfigVorgabe(`C:\Arbeit`))
	if err != nil || k.Verfahren != "auto" || !k.PauseBeiVollbild || k.Zeitfenster.Von != "22:00" || len(roh) != 0 {
		t.Fatalf("Vorgabe: %+v %v %v", k, roh, err)
	}
	os.MkdirAll(filepath.Dir(pfad), 0o700)
	os.WriteFile(pfad, []byte(`{"server":"http://nas:8097","helferId":"h1","schluessel":"s","neuVomHelfer":{"a":1},"pausiert":true}`), 0o600)
	k, roh, err = konfigLesen(pfad, konfigVorgabe(""))
	if err != nil || !k.Gekoppelt() || !k.Pausiert {
		t.Fatalf("lesen: %+v %v", k, err)
	}
	k.PauseWiedergabe = true
	k.Name = "Wohnzimmer-PC"
	if err := konfigSchreiben(pfad, k, roh); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(pfad)
	var alles map[string]any
	json.Unmarshal(b, &alles)
	if alles["neuVomHelfer"] == nil || alles["pauseWiedergabe"] != true || alles["name"] != "Wohnzimmer-PC" || alles["schluessel"] != "s" {
		t.Errorf("geschrieben: %s", b)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(pfad); st.Mode().Perm() != 0o600 {
			t.Errorf("Rechte %v, soll 0600 (der Schlüssel steht darin)", st.Mode().Perm())
		}
	}
	// Kaputte Datei: Fehler, nicht still überschreiben.
	os.WriteFile(pfad, []byte(`{kaputt`), 0o600)
	if _, _, err := konfigLesen(pfad, konfigVorgabe("")); err == nil {
		t.Error("kaputte Konfiguration ohne Fehler gelesen")
	}
}

func TestHelferUhrzeit(t *testing.T) {
	for s, ok := range map[string]bool{"22:00": true, "07:30": true, "00:00": true, "23:59": true,
		"24:00": false, "7:00": false, "12:60": false, "": false, "22:00 ": false} {
		if gueltigeUhrzeit(s) != ok {
			t.Errorf("gueltigeUhrzeit(%q) = %v", s, !ok)
		}
	}
}

// ---------------------------------------------------------------- Stand

func TestHelferStandLesen(t *testing.T) {
	dir := t.TempDir()
	konfig := filepath.Join(dir, "helfer.json")
	if _, ok := standLesen(konfig); ok {
		t.Fatal("Stand ohne Datei")
	}
	jetzt := time.Unix(1765740010, 0)
	os.WriteFile(konfig+".stand.json", []byte(`{"zustand":"arbeitet","grund":"","verbunden":true,"server":"http://nas:8097","name":"PC",
	 "kodierer":[{"verfahren":"nvenc","geraet":"NVIDIA GeForce RTX 3060","codecs":["hevc","h264"],"tempo":412.5}],"gewaehlt":"nvenc",
	 "auftrag":{"id":"a1","schritt":"kodieren","anteil":0.42,"restSek":640,"verfahren":"nvenc"},"fehler":"","zeit":1765740000}`), 0o600)
	s, ok := standLesen(konfig)
	if !ok || s.Zustand != "arbeitet" || s.Auftrag == nil || s.Auftrag.Anteil != 0.42 || s.Auftrag.RestSek != 640 ||
		len(s.Kodierer) != 1 || s.Kodierer[0].Geraet != "NVIDIA GeForce RTX 3060" {
		t.Fatalf("Stand: %+v", s)
	}
	if standAlt(s, jetzt) {
		t.Error("10 s alter Stand gilt als alt")
	}
	if !standAlt(s, jetzt.Add(time.Minute)) {
		t.Error("70 s alter Stand gilt nicht als alt")
	}
	// Fehlversuche kommen bis zur Seite durch (sonst sieht man nicht,
	// warum der Prozessor rechnet).
	urStand, _ := os.ReadFile(konfig + ".stand.json")
	os.WriteFile(konfig+".stand.json", []byte(`{"zustand":"bereit","kodierer":[{"verfahren":"software","codecs":["hevc"]}],"gewaehlt":"software",
	 "fehlversuche":[{"verfahren":"nvenc","geraet":"NVIDIA GeForce GTX 1080 Ti","grund":"treiber_alt","treiber":"610.00","text":"Driver does not support the required nvenc API version."}],"zeit":1765740000}`), 0o600)
	if f, ok := standLesen(konfig); !ok || len(f.Fehlversuche) != 1 || f.Fehlversuche[0].Grund != "treiber_alt" || f.Fehlversuche[0].Treiber != "610.00" ||
		f.Fehlversuche[0].Geraet != "NVIDIA GeForce GTX 1080 Ti" {
		t.Fatalf("Fehlversuche: %+v", f)
	}
	os.WriteFile(konfig+".stand.json", urStand, 0o600)
	// Die andere Schreibweise (helfer.stand.json): der neuere gewinnt.
	os.WriteFile(filepath.Join(dir, "helfer.stand.json"), []byte(`{"zustand":"pausiert","grund":"zeitfenster","zeit":1765740005}`), 0o600)
	if s, _ := standLesen(konfig); s.Zustand != "pausiert" || s.Grund != "zeitfenster" {
		t.Errorf("neuerer Stand nicht gewählt: %+v", s)
	}
	// Halb geschrieben oder leer: zählt nicht.
	os.WriteFile(filepath.Join(dir, "helfer.stand.json"), []byte(`{"zust`), 0o600)
	if s, _ := standLesen(konfig); s.Zustand != "arbeitet" {
		t.Errorf("kaputter Stand gewählt: %+v", s)
	}
}

// Pausen zusammenführen: von Hand vor Wiedergabe vor dem, was der Helfer meldet.
func TestHelferPauseAnzeige(t *testing.T) {
	st := &HelferStand{Zustand: "pausiert", Grund: "zeitfenster"}
	faelle := []struct {
		k     HelferKonfig
		s     *HelferStand
		an    bool
		grund string
	}{
		{HelferKonfig{}, nil, false, ""},
		{HelferKonfig{}, &HelferStand{Zustand: "arbeitet"}, false, ""},
		{HelferKonfig{}, st, true, "zeitfenster"},
		{HelferKonfig{PauseWiedergabe: true}, st, true, "wiedergabe"},
		{HelferKonfig{Pausiert: true, PauseWiedergabe: true}, st, true, "hand"},
		{HelferKonfig{Pausiert: true}, nil, true, "hand"},
	}
	for i, f := range faelle {
		if an, g := pauseAnzeige(f.k, f.s); an != f.an || g != f.grund {
			t.Errorf("%d: %v %q, soll %v %q", i, an, g, f.an, f.grund)
		}
	}
}

// Der Player pausiert über sein eigenes Feld: Eine Pause von Hand bleibt,
// wenn der Film endet, und ein nicht gekoppelter Helfer bekommt keine
// Datei angelegt.
func TestHelferPauseBeimAbspielen(t *testing.T) {
	d, _ := neuerTestDienst(t)
	d.WiedergabeSetzen(true)
	if _, err := os.Stat(d.konfig); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Konfiguration ohne Kopplung angelegt")
	}
	d.WiedergabeSetzen(false)

	os.MkdirAll(d.ordner, 0o700)
	os.WriteFile(d.konfig, []byte(`{"server":"http://nas:8097","helferId":"h1","schluessel":"s"}`), 0o600)
	lies := func() HelferKonfig { k, _, _ := d.lesen(); return k }

	if err := d.Aendern(HelferAenderung{Pausiert: zeigerAuf(true)}); err != nil {
		t.Fatal(err)
	}
	d.WiedergabeSetzen(true)
	if k := lies(); !k.Pausiert || !k.PauseWiedergabe {
		t.Fatalf("beim Abspielen: %+v", k)
	}
	d.WiedergabeSetzen(false)
	if k := lies(); !k.Pausiert || k.PauseWiedergabe {
		t.Fatalf("nach dem Film muss die Hand-Pause bleiben: %+v", k)
	}
	// Umgekehrt: Weiter von Hand während des Films hebt die Pause des
	// Films nicht auf.
	d.WiedergabeSetzen(true)
	d.Aendern(HelferAenderung{Pausiert: zeigerAuf(false)})
	if k := lies(); k.Pausiert || !k.PauseWiedergabe {
		t.Fatalf("Weiter während des Films: %+v", k)
	}
	if a := d.Ansicht(); !a.Pausiert || a.Grund != "wiedergabe" || a.HandPause {
		t.Errorf("Ansicht: %+v", a)
	}
	// Absturz mitten im Film: der nächste Start räumt auf.
	d2 := neuerHelferDienst(&helferAttrappe{}, filepath.Dir(d.appPfad), filepath.Dir(d.ordner), d.programm)
	d2.Starten()
	if k := lies(); k.PauseWiedergabe {
		t.Error("liegengebliebene Wiedergabe-Pause nicht zurückgenommen")
	}
	// Schnell hintereinander (Film zu, nächster Film): der letzte Wert gilt.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		an := i%2 == 0
		d.wiedergabeMerken(an)
		wg.Add(1)
		go func() { defer wg.Done(); d.wiedergabeSchreiben() }()
	}
	wg.Wait()
	if k := lies(); k.PauseWiedergabe {
		t.Errorf("nach „aus“ als letztem Aufruf steht noch pauseWiedergabe")
	}
}

func zeigerAuf[T any](v T) *T { return &v }

// ---------------------------------------------------------------- Neustart

func TestHelferNeustartAbstand(t *testing.T) {
	soll := map[int]time.Duration{0: 2 * time.Second, 1: 2 * time.Second, 2: 4 * time.Second, 3: 8 * time.Second,
		8: 256 * time.Second, 9: 5 * time.Minute, 50: 5 * time.Minute}
	for n, d := range soll {
		if got := neustartAbstand(n); got != d {
			t.Errorf("neustartAbstand(%d) = %s, soll %s", n, got, d)
		}
	}
}

// Der Aufseher startet den Helfer neu, wenn er abstürzt, hält ihn beim
// Ausschalten sauber an und startet einen auf dem Server entfernten Helfer
// nicht immer wieder.
func TestHelferAufseher(t *testing.T) {
	d, sys := neuerTestDienst(t)
	os.MkdirAll(d.ordner, 0o700)
	os.WriteFile(d.konfig, []byte(`{"server":"http://nas:8097","helferId":"h1","schluessel":"s"}`), 0o600)
	if err := d.Aendern(HelferAenderung{An: zeigerAuf(true)}); err != nil {
		t.Fatal(err)
	}
	warte(t, func() bool { return sys.anzahlStarts() == 1 })
	warte(t, func() bool { return d.Ansicht().Laeuft })
	sys.letzter().beenden(errors.New("exit status 2"))
	warte(t, func() bool { return sys.anzahlStarts() == 2 })
	p := sys.letzter()
	d.Beenden()
	if !p.angehalten {
		t.Error("beim Beenden nicht sauber angehalten")
	}
	if d.Ansicht().Laeuft {
		t.Error("läuft nach dem Beenden noch")
	}
	// Die Wahl bleibt: Beim nächsten Start der App läuft er wieder.
	d2 := neuerHelferDienst(sys, filepath.Dir(d.appPfad), filepath.Dir(d.ordner), d.programm)
	d2.abstand = d.abstand
	d2.Starten()
	warte(t, func() bool { return sys.anzahlStarts() == 3 })
	// Auf dem Server entfernt: kein Neustart.
	os.WriteFile(d.konfig+".stand.json", []byte(`{"zustand":"entkoppelt","zeit":1}`), 0o600)
	sys.letzter().beenden(errors.New("exit status 3"))
	time.Sleep(100 * time.Millisecond)
	if n := sys.anzahlStarts(); n != 3 {
		t.Errorf("entkoppelter Helfer neu gestartet (%d Starts)", n)
	}
	d2.Beenden()
}

// ---------------------------------------------------------------- Koppeln

func TestHelferKoppeln(t *testing.T) {
	d, sys := neuerTestDienst(t)
	// Einstellungen vor dem Koppeln bleiben.
	d.Aendern(HelferAenderung{Zeitfenster: &HelferZeitfenster{An: true, Von: "23:00", Bis: "06:30"}, Verfahren: zeigerAuf("nvenc")})
	sys.koppeln = koppelnWieDerHelfer
	if f, txt := d.Koppeln(context.Background(), "http://nas:8097", "k7pm-3qxd", " Wohnzimmer-PC "); f != "" {
		t.Fatalf("Koppeln: %s %s", f, txt)
	}
	args := strings.Join(sys.befehle[0], " ")
	if !strings.Contains(args, "koppeln --server http://nas:8097 --code K7PM-3QXD --name Wohnzimmer-PC --konfig "+d.konfig) {
		t.Errorf("Aufruf: %s", args)
	}
	k, roh, _ := d.lesen()
	if !k.Gekoppelt() || k.Name != "Wohnzimmer-PC" || !k.Zeitfenster.An || k.Zeitfenster.Bis != "06:30" || k.Verfahren != "nvenc" ||
		filepath.Base(k.FFmpeg) != "ffmpeg.exe" || roh["eigenesFeld"] == nil {
		t.Errorf("nach dem Koppeln: %+v", k)
	}
	warte(t, func() bool { return sys.anzahlStarts() == 1 })
	if a := d.Ansicht(); !a.An || !a.Gekoppelt || a.Server != "http://nas:8097" {
		t.Errorf("Ansicht: %+v", a)
	}

	// Trennen: Schlüssel weg, Helfer aus, Einstellungen bleiben.
	if err := d.Abmelden(context.Background()); err != nil {
		t.Fatal(err)
	}
	k, _, _ = d.lesen()
	if k.Gekoppelt() || k.Schluessel != "" || !k.Zeitfenster.An || d.Ansicht().An {
		t.Errorf("nach dem Trennen: %+v", k)
	}
	if !strings.HasPrefix(strings.Join(sys.befehle[len(sys.befehle)-1], " "), "abmelden --konfig ") {
		t.Errorf("abmelden nicht aufgerufen: %v", sys.befehle)
	}

	// Fehler: verständlich zugeordnet.
	sys.koppeln = func([]string) (string, error) {
		return "Fehler: Server antwortet 410: Der Kopplungscode ist abgelaufen\n", errors.New("exit status 1")
	}
	if f, _ := d.Koppeln(context.Background(), "http://nas:8097", "K7PM3QXD", ""); f != fehlerCodeUngueltig {
		t.Errorf("abgelaufener Code: %q", f)
	}
	if f, _ := d.Koppeln(context.Background(), "http://nas:8097", "zu-kurz", ""); f != fehlerCodeUngueltig {
		t.Errorf("zu kurzer Code: %q", f)
	}
	os.Remove(d.programm)
	if f, _ := d.Koppeln(context.Background(), "http://nas:8097", "K7PM-3QXD", ""); f != fehlerHelferFehlt {
		t.Errorf("ohne Programm: %q", f)
	}
}

func TestHelferKoppelFehler(t *testing.T) {
	faelle := map[string]string{
		"Server antwortet 402: Bobcine Plus nötig":                    fehlerPlusNoetig,
		"426 Upgrade Required: Vertrag 2, Helfer kann 1":              fehlerVeraltet,
		"dial tcp 192.168.1.10:8097: connect: connection refused":     fehlerErreichbar,
		"Get \"http://nas:8097\": dial tcp: lookup nas: no such host": fehlerErreichbar,
		"server says 404: unknown pairing code":                       fehlerCodeUngueltig,
		"Kopplungscode ungültig":                                      fehlerCodeUngueltig,
		"panic: irgendwas ganz anderes\nnoch eine Zeile":              fehlerHelfer,
		// Die maschinenlesbare Zeile geht den Stichworten vor.
		"Koppeln gescheitert: Server antwortet 404\nfehlerart=code\n":        fehlerCodeUngueltig,
		"Koppeln gescheitert: dial tcp: i/o timeout\nfehlerart=erreichbar\n": fehlerErreichbar,
		"Koppeln gescheitert: 402\nfehlerart=plus":                           fehlerPlusNoetig,
		"Koppeln gescheitert: Server antwortet 429\nfehlerart=bremse":        fehlerBremse,
		"Server antwortet 429: zu viele Versuche":                            fehlerBremse,
		"Koppeln gescheitert: Code 404 irgendwo\nfehlerart=anderes":          fehlerHelfer,
	}
	for aus, soll := range faelle {
		if f, _ := koppelFehler(aus, errors.New("exit status 1"), nil); f != soll {
			t.Errorf("%q → %q, soll %q", aus, f, soll)
		}
	}
	if f, txt := koppelFehler("a\nletzte Zeile\n\n", errors.New("x"), nil); f != fehlerHelfer || txt != "letzte Zeile" {
		t.Errorf("Text: %q %q", f, txt)
	}
	if f, txt := koppelFehler("Koppeln gescheitert: kaputt\nfehlerart=anderes\n", errors.New("x"), nil); f != fehlerHelfer || txt != "Koppeln gescheitert: kaputt" {
		t.Errorf("Text mit Fehlerart: %q %q", f, txt)
	}
	if f, _ := koppelFehler("", errors.New("signal: killed"), context.DeadlineExceeded); f != fehlerHelferZeit {
		t.Errorf("Zeitüberschreitung: %q", f)
	}
}

func TestHelferAendernPrueft(t *testing.T) {
	d, sys := neuerTestDienst(t)
	for _, a := range []HelferAenderung{
		{Zeitfenster: &HelferZeitfenster{An: true, Von: "25:00", Bis: "07:00"}},
		{Verfahren: zeigerAuf("cuda; rm -rf")},
		{Arbeitsordner: zeigerAuf("relativ/ordner")},
		{Arbeitsordner: zeigerAuf("  ")},
	} {
		if err := d.Aendern(a); fehlerCode(err) != fehlerEingabe {
			t.Errorf("%+v: %v", a, err)
		}
	}
	abs := filepath.Join(t.TempDir(), "arbeit")
	if err := d.Aendern(HelferAenderung{Arbeitsordner: zeigerAuf(abs + string(filepath.Separator)), PauseBeiBenutzung: zeigerAuf(true),
		Autostart: zeigerAuf(true)}); err != nil {
		t.Fatal(err)
	}
	if a := d.Ansicht(); a.Ordner != abs || !a.Benutzung || !a.Autostart || !sys.autostart {
		t.Errorf("Ansicht: %+v", a)
	}
}

// Die Brücke: nur die eingebaute Seite darf den Helfer sehen und steuern.
func TestHelferBruecke(t *testing.T) {
	h := &attrappe{}
	app, _ := NeueApp(h, t.TempDir(), t.TempDir())
	for i, art := range []string{"helferStand", "helferSetzen", "helferKoppeln", "helferAbmelden"} {
		app.Nachricht("http://192.168.1.10:8097/", `{"id":`+string(rune('1'+i))+`,"art":"`+art+`","daten":{"an":true}}`)
		if an := h.letzteAntwort(t); an.OK || an.Fehler != fehlerNichtErlaub {
			t.Errorf("%s von fremder Seite: %+v", art, an)
		}
	}
	app.Nachricht(seitenAdresse, `{"id":9,"art":"helferStand"}`)
	an := h.letzteAntwort(t)
	if !an.OK || an.ID != 9 {
		t.Fatalf("helferStand: %+v", an)
	}
	b, _ := json.Marshal(an.Daten)
	var a HelferAnsicht
	json.Unmarshal(b, &a)
	if a.An || a.Gekoppelt || a.Verfahren != "auto" {
		t.Errorf("Ansicht ohne Helfer: %s", b)
	}
	// Unbekannter Server: kein Koppeln.
	app.Nachricht(seitenAdresse, `{"id":10,"art":"helferKoppeln","daten":{"serverId":"gibtsnicht","code":"K7PM-3QXD"}}`)
	if an := h.letzteAntwort(t); an.OK || an.ID != 10 {
		t.Errorf("Koppeln mit unbekanntem Server: %+v", an)
	}
}

// Systemmenü „Umwandlungs-Helfer …": die eingebaute Seite, gleich beim Helfer.
func TestHelferZeigen(t *testing.T) {
	h := &attrappe{}
	app, _ := NeueApp(h, t.TempDir(), t.TempDir())
	app.HelferZeigen()
	if len(h.navigiert) != 1 || h.navigiert[0] != seitenAdresse+"?wechseln=1&helfer=1" {
		t.Fatalf("navigiert: %v", h.navigiert)
	}
	if app.Wohin(h.navigiert[0]) != WegErlauben {
		t.Error("die Adresse bleibt nicht im Fenster")
	}
}
