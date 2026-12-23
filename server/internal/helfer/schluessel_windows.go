// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build windows

package helfer

// Der Schlüssel des Helfers unter Windows: mit DPAPI (CryptProtectData)
// an das Windows-Konto gebunden. Wer helfer.json kopiert (Sicherung,
// anderes Konto, anderer PC), kann damit nichts anfangen. Direkt über
// crypt32.dll, ohne golang.org/x/sys (liegt nicht im vendor-Ordner).

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
)

// dataBlob: DATA_BLOB aus wincrypt.h.
type dataBlob struct {
	cbData uint32
	pbData *byte
}

func blobVon(b []byte) *dataBlob {
	if len(b) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{cbData: uint32(len(b)), pbData: &b[0]}
}

func (b *dataBlob) bytes() []byte {
	if b.pbData == nil || b.cbData == 0 {
		return nil
	}
	return append([]byte(nil), unsafe.Slice(b.pbData, b.cbData)...)
}

// cryptprotectUIForbidden: nie ein Fenster zeigen (der Helfer läuft ohne).
const cryptprotectUIForbidden = 0x1

// schluesselEntropie: ein fester Zusatz, damit andere Programme desselben
// Kontos den Wert nicht beiläufig mit CryptUnprotectData lesen.
var schluesselEntropie = []byte("bobcine-helfer-schluessel")

const schutzMoeglich = true

func schuetzen(klar []byte) ([]byte, error) {
	if err := procCryptProtectData.Find(); err != nil {
		return nil, err
	}
	var aus dataBlob
	r, _, err := procCryptProtectData.Call(uintptr(unsafe.Pointer(blobVon(klar))), 0,
		uintptr(unsafe.Pointer(blobVon(schluesselEntropie))), 0, 0, cryptprotectUIForbidden,
		uintptr(unsafe.Pointer(&aus)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(aus.pbData)))
	return aus.bytes(), nil
}

func auspacken(geschuetzt []byte) ([]byte, error) {
	if len(geschuetzt) == 0 {
		return nil, errors.New("leer")
	}
	if err := procCryptUnprotectData.Find(); err != nil {
		return nil, err
	}
	var aus dataBlob
	r, _, err := procCryptUnprotectData.Call(uintptr(unsafe.Pointer(blobVon(geschuetzt))), 0,
		uintptr(unsafe.Pointer(blobVon(schluesselEntropie))), 0, 0, cryptprotectUIForbidden,
		uintptr(unsafe.Pointer(&aus)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(aus.pbData)))
	return aus.bytes(), nil
}
