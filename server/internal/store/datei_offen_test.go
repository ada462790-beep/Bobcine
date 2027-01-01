// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const umgebungZweiter = "BOBCINE_TEST_ZWEITER_PROZESS"

// Der zweite Prozess für den Test unten (bobcine zuruecksetzen).
func TestZweiterProzess(t *testing.T) {
	pfad := os.Getenv(umgebungZweiter)
	if pfad == "" {
		t.Skip("nur als zweiter Prozess")
	}
	st, err := Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Accounts(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}

// „bobcine zuruecksetzen" öffnet die Datenbank des laufenden Servers und
// schliesst sie wieder. Der Server arbeitet danach weiter — auch wenn er
// ihre Seiten inzwischen im Speicher gehalten hat.
func TestZweiterProzessNimmtDasSchreibprotokollNichtWeg(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "bobcine.db")
	st, err := Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.CreateAccount(t.Context(), NewAccount{Name: "Lea"}); err != nil {
		t.Fatal(err)
	}
	st.haltenDurchgang(t.Context())
	st.vorladen(t.Context(), true)
	st.vorladen(t.Context(), false)

	zweiter := exec.Command(os.Args[0], "-test.run=^TestZweiterProzess$")
	zweiter.Env = append(os.Environ(), umgebungZweiter+"="+pfad)
	if out, err := zweiter.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if _, err := os.Stat(pfad + "-wal"); err != nil {
		t.Errorf("das Schreibprotokoll ist weg: %v", err)
	}
	if _, err := st.CreateAccount(t.Context(), NewAccount{Name: "Noa"}); err != nil {
		t.Fatalf("der Server kann nicht mehr schreiben: %v", err)
	}
	if a, err := st.Accounts(t.Context()); err != nil || len(a) != 2 {
		t.Fatalf("%d Profile, %v", len(a), err)
	}
}
