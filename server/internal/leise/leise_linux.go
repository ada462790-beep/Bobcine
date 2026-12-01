// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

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
