// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

// Der Zähler „Gerade aktiv" in der Verwaltungsübersicht, bewusst grob.
//
// Eine genaue, sekundenfrische Zahl wäre ein Fenster ins Wohnzimmer: Wer
// die Übersicht offen lässt oder immer wieder lädt, sähe, wann jemand zu
// schauen beginnt und aufhört — und könnte es oft einer Person zuordnen.
// Darum gilt die Zahl je Fünf-Minuten-Block (erst die erste Anfrage im
// Block nimmt sie auf, ohne Hintergrundjob) und kommt als Stufe: 0, 1, 5,
// 10, 20, 50 — jeweils „mindestens so viele". Die Form bleibt dieselbe
// (stream.Load), damit Web und Mac-App weiterlaufen.
//
// Derselbe Wert gilt für „wiedergaben" auf der Seite Updates
// (/admin/update) und „umwandlungen" bei den Downloads (/admin/downloads).
//
// Nicht betroffen: die Liste unter „Aktive Wiedergaben" (dort beendet man
// eine Wiedergabe, die den Server überlastet — sie muss aktuell sein;
// DATENSCHUTZ.md sagt, was sie zeigt) und die Rückfrage vor einem Update
// (409 „wiedergaben_laufen"), die nur kommt, wenn man aktualisiert.

import (
	"sync"
	"time"

	"bobcine/internal/stream"
)

// lastBlock: so lange gilt eine aufgenommene Zahl.
const lastBlock = 5 * time.Minute

type lastGrob struct {
	mu    sync.Mutex
	block time.Time // Beginn des Blocks, in dem aufgenommen wurde
	wert  stream.Load
}

// grobeLast liefert die Last für die Übersicht (siehe oben).
func (s *Server) grobeLast() stream.Load {
	block := s.uhr().Truncate(lastBlock)
	s.lastGrob.mu.Lock()
	defer s.lastGrob.mu.Unlock()
	if !s.lastGrob.block.Equal(block) {
		s.lastGrob.block = block
		s.lastGrob.wert = lastVergroebern(s.live.Load())
	}
	return s.lastGrob.wert
}

// lastVergroebern macht aus genauen Zahlen Stufen. Last (gering, mittel,
// hoch) ist schon grob und bleibt.
func lastVergroebern(l stream.Load) stream.Load {
	l.Total = lastStufeZahl(l.Total)
	l.Transcodes = lastStufeZahl(l.Transcodes)
	return l
}

// lastStufeZahl: die grösste Stufe, die n nicht übersteigt.
func lastStufeZahl(n int) int {
	stufe := 0
	for _, s := range []int{1, 5, 10, 20, 50} {
		if n >= s {
			stufe = s
		}
	}
	return stufe
}
