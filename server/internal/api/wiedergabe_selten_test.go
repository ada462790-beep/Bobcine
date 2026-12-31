// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"bobcine/internal/stream"
)

// H.264 in 10 Bit heisst in der Mediathek „h264" wie jedes andere, spielt
// aber kaum ein Gerät: nicht „direkt" sagen. mpv (Windows) kann es.
func TestPlanH264ZehnBit(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ohne FFmpeg nicht prüfbar")
	}
	h := newHarness(t)
	for name, soll := range map[string]map[string]bool{
		"yuv420p":     {"h264,hevc": true, "h264,mpeg4": true},
		"yuv420p10le": {"h264,hevc": false, "h264,mpeg4": true},
	} {
		_, datei := h.film(name, 1)
		f, _ := h.st.File(t.Context(), datei)
		if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=160x120:rate=25:duration=1",
			"-c:v", "libx264", "-pix_fmt", name, f.Path).CombinedOutput(); err != nil {
			t.Skipf("ffmpeg: %v %s", err, out)
		}
		for codecs, direkt := range soll {
			q := "?containers=mkv,hls&codecs=" + codecs
			_, raw := h.do("GET", "/api/v1/stream/"+datei+"/plan"+q, "", h.tok)
			var a struct{ Plan stream.Plan }
			if err := json.Unmarshal(raw, &a); err != nil || a.Plan.Direct != direkt {
				t.Errorf("%s für %s: %s", name, codecs, raw)
			}
			if resp, raw := h.do("GET", "/api/v1/stream/"+datei+q, "", h.tok); (resp.Header.Get("Content-Type") == "video/x-matroska") != direkt {
				t.Errorf("%s für %s: Strom %d %.200s", name, codecs, resp.StatusCode, raw)
			}
			// Dasselbe beim Herunterladen: Ohne Server gibt es kein Umwandeln.
			_, raw = h.do("GET", "/api/v1/items/"+f.ItemID+"/download/info?containers=mkv&codecs="+codecs, "", h.tok)
			if !strings.Contains(string(raw), `"spielbar":`+strconv.FormatBool(direkt)) {
				t.Errorf("%s für %s: Download %s", name, codecs, raw)
			}
		}
	}
}

// Nach einem Absturz liegen vorbereitete Downloads herum, zu denen es
// keinen Auftrag mehr gibt: Sie gehen beim Start weg, nicht erst, wenn
// wieder jemand etwas herunterlädt.
func TestVorbereiteteDownloadsBeimStartWeg(t *testing.T) {
	daten := t.TempDir()
	rest := filepath.Join(daten, "downloads-vorbereitet", "abc.mp4")
	if err := os.MkdirAll(filepath.Dir(rest), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rest, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	New(h.st, nil, stream.NewFFmpeg("", ""), nil, stream.NewLive(), nil, daten, h.api.log, "test")
	if _, err := os.Stat(rest); !os.IsNotExist(err) {
		t.Fatalf("der Rest liegt noch da: %v", err)
	}
}
