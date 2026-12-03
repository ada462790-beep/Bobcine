// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/lizenz"
	"bobcine/internal/store"
)

// paywallHarness: ein Server mit eingeschalteter Paywall. erneuern ist die
// Adresse für das Erneuern ("" = aus).
func paywallHarness(t *testing.T, erneuern string) *harness {
	t.Helper()
	t.Setenv("BOBCINE_PAYWALL", "1")
	if erneuern == "" {
		erneuern = "aus"
	}
	t.Setenv("BOBCINE_LIZENZ_URL", erneuern)
	return newHarness(t)
}

// schluessel stellt mit dem Platzhalter einen Schlüssel aus.
func schluessel(t *testing.T, l lizenz.Lizenz) string {
	t.Helper()
	_, geheim := lizenz.Platzhalter()
	if l.ID == "" {
		l.ID = lizenz.NeueID()
	}
	if l.Ausgestellt.IsZero() {
		l.Ausgestellt = time.Now().Add(-time.Hour).Truncate(time.Second)
	}
	s, err := lizenz.Ausstellen(geheim, l)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (h *harness) eintragen(s string) (int, map[string]any) {
	h.t.Helper()
	b, _ := json.Marshal(map[string]string{"schluessel": s})
	resp, raw := h.do("PUT", "/api/v1/admin/lizenz", string(b), h.tok)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func (h *harness) lizenzKurzLesen(tok string) map[string]any {
	h.t.Helper()
	resp, raw := h.do("GET", "/api/v1/lizenz", "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("GET /lizenz: %d %s", resp.StatusCode, raw)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// stufeNoetig prüft: 402 mit der erwarteten Kennung.
func stufeNoetig(t *testing.T, was string, status int, raw []byte, code string) {
	t.Helper()
	var out struct{ Error, Code, Funktion string }
	_ = json.Unmarshal(raw, &out)
	if status != http.StatusPaymentRequired || out.Code != code || out.Error == "" {
		t.Fatalf("%s: %d %s (erwartet 402 %s)", was, status, raw, code)
	}
}

func nicht402(t *testing.T, was string, status int, raw []byte) {
	t.Helper()
	if status == http.StatusPaymentRequired {
		t.Fatalf("%s: gesperrt, obwohl frei: %s", was, raw)
	}
}

// Schalter aus (Vorgabe): Alles bleibt frei wie bisher.
func TestPaywallAusAllesFrei(t *testing.T) {
	t.Setenv("BOBCINE_PAYWALL", "")
	h := newHarness(t)
	k := h.lizenzKurzLesen(h.tok)
	if k["paywall"] != false || k["stufe"] != "pro" {
		t.Fatalf("ohne Schalter: %v", k)
	}
	for _, f := range []string{"zusammen", "unterwegs", "hardware", "download_qualitaet", "kinderprofile"} {
		if k["frei"].(map[string]any)[f] != true {
			t.Fatalf("%s nicht frei: %v", f, k)
		}
	}
	resp, raw := h.do("POST", "/api/v1/zusammen", `{}`, h.tok)
	nicht402(t, "Gemeinsam schauen", resp.StatusCode, raw)
	resp, raw = h.do("POST", "/api/v1/downloads", `{}`, h.tok)
	nicht402(t, "Download vorbereiten", resp.StatusCode, raw)
	resp, raw = h.do("PUT", "/api/v1/admin/umwandlung", `{"hardware":"vaapi"}`, h.tok)
	nicht402(t, "Hardware", resp.StatusCode, raw)
	// Beliebig viele Profile und Kinderprofile.
	for i := 0; i < 8; i++ {
		resp, raw = h.do("POST", "/api/v1/admin/invites", `{"kinderprofil":true}`, h.tok)
		if resp.StatusCode != 200 {
			t.Fatalf("Einladung %d: %d %s", i, resp.StatusCode, raw)
		}
		h.gast("Gast"+string(rune('A'+i)), false)
	}
	if !h.api.hardwareFreigabe() {
		t.Fatal("Hardware ohne Paywall gesperrt")
	}
	// Auch der Vermittler lässt alles durch.
	if code, body := h.vermittler("GET", "/api/v1/me", ""); code == http.StatusPaymentRequired {
		t.Fatalf("Vermittler ohne Paywall gesperrt: %s", body)
	}
}

// vermittler: eine Anfrage, wie sie über den Vermittler ankommt — mit der
// Schranke davor wie in cmd/bobcine/fern.go.
func (h *harness) vermittler(method, path, sprache string) (int, string) {
	h.t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Host = "vermittler.example:8443"
	h.api.SetzeErlaubteHosts("vermittler.example:8443")
	if sprache != "" {
		req.Header.Set("Accept-Language", sprache)
	}
	req.Header.Set("Authorization", "Bearer "+h.tok)
	rec := httptest.NewRecorder()
	VonAussen(h.api.NurMitPro(h.api.Handler())).ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// Gratis: die gesperrten Funktionen antworten 402 an ihrem Einstiegspunkt.
func TestPaywallGratis(t *testing.T) {
	h := paywallHarness(t, "")
	k := h.lizenzKurzLesen(h.tok)
	if k["paywall"] != true || k["stufe"] != "gratis" || k["preiseUrl"] == "" {
		t.Fatalf("Gratis: %v", k)
	}
	if p := k["profile"].(map[string]any); p["grenze"] != float64(2) || p["anzahl"] != float64(1) {
		t.Fatalf("Profile: %v", p)
	}

	resp, raw := h.do("POST", "/api/v1/zusammen", `{}`, h.tok)
	stufeNoetig(t, "Gemeinsam schauen", resp.StatusCode, raw, "pro_noetig")
	resp, raw = h.do("POST", "/api/v1/zusammen/beitreten", `{"code":"123456"}`, h.tok)
	stufeNoetig(t, "beitreten", resp.StatusCode, raw, "pro_noetig")
	resp, raw = h.do("POST", "/api/v1/downloads", `{}`, h.tok)
	stufeNoetig(t, "Download vorbereiten", resp.StatusCode, raw, "plus_noetig")
	resp, raw = h.do("PUT", "/api/v1/admin/umwandlung", `{"hardware":"vaapi"}`, h.tok)
	stufeNoetig(t, "Hardware", resp.StatusCode, raw, "plus_noetig")
	// Ausschalten geht immer.
	resp, raw = h.do("PUT", "/api/v1/admin/umwandlung", `{"hardware":"aus"}`, h.tok)
	nicht402(t, "Hardware aus", resp.StatusCode, raw)
	if h.api.hardwareFreigabe() {
		t.Fatal("Hardware frei ohne Plus")
	}
	resp, raw = h.do("POST", "/api/v1/admin/invites", `{"kinderprofil":true}`, h.tok)
	stufeNoetig(t, "Kinderprofil", resp.StatusCode, raw, "plus_noetig")

	// Bildschirmzeit: einschalten nicht, ausschalten schon.
	kind, err := h.st.CreateAccount(t.Context(), store.NewAccount{Name: "Mia", IsKid: true})
	if err != nil {
		t.Fatal(err)
	}
	resp, raw = h.do("PUT", "/api/v1/admin/accounts/"+kind.ID+"/bildschirmzeit",
		`{"aktiv":true,"schultage":{"minuten":60},"wochenende":{"minuten":90}}`, h.tok)
	stufeNoetig(t, "Bildschirmzeit", resp.StatusCode, raw, "plus_noetig")
	resp, raw = h.do("PUT", "/api/v1/admin/accounts/"+kind.ID+"/bildschirmzeit", `{"aktiv":false}`, h.tok)
	nicht402(t, "Bildschirmzeit aus", resp.StatusCode, raw)

	// Zwei Profile (Besitzer und Mia): kein drittes.
	resp, raw = h.do("POST", "/api/v1/admin/invites", `{}`, h.tok)
	stufeNoetig(t, "drittes Profil", resp.StatusCode, raw, "plus_noetig")

	// Unterwegs über den Vermittler: Pro.
	code, body := h.vermittler("GET", "/api/v1/me", "")
	stufeNoetig(t, "Vermittler", code, []byte(body), "pro_noetig")
	if code, _ := h.vermittler("GET", "/api/v1/hello", ""); code != 200 {
		t.Fatalf("/hello über den Vermittler: %d", code)
	}
}

// Die Meldung kommt in der Sprache der Anfrage.
func TestPaywallMeldungMehrsprachig(t *testing.T) {
	h := paywallHarness(t, "")
	_, de := h.vermittler("GET", "/api/v1/home", "de-CH")
	_, en := h.vermittler("GET", "/api/v1/home", "en-US")
	if !strings.Contains(de, "Bobcine Pro") || !strings.Contains(de, "Verwaltung") {
		t.Fatalf("deutsch: %s", de)
	}
	if !strings.Contains(en, "part of Bobcine Pro") || strings.Contains(en, "Verwaltung") {
		t.Fatalf("englisch: %s", en)
	}
}

// Schlüssel eintragen: nur der Besitzer, offline geprüft.
func TestLizenzEintragen(t *testing.T) {
	h := paywallHarness(t, "")
	plus := schluessel(t, lizenz.Lizenz{Stufe: lizenz.Plus, GueltigBis: time.Now().AddDate(0, 1, 0)})

	// Mitverwalter (auch mit Vollzugriff) dürfen nicht.
	mtok, _ := h.mitverwalter("Jonas")
	b, _ := json.Marshal(map[string]string{"schluessel": plus})
	if resp, _ := h.do("PUT", "/api/v1/admin/lizenz", string(b), mtok); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Mitverwalter trägt ein: %d", resp.StatusCode)
	}
	voll, _ := h.st.CreateAccount(t.Context(), store.NewAccount{Name: "Vera", LockKind: "pin", Secret: "1357"})
	if err := h.st.RolleSetzen(t.Context(), voll.ID, "voll"); err != nil {
		t.Fatal(err)
	}
	vtok, _ := h.st.IssueToken(t.Context(), voll.ID, "Mac", "desktop")
	if resp, _ := h.do("PUT", "/api/v1/admin/lizenz", string(b), vtok); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Vollzugriff trägt ein: %d", resp.StatusCode)
	}
	if resp, _ := h.do("GET", "/api/v1/admin/lizenz", "", mtok); resp.StatusCode != 200 {
		t.Fatalf("Mitverwalter liest nicht: %d", resp.StatusCode)
	}

	// Unsinn, fremde Unterschrift, fremder Server, abgelaufen: abgelehnt.
	_, fremd, _ := ed25519.GenerateKey(rand.Reader)
	fremdS, _ := lizenz.Ausstellen(fremd, lizenz.Lizenz{ID: lizenz.NeueID(), Stufe: lizenz.Pro, Ausgestellt: time.Now()})
	for name, fall := range map[string]struct{ s, code string }{
		"unsinn":     {"BOBC-HALLO", "lizenz_format"},
		"fremd":      {fremdS, "lizenz_unterschrift"},
		"server":     {schluessel(t, lizenz.Lizenz{Stufe: lizenz.Pro, Server: lizenz.NeueID()}), "lizenz_anderer_server"},
		"abgelaufen": {schluessel(t, lizenz.Lizenz{Stufe: lizenz.Pro, Ausgestellt: time.Now().AddDate(0, -3, 0), GueltigBis: time.Now().AddDate(0, -2, 0)}), "lizenz_abgelaufen"},
	} {
		code, out := h.eintragen(fall.s)
		if code != 400 || out["code"] != fall.code || out["error"] == "" {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if h.lizenzKurzLesen(h.tok)["stufe"] != "gratis" {
		t.Fatal("abgelehnter Schlüssel wirkt")
	}

	// Plus: Downloads und Hardware frei, Gemeinsam schauen nicht.
	code, out := h.eintragen(plus)
	if code != 200 || out["stufe"] != "plus" || out["lizenz"] == nil {
		t.Fatalf("Plus eintragen: %d %v", code, out)
	}
	resp, raw := h.do("POST", "/api/v1/downloads", `{}`, h.tok)
	nicht402(t, "Download mit Plus", resp.StatusCode, raw)
	resp, raw = h.do("POST", "/api/v1/zusammen", `{}`, h.tok)
	stufeNoetig(t, "Gemeinsam mit Plus", resp.StatusCode, raw, "pro_noetig")
	if !h.api.hardwareFreigabe() {
		t.Fatal("Hardware mit Plus gesperrt")
	}

	// An diesen Server gebunden: geht.
	_, raw = h.do("GET", "/api/v1/admin/lizenz", "", h.tok)
	var stand struct{ ServerKennung string }
	_ = json.Unmarshal(raw, &stand)
	kennung := strings.ReplaceAll(stand.ServerKennung, "-", "")
	if !lizenz.GueltigeID(kennung) {
		t.Fatalf("Server-Kennung: %q", stand.ServerKennung)
	}
	ultimate := schluessel(t, lizenz.Lizenz{Stufe: lizenz.Pro, Server: kennung})
	// Mit Gliederung und Umbrüchen eingefügt.
	gegliedert := ultimate[:20] + "-\n" + strings.ToLower(ultimate[20:])
	if code, out := h.eintragen(gegliedert); code != 200 || out["stufe"] != "pro" || out["ultimate"] != true {
		t.Fatalf("Ultimate eintragen: %d %v", code, out)
	}
	resp, raw = h.do("POST", "/api/v1/zusammen", `{}`, h.tok)
	nicht402(t, "Gemeinsam mit Pro", resp.StatusCode, raw)

	// Entfernen: zurück auf Gratis.
	if resp, _ := h.do("DELETE", "/api/v1/admin/lizenz", "", h.tok); resp.StatusCode != 204 {
		t.Fatalf("entfernen: %d", resp.StatusCode)
	}
	if h.lizenzKurzLesen(h.tok)["stufe"] != "gratis" {
		t.Fatal("nach dem Entfernen nicht Gratis")
	}
}

// Ablauf: 30 Tage Kulanz, dann Gratis — ohne etwas zu löschen. Profile
// über der Grenze lassen sich weiter öffnen, neue gibt es keine.
func TestLizenzKulanzUndRueckfall(t *testing.T) {
	h := paywallHarness(t, "")
	ab := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	if code, out := h.eintragen(schluessel(t, lizenz.Lizenz{Stufe: lizenz.Plus, GueltigBis: ab})); code != 200 {
		t.Fatalf("eintragen: %v", out)
	}
	// Mit Plus: sechs Profile.
	for _, name := range []string{"Lea", "Ben", "Mia", "Tom", "Ida"} {
		if resp, raw := h.do("POST", "/api/v1/admin/invites", `{}`, h.tok); resp.StatusCode != 200 {
			t.Fatalf("Einladung für %s: %d %s", name, resp.StatusCode, raw)
		}
		if _, err := h.st.CreateAccount(t.Context(), store.NewAccount{Name: name, LockKind: "pin", Secret: "4711"}); err != nil {
			t.Fatal(err)
		}
	}
	resp, raw := h.do("POST", "/api/v1/admin/invites", `{}`, h.tok)
	stufeNoetig(t, "siebtes Profil", resp.StatusCode, raw, "pro_noetig")

	// Zehn Tage nach dem Ablauf: noch Plus, in der Kulanz.
	h.api.jetzt = func() time.Time { return ab.Add(10 * 24 * time.Hour) }
	k := h.lizenzKurzLesen(h.tok)
	if k["stufe"] != "plus" || k["kulanz"] != true {
		t.Fatalf("Kulanz: %v", k)
	}
	// Nach 30 Tagen: Gratis.
	h.api.jetzt = func() time.Time { return ab.Add(lizenz.Kulanz + time.Hour) }
	k = h.lizenzKurzLesen(h.tok)
	if k["stufe"] != "gratis" {
		t.Fatalf("Rückfall: %v", k)
	}
	_, raw = h.do("GET", "/api/v1/admin/lizenz", "", h.tok)
	if !strings.Contains(string(raw), `"abgelaufen":true`) || !strings.Contains(string(raw), `"lizenz":{`) {
		t.Fatalf("Verwaltung nach Ablauf (Schlüssel bleibt eingetragen): %s", raw)
	}
	// Alle sechs Profile sind noch da und lassen sich öffnen.
	konten, _ := h.st.Accounts(t.Context())
	if len(konten) != 6 {
		t.Fatalf("Profile verschwunden: %d", len(konten))
	}
	resp, raw = h.do("POST", "/api/v1/unlock", `{"name":"Ida","secret":"4711","deviceName":"TV","deviceKind":"tv"}`, "")
	if resp.StatusCode != 200 {
		t.Fatalf("Profil über der Grenze lässt sich nicht öffnen: %d %s", resp.StatusCode, raw)
	}
	// Neue Profile nicht.
	resp, raw = h.do("POST", "/api/v1/admin/invites", `{}`, h.tok)
	stufeNoetig(t, "Profil nach Rückfall", resp.StatusCode, raw, "pro_noetig")
}

// Erneuern: höchstens einmal am Tag, nur kurz vor dem Ablauf, nur wenn
// eingeschaltet — und gesendet wird nur die Lizenz-ID.
func TestLizenzErneuern(t *testing.T) {
	var mu sync.Mutex
	var anfragen []string
	var antwort atomic.Value
	antwort.Store("")
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		anfragen = append(anfragen, string(b))
		mu.Unlock()
		if s := antwort.Load().(string); s != "" {
			_ = json.NewEncoder(w).Encode(map[string]string{"schluessel": s})
			return
		}
		http.Error(w, "gibt es noch nicht", http.StatusNotFound)
	}))
	t.Cleanup(shop.Close)
	zahl := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(anfragen)
	}

	h := paywallHarness(t, shop.URL)
	id := lizenz.NeueID()
	jetzt := time.Now()
	ab := jetzt.Add(3 * 24 * time.Hour).Truncate(time.Second)
	if code, out := h.eintragen(schluessel(t, lizenz.Lizenz{ID: id, Stufe: lizenz.Plus, GueltigBis: ab})); code != 200 {
		t.Fatalf("eintragen: %v", out)
	}
	// Ausgeschaltet: keine Anfrage.
	h.lizenzKurzLesen(h.tok)
	h.api.ArbeitAbwarten(5 * time.Second)
	if zahl() != 0 {
		t.Fatal("erneuert, ohne eingeschaltet zu sein")
	}

	// Eingeschaltet, Shop gibt es noch nicht: still, Plus bleibt.
	if resp, raw := h.do("PUT", "/api/v1/admin/lizenz/automatisch", `{"an":true}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("automatisch: %d %s", resp.StatusCode, raw)
	}
	h.lizenzKurzLesen(h.tok)
	h.api.ArbeitAbwarten(5 * time.Second)
	if zahl() != 1 {
		t.Fatalf("Anfragen: %d", zahl())
	}
	if want := `{"lizenz":"` + id + `"}`; anfragen[0] != want {
		t.Fatalf("gesendet: %s (erwartet nur %s)", anfragen[0], want)
	}
	if h.lizenzKurzLesen(h.tok)["stufe"] != "plus" {
		t.Fatal("Fehler beim Erneuern änderte die Stufe")
	}
	// Am selben Tag nicht noch einmal.
	h.api.jetzt = func() time.Time { return jetzt.Add(20 * time.Hour) }
	h.lizenzKurzLesen(h.tok)
	h.api.ArbeitAbwarten(5 * time.Second)
	if zahl() != 1 {
		t.Fatalf("zweimal am selben Tag: %d", zahl())
	}

	// Einen Tag später gibt es den Shop: neuer Schlüssel, ein Jahr länger.
	neu := schluessel(t, lizenz.Lizenz{ID: id, Stufe: lizenz.Plus, GueltigBis: ab.AddDate(1, 0, 0)})
	antwort.Store(neu)
	h.api.jetzt = func() time.Time { return jetzt.Add(25 * time.Hour) }
	h.lizenzKurzLesen(h.tok)
	h.api.ArbeitAbwarten(5 * time.Second)
	if zahl() != 2 {
		t.Fatalf("Anfragen nach einem Tag: %d", zahl())
	}
	_, raw := h.do("GET", "/api/v1/admin/lizenz", "", h.tok)
	var stand struct {
		Lizenz struct{ GueltigBis time.Time }
	}
	_ = json.Unmarshal(raw, &stand)
	if !stand.Lizenz.GueltigBis.Equal(ab.AddDate(1, 0, 0)) {
		t.Fatalf("nicht verlängert: %s", raw)
	}
	if got := h.st.Setting(t.Context(), einstLizenz, ""); got != neu {
		t.Fatal("neuer Schlüssel nicht gespeichert")
	}

	// Jetzt nicht mehr fällig (ein Jahr übrig): keine Anfrage, auch Tage später.
	h.api.jetzt = func() time.Time { return jetzt.Add(5 * 24 * time.Hour) }
	h.lizenzKurzLesen(h.tok)
	h.api.ArbeitAbwarten(5 * time.Second)
	if zahl() != 2 {
		t.Fatalf("erneuert, obwohl nicht fällig: %d", zahl())
	}

	// Ein Schlüssel mit fremder ID wird nicht übernommen.
	h.api.jetzt = func() time.Time { return ab.AddDate(1, 0, -2) }
	antwort.Store(schluessel(t, lizenz.Lizenz{Stufe: lizenz.Pro}))
	h.lizenzKurzLesen(h.tok)
	h.api.ArbeitAbwarten(5 * time.Second)
	if zahl() != 3 || h.lizenzKurzLesen(h.tok)["stufe"] != "plus" {
		t.Fatalf("fremder Schlüssel übernommen: %d", zahl())
	}
}
