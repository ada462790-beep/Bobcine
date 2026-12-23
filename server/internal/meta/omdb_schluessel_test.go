// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

import (
	"context"
	"net"
	"strings"
	"testing"
)

// Ist OMDb nicht erreichbar, nennt der Fehler die Adresse nicht — sie
// trägt den Schlüssel in der Abfrage (apikey=…).
func TestOMDbFehlerOhneSchluessel(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adresse := "http://" + l.Addr().String() + "/"
	l.Close() // niemand lauscht mehr: Verbindung abgelehnt
	o := NewOMDb("geheimer-omdb-schluessel")
	o.BaseURL = adresse
	_, err = o.Wertungen(context.Background(), "tt0133093")
	if err == nil {
		t.Fatal("ohne Gegenstelle kein Fehler")
	}
	if strings.Contains(err.Error(), "geheimer-omdb-schluessel") || strings.Contains(err.Error(), "apikey") {
		t.Fatalf("der Schlüssel steht im Fehler: %v", err)
	}
}
