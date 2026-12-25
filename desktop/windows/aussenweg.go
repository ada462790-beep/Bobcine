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
// nennt UND der Server dort beweist, dass er das Token dieses Geräts kennt
// (beweisen, POST /hello/beweis). Die Kennung allein ist öffentlich: Wer zu
// Hause ein falsches /hello unterschiebt, könnte sonst eine eigene Adresse
// mit der echten Kennung eintragen lassen, und das Fenster hielte sie für
// den Server — samt Brücke, und die Anmeldung dort ginge an ihn.
//
// Den Schlüssel für den Beweis (SHA-256 über das Token, wie der Server ihn
// speichert) meldet bruecke.js aus der Web-App des Servers (BeweisMerken).
// Fehlt er (nie angemeldet, abgemeldet), geht es nicht nach aussen.
//
// Die Web-App hält ihr Token je Ursprung selbst; unter der Adresse von
// aussen meldet man sich darum einmal neu an. Ohne Adresse von aussen
// (ältere Server, nichts eingetragen) bleibt alles wie bisher.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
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

// fehlerServerZuAlt: Der Server von aussen kennt den Beweis nicht (älter
// als die App). Die Kennung allein reicht nicht.
const fehlerServerZuAlt = "server_zu_alt"

// fehlerBeweisFehlt: Für diesen Server gibt es noch keinen Schlüssel —
// die Web-App war hier noch nie angemeldet (oder ist abgemeldet).
const fehlerBeweisFehlt = "beweis_fehlt"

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
	// Jede Wahl prüft neu: Ein Beweis gilt nur bis zur nächsten (etwa
	// nach einem Netzwechsel, wenn das Laden zu Hause abbricht).
	a.liste.aussenVergessen(s.ID)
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
	schluessel := a.liste.beweisSchluessel(s.ID)
	if len(schluessel) == 0 {
		return s.Adresse, false, fehlerBeweisFehlt
	}
	// Erst der Schlüssel von aussen, dann der von zu Hause: Passt einer,
	// ist es der echte Server (der andere kann zu einem abgemeldeten Token
	// gehören).
	for _, k := range schluessel {
		if err = beweisen(ctx, a.http, weg, k, s.Kennung); !errors.Is(err, errBeweisFalsch) {
			break
		}
	}
	switch {
	case err == nil:
	case errors.Is(err, errBeweisZuAlt):
		return s.Adresse, false, fehlerServerZuAlt
	case errors.Is(err, errBeweisFalsch):
		return s.Adresse, false, fehlerAndererServer
	default:
		// Keine Antwort: wie ein Server, der nicht erreichbar ist.
		return s.Adresse, false, ""
	}
	a.liste.aussenGeprueft(s, weg)
	return weg, true, ""
}

// ---------------------------------------------------------------- Beweis

const beweisPraefix = "bobcine-beweis-v1|"

var (
	errBeweisZuAlt  = errors.New("server kennt den beweis nicht")
	errBeweisFalsch = errors.New("beweis passt nicht")
)

// beweisSchluesselAus: SHA-256 über das Token — was der Server statt des
// Tokens speichert und als Schlüssel des Beweises nimmt.
func beweisSchluesselAus(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// beweisGeraet: Unter diesem Namen findet der Server das Token — die
// ersten 8 Byte von SHA-256 über den Schlüssel, als Hex.
func beweisGeraet(schluessel []byte) string {
	sum := sha256.Sum256(schluessel)
	return hex.EncodeToString(sum[:8])
}

// beweisRechnen: der Beweis, wie der Server ihn rechnet
// (server/internal/api/hallo_beweis.go).
func beweisRechnen(schluessel []byte, nonce, kennung, adresse string) string {
	m := hmac.New(sha256.New, schluessel)
	m.Write([]byte(beweisPraefix + nonce + "|" + kennung + "|" + adresse))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// beweisen fragt den Server unter adresse nach dem Beweis, dass er den
// Schlüssel kennt: eine frische Zufallszahl hin, der HMAC zurück,
// verglichen in konstanter Zeit. Ohne Token — das kennt die App hier gar
// nicht. errBeweisZuAlt bei 404, errBeweisFalsch, wenn er nicht passt.
func beweisen(ctx context.Context, client *http.Client, adresse string, schluessel []byte, kennung string) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	zufall := make([]byte, 32)
	if _, err := rand.Read(zufall); err != nil {
		return err
	}
	nonce := base64.RawURLEncoding.EncodeToString(zufall)
	adresse = strings.TrimRight(adresse, "/")
	rumpf, _ := json.Marshal(map[string]string{"nonce": nonce, "geraet": beweisGeraet(schluessel), "adresse": adresse})
	req, err := http.NewRequestWithContext(ctx, "POST", adresse+"/api/v1/hello/beweis", bytes.NewReader(rumpf))
	if err != nil {
		return errBeweisFalsch
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "BobcineDesktop/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errBeweisZuAlt
	}
	if resp.StatusCode != http.StatusOK {
		return errBeweisFalsch
	}
	var a struct {
		Beweis string `json:"beweis"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&a); err != nil {
		return errBeweisFalsch
	}
	if !hmac.Equal([]byte(a.Beweis), []byte(beweisRechnen(schluessel, nonce, kennung, adresse))) {
		return errBeweisFalsch
	}
	return nil
}

// BeweisMerken: bruecke.js meldet das Token der Web-App eines gemerkten
// Servers. Gemerkt wird nur der Schlüssel daraus (beweisSchluesselAus),
// nie das Token — je Ursprung getrennt: Unter der Adresse von aussen hat
// die Web-App ihr eigenes Token. Leer (abgemeldet) vergisst nur den
// Schlüssel dieses Ursprungs.
func (a *App) BeweisMerken(quelle, token string) {
	u, err := url.Parse(quelle)
	if err != nil || eingebaut(quelle) {
		return
	}
	s, ok := a.liste.Gehoert(u)
	if !ok {
		return
	}
	aussen := !gleicherUrsprung(s.Adresse, u)
	if token == "" {
		a.liste.beweisSetzen(s.ID, aussen, "")
		return
	}
	if !tokenMuster.MatchString(token) {
		return
	}
	a.liste.beweisSetzen(s.ID, aussen, hex.EncodeToString(beweisSchluesselAus(token)))
}

// beweisSetzen speichert den Schlüssel (hex) eines Servers für die Web-App
// zu Hause oder von aussen, leer: vergessen.
func (l *Serverliste) beweisSetzen(id string, aussen bool, schluessel string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	m := &l.Beweis
	if aussen {
		m = &l.BeweisAussen
	}
	if (*m)[id] == schluessel {
		return
	}
	if schluessel == "" {
		delete(*m, id)
	} else {
		if *m == nil {
			*m = map[string]string{}
		}
		(*m)[id] = schluessel
	}
	if err := l.speichern(); err != nil {
		log.Printf("Serverliste nicht gespeichert: %v", err)
	}
}

// beweisSchluessel: die gemerkten Schlüssel eines Servers — der von
// aussen zuerst, dann der von zu Hause; leer ohne.
func (l *Serverliste) beweisSchluessel(id string) [][]byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out [][]byte
	for _, roh := range []string{l.BeweisAussen[id], l.Beweis[id]} {
		b, err := hex.DecodeString(roh)
		if err != nil || len(b) != sha256.Size || (len(out) == 1 && hmac.Equal(out[0], b)) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// aussenGeprueft merkt für diese Sitzung, dass unter weg derselbe Server
// antwortet (gleiche Kennung, Beweis erbracht) — ab jetzt gehört der Ursprung zu ihm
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

// aussenVergessen: Die Adresse von aussen gehört nicht mehr ungeprüft zum
// Server — bis zum nächsten Beweis.
func (l *Serverliste) aussenVergessen(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.geprueft, id)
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
