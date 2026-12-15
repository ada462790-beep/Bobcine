// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !windows

package main

import (
	"context"
	"errors"
)

// Auf anderen Systemen startet die App keinen Helfer (sie läuft dort gar
// nicht, siehe haupt_anders.go) — das Paket lässt sich aber testen.
type anderesHelferSystem struct{}

func helferSystemNeu() helferSystem { return anderesHelferSystem{} }

var errNurWindows = errors.New("nur unter Windows")

func (anderesHelferSystem) Starten(string, []string, string) (helferProzess, error) {
	return nil, errNurWindows
}
func (anderesHelferSystem) Ausfuehren(context.Context, string, []string) (string, error) {
	return "", errNurWindows
}
func (anderesHelferSystem) AutostartLesen() bool       { return false }
func (anderesHelferSystem) AutostartSetzen(bool) error { return errNurWindows }
