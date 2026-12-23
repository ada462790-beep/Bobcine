// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"testing"
	"time"
	"unicode/utf8"
)

// wsRahmen baut einen maskierten Rahmen, wie ein Browser ihn schickt.
func wsRahmen(fin bool, op byte, inhalt []byte) []byte {
	b0 := op
	if fin {
		b0 |= 0x80
	}
	out := []byte{b0}
	switch n := len(inhalt); {
	case n < 126:
		out = append(out, 0x80|byte(n))
	default:
		out = append(out, 0x80|126, byte(n>>8), byte(n))
	}
	maske := []byte{1, 2, 3, 4}
	out = append(out, maske...)
	for i, c := range inhalt {
		out = append(out, c^maske[i%4])
	}
	return out
}

// FuzzWsLesen: Der WebSocket von „Gemeinsam schauen" liest Rahmen von
// Geräten. Kein Rahmen darf den Server abstürzen lassen oder mehr als
// wsGroesstNachricht Bytes in eine Nachricht bringen; was ankommt, ist
// gültiges UTF-8.
//
//	go test ./internal/api -run '^$' -fuzz FuzzWsLesen -fuzztime 30s
func FuzzWsLesen(f *testing.F) {
	f.Add(wsRahmen(true, wsText, []byte(`{"art":"stand"}`)))
	f.Add(append(wsRahmen(false, wsText, []byte("ha")), wsRahmen(true, wsWeiter, []byte("llo"))...))
	f.Add(append(wsRahmen(true, wsPing, []byte("p")), wsRahmen(true, wsText, []byte("x"))...))
	f.Add(wsRahmen(true, wsZu, []byte{3, 232}))
	f.Add(wsRahmen(true, wsText, bytes.Repeat([]byte("a"), wsGroesstNachricht+1)))
	f.Add([]byte{0x81, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 1, 2, 3, 4})
	f.Add([]byte{0x81, 0x05, 'h', 'a', 'l', 'l', 'o'}) // unmaskiert
	f.Fuzz(func(t *testing.T, roh []byte) {
		a, b := net.Pipe()
		defer a.Close()
		go func() {
			_, _ = b.Write(roh)
			_ = b.Close()
		}()
		// Antworten (Pong, Schliessen) gehen ins Leere.
		go func() { _, _ = io.Copy(io.Discard, b) }()
		c := &wsVerbindung{conn: a, rd: bufio.NewReader(a)}
		for range 8 {
			n, err := c.lesen(2 * time.Second)
			if err != nil {
				return
			}
			if len(n) > wsGroesstNachricht {
				t.Fatalf("Nachricht mit %d Bytes angenommen", len(n))
			}
			if !utf8.Valid(n) {
				t.Fatalf("Nachricht ohne gültiges UTF-8 angenommen: %q", n)
			}
		}
	})
}
