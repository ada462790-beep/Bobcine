// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !linux

package main

import "io"

// Ausserhalb von Linux läuft Bobcine nicht als Docker-Container mit fremdem
// Benutzer — nichts zu wechseln.
func alsBesitzerDer(string) error { return nil }

// ohneEcho: ausserhalb von Linux bleibt die Anzeige an.
func ohneEcho(io.Reader) func() { return func() {} }
