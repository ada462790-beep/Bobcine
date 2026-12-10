// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"context"
	"database/sql"
	"errors"
)

// FilmFuerSerieSetzen merkt sich, dass eine Serie die Angaben eines Films
// trägt, und vergisst eine bisherige Serien-Kennung.
func (s *Store) FilmFuerSerieSetzen(ctx context.Context, itemID, tmdb string) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		if _, err := t.ExecContext(ctx,
			`INSERT INTO film_fuer_serie (item_id, tmdb) VALUES (?, ?)
			 ON CONFLICT (item_id) DO UPDATE SET tmdb = excluded.tmdb`, itemID, tmdb); err != nil {
			return err
		}
		_, err := t.ExecContext(ctx, `UPDATE item SET tmdb_id = NULL, tvdb_id = NULL WHERE id = ?`, itemID)
		return err
	})
}

// FilmFuerSerie: die Kennung des Films einer Serie ("" = keiner).
func (s *Store) FilmFuerSerie(ctx context.Context, itemID string) string {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT tmdb FROM film_fuer_serie WHERE item_id = ?`, itemID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	return id
}

// FilmFuerSerieWeg: Die Serie hängt wieder an einer Serie (oder an nichts).
func (s *Store) FilmFuerSerieWeg(ctx context.Context, itemID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM film_fuer_serie WHERE item_id = ?`, itemID)
	return err
}
