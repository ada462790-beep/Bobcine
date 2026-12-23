// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !windows

package helfer

import "errors"

// Ausserhalb von Windows gibt es kein DPAPI: Der Schlüssel steht wie
// bisher in helfer.json, die nur der Benutzer lesen darf (0600).
const schutzMoeglich = false

var errOhneSchutz = errors.New("ohne DPAPI")

func schuetzen([]byte) ([]byte, error) { return nil, errOhneSchutz }

func auspacken([]byte) ([]byte, error) { return nil, errOhneSchutz }
