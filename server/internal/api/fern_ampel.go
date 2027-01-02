// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Was als „von aussen gesehen" gilt.
//
// Die Ampel darf nur grün werden, wenn es von unterwegs wirklich ging. Ein
// Gerät im WLAN kann denselben Namen benutzen: Der Router schickt es dann
// zurück ins Haus (Hairpin-NAT). Als Absender steht danach, je nach Router
// und Aufbau, eines von diesen da:
//
//   - die eigene Adresse des Geräts oder des Routers: zu Hause;
//   - die öffentliche Adresse des eigenen Anschlusses: auch zu Hause. Woran
//     man sie erkennt: Der eigene Name zeigt auf sie;
//   - in Docker mit eigenem Netz dessen Gateway, und das steht auch für alle
//     anderen da. Dann weiss Bobcine es nicht und sagt das.
//
// Wo es nicht zu unterscheiden ist, helfen zwei, die es wissen: die App, die
// gerade am Mobilnetz hängt (?netz=mobil), und der Mensch, der am Handy das
// WLAN ausgeschaltet hat und das auf der Testseite bestätigt.
//
// Hier geht es nur um die Ampel. Wer hereindarf, entscheidet das nicht.

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"bobcine/internal/store"
)

// anschlussFrist: So lange gilt die nachgeschlagene Adresse des Anschlusses.
// Kurz, weil viele Anbieter sie jede Nacht wechseln.
const anschlussFrist = 5 * time.Minute

// fernAnschluss: wohin der eigene Name zuletzt zeigte. Ohne ips liess er sich
// nicht auflösen.
type fernAnschluss struct {
	name string
	zeit time.Time
	ips  []netip.Addr
}

// eigeneAdressen schlägt den eigenen Namen nach. Austauschbar für Tests.
var eigeneAdressen = func(ctx context.Context, name string) ([]netip.Addr, error) {
	return nameAufloesen(ctx, name)
}

func heuteUTC() string { return time.Now().UTC().Format(time.DateOnly) }

type anschlussUrteil int

const (
	anschlussUnbekannt anschlussUrteil = iota // der Name lässt sich gerade nicht auflösen
	anschlussEigener
	anschlussFremder
)

// anschlussVon: Gehört ip zum eigenen Internetanschluss? Schlägt dafür den
// eigenen Namen nach, höchstens alle paar Minuten.
func (s *Server) anschlussVon(ctx context.Context, name string, ip net.IP) anschlussUrteil {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return anschlussUnbekannt
	}
	a = a.Unmap()
	s.fern.mu.Lock()
	stand, extern := s.fern.anschluss, s.fern.router.extern
	s.fern.mu.Unlock()
	if a.String() == extern {
		return anschlussEigener
	}
	if direkt, err := netip.ParseAddr(name); err == nil {
		stand = fernAnschluss{ips: []netip.Addr{direkt}}
	} else if stand.name != name || time.Since(stand.zeit) > anschlussFrist {
		ctx, ab := context.WithTimeout(ctx, selbstFrist/2)
		ips, err := eigeneAdressen(ctx, name)
		ab()
		if err != nil {
			ips = nil
		}
		stand = fernAnschluss{name: name, zeit: time.Now(), ips: ips}
		s.fern.mu.Lock()
		s.fern.anschluss = stand
		s.fern.mu.Unlock()
	}
	if len(stand.ips) == 0 {
		return anschlussUnbekannt
	}
	gleicheArt := false
	for _, eigen := range stand.ips {
		eigen = eigen.Unmap()
		if eigen.Is4() != a.Is4() {
			continue
		}
		gleicheArt = true
		// Bei IPv6 hat jedes Gerät zu Hause eine eigene Adresse; gemeinsam ist
		// ihnen das Netz (/64).
		if eigen == a || a.Is6() && netip.PrefixFrom(a, 64).Masked() == netip.PrefixFrom(eigen, 64).Masked() {
			return anschlussEigener
		}
	}
	if !gleicheArt {
		return anschlussUnbekannt
	}
	return anschlussFremder
}

// fernAbsender: das Gerät, das von aussen kam — der Absender selbst oder der,
// den der Reverse-Proxy nennt. nil, wenn es nicht zu sehen ist.
func fernAbsender(r *http.Request, proxy bool) net.IP {
	ip := absenderIP(r)
	if proxy {
		ip = letzterWeitergereicht(r)
	}
	if !oeffentlicheIP(ip) || imHeimnetz(ip) {
		return nil
	}
	return ip
}

// weitergereicht: Ein Reverse-Proxy steht davor.
func weitergereicht(r *http.Request) bool {
	return slices.ContainsFunc(weitergereichtKoepfe, func(k string) bool { return r.Header.Get(k) != "" })
}

// appImMobilnetz: Die App sagt, dass sie gerade am Mobilnetz hängt und nicht
// am WLAN.
func appImMobilnetz(r *http.Request) bool {
	return r.URL.Path == "/api/v1/me/verbindung" && r.URL.Query().Get("netz") == "mobil"
}

// fernAnmeldungGesehen: Ein angemeldetes Gerät fragt — kommt es von
// unterwegs und verschlüsselt, ist seine Adresse bewiesen. Läuft bei jeder
// angemeldeten Anfrage, darum zuerst die billigen Fragen, und nachgeschlagen
// wird im Hintergrund.
//
// Der Port in der Anfrage kommt vom Gerät. Einen, den Bobcine nicht ohnehin
// für möglich hält, glaubt es nur dem Besitzer: Ein Gast könnte sonst eine
// Adresse nach vorn schieben, unter der niemand antwortet.
func (s *Server) fernAnmeldungGesehen(r *http.Request, acc *store.Account) {
	if v, _ := r.Context().Value(ctxVonAussen).(bool); v {
		return
	}
	name, port := hostUndPort(r.Host)
	if !s.fernNameBekannt(name) {
		return
	}
	if zertifikatDerVerbindung(r) != "" && !weitergereicht(r) {
		// Auch zu Hause über den Router: Bis hierher ging die Verschlüsselung.
		if a, err := aussenAdresseLesen("https://" + net.JoinHostPort(name, orElse(port, "443"))); err == nil {
			s.fernDirektMerken(a.Text())
		}
	}
	proxy := false
	weg := s.internetWegVon(r)
	if weg.direkt {
		if r.TLS == nil {
			return
		}
	} else if weitergereichtProto(r) == "https" && !herkunftVon(r).ZuHause {
		proxy = true
	} else {
		return
	}
	a, err := aussenAdresseLesen("https://" + net.JoinHostPort(name, orElse(port, "443")))
	if err != nil {
		return
	}
	heute := heuteUTC()
	for _, b := range s.fernBewiesenListe() {
		if b.Adresse == a.Text() && b.Tag == heute && b.Gesehen {
			return
		}
	}
	if !acc.Besitzerrechte() && !slices.Contains(s.fernMoeglich(), a.Text()) {
		return
	}
	ip := fernAbsender(r, proxy)
	if ip == nil {
		if (weg.verdeckt || weg.unklar) && appImMobilnetz(r) {
			s.fernBewiesen(r.Context(), a.Text(), proxy)
		} else if weg.unklar || proxy && letzterWeitergereicht(r) == nil {
			s.fern.mu.Lock()
			s.fern.unklar = time.Now()
			s.fern.mu.Unlock()
		}
		return
	}
	s.fern.mu.Lock()
	beschaeftigt := s.fern.schlaegtNach
	s.fern.schlaegtNach = true
	if !beschaeftigt {
		s.fern.nachschlagen.Add(1)
	}
	s.fern.mu.Unlock()
	if beschaeftigt {
		return // die nächste Anfrage kommt bestimmt
	}
	go func(ctx context.Context) {
		defer s.fern.nachschlagen.Done()
		if s.anschlussVon(ctx, name, ip) == anschlussFremder {
			s.fernBewiesen(ctx, a.Text(), proxy)
		}
		s.fern.mu.Lock()
		s.fern.schlaegtNach = false
		s.fern.mu.Unlock()
	}(context.WithoutCancel(r.Context()))
}

// testseiteVon: was die Testseite über den weiss, der sie öffnet.
type testseiteVon int

const (
	testVonDaheim testseiteVon = iota
	// testVielleicht: Der Router oder Docker steht als Absender da.
	testVielleicht
	testVonAussen
)

func (s *Server) testseiteEinordnen(r *http.Request) (wer testseiteVon, proxy bool) {
	weg := s.internetWegVon(r)
	proxy = !weg.direkt && weitergereichtProto(r) == "https" && !herkunftVon(r).ZuHause
	if !weg.direkt && !proxy {
		return testVonDaheim, false
	}
	ip := fernAbsender(r, proxy)
	if ip == nil {
		if proxy && letzterWeitergereicht(r) != nil {
			return testVonDaheim, proxy // der Proxy nennt ein Gerät im Heimnetz
		}
		return testVielleicht, proxy
	}
	name, _ := hostUndPort(r.Host)
	switch s.anschlussVon(r.Context(), name, ip) {
	case anschlussEigener:
		return testVonDaheim, proxy
	case anschlussFremder:
		return testVonAussen, proxy
	}
	return testVielleicht, proxy
}

// bestaetigtOhneWlan: Der Mensch am Handy hat auf der Testseite „Ja, das WLAN
// ist aus" angetippt.
func bestaetigtOhneWlan(r *http.Request) bool {
	return strings.Contains("&"+r.URL.RawQuery+"&", "&wlan=aus&")
}
