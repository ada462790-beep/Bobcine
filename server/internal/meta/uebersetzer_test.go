// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package meta

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// DeepL bekommt nur den Text und die Zielsprache; für de-CH fällt das ß.
func TestDeepLAttrappe(t *testing.T) {
	var gesehen map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/translate" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		auth = r.Header.Get("Authorization")
		roh, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(roh, &gesehen)
		_, _ = w.Write([]byte(`{"translations":[{"detected_source_language":"EN","text":"Eine große Reise."}]}`))
	}))
	t.Cleanup(srv.Close)
	d := NewDeepL("geheim:fx", srv.Client())
	if d.BaseURL != "https://api-free.deepl.com" {
		t.Errorf("freier Schlüssel: %s", d.BaseURL)
	}
	d.BaseURL = srv.URL
	got, err := d.Uebersetzen(context.Background(), "A great journey.", "de-CH")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Eine grosse Reise." {
		t.Errorf("%q", got)
	}
	if auth != "DeepL-Auth-Key geheim:fx" {
		t.Errorf("Kopfzeile %q", auth)
	}
	if len(gesehen) != 2 || gesehen["target_lang"] != "DE" {
		t.Errorf("an DeepL ging: %v", gesehen)
	}
	if deeplZiel("en-GB") != "EN-GB" || deeplZiel("en-US") != "EN-US" || deeplZiel("fr-FR") != "FR" {
		t.Error("Zielsprachen")
	}
}

func TestLibreTranslateAttrappe(t *testing.T) {
	var gesehen map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		roh, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(roh, &gesehen)
		_, _ = w.Write([]byte(`{"translatedText":"Eine Reise."}`))
	}))
	t.Cleanup(srv.Close)
	st := testStore(t)
	ctx := context.Background()
	if UebersetzerAus(ctx, st) != nil {
		t.Fatal("ohne Einstellung muss die Übersetzung aus sein")
	}
	_ = st.SetSetting(ctx, EinstellungUebersetzen, "libretranslate")
	_ = st.SetSetting(ctx, EinstellungLibreAdresse, "ftp://falsch")
	if UebersetzerAus(ctx, st) != nil {
		t.Fatal("ungültige Adresse angenommen")
	}
	_ = st.SetSetting(ctx, EinstellungLibreAdresse, srv.URL+"/")
	ue := UebersetzerAus(ctx, st)
	if ue == nil || ue.Name() != "libretranslate" {
		t.Fatal("LibreTranslate nicht eingerichtet")
	}
	got, err := ue.Uebersetzen(ctx, "A journey.", "de-DE")
	if err != nil || got != "Eine Reise." {
		t.Fatalf("%q %v", got, err)
	}
	if gesehen["target"] != "de" || gesehen["q"] != "A journey." || gesehen["api_key"] != "" {
		t.Errorf("an LibreTranslate ging: %v", gesehen)
	}
	_ = st.SetSetting(ctx, EinstellungUebersetzen, "deepl")
	if UebersetzerAus(ctx, st) != nil {
		t.Error("DeepL ohne Schlüssel")
	}
}
