// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Fehlende Filme einer Filmreihe (Issue #3).
//
// Was TMDb über eine Sammlung weiss (alle Teile, Erscheinungsdaten,
// Freigaben), liegt hier zwischengespeichert — je TMDb-Sammlung, nicht je
// Reihe in Bobcine: Kommt eine Reihe neu zustande (andere Kennung), muss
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
	if err != nil {
		return err
	}
	// Stand 21: der Name der Sammlung in der Sprache, in der sie geholt
	// wurde (reihen_gruppen.go). NULL bei allem, was vorher geholt wurde
	// (ReihenTMDbKoepfe, MitName); '' heisst: geholt, TMDb nannte keinen.
	if _, err := db.Exec(`ALTER TABLE reihe_tmdb ADD COLUMN name TEXT`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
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
// hat. Das rückt Stand nicht weiter (OhneStand): Sonst rechnete nach jeder
// geholten Sammlung jede gemerkte Antwort neu, obwohl nur die Seite einer
// Reihe und die Liste der Reihen davon abhängen. Die Seite rechnet ohnehin
// bei jedem Aufruf frisch; für die Liste wirft die API ihre gemerkten
// Antworten gezielt weg und richtet sich nach ReiheTMDbStand
// (api/reihe_einzeln.go).
func (s *Store) ReiheTMDbSchreiben(ctx context.Context, tmdbID, sprache, daten string, geholt time.Time) error {
	return s.ReiheTMDbSchreibenMitName(ctx, tmdbID, sprache, "", daten, geholt)
}

// ReiheTMDbSchreibenMitName: wie ReiheTMDbSchreiben, dazu der Name der
// Sammlung. Ein leerer Name lässt den bisherigen stehen.
func (s *Store) ReiheTMDbSchreibenMitName(ctx context.Context, tmdbID, sprache, name, daten string, geholt time.Time) error {
	_, err := s.db.ExecContext(OhneStand(ctx),
		`INSERT INTO reihe_tmdb (tmdb_id, sprache, geholt, daten, name) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (tmdb_id) DO UPDATE SET sprache = excluded.sprache, geholt = excluded.geholt,
		                                      daten = excluded.daten,
		                                      name = CASE WHEN excluded.name != '' THEN excluded.name
		                                                  ELSE COALESCE(reihe_tmdb.name, '') END`,
		tmdbID, sprache, geholt.Unix(), daten, strings.TrimSpace(name))
	if err == nil {
		s.reiheTMDbMu.Lock()
		if s.reiheTMDbNeu == nil {
			s.reiheTMDbNeu = map[string]int64{}
		}
		s.reiheTMDbNeu[tmdbID] = s.reiheTMDbStand.Add(1)
		s.reiheTMDbMu.Unlock()
	}
	return err
}

// ReiheTMDbStand: wie oft seit dem Start in reihe_tmdb geschrieben wurde.
// Bleibt er gleich, gilt, was jemand daraus gelesen und sich gemerkt hat.
func (s *Store) ReiheTMDbStand() int64 { return s.reiheTMDbStand.Load() }

// ReiheTMDbGeaendertSeit: die Sammlungen, die nach dem Stand seit
// geschrieben wurden, und der Stand jetzt.
func (s *Store) ReiheTMDbGeaendertSeit(seit int64) ([]string, int64) {
	s.reiheTMDbMu.Lock()
	defer s.reiheTMDbMu.Unlock()
	var ids []string
	for id, n := range s.reiheTMDbNeu {
		if n > seit {
			ids = append(ids, id)
		}
	}
	return ids, s.reiheTMDbStand.Load()
}

// ReihenTMDbAlle: der ganze Zwischenspeicher, Sammlung → Teile als JSON.
// Nur zum ersten Füllen eines Speichers (api/reihe_einzeln.go).
func (s *Store) ReihenTMDbAlle(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tmdb_id, daten FROM reihe_tmdb`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, daten string
		if err := rows.Scan(&id, &daten); err != nil {
			return nil, err
		}
		out[id] = daten
	}
	return out, rows.Err()
}

// reiheTMDbNamen: zu jeder Sammlung im Zwischenspeicher ihr Name (nur
// die, für die einer bekannt ist).
func (s *Store) reiheTMDbNamen(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tmdb_id, name FROM reihe_tmdb WHERE COALESCE(name, '') != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// ReiheTMDbKopf: wann und in welcher Sprache eine Sammlung zuletzt geholt
// wurde — ohne die Teile selbst.
type ReiheTMDbKopf struct {
	Sprache string
	Geholt  time.Time
	// MitName: geholt, seit der Zwischenspeicher den Namen der Sammlung
	// mitführt (Stand 21) — auch wenn TMDb keinen nannte.
	MitName bool
}

// ReihenTMDbKoepfe: zu jeder Sammlung im Zwischenspeicher Sprache und
// Zeitpunkt. Liest nur zwei kleine Spalten, nicht die Teile.
func (s *Store) ReihenTMDbKoepfe(ctx context.Context) (map[string]ReiheTMDbKopf, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tmdb_id, sprache, geholt, name IS NOT NULL FROM reihe_tmdb`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ReiheTMDbKopf{}
	for rows.Next() {
		var id string
		var k ReiheTMDbKopf
		var geholt int64
		if err := rows.Scan(&id, &k.Sprache, &geholt, &k.MitName); err != nil {
			return nil, err
		}
		k.Geholt = time.Unix(geholt, 0)
		out[id] = k
	}
	return out, rows.Err()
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
