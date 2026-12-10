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

// „Chuck - S01E01.avi" fehlt und hing an einer falsch erkannten Serie;
// „Chuck - S01E01.mkv" daneben hängt an der richtigen. Die alte Zeile
// geht, der Stand wandert mit, die falsche Serie verschwindet.
func TestUmgewandelteAustragen(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	acc, err := st.CreateAccount(ctx, NewAccount{Name: "A", LockKind: "pin", Secret: "1234", IsOwner: true})
	if err != nil {
		t.Fatal(err)
	}
	lib, err := st.CreateLibrary(ctx, "Serien", "series", "/m", "de")
	if err != nil {
		t.Fatal(err)
	}
	groesse := int64(100)
	folge := func(serie, pfad string) (item, datei string) {
		t.Helper()
		se := &Item{LibraryID: lib.ID, Kind: "series", Title: serie, MatchState: "matched"}
		must(t, st.UpsertItem(ctx, se))
		sa := &Item{LibraryID: lib.ID, Kind: "season", ParentID: se.ID, Title: "Staffel 1", SeasonNo: 1}
		must(t, st.UpsertItem(ctx, sa))
		e := &Item{LibraryID: lib.ID, Kind: "episode", ParentID: sa.ID, Title: "Folge", SeasonNo: 1, EpisodeNo: 1}
		must(t, st.UpsertItem(ctx, e))
		f := &MediaFile{ItemID: e.ID, Path: pfad, SizeBytes: groesse}
		must(t, st.UpsertFile(ctx, f))
		return e.ID, f.ID
	}
	fehlend := func(id string) {
		t.Helper()
		if _, err := st.db.Exec(`UPDATE media_file SET missing_since = 1 WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}

	falsch, altDatei := folge("Chuck's Day Off", "/m/Chuck (2007)/S1/Chuck - S01E01.avi")
	richtig, _ := folge("Chuck", "/m/Chuck (2007)/S1/Chuck - S01E01.mkv")
	fehlend(altDatei)
	must(t, st.SaveProgress(ctx, acc.ID, falsch, 500_000, 1_300_000))

	// Nicht dieselbe: Untertitel-artige Doppelendung, anderer Ordner.
	_, d2 := folge("Andere", "/m/X/Film.avi")
	fehlend(d2)
	folge("Andere 2", "/m/X/Film.de.mkv")
	folge("Andere 3", "/m/Y/Film.mkv")

	// Verschoben: Ordner umbenannt, Datei gleich (Name und Grösse) —
	// zweimal, wie auf dem NAS („(2007 - 2009)" und „Staffel 1").
	groesse = 468_549_632
	falsch2, alt2 := folge("Chuck's Day Off", "/m/Chuck (2007 - 2009)/Chuck - Staffel 1/Chuck - S01E02.avi")
	alt3 := &MediaFile{ItemID: falsch2, Path: "/m/Chuck (2007)/Chuck - Staffel 1/Chuck - S01E02.avi", SizeBytes: groesse}
	must(t, st.UpsertFile(ctx, alt3))
	richtig2, _ := folge("Chuck", "/m/Chuck (2007)/Chuck - Staffel 01/Chuck - S01E02.avi")
	fehlend(alt2)
	fehlend(alt3.ID)
	must(t, st.SaveProgress(ctx, acc.ID, falsch2, 700_000, 1_300_000))
	// Gleich gross, gleicher Name, aber zweimal da: kein eindeutiger Treffer.
	_, alt4 := folge("Doppelt", "/m/A/Gleich.avi")
	folge("Doppelt 2", "/m/B/Gleich.avi")
	folge("Doppelt 3", "/m/C/Gleich.avi")
	fehlend(alt4)
	// Umbenannt und verschoben in einem (Voyager): anderer Name, aber
	// gleiche Grösse und Laufzeit — und gleich gross ohne Laufzeit: nichts.
	groesse = 367_075_328
	voy, altV := folge("Voyager", "/m/Star Trek - Voyager/Staffel 03/3x16.058.Star.Trek.Voyager-Pon.Farr.avi")
	_, neuV := folge("Voyager", "/m/Star Trek - Voyager (1995)/Staffel 03/Star Trek - Voyager - S03E16 - Pon Farr.avi")
	for _, id := range []string{altV, neuV} {
		if _, err := st.db.Exec(`UPDATE media_file SET duration_ms = 2_700_000 WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}
	fehlend(altV)
	_ = voy
	groesse = 99_999_999
	_, altOhne := folge("Ohne Laufzeit", "/m/O/alt-name.avi")
	folge("Ohne Laufzeit 2", "/m/P/neu-name.avi")
	fehlend(altOhne)
	groesse = 100

	if p := st.UmgewandeltErsatz(ctx, altV); p != "/m/Star Trek - Voyager (1995)/Staffel 03/Star Trek - Voyager - S03E16 - Pon Farr.avi" {
		t.Fatalf("umbenannt+verschoben, Ersatz: %q", p)
	}
	if p := st.UmgewandeltErsatz(ctx, altOhne); p != "" {
		t.Fatalf("ohne Laufzeit und anderer Name trotzdem Ersatz: %q", p)
	}
	if p := st.UmgewandeltErsatz(ctx, alt2); p != "/m/Chuck (2007)/Chuck - Staffel 01/Chuck - S01E02.avi" {
		t.Fatalf("verschoben, Ersatz: %q", p)
	}
	if p := st.UmgewandeltErsatz(ctx, altDatei); p != "/m/Chuck (2007)/S1/Chuck - S01E01.mkv" {
		t.Fatalf("Ersatz: %q", p)
	}
	n, err := st.UmgewandelteAustragen(ctx, lib.ID, nil, nil)
	if err != nil || n != 4 {
		t.Fatalf("ausgetragen: %d %v (erwartet 4: umgewandelt, zweimal verschoben, einmal umbenannt+verschoben)", n, err)
	}
	if _, err := st.File(ctx, altOhne); err != nil {
		t.Error("alt-name.avi ohne Laufzeit wurde ausgetragen")
	}
	if _, err := st.File(ctx, alt4); err != nil {
		t.Error("Gleich.avi wurde ausgetragen, obwohl zwei gleiche Dateien da sind")
	}
	if p, err := st.Progress(ctx, acc.ID, richtig2); err != nil || p == nil || p.PositionMS != 700_000 {
		t.Errorf("verschoben: Stand nicht mitgewandert: %+v %v", p, err)
	}
	if _, err := st.File(ctx, altDatei); err == nil {
		t.Error("die AVI-Zeile steht noch da")
	}
	if _, err := st.File(ctx, d2); err != nil {
		t.Error("Film.avi wurde mit ausgetragen, obwohl nur Film.de.mkv daneben liegt")
	}
	if p, err := st.Progress(ctx, acc.ID, richtig); err != nil || p == nil || p.PositionMS != 500_000 {
		t.Errorf("Stand nicht mitgewandert: %+v %v", p, err)
	}
	if _, err := st.Item(ctx, falsch); err == nil {
		t.Error("die leere Folge der falschen Serie steht noch da")
	}
	var serien int
	_ = st.db.QueryRow(`SELECT count(*) FROM item WHERE kind = 'series' AND title = ?`, "Chuck's Day Off").Scan(&serien)
	if serien != 0 {
		t.Error("die falsche Serie steht noch da")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Gleicher Film (TMDb-Kennung) als zweiter Eintrag mit neuer Datei; und
// dieselbe Datei, früher als Film erkannt, heute eine Folge.
func TestGleicherFilmUndArtwechsel(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	acc, err := st.CreateAccount(ctx, NewAccount{Name: "A", LockKind: "pin", Secret: "1234", IsOwner: true})
	must(t, err)
	lib, err := st.CreateLibrary(ctx, "Alles", "movie", "/m", "de")
	must(t, err)
	film := func(titel, tmdb, pfad string, groesse int64) (item, datei string) {
		t.Helper()
		it := &Item{LibraryID: lib.ID, Kind: "movie", Title: titel, MatchState: "matched"}
		must(t, st.UpsertItem(ctx, it))
		if tmdb != "" {
			if _, err := st.db.Exec(`UPDATE item SET tmdb_id = ?, match_state = 'matched' WHERE id = ?`, tmdb, it.ID); err != nil {
				t.Fatal(err)
			}
		}
		f := &MediaFile{ItemID: it.ID, Path: pfad, SizeBytes: groesse}
		must(t, st.UpsertFile(ctx, f))
		return it.ID, f.ID
	}
	fehlend := func(id string) {
		t.Helper()
		if _, err := st.db.Exec(`UPDATE media_file SET missing_since = 1 WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}
	altLeon, altLeonDatei := film("Léon - Der Profi", "101", "/m/Leon der Profi (1994)/Léon - Der Profi (1994).mkv", 1_461_549_617)
	neuLeon, _ := film("Léon - Der Profi", "101", "/m/Léon - Der Profi (1994)/Léon - Der Profi (1994).vob", 3_921_418_240)
	fehlend(altLeonDatei)
	must(t, st.SaveProgress(ctx, acc.ID, altLeon, 900_000, 7_971_393))

	// Zweimal neu da: unklar, bleibt.
	_, altDoppelt := film("Doppelt", "202", "/m/A/Doppelt.mkv", 5_000_000)
	film("Doppelt", "202", "/m/B/Doppelt.mkv", 6_000_000)
	film("Doppelt", "202", "/m/C/Doppelt.mkv", 7_000_000)
	fehlend(altDoppelt)

	// Ohne Kennung: kein Abgleich.
	_, altOhne := film("Ohne", "", "/m/O/Ohne.mkv", 8_000_000)
	film("Ohne", "", "/m/P/Ohne.mkv", 9_000_000)
	fehlend(altOhne)

	// Film → Folge, dieselbe Datei (gleich gross und lang).
	altPilot, altPilotDatei := film("Auf Messers Schneide", "303", "/m/BSG - Pilotfilm/BSG - S00E00a & 00b.avi", 2_202_177_392)
	se := &Item{LibraryID: lib.ID, Kind: "series", Title: "BSG", MatchState: "matched"}
	must(t, st.UpsertItem(ctx, se))
	sa := &Item{LibraryID: lib.ID, Kind: "season", ParentID: se.ID, SeasonNo: 0, Title: "Specials"}
	must(t, st.UpsertItem(ctx, sa))
	ep := &Item{LibraryID: lib.ID, Kind: "episode", ParentID: sa.ID, SeasonNo: 0, EpisodeNo: 1, Title: "Pilotfilm"}
	must(t, st.UpsertItem(ctx, ep))
	neuPilot := &MediaFile{ItemID: ep.ID, Path: "/m/BSG (2005)/Staffel 00/BSG - S00E01-E02 - Pilotfilm.avi", SizeBytes: 2_202_177_392}
	must(t, st.UpsertFile(ctx, neuPilot))
	for _, id := range []string{altPilotDatei, neuPilot.ID} {
		if _, err := st.db.Exec(`UPDATE media_file SET duration_ms = 10_506_120 WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}
	fehlend(altPilotDatei)

	if p := st.UmgewandeltErsatz(ctx, altLeonDatei); p != "/m/Léon - Der Profi (1994)/Léon - Der Profi (1994).vob" {
		t.Fatalf("Léon, Ersatz: %q", p)
	}
	n, err := st.UmgewandelteAustragen(ctx, lib.ID, nil, nil)
	if err != nil || n != 2 {
		t.Fatalf("ausgetragen: %d %v (erwartet 2: Léon, Pilotfilm)", n, err)
	}
	if p, _ := st.Progress(ctx, acc.ID, neuLeon); p == nil || p.PositionMS != 900_000 {
		t.Errorf("Léon: Stand nicht mitgewandert: %+v", p)
	}
	if _, err := st.Item(ctx, altLeon); err == nil {
		t.Error("der alte Léon-Eintrag steht noch da")
	}
	if _, err := st.Item(ctx, altPilot); err == nil {
		t.Error("der falsche Film-Eintrag des Pilotfilms steht noch da")
	}
	for _, id := range []string{altDoppelt, altOhne} {
		if _, err := st.File(ctx, id); err != nil {
			t.Errorf("%s wurde ausgetragen, obwohl unklar", id)
		}
	}
}

// Dune und Captain Future wanderten aus der Film-Mediathek als Folgen in
// die Serien-Mediathek — dieselbe Datei, nur woanders.
func TestVerschobenInAndereMediathek(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	acc, err := st.CreateAccount(ctx, NewAccount{Name: "A", LockKind: "pin", Secret: "1234", IsOwner: true})
	must(t, err)
	filme, err := st.CreateLibrary(ctx, "Filme", "movies", "/medien/filme", "de")
	must(t, err)
	serien, err := st.CreateLibrary(ctx, "Serien", "series", "/medien/serien", "de")
	must(t, err)
	const groesse, dauer = int64(8_855_484_065), int64(5_730_625)
	film := &Item{LibraryID: filme.ID, Kind: "movie", Title: "Dune - Teil 1", MatchState: "matched"}
	must(t, st.UpsertItem(ctx, film))
	alt := &MediaFile{ItemID: film.ID, Path: "/medien/filme/Dune (2000)/Dune (2000).mkv", SizeBytes: groesse, DurationMS: dauer}
	must(t, st.UpsertFile(ctx, alt))
	se := &Item{LibraryID: serien.ID, Kind: "series", Title: "Dune", MatchState: "matched"}
	must(t, st.UpsertItem(ctx, se))
	sa := &Item{LibraryID: serien.ID, Kind: "season", ParentID: se.ID, Title: "Staffel 1", SeasonNo: 1}
	must(t, st.UpsertItem(ctx, sa))
	folge := &Item{LibraryID: serien.ID, Kind: "episode", ParentID: sa.ID, Title: "Dune", SeasonNo: 1, EpisodeNo: 1}
	must(t, st.UpsertItem(ctx, folge))
	must(t, st.UpsertFile(ctx, &MediaFile{ItemID: folge.ID, Path: "/medien/serien/Dune (2000)/S01/Dune - S01E01.mkv", SizeBytes: groesse, DurationMS: dauer}))
	if _, err := st.db.Exec(`UPDATE media_file SET missing_since = 1 WHERE id = ?`, alt.ID); err != nil {
		t.Fatal(err)
	}
	must(t, st.SaveProgress(ctx, acc.ID, film.ID, 1_000_000, dauer))

	if p := st.UmgewandeltErsatz(ctx, alt.ID); p != "/medien/serien/Dune (2000)/S01/Dune - S01E01.mkv" {
		t.Fatalf("Ersatz: %q", p)
	}
	n, err := st.UmgewandelteAustragen(ctx, filme.ID, nil, nil)
	if err != nil || n != 1 {
		t.Fatalf("ausgetragen: %d %v", n, err)
	}
	if p, err := st.Progress(ctx, acc.ID, folge.ID); err != nil || p == nil || p.PositionMS != 1_000_000 {
		t.Errorf("Stand nicht mitgewandert: %+v %v", p, err)
	}
	if _, err := st.Item(ctx, film.ID); err == nil {
		t.Error("der leere Film steht noch da")
	}
}

// Abgehängte Platte: „derselbe Film" (gleiche TMDb-Kennung, andere Datei)
// trägt nur aus, wenn der Ordner wirklich weg ist — und nie bei absichtlich
// getrennten Einträgen („keine Fassung").
func TestGleicherFilmNurMitVorsicht(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	lib, err := st.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	must(t, err)
	film := func(pfad string, groesse int64) (item, datei string) {
		t.Helper()
		it := &Item{LibraryID: lib.ID, Kind: "movie", Title: "Léon", MatchState: "matched"}
		must(t, st.UpsertItem(ctx, it))
		if _, err := st.db.Exec(`UPDATE item SET tmdb_id = '101', match_state = 'matched' WHERE id = ?`, it.ID); err != nil {
			t.Fatal(err)
		}
		f := &MediaFile{ItemID: it.ID, Path: pfad, SizeBytes: groesse}
		must(t, st.UpsertFile(ctx, f))
		return it.ID, f.ID
	}
	alt, altDatei := film("/m/USB/Leon (1994)/Leon.mkv", 1_000_000_000)
	film("/m/Léon Director's Cut (1994)/Leon DC.mkv", 2_000_000_000)
	if _, err := st.db.Exec(`UPDATE media_file SET missing_since = 1 WHERE id = ?`, altDatei); err != nil {
		t.Fatal(err)
	}
	nein := func(string) bool { return false }
	if n, err := st.UmgewandelteAustragen(ctx, lib.ID, nil, nein); err != nil || n != 0 {
		t.Fatalf("mit Vorsicht ausgetragen: %d %v", n, err)
	}
	must(t, st.KeineFassungSetzen(ctx, alt))
	if n, err := st.UmgewandelteAustragen(ctx, lib.ID, nil, nil); err != nil || n != 0 {
		t.Fatalf("trotz „keine Fassung“ ausgetragen: %d %v", n, err)
	}
	if _, err := st.Item(ctx, alt); err != nil {
		t.Error("der Eintrag ist weg")
	}
}
