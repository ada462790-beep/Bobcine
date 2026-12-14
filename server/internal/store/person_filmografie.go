// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Die Filmografie einer Person (Issue #9).
//
// Was TMDb über die Rollen einer Person weiss, liegt hier
// zwischengespeichert — je Kennung der Person bei TMDb. Gefragt wird nur,
// wenn jemand die Personenseite öffnet, und höchstens einmal pro Woche
// (api/person_filmografie.go); kein Durchgang im Hintergrund weckt dafür
// die Platten.

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// personFilmografieNachruesten legt den Zwischenspeicher an. Eine neue
// Tabelle, nichts umzurechnen — darum ohne eigenen Schema-Stand.
func personFilmografieNachruesten(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS person_filmografie (
	   tmdb_person TEXT PRIMARY KEY,        -- Kennung der Person bei TMDb
	   sprache     TEXT NOT NULL DEFAULT '', -- in welcher Sprache geholt
	   geholt      INTEGER NOT NULL,         -- Unix-Sekunden
	   daten       TEXT NOT NULL)            -- die Titel als JSON (api)`)
	return err
}

// PersonFilmografie: der Zwischenspeicher einer Filmografie.
type PersonFilmografie struct {
	Sprache string
	Geholt  time.Time
	Daten   string
}

// PersonFilmografieLesen gibt den Zwischenspeicher — oder nil, wenn es
// noch keinen gibt.
func (s *Store) PersonFilmografieLesen(ctx context.Context, tmdbPerson string) (*PersonFilmografie, error) {
	var p PersonFilmografie
	var geholt int64
	err := s.db.QueryRowContext(ctx,
		`SELECT sprache, geholt, daten FROM person_filmografie WHERE tmdb_person = ?`, tmdbPerson).
		Scan(&p.Sprache, &geholt, &p.Daten)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Geholt = time.Unix(geholt, 0)
	return &p, nil
}

// PersonFilmografieSchreiben legt ab, was TMDb gesagt hat. Wie bei den
// Reihen rückt das keinen Stand weiter: Die Personenseite rechnet bei
// jedem Aufruf frisch.
func (s *Store) PersonFilmografieSchreiben(ctx context.Context, tmdbPerson, sprache, daten string, geholt time.Time) error {
	_, err := s.db.ExecContext(OhneStand(ctx),
		`INSERT INTO person_filmografie (tmdb_person, sprache, geholt, daten) VALUES (?, ?, ?, ?)
		 ON CONFLICT (tmdb_person) DO UPDATE SET sprache = excluded.sprache, geholt = excluded.geholt,
		                                         daten = excluded.daten`,
		tmdbPerson, sprache, geholt.Unix(), daten)
	return err
}

// PersonFilmografieDaten ersetzt nur die Titel, ohne den Zeitpunkt des
// Holens zu ändern (nachgetragene Freigaben).
func (s *Store) PersonFilmografieDaten(ctx context.Context, tmdbPerson, daten string) error {
	_, err := s.db.ExecContext(OhneStand(ctx),
		`UPDATE person_filmografie SET daten = ? WHERE tmdb_person = ?`, daten, tmdbPerson)
	return err
}

// TitelZuTMDb: zu jeder Kennung die Titel der Mediathek, die sie tragen —
// in allen Bibliotheken, ohne Blick auf Rechte (wie FilmeMitTMDb).
// Schlüssel ist „movie:123" bzw. „series:456". Ein Film, der als Serie
// eingeordnet ist (film_fuer_serie), zählt als vorhandener Film.
func (s *Store) TitelZuTMDb(ctx context.Context, filme, serien []string) (map[string][]string, error) {
	out := map[string][]string{}
	lesen := func(q string, args []any) error {
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var art, tmdb, id string
			if err := rows.Scan(&art, &tmdb, &id); err != nil {
				return err
			}
			k := art + ":" + tmdb
			if !enthalten(out[k], id) {
				out[k] = append(out[k], id)
			}
		}
		return rows.Err()
	}
	// In Stücken: SQLite nimmt nicht beliebig viele Platzhalter.
	const stueck = 400
	for a := 0; a < len(filme); a += stueck {
		teil := toAny(filme[a:min(a+stueck, len(filme))])
		if err := lesen(`SELECT 'movie', tmdb_id, id FROM item WHERE kind = 'movie'
		                   AND tmdb_id IN (`+placeholders(len(teil))+`) ORDER BY id`, teil); err != nil {
			return nil, err
		}
		if err := lesen(`SELECT 'movie', f.tmdb, f.item_id FROM film_fuer_serie f
		                   WHERE f.tmdb IN (`+placeholders(len(teil))+`) ORDER BY f.item_id`, teil); err != nil {
			return nil, err
		}
	}
	for a := 0; a < len(serien); a += stueck {
		teil := toAny(serien[a:min(a+stueck, len(serien))])
		if err := lesen(`SELECT 'series', tmdb_id, id FROM item WHERE kind = 'series'
		                   AND tmdb_id IN (`+placeholders(len(teil))+`) ORDER BY id`, teil); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func enthalten(liste []string, s string) bool {
	for _, x := range liste {
		if x == s {
			return true
		}
	}
	return false
}
