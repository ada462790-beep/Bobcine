// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build linux

package leise

import (
	"errors"
	"os"
	"syscall"
)

func oeffnen(pfad string) (*os.File, error) {
	f, err := os.OpenFile(pfad, os.O_RDONLY|syscall.O_NOATIME, 0)
	if err == nil {
		return f, nil
	}
	// Nicht Besitzer der Datei (typisch: Medien gehören einem anderen
	// Benutzer auf dem NAS) — dann eben gewöhnlich.
	if errors.Is(err, syscall.EPERM) {
		return os.Open(pfad)
	}
	return nil, err
}
