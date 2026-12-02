// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !windows

package main

import (
	"fmt"
	"os"
)

// Auf anderen Systemen lässt sich das Paket übersetzen und testen (die
// Serverliste, die Adressen, der Update-Hinweis), aber kein Fenster öffnen.
func starten(optionen) int {
	fmt.Fprintln(os.Stderr, "Bobcine für Windows läuft nur unter Windows. Im Browser geht Bobcine überall.")
	return 2
}
