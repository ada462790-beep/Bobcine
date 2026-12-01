// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// reihenListe: GET weg als Name:Anzahl/TeileGesamt.
func (h *harness) reihenListe(weg, tok string) string {
	h.t.Helper()
	resp, raw := h.do("GET", weg, "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("%s: %d %s", weg, resp.StatusCode, raw)
	}
	var rs []struct {
		Name        string
		Anzahl      int
		TeileGesamt int
	}
	if err := json.Unmarshal(raw, &rs); err != nil {
		h.t.Fatal(err, string(raw))
	}
	var n []string
	for _, r := range rs {
		n = append(n, fmt.Sprintf("%s:%d/%d", r.Name, r.Anzahl, r.TeileGesamt))
	}
	return strings.Join(n, ",")
}

// Die Liste nennt, wie viele Filme die Reihe hätte: vorhandene und für das
// Profil fehlende zusammen — erst, wenn TMDb die Teile genannt hat. Ein
// Kind zählt nur, was es sehen dürfte.
func TestReihenListeTeileGesamt(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	reihe, _, _ := h.roninReihe()
	ktok := h.gast("Lina", true, h.lib.ID) // Kind, bis 12, ohne „ungeprüft"

	// Noch nichts von TMDb: kein teileGesamt.
	if got := h.reihenListe("/api/v1/collections", h.tok); got != "47 Ronin:2/0" {
		t.Fatalf("vorher: %s", got)
	}
	// Öffnen holt die Teile (und den Namen der Sammlung).
	_, raw := h.reiheLesen(h.tok, reihe)
	if !strings.Contains(raw, `"teileGesamt":6`) {
		t.Fatalf("Reihe: %s", raw)
	}
	// 2001 (da) und vier fehlende; dazu der Film, den TMDb nicht zählt.
	if got := h.reihenListe("/api/v1/collections", h.tok); got != "47 Ronin:2/6" {
		t.Fatalf("Besitzer: %s", got)
	}
	// Das Kind: 2004 (ab 6) fehlt; 2002 (ab 16) und die ungeprüften nicht.
	if got := h.reihenListe("/api/v1/collections", ktok); got != "47 Ronin:2/3" {
		t.Fatalf("Kind: %s", got)
	}
	// Die Startseite bekommt es ebenso.
	if got := h.reihenListe("/api/v1/collections?limit=12", ktok); got != "47 Ronin:2/3" {
		t.Fatalf("Startseite: %s", got)
	}
}

// Vollständig: Alle Teile der Sammlung sind da — teileGesamt = anzahl.
func TestReihenListeVollstaendig(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	ctx := t.Context()
	var ids []string
	for i, x := range []struct{ name, tmdb string }{{"47 Ronin", "2001"}, {"47 Ronin 2", "2002"},
		{"47 Ronin 3", "2003"}, {"47 Ronin – Kinder", "2004"}, {"47 Ronin 4", "2005"}} {
		id := h.reiheFilm(x.name, 2013+i, x.tmdb, 0)
		if err := h.st.TMDbReiheZuordnen(ctx, "1001", "47 Ronin", id, 2013+i); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	x, _ := h.st.ReiheVon(ctx, ids[0])
	h.reiheLesen(h.tok, x.ID)
	if got := h.reihenListe("/api/v1/collections", h.tok); got != "47 Ronin:5/5" {
		t.Fatalf("vollständig: %s", got)
	}
}

// Doppel aus NFO/Emby und TMDb: eine Reihe — in der Liste, auf der
// Startseite, in der Suche, an der Titelseite und beim Öffnen über jede
// der beiden IDs. Der Name kommt von TMDb, sobald er bekannt ist, nicht
// aus Emby („Collection - …").
func TestDoppelteReihenUeberDieSchnittstelle(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	ctx := t.Context()
	ronin := h.reiheFilm("47 Ronin", 2013, "2001", 12)
	kinder := h.reiheFilm("47 Ronin – Kinder", 2015, "2004", 6)
	zwei := h.reiheFilm("47 Ronin 2", 2022, "2002", 16)
	emby, err := h.st.EmbyReiheAnlegen(ctx, "Collection - Ronin", "", []string{ronin, kinder})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{ronin, kinder} {
		if err := h.st.FilmSammlungMerken(ctx, id, "1001", "tmdb"); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.st.TMDbReiheZuordnen(ctx, "1001", "47 Ronin", zwei, 2022); err != nil {
		t.Fatal(err)
	}
	tmdb, _ := h.st.ReihenRoh(ctx, false)
	if len(tmdb) != 2 {
		t.Fatalf("in der Datenbank: %+v", tmdb)
	}
	h.svr().antworten.vergessen("/api/v1/collections")

	// Vorher (ohne Zwischenspeicher): der Name der TMDb-Reihe.
	if got := h.reihenListe("/api/v1/collections", h.tok); got != "47 Ronin:3/0" {
		t.Fatalf("Liste: %s", got)
	}
	if got := h.reihenListe("/api/v1/collections?limit=12", h.tok); got != "47 Ronin:3/0" {
		t.Fatalf("Startseite: %s", got)
	}
	if got := h.sucheReihen("Ronin", h.tok); got != "47 Ronin" {
		t.Fatalf("Suche: %s", got)
	}
	for _, x := range tmdb {
		r, raw := h.reiheLesen(h.tok, x.ID)
		if r.ID != emby || r.Anzahl != 3 {
			t.Fatalf("Reihe %s (%s): %s", x.ID, x.Source, raw)
		}
	}
	_, raw := h.do("GET", "/api/v1/items/"+zwei, "", h.tok)
	if !strings.Contains(string(raw), `"id":"`+emby+`"`) || !strings.Contains(string(raw), ronin) {
		t.Fatalf("Titelseite: %s", raw)
	}

	// Ohne TMDb-Reihe daneben: Der Name aus dem Zwischenspeicher ersetzt
	// den aus Emby.
	if _, err := h.st.DB().Exec(`DELETE FROM collection WHERE source = 'tmdb'`); err != nil {
		t.Fatal(err)
	}
	if err := h.st.ReiheTMDbSchreibenMitName(ctx, "1001", h.svr().meta.MetaSprache(), "Die 47 Ronin", "[]", time.Now()); err != nil {
		t.Fatal(err)
	}
	h.svr().antworten.vergessen("/api/v1/collections")
	if got := h.reihenNamen("/api/v1/collections", h.tok); got != "Die 47 Ronin:2" {
		t.Fatalf("Name aus TMDb: %s", got)
	}
}
