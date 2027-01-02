// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* „Von unterwegs schauen" in der Verwaltung: ein Schalter, eine Ampel, ein
 * Code fürs Handy (Server: api/fern_direkt.go).
 *
 * Alle Sätze kommen fertig vom Server: Er weiss, was zu tun ist, und nennt
 * bei Rot genau einen Schritt. Hier steht nur, wie es aussieht. Solange die
 * Ampel gelb ist und die Seite offen, fragt sie alle paar Sekunden nach —
 * so wird sie von selbst grün, sobald das Handy den Code geöffnet hat.
 * Vermittler und Reverse-Proxy stehen zusammengeklappt unter „Andere Wege". */

import { api } from './api.js';
import { tr, datum } from './sprache.js';
import { U, escH } from './fenster.js';

const svg = (d, gr = 22) => `<svg width="${gr}" height="${gr}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const CHEV = `<span class="uw-chev">${svg('<path d="m9 5 7 7-7 7"/>', 13)}</span>`;
const KREIS = '<circle cx="12" cy="12" r="9"/>';
const ZEICHEN = {
  gruen: KREIS + '<path d="m8 12.4 2.8 2.8L16 9.6"/>',
  gelb: KREIS + '<path d="M12 7.5V12l3 2"/>',
  rot: KREIS + '<path d="M12 7.5v5.5M12 16.4v.01"/>',
};

// Gerade am Schalten oder Prüfen: Der Server fragt dann den Router, das
// dauert einige Sekunden.
let laeuft = '';
let ziel = null;
let geraetOffen = false;
let andereOffen = false;
let wecker = 0;

const qr = (c, alt) => `<img class="uw-qr" src="${escH(c.qr)}" alt="${escH(alt)}" width="200" height="200">`;

const tag = t => t === new Date().toISOString().slice(0, 10) ? tr('heute') : datum(t);

function ampel(d, besitzer) {
  if (laeuft) {
    return `<div class="row uw-stand" data-ampel="laeuft"><span class="spin uw-zeichen" aria-hidden="true"></span>
      <div><div class="uw-titel">${escH(laeuft)}</div>
      <p>${tr('Bobcine sieht nach, ob es von aussen antwortet, und fragt sonst deinen Router. Das dauert bis zu einer halben Minute.')}</p></div></div>`;
  }
  if (!d.an) return `<div class="row uw-stand" data-ampel="aus"><div><p>${escH(d.text)}</p></div></div>`;
  const knopf = besitzer && (d.adresse || d.name || d.nameFest)
    ? `<button type="button" class="btn btn-pill btn-pill--fill" data-uw-pruefen>${tr('Nochmal prüfen')}</button>` : '';
  const adresse = d.adresse && d.ampel === 'gruen'
    ? `<div class="uw-adresse"><span class="mono">${escH(d.adresse)}</span>
        <button type="button" class="btn btn-pill btn-pill--fill" data-kopieren="${escH(d.adresse)}" data-kopiert="${escH(tr('Adresse kopiert'))}">${tr('Kopieren')}</button></div>` : '';
  const test = d.test ? `<div class="uw-code">${qr(d.test, tr('Code für das Handy'))}
      ${d.notfalls ? `<div><b>${tr('Lädt die Seite auf dem Handy nicht?')}</b><p>${escH(d.notfalls)}</p></div>` : ''}</div>` : '';
  const geraet = d.geraet ? `<details class="uw-mehr" data-uw-geraet${geraetOffen ? ' open' : ''}>
      <summary>${CHEV}${tr('Neues Handy von unterwegs anmelden')}</summary>
      <p>${tr('Handys, die schon einmal zu Hause angemeldet waren, brauchen das nicht. Für jemanden ohne Profil nimm eine Einladung.')}</p>
      <p>${tr('Auf dem neuen Handy die Bobcine-App installieren (ab Version 0.1.72) und diesen Code scannen. Im Browser geht es nicht: Er warnt vor dem Zertifikat deines Servers.')}</p>
      ${qr(d.geraet, tr('Code für ein neues Handy'))}
      <button type="button" class="btn btn-pill btn-pill--fill" data-kopieren="${escH(d.geraet.link)}" data-kopiert="${escH(tr('Link kopiert'))}">${tr('Link kopieren')}</button></details>` : '';
  return `<div class="row uw-stand" data-ampel="${escH(d.ampel)}"><span class="uw-zeichen">${svg(ZEICHEN[d.ampel] || ZEICHEN.gelb, 26)}</span>
      <div><div class="uw-titel">${escH(d.titel)}</div>
        ${d.text ? `<p>${escH(d.text)}${d.zuletzt ? ' ' + escH(tr('Zuletzt von unterwegs gesehen: {tag}.', { tag: tag(d.zuletzt) })) : ''}</p>` : ''}${d.schritt ? `<p class="uw-schritt">${escH(d.schritt)}</p>` : ''}
        ${adresse}${test}${geraet}${knopf}</div></div>`;
}

/* Der Name des Anschlusses. Steht er in BOBCINE_HOSTS, ist nichts
 * einzutippen; funktioniert alles, stört das Feld nur. */
function nameFeld(d) {
  if (!d.an || d.nameFest || d.ampel === 'gruen' || laeuft) return '';
  return `<form id="uwform" class="row uw-name">
      <label for="uwname">${tr('Name deines Anschlusses')}</label>
      <input id="uwname" name="name" maxlength="300" autocomplete="off" autocapitalize="off" spellcheck="false" inputmode="url"
        value="${escH(d.name || '')}" placeholder="name.synology.me">
      <button class="btn btn-pill btn-pill--fill" type="submit">${tr('Speichern')}</button></form>`;
}

function inhalt(f, besitzer, andere) {
  const d = f.direkt;
  // Beim Schalten zeigt der Schalter schon, wohin er geht.
  const an = ziel ?? d.an;
  return `<div class="group group--inset">
      <div class="row uw-kopf"><span class="t-body" id="uw-schalter">${tr('Von unterwegs schauen')}</span>
        ${besitzer ? `<button class="switch" role="switch" aria-checked="${!!an}" aria-labelledby="uw-schalter" data-uw-schalter${laeuft ? ' disabled' : ''}><i></i></button>`
          : `<span class="c-2">${d.an ? tr('Ein') : tr('Aus')}</span>`}</div>
      ${besitzer ? nameFeld(d) : ''}${ampel(d, besitzer)}
    </div>
    <details class="uw-andere" data-uw-andere${andereOffen ? ' open' : ''}><summary>${CHEV}${tr('Andere Wege: Vermittler, Reverse-Proxy')}</summary>${andere}</details>`;
}

/* Der ganze Abschnitt. andere: das HTML der übrigen Wege (app.js). */
export function unterwegsGruppe(f, besitzer, andere) {
  wachen();
  return `<section class="uw" id="uw-gruppe" style="margin-bottom:24px" aria-live="polite">${inhalt(f, besitzer, andere(f))}</section>`;
}

let bauen = null; // aus app.js: zeichnet nur diesen Abschnitt neu
export function unterwegsEinrichten(f) { bauen = f; }

// Wer gerade tippt, soll sein Feld behalten.
const tippt = () => !!document.activeElement?.closest?.('#uw-gruppe') && document.activeElement.tagName === 'INPUT';

function neuZeichnen() {
  const alt = document.getElementById('uw-gruppe');
  if (!alt || tippt()) return;
  const fokus = alt.contains(document.activeElement) ? [...document.activeElement.attributes].find(a => a.name.startsWith('data-uw-'))?.name : '';
  alt.outerHTML = bauen();
  if (fokus) document.querySelector(`#uw-gruppe [${fokus}]`)?.focus();
}

function wachen() {
  if (wecker) return;
  wecker = setInterval(async () => {
    const S = U.S;
    if (S?.view !== 'admin') { clearInterval(wecker); wecker = 0; return; }
    if (document.hidden || laeuft || tippt() || S.data?.fern?.direkt?.ampel !== 'gelb') return;
    const neu = await api.adminRemote().catch(() => null);
    // Erst merken, wenn es auch zu sehen ist: Sonst gälte der neue Stand als
    // schon gezeichnet, und die Ampel bliebe stehen.
    if (!neu || laeuft || tippt() || U.S.view !== 'admin' || !U.S.data) return;
    if (JSON.stringify(neu) === JSON.stringify(U.S.data.fern)) return;
    U.S.data.fern = neu;
    neuZeichnen();
  }, 4000);
}

async function schalten(text, tun, nach = null) {
  laeuft = text;
  ziel = nach;
  neuZeichnen();
  try {
    await tun();
  } catch (err) {
    if (!err?.abgebrochen) U.toast(err.message);
  } finally {
    laeuft = '';
    ziel = null;
    if (U.S.view === 'admin' && U.S.data) {
      U.S.data.fern = await api.adminRemote().catch(() => U.S.data.fern);
      neuZeichnen();
    }
  }
}

/* Klicks in diesem Abschnitt. true: erledigt. */
export function unterwegsKlick(e, frage) {
  const knopf = e.target.closest?.('[data-uw-schalter],[data-uw-pruefen]');
  if (!knopf || laeuft) return !!knopf;
  e.preventDefault();
  if (knopf.hasAttribute('data-uw-pruefen')) {
    schalten(tr('Wird geprüft …'), () => api.adminFernPruefen());
    return true;
  }
  if (!U.S.data?.fern?.direkt?.an) {
    schalten(tr('Wird eingeschaltet …'), () => api.adminFernDirekt({ an: true }), true);
    return true;
  }
  (async () => {
    if (!await frage(tr('Von unterwegs schauen ausschalten?'), tr('Bobcine lässt dann niemanden mehr direkt aus dem Internet herein. Filme, die gerade unterwegs laufen, hören auf.'), tr('Ausschalten'))) return;
    schalten(tr('Wird ausgeschaltet …'), () => api.adminFernDirekt({ an: false }), false);
  })();
  return true;
}

export function unterwegsFormular(form) {
  if (form.id !== 'uwform') return false;
  const name = form.name.value.trim();
  form.querySelector('input')?.blur();
  schalten(tr('Wird geprüft …'), () => api.adminFernDirekt({ an: true, name }));
  return true;
}

if (typeof document !== 'undefined') document.addEventListener('toggle', e => {
  if (e.target.matches?.('[data-uw-andere]')) andereOffen = e.target.open;
  if (e.target.matches?.('[data-uw-geraet]')) geraetOffen = e.target.open;
}, true);
