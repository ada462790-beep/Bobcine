// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package formate legt fest, als was FFmpeg und ffprobe Dateien aus einer
// Mediathek lesen dürfen.
//
// FFmpeg erkennt das Format am Inhalt, nicht an der Endung. Eine Datei
// „Film (2005).mkv" oder „Film.en.ass", in der ein DASH-Manifest (XML) oder
// eine HLS-Liste steht, liest FFmpeg als Abspielliste — und holt dann, was
// darin steht: über HTTP aus dem Heimnetz (am netz.Client vorbei) oder per
// file:// irgendeine Datei des Rechners, die Bobcine danach als Film oder
// Untertitel ausliefert. „-protocol_whitelist file,pipe" hilft dagegen
// nicht, der DASH-Leser holt trotzdem. Darum bekommt jeder Aufruf auf eine
// Datei aus einer Mediathek „-format_whitelist" vor „-i": nur die Behälter,
// die Bobcine wirklich abspielt. Abspiellisten (dash, hls, concat, …) und
// Bildfolgen (image2) sind nicht dabei.
//
// Das Paket hängt von nichts ab, damit stream, umpacken, scheibe, vorspann
// und api es alle nutzen können.
package formate

import (
	"path/filepath"
	"strings"
)

// Medien: die Behälter, in denen Filme liegen (scan.VideoExt), samt der
// rohen Ströme und Tonformate, als die ffprobe manche Dateien erkennt. Die
// Namen sind die der Leser in FFmpeg („ffmpeg -demuxers"); FFmpeg prüft
// jeden Teil eines Namens wie „mov,mp4,m4a,3gp,3g2,mj2" einzeln.
//
//	matroska, webm           .mkv .webm
//	mov, mp4, …              .mp4 .m4v .mov .3gp .f4v
//	avi                      .avi .divx .xvid
//	asf                      .wmv .asf .dvr-ms
//	mpegts                   .ts .m2ts .mts (auch Blu-ray)
//	mpeg                     .mpg .mpeg .vob .mod .tod (auch DVD)
//	mpegvideo                .m2v
//	flv, ogg, rm, wtv, mxf   .flv .ogm/.ogv .rm/.rmvb .wtv .mxf
const Medien = "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,avi,asf,mpegts,mpeg,mpegvideo," +
	"flv,ogg,rm,wtv,mxf,dv,h264,hevc,m4v,vc1," +
	"wav,mp3,aac,ac3,eac3,dts,flac"

// Untertitel: die Textformate, die neben einem Film liegen dürfen (.ass,
// .ssa, .vtt, .sub; .srt wandelt Bobcine selbst).
const Untertitel = "srt,ass,webvtt,microdvd,subviewer,subviewer1,mpl2,mpsub,jacosub,sami," +
	"realtext,pjs,vplayer,stl"

// Sperre: die Angabe vor „-i" (bei ffprobe vor dem Pfad) für eine Datei
// aus einer Mediathek.
func Sperre() []string {
	return []string{"-format_whitelist", Medien}
}

// Mit: wie Sperre, aber zusätzlich die genannten Formate — etwa „concat"
// für die Liste, die Bobcine beim Zusammenführen selbst schreibt. Die
// Erlaubnis gilt auch für die Dateien, die concat öffnet (FFmpeg reicht
// sie weiter), darum bleiben die Medien dabei.
func Mit(zusaetzlich ...string) []string {
	liste := Medien
	for _, z := range zusaetzlich {
		liste = z + "," + liste
	}
	return []string{"-format_whitelist", liste}
}

// UntertitelDatei: die Angaben vor „-i" für einen Untertitel, der als
// eigene Datei neben dem Film liegt — das Format fest nach der Endung,
// wo sie eindeutig ist, und in jedem Fall nur Textformate.
func UntertitelDatei(pfad string) []string {
	sperre := []string{"-format_whitelist", Untertitel}
	switch strings.ToLower(filepath.Ext(pfad)) {
	case ".ass", ".ssa":
		return append([]string{"-f", "ass"}, sperre...)
	case ".srt":
		return append([]string{"-f", "srt"}, sperre...)
	case ".vtt":
		return append([]string{"-f", "webvtt"}, sperre...)
	}
	// .sub ist mal MicroDVD, mal SubViewer, mal MPL2: FFmpeg soll unter
	// den Textformaten selbst wählen.
	return sperre
}

// Fremd: Meldet ffprobe für eine Datei aus der Mediathek ein Format, das
// auf andere Dateien oder Adressen verweist (eine Abspielliste) oder das
// Bobcine nicht abspielt? Solche Dateien gelten als defekt — auch wenn
// eine ältere FFmpeg-Fassung die Sperre nicht kennt.
func Fremd(formatName string) bool {
	if strings.TrimSpace(formatName) == "" {
		return false
	}
	for _, f := range strings.Split(formatName, ",") {
		switch strings.TrimSpace(f) {
		case "dash", "hls", "applehttp", "concat", "webm_dash_manifest", "image2", "image2pipe",
			"rtsp", "rtp", "sdp", "sap", "ffmetadata", "lavfi", "imf", "mpjpeg", "tedcaptions":
			return true
		}
	}
	return !erlaubt(formatName, Medien)
}

// erlaubt: Steht ein Teil von name in liste? So vergleicht auch FFmpeg
// (av_match_list).
func erlaubt(name, liste string) bool {
	for _, n := range strings.Split(name, ",") {
		for _, l := range strings.Split(liste, ",") {
			if strings.TrimSpace(n) == l {
				return true
			}
		}
	}
	return false
}
