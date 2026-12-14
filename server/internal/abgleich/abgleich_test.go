// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package abgleich

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRunden(t *testing.T) {
	for v, w := range map[float64]int{0: 0, -1: 0, 0.5: 1, 1: 1, 8.5: 9, 8.4: 8, 9.5: 10, 10: 10, 7.5: 8, 4.5: 5} {
		if got := Runden(v); got != w {
			t.Errorf("Runden(%v) = %d, erwartet %d", v, got, w)
		}
	}
}

const tag = int64(86400)

func TestEntscheiden(t *testing.T) {
	heute := 100 * tag
	faelle := []struct {
		name string
		l    Lage
		soll Tat
	}{
		{"alles gleich", Lage{Lokal: 8, Fern: 8, Zuletzt: 8, Holen: true, Senden: true}, Tat{}},
		{"gleich, noch nicht gemerkt", Lage{Lokal: 8, Fern: 8, Holen: true, Senden: true}, Tat{Merken: true}},
		{"beide gelöscht", Lage{Zuletzt: 7, Holen: true, Senden: true}, Tat{Merken: true}},
		{"nur in Bobcine geändert", Lage{Lokal: 9, Fern: 7, Zuletzt: 7, Holen: true, Senden: true}, Tat{Senden: true}},
		{"nur in Bobcine geändert, nur holen", Lage{Lokal: 9, Fern: 7, Zuletzt: 7, Holen: true}, Tat{}},
		{"neu in Bobcine", Lage{Lokal: 6, Holen: true, Senden: true}, Tat{Senden: true}},
		{"in Bobcine gelöscht", Lage{Fern: 7, Zuletzt: 7, Holen: true, Senden: true}, Tat{Senden: true}},
		{"nur beim Dienst geändert", Lage{Lokal: 7, Fern: 5, Zuletzt: 7, Holen: true, Senden: true}, Tat{LokalSetzen: true}},
		{"nur beim Dienst geändert, nur senden", Lage{Lokal: 7, Fern: 5, Zuletzt: 7, Senden: true}, Tat{}},
		{"neu beim Dienst", Lage{Fern: 9, Holen: true, Senden: true}, Tat{LokalSetzen: true}},
		{"beim Dienst gelöscht", Lage{Lokal: 7, Zuletzt: 7, Holen: true, Senden: true}, Tat{LokalSetzen: true}},
		{"beide geändert, Dienst neuer", Lage{Lokal: 6, LokalTag: 90 * tag, Fern: 9, FernTag: 95 * tag, Zuletzt: 7,
			Heute: heute, Holen: true, Senden: true}, Tat{LokalSetzen: true}},
		{"beide geändert, Bobcine neuer", Lage{Lokal: 6, LokalTag: 96 * tag, Fern: 9, FernTag: 95 * tag, Zuletzt: 7,
			Heute: heute, Holen: true, Senden: true}, Tat{Senden: true}},
		{"beide geändert, selber Tag: Bobcine", Lage{Lokal: 6, LokalTag: 95 * tag, Fern: 9, FernTag: 95 * tag, Zuletzt: 7,
			Heute: heute, Holen: true, Senden: true}, Tat{Senden: true}},
		{"beide geändert, Dienst ohne Tag (TMDb) zählt heute", Lage{Lokal: 6, LokalTag: 96 * tag, Fern: 9, Zuletzt: 7,
			Heute: heute, Holen: true, Senden: true}, Tat{LokalSetzen: true}},
		{"beide geändert, Dienst ohne Tag, Bobcine heute", Lage{Lokal: 6, LokalTag: heute, Fern: 9, Zuletzt: 7,
			Heute: heute, Holen: true, Senden: true}, Tat{Senden: true}},
		{"beide neu, Dienst neuer, nur senden", Lage{Lokal: 6, LokalTag: 90 * tag, Fern: 9, FernTag: 95 * tag,
			Heute: heute, Senden: true}, Tat{}},
	}
	for _, f := range faelle {
		if got := Entscheiden(f.l); got != f.soll {
			t.Errorf("%s: %+v, erwartet %+v", f.name, got, f.soll)
		}
	}
}

// TestKeinHinUndHer: Zwei Dienste, eine Bewertung. Wird sie bei einem
// Dienst geändert, übernimmt Bobcine sie und gibt sie an den anderen
// weiter — danach sind alle gleich, und weitere Abgleiche ändern nichts
// mehr. Ohne den gemerkten Wert je Dienst würde der zweite Dienst (noch
// mit dem alten Wert) die Bewertung beim nächsten Holen zurückdrehen.
func TestKeinHinUndHer(t *testing.T) {
	heute := 100 * tag
	type seite struct{ wert, zuletzt int }
	lokal := 7
	lokalTag := 50 * tag
	tmdb := seite{wert: 7, zuletzt: 7}
	trakt := seite{wert: 7, zuletzt: 7}

	// Bei TMDb auf 9 geändert.
	tmdb.wert = 9
	abgleichen := func(d *seite) (geaendert bool) {
		tat := Entscheiden(Lage{Lokal: lokal, LokalTag: lokalTag, Fern: d.wert, Zuletzt: d.zuletzt,
			Heute: heute, Holen: true, Senden: true})
		switch {
		case tat.LokalSetzen:
			lokal, lokalTag = d.wert, heute
			d.zuletzt = d.wert
			// an die anderen: Ausgang
			if d != &trakt {
				trakt.wert, trakt.zuletzt = lokal, lokal
			}
			if d != &tmdb {
				tmdb.wert, tmdb.zuletzt = lokal, lokal
			}
			return true
		case tat.Senden:
			d.wert, d.zuletzt = lokal, lokal
			return true
		case tat.Merken:
			d.zuletzt = lokal
		}
		return false
	}
	// Trakt zuerst (unverändert), dann TMDb, dann noch dreimal beide.
	if abgleichen(&trakt) {
		t.Fatal("Trakt unverändert, trotzdem etwas getan")
	}
	if !abgleichen(&tmdb) || lokal != 9 || trakt.wert != 9 {
		t.Fatalf("TMDb-Änderung nicht übernommen: lokal %d, trakt %d", lokal, trakt.wert)
	}
	for i := 0; i < 3; i++ {
		if abgleichen(&trakt) || abgleichen(&tmdb) {
			t.Fatalf("Runde %d: es springt noch (lokal %d, tmdb %+v, trakt %+v)", i, lokal, tmdb, trakt)
		}
	}
	if lokal != 9 || tmdb.wert != 9 || trakt.wert != 9 {
		t.Fatalf("Endstand: lokal %d, tmdb %+v, trakt %+v", lokal, tmdb, trakt)
	}
}

// ---------------------------------------------------------------- TMDb

type fakeTMDb struct {
	mu         sync.Mutex
	bestaetigt bool
	bewertung  map[string]float64 // movie/603, tv/1399
	abgemeldet bool
	fehler     []string
}

func (f *fakeTMDb) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer schluessel" {
			f.fehler = append(f.fehler, "ohne Schlüssel: "+r.URL.Path)
			w.WriteHeader(401)
			return
		}
		roh, _ := io.ReadAll(r.Body)
		p := strings.TrimPrefix(r.URL.Path, "/3")
		switch {
		case p == "/authentication/token/new":
			_, _ = io.WriteString(w, `{"success":true,"request_token":"rt1"}`)
		case p == "/authentication/session/new":
			if !f.bestaetigt || !strings.Contains(string(roh), `"rt1"`) {
				w.WriteHeader(401)
				_, _ = io.WriteString(w, `{"status_code":17,"status_message":"Session denied."}`)
				return
			}
			_, _ = io.WriteString(w, `{"success":true,"session_id":"sitz1"}`)
		case p == "/authentication/session" && r.Method == http.MethodDelete:
			f.abgemeldet = strings.Contains(string(roh), "sitz1")
			_, _ = io.WriteString(w, `{"success":true}`)
		case p == "/account":
			if r.URL.Query().Get("session_id") != "sitz1" {
				w.WriteHeader(401)
				return
			}
			_, _ = io.WriteString(w, `{"id":42,"username":"anna"}`)
		case strings.HasPrefix(p, "/account/42/rated/"):
			art := "movie"
			if strings.HasSuffix(p, "/tv") {
				art = "tv"
			}
			type erg struct {
				ID     int     `json:"id"`
				Rating float64 `json:"rating"`
			}
			out := []erg{}
			for k, v := range f.bewertung {
				var id int
				if a, rest, _ := strings.Cut(k, "/"); a == art {
					_ = json.Unmarshal([]byte(rest), &id)
					out = append(out, erg{id, v})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"page": 1, "total_pages": 1, "results": out})
		case strings.HasSuffix(p, "/rating"):
			if r.URL.Query().Get("session_id") != "sitz1" {
				w.WriteHeader(401)
				return
			}
			k := strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/rating")
			if r.Method == http.MethodDelete {
				delete(f.bewertung, k)
				_, _ = io.WriteString(w, `{"success":true,"status_code":13}`)
				return
			}
			var in struct{ Value float64 }
			_ = json.Unmarshal(roh, &in)
			if in.Value < 0.5 || in.Value > 10 {
				w.WriteHeader(400)
				return
			}
			f.bewertung[k] = in.Value
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"success":true,"status_code":1}`)
		default:
			f.fehler = append(f.fehler, "unbekannt: "+r.Method+" "+p)
			w.WriteHeader(404)
		}
	})
}

func TestTMDbAblauf(t *testing.T) {
	f := &fakeTMDb{bewertung: map[string]float64{"movie/603": 8.5, "tv/1399": 7}}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	ctx := context.Background()
	c := NeuTMDb("schluessel", srv.URL+"/3", "https://web.example")

	token, err := c.AnfrageToken(ctx)
	if err != nil || token != "rt1" {
		t.Fatalf("Anfrage-Token: %q %v", token, err)
	}
	if a := c.BestaetigenAdresse(token); a != "https://web.example/authenticate/rt1" {
		t.Fatalf("Adresse: %s", a)
	}
	if _, err := c.SitzungAnlegen(ctx, token); !errors.Is(err, ErrNochNicht) {
		t.Fatalf("vor dem Bestätigen: %v", err)
	}
	f.bestaetigt = true
	sitzung, err := c.SitzungAnlegen(ctx, token)
	if err != nil || sitzung != "sitz1" {
		t.Fatalf("Sitzung: %q %v", sitzung, err)
	}
	id, name, err := c.Konto(ctx, sitzung)
	if err != nil || id != "42" || name != "anna" {
		t.Fatalf("Konto: %s %s %v", id, name, err)
	}
	liste, voll, err := c.Bewertungen(ctx, sitzung, id)
	if err != nil || !voll || len(liste) != 2 {
		t.Fatalf("Bewertungen: %+v %v %v", liste, voll, err)
	}
	for _, e := range liste {
		if e.Art == "movie" && (e.TMDbID != "603" || e.Wert != 9) {
			t.Errorf("8,5 → 9: %+v", e)
		}
		if e.Art == "series" && (e.TMDbID != "1399" || e.Wert != 7) {
			t.Errorf("Serie: %+v", e)
		}
	}
	if err := c.Bewerten(ctx, sitzung, "movie", "604", 6); err != nil || f.bewertung["movie/604"] != 6 {
		t.Fatalf("senden: %v %v", err, f.bewertung)
	}
	if err := c.Bewerten(ctx, sitzung, "series", "1399", 0); err != nil || f.bewertung["tv/1399"] != 0 {
		t.Fatalf("löschen: %v %v", err, f.bewertung)
	}
	if err := c.Bewerten(ctx, "falsch", "movie", "604", 6); !errors.Is(err, ErrAbgemeldet) {
		t.Fatalf("falsche Sitzung: %v", err)
	}
	if err := c.Bewerten(ctx, sitzung, "movie", "60/../4", 6); err == nil {
		t.Fatal("Kennung mit Pfad angenommen")
	}
	if err := c.Abmelden(ctx, sitzung); err != nil || !f.abgemeldet {
		t.Fatalf("abmelden: %v %v", err, f.abgemeldet)
	}
	if len(f.fehler) > 0 {
		t.Fatalf("unerwartete Anfragen: %v", f.fehler)
	}
}

// ---------------------------------------------------------------- Trakt

type fakeTrakt struct {
	mu         sync.Mutex
	bestaetigt bool
	filme      []map[string]any
	gesendet   []string
	entfernt   []string
	widerrufen bool
	erneuert   bool
	fehler     []string
}

func (f *fakeTrakt) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("trakt-api-key") != "app" || r.Header.Get("trakt-api-version") != "2" ||
			!strings.HasPrefix(r.Header.Get("User-Agent"), "Bobcine") {
			f.fehler = append(f.fehler, "Kopfzeilen fehlen: "+r.URL.Path)
		}
		roh, _ := io.ReadAll(r.Body)
		authed := r.Header.Get("Authorization") == "Bearer zugang"
		switch r.URL.Path {
		case "/oauth/device/code":
			_, _ = io.WriteString(w, `{"device_code":"geraet","user_code":"ABCD1234","verification_url":"https://trakt.tv/activate","expires_in":600,"interval":5}`)
		case "/oauth/device/token":
			if !strings.Contains(string(roh), `"client_secret":"geheim"`) {
				w.WriteHeader(401)
				return
			}
			if !f.bestaetigt {
				w.WriteHeader(400)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"zugang","refresh_token":"neu","expires_in":86400,"created_at":`+
				jsonZahl(time.Now().Unix())+`}`)
		case "/oauth/token":
			f.erneuert = strings.Contains(string(roh), `"refresh_token":"neu"`)
			_, _ = io.WriteString(w, `{"access_token":"zugang","refresh_token":"neu2","expires_in":86400}`)
		case "/oauth/revoke":
			f.widerrufen = strings.Contains(string(roh), `"token":"zugang"`)
			w.WriteHeader(200)
		case "/users/settings":
			if !authed {
				w.WriteHeader(401)
				return
			}
			_, _ = io.WriteString(w, `{"user":{"username":"Anna","ids":{"slug":"anna"}}}`)
		case "/sync/ratings/movies":
			if !authed {
				w.WriteHeader(401)
				return
			}
			_ = json.NewEncoder(w).Encode(f.filme)
		case "/sync/ratings/shows":
			_, _ = io.WriteString(w, `[]`)
		case "/sync/ratings":
			f.gesendet = append(f.gesendet, string(roh))
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"added":{"movies":1}}`)
		case "/sync/ratings/remove":
			f.entfernt = append(f.entfernt, string(roh))
			_, _ = io.WriteString(w, `{"deleted":{"movies":1}}`)
		default:
			f.fehler = append(f.fehler, "unbekannt: "+r.URL.Path)
			w.WriteHeader(404)
		}
	})
}

func jsonZahl(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestTraktAblauf(t *testing.T) {
	f := &fakeTrakt{filme: []map[string]any{{"rated_at": "2026-12-01T10:00:00.000Z", "rating": 8, "type": "movie",
		"movie": map[string]any{"title": "Matrix", "ids": map[string]any{"trakt": 1, "imdb": "tt0133093", "tmdb": 603}}}}}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	ctx := context.Background()
	c := NeuTrakt("app", "geheim", srv.URL, "1.0")

	code, err := c.GeraetecodeHolen(ctx)
	if err != nil || code.Code != "ABCD1234" || code.Geheim != "geraet" || code.Abstand != 5*time.Second {
		t.Fatalf("Code: %+v %v", code, err)
	}
	if _, err := c.TokenAbfragen(ctx, code.Geheim); !errors.Is(err, ErrNochNicht) {
		t.Fatalf("vor dem Bestätigen: %v", err)
	}
	f.bestaetigt = true
	tok, err := c.TokenAbfragen(ctx, code.Geheim)
	if err != nil || tok.Zugang != "zugang" || tok.Erneuern != "neu" || time.Until(tok.Ablauf) < 23*time.Hour {
		t.Fatalf("Token: %+v %v", tok, err)
	}
	if n, err := c.Benutzer(ctx, tok.Zugang); err != nil || n != "anna" {
		t.Fatalf("Benutzer: %q %v", n, err)
	}
	liste, err := c.Bewertungen(ctx, tok.Zugang)
	if err != nil || len(liste) != 1 || liste[0].TMDbID != "603" || liste[0].IMDbID != "tt0133093" || liste[0].Wert != 8 ||
		liste[0].Zeit.IsZero() {
		t.Fatalf("Bewertungen: %+v %v", liste, err)
	}
	if _, err := c.Bewertungen(ctx, "falsch"); !errors.Is(err, ErrAbgemeldet) {
		t.Fatalf("falsches Token: %v", err)
	}
	if err := c.Senden(ctx, tok.Zugang, []Eintrag{{Art: "series", TMDbID: "1399", Wert: 10}}); err != nil ||
		len(f.gesendet) != 1 || !strings.Contains(f.gesendet[0], `"shows":[{"rating":10,"ids":{"tmdb":1399}}]`) {
		t.Fatalf("senden: %v %v", err, f.gesendet)
	}
	if err := c.Entfernen(ctx, tok.Zugang, []Eintrag{{Art: "movie", IMDbID: "tt0133093"}}); err != nil ||
		len(f.entfernt) != 1 || !strings.Contains(f.entfernt[0], `"movies":[{"ids":{"imdb":"tt0133093"}}]`) {
		t.Fatalf("entfernen: %v %v", err, f.entfernt)
	}
	if neu, err := c.Erneuern(ctx, "neu"); err != nil || neu.Erneuern != "neu2" || !f.erneuert {
		t.Fatalf("erneuern: %+v %v", neu, err)
	}
	if err := c.Widerrufen(ctx, "zugang"); err != nil || !f.widerrufen {
		t.Fatalf("widerrufen: %v", err)
	}
	if len(f.fehler) > 0 {
		t.Fatalf("unerwartet: %v", f.fehler)
	}
}
