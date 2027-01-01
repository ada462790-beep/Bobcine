// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Downloads in Bobcine für Windows: Titel auf diesen Computer laden und
// ohne Server schauen.
//
// Wer macht was:
//
//   - Die Web-App eines gemerkten Servers bestellt über die Brücke
//     (bruecke.js, lumenDesktop.downloads): laden, anhalten, löschen. Sie
//     nennt nur Kennungen — was ein Titel ist und welche Dateien er hat,
//     fragt die App selbst beim Server.
//   - Die App lädt mit der Anmeldung der Web-App (Token im Kopf, nie in
//     einer Adresse, nie auf der Platte), eine Datei nach der anderen, und
//     setzt nach einem Abbruch oder Neustart dort fort, wo sie war.
//   - Die eingebaute Seite zeigt die Downloads, wenn der Server nicht
//     antwortet, und spielt sie mit mpv (downloads_app.go).
//
// Wem was gehört: Jeder Download gehört einem Profil auf einem Server. Wer
// das Profil ist, sagt der Server zum Token (GET /me) — nicht die Seite.
// Andere Profile sehen ihn nicht; ohne Server zeigt die App nur die des
// Profils, das hier zuletzt angemeldet war und es noch ist.
//
// Die Regeln des Servers bleiben: Ob ein Profil herunterladen darf, wie
// viel am Tag, und ob gerade Bildschirmzeit ist, prüft er bei jeder
// Anfrage. Darf ein Profil nicht mehr, oder sieht es einen Titel nicht
// mehr, spielt die App die Datei auch nicht mehr ab. Kinderprofile mit
// Bildschirmzeit schauen Downloads nur, solange der Server antwortet: Ohne
// ihn könnte niemand sagen, ob gerade Schauzeit ist.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Was mit einem Download gerade ist.
const (
	dlWartet       = "wartet"       // an der Reihe, sobald es geht (Grund sagt, worauf)
	dlVorbereitung = "vorbereitung" // der Server wandelt erst um
	dlLaedt        = "laedt"
	dlPause        = "pause" // von Hand angehalten
	dlFertig       = "fertig"
	dlFehler       = "fehler" // geht nicht von selbst weiter
)

// Gründe zu wartet und fehler. Die Web-App übersetzt sie; steht ein Satz
// vom Server da, geht der vor.
const (
	dlGrundServer    = "server_weg"
	dlGrundPlatz     = "kein_platz"
	dlGrundDatei     = "datei_weg"
	dlGrundVerboten  = "nicht_erlaubt"
	dlGrundZuViele   = "zu_viele"
	dlGrundZeit      = "bildschirmzeit"
	dlGrundOrdner    = "ordner"
	dlGrundVorbereit = "vorbereiten"
	dlGrundUnbekannt = "unbekannt"
)

// dlReserve: So viel bleibt auf dem Laufwerk frei — Windows ohne Platz
// ist schlimmer als ein Film weniger.
const dlReserve = 500 << 20

// dlFertigAb: ab diesem Anteil gilt ein Titel als gesehen, wie in den Apps
// (Playback.finishedAt, SessionController.FINISHED_AT).
const dlFertigAb = 0.92

// DlTeil ist eine Datei eines Downloads; ein Film in Teilen hat mehrere.
type DlTeil struct {
	FileID  string `json:"fileId"`
	Datei   string `json:"datei"` // Name im Ordner des Eintrags, bereinigt
	Groesse int64  `json:"groesse"`
	// Stand: Last-Modified der Datei beim Server. Damit setzt die App nur
	// fort, wenn es noch dieselbe Datei ist (If-Range).
	Stand   string `json:"stand,omitempty"`
	Fertig  bool   `json:"fertig,omitempty"`
	DauerMs int64  `json:"dauerMs,omitempty"`
}

// DlEintrag ist ein Titel auf diesem Computer (oder unterwegs dorthin).
type DlEintrag struct {
	ID       string `json:"id"`
	ServerID string `json:"serverId"`
	KontoID  string `json:"kontoId"`

	ItemID   string `json:"itemId"`
	Art      string `json:"art"` // movie | episode
	Titel    string `json:"titel"`
	Jahr     int    `json:"jahr,omitempty"`
	Serie    string `json:"serie,omitempty"`
	SerieID  string `json:"serieId,omitempty"`
	Staffel  int    `json:"staffel,omitempty"`
	Folge    int    `json:"folge,omitempty"`
	FolgeBis int    `json:"folgeBis,omitempty"`
	DauerMs  int64  `json:"dauerMs,omitempty"`
	// Poster beim Server (für die Web-App) und das Bild auf der Platte.
	Poster string `json:"poster,omitempty"`
	Bild   string `json:"bild,omitempty"`

	Ordner string   `json:"ordner"` // vollständiger Pfad; ein neuer Zielordner gilt nur für neue
	Teile  []DlTeil `json:"teile"`

	// Stufe: „original" oder eine kleinere Fassung (720p …), die der Server
	// erst vorbereitet; AuftragID ist sein Auftrag dazu.
	Stufe     string `json:"stufe"`
	Dringend  bool   `json:"dringend,omitempty"`
	AuftragID string `json:"auftragId,omitempty"`
	Prozent   int    `json:"prozent,omitempty"`

	Zustand   string    `json:"zustand"`
	Grund     string    `json:"grund,omitempty"`
	GrundText string    `json:"grundText,omitempty"`
	Angelegt  time.Time `json:"angelegt"`
	// Gesperrt: Der Server zeigt dem Profil diesen Titel nicht mehr.
	Gesperrt bool `json:"gesperrt,omitempty"`

	// Wo man ist. StandOffen: ohne Server geschaut, noch nicht gemeldet.
	// Basis: was der Server zuletzt dazu sagte — hat sich das inzwischen
	// geändert, wurde anderswo weitergeschaut.
	StelleMs     int64 `json:"stelleMs,omitempty"`
	Gesehen      bool  `json:"gesehen,omitempty"`
	StandOffen   bool  `json:"standOffen,omitempty"`
	BasisMs      int64 `json:"basisMs,omitempty"`
	BasisGesehen bool  `json:"basisGesehen,omitempty"`
}

func (e *DlEintrag) groesse() (g int64) {
	for _, t := range e.Teile {
		g += t.Groesse
	}
	return g
}

// DlProfil: das Profil, das an einem Server angemeldet ist — für die
// eingebaute Seite, wenn er nicht antwortet.
type DlProfil struct {
	KontoID string `json:"kontoId"`
	Name    string `json:"name"`
	// Aussen: angemeldet unter der Adresse von aussen (eigene Anmeldung).
	Aussen bool `json:"aussen,omitempty"`
	// Erlaubt: Das Profil darf herunterladen. Bildschirmzeit: Für das
	// Kinderprofil gilt eine — dann nichts ohne Server.
	Erlaubt        bool `json:"erlaubt"`
	Bildschirmzeit bool `json:"bildschirmzeit,omitempty"`
}

type dlKatalog struct {
	// Ordner: vom Menschen gewählt; leer = der übliche.
	Ordner    string              `json:"ordner,omitempty"`
	Eintraege []*DlEintrag        `json:"eintraege"`
	Profile   map[string]DlProfil `json:"profile,omitempty"` // Server-ID →
	// Reste: Dateien, die beim Löschen noch in Gebrauch waren.
	Reste []string `json:"reste,omitempty"`
}

// dlSitzung ist die Anmeldung der Web-App bei einem Server. Nur im
// Arbeitsspeicher.
type dlSitzung struct {
	server, ursprung, token string
	aussen                  bool
	ende                    context.CancelFunc
	vorbei                  <-chan struct{} // zu nach ende()
	// Unter DownloadDienst.mu; gesetzt, sobald der Server das Token bestätigt.
	profil DlProfil
	fertig chan struct{} // zu, wenn bestätigt
	// Wann zuletzt mit dem Server abgeglichen (auffrischen), und ob gerade.
	geprueft time.Time
	prueft   bool
}

type DownloadDienst struct {
	pfad     string // downloads.json
	standard string // üblicher Zielordner
	http     *http.Client
	// gehoert: Gehört dieser Ursprung (noch) zu diesem Server? (Serverliste.Gehoert)
	gehoert func(serverID, ursprung string) bool
	frei    func(ordner string) (uint64, error)
	// melden sagt der offenen Seite, dass sich etwas geändert hat — ohne
	// Inhalt; sie fragt dann selbst, und dabei wird geprüft, wer sie ist.
	melden func()

	mu       sync.Mutex
	kat      dlKatalog
	sitz     map[string]*dlSitzung // Server-ID →
	faellig  map[string]time.Time  // Eintrag → frühestens dann wieder
	versuche map[string]int
	geladen  map[string][]int64 // Eintrag → geladene Bytes je Teil
	tempo    dlTempo
	aktivID  string
	aktivAus context.CancelFunc
	spielt   string // Eintrag, der gerade abgespielt wird

	meldeUhr *time.Timer
	wecken   chan struct{}
	ende     context.Context
	beenden  context.CancelFunc
	einmal   sync.Once
	fertigWG sync.WaitGroup
}

func neuerDownloadDienst(lokal string) *DownloadDienst {
	ctx, cancel := context.WithCancel(context.Background())
	d := &DownloadDienst{
		pfad: filepath.Join(lokal, "downloads.json"), standard: filepath.Join(lokal, "Downloads"),
		http: &http.Client{
			// Nie einer Weiterleitung folgen: Das Token geht nur an den Server.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport: mitVertrauen(&http.Transport{Proxy: http.ProxyFromEnvironment, DisableCompression: true,
				ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 15 * time.Second, IdleConnTimeout: 30 * time.Second}),
		},
		gehoert: func(string, string) bool { return false },
		frei:    freierPlatz,
		melden:  func() {},
		sitz:    map[string]*dlSitzung{}, faellig: map[string]time.Time{}, versuche: map[string]int{}, geladen: map[string][]int64{},
		wecken: make(chan struct{}, 1), ende: ctx, beenden: cancel,
	}
	if err := jsonLesen(d.pfad, &d.kat); err != nil {
		// Unlesbar: beiseitelegen statt überschreiben, damit nichts still
		// verschwindet.
		log.Printf("Downloads: %s unlesbar: %v", filepath.Base(d.pfad), err)
		_ = os.Rename(d.pfad, d.pfad+".kaputt")
		d.kat = dlKatalog{}
	}
	d.kat.Eintraege = slices.DeleteFunc(d.kat.Eintraege, func(e *DlEintrag) bool { return e == nil || e.ID == "" || len(e.Teile) == 0 })
	if d.kat.Profile == nil {
		d.kat.Profile = map[string]DlProfil{}
	}
	for _, e := range d.kat.Eintraege {
		// Beim Beenden mitten im Laden: weiter, sobald man angemeldet ist.
		if e.Zustand == dlLaedt {
			e.Zustand, e.Grund = dlWartet, ""
		}
		d.stellenLesen(e)
	}
	d.resteLoeschen()
	return d
}

// stellenLesen: wie viel von jedem Teil schon auf der Platte liegt.
func (d *DownloadDienst) stellenLesen(e *DlEintrag) {
	st := make([]int64, len(e.Teile))
	for i, t := range e.Teile {
		if t.Fertig {
			st[i] = t.Groesse
		} else if fi, err := os.Stat(filepath.Join(e.Ordner, t.Datei+dlTeilEndung)); err == nil {
			st[i] = fi.Size()
		}
	}
	d.geladen[e.ID] = st
}

const dlTeilEndung = ".teil"

// speichern: unter d.mu.
func (d *DownloadDienst) speichern() {
	if err := jsonSchreiben(d.pfad, &d.kat); err != nil {
		log.Printf("Downloads: Liste nicht gespeichert: %v", err)
	}
}

// Schluss beendet die Arbeit (Fenster zu); Angefangenes bleibt liegen.
func (d *DownloadDienst) Schluss() {
	d.beenden()
	d.fertigWG.Wait()
}

// ---------------------------------------------------------------- Ändern und melden

// geaendert meldet der Seite höchstens zweimal in der Sekunde.
func (d *DownloadDienst) geaendert() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.meldeUhr != nil {
		return
	}
	d.meldeUhr = time.AfterFunc(500*time.Millisecond, func() {
		d.mu.Lock()
		d.meldeUhr = nil
		d.mu.Unlock()
		d.melden()
	})
}

func (d *DownloadDienst) anstossen() {
	d.einmal.Do(func() {
		d.fertigWG.Add(1)
		go func() { defer d.fertigWG.Done(); d.schleife() }()
	})
	select {
	case d.wecken <- struct{}{}:
	default:
	}
}

// finde: unter d.mu.
func (d *DownloadDienst) finde(id string) *DlEintrag {
	for _, e := range d.kat.Eintraege {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// aendern ändert einen Eintrag, speichert und meldet. false: Es gibt ihn
// nicht mehr.
func (d *DownloadDienst) aendern(id string, fn func(e *DlEintrag)) bool {
	d.mu.Lock()
	e := d.finde(id)
	if e != nil {
		fn(e)
		d.speichern()
	}
	d.mu.Unlock()
	d.geaendert()
	return e != nil
}

// ---------------------------------------------------------------- Anmeldung

// SitzungSetzen: Die Web-App unter diesem Ursprung ist mit diesem Token
// angemeldet (leer: abgemeldet). Wer das ist, fragt die App den Server.
func (d *DownloadDienst) SitzungSetzen(serverID, ursprung string, aussen bool, token string) {
	d.mu.Lock()
	alt := d.sitz[serverID]
	if token == "" {
		// Nur, wenn genau hier jemand angemeldet war: Unter der anderen
		// Adresse (zu Hause, von aussen) gilt eine eigene Anmeldung.
		p, da := d.kat.Profile[serverID]
		weg := false
		if alt != nil && alt.aussen == aussen {
			d.sitzungBeenden(serverID)
			weg = true
		}
		if da && p.Aussen == aussen {
			delete(d.kat.Profile, serverID)
			d.speichern()
			weg = true
		}
		d.mu.Unlock()
		if weg {
			d.geaendert()
		}
		return
	}
	if alt != nil && alt.token == token && alt.ursprung == ursprung {
		d.mu.Unlock()
		// War der Server zwischendurch weg, liegt hier vielleicht ein Stand,
		// von dem er noch nichts weiss.
		d.auffrischen(serverID, true)
		return
	}
	if alt != nil {
		d.sitzungBeenden(serverID)
	}
	ctx, cancel := context.WithCancel(d.ende)
	s := &dlSitzung{server: serverID, ursprung: ursprung, token: token, aussen: aussen, ende: cancel, vorbei: ctx.Done(), fertig: make(chan struct{})}
	d.sitz[serverID] = s
	d.mu.Unlock()
	d.fertigWG.Add(1)
	go func() { defer d.fertigWG.Done(); d.anmelden(ctx, s) }()
}

// sitzungBeenden: unter d.mu. Was mit ihr lud, hält an.
func (d *DownloadDienst) sitzungBeenden(serverID string) {
	s := d.sitz[serverID]
	if s == nil {
		return
	}
	s.ende()
	delete(d.sitz, serverID)
	if e := d.finde(d.aktivID); e != nil && e.ServerID == serverID && d.aktivAus != nil {
		d.aktivAus()
	}
}

// anmelden fragt, wem das Token gehört und was das Profil darf — bis der
// Server antwortet. Danach: Stände nachreichen, weiterladen.
func (d *DownloadDienst) anmelden(ctx context.Context, s *dlSitzung) {
	for warte := 3 * time.Second; ; warte = min(warte*2, 2*time.Minute) {
		p, err := d.profilHolen(ctx, s)
		if err == nil {
			d.mu.Lock()
			if d.sitz[s.server] != s {
				d.mu.Unlock()
				return
			}
			s.profil, s.geprueft = p, time.Now()
			close(s.fertig)
			if d.kat.Profile[s.server] != p {
				d.kat.Profile[s.server] = p
				d.speichern()
			}
			d.mu.Unlock()
			d.geaendert()
			d.pruefen(ctx, s)
			d.anstossen()
			return
		}
		var a *dlAbsage
		if errors.As(err, &a) && a.status == http.StatusUnauthorized {
			d.tokenUngueltig(s)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(warte):
		}
	}
}

// Abstände von auffrischen: wenn die Web-App neu geladen hat und ein Stand
// offen ist, solange einer offen ist, und sonst.
var dlAbgleichGeladen, dlAbgleichOffen, dlAbgleich = 3 * time.Second, time.Minute, 10 * time.Minute

// auffrischen gleicht eine laufende Anmeldung noch einmal ab: Bobcine kann
// tagelang offen sein, und inzwischen gilt vielleicht eine Bildschirmzeit
// oder es wurde ohne Server geschaut. Kein eigener Takt — nur, wenn die
// Web-App ohnehin fragt. geladen: Sie hat eben neu geladen, der Server ist
// also (wieder) da — dann nur, wenn ein Stand zu melden ist, aber gleich.
func (d *DownloadDienst) auffrischen(serverID string, geladen bool) {
	d.mu.Lock()
	s := d.sitz[serverID]
	if s == nil || s.prueft || s.geprueft.IsZero() || d.ende.Err() != nil {
		d.mu.Unlock()
		return
	}
	offen := slices.ContainsFunc(d.kat.Eintraege, func(e *DlEintrag) bool {
		return e.StandOffen && e.ServerID == serverID && e.KontoID == s.profil.KontoID
	})
	seit := time.Since(s.geprueft)
	faellig := seit >= dlAbgleich || offen && seit >= dlAbgleichOffen
	if geladen {
		faellig = offen && seit >= dlAbgleichGeladen
	}
	if !faellig {
		d.mu.Unlock()
		return
	}
	s.prueft = true
	d.mu.Unlock()
	d.fertigWG.Add(1)
	go func() {
		defer d.fertigWG.Done()
		ctx, cancel := context.WithTimeout(d.ende, time.Minute)
		defer cancel()
		p, err := d.profilHolen(ctx, s)
		var a *dlAbsage
		if errors.As(err, &a) && a.status == http.StatusUnauthorized {
			d.tokenUngueltig(s)
			return
		}
		d.mu.Lock()
		s.prueft, s.geprueft = false, time.Now()
		if err != nil || d.sitz[serverID] != s {
			d.mu.Unlock()
			return
		}
		s.profil = p
		if d.kat.Profile[serverID] != p {
			d.kat.Profile[serverID] = p
			d.speichern()
		}
		d.mu.Unlock()
		d.pruefen(ctx, s)
		d.geaendert()
	}()
}

// tokenUngueltig: anderswo abgemeldet, PIN geändert, Konto gelöscht. Ohne
// neue Anmeldung zeigt die App die Downloads nicht mehr.
func (d *DownloadDienst) tokenUngueltig(s *dlSitzung) {
	d.mu.Lock()
	if d.sitz[s.server] == s {
		d.sitzungBeenden(s.server)
		if p, da := d.kat.Profile[s.server]; da && p.Aussen == s.aussen {
			delete(d.kat.Profile, s.server)
			d.speichern()
		}
	}
	d.mu.Unlock()
	d.geaendert()
}

func (d *DownloadDienst) profilHolen(ctx context.Context, s *dlSitzung) (DlProfil, error) {
	var me struct {
		Account struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"account"`
		Limits struct {
			AllowDownload bool `json:"allowDownload"`
		} `json:"limits"`
	}
	if err := d.rufen(ctx, s, "GET", "/api/v1/me", nil, &me); err != nil {
		return DlProfil{}, err
	}
	if me.Account.ID == "" {
		return DlProfil{}, errors.New("ohne Konto")
	}
	var bz struct {
		Aktiv  bool `json:"aktiv"`
		Budget int  `json:"budgetMinuten"`
	}
	if err := d.rufen(ctx, s, "GET", "/api/v1/me/bildschirmzeit", nil, &bz); err != nil {
		// Ältere Server kennen den Weg nicht (404) — dann gibt es auch keine.
		var a *dlAbsage
		if !errors.As(err, &a) || a.status != http.StatusNotFound {
			return DlProfil{}, err
		}
	}
	return DlProfil{KontoID: me.Account.ID, Name: kuerzen(me.Account.Name, 80), Aussen: s.aussen,
		Erlaubt: me.Limits.AllowDownload && !(bz.Aktiv && bz.Budget > 0), Bildschirmzeit: bz.Aktiv}, nil
}

var fehlerDlSitzung = codeFehler{"nicht_angemeldet"}

// sitzung: die bestätigte Anmeldung zu diesem Token — wartet kurz, wenn
// der Server das Token gerade erst prüft.
func (d *DownloadDienst) sitzung(ctx context.Context, serverID, token string) (*dlSitzung, DlProfil, error) {
	d.mu.Lock()
	s := d.sitz[serverID]
	d.mu.Unlock()
	if s == nil || token == "" || s.token != token {
		return nil, DlProfil{}, fehlerDlSitzung
	}
	select {
	case <-s.fertig:
	case <-s.vorbei: // Token ungültig oder inzwischen ein anderes
		return nil, DlProfil{}, fehlerDlSitzung
	case <-ctx.Done():
		return nil, DlProfil{}, codeFehler{fehlerErreichbar}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sitz[serverID] != s {
		return nil, DlProfil{}, fehlerDlSitzung
	}
	return s, s.profil, nil
}

// ---------------------------------------------------------------- Anfragen

// dlAbsage: Der Server hat geantwortet, aber nein gesagt.
type dlAbsage struct {
	status int
	code   string
	text   string
}

func (a *dlAbsage) Error() string { return fmt.Sprintf("Server sagt %d %s", a.status, a.code) }

func absageLesen(res *http.Response) *dlAbsage {
	var f struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 16<<10)).Decode(&f)
	return &dlAbsage{status: res.StatusCode, code: f.Code, text: kuerzen(f.Error, 300)}
}

// anfrage baut eine Anfrage an den Server der Sitzung — nur, solange sein
// Ursprung noch zu ihm gehört (Beweis zu Hause, aussenweg.go).
func (d *DownloadDienst) anfrage(ctx context.Context, s *dlSitzung, methode, pfad string, rumpf any) (*http.Request, error) {
	if !d.gehoert(s.server, s.ursprung) {
		return nil, codeFehler{fehlerNichtErlaub}
	}
	if !tokenMuster.MatchString(s.token) || !strings.HasPrefix(pfad, "/api/v1/") {
		return nil, fehlerPfad
	}
	var r io.Reader
	if rumpf != nil {
		b, err := json.Marshal(rumpf)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, s.ursprung+pfad, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("User-Agent", "BobcineDesktop/"+version)
	if rumpf != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (d *DownloadDienst) rufen(ctx context.Context, s *dlSitzung, methode, pfad string, rumpf, ziel any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := d.anfrage(ctx, s, methode, pfad, rumpf)
	if err != nil {
		return err
	}
	res, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return absageLesen(res)
	}
	if ziel == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(ziel)
}

// kennungMuster: Kennungen, wie Bobcine sie vergibt — sie kommen in Pfade.
var kennungMuster = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type dlServerTitel struct {
	Item struct {
		ID           string `json:"id"`
		Kind         string `json:"kind"`
		Title        string `json:"title"`
		Year         int    `json:"year"`
		SeriesID     string `json:"seriesId"`
		SeriesTitle  string `json:"seriesTitle"`
		SeriesPoster string `json:"seriesPoster"`
		SeasonNo     int    `json:"seasonNo"`
		EpisodeNo    int    `json:"episodeNo"`
		EpisodeNoEnd int    `json:"episodeNoEnd"`
		RuntimeMs    int64  `json:"runtimeMs"`
		ResumeMs     int64  `json:"resumeMs"`
		Finished     bool   `json:"finished"`
		Poster       string `json:"poster"`
	} `json:"item"`
	Files []dlServerDatei `json:"files"`
}

type dlServerDatei struct {
	ID         string `json:"id"`
	SizeBytes  int64  `json:"sizeBytes"`
	PartNo     int    `json:"partNo"`
	DurationMs int64  `json:"durationMs"`
	Missing    bool   `json:"missing"`
}

type dlServerInfo struct {
	Erlaubt     bool `json:"erlaubt"`
	Vorbereiten bool `json:"vorbereiten"`
	Dateien     []struct {
		FileID    string `json:"fileId"`
		Dateiname string `json:"dateiname"`
		Groesse   int64  `json:"groesse"`
	} `json:"dateien"`
}

// ---------------------------------------------------------------- Bestellen

type DlBestellung struct {
	ItemIDs  []string `json:"itemIds"`
	FileID   string   `json:"fileId"` // nur bei einem einzelnen Titel: diese Fassung
	Stufe    string   `json:"stufe"`
	Dringend bool     `json:"dringend"`
}

// DlErgebnis: was aus einer Bestellung wurde.
type DlErgebnis struct {
	Neu     int    `json:"neu"`
	Schon   int    `json:"schon"`
	Fehlt   int    `json:"fehlt"`           // Titel ohne Datei
	Code    string `json:"code,omitempty"`  // warum es nicht weiterging
	Meldung string `json:"text,omitempty"`  // … mit dem Satz des Servers
	Braucht int64  `json:"braucht"`         // Bytes der neuen
	Frei    int64  `json:"frei,omitempty"`  // Bytes auf dem Laufwerk
	Platz   bool   `json:"platz,omitempty"` // reicht für alle offenen
}

var stufeMuster = regexp.MustCompile(`^(original|[0-9]{3,4}p)$`)

// Bestellen nimmt Titel in die Warteschlange. Was ein Titel ist und welche
// Dateien er hat, sagt der Server — nicht die Seite.
func (d *DownloadDienst) Bestellen(ctx context.Context, serverID, token string, b DlBestellung) (DlErgebnis, error) {
	var erg DlErgebnis
	s, p, err := d.sitzung(ctx, serverID, token)
	if err != nil {
		return erg, err
	}
	if b.Stufe == "" {
		b.Stufe = "original"
	}
	if len(b.ItemIDs) == 0 || len(b.ItemIDs) > 500 || !stufeMuster.MatchString(b.Stufe) || (b.FileID != "" && !kennungMuster.MatchString(b.FileID)) {
		return erg, codeFehler{fehlerUnbekannt}
	}
	for _, id := range b.ItemIDs {
		if !kennungMuster.MatchString(id) {
			return erg, codeFehler{fehlerUnbekannt}
		}
		if d.schonDa(serverID, p.KontoID, id) {
			erg.Schon++
			continue
		}
		e, err := d.eintragBauen(ctx, s, p, id, b)
		if err != nil {
			var a *dlAbsage
			switch {
			case errors.As(err, &a) && a.status == http.StatusNotFound, errors.Is(err, fehlerDlOhneDatei):
				erg.Fehlt++
				continue
			case errors.As(err, &a) && (a.status >= 500 || a.status == http.StatusTooManyRequests):
				erg.Code, erg.Meldung = dlGrundServer, a.text // gerade gestört, nicht verboten
			case errors.As(err, &a):
				erg.Code, erg.Meldung = dlGrundVerboten, a.text
			case errors.Is(err, fehlerDlVerboten):
				erg.Code = dlGrundVerboten
			default:
				erg.Code = dlGrundServer
			}
			break
		}
		if d.eintragen(e) {
			erg.Neu++
			erg.Braucht += e.groesse()
			d.geaendert()
		} else {
			erg.Schon++
		}
	}
	if frei, err := d.frei(d.zielOrdner()); err == nil {
		erg.Frei = int64(min(frei, 1<<62))
		erg.Platz = erg.Frei-d.offeneBytes() >= dlReserve
	}
	d.anstossen()
	return erg, nil
}

var (
	fehlerDlOhneDatei = errors.New("ohne Datei")
	fehlerDlVerboten  = errors.New("nicht erlaubt")
)

func (d *DownloadDienst) schonDa(serverID, kontoID, itemID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.kat.Eintraege, func(e *DlEintrag) bool {
		return e.ServerID == serverID && e.KontoID == kontoID && e.ItemID == itemID
	})
}

func (d *DownloadDienst) eintragen(e *DlEintrag) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, x := range d.kat.Eintraege {
		if x.ServerID == e.ServerID && x.KontoID == e.KontoID && x.ItemID == e.ItemID {
			return false
		}
	}
	d.kat.Eintraege = append(d.kat.Eintraege, e)
	d.geladen[e.ID] = make([]int64, len(e.Teile))
	d.speichern()
	return true
}

func (d *DownloadDienst) eintragBauen(ctx context.Context, s *dlSitzung, p DlProfil, itemID string, b DlBestellung) (*DlEintrag, error) {
	var t dlServerTitel
	if err := d.rufen(ctx, s, "GET", "/api/v1/items/"+itemID, nil, &t); err != nil {
		return nil, err
	}
	if t.Item.Kind != "movie" && t.Item.Kind != "episode" {
		return nil, fehlerDlOhneDatei
	}
	var info dlServerInfo
	if err := d.rufen(ctx, s, "GET", "/api/v1/items/"+itemID+"/download/info", nil, &info); err != nil {
		return nil, err
	}
	if !info.Erlaubt {
		return nil, fehlerDlVerboten
	}
	namen := map[string]string{}
	for _, f := range info.Dateien {
		namen[f.FileID] = f.Dateiname
	}
	e := &DlEintrag{ID: neueKennung(), ServerID: s.server, KontoID: p.KontoID, ItemID: itemID, Art: t.Item.Kind,
		Titel: kuerzen(t.Item.Title, 300), Jahr: t.Item.Year, Serie: kuerzen(t.Item.SeriesTitle, 300), SerieID: kuerzen(t.Item.SeriesID, 64),
		Staffel: t.Item.SeasonNo, Folge: t.Item.EpisodeNo, FolgeBis: t.Item.EpisodeNoEnd, DauerMs: t.Item.RuntimeMs,
		Poster: posterPfad(t.Item.Poster, t.Item.SeriesPoster),
		Ordner: d.ordnerFuer(s.server, p.KontoID), Stufe: b.Stufe, Dringend: b.Dringend,
		Zustand: dlWartet, Angelegt: time.Now().UTC(),
		StelleMs: t.Item.ResumeMs, Gesehen: t.Item.Finished, BasisMs: t.Item.ResumeMs, BasisGesehen: t.Item.Finished}
	// Welche Datei, und gehören weitere Teile dazu? Wie startPlayer in der
	// Web-App: Teil 1 ist die gewählte Datei, die folgenden nach Nummer.
	erste := -1
	for i, f := range t.Files {
		if !f.Missing && namen[f.ID] != "" && kennungMuster.MatchString(f.ID) && (b.FileID == "" || f.ID == b.FileID) {
			erste = i
			break
		}
	}
	if erste < 0 {
		return nil, fehlerDlOhneDatei
	}
	dazu := func(i int) {
		f := t.Files[i]
		e.Teile = append(e.Teile, DlTeil{FileID: f.ID, Groesse: f.SizeBytes, DauerMs: f.DurationMs})
	}
	dazu(erste)
	if t.Files[erste].PartNo <= 1 {
		for nr := 2; ; nr++ {
			i := slices.IndexFunc(t.Files, func(f dlServerDatei) bool {
				return !f.Missing && f.PartNo == nr && namen[f.ID] != "" && kennungMuster.MatchString(f.ID)
			})
			if i < 0 {
				break
			}
			dazu(i)
		}
	}
	// Eine kleinere Fassung rechnet der Server je Datei. Von einem Film in
	// Teilen käme so nur der erste — dann lieber alle Teile, wie sie sind.
	if len(e.Teile) > 1 {
		b.Stufe, e.Stufe = "original", "original"
	}
	if b.Stufe != "original" && !info.Vorbereiten {
		return nil, fehlerDlVerboten
	}
	for i := range e.Teile {
		name := namen[e.Teile[i].FileID]
		if b.Stufe != "original" {
			name = strings.TrimSuffix(name, filepath.Ext(name)) + " (" + b.Stufe + ").mkv"
		}
		zusatz := e.ID[:8]
		if len(e.Teile) > 1 {
			zusatz += "-" + strconv.Itoa(i+1)
		}
		e.Teile[i].Datei = sichererName(name, zusatz)
	}
	if b.Stufe != "original" {
		e.Teile[0].Groesse = 0 // sagt der Server, wenn sie fertig ist
	}
	return e, nil
}

// posterPfad: der Bilderweg beim Server, ohne Schlüssel — sonst leer.
func posterPfad(kandidaten ...string) string {
	for _, k := range kandidaten {
		weg, _, _ := strings.Cut(k, "?")
		if len(k) <= 300 && bildMuster.MatchString(weg) && !strings.Contains(k, "key=") {
			return k
		}
	}
	return ""
}

// ---------------------------------------------------------------- Namen und Ordner

// Gerätenamen, die Windows nicht als Datei nimmt — auch nicht mit Endung.
var reservierteNamen = regexp.MustCompile(`(?i)^(con|prn|aux|nul|clock\$|conin\$|conout\$|com[0-9¹²³]|lpt[0-9¹²³])$`)

// Endungen, unter denen Bobcine Filme ablegt. Alles andere — vor allem
// etwas, das Windows ausführte — bekommt .mkv; mpv sieht in die Datei.
var filmEndungen = map[string]bool{".mkv": true, ".mp4": true, ".m4v": true, ".webm": true, ".avi": true, ".ts": true, ".m2ts": true,
	".mts": true, ".wmv": true, ".asf": true, ".mpg": true, ".mpeg": true, ".vob": true, ".mov": true, ".flv": true, ".ogv": true,
	".ogm": true, ".divx": true, ".3gp": true}

// sichererName macht aus dem Dateinamen des Servers einen, der unter
// Windows genau eine Datei im Zielordner meint: ohne Pfad, ohne Laufwerk
// und Datenstrom (:), ohne Steuer- und Richtungszeichen, nicht zu lang,
// kein Gerätename. zusatz macht ihn eindeutig.
func sichererName(name, zusatz string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if !utf8.ValidString(name) {
		name = strings.ToValidUTF8(name, "_")
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			return -1
		case strings.ContainsRune(`<>:"/\|?*`, r):
			return '_'
		}
		return r
	}, name)
	endung := strings.ToLower(filepath.Ext(name))
	stamm := strings.TrimSuffix(name, filepath.Ext(name))
	if !filmEndungen[endung] {
		stamm, endung = name, ".mkv"
	}
	stamm = strings.Trim(kuerzen(stamm, 100), ". ")
	vorn, _, _ := strings.Cut(stamm, ".")
	if reservierteNamen.MatchString(strings.TrimSpace(vorn)) {
		stamm = "_" + stamm
	}
	if stamm == "" {
		stamm = "Film"
	}
	return stamm + " [" + zusatz + "]" + endung
}

// vorhandenerOrdner: der Ordner selbst oder der nächste darüber, den es
// schon gibt — der Zielordner entsteht erst beim ersten Download.
func vorhandenerOrdner(o string) string {
	for {
		if fi, err := os.Stat(o); err == nil && fi.IsDir() {
			return o
		}
		oben := filepath.Dir(o)
		if oben == o {
			return o
		}
		o = oben
	}
}

func (d *DownloadDienst) zielOrdner() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.kat.Ordner != "" {
		return d.kat.Ordner
	}
	return d.standard
}

// ordnerFuer: je Server und Profil ein eigener Ordner. Der Name des
// Profils steht nicht darin, nur eine Prüfsumme.
func (d *DownloadDienst) ordnerFuer(serverID, kontoID string) string {
	h := sha256.Sum256([]byte(serverID + "\x00" + kontoID))
	return filepath.Join(d.zielOrdner(), sichererOrdner(serverID), hex.EncodeToString(h[:6]))
}

func sichererOrdner(id string) string {
	if kennungMuster.MatchString(id) {
		return id
	}
	h := sha256.Sum256([]byte(id))
	return hex.EncodeToString(h[:8])
}

// OrdnerSetzen: neuer Zielordner für neue Downloads (leer: der übliche).
// Bobcine legt darin einen eigenen an und prüft, ob es schreiben darf.
func (d *DownloadDienst) OrdnerSetzen(ordner string) error {
	if ordner != "" {
		if !filepath.IsAbs(ordner) {
			return codeFehler{dlGrundOrdner}
		}
		ordner = filepath.Join(ordner, "Bobcine-Downloads")
		if filepath.Base(filepath.Dir(ordner)) == "Bobcine-Downloads" {
			ordner = filepath.Dir(ordner) // den eigenen Ordner selbst gewählt
		}
		if err := os.MkdirAll(ordner, 0o700); err != nil {
			log.Printf("Downloads: Ordner: %v", err)
			return codeFehler{dlGrundOrdner}
		}
		probe, err := os.CreateTemp(ordner, "probe-*")
		if err != nil {
			log.Printf("Downloads: Ordner: %v", err)
			return codeFehler{dlGrundOrdner}
		}
		probe.Close()
		os.Remove(probe.Name())
		if ordner == d.standard {
			ordner = ""
		}
	}
	d.mu.Lock()
	d.kat.Ordner = ordner
	d.speichern()
	d.mu.Unlock()
	d.geaendert()
	return nil
}

// ---------------------------------------------------------------- Laden

// schleife lädt eins nach dem anderen.
func (d *DownloadDienst) schleife() {
	for {
		id, s, warte := d.naechster(time.Now())
		if id == "" {
			uhr := time.NewTimer(warte)
			select {
			case <-d.ende.Done():
				uhr.Stop()
				return
			case <-d.wecken:
			case <-uhr.C:
			}
			uhr.Stop()
			continue
		}
		d.bearbeiten(id, s)
		if d.ende.Err() != nil {
			return
		}
	}
}

// naechster: der älteste Eintrag, der dran ist und dessen Profil gerade
// angemeldet ist. Sonst, wie lange es bis zum nächsten Blick dauert.
func (d *DownloadDienst) naechster(jetzt time.Time) (string, *dlSitzung, time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	warte := time.Hour
	for _, e := range d.kat.Eintraege {
		if e.Zustand != dlWartet && e.Zustand != dlVorbereitung {
			continue
		}
		s := d.sitz[e.ServerID]
		if s == nil || s.profil.KontoID != e.KontoID {
			continue
		}
		if f := d.faellig[e.ID]; jetzt.Before(f) {
			warte = min(warte, f.Sub(jetzt))
			continue
		}
		return e.ID, s, 0
	}
	return "", nil, warte
}

// dlPanne: warum ein Download gerade nicht weitergeht. spaeter > 0: von
// selbst noch einmal; sonst wartet er auf einen Menschen.
type dlPanne struct {
	grund, text string
	spaeter     time.Duration
	err         error
}

func (p *dlPanne) Error() string { return p.grund + ": " + fmt.Sprint(p.err) }

// alsPanne ordnet einen Fehler ein.
func alsPanne(err error) *dlPanne {
	var p *dlPanne
	if errors.As(err, &p) {
		return p
	}
	var a *dlAbsage
	if errors.As(err, &a) {
		p = &dlPanne{text: a.text, err: err}
		switch {
		case a.code == "zu_viele_downloads":
			p.grund, p.spaeter = dlGrundZuViele, time.Hour
		case a.code == "bildschirmzeit" && a.status != http.StatusForbidden:
			p.grund, p.spaeter = dlGrundZeit, 15*time.Minute
		case a.code == "bildschirmzeit":
			p.grund = dlGrundZeit
		case a.status == http.StatusForbidden:
			p.grund = dlGrundVerboten
		case a.status == http.StatusNotFound, a.status == http.StatusGone:
			p.grund = dlGrundDatei
		case a.status == http.StatusTooManyRequests, a.status >= 500, a.status == http.StatusRequestTimeout:
			p.grund, p.spaeter = dlGrundServer, -1
		default:
			p.grund = dlGrundUnbekannt
		}
		return p
	}
	if plattVoll(err) {
		return &dlPanne{grund: dlGrundPlatz, err: err}
	}
	var pf *os.PathError
	var lf *os.LinkError
	if errors.As(err, &pf) || errors.As(err, &lf) {
		return &dlPanne{grund: dlGrundOrdner, err: err}
	}
	// Netz weg, Server aus, Adresse gehört gerade nicht zu ihm.
	return &dlPanne{grund: dlGrundServer, spaeter: -1, err: err}
}

func (d *DownloadDienst) bearbeiten(id string, s *dlSitzung) {
	ctx, cancel := context.WithCancel(d.ende)
	defer cancel()
	d.mu.Lock()
	e := d.finde(id)
	if e == nil || (e.Zustand != dlWartet && e.Zustand != dlVorbereitung) || d.sitz[s.server] != s {
		d.mu.Unlock()
		return
	}
	d.aktivID, d.aktivAus = id, cancel
	d.mu.Unlock()

	err := d.holen(ctx, s, id)

	d.mu.Lock()
	d.aktivID, d.aktivAus = "", nil
	d.tempo = dlTempo{}
	e = d.finde(id)
	if e == nil {
		d.mu.Unlock()
		return
	}
	switch {
	case err == nil && e.Zustand == dlVorbereitung:
		d.faellig[id] = time.Now().Add(dlNachfrage)
	case err == nil && slices.ContainsFunc(e.Teile, func(t DlTeil) bool { return !t.Fertig }):
		// Genau dazwischen angehalten: „Pause" steht schon da, geladen ist
		// noch nichts.
	case err == nil:
		e.Zustand, e.Grund, e.GrundText = dlFertig, "", ""
		delete(d.versuche, id)
		log.Printf("Downloads: %s fertig (%d MB)", id, e.groesse()>>20)
	case ctx.Err() != nil:
		// Angehalten, gelöscht, abgemeldet oder beendet. Pause steht schon da.
		if e.Zustand == dlLaedt {
			e.Zustand, e.Grund, e.GrundText = dlWartet, "", ""
		}
	default:
		p := alsPanne(err)
		log.Printf("Downloads: %s: %v", id, err)
		var a *dlAbsage
		if errors.As(err, &a) && a.status == http.StatusUnauthorized {
			e.Zustand, e.Grund, e.GrundText = dlWartet, "", ""
			d.mu.Unlock()
			d.tokenUngueltig(s)
			return
		}
		e.Grund, e.GrundText = p.grund, p.text
		if p.spaeter == 0 {
			e.Zustand = dlFehler
		} else {
			if e.Zustand != dlVorbereitung {
				e.Zustand = dlWartet
			}
			warte := p.spaeter
			if warte < 0 {
				d.versuche[id]++
				warte = min(5*time.Second<<min(d.versuche[id]-1, 6), 5*time.Minute)
			}
			d.faellig[id] = time.Now().Add(warte)
		}
	}
	d.speichern()
	d.mu.Unlock()
	d.geaendert()
}

// dlNachfrage: so oft fragt die App, ob der Server mit dem Umwandeln
// fertig ist.
var dlNachfrage = 20 * time.Second

// holen bringt einen Eintrag weiter. nil und Zustand vorbereitung: Der
// Server ist noch nicht so weit; nil sonst: fertig.
func (d *DownloadDienst) holen(ctx context.Context, s *dlSitzung, id string) error {
	d.mu.Lock()
	e := d.finde(id)
	if e == nil {
		d.mu.Unlock()
		return context.Canceled
	}
	kopie := *e
	kopie.Teile = slices.Clone(e.Teile)
	d.mu.Unlock()

	pfad := func(t DlTeil) string { return "/api/v1/stream/" + t.FileID + "/download" }
	if kopie.Stufe != "original" && !kopie.Teile[0].Fertig {
		adresse, err := d.vorbereiten(ctx, s, &kopie)
		var a *dlAbsage
		switch {
		case errors.As(err, &a) && a.code == "stufe_unbekannt":
			// Die Datei ist schon so klein, dass es diese Stufe nicht gibt
			// (bei einer ganzen Staffel sind nicht alle Folgen gleich).
			d.aendern(id, func(e *DlEintrag) { e.Stufe, e.AuftragID = "original", "" })
			kopie.Stufe, kopie.AuftragID = "original", ""
		case err != nil || adresse == "":
			return err
		default:
			pfad = func(DlTeil) string { return adresse }
		}
	}
	if !d.aendern(id, func(e *DlEintrag) {
		if ctx.Err() == nil { // nicht inzwischen angehalten
			e.Zustand, e.Grund, e.GrundText = dlLaedt, "", ""
		}
	}) || ctx.Err() != nil {
		return context.Canceled
	}
	if err := os.MkdirAll(kopie.Ordner, 0o700); err != nil {
		return err
	}
	if kopie.Bild == "" {
		if b := d.bildHolen(ctx, s, &kopie); b != "" {
			d.aendern(id, func(e *DlEintrag) { e.Bild = b })
		}
	}
	for i, t := range kopie.Teile {
		if t.Fertig {
			continue
		}
		if err := d.teilHolen(ctx, s, id, i, kopie.Ordner, t, pfad(t)); err != nil {
			return err
		}
	}
	if kopie.AuftragID != "" {
		// Der Server räumt die abgeholte Datei selbst weg; das hier nur, damit
		// sie nicht bis dahin liegen bleibt.
		_ = d.rufen(ctx, s, "DELETE", "/api/v1/downloads/"+kopie.AuftragID, nil, nil)
	}
	return nil
}

// vorbereiten: Der Server rechnet eine kleinere Fassung. Zurück kommt der
// Pfad, sobald sie da ist, sonst "".
func (d *DownloadDienst) vorbereiten(ctx context.Context, s *dlSitzung, e *DlEintrag) (string, error) {
	type auftrag struct {
		ID      string `json:"id"`
		Zustand string `json:"zustand"`
		Prozent int    `json:"prozent"`
		Groesse int64  `json:"groesse"`
		Fehler  string `json:"fehler"`
		Adresse string `json:"adresse"`
	}
	var a auftrag
	var err error
	if e.AuftragID != "" {
		err = d.rufen(ctx, s, "GET", "/api/v1/downloads/"+e.AuftragID, nil, &a)
		var ab *dlAbsage
		if errors.As(err, &ab) && ab.status == http.StatusNotFound {
			// Der Server hat ihn vergessen (Neustart, abgelaufen): neu bestellen.
			e.AuftragID = ""
		} else if err != nil {
			return "", err
		}
	}
	if e.AuftragID == "" {
		a = auftrag{}
		err = d.rufen(ctx, s, "POST", "/api/v1/downloads", map[string]any{"fileId": e.Teile[0].FileID, "stufe": e.Stufe,
			"dringend": e.Dringend, "codecs": []string{"h264", "hevc"}, "container": "mkv"}, &a)
		if err != nil {
			return "", err
		}
		if !kennungMuster.MatchString(a.ID) {
			return "", &dlPanne{grund: dlGrundVorbereit, err: errors.New("Auftrag ohne Kennung")}
		}
		e.AuftragID = a.ID
	}
	switch a.Zustand {
	case "fertig":
		weg, _, _ := strings.Cut(a.Adresse, "?")
		if a.Adresse != weg || !pfadMuster.MatchString(weg) || !strings.HasPrefix(weg, "/api/v1/stream/"+e.Teile[0].FileID+"/") {
			return "", &dlPanne{grund: dlGrundVorbereit, err: errors.New("unbrauchbare Adresse")}
		}
		d.aendern(e.ID, func(x *DlEintrag) { x.AuftragID, x.Prozent, x.Teile[0].Groesse = e.AuftragID, 100, a.Groesse })
		return weg, nil
	case "fehler":
		d.aendern(e.ID, func(x *DlEintrag) { x.AuftragID, x.Prozent = "", 0 })
		grund := dlGrundVorbereit
		if a.Fehler == "datei_fehlt" {
			grund = dlGrundDatei
		}
		return "", &dlPanne{grund: grund, err: errors.New(a.Fehler)}
	}
	d.aendern(e.ID, func(x *DlEintrag) {
		x.AuftragID, x.Prozent, x.Zustand, x.Grund, x.GrundText = e.AuftragID, a.Prozent, dlVorbereitung, "", ""
	})
	return "", nil
}

var bereichMuster = regexp.MustCompile(`^bytes (?:([0-9]+)-([0-9]+)|\*)/([0-9]+)$`)

// teilHolen lädt eine Datei zu Ende: neben dem Ziel (.teil), ab dort, wo
// der letzte Versuch aufhörte — sofern es beim Server noch dieselbe ist.
func (d *DownloadDienst) teilHolen(ctx context.Context, s *dlSitzung, id string, nr int, ordner string, t DlTeil, pfad string) error {
	ziel := filepath.Join(ordner, t.Datei)
	halb := ziel + dlTeilEndung
	f, err := os.OpenFile(halb, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	ab, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if t.Stand == "" {
		ab = 0 // unbekannt, wovon die Hälfte stammt
	}
	if err := d.platzPruefen(ordner, t.Groesse-ab); err != nil {
		return err
	}
	// Liest der Server eine Minute lang nichts nach, ist die Verbindung tot.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stille := time.AfterFunc(dlStille, func() { cancel(errDlStille) })
	defer stille.Stop()

	req, err := d.anfrage(ctx, s, "GET", pfad, nil)
	if err != nil {
		return err
	}
	if ab > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", ab))
		req.Header.Set("If-Range", t.Stand)
	}
	res, err := d.http.Do(req)
	if err != nil {
		return dlUrsache(ctx, err)
	}
	defer res.Body.Close()
	gesamt := int64(-1)
	switch res.StatusCode {
	case http.StatusOK:
		ab, gesamt = 0, res.ContentLength
	case http.StatusPartialContent:
		m := bereichMuster.FindStringSubmatch(res.Header.Get("Content-Range"))
		if m == nil || m[1] != strconv.FormatInt(ab, 10) {
			return d.vonVorn(id, nr, f)
		}
		gesamt, _ = strconv.ParseInt(m[3], 10, 64)
	case http.StatusRequestedRangeNotSatisfiable:
		m := bereichMuster.FindStringSubmatch(res.Header.Get("Content-Range"))
		if m == nil || m[3] != strconv.FormatInt(ab, 10) {
			return d.vonVorn(id, nr, f)
		}
		gesamt = ab // alles schon da, nur noch umbenennen
	default:
		return absageLesen(res)
	}
	if gesamt <= 0 {
		return &dlPanne{grund: dlGrundServer, spaeter: -1, err: errors.New("Länge unbekannt")}
	}
	if err := f.Truncate(ab); err != nil {
		return err
	}
	if _, err := f.Seek(ab, io.SeekStart); err != nil {
		return err
	}
	stand := res.Header.Get("Last-Modified")
	if _, err := http.ParseTime(stand); err != nil {
		stand = "" // ohne verlässlichen Stand fängt ein neuer Versuch vorn an
	}
	if res.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		if !d.aendern(id, func(e *DlEintrag) { e.Teile[nr].Groesse, e.Teile[nr].Stand = gesamt, stand }) {
			return context.Canceled
		}
		// Jetzt ist die Grösse sicher: noch einmal nachsehen.
		if err := d.platzPruefen(ordner, gesamt-ab); err != nil {
			return err
		}
		if ab, err = d.abschreiben(ctx, id, nr, f, res.Body, ab, gesamt, stille); err != nil {
			return dlUrsache(ctx, err)
		}
	}
	if ab != gesamt {
		return &dlPanne{grund: dlGrundServer, spaeter: -1, err: fmt.Errorf("nur %d von %d Bytes", ab, gesamt)}
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(halb, ziel); err != nil {
		return err
	}
	if !d.aendern(id, func(e *DlEintrag) { e.Teile[nr].Fertig = true }) {
		os.Remove(ziel) // inzwischen gelöscht
		return context.Canceled
	}
	return nil
}

var (
	dlStille    = time.Minute
	errDlStille = errors.New("eine Minute lang kam nichts")
)

// dlUrsache: Brach die Stille-Uhr ab, ist das eine Panne (später noch
// einmal), kein Anhalten von Hand.
func dlUrsache(ctx context.Context, err error) error {
	if errors.Is(context.Cause(ctx), errDlStille) {
		return &dlPanne{grund: dlGrundServer, spaeter: -1, err: errDlStille}
	}
	return err
}

// vonVorn: Die halbe Datei passt nicht zu dem, was der Server hat.
func (d *DownloadDienst) vonVorn(id string, nr int, f *os.File) error {
	_ = f.Truncate(0)
	d.aendern(id, func(e *DlEintrag) { e.Teile[nr].Stand = "" })
	return &dlPanne{grund: dlGrundServer, spaeter: time.Second, err: errors.New("andere Datei beim Server, beginne vorn")}
}

func (d *DownloadDienst) platzPruefen(ordner string, braucht int64) error {
	frei, err := d.frei(ordner)
	if err != nil {
		return nil // unbekannt: Der Schreibfehler sagt es
	}
	if braucht > 0 && frei < uint64(braucht)+dlReserve {
		return &dlPanne{grund: dlGrundPlatz, err: fmt.Errorf("frei %d MB, nötig %d MB", frei>>20, braucht>>20)}
	}
	return nil
}

func (d *DownloadDienst) abschreiben(ctx context.Context, id string, nr int, f *os.File, r io.Reader, ab, gesamt int64, stille *time.Timer) (int64, error) {
	puffer := make([]byte, 512<<10)
	for ab < gesamt {
		n, err := r.Read(puffer[:min(int64(len(puffer)), gesamt-ab)])
		if n > 0 {
			stille.Reset(dlStille)
			if _, werr := f.Write(puffer[:n]); werr != nil {
				return ab, werr
			}
			ab += int64(n)
			d.mu.Lock()
			if st := d.geladen[id]; nr < len(st) {
				st[nr] = ab
			}
			d.tempo.dazu(int64(n), time.Now())
			d.mu.Unlock()
			d.geaendert()
		}
		if ctx.Err() != nil {
			return ab, ctx.Err()
		}
		if err == io.EOF {
			return ab, nil
		}
		if err != nil {
			return ab, err
		}
	}
	return ab, nil
}

// dlTempo: Bytes je Sekunde, gemittelt über die letzten Sekunden.
type dlTempo struct {
	seit  time.Time
	bytes int64
	wert  int64
}

func (t *dlTempo) dazu(n int64, jetzt time.Time) {
	if t.seit.IsZero() {
		t.seit = jetzt
	}
	t.bytes += n
	if v := jetzt.Sub(t.seit); v >= 2*time.Second {
		neu := int64(float64(t.bytes) / v.Seconds())
		if t.wert > 0 {
			neu = (t.wert + neu) / 2
		}
		*t = dlTempo{seit: jetzt, wert: neu}
	}
}

// bildHolen: das Poster für die Zeit ohne Server. Fehlt es, fehlt es.
func (d *DownloadDienst) bildHolen(ctx context.Context, s *dlSitzung, e *DlEintrag) string {
	if e.Poster == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	weg, _, _ := strings.Cut(e.Poster, "?")
	req, err := d.anfrage(ctx, s, "GET", weg+"?w=342", nil)
	if err != nil {
		return ""
	}
	res, err := d.http.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	if err != nil || res.StatusCode != http.StatusOK || len(b) > 4<<20 || bildTyp(b) == "" {
		return ""
	}
	name := "bild [" + e.ID[:8] + "].img"
	if os.WriteFile(filepath.Join(e.Ordner, name), b, 0o600) != nil {
		return ""
	}
	return name
}

// bildTyp: nur Bilder, die ein Browser gefahrlos zeigt (kein SVG).
func bildTyp(b []byte) string {
	switch t := http.DetectContentType(b); t {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return t
	}
	return ""
}

// ---------------------------------------------------------------- Anhalten, weiter, löschen

// eigene: die Einträge dieses Profils mit diesen Kennungen — unter d.mu.
func (d *DownloadDienst) eigene(serverID, kontoID string, ids []string) []*DlEintrag {
	var out []*DlEintrag
	for _, e := range d.kat.Eintraege {
		if e.ServerID == serverID && e.KontoID == kontoID && slices.Contains(ids, e.ID) {
			out = append(out, e)
		}
	}
	return out
}

func (d *DownloadDienst) Anhalten(serverID, kontoID string, ids []string) {
	d.mu.Lock()
	for _, e := range d.eigene(serverID, kontoID, ids) {
		if e.Zustand == dlFertig {
			continue
		}
		e.Zustand, e.Grund, e.GrundText = dlPause, "", ""
		if e.ID == d.aktivID && d.aktivAus != nil {
			d.aktivAus()
		}
	}
	d.speichern()
	d.mu.Unlock()
	d.geaendert()
}

func (d *DownloadDienst) Weiter(serverID, kontoID string, ids []string) {
	d.mu.Lock()
	for _, e := range d.eigene(serverID, kontoID, ids) {
		if e.Zustand != dlPause && e.Zustand != dlFehler && e.Zustand != dlWartet {
			continue
		}
		e.Zustand, e.Grund, e.GrundText = dlWartet, "", ""
		delete(d.faellig, e.ID)
		delete(d.versuche, e.ID)
	}
	d.speichern()
	d.mu.Unlock()
	d.geaendert()
	d.anstossen()
}

// Loeschen entfernt Einträge samt Dateien. Was der Server dafür noch
// vorbereitet, bricht er ab.
func (d *DownloadDienst) Loeschen(serverID, kontoID string, ids []string) {
	d.mu.Lock()
	weg := d.eigene(serverID, kontoID, ids)
	d.entfernen(weg)
	s := d.sitz[serverID]
	d.mu.Unlock()
	d.geaendert()
	if s == nil {
		return
	}
	for _, e := range weg {
		if e.AuftragID != "" {
			d.fertigWG.Add(1)
			go func() {
				defer d.fertigWG.Done()
				_ = d.rufen(d.ende, s, "DELETE", "/api/v1/downloads/"+e.AuftragID, nil, nil)
			}()
		}
	}
}

// entfernen: unter d.mu.
func (d *DownloadDienst) entfernen(weg []*DlEintrag) {
	if len(weg) == 0 {
		return
	}
	ordner := map[string]bool{}
	for _, e := range weg {
		if e.ID == d.aktivID && d.aktivAus != nil {
			d.aktivAus()
		}
		for _, t := range e.Teile {
			d.dateiWeg(filepath.Join(e.Ordner, t.Datei))
			d.dateiWeg(filepath.Join(e.Ordner, t.Datei+dlTeilEndung))
		}
		if e.Bild != "" {
			d.dateiWeg(filepath.Join(e.Ordner, e.Bild))
		}
		ordner[e.Ordner] = true
		delete(d.geladen, e.ID)
		delete(d.faellig, e.ID)
		delete(d.versuche, e.ID)
	}
	d.kat.Eintraege = slices.DeleteFunc(d.kat.Eintraege, func(e *DlEintrag) bool { return slices.Contains(weg, e) })
	d.speichern()
	// Leere Ordner nehmen (Remove lässt volle stehen): Profil, Server.
	for o := range ordner {
		if os.Remove(o) == nil {
			os.Remove(filepath.Dir(o))
		}
	}
}

// dateiWeg: unter d.mu. Windows löscht nicht, was noch offen ist (mpv,
// der laufende Download) — dann später.
func (d *DownloadDienst) dateiWeg(pfad string) {
	if err := os.Remove(pfad); err != nil && !os.IsNotExist(err) {
		if !slices.Contains(d.kat.Reste, pfad) {
			d.kat.Reste = append(d.kat.Reste, pfad)
		}
		time.AfterFunc(3*time.Second, func() {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.resteLoeschen()
		})
	}
}

// resteLoeschen: unter d.mu (oder beim Start).
func (d *DownloadDienst) resteLoeschen() {
	if len(d.kat.Reste) == 0 {
		return
	}
	vorher := len(d.kat.Reste)
	d.kat.Reste = slices.DeleteFunc(d.kat.Reste, func(p string) bool {
		err := os.Remove(p)
		if err == nil {
			if o := filepath.Dir(p); os.Remove(o) == nil {
				os.Remove(filepath.Dir(o))
			}
		}
		return err == nil || os.IsNotExist(err)
	})
	if len(d.kat.Reste) != vorher {
		d.speichern()
	}
}

// KontoWeg: Das Profil hat sein Konto gelöscht — seine Downloads gehen mit.
func (d *DownloadDienst) KontoWeg(serverID, kontoID string) {
	d.mu.Lock()
	var weg []*DlEintrag
	for _, e := range d.kat.Eintraege {
		if e.ServerID == serverID && e.KontoID == kontoID {
			weg = append(weg, e)
		}
	}
	d.entfernen(weg)
	d.mu.Unlock()
	d.geaendert()
}

// ServerWeg: Der Server ist aus der Liste entfernt — mit ihm alles, was
// von ihm hier liegt, auch das der anderen Profile. Sonst bliebe es für
// immer unsichtbar auf der Platte.
func (d *DownloadDienst) ServerWeg(serverID string) {
	d.mu.Lock()
	d.sitzungBeenden(serverID)
	var weg []*DlEintrag
	for _, e := range d.kat.Eintraege {
		if e.ServerID == serverID {
			weg = append(weg, e)
		}
	}
	d.entfernen(weg)
	delete(d.kat.Profile, serverID)
	d.speichern()
	d.mu.Unlock()
	d.geaendert()
}

// NetzWechsel: Was gerade lädt, hört auf und versucht es gleich wieder —
// der Weg zum Server kann ein anderer sein (aussenweg.go).
func (d *DownloadDienst) NetzWechsel() {
	d.mu.Lock()
	if d.aktivAus != nil {
		d.faellig[d.aktivID] = time.Now().Add(5 * time.Second)
		d.aktivAus()
	}
	d.mu.Unlock()
}

// ---------------------------------------------------------------- Zeigen

// DlAnsicht: ein Download, wie ihn eine Seite sieht — ohne Pfade.
type DlAnsicht struct {
	ID        string    `json:"id"`
	ItemID    string    `json:"itemId"`
	FileIDs   []string  `json:"fileIds"`
	Art       string    `json:"art"`
	Titel     string    `json:"titel"`
	Jahr      int       `json:"jahr,omitempty"`
	Serie     string    `json:"serie,omitempty"`
	SerieID   string    `json:"serieId,omitempty"`
	Staffel   int       `json:"staffel,omitempty"`
	Folge     int       `json:"folge,omitempty"`
	FolgeBis  int       `json:"folgeBis,omitempty"`
	DauerMs   int64     `json:"dauerMs,omitempty"`
	Poster    string    `json:"poster,omitempty"`
	MitBild   bool      `json:"mitBild,omitempty"`
	Stufe     string    `json:"stufe"`
	Groesse   int64     `json:"groesse"`
	Geladen   int64     `json:"geladen"`
	Tempo     int64     `json:"tempo,omitempty"`
	Zustand   string    `json:"zustand"`
	Grund     string    `json:"grund,omitempty"`
	GrundText string    `json:"grundText,omitempty"`
	Prozent   int       `json:"prozent,omitempty"`
	Gesperrt  bool      `json:"gesperrt,omitempty"`
	StelleMs  int64     `json:"stelleMs,omitempty"`
	Gesehen   bool      `json:"gesehen,omitempty"`
	Angelegt  time.Time `json:"angelegt"`
}

type DlListe struct {
	Eintraege []DlAnsicht `json:"eintraege"`
	Erlaubt   bool        `json:"erlaubt"`
	// Nur ohne Server von Belang: Kinderprofil mit Bildschirmzeit.
	Bildschirmzeit bool   `json:"bildschirmzeit,omitempty"`
	Name           string `json:"name,omitempty"`
	Frei           int64  `json:"frei"`
	Belegt         int64  `json:"belegt"`
}

// Liste: die Downloads eines Profils.
func (d *DownloadDienst) Liste(serverID string, p DlProfil) DlListe {
	out := DlListe{Eintraege: []DlAnsicht{}, Erlaubt: p.Erlaubt, Bildschirmzeit: p.Bildschirmzeit, Name: p.Name}
	if frei, err := d.frei(d.zielOrdner()); err == nil {
		out.Frei = int64(min(frei, 1<<62))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, e := range d.kat.Eintraege {
		if e.ServerID != serverID || e.KontoID != p.KontoID || p.KontoID == "" {
			continue
		}
		a := DlAnsicht{ID: e.ID, ItemID: e.ItemID, Art: e.Art, Titel: e.Titel, Jahr: e.Jahr, Serie: e.Serie, SerieID: e.SerieID,
			Staffel: e.Staffel, Folge: e.Folge, FolgeBis: e.FolgeBis, DauerMs: e.DauerMs, Poster: e.Poster, MitBild: e.Bild != "",
			Stufe: e.Stufe, Groesse: e.groesse(), Zustand: e.Zustand, Grund: e.Grund, GrundText: e.GrundText, Prozent: e.Prozent,
			Gesperrt: e.Gesperrt, StelleMs: e.StelleMs, Gesehen: e.Gesehen, Angelegt: e.Angelegt}
		for i, t := range e.Teile {
			a.FileIDs = append(a.FileIDs, t.FileID)
			if st := d.geladen[e.ID]; i < len(st) {
				a.Geladen += st[i]
			}
		}
		if e.ID == d.aktivID {
			a.Tempo = d.tempo.wert
		}
		if e.Zustand == dlFertig && !dateienDa(e) {
			a.Zustand, a.Grund = dlFehler, dlGrundDatei
		}
		out.Belegt += a.Geladen
		out.Eintraege = append(out.Eintraege, a)
	}
	return out
}

// dateienDa: Liegt alles noch da? (Von Hand gelöscht, Laufwerk ab.)
func dateienDa(e *DlEintrag) bool {
	for _, t := range e.Teile {
		if fi, err := os.Stat(filepath.Join(e.Ordner, t.Datei)); err != nil || !fi.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// offeneBytes: was die angefangenen und wartenden Downloads noch brauchen.
func (d *DownloadDienst) offeneBytes() (n int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, e := range d.kat.Eintraege {
		if e.Zustand == dlFertig {
			continue
		}
		n += e.groesse()
		for _, g := range d.geladen[e.ID] {
			n -= g
		}
	}
	return max(n, 0)
}

// Profil: wer an diesem Server zuletzt angemeldet war und es noch ist.
func (d *DownloadDienst) Profil(serverID string) (DlProfil, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p, ok := d.kat.Profile[serverID]
	return p, ok
}

// Belegt: je Server, wie viele Titel (aller Profile) hier liegen und wie
// viel Platz sie brauchen — ohne zu sagen, welche.
func (d *DownloadDienst) Belegt(serverID string) (anzahl int, bytes int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, e := range d.kat.Eintraege {
		if e.ServerID == serverID {
			anzahl++
			for _, g := range d.geladen[e.ID] {
				bytes += g
			}
		}
	}
	return anzahl, bytes
}

// Bild: das gespeicherte Poster eines Downloads — nur des Profils, das
// gerade angemeldet ist.
func (d *DownloadDienst) Bild(id string) ([]byte, string) {
	d.mu.Lock()
	e := d.finde(id)
	pfad := ""
	if e != nil && e.Bild != "" && d.kat.Profile[e.ServerID].KontoID == e.KontoID {
		pfad = filepath.Join(e.Ordner, e.Bild)
	}
	d.mu.Unlock()
	if pfad == "" {
		return nil, ""
	}
	b, err := os.ReadFile(pfad)
	if err != nil {
		return nil, ""
	}
	return b, bildTyp(b)
}

// ---------------------------------------------------------------- Abspielen und Stand

// Datei: der Pfad eines fertigen Teils für die Web-App dieses Profils —
// oder "", dann spielt mpv wie sonst vom Server. Ob das Profil gerade
// schauen darf, fragt der Player den Server trotzdem (vorpruefen).
func (d *DownloadDienst) Datei(serverID, token, eintragID, fileID string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.sitz[serverID]
	e := d.finde(eintragID)
	if s == nil || token == "" || s.token != token || e == nil || e.ServerID != serverID || s.profil.KontoID == "" ||
		e.KontoID != s.profil.KontoID || e.Gesperrt {
		return ""
	}
	for _, t := range e.Teile {
		if t.FileID == fileID && t.Fertig {
			p := filepath.Join(e.Ordner, t.Datei)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// OhneServerErlaubt: Darf dieser Download auch laufen, wenn der Server
// gerade nicht antwortet? Bei einer Bildschirmzeit nie — nur er zählt sie.
func (d *DownloadDienst) OhneServerErlaubt(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	e := d.finde(id)
	if e == nil {
		return false
	}
	p, ok := d.kat.Profile[e.ServerID]
	return ok && p.KontoID == e.KontoID && p.Erlaubt && !p.Bildschirmzeit && !e.Gesperrt
}

// Offline: ein fertiger Download zum Abspielen ohne Server, mit den Pfaden
// seiner Teile — oder warum nicht.
func (d *DownloadDienst) Offline(serverID, id string) (DlEintrag, []string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p, ok := d.kat.Profile[serverID]
	e := d.finde(id)
	if !ok || e == nil || e.ServerID != serverID || e.KontoID != p.KontoID {
		return DlEintrag{}, nil, codeFehler{fehlerNichtErlaub}
	}
	switch {
	case p.Bildschirmzeit:
		return DlEintrag{}, nil, codeFehler{dlGrundZeit}
	case !p.Erlaubt || e.Gesperrt:
		return DlEintrag{}, nil, codeFehler{fehlerNichtErlaub}
	case e.Zustand != dlFertig || !dateienDa(e):
		return DlEintrag{}, nil, codeFehler{dlGrundDatei}
	}
	pfade := make([]string, len(e.Teile))
	for i, t := range e.Teile {
		pfade[i] = filepath.Join(e.Ordner, t.Datei)
	}
	return *e, pfade, nil
}

// Stand merkt, wo man in einem Download ist. Ob der Server davon schon
// weiss, zeigt erst der nächste Abgleich (pruefen): Mit Server meldet die
// Web-App den Stand, aber er kann auch mitten im Film ausgehen.
func (d *DownloadDienst) Stand(id string, posMs, dauerMs int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e := d.finde(id)
	if e == nil || posMs < 0 || dauerMs <= 0 {
		return
	}
	posMs = min(posMs, dauerMs)
	e.StelleMs, e.Gesehen = posMs, float64(posMs)/float64(dauerMs) >= dlFertigAb
	if e.DauerMs <= 0 {
		e.DauerMs = dauerMs
	}
	e.StandOffen = true
	d.speichern()
}

// WiedergabeVorbei: Ein Download ist fertig geschaut oder geschlossen. Gleich
// abgleichen, solange der Server da ist: Die Web-App hat den Stand schon
// gemeldet. Bliebe er hier bis zum nächsten Mal offen, käme er nach „Verlauf
// löschen" von diesem Computer wieder zurück.
func (d *DownloadDienst) WiedergabeVorbei(id string) {
	d.mu.Lock()
	e := d.finde(id)
	server := ""
	if e != nil {
		server = e.ServerID
	}
	d.mu.Unlock()
	if server != "" {
		time.AfterFunc(dlAbgleichGeladen, func() { d.auffrischen(server, true) })
	}
}

// pruefen gleicht nach dem Anmelden jeden Download des Profils mit dem
// Server ab: Darf es den Titel noch sehen? Wo ist man? Und was ohne Server
// geschaut wurde, geht an dieselben Wege wie von jeder App (progress,
// finished) — ausser anderswo wurde inzwischen weitergeschaut.
func (d *DownloadDienst) pruefen(ctx context.Context, s *dlSitzung) {
	d.mu.Lock()
	var ids []string
	for _, e := range d.kat.Eintraege {
		if e.ServerID == s.server && e.KontoID == s.profil.KontoID {
			ids = append(ids, e.ID)
		}
	}
	d.mu.Unlock()
	for _, id := range ids {
		d.mu.Lock()
		e := d.finde(id)
		if e == nil {
			d.mu.Unlock()
			continue
		}
		item := e.ItemID
		d.mu.Unlock()
		var t dlServerTitel
		err := d.rufen(ctx, s, "GET", "/api/v1/items/"+item, nil, &t)
		var a *dlAbsage
		if errors.As(err, &a) && a.status == http.StatusNotFound {
			d.aendern(id, func(e *DlEintrag) { e.Gesperrt = true })
			continue
		}
		if err != nil {
			return // Server wieder weg: beim nächsten Anmelden
		}
		if err := d.nachreichen(ctx, s, id, &t); err != nil {
			return
		}
	}
}

func (d *DownloadDienst) nachreichen(ctx context.Context, s *dlSitzung, id string, t *dlServerTitel) error {
	d.mu.Lock()
	e := d.finde(id)
	if e == nil {
		d.mu.Unlock()
		return nil
	}
	e.Gesperrt = false
	pos, dauer, gesehen := e.StelleMs, e.DauerMs, e.Gesehen
	unveraendert := t.Item.ResumeMs == e.BasisMs && t.Item.Finished == e.BasisGesehen
	senden := e.StandOffen && dauer > 0 && (unveraendert || (!t.Item.Finished && pos > t.Item.ResumeMs))
	if !senden {
		// Nichts zu melden, oder anderswo ist man weiter: Der Server gilt.
		e.StandOffen = false
		e.StelleMs, e.Gesehen, e.BasisMs, e.BasisGesehen = t.Item.ResumeMs, t.Item.Finished, t.Item.ResumeMs, t.Item.Finished
		d.speichern()
		d.mu.Unlock()
		d.geaendert()
		return nil
	}
	item := e.ItemID
	d.mu.Unlock()
	if err := d.rufen(ctx, s, "POST", "/api/v1/items/"+item+"/progress", map[string]int64{"positionMs": pos, "durationMs": dauer}, nil); err != nil {
		return err
	}
	if gesehen {
		if err := d.rufen(ctx, s, "POST", "/api/v1/items/"+item+"/finished", nil, nil); err != nil {
			return err
		}
	}
	d.aendern(id, func(e *DlEintrag) {
		if e.StelleMs == pos { // seither nicht weitergeschaut
			e.StandOffen = false
		}
		e.BasisMs, e.BasisGesehen = pos, gesehen
	})
	return nil
}

// ursprungVon: Schema und Host einer Adresse, klein geschrieben.
func ursprungVon(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}
