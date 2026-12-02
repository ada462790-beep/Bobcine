// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !linux

package store

// Ausser unter Linux lässt sich nicht erfragen, was im Datei-Speicher
// liegt — ohne das könnte das Halten die Platten wecken. Also nichts.
const seitenHaltenMoeglich = false

func imSpeicherAnteil(string) (float64, bool) { return 0, false }

func seitenBeruehren(string) int { return 0 }
