// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !windows

package update

import "syscall"

func neuAusfuehren(pfad string, argv, env []string) error {
	return syscall.Exec(pfad, argv, env)
}
