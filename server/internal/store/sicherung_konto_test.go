// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// Ein gelöschtes Konto verschwindet auch aus den Sicherungen — sonst holte
// „Wiederherstellen" es samt Name und PIN zurück. Was andere davon haben
// (ein Wunsch, dem sich jemand angeschlossen hat, Titel in einer fremden
// geteilten Liste), bleibt auch in der Sicherung bei ihnen.
func TestSicherungenKontoLoeschen(t *testing.T) {
	ordner := t.TempDir()
	st, err := Open(filepath.Join(ordner, "bobcine.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	besitzer, _ := st.CreateAccount(ctx, NewAccount{Name: "Besitzerin", IsOwner: true, LockKind: "pin", Secret: "1111"})
	weg, _ := st.CreateAccount(ctx, NewAccount{Name: "Zauberlehrling", LockKind: "pin", Secret: "1234"})
	lib, _ := st.CreateLibrary(ctx, "Filme", "movie", t.TempDir(), "de")
	it := &Item{LibraryID: lib.ID, Kind: "movie", Title: "Nordlicht", MatchState: "matched"}
	_ = st.UpsertItem(ctx, it)
	_ = st.SaveProgress(ctx, weg.ID, it.ID, 33_000, 600_000)
	_ = st.SaveProgress(ctx, besitzer.ID, it.ID, 44_000, 600_000)
	if _, err := st.IssueToken(ctx, weg.ID, "Handy", "phone"); err != nil {
		t.Fatal(err)
	}
	geteilt, _ := st.ListeAnlegen(ctx, besitzer.ID, "Filmabend")
	ja := true
	_ = st.ListeAendern(ctx, besitzer.ID, geteilt.ID, nil, &ja, &ja)
	_ = st.ListeHinzufuegen(ctx, weg.ID, geteilt.ID, it.ID)
	if _, err := st.WunschAnlegen(ctx, weg.ID, WunschDaten{Titel: "Einsamer Wunsch", Jahr: 2001}); err != nil {
		t.Fatal(err)
	}
	gemeinsam, _ := st.WunschAnlegen(ctx, weg.ID, WunschDaten{Titel: "Gemeinsamer Wunsch", Jahr: 2002})
	if _, err := st.WunschAnlegen(ctx, besitzer.ID, WunschDaten{Titel: "Gemeinsamer Wunsch", Jahr: 2002}); err != nil {
		t.Fatal(err)
	}

	sicherungen := filepath.Join(ordner, "sicherungen")
	if err := st.Sichern(ctx, sicherungen); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteAccount(ctx, weg.ID); err != nil {
		t.Fatal(err)
	}
	if err := SicherungenKontoLoeschen(ctx, sicherungen, weg.ID); err != nil {
		t.Fatal(err)
	}
	s1 := sicherungsPfad(sicherungen, 1)
	roh, _ := os.ReadFile(s1)
	for _, s := range []string{"Zauberlehrling", "Einsamer Wunsch"} {
		if bytes.Contains(roh, []byte(s)) {
			t.Errorf("%q steht noch in der Sicherung", s)
		}
	}
	db, err := sql.Open("sqlite3", s1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for q, soll := range map[string]int{
		`SELECT count(*) FROM account WHERE id = ?`:          0,
		`SELECT count(*) FROM token WHERE account_id = ?`:    0,
		`SELECT count(*) FROM progress WHERE account_id = ?`: 0,
		`SELECT count(*) FROM wish WHERE account_id = ?`:     0,
	} {
		var n int
		if err := db.QueryRow(q, weg.ID).Scan(&n); err != nil || n != soll {
			t.Errorf("%s: %d %v", q, n, err)
		}
	}
	var konto string
	if err := db.QueryRow(`SELECT account_id FROM wish WHERE id = ?`, gemeinsam.ID).Scan(&konto); err != nil || konto != besitzer.ID {
		t.Errorf("gemeinsamer Wunsch in der Sicherung: %q %v", konto, err)
	}
	var n int
	_ = db.QueryRow(`SELECT count(*) FROM playlist_item WHERE playlist_id = ? AND added_by = ?`, geteilt.ID, besitzer.ID).Scan(&n)
	if n != 1 {
		t.Errorf("Titel in der fremden geteilten Liste: %d", n)
	}
	if err := pruefeDatei(s1); err != nil {
		t.Fatal(err)
	}
	// Das Konto des Besitzers lässt sich so nie löschen.
	if err := SicherungenKontoLoeschen(ctx, sicherungen, besitzer.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM account WHERE id = ?`, besitzer.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("Besitzer aus der Sicherung gelöscht: %d %v", n, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM progress WHERE account_id = ?`, besitzer.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("Stand des Besitzers in der Sicherung: %d %v", n, err)
	}
}
