// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package eingang

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/cert"
)

// beide startet HTTP und HTTPS an einem Port.
func beide(t testing.TB, h http.Handler, g Grenzen) (*Teiler, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	zert, _, err := cert.Laden("", "", t.TempDir(), []string{"localhost"})
	if err != nil {
		t.Fatal(err)
	}
	tl := Neu(l, g)
	stumm := log.New(io.Discard, "", 0)
	a := &http.Server{Handler: h, ReadHeaderTimeout: 2 * time.Second, ErrorLog: stumm}
	b := &http.Server{Handler: h, ReadHeaderTimeout: 2 * time.Second, ErrorLog: stumm,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{zert}, MinVersion: tls.VersionTLS12}}
	go func() { _ = a.Serve(tl.HTTP()) }()
	go func() { _ = b.ServeTLS(tl.TLS(), "", "") }()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	return tl, l.Addr().String()
}

func client(h2 bool) *http.Client {
	return &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{ForceAttemptHTTP2: h2,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
}

func holen(t *testing.T, c *http.Client, url string) (*http.Response, string) {
	t.Helper()
	r, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return r, string(b)
}

// Ein Port, beide Sprachen — auch HTTP/2, und die Anfrage weiss, was sie ist.
func TestEinPortFuerBeides(t *testing.T) {
	_, adr := beide(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "tls=%v proto=%d", r.TLS != nil, r.ProtoMajor)
	}), Grenzen{})
	for _, f := range []struct {
		url  string
		h2   bool
		soll string
	}{{"http://", false, "tls=false proto=1"}, {"https://", false, "tls=true proto=1"}, {"https://", true, "tls=true proto=2"}} {
		if _, b := holen(t, client(f.h2), f.url+adr); b != f.soll {
			t.Errorf("%s h2=%v: %q, soll %q", f.url, f.h2, b, f.soll)
		}
	}
}

// Was weder HTTP noch TLS ist, bekommt eine Absage und hängt nicht; ein
// halber TLS-Anfang wird nie als HTTP gelesen.
func TestVerwechslung(t *testing.T) {
	gesehen := make(chan string, 8)
	_, adr := beide(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gesehen <- r.URL.Path
	}), Grenzen{Frist: time.Second})
	for name, roh := range map[string][]byte{
		"TLS-Byte, dann HTTP":   append([]byte{0x16}, []byte("GET /geheim HTTP/1.1\r\nHost: x\r\n\r\n")...),
		"SSLv2":                 {0x80, 0x2e, 0x01, 0x03, 0x01},
		"nur ein TLS-Byte":      {0x16},
		"Nullbytes":             make([]byte, 64),
		"HTTP/2 ohne TLS":       []byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"),
		"TLS-Alarm statt Hallo": {0x15, 3, 3, 0, 2, 1, 0},
	} {
		c, err := net.Dial("tcp", adr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = c.Write(roh)
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.Copy(io.Discard, c); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				t.Errorf("%s: nach 5 s noch offen", name)
			}
		}
		c.Close()
	}
	for len(gesehen) > 0 {
		// „PRI *" reicht net/http selbst an den Handler (für h2c), ohne TLS
		// und ohne Pfad — wie schon immer.
		if p := <-gesehen; p != "*" {
			t.Errorf("Unsinn kam als Anfrage %q an", p)
		}
	}
}

// Slowloris vor dem ersten Byte: Schweigende werden getrennt, und während
// viele schweigen, kommen richtige Geräte sofort durch.
func TestSchweigendeHaltenNiemandenAuf(t *testing.T) {
	tl, adr := beide(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "da") }),
		Grenzen{Frist: 1500 * time.Millisecond, MaxWartend: 20})
	var stumm []net.Conn
	for range 100 {
		c, err := net.Dial("tcp", adr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		stumm = append(stumm, c)
	}
	beginn := time.Now()
	for _, s := range []string{"http://", "https://"} {
		if _, b := holen(t, client(false), s+adr); b != "da" {
			t.Fatalf("%q", b)
		}
	}
	if d := time.Since(beginn); d > time.Second {
		t.Errorf("richtige Geräte warteten %v", d)
	}
	tl.mu.Lock()
	n := tl.wartend.Len()
	tl.mu.Unlock()
	if n > 20 {
		t.Errorf("%d warten, erlaubt 20", n)
	}
	for i, c := range stumm {
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		if _, err := c.Read(make([]byte, 1)); err == nil {
			t.Fatal("Antwort ohne Anfrage")
		} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Fatalf("Verbindung %d ist nach der Frist noch offen", i)
		}
	}
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if tl.wartend.Len() != 0 {
		t.Errorf("%d warten noch", tl.wartend.Len())
	}
}

// Je öffentlicher Adresse und zusammen gilt eine Grenze; das Heimnetz zählt
// nicht mit, und nach dem Schliessen ist der Platz wieder frei.
func TestGrenzenFuerFremde(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var von atomic.Value
	tl := Neu(l, Grenzen{JeAdresse: 2, Fremde: 3, einordnen: func(net.Addr) (netip.Addr, bool) {
		a := netip.MustParseAddr(von.Load().(string))
		return a, Oeffentlich(a)
	}})
	defer tl.Close()
	waehlen := func(adr string) net.Conn {
		von.Store(adr)
		c, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		_, _ = c.Write([]byte("G"))
		select {
		case s := <-tl.http.c:
			return s
		case <-time.After(200 * time.Millisecond):
			return nil
		}
	}
	a1, a2 := waehlen("203.0.113.1"), waehlen("203.0.113.1")
	if a1 == nil || a2 == nil {
		t.Fatal("zwei Verbindungen je Adresse sind erlaubt")
	}
	if waehlen("203.0.113.1") != nil {
		t.Error("dritte Verbindung derselben Adresse kam durch")
	}
	if waehlen("203.0.113.2") == nil {
		t.Error("andere Adresse abgewiesen")
	}
	// Voll: Wer am meisten hat, macht Platz — seine älteste geht. Mehr als
	// Fremde werden es nie, und haben alle gleich viel, bleibt es dabei.
	if waehlen("203.0.113.3") == nil {
		t.Error("eine Adresse mit vielen Verbindungen sperrt eine neue aus")
	}
	_ = a1.SetReadDeadline(time.Now().Add(time.Second))
	_, _ = io.ReadFull(a1, make([]byte, 1)) // das „G"
	if _, err := a1.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Errorf("die älteste der grössten Adresse ist noch offen: %v", err)
	}
	if waehlen("203.0.113.4") != nil {
		t.Error("Obergrenze für alle Fremden gilt nicht")
	}
	for range 5 {
		if waehlen("192.168.1.20") == nil {
			t.Error("Gerät zu Hause abgewiesen, weil Fremde alles belegen")
		}
	}
	a1.Close() // schon verdrängt: zählt nicht noch einmal
	if waehlen("203.0.113.4") != nil {
		t.Error("eine verdrängte Verbindung gab beim Schliessen einen zweiten Platz frei")
	}
	a2.Close()
	a2.Close() // doppelt schliessen zählt einmal
	if waehlen("203.0.113.4") == nil {
		t.Error("nach dem Schliessen kein Platz frei")
	}
	// Ausschalten trennt alle Fremden und niemanden zu Hause.
	daheim, fremd := waehlen("192.168.1.21"), waehlen("203.0.113.4")
	if daheim == nil || fremd != nil {
		t.Fatal("Aufbau")
	}
	tl.FremdeTrennen()
	tl.mu.Lock()
	rest := tl.fremde
	tl.mu.Unlock()
	if rest != 0 {
		t.Errorf("%d Fremde sind noch verbunden", rest)
	}
	if _, err := daheim.Write([]byte("x")); err != nil {
		t.Errorf("das Gerät zu Hause wurde mit getrennt: %v", err)
	}
}

func TestFremdeAdresse(t *testing.T) {
	for adr, soll := range map[string]string{
		"203.0.113.7":          "203.0.113.7",
		"::ffff:203.0.113.7":   "203.0.113.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1::",
		"192.168.1.20":         "",
		"::ffff:192.168.1.20":  "",
		"10.1.2.3":             "",
		"172.17.0.1":           "",
		"127.0.0.1":            "",
		"::1":                  "",
		"100.64.0.1":           "",
		"100.127.255.255":      "",
		"100.128.0.1":          "100.128.0.1",
		"fd00::1":              "",
		"fe80::1%eth0":         "",
		"172.32.0.1":           "172.32.0.1",
	} {
		ip := netip.MustParseAddr(adr)
		got, fremd := fremdeAdresse(net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, 1)))
		if fremd != (soll != "") || fremd && got.String() != soll {
			t.Errorf("%s: %v %v, soll %q", adr, got, fremd, soll)
		}
	}
}

// Filme gehen weiter per sendfile hinaus: net/http findet ReadFrom an der
// Verbindung, und was ankommt, stimmt — ganz und in Ausschnitten.
func TestFilmUeberBeide(t *testing.T) {
	var _ io.ReaderFrom = (*leitung)(nil)
	inhalt := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	datei := filepath.Join(t.TempDir(), "film.mp4")
	if err := os.WriteFile(datei, inhalt, 0o600); err != nil {
		t.Fatal(err)
	}
	_, adr := beide(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, datei) }), Grenzen{})
	for _, s := range []string{"http://", "https://"} {
		for _, h2 := range []bool{false, true} {
			if _, b := holen(t, client(h2), s+adr); b != string(inhalt) {
				t.Fatalf("%s h2=%v: %d Bytes, falsch", s, h2, len(b))
			}
			req, _ := http.NewRequest("GET", s+adr, nil)
			req.Header.Set("Range", "bytes=100-199")
			r, err := client(h2).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(r.Body)
			r.Body.Close()
			if r.StatusCode != 206 || !bytes.Equal(b, inhalt[100:200]) {
				t.Fatalf("%s h2=%v Ausschnitt: %d, %d Bytes", s, h2, r.StatusCode, len(b))
			}
		}
	}
}

// „Gemeinsam schauen" übernimmt die Verbindung (Hijack): Auch danach fliesst
// alles in beide Richtungen, über HTTP wie über HTTPS.
func TestUebernommeneVerbindung(t *testing.T) {
	_, adr := beide(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		_, _ = io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: echo\r\nConnection: Upgrade\r\n\r\n")
		for {
			z, err := rw.ReadString('\n')
			if err != nil {
				return
			}
			_, _ = io.WriteString(c, "echo "+z)
		}
	}), Grenzen{})
	for _, mitTLS := range []bool{false, true} {
		c, err := net.Dial("tcp", adr)
		if err != nil {
			t.Fatal(err)
		}
		if mitTLS {
			c = tls.Client(c, &tls.Config{InsecureSkipVerify: true})
		}
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprint(c, "GET /ws HTTP/1.1\r\nHost: x\r\nUpgrade: echo\r\nConnection: Upgrade\r\n\r\neins\n")
		b := bufio.NewReader(c)
		r, err := http.ReadResponse(b, nil)
		if err != nil || r.StatusCode != 101 {
			t.Fatalf("tls=%v: %v %v", mitTLS, r, err)
		}
		fmt.Fprint(c, "zwei\n")
		for _, soll := range []string{"echo eins\n", "echo zwei\n"} {
			if z, err := b.ReadString('\n'); z != soll {
				t.Errorf("tls=%v: %q %v", mitTLS, z, err)
			}
		}
		c.Close()
	}
}

// Herunterfahren: Sind beide Server zu, ist auch der Port frei.
func TestSchliessenGibtDenPortFrei(t *testing.T) {
	tl, adr := beide(t, http.NotFoundHandler(), Grenzen{})
	still, err := net.Dial("tcp", adr)
	if err != nil {
		t.Fatal(err)
	}
	defer still.Close()
	time.Sleep(50 * time.Millisecond)
	_ = tl.HTTP().Close()
	if _, err := client(false).Get("https://" + adr); err != nil {
		t.Errorf("TLS soll noch gehen: %v", err)
	}
	_ = tl.TLS().Close()
	l, err := net.Listen("tcp", adr)
	if err != nil {
		t.Fatalf("Port noch belegt: %v", err)
	}
	l.Close()
	_ = still.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := still.Read(make([]byte, 1)); err == nil {
		t.Error("stille Verbindung blieb offen")
	}
}

// Messung, kein Urteil: dieselbe Datei ohne und mit Teiler.
//
//	go test -bench Durchsatz ./internal/eingang
func BenchmarkDurchsatz(b *testing.B) {
	datei := filepath.Join(b.TempDir(), "film")
	if err := os.WriteFile(datei, make([]byte, 64<<20), 0o600); err != nil {
		b.Fatal(err)
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, datei) })
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	direkt := &http.Server{Handler: h}
	go func() { _ = direkt.Serve(l) }()
	defer direkt.Close()
	_, adr := beide(b, h, Grenzen{})
	for name, url := range map[string]string{"vorher": "http://" + l.Addr().String(), "http": "http://" + adr, "https": "https://" + adr} {
		b.Run(name, func(b *testing.B) {
			c := client(false)
			b.SetBytes(64 << 20)
			for b.Loop() {
				r, err := c.Get(url)
				if err != nil {
					b.Fatal(err)
				}
				_, _ = io.Copy(io.Discard, r.Body)
				r.Body.Close()
			}
		})
	}
}
