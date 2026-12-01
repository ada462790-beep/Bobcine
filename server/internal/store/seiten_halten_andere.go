// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !linux

package store

// Ausser unter Linux lässt sich nicht erfragen, was im Datei-Speicher
// liegt — ohne das könnte das Halten die Platten wecken. Also nichts.
const seitenHaltenMoeglich = false

func imSpeicherAnteil(string) (float64, bool) { return 0, false }

func seitenBeruehren(string) int { return 0 }
