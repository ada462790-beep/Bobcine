// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"bobcine/internal/update"
)

func TestImPaketAusDerUmgebung(t *testing.T) {
	for wert, erwartet := range map[string]string{
		"": "", "synology": "synology", " Synology ": "synology", "docker": "", "qnap": "",
	} {
		t.Setenv("BOBCINE_PAKET", wert)
		if g := imPaket(); g != erwartet {
			t.Errorf("BOBCINE_PAKET=%q: %q, erwartet %q", wert, g, erwartet)
		}
	}
}

// Im Synology-Paket ersetzt Bobcine sich nie selbst: kein „Jetzt
// aktualisieren", nichts im Zeitfenster — aber die Seite nennt das SPK.
func TestPaketSetztNichtsSelbstEin(t *testing.T) {
	h := newHarness(t)
	// Kein Container, neuere Fassung bekannt: ohne Paket würde hier
	// eingesetzt.
	aktUmgebung(t, "", false)
	t.Setenv("BOBCINE_PAKET", "synology")

	_, raw := h.do("GET", "/api/v1/admin/update", "", h.tok)
	var u map[string]any
	if err := json.Unmarshal(raw, &u); err != nil {
		t.Fatal(err)
	}
	if u["paket"] != "synology" || u["container"] != false {
		t.Fatalf("Antwort: %s", raw)
	}
	datei, _ := u["paketDatei"].(string)
	if !strings.HasPrefix(datei, "bobcine-v9.9.9-synology-") || !strings.HasSuffix(datei, ".spk") {
		t.Fatalf("paketDatei %q", datei)
	}
	if l, _ := u["paketLink"].(string); !strings.HasSuffix(l, "/releases/download/v9.9.9/"+datei) {
		t.Fatalf("paketLink %q", l)
	}
	if a, _ := u["anleitung"].(string); !strings.Contains(a, "Paket-Zentrum") {
		t.Fatalf("anleitung %q", a)
	}

	resp, raw := h.do("POST", "/api/v1/admin/update/run", "", h.tok)
	if resp.StatusCode != http.StatusPreconditionFailed || !strings.Contains(string(raw), "paket_zentrum") {
		t.Fatalf("Jetzt aktualisieren: %d %s", resp.StatusCode, raw)
	}

	e := updateEinstellung{Auto: "fenster"}.mitVorgaben()
	nachts := time.Date(2026, 11, 12, 3, 30, 0, 0, time.Local)
	if a := h.api.fensterSchritt(h.t.Context(), nachts, e, &waechterZustand{}); a != fensterNichts {
		t.Fatalf("Zeitfenster im Paket: %q", a)
	}
	// Auch direkt gerufen bleibt alles, wie es ist: kein Protokolleintrag,
	// kein „läuft".
	h.api.updateEinsetzen(h.t.Context(), &update.Release{Version: "9.9.9", Tag: "v9.9.9"}, true)
	if p := h.api.updateProtokoll(h.t.Context()); len(p) != 0 {
		t.Fatalf("Protokoll: %+v", p)
	}

	// Gegenprobe: ohne Paket ginge das Fenster weiter.
	t.Setenv("BOBCINE_PAKET", "")
	if _, raw := h.do("GET", "/api/v1/admin/update", "", h.tok); strings.Contains(string(raw), `"paket"`) {
		t.Fatalf("ohne Paket: %s", raw)
	}
}

func TestSynologyPaketDatei(t *testing.T) {
	d := synologyPaketDatei("v0.1.60")
	if !strings.HasPrefix(d, "bobcine-v0.1.60-synology-") {
		t.Fatal(d)
	}
	switch synologyArch() {
	case "x86_64", "aarch64":
	default:
		t.Logf("Bauart ohne SPK: %s", synologyArch())
	}
}
