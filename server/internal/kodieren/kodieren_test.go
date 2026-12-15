// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/umpacken"
)

func TestBrauchtNeukodieren(t *testing.T) {
	for _, c := range []string{"mpeg4", "msmpeg4v3", "MSMPEG4V2", "wmv3", "vc1", "mpeg2video", "mpeg1video",
		"h263", "flv1", "rv40", "theora", "vp6f", "cinepak", "indeo5"} {
		if !BrauchtNeukodieren(c) {
			t.Errorf("%s sollte neu kodiert werden", c)
		}
	}
	for _, c := range []string{"h264", "hevc", "av1", "vp9", "", "gibtsnicht"} {
		if BrauchtNeukodieren(c) {
			t.Errorf("%s sollte bleiben", c)
		}
	}
}

func TestWaehlen(t *testing.T) {
	erkannt := []helferapi.Kodierer{
		{Verfahren: "nvenc", Codecs: []string{"h264"}, Tempo: 400},
		{Verfahren: "qsv", Codecs: []string{"hevc", "h264"}, Tempo: 200},
		{Verfahren: "software", Codecs: []string{"hevc", "h264"}, Tempo: 20},
	}
	fall := []struct {
		wunsch, ziel, soll string
		ok                 bool
	}{
		{"", "h264", "nvenc", true},
		{"auto", "hevc", "qsv", true},
		{" AUTO ", "hevc", "qsv", true},
		{"software", "hevc", "software", true},
		{"nvenc", "hevc", "", false},
		{"amf", "h264", "", false},
		{"", "av1", "", false},
	}
	for _, f := range fall {
		k, ok := Waehlen(erkannt, f.wunsch, f.ziel)
		if ok != f.ok || k.Verfahren != f.soll {
			t.Errorf("Waehlen(%q, %q) = %q, %v; erwartet %q, %v", f.wunsch, f.ziel, k.Verfahren, ok, f.soll, f.ok)
		}
	}
	if _, ok := Waehlen(nil, "", "hevc"); ok {
		t.Error("nichts erkannt, trotzdem gewählt")
	}
}

func TestVersatzUndEncoder(t *testing.T) {
	if Versatz(0) != 0 || Versatz(3) != 0 || Versatz(1) != 4 || Versatz(5) != -4 || Versatz(99) != 0 {
		t.Error("Versatz")
	}
	fall := map[[2]string]string{
		{"software", "hevc"}: "libx265", {"", "h264"}: "libx264", {"nvenc", "hevc"}: "hevc_nvenc",
		{"qsv", "h264"}: "h264_qsv", {"amf", "hevc"}: "hevc_amf", {"vaapi", "irgendwas"}: "hevc_vaapi",
	}
	for k, soll := range fall {
		if ist := Encoder(k[0], k[1]); ist != soll {
			t.Errorf("Encoder(%v) = %s, erwartet %s", k, ist, soll)
		}
	}
}

// folge prüft, ob die Werte direkt hintereinander in a vorkommen.
func folge(a []string, werte ...string) bool {
	for i := 0; i+len(werte) <= len(a); i++ {
		gleich := true
		for j, w := range werte {
			if a[i+j] != w {
				gleich = false
				break
			}
		}
		if gleich {
			return true
		}
	}
	return false
}

func stelle(a []string, w string) int {
	for i, x := range a {
		if x == w {
			return i
		}
	}
	return -1
}

func wert(a []string, schluessel string) string {
	if i := stelle(a, schluessel); i >= 0 && i+1 < len(a) {
		return a[i+1]
	}
	return ""
}

func beispiel(verfahren string) Einstellung {
	return Einstellung{
		Quelle: "/arbeit/a1/quelle.avi", Ziel: "/arbeit/a1/ergebnis.mkv",
		Spuren: []helferapi.Spur{
			{Index: 0, Art: "video", Codec: "mpeg4"},
			{Index: 1, Art: "audio", Codec: "pcm_dvd", Neu: "flac"},
			{Index: 3, Art: "subtitle", Codec: "mov_text", Neu: "srt"},
			{Index: 4, Art: "audio", Codec: "mp3"},
		},
		Bild:     Bild{Breite: 720, Hoehe: 576, BitTiefe: 8},
		Codec:    helferapi.CodecHEVC,
		Kodierer: helferapi.Kodierer{Verfahren: verfahren},
	}
}

func TestArgumenteSoftware(t *testing.T) {
	a := argumente(beispiel("software"), "linux")
	for _, f := range [][]string{
		{"-hide_banner"}, {"-nostdin"}, {"-y"}, {"-fflags", "+genpts"},
		{"-i", "/arbeit/a1/quelle.avi"},
		{"-map", "0:0", "-map", "0:1", "-map", "0:3", "-map", "0:4"},
		{"-map_metadata", "0", "-map_chapters", "0", "-c", "copy"},
		{"-filter:0", "format=yuv420p", "-c:0", "libx265", "-crf:0", "22", "-preset:0", "medium"},
		{"-x265-params:0", "log-level=error"},
		{"-c:1", "flac"}, {"-c:2", "srt"},
		{"-metadata:s:0", "BPS="}, {"-metadata:s:0", "NUMBER_OF_BYTES-eng="},
		{"-max_muxing_queue_size", "8192"}, {"-progress", "pipe:1", "-nostats"},
		{"-f", "matroska", "/arbeit/a1/ergebnis.mkv"},
	} {
		if !folge(a, f...) {
			t.Errorf("fehlt: %v\n%v", f, a)
		}
	}
	if a[len(a)-1] != "/arbeit/a1/ergebnis.mkv" {
		t.Error("Ziel nicht am Ende")
	}
	if stelle(a, "-c:3") >= 0 {
		t.Error("die zweite Tonspur soll kopiert werden")
	}
	if stelle(a, "-metadata:s:1") >= 0 {
		t.Error("Tags der Tonspur bleiben")
	}
	if stelle(a, "-vaapi_device") >= 0 || stelle(a, "-init_hw_device") >= 0 {
		t.Error("Software braucht kein Gerät")
	}

	e := beispiel("software")
	e.Qualitaet = 5
	if v := wert(argumente(e, "linux"), "-crf:0"); v != "18" {
		t.Errorf("Qualität 5: crf %s", v)
	}
	e.Qualitaet = 1
	e.Codec = helferapi.CodecH264
	a = argumente(e, "linux")
	if wert(a, "-c:0") != "libx264" || wert(a, "-crf:0") != "24" || stelle(a, "-x265-params:0") >= 0 {
		t.Errorf("H.264 Qualität 1: %v", a)
	}

	// 10-Bit-Quelle: Software schreibt 10 Bit, H.264 nie.
	e = beispiel("software")
	e.Bild.BitTiefe = 10
	if f := wert(argumente(e, "linux"), "-filter:0"); f != "format=yuv420p10le" {
		t.Errorf("10 Bit: %s", f)
	}
	e.Codec = helferapi.CodecH264
	if f := wert(argumente(e, "linux"), "-filter:0"); f != "format=yuv420p" {
		t.Errorf("10 Bit H.264: %s", f)
	}

	// Zeilensprung: bwdif vor allem anderen.
	e = beispiel("software")
	e.Bild.Zeilensprung = true
	if f := wert(argumente(e, "linux"), "-filter:0"); !strings.HasPrefix(f, "bwdif=") || !strings.HasSuffix(f, "format=yuv420p") {
		t.Errorf("Zeilensprung: %s", f)
	}

	// Eingang (Datei mit Müll am Anfang) steht direkt vor -i.
	e = beispiel("software")
	e.Eingang = []string{"-f", "avi", "-skip_initial_bytes", "1234"}
	if !folge(argumente(e, "linux"), "-f", "avi", "-skip_initial_bytes", "1234", "-i", e.Quelle) {
		t.Error("Eingang")
	}
}

func TestArgumenteHardware(t *testing.T) {
	defer zehnBitSetzen(helferapi.VerfahrenNVENC, false)
	fall := []struct {
		name      string
		goos      string
		verfahren string
		codec     string
		geraet    string
		bild      Bild
		zehnBit   bool
		muss      [][]string
		filter    string
		nicht     []string
	}{
		{name: "nvenc windows", goos: "windows", verfahren: "nvenc", codec: "hevc",
			muss: [][]string{{"-c:0", "hevc_nvenc"}, {"-preset:0", "p5"}, {"-rc:0", "vbr"}, {"-cq:0", "24"},
				{"-b:0", "0"}, {"-profile:0", "main"}},
			filter: "format=yuv420p", nicht: []string{"-vaapi_device", "-init_hw_device", "-crf:0"}},
		{name: "nvenc h264", goos: "linux", verfahren: "nvenc", codec: "h264",
			muss:   [][]string{{"-c:0", "h264_nvenc"}, {"-profile:0", "high"}},
			filter: "format=yuv420p"},
		{name: "qsv windows", goos: "windows", verfahren: "qsv", codec: "hevc",
			muss:   [][]string{{"-c:0", "hevc_qsv"}, {"-global_quality:0", "24"}},
			filter: "format=nv12", nicht: []string{"-init_hw_device"}},
		{name: "qsv linux", goos: "linux", verfahren: "qsv", codec: "h264", geraet: "/dev/dri/renderD129",
			muss: [][]string{{"-init_hw_device", "vaapi=va:/dev/dri/renderD129", "-init_hw_device", "qsv=qs@va",
				"-filter_hw_device", "va"}, {"-c:0", "h264_qsv"}},
			filter: "format=nv12,hwupload,hwmap=derive_device=qsv,format=qsv"},
		{name: "amf windows", goos: "windows", verfahren: "amf", codec: "h264",
			muss: [][]string{{"-c:0", "h264_amf"}, {"-rc:0", "cqp"}, {"-qp_i:0", "22"}, {"-qp_p:0", "24"},
				{"-qp_b:0", "26"}},
			filter: "format=nv12"},
		{name: "vaapi linux", goos: "linux", verfahren: "vaapi", codec: "hevc", geraet: "/dev/dri/renderD129",
			muss:   [][]string{{"-vaapi_device", "/dev/dri/renderD129"}, {"-c:0", "hevc_vaapi"}, {"-qp:0", "24"}},
			filter: "format=nv12,hwupload"},
		{name: "zeilensprung nvenc", goos: "windows", verfahren: "nvenc", codec: "hevc",
			bild:   Bild{Zeilensprung: true, BitTiefe: 8},
			filter: "bwdif=mode=send_frame:parity=auto:deint=interlaced,format=yuv420p"},
		{name: "10 bit ohne 10-bit-hardware", goos: "windows", verfahren: "nvenc", codec: "hevc",
			bild: Bild{BitTiefe: 10}, muss: [][]string{{"-profile:0", "main"}}, filter: "format=yuv420p"},
		{name: "10 bit mit 10-bit-hardware", goos: "windows", verfahren: "nvenc", codec: "hevc", zehnBit: true,
			bild: Bild{BitTiefe: 10}, muss: [][]string{{"-profile:0", "main10"}}, filter: "format=p010le"},
		{name: "hdr bleibt hdr", goos: "windows", verfahren: "nvenc", codec: "hevc",
			bild: Bild{BitTiefe: 10, HDR: true, Primaries: "bt2020", Transfer: "smpte2084", Matrix: "bt2020nc", Bereich: "tv"},
			muss: [][]string{{"-profile:0", "main10"}, {"-color_primaries:0", "bt2020"}, {"-color_trc:0", "smpte2084"},
				{"-colorspace:0", "bt2020nc"}, {"-color_range:0", "tv"}},
			filter: "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc:range=tv,format=p010le"},
		{name: "hdr software", goos: "linux", verfahren: "software", codec: "hevc",
			bild: Bild{BitTiefe: 10, HDR: true, Transfer: "smpte2084", MasterDisplay: "G(1,2)B(3,4)R(5,6)WP(7,8)L(9,10)", MaxCLL: "1000,400"},
			muss: [][]string{{"-x265-params:0", "log-level=error:repeat-headers=1:hdr10=1:master-display=G(1,2)B(3,4)R(5,6)WP(7,8)L(9,10):max-cll=1000,400"},
				{"-profile:0", "main10"}},
			filter: "setparams=color_trc=smpte2084,format=yuv420p10le"},
		{name: "hdr nach h264", goos: "linux", verfahren: "software", codec: "h264",
			bild:   Bild{BitTiefe: 10, HDR: true, Primaries: "bt2020", Transfer: "smpte2084"},
			muss:   [][]string{{"-color_primaries:0", "bt709"}, {"-color_trc:0", "bt709"}, {"-colorspace:0", "bt709"}},
			filter: tonemapKette(false) + ",setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709,format=yuv420p",
			nicht:  []string{"-profile:0"}},
	}
	for _, f := range fall {
		zehnBitSetzen(helferapi.VerfahrenNVENC, f.zehnBit)
		e := beispiel(f.verfahren)
		e.Codec = f.codec
		e.Kodierer.Geraet = f.geraet
		if f.bild != (Bild{}) {
			e.Bild = f.bild
		}
		a := argumente(e, f.goos)
		for _, m := range f.muss {
			if !folge(a, m...) {
				t.Errorf("%s: fehlt %v\n%v", f.name, m, a)
			}
		}
		if f.filter != "" {
			if ist := wert(a, "-filter:0"); ist != f.filter {
				t.Errorf("%s: filter %q, erwartet %q", f.name, ist, f.filter)
			}
		}
		for _, n := range f.nicht {
			if stelle(a, n) >= 0 {
				t.Errorf("%s: %s gehört nicht hinein", f.name, n)
			}
		}
		// Gerät vor dem Eingang.
		if i := stelle(a, "-vaapi_device"); i >= 0 && i > stelle(a, "-i") {
			t.Errorf("%s: -vaapi_device nach -i", f.name)
		}
		if i := stelle(a, "-init_hw_device"); i >= 0 && i > stelle(a, "-i") {
			t.Errorf("%s: -init_hw_device nach -i", f.name)
		}
	}
}

func TestProbeArgumente(t *testing.T) {
	a := probeArgumente("vaapi", "hevc", "/dev/dri/renderD128", "linux", true)
	if !folge(a, "-vaapi_device", "/dev/dri/renderD128") || wert(a, "-filter:0") != "format=p010le,hwupload" ||
		!folge(a, "-profile:0", "main10") || !folge(a, "-f", "null", "-") || !folge(a, "-progress", "pipe:1") {
		t.Error(a)
	}
	if !strings.Contains(wert(a, "-i"), "testsrc2=size=") {
		t.Error("kein Testbild")
	}
}

func TestBereinigen(t *testing.T) {
	roh := strings.Join([]string{
		"[mpeg4 @ 0x55] ac-tex damaged at 3 5",
		"/home/heim/Filme/Der Film (1999)/film.avi: Invalid data found when processing input",
		`Error opening output file C:\Users\Heim\AppData\Local\Bobcine\Helfer\a1\ergebnis.mkv.`,
		"Could not open 'geheim.mkv'",
		"",
		"Conversion failed!",
	}, "\n")
	s := Bereinigen(roh, "/home/heim/Filme/Der Film (1999)/film.avi")
	for _, verboten := range []string{"heim", "Heim", "Der Film", "geheim", "ergebnis.mkv", "Users"} {
		if strings.Contains(s, verboten) {
			t.Errorf("%q steht noch drin:\n%s", verboten, s)
		}
	}
	for _, bleibt := range []string{"ac-tex damaged", "Invalid data found", "Conversion failed!"} {
		if !strings.Contains(s, bleibt) {
			t.Errorf("%q fehlt:\n%s", bleibt, s)
		}
	}
	if strings.Count(s, "\n") != 4 {
		t.Errorf("leere Zeilen sollten wegfallen:\n%s", s)
	}
	var viele []string
	for i := 0; i < 50; i++ {
		viele = append(viele, "Zeile "+strings.Repeat("x", i)+strings.Repeat("y", 300))
	}
	s = Bereinigen(strings.Join(viele, "\n"))
	z := strings.Split(s, "\n")
	if len(z) != ProtokollZeilen || !strings.HasPrefix(z[0], "Zeile "+strings.Repeat("x", 30)) {
		t.Errorf("%d Zeilen, erste %.40q", len(z), z[0])
	}
	for _, l := range z {
		if len([]rune(l)) > 201 {
			t.Errorf("Zeile zu lang: %d", len([]rune(l)))
		}
	}
}

func TestLetzteZeilen(t *testing.T) {
	l := &letzteZeilen{max: 3}
	_, _ = l.Write([]byte("eins\nzwei\r\ndr"))
	_, _ = l.Write([]byte("ei\n\nvier\nfünf"))
	if s := l.String(); s != "drei\nvier\nfünf" {
		t.Errorf("%q", s)
	}
}

func TestFortschritt(t *testing.T) {
	var anteile []float64
	var reste []int
	f := neuerFortschritt(100_000, func(a float64, r int) { anteile = append(anteile, a); reste = append(reste, r) })
	start := f.start
	jetzt := start
	f.jetzt = func() time.Time { return jetzt }
	for _, z := range []string{"frame=1", "out_time_us=N/A", "progress=continue"} {
		f.zeile(z)
	}
	jetzt = start.Add(10 * time.Second)
	for _, z := range []string{"out_time_us=25000000", "out_time=00:00:25.000000", "progress=continue"} {
		f.zeile(z)
	}
	jetzt = start.Add(40 * time.Second)
	for _, z := range []string{"out_time_us=120000000", "progress=end"} {
		f.zeile(z)
	}
	if len(anteile) != 2 || anteile[0] != 0 || anteile[1] != 0.25 {
		t.Fatalf("anteile %v", anteile)
	}
	if reste[0] != 0 || reste[1] != 30 {
		t.Errorf("reste %v", reste)
	}
	// Ohne Laufzeit: nichts melden, aber auch nicht abstürzen.
	f = neuerFortschritt(0, func(float64, int) { t.Error("gemeldet ohne Laufzeit") })
	f.zeile("out_time_us=5")
	f.zeile("progress=continue")
}

func TestRestZeit(t *testing.T) {
	if restZeit(time.Second, 0.5) != 0 || restZeit(time.Minute, 0.005) != 0 {
		t.Error("zu früh geschätzt")
	}
	if r := restZeit(time.Minute, 0.25); r != 180 {
		t.Error(r)
	}
}

func TestVergleichen(t *testing.T) {
	plan := []helferapi.Spur{{Index: 0, Art: "video", Codec: "mpeg4"}, {Index: 1, Art: "audio", Codec: "mp3"},
		{Index: 2, Art: "subtitle", Codec: "mov_text", Neu: "srt"}}
	gut := &umpacken.Bestand{DauerMS: 60_000, Spuren: []umpacken.Spur{
		{Index: 0, Art: "video", Codec: "hevc"}, {Index: 1, Art: "audio", Codec: "mp3"}, {Index: 2, Art: "subtitle", Codec: "subrip"}}}
	if err := vergleichen(plan, "hevc", 61_500, gut); err != nil {
		t.Error(err)
	}
	art := func(err error) string {
		var a *Abweichung
		if errors.As(err, &a) {
			return a.Art
		}
		return "?"
	}
	if a := art(vergleichen(plan, "h264", 60_000, gut)); a != "codec" {
		t.Error("codec:", a)
	}
	if a := art(vergleichen(plan, "hevc", 63_000, gut)); a != "dauer" {
		t.Error("dauer:", a)
	}
	if a := art(vergleichen(append(plan, helferapi.Spur{Index: 3, Art: "audio"}), "hevc", 60_000, gut)); a != "spuren" {
		t.Error("spuren:", a)
	}
	if a := art(vergleichen(plan, "hevc", 0, &umpacken.Bestand{Spuren: gut.Spuren})); a != "dauer" {
		t.Error("ohne laufzeit:", a)
	}
}

func TestBitTiefe(t *testing.T) {
	fall := map[[2]string]int{
		{"yuv420p", ""}: 8, {"yuv420p10le", ""}: 10, {"p010le", ""}: 10, {"yuv420p", "8"}: 8,
		{"yuv420p", "10"}: 10, {"", "N/A"}: 8, {"gbrp10le", ""}: 10,
	}
	for k, soll := range fall {
		if ist := bitTiefe(k[0], k[1]); ist != soll {
			t.Errorf("%v: %d", k, ist)
		}
	}
}

func TestPassenderName(t *testing.T) {
	namen := []string{"Intel(R) UHD Graphics 770", "NVIDIA GeForce RTX 3060", "AMD Radeon RX 6600"}
	if passenderName(namen, "nvenc") != "NVIDIA GeForce RTX 3060" || passenderName(namen, "qsv") != "Intel(R) UHD Graphics 770" ||
		passenderName(namen, "amf") != "AMD Radeon RX 6600" || passenderName(nil, "amf") != "" {
		t.Error("passenderName")
	}
}

func TestVerfahrenFuer(t *testing.T) {
	if strings.Join(verfahrenFuer("windows"), ",") != "nvenc,qsv,amf" ||
		strings.Join(verfahrenFuer("linux"), ",") != "nvenc,vaapi,qsv" || len(verfahrenFuer("darwin")) != 0 {
		t.Error("verfahrenFuer")
	}
}

func TestZehnBit(t *testing.T) {
	defer zehnBitSetzen("qsv", false)
	if !ZehnBit("software") || !ZehnBit("") || ZehnBit("qsv") {
		t.Error("vorher")
	}
	zehnBitSetzen("qsv", true)
	if !ZehnBit("qsv") {
		t.Error("nachher")
	}
	if !zehnBitAusgabe(Bild{HDR: true}, "hevc", "amf") || zehnBitAusgabe(Bild{HDR: true}, "h264", "software") ||
		zehnBitAusgabe(Bild{BitTiefe: 8}, "hevc", "software") {
		t.Error("zehnBitAusgabe")
	}
}
