// Lumen — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Lumen-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Fehlende Filme einer Filmreihe (Issue #3).
//
// Was TMDb über eine Sammlung weiss (alle Teile, Erscheinungsdaten,
// Freigaben), liegt hier zwischengespeichert — je TMDb-Sammlung, nicht je
// Reihe in Lumen: Kommt eine Reihe neu zustande (andere Kennung), muss
// TMDb deswegen nicht neu gefragt werden. Gefragt wird höchstens einmal
// pro Woche (api/reihe_fehlend.go); der Zeitpunkt steht in geholt.
//
// An TMDb geht dabei nur die Kennung der Sammlung und der Filme — nichts
// darüber, wer die Reihe geöffnet hat.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// reiheTMDbNachruesten: Stand 19 (store.go). Eine neue Tabelle, nichts
// umzurechnen.
func reiheTMDbNachruesten(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS reihe_tmdb (
	   tmdb_id TEXT PRIMARY KEY,        -- Kennung der Sammlung bei TMDb
	   sprache TEXT NOT NULL DEFAULT '', -- in welcher Sprache geholt
	   geholt  INTEGER NOT NULL,         -- Unix-Sekunden
	   daten   TEXT NOT NULL)            -- die Teile als JSON (api)`)
	return err
}

// ReiheTMDb: der Zwischenspeicher einer TMDb-Sammlung.
type ReiheTMDb struct {
	Sprache string
	Geholt  time.Time
	Daten   string
}

// ReiheTMDbLesen gibt den Zwischenspeicher einer Sammlung — oder nil,
// wenn es noch keinen gibt.
func (s *Store) ReiheTMDbLesen(ctx context.Context, tmdbID string) (*ReiheTMDb, error) {
	var r ReiheTMDb
	var geholt int64
	err := s.db.QueryRowContext(ctx,
		`SELECT sprache, geholt, daten FROM reihe_tmdb WHERE tmdb_id = ?`, tmdbID).
		Scan(&r.Sprache, &geholt, &r.Daten)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Geholt = time.Unix(geholt, 0)
	return &r, nil
}

// ReiheTMDbSchreiben legt ab, was TMDb gerade über eine Sammlung gesagt
// hat.
func (s *Store) ReiheTMDbSchreiben(ctx context.Context, tmdbID, sprache, daten string, geholt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO reihe_tmdb (tmdb_id, sprache, geholt, daten) VALUES (?, ?, ?, ?)
		 ON CONFLICT (tmdb_id) DO UPDATE SET sprache = excluded.sprache, geholt = excluded.geholt,
		                                      daten = excluded.daten`,
		tmdbID, sprache, geholt.Unix(), daten)
	return err
}

// FilmeMitTMDb: zu jeder TMDb-Kennung die Filme der Mediathek, die sie
// tragen — in allen Bibliotheken, ohne Blick auf Rechte. Damit gilt ein
// Film, der irgendwo liegt, nicht als „fehlend": Sonst böte die Reihe
// einem Profil an, sich etwas zu wünschen, das nur in einer Bibliothek
// steht, die es nicht sieht — und der Wunsch verriete das.
func (s *Store) FilmeMitTMDb(ctx context.Context, tmdbIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(tmdbIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT tmdb_id, id FROM item WHERE kind = 'movie' AND tmdb_id IN (`+placeholders(len(tmdbIDs))+`)
		  ORDER BY id`, toAny(tmdbIDs)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tmdb, id string
		if err := rows.Scan(&tmdb, &id); err != nil {
			return nil, err
		}
		out[tmdb] = append(out[tmdb], id)
	}
	return out, rows.Err()
}

// WunschStand: ein Wunsch, wie ihn ein Profil in seiner Liste sieht.
type WunschStand struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// WuenscheZuTMDb: zu jeder TMDb-Kennung (art = movie | series) den Wunsch,
// den dieses Profil hat — eigen oder angeschlossen. Wünsche anderer
// Profile zählen nicht: Wer was wünscht, sieht nur die Verwaltung. Gibt
// es mehrere, gilt der offene vor dem angenommenen vor dem Rest, sonst der
// neueste.
func (s *Store) WuenscheZuTMDb(ctx context.Context, accountID, art string, tmdbIDs []string) (map[string]WunschStand, error) {
	out := map[string]WunschStand{}
	if len(tmdbIDs) == 0 {
		return out, nil
	}
	args := append([]any{art, accountID, accountID}, toAny(tmdbIDs)...)
	rows, err := s.db.QueryContext(ctx,
		`SELECT w.tmdb_id, w.id, w.state FROM wish w
		  WHERE COALESCE(w.art, '') = ?
		    AND (w.account_id = ? OR w.id IN (SELECT wish_id FROM wish_dabei WHERE account_id = ?))
		    AND w.tmdb_id IN (`+placeholders(len(tmdbIDs))+`)
		  ORDER BY w.tmdb_id, CASE w.state WHEN 'open' THEN 0 WHEN 'working' THEN 1 ELSE 2 END,
		           w.created_at DESC, w.rowid DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tmdb string
		var w WunschStand
		if err := rows.Scan(&tmdb, &w.ID, &w.State); err != nil {
			return nil, err
		}
		tmdb = strings.TrimSpace(tmdb)
		if _, da := out[tmdb]; !da {
			out[tmdb] = w
		}
	}
	return out, rows.Err()
}
