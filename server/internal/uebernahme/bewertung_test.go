// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package uebernahme

import "testing"

// Jellyfin setzt beim „Gefällt mir" Rating 10 — das ist ein Daumen wie
// bei Emby (8), nicht volle Punktzahl.
func TestBewertung(t *testing.T) {
	ja, nein := true, false
	zahl := func(f float64) *float64 { return &f }
	faelle := []struct {
		name   string
		likes  *bool
		rating *float64
		want   int
	}{
		{"Jellyfin Gefällt mir", &ja, zahl(10), 8},
		{"Emby Daumen hoch", &ja, nil, 8},
		{"Gefällt mir nicht", &nein, zahl(0), 0},
		{"eigene Note 10 ohne Daumen", nil, zahl(10), 10},
		{"eigene Note 7", nil, zahl(7), 7},
		{"halbe Punkte nach oben", nil, zahl(6.5), 7},
		{"Note 6 mit Daumen", &ja, zahl(6), 6},
		{"nichts", nil, nil, 0},
	}
	for _, f := range faelle {
		if got := bewertung(f.likes, f.rating); got != f.want {
			t.Errorf("%s: %d, erwartet %d", f.name, got, f.want)
		}
	}
}
