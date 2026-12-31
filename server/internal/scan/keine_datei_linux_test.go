// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Eine Leitung, die wie ein Film heisst, hielt jeden Durchlauf auf.
func TestLeitungIstKeinFilm(t *testing.T) {
	dir := t.TempDir()
	rohr := filepath.Join(dir, "Rohr (2000).mkv")
	if err := syscall.Mkfifo(rohr, 0o600); err != nil {
		t.Skip(err)
	}
	film := filepath.Join(dir, "Film (2001).mkv")
	if err := os.WriteFile(film, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for ziel, name := range map[string]string{rohr: "Verweis (2002).mkv", film: "Echt (2003).mkv", "/dev/null": "Null (2004).mkv"} {
		if err := os.Symlink(ziel, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	eintraege, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range eintraege {
		soll := e.Name() != "Film (2001).mkv" && e.Name() != "Echt (2003).mkv"
		if got := keineDatei(filepath.Join(dir, e.Name()), e); got != soll {
			t.Errorf("%s: %v", e.Name(), got)
		}
	}
}
