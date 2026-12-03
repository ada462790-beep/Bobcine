// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// Der Vergleich allein: Specials zählen nie, kommende Staffeln und Folgen
// stehen mit erschienen=false da und zählen nicht als fehlend,
// Doppelfolgen decken alle ihre Nummern, und eine Staffel mit fremder
// Zählung (absolute Nummern) meldet lieber nichts als zu viel.
func TestStaffelnVergleichen(t *testing.T) {
	alt := reiheFehlendHeute
	reiheFehlendHeute = func() string { return "2026-12-03" }
	t.Cleanup(func() { reiheFehlendHeute = alt })

	staffeln := []meta.SerienStaffel{
		{Nummer: 0, Name: "Specials", Folgen: 3, Liste: []meta.SerienFolge{{Nr: 1, Datum: "2025-01-01"}}},
		{Nummer: 1, Name: "Staffel 1", Folgen: 5, Datum: "2025-06-04", Liste: []meta.SerienFolge{
			{Nr: 1, Datum: "2025-06-04"}, {Nr: 2, Datum: "2025-06-04"}, {Nr: 3, Titel: "Drei", Datum: "2025-06-11"},
			{Nr: 4, Titel: "Vier", Datum: "2025-06-18"}, {Nr: 5, Titel: "Fünf", Datum: "2099-01-01"}}},
		{Nummer: 2, Name: "Staffel 2", Folgen: 8, Datum: "2026-11-30", Liste: []meta.SerienFolge{
			{Nr: 1, Datum: "2026-11-30"}, {Nr: 2, Datum: "2026-12-07"}}},
		{Nummer: 3, Name: "Staffel 3", Folgen: 0, Datum: "2099-01-01"},
		{Nummer: 4, Name: "Staffel 4", Folgen: 2, Liste: []meta.SerienFolge{{Nr: 1, Datum: "2020-01-01"}, {Nr: 2, Datum: "2020-01-01"}}},
	}
	b := store.SerieBestand{
		Folgen: map[int]map[int]bool{
			1: {1: true, 2: true},            // 3 und 4 fehlen, 5 kommt noch
			4: {1: true, 2: true, 100: true}, // absolute Zählung: nichts melden
			7: {1: true},                     // TMDb kennt Staffel 7 nicht
		},
		Staffeln: map[int]bool{1: true, 4: true, 7: true},
	}
	v := staffelnVergleichen(staffeln, b)
	if len(v.Vorhanden) != 2 || v.Vorhanden[0] != 1 || v.Vorhanden[1] != 4 {
		t.Errorf("vorhanden: %v", v.Vorhanden)
	}
	if len(v.Fehlend) != 2 || v.Fehlend[0].Staffel != 2 || !v.Fehlend[0].Erschienen ||
		v.Fehlend[1].Staffel != 3 || v.Fehlend[1].Erschienen {
		t.Errorf("fehlend (Specials nie, 3 kommt noch): %+v", v.Fehlend)
	}
	if len(v.Folgen) != 1 || v.Folgen[0].Staffel != 1 || v.Folgen[0].Anzahl != 2 || len(v.Folgen[0].Folgen) != 3 ||
		v.Folgen[0].Folgen[0].Nr != 3 || v.Folgen[0].Folgen[2].Erschienen {
		t.Errorf("fehlende Folgen: %+v", v.Folgen)
	}

	// Eine Doppelfolge 3–4 deckt beide; dann fehlt nur noch die kommende 5.
	b.Folgen[1] = map[int]bool{1: true, 2: true, 3: true, 4: true}
	v = staffelnVergleichen(staffeln, b)
	if len(v.Folgen) != 1 || v.Folgen[0].Anzahl != 0 || len(v.Folgen[0].Folgen) != 1 || v.Folgen[0].Folgen[0].Nr != 5 {
		t.Errorf("nur die kommende Folge: %+v", v.Folgen)
	}
}

// falscheSerie spielt TMDb für „Stick" (500):
//
//	Staffel 0  Specials                         (nie fehlend)
//	Staffel 1  2025, Folgen 1–4 gesendet, 5 kommt 2099
//	Staffel 2  2026-05, drei Folgen gesendet, Poster /stick2.jpg
//	Staffel 3  2099, noch nicht gesendet
//
// staffeln zählt die Anfragen nach den Folgen der Staffeln.
func falscheSerie(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var staffeln atomic.Int32
	folgen := func(daten ...string) string {
		var teile []string
		for i, d := range daten {
			teile = append(teile, `{"episode_number":`+itoa(i+1)+`,"name":"Folge `+itoa(i+1)+`","air_date":"`+d+`"}`)
		}
		return `{"episodes":[` + strings.Join(teile, ",") + `]}`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer eyJtest" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/authentication":
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/search/multi":
			if strings.EqualFold(r.URL.Query().Get("query"), "stick") {
				_, _ = w.Write([]byte(`{"results":[{"media_type":"tv","id":500,"name":"Stick","original_name":"Stick","first_air_date":"2025-06-04","poster_path":"/stick.jpg","popularity":30}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"results":[]}`))
		case "/tv/500":
			anhang := r.URL.Query().Get("append_to_response")
			if strings.Contains(anhang, "season/") {
				staffeln.Add(1)
			}
			_, _ = w.Write([]byte(`{"id":500,"name":"Stick","original_name":"Stick","first_air_date":"2025-06-04",
			  "poster_path":"/stick.jpg","external_ids":{"imdb_id":"tt3000500"},"content_ratings":{"results":[]},
			  "translations":{"translations":[{"iso_3166_1":"DE","iso_639_1":"de","data":{"name":"Stick"}}]},
			  "seasons":[
			    {"season_number":0,"name":"Specials","episode_count":2,"air_date":"2025-01-01"},
			    {"season_number":1,"name":"Staffel 1","episode_count":5,"air_date":"2025-06-04","poster_path":"/stick1.jpg"},
			    {"season_number":2,"name":"Staffel 2","episode_count":3,"air_date":"2026-05-01","poster_path":"/stick2.jpg"},
			    {"season_number":3,"name":"Staffel 3","episode_count":0,"air_date":"2099-01-01"}],
			  "season/1":` + folgen("2025-06-04", "2025-06-04", "2025-06-11", "2025-06-18", "2099-02-01") + `,
			  "season/2":` + folgen("2026-05-01", "2026-05-08", "2026-05-15") + `,
			  "season/3":{"episodes":[]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &staffeln
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func mitSerienTMDb(t *testing.T) (*harness, *atomic.Int32) {
	t.Helper()
	tmdb, z := falscheSerie(t)
	t.Setenv("BOBCINE_TMDB_URL", tmdb.URL)
	t.Setenv("BOBCINE_TMDB_IMG_URL", tmdb.URL+"/bilder")
	h := newHarness(t)
	t.Cleanup(wunschPosterWG.Wait)
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"tmdbKey":"eyJtest"}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("schlüssel: %d %s", resp.StatusCode, raw)
	}
	return h, z
}

// stick legt „Stick" an: Staffel 1 mit Folge 1 und 2, dazu ein Special.
func (h *harness) stick() string {
	h.t.Helper()
	ctx := h.t.Context()
	if h.lib == nil {
		h.film("Nordlicht", 1)
	}
	se := &store.Item{LibraryID: h.lib.ID, Kind: "series", Title: "Stick", Year: 2025, MatchState: "matched"}
	if err := h.st.UpsertItem(ctx, se); err != nil {
		h.t.Fatal(err)
	}
	if err := h.st.SetSourceID(ctx, se.ID, "tmdb", "500"); err != nil {
		h.t.Fatal(err)
	}
	for _, sf := range [][2]int{{1, 1}, {1, 2}, {0, 1}} {
		h.stickFolge(se.ID, sf[0], sf[1])
	}
	return se.ID
}

func (h *harness) stickFolge(serie string, staffel, folge int) {
	h.t.Helper()
	ctx := h.t.Context()
	st := &store.Item{LibraryID: h.lib.ID, Kind: "season", ParentID: serie, Title: "Staffel", SeasonNo: staffel, MatchState: "matched"}
	if err := h.st.UpsertItem(ctx, st); err != nil {
		h.t.Fatal(err)
	}
	e := &store.Item{LibraryID: h.lib.ID, Kind: "episode", ParentID: st.ID, Title: "Folge", SeasonNo: staffel,
		EpisodeNo: folge, MatchState: "matched", RuntimeMS: 2_400_000}
	if err := h.st.UpsertItem(ctx, e); err != nil {
		h.t.Fatal(err)
	}
}

type serieMitFehlenden struct {
	FehlendeStaffeln []struct {
		Staffel    int                `json:"staffel"`
		Name       string             `json:"name"`
		Folgen     int                `json:"folgen"`
		Datum      string             `json:"datum"`
		Erschienen bool               `json:"erschienen"`
		Poster     string             `json:"poster"`
		Wunsch     *store.WunschStand `json:"wunsch"`
	} `json:"fehlendeStaffeln"`
	FehlendeFolgen []struct {
		Staffel int `json:"staffel"`
		Anzahl  int `json:"anzahl"`
		Folgen  []struct {
			Nr         int    `json:"nr"`
			Titel      string `json:"titel"`
			Erschienen bool   `json:"erschienen"`
		} `json:"folgen"`
	} `json:"fehlendeFolgen"`
}

func (h *harness) serieLesen(tok, id string) serieMitFehlenden {
	h.t.Helper()
	resp, raw := h.do("GET", "/api/v1/items/"+id, "", tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("%d %s", resp.StatusCode, raw)
	}
	var s serieMitFehlenden
	if err := json.Unmarshal(raw, &s); err != nil {
		h.t.Fatalf("%v: %s", err, raw)
	}
	return s
}

// Die Seite einer Serie nennt fehlende Staffeln (gesendete und kommende,
// nie die Specials) und fehlende Folgen vorhandener Staffeln — und fragt
// TMDb danach höchstens einmal pro Woche.
func TestSerieZeigtFehlendeStaffelnUndFolgen(t *testing.T) {
	h, zaehler := mitSerienTMDb(t)
	serie := h.stick()
	s := h.serieLesen(h.tok, serie)
	if len(s.FehlendeStaffeln) != 2 {
		t.Fatalf("fehlende Staffeln: %+v", s.FehlendeStaffeln)
	}
	s2, s3 := s.FehlendeStaffeln[0], s.FehlendeStaffeln[1]
	if s2.Staffel != 2 || !s2.Erschienen || s2.Folgen != 3 || s2.Name != "Staffel 2" ||
		s2.Poster != "/api/v1/wishes/poster/w185/stick2.jpg" || s2.Wunsch != nil {
		t.Errorf("Staffel 2: %+v", s2)
	}
	if s3.Staffel != 3 || s3.Erschienen || s3.Datum != "2099-01-01" {
		t.Errorf("Staffel 3 kommt erst: %+v", s3)
	}
	if len(s.FehlendeFolgen) != 1 || s.FehlendeFolgen[0].Staffel != 1 || s.FehlendeFolgen[0].Anzahl != 2 ||
		len(s.FehlendeFolgen[0].Folgen) != 3 || s.FehlendeFolgen[0].Folgen[0].Nr != 3 ||
		s.FehlendeFolgen[0].Folgen[0].Titel != "Folge 3" || s.FehlendeFolgen[0].Folgen[2].Erschienen {
		t.Errorf("fehlende Folgen: %+v", s.FehlendeFolgen)
	}
	vorher := zaehler.Load()
	h.serieLesen(h.tok, serie)
	if zaehler.Load() != vorher {
		t.Errorf("TMDb noch einmal gefragt: %d → %d", vorher, zaehler.Load())
	}
	// Das Vorabholen fragt nichts, was frisch ist.
	h.api.SerienStaffelnVorholen(t.Context())
	for bis := time.Now().Add(10 * time.Second); h.api.serienVorholen.gelaufen.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(bis) {
			t.Fatal("Vorabholen läuft nicht durch")
		}
	}
	if zaehler.Load() != vorher {
		t.Errorf("Vorabholen fragt Frisches: %d → %d", vorher, zaehler.Load())
	}
}

// Eine Staffel wünschen: ein eigener Wunsch je Staffel, wer ihn noch
// einmal wünscht, schliesst sich an; eine vorhandene Staffel ist „schon
// da"; die Verwaltung sieht die Staffel. Erfüllt ist der Wunsch, sobald
// eine Folge der Staffel da ist — die anderen bleiben offen.
func TestStaffelWuenschenUndErfuellen(t *testing.T) {
	h, _ := mitSerienTMDb(t)
	serie := h.stick()
	h.serieLesen(h.tok, serie) // füllt den Zwischenspeicher (Poster der Staffel)
	lea := h.gast("Lea", false, h.lib.ID)
	noa := h.gast("Noa", false, h.lib.ID)

	code, a := h.wuenschen(lea, `{"title":"Stick","art":"series","tmdbId":"500","staffel":2}`)
	if code != 200 || a.State != "open" || a.TMDbID != "500" || a.Poster != "/api/v1/wishes/poster/w185/stick2.jpg" {
		t.Fatalf("Staffel 2: %d %+v", code, a)
	}
	_, raw := h.do("GET", "/api/v1/wishes", "", lea)
	if !strings.Contains(string(raw), `"staffel":2`) {
		t.Errorf("Staffel fehlt in der Liste: %s", raw)
	}
	code, b := h.wuenschen(noa, `{"title":"Stick","art":"series","tmdbId":"500","staffel":2}`)
	if code != 200 || b.ID != a.ID || !b.Dabei {
		t.Errorf("anschliessen: %d %+v", code, b)
	}
	code, c := h.wuenschen(noa, `{"title":"Stick","art":"series","tmdbId":"500","staffel":3}`)
	if code != 200 || c.ID == a.ID {
		t.Errorf("Staffel 3 ist ein eigener Wunsch: %d %+v", code, c)
	}
	// Staffel 1 ist da; die ganze Serie auch.
	if resp, raw := h.do("POST", "/api/v1/wishes", `{"title":"Stick","art":"series","tmdbId":"500","staffel":1}`, lea); resp.StatusCode != 409 ||
		!strings.Contains(string(raw), "schon_da") || !strings.Contains(string(raw), `"staffel":1`) {
		t.Errorf("Staffel 1 schon da: %d %s", resp.StatusCode, raw)
	}
	if resp, _ := h.do("POST", "/api/v1/wishes", `{"title":"Stick","art":"series","tmdbId":"500"}`, lea); resp.StatusCode != 409 {
		t.Errorf("Serie schon da: %d", resp.StatusCode)
	}
	// Eine Staffel einer Serie, die das Profil nicht sieht: nicht zu wünschen.
	ohne := h.gast("Mia", false)
	if resp, _ := h.do("POST", "/api/v1/wishes", `{"title":"Stick","art":"series","tmdbId":"500","staffel":2}`, ohne); resp.StatusCode != 404 {
		t.Errorf("ohne Zugang: %d", resp.StatusCode)
	}

	// Die Seite der Serie kennt den eigenen Wunsch je Staffel.
	s := h.serieLesen(lea, serie)
	if s.FehlendeStaffeln[0].Wunsch == nil || s.FehlendeStaffeln[0].Wunsch.ID != a.ID || s.FehlendeStaffeln[1].Wunsch != nil {
		t.Errorf("Wunsch je Staffel für Lea: %+v", s.FehlendeStaffeln)
	}

	// Die Verwaltung sieht „Stick" mit Staffel 2 — und wer sich angeschlossen hat.
	_, raw = h.do("GET", "/api/v1/admin/wishes", "", h.tok)
	if !strings.Contains(string(raw), `"staffel":2`) || !strings.Contains(string(raw), `"staffel":3`) {
		t.Errorf("Verwaltung sieht die Staffeln nicht: %s", raw)
	}

	// Ein Durchlauf ohne Staffel 2 erfüllt nichts.
	if n, err := h.st.WuenscheErfuellenFuer(t.Context(), h.api.wunschSicht); err != nil || n != 0 {
		t.Fatalf("zu früh erfüllt: %d %v", n, err)
	}
	// Staffel 2 kommt dazu: Der Wunsch ist erfüllt, Staffel 3 bleibt offen.
	h.stickFolge(serie, 2, 1)
	if n, err := h.st.WuenscheErfuellenFuer(t.Context(), h.api.wunschSicht); err != nil || n != 1 {
		t.Fatalf("erfüllt: %d %v", n, err)
	}
	stand := map[string]wunschZeile{}
	for _, w := range h.wuensche(noa) {
		stand[w.ID] = w
	}
	if w := stand[a.ID]; w.State != "done" || w.ItemID != serie {
		t.Errorf("Staffel 2 erfüllt, mit der Serie: %+v", w)
	}
	if w := stand[c.ID]; w.State != "open" {
		t.Errorf("Staffel 3 bleibt offen: %+v", w)
	}
	// Und die Seite nennt Staffel 2 nicht mehr als fehlend.
	s = h.serieLesen(lea, serie)
	if len(s.FehlendeStaffeln) != 1 || s.FehlendeStaffeln[0].Staffel != 3 {
		t.Errorf("nach Staffel 2: %+v", s.FehlendeStaffeln)
	}
}

// Die Vorschläge beim Wünschen: Eine Serie, die schon da ist, nennt die
// vorhandenen und die fehlenden Staffeln, je fehlender ob sie schon
// gewünscht ist — ohne zu sagen, von wem.
func TestWunschVorschlaegeMitStaffeln(t *testing.T) {
	h, _ := mitSerienTMDb(t)
	serie := h.stick()
	lea := h.gast("Lea", false, h.lib.ID)
	if code, _ := h.wuenschen(lea, `{"title":"Stick","art":"series","tmdbId":"500","staffel":2}`); code != 200 {
		t.Fatal(code)
	}
	resp, raw := h.do("GET", "/api/v1/wishes/vorschlaege?q=Stick", "", h.tok)
	if resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, raw)
	}
	var v struct {
		Vorschlaege []struct {
			SchonDa         bool   `json:"schonDa"`
			ItemID          string `json:"itemId"`
			SchonGewuenscht bool   `json:"schonGewuenscht"`
			Staffeln        *struct {
				Vorhanden []int `json:"vorhanden"`
				Fehlend   []struct {
					Nr              int                `json:"nr"`
					SchonGewuenscht bool               `json:"schonGewuenscht"`
					Wunsch          *store.WunschStand `json:"wunsch"`
				} `json:"fehlend"`
				Kommend []struct {
					Nr    int    `json:"nr"`
					Datum string `json:"datum"`
				} `json:"kommend"`
			} `json:"staffeln"`
		} `json:"vorschlaege"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Vorschlaege) != 1 {
		t.Fatalf("%s", raw)
	}
	x := v.Vorschlaege[0]
	if !x.SchonDa || x.ItemID != serie || x.SchonGewuenscht || x.Staffeln == nil {
		t.Fatalf("Stick ist da: %s", raw)
	}
	st := x.Staffeln
	if len(st.Vorhanden) != 1 || st.Vorhanden[0] != 1 || len(st.Fehlend) != 1 || st.Fehlend[0].Nr != 2 ||
		!st.Fehlend[0].SchonGewuenscht || st.Fehlend[0].Wunsch != nil || len(st.Kommend) != 1 || st.Kommend[0].Nr != 3 {
		t.Errorf("Staffeln: %s", raw)
	}
	if strings.Contains(string(raw), "Lea") {
		t.Errorf("verrät, wer gewünscht hat: %s", raw)
	}
	// Für Lea selbst steht ihr Wunsch dabei.
	_, raw = h.do("GET", "/api/v1/wishes/vorschlaege?q=Stick", "", lea)
	if !strings.Contains(string(raw), `"wunsch":{"id"`) {
		t.Errorf("eigener Wunsch fehlt: %s", raw)
	}
}
