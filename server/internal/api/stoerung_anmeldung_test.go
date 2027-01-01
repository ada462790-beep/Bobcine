// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"net/http"
	"testing"
)

// Hakt die Datenbank, darf kein Gerät „Anmeldung abgelaufen" lesen: Darauf
// wirft es sein Token weg.
func TestStoerungMeldetNiemandenAb(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	ich, _, err := h.st.LookupToken(ctx, h.tok)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := h.st.IssueToken(ctx, ich.ID, "Handy", "phone")
	if err != nil {
		t.Fatal(err)
	}
	if r, b := h.do("GET", "/api/v1/me", "", "erfunden"); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("erfundenes Token: %d %s", r.StatusCode, b)
	}
	if err := h.st.DB().Close(); err != nil {
		t.Fatal(err)
	}
	if r, b := h.do("GET", "/api/v1/me", "", tok); r.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("gültiges Token, Datenbank weg: %d %s, erwartet 503", r.StatusCode, b)
	}
}
