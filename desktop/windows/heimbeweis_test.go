// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Der Beweis unter der Adresse zu Hause (aussenweg.go, Server.HeimBeweis):
// einmal gelernt, dann in jedem Netz verlangt — bevor das Fenster die
// Web-App dort lädt oder eine Anfrage hingeht.

// heimFake: ein Server „zu Hause" (http), dessen Verhalten sich mitten im
// Test ändern lässt — vom echten Server zum Fälscher im fremden WLAN mit
// derselben Adresse und der kopierten Kennung.
type heimFake struct {
	mu         sync.Mutex
	kennung    string
	kenntToken bool   // der echte Server — sonst ein Fälscher oder ein Server hinter einer Docker-Bridge (Attrappe)
	ohneBeweis bool   // ein alter Server (404 auf /hello/beweis)
	aussen     string // die Adresse von aussen, die /hello nennt
	pfade      []string
	srv        *httptest.Server
}

func neuerHeimFake(t *testing.T, kennung string, kenntToken bool) *heimFake {
	t.Helper()
	f := &heimFake{kennung: kennung, kenntToken: kenntToken}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.pfade = append(f.pfade, r.URL.Path)
		kennung, kennt, ohne, aussen := f.kennung, f.kenntToken, f.ohneBeweis, f.aussen
		f.mu.Unlock()
		switch r.URL.Path {
		case "/api/v1/hello":
			fmt.Fprint(w, `{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"kennung":"`+kennung+`","adresseAussen":"`+aussen+`"}`)
		case "/api/v1/hello/beweis":
			if ohne || r.Method != "POST" {
				http.NotFound(w, r)
				return
			}
			var b struct{ Nonce, Geraet, Adresse string }
			if json.NewDecoder(r.Body).Decode(&b) != nil {
				w.WriteHeader(400)
				return
			}
			schluessel := make([]byte, 32)
			if k := beweisSchluesselAus(testToken); kennt && b.Geraet == beweisGeraet(k) {
				schluessel = k
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"beweis": beweisRechnen(schluessel, b.Nonce, kennung, b.Adresse)})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *heimFake) wird(kenntToken, ohneBeweis bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kenntToken, f.ohneBeweis = kenntToken, ohneBeweis
	f.pfade = nil
}

func (f *heimFake) gesehen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.pfade...)
}

func (f *heimFake) beweise() int {
	n := 0
	for _, p := range f.gesehen() {
		if p == "/api/v1/hello/beweis" {
			n++
		}
	}
	return n
}

// heimApp: eine App, die den Server zu Hause kennt (Kennung k-echt) und
// den Schlüssel der Web-App von dort hat — ohne den Beweis gleich zu
// versuchen (der kommt mit der Wegwahl).
func heimApp(t *testing.T, heim string) (*App, *attrappe, Server) {
	t.Helper()
	h := &attrappe{}
	app, _ := NeueApp(h, t.TempDir(), t.TempDir())
	s, err := app.liste.Merken(Server{Adresse: heim, Name: "NAS", Kennung: "k-echt"})
	if err != nil {
		t.Fatal(err)
	}
	app.liste.beweisSetzen(s.ID, false, hex.EncodeToString(beweisSchluesselAus(testToken)))
	return app, h, s
}

// lernen: Die Web-App zu Hause meldet ihren Schlüssel (bruecke.js) — so
// lernt die App den Beweis dort (heimLernen).
func lernen(t *testing.T, app *App, heim string, id string) {
	t.Helper()
	app.BeweisMerken(heim+"/", testToken)
	warte(t, func() bool { return markiert(app, id) })
}

func markiert(app *App, id string) bool {
	s, ok := app.liste.finde(id)
	return ok && s.HeimBeweis
}

func kurzePause(t *testing.T) {
	alt := netzPause
	netzPause = 10 * time.Millisecond
	t.Cleanup(func() { netzPause = alt })
}

func TestHeimPruefbar(t *testing.T) {
	s := Server{Adresse: "http://nas:8097", Kennung: "k"}
	if !heimPruefbar(s) || heimPflicht(s) {
		t.Error("http mit Kennung: prüfbar, aber erst markiert Pflicht")
	}
	if heimPruefbar(Server{Adresse: "https://nas.local:8920", Kennung: "k"}) {
		t.Error("über https prüft das Zertifikat")
	}
	if heimPruefbar(Server{Adresse: "http://nas:8097"}) {
		t.Error("ohne Kennung nichts zu prüfen")
	}
	s.HeimBeweis = true
	if !heimPflicht(s) {
		t.Error("markiert: Pflicht")
	}
}

// (c) Der echte Server: beim ersten Laden markiert; (d) ein Netzwechsel
// verlangt den Beweis neu, und die Web-App läuft weiter.
func TestHeimBeweisGelerntUndNetzwechsel(t *testing.T) {
	kurzePause(t)
	heim := neuerHeimFake(t, "k-echt", true)
	app, h, s := heimApp(t, heim.srv.URL)
	if ziel := app.StartAdresse(); ziel != heim.srv.URL+"/" {
		t.Fatalf("Start: %s", ziel)
	}
	// Noch nicht markiert: Der Start fragt nicht (er liefe vor dem ersten
	// Bild und hielte auf einen Server, der nicht erreichbar ist).
	if len(heim.gesehen()) != 0 || markiert(app, s.ID) {
		t.Fatalf("Start ohne Markierung fragte: %v", heim.gesehen())
	}
	lernen(t, app, heim.srv.URL, s.ID)
	u, _ := url.Parse(heim.srv.URL + "/")
	if app.liste.HeimGesperrt(u) {
		t.Error("bewiesen und trotzdem gesperrt")
	}
	if _, ok := app.liste.Gehoert(u); !ok {
		t.Error("bewiesen: gehört nicht zum Server")
	}
	gespeichert, _ := LadeServerliste(app.liste.pfad)
	if len(gespeichert.Server) != 1 || !gespeichert.Server[0].HeimBeweis {
		t.Error("Markierung nicht gespeichert")
	}
	app.Geladen(heim.srv.URL + "/")

	vorher := heim.beweise()
	app.NetzGewechselt()
	if !app.liste.HeimGesperrt(u) {
		t.Error("nach dem Netzwechsel nicht gleich gesperrt")
	}
	warte(t, func() bool { return !app.liste.HeimGesperrt(u) })
	if heim.beweise() != vorher+1 {
		t.Errorf("Beweise: %d, soll %d", heim.beweise(), vorher+1)
	}
	// Der Film hält so lange an wie das Fenster — und läuft dann weiter.
	warte(t, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.netz) == 2
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.navigiert) != 0 {
		t.Errorf("bewiesen: navigiert %v", h.navigiert)
	}
	if h.netz[0] || !h.netz[1] {
		t.Errorf("Player beim Netzwechsel: %v, soll [false true]", h.netz)
	}
}

// (a) Markiert, dann ein fremdes WLAN mit derselben Adresse und der
// kopierten Kennung: keine Anfrage, keine Seite, keine Brücke dorthin.
func TestHeimFaelscherNachNetzwechsel(t *testing.T) {
	kurzePause(t)
	heim := neuerHeimFake(t, "k-echt", true)
	app, h, s := heimApp(t, heim.srv.URL)
	app.StartAdresse()
	app.Geladen(heim.srv.URL + "/")
	lernen(t, app, heim.srv.URL, s.ID)

	heim.wird(false, false)
	app.NetzGewechselt()
	u, _ := url.Parse(heim.srv.URL + "/")
	if !app.liste.HeimGesperrt(u) {
		t.Fatal("Fälscher: nicht gesperrt")
	}
	if app.Wohin(heim.srv.URL+"/titel/1") != WegSperren {
		t.Error("Fälscher: Navigation dorthin nicht gesperrt")
	}
	if _, ok := app.liste.Gehoert(u); ok {
		t.Error("Fälscher: gehört zum Server")
	}
	if _, ok := app.serverUrsprung(heim.srv.URL + "/"); ok {
		t.Error("Fälscher: bekommt die Brücke")
	}
	// Seine Seite kann keinen eigenen Schlüssel unterschieben.
	app.BeweisMerken(heim.srv.URL+"/", "fremdes-token-1234")
	if k := app.liste.beweisSchluessel(s.ID); len(k) != 1 || hex.EncodeToString(k[0]) != hex.EncodeToString(beweisSchluesselAus(testToken)) {
		t.Error("Fälscher: Schlüssel ersetzt")
	}
	h.mu.Lock()
	if len(h.netz) != 1 || h.netz[0] {
		t.Errorf("Fälscher: Player %v, soll angehalten bleiben", h.netz)
	}
	h.mu.Unlock()
	warte(t, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.navigiert) > 0
	})
	h.mu.Lock()
	ziel := h.navigiert[len(h.navigiert)-1]
	h.mu.Unlock()
	if !strings.HasPrefix(ziel, seitenAdresse) || !strings.Contains(ziel, "fehler="+fehlerHeimUnbewiesen) {
		t.Errorf("Fälscher: navigiert zu %s", ziel)
	}
	if !app.liste.HeimGesperrt(u) {
		t.Error("Fälscher: nach dem Versuch frei")
	}
	// Auch nach einem Neustart oder neuem Wählen: nicht laden.
	if ziel := app.StartAdresse(); !strings.Contains(ziel, "fehler="+fehlerHeimUnbewiesen) {
		t.Errorf("Fälscher, Start: %s", ziel)
	}
	for _, p := range heim.gesehen() {
		if p != "/api/v1/hello" && p != "/api/v1/hello/beweis" {
			t.Errorf("Fälscher bekam %s", p)
		}
	}
	if !markiert(app, s.ID) {
		t.Error("Fälscher: Markierung weg")
	}
	// Eine andere Kennung von dort ändert die Liste nicht.
	_ = app.liste.VomServer(s.ID, Gefunden{Kennung: "k-faelscher"})
	if x, _ := app.liste.finde(s.ID); x.Kennung != "k-echt" {
		t.Errorf("Kennung übernommen: %s", x.Kennung)
	}

	// Zurück zu Hause: wieder bewiesen, frei.
	heim.wird(true, false)
	if ziel := app.StartAdresse(); ziel != heim.srv.URL+"/" {
		t.Errorf("zurück zu Hause: %s", ziel)
	}
	if app.liste.HeimGesperrt(u) {
		t.Error("zurück zu Hause: gesperrt")
	}
}

// Markiert, zu Hause ein Fälscher, von aussen der echte Server: dorthin.
func TestHeimFaelscherVonAussenWeiter(t *testing.T) {
	heim := neuerHeimFake(t, "k-echt", true)
	aussen, _ := aussenServer(t, aussenArt{kennung: "k-echt", kenntToken: true})
	heim.aussen = aussen.URL
	app, _, s := heimApp(t, heim.srv.URL)
	if err := app.liste.VomServer(s.ID, Gefunden{Kennung: "k-echt", AdresseAussen: aussen.URL}); err != nil {
		t.Fatal(err)
	}
	app.StartAdresse()
	if !markiert(app, s.ID) {
		t.Fatal("nicht markiert")
	}
	heim.wird(false, false)
	if ziel := app.StartAdresse(); ziel != aussen.URL+"/" {
		t.Errorf("Fälscher zu Hause, echt von aussen: %s", ziel)
	}
}

// (b) Docker-Bridge (nur die Attrappe) oder ein alter Server (404): nie
// markiert, alles wie bisher — auch nach einem Netzwechsel.
func TestHeimOhneBeweisWieBisher(t *testing.T) {
	kurzePause(t)
	for _, ohne := range []bool{false, true} {
		heim := neuerHeimFake(t, "k-echt", false)
		heim.wird(false, ohne)
		app, h, s := heimApp(t, heim.srv.URL)
		if ziel := app.StartAdresse(); ziel != heim.srv.URL+"/" {
			t.Errorf("ohneBeweis=%v: Start %s", ohne, ziel)
		}
		if markiert(app, s.ID) {
			t.Errorf("ohneBeweis=%v: markiert", ohne)
		}
		app.Geladen(heim.srv.URL + "/")
		app.NetzGewechselt()
		u, _ := url.Parse(heim.srv.URL + "/")
		if app.liste.HeimGesperrt(u) || app.Wohin(heim.srv.URL+"/") != WegErlauben {
			t.Errorf("ohneBeweis=%v: gesperrt", ohne)
		}
		time.Sleep(50 * time.Millisecond)
		h.mu.Lock()
		if len(h.navigiert) != 0 {
			t.Errorf("ohneBeweis=%v: navigiert %v", ohne, h.navigiert)
		}
		h.mu.Unlock()
	}
}

// Die Web-App zu Hause meldet ihren Schlüssel: Der Beweis wird gleich
// versucht und markiert — einmal je Schlüssel.
func TestHeimLernenBeimMelden(t *testing.T) {
	heim := neuerHeimFake(t, "k-echt", true)
	app, _ := NeueApp(&attrappe{}, t.TempDir(), t.TempDir())
	s, _ := app.liste.Merken(Server{Adresse: heim.srv.URL, Name: "NAS", Kennung: "k-echt"})
	app.BeweisMerken(heim.srv.URL+"/", testToken)
	warte(t, func() bool { return markiert(app, s.ID) })
	n := heim.beweise()
	app.BeweisMerken(heim.srv.URL+"/", testToken)
	time.Sleep(50 * time.Millisecond)
	if heim.beweise() != n {
		t.Error("derselbe Schlüssel: noch einmal versucht")
	}
}

// Abgemeldet zu Hause (kein Schlüssel): Dort liegt nichts, was jemand lesen
// könnte — die Web-App lädt, damit man sich wieder anmelden kann.
func TestHeimMarkiertOhneSchluessel(t *testing.T) {
	heim := neuerHeimFake(t, "k-echt", true)
	app, _, s := heimApp(t, heim.srv.URL)
	lernen(t, app, heim.srv.URL, s.ID)
	app.liste.beweisSetzen(s.ID, false, "")
	if ziel := app.StartAdresse(); ziel != heim.srv.URL+"/" {
		t.Errorf("ohne Schlüssel: %s", ziel)
	}
}

// Entfernen und neu Hinzufügen hebt die Markierung auf.
func TestHeimNeuHinzufuegen(t *testing.T) {
	heim := neuerHeimFake(t, "k-echt", true)
	app, _, s := heimApp(t, heim.srv.URL)
	lernen(t, app, heim.srv.URL, s.ID)
	neu, _ := app.liste.Merken(Server{Adresse: heim.srv.URL, Name: "NAS", Kennung: "k-neu"})
	if neu.HeimBeweis || markiert(app, s.ID) {
		t.Error("neu hinzugefügt: noch markiert")
	}
}

// Ein Server, der gerade gebremst oder gestört ist (429, 5xx), ist nicht
// „ein Gerät, das sich nicht ausweisen kann": nur nicht erreichbar.
func TestHeimBeweisGebremst(t *testing.T) {
	for _, code := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		var bremsen atomic.Bool
		echt := neuerHeimFake(t, "k-echt", true)
		vorne := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/hello/beweis" && bremsen.Load() {
				w.WriteHeader(code)
				return
			}
			echt.srv.Config.Handler.ServeHTTP(w, r)
		}))
		t.Cleanup(vorne.Close)
		app, _, s := heimApp(t, vorne.URL)
		lernen(t, app, vorne.URL, s.ID)
		app.liste.heimVergessen("")
		bremsen.Store(true)
		if ziel := app.StartAdresse(); !strings.Contains(ziel, "fehler="+fehlerErreichbar) {
			t.Errorf("%d: %s", code, ziel)
		}
		u, _ := url.Parse(vorne.URL + "/")
		if !app.liste.HeimGesperrt(u) {
			t.Errorf("%d: ohne Beweis frei", code)
		}
		bremsen.Store(false)
		if ziel := app.StartAdresse(); ziel != vorne.URL+"/" {
			t.Errorf("%d, danach: %s", code, ziel)
		}
	}
}
