// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package umgebung

import (
	"reflect"
	"testing"
)

func TestNeuVorAlt(t *testing.T) {
	t.Setenv("BOBCINE_PROBE", "")
	t.Setenv("BOBINE_PROBE", "")
	t.Setenv("LUMEN_PROBE", "")
	if v, ok := Suchen("BOBCINE_PROBE"); ok || v != "" {
		t.Fatalf("nichts gesetzt: %q %v", v, ok)
	}
	if Oder("BOBCINE_PROBE", "vorgabe") != "vorgabe" {
		t.Fatal("Vorgabe fehlt")
	}

	// Nur der älteste Name (eine docker-compose.yml aus der Lumen-Zeit).
	t.Setenv("LUMEN_PROBE", "lumen")
	if Wert("BOBCINE_PROBE") != "lumen" {
		t.Fatal("LUMEN_PROBE wird nicht mehr gelesen")
	}

	// BOBINE_ (aus der Bobine-Zeit) geht vor LUMEN_.
	t.Setenv("BOBINE_PROBE", "bobine")
	if Wert("BOBCINE_PROBE") != "bobine" {
		t.Fatal("BOBINE_PROBE hat keinen Vorrang vor LUMEN_PROBE")
	}

	// Alle: der neue gewinnt.
	t.Setenv("BOBCINE_PROBE", "neu")
	if Wert("BOBCINE_PROBE") != "neu" {
		t.Fatal("BOBCINE_PROBE hat keinen Vorrang")
	}

	// Leerer neuer Wert verdeckt die alten nicht.
	t.Setenv("BOBCINE_PROBE", "")
	if Wert("BOBCINE_PROBE") != "bobine" {
		t.Fatal("leeres BOBCINE_PROBE verdeckt BOBINE_PROBE")
	}
	t.Setenv("BOBINE_PROBE", "")
	if Wert("BOBCINE_PROBE") != "lumen" {
		t.Fatal("leeres BOBINE_PROBE verdeckt LUMEN_PROBE")
	}
}

func TestAlte(t *testing.T) {
	if got := Alte("BOBCINE_DATA"); !reflect.DeepEqual(got, []string{"BOBINE_DATA", "LUMEN_DATA"}) {
		t.Fatal(got)
	}
	if Alte("TZ") != nil {
		t.Fatal(Alte("TZ"))
	}
}
