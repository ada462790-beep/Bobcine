// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"log"

	"golang.org/x/sys/windows"
)

// netzRueckruf hält den Rückruf, solange die App läuft — Windows ruft ihn
// aus einem eigenen Faden, und der Speicher dafür wird nie freigegeben.
var netzRueckruf uintptr

// netzBeobachten meldet jede neue oder verschwundene IPv4-Adresse dieses
// Rechners (ein anderes WLAN, Kabel, VPN) an wechsel — dort entscheidet
// App.NetzGewechselt, ob der Beweis zu Hause neu nötig ist (aussenweg.go).
// Nur IPv4: Die Adressen im Heimnetz sind es, und die IPv6-Adressen auf
// Zeit wechseln von selbst, ohne dass das Netz ein anderes wäre.
func netzBeobachten(wechsel func()) {
	netzRueckruf = windows.NewCallback(func(_, _, art uintptr) uintptr {
		// MibParameterNotification (0) ändert nur Eigenschaften einer
		// Adresse; neu (1) oder weg (2) heisst: ein anderes Netz.
		if art == 1 || art == 2 {
			wechsel()
		}
		return 0
	})
	var h windows.Handle
	if err := windows.NotifyUnicastIpAddressChange(windows.AF_INET, netzRueckruf, nil, false, &h); err != nil {
		log.Printf("Netzwechsel lassen sich nicht beobachten: %v", err)
	}
}
