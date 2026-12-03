// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"bobcine/internal/store"
)

// Der nächtliche Durchlauf samt allem danach (leere Folgen, Reihen,
// Statistik, Wünsche) über eine Sammlung ohne Änderung rückt keinen
// Stand weiter: Die gemerkten Antworten (Startseite, Reihen) und die
// Zwischenspeicher der Mediathek bleiben gültig. Früher machten leere
// DELETE und UPDATE („nichts zu entfernen") und das Ergebnis des
// Durchlaufs jede Nacht alles ungültig — am Morgen rechnete die
// Startseite auf kalten Platten neu.
func TestNachtlaufOhneAenderungLaesstStandStehen(t *testing.T) {
	h := newHarness(t)
	for _, f := range []string{
		"Nordlicht (2025)/Nordlicht (2025).mkv",
		"Nordlicht (2025)/Nordlicht (2025).de.srt",
		"Meridian (2021)/Meridian.2021.2160p.mkv",
		"Meridian (2021)/Meridian.2021.1080p.mkv",
		"Fallout (2024)/Season 01/Fallout S01E01.mkv",
		"Fallout (2024)/Season 01/Fallout S01E02.mkv",
	} {
		p := filepath.Join(h.root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(h.root, "Nordlicht (2025)/Nordlicht (2025).nfo"),
		[]byte("<movie><title>Nordlicht</title></movie>"), 0o644)
	ctx := store.Hintergrund(context.Background())
	lib, err := h.st.CreateLibrary(ctx, "Gemischt", "movie", h.root, "de")
	if err != nil {
		t.Fatal(err)
	}
	h.svr().Durchlauf(ctx, *lib, true)
	s0, m0, h0 := store.Stand(), store.StandMediathek(), store.StandHart()
	h.svr().Durchlauf(ctx, *lib, true)
	if store.Stand() != s0 || store.StandMediathek() != m0 || store.StandHart() != h0 {
		t.Fatalf("Durchlauf ohne Änderung: Stand %d→%d, Mediathek %d→%d, hart %d→%d",
			s0, store.Stand(), m0, store.StandMediathek(), h0, store.StandHart())
	}
}
