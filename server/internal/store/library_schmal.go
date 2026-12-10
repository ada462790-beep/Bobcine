// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Schmale Abfragen für den Hausmeister: nur, was er wirklich braucht.
//
// Libraries zählt je Bibliothek die Titel (SELECT count(*) FROM item …).
// Der Hausmeister fragt jede Minute, was fällig ist — dafür reicht die
// Zeile der Bibliothek. Das Zählen ging über den Index der Titel, dessen
// Seiten im Leerlauf aus dem Speicher fallen; jede Minute las Bobcine sie
// dann von der Platte und hielt sie so wach.

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// LibrariesOhneZahl wie Libraries, aber ohne Count (bleibt 0). Liest nur
// die Tabelle library.
func (s *Store) LibrariesOhneZahl(ctx context.Context) ([]Library, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, kind, path, language, scanned_at,
		        scan_interval_min, COALESCE(scan_at, ''), COALESCE(last_result, '')
		   FROM library`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Library{}
	for rows.Next() {
		var l Library
		var scanned sql.NullInt64
		var ergebnis string
		if err := rows.Scan(&l.ID, &l.Name, &l.Kind, &l.Path, &l.Language, &scanned,
			&l.IntervalMin, &l.ScanAt, &ergebnis); err != nil {
			return nil, err
		}
		if scanned.Valid {
			t := time.Unix(scanned.Int64, 0)
			l.ScannedAt = &t
		}
		if ergebnis != "" {
			var e ScanErgebnis
			if json.Unmarshal([]byte(ergebnis), &e) == nil {
				l.LastResult = &e
			}
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	nachNamenSortieren(out, func(l *Library) string { return l.Name }, func(l *Library) string { return l.ID }, nil)
	return out, nil
}

// FaelligSeit sagt, ob die Bibliothek nach ihrem Plan wieder fällig wäre,
// wenn der letzte Durchlauf um seit gewesen wäre — für den Rückzug des
// Hausmeisters nach gescheiterten Versuchen: „frühestens zur nächsten
// regulären Planzeit nach dem letzten Versuch".
func FaelligSeit(l Library, seit, jetzt time.Time) bool {
	l.ScannedAt = &seit
	return faellig(l, jetzt)
}

// ItemKennungen liefert die Kennungen aller Titel (Filme, Serien, Staffeln,
// Folgen) als Menge — für das Aufräumen verwaister Bilder, statt je Datei
// einzeln nachzufragen.
func (s *Store) ItemKennungen(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM item`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]struct{}{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = struct{}{}
	}
	return out, rows.Err()
}
