// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

import (
	"context"
	"fmt"
	"sync"
	"time"

	"bobcine/internal/store"
)

var (
	besetzungVersucht sync.Map
	besetzungMu       sync.Mutex
	besetzungAb       string
)

// BesetzungNachholen: Titel, deren Besetzung nur aus der NFO kam (ohne
// Bilder, in der Reihenfolge der Datei), bekommen die Hauptrollen von TMDb
// samt Gesichtern dazu (saveCast, BesetzungZusammen). Höchstens n auf
// einmal; jeder Titel kostet eine Anfrage bei TMDb. Wer bei TMDb auch keine
// Bilder hat, ruht einen Tag.
func (r *Resolver) BesetzungNachholen(ctx context.Context, n int) int {
	if !r.Ready() || r.tmdb == nil || n <= 0 {
		return 0
	}
	besetzungMu.Lock()
	ab := besetzungAb
	besetzungMu.Unlock()
	titel, err := r.st.TitelMitBesetzungOhneBilderAb(ctx, ab, n+200)
	if err != nil {
		return 0
	}
	if len(titel) < n+200 && ab != "" {
		if vorne, err := r.st.TitelMitBesetzungOhneBilderAb(ctx, "", n+200); err == nil {
			titel = append(titel, vorne...)
		}
	}
	fertig, gefragt := 0, 0
	weiterAb := ab
	for _, it := range titel {
		if ctx.Err() != nil || gefragt >= n {
			break
		}
		weiterAb = it.ID
		if wann, schon := besetzungVersucht.Load(it.ID); schon && time.Since(wann.(time.Time)) < 24*time.Hour {
			continue
		}
		besetzungVersucht.Store(it.ID, time.Now())
		src, err := r.st.SourceID(ctx, it.ID, "tmdb")
		if err != nil || src == "" {
			continue
		}
		store.HintergrundWarten(ctx)
		gefragt++
		var c *Candidate
		if it.Kind == "series" {
			c, err = r.tmdb.SeriesDetails(ctx, src)
		} else {
			c, err = r.tmdb.Details(ctx, src)
		}
		if err != nil || len(c.Cast) == 0 {
			continue
		}
		r.saveCast(ctx, it.ID, c)
		fertig++
	}
	besetzungMu.Lock()
	besetzungAb = weiterAb
	besetzungMu.Unlock()
	if fertig > 0 {
		r.st.Log(ctx, "info", "metadaten", fmt.Sprintf("Besetzung von %d Titeln mit Bildern und Hauptrollen von TMDb ergänzt", fertig))
	}
	return fertig
}
