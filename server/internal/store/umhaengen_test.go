// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import "testing"

// Zusammenführen: Der Gesehen-Haken der alten Folge bleibt, auch wenn die
// neue schon kurz angespielt war; eigene Sammlungen behalten den Titel.
func TestUmhaengenBehaeltHakenUndSammlung(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	acc, err := st.CreateAccount(ctx, NewAccount{Name: "A", LockKind: "pin", Secret: "1234", IsOwner: true})
	must(t, err)
	lib, err := st.CreateLibrary(ctx, "F", "movie", "/m", "de")
	must(t, err)
	alt := &Item{LibraryID: lib.ID, Kind: "movie", Title: "Alt", MatchState: "matched"}
	neu := &Item{LibraryID: lib.ID, Kind: "movie", Title: "Neu", MatchState: "matched"}
	must(t, st.UpsertItem(ctx, alt))
	must(t, st.UpsertItem(ctx, neu))
	must(t, st.SaveProgress(ctx, acc.ID, alt.ID, 5_000_000, 5_000_000))
	if _, err := st.db.Exec(`UPDATE progress SET finished = 1 WHERE item_id = ?`, alt.ID); err != nil {
		t.Fatal(err)
	}
	must(t, st.SaveProgress(ctx, acc.ID, neu.ID, 30_000, 5_000_000))
	must(t, st.SetRating(ctx, acc.ID, alt.ID, 5, false))
	if _, err := st.db.Exec(`INSERT INTO sammlung(id, name, erstellt) VALUES('s1', 'Weihnachten', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO sammlung_titel(sammlung_id, item_id) VALUES('s1', ?)`, alt.ID); err != nil {
		t.Fatal(err)
	}
	tx, err := st.db.Begin()
	must(t, err)
	must(t, persoenlichesUmhaengen(ctx, tx, alt.ID, neu.ID, []string{acc.ID}))
	must(t, tx.Commit())
	if _, err := st.db.Exec(`DELETE FROM item WHERE id = ?`, alt.ID); err != nil {
		t.Fatal(err)
	}
	var fertig int
	must(t, st.db.QueryRow(`SELECT finished FROM progress WHERE item_id = ?`, neu.ID).Scan(&fertig))
	if fertig != 1 {
		t.Error("Gesehen-Haken verloren")
	}
	var sterne int
	if err := st.db.QueryRow(`SELECT rating FROM rating WHERE item_id = ?`, neu.ID).Scan(&sterne); err != nil || sterne != 5 {
		t.Errorf("Bewertung verloren: %d %v", sterne, err)
	}
	var n int
	must(t, st.db.QueryRow(`SELECT count(*) FROM sammlung_titel WHERE item_id = ?`, neu.ID).Scan(&n))
	if n != 1 {
		t.Error("aus der Sammlung gefallen")
	}
}
