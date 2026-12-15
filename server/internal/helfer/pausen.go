// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

// Pausen.
//
// Der Helfer läuft auf einem PC, an dem auch gespielt, gearbeitet und
// geschaut wird. Wer am PC sitzt, soll vom Kodieren nichts merken: Er
// kann es von Hand anhalten, auf ein Zeitfenster beschränken (nachts) oder
// anhalten lassen, solange ein Spiel im Vollbild läuft oder jemand die
// Maus bewegt. Eine Pause mitten in einem Auftrag gibt den Auftrag an den
// Server zurück — er beginnt später von vorn, dafür ist der PC sofort frei.

import (
	"strconv"
	"strings"
	"time"
)

// uhrzeit: „22:00" → Minuten seit Mitternacht.
func uhrzeit(s string) (int, bool) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, false
	}
	std, err1 := strconv.Atoi(h)
	min, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || std < 0 || std > 24 || min < 0 || min > 59 || (std == 24 && min != 0) {
		return 0, false
	}
	return (std*60 + min) % (24 * 60), true
}

// imZeitfenster: darf jetzt gearbeitet werden? Ein ausgeschaltetes oder
// unlesbares Zeitfenster sperrt nichts.
func imZeitfenster(z Zeitfenster, jetzt time.Time) bool {
	if !z.An {
		return true
	}
	von, ok1 := uhrzeit(z.Von)
	bis, ok2 := uhrzeit(z.Bis)
	if !ok1 || !ok2 || von == bis {
		return true
	}
	m := jetzt.Hour()*60 + jetzt.Minute()
	if von < bis {
		return m >= von && m < bis
	}
	return m >= von || m < bis // über Mitternacht
}

// pauseGrund: warum der Helfer gerade nicht arbeiten soll ("" = er darf).
// Platz und Verwaltung prüft die Hauptschleife selbst.
func (h *Helfer) pauseGrund(k Konfig) string {
	switch {
	case k.Pausiert:
		return GrundHand
	case k.PauseWiedergabe:
		return GrundWiedergabe
	case !imZeitfenster(k.Zeitfenster, h.jetzt()):
		return GrundZeitfenster
	case k.PauseBeiVollbild && h.vollbild():
		return GrundVollbild
	case k.PauseBeiBenutzung && h.benutzt():
		return GrundBenutzung
	}
	return ""
}
