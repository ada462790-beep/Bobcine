// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Ein Link für jemanden, der noch nie zu Hause war.
//
// Zwei Dinge braucht so jemand: den Weg zum Server samt dem Zertifikat, an
// dem ihn die App erkennt, und den Code, der das Profil anlegt. Bis v0.1.72
// waren das zwei Links, und der für die Einladung (https://name:8097/?…)
// endete vor der Warnung des Browsers, weil Bobcine sein Zertifikat selbst
// ausstellt. Jetzt trägt einer beides:
//
//	bobcine://verbinden?adresse=…&einladung=CODE&kennung=…&zertifikat=…
//
// Apps vor 0.1.73 lesen das Feld „einladung" nicht und verbinden nur; der
// Code lässt sich dort von Hand eintippen.
//
// Der Link kommt nur in der Antwort an die Verwaltung vor, die die Einladung
// eben angelegt hat — nicht im Protokoll und nicht in der Liste der offenen
// Einladungen.

import (
	"net/http"
	"net/url"
	"strings"
)

const verbindenLink = "bobcine://verbinden"

// linkAdresse: unter welcher Adresse jemand von aussen hereinkommen soll, und
// ob dort das eigene Zertifikat liegt. Ist am Port 443 noch nie jemand
// vorbeigekommen, steht dort wohl ein Reverse-Proxy mit einem anerkannten.
func (s *Server) linkAdresse() (adresse string, eigen bool) {
	adresse = s.fernTestAdresse(s.fernAdressen())
	a, err := aussenAdresseLesen(adresse)
	if err != nil {
		return "", false
	}
	if s.eigenesZertifikat() == "" {
		return adresse, false
	}
	for _, b := range s.fernBewiesenListe() {
		if b.Adresse == adresse {
			return adresse, !b.Proxy
		}
	}
	s.fern.mu.Lock()
	direkt := s.fern.direkt[adresse]
	s.fern.mu.Unlock()
	return adresse, direkt || s.istFreigabePort(a.Port)
}

// fernDirektMerken: Unter adresse war das eigene Zertifikat zu sehen.
func (s *Server) fernDirektMerken(adresse string) {
	s.fern.mu.Lock()
	defer s.fern.mu.Unlock()
	if s.fern.direkt[adresse] || len(s.fern.direkt) >= fernBewiesenMax {
		return
	}
	if s.fern.direkt == nil {
		s.fern.direkt = map[string]bool{}
	}
	s.fern.direkt[adresse] = true
}

// linkBauen: der Link zum Verbinden, mit einladung auch zum Einlösen. Leer,
// wenn es von aussen keinen Weg gibt.
func (s *Server) linkBauen(r *http.Request, einladung string) string {
	adresse, eigen := s.linkAdresse()
	if adresse == "" {
		return ""
	}
	q := url.Values{"adresse": {adresse}, "kennung": {s.serverKennung(r.Context())}}
	if eigen {
		q.Set("zertifikat", s.eigenesZertifikat())
	}
	if einladung != "" {
		q.Set("einladung", einladung)
	}
	return verbindenLink + "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
}

// neuesGeraet: der Link, mit dem ein Handy, das noch nie zu Hause war, den
// Server samt Zertifikat kennenlernt.
func (s *Server) neuesGeraet(r *http.Request) *fernCode {
	link := s.linkBauen(r, "")
	if link == "" {
		return nil
	}
	return &fernCode{Link: link, QR: qrBild(link)}
}

// einladungAussen: was eine neue Einladung für jemanden ausserhalb mitbekommt.
type einladungAussen struct {
	// AdresseAussen: für den Link im Browser. Fehlt, wenn der Browser dort vor
	// dem eigenen Zertifikat warnen würde.
	AdresseAussen string `json:"adresseAussen,omitempty"`
	LinkApp       string `json:"linkApp,omitempty"`
	QRApp         string `json:"qrApp,omitempty"`
	// Nachricht: fertig zum Weiterschicken, mit dem Link darin.
	Nachricht string `json:"nachricht,omitempty"`
}

func (s *Server) einladungFuerAussen(w http.ResponseWriter, r *http.Request, code string, tage int) einladungAussen {
	adresse, eigen := s.linkAdresse()
	if adresse == "" {
		return einladungAussen{AdresseAussen: s.adresseAussenFuer()}
	}
	e := einladungAussen{LinkApp: s.linkBauen(r, code)}
	if !eigen {
		e.AdresseAussen = adresse
	}
	e.QRApp = qrZeichnen(e.LinkApp)
	gilt := tr(w, "Die Einladung gilt {tage} Tage und nur einmal.", "tage", tage)
	if tage == 1 {
		gilt = tr(w, "Die Einladung gilt einen Tag und nur einmal.")
	}
	e.Nachricht = strings.Join([]string{
		tr(w, "Du bist zu Bobcine eingeladen, zum Filme und Serien schauen."),
		"",
		tr(w, "1. Installiere die App „Bobcine“ (ab Version 0.1.73)."),
		tr(w, "2. Kopiere diese ganze Nachricht, öffne die App und tippe auf „Einladung einfügen“."),
		"",
		e.LinkApp,
		"",
		gilt,
	}, "\n")
	return e
}
