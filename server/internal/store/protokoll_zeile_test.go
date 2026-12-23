// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"context"
	"strings"
	"testing"
)

// Ein Name mit Zeilenumbruch (Gruppe, Bibliothek, Datei) darf im Protokoll
// keine zweite, erfundene Zeile ergeben.
func TestProtokollEineZeile(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	st.Log(ctx, "info", "verwaltung", "Gruppe angelegt: Kinder\n2026-01-01 00:00:00\terror\tanmeldung\tBesitzer\r\x1b[2Kweg")
	zeilen, err := st.RecentLog(ctx, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(zeilen) == 0 {
		t.Fatal("keine Zeile im Protokoll")
	}
	m := zeilen[0].Message
	if strings.ContainsAny(m, "\n\r\t\x1b") {
		t.Fatalf("Steuerzeichen im Protokoll: %q", m)
	}
	if !strings.HasPrefix(m, "Gruppe angelegt: Kinder ") {
		t.Fatalf("Text verändert: %q", m)
	}
}

// RecentLog: ein negatives oder übergrosses limit liest nicht das ganze
// Protokoll ohne Grenze.
func TestProtokollGrenze(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	for range 3 {
		st.Log(ctx, "info", "test", "x")
	}
	zeilen, err := st.RecentLog(ctx, "", -1)
	if err != nil {
		t.Fatal(err)
	}
	if len(zeilen) == 0 || len(zeilen) > 200 {
		t.Fatalf("limit -1: %d Zeilen", len(zeilen))
	}
	if logZeile("ganz normal: äöü") != "ganz normal: äöü" {
		t.Fatal("ein gewöhnlicher Text wurde verändert")
	}
}
