// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

import (
	"context"

	"bobcine/internal/store"
)

// laufzeitHoechstens: so viele gleich gute Treffer werden höchstens im
// Einzelnen nachgeschlagen (je eine Anfrage bei TMDb).
const laufzeitHoechstens = 4

// laufzeitEntscheidet: Mehrere Filme passen nach Titel und Jahr gleich gut
// („Cora" gibt es 2024 zweimal). Dann entscheidet die Laufzeit der Datei —
// aber nur, wenn genau einer auf wenige Minuten passt. Gibt die Einzelheiten
// des Treffers zurück oder nil.
func (r *Resolver) laufzeitEntscheidet(ctx context.Context, it *store.Item) *Candidate {
	if r.tmdb == nil || it.Kind != "movie" {
		return nil
	}
	dauer := dateiDauer(ctx, r.st, it.ID)
	if dauer < 20*60_000 {
		return nil
	}
	cands, err := r.Kandidaten(ctx, "movie", it.Title, it.Year)
	if err != nil || len(cands) < 2 {
		return nil
	}
	varianten := Suchvarianten(it.Title)
	var passend []*Candidate
	gefragt := 0
	for i := range cands {
		if ScoreVarianten(varianten, it.Year, cands[i]) < minSure {
			continue
		}
		if gefragt >= laufzeitHoechstens {
			return nil // zu viele gleich gute — lieber von Hand
		}
		gefragt++
		d, err := r.tmdb.Details(ctx, cands[i].SourceID)
		if err != nil || d.RuntimeMS <= 0 {
			continue
		}
		if laufzeitPasst(dauer, d.RuntimeMS) {
			passend = append(passend, d)
		}
	}
	if gefragt < 2 || len(passend) != 1 {
		return nil
	}
	return passend[0]
}

// laufzeitPasst: Datei und Angabe von TMDb liegen höchstens 4 Minuten oder
// 6 % auseinander (Abspann, PAL-Beschleunigung).
func laufzeitPasst(datei, tmdb int64) bool {
	d := datei - tmdb
	if d < 0 {
		d = -d
	}
	return d <= max(4*60_000, tmdb*6/100)
}

// dateiDauer: die Laufzeit der längsten vorhandenen Datei eines Titels.
func dateiDauer(ctx context.Context, st *store.Store, itemID string) int64 {
	files, err := st.FilesFor(ctx, itemID)
	if err != nil {
		return 0
	}
	var best int64
	for _, f := range files {
		if !f.Missing && f.DurationMS > best {
			best = f.DurationMS
		}
	}
	return best
}
