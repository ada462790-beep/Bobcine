// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

import (
	"testing"

	"bobcine/internal/lokal"
	"bobcine/internal/store"
)

// „Getaway" (2013): Die NFO nennt Selena Gomez an sechster Stelle, ohne
// Bilder; TMDb hat die Hauptrollen in der richtigen Reihenfolge mit Fotos.
func TestBesetzungZusammen(t *testing.T) {
	tmdb := []store.Person{
		{Name: "Ethan Hawke", Rolle: "Brent Magna", Bild: "a.jpg"},
		{Name: "Selena Gomez", Rolle: "The Kid", Bild: "b.jpg"},
		{Name: "Jon Voight", Rolle: "", Bild: "c.jpg"},
	}
	nfo := []lokal.NFOPerson{
		{Name: "Ethan Hawke", Rolle: "Brent Magna"},
		{Name: "Rebecca Budig", Rolle: "Leanne"},
		{Name: "Dimo Alexiev", Rolle: "Henchman #1"},
		{Name: "selena  gomez", Rolle: "The Kid"},
		{Name: "Jon Voight", Rolle: "The Voice"},
	}
	alt := []store.Person{{Name: "Rebecca Budig", Bild: "lokal-rebecca.jpg"}}
	got := BesetzungZusammen(tmdb, nfo, alt)
	namen := []string{}
	for _, p := range got {
		namen = append(namen, p.Name)
	}
	want := []string{"Ethan Hawke", "Selena Gomez", "Jon Voight", "Rebecca Budig", "Dimo Alexiev"}
	if len(namen) != len(want) {
		t.Fatalf("Reihenfolge: %v", namen)
	}
	for i := range want {
		if namen[i] != want[i] {
			t.Fatalf("Reihenfolge: %v, erwartet %v", namen, want)
		}
	}
	if got[2].Rolle != "The Voice" {
		t.Errorf("Rolle aus der NFO fehlt: %+v", got[2])
	}
	if got[3].Bild != "lokal-rebecca.jpg" {
		t.Errorf("lokales Bild verloren: %+v", got[3])
	}
	if got[1].Bild != "b.jpg" {
		t.Errorf("TMDb-Bild fehlt: %+v", got[1])
	}
}
