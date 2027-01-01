// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Das Laufwerk läuft wirklich voll, mitten im Schreiben: Windows meldet
// ERROR_DISK_FULL, der Download bleibt stehen und sagt warum, und mit Platz
// geht er dort weiter. BOBCINE_TEST_KLEINES_LAUFWERK (desktop.yml) zeigt auf
// ein Laufwerk von wenigen Megabyte; ohne läuft der Test nicht.
func TestDownloadLaufwerkWirklichVoll(t *testing.T) {
	platte := os.Getenv("BOBCINE_TEST_KLEINES_LAUFWERK")
	if platte == "" {
		t.Skip("kein kleines Laufwerk")
	}
	frei, err := freierPlatz(platte)
	if err != nil || frei < 4<<20 || frei > 200<<20 {
		t.Fatalf("Laufwerk %s: frei %d (%v)", platte, frei, err)
	}
	ballast := filepath.Join(platte, "ballast.bin")
	if err := os.WriteFile(ballast, make([]byte, frei/2), 0o600); err != nil {
		t.Fatal(err)
	}
	u := neueDlUmgebung(t) // frei lügt: „ein Terabyte" — so kommt es zum Schreibfehler
	u.srv.film("a", int(frei)*3/4, "Film.mkv")
	if err := u.app.dl.OrdnerSetzen(platte); err != nil {
		t.Fatal(err)
	}
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	e := u.wartenAuf("token-alex", dlFehler, dlGrundPlatz)
	if e.Geladen <= 0 || e.Geladen >= e.Groesse {
		t.Errorf("geladen %d von %d", e.Geladen, e.Groesse)
	}
	if kat, err := os.ReadFile(filepath.Join(u.lokal, "downloads.json")); err != nil || !strings.Contains(string(kat), dlGrundPlatz) {
		t.Errorf("Liste: %v", err)
	}
	if err := os.Remove(ballast); err != nil {
		t.Fatal(err)
	}
	u.web("token-alex", "dlWeiter", map[string]any{"ids": []string{e.ID}})
	u.wartenAuf("token-alex", dlFertig, "")
	u.srv.mu.Lock()
	bereiche := strings.Join(u.srv.bereiche, " | ")
	u.srv.mu.Unlock()
	if !strings.Contains(bereiche, "bytes=") {
		t.Errorf("begann vorn statt fortzusetzen: %s", bereiche)
	}
}
