// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

// Package umgebung liest die Umgebungsvariablen des Servers.
//
// Bobcine hiess früher Lumen. Die Variablen heissen jetzt BOBCINE_…; die
// alten LUMEN_… gelten weiter, damit eine docker-compose.yml oder ein
// Dienst von früher nach dem Update genauso läuft wie vorher. Steht
// beides da, gilt BOBCINE_…. Ein leerer Wert zählt als nicht gesetzt —
// eine Vorlage mit „BOBCINE_X=${BOBCINE_X:-}" soll ein gesetztes LUMEN_X
// nicht verdecken.
package umgebung

import (
	"os"
	"strings"
)

// Praefix ist der neue Anfang, AltPraefix der von früher.
const (
	Praefix    = "BOBCINE_"
	AltPraefix = "LUMEN_"
)

// Alt gibt zum neuen Namen (BOBCINE_X) den alten (LUMEN_X). Namen ohne den
// neuen Anfang bleiben, wie sie sind.
func Alt(name string) string {
	if rest, ok := strings.CutPrefix(name, Praefix); ok {
		return AltPraefix + rest
	}
	return name
}

// Suchen liest name (BOBCINE_X), sonst den alten Namen (LUMEN_X). ok sagt,
// ob einer von beiden einen nicht leeren Wert hat.
func Suchen(name string) (string, bool) {
	if v := os.Getenv(name); v != "" {
		return v, true
	}
	if alt := Alt(name); alt != name {
		if v := os.Getenv(alt); v != "" {
			return v, true
		}
	}
	return "", false
}

// Wert liest name (BOBCINE_X), sonst den alten Namen (LUMEN_X); leer, wenn
// keiner gesetzt ist.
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
