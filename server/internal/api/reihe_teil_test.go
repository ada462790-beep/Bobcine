// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"testing"
	"time"
)

// reiheTeilLesen: reiheTeil aus GET /api/v1/items/{id} als „n/m" — "" ohne.
func (h *harness) reiheTeilLesen(id, tok string) string {
	h.t.Helper()
	resp, raw := h.do("GET", "/api/v1/items/"+id, "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("titel: %d %s", resp.StatusCode, raw)
	}
	var b struct {
		ReiheTeil *struct {
			Nummer int `json:"nummer"`
			Gesamt int `json:"gesamt"`
		} `json:"reiheTeil"`
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		h.t.Fatal(err, string(raw))
	}
	if b.ReiheTeil == nil {
		return ""
	}
	return itoa(b.ReiheTeil.Nummer) + "/" + itoa(b.ReiheTeil.Gesamt)
}

// „Teil n von m" an der Titelseite: ohne Zwischenspeicher von TMDb nach
// den Filmen der Reihe, danach nach der Reihenfolge der Sammlung mit den
// fehlenden Teilen — für ein Kind nur mit denen, die es sehen dürfte.
func TestReiheTeilAnDerTitelseite(t *testing.T) {
	h, z := mitReihenTMDb(t)
	reiheFehlendHeute = func() string { return "2026-11-29" }
	t.Cleanup(func() { reiheFehlendHeute = func() string { return time.Now().Format("2006-01-02") } })
	reihe, ronin, extra := h.roninReihe()
	ktok := h.gast("Lina", true, h.lib.ID) // Kind, bis 12, ohne „ungeprüft"

	// Noch nichts von TMDb: Rang unter den eigenen Filmen. Die Titelseite
	// fragt TMDb nicht.
	if got := h.reiheTeilLesen(ronin, h.tok); got != "1/2" {
		t.Fatalf("ohne TMDb, ronin: %q", got)
	}
	if got := h.reiheTeilLesen(extra, h.tok); got != "2/2" {
		t.Fatalf("ohne TMDb, extra: %q", got)
	}
	if n := z.sammlung.Load(); n != 0 {
		t.Fatalf("Titelseite hat TMDb gefragt: %d", n)
	}

	// Öffnen der Reihe füllt den Zwischenspeicher: ronin, 2004, 2002,
	// 2003, 2005, extra.
	h.reiheLesen(h.tok, reihe)
	if got := h.reiheTeilLesen(ronin, h.tok); got != "1/6" {
		t.Fatalf("mit TMDb, ronin: %q", got)
	}
	if got := h.reiheTeilLesen(extra, h.tok); got != "6/6" {
		t.Fatalf("mit TMDb, extra: %q", got)
	}
	// Das Kind: ronin, 2004 (ab 6), extra — 2002 (ab 16) und die
	// ungeprüften zählen nicht. Gleich wie teileGesamt der Liste.
	if got := h.reiheTeilLesen(ronin, ktok); got != "1/3" {
		t.Fatalf("Kind, ronin: %q", got)
	}
	if got := h.reiheTeilLesen(extra, ktok); got != "3/3" {
		t.Fatalf("Kind, extra: %q", got)
	}
	if got := h.reihenListe("/api/v1/collections", ktok); got != "47 Ronin:2/3" {
		t.Fatalf("Liste Kind: %s", got)
	}
}

// Ein Film ohne Reihe hat kein reiheTeil.
func TestReiheTeilOhneReihe(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	id := h.reiheFilm("Einzelstück", 2001, "", 0)
	if got := h.reiheTeilLesen(id, h.tok); got != "" {
		t.Fatalf("ohne Reihe: %q", got)
	}
}
