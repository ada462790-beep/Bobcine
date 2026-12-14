// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

import (
	"fmt"
	"strings"
	"testing"
)

// Sich selbst gespielt — in allen Schreibweisen von TMDb.
func TestSelbstRolle(t *testing.T) {
	for _, r := range []string{"Self", "self", "Himself", "Herself", "Themselves", "Self - Host",
		"Himself (archive footage)", "Herself - Guest", " Self (voice)", "Yourself"} {
		if !SelbstRolle(r) {
			t.Errorf("%q gilt nicht als sie selbst", r)
		}
	}
	for _, r := range []string{"", "Neo", "Selfridge", "Mrs. Selfish", "The Host", "Harry's Self-Doubt"} {
		if SelbstRolle(r) {
			t.Errorf("%q gilt als sie selbst", r)
		}
	}
}

// Aussortiert wird: sie selbst, Talk/Nachrichten/Reality, Serien unter
// drei Folgen. Doppelte Einträge werden eins, das Neueste steht oben,
// ohne Datum ganz unten.
func TestFilmografieAufbereiten(t *testing.T) {
	roh := []FilmografieTitel{
		{Art: "movie", TMDbID: 1, Titel: "Alt", Erscheint: "1999-03-31", Rolle: "Neo"},
		{Art: "movie", TMDbID: 2, Titel: "Doku", Erscheint: "2020-01-01", Rolle: "Himself (archive footage)"},
		{Art: "series", TMDbID: 10, Titel: "Late Show", Erscheint: "2015-09-08", Rolle: "Guest", Folgen: 9, Genres: []int{35, 10767}},
		{Art: "series", TMDbID: 11, Titel: "Tagesschau", Erscheint: "1952-12-26", Rolle: "Sprecher", Folgen: 40, Genres: []int{10763}},
		{Art: "series", TMDbID: 12, Titel: "Big Brother", Erscheint: "2000-03-01", Rolle: "Kandidat", Folgen: 30, Genres: []int{10764}},
		{Art: "series", TMDbID: 13, Titel: "Gastrolle", Erscheint: "2010-01-01", Rolle: "Arzt", Folgen: 2, Genres: []int{18}},
		{Art: "series", TMDbID: 14, Titel: "Hauptrolle", Erscheint: "2018-04-01", Rolle: "Kommissarin", Folgen: 3, Genres: []int{80}},
		{Art: "series", TMDbID: 15, Titel: "Unbekannt", Erscheint: "2012-01-01", Rolle: "Nachbar", Folgen: 0},
		{Art: "series", TMDbID: 16, Titel: "Talk mit Rolle", Erscheint: "2016-01-01", Rolle: "Self - Host", Folgen: 100},
		{Art: "movie", TMDbID: 3, Titel: "Zwei Rollen", Erscheint: "2021-06-01", Rolle: "Anna"},
		{Art: "movie", TMDbID: 3, Titel: "Zwei Rollen", Erscheint: "2021-06-01", Rolle: "Berta"},
		{Art: "movie", TMDbID: 3, Titel: "Zwei Rollen", Erscheint: "2021-06-01", Rolle: "Herself"},
		{Art: "movie", TMDbID: 3, Titel: "Zwei Rollen", Erscheint: "2021-06-01", Rolle: "anna"},
		{Art: "movie", TMDbID: 4, Titel: "Angekündigt", Rolle: "Hauptrolle"},
		{Art: "movie", TMDbID: 5, Titel: "Kommt bald", Erscheint: "2099-01-01", Rolle: "Ärztin"},
		// Dieselbe Kennung als Serie ist ein anderer Titel.
		{Art: "series", TMDbID: 1, Titel: "Serie mit gleicher Zahl", Erscheint: "2005-01-01", Rolle: "Tom", Folgen: 6},
		// Zwei Rollen in einer Serie: die Folgen zählen nicht doppelt.
		{Art: "series", TMDbID: 17, Titel: "Doppelt", Erscheint: "2008-01-01", Rolle: "Zwilling A", Folgen: 2},
		{Art: "series", TMDbID: 17, Titel: "Doppelt", Erscheint: "2008-01-01", Rolle: "Zwilling B", Folgen: 2},
	}
	got := FilmografieAufbereiten(roh)
	var namen []string
	for _, t := range got {
		namen = append(namen, t.Titel)
	}
	want := []string{"Kommt bald", "Zwei Rollen", "Hauptrolle", "Unbekannt", "Serie mit gleicher Zahl", "Alt", "Angekündigt"}
	if strings.Join(namen, "|") != strings.Join(want, "|") {
		t.Fatalf("Filmografie:\n %v\nerwartet\n %v", namen, want)
	}
	for _, x := range got {
		switch x.Titel {
		case "Zwei Rollen":
			if x.Rolle != "Anna / Berta" {
				t.Errorf("Rollen zusammengelegt: %q", x.Rolle)
			}
		case "Hauptrolle":
			if x.Folgen != 3 {
				t.Errorf("Folgen: %d", x.Folgen)
			}
		}
	}
}

// Gleiches Datum: nach Titel; ohne Datum am Ende, dort ebenfalls nach Titel.
func TestFilmografieSortieren(t *testing.T) {
	l := []FilmografieTitel{
		{Art: "movie", TMDbID: 1, Titel: "b", Erscheint: "2020-01-01"},
		{Art: "movie", TMDbID: 2, Titel: "Zeta"},
		{Art: "movie", TMDbID: 3, Titel: "A", Erscheint: "2020-01-01"},
		{Art: "movie", TMDbID: 4, Titel: "Alpha"},
		{Art: "movie", TMDbID: 5, Titel: "Neu", Erscheint: "2024-12-31"},
	}
	FilmografieSortieren(l)
	var ids []int
	for _, t := range l {
		ids = append(ids, t.TMDbID)
	}
	if got := fmt.Sprint(ids); got != "[5 3 1 4 2]" {
		t.Fatalf("Reihenfolge %s", got)
	}
}

// Die Kennung der Person: aus dem Feld, sonst aus dem Link unter den Quellen.
func TestPersonTMDbID(t *testing.T) {
	if n := PersonTMDbID(Person{TMDbID: 7}); n != 7 {
		t.Fatalf("aus dem Feld: %d", n)
	}
	alt := Person{Quellen: []Quelle{{"Wikipedia", "https://de.wikipedia.org/wiki/X"}, {"TMDb", "https://www.themoviedb.org/person/6384"}}}
	if n := PersonTMDbID(alt); n != 6384 {
		t.Fatalf("aus dem Link: %d", n)
	}
	if n := PersonTMDbID(Person{Quellen: []Quelle{{"TMDb", "https://www.themoviedb.org/person/abc"}}}); n != 0 {
		t.Fatalf("kaputter Link: %d", n)
	}
}
