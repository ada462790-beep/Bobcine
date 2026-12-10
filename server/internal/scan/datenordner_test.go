// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bobcine/internal/store"
)

// Enthält eine Mediathek Bobcines Datenordner (eine ältere, die beim
// Anlegen noch nicht abgewiesen wurde), überspringt der Durchlauf ihn.
func TestDurchlaufUeberspringtDatenordner(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	wurzel := t.TempDir()
	daten := filepath.Join(wurzel, "bobcine-daten")
	dateiMitGroesse(t, wurzel, "Heat (1995)/Heat (1995).mkv", 10)
	dateiMitGroesse(t, daten, "Geheim (2000)/Geheim (2000).mkv", 10)
	DatenordnerSchuetzen(daten)
	t.Cleanup(func() { DatenordnerSchuetzen("") })

	lib, _ := st.CreateLibrary(ctx, "Filme", "movie", wurzel, "de")
	sc := New(st, nil)
	if _, err := sc.Scan(ctx, *lib); err != nil {
		t.Fatal(err)
	}
	alle, _ := st.Query(ctx, store.Query{Libraries: []string{lib.ID}, Limit: 10})
	if got := strings.Join(titles(alle), ","); got != "Heat" {
		t.Fatalf("Titel %q — erwartet nur Heat", got)
	}
}

func TestEnthaeltDatenordner(t *testing.T) {
	t.Cleanup(func() { DatenordnerSchuetzen("") })
	wurzel := t.TempDir()
	daten := filepath.Join(wurzel, "srv", "bobcine")
	nebenan := filepath.Join(wurzel, "srv", "filme")
	for _, d := range []string{daten, nebenan} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	verweis := filepath.Join(wurzel, "verweis")
	if err := os.Symlink(filepath.Join(wurzel, "srv"), verweis); err != nil {
		t.Skip("keine Verweise möglich:", err)
	}
	if EnthaeltDatenordner(wurzel) {
		t.Fatal("ohne Schutz gilt nichts als Datenordner")
	}
	DatenordnerSchuetzen(daten)
	for ordner, enthaelt := range map[string]bool{
		wurzel:                         true,
		filepath.Join(wurzel, "srv"):   true,
		verweis:                        true, // über den Verweis
		daten:                          true, // der Ordner selbst
		nebenan:                        false,
		filepath.Join(daten, "nichts"): true, // lässt sich nicht auflösen: verdächtig
	} {
		if got := EnthaeltDatenordner(ordner); got != enthaelt {
			t.Errorf("EnthaeltDatenordner(%s) = %v, erwartet %v", ordner, got, enthaelt)
		}
	}
	DatenordnerSchuetzen("")
	if InDatenordner(filepath.Join(daten, "nichts")) || EnthaeltDatenordner(wurzel) {
		t.Fatal("Schutz nicht aufgehoben")
	}
}
