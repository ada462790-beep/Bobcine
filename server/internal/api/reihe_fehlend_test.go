// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/store"
)

// reihenTMDbZaehler: wie oft das falsche TMDb nach der Sammlung, den
// Filmen und dem Poster gefragt wurde.
type reihenTMDbZaehler struct {
	sammlung, filme, poster atomic.Int32
	// letzteAnfrage: die Adresse der letzten Anfrage samt Parametern —
	// darin darf nichts über ein Profil stehen.
	anfragen atomic.Value
}

// falscheReihe spielt TMDb für die Sammlung „47 Ronin" (1001):
//
//	2001 47 Ronin            2013-12-25  ab 12  (in der Mediathek)
//	2004 47 Ronin – Kinder   2015-05-01  ab 6
//	2002 47 Ronin 2          2022-10-25  ab 16  Poster /ronin2.jpg
//	2003 47 Ronin 3          2099-01-01  ohne Freigabe, „Planned"
//	2005 47 Ronin 4          ohne Datum, „Rumored", ohne Poster
//
// Die Teile kommen absichtlich durcheinander.
func falscheReihe(t *testing.T) (*httptest.Server, *reihenTMDbZaehler) {
	t.Helper()
	z := &reihenTMDbZaehler{}
	z.anfragen.Store("")
	var poster bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 600, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 600; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 90, 255})
		}
	}
	if err := jpeg.Encode(&poster, img, nil); err != nil {
		t.Fatal(err)
	}
	filme := map[string]string{
		"2001": `{"id":2001,"title":"47 Ronin","original_title":"47 Ronin","release_date":"2013-12-25","status":"Released","imdb_id":"tt1335975","releases":{"countries":[{"iso_3166_1":"DE","certification":"12"}]}}`,
		"2002": `{"id":2002,"title":"47 Ronin 2","original_title":"Blade of the 47 Ronin","release_date":"2022-10-25","status":"Released","poster_path":"/ronin2.jpg","imdb_id":"tt14869346","releases":{"countries":[{"iso_3166_1":"US","certification":"R"},{"iso_3166_1":"DE","certification":"16"}]}}`,
		"2003": `{"id":2003,"title":"47 Ronin 3","original_title":"47 Ronin 3","release_date":"2099-01-01","status":"Planned","poster_path":"/ronin3.jpg","releases":{"countries":[]}}`,
		"2004": `{"id":2004,"title":"47 Ronin – Kinder","original_title":"47 Ronin Kids","release_date":"2015-05-01","status":"Released","poster_path":"/kinder.jpg","releases":{"countries":[{"iso_3166_1":"DE","certification":"6"}]}}`,
		"2005": `{"id":2005,"title":"47 Ronin 4","original_title":"47 Ronin 4","release_date":"","status":"Rumored","releases":{"countries":[]}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		z.anfragen.Store(z.anfragen.Load().(string) + r.URL.String() + "\n")
		if strings.HasPrefix(r.URL.Path, "/bilder/") {
			if r.URL.Path != "/bilder/w500/ronin2.jpg" && r.URL.Path != "/bilder/w500/kinder.jpg" {
				http.NotFound(w, r)
				return
			}
			z.poster.Add(1)
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(poster.Bytes())
			return
		}
		if r.Header.Get("Authorization") != "Bearer eyJtest" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/authentication":
			_, _ = w.Write([]byte(`{"success":true}`))
		case r.URL.Path == "/collection/1001":
			z.sammlung.Add(1)
			_, _ = w.Write([]byte(`{"id":1001,"name":"47 Ronin Filmreihe","parts":[
			  {"id":2003,"title":"47 Ronin 3","original_title":"47 Ronin 3","release_date":"2099-01-01","poster_path":"/ronin3.jpg"},
			  {"id":2001,"title":"47 Ronin","original_title":"47 Ronin","release_date":"2013-12-25","poster_path":"/ronin1.jpg"},
			  {"id":2005,"title":"47 Ronin 4","original_title":"47 Ronin 4","release_date":""},
			  {"id":2002,"title":"47 Ronin 2","original_title":"Blade of the 47 Ronin","release_date":"2022-10-25","poster_path":"/ronin2.jpg","overview":"Eine neue Generation."},
			  {"id":2004,"title":"47 Ronin – Kinder","original_title":"47 Ronin Kids","release_date":"2015-05-01","poster_path":"/kinder.jpg"}]}`))
		case strings.HasPrefix(r.URL.Path, "/movie/"):
			z.filme.Add(1)
			if j, da := filme[strings.TrimPrefix(r.URL.Path, "/movie/")]; da {
				_, _ = w.Write([]byte(j))
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, z
}

func mitReihenTMDb(t *testing.T) (*harness, *reihenTMDbZaehler) {
	t.Helper()
	tmdb, z := falscheReihe(t)
	t.Setenv("BOBCINE_TMDB_URL", tmdb.URL)
	t.Setenv("BOBCINE_TMDB_IMG_URL", tmdb.URL+"/bilder")
	h := newHarness(t)
	t.Cleanup(wunschPosterWG.Wait)
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"tmdbKey":"eyJtest"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("schlüssel: %d %s", resp.StatusCode, raw)
	}
	return h, z
}

// reiheFilm legt einen Film mit Datei, TMDb-Kennung und Freigabe an.
func (h *harness) reiheFilm(name string, jahr int, tmdb string, alter int) string {
	h.t.Helper()
	if h.lib == nil {
		lib, err := h.st.CreateLibrary(h.t.Context(), "Filme", "movie", h.root, "de")
		if err != nil {
			h.t.Fatal(err)
		}
		h.lib = lib
	}
	p := filepath.Join(h.root, name+".mkv")
	if err := os.WriteFile(p, make([]byte, 1024), 0o644); err != nil {
		h.t.Fatal(err)
	}
	a := alter
	it := &store.Item{LibraryID: h.lib.ID, Kind: "movie", Title: name, Year: jahr,
		MatchState: "matched", RuntimeMS: 5_400_000, AgeYears: &a, AgeRating: fmt.Sprint(alter)}
	if err := h.st.UpsertItem(h.t.Context(), it); err != nil {
		h.t.Fatal(err)
	}
	f := &store.MediaFile{ItemID: it.ID, Path: p, SizeBytes: 1024, Container: "mkv", VideoCodec: "h264",
		Width: 1920, Height: 1080, Bitrate: 8_000_000, DurationMS: 5_400_000}
	if err := h.st.UpsertFile(h.t.Context(), f); err != nil {
		h.t.Fatal(err)
	}
	if tmdb != "" {
		if err := h.st.SetSourceID(h.t.Context(), it.ID, "tmdb", tmdb); err != nil {
			h.t.Fatal(err)
		}
	}
	return it.ID
}

type reiheMitFehlenden struct {
	ID          string   `json:"id"`
	Anzahl      int      `json:"anzahl"`
	Reihenfolge []string `json:"reihenfolge"`
	Items       []struct {
		ID string `json:"id"`
	} `json:"items"`
	Fehlend []struct {
		TMDbID        int    `json:"tmdbId"`
		Titel         string `json:"titel"`
		Originaltitel string `json:"originaltitel"`
		Jahr          int    `json:"jahr"`
		Erscheint     string `json:"erscheint"`
		Erschienen    bool   `json:"erschienen"`
		Poster        string `json:"poster"`
		Beschreibung  string `json:"beschreibung"`
		Wunsch        *struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"wunsch"`
	} `json:"fehlend"`
}

func (h *harness) reiheLesen(tok, id string) (reiheMitFehlenden, string) {
	h.t.Helper()
	resp, raw := h.do("GET", "/api/v1/collections/"+id, "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("reihe: %d %s", resp.StatusCode, raw)
	}
	var r reiheMitFehlenden
	if err := json.Unmarshal(raw, &r); err != nil {
		h.t.Fatalf("%v: %s", err, raw)
	}
	return r, string(raw)
}

// roninReihe: „47 Ronin" (2001) und ein Film, den TMDb nicht zur Sammlung
// zählt, in der TMDb-Reihe 1001.
func (h *harness) roninReihe() (reihe, ronin, extra string) {
	h.t.Helper()
	ctx := h.t.Context()
	ronin = h.reiheFilm("47 Ronin", 2013, "2001", 12)
	extra = h.reiheFilm("47 Ronin – Hinter den Kulissen", 2014, "9999", 0)
	for _, x := range []struct {
		id   string
		jahr int
	}{{ronin, 2013}, {extra, 2014}} {
		if err := h.st.TMDbReiheZuordnen(ctx, "1001", "47 Ronin", x.id, x.jahr); err != nil {
			h.t.Fatal(err)
		}
	}
	x, err := h.st.ReiheVon(ctx, ronin)
	if err != nil || x == nil {
		h.t.Fatalf("reihe: %v", err)
	}
	return x.ID, ronin, extra
}

// Die Reihe zeigt alle Filme der Sammlung in der Reihenfolge von TMDb —
// vorhandene mit Kennung, fehlende als „tmdb:…", fremde hinten.
func TestReiheZeigtFehlendeFilmeInReihenfolge(t *testing.T) {
	h, z := mitReihenTMDb(t)
	reiheFehlendHeute = func() string { return "2026-11-29" }
	t.Cleanup(func() { reiheFehlendHeute = func() string { return time.Now().Format("2006-01-02") } })
	reihe, ronin, extra := h.roninReihe()

	r, raw := h.reiheLesen(h.tok, reihe)
	want := []string{ronin, "tmdb:2004", "tmdb:2002", "tmdb:2003", "tmdb:2005", extra}
	if strings.Join(r.Reihenfolge, ",") != strings.Join(want, ",") {
		t.Fatalf("reihenfolge %v, erwartet %v\n%s", r.Reihenfolge, want, raw)
	}
	if r.Anzahl != 2 || len(r.Items) != 2 {
		t.Fatalf("anzahl zählt nur vorhandene: %d / %d", r.Anzahl, len(r.Items))
	}
	if len(r.Fehlend) != 4 {
		t.Fatalf("fehlend: %s", raw)
	}
	nach := map[int]int{}
	for i, f := range r.Fehlend {
		nach[f.TMDbID] = i
		if f.Wunsch != nil {
			t.Fatalf("ohne Wunsch steht einer da: %+v", f)
		}
	}
	f2 := r.Fehlend[nach[2002]]
	if f2.Titel != "47 Ronin 2" || f2.Originaltitel != "Blade of the 47 Ronin" || f2.Jahr != 2022 ||
		f2.Erscheint != "2022-10-25" || !f2.Erschienen || f2.Beschreibung != "Eine neue Generation." ||
		f2.Poster != "/api/v1/collections/"+reihe+"/fehlend/2002/poster" {
		t.Fatalf("2002: %+v", f2)
	}
	if f3 := r.Fehlend[nach[2003]]; f3.Erschienen || f3.Erscheint != "2099-01-01" {
		t.Fatalf("2003 ist noch nicht erschienen: %+v", f3)
	}
	if f5 := r.Fehlend[nach[2005]]; f5.Erschienen || f5.Erscheint != "" || f5.Poster != "" || f5.Jahr != 0 {
		t.Fatalf("2005 ohne Datum, „Rumored“: %+v", f5)
	}
	// An TMDb ging nichts über das Profil — nur Kennungen und Sprache.
	if a := z.anfragen.Load().(string); strings.Contains(a, "Alex") || strings.Contains(a, h.tok) {
		t.Fatalf("an TMDb ging etwas über das Profil: %s", a)
	}

	// Die Übersicht der Reihen bleibt, wie sie war.
	_, liste := h.do("GET", "/api/v1/collections", "", h.tok)
	if strings.Contains(string(liste), "fehlend") || strings.Contains(string(liste), "reihenfolge") {
		t.Fatalf("die Übersicht schickt fehlende Filme mit: %s", liste)
	}
}

// Ein Kinderprofil sieht nur fehlende Filme, die es sehen dürfte — ohne
// Freigabe gar keine.
func TestReiheFehlendAchtetDieAltersgrenze(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	reihe, ronin, extra := h.roninReihe()
	ktok := h.gast("Lina", true, h.lib.ID) // Kind, bis 12, ohne „ungeprüft"

	r, raw := h.reiheLesen(ktok, reihe)
	want := []string{ronin, "tmdb:2004", extra}
	if strings.Join(r.Reihenfolge, ",") != strings.Join(want, ",") {
		t.Fatalf("Kind: reihenfolge %v, erwartet %v\n%s", r.Reihenfolge, want, raw)
	}
	if len(r.Fehlend) != 1 || r.Fehlend[0].TMDbID != 2004 {
		t.Fatalf("Kind sieht: %s", raw)
	}
	// Auch über die Adresse kein Poster eines Films ab 16.
	resp, _ := h.do("GET", "/api/v1/collections/"+reihe+"/fehlend/2002/poster", "", ktok)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Kind bekommt das Poster eines Films ab 16: %d", resp.StatusCode)
	}
	resp, _ = h.do("GET", "/api/v1/collections/"+reihe+"/fehlend/2004/poster", "", ktok)
	if resp.StatusCode != 200 {
		t.Fatalf("Poster ab 6 für das Kind: %d", resp.StatusCode)
	}

	// Ein Erwachsener (bis 18, „ungeprüft" erlaubt) sieht alle.
	gtok := h.gast("Mara", false, h.lib.ID)
	if r, raw := h.reiheLesen(gtok, reihe); len(r.Fehlend) != 4 {
		t.Fatalf("Erwachsener: %s", raw)
	}
}

// TMDb wird höchstens einmal pro Woche je Sammlung gefragt.
func TestReiheFehlendFragtTMDbHoechstensWoechentlich(t *testing.T) {
	h, z := mitReihenTMDb(t)
	reihe, _, _ := h.roninReihe()
	gtok := h.gast("Mara", false, h.lib.ID)

	h.reiheLesen(h.tok, reihe)
	h.reiheLesen(gtok, reihe)
	h.reiheLesen(h.tok, reihe)
	if n := z.sammlung.Load(); n != 1 {
		t.Fatalf("Sammlung %d-mal geholt, erwartet einmal", n)
	}
	filme := z.filme.Load()
	if filme != 5 {
		t.Fatalf("Filme %d-mal nachgeschlagen, erwartet 5", filme)
	}
	var geholt int64
	if err := h.st.DB().QueryRow(`SELECT geholt FROM reihe_tmdb WHERE tmdb_id = '1001'`).Scan(&geholt); err != nil {
		t.Fatalf("kein Zwischenspeicher in der Datenbank: %v", err)
	}
	if time.Since(time.Unix(geholt, 0)) > time.Minute {
		t.Fatalf("Abrufzeitpunkt falsch: %v", time.Unix(geholt, 0))
	}

	// Nach acht Tagen: Die Antwort kommt sofort aus dem Zwischenspeicher,
	// im Hintergrund wird einmal neu gefragt.
	if _, err := h.st.DB().Exec(`UPDATE reihe_tmdb SET geholt = ?`, time.Now().Add(-8*24*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if r, raw := h.reiheLesen(h.tok, reihe); len(r.Fehlend) != 4 {
		t.Fatalf("veralteter Zwischenspeicher nicht geliefert: %s", raw)
	}
	frist := time.Now().Add(5 * time.Second)
	for z.sammlung.Load() < 2 && time.Now().Before(frist) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := z.sammlung.Load(); n != 2 {
		t.Fatalf("nach einer Woche nicht neu gefragt: %d", n)
	}
	// Bis der Hintergrund fertig ist (sonst schreibt er in eine
	// geschlossene Datenbank).
	frist = time.Now().Add(5 * time.Second)
	for {
		h.svr().reihenTMDb.mu.Lock()
		laeuft := len(h.svr().reihenTMDb.laeuft)
		h.svr().reihenTMDb.mu.Unlock()
		if laeuft == 0 || time.Now().After(frist) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.reiheLesen(h.tok, reihe)
	if n := z.sammlung.Load(); n != 2 {
		t.Fatalf("frisch geholt und trotzdem wieder gefragt: %d", n)
	}
}

// Ohne TMDb-Schlüssel gibt es die neuen Felder nicht.
func TestReiheFehlendOhneSchluessel(t *testing.T) {
	h := newHarness(t)
	reihe, _, _ := h.roninReihe()
	_, raw := h.reiheLesen(h.tok, reihe)
	if strings.Contains(raw, "reihenfolge") || strings.Contains(raw, "fehlend") {
		t.Fatalf("ohne Schlüssel: %s", raw)
	}
}

// Das Poster eines fehlenden Films kommt einmal von TMDb, liegt danach im
// Datenordner und lässt sich verkleinern — auch mit dem Bildschlüssel.
func TestReiheFehlendPoster(t *testing.T) {
	h, z := mitReihenTMDb(t)
	reihe, _, _ := h.roninReihe()
	adresse := "/api/v1/collections/" + reihe + "/fehlend/2002/poster"

	resp, raw := h.do("GET", adresse, "", h.tok)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		t.Fatalf("poster: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if b, err := jpeg.DecodeConfig(bytes.NewReader(raw)); err != nil || b.Width != 600 {
		t.Fatalf("poster ohne w: %v %+v", err, b)
	}
	if _, err := os.Stat(filepath.Join(h.daten, reiheFehlendOrdner, "rf-2002-ronin2.jpg")); err != nil {
		t.Fatalf("poster liegt nicht im Datenordner: %v", err)
	}
	resp, raw = h.do("GET", adresse+"?w=185", "", h.tok)
	if b, err := jpeg.DecodeConfig(bytes.NewReader(raw)); resp.StatusCode != 200 || err != nil || b.Width != 185 {
		t.Fatalf("poster ?w=185: %d %v %+v", resp.StatusCode, err, b)
	}
	if n := z.poster.Load(); n != 1 {
		t.Fatalf("Poster %d-mal bei TMDb geholt, erwartet einmal", n)
	}

	// Ohne Anmeldung nicht, mit dem Bildschlüssel in der Adresse schon.
	if resp, _ := h.do("GET", adresse, "", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ohne Anmeldung: %d", resp.StatusCode)
	}
	_, raw = h.do("GET", "/api/v1/me/media-key", "", h.tok)
	var k struct {
		Key     string `json:"key"`
		BildKey string `json:"bildKey"`
	}
	if err := json.Unmarshal(raw, &k); err != nil || k.BildKey == "" || k.Key == "" {
		t.Fatalf("schlüssel: %s", raw)
	}
	if resp, _ := h.do("GET", adresse+"?w=342&key="+k.BildKey, "", ""); resp.StatusCode != 200 {
		t.Fatalf("mit Bildschlüssel: %d", resp.StatusCode)
	}
	if resp, _ := h.do("GET", adresse+"?key="+k.Key, "", ""); resp.StatusCode != 200 {
		t.Fatalf("mit Medienschlüssel: %d", resp.StatusCode)
	}
	// Die Schlüssel öffnen sonst nichts an der Reihe.
	if resp, _ := h.do("GET", "/api/v1/collections/"+reihe+"?key="+k.Key, "", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("Medienschlüssel öffnet die Reihe: %d", resp.StatusCode)
	}

	// Kein Poster für einen Film, der nicht fehlt, oder einen ohne Poster.
	for _, id := range []string{"2001", "2005", "abc"} {
		if resp, _ := h.do("GET", "/api/v1/collections/"+reihe+"/fehlend/"+id+"/poster", "", h.tok); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("poster %s: %d", id, resp.StatusCode)
		}
	}
}

// Wünschen aus der Reihe: der bestehende Wunsch-Aufruf (auch mit den
// Feldnamen der Reihe), danach steht der Wunsch am Film. Kommt der Film
// in die Mediathek, erledigt sich der Wunsch von selbst, und der Film
// steht als vorhanden in der Reihe.
func TestReiheFehlendWuenschenUndVonSelbstErledigt(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	reihe, ronin, extra := h.roninReihe()
	gtok := h.gast("Mara", false, h.lib.ID)

	code, w := h.wuenschen(gtok, `{"art":"movie","tmdbId":2002,"titel":"47 Ronin 2","jahr":2022}`)
	if code != 200 || w.TMDbID != "2002" || w.State != "open" {
		t.Fatalf("wünschen: %d %+v", code, w)
	}
	r, raw := h.reiheLesen(gtok, reihe)
	var gefunden bool
	for _, f := range r.Fehlend {
		if f.TMDbID == 2002 {
			gefunden = f.Wunsch != nil && f.Wunsch.ID == w.ID && f.Wunsch.State == "open"
		} else if f.Wunsch != nil {
			t.Fatalf("Wunsch am falschen Film: %s", raw)
		}
	}
	if !gefunden {
		t.Fatalf("Wunsch steht nicht am Film: %s", raw)
	}
	// Wer sich nichts gewünscht hat, sieht keinen Wunsch — auch nicht den
	// von jemand anderem.
	if r, raw := h.reiheLesen(h.tok, reihe); func() bool {
		for _, f := range r.Fehlend {
			if f.Wunsch != nil {
				return true
			}
		}
		return false
	}() {
		t.Fatalf("fremder Wunsch sichtbar: %s", raw)
	}
	// Noch einmal wünschen: derselbe Wunsch (kein Doppel).
	if code, w2 := h.wuenschen(gtok, `{"art":"movie","tmdbId":"2002","title":"47 Ronin 2","year":2022}`); code != 200 || w2.ID != w.ID {
		t.Fatalf("zweimal gewünscht: %d %+v", code, w2)
	}

	// Der Film kommt in die Mediathek (und TMDb ordnet ihn der Reihe zu).
	neu := h.reiheFilm("47 Ronin 2", 2022, "2002", 16)
	if err := h.st.TMDbReiheZuordnen(t.Context(), "1001", "47 Ronin", neu, 2022); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.WuenscheErfuellenFuer(t.Context(), h.svr().wunschSicht); err != nil {
		t.Fatal(err)
	}
	for _, x := range h.wuensche(gtok) {
		if x.ID == w.ID && (x.State != "done" || x.ItemID != neu) {
			t.Fatalf("Wunsch nicht von selbst erledigt: %+v", x)
		}
	}
	r, raw = h.reiheLesen(gtok, reihe)
	want := []string{ronin, "tmdb:2004", neu, "tmdb:2003", "tmdb:2005", extra}
	if strings.Join(r.Reihenfolge, ",") != strings.Join(want, ",") {
		t.Fatalf("reihenfolge %v, erwartet %v\n%s", r.Reihenfolge, want, raw)
	}
	for _, f := range r.Fehlend {
		if f.TMDbID == 2002 {
			t.Fatalf("vorhandener Film steht noch als fehlend da: %s", raw)
		}
	}
}

// Ein Film, der in einer Bibliothek liegt, die das Profil nicht sieht,
// ist für dieses Profil weder vorhanden noch „fehlend" — sonst verriete
// das Wünschen, dass es ihn gibt.
func TestReiheFehlendVerraetVerborgeneFilmeNicht(t *testing.T) {
	h, _ := mitReihenTMDb(t)
	reihe, _, _ := h.roninReihe()
	gtok := h.gast("Mara", false, h.lib.ID)
	// Eine zweite Bibliothek, die Mara nicht sieht, mit „47 Ronin 2".
	geheim, err := h.st.CreateLibrary(t.Context(), "Geheim", "movie", t.TempDir(), "de")
	if err != nil {
		t.Fatal(err)
	}
	a := 16
	it := &store.Item{LibraryID: geheim.ID, Kind: "movie", Title: "47 Ronin 2", Year: 2022,
		MatchState: "matched", AgeYears: &a}
	if err := h.st.UpsertItem(t.Context(), it); err != nil {
		t.Fatal(err)
	}
	if err := h.st.SetSourceID(t.Context(), it.ID, "tmdb", "2002"); err != nil {
		t.Fatal(err)
	}
	r, raw := h.reiheLesen(gtok, reihe)
	for _, f := range r.Fehlend {
		if f.TMDbID == 2002 {
			t.Fatalf("Film aus verborgener Bibliothek als fehlend angeboten: %s", raw)
		}
	}
	for _, id := range r.Reihenfolge {
		if id == it.ID || id == "tmdb:2002" {
			t.Fatalf("verborgener Film in der Reihenfolge: %s", raw)
		}
	}
}

// Der Weg des Posters gilt für Bild- und Medienschlüssel, andere Wege der
// Reihe nicht.
func TestReiheFehlendPosterWeg(t *testing.T) {
	for p, soll := range map[string]bool{
		"/api/v1/collections/col_1/fehlend/2002/poster":      true,
		"/api/v1/collections/col_1":                          false,
		"/api/v1/collections/col_1/fehlend/2002":             false,
		"/api/v1/collections/col_1/x/2002/poster":            false,
		"/api/v1/collections/col_1/fehlend/2002/poster/mehr": false,
	} {
		if reiheFehlendPosterWeg(p) != soll {
			t.Errorf("%s: erwartet %v", p, soll)
		}
	}
}
