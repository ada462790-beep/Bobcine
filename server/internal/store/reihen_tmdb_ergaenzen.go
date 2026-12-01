// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Filme, die laut TMDb zu einer Sammlung gehören, stehen in deren Reihe —
// auch wenn sie selbst keiner Reihe zugeordnet sind.
//
// Beispiel: Cars 2 und Cars 3 kamen über eine Emby-Sammlung in die Reihe,
// Cars 1 hatte in seiner NFO keine Sammlung. TMDb zählt ihn aber zur
// Sammlung „Cars“, und er liegt in der Mediathek. Bisher fehlte er in der
// Reihe ganz: Er war ja da, galt also nicht als „fehlend“ — und gehörte
// trotzdem keiner Reihe an.
//
// Grundlage ist der Zwischenspeicher reihe_tmdb (höchstens wöchentlich von
// TMDb geholt); hier wird nichts nachgefragt. Aufgelöste Reihen bekommen
// nichts dazu.

import (
	"context"
	"encoding/json"
	"strconv"
)

func (s *Store) reihenAusTMDbErgaenzen(ctx context.Context, gruppen []Reihe) error {
	alle, err := s.ReihenTMDbAlle(ctx)
	if err != nil || len(alle) == 0 {
		return err
	}
	// Sammlung → TMDb-Kennungen ihrer Filme.
	teileVon := map[string][]string{}
	var kennungen []string
	gesehen := map[string]bool{}
	for i := range gruppen {
		g := &gruppen[i]
		samml := g.TMDbSammlung()
		if g.Hidden || samml == "" {
			continue
		}
		if _, da := teileVon[samml]; da {
			continue
		}
		daten, da := alle[samml]
		if !da {
			continue
		}
		var teile []struct {
			TMDbID int `json:"tmdbId"`
		}
		if json.Unmarshal([]byte(daten), &teile) != nil {
			continue
		}
		ids := make([]string, 0, len(teile))
		for _, t := range teile {
			if t.TMDbID <= 0 {
				continue
			}
			k := strconv.Itoa(t.TMDbID)
			ids = append(ids, k)
			if !gesehen[k] {
				gesehen[k] = true
				kennungen = append(kennungen, k)
			}
		}
		teileVon[samml] = ids
	}
	if len(kennungen) == 0 {
		return nil
	}
	inMediathek, err := s.FilmeMitTMDb(ctx, kennungen)
	if err != nil {
		return err
	}
	for i := range gruppen {
		g := &gruppen[i]
		ids := teileVon[g.TMDbSammlung()]
		if g.Hidden || len(ids) == 0 {
			continue
		}
		drin := make(map[string]bool, len(g.ItemIDs))
		for _, id := range g.ItemIDs {
			drin[id] = true
		}
		var neu []string
		for _, k := range ids {
			for _, id := range inMediathek[k] {
				if !drin[id] {
					drin[id] = true
					neu = append(neu, id)
				}
			}
		}
		if len(neu) == 0 {
			continue
		}
		alleIDs := append(append([]string{}, g.ItemIDs...), neu...)
		geordnet, err := s.nachErscheinen(ctx, alleIDs)
		if err != nil {
			return err
		}
		g.ItemIDs = geordnet
	}
	return nil
}

// nachErscheinen ordnet Filme wie die Reihen sonst auch (reihenOrdnung).
func (s *Store) nachErscheinen(ctx context.Context, ids []string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id FROM item i WHERE i.id IN (`+placeholders(len(ids))+`) ORDER BY `+reihenOrdnung, toAny(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0, len(ids))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
