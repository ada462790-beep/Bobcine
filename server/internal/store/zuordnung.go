// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Zuordnung: was die Verwaltung über nicht erkannte Titel braucht und was
// das Übernehmen der Zuordnungen aus Emby liest.

import (
	"context"
	"time"
)

// NichtErkannteZuruecksetzen stellt nicht erkannte Filme und Serien
// wieder auf „ausstehend" — nach einer besseren Zuordnung sollen sie
// noch einmal versucht werden. Von Hand zugewiesene sind nie „nicht
// erkannt" und bleiben so unberührt.
func (s *Store) NichtErkannteZuruecksetzen(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE item SET match_state = 'pending'
		 WHERE match_state = 'unmatched' AND kind IN ('movie','series')`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// OffeneZuordnungen sind die Filme und Serien, die (noch) keinen Eintrag
// bei der Quelle haben: nicht erkannt oder noch nicht geprüft. Die nicht
// erkannten zuerst, dann die neusten.
func (s *Store) OffeneZuordnungen(ctx context.Context, limit int) ([]Item, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+itemCols+` FROM item i
		  WHERE i.match_state IN ('unmatched','pending') AND i.kind IN ('movie','series')
		  ORDER BY CASE i.match_state WHEN 'unmatched' THEN 0 ELSE 1 END, i.added_at DESC
		  LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// OffeneZuordnungenZahl zählt, was OffeneZuordnungen ohne Grenze liefern
// würde — getrennt nach nicht erkannt und noch nicht geprüft.
func (s *Store) OffeneZuordnungenZahl(ctx context.Context) (unmatched, pending int) {
	_ = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(sum(match_state = 'unmatched'),0), COALESCE(sum(match_state = 'pending'),0)
		   FROM item WHERE kind IN ('movie','series') AND match_state IN ('unmatched','pending')`).
		Scan(&unmatched, &pending)
	return unmatched, pending
}

// ZuordnungsZustaende nennt für alle Filme und Serien den Zustand der
// Zuordnung (matched, manual, unmatched, pending, lokal).
func (s *Store) ZuordnungsZustaende(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, match_state FROM item WHERE kind IN ('movie','series')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, z string
		if err := rows.Scan(&id, &z); err != nil {
			return nil, err
		}
		out[id] = z
	}
	return out, rows.Err()
}

// SoBehalten: Ein Film oder eine Serie, die TMDb nicht kennt
// („Heimatkrimi" vom BR gibt es nur bei TheTVDB, „Tiger Girl - Die Serie"
// nirgends als Serie), bleibt mit dem Namen aus dem Ordner — samt Staffeln
// und Folgen gilt er als von Hand zugeordnet. Damit fällt er aus „Ohne
// Treffer", kein Durchlauf sucht ihn wieder, und Bild und Beschreibung
// lassen sich unter „Bearbeiten" selbst setzen. Neu laden oder Zuweisen
// geht danach wie bei jedem anderen Titel.
func (s *Store) SoBehalten(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE item SET match_state = 'manual', updated_at = ?2
		  WHERE id IN (`+titelUndKinder+`) AND match_state IN ('unmatched','pending')`, id, time.Now().Unix())
	return err
}
