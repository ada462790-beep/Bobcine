// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Woher eine Anfrage kommt: von zu Hause oder von unterwegs.
//
// Zu Hause ist eine Anfrage nur, wenn alles dafür spricht: Sie kommt
// direkt (nicht über den Vermittler) von einer Adresse im Heimnetz, und
// kein Reverse-Proxy hat sie weitergereicht. Alles andere gilt als „von
// unterwegs" — lieber einmal zu streng als ein Kinderprofil im Internet.
//
// Von unterwegs gilt:
//   - keine Liste der Profile (sie verriete die Namen im Haushalt),
//   - anmelden nur mit Profilname und PIN oder Passwort, mit Code vom
//     Fernseher oder mit einer Einladung — ein Profil ohne PIN lässt sich
//     von aussen nicht öffnen,
//   - kein Einrichten des Servers.
//
// Wer schon angemeldet ist, merkt davon nichts: Ein Gerät, das sich zu
// Hause angemeldet hat, funktioniert unterwegs genauso.

import (
	"bobcine/internal/umgebung"
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type ctxHerkunft int

const ctxVonAussen ctxHerkunft = 0

// VonAussen markiert alle Anfragen, die über diesen Handler laufen, als
// „von unterwegs". Der Eingang für den Vermittler läuft hier durch.
func VonAussen(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxVonAussen, true)))
	})
}

// vonAussen sagt, ob eine Anfrage von unterwegs kommt.
func vonAussen(r *http.Request) bool {
	h := herkunftVon(r)
	return !h.ZuHause
}

// weitergereichtKoepfe: Angaben, die ein Reverse-Proxy davor setzt.
// Auch die selteneren: Ein Proxy auf einem anderen Gerät im Heimnetz, der
// nur einen davon setzt, liesse Anfragen aus dem Internet sonst als „zu
// Hause" durch.
var weitergereichtKoepfe = []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip", "X-Forwarded-Host", "Cf-Connecting-Ip",
	"X-Forwarded-Proto", "X-Forwarded-Server", "X-Original-Forwarded-For", "True-Client-Ip", "X-Client-Ip", "Via"}

// herkunft: wie Bobcine eine Anfrage einordnet, samt Grund. Dieselbe
// Entscheidung wie vonAussen — die Verwaltung zeigt sie nur an.
type herkunft struct {
	Adresse string `json:"adresse"`
	ZuHause bool   `json:"zuHause"`
	Grund   string `json:"grund"`
	Kopf    string `json:"kopf,omitempty"` // welcher weitergereichte Kopf
}

func herkunftVon(r *http.Request) herkunft {
	ip := absenderIP(r)
	h := herkunft{}
	if ip != nil {
		h.Adresse = ip.String()
	}
	if v, _ := r.Context().Value(ctxVonAussen).(bool); v {
		h.Grund = grundVermittler
		return h
	}
	// Ein Reverse-Proxy davor: Was er weiterreicht, kann von überall
	// kommen. Seinen Angaben, woher, glauben wir nicht.
	for _, k := range weitergereichtKoepfe {
		if r.Header.Get(k) != "" {
			h.Grund, h.Kopf = grundWeitergereicht, k
			return h
		}
	}
	// Private Adresse allein genügt nicht: Gateways der eigenen Netze und
	// alles ausserhalb von BOBCINE_HEIMNETZ zählen als unterwegs (heimnetz.go).
	h.ZuHause, h.Grund = heimnetzPruefen(ip)
	if h.Grund == grundGateway {
		gatewayMerken(h.Adresse)
	}
	return h
}

// Zuletzt gesehene Anfrage über ein Gateway. Kommen alle Geräte über das
// Gateway des Container-Netzes, verdeckt Docker die echten Adressen — die
// Verwaltung sagt es dann, auch wenn man sie selbst über den Vermittler
// öffnet.
var gatewaySpur struct {
	mu      sync.Mutex
	adresse string
	zuletzt time.Time
	anzahl  int64
}

func gatewayMerken(adresse string) {
	gatewaySpur.mu.Lock()
	gatewaySpur.adresse, gatewaySpur.zuletzt = adresse, time.Now()
	gatewaySpur.anzahl++
	gatewaySpur.mu.Unlock()
}

func gatewayGesehen() (string, time.Time, int64) {
	gatewaySpur.mu.Lock()
	defer gatewaySpur.mu.Unlock()
	return gatewaySpur.adresse, gatewaySpur.zuletzt, gatewaySpur.anzahl
}

func absenderIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return net.ParseIP(host)
}

// quelle ist der Schlüssel des Absenders für die Bremse. Über den
// Vermittler kommen alle mit derselben Adresse an, hinter einem
// Reverse-Proxy alle mit der Adresse des Proxys; ein Zähler für diese eine
// Adresse wäre einer für alle und liesse Fremde jede Anmeldung von
// unterwegs sperren. Darum gilt für alles, was nicht nachweislich zu
// Hause ist (herkunftVon), nur die gemeinsame, grosszügige Obergrenze
// (bremseAussen in bremse.go); gebremst wird dort je Profil bzw. Konto.
func quelle(r *http.Request) string {
	if !herkunftVon(r).ZuHause {
		return bremseAussen
	}
	if ip := absenderIP(r); ip != nil {
		return "quelle:" + ip.String()
	}
	return "quelle:?"
}

// ---------------------------------------------------------------- Hostnamen

// Gegen DNS-Rebinding: Eine fremde Webseite kann ihren Namen auf die
// Adresse des NAS umbiegen und dann Anfragen stellen, als käme sie von
// Bobcine selbst. Am Hostnamen erkennt man sie trotzdem. Für die Wege ohne
// Anmeldung (Einrichten, Profile, Anmelden, Einladung) muss der Name darum
// einer sein, den ein Heimnetz benutzt — eine IP-Adresse, „localhost", ein
// Name ohne Punkt, ein Name im Heimnetz (.local, .lan, .home …) — oder
// einer, der ausdrücklich erlaubt ist (BOBCINE_HOSTS, Name des Zertifikats,
// Adresse des Vermittlers, eigene Adresse von aussen aus der Verwaltung).
//
// Nur Endungen, die es im Internet nicht gibt — mit einer Ausnahme:
// .fritz.box (die FRITZ!Box hängt sie an jeden Gerätenamen im Heimnetz).
// .box selbst ist eine öffentliche Endung; jeder kann „irgendwas.box"
// kaufen und auf das NAS zeigen lassen. fritz.box gehört AVM (WIPO
// D2024-0706); andere Router-Namen unter .box (o2.box …) gehörten schon
// Fremden und bleiben draussen — wer sie benutzt, trägt den Namen in
// BOBCINE_HOSTS oder als eigene Adresse ein.

var heimnetzEndungen = []string{".local", ".lan", ".home", ".internal", ".home.arpa",
	".localdomain", ".fritz.box", ".intranet", ".private"}

// SetzeErlaubteHosts trägt weitere Namen ein, unter denen Bobcine erreichbar
// ist (etwa der Vermittler oder der Name im Zertifikat).
func (s *Server) SetzeErlaubteHosts(namen ...string) {
	for _, n := range namen {
		n = strings.ToLower(strings.TrimSpace(n))
		if h, _, err := net.SplitHostPort(n); err == nil {
			n = h
		}
		if n != "" {
			s.erlaubteHosts = append(s.erlaubteHosts, n)
		}
	}
}

func (s *Server) hostErlaubt(r *http.Request) bool {
	return s.hostNameErlaubt(r.Host)
}

// hostNameErlaubt: hostErlaubt für einen Namen (mit oder ohne Port).
func (s *Server) hostNameErlaubt(name string) bool {
	host := strings.ToLower(name)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	if host == "" {
		return false
	}
	if net.ParseIP(host) != nil || host == "localhost" || !strings.Contains(host, ".") {
		return true
	}
	for _, e := range heimnetzEndungen {
		if strings.HasSuffix(host, e) {
			return true
		}
	}
	for _, n := range s.erlaubteHosts {
		if host == n {
			return true
		}
	}
	for _, n := range strings.Split(umgebung.Wert("BOBCINE_HOSTS"), ",") {
		if n = strings.ToLower(strings.TrimSpace(n)); n != "" && host == n {
			return true
		}
	}
	// Die eigene Adresse von aussen aus der Verwaltung (aussenadresse.go).
	// Sie erlaubt nur den Namen; zu Hause ist die Anfrage deshalb nicht.
	if a := s.aussenWert(); a != nil && host == a.Host {
		return true
	}
	return false
}

// eigenerUrsprungsHost: hostNameErlaubt für den Host eines Ursprungs
// (Origin) — aber eine öffentliche IP-Adresse nur, wenn sie ausdrücklich
// eingetragen ist. Für den Host-Kopf genügt jede IP (DNS-Rebinding geht
// über Namen); eine fremde Webseite kann dagegen gut unter einer
// öffentlichen IP liegen.
func (s *Server) eigenerUrsprungsHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if ip := net.ParseIP(h); ip != nil && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
		if a := s.aussenWert(); a != nil && a.Host == ip.String() {
			return true
		}
		for _, n := range s.erlaubteHosts {
			if n == h {
				return true
			}
		}
		for _, n := range strings.Split(umgebung.Wert("BOBCINE_HOSTS"), ",") {
			if strings.ToLower(strings.TrimSpace(n)) == h {
				return true
			}
		}
		return false
	}
	return s.hostNameErlaubt(host)
}

// nurBekannterHost schützt die Wege ohne Anmeldung vor DNS-Rebinding.
func (s *Server) nurBekannterHost(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.hostErlaubt(r) {
			fail(w, http.StatusMisdirectedRequest,
				"Bobcine kennt den Namen „"+r.Host+"“ nicht. Wer Bobcine unter einem eigenen Namen "+
					"erreicht, trägt ihn in der Verwaltung unter „Von aussen erreichbar“ oder in BOBCINE_HOSTS ein.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && fremderUrsprung(r) {
			fail(w, http.StatusForbidden, "anfrage von einer fremden seite abgelehnt")
			return
		}
		h(w, r)
	}
}

// fremderUrsprung: Ein Browser schickte die Anfrage von einer anderen
// Seite aus. Vor der Anmeldung schützt kein Token: Öffnete jemand im
// Heimnetz eine bösartige Seite, solange Bobcine noch nicht eingerichtet
// ist, könnte sie sonst die Einrichtung mit einem Passwort des Angreifers
// abschicken (die Prüfung des Hostnamens greift bei einer IP-Adresse
// nicht). Browser schicken bei solchen Anfragen immer Origin mit, die
// Apps nie.
func fremderUrsprung(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return false
	}
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return true
	}
	if strings.EqualFold(u.Host, r.Host) {
		return false
	}
	// Ein Reverse-Proxy, der den Hostnamen umschreibt, nennt den alten
	// in X-Forwarded-Host. Eine fremde Seite kann diesen Kopf ohne
	// Vorabfrage nicht setzen (CORS).
	if fh := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); fh != "" && strings.EqualFold(u.Host, fh) {
		return false
	}
	return true
}

// zuHauseOffen: zu Hause und unter einem bekannten Namen ohne Anmeldung,
// sonst nur angemeldet.
func (s *Server) zuHauseOffen(h http.HandlerFunc) http.Handler {
	mitAnmeldung := s.requireAuth(h)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !vonAussen(r) && s.hostErlaubt(r) {
			h(w, r)
			return
		}
		mitAnmeldung.ServeHTTP(w, r)
	})
}
