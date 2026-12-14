// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

// Erkennen.
//
// Ob ein Videoteil kodieren kann, weiss man erst, wenn man es versucht:
// FFmpeg kennt hevc_nvenc auch ohne NVIDIA-Karte, Quick Sync braucht die
// richtige Laufzeit, AMF einen passenden Treiber. Darum wird jedes
// Verfahren mit genau den Optionen probiert, mit denen später ein Film
// läuft (bildArgumente) — was hier durchkommt, kommt auch beim Film durch.
// Das Tempo dabei zeigt, welches Verfahren das schnellste ist.

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"bobcine/internal/helferapi"
)

// Testbild und Zeitlimits fürs Probe-Kodieren. Variablen, damit die Tests
// auf dem kleinen Rechner mit einem kleineren Bild auskommen.
var (
	probeGroesse  = "1920x1080"
	probeSekunden = "2"
	// Hardware muss in dieser Zeit fertig werden (samt Laden des
	// Treibers), sonst gilt sie als kaputt.
	probeLimitHW = 12 * time.Second
	// Software darf abgebrochen werden: libx265 braucht für zwei Sekunden
	// 1080p auf einem schwachen Prozessor länger. Gezählt wird, was bis
	// dahin fertig war.
	probeLimitSW = 6 * time.Second
	// Alles zusammen.
	erkennenLimit = 40 * time.Second
)

// verfahrenFuer: die Hardware-Verfahren einer Plattform, in der
// Reihenfolge, in der sie probiert werden.
func verfahrenFuer(goos string) []string {
	switch goos {
	case "windows":
		return []string{helferapi.VerfahrenNVENC, helferapi.VerfahrenQSV, helferapi.VerfahrenAMF}
	case "linux":
		return []string{helferapi.VerfahrenNVENC, helferapi.VerfahrenVAAPI, helferapi.VerfahrenQSV}
	}
	return nil
}

func ffmpegVon(w Werkzeuge) string {
	if w.FFmpeg != "" {
		return w.FFmpeg
	}
	return "ffmpeg"
}

func ffprobeVon(w Werkzeuge) string {
	if w.FFprobe != "" {
		return w.FFprobe
	}
	return "ffprobe"
}

func erkennen(ctx context.Context, w Werkzeuge, goos string) ([]helferapi.Kodierer, error) {
	ctx, ab := context.WithTimeout(ctx, erkennenLimit)
	defer ab()
	ffmpeg := ffmpegVon(w)
	vorhanden, err := encoderListe(ctx, ffmpeg)
	if err != nil {
		return nil, err
	}

	var namen []string // Grafikkarten (nur Windows), einmal gefragt
	namenGeholt := false
	var hw []helferapi.Kodierer
	for _, v := range verfahrenFuer(goos) {
		if ctx.Err() != nil {
			break
		}
		geraet := ""
		if goos == "linux" && (v == helferapi.VerfahrenVAAPI || v == helferapi.VerfahrenQSV) {
			geraet = w.VAAPIGeraet
			if geraet == "" {
				geraet = renderKnoten()
			}
			if _, err := os.Stat(geraet); err != nil {
				continue // kein Gerät (im Container nicht durchgereicht?)
			}
		}
		k := helferapi.Kodierer{Verfahren: v, Geraet: geraet}
		for _, codec := range []string{helferapi.CodecHEVC, helferapi.CodecH264} {
			if !vorhanden[Encoder(v, codec)] {
				continue
			}
			tempo, ok := probe(ctx, ffmpeg, v, codec, geraet, goos, false)
			if !ok {
				continue
			}
			k.Codecs = append(k.Codecs, codec)
			if k.Tempo == 0 {
				k.Tempo = tempo // HEVC, wenn es ging, sonst H.264
			}
		}
		if len(k.Codecs) == 0 {
			continue
		}
		if k.Codecs[0] == helferapi.CodecHEVC {
			_, zehn := probe(ctx, ffmpeg, v, helferapi.CodecHEVC, geraet, goos, true)
			zehnBitSetzen(v, zehn)
		} else {
			zehnBitSetzen(v, false)
		}
		if geraet == "" {
			if v == helferapi.VerfahrenNVENC {
				k.Geraet = nvidiaName(ctx)
			}
			if k.Geraet == "" && goos == "windows" {
				if !namenGeholt {
					namen, namenGeholt = grafikkarten(ctx), true
				}
				k.Geraet = passenderName(namen, v)
			}
		}
		hw = append(hw, k)
	}
	sort.SliceStable(hw, func(i, j int) bool { return hw[i].Tempo > hw[j].Tempo })

	// Software zuletzt: immer dabei, wenn FFmpeg libx265/libx264 kennt.
	// Ein eigener Rest an Zeit, damit eine hängende Hardware sie nicht
	// verdrängt.
	swCtx, swAb := context.WithTimeout(context.WithoutCancel(ctx), 2*probeLimitSW+2*time.Second)
	defer swAb()
	sw := helferapi.Kodierer{Verfahren: helferapi.VerfahrenSoftware}
	for _, codec := range []string{helferapi.CodecHEVC, helferapi.CodecH264} {
		if !vorhanden[Encoder(helferapi.VerfahrenSoftware, codec)] {
			continue
		}
		sw.Codecs = append(sw.Codecs, codec)
		if sw.Tempo == 0 {
			if tempo, ok := probe(swCtx, ffmpeg, helferapi.VerfahrenSoftware, codec, "", goos, false); ok {
				sw.Tempo = tempo
			}
		}
	}
	alle := hw
	if len(sw.Codecs) > 0 {
		alle = append(alle, sw)
	}
	if len(alle) == 0 {
		return nil, ErrKeinKodierer
	}
	return alle, nil
}

// encoderListe: welche Kodierer dieses FFmpeg kennt („ffmpeg -encoders").
func encoderListe(ctx context.Context, ffmpeg string) (map[string]bool, error) {
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-nostdin", "-encoders")
	vorbereiten(cmd, false)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, z := range strings.Split(string(out), "\n") {
		f := strings.Fields(z)
		// „ V....D libx265  libx265 H.265 / HEVC"
		if len(f) >= 2 && len(f[0]) == 6 && f[0][0] == 'V' {
			m[f[1]] = true
		}
	}
	return m, nil
}

// ProbeArgumente: der Aufruf fürs Probe-Kodieren (Testbild ins Nichts),
// mit denselben Kodierer-Optionen wie beim Film.
func probeArgumente(verfahren, codec, geraet, goos string, zehn bool) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	a = append(a, geraetVorEingang(verfahren, geraet, goos)...)
	a = append(a, "-f", "lavfi", "-i", "testsrc2=size="+probeGroesse+":rate=25:duration="+probeSekunden)
	b := Bild{BitTiefe: 8}
	if zehn {
		b.BitTiefe = 10
	}
	a = append(a, bildArgumente(0, b, codec, verfahren, 0, goos, zehn)...)
	return append(a, "-progress", "pipe:1", "-nostats", "-f", "null", "-")
}

// probe kodiert das Testbild und misst das Tempo (Bilder je Sekunde).
func probe(ctx context.Context, ffmpeg, verfahren, codec, geraet, goos string, zehn bool) (float64, bool) {
	limit := probeLimitHW
	sw := verfahren == helferapi.VerfahrenSoftware
	if sw {
		limit = probeLimitSW
	}
	pctx, ab := context.WithTimeout(ctx, limit)
	defer ab()
	cmd := exec.CommandContext(pctx, ffmpeg, probeArgumente(verfahren, codec, geraet, goos, zehn)...)
	vorbereiten(cmd, false)
	var fehl bytes.Buffer
	cmd.Stderr = &fehl
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 0, false
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return 0, false
	}
	bilder := 0
	r := bufio.NewScanner(out)
	for r.Scan() {
		if k, w, ok := strings.Cut(r.Text(), "="); ok && k == "frame" {
			if n, err := strconv.Atoi(strings.TrimSpace(w)); err == nil {
				bilder = n
			}
		}
	}
	_, _ = io.Copy(io.Discard, out)
	err = cmd.Wait()
	dauer := time.Since(start).Seconds()
	if dauer <= 0 {
		dauer = 0.001
	}
	switch {
	case err == nil && bilder > 0:
		return float64(bilder) / dauer, true
	case sw && pctx.Err() == context.DeadlineExceeded && ctx.Err() == nil && bilder > 0:
		// Software war nur langsam, nicht kaputt.
		return float64(bilder) / dauer, true
	}
	return 0, false
}

// nvidiaName fragt nvidia-smi nach dem Namen der Karte (wenn es das gibt).
func nvidiaName(ctx context.Context) string {
	p, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return ""
	}
	ctx, ab := context.WithTimeout(ctx, 5*time.Second)
	defer ab()
	cmd := exec.CommandContext(ctx, p, "--query-gpu=name", "--format=csv,noheader")
	vorbereiten(cmd, false)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return ersteZeile(string(out))
}

// grafikkarten: die Namen aller Grafikkarten unter Windows (PowerShell,
// WMI). Langsam beim ersten Mal, darum mit Zeitlimit; ohne Ergebnis
// bleibt das Gerät eben ohne Namen.
func grafikkarten(ctx context.Context) []string {
	p, err := exec.LookPath("powershell.exe")
	if err != nil {
		return nil
	}
	ctx, ab := context.WithTimeout(ctx, 8*time.Second)
	defer ab()
	cmd := exec.CommandContext(ctx, p, "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance Win32_VideoController | ForEach-Object { $_.Name }")
	vorbereiten(cmd, false)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var namen []string
	for _, z := range strings.Split(string(out), "\n") {
		if z = strings.TrimSpace(z); z != "" {
			namen = append(namen, z)
		}
	}
	return namen
}

// passenderName: die Karte, die zum Verfahren gehört.
func passenderName(namen []string, verfahren string) string {
	var merkmale []string
	switch verfahren {
	case helferapi.VerfahrenNVENC:
		merkmale = []string{"nvidia"}
	case helferapi.VerfahrenQSV:
		merkmale = []string{"intel"}
	case helferapi.VerfahrenAMF:
		merkmale = []string{"amd", "radeon"}
	}
	for _, n := range namen {
		l := strings.ToLower(n)
		for _, m := range merkmale {
			if strings.Contains(l, m) {
				return n
			}
		}
	}
	return ""
}

func ersteZeile(s string) string {
	for _, z := range strings.Split(s, "\n") {
		if z = strings.TrimSpace(z); z != "" {
			return z
		}
	}
	return ""
}
