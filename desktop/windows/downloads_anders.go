// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !windows

package main

import (
	"errors"
	"syscall"
)

// freierPlatz und plattVoll gibt es hier nur, damit die Tests überall
// laufen; die App selbst: downloads_windows.go.
func freierPlatz(ordner string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(vorhandenerOrdner(ordner), &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

func plattVoll(err error) bool { return errors.Is(err, syscall.ENOSPC) }
