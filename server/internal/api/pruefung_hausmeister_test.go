// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// Scheitert ein Durchlauf immer wieder, ohne dass „zuletzt geprüft"
// weiterrückt, zieht sich der Hausmeister zurück: 15 Minuten, eine
// Stunde, vier Stunden — danach erst zur nächsten Planzeit. Früher ging
// es fest alle 15 Minuten, rund um die Uhr.
func TestHausmeisterRueckzug(t *testing.T) {
	zuletzt := time.Date(2026, 12, 1, 4, 0, 0, 0, time.Local)
	lib := store.Library{ID: "lib1", ScanAt: "04:00", ScannedAt: &zuletzt}
	start := time.Date(2026, 12, 2, 4, 1, 0, 0, time.Local)

	v, da := versuch{}, false
	if nochWarten(v, da, lib, start) {
		t.Fatal("erster Versuch muss gleich laufen")
	}
	v, da = naechsterVersuch(v, da, lib, start), true
	jetzt := start
	for i, abstand := range rueckzugAbstaende {
		if !nochWarten(v, da, lib, jetzt.Add(abstand-time.Minute)) {
			t.Fatalf("Versuch %d: vor Ablauf von %v schon wieder", i+2, abstand)
		}
		jetzt = jetzt.Add(abstand)
		if nochWarten(v, da, lib, jetzt) {
			t.Fatalf("Versuch %d: nach %v noch immer gewartet", i+2, abstand)
		}
		v = naechsterVersuch(v, da, lib, jetzt)
	}
	if v.versuche != 4 {
		t.Fatalf("versuche = %d, erwartet 4", v.versuche)
	}
	// Danach: erst zur nächsten Planzeit (morgen 4 Uhr), nicht vorher.
	if !nochWarten(v, da, lib, jetzt.Add(8*time.Hour)) {
		t.Fatal("nach dem dritten Rückzug vor der nächsten Planzeit wieder versucht")
	}
	morgen := time.Date(2026, 12, 3, 4, 0, 0, 0, time.Local)
	if nochWarten(v, da, lib, morgen) {
		t.Fatal("zur nächsten Planzeit nicht wieder versucht")
	}
	// Rückt „zuletzt geprüft" weiter, beginnt alles von vorn.
	neu := morgen
	lib.ScannedAt = &neu
	if nochWarten(v, da, lib, morgen.Add(time.Minute)) {
		t.Fatal("nach geglücktem Durchlauf noch im Rückzug")
	}
	if n := naechsterVersuch(v, da, lib, morgen).versuche; n != 1 {
		t.Fatalf("Zähler nach geglücktem Durchlauf = %d", n)
	}
}

// Die Fälligkeit liest nur die Tabelle library, ohne die Titel zu zählen.
func TestFaelligOhneZaehlen(t *testing.T) {
	h := newHarness(t)
	h.film("Eins", 1)
	h.film("Zwei", 1)
	schmal, err := h.st.LibrariesOhneZahl(t.Context())
	if err != nil || len(schmal) != 1 {
		t.Fatalf("LibrariesOhneZahl: %v %v", schmal, err)
	}
	if schmal[0].Count != 0 || schmal[0].ID != h.lib.ID || schmal[0].ScanAt == "" {
		t.Fatalf("unerwartet: %+v", schmal[0])
	}
	voll, _ := h.st.Libraries(t.Context())
	if voll[0].Count != 2 {
		t.Fatalf("Libraries zählt nicht mehr: %d", voll[0].Count)
	}
	// Noch nie geprüft: fällig.
	if f, err := h.st.Faellig(t.Context()); err != nil || len(f) != 1 {
		t.Fatalf("Faellig: %v %v", f, err)
	}
}

// Standbilder und Vorschau-Clips verschwundener Titel gehen weg — die
// Kennung kommt wie bisher aus dem Namen bis zum ersten Punkt.
func TestVerwaisteStandbilderMitMenge(t *testing.T) {
	h := newHarness(t)
	id, _ := h.film("Bleibt", 1)
	var bleiben, weg []string
	for _, ordner := range []string{h.api.standbildOrdner(), h.api.vorschauOrdner()} {
		_ = os.MkdirAll(ordner, 0o755)
		bleiben = append(bleiben, filepath.Join(ordner, id+".jpg"), filepath.Join(ordner, id+".12.jpg"))
		weg = append(weg, filepath.Join(ordner, "itm-gibtsnicht.jpg"))
	}
	for _, p := range append(append([]string{}, bleiben...), weg...) {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if n := h.api.verwaisteBilderWeg(t.Context()); n < len(weg) {
		t.Fatalf("nur %d weg", n)
	}
	for _, p := range bleiben {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("Bild eines vorhandenen Titels weg: %s", p)
		}
	}
	for _, p := range weg {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("verwaistes Bild noch da: %s", p)
		}
	}
}

// SetResolver tauscht die Quelle aus, während andere lesen — ohne
// Wettlauf (mit -race geprüft), und nil wird nicht angenommen.
func TestSetResolverOhneWettlauf(t *testing.T) {
	h := newHarness(t)
	alt := h.api.metaR()
	neu, err := meta.NewResolver(h.st, t.TempDir(), meta.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if m := h.api.metaR(); m == nil {
					t.Error("metaR nil")
					return
				}
			}
		}()
	}
	for j := 0; j < 200; j++ {
		if j%2 == 0 {
			h.api.SetResolver(neu)
		} else {
			h.api.SetResolver(alt)
		}
	}
	wg.Wait()
	h.api.SetResolver(neu)
	h.api.SetResolver(nil)
	if h.api.metaR() != neu {
		t.Fatal("SetResolver(nil) hat die Quelle weggenommen")
	}
}

// Wird eine Einstellung abgelehnt, bleibt auch der Name, wie er war.
func TestUpdateMePruefenVorSchreiben(t *testing.T) {
	h := newHarness(t)
	resp, raw := h.do("PATCH", "/api/v1/me", `{"name":"Neuer Name","prefs":{"intern.x":"1"}}`, h.tok)
	if resp.StatusCode != 400 {
		t.Fatalf("erwartet 400, war %d %s", resp.StatusCode, raw)
	}
	_, raw = h.do("GET", "/api/v1/me", "", h.tok)
	var me struct{ Account struct{ Name string } }
	_ = json.Unmarshal(raw, &me)
	if me.Account.Name != "Alex" {
		t.Fatalf("Name trotz abgelehnter Einstellung geändert: %q", me.Account.Name)
	}
	// Alles gültig: wird gespeichert.
	if resp, raw := h.do("PATCH", "/api/v1/me", `{"name":"Neuer Name","prefs":{"shareRatings":"1"}}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("gültige Änderung: %d %s", resp.StatusCode, raw)
	}
	_, raw = h.do("GET", "/api/v1/me", "", h.tok)
	_ = json.Unmarshal(raw, &me)
	if me.Account.Name != "Neuer Name" {
		t.Fatalf("Name nicht gespeichert: %q", me.Account.Name)
	}
}

// Negative Stelle oder Länge: 400, nichts gespeichert.
func TestFortschrittNegativAbgewiesen(t *testing.T) {
	h := newHarness(t)
	id, _ := h.film("Negativ", 1)
	for _, body := range []string{`{"positionMs":-1,"durationMs":5400000}`, `{"positionMs":1000,"durationMs":-5}`} {
		if resp, raw := h.do("POST", "/api/v1/items/"+id+"/progress", body, h.tok); resp.StatusCode != 400 {
			t.Fatalf("%s: erwartet 400, war %d %s", body, resp.StatusCode, raw)
		}
	}
	if resp, raw := h.do("POST", "/api/v1/items/"+id+"/progress", `{"positionMs":60000,"durationMs":5400000}`, h.tok); resp.StatusCode != 204 {
		t.Fatalf("gültiger Stand: %d %s", resp.StatusCode, raw)
	}
}

// Eine gemerkte Antwort vom Vortag gilt nicht mehr: /me zählt, was in den
// letzten sieben Tagen neu kam, und das ändert sich ohne jedes Schreiben.
func TestAntwortVomVortagNichtGeliefert(t *testing.T) {
	h := newHarness(t)
	h.film("Erster", 1)
	h.startseitenTitel()
	if _, ausSpeicher := h.startseitenTitel(); !ausSpeicher {
		t.Fatal("zweite Anfrage nicht aus dem Speicher")
	}
	gestern := time.Now().AddDate(0, 0, -1)
	h.api.antworten.mu.Lock()
	for _, e := range h.api.antworten.m {
		e.zeit = gestern
	}
	h.api.antworten.mu.Unlock()
	if _, ausSpeicher := h.startseitenTitel(); ausSpeicher {
		t.Fatal("Antwort vom Vortag aus dem Speicher geliefert")
	}
	if !vonHeute(time.Now(), time.Now()) || vonHeute(gestern, time.Now()) {
		t.Fatal("vonHeute stimmt nicht")
	}
}

// Der Untertitel-Wächter macht nur einen Durchgang, wenn seit dem letzten
// etwas Neues kam (ein Durchlauf, eine Einstellung) — und einmal nach dem
// Start.
func TestUntertitelWaechterNurMitAnlass(t *testing.T) {
	h := newHarness(t)
	z := utZustand{zuletzt: -1}
	if !h.api.untertitelSchritt(t.Context(), &z) {
		t.Fatal("erster Blick nach dem Start ohne Durchgang")
	}
	if h.api.untertitelSchritt(t.Context(), &z) {
		t.Fatal("Durchgang ohne Anlass")
	}
	h.api.untertitelAnstossen()
	if !h.api.untertitelSchritt(t.Context(), &z) {
		t.Fatal("kein Durchgang nach dem Anstossen")
	}
	// Eine geänderte Einstellung stösst ebenfalls an.
	h.do("PUT", "/api/v1/admin/untertitel", `{"tageslimit":5}`, h.tok)
	if !h.api.untertitelSchritt(t.Context(), &z) {
		t.Fatal("kein Durchgang nach geänderter Einstellung")
	}
}
