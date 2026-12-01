// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Übernahme der Dateinamen aus der Zeit, als Bobcine Lumen hiess.
//
// Die Datenbank hiess lumen.db, die täglichen Sicherungen
// sicherungen/lumen-1.db und lumen-2.db. Beim ersten Start nach dem Update
// bekommen sie die neuen Namen — vorher wird die Datenbank sauber
// abgeschlossen (WAL in die Datei zurückgeschrieben), damit beim Umbenennen
// nichts verloren gehen kann, was nur im Write-Ahead-Log stand.
//
// Reihenfolge, falls mittendrin der Strom ausfällt: erst die Hilfsdateien
// (-wal, -shm, -journal und die Begleiter wie .vor-umbau), zuletzt die
// Datenbank selbst. Solange lumen.db noch da ist und bobcine.db nicht,
// beginnt der nächste Start einfach von vorn; ein schon umbenanntes
// bobcine.db-wal gehört dann wieder zur richtigen Datei, sobald lumen.db
// folgt. Klappt das Umbenennen der Datenbank nicht (etwa ein schreibgeschützter
// Ordner), werden die Hilfsdateien zurückbenannt, und Bobcine arbeitet mit
// lumen.db weiter — Hauptsache, die Daten sind da.

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// DateiName ist die Datenbank im Datenordner.
	DateiName = "bobcine.db"
	// AltDateiName hiess sie, als Bobcine noch Lumen hiess.
	AltDateiName = "lumen.db"
)

// Hilfsdateien von SQLite: Sie gehören zum Namen der Datenbank und müssen
// mit ihr umziehen, sonst sieht SQLite sie nicht mehr.
var sqliteBegleiter = []string{"-wal", "-shm", "-journal"}

// Begleiter, die Bobcine selbst neben die Datenbank legt (store.go,
// sicherung.go). Eine Sicherung zum Wiederherstellen kann auch erst nach dem
// Update nach einer älteren Anleitung als lumen.db.wiederherstellen
// hingelegt werden — darum werden diese bei jedem Start nachgezogen.
var eigeneBegleiter = []string{
	".wiederherstellen", ".vor-wiederherstellen",
	".vor-umbau", ".vor-umbau.alt", umbauOffenEndung,
}

// Pfad sagt, unter welchem Namen die Datenbank in dataDir liegt, ohne etwas
// umzubenennen: bobcine.db, sonst ein vorhandenes lumen.db, sonst bobcine.db
// (neu). Für Werkzeuge, die neben dem laufenden Server arbeiten
// („bobcine zuruecksetzen").
func Pfad(dataDir string) string {
	neu := filepath.Join(dataDir, DateiName)
	if vorhanden(neu) {
		return neu
	}
	if alt := filepath.Join(dataDir, AltDateiName); vorhanden(alt) {
		return alt
	}
	return neu
}

// AltNamenUebernehmen benennt lumen.db samt Hilfsdateien und Sicherungen in
// dataDir auf die neuen Namen um und gibt den Pfad der Datenbank zurück,
// mit der zu arbeiten ist. Nur aufrufen, solange die Datenbank nicht offen
// ist (beim Start, vor Open). meldung bekommt jeden Schritt für das
// Protokoll; nil = still.
func AltNamenUebernehmen(dataDir string, meldung func(string)) (string, error) {
	if meldung == nil {
		meldung = func(string) {}
	}
	neu := filepath.Join(dataDir, DateiName)
	alt := filepath.Join(dataDir, AltDateiName)

	sicherungenUebernehmen(filepath.Join(dataDir, "sicherungen"), meldung)

	if vorhanden(neu) && vorhanden(alt) {
		// Beide da: Meist war jemand nach dem Update kurz zurück auf einer
		// Lumen-Fassung (die wieder lumen.db anlegte oder eine Sicherung
		// als lumen.db einspielte) und kommt jetzt wieder. Dann ist
		// lumen.db der neuere Stand. Die ältere bobcine.db wird nicht
		// gelöscht, sondern als bobcine.db.vor-lumen beiseitegelegt.
		if !neuerAls(alt, neu) {
			meldung(fmt.Sprintf("%s und %s liegen beide im Datenordner — Bobcine nimmt das neuere %s, %s bleibt unberührt", DateiName, AltDateiName, DateiName, AltDateiName))
			begleiterNachziehen(alt, neu, eigeneBegleiter, meldung)
			return neu, nil
		}
		if err := beiseite(neu, neu+".vor-lumen"); err != nil {
			meldung(fmt.Sprintf("%s ist neuer als %s, aber %s liess sich nicht beiseitelegen (%v) — Bobcine nimmt %s", AltDateiName, DateiName, DateiName, err, AltDateiName))
			return alt, nil
		}
		meldung(fmt.Sprintf("%s ist neuer als %s — die ältere %s liegt jetzt als %s.vor-lumen daneben", AltDateiName, DateiName, DateiName, DateiName))
	}

	switch {
	case vorhanden(neu):
		begleiterNachziehen(alt, neu, eigeneBegleiter, meldung)
		return neu, nil
	case !vorhanden(alt):
		begleiterNachziehen(alt, neu, eigeneBegleiter, meldung)
		return neu, nil
	}

	// Nur lumen.db: übernehmen. Erst alles aus dem Write-Ahead-Log in die
	// Datei, damit -wal und -shm danach leer oder weg sind.
	if err := abschliessen(alt); err != nil {
		meldung(fmt.Sprintf("%s liess sich vor dem Umbenennen nicht abschliessen (%v) — Bobcine arbeitet mit %s weiter", AltDateiName, err, AltDateiName))
		return alt, nil
	}
	var verschoben []string
	zurueck := func() {
		for i := len(verschoben) - 1; i >= 0; i-- {
			e := verschoben[i]
			_ = os.Rename(neu+e, alt+e)
		}
	}
	for _, e := range append(append([]string{}, sqliteBegleiter...), eigeneBegleiter...) {
		if !vorhanden(alt + e) {
			continue
		}
		if vorhanden(neu + e) {
			// Ein Rest von einem abgebrochenen Versuch: Die SQLite-Begleiter
			// gehören zur alten Datei (sie ist ja noch da), also ersetzen.
			// Eigene Begleiter: lieber die alte Fassung stehen lassen.
			if !istSqliteBegleiter(e) {
				continue
			}
			_ = os.Remove(neu + e)
		}
		if err := os.Rename(alt+e, neu+e); err != nil {
			zurueck()
			meldung(fmt.Sprintf("%s liess sich nicht umbenennen (%v) — Bobcine arbeitet mit %s weiter", filepath.Base(alt+e), err, AltDateiName))
			return alt, nil
		}
		verschoben = append(verschoben, e)
	}
	// Ein verwaistes bobcine.db-wal ohne passende lumen.db-wal darf nicht
	// an die übernommene Datei geraten.
	for _, e := range sqliteBegleiter {
		if !enthaelt(verschoben, e) && vorhanden(neu+e) {
			_ = os.Remove(neu + e)
		}
	}
	if err := os.Rename(alt, neu); err != nil {
		zurueck()
		meldung(fmt.Sprintf("%s liess sich nicht in %s umbenennen (%v) — Bobcine arbeitet mit %s weiter", AltDateiName, DateiName, err, AltDateiName))
		return alt, nil
	}
	meldung(fmt.Sprintf("Datenbank übernommen: %s heisst jetzt %s", AltDateiName, DateiName))
	return neu, nil
}

// abschliessen öffnet die alte Datenbank kurz und schreibt das
// Write-Ahead-Log in die Datei zurück. Danach ist sie ohne -wal vollständig.
func abschliessen(pfad string) error {
	db, err := sql.Open(treiberName, pfad+"?_busy_timeout=5000")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var besetzt, seiten, zurueck int
	if err := db.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&besetzt, &seiten, &zurueck); err != nil {
		return err
	}
	if besetzt != 0 {
		return errors.New("die datenbank ist noch in benutzung")
	}
	return db.Close()
}

// neuerAls: Wurde a (samt -wal) zuletzt später geschrieben als b?
func neuerAls(a, b string) bool {
	zuletzt := func(p string) (t int64) {
		for _, e := range []string{"", "-wal"} {
			if fi, err := os.Stat(p + e); err == nil && fi.ModTime().UnixNano() > t {
				t = fi.ModTime().UnixNano()
			}
		}
		return t
	}
	return zuletzt(a) > zuletzt(b)
}

// beiseite benennt die Datenbank pfad samt SQLite-Begleitern in ziel um.
// Eine ältere Ablage unter ziel wird ersetzt.
func beiseite(pfad, ziel string) error {
	for _, e := range sqliteBegleiter {
		_ = os.Remove(ziel + e)
		if vorhanden(pfad + e) {
			if err := os.Rename(pfad+e, ziel+e); err != nil {
				return err
			}
		}
	}
	_ = os.Remove(ziel)
	return os.Rename(pfad, ziel)
}

// begleiterNachziehen benennt Begleiter von alt nach neu um, wo es den
// neuen noch nicht gibt.
func begleiterNachziehen(alt, neu string, endungen []string, meldung func(string)) {
	for _, e := range endungen {
		if vorhanden(alt+e) && !vorhanden(neu+e) {
			if err := os.Rename(alt+e, neu+e); err == nil {
				meldung(fmt.Sprintf("%s heisst jetzt %s", filepath.Base(alt+e), filepath.Base(neu+e)))
			}
		}
	}
}

// sicherungenUebernehmen benennt sicherungen/lumen-N.db in bobcine-N.db um,
// wo es die neue noch nicht gibt. Gibt es sie schon, fliegt die alte weg:
// Mehr als die Generationen, die Bobcine hält, soll nicht herumliegen — und
// eine Sicherung, die Bobcine nicht kennt, erreicht auch das Bereinigen beim
// Zurücksetzen einer PIN nicht (DATENSCHUTZ.md). Reste eines abgebrochenen
// Sicherns (lumen-neu.db) fliegen ebenfalls weg.
func sicherungenUebernehmen(ordner string, meldung func(string)) {
	if !vorhanden(ordner) {
		return
	}
	n := 0
	for i := 1; i <= 10; i++ {
		alt := filepath.Join(ordner, fmt.Sprintf("lumen-%d.db", i))
		neu := sicherungsPfad(ordner, i)
		switch {
		case vorhanden(alt) && !vorhanden(neu):
			if os.Rename(alt, neu) == nil {
				n++
			}
		case vorhanden(alt):
			_ = os.Remove(alt)
		}
	}
	_ = os.Remove(filepath.Join(ordner, "lumen-neu.db"))
	if n > 0 {
		meldung(fmt.Sprintf("%d Sicherungen übernommen (lumen-N.db heisst jetzt bobcine-N.db)", n))
	}
}

func istSqliteBegleiter(e string) bool { return enthaelt(sqliteBegleiter, e) }

func enthaelt(liste []string, s string) bool {
	for _, x := range liste {
		if x == s {
			return true
		}
	}
	return false
}

func vorhanden(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}
