// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bobcine/internal/store"
)

func beweisTaktLeeren() {
	beweisTakt.mu.Lock()
	beweisTakt.nach = map[string][]time.Time{}
	beweisTakt.mu.Unlock()
}

func beweisNonce(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// beweisFrage stellt die Frage so, wie eine App es tut — mit Host und
// Absender, wie sie beim Server ankommen.
func beweisFrage(h http.Handler, host, absender, body string) (int, string) {
	req := httptest.NewRequest("POST", "/api/v1/hello/beweis", strings.NewReader(body))
	req.Host, req.RemoteAddr = host, absender
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out struct{ Beweis string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out.Beweis
}

func beweisBody(nonce, geraet, adresse string) string {
	b, _ := json.Marshal(map[string]string{"nonce": nonce, "geraet": geraet, "adresse": adresse})
	return string(b)
}

// Was die App rechnet: Schlüssel und Kennung allein aus dem Token.
func beweisDerApp(tok, nonce, kennung, adresse string) (geraet, beweis string) {
	sum := sha256.Sum256([]byte(tok))
	k := store.BeweisKennung(sum[:])
	return hex.EncodeToString(k[:]), BeweisRechnen(sum[:], nonce, kennung, adresse)
}

func TestHalloBeweis(t *testing.T) {
	t.Setenv("BOBCINE_HOSTS", "")
	beweisTaktLeeren()
	t.Cleanup(beweisTaktLeeren)
	h := newHarness(t)
	h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"kino.example.ch"}`, h.tok)
	kennung := h.api.serverKennung(t.Context())
	if !gueltigeServerKennung(kennung) {
		t.Fatalf("Kennung %q", kennung)
	}
	hd := h.api.Handler()

	// Von unterwegs unter der eigenen Adresse: der echte Beweis.
	n := beweisNonce(t)
	geraet, soll := beweisDerApp(h.tok, n, kennung, "https://kino.example.ch")
	code, ist := beweisFrage(hd, "kino.example.ch", "203.0.113.9:1", beweisBody(n, geraet, "https://kino.example.ch"))
	if code != 200 || ist != soll {
		t.Fatalf("eigene Adresse von aussen: %d %q, erwartet %q", code, ist, soll)
	}

	// Ein falscher Server reicht die Frage weiter, mit seiner eigenen
	// Adresse: Der echte rechnet dafür keinen Beweis.
	n = beweisNonce(t)
	_, soll = beweisDerApp(h.tok, n, kennung, "https://kino-boese.example")
	code, ist = beweisFrage(hd, "kino.example.ch", "203.0.113.66:1", beweisBody(n, geraet, "https://kino-boese.example"))
	if code != 200 || ist == "" || ist == soll {
		t.Fatalf("fremde Adresse bekam einen Beweis: %d %q", code, ist)
	}
	// Auch nicht, wenn er die Frage von zu Hause aus weiterreicht.
	code, ist = beweisFrage(hd, "192.168.1.5:8097", "192.168.1.66:1", beweisBody(n, geraet, "https://kino-boese.example"))
	if code != 200 || ist == soll {
		t.Fatalf("fremde Adresse von zu Hause: %d %q", code, ist)
	}
	// Eine http-Adresse mit öffentlicher IP oder öffentlichem Namen gilt
	// auch zu Hause nicht.
	for _, a := range []string{"http://203.0.113.66:8097", "http://kino.boese.box", "http://kino-boese.example"} {
		_, soll = beweisDerApp(h.tok, n, kennung, a)
		if _, ist = beweisFrage(hd, "192.168.1.5:8097", "192.168.1.66:1", beweisBody(n, geraet, a)); ist == soll {
			t.Fatalf("%s bekam zu Hause einen Beweis", a)
		}
	}

	// Zu Hause unter der Adresse im Heimnetz: echt.
	n = beweisNonce(t)
	_, soll = beweisDerApp(h.tok, n, kennung, "http://192.168.1.5:8097")
	if code, ist = beweisFrage(hd, "192.168.1.5:8097", "192.168.1.20:1", beweisBody(n, geraet, "http://192.168.1.5:8097")); code != 200 || ist != soll {
		t.Fatalf("zu Hause: %d %q", code, ist)
	}
	// Dieselbe Adresse von aussen gefragt: nicht.
	if _, ist = beweisFrage(hd, "192.168.1.5:8097", "203.0.113.9:1", beweisBody(n, geraet, "http://192.168.1.5:8097")); ist == soll {
		t.Fatal("Heimnetz-Adresse bekam von aussen einen Beweis")
	}

	// Über den Vermittler (VonAussen) unter der eigenen Adresse: echt.
	n = beweisNonce(t)
	_, soll = beweisDerApp(h.tok, n, kennung, "https://kino.example.ch")
	if code, ist = beweisFrage(VonAussen(hd), "kino.example.ch", "192.168.1.20:1", beweisBody(n, geraet, "https://kino.example.ch")); code != 200 || ist != soll {
		t.Fatalf("Vermittler: %d %q", code, ist)
	}

	// Unbekanntes Gerät: dieselbe Form, aber kein Beweis.
	n = beweisNonce(t)
	fremd := sha256.Sum256([]byte("kein token"))
	fk := store.BeweisKennung(fremd[:])
	_, soll = beweisDerApp("kein token", n, kennung, "https://kino.example.ch")
	code, ist = beweisFrage(hd, "kino.example.ch", "203.0.113.9:1", beweisBody(n, hex.EncodeToString(fk[:]), "https://kino.example.ch"))
	if code != 200 || len(ist) != 43 || ist == soll {
		t.Fatalf("unbekanntes Gerät: %d %q", code, ist)
	}

	// Abgemeldet: Der Beweis gilt nicht mehr.
	h.do("POST", "/api/v1/me/sign-out-everywhere", `{}`, h.tok)
	n = beweisNonce(t)
	_, soll = beweisDerApp(h.tok, n, kennung, "https://kino.example.ch")
	if _, ist = beweisFrage(hd, "kino.example.ch", "203.0.113.9:1", beweisBody(n, geraet, "https://kino.example.ch")); ist == soll {
		t.Fatal("abgemeldetes Gerät bekam einen Beweis")
	}
}

// Eine http-Adresse im VPN: Der Beweis gilt nur für Anfragen aus dem VPN oder
// von zu Hause. Wer ihn über das Internet, einen Proxy oder den Vermittler
// holt, sitzt im fremden WLAN unter derselben Adresse und reicht ihn weiter.
func TestBeweisImVPNNichtAusDemInternet(t *testing.T) {
	beweisTaktLeeren()
	t.Cleanup(beweisTaktLeeren)
	h := fernHarness(t, "kino.example")
	const vpn = "http://10.8.0.1:8097"
	h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"`+vpn+`"}`, h.tok)
	kennung := h.api.serverKennung(t.Context())
	hd := h.api.Handler()
	frage := func(hd http.Handler, von string, kopf map[string]string) bool {
		t.Helper()
		n := beweisNonce(t)
		geraet, soll := beweisDerApp(h.tok, n, kennung, vpn)
		r := httptest.NewRequest("POST", "/api/v1/hello/beweis", strings.NewReader(beweisBody(n, geraet, vpn)))
		r.Host, r.RemoteAddr = "kino.example:8097", von+":1"
		for k, v := range kopf {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		hd.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("von %s: %d %s", von, w.Code, w.Body)
		}
		return strings.Contains(w.Body.String(), soll)
	}
	for _, von := range []string{"10.8.0.7", "100.64.3.4", daheim} {
		if !frage(hd, von, nil) {
			t.Errorf("von %s: kein Beweis", von)
		}
	}
	if frage(hd, draussen, nil) {
		t.Error("aus dem Internet: Beweis für die Adresse im VPN")
	}
	if frage(hd, "192.168.1.9", map[string]string{"X-Forwarded-For": draussen, "X-Forwarded-Proto": "https"}) {
		t.Error("über einen Reverse-Proxy: Beweis für die Adresse im VPN")
	}
	if !frage(hd, "127.0.0.1", map[string]string{"X-Forwarded-For": "100.64.3.4", "X-Forwarded-Proto": "http"}) {
		t.Error("über den Proxy des VPN: kein Beweis")
	}
	if frage(VonAussen(hd), "127.0.0.1", nil) {
		t.Error("über den Vermittler: Beweis für die Adresse im VPN")
	}
}

// Kaputte Anfragen: 400, nichts gerechnet.
func TestHalloBeweisPrueftAnfrage(t *testing.T) {
	beweisTaktLeeren()
	t.Cleanup(beweisTaktLeeren)
	h := newHarness(t)
	hd := h.api.Handler()
	gut := beweisNonce(t)
	kurz := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	lang := base64.RawURLEncoding.EncodeToString(make([]byte, 33))
	mitRand := base64.URLEncoding.EncodeToString(make([]byte, 32))
	for name, body := range map[string]string{
		"kurz":         beweisBody(kurz, "0011223344556677", "http://192.168.1.5"),
		"lang":         beweisBody(lang, "0011223344556677", "http://192.168.1.5"),
		"aufgefuellt":  beweisBody(mitRand, "0011223344556677", "http://192.168.1.5"),
		"kein base64":  beweisBody(strings.Repeat("!", 43), "0011223344556677", "http://192.168.1.5"),
		"geraet kurz":  beweisBody(gut, "00112233", "http://192.168.1.5"),
		"geraet gross": beweisBody(gut, "00112233445566AA", "http://192.168.1.5"),
		"geraet hex":   beweisBody(gut, "zz11223344556677", "http://192.168.1.5"),
		"ohne adresse": beweisBody(gut, "0011223344556677", ""),
		"adresse lang": beweisBody(gut, "0011223344556677", "http://"+strings.Repeat("a", 300)),
		"fremdes feld": `{"nonce":"` + gut + `","geraet":"0011223344556677","adresse":"http://x","token":"x"}`,
		"kein json":    `nonce=1`,
	} {
		if code, _ := beweisFrage(hd, "192.168.1.5", "192.168.1.20:1", body); code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}
}

// Gebremst je Absender zu Hause; ein anderer Absender ist frei.
func TestHalloBeweisBremse(t *testing.T) {
	beweisTaktLeeren()
	t.Cleanup(beweisTaktLeeren)
	h := newHarness(t)
	hd := h.api.Handler()
	body := beweisBody(beweisNonce(t), "0011223344556677", "http://192.168.1.5")
	for i := 0; i < beweisJeFenster; i++ {
		if code, _ := beweisFrage(hd, "192.168.1.5", "192.168.1.30:1", body); code != 200 {
			t.Fatalf("Anfrage %d: %d", i, code)
		}
	}
	if code, _ := beweisFrage(hd, "192.168.1.5", "192.168.1.30:1", body); code != http.StatusTooManyRequests {
		t.Fatalf("nach %d Anfragen: %d", beweisJeFenster, code)
	}
	if code, _ := beweisFrage(hd, "192.168.1.5", "192.168.1.31:1", body); code != 200 {
		t.Fatalf("anderer Absender: %d", code)
	}
	// Nach dem Fenster ist der erste wieder frei.
	if !beweisErlaubt("quelle:x", time.Now().Add(-2*beweisFenster)) || !beweisErlaubt("quelle:x", time.Now()) {
		t.Fatal("Fenster läuft nicht ab")
	}
}

// Flutet ein Fremder die Adresse von aussen, bleibt die gemeinsame Grenze
// für unbekannte Geräte zu — ein bekanntes Gerät bekommt seinen Beweis
// trotzdem, je Gerät gebremst.
func TestHalloBeweisFlutVonAussen(t *testing.T) {
	t.Setenv("BOBCINE_HOSTS", "")
	beweisTaktLeeren()
	t.Cleanup(beweisTaktLeeren)
	h := newHarness(t)
	h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"kino.example.ch"}`, h.tok)
	kennung := h.api.serverKennung(t.Context())
	hd := h.api.Handler()
	fremd := beweisBody(beweisNonce(t), "0011223344556677", "https://kino.example.ch")
	for i := 0; i < beweisAussenFenster; i++ {
		if code, _ := beweisFrage(hd, "kino.example.ch", "203.0.113.66:1", fremd); code != 200 {
			t.Fatalf("Anfrage %d: %d", i, code)
		}
	}
	if code, _ := beweisFrage(hd, "kino.example.ch", "198.51.100.7:1", fremd); code != http.StatusTooManyRequests {
		t.Fatalf("unbekanntes Gerät nach der Flut: %d", code)
	}
	for i := 0; i < beweisJeFenster; i++ {
		n := beweisNonce(t)
		geraet, soll := beweisDerApp(h.tok, n, kennung, "https://kino.example.ch")
		code, ist := beweisFrage(hd, "kino.example.ch", "203.0.113.9:1", beweisBody(n, geraet, "https://kino.example.ch"))
		if code != 200 || ist != soll {
			t.Fatalf("bekanntes Gerät während der Flut, Anfrage %d: %d", i, code)
		}
	}
	n := beweisNonce(t)
	geraet, _ := beweisDerApp(h.tok, n, kennung, "https://kino.example.ch")
	if code, _ := beweisFrage(hd, "kino.example.ch", "203.0.113.9:1", beweisBody(n, geraet, "https://kino.example.ch")); code != http.StatusTooManyRequests {
		t.Fatalf("bekanntes Gerät ohne eigene Grenze: %d", code)
	}
}

// Viele gleichzeitig: keine Wettläufe in der Bremse (go test -race).
func TestHalloBeweisGleichzeitig(t *testing.T) {
	beweisTaktLeeren()
	t.Cleanup(beweisTaktLeeren)
	h := newHarness(t)
	hd := h.api.Handler()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := beweisBody(beweisNonce(t), "0011223344556677", "http://192.168.1.5")
			beweisFrage(hd, "192.168.1.5", "192.168.1.40:1", body)
		}()
	}
	wg.Wait()
}

// Ohne Pro ist der Weg über den Vermittler zu — der Beweis aber nicht:
// Sonst sagte die App „anderer Server" statt „braucht Pro".
func TestHalloBeweisOhnePro(t *testing.T) {
	t.Setenv("BOBCINE_HOSTS", "")
	beweisTaktLeeren()
	t.Cleanup(beweisTaktLeeren)
	h := newHarness(t)
	h.do("PUT", "/api/v1/admin/remote/adresse", `{"adresse":"kino.example.ch"}`, h.tok)
	body := beweisBody(beweisNonce(t), "0011223344556677", "https://kino.example.ch")
	code, ist := beweisFrage(VonAussen(h.api.NurMitPro(h.api.Handler())), "kino.example.ch", "192.168.1.20:1", body)
	if code != 200 || ist == "" {
		t.Fatalf("ohne Pro: %d %q", code, ist)
	}
}

func TestHeimischerHost(t *testing.T) {
	for host, soll := range map[string]bool{
		"192.168.1.5": true, "10.0.0.1": true, "172.16.3.4": true, "127.0.0.1": true, "[fd00::1]": true,
		"fe80::1": true, "nas": true, "nas.local": true, "nas.fritz.box": true, "nas.home.arpa": true,
		"localhost": true, "NAS.LOCAL.": true,
		"203.0.113.7": false, "8.8.8.8": false, "2001:db8::1": false, "kino.box": false,
		"kino.example.ch": false, "": false, "name.synology.me": false,
	} {
		if heimischerHost(host) != soll {
			t.Errorf("%q: %v", host, !soll)
		}
	}
}

// Derselbe Testwert steht in den Tests der Apps (Android, Apple, Windows):
// Alle rechnen den Beweis genau gleich.
func TestBeweisTestwert(t *testing.T) {
	k := sha256.Sum256([]byte("TOK"))
	g := store.BeweisKennung(k[:])
	if hex.EncodeToString(g[:]) != "07d76087f29916ff" {
		t.Fatalf("Gerät %x", g)
	}
	b := BeweisRechnen(k[:], strings.Repeat("A", 43), "0123456789abcdef01234567", "https://kino.example.ch")
	if b != "MuE31DfpEZxTLDw5fr6a5dmJr1yrU2rNTLcT23wkQZ0" {
		t.Fatalf("Beweis %s", b)
	}
}
