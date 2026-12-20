// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"testing"
	"time"
)

// Ist die Datenbank kurz nach dem Nachladen schon wieder verdrängt (etwas
// anderes liest Gigabytes), lädt Bobcine nicht jede Minute neu — so lief es
// eine ganze Nacht lang, angestossen von den Anfragen des Helfers.
func TestNachladenHoechstensAlleViertelstunde(t *testing.T) {
	s := testStore(t)
	letztesNachladen.Store(0)
	knappGemeldet.Store(0)
	t.Cleanup(func() { letztesNachladen.Store(0) })
	jetzt := time.Now()
	if !s.nachladenErlaubt(jetzt) {
		t.Fatal("erstes Nachladen nicht erlaubt")
	}
	for _, spaeter := range []time.Duration{time.Minute, 5 * time.Minute, nachladenAbstand - time.Second} {
		if s.nachladenErlaubt(jetzt.Add(spaeter)) {
			t.Errorf("nach %v schon wieder nachgeladen", spaeter)
		}
	}
	if !s.nachladenErlaubt(jetzt.Add(nachladenAbstand + time.Second)) {
		t.Error("nach dem Abstand nicht wieder erlaubt")
	}
	if knappGemeldet.Load() == 0 {
		t.Error("„Arbeitsspeicher knapp“ nicht gemeldet")
	}
}
