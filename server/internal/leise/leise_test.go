// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package leise

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestOeffnenLiest(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "film.mkv")
	if err := os.WriteFile(pfad, []byte("inhalt"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Oeffnen(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	if string(b) != "inhalt" {
		t.Fatalf("gelesen: %q", b)
	}
}

func TestOeffnenFehltBleibtFehler(t *testing.T) {
	_, err := Oeffnen(filepath.Join(t.TempDir(), "gibt-es-nicht"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Fehler: %v", err)
	}
}
