// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

/* Gemeinsam schauen (Server: api/zusammen.go).
 *
 * Wer schaut, öffnet im Player „Gemeinsam schauen" und bekommt einen Code
 * aus sechs Ziffern. Andere geben ihn unter „Sitzung beitreten" ein (auf
 * der Suchseite) und schauen denselben Titel. Abspielen, Pause und Spulen
 * gehen über einen WebSocket an alle; jeder darf steuern, die letzte
 * Aktion beim Server gilt. Aus dem Stand des Servers (Stelle + Uhrzeit des
 * Servers) rechnet jedes Gerät, wo der Film sein müsste, und springt still
 * nach, wenn es mehr als eine Sekunde daneben liegt.
 *
 * app.js braucht davon nur ein paar Andockstellen: den Knopf im Player
 * (zusammenKnopf), das Video (zusammenVideo), Sprünge (zusammenSprung),
 * das Schliessen (zusammenPlayerZu), den Knopf auf der Suchseite und den
 * Schalter in der Verwaltung. Alles andere steht hier. Gilt auch für die
 * Windows-App: deren mpv-Player gibt sich als <video> aus. */

import { api } from './api.js';
import { tr } from './sprache.js';
import { escH, fenster, meldung, fehlerText, beschaeftigt } from './fenster.js';

// Abweichung, ab der nachgesprungen wird, und Pausen dazwischen.
const DRIFT_SEK = 1;
const DRIFT_RUHE_MS = 5000;
const PING_MS = 25000;
const ZEICHEN = '<circle cx="9" cy="8" r="3.2"/><circle cx="16.5" cy="9.5" r="2.6"/><path d="M3.5 19c.6-3.2 2.9-5 5.5-5s4.9 1.8 5.5 5"/><path d="M14.5 14.3c.6-.2 1.3-.3 2-.3 2.2 0 4 1.5 4.5 4.3"/>';

// Ob es die Funktion auf diesem Server gibt (GET /zusammen); null = noch nicht gefragt.
export const zusammenStand = { an: null };
let anFrage = null;

// Die laufende Sitzung dieses Geräts.
let z = null;
// app.js: Zugriff auf Player und Zustand (zusammenAnbinden).
let A = null;

export function zusammenAnbinden(steuerung) { A = steuerung; }

function anLaden() {
  if (anFrage) return anFrage;
  anFrage = api.call('/zusammen').then(d => { zusammenStand.an = !!d?.an; }, () => { zusammenStand.an = false; })
    .finally(() => { setTimeout(() => { anFrage = null; }, 60000); });
  return anFrage;
}

const codeText = c => (c || '').replace(/^(\d{3})(\d{3})$/, '$1 $2');

/* ---------------------------------------------------------------- Knöpfe */

/* Der Knopf im Player, neben Tempo und Bild im Bild. */
export function zusammenKnopf(p) {
  if (!p || p.kind === 'extra') return '';
  if (zusammenStand.an === null) {
    anLaden().then(() => { if (A?.S?.playing === p) knopfAuffrischen(); });
    return '';
  }
  if (!zusammenStand.an && !z) return '';
  const aktiv = !!z && z.itemId === p.itemId;
  const n = aktiv ? z.teilnehmer.length : 0;
  return `<button class="btn btn-round sm glass glass--clear pl-knopf${aktiv ? ' pl-knopf--an' : ''}" data-zusammen
      aria-label="${escH(aktiv ? tr('Gemeinsam schauen: {n} dabei', { n }) : tr('Gemeinsam schauen'))}" title="${escH(tr('Gemeinsam schauen'))}">
      <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ZEICHEN}</svg></button>`;
}

/* „Sitzung beitreten" — auf der Suchseite. */
export function zusammenBeitretenKnopf() {
  if (zusammenStand.an === null) {
    // Ohne neu zu zeichnen: Das Suchfeld behält Fokus und Eingabe.
    anLaden().then(() => {
      const leer = document.querySelector('#suchtreffer > .leer');
      if (A?.S?.view === 'search' && leer && !document.querySelector('[data-zusammen-beitreten]'))
        leer.insertAdjacentHTML('beforeend', `<div class="leer-aktion">${zusammenBeitretenKnopf()}</div>`);
    });
    return '';
  }
  if (!zusammenStand.an) return '';
  return `<button type="button" class="btn btn-pill btn-pill--fill" data-zusammen-beitreten style="height:40px;gap:6px">
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ZEICHEN}</svg>
      ${tr('Sitzung beitreten')}</button>`;
}

/* Verwaltung: der Schalter (nur Besitzer und Vollzugriff, am Schreibtisch). */
let verwaltung = null;
export function zusammenVerwaltung() {
  if (!verwaltung) {
    verwaltung = { an: null };
    api.call('/admin/zusammen').then(d => { verwaltung = d || { an: true }; if (A?.S?.view === 'admin') A.neuZeichnen(); },
      () => { verwaltung = null; });
  }
  if (verwaltung.an === null) return '';
  return `<section style="margin-bottom:24px"><div class="section-h">${tr('Gemeinsam schauen')}</div>
    <div class="group group--inset"><div class="row" style="min-height:50px">
      <span class="t-body" style="flex:1" id="zs-schalter">${tr('Gemeinsam schauen erlauben')}</span>
      <button type="button" class="switch" role="switch" aria-checked="${!!verwaltung.an}" data-zusammen-schalter aria-labelledby="zs-schalter"><i></i></button></div></div>
    <p class="t-caption c-2" style="margin:8px 16px 0">${escH(tr('Mit einem Code schauen mehrere Profile denselben Titel gleichzeitig. Bobine merkt sich danach nichts davon. Ausschalten beendet laufende Sitzungen.'))}</p></section>`;
}

/* Den Knopf im Player nachbessern, ohne den Player neu zu zeichnen (das
   lüde das Video neu). */
function knopfAuffrischen() {
  const p = A?.S?.playing;
  if (!p || A.S.view !== 'player') return;
  const html = zusammenKnopf(p);
  const alt = document.querySelector('[data-zusammen]');
  if (alt) { if (alt.outerHTML !== html) alt.outerHTML = html; return; }
  if (html) document.querySelector('.pl-knopf--tempo')?.insertAdjacentHTML('beforebegin', html);
}

/* ---------------------------------------------------------------- Sitzung */

function senden(nachricht) {
  if (z?.ws?.readyState !== WebSocket.OPEN) return;
  z.ws.send(JSON.stringify(nachricht));
  if (nachricht.positionMs !== undefined) z.gesendetBis = Date.now() + 1000;
}

function verbinden(ticket) {
  const s = z;
  if (!s) return;
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const ws = new WebSocket(`${proto}//${location.host}/api/v1/zusammen/verbindung?ticket=${encodeURIComponent(ticket)}`);
  s.ws = ws;
  ws.onopen = () => { s.versuche = 0; };
  ws.onmessage = e => {
    if (z !== s) return;
    let m;
    try { m = JSON.parse(e.data); } catch { return; }
    if (m.jetztMs) s.versatz = m.jetztMs - Date.now();
    switch (m.art) {
      case 'stand': s.stand = m.stand; anwenden(); break;
      case 'teilnehmer': s.teilnehmer = m.teilnehmer || []; tafelZeichnen(); knopfAuffrischen(); break;
      case 'code': s.code = m.code; s.bisMs = m.bisMs; tafelZeichnen(); break;
      case 'ende': beendet(m.grund); break;
    }
  };
  ws.onclose = () => {
    if (z !== s || s.ws !== ws) return;
    // Kurz weg (Netzwechsel): mit einem neuen Ticket zurück. Der Server
    // wartet eine Minute.
    if (++s.versuche > 6) return beendet('verbindung');
    setTimeout(async () => {
      if (z !== s) return;
      try {
        const d = await api.call('/zusammen/ticket', { method: 'POST', body: { sitzung: s.sitzung } });
        if (z === s) verbinden(d.ticket);
      } catch { if (z === s) beendet('vorbei'); }
    }, 1500 * s.versuche);
  };
}

function starten(d, gastgeber) {
  verlassen(false);
  z = { sitzung: d.sitzung, itemId: d.itemId, gastgeber, code: d.code || '', bisMs: d.bisMs || 0,
    stand: d.stand || null, teilnehmer: [], versatz: (d.jetztMs || Date.now()) - Date.now(),
    ruheBis: 0, gesendetBis: 0, letzterSprung: 0, versuche: 0, ws: null, ping: null, drift: null };
  const s = z;
  verbinden(d.ticket);
  s.ping = setInterval(() => senden({ art: 'ping' }), PING_MS);
  s.drift = setInterval(() => { if (z === s) anwenden(true); }, 2000);
}

/* Die Sitzung verlassen — als Gastgeber beendet das sie für alle. */
function verlassen(melden = true) {
  const s = z;
  if (!s) return;
  if (melden) senden({ art: 'ende' });
  z = null;
  clearInterval(s.ping);
  clearInterval(s.drift);
  try { s.ws?.close(1000); } catch {}
  tafel?.close();
  knopfAuffrischen();
}

function beendet(grund) {
  if (!z) return;
  const warGast = !z.gastgeber;
  verlassen(false);
  A?.toast(grund === 'aus' ? tr('Gemeinsam schauen wurde ausgeschaltet.')
    : grund === 'gastgeber' && warGast ? tr('Die Sitzung ist beendet: Wer sie gestartet hat, schaut nicht mehr.')
    : tr('Die gemeinsame Sitzung ist beendet.'));
}

/* Wo der Film laut Server jetzt steht, in Sekunden. */
function sollPosition(st) {
  const laeuft = st.pausiert ? 0 : Math.max(0, Date.now() + (z?.versatz || 0) - st.zeitMs);
  return (st.positionMs + laeuft) / 1000;
}

/* Den Stand des Servers auf den eigenen Player übertragen. nurDrift: der
   regelmässige Blick, ob der Film noch mitläuft. */
function anwenden(nurDrift = false) {
  const s = z, p = A?.S?.playing, v = document.getElementById('v');
  if (!s?.stand || !p || p.itemId !== s.itemId || !v || A.S.view !== 'player') return;
  // Eben selbst gesendet: Der neue Stand ist unterwegs, der alte gilt nicht mehr.
  if (nurDrift && (p.loading || s.stand.pausiert || v.paused || Date.now() < s.gesendetBis)) return;
  const soll = sollPosition(s.stand);
  const springen = Math.abs(soll - A.filmPos()) > DRIFT_SEK && (!nurDrift || Date.now() - s.letzterSprung > DRIFT_RUHE_MS);
  const anhalten = s.stand.pausiert && !v.paused;
  const spielen = !s.stand.pausiert && v.paused;
  if (!springen && !anhalten && !spielen) return;
  // Eigene Ereignisse, die das hier auslöst, nicht wieder senden.
  s.ruheBis = Date.now() + 1500;
  if (springen) {
    s.letzterSprung = Date.now();
    s.selbst = true;
    try { A.springen(soll); } finally { s.selbst = false; }
  }
  if (anhalten) v.pause();
  else if (spielen) v.play().catch(() => {});
}

/* ---------------------------------------------------------------- Andockstellen */

/* Nach dem Aufbau des Players: Abspielen und Pause mithören. */
export function zusammenVideo(v, p) {
  if (z && z.itemId !== p.itemId) {
    // Ein anderer Titel läuft: Die Sitzung gehört zum alten.
    verlassen(true);
    return;
  }
  let zeit = null;
  const gemeldet = () => {
    clearTimeout(zeit);
    // Kurz warten: Beim Neuladen des Stroms hält das Video manchmal für
    // einen Augenblick an — das ist keine Pause von jemandem.
    zeit = setTimeout(() => {
      const s = z;
      if (!s || A?.S?.playing !== p || p.itemId !== s.itemId || Date.now() < s.ruheBis || p.loading) return;
      const pausiert = v.paused;
      if (s.stand && s.stand.pausiert === pausiert) return;
      senden({ art: pausiert ? 'pause' : 'play', positionMs: Math.round(A.filmPos() * 1000) });
    }, 400);
  };
  v.addEventListener('play', gemeldet);
  v.addEventListener('pause', gemeldet);
  if (z) setTimeout(() => anwenden(), 300);
}

/* Ein Sprung im Player (Sekunden des ganzen Films). */
export function zusammenSprung(sek) {
  const s = z, p = A?.S?.playing;
  if (!s || s.selbst || !p || p.itemId !== s.itemId) return;
  s.ruheBis = Date.now() + 1500;
  senden({ art: 'seek', positionMs: Math.round(Math.max(0, sek) * 1000) });
}

/* Der Player schliesst. */
export function zusammenPlayerZu(p) {
  if (z && p && z.itemId === p.itemId) verlassen(true);
}

/* ---------------------------------------------------------------- Tafel im Player */

let tafel = null;

function tafelInhalt() {
  const s = z;
  if (!s) {
    return `<p class="t-body" style="margin:0 0 14px">${tr('Schaut zusammen, jeder an seinem Gerät: Abspielen, Pause und Spulen gelten für alle.')}</p>
      <div data-meldung hidden></div>
      <div class="fenster-fuss"><button class="btn btn-primary" style="height:40px" data-zs-starten data-laeuft="${escH(tr('Einen Moment …'))}">${tr('Code erzeugen')}</button></div>`;
  }
  const codeDa = s.gastgeber && s.code && s.bisMs > Date.now() + (s.versatz || 0);
  return `${s.gastgeber ? (codeDa
      ? `<p class="t-sub c-2" style="margin:0">${tr('Auf dem anderen Gerät unter „Sitzung beitreten“ eingeben:')}</p>
         <p class="tnum" style="font-size:2.6rem;font-weight:700;letter-spacing:.12em;margin:6px 0 4px" aria-label="${escH(s.code.split('').join(' '))}">${escH(codeText(s.code))}</p>
         <p class="t-caption c-2" style="margin:0 0 14px">${tr('Der Code gilt 15 Minuten.')}</p>`
      : `<p class="t-sub c-2" style="margin:0 0 10px">${tr('Der Code ist abgelaufen.')}</p>
         <button class="btn btn-pill btn-pill--fill" style="height:34px;margin-bottom:14px" data-zs-code>${tr('Neuen Code zeigen')}</button>`) : ''}
    <div class="section-h" style="padding-left:0">${tr('Dabei')}</div>
    <ul style="list-style:none;margin:0 0 16px;padding:0;display:grid;gap:6px">${s.teilnehmer.map(t => `
      <li class="t-body">${escH(t.name)}${t.gastgeber ? ` <span class="t-caption c-2">· ${tr('hat gestartet')}</span>` : ''}${t.ich ? ` <span class="t-caption c-2">· ${tr('du')}</span>` : ''}</li>`).join('')
      || `<li class="t-sub c-2">${tr('Verbindet …')}</li>`}</ul>
    <div class="fenster-fuss"><button class="btn btn-pill" style="height:40px" data-zs-ende>${s.gastgeber ? tr('Sitzung beenden') : tr('Sitzung verlassen')}</button></div>`;
}

function tafelZeichnen() {
  if (tafel?.isConnected) tafel.inhalt.innerHTML = tafelInhalt();
}

function tafelOeffnen() {
  if (tafel?.isConnected) return;
  tafel = fenster({ titel: tr('Gemeinsam schauen'), zu: () => { tafel = null; } });
  tafelZeichnen();
  // Der Code ist abgelaufen oder läuft bald ab: einen frischen holen.
  if (z?.gastgeber) senden({ art: 'code' });
  tafel.addEventListener('click', async e => {
    const p = A?.S?.playing;
    if (e.target.closest('[data-zs-starten]') && p) {
      await beschaeftigt(e.target.closest('button'), async () => {
        try {
          const d = await api.call('/zusammen', { method: 'POST',
            body: { itemId: p.itemId, positionMs: Math.round(A.filmPos() * 1000), pausiert: !!p.paused } });
          starten(d, true);
          tafelZeichnen();
        } catch (err) { meldung(tafel, fehlerText(err)); }
      });
    } else if (e.target.closest('[data-zs-code]')) {
      senden({ art: 'code' });
    } else if (e.target.closest('[data-zs-ende]')) {
      verlassen(true);
    }
  });
}

/* ---------------------------------------------------------------- Beitreten */

function beitretenOeffnen() {
  const d = fenster({ titel: tr('Sitzung beitreten') });
  d.inhalt.innerHTML = `<form autocomplete="off" data-zs-form style="display:grid;gap:14px">
      <div class="ff"><div class="ff-kopf"><label for="zs-code">${tr('Code')}</label></div>
        <input id="zs-code" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" placeholder="123 456"
          class="tnum" style="font-size:1.6rem;letter-spacing:.1em;text-align:center" required></div>
      <p class="ff-hinweis" style="margin:-6px 0 0">${tr('Den Code zeigt das Gerät, auf dem der Film läuft, unter „Gemeinsam schauen“.')}</p>
      <div data-meldung hidden></div>
      <div class="fenster-fuss"><button class="btn btn-primary" style="height:40px" data-laeuft="${escH(tr('Einen Moment …'))}">${tr('Beitreten')}</button></div>
    </form>`;
  const feld = d.querySelector('#zs-code');
  feld.addEventListener('input', () => {
    const ziffern = feld.value.replace(/\D/g, '').slice(0, 6);
    feld.value = ziffern.length > 3 ? ziffern.slice(0, 3) + ' ' + ziffern.slice(3) : ziffern;
  });
  feld.focus();
  d.querySelector('form').addEventListener('submit', async e => {
    e.preventDefault();
    e.stopPropagation();
    const code = feld.value.replace(/\D/g, '');
    if (code.length !== 6) return meldung(d, tr('Der Code hat sechs Ziffern.'));
    await beschaeftigt(d.querySelector('.fenster-fuss button'), async () => {
      try {
        const antwort = await api.call('/zusammen/beitreten', { method: 'POST', body: { code } });
        d.close();
        starten(antwort, false);
        const st = antwort.stand || { positionMs: 0, pausiert: false, zeitMs: Date.now() };
        await A.starten(antwort.itemId, sollPosition(st), !!st.pausiert);
      } catch (err) { meldung(d, fehlerText(err)); }
    });
  });
}

/* ---------------------------------------------------------------- Klicks */

document.addEventListener('click', async e => {
  const t = e.target instanceof Element ? e.target : null;
  if (!t) return;
  if (t.closest('[data-zusammen]')) { e.preventDefault(); tafelOeffnen(); return; }
  if (t.closest('[data-zusammen-beitreten]')) { e.preventDefault(); beitretenOeffnen(); return; }
  const schalter = t.closest('[data-zusammen-schalter]');
  if (schalter) {
    e.preventDefault();
    const an = schalter.getAttribute('aria-checked') !== 'true';
    try {
      const d = await api.call('/admin/zusammen', { method: 'PUT', body: { an } });
      verwaltung = d;
      zusammenStand.an = !!d.an;
      schalter.setAttribute('aria-checked', String(!!d.an));
      A?.toast(d.an ? tr('Gemeinsam schauen ist eingeschaltet.') : tr('Gemeinsam schauen ist ausgeschaltet.'));
    } catch (err) { A?.toast(fehlerText(err)); }
  }
});
