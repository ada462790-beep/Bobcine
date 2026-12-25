// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"context"
	"testing"
	"time"
)

// Der Nachtlauf räumt erfüllte Wünsche von früheren Tagen weg — samt
// allen, die sich angeschlossen hatten. Heute erfüllte, offene und
// abgelehnte bleiben.
func TestErfuellteWuenscheAbraeumen(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, _ := s.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	b, _ := s.CreateAccount(ctx, NewAccount{Name: "B"})
	neu := func(titel string) string {
		t.Helper()
		w, err := s.WunschAnlegen(ctx, a.ID, WunschDaten{Titel: titel})
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	gestern, heuteErfuellt, offen, abgelehnt := neu("Gestern"), neu("Heute"), neu("Offen"), neu("Abgelehnt")
	if _, err := s.WunschAnlegen(ctx, b.ID, WunschDaten{Titel: "Gestern"}); err != nil {
		t.Fatal(err)
	}
	for id, st := range map[string]string{gestern: "done", heuteErfuellt: "done", abgelehnt: "declined"} {
		if _, err := s.db.ExecContext(ctx, `UPDATE wish SET state = ? WHERE id = ?`, st, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE wish SET updated_at = ? WHERE id IN (?, ?)`, heute()-86400, gestern, abgelehnt); err != nil {
		t.Fatal(err)
	}
	// In UTC gerechnet, wie heute(): unabhängig von der Zeitzone des Rechners.
	n, err := s.erfuellteWuenscheAbraeumen(ctx, time.Now().UTC())
	if err != nil || n != 1 {
		t.Fatalf("abgeräumt: %d %v", n, err)
	}
	rest := map[string]bool{}
	for _, w := range append(ohneFehler(s.Wishes(ctx, a.ID, true)), ohneFehler(s.Wishes(ctx, b.ID, false))...) {
		rest[w.ID] = true
	}
	if rest[gestern] || !rest[heuteErfuellt] || !rest[offen] || !rest[abgelehnt] {
		t.Errorf("übrig: %v", rest)
	}
	var dabei int
	_ = s.db.QueryRowContext(ctx, `SELECT count(*) FROM wish_dabei WHERE wish_id = ?`, gestern).Scan(&dabei)
	if dabei != 0 {
		t.Errorf("Angeschlossene bleiben hängen: %d", dabei)
	}
}

func ohneFehler[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Die Neuigkeiten zeigen nach einem Nachtlauf nur, was seither dazukam;
// ein heute erfüllter Wunsch steht weiter da.
func TestNeuigkeitenSeitNachtlauf(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, _ := s.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	lib, _ := s.CreateLibrary(ctx, "Mediathek", "movie", t.TempDir(), "de")
	film := func(titel string, at time.Time) string {
		t.Helper()
		it := &Item{LibraryID: lib.ID, Kind: "movie", Title: titel, MatchState: "matched"}
		if err := s.UpsertItem(ctx, it); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE item SET added_at = ?, zuletzt_neu = ? WHERE id = ?`, at.Unix(), at.Unix(), it.ID); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	film("Vorher", time.Now().Add(-3*time.Hour))
	film("Nachher", time.Now().Add(-time.Minute))
	if _, err := s.WunschAnlegen(ctx, a.ID, WunschDaten{Titel: "Nachher"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WuenscheErfuellen(ctx); err != nil {
		t.Fatal(err)
	}
	q := Query{Libraries: []string{lib.ID}}
	zaehlen := func() (neu int, wunsch bool) {
		t.Helper()
		liste, err := s.Neuigkeiten(ctx, q, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range liste {
			switch n.Art {
			case "neu":
				neu = n.Anzahl
				if neu == 0 {
					neu = 1
				}
			case "wunsch":
				wunsch = true
			}
		}
		return
	}
	if n, wunsch := zaehlen(); n != 2 || !wunsch {
		t.Fatalf("ohne Nachtlauf: %d neu, Wunsch %v", n, wunsch)
	}
	if err := s.NachtlaufMerken(ctx, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, wunsch := zaehlen(); n != 1 || !wunsch {
		t.Fatalf("nach dem Nachtlauf nur „Nachher“ und der heute erfüllte Wunsch: %d neu, Wunsch %v", n, wunsch)
	}
}

// Der Nachtlauf denkt in Ortszeit, updated_at ist ein UTC-Tag: Ein Wunsch,
// der in der Schweiz um 00:30 erfüllt wurde (23:30 UTC am Vortag), bleibt
// im Nachtlauf um 4 Uhr derselben Nacht stehen; einer vom Tag davor geht.
func TestErfuellteWuenscheZeitzone(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, _ := s.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	mez := time.FixedZone("MEZ", 3600)
	nachtlauf := time.Date(2026, 12, 26, 4, 0, 0, 0, mez)
	utcTag := func(tt time.Time) int64 { return tt.UTC().Truncate(24 * time.Hour).Unix() }
	faelle := map[string]int64{
		"heute nacht": utcTag(time.Date(2026, 12, 26, 0, 30, 0, 0, mez)), // 25.12. UTC
		"vorgestern":  utcTag(time.Date(2026, 12, 24, 12, 0, 0, 0, mez)),
	}
	ids := map[string]string{}
	for titel, tag := range faelle {
		w, err := s.WunschAnlegen(ctx, a.ID, WunschDaten{Titel: titel})
		if err != nil {
			t.Fatal(err)
		}
		ids[titel] = w.ID
		if _, err := s.db.ExecContext(ctx, `UPDATE wish SET state = 'done', updated_at = ? WHERE id = ?`, tag, w.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.erfuellteWuenscheAbraeumen(ctx, nachtlauf); err != nil || n != 1 {
		t.Fatalf("abgeräumt: %d %v", n, err)
	}
	rest := map[string]bool{}
	for _, w := range ohneFehler(s.Wishes(ctx, a.ID, true)) {
		rest[w.ID] = true
	}
	if !rest[ids["heute nacht"]] || rest[ids["vorgestern"]] {
		t.Errorf("übrig: %v", rest)
	}
}
