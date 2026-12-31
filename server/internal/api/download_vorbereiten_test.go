// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/store"
)

// ------------------------------------------------------------ Hilfen

// dlAttrappe ersetzt FFmpeg: meldet den Start, wartet auf „weiter" und
// schreibt dann ein paar Bytes. So braucht der Test kein FFmpeg — wie die
// Ersatz-Werkzeuge der übrigen Umwandlungstests.
type dlAttrappe struct {
	gestartet chan string
	weiter    chan struct{}
	fehler    atomic.Bool
}

func dlMitAttrappe(t *testing.T, h *harness) *dlAttrappe {
	t.Helper()
	at := &dlAttrappe{gestartet: make(chan string, 16), weiter: make(chan struct{}, 16)}
	h.api.vorbereitet.umwandeln = func(ctx context.Context, a *dlAuftrag, f *store.MediaFile, ziel string, fort func(float64)) error {
		at.gestartet <- a.ID
		fort(0.42)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-at.weiter:
		}
		if at.fehler.Load() {
			return fmt.Errorf("kaputt: %s", f.Path)
		}
		return os.WriteFile(ziel, []byte("vorbereitete-datei-"+a.Stufe.ID), 0o600)
	}
	return at
}

func (at *dlAttrappe) startErwarten(t *testing.T) string {
	t.Helper()
	select {
	case id := <-at.gestartet:
		return id
	case <-time.After(10 * time.Second):
		t.Fatal("kein Lauf gestartet")
	}
	return ""
}

func (at *dlAttrappe) keinStart(t *testing.T) {
	t.Helper()
	select {
	case id := <-at.gestartet:
		t.Fatalf("unerwartet gestartet: %s", id)
	case <-time.After(150 * time.Millisecond):
	}
}

// dlUhr stellt die Uhr des Servers.
func dlUhr(h *harness, start time.Time) *atomic.Int64 {
	var jetzt atomic.Int64
	jetzt.Store(start.UnixNano())
	h.api.jetzt = func() time.Time { return time.Unix(0, jetzt.Load()) }
	return &jetzt
}

func dlAnlegenTest(t *testing.T, h *harness, tok, fileID, stufe string, dringend bool) (int, dlAnsicht, string) {
	t.Helper()
	body := fmt.Sprintf(`{"fileId":%q,"stufe":%q,"dringend":%v,"codecs":["h264"],"container":"mp4"}`, fileID, stufe, dringend)
	resp, raw := h.do("POST", "/api/v1/downloads", body, tok)
	var an dlAnsicht
	_ = json.Unmarshal(raw, &an)
	return resp.StatusCode, an, string(raw)
}

func dlLesen(t *testing.T, h *harness, tok, id string) (int, dlAnsicht) {
	t.Helper()
	resp, raw := h.do("GET", "/api/v1/downloads/"+id, "", tok)
	var an dlAnsicht
	_ = json.Unmarshal(raw, &an)
	return resp.StatusCode, an
}

func dlZustand(t *testing.T, h *harness, tok, id, zustand string) dlAnsicht {
	t.Helper()
	var an dlAnsicht
	bisWahr(t, "Zustand "+zustand, func() bool {
		_, an = dlLesen(t, h, tok, id)
		return an.Zustand == zustand
	})
	return an
}

// ------------------------------------------------------------ Stufen

func TestDownloadStufenNurBisOriginal(t *testing.T) {
	ids := func(f *store.MediaFile) string {
		var l []string
		for _, s := range downloadStufen(f) {
			l = append(l, s.ID)
		}
		return strings.Join(l, ",")
	}
	for _, fall := range []struct {
		name string
		f    store.MediaFile
		soll string
	}{
		{"4K", store.MediaFile{Width: 3840, Height: 2160, Bitrate: 40_000_000, DurationMS: 60_000}, "original,1080p,720p,480p"},
		{"1080p hohe Rate", store.MediaFile{Width: 1920, Height: 1080, Bitrate: 20_000_000, DurationMS: 60_000}, "original,1080p,720p,480p"},
		{"1080p schon klein", store.MediaFile{Width: 1920, Height: 1080, Bitrate: 8_000_000, DurationMS: 60_000}, "original,720p,480p"},
		{"Breitbild 1920×800", store.MediaFile{Width: 1920, Height: 800, Bitrate: 12_000_000, DurationMS: 60_000}, "original,1080p,720p,480p"},
		{"720p", store.MediaFile{Width: 1280, Height: 720, Bitrate: 5_000_000, DurationMS: 60_000}, "original,720p,480p"},
		{"DVD", store.MediaFile{Width: 720, Height: 576, Bitrate: 5_000_000, DurationMS: 60_000}, "original,480p"},
		{"winzig", store.MediaFile{Width: 320, Height: 240, Bitrate: 500_000, DurationMS: 60_000}, "original"},
		{"unbekannt", store.MediaFile{DurationMS: 60_000}, "original"},
	} {
		if got := ids(&fall.f); got != fall.soll {
			t.Errorf("%s: %s, erwartet %s", fall.name, got, fall.soll)
		}
	}
	// Schätzung: 720p H.264 (4 Mbit/s) + eine Tonspur, eine Minute.
	f := store.MediaFile{Width: 1920, Height: 1080, Bitrate: 20_000_000, DurationMS: 60_000}
	for _, s := range downloadStufen(&f) {
		if s.ID == "720p" && (s.Groesse != int64(4_160_000)*60/8 || s.GroesseHEVC >= s.Groesse) {
			t.Errorf("Schätzung 720p: %+v", s)
		}
	}
	if dlStufeWaehlen(&store.MediaFile{Width: 1280, Height: 720, Bitrate: 5_000_000}, "1080p") != nil {
		t.Error("eine Stufe über dem Original darf es nicht geben")
	}
}

func TestDownloadInfoNenntStufen(t *testing.T) {
	h := newHarness(t)
	itemID, _ := dlFilm(h, "Nordlicht", 1)
	_, raw := h.do("GET", "/api/v1/items/"+itemID+"/download/info", "", h.tok)
	if !strings.Contains(string(raw), `"stufen":[{"id":"original"`) || !strings.Contains(string(raw), `"id":"720p"`) ||
		strings.Contains(string(raw), `"id":"1080p"`) || !strings.Contains(string(raw), `"vorbereiten":`) {
		t.Fatalf("info: %s", raw)
	}
}

// ------------------------------------------------------------ Reihenfolge

func TestDownloadReihenfolgeDringendVorHatZeit(t *testing.T) {
	a := &dlAuftrag{ID: "a", nr: 1, zustand: dlWartet}                 // hat Zeit, zuerst angelegt
	b := &dlAuftrag{ID: "b", nr: 2, zustand: dlWartet, Dringend: true} // dringend
	c := &dlAuftrag{ID: "c", nr: 3, zustand: dlWartet, Dringend: true}
	d := &dlAuftrag{ID: "d", nr: 4, zustand: dlWartet}
	liste := []*dlAuftrag{d, c, b, a}
	if n := dlNaechster(liste, false, false); n != b {
		t.Fatalf("tagsüber: %v", n)
	}
	if n := dlNaechster(liste, true, false); n != b {
		t.Fatalf("nachts kommt dringend trotzdem zuerst: %v", n)
	}
	b.zustand, c.zustand = dlLaeuft, dlFertig
	if n := dlNaechster(liste, false, false); n != nil {
		t.Fatalf("tagsüber startet „hat Zeit“ nicht: %v", n)
	}
	if n := dlNaechster(liste, true, false); n != a {
		t.Fatalf("nachts der älteste „hat Zeit“: %v", n)
	}
	if n := dlNaechster(liste, true, true); n != nil {
		t.Fatalf("nachts nur einer zugleich: %v", n)
	}
	b.zustand, c.zustand = dlWartet, dlWartet
	w := dlWarteschlange(liste)
	if len(w) != 4 || w[0] != b || w[1] != c || w[2] != a || w[3] != d {
		t.Fatalf("Warteschlange: %v %v %v %v", w[0].ID, w[1].ID, w[2].ID, w[3].ID)
	}
	nacht := dlNaechsteNacht(time.Date(2026, 3, 4, 14, 0, 0, 0, time.Local))
	if nacht != time.Date(2026, 3, 5, dlNachtVon, 0, 0, 0, time.Local) {
		t.Fatalf("nächste Nacht: %v", nacht)
	}
	if n := dlNaechsteNacht(time.Date(2026, 3, 4, 0, 30, 0, 0, time.Local)); n.Day() != 4 {
		t.Fatalf("kurz nach Mitternacht: %v", n)
	}
}

// Am Server: tagsüber wartet „hat Zeit“ (mit einem Wecker auf die Nacht),
// dringend läuft sofort; bei voller Grenze kommt nach einem dringenden der
// nächste dringende vor dem älteren „hat Zeit“.
func TestDownloadWarteschlangeAmServer(t *testing.T) {
	t.Setenv("BOBCINE_MAX_UMWANDLUNGEN", "1")
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	uhr := dlUhr(h, time.Date(2026, 3, 4, 14, 0, 0, 0, time.Local))
	_, f1 := dlFilm(h, "Eins", 1)
	_, f2 := dlFilm(h, "Zwei", 1)
	_, f3 := dlFilm(h, "Drei", 1)

	code, hz, raw := dlAnlegenTest(t, h, h.tok, f1, "720p", false)
	if code != http.StatusAccepted || hz.Zustand != dlWartet || hz.NachtAb == nil || hz.NachtAb.Hour() != dlNachtVon {
		t.Fatalf("hat Zeit: %d %s", code, raw)
	}
	at.keinStart(t)
	_, adm := h.do("GET", "/api/v1/admin/downloads", "", h.tok)
	if !strings.Contains(string(adm), `"wartenHatZeit":1`) || strings.Contains(string(adm), `"naechsteNacht":null`) {
		t.Fatalf("Verwaltung: %s", adm)
	}

	_, d1, _ := dlAnlegenTest(t, h, h.tok, f2, "720p", true)
	if id := at.startErwarten(t); id != d1.ID {
		t.Fatalf("gestartet %s, erwartet %s", id, d1.ID)
	}
	_, d2, _ := dlAnlegenTest(t, h, h.tok, f3, "480p", true)
	at.keinStart(t) // Grenze 1: wartet
	if _, an := dlLesen(t, h, h.tok, d2.ID); an.Zustand != dlWartet || an.Platz != 1 {
		t.Fatalf("zweiter dringender: %+v", an)
	}
	if _, an := dlLesen(t, h, h.tok, hz.ID); an.Platz != 2 {
		t.Fatalf("hat Zeit sollte hinten stehen: %+v", an)
	}
	if _, an := dlLesen(t, h, h.tok, d1.ID); an.Zustand != dlLaeuft || an.Prozent != 42 {
		t.Fatalf("Fortschritt: %+v", an)
	}

	// Nacht. Der erste dringende wird fertig: dran ist der zweite dringende.
	uhr.Store(time.Date(2026, 3, 5, 2, 0, 0, 0, time.Local).UnixNano())
	at.weiter <- struct{}{}
	if id := at.startErwarten(t); id != d2.ID {
		t.Fatalf("nach dem ersten: %s, erwartet den dringenden %s", id, d2.ID)
	}
	at.weiter <- struct{}{}
	if id := at.startErwarten(t); id != hz.ID {
		t.Fatalf("danach „hat Zeit“: %s", id)
	}
	at.weiter <- struct{}{}
	dlZustand(t, h, h.tok, hz.ID, dlFertig)
}

// ------------------------------------------------------------ Ablauf

func TestDownloadVorbereitenUndAbholen(t *testing.T) {
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	itemID, fileID := dlFilm(h, "Nordlicht", 1)
	code, an, raw := dlAnlegenTest(t, h, h.tok, fileID, "480p", true)
	if code != http.StatusAccepted || an.ItemID != itemID || an.Titel != "Nordlicht" || an.Codec != "h264" {
		t.Fatalf("anlegen: %d %s", code, raw)
	}
	// Derselbe Wunsch noch einmal: derselbe Auftrag.
	if _, zwei, _ := dlAnlegenTest(t, h, h.tok, fileID, "480p", true); zwei.ID != an.ID {
		t.Fatalf("doppelt angelegt: %s / %s", an.ID, zwei.ID)
	}
	at.startErwarten(t)
	if code, _, _ := dlAnlegenTest(t, h, h.tok, fileID, "1080p", true); code != http.StatusBadRequest {
		t.Fatalf("1080p aus 1080p mit 8 Mbit/s: %d", code)
	}
	if code, _, _ := dlAnlegenTest(t, h, h.tok, fileID, "original", true); code != http.StatusBadRequest {
		t.Fatalf("original geht über den gewöhnlichen Download: %d", code)
	}
	at.weiter <- struct{}{}
	an = dlZustand(t, h, h.tok, an.ID, dlFertig)
	if an.Adresse == "" || an.Prozent != 100 || an.Ablauf == nil || an.Dateiname != "Nordlicht (480p).mp4" {
		t.Fatalf("fertig: %+v", an)
	}
	resp, body := h.do("GET", an.Adresse, "", h.tok)
	if resp.StatusCode != 200 || string(body) != "vorbereitete-datei-480p" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "Nordlicht (480p).mp4") {
		t.Fatalf("abholen: %d %q %q", resp.StatusCode, body, resp.Header.Get("Content-Disposition"))
	}
	// Ganz abgeholt: nur noch kurz da.
	_, an = dlLesen(t, h, h.tok, an.ID)
	if an.Ablauf == nil || time.Until(*an.Ablauf) > dlNachAbholen+time.Minute {
		t.Fatalf("Frist nach dem Abholen: %v", an.Ablauf)
	}
	// Mit Medienschlüssel statt Kopfzeile, wie es die Apps tun.
	_, kraw := h.do("GET", "/api/v1/me/media-key", "", h.tok)
	var key struct{ Key string }
	_ = json.Unmarshal(kraw, &key)
	if r2, _ := h.do("GET", an.Adresse+"?key="+key.Key, "", ""); r2.StatusCode != 200 {
		t.Fatalf("mit Medienschlüssel: %d", r2.StatusCode)
	}
	// Löschen räumt die Datei weg.
	pfad := h.api.vorbereitet.nach[an.ID].pfad
	if r, _ := h.do("DELETE", "/api/v1/downloads/"+an.ID, "", h.tok); r.StatusCode != http.StatusNoContent {
		t.Fatalf("löschen: %d", r.StatusCode)
	}
	if _, err := os.Stat(pfad); !os.IsNotExist(err) {
		t.Fatal("die Datei liegt nach dem Löschen noch da")
	}
	if r, _ := h.do("GET", an.Adresse, "", h.tok); r.StatusCode != http.StatusNotFound {
		t.Fatalf("nach dem Löschen: %d", r.StatusCode)
	}
}

func TestDownloadAbbrechenWaehrendDesLaufs(t *testing.T) {
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	_, fileID := dlFilm(h, "Nordlicht", 1)
	_, an, _ := dlAnlegenTest(t, h, h.tok, fileID, "720p", true)
	at.startErwarten(t)
	if r, _ := h.do("DELETE", "/api/v1/downloads/"+an.ID, "", h.tok); r.StatusCode != http.StatusNoContent {
		t.Fatalf("abbrechen: %d", r.StatusCode)
	}
	bisWahr(t, "Lauf beendet", func() bool { return h.api.dlLaufend() == 0 })
	if code, _ := dlLesen(t, h, h.tok, an.ID); code != http.StatusNotFound {
		t.Fatalf("abgebrochen und doch noch da: %d", code)
	}
	eintraege, _ := os.ReadDir(h.api.vorbereitet.ordner)
	if len(eintraege) != 0 {
		t.Fatalf("Reste im Ordner: %v", eintraege)
	}
}

// ------------------------------------------------------------ Rechte

func TestDownloadNurEigenesProfil(t *testing.T) {
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	_, fileID := dlFilm(h, "Geheimer Film", 1)
	gast := h.gast("Mara", false, h.lib.ID)

	_, mein, _ := dlAnlegenTest(t, h, h.tok, fileID, "720p", true)
	at.startErwarten(t)
	at.weiter <- struct{}{}
	mein = dlZustand(t, h, h.tok, mein.ID, dlFertig)

	// Der Gast sieht ihn nicht, kann ihn nicht holen und nicht löschen.
	_, raw := h.do("GET", "/api/v1/downloads", "", gast)
	if strings.Contains(string(raw), mein.ID) || strings.Contains(string(raw), "Geheim") {
		t.Fatalf("Liste des Gasts zeigt fremde Aufträge: %s", raw)
	}
	if code, _ := dlLesen(t, h, gast, mein.ID); code != http.StatusNotFound {
		t.Fatalf("fremder Auftrag: %d", code)
	}
	if r, _ := h.do("GET", mein.Adresse, "", gast); r.StatusCode != http.StatusNotFound {
		t.Fatalf("fremde Datei: %d", r.StatusCode)
	}
	h.do("DELETE", "/api/v1/downloads/"+mein.ID, "", gast)
	if code, _ := dlLesen(t, h, h.tok, mein.ID); code != http.StatusOK {
		t.Fatalf("der Gast hat einen fremden Auftrag gelöscht: %d", code)
	}

	// Der Gast legt selbst einen an; der Besitzer sieht ihn nicht.
	_, seiner, raw2 := dlAnlegenTest(t, h, gast, fileID, "480p", true)
	if seiner.ID == "" {
		t.Fatalf("Gast anlegen: %s", raw2)
	}
	at.startErwarten(t)
	at.weiter <- struct{}{}
	seiner = dlZustand(t, h, gast, seiner.ID, dlFertig)
	_, raw = h.do("GET", "/api/v1/downloads", "", h.tok)
	if strings.Contains(string(raw), seiner.ID) {
		t.Fatalf("der Besitzer sieht den Auftrag des Gasts: %s", raw)
	}

	// Titel nicht mehr sichtbar: weg aus der Liste, nicht mehr abholbar.
	accs, _ := h.st.Accounts(t.Context())
	for _, a := range accs {
		if a.Name == "Mara" {
			if err := h.st.SetGrants(t.Context(), a.ID, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, raw = h.do("GET", "/api/v1/downloads", "", gast)
	if strings.Contains(string(raw), seiner.ID) {
		t.Fatalf("nicht mehr sichtbarer Titel steht noch in der Liste: %s", raw)
	}
	if r, _ := h.do("GET", seiner.Adresse, "", gast); r.StatusCode != http.StatusNotFound {
		t.Fatalf("nicht mehr sichtbarer Titel ist noch abholbar: %d", r.StatusCode)
	}
	if code, _, _ := dlAnlegenTest(t, h, gast, fileID, "720p", true); code != http.StatusNotFound {
		t.Fatalf("Anlegen für einen unsichtbaren Titel: %d", code)
	}
}

func TestDownloadVorbereitenOhneRecht(t *testing.T) {
	h := newHarness(t)
	dlMitAttrappe(t, h)
	_, fileID := dlFilm(h, "Nordlicht", 1)
	ohne := h.gast("Ohne", false, h.lib.ID)
	accs, _ := h.st.Accounts(t.Context())
	for _, a := range accs {
		if a.Name == "Ohne" {
			lim, _ := h.st.Limits(t.Context(), a.ID)
			lim.AllowDownload = false
			_ = h.st.SetLimits(t.Context(), a.ID, lim)
		}
	}
	if code, _, raw := dlAnlegenTest(t, h, ohne, fileID, "720p", true); code != http.StatusForbidden || !strings.Contains(raw, "kein_download") {
		t.Fatalf("ohne Recht: %d %s", code, raw)
	}
}

// ------------------------------------------------------------ Verwaltung

// Die Verwaltung sieht Zahlen — keinen Titel, kein Profil, keine Kennung.
// Und das Protokoll nennt auch beim Scheitern keinen Titel.
func TestDownloadVerwaltungAnonym(t *testing.T) {
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	_, fileID := dlFilm(h, "Sehr Privater Film", 1)
	gast := h.gast("Mara", false, h.lib.ID)
	_, an, _ := dlAnlegenTest(t, h, gast, fileID, "720p", true)
	at.startErwarten(t)

	resp, raw := h.do("GET", "/api/v1/admin/downloads", "", h.tok)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"laufend":1`) {
		t.Fatalf("Verwaltung: %d %s", resp.StatusCode, raw)
	}
	for _, leck := range []string{"Privat", "Film", "Mara", an.ID, fileID, an.ItemID, ".mkv", ".mp4", "720p"} {
		if strings.Contains(string(raw), leck) {
			t.Errorf("die Verwaltung verrät %q: %s", leck, raw)
		}
	}
	// Nicht für andere Profile.
	if r, _ := h.do("GET", "/api/v1/admin/downloads", "", gast); r.StatusCode != http.StatusNotFound {
		t.Errorf("Gast in der Verwaltung: %d", r.StatusCode)
	}

	at.fehler.Store(true)
	at.weiter <- struct{}{}
	fehl := dlZustand(t, h, gast, an.ID, dlFehler)
	if fehl.Fehler != "umwandlung_gescheitert" {
		t.Fatalf("Fehler: %+v", fehl)
	}
	bisWahr(t, "Scheitern im Protokoll", func() bool {
		log, _ := h.st.RecentLog(t.Context(), "", 100)
		for _, l := range log {
			if strings.Contains(l.Message, "Downloads gescheitert") {
				return true
			}
		}
		return false
	})
	log, _ := h.st.RecentLog(t.Context(), "", 100)
	for _, l := range log {
		if strings.Contains(l.Message, "Privat") || strings.Contains(l.Message, "Mara") || strings.Contains(l.Message, h.root) {
			t.Errorf("Protokoll verrät: %q", l.Message)
		}
	}
}

// ------------------------------------------------------------ Aufräumen

func TestDownloadAufraeumen(t *testing.T) {
	h := newHarness(t)
	// Reste eines früheren Laufs: TestVorbereiteteDownloadsBeimStartWeg.
	at := dlMitAttrappe(t, h)
	uhr := dlUhr(h, time.Now())
	_, fileID := dlFilm(h, "Nordlicht", 1)
	_, an, _ := dlAnlegenTest(t, h, h.tok, fileID, "720p", true)
	at.startErwarten(t)
	at.weiter <- struct{}{}
	dlZustand(t, h, h.tok, an.ID, dlFertig)
	pfad := h.api.vorbereitet.nach[an.ID].pfad
	if h.api.vorbereitet.weckerFrist == nil {
		t.Fatal("kein Wecker auf die Frist")
	}
	// Vor der Frist bleibt sie, danach ist sie weg.
	uhr.Store(time.Now().Add(dlFrist - time.Hour).UnixNano())
	h.api.dlAufraeumen()
	if code, _ := dlLesen(t, h, h.tok, an.ID); code != http.StatusOK {
		t.Fatal("vor der Frist weggeräumt")
	}
	uhr.Store(time.Now().Add(dlFrist + time.Minute).UnixNano())
	h.api.dlAufraeumen()
	if code, _ := dlLesen(t, h, h.tok, an.ID); code != http.StatusNotFound {
		t.Fatal("nach der Frist noch da")
	}
	if _, err := os.Stat(pfad); !os.IsNotExist(err) {
		t.Fatal("die Datei liegt nach der Frist noch da")
	}
	// Ohne Aufträge kein Wecker — nichts weckt die Platten.
	v := h.api.dlv()
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.weckerFrist != nil || v.weckerNacht != nil || v.weckerPlatz != nil {
		t.Fatal("im Leerlauf steht noch ein Wecker")
	}
}

func TestDownloadPlatzGrenze(t *testing.T) {
	h := newHarness(t)
	dlMitAttrappe(t, h)
	h.api.dlv().platz = 1 << 20 // 1 MB
	_, fileID := dlFilm(h, "Nordlicht", 1)
	if code, _, raw := dlAnlegenTest(t, h, h.tok, fileID, "480p", true); code != http.StatusInsufficientStorage || !strings.Contains(raw, "kein_platz") {
		t.Fatalf("über der Grenze: %d %s", code, raw)
	}
}

// ------------------------------------------------------------ mit FFmpeg

// Ein echter Lauf mit FFmpeg, falls es da ist: aus 720p wird 480p in MP4
// mit H.264 und AAC.
func TestDownloadMitFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ohne ffprobe")
	}
	h := newHarness(t)
	_, f := altFilm(t, h, "Klein", ".mkv", "-s", "1280x720", "-c:v", "libx264", "-preset", "ultrafast", "-b:v", "6M", "-c:a", "aac", "-shortest")
	f.Width, f.Height, f.Bitrate, f.VideoCodec = 1280, 720, 6_000_000, "h264"
	if err := h.st.UpsertFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	code, an, raw := dlAnlegenTest(t, h, h.tok, f.ID, "480p", true)
	if code != http.StatusAccepted {
		t.Fatalf("anlegen: %d %s", code, raw)
	}
	var fertig dlAnsicht
	ende := time.Now().Add(60 * time.Second)
	for time.Now().Before(ende) {
		_, fertig = dlLesen(t, h, h.tok, an.ID)
		if fertig.Zustand == dlFertig || fertig.Zustand == dlFehler {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if fertig.Zustand != dlFertig {
		t.Fatalf("nicht fertig: %+v", fertig)
	}
	resp, body := h.do("GET", fertig.Adresse, "", h.tok)
	if resp.StatusCode != 200 || len(body) < 1000 {
		t.Fatalf("abholen: %d %d", resp.StatusCode, len(body))
	}
	ziel := filepath.Join(t.TempDir(), "x.mp4")
	_ = os.WriteFile(ziel, body, 0o600)
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name,height", "-of", "csv=p=0", ziel).Output()
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); !strings.Contains(s, "h264,480") || !strings.Contains(s, "aac") {
		t.Fatalf("Ergebnis: %s", s)
	}
}

// dlFilm: wie h.film, aber mit der Grösse, die zu Laufzeit und Bitrate
// passt (90 Minuten mit 8 Mbit/s) — sonst wäre jede Stufe „grösser als das
// Original" und würde nicht angeboten. Auf der Platte bleibt die kleine Datei.
func dlFilm(h *harness, name string, sizeMB int) (string, string) {
	h.t.Helper()
	itemID, fileID := h.film(name, sizeMB)
	f, err := h.st.File(h.t.Context(), fileID)
	if err != nil {
		h.t.Fatal(err)
	}
	f.SizeBytes = int64(f.Bitrate) * f.DurationMS / 1000 / 8
	if err := h.st.UpsertFile(h.t.Context(), f); err != nil {
		h.t.Fatal(err)
	}
	return itemID, fileID
}

// Wird die Platte mitten im Lauf voll, steht das als Grund da — nicht
// „umwandlung_gescheitert", als wäre der Film kaputt.
func TestDownloadPlatteVoll(t *testing.T) {
	h := newHarness(t)
	h.api.vorbereitet.umwandeln = func(context.Context, *dlAuftrag, *store.MediaFile, string, func(float64)) error {
		return fmt.Errorf("exit status 228: av_interleaved_write_frame(): No space left on device")
	}
	_, fileID := dlFilm(h, "Nordlicht", 1)
	_, an, _ := dlAnlegenTest(t, h, h.tok, fileID, "720p", true)
	if an = dlZustand(t, h, h.tok, an.ID, dlFehler); an.Fehler != "kein_platz" {
		t.Fatalf("Grund: %q", an.Fehler)
	}
}
