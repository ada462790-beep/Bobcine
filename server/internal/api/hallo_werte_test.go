// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// An /hello entscheiden die Apps, ob der Server da ist. Ist die Datenbank
// gerade voll beschäftigt (auf einem kleinen NAS dauert das Sekunden), darf
// es nicht mitwarten: Sonst halten alle den Server für ausgeschaltet.
func TestHelloWartetNichtAufDieDatenbank(t *testing.T) {
	h := newHarness(t)
	ctx, alles := context.Background(), h.api.Handler()
	if err := h.st.SetSetting(ctx, "server.name", "Kino"); err != nil {
		t.Fatal(err)
	}
	fragen := func() (string, time.Duration) {
		r := httptest.NewRequest("GET", "/api/v1/hello", nil)
		r.RemoteAddr = "192.168.1.20:5000"
		w, beginn := httptest.NewRecorder(), time.Now()
		alles.ServeHTTP(w, r)
		return w.Body.String(), time.Since(beginn)
	}
	if a, _ := fragen(); !strings.Contains(a, `"name":"Kino"`) {
		t.Fatalf("zuerst: %s", a)
	}
	// Jede Verbindung zur Datenbank ist belegt.
	var belegt []*sql.Conn
	for range h.st.DB().Stats().MaxOpenConnections {
		c, err := h.st.DB().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		belegt = append(belegt, c)
	}
	frei := time.AfterFunc(5*time.Second, func() {
		for _, c := range belegt {
			_ = c.Close()
		}
	})
	a, dauer := fragen()
	if dauer > time.Second {
		t.Errorf("/hello brauchte %v", dauer.Round(time.Millisecond))
	}
	if !strings.Contains(a, `"name":"Kino"`) || !strings.Contains(a, `"setUp":true`) {
		t.Errorf("der letzte Stand fehlt: %s", a)
	}
	if frei.Stop() {
		for _, c := range belegt {
			_ = c.Close()
		}
	}
	// Ist sie wieder frei, gilt das Neue.
	if err := h.st.SetSetting(ctx, "server.name", "Kino 2"); err != nil {
		t.Fatal(err)
	}
	warteBis(t, "der neue Name", func() bool { a, _ := fragen(); return strings.Contains(a, `"name":"Kino 2"`) })
}
