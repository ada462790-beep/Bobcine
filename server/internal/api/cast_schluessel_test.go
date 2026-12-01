// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Der Cast-Schlüssel öffnet nur Strom und Untertitel genau einer Datei.
func TestCastSchluesselNurEineDatei(t *testing.T) {
	h := newHarness(t)
	itemID, fid := h.film("Für den Fernseher", 1)
	_, andere := h.film("Ein anderer", 1)
	resp, raw := h.do("GET", "/api/v1/me/cast-key?datei="+fid, "", h.tok)
	var k struct {
		Key        string
		GueltigSek int
	}
	_ = json.Unmarshal(raw, &k)
	if resp.StatusCode != 200 || k.Key == "" || k.GueltigSek <= 0 || k.GueltigSek > int(castRuhe.Seconds()) {
		t.Fatalf("Cast-Schlüssel: %d %s", resp.StatusCode, raw)
	}
	nicht := func(weg string) {
		t.Helper()
		if c := h.mitKopf("GET", weg, "", nil); c != http.StatusUnauthorized {
			t.Errorf("%s mit dem Cast-Schlüssel: %d", weg, c)
		}
	}
	// Eigene Datei: am Schlüssel vorbei (was danach kommt, hängt an FFmpeg).
	// Der direkte Strom leitet hier auf HLS um — castWeg lässt ihn zu.
	for _, weg := range []string{
		"/api/v1/stream/" + fid + "/hls/master.m3u8?key=" + k.Key,
		"/api/v1/stream/" + fid + "/subtitles/0.vtt?key=" + k.Key,
	} {
		if c := h.mitKopf("GET", weg, "", nil); c == http.StatusUnauthorized {
			t.Errorf("%s abgewiesen", weg)
		}
	}
	if !castWeg(httptest.NewRequest("GET", "/api/v1/stream/"+fid, nil), fid) ||
		castWeg(httptest.NewRequest("GET", "/api/v1/stream/"+fid+"x", nil), fid) {
		t.Error("castWeg: direkter Strom")
	}
	nicht("/api/v1/stream/" + andere + "/hls/master.m3u8?key=" + k.Key)
	nicht("/api/v1/stream/" + fid + "/download?key=" + k.Key)
	nicht("/api/v1/stream/" + fid + "/trickplay?key=" + k.Key)
	nicht("/api/v1/art/" + itemID + "/poster?key=" + k.Key)
	// Nur mit dem Token im Kopf und nur für sichtbare Dateien.
	if c := h.mitKopf("GET", "/api/v1/me/cast-key?datei="+fid+"&key="+k.Key, "", nil); c != http.StatusUnauthorized {
		t.Errorf("Cast-Schlüssel ohne Token: %d", c)
	}
	gast := h.gast("Gast", false)
	if r, _ := h.do("GET", "/api/v1/me/cast-key?datei="+fid, "", gast); r.StatusCode != http.StatusNotFound {
		t.Errorf("Cast-Schlüssel für eine unsichtbare Datei: %d", r.StatusCode)
	}
}
