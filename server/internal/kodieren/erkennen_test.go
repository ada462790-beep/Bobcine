// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"bobcine/internal/helferapi"
)

func TestGrundAus(t *testing.T) {
	faelle := []struct {
		text    string
		zeit    bool
		grund   string
		treiber string
	}{
		// FFmpeg 9 mit Video Codec SDK 13.1 auf einer GTX 1080 Ti (Treiber 580).
		{"[hevc_nvenc @ 0x1] Driver does not support the required nvenc API version. Required: 13.1 Found: 13.0\n" +
			"[hevc_nvenc @ 0x1] The minimum required Nvidia driver for nvenc is 610.00 or newer\n", false, helferapi.GrundTreiberAlt, "610.00"},
		{"[h264_nvenc @ 0x1] Driver does not support the required nvenc API version. Required: 12.2 Found: 12.0", false, helferapi.GrundTreiberAlt, ""},
		{"[hevc_nvenc @ 0x1] Cannot load nvcuda.dll", false, helferapi.GrundKeinTreiber, ""},
		{"[h264_amf @ 0x1] DLL amfrt64.dll failed to open", false, helferapi.GrundKeinTreiber, ""},
		{"[hevc_nvenc @ 0x1] OpenEncodeSessionEx failed: out of memory (10): (no details)", false, helferapi.GrundBesetzt, ""},
		{"[hevc_nvenc @ 0x1] No capable devices found", false, helferapi.GrundNichtFaehig, ""},
		{"", true, helferapi.GrundZeit, ""},
		{"[hevc_qsv @ 0x1] Error creating a MFX session: -9.", false, helferapi.GrundUnbekannt, ""},
	}
	for _, f := range faelle {
		g, tr := grundAus(f.text, f.zeit)
		if g != f.grund || tr != f.treiber {
			t.Errorf("grundAus(%q) = %s, %q; erwartet %s, %q", f.text, g, tr, f.grund, f.treiber)
		}
	}
}

func TestOhneFunktionierende(t *testing.T) {
	fehl := []helferapi.Fehlversuch{
		{Verfahren: "qsv", Geraet: "/dev/dri/renderD128", Grund: helferapi.GrundUnbekannt},
		{Verfahren: "nvenc", Geraet: "NVIDIA GeForce GTX 1080 Ti", Grund: helferapi.GrundTreiberAlt},
	}
	hw := []helferapi.Kodierer{{Verfahren: "vaapi", Geraet: "/dev/dri/renderD128", Codecs: []string{"hevc"}}}
	aus := ohneFunktionierende(fehl, hw)
	if len(aus) != 1 || aus[0].Verfahren != "nvenc" {
		t.Errorf("ohneFunktionierende: %+v", aus)
	}
}

// Ein FFmpeg, das wie das FFmpeg 9 auf einer GTX 1080 Ti antwortet:
// kennt hevc_nvenc, scheitert aber am Treiber; libx265 geht.
const falschesFFmpeg = `#!/bin/sh
for a in "$@"; do
  case "$a" in
    -encoders)
      echo " V....D libx265              libx265 H.265 / HEVC"
      echo " V....D libx264              libx264 H.264"
      echo " V....D hevc_nvenc           NVIDIA NVENC hevc encoder"
      echo " V....D h264_nvenc           NVIDIA NVENC H.264 encoder"
      echo " V....D hevc_amf             AMD AMF HEVC encoder"
      exit 0 ;;
    hevc_nvenc|h264_nvenc)
      echo "[$a @ 0x1] Driver does not support the required nvenc API version. Required: 13.1 Found: 13.0" >&2
      echo "[$a @ 0x1] The minimum required Nvidia driver for nvenc is 610.00 or newer" >&2
      exit 1 ;;
    hevc_amf)
      echo "[hevc_amf @ 0x1] DLL amfrt64.dll failed to open" >&2
      exit 1 ;;
    libx265|libx264)
      echo "frame=50"
      echo "progress=end"
      exit 0 ;;
  esac
done
exit 1
`

func TestErkennenGenauMeldetTreiber(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Shell-Skript als FFmpeg")
	}
	ffmpeg := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(ffmpeg, []byte(falschesFFmpeg), 0o755); err != nil {
		t.Fatal(err)
	}
	alt := kartenAbfrage
	defer func() { kartenAbfrage = alt }()
	// Nur eine NVIDIA-Karte im Rechner: dass AMF scheitert, ist kein Hinweis wert.
	kartenAbfrage = func(context.Context) []string { return []string{"NVIDIA GeForce GTX 1080 Ti"} }

	e, err := erkennenGenau(context.Background(), Werkzeuge{FFmpeg: ffmpeg}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Kodierer) != 1 || e.Kodierer[0].Verfahren != helferapi.VerfahrenSoftware {
		t.Errorf("Kodierer: %+v", e.Kodierer)
	}
	if len(e.Fehlversuche) != 1 {
		t.Fatalf("Fehlversuche: %+v", e.Fehlversuche)
	}
	f := e.Fehlversuche[0]
	if f.Verfahren != "nvenc" || f.Geraet != "NVIDIA GeForce GTX 1080 Ti" || f.Grund != helferapi.GrundTreiberAlt ||
		f.Treiber != "610.00" || !strings.Contains(f.Text, "610.00") {
		t.Errorf("Fehlversuch: %+v", f)
	}

	// Ohne Kartenliste (WMI gescheitert): lieber gar kein Hinweis.
	kartenAbfrage = func(context.Context) []string { return nil }
	if e, _ := erkennenGenau(context.Background(), Werkzeuge{FFmpeg: ffmpeg}, "windows"); len(e.Fehlversuche) != 0 {
		t.Errorf("ohne Karten: %+v", e.Fehlversuche)
	}
}
