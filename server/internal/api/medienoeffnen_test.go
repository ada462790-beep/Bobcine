// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Wurde ein Verweis im Medienordner nach dem Durchlauf auf die Datenbank
// umgebogen, liefert Bobcine sie trotzdem nicht aus.
func TestMedienOeffnenNieAusDemDatenordner(t *testing.T) {
	alt := datenOrdner.Load()
	t.Cleanup(func() { datenOrdner.Store(alt) })

	daten := t.TempDir()
	datenOrdnerSetzen(daten)
	db := filepath.Join(daten, "bobcine.db")
	_ = os.WriteFile(db, []byte("geheim"), 0o600)
	medien := t.TempDir()
	film := filepath.Join(medien, "film.mkv")
	if err := os.Symlink(db, film); err != nil {
		t.Skip("keine Verweise möglich:", err)
	}
	if f, err := medienOeffnen(film); err == nil {
		f.Close()
		t.Fatal("Datenbank als Mediendatei ausgeliefert")
	}
	if f, err := medienOeffnen(db); err == nil {
		f.Close()
		t.Fatal("Datei im Datenordner direkt ausgeliefert")
	}
	echt := filepath.Join(medien, "echt.mkv")
	_ = os.WriteFile(echt, []byte("bild"), 0o644)
	f, err := medienOeffnen(echt)
	if err != nil {
		t.Fatalf("normale Mediendatei: %v", err)
	}
	f.Close()
}

// Hinter „Film (2001).mkv" kann ein Verweis auf irgendeine Datei des NAS
// stecken. Lässt sie sich nicht als Film lesen, geht sie nicht hinaus —
// auch nicht als Download. Und eine seit dem Durchlauf gelöschte Datei heisst
// „nicht mehr da", nicht „nicht lesbar".
func TestDefekteUndGeloeschteDateien(t *testing.T) {
	h := newHarness(t)
	item, datei := h.film("Passwd", 1)
	f, _ := h.st.File(t.Context(), datei)
	f.Defekt = "kaputt"
	if err := h.st.UpsertFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	if resp, raw := h.do("GET", "/api/v1/stream/"+datei+"/download", "", h.tok); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("defekte Datei heruntergeladen: %d %.80s", resp.StatusCode, raw)
	}
	if _, raw := h.do("GET", "/api/v1/items/"+item+"/download/info", "", h.tok); strings.Contains(string(raw), datei) {
		t.Errorf("defekte Datei wird angeboten: %s", raw)
	}
	f.Defekt = ""
	if err := h.st.UpsertFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.Path); err != nil {
		t.Fatal(err)
	}
	for _, weg := range []string{"?codecs=h264&containers=mkv", "/download"} {
		if resp, raw := h.do("GET", "/api/v1/stream/"+datei+weg, "", h.tok); resp.StatusCode != http.StatusGone {
			t.Errorf("gelöschte Datei, %s: %d %s", weg, resp.StatusCode, raw)
		}
	}
}
