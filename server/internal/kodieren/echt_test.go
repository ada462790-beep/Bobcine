// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

// Tests mit echtem FFmpeg: kleine Dateien in den alten Formaten bauen,
// neu kodieren, prüfen. Ohne ffmpeg/ffprobe werden sie übersprungen.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/umpacken"
)

func werkzeug(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s fehlt", name)
	}
	return p
}

func werkzeuge(t *testing.T) Werkzeuge {
	return Werkzeuge{FFmpeg: werkzeug(t, "ffmpeg"), FFprobe: werkzeug(t, "ffprobe")}
}

// bauen erzeugt eine kleine Testdatei: Sekunden Testbild (320×240) und
// Ton, dazu was args sonst noch verlangt.
func bauen(t *testing.T, ziel string, sekunden string, vorher []string, args ...string) {
	t.Helper()
	a := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=25:duration=" + sekunden,
		"-f", "lavfi", "-i", "sine=frequency=440:duration=" + sekunden}
	a = append(a, vorher...)
	a = append(a, args...)
	a = append(a, ziel)
	if out, err := exec.Command(werkzeug(t, "ffmpeg"), a...).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg kann die Testdatei nicht bauen: %v %s", err, out)
	}
}

// plan: Spurplan wie der Server ihn schickt (umpacken.Lesen/Planen).
func plan(t *testing.T, w Werkzeuge, quelle string) ([]helferapi.Spur, int64, int) {
	t.Helper()
	b, err := umpacken.Lesen(context.Background(), w.FFprobe, quelle, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := umpacken.Planen(quelle, b)
	if err != nil {
		t.Fatal(err)
	}
	var spuren []helferapi.Spur
	bild := -1
	for _, s := range p.Spuren {
		spuren = append(spuren, helferapi.Spur{Index: s.Index, Art: s.Art, Codec: s.Codec, Neu: s.Neu})
		if s.Art == "video" && bild < 0 {
			bild = s.Index
		}
	}
	return spuren, b.DauerMS, bild
}

type stromInfo struct {
	Art, Codec, PixFmt, Transfer string
	Tags                         map[string]string
}

func stroeme(t *testing.T, pfad string) []stromInfo {
	t.Helper()
	out, err := exec.Command(werkzeug(t, "ffprobe"), "-v", "error", "-show_entries",
		"stream=codec_type,codec_name,pix_fmt,color_transfer:stream_tags", "-of", "json", pfad).Output()
	if err != nil {
		t.Fatal(err)
	}
	var j struct {
		Streams []struct {
			CodecType     string            `json:"codec_type"`
			CodecName     string            `json:"codec_name"`
			PixFmt        string            `json:"pix_fmt"`
			ColorTransfer string            `json:"color_transfer"`
			Tags          map[string]string `json:"tags"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &j); err != nil {
		t.Fatal(err)
	}
	var s []stromInfo
	for _, x := range j.Streams {
		s = append(s, stromInfo{x.CodecType, x.CodecName, x.PixFmt, x.ColorTransfer, x.Tags})
	}
	return s
}

func codecs(s []stromInfo) string {
	var c []string
	for _, x := range s {
		c = append(c, x.Art+":"+x.Codec)
	}
	return strings.Join(c, ",")
}

// kodierenUndPruefen geht den ganzen Weg: planen, Bild lesen, kodieren,
// prüfen. Gibt die neue Datei und das gelesene Bild zurück.
func kodierenUndPruefen(t *testing.T, quelle, codec string, qualitaet int) (string, Bild) {
	t.Helper()
	w := werkzeuge(t)
	ctx, ab := context.WithTimeout(context.Background(), 2*time.Minute)
	defer ab()
	spuren, dauer, bild := plan(t, w, quelle)
	b, err := BildLesen(ctx, w, quelle, bild)
	if err != nil {
		t.Fatal(err)
	}
	ziel := filepath.Join(t.TempDir(), "ergebnis.mkv")
	e := Einstellung{Quelle: quelle, Ziel: ziel, Spuren: spuren, Bild: b, Codec: codec, Qualitaet: qualitaet,
		Kodierer: helferapi.Kodierer{Verfahren: helferapi.VerfahrenSoftware, Codecs: []string{"hevc", "h264"}}}
	var letzter float64 = -1
	if err := Ausfuehren(ctx, w, e, dauer, func(a float64, _ int) {
		if a < letzter {
			t.Errorf("Fortschritt rückwärts: %v nach %v", a, letzter)
		}
		letzter = a
	}); err != nil {
		var g *Gescheitert
		if errors.As(err, &g) {
			t.Fatalf("%v\n%s", err, g.Protokoll)
		}
		t.Fatal(err)
	}
	if letzter != 1 {
		t.Errorf("Fortschritt endet bei %v", letzter)
	}
	if err := Pruefen(ctx, w, spuren, codec, dauer, ziel); err != nil {
		t.Fatalf("prüfung: %v", err)
	}
	return ziel, b
}

func TestXviDAVI(t *testing.T) {
	quelle := filepath.Join(t.TempDir(), "film.avi")
	bauen(t, quelle, "2", nil, "-c:v", "mpeg4", "-vtag", "XVID", "-q:v", "5", "-bf", "2",
		"-c:a", "libmp3lame", "-b:a", "96k", "-metadata", "title=Testfilm")
	ziel, b := kodierenUndPruefen(t, quelle, helferapi.CodecHEVC, 0)
	if b.Breite != 320 || b.Hoehe != 240 || b.BitTiefe != 8 || b.Zeilensprung || b.HDR {
		t.Errorf("Bild: %+v", b)
	}
	s := stroeme(t, ziel)
	if c := codecs(s); c != "video:hevc,audio:mp3" {
		t.Errorf("Spuren: %s", c)
	}
	if s[0].PixFmt != "yuv420p" {
		t.Errorf("pix_fmt %s", s[0].PixFmt)
	}
	// Globale Angaben bleiben.
	out, _ := exec.Command(werkzeug(t, "ffprobe"), "-v", "error", "-show_entries", "format_tags=title",
		"-of", "default=nw=1:nk=1", ziel).Output()
	if strings.TrimSpace(string(out)) != "Testfilm" {
		t.Errorf("Titel: %q", out)
	}
}

func TestMPEG2Zeilensprung(t *testing.T) {
	quelle := filepath.Join(t.TempDir(), "aufnahme.mpg")
	bauen(t, quelle, "2", []string{"-f", "lavfi", "-i", "sine=frequency=880:duration=2"},
		"-map", "0:v", "-map", "1:a", "-map", "2:a",
		"-c:v", "mpeg2video", "-flags", "+ilme+ildct", "-top", "1", "-b:v", "2M",
		"-c:a:0", "mp2", "-c:a:1", "ac3", "-f", "vob")
	w := werkzeuge(t)
	_, _, bild := plan(t, w, quelle)
	b, err := BildLesen(context.Background(), w, quelle, bild)
	if err != nil {
		t.Fatal(err)
	}
	if !b.Zeilensprung {
		t.Fatalf("Zeilensprung nicht erkannt: %+v", b)
	}
	ziel, _ := kodierenUndPruefen(t, quelle, helferapi.CodecHEVC, 2)
	if c := codecs(stroeme(t, ziel)); c != "video:hevc,audio:mp2,audio:ac3" {
		t.Errorf("Spuren: %s", c)
	}
}

func TestWMV(t *testing.T) {
	quelle := filepath.Join(t.TempDir(), "clip.wmv")
	bauen(t, quelle, "2", nil, "-c:v", "wmv2", "-b:v", "500k", "-c:a", "wmav2", "-b:a", "64k")
	ziel, _ := kodierenUndPruefen(t, quelle, helferapi.CodecH264, 0)
	if c := codecs(stroeme(t, ziel)); c != "video:h264,audio:wmav2" {
		t.Errorf("Spuren: %s", c)
	}
}

func TestMP4MitUntertiteln(t *testing.T) {
	dir := t.TempDir()
	srt := filepath.Join(dir, "ut.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:00,200 --> 00:00:01,500\nHallo Welt\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	quelle := filepath.Join(dir, "film.mp4")
	bauen(t, quelle, "2", []string{"-i", srt}, "-map", "0:v", "-map", "1:a", "-map", "2:s",
		"-c:v", "mpeg4", "-c:a", "aac", "-c:s", "mov_text", "-metadata:s:s:0", "language=deu")
	ziel, _ := kodierenUndPruefen(t, quelle, helferapi.CodecHEVC, 0)
	s := stroeme(t, ziel)
	if c := codecs(s); c != "video:hevc,audio:aac,subtitle:subrip" {
		t.Errorf("Spuren: %s", c)
	}
	if s[2].Tags["language"] != "ger" && s[2].Tags["language"] != "deu" {
		t.Errorf("Sprache des Untertitels: %v", s[2].Tags)
	}
}

// Veraltete Statistik-Angaben der Bildspur (von mkvmerge) fallen weg, die
// der Tonspur (kopiert, also weiter richtig) bleiben.
func TestSpurTags(t *testing.T) {
	quelle := filepath.Join(t.TempDir(), "alt.mkv")
	bauen(t, quelle, "2", nil, "-c:v", "mpeg4", "-c:a", "libmp3lame",
		"-metadata:s:v:0", "BPS=999999", "-metadata:s:v:0", "NUMBER_OF_BYTES-eng=12345",
		"-metadata:s:v:0", "title=Hauptbild", "-metadata:s:a:0", "BPS=96000", "-metadata:s:a:0", "language=eng")
	vorher := stroeme(t, quelle)
	if vorher[0].Tags["BPS"] == "" {
		t.Skip("ffmpeg schreibt die Testangaben nicht")
	}
	ziel, _ := kodierenUndPruefen(t, quelle, helferapi.CodecHEVC, 0)
	s := stroeme(t, ziel)
	for k := range s[0].Tags {
		if strings.HasPrefix(strings.ToUpper(k), "BPS") || strings.HasPrefix(strings.ToUpper(k), "NUMBER_OF") {
			t.Errorf("Bildspur hat noch %s=%s", k, s[0].Tags[k])
		}
	}
	if s[0].Tags["title"] != "Hauptbild" {
		t.Errorf("Titel der Bildspur: %v", s[0].Tags)
	}
	if s[1].Tags["BPS"] != "96000" || s[1].Tags["language"] != "eng" {
		t.Errorf("Tonspur: %v", s[1].Tags)
	}
}

// HDR10 bleibt HDR10: 10 Bit, PQ, Mastering-Display-Angaben.
func TestHDRBleibt(t *testing.T) {
	w := werkzeuge(t)
	quelle := filepath.Join(t.TempDir(), "hdr.mkv")
	md := "G(13250,34500)B(7500,3000)R(34000,16000)WP(15635,16450)L(10000000,1)"
	out, err := exec.Command(w.FFmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=192x108:rate=25:duration=1",
		// Farbangaben an die Bilder (setparams): Seit FFmpeg 7 nimmt der
		// Kodierer sie von dort, -color_primaries allein reicht nicht.
		"-vf", "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc",
		"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le",
		"-color_primaries", "bt2020", "-color_trc", "smpte2084", "-colorspace", "bt2020nc",
		"-x265-params", "log-level=error:hdr10=1:repeat-headers=1:master-display="+md+":max-cll=1000,400",
		quelle).CombinedOutput()
	if err != nil {
		t.Skipf("kein libx265 mit 10 Bit: %v %s", err, out)
	}
	b, err := BildLesen(context.Background(), w, quelle, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !b.HDR || b.BitTiefe != 10 || b.MasterDisplay != md || b.MaxCLL != "1000,400" || b.Primaries != "bt2020" {
		t.Fatalf("Bild: %+v", b)
	}
	ziel := filepath.Join(t.TempDir(), "neu.mkv")
	e := Einstellung{Quelle: quelle, Ziel: ziel, Spuren: []helferapi.Spur{{Index: 0, Art: "video", Codec: "hevc"}},
		Bild: b, Codec: helferapi.CodecHEVC, Kodierer: helferapi.Kodierer{Verfahren: "software"}}
	if err := Ausfuehren(context.Background(), w, e, 1000, nil); err != nil {
		t.Fatal(err)
	}
	s := stroeme(t, ziel)
	if s[0].PixFmt != "yuv420p10le" || s[0].Transfer != "smpte2084" {
		t.Errorf("neu: %+v", s[0])
	}
	neu, err := BildLesen(context.Background(), w, ziel, 0)
	if err != nil {
		t.Fatal(err)
	}
	if neu.MasterDisplay != md || neu.MaxCLL != "1000,400" {
		t.Errorf("HDR-Angaben verloren: %+v", neu)
	}

	// Mit H.264 als Ziel wird HDR auf SDR umgerechnet (zscale/tonemap).
	filter, _ := exec.Command(w.FFmpeg, "-hide_banner", "-filters").Output()
	if !strings.Contains(string(filter), " zscale ") || !strings.Contains(string(filter), " tonemap ") {
		t.Skip("ffmpeg ohne zscale/tonemap")
	}
	e.Codec, e.Ziel = helferapi.CodecH264, filepath.Join(t.TempDir(), "sdr.mkv")
	if err := Ausfuehren(context.Background(), w, e, 1000, nil); err != nil {
		var g *Gescheitert
		if errors.As(err, &g) {
			t.Fatalf("%v\n%s", err, g.Protokoll)
		}
		t.Fatal(err)
	}
	s = stroeme(t, e.Ziel)
	if s[0].Codec != "h264" || s[0].PixFmt != "yuv420p" || s[0].Transfer != "bt709" {
		t.Errorf("SDR: %+v", s[0])
	}
}

// Abbrechen: ffmpeg endet, die halbe Datei ist weg.
func TestAbbrechen(t *testing.T) {
	w := werkzeuge(t)
	quelle := filepath.Join(t.TempDir(), "lang.avi")
	bauen(t, quelle, "30", nil, "-c:v", "mpeg4", "-q:v", "8", "-c:a", "libmp3lame")
	spuren, dauer, _ := plan(t, w, quelle)
	ziel := filepath.Join(t.TempDir(), "neu.mkv")
	ctx, ab := context.WithCancelCause(context.Background())
	defer ab(nil)
	grund := errors.New("Helfer pausiert")
	e := Einstellung{Quelle: quelle, Ziel: ziel, Spuren: spuren, Bild: Bild{BitTiefe: 8}, Codec: "hevc",
		Kodierer: helferapi.Kodierer{Verfahren: "software"}}
	start := time.Now()
	err := Ausfuehren(ctx, w, e, dauer, func(a float64, _ int) {
		if a > 0 {
			ab(grund)
		}
	})
	if !errors.Is(err, grund) {
		t.Fatalf("Fehler %v, erwartet den Grund des Abbruchs", err)
	}
	if time.Since(start) > 20*time.Second {
		t.Error("Abbruch dauerte zu lange")
	}
	if _, err := os.Stat(ziel); !os.IsNotExist(err) {
		t.Error("halbe Datei liegt noch da")
	}
}

// Ein Verfahren, das an der Datei scheitert, meldet *Gescheitert mit
// bereinigtem Protokoll.
func TestGescheitert(t *testing.T) {
	w := werkzeuge(t)
	dir := filepath.Join(t.TempDir(), "Geheimer Ordner")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	quelle := filepath.Join(dir, "film.avi")
	bauen(t, quelle, "1", nil, "-c:v", "mpeg4", "-c:a", "libmp3lame")
	spuren, dauer, _ := plan(t, w, quelle)
	ziel := filepath.Join(dir, "neu.mkv")
	e := Einstellung{Quelle: quelle, Ziel: ziel, Spuren: spuren, Bild: Bild{BitTiefe: 8}, Codec: "hevc",
		// Ein Verfahren, das es auf keinem Rechner gibt: FFmpeg kennt den
		// Kodierer nicht und bricht ab.
		Kodierer: helferapi.Kodierer{Verfahren: "gibtsnicht"}}
	err := Ausfuehren(context.Background(), w, e, dauer, nil)
	var g *Gescheitert
	if !errors.As(err, &g) {
		t.Fatalf("erwartet *Gescheitert, bekam %v", err)
	}
	if g.Verfahren != "gibtsnicht" || g.Protokoll == "" {
		t.Errorf("%+v", g)
	}
	if strings.Contains(g.Protokoll, "Geheimer") || strings.Contains(g.Protokoll, dir) {
		t.Errorf("Pfad im Protokoll: %s", g.Protokoll)
	}
	if _, err := os.Stat(ziel); !os.IsNotExist(err) {
		t.Error("Ziel liegt noch da")
	}
}

// Pruefen findet eine abgeschnittene Datei, auch wenn ihr Kopf die volle
// Laufzeit nennt.
func TestPruefenAbgeschnitten(t *testing.T) {
	w := werkzeuge(t)
	quelle := filepath.Join(t.TempDir(), "film.avi")
	bauen(t, quelle, "12", nil, "-c:v", "mpeg4", "-q:v", "3", "-c:a", "libmp3lame")
	spuren, dauer, _ := plan(t, w, quelle)
	ziel := filepath.Join(t.TempDir(), "neu.mkv")
	e := Einstellung{Quelle: quelle, Ziel: ziel, Spuren: spuren, Bild: Bild{BitTiefe: 8}, Codec: "h264",
		Kodierer: helferapi.Kodierer{Verfahren: "software"}}
	if err := Ausfuehren(context.Background(), w, e, dauer, nil); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := Pruefen(ctx, w, spuren, "h264", dauer, ziel); err != nil {
		t.Fatal(err)
	}
	art := func(err error) string {
		var a *Abweichung
		if errors.As(err, &a) {
			return a.Art
		}
		return "kein *Abweichung: " + err.Error()
	}
	if a := art(Pruefen(ctx, w, spuren, "hevc", dauer, ziel)); a != "codec" {
		t.Error("codec:", a)
	}
	if a := art(Pruefen(ctx, w, spuren[:1], "h264", dauer, ziel)); a != "spuren" {
		t.Error("spuren:", a)
	}
	if a := art(Pruefen(ctx, w, spuren, "h264", dauer+10_000, ziel)); a != "dauer" {
		t.Error("dauer:", a)
	}
	info, _ := os.Stat(ziel)
	if err := os.Truncate(ziel, info.Size()*55/100); err != nil {
		t.Fatal(err)
	}
	if a := art(Pruefen(ctx, w, spuren, "h264", dauer, ziel)); a != "lesbar" {
		t.Error("abgeschnitten:", a)
	}
	if err := os.WriteFile(ziel, []byte("kein film"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a := art(Pruefen(ctx, w, spuren, "h264", dauer, ziel)); a != "lesbar" {
		t.Error("kaputt:", a)
	}
}

// Erkennen findet auf jedem Rechner mit libx265/libx264 wenigstens die
// Software, und zwar zuletzt.
func TestErkennen(t *testing.T) {
	w := werkzeuge(t)
	alt := probeGroesse
	probeGroesse = "320x240"
	defer func() { probeGroesse = alt }()
	ctx, ab := context.WithTimeout(context.Background(), time.Minute)
	defer ab()
	start := time.Now()
	k, err := Erkennen(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("erkannt in %v: %+v", time.Since(start), k)
	letzter := k[len(k)-1]
	if letzter.Verfahren != helferapi.VerfahrenSoftware {
		t.Fatalf("Software nicht zuletzt: %+v", k)
	}
	if len(letzter.Codecs) == 0 || letzter.Tempo <= 0 {
		t.Errorf("Software: %+v", letzter)
	}
	for i := 1; i < len(k)-1; i++ {
		if k[i].Tempo > k[i-1].Tempo {
			t.Error("nicht nach Tempo geordnet")
		}
	}
	if _, ok := Waehlen(k, "", helferapi.CodecHEVC); !ok {
		t.Error("nichts für HEVC gewählt")
	}
	// Ein FFmpeg, das es nicht gibt, ist ein Fehler.
	if _, err := Erkennen(ctx, Werkzeuge{FFmpeg: filepath.Join(t.TempDir(), "kein-ffmpeg")}); err == nil {
		t.Error("kein Fehler ohne ffmpeg")
	}
}
