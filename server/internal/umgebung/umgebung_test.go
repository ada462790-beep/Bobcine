// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package umgebung

import "testing"

func TestNeuVorAlt(t *testing.T) {
	t.Setenv("BOBCINE_PROBE", "")
	t.Setenv("LUMEN_PROBE", "")
	if v, ok := Suchen("BOBCINE_PROBE"); ok || v != "" {
		t.Fatalf("nichts gesetzt: %q %v", v, ok)
	}
	if Oder("BOBCINE_PROBE", "vorgabe") != "vorgabe" {
		t.Fatal("Vorgabe fehlt")
	}

	// Nur der alte Name (eine docker-compose.yml von früher).
	t.Setenv("LUMEN_PROBE", "alt")
	if Wert("BOBCINE_PROBE") != "alt" {
		t.Fatal("LUMEN_PROBE wird nicht mehr gelesen")
	}

	// Beide: der neue gewinnt.
	t.Setenv("BOBCINE_PROBE", "neu")
	if Wert("BOBCINE_PROBE") != "neu" {
		t.Fatal("BOBCINE_PROBE hat keinen Vorrang")
	}

	// Leerer neuer Wert verdeckt den alten nicht.
	t.Setenv("BOBCINE_PROBE", "")
	if Wert("BOBCINE_PROBE") != "alt" {
		t.Fatal("leeres BOBCINE_PROBE verdeckt LUMEN_PROBE")
	}
}

func TestAlt(t *testing.T) {
	if Alt("BOBCINE_DATA") != "LUMEN_DATA" || Alt("TZ") != "TZ" {
		t.Fatal(Alt("BOBCINE_DATA"), Alt("TZ"))
	}
}
