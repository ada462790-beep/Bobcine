// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Selbsttest: ein Server mit selbst ausgestelltem Zertifikat (vertrauen.go),
// im echten WebView2 und mit dem echten libmpv. Der bewiesene lädt ohne
// Warnung und spielt über die Durchreiche; einer mit einem anderen Zertifikat
// lädt nie, und statt der Warnseite von Chromium („trotzdem fortfahren")
// erscheint die Auswahl.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1" // nur für den Handschlag des WebSockets (RFC 6455)
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

const zertToken = "selbsttest-zertifikat"

// zertServer: Bobcine mit eigenem Zertifikat auf 127.0.0.1.
func (t *selbsttest) zertServer(kennung string, filme, seiten *atomic.Int64) (ursprung, abdruck string, zu func(), err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", nil, err
	}
	v := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"localhost"}}
	der, err := x509.CreateCertificate(rand.Reader, v, v, &key.PublicKey, key)
	if err != nil {
		return "", "", nil, err
	}
	abdruck = abdruckVon(der)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", nil, err
	}
	srv := &http.Server{ErrorLog: log.New(io.Discard, "", 0),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/api/v1/hello":
				fmt.Fprint(w, `{"server":"Lumen","produkt":"Bobcine","version":"0.0.0","setUp":true,"unterwegs":true,"kennung":"`+kennung+`"}`)
			case r.URL.Path == "/api/v1/hello/beweis":
				var f struct {
					Nonce, Geraet, Adresse string
					V                      int
				}
				_ = json.NewDecoder(r.Body).Decode(&f)
				fmt.Fprintf(w, `{"beweis":%q}`, beweisRechnen2(beweisSchluesselAus(zertToken), f.Nonce, kennung, f.Adresse, abdruck))
			case strings.HasPrefix(r.URL.Path, "/api/v1/stream/") && r.Header.Get("Authorization") == "Bearer "+zertToken:
				if strings.Contains(r.UserAgent(), "mpv") {
					filme.Add(1)
				}
				http.ServeFile(w, r, t.film)
			case r.URL.Path == "/":
				seiten.Add(1)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprint(w, `<!doctype html><title>ZERT</title><body style="background:#050507;color:#fff;font:20px system-ui"><p>Eigenes Zertifikat</p>
<script>fetch('/nach').then(r => r.text()).then(x => { document.title = 'ZERT_' + x;
  // „Gemeinsam schauen" läuft über einen WebSocket zum selben Server.
  const ws = new WebSocket('wss://' + location.host + '/ws');
  ws.onmessage = e => { document.title = 'ZERT_' + x + '_' + e.data; };
  ws.onerror = () => { document.title = 'ZERT_' + x + '_WSFEHLER'; };
});</script>`)
			case r.URL.Path == "/ws":
				zertWebSocket(w, r)
			case r.URL.Path == "/nach":
				fmt.Fprint(w, "OK")
			default:
				http.NotFound(w, r)
			}
		})}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return "https://" + ln.Addr().String(), abdruck, func() { _ = srv.Close() }, nil
}

// zertWebSocket nimmt einen WebSocket an und schickt „WS".
func zertWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	h := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n\x81\x02WS",
		base64.StdEncoding.EncodeToString(h[:]))
	_ = rw.Flush()
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	_, _ = rw.ReadByte() // offen lassen, bis die Seite geht
}

func (t *selbsttest) eigenesZertifikat() {
	var filme, seiten, fremdeSeiten atomic.Int64
	gut, _, zu, err := t.zertServer("k-zert-gut", &filme, &seiten)
	if err != nil {
		t.notiz(false, "Server mit eigenem Zertifikat: %v", err)
		return
	}
	defer zu()
	fremd, _, zu2, err := t.zertServer("k-zert-fremd", &filme, &fremdeSeiten)
	if err != nil {
		t.notiz(false, "Server mit fremdem Zertifikat: %v", err)
		return
	}
	defer zu2()
	_, vorher := t.f.app.liste.Kopie()

	s, _ := t.f.app.liste.Merken(Server{Adresse: "http://127.0.0.1:9", Name: "Eigenes Zertifikat", Kennung: "k-zert-gut", WegeAussen: gut})
	t.f.app.BeweisMerken("http://127.0.0.1:9/", zertToken)
	ctx, ab := context.WithTimeout(context.Background(), 15*time.Second)
	defer ab()
	ziel := t.f.app.zielFuer(ctx, s)
	if t.notiz(ziel == gut+"/", "Beweis mit eigenem Zertifikat (Ziel %s)", ziel) {
		t.ui(func() { t.f.Navigieren(ziel) })
		t.notiz(t.warteGeladen(gut), "WebView2 lädt den Server mit dem bewiesenen Zertifikat")
		time.Sleep(700 * time.Millisecond)
		titel := t.titel()
		for i := 0; i < 20 && !strings.HasPrefix(titel, "ZERT_OK_"); i++ {
			time.Sleep(250 * time.Millisecond)
			titel = t.titel()
		}
		t.notiz(strings.HasPrefix(titel, "ZERT_OK"), "auch die Anfragen der Seite gehen durch (Titel %q)", titel)
		t.notiz(titel == "ZERT_OK_WS", "und der WebSocket für „Gemeinsam schauen“ (Titel %q)", titel)
		t.bildWarte("9-eigenes-zertifikat.png")
		if t.film != "" && mpvDa() {
			var err error
			t.ui(func() {
				err = t.f.PlayerAbspielen(gut, PlayerAuftrag{Pfad: "/api/v1/stream/zertfilm", Token: zertToken, FileID: "zertfilm",
					Ton: -1, Untertitel: -1, Lautstaerke: 0.2, Tempo: 1, Titel: "Eigenes Zertifikat"})
			})
			for i := 0; i < 40 && filme.Load() == 0; i++ {
				time.Sleep(250 * time.Millisecond)
			}
			t.notiz(err == nil && filme.Load() > 0, "libmpv spielt über die Durchreiche (%d Anfragen, %v)", filme.Load(), err)
			time.Sleep(time.Second)
			t.ui(func() { _ = t.f.PlayerBefehl(gut, PlayerBefehl{Art: "stopp"}) })
			time.Sleep(500 * time.Millisecond)
		}
	}

	// Ein anderer zeigt unter seiner Adresse nicht das erwartete Zertifikat.
	s2, _ := t.f.app.liste.Merken(Server{Adresse: "http://127.0.0.1:19", Name: "Fremdes Zertifikat", Kennung: "k-zert-fremd", WegeAussen: fremd})
	t.f.app.liste.aussenGeprueft(s2, fremd, strings.Repeat("0", 64))
	t.ui(func() { t.f.Navigieren(fremd + "/") })
	t.notiz(t.warteGeladen(seitenAdresse+"?fehler="+fehlerZertifikat), "fremdes Zertifikat: die Auswahl statt der Seite")
	t.notiz(fremdeSeiten.Load() == 0, "der fremde Server bekam keine Anfrage (%d)", fremdeSeiten.Load())

	for _, id := range []string{s.ID, s2.ID} {
		_, _ = t.f.app.liste.Entfernen(id)
	}
	_, _, _ = t.f.app.liste.Waehlen(vorher)
}

// einladungEinfuegen: Jemand, der den Server noch nie sah, setzt die Nachricht
// auf der eingebauten Seite ein (einladung.go) — mit den Knöpfen, die auch ein
// Mensch nimmt.
func (t *selbsttest) einladungEinfuegen() {
	var filme, seiten atomic.Int64
	const kennung, code = "0123456789abcdef01234567", "AB12CD34EF56GH78"
	gut, abdruck, zu, err := t.zertServer(kennung, &filme, &seiten)
	if err != nil {
		t.notiz(false, "Server für die Einladung: %v", err)
		return
	}
	defer zu()
	_, vorher := t.f.app.liste.Kopie()
	link := func(z string) string {
		return "bobcine://verbinden?" + url.Values{"adresse": {gut}, "kennung": {kennung}, "zertifikat": {z}, "einladung": {code}}.Encode()
	}
	einsetzen := func(text string) {
		t.skript(fmt.Sprintf(`(()=>{document.getElementById('einl-text').value=%q;document.getElementById('einl').requestSubmit();})()`, text))
		time.Sleep(900 * time.Millisecond)
	}
	t.ui(t.f.app.ServerWechseln)
	if !t.notiz(t.warteGeladen(seitenAdresse+"?wechseln=1"), "Auswahl offen") {
		return
	}
	time.Sleep(700 * time.Millisecond)
	t.klick("#neu")
	einsetzen("Kommst du heute?")
	t.notiz(t.frage(`document.getElementById('einl-status').classList.contains('status--fehler')`) == "true", "ohne Einladung im Text: eine Meldung")
	t.bildWarte("10-einladung-keine.png")
	einsetzen("Du bist eingeladen.\n\n" + link(strings.Repeat("0", 64)) + "\n\nBis bald")
	t.notiz(t.frage(`document.getElementById('einl-frage').hidden`) == "false" && seiten.Load() == 0, "gefragt wird, bevor etwas verbunden ist")
	t.bildWarte("11-einladung-frage.png")
	t.klick("#einl-weiter")
	time.Sleep(2 * time.Second)
	t.notiz(t.frage(`document.getElementById('einl-status').classList.contains('status--fehler')`) == "true" && seiten.Load() == 0,
		"falsches Zertifikat: nichts verbunden")
	t.bildWarte("12-einladung-zertifikat.png")
	einsetzen("Du bist eingeladen.\n\n" + link(abdruck) + "\n\nBis bald")
	t.klick("#einl-weiter")
	t.notiz(t.warteGeladen(gut+"/?einladung="+code), "die Web-App lädt mit dem Code der Einladung")
	titel := t.titel()
	for i := 0; i < 20 && titel != "ZERT_OK_WS"; i++ {
		time.Sleep(250 * time.Millisecond)
		titel = t.titel()
	}
	t.notiz(titel == "ZERT_OK_WS", "über das Zertifikat aus dem Link, samt WebSocket (Titel %q)", titel)
	if s, ok := t.f.app.liste.AktiverServer(); ok && s.Adresse == gut {
		_, _ = t.f.app.liste.Entfernen(s.ID)
	}
	_, _, _ = t.f.app.liste.Waehlen(vorher)
}
