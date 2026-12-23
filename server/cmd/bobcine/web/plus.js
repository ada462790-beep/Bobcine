// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Bobcine Plus und Pro in der Web-App und der Windows-App (Server:
 * api/lizenz.go, Stufen: internal/lizenz/stufen.go).
 *
 * Drei Teile:
 *   - plusAbzeichen(f): ein dezentes „Plus"/„Pro" an einer gesperrten
 *     Funktion. Nur, wenn die Paywall an ist und die Funktion fehlt —
 *     solange BOBCINE_PAYWALL aus ist, sieht niemand etwas davon.
 *   - plusBlatt(f): das Blatt mit dem Nutzen. Der Besitzer am Schreibtisch
 *     bekommt „Preise auf bobcine.com" und „Schlüssel eintragen", alle
 *     anderen „Frag den Besitzer". Preise stehen hier nie — nur der Link.
 *   - plusVerwaltung(): der Abschnitt „Bobcine Plus" in der Verwaltung.
 *
 * Antwortet der Server mit 402 (plus_noetig/pro_noetig), öffnet api.js über
 * api.beiStufe das Blatt. Die Hilfen von app.js (S, go, render) kommen über
 * U aus fenster.js. */

import { api } from './api.js';
import { tr, datum } from './sprache.js';
import { U, escH, fenster, amSchreibtisch } from './fenster.js';

(() => {
  if (typeof document === 'undefined' || document.querySelector('link[data-plus]')) return;
  const l = document.createElement('link');
  l.rel = 'stylesheet';
  // Die Fassung setzt der Server beim Ausliefern ein (web.go).
  l.href = '/plus.css?v=__BOBCINE_FASSUNG__';
  l.dataset.plus = '';
  document.head.appendChild(l);
})();

const HAKEN = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>';
const NAME = { plus: 'Bobcine Plus', pro: 'Bobcine Pro' }; // sprache: fest (Markenname)
const KURZ = { plus: 'Plus', pro: 'Pro' }; // sprache: fest (Markenname)

// GET /lizenz: Stufe und was frei ist. null = noch nicht gefragt.
let stand = null;
let frage = null;

function laden() {
  if (frage || !api.signedIn) return frage;
  frage = api.call('/lizenz').then(d => {
    const vorher = JSON.stringify(stand);
    stand = d || { paywall: false };
    // Erst jetzt weiss die Oberfläche, wo Abzeichen hingehören.
    // Nicht im Player: Neu zeichnen lüde das Video neu.
    if (stand.paywall && vorher !== JSON.stringify(stand) && U.S?.view !== 'player') U.render?.();
  }, () => { stand = { paywall: false }; })
    .finally(() => { setTimeout(() => { frage = null; }, 60000); });
  return frage;
}

/* Nach dem Eintragen oder Entfernen eines Schlüssels neu fragen. */
export function plusNeuLaden() { stand = null; frage = null; laden(); }

const besitzerHier = () => !!U.S?.me?.account?.isOwner && amSchreibtisch();
const stufeVon = f => (stand?.funktionen?.[f] === 'pro' || f === 'pro') ? 'pro' : 'plus';

/* Ob Funktion f gerade gesperrt ist (Paywall an, Stufe zu klein). */
export function plusGesperrt(f) {
  if (!stand) { laden(); return false; }
  return !!stand.paywall && stand.frei?.[f] === false;
}

/* Das Abzeichen an einer gesperrten Funktion — '' wenn frei. punkt: klein
   in der Ecke eines runden Knopfs. */
export function plusAbzeichen(f, punkt = false) {
  if (!plusGesperrt(f)) return '';
  const st = stufeVon(f);
  if (punkt) return `<span class="plus-abzeichen plus-abzeichen--${st} plus-punkt" aria-hidden="true">${KURZ[st]}</span>`;
  return `<button type="button" class="plus-abzeichen plus-abzeichen--${st}" data-plus-blatt="${escH(f)}"
    aria-label="${escH(tr('Gehört zu {stufe}', { stufe: NAME[st] }))}">${KURZ[st]}</button>`;
}

/* Abzeichen, wenn keine weiteren Profile mehr gehen (nur Verwaltung). */
export function plusProfilAbzeichen() {
  if (!stand) { laden(); return ''; }
  const p = stand.profile;
  if (!stand.paywall || !p || !p.grenze || p.anzahl < p.grenze) return '';
  const st = stand.stufe === 'plus' ? 'pro' : 'plus';
  return `<button type="button" class="plus-abzeichen plus-abzeichen--${st}" data-plus-blatt="${st}"
    aria-label="${escH(tr('Gehört zu {stufe}', { stufe: NAME[st] }))}">${KURZ[st]}</button>`;
}

function nutzen(st) {
  const g = stand?.grenzen || {};
  const plus = [
    g.plus ? tr('Bis zu {n} Profile', { n: g.plus }) : '',
    tr('Kinderprofile und Bildschirmzeit'),
    tr('Umwandeln mit Hardware-Beschleunigung'),
    tr('Downloads in wählbarer Qualität'),
  ];
  const pro = [
    tr('Alles aus Bobcine Plus'),
    tr('Unbegrenzt viele Profile'),
    tr('Unterwegs schauen über den Vermittler'),
    tr('Gemeinsam schauen'),
  ];
  return (st === 'pro' ? pro : plus).filter(Boolean);
}

/* Das Blatt: was die Stufe bringt, und was man tun kann. f ist eine
   Funktion („zusammen") oder direkt eine Stufe („plus"/„pro"). */
export async function plusBlatt(f) {
  if (!stand) await laden();
  const st = stufeVon(f);
  const d = fenster({ titel: NAME[st], klasse: 'plus-blatt' });
  const besitzer = besitzerHier();
  const preise = stand?.preiseUrl || '';
  d.inhalt.innerHTML = `
    <p style="margin:0;line-height:1.45">${escH(st === 'pro'
      ? tr('Diese Funktion gehört zu Bobcine Pro.')
      : tr('Diese Funktion gehört zu Bobcine Plus.'))}</p>
    <ul class="plus-blatt-nutzen">${nutzen(st).map(t => `<li>${HAKEN}<span>${escH(t)}</span></li>`).join('')}</ul>
    <p class="plus-blatt-hinweis">${escH(tr('Abgerechnet wird pro Server. Ultimate ist Pro als Einmalkauf, ohne Ablauf.'))}</p>
    ${besitzer ? '' : `<p class="plus-blatt-hinweis">${escH(tr('Frag den Besitzer dieses Servers – er kann die Funktion freischalten.'))}</p>`}
    <div class="fenster-fuss">
      ${besitzer && preise ? `<a class="btn btn-pill btn-pill--fill" href="${escH(preise)}" target="_blank" rel="noopener noreferrer">${escH(tr('Preise auf bobcine.com'))}</a>` : ''}
      ${besitzer ? `<button type="button" class="btn btn-primary" data-plus-zur-verwaltung>${escH(tr('Schlüssel eintragen'))}</button>`
        : `<button type="button" class="btn btn-primary" data-fenster-zu>${escH(tr('OK'))}</button>`}
    </div>`;
  d.addEventListener('click', e => {
    if (!e.target.closest('[data-plus-zur-verwaltung]')) return;
    d.close();
    zurVerwaltung();
  });
}

async function zurVerwaltung() {
  if (U.S?.view !== 'admin') await U.go?.('admin');
  // Die Verwaltung lädt ihren Stand nach; erst dann steht der Abschnitt da.
  for (let i = 0; i < 40; i++) {
    const feld = document.getElementById('plus-schluessel');
    if (feld) { feld.scrollIntoView({ block: 'center', behavior: 'smooth' }); feld.focus({ preventScroll: true }); return; }
    await new Promise(r => setTimeout(r, 100));
  }
}

/* ---------------------------------------------------------------- Verwaltung */

let verwaltung = null;

function verwaltungLaden() {
  verwaltung = verwaltung || { laedt: true };
  api.call('/admin/lizenz').then(d => {
    verwaltung = d || null;
    if (U.S?.view === 'admin') U.render?.();
  }, () => { verwaltung = null; });
}

const tag = iso => iso ? datum(iso, { day: 'numeric', month: 'long', year: 'numeric' }) : '';

function stufeText(v) {
  if (!v.paywall) return tr('Alles frei (Paywall aus)');
  if (v.ultimate) return 'Bobcine Ultimate'; // sprache: fest (Markenname)
  if (v.stufe === 'gratis') return tr('Gratis');
  return NAME[v.stufe] || v.stufe;
}

function fehlerZeile(code) {
  const t = {
    unterschrift: tr('Der eingetragene Schlüssel ist nicht von Bobcine unterschrieben.'),
    anderer_server: tr('Der eingetragene Schlüssel gehört zu einem anderen Server.'),
    format: tr('Der eingetragene Schlüssel ist beschädigt.'),
    fassung: tr('Der eingetragene Schlüssel braucht eine neuere Fassung von Bobcine.'),
    pruefschluessel: tr('Der eingebaute Prüfschlüssel fehlt oder ist beschädigt. Bitte Bobcine neu installieren.'),
  }[code];
  return t ? `<div class="row" style="min-height:44px"><span class="t-sub" style="color:var(--text-rot)">${escH(t)}</span></div>` : '';
}

/* Der Abschnitt „Bobcine Plus" — für alle mit Verwaltung sichtbar,
   ändern darf nur der Besitzer. */
export function plusVerwaltung() {
  if (!verwaltung) { verwaltungLaden(); return ''; }
  if (verwaltung.laedt) return '';
  const v = verwaltung;
  const besitzer = besitzerHier();
  const lz = v.lizenz;
  const zeile = (name, wert, extra = '') => `<div class="row" style="min-height:50px;gap:12px">
      <span class="t-body" style="flex:1;white-space:nowrap">${escH(name)}</span>${extra}<span class="c-2" style="text-align:right">${wert}</span></div>`;
  let bis = '';
  if (lz) {
    bis = lz.gueltigBis ? escH(tag(lz.gueltigBis)) : escH(tr('ohne Ablauf'));
    if (v.kulanz) bis += `<br><span class="t-caption" style="color:var(--text-orange)">${escH(tr('abgelaufen – gilt noch bis {tag}', { tag: tag(v.kulanzBis) }))}</span>`;
    else if (v.abgelaufen) bis += `<br><span class="t-caption" style="color:var(--text-rot)">${escH(tr('abgelaufen – es gilt Gratis'))}</span>`;
  }
  const profile = v.profile ? (v.profile.grenze
    ? tr('{anzahl} von {grenze}', { anzahl: v.profile.anzahl, grenze: v.profile.grenze })
    : tr('{anzahl}, unbegrenzt', { anzahl: v.profile.anzahl })) : '';
  const fuss = [
    !v.paywall ? tr('Die Paywall ist ausgeschaltet (BOBCINE_PAYWALL) – alle Funktionen sind frei. Einen Schlüssel kannst du trotzdem schon eintragen.') : '',
    v.platzhalter ? tr('Achtung: Eingebaut ist der Platzhalter-Prüfschlüssel. Damit kann jeder Schlüssel ausstellen – nur zum Testen.') : '',
    tr('Beim automatischen Verlängern schickt Bobcine nur die Lizenz-ID an bobcine.com – höchstens einmal am Tag und nur in der letzten Woche vor dem Ablauf.'),
  ].filter(Boolean).join(' ');

  return `<section style="margin-bottom:24px" id="bobcine-plus"><div class="section-h">${escH(tr('Bobcine Plus'))}</div>
    <div class="group group--inset">
      ${zeile(tr('Stufe'), escH(stufeText(v)))}
      ${lz ? zeile(tr('Gültig bis'), bis) : ''}
      ${profile ? zeile(tr('Profile'), escH(profile)) : ''}
      ${fehlerZeile(v.fehler)}
      ${lz && !lz.ultimate && besitzer ? `<div class="row" style="min-height:50px">
        <span class="t-body" style="flex:1" id="plus-auto-name">${escH(tr('Automatisch verlängern'))}</span>
        <button type="button" class="switch" role="switch" aria-checked="${!!v.automatisch}" data-plus-auto aria-labelledby="plus-auto-name"${v.erneuernMoeglich ? '' : ' disabled'}><i></i></button></div>` : ''}
      ${zeile(tr('Server-Kennung'), `<span class="mono" style="white-space:nowrap">${escH(v.serverKennung || '')}</span>`,
        // Ein Symbol statt „Kopieren": In der halben Breite der Verwaltung
        // brach der Name sonst in „Server-/Kennung" um.
        besitzer && v.serverKennung ? `<button type="button" class="btn btn-round sm btn-round--fill" style="flex:none" data-kopieren="${escH(v.serverKennung)}" data-kopiert="${escH(tr('Server-Kennung kopiert'))}"
          aria-label="${escH(tr('Server-Kennung kopieren'))}" title="${escH(tr('Server-Kennung kopieren'))}"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor"
          stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="8.5" y="8.5" width="11" height="11" rx="2.2"/><path d="M15.5 8.5V6.2a1.7 1.7 0 0 0-1.7-1.7H6.2a1.7 1.7 0 0 0-1.7 1.7v7.6a1.7 1.7 0 0 0 1.7 1.7h2.3"/></svg></button>` : '')}
      ${besitzer ? `<form id="plusform" class="row" style="min-height:54px;gap:10px">
        <label for="plus-schluessel" class="sr-only">${escH(tr('Lizenzschlüssel'))}</label>
        <input id="plus-schluessel" name="schluessel" class="plus-schluessel" autocomplete="off" spellcheck="false" placeholder="BOBC-…">
        <button class="btn btn-pill btn-pill--fill" type="submit">${escH(lz ? tr('Ersetzen') : tr('Eintragen'))}</button></form>
        <div class="row" style="min-height:48px;gap:10px;justify-content:flex-end">
          ${v.preiseUrl ? `<a class="btn btn-pill" href="${escH(v.preiseUrl)}" target="_blank" rel="noopener noreferrer">${escH(tr('Preise auf bobcine.com'))}</a>` : ''}
          ${lz ? `<button type="button" class="btn btn-pill" data-plus-entfernen>${escH(tr('Schlüssel entfernen'))}</button>` : ''}</div>` : ''}
    </div>
    <p class="t-caption c-2" style="margin:8px 16px 0">${escH(fuss)}</p></section>`;
}

/* ---------------------------------------------------------------- Ereignisse */

if (typeof document !== 'undefined' && document.addEventListener) {
  // Vor app.js (Einfangen): Ein Abzeichen in einer Zeile, die weiterführt,
  // öffnet das Blatt und nicht die Zeile.
  document.addEventListener('click', async e => {
    const t = e.target instanceof Element ? e.target : null;
    if (!t) return;
    const abz = t.closest('[data-plus-blatt]');
    if (abz) { e.preventDefault(); e.stopPropagation(); plusBlatt(abz.dataset.plusBlatt); return; }
    const auto = t.closest('[data-plus-auto]');
    if (auto) {
      e.preventDefault(); e.stopPropagation();
      const an = auto.getAttribute('aria-checked') !== 'true';
      try {
        verwaltung = await api.call('/admin/lizenz/automatisch', { method: 'PUT', body: { an } });
        U.render?.();
      } catch (err) { U.toast?.(err.message); }
      return;
    }
    if (t.closest('[data-plus-entfernen]')) {
      e.preventDefault(); e.stopPropagation();
      const ja = await U.rueckfrage?.({ titel: tr('Schlüssel entfernen?'),
        text: tr('Bobcine fällt auf Gratis zurück. Profile und Einstellungen bleiben, nur die Funktionen der Stufe gehen aus.'),
        ja: tr('Entfernen'), gefaehrlich: true });
      if (!ja) return;
      try {
        await api.call('/admin/lizenz', { method: 'DELETE' });
        verwaltung = null; plusNeuLaden(); U.render?.();
      } catch (err) { U.toast?.(err.message); }
    }
  }, true);

  document.addEventListener('submit', async e => {
    const f = e.target;
    if (!(f instanceof HTMLFormElement) || f.id !== 'plusform') return;
    e.preventDefault(); e.stopPropagation();
    const schluessel = f.schluessel.value.trim();
    if (!schluessel) { f.schluessel.focus(); return; }
    try {
      verwaltung = await api.call('/admin/lizenz', { method: 'PUT', body: { schluessel } });
      plusNeuLaden();
      U.toast?.(tr('Schlüssel eingetragen: {stufe}', { stufe: stufeText(verwaltung) }));
      U.render?.();
    } catch (err) { U.toast?.(err.message); }
  }, true);
}

/* 402 vom Server: das Blatt zeigen (api.js ruft das auf). */
api.beiStufe = err => {
  stand = null; frage = null;
  plusBlatt(err.stufe === 'pro' ? 'pro' : 'plus');
};
