// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package abgleich spricht mit TMDb und Trakt über die Bewertungen eines
// Profils (Issue #10): anmelden, senden, holen, abmelden — und entscheidet,
// welche Seite bei einem Widerspruch gewinnt.
//
// Es kennt weder Datenbank noch Profile. Was es bekommt, sind Tokens und
// Kennungen; was es zurückgibt, Bewertungen 1 bis 10 mit dem Tag, an dem
// sie beim Dienst entstanden, wenn der Dienst ihn nennt.
//
// Bewusst nicht dabei: IMDb. IMDb hat keine Schnittstelle für persönliche
// Bewertungen; Bobcine liest dort nur den Export („Your Ratings", CSV).
// Sich mit Konto und Passwort bei IMDb anzumelden und die Webseite
// fernzusteuern, hiesse, das Passwort zu speichern und gegen die
// Nutzungsbedingungen zu arbeiten — das tut Bobcine nicht.
package abgleich

import (
	"errors"
	"math"
	"time"
)

// Eintrag: eine Bewertung bei einem Dienst.
type Eintrag struct {
	Art    string // movie | series
	TMDbID string
	IMDbID string
	Wert   int       // 1..10
	Zeit   time.Time // wann beim Dienst bewertet; Null, wenn der Dienst es nicht sagt
}

// Fehler, die der Aufrufer unterscheiden muss.
var (
	// ErrAbgemeldet: Das Token gilt beim Dienst nicht mehr (dort getrennt,
	// abgelaufen). Das Profil muss neu verbinden.
	ErrAbgemeldet = errors.New("beim Dienst nicht mehr angemeldet")
	// ErrNochNicht: Die Anmeldung ist noch nicht bestätigt (weiter warten).
	ErrNochNicht = errors.New("noch nicht bestätigt")
	// ErrLangsamer: Der Dienst bittet, seltener nachzufragen.
	ErrLangsamer = errors.New("seltener nachfragen")
	// ErrAbgelehnt: Die Anmeldung wurde beim Dienst abgelehnt.
	ErrAbgelehnt = errors.New("anmeldung abgelehnt")
	// ErrAbgelaufen: Der Code ist abgelaufen; von vorn beginnen.
	ErrAbgelaufen = errors.New("code abgelaufen")
)

// Runden: eine Bewertung vom Dienst (TMDb erlaubt halbe Punkte) auf eine
// ganze Zahl von 1 bis 10 — x,5 nach oben (8,5 → 9). 0 = keine.
func Runden(v float64) int {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	return min(10, max(1, int(math.Floor(v+0.5))))
}

// ---------------------------------------------------------------- Entscheiden

// Lage: was über einen Titel bekannt ist, wenn mit einem Dienst
// abgeglichen wird. Werte 1..10, 0 = keine Bewertung. Tage als Unix-Zeit
// um Mitternacht.
type Lage struct {
	Lokal    int   // in Bobcine
	LokalTag int64 // wann in Bobcine bewertet
	Fern     int   // beim Dienst
	FernTag  int64 // wann beim Dienst bewertet; 0 = unbekannt
	Zuletzt  int   // was beim letzten Abgleich auf beiden Seiten galt
	Heute    int64 // der Tag des Abgleichs (für FernTag unbekannt)
	Holen    bool  // der Dienst darf Bobcine ändern
	Senden   bool  // Bobcine darf den Dienst ändern
}

// Tat: was zu tun ist. Keine bedeutet: nichts.
type Tat struct {
	LokalSetzen bool // Bobcine bekommt Fern (0 = Bewertung löschen)
	Senden      bool // der Dienst bekommt Lokal (0 = dort löschen)
	Merken      bool // beide Seiten sind gleich: Zuletzt = Lokal
}

// Entscheiden: Wer hat sich seit dem letzten Abgleich geändert?
//
//   - Nur eine Seite: Ihr Wert gilt für beide — sofern sie die andere
//     ändern darf (Modus).
//   - Beide, verschieden: Die neuere gewinnt. Am selben Tag bleibt die
//     Bewertung in Bobcine (die Tage sind nicht genauer). Nennt der Dienst
//     keinen Tag (TMDb), zählt der Tag, an dem Bobcine die Änderung sieht.
//   - Beide gleich: nur merken.
//
// Weil Zuletzt erst gesetzt wird, wenn beide Seiten wirklich gleich sind,
// springt eine Bewertung nicht hin und her: Eine Seite, die seither
// niemand angefasst hat, gewinnt nie gegen eine geänderte.
func Entscheiden(l Lage) Tat {
	if l.Lokal == l.Fern {
		return Tat{Merken: l.Zuletzt != l.Lokal}
	}
	lokalNeu := l.Lokal != l.Zuletzt
	fernNeu := l.Fern != l.Zuletzt
	switch {
	case lokalNeu && !fernNeu:
		return Tat{Senden: l.Senden}
	case fernNeu && !lokalNeu:
		return Tat{LokalSetzen: l.Holen}
	}
	// Beide geändert, verschieden.
	fernTag := l.FernTag
	if fernTag <= 0 {
		fernTag = l.Heute
	}
	if fernTag > l.LokalTag && l.Holen {
		return Tat{LokalSetzen: true}
	}
	if fernTag <= l.LokalTag && l.Senden {
		return Tat{Senden: true}
	}
	// Die neuere Seite darf die andere nicht ändern: so lassen.
	return Tat{}
}

// Tag: Mitternacht (UTC) eines Zeitpunkts als Unix-Zeit; 0 für die Nullzeit.
func Tag(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UTC().Truncate(24 * time.Hour).Unix()
}
