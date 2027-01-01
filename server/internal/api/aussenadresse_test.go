// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bobcine/internal/store"
)

// Was der Besitzer eintippt, kommt geprüft und in Normalform an — oder
// gar nicht.
func TestAussenAdresseLesen(t *testing.T) {
	gut := map[string]string{
		"name.synology.me":                                "https://name.synology.me",
		"https://name.synology.me":                        "https://name.synology.me",
		"https://name.synology.me/":                       "https://name.synology.me",
		"HTTPS://Name.Synology.ME:443":                    "https://name.synology.me",
		"name.example:8443":                               "https://name.example:8443",
		"name.example:8097":                               "http://name.example:8097",
		"http://name.example":                             "http://name.example",
		"http://name.example:80":                          "http://name.example",
		"  kino.example.ch.  ":                            "https://kino.example.ch",
		"bücher.example":                                  "https://xn--bcher-kva.example",
		"https://münchen.de:8443":                         "https://xn--mnchen-3ya.de:8443",
		"nas.tail1234.ts.net":                             "https://nas.tail1234.ts.net",
		"203.0.113.7:8443":                                "https://203.0.113.7:8443",
		"https://[2001:db8::1]:8443":                      "https://[2001:db8::1]:8443",
		"xn--bcher-kva.example":                           "https://xn--bcher-kva.example",
		"a-b.c-d.example":                                 "https://a-b.c-d.example",
		"https://" + strings.Repeat("a", 63) + ".example": "https://" + strings.Repeat("a", 63) + ".example",
	}
	for roh, soll := range gut {
		a, err := aussenAdresseLesen(roh)
		if err != nil || a.Text() != soll {
			t.Errorf("%q: %q %v, erwartet %q", roh, a.Text(), err, soll)
		}
	}
	schlecht := []string{
		"", " ", "nas", "localhost", "https://localhost:8443", "x.localhost",
		"ftp://name.example", "javascript:alert(1)", "https://name.example/pfad",
		"https://name.example?x=1", "https://name.example#a", "https://user@name.example",
		"https://user:pw@name.example", "name.example:0", "name.example:65536", "name.example:abc",
		"name.example:", "name.example:08443", "-name.example", "name-.example", "na_me.example",
		"name..example", ".name.example", "name example", "name\n.example", "1.2.3", "999.1.1.1",
		"127.0.0.1", "[::1]", "0.0.0.0", "https://" + strings.Repeat("a", 64) + ".example",
		strings.Repeat("abcdefghi.", 26) + "example", "name.exa%6dple", "name.example\\x",
		"bad\u202e.example", "emoji\U0001F600.example", "https://name.example:8443/",
		"https://name.example//",
		// Punycode, der sich nicht lesen lässt, nur ASCII ergibt oder
		// Grossbuchstaben kodiert (zweite Prüfrunde).
		"xn--0.example", "xn--.example", "xn--abc-.example", "xn--a-kfa.example", "xn--a-ecp.example",
	}
	for _, roh := range schlecht {
		if a, err := aussenAdresseLesen(roh); err == nil && roh != "https://name.example:8443/" {
			t.Errorf("%q angenommen als %q", roh, a.Text())
		}
	}
	// Der Schrägstrich am Ende allein ist harmlos.
	if a, err := aussenAdresseLesen("https://name.example:8443/"); err != nil || a.Text() != "https://name.example:8443" {
		t.Errorf("Schrägstrich am Ende: %q %v", a.Text(), err)
	}
}

// Punycode wie RFC 3492 (verglichen mit dem Codec von Python).
func TestPunycode(t *testing.T) {
	for ein, soll := range map[string]string{
		"bücher":   "bcher-kva",
		"münchen":  "mnchen-3ya",
		"ü":        "tda",
		"日本語":      "wgv71a119e",
		"bahnhöfe": "bahnhfe-e1a",
	} {
		if p, ok := punycode(ein); !ok || p != soll {
			t.Errorf("%s: %q, erwartet %q", ein, p, soll)
		}
	}
}

func aussenAnfrage(h *harness, host, remote string, kopf map[string]string, mitTLS bool) {
	r := httptest.NewRequest("GET", "/api/v1/hello", nil)
	r.Host = host
	r.RemoteAddr = remote
	for k, v := range kopf {
		r.Header.Set(k, v)
	}
	if mitTLS {
		r.TLS = &tls.ConnectionState{}
	}
	h.api.Handler().ServeHTTP(httptest.NewRecorder(), r)
}

type fernAntwort struct {
	An      bool      `json:"an"`
	Hinweis string    `json:"hinweis"`
	Wege    []fernWeg `json:"wege"`
}

func fernLesen(t *testing.T, h *harness) fernAntwort {
	t.Helper()
	resp, raw := h.do("GET", "/api/v1/admin/remote", "", h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("admin/remote: %d %s", resp.StatusCode, raw)
	}
	var f fernAntwort
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func wegAdresse(f fernAntwort, adresse string) *fernWeg {
	for i, w := range f.Wege {
		if w.Art == "adresse" && w.Adresse == adresse {
			return &f.Wege[i]
		}
	}
	return nil
}

// Eintragen, prüfen, entfernen — und die Verwaltung beschreibt danach den
// Weg mit dem, was ankam.
func TestAussenAdresseVerwaltung(t *testing.T) {
	t.Setenv("BOBCINE_HOSTS", "")
	h := newHarness(t)

	f := fernLesen(t, h)
	if f.An || f.Hinweis == "" || len(f.Wege) != 2 || f.Wege[0].Stand != "fehlt" || f.Wege[1].Stand != "fehlt" {
		t.Fatalf("ohne Weg: %+v", f)
	}

	// Ungültiges wird abgelehnt.
	resp, raw := h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"https://user@name.example/x"}`, h.tok)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("ungültig: %d %s", resp.StatusCode, raw)
	}

	// Ohne Code geht es nicht (Rechte-Änderung).
	h.ohneBestaetigung = true
	resp, _ = h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"kino.example.ch"}`, h.tok)
	if resp.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("ohne Bestätigung: %d", resp.StatusCode)
	}
	h.ohneBestaetigung = false

	// Ein anderes Profil kommt gar nicht hin.
	ctx := t.Context()
	jonas, _ := h.st.CreateAccount(ctx, store.NewAccount{Name: "Jonas", LockKind: "pin", Secret: "1357"})
	jtok, _ := h.st.IssueToken(ctx, jonas.ID, "Handy", "phone")
	resp, _ = h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"kino.example.ch"}`, jtok)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("anderes Profil: %d", resp.StatusCode)
	}

	resp, raw = h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"Kino.Example.CH"}`, h.tok)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"https://kino.example.ch"`) {
		t.Fatalf("eintragen: %d %s", resp.StatusCode, raw)
	}
	// Gespeichert in der Datenbank, nicht nur im Speicher.
	if v := h.st.Setting(ctx, keyAussenAdresse, ""); v != "https://kino.example.ch" {
		t.Fatalf("gespeichert: %q", v)
	}
	// Das Protokoll nennt den Namen nicht.
	zeilen, _ := h.st.RecentLog(ctx, "", 50)
	for _, z := range zeilen {
		if strings.Contains(z.Message, "kino.example") {
			t.Fatalf("Name im Protokoll: %s", z.Message)
		}
	}

	f = fernLesen(t, h)
	w := wegAdresse(f, "https://kino.example.ch")
	if !f.An || w == nil || w.Stand != "eingetragen" || !w.Verschluesselt || w.Quelle != "verwaltung" ||
		!strings.Contains(w.Hinweis, "Noch keine Anfrage") {
		t.Fatalf("eingetragen: %+v", f)
	}

	// Über einen Proxy mit X-Forwarded-For und https: gesehen, ohne Warnung.
	aussenAnfrage(h, "kino.example.ch", "172.18.0.5:1234",
		map[string]string{"X-Forwarded-For": "198.51.100.4", "X-Forwarded-Proto": "https"}, false)
	f = fernLesen(t, h)
	w = wegAdresse(f, "https://kino.example.ch")
	if w == nil || w.Stand != "gesehen" || w.Warnung || w.ZuletztGesehen == nil {
		t.Fatalf("über Proxy: %+v", w)
	}
	// Die Antwort enthält keine Adresse eines Absenders.
	_, raw = h.do("GET", "/api/v1/admin/remote", "", h.tok)
	if strings.Contains(string(raw), "198.51.100.4") || strings.Contains(string(raw), "172.18.0.5") {
		t.Fatalf("Absender in der Antwort: %s", raw)
	}

	// Direkt von aussen, ohne Proxy, unverschlüsselt, auf einem fremden Port:
	// Bobcine weiss nicht sicher, was davor sitzt, und warnt.
	aussenAnfrage(h, "kino.example.ch", "198.51.100.9:4444", nil, false)
	f = fernLesen(t, h)
	w = wegAdresse(f, "https://kino.example.ch")
	if w == nil || !w.Warnung || !strings.Contains(w.Hinweis, "X-Forwarded-For") {
		t.Fatalf("Portfreigabe: %+v", w)
	}
	// Am eigenen Port lehnt es ab (fern_klartext.go) und sagt das.
	aussenAnfrage(h, "kino.example.ch:8097", "198.51.100.9:4444", nil, false)
	f = fernLesen(t, h)
	w = wegAdresse(f, "https://kino.example.ch")
	if w == nil || !w.Warnung || !strings.Contains(w.Hinweis, "abgelehnt") {
		t.Fatalf("Portfreigabe am eigenen Port: %+v", w)
	}

	// Zu Hause unter demselben Namen (Hairpin-NAT) zählt nicht als Weg.
	h2 := newHarness(t)
	h2.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"kino.example.ch"}`, h2.tok)
	aussenAnfrage(h2, "kino.example.ch", "192.168.1.20:1", nil, false)
	if w := wegAdresse(fernLesen(t, h2), "https://kino.example.ch"); w == nil || w.Stand != "eingetragen" {
		t.Fatalf("zu Hause gezählt: %+v", w)
	}

	// Unverschlüsselt eingetragen: Warnung.
	resp, _ = h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"http://kino.example.ch:8080"}`, h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("http: %d", resp.StatusCode)
	}
	w = wegAdresse(fernLesen(t, h), "http://kino.example.ch:8080")
	if w == nil || !w.Warnung || w.Verschluesselt || !strings.Contains(w.Hinweis, "http://") {
		t.Fatalf("http-Warnung: %+v", w)
	}

	// Entfernen.
	resp, _ = h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":""}`, h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("entfernen: %d", resp.StatusCode)
	}
	if f := fernLesen(t, h); f.An {
		t.Fatalf("nach dem Entfernen: %+v", f)
	}
	if v := h.st.Setting(ctx, keyAussenAdresse, "x"); v != "" {
		t.Fatalf("nach dem Entfernen gespeichert: %q", v)
	}
}

// BOBCINE_HOSTS gilt weiter und erscheint als Weg (nur lesen).
func TestAussenAdresseUmgebung(t *testing.T) {
	t.Setenv("BOBCINE_HOSTS", "Name.Synology.me, kino.example:443")
	h := newHarness(t)
	f := fernLesen(t, h)
	if !f.An || wegAdresse(f, "https://name.synology.me") == nil || wegAdresse(f, "https://kino.example") == nil {
		t.Fatalf("Umgebung: %+v", f)
	}
	if w := wegAdresse(f, "https://name.synology.me"); w.Quelle != "umgebung" {
		t.Fatalf("Quelle: %+v", w)
	}
	resp, raw := h.do("GET", "/api/v1/admin/remote/adresse", "", h.tok)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"name.synology.me"`) {
		t.Fatalf("lesen: %d %s", resp.StatusCode, raw)
	}
}

// Der eingetragene Name ist erlaubt (DNS-Rebinding), ein fremder bleibt es
// nicht — und an der Einordnung „zu Hause oder unterwegs" ändert die
// Adresse nichts.
func TestAussenAdresseHerkunftUnveraendert(t *testing.T) {
	t.Setenv("BOBCINE_HOSTS", "")
	mitGateways(t, "", "172.17.0.1")
	h := newHarness(t)

	erlaubt := func(host string) bool {
		req := httptest.NewRequest("GET", "/api/v1/profiles", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.api.Handler().ServeHTTP(rec, req)
		return rec.Code != http.StatusMisdirectedRequest
	}
	if erlaubt("kino.example.ch") || erlaubt("kino.example.ch:443") {
		t.Fatal("unbekannter Name erlaubt")
	}

	// Die Matrix vorher: jede Kombination aus Absender, Kopfzeilen und Host.
	absender := []string{"192.168.1.20:1", "10.0.0.5:1", "127.0.0.1:1", "172.17.0.1:1",
		"203.0.113.9:1", "[2001:db8::5]:1", "[fd00::5]:1", "kaputt"}
	koepfe := []map[string]string{nil,
		{"X-Forwarded-For": "192.168.1.20"}, {"X-Forwarded-For": "203.0.113.9"},
		{"Forwarded": "for=192.168.1.20"}, {"X-Real-Ip": "192.168.1.20"},
		{"X-Forwarded-Host": "kino.example.ch"}, {"X-Forwarded-Proto": "https"}, {"Via": "1.1 proxy"}}
	hosts := []string{"kino.example.ch", "kino.example.ch:443", "192.168.1.10:8097", "nas.local", "boese.example"}
	type fall struct {
		zuHause bool
		grund   string
	}
	einordnen := func() map[string]fall {
		out := map[string]fall{}
		for _, a := range absender {
			for i, k := range koepfe {
				for _, host := range hosts {
					r := httptest.NewRequest("GET", "/api/v1/profiles", nil)
					r.RemoteAddr, r.Host = a, host
					for n, v := range k {
						r.Header.Set(n, v)
					}
					hk := herkunftVon(r)
					out[a+"|"+string(rune('0'+i))+"|"+host] = fall{hk.ZuHause, hk.Grund}
					if !strings.HasPrefix(a, "192.168.") && !strings.HasPrefix(a, "10.") && !strings.HasPrefix(a, "127.") &&
						!strings.HasPrefix(a, "[fd00") && hk.ZuHause {
						t.Fatalf("%s %v %s gilt als zu Hause", a, k, host)
					}
					if k != nil && hk.ZuHause {
						t.Fatalf("weitergereicht %v gilt als zu Hause", k)
					}
				}
			}
		}
		return out
	}
	vorher := einordnen()

	resp, raw := h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"https://kino.example.ch"}`, h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("eintragen: %d %s", resp.StatusCode, raw)
	}
	if !erlaubt("kino.example.ch") || !erlaubt("KINO.example.ch:443") || !erlaubt("kino.example.ch.") {
		t.Fatal("eingetragener Name nicht erlaubt")
	}
	if erlaubt("boese.example") || erlaubt("xkino.example.ch") || erlaubt("kino.example.ch.boese.example") {
		t.Fatal("fremder Name erlaubt")
	}
	nachher := einordnen()
	for k, v := range vorher {
		if nachher[k] != v {
			t.Errorf("%s: vorher %+v, nachher %+v", k, v, nachher[k])
		}
	}

	// Ohne Anmeldung: Von unterwegs (Proxy) unter dem eingetragenen Namen
	// gibt es keine Profilliste — wie vorher.
	req := httptest.NewRequest("GET", "/api/v1/profiles", nil)
	req.Host, req.RemoteAddr = "kino.example.ch", "192.168.1.20:1"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	rec := httptest.NewRecorder()
	h.api.Handler().ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "Alex") {
		t.Fatalf("Profilliste über den Proxy: %d %s", rec.Code, rec.Body.String())
	}
	// Direkt von aussen genauso.
	req = httptest.NewRequest("GET", "/api/v1/profiles", nil)
	req.Host, req.RemoteAddr = "kino.example.ch", "203.0.113.9:1"
	rec = httptest.NewRecorder()
	h.api.Handler().ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "Alex") {
		t.Fatalf("Profilliste von aussen: %d %s", rec.Code, rec.Body.String())
	}
}

// Apps erfahren die Adresse zu Hause über /hello und mit jedem Token —
// von aussen ohne Anmeldung nicht.
func TestAussenAdresseFuerApps(t *testing.T) {
	t.Setenv("BOBCINE_HOSTS", "")
	h := newHarness(t)
	_, raw := h.do("GET", "/api/v1/hello", "", "")
	if strings.Contains(string(raw), "adresseAussen") {
		t.Fatalf("ohne Adresse: %s", raw)
	}
	h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"kino.example.ch"}`, h.tok)

	_, raw = h.do("GET", "/api/v1/hello", "", "")
	if !strings.Contains(string(raw), `"adresseAussen":"https://kino.example.ch"`) {
		t.Fatalf("hello zu Hause: %s", raw)
	}
	req := httptest.NewRequest("GET", "/api/v1/hello", nil)
	req.Host, req.RemoteAddr = "kino.example.ch", "203.0.113.9:1"
	rec := httptest.NewRecorder()
	h.api.Handler().ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "adresseAussen") {
		t.Fatalf("hello von aussen: %s", rec.Body.String())
	}
	// Die Kennung ist zu Hause und von aussen dieselbe — daran prüfen die
	// Apps, dass unter der Adresse von aussen derselbe Server antwortet.
	var zuHause, aussen struct{ Kennung string }
	_ = json.Unmarshal(raw, &zuHause)
	_ = json.Unmarshal(rec.Body.Bytes(), &aussen)
	if !gueltigeServerKennung(zuHause.Kennung) || zuHause.Kennung != aussen.Kennung {
		t.Fatalf("Kennung zu Hause %q, von aussen %q", zuHause.Kennung, aussen.Kennung)
	}
	if k := h.api.st.Setting(context.Background(), keyServerKennung, ""); k != zuHause.Kennung {
		t.Fatalf("Kennung nicht gespeichert: %q", k)
	}
	req = httptest.NewRequest("GET", "/api/v1/hello", nil)
	req.RemoteAddr = "192.168.1.20:1"
	rec = httptest.NewRecorder()
	VonAussen(h.api.Handler()).ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "adresseAussen") {
		t.Fatalf("hello über den Vermittler: %s", rec.Body.String())
	}

	// Einladung: Link für unterwegs, und das Einlösen gibt die Adresse mit.
	_, raw = h.do("POST", "/api/v1/admin/invites", `{}`, h.tok)
	var inv struct {
		Code          string
		AdresseAussen string `json:"adresseAussen"`
	}
	_ = json.Unmarshal(raw, &inv)
	if inv.Code == "" || inv.AdresseAussen != "https://kino.example.ch" {
		t.Fatalf("Einladung: %s", raw)
	}
	resp, raw := h.do("POST", "/api/v1/invite/redeem", `{"code":"`+inv.Code+`","name":"Gast","lockKind":"pin","secret":"1234"}`, "")
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"adresseAussen":"https://kino.example.ch"`) {
		t.Fatalf("Einlösen: %d %s", resp.StatusCode, raw)
	}
}
