// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Selbsttest der Downloads (downloads.go): Die echte Web-App bestellt den
// Testfilm, die Verbindung reisst einmal mitten drin, die App lädt den Rest
// nach. Dann „antwortet" der Schein-Server nicht mehr: Bobcine landet auf der
// eingebauten Seite, spielt den Film von der Platte, merkt sich die Stelle —
// und meldet sie, sobald der Server wieder da ist.

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// downloadName: ein Name, wie ihn Windows nicht annimmt.
const downloadName = "..\\..\\Test: film? (2026).mkv"

// erreichbar: Ist der Server „aus", reisst jede Verbindung sofort ab.
func (s *scheinPlayer) erreichbar(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		aus := s.aus
		s.mu.Unlock()
		if aus {
			if hj, ok := w.(http.Hijacker); ok {
				if c, _, err := hj.Hijack(); err == nil {
					c.Close()
					return
				}
			}
			panic(http.ErrAbortHandler)
		}
		h.ServeHTTP(w, r)
	})
}

func (s *scheinPlayer) schalten(aus bool) {
	s.mu.Lock()
	s.aus = aus
	s.mu.Unlock()
}

// downloadAusliefern: die erste Anfrage bricht nach der Hälfte ab.
func (t *selbsttest) downloadAusliefern(w http.ResponseWriter, r *http.Request) {
	t.srv.mu.Lock()
	erste := len(t.srv.downloads) == 0
	t.srv.downloads = append(t.srv.downloads, r.Header.Get("Range"))
	t.srv.mu.Unlock()
	b, err := os.ReadFile(t.film)
	st, err2 := os.Stat(t.film)
	if err != nil || err2 != nil {
		http.Error(w, "weg", http.StatusGone)
		return
	}
	if erste {
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		w.Header().Set("Last-Modified", st.ModTime().UTC().Format(http.TimeFormat))
		w.Write(b[:len(b)/2])
		w.(http.Flusher).Flush()
		time.Sleep(300 * time.Millisecond)
		panic(http.ErrAbortHandler)
	}
	http.ServeContent(w, r, "", st.ModTime(), bytes.NewReader(b))
}

func (t *selbsttest) downloads(server string) {
	if t.film == "" || !mpvDa() {
		t.notiz(true, "ohne Testfilm oder libmpv — Downloads nicht geprüft")
		return
	}
	liste, _ := t.f.app.liste.Kopie()
	if !t.notiz(len(liste) == 1, "ein Server gemerkt") {
		return
	}
	id := liste[0].ID
	dl := t.f.app.dl
	stand := func() (DlAnsicht, bool) {
		p, ok := dl.Profil(id)
		if !ok {
			return DlAnsicht{}, false
		}
		l := dl.Liste(id, p)
		if len(l.Eintraege) != 1 {
			return DlAnsicht{}, false
		}
		return l.Eintraege[0], true
	}

	// Bestellen, wie ein Mensch: Titelseite, „Herunterladen".
	t.ui(func() { t.f.Navigieren(server + "/?laden#/titel/" + filmID) })
	if !t.notiz(t.warteGeladen(server+"/?laden"), "Titelseite geladen") {
		return
	}
	knopf := `document.querySelector('[data-dl-knopf="` + filmID + `"]')`
	t.notiz(t.warte(10*time.Second, func() bool { return t.frage(`!!`+knopf) == "true" }), "Knopf „Herunterladen“ auf der Titelseite")
	t.bildWarte("15-titelseite-herunterladen.png")
	t.skript(knopf + `?.click()`)
	t.notiz(t.warte(15*time.Second, func() bool { e, ok := stand(); return ok && (e.Geladen > 0 || e.Zustand == dlFertig) }), "Download begonnen")
	t.skript(`location.hash='#/downloads'`)
	time.Sleep(1200 * time.Millisecond)
	t.bildWarte("16-downloads.png")
	if !t.notiz(t.warte(60*time.Second, func() bool { e, ok := stand(); return ok && e.Zustand == dlFertig }), "Download fertig, trotz Abbruch mitten drin") {
		e, _ := stand()
		log.Printf("Selbsttest: Download steht auf %+v", e)
		return
	}
	e, _ := stand()
	t.srv.mu.Lock()
	bereiche, ohne := strings.Join(t.srv.downloads, " | "), t.srv.dlOhneKopf
	fortgesetzt := len(t.srv.downloads) == 2 && t.srv.downloads[0] == "" && strings.HasPrefix(t.srv.downloads[1], "bytes=") && t.srv.downloads[1] != "bytes=0-"
	t.srv.mu.Unlock()
	t.notiz(fortgesetzt && ohne == 0, "Rest nachgeladen, Token nur im Kopf (Bereiche: %s)", bereiche)
	_, pfade, err := dl.Offline(id, e.ID)
	if !t.notiz(err == nil && len(pfade) == 1, "Datei auf der Platte (%v)", err) {
		return
	}
	soll, _ := os.ReadFile(t.film)
	ist, _ := os.ReadFile(pfade[0])
	t.notiz(len(soll) > 0 && bytes.Equal(soll, ist), "Datei stimmt Byte für Byte (%d Bytes)", len(ist))
	im, err := filepath.Rel(dl.zielOrdner(), pfade[0])
	t.notiz(err == nil && filepath.IsLocal(im) && !strings.ContainsAny(filepath.Base(pfade[0]), `:?`), "Name vom Server entschärft: %s", filepath.Base(pfade[0]))
	kat, err := os.ReadFile(filepath.Join(t.f.app.lokal, "downloads.json"))
	t.notiz(err == nil && len(kat) > 0 && !bytes.Contains(kat, []byte(`"selbsttest"`)) && !bytes.Contains(kat, []byte("Bearer")), "downloads.json ohne Token (%d Bytes)", len(kat))
	time.Sleep(1200 * time.Millisecond)
	t.notiz(t.frage(`document.querySelectorAll('[data-dl-play]').length`) == "1", "Die Seite Downloads bietet den Film zum Abspielen an")
	t.bildWarte("17-downloads-fertig.png")

	// Der Server ist weg: Bobcine zeigt die eingebaute Seite mit dem Film.
	t.srv.schalten(true)
	defer t.srv.schalten(false)
	t.ui(func() { t.f.Navigieren(server + "/?weg") })
	if !t.notiz(t.warteGeladen(seitenAdresse+"?fehler="), "ohne Server: die eingebaute Seite") {
		return
	}
	play := `document.querySelector('[data-dl-play="` + e.ID + `"]')`
	t.notiz(t.warte(10*time.Second, func() bool { return t.frage(`!!`+play+`&&!`+play+`.disabled`) == "true" }), "Download auf der eingebauten Seite")
	t.bildWarte("18-ohne-server.png")

	t.skript(play + `?.click()`)
	var w *lauf
	ok := t.warte(30*time.Second, func() bool {
		w = t.f.spieler.laufend()
		return w != nil && w.stand().Geladen && w.stand().Pos > 1
	})
	if !t.notiz(ok && w.auftrag.ohneServer && len(w.auftrag.lokal) == 1, "mpv spielt den Download ohne Server (%s)", t.standText(w)) {
		t.bildschirmWarte("19-ohne-server-fehler.png")
		return
	}
	t.notiz(t.frage(`[!document.getElementById('player').hidden,!document.getElementById('pl-ton-huelle').hidden,!document.getElementById('pl-ut-huelle').hidden].join()`) == "true,true,true",
		"Bedienelemente mit Tonspur und Untertitel")
	t.skript(`plSpringen(25)`)
	t.notiz(t.warte(10*time.Second, func() bool { return w.stand().Pos >= 25 }), "gesprungen (%.1f s)", w.stand().Pos)
	t.skript(`plUmschalten()`)
	t.notiz(t.warte(5*time.Second, func() bool { return w.stand().Pausiert }), "Pause ohne Server")
	time.Sleep(time.Second)
	if img := t.bildschirmBild("19-ohne-server-player.png"); img != nil {
		anteil := t.bunterAnteil(img)
		t.notiz(anteil > 0.08, "Bild von mpv unter der eingebauten Seite (%.0f %% bunte Punkte)", anteil*100)
	}
	t.skript(`plSchliessen()`)
	t.notiz(t.warte(8*time.Second, func() bool { return t.f.spieler.laufend() == nil }), "Player geschlossen")
	time.Sleep(time.Second)
	e, _ = stand()
	t.notiz(e.StelleMs >= 25000 && e.StelleMs < 60000, "Stelle gemerkt (%d ms)", e.StelleMs)
	t.bildWarte("20-ohne-server-gemerkt.png")

	// Ein eigener Zielordner: gilt für neue, das Alte bleibt.
	if ziel, err := os.MkdirTemp("", "bobcine-ziel"); t.notiz(err == nil, "Zielordner angelegt") {
		defer os.RemoveAll(ziel)
		t.dlZiel = ziel
		t.skript(`document.getElementById('dl-ordner')?.click()`)
		t.notiz(t.warte(5*time.Second, func() bool { return strings.HasPrefix(dl.zielOrdner(), ziel) }), "Zielordner gewählt")
		_, _, err = dl.Offline(id, e.ID)
		t.notiz(err == nil, "Vorhandener Download bleibt, wo er ist")
		time.Sleep(600 * time.Millisecond)
		t.skript(`document.getElementById('dl-einst-block').scrollIntoView({block:'center'})`)
		time.Sleep(400 * time.Millisecond)
		t.bildWarte("21-zielordner.png")
		_ = dl.OrdnerSetzen("")
	}

	// Der Server ist wieder da: Der Stand geht hin.
	t.srv.mu.Lock()
	vorher := len(t.srv.staende)
	t.srv.mu.Unlock()
	t.srv.schalten(false)
	t.skript(`document.getElementById('erneut')?.click()`)
	t.notiz(t.warteGeladen(server), "„Erneut versuchen“ lädt die Web-App wieder")
	t.notiz(t.warte(80*time.Second, func() bool {
		t.srv.mu.Lock()
		defer t.srv.mu.Unlock()
		for _, s := range t.srv.staende[vorher:] {
			if s == fmt.Sprintf("%d/%d", e.StelleMs, e.DauerMs) {
				return true
			}
		}
		return false
	}), "Stelle nachgereicht (%s)", t.letzterStand())

	// Löschen in der Web-App: Die Datei ist weg.
	t.skript(`location.hash='#/downloads'`)
	time.Sleep(2 * time.Second)
	t.skript(`document.querySelector('[data-dl-weg]')?.click()`)
	time.Sleep(700 * time.Millisecond)
	t.bildWarte("22-download-loeschen.png")
	t.skript(`document.querySelector('dialog.rueckfrage button[value="ja"]')?.click()`)
	t.notiz(t.warte(8*time.Second, func() bool { _, err := os.Stat(pfade[0]); return os.IsNotExist(err) }), "Download gelöscht, Datei weg")
}
