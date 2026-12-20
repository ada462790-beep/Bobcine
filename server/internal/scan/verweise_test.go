// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Ein Verweis in den Datenordner (etwa auf die Datenbank) wird nicht
// aufgenommen. Verweise auf eine andere Freigabe schon — auf einem NAS
// ist das üblich.
func TestVerweisInDatenordner(t *testing.T) {
	alt := geschuetzt.Load()
	t.Cleanup(func() { geschuetzt.Store(alt) })

	daten := t.TempDir()
	DatenordnerSchuetzen(daten)
	geheim := filepath.Join(daten, "bobcine.db")
	if err := os.WriteFile(geheim, []byte("geheim"), 0o600); err != nil {
		t.Fatal(err)
	}
	andere := t.TempDir() // eine zweite Freigabe
	fremd := filepath.Join(andere, "film.mkv")
	_ = os.WriteFile(fremd, []byte("bild"), 0o644)

	medien := t.TempDir()
	echt := filepath.Join(medien, "Filme", "01 - echt.mkv")
	_ = os.MkdirAll(filepath.Dir(echt), 0o755)
	_ = os.WriteFile(echt, []byte("bild"), 0o644)
	if err := os.Symlink(geheim, filepath.Join(medien, "Filme", "02 - datenbank.mkv")); err != nil {
		t.Skip("keine Verweise möglich:", err)
	}
	_ = os.Symlink(fremd, filepath.Join(medien, "Filme", "03 - andere-freigabe.mkv"))

	ergebnis := map[string]bool{}
	_ = filepath.WalkDir(medien, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			ergebnis[d.Name()] = VerweisInDatenordner(p, d)
		}
		return nil
	})
	want := map[string]bool{"01 - echt.mkv": false, "02 - datenbank.mkv": true, "03 - andere-freigabe.mkv": false}
	for name, w := range want {
		if ergebnis[name] != w {
			t.Errorf("%s: gesperrt=%v, erwartet %v", name, ergebnis[name], w)
		}
	}
}

// Nur nach dem Namen: erkennt Pfade im Datenordner, liest nichts von der
// Platte — und löst darum auch keine Verweise auf (das bleibt InDatenordner).
func TestInDatenordnerNachName(t *testing.T) {
	alt := geschuetzt.Load()
	t.Cleanup(func() { geschuetzt.Store(alt) })
	daten := t.TempDir()
	DatenordnerSchuetzen(daten)
	if !InDatenordnerNachName(filepath.Join(daten, "bobcine.db")) {
		t.Error("Datei im Datenordner nicht erkannt")
	}
	if !InDatenordnerNachName(filepath.Join(daten, "a", "..", "b.mkv")) {
		t.Error("Pfad mit .. im Datenordner nicht erkannt")
	}
	if InDatenordnerNachName(filepath.Join(filepath.Dir(daten), "anderes", "film.mkv")) {
		t.Error("Pfad ausserhalb als Datenordner erkannt")
	}
	if InDatenordnerNachName("/gibt/es/nicht/film.mkv") {
		t.Error("fremder Pfad als Datenordner erkannt")
	}
}
