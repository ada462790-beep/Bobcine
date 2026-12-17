// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package stream

import (
	"bytes"
	"os/exec"
)

// Niedrig führt einen Hintergrund-Aufruf (ffprobe beim Scan, Standbilder,
// Vorschau-Clips, Teile zusammenfügen) mit der niedrigsten Rechen- und
// Platten-Priorität aus und gibt die Ausgabe zurück — wie
// cmd.CombinedOutput() bzw. cmd.Output().
//
// „Wiedergabe hat Vorrang". Auf einem NAS mit schwachem
// Prozessor soll ein Scan nie das Bild ruckeln lassen; das Umwandeln für
// die Wiedergabe läuft mit normaler Priorität und gewinnt damit immer.
func Niedrig(cmd *exec.Cmd, mitFehlerausgabe bool) ([]byte, error) {
	var out, fehl bytes.Buffer
	cmd.Stdout = &out
	if mitFehlerausgabe {
		cmd.Stderr = &out
	} else {
		cmd.Stderr = &fehl
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	prioritaetSenken(cmd.Process.Pid)
	schwerBeginn()
	err := cmd.Wait()
	schwerEnde()
	if err != nil && !mitFehlerausgabe {
		if ee, ok := err.(*exec.ExitError); ok {
			ee.Stderr = fehl.Bytes()
		}
	}
	return out.Bytes(), err
}

// NiedrigStarten startet einen Hintergrund-Aufruf wie Niedrig, liest aber
// nicht selbst: Wer die Ausgabe über cmd.StdoutPipe() Stück für Stück
// verarbeitet (der Ton für die Vorspann-Erkennung), muss sie nicht ganz im
// Speicher halten. Warten (cmd.Wait) ist Sache des Aufrufers.
func NiedrigStarten(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	prioritaetSenken(cmd.Process.Pid)
	schwerGestartet()
	return nil
}
