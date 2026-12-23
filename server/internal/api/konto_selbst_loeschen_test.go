// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"errors"
	"os"
	"strings"
	"testing"

	"bobcine/internal/store"
)

// Wer sein Konto löscht, ist danach wirklich weg: Konto, Verlauf,
// Merkliste, Favoriten, Listen, eigene Wünsche, Profilbild und alle
// Anmeldungen. Ein Wunsch, dem sich jemand angeschlossen hat, bleibt für
// diese Person stehen.
func TestMeinKontoLoeschen(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	film, _ := h.film("Nordlicht", 1)
	gastTok := h.gast("Lea", false)
	gast := h.idVon(gastTok)
	// Ein zweites Gerät desselben Kontos.
	zweitTok, err := h.st.IssueToken(ctx, gast, "Handy", "phone")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.st.SaveProgress(ctx, gast, film, 60_000, 600_000); err != nil {
		t.Fatal(err)
	}
	_ = h.st.AddToWatchlist(ctx, gast, film)
	_ = h.st.AddFavorit(ctx, gast, film)
	if _, err := h.st.ListeAnlegen(ctx, gast, "Leas Liste"); err != nil {
		t.Fatal(err)
	}
	allein, err := h.st.WunschAnlegen(ctx, gast, store.WunschDaten{Titel: "Nur Lea", Jahr: 2001})
	if err != nil {
		t.Fatal(err)
	}
	geteilt, err := h.st.WunschAnlegen(ctx, gast, store.WunschDaten{Titel: "Alle wollen das", Jahr: 2002})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.WunschAnlegen(ctx, h.ownerID(), store.WunschDaten{Titel: "Alle wollen das", Jahr: 2002}); err != nil {
		t.Fatal(err)
	}
	bild := h.svr().avatarPfad(gast)
	_ = os.MkdirAll(strings.TrimSuffix(bild, gast+".jpg"), 0o755)
	if err := os.WriteFile(bild, []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Falsche PIN: nichts passiert.
	resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"0000"}`, gastTok)
	if resp.StatusCode != 403 || !strings.Contains(string(raw), `"code":"falsch"`) {
		t.Fatalf("falsche PIN: %d %s", resp.StatusCode, raw)
	}
	// Ohne Code auch nicht.
	if resp, raw := h.do("DELETE", "/api/v1/me", `{}`, gastTok); resp.StatusCode != 428 {
		t.Fatalf("ohne Code: %d %s", resp.StatusCode, raw)
	}
	if _, err := h.st.Account(ctx, gast); err != nil {
		t.Fatalf("nach falscher PIN ist das Konto weg: %v", err)
	}

	if resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"4711"}`, gastTok); resp.StatusCode != 204 {
		t.Fatalf("löschen: %d %s", resp.StatusCode, raw)
	}
	ausschreibenWG.Wait()

	if _, err := h.st.Account(ctx, gast); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("das Konto gibt es noch: %v", err)
	}
	for _, tabelle := range []string{"token", "progress", "watchlist", "favorit", "playlist", "wish", "wish_dabei", "grant_library"} {
		var n int
		if err := h.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM `+tabelle+` WHERE account_id = ?`, gast).Scan(&n); err != nil {
			t.Fatalf("%s: %v", tabelle, err)
		}
		if n != 0 {
			t.Errorf("%s: noch %d Zeilen des gelöschten Kontos", tabelle, n)
		}
	}
	var n int
	_ = h.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM wish WHERE id = ?`, allein.ID).Scan(&n)
	if n != 0 {
		t.Errorf("der eigene Wunsch ist noch da")
	}
	var besitzer string
	if err := h.st.DB().QueryRowContext(ctx, `SELECT account_id FROM wish WHERE id = ?`, geteilt.ID).Scan(&besitzer); err != nil || besitzer != h.ownerID() {
		t.Errorf("der geteilte Wunsch gehört nicht der Person, die sich angeschlossen hat: %q %v", besitzer, err)
	}
	if _, err := os.Stat(bild); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("das Profilbild liegt noch da: %v", err)
	}
	// Beide Geräte sind abgemeldet.
	for _, tok := range []string{gastTok, zweitTok} {
		if resp, _ := h.do("GET", "/api/v1/me", "", tok); resp.StatusCode != 401 {
			t.Errorf("noch angemeldet: %d", resp.StatusCode)
		}
	}
	// Und in der Profilauswahl steht es nicht mehr.
	if _, raw := h.do("GET", "/api/v1/profiles", "", ""); strings.Contains(string(raw), "Lea") {
		t.Errorf("Lea steht noch in der Profilauswahl: %s", raw)
	}
}

// Ein Profil ohne PIN bestätigt mit dem Wort; Android nimmt den POST-Weg.
func TestMeinKontoLoeschenOhnePin(t *testing.T) {
	h := newHarness(t)
	acc, err := h.st.CreateAccount(t.Context(), store.NewAccount{Name: "Offen", LockKind: "none"})
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := h.st.IssueToken(t.Context(), acc.ID, "Pixel", "phone")
	if resp, raw := h.do("POST", "/api/v1/me/loeschen", `{"bestaetigen":"ja"}`, tok); resp.StatusCode != 428 {
		t.Fatalf("falsches Wort: %d %s", resp.StatusCode, raw)
	}
	if resp, raw := h.do("POST", "/api/v1/me/loeschen", `{"bestaetigen":"löschen"}`, tok); resp.StatusCode != 204 {
		t.Fatalf("löschen: %d %s", resp.StatusCode, raw)
	}
	ausschreibenWG.Wait()
	if _, err := h.st.Account(t.Context(), acc.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("das Konto gibt es noch: %v", err)
	}
}

// Der Besitzer löscht sich nicht, ein Kinderprofil auch nicht, und die
// letzte Person mit Vollzugriff ebenso wenig.
func TestMeinKontoLoeschenVerweigert(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"einsehrgutespasswort"}`, h.tok)
	if resp.StatusCode != 409 || !strings.Contains(string(raw), `"code":"besitzer"`) {
		t.Fatalf("Besitzer: %d %s", resp.StatusCode, raw)
	}
	if _, err := h.st.Account(ctx, h.ownerID()); err != nil {
		t.Fatalf("der Besitzer ist weg: %v", err)
	}

	kindTok := h.gast("Kind", true)
	if resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"4711"}`, kindTok); resp.StatusCode != 403 ||
		!strings.Contains(string(raw), `"code":"kinderprofil"`) {
		t.Fatalf("Kinderprofil: %d %s", resp.StatusCode, raw)
	}

	voll, err := h.st.CreateAccount(ctx, store.NewAccount{Name: "Mia", LockKind: "pin", Secret: "1357"})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.st.RolleSetzen(ctx, voll.ID, "voll"); err != nil {
		t.Fatal(err)
	}
	vollTok, _ := h.st.IssueToken(ctx, voll.ID, "Mac", "desktop")
	// Gäbe es den Besitzer nicht mehr (abgeschaltet), wäre Mia die letzte
	// mit Vollzugriff.
	if _, err := h.st.DB().ExecContext(ctx, `UPDATE account SET disabled = 1 WHERE is_owner = 1`); err != nil {
		t.Fatal(err)
	}
	resp, raw = h.do("DELETE", "/api/v1/me", `{"code":"1357"}`, vollTok)
	if resp.StatusCode != 409 || !strings.Contains(string(raw), `"code":"letzter_vollzugriff"`) {
		t.Fatalf("letzte mit Vollzugriff: %d %s", resp.StatusCode, raw)
	}
	// Mit dem Besitzer daneben geht es.
	if _, err := h.st.DB().ExecContext(ctx, `UPDATE account SET disabled = 0 WHERE is_owner = 1`); err != nil {
		t.Fatal(err)
	}
	if resp, raw := h.do("DELETE", "/api/v1/me", `{"code":"1357"}`, vollTok); resp.StatusCode != 204 {
		t.Fatalf("Vollzugriff neben dem Besitzer: %d %s", resp.StatusCode, raw)
	}
	ausschreibenWG.Wait()
}

// Falsche PINs bremsen wie beim Anmelden.
func TestMeinKontoLoeschenGebremst(t *testing.T) {
	h := newHarness(t)
	tok := h.gast("Lea", false)
	gebremst := false
	for range 12 {
		resp, _ := h.do("DELETE", "/api/v1/me", `{"code":"0000"}`, tok)
		if resp.StatusCode == 429 {
			gebremst = true
			break
		}
		if resp.StatusCode != 403 {
			t.Fatalf("falsche PIN: %d", resp.StatusCode)
		}
	}
	if !gebremst {
		t.Fatal("zwölf falsche PINs ohne Bremse")
	}
	// Auch die richtige PIN wartet jetzt.
	if resp, _ := h.do("DELETE", "/api/v1/me", `{"code":"4711"}`, tok); resp.StatusCode != 429 {
		t.Errorf("richtige PIN während der Bremse: %d", resp.StatusCode)
	}
}
