// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Wünsche für eine einzelne Folge.
//
// Fehlt in einer vorhandenen Staffel eine Folge („9-1-1: Lone Star",
// Staffel 3, Folge 6), kann man genau diese wünschen (wish.folge, nur
// zusammen mit wish.staffel). So ein Wunsch
//
//   - ist ein eigener Wunsch neben dem für die ganze Staffel und denen für
//     andere Folgen; wer dieselbe Folge noch einmal wünscht, schliesst
//     sich an (wunsch_doppelt.go);
//   - gilt als schon gewünscht, solange ein offener Wunsch für die ganze
//     Staffel besteht — dann entsteht kein zweiter, man schliesst sich
//     dem der Staffel an;
//   - erfüllt sich, sobald genau diese Folge (auch als Teil einer
//     Doppelfolge) in einer Serie mit derselben TMDb-Kennung liegt
//     (wuenscheFolgeErfuellen).

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// folgeWunschNachruesten: Stand 25 (store.go). Eine Spalte an wish,
// nichts umzurechnen.
func folgeWunschNachruesten(db *sql.DB) error {
	// Die Folge, der ein Wunsch gilt; NULL = die ganze Staffel (oder Serie).
	if _, err := db.Exec(`ALTER TABLE wish ADD COLUMN folge INTEGER`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
}

// WunschKennung: die Kennung eines Wunschs wie in WunschKennungen —
// „series:1399", „series:1399:s2", „series:1399:s2e6".
func WunschKennung(art, tmdb string, staffel, folge int) string {
	k := art + ":" + tmdb
	if staffel > 0 {
		k += ":s" + strconv.Itoa(staffel)
		if folge > 0 {
			k += "e" + strconv.Itoa(folge)
		}
	}
	return k
}

// FolgenName: „S03E06" — so nennen Listen und Texte eine gewünschte Folge.
func FolgenName(staffel, folge int) string {
	return fmt.Sprintf("S%02dE%02d", staffel, folge)
}

// FolgeNr: eine Folge einer Staffel.
type FolgeNr struct{ Staffel, Folge int }

// WuenscheZuFolgen: zu jeder Folge einer TMDb-Serie den Wunsch, den
// dieses Profil dafür hat — eigen oder angeschlossen (wie
// WuenscheZuStaffeln). Dass ein offener Wunsch für die ganze Staffel
// ihre Folgen deckt, kommt mit StaffelWunschOffen dazu.
func (s *Store) WuenscheZuFolgen(ctx context.Context, accountID, tmdbID string) (map[FolgeNr]WunschStand, error) {
	out := map[FolgeNr]WunschStand{}
	rows, err := s.db.QueryContext(ctx,
		`SELECT w.staffel, w.folge, w.id, w.state FROM wish w
		  WHERE COALESCE(w.art, '') = 'series' AND w.tmdb_id = ? AND COALESCE(w.staffel, 0) > 0
		    AND COALESCE(w.folge, 0) > 0
		    AND (w.account_id = ? OR w.id IN (SELECT wish_id FROM wish_dabei WHERE account_id = ?))
		  ORDER BY w.staffel, w.folge, CASE w.state WHEN 'open' THEN 0 WHEN 'working' THEN 1 ELSE 2 END,
		           w.created_at DESC, w.rowid DESC`, tmdbID, accountID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k FolgeNr
		var w WunschStand
		if err := rows.Scan(&k.Staffel, &k.Folge, &w.ID, &w.State); err != nil {
			return nil, err
		}
		if _, da := out[k]; !da {
			out[k] = w
		}
	}
	return out, rows.Err()
}

// StaffelWunschOffen: der offene (oder in Arbeit stehende) Wunsch dieses
// Profils für die ganze Staffel — er deckt alle ihre Folgen.
func StaffelWunschOffen(staffeln map[int]WunschStand, staffel int) (WunschStand, bool) {
	w, da := staffeln[staffel]
	if !da || (w.State != "open" && w.State != "working") {
		return WunschStand{}, false
	}
	return w, true
}

// wuenscheFolgeErfuellen schliesst offene Wünsche für eine Folge, sobald
// diese Folge — auch als Teil einer Doppelfolge (item_zusatz.bis_folge) —
// in einer Serie mit derselben TMDb-Kennung liegt. Erfüllender Titel ist
// die Serie, und nur, wenn die Person sie sehen darf (wie
// wuenscheStaffelErfuellen).
func (s *Store) wuenscheFolgeErfuellen(ctx context.Context, sieht WunschSicht) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT w.id, w.account_id, se.id FROM wish w
		   JOIN item se ON se.kind = 'series' AND se.tmdb_id = w.tmdb_id
		  WHERE w.state IN ('open','working') AND COALESCE(w.staffel, 0) > 0 AND COALESCE(w.folge, 0) > 0
		    AND COALESCE(w.tmdb_id, '') <> '' AND COALESCE(w.art, '') = 'series'
		    AND EXISTS (SELECT 1 FROM item st INDEXED BY item_by_parent
		                  JOIN item e INDEXED BY item_by_parent ON e.parent_id = st.id AND e.kind = 'episode'
		                 WHERE st.parent_id = se.id AND st.kind = 'season' AND st.season_no = w.staffel
		                   AND (e.episode_no = w.folge
		                        OR (e.episode_no > 0 AND e.episode_no < w.folge
		                            AND EXISTS (SELECT 1 FROM item_zusatz z
		                                         WHERE z.item_id = e.id AND z.bis_folge >= w.folge))))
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
