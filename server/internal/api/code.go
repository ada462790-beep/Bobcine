// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Anmelden mit Code — für den Fernseher, wo Tippen mit der Fernbedienung
// eine Qual ist.
//
// 1. Der Fernseher fragt einen Code an (POST /code/start) und zeigt ihn
//    gross an: „Gib 482 913 auf deinem Handy ein".
// 2. Wer schon angemeldet ist — am Handy, im Browser —, gibt ihn ein
//    (POST /code/approve). Damit gibt er sein eigenes Profil frei.
// 3. Der Fernseher fragt alle paar Sekunden nach (GET /code/{geheim})
//    und bekommt, sobald freigegeben, ein eigenes Gerät-Token.
//
// Der Fernseher kennt neben dem Code ein langes Geheimnis; nur damit
// lässt sich das Token abholen. Wer den Code am Bildschirm abliest,
// kann damit nichts anfangen, ausser ihn für das eigene Profil
// freizugeben. Codes gelten fünf Minuten und nur einmal; Fehlversuche
// beim Eingeben werden je Konto gebremst.

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

const codeGueltig = 5 * time.Minute

const codeUnterwegsOhnePinText = "Dieser Code kommt von einem Gerät unterwegs. Von unterwegs lässt sich nur ein Profil mit PIN oder Passwort anmelden – bitte zuerst eine PIN festlegen."

type codeAnfrage struct {
	code      string
	geheim    string
	geraet    string
	art       string
	bis       time.Time
	accountID string // gesetzt, sobald freigegeben
	token     string
	abgeholt  bool
	// aussen: die Anfrage kam von unterwegs, nicht aus dem Heimnetz. Wer
	// den Code freigibt, bekommt das gesagt — „gib mal diesen Code ein"
	// ist ein beliebter Trick, um an ein fremdes Profil zu kommen.
	aussen bool
	// geprueft: jemand hat den Code schon eingegeben (Prüfen) — er wird
	// nicht mehr verdrängt (aussenPlatz).
	geprueft bool
}

type codeStelle struct {
	mu       sync.Mutex
	nachCode map[string]*codeAnfrage
	nachGeh  map[string]*codeAnfrage
	fehl     map[string][]time.Time
}

// Von unterwegs: höchstens so viele offene Anfragen gleichzeitig. Ein
// Fernseher braucht eine. Von aussen kommen alle über denselben Weg (der
// Vermittler nennt die Adresse des Geräts nicht), und vor dem Koppeln hat
// ein Fernseher noch kein Konto — es gibt nichts, wonach sich je Gerät
// zählen liesse.
//
// Die Grenze hält die Liste klein, damit ein vertippter Code beim
// Freigeben kaum je den eines Fremden trifft. Sie ist aber kein Werkzeug
// zum Aussperren: Ist sie voll, weicht die älteste offene Anfrage von
// unterwegs der neuen, statt dass jede neue abgelehnt wird. Wer dauernd
// Codes anfragt, verkürzt so nur die Lebenszeit der eigenen und fremder
// Codes von unterwegs — einen Code, den jemand schon zum Freigeben
// eingegeben hat (Prüfen), verdrängt er nicht mehr. Die Anfragen von zu
// Hause zählen hier nicht und werden nie verdrängt. Raten hilft ohnehin
// nicht: Ein Code öffnet nur das Profil dessen, der ihn freigibt, und das
// Freigeben wird je Konto gebremst (codeFreigeben).
const codeAussenOffen = 60

// aussenPlatz macht (unter c.mu) Platz für eine Anfrage von unterwegs:
// Ist die Grenze erreicht, fällt die älteste offene, noch nicht geprüfte
// Anfrage von unterwegs weg. false: alle offenen sind schon geprüft.
func (c *codeStelle) aussenPlatz(jetzt time.Time) bool {
	offen := 0
	var aeltester *codeAnfrage
	for _, a := range c.nachCode {
		if !a.aussen || a.accountID != "" || !jetzt.Before(a.bis) {
			continue
		}
		offen++
		if !a.geprueft && (aeltester == nil || a.bis.Before(aeltester.bis)) {
			aeltester = a
		}
	}
	if offen < codeAussenOffen {
		return true
	}
	if aeltester == nil {
		return false
	}
	delete(c.nachCode, aeltester.code)
	delete(c.nachGeh, aeltester.geheim)
	return true
}

var codes = codeStelle{nachCode: map[string]*codeAnfrage{}, nachGeh: map[string]*codeAnfrage{}, fehl: map[string][]time.Time{}}

// aufraeumen (unter c.mu) nimmt abgelaufene Anfragen weg. Gibt die Tokens
// zurück, die freigegeben, aber nie abgeholt wurden — der Aufrufer meldet
// sie ab (ausserhalb von c.mu). Sonst stünde ein Gerät in der Liste, das
// es nie gab, mit einer Anmeldung, die niemand kennt.
func (c *codeStelle) aufraeumen() []string {
	var verwaist []string
	for k, a := range c.nachCode {
		if time.Now().After(a.bis.Add(time.Minute)) {
			delete(c.nachCode, k)
			delete(c.nachGeh, a.geheim)
			if a.token != "" && !a.abgeholt {
				verwaist = append(verwaist, a.token)
			}
		}
	}
	return verwaist
}

// verwaisteAbmelden meldet freigegebene, nie abgeholte Tokens ab.
func (s *Server) verwaisteAbmelden(r *http.Request, tokens []string) {
	for _, tok := range tokens {
		if _, dev, err := s.st.LookupToken(r.Context(), tok); err == nil && dev != nil {
			_ = s.st.RevokeToken(r.Context(), dev.TokenHash)
		}
	}
}

func sechsZiffern() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	return fmt.Sprintf("%06d", n.Int64())
}

// codeStart: der Fernseher fragt einen Code an. Ohne Anmeldung.
func (s *Server) codeStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DeviceName string `json:"deviceName"`
		DeviceKind string `json:"deviceKind"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	name := kuerzen(in.DeviceName, 60)
	if name == "" {
		name = "Fernseher"
	}
	kind := kuerzen(in.DeviceKind, 20)
	if kind == "" {
		kind = "tv"
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	a := &codeAnfrage{geheim: base64.RawURLEncoding.EncodeToString(b), geraet: name, art: kind,
		bis: time.Now().Add(codeGueltig), aussen: vonAussen(r)}

	codes.mu.Lock()
	verwaist := codes.aufraeumen()
	if len(verwaist) > 0 {
		codes.mu.Unlock()
		s.verwaisteAbmelden(r, verwaist)
		codes.mu.Lock()
	}
	if len(codes.nachCode) > 500+codeAussenOffen {
		codes.mu.Unlock()
		fail(w, http.StatusTooManyRequests, "gerade zu viele offene Anfragen")
		return
	}
	if a.aussen && !codes.aussenPlatz(time.Now()) {
		codes.mu.Unlock()
		fail(w, http.StatusTooManyRequests, "gerade zu viele Anfragen von unterwegs — bitte später noch einmal")
		return
	}
	for {
		a.code = sechsZiffern()
		if _, belegt := codes.nachCode[a.code]; !belegt {
			break
		}
	}
	codes.nachCode[a.code] = a
	codes.nachGeh[a.geheim] = a
	codes.mu.Unlock()

	ok(w, map[string]any{"code": a.code, "geheim": a.geheim, "gueltigSek": int(codeGueltig.Seconds())})
}

// codeAbfragen: der Fernseher fragt nach. 202 = noch nicht, 200 = Token,
// 410 = abgelaufen oder schon abgeholt.
func (s *Server) codeAbfragen(w http.ResponseWriter, r *http.Request) {
	codes.mu.Lock()
	a, da := codes.nachGeh[r.PathValue("geheim")]
	if !da || time.Now().After(a.bis) && a.accountID == "" || a.abgeholt {
		codes.mu.Unlock()
		fail(w, http.StatusGone, "der code ist abgelaufen")
		return
	}
	if a.accountID == "" {
		codes.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "wartet"})
		return
	}
	a.abgeholt = true
	tok, accID := a.token, a.accountID
	delete(codes.nachCode, a.code)
	delete(codes.nachGeh, a.geheim)
	codes.mu.Unlock()

	acc, err := s.st.Account(r.Context(), accID)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, s.mitAdresseAussen(map[string]any{"token": tok, "account": acc}))
}

// codeFreigeben: wer angemeldet ist, gibt den Code für das eigene Profil frei.
func (s *Server) codeFreigeben(w http.ResponseWriter, r *http.Request) {
	acc := accountOf(r)
	var in struct {
		Code string `json:"code"`
		// Pruefen: nur nachsehen, welches Gerät das ist und ob es von
		// unterwegs fragt — noch nicht freigeben.
		Pruefen bool `json:"pruefen"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	code := strings.Map(func(c rune) rune {
		if c >= '0' && c <= '9' {
			return c
		}
		return -1
	}, in.Code)

	codes.mu.Lock()
	// Bremse: fünf falsche Codes in fünf Minuten, dann eine Minute Pause.
	var frisch []time.Time
	for _, t := range codes.fehl[acc.ID] {
		if time.Since(t) < 5*time.Minute {
			frisch = append(frisch, t)
		}
	}
	codes.fehl[acc.ID] = frisch
	if len(frisch) >= 5 && time.Since(frisch[len(frisch)-1]) < time.Minute {
		codes.mu.Unlock()
		fail(w, http.StatusTooManyRequests, "zu viele Versuche — eine Minute warten")
		return
	}
	a, da := codes.nachCode[code]
	if !da || time.Now().After(a.bis) || a.accountID != "" {
		codes.fehl[acc.ID] = append(codes.fehl[acc.ID], time.Now())
		codes.mu.Unlock()
		fail(w, http.StatusNotFound, "diesen code gibt es nicht oder er ist abgelaufen")
		return
	}
	geraet, art, aussen := a.geraet, a.art, a.aussen
	// Von unterwegs öffnet sich nur ein Profil mit PIN oder Passwort
	// (unlock). Über einen Code von unterwegs ginge es sonst doch: Ein
	// Kind tippt am eigenen Tablet „mal schnell diesen Code" ein, und ein
	// fremdes Gerät ist im ungeschützten Profil angemeldet.
	if aussen && (acc.LockKind == "" || acc.LockKind == "none") {
		codes.mu.Unlock()
		failCode(w, http.StatusForbidden, "code_unterwegs_ohne_pin", codeUnterwegsOhnePinText)
		return
	}
	a.geprueft = true
	if in.Pruefen {
		codes.mu.Unlock()
		ok(w, map[string]any{"geraet": geraet, "art": art, "unterwegs": aussen})
		return
	}
	codes.mu.Unlock()

	tok, err := s.st.IssueToken(r.Context(), acc.ID, geraet, art)
	if err != nil {
		failErr(w, err)
		return
	}
	codes.mu.Lock()
	if a.accountID != "" {
		codes.mu.Unlock()
		// Das eben ausgegebene Token wird nie abgeholt — gleich wieder weg.
		if acc2, dev, err := s.st.LookupToken(r.Context(), tok); err == nil && acc2.ID == acc.ID {
			_ = s.st.RevokeToken(r.Context(), dev.TokenHash)
		}
		fail(w, http.StatusConflict, "schon freigegeben")
		return
	}
	a.accountID, a.token = acc.ID, tok
	a.bis = time.Now().Add(codeGueltig) // Zeit zum Abholen
	codes.mu.Unlock()

	s.st.Log(r.Context(), "info", "anmeldung", "ein Gerät hat sich mit Code angemeldet")
	ok(w, map[string]any{"geraet": geraet, "unterwegs": aussen})
}
