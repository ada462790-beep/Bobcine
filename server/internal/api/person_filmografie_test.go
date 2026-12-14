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
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/store"
)

// filmografieZaehler: wie oft das falsche TMDb gefragt wurde.
type filmografieZaehler struct {
	suche, credits, details atomic.Int32
	anfragen                atomic.Value
}

// falscheFilmografie spielt TMDb für „Anna Muster" (Person 500):
//
//	movie 3001 Vorhanden        2010-05-01  (in der Mediathek, mit Besetzung)
//	movie 3002 Neu              2024-05-01  ab 16
//	movie 3003 Kommt            2099-03-01  ohne Freigabe
//	movie 3004 Kinderfilm       2015-07-01  ab 6
//	movie 3005 Als Serie        2018-01-01  (als Serie in der Mediathek)
//	movie 3006 Doku             2019-01-01  „Herself (archive footage)"
//	tv    4001 Serie da         2012-01-01  (in der Mediathek, ohne Besetzung)
//	tv    4002 Talk             2016-01-01  Genre Talk
//	tv    4003 Gast             2017-01-01  2 Folgen
//	tv    4004 Hauptrolle       2020-01-01  12 Folgen, ab 12
//	tv    4005 Show             2021-01-01  „Self - Host"
func falscheFilmografie(t *testing.T) (*httptest.Server, *filmografieZaehler) {
	t.Helper()
	z := &filmografieZaehler{}
	z.anfragen.Store("")
	details := map[string]string{
		"/movie/3002": `{"id":3002,"title":"Neu","original_title":"New","release_date":"2024-05-01","poster_path":"/neues.jpg","imdb_id":"tt1234567","releases":{"countries":[{"iso_3166_1":"DE","certification":"16"}]}}`,
		"/movie/3003": `{"id":3003,"title":"Kommt","original_title":"Kommt","release_date":"2099-03-01","releases":{"countries":[]}}`,
		"/movie/3004": `{"id":3004,"title":"Kinderfilm","original_title":"Kinderfilm","release_date":"2015-07-01","releases":{"countries":[{"iso_3166_1":"DE","certification":"6"}]}}`,
		"/tv/4004":    `{"id":4004,"name":"Hauptrolle","original_name":"Main Part","first_air_date":"2020-01-01","external_ids":{"imdb_id":"tt7654321"},"content_ratings":{"results":[{"iso_3166_1":"DE","rating":"12"}]}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		z.anfragen.Store(z.anfragen.Load().(string) + r.URL.String() + "\n")
		if r.Header.Get("Authorization") != "Bearer eyJtest" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch p := r.URL.Path; {
		case p == "/authentication":
			_, _ = w.Write([]byte(`{"success":true}`))
		case p == "/search/person":
			z.suche.Add(1)
			_, _ = w.Write([]byte(`{"results":[{"id":500,"name":"Anna Muster","popularity":3.5}]}`))
		case p == "/person/500":
			_, _ = w.Write([]byte(`{"biography":"Schauspielerin.","birthday":"1980-02-03"}`))
		case p == "/person/500/combined_credits":
			z.credits.Add(1)
			_, _ = w.Write([]byte(`{"cast":[
			  {"media_type":"tv","id":4004,"name":"Hauptrolle","original_name":"Main Part","first_air_date":"2020-01-01","character":"Kommissarin","episode_count":12,"genre_ids":[80],"poster_path":"/haupt.jpg"},
			  {"media_type":"movie","id":3001,"title":"Vorhanden","release_date":"2010-05-01","character":"Lena"},
			  {"media_type":"movie","id":3002,"title":"Neu","original_title":"New","release_date":"2024-05-01","character":"Mara","poster_path":"/neues.jpg","overview":"Etwas Neues."},
			  {"media_type":"movie","id":3003,"title":"Kommt","release_date":"2099-03-01","character":"Ärztin"},
			  {"media_type":"movie","id":3004,"title":"Kinderfilm","release_date":"2015-07-01","character":"Mutter"},
			  {"media_type":"movie","id":3005,"title":"Als Serie","release_date":"2018-01-01","character":"Zeugin"},
			  {"media_type":"movie","id":3006,"title":"Doku","release_date":"2019-01-01","character":"Herself (archive footage)"},
			  {"media_type":"tv","id":4001,"name":"Serie da","first_air_date":"2012-01-01","character":"Nachbarin","episode_count":20},
			  {"media_type":"tv","id":4002,"name":"Talk","first_air_date":"2016-01-01","character":"Guest","episode_count":5,"genre_ids":[10767]},
			  {"media_type":"tv","id":4003,"name":"Gast","first_air_date":"2017-01-01","character":"Patientin","episode_count":2,"genre_ids":[18]},
			  {"media_type":"tv","id":4005,"name":"Show","first_air_date":"2021-01-01","character":"Self - Host","episode_count":40},
			  {"media_type":"movie","id":3007,"title":"Erwachsen","release_date":"2001-01-01","character":"X","adult":true}]}`))
		default:
			if j, da := details[p]; da {
				z.details.Add(1)
				_, _ = w.Write([]byte(j))
				return
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, z
}

func mitFilmografieTMDb(t *testing.T) (*harness, *filmografieZaehler) {
	t.Helper()
	tmdb, z := falscheFilmografie(t)
	t.Setenv("BOBCINE_TMDB_URL", tmdb.URL)
	t.Setenv("BOBCINE_TMDB_IMG_URL", tmdb.URL+"/bilder")
	h := newHarness(t)
	t.Cleanup(wunschPosterWG.Wait)
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"tmdbKey":"eyJtest"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("schlüssel: %d %s", resp.StatusCode, raw)
	}
	return h, z
}

// annaMediathek: „Vorhanden" (3001, mit Anna in der Besetzung), die Serie
// 4001 (ohne Besetzung) und eine Serie, die den Film 3005 trägt.
func (h *harness) annaMediathek() (film, serie, alsSerie string) {
	h.t.Helper()
	ctx := h.t.Context()
	film = h.reiheFilm("Vorhanden", 2010, "3001", 0)
	if err := h.st.BesetzungSetzen(ctx, film, []store.Person{{Name: "Anna Muster", Rolle: "Lena"}}); err != nil {
		h.t.Fatal(err)
	}
	null := 0
	neueSerie := func(titel, tmdb string) string {
		se := &store.Item{LibraryID: h.lib.ID, Kind: "series", Title: titel, Year: 2012, MatchState: "matched", AgeYears: &null}
		if err := h.st.UpsertItem(ctx, se); err != nil {
			h.t.Fatal(err)
		}
		if tmdb != "" {
			if err := h.st.SetSourceID(ctx, se.ID, "tmdb", tmdb); err != nil {
				h.t.Fatal(err)
			}
		}
		h.stickFolge(se.ID, 1, 1)
		return se.ID
	}
	serie = neueSerie("Serie da", "4001")
	alsSerie = neueSerie("Als Serie", "")
	if err := h.st.FilmFuerSerieSetzen(ctx, alsSerie, "3005"); err != nil {
		h.t.Fatal(err)
	}
	return film, serie, alsSerie
}

type filmografieTest struct {
	Verfuegbar bool `json:"verfuegbar"`
	Vorhanden  []struct {
		ID string `json:"id"`
	} `json:"vorhanden"`
	Fehlend []struct {
		Art           string             `json:"art"`
		TMDbID        int                `json:"tmdbId"`
		Titel         string             `json:"titel"`
		Originaltitel string             `json:"originaltitel"`
		Jahr          int                `json:"jahr"`
		Erscheint     string             `json:"erscheint"`
		Erschienen    bool               `json:"erschienen"`
		Poster        string             `json:"poster"`
		Rolle         string             `json:"rolle"`
		Folgen        int                `json:"folgen"`
		Beschreibung  string             `json:"beschreibung"`
		Wunsch        *store.WunschStand `json:"wunsch"`
	} `json:"fehlend"`
}

func (h *harness) filmografie(tok string) (filmografieTest, string) {
	h.t.Helper()
	resp, raw := h.do("GET", "/api/v1/persons/Anna%20Muster/filmografie", "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("filmografie: %d %s", resp.StatusCode, raw)
	}
	var f filmografieTest
	if err := json.Unmarshal(raw, &f); err != nil {
		h.t.Fatalf("%v: %s", err, raw)
	}
	return f, string(raw)
}

func (f filmografieTest) kennungen() string {
	var k []string
	for _, x := range f.Fehlend {
		k = append(k, fmt.Sprintf("%s:%d", x.Art, x.TMDbID))
	}
	return strings.Join(k, ",")
}

func (f filmografieTest) vorhandene() map[string]bool {
	m := map[string]bool{}
	for _, v := range f.Vorhanden {
		m[v.ID] = true
	}
	return m
}

// Die Filmografie nennt, was fehlt — das Neueste zuerst, ohne Auftritte
// als sie selbst, ohne Talk und Gastrollen — und was da ist, auch wenn die
// Person in der Besetzung fehlt oder der Film als Serie eingeordnet ist.
func TestPersonFilmografieTeiltInVorhandenUndFehlend(t *testing.T) {
	h, z := mitFilmografieTMDb(t)
	reiheFehlendHeute = func() string { return "2026-12-14" }
	t.Cleanup(func() { reiheFehlendHeute = func() string { return time.Now().Format("2006-01-02") } })
	film, serie, alsSerie := h.annaMediathek()

	f, raw := h.filmografie(h.tok)
	if !f.Verfuegbar {
		t.Fatalf("nicht verfügbar: %s", raw)
	}
	if got, want := f.kennungen(), "movie:3003,movie:3002,series:4004,movie:3004"; got != want {
		t.Fatalf("fehlend %s, erwartet %s\n%s", got, want, raw)
	}
	v := f.vorhandene()
	if len(v) != 3 || !v[film] || !v[serie] || !v[alsSerie] {
		t.Fatalf("vorhanden: %+v (erwartet %s, %s, %s)", f.Vorhanden, film, serie, alsSerie)
	}
	kommt, neu, haupt := f.Fehlend[0], f.Fehlend[1], f.Fehlend[2]
	if kommt.Erschienen || kommt.Erscheint != "2099-03-01" || kommt.Jahr != 2099 {
		t.Errorf("noch nicht erschienen: %+v", kommt)
	}
	if !neu.Erschienen || neu.Titel != "Neu" || neu.Originaltitel != "New" || neu.Rolle != "Mara" ||
		neu.Poster != "/api/v1/wishes/poster/w185/neues.jpg" || neu.Beschreibung != "Etwas Neues." || neu.Wunsch != nil {
		t.Errorf("Neu: %+v", neu)
	}
	if haupt.Art != "series" || haupt.Folgen != 12 || haupt.Rolle != "Kommissarin" || haupt.Jahr != 2020 {
		t.Errorf("Hauptrolle: %+v", haupt)
	}
	// Ohne Kinderprofil keine Freigaben: eine Anfrage für die Filmografie,
	// keine je Titel.
	if n := z.details.Load(); n != 0 {
		t.Errorf("%d Freigaben geholt, obwohl niemand sie braucht", n)
	}
	// Noch einmal: aus dem Zwischenspeicher.
	h.filmografie(h.tok)
	if n := z.credits.Load(); n != 1 {
		t.Errorf("Filmografie %d-mal geholt, erwartet einmal", n)
	}
	var geholt int64
	if err := h.st.DB().QueryRow(`SELECT geholt FROM person_filmografie WHERE tmdb_person = '500'`).Scan(&geholt); err != nil {
		t.Fatalf("kein Zwischenspeicher: %v", err)
	}
	// An TMDb ging nichts über das Profil.
	if a := z.anfragen.Load().(string); strings.Contains(a, h.tok) || strings.Contains(a, "Alex") {
		t.Errorf("an TMDb ging etwas über das Profil: %s", a)
	}
}

// Wünschen geht über den gewöhnlichen Wunsch; danach steht „Gewünscht"
// da. Kommt der Film in die Mediathek, erledigt sich der Wunsch und der
// Film rückt zu den vorhandenen.
func TestPersonFilmografieWunschUndErfuellung(t *testing.T) {
	h, _ := mitFilmografieTMDb(t)
	h.annaMediathek()

	resp, raw := h.do("POST", "/api/v1/wishes", `{"art":"movie","tmdbId":3002,"titel":"Neu","jahr":2024}`, h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("wünschen: %d %s", resp.StatusCode, raw)
	}
	resp, raw = h.do("POST", "/api/v1/wishes", `{"art":"series","tmdbId":"4004","titel":"Hauptrolle","jahr":2020}`, h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("Serie wünschen: %d %s", resp.StatusCode, raw)
	}
	f, raw2 := h.filmografie(h.tok)
	gewuenscht := map[int]string{}
	for _, x := range f.Fehlend {
		if x.Wunsch != nil {
			gewuenscht[x.TMDbID] = x.Wunsch.State
		}
	}
	if gewuenscht[3002] != "open" || gewuenscht[4004] != "open" || len(gewuenscht) != 2 {
		t.Fatalf("Wünsche: %v\n%s", gewuenscht, raw2)
	}

	neu := h.reiheFilm("Neu", 2024, "3002", 16)
	if _, err := h.st.WuenscheErfuellenFuer(t.Context(), h.api.wunschSicht); err != nil {
		t.Fatal(err)
	}
	f, raw2 = h.filmografie(h.tok)
	if strings.Contains(f.kennungen(), "movie:3002") || !f.vorhandene()[neu] {
		t.Fatalf("3002 ist da, steht aber nicht unter vorhanden: %s", raw2)
	}
	wl, _ := h.st.Wishes(t.Context(), "", true)
	for _, w := range wl {
		if w.Title == "Neu" && w.State != "done" {
			t.Fatalf("Wunsch nicht erledigt: %+v", w)
		}
	}
}

// Ein gewünschter Film, der als Serie in die Mediathek kommt, erledigt den
// Wunsch ebenso.
func TestWunschErfuelltDurchFilmAlsSerie(t *testing.T) {
	h, _ := mitFilmografieTMDb(t)
	h.annaMediathek()
	resp, raw := h.do("POST", "/api/v1/wishes", `{"art":"movie","tmdbId":3004,"titel":"Kinderfilm","jahr":2015}`, h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("wünschen: %d %s", resp.StatusCode, raw)
	}
	null := 0
	se := &store.Item{LibraryID: h.lib.ID, Kind: "series", Title: "Kinderfilm – Die Serie", MatchState: "matched", AgeYears: &null}
	if err := h.st.UpsertItem(t.Context(), se); err != nil {
		t.Fatal(err)
	}
	h.stickFolge(se.ID, 1, 1)
	if err := h.st.FilmFuerSerieSetzen(t.Context(), se.ID, "3004"); err != nil {
		t.Fatal(err)
	}
	if n, err := h.st.WuenscheErfuellenFuer(t.Context(), h.api.wunschSicht); err != nil || n != 1 {
		t.Fatalf("erfüllt: %d %v", n, err)
	}
	f, _ := h.filmografie(h.tok)
	if strings.Contains(f.kennungen(), "movie:3004") || !f.vorhandene()[se.ID] {
		t.Fatalf("Film als Serie nicht vorhanden: %+v", f)
	}
}

// Ein Kinderprofil (bis 12, ohne „ungeprüft") sieht nur fehlende Titel mit
// passender Freigabe. Die Freigaben werden dafür einmal geholt und
// gemerkt.
func TestPersonFilmografieAchtetDieAltersgrenze(t *testing.T) {
	h, z := mitFilmografieTMDb(t)
	h.annaMediathek()
	ktok := h.gast("Lina", true, h.lib.ID)

	f, raw := h.filmografie(ktok)
	if got, want := f.kennungen(), "series:4004,movie:3004"; got != want {
		t.Fatalf("Kind sieht %s, erwartet %s\n%s", got, want, raw)
	}
	n := z.details.Load()
	if n != 4 {
		t.Fatalf("%d Freigaben geholt, erwartet 4", n)
	}
	// Ein zweites Kind: aus dem Zwischenspeicher, ohne neue Anfragen.
	k2 := h.gast("Tim", true, h.lib.ID)
	if f, raw := h.filmografie(k2); f.kennungen() != "series:4004,movie:3004" {
		t.Fatalf("zweites Kind: %s", raw)
	}
	if z.details.Load() != n {
		t.Fatalf("Freigaben noch einmal geholt: %d", z.details.Load())
	}
	// Das Kind kann den Film ab 16 auch nicht über den Wunsch bekommen.
	resp, _ := h.do("POST", "/api/v1/wishes", `{"art":"movie","tmdbId":3002,"titel":"Neu","jahr":2024}`, ktok)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("Kind wünscht Film ab 16: %d", resp.StatusCode)
	}
	// Ein Erwachsener sieht alle vier.
	if f, raw := h.filmografie(h.tok); len(f.Fehlend) != 4 {
		t.Fatalf("Erwachsener: %s", raw)
	}
}

// Ohne TMDb-Schlüssel: kein Fehler, nur kein Bereich.
func TestPersonFilmografieOhneSchluessel(t *testing.T) {
	h := newHarness(t)
	film, _ := h.film("Irgendwas", 1)
	if err := h.st.BesetzungSetzen(t.Context(), film, []store.Person{{Name: "Anna Muster"}}); err != nil {
		t.Fatal(err)
	}
	f, raw := h.filmografie(h.tok)
	if f.Verfuegbar || len(f.Fehlend) != 0 || len(f.Vorhanden) != 0 || !strings.Contains(raw, `"fehlend":[]`) {
		t.Fatalf("ohne Schlüssel: %s", raw)
	}
}

// Wer in keinem sichtbaren Titel mitspielt, hat keine Filmografie.
func TestPersonFilmografieNurFuerSichtbarePersonen(t *testing.T) {
	h, z := mitFilmografieTMDb(t)
	h.annaMediathek()
	resp, _ := h.do("GET", "/api/v1/persons/Niemand%20Sonst/filmografie", "", h.tok)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unbekannte Person: %d", resp.StatusCode)
	}
	if z.suche.Load() != 0 || z.credits.Load() != 0 {
		t.Fatalf("TMDb gefragt: %d/%d", z.suche.Load(), z.credits.Load())
	}
}
