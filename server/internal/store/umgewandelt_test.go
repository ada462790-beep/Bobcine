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
	groesse = 100

	if p := st.UmgewandeltErsatz(ctx, alt2); p != "/m/Chuck (2007)/Chuck - Staffel 01/Chuck - S01E02.avi" {
		t.Fatalf("verschoben, Ersatz: %q", p)
	}
	if p := st.UmgewandeltErsatz(ctx, altDatei); p != "/m/Chuck (2007)/S1/Chuck - S01E01.mkv" {
		t.Fatalf("Ersatz: %q", p)
	}
	n, err := st.UmgewandelteAustragen(ctx, lib.ID)
	if err != nil || n != 3 {
		t.Fatalf("ausgetragen: %d %v (erwartet 3: umgewandelt + zweimal verschoben)", n, err)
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
