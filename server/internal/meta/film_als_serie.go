// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

// Eine Serie mit den Angaben eines Films. Manches gibt es bei TMDb nur als
// Film, obwohl es als Serie lief: „Tiger Girl – Die Serie" (rbb 2019, die
// Fassung des Kinofilms in Folgen), „Die Ermittlung" (2024, im Fernsehen in
// Teilen). Dann bekommt die Serie Poster, Hintergrund, Beschreibung,
// Genres, Besetzung und Wertung des Films; Staffeln und Folgen behalten die
// Namen aus den Dateien. Gemerkt wird die Kennung in eigener Tabelle
// (store.FilmFuerSerie) — nicht in tmdb_id, denn darüber suchten die Folgen
// bei TMDb eine Serie, die es nicht gibt.

import (
	"context"
	"strings"

	"bobcine/internal/store"
)

// filmPraefix kennzeichnet eine Film-Kennung für eine Serie: „film:12345"
// (Zuweisen, Suche, ID eingeben).
const filmPraefix = "film:"

// FilmFuerSerie sagt, ob eine Kennung aus der Suche ein Film für eine Serie
// ist (für die Oberfläche: „Film").
func FilmFuerSerie(sourceID string) bool { return strings.HasPrefix(sourceID, filmPraefix) }

// filmAlsSerie hängt eine Serie an einen Film.
func (r *Resolver) filmAlsSerie(ctx context.Context, it *store.Item, filmID string, vonHand bool) error {
	if err := tmdbKennung(filmID); err != nil {
		return err
	}
	full, err := r.tmdb.Details(ctx, filmID)
	if err != nil {
		return err
	}
	// Der Name aus dem Ordner bleibt („Tiger Girl - Die Serie"), ebenso die
	// Laufzeit (die einer Folge, nicht die des ganzen Films).
	titel, laufzeit := it.Title, it.RuntimeMS
	r.apply(it, full)
	it.Title, it.RuntimeMS = titel, laufzeit
	r.uebersetzungAusSpeicher(ctx, it)
	tomaten := r.wertungenHolen(ctx, it, full.IMDbID)
	it.MatchState = "matched"
	if vonHand {
		it.MatchState = "manual"
	}
	if err := r.st.UpsertItem(ctx, it); err != nil {
		return err
	}
	grundVergessen(it.ID)
	r.vormerkungErledigt(ctx, it.ID)
	if tomaten > -2 {
		_ = r.st.TomatenSetzen(ctx, it.ID, tomaten)
	}
	r.tmdbWertungMerken(ctx, it.ID, full)
	if err := r.st.FilmFuerSerieSetzen(ctx, it.ID, filmID); err != nil {
		return err
	}
	// Staffeln und Folgen suchen bei TMDb nichts: Es gibt dort keine Serie.
	if err := r.st.SoBehalten(ctx, it.ID); err != nil {
		return err
	}
	if !vonHand {
		// SoBehalten stellt auch die Serie auf „von Hand" — automatisch
		// erkannt bleibt sie „erkannt".
		it.MatchState = "matched"
		_ = r.st.UpsertItem(ctx, it)
	}
	return r.saveArtwork(ctx, it.ID, full)
}

// filmStattSerie: Für eine Serie fand die Suche keine Serie. Gibt es genau
// einen Film mit demselben Titel aus demselben Jahr, ist es dieser („Die
// Ermittlung" 2024). Sonst "" — dann bleibt sie „nicht erkannt".
func (r *Resolver) filmStattSerie(ctx context.Context, it *store.Item) string {
	if it.Year == 0 || r.tmdb == nil {
		return ""
	}
	varianten := Suchvarianten(it.Title)
	var treffer string
	for _, v := range varianten {
		if !v.Gleichwertig {
			continue
		}
		cands, err := r.suchen(ctx, "movie", v.Text, it.Year)
		if err != nil {
			return ""
		}
		for _, c := range cands {
			if c.Year != it.Year || normalize(c.Title) != normalize(v.Text) && normalize(c.Original) != normalize(v.Text) {
				continue
			}
			if treffer != "" && treffer != c.SourceID {
				return "" // zwei Filme: lieber von Hand
			}
			treffer = c.SourceID
		}
		if treffer != "" {
			return treffer
		}
	}
	return ""
}
