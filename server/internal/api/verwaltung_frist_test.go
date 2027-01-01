// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Das Entsperr-Token des Handys: gilt eine Viertelstunde ab der letzten
// Nutzung, verfällt danach, und mit dem Abmelden des Geräts ist es wertlos.
func TestEntsperrTokenVerfaellt(t *testing.T) {
	h := newHarness(t)
	tok, _ := h.st.IssueToken(t.Context(), h.ownerID(), "Handy", "phone")
	admin := ""
	frage := func(methode, pfad, rumpf string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(methode, h.srv.URL+"/api/v1/admin/"+pfad, strings.NewReader(rumpf))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Lumen-Admin", admin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	_, raw := frage("POST", "unlock", `{"code":"einsehrgutespasswort"}`)
	var auf struct{ Token string }
	_ = json.Unmarshal([]byte(raw), &auf)
	admin = auf.Token
	rest := func(neu time.Duration) time.Duration {
		sperre.mu.Lock()
		defer sperre.mu.Unlock()
		e := sperre.offen[admin]
		alt := time.Until(e.bis)
		e.bis = time.Now().Add(neu)
		sperre.offen[admin] = e
		return alt
	}
	if d := rest(time.Minute); d > 15*time.Minute || d < 14*time.Minute {
		t.Fatalf("gilt %v", d)
	}
	if st, raw := frage("GET", "overview", ""); st != 200 {
		t.Fatalf("offen: %d %s", st, raw)
	}
	if d := rest(-time.Second); d < 14*time.Minute {
		t.Fatalf("Nutzung verlängert nicht: %v", d)
	}
	if st, _ := frage("GET", "overview", ""); st != http.StatusLocked {
		t.Fatalf("abgelaufen und trotzdem offen: %d", st)
	}
	rest(time.Minute)
	if resp, _ := h.do("DELETE", "/api/v1/me/device", "", tok); resp.StatusCode/100 != 2 {
		t.Fatalf("abmelden: %d", resp.StatusCode)
	}
	if st, _ := frage("GET", "overview", ""); st != http.StatusUnauthorized {
		t.Fatalf("nach dem Abmelden: %d", st)
	}
}
