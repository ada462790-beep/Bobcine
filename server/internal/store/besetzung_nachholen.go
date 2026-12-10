// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import "context"

// TitelMitBesetzungOhneBilderAb: zugeordnete Filme und Serien mit einer
// NFO, deren Besetzung kein einziges Bild hat — die Besetzung stammt dann
// aus der NFO allein (Reihenfolge der Datei, Bilder nur als Adressen im
// Netz). meta.BesetzungNachholen legt sie mit TMDb zusammen. Von Hand
// gepflegte Besetzung (Sperre) bleibt. Seitenweise nach Kennung ab ab.
func (s *Store) TitelMitBesetzungOhneBilderAb(ctx context.Context, ab string, limit int) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+itemCols+` FROM item i
		  WHERE i.kind IN ('movie','series') AND i.match_state IN ('matched','manual')
		    AND COALESCE(i.tmdb_id,'') != '' AND i.id > ?
		    AND EXISTS (SELECT 1 FROM lokal_nfo n WHERE n.item_id = i.id)
		    AND EXISTS (SELECT 1 FROM besetzung b WHERE b.item_id = i.id)
		    AND NOT EXISTS (SELECT 1 FROM besetzung b WHERE b.item_id = i.id AND COALESCE(b.bild,'') != '')
		    AND NOT EXISTS (SELECT 1 FROM feld_sperre fs WHERE fs.item_id = i.id AND fs.feld = ?)
		  ORDER BY i.id
		  LIMIT ?`, ab, FeldBesetzung, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}
