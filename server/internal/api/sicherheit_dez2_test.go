// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"net/http"
	"strings"
	"testing"
)

// Wege ohne Anmeldung: Eine fremde Webseite (Origin passt nicht zum Host)
// darf sie nicht auslösen; Apps schicken keinen Origin.
func TestFremderUrsprungOhneAnmeldung(t *testing.T) {
	h := newHarness(t)
	schicke := func(origin string) int {
		req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/unlock", strings.NewReader(`{"name":"Alex","secret":"falsch"}`))
		req.Header.Set("Content-Type", "text/plain")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := schicke("https://boese.example"); c != http.StatusForbidden {
		t.Errorf("fremde Seite: %d, erwartet 403", c)
	}
	if c := schicke(""); c == http.StatusForbidden {
		t.Errorf("App ohne Origin abgewiesen: %d", c)
	}
	if c := schicke(h.srv.URL); c == http.StatusForbidden {
		t.Errorf("eigene Seite abgewiesen: %d", c)
	}
}

// Die eigene Verwaltungssperre ändern verlangt den bisherigen Code (hier
// das Profil-Passwort) — sonst bestätigte die neue Sperre jede
// Rechte-Änderung.
func TestSperreAendernVerlangtBestaetigung(t *testing.T) {
	h := newHarness(t)
	h.ohneBestaetigung = true
	resp, raw := h.do("PUT", "/api/v1/admin/lock", `{"kind":"pin","secret":"9999"}`, h.tok)
	if resp.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("ohne Bestätigung: %d %s", resp.StatusCode, raw)
	}
	h.ohneBestaetigung = false
	resp, raw = h.do("PUT", "/api/v1/admin/lock", `{"kind":"pin","secret":"9999"}`, h.tok)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mit Bestätigung: %d %s", resp.StatusCode, raw)
	}
}

// Von unterwegs zählt nur der Name: Erfundene Profil-Kennungen legen keine
// eigenen Zähler an (die gemeinsame Obergrenze fiele sonst weg).
func TestUnterwegsKeineErfundenenKennungen(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 3; i++ {
		req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/unlock",
			strings.NewReader(`{"profileId":"acc_erfunden`+string(rune('a'+i))+`","secret":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Versuch %d: %d, erwartet 401", i, resp.StatusCode)
		}
	}
	h.api.bremse.mu.Lock()
	defer h.api.bremse.mu.Unlock()
	for k := range h.api.bremse.nach {
		if strings.Contains(k, "acc_erfunden") {
			t.Errorf("Zähler für erfundene Kennung: %s", k)
		}
	}
}
