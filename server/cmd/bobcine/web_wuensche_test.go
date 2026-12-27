// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// jsModul führt skript in Node aus; das Modul der Web-App liegt daneben,
// mit einem einfachen tr statt der Kataloge. Zurück kommt die Ausgabe.
func jsModul(t *testing.T, datei, skript string) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("ohne node")
	}
	ordner := t.TempDir()
	roh, err := os.ReadFile(filepath.Join("web", datei))
	if err != nil {
		t.Fatal(err)
	}
	for name, inhalt := range map[string]string{
		"package.json": `{"type":"module"}`,
		datei:          string(roh),
		"sprache.js":   `export const tr = (s, w = {}) => s.replace(/\{(\w+)\}/g, (_, k) => w[k]);`,
		"probe.js":     "import * as M from './" + datei + "';\n" + skript,
	} {
		if err := os.WriteFile(filepath.Join(ordner, name), []byte(inhalt), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(node, filepath.Join(ordner, "probe.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// Wünsche nach Titel: gleiche Art und TMDb-Kennung, sonst Titel und Jahr;
// was der Server als dasselbe meldet (gruppe), kommt dazu.
func TestWebWunschGruppen(t *testing.T) {
	got := jsModul(t, "wunschgruppen.js", `
const w = (id, title, year, mehr = {}) => ({ id, title, year, state: 'open', by: 'Mia', ...mehr });
const zeile = g => g.titel + '|' + g.wuensche.length + '|' + g.stand + '|' + M.wunschUmfang(g.wuensche) + '|' + M.wunschAnzahl(g.wuensche);
const folgen = [];
for (let f = 24; f >= 4; f--) folgen.push(w('f' + f, 'Hafen', 2011, { art: 'series', tmdbId: '601', staffel: 1, folge: f }));
folgen.push(w('f27', 'Hafen', 2011, { art: 'series', tmdbId: '601', staffel: 1, folge: 27 }));
console.log(M.wunschGruppen(folgen).map(zeile).join('\n').replace(/\u00a0/g, ' '));
console.log(M.wunschGruppen([...folgen, w('s2', 'Hafen', 2011, { art: 'series', tmdbId: '601', staffel: 2, state: 'done' })]).map(zeile).join('\n').replace(/\u00a0/g, ' '));
// Derselbe Titel als Film und als Serie, und ohne Kennung.
console.log(M.wunschGruppen([w('a', 'Fargo', 1996, { art: 'movie', tmdbId: '275' }), w('b', 'Fargo', 2014, { art: 'series', tmdbId: '275' }),
  w('c', ' fargo', 1996), w('d', 'FARGO', 1996, { state: 'done' }), w('e', 'Fargo')]).map(zeile).join('\n'));
// Der Server kennt Doppel auch ohne gleiche Kennung.
console.log(M.wunschGruppen([w('a', 'Alien', 1979, { art: 'movie', tmdbId: '348', gruppe: 'a' }), w('b', 'alien', 0, { gruppe: 'a' })]).map(zeile).join('\n'));
const t = M.wuenscheTeilen([w('a', 'X', 1, { mine: true, by: 'Alex' }), w('b', 'X', 1), w('c', 'Y', 1, { dabei: true })]);
console.log(t.meine.map(g => g.titel).join(',') + ' / ' + t.alle.map(g => g.titel).join(','));
console.log(M.wunschGruppen(null).length + ' ' + [M.bereiche([3, 1, 2, 2, 5, 6, 9]), M.wunschUmfang([w('a', 'X', 1, { staffel: 2 }), w('b', 'X', 1, { staffel: 3 })]), M.wunschUmfang([w('a', 'X', 1, { staffel: 1, folge: 4 })]),
  [w('a', 'X', 1, { staffel: 1, folge: 4 }), w('a', 'X', 1, { staffel: 2 }), w('a', 'X', 1)].map(M.wunschLang).join(' / ')].join(' | '));
`)
	want := strings.Join([]string{
		"Hafen|22|open|S1: 4–24, 27|22 Folgen",
		"Hafen|23|open|S1: 4–24, 27 · S2|",
		"Fargo|1|open||", "Fargo|1|open||", "fargo|2|open||", "Fargo|1|open||",
		"Alien|2|open||",
		"X,Y / X",
		"0 1–3, 5–6, 9 | S2 · S3 | S1 F4 | Staffel 1, Folge 4 / Staffel 2 /",
	}, "\n")
	if got != want {
		t.Fatalf("\n%s\n--- soll ---\n%s", got, want)
	}
}

// „Zuletzt gesucht": höchstens zehn, neueste zuerst, ohne Doppel, je
// Profil getrennt, ganz weg nach dem Löschen.
func TestWebSuchverlauf(t *testing.T) {
	got := jsModul(t, "suchverlauf.js", `
const speicher = new Map();
globalThis.localStorage = { getItem: k => speicher.has(k) ? speicher.get(k) : null, setItem: (k, v) => speicher.set(k, v), removeItem: k => speicher.delete(k) };
for (let i = 1; i <= 12; i++) M.sucheMerken('alex', 'Suche ' + i);
M.sucheMerken('alex', '  SUCHE   7 ');
M.sucheMerken('alex', 'a'); M.sucheMerken('alex', ''); M.sucheMerken('', 'niemand');
M.sucheMerken('kind', 'Pingu');
console.log(M.suchenLesen('alex').join(','));
M.sucheVergessen('alex', 'suche 12');
console.log(M.suchenLesen('alex').length, M.suchenLesen('kind').join(','));
M.suchenLoeschen('alex');
console.log(M.suchenLesen('alex').length, M.suchenLesen('kind').length);
M.suchenLoeschen('kind');
console.log(speicher.size);
speicher.set('lumen.suchen', 'kaputt{');
console.log(M.suchenLesen('alex').length);
`)
	want := "SUCHE 7,Suche 12,Suche 11,Suche 10,Suche 9,Suche 8,Suche 6,Suche 5,Suche 4,Suche 3\n9 Pingu\n0 1\n0\n0"
	if got != want {
		t.Fatalf("\n%s\n--- soll ---\n%s", got, want)
	}
}
