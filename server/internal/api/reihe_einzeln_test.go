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
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// einzelReihe: nur „47 Ronin" (2001) in der TMDb-Reihe 1001.
func (h *harness) einzelReihe() (reihe, ronin string) {
	h.t.Helper()
	ronin = h.reiheFilm("47 Ronin", 2013, "2001", 12)
	if err := h.st.TMDbReiheZuordnen(h.t.Context(), "1001", "47 Ronin", ronin, 2013); err != nil {
		h.t.Fatal(err)
	}
	x, err := h.st.ReiheVon(h.t.Context(), ronin)
	if err != nil || x == nil {
		h.t.Fatalf("reihe: %v", err)
	}
	return x.ID, ronin
}

// teileAblegen schreibt den Zwischenspeicher einer Sammlung — frisch und
// in der Sprache der Metadaten, damit niemand TMDb fragt.
func (h *harness) teileAblegen(sammlung string, teile ...meta.ReihenTeil) {
	h.t.Helper()
	roh, _ := json.Marshal(teile)
	if err := h.st.ReiheTMDbSchreiben(h.t.Context(), sammlung, h.svr().meta.MetaSprache(), string(roh), time.Now()); err != nil {
		h.t.Fatal(err)
	}
	// Wie nach reiheTeileHolenMit: Die gemerkte Liste der Reihen verfällt.
	h.svr().antworten.vergessen("/api/v1/collections")
}

func alter(n int) *int { return &n }

// reihenNamen: die Namen in GET /collections (oder einer Variante).
func (h *harness) reihenNamen(weg, tok string) string {
	h.t.Helper()
	resp, raw := h.do("GET", weg, "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("%s: %d %s", weg, resp.StatusCode, raw)
	}
	var rs []struct {
		Name   string
		Anzahl int
	}
	if err := json.Unmarshal(raw, &rs); err != nil {
		h.t.Fatal(err, string(raw))
	}
	var n []string
	for _, r := range rs {
		n = append(n, fmt.Sprintf("%s:%d", r.Name, r.Anzahl))
	}
	return strings.Join(n, ",")
}

// sucheReihen: die Namen der Reihen in der Suche.
func (h *harness) sucheReihen(q, tok string) string {
	h.t.Helper()
	_, raw := h.do("GET", "/api/v1/search?q="+q, "", tok)
	var a struct {
		Reihen []struct{ Name string }
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		h.t.Fatal(err, string(raw))
	}
	var n []string
	for _, r := range a.Reihen {
		n = append(n, r.Name)
	}
	return strings.Join(n, ",")
}

// Eine TMDb-Reihe mit nur einem vorhandenen Film zeigt sich überall, wenn
// ihre Sammlung laut Zwischenspeicher weitere Teile hat, die das Profil
// sehen dürfte — die Startseite zählt weiter nur vorhandene Filme.
func TestReiheMitEinemFilmZeigtSich(t *testing.T) {
	h, z := mitReihenTMDb(t)
	reihe, ronin := h.einzelReihe()
	mara := h.gast("Mara", false, h.lib.ID) // erwachsen, „ungeprüft" erlaubt
	lina := h.gast("Lina", true, h.lib.ID)  // Kind, bis 12, ohne „ungeprüft"

	// Ohne Zwischenspeicher: nirgends (wie bisher).
	if got := h.reihenNamen("/api/v1/collections", mara); got != "" {
		t.Fatalf("ohne Zwischenspeicher sichtbar: %s", got)
	}
	if resp, _ := h.do("GET", "/api/v1/collections/"+reihe, "", mara); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("ohne Zwischenspeicher öffnet sich die Reihe: %d", resp.StatusCode)
	}

	// Drei Teile: der vorhandene, einer ab 16, einer ohne Freigabe.
	h.teileAblegen("1001",
		meta.ReihenTeil{TMDbID: 2001, Titel: "47 Ronin", Erscheint: "2013-12-25", Alter: alter(12), Details: true},
		meta.ReihenTeil{TMDbID: 2002, Titel: "47 Ronin 2", Erscheint: "2022-10-25", Alter: alter(16), Details: true},
		meta.ReihenTeil{TMDbID: 2003, Titel: "47 Ronin 3", Erscheint: "2099-01-01", Status: "Planned", Details: true})

	// Liste, Reihe, Suche, Detailseite, Bild der Reihe.
	if got := h.reihenNamen("/api/v1/collections", mara); got != "47 Ronin:1" {
		t.Fatalf("Liste: %q", got)
	}
	r, raw := h.reiheLesen(mara, reihe)
	if r.Anzahl != 1 || len(r.Fehlend) != 2 ||
		strings.Join(r.Reihenfolge, ",") != ronin+",tmdb:2002,tmdb:2003" {
		t.Fatalf("Reihe: %s", raw)
	}
	if got := h.sucheReihen("ronin", mara); got != "47 Ronin" {
		t.Fatalf("Suche: %q", got)
	}
	if _, raw := h.do("GET", "/api/v1/items/"+ronin, "", mara); !strings.Contains(string(raw), `"collection"`) {
		t.Fatalf("Detailseite ohne Reihe: %s", raw)
	}
	// Die Startseite bleibt bei zwei vorhandenen Filmen.
	if got := h.reihenNamen("/api/v1/collections?limit=12", mara); got != "" {
		t.Fatalf("Startseite zeigt die Reihe mit einem Film: %s", got)
	}
	if got := h.reihenNamen("/api/v1/collections?mindestens=2", mara); got != "" {
		t.Fatalf("mindestens=2 zeigt die Reihe mit einem Film: %s", got)
	}

	// Das Kind dürfte keinen der fehlenden Teile sehen: nirgends.
	if got := h.reihenNamen("/api/v1/collections", lina); got != "" {
		t.Fatalf("Kind sieht die Reihe: %s", got)
	}
	if resp, _ := h.do("GET", "/api/v1/collections/"+reihe, "", lina); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Kind öffnet die Reihe: %d", resp.StatusCode)
	}
	if got := h.sucheReihen("ronin", lina); got != "" {
		t.Fatalf("Kind findet die Reihe: %q", got)
	}
	if _, raw := h.do("GET", "/api/v1/items/"+ronin, "", lina); strings.Contains(string(raw), `"collection"`) {
		t.Fatalf("Kind sieht die Reihe auf der Detailseite: %s", raw)
	}

	// Kommt ein Teil ab 6 dazu, sieht auch das Kind die Reihe — mit genau
	// diesem fehlenden Film.
	h.teileAblegen("1001",
		meta.ReihenTeil{TMDbID: 2001, Titel: "47 Ronin", Erscheint: "2013-12-25", Alter: alter(12), Details: true},
		meta.ReihenTeil{TMDbID: 2002, Titel: "47 Ronin 2", Erscheint: "2022-10-25", Alter: alter(16), Details: true},
		meta.ReihenTeil{TMDbID: 2004, Titel: "47 Ronin – Kinder", Erscheint: "2015-05-01", Alter: alter(6), Details: true})
	if got := h.reihenNamen("/api/v1/collections", lina); got != "47 Ronin:1" {
		t.Fatalf("Kind mit erlaubtem Teil: %q", got)
	}
	if r, raw := h.reiheLesen(lina, reihe); len(r.Fehlend) != 1 || r.Fehlend[0].TMDbID != 2004 {
		t.Fatalf("Kind: %s", raw)
	}
	if n := z.sammlung.Load(); n != 0 {
		t.Fatalf("TMDb gefragt, obwohl der Zwischenspeicher frisch ist: %d", n)
	}
}

// Liegt der andere Teil in einer Bibliothek, die das Profil nicht sieht,
// ist er nicht „fehlend" — die Reihe zeigt sich dann nicht.
func TestReiheMitEinemFilmVerborgeneBibliothek(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	reihe, _ := h.einzelReihe()
	mara := h.gast("Mara", false, h.lib.ID)
	geheim, err := h.st.CreateLibrary(t.Context(), "Geheim", "movie", t.TempDir(), "de")
	if err != nil {
		t.Fatal(err)
	}
	it := &store.Item{LibraryID: geheim.ID, Kind: "movie", Title: "47 Ronin 2", Year: 2022,
		MatchState: "matched", AgeYears: alter(16)}
	if err := h.st.UpsertItem(t.Context(), it); err != nil {
		t.Fatal(err)
	}
	if err := h.st.SetSourceID(t.Context(), it.ID, "tmdb", "2002"); err != nil {
		t.Fatal(err)
	}
	h.teileAblegen("1001",
		meta.ReihenTeil{TMDbID: 2001, Titel: "47 Ronin", Alter: alter(12), Details: true},
		meta.ReihenTeil{TMDbID: 2002, Titel: "47 Ronin 2", Alter: alter(16), Details: true})
	if got := h.reihenNamen("/api/v1/collections", mara); got != "" {
		t.Fatalf("Reihe sichtbar durch einen verborgenen Film: %s", got)
	}
	if resp, _ := h.do("GET", "/api/v1/collections/"+reihe, "", mara); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Reihe öffnet sich: %d", resp.StatusCode)
	}
}

// warteVorholen wartet, bis das Vorabholen n-mal fertig ist.
func (h *harness) warteVorholen(n int64) {
	h.t.Helper()
	frist := time.Now().Add(10 * time.Second)
	for h.svr().reihenVorholen.gelaufen.Load() < n {
		if time.Now().After(frist) {
			h.t.Fatal("Vorabholen wurde nicht fertig")
		}
		time.Sleep(10 * time.Millisecond)
	}
	<-h.svr().begleiter.alleFertig()
}

// Ohne Zwischenspeicher bleibt die Reihe verborgen; das Vorabholen holt
// die Sammlung bei TMDb, danach zeigt sie sich — auch in einer Liste, die
// vorher schon gemerkt war.
func TestReiheMitEinemFilmVorabholen(t *testing.T) {
	h, z := mitReihenTMDb(t)
	reiheVorholenPause = 0
	t.Cleanup(func() { reiheVorholenPause = 2 * time.Second })
	reihe, _ := h.einzelReihe()
	mara := h.gast("Mara", false, h.lib.ID)

	if got := h.reihenNamen("/api/v1/collections", mara); got != "" {
		t.Fatalf("vor dem Vorabholen sichtbar: %s", got)
	}
	vorher := store.StandHart()
	h.svr().ReihenEinzelnVorholen(t.Context())
	h.warteVorholen(1)
	if n := z.sammlung.Load(); n != 1 {
		t.Fatalf("Sammlung %d-mal geholt, erwartet einmal", n)
	}
	if store.StandHart() != vorher {
		t.Fatal("das Vorabholen hat Stand weitergerückt — alle gemerkten Antworten verfallen")
	}
	if got := h.reihenNamen("/api/v1/collections", mara); got != "47 Ronin:1" {
		t.Fatalf("nach dem Vorabholen: %q", got)
	}
	if r, raw := h.reiheLesen(mara, reihe); len(r.Fehlend) != 4 {
		t.Fatalf("Reihe nach dem Vorabholen: %s", raw)
	}
	// Ein zweiter Lauf fragt nicht noch einmal (frisch für eine Woche).
	h.svr().ReihenEinzelnVorholen(t.Context())
	h.warteVorholen(2)
	if n := z.sammlung.Load(); n != 1 {
		t.Fatalf("frischer Zwischenspeicher und trotzdem gefragt: %d", n)
	}
}

// Das Vorabholen fragt TMDb nur für Reihen mit genau einem Film ohne
// frischen Zwischenspeicher — eine Sammlung nach der anderen, mit Pause
// dazwischen; nach mehreren Fehlern hört es auf.
func TestReiheVorabholenGedrosselt(t *testing.T) {
	var mu sync.Mutex
	var gefragt []string
	var zeiten []time.Time
	var gleichzeitig, hoechstens atomic.Int32
	kaputt := map[string]bool{"3101": true, "3102": true, "3103": true, "3104": true}
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/authentication":
			_, _ = w.Write([]byte(`{"success":true}`))
		case strings.HasSuffix(r.URL.Path, "/translations"):
			// Der Name der Sammlung in der eigenen Sprache — hier keiner.
			http.NotFound(w, r)
		case strings.HasPrefix(r.URL.Path, "/collection/"):
			id := strings.TrimPrefix(r.URL.Path, "/collection/")
			n := gleichzeitig.Add(1)
			for {
				h := hoechstens.Load()
				if n <= h || hoechstens.CompareAndSwap(h, n) {
					break
				}
			}
			mu.Lock()
			gefragt = append(gefragt, id)
			zeiten = append(zeiten, time.Now())
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			gleichzeitig.Add(-1)
			if kaputt[id] {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"id":%s,"parts":[{"id":%s1,"title":"A"},{"id":%s2,"title":"B"}]}`, id, id, id)
		case strings.HasPrefix(r.URL.Path, "/movie/"):
			_, _ = w.Write([]byte(`{"status":"Released","releases":{"countries":[]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tmdb.Close)
	t.Setenv("BOBCINE_TMDB_URL", tmdb.URL)
	h := newHarness(t)
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"tmdbKey":"eyJtest"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("schlüssel: %d %s", resp.StatusCode, raw)
	}
	reiheVorholenPause = 60 * time.Millisecond
	reiheVorholenFehlerPause = time.Millisecond
	t.Cleanup(func() { reiheVorholenPause, reiheVorholenFehlerPause = 2*time.Second, time.Minute })

	zuordnen := func(sammlung string, filme ...string) {
		for i, f := range filme {
			id := h.reiheFilm(f, 2000+i, sammlung+fmt.Sprint(i), 0)
			if err := h.st.TMDbReiheZuordnen(t.Context(), sammlung, "Reihe "+sammlung, id, 2000+i); err != nil {
				t.Fatal(err)
			}
		}
	}
	zuordnen("3001", "Eins")             // ein Film, kein Zwischenspeicher → holen
	zuordnen("3002", "Zwei")             // ein Film, kein Zwischenspeicher → holen
	zuordnen("3003", "Drei")             // ein Film, frisch → nicht
	zuordnen("3004", "Vier A", "Vier B") // zwei Filme → nicht
	zuordnen("3005", "Fünf")             // ein Film, veraltet → holen
	h.teileAblegen("3003", meta.ReihenTeil{TMDbID: 1}, meta.ReihenTeil{TMDbID: 2})
	h.teileAblegen("3005", meta.ReihenTeil{TMDbID: 1}, meta.ReihenTeil{TMDbID: 2})
	if _, err := h.st.DB().Exec(`UPDATE reihe_tmdb SET geholt = ? WHERE tmdb_id = '3005'`,
		time.Now().Add(-8*24*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}

	h.svr().ReihenEinzelnVorholen(t.Context())
	h.warteVorholen(1)
	mu.Lock()
	got := append([]string(nil), gefragt...)
	z := append([]time.Time(nil), zeiten...)
	mu.Unlock()
	sort.Strings(got)
	if strings.Join(got, ",") != "3001,3002,3005" {
		t.Fatalf("gefragt: %v", got)
	}
	if n := hoechstens.Load(); n != 1 {
		t.Fatalf("%d Sammlungen gleichzeitig gefragt", n)
	}
	for i := 1; i < len(z); i++ {
		if d := z[i].Sub(z[i-1]); d < 60*time.Millisecond {
			t.Fatalf("keine Pause zwischen zwei Sammlungen: %v", d)
		}
	}
	koepfe, _ := h.st.ReihenTMDbKoepfe(t.Context())
	for _, id := range []string{"3001", "3002", "3005"} {
		if k, da := koepfe[id]; !da || time.Since(k.Geholt) > time.Minute {
			t.Fatalf("%s nicht frisch abgelegt: %+v", id, k)
		}
	}

	// Nach drei Fehlern hintereinander hört der Lauf auf.
	mu.Lock()
	gefragt = nil
	mu.Unlock()
	for _, s := range []string{"3101", "3102", "3103", "3104"} {
		zuordnen(s, "Kaputt "+s)
	}
	h.svr().ReihenEinzelnVorholen(t.Context())
	h.warteVorholen(2)
	mu.Lock()
	defer mu.Unlock()
	verschieden := map[string]bool{}
	for _, id := range gefragt {
		verschieden[id] = true
	}
	if len(verschieden) != reiheVorholenFehlerHoechstens {
		t.Fatalf("nach Fehlern weiter gefragt: %v", gefragt)
	}
}
