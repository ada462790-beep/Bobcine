// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Umgewandelte Dateien: „Folge.avi" fehlt, daneben liegt „Folge.mkv".
//
// Auf dem NAS eines Besitzers standen über 4000 fehlende AVI-Dateien unter
// Aufräumen, jede mit „Endgültig entfernen" — umgewandelt in MKV, die MKV
// lag daneben. Die Umbenennung erkennt der Durchlauf nur bei gleicher
// Grösse (scan/umbenannt.go), und beim Umwandeln ändert sie sich immer.
// Den Ersatz sucht FehlendeMitErsatzAustragen nur im selben Titel; die
// alten Zeilen hingen aber oft an einem früher falsch erkannten Titel
// („Chuck (2007)" als „Chuck's Day Off"), die MKV an der richtigen Serie.
//
// Gleicher Ordner, gleicher Name, nur eine andere Endung: Das ist dieselbe
// Folge bzw. derselbe Film. Die alte Zeile geht, Stand, Merkliste und
// Bewertung wandern zum Titel der neuen Datei — der ist mit den heutigen
// Regeln erkannt. Eine abgehängte Platte kann das nicht vortäuschen: Die
// neue Datei liegt ja im selben Ordner und ist da.

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
)

// umgewandeltVon sucht zur (fehlenden) Datei pfad eine vorhandene Datei im
// selben Ordner mit demselben Namen und einer anderen Endung. Eindeutig
// oder gar nicht: Liegen zwei daneben, bleibt es beim Alten.
func umgewandeltVon(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, pfad string) (id, neuPfad string, err error) {
	ext := filepath.Ext(pfad)
	if ext == "" {
		return "", "", nil
	}
	stamm := strings.TrimSuffix(pfad, ext)
	// Alles, was mit „stamm." beginnt: '/' folgt in ASCII direkt auf '.',
	// so nutzt die Abfrage den Index auf path.
	rows, err := q.QueryContext(ctx,
		`SELECT id, path FROM media_file WHERE path >= ? AND path < ? AND missing_since IS NULL`,
		stamm+".", stamm+"/")
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var fid, p string
		if err := rows.Scan(&fid, &p); err != nil {
			return "", "", err
		}
		rest := strings.TrimPrefix(p, stamm+".")
		if p == pfad || rest == "" || strings.ContainsAny(rest, `./\`) {
			continue // „Folge.de.mkv" oder ein Unterordner: nicht dieselbe
		}
		n++
		id, neuPfad = fid, p
	}
	if n != 1 {
		return "", "", rows.Err()
	}
	return id, neuPfad, rows.Err()
}

// UmgewandeltErsatz: Pfad der umgewandelten Datei zu einer fehlenden
// ("" = keine) — für die Liste unter Aufräumen.
func (s *Store) UmgewandeltErsatz(ctx context.Context, pfad string) string {
	_, p, _ := umgewandeltVon(ctx, s.db, pfad)
	return p
}

// UmgewandelteAustragen trägt in einer Mediathek die fehlenden Dateien
// aus, die umgewandelt neben sich liegen, und hängt das Persönliche an den
// Titel der neuen Datei. Zurück: wie viele.
func (s *Store) UmgewandelteAustragen(ctx context.Context, libID string) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.path FROM media_file f JOIN item i ON i.id = f.item_id
		  WHERE i.library_id = ? AND f.missing_since IS NOT NULL`, libID)
	if err != nil {
		return 0, err
	}
	type fehlt struct{ id, pfad string }
	var liste []fehlt
	for rows.Next() {
		var f fehlt
		if err := rows.Scan(&f.id, &f.pfad); err != nil {
			rows.Close()
			return 0, err
		}
		liste = append(liste, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(liste) == 0 {
		return 0, nil
	}
	konten, err := s.kontenIDs(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range liste {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		ok, err := s.umgewandeltUebernehmen(ctx, f.id, f.pfad, konten)
		if err != nil {
			return n, err
		}
		if ok {
			n++
		}
	}
	if n > 0 {
		s.leereTitelAufraeumenNachUmwandeln(ctx, libID)
	}
	return n, nil
}

func (s *Store) umgewandeltUebernehmen(ctx context.Context, altID, altPfad string, konten []string) (bool, error) {
	erledigt := false
	err := s.tx(ctx, func(t *sql.Tx) error {
		var altItem, altArt string
		if err := t.QueryRowContext(ctx,
			`SELECT f.item_id, i.kind FROM media_file f JOIN item i ON i.id = f.item_id
			  WHERE f.id = ? AND f.path = ? AND f.missing_since IS NOT NULL`, altID, altPfad).Scan(&altItem, &altArt); err != nil {
			return nil // nicht (mehr) fehlend
		}
		neuID, _, err := umgewandeltVon(ctx, t, altPfad)
		if err != nil || neuID == "" {
			return err
		}
		var neuItem, neuArt string
		if err := t.QueryRowContext(ctx,
			`SELECT f.item_id, i.kind FROM media_file f JOIN item i ON i.id = f.item_id WHERE f.id = ?`, neuID).
			Scan(&neuItem, &neuArt); err != nil {
			return nil
		}
		if neuItem != altItem {
			// Nur Gleiches zu Gleichem: Folge zu Folge, Film zu Film.
			if neuArt != altArt {
				return nil
			}
			if err := persoenlichesUmhaengen(ctx, t, altItem, neuItem, konten); err != nil {
				return err
			}
		}
		if _, err := t.ExecContext(ctx, `DELETE FROM media_file WHERE id = ?`, altID); err != nil {
			return err
		}
		erledigt = true
		return nil
	})
	return erledigt, err
}

// leereTitelAufraeumenNachUmwandeln: Filme, Folgen und Serien, an denen
// danach nichts mehr hängt — die alten, falsch erkannten Einträge — gehen
// wie beim endgültigen Entfernen (FehlendeEntfernen).
func (s *Store) leereTitelAufraeumenNachUmwandeln(ctx context.Context, _ string) {
	_, _ = s.FilmeOhneDatei(ctx)
	_, _ = s.FolgenOhneDatei(ctx)
	_, _ = s.db.ExecContext(ctx,
		`DELETE FROM item WHERE kind = 'series'
		    AND NOT EXISTS (SELECT 1 FROM item st WHERE st.parent_id = item.id)
		    AND NOT EXISTS (SELECT 1 FROM media_file f WHERE f.item_id = item.id)`)
}
