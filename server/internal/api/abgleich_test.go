// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Nachgebaute TMDb (nur, was der Abgleich braucht).
type tmdbAttrappe struct {
	mu         sync.Mutex
	bestaetigt bool
	bewertung  map[string]float64 // movie/603
	abgemeldet bool
	gesendet   int
}

func (f *tmdbAttrappe) wert(k string) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bewertung[k]
}

func (f *tmdbAttrappe) starten(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer eyJtest" {
			w.WriteHeader(401)
			return
		}
		roh, _ := io.ReadAll(r.Body)
		p := r.URL.Path
		switch {
		case p == "/authentication/token/new":
			_, _ = io.WriteString(w, `{"success":true,"request_token":"rt1"}`)
		case p == "/authentication/session/new":
			if !f.bestaetigt {
				w.WriteHeader(401)
				_, _ = io.WriteString(w, `{"status_code":17}`)
				return
			}
			_, _ = io.WriteString(w, `{"success":true,"session_id":"geheime-sitzung"}`)
		case p == "/authentication/session":
			f.abgemeldet = strings.Contains(string(roh), "geheime-sitzung")
			_, _ = io.WriteString(w, `{"success":true}`)
		case p == "/account":
			_, _ = io.WriteString(w, `{"id":42,"username":"anna_tmdb"}`)
		case strings.HasPrefix(p, "/account/42/rated/"):
			art := "movie"
			if strings.HasSuffix(p, "/tv") {
				art = "tv"
			}
			type erg struct {
				ID     json.Number `json:"id"`
				Rating float64     `json:"rating"`
			}
			out := []erg{}
			for k, v := range f.bewertung {
				if a, id, _ := strings.Cut(k, "/"); a == art {
					out = append(out, erg{json.Number(id), v})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 1, "results": out})
		case strings.HasSuffix(p, "/rating"):
			if r.URL.Query().Get("session_id") != "geheime-sitzung" {
				w.WriteHeader(401)
				return
			}
			k := strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/rating")
			f.gesendet++
			if r.Method == http.MethodDelete {
				delete(f.bewertung, k)
				return
			}
			var in struct{ Value float64 }
			_ = json.Unmarshal(roh, &in)
			f.bewertung[k] = in.Value
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"success":true}`)
		default:
			t.Errorf("TMDb-Attrappe: unerwartet %s %s", r.Method, p)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// warteBis wartet, bis bedingung gilt (der Abgleich läuft im Hintergrund).
func warteBis(t *testing.T, was string, bedingung func() bool) {
	t.Helper()
	for ende := time.Now().Add(10 * time.Second); time.Now().Before(ende); {
		if bedingung() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("nicht eingetreten: %s", was)
}

func (h *harness) kennungSetzen(id, tmdb, imdb string) {
	h.t.Helper()
	if _, err := h.st.DB().Exec(`UPDATE item SET tmdb_id = NULLIF(?, ''), imdb_id = NULLIF(?, '') WHERE id = ?`, tmdb, imdb, id); err != nil {
		h.t.Fatal(err)
	}
}

func TestTMDbVerbindenAbgleichenTrennen(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	attrappe := &tmdbAttrappe{bewertung: map[string]float64{"movie/603": 8.5}}
	srv := attrappe.starten(t)
	t.Setenv("BOBCINE_TMDB_URL", srv.URL)
	t.Setenv("BOBCINE_TMDB_WEB_URL", "https://web.example")

	matrix, _ := h.film("Matrix", 1)
	h.kennungSetzen(matrix, "603", "tt0133093")
	heat, _ := h.film("Heat", 1)
	h.kennungSetzen(heat, "949", "")
	anna := h.gast("Anna", false, h.lib.ID)
	kind := h.gast("Kind", true, h.lib.ID)

	// Ohne Schlüssel auf dem Server: nicht verfügbar.
	_, raw := h.do("GET", "/api/v1/me/abgleich", "", anna)
	if !strings.Contains(string(raw), `"grund":"fehlt_schluessel"`) {
		t.Fatalf("ohne Schlüssel: %s", raw)
	}
	if resp, _ := h.do("POST", "/api/v1/me/abgleich/tmdb/verbinden", "", anna); resp.StatusCode != 409 {
		t.Fatalf("verbinden ohne Schlüssel: %d", resp.StatusCode)
	}
	_ = h.st.SetSetting(ctx, keyTMDb, "eyJtest")

	// Kinderprofile verbinden nichts.
	if resp, _ := h.do("POST", "/api/v1/me/abgleich/tmdb/verbinden", "", kind); resp.StatusCode != 403 {
		t.Fatalf("Kind verbindet: %d", resp.StatusCode)
	}
	if resp, _ := h.do("POST", "/api/v1/me/abgleich/gibtsnicht/verbinden", "", anna); resp.StatusCode != 404 {
		t.Fatalf("unbekannter Dienst: %d", resp.StatusCode)
	}

	// Anna bewertet Heat schon vorher.
	if resp, _ := h.do("PUT", "/api/v1/items/"+heat+"/rating", `{"rating":6}`, anna); resp.StatusCode != 204 {
		t.Fatalf("bewerten: %d", resp.StatusCode)
	}

	resp, raw := h.do("POST", "/api/v1/me/abgleich/tmdb/verbinden", "", anna)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"adresse":"https://web.example/authenticate/rt1"`) {
		t.Fatalf("verbinden: %d %s", resp.StatusCode, raw)
	}
	if _, raw = h.do("POST", "/api/v1/me/abgleich/tmdb/pruefen", "", anna); !strings.Contains(string(raw), `"warten":true`) {
		t.Fatalf("vor dem Bestätigen: %s", raw)
	}
	attrappe.mu.Lock()
	attrappe.bestaetigt = true
	attrappe.mu.Unlock()
	if _, raw = h.do("POST", "/api/v1/me/abgleich/tmdb/pruefen", "", anna); !strings.Contains(string(raw), `"verbunden":true`) {
		t.Fatalf("nach dem Bestätigen: %s", raw)
	}

	// Erster Abgleich: Matrix kommt von TMDb (8,5 → 9), Heat geht hin.
	annaID := h.idVon(anna)
	warteBis(t, "Matrix übernommen", func() bool {
		r, _ := h.st.RatingsFor(ctx, annaID, []string{matrix})
		return r[matrix] == 9
	})
	warteBis(t, "Heat gesendet", func() bool { return attrappe.wert("movie/949") == 6 })

	// Der Stand: verbunden, mit Namen — das Token geht nie hinaus.
	_, raw = h.do("GET", "/api/v1/me/abgleich", "", anna)
	if !strings.Contains(string(raw), `"verbunden":true`) || !strings.Contains(string(raw), `"konto":"anna_tmdb"`) ||
		strings.Contains(string(raw), "geheime-sitzung") {
		t.Fatalf("Stand: %s", raw)
	}
	// Ein anderes Profil sieht davon nichts und kann nichts trennen.
	_, raw = h.do("GET", "/api/v1/me/abgleich", "", h.tok)
	if strings.Contains(string(raw), `"verbunden":true`) || strings.Contains(string(raw), "anna_tmdb") {
		t.Fatalf("Besitzer sieht Annas Verbindung: %s", raw)
	}
	if resp, _ := h.do("DELETE", "/api/v1/me/abgleich/tmdb", "", h.tok); resp.StatusCode != 204 {
		t.Fatalf("Besitzer trennt (sein eigenes, nichts): %d", resp.StatusCode)
	}
	if v, err := h.st.DienstVerbindung(ctx, annaID, "tmdb"); err != nil || v == nil {
		t.Fatalf("Annas Verbindung weg: %v", err)
	}
	// Die Verwaltung sieht nur, dass Anna verbunden ist.
	_, raw = h.do("GET", "/api/v1/admin/accounts", "", h.tok)
	if !strings.Contains(string(raw), `"abgleich":["tmdb"]`) || strings.Contains(string(raw), "anna_tmdb") ||
		strings.Contains(string(raw), "geheime-sitzung") || strings.Contains(string(raw), `"rating"`) {
		t.Fatalf("Verwaltung: %s", raw)
	}

	// Neu bewertet in Bobcine: geht sofort an TMDb, auch das Löschen.
	if resp, _ := h.do("PUT", "/api/v1/items/"+matrix+"/rating", `{"rating":7}`, anna); resp.StatusCode != 204 {
		t.Fatalf("bewerten: %d", resp.StatusCode)
	}
	warteBis(t, "7 an TMDb", func() bool { return attrappe.wert("movie/603") == 7 })
	h.do("PUT", "/api/v1/items/"+heat+"/rating", `{"rating":0}`, anna)
	warteBis(t, "gelöscht bei TMDb", func() bool { return attrappe.wert("movie/949") == 0 })

	// Ein weiterer Abgleich ändert nichts mehr (kein Hin und Her).
	attrappe.mu.Lock()
	vorher := attrappe.gesendet
	attrappe.mu.Unlock()
	if err := h.api.abgleichen(ctx, annaID, "tmdb"); err != nil {
		t.Fatal(err)
	}
	h.api.ausgangAbarbeiten(ctx)
	attrappe.mu.Lock()
	nachher := attrappe.gesendet
	attrappe.mu.Unlock()
	if nachher != vorher {
		t.Fatalf("zweiter Abgleich sendete noch %d Mal", nachher-vorher)
	}
	if r, _ := h.st.RatingsFor(ctx, annaID, []string{matrix, heat}); r[matrix] != 7 || r[heat] != 0 {
		t.Fatalf("nach dem zweiten Abgleich: %v", r)
	}

	// Bei TMDb geändert: kommt beim nächsten Holen.
	attrappe.mu.Lock()
	attrappe.bewertung["movie/603"] = 3
	attrappe.mu.Unlock()
	if resp, _ := h.do("POST", "/api/v1/me/abgleich/tmdb/jetzt", "", anna); resp.StatusCode != 202 {
		t.Fatalf("jetzt: %d", resp.StatusCode)
	}
	warteBis(t, "3 von TMDb", func() bool {
		r, _ := h.st.RatingsFor(ctx, annaID, []string{matrix})
		return r[matrix] == 3
	})

	// Nur senden: Änderungen bei TMDb bleiben dort.
	if resp, _ := h.do("PUT", "/api/v1/me/abgleich/tmdb", `{"modus":"senden"}`, anna); resp.StatusCode != 204 {
		t.Fatalf("Modus: %d", resp.StatusCode)
	}
	if resp, _ := h.do("PUT", "/api/v1/me/abgleich/tmdb", `{"modus":"irgendwie"}`, anna); resp.StatusCode != 400 {
		t.Fatalf("falscher Modus: %d", resp.StatusCode)
	}
	attrappe.mu.Lock()
	attrappe.bewertung["movie/603"] = 10
	attrappe.mu.Unlock()
	if err := h.api.abgleichen(ctx, annaID, "tmdb"); err != nil {
		t.Fatal(err)
	}
	if r, _ := h.st.RatingsFor(ctx, annaID, []string{matrix}); r[matrix] != 3 {
		t.Fatalf("nur senden hat geholt: %v", r)
	}

	// Trennen: Token weg, bei TMDb abgemeldet.
	if resp, raw := h.do("DELETE", "/api/v1/me/abgleich/tmdb", "", anna); resp.StatusCode != 200 ||
		!strings.Contains(string(raw), `"abgemeldet":true`) {
		t.Fatalf("trennen: %d %s", resp.StatusCode, raw)
	}
	if _, err := h.st.DienstVerbindung(ctx, annaID, "tmdb"); err == nil {
		t.Fatal("Verbindung nach dem Trennen noch da")
	}
	attrappe.mu.Lock()
	ab := attrappe.abgemeldet
	attrappe.mu.Unlock()
	if !ab {
		t.Fatal("bei TMDb nicht abgemeldet")
	}
	// Bewertungen in Bobcine bleiben.
	if r, _ := h.st.RatingsFor(ctx, annaID, []string{matrix}); r[matrix] != 3 {
		t.Fatalf("Bewertung nach dem Trennen: %v", r)
	}
}

// Nachgebautes Trakt.
type traktAttrappe struct {
	mu         sync.Mutex
	bestaetigt bool
	filme      []map[string]any
	gesendet   []string
	widerrufen bool
}

func (f *traktAttrappe) starten(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("trakt-api-key") != "app-id" || r.Header.Get("trakt-api-version") != "2" {
			w.WriteHeader(403)
			return
		}
		roh, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/oauth/device/code":
			_, _ = io.WriteString(w, `{"device_code":"geraet-geheim","user_code":"ABCD1234","verification_url":"https://trakt.tv/activate","expires_in":600,"interval":1}`)
		case "/oauth/device/token":
			if !f.bestaetigt {
				w.WriteHeader(400)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"trakt-zugang","refresh_token":"trakt-erneuern","expires_in":7776000}`)
		case "/oauth/revoke":
			f.widerrufen = strings.Contains(string(roh), "trakt-zugang")
		case "/users/settings":
			_, _ = io.WriteString(w, `{"user":{"username":"Anna","ids":{"slug":"anna-trakt"}}}`)
		case "/sync/ratings/movies":
			_ = json.NewEncoder(w).Encode(f.filme)
		case "/sync/ratings/shows":
			_, _ = io.WriteString(w, `[]`)
		case "/sync/ratings", "/sync/ratings/remove":
			f.gesendet = append(f.gesendet, r.URL.Path+" "+string(roh))
			w.WriteHeader(201)
		default:
			t.Errorf("Trakt-Attrappe: unerwartet %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTraktVerbindenUndKonflikte(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	attrappe := &traktAttrappe{}
	srv := attrappe.starten(t)
	t.Setenv("BOBCINE_TRAKT_URL", srv.URL)

	alt, _ := h.film("Alter Film", 1)
	h.kennungSetzen(alt, "", "tt0000001") // nur IMDb — Trakt kennt das
	neu, _ := h.film("Neuer Film", 1)
	h.kennungSetzen(neu, "2", "")
	anna := h.gast("Anna", false, h.lib.ID)
	annaID := h.idVon(anna)

	// Ohne App: klarer Hinweis statt Knopf.
	_, raw := h.do("GET", "/api/v1/me/abgleich", "", anna)
	if !strings.Contains(string(raw), `"grund":"fehlt_app"`) {
		t.Fatalf("ohne App: %s", raw)
	}
	if resp, _ := h.do("POST", "/api/v1/me/abgleich/trakt/verbinden", "", anna); resp.StatusCode != 409 {
		t.Fatalf("verbinden ohne App: %d", resp.StatusCode)
	}
	// Die App trägt der Besitzer in der Verwaltung ein; zurück kommt nur „eingerichtet".
	if resp, raw := h.do("PUT", "/api/v1/admin/metadata", `{"traktClientId":"app-id","traktClientSecret":"app-geheim"}`, h.tok); resp.StatusCode != 200 ||
		strings.Contains(string(raw), "app-geheim") || !strings.Contains(string(raw), `"trakt":{"ausUmgebung":false,"configured":true}`) {
		t.Fatalf("App eintragen: %d %s", resp.StatusCode, raw)
	}
	if resp, _ := h.do("PUT", "/api/v1/admin/metadata", `{"traktClientId":"x"}`, anna); resp.StatusCode < 400 ||
		h.st.Setting(ctx, keyTraktID, "") != "app-id" {
		t.Fatalf("Haushaltsprofil trägt App ein: %d", resp.StatusCode)
	}

	// Bobcine: Alter Film 4 (vor langer Zeit), Neuer Film 9 (heute).
	_ = h.st.SetRating(ctx, annaID, neu, 9, false)
	if _, err := h.st.BewertungUebernehmen(ctx, annaID, alt, 4, time.Now().AddDate(-1, 0, 0).Unix(), false, true); err != nil {
		t.Fatal(err)
	}
	// Trakt: Alter Film 8 (letzten Monat — neuer als in Bobcine),
	// Neuer Film 5 (vor zwei Jahren — älter als in Bobcine).
	attrappe.filme = []map[string]any{
		{"rated_at": time.Now().AddDate(0, -1, 0).UTC().Format(time.RFC3339), "rating": 8,
			"movie": map[string]any{"ids": map[string]any{"imdb": "tt0000001"}}},
		{"rated_at": time.Now().AddDate(-2, 0, 0).UTC().Format(time.RFC3339), "rating": 5,
			"movie": map[string]any{"ids": map[string]any{"tmdb": 2}}},
	}

	resp, raw := h.do("POST", "/api/v1/me/abgleich/trakt/verbinden", "", anna)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"code":"ABCD1234"`) || strings.Contains(string(raw), "geraet-geheim") {
		t.Fatalf("verbinden: %d %s", resp.StatusCode, raw)
	}
	if _, raw = h.do("POST", "/api/v1/me/abgleich/trakt/pruefen", "", anna); !strings.Contains(string(raw), `"warten":true`) {
		t.Fatalf("vor dem Bestätigen: %s", raw)
	}
	attrappe.mu.Lock()
	attrappe.bestaetigt = true
	attrappe.mu.Unlock()
	// Zu früh nachgefragt: warten, ohne Trakt zu fragen.
	if _, raw = h.do("POST", "/api/v1/me/abgleich/trakt/pruefen", "", anna); !strings.Contains(string(raw), `"warten":true`) {
		t.Fatalf("zu früh: %s", raw)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, raw = h.do("POST", "/api/v1/me/abgleich/trakt/pruefen", "", anna); !strings.Contains(string(raw), `"verbunden":true`) {
		t.Fatalf("nach dem Bestätigen: %s", raw)
	}

	warteBis(t, "Konflikte entschieden", func() bool {
		r, _ := h.st.RatingsFor(ctx, annaID, []string{alt})
		attrappe.mu.Lock()
		defer attrappe.mu.Unlock()
		return r[alt] == 8 && len(attrappe.gesendet) > 0
	})
	attrappe.mu.Lock()
	gesendet := strings.Join(attrappe.gesendet, "\n")
	attrappe.mu.Unlock()
	if !strings.Contains(gesendet, `/sync/ratings {"movies":[{"rating":9`) || !strings.Contains(gesendet, `"tmdb":2`) {
		t.Fatalf("an Trakt: %s", gesendet)
	}
	if r, _ := h.st.RatingsFor(ctx, annaID, []string{neu}); r[neu] != 9 {
		t.Fatalf("Bobcine war neuer: %v", r)
	}
	_, raw = h.do("GET", "/api/v1/me/abgleich", "", anna)
	if !strings.Contains(string(raw), `"konto":"anna-trakt"`) || strings.Contains(string(raw), "trakt-zugang") ||
		strings.Contains(string(raw), "trakt-erneuern") {
		t.Fatalf("Stand: %s", raw)
	}
	if resp, _ := h.do("DELETE", "/api/v1/me/abgleich/trakt", "", anna); resp.StatusCode != 200 {
		t.Fatalf("trennen: %d", resp.StatusCode)
	}
	attrappe.mu.Lock()
	defer attrappe.mu.Unlock()
	if !attrappe.widerrufen {
		t.Fatal("bei Trakt nicht widerrufen")
	}
}

func TestIMDbImport(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	matrix, _ := h.film("Matrix", 1)
	h.kennungSetzen(matrix, "603", "tt0133093")
	heat, _ := h.film("Heat", 1)
	h.kennungSetzen(heat, "949", "tt0113277")
	owner := h.ownerID()
	_ = h.st.SetRating(ctx, owner, heat, 3, false)

	csv := "\ufeffConst,Your Rating,Date Rated,Title,Original Title,URL,Title Type,IMDb Rating,Runtime (mins),Year,Genres,Num Votes,Release Date,Directors\n" +
		`tt0133093,9,2024-03-01,"The Matrix","The Matrix",https://www.imdb.com/title/tt0133093/,Movie,8.7,136,1999,"Action, Sci-Fi",2000000,1999-03-24,"Lana Wachowski, Lilly Wachowski"` + "\n" +
		`tt0113277,8,2024-03-02,Heat,Heat,https://www.imdb.com/title/tt0113277/,Movie,8.3,170,1995,"Crime",700000,1995-12-15,Michael Mann` + "\n" +
		`tt0816692,10,2024-03-03,"Interstellar",Interstellar,https://www.imdb.com/title/tt0816692/,Movie,8.7,169,2014,"Sci-Fi",2000000,2014-11-05,Christopher Nolan` + "\n" +
		`tt0903747,9,2024-03-04,"Breaking Bad","Breaking Bad",https://www.imdb.com/title/tt0903747/,TV Series,9.5,49,2008,"Drama",2000000,2008-01-20,` + "\n" +
		`kaputt,11,,,,,,,,,,,,` + "\n"

	hoch := func(q string) map[string]int {
		req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/me/abgleich/imdb"+q, strings.NewReader(csv))
		req.Header.Set("Authorization", "Bearer "+h.tok)
		req.Header.Set("Content-Type", "text/csv")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		roh, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("Import: %d %s", resp.StatusCode, roh)
		}
		out := map[string]int{}
		_ = json.Unmarshal(roh, &out)
		return out
	}
	e := hoch("")
	if e["uebernommen"] != 1 || e["schonBewertet"] != 1 || e["nichtDa"] != 2 || e["alsWunsch"] != 0 || e["ungueltig"] != 1 {
		t.Fatalf("erster Import: %v", e)
	}
	if r, _ := h.st.RatingsFor(ctx, owner, []string{matrix, heat}); r[matrix] != 9 || r[heat] != 3 {
		t.Fatalf("bestehende überschrieben? %v", r)
	}
	e = hoch("?ueberschreiben=1&wuensche=1")
	if e["uebernommen"] != 1 || e["schonBewertet"] != 1 || e["nichtDa"] != 2 || e["alsWunsch"] != 2 {
		t.Fatalf("zweiter Import: %v", e)
	}
	if r, _ := h.st.RatingsFor(ctx, owner, []string{heat}); r[heat] != 8 {
		t.Fatalf("nicht überschrieben: %v", r)
	}
	ws, _ := h.st.Wishes(ctx, owner, false)
	if len(ws) != 2 {
		t.Fatalf("Wünsche: %+v", ws)
	}
	// Interstellar kommt in die Mediathek: die Bewertung ist schon da.
	inter, _ := h.film("Interstellar", 1)
	h.kennungSetzen(inter, "157336", "tt0816692")
	h.api.vorgemerkteEinloesen(ctx)
	if r, _ := h.st.RatingsFor(ctx, owner, []string{inter}); r[inter] != 10 {
		t.Fatalf("vorgemerkt: %v", r)
	}

	// Kein Export: klare Meldung.
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/me/abgleich/imdb", strings.NewReader("a;b\n1;2\n"))
	req.Header.Set("Authorization", "Bearer "+h.tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("kein Export: %d", resp.StatusCode)
	}
	// Zu gross.
	req, _ = http.NewRequest("POST", h.srv.URL+"/api/v1/me/abgleich/imdb", strings.NewReader(strings.Repeat("x", imdbHoechstens+10)))
	req.Header.Set("Authorization", "Bearer "+h.tok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 413 {
		t.Fatalf("zu gross: %d", resp.StatusCode)
	}
}

func TestIMDbLesenRobust(t *testing.T) {
	// Semikolon (Tabellenprogramm), andere Reihenfolge, Gross/klein, 8,5.
	roh := []byte("\"YOUR RATING\";\"const\";\"title type\"\n\"8,5\";\"TT0133093\";\"movie\"\n7;tt0133093;movie\n")
	z, ungueltig, err := imdbLesen(roh)
	if err != nil || len(z) != 1 || z[0].wert != 9 || z[0].kennung != "tt0133093" || z[0].art != "movie" || ungueltig != 1 {
		t.Fatalf("%+v %d %v", z, ungueltig, err)
	}
}
