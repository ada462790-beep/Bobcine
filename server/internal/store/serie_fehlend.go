// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Fehlende Staffeln und Folgen einer Serie, Wünsche für eine Staffel.
//
// Was TMDb über die Staffeln einer Serie weiss (Nummer, Name, Folgenzahl,
// Erstausstrahlung, Folgen), liegt hier zwischengespeichert — je TMDb-Serie,
// wie reihe_tmdb je Sammlung. Gefragt wird höchstens einmal pro Woche
// (api/serie_fehlend.go); der Zeitpunkt steht in geholt. An TMDb geht nur
// die Kennung der Serie.
//
// Ein Wunsch kann einer Staffel gelten (wish.staffel): „Stick – Staffel 2".
// Er ist ein eigener Wunsch neben dem für die ganze Serie, wer ihn noch
// einmal wünscht, schliesst sich an, und er gilt als erfüllt, sobald eine
// Folge dieser Staffel in der Mediathek liegt (wuenscheStaffelErfuellen).

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// serieTMDbNachruesten: Stand 22 (store.go). Eine neue Tabelle und eine
// Spalte an wish, nichts umzurechnen.
func serieTMDbNachruesten(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS serie_tmdb (
	   tmdb_id TEXT PRIMARY KEY,         -- Kennung der Serie bei TMDb
	   sprache TEXT NOT NULL DEFAULT '', -- in welcher Sprache geholt
	   geholt  INTEGER NOT NULL,         -- Unix-Sekunden
	   daten   TEXT NOT NULL)            -- die Staffeln als JSON (api)`); err != nil {
		return err
	}
	// Die Staffel, der ein Wunsch gilt; NULL = die ganze Serie (oder ein Film).
	if _, err := db.Exec(`ALTER TABLE wish ADD COLUMN staffel INTEGER`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
}

// SerieTMDb: der Zwischenspeicher einer TMDb-Serie.
type SerieTMDb struct {
	Sprache string
	Geholt  time.Time
	Daten   string
}

// SerieTMDbLesen gibt den Zwischenspeicher einer Serie — oder nil, wenn
// es noch keinen gibt.
func (s *Store) SerieTMDbLesen(ctx context.Context, tmdbID string) (*SerieTMDb, error) {
	var r SerieTMDb
	var geholt int64
	err := s.db.QueryRowContext(ctx,
		`SELECT sprache, geholt, daten FROM serie_tmdb WHERE tmdb_id = ?`, tmdbID).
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

// SerieTMDbSchreiben legt ab, was TMDb gerade über eine Serie gesagt hat.
// Das rückt Stand nicht weiter (OhneStand, nebenTabellen): Die Seite der
// Serie und die Vorschläge beim Wünschen rechnen bei jedem Aufruf frisch.
func (s *Store) SerieTMDbSchreiben(ctx context.Context, tmdbID, sprache, daten string, geholt time.Time) error {
	_, err := s.db.ExecContext(OhneStand(ctx),
		`INSERT INTO serie_tmdb (tmdb_id, sprache, geholt, daten) VALUES (?, ?, ?, ?)
		 ON CONFLICT (tmdb_id) DO UPDATE SET sprache = excluded.sprache, geholt = excluded.geholt,
		                                      daten = excluded.daten`,
		tmdbID, sprache, geholt.Unix(), daten)
	return err
}

// SerienTMDbKoepfe: zu jeder Serie im Zwischenspeicher Sprache und
// Zeitpunkt (ohne die Staffeln selbst) — fürs Vorabholen.
func (s *Store) SerienTMDbKoepfe(ctx context.Context) (map[string]SerieTMDb, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tmdb_id, sprache, geholt FROM serie_tmdb`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SerieTMDb{}
	for rows.Next() {
		var id string
		var k SerieTMDb
		var geholt int64
		if err := rows.Scan(&id, &k.Sprache, &geholt); err != nil {
			return nil, err
		}
		k.Geholt = time.Unix(geholt, 0)
		out[id] = k
	}
	return out, rows.Err()
}

// SerienTMDbKennungen: die TMDb-Kennungen aller Serien der Mediathek.
func (s *Store) SerienTMDbKennungen(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT tmdb_id FROM item WHERE kind = 'series' AND COALESCE(tmdb_id, '') <> '' ORDER BY tmdb_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectStrings(rows)
}

// SerieBestand: was von einer Serie (über alle Titel mit derselben
// TMDb-Kennung) in der Mediathek liegt — je Staffel die Folgennummern
// (Doppelfolgen mit allen Nummern) und welche Staffeln als Eintrag da
// sind. Specials (Staffel 0) fehlen.
type SerieBestand struct {
	Folgen   map[int]map[int]bool // Staffel → Folgennummern
	Staffeln map[int]bool         // Staffeln mit eigenem Eintrag (auch leer)
}

// HatStaffel: liegt mindestens eine Folge dieser Staffel in der Mediathek?
func (b SerieBestand) HatStaffel(n int) bool { return len(b.Folgen[n]) > 0 }

// SerieBestandVon: der Bestand der Serien mit dieser TMDb-Kennung — in
// allen Bibliotheken, ohne Blick auf Rechte. Damit gilt eine Staffel, die
// irgendwo liegt, nicht als „fehlend": Sonst böte die Serie einem Profil
// an, sich etwas zu wünschen, das nur in einer Bibliothek steht, die es
// nicht sieht — und der Wunsch verriete das (wie FilmeMitTMDb).
func (s *Store) SerieBestandVon(ctx context.Context, tmdbID string) (SerieBestand, error) {
	b := SerieBestand{Folgen: map[int]map[int]bool{}, Staffeln: map[int]bool{}}
	if strings.TrimSpace(tmdbID) == "" {
		return b, nil
	}
	ids, err := s.serienMitTMDb(ctx, tmdbID)
	if err != nil || len(ids) == 0 {
		return b, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT COALESCE(season_no, 0) FROM item WHERE kind = 'season' AND parent_id IN (`+placeholders(len(ids))+`)`,
		toAny(ids)...)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return b, err
		}
		if n > 0 {
			b.Staffeln[n] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return b, err
	}
	folgen, err := s.SerienFolgen(ctx, ids)
	if err != nil {
		return b, err
	}
	var alle []string
	for _, fs := range folgen {
		for _, f := range fs {
			alle = append(alle, f.ID)
		}
	}
	bis := map[string]int{}
	for a := 0; a < len(alle); a += 400 {
		for k, v := range s.BisFolgen(ctx, alle[a:min(a+400, len(alle))]) {
			bis[k] = v
		}
	}
	for _, fs := range folgen {
		for _, f := range fs {
			if f.Staffel <= 0 {
				continue
			}
			m := b.Folgen[f.Staffel]
			if m == nil {
				m = map[int]bool{}
				b.Folgen[f.Staffel] = m
			}
			if f.Nr <= 0 {
				// Eine Folge ohne Nummer: Die Staffel ist da, welche Folge
				// es ist, weiss niemand.
				m[0] = true
				continue
			}
			m[f.Nr] = true
			for n := f.Nr + 1; n <= bis[f.ID] && n < f.Nr+50; n++ {
				m[n] = true
			}
		}
	}
	return b, nil
}

// serienMitTMDb: die Serien der Mediathek mit dieser TMDb-Kennung.
func (s *Store) serienMitTMDb(ctx context.Context, tmdbID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM item WHERE kind = 'series' AND tmdb_id = ? ORDER BY id`, tmdbID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectStrings(rows)
}

// WuenscheZuStaffeln: zu jeder Staffel einer TMDb-Serie den Wunsch, den
// dieses Profil dafür hat — eigen oder angeschlossen (wie WuenscheZuTMDb).
func (s *Store) WuenscheZuStaffeln(ctx context.Context, accountID, tmdbID string) (map[int]WunschStand, error) {
	out := map[int]WunschStand{}
	rows, err := s.db.QueryContext(ctx,
		`SELECT w.staffel, w.id, w.state FROM wish w
		  WHERE COALESCE(w.art, '') = 'series' AND w.tmdb_id = ? AND COALESCE(w.staffel, 0) > 0
		    AND COALESCE(w.folge, 0) = 0
		    AND (w.account_id = ? OR w.id IN (SELECT wish_id FROM wish_dabei WHERE account_id = ?))
		  ORDER BY w.staffel, CASE w.state WHEN 'open' THEN 0 WHEN 'working' THEN 1 ELSE 2 END,
		           w.created_at DESC, w.rowid DESC`, tmdbID, accountID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		var w WunschStand
		if err := rows.Scan(&n, &w.ID, &w.State); err != nil {
			return nil, err
		}
		if _, da := out[n]; !da {
			out[n] = w
		}
	}
	return out, rows.Err()
}

// wuenscheStaffelErfuellen schliesst offene Wünsche für eine Staffel,
// sobald eine Folge dieser Staffel in einer Serie mit derselben
// TMDb-Kennung liegt — mit der Serie als erfüllendem Titel, und nur,
// wenn die Person sie sehen darf (sieht, wie WuenscheErfuellenFuer).
func (s *Store) wuenscheStaffelErfuellen(ctx context.Context, sieht WunschSicht) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT w.id, w.account_id, se.id FROM wish w
		   JOIN item se ON se.kind = 'series' AND se.tmdb_id = w.tmdb_id
		  WHERE w.state IN ('open','working') AND COALESCE(w.staffel, 0) > 0 AND COALESCE(w.folge, 0) = 0
		    AND COALESCE(w.tmdb_id, '') <> '' AND COALESCE(w.art, '') = 'series'
		    AND EXISTS (SELECT 1 FROM item st INDEXED BY item_by_parent
		                  JOIN item e INDEXED BY item_by_parent ON e.parent_id = st.id AND e.kind = 'episode'
		                 WHERE st.parent_id = se.id AND st.kind = 'season' AND st.season_no = w.staffel)
		  ORDER BY w.id, se.id`)
	if err != nil {
		return 0, err
	}
	kand, err := wunschKandidaten(rows)
	if err != nil {
		return 0, err
	}
	n := 0
	jetzt := heute() // nur der Tag (Datenschutz)
	for _, k := range kand {
		it := k.waehle(ctx, sieht)
		if it == "" {
			continue
		}
		res, err := s.db.ExecContext(ctx,
			`UPDATE wish SET state = 'done', note = ?, erfuellt_item = ?, updated_at = ?
			  WHERE id = ? AND state IN ('open','working')`, WunschNotizErfuellt, it, jetzt, k.wunsch)
		if err != nil {
			return n, err
		}
		if x, _ := res.RowsAffected(); x > 0 {
			n++
		}
	}
	return n, nil
}
