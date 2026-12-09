// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"context"
	"testing"
)

func TestWeiterAusblenden(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	acc, err := st.CreateAccount(ctx, NewAccount{Name: "A", LockKind: "pin", Secret: "1234", IsOwner: true})
	must(t, err)
	andere, err := st.CreateAccount(ctx, NewAccount{Name: "B", LockKind: "pin", Secret: "1234"})
	must(t, err)
	lib, err := st.CreateLibrary(ctx, "Alles", "mixed", "/m", "de")
	must(t, err)
	film := &Item{LibraryID: lib.ID, Kind: "movie", Title: "Film", RuntimeMS: 6_000_000}
	must(t, st.UpsertItem(ctx, film))
	must(t, st.UpsertFile(ctx, &MediaFile{ItemID: film.ID, Path: "/m/Film.mkv", SizeBytes: 1}))
	serie := &Item{LibraryID: lib.ID, Kind: "series", Title: "Serie"}
	must(t, st.UpsertItem(ctx, serie))
	staffel := &Item{LibraryID: lib.ID, Kind: "season", ParentID: serie.ID, SeasonNo: 1, Title: "Staffel 1"}
	must(t, st.UpsertItem(ctx, staffel))
	folge := &Item{LibraryID: lib.ID, Kind: "episode", ParentID: staffel.ID, SeasonNo: 1, EpisodeNo: 1, Title: "F1", RuntimeMS: 1_300_000}
	must(t, st.UpsertItem(ctx, folge))
	must(t, st.UpsertFile(ctx, &MediaFile{ItemID: folge.ID, Path: "/m/S/F1.mkv", SizeBytes: 1}))

	must(t, st.SaveProgress(ctx, acc.ID, film.ID, 600_000, 6_000_000))
	must(t, st.SaveProgress(ctx, acc.ID, folge.ID, 400_000, 1_300_000))
	must(t, st.SaveProgress(ctx, andere.ID, film.ID, 600_000, 6_000_000))

	ids := func(a string) map[string]bool {
		t.Helper()
		w, err := st.Weiterschauen(ctx, a, 20)
		must(t, err)
		m := map[string]bool{}
		for _, x := range w {
			m[x.ItemID] = true
		}
		return m
	}
	if m := ids(acc.ID); !m[film.ID] || !m[folge.ID] {
		t.Fatalf("vorher: %v", m)
	}
	// Film zuletzt? Nein — die Folge war zuletzt. Erst den Film ausblenden,
	// dann die Serie.
	must(t, st.WeiterAusblenden(ctx, acc.ID, film.ID, true))
	must(t, st.WeiterAusblenden(ctx, acc.ID, serie.ID, true))
	if m := ids(acc.ID); m[film.ID] || m[folge.ID] {
		t.Fatalf("ausgeblendet, steht aber da: %v", m)
	}
	if m := ids(andere.ID); !m[film.ID] {
		t.Fatal("das andere Profil verliert seinen Film")
	}
	if p, _ := st.Progress(ctx, acc.ID, film.ID); p == nil || p.PositionMS != 600_000 {
		t.Fatalf("Stand angefasst: %+v", p)
	}
	// Weiterschauen derselben Folge (war zuletzt dran): wieder da.
	must(t, st.SaveProgress(ctx, acc.ID, folge.ID, 500_000, 1_300_000))
	if m := ids(acc.ID); !m[folge.ID] || m[film.ID] {
		t.Fatalf("nach dem Weiterschauen: %v", m)
	}
	// Zurückholen.
	must(t, st.WeiterAusblenden(ctx, acc.ID, film.ID, false))
	if m := ids(acc.ID); !m[film.ID] {
		t.Fatalf("zurückgeholt, fehlt aber: %v", m)
	}
	// „Verlauf löschen" nimmt den Merker mit.
	must(t, st.WeiterAusblenden(ctx, acc.ID, film.ID, true))
	must(t, st.ClearAllProgress(ctx, acc.ID))
	if p, _ := st.Prefs(ctx, acc.ID); p[PrefWeiterAus] != "" {
		t.Fatal("Merker überlebt „Verlauf löschen“")
	}
}
