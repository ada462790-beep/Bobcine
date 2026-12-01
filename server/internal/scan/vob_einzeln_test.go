// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package scan

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"bobcine/internal/store"
)

// Issue #2: Eine .vob mit eigenem Namen enthält den ganzen Film und kommt
// in die Mediathek wie jede andere Videodatei. Stücke einer DVD bleiben
// draussen — im Ordner VIDEO_TS wählt der Durchlauf weiter selbst, lose
// Stücke („VTS_01_1.VOB", „VIDEO_TS.VOB", oder neben VIDEO_TS.IFO)
// stehen unter Aufräumen › Ausgelassene Dateien.
func TestEinzelneVOB(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{
		"Zimmer 1408 (2007).vob",
		// Teile wie bei anderen Dateien.
		"Es (1990)/Es (1990) - Teil 1.vob",
		"Es (1990)/Es (1990) - Teil 2.vob",
		// Eine Folge bleibt eine Folge.
		"Dr. House/Staffel 1/Dr. House S01E02.vob",
		// DVD im Ordner VIDEO_TS: wie bisher nur der Hauptfilm.
		"Heidi (2015)/VIDEO_TS/VIDEO_TS.VOB",
		"Heidi (2015)/VIDEO_TS/VTS_01_0.VOB",
		"Heidi (2015)/VIDEO_TS/VTS_01_1.VOB",
		// Lose Stücke einer DVD neben dem Film.
		"Alien (1979)/Alien (1979).mkv",
		"Alien (1979)/VTS_01_1.VOB",
		"Alien (1979)/VIDEO_TS.VOB",
		// Inhalt einer DVD ohne den Ordner VIDEO_TS, mit einem Namen, der
		// nach Film aussieht: die Steuerdatei daneben verrät es.
		"Brazil (1985)/VIDEO_TS.IFO",
		"Brazil (1985)/Brazil (1985).vob",
	} {
		p := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("xx"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	lib, _ := st.CreateLibrary(ctx, "Filme", "movie", root, "de")
	s := New(st, nil)
	if _, err := s.Scan(ctx, *lib); err != nil {
		t.Fatal(err)
	}

	titel := func(rel string) *store.Item {
		t.Helper()
		id, err := st.ItemZuPfad(ctx, filepath.Join(root, rel))
		if err != nil || id == "" {
			return nil
		}
		it, err := st.Item(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	if it := titel("Zimmer 1408 (2007).vob"); it == nil {
		t.Error("Zimmer 1408 (2007).vob nicht eingelesen")
	} else if it.Kind != "movie" || it.Title != "Zimmer 1408" || it.Year != 2007 {
		t.Errorf("Zimmer 1408: %s %q %v", it.Kind, it.Title, it.Year)
	}
	if it := titel("Es (1990)/Es (1990) - Teil 1.vob"); it == nil {
		t.Error("Es Teil 1 nicht eingelesen")
	} else {
		dateien, _ := st.FilesFor(ctx, it.ID)
		sort.Slice(dateien, func(i, j int) bool { return dateien[i].PartNo < dateien[j].PartNo })
		if it.Title != "Es" || len(dateien) != 2 || dateien[1].PartNo != 2 {
			t.Errorf("Es: %q mit %d Dateien", it.Title, len(dateien))
		}
	}
	if it := titel("Dr. House/Staffel 1/Dr. House S01E02.vob"); it == nil || it.Kind != "episode" {
		t.Errorf("Folge als .vob: %+v", it)
	}
	if titel("Heidi (2015)/VIDEO_TS/VTS_01_1.VOB") == nil {
		t.Error("DVD-Ordner nicht mehr eingelesen")
	}
	for _, rel := range []string{
		"Heidi (2015)/VIDEO_TS/VIDEO_TS.VOB", "Heidi (2015)/VIDEO_TS/VTS_01_0.VOB",
		"Alien (1979)/VTS_01_1.VOB", "Alien (1979)/VIDEO_TS.VOB", "Brazil (1985)/Brazil (1985).vob",
	} {
		if it := titel(rel); it != nil {
			t.Errorf("%s eingelesen als %q", rel, it.Title)
		}
	}
	if it := titel("Alien (1979)/Alien (1979).mkv"); it == nil || it.Title != "Alien" {
		t.Errorf("Alien.mkv: %+v", it)
	}

	// Unter Aufräumen: die losen Stücke, nicht die im Ordner VIDEO_TS
	// (der steht als ganzer unter „DVD- und Blu-ray-Ordner").
	var teile []string
	for _, a := range s.Ausgelassen(lib.ID) {
		if a.Grund == AuslassDVDTeil {
			teile = a.Pfade
		}
	}
	want := []string{
		filepath.Join(root, "Alien (1979)/VIDEO_TS.VOB"),
		filepath.Join(root, "Alien (1979)/VTS_01_1.VOB"),
		filepath.Join(root, "Brazil (1985)/Brazil (1985).vob"),
	}
	if len(teile) != len(want) {
		t.Fatalf("lose DVD-Stücke %v, erwartet %v", teile, want)
	}
	for i := range want {
		if teile[i] != want[i] {
			t.Errorf("lose DVD-Stücke %v, erwartet %v", teile, want)
			break
		}
	}
	// Gezählt wird gleich wie eingelesen.
	if n := zaehlenFuer(root, "movie"); n != 6 {
		t.Errorf("zaehlenFuer = %d, erwartet 6", n)
	}
}

// DVDTeil entscheidet für das Umpacken einzelner Dateien und die
// Auto-Warteschlange, was eine ganze .vob ist.
func TestDVDTeil(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"A/VIDEO_TS/VTS_01_1.VOB", "B/Film (2001).vob", "C/VTS_02_1.VOB",
		"D/VTS_01_0.IFO", "D/Film.vob", "E/video_ts.vob", "F/BDMV/STREAM/x.vob"} {
		p := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	for f, want := range map[string]bool{
		"A/VIDEO_TS/VTS_01_1.VOB": true, "B/Film (2001).vob": false, "C/VTS_02_1.VOB": true,
		"D/Film.vob": true, "E/video_ts.vob": true, "F/BDMV/STREAM/x.vob": true, "B/Film (2001).mkv": false,
	} {
		if got := DVDTeil(filepath.Join(root, f)); got != want {
			t.Errorf("DVDTeil(%s) = %v, erwartet %v", f, got, want)
		}
	}
}
