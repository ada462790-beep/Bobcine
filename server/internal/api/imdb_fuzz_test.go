// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import "testing"

// FuzzImdbLesen: Den IMDb-Export lädt jedes Profil selbst hoch — der
// Inhalt kann alles sein. Lesen darf nicht abstürzen, nicht mehr als
// imdbZeilenHoechstens Zeilen liefern und nur Werte von 1 bis 10.
//
//	go test ./internal/api -run '^$' -fuzz FuzzImdbLesen -fuzztime 30s
func FuzzImdbLesen(f *testing.F) {
	f.Add([]byte("Const,Your Rating,Date Rated,Title,Title Type,Year\ntt0133093,9,2024-01-02,The Matrix,movie,1999\n"))
	f.Add([]byte("\xef\xbb\xbf\"Const\";\"Your Rating\"\n\"tt0133093\";\"8,5\"\n"))
	f.Add([]byte("const,your rating\ntt1,NaN\ntt0133093,-Inf\n\"\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, roh []byte) {
		zeilen, _, err := imdbLesen(roh)
		if err != nil {
			return
		}
		if len(zeilen) > imdbZeilenHoechstens {
			t.Fatalf("%d Zeilen, erlaubt sind %d", len(zeilen), imdbZeilenHoechstens)
		}
		for _, z := range zeilen {
			if z.wert < 1 || z.wert > 10 {
				t.Fatalf("Wert %d ausserhalb von 1–10", z.wert)
			}
		}
	})
}
