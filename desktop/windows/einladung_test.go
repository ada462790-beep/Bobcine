// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	linkKennung = "0123456789abcdef01234567"
	linkProbe   = "AB12CD34EF56GH78"
)

func linkRoh(adresse, zertifikat, kennung, code string) string {
	q := url.Values{"adresse": {adresse}, "kennung": {kennung}}
	if zertifikat != "" {
		q.Set("zertifikat", zertifikat)
	}
	if code != "" {
		q.Set("einladung", code)
	}
	return "bobcine://verbinden?" + q.Encode()
}

// Dieselben Fälle wie in den Apps für Android (Tests.kt) und Apple
// (ErreichbarkeitTests): Alle drei lesen denselben Link gleich streng.
func TestLinkAusText(t *testing.T) {
	z := strings.Repeat("ab", 32)
	roh := linkRoh("https://a.example:8097", z, linkKennung, linkProbe)
	gut := Verbindungslink{"https://a.example:8097", z, linkKennung, linkProbe}
	for name, text := range map[string]string{
		"nur der Link": roh, "ganze Nachricht": "Du bist zu Bobcine eingeladen.\r\n\r\n2. … „Einladung einfügen“.\r\n\r\n" + roh + "\r\n\r\nDie Einladung gilt 7 Tage.",
		"Kopf des Messengers": "[02.01.27, 14:05] Alex: " + roh, "Satzzeichen danach": "Hier: " + roh + ".", "in Anführungszeichen": "„" + roh + "“",
		"in Klammern": "<" + roh + ">", "fett": "*" + roh + "*", "gross geschrieben": strings.Replace(roh, "bobcine://verbinden", "Bobcine://Verbinden", 1),
		"zwei Einladungen: die neuere": strings.Replace(roh, "AB12", "ALT1", 1) + "\n" + roh, "eine kaputte danach": roh + "\nbobcine://verbinden?adresse=https%3A%2F%2Fb.example",
	} {
		if l, ok := linkAusText(text); !ok || l != gut {
			t.Errorf("%s: %+v %v", name, l, ok)
		}
	}
	for name, text := range map[string]string{
		"leer": "", "kein Link": "Kommst du heute?", "abgeschnitten": roh[:len(roh)-7], "http": strings.Replace(roh, "https%3A", "http%3A", 1),
		"mit Benutzer": strings.Replace(roh, "a.example", "x%40a.example", 1), "mit Pfad": strings.Replace(roh, "%3A8097", "%3A8097%2Fx", 1),
		"doppeltes Feld": roh + "&adresse=https%3A%2F%2Fboese.example", "Code mit Zeichen": strings.Replace(roh, "AB12CD34", "AB%2F..%2F", 1),
		"ohne Kennung": linkRoh("https://a.example", z, "", linkProbe), "zu lang": strings.Repeat("x", 20_001) + roh,
		"Browserlink ohne Verschlüsselung": "http://a.example/?einladung=" + linkProbe,
	} {
		if l, ok := linkAusText(text); ok {
			t.Errorf("%s: angenommen %+v", name, l)
		}
	}
	if l, ok := linkAusText("Schau: https://a.example/?einladung=" + linkProbe + " bis bald"); !ok || l != (Verbindungslink{Adresse: "https://a.example", Einladung: linkProbe}) {
		t.Errorf("Browserlink: %+v %v", l, ok)
	}
}

// Ein PC, der den Server noch nie sah: einsetzen, gefragt werden, verbinden —
// mit genau dem Zertifikat aus dem Link, auch nach einem Neustart.
func TestEinladungEinfuegen(t *testing.T) {
	schnellerAufgeben(t)
	srv, tokens := eigenerServer(t, linkKennung)
	z := abdruckVon(srv.Certificate().Raw)
	ordner := t.TempDir()
	h := &attrappe{}
	a, err := NeueApp(h, ordner, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vertrauen(srv.URL, "") })
	frage := func(art, text string) antwort {
		t.Helper()
		h.mu.Lock()
		vorher := len(h.skripte)
		h.mu.Unlock()
		b := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(text)
		a.Nachricht(seitenAdresse, `{"id":1,"art":"`+art+`","daten":{"text":"`+b+`"}}`)
		for range 200 {
			h.mu.Lock()
			da := len(h.skripte) > vorher
			h.mu.Unlock()
			if da {
				return h.letzteAntwort(t)
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s: keine Antwort", art)
		return antwort{}
	}
	nichts := func(was string) {
		t.Helper()
		if l, _ := a.liste.Kopie(); len(l) != 0 || vertrauterAbdruck(zielVon(srv.URL)) != "" || len(h.navigiert) != 0 {
			t.Errorf("%s: trotzdem verbunden: %+v %v", was, l, h.navigiert)
		}
	}
	gut := linkRoh(srv.URL, z, linkKennung, linkProbe)
	for art, text := range map[string]string{fehlerLinkKeiner: "Kommst du heute?", fehlerLinkUnvollstaend: gut[:len(gut)-9]} {
		if r := frage("einladungLesen", text); r.Fehler != art {
			t.Errorf("%s: %+v", art, r)
		}
	}
	// Lesen verbindet noch nicht.
	r := frage("einladungLesen", "Hallo\n"+gut+"\n")
	if d, _ := r.Daten.(map[string]any); !r.OK || d["adresse"] != strings.TrimPrefix(srv.URL, "https://") || d["einladung"] != true {
		t.Errorf("Rückfrage: %+v", r)
	}
	nichts("nur gelesen")
	// Nie auf http ausweichen, auch wenn dort ein Bobcine antwortet.
	klar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("unverschlüsselt angefragt")
		_, _ = w.Write([]byte(`{"produkt":"Bobcine","kennung":"` + linkKennung + `"}`))
	}))
	defer klar.Close()
	for art, text := range map[string]string{
		fehlerLinkZertifikat:    linkRoh(srv.URL, strings.Repeat("0", 64), linkKennung, linkProbe),
		fehlerLinkAndererServer: linkRoh(srv.URL, z, strings.Repeat("b", 24), linkProbe),
		fehlerLinkErreichbar:    linkRoh(strings.Replace(klar.URL, "http://", "https://", 1), z, linkKennung, linkProbe),
	} {
		if r := frage("einladungVerbinden", text); r.Fehler != art {
			t.Errorf("%s: %+v", art, r)
		}
		nichts(art)
	}
	// Ohne Fingerabdruck nur mit einem Zertifikat, das Windows kennt.
	if r := frage("einladungVerbinden", linkRoh(srv.URL, "", linkKennung, "")); r.Fehler != fehlerLinkZertifikat {
		t.Errorf("ohne Fingerabdruck: %+v", r)
	}
	nichts("ohne Fingerabdruck")

	if r := frage("einladungVerbinden", gut); !r.OK {
		t.Fatalf("verbinden: %+v", r)
	}
	time.Sleep(50 * time.Millisecond)
	if len(h.navigiert) != 1 || h.navigiert[0] != srv.URL+"/?einladung="+linkProbe {
		t.Errorf("geladen: %v", h.navigiert)
	}
	if _, ok := a.liste.Gehoert(mussURL(srv.URL + "/")); !ok {
		t.Error("die Web-App bekäme keine Brücke")
	}
	if tokens.Load() != 0 {
		t.Error("etwas Geheimes ging hin, bevor sich jemand anmeldete")
	}

	// Neu gestartet: dasselbe Zertifikat gilt, ein anderes nicht.
	vertrauen(srv.URL, "")
	b, err := NeueApp(&attrappe{}, ordner, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if ziel := b.StartAdresse(); ziel != srv.URL+"/" {
		t.Errorf("nach dem Neustart: %q", ziel)
	}
	if _, err := hallo(context.Background(), b.http, srv.URL); err != nil {
		t.Errorf("nach dem Neustart: %v", err)
	}

	// Dort inzwischen angemeldet: Der Link sagt es, statt von vorn zu beginnen.
	b.BeweisMerken(srv.URL+"/", testToken)
	l, _ := linkAusText(gut)
	if s, da := b.linkAngemeldet(l); !da || s.Adresse != srv.URL {
		t.Errorf("schon angemeldet: %+v %v", s, da)
	}
	// Entfernt ist auch das Zertifikat vergessen.
	s, _ := b.liste.AktiverServer()
	_, _ = b.liste.Entfernen(s.ID)
	if vertrauterAbdruck(zielVon(srv.URL)) != "" {
		t.Error("Zertifikat nach dem Entfernen noch gemerkt")
	}
}

// Zu Hause schon angemeldet, dann der Link: Die Adresse kommt dazu, und der
// Server beweist sich dort.
func TestLinkZuBekanntemServer(t *testing.T) {
	srv, _ := eigenerServer(t, linkKennung)
	t.Cleanup(func() { vertrauen(srv.URL, "") })
	a, err := NeueApp(&attrappe{}, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, _ := a.liste.Merken(Server{Adresse: "http://127.0.0.1:1", Name: "NAS", Kennung: linkKennung})
	a.BeweisMerken("http://127.0.0.1:1/", testToken)
	l, _ := linkAusText(linkRoh(srv.URL, abdruckVon(srv.Certificate().Raw), linkKennung, ""))
	ziel, err := a.linkVerbinden(t.Context(), l)
	if err != nil || ziel != srv.URL+"/" {
		t.Errorf("%q %v", ziel, err)
	}
	liste, aktiv := a.liste.Kopie()
	if len(liste) != 1 || aktiv != s.ID || liste[0].Adresse != "http://127.0.0.1:1" || liste[0].WegeAussen != srv.URL {
		t.Errorf("%+v", liste)
	}
}

// schnellerAufgeben: im Test nicht 15 Sekunden auf einen Server warten, den es
// nicht gibt.
func schnellerAufgeben(t *testing.T) {
	g, p := linkGeduld, linkPause
	linkGeduld, linkPause = 300*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { linkGeduld, linkPause = g, p })
}

// wackelig lässt die ersten Verbindungen fallen, wie ein Mobilnetz, das gerade
// erst aufwacht.
type wackelig struct {
	net.Listener
	noch atomic.Int32
}

func (w *wackelig) Accept() (net.Conn, error) {
	for {
		c, err := w.Listener.Accept()
		if err != nil || w.noch.Add(-1) < 0 {
			return c, err
		}
		_ = c.Close()
	}
}

// Beim ersten Aussetzer aufzugeben hiesse: Wer zum ersten Mal kommt, glaubt,
// die Einladung sei kaputt.
func TestLinkGibtNichtGleichAuf(t *testing.T) {
	linkPauseAlt := linkPause
	linkPause = 20 * time.Millisecond
	defer func() { linkPause = linkPauseAlt }()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"server":"Lumen","produkt":"Bobcine","setUp":true,"kennung":"` + linkKennung + `"}`))
	}))
	tuer := &wackelig{Listener: srv.Listener}
	tuer.noch.Store(3)
	srv.Listener = tuer
	srv.StartTLS()
	defer srv.Close()
	t.Cleanup(func() { vertrauen(srv.URL, "") })
	a, err := NeueApp(&attrappe{}, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, _ := linkAusText(linkRoh(srv.URL, abdruckVon(srv.Certificate().Raw), linkKennung, linkProbe))
	ziel, err := a.linkVerbinden(t.Context(), l)
	if err != nil || ziel != srv.URL+"/?einladung="+linkProbe {
		t.Errorf("%q %v", ziel, err)
	}
	if n := tuer.noch.Load(); n >= 0 {
		t.Errorf("gar nicht wackelig gewesen (%d)", n)
	}
}
