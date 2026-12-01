// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Bobcine hiess früher Bobine, davor Lumen. Was die Windows-App dafür tut:
// Server aller Namen erkennen, die Ordner von früher übernehmen,
// Umgebungsvariablen aller Namen lesen, Veröffentlichungen mit alten und
// neuem Namen verstehen.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServerBeiderNamen(t *testing.T) {
	ctx := context.Background()
	c := &http.Client{Timeout: 3 * time.Second}
	for antwort, soll := range map[string]bool{
		`{"server":"Lumen","produkt":"Bobcine","version":"1.0.0"}`: true, // Bobcine-Server
		`{"server":"Lumen","version":"0.4.0"}`:                     true, // Server einer Lumen-Fassung
		`{"server":"Lumen","produkt":"Bobine","version":"0.1.40"}`: true, // Server einer Bobine-Fassung
		`{"server":"Bobine","version":"2.0.0"}`:                    true,
		`{"server":"Bobcine","version":"2.0.0"}`:                   true, // falls er sich einmal so nennt
		`{"server":"Emby","produkt":"Emby"}`:                       false,
	} {
		s := helloServer(t, antwort, 200)
		_, err := Pruefen(ctx, c, s.URL)
		if (err == nil) != soll {
			t.Errorf("%s: %v", antwort, err)
		}
	}
}

func TestOrdnerUebernehmen(t *testing.T) {
	wurzel := t.TempDir()
	alt, neu := filepath.Join(wurzel, "Lumen"), filepath.Join(wurzel, "Bobcine")
	if err := os.MkdirAll(filepath.Join(alt, "EBWebView", "Default"), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(alt, "server.json"), []byte(`[{"adresse":"http://nas:8097"}]`), 0o600)
	os.WriteFile(filepath.Join(alt, "EBWebView", "Default", "Cookies"), []byte("keks"), 0o600)

	if m := ordnerUebernehmen(alt, neu, false); len(m) != 1 || !strings.Contains(m[0], "übernommen") {
		t.Fatalf("Meldung: %v", m)
	}
	if b, _ := os.ReadFile(filepath.Join(neu, "server.json")); !strings.Contains(string(b), "nas:8097") {
		t.Fatal("Serverliste fehlt")
	}
	if b, _ := os.ReadFile(filepath.Join(neu, "EBWebView", "Default", "Cookies")); string(b) != "keks" {
		t.Fatal("WebView2-Profil fehlt")
	}
	if _, err := os.Stat(alt); !os.IsNotExist(err) {
		t.Fatal("der alte Ordner liegt noch da")
	}

	// Ein zweites Mal: Es gibt den neuen schon — nichts tun, auch wenn
	// wieder ein alter auftaucht.
	os.MkdirAll(alt, 0o700)
	os.WriteFile(filepath.Join(alt, "server.json"), []byte(`[]`), 0o600)
	if m := ordnerUebernehmen(alt, neu, true); m != nil {
		t.Fatalf("zweites Mal: %v", m)
	}
	if b, _ := os.ReadFile(filepath.Join(neu, "server.json")); !strings.Contains(string(b), "nas:8097") {
		t.Fatal("die neue Serverliste wurde überschrieben")
	}

	// Gibt es keinen alten, passiert nichts.
	if m := ordnerUebernehmen(filepath.Join(wurzel, "gibtsnicht"), filepath.Join(wurzel, "x"), true); m != nil {
		t.Fatal(m)
	}
}

func TestUmgebungBeiderNamen(t *testing.T) {
	t.Setenv("BOBCINE_PROBE_DESKTOP", "")
	t.Setenv("BOBINE_PROBE_DESKTOP", "")
	t.Setenv("LUMEN_PROBE_DESKTOP", "alt")
	if umgebung("BOBCINE_PROBE_DESKTOP") != "alt" {
		t.Fatal("LUMEN_… wird nicht gelesen")
	}
	t.Setenv("BOBINE_PROBE_DESKTOP", "mittel")
	if umgebung("BOBCINE_PROBE_DESKTOP") != "mittel" {
		t.Fatal("BOBINE_… hat keinen Vorrang vor LUMEN_…")
	}
	t.Setenv("BOBCINE_PROBE_DESKTOP", "neu")
	if umgebung("BOBCINE_PROBE_DESKTOP") != "neu" {
		t.Fatal("BOBCINE_… hat keinen Vorrang")
	}
}

// Eine Veröffentlichung, die (noch) nur den Installer unter dem alten
// Namen trägt und nur die alte Fassungszeile.
func TestAlterInstallerName(t *testing.T) {
	for i, n := range AltInstallerNamen("v0.6.0") {
		praefix := altFassungsPraefixe[i]
		t.Run(n, func(t *testing.T) { alterInstaller(t, n, praefix) })
	}
	if InstallerName("v1.2.3") != "Bobcine-Setup-1.2.3-windows-x64.exe" {
		t.Fatal(InstallerName("v1.2.3"))
	}
	if a := AltInstallerNamen("1.2.3"); len(a) != 2 || a[0] != "Bobine-Setup-1.2.3-windows-x64.exe" || a[1] != "Lumen-Setup-1.2.3-windows-x64.exe" {
		t.Fatal(a)
	}
}

func alterInstaller(t *testing.T, name, praefix string) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	alt := signierSchluessel
	signierSchluessel = base64.StdEncoding.EncodeToString(pub)
	defer func() { signierSchluessel = alt }()

	installer := []byte("MZ alter Name")
	sum := sha256.Sum256(installer)
	summen := fmt.Sprintf("%s v0.6.0\n%s  %s\n", praefix, hex.EncodeToString(sum[:]), name)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(summen)))
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + repository + "/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v0.6.0","assets":[{"name":%q,"browser_download_url":%q},
				{"name":"pruefsummen.txt","browser_download_url":%q},{"name":"pruefsummen.txt.sig","browser_download_url":%q}]}`,
				name, s.URL+"/dl/i", s.URL+"/dl/s", s.URL+"/dl/g")
		case "/dl/i":
			w.Write(installer)
		case "/dl/s":
			fmt.Fprint(w, summen)
		case "/dl/g":
			fmt.Fprint(w, sig)
		}
	}))
	defer s.Close()
	u := &Aktualisierer{Repo: repository, Version: "0.5.0", API: s.URL}
	v, err := u.Neueste(context.Background())
	if err != nil || !v.HatInstaller() {
		t.Fatalf("%+v %v", v, err)
	}
	pfad, err := u.InstallerLaden(context.Background(), v, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(pfad) != name {
		t.Fatal(pfad)
	}
}

func TestFassungszeilenWiderspruch(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	alt := signierSchluessel
	signierSchluessel = base64.StdEncoding.EncodeToString(pub)
	defer func() { signierSchluessel = alt }()
	for summen, ok := range map[string]bool{
		"# bobcine-version: v1.0.0\n# lumen-version: v1.0.0\n":                           true,
		"# bobcine-version: v1.0.0\n":                                                    true,
		"# lumen-version: v1.0.0\n":                                                      true,
		"# bobine-version: v1.0.0\n":                                                     true,
		"# bobcine-version: v1.0.0\n# bobine-version: v1.0.0\n# lumen-version: v1.0.0\n": true,
		"# bobcine-version: v1.0.0\n# bobine-version: v0.9.0\n":                          false,
		"# bobcine-version: v1.0.0\n# lumen-version: v0.9.0\n":                           false,
	} {
		sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(summen))))
		if err := pruefeSummen([]byte(summen), sig, "v1.0.0"); (err == nil) != ok {
			t.Errorf("%q: %v", summen, err)
		}
	}
}

// Liegen ein Bobine- und ein Lumen-Ordner da, kommt der Bobine-Ordner (der
// jüngere); der Lumen-Ordner bleibt unberührt.
func TestBobineVorLumen(t *testing.T) {
	wurzel := t.TempDir()
	neu := filepath.Join(wurzel, "Bobcine")
	for _, n := range altNamen {
		os.MkdirAll(filepath.Join(wurzel, n), 0o700)
		os.WriteFile(filepath.Join(wurzel, n, "server.json"), []byte(n), 0o600)
	}
	for _, n := range altNamen {
		ordnerUebernehmen(filepath.Join(wurzel, n), neu, true)
	}
	if b, _ := os.ReadFile(filepath.Join(neu, "server.json")); string(b) != "Bobine" {
		t.Fatalf("übernommen: %q", b)
	}
	if _, err := os.Stat(filepath.Join(wurzel, "Lumen", "server.json")); err != nil {
		t.Fatal("der Lumen-Ordner wurde angefasst")
	}
}
