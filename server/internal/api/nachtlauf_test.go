// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"testing"
	"time"
)

// Der Nachtlauf läuft höchstens einmal in zwölf Stunden — auch wenn
// mehrere Bibliotheken nacheinander ihren geplanten Durchlauf haben — und
// merkt sich seinen Beginn für die Neuigkeiten.
func TestNachtlaufEinmalAmTag(t *testing.T) {
	h := newHarness(t)
	jetzt := time.Now()
	if !h.api.Nachtlauf(t.Context(), jetzt) {
		t.Fatal("erster Nachtlauf läuft nicht")
	}
	if z := h.st.NachtlaufZuletzt(t.Context()); z.Unix() != jetzt.Unix() {
		t.Errorf("Beginn nicht gemerkt: %v", z)
	}
	if h.api.Nachtlauf(t.Context(), jetzt.Add(time.Hour)) {
		t.Error("zweiter Nachtlauf eine Stunde später")
	}
	if !h.api.Nachtlauf(t.Context(), jetzt.Add(13*time.Hour)) {
		t.Error("am nächsten Morgen läuft er nicht")
	}
}
