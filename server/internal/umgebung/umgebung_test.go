// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package umgebung

import "testing"

func TestNeuVorAlt(t *testing.T) {
	t.Setenv("BOBINE_PROBE", "")
	t.Setenv("LUMEN_PROBE", "")
	if v, ok := Suchen("BOBINE_PROBE"); ok || v != "" {
		t.Fatalf("nichts gesetzt: %q %v", v, ok)
	}
	if Oder("BOBINE_PROBE", "vorgabe") != "vorgabe" {
		t.Fatal("Vorgabe fehlt")
	}

	// Nur der alte Name (eine docker-compose.yml von früher).
	t.Setenv("LUMEN_PROBE", "alt")
	if Wert("BOBINE_PROBE") != "alt" {
		t.Fatal("LUMEN_PROBE wird nicht mehr gelesen")
	}

	// Beide: der neue gewinnt.
	t.Setenv("BOBINE_PROBE", "neu")
	if Wert("BOBINE_PROBE") != "neu" {
		t.Fatal("BOBINE_PROBE hat keinen Vorrang")
	}

	// Leerer neuer Wert verdeckt den alten nicht.
	t.Setenv("BOBINE_PROBE", "")
	if Wert("BOBINE_PROBE") != "alt" {
		t.Fatal("leeres BOBINE_PROBE verdeckt LUMEN_PROBE")
	}
}

func TestAlt(t *testing.T) {
	if Alt("BOBINE_DATA") != "LUMEN_DATA" || Alt("TZ") != "TZ" {
		t.Fatal(Alt("BOBINE_DATA"), Alt("TZ"))
	}
}
