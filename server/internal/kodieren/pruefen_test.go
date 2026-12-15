// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

import (
	"bobcine/internal/umpacken"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
)

// Eine einzeln abgeschnittene Bild- oder Tonspur fällt auf, auch wenn die
// längste Spur die volle Laufzeit hat. War die Spur schon in der Quelle
// kürzer, darf sie es mit PruefenMitQuelle auch in der neuen Datei sein.
func TestPruefenSpurAbgeschnitten(t *testing.T) {
	w := werkzeuge(t)
	dir := t.TempDir()
	ff := func(args ...string) {
		t.Helper()
		a := append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)
		if out, err := exec.Command(w.FFmpeg, a...).CombinedOutput(); err != nil {
			t.Skipf("ffmpeg: %v %s", err, out)
		}
	}
	quelle := filepath.Join(dir, "quelle.avi")
	bauen(t, quelle, "14", nil, "-c:v", "mpeg4", "-q:v", "5", "-c:a", "libmp3lame")
	spuren, dauer, _ := plan(t, w, quelle)
	voll := filepath.Join(dir, "voll.mkv")
	ff("-i", quelle, "-c", "copy", voll)
	tonKurz := filepath.Join(dir, "ton-kurz.mkv")
	ff("-i", quelle, "-t", "4", "-i", quelle, "-map", "0:v", "-map", "1:a", "-c", "copy", tonKurz)
	bildKurz := filepath.Join(dir, "bild-kurz.mkv")
	ff("-t", "4", "-i", quelle, "-i", quelle, "-map", "0:v", "-map", "1:a", "-c", "copy", bildKurz)
	ctx := context.Background()
	art := func(err error) string {
		var a *Abweichung
		if errors.As(err, &a) {
			return a.Art
		}
		if err != nil {
			return "kein *Abweichung: " + err.Error()
		}
		return ""
	}
	if err := Pruefen(ctx, w, spuren, "mpeg4", dauer, voll); err != nil {
		t.Fatal("vollständig:", err)
	}
	if err := PruefenMitQuelle(ctx, w, spuren, "mpeg4", dauer, quelle, voll); err != nil {
		t.Fatal("vollständig mit Quelle:", err)
	}
	// VORÜBERGEHEND (Fehlersuche FFmpeg 8.0): was ffprobe liest.
	{
		eq, errQ := spurEnden(ctx, w, quelle, umpacken.Suchweite(quelle), 0)
		en, errN := spurEnden(ctx, w, tonKurz, nil, 0)
		t.Logf("DIAG spuren=%+v dauer=%d quelle=%v (%v) tonKurz=%v (%v)", spuren, dauer, eq, errQ, en, errN)
	}
	for _, p := range []string{tonKurz, bildKurz} {
		if a := art(Pruefen(ctx, w, spuren, "mpeg4", dauer, p)); a != "spurende" {
			t.Errorf("%s: %q", filepath.Base(p), a)
		}
		if a := art(PruefenMitQuelle(ctx, w, spuren, "mpeg4", dauer, quelle, p)); a != "spurende" {
			t.Errorf("%s mit Quelle: %q", filepath.Base(p), a)
		}
		// Unbekannte Laufzeit der Quelle: gemessen an ihren Spuren.
		if a := art(PruefenMitQuelle(ctx, w, spuren, "mpeg4", 0, quelle, p)); a != "spurende" {
			t.Errorf("%s ohne Laufzeit: %q", filepath.Base(p), a)
		}
	}

	// Schon die Quelle hat nur 4 s Ton (alte AVI): Mit der Quelle geht das
	// durch, ohne nicht.
	kurzeQuelle := filepath.Join(dir, "kurzer-ton.avi")
	ff("-f", "lavfi", "-i", "testsrc=size=320x240:rate=25:duration=14", "-f", "lavfi", "-i", "sine=duration=4",
		"-c:v", "mpeg4", "-q:v", "5", "-c:a", "libmp3lame", kurzeQuelle)
	kSpuren, kDauer, _ := plan(t, w, kurzeQuelle)
	kNeu := filepath.Join(dir, "kurzer-ton.mkv")
	ff("-i", kurzeQuelle, "-c", "copy", kNeu)
	if err := PruefenMitQuelle(ctx, w, kSpuren, "mpeg4", kDauer, kurzeQuelle, kNeu); err != nil {
		t.Errorf("kurzer Ton schon in der Quelle: %v", err)
	}
	if a := art(Pruefen(ctx, w, kSpuren, "mpeg4", kDauer, kNeu)); a != "spurende" {
		t.Errorf("ohne Quelle: %q", a)
	}
}
