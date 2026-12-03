// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build messdb && linux

package api

// Die Startseite gegen die Messdatenbank (store/messdb_test.go) — einmal
// kalt (frischer Server, Datei-Speicher geräumt) und mehrmals warm
// (Seiten im Speicher, gemerkte Antwort verworfen, also wirklich
// gerechnet). Für die Empfehlungen „Für dich" (empfehlungen.go):
//
//	BOBCINE_MESSDB=/tmp/mess/bobcine.db go test -mod=vendor -tags messdb -run TestStartseiteMessen -v ./internal/api/

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/scan"
	"bobcine/internal/store"
)

func TestStartseiteMessen(t *testing.T) {
	pfad := os.Getenv("BOBCINE_MESSDB")
	if pfad == "" {
		pfad = os.Getenv("BOBINE_MESSDB")
	}
	if pfad == "" {
		t.Skip("BOBCINE_MESSDB fehlt")
	}
	for _, datei := range []string{".token", ".kind"} {
		tokRoh, err := os.ReadFile(pfad + datei)
		if err != nil {
			t.Fatal(err)
		}
		tok := strings.TrimSpace(string(tokRoh))
		st, err := store.Open(pfad)
		if err != nil {
			t.Fatal(err)
		}
		mt, _ := meta.NewResolver(st, t.TempDir(), meta.Config{})
		s := New(st, scan.New(st, nil), nil, nil, nil, mt, t.TempDir(), slog.New(slog.NewTextHandler(io.Discard, nil)), "mess")
		srv := httptest.NewServer(s.Handler())
		holen := func() (time.Duration, string) {
			req, _ := http.NewRequest("GET", srv.URL+"/api/v1/home", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			start := time.Now()
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			roh, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return time.Since(start), string(roh)
		}
		kaltMachen(pfad)
		kalt, _ := holen()
		var warm []time.Duration
		var inhalt string
		for i := 0; i < 9; i++ {
			s.antworten.leeren()
			d, roh := holen()
			warm = append(warm, d)
			inhalt = roh
		}
		sort.Slice(warm, func(i, j int) bool { return warm[i] < warm[j] })
		s.antworten.leeren()
		_, _ = holen()
		gemerkt, _ := holen()
		reihen := strings.Count(inhalt, `"key":`)
		t.Logf("%-7s kalt %7.1f ms  warm (Median von 9) %6.1f ms  aus dem Speicher %5.2f ms  Reihen %d  fuerdich=%v weil=%v",
			datei, ms(kalt), ms(warm[len(warm)/2]), ms(gemerkt), reihen,
			strings.Contains(inhalt, `"key":"fuerdich"`), strings.Contains(inhalt, `"key":"weil:`))
		if os.Getenv("ZEIGEN") != "" {
			var h struct {
				Rows []struct {
					Key, Title string
					Items      []struct{ Title string }
				}
			}
			_ = json.Unmarshal([]byte(inhalt), &h)
			for _, r := range h.Rows {
				var namen []string
				for _, it := range r.Items {
					namen = append(namen, it.Title)
				}
				t.Logf("  %-22s %-34q %s", r.Key, r.Title, strings.Join(namen, " | "))
			}
		}
		srv.Close()
		st.Close()
	}
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
