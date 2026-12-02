// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"os"
	"testing"
)

// Die Tests sprechen Bobcine über 127.0.0.1 an — wie die Gesundheitsprüfung
// im eigenen Container. Ohne Container (nativ) gälte 127.0.0.1 als „der
// Rechner selbst" und damit als unterwegs (heimnetz.go); darum laufen die
// Tests so, als läge Bobcine in seinem eigenen Container-Netz. Wer etwas
// anderes prüft, setzt die Sicht mit mitSicht.
func TestMain(m *testing.M) {
	sichtFinden = func() netzSicht {
		s := eigeneSicht()
		s.bruecke, s.hostNetz = true, false
		return s
	}
	os.Exit(m.Run())
}
