// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzSrtNachVTT: Untertiteldateien liegen neben den Filmen und können
// von überall stammen. Das Umwandeln nach WebVTT darf an keiner Datei
// abstürzen, und was herauskommt, beginnt immer mit der Kopfzeile.
//
//	go test ./internal/api -run '^$' -fuzz FuzzSrtNachVTT -fuzztime 30s
func FuzzSrtNachVTT(f *testing.F) {
	f.Add([]byte("1\n00:00:01,000 --> 00:00:02,000\nHallo\n\n2\n00:00:03,5 --> 00:00:04,25\nWelt\n"))
	f.Add([]byte("\ufeff1\r\n0:0:1,1-->0:0:2,2\r\nF\xfcr\r\n"))
	f.Add([]byte("99999999999999999999999\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, roh []byte) {
		dir := t.TempDir()
		von, nach := filepath.Join(dir, "a.srt"), filepath.Join(dir, "a.vtt")
		if err := os.WriteFile(von, roh, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := srtNachVTT(von, nach); err != nil {
			// Zu lange Zeilen (über 1 MiB) lehnt der Scanner ab — das ist
			// kein Absturz.
			return
		}
		out, err := os.ReadFile(nach)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(out), "WEBVTT\n\n") {
			t.Fatalf("ohne Kopfzeile: %q", out)
		}
	})
}
