// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !unix

package api

import "os"

// rechteWieOriginal: ausserhalb von Unix nur die Rechte-Bits (siehe
// kodier_rechte_unix.go).
func rechteWieOriginal(neu, original string) {
	if info, err := os.Stat(original); err == nil {
		_ = os.Chmod(neu, info.Mode().Perm())
	}
}
