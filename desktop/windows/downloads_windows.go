// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"errors"
	"log"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// freierPlatz: so viel darf dieser Benutzer auf dem Laufwerk noch belegen.
func freierPlatz(ordner string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(vorhandenerOrdner(ordner))
	if err != nil {
		return 0, err
	}
	var frei uint64
	if err := windows.GetDiskFreeSpaceEx(p, &frei, nil, nil); err != nil {
		return 0, err
	}
	return frei, nil
}

func plattVoll(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}

// ---------------------------------------------------------------- Ordnerauswahl
//
// IFileOpenDialog mit FOS_PICKFOLDERS — das gewohnte Fenster von Windows.

var (
	clsidFileOpenDialog = windows.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iidFileOpenDialog   = windows.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
)

// Methoden aus ShObjIdl_core.h: IUnknown (0–2), IModalWindow::Show (3),
// IFileDialog ab 4; IShellItem::GetDisplayName (5).
const (
	dialogShow       = 3
	dialogSetOptions = 9
	dialogGetOptions = 10
	dialogGetResult  = 20
	shellItemName    = 5
	fosPickFolders   = 0x20
	fosForceFS       = 0x40
	fosPathMustExist = 0x800
	sigdnFileSysPath = 0x80058000
	coinitApartment  = 0x2
	clsctxInProc     = 0x1
)

// ordnerDialog zeigt die Auswahl über dem Fenster. "" = abgebrochen.
func ordnerDialog(eltern uintptr, _ string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, coinitApartment); err != nil && !errors.Is(err, windows.Errno(sFalse)) {
		log.Printf("Ordnerauswahl: %v", err)
		return ""
	}
	defer windows.CoUninitialize()
	var p unsafe.Pointer
	if hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, clsctxInProc,
		uintptr(unsafe.Pointer(&iidFileOpenDialog)), uintptr(unsafe.Pointer(&p))); hr != 0 || p == nil {
		log.Printf("Ordnerauswahl: %#x", hr)
		return ""
	}
	dialog := com(p)
	defer comLos(dialog)
	var opt uint32
	comAufruf(dialog, dialogGetOptions, uintptr(unsafe.Pointer(&opt)))
	comAufruf(dialog, dialogSetOptions, uintptr(opt|fosPickFolders|fosForceFS|fosPathMustExist))
	if hr := comAufruf(dialog, dialogShow, eltern); hr != 0 {
		return "" // abgebrochen
	}
	var e unsafe.Pointer
	if hr := comAufruf(dialog, dialogGetResult, uintptr(unsafe.Pointer(&e))); hr != 0 || e == nil {
		return ""
	}
	eintrag := com(e)
	defer comLos(eintrag)
	var t *uint16
	if hr := comAufruf(eintrag, shellItemName, sigdnFileSysPath, uintptr(unsafe.Pointer(&t))); hr != 0 || t == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(t))
	return windows.UTF16PtrToString(t)
}
