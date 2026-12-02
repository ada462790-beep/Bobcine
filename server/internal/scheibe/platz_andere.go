// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !unix

package scheibe

// FreierPlatz: ohne Statfs unbekannt (0) — die Prüfung entfällt dann.
func FreierPlatz(dir string) uint64 { return 0 }
