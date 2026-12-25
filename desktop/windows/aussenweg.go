// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Zwei Wege zum selben Server: die Adresse im Heimnetz und die eigene
// Adresse von aussen, die der Besitzer in der Verwaltung einträgt
// („https://name.synology.me" hinter einem Reverse-Proxy). Der Server
// nennt sie zu Hause in /hello als „adresseAussen", dazu seine feste
// „kennung". Wie Aussenweg in den Apps für Android und Apple.
//
// Die Reihenfolge: zuerst die Adresse zu Hause, mit kurzer Frist. Antwortet
// sie nicht, die von aussen — aber nur, wenn /hello dort dieselbe Kennung
// nennt. Die Web-App hält ihr Token je Ursprung selbst; unter der Adresse
// von aussen meldet man sich darum einmal neu an. Ohne Adresse von aussen
// (ältere Server, nichts eingetragen) bleibt alles wie bisher.

import (
	"context"
	"log"
	"net/url"
	"strings"
	"time"
)

// halloFristHeim: so lange wartet die App aufs Heimnetz, bevor sie es von
// aussen versucht.
const halloFristHeim = 2500 * time.Millisecond

// fehlerAndererServer: Unter der Adresse von aussen antwortet ein anderer
// Server (die Kennung passt nicht). Die eingebaute Seite sagt es.
const fehlerAndererServer = "anderer_server"

// aussenSaubern: was der Server als „adresseAussen" nennt, in Normalform —
// oder leer. Nur http und https, ein Name, kein Benutzer, kein Pfad.
func aussenSaubern(roh string) string {
	t := strings.TrimRight(strings.TrimSpace(roh), "/")
	if t == "" || len(t) > 300 {
		return ""
	}
	u, err := url.Parse(t)
	if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return ""
	}
	schema := strings.ToLower(u.Scheme)
	if (schema != "http" && schema != "https") || u.Hostname() == "" {
		return ""
	}
	return schema + "://" + strings.ToLower(u.Host)
}

// aussenWeg: die Adresse von aussen dieses Servers, wenn die App sie
// benutzen darf — bekannt, mit Kennung, nicht dieselbe wie zu Hause.
func aussenWeg(s Server) string {
	if s.AdresseAussen == "" || s.Kennung == "" {
		return ""
	}
	u, err := url.Parse(s.AdresseAussen)
	if err != nil || gleicherUrsprung(s.Adresse, u) {
		return ""
	}
	return s.AdresseAussen
}

// VomServer übernimmt, was /hello unter der Adresse zu Hause über den
// Server sagt: Kennung und Adresse von aussen. Von unterwegs (Vermittler)
// nennt der Server keine Adresse — dann bleibt die gemerkte.
func (l *Serverliste) VomServer(id string, g Gefunden) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, s := range l.Server {
		if s.ID != id {
			continue
		}
		neu := s
		if g.Kennung != "" {
			neu.Kennung = g.Kennung
		}
		if !g.Unterwegs || g.AdresseAussen != "" {
			neu.AdresseAussen = g.AdresseAussen
		}
		if neu == s {
			return nil
		}
		if neu.AdresseAussen != s.AdresseAussen || neu.Kennung != s.Kennung {
			delete(l.geprueft, id)
		}
		l.Server[i] = neu
		return l.speichern()
	}
	return nil
}

// wegWaehlen: wohin das Fenster für diesen Server soll — die Adresse zu
// Hause oder, wenn dort niemand antwortet, die von aussen. fehler ist
// fehlerAndererServer, wenn von aussen ein anderer Server antwortet.
func (a *App) wegWaehlen(ctx context.Context, s Server) (adresse string, aussen bool, fehler string) {
	weg := aussenWeg(s)
	if weg == "" {
		return s.Adresse, false, ""
	}
	if g, err := halloMitFrist(ctx, a.http, s.Adresse, halloFristHeim); err == nil {
		if err := a.liste.VomServer(s.ID, g); err != nil {
			log.Printf("Serverliste nicht gespeichert: %v", err)
		}
		return s.Adresse, false, ""
	}
	g, err := hallo(ctx, a.http, weg)
	if err != nil {
		return s.Adresse, false, ""
	}
	if g.Kennung == "" || g.Kennung != s.Kennung {
		return s.Adresse, false, fehlerAndererServer
	}
	a.liste.aussenGeprueft(s, weg)
	return weg, true, ""
}

// aussenGeprueft merkt für diese Sitzung, dass unter weg derselbe Server
// antwortet (gleiche Kennung) — ab jetzt gehört der Ursprung zu ihm
// (Serverliste.Gehoert). Nur, wenn die Liste ihn noch genau so kennt.
func (l *Serverliste) aussenGeprueft(s Server, weg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, x := range l.Server {
		if x.ID == s.ID && x.Kennung == s.Kennung && aussenWeg(x) == weg {
			if l.geprueft == nil {
				l.geprueft = map[string]string{}
			}
			l.geprueft[s.ID] = weg
			return
		}
	}
}

// zielFuer: die Adresse, die das Fenster für diesen Server lädt — oder
// die eingebaute Seite mit dem Grund, wenn von aussen ein anderer Server
// antwortet.
func (a *App) zielFuer(ctx context.Context, s Server) string {
	adresse, _, fehler := a.wegWaehlen(ctx, s)
	if fehler != "" {
		return seitenAdresse + "?" + url.Values{"fehler": {fehler}, "id": {s.ID}}.Encode()
	}
	return adresse + "/"
}

// Geladen: Die Web-App eines Servers ist geladen. Merkt, über welchen Weg
// (die eingebaute Seite zeigt ihn), und liest einmal je Sitzung /hello zu
// Hause, damit die Liste die Adresse von aussen kennt — auch für Server,
// die vor dem Update hinzukamen.
func (a *App) Geladen(adresse string) {
	u, err := url.Parse(adresse)
	if err != nil {
		return
	}
	s, ok := a.liste.Gehoert(u)
	if !ok {
		return
	}
	zuHause := gleicherUrsprung(s.Adresse, u)
	a.mu.Lock()
	if zuHause {
		if a.aussenAktiv == s.ID {
			a.aussenAktiv = ""
		}
	} else {
		a.aussenAktiv = s.ID
	}
	if a.gelernt == nil {
		a.gelernt = map[string]bool{}
	}
	lernen := zuHause && !a.gelernt[s.ID]
	if lernen {
		a.gelernt[s.ID] = true
	}
	a.mu.Unlock()
	if !lernen {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if g, err := hallo(ctx, a.http, s.Adresse); err == nil {
			if err := a.liste.VomServer(s.ID, g); err != nil {
				log.Printf("Serverliste nicht gespeichert: %v", err)
			}
		}
	}()
}

// ueberAussen: die Kennung des Servers, dessen Web-App gerade über die
// Adresse von aussen geladen ist — sonst leer.
func (a *App) ueberAussen() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.aussenAktiv
}
