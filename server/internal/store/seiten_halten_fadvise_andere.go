// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

//go:build linux && !amd64 && !arm64

package store

import "os"

// zufaelligLesen: Auf 32-Bit-Linux hat fadvise eine andere Aufrufform;
// dort bleibt es beim Vorgabeverhalten.
func zufaelligLesen(*os.File) {}
