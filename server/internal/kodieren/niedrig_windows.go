// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build windows

package kodieren

import (
	"os/exec"
	"syscall"
)

const (
	// belowNormalPriorityClass: „niedriger als normal" — Spiele, Browser
	// und alles, was der Mensch am PC gerade tut, gewinnen immer.
	belowNormalPriorityClass = 0x00004000
	// createNoWindow: kein schwarzes Konsolenfenster, wenn der Helfer
	// selbst ohne Konsole läuft (als Kind der Windows-App).
	createNoWindow = 0x08000000
)

// vorbereiten setzt die Startangaben, bevor ein Befehl startet: nie ein
// Fenster; beim Kodieren dazu die niedrigere Priorität. Unter Windows
// geht das nur beim Start (CreationFlags), nicht nachträglich.
func vorbereiten(cmd *exec.Cmd, niedrig bool) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
	if niedrig {
		cmd.SysProcAttr.CreationFlags |= belowNormalPriorityClass
	}
}

// senken: unter Windows schon beim Start erledigt (vorbereiten).
func senken(int) {}
