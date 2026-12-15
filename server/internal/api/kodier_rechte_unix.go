// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build unix

package api

import (
	"os"
	"syscall"
)

// rechteWieOriginal gibt der neuen Datei die Zugriffsrechte und, wenn
// Bobcine es darf, Besitzer und Gruppe des Originals. Fehler bleiben still:
// Dann hat die Datei die Rechte, mit denen Bobcine sie angelegt hat.
func rechteWieOriginal(neu, original string) {
	info, err := os.Stat(original)
	if err != nil {
		return
	}
	_ = os.Chmod(neu, info.Mode().Perm())
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		_ = os.Chown(neu, int(st.Uid), int(st.Gid))
	}
}
