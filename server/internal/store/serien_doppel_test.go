// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import "testing"

// „Doctor Who (1963)" und „Doctor Who (2005)" mit derselben TMDb-Kennung:
// nicht still zusammenlegen, sondern vorschlagen; „getrennt lassen" hält.
func TestSerienDoppelMitVerschiedenenJahren(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	lib, err := st.CreateLibrary(ctx, "Serien", "series", "/s", "de")
	must(t, err)
	serie := func(ordner string) string {
		sr := &Item{LibraryID: lib.ID, Kind: "series", Title: "Doctor Who", MatchState: "matched"}
		must(t, st.UpsertItem(ctx, sr))
		if _, err := st.db.Exec(`UPDATE item SET tmdb_id = '57243' WHERE id = ?`, sr.ID); err != nil {
			t.Fatal(err)
		}
		sa := &Item{LibraryID: lib.ID, Kind: "season", ParentID: sr.ID, SeasonNo: 1, Title: "Staffel 1", MatchState: "matched"}
		must(t, st.UpsertItem(ctx, sa))
		e := &Item{LibraryID: lib.ID, Kind: "episode", ParentID: sa.ID, SeasonNo: 1, EpisodeNo: 1, Title: "F", MatchState: "matched"}
		must(t, st.UpsertItem(ctx, e))
		must(t, st.UpsertFile(ctx, &MediaFile{ItemID: e.ID, Path: "/s/" + ordner + "/Staffel 01/S01E01.mkv"}))
		return sr.ID
	}
	alt := serie("Doctor Who (1963)")
	neu := serie("Doctor Who (2005)")
	if _, err := st.SerienZusammenfuehren(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Item(ctx, alt); err != nil {
		t.Fatal("still zusammengelegt")
	}
	v, err := st.SerienDoppelVorschlaege(ctx)
	if err != nil || len(v) != 1 {
		t.Fatalf("Vorschläge: %+v %v", v, err)
	}
	must(t, st.SerienGetrenntLassen(ctx, neu, alt))
	if v, _ := st.SerienDoppelVorschlaege(ctx); len(v) != 0 {
		t.Fatalf("nach „getrennt lassen“ noch da: %+v", v)
	}
	must(t, st.SerienDoppelZusammenlegen(ctx, alt, neu))
	if _, err := st.Item(ctx, alt); err == nil {
		t.Fatal("nach Zusammenlegen noch da")
	}
}
