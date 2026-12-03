// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bobcine/internal/store"
)

// Ein Film mit zwei Fassungen, eine Folge in zwei Qualitäten, ein Film in
// zwei Teilen — jede Datei mit eigener NFO und eigenem Poster, wie Emby
// sie ablegt. Früher las jeder Durchlauf beide NFOs nacheinander, die
// zweite ersetzte die erste, beim nächsten Mal umgekehrt: Jede Nacht
// „3 aktualisiert", das Poster neu kopiert, und wo die Kennungen in den
// NFOs verschieden waren, stand der Titel wieder auf „wartet" und wurde
// bei TMDb neu nachgeschlagen („3 Titel geprüft · 3 zugeordnet").
func TestNFOJeFassungNichtJedeNachtAktualisiert(t *testing.T) {
	root := t.TempDir()
	dateienHinlegen(t, root,
		"Nordlicht (2025)/Nordlicht (2025) - 1080p.mkv",
		"Nordlicht (2025)/Nordlicht (2025) - 2160p.mkv",
		"Nordlicht (2025)/Nordlicht (2025) - 1080p-poster.jpg",
		"Nordlicht (2025)/Nordlicht (2025) - 2160p-poster.jpg",
		"Teile (2016)/Teile - Teil 1 (2016).mkv",
		"Teile (2016)/Teile - Teil 2 (2016).mkv",
		"Fallout (2024)/Season 01/Fallout S01E01.mkv",
		"Fallout (2024)/Season 01/Fallout S01E02 1080p.mkv",
		"Fallout (2024)/Season 01/Fallout S01E02 720p.mkv",
	)
	schreib := func(p, inhalt string) {
		if err := os.WriteFile(filepath.Join(root, p), []byte(inhalt), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	schreib("Nordlicht (2025)/Nordlicht (2025) - 1080p.nfo", "<movie><title>Nordlicht A</title></movie>")
	schreib("Nordlicht (2025)/Nordlicht (2025) - 2160p.nfo", "<movie><title>Nordlicht B</title></movie>")
	schreib("Teile (2016)/Teile - Teil 1 (2016).nfo", "<movie><title>Teile</title><tmdbid>56</tmdbid></movie>")
	schreib("Teile (2016)/Teile - Teil 2 (2016).nfo", "<movie><title>Teile</title><tmdbid>55</tmdbid></movie>")
	schreib("Fallout (2024)/Season 01/Fallout S01E02 1080p.nfo", "<episodedetails><title>A</title></episodedetails>")
	schreib("Fallout (2024)/Season 01/Fallout S01E02 720p.nfo", "<episodedetails><title>B</title></episodedetails>")

	st, err := store.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	lib, _ := st.CreateLibrary(ctx, "Gemischt", "movie", root, "de")
	sc := New(st, &mitUntertitelnProbe{})
	sc.BilderOrdner = t.TempDir()
	if _, err := sc.Scan(ctx, *lib); err != nil {
		t.Fatal(err)
	}
	// Die Zuordnung war da (alles erkannt).
	if _, err := st.DB().Exec(`UPDATE item SET match_state = 'matched'`); err != nil {
		t.Fatal(err)
	}
	zaehler := schreibZaehler(t, st)
	for i := 0; i < 3; i++ {
		s0, m0 := store.Stand(), store.StandMediathek()
		res, err := sc.Scan(ctx, *lib)
		if err != nil {
			t.Fatal(err)
		}
		if res.Added != 0 || res.Updated != 0 {
			t.Fatalf("Durchlauf %d ohne Änderung meldet %d neu, %d aktualisiert", i+2, res.Added, res.Updated)
		}
		var wartend int
		_ = st.DB().QueryRow(`SELECT count(*) FROM item WHERE match_state != 'matched'`).Scan(&wartend)
		if wartend != 0 {
			t.Fatalf("Durchlauf %d: %d Titel warten wieder auf die Zuordnung", i+2, wartend)
		}
		if store.Stand() != s0 || store.StandMediathek() != m0 {
			t.Fatalf("Durchlauf %d ohne Änderung rückte den Stand weiter (%d→%d, Mediathek %d→%d)",
				i+2, s0, store.Stand(), m0, store.StandMediathek())
		}
	}
	// Je Durchlauf nur das Ergebnis (library).
	if n := zaehler(); n != 3 {
		t.Fatalf("Durchläufe ohne Änderung schrieben %d Zeilen der Mediathek, erwartet 3 (Ergebnis)", n)
	}

	// Emby frischt seine NFOs auf: gleicher Inhalt, neues Datum. Das ist
	// keine Änderung.
	spaeter := time.Now().Add(time.Hour)
	for _, p := range []string{"Teile (2016)/Teile - Teil 1 (2016).nfo", "Teile (2016)/Teile - Teil 2 (2016).nfo"} {
		_ = os.Chtimes(filepath.Join(root, p), spaeter, spaeter)
	}
	m0 := store.StandMediathek()
	if res, _ := sc.Scan(ctx, *lib); res.Updated != 0 {
		t.Fatalf("neu geschriebene NFO mit gleichem Inhalt zählt als aktualisiert: %+v", res)
	}
	if store.StandMediathek() != m0 {
		t.Fatal("neu geschriebene NFO mit gleichem Inhalt rückte StandMediathek weiter")
	}
	// Ändert sich der Inhalt wirklich, gilt das sehr wohl.
	schreib("Teile (2016)/Teile - Teil 1 (2016).nfo", "<movie><title>Teile neu</title><tmdbid>56</tmdbid></movie>")
	_ = os.Chtimes(filepath.Join(root, "Teile (2016)/Teile - Teil 1 (2016).nfo"), spaeter.Add(time.Hour), spaeter.Add(time.Hour))
	if res, _ := sc.Scan(ctx, *lib); res.Updated != 1 {
		t.Fatalf("geänderte NFO: %+v, erwartet 1 aktualisiert", res)
	}
}
