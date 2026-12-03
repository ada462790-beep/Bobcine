// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"fmt"
	"testing"
)

// reiheTeilLesen: reiheTeil aus GET /items/{id} als „n/m", leer ohne.
func (h *harness) reiheTeilLesen(tok, id string) string {
	h.t.Helper()
	resp, raw := h.do("GET", "/api/v1/items/"+id, "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("item: %d %s", resp.StatusCode, raw)
	}
	var d struct {
		ReiheTeil *reiheTeil `json:"reiheTeil"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		h.t.Fatal(err, string(raw))
	}
	if d.ReiheTeil == nil {
		return ""
	}
	return fmt.Sprintf("%d/%d", d.ReiheTeil.Nummer, d.ReiheTeil.Gesamt)
}

// „Teil n von m": ohne Teile von TMDb nach den vorhandenen Filmen, danach
// wie die Seite der Reihe — mit den fehlenden, für ein Kind nur denen,
// die es sehen dürfte.
func TestItemReiheTeil(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	reihe, ronin, extra := h.roninReihe()
	ktok := h.gast("Lina", true, h.lib.ID) // Kind, bis 12, ohne „ungeprüft"

	// Noch nichts von TMDb: die zwei vorhandenen Filme. Die Titelseite
	// wartet dabei nicht auf TMDb.
	if got := h.reiheTeilLesen(h.tok, ronin); got != "1/2" {
		t.Fatalf("vorher, Ronin: %q", got)
	}
	if got := h.reiheTeilLesen(h.tok, extra); got != "2/2" {
		t.Fatalf("vorher, Extra: %q", got)
	}
	// Öffnen der Reihe holt die Teile der Sammlung.
	r, raw := h.reiheLesen(h.tok, reihe)
	if len(r.Reihenfolge) != 6 {
		t.Fatalf("Reihe: %s", raw)
	}
	if got := h.reiheTeilLesen(h.tok, ronin); got != "1/6" {
		t.Fatalf("Ronin: %q", got)
	}
	// Den TMDb nicht zur Sammlung zählt, steht hinten — wie auf der Seite.
	if got := h.reiheTeilLesen(h.tok, extra); got != "6/6" {
		t.Fatalf("Extra: %q", got)
	}
	// Das Kind: Ronin, der fehlende Film ab 6 und das Extra.
	if got := h.reiheTeilLesen(ktok, ronin); got != "1/3" {
		t.Fatalf("Kind: %q", got)
	}
}

// Ein Film ohne Reihe hat keinen Teil.
func TestItemOhneReiheKeinTeil(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	allein := h.reiheFilm("Allein", 2020, "", 0)
	if got := h.reiheTeilLesen(h.tok, allein); got != "" {
		t.Fatalf("ohne Reihe: %q", got)
	}
}
