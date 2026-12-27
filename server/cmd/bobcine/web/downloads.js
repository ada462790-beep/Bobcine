// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Herunterladen in wählbarer Qualität.
 *
 * Der Knopf „Herunterladen" auf der Titelseite lädt ohne Weiteres die
 * Originaldatei. Bietet der Server kleinere Stufen an (1080p, 720p, 480p —
 * nie grösser als das Original), öffnet er stattdessen diesen Dialog:
 * Qualität wählen, dazu „Dringend" (sofort vorbereiten) oder „Hat Zeit"
 * (nachts). Der Server wandelt um; ist die Datei fertig, steht hier der
 * Link. Der Browser lädt sie dann wie jede andere Datei.
 *
 * Die Liste zeigt nur die Aufträge des eigenen Profils — der Server gibt
 * keine anderen heraus. Gefragt wird nur, solange der Dialog offen ist. */

import { api, ApiError } from './api.js';
import { U, escH, fenster, meldung } from './fenster.js';
import { tr, sprache } from './sprache.js';
import { plusAbzeichen } from './plus.js';

const gb = bytes => bytes > 0
  ? (bytes >= 1e9
      ? (bytes / 1e9).toLocaleString(sprache(), { maximumFractionDigits: 1 }) + ' GB' // sprache: fest
      : Math.max(1, Math.round(bytes / 1e6)).toLocaleString(sprache()) + ' MB') // sprache: fest
  : '';

const stufeName = s => s.id === 'original' ? tr('Original') : s.id;

/* Was der Status einer Vorbereitung sagt. */
export function dlZustandText(a) {
  switch (a.zustand) {
    case 'wartet': return tr('In Warteschlange');
    case 'laeuft': return tr('Wird vorbereitet {n} %', { n: a.prozent || 0 });
    case 'fertig': return tr('Fertig');
    default:
      if (a.fehler === 'kein_platz') return tr('Auf dem Server ist nicht genug Platz frei.');
      if (a.fehler === 'datei_fehlt') return tr('Die Datei ist nicht mehr da.');
      return tr('Das Vorbereiten hat nicht geklappt.');
  }
}

/* Klick auf „Herunterladen" (data-fk-download). true, wenn der Dialog
   übernimmt; false, dann lädt der Link die Originaldatei wie bisher. */
export function downloadKlick(e, knopf) {
  const info = U.S?.data?.download;
  const datei = (info?.dateien || []).find(d => d.fileId === knopf.dataset.fkDownload);
  if (!info?.vorbereiten || !datei || (datei.stufen || []).length < 2) return false;
  e.preventDefault();
  downloadDialog(datei);
  return true;
}

function originalLaden(datei) {
  const a = document.createElement('a');
  a.href = api.downloadURL(datei.fileId);
  a.download = '';
  document.body.appendChild(a);
  a.click();
  a.remove();
}

export function downloadDialog(datei) {
  let lauf = 0;
  const d = fenster({ titel: tr('Herunterladen'), zu: () => clearTimeout(lauf) });
  /* Eine kleinere Fassung ist nie grösser als das Original: Die Schätzung
     aus der Bitrate kann bei sparsam kodierten Dateien darüber liegen. */
  const original = (datei.stufen || []).find(s => s.id === 'original')?.groesse || datei.groesse || 0;
  const groesse = s => (original > 0 && s.id !== 'original' ? Math.min(s.groesse || 0, original) : s.groesse);
  let gewaehlt = (datei.stufen || []).find(s => s.id !== 'original')?.id || 'original';
  let dringend = true;

  const zeile = (name, wert, an, titel, text) => `<label class="wahl-zeile">
      <input type="radio" name="${name}" value="${escH(wert)}" ${an ? 'checked' : ''}>
      <span style="flex:1;min-width:0"><b style="font-weight:600">${escH(titel)}</b>
        ${text ? `<span style="display:block;font-size:.8125rem;color:var(--label-2)">${escH(text)}</span>` : ''}</span></label>`;

  d.inhalt.innerHTML = `
    <h3 style="margin:4px 0 8px;font-size:.9375rem">${tr('Qualität')}${plusAbzeichen('download_qualitaet')}</h3>
    <div class="wahl" data-stufen>${(datei.stufen || []).map(s => zeile('stufe', s.id, s.id === gewaehlt, stufeName(s),
      [s.id === 'original' ? tr('Originaldatei, sofort') : '', groesse(s) ? tr('etwa {gb}', { gb: gb(groesse(s)) }) : '']
        .filter(Boolean).join(' · '))).join('')}</div>
    <div data-wann>
      <h3 style="margin:16px 0 8px;font-size:.9375rem">${tr('Wann?')}</h3>
      <div class="wahl">
        ${zeile('wann', 'dringend', true, tr('Dringend'), tr('Sofort vorbereiten'))}
        ${zeile('wann', 'zeit', false, tr('Hat Zeit'), tr('Nachts vorbereiten, wenn der Server sonst nichts zu tun hat'))}
      </div>
    </div>
    <p class="fenster-meldung" data-meldung hidden></p>
    <div data-liste></div>
    <div class="fenster-fuss">
      <button type="button" class="btn btn-pill btn-pill--fill" style="height:40px" data-fenster-zu>${tr('Schliessen')}</button>
      <button type="button" class="btn btn-primary" style="height:40px" data-los>${tr('Herunterladen')}</button>
    </div>`;

  const wannZeigen = () => { d.inhalt.querySelector('[data-wann]').hidden = gewaehlt === 'original'; };
  wannZeigen();
  d.inhalt.addEventListener('change', e => {
    if (e.target.name === 'stufe') { gewaehlt = e.target.value; wannZeigen(); }
    if (e.target.name === 'wann') dringend = e.target.value === 'dringend';
  });

  const liste = async () => {
    clearTimeout(lauf);
    if (!d.isConnected) return;
    let auftraege = [];
    try { auftraege = (await api.call('/downloads')).auftraege || []; } catch { auftraege = []; }
    const box = d.inhalt.querySelector('[data-liste]');
    if (!box) return;
    box.innerHTML = auftraege.length ? `
      <h3 style="margin:18px 0 8px;font-size:.9375rem">${tr('Vorbereitete Downloads')}</h3>
      <div class="wahl">${auftraege.map(a => `<div class="wahl-zeile" style="cursor:default">
          <span style="flex:1;min-width:0">
            <b style="font-weight:600;display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${escH(a.titel)}</b>
            <span style="font-size:.8125rem;color:var(--label-2)">${escH(a.stufe)} · ${escH(a.dringend ? tr('Dringend') : tr('Hat Zeit'))} · ${escH(dlZustandText(a))}</span>
            ${a.zustand === 'laeuft' ? `<progress max="100" value="${Number(a.prozent) || 0}" style="display:block;width:100%;margin-top:6px"></progress>` : ''}
          </span>
          ${a.zustand === 'fertig' && a.adresse
            ? `<a class="btn btn-pill btn-pill--fill" style="height:30px;font-size:.8125rem" download
                 href="${escH(a.adresse + '?' + api.keyParam())}" data-dl-holen>${tr('Herunterladen')}</a>` : ''}
          <button type="button" class="btn btn-pill" style="height:30px;font-size:.8125rem" data-dl-weg="${escH(a.id)}">${
            a.zustand === 'fertig' || a.zustand === 'fehler' ? tr('Entfernen') : tr('Abbrechen')}</button>
        </div>`).join('')}</div>` : '';
    // Nur solange etwas vorbereitet wird, und nur, solange der Dialog offen ist.
    if (auftraege.some(a => a.zustand === 'wartet' || a.zustand === 'laeuft')) lauf = setTimeout(liste, 3000);
  };

  d.inhalt.addEventListener('click', async e => {
    const weg = e.target.closest('[data-dl-weg]');
    if (weg) {
      weg.disabled = true;
      try { await api.call('/downloads/' + encodeURIComponent(weg.dataset.dlWeg), { method: 'DELETE' }); } catch {}
      liste();
      return;
    }
    const holen = e.target.closest('[data-dl-holen]');
    if (holen) {
      // Der Browser lädt; der Server räumt die Datei weg, sobald sie ganz abgeholt ist.
      setTimeout(() => { holen.textContent = tr('Lädt …'); }, 0);
      return;
    }
    const los = e.target.closest('[data-los]');
    if (!los) return;
    if (gewaehlt === 'original') { originalLaden(datei); d.close(); return; }
    los.disabled = true;
    meldung(d.inhalt, '');
    try {
      await api.call('/downloads', { method: 'POST', body: {
        fileId: datei.fileId, stufe: gewaehlt, dringend, codecs: ['h264'], container: 'mp4' } });
      meldung(d.inhalt, dringend ? tr('Wird vorbereitet. Ist die Datei fertig, steht sie hier zum Herunterladen.')
        : tr('Steht in der Warteschlange für die Nacht. Ist die Datei fertig, steht sie hier zum Herunterladen.'), 'gut');
    } catch (err) {
      meldung(d.inhalt, err instanceof ApiError ? err.message : tr('Unerwarteter Fehler.'));
    }
    los.disabled = false;
    liste();
  });
  liste();
}
