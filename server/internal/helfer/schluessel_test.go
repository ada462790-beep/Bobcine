// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Der Schlüssel in helfer.json: unter Windows geschützt (DPAPI), sonst wie
// bisher im Klartext in einer Datei nur für den Benutzer. Eine kopierte
// Datei mit geschütztem Schlüssel gilt woanders nicht als gekoppelt.
func TestKonfigSchluessel(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "helfer.json")
	k := NeueKonfig()
	k.Server, k.HelferID, k.Schluessel = "http://nas:8097", "h1", "geheimer-schluessel"
	if err := SpeichereKonfig(pfad, k); err != nil {
		t.Fatal(err)
	}
	roh, _ := os.ReadFile(pfad)
	if schutzMoeglich == strings.Contains(string(roh), "geheimer-schluessel") {
		t.Fatalf("Klartext in der Datei (DPAPI %v): %s", schutzMoeglich, roh)
	}
	g, err := LadeKonfig(pfad)
	if err != nil || g.Schluessel != "geheimer-schluessel" || !g.Gekoppelt() || g.SchluesselGeschuetzt != "" {
		t.Fatalf("gelesen: %+v %v", g, err)
	}

	// Abgemeldet (die Windows-App leert „schluessel"): kein alter
	// geschützter Wert bleibt liegen.
	g.Schluessel = ""
	if err := SpeichereKonfig(pfad, g); err != nil {
		t.Fatal(err)
	}
	roh, _ = os.ReadFile(pfad)
	if strings.Contains(string(roh), "schluesselGeschuetzt") {
		t.Fatalf("geschützter Schlüssel nach dem Abmelden noch da: %s", roh)
	}

	// Eine von einem anderen Konto oder PC kopierte Datei.
	if !schutzMoeglich {
		_ = os.WriteFile(pfad, []byte(`{"server":"http://nas:8097","helferId":"h1","schluessel":"dpapi","schluesselGeschuetzt":"AAAA"}`), 0o600)
		if _, err := LadeKonfig(pfad); err == nil {
			t.Fatal("geschützter Schlüssel ohne DPAPI gelesen")
		}
	}
}
