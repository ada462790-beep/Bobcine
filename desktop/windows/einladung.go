// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// „Einladung einfügen" auf der eingebauten Seite: Jemand, der noch nie im
// Heimnetz des Servers war, setzt die Nachricht ein, die er bekommen hat.
//
// Darin steht bobcine://verbinden?adresse=…&zertifikat=…&kennung=…&einladung=…
// (Server: api/fern_einladung.go). Die App liest den Link streng, fragt nach
// und verbindet dann nur, wenn dort genau dieses Zertifikat und diese Kennung
// antworten. Danach lädt die Web-App gleich mit dem Einladungsformular.
//
// Das Zertifikat aus dem Link bleibt beim Server gemerkt (LinkZertifikat): Wer
// nie zu Hause war, hat noch keine Anmeldung, mit der sich der Server beweisen
// könnte (aussenweg.go).

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Fehlercodes für die eingebaute Seite.
const (
	fehlerLinkKeiner        = "link_keiner"         // kein Link von Bobcine im Text
	fehlerLinkUnvollstaend  = "link_unvollstaendig" // einer, aber nicht ganz
	fehlerLinkErreichbar    = "link_nicht_erreichbar"
	fehlerLinkZertifikat    = "link_zertifikat"
	fehlerLinkAndererServer = "link_anderer_server"
)

// Verbindungslink: was im Link steht, geprüft.
type Verbindungslink struct {
	Adresse    string // https://host[:port]
	Zertifikat string // leer: eines, das Windows kennt
	Kennung    string // leer nur beim Link für den Browser
	Einladung  string
}

var (
	linkStelle  = regexp.MustCompile(`(?i)(?:bobcine://verbinden/?\?|https://[^\s<>"]+[?&]einladung=)[^\s<>"„“”«»]+`)
	linkHex     = regexp.MustCompile(`^[0-9a-f]+$`)
	linkCode    = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	linkZeichen = ".,;:!?)]}*_~'’"
)

const (
	linkTextMax = 20_000
	linkMax     = 900
)

// linkAusText findet den Link in einer ganzen Nachricht. Stehen mehrere darin,
// gilt der letzte: Das ist die neuste Einladung.
func linkAusText(text string) (Verbindungslink, bool) {
	if len(text) > linkTextMax {
		return Verbindungslink{}, false
	}
	stellen := linkStelle.FindAllString(text, -1)
	for _, roh := range slices.Backward(stellen) {
		if l, ok := linkLesen(strings.TrimRight(roh, linkZeichen)); ok {
			return l, true
		}
	}
	return Verbindungslink{}, false
}

func linkLesen(roh string) (Verbindungslink, bool) {
	keiner := Verbindungslink{}
	u, err := url.Parse(roh)
	if err != nil || len(roh) > linkMax || u.User != nil || u.Fragment != "" {
		return keiner, false
	}
	q, err := url.ParseQuery(strings.ReplaceAll(u.RawQuery, "+", "%2B"))
	if err != nil {
		return keiner, false
	}
	for _, werte := range q {
		if len(werte) != 1 {
			return keiner, false // ein Feld steht zweimal da
		}
	}
	l := Verbindungslink{Einladung: q.Get("einladung")}
	if l.Einladung != "" && !linkCode.MatchString(l.Einladung) {
		return keiner, false
	}
	if strings.EqualFold(u.Scheme, "https") {
		// Die Einladung für den Browser: Sie nennt kein Zertifikat.
		l.Adresse = aussenSaubern("https://" + u.Host + u.Path)
		return l, l.Adresse != "" && l.Einladung != ""
	}
	if !strings.EqualFold(u.Scheme, "bobcine") || !strings.EqualFold(u.Host, "verbinden") {
		return keiner, false
	}
	l.Adresse = aussenSaubern(q.Get("adresse"))
	l.Kennung = strings.ToLower(q.Get("kennung"))
	l.Zertifikat = strings.ToLower(q.Get("zertifikat"))
	if !strings.HasPrefix(l.Adresse, "https://") || len(l.Kennung) < 8 || len(l.Kennung) > 64 || !linkHex.MatchString(l.Kennung) ||
		l.Zertifikat != "" && (len(l.Zertifikat) != 64 || !linkHex.MatchString(l.Zertifikat)) {
		return keiner, false
	}
	return l, true
}

// linkFrage: was die Seite vor dem Verbinden zeigt.
type linkFrage struct {
	Adresse   string `json:"adresse"` // ohne https://
	Einladung bool   `json:"einladung"`
	// Angemeldet: der Name des Servers, wenn dieser PC dort schon angemeldet ist.
	Angemeldet string `json:"angemeldet,omitempty"`
}

// einladungIntern beantwortet die Fragen der eingebauten Seite. false: nicht
// für hier.
func (a *App) einladungIntern(art string, daten json.RawMessage, antworte func(any, error)) bool {
	if art != "einladungLesen" && art != "einladungVerbinden" {
		return false
	}
	var d struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(daten, &d)
	l, ok := linkAusText(d.Text)
	if !ok {
		code := fehlerLinkKeiner
		if strings.Contains(strings.ToLower(d.Text), "bobcine://") {
			code = fehlerLinkUnvollstaend
		}
		antworte(nil, codeFehler{code})
		return true
	}
	if art == "einladungLesen" {
		f := linkFrage{Adresse: strings.TrimPrefix(l.Adresse, "https://"), Einladung: l.Einladung != ""}
		if s, da := a.linkAngemeldet(l); da {
			f.Angemeldet = s.Name
		}
		antworte(f, nil)
		return true
	}
	go func() {
		ctx, ab := context.WithTimeout(context.Background(), 30*time.Second)
		defer ab()
		ziel, err := a.linkVerbinden(ctx, l)
		antworte(nil, err)
		if err == nil {
			a.host.Auftrag(func() { a.host.Navigieren(ziel) })
		}
	}()
	return true
}

// linkAngemeldet: der gemerkte Server aus dem Link, wenn die Web-App auf diesem
// PC dort angemeldet ist.
func (a *App) linkAngemeldet(l Verbindungslink) (Server, bool) {
	liste, _ := a.liste.Kopie()
	for _, s := range liste {
		if l.Kennung != "" && s.Kennung == l.Kennung && len(a.liste.beweisSchluessel(s.ID)) > 0 {
			return s, true
		}
	}
	return Server{}, false
}

// linkVerbinden nimmt den Server aus dem Link auf und sagt, was das Fenster
// laden soll. Gibt es ihn hier schon mit Anmeldung, kommt nur die Adresse
// dazu, und er beweist sich wie jeder Weg von aussen.
func (a *App) linkVerbinden(ctx context.Context, l Verbindungslink) (string, error) {
	if s, da := a.linkAngemeldet(l); da {
		wege := []string{l.Adresse}
		for _, w := range aussenWege(s) {
			if w != l.Adresse {
				wege = append(wege, w)
			}
		}
		if err := a.liste.VomServer(s.ID, Gefunden{Kennung: s.Kennung, Unterwegs: true, AdresseAussen: l.Adresse,
			WegeAussen: wegeSaubern(wege), WegeDa: true}); err != nil {
			log.Printf("Serverliste nicht gespeichert: %v", err)
		}
		if _, _, err := a.liste.Waehlen(s.ID); err != nil {
			log.Printf("Serverliste nicht gespeichert: %v", err)
		}
		s, _ = a.liste.finde(s.ID)
		ziel := a.zielFuer(ctx, s)
		if !strings.HasPrefix(ziel, seitenAdresse) {
			ziel += linkSuche(l)
		}
		return ziel, nil
	}
	p := neueProbe()
	defer p.CloseIdleConnections()
	g, err := linkHallo(ctx, p.Client, l.Adresse)
	if err != nil {
		return "", codeFehler{fehlerLinkErreichbar}
	}
	// Genau dieses Zertifikat, oder eines, das Windows kennt — nichts dazwischen.
	abdruck, gueltig := p.zertifikat()
	if l.Zertifikat != "" && abdruck != l.Zertifikat || l.Zertifikat == "" && !gueltig {
		return "", codeFehler{fehlerLinkZertifikat}
	}
	if l.Kennung != "" && g.Kennung != l.Kennung {
		return "", codeFehler{fehlerLinkAndererServer}
	}
	vertrauen(l.Adresse, l.Zertifikat)
	if _, err := a.liste.Merken(Server{Adresse: l.Adresse, Name: g.Name, Version: g.Version, Kennung: g.Kennung,
		LinkZertifikat: l.Zertifikat}); err != nil {
		log.Printf("Serverliste nicht gespeichert: %v", err)
	}
	return l.Adresse + "/" + linkSuche(l), nil
}

// Ein Link gilt genau einer Adresse, und es ist das erste Mal: Antwortet dort
// niemand, kommt noch ein Anlauf, statt beim ersten Aussetzer aufzugeben. So
// lange beginnt ein neuer.
var linkGeduld, linkPause = 15 * time.Second, 1500 * time.Millisecond

func linkHallo(ctx context.Context, client *http.Client, adresse string) (Gefunden, error) {
	beginn := time.Now()
	for {
		g, err := halloMitFrist(ctx, client, adresse, 10*time.Second)
		if err == nil || !errors.Is(err, codeFehler{fehlerErreichbar}) || time.Since(beginn) > linkGeduld {
			return g, err
		}
		select {
		case <-ctx.Done():
			return g, err
		case <-time.After(linkPause):
		}
	}
}

// linkSuche: damit öffnet die Web-App gleich das Einladungsformular.
func linkSuche(l Verbindungslink) string {
	if l.Einladung == "" {
		return ""
	}
	return "?" + url.Values{"einladung": {l.Einladung}}.Encode()
}

// linkZertifikateLaden: nach dem Start gelten die Zertifikate aus den Links
// wieder.
func (l *Serverliste) linkZertifikateLaden() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.Server {
		if s.LinkZertifikat != "" {
			vertrauen(s.Adresse, s.LinkZertifikat)
		}
	}
}
