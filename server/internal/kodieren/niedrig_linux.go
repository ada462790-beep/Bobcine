// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build linux

package kodieren

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

// vorbereiten: unter Linux gibt es nichts vor dem Start zu setzen.
func vorbereiten(*exec.Cmd, bool) {}

// senken: nice 19 und Platten-Klasse „idle" (wie ionice -c3), wie
// stream.Niedrig — auf dem NAS hat die Wiedergabe Vorrang, auf dem
// Helfer-PC der Mensch davor. Geht es nicht (fehlende Rechte), läuft
// ffmpeg eben normal weiter.
//
// Unter Linux gilt die Priorität je Faden. ffmpeg legt seine
// Arbeitsfäden erst an, wenn es die Datei geöffnet hat — die erben dann
// den Wert des Hauptfadens. Sicherheitshalber werden nach ein paar
// Sekunden alle Fäden noch einmal gesenkt.
func senken(pid int) {
	senkenFaden(pid)
	go func() {
		time.Sleep(3 * time.Second)
		eintraege, err := os.ReadDir("/proc/" + strconv.Itoa(pid) + "/task")
		if err != nil {
			return
		}
		for _, e := range eintraege {
			if tid, err := strconv.Atoi(e.Name()); err == nil {
				senkenFaden(tid)
			}
		}
	}()
}

func senkenFaden(id int) {
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, id, 19)
	const (
		ioprioWhoProcess = 1
		ioprioClassIdle  = 3
		ioprioClassShift = 13
	)
	_, _, _ = syscall.Syscall(syscall.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(id), ioprioClassIdle<<ioprioClassShift)
}
