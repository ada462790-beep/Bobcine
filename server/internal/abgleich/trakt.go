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
	"strconv"
	"strings"
	"time"
)

// Trakt: Bewertungen eines Kontos bei Trakt über die offizielle API.
//
// Angemeldet wird mit dem Gerätecode-Ablauf von OAuth (device code): Die
// Person gibt auf trakt.tv/activate einen kurzen Code ein, Bobcine fragt
// derweil nach, ob es bestätigt ist. Das braucht keine Rückruf-Adresse —
// Bobcine muss dafür nicht aus dem Internet erreichbar sein.
//
// Trakt verlangt eine registrierte App (client_id und client_secret). Die
// legt der Besitzer des Servers selbst auf trakt.tv an und trägt sie in
// der Verwaltung oder als BOBCINE_TRAKT_CLIENT_ID und
// BOBCINE_TRAKT_CLIENT_SECRET ein.
type Trakt struct {
	ClientID string
	Geheim   string
	Basis    string // https://api.trakt.tv
	HTTP     *http.Client
	// Fassung: für die Kennung im User-Agent (Trakt verlangt einen).
	Fassung string
}

// TraktBasis: Vorgabe, überschreibbar mit BOBCINE_TRAKT_URL.
const TraktBasis = "https://api.trakt.tv"

// traktRueckruf: die Adresse für Apps ohne Rückruf (so verlangt es Trakt
// beim Erneuern des Tokens).
const traktRueckruf = "urn:ietf:wg:oauth:2.0:oob"

// NeuTrakt: mit Vorgabe für eine leere Adresse.
func NeuTrakt(clientID, geheim, basis, fassung string) *Trakt {
	if basis == "" {
		basis = TraktBasis
	}
	return &Trakt{ClientID: clientID, Geheim: geheim, Basis: strings.TrimRight(basis, "/"),
		HTTP: &http.Client{Timeout: 20 * time.Second}, Fassung: fassung}
}

// traktFehler: eine Antwort ausserhalb von 2xx.
type traktFehler struct{ HTTP int }

func (f *traktFehler) Error() string { return fmt.Sprintf("Trakt antwortete mit %d", f.HTTP) }

func (t *Trakt) anfrage(ctx context.Context, methode, pfad, token string, rumpf, aus any) error {
	if t.ClientID == "" {
		return fmt.Errorf("für Trakt fehlt die App-Kennung (client_id)")
	}
	var body io.Reader
	if rumpf != nil {
		b, err := json.Marshal(rumpf)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, t.Basis+pfad, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("trakt-api-version", "2")
	req.Header.Set("trakt-api-key", t.ClientID)
	ua := "Bobcine"
	if t.Fassung != "" {
		ua += "/" + t.Fassung
	}
	req.Header.Set("User-Agent", ua)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("Trakt nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	roh, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &traktFehler{HTTP: resp.StatusCode}
	}
	if aus == nil || len(bytes.TrimSpace(roh)) == 0 {
		return nil
	}
	return json.Unmarshal(roh, aus)
}

func traktToken(err error) error {
	if f, ok := err.(*traktFehler); ok && (f.HTTP == http.StatusUnauthorized || f.HTTP == http.StatusForbidden) {
		return ErrAbgemeldet
	}
	return err
}

// Geraetecode: der erste Schritt der Anmeldung.
type Geraetecode struct {
	Geheim  string // device_code — bleibt im Server
	Code    string // user_code — gibt die Person ein
	Adresse string // verification_url
	Ablauf  time.Time
	Abstand time.Duration // so oft nachfragen
}

// GeraetecodeHolen beginnt die Anmeldung.
func (t *Trakt) GeraetecodeHolen(ctx context.Context) (*Geraetecode, error) {
	var a struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
		URL        string `json:"verification_url"`
		ExpiresIn  int    `json:"expires_in"`
		Interval   int    `json:"interval"`
	}
	if err := t.anfrage(ctx, http.MethodPost, "/oauth/device/code", "",
		map[string]string{"client_id": t.ClientID}, &a); err != nil {
		return nil, err
	}
	if a.DeviceCode == "" || a.UserCode == "" {
		return nil, fmt.Errorf("Trakt gab keinen Code")
	}
	if a.URL == "" {
		a.URL = "https://trakt.tv/activate"
	}
	return &Geraetecode{Geheim: a.DeviceCode, Code: a.UserCode, Adresse: a.URL,
		Ablauf:  time.Now().Add(time.Duration(max(a.ExpiresIn, 60)) * time.Second),
		Abstand: time.Duration(min(max(a.Interval, 1), 30)) * time.Second}, nil
}

// TraktToken: Zugang und Erneuerung.
type TraktToken struct {
	Zugang   string
	Erneuern string
	Ablauf   time.Time
}

type traktTokenRoh struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	CreatedAt    int64  `json:"created_at"`
}

func (r traktTokenRoh) token() *TraktToken {
	start := time.Now()
	if r.CreatedAt > 0 {
		start = time.Unix(r.CreatedAt, 0)
	}
	ablauf := time.Time{}
	if r.ExpiresIn > 0 {
		ablauf = start.Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	return &TraktToken{Zugang: r.AccessToken, Erneuern: r.RefreshToken, Ablauf: ablauf}
}

// TokenAbfragen: ob die Person den Code bestätigt hat. Noch nicht:
// ErrNochNicht (oder ErrLangsamer); abgelehnt: ErrAbgelehnt; abgelaufen
// oder schon benutzt: ErrAbgelaufen.
func (t *Trakt) TokenAbfragen(ctx context.Context, geheim string) (*TraktToken, error) {
	var a traktTokenRoh
	err := t.anfrage(ctx, http.MethodPost, "/oauth/device/token", "",
		map[string]string{"code": geheim, "client_id": t.ClientID, "client_secret": t.Geheim}, &a)
	if f, ok := err.(*traktFehler); ok {
		switch f.HTTP {
		case http.StatusBadRequest:
			return nil, ErrNochNicht
		case http.StatusTooManyRequests:
			return nil, ErrLangsamer
		case 418:
			return nil, ErrAbgelehnt
		case http.StatusNotFound, http.StatusConflict, http.StatusGone:
			return nil, ErrAbgelaufen
		}
	}
	if err != nil {
		return nil, err
	}
	if a.AccessToken == "" {
		return nil, ErrNochNicht
	}
	return a.token(), nil
}

// Erneuern: ein neues Token mit dem Erneuerungs-Token.
func (t *Trakt) Erneuern(ctx context.Context, erneuern string) (*TraktToken, error) {
	var a traktTokenRoh
	err := t.anfrage(ctx, http.MethodPost, "/oauth/token", "", map[string]string{
		"refresh_token": erneuern, "client_id": t.ClientID, "client_secret": t.Geheim,
		"redirect_uri": traktRueckruf, "grant_type": "refresh_token"}, &a)
	if f, ok := err.(*traktFehler); ok && (f.HTTP == http.StatusBadRequest || f.HTTP == http.StatusUnauthorized) {
		return nil, ErrAbgemeldet
	}
	if err != nil {
		return nil, err
	}
	if a.AccessToken == "" {
		return nil, ErrAbgemeldet
	}
	return a.token(), nil
}

// Widerrufen meldet das Token bei Trakt ab.
func (t *Trakt) Widerrufen(ctx context.Context, token string) error {
	err := t.anfrage(ctx, http.MethodPost, "/oauth/revoke", "", map[string]string{
		"token": token, "client_id": t.ClientID, "client_secret": t.Geheim}, nil)
	if traktToken(err) == ErrAbgemeldet {
		return nil // schon weg
	}
	return err
}

// traktTitel: ein Titel bei Trakt.
type traktTitel struct {
	IDs struct {
		TMDb int64  `json:"tmdb,omitempty"`
		IMDb string `json:"imdb,omitempty"`
	} `json:"ids"`
}

// Bewertungen: alle Bewertungen des Kontos an Filmen und Serien.
func (t *Trakt) Bewertungen(ctx context.Context, token string) ([]Eintrag, error) {
	var out []Eintrag
	for _, art := range []string{"movie", "series"} {
		pfad := "/sync/ratings/movies"
		if art == "series" {
			pfad = "/sync/ratings/shows"
		}
		var a []struct {
			RatedAt string     `json:"rated_at"`
			Rating  int        `json:"rating"`
			Movie   traktTitel `json:"movie"`
			Show    traktTitel `json:"show"`
		}
		if err := t.anfrage(ctx, http.MethodGet, pfad, token, nil, &a); err != nil {
			return nil, traktToken(err)
		}
		for _, e := range a {
			titel := e.Movie
			if art == "series" {
				titel = e.Show
			}
			if e.Rating < 1 || e.Rating > 10 {
				continue
			}
			x := Eintrag{Art: art, IMDbID: titel.IDs.IMDb, Wert: e.Rating}
			if titel.IDs.TMDb > 0 {
				x.TMDbID = strconv.FormatInt(titel.IDs.TMDb, 10)
			}
			if x.TMDbID == "" && x.IMDbID == "" {
				continue
			}
			if z, err := time.Parse(time.RFC3339Nano, e.RatedAt); err == nil {
				x.Zeit = z
			}
			out = append(out, x)
		}
	}
	return out, nil
}

type traktSendeTitel struct {
	Rating  int    `json:"rating,omitempty"`
	RatedAt string `json:"rated_at,omitempty"`
	IDs     struct {
		TMDb int64  `json:"tmdb,omitempty"`
		IMDb string `json:"imdb,omitempty"`
	} `json:"ids"`
}

func traktListe(eintraege []Eintrag, mitWert bool) map[string][]traktSendeTitel {
	out := map[string][]traktSendeTitel{}
	for _, e := range eintraege {
		var x traktSendeTitel
		if n, err := strconv.ParseInt(e.TMDbID, 10, 64); err == nil && n > 0 {
			x.IDs.TMDb = n
		}
		x.IDs.IMDb = e.IMDbID
		if x.IDs.TMDb == 0 && x.IDs.IMDb == "" {
			continue
		}
		if mitWert {
			x.Rating = min(max(e.Wert, 1), 10)
			if !e.Zeit.IsZero() {
				x.RatedAt = e.Zeit.UTC().Format(time.RFC3339)
			}
		}
		schluessel := "movies"
		if e.Art == "series" {
			schluessel = "shows"
		}
		out[schluessel] = append(out[schluessel], x)
	}
	return out
}

// Senden: Bewertungen setzen (Wert 1..10).
func (t *Trakt) Senden(ctx context.Context, token string, eintraege []Eintrag) error {
	liste := traktListe(eintraege, true)
	if len(liste) == 0 {
		return nil
	}
	return traktToken(t.anfrage(ctx, http.MethodPost, "/sync/ratings", token, liste, nil))
}

// Entfernen: Bewertungen löschen.
func (t *Trakt) Entfernen(ctx context.Context, token string, eintraege []Eintrag) error {
	liste := traktListe(eintraege, false)
	if len(liste) == 0 {
		return nil
	}
	return traktToken(t.anfrage(ctx, http.MethodPost, "/sync/ratings/remove", token, liste, nil))
}

// Benutzer: der Name des Kontos (für die Anzeige „verbunden als …").
func (t *Trakt) Benutzer(ctx context.Context, token string) (string, error) {
	var a struct {
		User struct {
			Name string `json:"username"`
			IDs  struct {
				Slug string `json:"slug"`
			} `json:"ids"`
		} `json:"user"`
	}
	if err := t.anfrage(ctx, http.MethodGet, "/users/settings", token, nil, &a); err != nil {
		return "", traktToken(err)
	}
	if a.User.IDs.Slug != "" {
		return a.User.IDs.Slug, nil
	}
	return a.User.Name, nil
}
