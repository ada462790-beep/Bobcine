// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"
)

// bremsen: für die Tests — gebremst unter der Sperre, mit der Uhr der Stelle.
func (z *zusammenStelle) bremsen(schluessel ...string) (bool, time.Duration) {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.gebremst(z.jetzt(), schluessel...)
}

// Ein gültiger Code ohne Zugriff zählt als Fehlversuch wie ein falscher.
func TestZusammenOhneZugriffZaehlt(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Nur für manche", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	jonas := h.gast("Jonas", false) // ohne Bibliothek
	for i := 0; i < zusammenFehlGrenze; i++ {
		if resp, _, code := h.zusammenBeitreten(jonas, a.Code); resp.StatusCode != 404 || code != "zusammen_code_unbekannt" {
			t.Fatalf("Versuch %d: %d %s", i+1, resp.StatusCode, code)
		}
	}
	if resp, _, _ := h.zusammenBeitreten(jonas, a.Code); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("ohne Zugriff ungebremst: %d", resp.StatusCode)
	}
	// Ein Treffer mit Zugriff zählt nicht.
	mara := h.gast("Mara", false, h.lib.ID)
	for i := 0; i < zusammenFehlGrenze+1; i++ {
		if resp, _, _ := h.zusammenBeitreten(mara, a.Code); resp.StatusCode != 200 {
			t.Fatalf("Mara Beitritt %d: %d", i+1, resp.StatusCode)
		}
	}
}

// Viele gleichzeitige Versuche kommen nicht an der Bremse vorbei.
func TestZusammenBremseGleichzeitig(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Gleichzeitig raten", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	falsch := "000000"
	if a.Code == falsch {
		falsch = "111111"
	}
	mara := h.gast("Mara", false, h.lib.ID)
	var wg sync.WaitGroup
	var mu sync.Mutex
	unbekannt := 0
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, _ := h.do("POST", "/api/v1/zusammen/beitreten", `{"code":"`+falsch+`"}`, mara)
			if resp.StatusCode == 404 {
				mu.Lock()
				unbekannt++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if unbekannt > zusammenFehlGrenze {
		t.Fatalf("%d Versuche geprüft, höchstens %d erlaubt", unbekannt, zusammenFehlGrenze)
	}
}

// Der Code einer gerade beendeten Sitzung: „vorbei", kein Fehlversuch.
func TestZusammenBeendeterCode(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Schon aus", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	z := &h.api.zusammen
	z.mu.Lock()
	z.beenden(z.sitzungen[a.Sitzung], "gastgeber")
	z.mu.Unlock()
	mara := h.gast("Mara", false, h.lib.ID)
	for i := 0; i < zusammenFehlGrenze+2; i++ {
		if resp, _, code := h.zusammenBeitreten(mara, a.Code); resp.StatusCode != http.StatusGone || code != "zusammen_vorbei" {
			t.Fatalf("Versuch %d: %d %s", i+1, resp.StatusCode, code)
		}
	}
	kid, _, _ := h.st.LookupToken(t.Context(), mara)
	if gebremst, _ := z.bremsen("konto:" + kid.ID); gebremst {
		t.Fatal("beendeter Code zählt als Fehlversuch")
	}
	// Nach 15 Minuten ist er vergessen und zählt wie jeder falsche Code.
	z.mu.Lock()
	spaeter := time.Now().Add(zusammenBeendetMerken + time.Second)
	z.jetzt = func() time.Time { return spaeter }
	z.mu.Unlock()
	if resp, _, code := h.zusammenBeitreten(mara, a.Code); resp.StatusCode != 404 || code != "zusammen_code_unbekannt" {
		t.Fatalf("nach 15 Minuten: %d %s", resp.StatusCode, code)
	}
	z.mu.Lock()
	_, noch := z.beendet[a.Code]
	z.mu.Unlock()
	if noch {
		t.Fatal("alter beendeter Code nicht aufgeräumt")
	}
}

// Fehlversuche verschwinden beim nächsten Zugriff, wenn sie alt sind.
func TestZusammenFehlAufgeraeumt(t *testing.T) {
	h := newHarness(t)
	z := &h.api.zusammen
	z.bereit()
	z.mu.Lock()
	z.fehl["konto:alt"] = []time.Time{time.Now()}
	spaeter := time.Now().Add(zusammenFehlFenster + time.Second)
	z.jetzt = func() time.Time { return spaeter }
	z.mu.Unlock()
	z.bremsen("konto:anders")
	z.mu.Lock()
	_, da := z.fehl["konto:alt"]
	z.mu.Unlock()
	if da {
		t.Fatal("alter Fehlversuch nicht aufgeräumt")
	}
}

// /zusammen/ticket: fremde Sitzungen zählen als Fehlversuch und werden
// gebremst; je Mitglied gilt nur das neueste Ticket.
func TestZusammenTicketGebremst(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Tickets", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	mara := h.gast("Mara", false, h.lib.ID)
	for i := 0; i < zusammenFehlGrenze; i++ {
		if resp, _ := h.do("POST", "/api/v1/zusammen/ticket", `{"sitzung":"`+a.Sitzung+`"}`, mara); resp.StatusCode != 404 {
			t.Fatalf("Nicht-Mitglied %d: %d", i+1, resp.StatusCode)
		}
	}
	if resp, _ := h.do("POST", "/api/v1/zusammen/ticket", `{"sitzung":"`+a.Sitzung+`"}`, mara); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("Tickets ungebremst: %d", resp.StatusCode)
	}
	for i := 0; i < 5; i++ {
		if resp, _ := h.do("POST", "/api/v1/zusammen/ticket", `{"sitzung":"`+a.Sitzung+`"}`, h.tok); resp.StatusCode != 200 {
			t.Fatalf("Gastgeber Ticket: %d", resp.StatusCode)
		}
	}
	z := &h.api.zusammen
	z.mu.Lock()
	n := len(z.tickets)
	z.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d Tickets für ein Mitglied", n)
	}
}

// Je Mitglied höchstens zwei Verbindungen; eine dritte verdrängt die älteste.
func TestZusammenVerbindungenJeMitglied(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Viele Fenster", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	ticket := func() string {
		_, raw := h.do("POST", "/api/v1/zusammen/ticket", `{"sitzung":"`+a.Sitzung+`"}`, h.tok)
		var out struct{ Ticket string }
		_ = json.Unmarshal(raw, &out)
		return out.Ticket
	}
	var offen []*wsTestClient
	for i := 0; i < 3; i++ {
		tk := a.Ticket
		if i > 0 {
			tk = ticket()
		}
		c, st := h.wsWaehlen(tk, nil)
		if c == nil {
			t.Fatalf("Verbindung: %d", st)
		}
		c.warten("stand")
		offen = append(offen, c)
	}
	z := &h.api.zusammen
	frist := time.Now().Add(2 * time.Second)
	for {
		z.mu.Lock()
		n := len(z.sitzungen[a.Sitzung].verbunden)
		z.mu.Unlock()
		if n == zusammenVerbindungenJeMitglied {
			break
		}
		if time.Now().After(frist) {
			t.Fatalf("%d Verbindungen eines Mitglieds", n)
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = offen
}
