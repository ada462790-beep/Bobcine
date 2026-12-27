// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Wünsche nach Titel zusammenfassen.
 *
 * Wer eine Serie Folge um Folge wünscht, hat schnell dreissig Wünsche —
 * in der Liste ist das ein Titel mit „S1: 4–24". Dieselbe
 * Regel wie in den Apps: gleich ist, was dieselbe Art und TMDb-Kennung
 * hat, sonst derselbe Titel (ohne Gross und Klein) mit demselben Jahr.
 * Nur Rechnen, kein Zeichnen — geprüft in web_wuensche_test.go. */

import { tr } from './sprache.js';

const RANG = { open: 0, working: 1, declined: 2, done: 3 };
const standVon = w => (RANG[w.state] === undefined ? 'open' : w.state);

export function wunschSchluessel(w) {
  if (w.art && w.tmdbId) return `${w.art}:${w.tmdbId}`;
  return `t:${String(w.title || '').trim().toLowerCase()}:${w.year || 0}`;
}

/* [{ schluessel, titel, jahr, art, poster, originaltitel, tmdbId, imdbId,
      itemId, wuensche: […], staende: { open: n, … }, stand }]
   stand: der am wenigsten erledigte. Reihenfolge: offene zuerst, dann wie
   der Server sie schickt (neueste zuerst). */
export function wunschGruppen(liste) {
  const gruppen = new Map();
  // Der Verwaltung sagt der Server über „gruppe", welche offenen Wünsche
  // dasselbe meinen, auch ohne gleiche Kennung.
  const beimServer = new Map();
  for (const w of liste || []) {
    let k = wunschSchluessel(w);
    if (w.gruppe) {
      if (beimServer.has(w.gruppe)) k = beimServer.get(w.gruppe); else beimServer.set(w.gruppe, k);
    }
    let g = gruppen.get(k);
    if (!g) gruppen.set(k, g = { schluessel: k, wuensche: [], staende: {} });
    g.wuensche.push(w);
    g.staende[standVon(w)] = (g.staende[standVon(w)] || 0) + 1;
  }
  const out = [...gruppen.values()];
  for (const g of out) {
    // Angaben vom ersten Wunsch, der sie hat (alte haben kein Poster).
    const erst = feld => g.wuensche.map(w => w[feld]).find(Boolean);
    const mitKennung = g.wuensche.find(w => w.tmdbId) || g.wuensche[0];
    g.titel = String(mitKennung.title || '').trim();
    g.jahr = erst('year') || 0;
    for (const f of ['art', 'poster', 'originaltitel', 'tmdbId', 'imdbId', 'itemId']) g[f] = erst(f) || '';
    g.stand = Object.keys(g.staende).sort((a, b) => RANG[a] - RANG[b])[0];
    g.wuensche.sort((a, b) => (a.staffel || 0) - (b.staffel || 0) || (a.folge || 0) - (b.folge || 0));
  }
  return out.map((g, i) => [g, i]).sort((a, b) => RANG[a[0].stand] - RANG[b[0].stand] || a[1] - b[1]).map(x => x[0]);
}

/* [4, 5, 6, 27] → „4–6, 27" */
export function bereiche(zahlen) {
  const n = [...new Set(zahlen)].sort((a, b) => a - b), teile = [];
  for (let i = 0; i < n.length; i++) {
    let j = i;
    while (j + 1 < n.length && n[j + 1] === n[j] + 1) j++;
    teile.push(j > i ? `${n[i]}–${n[j]}` : String(n[i]));
    i = j;
  }
  return teile.join(', ');
}

/* Was von der Serie gewünscht ist, kurz wie in den Apps: „S1 F4" bei einer
   Folge, „S1: 4–24 · S2" bei mehreren (eine ganze Staffel ohne Folgen; ihre
   einzelnen Folgen sind darin). Leer beim ganzen Titel. */
export function wunschUmfang(wuensche) {
  const staffeln = new Map();
  for (const w of wuensche) {
    if (!(w.staffel > 0)) continue;
    if (!staffeln.has(w.staffel)) staffeln.set(w.staffel, { ganz: false, folgen: new Set() });
    const s = staffeln.get(w.staffel);
    if (w.folge > 0) s.folgen.add(w.folge); else s.ganz = true;
  }
  const nr = [...staffeln.keys()].sort((a, b) => a - b);
  return nr.map(n => {
    const s = staffeln.get(n);
    if (s.ganz) return tr('S{n}', { n });
    if (s.folgen.size === 1 && nr.length === 1) return tr('S{s} F{f}', { s: n, f: [...s.folgen][0] });
    return tr('S{n}: {liste}', { n, liste: bereiche([...s.folgen]) }).replace(': ', ':\u00a0');
  }).join(' · ');
}

/* Ein Wunsch ausgeschrieben, für ganze Sätze: „Staffel 1, Folge 4". */
export function wunschLang(w) {
  if (!(w.staffel > 0)) return '';
  return w.folge > 0 ? tr('Staffel {n}, Folge {folge}', { n: w.staffel, folge: w.folge }) : tr('Staffel {n}', { n: w.staffel });
}

/* „19 Folgen", „2 Staffeln", „3-mal gewünscht" — '' bei einem einzelnen. */
export function wunschAnzahl(wuensche) {
  const folgen = new Set(), staffeln = new Set();
  for (const w of wuensche) {
    if (w.staffel > 0 && w.folge > 0) folgen.add(`${w.staffel}/${w.folge}`);
    else if (w.staffel > 0) staffeln.add(w.staffel);
  }
  if (folgen.size > 1 && !staffeln.size) return tr('{n} Folgen', { n: folgen.size });
  return '';
}

/* Der eigene Teil zuerst: selbst gewünscht oder angeschlossen. */
export function wuenscheTeilen(liste) {
  const meine = [], alle = [];
  for (const w of liste || []) (w.mine || w.dabei ? meine : alle).push(w);
  return { meine: wunschGruppen(meine), alle: wunschGruppen(alle) };
}
