// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

package store

import (
	"os"
	"syscall"
	"unsafe"
)

const seitenHaltenMoeglich = true

// imSpeicher sagt je Speicherseite der Datei, ob sie im Datei-Speicher
// liegt. Die Datei wird dafür nur abgebildet, nie gelesen: mincore löst
// keinen Plattenzugriff aus.
func imSpeicher(f *os.File) (vec []byte, seite int64, ok bool) {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, 0, false
	}
	groesse := info.Size()
	if int64(int(groesse)) != groesse {
		return nil, 0, false
	}
	abbild, err := syscall.Mmap(int(f.Fd()), 0, int(groesse), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, 0, false
	}
	defer syscall.Munmap(abbild)
	seite = int64(os.Getpagesize())
	vec = make([]byte, (groesse+seite-1)/seite)
	_, _, e := syscall.Syscall(syscall.SYS_MINCORE,
		uintptr(unsafe.Pointer(&abbild[0])), uintptr(groesse), uintptr(unsafe.Pointer(&vec[0])))
	if e != 0 {
		return nil, 0, false
	}
	return vec, seite, true
}

// imSpeicherAnteil: welcher Anteil der Datei im Datei-Speicher liegt.
func imSpeicherAnteil(pfad string) (float64, bool) {
	f, err := os.Open(pfad)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	vec, _, ok := imSpeicher(f)
	if !ok || len(vec) == 0 {
		return 0, false
	}
	n := 0
	for _, b := range vec {
		if b&1 != 0 {
			n++
		}
	}
	return float64(n) / float64(len(vec)), true
}

// seitenBeruehren liest aus jeder Seite, die im Speicher liegt, ein Byte.
// Das zählt als Gebrauch: Sie wird nicht so bald verdrängt. Seiten, die
// nicht im Speicher liegen, bleiben unberührt — die Platte schläft weiter.
// POSIX_FADV_RANDOM: kein Vorauslesen auf Vorrat.
func seitenBeruehren(pfad string) (beruehrt int) {
	f, err := os.Open(pfad)
	if err != nil {
		return 0
	}
	defer f.Close()
	zufaelligLesen(f)
	vec, seite, ok := imSpeicher(f)
	if !ok {
		return 0
	}
	var b [1]byte
	for i, v := range vec {
		if v&1 == 0 {
			continue
		}
		if _, err := f.ReadAt(b[:], int64(i)*seite); err != nil {
			break // kürzer geworden
		}
		beruehrt++
	}
	return beruehrt
}
