// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import "testing"

// Ein Wunsch für Folge 6 ist nie derselbe wie einer für Folge 7, für die
// ganze Staffel oder die ganze Serie; die Kennungen unterscheiden sich.
func TestFolgeWunschGleich(t *testing.T) {
	z := offenerWunschZeile{titel: "9-1-1: Lone Star", art: "series", tmdb: "89393", staffel: 3, folge: 6}
	d := WunschDaten{Titel: "9-1-1: Lone Star", Art: "series", TMDbID: "89393", Staffel: 3, Folge: 6}
	if !gleicherWunsch(z, d) {
		t.Error("dieselbe Folge")
	}
	for _, x := range []WunschDaten{
		{Titel: d.Titel, Art: "series", TMDbID: "89393", Staffel: 3, Folge: 7},
		{Titel: d.Titel, Art: "series", TMDbID: "89393", Staffel: 3},
		{Titel: d.Titel, Art: "series", TMDbID: "89393"},
	} {
		if gleicherWunsch(z, x) {
			t.Errorf("nicht dieselbe: %+v", x)
		}
	}
	for k, soll := range map[string]string{
		WunschKennung("series", "89393", 0, 0): "series:89393",
		WunschKennung("series", "89393", 3, 0): "series:89393:s3",
		WunschKennung("series", "89393", 3, 6): "series:89393:s3e6",
		FolgenName(3, 6):                       "S03E06",
	} {
		if k != soll {
			t.Errorf("%q, erwartet %q", k, soll)
		}
	}
}
