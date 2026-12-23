// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

import (
	"testing"

	"bobcine/internal/helferapi"
)

// Der Spurplan kommt vom Server und landet bei FFmpeg: Nur, was der Server
// je schickt, kommt durch — kein fremder Kodierer, keine Option als Wert.
func TestSpurplanPruefen(t *testing.T) {
	gut := func() *helferapi.Auftrag {
		return &helferapi.Auftrag{Ziel: "hevc", Spuren: []helferapi.Spur{
			{Index: 0, Art: "video", Codec: "mpeg4"},
			{Index: 1, Art: "audio", Codec: "pcm_dvd", Neu: "flac"},
			{Index: 2, Art: "subtitle", Codec: "mov_text", Neu: "srt"},
		}}
	}
	if err := spurplanPruefen(gut()); err != nil {
		t.Fatalf("gültiger Plan abgelehnt: %v", err)
	}
	for name, aendern := range map[string]func(a *helferapi.Auftrag){
		"Option als Codec":    func(a *helferapi.Auftrag) { a.Spuren[1].Neu = "-filter_complex" },
		"fremder Kodierer":    func(a *helferapi.Auftrag) { a.Spuren[1].Neu = "libx264" },
		"Bild mit Neu":        func(a *helferapi.Auftrag) { a.Spuren[0].Neu = "copy" },
		"negative Spur":       func(a *helferapi.Auftrag) { a.Spuren[1].Index = -1 },
		"doppelte Spur":       func(a *helferapi.Auftrag) { a.Spuren[2].Index = 1 },
		"riesige Spur":        func(a *helferapi.Auftrag) { a.Spuren[2].Index = 1 << 30 },
		"unbekannte Art":      func(a *helferapi.Auftrag) { a.Spuren[2].Art = "data" },
		"ohne Bild":           func(a *helferapi.Auftrag) { a.Spuren[0].Art = "audio" },
		"Qualität ausserhalb": func(a *helferapi.Auftrag) { a.Qualitaet = 99 },
		"leer":                func(a *helferapi.Auftrag) { a.Spuren = nil },
	} {
		a := gut()
		aendern(a)
		if spurplanPruefen(a) == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}
