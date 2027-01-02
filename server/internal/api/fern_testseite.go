// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Die Testseite: http://name:8097/von-unterwegs/<code>.
//
// Die Verwaltung zeigt sie als QR-Code. Wer ihn mit dem Handy im Mobilnetz
// scannt, sieht „Es funktioniert" — ohne App, ohne Anmeldung und ohne
// Zertifikatswarnung, denn die Seite darf als einzige unverschlüsselt aus
// dem Internet geöffnet werden (fern_klartext.go). Sie verrät nichts ausser,
// dass hier ein Bobcine steht. Der Code ist zufällig, gilt eine Viertelstunde
// und beweist zweierlei: Der Port ist offen, und die Adresse in der Anfrage
// stammt aus der Verwaltung und nicht von einem Fremden, der einen Host-Kopf
// erfindet. Einen Zugang gibt er nicht.

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"html/template"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	testPfad    = "/von-unterwegs/"
	testGueltig = 15 * time.Minute
)

// fernTest: der laufende Test (unter fernStelle.mu).
type fernTest struct {
	code string
	bis  time.Time
	// zuHause: zuletzt aus dem Heimnetz geöffnet statt von unterwegs.
	zuHause time.Time
}

func istTestseite(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, testPfad) && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

// testCode: der gültige Code; ein neuer, wenn der alte bald abläuft.
func (s *Server) testCode() (string, time.Time) {
	s.fern.mu.Lock()
	defer s.fern.mu.Unlock()
	if s.fern.test.code == "" || time.Until(s.fern.test.bis) < testGueltig/3 {
		b := make([]byte, 15)
		if _, err := rand.Read(b); err != nil {
			return "", time.Time{}
		}
		s.fern.test = fernTest{code: strings.ToLower(base32.StdEncoding.EncodeToString(b)), bis: time.Now().Add(testGueltig)}
	}
	return s.fern.test.code, s.fern.test.bis
}

var testVorlage = template.Must(template.New("").Parse(`<!doctype html>
<html lang="{{.Sprache}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><title>Bobcine</title><style>
:root{color-scheme:light dark;--g:#f2f2f7;--t:#1c1c1e;--l:#5b5b60;--z:{{if .Gut}}#1f7a37{{else}}#a35200{{end}}}
@media(prefers-color-scheme:dark){:root{--g:#000;--t:#f5f5f7;--l:#a1a1a6;--z:{{if .Gut}}#4cd964{{else}}#ffb340{{end}}}}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--g);color:var(--t);font:17px/1.5 -apple-system,system-ui,"Segoe UI",Roboto,sans-serif}
main{max-width:22rem;padding:2rem;text-align:center}svg{width:4rem;height:4rem;color:var(--z)}h1{font-size:1.5rem;line-height:1.25;margin:1rem 0 .5rem}p{margin:0;color:var(--l)}a{display:inline-block;margin-top:1.5rem;padding:.75rem 1.5rem;border-radius:999px;background:var(--t);color:var(--g);font-weight:600;text-decoration:none}</style></head>
<body><main><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{{if .Gut}}<circle cx="12" cy="12" r="9"/><path d="m8 12.5 2.7 2.7L16 9.5"/>{{else}}<path d="M12 4 2.8 19.5h18.4z"/><path d="M12 10v4.5M12 17v.01"/>{{end}}</svg>
<h1>{{.Titel}}</h1><p>{{.Text}}</p>{{if .Fragen}}<a href="{{.Fragen}}">{{.Ja}}</a>{{end}}</main></body></html>
`))

// TestSeite liefert die Testseite aus (cmd/bobcine, neben der Web-App).
func (s *Server) TestSeite() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set(kopfSprache, s.anfrageSprache(r))
		hd.Set("Content-Type", "text/html; charset=utf-8")
		hd.Set("Cache-Control", "no-store")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		fragen := ""
		seite := func(status int, gut bool, titel, text string) {
			w.WriteHeader(status)
			_ = testVorlage.Execute(w, map[string]any{"Sprache": spracheVon(w)[:2], "Gut": gut,
				"Titel": titel, "Text": text, "Fragen": fragen, "Ja": tr(w, "Ja, das WLAN ist aus")})
		}
		code := strings.TrimPrefix(r.URL.Path, testPfad)
		s.fern.mu.Lock()
		gilt := s.fern.test.code != "" && time.Now().Before(s.fern.test.bis) &&
			subtle.ConstantTimeCompare([]byte(code), []byte(s.fern.test.code)) == 1
		s.fern.mu.Unlock()
		if !gilt || !s.hostErlaubt(r) {
			seite(http.StatusNotFound, false, tr(w, "Dieser Code gilt nicht mehr"), tr(w, "Öffne in der Verwaltung noch einmal „Von unterwegs schauen“ und scanne den neuen Code."))
			return
		}
		wer, proxy := s.testseiteEinordnen(r)
		if wer == testVielleicht && bestaetigtOhneWlan(r) {
			wer = testVonAussen
		}
		switch wer {
		case testVonDaheim:
			s.fern.mu.Lock()
			s.fern.test.zuHause = time.Now()
			s.fern.mu.Unlock()
			seite(http.StatusOK, false, tr(w, "Du bist noch zu Hause"), tr(w, "Schalte am Handy das WLAN aus (und ein VPN, falls eines läuft) und lade diese Seite neu."))
			return
		case testVielleicht:
			fragen = code + "?wlan=aus"
			seite(http.StatusOK, false, tr(w, "Ist das WLAN an diesem Handy aus?"), tr(w, "Bobcine kann hier nicht erkennen, ob das Handy zu Hause ist. Schalte das WLAN aus und tippe dann auf den Knopf."))
			return
		}
		name, port := hostUndPort(r.Host)
		if port == "" {
			port = "443"
			if !proxy && r.TLS == nil {
				port = "80"
			}
		}
		if a, err := aussenAdresseLesen("https://" + net.JoinHostPort(name, port)); err == nil {
			s.fernBewiesen(r.Context(), a.Text(), proxy)
		}
		seite(http.StatusOK, true, tr(w, "Es funktioniert!"), tr(w, "Dein Bobcine ist von unterwegs erreichbar. Öffne jetzt die Bobcine-App – sie findet den Server von selbst."))
	})
}
