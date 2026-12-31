// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// dlServer: ein kleiner Bobcine-Server — Anmeldung, Titel, Download mit
// Bereichsanfragen, Stand, Vorbereiten.
type dlServer struct {
	*httptest.Server
	t  *testing.T
	mu sync.Mutex

	konten  map[string]string // Token → Konto
	erlaubt map[string]bool
	bz      map[string]string // Konto → Antwort auf bildschirmzeit
	titel   map[string]map[string]any
	dateien map[string][]byte
	stand   time.Time
	absage  func(w http.ResponseWriter, r *http.Request) bool // vor dem Download
	drossel int                                               // Bytes, nach denen die Verbindung abreisst (0 = nie)

	bereiche  []string
	mitToken  int
	inAdresse int
	staende   []string
	gesehen   []string
	auftrag   int // wie oft nach dem Auftrag gefragt wurde
}

func neuerDlServer(t *testing.T) *dlServer {
	s := &dlServer{t: t, konten: map[string]string{"token-alex": "alex", "token-mia1": "mia"}, erlaubt: map[string]bool{"alex": true, "mia": true},
		bz: map[string]string{}, titel: map[string]map[string]any{}, dateien: map[string][]byte{}, stand: time.Now().Add(-time.Hour).Truncate(time.Second)}
	s.Server = httptest.NewServer(http.HandlerFunc(s.antworten))
	t.Cleanup(s.Close)
	return s
}

func (s *dlServer) film(id string, groesse int, name string) {
	b := bytes.Repeat([]byte(id+"-0123456789abcdef"), groesse/(len(id)+17)+1)[:groesse]
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dateien["datei-"+id] = b
	s.titel[id] = map[string]any{"name": name, "item": map[string]any{"id": id, "kind": "movie", "title": "Film " + id, "year": 2020, "runtimeMs": 100000},
		"files": []map[string]any{{"id": "datei-" + id, "sizeBytes": groesse, "partNo": 1, "durationMs": 100000}}}
}

func (s *dlServer) antworten(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	konto := s.konten[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	if konto != "" {
		s.mitToken++
	}
	if strings.Contains(r.URL.RawQuery, "token") {
		s.inAdresse++
	}
	s.mu.Unlock()
	schreiben := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if konto == "" {
		schreiben(401, map[string]string{"error": "nicht angemeldet"})
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/api/v1")
	teile := strings.Split(strings.Trim(p, "/"), "/")
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case p == "/me":
		schreiben(200, map[string]any{"account": map[string]string{"id": konto, "name": "Name " + konto}, "limits": map[string]bool{"allowDownload": s.erlaubt[konto]}})
	case p == "/me/bildschirmzeit":
		if a := s.bz[konto]; a != "" {
			fmt.Fprint(w, a)
			return
		}
		schreiben(200, map[string]bool{"aktiv": false})
	case teile[0] == "items" && len(teile) == 2:
		t := s.titel[teile[1]]
		if t == nil {
			schreiben(404, map[string]string{"error": "nicht gefunden"})
			return
		}
		schreiben(200, t)
	case teile[0] == "items" && strings.HasSuffix(p, "/download/info"):
		t := s.titel[teile[1]]
		dateien := []map[string]any{}
		if s.erlaubt[konto] {
			for _, f := range t["files"].([]map[string]any) {
				dateien = append(dateien, map[string]any{"fileId": f["id"], "dateiname": t["name"], "groesse": f["sizeBytes"]})
			}
		}
		schreiben(200, map[string]any{"erlaubt": s.erlaubt[konto], "vorbereiten": true, "dateien": dateien})
	case teile[0] == "items" && teile[2] == "progress":
		var b map[string]int64
		_ = json.NewDecoder(r.Body).Decode(&b)
		s.staende = append(s.staende, fmt.Sprintf("%s:%s:%d/%d", konto, teile[1], b["positionMs"], b["durationMs"]))
		w.WriteHeader(204)
	case teile[0] == "items" && teile[2] == "finished":
		s.gesehen = append(s.gesehen, konto+":"+teile[1])
		w.WriteHeader(204)
	case p == "/downloads" && r.Method == "POST":
		schreiben(200, map[string]any{"id": "auftrag1", "zustand": "wartet"})
	case p == "/downloads/auftrag1" && r.Method == "GET":
		s.auftrag++
		if s.auftrag < 2 {
			schreiben(200, map[string]any{"id": "auftrag1", "zustand": "laeuft", "prozent": 40})
			return
		}
		schreiben(200, map[string]any{"id": "auftrag1", "zustand": "fertig", "groesse": len(s.dateien["klein"]), "adresse": "/api/v1/stream/datei-a/vorbereitet/auftrag1"})
	case p == "/downloads/auftrag1":
		w.WriteHeader(204)
	case teile[0] == "stream" && (teile[2] == "download" || teile[2] == "vorbereitet"):
		if s.absage != nil && s.absage(w, r) {
			return
		}
		s.bereiche = append(s.bereiche, r.Header.Get("Range"))
		daten := s.dateien[teile[1]]
		if teile[2] == "vorbereitet" {
			daten = s.dateien["klein"]
		}
		if s.drossel > 0 {
			w = &abreissend{ResponseWriter: w, rest: s.drossel}
			s.drossel = 0
		}
		http.ServeContent(w, r, "", s.stand, bytes.NewReader(daten))
	default:
		schreiben(404, map[string]string{"error": "nicht gefunden"})
	}
}

// abreissend bricht nach einer Zahl von Bytes die Verbindung ab.
type abreissend struct {
	http.ResponseWriter
	rest int
}

func (a *abreissend) Write(b []byte) (int, error) {
	if len(b) > a.rest {
		_, _ = a.ResponseWriter.Write(b[:a.rest])
		if f, ok := a.ResponseWriter.(http.Flusher); ok {
			f.Flush()
		}
		panic(http.ErrAbortHandler)
	}
	a.rest -= len(b)
	return a.ResponseWriter.Write(b)
}

type dlUmgebung struct {
	t     *testing.T
	srv   *dlServer
	app   *App
	host  *attrappe
	id    string // Server-ID
	lokal string
}

func neueDlUmgebung(t *testing.T) *dlUmgebung {
	t.Helper()
	u := &dlUmgebung{t: t, srv: neuerDlServer(t), lokal: t.TempDir()}
	alt := dlNachfrage
	dlNachfrage = 30 * time.Millisecond
	t.Cleanup(func() { dlNachfrage = alt })
	u.starten(t.TempDir())
	return u
}

func (u *dlUmgebung) starten(einstellungen string) {
	u.t.Helper()
	u.host = &attrappe{}
	app, err := NeueApp(u.host, einstellungen, u.lokal)
	if err != nil {
		u.t.Fatal(err)
	}
	u.app = app
	app.dl.frei = func(string) (uint64, error) { return 1 << 40, nil }
	s, _ := app.liste.Merken(Server{Adresse: u.srv.URL, Name: "NAS"})
	u.id = s.ID
	u.t.Cleanup(app.dl.Schluss)
}

// neustart: Bobcine schliessen und wieder öffnen (gleiche Ordner).
func (u *dlUmgebung) neustart() {
	u.t.Helper()
	u.app.dl.Schluss()
	id := u.id
	liste := u.app.liste
	u.host = &attrappe{}
	app, err := NeueApp(u.host, u.app.ordner, u.lokal)
	if err != nil {
		u.t.Fatal(err)
	}
	app.liste = liste
	app.dl.frei = func(string) (uint64, error) { return 1 << 40, nil }
	u.app, u.id = app, id
	u.t.Cleanup(app.dl.Schluss)
}

// frage schickt eine Nachricht wie bruecke.js und wartet auf die Antwort.
func (u *dlUmgebung) frage(quelle, art string, daten map[string]any) antwort {
	u.t.Helper()
	b, _ := json.Marshal(map[string]any{"id": 77, "art": art, "daten": daten})
	u.host.mu.Lock()
	vorher := len(u.host.skripte)
	u.host.mu.Unlock()
	u.app.Nachricht(quelle, string(b))
	for range 600 {
		u.host.mu.Lock()
		neu := slices.Clone(u.host.skripte[vorher:])
		u.host.mu.Unlock()
		for _, s := range neu {
			if _, roh, ok := strings.Cut(s, "window.__lumenAntwort("); ok {
				var a antwort
				if err := json.Unmarshal([]byte(strings.TrimSuffix(roh, ")")), &a); err != nil {
					u.t.Fatal(err)
				}
				return a
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	u.t.Fatalf("keine Antwort auf %s", art)
	return antwort{}
}

func (u *dlUmgebung) web(token, art string, daten map[string]any) antwort {
	u.t.Helper()
	d := map[string]any{"token": token}
	for k, v := range daten {
		d[k] = v
	}
	return u.frage(u.srv.URL+"/#/downloads", art, d)
}

func listeAus(t *testing.T, a antwort) DlListe {
	t.Helper()
	if !a.OK {
		t.Fatalf("Antwort: %+v", a)
	}
	b, _ := json.Marshal(a.Daten)
	var l DlListe
	if err := json.Unmarshal(b, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func (u *dlUmgebung) wartenAuf(token, zustand, grund string) DlAnsicht {
	u.t.Helper()
	var l DlListe
	for range 800 {
		l = listeAus(u.t, u.web(token, "dlListe", nil))
		if len(l.Eintraege) > 0 && l.Eintraege[0].Zustand == zustand && l.Eintraege[0].Grund == grund {
			return l.Eintraege[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	u.t.Fatalf("Zustand %s/%s kam nicht: %+v", zustand, grund, l.Eintraege)
	return DlAnsicht{}
}

func filmDateien(t *testing.T, ordner string) (fertig, halb []string) {
	t.Helper()
	_ = filepath.WalkDir(ordner, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			switch {
			case strings.HasSuffix(p, dlTeilEndung):
				halb = append(halb, p)
			case strings.HasSuffix(p, ".img"):
			default:
				fertig = append(fertig, p)
			}
		}
		return nil
	})
	return
}

// Der ganze Weg: bestellen, laden, da — und das Token steht nirgends auf
// der Platte und in keiner Adresse.
func TestDownloadGanzerWeg(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 3<<20, `..\..\Windows\System32\CON.mkv`)
	erg := u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	if !erg.OK || erg.Daten.(map[string]any)["neu"] != float64(1) {
		t.Fatalf("bestellt: %+v", erg)
	}
	e := u.wartenAuf("token-alex", dlFertig, "")
	if e.Geladen != 3<<20 || e.Groesse != 3<<20 || e.Titel != "Film a" {
		t.Errorf("Eintrag: %+v", e)
	}
	fertig, halb := filmDateien(t, filepath.Join(u.lokal, "Downloads"))
	if len(fertig) != 1 || len(halb) != 0 {
		t.Fatalf("Dateien: %v %v", fertig, halb)
	}
	if n := filepath.Base(fertig[0]); !strings.HasPrefix(n, "_CON [") || !strings.HasSuffix(n, "].mkv") {
		t.Errorf("Name: %s", n)
	}
	if b, _ := os.ReadFile(fertig[0]); !bytes.Equal(b, u.srv.dateien["datei-a"]) {
		t.Error("die Datei ist nicht die des Servers")
	}
	// Noch einmal bestellt: schon da.
	if erg := u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}}); erg.Daten.(map[string]any)["schon"] != float64(1) {
		t.Errorf("zweite Bestellung: %+v", erg)
	}
	u.app.dl.Schluss()
	for _, o := range []string{u.lokal, u.app.ordner} {
		_ = filepath.WalkDir(o, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if b, _ := os.ReadFile(p); bytes.Contains(b, []byte("token-alex")) {
					t.Errorf("Token in %s", p)
				}
			}
			return nil
		})
	}
	if u.srv.inAdresse != 0 {
		t.Error("Token in einer Adresse")
	}
}

// Reisst die Verbindung ab oder wird Bobcine geschlossen, geht es dort
// weiter — ausser beim Server liegt inzwischen eine andere Datei.
func TestDownloadSetztFort(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 4<<20, "Film.mkv")
	u.srv.mu.Lock()
	u.srv.drossel = 1 << 20
	u.srv.mu.Unlock()
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	u.wartenAuf("token-alex", dlWartet, dlGrundServer)
	u.web("token-alex", "dlAnhalten", map[string]any{"ids": []string{u.wartenAuf("token-alex", dlWartet, dlGrundServer).ID}})
	e := u.wartenAuf("token-alex", dlPause, "")
	if e.Geladen <= 0 || e.Geladen >= 4<<20 {
		t.Fatalf("halb geladen: %d", e.Geladen)
	}

	u.neustart()
	e = u.wartenAuf("token-alex", dlPause, "")
	if e.Geladen <= 0 {
		t.Fatal("nach dem Neustart ist die Hälfte vergessen")
	}
	u.web("token-alex", "dlWeiter", map[string]any{"ids": []string{e.ID}})
	u.wartenAuf("token-alex", dlFertig, "")
	u.srv.mu.Lock()
	if b := u.srv.bereiche[len(u.srv.bereiche)-1]; b != fmt.Sprintf("bytes=%d-", e.Geladen) {
		t.Errorf("fortgesetzt mit %q, geladen waren %d", b, e.Geladen)
	}
	u.srv.mu.Unlock()
	fertig, _ := filmDateien(t, u.lokal+"/Downloads")
	if b, _ := os.ReadFile(fertig[0]); !bytes.Equal(b, u.srv.dateien["datei-a"]) {
		t.Error("zusammengesetzte Datei stimmt nicht")
	}

	// Andere Datei beim Server: von vorn, nicht zwei Hälften.
	u.srv.film("b", 4<<20, "B.mkv")
	u.srv.mu.Lock()
	u.srv.drossel = 1 << 20
	u.srv.mu.Unlock()
	u.web("token-alex", "dlLoeschen", map[string]any{"ids": []string{e.ID}})
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"b"}})
	u.wartenAuf("token-alex", dlWartet, dlGrundServer)
	u.srv.mu.Lock()
	u.srv.dateien["datei-b"] = bytes.Repeat([]byte("neu!"), 700_000)
	u.srv.stand = time.Now().Truncate(time.Second)
	u.srv.mu.Unlock()
	u.web("token-alex", "dlWeiter", map[string]any{"ids": []string{u.wartenAuf("token-alex", dlWartet, dlGrundServer).ID}})
	u.wartenAuf("token-alex", dlFertig, "")
	fertig, _ = filmDateien(t, u.lokal+"/Downloads")
	if b, _ := os.ReadFile(fertig[0]); !bytes.Equal(b, u.srv.dateien["datei-b"]) {
		t.Error("alte und neue Datei vermischt")
	}
}

// Ein anderes Profil auf demselben Computer sieht die Downloads nicht und
// kann sie weder abspielen noch löschen — auch nicht über die Kennung.
func TestDownloadProfileGetrennt(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "Film.mkv")
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	e := u.wartenAuf("token-alex", dlFertig, "")

	if l := listeAus(t, u.web("token-mia1", "dlListe", nil)); len(l.Eintraege) != 0 || l.Belegt != 0 {
		t.Fatalf("Mia sieht: %+v", l)
	}
	u.web("token-mia1", "dlLoeschen", map[string]any{"ids": []string{e.ID}})
	if p := u.app.dl.Datei(u.id, "token-mia1", e.ID, "datei-a"); p != "" {
		t.Errorf("Mia bekommt die Datei: %s", p)
	}
	// Ohne Server: Mia ist jetzt angemeldet, also ihre Liste — leer.
	if l := listeAus(t, u.frage(seitenAdresse, "dlOffline", map[string]any{"id": u.id})); len(l.Eintraege) != 0 || l.Name != "Name mia" {
		t.Fatalf("offline für Mia: %+v", l)
	}
	if a := u.frage(seitenAdresse, "dlSpielen", map[string]any{"id": u.id, "eintrag": e.ID}); a.OK {
		t.Error("Mia spielt Alex' Download")
	}
	if b, _ := u.app.dl.Bild(e.ID); b != nil {
		t.Error("Mia sieht das Poster")
	}
	// Ein falsches Token sieht nichts, und Alex danach wieder alles.
	if a := u.web("token-falsch", "dlListe", nil); a.OK {
		t.Errorf("falsches Token: %+v", a)
	}
	if l := listeAus(t, u.web("token-alex", "dlListe", nil)); len(l.Eintraege) != 1 {
		t.Fatalf("Alex: %+v", l)
	}
	if p := u.app.dl.Datei(u.id, "token-alex", e.ID, "datei-a"); p == "" {
		t.Error("Alex bekommt die eigene Datei nicht")
	}
}

// Nur die Web-App eines gemerkten Servers und die eingebaute Seite kommen
// heran — jede an ihre Befehle.
func TestDownloadHerkunft(t *testing.T) {
	u := neueDlUmgebung(t)
	fremd := httptest.NewServer(http.NotFoundHandler())
	defer fremd.Close()
	for _, art := range []string{"dlListe", "dlLaden", "dlLoeschen", "dlKontoWeg", "dlOffline", "dlSpielen", "dlOrdnerWaehlen", "dlUebersicht"} {
		if a := u.frage(fremd.URL+"/", art, map[string]any{"token": "token-alex", "id": u.id}); a.OK || a.Fehler != fehlerNichtErlaub {
			t.Errorf("fremde Seite, %s: %+v", art, a)
		}
	}
	for _, art := range []string{"dlOffline", "dlSpielen", "dlOrdnerWaehlen", "dlOrdnerUeblich", "dlUebersicht", "dlOfflineLoeschen"} {
		if a := u.web("token-alex", art, map[string]any{"id": u.id}); a.OK || a.Fehler != fehlerNichtErlaub {
			t.Errorf("Web-App, %s: %+v", art, a)
		}
	}
	for _, art := range []string{"dlListe", "dlLaden"} {
		if a := u.frage(seitenAdresse, art, map[string]any{"token": "token-alex"}); a.OK {
			t.Errorf("eingebaute Seite, %s: %+v", art, a)
		}
	}
	if a := u.web("", "dlListe", nil); a.OK {
		t.Error("ohne Token")
	}
	// Den Pfad des Zielordners sieht nur die eingebaute Seite.
	a := u.web("token-alex", "dlListe", nil)
	if b, _ := json.Marshal(a.Daten); bytes.Contains(b, []byte(filepath.Base(u.lokal))) {
		t.Errorf("Pfad in der Antwort an die Web-App: %s", b)
	}
}

// Ohne Server schauen, und der Stand geht hin, sobald man wieder angemeldet
// ist — nur an das eigene Profil und nicht über einen neueren hinweg.
func TestDownloadOffline(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "Film.mkv")
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	e := u.wartenAuf("token-alex", dlFertig, "")
	u.neustart()

	a := u.frage(seitenAdresse, "dlSpielen", map[string]any{"id": u.id, "eintrag": e.ID})
	if !a.OK || !strings.HasPrefix(u.host.spielt, seitenUrsprung) || len(u.host.auftrag.lokal) != 1 || !u.host.auftrag.ohneServer || u.host.auftrag.Token != "" {
		t.Fatalf("spielen: %+v %+v", a, u.host.auftrag)
	}
	if b := u.frage(seitenAdresse, "playerBefehl", map[string]any{"art": "pause", "wert": true}); !b.OK {
		t.Errorf("Befehl von der eingebauten Seite: %+v", b)
	}
	u.app.dl.Stand(e.ID, 95_000, 100_000)
	if l := listeAus(t, u.frage(seitenAdresse, "dlOffline", map[string]any{"id": u.id})); !l.Eintraege[0].Gesehen || l.Eintraege[0].StelleMs != 95_000 {
		t.Errorf("Stand: %+v", l.Eintraege[0])
	}
	u.neustart() // auch nach einem Neustart noch offen
	u.web("token-alex", "dlListe", nil)
	dlWarte(t, "Stand beim Server", func() bool {
		u.srv.mu.Lock()
		defer u.srv.mu.Unlock()
		return len(u.srv.staende) == 1 && len(u.srv.gesehen) == 1
	})
	u.srv.mu.Lock()
	if u.srv.staende[0] != "alex:a:95000/100000" || u.srv.gesehen[0] != "alex:a" {
		t.Errorf("gemeldet: %v %v", u.srv.staende, u.srv.gesehen)
	}
	u.srv.staende = nil
	// Anderswo weitergeschaut, während hier ohne Server etwas früher Schluss war.
	u.srv.titel["a"]["item"].(map[string]any)["resumeMs"] = 80_000
	u.srv.mu.Unlock()
	u.app.dl.Stand(e.ID, 30_000, 100_000)
	u.neustart()
	u.web("token-alex", "dlListe", nil)
	dlWarte(t, "Stand vom Server", func() bool {
		return listeAus(t, u.web("token-alex", "dlListe", nil)).Eintraege[0].StelleMs == 80_000
	})
	u.srv.mu.Lock()
	defer u.srv.mu.Unlock()
	if len(u.srv.staende) != 0 {
		t.Errorf("alter Stand überschrieb den neueren: %v", u.srv.staende)
	}
}

// Der Server war weg und kommt wieder, ohne dass Bobcine neu startet: Der
// Stand geht trotzdem hin, und neue Regeln (Bildschirmzeit) gelten.
func TestDownloadAbgleichBeiOffenerApp(t *testing.T) {
	altGeladen, alt := dlAbgleichGeladen, dlAbgleich
	dlAbgleichGeladen = 0
	u := neueDlUmgebung(t)
	t.Cleanup(func() { u.app.dl.Schluss(); dlAbgleichGeladen, dlAbgleich = altGeladen, alt })
	u.srv.film("a", 1000, "Film.mkv")
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	e := u.wartenAuf("token-alex", dlFertig, "")
	if !u.app.dl.OhneServerErlaubt(e.ID) {
		t.Error("ohne Bildschirmzeit darf der Download ohne Server laufen")
	}
	u.app.dl.Stand(e.ID, 40_000, 100_000)
	// Wie „Erneut versuchen": Die Web-App lädt neu, mit demselben Token.
	u.app.BeweisMerken(u.srv.URL+"/", "token-alex")
	dlWarte(t, "Stand beim Server", func() bool {
		u.srv.mu.Lock()
		defer u.srv.mu.Unlock()
		return len(u.srv.staende) > 0 && u.srv.staende[0] == "alex:a:40000/100000"
	})
	dlAbgleich = 0
	u.srv.mu.Lock()
	u.srv.bz["alex"] = `{"aktiv":true,"budgetMinuten":0}`
	u.srv.mu.Unlock()
	dlWarte(t, "neue Bildschirmzeit", func() bool {
		u.web("token-alex", "dlListe", nil)
		return !u.app.dl.OhneServerErlaubt(e.ID)
	})
	if a := u.frage(seitenAdresse, "dlSpielen", map[string]any{"id": u.id, "eintrag": e.ID}); a.OK {
		t.Error("mit Bildschirmzeit spielt die eingebaute Seite trotzdem")
	}
}

func dlWarte(t *testing.T, was string, fn func() bool) {
	t.Helper()
	for range 600 {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s kam nicht", was)
}

// Was der Server verbietet, gilt auch hier: kein Download, keine
// Wiedergabe eines schon geladenen, Bildschirmzeit nie ohne Server.
func TestDownloadRegelnDesServers(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "Film.mkv")
	u.srv.erlaubt["mia"] = false
	if a := u.web("token-mia1", "dlLaden", map[string]any{"itemIds": []string{"a"}}); a.Daten.(map[string]any)["code"] != dlGrundVerboten {
		t.Errorf("verbotenes Profil bestellt: %+v", a)
	}
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	e := u.wartenAuf("token-alex", dlFertig, "")
	spielt := func() antwort {
		return u.frage(seitenAdresse, "dlSpielen", map[string]any{"id": u.id, "eintrag": e.ID})
	}
	neu := func(was string, vorher func()) {
		t.Helper()
		u.srv.mu.Lock()
		vorher()
		u.srv.mu.Unlock()
		u.neustart()
		u.web("token-alex", "dlListe", nil)
		time.Sleep(50 * time.Millisecond) // pruefen läuft nach der Liste
		_ = was
	}
	neu("Zeitfenster", func() { u.srv.bz["alex"] = `{"aktiv":true,"erlaubt":true}` })
	if a := spielt(); a.OK || a.Fehler != dlGrundZeit {
		t.Errorf("Bildschirmzeit ohne Server: %+v", a)
	}
	neu("Tagesgrenze", func() { u.srv.bz["alex"] = `{"aktiv":true,"erlaubt":true,"budgetMinuten":60}` })
	if l := listeAus(t, u.web("token-alex", "dlListe", nil)); l.Erlaubt {
		t.Error("Tagesgrenze, trotzdem erlaubt")
	}
	neu("Download verboten", func() { u.srv.bz["alex"] = ""; u.srv.erlaubt["alex"] = false })
	if a := spielt(); a.OK {
		t.Error("spielt, obwohl das Profil nicht mehr herunterladen darf")
	}
	titel := u.srv.titel["a"]
	neu("Titel nicht mehr sichtbar", func() { u.srv.erlaubt["alex"] = true; delete(u.srv.titel, "a") })
	dlWarte(t, "Sperre", func() bool { return listeAus(t, u.web("token-alex", "dlListe", nil)).Eintraege[0].Gesperrt })
	if a := spielt(); a.OK || u.app.dl.Datei(u.id, "token-alex", e.ID, "datei-a") != "" {
		t.Error("spielt einen Titel, den das Profil nicht mehr sieht")
	}
	neu("wieder sichtbar", func() { u.srv.titel["a"] = titel })
	dlWarte(t, "Freigabe", func() bool { return !listeAus(t, u.web("token-alex", "dlListe", nil)).Eintraege[0].Gesperrt })
	if a := spielt(); !a.OK {
		t.Errorf("wieder erlaubt: %+v", a)
	}
}

// Absagen beim Laden: was von selbst weitergeht und was nicht.
func TestDownloadAbsagen(t *testing.T) {
	for _, f := range []struct {
		name, code, zustand, grund string
		status                     int
	}{
		{"zu viele", "zu_viele_downloads", dlWartet, dlGrundZuViele, 429},
		{"Zeitfenster", "bildschirmzeit", dlWartet, dlGrundZeit, 429},
		{"Tagesgrenze", "bildschirmzeit", dlFehler, dlGrundZeit, 403},
		{"verboten", "kein_download", dlFehler, dlGrundVerboten, 403},
		{"Datei weg", "", dlFehler, dlGrundDatei, 410},
		{"Server überlastet", "", dlWartet, dlGrundServer, 503},
		{"Weiterleitung", "", dlFehler, dlGrundUnbekannt, 302},
	} {
		t.Run(f.name, func(t *testing.T) {
			u := neueDlUmgebung(t)
			u.srv.film("a", 1000, "Film.mkv")
			ziel := 0
			fremd := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ziel++ }))
			defer fremd.Close()
			u.srv.mu.Lock()
			u.srv.absage = func(w http.ResponseWriter, _ *http.Request) bool {
				w.Header().Set("Location", fremd.URL)
				w.WriteHeader(f.status)
				fmt.Fprintf(w, `{"error":"Satz vom Server","code":%q}`, f.code)
				return true
			}
			u.srv.mu.Unlock()
			u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
			if e := u.wartenAuf("token-alex", f.zustand, f.grund); f.code != "" && e.GrundText != "Satz vom Server" {
				t.Errorf("Text: %q", e.GrundText)
			}
			if ziel != 0 {
				t.Error("der Weiterleitung gefolgt")
			}
		})
	}
}

func TestDownloadPlatteVoll(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1<<20, "Film.mkv")
	frei := uint64(dlReserve + 1000)
	var mu sync.Mutex
	u.app.dl.frei = func(string) (uint64, error) { mu.Lock(); defer mu.Unlock(); return frei, nil }
	erg := u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	if erg.Daten.(map[string]any)["platz"] == true {
		t.Errorf("Platz reicht angeblich: %+v", erg)
	}
	e := u.wartenAuf("token-alex", dlFehler, dlGrundPlatz)
	mu.Lock()
	frei = 1 << 40
	mu.Unlock()
	u.web("token-alex", "dlWeiter", map[string]any{"ids": []string{e.ID}})
	u.wartenAuf("token-alex", dlFertig, "")
}

// Abmelden: ohne Server ist nichts mehr zu sehen, die Dateien bleiben für
// die nächste Anmeldung. Konto gelöscht oder Server entfernt: alles weg.
func TestDownloadAbmeldenUndLoeschen(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "Film.mkv")
	u.srv.film("b", 1000, "B.mkv")
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	u.wartenAuf("token-alex", dlFertig, "")
	u.web("token-mia1", "dlLaden", map[string]any{"itemIds": []string{"b"}})
	u.wartenAuf("token-mia1", dlFertig, "")

	u.app.BeweisMerken(u.srv.URL+"/", "")
	if l := listeAus(t, u.frage(seitenAdresse, "dlOffline", map[string]any{"id": u.id})); len(l.Eintraege) != 0 {
		t.Fatalf("abgemeldet, trotzdem: %+v", l)
	}
	if fertig, _ := filmDateien(t, u.lokal+"/Downloads"); len(fertig) != 2 {
		t.Fatalf("Dateien nach dem Abmelden: %v", fertig)
	}
	if l := listeAus(t, u.web("token-alex", "dlListe", nil)); len(l.Eintraege) != 1 {
		t.Fatalf("wieder angemeldet: %+v", l)
	}
	// Anderswo abgemeldet: Das Token gilt nicht mehr.
	u.srv.mu.Lock()
	delete(u.srv.konten, "token-alex")
	u.srv.konten["token-neu1"] = "alex"
	u.srv.mu.Unlock()
	u.neustart()
	if a := u.web("token-alex", "dlListe", nil); a.OK {
		t.Error("ungültiges Token bekommt eine Liste")
	}
	if l := listeAus(t, u.frage(seitenAdresse, "dlOffline", map[string]any{"id": u.id})); len(l.Eintraege) != 0 {
		t.Errorf("Token ungültig, trotzdem: %+v", l)
	}
	u.web("token-neu1", "dlKontoWeg", nil)
	if fertig, _ := filmDateien(t, u.lokal+"/Downloads"); len(fertig) != 1 || !strings.Contains(fertig[0], "B [") {
		t.Fatalf("Dateien nach dem Löschen des Kontos: %v", fertig)
	}
	a := u.frage(seitenAdresse, "dlUebersicht", nil)
	if b, _ := json.Marshal(a.Daten); !bytes.Contains(b, []byte(`"anzahl":1`)) {
		t.Errorf("Übersicht: %s", b)
	}
	u.frage(seitenAdresse, "entfernen", map[string]any{"id": u.id})
	if fertig, halb := filmDateien(t, u.lokal+"/Downloads"); len(fertig)+len(halb) != 0 {
		t.Fatalf("Server entfernt, Dateien bleiben: %v %v", fertig, halb)
	}
}

// Eine kleinere Fassung bereitet erst der Server vor.
func TestDownloadVorbereitet(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 100_000, "Mein Film.avi")
	u.srv.dateien["klein"] = bytes.Repeat([]byte("k"), 5000)
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}, "stufe": "720p", "dringend": true})
	e := u.wartenAuf("token-alex", dlFertig, "")
	if e.Stufe != "720p" || e.Groesse != 5000 {
		t.Errorf("Eintrag: %+v", e)
	}
	fertig, _ := filmDateien(t, u.lokal+"/Downloads")
	if len(fertig) != 1 || !strings.HasPrefix(filepath.Base(fertig[0]), "Mein Film (720p) [") {
		t.Errorf("Datei: %v", fertig)
	}
	if a := u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}, "stufe": "../x"}); a.OK {
		t.Error("unsinnige Stufe angenommen")
	}
}

// Ein Film in Teilen: alle Dateien, eine Zeitleiste.
func TestDownloadInTeilen(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "Film.avi")
	u.srv.dateien["datei-a2"] = bytes.Repeat([]byte("z"), 2000)
	u.srv.titel["a"]["files"] = append(u.srv.titel["a"]["files"].([]map[string]any), map[string]any{"id": "datei-a2", "sizeBytes": 2000, "partNo": 2, "durationMs": 100000})
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	e := u.wartenAuf("token-alex", dlFertig, "")
	if e.Groesse != 3000 || len(e.FileIDs) != 2 {
		t.Fatalf("Eintrag: %+v", e)
	}
	u.frage(seitenAdresse, "dlSpielen", map[string]any{"id": u.id, "eintrag": e.ID})
	if adr := lokaleAdresse(u.host.auftrag.lokal); !strings.HasPrefix(adr, "edl://%") || strings.Count(adr, ";%") != 1 {
		t.Errorf("Adresse: %s", adr)
	}
}

// Ein Film in Teilen in kleiner Stufe: Der Server rechnet je Datei — die App
// nimmt dann alle Teile im Original, statt still nur den ersten.
func TestDownloadInTeilenKleineStufe(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "Film.avi")
	u.srv.dateien["klein"] = []byte("klein")
	u.srv.dateien["datei-a2"] = bytes.Repeat([]byte("z"), 2000)
	u.srv.titel["a"]["files"] = append(u.srv.titel["a"]["files"].([]map[string]any), map[string]any{"id": "datei-a2", "sizeBytes": 2000, "partNo": 2, "durationMs": 100000})
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}, "stufe": "720p"})
	if e := u.wartenAuf("token-alex", dlFertig, ""); e.Groesse != 3000 || len(e.FileIDs) != 2 || e.Stufe != "original" {
		t.Fatalf("Eintrag: %+v", e)
	}
}

// Angehalten genau in dem Moment, in dem der Server „noch nicht so weit"
// sagt: „Pause", nicht „fertig" ohne Datei.
func TestDownloadPauseBeimVorbereiten(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 100_000, "Film.avi")
	u.srv.auftrag = -1 << 30 // nie fertig
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}, "stufe": "720p"})
	e := u.wartenAuf("token-alex", dlVorbereitung, "")
	d := u.app.dl
	d.mu.Lock()
	s := d.sitz[u.id]
	d.mu.Unlock()
	// geaendert läuft gleich nach dem Eintragen des Zustands: dort anhalten,
	// wie ein Klick, der genau dazwischenkommt.
	for range 200 {
		fertig := make(chan struct{})
		go func() { d.bearbeiten(e.ID, s); close(fertig) }()
		d.Anhalten(u.id, "alex", []string{e.ID})
		<-fertig
		l := listeAus(t, u.web("token-alex", "dlListe", nil))
		if z := l.Eintraege[0].Zustand; z == dlFertig || z == dlFehler {
			t.Fatalf("Zustand %s, ohne dass etwas geladen ist", z)
		}
		d.Weiter(u.id, "alex", []string{e.ID})
	}
}

// Eine Störung beim Bestellen heisst nicht „ausgeschaltet".
func TestDownloadBestellenGestoert(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "Film.mkv")
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/items/") {
			http.Error(w, "Bad Gateway", http.StatusBadGateway)
			return
		}
		u.srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	s, _ := u.app.liste.Merken(Server{Adresse: proxy.URL, Name: "hinter Proxy"})
	_ = s
	a := u.frage(proxy.URL+"/#/titel/a", "dlLaden", map[string]any{"token": "token-alex", "itemIds": []string{"a"}})
	if !a.OK || a.Daten.(map[string]any)["code"] != dlGrundServer {
		t.Errorf("Antwort: %+v", a)
	}
}

// Nach dem Schauen gleicht die App sofort ab: „Verlauf löschen" danach
// bleibt gelöscht, der Stand kommt nicht von diesem Computer zurück.
func TestDownloadStandNachVerlaufLoeschen(t *testing.T) {
	alt, altOffen := dlAbgleichGeladen, dlAbgleichOffen
	dlAbgleichGeladen, dlAbgleichOffen = 5*time.Millisecond, 0
	u := neueDlUmgebung(t)
	t.Cleanup(func() { u.app.dl.Schluss(); dlAbgleichGeladen, dlAbgleichOffen = alt, altOffen })
	u.srv.film("a", 1000, "Film.mkv")
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	e := u.wartenAuf("token-alex", dlFertig, "")
	setzen := func(ms int) {
		u.srv.mu.Lock()
		u.srv.titel["a"]["item"].(map[string]any)["resumeMs"] = ms
		u.srv.mu.Unlock()
	}
	offen := func() bool {
		u.app.dl.mu.Lock()
		defer u.app.dl.mu.Unlock()
		return u.app.dl.finde(e.ID).StandOffen
	}
	time.Sleep(20 * time.Millisecond)
	u.app.dl.Stand(e.ID, 40_000, 100_000)
	setzen(40_000) // die Web-App hat ihn schon gemeldet
	u.app.dl.WiedergabeVorbei(e.ID)
	dlWarte(t, "Abgleich nach dem Schauen", func() bool { return !offen() })
	setzen(0) // „Verlauf löschen"
	for range 20 {
		u.web("token-alex", "dlListe", nil)
		time.Sleep(5 * time.Millisecond)
	}
	u.srv.mu.Lock()
	defer u.srv.mu.Unlock()
	if len(u.srv.staende) != 0 {
		t.Errorf("gelöschter Stand kam zurück: %v", u.srv.staende)
	}
}

func TestSichererName(t *testing.T) {
	for in, want := range map[string]string{
		"Der Film (2020).mkv":            "Der Film (2020) [x1].mkv",
		"../../etc/passwd":               "passwd [x1].mkv",
		`C:\Windows\System32\cmd.exe`:    "cmd.exe [x1].mkv",
		"film.mkv:geheim.exe":            "film.mkv_geheim.exe [x1].mkv",
		"CON":                            "_CON [x1].mkv",
		"con.film.mp4":                   "_con.film [x1].mp4",
		"LPT1.mkv":                       "_LPT1 [x1].mkv",
		"com¹.mkv":                       "_com¹ [x1].mkv",
		"":                               "Film [x1].mkv",
		"...":                            "Film [x1].mkv",
		" .. . .mkv":                     "Film [x1].mkv",
		"a\x00b\r\nc\u202Egpj.mkv":       "abcgpj [x1].mkv",
		`was? "wer" <wo>|*.webm`:         "was_ _wer_ _wo___ [x1].webm",
		"Setup.exe":                      "Setup.exe [x1].mkv",
		"Ende mit Punkt. .mkv":           "Ende mit Punkt [x1].mkv",
		strings.Repeat("ü", 300) + ".ts": strings.Repeat("ü", 100) + " [x1].ts",
		"kaputt\xff.mkv":                 "kaputt_ [x1].mkv",
	} {
		got := sichererName(in, "x1")
		if got != want {
			t.Errorf("%q → %q, soll %q", in, got, want)
		}
		if filepath.Base(got) != got || strings.ContainsAny(got, `<>:"/\|?*`) {
			t.Errorf("%q ist kein einfacher Dateiname", got)
		}
	}
}

// Der gewählte Zielordner gilt für neue Downloads; die alten bleiben, wo
// sie sind, und lassen sich weiter löschen.
func TestDownloadOrdner(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "A.mkv")
	u.srv.film("b", 1000, "B.mkv")
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"a"}})
	alt := u.wartenAuf("token-alex", dlFertig, "")
	u.host.ordner = t.TempDir()
	if a := u.frage(seitenAdresse, "dlOrdnerWaehlen", nil); !a.OK {
		t.Fatalf("Ordner: %+v", a)
	}
	u.web("token-alex", "dlLaden", map[string]any{"itemIds": []string{"b"}})
	dlWarte(t, "zweiter Download", func() bool {
		l := listeAus(t, u.web("token-alex", "dlListe", nil))
		return len(l.Eintraege) == 2 && l.Eintraege[1].Zustand == dlFertig
	})
	if fertig, _ := filmDateien(t, filepath.Join(u.host.ordner, "Bobcine-Downloads")); len(fertig) != 1 {
		t.Errorf("im neuen Ordner: %v", fertig)
	}
	u.web("token-alex", "dlLoeschen", map[string]any{"ids": []string{alt.ID}})
	if fertig, _ := filmDateien(t, u.lokal+"/Downloads"); len(fertig) != 0 {
		t.Errorf("im alten Ordner: %v", fertig)
	}
	u.host.ordner = filepath.Join(u.lokal, "downloads.json", "geht-nicht")
	if a := u.frage(seitenAdresse, "dlOrdnerWaehlen", nil); a.OK || a.Fehler != dlGrundOrdner {
		t.Errorf("unbrauchbarer Ordner: %+v", a)
	}
}

// Gehört die Adresse gerade nicht (mehr) zum Server — fremdes WLAN, Beweis
// fehlt —, geht nichts hin, auch kein Token.
func TestDownloadNurAnDenServer(t *testing.T) {
	u := neueDlUmgebung(t)
	u.srv.film("a", 1000, "A.mkv")
	u.app.dl.gehoert = func(string, string) bool { return false }
	adr, _ := url.Parse(u.srv.URL)
	u.app.dl.SitzungSetzen(u.id, ursprungVon(adr), false, "token-alex")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, _, err := u.app.dl.sitzung(ctx, u.id, "token-alex"); err == nil {
		t.Error("angemeldet, obwohl die Adresse nicht zum Server gehört")
	}
	u.srv.mu.Lock()
	defer u.srv.mu.Unlock()
	if u.srv.mitToken != 0 {
		t.Errorf("Token ging %d-mal hin", u.srv.mitToken)
	}
}
