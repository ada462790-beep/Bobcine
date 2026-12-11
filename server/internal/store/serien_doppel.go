// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var reOrdnerJahr = regexp.MustCompile(`\((19\d{2}|20\d{2})\b`)

// ordnerJahr: das Jahr im Ordnernamen der Serie („Doctor Who (1963)"), aus
// dem Pfad ihrer ersten Datei; 0, wenn keines dasteht.
func (s *Store) ordnerJahr(ctx context.Context, serie string) int {
	var pfad string
	_ = s.db.QueryRowContext(ctx,
		`SELECT f.path FROM item e JOIN item st ON st.id = e.parent_id
		   JOIN media_file f ON f.item_id = e.id
		  WHERE st.parent_id = ? ORDER BY f.path LIMIT 1`, serie).Scan(&pfad)
	// Der Ordner der Serie ist der über dem Staffelordner, sonst der der
	// Datei; das erste Jahr in Klammern, von der Datei aus nach oben.
	teile := strings.Split(filepath.ToSlash(filepath.Dir(pfad)), "/")
	for i := len(teile) - 1; i >= 0 && i >= len(teile)-2; i-- {
		if m := reOrdnerJahr.FindStringSubmatch(teile[i]); m != nil {
			j, _ := strconv.Atoi(m[1])
			return j
		}
	}
	return 0
}

// ordnerJahreWidersprechen: Beide Ordner nennen ein Jahr, die liegen mehr
// als ein Jahr auseinander, UND beide haben dieselbe Folge (ohne Specials).
// Nur zusammen ist es verdächtig: „Sherlock (2010)" mit Staffel 1 und
// „Sherlock (2014)" mit Staffel 3 sind eine Serie (Jahr der Staffel im
// Ordner); dieselbe Folge als AVI und MKV auch. „Doctor Who (1963)" und
// „Doctor Who (2005)" mit je einer S01E01 sind es vermutlich nicht.
func (s *Store) ordnerJahreWidersprechen(ctx context.Context, a, b string) bool {
	ja, jb := s.ordnerJahr(ctx, a), s.ordnerJahr(ctx, b)
	if ja == 0 || jb == 0 || (ja-jb <= 1 && jb-ja <= 1) {
		return false
	}
	var n int
	_ = s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM item ea
		   JOIN item sa ON sa.id = ea.parent_id AND sa.parent_id = ?1
		   JOIN item eb ON eb.kind = 'episode' AND eb.season_no = ea.season_no AND eb.episode_no = ea.episode_no
		   JOIN item sb ON sb.id = eb.parent_id AND sb.parent_id = ?2
		  WHERE ea.kind = 'episode' AND ea.season_no > 0 AND ea.episode_no > 0`, a, b).Scan(&n)
	return n > 0
}

// SerienDoppel: zwei Serien derselben Mediathek mit derselben TMDb-Kennung,
// deren Ordner verschiedene Jahre nennen und die dieselben Folgen haben —
// sie werden darum nicht von selbst zusammengelegt.
type SerienDoppel struct {
	A SerieKurz `json:"a"`
	B SerieKurz `json:"b"`
}

// SerieKurz: was Aufräumen von einer Serie zeigt.
type SerieKurz struct {
	ID     string `json:"id"`
	Titel  string `json:"titel"`
	Jahr   int    `json:"jahr,omitempty"`
	Folgen int    `json:"folgen"`
	Pfad   string `json:"pfad,omitempty"`
}

// SerienDoppelVorschlaege listet solche Paare (höchstens 100), ohne die,
// die jemand getrennt lassen will.
func (s *Store) SerienDoppelVorschlaege(ctx context.Context) ([]SerienDoppel, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT a.id, b.id FROM item a JOIN item b
		    ON b.kind = 'series' AND b.tmdb_id = a.tmdb_id AND b.library_id = a.library_id AND b.id > a.id
		 WHERE a.kind = 'series' AND COALESCE(a.tmdb_id,'') <> ''
		   AND a.match_state IN ('matched','manual') AND b.match_state IN ('matched','manual')
		   AND NOT EXISTS (SELECT 1 FROM serien_getrennt g WHERE g.a = a.id AND g.b = b.id)
		 ORDER BY a.title LIMIT 100`)
	if err != nil {
		return nil, err
	}
	var paare [][2]string
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			rows.Close()
			return nil, err
		}
		paare = append(paare, [2]string{a, b})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []SerienDoppel{}
	for _, p := range paare {
		if !s.ordnerJahreWidersprechen(ctx, p[0], p[1]) {
			continue
		}
		a, errA := s.serieKurz(ctx, p[0])
		b, errB := s.serieKurz(ctx, p[1])
		if errA != nil || errB != nil {
			continue
		}
		out = append(out, SerienDoppel{A: a, B: b})
	}
	return out, nil
}

func (s *Store) serieKurz(ctx context.Context, id string) (SerieKurz, error) {
	var k SerieKurz
	var jahr *int
	err := s.db.QueryRowContext(ctx,
		`SELECT sr.id, sr.title, sr.year,
		        (SELECT count(*) FROM item e JOIN item st ON st.id = e.parent_id
		          WHERE st.parent_id = sr.id AND e.kind = 'episode'),
		        COALESCE((SELECT f.path FROM item e JOIN item st ON st.id = e.parent_id
		                    JOIN media_file f ON f.item_id = e.id
		                   WHERE st.parent_id = sr.id ORDER BY f.path LIMIT 1), '')
		   FROM item sr WHERE sr.id = ?`, id).Scan(&k.ID, &k.Titel, &jahr, &k.Folgen, &k.Pfad)
	if jahr != nil {
		k.Jahr = *jahr
	}
	return k, err
}

// ErrKeinSerienDoppel: Die beiden sind kein solches Paar (mehr).
var ErrKeinSerienDoppel = errors.New("diese beiden serien sind kein doppel")

// SerienDoppelZusammenlegen legt von zwei Doppeln die eine (von) in die
// andere (nach): Staffeln und Folgen ziehen um, eine doppelte Folge wird
// eine weitere Fassung, Stand und Haken wandern mit.
func (s *Store) SerienDoppelZusammenlegen(ctx context.Context, von, nach string) error {
	if err := s.serienDoppelPruefen(ctx, von, nach); err != nil {
		return err
	}
	konten, err := s.kontenIDs(ctx)
	if err != nil {
		return err
	}
	return s.serieUeberfuehren(ctx, von, nach, konten)
}

// SerienGetrenntLassen merkt sich, dass zwei Doppel getrennt bleiben.
func (s *Store) SerienGetrenntLassen(ctx context.Context, a, b string) error {
	if err := s.serienDoppelPruefen(ctx, a, b); err != nil {
		return err
	}
	if b < a {
		a, b = b, a
	}
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO serien_getrennt (a, b) VALUES (?, ?)`, a, b)
	return err
}

func (s *Store) serienDoppelPruefen(ctx context.Context, a, b string) error {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM item x JOIN item y ON y.id = ?2
		  WHERE x.id = ?1 AND x.kind = 'series' AND y.kind = 'series' AND x.id <> y.id
		    AND x.library_id = y.library_id AND COALESCE(x.tmdb_id,'') <> '' AND x.tmdb_id = y.tmdb_id`, a, b).Scan(&n)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrKeinSerienDoppel
	}
	return nil
}
