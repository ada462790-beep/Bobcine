// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux && !amd64 && !arm64

package store

import "os"

// zufaelligLesen: Auf 32-Bit-Linux hat fadvise eine andere Aufrufform;
// dort bleibt es beim Vorgabeverhalten.
func zufaelligLesen(*os.File) {}
