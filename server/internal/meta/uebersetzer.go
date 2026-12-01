// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package meta

// Maschinelle Übersetzung von Beschreibungen — freiwillig, Vorgabe aus.
//
// Gibt es in keiner Quelle eine Beschreibung in der eingestellten
// Sprache, kann Bobcine sie übersetzen lassen: über DeepL (mit dem eigenen
// API-Schlüssel des Besitzers) oder über eine eigene LibreTranslate-
// Adresse. Hinaus geht nur der Beschreibungstext und die Zielsprache —
// kein Titel, kein Dateiname, nichts über Profile oder wer was schaut.
// Das Ergebnis bleibt gespeichert (store/texte_sprache.go) und trägt in
// der Detailansicht den Hinweis „maschinell übersetzt".

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bobcine/internal/store"
)

// Einstellungen in der Verwaltung › Datenquellen.
const (
	EinstellungUebersetzen     = "meta.uebersetzen" // "" (aus) | deepl | libretranslate
	EinstellungDeepLSchluessel = "meta.deepl_key"
	EinstellungLibreAdresse    = "meta.libretranslate_url"
	EinstellungLibreSchluessel = "meta.libretranslate_key"
)

// Uebersetzer übersetzt einen Text in eine Sprache („de-CH").
type Uebersetzer interface {
	Name() string
	Uebersetzen(ctx context.Context, text, ziel string) (string, error)
}

// maxUebersetzText: längere Beschreibungen gibt es kaum; mehr schickt
// Bobcine nicht hinaus.
const maxUebersetzText = 5000

// UebersetzerAus baut den eingestellten Dienst — nil, wenn aus oder
// unvollständig eingerichtet.
func UebersetzerAus(ctx context.Context, st *store.Store) Uebersetzer {
	hc := &http.Client{Timeout: 20 * time.Second}
	switch st.Setting(ctx, EinstellungUebersetzen, "") {
	case "deepl":
		if k := strings.TrimSpace(st.Setting(ctx, EinstellungDeepLSchluessel, "")); k != "" {
			return NewDeepL(k, hc)
		}
	case "libretranslate":
		if a := strings.TrimSpace(st.Setting(ctx, EinstellungLibreAdresse, "")); LibreAdresseGueltig(a) {
			return &LibreTranslate{Adresse: strings.TrimRight(a, "/"),
				Schluessel: strings.TrimSpace(st.Setting(ctx, EinstellungLibreSchluessel, "")), http: hc}
		}
	}
	return nil
}

// LibreAdresseGueltig: eine http(s)-Adresse ohne Anmeldedaten darin.
func LibreAdresseGueltig(a string) bool {
	u, err := url.Parse(strings.TrimSpace(a))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

// ---------------------------------------------------------------- DeepL

// DeepL: die API von DeepL. Freie Schlüssel enden auf „:fx" und gehen an
// api-free.deepl.com.
type DeepL struct {
	Schluessel string
	BaseURL    string
	http       *http.Client
}

func NewDeepL(schluessel string, hc *http.Client) *DeepL {
	base := "https://api.deepl.com"
	if strings.HasSuffix(schluessel, ":fx") {
		base = "https://api-free.deepl.com"
	}
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	return &DeepL{Schluessel: schluessel, BaseURL: base, http: hc}
}

func (d *DeepL) Name() string { return "deepl" }

// deeplZiel: die Zielsprache, wie DeepL sie schreibt. Schweizerdeutsch
// kennt DeepL nicht — „DE", das ß ersetzt danach eszettWeg.
func deeplZiel(ziel string) string {
	sp, reg := sprachTeile(ziel)
	switch sp {
	case "en":
		if reg == "GB" || reg == "IE" || reg == "AU" || reg == "NZ" {
			return "EN-GB"
		}
		return "EN-US"
	case "pt":
		if reg == "BR" {
			return "PT-BR"
		}
		return "PT-PT"
	}
	return strings.ToUpper(sp)
}

func (d *DeepL) Uebersetzen(ctx context.Context, text, ziel string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxUebersetzText {
		return "", errors.New("kein passender text")
	}
	body, _ := json.Marshal(map[string]any{"text": []string{text}, "target_lang": deeplZiel(ziel)})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.BaseURL+"/v2/translate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "DeepL-Auth-Key "+d.Schluessel)
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		Translations []struct {
			Text string `json:"text"`
		} `json:"translations"`
	}
	if err := antwortLesen(d.http, req, "DeepL", &out); err != nil {
		return "", err
	}
	if len(out.Translations) == 0 || strings.TrimSpace(out.Translations[0].Text) == "" {
		return "", errors.New("DeepL: leere Antwort")
	}
	return eszettWeg(strings.TrimSpace(out.Translations[0].Text), ziel), nil
}

// ---------------------------------------------------------------- LibreTranslate

// LibreTranslate: ein eigener (oder selbst gewählter) LibreTranslate-Server.
type LibreTranslate struct {
	Adresse    string
	Schluessel string
	http       *http.Client
}

func (l *LibreTranslate) Name() string { return "libretranslate" }

func (l *LibreTranslate) Uebersetzen(ctx context.Context, text, ziel string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxUebersetzText {
		return "", errors.New("kein passender text")
	}
	sp, _ := sprachTeile(ziel)
	in := map[string]string{"q": text, "source": "auto", "target": sp, "format": "text"}
	if l.Schluessel != "" {
		in["api_key"] = l.Schluessel
	}
	body, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.Adresse+"/translate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		Text string `json:"translatedText"`
	}
	if err := antwortLesen(l.http, req, "LibreTranslate", &out); err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Text) == "" {
		return "", errors.New("LibreTranslate: leere Antwort")
	}
	return eszettWeg(strings.TrimSpace(out.Text), ziel), nil
}

func antwortLesen(hc *http.Client, req *http.Request, name string, out any) error {
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("%s nicht erreichbar: %w", name, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%s nimmt den Schlüssel nicht an", name)
	case resp.StatusCode == 456:
		return fmt.Errorf("%s: das Kontingent ist aufgebraucht", name)
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("%s bremst gerade", name)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%s antwortete mit %s", name, resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

// eszettWeg: In der Schweiz steht kein ß.
func eszettWeg(text, ziel string) string {
	if sp, reg := sprachTeile(ziel); sp == "de" && reg == "CH" {
		return strings.ReplaceAll(text, "ß", "ss")
	}
	return text
}
