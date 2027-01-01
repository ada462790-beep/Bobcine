// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"net/http"
	"strings"
	"testing"
)

// connect-src kennt die eigene Adresse von aussen zusätzlich — für
// „Prüfen" in der Verwaltung — und sonst nichts; script-src bleibt, wie es
// ist.
func TestCSPMitAdresseVonAussen(t *testing.T) {
	alt := webVerbindenAuch
	t.Cleanup(func() { webVerbindenAuch = alt })
	webVerbindenAuch = func(*http.Request) string { return "https://kino.example.ch http://nas.example:8097" }
	csp := holen(t, webApp(""), "/", nil).Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "connect-src 'self' https://kino.example.ch http://nas.example:8097;") {
		t.Fatalf("connect-src: %s", csp)
	}
	for _, teil := range strings.Split(csp, ";") {
		f := strings.Fields(teil)
		if len(f) > 0 && f[0] != "connect-src" && strings.Contains(teil, "kino.example.ch") {
			t.Errorf("Adresse ausserhalb von connect-src: %s", teil)
		}
	}
	webVerbindenAuch = func(*http.Request) string { return "" }
	csp = holen(t, webApp(""), "/", nil).Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "connect-src 'self';") {
		t.Fatalf("ohne Adresse: %s", csp)
	}
}
