// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"os/exec"
	"strconv"
	"strings"

	"bobcine/internal/formate"
	"bobcine/internal/helferapi"
	"bobcine/internal/umpacken"
)

// DauerSpiel: so weit darf die Laufzeit der neuen MKV von der geplanten
// abweichen. Grösser als beim Umpacken (1 s): Beim Neu-Kodieren endet die
// Bildspur auf einem ganzen Bild, und alte AVI melden ihre Laufzeit oft
// nur ungefähr.
const DauerSpiel = 2000

// bildJSON: die Angaben von ffprobe über eine Bildspur.
type bildJSON struct {
	Streams []struct {
		Index            int    `json:"index"`
		CodecType        string `json:"codec_type"`
		Width            int    `json:"width"`
		Height           int    `json:"height"`
		PixFmt           string `json:"pix_fmt"`
		BitsPerRawSample string `json:"bits_per_raw_sample"`
		FieldOrder       string `json:"field_order"`
		ColorPrimaries   string `json:"color_primaries"`
		ColorTransfer    string `json:"color_transfer"`
		ColorSpace       string `json:"color_space"`
		ColorRange       string `json:"color_range"`
	} `json:"streams"`
}

func bildLesen(ctx context.Context, w Werkzeuge, pfad string, index int) (Bild, error) {
	args := []string{"-v", "error"}
	args = append(args, formate.Sperre()...)
	args = append(args, umpacken.Suchweite(pfad)...)
	args = append(args, "-show_entries",
		"stream=index,codec_type,width,height,pix_fmt,bits_per_raw_sample,field_order,"+
			"color_primaries,color_transfer,color_space,color_range",
		"-of", "json", "-i", pfad)
	out, err := probeAufruf(ctx, w, args)
	if err != nil {
		return Bild{}, err
	}
	var j bildJSON
	if err := json.Unmarshal(out, &j); err != nil {
		return Bild{}, err
	}
	for _, s := range j.Streams {
		if s.Index != index {
			continue
		}
		if s.CodecType != "video" {
			return Bild{}, fmt.Errorf("spur %d ist keine bildspur (%s)", index, s.CodecType)
		}
		b := Bild{Breite: s.Width, Hoehe: s.Height, BitTiefe: bitTiefe(s.PixFmt, s.BitsPerRawSample),
			Primaries: s.ColorPrimaries, Transfer: s.ColorTransfer, Matrix: s.ColorSpace, Bereich: s.ColorRange}
		switch s.FieldOrder {
		case "tt", "bb", "tb", "bt":
			b.Zeilensprung = true
		}
		// HDR: PQ (HDR10) oder HLG. Dolby Vision trägt immer eins davon
		// als Grundlage.
		b.HDR = b.Transfer == "smpte2084" || b.Transfer == "arib-std-b67"
		if b.HDR && b.BitTiefe < 10 {
			b.BitTiefe = 10
		}
		if b.Transfer == "smpte2084" {
			b.MasterDisplay, b.MaxCLL = hdrAngaben(ctx, w, pfad, index)
		}
		return b, nil
	}
	return Bild{}, fmt.Errorf("spur %d nicht gefunden", index)
}

func probeAufruf(ctx context.Context, w Werkzeuge, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, ffprobeVon(w), args...)
	vorbereiten(cmd, false)
	var fehl bytes.Buffer
	cmd.Stderr = &fehl
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("ffprobe: %s", Bereinigen(lastLine(fehl.String(), err.Error())))
	}
	return out, nil
}

func lastLine(s, sonst string) string {
	z := strings.Split(strings.TrimSpace(s), "\n")
	if l := strings.TrimSpace(z[len(z)-1]); l != "" {
		return l
	}
	return sonst
}

// bitTiefe aus bits_per_raw_sample, sonst aus dem Pixelformat
// („yuv420p10le", „p010le").
func bitTiefe(pixFmt, roh string) int {
	if n, err := strconv.Atoi(roh); err == nil && n > 0 {
		if n > 8 {
			return 10
		}
		return 8
	}
	for _, m := range []string{"p10", "p12", "p16", "p010", "p016", "p210", "p410", "y210", "x2rgb10", "gbrp10", "gbrp12"} {
		if strings.Contains(pixFmt, m) {
			return 10
		}
	}
	return 8
}

// hdrAngaben liest die HDR10-Angaben (Mastering Display, Content Light
// Level) aus dem ersten Bild und schreibt sie im Format von x265.
func hdrAngaben(ctx context.Context, w Werkzeuge, pfad string, index int) (master, cll string) {
	args := []string{"-v", "error"}
	args = append(args, formate.Sperre()...)
	args = append(args, "-select_streams", strconv.Itoa(index), "-read_intervals", "%+#1",
		"-show_frames", "-show_entries", "frame=side_data_list", "-of", "json", "-i", pfad)
	out, err := probeAufruf(ctx, w, args)
	if err != nil {
		return "", ""
	}
	var j struct {
		Frames []struct {
			SideData []map[string]any `json:"side_data_list"`
		} `json:"frames"`
	}
	if json.Unmarshal(out, &j) != nil {
		return "", ""
	}
	for _, f := range j.Frames {
		for _, sd := range f.SideData {
			switch sd["side_data_type"] {
			case "Mastering display metadata":
				master = masterDisplay(sd)
			case "Content light level metadata":
				mc, ok1 := zahl(sd["max_content"])
				ma, ok2 := zahl(sd["max_average"])
				if ok1 && ok2 {
					cll = fmt.Sprintf("%d,%d", int64(mc), int64(ma))
				}
			}
		}
	}
	return master, cll
}

// masterDisplay: „G(x,y)B(x,y)R(x,y)WP(x,y)L(max,min)" — Farbwerte in
// Schritten von 0,00002, Helligkeit in 0,0001 cd/m² (wie x265 und die
// HEVC-Norm es wollen).
func masterDisplay(sd map[string]any) string {
	farbe := func(k string) (int64, bool) {
		v, ok := bruch(sd[k])
		return int64(math.Round(v * 50000)), ok
	}
	licht := func(k string) (int64, bool) {
		v, ok := bruch(sd[k])
		return int64(math.Round(v * 10000)), ok
	}
	var n [10]int64
	for i, k := range []string{"green_x", "green_y", "blue_x", "blue_y", "red_x", "red_y", "white_point_x", "white_point_y"} {
		v, ok := farbe(k)
		if !ok {
			return ""
		}
		n[i] = v
	}
	var ok bool
	if n[8], ok = licht("max_luminance"); !ok {
		return ""
	}
	if n[9], ok = licht("min_luminance"); !ok {
		return ""
	}
	return fmt.Sprintf("G(%d,%d)B(%d,%d)R(%d,%d)WP(%d,%d)L(%d,%d)",
		n[0], n[1], n[2], n[3], n[4], n[5], n[6], n[7], n[8], n[9])
}

func bruch(v any) (float64, bool) {
	switch x := v.(type) {
	case string:
		r, ok := new(big.Rat).SetString(x)
		if !ok {
			return 0, false
		}
		f, _ := r.Float64()
		return f, true
	case float64:
		return x, true
	}
	return 0, false
}

func zahl(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil
	}
	return 0, false
}

// Spurarten, die gezählt werden (Daten und Ähnliches plant der Server nie).
var gezaehlteArten = []string{"video", "audio", "subtitle", "attachment"}

func pruefen(ctx context.Context, w Werkzeuge, spuren []helferapi.Spur, codec string, dauerMS int64, mkv string) error {
	neu, err := umpacken.Lesen(ctx, ffprobeVon(w), mkv, nil)
	if err != nil {
		return &Abweichung{Art: "lesbar", Beschreibung: "ffprobe kann die neue datei nicht lesen: " + Bereinigen(err.Error(), mkv)}
	}
	if err := vergleichen(spuren, codec, dauerMS, neu); err != nil {
		return err
	}
	return bisZumEnde(ctx, w, mkv, neu.DauerMS)
}

// vergleichen ist der Kern von Pruefen ohne ffprobe (zum Testen).
func vergleichen(spuren []helferapi.Spur, codec string, dauerMS int64, neu *umpacken.Bestand) error {
	soll, ist := map[string]int{}, map[string]int{}
	for _, s := range spuren {
		soll[s.Art]++
	}
	for _, s := range neu.Spuren {
		ist[s.Art]++
	}
	for _, art := range gezaehlteArten {
		if soll[art] != ist[art] {
			return &Abweichung{Art: "spuren", Soll: int64(soll[art]), Ist: int64(ist[art]),
				Beschreibung: fmt.Sprintf("%s: %d spuren statt %d", art, ist[art], soll[art])}
		}
	}
	for _, s := range neu.Spuren {
		if s.Art == "video" && s.Codec != codec {
			return &Abweichung{Art: "codec",
				Beschreibung: fmt.Sprintf("bildspur ist %s statt %s", s.Codec, codec)}
		}
	}
	if dauerMS > 0 {
		if neu.DauerMS <= 0 || abs(neu.DauerMS-dauerMS) > DauerSpiel {
			return &Abweichung{Art: "dauer", Soll: dauerMS, Ist: neu.DauerMS,
				Beschreibung: fmt.Sprintf("laufzeit %d ms statt %d ms", neu.DauerMS, dauerMS)}
		}
	} else if neu.DauerMS <= 0 {
		return &Abweichung{Art: "dauer", Beschreibung: "die neue datei hat keine laufzeit"}
	}
	return nil
}

// bisZumEnde liest die Pakete der letzten 30 Sekunden. Eine abgeschnittene
// Datei (Upload unvollständig, Platte voll) hat in ihrem Kopf trotzdem die
// volle Laufzeit — erst am Ende sieht man, dass etwas fehlt.
func bisZumEnde(ctx context.Context, w Werkzeuge, mkv string, dauerMS int64) error {
	ab := float64(dauerMS)/1000 - 30
	if ab < 0 {
		ab = 0
	}
	args := []string{"-v", "error"}
	args = append(args, formate.Sperre()...)
	args = append(args, "-read_intervals", strconv.FormatFloat(ab, 'f', 3, 64)+"%",
		"-show_entries", "packet=pts_time,dts_time", "-of", "csv=p=0", "-i", mkv)
	cmd := exec.CommandContext(ctx, ffprobeVon(w), args...)
	vorbereiten(cmd, false)
	var fehl bytes.Buffer
	cmd.Stderr = &fehl
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || strings.TrimSpace(fehl.String()) != "" {
		return &Abweichung{Art: "lesbar",
			Beschreibung: "das ende der datei ist nicht lesbar: " + Bereinigen(lastLine(fehl.String(), fmt.Sprint(err)), mkv)}
	}
	letzte := -1.0
	for _, z := range strings.Split(string(out), "\n") {
		for _, f := range strings.Split(strings.TrimSpace(z), ",") {
			if t, err := strconv.ParseFloat(f, 64); err == nil && t > letzte {
				letzte = t
			}
		}
	}
	// Das letzte Paket beginnt kurz vor dem Ende (ein Bild, ein Tonblock);
	// 5 s Spiel reichen auch für lange Untertitel am Schluss.
	if letzte < 0 || (dauerMS > 0 && float64(dauerMS)/1000-letzte > 5) {
		return &Abweichung{Art: "lesbar", Soll: dauerMS, Ist: int64(letzte * 1000),
			Beschreibung: fmt.Sprintf("die datei endet bei %.1f s statt bei %.1f s", letzte, float64(dauerMS)/1000)}
	}
	return nil
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
