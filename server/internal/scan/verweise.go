// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package scan

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// geschuetzt ist Bobcines Datenordner (Datenbank, Schlüssel, Sicherungen).
var geschuetzt atomic.Pointer[string]

// DatenordnerSchuetzen nennt den Ordner, in den kein Verweis aus einer
// Mediathek zeigen darf. "" hebt den Schutz auf (für Tests; beim Start
// ist der Datenordner nie leer).
func DatenordnerSchuetzen(ordner string) {
	if ordner == "" {
		geschuetzt.Store(nil)
		return
	}
	if echt, err := filepath.EvalSymlinks(ordner); err == nil {
		ordner = echt
	}
	if abs, err := filepath.Abs(ordner); err == nil {
		ordner = abs
	}
	geschuetzt.Store(&ordner)
}

// VerweisInDatenordner meldet einen symbolischen Verweis, der in Bobcines
// Datenordner zeigt. Solche Dateien nimmt Bobcine nicht auf: Ein „Film" als
// Verweis auf /data/bobcine.db hätte jedem Profil die ganze Datenbank zum
// Herunterladen gegeben. Verweise anderswohin (auf eine zweite Freigabe,
// ein anderes Volume) sind auf einem NAS üblich und bleiben erlaubt.
func VerweisInDatenordner(pfad string, d fs.DirEntry) bool {
	if d == nil || d.Type()&fs.ModeSymlink == 0 {
		return false
	}
	return InDatenordner(pfad)
}

// keineDatei: eine Leitung (FIFO), ein Gerät oder ein Verweis darauf. Wer so
// etwas öffnet, wartet auf jemanden, der hineinschreibt — jeder Durchlauf
// stand dort eine halbe Minute, und ein Abspielen für immer.
func keineDatei(pfad string, d fs.DirEntry) bool {
	art := d.Type()
	if art&fs.ModeSymlink != 0 {
		info, err := os.Stat(pfad)
		if err != nil {
			return false
		}
		art = info.Mode()
	}
	return art&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice) != 0
}

// InDatenordner prüft, ob pfad nach dem Auflösen aller Verweise im
// Datenordner liegt. Was sich nicht auflösen lässt, gilt als verdächtig.
func InDatenordner(pfad string) bool {
	d := geschuetzt.Load()
	if d == nil {
		return false
	}
	ziel, err := filepath.EvalSymlinks(pfad)
	if err != nil {
		return true
	}
	rel, err := filepath.Rel(*d, ziel)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// InDatenordnerNachName: wie InDatenordner, aber nur nach dem Namen, ohne
// Verweise aufzulösen — liest nichts von der Platte. Für Listen über
// tausende Dateien (EvalSymlinks fragt jeden Ordner im Pfad einzeln ab,
// auf schlafenden NAS-Platten zig Sekunden). Wer danach etwas mit der
// Datei tut, prüft gründlich mit InDatenordner.
func InDatenordnerNachName(pfad string) bool {
	d := geschuetzt.Load()
	if d == nil {
		return false
	}
	rel, err := filepath.Rel(*d, filepath.Clean(pfad))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// EnthaeltDatenordner prüft, ob der Datenordner nach dem Auflösen aller
// Verweise in ordner liegt — eine Mediathek „/srv" mit den Daten unter
// „/srv/bobcine" etwa. Was sich nicht auflösen lässt, gilt als verdächtig.
func EnthaeltDatenordner(ordner string) bool {
	d := geschuetzt.Load()
	if d == nil {
		return false
	}
	echt, err := filepath.EvalSymlinks(ordner)
	if err != nil {
		return true
	}
	if abs, err := filepath.Abs(echt); err == nil {
		echt = abs
	}
	rel, err := filepath.Rel(echt, *d)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
