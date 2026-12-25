// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Zweite Prüfrunde (25.12.2026): Lücken, die die erste übersehen hatte.

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"bobcine/internal/store"
)

// Wer abgemeldet ist, hört bei „Gemeinsam schauen" nicht mehr mit: Der
// WebSocket hängt an einem Einmal-Ticket, nicht am Token. Früher blieb er
// offen — nach „Überall abmelden", nach dem Abmelden eines Geräts und
// sogar nach dem Löschen des Kontos.
func TestZusammenEndetNachAbmelden(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Zu zweit", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	mara := h.gast("Mara", false, h.lib.ID)
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	gast, _ := h.wsWaehlen(a.Ticket, nil)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	if gast == nil || ma == nil {
		t.Fatal("keine Verbindung")
	}
	ma.warten("stand")

	// Mara meldet sich überall ab: Sie ist draussen, die Sitzung läuft
	// für den Gastgeber weiter.
	if resp, raw := h.do("POST", "/api/v1/me/sign-out-everywhere", "", mara); resp.StatusCode != 200 {
		t.Fatalf("abmelden: %d %s", resp.StatusCode, raw)
	}
	if m := ma.warten("ende"); m.Grund != "abgemeldet" {
		t.Fatalf("Grund: %+v", m)
	}
	if ma.lesen() != nil {
		t.Fatal("die Verbindung blieb nach dem Abmelden offen")
	}
	gast.teilnehmerErwarten(1)

	// Der Gastgeber meldet dieses Gerät ab: Die Sitzung endet für alle.
	if resp, _ := h.do("DELETE", "/api/v1/me/device", "", h.tok); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Gerät abmelden: %d", resp.StatusCode)
	}
	if m := gast.warten("ende"); m.Grund != "gastgeber" {
		t.Fatalf("Grund beim Gastgeber: %+v", m)
	}
	if !h.zusammenLeer() {
		t.Fatal("Sitzung blieb nach dem Abmelden des Gastgebers bestehen")
	}
}

// Wer das eigene Konto löscht, fliegt auch aus „Gemeinsam schauen".
func TestZusammenEndetNachKontoLoeschen(t *testing.T) {
	beendenVerzug = func() time.Duration { return 0 }
	defer func() { beendenVerzug = func() time.Duration { return 20 * time.Second } }()
	h := newHarness(t)
	itemID, _ := h.film("Zu zweit", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	mara := h.gast("Mara", false, h.lib.ID)
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	gast, _ := h.wsWaehlen(a.Ticket, nil)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	if gast == nil || ma == nil {
		t.Fatal("keine Verbindung")
	}
	ma.warten("stand")
	if resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"4711"}`, mara); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Konto löschen: %d %s", resp.StatusCode, raw)
	}
	ausschreibenWG.Wait()
	if m := ma.warten("ende"); m.Grund != "abgemeldet" {
		t.Fatalf("Grund: %+v", m)
	}
	gast.teilnehmerErwarten(1)
}

// Ein gelöschtes Konto hinterlässt keine vorbereiteten Downloads: Laufende
// werden abgebrochen, fertige Dateien gelöscht.
func TestDownloadsGehenMitDemKonto(t *testing.T) {
	beendenVerzug = func() time.Duration { return 0 }
	defer func() { beendenVerzug = func() time.Duration { return 20 * time.Second } }()
	h := newHarness(t)
	at := dlMitAttrappe(t, h)
	_, f1 := dlFilm(h, "Nordlicht", 1)
	_, f2 := dlFilm(h, "Südwind", 1)
	mara := h.gast("Mara", false, h.lib.ID)
	_, eins, raw := dlAnlegenTest(t, h, mara, f1, "480p", true)
	if eins.ID == "" {
		t.Fatalf("anlegen: %s", raw)
	}
	at.startErwarten(t)
	at.weiter <- struct{}{}
	dlZustand(t, h, mara, eins.ID, dlFertig)
	h.api.vorbereitet.mu.Lock()
	pfad := h.api.vorbereitet.nach[eins.ID].pfad
	h.api.vorbereitet.mu.Unlock()
	_, zwei, _ := dlAnlegenTest(t, h, mara, f2, "480p", true)
	at.startErwarten(t) // läuft und wartet auf „weiter"

	if resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"4711"}`, mara); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Konto löschen: %d %s", resp.StatusCode, raw)
	}
	ausschreibenWG.Wait()
	bisWahr(t, "Lauf beendet", func() bool { return h.api.dlLaufend() == 0 })
	h.api.vorbereitet.mu.Lock()
	_, da1 := h.api.vorbereitet.nach[eins.ID]
	_, da2 := h.api.vorbereitet.nach[zwei.ID]
	h.api.vorbereitet.mu.Unlock()
	if da1 || da2 {
		t.Fatal("Aufträge des gelöschten Kontos sind noch da")
	}
	if _, err := os.Stat(pfad); !os.IsNotExist(err) {
		t.Fatal("die fertige Datei liegt nach dem Löschen des Kontos noch da")
	}
	eintraege, _ := os.ReadDir(h.api.vorbereitet.ordner)
	if len(eintraege) != 0 {
		t.Fatalf("Reste im Ordner: %v", eintraege)
	}
}

// /health ist für die Verwaltung von anderen Ursprüngen lesbar („Prüfen"
// der Adresse von aussen) — aber nur von Ursprüngen, unter denen Bobcine
// selbst läuft. Mit „*" hätte jede fremde Webseite im Heimnetz nach
// Bobcine suchen und die Antwort lesen können.
func TestHealthCORSNurEigeneUrspruenge(t *testing.T) {
	h := newHarness(t)
	t.Setenv("BOBCINE_HOSTS", "kino.example.org,198.51.100.9")
	for origin, soll := range map[string]string{
		"http://192.168.1.20:8097":               "http://192.168.1.20:8097",
		"http://nas:8097":                        "http://nas:8097",
		"https://kino.example.org":               "https://kino.example.org",
		"http://diskstation.local:8097":          "http://diskstation.local:8097",
		"https://fremd.example":                  "",
		"null":                                   "",
		"https://kino.example.org.fremd.example": "",
		// Eine fremde Seite unter einer öffentlichen IP-Adresse.
		"http://203.0.113.50":       "",
		"https://[2001:db8::5]:443": "",
		"http://[fd00::5]:8097":     "http://[fd00::5]:8097",
		"http://127.0.0.1:8097":     "http://127.0.0.1:8097",
		"https://198.51.100.9":      "https://198.51.100.9", // in BOBCINE_HOSTS
		"https://rebind.boese.box":  "",
	} {
		req, _ := http.NewRequest("GET", h.srv.URL+"/api/v1/health", nil)
		req.Header.Set("Origin", origin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Access-Control-Allow-Origin"); resp.StatusCode != 200 || got != soll {
			t.Errorf("Origin %q: %d, Allow-Origin %q, soll %q", origin, resp.StatusCode, got, soll)
		}
		if resp.Header.Get("Vary") == "" {
			t.Errorf("Origin %q: ohne Vary", origin)
		}
	}
	// Ohne Origin (Docker, Apps): wie bisher, ohne CORS.
	resp, _ := h.do("GET", "/api/v1/health", "", "")
	if resp.StatusCode != 200 || resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("ohne Origin: %d %q", resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"))
	}
}

// Ein Code von unterwegs öffnet kein Profil ohne PIN — wie das Anmelden
// von unterwegs (unlock). Ein Profil mit PIN darf ihn freigeben.
func TestCodeVonUnterwegsNurMitPin(t *testing.T) {
	h := newHarness(t)
	t.Cleanup(codesLeeren)
	start := func() (string, string) {
		req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/code/start", strings.NewReader(`{"deviceName":"TV"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var st struct{ Code, Geheim string }
		_ = json.NewDecoder(resp.Body).Decode(&st)
		if resp.StatusCode != 200 || st.Code == "" {
			t.Fatalf("start: %d", resp.StatusCode)
		}
		return st.Code, st.Geheim
	}
	ohne, err := h.st.CreateAccount(t.Context(), store.NewAccount{Name: "Ohne", LockKind: "none"})
	if err != nil {
		t.Fatal(err)
	}
	ohneTok, _ := h.st.IssueToken(t.Context(), ohne.ID, "Tablet", "tablet")
	code, geheim := start()
	for _, pruefen := range []string{"true", "false"} {
		resp, raw := h.do("POST", "/api/v1/code/approve", `{"code":"`+code+`","pruefen":`+pruefen+`}`, ohneTok)
		if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "code_unterwegs_ohne_pin") {
			t.Fatalf("ohne PIN (prüfen=%s): %d %s", pruefen, resp.StatusCode, raw)
		}
	}
	if resp, _ := h.do("GET", "/api/v1/code/"+geheim, "", ""); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("der Code ist trotzdem freigegeben: %d", resp.StatusCode)
	}
	// Mit PIN geht es.
	mara := h.gast("Mara", false)
	if resp, raw := h.do("POST", "/api/v1/code/approve", `{"code":"`+code+`"}`, mara); resp.StatusCode != 200 {
		t.Fatalf("mit PIN: %d %s", resp.StatusCode, raw)
	}
}

// Ein freigegebener Code, den der Fernseher nie abholt, hinterlässt keine
// gültige Anmeldung.
func TestCodeNieAbgeholtWirdAbgemeldet(t *testing.T) {
	h := newHarness(t)
	t.Cleanup(codesLeeren)
	_, raw := h.do("POST", "/api/v1/code/start", `{"deviceName":"Verwaist"}`, "")
	var st struct{ Code, Geheim string }
	_ = json.Unmarshal(raw, &st)
	if resp, raw := h.do("POST", "/api/v1/code/approve", `{"code":"`+st.Code+`"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("freigeben: %d %s", resp.StatusCode, raw)
	}
	codes.mu.Lock()
	a := codes.nachGeh[st.Geheim]
	tok := a.token
	a.bis = time.Now().Add(-2 * time.Minute) // die Frist zum Abholen ist um
	codes.mu.Unlock()
	if resp, _ := h.do("GET", "/api/v1/me", "", tok); resp.StatusCode != 200 {
		t.Fatalf("vorher: %d", resp.StatusCode)
	}
	// Die nächste Anfrage räumt auf.
	h.do("POST", "/api/v1/code/start", `{"deviceName":"Neu"}`, "")
	if resp, _ := h.do("GET", "/api/v1/me", "", tok); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("das nie abgeholte Token gilt noch: %d", resp.StatusCode)
	}
}

// codesLeeren: die Codes sind für den ganzen Prozess gemeinsam.
func codesLeeren() {
	codes.mu.Lock()
	codes.nachCode, codes.nachGeh = map[string]*codeAnfrage{}, map[string]*codeAnfrage{}
	codes.mu.Unlock()
}

// Das Token der Verwaltungssperre gilt nur am Gerät, an dem entsperrt
// wurde, und „Überall abmelden" schliesst die Verwaltung.
func TestVerwaltungstokenAmGeraet(t *testing.T) {
	h := newHarness(t)
	if resp, raw := h.do("PUT", "/api/v1/admin/lock", `{"kind":"pin","secret":"2468"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("Sperre setzen: %d %s", resp.StatusCode, raw)
	}
	resp, raw := h.do("POST", "/api/v1/admin/unlock", `{"code":"2468"}`, h.tok)
	var out struct{ Token string }
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode != 200 || out.Token == "" {
		t.Fatalf("entsperren: %d %s", resp.StatusCode, raw)
	}
	zweit, err := h.st.IssueToken(t.Context(), h.ownerID(), "Laptop", "browser")
	if err != nil {
		t.Fatal(err)
	}
	mit := func(tok string) int {
		req, _ := http.NewRequest("GET", h.srv.URL+"/api/v1/admin/overview", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set(kopfVerwaltung, out.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := mit(h.tok); c != 200 {
		t.Fatalf("am selben Gerät: %d", c)
	}
	if c := mit(zweit); c != http.StatusLocked {
		t.Fatalf("an einem anderen Gerät: %d", c)
	}
	// Überall abmelden (vom zweiten Gerät aus): auch das erste Gerät
	// kommt nach einer neuen Anmeldung nicht mit dem alten Token hinein.
	if resp, _ := h.do("POST", "/api/v1/me/sign-out-everywhere", "", zweit); resp.StatusCode != 200 {
		t.Fatalf("abmelden: %d", resp.StatusCode)
	}
	sperre.mu.Lock()
	_, offen := sperre.offen[out.Token]
	sperre.mu.Unlock()
	if offen {
		t.Fatal("die Verwaltung blieb nach „Überall abmelden“ offen")
	}
}

// Kommt nach dem Anlegen eines vorbereiteten Downloads eine Tagesgrenze
// für die Bildschirmzeit dazu, lässt sich die fertige Datei nicht mehr
// abholen — wie beim gewöhnlichen Download.
func TestVorbereiteterDownloadMitNeuerTagesgrenze(t *testing.T) {
	nurFenster := store.Bildschirmzeit{Aktiv: true,
		Schultage: store.Tagesregel{Von: "07:00", Bis: "19:30"}, Wochenende: store.Tagesregel{Von: "08:00", Bis: "20:30"}}
	k := neuesBzKind(t, nurFenster)
	h := k.h
	at := dlMitAttrappe(t, h)
	f, _ := h.st.File(t.Context(), k.fileID)
	f.SizeBytes = int64(f.Bitrate) * f.DurationMS / 1000 / 8
	if err := h.st.UpsertFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	_, an, raw := dlAnlegenTest(t, h, k.tok, k.fileID, "480p", true)
	if an.ID == "" {
		t.Fatalf("anlegen: %s", raw)
	}
	at.startErwarten(t)
	at.weiter <- struct{}{}
	an = dlZustand(t, h, k.tok, an.ID, dlFertig)
	if err := h.st.SetBildschirmzeit(t.Context(), k.id, schulRegel()); err != nil {
		t.Fatal(err)
	}
	resp, raw2 := h.do("GET", an.Adresse, "", k.tok)
	if code, _ := fehlerCode(raw2); resp.StatusCode != http.StatusForbidden || code != "bildschirmzeit" {
		t.Fatalf("Abholen mit neuer Tagesgrenze: %d %s", resp.StatusCode, raw2)
	}
}

// teilnehmerErwarten liest, bis eine Liste mit n Teilnehmern kommt —
// ältere Listen (vom Beitreten) können noch in der Leitung stehen.
func (c *wsTestClient) teilnehmerErwarten(n int) {
	c.t.Helper()
	for {
		m := c.warten("teilnehmer")
		if len(m.Teilnehmer) == n {
			return
		}
	}
}

// Ein Code aus der Authenticator-App gilt nur einmal — auch mit
// Leerzeichen dazwischen („123 456"), die totp.Stimmt überliest.
func TestTOTPCodeNurEinmalAuchMitLeerzeichen(t *testing.T) {
	sperre.mu.Lock()
	sperre.benutzt = nil
	sperre.mu.Unlock()
	if !sperre.codeFrisch("konto-x", "123456") {
		t.Fatal("erstes Mal abgelehnt")
	}
	for _, wieder := range []string{"123456", "123 456", " 123456 ", "12 34 56"} {
		if sperre.codeFrisch("konto-x", wieder) {
			t.Errorf("%q galt als neuer Code", wieder)
		}
	}
}
