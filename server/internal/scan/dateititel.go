// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import (
	"path/filepath"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// Die Zuordnung sucht einen schon einmal zugeordneten Film beim Neuladen
// nach dem Namen seiner Dateien (meta/nachpruefen.go) — mit derselben
// Lesart wie der Durchlauf.
func init() { meta.DateititelLesen = DateititelFuer }

// DateititelFuer: Titel und Jahr, die die Datei pfad in der Bibliothek lib
// nach ihrem Namen hätte („_Matrix/The Animatrix/The Animatrix - a.m2ts"
// → „The Animatrix", 0).
func DateititelFuer(lib store.Library, pfad string) (string, int) {
	rel, err := filepath.Rel(lib.Path, pfad)
	if err != nil {
		return "", 0
	}
	dirs := splitDirs(rel)
	g := teileKlaeren(ParseFuer(pfad, dirs, lib.Kind), pfad, dirs, lib.Kind, nil)
	if g.Kind != "movie" {
		return "", 0
	}
	return huebsch(store.NFC(g.Title)), g.Year
}
