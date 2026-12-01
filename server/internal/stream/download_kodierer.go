// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package stream

// Kodierer für vorbereitete Downloads (api/download_vorbereiten.go).
//
// Die Bildkette (bildkette.go) kennt nur H.264 — das kann jedes Gerät beim
// Streamen. Ein Download liegt aber lange auf dem Gerät, und wer HEVC
// abspielen kann, spart damit fast die Hälfte Platz. Die Kette davor
// (Decoder, Verkleinern, Tonemapping) bleibt dieselbe; hier wird nur der
// Kodierer am Ende getauscht.

import "strconv"

// HEVCKodierer gibt die Kodierer-Argumente für HEVC zum Verfahren der
// Bildkette (v = "" heisst Software) und eine feste Bitrate in Bit/s.
// false, wenn FFmpeg für dieses Verfahren keinen HEVC-Kodierer hat — dann
// bleibt es bei H.264.
func (f *FFmpeg) HEVCKodierer(v string, bitrate int) ([]string, bool) {
	kann := f.Faehigkeiten()
	name := "libx265"
	if v != "" {
		name = "hevc_" + v
	}
	if !kann.Kodierer[name] {
		return nil, false
	}
	b := strconv.Itoa(bitrate)
	m := strconv.Itoa(bitrate * 3 / 2)
	puffer := strconv.Itoa(bitrate * 3)
	var a []string
	switch v {
	case "":
		a = []string{"-c:v", "libx265", "-preset", "fast", "-pix_fmt", "yuv420p",
			"-x265-params", "log-level=error"}
	case HWNVENC:
		a = []string{"-c:v", "hevc_nvenc", "-preset", "p4", "-rc", "vbr"}
	case HWQSV:
		a = []string{"-c:v", "hevc_qsv", "-preset", "veryfast"}
	default:
		a = []string{"-c:v", name}
	}
	// Apple will HEVC als „hvc1"; MKV stört das Kennzeichen nicht.
	a = append(a, "-b:v", b, "-maxrate", m, "-bufsize", puffer, "-tag:v", "hvc1")
	return append(a, FarbKennzeichnung()...), true
}

// H264FesteRate ersetzt bei einem H.264-Kodierer der Bildkette die Rate
// durch eine feste Bitrate: Beim Download soll die gewählte Stufe auch
// die Grösse bestimmen, die vorher angesagt wurde.
func H264FesteRate(kodierer []string, bitrate int) []string {
	raus := make([]string, 0, len(kodierer)+6)
	for i := 0; i < len(kodierer); i++ {
		switch kodierer[i] {
		case "-crf", "-b:v", "-maxrate", "-bufsize":
			i++ // samt Wert weglassen
			continue
		}
		raus = append(raus, kodierer[i])
	}
	return append(raus, "-b:v", strconv.Itoa(bitrate), "-maxrate", strconv.Itoa(bitrate*3/2),
		"-bufsize", strconv.Itoa(bitrate*3))
}
