// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package stream

import (
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// segmentSpanne: erster und letzter Zeitstempel von Bild und Ton eines
// Segments, ohne den festen Versatz von zehn Sekunden.
func segmentSpanne(t *testing.T, pfad string) (bild, ton [2]float64) {
	t.Helper()
	for i, spur := range []string{"v:0", "a:0"} {
		aus, err := exec.Command("ffprobe", "-v", "error", "-select_streams", spur,
			"-show_entries", "packet=pts_time", "-of", "csv=p=0", pfad).Output()
		if err != nil {
			t.Fatal(err)
		}
		v := [2]float64{math.Inf(1), math.Inf(-1)}
		for _, z := range strings.Fields(string(aus)) {
			if x, err := strconv.ParseFloat(strings.Trim(z, ","), 64); err == nil {
				v[0], v[1] = min(v[0], x-10), max(v[1], x-10)
			}
		}
		if i == 0 {
			bild = v
		} else {
			ton = v
		}
	}
	return bild, ton
}

func sprungQuelle(t *testing.T, name string, args ...string) (*FFmpeg, string) {
	t.Helper()
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip("ohne " + b)
		}
	}
	pfad := filepath.Join(t.TempDir(), name)
	a := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=320x180:rate=24:duration=20",
		"-f", "lavfi", "-i", "sine=duration=20"}
	if out, err := exec.Command("ffmpeg", append(append(a, args...), pfad)...).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v %s", err, out)
	}
	return NewFFmpeg("", ""), pfad
}

// Neu gerechnetes Bild mit kopiertem Ton: Nach einem Sprung begann der Ton
// am Schlüsselbild davor, Sekunden vor dem Bild. Wer die Zeit am ersten
// Zeitstempel festmacht (Android), stand danach ebenso weit daneben.
func TestSprungKopierterTonBeginntMitDemBild(t *testing.T) {
	ff, quelle := sprungQuelle(t, "q.mp4", "-c:v", "libx264", "-preset", "ultrafast", "-g", "480",
		"-pix_fmt", "yuv420p", "-c:a", "aac")
	tr, err := NewTranscoder(ff, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer tr.StopAll()
	d, err := ff.Feinmessung(t.Context(), quelle)
	if err != nil {
		t.Fatal(err)
	}
	j := Job{SessionID: "s", SourcePath: quelle, DurationMS: 20_000, Plan: Plan{VideoCodec: "h264", Height: 180},
		AudioIndex: -1, QuellCodec: "h264", Details: d, TonCodec: "aac", TonKopieren: true}
	pfad, err := tr.Segment(t.Context(), j, 3)
	if err != nil {
		t.Fatal(err)
	}
	bild, ton := segmentSpanne(t, pfad)
	if ton[0] < bild[0]-0.3 {
		t.Fatalf("Ton ab %.2f s, Bild ab %.2f s", ton[0], bild[0])
	}
}

// Kopiertes HEVC mit B-Bildern (iPhone, iPad, Mac, Apple TV): Der Ton kam
// gut 80 ms vor dem Bild, in jedem Segment.
func TestKopiertesHEVCLiegtBeimTon(t *testing.T) {
	for name, args := range map[string][]string{
		"b.mkv":    {"-x265-params", "log-level=none:keyint=48:min-keyint=48:scenecut=0:bframes=4", "-c:a", "aac"},
		"b.mp4":    {"-x265-params", "log-level=none:keyint=48:min-keyint=48:scenecut=0:bframes=4", "-c:a", "aac"},
		"ohne.mkv": {"-x265-params", "log-level=none:keyint=48:min-keyint=48:scenecut=0:bframes=0", "-c:a", "ac3"},
	} {
		t.Run(name, func(t *testing.T) {
			ff, quelle := sprungQuelle(t, name, append([]string{"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-tag:v", "hvc1"}, args...)...)
			tr, err := NewTranscoder(ff, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer tr.StopAll()
			d, err := ff.Feinmessung(t.Context(), quelle)
			if err != nil {
				t.Fatal(err)
			}
			j := Job{SessionID: "s", SourcePath: quelle, DurationMS: 20_000, Plan: Plan{VideoCodec: "copy", Height: 180},
				AudioIndex: -1, QuellCodec: "hevc", Details: d, Grenzen: []float64{0, 4, 8, 12, 16}}
			for _, i := range []int{2, 0} {
				pfad, err := tr.Segment(t.Context(), j, i)
				if err != nil {
					t.Fatal(err)
				}
				kopf, err := os.ReadFile(filepath.Join(filepath.Dir(pfad), "init.mp4"))
				if err != nil {
					t.Fatal(err)
				}
				rest, err := os.ReadFile(pfad)
				if err != nil {
					t.Fatal(err)
				}
				ganz := filepath.Join(t.TempDir(), "ganz.mp4")
				if err := os.WriteFile(ganz, append(kopf, rest...), 0o600); err != nil {
					t.Fatal(err)
				}
				// Das erste Paket ist das Schlüsselbild; Bilder, die davor
				// gezeigt werden, kommen danach.
				aus, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-read_intervals", "%+#1",
					"-show_entries", "packet=pts_time", "-of", "csv=p=0", ganz).Output()
				if err != nil {
					t.Fatal(err)
				}
				bild, err := strconv.ParseFloat(strings.Trim(strings.TrimSpace(string(aus)), ","), 64)
				if soll := j.Grenzen[i]; err != nil || math.Abs(bild-tsVersatz-soll) > 0.005 {
					t.Errorf("Segment %d: Schlüsselbild bei %.3f s, soll %.3f (%v)", i, bild-tsVersatz, soll, err)
				}
			}
		})
	}
}

// Beginnt eine Datei nicht bei null (MPG, WMV, TS), deckte das erste
// Segment acht Sekunden ab statt vier, und jedes weitere lag vier daneben.
func TestSegmenteLiegenBeiVerspaetetemAnfang(t *testing.T) {
	ff, quelle := sprungQuelle(t, "q.mpg", "-c:v", "mpeg2video", "-b:v", "1M", "-c:a", "ac3")
	tr, err := NewTranscoder(ff, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer tr.StopAll()
	d, err := ff.Feinmessung(t.Context(), quelle)
	if err != nil {
		t.Fatal(err)
	}
	if d.Start <= 0 {
		t.Fatalf("die Quelle beginnt bei %v — der Test prüft nichts", d.Start)
	}
	j := Job{SessionID: "s", SourcePath: quelle, DurationMS: 20_000, Plan: Plan{VideoCodec: "h264", Height: 180},
		AudioIndex: -1, QuellCodec: "mpeg2video", Details: d, TonCodec: "ac3"}
	var erster float64
	for i := range 5 {
		pfad, err := tr.Segment(t.Context(), j, i)
		if err != nil {
			t.Fatal(err)
		}
		bild, _ := segmentSpanne(t, pfad)
		if i == 0 {
			erster = bild[0]
		}
		if soll := erster + float64(i*SegmentSeconds); math.Abs(bild[0]-soll) > 0.1 || bild[1]-bild[0] > SegmentSeconds+0.1 {
			t.Errorf("Segment %d: %.2f bis %.2f s, soll ab %.2f", i, bild[0], bild[1], soll)
		}
	}
}

// Aufnahmen (.ts) beginnen nicht bei null und haben kein Verzeichnis der
// Schlüsselbilder. Ein Sprung im Browser zeigte die falsche Zeit, und der
// umgepackte Strom kam erst am nächsten Schlüsselbild — oder ohne Bild.
func TestBrowserSprungInAufnahme(t *testing.T) {
	for _, versatz := range []string{"0", "5000"} {
		ff, quelle := sprungQuelle(t, "q.ts", "-c:v", "libx264", "-preset", "veryfast", "-g", "120", "-keyint_min", "120",
			"-sc_threshold", "0", "-pix_fmt", "yuv420p", "-c:a", "ac3", "-output_ts_offset", versatz)
		for wunsch, soll := range map[float64]float64{3: 0, 9: 5, 12: 10, 19: 15} {
			start := ff.KeyframeBefore(t.Context(), quelle, wunsch)
			if math.Abs(start-soll) > 0.15 {
				t.Errorf("Versatz %s, Sprung auf %v: Schlüsselbild bei %.2f, soll %v", versatz, wunsch, start, soll)
				continue
			}
			strom, stop, err := ff.Remux(t.Context(), RemuxJob{SourcePath: quelle, StartSec: start,
				Plan: Plan{VideoCodec: "copy"}, AudioIndex: -1, Einbrennen: -1, OhneVerzeichnis: true})
			if err != nil {
				t.Fatal(err)
			}
			datei := filepath.Join(t.TempDir(), "aus.mp4")
			raus, err := os.Create(datei)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(raus, strom)
			_ = raus.Close()
			stop()
			aus, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-count_packets",
				"-show_entries", "stream=nb_read_packets", "-of", "csv=p=0", datei).Output()
			bilder, _ := strconv.Atoi(strings.Trim(strings.TrimSpace(string(aus)), ","))
			if rest := (20 - soll) * 24; math.Abs(float64(bilder)-rest) > 3 {
				t.Errorf("Versatz %s, Sprung auf %v: %d Bilder statt %v", versatz, wunsch, bilder, rest)
			}
		}
	}
}
