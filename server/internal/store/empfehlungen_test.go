// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestMerkmaleUndVerlauf(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	lib, _ := st.CreateLibrary(ctx, "Alles", "movie", t.TempDir(), "de")
	neu := func(it *Item) string {
		it.LibraryID, it.MatchState = lib.ID, "matched"
		if err := st.UpsertItem(ctx, it); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	a := neu(&Item{Kind: "movie", Title: "Teil Eins", Year: 2001, Genres: []string{"Fantasy"}})
	b := neu(&Item{Kind: "movie", Title: "Teil Zwei", Year: 2002, Genres: []string{"Fantasy", "Abenteuer"}})
	serie := neu(&Item{Kind: "series", Title: "Serie", Year: 2019, Genres: []string{"Drama"}})
	staffel := neu(&Item{Kind: "season", ParentID: serie, Title: "Staffel 1", SeasonNo: 1})
	f1 := neu(&Item{Kind: "episode", ParentID: staffel, Title: "Folge 1", SeasonNo: 1, EpisodeNo: 1})
	f2 := neu(&Item{Kind: "episode", ParentID: staffel, Title: "Folge 2", SeasonNo: 1, EpisodeNo: 2})
	_ = st.BesetzungSetzen(ctx, a, []Person{{Name: "Zauberer"}, {Name: "Hobbit"}})
	_ = st.BesetzungSetzen(ctx, b, []Person{{Name: "Hobbit"}})
	_ = st.TMDbReiheZuordnen(ctx, "120", "Die Reihe", b, 2002)
	_ = st.TMDbReiheZuordnen(ctx, "120", "Die Reihe", a, 2001)
	_ = st.LokaleNFOSetzen(ctx, a, LokaleNFO{Pfad: "/x.nfo", MTime: 1, Daten: `{"regie":["Regisseurin"],"plot":"…"}`})

	idx, err := st.Merkmale(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Titel) != 3 {
		t.Fatalf("Filme und Serien, keine Staffeln und Folgen: %d", len(idx.Titel))
	}
	ta := idx.Titel[idx.Je[a]]
	if len(ta.Genres) != 1 || ta.Jahr != 2001 || len(ta.Reihen) != 1 {
		t.Errorf("Merkmale von Teil Eins: %+v", ta)
	}
	reihe := idx.ReiheTitel[ta.Reihen[0]]
	if len(reihe) != 2 || idx.Titel[reihe[0]].ID != a || idx.Titel[reihe[1]].ID != b {
		t.Errorf("Reihe nicht in ihrer Reihenfolge: %v", reihe)
	}
	if ta.Personen[0].Gewicht <= ta.Personen[1].Gewicht {
		t.Errorf("die Hauptrolle zählt nicht mehr: %+v", ta.Personen)
	}
	// Die Regie kommt im Hintergrund dazu. Bis sie da ist, darf Merkmale
	// neu lesen — darum erst danach prüfen, dass der Index im Speicher bleibt.
	bis := time.Now().Add(5 * time.Second)
	for {
		idx, _ = st.Merkmale(ctx)
		if len(idx.Titel[idx.Je[a]].Personen) == 3 {
			break
		}
		if time.Now().After(bis) {
			t.Fatalf("die Regie aus der NFO fehlt: %+v", idx.Titel[idx.Je[a]].Personen)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if p := idx.Titel[idx.Je[a]].Personen[2]; p.Gewicht != regieGewicht {
		t.Errorf("Regie gewichtet mit %v", p.Gewicht)
	}
	// Dieselbe Mediathek, die Regie aktuell: derselbe Index aus dem Speicher.
	if nochmal, _ := st.Merkmale(ctx); nochmal != idx {
		t.Error("ohne Änderung neu gelesen")
	}

	// Verlauf: Folgen zählen bei ihrer Serie, nur das eigene Profil.
	ich, _ := st.CreateAccount(ctx, NewAccount{Name: "Ich", Avatar: "av-a"})
	du, _ := st.CreateAccount(ctx, NewAccount{Name: "Du", Avatar: "av-b"})
	_ = st.SaveProgress(ctx, ich.ID, f1, 100, 100)
	_ = st.SaveProgress(ctx, ich.ID, f2, 10, 100)
	_ = st.SaveProgress(ctx, ich.ID, a, 50, 100)
	_ = st.SetRating(ctx, ich.ID, f1, 4, false)
	_ = st.AddFavorit(ctx, ich.ID, b)
	_ = st.SaveProgress(ctx, du.ID, b, 100, 100)
	_ = st.SetRating(ctx, du.ID, a, 10, true)

	v, err := st.Verlauf(ctx, ich.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 3 {
		t.Fatalf("Verlauf: %d Einträge", len(v))
	}
	if s := v[serie]; s == nil || s.Folgen != 1 || !s.Angefangen || s.Sterne != 2 || s.Reihe == 0 {
		t.Errorf("Serie: %+v", s)
	}
	if f := v[a]; f == nil || f.Anteil != 0.5 || f.Fertig || f.Sterne != 0 {
		t.Errorf("Teil Eins: %+v (Sterne eines anderen Profils?)", f)
	}
	if f := v[b]; f == nil || !f.Favorit || f.Angefangen || f.Tag == 0 {
		t.Errorf("Teil Zwei: %+v (Stand eines anderen Profils?)", f)
	}

	// Sichtbar: wie das Raster.
	sicht, err := st.SichtbareTitel(ctx, Query{Libraries: []string{lib.ID}, Freigabe: true, MitAltersgrenze: true, MaxAge: 12})
	if err != nil {
		t.Fatal(err)
	}
	if len(sicht) != 0 {
		t.Errorf("ungeprüfte Titel trotz Altersgrenze sichtbar: %v", sicht)
	}
	sicht, _ = st.SichtbareTitel(ctx, Query{Libraries: []string{lib.ID}, Freigabe: true})
	if len(sicht) != 3 || sicht[f1] {
		t.Errorf("sichtbar: %v", sicht)
	}
}
