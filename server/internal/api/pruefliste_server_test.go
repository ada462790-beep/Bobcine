// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/scan"
	"bobcine/internal/store"
	"bobcine/internal/stream"
)

// mitKopf schickt eine Anfrage mit zusätzlichen Köpfen.
func (h *harness) mitKopf(method, path, tok string, koepfe map[string]string) int {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.srv.URL+path, nil)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	for k, v := range koepfe {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp.StatusCode
}

// „Genau diese Datei anspielen" ist eine Verwaltungsansicht: Sie gilt nur
// mit offener Verwaltungssperre und nicht auf Handy, Tablet, Fernseher.
func TestDateiAnspielenNurMitOffenerVerwaltung(t *testing.T) {
	h := newHarness(t)
	_, fid := h.film("Anspielfilm", 1)
	weg := "/api/v1/stream/" + fid + "/anspielen.mp4"

	resp, raw := h.do("PUT", "/api/v1/admin/lock", `{"kind":"pin","secret":"2468"}`, h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("Sperre setzen: %d %s", resp.StatusCode, raw)
	}
	var tokAntwort struct{ Token string }
	_ = json.Unmarshal(raw, &tokAntwort)
	defer sperre.schliessen(h.ownerID())

	if c := h.mitKopf("GET", weg, h.tok, nil); c != http.StatusLocked {
		t.Fatalf("gesperrt angespielt: %d", c)
	}
	if c := h.mitKopf("GET", weg+"?verwaltung=falsch", h.tok, nil); c != http.StatusLocked {
		t.Fatalf("mit falschem Token angespielt: %d", c)
	}
	// Entsperrt — im Kopf oder (für <video>) in der Adresse — kommt man an
	// der Sperre vorbei (was dann kommt, hängt an FFmpeg).
	if tokAntwort.Token == "" {
		resp, raw = h.do("POST", "/api/v1/admin/unlock", `{"code":"2468"}`, h.tok)
		_ = json.Unmarshal(raw, &tokAntwort)
	}
	// Ticket für die Adresse: nur über die offene Verwaltung zu haben.
	ticketHolen := func(fileID string, kopf map[string]string) (int, string) {
		req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/admin/files/"+fileID+"/anspielen", nil)
		req.Header.Set("Authorization", "Bearer "+h.tok)
		for k, v := range kopf {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct{ Ticket string }
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out.Ticket
	}
	if c, _ := ticketHolen(fid, nil); c != http.StatusLocked {
		t.Fatalf("Ticket ohne offene Verwaltung: %d", c)
	}
	c, ticket := ticketHolen(fid, map[string]string{kopfVerwaltung: tokAntwort.Token})
	if c != 200 || ticket == "" {
		t.Fatalf("Ticket: %d", c)
	}
	for _, c := range []int{
		h.mitKopf("GET", weg, h.tok, map[string]string{kopfVerwaltung: tokAntwort.Token}),
		h.mitKopf("GET", weg+"?anspielen="+ticket, h.tok, nil),
	} {
		if c == http.StatusLocked || c == http.StatusNotFound || c == http.StatusForbidden {
			t.Fatalf("entsperrt abgewiesen: %d", c)
		}
	}
	// Das Token der Verwaltung in der Adresse öffnet nichts mehr.
	if c := h.mitKopf("GET", weg+"?verwaltung="+tokAntwort.Token, h.tok, nil); c != http.StatusLocked {
		t.Fatalf("?verwaltung= in der Adresse: %d", c)
	}
	// Das Ticket gilt nur für diese Datei …
	_, andere := h.film("Anderer Film", 1)
	if c := h.mitKopf("GET", "/api/v1/stream/"+andere+"/anspielen.mp4?anspielen="+ticket, h.tok, nil); c != http.StatusNotFound {
		t.Fatalf("Ticket für eine andere Datei: %d", c)
	}
	// … und nur kurz.
	anspielen.mu.Lock()
	anspielen.nach[ticket].bis = time.Now().Add(-time.Second)
	anspielen.mu.Unlock()
	if c := h.mitKopf("GET", weg+"?anspielen="+ticket, h.tok, nil); c != http.StatusNotFound {
		t.Fatalf("abgelaufenes Ticket: %d", c)
	}

	// Derselbe Besitzer auf dem Fernseher: keine Verwaltung, auch nicht so.
	resp, raw = h.do("POST", "/api/v1/unlock",
		`{"name":"Alex","secret":"einsehrgutespasswort","deviceName":"TV","deviceKind":"tv"}`, "")
	var tv struct{ Token string }
	_ = json.Unmarshal(raw, &tv)
	if resp.StatusCode != 200 || tv.Token == "" {
		t.Fatalf("TV anmelden: %d %s", resp.StatusCode, raw)
	}
	if c := h.mitKopf("GET", weg, tv.Token, map[string]string{kopfVerwaltung: tokAntwort.Token}); c != http.StatusForbidden {
		t.Fatalf("vom Fernseher angespielt: %d", c)
	}
	// Auch nicht mit einem Ticket eines anderen Kontos oder vom Fernseher.
	_, ticket = ticketHolen(fid, map[string]string{kopfVerwaltung: tokAntwort.Token})
	if c := h.mitKopf("GET", weg+"?anspielen="+ticket, tv.Token, nil); c != http.StatusForbidden {
		t.Fatalf("Ticket vom Fernseher: %d", c)
	}
	// Und wer nicht verwaltet, erfährt nicht einmal, dass es das gibt.
	gast := h.gast("Gast", false, h.lib.ID)
	if c := h.mitKopf("GET", weg, gast, nil); c != http.StatusNotFound {
		t.Fatalf("Gast: %d", c)
	}
	if c := h.mitKopf("GET", weg+"?anspielen="+ticket, gast, nil); c != http.StatusNotFound {
		t.Fatalf("Gast mit fremdem Ticket: %d", c)
	}
}

// Standard-Fassung setzen und fremde Wünsche löschen sind Verwaltung.
func TestFassungUndFremdeWuenscheNurVerwaltung(t *testing.T) {
	h := newHarness(t)
	id, fid := h.film("Zweifassung", 1)
	gast := h.gast("Gast", false, h.lib.ID)
	if resp, _ := h.do("PUT", "/api/v1/admin/items/"+id+"/fassung", fmt.Sprintf(`{"fileId":%q}`, fid), gast); resp.StatusCode != 404 {
		t.Fatalf("Gast setzt Standard-Fassung: %d", resp.StatusCode)
	}
	resp, raw := h.do("POST", "/api/v1/wishes", `{"title":"Ein Wunsch","year":2001}`, h.tok)
	var w struct{ ID string }
	_ = json.Unmarshal(raw, &w)
	if resp.StatusCode/100 != 2 || w.ID == "" {
		t.Fatalf("Wunsch anlegen: %d %s", resp.StatusCode, raw)
	}
	if resp, _ := h.do("DELETE", "/api/v1/wishes/"+w.ID, "", gast); resp.StatusCode != 404 {
		t.Fatalf("Gast löscht fremden Wunsch: %d", resp.StatusCode)
	}
	if resp, _ := h.do("DELETE", "/api/v1/admin/wishes/"+w.ID, "", gast); resp.StatusCode != 404 {
		t.Fatalf("Gast löscht über die Verwaltung: %d", resp.StatusCode)
	}
}

// Ohne gewählte Standard-Fassung kommt für ein Gerät, das seine
// Fähigkeiten meldet, die Fassung zuerst, die ohne Umwandeln läuft.
func TestDirektSpielbareFassungZuerst(t *testing.T) {
	h := newHarness(t)
	id, fHD := h.film("Fassungsfilm", 1)
	p := filepath.Join(h.root, "Fassungsfilm 4K.mkv")
	if err := os.WriteFile(p, make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	uhd := &store.MediaFile{ItemID: id, Path: p, SizeBytes: 1024, Container: "mkv", VideoCodec: "hevc",
		Width: 3840, Height: 2160, Bitrate: 8_000_000, DurationMS: 5_400_000}
	if err := h.st.UpsertFile(t.Context(), uhd); err != nil {
		t.Fatal(err)
	}
	erste := func(abfrage, tok string) string {
		t.Helper()
		resp, raw := h.do("GET", "/api/v1/items/"+id+abfrage, "", tok)
		if resp.StatusCode != 200 {
			t.Fatalf("Titel: %d %s", resp.StatusCode, raw)
		}
		var out struct{ Files []store.MediaFile }
		_ = json.Unmarshal(raw, &out)
		if len(out.Files) != 2 {
			t.Fatalf("Dateien: %d", len(out.Files))
		}
		return out.Files[0].ID
	}
	browser := "?codecs=h264&containers=mp4&audio=aac&maxHeight=2160"
	if got := erste("", h.tok); got != uhd.ID {
		t.Fatalf("ohne Angaben: zuerst %s, erwartet die höchste Auflösung", got)
	}
	if got := erste(browser, h.tok); got != fHD {
		t.Fatalf("Browser ohne HEVC: zuerst %s, erwartet H.264", got)
	}
	// Ein Gerät, das HEVC kann, bekommt weiter die beste.
	if got := erste("?codecs=h264,hevc&containers=mkv,mp4&audio=aac&maxHeight=2160&hdr=1", h.tok); got != uhd.ID {
		t.Fatalf("Gerät mit HEVC: zuerst %s", got)
	}
	// Die Standard-Fassung des Besitzers geht vor.
	if resp, raw := h.do("PUT", "/api/v1/admin/items/"+id+"/fassung", fmt.Sprintf(`{"fileId":%q}`, uhd.ID), h.tok); resp.StatusCode != 204 {
		t.Fatalf("Standard setzen: %d %s", resp.StatusCode, raw)
	}
	if got := erste(browser, h.tok); got != uhd.ID {
		t.Fatalf("Standard-Fassung übergangen: %s", got)
	}
	// Wählen darf jede Person: die andere Fassung ohne Verwaltung.
	gast := h.gast("Gast", false, h.lib.ID)
	if resp, raw := h.do("GET", "/api/v1/stream/"+fHD+"/plan"+browser, "", gast); resp.StatusCode != 200 {
		t.Fatalf("Gast wählt Fassung: %d %s", resp.StatusCode, raw)
	}
}

// Bewertungen: 1–10, 0 löscht, alles andere ist ein Fehler. Ältere Apps
// schicken weiter „stars" (1–5) — das zählt doppelt — und lesen „myRating"
// als Sterne.
func TestBewertungEinsBisZehn(t *testing.T) {
	h := newHarness(t)
	id, _ := h.film("Bewertungsfilm", 1)
	weg := "/api/v1/items/" + id + "/rating"
	if resp, _ := h.do("PUT", weg, `{"rating":7}`, h.tok); resp.StatusCode != 204 {
		t.Fatalf("7: %d", resp.StatusCode)
	}
	if r, _ := h.st.RatingsFor(t.Context(), h.ownerID(), []string{id}); r[id] != 7 {
		t.Fatalf("Bewertung 7: %v", r)
	}
	_, raw := h.do("GET", "/api/v1/items/"+id, "", h.tok)
	if !strings.Contains(string(raw), `"myRating10":7`) || !strings.Contains(string(raw), `"myRating":4`) {
		t.Fatalf("Titelseite: %s", raw)
	}
	// Ältere App: 4 Sterne → 8.
	if resp, _ := h.do("PUT", weg, `{"stars":4}`, h.tok); resp.StatusCode != 204 {
		t.Fatalf("4 Sterne: %d", resp.StatusCode)
	}
	if r, _ := h.st.RatingsFor(t.Context(), h.ownerID(), []string{id}); r[id] != 8 {
		t.Fatalf("4 Sterne: %v", r)
	}
	// Kommt beides, gilt „rating".
	if resp, _ := h.do("PUT", weg, `{"rating":3,"stars":5}`, h.tok); resp.StatusCode != 204 {
		t.Fatalf("beides: %d", resp.StatusCode)
	}
	if r, _ := h.st.RatingsFor(t.Context(), h.ownerID(), []string{id}); r[id] != 3 {
		t.Fatalf("beides: %v", r)
	}
	for _, roh := range []string{`{"rating":11}`, `{"rating":-1}`, `{"stars":6}`, `{"stars":-1}`, `{"stars":100}`} {
		if resp, _ := h.do("PUT", weg, roh, h.tok); resp.StatusCode != 400 {
			t.Fatalf("%s: %d", roh, resp.StatusCode)
		}
	}
	// Ohne „rating" und „stars" (etwa {} oder nur „shared"): ein Fehler,
	// kein stilles Löschen.
	for _, roh := range []string{`{}`, `{"shared":true}`, `{"stars":null}`, `{"rating":null}`} {
		resp, raw := h.do("PUT", weg, roh, h.tok)
		if resp.StatusCode != 400 {
			t.Fatalf("%s: %d", roh, resp.StatusCode)
		}
		if !strings.Contains(string(raw), "Eine Bewertung geht von 1 bis 10") {
			t.Fatalf("%s: Fehlertext %s", roh, raw)
		}
	}
	if r, _ := h.st.RatingsFor(t.Context(), h.ownerID(), []string{id}); r[id] != 3 {
		t.Fatalf("Bewertung nach ungültigen Werten: %v", r)
	}
	for _, loeschen := range []string{`{"rating":0}`, `{"stars":0}`} {
		_ = h.st.SetRating(t.Context(), h.ownerID(), id, 5, false)
		if resp, _ := h.do("PUT", weg, loeschen, h.tok); resp.StatusCode != 204 {
			t.Fatalf("löschen %s: %d", loeschen, resp.StatusCode)
		}
		if r, _ := h.st.RatingsFor(t.Context(), h.ownerID(), []string{id}); r[id] != 0 {
			t.Fatalf("nicht gelöscht %s: %v", loeschen, r)
		}
	}
}

// /setup meldet den Besitzer gleich als Verwalter.
func TestSetupMeldetBesitzerAlsAdmin(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ff := stream.NewFFmpeg("", "")
	tr, err := stream.NewTranscoder(ff, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tr.StopAll)
	mt, err := meta.NewResolver(st, t.TempDir(), meta.Config{})
	if err != nil {
		t.Fatal(err)
	}
	a := New(st, scan.New(st, nil), ff, tr, stream.NewLive(), mt, t.TempDir(),
		slog.New(slog.NewTextHandler(io.Discard, nil)), "test")
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	resp, err := http.Post(srv.URL+"/api/v1/setup", "application/json",
		strings.NewReader(`{"name":"Alex","password":"einsehrgutespasswort","deviceKind":"desktop"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Account struct {
			IsOwner, IsAdmin bool
		}
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 || !out.Account.IsOwner || !out.Account.IsAdmin {
		t.Fatalf("setup: %d %+v", resp.StatusCode, out)
	}
}

// Der Zähler der Übersicht: Stufen, und innerhalb von fünf Minuten fest.
func TestUebersichtZaehltGrob(t *testing.T) {
	for n, soll := range map[int]int{0: 0, 1: 1, 4: 1, 5: 5, 9: 5, 10: 10, 19: 10, 20: 20, 49: 20, 50: 50, 500: 50} {
		if got := lastStufeZahl(n); got != soll {
			t.Errorf("Stufe von %d: %d, erwartet %d", n, got, soll)
		}
	}

	h := newHarness(t)
	jetzt := time.Date(2026, 3, 1, 20, 0, 30, 0, time.Local)
	h.api.jetzt = func() time.Time { return jetzt }
	gesamt := func() (int, int) {
		t.Helper()
		resp, raw := h.do("GET", "/api/v1/admin/overview", "", h.tok)
		if resp.StatusCode != 200 {
			t.Fatalf("Übersicht: %d %s", resp.StatusCode, raw)
		}
		var out struct{ Load stream.Load }
		_ = json.Unmarshal(raw, &out)
		return out.Load.Total, out.Load.Transcodes
	}
	var ids []string
	starte := func(n int) {
		for i := 0; i < n; i++ {
			ids = append(ids, h.live.Start(&stream.Session{AccountID: h.ownerID(), Mode: "direct"}).ID)
		}
	}
	defer func() {
		for _, id := range ids {
			h.live.End(id)
		}
	}()

	if n, _ := gesamt(); n != 0 {
		t.Fatalf("leer: %d", n)
	}
	starte(3)
	jetzt = jetzt.Add(time.Minute)
	if n, _ := gesamt(); n != 0 {
		t.Fatalf("im selben Block schon %d — der Start ist ablesbar", n)
	}
	jetzt = jetzt.Add(4 * time.Minute)
	if n, _ := gesamt(); n != 1 {
		t.Fatalf("neuer Block, drei Wiedergaben: %d, erwartet Stufe 1", n)
	}
	starte(3)
	jetzt = jetzt.Add(2 * time.Minute)
	if n, _ := gesamt(); n != 1 {
		t.Fatalf("im selben Block verändert: %d", n)
	}
	jetzt = jetzt.Add(5 * time.Minute)
	if n, _ := gesamt(); n != 5 {
		t.Fatalf("sechs Wiedergaben: %d, erwartet Stufe 5", n)
	}
	// Die Liste unter „Aktive Wiedergaben" bleibt genau — dort beendet man.
	_, raw := h.do("GET", "/api/v1/admin/sessions", "", h.tok)
	var liste struct{ Sessions []any }
	_ = json.Unmarshal(raw, &liste)
	if len(liste.Sessions) != 6 {
		t.Fatalf("Liste: %d", len(liste.Sessions))
	}
}

// Fehlversuche von unterwegs bremsen das Profil, um das es geht — nicht
// alle, die von unterwegs kommen.
func TestFernanmeldungBremstJeProfil(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	for _, a := range []store.NewAccount{
		{Name: "Lea", LockKind: "pin", Secret: "4711"},
		{Name: "Tom", LockKind: "pin", Secret: "8642"},
	} {
		if _, err := h.st.CreateAccount(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	// Gebremst = danach kommt auch der richtige PIN nicht durch (von
	// unterwegs ohne „bitte warten", das Profile verriete).
	for i := 0; i < 8; i++ {
		h.unterwegs("POST", "/api/v1/unlock", `{"name":"Lea","secret":"0000"}`)
	}
	if c, _ := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Lea","secret":"4711"}`); c == 200 {
		t.Fatal("Rateversuche an Lea werden nicht gebremst")
	}
	// Auch unbekannte Namen von unterwegs sperren niemanden aus.
	for i := 0; i < 5; i++ {
		h.unterwegs("POST", "/api/v1/unlock", fmt.Sprintf(`{"name":"Niemand%d","secret":"0000"}`, i))
	}
	if c, body := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Tom","secret":"8642"}`); c != 200 {
		t.Fatalf("Tom von unterwegs ausgesperrt: %d %s", c, body)
	}
	// Lea bleibt gebremst, auch mit dem richtigen PIN.
	if c, _ := h.unterwegs("POST", "/api/v1/unlock", `{"name":"Lea","secret":"4711"}`); c == 200 {
		t.Fatalf("Lea nicht mehr gebremst: %d", c)
	}
	// Zu Hause gilt Leas eigener Zähler für zu Hause.
	if resp, raw := h.do("POST", "/api/v1/unlock", `{"name":"Lea","secret":"4711"}`, ""); resp.StatusCode != 200 {
		t.Fatalf("Lea zu Hause: %d %s", resp.StatusCode, raw)
	}
}

// Die gemeinsame Obergrenze für unterwegs greift erst bei vielen
// Fehlversuchen und gibt nach dem Fenster wieder frei.
func TestFernBremseGemeinsameObergrenze(t *testing.T) {
	b := neueBremse()
	for i := 0; i < aussenFehlJeFenst-1; i++ {
		if frei, _ := b.anfangen(bremseAussen, fmt.Sprintf("profil:%d:unterwegs", i)); !frei {
			t.Fatalf("schon nach %d Fehlversuchen gesperrt", i)
		}
		b.beenden(false, bremseAussen, fmt.Sprintf("profil:%d:unterwegs", i))
	}
	if frei, _ := b.anfangen(bremseAussen); !frei {
		t.Fatal("vor der Obergrenze gesperrt")
	}
	b.beenden(false, bremseAussen)
	// Voll: abgewiesen wird nur ein unbekannter Name; ein bekanntes Profil
	// läuft weiter über seine eigene Bremse.
	grund, warte := b.versuchen(bremseAussen, "profil:?niemand:unterwegs")
	if grund != bremsObergrenze || warte <= 0 || warte > aussenFenster {
		t.Fatalf("Obergrenze: grund=%v warte=%v", grund, warte)
	}
	if frei, _ := b.anfangen(bremseAussen, "profil:lea:unterwegs"); !frei {
		t.Fatal("volle Obergrenze sperrt ein bekanntes Profil aus")
	}
	b.beenden(true, bremseAussen, "profil:lea:unterwegs")
	if frei, _ := b.anfangen(bremseAussen, "verwaltung:lea"); !frei {
		t.Fatal("volle Obergrenze sperrt ein Konto aus")
	}
	b.beenden(true, bremseAussen, "verwaltung:lea")
	// Ein Erfolg setzt die gemeinsame Grenze nicht zurück.
	b.beenden(true, bremseAussen)
	if frei, _ := b.anfangen(bremseAussen); frei {
		t.Fatal("Erfolg hat die Obergrenze aufgehoben")
	}
	// Nach dem Fenster ist sie wieder offen.
	b.mu.Lock()
	for i := range b.aussen[bremseAussen] {
		b.aussen[bremseAussen][i] = b.aussen[bremseAussen][i].Add(-aussenFenster)
	}
	b.mu.Unlock()
	if frei, _ := b.anfangen(bremseAussen); !frei {
		t.Fatal("nach dem Fenster noch gesperrt")
	}
}

// Einladungen von unterwegs: falsche Codes eines Fremden blockieren nicht
// die echte Einladung.
func TestEinladungVonUnterwegsNichtBlockiert(t *testing.T) {
	h := newHarness(t)
	resp, raw := h.do("POST", "/api/v1/admin/invites", `{}`, h.tok)
	var inv store.Invite
	_ = json.Unmarshal(raw, &inv)
	if resp.StatusCode != 200 || inv.Code == "" {
		t.Fatalf("Einladung: %d %s", resp.StatusCode, raw)
	}
	for i := 0; i < 6; i++ {
		h.unterwegs("POST", "/api/v1/invite/redeem", `{"code":"FALSCHFALSCHFALS","name":"X","lockKind":"pin","secret":"13579"}`)
	}
	if c, body := h.unterwegs("POST", "/api/v1/invite/redeem",
		fmt.Sprintf(`{"code":%q,"name":"Nina","lockKind":"pin","secret":"13579"}`, inv.Code)); c != 200 {
		t.Fatalf("echte Einladung von unterwegs blockiert: %d %s", c, body)
	}
}

// Fernseher von unterwegs koppeln: Ein paar Dutzend fremde Anfragen
// sperren das Koppeln nicht (die alte gemeinsame Grenze lag bei 10 offenen).
func TestKoppelnVonUnterwegsNichtSchnellVoll(t *testing.T) {
	h := newHarness(t)
	defer func() {
		codes.mu.Lock()
		codes.nachCode, codes.nachGeh = map[string]*codeAnfrage{}, map[string]*codeAnfrage{}
		codes.mu.Unlock()
	}()
	for i := 0; i < 30; i++ {
		if c, body := h.unterwegs("POST", "/api/v1/code/start", `{"deviceName":"Fremd","deviceKind":"tv"}`); c != 200 {
			t.Fatalf("Anfrage %d von unterwegs abgewiesen: %d %s", i, c, body)
		}
	}
	// Zu Hause geht es ohnehin.
	if resp, raw := h.do("POST", "/api/v1/code/start", `{"deviceName":"Wohnzimmer","deviceKind":"tv"}`, ""); resp.StatusCode != 200 {
		t.Fatalf("zu Hause: %d %s", resp.StatusCode, raw)
	}
}
