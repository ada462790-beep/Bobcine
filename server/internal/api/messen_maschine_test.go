// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import "testing"

// Die Abfragen des Helfers und die Gesundheitsprüfung laden die Datenbank
// nicht nach; Filmübertragungen zählen nicht als „langsame Anfrage“.
func TestMaschinenAnfragenUndUebertragungen(t *testing.T) {
	for _, f := range []struct {
		pfad              string
		maschine, tragung bool
	}{
		{"/api/v1/helfer/holen", true, false},
		{"/api/v1/helfer/hallo", true, false},
		{"/api/v1/helfer/auftraege/k_1/puls", true, false},
		{"/api/v1/helfer/auftraege/k_1/quelle", true, true},
		{"/api/v1/helfer/auftraege/k_1/ergebnis", true, true},
		{"/api/v1/helfer/auftraege/k_1/fertig", true, true},
		{"/api/v1/health", true, false},
		{"/api/v1/home", false, false},
		{"/api/v1/admin/kodieren", false, false},
		{"/api/v1/hello", false, false},
	} {
		if got := maschinenAnfrage(f.pfad); got != f.maschine {
			t.Errorf("maschinenAnfrage(%s) = %v", f.pfad, got)
		}
		if got := uebertragung(f.pfad); got != f.tragung {
			t.Errorf("uebertragung(%s) = %v", f.pfad, got)
		}
	}
}
