// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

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
