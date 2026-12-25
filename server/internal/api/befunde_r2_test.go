// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Zweite Prüfrunde (25.12.2026): Lücken, die die erste übersehen hatte.

import (
	"net/http"
	"os"
	"testing"
	"time"
)

// Wer abgemeldet ist, hört bei „Gemeinsam schauen" nicht mehr mit: Der
// WebSocket hängt an einem Einmal-Ticket, nicht am Token. Früher blieb er
// offen — nach „Überall abmelden", nach dem Abmelden eines Geräts und
// sogar nach dem Löschen des Kontos.
func TestZusammenEndetNachAbmelden(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Zu zweit", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	mara := h.gast("Mara", false, h.lib.ID)
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	gast, _ := h.wsWaehlen(a.Ticket, nil)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	if gast == nil || ma == nil {
		t.Fatal("keine Verbindung")
	}
	ma.warten("stand")

	// Mara meldet sich überall ab: Sie ist draussen, die Sitzung läuft
	// für den Gastgeber weiter.
	if resp, raw := h.do("POST", "/api/v1/me/sign-out-everywhere", "", mara); resp.StatusCode != 200 {
		t.Fatalf("abmelden: %d %s", resp.StatusCode, raw)
	}
	if m := ma.warten("ende"); m.Grund != "abgemeldet" {
		t.Fatalf("Grund: %+v", m)
	}
	if ma.lesen() != nil {
		t.Fatal("die Verbindung blieb nach dem Abmelden offen")
	}
	if m := gast.warten("teilnehmer"); len(m.Teilnehmer) != 1 {
		t.Fatalf("Teilnehmer nach dem Abmelden: %+v", m.Teilnehmer)
	}

	// Der Gastgeber meldet dieses Gerät ab: Die Sitzung endet für alle.
	if resp, _ := h.do("DELETE", "/api/v1/me/device", "", h.tok); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Gerät abmelden: %d", resp.StatusCode)
	}
	if m := gast.warten("ende"); m.Grund != "gastgeber" {
		t.Fatalf("Grund beim Gastgeber: %+v", m)
	}
	if !h.zusammenLeer() {
		t.Fatal("Sitzung blieb nach dem Abmelden des Gastgebers bestehen")
	}
}

// Wer das eigene Konto löscht, fliegt auch aus „Gemeinsam schauen".
func TestZusammenEndetNachKontoLoeschen(t *testing.T) {
	beendenVerzug = func() time.Duration { return 0 }
	defer func() { beendenVerzug = func() time.Duration { return 20 * time.Second } }()
	h := newHarness(t)
	itemID, _ := h.film("Zu zweit", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	mara := h.gast("Mara", false, h.lib.ID)
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	gast, _ := h.wsWaehlen(a.Ticket, nil)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	if gast == nil || ma == nil {
		t.Fatal("keine Verbindung")
	}
	ma.warten("stand")
	if resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"4711"}`, mara); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Konto löschen: %d %s", resp.StatusCode, raw)
	}
	ausschreibenWG.Wait()
	if m := ma.warten("ende"); m.Grund != "abgemeldet" {
		t.Fatalf("Grund: %+v", m)
	}
	if m := gast.warten("teilnehmer"); len(m.Teilnehmer) != 1 {
		t.Fatalf("Teilnehmer nach dem Löschen: %+v", m.Teilnehmer)
	}
}

// Ein gelöschtes Konto hinterlässt keine vorbereiteten Downloads: Laufende
// werden abgebrochen, fertige Dateien gelöscht.
func TestDownloadsGehenMitDemKonto(t *testing.T) {
	beendenVerzug = func() time.Duration { return 0 }
	defer func() { beendenVerzug = func() time.Duration { return 20 * time.Second } }()
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	_, f1 := dlFilm(h, "Nordlicht", 1)
	_, f2 := dlFilm(h, "Südwind", 1)
	mara := h.gast("Mara", false, h.lib.ID)
	_, eins, raw := dlAnlegenTest(t, h, mara, f1, "480p", true)
	if eins.ID == "" {
		t.Fatalf("anlegen: %s", raw)
	}
	at.startErwarten(t)
	at.weiter <- struct{}{}
	dlZustand(t, h, mara, eins.ID, dlFertig)
	h.api.vorbereitet.mu.Lock()
	pfad := h.api.vorbereitet.nach[eins.ID].pfad
	h.api.vorbereitet.mu.Unlock()
	_, zwei, _ := dlAnlegenTest(t, h, mara, f2, "480p", true)
	at.startErwarten(t) // läuft und wartet auf „weiter"

	if resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"4711"}`, mara); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Konto löschen: %d %s", resp.StatusCode, raw)
	}
	ausschreibenWG.Wait()
	bisWahr(t, "Lauf beendet", func() bool { return h.api.dlLaufend() == 0 })
	h.api.vorbereitet.mu.Lock()
	_, da1 := h.api.vorbereitet.nach[eins.ID]
	_, da2 := h.api.vorbereitet.nach[zwei.ID]
	h.api.vorbereitet.mu.Unlock()
	if da1 || da2 {
		t.Fatal("Aufträge des gelöschten Kontos sind noch da")
	}
	if _, err := os.Stat(pfad); !os.IsNotExist(err) {
		t.Fatal("die fertige Datei liegt nach dem Löschen des Kontos noch da")
	}
	eintraege, _ := os.ReadDir(h.api.vorbereitet.ordner)
	if len(eintraege) != 0 {
		t.Fatalf("Reste im Ordner: %v", eintraege)
	}
}
