// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !linux

package stream

// prioritaetSenken: ausser auf Linux (NAS, Docker) bleibt es, wie es ist.
func prioritaetSenken(int) {}
