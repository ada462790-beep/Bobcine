// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// sperrenAuf zählt die Dateisperren dieses Prozesses auf pfad.
func sperrenAuf(t *testing.T, pfad string) int {
	t.Helper()
	roh, err := os.ReadFile("/proc/locks")
	if err != nil {
		t.Skip(err)
	}
	info, err := os.Stat(pfad)
	if err != nil {
		t.Fatal(err)
	}
	inode := fmt.Sprintf(":%d ", info.Sys().(*syscall.Stat_t).Ino)
	n := 0
	for _, z := range strings.Split(string(roh), "\n") {
		if strings.Contains(z, fmt.Sprintf(" %d ", os.Getpid())) && strings.Contains(z, inode) {
			n++
		}
	}
	return n
}

// Das Vorladen und Halten der Seiten nimmt SQLite die Sperre nicht weg,
// mit der es anderen Programmen sagt, dass die Datenbank offen ist.
func TestSperreBleibtBeimHalten(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "bobcine.db")
	st, err := Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.CreateAccount(t.Context(), NewAccount{Name: "Lea"}); err != nil {
		t.Fatal(err)
	}
	if sperrenAuf(t, pfad) == 0 {
		t.Skip("dieses System zeigt die Sperre nicht")
	}
	st.haltenDurchgang(t.Context())
	st.vorladen(t.Context(), true)
	st.vorladen(t.Context(), false)
	if sperrenAuf(t, pfad) == 0 {
		t.Fatal("die Sperre auf der Datenbank ist weg")
	}
}
