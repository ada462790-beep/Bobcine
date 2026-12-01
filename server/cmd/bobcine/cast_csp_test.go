// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"io/fs"
	"strings"
	"testing"
)

// Die Oberfläche lädt Skripte nur von sich selbst — mit genau einer
// Ausnahme: den Pfaden des Cast-Programms auf www.gstatic.com (cast.js).
// Kein anderer fremder Host, nicht der ganze gstatic-Host.
func TestCSPNurCastAusnahme(t *testing.T) {
	rec := holen(t, webApp(""), "/", nil)
	csp := rec.Header().Get("Content-Security-Policy")
	var skripte []string
	for _, teil := range strings.Split(csp, ";") {
		f := strings.Fields(teil)
		if len(f) > 0 && f[0] == "script-src" {
			skripte = f[1:]
		}
	}
	erlaubt := map[string]bool{
		"'self'":                                true,
		"https://www.gstatic.com/cv/js/sender/": true,
		"https://www.gstatic.com/cast/sdk/libs/sender/": true,
		"https://www.gstatic.com/eureka/clank/":         true,
	}
	if len(skripte) != len(erlaubt) {
		t.Fatalf("script-src: %q", skripte)
	}
	for _, q := range skripte {
		if !erlaubt[q] {
			t.Errorf("script-src erlaubt %q", q)
		}
	}
	for _, d := range []string{"connect-src 'self'", "frame-ancestors 'none'", "object-src 'none'"} {
		if !strings.Contains(csp, d) {
			t.Errorf("CSP ohne %q: %s", d, csp)
		}
	}
}

// Google lädt allein cast.js — und nur in einer Funktion, die erst ein
// Klick auf Cast aufruft (sdkLaden), nicht beim Laden des Moduls.
func TestNurCastJsLaedtGoogle(t *testing.T) {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		t.Fatal(err)
	}
	_ = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !(strings.HasSuffix(p, ".js") || strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".css")) {
			return err
		}
		b, _ := fs.ReadFile(sub, p)
		if p != "cast.js" && strings.Contains(string(b), "gstatic.com") {
			t.Errorf("%s nennt gstatic.com — fremde Skripte gehören nach cast.js", p)
		}
		return nil
	})
	b, err := fs.ReadFile(sub, "cast.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	i := strings.Index(src, "function sdkLaden()")
	j := strings.Index(src, "document.createElement('script')")
	if i < 0 || j < i || strings.Count(src, "document.createElement('script')") != 1 {
		t.Fatal("cast.js: das Skript von Google darf nur in sdkLaden() entstehen")
	}
	if !strings.Contains(src, "localStorage.getItem(MERKER) === '1'") {
		t.Fatal("cast.js: Chromecast muss standardmässig aus sein")
	}
}
