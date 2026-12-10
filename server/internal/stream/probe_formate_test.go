// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package stream

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// dashManifest: ein DASH-Manifest, das einen Film unter adresse holen will.
func dashManifest(adresse string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static" mediaPresentationDuration="PT10S"
     minBufferTime="PT1S" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011">
 <Period><AdaptationSet mimeType="video/mp4">
  <Representation id="1" bandwidth="1000" codecs="avc1.42c01e" width="320" height="240">
   <BaseURL>%s</BaseURL>
  </Representation>
 </AdaptationSet></Period>
</MPD>
`, adresse)
}

// Eine „Film (2005).mkv", in der ein DASH-Manifest steht, darf FFmpeg
// nicht als Abspielliste lesen: weder etwas aus dem Heimnetz holen noch
// eine fremde Datei des Rechners als Film ausgeben.
func TestProbeLehntDashInMkvAb(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ohne ffprobe nicht prüfbar")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ohne FFmpeg nicht prüfbar")
	}
	dir := t.TempDir()

	// Ein echter Film ausserhalb jeder Mediathek, den das Manifest per
	// file:// unterschieben will.
	fremd := filepath.Join(dir, "fremd.mp4")
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi",
		"-i", "testsrc=d=2:s=320x240", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", fremd).CombinedOutput(); err != nil {
		t.Skipf("Testdatei nicht erzeugbar: %v %s", err, out)
	}

	var abrufe atomic.Int32
	heimnetz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		abrufe.Add(1)
		http.ServeFile(w, r, fremd)
	}))
	defer heimnetz.Close()

	f := NewFFmpeg("ffmpeg", "ffprobe")
	for name, adresse := range map[string]string{
		"X (2005).mkv": heimnetz.URL + "/x.mp4",
		"Y (2006).mkv": "file://" + fremd,
	} {
		pfad := filepath.Join(dir, name)
		if err := os.WriteFile(pfad, []byte(dashManifest(adresse)), 0o644); err != nil {
			t.Fatal(err)
		}
		ctx, ab := context.WithTimeout(context.Background(), 60*time.Second)
		p, err := f.Probe(ctx, pfad)
		ab()
		if err == nil {
			t.Errorf("%s: Manifest als Film gemessen (%+v)", name, p)
		}
	}
	if n := abrufe.Load(); n > 0 {
		t.Errorf("ffprobe hat %d-mal im Heimnetz geholt", n)
	}

	// Gewöhnliche Dateien gehen weiterhin.
	echt := filepath.Join(dir, "Echt (2007).mkv")
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", fremd,
		"-c", "copy", "-y", echt).CombinedOutput(); err != nil {
		t.Fatalf("mkv nicht erzeugbar: %v %s", err, out)
	}
	p, err := f.Probe(context.Background(), echt)
	if err != nil || p.Container != "mkv" || p.VideoCodec != "h264" {
		t.Fatalf("echte MKV: %+v, %v", p, err)
	}
}
