// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scheibe

import (
	"path/filepath"
	"strings"
	"testing"
)

// Steuerdateien von DVDs und Blu-rays: Was darin steht, sind Abstände und
// Anzahlen — keine davon darf aus der Datei hinausführen.
func FuzzSteuerdateien(f *testing.F) {
	f.Add([]byte("DVDVIDEO-VMG\x00\x00\x00\x00"))
	f.Add([]byte("DVDVIDEO-VTS\x00\x00\x00\x00"))
	f.Add([]byte("MPLS0200\x00\x00\x00\x3a\x00\x00\x00\xff\x00\x00\x00\x00"))
	gross := make([]byte, 4096)
	copy(gross, "DVDVIDEO-VTS")
	f.Add(gross)
	f.Fuzz(func(_ *testing.T, roh []byte) {
		_, _ = titelLesen(roh)
		_, _ = vtsLesen(roh)
		_, _ = mplsLesen(roh)
		_ = stnLesen(roh)
		if len(roh) > 2 {
			_, _ = pgcLesen(roh[2:], int(roh[0])<<8|int(roh[1]))
		}
	})
}

// Die Liste von 7-Zip nennt Namen aus der ISO-Datei. Kein Name darf beim
// Auspacken aus dem Zielordner hinausführen.
func FuzzIsoListe(f *testing.F) {
	f.Add([]byte("Path = film.iso\nType = Udf\n\n----------\nPath = VIDEO_TS/VTS_01_1.VOB\nFolder = -\nSize = 12\n"), "film.iso")
	f.Add([]byte("----------\nPath = ../../etc/passwd\nFolder = -\nSize = 12\n"), "x")
	f.Fuzz(func(t *testing.T, roh []byte, iso string) {
		for _, e := range listeLesen(roh, iso) {
			if !filepath.IsLocal(filepath.FromSlash(e.Pfad)) && strings.Contains(e.Pfad, "..") {
				t.Fatalf("führt hinaus: %q", e.Pfad)
			}
		}
	})
}
