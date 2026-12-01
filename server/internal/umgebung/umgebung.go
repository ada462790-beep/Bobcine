// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

// Package umgebung liest die Umgebungsvariablen des Servers.
//
// Bobcine hiess früher Bobine, davor Lumen. Die Variablen heissen jetzt
// BOBCINE_…; die alten BOBINE_… und LUMEN_… gelten weiter, damit eine
// docker-compose.yml oder ein Dienst von früher nach dem Update genauso
// läuft wie vorher. Steht mehreres da, gilt BOBCINE_…, dann BOBINE_…,
// dann LUMEN_…. Ein leerer Wert zählt als nicht gesetzt — eine Vorlage mit
// „BOBCINE_X=${BOBCINE_X:-}" soll ein gesetztes BOBINE_X oder LUMEN_X
// nicht verdecken.
package umgebung

import (
	"os"
	"strings"
)

// Praefix ist der neue Anfang; AltPraefixe sind die von früher, der
// jüngere zuerst (in dieser Reihenfolge wird gesucht).
const Praefix = "BOBCINE_"

var AltPraefixe = []string{"BOBINE_", "LUMEN_"}

// Alte gibt zum neuen Namen (BOBCINE_X) die alten (BOBINE_X, LUMEN_X).
// Namen ohne den neuen Anfang haben keine alten.
func Alte(name string) []string {
	rest, ok := strings.CutPrefix(name, Praefix)
	if !ok {
		return nil
	}
	alte := make([]string, 0, len(AltPraefixe))
	for _, p := range AltPraefixe {
		alte = append(alte, p+rest)
	}
	return alte
}

// Suchen liest name (BOBCINE_X), sonst die alten Namen (BOBINE_X, dann
// LUMEN_X). ok sagt, ob einer davon einen nicht leeren Wert hat.
func Suchen(name string) (string, bool) {
	if v := os.Getenv(name); v != "" {
		return v, true
	}
	for _, alt := range Alte(name) {
		if v := os.Getenv(alt); v != "" {
			return v, true
		}
	}
	return "", false
}

// Wert liest name (BOBCINE_X), sonst die alten Namen (BOBINE_X, LUMEN_X);
// leer, wenn keiner gesetzt ist.
func Wert(name string) string {
	v, _ := Suchen(name)
	return v
}

// Oder liest name wie Wert und gibt vorgabe, wenn nichts gesetzt ist.
func Oder(name, vorgabe string) string {
	if v, ok := Suchen(name); ok {
		return v
	}
	return vorgabe
}
