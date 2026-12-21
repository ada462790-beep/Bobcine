// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Der Nachtlauf: einmal am Tag, mit dem ersten geplanten Durchlauf einer
// Bibliothek (Vorgabe 4 Uhr, api/hausmeister.go) — nie mit einem eigenen
// Wecker, damit die Platten schlafen können.
//
//   - Erfüllte Wünsche verschwinden (ErfuellteWuenscheAbraeumen): Wer sich
//     etwas gewünscht hat, sieht „Erfüllt" und „Dein Wunsch ist da" bis
//     zum nächsten Nachtlauf, dann ist die Liste wieder aufgeräumt.
//   - Die Neuigkeiten beginnen von vorn (Neuigkeiten): Sie zeigen, was seit
//     dem letzten Nachtlauf dazukam — was der Durchlauf um 4 Uhr bringt,
//     steht also einen Tag lang da.
//
// Abgelehnte Wünsche bleiben: Die Absage soll die Person lesen können,
// und löschen kann sie den Wunsch selbst.
//
// Das Protokoll leert der Nachtlauf nicht (es kürzt sich nach 14 Tagen
// selbst, WartungJetzt); in der Verwaltung lässt es sich herunterladen.

import (
	"context"
	"strconv"
	"time"
)

// nachtlaufSchluessel: wann der letzte Nachtlauf begann (Unix-Sekunden).
const nachtlaufSchluessel = "nachtlauf_zuletzt"

// NachtlaufZuletzt: der Beginn des letzten Nachtlaufs — null, wenn es noch
// keinen gab.
func (s *Store) NachtlaufZuletzt(ctx context.Context) time.Time {
	n, err := strconv.ParseInt(s.Setting(ctx, nachtlaufSchluessel, ""), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0)
}

// NachtlaufMerken hält den Beginn eines Nachtlaufs fest.
func (s *Store) NachtlaufMerken(ctx context.Context, beginn time.Time) error {
	return s.SetSetting(ctx, nachtlaufSchluessel, strconv.FormatInt(beginn.Unix(), 10))
}

// ErfuellteWuenscheAbraeumen löscht erfüllte Wünsche (samt allen, die sich
// angeschlossen haben, wish_dabei) — aber nur solche, die an einem
// früheren Tag erfüllt wurden: Wann genau, speichert Bobcine nicht (nur
// den Tag, Datenschutz). Was heute erfüllt wurde — auch im Durchlauf
// dieser Nacht —, bleibt bis zum nächsten Nachtlauf stehen.
func (s *Store) ErfuellteWuenscheAbraeumen(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM wish WHERE state = 'done' AND updated_at < ?`, heute())
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// neuigkeitenSeit: ab wann die Neuigkeiten zählen — der letzte Nachtlauf,
// aber nie weiter zurück als fallback (ohne Nachtlauf: wie bisher).
func (s *Store) neuigkeitenSeit(ctx context.Context, fallback time.Time) time.Time {
	if n := s.NachtlaufZuletzt(ctx); n.After(fallback) {
		return n
	}
	return fallback
}
