// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// alsLaufend legt eine „laufende" Binärdatei an und stellt eigenerPfad um.
func alsLaufend(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("braucht ein Shell-Skript als Programm")
	}
	self := filepath.Join(t.TempDir(), "bobcine")
	schreibe(t, self, "#!/bin/sh\necho alt\n")
	vorher := eigenerPfad
	eigenerPfad = self
	t.Cleanup(func() { eigenerPfad = vorher })
	return self
}

func schreibe(t *testing.T, pfad, inhalt string) {
	t.Helper()
	if err := os.WriteFile(pfad, []byte(inhalt), 0o755); err != nil {
		t.Fatal(err)
	}
}

func inhalt(t *testing.T, pfad string) string {
	t.Helper()
	b, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEinsetzenUndZurueck(t *testing.T) {
	self := alsLaufend(t)
	neu := filepath.Join(t.TempDir(), "bobcine-neu")
	schreibe(t, neu, "#!/bin/sh\n[ \"$1\" = -h ] || exit 1\n")
	alt, err := Einsetzen(neu)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inhalt(t, self), "-h") || !strings.Contains(inhalt(t, alt), "echo alt") {
		t.Fatalf("nach dem Einsetzen: %q, alt %q", inhalt(t, self), inhalt(t, alt))
	}
	if _, err := os.Stat(self + ".neu"); err == nil {
		t.Error("<name>.neu liegt noch da")
	}
	if err := zuruecktauschen(self); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inhalt(t, self), "echo alt") || !strings.Contains(inhalt(t, self+".fehlgeschlagen"), "-h") {
		t.Fatal("nach dem Zurücktauschen liegt nicht die alte Fassung da")
	}
	if err := zuruecktauschen(self); err == nil {
		t.Fatal("ohne .alt darf es kein zweites Zurück geben")
	}
	if !strings.Contains(inhalt(t, self), "echo alt") {
		t.Fatal("das gescheiterte zweite Zurück hat die Datei verändert")
	}
}

// Eine Fassung, die auf diesem Rechner nicht anläuft (falsche Bauart,
// fehlende Bibliothek), wird gar nicht erst eingesetzt.
func TestEinsetzenNurWasStartet(t *testing.T) {
	for name, was := range map[string]string{
		"kein Programm":    "\x7fELF kaputt",
		"endet mit Fehler": "#!/bin/sh\necho 'GLIBC_2.99 not found' >&2\nexit 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			self := alsLaufend(t)
			neu := filepath.Join(t.TempDir(), "bobcine-neu")
			schreibe(t, neu, was)
			_, err := Einsetzen(neu)
			if err == nil {
				t.Fatal("eingesetzt, obwohl es nicht startet")
			}
			if strings.HasPrefix(was, "#!") && !strings.Contains(err.Error(), "GLIBC_2.99") {
				t.Errorf("der Grund fehlt in der Meldung: %v", err)
			}
			if !strings.Contains(inhalt(t, self), "echo alt") {
				t.Fatal("die laufende Fassung wurde angefasst")
			}
			reste, _ := filepath.Glob(self + ".*")
			if len(reste) != 0 {
				t.Errorf("Reste: %v", reste)
			}
		})
	}
}

// Ein Download, bei dem nichts mehr kommt, endet nach ladeStille; einer,
// der langsam ist, aber läuft, wird fertig.
func TestLadenBrichtNurBeiStilleAb(t *testing.T) {
	vorher := ladeStille
	ladeStille = 300 * time.Millisecond
	defer func() { ladeStille = vorher }()
	ende := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		for range 8 {
			_, _ = w.Write([]byte("stück"))
			_ = rc.Flush()
			time.Sleep(100 * time.Millisecond)
		}
		if r.URL.Path == "/steht" {
			select {
			case <-ende:
			case <-r.Context().Done():
			}
		}
	}))
	defer srv.Close()
	defer close(ende)
	p := &Pruefer{Version: "1"}
	ziel := filepath.Join(t.TempDir(), "paket")
	if err := p.laden(context.Background(), asset{browserURL: srv.URL + "/langsam"}, ziel); err != nil {
		t.Fatalf("langsamer Download: %v", err)
	}
	beginn := time.Now()
	err := p.laden(context.Background(), asset{browserURL: srv.URL + "/steht"}, ziel)
	if !errors.Is(err, errLadenSteht) || time.Since(beginn) > 5*time.Second {
		t.Fatalf("stehender Download: %v nach %v", err, time.Since(beginn))
	}
	if _, err := os.Stat(ziel); err == nil {
		t.Error("die halbe Datei liegt noch da")
	}
	if p.ladeClient().Timeout != 0 {
		t.Error("eine feste Gesamtzeit bricht grosse Pakete an langsamen Anschlüssen ab")
	}
}

func TestKeineWeiterleitungAufHTTP(t *testing.T) {
	offen := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("die unverschlüsselte Adresse wurde abgefragt")
	}))
	defer offen.Close()
	sicher := httptest.NewTLSServer(http.RedirectHandler(offen.URL+"/x", http.StatusFound))
	defer sicher.Close()
	p := &Pruefer{Version: "1"}
	for _, c := range []*http.Client{p.client(), p.ladeClient()} {
		c.Transport = sicher.Client().Transport
		if _, err := p.anfrageMit(context.Background(), c, sicher.URL, "x"); err == nil {
			t.Error("Weiterleitung von https auf http befolgt")
		}
	}
}
