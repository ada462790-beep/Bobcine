// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Downloads: was die Seiten bestellen und zeigen dürfen (downloads.go).
//
// Die Web-App eines gemerkten Servers (Ursprung wie bei Player und
// Tonausgabe geprüft) sieht und steuert nur die Downloads des Profils, mit
// dem sie gerade angemeldet ist: bruecke.js legt jeder Nachricht das Token
// aus ihrem Speicher bei, und der Server hat gesagt, wem es gehört.
//
// Die eingebaute Seite zeigt die Downloads ohne Server: nur die des
// Profils, das an diesem Server zuletzt angemeldet war und es noch ist.
// Dort — und nur dort — wählt man auch den Zielordner.

import (
	"context"
	"encoding/json"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// seitenUrsprung: der Ursprung der eingebauten Seite, wie er am Player steht.
const seitenUrsprung = "http://" + seitenHost

// downloadsEinrichten verbindet den Dienst mit Serverliste und Fenster.
func (a *App) downloadsEinrichten() {
	a.dl.gehoert = func(serverID, ursprung string) bool {
		u, err := url.Parse(ursprung)
		if err != nil {
			return false
		}
		s, ok := a.liste.Gehoert(u)
		return ok && s.ID == serverID
	}
	a.dl.melden = func() {
		// Nur „es hat sich etwas geändert", kein Inhalt: Welche Seite gerade
		// offen ist, prüft erst ihre Nachfrage.
		a.host.Auftrag(func() {
			a.host.Skript("window.lumenDesktop&&window.lumenDesktop._downloads&&window.lumenDesktop._downloads()")
		})
	}
}

// downloadAnmeldung gibt die Anmeldung der Web-App weiter (BeweisMerken und
// jede Nachricht zu Downloads).
func (a *App) downloadAnmeldung(u *url.URL, token string) (Server, bool) {
	s, ok := a.liste.Gehoert(u)
	if !ok || (token != "" && !tokenMuster.MatchString(token)) {
		return Server{}, false
	}
	a.dl.SitzungSetzen(s.ID, ursprungVon(u), !gleicherUrsprung(s.Adresse, u), token)
	return s, true
}

// downloadNachricht: von der Web-App eines Servers.
func (a *App) downloadNachricht(quelle, art string, daten json.RawMessage, antworte func(any, error)) {
	ursprung, ok := a.serverUrsprung(quelle)
	u, err := url.Parse(ursprung)
	var d struct {
		DlBestellung
		Token string   `json:"token"`
		IDs   []string `json:"ids"`
	}
	if !ok || err != nil || json.Unmarshal(daten, &d) != nil || d.Token == "" {
		antworte(nil, codeFehler{fehlerNichtErlaub})
		return
	}
	s, ok := a.downloadAnmeldung(u, d.Token)
	if !ok {
		antworte(nil, codeFehler{fehlerNichtErlaub})
		return
	}
	go func() {
		// Eine ganze Serie zu bestellen, braucht viele kleine Anfragen.
		frist := 15 * time.Second
		if art == "dlLaden" {
			frist = 3 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), frist)
		defer cancel()
		_, p, err := a.dl.sitzung(ctx, s.ID, d.Token)
		if err != nil {
			antworte(nil, err)
			return
		}
		switch art {
		case "dlListe":
			a.dl.auffrischen(s.ID, false)
		case "dlLaden":
			erg, err := a.dl.Bestellen(ctx, s.ID, d.Token, d.DlBestellung)
			antworte(erg, err)
			return
		case "dlAnhalten":
			a.dl.Anhalten(s.ID, p.KontoID, d.IDs)
		case "dlWeiter":
			a.dl.Weiter(s.ID, p.KontoID, d.IDs)
		case "dlLoeschen":
			a.dl.Loeschen(s.ID, p.KontoID, d.IDs)
		case "dlKontoWeg":
			a.dl.KontoWeg(s.ID, p.KontoID)
		case "dlOrdner":
			// Den Ordner wählt man auf der eingebauten Seite; die Web-App
			// führt nur hin.
			antworte(nil, nil)
			a.host.Auftrag(func() { a.host.Navigieren(seitenAdresse + "?wechseln=1&downloads=1&id=" + url.QueryEscape(s.ID)) })
			return
		default:
			antworte(nil, codeFehler{fehlerUnbekannt})
			return
		}
		antworte(a.dl.Liste(s.ID, p), nil)
	}()
}

// lokaleDatei: Liegt die Datei, die die Web-App spielen will, schon hier,
// spielt mpv sie von der Platte (die Web-App nennt den Download, die App
// prüft, dass er diesem Profil gehört).
func (a *App) lokaleDatei(quelle string, auftrag *PlayerAuftrag) {
	if auftrag.Download == "" || auftrag.HLS {
		return
	}
	u, err := url.Parse(quelle)
	if err != nil {
		return
	}
	s, ok := a.liste.Gehoert(u)
	if !ok {
		return
	}
	if p := a.dl.Datei(s.ID, auftrag.Token, auftrag.Download, auftrag.FileID); p != "" {
		auftrag.lokal, auftrag.downloadID = []string{p}, auftrag.Download
	}
}

// DlServer: ein Server, von dem etwas hier liegt.
type DlServer struct {
	ID     string `json:"id"`
	Anzahl int    `json:"anzahl"`
	Belegt int64  `json:"belegt"`
}

// downloadIntern: von der eingebauten Seite. true, wenn die Nachricht von
// hier beantwortet wird.
func (a *App) downloadIntern(art string, daten json.RawMessage, antworte func(any, error)) bool {
	var d struct {
		ID      string   `json:"id"`      // Server
		Eintrag string   `json:"eintrag"` // Download
		VonVorn bool     `json:"vonVorn"`
		Laut    *float64 `json:"lautstaerke"`
	}
	_ = json.Unmarshal(daten, &d)
	switch art {
	case "dlUebersicht":
		server, _ := a.liste.Kopie()
		out := []DlServer{}
		for _, s := range server {
			if n, b := a.dl.Belegt(s.ID); n > 0 {
				out = append(out, DlServer{ID: s.ID, Anzahl: n, Belegt: b})
			}
		}
		frei := int64(0)
		if f, err := a.dl.frei(a.dl.zielOrdner()); err == nil {
			frei = int64(min(f, 1<<62))
		}
		antworte(map[string]any{"ordner": a.dl.zielOrdner(), "eigener": a.dl.zielOrdner() != a.dl.standard,
			"frei": frei, "server": out, "player": a.host.PlayerDa()}, nil)
	case "dlOffline":
		p, ok := a.dl.Profil(d.ID)
		if !ok {
			antworte(DlListe{Eintraege: []DlAnsicht{}}, nil)
			return true
		}
		antworte(a.dl.Liste(d.ID, p), nil)
	case "dlOfflineLoeschen":
		if p, ok := a.dl.Profil(d.ID); ok {
			a.dl.Loeschen(d.ID, p.KontoID, []string{d.Eintrag})
			antworte(a.dl.Liste(d.ID, p), nil)
			return true
		}
		antworte(nil, codeFehler{fehlerNichtErlaub})
	case "dlSpielen":
		e, pfade, err := a.dl.Offline(d.ID, d.Eintrag)
		if err != nil {
			antworte(nil, err)
			return true
		}
		auftrag := offlineAuftrag(e, pfade, d.VonVorn)
		if d.Laut != nil {
			auftrag.Lautstaerke = *d.Laut
		}
		bild, _ := a.dl.Bild(e.ID)
		auftrag.bild = bild
		a.host.Auftrag(func() {
			err := a.host.PlayerAbspielen(seitenUrsprung, auftrag)
			if err != nil {
				log.Printf("Player: %v", err)
			}
			antworte(map[string]any{"startMs": int64(auftrag.Start * 1000), "dauerMs": e.DauerMs}, err)
		})
	case "dlOrdnerWaehlen":
		a.host.OrdnerWaehlen(a.dl.zielOrdner(), func(pfad string) {
			if pfad == "" { // abgebrochen
				antworte(nil, nil)
				return
			}
			antworte(nil, a.dl.OrdnerSetzen(pfad))
		})
	case "dlOrdnerUeblich":
		antworte(nil, a.dl.OrdnerSetzen(""))
	default:
		return false
	}
	return true
}

// offlineAuftrag: was mpv ohne Server spielt.
func offlineAuftrag(e DlEintrag, pfade []string, vonVorn bool) PlayerAuftrag {
	au := PlayerAuftrag{FileID: e.Teile[0].FileID, ItemID: e.ItemID, Titel: e.Titel, Ton: -1, Untertitel: -1, Lautstaerke: 1, Tempo: 1,
		lokal: pfade, downloadID: e.ID, ohneServer: true}
	if e.Art == "episode" && e.Serie != "" {
		au.Titel, au.Unter = e.Serie, strings.TrimSpace(folgenKurz(e)+" "+e.Titel)
	}
	// Wie „Weiterschauen": an der gemerkten Stelle, ausser der Titel war
	// schon fast zu Ende.
	if !vonVorn && !e.Gesehen && e.StelleMs > 0 && (e.DauerMs <= 0 || float64(e.StelleMs) < dlFertigAb*float64(e.DauerMs)) {
		au.Start = float64(e.StelleMs) / 1000
	}
	naechste := false
	au.Naechste = &naechste
	return au
}

func folgenKurz(e DlEintrag) string {
	if e.Staffel <= 0 && e.Folge <= 0 {
		return ""
	}
	k := "S" + strconv.Itoa(e.Staffel) + " F" + strconv.Itoa(e.Folge)
	if e.FolgeBis > e.Folge {
		k += "–" + strconv.Itoa(e.FolgeBis)
	}
	return k + " ·"
}
