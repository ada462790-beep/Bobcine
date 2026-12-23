// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzParseFuer: Dateinamen kommen von der Platte, also von irgendwem.
// Kein Name darf den Durchlauf abstürzen lassen, und was herauskommt,
// muss in sich stimmen (keine negativen Nummern, gültiges UTF-8, wo der
// Name gültig war).
//
//	go test ./internal/scan -run '^$' -fuzz FuzzParseFuer -fuzztime 30s
func FuzzParseFuer(f *testing.F) {
	for _, s := range []string{
		"/filme/Matrix (1999)/Matrix (1999).mkv",
		"/serien/Dark/Staffel 1/Dark.S01E02.German.1080p.WEB.x264.mkv",
		"/serien/Chernobyl/Chernobyl.Part.1.mkv",
		"/filme/Matrix (1999)/BDMV/STREAM/00000.m2ts",
		"/filme/Film/VIDEO_TS/VTS_01_1.VOB",
		"/filme/Zurück in die Zukunft Teil 2 (1989) {imdb-tt0096874}.mkv",
		"/serien/x/1x02 - Titel.avi",
		"/a/-rf.mkv",
		"/a/S99E999999999999999999.mkv",
		"/a/\xff\xfe.mkv",
		"/a/CD1/.mkv",
	} {
		f.Add(s, "")
		f.Add(s, "series")
	}
	f.Fuzz(func(t *testing.T, pfad, art string) {
		teile := strings.Split(strings.Trim(pfad, "/"), "/")
		var dirs []string
		if len(teile) > 1 {
			dirs = teile[:len(teile)-1]
		}
		for _, a := range []string{"", "movie", "series", art} {
			g := ParseFuer(pfad, dirs, a)
			if g.SeasonNo < 0 || g.EpisodeNo < 0 || g.EpisodeTo < 0 || g.PartNo < 0 || g.Year < 0 {
				t.Fatalf("negative Nummer für %q: %+v", pfad, g)
			}
			if utf8.ValidString(pfad) && !utf8.ValidString(g.Title) {
				t.Fatalf("ungültiges UTF-8 im Titel für %q: %q", pfad, g.Title)
			}
		}
		_ = IsVideo(pfad)
		_ = IsJunkFile(pfad)
		_ = IstSystemPfad(pfad)
	})
}
