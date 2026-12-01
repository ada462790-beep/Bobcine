// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

// „VOB-Dateien automatisch in MKV umpacken" (Verwaltung › Umwandeln,
// Standard aus): Nach jedem Durchlauf kommen die einzelnen .vob-Dateien
// der Bibliothek, die als Film oder Folge eingelesen sind, in die
// Warteschlange des verlustfreien Umpackens (mkv_umpacken.go) — eine nach
// der anderen, mit niedriger Priorität, nie neben dem Umwandeln einer
// Scheibe (schwerMu). Stücke einer DVD (VIDEO_TS, VTS_01_1.VOB) bleiben
// draussen; die sind Sache von „In MKV umwandeln" für Scheiben.
//
// Das Original kommt wie beim Umpacken von Hand nach „.lumen-original"
// neben der Datei und bleibt dort, solange „Original aufbewahren" an ist
// (Standard) — sonst wird es gelöscht, sobald die MKV geprüft und
// eingetragen ist.

import (
	"context"
	"fmt"
	"os"
	"sync"

	"bobcine/internal/scan"
	"bobcine/internal/umpacken"
)

// Schlüssel in der Tabelle setting.
const (
	einstVOBAuto     = "aufraeumen.vob_auto"     // "1": an (Standard "0")
	einstVOBBehalten = "aufraeumen.vob_behalten" // "0": Original löschen (Standard "1")
)

func (s *Server) vobAutoAn(ctx context.Context) bool {
	return s.st.Setting(ctx, einstVOBAuto, "0") == "1"
}

func (s *Server) vobOriginalBehalten(ctx context.Context) bool {
	return s.st.Setting(ctx, einstVOBBehalten, "1") != "0"
}

// vobAutoAus: Dateien, deren automatisches Umpacken scheiterte oder
// abgebrochen wurde — sie werden bis zum nächsten Start nicht wieder
// eingereiht, sonst versuchte es jeder Durchlauf von neuem. Von Hand
// (Aufräumen › Ältere Dateiformate) geht es weiterhin.
var vobAutoAus sync.Map // Datei-Kennung → Pfad

func vobAutoNichtMehr(fileID, pfad string) { vobAutoAus.Store(fileID, pfad) }

// vobAutoEinreihen reiht die einzelnen .vob-Dateien einer Bibliothek
// (libID "" = aller) ein, wenn die Einstellung an ist. Zurück kommt, wie
// viele neu dazukamen.
func (s *Server) vobAutoEinreihen(ctx context.Context, libID string) int {
	if !s.vobAutoAn(ctx) || s.ff == nil || !s.ff.Available() {
		return 0
	}
	alle, err := s.st.DateienMitEndung(ctx, []string{".vob"}, "")
	if err != nil {
		return 0
	}
	auswahl := alle[:0]
	for _, d := range alle {
		if libID != "" && d.LibraryID != libID {
			continue
		}
		if d.Kind != "movie" && d.Kind != "episode" {
			continue
		}
		if p, ok := vobAutoAus.Load(d.FileID); ok && p == d.Pfad {
			continue
		}
		if scan.InDatenordner(d.Pfad) || scan.DVDTeil(d.Pfad) {
			continue
		}
		// Liegt die MKV schon daneben, gäbe es nur einen Fehler.
		if _, err := os.Lstat(umpacken.Ziel(d.Pfad)); err == nil {
			continue
		}
		auswahl = append(auswahl, d)
	}
	if len(auswahl) == 0 {
		return 0
	}
	n := s.mkvEinreihen(auswahl, s.vobOriginalBehalten(ctx), true)
	if n > 0 {
		s.st.Log(ctx, "info", "aufraeumen", fmt.Sprintf("VOB-Dateien automatisch in MKV umpacken: %d eingereiht", n))
	}
	return n
}
