// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Das eigene Zertifikat eines Bobcine-Servers.
//
// Seit 0.1.72 spricht Bobcine auch ohne Reverse-Proxy HTTPS, mit einem
// selbst ausgestellten Zertifikat. Windows kennt es nicht — und das ist
// gut so: Blind vertraut wird ihm nie. Die App sieht es sich beim ersten
// Verbinden an, schickt dabei nichts Geheimes und verlangt den Beweis v2
// (aussenweg.go), der genau dieses Zertifikat einschliesst. Gelingt er, gilt
// für diese Adresse ab dann dieses eine Zertifikat und kein anderes — für
// die Web-App (fenster_windows.go), Downloads, Poster und den Player.
//
// libmpv prüft über Schannel und kennt keine Ausnahme für ein einzelnes
// Zertifikat. Ganz ohne Prüfung ginge das Token an jeden, der sich
// dazwischenstellt. Darum spielt es in diesem Fall von einer Adresse auf
// diesem Rechner (Durchreiche), und die App holt den Film selbst — wie die
// Apps für iPhone und Mac.

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

var errAnderesZertifikat = errors.New("ein anderes Zertifikat als das geprüfte")

// vertraut: „host:port" → SHA-256 des Zertifikats, das dort den Beweis
// erbracht hat. Nur für diese Sitzung; nach jedem Start wird neu geprüft.
var vertraut = struct {
	sync.Mutex
	abdruck map[string]string
	durch   map[string]*durchreiche
}{abdruck: map[string]string{}, durch: map[string]*durchreiche{}}

func zielVon(adresse string) string {
	u, err := url.Parse(adresse)
	if err != nil {
		return ""
	}
	return hostMitPort(u)
}

// vertrauen nagelt das Zertifikat einer Adresse fest; leer: ab jetzt wieder
// die gewöhnliche Prüfung.
func vertrauen(adresse, abdruck string) {
	z := zielVon(adresse)
	vertraut.Lock()
	defer vertraut.Unlock()
	if abdruck == "" {
		delete(vertraut.abdruck, z)
	} else {
		vertraut.abdruck[z] = abdruck
	}
}

func vertrauterAbdruck(ziel string) string {
	vertraut.Lock()
	defer vertraut.Unlock()
	return vertraut.abdruck[strings.ToLower(ziel)]
}

func abdruckVon(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// zertifikatPasst: Ist das PEM-Zertifikat, das WebView2 für adresse
// beanstandet, genau das geprüfte?
func zertifikatPasst(adresse, pemText string) bool {
	soll := vertrauterAbdruck(zielVon(adresse))
	b, _ := pem.Decode([]byte(pemText))
	return soll != "" && b != nil && b.Type == "CERTIFICATE" && abdruckVon(b.Bytes) == soll
}

// systemPrueft: die gewöhnliche Prüfung für einen Namen.
func systemPrueft(cs tls.ConnectionState, name string) error {
	if len(cs.PeerCertificates) == 0 {
		return errAnderesZertifikat
	}
	dazu := x509.NewCertPool()
	for _, c := range cs.PeerCertificates[1:] {
		dazu.AddCert(c)
	}
	_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{DNSName: name, Intermediates: dazu})
	return err
}

// tlsWaehlen verbindet mit ziel und lässt pruefen über das Zertifikat
// entscheiden, bevor ein Byte der Anfrage hinausgeht.
func tlsWaehlen(ctx context.Context, netz, ziel string, pruefen func(tls.ConnectionState, string) error) (net.Conn, error) {
	host, _, err := net.SplitHostPort(ziel)
	if err != nil {
		return nil, err
	}
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: &tls.Config{
		ServerName: host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, // geprüft wird in VerifyConnection, immer
		VerifyConnection: func(cs tls.ConnectionState) error { return pruefen(cs, host) },
	}}
	return d.DialContext(ctx, netz, ziel)
}

// mitVertrauen macht aus t einen Transport, der für geprüfte Adressen genau
// deren Zertifikat verlangt und sonst wie üblich prüft.
func mitVertrauen(t *http.Transport) *http.Transport {
	t.DialTLSContext = func(ctx context.Context, netz, ziel string) (net.Conn, error) {
		return tlsWaehlen(ctx, netz, ziel, func(cs tls.ConnectionState, host string) error {
			if soll := vertrauterAbdruck(ziel); soll != "" {
				if len(cs.PeerCertificates) == 0 || abdruckVon(cs.PeerCertificates[0].Raw) != soll {
					return errAnderesZertifikat
				}
				return nil
			}
			if err := systemPrueft(cs, host); err != nil {
				return &tls.CertificateVerificationError{Err: err}
			}
			return nil
		})
	}
	return t
}

// netzClient: der Client für alles, was die App selbst beim Server holt.
func netzClient(frist time.Duration) *http.Client {
	return &http.Client{Timeout: frist, Transport: mitVertrauen(http.DefaultTransport.(*http.Transport).Clone())}
}

// probe: ein Client für genau eine Prüfung (/hello und der Beweis). Er
// nimmt jedes Zertifikat an und merkt sich das erste; ein anderes danach
// bricht ab. Mit ihm geht nie etwas Geheimes hinaus.
type probe struct {
	*http.Client
	mu      sync.Mutex
	abdruck string
	gueltig bool // das System nimmt es für diesen Namen an
}

func neueProbe() *probe {
	p := &probe{}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialTLSContext = func(ctx context.Context, netz, ziel string) (net.Conn, error) {
		return tlsWaehlen(ctx, netz, ziel, func(cs tls.ConnectionState, host string) error {
			if len(cs.PeerCertificates) == 0 {
				return errAnderesZertifikat
			}
			a := abdruckVon(cs.PeerCertificates[0].Raw)
			gueltig := systemPrueft(cs, host) == nil
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.abdruck != "" && p.abdruck != a {
				return errAnderesZertifikat
			}
			p.abdruck, p.gueltig = a, gueltig
			return nil
		})
	}
	p.Client = &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return p
}

func (p *probe) zertifikat() (abdruck string, gueltig bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.abdruck, p.gueltig
}

// ---------------------------------------------------------------- Durchreiche

// durchreiche reicht den Strom eines Servers mit festgenageltem Zertifikat an
// libmpv durch: http://127.0.0.1:PORT/api/v1/stream/… → https://server/….
// Erreichbar nur von diesem Rechner, nur für Ströme, und ohne das Token im
// Kopf der Anfrage gibt der Server nichts her.
type durchreiche struct {
	ursprung string
	abdruck  string
	srv      *http.Server
}

// playerUrsprung: woher libmpv den Film holt — vom Server selbst oder, bei
// einem festgenagelten Zertifikat, über die Durchreiche.
func playerUrsprung(ursprung string) (string, error) {
	soll := vertrauterAbdruck(zielVon(ursprung))
	if soll == "" {
		return ursprung, nil
	}
	vertraut.Lock()
	defer vertraut.Unlock()
	if d := vertraut.durch[ursprung]; d != nil {
		if d.abdruck == soll {
			return d.ursprung, nil
		}
		_ = d.srv.Close()
	}
	d, err := neueDurchreiche(ursprung, soll)
	if err != nil {
		return "", err
	}
	vertraut.durch[ursprung] = d
	return d.ursprung, nil
}

func neueDurchreiche(ursprung, abdruck string) (*durchreiche, error) {
	ziel, err := url.Parse(ursprung)
	if err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	hier := l.Addr().String()
	t := mitVertrauen(http.DefaultTransport.(*http.Transport).Clone())
	t.DisableCompression = true // Bereiche und Längen bleiben, wie sie sind
	weiter := &httputil.ReverseProxy{
		Transport:     t,
		FlushInterval: -1,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(ziel)
			r.Out.Host = ziel.Host
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusBadGateway) },
	}
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Nur, was mpv holt, und nur unter genau dieser Adresse: Eine
		// Webseite, die ihren Namen auf 127.0.0.1 umbiegt, bleibt draussen.
		if r.Host != hier || r.Method != http.MethodGet && r.Method != http.MethodHead ||
			!pfadMuster.MatchString(r.URL.Path) || strings.Contains(r.URL.Path, "..") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		weiter.ServeHTTP(w, r)
	})}
	go func() { _ = srv.Serve(l) }()
	return &durchreiche{ursprung: "http://" + hier, abdruck: abdruck, srv: srv}, nil
}
