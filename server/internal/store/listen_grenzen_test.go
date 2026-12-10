// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"errors"
	"fmt"
	"testing"
)

// Höchstens ListenJeKonto Listen je Konto und TitelJeListe Titel je Liste —
// mit einer Meldung, die sagt, was los ist. Ein Titel, der schon drin
// steht, ist auch an der Grenze kein Fehler.
func TestListenGrenzen(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	anna, err := st.CreateAccount(ctx, NewAccount{Name: "Anna"})
	if err != nil {
		t.Fatal(err)
	}
	ben, err := st.CreateAccount(ctx, NewAccount{Name: "Ben"})
	if err != nil {
		t.Fatal(err)
	}
	var erste *Liste
	for i := range ListenJeKonto {
		l, err := st.ListeAnlegen(ctx, anna.ID, fmt.Sprintf("Liste %d", i))
		if err != nil {
			t.Fatalf("Liste %d: %v", i, err)
		}
		if erste == nil {
			erste = l
		}
	}
	if _, err := st.ListeAnlegen(ctx, anna.ID, "Eine zu viel"); !errors.Is(err, ErrZuVieleListen) {
		t.Fatalf("Liste über der Grenze: %v", err)
	}
	// Die Grenze gilt je Konto.
	if _, err := st.ListeAnlegen(ctx, ben.ID, "Bens erste"); err != nil {
		t.Fatalf("anderes Konto: %v", err)
	}
	// Eine gelöscht, eine neue geht wieder.
	if err := st.ListeLoeschen(ctx, anna.ID, erste.ID); err != nil {
		t.Fatal(err)
	}
	liste, err := st.ListeAnlegen(ctx, anna.ID, "Wieder Platz")
	if err != nil {
		t.Fatalf("nach dem Löschen: %v", err)
	}

	// Titel: die Liste direkt bis kurz vor die Grenze füllen.
	lib, err := st.CreateLibrary(ctx, "Filme", "movie", t.TempDir(), "de")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, `
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO item (id, library_id, kind, title, sort_title, added_at, updated_at)
		SELECT 'it-' || i, ?, 'movie', 'Film ' || i, 'film ' || i, 0, 0 FROM n`, TitelJeListe+1, lib.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO playlist_item (playlist_id, item_id, ord, added_by)
		SELECT ?, id, CAST(substr(id, 4) AS INTEGER), ? FROM item
		 WHERE id LIKE 'it-%' AND CAST(substr(id, 4) AS INTEGER) < ?`, liste.ID, anna.ID, TitelJeListe); err != nil {
		t.Fatal(err)
	}
	if err := st.ListeHinzufuegen(ctx, anna.ID, liste.ID, fmt.Sprintf("it-%d", TitelJeListe)); err != nil {
		t.Fatalf("letzter Platz: %v", err)
	}
	if err := st.ListeHinzufuegen(ctx, anna.ID, liste.ID, fmt.Sprintf("it-%d", TitelJeListe+1)); !errors.Is(err, ErrListeVoll) {
		t.Fatalf("Titel über der Grenze: %v", err)
	}
	if err := st.ListeHinzufuegen(ctx, anna.ID, liste.ID, "it-1"); err != nil {
		t.Fatalf("schon drin, an der Grenze: %v", err)
	}
	l, err := st.Liste(ctx, anna.ID, liste.ID)
	if err != nil {
		t.Fatal(err)
	}
	if l.Anzahl != TitelJeListe {
		t.Fatalf("%d Titel, erwartet %d", l.Anzahl, TitelJeListe)
	}
}
