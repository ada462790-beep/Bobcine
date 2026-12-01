// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import "testing"

// Das Abbild unter einem alten Namen (bobine, lumen-media) trägt
// BOBCINE_ABBILD mit diesem Namen; die Verwaltung zeigt dann den Hinweis
// zum Umstellen.
func TestAltesAbbild(t *testing.T) {
	for wert, alt := range map[string]bool{
		"ghcr.io/ada462790-beep/bobine":       true,
		"ghcr.io/ada462790-beep/bobine-relay": false,
		"":                                    false, // selbst gebaut
		"ghcr.io/ada462790-beep/bobcine":      false,
		"ghcr.io/ada462790-beep/lumen-media":  true,
		"GHCR.IO/ada462790-beep/Lumen-Media":  true,
		"ghcr.io/ada462790-beep/lumen":        true,
		"ghcr.io/jemand/bobcine-lumen-artig":  false,
	} {
		t.Setenv("BOBCINE_ABBILD", wert)
		if got := altesAbbild() != ""; got != alt {
			t.Errorf("%q: %v, erwartet %v", wert, got, alt)
		}
	}
}
