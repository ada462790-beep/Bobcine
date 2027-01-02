// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Das IPv6-Präfix wechselt (nachts beim Anbieter, oder der Router war nach
// einem Stromausfall später da als das NAS): Die Geräte zu Hause sind sofort
// wieder zu Hause, nicht erst nach fünf Minuten.
func TestNeuesIPv6PraefixGiltSofort(t *testing.T) {
	h := fernHarness(t, "")
	mitSicht(t, netzSicht{hostNetz: true})
	sehen := func() int {
		return h.von(fernFrage{von: "2001:db8:9:1::42", host: "nas.fritz.box:8097", pfad: "/api/v1/profiles"}).Code
	}
	if c := sehen(); c != http.StatusForbidden {
		t.Fatalf("fremdes Präfix: %d", c)
	}
	sichtFinden = func() netzSicht {
		return netzSicht{hostNetz: true, heimPraefixe: []*net.IPNet{netzVon(t, "2001:db8:9:1::/64")}}
	}
	netze.mu.Lock()
	netze.gelesen = time.Now().Add(-netzFrisch)
	netze.mu.Unlock()
	if c := sehen(); c != http.StatusOK {
		t.Errorf("neues Präfix der eigenen Schnittstelle: %d", c)
	}
}

// Docker mit eigenem IPv6-Netz: Bobcine kennt das Heimpräfix nicht, ein Gerät
// im Wohnzimmer kommt aber unter dem Namen des Heimnetzes. Von zu Hause
// unterscheiden lässt es sich nicht (also „unterwegs"), ausgesperrt wird es
// nicht.
func TestDockerMitIPv6SperrtNiemandenAus(t *testing.T) {
	h := fernHarness(t, "kino.example")
	mitSicht(t, netzSicht{bruecke: true})
	for host, code := range map[string]int{"nas.local:8097": 200, "nas:8097": 200, "kino.example:8097": 403, "[2001:db8::1]:8097": 403} {
		if w := h.von(fernFrage{von: "2001:db8:9:1::42", host: host, pfad: "/api/v1/me", tok: h.tok}); w.Code != code {
			t.Errorf("%s: %d %s, erwartet %d", host, w.Code, w.Body, code)
		}
	}
	if w := h.von(fernFrage{von: "2001:db8:9:1::42", host: "nas.local:8097", pfad: "/api/v1/profiles"}); w.Code == 200 {
		t.Errorf("Profilliste für eine Adresse, die auch aus dem Internet sein kann: %s", w.Body)
	}
}

// Zu Hause unter dem Namen von aussen: Der Router schickt die Anfrage zurück
// ins Haus und steht als Absender da. Wer seine App so eingerichtet hat, darf
// nach dem Update nicht vor der Tür stehen — als Beweis für „von unterwegs
// geht es" zählt es trotzdem nicht, und ist der Fernzugriff aus, bleibt zu.
// In Docker mit eigenem Netz verdeckt das Gateway dagegen alle, auch Fremde.
func TestHairpinIstKeinInternet(t *testing.T) {
	h := fernHarness(t, "kino.example")
	router := fernFrage{von: "192.168.1.1", host: "kino.example:8097", pfad: "/api/v1/me", tok: h.tok}
	if w := h.von(router); w.Code != http.StatusOK {
		t.Errorf("http, daheim über den Router: %d %s", w.Code, w.Body)
	}
	router.tls = true
	if w := h.von(router); w.Code != http.StatusOK {
		t.Errorf("https, daheim über den Router: %d %s", w.Code, w.Body)
	}
	code, _ := h.api.testCode()
	if w := h.von(fernFrage{von: "192.168.1.1", host: "kino.example:8097", pfad: testPfad + code}); !strings.Contains(w.Body.String(), "WLAN an diesem Handy aus?") {
		t.Errorf("Testseite im eigenen WLAN: %s", w.Body)
	}
	if b := h.api.fernBewiesenListe(); len(b) != 0 {
		t.Errorf("grün, obwohl niemand von unterwegs da war: %v", b)
	}
	// Dasselbe Gerät im Mobilnetz ist ein Beweis.
	router.von = draussen
	if w := h.von(router); w.Code != http.StatusOK || len(h.api.fernBewiesenListe()) != 1 {
		t.Errorf("von unterwegs: %d, %v", w.Code, h.api.fernBewiesenListe())
	}
	router.von, router.tls = "192.168.1.1", false
	mitSicht(t, netzSicht{bruecke: true})
	if w := h.von(router); w.Code != http.StatusForbidden {
		t.Errorf("Docker verdeckt den Absender, Klartext: %d", w.Code)
	}
	mitSicht(t, netzSicht{hostNetz: true})
	h.api.fern.mu.Lock()
	h.api.fern.schalter = "aus"
	h.api.fern.mu.Unlock()
	if w := h.von(router); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), codeFernzugriffAus) {
		t.Errorf("ausgeschaltet: %d %s", w.Code, w.Body)
	}
}

// Der Name des Servers („Familie …") geht Fremde nichts an — auch in Docker
// nicht, wo das Gateway ihre Adresse verdeckt.
func TestServernameNurFuerDaheim(t *testing.T) {
	h := fernHarness(t, "kino.example")
	if err := h.st.SetSetting(t.Context(), "server.name", "Familie Muster"); err != nil {
		t.Fatal(err)
	}
	nennt := func(von, host string) bool {
		w := h.von(fernFrage{von: von, host: host, pfad: "/api/v1/hello", tls: true})
		return w.Code == http.StatusOK && strings.Contains(w.Body.String(), "Familie Muster")
	}
	if !nennt(daheim, "192.168.1.20:8097") || !nennt("192.168.1.1", "kino.example:8097") {
		t.Error("zu Hause fehlt der Name")
	}
	if nennt(draussen, "kino.example:8097") || nennt("2001:db8::7", "nas.local:8097") {
		t.Error("ein Fremder sieht den Namen")
	}
	mitGateways(t, "", "172.17.0.1")
	mitSicht(t, netzSicht{bruecke: true})
	if nennt("172.17.0.1", "kino.example:8097") || nennt("2001:db8::7", "nas.local:8097") {
		t.Error("ein Fremder hinter dem Gateway von Docker sieht den Namen")
	}
	if !nennt("172.17.0.1", "192.168.1.20:8097") {
		t.Error("zu Hause über das Gateway von Docker fehlt der Name")
	}
}

// Die Seite der Web-App bekommt jeder, der den Port findet. Die Namen und
// Adressen von aussen stehen in ihrer Content-Security-Policy — nur daheim.
func TestAussennamenNurFuerDaheim(t *testing.T) {
	h := fernHarness(t, "kino.example")
	fuer := func(von, host string, kopf map[string]string) string {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host, r.RemoteAddr = host, net.JoinHostPort(von, "40000")
		for k, v := range kopf {
			r.Header.Set(k, v)
		}
		return h.api.AussenUrsprungFuer(r)
	}
	if s := fuer(daheim, "192.168.1.20:8097", nil); !strings.Contains(s, "https://kino.example") {
		t.Errorf("daheim fehlt die Adresse: %q", s)
	}
	if s := fuer(draussen, "203.0.113.1:8097", nil) + fuer("192.168.1.5", "kino.example", map[string]string{"X-Forwarded-For": draussen}); s != "" {
		t.Errorf("ein Fremder erfährt %q", s)
	}
}

// Ausschalten beendet auch, was gerade läuft — so steht es in der Rückfrage.
func TestAusschaltenTrenntFremde(t *testing.T) {
	h := fernHarness(t, "kino.example")
	alt := trennenNach
	trennenNach = time.Millisecond
	t.Cleanup(func() { trennenNach = alt })
	getrennt := make(chan bool, 1)
	h.api.SetzeFremdeTrennen(func() { getrennt <- true })
	schalten := func(an string) {
		if r, b := h.do("PUT", "/api/v1/admin/remote/direkt", `{"an":`+an+`}`, h.tok); r.StatusCode != http.StatusOK {
			t.Fatalf("schalten: %d %s", r.StatusCode, b)
		}
	}
	schalten("true")
	select {
	case <-getrennt:
		t.Fatal("einschalten trennt niemanden")
	case <-time.After(50 * time.Millisecond):
	}
	schalten("false")
	select {
	case <-getrennt:
	case <-time.After(5 * time.Second):
		t.Fatal("niemand wurde getrennt")
	}
}
