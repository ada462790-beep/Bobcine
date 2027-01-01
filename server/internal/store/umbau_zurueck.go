// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// SchemaStandVon liest den Stand einer Datenbankdatei, ohne sie anzufassen; 0,
// wenn es sie nicht gibt oder sie sich nicht lesen lässt.
func SchemaStandVon(pfad string) int {
	if _, err := os.Stat(pfad); err != nil {
		return 0
	}
	db, err := sql.Open(treiberName, "file:"+pfad+"?mode=ro&_busy_timeout=5000")
	if err != nil {
		return 0
	}
	defer db.Close()
	var stand int
	_ = db.QueryRow(`PRAGMA user_version`).Scan(&stand)
	return stand
}

// UmbauZuruecknehmen: Gibt eine neue Fassung beim ersten Start auf, kommt die
// vorige zurück (cmd/bobcine). Hat die neue die Datenbank da schon umgebaut,
// öffnet die vorige sie nicht mehr — beide stünden still. Darum legt es den
// Stand von vor dem Umbau (.vor-umbau) zum Wiederherstellen bereit; die vorige
// Fassung nimmt ihn beim Öffnen (wiederherstellenWennBereit). Verloren geht
// nichts: Der Server war noch gar nicht erreichbar. vorher ist der Stand vor
// diesem Start.
func UmbauZuruecknehmen(pfad string, vorher int) error {
	if SchemaStandVon(pfad) <= vorher {
		return nil
	}
	quelle := pfad + ".vor-umbau"
	if vorher == 0 || SchemaStandVon(quelle) != vorher {
		return errors.New("die datenbank ist schon umgebaut, und der stand davor fehlt")
	}
	if err := pruefeSicherung(quelle); err != nil {
		return fmt.Errorf("stand vor dem umbau: %w", err)
	}
	ziel := pfad + ".wiederherstellen"
	if err := dateiKopieren(quelle, ziel+".neu"); err != nil {
		_ = os.Remove(ziel + ".neu")
		return err
	}
	return os.Rename(ziel+".neu", ziel)
}
