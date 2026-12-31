// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"bobcine/internal/store"
)

// Untertitel in HLS (Apple TV) nennen den Zeitstempel, mit dem die Segmente
// beginnen — sonst kämen sie gut zehn Sekunden zu früh. Alle anderen
// bekommen die Datei wie bisher.
func TestHLSUntertitelMitZeitkarte(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip("ohne " + b + " nicht prüfbar")
		}
	}
	h := newHarness(t)
	_, datei := h.film("Nordlicht", 1)
	f, _ := h.st.File(t.Context(), datei)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=160x120:rate=25:duration=9",
		"-f", "lavfi", "-i", "sine=duration=9", "-c:v", "libx264", "-g", "50", "-bf", "0", "-pix_fmt", "yuv420p", "-c:a", "ac3", f.Path).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v %s", err, out)
	}
	f.DurationMS = 9000
	if err := h.st.UpsertFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	srt := filepath.Join(filepath.Dir(f.Path), "Nordlicht.de.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:05,000 --> 00:00:06,000\nHallo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := h.st.SpurenSetzen(t.Context(), datei, []store.Track{{Index: 1, Kind: "audio", Codec: "ac3", Channels: 1},
		{Index: 1000, Kind: "subtitle", Codec: "subrip", Language: "de", Title: "Teil\n#EXT-X-ENDLIST\"", External: true, ExternalPath: srt}}, nil); err != nil {
		t.Fatal(err)
	}
	q := "?codecs=h264&containers=mp4,hls&audio=aac"
	holen := func(pfad string) string {
		t.Helper()
		resp, raw := h.do("GET", pfad, "", h.tok)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d %s", pfad, resp.StatusCode, raw)
		}
		return string(raw)
	}
	zeile := func(text, beginn string) string {
		t.Helper()
		for _, z := range strings.Split(text, "\n") {
			if strings.HasPrefix(z, beginn) {
				return z
			}
		}
		t.Fatalf("keine Zeile %q in %s", beginn, text)
		return ""
	}
	master := holen("/api/v1/stream/" + datei + "/hls/master.m3u8" + q)
	if strings.Contains(master, "\n#EXT-X-ENDLIST") {
		t.Fatalf("der Titel einer Spur fängt eine neue Zeile an: %s", master)
	}
	spur := regexp.MustCompile(`URI="([^"]*)"`).FindStringSubmatch(zeile(master, "#EXT-X-MEDIA:TYPE=SUBTITLES"))[1]
	vtt := holen(zeile(holen(spur), "/api/"))
	m := regexp.MustCompile(`^WEBVTT\nX-TIMESTAMP-MAP=MPEGTS:(\d+),LOCAL:00:00:00\.000\n`).FindStringSubmatch(vtt)
	if m == nil || !strings.Contains(vtt, "Hallo") {
		t.Fatalf("ohne Zeitkarte: %q", vtt)
	}
	karte, _ := strconv.ParseFloat(m[1], 64)

	// Der erste Zeitstempel des ersten Segments ist die Sekunde null.
	media := zeile(master, "/api/")
	seg := holen(media[:strings.LastIndex(media, "/")+1] + "seg00000.ts")
	pfad := filepath.Join(t.TempDir(), "s.ts")
	if err := os.WriteFile(pfad, []byte(seg), 0o600); err != nil {
		t.Fatal(err)
	}
	aus, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=start_time",
		"-of", "csv=p=0", pfad).Output()
	if err != nil {
		t.Fatal(err)
	}
	start, _ := strconv.ParseFloat(strings.TrimSpace(strings.Split(string(aus), "\n")[0]), 64)
	if d := start - karte/90_000; d < -0.05 || d > 0.05 {
		t.Fatalf("Segmente beginnen bei %.3f s, die Untertitel rechnen mit %.3f s", start, karte/90_000)
	}

	if ohne := holen("/api/v1/stream/" + datei + "/subtitles/1000.vtt"); strings.Contains(ohne, "TIMESTAMP") || !strings.HasPrefix(ohne, "WEBVTT") {
		t.Fatalf("ausserhalb von HLS unverändert: %q", ohne)
	}
}
