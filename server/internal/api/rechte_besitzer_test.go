// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"bobcine/internal/store"
)

// mitverwalter legt ein Profil mit Verwaltung (ohne Vollzugriff) an und
// gibt ein Token samt Bestätigungscode zurück.
func (h *harness) mitverwalter(name string) (tok, code string) {
	h.t.Helper()
	ctx := h.t.Context()
	acc, err := h.st.CreateAccount(ctx, store.NewAccount{Name: name, LockKind: "pin", Secret: "2468"})
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.st.RolleSetzen(ctx, acc.ID, "verwalten"); err != nil {
		h.t.Fatal(err)
	}
	tok, _ = h.st.IssueToken(ctx, acc.ID, "Mac", "desktop")
	return tok, "2468"
}

// Besitzer-Einstellungen ändert ein Mitverwalter nicht: OpenSubtitles
// (Schlüssel, Konto). Lesen darf er, aber ohne den Benutzernamen des
// OpenSubtitles-Kontos.
func TestMitverwalterNurLesend(t *testing.T) {
	h := newHarness(t)
	if resp, raw := h.do("PUT", "/api/v1/admin/untertitel", `{"benutzer":"alex-os"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("Besitzer setzt: %d %s", resp.StatusCode, raw)
	}
	mtok, _ := h.mitverwalter("Jonas")
	for _, weg := range []struct{ methode, pfad, rumpf string }{
		{"PUT", "/api/v1/admin/untertitel", `{"benutzer":"jonas"}`},
		{"POST", "/api/v1/admin/untertitel", `{"benutzer":"jonas"}`},
	} {
		if resp, _ := h.do(weg.methode, weg.pfad, weg.rumpf, mtok); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s für Mitverwalter: %d", weg.methode, weg.pfad, resp.StatusCode)
		}
	}
	resp, raw := h.do("GET", "/api/v1/admin/untertitel", "", mtok)
	if resp.StatusCode != 200 || strings.Contains(string(raw), "alex-os") || !strings.Contains(string(raw), `"darfAendern":false`) {
		t.Fatalf("Mitverwalter liest: %d %s", resp.StatusCode, raw)
	}
	_, raw = h.do("GET", "/api/v1/admin/untertitel", "", h.tok)
	if !strings.Contains(string(raw), "alex-os") || !strings.Contains(string(raw), `"darfAendern":true`) {
		t.Fatalf("Besitzer liest: %s", raw)
	}
}

// adminWege liest alle Verwaltungswege aus dem Quelltext der Schnittstelle
// — so kommt jeder neue Weg von selbst in die Prüfung.
func adminWege(t *testing.T) []string {
	t.Helper()
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	muster := regexp.MustCompile(`"([A-Z]+ /api/v1/admin/[^"]*)"`)
	var wege []string
	for _, d := range dateien {
		if strings.HasSuffix(d, "_test.go") || d == "verwaltung_klein.go" {
			continue
		}
		roh, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range muster.FindAllStringSubmatch(string(roh), -1) {
			wege = append(wege, m[1])
		}
	}
	if len(wege) < 100 {
		t.Fatalf("nur %d Verwaltungswege gefunden — liest der Test noch die richtigen Dateien?", len(wege))
	}
	return wege
}

// Verwaltung nur am Desktop: Ein Token, das sich als Tablet oder Fernseher
// angemeldet hat, kommt auch beim Besitzer an keinen einzigen Weg. Das
// Handy kommt nur an die kleine Verwaltung (verwaltung_klein.go), und dort
// nie ohne Code. Was der Person selbst gehört, bleibt auf jedem Gerät.
func TestVerwaltungNurDesktop(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	besitzer := h.ownerID()
	platzhalter := regexp.MustCompile(`\{[^}]*\}`)
	frage := func(weg, tok string) (int, string) {
		t.Helper()
		methode, pfad, _ := strings.Cut(weg, " ")
		resp, raw := h.do(methode, platzhalter.ReplaceAllString(pfad, "x"), "{}", tok)
		var a struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(raw, &a)
		return resp.StatusCode, a.Code
	}
	sperrWege := map[string]bool{"GET /api/v1/admin/lock": true,
		"POST /api/v1/admin/unlock": true, "POST /api/v1/admin/relock": true}
	wege := adminWege(t)
	for _, art := range []string{"phone", "tablet", "tv", " Phone", "TABLET"} {
		tok, _ := h.st.IssueToken(ctx, besitzer, "Gerät", art)
		handy := strings.EqualFold(strings.TrimSpace(art), "phone")
		erlaubt := 0
		for _, weg := range wege {
			st, code := frage(weg, tok)
			if handy && sperrWege[weg] {
				if st == http.StatusForbidden && code == "verwaltung_nur_desktop" {
					t.Errorf("%s: %s ist zu — so liesse sich nichts entsperren", art, weg)
				}
				continue
			}
			if handy && kleineVerwaltung[weg] {
				erlaubt++
				if st != http.StatusLocked {
					t.Errorf("%s ohne Code: %s → %d %s statt 423", art, weg, st, code)
				}
				continue
			}
			if st != http.StatusForbidden || code != "verwaltung_nur_desktop" {
				t.Errorf("%s öffnet %s: %d %s", art, weg, st, code)
			}
		}
		if handy && erlaubt != len(kleineVerwaltung) {
			t.Errorf("%d von %d Wegen der kleinen Verwaltung gibt es noch — die Liste ist veraltet", erlaubt, len(kleineVerwaltung))
		}
		if resp, _ := h.do("GET", "/api/v1/me/devices", "", tok); resp.StatusCode != 200 {
			t.Errorf("%s: eigene Geräte nicht erreichbar: %d", art, resp.StatusCode)
		}
	}
	for _, art := range []string{"desktop", "browser"} {
		tok, _ := h.st.IssueToken(ctx, besitzer, "Rechner", art)
		if st, _ := frage("GET /api/v1/admin/overview", tok); st != http.StatusOK {
			t.Errorf("%s ausgesperrt: %d", art, st)
		}
	}
}

// Genau zehn Wege, von Hand abgeschrieben: Wer die Liste erweitert, soll
// es hier noch einmal bewusst tun.
func TestKleineVerwaltungListe(t *testing.T) {
	want := []string{
		"GET /api/v1/admin/libraries", "GET /api/v1/admin/log", "GET /api/v1/admin/overview",
		"GET /api/v1/admin/update", "GET /api/v1/admin/wishes",
		"POST /api/v1/admin/libraries/{id}/scan", "POST /api/v1/admin/update/check",
		"POST /api/v1/admin/update/container", "POST /api/v1/admin/update/run",
		"PUT /api/v1/admin/wishes/{id}",
	}
	if got := slices.Sorted(maps.Keys(kleineVerwaltung)); !slices.Equal(got, want) {
		t.Fatalf("kleine Verwaltung: %v", got)
	}
}

// Die kleine Verwaltung von Anfang bis Ende: Code des Profils, dann die
// Wege, ohne Pfade in den Antworten — und das Entsperr-Token gilt nur auf
// diesem Handy.
func TestKleineVerwaltung(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	h.film("Nordlicht", 1)
	h.st.Log(ctx, "warn", "scan", `Der Ordner "/volume1/geheim/Mein Film (2020)" ist weg`)
	wunsch, err := h.st.CreateWish(ctx, h.ownerID(), "Alien", 1979)
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := h.st.IssueToken(ctx, h.ownerID(), "Handy", "phone")
	zweites, _ := h.st.IssueToken(ctx, h.ownerID(), "Zweites", "phone")
	admin := ""
	frage := func(methode, pfad, rumpf, tok string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(methode, h.srv.URL+"/api/v1/admin/"+pfad, strings.NewReader(rumpf))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Lumen-Admin", admin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	// Keine eigene Verwaltungssperre: Das Handy verlangt den Code des Profils.
	if st, raw := frage("GET", "lock", "", tok); st != 200 || !strings.Contains(raw, `"sperre":"password"`) ||
		!strings.Contains(raw, `"entsperrt":false`) || !strings.Contains(raw, `"kleineVerwaltung":true`) {
		t.Fatalf("Stand der Sperre: %d %s", st, raw)
	}
	if st, raw := frage("POST", "unlock", `{"code":"falsch"}`, tok); st != 403 {
		t.Fatalf("falscher Code: %d %s", st, raw)
	}
	st, raw := frage("POST", "unlock", `{"code":"einsehrgutespasswort"}`, tok)
	var auf struct{ Token string }
	_ = json.Unmarshal([]byte(raw), &auf)
	if st != 200 || auf.Token == "" {
		t.Fatalf("entsperren: %d %s", st, raw)
	}
	admin = auf.Token
	if st, _ := frage("GET", "overview", "", zweites); st != http.StatusLocked {
		t.Errorf("das Token gilt auch auf einem anderen Handy: %d", st)
	}
	for _, pfad := range []string{"overview", "libraries", "log", "wishes", "update"} {
		st, raw := frage("GET", pfad, "", tok)
		if st != 200 {
			t.Errorf("%s: %d %s", pfad, st, raw)
		}
		if strings.Contains(raw, h.root) || strings.Contains(raw, "volume1") || strings.Contains(raw, "geheim") {
			t.Errorf("%s nennt einen Pfad: %s", pfad, raw)
		}
	}
	if st, raw := frage("PUT", "wishes/"+wunsch.ID, `{"state":"working"}`, tok); st != 204 {
		t.Errorf("Wunsch: %d %s", st, raw)
	}
	if st, _ := frage("DELETE", "wishes/"+wunsch.ID, "", tok); st != http.StatusForbidden {
		t.Errorf("Wunsch löschen am Handy: %d", st)
	}
	// Mit offener Verwaltung bleibt der Rest trotzdem zu.
	for _, pfad := range []string{"sessions", "accounts", "backups", "browse"} {
		if st, _ := frage("GET", pfad, "", tok); st != http.StatusForbidden {
			t.Errorf("%s am entsperrten Handy: %d", pfad, st)
		}
	}
	// Mitverwalter: Updates gehören dem Besitzer.
	mtok, code := h.mitverwalter("Jonas")
	mhandy, _ := h.st.IssueToken(ctx, h.idVon(mtok), "Handy", "phone")
	_, raw = frage("POST", "unlock", `{"code":"`+code+`"}`, mhandy)
	_ = json.Unmarshal([]byte(raw), &auf)
	admin = auf.Token
	if st, _ := frage("GET", "overview", "", mhandy); st != 200 {
		t.Errorf("Mitverwalter, Übersicht: %d", st)
	}
	if st, _ := frage("GET", "update", "", mhandy); st != http.StatusNotFound {
		t.Errorf("Mitverwalter, Update: %d", st)
	}
}

func TestOhnePfade(t *testing.T) {
	for in, want := range map[string]string{
		`Den Ordner "/volume1/Filme und Serien" gibt es nicht.`: `Den Ordner "…" gibt es nicht.`,
		`open /data/x y/z.mkv: permission denied`:               `open …: permission denied`,
		`"D:\\Filme\\A B" lässt sich nicht öffnen`:              `"…" lässt sich nicht öffnen`,
		`liegt unter „/srv/a b/c“, bitte prüfen`:                `liegt unter „…“, bitte prüfen`,
		`Filme / Serien: 3/4 fertig, https://example.org/a`:     `Filme / Serien: 3/4 fertig, https://example.org/a`,
		`\\nas\film\a.mkv`: `…`,
	} {
		if got := ohnePfade(in); got != want {
			t.Errorf("%q → %q, soll %q", in, got, want)
		}
	}
}
