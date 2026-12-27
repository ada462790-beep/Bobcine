// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Downloads für Geräte, die die Originaldatei ohne Server nicht spielen.
//
// Der Player von Apple öffnet nur MP4 und Verwandte; die meisten Filme
// liegen aber als MKV da. Beim Streamen packt der Server sie um — ein
// Download muss vorher in den richtigen Behälter. Meldet ein Gerät bei
// GET /items/{id}/download/info und POST /downloads seine Fähigkeiten
// (dieselben Angaben wie beim Strom: codecs, containers, audio, hdr),
// kommt darum zu den kleineren Stufen eine dazu:
//
//   - „original-mp4": Das Bild bleibt, wie es ist, nur der Behälter wird
//     MP4. Ton, den das Gerät kann, bleibt auch; sonst wird er AAC.
//   - Kann das Gerät das Bildformat nicht (MPEG-4, VC-1, AV1 …): eine
//     neu gerechnete Stufe in derselben Auflösung (höchstens 1080p), auch
//     wenn sie nicht kleiner wird als das Original.
//
// Ob es das Bild kann, entscheidet dieselbe Regel wie beim Streamen
// (stream.Decide). Ein Gerät, das nichts meldet (Android, Windows, Browser,
// ältere Apps), bekommt dieselben Stufen wie immer.

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"bobcine/internal/formate"
	"bobcine/internal/store"
	"bobcine/internal/stream"
)

// dlUmgepackt: die Kennung der Stufe „Original, als MP4".
const dlUmgepackt = "original-mp4"

// dlTon: was mit einer Tonspur beim Umpacken geschieht.
type dlTon struct {
	Index   int
	Kopie   bool
	Kanaele int // nur, wenn sie gewandelt wird
}

// dlGeraet liest, was das Gerät ohne Server spielt; nil, wenn es nichts
// meldet. „hls" zählt nicht: Das liefert nur der Server. Auch keine Grenze
// für die Höhe — wer das Original will, bekommt es in voller Auflösung.
func dlGeraet(r *http.Request) *stream.Device {
	q := r.URL.Query()
	if !q.Has("codecs") || !q.Has("containers") {
		return nil
	}
	dev := deviceFromQuery(r)
	dev.MaxHeight, dev.MaxBitrate = 0, 0
	dev.Containers = slices.DeleteFunc(slices.Clone(dev.Containers), func(c string) bool {
		return strings.EqualFold(c, "hls")
	})
	return &dev
}

// dlErgaenzung: was ein bestimmtes Gerät zu einer Datei zusätzlich braucht.
type dlErgaenzung struct {
	// Bekannt: Die Datei ist ausgemessen, Spielbar gilt.
	Bekannt  bool
	Spielbar bool
	Stufe    *dlStufe // nil: nichts Zusätzliches
	Kopie    bool     // das Bild bleibt, wie es ist
	Groesse  int64    // Schätzung der Kopie
}

// dlErgaenzen entscheidet, ob das Gerät die Datei ohne Server spielt, und
// wenn nicht, welche Stufe das Original ersetzt. grenze: so viel Platz
// dürfen vorbereitete Dateien belegen; was nie hineinpasst, wird nicht
// angeboten.
func dlErgaenzen(f *store.MediaFile, spuren []store.Track, dev *stream.Device, grenze int64) dlErgaenzung {
	if dev == nil || f.VideoCodec == "" {
		return dlErgaenzung{}
	}
	info := stream.FileInfo(f.VideoCodec, f.Container, f.Height, dateiBitrate(f), f.HDR)
	for _, t := range spuren {
		if t.Kind == "audio" && !t.External {
			info = info.MitTon(t.Codec) // die erste, wie beim Streamen
			break
		}
	}
	plan := stream.Decide(info, *dev, 0)
	e := dlErgaenzung{Bekannt: true, Spielbar: plan.Direct}
	switch {
	case plan.Direct:
	case plan.VideoCodec == "copy":
		if n := dlKopieGroesse(f, dlTonspuren(spuren, *dev)); n > 0 && n <= grenze {
			e.Stufe, e.Kopie, e.Groesse = &dlStufe{ID: dlUmgepackt, Hoehe: f.Height}, true, n
		}
	default:
		if st := dlErsatz(f); st != nil && dlSchaetzung(st.HEVC, f) > 0 && dlSchaetzung(st.HEVC, f) <= grenze {
			e.Stufe = st
		}
	}
	return e
}

// dlErsatz: eine neu gerechnete Stufe in der Auflösung der Datei,
// höchstens 1080p. Zwischen den festen Stufen (dlStufen) richtet sich die
// Bitrate nach der Bildfläche; mehr als das Doppelte der Quelle bringt nichts.
func dlErsatz(f *store.MediaFile) *dlStufe {
	hoehe := min(dlKlasse(f), dlStufen[0].Hoehe)
	if hoehe <= 0 {
		return nil
	}
	st := dlStufen[0]
	for _, s := range dlStufen {
		if hoehe <= s.Hoehe+8 {
			st = s
		}
	}
	if hoehe < st.Hoehe-8 {
		anteil := float64(hoehe*hoehe) / float64(st.Hoehe*st.Hoehe)
		st = dlStufe{ID: strconv.Itoa(hoehe) + "p", Hoehe: hoehe,
			H264: int(float64(st.H264) * anteil), HEVC: int(float64(st.HEVC) * anteil)}
	}
	const mindestens = 400_000
	if quelle := dateiBitrate(f); quelle > 0 {
		st.H264, st.HEVC = min(st.H264, 2*quelle), min(st.HEVC, 2*quelle)
	}
	st.H264, st.HEVC = max(st.H264, mindestens), max(st.HEVC, mindestens)
	return &st
}

// dlTonspuren: alle Tonspuren der Datei, wie bei den übrigen Stufen. Was
// das Gerät kann, bleibt unverändert (stream.TonKopierbar), der Rest wird
// AAC — in 5.1 für ein Gerät mit Mehrkanalton, wie beim Streamen.
func dlTonspuren(spuren []store.Track, dev stream.Device) []dlTon {
	mehrkanal := stream.TonKopierbar("ac3", dev) || stream.TonKopierbar("eac3", dev)
	var raus []dlTon
	for _, t := range spuren {
		if t.Kind != "audio" || t.External {
			continue
		}
		d := dlTon{Index: t.Index, Kopie: stream.TonKopierbar(t.Codec, dev)}
		if !d.Kopie {
			d.Kanaele = 2
			if mehrkanal && t.Channels >= 6 {
				d.Kanaele = 6
			}
		}
		raus = append(raus, d)
	}
	return raus
}

func dlTonRate(kanaele int) int {
	if kanaele == 6 {
		return 384_000
	}
	return dlTonBitrate
}

// dlKopieGroesse: so gross wie das Original; gewandelter Ton kommt dazu.
// Eher zu viel als zu wenig — an der Schätzung hängt die Grenze für FFmpeg.
// 0, wenn sich nichts schätzen lässt.
func dlKopieGroesse(f *store.MediaFile, ton []dlTon) int64 {
	dauer := dlDauerMS(f)
	n := f.SizeBytes
	if n <= 0 {
		n = int64(dateiBitrate(f)) * dauer / 1000 / 8
	}
	if n <= 0 {
		return 0
	}
	for _, t := range ton {
		if !t.Kopie {
			n += int64(dlTonRate(t.Kanaele)) * dauer / 1000 / 8
		}
	}
	return n
}

// downloadStufenFuer: downloadStufen, ergänzt um das, was dieses Gerät
// braucht. Ohne gemeldete Fähigkeiten dasselbe wie downloadStufen.
func downloadStufenFuer(f *store.MediaFile, spuren []store.Track, dev *stream.Device, grenze int64) []dlStufeInfo {
	raus := downloadStufen(f)
	e := dlErgaenzen(f, spuren, dev, grenze)
	if e.Bekannt {
		raus[0].Spielbar = &e.Spielbar
	}
	if e.Stufe == nil {
		return raus
	}
	neu := dlStufeInfo{ID: e.Stufe.ID, Hoehe: e.Stufe.Hoehe}
	if e.Kopie {
		neu.Bitrate, neu.Groesse = dateiBitrate(f), e.Groesse
	} else {
		if slices.ContainsFunc(raus[1:], func(s dlStufeInfo) bool { return s.ID == e.Stufe.ID }) {
			return raus // gibt es schon, weil sie kleiner wird
		}
		neu.Bitrate = e.Stufe.H264
		neu.Groesse, neu.GroesseHEVC = dlSchaetzung(e.Stufe.H264, f), dlSchaetzung(e.Stufe.HEVC, f)
	}
	return slices.Insert(raus, 1, neu)
}

// dlStufeWaehlenFuer: wie dlStufeWaehlen, samt der Stufe für dieses Gerät.
// kopie: Das Bild wird nicht neu gerechnet.
func dlStufeWaehlenFuer(f *store.MediaFile, spuren []store.Track, dev *stream.Device, grenze int64, id string) (st *dlStufe, kopie bool) {
	if st := dlStufeWaehlen(f, id); st != nil {
		return st, false
	}
	if e := dlErgaenzen(f, spuren, dev, grenze); e.Stufe != nil && e.Stufe.ID == id {
		return e.Stufe, e.Kopie
	}
	return nil, false
}

// dlKopieArgs baut den Aufruf fürs Umpacken: Bild kopieren, Ton nach
// a.Ton, keine Untertitel (wie bei den übrigen Stufen in MP4).
func (s *Server) dlKopieArgs(a *dlAuftrag, f *store.MediaFile, ziel string) []string {
	var indizes []int
	for _, t := range a.Ton {
		indizes = append(indizes, t.Index)
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	args = append(args, stream.Eingang(f.Path)...)
	args = append(args, s.ff.EingangWeite(f.Path, indizes...)...)
	args = append(args, formate.Sperre()...)
	args = append(args, "-i", f.Path, "-map", "0:v:0", "-c:v", "copy")
	if strings.EqualFold(f.VideoCodec, "hevc") {
		// Apple will HEVC als „hvc1", sonst bleibt das Bild schwarz.
		args = append(args, "-tag:v", "hvc1")
	}
	// Alles Übrige der Datei bleibt draussen, die Sprache der Tonspuren
	// nicht: Ohne sie hiessen im Player alle gleich.
	args = append(args, "-map_metadata", "-1")
	if len(a.Ton) == 0 {
		args = append(args, "-map", "0:a?", "-c:a", "aac", "-b:a", strconv.Itoa(dlTonBitrate/1000)+"k", "-ac", "2")
	}
	for i, t := range a.Ton {
		n := strconv.Itoa(i)
		args = append(args, "-map", "0:"+strconv.Itoa(t.Index),
			"-map_metadata:s:a:"+n, "0:s:"+strconv.Itoa(t.Index))
		if t.Kopie {
			args = append(args, "-c:a:"+n, "copy")
		} else {
			args = append(args, "-c:a:"+n, "aac", "-b:a:"+n, strconv.Itoa(dlTonRate(t.Kanaele)/1000)+"k",
				"-ac:a:"+n, strconv.Itoa(t.Kanaele))
		}
	}
	args = append(args, "-max_muxing_queue_size", "4096", "-movflags", "+faststart", "-f", "mp4")
	if a.geschaetzt > 0 {
		args = append(args, "-fs", strconv.FormatInt(dlHoechstGroesse(a.geschaetzt), 10))
	}
	return append(args, "-progress", "pipe:1", "-nostats", "-y", ziel)
}
