// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// „Aus Weiterschauen entfernen": eine Serie oder einen Film, den man nicht
// weiterschauen will, aus der Reihe nehmen — ohne Stand und Haken
// anzufassen. Schaut man ihn wieder an, ist er wieder da.
//
// Gemerkt wird je Profil in den Prefs (intern.weiterAus, eine App kann es
// nicht überschreiben): Titel → laufende Nummer (progress_reihe) beim
// Ausblenden. Ausgeblendet bleibt, solange am Titel nichts Neueres
// geschah. Wie progress ist das privat und fällt mit „Verlauf löschen"
// und beim Vergessen eines Profils weg.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
)

// PrefWeiterAus: der Schlüssel in prefs.
const PrefWeiterAus = "intern.weiterAus"

// weiterAusHoechstens: so viele Titel merkt sich ein Profil; die am
// längsten ausgeblendeten fallen zuerst heraus.
const weiterAusHoechstens = 300

func (s *Store) weiterAusLesen(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, accountID string) map[string]int64 {
	var roh string
	if err := q.QueryRowContext(ctx, `SELECT value FROM prefs WHERE account_id = ? AND key = ?`,
		accountID, PrefWeiterAus).Scan(&roh); err != nil {
		return map[string]int64{}
	}
	m := map[string]int64{}
	if json.Unmarshal([]byte(roh), &m) != nil {
		return map[string]int64{}
	}
	return m
}

// WeiterAusblenden nimmt titelID (Serie oder Film) aus „Weiterschauen" —
// oder (aus = false) holt ihn zurück.
func (s *Store) WeiterAusblenden(ctx context.Context, accountID, titelID string, aus bool) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		m := s.weiterAusLesen(ctx, t, accountID)
		if aus {
			var reihe int64
			err := t.QueryRowContext(ctx, `SELECT reihe FROM progress_reihe WHERE account_id = ?`, accountID).Scan(&reihe)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			m[titelID] = reihe
			// Die nächste Wiedergabe bekommt eine neue Nummer — auch wenn es
			// derselbe Titel ist wie zuletzt (naechsteReihe behält sonst die
			// alte, und er bliebe ausgeblendet).
			if _, err := t.ExecContext(ctx, `UPDATE progress_reihe SET letzter = '' WHERE account_id = ?`, accountID); err != nil {
				return err
			}
			if len(m) > weiterAusHoechstens {
				type e struct {
					k string
					r int64
				}
				var l []e
				for k, r := range m {
					l = append(l, e{k, r})
				}
				sort.Slice(l, func(i, j int) bool { return l[i].r < l[j].r || (l[i].r == l[j].r && l[i].k < l[j].k) })
				for _, x := range l[:len(l)-weiterAusHoechstens] {
					delete(m, x.k)
				}
			}
		} else {
			delete(m, titelID)
		}
		if len(m) == 0 {
			_, err := t.ExecContext(ctx, `DELETE FROM prefs WHERE account_id = ? AND key = ?`, accountID, PrefWeiterAus)
			return err
		}
		b, _ := json.Marshal(m)
		_, err := t.ExecContext(ctx,
			`INSERT INTO prefs (account_id, key, value) VALUES (?,?,?)
			 ON CONFLICT (account_id, key) DO UPDATE SET value = excluded.value`,
			accountID, PrefWeiterAus, string(b))
		return err
	})
}
