// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Wer einen Rumpf ankündigt und nicht schickt, wird nach der Frist
// getrennt — auf jedem Weg, der ohne Anmeldung offen ist, und beim Import.
func TestRumpfFrist(t *testing.T) {
	h := newHarness(t)
	altF, altS := rumpfFrist, rumpfStille
	rumpfFrist, rumpfStille = 300*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { rumpfFrist, rumpfStille = altF, altS })
	adresse := strings.TrimPrefix(h.srv.URL, "http://")
	wege := []string{"POST /api/v1/me/abgleich/imdb", "POST /api/v1/me/avatar"}
	for _, w := range wegeOhneAnmeldung {
		if strings.HasPrefix(w, "POST ") {
			wege = append(wege, w)
		}
	}
	for _, weg := range wege {
		methode, pfad, _ := strings.Cut(weg, " ")
		c, err := net.Dial("tcp", adresse)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{", methode, pfad, adresse, h.tok)
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.Copy(io.Discard, c); err != nil {
			t.Errorf("%s: Verbindung bleibt offen: %v", weg, err)
		}
		c.Close()
	}
}

// Eine lange Antwort nach einem schnellen Rumpf bricht nicht mit der Frist
// ab, und die Verbindung bleibt für die nächste Anfrage brauchbar.
func TestRumpfFristEndetMitDemRumpf(t *testing.T) {
	h := newHarness(t)
	altF := rumpfFrist
	rumpfFrist = 200 * time.Millisecond
	t.Cleanup(func() { rumpfFrist = altF })
	abgebrochen := make(chan bool, 1)
	srv := &http.Server{Handler: h.api.withCommonHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		select {
		case <-r.Context().Done():
			abgebrochen <- true
		case <-time.After(500 * time.Millisecond):
			abgebrochen <- false
		}
		_, _ = w.Write([]byte("fertig"))
	}))}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	defer srv.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	leser := bufio.NewReader(c)
	for range 2 {
		fmt.Fprintf(c, "POST /x HTTP/1.1\r\nHost: x\r\nContent-Length: 2\r\n\r\n{}")
		resp, err := http.ReadResponse(leser, nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		if <-abgebrochen || string(raw) != "fertig" {
			t.Fatalf("die Frist hat die Antwort abgebrochen: %q", raw)
		}
	}
}
