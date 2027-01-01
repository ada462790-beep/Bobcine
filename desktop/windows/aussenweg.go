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
// Die Reihenfolge: zuerst die Adresse zu Hause, kurz darauf alle von aussen
// zugleich; zu Hause gewinnt, wenn es antwortet. Die von aussen gilt nur, wenn /hello dort dieselbe Kennung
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
// Ab Server 0.1.72 sind es mehrere Adressen („adressenAussen"), und der
// Server kann sich dort mit einem selbst ausgestellten Zertifikat
// ausweisen: dann mit dem daran gebundenen Beweis v2 (vertrauen.go).
//
// Die Web-App hält ihr Token je Ursprung selbst; unter der Adresse von
// aussen meldet man sich darum einmal neu an. Ohne Adresse von aussen
// (ältere Server, nichts eingetragen) bleibt alles wie bisher.
//
// Zu Hause unter http genügt die Kennung ebenso wenig: In einem fremden
// WLAN mit derselben Adresse kann jemand die kopierte Kennung zeigen — und
// eine Seite, die das Fenster dort lädt, liest das Token aus dem Speicher
// der Web-App. Hat der Server dort einmal bewiesen, dass er das Token
// kennt (Server.HeimBeweis), lädt das Fenster die Adresse zu Hause in jedem
// neuen Netz erst nach dem Beweis; bis dahin geht keine Anfrage hin
// (HeimGesperrt). Wo er nie gelingt (Docker-Bridge, ältere Server), bleibt
// es wie bisher — niemand wird ausgesperrt.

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
	"slices"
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

// fehlerHeimUnbewiesen: Unter der Adresse zu Hause antwortet etwas, das
// den Beweis nicht erbringt — bei einem Server, der ihn dort schon einmal
// erbracht hat. Das Fenster lädt es nicht.
const fehlerHeimUnbewiesen = "heim_unbewiesen"

// heimPruefbar: Bedeutet der Beweis unter der Adresse zu Hause etwas? Unter
// http (über https prüft das Zertifikat) und mit gemerkter Kennung. Der
// Server erbringt ihn dort nur für Anfragen, die nachweislich von zu Hause
// kommen — hinter einer Docker-Bridge nie. Darum ist er erst Pflicht, wenn
// er einmal geklappt hat (heimPflicht).
func heimPruefbar(s Server) bool {
	u, err := url.Parse(s.Adresse)
	return err == nil && strings.EqualFold(u.Scheme, "http") && s.Kennung != ""
}

// heimPflicht: Muss der Server unter der Adresse zu Hause den Beweis
// erbringen, bevor das Fenster sie lädt? Ja, wenn er es dort schon tat.
func heimPflicht(s Server) bool { return s.HeimBeweis && heimPruefbar(s) }

// heimPruefen: Muss die Wegwahl für s ohne Adresse von aussen fragen?
// Nur, wo der Beweis zu Hause Pflicht ist; gelernt wird er beim Melden des
// Schlüssels (heimLernen), ohne das Laden aufzuhalten.
func (a *App) heimPruefen(s Server) bool {
	return heimPflicht(s)
}

// heimGesperrt: Muss s zu Hause den Beweis erbringen, und steht er in
// diesem Netz noch aus? Unter l.mu.
func (l *Serverliste) heimGesperrt(s Server) bool {
	return heimPflicht(s) && !l.heimGeprueft[s.ID]
}

// HeimGesperrt: Ist u die Adresse zu Hause eines Servers, der dort den
// Beweis noch schuldet? Dann geht keine Anfrage des Fensters dorthin
// (fenster_windows.go) und keine Navigation (App.Wohin).
func (l *Serverliste) HeimGesperrt(u *url.URL) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.Server {
		if gleicherUrsprung(s.Adresse, u) {
			return l.heimGesperrt(s)
		}
	}
	return false
}

// heimFrei: Die Adresse zu Hause gilt in diesem Netz — bewiesen, oder es
// gibt dort nichts zu schützen.
func (l *Serverliste) heimFrei(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.heimGeprueft == nil {
		l.heimGeprueft = map[string]bool{}
	}
	l.heimGeprueft[id] = true
}

// heimVergessen: Der Beweis zu Hause gilt nicht mehr — für einen Server,
// oder (leer) für alle, etwa nach einem Netzwechsel.
func (l *Serverliste) heimVergessen(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id == "" {
		l.heimGeprueft = nil
		return
	}
	delete(l.heimGeprueft, id)
}

// heimBewiesen: Der Server hat zu Hause den Beweis erbracht — ab jetzt ist
// er dort Pflicht (gespeichert), und in diesem Netz gilt die Adresse. Nur,
// wenn die Liste ihn noch mit derselben Kennung kennt.
func (l *Serverliste) heimBewiesen(s Server) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, x := range l.Server {
		if x.ID != s.ID || x.Kennung != s.Kennung || !strings.EqualFold(x.Adresse, s.Adresse) {
			continue
		}
		if l.heimGeprueft == nil {
			l.heimGeprueft = map[string]bool{}
		}
		l.heimGeprueft[s.ID] = true
		if !x.HeimBeweis {
			l.Server[i].HeimBeweis = true
			if err := l.speichern(); err != nil {
				log.Printf("Serverliste nicht gespeichert: %v", err)
			}
		}
		return
	}
}

// finde: der gemerkte Server mit dieser ID.
func (l *Serverliste) finde(id string) (Server, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.Server {
		if s.ID == id {
			return s, true
		}
	}
	return Server{}, false
}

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

// wegeSaubern: „adressenAussen" in Normalform, mit Leerzeichen getrennt.
// http:// nur in ein privates oder ein VPN-Netz — durchs Internet geht
// nichts im Klartext.
func wegeSaubern(roh []string) string {
	var out []string
	for _, r := range roh {
		w := aussenSaubern(r)
		u, err := url.Parse(w)
		if w == "" || err != nil || len(out) >= 6 || slices.Contains(out, w) {
			continue
		}
		if u.Scheme == "http" && !ImHeimnetz(u.Hostname()) && !strings.HasSuffix(u.Hostname(), ".ts.net") {
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// aussenWege: die Adressen von aussen dieses Servers, wenn die App sie
// benutzen darf — bekannt, mit Kennung, nicht dieselbe wie zu Hause.
func aussenWege(s Server) []string {
	if s.Kennung == "" {
		return nil
	}
	alle := strings.Fields(s.WegeAussen)
	if len(alle) == 0 && s.AdresseAussen != "" {
		alle = []string{s.AdresseAussen}
	}
	var out []string
	for _, w := range alle {
		if u, err := url.Parse(w); err == nil && !gleicherUrsprung(s.Adresse, u) {
			out = append(out, w)
		}
	}
	return out
}

// aussenWeg: die erste davon; leer, wenn es nur den Weg zu Hause gibt.
func aussenWeg(s Server) string {
	if w := aussenWege(s); len(w) > 0 {
		return w[0]
	}
	return ""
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
		// Schuldet der Server zu Hause den Beweis, glaubt die Liste dem, was
		// dort antwortet, erst danach — und eine andere Kennung nie: Das
		// hebt nur Entfernen und neu Hinzufügen auf.
		if l.heimGesperrt(s) || (heimPflicht(s) && g.Kennung != "" && g.Kennung != s.Kennung) {
			return nil
		}
		neu := s
		if g.Kennung != "" {
			neu.Kennung = g.Kennung
		}
		if !g.Unterwegs || g.AdresseAussen != "" {
			neu.AdresseAussen = g.AdresseAussen
		}
		if g.WegeDa {
			neu.WegeAussen = g.WegeAussen
			if g.WegeAussen == "" {
				neu.AdresseAussen = "" // der Besitzer hat den Weg abgeschaltet
			}
		} else if !g.Unterwegs {
			neu.WegeAussen = "" // ein älterer Server
		}
		if neu == s {
			return nil
		}
		if w := l.geprueft[id]; neu.Kennung != s.Kennung || w != "" && !slices.Contains(aussenWege(neu), w) {
			delete(l.geprueft, id)
		}
		l.Server[i] = neu
		return l.speichern()
	}
	return nil
}

// wegWaehlen: wohin das Fenster für diesen Server soll — die Adresse zu
// Hause oder, wenn dort niemand antwortet, die von aussen. fehler ist
// fehlerAndererServer, wenn von aussen ein anderer Server antwortet, und
// fehlerHeimUnbewiesen, wenn zu Hause etwas antwortet, das den Beweis
// schuldig bleibt, den der Server dort schon einmal erbracht hat.
func (a *App) wegWaehlen(ctx context.Context, s Server) (adresse string, aussen bool, fehler string) {
	adresse, aussen, fehler = a.wegWaehlenRoh(ctx, s)
	// Die Adresse zu Hause, die in diesem Netz nicht bewiesen ist: nicht
	// laden, sondern sagen, warum.
	if !aussen && fehler == "" && a.liste.HeimGesperrt(mussURL(s.Adresse)) {
		fehler = fehlerErreichbar
	}
	return adresse, aussen, fehler
}

func (a *App) wegWaehlenRoh(ctx context.Context, s Server) (string, bool, string) {
	weg := aussenWeg(s)
	if weg != "" {
		// Nach höchstens so langer Zeit steht ein Ergebnis da.
		var ab context.CancelFunc
		ctx, ab = context.WithTimeout(ctx, wegFrist)
		defer ab()
	}
	schluessel := a.liste.beweisSchluessel(s.ID)
	heim := heimPruefbar(s) && len(schluessel) > 0
	// Jede Wahl prüft neu: Ein Beweis gilt nur bis zur nächsten (etwa
	// nach einem Netzwechsel, wenn das Laden zu Hause abbricht).
	a.liste.aussenVergessen(s.ID)
	a.liste.heimVergessen(s.ID)
	if heimPflicht(s) && len(schluessel) == 0 {
		// Abgemeldet: Unter der Adresse zu Hause liegt kein Token, das
		// jemand lesen könnte. Die Anmeldung dort meldet den Schlüssel
		// neu (BeweisMerken).
		a.liste.heimFrei(s.ID)
	}
	// Ohne Adresse von aussen fragt die Wahl nur, wo der Beweis Pflicht
	// ist: Gelernt wird er, sobald die Web-App ihren Schlüssel meldet
	// (heimLernen) — sonst hielte jeder Start (StartAdresse läuft vor dem
	// ersten Bild) auf einen Server, der gar nicht erreichbar ist.
	if weg == "" && (!heim || !heimPflicht(s)) {
		return s.Adresse, false, ""
	}
	frist := halloFristHeim
	if weg == "" {
		frist = 6 * time.Second
	}
	heimFehler := ""
	// Die Adressen von aussen laufen mit, mit etwas Vorsprung für zu Hause.
	// Antwortet eine davon zuerst, bekommt zu Hause noch einen Moment.
	heimCtx, heimAb := context.WithCancel(ctx)
	defer heimAb()
	var aussen chan aussenErgebnis
	if weg != "" {
		aussen = make(chan aussenErgebnis, 1)
		sucheCtx, sucheAb := context.WithCancel(ctx)
		defer sucheAb()
		go func() {
			select {
			case <-sucheCtx.Done():
				aussen <- aussenErgebnis{}
				return
			case <-time.After(heimVorsprung):
			}
			e := a.aussenSuchen(sucheCtx, s, schluessel)
			aussen <- e
			if e.fehler == "" && e.weg != "" {
				select {
				case <-sucheCtx.Done():
				case <-time.After(heimNachfrist):
					heimAb()
				}
			}
		}()
	}
	if g, err := halloMitFrist(heimCtx, a.http, s.Adresse, frist); err == nil {
		fremd := g.Kennung != "" && s.Kennung != "" && g.Kennung != s.Kennung
		switch {
		case fremd && heimPflicht(s):
			heimFehler = fehlerHeimUnbewiesen
		case fremd || !heim:
			if err := a.liste.VomServer(s.ID, g); err != nil {
				log.Printf("Serverliste nicht gespeichert: %v", err)
			}
			return s.Adresse, false, ""
		default:
			err := a.heimBeweisen(heimCtx, s, g, schluessel)
			switch {
			case err == nil:
				a.liste.heimBewiesen(s)
				if err := a.liste.VomServer(s.ID, g); err != nil {
					log.Printf("Serverliste nicht gespeichert: %v", err)
				}
				return s.Adresse, false, ""
			case !heimPflicht(s):
				// Noch nie bewiesen (hinter einer Docker-Bridge, ein
				// älterer Server): wie bisher.
				if err := a.liste.VomServer(s.ID, g); err != nil {
					log.Printf("Serverliste nicht gespeichert: %v", err)
				}
				return s.Adresse, false, ""
			case errors.Is(err, errBeweisFalsch), errors.Is(err, errBeweisZuAlt):
				heimFehler = fehlerHeimUnbewiesen
			default:
				heimFehler = fehlerErreichbar
			}
		}
	}
	if weg == "" {
		return s.Adresse, false, heimFehler
	}
	e := <-aussen
	if e.weg == "" {
		// Überall gefragt, nirgends eine Antwort: gleich sagen, statt das
		// Fenster noch eine halbe Minute auf die Adresse zu Hause warten zu
		// lassen.
		return s.Adresse, false, oder(heimFehler, oder(e.fehler, fehlerErreichbar))
	}
	a.liste.aussenGeprueft(s, e.weg, e.abdruck)
	return e.weg, true, ""
}

const (
	// wegFrist: Nach dieser Zeit sagt die App, woran es liegt, statt
	// weiter zu warten.
	wegFrist = 6 * time.Second
	// heimVorsprung: so lange hat die Adresse zu Hause den Vortritt;
	// heimNachfrist: so lange noch, wenn eine von aussen schon bereitsteht.
	heimVorsprung = 300 * time.Millisecond
	heimNachfrist = 600 * time.Millisecond
)

// aussenErgebnis: die erste bewiesene Adresse von aussen, oder warum keine.
type aussenErgebnis struct {
	weg     string
	abdruck string // das festzunagelnde Zertifikat; leer: ein gewöhnliches
	fehler  string
}

// aussenSuchen prüft alle Adressen von aussen zugleich und nimmt die erste,
// die den Beweis erbringt.
func (a *App) aussenSuchen(ctx context.Context, s Server, schluessel [][]byte) aussenErgebnis {
	wege := aussenWege(s)
	kanal := make(chan aussenErgebnis, len(wege))
	for _, w := range wege {
		go func() { kanal <- aussenPruefen(ctx, s, w, schluessel) }()
	}
	fehler := ""
	for range wege {
		e := <-kanal
		if e.weg != "" {
			return e
		}
		// „Ein anderer Server" ist ernster als „zu alt" oder „nie angemeldet".
		if fehler == "" || e.fehler == fehlerAndererServer {
			fehler = oder(e.fehler, fehler)
		}
	}
	return aussenErgebnis{fehler: fehler}
}

// aussenPruefen: Antwortet unter w dieser Server? Kennung und Beweis, und
// bei einem Zertifikat, das Windows nicht kennt, der daran gebundene Beweis
// v2. Ausser der öffentlichen Kennung geht dabei nichts hin und her.
func aussenPruefen(ctx context.Context, s Server, w string, schluessel [][]byte) aussenErgebnis {
	p := neueProbe()
	defer p.CloseIdleConnections()
	g, err := halloMitFrist(ctx, p.Client, w, 5*time.Second)
	if err != nil {
		return aussenErgebnis{}
	}
	if g.Kennung == "" || g.Kennung != s.Kennung {
		return aussenErgebnis{fehler: fehlerAndererServer}
	}
	if len(schluessel) == 0 {
		return aussenErgebnis{fehler: fehlerBeweisFehlt}
	}
	abdruck, gueltig := p.zertifikat()
	if gueltig {
		abdruck = ""
	}
	// Erst der Schlüssel von aussen, dann der von zu Hause: Passt einer,
	// ist es der echte Server (der andere kann zu einem abgemeldeten Token
	// gehören).
	for _, k := range schluessel {
		if err = beweisenMit(ctx, p.Client, w, k, s.Kennung, abdruck); !errors.Is(err, errBeweisFalsch) {
			break
		}
	}
	switch {
	case err == nil:
		return aussenErgebnis{weg: w, abdruck: abdruck}
	case errors.Is(err, errBeweisZuAlt):
		return aussenErgebnis{fehler: fehlerServerZuAlt}
	case errors.Is(err, errBeweisFalsch):
		return aussenErgebnis{fehler: fehlerAndererServer}
	}
	// Keine Antwort: wie ein Server, der nicht erreichbar ist.
	return aussenErgebnis{}
}

// oder: a, wenn gesetzt, sonst b.
func oder(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// mussURL: eine gemerkte Adresse als URL (sie ist geprüft; nil sonst).
func mussURL(adresse string) *url.URL {
	u, _ := url.Parse(adresse)
	return u
}

// heimBeweisen: der Beweis unter der Adresse zu Hause, mit jedem gemerkten
// Schlüssel; g ist die Antwort auf /hello dort. errBeweisFalsch, wenn dort
// keine oder eine andere Kennung steht.
func (a *App) heimBeweisen(ctx context.Context, s Server, g Gefunden, schluessel [][]byte) error {
	if s.Kennung == "" || g.Kennung != s.Kennung || len(schluessel) == 0 {
		return errBeweisFalsch
	}
	var err error
	for _, k := range schluessel {
		if err = beweisen(ctx, a.http, s.Adresse, k, s.Kennung); !errors.Is(err, errBeweisFalsch) {
			break
		}
	}
	return err
}

// heimLernen: Die Web-App zu Hause hat eben ihren Schlüssel gemeldet — den
// Beweis dort gleich versuchen (einmal je Schlüssel und Sitzung), damit
// die Liste lernt, dass er hier gelingt. Scheitert er, ändert sich nichts.
func (a *App) heimLernen(s Server, schluessel string) {
	if !heimPruefbar(s) || s.HeimBeweis {
		return
	}
	a.mu.Lock()
	if a.heimVersucht == nil {
		a.heimVersucht = map[string]string{}
	}
	if a.heimVersucht[s.ID] == schluessel {
		a.mu.Unlock()
		return
	}
	a.heimVersucht[s.ID] = schluessel
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		g, err := halloMitFrist(ctx, a.http, s.Adresse, 6*time.Second)
		if err != nil {
			return
		}
		if a.heimBeweisen(ctx, s, g, a.liste.beweisSchluessel(s.ID)) == nil {
			a.liste.heimBewiesen(s)
		}
	}()
}

// NetzGewechselt: Windows meldet eine andere Adresse dieses Rechners (ein
// anderes WLAN, Kabel, VPN). Kein Beweis zu Hause gilt mehr. Ist gerade die
// Web-App eines Servers zu Hause geladen, der den Beweis dort schuldet,
// geht bis zum neuen Beweis keine Anfrage hin (HeimGesperrt) — und dann
// bleibt sie, führt nach aussen, oder die eingebaute Seite sagt, warum.
func (a *App) NetzGewechselt() {
	a.liste.heimVergessen("")
	a.dl.NetzWechsel()
	a.mu.Lock()
	a.netzStand++
	stand := a.netzStand
	id := a.heimAktiv
	a.mu.Unlock()
	s, ok := a.liste.finde(id)
	if id == "" || !ok || (!heimPflicht(s) && aussenWeg(s) == "") {
		return
	}
	a.host.Auftrag(func() { a.host.PlayerNetz(false) })
	go func() {
		// Das neue Netz braucht einen Moment, bis es trägt; mehrere
		// Meldungen kurz hintereinander zählen einmal.
		time.Sleep(netzPause)
		a.mu.Lock()
		aktuell := a.netzStand == stand && a.heimAktiv == id
		a.mu.Unlock()
		if !aktuell {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ziel, aussen, fehler := a.wegWaehlen(ctx, s)
		a.host.Auftrag(func() {
			a.mu.Lock()
			aktuell := a.netzStand == stand && a.heimAktiv == id
			a.mu.Unlock()
			if !aktuell {
				return
			}
			switch {
			case aussen:
				a.host.Navigieren(ziel + "/")
			case fehler != "":
				a.host.Navigieren(seitenAdresse + "?" + url.Values{"fehler": {fehler}, "id": {s.ID}}.Encode())
			default:
				// Bewiesen: Die Web-App zu Hause läuft weiter, der Film auch.
				a.host.PlayerNetz(true)
			}
		})
	}()
}

// netzPause: so lange wartet NetzGewechselt, bis das neue Netz trägt.
var netzPause = 1500 * time.Millisecond

// ---------------------------------------------------------------- Beweis

const beweisPraefix = "bobcine-beweis-v1|"

var (
	errBeweisZuAlt  = errors.New("server kennt den beweis nicht")
	errBeweisFalsch = errors.New("beweis passt nicht")
	// errBeweisSpaeter: Der Server ist gerade gebremst oder gestört (429,
	// 5xx) — wie „nicht erreichbar", kein Zeichen für einen anderen Server.
	errBeweisSpaeter = errors.New("beweis gerade nicht möglich")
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
	return beweisenMit(ctx, client, adresse, schluessel, kennung, "")
}

// beweisRechnen2: der Beweis v2, an das gesehene Zertifikat gebunden. Sitzt
// jemand dazwischen und reicht die Frage durch, hat der Server sein eigenes
// Zertifikat eingerechnet und die App das des anderen — er passt nicht.
func beweisRechnen2(schluessel []byte, nonce, kennung, adresse, zertifikat string) string {
	m := hmac.New(sha256.New, schluessel)
	m.Write([]byte("bobcine-beweis-v2|" + nonce + "|" + kennung + "|" + adresse + "|" + zertifikat))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// beweisenMit: beweisen, mit zertifikat als Beweis v2.
func beweisenMit(ctx context.Context, client *http.Client, adresse string, schluessel []byte, kennung, zertifikat string) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	zufall := make([]byte, 32)
	if _, err := rand.Read(zufall); err != nil {
		return err
	}
	nonce := base64.RawURLEncoding.EncodeToString(zufall)
	adresse = strings.TrimRight(adresse, "/")
	frage := map[string]any{"nonce": nonce, "geraet": beweisGeraet(schluessel), "adresse": adresse}
	soll := beweisRechnen(schluessel, nonce, kennung, adresse)
	if zertifikat != "" {
		frage["v"] = 2
		soll = beweisRechnen2(schluessel, nonce, kennung, adresse, zertifikat)
	}
	rumpf, _ := json.Marshal(frage)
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
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest && zertifikat != "" {
		return errBeweisZuAlt
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return errBeweisSpaeter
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
	if !hmac.Equal([]byte(a.Beweis), []byte(soll)) {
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
	a.downloadAnmeldung(u, token)
	aussen := !gleicherUrsprung(s.Adresse, u)
	if token == "" {
		a.liste.beweisSetzen(s.ID, aussen, "")
		return
	}
	if !tokenMuster.MatchString(token) {
		return
	}
	schluessel := hex.EncodeToString(beweisSchluesselAus(token))
	a.liste.beweisSetzen(s.ID, aussen, schluessel)
	if !aussen {
		a.heimLernen(s, schluessel)
	}
	a.verbindungLernen(s, strings.TrimRight(u.Scheme+"://"+u.Host, "/"), token, schluessel)
}

// verbindungLernen fragt einmal je Anmeldung und Sitzung nach den Wegen von
// unterwegs (GET /me/verbindung) — dort, wo die Web-App mit diesem Token
// ohnehin angemeldet ist. /hello nennt sie nur zu Hause; hinter einer
// Docker-Bridge oder in den Ferien erführe die App sonst nie, dass sich die
// Adresse geändert hat.
func (a *App) verbindungLernen(s Server, ursprung, token, schluessel string) {
	a.mu.Lock()
	if a.wegeGefragt == nil {
		a.wegeGefragt = map[string]string{}
	}
	schon := a.wegeGefragt[s.ID] == ursprung+schluessel
	a.wegeGefragt[s.ID] = ursprung + schluessel
	a.mu.Unlock()
	if schon {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", ursprung+"/api/v1/me/verbindung", nil)
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", "BobcineDesktop/"+version)
		resp, err := a.ohneWeiterleitung().Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		var v struct {
			Kennung        string    `json:"kennung"`
			AdresseAussen  string    `json:"adresseAussen"`
			AdressenAussen *[]string `json:"adressenAussen"`
		}
		if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&v) != nil ||
			v.AdressenAussen == nil || s.Kennung != "" && v.Kennung != s.Kennung {
			return
		}
		if err := a.liste.VomServer(s.ID, Gefunden{Kennung: v.Kennung, AdresseAussen: aussenSaubern(v.AdresseAussen),
			WegeAussen: wegeSaubern(*v.AdressenAussen), WegeDa: true}); err != nil {
			log.Printf("Serverliste nicht gespeichert: %v", err)
		}
	}()
}

// ohneWeiterleitung: der Client der App, der keiner Weiterleitung folgt — das
// Token ginge sonst mit.
func (a *App) ohneWeiterleitung() *http.Client {
	c := *a.http
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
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
// abdruck ist sein Zertifikat, wenn Windows es nicht kennt: Ab jetzt gilt
// unter weg nur noch dieses.
func (l *Serverliste) aussenGeprueft(s Server, weg, abdruck string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, x := range l.Server {
		if x.ID == s.ID && x.Kennung == s.Kennung && slices.Contains(aussenWege(x), weg) {
			if l.geprueft == nil {
				l.geprueft = map[string]string{}
			}
			l.geprueft[s.ID] = weg
			vertrauen(weg, abdruck)
			if x.Zertifikat != abdruck {
				l.Server[i].Zertifikat = abdruck
				if err := l.speichern(); err != nil {
					log.Printf("Serverliste nicht gespeichert: %v", err)
				}
			}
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
		// Die eingebaute Seite (oder etwas anderes): keine Web-App zu Hause.
		a.mu.Lock()
		a.heimAktiv = ""
		a.mu.Unlock()
		return
	}
	zuHause := gleicherUrsprung(s.Adresse, u)
	a.mu.Lock()
	if zuHause {
		if a.aussenAktiv == s.ID {
			a.aussenAktiv = ""
		}
		a.heimAktiv = s.ID
	} else {
		a.aussenAktiv = s.ID
		a.heimAktiv = ""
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
