// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Übernahme der Dateinamen aus der Zeit, als Bobcine Bobine hiess (und
// davor Lumen).
//
// Die Datenbank hiess bobine.db (davor lumen.db), die täglichen
// Sicherungen sicherungen/bobine-1.db (lumen-1.db) usw. Beim ersten Start
// nach dem Update bekommen sie die neuen Namen — vorher wird die Datenbank
// sauber abgeschlossen (WAL in die Datei zurückgeschrieben), damit beim
// Umbenennen nichts verloren gehen kann, was nur im Write-Ahead-Log stand.
//
// Die alten Namen werden der Reihe nach angesehen, der jüngste zuerst:
// erst bobine.db, dann lumen.db. Jeder Schritt ist derselbe wie beim
// Wechsel von Lumen zu Bobine.
//
// Reihenfolge, falls mittendrin der Strom ausfällt: erst die Hilfsdateien
// (-wal, -shm, -journal und die Begleiter wie .vor-umbau), zuletzt die
// Datenbank selbst. Solange die alte Datei noch da ist und bobcine.db
// nicht, beginnt der nächste Start einfach von vorn; ein schon umbenanntes
// bobcine.db-wal gehört dann wieder zur richtigen Datei, sobald die
// Datenbank folgt. Klappt das Umbenennen der Datenbank nicht (etwa ein
// schreibgeschützter Ordner), werden die Hilfsdateien zurückbenannt, und
// Bobcine arbeitet mit der alten Datei weiter — Hauptsache, die Daten sind da.

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DateiName ist die Datenbank im Datenordner.
	DateiName = "bobcine.db"
	// VorigerDateiName hiess sie, als Bobcine noch Bobine hiess.
	VorigerDateiName = "bobine.db"
	// AltDateiName hiess sie, als Bobcine (Bobine) noch Lumen hiess.
	AltDateiName = "lumen.db"
)

// AltDateiNamen: alle früheren Namen der Datenbank, der jüngste zuerst.
var AltDateiNamen = []string{VorigerDateiName, AltDateiName}

// altPraefix: „bobine" aus „bobine.db" — so beginnen auch die Sicherungen
// (bobine-1.db) und die Ablage beim Zurückkehren (.vor-bobine).
func altPraefix(name string) string { return strings.TrimSuffix(name, ".db") }

// Hilfsdateien von SQLite: Sie gehören zum Namen der Datenbank und müssen
// mit ihr umziehen, sonst sieht SQLite sie nicht mehr.
var sqliteBegleiter = []string{"-wal", "-shm", "-journal"}

// Begleiter, die Bobcine selbst neben die Datenbank legt (store.go,
// sicherung.go). Eine Sicherung zum Wiederherstellen kann auch erst nach dem
// Update nach einer älteren Anleitung als bobine.db.wiederherstellen (oder
// lumen.db.wiederherstellen)
// hingelegt werden — darum werden diese bei jedem Start nachgezogen.
var eigeneBegleiter = []string{
	".wiederherstellen", ".vor-wiederherstellen",
	".vor-umbau", ".vor-umbau.alt", umbauOffenEndung,
}

// Pfad sagt, unter welchem Namen die Datenbank in dataDir liegt, ohne etwas
// umzubenennen: bobcine.db, sonst ein vorhandenes bobine.db, sonst
// lumen.db, sonst bobcine.db (neu). Für Werkzeuge, die neben dem laufenden
// Server arbeiten („bobcine zuruecksetzen").
func Pfad(dataDir string) string {
	neu := filepath.Join(dataDir, DateiName)
	if vorhanden(neu) {
		return neu
	}
	for _, name := range AltDateiNamen {
		if alt := filepath.Join(dataDir, name); vorhanden(alt) {
			return alt
		}
	}
	return neu
}

// AltNamenUebernehmen benennt bobine.db und lumen.db samt Hilfsdateien und
// Sicherungen in dataDir auf die neuen Namen um und gibt den Pfad der
// Datenbank zurück, mit der zu arbeiten ist. Nur aufrufen, solange die
// Datenbank nicht offen ist (beim Start, vor Open). meldung bekommt jeden
// Schritt für das Protokoll; nil = still.
func AltNamenUebernehmen(dataDir string, meldung func(string)) (string, error) {
	if meldung == nil {
		meldung = func(string) {}
	}
	neu := filepath.Join(dataDir, DateiName)
	for _, name := range AltDateiNamen {
		sicherungenUebernehmen(filepath.Join(dataDir, "sicherungen"), altPraefix(name), meldung)
	}
	for _, name := range AltDateiNamen {
		if pfad := vonAltemNamen(dataDir, name, meldung); pfad != neu {
			// Das Umbenennen klappte nicht: mit der alten Datei weiter.
			return pfad, nil
		}
	}
	return neu, nil
}

// vonAltemNamen übernimmt die Datenbank unter dem alten Namen altName
// (bobine.db oder lumen.db) und gibt den Pfad zurück, mit dem zu arbeiten
// ist — bobcine.db, oder die alte Datei, wenn das Umbenennen scheiterte.
func vonAltemNamen(dataDir, altName string, meldung func(string)) string {
	neu := filepath.Join(dataDir, DateiName)
	alt := filepath.Join(dataDir, altName)
	ablage := neu + ".vor-" + altPraefix(altName)

	if vorhanden(neu) && vorhanden(alt) {
		// Beide da: Meist war jemand nach dem Update kurz zurück auf einer
		// älteren Fassung (die wieder bobine.db oder lumen.db anlegte oder
		// eine Sicherung unter diesem Namen einspielte) und kommt jetzt
		// wieder. Dann ist die alte Datei der neuere Stand. Die ältere
		// bobcine.db wird nicht gelöscht, sondern als bobcine.db.vor-bobine
		// (bzw. .vor-lumen) beiseitegelegt.
		if !neuerAls(alt, neu) {
			meldung(fmt.Sprintf("%s und %s liegen beide im Datenordner — Bobcine nimmt das neuere %s, %s bleibt unberührt", DateiName, altName, DateiName, altName))
			begleiterNachziehen(alt, neu, eigeneBegleiter, meldung)
			return neu
		}
		if err := beiseite(neu, ablage); err != nil {
			meldung(fmt.Sprintf("%s ist neuer als %s, aber %s liess sich nicht beiseitelegen (%v) — Bobcine nimmt %s", altName, DateiName, DateiName, err, altName))
			return alt
		}
		meldung(fmt.Sprintf("%s ist neuer als %s — die ältere %s liegt jetzt als %s daneben", altName, DateiName, DateiName, filepath.Base(ablage)))
	}

	switch {
	case vorhanden(neu):
		begleiterNachziehen(alt, neu, eigeneBegleiter, meldung)
		return neu
	case !vorhanden(alt):
		begleiterNachziehen(alt, neu, eigeneBegleiter, meldung)
		return neu
	}

	// Nur die alte Datei: übernehmen. Erst alles aus dem Write-Ahead-Log in die
	// Datei, damit -wal und -shm danach leer oder weg sind.
	if err := abschliessen(alt); err != nil {
		meldung(fmt.Sprintf("%s liess sich vor dem Umbenennen nicht abschliessen (%v) — Bobcine arbeitet mit %s weiter", altName, err, altName))
		return alt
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
			meldung(fmt.Sprintf("%s liess sich nicht umbenennen (%v) — Bobcine arbeitet mit %s weiter", filepath.Base(alt+e), err, altName))
			return alt
		}
		verschoben = append(verschoben, e)
	}
	// Ein verwaistes bobcine.db-wal ohne passendes altes -wal darf nicht
	// an die übernommene Datei geraten.
	for _, e := range sqliteBegleiter {
		if !enthaelt(verschoben, e) && vorhanden(neu+e) {
			_ = os.Remove(neu + e)
		}
	}
	if err := os.Rename(alt, neu); err != nil {
		zurueck()
		meldung(fmt.Sprintf("%s liess sich nicht in %s umbenennen (%v) — Bobcine arbeitet mit %s weiter", altName, DateiName, err, altName))
		return alt
	}
	meldung(fmt.Sprintf("Datenbank übernommen: %s heisst jetzt %s", altName, DateiName))
	return neu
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

// sicherungenUebernehmen benennt sicherungen/<praefix>-N.db (bobine-N.db,
// lumen-N.db) in bobcine-N.db um, wo es die neue noch nicht gibt. Gibt es
// sie schon, fliegt die alte weg: Mehr als die Generationen, die Bobcine
// hält, soll nicht herumliegen — und eine Sicherung, die Bobcine nicht
// kennt, erreicht auch das Bereinigen beim Zurücksetzen einer PIN nicht
// (DATENSCHUTZ.md). Reste eines abgebrochenen Sicherns (<praefix>-neu.db)
// fliegen ebenfalls weg.
func sicherungenUebernehmen(ordner, praefix string, meldung func(string)) {
	if !vorhanden(ordner) {
		return
	}
	n := 0
	for i := 1; i <= 10; i++ {
		alt := filepath.Join(ordner, fmt.Sprintf("%s-%d.db", praefix, i))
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
	_ = os.Remove(filepath.Join(ordner, praefix+"-neu.db"))
	if n > 0 {
		meldung(fmt.Sprintf("%d Sicherungen übernommen (%s-N.db heisst jetzt bobcine-N.db)", n, praefix))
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
