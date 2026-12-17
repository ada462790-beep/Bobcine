// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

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
	"encoding/json"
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

// einstVOBAutoAus: Dateien, deren automatisches Umpacken scheiterte oder
// abgebrochen wurde — als JSON {Datei-Kennung: Fassung}. Sie werden nicht
// wieder eingereiht, solange die Datei dieselbe ist (Pfad, Grösse,
// Änderungszeit), sonst versuchte es jeder Durchlauf von neuem. Früher galt
// das nur bis zum nächsten Start: Nach jedem Update las die NAS dieselben
// Dutzend gescheiterten VOBs wieder stundenlang ganz durch — und schob
// dabei die Datenbank aus dem Speicher. Von Hand (Aufräumen › Ältere
// Dateiformate) geht es weiterhin.
const einstVOBAutoAus = "aufraeumen.vob_auto_aus"

var vobAutoAusMu sync.Mutex

// vobFassung: woran Bobcine erkennt, dass eine Datei noch dieselbe ist.
func vobFassung(pfad string) string {
	info, err := os.Stat(pfad)
	if err != nil {
		return pfad
	}
	return fmt.Sprintf("%s|%d|%d", pfad, info.Size(), info.ModTime().Unix())
}

func (s *Server) vobAutoAusLesen(ctx context.Context) map[string]string {
	m := map[string]string{}
	_ = json.Unmarshal([]byte(s.st.Setting(ctx, einstVOBAutoAus, "{}")), &m)
	return m
}

// vobAutoNichtMehr merkt sich eine Datei, deren automatisches Umpacken
// nicht klappte — auch über einen Neustart hinweg.
func (s *Server) vobAutoNichtMehr(fileID, pfad string) {
	vobAutoAusMu.Lock()
	defer vobAutoAusMu.Unlock()
	ctx := s.hintergrund()
	m := s.vobAutoAusLesen(ctx)
	m[fileID] = vobFassung(pfad)
	if b, err := json.Marshal(m); err == nil {
		_ = s.st.SetSetting(ctx, einstVOBAutoAus, string(b))
	}
}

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
	vobAutoAusMu.Lock()
	aus := s.vobAutoAusLesen(ctx)
	vobAutoAusMu.Unlock()
	auswahl := alle[:0]
	for _, d := range alle {
		if libID != "" && d.LibraryID != libID {
			continue
		}
		if d.Kind != "movie" && d.Kind != "episode" {
			continue
		}
		if f, ok := aus[d.FileID]; ok && f == vobFassung(d.Pfad) {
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
