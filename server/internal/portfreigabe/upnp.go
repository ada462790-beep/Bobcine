// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package portfreigabe

// UPnP IGD: den Router über SSDP finden, seine Beschreibung lesen und den
// Dienst WANIPConnection (oder WANPPPConnection) bitten, einen Port
// weiterzuleiten.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	ssdpPort     = 1900
	ssdpWarten   = 2 * time.Second
	upnpFrist    = 4 * time.Second
	upnpMax      = 256 << 10 // Beschreibung und Antworten eines Routers sind wenige KB
	upnpName     = "Bobcine"
	upnpVersuche = 4 // so viele verschiedene Beschreibungen sieht Bobcine an
)

// dienste, die Ports weiterleiten, in der Reihenfolge der Vorliebe.
var upnpDienste = []string{
	"urn:schemas-upnp-org:service:WANIPConnection:2",
	"urn:schemas-upnp-org:service:WANIPConnection:1",
	"urn:schemas-upnp-org:service:WANPPPConnection:1",
}

// upnpClient spricht nur mit dem Router: keine Weiterleitungen, kein Proxy
// aus der Umgebung, und jede Verbindung geht an seine Adresse — egal, was in
// der URL steht.
func (r Router) upnpClient() *http.Client {
	return &http.Client{
		Timeout: upnpFrist,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("ein router leitet nicht weiter")
		},
		Transport: &http.Transport{
			Proxy:                  nil,
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: 16 << 10,
			DialContext: func(ctx context.Context, _, ziel string) (net.Conn, error) {
				_, port, err := net.SplitHostPort(ziel)
				if err != nil {
					return nil, err
				}
				var d net.Dialer
				return d.DialContext(ctx, "tcp4", net.JoinHostPort(r.Gateway.String(), port))
			},
		},
	}
}

// amRouter: Zeigt u auf den Router selbst?
func (r Router) amRouter(u *url.URL) bool {
	if u == nil || u.Scheme != "http" || u.User != nil {
		return false
	}
	a, err := netip.ParseAddr(u.Hostname())
	return err == nil && a.Unmap() == r.Gateway
}

// finden sucht die Beschreibungen des Routers per SSDP: an alle im Netz
// (manche Router hören nur darauf) und an ihn allein. Es zählen nur
// Antworten von seiner Adresse.
func (r Router) finden(ctx context.Context) []*url.URL {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: r.Eigene.AsSlice()})
	if err != nil {
		return nil
	}
	defer c.Close()
	port := r.portSSDP
	ziele := []netip.AddrPort{netip.AddrPortFrom(netip.AddrFrom4([4]byte{239, 255, 255, 250}), ssdpPort),
		netip.AddrPortFrom(r.Gateway, ssdpPort)}
	if port != 0 {
		ziele = []netip.AddrPort{netip.AddrPortFrom(r.Gateway, port)}
	}
	for range 2 { // UDP darf verloren gehen
		for _, ziel := range ziele {
			for _, art := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:1",
				"urn:schemas-upnp-org:device:InternetGatewayDevice:2"} {
				_, _ = c.WriteToUDPAddrPort([]byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\n"+
					"MAN: \"ssdp:discover\"\r\nMX: 1\r\nST: "+art+"\r\n\r\n"), ziel)
			}
		}
	}
	bis := time.Now().Add(ssdpWarten)
	if e, ok := ctx.Deadline(); ok && e.Before(bis) {
		bis = e
	}
	_ = c.SetReadDeadline(bis)
	var out []*url.URL
	puffer := make([]byte, 4096)
	for len(out) < upnpVersuche {
		n, von, err := c.ReadFromUDPAddrPort(puffer)
		if err != nil {
			break
		}
		if von.Addr().Unmap() != r.Gateway {
			continue
		}
		antwort, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(puffer[:n])), nil)
		if err != nil || antwort.StatusCode != http.StatusOK {
			continue
		}
		u, err := url.Parse(antwort.Header.Get("Location"))
		if err != nil || !r.amRouter(u) {
			continue
		}
		neu := true
		for _, da := range out {
			neu = neu && da.String() != u.String()
		}
		if neu {
			out = append(out, u)
			// Der Router antwortet auf beide Arten und oft mehrfach: nach
			// der ersten Beschreibung nur noch kurz warten.
			_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		}
	}
	return out
}

// upnpGeraet: der Teil der Beschreibung, den Bobcine braucht.
type upnpGeraet struct {
	Dienste []struct {
		Art       string `xml:"serviceType"`
		Steuerung string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Geraete []upnpGeraet `xml:"deviceList>device"`
}

// dienstFinden sucht im Baum der Geräte den besten Dienst.
func (g upnpGeraet) dienstFinden(art string, tiefe int) string {
	for _, d := range g.Dienste {
		if strings.TrimSpace(d.Art) == art {
			return strings.TrimSpace(d.Steuerung)
		}
	}
	if tiefe > 0 {
		for _, k := range g.Geraete {
			if s := k.dienstFinden(art, tiefe-1); s != "" {
				return s
			}
		}
	}
	return ""
}

// beschreibung liest die Beschreibung und gibt Steueradresse und Art zurück.
func (r Router) beschreibung(ctx context.Context, c *http.Client, u *url.URL) (*url.URL, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ""
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ""
	}
	var wurzel struct {
		Basis  string     `xml:"URLBase"`
		Geraet upnpGeraet `xml:"device"`
	}
	if xml.NewDecoder(io.LimitReader(resp.Body, upnpMax)).Decode(&wurzel) != nil {
		return nil, ""
	}
	basis := u
	if b, err := url.Parse(strings.TrimSpace(wurzel.Basis)); err == nil && r.amRouter(b) {
		basis = b
	}
	for _, art := range upnpDienste {
		if s := wurzel.Geraet.dienstFinden(art, 4); s != "" {
			if z, err := basis.Parse(s); err == nil && r.amRouter(z) {
				return z, art
			}
		}
	}
	return nil, ""
}

// upnpFehler: der Router hat mit einem Fehlercode geantwortet.
type upnpFehler int

func (e upnpFehler) Error() string { return "upnp-fehler " + strconv.Itoa(int(e)) }

// rufen ruft eine Funktion des Dienstes und gibt die Werte der Antwort
// zurück.
func (r Router) rufen(ctx context.Context, c *http.Client, ziel, dienst, was string, werte [][2]string) (map[string]string, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" ` +
		`s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>`)
	fmt.Fprintf(&b, `<u:%s xmlns:u="%s">`, was, dienst)
	for _, w := range werte {
		fmt.Fprintf(&b, "<%s>", w[0])
		_ = xml.EscapeText(&b, []byte(w[1]))
		fmt.Fprintf(&b, "</%s>", w[0])
	}
	fmt.Fprintf(&b, `</u:%s></s:Body></s:Envelope>`, was)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ziel, strings.NewReader(b.String()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	// Genau so geschrieben: Manche Router kennen den Kopf nur in dieser Form.
	req.Header["SOAPAction"] = []string{`"` + dienst + "#" + was + `"`}
	resp, err := c.Do(req)
	if err != nil {
		return nil, ErrKeinRouter
	}
	defer resp.Body.Close()
	felder := map[string]string{}
	d := xml.NewDecoder(io.LimitReader(resp.Body, upnpMax))
	name, beantwortet := "", false
	for len(felder) < 64 {
		t, err := d.Token()
		if err != nil {
			break
		}
		switch t := t.(type) {
		case xml.StartElement:
			name = t.Name.Local
			beantwortet = beantwortet || name == was+"Response"
		case xml.EndElement:
			name = ""
		case xml.CharData:
			if name != "" {
				felder[name] += strings.TrimSpace(string(t))
			}
		}
	}
	if resp.StatusCode != http.StatusOK {
		if n, err := strconv.Atoi(felder["errorCode"]); err == nil {
			return nil, upnpFehler(n)
		}
		return nil, ErrAbgelehnt
	}
	if !beantwortet {
		return nil, ErrAbgelehnt // irgendeine Webseite, kein Router
	}
	return felder, nil
}

func (r Router) upnpOeffnen(ctx context.Context, extern, intern uint16) (*Freigabe, error) {
	c := r.upnpClient()
	err := ErrKeinRouter
	for _, u := range r.finden(ctx) {
		ziel, dienst := r.beschreibung(ctx, c, u)
		if ziel == nil {
			continue
		}
		f := &Freigabe{Port: extern, Intern: intern, Verfahren: "upnp", Dauer: Dauer,
			steuerung: ziel.String(), dienst: dienst}
		if err = r.upnpAnlegen(ctx, c, f); err != nil {
			continue
		}
		if a, e := r.rufen(ctx, c, f.steuerung, f.dienst, "GetExternalIPAddress", nil); e == nil {
			f.Extern, _ = netip.ParseAddr(a["NewExternalIPAddress"])
		}
		return f, nil
	}
	return nil, err
}

func (r Router) upnpAnlegen(ctx context.Context, c *http.Client, f *Freigabe) error {
	// Gehört der Port schon einem anderen Gerät? Manche Router überschreiben
	// dessen Freigabe sonst ohne ein Wort.
	da, err := r.rufen(ctx, c, f.steuerung, f.dienst, "GetSpecificPortMappingEntry", [][2]string{
		{"NewRemoteHost", ""}, {"NewExternalPort", strconv.Itoa(int(f.Port))}, {"NewProtocol", "TCP"}})
	if err == nil {
		wem, e := netip.ParseAddr(da["NewInternalClient"])
		if e == nil && !wem.IsUnspecified() && (wem.Unmap() != r.Eigene || da["NewInternalPort"] != strconv.Itoa(int(f.Intern))) {
			return ErrBelegt
		}
	}
	anlegen := func(dauer time.Duration) error {
		_, err := r.rufen(ctx, c, f.steuerung, f.dienst, "AddPortMapping", [][2]string{
			{"NewRemoteHost", ""}, {"NewExternalPort", strconv.Itoa(int(f.Port))}, {"NewProtocol", "TCP"},
			{"NewInternalPort", strconv.Itoa(int(f.Intern))}, {"NewInternalClient", r.Eigene.String()},
			{"NewEnabled", "1"}, {"NewPortMappingDescription", upnpName},
			{"NewLeaseDuration", strconv.Itoa(int(dauer / time.Second))}})
		return err
	}
	err = anlegen(Dauer)
	if errors.Is(err, upnpFehler(725)) { // OnlyPermanentLeasesSupported
		err = anlegen(0)
	}
	var code upnpFehler
	switch {
	case err == nil:
		return nil
	case errors.Is(err, upnpFehler(718)): // ConflictInMappingEntry
		return ErrBelegt
	case errors.As(err, &code):
		return ErrAbgelehnt
	}
	return err
}

func (r Router) upnpSchliessen(ctx context.Context, f *Freigabe) error {
	u, err := url.Parse(f.steuerung)
	if err != nil || !r.amRouter(u) {
		return ErrKeinRouter
	}
	_, err = r.rufen(ctx, r.upnpClient(), f.steuerung, f.dienst, "DeletePortMapping", [][2]string{
		{"NewRemoteHost", ""}, {"NewExternalPort", strconv.Itoa(int(f.Port))}, {"NewProtocol", "TCP"}})
	if errors.Is(err, upnpFehler(714)) { // NoSuchEntryInArray: schon weg
		return nil
	}
	return err
}
