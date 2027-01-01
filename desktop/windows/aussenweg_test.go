// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestAussenSaubern(t *testing.T) {
	for roh, soll := range map[string]string{
		" https://Kino.example.ch/ ":    "https://kino.example.ch",
		"https://kino.example.ch:8443":  "https://kino.example.ch:8443",
		"http://kino.example.ch":        "http://kino.example.ch", // nur, weil der Server es nennt
		"https://kino.example.ch/pfad":  "",
		"https://a@kino.example.ch":     "",
		"ftp://kino.example.ch":         "",
		"javascript:alert(1)":           "",
		"":                              "",
		"https://kino.example.ch/?x=1":  "",
		"https://kino.example.ch/#frag": "",
	} {
		if ist := aussenSaubern(roh); ist != soll {
			t.Errorf("aussenSaubern(%q) = %q, soll %q", roh, ist, soll)
		}
	}
}

func TestAussenWegNurMitKennung(t *testing.T) {
	s := Server{Adresse: "http://nas:8097", AdresseAussen: "https://kino.example.ch", Kennung: "k1"}
	if aussenWeg(s) != "https://kino.example.ch" {
		t.Errorf("mit Kennung: %q", aussenWeg(s))
	}
	if aussenWeg(Server{Adresse: s.Adresse, AdresseAussen: s.AdresseAussen}) != "" {
		t.Error("ohne Kennung lässt sich dort nichts prüfen")
	}
	if aussenWeg(Server{Adresse: s.Adresse, AdresseAussen: "http://NAS:8097", Kennung: "k"}) != "" {
		t.Error("dieselbe Adresse ist kein zweiter Weg")
	}
	if aussenWeg(Server{Adresse: s.Adresse}) != "" {
		t.Error("älterer Server: wie bisher")
	}
}

// testToken: das Token der Web-App im Test (der echte Server kennt es).
const testToken = "TOKEN-der-web-app"

// aussenArt: wie sich der Server „von aussen" verhält.
type aussenArt struct {
	kennung      string
	kenntToken   bool   // der echte Server — sonst ein Fälscher mit der öffentlichen Kennung
	ohneBeweis   bool   // ein alter Server (404 auf /hello/beweis)
	adresseStatt string // rechnet für diese Adresse — wie der echte, dem ein Fälscher die Frage weiterreicht
}

// aussenServer: /hello und /hello/beweis wie der Server
// (server/internal/api/hallo_beweis.go). Merkt sich, ob je ein Kopf
// „Authorization" ankam.
func aussenServer(t *testing.T, art aussenArt) (*httptest.Server, func() bool) {
	t.Helper()
	var mu sync.Mutex
	mitToken := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.Header.Get("Authorization") != "" {
			mitToken = true
		}
		mu.Unlock()
		switch r.URL.Path {
		case "/api/v1/hello":
			fmt.Fprint(w, `{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"kennung":"`+art.kennung+`"}`)
		case "/api/v1/hello/beweis":
			if art.ohneBeweis || r.Method != "POST" {
				http.NotFound(w, r)
				return
			}
			var f struct{ Nonce, Geraet, Adresse string }
			if json.NewDecoder(r.Body).Decode(&f) != nil {
				w.WriteHeader(400)
				return
			}
			schluessel := make([]byte, 32)
			if k := beweisSchluesselAus(testToken); art.kenntToken && f.Geraet == beweisGeraet(k) {
				schluessel = k
			}
			adresse := f.Adresse
			if art.adresseStatt != "" {
				adresse = art.adresseStatt
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"beweis": beweisRechnen(schluessel, f.Nonce, art.kennung, adresse)})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s, func() bool { mu.Lock(); defer mu.Unlock(); return mitToken }
}

// aussenFall: ein toter Server „zu Hause", einer „von aussen" mit Kennung,
// und eine App, die den ersten kennt und dort angemeldet war (der Schlüssel
// für den Beweis ist gemerkt).
func aussenFall(t *testing.T, kennungAussen string) (*App, *attrappe, Server, string) {
	t.Helper()
	return aussenFallMit(t, aussenArt{kennung: kennungAussen, kenntToken: true}, true)
}

func aussenFallMit(t *testing.T, art aussenArt, angemeldet bool) (*App, *attrappe, Server, string) {
	t.Helper()
	tot := httptest.NewServer(nil)
	heim := tot.URL
	tot.Close()
	aussen, _ := aussenServer(t, art)
	h := &attrappe{}
	app, _ := NeueApp(h, t.TempDir(), t.TempDir())
	s, err := app.liste.Merken(Server{Adresse: heim, Name: "NAS", AdresseAussen: aussen.URL, Kennung: "k-echt"})
	if err != nil {
		t.Fatal(err)
	}
	if angemeldet {
		app.BeweisMerken(heim+"/", testToken)
	}
	return app, h, s, aussen.URL
}

// Derselbe Testwert wie in server/internal/api/hallo_beweis_test.go,
// Aussenweg.kt und Aussenweg.swift.
func TestBeweisTestwert(t *testing.T) {
	k := beweisSchluesselAus("TOK")
	if g := beweisGeraet(k); g != "07d76087f29916ff" {
		t.Errorf("Gerät %s", g)
	}
	if b := beweisRechnen(k, strings.Repeat("A", 43), "0123456789abcdef01234567", "https://kino.example.ch"); b != "MuE31DfpEZxTLDw5fr6a5dmJr1yrU2rNTLcT23wkQZ0" {
		t.Errorf("Beweis %s", b)
	}
}

// Der Kern: Ein Fälscher mit der richtigen (öffentlichen) Kennung, der das
// Token nicht kennt, bekommt weder Fenster noch Brücke — und kein Token.
func TestFaelscherMitRichtigerKennung(t *testing.T) {
	tot := httptest.NewServer(nil)
	heim := tot.URL
	tot.Close()
	falsch, tokenGesehen := aussenServer(t, aussenArt{kennung: "k-echt"})
	app, _ := NeueApp(&attrappe{}, t.TempDir(), t.TempDir())
	s, _ := app.liste.Merken(Server{Adresse: heim, Name: "NAS", AdresseAussen: falsch.URL, Kennung: "k-echt"})
	app.BeweisMerken(heim+"/", testToken)
	ziel := app.StartAdresse()
	if !strings.HasPrefix(ziel, seitenAdresse) || !strings.Contains(ziel, "fehler="+fehlerAndererServer) {
		t.Errorf("Fälscher: %s", ziel)
	}
	u, _ := url.Parse(falsch.URL + "/")
	if _, ok := app.liste.Gehoert(u); ok {
		t.Error("Fälscher gehört zum Server")
	}
	if _, ok := app.serverUrsprung(falsch.URL + "/"); ok {
		t.Error("Fälscher bekommt die Brücke")
	}
	if tokenGesehen() {
		t.Error("ein Token ging an den Fälscher")
	}
	_ = s
}

// Reicht ein Fälscher die Frage an den echten Server weiter, rechnet der
// den Beweis für seine eigene Adresse — passt nicht.
func TestWeitergereichterBeweis(t *testing.T) {
	app, _, _, aussen := aussenFallMit(t, aussenArt{kennung: "k-echt", kenntToken: true, adresseStatt: "https://echt.example.ch"}, true)
	if ziel := app.StartAdresse(); !strings.Contains(ziel, "fehler="+fehlerAndererServer) {
		t.Errorf("weitergereicht: %s", ziel)
	}
	u, _ := url.Parse(aussen + "/")
	if _, ok := app.liste.Gehoert(u); ok {
		t.Error("weitergereicht: gehört zum Server")
	}
}

// Ein Server ohne Beweis: Die Kennung allein genügt nicht.
func TestAussenOhneBeweisZuAlt(t *testing.T) {
	app, _, _, aussen := aussenFallMit(t, aussenArt{kennung: "k-echt", kenntToken: true, ohneBeweis: true}, true)
	if ziel := app.StartAdresse(); !strings.Contains(ziel, "fehler="+fehlerServerZuAlt) {
		t.Errorf("ohne Beweis: %s", ziel)
	}
	u, _ := url.Parse(aussen + "/")
	if _, ok := app.liste.Gehoert(u); ok {
		t.Error("ohne Beweis: gehört zum Server")
	}
}

// Nie angemeldet (kein Schlüssel): nicht nach aussen, mit Hinweis.
func TestAussenOhneSchluessel(t *testing.T) {
	app, _, _, _ := aussenFallMit(t, aussenArt{kennung: "k-echt", kenntToken: true}, false)
	if ziel := app.StartAdresse(); !strings.Contains(ziel, "fehler="+fehlerBeweisFehlt) {
		t.Errorf("ohne Schlüssel: %s", ziel)
	}
}

// Der Schlüssel: nur aus der Web-App eines gemerkten Servers, nie das
// Token selbst, gespeichert und beim Abmelden vergessen — je Ursprung.
func TestBeweisMerken(t *testing.T) {
	ordner := t.TempDir()
	app, _ := NeueApp(&attrappe{}, ordner, t.TempDir())
	s, _ := app.liste.Merken(Server{Adresse: "http://nas:8097", Name: "NAS", AdresseAussen: "https://kino.example.ch", Kennung: "k"})
	app.BeweisMerken("https://fremd.example/", testToken)
	app.BeweisMerken(seitenAdresse, testToken)
	if len(app.liste.beweisSchluessel(s.ID)) != 0 {
		t.Fatal("Schlüssel von einer fremden Seite angenommen")
	}
	app.BeweisMerken("http://nas:8097/titel/1", "kurz")
	if len(app.liste.beweisSchluessel(s.ID)) != 0 {
		t.Fatal("unbrauchbares Token angenommen")
	}
	app.BeweisMerken("http://nas:8097/", testToken)
	if k := app.liste.beweisSchluessel(s.ID); len(k) != 1 || hex.EncodeToString(k[0]) != hex.EncodeToString(beweisSchluesselAus(testToken)) {
		t.Fatalf("Schlüssel %x", k)
	}
	roh, _ := LadeServerliste(filepath.Join(ordner, "server.json"))
	if roh.Beweis[s.ID] == "" {
		t.Error("Schlüssel nicht gespeichert")
	}
	datei, _ := json.Marshal(roh)
	if strings.Contains(string(datei), testToken) {
		t.Error("das Token selbst steht in der Datei")
	}
	if l, _ := app.liste.Kopie(); strings.Contains(fmt.Sprint(l), roh.Beweis[s.ID]) {
		t.Error("der Schlüssel geht mit der Liste an die Seite")
	}
	// Unter der noch ungeprüften Adresse von aussen: nichts, weder setzen
	// noch vergessen.
	app.BeweisMerken("https://kino.example.ch/", "")
	app.BeweisMerken("https://kino.example.ch/", "anderes-token-1234")
	if k := app.liste.beweisSchluessel(s.ID); len(k) != 1 {
		t.Errorf("von der ungeprüften Adresse von aussen: %d Schlüssel", len(k))
	}
	// Geprüft: Die Web-App dort meldet ihr eigenes Token, zuerst versucht.
	app.liste.aussenGeprueft(s, "https://kino.example.ch", "")
	app.BeweisMerken("https://kino.example.ch/", "anderes-token-1234")
	if k := app.liste.beweisSchluessel(s.ID); len(k) != 2 || hex.EncodeToString(k[0]) != hex.EncodeToString(beweisSchluesselAus("anderes-token-1234")) {
		t.Fatalf("Schlüssel von aussen: %x", k)
	}
	// Dort abgemeldet: nur dieser fällt weg, der von zu Hause bleibt.
	app.BeweisMerken("https://kino.example.ch/", "")
	if k := app.liste.beweisSchluessel(s.ID); len(k) != 1 || hex.EncodeToString(k[0]) != hex.EncodeToString(beweisSchluesselAus(testToken)) {
		t.Errorf("nach dem Abmelden von aussen: %x", k)
	}
	// Abgemeldet zu Hause: vergessen.
	app.BeweisMerken("http://nas:8097/", "")
	if len(app.liste.beweisSchluessel(s.ID)) != 0 {
		t.Error("nach dem Abmelden noch da")
	}
}

// Ein Schlüssel zu einem abgemeldeten Token (etwa von aussen) hält den Weg
// nicht auf, wenn der andere passt.
func TestBeweisMitZweitemSchluessel(t *testing.T) {
	app, _, s, aussen := aussenFall(t, "k-echt")
	app.liste.beweisSetzen(s.ID, true, hex.EncodeToString(beweisSchluesselAus("abgemeldet-123")))
	if ziel := app.StartAdresse(); ziel != aussen+"/" {
		t.Fatalf("mit veraltetem Schlüssel von aussen: %s", ziel)
	}
}

func TestOhneHeimnetzVonAussen(t *testing.T) {
	app, h, s, aussen := aussenFall(t, "k-echt")
	if ziel := app.StartAdresse(); ziel != aussen+"/" {
		t.Fatalf("Start: %s, soll %s/", ziel, aussen)
	}
	// Die Web-App von aussen gehört zum Server (Brücke, Player, Navigation).
	u, _ := url.Parse(aussen + "/")
	if g, ok := app.liste.Gehoert(u); !ok || g.ID != s.ID {
		t.Error("Adresse von aussen gehört nicht zum Server")
	}
	if app.Wohin(aussen+"/titel/1") != WegErlauben {
		t.Error("Adresse von aussen öffnet sich im Browser statt im Fenster")
	}
	// Geladen über aussen: die eingebaute Seite zeigt es.
	app.Geladen(aussen + "/")
	if app.ueberAussen() != s.ID {
		t.Error("Weg nicht gemerkt")
	}
	// Bricht das Laden zu Hause ab, geht es von aussen weiter statt zur Fehlerseite.
	app.LadenFehlgeschlagen(s.Adresse+"/", fehlerErreichbar)
	warte(t, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.navigiert) > 0
	})
	if h.navigiert[len(h.navigiert)-1] != aussen+"/" {
		t.Errorf("nach dem Abbruch: %v", h.navigiert)
	}
}

func TestAndererServerVonAussen(t *testing.T) {
	app, _, s, _ := aussenFall(t, "k-fremd")
	ziel := app.StartAdresse()
	if !strings.HasPrefix(ziel, seitenAdresse) || !strings.Contains(ziel, "fehler="+fehlerAndererServer) || !strings.Contains(ziel, "id="+s.ID) {
		t.Errorf("anderer Server: %s", ziel)
	}
}

func TestZuHauseLerntAdresseVonAussen(t *testing.T) {
	heim := helloServer(t, `{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"kennung":"k1","adresseAussen":"https://kino.example.ch/"}`, 200)
	h := &attrappe{}
	ordner := t.TempDir()
	app, _ := NeueApp(h, ordner, t.TempDir())
	// Ein Server aus einer Fassung ohne die neuen Felder.
	s, _ := app.liste.Merken(Server{Adresse: heim.URL, Name: "NAS"})
	if ziel := app.StartAdresse(); ziel != heim.URL+"/" {
		t.Fatalf("Start: %s", ziel)
	}
	app.Geladen(heim.URL + "/")
	warte(t, func() bool {
		l, _ := app.liste.Kopie()
		return len(l) == 1 && l[0].Kennung == "k1"
	})
	neu, _ := LadeServerliste(filepath.Join(ordner, "server.json"))
	if len(neu.Server) != 1 || neu.Server[0].AdresseAussen != "https://kino.example.ch" || neu.Server[0].ID != s.ID {
		t.Errorf("gespeichert: %+v", neu.Server)
	}
	if app.ueberAussen() != "" {
		t.Error("zu Hause gilt nicht als von aussen")
	}
	// Mit Adresse von aussen und erreichbarem Heimnetz: zu Hause.
	ziel, aussen, fehler := app.wegWaehlen(context.Background(), neu.Server[0])
	if ziel != heim.URL || aussen || fehler != "" {
		t.Errorf("zu Hause erreichbar: %s %v %q", ziel, aussen, fehler)
	}
}

func TestHalloLiestAdresseVonAussen(t *testing.T) {
	s := helloServer(t, `{"server":"Lumen","version":"1","kennung":"k9","adresseAussen":"https://kino.example.ch","unterwegs":true}`, 200)
	g, err := hallo(context.Background(), s.Client(), s.URL)
	if err != nil {
		t.Fatal(err)
	}
	if g.AdresseAussen != "https://kino.example.ch" || g.Kennung != "k9" || !g.Unterwegs {
		t.Errorf("hallo: %+v", g)
	}
}

// Die Adresse von aussen gehört erst zum Server, wenn /hello dort in dieser
// Sitzung dieselbe Kennung genannt hat — vorher keine Brücke, kein Fenster.
func TestAussenErstNachKennung(t *testing.T) {
	app, _, s, aussen := aussenFall(t, "k-echt")
	u, _ := url.Parse(aussen + "/")
	if _, ok := app.liste.Gehoert(u); ok {
		t.Fatal("ungeprüfte Adresse von aussen gehört schon zum Server")
	}
	if app.Wohin(aussen+"/") != WegExtern {
		t.Error("ungeprüfte Adresse von aussen öffnet sich im Fenster")
	}
	if _, ok := app.serverUrsprung(aussen + "/"); ok {
		t.Error("ungeprüfte Adresse von aussen bekommt die Brücke")
	}
	app.StartAdresse()
	if _, ok := app.liste.Gehoert(u); !ok {
		t.Fatal("nach geprüfter Kennung gehört sie dazu")
	}
	// Nennt der Server eine andere Adresse, gilt die Prüfung nicht mehr.
	if err := app.liste.VomServer(s.ID, Gefunden{Kennung: "k-echt", AdresseAussen: "https://anders.example.ch"}); err != nil {
		t.Fatal(err)
	}
	if err := app.liste.VomServer(s.ID, Gefunden{Kennung: "k-echt", AdresseAussen: aussen}); err != nil {
		t.Fatal(err)
	}
	if _, ok := app.liste.Gehoert(u); ok {
		t.Error("nach einer geänderten Adresse gilt die alte Prüfung weiter")
	}
}

func TestAussenFremdeKennungNieVertraut(t *testing.T) {
	app, _, _, aussen := aussenFall(t, "k-fremd")
	app.StartAdresse()
	u, _ := url.Parse(aussen + "/")
	if _, ok := app.liste.Gehoert(u); ok {
		t.Error("Adresse mit fremder Kennung gehört zum Server")
	}
}
