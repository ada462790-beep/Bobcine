// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package lizenz

// Die Stufen und welche Funktion zu welcher gehört — an genau dieser
// Stelle. Wer eine Funktion umhängen will (etwa „Gemeinsam schauen" schon
// ab Plus), ändert nur die Tabelle Benoetigt unten; Server, Web und Apps
// richten sich danach (die Apps lesen sie über GET /api/v1/lizenz).
//
// Preise stehen hier bewusst nicht: Die gibt es nur in
// tools/lizenz/preise.json (für den Shop) und auf bobcine.com.

// Stufe ist Gratis, Plus oder Pro. „Ultimate" ist Pro ohne Ablauf.
type Stufe int

const (
	Gratis Stufe = 0
	Plus   Stufe = 1
	Pro    Stufe = 2
)

func (s Stufe) String() string {
	switch s {
	case Plus:
		return "plus"
	case Pro:
		return "pro"
	}
	return "gratis"
}

// StufeAus liest „gratis", „plus" oder „pro".
func StufeAus(text string) (Stufe, bool) {
	switch text {
	case "gratis":
		return Gratis, true
	case "plus":
		return Plus, true
	case "pro":
		return Pro, true
	}
	return Gratis, false
}

// Funktion ist eine Kennung, die an ihrem Einstiegspunkt geprüft wird.
type Funktion string

const (
	// Kinderprofile anlegen und Bildschirmzeit einstellen.
	Kinderprofile Funktion = "kinderprofile"
	// Umwandeln mit Hardware-Beschleunigung (VAAPI, QSV, NVENC). Ohne
	// wandelt Bobcine in Software um — abspielen geht immer.
	HardwareUmwandlung Funktion = "hardware"
	// Downloads in wählbarer Qualität vorbereiten lassen. Das Original
	// herunterladen geht immer.
	DownloadQualitaet Funktion = "download_qualitaet"
	// Unterwegs schauen über den Vermittler (Relay).
	Unterwegs Funktion = "unterwegs"
	// Gemeinsam schauen.
	Zusammen Funktion = "zusammen"
	// Umwandlungs-Helfer: ein zweiter Rechner kodiert alte Filme neu
	// (Koppeln und Aufträge holen). Ohne bleiben die Dateien, wie sie sind.
	Helfer Funktion = "helfer"
)

// Benoetigt: welche Stufe eine Funktion mindestens braucht. Alles, was
// hier nicht steht (Heimnetz, alle Apps, Abspielen …), ist frei.
var Benoetigt = map[Funktion]Stufe{
	Kinderprofile:      Plus,
	HardwareUmwandlung: Plus,
	DownloadQualitaet:  Plus,
	Helfer:             Plus,
	Unterwegs:          Pro,
	Zusammen:           Pro,
}

// Profilgrenze: so viele Profile (samt Besitzer) lassen sich je Stufe
// anlegen; 0 = unbegrenzt. Wer darüber liegt (nach einem Rückfall auf
// Gratis), behält alle Profile — nur neue gibt es keine (api/lizenz.go).
var Profilgrenze = map[Stufe]int{
	Gratis: 2,
	Plus:   6,
	Pro:    0,
}

// Darf sagt, ob Stufe s die Funktion f enthält.
func Darf(s Stufe, f Funktion) bool { return s >= Benoetigt[f] }

// Grenze ist die Profilgrenze der Stufe (0 = unbegrenzt).
func Grenze(s Stufe) int { return Profilgrenze[s] }

// StufeFuerProfile: die kleinste Stufe, mit der anzahl Profile möglich sind.
func StufeFuerProfile(anzahl int) Stufe {
	for _, s := range []Stufe{Gratis, Plus, Pro} {
		if g := Grenze(s); g == 0 || anzahl <= g {
			return s
		}
	}
	return Pro
}
