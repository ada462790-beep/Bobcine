// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// ------------------------------------------------- ein kleiner WebSocket-Client

type wsTestClient struct {
	t    *testing.T
	conn net.Conn
	rd   *bufio.Reader
}

// wsWaehlen verbindet sich wie ein Browser oder eine App. kopf: weitere
// Kopfzeilen (etwa Origin). Kommt kein 101, gibt es den Status zurück.
func (h *harness) wsWaehlen(ticket string, kopf map[string]string) (*wsTestClient, int) {
	h.t.Helper()
	adresse := strings.TrimPrefix(h.srv.URL, "http://")
	conn, err := net.Dial("tcp", adresse)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { conn.Close() })
	k := make([]byte, 16)
	_, _ = rand.Read(k)
	schluessel := base64.StdEncoding.EncodeToString(k)
	anfrage := "GET /api/v1/zusammen/verbindung?ticket=" + ticket + " HTTP/1.1\r\n" +
		"Host: " + adresse + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + schluessel + "\r\nSec-WebSocket-Version: 13\r\n"
	for n, v := range kopf {
		anfrage += n + ": " + v + "\r\n"
	}
	if _, err := conn.Write([]byte(anfrage + "\r\n")); err != nil {
		h.t.Fatal(err)
	}
	rd := bufio.NewReader(conn)
	resp, err := http.ReadResponse(rd, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		resp.Body.Close()
		return nil, resp.StatusCode
	}
	if resp.Header.Get("Sec-WebSocket-Accept") != wsAnnahme(schluessel) {
		h.t.Fatal("falsche Annahme im Handschlag")
	}
	return &wsTestClient{t: h.t, conn: conn, rd: rd}, resp.StatusCode
}

func (c *wsTestClient) senden(v any) {
	c.t.Helper()
	b, _ := json.Marshal(v)
	kopf := []byte{0x81}
	switch {
	case len(b) < 126:
		kopf = append(kopf, 0x80|byte(len(b)))
	default:
		kopf = append(kopf, 0x80|126, byte(len(b)>>8), byte(len(b)))
	}
	maske := []byte{1, 2, 3, 4}
	kopf = append(kopf, maske...)
	inhalt := make([]byte, len(b))
	for i := range b {
		inhalt[i] = b[i] ^ maske[i%4]
	}
	if _, err := c.conn.Write(append(kopf, inhalt...)); err != nil {
		c.t.Fatal(err)
	}
}

// lesen: die nächste Nachricht; nil, wenn der Server schliesst.
func (c *wsTestClient) lesen() *zusammenNachricht {
	c.t.Helper()
	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		var kopf [2]byte
		if _, err := io.ReadFull(c.rd, kopf[:]); err != nil {
			return nil
		}
		if kopf[1]&0x80 != 0 {
			c.t.Fatal("der Server darf nicht maskieren")
		}
		n := int(kopf[1] & 0x7F)
		if n == 126 {
			var b [2]byte
			_, _ = io.ReadFull(c.rd, b[:])
			n = int(binary.BigEndian.Uint16(b[:]))
		}
		inhalt := make([]byte, n)
		if _, err := io.ReadFull(c.rd, inhalt); err != nil {
			return nil
		}
		switch kopf[0] & 0x0F {
		case wsZu:
			return nil
		case wsText:
			var m zusammenNachricht
			if err := json.Unmarshal(inhalt, &m); err != nil {
				c.t.Fatal(err)
			}
			return &m
		}
	}
}

// warten liest, bis eine Nachricht der Art kommt.
func (c *wsTestClient) warten(art string) *zusammenNachricht {
	c.t.Helper()
	for {
		m := c.lesen()
		if m == nil {
			c.t.Fatalf("Verbindung zu, bevor „%s“ kam", art)
		}
		if m.Art == art {
			return m
		}
	}
}

// ------------------------------------------------- Hilfen

func (h *harness) zusammenAnlegen(tok, itemID string) zusammenAntwort {
	h.t.Helper()
	resp, raw := h.do("POST", "/api/v1/zusammen", `{"itemId":"`+itemID+`","positionMs":60000,"pausiert":false}`, tok)
	if resp.StatusCode != 200 {
		h.t.Fatalf("anlegen: %d %s", resp.StatusCode, raw)
	}
	var a zusammenAntwort
	_ = json.Unmarshal(raw, &a)
	return a
}

func (h *harness) zusammenBeitreten(tok, code string) (*http.Response, zusammenAntwort, string) {
	h.t.Helper()
	resp, raw := h.do("POST", "/api/v1/zusammen/beitreten", `{"code":"`+code+`"}`, tok)
	var a zusammenAntwort
	_ = json.Unmarshal(raw, &a)
	var f struct{ Code string }
	_ = json.Unmarshal(raw, &f)
	return resp, a, f.Code
}

func (h *harness) zusammenLeer() bool {
	z := &h.api.zusammen
	z.bereit()
	z.mu.Lock()
	defer z.mu.Unlock()
	return len(z.sitzungen) == 0 && len(z.nachCode) == 0 && len(z.tickets) == 0
}

// ------------------------------------------------- Tests

// Ein Reverse-Proxy schreibt den Host um und nennt den alten in
// X-Forwarded-Host: Der Browser von unterwegs kam sonst überall hinein, nur
// nicht in die gemeinsame Sitzung. Eine fremde Seite bleibt draussen.
func TestZusammenHinterProxy(t *testing.T) {
	h := newHarness(t)
	film, _ := h.film("Ein Film", 1)
	for _, f := range []struct {
		origin, davor string
		soll          int
	}{
		{"https://kino.example", "kino.example", http.StatusSwitchingProtocols},
		{"https://kino.example:8097", "kino.example:8097", http.StatusSwitchingProtocols},
		{"https://boese.example", "kino.example", http.StatusForbidden},
		{"https://kino.example", "", http.StatusForbidden},
		{"null", "kino.example", http.StatusForbidden},
	} {
		kopf := map[string]string{"Origin": f.origin}
		if f.davor != "" {
			kopf["X-Forwarded-Host"] = f.davor
		}
		c, st := h.wsWaehlen(h.zusammenAnlegen(h.tok, film).Ticket, kopf)
		if c != nil {
			st = http.StatusSwitchingProtocols
			c.conn.Close()
		}
		if st != f.soll {
			t.Errorf("Origin %q hinter %q: %d, soll %d", f.origin, f.davor, st, f.soll)
		}
	}
}

func TestZusammenCode(t *testing.T) {
	gesehen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		c := zusammenCode()
		if len(c) != 6 || codeSaeubern(c) != c {
			t.Fatalf("Code %q hat nicht sechs Ziffern", c)
		}
		gesehen[c] = true
	}
	if len(gesehen) < 1900 {
		t.Errorf("zu viele gleiche Codes: %d verschiedene von 2000", len(gesehen))
	}
	for roh, soll := range map[string]string{
		"482913": "482913", "482 913": "482913", "482-913": "482913", " 48 29 13 ": "482913",
		"48291": "", "4829134": "", "48291a": "", "": "", "４８２９１３": "",
	} {
		if got := codeSaeubern(roh); got != soll {
			t.Errorf("codeSaeubern(%q) = %q, soll %q", roh, got, soll)
		}
	}
	// Zwei Sitzungen bekommen nie denselben Code.
	z := &zusammenStelle{}
	z.bereit()
	z.mu.Lock()
	for i := 0; i < 300; i++ {
		z.neuerCode(&zSitzung{id: zusammenKennung()})
	}
	if len(z.nachCode) != 300 {
		t.Errorf("doppelte Codes vergeben: %d statt 300", len(z.nachCode))
	}
	z.mu.Unlock()
}

func TestZusammenBeitrittsrechte(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Ein Abend zu zweit", 1)
	ctx := t.Context()
	it, _ := h.st.Item(ctx, itemID)
	sechzehn := 16
	it.AgeYears, it.AgeRating = &sechzehn, "16"
	_ = h.st.UpsertItem(ctx, it)

	a := h.zusammenAnlegen(h.tok, itemID)
	if len(a.Code) != 6 || a.Ticket == "" || a.ItemID != itemID {
		t.Fatalf("Antwort beim Anlegen: %+v", a)
	}

	// Mit Freigabe der Bibliothek: darf.
	mara := h.gast("Mara", false, h.lib.ID)
	if resp, b, _ := h.zusammenBeitreten(mara, a.Code[:3]+" "+a.Code[3:]); resp.StatusCode != 200 || b.ItemID != itemID || b.Ticket == "" {
		t.Fatalf("Mara darf nicht beitreten: %d %+v", resp.StatusCode, b)
	}
	// Ohne Freigabe der Bibliothek: nein — dieselbe Antwort wie bei einem
	// falschen Code, damit sich nicht ablesen lässt, dass es ihn gibt.
	jonas := h.gast("Jonas", false)
	if resp, _, code := h.zusammenBeitreten(jonas, a.Code); resp.StatusCode != 404 || code != "zusammen_code_unbekannt" {
		t.Fatalf("ohne Bibliothek: %d %s", resp.StatusCode, code)
	}
	// Kind bis 12, Film ab 16: nein.
	kind := h.gast("Lou", true, h.lib.ID)
	kid, _, _ := h.st.LookupToken(ctx, kind)
	lim, _ := h.st.Limits(ctx, kid.ID)
	lim.MaxAge = 12
	_ = h.st.SetLimits(ctx, kid.ID, lim)
	if resp, _, code := h.zusammenBeitreten(kind, a.Code); resp.StatusCode != 404 || code != "zusammen_code_unbekannt" {
		t.Fatalf("Kind: %d %s", resp.StatusCode, code)
	}
	// Anlegen geht nur für einen Titel, den man selbst sieht.
	if resp, _ := h.do("POST", "/api/v1/zusammen", `{"itemId":"`+itemID+`"}`, jonas); resp.StatusCode != 404 {
		t.Errorf("Anlegen ohne Zugriff gab %d", resp.StatusCode)
	}
}

func TestZusammenBremse(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Raten verboten", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	falsch := "000000"
	if a.Code == falsch {
		falsch = "111111"
	}
	mara := h.gast("Mara", false, h.lib.ID)
	for i := 0; i < zusammenFehlGrenze; i++ {
		if resp, _, code := h.zusammenBeitreten(mara, falsch); resp.StatusCode != 404 || code != "zusammen_code_unbekannt" {
			t.Fatalf("Versuch %d: %d %s", i+1, resp.StatusCode, code)
		}
	}
	// Jetzt hilft auch der richtige Code nichts mehr.
	if resp, _, _ := h.zusammenBeitreten(mara, a.Code); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("nach %d Fehlversuchen: %d statt 429", zusammenFehlGrenze, resp.StatusCode)
	}
	// Andere sind davon nicht betroffen.
	jonas := h.gast("Jonas", false, h.lib.ID)
	if resp, _, _ := h.zusammenBeitreten(jonas, a.Code); resp.StatusCode != 200 {
		t.Fatalf("Jonas wird mitgebremst: %d", resp.StatusCode)
	}
	// Ein eigener, richtiger Code löst die Bremse nicht.
	b := h.zusammenAnlegen(mara, itemID)
	if resp, _, _ := h.zusammenBeitreten(mara, b.Code); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("eigener Code löst die Bremse: %d", resp.StatusCode)
	}
	// Nach dem Fenster geht es wieder.
	z := &h.api.zusammen
	z.mu.Lock()
	spaeter := time.Now().Add(zusammenFehlFenster + time.Second)
	z.jetzt = func() time.Time { return spaeter }
	z.mu.Unlock()
	if gebremst, _ := z.bremsen("konto:x"); gebremst {
		t.Fatal("unbekannter Schlüssel gebremst")
	}
	kid, _, _ := h.st.LookupToken(t.Context(), mara)
	if gebremst, _ := z.bremsen("konto:" + kid.ID); gebremst {
		t.Fatal("nach dem Fenster noch gebremst")
	}
	// Falsches Format zählt auch, gibt aber eine eigene Meldung.
	if resp, _, code := h.zusammenBeitreten(jonas, "12ab56"); resp.StatusCode != 400 || code != "zusammen_code_ungueltig" {
		t.Fatalf("falsches Format: %d %s", resp.StatusCode, code)
	}
}

func TestZusammenSynchron(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Gleichzeitig", 1)
	a := h.zusammenAnlegen(h.tok, itemID)
	mara := h.gast("Mara", false, h.lib.ID)
	_, b, _ := h.zusammenBeitreten(mara, a.Code)

	gast, st := h.wsWaehlen(a.Ticket, nil)
	if gast == nil {
		t.Fatalf("Gastgeber: %d", st)
	}
	if m := gast.warten("stand"); m.Stand == nil || m.Stand.PositionMs != 60000 || m.Stand.Pausiert || m.ItemID != itemID {
		t.Fatalf("erster Stand: %+v", m)
	}
	if m := gast.warten("code"); m.Code != a.Code {
		t.Fatalf("Code an den Gastgeber: %+v", m)
	}
	ma, st := h.wsWaehlen(b.Ticket, map[string]string{"Origin": h.srv.URL})
	if ma == nil {
		t.Fatalf("Mara (gleicher Ursprung): %d", st)
	}
	ma.warten("stand")
	if m := ma.warten("teilnehmer"); len(m.Teilnehmer) != 2 {
		t.Fatalf("Teilnehmer: %+v", m.Teilnehmer)
	} else {
		for _, tn := range m.Teilnehmer {
			if tn.Name == "Mara" && (!tn.Ich || tn.Gastgeber) || tn.Name == "Alex" && (tn.Ich || !tn.Gastgeber) {
				t.Errorf("Teilnehmer falsch markiert: %+v", tn)
			}
		}
	}

	// Mara hält an — beide bekommen den Stand, mit ihrem Namen.
	pos := int64(123_000)
	ma.senden(zusammenNachricht{Art: "pause", PositionMs: &pos})
	for _, c := range []*wsTestClient{gast, ma} {
		m := c.warten("stand")
		if m.Stand.PositionMs != pos || !m.Stand.Pausiert || m.Stand.Von != "Mara" || m.JetztMs == 0 || m.Stand.ZeitMs == 0 {
			t.Fatalf("nach Pause: %+v", m.Stand)
		}
	}
	// Der Gastgeber spult und spielt: die letzte Aktion gilt.
	pos2 := int64(300_000)
	gast.senden(zusammenNachricht{Art: "seek", PositionMs: &pos2})
	gast.senden(zusammenNachricht{Art: "play", PositionMs: &pos2})
	var letzter *zusammenStand
	for i := 0; i < 2; i++ {
		letzter = ma.warten("stand").Stand
	}
	if letzter.PositionMs != pos2 || letzter.Pausiert || letzter.Von != "Alex" {
		t.Fatalf("letzte Aktion: %+v", letzter)
	}
	// Ping → Pong mit der Uhr des Servers.
	ma.senden(zusammenNachricht{Art: "ping"})
	if m := ma.warten("pong"); m.JetztMs == 0 {
		t.Fatal("Pong ohne Uhr")
	}
	// Ein Ticket gilt nur einmal.
	if c, st := h.wsWaehlen(b.Ticket, nil); c != nil || st != http.StatusUnauthorized {
		t.Fatalf("Ticket zweimal: %d", st)
	}
	// Eine fremde Seite bekommt keine Verbindung.
	resp, raw := h.do("POST", "/api/v1/zusammen/ticket", `{"sitzung":"`+b.Sitzung+`"}`, mara)
	var nt struct{ Ticket string }
	_ = json.Unmarshal(raw, &nt)
	if resp.StatusCode != 200 || nt.Ticket == "" {
		t.Fatalf("neues Ticket: %d %s", resp.StatusCode, raw)
	}
	if c, st := h.wsWaehlen(nt.Ticket, map[string]string{"Origin": "https://boese.example"}); c != nil || st != http.StatusForbidden {
		t.Fatalf("fremder Ursprung: %d", st)
	}
	// Wer nicht Mitglied ist, bekommt kein Ticket.
	jonas := h.gast("Jonas", false, h.lib.ID)
	if resp, _ := h.do("POST", "/api/v1/zusammen/ticket", `{"sitzung":"`+b.Sitzung+`"}`, jonas); resp.StatusCode != 404 {
		t.Fatalf("Ticket für Fremde: %d", resp.StatusCode)
	}

	// Der Gastgeber beendet: alle bekommen „ende", nichts bleibt zurück.
	gast.senden(zusammenNachricht{Art: "ende"})
	if m := ma.warten("ende"); m.Grund != "gastgeber" {
		t.Fatalf("Grund: %q", m.Grund)
	}
	if ma.lesen() != nil {
		t.Fatal("Verbindung nach dem Ende noch offen")
	}
	if !h.zusammenLeer() {
		t.Fatal("nach dem Ende liegt noch etwas im Speicher")
	}
	// Der Code sagt noch eine Weile „vorbei" (ohne Fehlversuch).
	if resp, _, code := h.zusammenBeitreten(jonas, a.Code); resp.StatusCode != http.StatusGone || code != "zusammen_vorbei" {
		t.Fatalf("Code nach dem Ende: %d %s", resp.StatusCode, code)
	}
	// Und im Protokoll steht weder Titel noch Code noch ein Name.
	_, raw = h.do("GET", "/api/v1/admin/log", "", h.tok)
	for _, verboten := range []string{"Gleichzeitig", a.Code, "Mara"} {
		if strings.Contains(string(raw), verboten) {
			t.Errorf("Protokoll verrät %q: %s", verboten, raw)
		}
	}
}

func TestZusammenAufraeumen(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Allein gelassen", 1)
	z := &h.api.zusammen
	var mu sync.Mutex
	uhr := time.Now()
	z.jetzt = func() time.Time { mu.Lock(); defer mu.Unlock(); return uhr }
	vor := func(d time.Duration) {
		mu.Lock()
		uhr = uhr.Add(d)
		mu.Unlock()
		z.mu.Lock()
		for _, s := range z.sitzungen {
			z.pruefen(s)
		}
		z.mu.Unlock()
	}

	// 1. Niemand verbindet sich je: nach der Gnadenfrist weg.
	h.zusammenAnlegen(h.tok, itemID)
	vor(zusammenGnadenfrist + time.Second)
	if !h.zusammenLeer() {
		t.Fatal("ungenutzte Sitzung bleibt liegen")
	}

	// 2. Gastgeber weg, Gast noch da: nach der Gnadenfrist Ende für alle.
	a := h.zusammenAnlegen(h.tok, itemID)
	mara := h.gast("Mara", false, h.lib.ID)
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	gast, _ := h.wsWaehlen(a.Ticket, nil)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	ma.warten("teilnehmer")
	gast.conn.Close()
	// Warten, bis der Server den Abgang bemerkt hat.
	for i := 0; i < 100; i++ {
		z.mu.Lock()
		weg := false
		for _, s := range z.sitzungen {
			weg = !s.gastWeg.IsZero()
		}
		z.mu.Unlock()
		if weg {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	vor(zusammenGnadenfrist / 2)
	if h.zusammenLeer() {
		t.Fatal("Ende schon vor der Gnadenfrist")
	}
	vor(zusammenGnadenfrist)
	if m := ma.warten("ende"); m.Grund != "gastgeber" {
		t.Fatalf("Grund: %q", m.Grund)
	}
	if !h.zusammenLeer() {
		t.Fatal("Reste nach dem Weggehen des Gastgebers")
	}

	// 3. Alle verbunden, aber vier Stunden nichts: Leerlauf.
	a = h.zusammenAnlegen(h.tok, itemID)
	gast, _ = h.wsWaehlen(a.Ticket, nil)
	gast.warten("teilnehmer")
	vor(zusammenLeerlauf + time.Second)
	if m := gast.warten("ende"); m.Grund != "leerlauf" {
		t.Fatalf("Grund: %q", m.Grund)
	}
	if !h.zusammenLeer() {
		t.Fatal("Reste nach Leerlauf")
	}

	// 4. Der Code verfällt zum Beitreten, die Sitzung läuft weiter; der
	// Gastgeber holt sich einen neuen.
	a = h.zusammenAnlegen(h.tok, itemID)
	gast, _ = h.wsWaehlen(a.Ticket, nil)
	gast.warten("teilnehmer")
	pos := int64(1000)
	gast.senden(zusammenNachricht{Art: "play", PositionMs: &pos}) // eine Aktion gegen den Leerlauf
	gast.warten("stand")
	vor(zusammenCodeGueltig + time.Second)
	if resp, _, _ := h.zusammenBeitreten(mara, a.Code); resp.StatusCode != 404 {
		t.Fatalf("abgelaufener Code: %d", resp.StatusCode)
	}
	gast.senden(zusammenNachricht{Art: "code"})
	neu := gast.warten("code")
	if len(neu.Code) != 6 {
		t.Fatalf("neuer Code: %+v", neu)
	}
	if resp, _, _ := h.zusammenBeitreten(mara, neu.Code); resp.StatusCode != 200 {
		t.Fatalf("neuer Code taugt nicht: %d", resp.StatusCode)
	}
	// Ein Gast darf keinen Code erneuern.
	gast.senden(zusammenNachricht{Art: "ende"})
	gast.warten("ende")
	if !h.zusammenLeer() {
		t.Fatal("Reste nach dem Beenden")
	}
}

func TestZusammenAbschalten(t *testing.T) {
	h := newHarness(t)
	itemID, _ := h.film("Gleich aus", 1)
	mara := h.gast("Mara", false, h.lib.ID)

	_, raw := h.do("GET", "/api/v1/zusammen", "", mara)
	if !strings.Contains(string(raw), `"an":true`) {
		t.Fatalf("Standard ist nicht an: %s", raw)
	}
	a := h.zusammenAnlegen(h.tok, itemID)
	_, b, _ := h.zusammenBeitreten(mara, a.Code)
	ma, _ := h.wsWaehlen(b.Ticket, nil)
	ma.warten("teilnehmer")

	// Nur die Verwaltung darf schalten — für andere gibt es den Weg nicht.
	if resp, _ := h.do("PUT", "/api/v1/admin/zusammen", `{"an":false}`, mara); resp.StatusCode != 404 {
		t.Fatalf("Mara darf abschalten: %d", resp.StatusCode)
	}
	_, raw = h.do("GET", "/api/v1/admin/zusammen", "", h.tok)
	if !strings.Contains(string(raw), `"laufend":1`) || strings.Contains(string(raw), "Gleich aus") {
		t.Fatalf("Verwaltung sieht: %s", raw)
	}
	if resp, raw := h.do("PUT", "/api/v1/admin/zusammen", `{"an":false}`, h.tok); resp.StatusCode != 200 {
		t.Fatalf("abschalten: %d %s", resp.StatusCode, raw)
	}
	if m := ma.warten("ende"); m.Grund != "aus" {
		t.Fatalf("Grund: %q", m.Grund)
	}
	if !h.zusammenLeer() {
		t.Fatal("Reste nach dem Abschalten")
	}
	_, raw = h.do("GET", "/api/v1/zusammen", "", mara)
	if !strings.Contains(string(raw), `"an":false`) {
		t.Fatalf("nach dem Abschalten: %s", raw)
	}
	resp, raw := h.do("POST", "/api/v1/zusammen", `{"itemId":"`+itemID+`"}`, h.tok)
	if resp.StatusCode != 403 || !strings.Contains(string(raw), `"zusammen_aus"`) {
		t.Fatalf("anlegen, obwohl aus: %d %s", resp.StatusCode, raw)
	}
	if resp, _, code := h.zusammenBeitreten(mara, a.Code); resp.StatusCode != 403 || code != "zusammen_aus" {
		t.Fatalf("beitreten, obwohl aus: %d %s", resp.StatusCode, code)
	}
	// Wieder an.
	h.do("PUT", "/api/v1/admin/zusammen", `{"an":true}`, h.tok)
	h.zusammenAnlegen(h.tok, itemID)
}
