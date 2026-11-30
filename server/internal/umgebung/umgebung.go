// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

// Package umgebung liest die Umgebungsvariablen des Servers.
//
// Bobine hiess früher Lumen. Die Variablen heissen jetzt BOBINE_…; die
// alten LUMEN_… gelten weiter, damit eine docker-compose.yml oder ein
// Dienst von früher nach dem Update genauso läuft wie vorher. Steht
// beides da, gilt BOBINE_…. Ein leerer Wert zählt als nicht gesetzt —
// eine Vorlage mit „BOBINE_X=${BOBINE_X:-}" soll ein gesetztes LUMEN_X
// nicht verdecken.
package umgebung

import (
	"os"
	"strings"
)

// Praefix ist der neue Anfang, AltPraefix der von früher.
const (
	Praefix    = "BOBINE_"
	AltPraefix = "LUMEN_"
)

// Alt gibt zum neuen Namen (BOBINE_X) den alten (LUMEN_X). Namen ohne den
// neuen Anfang bleiben, wie sie sind.
func Alt(name string) string {
	if rest, ok := strings.CutPrefix(name, Praefix); ok {
		return AltPraefix + rest
	}
	return name
}

// Suchen liest name (BOBINE_X), sonst den alten Namen (LUMEN_X). ok sagt,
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

// Wert liest name (BOBINE_X), sonst den alten Namen (LUMEN_X); leer, wenn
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
