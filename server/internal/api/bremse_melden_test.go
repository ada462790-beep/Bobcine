// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"testing"
	"time"
)

// Die Bremse meldet jeden Übergang einmal — nicht jeden Fehlversuch.
func TestBremseMeldetUebergaenge(t *testing.T) {
	b := neueBremse()
	var m []bremsMeldung
	b.melden = func(x bremsMeldung) { m = append(m, x) }
	fehl := func(k ...string) {
		t.Helper()
		// Pausen überspringen: der Zähler zählt, die Uhr spielt hier keine Rolle.
		for _, kk := range k {
			if st := b.nach[kk]; st != nil {
				st.bis = time.Time{}
			}
		}
		if g, _ := b.versuchen(k...); g != bremsFrei {
			t.Fatalf("versuch abgewiesen: %v", g)
		}
		b.beenden(false, k...)
	}
	for i := 0; i < 2; i++ {
		fehl("profil:a:direkt")
	}
	if len(m) != 0 {
		t.Fatalf("zwei Vertipper gemeldet: %+v", m)
	}
	fehl("profil:a:direkt")
	if len(m) != 1 || m[0].art != "pause" || m[0].fehl != 3 || m[0].pause != 30*time.Second {
		t.Fatalf("nach drei Fehlversuchen: %+v", m)
	}
	for i := 0; i < 10; i++ {
		fehl("profil:a:direkt")
	}
	// Dazwischen nichts, dann einmal beim Erreichen der Stunde (8 Fehlversuche).
	if len(m) != 2 || m[1].pause != time.Hour || m[1].fehl != 10 {
		t.Fatalf("Stunde: %+v", m)
	}

	m = nil
	for i := 0; i < unterwegsTagesGrenze; i++ {
		fehl("profil:b:unterwegs")
	}
	nur := 0
	for _, x := range m {
		if x.art == "nur_zu_hause" {
			nur++
		}
	}
	if nur != 1 {
		t.Fatalf("nur zu Hause %d mal gemeldet: %+v", nur, m)
	}

	m = nil
	for i := 0; i < aussenFehlJeFenst+5; i++ {
		b.beenden(false, bremseAussen)
	}
	if len(m) != 1 || m[0].art != "obergrenze" {
		t.Fatalf("Obergrenze: %+v", m)
	}

	// Ein Treffer setzt zurück, danach meldet die nächste Pause wieder.
	m = nil
	b.versuchen("profil:c:direkt")
	b.beenden(true, "profil:c:direkt")
	if len(m) != 0 {
		t.Fatalf("Erfolg gemeldet: %+v", m)
	}
}

func TestBremsWerLesbar(t *testing.T) {
	s := &Server{}
	for k, w := range map[string]string{
		"profil:?gast:unterwegs": "Unbekannter Profilname (von unterwegs)",
		"quelle:192.168.1.9":     "Gerät 192.168.1.9 im Heimnetz",
	} {
		if got := s.bremsWer(t.Context(), k); got != w {
			t.Errorf("%s: %q, erwartet %q", k, got, w)
		}
	}
	if bremsDauerText(30*time.Second) != "30 Sekunden" || bremsDauerText(time.Minute) != "einer Minute" ||
		bremsDauerText(4*time.Minute) != "4 Minuten" || bremsDauerText(time.Hour) != "einer Stunde" {
		t.Error("Dauertext")
	}
}
