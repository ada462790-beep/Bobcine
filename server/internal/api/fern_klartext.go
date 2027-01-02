// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Aus dem Internet nur verschlüsselt.
//
// Ist Port 8097 im Router weitergeleitet, kam man von unterwegs bisher auch
// unverschlüsselt herein — PIN, Passwort und Token liefen im Klartext durchs
// Internet. Seit derselbe Port auch HTTPS spricht (internal/eingang), lehnt
// Bobcine das ab, bevor irgendetwas beantwortet wird: /api/ mit 403 und dem
// Code „nur_verschluesselt", Seiten im Browser mit einer Umleitung auf
// https:// unter demselben Namen und Port.
//
// Abgelehnt wird nur, was sicher im Klartext durchs Internet kam:
//
//   - direkt von einer öffentlichen Adresse — ausser sie meldet sich als
//     Proxy, der HTTPS angenommen hat (X-Forwarded-Proto: https). Der Kopf
//     lässt sich fälschen, aber nur vom Absender selbst: Das Verbot schützt
//     ihn, nicht Bobcine, und eine Tür öffnet er damit nicht.
//   - in Docker mit eigenem Netz über dessen Gateway, unter einem
//     öffentlichen Namen und mit dem eigenen Port. Docker verdeckt dort den
//     Absender; ein Reverse-Proxy schickte den Port 443 oder gar keinen.
//   - über einen Proxy zu Hause, der selbst sagt, dass ein Gerät aus dem
//     Internet ohne Verschlüsselung bei ihm anklopfte.
//
// Nicht betroffen: das Heimnetz — auch ein Gerät zu Hause, das Bobcine unter
// dem Namen von aussen öffnet: Der Router schickt es zurück ins Haus
// (Hairpin-NAT) und steht dann selbst als Absender da. Wer wirklich aus dem
// Internet kommt, behält an einer Portfreigabe seine Adresse. Dazu VPN
// (Tailscale, WireGuard — private Adressen und 100.64.0.0/10, dort
// verschlüsselt schon das Netz), der Vermittler und Proxys, die zur
// Verschlüsselung nichts sagen; für die warnt wie bisher die Verwaltung
// (aussenadresse.go).

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"bobcine/internal/eingang"
)

// Codes und Texte dieser Datei.
const (
	codeNurVerschluesselt = "nur_verschluesselt"
	codeFernzugriffAus    = "fernzugriff_aus"

	nurVerschluesseltText      = "Von unterwegs nur verschlüsselt: {adresse}"
	nurVerschluesseltOhneText  = "Von unterwegs nur verschlüsselt (https)."
	nurVerschluesseltProxyText = "Von unterwegs nur verschlüsselt: Der Reverse-Proxy muss HTTPS annehmen."
	fernzugriffAusText         = "„Von unterwegs schauen“ ist auf diesem Server ausgeschaltet."
)

// internetWeg: wie eine Anfrage aus dem Internet hereinkam.
type internetWeg struct {
	// direkt: ohne Proxy und Vermittler — über eine Portfreigabe.
	direkt bool
	// klartext: ein Stück des Wegs durchs Internet war unverschlüsselt.
	klartext bool
	// verdeckt: Als Absender steht der Router da. Fast immer ein Gerät zu
	// Hause (Hairpin-NAT) — kein Beweis, dass es von unterwegs geht.
	verdeckt bool
	// unklar: Docker setzt sein Gateway als Absender ein, für das Handy im
	// Wohnzimmer wie für eines in den Ferien. Gilt für alle Regeln als aus
	// dem Internet, als Beweis dafür aber nicht (fern_ampel.go).
	unklar bool
	// proxy: klartext, aber beim Reverse-Proxy — umleiten hilft dort nicht.
	proxy bool
}

// internetWegVon ordnet eine Anfrage ein. Die Nullwerte heissen: zu Hause,
// VPN, Vermittler, oder nicht sicher zu sagen.
func (s *Server) internetWegVon(r *http.Request) internetWeg {
	if v, _ := r.Context().Value(ctxVonAussen).(bool); v {
		return internetWeg{}
	}
	ip := absenderIP(r)
	proto := weitergereichtProto(r)
	if oeffentlicheIP(ip) && !imHeimnetz(ip) {
		klartext := r.TLS == nil && proto != "https"
		if klartext && ip.To4() == nil {
			// In Docker mit eigenem IPv6-Netz sieht Bobcine das Präfix des
			// Heimnetzes nicht, und die Geräte im Wohnzimmer haben eine
			// globale Adresse. Den Namen eines Heimnetzes („nas.local") löst
			// aber niemand im Internet auf: Wer so fragt, ist zu Hause — oder
			// gibt sich so aus und verrät dann nur sich selbst.
			_, _, _, sicht := netze.aktuell()
			name, _ := hostUndPort(r.Host)
			klartext = !(sicht.bruecke && heimischerHost(name))
		}
		return internetWeg{direkt: true, klartext: klartext}
	}
	for _, k := range weitergereichtKoepfe {
		if r.Header.Get(k) != "" {
			if proto == "http" && r.TLS == nil {
				if zuletzt := letzterWeitergereicht(r); oeffentlicheIP(zuletzt) && !imHeimnetz(zuletzt) {
					return internetWeg{klartext: true, proxy: true}
				}
			}
			return internetWeg{}
		}
	}
	if ueberGateway(ip) {
		name, port := hostUndPort(r.Host)
		if s.istFreigabePort(port) && oeffentlicherName(name) {
			_, _, _, sicht := netze.aktuell()
			return internetWeg{direkt: true, verdeckt: !sicht.bruecke, unklar: sicht.bruecke, klartext: sicht.bruecke && r.TLS == nil}
		}
	}
	return internetWeg{}
}

// NurVerschluesselt steht vor allem, was Bobcine ausliefert (cmd/bobcine).
func (s *Server) NurVerschluesselt(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		weg := s.internetWegVon(r)
		if weg == (internetWeg{}) || r.URL.Path == "/api/v1/health" {
			h.ServeHTTP(w, r)
			return
		}
		aus := weg.direkt && s.fernAusgeschaltet()
		if !aus && (!weg.klartext || istTestseite(r)) {
			h.ServeHTTP(w, r)
			return
		}
		s.aussenAnfrage(r) // auch eine Absage zeigt: Der Port ist offen
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cache-Control", "no-store")
		hd.Set(kopfSprache, s.anfrageSprache(r))
		if r.ContentLength != 0 {
			// Den Inhalt (vielleicht eine PIN) gar nicht erst abholen.
			hd.Set("Connection", "close")
		}
		adresse := ""
		if !aus && !weg.proxy {
			adresse = s.verschluesselteAdresse(r)
		}
		text := tr(w, fernzugriffAusText)
		switch {
		case aus:
		case adresse != "":
			text = tr(w, nurVerschluesseltText, "adresse", adresse)
		case weg.proxy:
			text = tr(w, nurVerschluesseltProxyText)
		default:
			text = tr(w, nurVerschluesseltOhneText)
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			if adresse != "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
				// 307: gilt nur jetzt. Ein Browser, der sich die Umleitung
				// dauerhaft merkt (301, 308), käme mit demselben Namen zu
				// Hause nicht mehr ohne Zertifikatswarnung herein.
				http.Redirect(w, r, adresse+r.URL.RequestURI(), http.StatusTemporaryRedirect)
				return
			}
			http.Error(w, text, http.StatusForbidden)
			return
		}
		antwort := map[string]string{"error": text, "code": codeNurVerschluesselt}
		if aus {
			antwort["code"] = codeFernzugriffAus
		} else if adresse != "" {
			antwort["adresse"] = adresse
		}
		writeJSON(w, http.StatusForbidden, antwort)
	})
}

// verschluesselteAdresse: dieselbe Adresse mit https:// — gleicher Name,
// gleicher Port. Leer, wenn Bobcine den Namen nicht kennt (sonst liesse sich
// die Umleitung auf fremde Seiten lenken) oder gerade kein HTTPS spricht.
func (s *Server) verschluesselteAdresse(r *http.Request) string {
	if s.zertifikatAbdruck() == "" || !s.hostErlaubt(r) {
		return ""
	}
	name, port := hostUndPort(r.Host)
	if port == "" {
		port = "80"
	}
	a, err := aussenAdresseLesen("https://" + net.JoinHostPort(name, port))
	if err != nil {
		return ""
	}
	return a.Text()
}

// weitergereichtProto: was der nächste Proxy über die Verschlüsselung sagt —
// "https", "http" oder leer.
func weitergereichtProto(r *http.Request) string {
	p := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]))
	if p == "https" || p == "http" {
		return p
	}
	fwd := strings.ToLower(strings.ReplaceAll(r.Header.Get("Forwarded"), `"`, ""))
	switch {
	case strings.Contains(fwd, "proto=https"):
		return "https"
	case strings.Contains(fwd, "proto=http"):
		return "http"
	}
	return ""
}

// letzterWeitergereicht: das Gerät, das beim nächsten Proxy anklopfte — der
// letzte Eintrag in X-Forwarded-For, den er selbst anhängt.
func letzterWeitergereicht(r *http.Request) net.IP {
	alle := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	letzter := strings.TrimSpace(alle[len(alle)-1])
	if letzter == "" {
		letzter = strings.TrimSpace(r.Header.Get("X-Real-Ip"))
	}
	if h, _, err := net.SplitHostPort(letzter); err == nil {
		letzter = h
	}
	return net.ParseIP(strings.Trim(letzter, "[]"))
}

// oeffentlicheIP: eine Adresse aus dem Internet (eingang.Oeffentlich).
func oeffentlicheIP(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	return ok && eingang.Oeffentlich(a)
}

// ueberGateway: Die Anfrage kommt vom Gateway eines eigenen Netzes, und das
// ist nicht ausdrücklich als Heimnetz eingetragen.
func ueberGateway(ip net.IP) bool {
	if ip == nil {
		return false
	}
	gateways, _, _, _ := netze.aktuell()
	return gateways[ip.String()] && !imHeimnetz(ip)
}

// oeffentlicherName: ein Name oder eine Adresse, unter der man Bobcine nur aus
// dem Internet erreicht. VPN-Namen (*.ts.net) und 100.64.0.0/10 nicht.
func oeffentlicherName(name string) bool {
	if name == "" || heimischerHost(name) || vpnHost(name) {
		return false
	}
	if ip := net.ParseIP(name); ip != nil {
		return oeffentlicheIP(ip)
	}
	return true
}

// vpnHost: ein Name oder eine Adresse in einem privaten, selbst
// verschlüsselten Netz. ts.net gehört Tailscale und löst nur dort auf —
// oder über Tailscale Funnel, das immer HTTPS spricht.
func vpnHost(name string) bool {
	if ip := net.ParseIP(name); ip != nil {
		return !oeffentlicheIP(ip) && !ip.IsLoopback() && !ip.IsUnspecified() && !ip.IsLinkLocalUnicast()
	}
	return strings.HasSuffix(name, ".ts.net")
}

// hostUndPort zerlegt einen Host-Kopf; der Name klein, ohne Klammern und
// Punkt am Ende.
func hostUndPort(h string) (string, string) {
	u, err := url.Parse("x://" + h)
	if err != nil {
		return "", ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), u.Port()
}
