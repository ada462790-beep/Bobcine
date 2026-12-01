// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

import "testing"

func TestSammlungHerleiten(t *testing.T) {
	for _, f := range []struct {
		stimmen map[string]int
		n       int
		want    string
	}{
		{map[string]int{"1": 1}, 1, "1"},
		{map[string]int{"1": 1}, 2, "1"},                // die Hälfte genügt
		{map[string]int{"1": 1}, 3, ""},                 // weniger als die Hälfte
		{map[string]int{"1": 1, "2": 1}, 2, ""},         // Gleichstand
		{map[string]int{"1": 2, "2": 2}, 4, ""},         // Gleichstand
		{map[string]int{"1": 3, "2": 1}, 4, "1"},        // Mehrheit
		{map[string]int{"1": 1, "2": 1, "3": 1}, 3, ""}, // „Marvel"
		{map[string]int{}, 2, ""},
	} {
		if got := SammlungHerleiten(f.stimmen, f.n); got != f.want {
			t.Errorf("%v / %d: %q, erwartet %q", f.stimmen, f.n, got, f.want)
		}
	}
}

func TestSammlungOffen(t *testing.T) {
	for _, f := range []struct {
		stimmen map[string]int
		offen   int
		n       int
		want    bool
	}{
		{map[string]int{}, 1, 1, true},        // ein Film, noch nicht gefragt
		{map[string]int{"1": 1}, 0, 1, false}, // nichts mehr offen
		{map[string]int{"1": 1}, 1, 2, true},  // der zweite könnte gleichziehen
		{map[string]int{"1": 2}, 1, 3, false}, // steht fest
		{map[string]int{}, 1, 3, false},       // zwei ohne Sammlung: keine erreicht die Hälfte
		{map[string]int{"1": 1}, 1, 4, true},  // 1+1 von 4 wäre die Hälfte
		{map[string]int{"1": 1, "2": 1}, 1, 5, false},
	} {
		if got := SammlungOffen(f.stimmen, f.offen, f.n); got != f.want {
			t.Errorf("%v / %d offen / %d: %v, erwartet %v", f.stimmen, f.offen, f.n, got, f.want)
		}
	}
}
