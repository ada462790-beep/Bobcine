// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

// Der FFmpeg-Aufruf.
//
// Jedes Verfahren hat seine eigene Art, Qualität anzugeben: libx265 und
// libx264 einen CRF-Wert, NVENC einen CQ-Wert im VBR-Modus, Quick Sync
// „global_quality" (ICQ), AMF feste Quantisierer, VAAPI einen QP. Die
// Werte unten sind so gewählt, dass die Vorgabe (Qualitaet 0) bei alten
// Filmen aussieht wie das Original — deren Bild ist meist so weich und
// verrauscht, dass mehr nur Platz kostet. Die Stufen 1..5 verschieben
// alle Werte gleich: 1 deutlich kleiner, 5 deutlich besser.
//
// Die Filter (Zeilensprung, Pixelformat) laufen immer im Prozessor, auch
// bei Hardware: Das ist auf allen Plattformen gleich und für ein
// SD-Bild aus DivX- und DVD-Zeiten schnell genug. Nur das fertige Bild
// geht zum Videoteil (bei VAAPI und Quick Sync unter Linux mit hwupload).

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"bobcine/internal/formate"
	"bobcine/internal/helferapi"
	"bobcine/internal/umpacken"
)

// plattform ist runtime.GOOS — als eigene Funktion, damit die Tests die
// Aufrufe der anderen Plattformen prüfen können.
func plattform() string { return runtime.GOOS }

// Grundwerte der Qualität (Vorgabe, Stufe 3) je Verfahren.
const (
	crfX265     = 22
	crfX264     = 20
	cqNVENC     = 24
	qualQSV     = 24
	qpAMFI      = 22
	qpAMFP      = 24
	qpAMFB      = 26
	qpVAAPI     = 24
	vorgabeGOP  = "250" // Schlüsselbild etwa alle 10 s, wie bei x264/x265
	presetX26x  = "medium"
	presetNVENC = "p5"
	presetQSV   = "medium"
)

// Versatz: wie weit eine Qualitätsstufe vom Grundwert abweicht. Kleinere
// Werte heissen bei allen Verfahren besseres Bild (und grössere Datei).
func Versatz(qualitaet int) int {
	switch qualitaet {
	case 1:
		return 4
	case 2:
		return 2
	case 4:
		return -2
	case 5:
		return -4
	}
	return 0 // 0 (Vorgabe), 3 und Unsinniges
}

// Encoder: der Name des FFmpeg-Kodierers für Verfahren und Codec.
func Encoder(verfahren, codec string) string {
	if codec != helferapi.CodecH264 {
		codec = helferapi.CodecHEVC
	}
	if verfahren == "" || verfahren == helferapi.VerfahrenSoftware {
		if codec == helferapi.CodecH264 {
			return "libx264"
		}
		return "libx265"
	}
	return codec + "_" + verfahren
}

// 10 Bit beim Erkennen: Nicht jeder Videoteil schreibt HEVC mit 10 Bit
// (NVIDIA erst ab Pascal, Intel ab Kaby Lake, AMD ab Vega/RDNA). Erkennen
// probiert es aus und merkt es sich hier; Argumente fragt nach. Das steht
// nicht in helferapi.Kodierer, weil der Server es nicht wissen muss: Der
// Helfer entscheidet selbst, ob er 8 oder 10 Bit schreibt.
var (
	zehnBitMu   sync.Mutex
	zehnBitGeht = map[string]bool{}
)

// ZehnBit sagt, ob das Verfahren HEVC mit 10 Bit schreiben kann —
// Software immer, Hardware nur, wenn es beim Erkennen geklappt hat.
func ZehnBit(verfahren string) bool {
	if verfahren == "" || verfahren == helferapi.VerfahrenSoftware {
		return true
	}
	zehnBitMu.Lock()
	defer zehnBitMu.Unlock()
	return zehnBitGeht[verfahren]
}

func zehnBitSetzen(verfahren string, geht bool) {
	zehnBitMu.Lock()
	zehnBitGeht[verfahren] = geht
	zehnBitMu.Unlock()
}

// zehnBitAusgabe: Schreibt der Aufruf 10 Bit? Nur HEVC. HDR immer (sonst
// wäre es kein HDR mehr; scheitert die Hardware daran, rechnet der
// Aufrufer in Software). Eine 10-Bit-Quelle ohne HDR nur, wenn das
// Verfahren es kann — sonst lieber 8 Bit als gar nicht.
func zehnBitAusgabe(b Bild, codec, verfahren string) bool {
	if codec == helferapi.CodecH264 {
		// H.264 mit 10 Bit spielt fast kein Gerät in Hardware ab.
		return false
	}
	if b.HDR {
		return true
	}
	return b.BitTiefe >= 10 && ZehnBit(verfahren)
}

// Render-Knoten unter Linux.
func renderKnoten() string {
	treffer, _ := filepath.Glob("/dev/dri/renderD*")
	sort.Strings(treffer)
	if len(treffer) > 0 {
		return treffer[0]
	}
	return "/dev/dri/renderD128"
}

// geraetVorEingang: was VAAPI und Quick Sync (Linux) vor „-i" brauchen.
func geraetVorEingang(verfahren, geraet, goos string) []string {
	switch {
	case verfahren == helferapi.VerfahrenVAAPI:
		return []string{"-vaapi_device", geraet}
	case verfahren == helferapi.VerfahrenQSV && goos == "linux":
		// Wie stream/hardware.go: Quick Sync über das VAAPI-Gerät, das
		// Bild wird dort hochgeladen und für QSV abgebildet.
		return []string{"-init_hw_device", "vaapi=va:" + geraet, "-init_hw_device", "qsv=qs@va",
			"-filter_hw_device", "va"}
	}
	return nil
}

// geraetVon: Render-Knoten aus dem Kodierer (unter Linux steht er dort),
// sonst der erste, den es gibt.
func geraetVon(k helferapi.Kodierer) string {
	if strings.HasPrefix(k.Geraet, "/dev/") {
		return k.Geraet
	}
	return renderKnoten()
}

// tonemapKette rechnet HDR für ein SDR-Ziel um (nur bei H.264 als Ziel —
// HEVC behält HDR). Dieselbe Kette wie stream.TonemapKette mit zscale.
func tonemapKette(hlg bool) string {
	eingang := "zscale=t=linear:npl=100"
	if hlg {
		eingang = "zscale=tin=arib-std-b67:t=linear:npl=100"
	}
	return eingang + ",format=gbrpf32le,zscale=p=bt709," +
		"tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv,format=yuv420p"
}

// bekannt: Farbangabe, die sich weitergeben lässt.
func bekannt(s string) bool {
	return s != "" && s != "unknown" && s != "reserved" && s != "unspecified"
}

// farbWerte: Namen, die der Filter setparams kennt (dieselben, die ffprobe
// meldet). Was nicht darin steht, wird nicht weitergegeben — ein
// unbekannter Name liesse FFmpeg abbrechen.
var farbWerte = map[string]map[string]bool{
	"color_primaries": {"bt709": true, "bt470m": true, "bt470bg": true, "smpte170m": true, "smpte240m": true,
		"film": true, "bt2020": true, "smpte428": true, "smpte431": true, "smpte432": true, "jedec-p22": true, "ebu3213": true},
	"color_trc": {"bt709": true, "bt470m": true, "bt470bg": true, "smpte170m": true, "smpte240m": true,
		"linear": true, "log100": true, "log316": true, "iec61966-2-4": true, "bt1361e": true, "iec61966-2-1": true,
		"bt2020-10": true, "bt2020-12": true, "smpte2084": true, "smpte428": true, "arib-std-b67": true},
	"colorspace": {"rgb": true, "bt709": true, "fcc": true, "bt470bg": true, "smpte170m": true, "smpte240m": true,
		"ycgco": true, "bt2020nc": true, "bt2020c": true, "smpte2085": true, "chroma-derived-nc": true,
		"chroma-derived-c": true, "ictcp": true},
	"range": {"tv": true, "pc": true},
}

// farbParams: die Farbangaben als Filter an die Bilder hängen. Seit
// FFmpeg 7 nimmt der Kodierer sie aus den Bildern, nicht mehr allein aus
// -color_primaries & Co. — ohne den Filter ginge HDR (PQ/HLG, BT.2020)
// dort verloren, wo die Bilder selbst keine Angaben tragen.
func farbParams(b Bild, tonemap bool) string {
	werte := [][2]string{{"color_primaries", b.Primaries}, {"color_trc", b.Transfer},
		{"colorspace", b.Matrix}, {"range", b.Bereich}}
	if tonemap {
		werte = [][2]string{{"color_primaries", "bt709"}, {"color_trc", "bt709"}, {"colorspace", "bt709"}}
	}
	var teile []string
	for _, w := range werte {
		if bekannt(w[1]) && farbWerte[w[0]][w[1]] {
			teile = append(teile, w[0]+"="+w[1])
		}
	}
	if len(teile) == 0 {
		return ""
	}
	return "setparams=" + strings.Join(teile, ":")
}

// bildArgumente: Filter und Kodierer-Optionen für die Bildspur an der
// Ausgabestelle i. zehn sagt, ob 10 Bit geschrieben wird.
func bildArgumente(i int, b Bild, codec, verfahren string, qualitaet int, goos string, zehn bool) []string {
	if verfahren == "" {
		verfahren = helferapi.VerfahrenSoftware
	}
	if codec != helferapi.CodecH264 {
		codec = helferapi.CodecHEVC
	}
	s := strconv.Itoa(i)
	v := Versatz(qualitaet)
	tonemap := b.HDR && codec == helferapi.CodecH264

	var k []string
	if b.Zeilensprung {
		// bwdif: besser als yadif, ein Bild je Vollbild (send_frame) wie
		// das Original; „interlaced" lässt als progressiv markierte Bilder
		// in gemischtem Material (Film auf DVD) unberührt.
		k = append(k, "bwdif=mode=send_frame:parity=auto:deint=interlaced")
	}
	if tonemap {
		k = append(k, tonemapKette(b.HLG()))
	}
	acht, zehnFmt := "yuv420p", "yuv420p10le"
	switch verfahren {
	case helferapi.VerfahrenVAAPI, helferapi.VerfahrenQSV, helferapi.VerfahrenAMF:
		acht, zehnFmt = "nv12", "p010le"
	case helferapi.VerfahrenNVENC:
		zehnFmt = "p010le"
	}
	pf := acht
	if zehn {
		pf = zehnFmt
	}
	if p := farbParams(b, tonemap); p != "" {
		k = append(k, p)
	}
	k = append(k, "format="+pf)
	switch {
	case verfahren == helferapi.VerfahrenVAAPI:
		k = append(k, "hwupload")
	case verfahren == helferapi.VerfahrenQSV && goos == "linux":
		k = append(k, "hwupload", "hwmap=derive_device=qsv", "format=qsv")
	}

	a := []string{"-filter:" + s, strings.Join(k, ","), "-c:" + s, Encoder(verfahren, codec)}
	profil := ""
	switch verfahren {
	case helferapi.VerfahrenSoftware:
		if codec == helferapi.CodecHEVC {
			a = append(a, "-crf:"+s, strconv.Itoa(crfX265+v), "-preset:"+s, presetX26x)
			// x265 schreibt sonst Zeilen ins Protokoll, unabhängig von
			// -loglevel.
			x := []string{"log-level=error"}
			if b.HDR {
				x = append(x, "repeat-headers=1")
				if !b.HLG() {
					x = append(x, "hdr10=1")
				}
				if b.MasterDisplay != "" {
					x = append(x, "master-display="+b.MasterDisplay)
				}
				if b.MaxCLL != "" {
					x = append(x, "max-cll="+b.MaxCLL)
				}
			}
			a = append(a, "-x265-params:"+s, strings.Join(x, ":"))
		} else {
			a = append(a, "-crf:"+s, strconv.Itoa(crfX264+v), "-preset:"+s, presetX26x)
		}
	case helferapi.VerfahrenNVENC:
		a = append(a, "-preset:"+s, presetNVENC, "-tune:"+s, "hq", "-rc:"+s, "vbr",
			"-cq:"+s, strconv.Itoa(cqNVENC+v), "-b:"+s, "0", "-g:"+s, vorgabeGOP)
		profil = "main"
		if codec == helferapi.CodecH264 {
			profil = "high"
		}
	case helferapi.VerfahrenQSV:
		a = append(a, "-preset:"+s, presetQSV, "-global_quality:"+s, strconv.Itoa(qualQSV+v), "-g:"+s, vorgabeGOP)
		profil = "main"
		if codec == helferapi.CodecH264 {
			profil = "high"
		}
	case helferapi.VerfahrenAMF:
		a = append(a, "-quality:"+s, "quality", "-rc:"+s, "cqp",
			"-qp_i:"+s, strconv.Itoa(qpAMFI+v), "-qp_p:"+s, strconv.Itoa(qpAMFP+v))
		if codec == helferapi.CodecH264 {
			a = append(a, "-qp_b:"+s, strconv.Itoa(qpAMFB+v))
		}
		a = append(a, "-g:"+s, vorgabeGOP)
	case helferapi.VerfahrenVAAPI:
		a = append(a, "-rc_mode:"+s, "CQP", "-qp:"+s, strconv.Itoa(qpVAAPI+v))
	}
	if zehn {
		profil = "main10"
	}
	if profil != "" {
		a = append(a, "-profile:"+s, profil)
	}

	// Farbangaben ausdrücklich: Nach dem Tonemapping ist es BT.709, sonst
	// das, was die Quelle sagt (bei HDR unverzichtbar).
	if tonemap {
		a = append(a, "-color_primaries:"+s, "bt709", "-color_trc:"+s, "bt709", "-colorspace:"+s, "bt709")
	} else {
		if bekannt(b.Primaries) {
			a = append(a, "-color_primaries:"+s, b.Primaries)
		}
		if bekannt(b.Transfer) {
			a = append(a, "-color_trc:"+s, b.Transfer)
		}
		if bekannt(b.Matrix) {
			a = append(a, "-colorspace:"+s, b.Matrix)
		}
	}
	if bekannt(b.Bereich) && !tonemap {
		a = append(a, "-color_range:"+s, b.Bereich)
	}
	return a
}

// veralteteTags: Spur-Angaben, die mkvmerge und andere Programme in die
// Bildspur schreiben und die nach dem Neu-Kodieren falsch wären
// (Datenrate, Grösse, Bildzahl). Matroska schreibt DURATION selbst neu.
var veralteteTags = []string{
	"BPS", "NUMBER_OF_BYTES", "NUMBER_OF_FRAMES", "DURATION",
	"_STATISTICS_TAGS", "_STATISTICS_WRITING_APP", "_STATISTICS_WRITING_DATE_UTC",
	"ENCODER", "ENCODER_SETTINGS",
}

func argumente(e Einstellung, goos string) []string {
	verfahren := e.Kodierer.Verfahren
	if verfahren == "" {
		verfahren = helferapi.VerfahrenSoftware
	}
	codec := e.Codec
	if codec != helferapi.CodecH264 {
		codec = helferapi.CodecHEVC
	}
	a := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		// Alte AVI (XviD mit „packed bitstream", kaputter Index) und MPG
		// haben oft Pakete ohne Zeitstempel; Matroska verlangt welche.
		"-fflags", "+genpts"}
	a = append(a, formate.Sperre()...)
	a = append(a, umpacken.Suchweite(e.Quelle)...)
	a = append(a, geraetVorEingang(verfahren, geraetVon(e.Kodierer), goos)...)
	a = append(a, e.Eingang...)
	a = append(a, "-i", e.Quelle)
	for _, s := range e.Spuren {
		a = append(a, "-map", fmt.Sprintf("0:%d", s.Index))
	}
	// Titel, Jahr, Sprache je Spur, Standard- und Zwangsmarken bleiben.
	a = append(a, "-map_metadata", "0", "-map_chapters", "0", "-c", "copy")
	zehn := zehnBitAusgabe(e.Bild, codec, verfahren)
	for i, s := range e.Spuren {
		switch {
		case s.Art == "video":
			a = append(a, bildArgumente(i, e.Bild, codec, verfahren, e.Qualitaet, goos, zehn)...)
			for _, t := range veralteteTags {
				// Leerer Wert löscht die Angabe; auch die Fassung mit
				// Sprachzusatz, wie mkvmerge sie schreibt.
				a = append(a, fmt.Sprintf("-metadata:s:%d", i), t+"=", fmt.Sprintf("-metadata:s:%d", i), t+"-eng=")
			}
		case s.Neu != "":
			a = append(a, fmt.Sprintf("-c:%d", i), s.Neu)
		}
	}
	a = append(a, "-max_muxing_queue_size", "8192",
		"-progress", "pipe:1", "-nostats",
		"-f", "matroska", e.Ziel)
	return a
}
