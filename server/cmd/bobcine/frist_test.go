// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Wer Inhalt ankündigt und dann schweigt, wird getrennt — auch ein
// Handler, der den Inhalt gar nicht liest, hält die Verbindung nicht fest.
func TestStummerInhaltHaeltVerbindungNicht(t *testing.T) {
	for _, liest := range []bool{true, false} {
		t.Run(fmt.Sprintf("liest=%v", liest), func(t *testing.T) {
			srv := httptest.NewServer(koerperMit(300*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if liest {
					_, _ = io.ReadAll(r.Body)
				}
				w.WriteHeader(http.StatusUnauthorized)
			})))
			defer srv.Close()
			c, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			fmt.Fprintf(c, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 1000\r\n\r\n{")
			_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.Copy(io.Discard, c); err != nil {
				t.Fatalf("nach 5 s noch offen: %v", err)
			}
		})
	}
}

// Ist der Inhalt da, darf die Antwort länger dauern als die Frist, und die
// Verbindung bleibt danach brauchbar.
func TestFristEndetMitDemInhalt(t *testing.T) {
	srv := httptest.NewServer(koerperMit(200*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil || string(b) != "hallo" {
			t.Errorf("Inhalt %q, %v", b, err)
		}
		select {
		case <-r.Context().Done():
			t.Error("die Anfrage wurde mitten in der Antwort abgebrochen")
		case <-time.After(600 * time.Millisecond):
		}
		_, _ = io.WriteString(w, "fertig")
	})))
	defer srv.Close()
	c, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	for range 2 {
		fmt.Fprintf(c, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 5\r\n\r\nhallo")
		resp, err := http.ReadResponse(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		if string(b) != "fertig" {
			t.Fatalf("Antwort %q", b)
		}
	}
}

// Beim Beenden läuft noch eine Wiedergabe: Alle Eingänge zusammen bekommen
// die Frist einmal, nicht jeder für sich, und es ist kein Fehler.
func TestAuslaufenTrenntNachEinerFrist(t *testing.T) {
	endlos := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 4096))
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
	var server []*http.Server
	for range 2 {
		l, err := hoeren("127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		s := &http.Server{Handler: endlos}
		server = append(server, s)
		go func() { _ = s.Serve(l) }()
		resp, err := http.Get("http://" + l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
	}
	beginn := time.Now()
	auslaufen(500*time.Millisecond, slog.New(slog.DiscardHandler), server[0], nil, server[1])
	if d := time.Since(beginn); d < 400*time.Millisecond || d > 900*time.Millisecond {
		t.Fatalf("dauerte %v, erwartet rund 500 ms", d)
	}
}
