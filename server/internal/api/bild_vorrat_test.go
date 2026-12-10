// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Nach einem Lauf liegen Poster und Hintergründe in den Breiten bereit, in
// denen Web und Apps sie anfragen — das erste Ansehen muss nichts mehr
// verkleinern (früher 1–1,5 s je grossem Bild auf einer NAS). Was schmal
// genug ist, wird nicht vergrössert; ein zweiter Lauf tut nichts mehr.
func TestBilderAufVorrat(t *testing.T) {
	alt := vorratPause
	vorratPause = 0
	t.Cleanup(func() { vorratPause = alt })
	h := newHarness(t)
	ctx := t.Context()
	gross, _ := h.film("Gross", 1)
	schmal, _ := h.film("Schmal", 1)
	ablegen := func(id, kind string, b, hoehe int) string {
		t.Helper()
		name := id + "-" + kind + ".jpg"
		if err := os.WriteFile(filepath.Join(h.api.metaR().ArtDir(), name), testJPEG(t, b, hoehe, color.RGBA{90, 20, 20, 255}), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := h.st.SetArtwork(ctx, id, kind, name, ""); err != nil {
			t.Fatal(err)
		}
		return name
	}
	poster := ablegen(gross, "poster", 1000, 1500)
	hinten := ablegen(gross, "backdrop", 2400, 1350)
	klein := ablegen(schmal, "poster", 400, 600)

	if n := h.api.bilderAufVorratJetzt(ctx); n != 3+3+1 {
		t.Fatalf("%d Bilder verkleinert, erwartet 7 (Poster 342/500/780, Hintergrund 780/1280/1920, kleines Poster 342)", n)
	}
	da := func(name string, b int) bool {
		_, err := os.Stat(filepath.Join(h.daten, kleinOrdner, strconv.Itoa(b), name[:len(name)-4]+".jpg"))
		return err == nil
	}
	for _, b := range []int{342, 500, 780} {
		if !da(poster, b) {
			t.Errorf("Poster in %d fehlt", b)
		}
	}
	for _, b := range []int{780, 1280, 1920} {
		if !da(hinten, b) {
			t.Errorf("Hintergrund in %d fehlt", b)
		}
	}
	if !da(klein, 342) || da(klein, 500) || da(klein, 780) {
		t.Error("schmales Poster: nur 342 soll entstehen, nichts vergrössert")
	}
	if n := h.api.bilderAufVorratJetzt(ctx); n != 0 {
		t.Fatalf("zweiter Lauf verkleinerte %d Bilder neu", n)
	}
	// Die Anfrage nimmt die vorbereitete Fassung, ohne neu zu rechnen.
	start := time.Now()
	resp, raw := h.do("GET", "/api/v1/art/"+gross+"/backdrop?w=1280", "", h.tok)
	if resp.StatusCode != 200 || len(raw) == 0 {
		t.Fatalf("Hintergrund: %d", resp.StatusCode)
	}
	t.Logf("Hintergrund 1280 aus dem Vorrat: %v", time.Since(start))
}
