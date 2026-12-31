// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package stream

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Das Verzeichnis der Schlüsselbilder liest Bobcine selbst aus der MKV —
// aus einer Datei, die irgendwoher kommt. Kein Inhalt darf abstürzen,
// ewig dauern oder Grenzen liefern, mit denen kein Segment entsteht.
func FuzzMKVSchluesselbilder(f *testing.F) {
	pfad := filepath.Join(f.TempDir(), "saat.mkv")
	if exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=32x32:rate=5:duration=4",
		"-c:v", "libx264", "-g", "5", "-pix_fmt", "yuv420p", pfad).Run() == nil {
		if roh, err := os.ReadFile(pfad); err == nil {
			f.Add(roh)
		}
	}
	f.Add([]byte("\x1a\x45\xdf\xa3\x80\x18\x53\x80\x67\x01\xff\xff\xff\xff\xff\xff\xff\x1c\x53\xbb\x6b\x88\xbb\x86\xb3\x84\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, roh []byte) {
		datei := filepath.Join(t.TempDir(), "f.mkv")
		if err := os.WriteFile(datei, roh, 0o600); err != nil {
			t.Fatal(err)
		}
		los := time.Now()
		_, _ = MKVSchluesselbilder(datei)
		g := KopierGrenzen(datei, 7_200_000, 0)
		for i, x := range g {
			if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 || (i > 0 && x <= g[i-1]) {
				t.Fatalf("Grenze %d: %v nach %v", i, x, g[max(0, i-1)])
			}
		}
		if len(g) > 7200 {
			t.Fatalf("%d Grenzen für zwei Stunden", len(g))
		}
		if d := time.Since(los); d > 5*time.Second {
			t.Fatalf("dauerte %v", d)
		}
	})
}

func FuzzEingang(f *testing.F) {
	f.Add([]byte("muell\x00\x00\x01\xba\x44"))
	f.Add([]byte("RIFF....AVI LIST"))
	f.Fuzz(func(t *testing.T, roh []byte) {
		_ = bekannterKopf(roh)
		if n, _ := kopfFinden(roh); n > len(roh) {
			t.Fatalf("Kopf bei %d von %d Bytes", n, len(roh))
		}
	})
}
