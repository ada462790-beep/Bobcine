// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package formate

import (
	"os/exec"
	"strings"
	"testing"
)

func TestFremd(t *testing.T) {
	for name, fremd := range map[string]bool{
		"matroska,webm":           false,
		"mov,mp4,m4a,3gp,3g2,mj2": false,
		"mpegts":                  false,
		"mpeg":                    false,
		"asf":                     false,
		"dash":                    true,
		"hls":                     true,
		"concat":                  true,
		"image2":                  true,
		"webm_dash_manifest":      true,
		"tty":                     true, // Text als „Video" — spielt Bobcine nicht ab
		"":                        false,
		"matroska,webm,irgendwas": false,
		"hls,applehttp":           true,
	} {
		if got := Fremd(name); got != fremd {
			t.Errorf("Fremd(%q) = %v, wollte %v", name, got, fremd)
		}
	}
}

func TestUntertitelDatei(t *testing.T) {
	for pfad, format := range map[string]string{
		"Film.de.ass": "ass", "Film.SSA": "ass", "Film.srt": "srt", "Film.vtt": "webvtt", "Film.sub": "",
	} {
		a := UntertitelDatei(pfad)
		got := ""
		for i := 0; i+1 < len(a); i++ {
			if a[i] == "-f" {
				got = a[i+1]
			}
		}
		if got != format {
			t.Errorf("%s: -f %q, wollte %q", pfad, got, format)
		}
		if len(a) < 2 || a[len(a)-2] != "-format_whitelist" || a[len(a)-1] != Untertitel {
			t.Errorf("%s: ohne Sperre: %v", pfad, a)
		}
	}
}

func TestMit(t *testing.T) {
	a := Mit("concat")
	if a[0] != "-format_whitelist" || !strings.HasPrefix(a[1], "concat,") || !strings.HasSuffix(a[1], Medien) {
		t.Fatalf("Mit: %v", a)
	}
}

// Jeder Name in den Listen muss ein Leser sein, den FFmpeg kennt — ein
// Tippfehler liesse sonst eine ganze Art von Dateien als defekt dastehen.
func TestNamenKenntFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ohne FFmpeg nicht prüfbar")
	}
	out, err := exec.Command("ffmpeg", "-hide_banner", "-demuxers").Output()
	if err != nil {
		t.Skipf("ffmpeg -demuxers: %v", err)
	}
	bekannt := map[string]bool{}
	for _, z := range strings.Split(string(out), "\n") {
		f := strings.Fields(z)
		if len(f) >= 2 && strings.HasPrefix(f[0], "D") {
			for _, n := range strings.Split(f[1], ",") {
				bekannt[n] = true
			}
		}
	}
	for _, n := range strings.Split(Medien+","+Untertitel, ",") {
		if !bekannt[n] {
			t.Errorf("FFmpeg kennt keinen Leser %q", n)
		}
	}
}
