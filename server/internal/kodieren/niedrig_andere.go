// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !linux && !windows

package kodieren

import "os/exec"

// vorbereiten und senken: auf anderen Systemen (macOS beim Entwickeln)
// bleibt die Priorität, wie sie ist.
func vorbereiten(*exec.Cmd, bool) {}

func senken(int) {}
