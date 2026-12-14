// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package abgleich

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// TMDb: Bewertungen eines Kontos bei TMDb über die offizielle API v3.
//
// Angemeldet wird mit dem Ablauf von TMDb selbst: Bobcine holt ein
// Anfrage-Token, die Person bestätigt es auf themoviedb.org, und daraus
// wird eine Sitzung (session_id). Ihr Passwort sieht Bobcine nie. Den
// Schlüssel der App (den API Read Access Token) hat der Besitzer in der
// Verwaltung hinterlegt — derselbe wie für die Metadaten.
type TMDb struct {
	Schluessel string // API Read Access Token des Servers
	Basis      string // https://api.themoviedb.org/3
	Web        string // https://www.themoviedb.org
	HTTP       *http.Client
}

// Vorgaben, überschreibbar mit BOBCINE_TMDB_URL und BOBCINE_TMDB_WEB_URL.
const (
	TMDbBasis = "https://api.themoviedb.org/3"
	TMDbWeb   = "https://www.themoviedb.org"
)

// NeuTMDb: mit Vorgaben für leere Adressen.
func NeuTMDb(schluessel, basis, web string) *TMDb {
	if basis == "" {
		basis = TMDbBasis
	}
	if web == "" {
		web = TMDbWeb
	}
	return &TMDb{Schluessel: schluessel, Basis: strings.TrimRight(basis, "/"), Web: strings.TrimRight(web, "/"),
		HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// tmdbFehler: Antwort von TMDb mit status_code (etwa 17 „Session denied").
type tmdbFehler struct {
	HTTP   int
	Code   int    `json:"status_code"`
	Text   string `json:"status_message"`
	Erfolg bool   `json:"success"`
}

func (f *tmdbFehler) Error() string {
	return fmt.Sprintf("TMDb antwortete mit %d (%d %s)", f.HTTP, f.Code, f.Text)
}

func (t *TMDb) anfrage(ctx context.Context, methode, pfad string, q url.Values, rumpf, aus any) error {
	if t.Schluessel == "" {
		return fmt.Errorf("für TMDb fehlt der Schlüssel")
	}
	u := t.Basis + pfad
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var body io.Reader
	if rumpf != nil {
		b, err := json.Marshal(rumpf)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, u, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+t.Schluessel)
	req.Header.Set("Accept", "application/json")
	if rumpf != nil {
		req.Header.Set("Content-Type", "application/json;charset=utf-8")
	}
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("TMDb nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	roh, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		f := &tmdbFehler{HTTP: resp.StatusCode}
		_ = json.Unmarshal(roh, f)
		return f
	}
	if aus == nil {
		return nil
	}
	return json.Unmarshal(roh, aus)
}

// sitzungFehler: Eine ungültige Sitzung (beim Dienst abgemeldet) heisst
// ErrAbgemeldet. TMDb sagt 401 mit status_code 3 oder 17.
func sitzungFehler(err error) error {
	if f, ok := err.(*tmdbFehler); ok && f.HTTP == http.StatusUnauthorized {
		return ErrAbgemeldet
	}
	return err
}

// AnfrageToken: der erste Schritt der Anmeldung. Die Person bestätigt es
// unter BestaetigenAdresse.
func (t *TMDb) AnfrageToken(ctx context.Context) (string, error) {
	var a struct {
		Token string `json:"request_token"`
	}
	if err := t.anfrage(ctx, http.MethodGet, "/authentication/token/new", nil, nil, &a); err != nil {
		return "", err
	}
	if a.Token == "" {
		return "", fmt.Errorf("TMDb gab kein Anfrage-Token")
	}
	return a.Token, nil
}

// BestaetigenAdresse: dort bestätigt die Person auf themoviedb.org.
func (t *TMDb) BestaetigenAdresse(token string) string {
	return t.Web + "/authenticate/" + url.PathEscape(token)
}

// SitzungAnlegen: aus dem bestätigten Anfrage-Token wird eine Sitzung.
// Noch nicht bestätigt: ErrNochNicht.
func (t *TMDb) SitzungAnlegen(ctx context.Context, token string) (string, error) {
	var a struct {
		Sitzung string `json:"session_id"`
	}
	err := t.anfrage(ctx, http.MethodPost, "/authentication/session/new", nil,
		map[string]string{"request_token": token}, &a)
	if f, ok := err.(*tmdbFehler); ok && (f.HTTP == http.StatusUnauthorized || f.HTTP == http.StatusForbidden) {
		return "", ErrNochNicht
	}
	if err != nil {
		return "", err
	}
	if a.Sitzung == "" {
		return "", ErrNochNicht
	}
	return a.Sitzung, nil
}

// Konto: Kennung und Name des TMDb-Kontos zur Sitzung.
func (t *TMDb) Konto(ctx context.Context, sitzung string) (id, name string, err error) {
	var a struct {
		ID   int64  `json:"id"`
		Name string `json:"username"`
	}
	if err := t.anfrage(ctx, http.MethodGet, "/account", url.Values{"session_id": {sitzung}}, nil, &a); err != nil {
		return "", "", sitzungFehler(err)
	}
	return strconv.FormatInt(a.ID, 10), a.Name, nil
}

// Abmelden beendet die Sitzung bei TMDb.
func (t *TMDb) Abmelden(ctx context.Context, sitzung string) error {
	err := t.anfrage(ctx, http.MethodDelete, "/authentication/session", nil,
		map[string]string{"session_id": sitzung}, nil)
	if sitzungFehler(err) == ErrAbgemeldet {
		return nil // schon weg
	}
	return err
}

func tmdbArt(art string) (string, error) {
	switch art {
	case "movie":
		return "movie", nil
	case "series":
		return "tv", nil
	}
	return "", fmt.Errorf("TMDb bewertet nur Filme und Serien, nicht %q", art)
}

func tmdbKennungPruefen(id string) error {
	if id == "" || len(id) > 12 {
		return fmt.Errorf("ungültige TMDb-Kennung %q", id)
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return fmt.Errorf("ungültige TMDb-Kennung %q", id)
		}
	}
	return nil
}

// Bewerten: Bewertung 1..10 senden (TMDb nimmt 0,5 bis 10; Bobcine
// schickt die ganze Zahl). wert 0 löscht sie dort.
func (t *TMDb) Bewerten(ctx context.Context, sitzung, art, tmdbID string, wert int) error {
	a, err := tmdbArt(art)
	if err != nil {
		return err
	}
	if err := tmdbKennungPruefen(tmdbID); err != nil {
		return err
	}
	pfad := "/" + a + "/" + tmdbID + "/rating"
	q := url.Values{"session_id": {sitzung}}
	if wert <= 0 {
		err = t.anfrage(ctx, http.MethodDelete, pfad, q, nil, nil)
		// Schon nicht (mehr) bewertet: Das Ziel ist erreicht.
		if f, ok := err.(*tmdbFehler); ok && f.HTTP == http.StatusNotFound {
			return nil
		}
		return sitzungFehler(err)
	}
	return sitzungFehler(t.anfrage(ctx, http.MethodPost, pfad, q, map[string]float64{"value": float64(min(wert, 10))}, nil))
}

// tmdbSeitenHoechstens: so viele Seiten zu je 20 holt Bewertungen
// höchstens je Art (10 000 Titel). Mehr: unvollständig.
const tmdbSeitenHoechstens = 500

// Bewertungen: alle Bewertungen des Kontos (Filme und Serien).
// vollstaendig ist false, wenn nicht alle Seiten geholt wurden.
func (t *TMDb) Bewertungen(ctx context.Context, sitzung, konto string) (out []Eintrag, vollstaendig bool, err error) {
	if err := tmdbKennungPruefen(konto); err != nil {
		return nil, false, err
	}
	vollstaendig = true
	for _, art := range []string{"movie", "series"} {
		pfad := "/account/" + konto + "/rated/movies"
		if art == "series" {
			pfad = "/account/" + konto + "/rated/tv"
		}
		for seite := 1; ; seite++ {
			var a struct {
				Seiten    int `json:"total_pages"`
				Ergebnise []struct {
					ID     int64   `json:"id"`
					Rating float64 `json:"rating"`
				} `json:"results"`
			}
			q := url.Values{"session_id": {sitzung}, "page": {strconv.Itoa(seite)}, "sort_by": {"created_at.asc"}}
			if err := t.anfrage(ctx, http.MethodGet, pfad, q, nil, &a); err != nil {
				return nil, false, sitzungFehler(err)
			}
			for _, e := range a.Ergebnise {
				if w := Runden(e.Rating); w > 0 && e.ID > 0 {
					out = append(out, Eintrag{Art: art, TMDbID: strconv.FormatInt(e.ID, 10), Wert: w})
				}
			}
			if seite >= a.Seiten {
				break
			}
			if seite >= tmdbSeitenHoechstens {
				vollstaendig = false
				break
			}
		}
	}
	return out, vollstaendig, nil
}
