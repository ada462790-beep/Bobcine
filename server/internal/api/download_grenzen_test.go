// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"bobcine/internal/store"
)

// Ohne Laufzeit: aus Grösse und Bitrate geschätzt, sonst keine Stufe. Keine
// Schätzung grösser als das Original; was nicht kleiner würde, fehlt.
func TestDownloadStufenSchaetzungUndOriginal(t *testing.T) {
	ohneDauer := store.MediaFile{Width: 1920, Height: 1080, Bitrate: 20_000_000, SizeBytes: 150_000_000}
	stufen := downloadStufen(&ohneDauer)
	if len(stufen) < 2 {
		t.Fatalf("ohne Laufzeit, mit Bitrate: %+v", stufen)
	}
	for _, s := range stufen[1:] {
		if s.Groesse <= 0 || s.Groesse >= ohneDauer.SizeBytes || s.GroesseHEVC > ohneDauer.SizeBytes {
			t.Errorf("Schätzung %s: %+v", s.ID, s)
		}
	}
	if s := downloadStufen(&store.MediaFile{Width: 1920, Height: 1080, SizeBytes: 150_000_000}); len(s) != 1 {
		t.Fatalf("ohne Laufzeit und Bitrate: %+v", s)
	}
	if dlStufeWaehlen(&store.MediaFile{Width: 1920, Height: 1080, SizeBytes: 150_000_000}, "720p") != nil {
		t.Fatal("Stufe ohne Schätzung wählbar")
	}
	// Eine kleine Datei mit falsch hoher Bitrate-Angabe: Stufen, die nicht
	// kleiner würden, gibt es nicht.
	klein := store.MediaFile{Width: 1920, Height: 1080, Bitrate: 20_000_000, DurationMS: 3_600_000, SizeBytes: 1_000_000_000}
	for _, s := range downloadStufen(&klein)[1:] {
		if s.Groesse >= klein.SizeBytes {
			t.Errorf("%s nicht kleiner als das Original: %d", s.ID, s.Groesse)
		}
	}
	ids := map[string]bool{}
	for _, s := range downloadStufen(&klein) {
		ids[s.ID] = true
	}
	if ids["1080p"] || ids["720p"] || !ids["480p"] {
		t.Fatalf("Stufen für 1 GB in einer Stunde: %v", ids)
	}
}

// Die Grenze für FFmpeg (-fs): Wer sie erreicht, gilt als abgeschnitten.
func TestDownloadGroessenGrenze(t *testing.T) {
	a := &dlAuftrag{geschaetzt: 100 << 20}
	ziel := filepath.Join(t.TempDir(), "x.mp4")
	if err := os.WriteFile(ziel, make([]byte, 10<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dlGroessePruefen(a, ziel); err != nil {
		t.Fatalf("kleine Datei: %v", err)
	}
	f, _ := os.OpenFile(ziel, os.O_RDWR, 0)
	_ = f.Truncate(dlHoechstGroesse(a.geschaetzt))
	f.Close()
	if err := dlGroessePruefen(a, ziel); err != errDlZuGross {
		t.Fatalf("an der Grenze: %v", err)
	}
}

// Viele gleichzeitige Aufträge kommen nicht an „zwanzig je Profil" vorbei.
func TestDownloadAnlegenGleichzeitig(t *testing.T) {
	h := newHarness(t)
	dlMitAttrappe(t, h)
	dlUhr(h, time.Date(2026, 3, 4, 14, 0, 0, 0, time.Local)) // tagsüber: „hat Zeit" wartet
	var dateien []string
	for i := 0; i < dlJeProfil+8; i++ {
		_, f := dlFilm(h, fmt.Sprintf("Film %d", i), 1)
		dateien = append(dateien, f)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	angenommen := 0
	for _, f := range dateien {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, _, _ := dlAnlegenTest(t, h, h.tok, f, "480p", false); c == http.StatusAccepted {
				mu.Lock()
				angenommen++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if angenommen != dlJeProfil {
		t.Fatalf("%d Aufträge angenommen, erlaubt %d", angenommen, dlJeProfil)
	}
}

// Mit „dringend" belegt ein Profil höchstens einen Umwandlungsplatz.
func TestDownloadDringendEinPlatzJeProfil(t *testing.T) {
	t.Setenv("BOBCINE_MAX_UMWANDLUNGEN", "3")
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	_, f1 := dlFilm(h, "Eins", 1)
	_, f2 := dlFilm(h, "Zwei", 1)
	_, d1, _ := dlAnlegenTest(t, h, h.tok, f1, "480p", true)
	if id := at.startErwarten(t); id != d1.ID {
		t.Fatalf("gestartet %s", id)
	}
	_, d2, _ := dlAnlegenTest(t, h, h.tok, f2, "480p", true)
	at.keinStart(t)
	if _, an := dlLesen(t, h, h.tok, d2.ID); an.Zustand != dlWartet {
		t.Fatalf("zweiter dringender desselben Profils: %+v", an)
	}
	// Ein anderes Profil kommt sofort dran.
	mara := h.gast("Mara", false, h.lib.ID)
	_, d3, raw := dlAnlegenTest(t, h, mara, f1, "480p", true)
	if id := at.startErwarten(t); id != d3.ID {
		t.Fatalf("anderes Profil: %s (%s)", id, raw)
	}
	// Ist der erste fertig, startet der zweite.
	at.weiter <- struct{}{}
	if id := at.startErwarten(t); id != d2.ID {
		t.Fatalf("nach dem ersten: %s", id)
	}
	at.weiter <- struct{}{}
	at.weiter <- struct{}{}
}

// Ein abgebrochener, unfertiger Auftrag zählt nicht zum Tageskontingent;
// ein fertiger schon.
func TestDownloadAbbruchZaehltNicht(t *testing.T) {
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	_, f1 := dlFilm(h, "Eins", 1)
	_, f2 := dlFilm(h, "Zwei", 1)
	_, f3 := dlFilm(h, "Drei", 1)
	tok := h.gast("Mara", false, h.lib.ID)
	acc, _, _ := h.st.LookupToken(t.Context(), tok)
	lim, _ := h.st.Limits(t.Context(), acc.ID)
	lim.AllowDownload, lim.MaxDownloads = true, 1
	if err := h.st.SetLimits(t.Context(), acc.ID, lim); err != nil {
		t.Fatal(err)
	}
	code, a1, raw := dlAnlegenTest(t, h, tok, f1, "480p", true)
	if code != http.StatusAccepted {
		t.Fatalf("erster: %d %s", code, raw)
	}
	// Solange er offen ist, ist das Kontingent (1) verplant.
	if code, _, _ := dlAnlegenTest(t, h, tok, f2, "480p", true); code != http.StatusTooManyRequests {
		t.Fatalf("zweiter neben einem offenen: %d", code)
	}
	at.startErwarten(t)
	if r, _ := h.do("DELETE", "/api/v1/downloads/"+a1.ID, "", tok); r.StatusCode != http.StatusNoContent {
		t.Fatalf("abbrechen: %d", r.StatusCode)
	}
	bisWahr(t, "Lauf beendet", func() bool { return h.api.dlLaufend() == 0 })
	code, a2, raw := dlAnlegenTest(t, h, tok, f2, "480p", true)
	if code != http.StatusAccepted {
		t.Fatalf("nach dem Abbruch: %d %s", code, raw)
	}
	at.startErwarten(t)
	at.weiter <- struct{}{}
	dlZustand(t, h, tok, a2.ID, dlFertig)
	if code, _, _ := dlAnlegenTest(t, h, tok, f3, "480p", true); code != http.StatusTooManyRequests {
		t.Fatalf("nach einem fertigen: %d", code)
	}
}
