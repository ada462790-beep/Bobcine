// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Selbsttest, letzter Teil: was selten vorkommt und darum leicht übersehen
// wird. Eine Abspielliste, die sich als Film ausgibt; der Film, während die
// Seite unter ihm wechselt; viele Starts hintereinander; Bobcine geht mitten
// im Laden zu; eine kleinere Fassung, die der Server erst rechnet (mit
// FFmpeg, wirklich); und der Server, der verschwindet, während ein Kind mit
// Bildschirmzeit einen Download schaut.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func (s *scheinPlayer) istKind() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kind
}

// haerteStand: was die Routen unten sich merken.
type haerteStand struct {
	mu       sync.Mutex
	fremd    string // Adresse des fremden Servers
	anfragen []string
	klein    []byte // die umgerechnete Fassung
	fertig   bool
	fehler   string
	auftrag  int
	drossel  bool // film2 tropft nur
	bereiche []string
	gestoert int // so viele Seiten beantwortet der „Reverse-Proxy" noch mit 503
	seiten   int // Anfragen nach der Seite seither
}

var haerteS haerteStand

const (
	film2  = "film2" // dieselbe Datei, tropfend
	film3  = "film3" // mit kleineren Stufen
	datei2 = "datei2"
	datei3 = "datei3"
)

// hinterProxy steht vor der Web-App und spielt den Reverse-Proxy, hinter dem
// Bobcine gerade neu startet.
func (t *selbsttest) hinterProxy(echt http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			h := &haerteS
			h.mu.Lock()
			h.seiten++
			weg := h.gestoert > 0
			if weg {
				h.gestoert--
			}
			h.mu.Unlock()
			if weg {
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, "<h1>503 Service Unavailable</h1>")
				return
			}
		}
		echt.ServeHTTP(w, r)
	})
}

func (t *selbsttest) haerteRouten(mux *http.ServeMux, angemeldet func(*http.Request) bool) {
	h := &haerteS
	antwort := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	nur := func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !angemeldet(r) {
				antwort(w, 401, map[string]string{"error": "nicht angemeldet"})
				return
			}
			fn(w, r)
		}
	}
	groesse := func() int64 {
		if st, err := os.Stat(t.film); err == nil {
			return st.Size()
		}
		return 0
	}
	for film, datei := range map[string]string{film2: datei2, film3: datei3} {
		mux.HandleFunc("/api/v1/items/"+film, nur(func(w http.ResponseWriter, _ *http.Request) {
			antwort(w, 200, map[string]any{"item": map[string]any{"id": film, "kind": "movie", "title": "Härtefilm " + film, "year": 2026, "runtimeMs": 60000},
				"files": []any{map[string]any{"id": datei, "itemId": film, "sizeBytes": groesse(), "partNo": 1, "durationMs": 60000, "container": "mkv"}}})
		}))
		mux.HandleFunc("/api/v1/items/"+film+"/download/info", nur(func(w http.ResponseWriter, _ *http.Request) {
			antwort(w, 200, map[string]any{"erlaubt": true, "vorbereiten": film == film3, "dateien": []any{map[string]any{"fileId": datei, "dateiname": film + ".mkv", "groesse": groesse()}}})
		}))
	}
	for _, datei := range []string{datei2, datei3} {
		mux.HandleFunc("/api/v1/stream/"+datei, nur(func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, t.film)
		}))
		mux.HandleFunc("/api/v1/stream/"+datei+"/plan", nur(func(w http.ResponseWriter, _ *http.Request) {
			antwort(w, 200, map[string]any{"plan": map[string]any{"direct": true, "videoCodec": "hevc", "audioCodec": "copy"}})
		}))
	}
	// Eine „Datei", deren Inhalt eine Abspielliste zu einem fremden Server ist.
	mux.HandleFunc("/api/v1/stream/boese", nur(func(w http.ResponseWriter, _ *http.Request) {
		h.mu.Lock()
		fremd := h.fremd
		h.mu.Unlock()
		w.Header().Set("Content-Type", "video/x-matroska")
		fmt.Fprintf(w, "#EXTM3U\n#EXTINF:60,Film\nhttp://%s/geheim.mkv\n", fremd)
	}))
	mux.HandleFunc("/api/v1/stream/"+datei2+"/download", nur(func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile(t.film)
		st, err := os.Stat(t.film)
		if err != nil {
			http.Error(w, "weg", http.StatusGone)
			return
		}
		h.mu.Lock()
		h.bereiche = append(h.bereiche, r.Header.Get("Range"))
		tropft := h.drossel
		h.mu.Unlock()
		if !tropft {
			http.ServeContent(w, r, "", st.ModTime(), bytes.NewReader(b))
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		w.Header().Set("Last-Modified", st.ModTime().UTC().Format(http.TimeFormat))
		for teil := range 20 {
			if _, err := w.Write(b[teil*len(b)/200 : (teil+1)*len(b)/200]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			time.Sleep(250 * time.Millisecond)
		}
		<-r.Context().Done()
	}))
	// Umrechnen: FFmpeg, wie der echte Server — nur ohne dessen Warteschlange.
	stand := func() map[string]any {
		h.mu.Lock()
		defer h.mu.Unlock()
		a := map[string]any{"id": "umrechnen1", "zustand": "laeuft", "prozent": 50}
		if h.fehler != "" {
			a["zustand"], a["fehler"] = "fehler", h.fehler
		} else if h.fertig {
			a["zustand"], a["prozent"], a["groesse"], a["adresse"] = "fertig", 100, len(h.klein), "/api/v1/stream/"+datei3+"/vorbereitet/umrechnen1"
		}
		return a
	}
	mux.HandleFunc("/api/v1/downloads", nur(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.mu.Lock()
			h.auftrag++
			h.mu.Unlock()
			go func() {
				ziel := filepath.Join(t.ordner, "klein.mkv")
				aus, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", t.film, "-map", "0:v", "-map", "0:a:0",
					"-vf", "scale=-2:480,format=yuv420p", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-ac", "2", ziel).CombinedOutput()
				b, lesen := os.ReadFile(ziel)
				h.mu.Lock()
				defer h.mu.Unlock()
				if err != nil || lesen != nil {
					h.fehler = fmt.Sprintf("%v %v %s", err, lesen, aus)
					return
				}
				h.klein, h.fertig = b, true
			}()
		}
		antwort(w, 200, stand())
	}))
	mux.HandleFunc("/api/v1/downloads/umrechnen1", nur(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(204)
			return
		}
		antwort(w, 200, stand())
	}))
	mux.HandleFunc("/api/v1/stream/"+datei3+"/vorbereitet/umrechnen1", nur(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		b := h.klein
		h.mu.Unlock()
		http.ServeContent(w, r, "", time.Now().Truncate(time.Hour), bytes.NewReader(b))
	}))
}

func (t *selbsttest) haerte(server string) {
	if t.film == "" || !mpvDa() {
		t.notiz(true, "ohne Testfilm oder libmpv — Härtefälle nicht geprüft")
		return
	}
	t.keineFremdenVerweise(server)
	t.seiteWechseltUnterFilm(server)
	t.vieleStarts(server)
	t.netzwechselMitFilm(server)
	t.neustartBeimLaden(server)
	t.kleineFassung(server)
	t.kindOhneServer(server)
	t.serverStartetNeu(server)
}

// serverStartetNeu: Statt Bobcine antwortet der Reverse-Proxy. Einmal: Die App
// lädt von selbst neu. Länger: die Serverauswahl, nie die fremde Seite.
func (t *selbsttest) serverStartetNeu(server string) {
	for _, f := range []struct {
		gestoert int
		ziel     string
		was      string
	}{{1, server, "die App lädt von selbst neu"}, {99, seitenAdresse + "?fehler=", "danach die Serverauswahl"}} {
		haerteS.mu.Lock()
		haerteS.gestoert, haerteS.seiten = f.gestoert, 0
		haerteS.mu.Unlock()
		t.ui(func() {
			t.f.nochmalUm = time.Time{}
			t.f.Navigieren(fmt.Sprintf("%s/?stoerung%d", server, f.gestoert)) // je eigene Adresse: nichts aus dem Zwischenspeicher
		})
		da := `!!document.getElementById('app')&&!/Service Unavailable/.test(document.body.innerText)`
		if f.ziel != server {
			da = `!!document.getElementById('erneut')`
		}
		ok := t.warte(20*time.Second, func() bool { return t.frage(`location.href.startsWith('`+f.ziel+`')&&`+da) == "true" })
		haerteS.mu.Lock()
		seiten := haerteS.seiten
		haerteS.gestoert = 0
		haerteS.mu.Unlock()
		t.notiz(ok && seiten == 2, "503 vom Proxy: %s (%d Anfragen)", f.was, seiten)
	}
	t.laedt(server, "wieder#/ich")
}

func (t *selbsttest) laedt(server, abfrage string) bool {
	t.ui(func() { t.f.Navigieren(server + "/?" + abfrage) })
	ok := t.warteGeladen(server + "/?" + strings.SplitN(abfrage, "#", 2)[0])
	time.Sleep(1500 * time.Millisecond)
	return ok
}

func (t *selbsttest) spieltAb(sek float64, frist time.Duration) (*lauf, bool) {
	var w *lauf
	ok := t.warte(frist, func() bool {
		w = t.f.spieler.laufend()
		return w != nil && w.stand().Geladen && w.stand().Pos > sek
	})
	return w, ok
}

// keineFremdenVerweise: Eine Abspielliste mit dem Namen eines Films führt
// mpv — und das Token im Kopf — nicht zu einem fremden Server.
func (t *selbsttest) keineFremdenVerweise(server string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if !t.notiz(err == nil, "fremder Server im Selbsttest (%v)", err) {
		return
	}
	defer ln.Close()
	h := &haerteS
	h.mu.Lock()
	h.fremd = ln.Addr().String()
	h.mu.Unlock()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.anfragen = append(h.anfragen, fmt.Sprintf("%s mit Token: %v", r.URL.Path, r.Header.Get("Authorization") != ""))
		h.mu.Unlock()
		http.NotFound(w, r)
	}))
	t.laedt(server, "boese#/ich")
	var start error
	t.ui(func() {
		start = t.f.PlayerAbspielen(server, PlayerAuftrag{Pfad: "/api/v1/stream/boese", Token: "selbsttest", FileID: "boese", Titel: "Keine Liste", Ton: -1, Untertitel: -1, Lautstaerke: 1, Tempo: 1})
	})
	var w *lauf
	fertig := t.warte(20*time.Second, func() bool {
		w = t.f.spieler.laufend()
		return w != nil && w.stand().Fehler != ""
	})
	time.Sleep(time.Second)
	h.mu.Lock()
	anfragen := strings.Join(h.anfragen, ", ")
	h.mu.Unlock()
	t.notiz(start == nil && fertig && anfragen == "", "Abspielliste statt Film: mpv lehnt ab, der fremde Server bekam nichts (%q, %s)", anfragen, t.standText(w))
	t.ui(t.f.spieler.stoppen)
}

// seiteWechseltUnterFilm: „Server wechseln" und Neuladen beenden den Film.
func (t *selbsttest) seiteWechseltUnterFilm(server string) {
	for _, f := range []struct{ was, wohin string }{{"Server wechseln", seitenAdresse}, {"Neu laden", server}} {
		t.laedt(server, "wechsel#/ich")
		t.abspielenKlicken()
		if _, ok := t.spieltAb(0.5, 30*time.Second); !t.notiz(ok, "%s: Film läuft", f.was) {
			continue
		}
		if f.wohin == seitenAdresse {
			t.ui(t.f.app.ServerWechseln)
		} else {
			t.skript(`location.reload()`)
		}
		t.notiz(t.warteGeladen(f.wohin), "%s während des Films lädt", f.was)
		var sichtbar uintptr
		weg := t.warte(5*time.Second, func() bool { return t.f.spieler.laufend() == nil })
		t.ui(func() { sichtbar, _, _ = pIsWindowVisible.Call(t.f.spieler.video) })
		t.notiz(weg && sichtbar == 0, "%s beendet den Film, statt ihn unter der Seite weiterlaufen zu lassen", f.was)
		t.ui(t.f.spieler.stoppen)
	}
}

// vieleStarts: mpv kommt jedes Mal in Gang (Lauf 153 im CI: einmal nicht).
func (t *selbsttest) vieleStarts(server string) {
	const mal = 12
	t.laedt(server, "starts#/ich")
	laengste, gestupst := time.Duration(0), 0
	for i := range mal {
		seit := time.Now()
		t.abspielenKlicken()
		w, ok := t.spieltAb(0.3, 30*time.Second)
		if !ok {
			t.notiz(false, "Start %d von %d kommt nicht in Gang (%s)", i+1, mal, t.standText(w))
			t.bildschirmWarte("23-start-haengt.png")
			t.ui(t.f.spieler.stoppen)
			return
		}
		laengste = max(laengste, time.Since(seit))
		gestupst += w.gestupst
		t.skript(`document.querySelector('[data-stop]')?.click()`)
		if !t.warte(6*time.Second, func() bool { return t.f.spieler.laufend() == nil }) {
			t.ui(t.f.spieler.stoppen)
		}
		time.Sleep(400 * time.Millisecond)
	}
	// Und bliebe mpv doch stehen: Der Handgriff von startPruefen (Sprung an
	// die Stelle, dann neu laden) bringt den Film nicht durcheinander.
	t.abspielenKlicken()
	w, ok := t.spieltAb(1, 30*time.Second)
	for range 2 {
		if ok {
			w.schicke(func(m *mpv) { w.laeuft = false; w.startPruefen(m) })
			time.Sleep(1200 * time.Millisecond)
			ok = t.warte(20*time.Second, func() bool { z := w.stand(); return z.Geladen && !z.Pausiert && z.Pos > 0.5 })
			p := w.stand().Pos
			time.Sleep(1200 * time.Millisecond)
			ok = ok && w.stand().Pos > p+0.5
		}
	}
	t.notiz(ok, "Nachhelfen beim Start: Film läuft weiter (%s)", t.standText(w))
	t.ui(t.f.spieler.stoppen)
	t.notiz(true, "%d Starts hintereinander, der längste %.1f s, nachgeholfen %d-mal", mal, laengste.Seconds(), gestupst)
}

// netzwechselMitFilm: Der Film hält an und läuft an derselben Stelle weiter.
func (t *selbsttest) netzwechselMitFilm(server string) {
	t.laedt(server, "netz#/ich")
	t.abspielenKlicken()
	w, ok := t.spieltAb(3, 30*time.Second)
	if !t.notiz(ok, "Netzwechsel: Film läuft") {
		return
	}
	t.ui(t.f.spieler.netzAnhalten)
	time.Sleep(1500 * time.Millisecond)
	t.srv.mu.Lock()
	strom := t.srv.strom
	t.srv.mu.Unlock()
	time.Sleep(2 * time.Second)
	t.srv.mu.Lock()
	still := t.srv.strom == strom
	t.srv.mu.Unlock()
	halt := w.stand().Pos
	t.ui(t.f.spieler.netzWeiter)
	t.notiz(still && t.warte(20*time.Second, func() bool { p := w.stand().Pos; return p > halt+0.5 && p < halt+15 }), "Netzwechsel: angehalten bei %.1f s ohne Anfrage, danach weiter (%.1f s)", halt, w.stand().Pos)
	t.ui(t.f.spieler.stoppen)
}

func (t *selbsttest) eintrag(item string) (DlAnsicht, bool) {
	liste, _ := t.f.app.liste.Kopie()
	if len(liste) != 1 {
		return DlAnsicht{}, false
	}
	p, ok := t.f.app.dl.Profil(liste[0].ID)
	if ok {
		for _, e := range t.f.app.dl.Liste(liste[0].ID, p).Eintraege {
			if e.ItemID == item {
				return e, true
			}
		}
	}
	return DlAnsicht{}, false
}

func (t *selbsttest) bestelle(item, stufe string) {
	t.skript(fmt.Sprintf(`lumenDesktop.downloads.laden({itemIds:[%q],stufe:%q,dringend:true}).catch(()=>{})`, item, stufe))
}

// dlAbspielen: auf der Seite Downloads auf „ansehen", sobald der Knopf da ist.
func (t *selbsttest) dlAbspielen(id string) {
	knopf := `document.querySelector('[data-dl-play="` + id + `"]')`
	t.warte(10*time.Second, func() bool { return t.frage(`!!`+knopf) == "true" })
	t.skript(knopf + `?.click()`)
}

// neustartBeimLaden: Bobcine geht mitten im Download zu und wieder auf —
// der Rest kommt, nicht die ganze Datei.
func (t *selbsttest) neustartBeimLaden(server string) {
	h := &haerteS
	h.mu.Lock()
	h.drossel = true
	h.mu.Unlock()
	t.laedt(server, "neustart#/ich")
	t.bestelle(film2, "original")
	if !t.notiz(t.warte(20*time.Second, func() bool { e, ok := t.eintrag(film2); return ok && e.Geladen > 200_000 }), "Download tropft") {
		return
	}
	alt := t.f.app.dl
	alt.Schluss()
	h.mu.Lock()
	h.drossel = false
	h.mu.Unlock()
	t.ui(func() {
		t.f.app.dl = neuerDownloadDienst(t.f.app.lokal)
		t.f.app.downloadsEinrichten()
	})
	liste, _ := t.f.app.liste.Kopie()
	e := DlEintrag{}
	for _, x := range t.f.app.dl.kat.Eintraege {
		if x.ItemID == film2 {
			e = *x
		}
	}
	t.notiz(len(liste) == 1 && e.Zustand == dlWartet && t.f.app.dl.geladen[e.ID][0] > 200_000, "nach dem Neustart: wartet, %d Bytes liegen schon da (%s)", t.f.app.dl.geladen[e.ID], e.Zustand)
	t.laedt(server, "wiederda#/ich")
	ok := t.warte(40*time.Second, func() bool { e, ok := t.eintrag(film2); return ok && e.Zustand == dlFertig })
	h.mu.Lock()
	bereiche := strings.Join(h.bereiche, " | ")
	letzter := ""
	if n := len(h.bereiche); n > 1 {
		letzter = h.bereiche[n-1]
	}
	h.mu.Unlock()
	t.notiz(ok && strings.HasPrefix(letzter, "bytes=") && letzter != "bytes=0-", "der Rest kommt nach dem Neustart (Bereiche: %s)", bereiche)
	if a, ok := t.eintrag(film2); ok && len(liste) == 1 {
		if _, pfade, err := t.f.app.dl.Offline(liste[0].ID, a.ID); err == nil {
			soll, _ := os.ReadFile(t.film)
			ist, _ := os.ReadFile(pfade[0])
			t.notiz(len(soll) > 0 && bytes.Equal(soll, ist), "Datei stimmt Byte für Byte, aus zwei Läufen zusammengesetzt")
		}
	}
}

// kleineFassung: Der Server rechnet erst, die App holt danach — und spielt.
func (t *selbsttest) kleineFassung(server string) {
	alt := dlNachfrage
	dlNachfrage = 2 * time.Second
	defer func() { dlNachfrage = alt }()
	t.laedt(server, "klein#/downloads")
	t.bestelle(film3, "480p")
	t.notiz(t.warte(20*time.Second, func() bool { e, ok := t.eintrag(film3); return ok && e.Zustand == dlVorbereitung }), "480p: Der Server bereitet vor")
	t.bildWarte("24-vorbereitung.png")
	ok := t.warte(120*time.Second, func() bool { e, ok := t.eintrag(film3); return ok && e.Zustand == dlFertig })
	e, _ := t.eintrag(film3)
	haerteS.mu.Lock()
	fehler, klein := haerteS.fehler, len(haerteS.klein)
	haerteS.mu.Unlock()
	if !t.notiz(ok && e.Groesse == int64(klein) && e.Stufe == "480p", "480p geladen: %d von %d Bytes (%s %s)", e.Geladen, klein, e.Zustand, fehler) {
		return
	}
	t.dlAbspielen(e.ID)
	w, laeuft := t.spieltAb(1, 30*time.Second)
	t.notiz(laeuft && len(w.auftrag.lokal) == 1, "480p spielt von der Platte (%s)", t.standText(w))
	t.ui(t.f.spieler.stoppen)
}

// kindOhneServer: Ein Kind mit Bildschirmzeit schaut einen Download, und
// der Server verschwindet wirklich. Niemand kann mehr sagen, ob noch
// Schauzeit ist — Schluss, auch auf der eingebauten Seite.
func (t *selbsttest) kindOhneServer(server string) {
	t.srv.mu.Lock()
	t.srv.kind = true
	t.srv.mu.Unlock()
	defer func() {
		t.srv.schalten(false)
		t.srv.mu.Lock()
		t.srv.kind = false
		t.srv.mu.Unlock()
	}()
	// Wie eine neue Anmeldung: Die App fragt den Server, wer das ist.
	t.ui(func() {
		liste, _ := t.f.app.liste.Kopie()
		t.f.app.dl.mu.Lock()
		if len(liste) == 1 {
			t.f.app.dl.sitzungBeenden(liste[0].ID)
		}
		t.f.app.dl.mu.Unlock()
	})
	t.laedt(server, "kind#/downloads")
	e, ok := t.eintrag(film2)
	if !t.notiz(ok && t.warte(10*time.Second, func() bool { return !t.f.app.dl.OhneServerErlaubt(e.ID) }), "Kind: Bildschirmzeit bekannt, ohne Server gesperrt") {
		return
	}
	t.dlAbspielen(e.ID)
	w, laeuft := t.spieltAb(2, 30*time.Second)
	if !t.notiz(laeuft && len(w.auftrag.lokal) == 1, "Kind: Download läuft, solange der Server da ist (%s)", t.standText(w)) {
		return
	}
	t.srv.schalten(true)
	seit := time.Now()
	aus := t.warte(75*time.Second, func() bool { return t.f.spieler.laufend() == nil })
	log.Printf("Selbsttest: Kind: Player aus nach %.0f s", time.Since(seit).Seconds())
	t.notiz(aus && time.Since(seit) < 60*time.Second, "Kind: Server weg — der Film hört nach %.0f s auf", time.Since(seit).Seconds())
	time.Sleep(800 * time.Millisecond)
	t.notiz(t.frage(`!!document.querySelector('.bz-schluss')`) == "true", "Kind: Die Seite sagt, warum")
	t.bildWarte("25-kind-ohne-server.png")
	// Noch einmal versuchen: aus der Web-App und auf der eingebauten Seite.
	t.skript(`document.querySelector('[data-bz-ok]')?.click()`)
	t.ui(func() { t.f.Navigieren(server + "/?kindweg") })
	if t.notiz(t.warteGeladen(seitenAdresse+"?fehler="), "Kind: ohne Server die eingebaute Seite") {
		time.Sleep(1500 * time.Millisecond)
		t.notiz(t.frage(`(()=>{const k=document.querySelector('[data-dl-play="`+e.ID+`"]');return k?k.disabled:'fehlt'})()`) == "true", "Kind: dort lässt sich der Download nicht starten")
		t.bildWarte("26-kind-eingebaute-seite.png")
		t.skript(`frage('dlSpielen',{id:S.aktiv,eintrag:'` + e.ID + `'}).catch(()=>{})`)
		time.Sleep(1500 * time.Millisecond)
		t.notiz(t.f.spieler.laufend() == nil, "Kind: auch nicht über die Brücke")
	}
	t.srv.schalten(false)
	t.skript(`document.getElementById('erneut')?.click()`)
	t.warteGeladen(server)
}
