// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Bobcine als Paket eines Betriebssystems — bisher nur als Synology-Paket
// (SPK, tools/synology_paket.sh). Das Startskript des Pakets setzt
// BOBCINE_PAKET=synology.
//
// Was sich damit ändert: Ein Paket gehört dem Paket-Zentrum. Ersetzte sich
// Bobcine dort selbst (wie unter Windows oder als einzelne Datei), zeigte
// das Paket-Zentrum weiter die alte Fassung, und das nächste SPK oder eine
// Reparatur legte die alte Datei wieder hin. Darum setzt Bobcine im Paket
// nichts selbst ein; die Verwaltung sagt, welches SPK es braucht und wo
// man es im Paket-Zentrum einspielt. Nachsehen, ob es Neues gibt, geht
// wie überall.

import (
	"runtime"
	"strings"

	"bobcine/internal/umgebung"
)

const paketSynology = "synology"

// imPaket nennt das Paket, in dem Bobcine läuft ("synology"), sonst leer.
// Als Variable, damit Tests es vortäuschen können — wie updateImContainer.
var imPaket = func() string {
	switch v := strings.ToLower(strings.TrimSpace(umgebung.Wert("BOBCINE_PAKET"))); v {
	case paketSynology:
		return v
	}
	return ""
}

// synologyArch: wie das SPK für diesen Rechner heisst (DSM-Bauart).
func synologyArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	}
	return runtime.GOARCH
}

// synologyPaketDatei: der Name des SPK einer Veröffentlichung für diesen
// Rechner, wie release.yml es anhängt.
func synologyPaketDatei(tag string) string {
	return "bobcine-" + tag + "-synology-" + synologyArch() + ".spk"
}

// paketAnleitung: ein Satz für Mac-App und Protokoll, wie das Update im
// Paket geht. Die Web-App baut ihren Text selbst.
func paketAnleitung() string {
	return "Im Synology-Paket setzt Bobcine Updates nicht selbst ein. Lade das SPK für dein Gerät (" +
		synologyPaketDatei("<fassung>") + ") von der Seite der Veröffentlichung und spiel es im Paket-Zentrum " +
		"über „Manuelle Installation“ ein — Daten und Einstellungen bleiben."
}
