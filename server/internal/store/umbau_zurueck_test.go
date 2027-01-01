// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"os"
	"path/filepath"
	"testing"
)

// Gibt eine neue Fassung nach dem Umbau der Datenbank auf, bekommt die vorige
// ihren Stand zurück — sonst öffnet sie sie nicht mehr, und der Server steht.
func TestUmbauZuruecknehmen(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "bobcine.db")
	if s := SchemaStandVon(pfad); s != 0 {
		t.Fatalf("Stand ohne Datei: %d", s)
	}
	if _, err := os.Stat(pfad); err == nil {
		t.Fatal("das Nachsehen hat eine Datenbank angelegt")
	}
	st, err := Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateAccount(t.Context(), NewAccount{Name: "Alex", IsOwner: true, LockKind: "password", Secret: "einsehrgutespasswort"}); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting(t.Context(), "probe", "vor dem update")
	if _, err := st.DB().Exec(`PRAGMA user_version = 24`); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	if s := SchemaStandVon(pfad); s != 24 {
		t.Fatalf("Stand: %d", s)
	}

	// Ohne Umbau gibt es nichts zurückzunehmen.
	if err := UmbauZuruecknehmen(pfad, 24); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pfad + ".wiederherstellen"); err == nil {
		t.Fatal("bereitgelegt, obwohl nichts umgebaut wurde")
	}

	// Die neue Fassung baut um (und scheitert danach).
	if st, err = Open(pfad); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting(t.Context(), "probe", "umgebaut")
	_ = st.Close()
	if err := UmbauZuruecknehmen(pfad, 23); err == nil {
		t.Fatal("ein fremder Stand darf nicht bereitgelegt werden")
	}
	if err := UmbauZuruecknehmen(pfad, 24); err != nil {
		t.Fatal(err)
	}
	if _, err := wiederherstellenWennBereit(pfad); err != nil {
		t.Fatal(err)
	}
	if s := SchemaStandVon(pfad); s != 24 {
		t.Fatalf("die vorige Fassung fände Stand %d", s)
	}
	if st, err = Open(pfad); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if v := st.Setting(t.Context(), "probe", ""); v != "vor dem update" {
		t.Fatalf("Inhalt: %q", v)
	}
}
