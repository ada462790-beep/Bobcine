// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"testing"
	"time"

	"bobcine/internal/stream"
)

// Die Zähler auf den Seiten Updates und Downloads sind so grob wie
// „Gerade aktiv": Stufe aus dem Fünf-Minuten-Wert, kein Live-Zähler.
func TestUpdateUndDownloadsZaehlerGrob(t *testing.T) {
	h := newHarness(t)
	jetzt := time.Date(2026, 3, 1, 20, 0, 30, 0, time.Local)
	h.api.jetzt = func() time.Time { return jetzt }
	zahlen := func() (int, int) {
		t.Helper()
		var u struct{ Wiedergaben int }
		_, raw := h.do("GET", "/api/v1/admin/update", "", h.tok)
		_ = json.Unmarshal(raw, &u)
		var d struct{ Umwandlungen int }
		_, raw = h.do("GET", "/api/v1/admin/downloads", "", h.tok)
		_ = json.Unmarshal(raw, &d)
		return u.Wiedergaben, d.Umwandlungen
	}
	if w, u := zahlen(); w != 0 || u != 0 {
		t.Fatalf("leer: %d %d", w, u)
	}
	var ids []string
	for i := 0; i < 3; i++ {
		ids = append(ids, h.live.Start(&stream.Session{AccountID: h.ownerID(), Mode: "transcode"}).ID)
	}
	defer func() {
		for _, id := range ids {
			h.live.End(id)
		}
	}()
	jetzt = jetzt.Add(time.Minute)
	if w, u := zahlen(); w != 0 || u != 0 {
		t.Fatalf("im selben Block schon sichtbar: %d %d", w, u)
	}
	jetzt = jetzt.Add(5 * time.Minute)
	if w, u := zahlen(); w != 1 || u != 1 {
		t.Fatalf("drei Wiedergaben: %d %d, erwartet Stufe 1", w, u)
	}
}
