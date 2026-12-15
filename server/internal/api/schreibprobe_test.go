// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOrdnerBeschreibbar(t *testing.T) {
	dir := t.TempDir()
	if !ordnerBeschreibbar(dir) {
		t.Fatal("beschreibbarer Ordner gilt als schreibgeschützt")
	}
	if eintraege, _ := os.ReadDir(dir); len(eintraege) != 0 {
		t.Errorf("Probedatei liegen geblieben: %v", eintraege)
	}
	// Ein fehlender Ordner ist kein Schreibschutz (das meldet der Scan).
	if !ordnerBeschreibbar(filepath.Join(dir, "gibtsnicht")) {
		t.Error("fehlender Ordner gilt als schreibgeschützt")
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("Rechte lassen sich hier nicht wegnehmen")
	}
	nur := filepath.Join(dir, "nurlesen")
	if err := os.Mkdir(nur, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(nur, 0o755)
	if ordnerBeschreibbar(nur) {
		t.Error("Ordner ohne Schreibrecht gilt als beschreibbar")
	}
}
