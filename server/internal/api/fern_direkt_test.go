// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"bobcine/internal/portfreigabe"
	"bobcine/internal/store"
)

const abdruckTest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// fernHarness: ein Server im Netz des Rechners (network_mode: host), Router
// 192.168.1.1, mit eigenem Zertifikat, und ohne echte Anfragen ins Netz.
func fernHarness(t *testing.T, hosts string) *harness {
	t.Helper()
	t.Setenv("BOBCINE_HOSTS", hosts)
	h := newHarness(t)
	mitGateways(t, "", "192.168.1.1")
	mitSicht(t, netzSicht{hostNetz: true, eigene: map[string]bool{"192.168.1.20": true}})
	h.api.SetzeEingang(":8097", func() (string, bool) { return abdruckTest, true })
	alteF, alteO, alteS, alteN, alteE := routerFinden, routerOeffnen, routerSchliessen, nameAufloesen, eigeneAdressen
	t.Cleanup(func() {
		h.api.fern.nachschlagen.Wait()
		routerFinden, routerOeffnen, routerSchliessen, nameAufloesen, eigeneAdressen = alteF, alteO, alteS, alteN, alteE
	})
	// Der eigene Anschluss; draussen ist ein anderer.
	eigeneAdressen = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("203.0.113.1")}, nil
	}
	routerFinden = func() (portfreigabe.Router, bool) {
		return portfreigabe.Router{Gateway: netip.MustParseAddr("192.168.1.1"), Eigene: netip.MustParseAddr("192.168.1.20")}, true
	}
	routerOeffnen = func(context.Context, portfreigabe.Router, uint16, uint16, *portfreigabe.Freigabe) (*portfreigabe.Freigabe, error) {
		return nil, portfreigabe.ErrKeinRouter
	}
	routerSchliessen = func(context.Context, portfreigabe.Router, *portfreigabe.Freigabe) error { return nil }
	nameAufloesen = func(context.Context, string) ([]netip.Addr, error) { return nil, &net.DNSError{IsTimeout: true} }
	return h
}

// fernFrage: eine Anfrage von einer bestimmten Adresse, durch alles, was vor
// der Schnittstelle steht.
type fernFrage struct {
	von, host, methode, pfad, body, tok string
	kopf                                map[string]string
	tls                                 bool
}

func (h *harness) von(f fernFrage) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequest(orElse(f.methode, "GET"), f.pfad, strings.NewReader(f.body))
	r.Host, r.RemoteAddr = f.host, net.JoinHostPort(f.von, "40000")
	for k, v := range f.kopf {
		r.Header.Set(k, v)
	}
	if f.tok != "" {
		r.Header.Set("Authorization", "Bearer "+f.tok)
	}
	if f.tls {
		r.TLS = &tls.ConnectionState{}
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", h.api.Handler())
	mux.Handle("GET /von-unterwegs/", h.api.TestSeite())
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("WEBAPP")) })
	w := httptest.NewRecorder()
	MitZertifikat(func() string { return abdruckTest }, h.api.NurVerschluesselt(mux)).ServeHTTP(w, r)
	h.api.fern.nachschlagen.Wait()
	return w
}

const (
	draussen = "203.0.113.50"
	daheim   = "192.168.1.30"
)

// Im Klartext aus dem Internet: keine Anmeldung, kein Token, kein Film —
// und trotzdem bleibt alles offen, was bisher ging und verschlüsselt ist.
func TestNurVerschluesselt(t *testing.T) {
	h := fernHarness(t, "kino.example")
	xff := func(wer, proto string) map[string]string {
		m := map[string]string{"X-Forwarded-For": wer}
		if proto != "" {
			m["X-Forwarded-Proto"] = proto
		}
		return m
	}
	for name, f := range map[string]struct {
		frage    fernFrage
		gesperrt bool
	}{
		"direkt, http":                         {fernFrage{von: draussen, host: "kino.example:8097"}, true},
		"direkt, http, über die IP":            {fernFrage{von: draussen, host: "203.0.113.1:8097"}, true},
		"direkt, http, IPv6":                   {fernFrage{von: "2001:db8::5", host: "kino.example:8097"}, true},
		"direkt, http, gibt sich als daheim":   {fernFrage{von: draussen, host: "192.168.1.20:8097"}, true},
		"direkt, http, erfundenes X-F-F":       {fernFrage{von: draussen, host: "kino.example:8097", kopf: xff("192.168.1.30", "")}, true},
		"direkt, https":                        {fernFrage{von: draussen, host: "kino.example:8097", tls: true}, false},
		"zu Hause, http":                       {fernFrage{von: daheim, host: "192.168.1.20:8097"}, false},
		"zu Hause, http, unter dem Namen":      {fernFrage{von: daheim, host: "kino.example:8097"}, false},
		"Tailscale, http":                      {fernFrage{von: "100.101.1.2", host: "nas.tailnet.ts.net:8097"}, false},
		"WireGuard, http":                      {fernFrage{von: "10.8.0.2", host: "10.8.0.1:8097"}, false},
		"Proxy im Haus mit https":              {fernFrage{von: "192.168.1.5", host: "kino.example", kopf: xff(draussen, "https")}, false},
		"Proxy im Haus, sagt nichts":           {fernFrage{von: "192.168.1.5", host: "kino.example", kopf: xff(draussen, "")}, false},
		"Proxy im Haus, Gerät kam mit http":    {fernFrage{von: "192.168.1.5", host: "kino.example", kopf: xff(draussen, "http")}, true},
		"Proxy im Haus, Gerät daheim mit http": {fernFrage{von: "192.168.1.5", host: "kino.example", kopf: xff(daheim, "http")}, false},
		"Proxy im Internet mit https":          {fernFrage{von: draussen, host: "kino.example", kopf: xff("198.51.100.9", "https")}, false},
		"Proxy im Internet ohne Angabe":        {fernFrage{von: draussen, host: "kino.example", kopf: xff("198.51.100.9", "")}, true},
		"Hairpin-NAT, Gerät daheim":            {fernFrage{von: "192.168.1.1", host: "kino.example:8097"}, false},
		"Gateway, Proxy ohne Kopfzeilen":       {fernFrage{von: "192.168.1.1", host: "kino.example"}, false},
		"Gateway, Gerät daheim":                {fernFrage{von: "192.168.1.1", host: "192.168.1.20:8097"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			for _, weg := range []struct{ methode, pfad, body, tok string }{
				{"GET", "/api/v1/hello", "", ""},
				{"POST", "/api/v1/unlock", `{"name":"x","secret":"1234"}`, ""},
				{"GET", "/api/v1/me", "", h.tok},
				{"GET", "/api/v1/stream/f_1?key=abc", "", ""},
				{"POST", "/api/v1/code/start", `{}`, ""},
			} {
				q := f.frage
				q.methode, q.pfad, q.body, q.tok = weg.methode, weg.pfad, weg.body, weg.tok
				w := h.von(q)
				gesperrt := w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), codeNurVerschluesselt)
				if gesperrt != f.gesperrt {
					t.Errorf("%s %s: %d %s", weg.methode, weg.pfad, w.Code, w.Body)
				}
				if gesperrt && strings.Contains(w.Body.String(), "token") {
					t.Errorf("Token in der Absage: %s", w.Body)
				}
			}
		})
	}
}

// Die Absage nennt die Adresse, die geht — aber nur unter einem bekannten
// Namen, sonst liesse sich die Umleitung auf fremde Seiten lenken.
func TestUmleitungAufHttps(t *testing.T) {
	h := fernHarness(t, "kino.example")
	holen := func(host, pfad, methode string) *httptest.ResponseRecorder {
		return h.von(fernFrage{von: draussen, host: host, pfad: pfad, methode: methode})
	}
	for _, f := range []struct{ host, pfad, ziel string }{
		{"kino.example:8097", "/", "https://kino.example:8097/"},
		{"KINO.example:8097", "/?einladung=AB%20C", "https://kino.example:8097/?einladung=AB%20C"},
		{"kino.example", "/x", "https://kino.example:80/x"},
		{"203.0.113.1:8097", "/", "https://203.0.113.1:8097/"},
		{"[2001:db8::1]:8097", "/", "https://[2001:db8::1]:8097/"},
		{"kino.example:8097", "//evil.example/%2e%2e", "https://kino.example:8097//evil.example/%2e%2e"},
	} {
		w := holen(f.host, f.pfad, "")
		if w.Code != http.StatusTemporaryRedirect || w.Header().Get("Location") != f.ziel || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s%s: %d %q", f.host, f.pfad, w.Code, w.Header().Get("Location"))
		}
	}
	for _, host := range []string{"evil.example:8097", "kino.example.evil.example:8097", "kino.example@evil.example", ""} {
		if w := holen(host, "/", ""); w.Code != http.StatusForbidden || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "evil") {
			t.Errorf("fremder Name %q: %d %q %s", host, w.Code, w.Header().Get("Location"), w.Body)
		}
	}
	if w := holen("kino.example:8097", "/", "POST"); w.Code != http.StatusForbidden {
		t.Errorf("POST auf eine Seite: %d", w.Code)
	}
	w := holen("kino.example:8097", "/api/v1/hello", "")
	var a struct{ Error, Code, Adresse string }
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || a.Adresse != "https://kino.example:8097" || !strings.Contains(a.Error, a.Adresse) {
		t.Errorf("Absage: %v %s", err, w.Body)
	}
	if w := holen("kino.example:8097", "/api/v1/health", ""); w.Code != http.StatusOK {
		t.Errorf("health: %d", w.Code)
	}
	// Spricht der Port gerade kein HTTPS, wird nicht ins Leere geschickt.
	h.api.SetzeEingang(":8097", nil)
	if w := holen("kino.example:8097", "/", ""); w.Code != http.StatusForbidden {
		t.Errorf("ohne Zertifikat: %d %q", w.Code, w.Header().Get("Location"))
	}
}

// adressenAussen: /hello, wie eine App es zu Hause liest.
func adressenAussen(t *testing.T, h *harness) []string {
	t.Helper()
	w := h.von(fernFrage{von: daheim, host: "192.168.1.20:8097", pfad: "/api/v1/hello"})
	var a struct {
		AdressenAussen []string `json:"adressenAussen"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	return a.AdressenAussen
}

func gleichListe(t *testing.T, was string, ist []string, soll ...string) {
	t.Helper()
	if !slices.Equal(ist, soll) {
		t.Errorf("%s: %q, soll %q", was, ist, soll)
	}
}

// Genau der Aufbau des Besitzers: BOBCINE_HOSTS nennt nur einen Namen,
// weitergeleitet ist nur 8097.
func TestAdressenNurNameUndPort8097(t *testing.T) {
	h := fernHarness(t, "kino.example")
	a443, a8097 := "https://kino.example", "https://kino.example:8097"
	gleichListe(t, "noch nichts gesehen", adressenAussen(t, h), a443, a8097)

	// Ein Fremder erfindet Host-Köpfe: Daran ändert sich nichts.
	for _, host := range []string{"kino.example:1234", "evil.example:8097", "kino.example:443"} {
		h.von(fernFrage{von: draussen, host: host, pfad: "/api/v1/hello", tls: true})
	}
	gleichListe(t, "nach erfundenen Köpfen", adressenAussen(t, h), a443, a8097)

	// Die alte App klopft unverschlüsselt an 8097: abgelehnt, aber der Port
	// ist offenbar offen — er rückt nach vorn.
	if w := h.von(fernFrage{von: draussen, host: "kino.example:8097", pfad: "/api/v1/hello"}); w.Code != 403 {
		t.Fatalf("%d", w.Code)
	}
	gleichListe(t, "Port gesehen", adressenAussen(t, h), a8097, a443)

	// Ein angemeldetes Gerät über https: bewiesen, und das übersteht einen
	// Neustart.
	if w := h.von(fernFrage{von: draussen, host: "kino.example:8097", pfad: "/api/v1/me", tok: h.tok, tls: true}); w.Code != 200 {
		t.Fatalf("angemeldet von aussen: %d %s", w.Code, w.Body)
	}
	h.api.fern = fernStelle{port: "8097", zertifikat: h.api.fern.zertifikat}
	h.api.aussen = aussenStelle{}
	gleichListe(t, "nach dem Neustart", adressenAussen(t, h), a8097, a443)
	if st := ampel(t, h); st.Ampel != "gruen" || st.Adresse != a8097 || !st.An {
		t.Errorf("Ampel: %+v", st)
	}

	// Auch ein angemeldetes Gerät macht aus einem fremden Namen keinen
	// eigenen.
	h.von(fernFrage{von: draussen, host: "evil.example:8097", pfad: "/api/v1/me", tok: h.tok, tls: true})
	for _, a := range adressenAussen(t, h) {
		if strings.Contains(a, "evil") {
			t.Errorf("fremder Name unter den Adressen: %s", a)
		}
	}
}

func ampel(t *testing.T, h *harness) fernStand {
	t.Helper()
	w := h.von(fernFrage{von: daheim, host: "192.168.1.20:8097", pfad: "/api/v1/admin/remote", tok: h.tok})
	var a struct {
		Direkt fernStand `json:"direkt"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return a.Direkt
}

func TestAdressenFormen(t *testing.T) {
	for name, f := range map[string]struct {
		hosts, eingetragen string
		soll               []string
		alt                string
	}{
		"Proxy, eingetragen":        {"", "https://kino.example", []string{"https://kino.example", "https://kino.example:8097"}, "https://kino.example"},
		"mit Port in HOSTS":         {"kino.example:9443", "", []string{"https://kino.example:9443"}, "https://kino.example:9443"},
		"ganze Adresse in HOSTS":    {"https://kino.example:9443/", "", []string{"https://kino.example:9443"}, "https://kino.example:9443"},
		"http am eigenen Port":      {"", "http://kino.example:8097", []string{"https://kino.example:8097"}, "https://kino.example:8097"},
		"Tailscale mit http":        {"", "http://nas.tail1.ts.net:8097", []string{"https://nas.tail1.ts.net:8097", "http://nas.tail1.ts.net:8097"}, "http://nas.tail1.ts.net:8097"},
		"Tailscale-Adresse":         {"", "http://100.101.1.2:8097", []string{"https://100.101.1.2:8097", "http://100.101.1.2:8097"}, "http://100.101.1.2:8097"},
		"öffentliche IP":            {"", "https://203.0.113.1:8097", []string{"https://203.0.113.1:8097"}, "https://203.0.113.1:8097"},
		"Unsinn in HOSTS fällt weg": {"a b,;,kino.example", "", []string{"https://kino.example", "https://kino.example:8097"}, "https://kino.example"},
		"nichts":                    {"", "", []string{}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := fernHarness(t, f.hosts)
			if f.eingetragen != "" {
				a, err := aussenAdresseLesen(f.eingetragen)
				if err != nil {
					t.Fatal(err)
				}
				h.api.aussenSetzen(&a)
			}
			w := h.von(fernFrage{von: daheim, host: "192.168.1.20:8097", pfad: "/api/v1/hello"})
			var a struct {
				AdresseAussen  string    `json:"adresseAussen"`
				AdressenAussen *[]string `json:"adressenAussen"`
				Zertifikat     string    `json:"zertifikat"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || a.AdressenAussen == nil {
				t.Fatalf("%v %s", err, w.Body)
			}
			gleichListe(t, "Liste", *a.AdressenAussen, f.soll...)
			if a.AdresseAussen != f.alt {
				t.Errorf("für alte Apps: %q, soll %q", a.AdresseAussen, f.alt)
			}
			if (a.Zertifikat == abdruckTest) != (len(f.soll) > 0) {
				t.Errorf("Zertifikat %q", a.Zertifikat)
			}
			// Jede genannte Adresse muss sich auch beweisen lassen — eine mit
			// http (VPN) einem Gerät im VPN.
			for _, x := range append(f.soll, f.alt) {
				r := httptest.NewRequest("GET", "/", nil)
				if strings.HasPrefix(x, "http://") {
					r.RemoteAddr = "100.64.0.9:1"
				}
				if x != "" && !h.api.eigeneBeweisAdresse(r, x) {
					t.Errorf("kein Beweis für %s", x)
				}
			}
		})
	}
}

// Von aussen ohne Anmeldung: keine Adressen, kein Zertifikat, kein Name des
// Haushalts. Mit Anmeldung über /me/verbindung schon.
func TestVonAussenVerraetWenig(t *testing.T) {
	h := fernHarness(t, "kino.example")
	if err := h.st.SetSetting(t.Context(), "server.name", "Familie Muster"); err != nil {
		t.Fatal(err)
	}
	f := fernFrage{von: draussen, host: "kino.example:8097", pfad: "/api/v1/hello", tls: true}
	w := h.von(f)
	for _, x := range []string{"Muster", "adressenAussen", "adresseAussen", "zertifikat", "192.168"} {
		if strings.Contains(w.Body.String(), x) {
			t.Errorf("/hello von aussen nennt %q: %s", x, w.Body)
		}
	}
	if w := h.von(fernFrage{von: daheim, host: "192.168.1.20:8097", pfad: "/api/v1/hello"}); !strings.Contains(w.Body.String(), "Muster") {
		t.Errorf("zu Hause fehlt der Name: %s", w.Body)
	}
	f.pfad = "/api/v1/me/verbindung"
	if w := h.von(f); w.Code != 401 {
		t.Errorf("ohne Anmeldung: %d", w.Code)
	}
	f.tok = h.tok
	if w := h.von(f); w.Code != 200 || !strings.Contains(w.Body.String(), `"zertifikat":"aaaa`) || !strings.Contains(w.Body.String(), "https://kino.example:8097") {
		t.Errorf("angemeldet: %d %s", w.Code, w.Body)
	}
}

// Der Beweis v2 hängt am Zertifikat dieser Verbindung. Wer dazwischen sitzt
// und die Frage durchreicht, hat ein anderes.
func TestBeweisV2(t *testing.T) {
	if b := BeweisRechnen2(hashVon("bob_test"), strings.Repeat("A", 43), "0123456789abcdef01234567",
		"https://name.example:8097", strings.Repeat("a", 64)); b != "Rr6SNPqH1ysTzKvi1zwI6ozCSPd4xZgghukF9rbhE0c" {
		t.Errorf("Testwert der Apps: %s", b)
	}
	h := fernHarness(t, "kino.example")
	beweisTaktLeeren()
	kennung := h.api.serverKennung(t.Context())
	adresse := "https://kino.example:8097"
	nonce := beweisNonce(t)
	geraet, v1 := beweisDerApp(h.tok, nonce, kennung, adresse)
	fragen := func(v string, mitTLS bool, adr string) string {
		w := h.von(fernFrage{von: draussen, host: "kino.example:8097", methode: "POST", pfad: "/api/v1/hello/beweis", tls: mitTLS,
			kopf: map[string]string{"X-Forwarded-Proto": "https"},
			body: `{"nonce":"` + nonce + `","geraet":"` + geraet + `","adresse":"` + adr + `","v":` + v + `}`})
		var a struct{ Beweis string }
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		if w.Code == 400 {
			return "400"
		}
		return a.Beweis
	}
	soll := BeweisRechnen2(hashVon(h.tok), nonce, kennung, adresse, abdruckTest)
	if b := fragen("2", true, adresse); b != soll {
		t.Errorf("v2: %q", b)
	}
	if b := fragen("1", true, adresse); b != v1 {
		t.Errorf("v1: %q", b)
	}
	if b := fragen("2", false, adresse); b == soll || b != BeweisRechnen2(hashVon(h.tok), nonce, kennung, adresse, "") {
		t.Errorf("ohne TLS bis zu Bobcine darf der Beweis zu keinem Zertifikat passen: %q", b)
	}
	if b := fragen("2", true, "https://evil.example"); b == BeweisRechnen2(hashVon(h.tok), nonce, kennung, "https://evil.example", abdruckTest) {
		t.Error("Beweis für eine fremde Adresse")
	}
	if b := fragen("3", true, adresse); b != "400" {
		t.Errorf("unbekannte Fassung: %q", b)
	}
}

func hashVon(tok string) []byte { s := sha256.Sum256([]byte(tok)); return s[:] }

// Schalter: nur der Besitzer, nur mit Code; aus heisst aus — für Fremde, den
// Router und die Apps.
func TestFernSchalter(t *testing.T) {
	h := fernHarness(t, "kino.example")
	var offen []uint16
	zu := 0
	routerOeffnen = func(_ context.Context, r portfreigabe.Router, ext, in uint16, _ *portfreigabe.Freigabe) (*portfreigabe.Freigabe, error) {
		if ext == 8097 {
			return nil, portfreigabe.ErrBelegt
		}
		offen = append(offen, ext)
		return &portfreigabe.Freigabe{Extern: netip.MustParseAddr("203.0.113.1"), Port: ext, Intern: in, Verfahren: "upnp", Dauer: time.Hour}, nil
	}
	routerSchliessen = func(context.Context, portfreigabe.Router, *portfreigabe.Freigabe) error { zu++; return nil }

	resp, _ := h.do("PUT", "/api/v1/admin/remote/direkt", `{"an":true}`, "")
	if resp.StatusCode != 401 {
		t.Errorf("ohne Anmeldung: %d", resp.StatusCode)
	}
	if len(offen) != 0 || h.st.Setting(t.Context(), keyFernSchalter, "") != "" {
		t.Error("ohne Anmeldung geschaltet")
	}

	resp, raw := h.do("PUT", "/api/v1/admin/remote/direkt", `{"an":true}`, h.tok)
	var st fernStand
	if err := json.Unmarshal(raw, &st); err != nil || resp.StatusCode != 200 || !st.An || !st.Router {
		t.Fatalf("einschalten: %d %s", resp.StatusCode, raw)
	}
	if !slices.Equal(offen, []uint16{18097}) {
		t.Errorf("geöffnet: %v", offen)
	}
	if l := adressenAussen(t, h); !slices.Contains(l, "https://kino.example:18097") {
		t.Errorf("Adressen: %q", l)
	}

	resp, raw = h.do("PUT", "/api/v1/admin/remote/direkt", `{"an":false}`, h.tok)
	_ = json.Unmarshal(raw, &st)
	if resp.StatusCode != 200 || zu != 1 || h.st.Setting(t.Context(), keyFernRouter, "x") != "" {
		t.Errorf("ausschalten: %d %s, geschlossen %d", resp.StatusCode, raw, zu)
	}
	gleichListe(t, "ausgeschaltet", adressenAussen(t, h))
	for _, f := range []fernFrage{
		{von: draussen, host: "kino.example:8097", tls: true, tok: h.tok, pfad: "/api/v1/me"},
		{von: draussen, host: "kino.example:8097", tls: true, pfad: "/", kopf: map[string]string{"X-Forwarded-For": "192.168.1.2", "X-Forwarded-Proto": "https"}},
		{von: draussen, host: "kino.example:8097", pfad: "/von-unterwegs/x"},
	} {
		if w := h.von(f); w.Code != 403 {
			t.Errorf("aus, aber %s antwortet: %d %s", f.pfad, w.Code, w.Body)
		}
	}
	for _, f := range []fernFrage{
		{von: daheim, host: "192.168.1.20:8097", pfad: "/api/v1/me", tok: h.tok},
		{von: "100.101.1.2", host: "nas.t.ts.net:8097", pfad: "/api/v1/me", tok: h.tok},
		{von: "192.168.1.5", host: "kino.example", pfad: "/api/v1/me", tok: h.tok, kopf: map[string]string{"X-Forwarded-For": draussen, "X-Forwarded-Proto": "https"}},
	} {
		if w := h.von(f); w.Code != 200 {
			t.Errorf("aus sperrt zu viel: von %s %d %s", f.von, w.Code, w.Body)
		}
	}
}

// Die Testseite: von unterwegs grün, von zu Hause ein Hinweis, mit falschem
// oder altem Code nichts.
func TestTestseite(t *testing.T) {
	h := fernHarness(t, "kino.example")
	st := ampel(t, h)
	if st.Ampel != "gelb" || st.Test == nil || !strings.HasPrefix(st.Test.Link, "http://kino.example:8097/von-unterwegs/") || !strings.HasPrefix(st.Test.QR, "data:image/png;base64,") {
		t.Fatalf("gelb mit Code erwartet: %+v", st)
	}
	if st.Notfalls != "Im Router Port 8097 (TCP) an 192.168.1.20:8097 weiterleiten." {
		t.Errorf("Anweisung: %q", st.Notfalls)
	}
	pfad := strings.TrimPrefix(st.Test.Link, "http://kino.example:8097")
	seite := func(f fernFrage) string {
		w := h.von(f)
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("ohne Regel: %v", w.Header())
		}
		return w.Body.String()
	}
	if b := seite(fernFrage{von: draussen, host: "kino.example:8097", pfad: testPfad + strings.Repeat("a", 24)}); !strings.Contains(b, "gilt nicht mehr") {
		t.Errorf("falscher Code: %s", b)
	}
	if b := seite(fernFrage{von: draussen, host: "evil.example:8097", pfad: pfad}); !strings.Contains(b, "gilt nicht mehr") {
		t.Errorf("fremder Name: %s", b)
	}
	if b := seite(fernFrage{von: daheim, host: "kino.example:8097", pfad: pfad}); !strings.Contains(b, "noch zu Hause") {
		t.Errorf("von zu Hause: %s", b)
	}
	if st := ampel(t, h); st.Ampel != "gelb" || !strings.Contains(st.Text, "noch im WLAN") {
		t.Errorf("nach dem Versuch im WLAN: %+v", st)
	}
	if b := seite(fernFrage{von: draussen, host: "kino.example:8097", pfad: pfad}); !strings.Contains(b, "Es funktioniert!") {
		t.Errorf("von unterwegs: %s", b)
	}
	st = ampel(t, h)
	if st.Ampel != "gruen" || st.Adresse != "https://kino.example:8097" || st.Geraet == nil ||
		st.Geraet.Link != "bobcine://verbinden?adresse=https%3A%2F%2Fkino.example%3A8097&kennung="+h.api.serverKennung(t.Context())+"&zertifikat="+abdruckTest {
		t.Errorf("danach: %+v", st)
	}
	h.api.fern.test.bis = time.Now().Add(-time.Second)
	if b := seite(fernFrage{von: draussen, host: "kino.example:8097", pfad: pfad}); !strings.Contains(b, "gilt nicht mehr") {
		t.Errorf("abgelaufen: %s", b)
	}
}

// Grün verjährt: Wird neu geprüft oder wieder eingeschaltet, zählt nur, was
// danach ankommt — sonst bliebe die Ampel grün, obwohl die Weiterleitung im
// Router längst weg ist. Die Reihenfolge der Adressen bleibt.
func TestGruenVerjaehrt(t *testing.T) {
	h := fernHarness(t, "kino.example")
	schauen := func() {
		h.von(fernFrage{von: draussen, host: "kino.example:8097", pfad: "/api/v1/me", tok: h.tok, tls: true})
	}
	stand := func(methode, pfad, body string) fernStand {
		_, raw := h.do(methode, pfad, body, h.tok)
		var st fernStand
		if err := json.Unmarshal(raw, &st); err != nil {
			t.Fatalf("%v %s", err, raw)
		}
		return st
	}
	schauen()
	if st := ampel(t, h); st.Ampel != "gruen" || st.Zuletzt == "" {
		t.Fatalf("%+v", st)
	}
	if st := stand("POST", "/api/v1/admin/remote/direkt/pruefen", ""); st.Ampel != "gelb" || st.Test == nil {
		t.Errorf("neu geprüft: %+v", st)
	}
	gleichListe(t, "Reihenfolge", adressenAussen(t, h), "https://kino.example:8097", "https://kino.example")
	schauen()
	if st := ampel(t, h); st.Ampel != "gruen" {
		t.Errorf("wieder gesehen: %+v", st)
	}
	stand("PUT", "/api/v1/admin/remote/direkt", `{"an":false}`)
	if st := stand("PUT", "/api/v1/admin/remote/direkt", `{"an":true}`); st.Ampel != "gelb" {
		t.Errorf("wieder eingeschaltet: %+v", st)
	}
	alt := []fernBeweis{{Adresse: "https://kino.example:8097", Tag: time.Now().Add(-15 * 24 * time.Hour).UTC().Format(time.DateOnly)}}
	h.api.fern.bewiesen = alt
	if st := ampel(t, h); st.Ampel != "gelb" {
		t.Errorf("vor 15 Tagen: %+v", st)
	}
}

// Rot nennt genau das eine, was zu tun ist.
func TestAmpelRot(t *testing.T) {
	einschalten := func(t *testing.T, h *harness, body string) fernStand {
		t.Helper()
		resp, raw := h.do("PUT", "/api/v1/admin/remote/direkt", body, h.tok)
		var st fernStand
		if err := json.Unmarshal(raw, &st); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%d %s", resp.StatusCode, raw)
		}
		return st
	}
	oeffnen := func(extern string, err error) {
		routerOeffnen = func(_ context.Context, _ portfreigabe.Router, e, i uint16, _ *portfreigabe.Freigabe) (*portfreigabe.Freigabe, error) {
			if err != nil {
				return nil, err
			}
			return &portfreigabe.Freigabe{Extern: netip.MustParseAddr(extern), Port: e, Intern: i, Verfahren: "pcp", Dauer: time.Hour}, nil
		}
	}
	t.Run("kein Name", func(t *testing.T) {
		st := einschalten(t, fernHarness(t, ""), `{"an":true}`)
		if st.Ampel != "rot" || !strings.Contains(st.Schritt, "name.synology.me") || st.Test != nil {
			t.Errorf("%+v", st)
		}
	})
	t.Run("kein Name, aber der Router kennt die Adresse", func(t *testing.T) {
		h := fernHarness(t, "")
		oeffnen("203.0.113.1", nil)
		st := einschalten(t, h, `{"an":true}`)
		if st.Ampel != "gelb" || st.Adresse != "https://203.0.113.1:8097" {
			t.Errorf("%+v", st)
		}
	})
	t.Run("CGNAT", func(t *testing.T) {
		h := fernHarness(t, "kino.example")
		oeffnen("100.70.1.2", nil)
		if st := einschalten(t, h, `{"an":true}`); st.Ampel != "rot" || !strings.Contains(st.Titel, "keine eigene Adresse") {
			t.Errorf("%+v", st)
		}
	})
	t.Run("Router lehnt ab", func(t *testing.T) {
		h := fernHarness(t, "kino.example")
		oeffnen("", portfreigabe.ErrAbgelehnt)
		if st := einschalten(t, h, `{"an":true}`); st.Ampel != "rot" || !strings.Contains(st.Schritt, "8097 (TCP)") {
			t.Errorf("%+v", st)
		}
	})
	t.Run("Name gibt es nicht", func(t *testing.T) {
		h := fernHarness(t, "")
		nameAufloesen = func(context.Context, string) ([]netip.Addr, error) { return nil, &net.DNSError{IsNotFound: true} }
		if st := einschalten(t, h, `{"an":true,"name":"kinno.example"}`); st.Ampel != "rot" || !strings.Contains(st.Titel, "kinno.example") {
			t.Errorf("%+v", st)
		}
	})
	t.Run("Name zeigt woanders hin", func(t *testing.T) {
		h := fernHarness(t, "kino.example")
		oeffnen("203.0.113.1", nil)
		nameAufloesen = func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("198.51.100.77")}, nil
		}
		if st := einschalten(t, h, `{"an":true}`); st.Ampel != "rot" || !strings.Contains(st.Schritt, "203.0.113.1") {
			t.Errorf("%+v", st)
		}
	})
	for name, vorbereiten := range map[string]func(*testing.T, *harness){
		"Docker-Brücke":     func(t *testing.T, _ *harness) { mitSicht(t, netzSicht{bruecke: true}) },
		"nur auf 127.0.0.1": func(_ *testing.T, h *harness) { h.api.SetzeEingang("127.0.0.1:8097", h.api.fern.zertifikat) },
	} {
		t.Run(name+" fragt den Router nicht", func(t *testing.T) {
			h := fernHarness(t, "kino.example")
			vorbereiten(t, h)
			routerOeffnen = func(context.Context, portfreigabe.Router, uint16, uint16, *portfreigabe.Freigabe) (*portfreigabe.Freigabe, error) {
				t.Error("Router gefragt")
				return nil, errors.New("x")
			}
			if st := einschalten(t, h, `{"an":true}`); st.Ampel != "gelb" {
				t.Errorf("%+v", st)
			}
		})
	}
}

// Ein Gast erfindet einen Port im Host-Kopf: Die Liste bleibt, wie sie ist.
// Dem Besitzer glaubt Bobcine auch einen neuen.
func TestGastVerschiebtNichts(t *testing.T) {
	h := fernHarness(t, "kino.example")
	gast, err := h.st.CreateAccount(t.Context(), store.NewAccount{Name: "Gast", LockKind: "pin", Secret: "4711"})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := h.st.IssueToken(t.Context(), gast.ID, "Handy", "phone")
	if err != nil {
		t.Fatal(err)
	}
	f := fernFrage{von: draussen, host: "kino.example:1234", pfad: "/api/v1/me", tok: tok, tls: true}
	if w := h.von(f); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	gleichListe(t, "nach dem Gast", adressenAussen(t, h), "https://kino.example", "https://kino.example:8097")
	f.host = "kino.example:8097"
	h.von(f)
	gleichListe(t, "Gast am echten Port", adressenAussen(t, h), "https://kino.example:8097", "https://kino.example")
	h.api.fernBeweiseVerjaehren(t.Context())
	f.host, f.tok = "kino.example:9000", h.tok
	h.von(f)
	gleichListe(t, "Besitzer über einen anderen Port", adressenAussen(t, h), "https://kino.example:9000", "https://kino.example:8097", "https://kino.example")
}

// Ein Mitverwalter und ein Kind schalten nichts und sehen keinen Code.
func TestFernNurBesitzer(t *testing.T) {
	h := fernHarness(t, "kino.example")
	r := h.von(fernFrage{von: daheim, host: "192.168.1.20:8097", methode: "PUT", pfad: "/api/v1/admin/remote/direkt", body: `{"an":true}`, tok: h.tok})
	if r.Code != http.StatusPreconditionRequired {
		t.Errorf("ohne Code der Verwaltung: %d %s", r.Code, r.Body)
	}
	if !kleineVerwaltungOhneFern() {
		t.Error("der Schalter gehört nicht in die kleine Verwaltung am Handy")
	}
}

func kleineVerwaltungOhneFern() bool {
	for k := range kleineVerwaltung {
		if strings.Contains(k, "/remote") {
			return false
		}
	}
	return true
}
