// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build messdb && linux

package api

// Kalt messen: Startseite, Reihen, erste Seite der Listen und Vorschläge
// beim Wünschen gegen die Messdatenbank (store/messdb_test.go), nachdem
// die Datenbank aus dem Datei-Speicher geworfen wurde (posix_fadvise
// DONTNEED) — so, wie sie am Morgen auf einer NAS liegt, deren
// Seiten-Speicher nachts geräumt wurde. Gezählt werden die Seiten (4 KB),
// die dafür von der Platte kamen (mincore vorher/nachher), und die Zeit.
//
//	BOBCINE_MESSDB=/tmp/mess/bobcine.db go test -mod=vendor -tags messdb -run TestKaltMessen -v ./internal/api/

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"bobcine/internal/meta"
	"bobcine/internal/scan"
	"bobcine/internal/store"
)

func seitenImSpeicher(t *testing.T, pfad string) int {
	f, err := os.Open(pfad)
	if err != nil {
		return 0
	}
	defer f.Close()
	info, _ := f.Stat()
	if info.Size() == 0 {
		return 0
	}
	abbild, err := syscall.Mmap(int(f.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Munmap(abbild)
	seite := int64(os.Getpagesize())
	vec := make([]byte, (info.Size()+seite-1)/seite)
	if _, _, e := syscall.Syscall(syscall.SYS_MINCORE, uintptr(unsafe.Pointer(&abbild[0])),
		uintptr(info.Size()), uintptr(unsafe.Pointer(&vec[0]))); e != 0 {
		t.Fatal(e)
	}
	n := 0
	for _, b := range vec {
		n += int(b & 1)
	}
	return n
}

func kaltMachen(pfad string) {
	for _, p := range []string{pfad, pfad + "-wal"} {
		if f, err := os.Open(p); err == nil {
			_ = f.Sync()
			_, _, _ = syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, 4, 0, 0)
			f.Close()
		}
	}
}

func TestKaltMessen(t *testing.T) {
	pfad := os.Getenv("BOBCINE_MESSDB")
	if pfad == "" {
		pfad = os.Getenv("BOBINE_MESSDB")
	}
	if pfad == "" {
		t.Skip("BOBCINE_MESSDB fehlt")
	}
	tokRoh, err := os.ReadFile(pfad + ".token")
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.TrimSpace(string(tokRoh))
	wege := []string{"/api/v1/home", "/api/v1/collections", "/api/v1/items?kind=movie&sort=title&limit=60",
		"/api/v1/items?kind=series&sort=title&limit=60", "/api/v1/wishes/vorschlaege"}
	daten := t.TempDir()
	for _, weg := range wege {
		for _, art := range []string{"kalt", "vorgewärmt", "Neustart"} {
			st, err := store.Open(pfad)
			if err != nil {
				t.Fatal(err)
			}
			mt, _ := meta.NewResolver(st, t.TempDir(), meta.Config{})
			s := New(st, scan.New(st, nil), nil, nil, nil, mt, daten, slog.New(slog.NewTextHandler(io.Discard, nil)), "mess")
			srv := httptest.NewServer(s.Handler())
			holen := func() (time.Duration, int) {
				req, _ := http.NewRequest("GET", srv.URL+weg, nil)
				req.Header.Set("Authorization", "Bearer "+tok)
				start := time.Now()
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				return time.Since(start), resp.StatusCode
			}
			if art == "Neustart" {
				// Nach einem Neustart (Update): Der Speicher ist leer, die
				// Vorlagen stehen im Datenordner (von den Läufen davor).
				if n := s.antwortenVorwaermen(t.Context()); n < 1 {
					t.Fatalf("%s: nach dem Neustart nichts vorausgerechnet", weg)
				}
			}
			if art == "vorgewärmt" {
				// Wie am Abend: Die Seite war offen (Vorlage gemerkt), dann
				// wurde weitergeschaut (eigene Änderung: die gemerkte
				// Antwort gilt nicht mehr). Bobcine rechnet im Voraus,
				// solange die Platten laufen; in der Nacht räumt das NAS
				// seinen Speicher.
				holen()
				acc, _, _ := st.LookupToken(t.Context(), tok)
				var item string
				_ = st.DB().QueryRow(`SELECT id FROM item WHERE kind = 'movie' ORDER BY random() LIMIT 1`).Scan(&item)
				_ = st.SaveProgress(t.Context(), acc.ID, item, 60000, 5400000)
				if n := s.antwortenVorwaermen(t.Context()); n < 1 {
					t.Fatalf("%s: nichts vorausgerechnet", weg)
				}
			}
			kaltMachen(pfad)
			vorher := seitenImSpeicher(t, pfad)
			d, code := holen()
			gelesen := seitenImSpeicher(t, pfad) - vorher
			t.Logf("%-48s %-11s %4d  %7.1f ms  %6d Seiten von der Platte", weg, art, code,
				float64(d.Microseconds())/1000, gelesen)
			srv.Close()
			st.Close()
		}
	}
}
