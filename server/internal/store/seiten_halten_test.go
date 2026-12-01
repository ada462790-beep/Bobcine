// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux && (amd64 || arm64)

package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Das Halten berührt nur, was im Speicher liegt — Verdrängtes liest es
// nie nach, damit schlafende Platten schlafen bleiben.
func TestSeitenHaltenLiestNieVonDerPlatte(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(pfad, bytes.Repeat([]byte("bobcine"), 400000), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_ = f.Sync()
	// POSIX_FADV_DONTNEED: aus dem Datei-Speicher werfen.
	_, _, _ = syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, 4, 0, 0)
	vorher, ok := imSpeicherAnteil(pfad)
	if !ok {
		t.Fatal("Anteil im Speicher nicht feststellbar")
	}
	if vorher > 0.1 {
		t.Skipf("Dateisystem behält alles im Speicher (%.0f %%)", vorher*100)
	}
	n := seitenBeruehren(pfad)
	nachher, _ := imSpeicherAnteil(pfad)
	if nachher > vorher+0.05 {
		t.Fatalf("Halten hat nachgelesen: vorher %.0f %%, nachher %.0f %% (%d berührt)", vorher*100, nachher*100, n)
	}
	// Vorladen holt die Datei dagegen ganz in den Speicher.
	dateiVorladen(context.Background(), pfad)
	if a, _ := imSpeicherAnteil(pfad); a < 0.9 {
		t.Fatalf("nach dem Vorladen nur %.0f %% im Speicher", a*100)
	}
	if n := seitenBeruehren(pfad); n == 0 {
		t.Fatal("nichts berührt, obwohl alles im Speicher liegt")
	}
}
