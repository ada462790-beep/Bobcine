// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/store"
)

const (
	texteEN = "A detective returns to his home town to solve a murder that reminds him of his own past and the people he left behind."
	texteDE = "Ein Ermittler kehrt in seine Heimatstadt zurück, um einen Mord aufzuklären, der ihn an seine eigene Vergangenheit erinnert."
)

// warteTexte wartet, bis der Nachhol-Lauf n-mal fertig ist.
func (h *harness) warteTexte(n int64) {
	h.t.Helper()
	frist := time.Now().Add(10 * time.Second)
	for h.svr().texte.gelaufen.Load() < n {
		if time.Now().After(frist) {
			h.t.Fatal("Nachhol-Lauf wurde nicht fertig")
		}
		time.Sleep(10 * time.Millisecond)
	}
	<-h.svr().begleiter.alleFertig()
}

// Der Nachhol-Lauf holt englische Beschreibungen bestehender Titel in der
// eingestellten Sprache (de-CH → de-DE) nach: einer nach dem anderen, mit
// Pause, nur für Titel, die es brauchen; von Hand bearbeitete bleiben;
// der zweite Lauf fragt nicht noch einmal.
func TestTexteNachholenGedrosselt(t *testing.T) {
	var mu sync.Mutex
	var gefragt []string
	var zeiten []time.Time
	var gleichzeitig, hoechstens atomic.Int32
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/authentication":
			_, _ = w.Write([]byte(`{"success":true}`))
		case strings.HasPrefix(r.URL.Path, "/movie/"):
			n := gleichzeitig.Add(1)
			for {
				h := hoechstens.Load()
				if n <= h || hoechstens.CompareAndSwap(h, n) {
					break
				}
			}
			mu.Lock()
			gefragt = append(gefragt, strings.TrimPrefix(r.URL.Path, "/movie/")+"?"+r.URL.Query().Get("language"))
			zeiten = append(zeiten, time.Now())
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			gleichzeitig.Add(-1)
			// Für de-CH leer, die deutsche Fassung unter de-DE.
			fmt.Fprintf(w, `{"id":1,"title":"Heimkehr","overview":"","original_language":"en",
			  "translations":{"translations":[
			    {"iso_639_1":"en","iso_3166_1":"US","data":{"title":"Homecoming","overview":%q}},
			    {"iso_639_1":"de","iso_3166_1":"DE","data":{"title":"Heimkehr","overview":%q}}]}}`, texteEN, texteDE)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tmdb.Close)
	t.Setenv("BOBCINE_TMDB_URL", tmdb.URL)
	h := newHarness(t)
	ctx := t.Context()
	_ = h.st.SetSetting(ctx, "meta.language", "de-CH")
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"tmdbKey":"eyJtest"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("schlüssel: %d %s", resp.StatusCode, raw)
	}
	textePause, texteHaeppchen = 40*time.Millisecond, 2
	t.Cleanup(func() { textePause, texteHaeppchen = 150*time.Millisecond, 25 })

	film := func(name, tmdbID, text string) string {
		id := h.reiheFilm(name, 2010, tmdbID, 12)
		it, _ := h.st.Item(ctx, id)
		it.Overview = text
		if err := h.st.UpsertItem(ctx, it); err != nil {
			t.Fatal(err)
		}
		return id
	}
	englisch := []string{film("A", "501", texteEN), film("B", "502", texteEN), film("C", "503", "")}
	deutsch := film("D", "504", texteDE)
	kurz := film("E", "506", "Short text.")
	vonHand := film("F", "505", texteEN)
	eigen := "My very own text which I wrote about this film and which must stay exactly as it is."
	if err := h.st.MetadatenVonHand(ctx, vonHand, store.Handbearbeitung{Overview: &eigen}); err != nil {
		t.Fatal(err)
	}

	h.svr().TexteSpracheNachholen(ctx)
	h.warteTexte(1)

	mu.Lock()
	anfragen := append([]string(nil), gefragt...)
	z := append([]time.Time(nil), zeiten...)
	mu.Unlock()
	if len(anfragen) != 3 {
		t.Fatalf("TMDb gefragt: %v, erwartet die drei englischen/leeren", anfragen)
	}
	for _, a := range anfragen {
		if strings.HasPrefix(a, "504") || strings.HasPrefix(a, "505") || strings.HasPrefix(a, "506") || !strings.HasSuffix(a, "?de-CH") {
			t.Errorf("unnötig oder falsch gefragt: %s", a)
		}
	}
	if hoechstens.Load() != 1 {
		t.Errorf("%d Anfragen gleichzeitig, erwartet eine nach der anderen", hoechstens.Load())
	}
	for i := 1; i < len(z); i++ {
		if d := z[i].Sub(z[i-1]); d < 30*time.Millisecond {
			t.Errorf("zwischen zwei Titeln nur %v Pause", d)
		}
	}
	for _, id := range englisch {
		if it, _ := h.st.Item(ctx, id); it.Overview != texteDE {
			t.Errorf("%s: %q", id, it.Overview)
		}
	}
	if it, _ := h.st.Item(ctx, vonHand); it.Overview != eigen {
		t.Errorf("von Hand bearbeitet überschrieben: %q", it.Overview)
	}
	if it, _ := h.st.Item(ctx, deutsch); it.Overview != texteDE {
		t.Errorf("deutscher Text verändert: %q", it.Overview)
	}
	if it, _ := h.st.Item(ctx, kurz); it.Overview != "Short text." {
		t.Errorf("kurzer (unsicherer) Text verändert: %q", it.Overview)
	}
	if s := h.svr().texte.stand(); s.Laeuft || s.Gesamt != 0 {
		t.Errorf("Stand nach dem Lauf: %+v", s)
	}
	zeilen, _ := h.st.RecentLog(ctx, "all", 50)
	var protokoll []string
	for _, l := range zeilen {
		protokoll = append(protokoll, l.Message)
	}
	if p := strings.Join(protokoll, "\n"); !strings.Contains(p, "Beschreibungen: 3 Titel") ||
		!strings.Contains(p, "3 Titel und 0 Reihen in der eingestellten Sprache nachgeholt") {
		t.Errorf("Protokoll: %s", p)
	}

	// Ein zweiter Lauf: alles passt oder ist nachgeschaut — keine Anfrage.
	h.svr().TexteSpracheNachholen(ctx)
	h.warteTexte(2)
	mu.Lock()
	n := len(gefragt)
	mu.Unlock()
	if n != 3 {
		t.Errorf("zweiter Lauf fragte TMDb: %d Anfragen", n)
	}

	// Die Verwaltung zeigt den Stand und den (ausgeschalteten) Dienst.
	resp, raw := h.do("GET", "/api/v1/admin/metadata", "", h.tok)
	var quellen struct {
		Texte       TexteStand     `json:"texte"`
		Uebersetzen map[string]any `json:"uebersetzen"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(raw, &quellen) != nil || quellen.Uebersetzen["dienst"] != "" || quellen.Uebersetzen["bereit"] != false {
		t.Errorf("Datenquellen: %d %s", resp.StatusCode, raw)
	}
}

// Die Einstellungen des Übersetzungsdienstes: Schlüssel gehen nie wieder
// heraus, eine falsche Adresse wird abgelehnt, die Kennzeichnung erscheint
// in der Detailansicht.
func TestUebersetzenEinstellenUndKennzeichnen(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	if resp, _ := h.do("PUT", "/api/v1/admin/metadata", `{"uebersetzen":{"dienst":"libretranslate","libreUrl":"ftp://x"}}`, h.tok); resp.StatusCode != 400 {
		t.Errorf("falsche Adresse: %d", resp.StatusCode)
	}
	if resp, _ := h.do("PUT", "/api/v1/admin/metadata", `{"uebersetzen":{"dienst":"irgendwas"}}`, h.tok); resp.StatusCode != 400 {
		t.Errorf("unbekannter Dienst: %d", resp.StatusCode)
	}
	resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"uebersetzen":{"dienst":"deepl","deeplKey":"geheim:fx"}}`, h.tok)
	if resp.StatusCode != 200 || strings.Contains(string(raw), "geheim") || !strings.Contains(string(raw), `"deeplHinterlegt":true`) {
		t.Errorf("speichern: %d %s", resp.StatusCode, raw)
	}
	h.warteTexte(0)

	id := h.reiheFilm("Film", 2010, "", 12)
	it, _ := h.st.Item(ctx, id)
	it.Overview = "Ein übersetzter Text."
	_ = h.st.UpsertItem(ctx, it)
	_ = h.st.UebersetzungMerken(ctx, id, store.Uebersetzung{Sprache: "de-DE", Quelle: "x", Text: it.Overview, Dienst: "deepl"})
	_, raw = h.do("GET", "/api/v1/items/"+id, "", h.tok)
	if !strings.Contains(string(raw), `"overviewMaschinell":"deepl"`) || !strings.Contains(string(raw), `"beschreibungMaschinell":true`) {
		t.Errorf("Kennzeichnung fehlt: %s", raw)
	}
	// Von Hand geändert: kein Hinweis mehr.
	it.Overview = "Selbst geschrieben."
	_ = h.st.UpsertItem(ctx, it)
	_, raw = h.do("GET", "/api/v1/items/"+id, "", h.tok)
	if strings.Contains(string(raw), `"beschreibungMaschinell"`) || strings.Contains(string(raw), `"overviewMaschinell"`) {
		t.Errorf("Hinweis trotz eigener Beschreibung: %s", raw)
	}
}
