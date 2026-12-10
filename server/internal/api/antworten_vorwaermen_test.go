// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/scan"
	"bobcine/internal/store"
)

// Nach einer eigenen Änderung (Haken, Stand beim Schauen) gilt die gemerkte
// Startseite nicht mehr. Statt sie am nächsten Morgen auf kalten Platten
// neu zu rechnen, rechnet Bobcine sie gleich im Voraus — die nächste
// Anfrage kommt aus dem Speicher, mit dem neuen Stand.
func TestAntwortenImVorausNachAenderung(t *testing.T) {
	h := newHarness(t)
	a, _ := h.film("Erster", 1)
	if got, _ := h.startseitenTitel(); strings.Join(got, ",") != "Erster" {
		t.Fatalf("Startseite: %v", got)
	}
	if v := h.api.vorlagenListe(); len(v) != 1 || v[0].Pfad != "/api/v1/home" {
		t.Fatalf("Vorlagen: %+v", v)
	}
	// Selbst geändert (rückt StandHart weiter): die gemerkte gilt nicht mehr.
	if err := h.st.SaveProgress(t.Context(), h.ownerID(), a, 600000, 5400000); err != nil {
		t.Fatal(err)
	}
	s0 := store.Stand()
	if n := h.api.antwortenVorwaermen(t.Context()); n != 1 {
		t.Fatalf("%d Antworten im Voraus gerechnet, erwartet 1", n)
	}
	if store.Stand() != s0 {
		t.Fatal("Vorausrechnen hat geschrieben")
	}
	resp, raw := h.do("GET", "/api/v1/home", "", h.tok)
	if !strings.HasPrefix(resp.Header.Get("Server-Timing"), "db;dur=0.0,") {
		t.Fatalf("nicht aus dem Speicher: %s", resp.Header.Get("Server-Timing"))
	}
	if !strings.Contains(string(raw), `"resume"`) {
		t.Fatal("die vorausgerechnete Startseite kennt den neuen Stand nicht (Weiterschauen fehlt)")
	}
	// Ein zweiter Durchgang ohne Änderung rechnet nichts.
	if n := h.api.antwortenVorwaermen(t.Context()); n != 0 {
		t.Fatalf("ohne Änderung %d Antworten neu gerechnet", n)
	}
}

// Nach einem Neustart (Update, NAS neu gestartet) ist der Speicher leer.
// Die Vorlagen stehen im Datenordner: Kurz nach dem Start rechnet Bobcine
// die Startseite für jedes bekannte Gerät, ohne dass es sich melden muss —
// und ohne „zuletzt gesehen" zu verändern.
func TestAntwortenImVorausNachNeustart(t *testing.T) {
	h := newHarness(t)
	h.film("Erster", 1)
	h.startseitenTitel()
	h.do("GET", "/api/v1/collections", "", h.tok)
	// Die Vorlagen landen nebenbei in der Datei.
	pfad := filepath.Join(h.daten, vorlagenDateiName)
	bis := time.Now().Add(3 * time.Second)
	for {
		roh, _ := os.ReadFile(pfad)
		if strings.Contains(string(roh), "/api/v1/collections") {
			break
		}
		if time.Now().After(bis) {
			t.Fatalf("Vorlagen nicht gespeichert: %s", roh)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if info, _ := os.Stat(pfad); info.Mode().Perm() != 0o600 {
		t.Errorf("Vorlagen lesbar für alle: %v", info.Mode())
	}
	var gesehenVorher int64
	_ = h.st.DB().QueryRow(`SELECT max(last_seen_at) FROM token`).Scan(&gesehenVorher)
	_, _ = h.st.DB().Exec(`UPDATE token SET last_seen_at = 0`)

	// „Neustart": ein neuer Server über derselben Datenbank und demselben
	// Datenordner.
	mt, _ := meta.NewResolver(h.st, t.TempDir(), meta.Config{})
	neu := New(h.st, scan.New(h.st, nil), nil, nil, nil, mt, h.daten, slog.New(slog.NewTextHandler(io.Discard, nil)), "test")
	srv := httptest.NewServer(neu.Handler())
	defer srv.Close()
	if n := neu.antwortenVorwaermen(t.Context()); n != 2 {
		t.Fatalf("%d Antworten nach dem Neustart vorausgerechnet, erwartet 2", n)
	}
	var gesehen int64
	_ = h.st.DB().QueryRow(`SELECT max(last_seen_at) FROM token`).Scan(&gesehen)
	if gesehen != 0 {
		t.Fatal("Vorausrechnen hat „zuletzt gesehen\" gesetzt")
	}
	h.srv = srv
	h.api = neu
	resp, _ := h.do("GET", "/api/v1/home", "", h.tok)
	if !strings.HasPrefix(resp.Header.Get("Server-Timing"), "db;dur=0.0,") {
		t.Fatalf("erste Anfrage nach dem Neustart nicht aus dem Speicher: %s", resp.Header.Get("Server-Timing"))
	}
	// Abgemeldetes Gerät: Die Vorlage fällt weg.
	_, _ = h.st.DB().Exec(`DELETE FROM token`)
	neu.antwortenVorwaermen(t.Context())
	if v := neu.vorlagenListe(); len(v) != 0 {
		t.Fatalf("Vorlagen eines abgemeldeten Geräts bleiben: %+v", v)
	}
}

// Der Wächter rechnet nach einer Änderung, sobald Ruhe ist — nicht in
// festen Abständen.
func TestAntwortenWaechterNachRuhe(t *testing.T) {
	altRuhe, altStart := antwortRuhe, antwortStartPause
	antwortRuhe, antwortStartPause = 50*time.Millisecond, 0
	t.Cleanup(func() { antwortRuhe, antwortStartPause = altRuhe, altStart })
	h := newHarness(t)
	a, _ := h.film("Erster", 1)
	h.startseitenTitel()
	ctx, stop := context.WithCancel(t.Context())
	fertig := make(chan struct{})
	defer func() { stop(); <-fertig }()
	go func() { defer close(fertig); h.api.AntwortenWaechter(ctx) }()
	time.Sleep(30 * time.Millisecond)
	if err := h.st.SaveProgress(t.Context(), h.ownerID(), a, 600000, 5400000); err != nil {
		t.Fatal(err)
	}
	k := ""
	h.api.antworten.mu.Lock()
	for kk := range h.api.antworten.m {
		if strings.Contains(kk, "/api/v1/home?") {
			k = kk
		}
	}
	h.api.antworten.mu.Unlock()
	bis := time.Now().Add(5 * time.Second)
	for time.Now().Before(bis) {
		if e := h.api.antworten.ansehen(k); e != nil && e.stand == store.Stand() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("der Wächter hat die Startseite nach der Änderung nicht vorausgerechnet")
}

// Eine gemerkte Antwort verfällt nicht nach Zeit: Ist nichts geschehen,
// kommt sie auch nach Stunden aus dem Speicher, ohne Neurechnen daneben
// (das am Morgen auf kalten Platten liefe) — solange es derselbe
// Kalendertag ist (vonHeute).
func TestAntwortVerfaelltNichtNachZeit(t *testing.T) {
	h := newHarness(t)
	h.film("Erster", 1)
	h.startseitenTitel()
	// Bis zu zwölf Stunden zurück, aber nicht vor Mitternacht.
	jetzt := time.Now()
	gesetzt := jetzt.Add(-12 * time.Hour)
	if heute := time.Date(jetzt.Year(), jetzt.Month(), jetzt.Day(), 0, 0, 1, 0, time.Local); gesetzt.Before(heute) {
		gesetzt = heute
	}
	h.api.antworten.mu.Lock()
	for _, e := range h.api.antworten.m {
		e.zeit = gesetzt
	}
	h.api.antworten.mu.Unlock()
	if _, ausSpeicher := h.startseitenTitel(); !ausSpeicher {
		t.Fatal("alte, gültige Antwort nicht aus dem Speicher")
	}
	time.Sleep(100 * time.Millisecond)
	h.api.antworten.mu.Lock()
	defer h.api.antworten.mu.Unlock()
	for _, e := range h.api.antworten.m {
		if e.zeit.After(gesetzt) {
			t.Fatal("gültige Antwort wurde nach Zeit neu gerechnet")
		}
	}
}
