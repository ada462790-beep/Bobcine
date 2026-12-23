// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package untertitel

import (
	"bytes"
	"testing"
	"unicode/utf8"
)

// FuzzAlsSRT: Was von OpenSubtitles kommt, ist fremder Inhalt. AlsSRT
// darf daran nicht abstürzen, und was es annimmt, ist gültiges UTF-8
// ohne Nullbytes (so geht es weiter an den Player).
//
//	go test ./internal/untertitel -run '^$' -fuzz FuzzAlsSRT -fuzztime 30s
func FuzzAlsSRT(f *testing.F) {
	f.Add([]byte("1\n00:00:01,000 --> 00:00:02,000\nHallo\n"))
	f.Add([]byte("\xef\xbb\xbf1\r\n00:00:01,000 --> 00:00:02,000\r\nF\xfcr\r\n"))
	f.Add([]byte("-->\x00"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, roh []byte) {
		srt, err := AlsSRT(roh)
		if err != nil {
			return
		}
		if !utf8.Valid(srt) {
			t.Fatalf("angenommen, aber kein UTF-8: %q", srt)
		}
		if bytes.IndexByte(srt, 0) >= 0 {
			t.Fatalf("angenommen, aber mit Nullbyte: %q", srt)
		}
		if !bytes.Contains(srt, []byte("-->")) {
			t.Fatalf("angenommen, aber ohne Zeitangabe: %q", srt)
		}
	})
}
