// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package stream

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// spaeteVOB: eine DVD-ähnliche Datei (MPEG-PS, MPEG-2, AC3) mit einer
// zweiten Tonspur (LPCM, wird zu pcm_dvd), die erst nach 40 s beginnt und
// nach 50 s wieder endet — so, wie bei DVDs Kommentarspuren oder
// Untertitel erst spät auftauchen. Findet ffprobe sie auch ohne grössere
// Suchweite, taugt die Datei nicht für den Test.
func spaeteVOB(t *testing.T) string {
	t.Helper()
	for _, p := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(p); err != nil {
			t.Skip("ohne FFmpeg nicht prüfbar")
		}
	}
	pfad := filepath.Join(t.TempDir(), "Zimmer 1408 (2007).vob")
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=25:duration=90",
		"-f", "lavfi", "-i", "sine=f=880:duration=90",
		"-itsoffset", "40", "-f", "lavfi", "-i", "sine=f=440:duration=10",
		"-map", "0:v", "-map", "1:a", "-map", "2:a",
		"-c:v", "mpeg2video", "-b:v", "2M", "-c:a:0", "ac3", "-b:a:0", "64k", "-c:a:1", "pcm_s16be",
		"-f", "vob", pfad).CombinedOutput()
	if err != nil {
		t.Skipf("VOB-Testdatei nicht erzeugbar: %v %s", err, out)
	}
	n, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=index",
		"-of", "csv=p=0", pfad).Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(strings.TrimSpace(string(n)), "\n")+1 != 2 {
		t.Skipf("ffprobe findet die späte Spur auch so: %q", n)
	}
	return pfad
}

// Ausmessen: Die späte Tonspur ist dabei (Scan, Spuren in der Oberfläche).
func TestProbeFindetSpaeteTonspur(t *testing.T) {
	pfad := spaeteVOB(t)
	ff := NewFFmpeg("", "")
	ctx, ab := context.WithTimeout(context.Background(), 30*time.Second)
	defer ab()
	p, err := ff.Probe(ctx, pfad)
	if err != nil {
		t.Fatal(err)
	}
	if p.VideoCodec != "mpeg2video" || p.Container != "mpeg" {
		t.Errorf("Bild %q, Behälter %q", p.VideoCodec, p.Container)
	}
	var ton []string
	for _, s := range p.Tracks {
		if s.Kind == "audio" {
			ton = append(ton, s.Codec)
		}
	}
	if len(ton) != 2 || ton[0] != "ac3" || ton[1] != "pcm_dvd" {
		t.Errorf("Tonspuren %v, erwartet [ac3 pcm_dvd]", ton)
	}
}

// Abspielen: Nur wenn die gewählte Spur ohne Suchen fehlt, sucht FFmpeg
// weit — die erste Tonspur startet ohne Verzögerung.
func TestEingangWeite(t *testing.T) {
	pfad := spaeteVOB(t)
	ff := NewFFmpeg("", "")
	if a := ff.EingangWeite(pfad, 1, -1); a != nil {
		t.Errorf("erste Tonspur: %v, erwartet nichts", a)
	}
	if a := ff.EingangWeite(pfad, -1, -1); a != nil {
		t.Errorf("ohne Spurwahl: %v", a)
	}
	if a := ff.EingangWeite(pfad, 2, -1); len(a) == 0 || a[0] != "-probesize" {
		t.Errorf("späte Tonspur: %v, erwartet -probesize …", a)
	}
	// Ein eingebrannter Untertitel dahinter zählt genauso.
	if a := ff.EingangWeite(pfad, 1, 5); len(a) == 0 {
		t.Error("späte Untertitelspur: keine Suchweite")
	}
	// Gewöhnliche Dateien: nie.
	mkv := filepath.Join(t.TempDir(), "Film.mkv")
	os.WriteFile(mkv, []byte("x"), 0o644)
	if a := ff.EingangWeite(mkv, 7); a != nil {
		t.Errorf("MKV: %v", a)
	}
}

// Wiedergabe im Browser: MPEG-2 wird H.264, die späte LPCM-Spur AAC.
// Ohne die Suchweite bräche FFmpeg mit „Stream map '0:2' matches no
// streams" ab.
func TestRemuxSpaeteTonspur(t *testing.T) {
	pfad := spaeteVOB(t)
	ff := NewFFmpeg("", "")
	ctx, ab := context.WithTimeout(context.Background(), 90*time.Second)
	defer ab()
	body, stop, err := ff.Remux(ctx, RemuxJob{SourcePath: pfad, Plan: Plan{VideoCodec: "h264", Height: 240},
		AudioIndex: 2, StartSec: 38, Einbrennen: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	out := filepath.Join(t.TempDir(), "strom.mp4")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := io.Copy(f, body)
	f.Close()
	if n < 10_000 {
		t.Fatalf("nur %d Bytes gekommen", n)
	}
	probe, err := exec.Command("ffprobe", "-v", "error", "-show_entries",
		"stream=codec_type,codec_name", "-of", "csv=p=0", out).Output()
	if err != nil {
		t.Fatalf("der Strom ist nicht abspielbar: %v", err)
	}
	if got := string(probe); !strings.Contains(got, "h264") || !strings.Contains(got, "aac") {
		t.Errorf("Bild oder Ton fehlt: %q", got)
	}
}
