// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

package leise

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func zugriffszeit(t *testing.T, pfad string) time.Time {
	t.Helper()
	var st syscall.Stat_t
	if err := syscall.Stat(pfad, &st); err != nil {
		t.Fatal(err)
	}
	return time.Unix(st.Atim.Sec, st.Atim.Nsec)
}

// Eine Zugriffszeit vor der Änderungszeit setzt auch relatime beim
// nächsten Lesen neu — mit O_NOATIME bleibt sie.
func TestOeffnenLaesstZugriffszeit(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "film.mkv")
	if err := os.WriteFile(pfad, []byte("inhalt"), 0o644); err != nil {
		t.Fatal(err)
	}
	alt := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(pfad, alt, time.Now()); err != nil {
		t.Fatal(err)
	}
	f, err := Oeffnen(pfad)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(f)
	f.Close()
	if got := zugriffszeit(t, pfad); !got.Equal(alt) {
		t.Fatalf("Zugriffszeit verändert: %v statt %v", got, alt)
	}
}
