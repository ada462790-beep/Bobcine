// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import "testing"

// Der Bestand einer Serie: über alle Titel mit derselben TMDb-Kennung,
// Doppelfolgen mit allen Nummern, Specials nicht.
func TestSerieBestandVon(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	lib, err := s.CreateLibrary(ctx, "Serien", "series", t.TempDir(), "de")
	if err != nil {
		t.Fatal(err)
	}
	neu := func(it *Item) *Item {
		t.Helper()
		it.LibraryID, it.MatchState = lib.ID, "matched"
		if err := s.UpsertItem(ctx, it); err != nil {
			t.Fatal(err)
		}
		return it
	}
	a := neu(&Item{Kind: "series", Title: "Stick"})
	b := neu(&Item{Kind: "series", Title: "Stick (Kopie)"})
	for _, id := range []string{a.ID, b.ID} {
		if err := s.SetSourceID(ctx, id, "tmdb", "500"); err != nil {
			t.Fatal(err)
		}
	}
	s1 := neu(&Item{Kind: "season", ParentID: a.ID, SeasonNo: 1, Title: "Staffel 1"})
	neu(&Item{Kind: "episode", ParentID: s1.ID, SeasonNo: 1, EpisodeNo: 1, Title: "Eins"})
	doppel := neu(&Item{Kind: "episode", ParentID: s1.ID, SeasonNo: 1, EpisodeNo: 2, Title: "Zwei und drei"})
	if err := s.ZusatzSetzen(ctx, doppel.ID, Zusatz{BisFolge: 3}); err != nil {
		t.Fatal(err)
	}
	s0 := neu(&Item{Kind: "season", ParentID: a.ID, SeasonNo: 0, Title: "Specials"})
	neu(&Item{Kind: "episode", ParentID: s0.ID, SeasonNo: 0, EpisodeNo: 1, Title: "Special"})
	neu(&Item{Kind: "season", ParentID: a.ID, SeasonNo: 4, Title: "Staffel 4"}) // leer
	s2 := neu(&Item{Kind: "season", ParentID: b.ID, SeasonNo: 2, Title: "Staffel 2"})
	neu(&Item{Kind: "episode", ParentID: s2.ID, SeasonNo: 2, EpisodeNo: 5, Title: "Fünf"})

	bs, err := s.SerieBestandVon(ctx, "500")
	if err != nil {
		t.Fatal(err)
	}
	if !bs.HatStaffel(1) || !bs.HatStaffel(2) || bs.HatStaffel(0) || bs.HatStaffel(4) || !bs.Staffeln[4] {
		t.Errorf("Staffeln: %+v", bs)
	}
	if f := bs.Folgen[1]; !f[1] || !f[2] || !f[3] || f[4] {
		t.Errorf("Doppelfolge 2–3: %+v", f)
	}
	if leer, _ := s.SerieBestandVon(ctx, "999"); len(leer.Folgen) != 0 {
		t.Errorf("fremde Serie: %+v", leer)
	}
}

// Ein Wunsch für Staffel 2 ist nicht derselbe wie einer für Staffel 3
// oder für die ganze Serie, und er macht die Serie nicht „schon gewünscht".
func TestStaffelWunschEigenerWunsch(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	acc, err := s.CreateAccount(ctx, NewAccount{Name: "Lea", LockKind: "pin", Secret: "4711"})
	if err != nil {
		t.Fatal(err)
	}
	d := WunschDaten{Titel: "Stick", Art: "series", TMDbID: "500", Staffel: 2}
	a, err := s.WunschAnlegen(ctx, acc.ID, d)
	if err != nil || a.Staffel != 2 {
		t.Fatalf("%v %+v", err, a)
	}
	if b, _ := s.WunschAnlegen(ctx, acc.ID, d); b == nil || b.ID != a.ID || !b.Vorhanden {
		t.Errorf("zweimal Staffel 2: %+v", b)
	}
	d.Staffel = 3
	if c, _ := s.WunschAnlegen(ctx, acc.ID, d); c == nil || c.ID == a.ID {
		t.Errorf("Staffel 3 eigen: %+v", c)
	}
	k, err := s.WunschKennungen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if k["series:500"] || !k["series:500:s2"] || !k["series:500:s3"] {
		t.Errorf("Kennungen: %v", k)
	}
	d.Staffel = 0
	if e, _ := s.WunschAnlegen(ctx, acc.ID, d); e == nil || e.ID == a.ID || e.Staffel != 0 {
		t.Errorf("ganze Serie eigen: %+v", e)
	}
	if g, _ := s.WunschGruppen(ctx); len(g) != 0 {
		t.Errorf("keine Doppel: %v", g)
	}
}
