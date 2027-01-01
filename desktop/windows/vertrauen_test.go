// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Derselbe Testwert wie in server/internal/api/fern_direkt_test.go.
func TestBeweis2Testwert(t *testing.T) {
	if b := beweisRechnen2(beweisSchluesselAus("bob_test"), strings.Repeat("A", 43), "0123456789abcdef01234567",
		"https://name.example:8097", strings.Repeat("a", 64)); b != "Rr6SNPqH1ysTzKvi1zwI6ozCSPd4xZgghukF9rbhE0c" {
		t.Error(b)
	}
}

// eigenerServer: Bobcine ab 0.1.72 mit selbst ausgestelltem Zertifikat.
func eigenerServer(t *testing.T, kennung string) (s *httptest.Server, tokens *atomic.Int64) {
	t.Helper()
	tokens = &atomic.Int64{}
	s = httptest.NewUnstartedServer(nil)
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			tokens.Add(1)
		}
		switch {
		case r.URL.Path == "/api/v1/hello":
			fmt.Fprint(w, `{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"unterwegs":true,"kennung":"`+kennung+`"}`)
		case r.URL.Path == "/api/v1/hello/beweis":
			var f struct {
				Nonce, Geraet, Adresse string
				V                      int
			}
			_ = json.NewDecoder(r.Body).Decode(&f)
			k := beweisSchluesselAus(testToken)
			b := beweisRechnen(k, f.Nonce, kennung, f.Adresse)
			if f.V == 2 {
				b = beweisRechnen2(k, f.Nonce, kennung, f.Adresse, abdruckVon(s.Certificate().Raw))
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"beweis": b})
		case strings.HasPrefix(r.URL.Path, "/api/v1/stream/"):
			http.ServeContent(w, r, "film.mp4", time.Time{}, strings.NewReader("0123456789"))
		default:
			http.NotFound(w, r)
		}
	})
	s.Config.ErrorLog = nil
	s.StartTLS()
	t.Cleanup(s.Close)
	return s, tokens
}

// stummerPort nimmt Verbindungen an und sagt nie etwas — wie ein Router, der
// Pakete verwirft.
func stummerPort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l.Addr().String()
}

func appMitWegen(t *testing.T, heim, kennung string, wege ...string) (*App, Server) {
	t.Helper()
	app, _ := NeueApp(&attrappe{}, t.TempDir(), t.TempDir())
	s, err := app.liste.Merken(Server{Adresse: heim, Name: "NAS", WegeAussen: strings.Join(wege, " "), Kennung: kennung})
	if err != nil {
		t.Fatal(err)
	}
	app.BeweisMerken(heim+"/", testToken)
	t.Cleanup(func() {
		for _, w := range wege {
			vertrauen(w, "")
		}
	})
	return app, s
}

// Der Aufbau des Besitzers: 443 und zu Hause verwerfen alles, 8097 antwortet
// mit dem eigenen Zertifikat.
func TestEigenesZertifikatMitStummen(t *testing.T) {
	echt, tokens := eigenerServer(t, "k-echt")
	app, s := appMitWegen(t, "http://"+stummerPort(t), "k-echt", "https://"+stummerPort(t), echt.URL)
	beginn := time.Now()
	ziel, aussen, fehler := app.wegWaehlen(context.Background(), s)
	if ziel != echt.URL || !aussen || fehler != "" {
		t.Fatalf("%s %v %q", ziel, aussen, fehler)
	}
	if d := time.Since(beginn); d > 2*time.Second {
		t.Errorf("dauerte %v", d)
	}
	if n := tokens.Load(); n != 0 {
		t.Errorf("%d Anfragen mit Token während der Prüfung", n)
	}
	if u, _ := url.Parse(echt.URL + "/"); app.Wohin(u.String()) != WegErlauben {
		t.Error("die bewiesene Adresse gehört nicht zum Server")
	}
	if x, _ := app.liste.finde(s.ID); x.Zertifikat != abdruckVon(echt.Certificate().Raw) {
		t.Errorf("Zertifikat nicht gemerkt: %q", x.Zertifikat)
	}
	// Danach sprechen die Clients der App mit genau diesem Zertifikat …
	resp, err := netzClient(5 * time.Second).Get(echt.URL + "/api/v1/hello")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp, err = app.dl.http.Get(echt.URL + "/api/v1/hello")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	text := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: echt.Certificate().Raw}))
	if !zertifikatPasst(echt.URL+"/titel/1?x=2", text) {
		t.Error("das Fenster lehnte das geprüfte Zertifikat ab")
	}
	// … und mit keinem anderen.
	if zertifikatPasst("https://127.0.0.1:1/", text) || zertifikatPasst(echt.URL, "") || zertifikatPasst(echt.URL, "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n") {
		t.Error("das Fenster nähme ein fremdes Zertifikat an")
	}
	vertrauen(echt.URL, strings.Repeat("0", 64))
	if _, err := netzClient(5 * time.Second).Get(echt.URL + "/api/v1/hello"); err == nil {
		t.Error("anderes Zertifikat angenommen")
	}
	vertrauen(echt.URL, "")
	if _, err := netzClient(5 * time.Second).Get(echt.URL + "/api/v1/hello"); err == nil {
		t.Error("ohne Beweis angenommen")
	}
}

// Jemand sitzt dazwischen, zeigt ein eigenes Zertifikat und reicht alles an den
// echten Server durch. v1 merkte das nicht; v2 schon.
func TestMittelsmannBekommtNichts(t *testing.T) {
	echt, tokens := eigenerServer(t, "k-echt")
	ziel, _ := url.Parse(echt.URL)
	durch := httputil.NewSingleHostReverseProxy(ziel)
	durch.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	dazwischen := httptest.NewUnstartedServer(durch)
	dazwischen.TLS = &tls.Config{Certificates: []tls.Certificate{anderesZertifikat(t)}}
	dazwischen.StartTLS()
	defer dazwischen.Close()
	app, s := appMitWegen(t, "http://"+stummerPort(t), "k-echt", dazwischen.URL)
	adr, aussen, fehler := app.wegWaehlen(context.Background(), s)
	if aussen || adr == dazwischen.URL || fehler != fehlerAndererServer {
		t.Fatalf("%s %v %q", adr, aussen, fehler)
	}
	if tokens.Load() != 0 || vertrauterAbdruck(zielVon(dazwischen.URL)) != "" {
		t.Error("dem Mittelsmann vertraut")
	}
}

// Nichts antwortet: Nach wegFrist steht das fest.
func TestNichtsAntwortetEndetBald(t *testing.T) {
	app, s := appMitWegen(t, "http://"+stummerPort(t), "k-echt", "https://"+stummerPort(t), "https://"+stummerPort(t))
	beginn := time.Now()
	if _, aussen, fehler := app.wegWaehlen(context.Background(), s); aussen || fehler != fehlerErreichbar {
		t.Errorf("%v %q", aussen, fehler)
	}
	if d := time.Since(beginn); d > wegFrist+time.Second {
		t.Errorf("dauerte %v", d)
	}
	if err := app.erreichbar(context.Background(), s); fehlerCode(err) != fehlerErreichbar {
		t.Errorf("erreichbar: %v", err)
	}
}

// Die Durchreiche für libmpv: der Strom ja, mit Bereich; alles andere nein.
func TestDurchreiche(t *testing.T) {
	echt, tokens := eigenerServer(t, "k-echt")
	if u, err := playerUrsprung(echt.URL); err != nil || u != echt.URL {
		t.Fatalf("ohne festgenageltes Zertifikat direkt: %s %v", u, err)
	}
	vertrauen(echt.URL, abdruckVon(echt.Certificate().Raw))
	defer vertrauen(echt.URL, "")
	hier, err := playerUrsprung(echt.URL)
	if err != nil || !strings.HasPrefix(hier, "http://127.0.0.1:") {
		t.Fatalf("%s %v", hier, err)
	}
	if nochmal, _ := playerUrsprung(echt.URL); nochmal != hier {
		t.Error("jedes Mal eine neue Durchreiche")
	}
	adresse, err := (&PlayerAuftrag{Pfad: "/api/v1/stream/f_1"}).Adresse(hier)
	if err != nil {
		t.Fatal(err)
	}
	holen := func(adresse, host string) (int, string) {
		req, _ := http.NewRequest("GET", adresse, nil)
		req.Header.Set("Authorization", "Bearer x12345678")
		req.Header.Set("Range", "bytes=2-4")
		if host != "" {
			req.Host = host
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if st, b := holen(adresse, ""); st != 206 || b != "234" || tokens.Load() != 1 {
		t.Errorf("Strom: %d %q", st, b)
	}
	for _, f := range [][2]string{{hier + "/api/v1/hello", ""}, {hier + "/", ""}, {hier + "/api/v1/stream/../me", ""}, {adresse, "evil.example"}} {
		if st, _ := holen(f[0], f[1]); st != 403 {
			t.Errorf("%v: %d", f, st)
		}
	}
	// Steht dort plötzlich ein anderer Server, kommt nichts durch.
	vertrauen(echt.URL, strings.Repeat("0", 64))
	if st, _ := holen(adresse, ""); st != 502 && st != 206 {
		t.Errorf("anderes Zertifikat: %d", st)
	}
	if neu, _ := playerUrsprung(echt.URL); neu == hier {
		t.Error("alte Durchreiche für ein neues Zertifikat")
	}
}

func TestWegeVomServer(t *testing.T) {
	if w := wegeSaubern([]string{"https://Kino.example:8097", "http://kino.example", "http://100.101.1.2:8097", "http://nas.tail.ts.net:8097",
		"https://kino.example:8097", "https://u@kino.example", "javascript:x"}); w != "https://kino.example:8097 http://100.101.1.2:8097 http://nas.tail.ts.net:8097" {
		t.Errorf("%q", w)
	}
	app, s := appMitWegen(t, "http://nas:8097", "k", "https://alt.example")
	nennen := func(json string) Server {
		h := helloServer(t, `{"server":"Lumen","version":"1","kennung":"k"`+json+`}`, 200)
		g, err := hallo(context.Background(), h.Client(), h.URL)
		if err != nil {
			t.Fatal(err)
		}
		_ = app.liste.VomServer(s.ID, g)
		x, _ := app.liste.finde(s.ID)
		return x
	}
	if x := nennen(`,"unterwegs":true`); x.WegeAussen != "https://alt.example" {
		t.Errorf("von unterwegs vergessen: %+v", x)
	}
	if x := nennen(`,"adresseAussen":"https://a.example:8097","adressenAussen":["https://a.example:8097","https://a.example"]`); len(aussenWege(x)) != 2 {
		t.Errorf("neue Liste: %+v", x)
	}
	if x := nennen(`,"adressenAussen":[]`); aussenWeg(x) != "" {
		t.Errorf("abgeschaltet: %+v", x)
	}
}

// anderesZertifikat: selbst ausgestellt, wie es jeder kann.
func anderesZertifikat(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	v := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	der, err := x509.CreateCertificate(rand.Reader, v, v, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
