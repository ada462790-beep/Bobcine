// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

/* Chromecast im Browser (Google Cast Web Sender).
 *
 * Wie in der Android-App (android/app/…/Cast.kt): der Standard-Empfänger
 * von Google (Default Media Receiver). Ein eigener Empfänger bräuchte eine
 * Anmeldung bei Google und einen Server im Internet. Der Chromecast holt
 * den Film selbst beim Server — mit dem Medienschlüssel in der Adresse,
 * nie mit dem Token. Für diese Adressen erlaubt der Server CORS
 * (castStrom in internal/api/api.go).
 *
 * Datenschutz: Das Cast-Programm kommt von Google (www.gstatic.com) und
 * steht nicht im Quelltext von Bobcine. Darum:
 *  - Aus, bis jemand es unter „Einstellungen › Wiedergabe" für diesen
 *    Browser einschaltet (localStorage, nicht fürs Profil).
 *  - Auch dann lädt nichts von Google, bis jemand im Player auf das
 *    Cast-Symbol drückt. Vorher fragt die Seite nicht einmal nach Geräten.
 *  - Nur in Chrome (und Chromium-Browsern), nicht in der Windows-App:
 *    Firefox und Safari können kein Google Cast, die Windows-App spielt
 *    mit mpv.
 * Die Ausnahme in der Content-Security-Policy (web.go) erlaubt genau die
 * Pfade des Cast-Programms auf www.gstatic.com, sonst nichts; ein Test
 * (cast_csp_test.go) passt darauf auf, dass nur diese Datei Google lädt.
 *
 * Was Google und der Chromecast sehen: siehe DATENSCHUTZ.md, „Chromecast". */

import { api } from './api.js';
import { tr } from './sprache.js';
import { escH } from './fenster.js';

// Schlüssel aus der Zeit, als Bobcine Bobine hiess — bleibt, damit die
// Einstellung nach der Umbenennung erhalten ist (wie die lumen.*-Schlüssel).
const MERKER = 'bobine.chromecast';
// Der offizielle Lader des Web-Senders. Er holt cast_framework.js von
// www.gstatic.com/cast/sdk/libs/sender/ nach (in der CSP freigegeben).
const SDK = 'https://www.gstatic.com/cv/js/sender/v1/cast_sender.js?loadCastFramework=1';
// Was der Default Media Receiver sicher kann (wie DeviceProfile.chromecast
// im bobcine-core): H.264 bis 1080p, AAC und MP3, als HLS. Neuere Geräte
// können mehr — welches dran ist, sagt die Sitzung nicht verlässlich.
const FAEHIG = { codecs: 'h264', containers: 'mp4,hls', audio: 'aac,mp3', maxHeight: '1080', hdr: '0' };

/* ---------------------------------------------------------------- Einstellung */

// Chrome oder ein anderer Chromium-Browser — nicht die Windows-App
// (WebView2 hat auch window.chrome) und nicht Chrome auf iOS (WebKit,
// kein Cast).
export function castMoeglich() {
  if (window.lumenDesktop) return false;
  const ua = navigator.userAgent || '';
  return !!window.chrome && /Chrome\//.test(ua) && !/CriOS|EdgiOS/.test(ua);
}
export function castEin() {
  try { return castMoeglich() && localStorage.getItem(MERKER) === '1'; } catch { return false; }
}
function castSetzen(an) {
  try { if (an) localStorage.setItem(MERKER, '1'); else localStorage.removeItem(MERKER); } catch {}
}

/* Die Zeile unter „Einstellungen › Wiedergabe" und ihr Fusstext. */
export function castZeile() {
  if (!castMoeglich()) return '';
  const an = castEin(), label = tr('Chromecast im Browser');
  return `<div class="row" style="min-height:50px"><span class="t-body" style="flex:1">${escH(label)}</span>
    <button class="switch" role="switch" aria-checked="${an}" data-cast="einstellung" aria-label="${escH(label)}"><i></i></button></div>`;
}
export function castFuss() {
  if (!castMoeglich()) return '';
  return tr('Chromecast gilt für diesen Browser. Erst wenn du im Player auf das Cast-Symbol drückst, lädt Chrome dafür ein Programm von Google (gstatic.com) — Google sieht dabei deine IP-Adresse, der Chromecast den Titel.');
}

/* ---------------------------------------------------------------- Player-Knopf */

const SYMBOL = '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'
  + '<path d="M2 16.1A5 5 0 0 1 5.9 20M2 12.05A9 9 0 0 1 9.95 20M2 8V6a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-6"/><path d="M2 20h.01"/></svg>';

/* Der Knopf in der Leiste des Players — leer, wenn Cast aus ist. */
export function castKnopf(p) {
  if (!castEin() || !p || p.mpv) return '';
  const an = !!laufend;
  return `<button class="btn btn-round sm glass glass--clear pl-knopf${an ? ' pl-knopf--an' : ''}" data-cast="start"
    aria-label="${escH(tr('Auf Chromecast abspielen'))}" title="${escH(tr('Auf Chromecast abspielen'))}">${SYMBOL}</button>`;
}

/* ---------------------------------------------------------------- Klicks
 *
 * hilfe kommt aus app.js: { p (S.playing), video, unterwegs, meldung(text),
 * hierWeiter(fileId, sek), neuZeichnen() }. */
export async function castKlick(art, hilfe) {
  if (art === 'einstellung') {
    const an = !castEin();
    castSetzen(an);
    if (!an && laufend) beenden(true);
    hilfe.meldung(an ? tr('Chromecast an – das Cast-Symbol steht jetzt im Player') : tr('Chromecast aus'));
    hilfe.neuZeichnen();
    return;
  }
  if (art === 'start') return starten(hilfe);
}

/* ---------------------------------------------------------------- Adresse
 *
 * Der Chromecast braucht eine Adresse, die *er* erreicht. Er kennt keine
 * Namen wie „nas.local" — und der Browser kann sie nicht für ihn
 * auflösen. Also: eine IP-Adresse im Heimnetz, oder https mit einem
 * richtigen Namen und gültigem Zertifikat (zu Hause, nicht über den
 * Vermittler). */
function istHeimIPv4(h) {
  const t = h.split('.');
  if (t.length !== 4 || !t.every(x => /^\d{1,3}$/.test(x) && Number(x) <= 255)) return false;
  const [a, b] = t.map(Number);
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254);
}
function basisFuer(unterwegs) {
  if (unterwegs) return { grund: tr('Von unterwegs geht Chromecast nicht – der Chromecast erreicht den Server nur im Heimnetz.') };
  const { protocol, hostname, origin } = location;
  if (istHeimIPv4(hostname)) return { basis: origin };
  if (protocol === 'https:' && hostname.includes('.') && !/\.(local|lan|home|internal)$/i.test(hostname)) return { basis: origin };
  return { grund: tr('Der Chromecast findet den Server unter dieser Adresse nicht. Öffne Bobcine über die IP-Adresse im Heimnetz, etwa http://192.168.1.20:8097.') };
}

/* ---------------------------------------------------------------- SDK laden */

let sdkVersprechen = null;
function sdkLaden() {
  if (window.cast?.framework && window.chrome?.cast) return Promise.resolve(true);
  if (sdkVersprechen) return sdkVersprechen;
  sdkVersprechen = new Promise(fertig => {
    const zeit = setTimeout(() => fertig(false), 15000);
    window.__onGCastApiAvailable = ok => { clearTimeout(zeit); fertig(!!ok); };
    const s = document.createElement('script');
    s.src = SDK;
    s.async = true;
    s.referrerPolicy = 'no-referrer';
    s.onerror = () => { clearTimeout(zeit); fertig(false); };
    document.head.appendChild(s);
  }).then(ok => {
    if (!ok) { sdkVersprechen = null; return false; }
    const ctx = cast.framework.CastContext.getInstance();
    ctx.setOptions({
      receiverApplicationId: chrome.cast.media.DEFAULT_MEDIA_RECEIVER_APP_ID,
      // Nur Sitzungen dieser Seite übernehmen, nicht die eines anderen Tabs.
      autoJoinPolicy: chrome.cast.AutoJoinPolicy.ORIGIN_SCOPED,
    });
    ctx.addEventListener(cast.framework.CastContextEventType.SESSION_STATE_CHANGED, e => {
      if (e.sessionState === cast.framework.SessionState.SESSION_ENDED) beenden(false);
    });
    return true;
  });
  return sdkVersprechen;
}

/* ---------------------------------------------------------------- Abspielen */

// Was gerade auf dem Chromecast läuft (für Stand, Leiste und „Hier weiterschauen").
let laufend = null;

async function starten(hilfe) {
  const p = hilfe.p;
  if (!p) return;
  const ziel = basisFuer(hilfe.unterwegs);
  if (ziel.grund) return hilfe.meldung(ziel.grund);

  if (!await sdkLaden()) return hilfe.meldung(tr('Das Cast-Programm von Google konnte nicht geladen werden.'));
  const ctx = cast.framework.CastContext.getInstance();
  if (!ctx.getCurrentSession()) {
    try {
      await ctx.requestSession();
    } catch (e) {
      if (e === chrome.cast.ErrorCode.CANCEL) return;
      // Chrome öffnet die Geräteauswahl nur direkt nach einem Klick. Hat
      // das Laden zu lange gedauert, ist der Klick verbraucht.
      if (e === chrome.cast.ErrorCode.RECEIVER_UNAVAILABLE) return hilfe.meldung(tr('Kein Chromecast gefunden.'));
      return hilfe.meldung(tr('Bitte noch einmal auf das Cast-Symbol drücken.'));
    }
  }
  const sitzung = ctx.getCurrentSession();
  if (!sitzung) return;

  // Ab der Stelle, an der der Browser gerade steht — in der laufenden Datei.
  const ab = Math.max(0, (p.offset || 0) + (p.current || 0));
  try {
    await laden(sitzung, p, ziel.basis, ab);
  } catch {
    return hilfe.meldung(tr('Der Chromecast konnte den Titel nicht abspielen.'));
  }
  try { hilfe.video?.pause(); } catch {}
  verfolgen(p, sitzung, hilfe);
}

async function laden(sitzung, p, basis, ab) {
  // Ein eigener Schlüssel nur für diese eine Datei (HLS und Untertitel):
  // Die Adresse geht an Googles Empfänger und soll nicht die ganze
  // Mediathek öffnen. Er hält, solange der Chromecast Segmente holt.
  const { key } = await api.call(`/me/cast-key?${new URLSearchParams({ datei: p.fileId })}`);
  const q = new URLSearchParams(FAEHIG);
  const ton = (p.tracks || []).filter(t => t.kind === 'audio');
  const spur = p.spur >= 0 ? p.spur : (ton[0] ? ton[0].index : -1);
  if (spur >= 0) q.set('spur', String(spur));
  if (key) q.set('key', key);
  const id = encodeURIComponent(p.fileId);
  // Immer HLS: der Default Media Receiver kennt kein MKV, und HLS lässt
  // ihn springen. Passt die Datei, packt der Server nur um.
  const info = new chrome.cast.media.MediaInfo(`${basis}/api/v1/stream/${id}/hls/master.m3u8?${q}`, 'application/x-mpegURL');
  info.streamType = chrome.cast.media.StreamType.BUFFERED;
  const meta = p.kind === 'episode' ? new chrome.cast.media.TvShowMediaMetadata() : new chrome.cast.media.MovieMediaMetadata();
  // Nur der Titel — kein Bild, keine Beschreibung: so wenig wie nötig an
  // die Seite von Google.
  meta.title = p.title || '';
  if (p.kind === 'episode' && p.seriesTitle) meta.seriesTitle = p.seriesTitle;
  info.metadata = meta;

  // Der gewählte Text-Untertitel als WebVTT. Bild-Untertitel kann der
  // Empfänger nicht; die bleiben hier aus.
  const ut = p.untertitel == null ? null
    : (p.tracks || []).find(t => t.kind === 'subtitle' && !t.bitmap && t.index === p.untertitel);
  const anfrageSpuren = [];
  if (ut) {
    const t = new chrome.cast.media.Track(1, chrome.cast.media.TrackType.TEXT);
    t.trackContentId = `${basis}/api/v1/stream/${id}/subtitles/${encodeURIComponent(ut.index)}.vtt?${new URLSearchParams({ key })}`;
    t.trackContentType = 'text/vtt';
    t.subtype = chrome.cast.media.TextTrackType.SUBTITLES;
    t.name = ut.title || ut.language || '';
    if (ut.language && ut.language !== 'und') t.language = ut.language;
    info.tracks = [t];
    anfrageSpuren.push(1);
  }
  const dauer = p.duration || 0;
  const anfrage = new chrome.cast.media.LoadRequest(info);
  anfrage.autoplay = true;
  anfrage.currentTime = dauer > 0 && ab > dauer - 5 ? 0 : ab;
  if (anfrageSpuren.length) anfrage.activeTrackIds = anfrageSpuren;
  await sitzung.loadMedia(anfrage);
}

/* Den Stand melden, solange der Chromecast spielt — höchstens alle zehn
   Sekunden, wie in der Android-App. Und die Leiste zeigen. */
function verfolgen(p, sitzung, hilfe) {
  beenden(false);
  const spieler = new cast.framework.RemotePlayer();
  const steuerung = new cast.framework.RemotePlayerController(spieler);
  laufend = {
    itemId: p.itemId, fileId: p.fileId, title: p.title || '',
    vorher: p.teile ? p.vorher || 0 : 0,
    gesamt: p.gesamt || p.duration || 0,
    dauer: p.duration || 0,
    letzterTeil: !p.teile || p.teil >= p.teile.length - 1,
    creditsMs: p.creditsMs || 0,
    geraet: sitzung.getCastDevice()?.friendlyName || tr('Chromecast'),
    spieler, steuerung, gemeldet: 0, fertig: false, hilfe,
  };
  const L = laufend;
  const T = cast.framework.RemotePlayerEventType;
  steuerung.addEventListener(T.CURRENT_TIME_CHANGED, () => {
    if (laufend !== L) return;
    const sek = spieler.currentTime || 0;
    leisteZeit(sek);
    if (Date.now() - L.gemeldet >= 10000 && sek > 0) {
      L.gemeldet = Date.now();
      melden(L, sek);
    }
  });
  steuerung.addEventListener(T.IS_PAUSED_CHANGED, () => { if (laufend === L) leisteZeichnen(); });
  steuerung.addEventListener(T.PLAYER_STATE_CHANGED, () => {
    if (laufend !== L) return;
    const m = sitzung.getMediaSession?.();
    if (spieler.playerState === chrome.cast.media.PlayerState.IDLE && m?.idleReason === chrome.cast.media.IdleReason.FINISHED) {
      L.fertig = true;
      melden(L, L.dauer || spieler.duration || 0);
      beenden(false);
    }
  });
  leisteZeichnen();
  knopfStand();
}

// Der Knopf im Player zeigt, ob gerade gecastet wird. Der Player zeichnet
// sich nicht neu (render() bessert dort nur nach) — darum hier direkt.
function knopfStand() {
  document.querySelector('[data-cast="start"]')?.classList.toggle('pl-knopf--an', !!laufend);
}

function istGesehen(L, sek) {
  if (!L.letzterTeil) return false;
  const total = L.dauer || L.spieler.duration || 0;
  if (!total) return false;
  if (L.creditsMs && sek >= L.creditsMs / 1000) return true;
  return sek / total >= 0.9;
}
function melden(L, sek) {
  if (istGesehen(L, sek)) {
    api.standMelden(L.itemId, 0, 0, true).catch(() => {});
    return;
  }
  const ganz = L.gesamt || L.spieler.duration || 0;
  api.standMelden(L.itemId, (L.vorher + sek) * 1000, ganz * 1000).catch(() => {});
}

/* Schluss mit Cast. stoppen: auch den Chromecast anhalten (sonst läuft
   er weiter, und nur Bobcine hört auf zuzusehen). */
function beenden(stoppen) {
  const L = laufend;
  if (!L) return;
  laufend = null;
  if (!L.fertig && L.spieler.currentTime > 0) melden(L, L.spieler.currentTime);
  if (stoppen) { try { cast.framework.CastContext.getInstance().endCurrentSession(true); } catch {} }
  document.getElementById('cast-leiste')?.remove();
  knopfStand();
}

/* ---------------------------------------------------------------- Leiste
 *
 * Solange etwas auf dem Chromecast läuft: was, wo, Pause, „Hier
 * weiterschauen" und „Beenden". Eine eigene Leiste unten, damit app.js
 * davon nichts wissen muss. */
function zeit(s) {
  s = Math.max(0, Math.floor(s || 0));
  const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, x = String(s % 60).padStart(2, '0');
  return h ? `${h}:${String(m).padStart(2, '0')}:${x}` : `${m}:${x}`;
}
function leisteZeichnen() {
  const L = laufend;
  if (!L) return;
  let el = document.getElementById('cast-leiste');
  if (!el) {
    el = document.createElement('div');
    el.id = 'cast-leiste';
    el.className = 'surface glass glass--regular';
    el.setAttribute('role', 'region');
    el.setAttribute('aria-label', tr('Chromecast'));
    el.style.cssText = 'position:fixed;left:50%;bottom:calc(16px + env(safe-area-inset-bottom));transform:translateX(-50%);'
      + 'z-index:60;display:flex;align-items:center;gap:10px;flex-wrap:wrap;padding:10px 14px;border-radius:18px;max-width:calc(100% - 24px)';
    el.addEventListener('click', leisteKlick);
    document.body.appendChild(el);
  }
  const pausiert = !!L.spieler.isPaused;
  el.innerHTML = `${SYMBOL}
    <span style="min-width:0;flex:1 1 160px"><span class="t-body" style="display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${escH(L.title)}</span>
      <span class="t-caption c-2">${escH(tr('Läuft auf {geraet}', { geraet: L.geraet }))} · <span class="tnum" data-cast-zeit>${zeit(L.spieler.currentTime)}</span></span></span>
    <button class="btn btn-pill" data-cast-leiste="pause">${escH(pausiert ? tr('Abspielen') : tr('Pause'))}</button>
    <button class="btn btn-pill" data-cast-leiste="hier">${escH(tr('Hier weiterschauen'))}</button>
    <button class="btn btn-pill" data-cast-leiste="ende">${escH(tr('Beenden'))}</button>`;
}
function leisteZeit(sek) {
  const z = document.querySelector('#cast-leiste [data-cast-zeit]');
  if (z) z.textContent = zeit(sek);
}
function leisteKlick(e) {
  const n = e.target.closest('[data-cast-leiste]');
  const L = laufend;
  if (!n || !L) return;
  const art = n.dataset.castLeiste;
  if (art === 'pause') { L.steuerung.playOrPause(); return; }
  if (art === 'ende') { beenden(true); return; }
  if (art === 'hier') {
    const sek = L.spieler.currentTime || 0, fileId = L.fileId, hilfe = L.hilfe;
    beenden(true);
    hilfe.hierWeiter(fileId, sek);
  }
}
