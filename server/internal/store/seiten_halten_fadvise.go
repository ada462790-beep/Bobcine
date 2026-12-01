// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux && (amd64 || arm64)

package store

import (
	"os"
	"syscall"
)

// zufaelligLesen: POSIX_FADV_RANDOM — beim Berühren nichts auf Vorrat
// vorauslesen.
func zufaelligLesen(f *os.File) {
	_, _, _ = syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, 1, 0, 0)
}
