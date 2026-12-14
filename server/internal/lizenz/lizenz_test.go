// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package lizenz

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// Die Lizenz hinter testdata/golden.txt. Dieselbe Datei prüft das Werkzeug
// (tools/lizenz) — so schreiben beide dasselbe Format.
var goldenLizenz = Lizenz{
	ID:          "TESTLIZENZ234567",
	Stufe:       Pro,
	Ausgestellt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	GueltigBis:  time.Date(2027, 12, 1, 0, 0, 0, 0, time.UTC),
	Server:      "BOBCINESERVER234",
}

func golden(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func TestGoldenGleichWieWerkzeug(t *testing.T) {
	_, geheim := Platzhalter()
	s, err := Ausstellen(geheim, goldenLizenz)
	if err != nil {
		t.Fatal(err)
	}
	if s != golden(t) {
		t.Fatalf("Format hat sich geändert:\n%s\nstatt\n%s", s, golden(t))
	}
	oeff, platzhalter, err := Oeffentlich()
	if err != nil || !platzhalter {
		t.Fatalf("eingebaut sollte der Platzhalter sein: %v %v", platzhalter, err)
	}
	l, err := Pruefen(oeff, s)
	if err != nil {
		t.Fatal(err)
	}
	if l != goldenLizenz {
		t.Fatalf("gelesen %+v, erwartet %+v", l, goldenLizenz)
	}
}

func TestUnterschrift(t *testing.T) {
	oeff, geheim := Platzhalter()
	l := Lizenz{ID: NeueID(), Stufe: Plus, Ausgestellt: time.Now().Truncate(time.Second).UTC()}
	s, err := Ausstellen(geheim, l)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s, Praefix) {
		t.Fatalf("ohne Präfix: %s", s)
	}
	got, err := Pruefen(oeff, s)
	if err != nil || got != l || !got.Unbegrenzt() || got.Ultimate() {
		t.Fatalf("%+v %v", got, err)
	}

	// Eingefügt mit Umbrüchen, Gliederung und klein: geht.
	var gegliedert strings.Builder
	for i, r := range strings.ToLower(s) {
		if i > 5 && i%7 == 0 {
			gegliedert.WriteString("-\n ")
		}
		gegliedert.WriteRune(r)
	}
	if _, err := Pruefen(oeff, "  "+gegliedert.String()+"\n"); err != nil {
		t.Fatalf("gegliedert: %v", err)
	}

	// Ein anderer Schlüssel: abgelehnt.
	fremd, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := Pruefen(fremd, s); !errors.Is(err, ErrUnterschrift) {
		t.Fatalf("fremder Schlüssel: %v", err)
	}
	// Ein Zeichen verändert (Stufe hochsetzen versucht): abgelehnt.
	roh := []byte(s)
	i := len(Praefix) + 2
	if roh[i] == 'A' {
		roh[i] = 'B'
	} else {
		roh[i] = 'A'
	}
	if _, err := Pruefen(oeff, string(roh)); err == nil {
		t.Fatal("veränderter Schlüssel angenommen")
	}
	// Abgeschnitten, Unsinn, leer.
	for _, kaputt := range []string{s[:len(s)-10], "BOBC-HALLO", "", "hallo", Praefix} {
		if _, err := Pruefen(oeff, kaputt); err == nil {
			t.Fatalf("%q angenommen", kaputt)
		}
	}
}

func TestAusstellenPrueftEingaben(t *testing.T) {
	_, geheim := Platzhalter()
	jetzt := time.Now().UTC()
	for name, l := range map[string]Lizenz{
		"gratis":       {ID: NeueID(), Stufe: Gratis, Ausgestellt: jetzt},
		"id":           {ID: "kurz", Stufe: Pro, Ausgestellt: jetzt},
		"server":       {ID: NeueID(), Stufe: Pro, Ausgestellt: jetzt, Server: "X"},
		"ablauf davor": {ID: NeueID(), Stufe: Pro, Ausgestellt: jetzt, GueltigBis: jetzt.Add(-time.Hour)},
		"ohne datum":   {ID: NeueID(), Stufe: Pro},
	} {
		if _, err := Ausstellen(geheim, l); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}

func TestAblaufUndKulanz(t *testing.T) {
	ab := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	l := &Lizenz{ID: NeueID(), Stufe: Plus, Ausgestellt: ab.AddDate(0, -1, 0), GueltigBis: ab}

	if st := Wirksam(nil, ab); st.Stufe != Gratis || st.Kulanz {
		t.Fatalf("ohne Lizenz: %+v", st)
	}
	if st := Wirksam(l, ab.Add(-time.Hour)); st.Stufe != Plus || st.Kulanz || st.Abgelaufen {
		t.Fatalf("gültig: %+v", st)
	}
	st := Wirksam(l, ab.Add(29*24*time.Hour))
	if st.Stufe != Plus || !st.Kulanz || !st.KulanzBis.Equal(ab.Add(Kulanz)) {
		t.Fatalf("in der Kulanz: %+v", st)
	}
	if st := Wirksam(l, ab.Add(Kulanz)); st.Stufe != Gratis || !st.Abgelaufen {
		t.Fatalf("nach der Kulanz: %+v", st)
	}
	// Ohne Ablauf: gilt immer — Ultimate.
	u := &Lizenz{ID: NeueID(), Stufe: Pro, Ausgestellt: ab}
	if st := Wirksam(u, ab.AddDate(50, 0, 0)); st.Stufe != Pro || !u.Ultimate() {
		t.Fatalf("Ultimate: %+v", st)
	}

	// Erneuern: erst in den letzten sieben Tagen, nie ohne Ablauf.
	if l.ErneuernFaellig(ab.Add(-8 * 24 * time.Hour)) {
		t.Fatal("zu früh fällig")
	}
	if !l.ErneuernFaellig(ab.Add(-6*24*time.Hour)) || !l.ErneuernFaellig(ab.Add(40*24*time.Hour)) {
		t.Fatal("nicht fällig")
	}
	if u.ErneuernFaellig(ab) {
		t.Fatal("Ultimate fällig")
	}
}

func TestStufen(t *testing.T) {
	if !Darf(Plus, HardwareUmwandlung) || Darf(Gratis, HardwareUmwandlung) {
		t.Fatal("Hardware gehört zu Plus")
	}
	if !Darf(Plus, Helfer) || Darf(Gratis, Helfer) || Helfer != "helfer" {
		t.Fatal("Umwandlungs-Helfer gehört zu Plus")
	}
	if Darf(Plus, Unterwegs) || Darf(Plus, Zusammen) || !Darf(Pro, Zusammen) {
		t.Fatal("Unterwegs und Gemeinsam gehören zu Pro")
	}
	if !Darf(Gratis, Funktion("abspielen")) {
		t.Fatal("was nicht in der Tabelle steht, ist frei")
	}
	for f := range Benoetigt {
		if !Darf(Pro, f) {
			t.Fatalf("Pro enthält nicht alles: %s", f)
		}
	}
	if Grenze(Gratis) != 2 || Grenze(Plus) != 6 || Grenze(Pro) != 0 {
		t.Fatal("Profilgrenzen")
	}
	if StufeFuerProfile(2) != Gratis || StufeFuerProfile(3) != Plus || StufeFuerProfile(7) != Pro {
		t.Fatal("StufeFuerProfile")
	}
	for _, s := range []Stufe{Gratis, Plus, Pro} {
		if z, ok := StufeAus(s.String()); !ok || z != s {
			t.Fatalf("StufeAus(%s)", s)
		}
	}
}

func TestSchluesselLesen(t *testing.T) {
	p, _ := Platzhalter()
	alt := Schluessel
	t.Cleanup(func() { Schluessel = alt })
	fremd, _, _ := ed25519.GenerateKey(rand.Reader)
	Schluessel = "  " + b64(fremd) + "\n"
	oeff, platzhalter, err := Oeffentlich()
	if err != nil || platzhalter || oeff.Equal(p) {
		t.Fatalf("Build-Variable nicht genommen: %v %v", platzhalter, err)
	}
	Schluessel = "kaputt"
	if _, _, err := Oeffentlich(); err == nil {
		t.Fatal("kaputter Schlüssel angenommen")
	}
}

func b64(k ed25519.PublicKey) string { return base64.StdEncoding.EncodeToString(k) }
