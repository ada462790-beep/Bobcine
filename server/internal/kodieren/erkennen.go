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
	"regexp"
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
	e, err := erkennenGenau(ctx, w, goos)
	return e.Kodierer, err
}

func erkennenGenau(ctx context.Context, w Werkzeuge, goos string) (Ergebnis, error) {
	ctx, ab := context.WithTimeout(ctx, erkennenLimit)
	defer ab()
	ffmpeg := ffmpegVon(w)
	vorhanden, err := encoderListe(ctx, ffmpeg)
	if err != nil {
		return Ergebnis{}, err
	}

	var namen []string // Grafikkarten (nur Windows), einmal gefragt
	namenGeholt := false
	kartenNamen := func() []string {
		if !namenGeholt {
			namen, namenGeholt = kartenAbfrage(ctx), true
		}
		return namen
	}
	var hw []helferapi.Kodierer
	var fehl []helferapi.Fehlversuch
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
		var erster *probeErgebnis // der erste Fehlschlag, für den Grund
		probiert := false
		for _, codec := range []string{helferapi.CodecHEVC, helferapi.CodecH264} {
			if !vorhanden[Encoder(v, codec)] {
				continue
			}
			probiert = true
			p := probe(ctx, ffmpeg, v, codec, geraet, goos, false)
			if !p.ok {
				if erster == nil {
					erster = &p
				}
				continue
			}
			k.Codecs = append(k.Codecs, codec)
			if k.Tempo == 0 {
				k.Tempo = p.tempo // HEVC, wenn es ging, sonst H.264
			}
		}
		if len(k.Codecs) == 0 {
			// Nur melden, wenn die Karte wirklich da ist — sonst stünde
			// auf jedem NVIDIA-PC „AMF geht nicht".
			if karte, da := karteDa(ctx, v, geraet, goos, kartenNamen); da && ctx.Err() == nil {
				f := helferapi.Fehlversuch{Verfahren: v, Geraet: karte, Grund: helferapi.GrundFFmpeg}
				if probiert && erster != nil {
					f.Grund, f.Treiber = grundAus(erster.fehler, erster.zeitAus)
					f.Text = Bereinigen(letzteZeilenText(erster.fehler, 3))
				}
				fehl = append(fehl, f)
			}
			continue
		}
		if k.Codecs[0] == helferapi.CodecHEVC {
			zehn := probe(ctx, ffmpeg, v, helferapi.CodecHEVC, geraet, goos, true).ok
			zehnBitSetzen(v, zehn)
		} else {
			zehnBitSetzen(v, false)
		}
		if geraet == "" {
			if v == helferapi.VerfahrenNVENC {
				k.Geraet = nvidiaName(ctx)
			}
			if k.Geraet == "" && goos == "windows" {
				k.Geraet = passenderName(kartenNamen(), v)
			}
		}
		hw = append(hw, k)
	}
	sort.SliceStable(hw, func(i, j int) bool { return hw[i].Tempo > hw[j].Tempo })
	fehl = ohneFunktionierende(fehl, hw)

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
			if p := probe(swCtx, ffmpeg, helferapi.VerfahrenSoftware, codec, "", goos, false); p.ok {
				sw.Tempo = p.tempo
			}
		}
	}
	alle := hw
	if len(sw.Codecs) > 0 {
		alle = append(alle, sw)
	}
	if len(alle) == 0 {
		return Ergebnis{Fehlversuche: fehl}, ErrKeinKodierer
	}
	return Ergebnis{Kodierer: alle, Fehlversuche: fehl}, nil
}

// karteDa: ob zu einem Verfahren eine Karte im Rechner steckt, und ihr
// Name (wenn bekannt). Unter Windows fragt es WMI (ohne Antwort: nein —
// lieber kein Hinweis als ein falscher), unter Linux nvidia-smi bzw. das
// Gerät, das schon da sein musste.
func karteDa(ctx context.Context, verfahren, geraet, goos string, namen func() []string) (string, bool) {
	switch goos {
	case "windows":
		n := passenderName(namen(), verfahren)
		return n, n != ""
	case "linux":
		switch verfahren {
		case helferapi.VerfahrenNVENC:
			if n := nvidiaName(ctx); n != "" {
				return n, true
			}
			if _, err := os.Stat("/dev/nvidiactl"); err == nil {
				return "", true
			}
			return "", false
		case helferapi.VerfahrenVAAPI, helferapi.VerfahrenQSV:
			return geraet, geraet != ""
		}
	}
	return "", false
}

// ohneFunktionierende: Fehlversuche für eine Karte weglassen, die mit
// einem anderen Verfahren kodiert (Intel unter Linux: geht VAAPI, ist ein
// gescheitertes QSV kein Problem).
func ohneFunktionierende(fehl []helferapi.Fehlversuch, hw []helferapi.Kodierer) []helferapi.Fehlversuch {
	var aus []helferapi.Fehlversuch
	for _, f := range fehl {
		geht := false
		for _, k := range hw {
			if f.Geraet != "" && k.Geraet == f.Geraet {
				geht = true
				break
			}
		}
		if !geht {
			aus = append(aus, f)
		}
	}
	return aus
}

// Muster in der Fehlerausgabe von FFmpeg (nvenc.c, amfenc.c, qsv.c,
// hwcontext_*.c).
var (
	treiberMuster = regexp.MustCompile(`(?i)minimum required nvidia driver for nvenc is ([0-9]+(?:\.[0-9]+)*)`)
	grundMuster   = []struct {
		grund  string
		muster *regexp.Regexp
	}{
		{helferapi.GrundTreiberAlt, regexp.MustCompile(`(?i)driver does not support the required nvenc api version|nvenc api version .* not supported|update (?:your |the )?(?:nvidia |graphics )?driver|driver (?:version )?is too old|amf runtime version .* (?:too old|not supported)`)},
		{helferapi.GrundKeinTreiber, regexp.MustCompile(`(?i)cannot load (?:nvcuda|libcuda|nvencodeapi|libnvidia-encode)|amfrt(?:64)?\.dll|libamfrt|failed to load amf|could not dynamically load cuda|cuinit\(0\) failed|no device available for decoder|failed to initialise vaapi connection|libmfx|libvpl.*(?:not found|failed to load)`)},
		{helferapi.GrundBesetzt, regexp.MustCompile(`(?i)openencodesessionex failed: (?:out of memory|incompatible client key)|too many concurrent sessions|encoder (?:is )?busy`)},
		{helferapi.GrundNichtFaehig, regexp.MustCompile(`(?i)no (?:nvenc )?capable devices found|no capable device|does not support|unsupported (?:codec|profile|pixel format|device)|codec not supported|no supported .*profile`)},
	}
)

// grundAus ordnet die Fehlerausgabe eines Probe-Kodierens einem Grund zu;
// treiber ist die Mindestfassung, wenn FFmpeg sie nennt.
func grundAus(fehler string, zeitAus bool) (grund, treiber string) {
	if m := treiberMuster.FindStringSubmatch(fehler); m != nil {
		return helferapi.GrundTreiberAlt, m[1]
	}
	for _, g := range grundMuster {
		if g.muster.MatchString(fehler) {
			return g.grund, ""
		}
	}
	if zeitAus {
		return helferapi.GrundZeit, ""
	}
	return helferapi.GrundUnbekannt, ""
}

// letzteZeilenText: die letzten n nicht leeren Zeilen.
func letzteZeilenText(s string, n int) string {
	var z []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			z = append(z, l)
		}
	}
	if len(z) > n {
		z = z[len(z)-n:]
	}
	return strings.Join(z, "\n")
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

// probeErgebnis: wie ein Probe-Kodieren ausging.
type probeErgebnis struct {
	tempo   float64 // Bilder je Sekunde
	ok      bool
	fehler  string // Fehlerausgabe von FFmpeg (bei !ok)
	zeitAus bool   // abgebrochen, weil es zu lange dauerte
}

// probe kodiert das Testbild und misst das Tempo (Bilder je Sekunde).
func probe(ctx context.Context, ffmpeg, verfahren, codec, geraet, goos string, zehn bool) probeErgebnis {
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
		return probeErgebnis{fehler: err.Error()}
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return probeErgebnis{fehler: err.Error()}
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
	zeitAus := pctx.Err() == context.DeadlineExceeded && ctx.Err() == nil
	switch {
	case err == nil && bilder > 0:
		return probeErgebnis{tempo: float64(bilder) / dauer, ok: true}
	case sw && zeitAus && bilder > 0:
		// Software war nur langsam, nicht kaputt.
		return probeErgebnis{tempo: float64(bilder) / dauer, ok: true}
	}
	text := fehl.String()
	if text == "" && err != nil {
		text = err.Error()
	}
	return probeErgebnis{fehler: text, zeitAus: zeitAus}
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

// kartenAbfrage: in Tests ersetzt.
var kartenAbfrage = grafikkarten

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
