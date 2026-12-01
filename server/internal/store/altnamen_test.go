// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// altAnlegen legt eine Datenbank unter dem alten Namen an, wie sie eine
// Lumen-Fassung hinterlassen hat — mit einem Profil, das nur im
// Write-Ahead-Log steht (der Server wurde hart beendet, bevor SQLite es in
// die Datei schrieb).
func altAnlegen(t *testing.T, dir string) {
	t.Helper()
	altAnlegenAls(t, dir, AltDateiName)
}

// altAnlegenAls: dasselbe unter einem bestimmten alten Namen (bobine.db
// oder lumen.db).
func altAnlegenAls(t *testing.T, dir, name string) {
	t.Helper()
	st, err := Open(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := st.SetSetting(ctx, "server.name", "Altes NAS"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Eine zweite Verbindung, die ohne Checkpoint „abstürzt": Die Zeile
	// steht dann nur in lumen.db-wal.
	db, err := sql.Open(treiberName, filepath.Join(dir, name)+"?_journal_mode=WAL")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA wal_autocheckpoint=0`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE setting SET value='Nur im WAL' WHERE key='server.name'`); err != nil {
		t.Fatal(err)
	}
	// Die WAL-Datei vor dem Schliessen beiseitelegen und danach
	// zurückholen — so, als wäre der Prozess nie sauber zu Ende gekommen.
	// Die Datei selbst ebenso: Beim Schliessen schriebe SQLite das WAL
	// hinein, und dann stünde die Zeile nicht mehr nur im WAL.
	wal, err := os.ReadFile(filepath.Join(dir, name+"-wal"))
	if err != nil {
		t.Fatal(err)
	}
	haupt, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(haupt), "Nur im WAL") {
		t.Fatal("die Zeile steht schon in der Datei — der Test prüft so nichts")
	}
	db.Close()
	if err := os.WriteFile(filepath.Join(dir, name), haupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+"-wal"), wal, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dir, name+"-shm"))
}

func TestAltNamenUebernehmen(t *testing.T) {
	dir := t.TempDir()
	altAnlegen(t, dir)
	sich := filepath.Join(dir, "sicherungen")
	if err := os.MkdirAll(sich, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"lumen-1.db", "lumen-2.db", "lumen-neu.db"} {
		if err := os.WriteFile(filepath.Join(sich, n), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, AltDateiName+".vor-umbau"), []byte("vorher"), 0o600); err != nil {
		t.Fatal(err)
	}

	var meldungen []string
	pfad, err := AltNamenUebernehmen(dir, func(m string) { meldungen = append(meldungen, m) })
	if err != nil {
		t.Fatal(err)
	}
	if pfad != filepath.Join(dir, DateiName) {
		t.Fatalf("Pfad %s, erwartet bobcine.db", pfad)
	}
	for _, weg := range []string{AltDateiName, AltDateiName + "-wal", AltDateiName + "-shm", AltDateiName + ".vor-umbau",
		"sicherungen/lumen-1.db", "sicherungen/lumen-2.db", "sicherungen/lumen-neu.db"} {
		if vorhanden(filepath.Join(dir, weg)) {
			t.Errorf("%s liegt noch da", weg)
		}
	}
	for _, da := range []string{DateiName + ".vor-umbau", "sicherungen/bobcine-1.db", "sicherungen/bobcine-2.db"} {
		if !vorhanden(filepath.Join(dir, da)) {
			t.Errorf("%s fehlt", da)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(sich, "bobcine-2.db")); string(b) != "lumen-2.db" {
		t.Errorf("Sicherung 2 vertauscht: %q", b)
	}

	// Auch die Zeile, die nur im WAL stand, ist in bobcine.db angekommen.
	st, err := Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if v := st.Setting(context.Background(), "server.name", ""); v != "Nur im WAL" {
		t.Fatalf("server.name = %q — der Inhalt des WAL ging verloren", v)
	}
	if len(meldungen) == 0 || !strings.Contains(strings.Join(meldungen, "\n"), "bobcine.db") {
		t.Errorf("keine Meldung fürs Protokoll: %v", meldungen)
	}

	// Ein zweiter Start ändert nichts mehr.
	pfad2, err := AltNamenUebernehmen(dir, nil)
	if err != nil || pfad2 != pfad {
		t.Fatalf("zweiter Start: %s %v", pfad2, err)
	}
}

func TestAltNamenNeuHatVorrang(t *testing.T) {
	dir := t.TempDir()
	altAnlegen(t, dir)
	st, err := Open(filepath.Join(dir, DateiName))
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	// lumen.db ist älter als bobcine.db.
	alt := time.Now().Add(-time.Hour)
	for _, e := range []string{"", "-wal", "-shm"} {
		_ = os.Chtimes(filepath.Join(dir, AltDateiName+e), alt, alt)
	}
	pfad, err := AltNamenUebernehmen(dir, nil)
	if err != nil || pfad != filepath.Join(dir, DateiName) {
		t.Fatalf("%s %v", pfad, err)
	}
	if !vorhanden(filepath.Join(dir, AltDateiName)) {
		t.Fatal("lumen.db wurde angefasst, obwohl bobcine.db schon da ist")
	}
}

func TestAltNamenNachzuegler(t *testing.T) {
	// Nach dem Update legt jemand nach einer älteren Anleitung eine
	// Sicherung als lumen.db.wiederherstellen hin.
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, DateiName))
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	if err := os.WriteFile(filepath.Join(dir, AltDateiName+".wiederherstellen"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AltNamenUebernehmen(dir, nil); err != nil {
		t.Fatal(err)
	}
	if !vorhanden(filepath.Join(dir, DateiName+".wiederherstellen")) {
		t.Fatal("lumen.db.wiederherstellen wurde nicht übernommen")
	}
}

func TestAltNamenNichtsDa(t *testing.T) {
	dir := t.TempDir()
	pfad, err := AltNamenUebernehmen(dir, nil)
	if err != nil || pfad != filepath.Join(dir, DateiName) {
		t.Fatalf("%s %v", pfad, err)
	}
}

func TestAltNamenSchreibgeschuetzt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("als root greift der Schreibschutz nicht")
	}
	dir := t.TempDir()
	altAnlegen(t, dir)
	// Erst abschliessen lassen (braucht Schreibrecht für -wal), dann den
	// Ordner sperren: Das Umbenennen scheitert, Bobcine nimmt lumen.db.
	if err := abschliessen(filepath.Join(dir, AltDateiName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	pfad, err := AltNamenUebernehmen(dir, nil)
	if err != nil || pfad != filepath.Join(dir, AltDateiName) {
		t.Fatalf("%s %v", pfad, err)
	}
}

func TestPfadOhneUmbenennen(t *testing.T) {
	dir := t.TempDir()
	if Pfad(dir) != filepath.Join(dir, DateiName) {
		t.Fatal("leer: bobcine.db erwartet")
	}
	if err := os.WriteFile(filepath.Join(dir, AltDateiName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if Pfad(dir) != filepath.Join(dir, AltDateiName) {
		t.Fatal("nur lumen.db: lumen.db erwartet")
	}
	if !vorhanden(filepath.Join(dir, AltDateiName)) {
		t.Fatal("Pfad hat umbenannt")
	}
}

// Nach dem Update kurz zurück auf Lumen, dann wieder Bobcine: lumen.db ist
// der neuere Stand und wird genommen; die ältere bobcine.db liegt daneben.
func TestAltNamenZurueckUndWieder(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, DateiName))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting(context.Background(), "server.name", "Bobcine-Stand")
	st.Close()
	vorher := time.Now().Add(-time.Hour)
	for _, e := range []string{"", "-wal", "-shm"} {
		_ = os.Chtimes(filepath.Join(dir, DateiName+e), vorher, vorher)
	}
	st, err = Open(filepath.Join(dir, AltDateiName))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting(context.Background(), "server.name", "Lumen-Stand")
	st.Close()

	pfad, err := AltNamenUebernehmen(dir, nil)
	if err != nil || pfad != filepath.Join(dir, DateiName) {
		t.Fatalf("%s %v", pfad, err)
	}
	if vorhanden(filepath.Join(dir, AltDateiName)) || !vorhanden(filepath.Join(dir, DateiName+".vor-lumen")) {
		t.Fatal("lumen.db nicht übernommen oder bobcine.db nicht beiseitegelegt")
	}
	st, err = Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if v := st.Setting(context.Background(), "server.name", ""); v != "Lumen-Stand" {
		t.Fatalf("server.name = %q", v)
	}
}

// Liegen alte und neue Sicherungen nebeneinander, bleibt nur die neue.
func TestAltNamenDoppelteSicherung(t *testing.T) {
	dir := t.TempDir()
	sich := filepath.Join(dir, "sicherungen")
	_ = os.MkdirAll(sich, 0o700)
	_ = os.WriteFile(filepath.Join(sich, "lumen-1.db"), []byte("alt"), 0o600)
	_ = os.WriteFile(filepath.Join(sich, "bobcine-1.db"), []byte("neu"), 0o600)
	if _, err := AltNamenUebernehmen(dir, nil); err != nil {
		t.Fatal(err)
	}
	if vorhanden(filepath.Join(sich, "lumen-1.db")) {
		t.Fatal("die alte Sicherung liegt noch da")
	}
	if b, _ := os.ReadFile(filepath.Join(sich, "bobcine-1.db")); string(b) != "neu" {
		t.Fatal("die neue Sicherung wurde überschrieben")
	}
}

// Von Bobine (bobine.db) auf Bobcine: dasselbe wie von Lumen, samt WAL,
// Begleitern und Sicherungen.
func TestAltNamenVonBobine(t *testing.T) {
	dir := t.TempDir()
	altAnlegenAls(t, dir, VorigerDateiName)
	sich := filepath.Join(dir, "sicherungen")
	_ = os.MkdirAll(sich, 0o700)
	for _, n := range []string{"bobine-1.db", "bobine-2.db", "bobine-neu.db"} {
		_ = os.WriteFile(filepath.Join(sich, n), []byte(n), 0o600)
	}
	_ = os.WriteFile(filepath.Join(dir, VorigerDateiName+".vor-umbau"), []byte("vorher"), 0o600)

	pfad, err := AltNamenUebernehmen(dir, nil)
	if err != nil || pfad != filepath.Join(dir, DateiName) {
		t.Fatalf("%s %v", pfad, err)
	}
	for _, weg := range []string{VorigerDateiName, VorigerDateiName + "-wal", VorigerDateiName + ".vor-umbau",
		"sicherungen/bobine-1.db", "sicherungen/bobine-neu.db"} {
		if vorhanden(filepath.Join(dir, weg)) {
			t.Errorf("%s liegt noch da", weg)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(sich, "bobcine-2.db")); string(b) != "bobine-2.db" {
		t.Errorf("Sicherung 2: %q", b)
	}
	if !vorhanden(filepath.Join(dir, DateiName+".vor-umbau")) {
		t.Error(".vor-umbau nicht übernommen")
	}
	st, err := Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if v := st.Setting(context.Background(), "server.name", ""); v != "Nur im WAL" {
		t.Fatalf("server.name = %q — der Inhalt des WAL ging verloren", v)
	}
}

// bobine.db und eine ältere lumen.db (die Bobine damals liegen liess):
// bobine.db wird übernommen, lumen.db nicht angefasst.
func TestAltNamenBobineVorLumen(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, AltDateiName))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting(context.Background(), "server.name", "Lumen-Stand")
	st.Close()
	vorher := time.Now().Add(-time.Hour)
	for _, e := range []string{"", "-wal", "-shm"} {
		_ = os.Chtimes(filepath.Join(dir, AltDateiName+e), vorher, vorher)
	}
	st, err = Open(filepath.Join(dir, VorigerDateiName))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting(context.Background(), "server.name", "Bobine-Stand")
	st.Close()

	pfad, err := AltNamenUebernehmen(dir, nil)
	if err != nil || pfad != filepath.Join(dir, DateiName) {
		t.Fatalf("%s %v", pfad, err)
	}
	if vorhanden(filepath.Join(dir, VorigerDateiName)) || !vorhanden(filepath.Join(dir, AltDateiName)) {
		t.Fatal("bobine.db nicht übernommen oder lumen.db angefasst")
	}
	st, err = Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if v := st.Setting(context.Background(), "server.name", ""); v != "Bobine-Stand" {
		t.Fatalf("server.name = %q", v)
	}
}

// Kurz zurück auf Bobine, dann wieder Bobcine: bobine.db ist neuer und wird
// genommen, die ältere bobcine.db liegt als bobcine.db.vor-bobine daneben.
func TestAltNamenZurueckAufBobine(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, DateiName))
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	vorher := time.Now().Add(-time.Hour)
	for _, e := range []string{"", "-wal", "-shm"} {
		_ = os.Chtimes(filepath.Join(dir, DateiName+e), vorher, vorher)
	}
	st, err = Open(filepath.Join(dir, VorigerDateiName))
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err := AltNamenUebernehmen(dir, nil); err != nil {
		t.Fatal(err)
	}
	if vorhanden(filepath.Join(dir, VorigerDateiName)) || !vorhanden(filepath.Join(dir, DateiName+".vor-bobine")) {
		t.Fatal("bobine.db nicht übernommen oder bobcine.db nicht beiseitegelegt")
	}
}

func TestPfadMitBobine(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, AltDateiName), nil, 0o600)
	_ = os.WriteFile(filepath.Join(dir, VorigerDateiName), nil, 0o600)
	if Pfad(dir) != filepath.Join(dir, VorigerDateiName) {
		t.Fatal("bobine.db geht vor lumen.db")
	}
}
