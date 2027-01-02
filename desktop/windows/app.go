// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// seitenAdresse ist die eingebaute Seite „Server hinzufügen". Sie kommt
// nicht aus dem Netz: Anfragen an diesen Host beantwortet die App selbst
// (seite.go). .localhost geht nach RFC 6761 nie ins Netz hinaus, und für
// den Browser ist es ein sicherer Ursprung.
// Der Name bleibt aus der Zeit, als Bobcine Lumen hiess: Er ist der Ursprung
// der eingebauten Seite im WebView2-Profil, das bei der Übernahme mitzieht.
const seitenHost = "lumen.localhost"
const seitenAdresse = "http://" + seitenHost + "/"

// Host ist, was die App vom Fenster braucht. Unter Windows ist das
// WebView2 (fenster_windows.go), in den Tests eine Attrappe.
type Host interface {
	// Auftrag führt f im Fenster-Thread aus. Alles, was WebView2 anfasst,
	// muss dort laufen.
	Auftrag(f func())
	// Die folgenden nur im Fenster-Thread aufrufen.
	Navigieren(adresse string)
	Skript(js string)
	Extern(adresse string)
	InstallerStarten(pfad string) error
	// InstallerStill startet den Installer ohne Fenster (/S) — beim
	// Beenden, wenn Updates automatisch installiert werden.
	InstallerStill(pfad string) error
	Schliessen()
	// TonausgabeErlauben erlaubt (an) oder nimmt zurück, dass die Seite
	// dieses Ursprungs die Audio-Ausgabegeräte sieht und wählt
	// (tonausgabe.go). fertig kommt im Fenster-Thread.
	TonausgabeErlauben(ursprung string, an bool, fertig func(error))
	// Der eigene Player (player.go, player_windows.go). PlayerDa sagt, ob
	// libmpv bereitliegt; ohne spielt die Web-App wie bisher selbst.
	PlayerDa() bool
	PlayerAbspielen(ursprung string, a PlayerAuftrag) error
	PlayerBefehl(ursprung string, b PlayerBefehl) error
	// PlayerNetz hält einen Film an, der vom Server kommt (frei = false:
	// anderes Netz, der Server hat sich dort noch nicht ausgewiesen), oder
	// lässt ihn an derselben Stelle weiterlaufen.
	PlayerNetz(frei bool)
	// OrdnerWaehlen zeigt die Ordnerauswahl von Windows; fertig bekommt den
	// Pfad oder "" (abgebrochen).
	OrdnerWaehlen(start string, fertig func(pfad string))
}

type App struct {
	host     Host
	liste    *Serverliste
	upd      *Aktualisierer
	http     *http.Client
	ordner   string // %APPDATA%\Bobcine
	lokal    string // %LOCALAPPDATA%\Bobcine
	keinNetz bool   // Selbsttest: nicht bei GitHub fragen

	mu    sync.Mutex
	stand UpdateStand
	veroe *Veroeffentlichung

	helfer *HelferDienst   // Umwandlungs-Helfer (helfer.go)
	dl     *DownloadDienst // Downloads (downloads.go)

	// Welcher Server gerade über die Adresse von aussen geladen ist, und
	// bei welchen /hello zu Hause in dieser Sitzung schon gelesen wurde
	// (aussenweg.go). Unter mu.
	aussenAktiv string
	gelernt     map[string]bool

	// Welcher Server gerade über die Adresse zu Hause geladen ist, bei
	// welchen der Beweis dort in dieser Sitzung schon versucht wurde, und
	// wie viele Netzwechsel es gab (aussenweg.go). Unter mu.
	heimAktiv    string
	heimVersucht map[string]string
	wegeGefragt  map[string]string // Server-ID → womit zuletzt nach den Wegen gefragt wurde
	netzStand    int
}

func NeueApp(host Host, ordner, lokal string) (*App, error) {
	liste, err := LadeServerliste(filepath.Join(ordner, "server.json"))
	if err != nil {
		// Eine kaputte Datei soll den Start nicht verhindern: Dann eben
		// mit leerer Liste, und die Datei wird beim nächsten Merken neu
		// geschrieben.
		log.Printf("Serverliste unlesbar, beginne leer: %v", err)
	}
	liste.linkZertifikateLaden()
	a := &App{
		host:   host,
		liste:  liste,
		ordner: ordner,
		lokal:  lokal,
		http:   netzClient(10 * time.Second),
		upd:    neuerAktualisierer(),
		helfer: neuerHelferDienst(helferSystemNeu(), ordner, lokal, helferProgramm()),
		dl:     neuerDownloadDienst(lokal),
	}
	a.downloadsEinrichten()
	return a, nil
}

// StartAdresse: der zuletzt gewählte Server, sonst die Auswahl. Kennt er
// eine Adresse von aussen, zuerst kurz die zu Hause, sonst die von aussen
// (aussenweg.go) — so kommt man nach jedem Start wieder übers Heimnetz.
func (a *App) StartAdresse() string {
	if s, ok := a.liste.AktiverServer(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return a.zielFuer(ctx, s)
	}
	return seitenAdresse
}

// ---------------------------------------------------------------- Navigation

// Weg sagt, was mit einer Navigation geschehen soll.
type Weg int

const (
	WegErlauben Weg = iota // im Fenster laden
	WegExtern              // im Standardbrowser öffnen
	WegSperren             // gar nicht
)

// Wohin entscheidet für eine Navigation im Hauptfenster: Die Web-App des
// gewählten Servers und die eingebaute Seite bleiben im Fenster; alles
// andere — IMDb, TMDb, GitHub, eine Anleitung — öffnet der Standardbrowser.
// So kann eine fremde Seite nie an die Brücke zur App (bruecke.js).
func (a *App) Wohin(adresse string) Weg {
	u, err := url.Parse(adresse)
	if err != nil {
		return WegSperren
	}
	switch strings.ToLower(u.Scheme) {
	case "about", "data", "blob":
		return WegErlauben
	case "http", "https":
	case "mailto":
		return WegExtern
	default:
		return WegSperren
	}
	if strings.EqualFold(u.Host, seitenHost) {
		return WegErlauben
	}
	// Die Adresse zu Hause eines Servers, der dort den Beweis noch
	// schuldet: weder im Fenster noch im Browser (aussenweg.go).
	if a.liste.HeimGesperrt(u) {
		return WegSperren
	}
	if _, ok := a.liste.Gehoert(u); ok {
		return WegErlauben
	}
	return WegExtern
}

// eingebaut sagt, ob eine Nachricht von der eingebauten Seite kommt. Nur
// sie darf die Serverliste sehen und ändern.
func eingebaut(quelle string) bool {
	u, err := url.Parse(quelle)
	return err == nil && u.Scheme == "http" && strings.EqualFold(u.Host, seitenHost)
}

// LadenFehlgeschlagen: Die Web-App eines Servers liess sich nicht laden.
// Statt der Fehlerseite von Chromium erscheint die Auswahl mit einem Satz
// dazu und „Erneut versuchen".
func (a *App) LadenFehlgeschlagen(adresse, art string) {
	u, err := url.Parse(adresse)
	if err != nil {
		return
	}
	s, ok := a.liste.Gehoert(u)
	if !ok {
		return
	}
	fehlerSeite := func(art string) {
		q := url.Values{"fehler": {art}, "id": {s.ID}}
		a.host.Navigieren(seitenAdresse + "?" + q.Encode())
	}
	// Die Adresse zu Hause antwortet nicht mehr (Rechner unterwegs), es
	// gibt aber eine von aussen: dorthin, statt die Fehlerseite zu zeigen.
	if art == fehlerErreichbar && aussenWeg(s) != "" && gleicherUrsprung(s.Adresse, u) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ziel, aussen, fehler := a.wegWaehlen(ctx, s)
			a.host.Auftrag(func() {
				switch {
				case aussen:
					a.host.Navigieren(ziel + "/")
				case fehler != "":
					fehlerSeite(fehler)
				default:
					fehlerSeite(art)
				}
			})
		}()
		return
	}
	fehlerSeite(art)
}

// ServerWechseln zeigt die Auswahl (Strg+Umschalt+S, Systemmenü oder
// „Server wechseln" in der Web-App).
func (a *App) ServerWechseln() {
	a.host.Navigieren(seitenAdresse + "?wechseln=1")
}

// HelferZeigen öffnet die eingebaute Seite beim Umwandlungs-Helfer
// (Systemmenü „Umwandlungs-Helfer …").
func (a *App) HelferZeigen() {
	a.host.Navigieren(seitenAdresse + "?wechseln=1&helfer=1")
}

// ---------------------------------------------------------------- Brücke

type nachricht struct {
	ID    int             `json:"id"`
	Art   string          `json:"art"`
	Daten json.RawMessage `json:"daten"`
}

type antwort struct {
	ID     int    `json:"id"`
	OK     bool   `json:"ok"`
	Daten  any    `json:"daten,omitempty"`
	Fehler string `json:"fehler,omitempty"`
}

// updateUndExtern: Update-Befehle und „extern" (Herkunft schon geprüft).
func (a *App) updateUndExtern(art, adresse string, antworte func(any, error)) {
	switch art {
	case "extern":
		if w := a.Wohin(adresse); w == WegExtern || (w == WegErlauben && strings.HasPrefix(adresse, "http")) {
			a.host.Auftrag(func() { a.host.Extern(adresse) })
		}
		antworte(nil, nil)
	case "updateStand":
		antworte(a.updateStand(), nil)
	case "updateLaden":
		antworte(nil, nil)
		go a.updateLaden()
	case "updateStarten":
		antworte(nil, nil)
		a.host.Auftrag(a.updateStarten)
	case "updateSpaeter":
		antworte(nil, nil)
		a.updateSpaeter()
	}
}

// Nachricht bearbeitet, was bruecke.js schickt. Läuft im Fenster-Thread;
// was dauert (Netz), läuft nebenher und antwortet über Auftrag.
func (a *App) Nachricht(quelle, roh string) {
	var n nachricht
	if err := json.Unmarshal([]byte(roh), &n); err != nil || n.Art == "" {
		return
	}
	intern := eingebaut(quelle)
	antworte := func(daten any, err error) {
		an := antwort{ID: n.ID, OK: err == nil, Daten: daten}
		if err != nil {
			an.Fehler = fehlerCode(err)
		}
		b, _ := json.Marshal(an)
		js := "window.__lumenAntwort&&window.__lumenAntwort(" + string(b) + ")"
		a.host.Auftrag(func() { a.host.Skript(js) })
	}
	var d struct {
		Adresse string `json:"adresse"`
		ID      string `json:"id"`
		An      bool   `json:"an"`
	}
	_ = json.Unmarshal(n.Daten, &d)

	switch n.Art {
	// Für jede Seite, auch die Web-App eines Servers.
	case "info":
		antworte(map[string]any{"version": version, "plattform": "windows"}, nil)
	case "playerAbspielen", "playerBefehl":
		// Wie die Tonausgabe: nur die Web-App eines gemerkten Servers, und
		// mpv holt nur von genau diesem Server (PlayerAuftrag.Adresse). Die
		// eingebaute Seite steuert nur, was sie selbst mit dlSpielen
		// gestartet hat (der Player vergleicht den Ursprung).
		ursprung, ok := a.serverUrsprung(quelle)
		if intern && n.Art == "playerBefehl" {
			ursprung, ok = seitenUrsprung, true
		}
		if !ok {
			antworte(nil, codeFehler{fehlerNichtErlaub})
			return
		}
		if n.Art == "playerAbspielen" {
			var auftrag PlayerAuftrag
			if err := json.Unmarshal(n.Daten, &auftrag); err != nil {
				antworte(nil, codeFehler{fehlerUnbekannt})
				return
			}
			a.lokaleDatei(quelle, &auftrag)
			err := a.host.PlayerAbspielen(ursprung, auftrag)
			if err != nil {
				log.Printf("Player: %v", err)
			}
			antworte(nil, err)
			return
		}
		var b PlayerBefehl
		if err := json.Unmarshal(n.Daten, &b); err != nil {
			antworte(nil, codeFehler{fehlerUnbekannt})
			return
		}
		antworte(nil, a.host.PlayerBefehl(ursprung, b))
	case "beweisSchluessel":
		// bruecke.js meldet das Token der Web-App — gemerkt wird nur der
		// Schlüssel für den Beweis unter der Adresse von aussen, und nur
		// für die Web-App eines gemerkten Servers (aussenweg.go).
		var b struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(n.Daten, &b)
		a.BeweisMerken(quelle, b.Token)
		antworte(nil, nil)
	case "dlListe", "dlLaden", "dlAnhalten", "dlWeiter", "dlLoeschen", "dlKontoWeg", "dlOrdner":
		a.downloadNachricht(quelle, n.Art, n.Daten, antworte)
	case "serverWechseln":
		antworte(nil, nil)
		a.host.Auftrag(a.ServerWechseln)
	case "extern", "updateStand", "updateLaden", "updateStarten", "updateSpaeter":
		// Nur die eingebaute Seite und die Web-App eines gemerkten Servers
		// (dort steht der Update-Knopf von bruecke.js) — keine andere Seite,
		// die im Fenster landet, soll ein Update anstossen oder Adressen
		// nach draussen öffnen.
		if _, ok := a.serverUrsprung(quelle); !ok && !intern {
			antworte(nil, codeFehler{fehlerNichtErlaub})
			return
		}
		a.updateUndExtern(n.Art, d.Adresse, antworte)
	case "helferStand", "helferSetzen", "helferKoppeln", "helferAbmelden":
		// Nur die eingebaute Seite: Die Web-App eines Servers soll nicht
		// bestimmen, ob und für wen dieser PC rechnet.
		if !intern {
			antworte(nil, codeFehler{fehlerNichtErlaub})
			return
		}
		a.helferNachricht(n.Art, n.Daten, antworte)
	case "tonausgabe":
		// Nur die Web-App eines gemerkten Servers, für ihren eigenen
		// Ursprung — nie die eingebaute Seite, nie eine fremde.
		ursprung, ok := a.serverUrsprung(quelle)
		if !ok {
			antworte(nil, codeFehler{fehlerNichtErlaub})
			return
		}
		an := d.An
		a.host.Auftrag(func() {
			a.host.TonausgabeErlauben(ursprung, an, func(err error) {
				if err != nil {
					log.Printf("Tonausgabe für %s: %v", ursprung, err)
				}
				antworte(nil, err)
			})
		})

	// Nur für die eingebaute Seite.
	default:
		if !intern {
			antworte(nil, codeFehler{fehlerNichtErlaub})
			return
		}
		if a.downloadIntern(n.Art, n.Daten, antworte) || a.einladungIntern(n.Art, n.Daten, antworte) {
			return
		}
		a.intern(n.Art, d.Adresse, d.ID, d.An, antworte)
	}
}

func (a *App) intern(art, adresse, id string, an bool, antworte func(any, error)) {
	switch art {
	case "liste":
		server, aktiv := a.liste.Kopie()
		antworte(map[string]any{"server": server, "aktiv": aktiv, "version": version,
			"updateAutomatisch": a.updateAutomatisch(), "ueberAussen": a.ueberAussen()}, nil)
	case "updateAutomatisch":
		// Nur hier, auf der eingebauten Seite: Die Web-App eines Servers
		// soll nicht bestimmen, was dieser Rechner installiert.
		antworte(map[string]any{"updateAutomatisch": an}, a.updateAutomatischSetzen(an))
	case "pruefen":
		go func() {
			g, err := Pruefen(context.Background(), a.http, adresse)
			antworte(g, err)
		}()
	case "hinzufuegen":
		go func() {
			g, err := Pruefen(context.Background(), a.http, adresse)
			if err != nil {
				antworte(nil, err)
				return
			}
			s, err := a.liste.Merken(Server{Adresse: g.Adresse, Name: g.Name, Version: g.Version,
				AdresseAussen: g.AdresseAussen, WegeAussen: g.WegeAussen, Kennung: g.Kennung})
			if err != nil {
				log.Printf("Serverliste nicht gespeichert: %v", err)
			}
			antworte(s, nil)
			// Die Seite zeigt kurz, was gefunden wurde, und lädt dann
			// selbst (waehlen) — so sieht man den Namen einen Moment.
		}()
	case "waehlen":
		s, ok, err := a.liste.Waehlen(id)
		if err != nil {
			log.Printf("Serverliste nicht gespeichert: %v", err)
		}
		if !ok {
			antworte(nil, codeFehler{fehlerUnbekannt})
			return
		}
		antworte(s, nil)
		if aussenWeg(s) == "" && !a.heimPruefen(s) {
			a.host.Auftrag(func() { a.host.Navigieren(s.Adresse + "/") })
			return
		}
		// Mit einer Adresse von aussen: erst kurz zu Hause, sonst von aussen —
		// und unter http zu Hause erst nach dem Beweis (aussenweg.go).
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ziel := a.zielFuer(ctx, s)
			a.host.Auftrag(func() { a.host.Navigieren(ziel) })
		}()
	case "erreichbar":
		// Die Seite sieht nach „nicht erreichbar" von selbst wieder nach.
		s, ok := a.liste.finde(id)
		if !ok {
			antworte(nil, codeFehler{fehlerUnbekannt})
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			antworte(nil, a.erreichbar(ctx, s))
		}()
	case "entfernen":
		weg, err := a.liste.Entfernen(id)
		if weg {
			a.dl.ServerWeg(id)
		}
		if err != nil {
			log.Printf("Serverliste nicht gespeichert: %v", err)
		}
		server, aktiv := a.liste.Kopie()
		antworte(map[string]any{"server": server, "aktiv": aktiv, "version": version}, nil)
	default:
		antworte(nil, codeFehler{fehlerUnbekannt})
	}
}

// erreichbar: Liesse sich die Web-App dieses Servers jetzt laden?
func (a *App) erreichbar(ctx context.Context, s Server) error {
	if aussenWeg(s) == "" && !a.heimPruefen(s) {
		_, err := hallo(ctx, a.http, s.Adresse)
		return err
	}
	if _, _, fehler := a.wegWaehlen(ctx, s); fehler != "" {
		return codeFehler{fehler}
	}
	return nil
}

// ---------------------------------------------------------------- Update

func (a *App) updatePfad() string { return filepath.Join(a.ordner, "update.json") }

// UpdatePruefen läuft nebenher beim Start. Höchstens einmal am Tag fragt
// es GitHub; dazwischen gilt, was beim letzten Mal herauskam.
func (a *App) UpdatePruefen(ctx context.Context) {
	if a.keinNetz || version == "dev" {
		return
	}
	var d updateDatei
	_ = jsonLesen(a.updatePfad(), &d)
	jetzt := time.Now()
	if d.faellig(jetzt) {
		v, err := a.upd.Neueste(ctx)
		d.Geprueft = jetzt.UTC()
		if err != nil {
			log.Printf("Update-Prüfung: %v", err)
		} else if v.HatInstaller() {
			d.Neueste, d.Seite = v.Version, v.Seite
		} else {
			d.Neueste, d.Seite = "", ""
		}
		if err := jsonSchreiben(a.updatePfad(), d); err != nil {
			log.Printf("Update-Stand nicht gespeichert: %v", err)
		}
	}
	if !Neuer(d.Neueste, version) || jetzt.Before(d.AusgeblendetBis) {
		return
	}
	a.mu.Lock()
	a.stand = UpdateStand{Verfuegbar: true, Version: d.Neueste, Seite: d.Seite, Phase: "angeboten", Automatisch: d.Automatisch}
	a.mu.Unlock()
	a.updateMelden()
	// Automatisch: gleich laden und prüfen. Installiert wird erst beim
	// Beenden (BeimBeenden).
	if d.Automatisch {
		a.updateLaden()
	}
}

// updateAutomatisch: ob Updates automatisch installiert werden (update.json).
func (a *App) updateAutomatisch() bool {
	var d updateDatei
	_ = jsonLesen(a.updatePfad(), &d)
	return d.Automatisch
}

// updateAutomatischSetzen schaltet das automatische Installieren um. Liegt
// schon ein Update bereit (oder wird angeboten), gilt es sofort dafür.
func (a *App) updateAutomatischSetzen(an bool) error {
	var d updateDatei
	_ = jsonLesen(a.updatePfad(), &d)
	d.Automatisch = an
	if err := jsonSchreiben(a.updatePfad(), d); err != nil {
		log.Printf("Update-Einstellung nicht gespeichert: %v", err)
		return err
	}
	a.mu.Lock()
	a.stand.Automatisch = an
	laden := an && a.stand.Verfuegbar && (a.stand.Phase == "angeboten" || a.stand.Phase == "fehler")
	a.mu.Unlock()
	a.updateMelden()
	if laden {
		go a.updateLaden()
	}
	return nil
}

// BeimBeenden läuft, wenn das Fenster zu ist. Liegt ein geprüftes Update
// bereit und ist „automatisch installieren" an, startet hier der
// Installer still (/S). Er wartet, bis Bobcine wirklich zu ist (er sucht
// das Fenster, bobcine.nsi), und ersetzt dann die Dateien. Beim nächsten
// Start läuft die neue Fassung.
func (a *App) BeimBeenden() {
	a.mu.Lock()
	pfad := a.stand.pfad
	ok := a.stand.Automatisch && a.stand.Verfuegbar && a.stand.Phase == "bereit" && pfad != ""
	a.mu.Unlock()
	if !ok {
		return
	}
	if err := a.host.InstallerStill(pfad); err != nil {
		log.Printf("Update still installieren: %v", err)
		return
	}
	log.Printf("Update wird still installiert: %s", filepath.Base(pfad))
}

func (a *App) updateStand() UpdateStand {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stand
}

// updateMelden schickt den Stand an die Seite, die gerade offen ist.
// Seiten, die später laden, fragen selbst (updateStand).
func (a *App) updateMelden() {
	b, _ := json.Marshal(a.updateStand())
	js := "window.lumenDesktop&&window.lumenDesktop._update(" + string(b) + ")"
	a.host.Auftrag(func() { a.host.Skript(js) })
}

func (a *App) updateLaden() {
	a.mu.Lock()
	if !a.stand.Verfuegbar || a.stand.Phase == "laedt" || a.stand.Phase == "bereit" {
		a.mu.Unlock()
		return
	}
	a.stand.Phase, a.stand.Fehler = "laedt", ""
	a.mu.Unlock()
	a.updateMelden()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	pfad, err := func() (string, error) {
		v, err := a.upd.Neueste(ctx)
		if err != nil {
			return "", err
		}
		if !Neuer(v.Version, version) {
			return "", fmt.Errorf("keine neuere Fassung mehr")
		}
		return a.upd.InstallerLaden(ctx, v, filepath.Join(a.lokal, "Updates"))
	}()
	a.mu.Lock()
	if err != nil {
		log.Printf("Update laden: %v", err)
		a.stand.Phase, a.stand.Fehler = "fehler", err.Error()
	} else {
		a.stand.Phase, a.stand.pfad = "bereit", pfad
	}
	a.mu.Unlock()
	a.updateMelden()
}

func (a *App) updateStarten() {
	a.mu.Lock()
	pfad := a.stand.pfad
	ok := a.stand.Phase == "bereit" && pfad != ""
	a.mu.Unlock()
	if !ok {
		return
	}
	if err := a.host.InstallerStarten(pfad); err != nil {
		a.mu.Lock()
		a.stand.Phase, a.stand.Fehler = "fehler", err.Error()
		a.mu.Unlock()
		a.updateMelden()
		return
	}
	// Der Installer ersetzt die laufende Datei — also Platz machen.
	a.host.Schliessen()
}

// updateSpaeter blendet den Hinweis für einen Tag aus.
func (a *App) updateSpaeter() {
	a.mu.Lock()
	a.stand.Verfuegbar = false
	a.mu.Unlock()
	var d updateDatei
	_ = jsonLesen(a.updatePfad(), &d)
	d.AusgeblendetBis = time.Now().Add(24 * time.Hour).UTC()
	if err := jsonSchreiben(a.updatePfad(), d); err != nil {
		log.Printf("Update-Stand nicht gespeichert: %v", err)
	}
}
