// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build windows

package update

import "errors"

func neuAusfuehren(pfad string, argv, env []string) error {
	return errors.New("auf Windows startet Bobcine über einen neuen Prozess")
}
