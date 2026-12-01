// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Beschreibungen in der eingestellten Sprache (meta/sprachkette.go,
// api/texte_sprache.go): was der Nachhol-Lauf braucht.
//
//   - text_versucht: wann für einen Titel zuletzt nachgeschaut wurde, in
//     welcher Sprache. Hat TMDb keinen passenden Text, fragt der Lauf
//     nicht bei jedem Start wieder nach.
//   - text_uebersetzung: maschinell übersetzte Beschreibungen (nur wenn
//     der Besitzer einen Übersetzungsdienst eingetragen hat). Sie sind
//     zugleich der Zwischenspeicher — derselbe Ausgangstext wird nicht
//     zweimal übersetzt — und die Kennzeichnung „maschinell übersetzt":
//     Sie gilt, solange die Beschreibung des Titels genau dieser Text ist.

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

var texteSpracheTabellen = []string{
	`CREATE TABLE IF NOT EXISTS text_versucht (
	   item_id TEXT PRIMARY KEY REFERENCES item(id) ON DELETE CASCADE,
	   sprache TEXT NOT NULL,
	   at      INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS text_uebersetzung (
	   item_id TEXT PRIMARY KEY REFERENCES item(id) ON DELETE CASCADE,
	   sprache TEXT NOT NULL,
	   quelle  TEXT NOT NULL,
	   text    TEXT NOT NULL,
	   dienst  TEXT NOT NULL,
	   at      INTEGER NOT NULL)`,
}

func texteSpracheNachruesten(db *sql.DB) error {
	for _, stmt := range texteSpracheTabellen {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// TextKandidat: ein Titel, dessen Beschreibung der Nachhol-Lauf ansieht.
type TextKandidat struct {
	ID        string
	Kind      string
	Overview  string
	SeasonNo  int
	EpisodeNo int
}

// TexteZumPruefen: zugeordnete Filme, Serien und Folgen, deren
// Beschreibung nicht gesperrt ist (von Hand bearbeitet) und für die in
// dieser Sprache seit seit nicht mehr nachgeschaut wurde. Ob der Text
// passt, entscheidet der Aufrufer (Spracherkennung) — hier wird nur
// vorsortiert.
func (s *Store) TexteZumPruefen(ctx context.Context, sprache string, seit time.Time) ([]TextKandidat, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.kind, COALESCE(i.overview, ''), COALESCE(i.season_no, 0), COALESCE(i.episode_no, 0)
		  FROM item i
		 WHERE i.kind IN ('movie', 'series', 'episode')
		   AND i.match_state IN ('matched', 'manual')
		   AND NOT EXISTS (SELECT 1 FROM feld_sperre f WHERE f.item_id = i.id AND f.feld = ?)
		   AND NOT EXISTS (SELECT 1 FROM text_versucht v
		                    WHERE v.item_id = i.id AND v.sprache = ? AND v.at >= ?)
		 ORDER BY CASE i.kind WHEN 'movie' THEN 0 WHEN 'series' THEN 1 ELSE 2 END, i.parent_id, i.episode_no`,
		FeldBeschreibung, sprache, seit.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TextKandidat
	for rows.Next() {
		var k TextKandidat
		if err := rows.Scan(&k.ID, &k.Kind, &k.Overview, &k.SeasonNo, &k.EpisodeNo); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// TextVersucht merkt, dass für den Titel in dieser Sprache nachgeschaut
// wurde.
func (s *Store) TextVersucht(ctx context.Context, itemID, sprache string) error {
	_, err := s.db.ExecContext(OhneStand(ctx), `
		INSERT INTO text_versucht (item_id, sprache, at) VALUES (?, ?, ?)
		ON CONFLICT (item_id) DO UPDATE SET sprache = excluded.sprache, at = excluded.at`,
		itemID, sprache, time.Now().Unix())
	return err
}

// BeschreibungSetzen ersetzt die Beschreibung eines Titels — nie eine von
// Hand bearbeitete (gesperrte). Gibt zurück, ob sich etwas geändert hat.
func (s *Store) BeschreibungSetzen(ctx context.Context, itemID, text string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE item SET overview = ?, updated_at = ?
		 WHERE id = ? AND COALESCE(overview, '') != ?
		   AND NOT EXISTS (SELECT 1 FROM feld_sperre f WHERE f.item_id = item.id AND f.feld = ?)`,
		text, time.Now().Unix(), itemID, text, FeldBeschreibung)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// TextAbdruck: woran ein Ausgangstext wiedererkannt wird.
func TextAbdruck(text string) string {
	sum := sha1.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Uebersetzung: eine maschinell übersetzte Beschreibung.
type Uebersetzung struct {
	Sprache string
	Quelle  string // TextAbdruck des Ausgangstexts
	Text    string
	Dienst  string // deepl | libretranslate
}

// UebersetzungZu liefert die gespeicherte Übersetzung eines Titels, oder
// nil.
func (s *Store) UebersetzungZu(ctx context.Context, itemID string) (*Uebersetzung, error) {
	var u Uebersetzung
	err := s.db.QueryRowContext(ctx,
		`SELECT sprache, quelle, text, dienst FROM text_uebersetzung WHERE item_id = ?`, itemID).
		Scan(&u.Sprache, &u.Quelle, &u.Text, &u.Dienst)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UebersetzungMerken legt eine Übersetzung ab (eine je Titel).
func (s *Store) UebersetzungMerken(ctx context.Context, itemID string, u Uebersetzung) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO text_uebersetzung (item_id, sprache, quelle, text, dienst, at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (item_id) DO UPDATE SET sprache = excluded.sprache, quelle = excluded.quelle,
		   text = excluded.text, dienst = excluded.dienst, at = excluded.at`,
		itemID, u.Sprache, u.Quelle, u.Text, u.Dienst, time.Now().Unix())
	return err
}

// MaschinellUebersetzt: der Dienst, wenn die Beschreibung des Titels eine
// maschinelle Übersetzung ist — sonst "".
func (s *Store) MaschinellUebersetzt(ctx context.Context, itemID string) string {
	var dienst string
	_ = s.db.QueryRowContext(ctx, `
		SELECT u.dienst FROM text_uebersetzung u JOIN item i ON i.id = u.item_id
		 WHERE u.item_id = ? AND i.overview = u.text`, itemID).Scan(&dienst)
	return dienst
}

// ReiheText: eine TMDb-Reihe mit ihrer Beschreibung.
type ReiheText struct {
	ID       string
	TMDbID   string
	Overview string
}

// TMDbReihenTexte: alle TMDb-Reihen, deren Bilder schon geholt sind, mit
// ihrer Beschreibung — für den Nachhol-Lauf.
func (s *Store) TMDbReihenTexte(ctx context.Context) ([]ReiheText, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tmdb_id, COALESCE(overview, '') FROM collection
		 WHERE source = 'tmdb' AND tmdb_id IS NOT NULL AND bilder_geholt = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReiheText
	for rows.Next() {
		var x ReiheText
		if err := rows.Scan(&x.ID, &x.TMDbID, &x.Overview); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ReiheBeschreibungSetzen ersetzt die Beschreibung einer TMDb-Reihe.
func (s *Store) ReiheBeschreibungSetzen(ctx context.Context, id, text string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE collection SET overview = ? WHERE id = ? AND source = 'tmdb' AND COALESCE(overview, '') != ?`,
		text, id, text)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
