// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build !linux

package api

// schnittstellenArten: ausserhalb von Linux unbekannt (Container laufen
// dort ohnehin in einer Linux-VM).
func schnittstellenArten() map[string]string { return nil }
