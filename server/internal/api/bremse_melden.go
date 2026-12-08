// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Greift die Bremse (bremse.go), steht das im Protokoll der Verwaltung:
// Wer dort nachsieht, soll erkennen, dass jemand PINs durchprobiert — und
// bei welchem Profil, von wo. Ein einzelner Vertipper erscheint nicht,
// erst die Pause nach drei Fehlversuchen.

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (s *Server) bremseMelden(m bremsMeldung) {
	if s.st == nil {
		return
	}
	ctx, fertig := context.WithTimeout(context.Background(), 5*time.Second)
	defer fertig()
	wer := s.bremsWer(ctx, m.schluessel)
	var text string
	switch m.art {
	case "obergrenze":
		text = fmt.Sprintf("Viele Fehlversuche von unterwegs: %d in %d Minuten – weitere Versuche mit unbekannten Profilnamen werden vorerst abgewiesen",
			m.fehl, int(aussenFenster.Minutes()))
	case "nur_zu_hause":
		text = fmt.Sprintf("%s: %d Fehlversuche von unterwegs in 24 Stunden – das Profil lässt sich vorerst nur noch zu Hause anmelden", wer, m.fehl)
	default:
		text = fmt.Sprintf("%s: %d Fehlversuche – weitere Versuche erst nach %s", wer, m.fehl, bremsDauerText(m.pause))
	}
	s.st.Log(ctx, "warn", "anmeldung", text)
	s.log.Warn("bremse", "art", m.art, "wer", wer, "fehl", m.fehl)
}

// bremsWer macht aus einem Bremsschlüssel etwas Lesbares.
func (s *Server) bremsWer(ctx context.Context, k string) string {
	art, rest, _ := strings.Cut(k, ":")
	switch art {
	case "profil":
		id, weg, _ := strings.Cut(rest, ":")
		wo := "zu Hause"
		if weg == "unterwegs" {
			wo = "von unterwegs"
		}
		if strings.HasPrefix(id, "?") {
			return "Unbekannter Profilname (" + wo + ")"
		}
		if acc, err := s.st.Account(ctx, id); err == nil {
			return "Profil „" + acc.Name + "“ (" + wo + ")"
		}
		return "Profil (" + wo + ")"
	case "verwaltung":
		if acc, err := s.st.Account(ctx, rest); err == nil {
			return "Verwaltungssperre von „" + acc.Name + "“"
		}
		return "Verwaltungssperre"
	case "quelle":
		return "Gerät " + rest + " im Heimnetz"
	case "einladung":
		return "Einladungscodes von " + strings.TrimPrefix(rest, "quelle:")
	case "uebernahme":
		return "Übernahme-Adressen"
	}
	return k
}

func bremsDauerText(d time.Duration) string {
	if d >= time.Hour {
		return "einer Stunde"
	}
	if d >= 2*time.Minute {
		return fmt.Sprintf("%d Minuten", int(d.Minutes()))
	}
	if d >= time.Minute {
		return "einer Minute"
	}
	return fmt.Sprintf("%d Sekunden", int(d.Seconds()))
}
