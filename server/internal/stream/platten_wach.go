// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package stream

// PlattenWach: Läuft gerade Hintergrundarbeit mit FFmpeg (Niedrig,
// NiedrigStarten) — oder lief sie eben noch? Dann drehen die Platten der
// NAS ohnehin, und die Datenbank darf am Stück nachgeladen werden, wenn
// die Arbeit sie aus dem Speicher geschoben hat (store/seiten_halten.go).

import (
	"sync/atomic"
	"time"
)

// wachNach: so lange nach dem letzten Hintergrund-Aufruf gelten die
// Platten noch als wach.
const wachNach = 5 * time.Minute

var (
	schwerLaeuft  atomic.Int32
	schwerZuletzt atomic.Int64 // Unix-Sekunden
)

func schwerBeginn() {
	schwerLaeuft.Add(1)
	schwerZuletzt.Store(time.Now().Unix())
}

func schwerEnde() {
	schwerLaeuft.Add(-1)
	schwerZuletzt.Store(time.Now().Unix())
}

// schwerGestartet: für NiedrigStarten, dessen Ende der Aufrufer abwartet.
func schwerGestartet() { schwerZuletzt.Store(time.Now().Unix()) }

// PlattenWach meldet, ob Hintergrundarbeit läuft oder eben noch lief.
func PlattenWach() bool {
	if schwerLaeuft.Load() > 0 {
		return true
	}
	z := schwerZuletzt.Load()
	return z != 0 && time.Since(time.Unix(z, 0)) < wachNach
}
