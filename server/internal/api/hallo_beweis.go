// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Der Beweis vor dem Token: POST /hello/beweis.
//
// Die Apps wechseln selbst zwischen der Adresse zu Hause und der eigenen
// Adresse von aussen (aussenadresse.go). Die Kennung aus /hello allein
// genügt dafür nicht: Sie ist öffentlich. Wer im Heimnetz ein falsches
// /hello unterschiebt (zu Hause oft http), könnte eine eigene Adresse als
// „adresseAussen" eintragen lassen und dort die echte Kennung zeigen — das
// Gerät schickte unterwegs sein Token dorthin.
//
// Darum fragt die App vor dem ersten Token an eine Adresse nach einem
// Beweis, den nur der echte Server geben kann:
//
//	→ {"nonce": "<32 Zufallsbyte, base64url>", "geraet": "<16 Hex>", "adresse": "<wohin die App spricht>"}
//	← {"beweis": base64url(HMAC-SHA256(SHA-256(token), "bobcine-beweis-v1|" + nonce + "|" + kennung + "|" + adresse))}
//
//   - Der Schlüssel ist der Prüfwert des Tokens, den der Server ohnehin
//     speichert (store.IssueToken) — das Token selbst kennt er nicht. Die
//     App rechnet ihn aus dem Token.
//   - „geraet" ist store.BeweisKennung: Damit findet der Server den
//     Prüfwert, ohne dass etwas davon über die Leitung geht.
//   - „adresse" steckt im Beweis. Der Server rechnet ihn nur für eine
//     eigene Adresse (eigeneBeweisAdresse) — sonst könnte ein falscher
//     Server die Frage einfach an den echten weiterreichen und dessen
//     Antwort zurückgeben.
//   - Unbekanntes Gerät oder fremde Adresse: eine Antwort derselben Form
//     mit einem Zufallsschlüssel. Von aussen lässt sich so nicht erfragen,
//     welche Geräte es gibt.
//   - Mit "v": 2 steckt zusätzlich das Zertifikat im Beweis, mit dem sich
//     Bobcine auf dieser Verbindung ausgewiesen hat:
//     HMAC(…, "bobcine-beweis-v2|" + nonce + "|" + kennung + "|" + adresse + "|" + sha256(zertifikat)).
//     Die App rechnet mit dem Zertifikat, das sie selbst gesehen hat. Sitzt
//     jemand dazwischen und reicht die Frage durch, sind es zwei
//     verschiedene, und der Beweis passt nicht. So lässt sich auch einem
//     selbst ausgestellten Zertifikat trauen, das keine Stelle bürgt. Ohne
//     TLS bis zu Bobcine (http, Reverse-Proxy) bleibt das Feld leer, und
//     der Beweis passt nie zu einem gesehenen Zertifikat.
//   - Gebremst je Absender wie die übrigen Wege ohne Anmeldung; ins
//     Protokoll kommt nichts.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// beweisPraefix: Version des Verfahrens, steht vorn in jeder Nachricht.
const (
	beweisPraefix  = "bobcine-beweis-v1|"
	beweisPraefix2 = "bobcine-beweis-v2|"
)

// beweisAnfrageText: was eine kaputte Anfrage zurückbekommt.
const beweisAnfrageText = "die anfrage für den beweis ist ungültig"

// beweisAdresseMax: so lang darf „adresse" sein (wie in den Apps).
const beweisAdresseMax = 300

// Bremse: von zu Hause je Absender, von unterwegs (alle mit derselben
// Adresse, siehe quelle) eine gemeinsame, grosszügigere Grenze. Ein Gerät
// braucht einen Beweis je Netzwechsel. Ist die gemeinsame Grenze voll
// (jemand flutet die Adresse von aussen), kommen bekannte Geräte trotzdem
// durch, je Gerät mit der Grenze von zu Hause — sonst sperrte ein Fremder
// mit zehn Anfragen je Sekunde alle Apps von unterwegs aus.
const (
	beweisFenster       = time.Minute
	beweisJeFenster     = 30
	beweisAussenFenster = 600
)

var beweisTakt = struct {
	mu   sync.Mutex
	nach map[string][]time.Time
}{nach: map[string][]time.Time{}}

// beweisErlaubt zählt eine Anfrage und sagt, ob sie noch Platz hat.
func beweisErlaubt(schluessel string, jetzt time.Time) bool {
	grenze := beweisJeFenster
	if schluessel == bremseAussen {
		grenze = beweisAussenFenster
	}
	beweisTakt.mu.Lock()
	defer beweisTakt.mu.Unlock()
	if len(beweisTakt.nach) > 4096 {
		// Aufräumen, damit viele Absender den Speicher nicht füllen.
		for k, v := range beweisTakt.nach {
			if len(v) == 0 || jetzt.Sub(v[len(v)-1]) >= beweisFenster {
				delete(beweisTakt.nach, k)
			}
		}
	}
	frisch := beweisTakt.nach[schluessel][:0:0]
	for _, t := range beweisTakt.nach[schluessel] {
		if jetzt.Sub(t) < beweisFenster {
			frisch = append(frisch, t)
		}
	}
	if len(frisch) >= grenze {
		beweisTakt.nach[schluessel] = frisch
		return false
	}
	beweisTakt.nach[schluessel] = append(frisch, jetzt)
	return true
}

// beweisAttrappe: der Schlüssel für Antworten ohne Treffer — einmal je
// Lauf gewürfelt.
var beweisAttrappe = sync.OnceValue(func() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
})

// BeweisRechnen: der Beweis wie oben beschrieben. Die Apps rechnen
// dasselbe (Aussenweg.kt, Aussenweg.swift, aussenweg.go).
func BeweisRechnen(schluessel []byte, nonce, kennung, adresse string) string {
	m := hmac.New(sha256.New, schluessel)
	m.Write([]byte(beweisPraefix + nonce + "|" + kennung + "|" + adresse))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// BeweisRechnen2: der an das Zertifikat gebundene Beweis. zertifikat ist
// SHA-256 über das Zertifikat (DER), 64 kleine Hexziffern.
func BeweisRechnen2(schluessel []byte, nonce, kennung, adresse, zertifikat string) string {
	m := hmac.New(sha256.New, schluessel)
	m.Write([]byte(beweisPraefix2 + nonce + "|" + kennung + "|" + adresse + "|" + zertifikat))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// halloBeweis: POST /api/v1/hello/beweis (ohne Anmeldung).
func (s *Server) halloBeweis(w http.ResponseWriter, r *http.Request) {
	q := quelle(r)
	if q != bremseAussen && !beweisErlaubt(q, time.Now()) {
		fail(w, http.StatusTooManyRequests, wartetext(w, beweisFenster))
		return
	}
	var in struct {
		Nonce   string `json:"nonce"`
		Geraet  string `json:"geraet"`
		Adresse string `json:"adresse"`
		V       int    `json:"v"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.V != 0 && in.V != 1 && in.V != 2 {
		fail(w, http.StatusBadRequest, beweisAnfrageText)
		return
	}
	roh, err := base64.RawURLEncoding.DecodeString(in.Nonce)
	if err != nil || len(roh) != 32 || len(in.Nonce) != 43 {
		fail(w, http.StatusBadRequest, beweisAnfrageText)
		return
	}
	g, err := hex.DecodeString(in.Geraet)
	if err != nil || len(g) != 8 || in.Geraet != strings.ToLower(in.Geraet) {
		fail(w, http.StatusBadRequest, beweisAnfrageText)
		return
	}
	if in.Adresse == "" || len(in.Adresse) > beweisAdresseMax {
		fail(w, http.StatusBadRequest, beweisAnfrageText)
		return
	}
	var kennung [8]byte
	copy(kennung[:], g)

	schluessel := beweisAttrappe()
	pruefwert, gefunden, err := s.st.TokenFuerBeweis(r.Context(), kennung)
	if err != nil {
		failErr(w, err)
		return
	}
	if q == bremseAussen {
		jetzt := time.Now()
		frei := beweisErlaubt(bremseAussen, jetzt)
		if !frei && gefunden {
			frei = beweisErlaubt("geraet:"+in.Geraet, jetzt)
		}
		if !frei {
			fail(w, http.StatusTooManyRequests, wartetext(w, beweisFenster))
			return
		}
	}
	if gefunden && s.eigeneBeweisAdresse(r, in.Adresse) {
		schluessel = pruefwert[:]
	}
	if in.V == 2 {
		ok(w, map[string]string{"beweis": BeweisRechnen2(schluessel, in.Nonce, s.serverKennung(r.Context()), in.Adresse, zertifikatDerVerbindung(r))})
		return
	}
	ok(w, map[string]string{"beweis": BeweisRechnen(schluessel, in.Nonce, s.serverKennung(r.Context()), in.Adresse)})
}

// eigeneBeweisAdresse: Ist „adresse" eine, unter der dieser Server
// wirklich erreichbar ist?
//
//   - Die eigene Adresse von aussen (Verwaltung oder BOBCINE_HOSTS), genau
//     so, wie /hello sie nennt — von überall.
//     Mit http:// (ein VPN) nur für Anfragen, die selbst aus einem
//     privaten Netz kommen: In einem fremden WLAN kann jemand dieselbe
//     Adresse haben und die Frage über das Internet hierher weiterreichen.
//     Den Beweis bekäme sonst er, und danach das Token im Klartext.
//   - Eine Adresse im Heimnetz (private IP, Name ohne Punkt, .local …),
//     aber nur für Anfragen, die nachweislich von zu Hause kommen.
//
// Nicht r.Host: Den bestimmt, wer die Anfrage weiterreicht.
func (s *Server) eigeneBeweisAdresse(r *http.Request, adresse string) bool {
	if a, err := aussenAdresseLesen(adresse); err == nil && strings.Contains(adresse, "://") {
		if slices.Contains(strings.Fields(s.AussenUrsprung()), a.Text()) && (a.Verschluesselt() || ausPrivatemNetz(r)) {
			return true
		}
	}
	if !herkunftVon(r).ZuHause {
		return false
	}
	u, err := url.Parse(adresse)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	return heimischerHost(u.Hostname())
}

// ausPrivatemNetz: direkt von einem Gerät zu Hause oder im VPN — nicht aus
// dem Internet, auch nicht über Vermittler oder Reverse-Proxy. Hinter einer
// Docker-Bridge steht statt des Absenders das Gateway da; das gilt hier
// weiter als privat, sonst kämen Geräte über ein VPN nicht mehr herein.
func ausPrivatemNetz(r *http.Request) bool {
	if v, _ := r.Context().Value(ctxVonAussen).(bool); v {
		return false
	}
	privat := func(ip net.IP) bool { return ip != nil && (!oeffentlicheIP(ip) || imHeimnetz(ip)) }
	if !privat(absenderIP(r)) {
		return false
	}
	for _, k := range weitergereichtKoepfe {
		if r.Header.Get(k) != "" {
			// „tailscale serve" etwa nennt so das Gerät im VPN.
			return privat(letzterWeitergereicht(r))
		}
	}
	return true
}

// heimischerHost: ein Name oder eine Adresse, die es nur im Heimnetz gibt —
// dafür stellt keine öffentliche Stelle ein Zertifikat aus, und von
// aussen führt er nirgendwohin. Strenger als hostNameErlaubt: keine
// öffentlichen IP-Adressen, und nur die Endungen aus heimnetzEndungen
// (dort ohne die öffentliche Endung .box, nur .fritz.box).
func heimischerHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
	}
	if host == "localhost" || !strings.Contains(host, ".") {
		return true
	}
	for _, e := range heimnetzEndungen {
		if strings.HasSuffix(host, e) {
			return true
		}
	}
	return false
}
