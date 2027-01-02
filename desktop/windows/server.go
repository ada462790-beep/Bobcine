// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Server ist ein gemerkter Bobcine-Server.
type Server struct {
	ID string `json:"id"`
	// Adresse: Schema, Host und Anschluss, ohne Pfad —
	// http://192.168.1.10:8097. Die Web-App liegt dort unter „/".
	Adresse string    `json:"adresse"`
	Name    string    `json:"name"`
	Version string    `json:"version,omitempty"`
	Zuletzt time.Time `json:"zuletzt,omitempty"`
	// AdresseAussen: die eigene Adresse von aussen, wie der Server sie in
	// /hello nennt (aussenweg.go); Kennung: seine feste Kennung, zu Hause
	// gelesen. Beide leer bei älteren Servern — dann wie bisher.
	AdresseAussen string `json:"adresseAussen,omitempty"`
	Kennung       string `json:"kennung,omitempty"`
	// WegeAussen: alle Adressen von unterwegs, die beste zuerst, mit
	// Leerzeichen getrennt (Server ab 0.1.72). Zertifikat: der Fingerabdruck
	// dessen, das dort zuletzt den Beweis erbrachte — leer bei einem
	// gewöhnlichen, das Windows kennt (vertrauen.go).
	WegeAussen string `json:"wegeAussen,omitempty"`
	Zertifikat string `json:"zertifikat,omitempty"`
	// LinkZertifikat: der Fingerabdruck für Adresse selbst, aus dem Link,
	// mit dem dieser Server hinzukam (einladung.go).
	LinkZertifikat string `json:"linkZertifikat,omitempty"`
	// HeimBeweis: Der Server hat unter Adresse schon einmal bewiesen, dass
	// er das Token der Web-App kennt (aussenweg.go, heimPruefbar). Ab dann
	// lädt das Fenster die Web-App dort in jedem neuen Netz erst nach dem
	// Beweis — ein fremdes WLAN mit derselben Adresse und der kopierten
	// (öffentlichen) Kennung bekäme sonst das Token und könnte es aus dem
	// Speicher der Seite lesen. Server, bei denen das nie klappt (hinter
	// einer Docker-Bridge, ältere), bleiben unmarkiert — wie bisher. Zurück
	// nur durch Entfernen und neu Hinzufügen.
	HeimBeweis bool `json:"heimBeweis,omitempty"`
}

// Serverliste hält die gemerkten Server und welcher gerade gilt — wie in
// Emby und in den Bobcine-Apps für Apple und Android.
type Serverliste struct {
	mu     sync.Mutex
	pfad   string
	Server []Server `json:"server"`
	Aktiv  string   `json:"aktiv,omitempty"`

	// Beweis: Server-ID → SHA-256 über das Token der Web-App (hex), wie der
	// Server es statt des Tokens speichert. Damit prüft die App unter der
	// Adresse von aussen, dass dort der echte Server antwortet (aussenweg.go,
	// beweisen). Kein Token: Anmelden lässt sich damit nicht. Gespeichert,
	// damit der Weg auch nach einem Start unterwegs geprüft werden kann.
	Beweis map[string]string `json:"beweis,omitempty"`

	// BeweisAussen: dasselbe aus der Web-App unter der (geprüften) Adresse
	// von aussen — dort meldet man sich mit eigenem Token an. Getrennt,
	// damit das Abmelden dort nur dieses vergisst: Sonst bliebe der
	// Schlüssel eines abgemeldeten Tokens, und jeder Beweis von unterwegs
	// sähe aus wie ein anderer Server, bis man wieder zu Hause ist.
	BeweisAussen map[string]string `json:"beweisAussen,omitempty"`

	// geprueft: Server-ID → Adresse von aussen, unter der /hello in dieser
	// Sitzung dieselbe Kennung genannt und der Server den Beweis erbracht
	// hat (aussenweg.go). Erst dann gehört sie zum Server — für Brücke,
	// Player und Navigation. Nicht gespeichert:
	// nach jedem Start wird neu geprüft.
	geprueft map[string]string

	// heimGeprueft: Server-ID → unter der Adresse zu Hause hat der Server
	// in diesem Netz den Beweis erbracht (aussenweg.go). Für Server mit
	// HeimBeweis gehört die Adresse zu Hause erst dann zum Server, und erst
	// dann geht eine Anfrage des Fensters dorthin (HeimGesperrt). Nicht
	// gespeichert; ein Netzwechsel vergisst es (NetzGewechselt).
	heimGeprueft map[string]bool
}

func LadeServerliste(pfad string) (*Serverliste, error) {
	l := &Serverliste{pfad: pfad}
	err := jsonLesen(pfad, l)
	if l.Server == nil {
		l.Server = []Server{}
	}
	return l, err
}

func (l *Serverliste) speichern() error {
	if l.pfad == "" {
		return nil
	}
	return jsonSchreiben(l.pfad, l)
}

// Kopie gibt die Liste zurück, ohne dass der Aufrufer sie verändern kann.
func (l *Serverliste) Kopie() ([]Server, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Server(nil), l.Server...), l.Aktiv
}

// Merken nimmt einen Server auf oder frischt ihn auf (gleiche Adresse =
// derselbe Server) und macht ihn zum aktiven.
func (l *Serverliste) Merken(s Server) (Server, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s.Zuletzt = time.Now().UTC()
	for i, alt := range l.Server {
		if strings.EqualFold(alt.Adresse, s.Adresse) {
			s.ID = alt.ID
			if s.Kennung == "" {
				s.Kennung = alt.Kennung
			}
			if s.LinkZertifikat == "" {
				s.LinkZertifikat = alt.LinkZertifikat
			}
			if s.AdresseAussen != alt.AdresseAussen || s.WegeAussen != alt.WegeAussen || s.Kennung != alt.Kennung {
				delete(l.geprueft, s.ID)
			}
			// Neu hinzugefügt: Was der Server bisher bewiesen hat, lernt
			// die App neu (so hebt man die Markierung auf).
			delete(l.heimGeprueft, s.ID)
			l.Server[i] = s
			l.Aktiv = s.ID
			return s, l.speichern()
		}
	}
	if s.ID == "" {
		s.ID = neueKennung()
	}
	l.Server = append(l.Server, s)
	l.Aktiv = s.ID
	return s, l.speichern()
}

// Waehlen macht einen gemerkten Server zum aktiven.
func (l *Serverliste) Waehlen(id string) (Server, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, s := range l.Server {
		if s.ID == id {
			l.Server[i].Zuletzt = time.Now().UTC()
			l.Aktiv = id
			return l.Server[i], true, l.speichern()
		}
	}
	return Server{}, false, nil
}

// Entfernen vergisst einen Server. War er der aktive, gilt keiner mehr —
// beim nächsten Start erscheint die Auswahl.
func (l *Serverliste) Entfernen(id string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, s := range l.Server {
		if s.ID == id {
			l.Server = append(l.Server[:i], l.Server[i+1:]...)
			delete(l.geprueft, id)
			delete(l.heimGeprueft, id)
			delete(l.Beweis, id)
			delete(l.BeweisAussen, id)
			if l.Aktiv == id {
				l.Aktiv = ""
			}
			if s.LinkZertifikat != "" {
				vertrauen(s.Adresse, "")
			}
			return true, l.speichern()
		}
	}
	return false, nil
}

// AktiverServer ist der Server, mit dem das Fenster startet.
func (l *Serverliste) AktiverServer() (Server, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.Server {
		if s.ID == l.Aktiv {
			return s, true
		}
	}
	return Server{}, false
}

// Gehoert sagt, ob eine Adresse zu einem gemerkten Server gehört (gleicher
// Ursprung: Schema, Host, Anschluss).
func (l *Serverliste) Gehoert(u *url.URL) (Server, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.Server {
		if gleicherUrsprung(s.Adresse, u) {
			// Muss der Server zu Hause den Beweis erbringen und steht er in
			// diesem Netz noch aus, gehört die Adresse nicht zu ihm — keine
			// Brücke, kein Player, kein Schlüssel (aussenweg.go).
			if l.heimGesperrt(s) {
				return Server{}, false
			}
			return s, true
		}
	}
	// Die Adresse von aussen eines gemerkten Servers gehört auch dazu —
	// der Server hat sie selbst genannt (aussenweg.go) —, aber erst, wenn
	// /hello dort in dieser Sitzung dieselbe Kennung genannt hat. Vorher
	// öffnet sie sich im Browser und bekommt keine Brücke: Ein Server (oder
	// wer die Antwort zu Hause fälscht) kann so keinen fremden Ursprung
	// unterschieben, den die App ungeprüft für ihn hält.
	for _, s := range l.Server {
		if w := l.geprueft[s.ID]; w != "" && slices.Contains(aussenWege(s), w) && gleicherUrsprung(w, u) {
			return s, true
		}
	}
	return Server{}, false
}

func gleicherUrsprung(adresse string, u *url.URL) bool {
	a, err := url.Parse(adresse)
	if err != nil || u == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, u.Scheme) && strings.EqualFold(hostMitPort(a), hostMitPort(u))
}

// hostMitPort ergänzt den Standardanschluss des Schemas, damit
// https://x und https://x:443 als gleich gelten.
func hostMitPort(u *url.URL) string {
	if u.Port() != "" {
		return strings.ToLower(u.Host)
	}
	p := "80"
	if strings.EqualFold(u.Scheme, "https") {
		p = "443"
	}
	return strings.ToLower(net.JoinHostPort(u.Hostname(), p))
}

func neueKennung() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------- Adresse

// Fehlercodes für die eingebaute Seite. Sie übersetzt sie selbst (Deutsch
// oder Englisch, je nach Windows).
const (
	fehlerAdresse     = "adresse_ungueltig"
	fehlerErreichbar  = "nicht_erreichbar"
	fehlerKeinBobcine = "kein_bobcine"
	fehlerZertifikat  = "zertifikat"
	fehlerUnbekannt   = "unbekannt"
	fehlerNichtErlaub = "nicht_erlaubt"
)

// istBobcine: Antwortet dort ein Bobcine-Server? Bobcine nennt sich in /hello
// unter „server" weiter „Lumen" (für Apps einer Lumen- oder Bobine-Fassung)
// und unter „produkt" „Bobcine"; Server einer Bobine-Fassung sagen
// „produkt":"Bobine", Server einer Lumen-Fassung kennen nur „server":"Lumen".
func istBobcine(server, produkt string) bool {
	switch {
	case server == "Lumen" || server == "Bobine" || server == "Bobcine":
		return true
	default:
		return produkt == "Bobine" || produkt == "Bobcine"
	}
}

type codeFehler struct{ code string }

func (f codeFehler) Error() string { return f.code }

func fehlerCode(err error) string {
	var c codeFehler
	if errors.As(err, &c) {
		return c.code
	}
	return fehlerUnbekannt
}

// Kandidaten macht aus dem, was jemand eintippt, die Adressen, unter denen
// Bobcine nachsehen soll — in dieser Reihenfolge:
//
//	192.168.1.10           → http://192.168.1.10:8097, https://192.168.1.10
//	192.168.1.10:8097      → http://192.168.1.10:8097
//	https://bobcine.example   → https://bobcine.example, (kein zweiter Versuch)
//	bobcine.example           → https://bobcine.example:8097, https://bobcine.example
//	http://nas              → http://nas, http://nas:8097
//
// Pfad, Suche und Anker fallen weg: Die Web-App liegt immer unter „/".
func Kandidaten(eingabe string) ([]string, error) {
	e := strings.TrimSpace(eingabe)
	e = strings.TrimRight(e, "/")
	if e == "" || strings.ContainsAny(e, " \t\r\n") || strings.HasSuffix(e, ":") {
		return nil, codeFehler{fehlerAdresse}
	}
	mitSchema := strings.Contains(e, "://")
	if !mitSchema {
		e = "http://" + e
	}
	u, err := url.Parse(e)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return nil, codeFehler{fehlerAdresse}
	}
	schema := strings.ToLower(u.Scheme)
	if schema != "http" && schema != "https" {
		return nil, codeFehler{fehlerAdresse}
	}
	host := u.Hostname()
	if strings.HasPrefix(host, "[") || strings.ContainsAny(host, "/\\@") {
		return nil, codeFehler{fehlerAdresse}
	}
	if p := u.Port(); p != "" {
		if !mitSchema && !ImHeimnetz(host) {
			schema = "https" // ein Name im Internet: nie im Klartext
		}
		return []string{schema + "://" + net.JoinHostPort(host, p)}, nil
	}
	ohnePort := schema + "://" + bracket(host)
	mitPort := "http://" + net.JoinHostPort(host, standardPort)
	switch {
	case !mitSchema && !ImHeimnetz(host):
		// Ein Name im Internet ohne „http://": nur verschlüsselt. Sonst
		// gingen PIN und Gerätetoken im fremden WLAN im Klartext über das
		// Netz. Wer es wirklich will, schreibt „http://" davor.
		// Zuerst der Port, den Bobcine selbst verschlüsselt (ab 0.1.72).
		return []string{"https://" + net.JoinHostPort(host, standardPort), "https://" + bracket(host)}, nil
	case !mitSchema:
		return []string{mitPort, "https://" + bracket(host)}, nil
	case schema == "http":
		return []string{ohnePort, mitPort}, nil
	default:
		return []string{ohnePort}, nil
	}
}

// ImHeimnetz: Adresse oder Name gehört ins eigene Netz — private und
// eigene IP-Bereiche (auch 100.64/10 von Tailscale), Namen ohne Punkt und
// .local/.lan/.home.arpa/.localhost/.fritz.box/.home/.internal. Wie Adresswarnung.imHeimnetz in der
// Android-App.
func ImHeimnetz(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	if h == "localhost" || (!strings.Contains(h, ".") && !strings.Contains(h, ":")) {
		return true
	}
	for _, e := range []string{".local", ".lan", ".home.arpa", ".localhost", ".fritz.box", ".home", ".internal"} {
		if strings.HasSuffix(h, e) {
			return true
		}
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return true
	}
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return cgnat.Contains(ip)
}

// bracket setzt IPv6-Adressen in eckige Klammern (http://[fe80::1]).
func bracket(host string) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// Gefunden ist die Antwort eines Bobcine-Servers auf /api/v1/hello.
type Gefunden struct {
	Adresse      string `json:"adresse"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	Eingerichtet bool   `json:"eingerichtet"`
	// Die Adresse von aussen und die Kennung des Servers (aussenweg.go);
	// Unterwegs: der Server hielt die Anfrage für eine von aussen.
	AdresseAussen string `json:"adresseAussen,omitempty"`
	Kennung       string `json:"kennung,omitempty"`
	Unterwegs     bool   `json:"-"`
	// WegeAussen wie in Server; WegeDa: Der Server hat die Liste genannt
	// (leer heisst dann: kein Weg mehr, einen gemerkten vergessen).
	WegeAussen string `json:"-"`
	WegeDa     bool   `json:"-"`
}

// Pruefen fragt jede Kandidaten-Adresse nach /api/v1/hello — der Weg, den
// auch die Apps beim Verbinden nehmen. Er ist ohne Anmeldung offen und
// verrät nur, dass hier ein Bobcine läuft, wie er heisst und welche Fassung.
func Pruefen(ctx context.Context, client *http.Client, eingabe string) (Gefunden, error) {
	kandidaten, err := Kandidaten(eingabe)
	if err != nil {
		return Gefunden{}, err
	}
	// Alle zugleich: Ein Anschluss, der Pakete still verwirft, hielte sonst
	// den nächsten auf. Die Reihenfolge entscheidet, wenn mehrere antworten.
	type ergebnis struct {
		g   Gefunden
		err error
	}
	kanal := make([]chan ergebnis, len(kandidaten))
	for i, k := range kandidaten {
		kanal[i] = make(chan ergebnis, 1)
		go func() {
			g, err := hallo(ctx, client, k)
			kanal[i] <- ergebnis{g, err}
		}()
	}
	var letzter error = codeFehler{fehlerErreichbar}
	for _, c := range kanal {
		e := <-c
		if e.err == nil {
			return e.g, nil
		}
		// „Kein Bobcine" und „Zertifikat" sagen mehr als „nicht erreichbar",
		// und „Zertifikat" mehr als „kein Bobcine": Auf 443 antwortet oft das
		// NAS selbst.
		if c := fehlerCode(e.err); c == fehlerZertifikat || fehlerCode(letzter) == fehlerErreichbar {
			letzter = e.err
		}
	}
	return Gefunden{}, letzter
}

func hallo(ctx context.Context, client *http.Client, basis string) (Gefunden, error) {
	return halloMitFrist(ctx, client, basis, 6*time.Second)
}

// halloMitFrist: hallo mit eigener Frist — kurz fürs Heimnetz, wenn es
// noch einen Weg von aussen gibt.
func halloMitFrist(ctx context.Context, client *http.Client, basis string, frist time.Duration) (Gefunden, error) {
	ctx, cancel := context.WithTimeout(ctx, frist)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", basis+"/api/v1/hello", nil)
	if err != nil {
		return Gefunden{}, codeFehler{fehlerAdresse}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "BobcineDesktop/"+version)
	resp, err := client.Do(req)
	if err != nil {
		var zert *tls.CertificateVerificationError
		var unbekannt x509.UnknownAuthorityError
		var name x509.HostnameError
		if errors.As(err, &zert) || errors.As(err, &unbekannt) || errors.As(err, &name) {
			return Gefunden{}, codeFehler{fehlerZertifikat}
		}
		return Gefunden{}, codeFehler{fehlerErreichbar}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden && strings.HasPrefix(basis, "http://") {
		// Aus dem Internet nur verschlüsselt: Der Server nennt die Adresse.
		var a struct{ Code, Adresse string }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&a)
		if neu := aussenSaubern(a.Adresse); a.Code == "nur_verschluesselt" && neu == "https"+strings.TrimPrefix(basis, "http") {
			return halloMitFrist(ctx, client, neu, frist)
		}
	}
	if resp.StatusCode != http.StatusOK {
		return Gefunden{}, codeFehler{fehlerKeinBobcine}
	}
	var h struct {
		Server  string `json:"server"`
		Produkt string `json:"produkt"`
		Name    string `json:"name"`
		Version string `json:"version"`
		SetUp   bool   `json:"setUp"`

		AdresseAussen  string    `json:"adresseAussen"`
		AdressenAussen *[]string `json:"adressenAussen"`
		Kennung        string    `json:"kennung"`
		Unterwegs      bool      `json:"unterwegs"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&h); err != nil || !istBobcine(h.Server, h.Produkt) {
		return Gefunden{}, codeFehler{fehlerKeinBobcine}
	}
	// Hat der Besitzer keinen Namen vergeben, steht der Host da — so sieht
	// man in der Liste wenigstens, welcher Rechner es ist.
	name := strings.TrimSpace(h.Name)
	if name == "" {
		if u, err := url.Parse(basis); err == nil {
			name = u.Hostname()
		}
	}
	kennung := strings.TrimSpace(h.Kennung)
	if len(kennung) > 64 {
		kennung = ""
	}
	wege := ""
	if h.AdressenAussen != nil {
		wege = wegeSaubern(*h.AdressenAussen)
	}
	return Gefunden{Adresse: basis, WegeAussen: wege, WegeDa: h.AdressenAussen != nil, Name: kuerzen(name, 80), Version: kuerzen(h.Version, 40), Eingerichtet: h.SetUp,
		AdresseAussen: aussenSaubern(h.AdresseAussen), Kennung: kennung, Unterwegs: h.Unterwegs}, nil
}

func kuerzen(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
