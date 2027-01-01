// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Gemeinsam schauen (Server: api/zusammen.go).
 *
 * Wer schaut, öffnet im Player „Gemeinsam schauen" und bekommt einen Code
 * aus sechs Ziffern. Andere geben ihn unter „Sitzung beitreten" ein (auf
 * der Suchseite) und schauen denselben Titel. Abspielen, Pause und Spulen
 * gehen über einen WebSocket an alle; jeder darf steuern, die letzte
 * Aktion beim Server gilt. Aus dem Stand des Servers (Stelle + Uhrzeit des
 * Servers) rechnet jedes Gerät, wo der Film sein müsste, und gleicht sich
 * an: Pause und Abspielen immer, die Stelle mit einem stillen Sprung (wo
 * möglich im schon geladenen Teil, sonst mit einem neuen Strom) und kleine
 * Abweichungen mit einem um höchstens fünf Prozent anderen Tempo.
 *
 * Die Sitzung überdauert den Wechsel zum nächsten Titel: Startet hier die
 * nächste Folge („Nächste Folge", Folgen-Feld, automatisch am Ende), geht
 * „titel" an den Server, sobald ihr Strom steht — mit der Stelle und ob
 * angehalten. Der Server prüft die Rechte jedes Mitglieds; wer die Folge
 * nicht sehen darf, ist draussen (Grund „kein_zugriff"), alle anderen
 * öffnen sie (zusammenWechsel in app.js) und laufen gemeinsam weiter.
 *
 * app.js braucht davon nur ein paar Andockstellen: den Knopf im Player
 * (zusammenKnopf), das Video (zusammenVideo), Sprünge (zusammenSprung),
 * das Schliessen (zusammenPlayerZu), den Knopf auf der Suchseite und den
 * Schalter in der Verwaltung. Alles andere steht hier. Gilt auch für die
 * Windows-App: deren mpv-Player gibt sich als <video> aus. */

import { api } from './api.js';
import { tr } from './sprache.js';
import { escH, fenster, meldung, fehlerText, beschaeftigt } from './fenster.js';
import { plusAbzeichen } from './plus.js';

// Abweichung (Sekunden), ab der nachgesprungen wird — kurz nach einem
// Sprung etwas mehr, damit das Gerät nicht im Kreis springt.
const SPRUNG_SEK = 1;
const SPRUNG_SEK_DANACH = 2.5;
const SPRUNG_RUHE_MS = 3000;
// Ein Sprung, der einen neuen Strom braucht, höchstens so oft — und immer
// seltener, wenn es danach wieder nicht passte.
const LADEN_RUHE_MS = 8000;
// So viele Sekunden voraus zielt ein Gerät höchstens, dessen Strom lange
// lädt. Zielte es kürzer, käme es auf einer langsamen Leitung jedes Mal zu
// spät an und lüde ohne Ende neu.
const LADEN_HOECHSTENS = 30;
// Kleine Abweichungen holt das Tempo auf (höchstens ±5 %): ab TEMPO_AB,
// bis sie unter TEMPO_BIS liegt.
const TEMPO_AB = 0.3;
const TEMPO_BIS = 0.1;
const TEMPO_MAX = 0.05;
const BLICK_MS = 1000;
const PING_MS = 25000;
// So lange darf der Server auf ein „ping", eine Pause oder einen Sprung
// schweigen. Danach gilt die Verbindung als tot: Nach einem Netzwechsel
// (WLAN → mobil) merkt der Browser das sonst viele Minuten lang nicht.
// Auf einer vollen Leitung kommt eine Antwort auch einmal zehn Sekunden zu spät.
const ANTWORT_MS = 15000;
// So lange versucht ein Gerät, nach einem Abriss zurückzukommen. Ob es die
// Sitzung noch gibt, sagt der Server (404: vorbei).
const ZURUECK_MS = 5 * 60000;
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
      <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ZEICHEN}</svg>${aktiv ? '' : plusAbzeichen('zusammen', true)}</button>`;
}

/* „Sitzung beitreten" — auf der Suchseite. */
export function zusammenBeitretenKnopf() {
  if (zusammenStand.an === null) {
    // Ohne neu zu zeichnen: Das Suchfeld behält Fokus und Eingabe.
    anLaden().then(() => {
      if (A?.S?.view !== 'search' || document.querySelector('[data-zusammen-beitreten]')) return;
      // Unter „Zuletzt gesucht" und „Empfohlen" — oder unter der leeren Ansicht.
      const fuss = document.querySelector('#suchtreffer > .such-fuss'), leer = document.querySelector('#suchtreffer > .leer');
      if (fuss) fuss.insertAdjacentHTML('beforeend', zusammenBeitretenKnopf());
      else if (leer) leer.insertAdjacentHTML('beforeend', `<div class="leer-aktion">${zusammenBeitretenKnopf()}</div>`);
    });
    return '';
  }
  if (!zusammenStand.an) return '';
  return `<button type="button" class="btn btn-pill btn-pill--fill" data-zusammen-beitreten style="height:40px;gap:6px">
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ZEICHEN}</svg>
      ${tr('Sitzung beitreten')}${plusAbzeichen('zusammen', true)}</button>`;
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
  return `<section style="margin-bottom:24px"><div class="section-h">${tr('Gemeinsam schauen')}${plusAbzeichen('zusammen')}</div>
    <div class="group group--inset"><div class="row" style="min-height:50px">
      <span class="t-body" style="flex:1" id="zs-schalter">${tr('Gemeinsam schauen erlauben')}</span>
      <button type="button" class="switch" role="switch" aria-checked="${!!verwaltung.an}" data-zusammen-schalter aria-labelledby="zs-schalter"><i></i></button></div></div>
    <p class="t-caption c-2" style="margin:8px 16px 0">${escH(tr('Mit einem Code schauen mehrere Profile denselben Titel gleichzeitig. Bobcine merkt sich danach nichts davon. Ausschalten beendet laufende Sitzungen.'))}</p></section>`;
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
  const s = z;
  if (!s) return false;
  // Eigene Aktion: Bis die Antwort des Servers da ist, gilt sie schon hier
  // — sonst holte der nächste Abgleich den alten Stand zurück. Auch ohne
  // Verbindung: Anhalten muss immer gehen. Danach gilt wieder der Server.
  if (nachricht.positionMs !== undefined) {
    s.stand = { positionMs: nachricht.positionMs,
      pausiert: nachricht.art === 'pause' ? true : nachricht.art === 'play' ? false : !!s.stand?.pausiert,
      zeitMs: Date.now() + (s.versatz || 0) };
  }
  if (s.ws?.readyState !== WebSocket.OPEN) return false;
  s.ws.send(JSON.stringify(nachricht));
  if (['ping', 'play', 'pause', 'seek'].includes(nachricht.art)) antwortErwarten(s);
  return true;
}

/* Der Unterschied der Uhren. Jede Nachricht kommt mit der Verzögerung der
   Leitung an, und die schwankt: Lädt der Film auf einer langsamen Leitung,
   sind es schnell ein paar Sekunden. Verspätung macht den Wert nur kleiner
   — also gilt der grösste der letzten paar. Sonst liefe der Film hier um
   so viel hinterher, oder er spränge vor und zurück. */
function uhrStellen(s, ms) {
  s.uhren.push(ms);
  if (s.uhren.length > 12) s.uhren.shift();
  s.versatz = Math.max(...s.uhren);
}

/* Antwortet der Server nicht, ist die Verbindung tot: gleich eine neue. */
function antwortErwarten(s) {
  const ws = s.ws;
  // Zweimal gefragt: War die Seite selbst beschäftigt, liegt die Antwort
  // vielleicht schon bereit und kommt gleich nach diesem Zeitgeber dran.
  s.antwort ||= setTimeout(() => {
    s.antwort = setTimeout(() => { s.antwort = null; if (z === s && s.ws === ws) abgerissen(s, ws); }, 1000);
  }, ANTWORT_MS);
}

/* Die Verbindung ist weg (Netzwechsel, Server neu gestartet): mit einem
   neuen Ticket zurück. Der Server wartet auf den Gastgeber eine Minute. */
function abgerissen(s, ws) {
  if (z !== s || s.ws !== ws) return;
  s.ws = null;
  clearTimeout(s.antwort);
  s.antwort = null;
  try { ws?.close(); } catch {}
  s.wegSeit ||= Date.now();
  if (Date.now() - s.wegSeit > ZURUECK_MS) return beendet('verbindung');
  s.neuZeit = setTimeout(async () => {
    try {
      const d = await api.call('/zusammen/ticket', { method: 'POST', body: { sitzung: s.sitzung },
        signal: AbortSignal.timeout?.(10000) ?? null });
      if (z === s) verbinden(d.ticket);
    } catch (err) {
      if (z !== s) return;
      // Nur der Server weiss, ob die Sitzung vorbei ist. Ohne Netz: weiter.
      if (err?.status === 404 || err?.status === 401 || err?.status === 403) beendet('vorbei');
      else abgerissen(s, null);
    }
  }, Math.min(1000 * ++s.versuche, 5000));
}

// Wieder ein Netz oder ein anderes: nachsehen, ob die Verbindung noch trägt.
const netzPruefen = () => senden({ art: 'ping' });
addEventListener('online', netzPruefen);
navigator.connection?.addEventListener?.('change', netzPruefen);

function verbinden(ticket) {
  const s = z;
  if (!s) return;
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const ws = new WebSocket(`${proto}//${location.host}/api/v1/zusammen/verbindung?ticket=${encodeURIComponent(ticket)}`);
  s.ws = ws;
  s.frisch = true;
  ws.onmessage = e => {
    if (z !== s || s.ws !== ws) return;
    clearTimeout(s.antwort);
    s.antwort = null;
    s.versuche = s.wegSeit = 0;
    let m;
    try { m = JSON.parse(e.data); } catch { return; }
    if (m.jetztMs) uhrStellen(s, m.jetztMs - Date.now());
    switch (m.art) {
      case 'stand': {
        const frisch = s.frisch;
        s.frisch = false;
        if (m.itemId && m.itemId !== s.itemId) {
          // Der erste Stand nach einem Abriss: Die Sitzung schaut inzwischen
          // einen anderen Titel — oder unser Wechsel kam nicht an. Sonst ist
          // es ein Stand des vorigen Titels, während hier schon der nächste
          // startet, und gilt nicht mehr.
          if (frisch && s.titelNachricht) senden(s.titelNachricht);
          else if (frisch && !s.titelOffen) titelGekommen(s, m);
          break;
        }
        s.titelNachricht = null;
        // Ein echter Wechsel (Sprung, Pause) darf sofort einen neuen Strom laden.
        const alt = s.stand;
        if (!alt || !m.stand || alt.pausiert !== m.stand.pausiert || Math.abs(sollPosition(alt) - sollPosition(m.stand)) > 0.5) s.letztesLaden = 0;
        s.stand = m.stand;
        anwenden(!alt || alt.pausiert !== m.stand?.pausiert);
        break;
      }
      case 'titel': titelGekommen(s, m); break;
      case 'teilnehmer': s.teilnehmer = m.teilnehmer || []; tafelZeichnen(); knopfAuffrischen(); break;
      case 'code': s.code = m.code; s.bisMs = m.bisMs; tafelZeichnen(); break;
      case 'ende': beendet(m.grund); break;
    }
  };
  ws.onclose = () => abgerissen(s, ws);
  // Kommt der Handschlag nicht zustande, soll auch das nicht ewig dauern.
  antwortErwarten(s);
}

function starten(d, gastgeber) {
  verlassen(false);
  z = { sitzung: d.sitzung, itemId: d.itemId, gastgeber, code: d.code || '', bisMs: d.bisMs || 0,
    stand: d.stand || null, teilnehmer: [], uhren: [], versatz: 0,
    lokalBis: 0, andersSeit: 0, ruhigBis: 0, letztesLaden: 0, ladeStart: 0, ladeDauer: 1.5, vergebens: 0, tempoAn: false,
    sucht: false, warten: null, wartenZeit: null, versucht: null, sprung: null, titelOffen: false,
    versuche: 0, wegSeit: 0, antwort: null, neuZeit: null, frisch: true, titelNachricht: null, ws: null, ping: null, drift: null };
  const s = z;
  uhrStellen(s, (d.jetztMs || Date.now()) - Date.now());
  verbinden(d.ticket);
  s.ping = setInterval(() => senden({ art: 'ping' }), PING_MS);
  s.drift = setInterval(() => { if (z === s) anwenden(); }, BLICK_MS);
}

/* Die Sitzung verlassen — als Gastgeber beendet das sie für alle. */
function verlassen(melden = true) {
  const s = z;
  if (!s) return;
  if (melden) senden({ art: 'ende' });
  z = null;
  clearInterval(s.ping);
  clearInterval(s.drift);
  clearTimeout(s.wartenZeit);
  clearTimeout(s.sprung?.zeit);
  clearTimeout(s.antwort);
  clearTimeout(s.neuZeit);
  // Das angeglichene Tempo zurück auf das gewählte.
  if (s.tempoAn) tempoSetzen(s, 0);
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
    : grund === 'kein_zugriff' ? tr('Die Sitzung schaut jetzt einen Titel, den dein Profil nicht sehen darf. Du bist nicht mehr dabei.')
    : grund === 'titel_abgelehnt' ? tr('Wer die Sitzung gestartet hat, darf diesen Titel nicht sehen. Du schaust ihn allein weiter.')
    : tr('Die gemeinsame Sitzung ist beendet.'));
}

/* Die Sitzung schaut einen anderen Titel (der Server hat „titel"
   geschickt): ihn öffnen, an der Stelle der Sitzung. Ist er hier schon
   offen (dieses Gerät hat gewechselt), gilt nur der Stand. */
function titelGekommen(s, m) {
  if (!m.itemId) return;
  s.titelOffen = false;
  s.titelNachricht = null;
  s.itemId = m.itemId;
  s.stand = m.stand || { positionMs: 0, pausiert: false, zeitMs: Date.now() + (s.versatz || 0) };
  s.warten = null;
  s.letztesLaden = 0;
  s.versucht = null;
  clearTimeout(s.sprung?.zeit);
  s.sprung = null;
  knopfAuffrischen();
  if (A?.S?.playing?.itemId === s.itemId) { anwenden(); return; }
  s.ladeStart = Date.now();
  A?.wechseln(s.itemId, sollPosition(s.stand), !!s.stand.pausiert);
}

/* Wo der Film laut Server jetzt steht, in Sekunden. */
function sollPosition(st) {
  const laeuft = st.pausiert ? 0 : Math.max(0, Date.now() + (z?.versatz || 0) - st.zeitMs);
  return (st.positionMs + laeuft) / 1000;
}

/* Ob gerade ein neuer Strom anläuft. Was das Video dabei an Pause und
   Abspielen meldet, hat niemand gedrückt. mpv meldet keinen readyState. */
const laedtNeu = (p, v) => (p.mpv ? !!p.loading : v.readyState < 1);

const spielt = s => A?.S?.view === 'player' && A.S.playing && A.S.playing.itemId === s.itemId;

/* Das Tempo leicht anpassen (Abweichung um faktor, 0 = wie gewählt). */
function tempoSetzen(s, faktor) {
  const v = document.getElementById('v'), p = A?.S?.playing;
  if (!v || !p) return;
  const soll = Math.round((p.tempo || 1) * (1 + faktor) * 100) / 100;
  s.tempoAn = faktor !== 0;
  if (Math.abs(v.playbackRate - soll) > 0.001) v.playbackRate = soll;
}

/* Den Stand des Servers auf den eigenen Player übertragen. Läuft bei jedem
   neuen Stand, nach dem Laden eines Stroms und jede Sekunde. sofort: Jemand
   anders hat eben angehalten oder abgespielt. */
function anwenden(sofort) {
  const s = z, p = A?.S?.playing, v = document.getElementById('v');
  if (!s?.stand || !p || !v || !spielt(s)) return;
  const st = s.stand, jetzt = Date.now();
  if (s.sucht) return; // ein neuer Strom wird eben vorbereitet (neuLaden)
  const geladen = !laedtNeu(p, v) && !p.loading;
  // Am Ziel angehalten, bis der Film dort ankommt (neuLaden).
  if (s.warten && s.warten !== st) s.warten = null;
  if (s.warten) {
    if (!v.paused) v.pause();
    if (!geladen) return;
    const rest = A.filmPos() - sollPosition(st);
    clearTimeout(s.wartenZeit);
    if (rest > 0.04) { s.wartenZeit = setTimeout(anwenden, Math.min(rest * 1000, 15000)); return; }
    s.warten = null;
  }
  // Pause und Abspielen: immer angleichen — ausser eine eigene Änderung ist
  // eben unterwegs (zusammenVideo).
  if (jetzt >= s.lokalBis) {
    if (st.pausiert ? v.paused : !v.paused || v.ended) s.andersSeit = 0;
    else if (sofort || (s.andersSeit && jetzt - s.andersSeit >= 250)) {
      s.andersSeit = 0;
      if (st.pausiert) v.pause();
      else v.play().catch(() => {});
    } else {
      // Vielleicht drückte eben jemand hier, und das Ereignis dazu kommt
      // gleich (zusammenVideo): Sonst wäre die Pause sofort wieder weg.
      s.andersSeit ||= jetzt;
      setTimeout(anwenden, 300);
    }
  }
  // Die Stelle erst, wenn der Strom steht; canplay/playing rufen wieder.
  if (!geladen) return;
  const soll = sollPosition(st), d = soll - A.filmPos();
  const grenze = jetzt < s.ruhigBis ? SPRUNG_SEK_DANACH : SPRUNG_SEK;
  if (Math.abs(d) > grenze) {
    if (s.tempoAn) tempoSetzen(s, 0);
    if (A.imPuffer(soll)) {
      // Im schon geladenen Teil: ein stiller, genauer Sprung.
      s.ruhigBis = jetzt + SPRUNG_RUHE_MS;
      springen(s, soll);
    } else if (st.pausiert ? s.versucht !== st.positionMs : jetzt - s.letztesLaden > Math.max(s.ladeDauer * 1000, LADEN_RUHE_MS * 2 ** Math.min(3, Math.max(0, s.vergebens - 1)))) {
      neuLaden(s, p, st);
    }
    return;
  }
  s.vergebens = 0;
  // Kleine Abweichung: ein wenig schneller oder langsamer.
  if (st.pausiert || v.paused || Math.abs(d) < TEMPO_BIS) { if (s.tempoAn) tempoSetzen(s, 0); return; }
  if (s.tempoAn || Math.abs(d) >= TEMPO_AB) tempoSetzen(s, Math.max(-TEMPO_MAX, Math.min(TEMPO_MAX, d * 0.1)));
}

/* Die Stelle liegt ausserhalb des geladenen Teils: ein neuer Strom. Der
   beginnt beim Umpacken an einem Schlüsselbild. Läuft der Film, nimmt die
   App das erste Schlüsselbild nach der Stelle, die er nach dem Laden
   erreicht haben wird, lädt dort angehalten und spielt los, sobald die
   Zeit da ist (anwenden) — so stehen alle auf die Zehntelsekunde gleich.
   Pausiert: das nächstgelegene Schlüsselbild. */
async function neuLaden(s, p, st) {
  // Die Suche nach dem Schlüsselbild zählt zur Ladezeit: Auf einer langsamen
  // Leitung dauert auch sie Sekunden, und der Film liefe ihr davon.
  s.letztesLaden = s.ladeStart = Date.now();
  if (st.pausiert) s.versucht = st.positionMs;
  s.sucht = true;
  s.vergebens++;
  // Traf es schon einmal nicht, lieber etwas warten als wieder knapp zu spät.
  const vorlauf = s.vergebens > 1 ? s.ladeDauer * 1.3 + 0.5 : s.ladeDauer;
  let ziel;
  try {
    const wunsch = sollPosition(st) + (st.pausiert ? 0 : vorlauf + 0.3);
    // Zusammen gefragt: Auf einer vollen Leitung dauert jede Antwort Sekunden.
    const treffer = l => l.find(k => k >= wunsch - 0.05) ?? null;
    const erste = await Promise.all([0, 2, 4].map(g => A.einstieg(wunsch + g)));
    const davor = erste[0];
    const danach = treffer(erste) ?? treffer(await Promise.all([8, 12].map(g => A.einstieg(wunsch + g))));
    if (st.pausiert) ziel = danach !== null && danach - wunsch < wunsch - davor ? danach : davor;
    // Läuft der Film: knapp davor holt das Tempo auf, sonst am Ziel warten.
    else ziel = danach !== null && danach - wunsch <= 12 && wunsch - davor > 0.7 ? danach : davor;
  } finally { s.sucht = false; }
  if (z !== s || A?.S?.playing !== p) return;
  // Inzwischen ein neuer Stand: der gilt.
  if (s.stand !== st) { s.letztesLaden = s.ladeStart = 0; setTimeout(anwenden, 0); return; }
  // Angehalten laden (openStream richtet sich nach p.paused).
  p.paused = true;
  s.warten = st.pausiert ? null : st;
  const nochLaden = s.ladeDauer - (Date.now() - s.ladeStart) / 1000;
  if (!st.pausiert && ziel < sollPosition(st) + nochLaden) { p.paused = false; s.warten = null; }
  springen(s, ziel);
}

function springen(s, sek) {
  s.selbst = true;
  try { A.springen(Math.max(0, sek)); } finally { s.selbst = false; }
}

/* ---------------------------------------------------------------- Andockstellen */

/* Nach dem Aufbau des Players: Abspielen und Pause mithören. Was jemand
   hier drückt (Leertaste, Knopf, Medientaste), geht an alle. Was der
   Abgleich selbst auslöst, stimmt mit dem Stand überein und geht nicht
   hinaus. */
export function zusammenVideo(v, p) {
  if (z && z.itemId !== p.itemId) {
    // Ein anderer Titel startet hier (die nächste Folge): Die Sitzung geht
    // mit. Gemeldet wird, sobald sein Strom steht (geladen, unten) — dann
    // mit der Stelle, an der er wirklich beginnt. Ein Trailer oder Extra
    // nimmt die Sitzung nicht mit.
    if (p.kind !== 'movie' && p.kind !== 'episode') { verlassen(true); return; }
    z.itemId = p.itemId;
    z.titelOffen = true;
    z.stand = null;
    z.warten = null;
    z.sprung = null;
    knopfAuffrischen();
  }
  let zeit = null;
  const aktiv = () => (z && A?.S?.playing === p && p.itemId === z.itemId) ? z : null;
  const gemeldet = () => {
    const s = aktiv();
    // Am Ziel angehalten (anwenden): Das hat niemand gedrückt.
    if (!s || s.warten) return;
    if (!s.stand || v.paused === s.stand.pausiert) { clearTimeout(zeit); s.lokalBis = 0; return; }
    // Ende oder ein anlaufender Strom: Das hat niemand gedrückt.
    if (v.ended || laedtNeu(p, v)) return;
    s.lokalBis = Date.now() + 1500;
    clearTimeout(zeit);
    // Kurz warten: Ein neuer Strom meldet Pause und gleich wieder Abspielen.
    zeit = setTimeout(() => {
      const s2 = aktiv();
      if (s2 !== s) return;
      s.lokalBis = 0;
      if (!s.stand || s.warten || v.paused === s.stand.pausiert || v.ended || laedtNeu(p, v)) return;
      senden({ art: v.paused ? 'pause' : 'play', positionMs: Math.round(A.filmPos() * 1000) });
    }, 250);
  };
  v.addEventListener('play', gemeldet);
  v.addEventListener('pause', gemeldet);
  // Der Strom steht: den letzten Stand anwenden (auch einen, der während
  // des Ladens kam). Die Ladezeit merken, für den nächsten Sprung.
  const geladen = () => {
    const s = aktiv();
    if (!s) return;
    if (s.titelOffen) {
      if (laedtNeu(p, v) || p.loading) return;
      s.titelOffen = false;
      const pos = Math.round(A.filmPos() * 1000);
      // Gerade keine Verbindung: Der Wechsel geht hinaus, sobald sie wieder steht.
      s.titelNachricht = { art: 'titel', itemId: p.itemId, positionMs: pos, pausiert: v.paused };
      senden(s.titelNachricht);
      s.stand = { positionMs: pos, pausiert: v.paused, zeitMs: Date.now() + (s.versatz || 0) };
      return;
    }
    // Eigener Sprung mit neuem Strom: Der steht jetzt — die Stelle melden.
    if (s.sprung && (p.strom || 0) > s.sprung.strom && !laedtNeu(p, v) && !p.loading) sprungMelden(s, A.filmPos());
    if (s.ladeStart && !s.sucht) {
      s.ladeDauer = Math.max(0.5, Math.min(LADEN_HOECHSTENS, (Date.now() - s.ladeStart) / 1000 + 0.3));
      s.ladeStart = 0;
    }
    setTimeout(anwenden, 0);
  };
  for (const art of ['loadeddata', 'canplay', 'playing']) v.addEventListener(art, geladen);
  if (z) setTimeout(anwenden, 300);
}

/* Ein Sprung im Player (Sekunden des ganzen Films). */
export function zusammenSprung(sek) {
  const s = z, p = A?.S?.playing;
  if (!s || s.selbst || s.titelOffen || !p || p.itemId !== s.itemId) return;
  sek = Math.max(0, sek);
  s.ruhigBis = Date.now() + SPRUNG_RUHE_MS;
  s.warten = null;
  clearTimeout(s.sprung?.zeit);
  s.sprung = null;
  // Im geladenen Teil springt der Player genau dorthin: gleich melden.
  if (A.imPuffer(sek)) { senden({ art: 'seek', positionMs: Math.round(sek * 1000) }); return; }
  // Sonst lädt er einen neuen Strom, und der beginnt am Schlüsselbild davor.
  // Gemeldet wird, sobald er steht, mit der Stelle, an der er wirklich ist
  // (zusammenVideo) — dann laufen alle ab genau dort, auch wer sprang.
  // Bis dahin gilt hier schon die neue Stelle.
  s.stand = { ...(s.stand || {}), positionMs: Math.round(sek * 1000), zeitMs: Date.now() + (s.versatz || 0) };
  const sprung = { strom: p.strom || 0, sek };
  // Kommt der Strom nicht zustande: die gewünschte Stelle.
  sprung.zeit = setTimeout(() => { if (z === s && s.sprung === sprung) sprungMelden(s, sek); }, 10000);
  s.sprung = sprung;
}

function sprungMelden(s, sek) {
  clearTimeout(s.sprung?.zeit);
  s.sprung = null;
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
        if (z) z.ladeStart = Date.now();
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
