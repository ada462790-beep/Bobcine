// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import "testing"

// Ein Titel, den TMDb nicht kennt, bleibt samt Folgen „von Hand" und fällt
// aus „Ohne Treffer"; ein schon zugeordneter Titel bleibt unberührt.
func TestSoBehalten(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	lib, err := st.CreateLibrary(ctx, "Serien", "series", "/m", "de")
	must(t, err)
	se := &Item{LibraryID: lib.ID, Kind: "series", Title: "Heimatkrimi", MatchState: "unmatched"}
	must(t, st.UpsertItem(ctx, se))
	sa := &Item{LibraryID: lib.ID, Kind: "season", ParentID: se.ID, Title: "Staffel 1", SeasonNo: 1, MatchState: "unmatched"}
	must(t, st.UpsertItem(ctx, sa))
	e := &Item{LibraryID: lib.ID, Kind: "episode", ParentID: sa.ID, Title: "Folge", SeasonNo: 1, EpisodeNo: 1, MatchState: "pending"}
	must(t, st.UpsertItem(ctx, e))
	andere := &Item{LibraryID: lib.ID, Kind: "series", Title: "Andere", MatchState: "matched"}
	must(t, st.UpsertItem(ctx, andere))

	must(t, st.SoBehalten(ctx, se.ID))
	for _, id := range []string{se.ID, sa.ID, e.ID} {
		var z string
		must(t, st.db.QueryRow(`SELECT match_state FROM item WHERE id = ?`, id).Scan(&z))
		if z != "manual" {
			t.Errorf("%s: %q, erwartet manual", id, z)
		}
	}
	var z string
	must(t, st.db.QueryRow(`SELECT match_state FROM item WHERE id = ?`, andere.ID).Scan(&z))
	if z != "matched" {
		t.Errorf("andere Serie verändert: %q", z)
	}
}
