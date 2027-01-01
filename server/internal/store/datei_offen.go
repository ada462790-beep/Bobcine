// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Die Datenbankdatei neben SQLite öffnen, ohne SQLite die Sperren zu nehmen.
//
// Unter Linux und macOS gehören Dateisperren dem Prozess, nicht dem Griff:
// Schliesst irgendein Teil eines Programms eine Datei, verliert das ganze
// Programm seine Sperren darauf — auch die, mit der SQLite sagt „ich habe
// diese Datenbank offen". Das Vorladen und Halten der Seiten
// (seiten_halten.go) öffnete und schloss sie. Danach hielt sich ein anderes
// Programm, das die Datenbank kurz öffnete, für das letzte und löschte beim
// Beenden das Schreibprotokoll (-wal) unter dem laufenden Server weg; der
// antwortete nur noch mit „disk I/O error", bis ihn jemand neu startete.
// Neuere SQLite-Fassungen — auch die in Bobcine, also „bobcine
// zuruecksetzen" — merken das und lassen es stehen; ein älteres sqlite3 auf
// dem NAS oder in einem Skript nicht.
//
// Darum bleibt für jede offene Datenbank ein Griff offen, bis auch SQLite
// sie schliesst. (Auf -wal liegen keine Sperren; das darf man schliessen.)

import (
	"os"
	"sync"
)

var offeneDBs = struct {
	sync.Mutex
	nach map[string]*offeneDB
}{nach: map[string]*offeneDB{}}

type offeneDB struct {
	stores int
	datei  *os.File // erst beim ersten Gebrauch geöffnet
}

// dbAnmelden: Ab jetzt hat SQLite pfad offen.
func dbAnmelden(pfad string) {
	offeneDBs.Lock()
	defer offeneDBs.Unlock()
	d := offeneDBs.nach[pfad]
	if d == nil {
		d = &offeneDB{}
		offeneDBs.nach[pfad] = d
	}
	d.stores++
}

// dbAbmelden: SQLite hat pfad geschlossen.
func dbAbmelden(pfad string) {
	offeneDBs.Lock()
	defer offeneDBs.Unlock()
	d := offeneDBs.nach[pfad]
	if d == nil {
		return
	}
	if d.stores--; d.stores > 0 {
		return
	}
	if d.datei != nil {
		_ = d.datei.Close()
	}
	delete(offeneDBs.nach, pfad)
}

// nebenherOeffnen öffnet eine Datei zum Lesen; zu gibt sie zurück. Ist sie
// eine offene Datenbank, bleibt der Griff dahinter offen.
func nebenherOeffnen(pfad string) (f *os.File, zu func(), err error) {
	offeneDBs.Lock()
	defer offeneDBs.Unlock()
	d := offeneDBs.nach[pfad]
	if d != nil && d.datei != nil {
		return d.datei, func() {}, nil
	}
	if f, err = os.Open(pfad); err != nil {
		return nil, nil, err
	}
	if d != nil {
		d.datei = f
		return f, func() {}, nil
	}
	return f, func() { _ = f.Close() }, nil
}
