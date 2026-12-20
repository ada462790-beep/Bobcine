// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build linux && (amd64 || arm64)

package store

import (
	"bytes"
	"os"
	"syscall"
	"testing"
	"time"
)

// rauswerfen: die Datei aus dem Datei-Speicher des Systems werfen
// (POSIX_FADV_DONTNEED) — wie es die NAS tut, wenn sie Gigabytes von VOBs
// liest.
func rauswerfen(t *testing.T, pfad string) {
	t.Helper()
	f, err := os.Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_ = f.Sync()
	_, _, _ = syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, 4, 0, 0)
}

// Wurde die Datenbank verdrängt, liest die nächste Anfrage sie am Stück
// zurück und wartet darauf — auch ohne vorherige lange Ruhe. Früher kam
// das nur nach 30 Minuten ohne jede Anfrage; dazwischen las jede Seite
// verstreut von der Platte (10–20 s auf einer NAS).
func TestZugriffLaedtVerdraengteDatenbankZurueck(t *testing.T) {
	s := testStore(t)
	// Etwas Inhalt, damit die Datei mehr als ein paar Seiten hat.
	if _, err := s.DB().Exec(`CREATE TABLE ballast (x BLOB)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		if _, err := s.DB().Exec(`INSERT INTO ballast VALUES (?)`, bytes.Repeat([]byte{byte(i)}, 64<<10)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	rauswerfen(t, s.pfad)
	vorher, ok := imSpeicherAnteil(s.pfad)
	if !ok {
		t.Skip("Anteil im Speicher nicht feststellbar")
	}
	if vorher > 0.5 {
		t.Skipf("Dateisystem behält alles im Speicher (%.0f %%)", vorher*100)
	}
	if !s.verdraengt() {
		t.Fatalf("verdrängt nicht erkannt (%.0f %% im Speicher)", vorher*100)
	}

	// Eben erst eine Anfrage — keine lange Ruhe.
	letzterZugriff.Store(time.Now().Unix())
	letztePruefung.Store(0)
	letztesNachladen.Store(0)
	start := time.Now()
	s.Zugriff()
	if d := time.Since(start); d > wartenHoechstens+time.Second {
		t.Fatalf("Zugriff wartete %v", d)
	}
	if a, _ := imSpeicherAnteil(s.pfad); a < 0.9 {
		t.Fatalf("nach dem Zugriff nur %.0f %% im Speicher (vorher %.0f %%)", a*100, vorher*100)
	}

	// Liegt alles im Speicher, prüft Zugriff höchstens einmal je Minute
	// und lädt nichts.
	if s.verdraengt() {
		t.Fatal("nach dem Laden noch als verdrängt gemeldet")
	}
	rauswerfen(t, s.pfad)
	s.Zugriff() // innerhalb der Minute: keine neue Prüfung
	if a, _ := imSpeicherAnteil(s.pfad); a > 0.5 {
		t.Errorf("innerhalb einer Minute erneut geladen (%.0f %%)", a*100)
	}
}

// Läuft Hintergrundarbeit (die Platten drehen ohnehin), lädt das Halten
// eine verdrängte Datenbank gleich wieder — sonst nie von selbst.
func TestSeitenHaltenLaedtNurBeiWachenPlatten(t *testing.T) {
	s := testStore(t)
	if _, err := s.DB().Exec(`CREATE TABLE ballast (x BLOB)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err := s.DB().Exec(`INSERT INTO ballast VALUES (?)`, bytes.Repeat([]byte{byte(i)}, 64<<10)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	rauswerfen(t, s.pfad)
	if a, ok := imSpeicherAnteil(s.pfad); !ok || a > 0.5 {
		t.Skip("Anteil im Speicher nicht feststellbar oder alles im Speicher")
	}
	wach := false
	letztesNachladen.Store(0)
	s.PlattenWachVon(func() bool { return wach })
	halten := func() {
		s.haltenDurchgang(t.Context())
		for laedtGerade.Load() != nil || waermtGerade.Load() {
			time.Sleep(10 * time.Millisecond)
		}
	}
	halten()
	if a, _ := imSpeicherAnteil(s.pfad); a > 0.5 {
		t.Fatalf("Platten schlafen, trotzdem geladen (%.0f %%)", a*100)
	}
	wach = true
	halten()
	if a, _ := imSpeicherAnteil(s.pfad); a < 0.9 {
		t.Fatalf("Platten wach, trotzdem nicht geladen (%.0f %%)", a*100)
	}
}
