// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"testing"
)

// Grün heisst: von aussen gesehen. Ein angemeldetes Gerät im WLAN, das den
// Namen über den eigenen Router erreicht, ist kein Beweis — gleich, unter
// welcher Adresse es dann hier ankommt. Ausgesperrt wird dabei niemand.
func TestGruenNurVonAussen(t *testing.T) {
	// Der Anschluss zu Hause.
	const eigen = "198.51.100.7"
	anschluss := func(ips ...string) {
		eigeneAdressen = func(context.Context, string) ([]netip.Addr, error) {
			var l []netip.Addr
			for _, ip := range ips {
				l = append(l, netip.MustParseAddr(ip))
			}
			return l, nil
		}
	}
	faelle := map[string]struct {
		vorher func(*testing.T)
		f      fernFrage
		gruen  bool
		text   string
	}{
		"Docker: das Gateway verdeckt alle": {
			vorher: func(t *testing.T) { mitGateways(t, "", "172.17.0.1"); mitSicht(t, netzSicht{bruecke: true}) },
			f:      fernFrage{von: "172.17.0.1"}, text: "kann Bobcine hier nicht erkennen"},
		"Hairpin: Absender ist der Router":           {f: fernFrage{von: "192.168.1.1"}},
		"Hairpin: Absender ist der eigene Anschluss": {f: fernFrage{von: eigen}},
		"Hairpin: dasselbe IPv6-Netz wie zu Hause": {
			vorher: func(t *testing.T) {
				anschluss(eigen, "2001:db8:1:2::20")
				mitSicht(t, netzSicht{bruecke: true})
			}, f: fernFrage{von: "2001:db8:1:2::77"}},
		"der Name lässt sich gerade nicht auflösen": {
			vorher: func(*testing.T) {
				eigeneAdressen = func(context.Context, string) ([]netip.Addr, error) { return nil, &net.DNSError{IsTimeout: true} }
			}, f: fernFrage{von: draussen}},
		"Reverse-Proxy, Gerät im Heimnetz": {f: fernFrage{von: "192.168.1.5", host: "kino.example",
			kopf: map[string]string{"X-Forwarded-For": "192.168.1.30", "X-Forwarded-Proto": "https"}}},
		"Reverse-Proxy sagt nicht, wer fragt": {f: fernFrage{von: "192.168.1.5", host: "kino.example",
			kopf: map[string]string{"X-Forwarded-Proto": "https"}}},
		"ein fremder Anschluss":            {f: fernFrage{von: draussen}, gruen: true},
		"Reverse-Proxy, fremder Anschluss": {f: fernFrage{von: "192.168.1.5", host: "kino.example", kopf: map[string]string{"X-Forwarded-For": draussen, "X-Forwarded-Proto": "https"}}, gruen: true},
		"Docker, aber die App ist im Mobilnetz": {
			vorher: func(t *testing.T) { mitGateways(t, "", "172.17.0.1"); mitSicht(t, netzSicht{bruecke: true}) },
			f:      fernFrage{von: "172.17.0.1", pfad: "/api/v1/me/verbindung?netz=mobil"}, gruen: true},
		"zu Hause, und die App behauptet Mobilnetz": {
			f: fernFrage{von: eigen, pfad: "/api/v1/me/verbindung?netz=mobil"}},
	}
	for name, fall := range faelle {
		t.Run(name, func(t *testing.T) {
			h := fernHarness(t, "kino.example")
			anschluss(eigen)
			if fall.vorher != nil {
				fall.vorher(t)
			}
			f := fall.f
			f.host, f.pfad, f.tok, f.tls = orElse(f.host, "kino.example:8097"), orElse(f.pfad, "/api/v1/me"), h.tok, len(f.kopf) == 0
			for range 3 { // der Name wird im Hintergrund nachgeschlagen
				if w := h.von(f); w.Code != 200 {
					t.Fatalf("ausgesperrt: %d %s", w.Code, w.Body)
				}
				h.api.fern.nachschlagen.Wait()
			}
			st := ampel(t, h)
			if gruen := st.Ampel == "gruen"; gruen != fall.gruen || !gruen && st.Ampel != "gelb" {
				t.Errorf("Ampel %q (%s)", st.Ampel, st.Text)
			}
			if !strings.Contains(st.Text, fall.text) {
				t.Errorf("Text: %q", st.Text)
			}
			if !fall.gruen && st.Test == nil {
				t.Error("gelb ohne den Code zum Prüfen")
			}
		})
	}
}

// Die Testseite, wenn Docker den Absender verdeckt: Sie fragt, statt zu
// behaupten — und erst die Antwort macht grün.
func TestTestseiteFragtNach(t *testing.T) {
	h := fernHarness(t, "kino.example")
	mitGateways(t, "", "172.17.0.1")
	mitSicht(t, netzSicht{bruecke: true})
	code, _ := h.api.testCode()
	f := fernFrage{von: "172.17.0.1", host: "kino.example:8097", pfad: testPfad + code}
	w := h.von(f)
	if b := w.Body.String(); w.Code != 200 || !strings.Contains(b, "WLAN an diesem Handy aus?") || !strings.Contains(b, code+"?wlan=aus") || strings.Contains(b, "Es funktioniert") {
		t.Errorf("ohne Antwort: %d %s", w.Code, b)
	}
	if st := ampel(t, h); st.Ampel != "gelb" {
		t.Errorf("vor der Antwort: %+v", st)
	}
	f.pfad += "?wlan=aus"
	if b := h.von(f).Body.String(); !strings.Contains(b, "Es funktioniert!") {
		t.Errorf("mit Antwort: %s", b)
	}
	if st := ampel(t, h); st.Ampel != "gruen" || st.Geraet == nil {
		t.Errorf("nach der Antwort: %+v", st)
	}
	// Wer nachweislich zu Hause ist, kommt auch mit der Antwort nicht weiter.
	h = fernHarness(t, "kino.example")
	code, _ = h.api.testCode()
	f = fernFrage{host: "kino.example:8097", pfad: testPfad + code + "?wlan=aus"}
	for _, f.von = range []string{daheim, "203.0.113.1"} {
		if b := h.von(f).Body.String(); !strings.Contains(b, "noch zu Hause") || strings.Contains(b, "wlan=aus") {
			t.Errorf("von %s: %s", f.von, b)
		}
	}
	if st := ampel(t, h); st.Ampel != "gelb" {
		t.Errorf("zu Hause: %+v", st)
	}
}

// v0.1.72 hielt auch Geräte im WLAN für einen Beweis. Was davon gespeichert
// ist, bestimmt weiter die Reihenfolge, macht aber nicht mehr grün.
func TestAlterBeweisZaehltNicht(t *testing.T) {
	h := fernHarness(t, "kino.example")
	heute := heuteUTC()
	if err := h.st.SetSetting(t.Context(), keyFernBewiesen, `[{"a":"https://kino.example:8097","t":"`+heute+`"}]`); err != nil {
		t.Fatal(err)
	}
	h.api.fern = fernStelle{port: "8097", zertifikat: h.api.fern.zertifikat}
	gleichListe(t, "Reihenfolge", adressenAussen(t, h), "https://kino.example:8097", "https://kino.example")
	st := ampel(t, h)
	if st.Ampel != "gelb" || st.Adresse != "https://kino.example:8097" {
		t.Errorf("%+v", st)
	}
	// Ein neues Handy anmelden geht trotzdem: Die Adresse ist bekannt.
	if st.Geraet == nil || !strings.Contains(st.Geraet.Link, "kino.example%3A8097") {
		t.Errorf("kein Link für ein neues Handy: %+v", st.Geraet)
	}
}
