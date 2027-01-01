// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Was die App gegen Fremdes schützt: Updates nur über https, alte
// Installer räumen sich weg, Berechtigungen, die die Web-App nie braucht,
// lehnt die App ab, und die echte Veröffentlichung v0.1.67 (seit ihr nur
// noch Bobcine-Setup) besteht die Prüfung des Updates.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUpdateNurUeberHttps(t *testing.T) {
	u := &Aktualisierer{Repo: standardRepository, Version: "0.4.0"}
	for _, a := range []string{"http://github.com/x/pruefsummen.txt", "ftp://x/y", "file:///C:/x.exe", "//github.com/x"} {
		if _, err := u.holen(context.Background(), a, "*/*"); err != errUnverschluesselt {
			t.Errorf("%s: %v", a, err)
		}
	}
	v := &Veroeffentlichung{Version: "0.5.0", Tag: "v0.5.0", dateien: map[string]string{
		InstallerName("0.5.0"): "http://example.invalid/setup.exe",
		"pruefsummen.txt":      "http://example.invalid/pruefsummen.txt",
		"pruefsummen.txt.sig":  "http://example.invalid/pruefsummen.txt.sig",
	}}
	if _, err := u.InstallerLaden(context.Background(), v, t.TempDir()); err != errUnverschluesselt {
		t.Errorf("InstallerLaden über http: %v", err)
	}
	// Eine Weiterleitung von https auf http wird nicht befolgt.
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.invalid/setup.exe", http.StatusFound)
	}))
	defer s.Close()
	c := s.Client()
	c.CheckRedirect = nurVerschluesseltWeiter
	u.HTTP = c
	if _, err := u.holen(context.Background(), s.URL+"/setup.exe", "*/*"); err == nil {
		t.Error("Weiterleitung auf http befolgt")
	}
	if u2 := (&Aktualisierer{}); u2.client().CheckRedirect == nil {
		t.Error("Standard-Client ohne Prüfung der Weiterleitungen")
	}
}

func TestAlteInstallerWeg(t *testing.T) {
	installer := []byte("MZ das ist ein Installer")
	s, aufraeumen := githubAttrappe(t, "v0.5.0", installer, "")
	defer aufraeumen()
	ordner := t.TempDir()
	alt := time.Now().Add(-48 * time.Hour)
	for _, n := range []string{"Bobcine-Setup-0.4.0-windows-x64.exe", "Bobine-Setup-0.3.0-windows-x64.exe",
		"Bobcine-Setup-0.4.0-windows-x64.exe.123.teil", "frisch.exe.456.teil", "notiz.txt"} {
		p := filepath.Join(ordner, n)
		if err := os.WriteFile(p, []byte("alt"), 0o600); err != nil {
			t.Fatal(err)
		}
		if n != "frisch.exe.456.teil" {
			os.Chtimes(p, alt, alt)
		}
	}
	u := &Aktualisierer{Repo: standardRepository, Version: "0.4.0", API: s.URL}
	v, err := u.Neueste(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.InstallerLaden(context.Background(), v, ordner); err != nil {
		t.Fatal(err)
	}
	var namen []string
	eintraege, _ := os.ReadDir(ordner)
	for _, e := range eintraege {
		namen = append(namen, e.Name())
	}
	soll := map[string]bool{"Bobcine-Setup-0.5.0-windows-x64.exe": true, "frisch.exe.456.teil": true, "notiz.txt": true}
	if len(namen) != len(soll) {
		t.Fatalf("im Ordner: %v", namen)
	}
	for _, n := range namen {
		if !soll[n] {
			t.Errorf("liegt noch da: %s", n)
		}
	}
}

func TestBerechtigungAblehnen(t *testing.T) {
	for art, soll := range map[uint32]bool{
		0: false, // unbekannt
		1: true, 2: true, 3: true, 4: true, 5: true, 6: true,
		7:  false, // mehrere Downloads
		8:  true,
		9:  false, // automatische Wiedergabe — der Player braucht sie
		10: true, 11: true, 12: true,
		13: false,
	} {
		if BerechtigungAblehnen(art) != soll {
			t.Errorf("Art %d: %v", art, !soll)
		}
	}
}

// Die echte Veröffentlichung v0.1.67: Seit ihr hängt der Installer nur noch
// als Bobcine-Setup an (die Namen Bobine- und Lumen-Setup fielen weg). Die
// App muss genau ihn finden, und Unterschrift und Fassungszeile müssen mit
// dem eingebauten Schlüssel passen.
const echteSummen0167 = `# bobcine-version: v0.1.67
# bobine-version: v0.1.67
# lumen-version: v0.1.67
4794794f870ac63619d537ccc0bc331a3fea9617ad6347b34075af31de392bfe  Bobcine-Setup-0.1.67-windows-x64.exe
131b39f014685341279c87a378eb1578e0259f093f0934e467e264a407ca757c  DRITTSOFTWARE.md
5f2354d0398f37dfb7860cd444ca57a3485d61a6728cc4f35a46b8286c8e47b8  LICENSE.txt
baa30626aa60f1ef2652cfb64189a76239af604004f2e7e050254462eadd0341  THIRD_PARTY.md
20f92d1e40bba3ae4b4ad79bd522196e1b4b279403ef66ff1263d7109f7eacae  bobcine-fernseher.apk
dbb11cc189405fbfbe372dbe6ddbc22a33b927801d73e7bfe0a58a94595f4505  bobcine-handy.apk
902b4b82a9ea7730565f6241e0739c64165e418a9280a8a30401892380d957e6  bobcine-linux-amd64.tar.gz
b225a96305e45feeeb24fd10362db51996e8600371900e0695485bf502a6f533  bobcine-linux-arm.tar.gz
9ed0bd77551159841edd33a9f46f2b5cc303cba5d07a43722b5684db1868ce4f  bobcine-linux-arm64.tar.gz
0c6367b893da6776e68b5d26c3c7d6edf1da3cfd98cf5b393e0ef863ea3cbcf4  bobcine-macos-amd64.tar.gz
0800a333ab548ee4be693998f06dfa77c2dddf654c80b2a376b733dd6f1d879c  bobcine-macos-arm64.tar.gz
6041ef9450917e015e18f2d9dc889b782540641b8b61513f9df6711d68495c03  bobcine-v0.1.67-synology-aarch64.spk
ef5f4193a1cf54a723ea3180202b5925243ba1be1e72ae2808f2baf6edf6a950  bobcine-v0.1.67-synology-x86_64.spk
eaff9bfde9cd09bae84f66ff5bcad9095f794a5cc30d11af7f1040cb75e654ed  bobcine-windows-amd64.zip
a875037e9322531145b54d9a7dc19b79d8577d21fb401d19c88943b8558fd96b  docker-compose.helfer.yml
`

const echteSignatur0167 = "bFE/CigWn29sZNDgYuOgVdlMUTorf65cKWHWOrzjCPImF78eCLGGJ4SwpErVaWuSss4rbRbzVQDIx599J3z/Cg=="

func TestEchteVeroeffentlichung0167(t *testing.T) {
	if err := pruefeSummen([]byte(echteSummen0167), []byte(echteSignatur0167), "v0.1.67"); err != nil {
		t.Fatalf("Prüfung: %v", err)
	}
	// Unter anderem Tag gilt sie nicht.
	if err := pruefeSummen([]byte(echteSummen0167), []byte(echteSignatur0167), "v0.1.68"); err == nil {
		t.Error("unter fremdem Tag angenommen")
	}
	v := &Veroeffentlichung{Version: "0.1.67", Tag: "v0.1.67", dateien: map[string]string{
		"Bobcine-Setup-0.1.67-windows-x64.exe": "https://example.invalid/a",
		"pruefsummen.txt":                      "https://example.invalid/b", "pruefsummen.txt.sig": "https://example.invalid/c",
	}}
	name := v.installerName()
	if name != "Bobcine-Setup-0.1.67-windows-x64.exe" {
		t.Fatalf("Installer: %q", name)
	}
	if s, ok := summeFuer([]byte(echteSummen0167), name); !ok || len(s) != 64 {
		t.Errorf("Prüfsumme für %s: %q %v", name, s, ok)
	}
	if !Neuer("0.1.67", "0.1.66") || Neuer("0.1.66", "0.1.67") {
		t.Error("Fassungsvergleich")
	}
}

// Der Installer ist über 100 MB gross: Eine feste Gesamtzeit bräche ihn an
// einem langsamen Anschluss immer ab. Die übrigen Abfragen behalten ihre.
func TestInstallerOhneFesteGesamtzeit(t *testing.T) {
	u := &Aktualisierer{}
	if c := u.ladeClient(); c.Timeout != 0 || c.CheckRedirect == nil {
		t.Errorf("Installer: Gesamtzeit %v, Weiterleitungen geprüft: %v", c.Timeout, c.CheckRedirect != nil)
	}
	if u.client().Timeout == 0 {
		t.Error("kleine Abfragen ohne Gesamtzeit")
	}
}
