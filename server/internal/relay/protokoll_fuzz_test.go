// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package relay

import (
	"bufio"
	"bytes"
	"net"
	"strings"
	"testing"
)

// FuzzAnmeldungLesen: Am Tunnelport kann jeder anklopfen und schicken,
// was er will — vor jedem Geheimnis. Der Händedruck darf daran nicht
// abstürzen, liest nie mehr als zwei Zeilen zu je maxZeile Bytes und gibt
// nur Anmeldungen zurück, die das Protokoll kennt.
//
//	go test ./internal/relay -run '^$' -fuzz FuzzAnmeldungLesen -fuzztime 30s
func FuzzAnmeldungLesen(f *testing.F) {
	f.Add([]byte(Gruss + "\nKONTROLLE geheim\n"))
	f.Add([]byte(Gruss + "\r\nDATEN geheim kennung\r\n"))
	f.Add([]byte(Gruss + "\nDATEN geheim\n"))
	f.Add([]byte(Gruss + "\nKONTROLLE\n"))
	f.Add([]byte(strings.Repeat("x", 2*maxZeile) + "\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, roh []byte) {
		a, b := net.Pipe()
		defer a.Close()
		go func() {
			_, _ = b.Write(roh)
			_ = b.Close()
		}()
		an, err := AnmeldungLesen(a, bufio.NewReader(a))
		if err != nil {
			return
		}
		switch an.Rolle {
		case Kontrolle:
			if an.Kennung != "" {
				t.Fatalf("Kontrolle mit Kennung: %+v", an)
			}
		case Daten:
			if an.Kennung == "" {
				t.Fatalf("Daten ohne Kennung: %+v", an)
			}
		default:
			t.Fatalf("unbekannte Rolle angenommen: %+v", an)
		}
		if an.Geheimnis == "" || strings.ContainsAny(an.Geheimnis+an.Kennung, " \t\r\n") {
			t.Fatalf("Felder nicht sauber getrennt: %+v", an)
		}
		if !bytes.HasPrefix(roh, []byte(Gruss)) {
			t.Fatalf("ohne Gruss angenommen: %q", roh)
		}
	})
}

// FuzzZeileLesen: Eine Zeile ist nach maxZeile Bytes zu Ende, egal was
// kommt.
func FuzzZeileLesen(f *testing.F) {
	f.Add([]byte("PULS\n"))
	f.Add([]byte("OEFFNE abc\r\n"))
	f.Add([]byte(strings.Repeat("y", maxZeile+1)))
	f.Fuzz(func(t *testing.T, roh []byte) {
		z, err := zeileLesen(bufio.NewReader(bytes.NewReader(roh)))
		if err != nil {
			return
		}
		if len(z) > maxZeile || strings.Contains(z, "\n") {
			t.Fatalf("Zeile zu lang oder mit Zeilenende: %d Bytes", len(z))
		}
	})
}
