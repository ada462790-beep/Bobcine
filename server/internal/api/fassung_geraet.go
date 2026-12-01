// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

// Welche Fassung „Ansehen" ohne ausdrückliche Wahl spielt.
//
// Die Apps nehmen je Teil die erste Datei aus GET /items/{id}. Ohne Angabe
// ist das die vom Besitzer gewählte Fassung, sonst die mit der höchsten
// Auflösung (store.FilesFor). Meldet das Gerät dort seine Fähigkeiten
// (dieselben Angaben wie beim Strom: codecs, containers, audio, maxHeight,
// maxBitrate), kommt — falls der Besitzer keine Fassung gewählt hat — eine
// Fassung nach vorn, deren Bild nicht neu gerechnet werden muss (direkt
// oder nur umgepackt, etwa H.264 in MKV statt HEVC für einen Browser ohne
// HEVC). Gewählt werden kann jede Fassung trotzdem, auch ohne Verwaltung:
// Die Stromrouten nehmen jede Datei eines sichtbaren Titels.

import (
	"net/http"
	"sort"

	"bobcine/internal/store"
	"bobcine/internal/stream"
)

// fassungenFuerGeraet ordnet die Dateien je Teil so, dass die erste ohne
// Neurechnen des Bildes auskommt. Gilt nur, wenn die Anfrage Fähigkeiten
// mitschickt; eine gewählte Fassung (Bevorzugt) bleibt vorn, defekte und
// fehlende Dateien bleiben hinten. Sonst bleibt die Reihenfolge, wie sie
// ist (stabil sortiert).
func (s *Server) fassungenFuerGeraet(r *http.Request, files []store.MediaFile) {
	if !r.URL.Query().Has("codecs") || len(files) < 2 {
		return
	}
	dev := deviceFromQuery(r)
	grenze := bitrateLimit(r, s)
	for a := 0; a < len(files); {
		b := a + 1
		for b < len(files) && files[b].PartNo == files[a].PartNo {
			b++
		}
		fassungenOrdnen(files[a:b], dev, grenze)
		a = b
	}
}

// fassungenOrdnen ordnet die Fassungen eines Teils (siehe oben).
func fassungenOrdnen(teil []store.MediaFile, dev stream.Device, grenze int) {
	if len(teil) < 2 {
		return
	}
	for _, f := range teil {
		if f.Bevorzugt {
			return
		}
	}
	stufe := func(f *store.MediaFile) int {
		if f.Defekt != "" || f.Missing {
			return 2
		}
		info := stream.FileInfo(f.VideoCodec, f.Container, f.Height, dateiBitrate(f), f.HDR)
		if ton := ersteTonspur(f); ton != "" {
			info = info.MitTon(ton)
		}
		p := stream.Decide(info, dev, grenze)
		if p.Direct || p.VideoCodec == "copy" {
			return 0
		}
		return 1
	}
	st := make(map[string]int, len(teil))
	for i := range teil {
		st[teil[i].ID] = stufe(&teil[i])
	}
	sort.SliceStable(teil, func(i, j int) bool { return st[teil[i].ID] < st[teil[j].ID] })
}

// ersteTonspur: der Codec der ersten Tonspur — die nimmt der Server, wenn
// nichts gewählt ist.
func ersteTonspur(f *store.MediaFile) string {
	for _, t := range f.Spuren {
		if t.Kind == "audio" {
			return t.Codec
		}
	}
	return ""
}
