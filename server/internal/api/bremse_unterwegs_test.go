// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bobcine/internal/store"
)

// proxyVersuch: Anmelden über einen Reverse-Proxy im Heimnetz (er reicht
// X-Forwarded-For weiter, alle kommen mit seiner Adresse an).
func proxyVersuch(t *testing.T, h *harness, koerper string) (int, map[string]string) {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/v1/unlock", strings.NewReader(koerper))
	req.RemoteAddr = "192.168.1.2:40000"
	req.Host = "192.168.1.10:8097"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	rec := httptest.NewRecorder()
	h.srv.Config.Handler.ServeHTTP(rec, req)
	var out map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// Hinter einem Reverse-Proxy gibt es keinen gemeinsamen Zähler für die
// Adresse des Proxys mehr: Wer Leas PIN rät, sperrt Tom nicht aus.
func TestProxyKeinGemeinsamerZaehler(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	h.st.CreateAccount(ctx, store.NewAccount{Name: "Lea", LockKind: "pin", Secret: "4711"})
	h.st.CreateAccount(ctx, store.NewAccount{Name: "Tom", LockKind: "pin", Secret: "8642"})
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.2:40000"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	if q := quelle(req); q != bremseAussen {
		t.Fatalf("quelle hinter dem Proxy: %q", q)
	}
	// Von unterwegs sagt die Bremse nicht „bitte warten" (das verriete,
	// dass es Lea gibt), sondern lehnt ab wie ein falscher PIN — gebremst
	// ist, wenn danach auch der richtige PIN nicht durchkommt.
	for i := 0; i < 8; i++ {
		proxyVersuch(t, h, `{"name":"Lea","secret":"0000"}`)
	}
	if c, _ := proxyVersuch(t, h, `{"name":"Lea","secret":"4711"}`); c == 200 {
		t.Fatal("Rateversuche an Lea über den Proxy ungebremst")
	}
	if c, out := proxyVersuch(t, h, `{"name":"Tom","secret":"8642"}`); c != 200 {
		t.Fatalf("Tom über den Proxy ausgesperrt: %d %v", c, out)
	}
}

// Volle gemeinsame Obergrenze: Unbekannte Namen werden abgewiesen (mit
// derselben Antwort wie ein falscher PIN), bekannte Profile melden sich an.
func TestObergrenzeSperrtBekannteNicht(t *testing.T) {
	h := newHarness(t)
	h.st.CreateAccount(t.Context(), store.NewAccount{Name: "Lea", LockKind: "pin", Secret: "4711"})
	b := h.api.bremse
	b.mu.Lock()
	for i := 0; i < aussenFehlJeFenst; i++ {
		b.aussen[bremseAussen] = append(b.aussen[bremseAussen], time.Now())
	}
	b.mu.Unlock()
	c, body := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Niemand","secret":"0000"}`)
	if c != http.StatusUnauthorized || !strings.Contains(body, `"falsch"`) {
		t.Fatalf("unbekannter Name bei voller Obergrenze: %d %s", c, body)
	}
	if c, body := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Lea","secret":"4711"}`); c != 200 {
		t.Fatalf("Lea bei voller Obergrenze ausgesperrt: %d %s", c, body)
	}
}

// Von unterwegs höchstens zehn Fehlversuche je Profil in 24 Stunden; dann
// nur noch zu Hause — auch mit dem richtigen PIN und auch über den Proxy.
// Zu Hause gilt weiter die bisherige Bremse.
func TestUnterwegsTagesGrenze(t *testing.T) {
	h := newHarness(t)
	lea, _ := h.st.CreateAccount(t.Context(), store.NewAccount{Name: "Lea", LockKind: "pin", Secret: "4711"})
	pauseWeg := func() {
		b := h.api.bremse
		b.mu.Lock()
		for _, st := range b.nach {
			st.bis = time.Time{}
		}
		b.mu.Unlock()
	}
	for i := 0; i < unterwegsTagesGrenze; i++ {
		pauseWeg()
		if c, body := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Lea","secret":"0000"}`); c != http.StatusUnauthorized {
			t.Fatalf("Versuch %d: %d %s", i, c, body)
		}
	}
	pauseWeg()
	c, body := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Lea","secret":"4711"}`)
	if c != http.StatusForbidden || !strings.Contains(body, "nur_zu_hause_anmelden") {
		t.Fatalf("nach zehn Fehlversuchen: %d %s", c, body)
	}
	if c, out := proxyVersuch(t, h, `{"name":"Lea","secret":"4711"}`); c != http.StatusForbidden || out["code"] != "nur_zu_hause_anmelden" {
		t.Fatalf("über den Proxy: %d %v", c, out)
	}
	// Englisch übersetzt.
	req := httptest.NewRequest("POST", "/api/v1/unlock", strings.NewReader(`{"name":"Lea","secret":"4711"}`))
	req.Host = "vermittler.example:8443"
	req.Header.Set("Accept-Language", "en-US")
	rec := httptest.NewRecorder()
	VonAussen(h.api.Handler()).ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "only sign in at home") {
		t.Fatalf("Meldung auf Englisch: %s", rec.Body.String())
	}
	// Ein anderer unbekannter Name ist genauso begrenzt (nichts verrät,
	// ob es das Profil gibt).
	for i := 0; i < unterwegsTagesGrenze; i++ {
		pauseWeg()
		h.unterwegs("POST", "/api/v1/unlock", `{"name":"Niemand","secret":"0000"}`)
	}
	pauseWeg()
	if c, body := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Niemand","secret":"0000"}`); c != http.StatusForbidden {
		t.Fatalf("unbekannter Name nach zehn Versuchen: %d %s", c, body)
	}
	// Zu Hause geht es.
	if resp, raw := h.do("POST", "/api/v1/unlock", fmt.Sprintf(`{"profileId":%q,"secret":"4711"}`, lea.ID), ""); resp.StatusCode != 200 {
		t.Fatalf("zu Hause: %d %s", resp.StatusCode, raw)
	}
	// Nach 24 Stunden wieder von unterwegs.
	b := h.api.bremse
	b.mu.Lock()
	for k, l := range b.unterwegsFehl {
		for i := range l {
			l[i] = l[i].Add(-unterwegsTag)
		}
		b.unterwegsFehl[k] = l
	}
	b.mu.Unlock()
	pauseWeg()
	if c, body := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Lea","secret":"4711"}`); c != 200 {
		t.Fatalf("nach 24 Stunden: %d %s", c, body)
	}
}
