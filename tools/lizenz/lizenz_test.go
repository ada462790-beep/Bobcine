// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ohneUmgebung(string) string { return "" }

// Derselbe Schlüssel wie im Server-Test (Ed25519 unterschreibt
// deterministisch): Ändert sich das Format auf einer Seite, fällt es hier auf.
func TestGleichWieServer(t *testing.T) {
	b, err := os.ReadFile("../../server/internal/lizenz/testdata/golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	golden := strings.TrimSpace(string(b))
	l := lizenz{ID: "TESTLIZENZ234567", Stufe: pro, Server: "BOBCINESERVER234",
		Ausgestellt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		GueltigBis:  time.Date(2027, 12, 1, 0, 0, 0, 0, time.UTC)}
	s, err := ausstellen(platzhalter(), l)
	if err != nil {
		t.Fatal(err)
	}
	if s != golden {
		t.Fatalf("Werkzeug und Server schreiben verschieden:\n%s\n%s", s, golden)
	}
	// Der Platzhalter ist derselbe, der im Server eingebaut ist.
	eingebaut, err := os.ReadFile("../../server/internal/lizenz/oeffentlicher_schluessel.txt")
	if err != nil {
		t.Fatal(err)
	}
	oeff := base64.StdEncoding.EncodeToString(platzhalter().Public().(ed25519.PublicKey))
	if !strings.Contains(string(eingebaut), oeff) {
		t.Log("Im Server ist nicht (mehr) der Platzhalter eingebaut — gut so für den Verkauf.")
	}
	got, err := pruefen(platzhalter().Public().(ed25519.PublicKey), golden)
	if err != nil || got != l {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSchluesselUndAusstellen(t *testing.T) {
	var aus bytes.Buffer
	datei := filepath.Join(t.TempDir(), "geheim.txt")
	if err := run([]string{"schluessel", "-datei", datei}, &aus, ohneUmgebung); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(datei); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("geheime Datei: %v %v", fi, err)
	}
	var oeffText string
	for _, z := range strings.Split(aus.String(), "\n") {
		if strings.HasPrefix(z, "öffentlich") {
			oeffText = z[strings.LastIndex(z, " ")+1:]
		}
	}
	if strings.Contains(aus.String(), mustLesen(t, datei)) {
		t.Fatal("geheimer Schlüssel trotz -datei ausgegeben")
	}

	// Ausstellen mit diesem Paar, als JSON (wie der Shop-Dienst).
	aus.Reset()
	jetzt := time.Date(2027, 3, 15, 10, 0, 0, 0, time.UTC)
	uhr := func() time.Time { return jetzt }
	err := befehlAusstellen([]string{"-produkt", "plus-jahr", "-server", "BOBC-INES-ERVE-R234", "-geheim-datei", datei, "-json"},
		&aus, ohneUmgebung, uhr)
	if err != nil {
		t.Fatal(err)
	}
	var out ausgestellt
	if err := json.Unmarshal(aus.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Stufe != "plus" || out.Ultimate || out.GueltigBis == nil || !out.GueltigBis.Equal(jetzt.AddDate(1, 0, 0)) ||
		out.Server != "BOBCINESERVER234" || !gueltigeID(out.ID) {
		t.Fatalf("ausgestellt: %+v", out)
	}

	// Prüfen mit dem öffentlichen Teil.
	aus.Reset()
	if err := run([]string{"pruefen", "-oeffentlich", oeffText, out.Schluessel}, &aus, ohneUmgebung); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aus.String(), "gültig unterschrieben") || !strings.Contains(aus.String(), out.ID) {
		t.Fatalf("pruefen: %s", aus.String())
	}
	// Gegen den Platzhalter: falsche Unterschrift.
	if err := run([]string{"pruefen", "-platzhalter", out.Schluessel}, &aus, ohneUmgebung); err == nil {
		t.Fatal("fremde Unterschrift angenommen")
	}

	// Verlängern: dieselbe ID, Laufzeit ab dem alten Ablauf.
	aus.Reset()
	alt := out.GueltigBis.Format("2006-01-02")
	err = befehlAusstellen([]string{"-produkt", "plus-jahr", "-id", out.ID, "-ab", alt, "-geheim-datei", datei, "-json"},
		&aus, ohneUmgebung, uhr)
	if err != nil {
		t.Fatal(err)
	}
	var neu ausgestellt
	_ = json.Unmarshal(aus.Bytes(), &neu)
	if neu.ID != out.ID || !neu.GueltigBis.After(*out.GueltigBis) {
		t.Fatalf("verlängert: %+v", neu)
	}
}

func TestUltimateUndUmgebung(t *testing.T) {
	_, geheim, _ := ed25519.GenerateKey(nil)
	env := func(k string) string {
		if k == "BOBCINE_LIZENZ_GEHEIM" {
			return base64.StdEncoding.EncodeToString(geheim.Seed())
		}
		return ""
	}
	var aus bytes.Buffer
	if err := run([]string{"ausstellen", "-stufe", "ultimate"}, &aus, env); err != nil {
		t.Fatal(err)
	}
	l, err := pruefen(geheim.Public().(ed25519.PublicKey), aus.String())
	if err != nil || l.Stufe != pro || !l.GueltigBis.IsZero() || l.Server != "" {
		t.Fatalf("Ultimate: %+v %v", l, err)
	}
	// Ohne geheimen Schlüssel: Fehler statt still mit dem Platzhalter.
	if err := run([]string{"ausstellen", "-stufe", "plus", "-monate", "1"}, &aus, ohneUmgebung); err == nil {
		t.Fatal("ohne Schlüssel ausgestellt")
	}
	// Mit dem Platzhalter ausdrücklich: geht, -bis bis Ende des Tages.
	aus.Reset()
	if err := run([]string{"ausstellen", "-platzhalter", "-stufe", "plus", "-bis", "2099-01-31"}, &aus, ohneUmgebung); err != nil {
		t.Fatal(err)
	}
	l, err = pruefen(platzhalter().Public().(ed25519.PublicKey), aus.String())
	if err != nil || l.GueltigBis.Format(time.RFC3339) != "2099-01-31T23:59:59Z" {
		t.Fatalf("-bis: %+v %v", l, err)
	}
	for _, falsch := range [][]string{
		{"ausstellen", "-platzhalter", "-stufe", "gold"},
		{"ausstellen", "-platzhalter", "-produkt", "gibtsnicht"},
		{"ausstellen", "-platzhalter", "-stufe", "pro", "-server", "kurz"},
		{"ausstellen", "-platzhalter"},
		{"unbekannt"},
		{},
	} {
		if err := run(falsch, &aus, ohneUmgebung); err == nil {
			t.Errorf("%v angenommen", falsch)
		}
	}
}

func TestProdukte(t *testing.T) {
	l, err := produkteLesen("")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"plus-monat", "plus-jahr", "pro-monat", "pro-jahr", "ultimate"} {
		if _, ok := l.Produkte[n]; !ok {
			t.Fatalf("%s fehlt in preise.json", n)
		}
	}
	if u := l.Produkte["ultimate"]; u.Stufe != "pro" || u.Monate != 0 {
		t.Fatalf("Ultimate ist Pro ohne Ablauf: %+v", u)
	}
	var aus bytes.Buffer
	if err := run([]string{"produkte"}, &aus, ohneUmgebung); err != nil || !strings.Contains(aus.String(), "ultimate") {
		t.Fatalf("%v %s", err, aus.String())
	}
	kaputt := filepath.Join(t.TempDir(), "p.json")
	_ = os.WriteFile(kaputt, []byte(`{"produkte":{"x":{"stufe":"gold"}}}`), 0o644)
	if _, err := produkteLesen(kaputt); err == nil {
		t.Fatal("unbekannte Stufe in preise.json angenommen")
	}
}

func mustLesen(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}
