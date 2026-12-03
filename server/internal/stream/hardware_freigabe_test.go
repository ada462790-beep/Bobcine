// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package stream

import "testing"

// Ohne Freigabe (Bobcine Plus fehlt) wird in Software umgewandelt, auch
// wenn die Hardware geht; mit Freigabe wie bisher.
func TestHardwareFreigabe(t *testing.T) {
	h := NeueHardware(nil, HWAuto, "/dev/null")
	h.geht[HWVAAPI] = true
	if h.Aktiv() != HWVAAPI {
		t.Fatalf("ohne Freigabe-Funktion: %q", h.Aktiv())
	}
	frei := false
	h.Freigabe = func() bool { return frei }
	if h.Aktiv() != "" {
		t.Fatalf("ohne Plus: %q", h.Aktiv())
	}
	frei = true
	if h.Aktiv() != HWVAAPI {
		t.Fatalf("mit Plus: %q", h.Aktiv())
	}
}
