// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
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

// aussenFall: ein toter Server „zu Hause", einer „von aussen" mit Kennung,
// und eine App, die den ersten kennt.
func aussenFall(t *testing.T, kennungAussen string) (*App, *attrappe, Server, string) {
	t.Helper()
	tot := httptest.NewServer(nil)
	heim := tot.URL
	tot.Close()
	aussen := helloServer(t, `{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"kennung":"`+kennungAussen+`"}`, 200)
	h := &attrappe{}
	app, _ := NeueApp(h, t.TempDir(), t.TempDir())
	s, err := app.liste.Merken(Server{Adresse: heim, Name: "NAS", AdresseAussen: aussen.URL, Kennung: "k-echt"})
	if err != nil {
		t.Fatal(err)
	}
	return app, h, s, aussen.URL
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
