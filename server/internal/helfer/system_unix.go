// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build unix

package helfer

import "syscall"

// benutzt und vollbild: Unter Linux läuft der Helfer meist ohne
// Bildschirm (Docker, Server); eine verlässliche Abfrage für alle
// Oberflächen (X11, Wayland, keine) gibt es nicht. Die Einstellungen
// wirken dort nicht.
func benutzt() bool  { return false }
func vollbild() bool { return false }

// freierPlatz im Ordner in Bytes (für den Benutzer verfügbar), -1 =
// unbekannt.
func freierPlatz(ordner string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(ordner, &st); err != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}
