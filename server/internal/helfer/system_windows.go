// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build windows

package helfer

// Was der Helfer unter Windows vom System wissen will: Sitzt jemand am
// PC? Läuft ein Spiel oder eine Präsentation im Vollbild? Wie viel Platz
// ist frei? Direkt über die Windows-Bibliotheken (ohne cgo und ohne
// golang.org/x/sys, das nicht im vendor-Ordner liegt).

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procGetLastInputInfo             = user32.NewProc("GetLastInputInfo")
	procGetTickCount                 = kernel32.NewProc("GetTickCount")
	procGetDiskFreeSpaceExW          = kernel32.NewProc("GetDiskFreeSpaceExW")
	procSHQueryUserNotificationState = shell32.NewProc("SHQueryUserNotificationState")
)

// benutztSeit: Eingaben (Maus, Tastatur, Controller über Eingabegeräte)
// innerhalb dieser Zeit gelten als „jemand sitzt davor".
const benutztSeit = 5 * time.Minute

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

// benutzt: gab es in den letzten fünf Minuten eine Eingabe?
func benutzt() bool {
	if procGetLastInputInfo.Find() != nil || procGetTickCount.Find() != nil {
		return false
	}
	li := lastInputInfo{cbSize: uint32(unsafe.Sizeof(lastInputInfo{}))}
	r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&li)))
	if r == 0 {
		return false
	}
	jetzt, _, _ := procGetTickCount.Call()
	// Beide Werte laufen nach 49,7 Tagen über; die Differenz als uint32
	// stimmt trotzdem.
	ruhe := time.Duration(uint32(jetzt)-li.dwTime) * time.Millisecond
	return ruhe < benutztSeit
}

// Werte von QUERY_USER_NOTIFICATION_STATE.
const (
	qunsBusy                 = 2 // eine Anwendung im Vollbild (kein D3D)
	qunsRunningD3DFullScreen = 3 // Spiel im exklusiven Vollbild
	qunsPresentationMode     = 4 // Präsentationsmodus
)

// vollbild: läuft ein Spiel, ein Film oder eine Präsentation im Vollbild?
func vollbild() bool {
	if procSHQueryUserNotificationState.Find() != nil {
		return false
	}
	var zustand uint32
	r, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&zustand)))
	if r != 0 { // HRESULT ungleich S_OK
		return false
	}
	switch zustand {
	case qunsBusy, qunsRunningD3DFullScreen, qunsPresentationMode:
		return true
	}
	return false
}

// freierPlatz im Ordner in Bytes, -1 = unbekannt.
func freierPlatz(ordner string) int64 {
	p, err := syscall.UTF16PtrFromString(ordner)
	if err != nil || procGetDiskFreeSpaceExW.Find() != nil {
		return -1
	}
	var frei, gesamt, freiGesamt uint64
	r, _, _ := procGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&frei)), uintptr(unsafe.Pointer(&gesamt)), uintptr(unsafe.Pointer(&freiGesamt)))
	if r == 0 {
		return -1
	}
	return int64(frei)
}
