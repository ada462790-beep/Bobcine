// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

// Der Arbeitsordner.
//
// In der Windows-App kann man jeden Ordner als Arbeitsordner wählen — auch
// „D:\" oder einen Ordner mit eigenen Dateien. Der Helfer arbeitet darum
// nie direkt darin, sondern in einem eigenen Unterordner mit einem Namen,
// den sonst niemand benutzt (ArbeitsUnterordner), und legt dort eine
// Markierungsdatei an. Aufgeräumt wird nur, wenn die Markierung da ist,
// und auch dann nur, was der Helfer selbst anlegt: Auftragsordner
// „auftrag-<kennung>" mit „quelle.<endung>" und „ergebnis.mkv" darin.
// Alles andere bleibt liegen, auch wenn es im eigenen Unterordner steht.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

const (
	// ArbeitsUnterordner: der eigene Ordner im gewählten Arbeitsordner.
	ArbeitsUnterordner = "bobcine-helfer-arbeit"
	// markierung: diese Datei legt der Helfer in seinen Unterordner.
	markierung       = ".bobcine-helfer"
	markierungInhalt = "Arbeitsordner des Bobcine-Umwandlungs-Helfers. Dateien hier werden beim Start aufgeräumt.\n"
	auftragPraefix   = "auftrag-"
)

var (
	auftragOrdnerMuster = regexp.MustCompile(`^auftrag-[A-Za-z0-9_-]{1,64}$`)
	auftragDateiMuster  = regexp.MustCompile(`^(quelle\.[a-z0-9]{1,8}|ergebnis\.mkv)$`)
)

// errFremderOrdner: der Unterordner gibt es schon, aber nicht vom Helfer.
var errFremderOrdner = errors.New("arbeitsordner gehört nicht dem helfer")

// arbeitVorbereiten legt den eigenen Unterordner samt Markierung an und
// räumt Reste eines früheren Laufs weg (Absturz, Strom weg).
func (h *Helfer) arbeitVorbereiten(k Konfig) error {
	dir := filepath.Join(h.arbeitsordner(k), ArbeitsUnterordner)
	if err := arbeitsordnerOeffnen(dir); err != nil {
		return err
	}
	h.arbeit = dir
	aufraeumen(dir, h.log.Printf)
	return nil
}

// arbeitsordnerOeffnen: den eigenen Unterordner anlegen oder als eigenen
// erkennen. Steht dort schon etwas ohne Markierung, gehört es nicht dem
// Helfer — dann lieber gar nicht anfangen.
func arbeitsordnerOeffnen(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, markierung)); err == nil {
		return nil
	}
	eintraege, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	case err != nil:
		return err
	case len(eintraege) > 0:
		return fmt.Errorf("%w: %s enthält fremde Dateien — bitte einen anderen Arbeitsordner wählen", errFremderOrdner, dir)
	}
	return os.WriteFile(filepath.Join(dir, markierung), []byte(markierungInhalt), 0o600)
}

// istEigen: trägt der Ordner die Markierung?
func istEigen(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, markierung))
	return err == nil && info.Mode().IsRegular()
}

// aufraeumen löscht im markierten Ordner die Auftragsordner früherer
// Läufe — darin nur die eigenen Dateien, den Ordner nur, wenn er danach
// leer ist.
func aufraeumen(dir string, protokoll func(string, ...any)) {
	if !istEigen(dir) {
		return
	}
	eintraege, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range eintraege {
		if e.IsDir() && auftragOrdnerMuster.MatchString(e.Name()) {
			if err := auftragOrdnerLoeschen(filepath.Join(dir, e.Name())); err != nil && protokoll != nil {
				protokoll("Arbeitsordner: %s bleibt liegen (%v)", e.Name(), err)
			}
		}
	}
}

// auftragOrdnerLoeschen: eigene Dateien weg, dann der Ordner (nur wenn
// leer — sonst liegt dort etwas Fremdes, und das bleibt).
func auftragOrdnerLoeschen(ordner string) error {
	eintraege, err := os.ReadDir(ordner)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range eintraege {
		if e.Type().IsRegular() && auftragDateiMuster.MatchString(e.Name()) {
			if err := os.Remove(filepath.Join(ordner, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return os.Remove(ordner)
}

// auftragOrdner: der Ordner eines Auftrags.
func (h *Helfer) auftragOrdner(id string) string {
	return filepath.Join(h.arbeit, auftragPraefix+sicherName(id))
}
