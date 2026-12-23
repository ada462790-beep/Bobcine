// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"crypto/sha256"
	"net/http/httptest"
	"testing"
)

// Ein Gerät, das /me/media-key in einer Schleife abfragt, hält trotzdem
// nur medienJeGeraet Schlüssel — der zuletzt ausgegebene gilt, andere
// Geräte verlieren nichts.
func TestMedienSchluesselJeGeraetBegrenzt(t *testing.T) {
	m := &medienSchluessel{nach: map[string]*medienEintrag{}}
	fremd := sha256.Sum256([]byte("anderes-geraet"))
	fremdKey, _ := m.ausgeben(fremd)
	eigen := sha256.Sum256([]byte("dieses-geraet"))
	var letzter string
	for range 10 * medienJeGeraet {
		letzter, _ = m.ausgeben(eigen)
	}
	n := 0
	for _, e := range m.nach {
		if e.tokenHash == eigen {
			n++
		}
	}
	if n > medienJeGeraet {
		t.Fatalf("%d Schlüssel für ein Gerät, erlaubt sind %d", n, medienJeGeraet)
	}
	r := httptest.NewRequest("GET", "/api/v1/stream/x", nil)
	if _, ok := m.pruefen(letzter, r); !ok {
		t.Fatal("der zuletzt ausgegebene Schlüssel gilt nicht")
	}
	if _, ok := m.pruefen(fremdKey, r); !ok {
		t.Fatal("der Schlüssel eines anderen Geräts ging verloren")
	}
}
