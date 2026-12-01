// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"net/http"
	"strings"
	"testing"
)

// folgenMitFreigabe: die Serie aus serie(), Folge 1 ab 6, Folge 2 ab 16 —
// und ein Kind, das bis 12 sehen darf.
func (h *harness) folgenMitFreigabe() (folgen []string, kind string) {
	h.t.Helper()
	ctx := h.t.Context()
	_, _, folgen = h.serie()
	for i, alter := range map[int]int{0: 6, 1: 16} {
		it, _ := h.st.Item(ctx, folgen[i])
		a := alter
		it.AgeYears = &a
		_ = h.st.UpsertItem(ctx, it)
	}
	kind = h.gast("Lou", true, h.lib.ID)
	kid, _, _ := h.st.LookupToken(ctx, kind)
	lim, _ := h.st.Limits(ctx, kid.ID)
	lim.MaxAge = 12
	_ = h.st.SetLimits(ctx, kid.ID, lim)
	return folgen, kind
}

// Die nächste Folge: Die Sitzung bleibt, wer darf, wechselt mit, wer nicht
// darf, ist draussen — mit Grund.
func TestZusammenFolgenwechsel(t *testing.T) {
	h := newHarness(t)
	folgen, kind := h.folgenMitFreigabe()
	mara := h.gast("Mara", false, h.lib.ID)

	a := h.zusammenAnlegen(h.tok, folgen[0])
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	resp, k, _ := h.zusammenBeitreten(kind, a.Code)
	if resp.StatusCode != 200 {
		t.Fatalf("Kind darf Folge 1 (ab 6) nicht: %d", resp.StatusCode)
	}
	gast, _ := h.wsWaehlen(a.Ticket, nil)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	ki, _ := h.wsWaehlen(k.Ticket, nil)
	for _, c := range []*wsTestClient{gast, ma, ki} {
		for {
			if m := c.warten("teilnehmer"); len(m.Teilnehmer) == 3 {
				break
			}
		}
	}

	// Derselbe Titel noch einmal (zwei Geräte springen zugleich weiter):
	// nichts geschieht. Danach wechselt Mara zu Folge 2, angehalten bei 5 s.
	ma.senden(zusammenNachricht{Art: "titel", ItemID: folgen[0]})
	pos, an := int64(5000), true
	ma.senden(zusammenNachricht{Art: "titel", ItemID: folgen[1], PositionMs: &pos, Pausiert: &an})
	for _, c := range []*wsTestClient{gast, ma} {
		m := c.warten("titel")
		if m.ItemID != folgen[1] || m.Stand == nil || m.Stand.PositionMs != 5000 || !m.Stand.Pausiert || m.Stand.Von != "Mara" || m.JetztMs == 0 {
			t.Fatalf("Wechsel kam falsch an: %+v %+v", m, m.Stand)
		}
	}
	// Das Kind darf Folge 2 (ab 16) nicht: Es ist draussen, mit Grund.
	if m := ki.warten("ende"); m.Grund != "kein_zugriff" {
		t.Fatalf("Grund fürs Kind: %q", m.Grund)
	}
	if ki.lesen() != nil {
		t.Fatal("Verbindung des Kindes noch offen")
	}
	if m := gast.warten("teilnehmer"); len(m.Teilnehmer) != 2 {
		t.Fatalf("Teilnehmer nach dem Wechsel: %+v", m.Teilnehmer)
	}
	// Kein Weg zurück: kein neues Ticket, und der Code passt fürs Kind
	// nicht mehr (dieselbe Antwort wie ein falscher Code).
	if resp, _ := h.do("POST", "/api/v1/zusammen/ticket", `{"sitzung":"`+k.Sitzung+`"}`, kind); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Ticket fürs Kind nach dem Wechsel: %d", resp.StatusCode)
	}
	if resp, _, code := h.zusammenBeitreten(kind, a.Code); resp.StatusCode != 404 || code != "zusammen_code_unbekannt" {
		t.Fatalf("Kind tritt nach dem Wechsel wieder bei: %d %s", resp.StatusCode, code)
	}
	// Wer jetzt beitritt, bekommt die neue Folge.
	jonas := h.gast("Jonas", false, h.lib.ID)
	if resp, j, _ := h.zusammenBeitreten(jonas, a.Code); resp.StatusCode != 200 || j.ItemID != folgen[1] {
		t.Fatalf("Beitritt nach dem Wechsel: %d %+v", resp.StatusCode, j)
	}
	// Der Stand gilt weiter für alle: Abspielen geht an beide.
	gast.senden(zusammenNachricht{Art: "play", PositionMs: &pos})
	if m := ma.warten("stand"); m.ItemID != folgen[1] || m.Stand.Pausiert {
		t.Fatalf("Stand nach dem Wechsel: %+v", m)
	}

	// Ende: nichts bleibt im Speicher, nichts im Protokoll.
	gast.senden(zusammenNachricht{Art: "ende"})
	ma.warten("ende")
	if !h.zusammenLeer() {
		t.Fatal("Reste nach dem Ende")
	}
	_, raw := h.do("GET", "/api/v1/admin/log", "", h.tok)
	for _, verboten := range []string{"Tiefsee", folgen[1], a.Code, "Mara", "Lou"} {
		if strings.Contains(string(raw), verboten) {
			t.Errorf("Protokoll verrät %q", verboten)
		}
	}
}

// Darf der Gastgeber die nächste Folge nicht sehen, bleibt die Sitzung bei
// der alten; wer gewechselt hat, schaut allein weiter. Wer selbst keinen
// Zugriff hat, kann gar nicht wechseln.
func TestZusammenFolgenwechselRechte(t *testing.T) {
	h := newHarness(t)
	folgen, kind := h.folgenMitFreigabe()
	mara := h.gast("Mara", false, h.lib.ID)

	a := h.zusammenAnlegen(kind, folgen[0])
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	ki, _ := h.wsWaehlen(a.Ticket, nil)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	for _, c := range []*wsTestClient{ki, ma} {
		for {
			if m := c.warten("teilnehmer"); len(m.Teilnehmer) == 2 {
				break
			}
		}
	}

	// Das Kind (Gastgeber) will Folge 2: Es darf sie nicht sehen — die
	// Sitzung bleibt bei Folge 1, und es hört das.
	ki.senden(zusammenNachricht{Art: "titel", ItemID: folgen[1]})
	if m := ki.warten("titel"); m.ItemID != folgen[0] {
		t.Fatalf("Wechsel ohne Zugriff: %+v", m)
	}
	// Ein Titel, den es nicht gibt, ebenso.
	ki.senden(zusammenNachricht{Art: "titel", ItemID: "gibt-es-nicht"})
	if m := ki.warten("titel"); m.ItemID != folgen[0] {
		t.Fatalf("Wechsel zu einem unbekannten Titel: %+v", m)
	}

	// Mara darf Folge 2, der Gastgeber nicht: Mara ist draussen, die
	// Sitzung bleibt.
	ma.senden(zusammenNachricht{Art: "titel", ItemID: folgen[1]})
	if m := ma.warten("ende"); m.Grund != "titel_abgelehnt" {
		t.Fatalf("Grund für Mara: %q", m.Grund)
	}
	if m := ki.warten("teilnehmer"); len(m.Teilnehmer) != 1 {
		t.Fatalf("Teilnehmer danach: %+v", m.Teilnehmer)
	}
	z := &h.api.zusammen
	z.mu.Lock()
	for _, s := range z.sitzungen {
		if s.itemID != folgen[0] || len(s.mitglieder) != 1 {
			t.Errorf("Sitzung nach dem abgelehnten Wechsel: Titel %s, %d Mitglieder", s.itemID, len(s.mitglieder))
		}
	}
	for _, tk := range z.tickets {
		if tk.konto != "" && tk.name == "Mara" {
			t.Error("Maras Ticket liegt noch da")
		}
	}
	z.mu.Unlock()

	// Ein Film geht auch: Die Sitzung wechselt zu einem anderen Titel, den alle sehen.
	film, _ := h.film("Danach ein Film", 1)
	it, _ := h.st.Item(t.Context(), film)
	sechs := 6
	it.AgeYears = &sechs
	_ = h.st.UpsertItem(t.Context(), it)
	ki.senden(zusammenNachricht{Art: "titel", ItemID: film})
	if m := ki.warten("titel"); m.ItemID != film || m.Stand.PositionMs != 0 || m.Stand.Pausiert {
		t.Fatalf("Wechsel zum Film: %+v", m)
	}

	ki.senden(zusammenNachricht{Art: "ende"})
	ki.warten("ende")
	if !h.zusammenLeer() {
		t.Fatal("Reste nach dem Ende")
	}
}
