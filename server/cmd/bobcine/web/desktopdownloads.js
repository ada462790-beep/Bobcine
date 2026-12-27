// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Downloads in Bobcine für Windows (desktop/windows/downloads.go).
 *
 * Im Browser lädt der Knopf „Herunterladen" weiter die Datei selbst
 * (downloads.js). In der Windows-App übernimmt die App: Sie lädt im
 * Hintergrund, setzt nach einem Abbruch fort und spielt die Titel auch
 * ohne Server. Diese Seite bestellt nur und zeigt den Stand — welches
 * Profil fragt, stellt die App selbst fest.
 *
 * Die App meldet nur „es hat sich etwas geändert"; danach holt sich dieses
 * Modul die Liste und bessert die sichtbaren Teile nach (dlPatch). */

import { api, ApiError } from './api.js';
import { U, escH, fenster, meldung, beschaeftigt } from './fenster.js';
import { tr, sprache } from './sprache.js';
import { plusAbzeichen } from './plus.js';

const bruecke = () => window.lumenDesktop?.downloads;
/* Kann diese Hülle herunterladen? (Browser und ältere Fassungen: nein.) */
export const dlDa = () => typeof bruecke()?.liste === 'function';

export const dlStand = { liste: [], frei: 0, belegt: 0, erlaubt: true, geladen: false, fehler: '' };
let laeuft = null, nochmal = false, beiNeu = () => {};

/* Die Liste neu holen. Kommen Meldungen schneller als Antworten, reicht
   eine Nachfrage danach. */
export function dlLaden() {
  if (!dlDa()) return Promise.resolve();
  if (laeuft) { nochmal = true; return laeuft; }
  laeuft = bruecke().liste().then(uebernehmen, e => { dlStand.fehler = e?.code || 'unbekannt'; })
    .finally(() => { laeuft = null; if (nochmal) { nochmal = false; dlLaden(); } });
  return laeuft;
}
function uebernehmen(d) {
  if (!d || !Array.isArray(d.eintraege)) return;
  Object.assign(dlStand, { liste: d.eintraege, frei: d.frei || 0, belegt: d.belegt || 0, erlaubt: d.erlaubt !== false, geladen: true, fehler: '' });
  beiNeu();
}
/* Abgemeldet: Die Liste gehörte dem alten Profil. */
export function dlVergessen() { Object.assign(dlStand, { liste: [], frei: 0, belegt: 0, erlaubt: true, geladen: false, fehler: '' }); }
export function dlEinrichten(neu) {
  if (!dlDa()) return;
  beiNeu = neu;
  bruecke().beiAenderung(() => { if (U.S?.me) dlLaden(); });
}
const tun = (art, ids) => bruecke()[art](ids).then(uebernehmen, () => dlLaden());

export const dlVon = itemId => dlStand.liste.find(e => e.itemId === itemId) || null;
/* Der fertige Download zu einer Datei — dann spielt die App von der
   Platte. Eine kleinere Fassung nur, wenn man sie ausdrücklich von den
   Downloads aus startet; sonst ist das Original des Servers besser. */
export function dlFuerDatei(fileId, ausDownload = false) {
  return dlStand.liste.find(e => e.zustand === 'fertig' && !e.gesperrt && e.fileIds?.includes(fileId)
    && (ausDownload || e.stufe === 'original')) || null;
}
/* Nach „Konto löschen": die Dateien gehen mit. */
export const dlKontoWeg = () => (dlDa() ? bruecke().kontoWeg().catch(() => {}) : Promise.resolve());
/* Zur Seite der App: Ordner wählen, ohne Server schauen. */
export const dlSeiteDerApp = () => bruecke()?.seite().catch(() => {});

/* ---------------------------------------------------------------- Worte */

const gb = b => (U.groesse(b) || '0 MB').replace(' ', '\u00a0'); // sprache: fest
const anteil = e => (e.zustand === 'vorbereitung' ? (e.prozent || 0) : e.groesse > 0 ? Math.min(100, Math.floor(e.geladen / e.groesse * 100)) : 0);

function restZeit(e) {
  if (!(e.tempo > 0) || !(e.groesse > e.geladen)) return '';
  const min = Math.round((e.groesse - e.geladen) / e.tempo / 60);
  if (min < 1) return tr('noch knapp eine Minute');
  return min < 90 ? tr('noch etwa {n} Min.', { n: min }) : tr('noch etwa {n} Std.', { n: Math.round(min / 60) });
}

/* Warum etwas wartet oder scheiterte. Der Satz des Servers geht vor. */
function grundText(e) {
  if (e.grundText) return e.grundText;
  switch (e.grund) {
    case 'server_weg': return tr('Wartet auf die Verbindung zum Server');
    case 'kein_platz': return tr('Auf dem Laufwerk ist nicht genug Platz frei.');
    case 'datei_weg': return tr('Die Datei ist nicht mehr da.');
    case 'nicht_erlaubt': return tr('Für dein Profil ist das Herunterladen ausgeschaltet.');
    case 'bildschirmzeit': return tr('Wartet, bis wieder Bildschirmzeit ist');
    case 'zu_viele': return tr('Für heute sind es genug Downloads. Es geht von selbst weiter.');
    case 'ordner': return tr('In den Ordner lässt sich nicht schreiben.');
    case 'vorbereiten': return tr('Das Vorbereiten hat nicht geklappt.');
    default: return e.zustand === 'fehler' ? tr('Das Herunterladen hat nicht geklappt.') : tr('In der Warteschlange');
  }
}

export function dlText(e) {
  const menge = e.groesse > 0 ? tr('{geladen} von {gesamt}', { geladen: gb(e.geladen), gesamt: gb(e.groesse) }) : '';
  switch (e.zustand) {
    case 'laedt': return [menge, e.tempo > 0 ? `${gb(e.tempo)}/s` : '', restZeit(e)].filter(Boolean).join(' · '); // sprache: fest – Einheit
    case 'vorbereitung': return e.prozent > 0 ? tr('Der Server bereitet die Datei vor · {n} %', { n: e.prozent }) : tr('Der Server bereitet die Datei vor');
    case 'pause': return [tr('Angehalten'), menge].filter(Boolean).join(' · ');
    case 'fertig': return e.gesperrt ? tr('Dein Profil sieht diesen Titel nicht mehr.')
      : [e.stufe !== 'original' ? e.stufe : '', gb(e.groesse)].filter(Boolean).join(' · ');
    case 'fehler': return grundText(e);
    default: return [grundText(e).replace(/\.$/, e.geladen > 0 ? '' : '.'), e.geladen > 0 ? menge : ''].filter(Boolean).join(' · ');
  }
}

const kurz = e => (e.zustand === 'fertig' ? tr('Geladen') : e.zustand === 'fehler' ? tr('Fehlgeschlagen')
  : e.zustand === 'pause' ? tr('Angehalten') : e.zustand === 'wartet' ? tr('Wartet') : `${anteil(e)} %`);

/* ---------------------------------------------------------------- Knöpfe */

const PFAD = {
  laden: '<path d="M12 4v11M7 10.5l5 5 5-5M5 19.5h14"/>',
  // Geladen: der Pfeil im gefüllten Kreis, wie in den Apps — kein Haken, der heisst „Gesehen".
  fertig: '<circle cx="12" cy="12" r="9.4" fill="currentColor"/><path class="dl-innen" d="M12 7.3v8.6M8.5 12.6l3.5 3.5 3.5-3.5"/>',
  fehler: '<circle cx="12" cy="12" r="8.6"/><path d="M12 7.8v5M12 16.2v.01"/>',
  pause: '<path d="M9 6v12M15 6v12"/>', weiter: '<path d="M8.5 5.8v12.4l9.6-6.2z"/>',
  weg: '<path d="M4 7h16M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2M6 7l1 12a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-12"/>',
  zu: '<path d="M7 7l10 10M17 7L7 17"/>',
};
/* Der Ring um das Symbol, solange geladen wird. */
const RING = 2 * Math.PI * 10;
function symbol(e, s) {
  const art = !e ? 'laden' : e.zustand === 'fertig' ? 'fertig' : e.zustand === 'fehler' ? 'fehler' : e.zustand === 'pause' ? 'weiter' : '';
  if (art) return U.svg(PFAD[art], s, 2);
  const p = anteil(e);
  return `<svg class="dl-ring" width="${s + 6}" height="${s + 6}" viewBox="0 0 24 24" fill="none" stroke-width="2.4" aria-hidden="true">
    <circle cx="12" cy="12" r="10" stroke="currentColor" opacity=".25"/>
    <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-linecap="round" stroke-dasharray="${RING.toFixed(2)}" stroke-dashoffset="${(RING * (1 - p / 100)).toFixed(2)}" transform="rotate(-90 12 12)"/>
    <rect x="9" y="9" width="6" height="6" rx="1.2" fill="currentColor"/></svg>`;
}

/* Titelseite: der runde Knopf «Download» (dann Prozent, dann «Geladen»).
   info: die Antwort von /download/info. Darf das Profil nicht, steht der
   Knopf trotzdem da — ausgegraut, der Grund in einer Zeile darunter. */
export function dlKnopf(it, info, fileId = '') {
  if (!dlDa() || !['movie', 'episode'].includes(it.kind)) return '';
  return `<span class="dl-platz" data-dl-platz="${escH(it.id)}" data-dl-art="gross" data-dl-erlaubt="${info && !info.erlaubt ? 'nein' : 'ja'}" data-dl-datei="${escH(fileId)}">${knopfInnen(it.id, 'gross', !(info && !info.erlaubt), it.title)}</span>`;
}
/* In der Zeile einer Folge: nur das Symbol. */
export function dlFolgeKnopf(it) {
  if (!dlDa()) return '';
  return `<span class="dl-platz" data-dl-platz="${escH(it.id)}" data-dl-art="klein" data-dl-titel="${escH(it.title)}">${knopfInnen(it.id, 'klein', true, it.title)}</span>`;
}
function knopfInnen(itemId, art, erlaubt, titel = '') {
  const e = dlVon(itemId);
  const aus = !e && (!erlaubt || !dlStand.erlaubt);
  const wort = e ? kurz(e) : tr('Download');
  const sagt = aus ? tr('Für dein Profil ist das Herunterladen ausgeschaltet.')
    : e ? `${wort} – ${dlText(e)}` : tr('Auf diesen Computer herunterladen');
  const attr = `type="button" ${aus ? 'aria-disabled="true"' : ''} data-dl-knopf="${escH(itemId)}" title="${escH(sagt)}"`;
  if (art === 'klein') {
    return `<button class="btn btn-round sm folge-knopf dl-klein${e?.zustand === 'fertig' ? ' dl--da' : ''}" ${attr}
      aria-label="${escH(`${titel}: ${aus ? sagt : wort}`)}">${symbol(e, 16)}</button>`;
  }
  return `<button class="aktion${e?.zustand === 'fertig' ? ' dl--da' : ''}" ${attr}${aus ? ' aria-describedby="dl-grund"' : ''}>
      <span class="aktion-rund">${symbol(e, 18)}</span><span class="aktion-text">${escH(wort)}</span></button>${
    aus ? `<span class="dl-grund" id="dl-grund">${escH(sagt)}</span>` : ''}`;
}

/* „Staffel herunterladen" über den Folgen. */
export function dlStaffelKnopf(folgen) {
  if (!dlDa() || !folgen?.length) return '';
  const offen = folgen.filter(f => !dlVon(f.id)).length;
  const alleDa = !offen && folgen.every(f => dlVon(f.id)?.zustand === 'fertig');
  return `<button type="button" class="btn btn-pill btn-pill--fill" style="height:32px;font-size:.8125rem;gap:6px" data-dl-staffel${offen ? '' : ' disabled'}>
    ${U.svg(offen ? PFAD.laden : PFAD.fertig, 14, 2.2)}${offen ? tr('Staffel herunterladen') : alleDa ? tr('Staffel geladen') : tr('Staffel wird geladen')}</button>`;
}

/* ---------------------------------------------------------------- Bestellen */

async function bestellen(auftrag) {
  let r;
  try { r = await bruecke().laden(auftrag); }
  catch (e) {
    U.toast(e?.code === 'nicht_erreichbar' ? tr('Der Server ist nicht erreichbar.') : tr('Das Herunterladen hat nicht geklappt.'));
    return false;
  }
  await dlLaden();
  if (r.code) U.toast(r.text || (r.code === 'server_weg' ? tr('Der Server ist nicht erreichbar.') : tr('Für dein Profil ist das Herunterladen ausgeschaltet.')));
  else if (r.neu && !r.platz && r.frei) U.toast(tr('Auf dem Laufwerk wird es eng: {gb} sind noch frei.', { gb: gb(r.frei) }));
  else if (r.neu > 1) U.toast(tr('{n} Folgen werden heruntergeladen', { n: r.neu }));
  else if (r.neu) U.toast(tr('Wird heruntergeladen'));
  else U.toast(r.fehlt ? tr('Zu diesem Titel gibt es keine Datei.') : tr('Steht schon bei deinen Downloads'));
  return !r.code;
}

/* Qualität wählen: Original oder eine kleinere Fassung, die der Server
   vorbereitet. ids: ein Titel oder die Folgen einer Staffel. */
function wahlFenster({ titel, ids, datei }) {
  const viele = ids.length > 1;
  const stufen = datei?.stufen?.length ? datei.stufen : [{ id: 'original', groesse: datei?.groesse || 0 }];
  const original = stufen.find(s => s.id === 'original')?.groesse || datei?.groesse || 0;
  const mal = s => (original > 0 && s.id !== 'original' ? Math.min(s.groesse || 0, original) : s.groesse || 0) * ids.length;
  // Zuoberst wie in den Apps: „3 Folgen · etwa 10.8 GB" (folgt der Wahl), darunter der freie Platz.
  const umfang = s => [viele ? tr('{n} Folgen', { n: ids.length }) : '', s && mal(s) ? tr('etwa {gb}', { gb: gb(mal(s)) }) : ''].filter(Boolean).join(' · ');
  const d = fenster({ titel });
  const zeile = (name, wert, an, t, text) => `<label class="wahl-zeile">
      <input type="radio" name="${name}" value="${escH(wert)}" ${an ? 'checked' : ''}>
      <span style="flex:1;min-width:0"><b style="font-weight:600">${escH(t)}</b>
        ${text ? `<span style="display:block;font-size:.8125rem;color:var(--label-2)">${escH(text)}</span>` : ''}</span></label>`;
  d.inhalt.innerHTML = `
    <p class="t-sub c-2" style="margin:0 0 14px"><span data-umfang>${escH(umfang(stufen.find(s => s.id === 'original') || stufen[0]))}</span>${
      dlStand.frei ? `<br>${tr('Frei auf diesem Gerät: {gb}', { gb: gb(dlStand.frei) })}` : ''}</p>
    <h3 style="margin:4px 0 8px;font-size:.9375rem">${tr('Qualität')}${stufen.length > 1 ? plusAbzeichen('download_qualitaet') : ''}</h3>
    <div class="wahl">${stufen.map(s => zeile('stufe', s.id, s.id === 'original', s.id === 'original' ? tr('Original') : s.id,
      [s.id === 'original' ? '' : tr('der Server bereitet sie vor'), mal(s) ? tr('etwa {gb}', { gb: gb(mal(s)) }) : ''].filter(Boolean).join(' · '))).join('')}</div>
    <div data-wann hidden><h3 style="margin:16px 0 8px;font-size:.9375rem">${tr('Wann?')}</h3>
      <div class="wahl">${zeile('wann', 'dringend', true, tr('Dringend'), tr('Sofort vorbereiten'))}
        ${zeile('wann', 'zeit', false, tr('Hat Zeit'), tr('Nachts vorbereiten, wenn der Server sonst nichts zu tun hat'))}</div></div>
    <p class="fenster-meldung" data-meldung hidden></p>
    <div class="fenster-fuss"><button type="button" class="btn btn-pill btn-pill--fill" style="height:40px" data-fenster-zu>${tr('Abbrechen')}</button>
      <button type="button" class="btn btn-primary" style="height:40px" data-los>${tr('Herunterladen')}</button></div>`;
  const wert = n => d.inhalt.querySelector(`[name="${n}"]:checked`)?.value;
  d.addEventListener('change', () => {
    d.inhalt.querySelector('[data-wann]').hidden = wert('stufe') === 'original';
    const s = stufen.find(x => x.id === wert('stufe'));
    d.inhalt.querySelector('[data-umfang]').textContent = umfang(s);
    const eng = s && dlStand.frei && mal(s) > dlStand.frei;
    meldung(d.inhalt, eng ? tr('Dafür reicht der Platz auf dem Laufwerk nicht.') : '');
  });
  d.addEventListener('click', e => {
    const los = e.target.closest?.('[data-los]');
    if (los) beschaeftigt(los, async () => {
      const ok = await bestellen({ itemIds: ids, fileId: viele ? '' : datei?.fileId || '', stufe: wert('stufe') || 'original', dringend: wert('wann') === 'dringend' });
      if (ok) d.close();
    });
  });
}

async function knopfGedrueckt(k) {
  const id = k.dataset.dlKnopf, e = dlVon(id);
  if (k.getAttribute('aria-disabled') === 'true') return U.toast(k.title);
  if (e) {
    if (e.zustand === 'pause' || e.zustand === 'fehler') return tun('weiter', [e.id]);
    return U.go('downloads');
  }
  const platz = k.closest('[data-dl-platz]');
  let info = U.S?.view === 'detail' && U.S.data?.item?.id === id ? U.S.data.download : null;
  if (!info) {
    k.setAttribute('aria-busy', 'true');
    try { info = await api.downloadInfo(id); }
    catch (err) { return U.toast(err instanceof ApiError ? err.message : tr('Unerwarteter Fehler.')); }
    finally { k.removeAttribute('aria-busy'); }
  }
  if (!info?.erlaubt) return U.toast(tr('Für dein Profil ist das Herunterladen ausgeschaltet.'));
  const dateien = info.dateien || [];
  const datei = dateien.find(x => x.fileId === platz?.dataset.dlDatei) || dateien[0];
  if (!datei) return U.toast(tr('Zu diesem Titel gibt es keine Datei.'));
  if (info.vorbereiten && (datei.stufen || []).length > 1) return wahlFenster({ titel: tr('Herunterladen'), ids: [id], datei });
  return bestellen({ itemIds: [id], fileId: datei.fileId, stufe: 'original' });
}

async function staffelGedrueckt(k) {
  const folgen = (U.S?.data?.episodes || []).filter(f => !dlVon(f.id));
  if (!folgen.length) return;
  k.disabled = true;
  let info = null;
  // Die erste Folge steht für alle: gleiche Stufen, etwa gleich gross.
  try { info = await api.downloadInfo(folgen[0].id); }
  catch (err) { return U.toast(err instanceof ApiError ? err.message : tr('Unerwarteter Fehler.')); }
  finally { k.disabled = false; }
  if (!info?.erlaubt) return U.toast(tr('Für dein Profil ist das Herunterladen ausgeschaltet.'));
  const erste = (info.dateien || [])[0] || {};
  wahlFenster({ titel: tr('Staffel herunterladen'), ids: folgen.map(f => f.id),
    datei: { groesse: erste.groesse, stufen: info.vorbereiten ? erste.stufen : null } });
}

/* ---------------------------------------------------------------- Die Seite */

const unterzeile = e => (e.art === 'episode'
  ? [e.staffel || e.folge ? `S${e.staffel} F${e.folge}${e.folgeBis > e.folge ? `–${e.folgeBis}` : ''}` : '', e.titel].filter(Boolean).join(' · ')
  : [tr('Film'), e.jahr || ''].filter(Boolean).join(' · '));

// Das kleine Bild einer Zeile. Darunter liegt immer ein Filmzeichen: Solange
// das Poster lädt — oder wenn es keines gibt —, steht dort kein leeres
// graues Feld.
const BILD_LEER = '<rect x="4" y="4" width="16" height="16" rx="2.5"/><path d="M8 4v16M16 4v16M4 12h16"/>';
const poster = (e, titel) => `<span class="dl-bild"><span class="dl-bild-leer" aria-hidden="true">${U.svg(BILD_LEER, 18, 1.6)}</span>${
  e.poster ? U.artOf({ id: e.itemId, kind: 'movie', title: titel, poster: e.poster }, 'poster', '60px') : ''}</span>`;
const rund = (art, e, pfad, text, gefahr = false) =>
  `<button type="button" class="btn btn-round sm dl-tun${gefahr ? ' dl-tun--weg' : ''}" data-dl-${art}="${escH(e.id)}" aria-label="${escH(`${e.titel}: ${text}`)}" title="${escH(text)}">${U.svg(pfad, 17, 2)}</button>`;

function offenZeile(e) {
  const p = anteil(e), titel = e.art === 'episode' ? e.serie || e.titel : e.titel;
  return `<li class="dl-zeile" data-dl-zeile="${escH(e.id)}">
    ${poster(e, titel)}
    <span class="dl-text"><span class="dl-titel">${escH(titel)}</span>
      ${e.art === 'episode' ? `<span class="dl-unter">${escH(unterzeile(e))}</span>` : ''}
      <span class="dl-balken" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${p}" aria-label="${escH(tr('Fortschritt von „{titel}“', { titel: e.titel }))}"><i style="width:${p}%"></i></span>
      <span class="dl-unter${e.zustand === 'fehler' ? ' dl-unter--fehler' : ''}" data-dl-stand>${escH(dlText(e))}</span></span>
    ${e.zustand === 'laedt' || e.zustand === 'wartet' || e.zustand === 'vorbereitung' ? rund('anhalten', e, PFAD.pause, tr('Anhalten')) : ''}
    ${e.zustand === 'pause' ? rund('weiter', e, PFAD.weiter, tr('Weiter laden')) : ''}
    ${e.zustand === 'fehler' ? rund('weiter', e, '<path d="M19 12a7 7 0 1 1-2.2-5.1M19 4v4h-4"/>', tr('Nochmal versuchen')) : ''}
    ${rund('weg', e, PFAD.zu, tr('Abbrechen'))}</li>`;
}

function fertigZeile(e, inSerie = false) {
  const p = !e.gesehen && e.dauerMs > 0 && e.stelleMs > 0 ? Math.min(100, Math.round(e.stelleMs / e.dauerMs * 100)) : 0;
  const titel = inSerie ? unterzeile(e) : e.titel;
  return `<li class="dl-zeile" data-dl-zeile="${escH(e.id)}">
    ${inSerie ? '' : poster(e, e.titel)}
    <button type="button" class="dl-text dl-auf" data-go="detail" data-id="${escH(e.itemId)}"><span class="dl-titel">${escH(titel)}</span>
      <span class="dl-unter">${escH([inSerie ? '' : unterzeile(e), dlText(e), e.gesehen ? tr('gesehen') : ''].filter(Boolean).join(' · '))}</span>
      ${p ? `<span class="dl-balken dl-balken--stand" aria-hidden="true"><i style="width:${p}%"></i></span>` : ''}</button>
    ${e.gesperrt ? '' : `<button type="button" class="btn btn-round sm dl-tun dl-tun--play" data-dl-play="${escH(e.id)}" aria-label="${escH(tr('{titel} ansehen', { titel: e.titel }))}">${U.PLAY(15)}</button>`}
    ${rund('weg', e, PFAD.weg, tr('Löschen'), true)}</li>`;
}

/* Woran man merkt, dass sich der Aufbau geändert hat (sonst genügt es,
   Zahlen nachzubessern). */
export const dlAufbau = () => JSON.stringify([dlStand.geladen, dlStand.erlaubt, dlStand.fehler, dlStand.liste.map(e => [e.id, e.zustand, e.gesperrt, e.gesehen])]);

export function dlSeite() {
  const offen = dlStand.liste.filter(e => e.zustand !== 'fertig'), fertig = dlStand.liste.filter(e => e.zustand === 'fertig');
  const filme = fertig.filter(e => e.art !== 'episode' || !e.serie);
  const serien = new Map();
  for (const e of fertig) if (e.art === 'episode' && e.serie) serien.set(e.serieId || e.serie, [...(serien.get(e.serieId || e.serie) || []), e]);
  const gruppe = l => {
    l.sort((a, b) => a.staffel - b.staffel || a.folge - b.folge);
    const g = l.reduce((a, e) => a + e.groesse, 0);
    return `<li class="dl-serie"><div class="dl-zeile dl-zeile--kopf">${poster(l[0], l[0].serie)}
        <span class="dl-text"><span class="dl-titel">${escH(l[0].serie)}</span><span class="dl-unter">${escH([tr('{n} Folgen', { n: l.length }), gb(g)].join(' · '))}</span></span>
        ${l.length > 1 ? `<button type="button" class="btn btn-round sm dl-tun dl-tun--weg" data-dl-wegalle="${escH(l.map(e => e.id).join(','))}" aria-label="${escH(tr('Alle Folgen von „{titel}“ löschen', { titel: l[0].serie }))}" title="${escH(tr('Alle löschen'))}">${U.svg(PFAD.weg, 17, 2)}</button>` : ''}</div>
      <ul class="dl-folgen">${l.map(e => fertigZeile(e, true)).join('')}</ul></li>`;
  };
  const pausierbar = offen.filter(e => ['laedt', 'wartet', 'vorbereitung'].includes(e.zustand)), pausiert = offen.filter(e => e.zustand === 'pause');
  return `<div class="wrap wrap--flat wrap--spalte wrap--breit dl-seite">
    <h1 class="t-large">${tr('Downloads')}</h1>
    <div class="t-sub c-2 dl-kopf"><span data-dl-summe>${escH(summe())}</span>
      <button type="button" class="link-knopf" data-dl-ordner>${tr('Ordner ändern')}</button></div>
    ${dlStand.geladen && !dlStand.erlaubt ? `<p class="fenster-meldung fenster-meldung--info" role="status">${tr('Für dein Profil ist das Herunterladen ausgeschaltet.')}</p>` : ''}
    ${offen.length ? `<section style="margin-top:24px"><div class="such-kopf"><h2 class="section-h" style="padding-bottom:0">${tr('Wird geladen')} · ${offen.length}</h2>
        ${offen.length > 1 && (pausierbar.length || pausiert.length) ? `<button type="button" class="link-knopf such-alleweg" data-dl-${pausierbar.length ? 'anhalten' : 'weiter'}="${escH((pausierbar.length ? pausierbar : pausiert).map(e => e.id).join(','))}">${pausierbar.length ? tr('Alle anhalten') : tr('Alle weiter')}</button>` : ''}</div>
      <ul class="group group--inset dl-liste">${offen.map(offenZeile).join('')}</ul></section>` : ''}
    ${fertig.length ? `<section style="margin-top:24px"><h2 class="section-h">${tr('Auf diesem Computer')} · ${U.titelZahl(fertig.length)}</h2>
      <ul class="group group--inset dl-liste">${filme.map(e => fertigZeile(e)).join('')}${[...serien.values()].map(gruppe).join('')}</ul></section>` : ''}
    ${dlStand.liste.length ? `<p class="t-caption c-2" style="margin:14px 2px 0">${tr('Geladen wird, solange Bobcine offen ist. Ist der Server nicht erreichbar, findest du deine Downloads auf der Startseite der App.')}</p>`
      : `<section style="margin-top:24px">${dlStand.geladen ? U.leer({ symbol: PFAD.laden, titel: tr('Noch nichts geladen'),
          text: tr('Auf der Seite eines Films oder einer Folge steht „Download“.'),
          aktion: `<button class="btn btn-primary" data-go="movies">${tr('Filme ansehen')}</button>` })
        : U.leer({ symbol: PFAD.fehler, titel: tr('Die Downloads lassen sich gerade nicht zeigen'), text: tr('Versuch es in einem Moment noch einmal.') })}</section>`}
    <div style="height:40px"></div></div>`;
}
const summe = () => [dlStand.liste.length ? `${U.titelZahl(dlStand.liste.length)} · ${gb(dlStand.belegt)}` : '',
  dlStand.frei ? tr('{gb} frei', { gb: gb(dlStand.frei) }) : ''].filter(Boolean).join(' · ');
/* Für die Zeile unter „Ich": „3 Titel · 4.2 GB". */
export const dlKurz = () => (dlStand.liste.length ? `${U.titelZahl(dlStand.liste.length)} · ${gb(dlStand.belegt)}` : tr('noch nichts geladen'));

/* Sichtbares nachbessern, ohne die Seite neu zu bauen. */
export function dlPatch(wurzel) {
  for (const p of wurzel.querySelectorAll('[data-dl-platz]')) {
    const neu = knopfInnen(p.dataset.dlPlatz, p.dataset.dlArt, p.dataset.dlErlaubt !== 'nein', p.dataset.dlTitel || '');
    if (p.dlHtml === neu) continue;
    const fokus = p.contains(document.activeElement);
    p.innerHTML = p.dlHtml = neu;
    if (fokus) p.querySelector('button')?.focus({ preventScroll: true });
  }
  const k = wurzel.querySelector('[data-dl-staffel]');
  if (k) k.outerHTML = dlStaffelKnopf(U.S?.data?.episodes || []);
  const s = wurzel.querySelector('[data-dl-summe]');
  if (s) s.textContent = summe();
  for (const z of wurzel.querySelectorAll('.dl-zeile[data-dl-zeile]')) {
    const e = dlStand.liste.find(x => x.id === z.dataset.dlZeile), stand = z.querySelector('[data-dl-stand]');
    if (!e || !stand) continue;
    const text = dlText(e), balken = z.querySelector('.dl-balken');
    if (stand.textContent !== text) stand.textContent = text;
    balken?.setAttribute('aria-valuenow', anteil(e));
    const i = balken?.querySelector('i');
    if (i) i.style.width = `${anteil(e)}%`;
  }
}

/* Klicks; true, wenn einer hierher gehörte. */
export function dlKlick(e) {
  const hit = a => e.target.closest?.(`[data-dl-${a}]`);
  let k;
  if ((k = hit('knopf'))) { knopfGedrueckt(k); return true; }
  if ((k = hit('staffel'))) { staffelGedrueckt(k); return true; }
  if (hit('ordner')) { dlSeiteDerApp(); return true; }
  if ((k = hit('play'))) {
    const d = dlStand.liste.find(x => x.id === k.dataset.dlPlay);
    if (d) U.dlAbspielen(d);
    return true;
  }
  if ((k = hit('anhalten'))) { tun('anhalten', k.dataset.dlAnhalten.split(',')); return true; }
  if ((k = hit('weiter'))) { tun('weiter', k.dataset.dlWeiter.split(',')); return true; }
  if ((k = hit('weg') || hit('wegalle'))) {
    const ids = (k.dataset.dlWeg || k.dataset.dlWegalle).split(',');
    const l = dlStand.liste.filter(x => ids.includes(x.id));
    if (!l.length) return true;
    const laedt = l.every(x => x.zustand !== 'fertig');
    const titel = l.length > 1 ? l[0].serie : l[0].art === 'episode' && l[0].serie ? `${l[0].serie} – ${unterzeile(l[0])}` : l[0].titel;
    U.rueckfrage({ titel: laedt ? tr('Herunterladen abbrechen?') : tr('Download löschen?'), ja: laedt ? tr('Abbrechen und löschen') : tr('Löschen'), gefaehrlich: true,
      text: laedt ? tr('Was von „{titel}“ schon geladen ist, wird gelöscht.', { titel })
        : tr('„{titel}“ verschwindet von diesem Computer ({gb}). Auf dem Server bleibt alles, wie es ist.', { titel, gb: gb(l.reduce((a, x) => a + x.groesse, 0)) }) })
      .then(ok => { if (ok) tun('loeschen', ids); });
    return true;
  }
  return false;
}
