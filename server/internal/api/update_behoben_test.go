// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"strings"
	"testing"
)

// Ein gescheitertes Update, nach dem ein späteres gelang, steht nicht mehr
// unter „Fehler": im Verlauf als „behoben", im Protokoll als Info mit
// Vermerk. Früher stand „0.1.30 → 0.1.31: fehler … BOBCINE_AKTUALISIERER_URL?"
// noch Wochen später unter den Fehlern.
func TestUpdateFehlerNachErfolgBehoben(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	s := h.svr()
	s.updateProtokollieren(ctx, updateEintrag{Von: "0.1.30", Nach: "0.1.31", Ergebnis: "fehler",
		Notiz: "Der Aktualisierer ist nicht erreichbar"})
	if l, _ := h.st.RecentLog(ctx, "error", 10); len(l) != 1 {
		t.Fatalf("Fehler nicht im Protokoll: %+v", l)
	}
	if p := s.updateProtokoll(ctx); p[0].Behoben {
		t.Fatal("offener Fehler schon als behoben vermerkt")
	}
	s.updateProtokollieren(ctx, updateEintrag{Von: "0.1.31", Nach: "0.1.45", Ergebnis: "ok"})
	if l, _ := h.st.RecentLog(ctx, "error", 10); len(l) != 0 {
		t.Fatalf("überholter Fehler steht noch unter Fehler: %+v", l)
	}
	alle, _ := h.st.RecentLog(ctx, "all", 10)
	gefunden := false
	for _, l := range alle {
		if strings.Contains(l.Message, "0.1.30 → 0.1.31") {
			gefunden = true
			if l.Level != "info" || !strings.Contains(l.Message, "behoben") {
				t.Fatalf("überholter Fehler: %+v", l)
			}
		}
	}
	if !gefunden {
		t.Fatal("überholter Fehler ganz verschwunden — er soll lesbar bleiben")
	}
	p := s.updateProtokoll(ctx)
	if len(p) != 2 || !p[1].Behoben || p[0].Behoben {
		t.Fatalf("Verlauf: %+v", p)
	}
	// Ein neuer Fehler danach ist wieder offen.
	s.updateProtokollieren(ctx, updateEintrag{Von: "0.1.45", Nach: "0.1.46", Ergebnis: "fehler"})
	if l, _ := h.st.RecentLog(ctx, "error", 10); len(l) != 1 {
		t.Fatalf("neuer Fehler nach dem Erfolg: %+v", l)
	}
	if p := s.updateProtokoll(ctx); p[0].Behoben {
		t.Fatal("neuer Fehler gilt als behoben")
	}
}
