// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package portfreigabe

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

// attrappe: ein Router auf 127.0.0.1, der NAT-PMP, PCP und UPnP spricht —
// so weit, wie der Test es einschaltet, und auf Wunsch bösartig.
type attrappe struct {
	t *testing.T

	mu       sync.Mutex
	frei     map[uint16]string // externer Port → „Gerät:Port"
	anfragen []string          // UPnP-Funktionen in der Reihenfolge
	dauer    []string

	pmp      func(frage []byte) [][]byte
	ort      string // LOCATION, leer = die echte
	steuer   string // controlURL
	nurEwig  bool
	absage   int
	extern   string
	xml      string // statt der Beschreibung
	soap     http.HandlerFunc
	r        Router
	httpPort string
}

// einstellen läuft vor dem Start: Danach lesen andere Goroutinen die Felder.
func neueAttrappe(t *testing.T, einstellen ...func(*attrappe)) *attrappe {
	a := &attrappe{t: t, frei: map[uint16]string{}, extern: "203.0.113.9", steuer: "/ctl/IPConn"}
	for _, f := range einstellen {
		f(a)
	}
	srv := httptest.NewServer(http.HandlerFunc(a.http))
	t.Cleanup(srv.Close)
	_, a.httpPort, _ = net.SplitHostPort(srv.Listener.Addr().String())
	ssdp := a.udp(a.ssdpAntwort)
	pmp := a.udp(func(b []byte) [][]byte {
		if a.pmp == nil {
			return nil
		}
		return a.pmp(b)
	})
	lo := netip.MustParseAddr("127.0.0.1")
	a.r = Router{Gateway: lo, Eigene: lo, portPMP: pmp, portSSDP: ssdp}
	return a
}

func (a *attrappe) udp(f func([]byte) [][]byte) uint16 {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { c.Close() })
	go func() {
		b := make([]byte, 2048)
		for {
			n, von, err := c.ReadFromUDP(b)
			if err != nil {
				return
			}
			a.mu.Lock()
			antworten := f(b[:n])
			a.mu.Unlock()
			for _, antwort := range antworten {
				_, _ = c.WriteToUDP(antwort, von)
			}
		}
	}()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Port()
}

func (a *attrappe) ssdpAntwort([]byte) [][]byte {
	ort := a.ort
	if ort == "" {
		ort = "http://127.0.0.1:" + a.httpPort + "/desc.xml"
	}
	if ort == "-" {
		return nil
	}
	return [][]byte{[]byte("HTTP/1.1 200 OK\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\nLOCATION: " + ort + "\r\n\r\n")}
}

func feld(body, name string) string {
	_, rest, _ := strings.Cut(body, "<"+name+">")
	v, _, _ := strings.Cut(rest, "</"+name+">")
	return v
}

func (a *attrappe) http(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/desc.xml" {
		if a.xml != "" {
			_, _ = io.WriteString(w, a.xml)
			return
		}
		fmt.Fprintf(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>
<deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:Layer3Forwarding:1</serviceType><controlURL>/l3</controlURL></service></serviceList>
<deviceList><device><deviceList><device><serviceList><service>
<serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>%s</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`, a.steuer)
		return
	}
	if a.soap != nil {
		a.soap(w, r)
		return
	}
	b, _ := io.ReadAll(r.Body)
	body := string(b)
	_, was, _ := strings.Cut(strings.Trim(r.Header.Get("SOAPAction"), `"`), "#")
	a.mu.Lock()
	defer a.mu.Unlock()
	a.anfragen = append(a.anfragen, was)
	fehler := func(n int) {
		w.WriteHeader(500)
		fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><s:Fault><detail><UPnPError><errorCode>%d</errorCode></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, n)
	}
	antwort := func(innen string) {
		fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><u:%sResponse xmlns:u="y">%s</u:%sResponse></s:Body></s:Envelope>`, was, innen, was)
	}
	var port uint16
	_, _ = fmt.Sscan(feld(body, "NewExternalPort"), &port)
	switch was {
	case "GetExternalIPAddress":
		antwort("<NewExternalIPAddress>" + a.extern + "</NewExternalIPAddress>")
	case "GetSpecificPortMappingEntry":
		wem, da := a.frei[port]
		if !da {
			fehler(714)
			return
		}
		g, p, _ := strings.Cut(wem, ":")
		antwort("<NewInternalPort>" + p + "</NewInternalPort><NewInternalClient>" + g + "</NewInternalClient>")
	case "AddPortMapping":
		a.dauer = append(a.dauer, feld(body, "NewLeaseDuration"))
		if a.absage != 0 {
			fehler(a.absage)
			return
		}
		if a.nurEwig && feld(body, "NewLeaseDuration") != "0" {
			fehler(725)
			return
		}
		a.frei[port] = feld(body, "NewInternalClient") + ":" + feld(body, "NewInternalPort")
		antwort("")
	case "DeletePortMapping":
		if _, da := a.frei[port]; !da {
			fehler(714)
			return
		}
		delete(a.frei, port)
		antwort("")
	default:
		fehler(401)
	}
}

func (a *attrappe) offen(port uint16) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.frei[port]
}

// stimmt liest, was der Router sah, unter seiner Sperre.
func (a *attrappe) stimmt(f func() bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return f()
}

func frist(t *testing.T) context.Context {
	ctx, ab := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(ab)
	return ctx
}

func TestUPnP(t *testing.T) {
	a := neueAttrappe(t)
	f, err := Oeffnen(frist(t), a.r, 8097, 8097, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.Verfahren != "upnp" || f.Port != 8097 || f.Extern != netip.MustParseAddr("203.0.113.9") || a.offen(8097) != "127.0.0.1:8097" {
		t.Fatalf("%+v, offen %q", f, a.offen(8097))
	}
	// Erneuern: die eigene Freigabe steht schon da und ist kein Konflikt.
	if _, err := Oeffnen(frist(t), a.r, 8097, 8097, f); err != nil {
		t.Fatalf("erneuern: %v", err)
	}
	if err := Schliessen(frist(t), a.r, f); err != nil || a.offen(8097) != "" {
		t.Fatalf("schliessen: %v, offen %q", err, a.offen(8097))
	}
	if err := Schliessen(frist(t), a.r, f); err != nil {
		t.Fatalf("zweimal schliessen: %v", err)
	}
}

func TestUPnPAbsagen(t *testing.T) {
	t.Run("fremde Freigabe bleibt", func(t *testing.T) {
		a := neueAttrappe(t, func(a *attrappe) { a.frei[8097] = "192.168.1.50:80" })
		if _, err := Oeffnen(frist(t), a.r, 8097, 8097, nil); !errors.Is(err, ErrBelegt) {
			t.Fatalf("%v", err)
		}
		if a.offen(8097) != "192.168.1.50:80" {
			t.Fatal("die Freigabe eines anderen Geräts wurde überschrieben")
		}
		if _, err := Oeffnen(frist(t), a.r, 18097, 8097, nil); err != nil {
			t.Fatalf("nächster Port: %v", err)
		}
	})
	t.Run("nur ohne Ablauf", func(t *testing.T) {
		a := neueAttrappe(t, func(a *attrappe) { a.nurEwig = true })
		if _, err := Oeffnen(frist(t), a.r, 8097, 8097, nil); err != nil || strings.Join(a.dauer, ",") != "3600,0" {
			t.Fatalf("%v, Dauer %v", err, a.dauer)
		}
	})
	t.Run("Router will nicht", func(t *testing.T) {
		a := neueAttrappe(t, func(a *attrappe) { a.absage = 606 })
		if _, err := Oeffnen(frist(t), a.r, 8097, 8097, nil); !errors.Is(err, ErrAbgelehnt) {
			t.Fatalf("%v", err)
		}
	})
	t.Run("nichts da", func(t *testing.T) {
		a := neueAttrappe(t, func(a *attrappe) { a.ort = "-" })
		beginn := time.Now()
		if _, err := Oeffnen(frist(t), a.r, 8097, 8097, nil); !errors.Is(err, ErrKeinRouter) {
			t.Fatalf("%v", err)
		}
		if d := time.Since(beginn); d > 5*time.Second {
			t.Errorf("dauerte %v", d)
		}
	})
}

// Ein bösartiges Gerät im Heimnetz: Bobcine fragt nie einen anderen Rechner,
// hängt nicht und verschluckt sich nicht.
func TestUPnPBoeswillig(t *testing.T) {
	opfer := make(chan string, 16)
	fremd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { opfer <- r.URL.Path }))
	t.Cleanup(fremd.Close)
	_, fremdPort, _ := net.SplitHostPort(fremd.Listener.Addr().String())
	faelle := map[string]func(*attrappe){
		"Beschreibung anderswo":      func(a *attrappe) { a.ort = "http://127.0.0.2:" + fremdPort + "/desc.xml" },
		"Beschreibung per Name":      func(a *attrappe) { a.ort = "http://localhost:" + fremdPort + "/desc.xml" },
		"Beschreibung mit Benutzer":  func(a *attrappe) { a.ort = "http://127.0.0.1@127.0.0.2:" + fremdPort + "/" },
		"Beschreibung als Datei":     func(a *attrappe) { a.ort = "file:///etc/passwd" },
		"Steuerung anderswo":         func(a *attrappe) { a.steuer = "http://127.0.0.2:" + fremdPort + "/ctl" },
		"Steuerung ohne Schema":      func(a *attrappe) { a.steuer = "//127.0.0.2:" + fremdPort + "/ctl" },
		"Beschreibung leitet weiter": func(a *attrappe) { a.steuer = "/w"; a.soap = weiterleiten("http://127.0.0.2:" + fremdPort + "/x") },
		"riesige Beschreibung":       func(a *attrappe) { a.xml = "<root>" + strings.Repeat("<a>", 1<<20) },
		"tief geschachtelte Geräte":  func(a *attrappe) { a.xml = "<root>" + strings.Repeat("<device><deviceList>", 9000) },
		"XML-Entitäten":              func(a *attrappe) { a.xml = `<!DOCTYPE r [<!ENTITY a "aaaa"><!ENTITY b "&a;&a;">]><root>&b;</root>` },
		"kein XML":                   func(a *attrappe) { a.xml = "\x00\xff\xfe<<<>>>" },
		"endlose Antwort":            func(a *attrappe) { a.soap = endlos },
		"Absage mit Unsinn als Zahl": func(a *attrappe) {
			a.soap = func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(500)
				_, _ = io.WriteString(w, "<errorCode>99999999999999999999</errorCode>")
			}
		},
	}
	for name, f := range faelle {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := neueAttrappe(t, f)
			beginn := time.Now()
			if fr, err := Oeffnen(frist(t), a.r, 8097, 8097, nil); err == nil {
				t.Errorf("angenommen: %+v", fr)
			}
			if d := time.Since(beginn); d > 14*time.Second {
				t.Errorf("dauerte %v", d)
			}
			select {
			case p := <-opfer:
				t.Errorf("fremder Rechner gefragt: %s", p)
			default:
			}
		})
	}
}

func weiterleiten(ziel string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, ziel, http.StatusTemporaryRedirect) }
}

func endlos(w http.ResponseWriter, r *http.Request) {
	for r.Context().Err() == nil {
		if _, err := w.Write(make([]byte, 4096)); err != nil {
			return
		}
		_ = http.NewResponseController(w).Flush()
		time.Sleep(time.Millisecond)
	}
}

// Die externe Adresse kommt vom Router: Unsinn darin wird nicht übernommen.
func TestExterneAdresseUnsinn(t *testing.T) {
	a := neueAttrappe(t, func(a *attrappe) { a.extern = "evil.example/&lt;script&gt;" })
	f, err := Oeffnen(frist(t), a.r, 8097, 8097, nil)
	if err != nil || f.Extern.IsValid() {
		t.Fatalf("%+v %v", f, err)
	}
}

// pmpRouter antwortet wie ein NAT-PMP-Router nach RFC 6886.
func pmpRouter(vergeben map[uint16]bool, zu *[]uint16) func([]byte) [][]byte {
	return func(b []byte) [][]byte {
		if b[0] != 0 { // PCP: „Fassung nicht unterstützt"
			return [][]byte{{0, b[1] | 128, 0, 1, 0, 0, 0, 0}}
		}
		if b[1] == 0 {
			return [][]byte{{0, 128, 0, 0, 0, 0, 0, 1, 198, 51, 100, 7}}
		}
		a := make([]byte, 16)
		a[1] = 130
		copy(a[8:10], b[4:6])
		ext := binary.BigEndian.Uint16(b[6:])
		if binary.BigEndian.Uint32(b[8:]) == 0 {
			*zu = append(*zu, binary.BigEndian.Uint16(b[4:]))
		} else if vergeben[ext] {
			ext++
		}
		binary.BigEndian.PutUint16(a[10:], ext)
		copy(a[12:], b[8:12])
		// Dazu eine Antwort auf eine andere Frage: Die zählt nicht.
		falsch := append([]byte(nil), a...)
		falsch[8]++
		return [][]byte{{0}, falsch, a}
	}
}

func TestNATPMP(t *testing.T) {
	var zu []uint16
	a := neueAttrappe(t, func(a *attrappe) { a.ort, a.pmp = "-", pmpRouter(map[uint16]bool{9000: true}, &zu) })
	f, err := Oeffnen(frist(t), a.r, 8097, 8097, nil)
	if err != nil || f.Verfahren != "natpmp" || f.Port != 8097 || f.Extern.String() != "198.51.100.7" || f.Dauer != time.Hour {
		t.Fatalf("%+v %v", f, err)
	}
	if err := Schliessen(frist(t), a.r, f); err != nil || !a.stimmt(func() bool { return len(zu) == 1 }) {
		t.Fatalf("schliessen: %v", err)
	}
	// Ein anderer Port als verlangt: zurückgeben und melden.
	if _, err := Oeffnen(frist(t), a.r, 9000, 8097, nil); !errors.Is(err, ErrBelegt) || !a.stimmt(func() bool { return len(zu) == 2 }) {
		t.Fatalf("belegt: %v, oder nicht zurückgegeben", err)
	}
}

func TestPCP(t *testing.T) {
	var zahlen [][]byte
	antworten := func(b []byte) [][]byte {
		if b[0] != 2 || len(b) != 60 {
			return nil
		}
		zahlen = append(zahlen, append([]byte(nil), b[24:36]...))
		g := append([]byte(nil), b...)
		g[1] |= 0x80
		g[3] = 0
		x := netip.MustParseAddr("::ffff:100.64.3.4").As16()
		copy(g[44:], x[:])
		falsch := append([]byte(nil), g...)
		falsch[24] ^= 1 // andere Zufallszahl: eine untergeschobene Antwort
		falsch[43] ^= 1
		return [][]byte{falsch, g}
	}
	a := neueAttrappe(t, func(a *attrappe) { a.ort, a.pmp = "-", antworten })
	f, err := Oeffnen(frist(t), a.r, 8097, 8097, nil)
	if err != nil || f.Verfahren != "pcp" || f.Port != 8097 || f.Extern.String() != "100.64.3.4" {
		t.Fatalf("%+v %v", f, err)
	}
	if _, err := Oeffnen(frist(t), a.r, 8097, 8097, f); err != nil || !a.stimmt(func() bool { return string(zahlen[0]) == string(zahlen[1]) }) {
		t.Fatalf("erneuern mit anderer Zahl: %v", err)
	}
	if err := Schliessen(frist(t), a.r, f); err != nil {
		t.Fatal(err)
	}
}

// Was auch immer der Router per UDP schickt: kein Absturz und keine
// Freigabe aus Unsinn.
func TestUnsinnPerUDP(t *testing.T) {
	z := rand.New(rand.NewPCG(1, 2))
	for range 120 {
		b := make([]byte, z.IntN(70))
		for i := range b {
			b[i] = byte(z.Uint32())
		}
		if len(b) > 3 && z.IntN(2) == 0 {
			b[0], b[1], b[2], b[3] = 2, 0x81, 0, 0
		} else if len(b) > 3 {
			b[0], b[1], b[2], b[3] = 0, 130, 0, 0
		}
		a := neueAttrappe(t, func(a *attrappe) { a.ort, a.pmp = "-", func([]byte) [][]byte { return [][]byte{b} } })
		ctx, ab := context.WithTimeout(t.Context(), 40*time.Millisecond)
		if f, err := Oeffnen(ctx, a.r, 8097, 8097, nil); err == nil {
			t.Errorf("aus %x wurde %+v", b, f)
		}
		ab()
	}
}

func TestRouteLesen(t *testing.T) {
	a, ok := routeLesen("eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0")
	if !ok || a.String() != "192.168.1.1" {
		t.Errorf("%v %v", a, ok)
	}
	for _, z := range []string{"", "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask",
		"eth0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF", "eth0\t00000000\t00000000\t0001\t0\t0\t0\t00000000",
		"eth0\t00000000\tXYZ\t0001\t0\t0\t0\t00000000"} {
		if _, ok := routeLesen(z); ok {
			t.Errorf("%q angenommen", z)
		}
	}
}
