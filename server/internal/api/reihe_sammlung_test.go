// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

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

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// roninTeile: die Sammlung 1001 im Zwischenspeicher — 2001 liegt in der
// Mediathek, 2002 ist ab 16, 2004 ab 6.
func (h *harness) roninTeile() {
	h.t.Helper()
	h.teileAblegen("1001",
		meta.ReihenTeil{TMDbID: 2001, Titel: "47 Ronin", Erscheint: "2013-12-25", Alter: alter(12), Details: true},
		meta.ReihenTeil{TMDbID: 2004, Titel: "47 Ronin – Kinder", Erscheint: "2015-05-01", Alter: alter(6), Details: true},
		meta.ReihenTeil{TMDbID: 2002, Titel: "47 Ronin 2", Erscheint: "2022-10-25", Alter: alter(16), Details: true})
}

func fehlendeKennungen(r reiheMitFehlenden) string {
	var k []string
	for _, f := range r.Fehlend {
		k = append(k, fmt.Sprint(f.TMDbID))
	}
	return strings.Join(k, ",")
}

// Eine NFO-Reihe mit <set tmdbcolid="…"> zeigt die fehlenden Filme — mit
// ihrem Namen aus der NFO.
func TestReiheNFOMitSammlungZeigtFehlende(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	ctx := t.Context()
	ronin := h.reiheFilm("47 Ronin", 2013, "2001", 12)
	if err := h.st.NFOReiheZuordnen(ctx, "Meine Ronin-Sammlung", "1001", ronin, 2013); err != nil {
		t.Fatal(err)
	}
	x, err := h.st.ReiheVon(ctx, ronin)
	if err != nil || x == nil || x.Source != "nfo" {
		t.Fatalf("reihe: %+v %v", x, err)
	}
	h.roninTeile()
	mara := h.gast("Mara", false, h.lib.ID)
	r, raw := h.reiheLesen(mara, x.ID)
	if fehlendeKennungen(r) != "2004,2002" || strings.Join(r.Reihenfolge, ",") != ronin+",tmdb:2004,tmdb:2002" {
		t.Fatalf("NFO-Reihe: %s", raw)
	}
	if !strings.Contains(raw, `"name":"Meine Ronin-Sammlung"`) {
		t.Fatalf("Name der NFO-Reihe verloren: %s", raw)
	}
}

// Eine Emby-Reihe ohne eigene Kennung: Die Sammlung, die ihre Filme bei
// TMDb nennen, gilt — Name und Filme der Reihe bleiben, ein Film, den TMDb
// nicht zur Sammlung zählt, hängt hinten an. Kinderprofile sehen nur, was
// sie sehen dürften.
func TestReiheEmbyOhneKennungAusFilmen(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	ctx := t.Context()
	ronin := h.reiheFilm("47 Ronin", 2013, "2001", 12)
	extra := h.reiheFilm("Ronin – Hinter den Kulissen", 2012, "9999", 0)
	id, err := h.st.EmbyReiheAnlegen(ctx, "Samurai-Abend", "", []string{ronin, extra})
	if err != nil {
		t.Fatal(err)
	}
	h.roninTeile()
	mara := h.gast("Mara", false, h.lib.ID)
	lina := h.gast("Lina", true, h.lib.ID) // Kind, bis 12

	// Noch weiss niemand, zu welcher Sammlung die Filme gehören.
	if r, raw := h.reiheLesen(mara, id); len(r.Fehlend) != 0 || r.Reihenfolge != nil {
		t.Fatalf("ohne Sammlung fehlende Filme: %s", raw)
	}
	// Was der Metadaten-Lauf merkt: 2001 gehört zu 1001, 9999 zu keiner.
	if err := h.st.FilmSammlungMerken(ctx, ronin, "1001", "tmdb"); err != nil {
		t.Fatal(err)
	}
	if err := h.st.FilmSammlungMerken(ctx, extra, "", "tmdb"); err != nil {
		t.Fatal(err)
	}
	// Die Mitgliedschaft bleibt: Der Film steht nicht in einer TMDb-Reihe.
	if x, _ := h.st.ReiheVon(ctx, ronin); x == nil || x.ID != id {
		t.Fatalf("Film aus der Emby-Reihe gefallen: %+v", x)
	}
	r, raw := h.reiheLesen(mara, id)
	if fehlendeKennungen(r) != "2004,2002" ||
		strings.Join(r.Reihenfolge, ",") != ronin+",tmdb:2004,tmdb:2002,"+extra || r.Anzahl != 2 {
		t.Fatalf("Emby-Reihe: %s", raw)
	}
	if !strings.Contains(raw, `"name":"Samurai-Abend"`) || !strings.Contains(raw, `"source":"emby"`) {
		t.Fatalf("Name oder Quelle verloren: %s", raw)
	}
	// Kind bis 12: der Teil ab 16 fehlt nicht.
	if r, raw := h.reiheLesen(lina, id); fehlendeKennungen(r) != "2004" {
		t.Fatalf("Kind: %s", raw)
	}
	// Poster eines fehlenden Films über die Emby-Reihe — für das Kind
	// nicht der Film ab 16.
	if resp, _ := h.do("GET", "/api/v1/collections/"+id+"/fehlend/2002/poster", "", lina); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Kind bekommt das Poster ab 16: %d", resp.StatusCode)
	}
}

// Eine NFO-Reihe, die mehrere Sammlungen zusammenfasst, zeigt keine
// fehlenden Filme — lieber keine als falsche.
func TestReiheGemischtOhneFehlende(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	ctx := t.Context()
	a := h.reiheFilm("47 Ronin", 2013, "2001", 12)
	b := h.reiheFilm("Iron Man", 2008, "1726", 12)
	c := h.reiheFilm("Thor", 2011, "10195", 12)
	for _, f := range []struct {
		id, sammlung string
		jahr         int
	}{{a, "1001", 2013}, {b, "131292", 2008}, {c, "131296", 2011}} {
		if err := h.st.NFOReiheZuordnen(ctx, "Marvel und mehr", "", f.id, f.jahr); err != nil {
			t.Fatal(err)
		}
		if err := h.st.FilmSammlungMerken(ctx, f.id, f.sammlung, "tmdb"); err != nil {
			t.Fatal(err)
		}
	}
	h.roninTeile()
	x, _ := h.st.ReiheVon(ctx, a)
	mara := h.gast("Mara", false, h.lib.ID)
	if r, raw := h.reiheLesen(mara, x.ID); len(r.Fehlend) != 0 || r.Anzahl != 3 {
		t.Fatalf("gemischte Reihe zeigt fehlende: %s", raw)
	}
	// Zwei gegen zwei: auch keine.
	d := h.reiheFilm("47 Ronin 2", 2022, "2002", 16)
	if err := h.st.NFOReiheZuordnen(ctx, "Marvel und mehr", "", d, 2022); err != nil {
		t.Fatal(err)
	}
	if err := h.st.FilmSammlungMerken(ctx, d, "1001", "tmdb"); err != nil {
		t.Fatal(err)
	}
	if err := h.st.FilmSammlungMerken(ctx, c, "131292", "tmdb"); err != nil {
		t.Fatal(err)
	}
	if r, raw := h.reiheLesen(mara, x.ID); len(r.Fehlend) != 0 {
		t.Fatalf("Gleichstand zeigt fehlende: %s", raw)
	}
}

// Die Sammlung aus der NFO zählt für eine Emby-Reihe — was TMDb sagt,
// geht aber vor.
func TestFilmSammlungTMDbGehtVor(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	ctx := t.Context()
	f := h.reiheFilm("47 Ronin", 2013, "2001", 12)
	if err := h.st.FilmSammlungMerken(ctx, f, "555", "nfo"); err != nil {
		t.Fatal(err)
	}
	if err := h.st.FilmSammlungMerken(ctx, f, "1001", "tmdb"); err != nil {
		t.Fatal(err)
	}
	if err := h.st.FilmSammlungMerken(ctx, f, "777", "nfo"); err != nil {
		t.Fatal(err)
	}
	if s, q, da, err := h.st.FilmSammlung(ctx, f); err != nil || !da || s != "1001" || q != "tmdb" {
		t.Fatalf("gemerkt: %q %q %v %v", s, q, da, err)
	}
}

// sammlungTMDb spielt TMDb für das Nachholen: Filme mit und ohne
// Sammlung, die Sammlung 1001. Es zählt die Anfragen nach Filmen fürs
// Nachholen (mit credits) und merkt sich, wann sie kamen.
type sammlungTMDb struct {
	mu          sync.Mutex
	nachgefragt []string
	zeiten      []time.Time
	gleich, max atomic.Int32
	sammlung    atomic.Int32
}

func falschesTMDbFuerSammlungen(t *testing.T) *sammlungTMDb {
	t.Helper()
	z := &sammlungTMDb{}
	zugehoerig := map[string]string{"2001": "1001", "2002": "1001", "2004": "1001"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/authentication":
			_, _ = w.Write([]byte(`{"success":true}`))
		case r.URL.Path == "/collection/1001":
			z.sammlung.Add(1)
			_, _ = w.Write([]byte(`{"id":1001,"parts":[
			  {"id":2001,"title":"47 Ronin","release_date":"2013-12-25"},
			  {"id":2004,"title":"47 Ronin – Kinder","release_date":"2015-05-01"},
			  {"id":2002,"title":"47 Ronin 2","release_date":"2022-10-25"}]}`))
		case strings.HasPrefix(r.URL.Path, "/movie/"):
			id := strings.TrimPrefix(r.URL.Path, "/movie/")
			if strings.Contains(r.URL.Query().Get("append_to_response"), "credits") {
				n := z.gleich.Add(1)
				for {
					m := z.max.Load()
					if n <= m || z.max.CompareAndSwap(m, n) {
						break
					}
				}
				z.mu.Lock()
				z.nachgefragt = append(z.nachgefragt, id)
				z.zeiten = append(z.zeiten, time.Now())
				z.mu.Unlock()
				time.Sleep(10 * time.Millisecond)
				z.gleich.Add(-1)
			}
			if id == "404" {
				http.NotFound(w, r)
				return
			}
			alter := map[string]string{"2001": "12", "2004": "6", "2002": "16"}[id]
			j := map[string]any{"id": json.Number(id), "title": "Film " + id, "status": "Released",
				"releases": map[string]any{"countries": []any{map[string]string{"iso_3166_1": "DE", "certification": alter}}}}
			if c := zugehoerig[id]; c != "" {
				j["belongs_to_collection"] = map[string]any{"id": json.Number(c), "name": "Sammlung " + c}
			}
			_ = json.NewEncoder(w).Encode(j)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("BOBCINE_TMDB_URL", srv.URL)
	return z
}

// Bestehende Bibliotheken: Das Nachholen fragt im Hintergrund je Reihe
// nur so viele Filme, bis die Sammlung feststeht — einen nach dem
// anderen, mit Pause, ohne Stand weiterzurücken. Danach zeigen die
// Emby-Reihen fehlende Filme, eine Emby-Reihe mit einem Film ebenso; ein
// zweiter Lauf fragt nichts mehr.
func TestReiheSammlungNachholen(t *testing.T) {
	z := falschesTMDbFuerSammlungen(t)
	h := newHarness(t)
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"tmdbKey":"eyJtest"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("schlüssel: %d %s", resp.StatusCode, raw)
	}
	reiheVorholenPause, reiheSammlungPause = 0, 40*time.Millisecond
	t.Cleanup(func() { reiheVorholenPause, reiheSammlungPause = 2*time.Second, time.Second })
	ctx := t.Context()

	// Zwei Filme, einer davon in der Sammlung 1001: Erst nach beiden
	// steht fest, dass sie gilt.
	a := h.reiheFilm("47 Ronin", 2013, "2001", 12)
	c := h.reiheFilm("Samurai Doku", 2016, "7001", 0)
	gross, err := h.st.EmbyReiheAnlegen(ctx, "Samurai-Abend", "", []string{a, c})
	if err != nil {
		t.Fatal(err)
	}
	// Ein Film allein: Eine Anfrage genügt.
	d := h.reiheFilm("47 Ronin – Kinder", 2015, "2004", 6)
	einzeln, err := h.st.EmbyReiheAnlegen(ctx, "Kinder-Ronin", "", []string{d})
	if err != nil {
		t.Fatal(err)
	}
	// Eine NFO-Reihe ohne Sammlung: wird geprüft, bekommt aber keine.
	e := h.reiheFilm("Fremd A", 2001, "7101", 0)
	f := h.reiheFilm("Fremd B", 2002, "404", 0)
	for _, id := range []string{e, f} {
		if err := h.st.NFOReiheZuordnen(ctx, "Gemischt", "", id, 2001); err != nil {
			t.Fatal(err)
		}
	}
	// Eine Emby-Reihe, deren Film schon geprüft ist: keine Anfrage.
	g := h.reiheFilm("Schon geprüft", 2003, "7201", 0)
	if err := h.st.FilmSammlungMerken(ctx, g, "", "tmdb"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.EmbyReiheAnlegen(ctx, "Geprüft", "", []string{g}); err != nil {
		t.Fatal(err)
	}
	mara := h.gast("Mara", false, h.lib.ID)

	vorher := store.StandHart()
	h.svr().ReihenEinzelnVorholen(ctx)
	h.warteVorholen(1)
	if store.StandHart() != vorher {
		t.Fatal("das Nachholen hat Stand weitergerückt")
	}
	z.mu.Lock()
	gefragt := strings.Join(z.nachgefragt, ",")
	zeiten := append([]time.Time(nil), z.zeiten...)
	z.mu.Unlock()
	// Samurai-Abend: 2001 und 7001; Kinder-Ronin: 2004; Gemischt: 7101
	// und 404 (TMDb kennt ihn nicht); Geprüft: nichts.
	for _, k := range []string{"2001", "7001", "2004", "7101", "404"} {
		if !strings.Contains(","+gefragt+",", ","+k+",") {
			t.Fatalf("%s nicht nachgefragt: %s", k, gefragt)
		}
	}
	if len(zeiten) != 5 {
		t.Fatalf("zu viel gefragt: %s", gefragt)
	}
	if z.max.Load() != 1 {
		t.Fatalf("%d Anfragen gleichzeitig", z.max.Load())
	}
	for i := 1; i < len(zeiten); i++ {
		if d := zeiten[i].Sub(zeiten[i-1]); d < 40*time.Millisecond {
			t.Fatalf("keine Pause zwischen zwei Filmen: %v", d)
		}
	}
	// Die Teile der Sammlung sind danach auch schon geholt — einmal.
	if n := z.sammlung.Load(); n != 1 {
		t.Fatalf("Sammlung %d-mal geholt", n)
	}

	// Beide Emby-Reihen tragen jetzt die Sammlung 1001 — sie sind eine
	// Reihe (store/reihen_gruppen.go), geführt von der grösseren. 2004
	// liegt in der Mediathek: Er fehlt nicht. Der Film ohne Sammlung hängt
	// hinten an.
	r, raw := h.reiheLesen(mara, gross)
	if fehlendeKennungen(r) != "2002" || strings.Join(r.Reihenfolge, ",") != a+","+d+",tmdb:2002,"+c ||
		!strings.Contains(raw, `"name":"Samurai-Abend"`) || !strings.Contains(raw, `"teileGesamt":4`) {
		t.Fatalf("Samurai-Abend: %s", raw)
	}
	// Die ID der anderen führt zur selben Reihe.
	r, raw = h.reiheLesen(mara, einzeln)
	if r.ID != gross || strings.Join(r.Reihenfolge, ",") != a+","+d+",tmdb:2002,"+c {
		t.Fatalf("Kinder-Ronin: %s", raw)
	}

	// Ein zweiter Lauf fragt nichts mehr.
	h.svr().ReihenEinzelnVorholen(ctx)
	h.warteVorholen(2)
	z.mu.Lock()
	n := len(z.nachgefragt)
	z.mu.Unlock()
	if n != 5 || z.sammlung.Load() != 1 {
		t.Fatalf("zweiter Lauf fragt wieder: %d Filme, %d Sammlungen", n, z.sammlung.Load())
	}
	x, _ := h.st.ReiheVon(ctx, e)
	if x == nil || x.TMDbSammlung() != "" {
		t.Fatalf("gemischte Reihe hat eine Sammlung: %+v", x)
	}
}

// Nach dem Nachholen zeigt eine Emby-Reihe mit einem Film die fehlenden
// Teile — und erscheint in der Liste; für ein Kind nur, was es sehen darf.
func TestReiheSammlungNachholenEinFilm(t *testing.T) {
	falschesTMDbFuerSammlungen(t)
	h := newHarness(t)
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"tmdbKey":"eyJtest"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("schlüssel: %d %s", resp.StatusCode, raw)
	}
	reiheVorholenPause, reiheSammlungPause = 0, 0
	t.Cleanup(func() { reiheVorholenPause, reiheSammlungPause = 2*time.Second, time.Second })
	ctx := t.Context()
	a := h.reiheFilm("47 Ronin", 2013, "2001", 12)
	id, err := h.st.EmbyReiheAnlegen(ctx, "Ronin aus Emby", "", []string{a})
	if err != nil {
		t.Fatal(err)
	}
	mara := h.gast("Mara", false, h.lib.ID)
	lina := h.gast("Lina", true, h.lib.ID)
	if got := h.reihenNamen("/api/v1/collections", mara); got != "Ronin aus Emby:1" {
		t.Fatalf("Emby-Reihe mit einem Film: %q", got)
	}
	h.svr().ReihenEinzelnVorholen(ctx)
	h.warteVorholen(1)
	if got := h.reihenNamen("/api/v1/collections", mara); got != "Ronin aus Emby:1" {
		t.Fatalf("nach dem Nachholen: %q", got)
	}
	r, raw := h.reiheLesen(mara, id)
	if fehlendeKennungen(r) != "2004,2002" || strings.Join(r.Reihenfolge, ",") != a+",tmdb:2004,tmdb:2002" {
		t.Fatalf("Erwachsen: %s", raw)
	}
	if r, raw := h.reiheLesen(lina, id); fehlendeKennungen(r) != "2004" {
		t.Fatalf("Kind: %s", raw)
	}
	// Eine TMDb-Reihe mit einem Film zählt wie bisher.
	if got := h.reihenNamen("/api/v1/collections?limit=12", mara); got != "" {
		t.Fatalf("Startseite zeigt eine Reihe mit einem Film: %q", got)
	}
}
