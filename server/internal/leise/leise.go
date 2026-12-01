// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

// Package leise öffnet Mediendateien, ohne ihre Zugriffszeit (atime) zu
// verändern.
//
// Die Zugriffszeit einer Datei verrät, wann sie zuletzt gelesen wurde —
// wer an den Medienordner kommt (ein anderes Konto auf dem NAS, eine
// Sicherung mit Zeitstempeln), könnte daraus ablesen, was wann geschaut
// wurde. Unter Linux öffnet Oeffnen darum mit O_NOATIME. Das erlaubt der
// Kern nur dem Besitzer der Datei (oder mit CAP_FOWNER); sonst antwortet
// er mit EPERM, und Oeffnen versucht es ohne. Andere Systeme öffnen
// gewöhnlich.
//
// FFmpeg öffnet die Dateien selbst und setzt die Zugriffszeit wie jedes
// Programm. Dagegen hilft nur, den Medienordner mit noatime einzuhängen
// (siehe README, „Datenschutz").
package leise

import "os"

// Oeffnen öffnet pfad zum Lesen, unter Linux möglichst ohne die
// Zugriffszeit zu setzen.
func Oeffnen(pfad string) (*os.File, error) { return oeffnen(pfad) }
