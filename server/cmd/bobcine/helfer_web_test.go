// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Neu kodieren und Umwandlungs-Helfer in der Verwaltung (web/helfer.js):
// ausgeliefert wie jedes Modul, und die Seite zeichnet die Antworten der
// Verwaltungs-API (Bauplan docs/entwicklung/umwandlungs-helfer.md) so, wie
// sie gemeint sind. Ohne Node wird der zweite Teil übersprungen.

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// helfer.js kommt mit Fassung, wird vorab angekündigt (modulepreload),
// steht in der Hülle des Service Workers, und app.js lädt es mit Fassung.
func TestWebHelferEingebunden(t *testing.T) {
	h := webApp("")
	idx := holen(t, h, "/", nil).Body.String()
	m := regexp.MustCompile(`src="/app\.js\?v=([0-9a-f]{12})"`).FindStringSubmatch(idx)
	if m == nil {
		t.Fatal("app.js ohne Fassung")
	}
	v := m[1]
	if !strings.Contains(idx, `<link rel="modulepreload" href="/helfer.js?v=`+v+`">`) {
		t.Error("helfer.js wird nicht vorab angekündigt")
	}
	if !strings.Contains(holen(t, h, "/sw.js", nil).Body.String(), "/helfer.js?v="+v) {
		t.Error("helfer.js fehlt in der Hülle des Service Workers")
	}
	if !strings.Contains(holen(t, h, "/app.js?v="+v, nil).Body.String(), "from './helfer.js?v="+v+"'") {
		t.Error("app.js lädt helfer.js nicht mit Fassung")
	}
	js := holen(t, h, "/helfer.js?v="+v, nil)
	if js.Code != 200 || !strings.HasPrefix(js.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("helfer.js: %d %q", js.Code, js.Header().Get("Content-Type"))
	}
	if js.Header().Get("Content-Security-Policy") == "" {
		t.Error("helfer.js ohne CSP")
	}
	// Kein Inline-Handler (die CSP verbietet sie) und keine fremde Adresse.
	for _, verboten := range []string{"onclick=", "oninput=", "onchange=", "http://", "https://"} {
		if strings.Contains(js.Body.String(), verboten) {
			t.Errorf("helfer.js enthält %q", verboten)
		}
	}
}

// Vorspann für Node: gerade genug Browser, damit helfer.js (und was es
// lädt: api.js, sprache.js, fenster.js, plus.js) sich laden lässt.
const helferVorspann = `
const speicher = new Map();
globalThis.localStorage = { getItem: k => speicher.get(k) ?? null, setItem: (k, v) => speicher.set(k, String(v)), removeItem: k => speicher.delete(k) };
Object.defineProperty(globalThis, 'navigator', { value: { onLine: true, language: 'de-CH', languages: ['de-CH'], userAgent: 'node' }, configurable: true });
const el = () => ({ dataset: {}, style: {}, setAttribute() {}, appendChild() {}, addEventListener() {}, classList: { add() {}, toggle() {} } });
globalThis.window = globalThis;
globalThis.location = { origin: 'http://nas:8097', search: '', hash: '' };
globalThis.document = { documentElement: { lang: 'de', classList: { contains: () => false } }, head: el(), addEventListener() {},
  querySelector() { return null; }, querySelectorAll() { return []; }, createElement: el, hidden: false };
globalThis.addEventListener = () => {};
globalThis.fetch = async () => new Response('{}', { status: 404 });
`

func helferJS(t *testing.T, skript string) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("ohne node")
	}
	abs, err := filepath.Abs("web")
	if err != nil {
		t.Fatal(err)
	}
	quelle := helferVorspann + `
const H = await import('file://` + filepath.ToSlash(abs) + `/helfer.js');
const { U } = await import('file://` + filepath.ToSlash(abs) + `/fenster.js');
` + skript
	out, err := exec.Command(node, "--input-type=module", "-e", quelle).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	return string(out)
}

// Die Seite mit Beispieldaten aus dem Bauplan: Helfer online mit
// Grafikkarte, ein laufender Auftrag mit Fortschritt, ein gescheiterter mit
// Meldung, Kandidaten je Bildformat und die Einstellungen.
func TestWebHelferSeite(t *testing.T) {
	out := helferJS(t, `
U.S = { view: H.ANSICHT, me: { account: { isOwner: true } }, data: {
  helfer: { plus: true, helfer: [
    { id: 'h1', name: 'Wohnzimmer-PC', system: 'windows/amd64', online: true, zuletzt: Math.floor(Date.now() / 1000), pausiert: false,
      pausiertHier: false, gewaehlt: 'nvenc', kodierer: [{ verfahren: 'nvenc', geraet: 'NVIDIA GeForce RTX 3060', codecs: ['hevc', 'h264'] }], auftrag: 'a1' },
    { id: 'h2', name: 'Keller', online: false, zuletzt: 1765740000, pausiert: true, grund: 'zeitfenster', kodierer: [] }] },
  kodieren: { zaehler: { wartet: 1, laeuft: 1, fertig: 0, fehler: 1 }, auftraege: [
    { id: 'a1', titel: 'Der Film (1999)', name: 'Der Film (1999).avi', von: 'mpeg4', ziel: 'hevc', status: 'kodiert', anteil: 0.42, restSek: 640, helfer: 'Wohnzimmer-PC', verfahren: 'nvenc' },
    { id: 'a2', titel: 'Zweiter', von: 'wmv3', ziel: 'hevc', status: 'wartet', prioritaet: 0 },
    { id: 'a3', titel: 'Kaputt', von: 'mpeg2video', ziel: 'hevc', status: 'fehler', fehler: 'Die Datei ist beschädigt.' }] },
  kandidaten: { gesamt: 2, codecs: [{ codec: 'mpeg4', name: 'DivX/XviD', anzahl: 2, bytes: 45097156608 }],
    dateien: [{ fileId: 'f1', itemId: 'i1', titel: 'Der Film (1999)', name: 'Der Film (1999).avi', codec: 'mpeg4', bytes: 734003200 }] },
  einstellungen: { auto: false, autoCodecs: ['mpeg4'], ziel: 'hevc', qualitaet: 0, original: 'ersetzen', papierkorbTage: 14, nasRechnet: 'nachts' } } };
U.svg = () => '<svg></svg>';
const html = H.kodierenSeite();
const zeig = (name, ok) => console.log(name + '=' + (ok ? 'ja' : 'nein'));
zeig('online', html.includes('hk-punkt--an') && html.includes('NVIDIA GeForce RTX 3060 · HEVC, H.264 · NVIDIA NVENC'));
zeig('arbeitet', html.includes('Arbeitet an „Der Film (1999)“ · 42 %'));
zeig('offline', html.includes('hk-punkt--aus') && html.includes('offline · '));
zeig('fortschritt', html.includes('aria-valuenow="42"') && html.includes('noch etwa 11 Min.'));
zeig('fehler', html.includes('Die Datei ist beschädigt.') && html.includes('data-hk-neu="a3"'));
zeig('prio', html.includes('data-hk-prio="a2" data-um="1"'));
zeig('kandidaten', html.includes('DivX/XviD') && html.includes('2 Dateien · 42 GB') && html.includes('data-hk-codec="mpeg4"'));
zeig('einstellungen', html.includes('id="hkform"') && html.includes('aria-pressed="true" data-hk-seg="ziel" data-wert="hevc"'));
zeig('ohnePlus', !html.includes('data-plus-blatt="helfer"'));
U.S.data.helfer.plus = false;
zeig('plusHinweis', H.kodierenSeite().includes('data-plus-blatt="helfer"'));
U.S.view = 'detail';
zeig('titelAlt', H.kodierenTitelEintrag({ id: 'x', kind: 'movie' }, [{ videoCodec: 'mpeg4' }]).includes('data-hk-titel="x"'));
zeig('titelModern', H.kodierenTitelEintrag({ id: 'x', kind: 'movie' }, [{ videoCodec: 'hevc' }]) === '');
U.S.me.account = { isAdmin: true };
zeig('nurBesitzer', H.kodierenTitelEintrag({ id: 'x', kind: 'movie' }, [{ videoCodec: 'mpeg4' }]) === '');
`)
	for _, z := range strings.Split(strings.TrimSpace(out), "\n") {
		if !strings.HasSuffix(z, "=ja") {
			t.Errorf("helfer.js: %s", z)
		}
	}
	if n := strings.Count(out, "=ja"); n != 13 {
		t.Errorf("nur %d von 13 Prüfungen bestanden:\n%s", n, out)
	}
}
