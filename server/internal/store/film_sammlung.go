// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Die TMDb-Sammlung je Film (Issue #3).
//
// Reihen aus NFO-Sets und aus der Übernahme aus Emby haben oft keine
// eigene TMDb-Kennung — und zeigten darum keine fehlenden Filme. TMDb
// nennt die Sammlung aber bei jedem Film (belongs_to_collection). Bobcine
// merkt sie sich hier je Film, auch wenn der Film in einer NFO- oder
// Emby-Reihe steht: Die Mitgliedschaft bleibt, wie sie ist; nur die
// Kennung wird gemerkt.
//
// Für eine Reihe ohne eigene Kennung gilt dann die Sammlung, die
// mindestens die Hälfte ihrer Filme nennt — und mehr Filme als jede
// andere (SammlungHerleiten). Fasst eine Reihe mehrere Sammlungen
// zusammen (eine eigene „Marvel"-Reihe), kommt keine Kennung heraus, und
// die Reihe zeigt keine fehlenden Filme — lieber keine als falsche.
//
// tmdb_id '' heisst: geprüft, der Film gehört zu keiner Sammlung. Was TMDb
// sagt (quelle 'tmdb'), geht vor dem, was eine NFO oder Emby sagt.

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// filmSammlungNachruesten: Stand 20 (store.go). Eine neue Tabelle,
// gefüllt beim nächsten Metadaten-Lauf und im Hintergrund
// (api/reihe_sammlung.go); nichts umzurechnen.
func filmSammlungNachruesten(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS film_sammlung (
	   item_id  TEXT PRIMARY KEY REFERENCES item(id) ON DELETE CASCADE,
	   tmdb_id  TEXT NOT NULL DEFAULT '', -- Sammlung bei TMDb, '' = keine
	   quelle   TEXT NOT NULL,            -- tmdb | nfo | emby
	   geprueft INTEGER NOT NULL)         -- Unix-Sekunden`)
	return err
}

// FilmSammlungMerken legt ab, zu welcher TMDb-Sammlung ein Film gehört
// (tmdbColID ” = zu keiner). Was TMDb selbst gesagt hat (quelle 'tmdb'),
// überschreibt eine NFO oder Emby nicht.
//
// Das rückt Stand nicht weiter (OhneStand, nebenTabellen): Sonst rechnete
// jede gemerkte Antwort neu, sobald das Nachholen im Hintergrund einen
// Film abfragt. Die Reihen merken sich stattdessen FilmSammlungStand.
func (s *Store) FilmSammlungMerken(ctx context.Context, itemID, tmdbColID, quelle string) error {
	tmdbColID = strings.TrimSpace(tmdbColID)
	if itemID == "" || (quelle != "tmdb" && tmdbColID == "") {
		return nil
	}
	res, err := s.db.ExecContext(OhneStand(ctx),
		`INSERT INTO film_sammlung (item_id, tmdb_id, quelle, geprueft)
		 SELECT ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM item WHERE id = ?)
		 ON CONFLICT (item_id) DO UPDATE SET tmdb_id = excluded.tmdb_id, quelle = excluded.quelle,
		                                      geprueft = excluded.geprueft
		  WHERE (excluded.quelle = 'tmdb' OR film_sammlung.quelle != 'tmdb')
		    AND (film_sammlung.tmdb_id != excluded.tmdb_id OR film_sammlung.quelle != excluded.quelle)`,
		itemID, tmdbColID, quelle, time.Now().Unix(), itemID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		s.filmSammlungStand.Add(1)
	}
	return nil
}

// FilmSammlungStand: wie oft seit dem Start eine Sammlung je Film neu
// gemerkt wurde. Die Reihen im Speicher (Reihen) richten sich danach.
func (s *Store) FilmSammlungStand() int64 { return s.filmSammlungStand.Load() }

// FilmSammlung: die gemerkte Sammlung eines Films; da = schon geprüft.
func (s *Store) FilmSammlung(ctx context.Context, itemID string) (sammlung, quelle string, da bool, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT tmdb_id, quelle FROM film_sammlung WHERE item_id = ?`, itemID).Scan(&sammlung, &quelle)
	if err == sql.ErrNoRows {
		return "", "", false, nil
	}
	return sammlung, quelle, err == nil, err
}

// SammlungHerleiten: die Sammlung, die eine Reihe ohne eigene Kennung
// trägt. stimmen: Sammlung → wie viele ihrer Filme sie nennen; n: alle
// Filme der Reihe. Gilt, wenn sie mindestens die Hälfte nennt und mehr als
// jede andere — sonst keine.
func SammlungHerleiten(stimmen map[string]int, n int) string {
	best, bestN, zweit := "", 0, 0
	for id, c := range stimmen {
		if id == "" || c <= 0 {
			continue
		}
		switch {
		case c > bestN:
			zweit, best, bestN = bestN, id, c
		case c > zweit:
			zweit = c
		}
	}
	if best == "" || n <= 0 || bestN*2 < n || bestN == zweit {
		return ""
	}
	return best
}

// SammlungOffen: Lässt sich die Sammlung einer Reihe erst sagen, wenn
// weitere Filme geprüft sind? offen: so viele Filme sind noch nicht
// geprüft (und lassen sich prüfen); stimmen und n wie bei SammlungHerleiten.
func SammlungOffen(stimmen map[string]int, offen, n int) bool {
	if offen <= 0 {
		return false
	}
	bestN, zweit := 0, 0
	for id, c := range stimmen {
		if id == "" {
			continue
		}
		switch {
		case c > bestN:
			zweit, bestN = bestN, c
		case c > zweit:
			zweit = c
		}
	}
	// Steht schon fest: Keine andere Sammlung kann noch aufholen.
	if bestN*2 >= n && bestN > zweit+offen {
		return false
	}
	// Kann überhaupt noch eine die Hälfte erreichen?
	if offen*2 >= n {
		return true
	}
	for id, c := range stimmen {
		if id != "" && (c+offen)*2 >= n {
			return true
		}
	}
	return false
}

// sammlungenHerleiten setzt SammlungTMDb an den Reihen ohne eigene
// Kennung (nur Reihen, deren Filme in ItemIDs stehen).
func (s *Store) sammlungenHerleiten(ctx context.Context, reihen []Reihe, nurID string) error {
	q := `SELECT ci.collection_id, fs.tmdb_id FROM collection_item ci
	        JOIN collection c ON c.id = ci.collection_id
	        JOIN film_sammlung fs ON fs.item_id = ci.item_id
	       WHERE COALESCE(c.tmdb_id, '') = '' AND fs.tmdb_id != ''`
	var args []any
	if nurID != "" {
		q += ` AND c.id = ?`
		args = append(args, nurID)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	stimmen := map[string]map[string]int{}
	for rows.Next() {
		var c, t string
		if err := rows.Scan(&c, &t); err != nil {
			rows.Close()
			return err
		}
		if stimmen[c] == nil {
			stimmen[c] = map[string]int{}
		}
		stimmen[c][t]++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range reihen {
		r := &reihen[i]
		r.SammlungTMDb = ""
		if r.TMDbID == "" && stimmen[r.ID] != nil {
			r.SammlungTMDb = SammlungHerleiten(stimmen[r.ID], len(r.ItemIDs))
		}
	}
	return nil
}

// SammlungOffenFilm: ein Film einer Reihe, dessen Sammlung noch nicht
// geprüft ist — mit seiner Kennung bei TMDb.
type SammlungOffenFilm struct {
	ItemID string
	TMDb   string
}

// SammlungOffeneReihe: eine NFO- oder Emby-Reihe ohne Kennung, deren
// Sammlung sich erst sagen lässt, wenn weitere Filme geprüft sind.
type SammlungOffeneReihe struct {
	ReiheID string
	N       int            // Filme der Reihe
	Stimmen map[string]int // Sammlung → geprüfte Filme, die sie nennen
	Offen   []SammlungOffenFilm
}

// SammlungenOffen: die sichtbaren NFO- und Emby-Reihen ohne Kennung, für
// die das Nachholen (api/reihe_sammlung.go) noch Filme bei TMDb abfragen
// sollte. Ein Film ohne TMDb-Kennung lässt sich nicht abfragen; er zählt
// wie einer ohne Sammlung.
func (s *Store) SammlungenOffen(ctx context.Context) ([]SammlungOffeneReihe, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, ci.item_id, COALESCE(i.tmdb_id, ''), fs.tmdb_id
		   FROM collection c
		   JOIN collection_item ci ON ci.collection_id = c.id
		   JOIN item i ON i.id = ci.item_id
		   LEFT JOIN film_sammlung fs ON fs.item_id = ci.item_id
		  WHERE c.source IN ('nfo', 'emby') AND c.hidden = 0 AND COALESCE(c.tmdb_id, '') = ''
		  ORDER BY c.id, COALESCE(i.year, 9999), i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SammlungOffeneReihe
	for rows.Next() {
		var c, item, tmdb string
		var fs sql.NullString
		if err := rows.Scan(&c, &item, &tmdb, &fs); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ReiheID != c {
			out = append(out, SammlungOffeneReihe{ReiheID: c, Stimmen: map[string]int{}})
		}
		r := &out[len(out)-1]
		r.N++
		switch {
		case fs.Valid:
			if fs.String != "" {
				r.Stimmen[fs.String]++
			}
		case strings.TrimSpace(tmdb) != "":
			r.Offen = append(r.Offen, SammlungOffenFilm{ItemID: item, TMDb: strings.TrimSpace(tmdb)})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	gefiltert := out[:0]
	for _, r := range out {
		if SammlungOffen(r.Stimmen, len(r.Offen), r.N) {
			gefiltert = append(gefiltert, r)
		}
	}
	return gefiltert, nil
}
