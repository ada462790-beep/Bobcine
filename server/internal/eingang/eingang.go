// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package eingang teilt einen einzigen Port in HTTP und HTTPS auf.
//
// Bobcine hörte auf zwei Ports: 8097 unverschlüsselt fürs Heimnetz, 8920
// verschlüsselt, wenn jemand ihn einschaltete. Wer im Router nur einen Port
// weiterleiten kann (oder wem das jemand vor Jahren eingerichtet hat), kam
// so von unterwegs nur unverschlüsselt hinein. Jetzt genügt ein Port für
// beides: Das erste Byte einer Verbindung verrät, was sie spricht. TLS
// beginnt immer mit 0x16 (Handshake, RFC 8446 §5.1), HTTP nie.
//
// Damit das niemand ausnutzt:
//
//   - Wer verbindet und schweigt, wird nach Frist getrennt. Es warten nie
//     mehr als MaxWartend; kommt dann noch jemand, geht, wer am längsten
//     schweigt. Ein richtiges Gerät schickt sein erstes Byte sofort und ist
//     nie der Älteste.
//   - Von öffentlichen Adressen gelten Obergrenzen für offene Verbindungen,
//     je Adresse (bei IPv6 je /56, so viel bekommt ein Anschluss) und
//     zusammen. Sind alle Plätze belegt, macht die Adresse mit den meisten
//     einen frei: Sonst sperrten sechzehn Rechner, die nichts tun als offen
//     zu bleiben, die ganze Familie von unterwegs aus. Geräte zu Hause, im
//     VPN und hinter dem Gateway von Docker zählen nicht mit: Dort teilen
//     sich viele eine Adresse, und ein Fremder soll ihnen nie den Platz
//     wegnehmen.
//
// Die Verbindung selbst bleibt eine *net.TCPConn: net/http schickt Filme
// so weiter direkt aus der Datei (sendfile), ohne Umweg durch Bobcine.
package eingang

import (
	"container/list"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

// tlsHandshake: das erste Byte jeder TLS-Verbindung.
const tlsHandshake = 0x16

// Vorgaben. Frist ist dieselbe wie für die Kopfzeilen (ReadHeaderTimeout):
// Browser öffnen Verbindungen auf Vorrat und brauchen sie erst etwas später.
const (
	VorgabeFrist      = 10 * time.Second
	VorgabeMaxWartend = 512
	VorgabeJeAdresse  = 128
	VorgabeFremde     = 2048
)

// Grenzen eines Eingangs; Nullwerte nehmen die Vorgaben.
type Grenzen struct {
	Frist      time.Duration // bis zum ersten Byte
	MaxWartend int           // Verbindungen ohne erstes Byte
	JeAdresse  int           // offene Verbindungen je öffentlicher Adresse
	Fremde     int           // offene Verbindungen von öffentlichen Adressen zusammen

	einordnen func(net.Addr) (netip.Addr, bool) // fremdeAdresse; Tests setzen eine eigene
}

func (g Grenzen) mitVorgaben() Grenzen {
	if g.Frist <= 0 {
		g.Frist = VorgabeFrist
	}
	if g.MaxWartend <= 0 {
		g.MaxWartend = VorgabeMaxWartend
	}
	if g.JeAdresse <= 0 {
		g.JeAdresse = VorgabeJeAdresse
	}
	if g.Fremde <= 0 {
		g.Fremde = VorgabeFremde
	}
	if g.einordnen == nil {
		g.einordnen = fremdeAdresse
	}
	return g
}

// Teiler nimmt an einem Port Verbindungen an und verteilt sie auf HTTP()
// und TLS().
type Teiler struct {
	l    net.Listener
	g    Grenzen
	http *zweig
	tls  *zweig

	zu     chan struct{} // geschlossen, wenn nichts mehr kommt
	einmal sync.Once

	mu      sync.Mutex
	wartend *list.List                // *leitung, die älteste vorn
	je      map[netip.Addr]*list.List // *leitung je Adresse, die älteste vorn
	fremde  int
}

// Neu teilt l auf und beginnt sofort. Beendet wird mit Close auf dem
// Teiler oder auf beiden Zweigen.
func Neu(l net.Listener, g Grenzen) *Teiler {
	t := &Teiler{l: l, g: g.mitVorgaben(), zu: make(chan struct{}),
		wartend: list.New(), je: map[netip.Addr]*list.List{}}
	t.http = &zweig{t: t, c: make(chan net.Conn), zu: make(chan struct{})}
	t.tls = &zweig{t: t, c: make(chan net.Conn), zu: make(chan struct{})}
	go t.annehmen()
	return t
}

// HTTP: die unverschlüsselten Verbindungen.
func (t *Teiler) HTTP() net.Listener { return t.http }

// TLS: die verschlüsselten, vor dem Handschlag.
func (t *Teiler) TLS() net.Listener { return t.tls }

// Close nimmt nichts mehr an und trennt, wer noch nichts gesagt hat.
// Laufende Verbindungen gehören den Servern dahinter.
func (t *Teiler) Close() error {
	var err error
	t.einmal.Do(func() {
		close(t.zu)
		err = t.l.Close()
		t.mu.Lock()
		offen := make([]*leitung, 0, t.wartend.Len())
		for e := t.wartend.Front(); e != nil; e = e.Next() {
			offen = append(offen, e.Value.(*leitung))
		}
		t.mu.Unlock()
		for _, c := range offen {
			_ = c.Close()
		}
	})
	return err
}

// FremdeTrennen schliesst alle Verbindungen von öffentlichen Adressen.
func (t *Teiler) FremdeTrennen() {
	t.mu.Lock()
	offen := make([]*leitung, 0, t.fremde)
	for _, l := range t.je {
		for e := l.Front(); e != nil; e = e.Next() {
			offen = append(offen, e.Value.(*leitung))
		}
	}
	t.mu.Unlock()
	for _, c := range offen {
		_ = c.Close()
	}
}

func (t *Teiler) annehmen() {
	var pause time.Duration
	for {
		roh, err := t.l.Accept()
		if err != nil {
			select {
			case <-t.zu:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				_ = t.Close()
				return
			}
			// Keine Dateikennungen mehr frei, eine abgebrochene
			// Verbindung: kurz warten wie net/http, nicht aufgeben.
			pause = min(max(2*pause, 5*time.Millisecond), time.Second)
			select {
			case <-t.zu:
				return
			case <-time.After(pause):
			}
			continue
		}
		pause = 0
		tcp, ok := roh.(*net.TCPConn)
		if !ok {
			_ = roh.Close()
			continue
		}
		c := &leitung{TCPConn: tcp, t: t}
		if !t.aufnehmen(c) {
			_ = tcp.Close()
			continue
		}
		go t.horchen(c)
	}
}

// aufnehmen zählt c und reiht es bei den Wartenden ein. false: zu viele von
// dieser öffentlichen Adresse oder von öffentlichen Adressen überhaupt.
func (t *Teiler) aufnehmen(c *leitung) bool {
	adr, fremd := t.g.einordnen(c.RemoteAddr())
	var weg []*leitung
	t.mu.Lock()
	if fremd {
		seine := t.je[adr]
		if seine == nil {
			seine = list.New()
		}
		if seine.Len() >= t.g.JeAdresse {
			t.mu.Unlock()
			return false
		}
		if t.fremde >= t.g.Fremde {
			x := t.vonDerGroessten(seine.Len())
			if x == nil {
				t.mu.Unlock()
				return false
			}
			t.austragen(x)
			weg = append(weg, x)
		}
		c.adr, c.stelle = adr, seine.PushBack(c)
		t.je[adr] = seine
		t.fremde++
	}
	if t.wartend.Len() >= t.g.MaxWartend {
		x := t.wartend.Front().Value.(*leitung)
		t.wartend.Remove(x.platz)
		x.platz = nil
		weg = append(weg, x)
	}
	c.platz = t.wartend.PushBack(c)
	t.mu.Unlock()
	for _, x := range weg {
		_ = x.Close()
	}
	return true
}

// vonDerGroessten (mit mu): die älteste Verbindung der Adresse mit den
// meisten. nil, wenn keine deutlich mehr hat als die neue — dann bringt
// Verdrängen nichts, und wer da ist, bleibt.
func (t *Teiler) vonDerGroessten(eigene int) *leitung {
	var meiste *list.List
	for _, l := range t.je {
		if l.Len() > eigene+1 && (meiste == nil || l.Len() > meiste.Len()) {
			meiste = l
		}
	}
	if meiste == nil {
		return nil
	}
	return meiste.Front().Value.(*leitung)
}

// austragen (mit mu): c zählt nicht mehr zu seiner Adresse.
func (t *Teiler) austragen(c *leitung) {
	if c.stelle == nil {
		return
	}
	l := t.je[c.adr]
	l.Remove(c.stelle)
	c.stelle = nil
	t.fremde--
	if l.Len() == 0 {
		delete(t.je, c.adr)
	}
}

// angekommen: c wartet nicht mehr.
func (t *Teiler) angekommen(c *leitung) {
	t.mu.Lock()
	if c.platz != nil {
		t.wartend.Remove(c.platz)
		c.platz = nil
	}
	t.mu.Unlock()
}

// abgemeldet: c ist geschlossen und zählt nicht mehr.
func (t *Teiler) abgemeldet(c *leitung) {
	t.mu.Lock()
	if c.platz != nil {
		t.wartend.Remove(c.platz)
		c.platz = nil
	}
	t.austragen(c)
	t.mu.Unlock()
}

// horchen wartet auf das erste Byte und gibt die Verbindung weiter.
func (t *Teiler) horchen(c *leitung) {
	_ = c.SetReadDeadline(time.Now().Add(t.g.Frist))
	n, err := io.ReadFull(c.TCPConn, c.erstes[:])
	t.angekommen(c)
	if err != nil || n != 1 {
		_ = c.Close()
		return
	}
	c.da = true
	_ = c.SetReadDeadline(time.Time{})
	z := t.http
	if c.erstes[0] == tlsHandshake {
		z = t.tls
	}
	select {
	case z.c <- c:
	case <-z.zu:
		_ = c.Close()
	case <-t.zu:
		_ = c.Close()
	}
}

// fremdeAdresse: die Adresse eines Absenders aus dem Internet, bei IPv6 das
// /56 (so viel bekommt ein einzelner Anschluss üblicherweise). false für das Heimnetz, VPN
// und den Rechner selbst.
func fremdeAdresse(a net.Addr) (netip.Addr, bool) {
	tcp, ok := a.(*net.TCPAddr)
	if !ok {
		return netip.Addr{}, false
	}
	ip := tcp.AddrPort().Addr().Unmap().WithZone("")
	if !Oeffentlich(ip) {
		return netip.Addr{}, false
	}
	if ip.Is6() {
		if p, err := ip.Prefix(56); err == nil {
			ip = p.Addr()
		}
	}
	return ip, true
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Oeffentlich: eine Absenderadresse aus dem Internet — nicht der Rechner
// selbst, nicht privat, nicht link-lokal und nicht 100.64.0.0/10 (darüber
// laufen Tailscale und andere VPN; ein fremder Anschluss kommt damit nicht
// durch den Router).
func Oeffentlich(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsValid() && !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() &&
		!ip.IsUnspecified() && !cgnat.Contains(ip)
}

// ---------------------------------------------------------------- Zweige

// zweig ist einer der beiden Ausgänge — ein net.Listener für http.Server.
type zweig struct {
	t      *Teiler
	c      chan net.Conn
	zu     chan struct{}
	einmal sync.Once
}

func (z *zweig) Accept() (net.Conn, error) {
	select {
	case c := <-z.c:
		return c, nil
	case <-z.zu:
	case <-z.t.zu:
	}
	return nil, net.ErrClosed
}

// Close schliesst diesen Ausgang. Sind beide zu, endet der Eingang.
func (z *zweig) Close() error {
	z.einmal.Do(func() { close(z.zu) })
	anderer := z.t.http
	if anderer == z {
		anderer = z.t.tls
	}
	select {
	case <-anderer.zu:
		return z.t.Close()
	default:
		return nil
	}
}

func (z *zweig) Addr() net.Addr { return z.t.l.Addr() }

// ---------------------------------------------------------------- Leitung

// leitung ist die Verbindung mit ihrem schon gelesenen ersten Byte. Alles
// ausser Lesen und Schliessen macht *net.TCPConn selbst, auch ReadFrom
// (sendfile).
type leitung struct {
	*net.TCPConn
	t      *Teiler
	erstes [1]byte
	da     bool          // erstes steht noch aus
	platz  *list.Element // in Teiler.wartend
	adr    netip.Addr
	stelle *list.Element // in Teiler.je[adr]; nil: zählt nicht
	einmal sync.Once
}

func (c *leitung) Read(p []byte) (int, error) {
	if c.da && len(p) > 0 {
		p[0], c.da = c.erstes[0], false
		return 1, nil
	}
	return c.TCPConn.Read(p)
}

// WriteTo: io.Copy nähme sonst die Abkürzung von *net.TCPConn und verlöre
// das erste Byte.
func (c *leitung) WriteTo(w io.Writer) (int64, error) {
	var vorn int64
	if c.da {
		c.da = false
		n, err := w.Write(c.erstes[:])
		if vorn = int64(n); err != nil {
			return vorn, err
		}
	}
	n, err := c.TCPConn.WriteTo(w)
	return vorn + n, err
}

func (c *leitung) Close() error {
	err := c.TCPConn.Close()
	c.einmal.Do(func() { c.t.abgemeldet(c) })
	return err
}
