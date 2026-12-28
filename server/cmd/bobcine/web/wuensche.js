// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Wünschen mit Vorschlägen.
 *
 * Wer einen Namen tippt, sieht darunter, was TMDb dazu kennt — Poster,
 * Titel, Jahr, Film oder Serie — und wählt einen Treffer aus. Dann kennt
 * der Wunsch TMDb- und IMDb-Kennung und erfüllt sich von selbst, sobald
 * der Titel in der Bibliothek steht. Wer nur den Namen wünschen will,
 * drückt Enter oder „Nur den Namen wünschen".
 *
 * Das Feld ist eine Combobox nach WAI-ARIA: Der Fokus bleibt im Feld, die
 * Pfeiltasten wandern durch die Liste (aria-activedescendant), Enter
 * wählt, Escape schliesst. Ohne TMDb-Schlüssel bleibt es ein Textfeld.
 *
 * Die Wunschliste steht nach Titeln zusammengefasst (wunschgruppen.js):
 * eine Zeile je Titel (wunschGruppeZeile), ein Tipp öffnet das Fenster mit
 * den einzelnen Wünschen (wunschFenster) — löschen, austreten und, für die
 * Verwaltung am Computer, der Stand für alle auf einmal. */

import { api } from './api.js';
import { tr, datum } from './sprache.js';
import { escH, fenster, meldung, fehlerText } from './fenster.js';
import { bereiche as staffelListe, wunschUmfang, wunschAnzahl, wunschLang } from './wunschgruppen.js';

const WARTEN_MS = 300;

const mitSchluessel = url => url && api.mediaKey
  ? url + (url.includes('?') ? '&' : '?') + api.keyParam() : url;

const artName = art => art === 'series' ? tr('Serie') : tr('Film');

const kurzesDatum = iso => datum(`${iso}T12:00:00`);

/* „Staffel 1 da · Staffel 2 fehlt · Staffel 3 ab 1.1.2099" — bei
   einer Serie, die schon da ist (staffeln vom Server). */
export function staffelStand(st) {
  if (!st) return '';
  const teile = [];
  const da = st.vorhanden || [], fehlt = (st.fehlend || []).map(f => f.nr);
  if (da.length) teile.push(da.length === 1 ? tr('Staffel {n} da', { n: da[0] }) : tr('Staffeln {liste} da', { liste: staffelListe(da) }));
  if (fehlt.length) teile.push(fehlt.length === 1 ? tr('Staffel {n} fehlt', { n: fehlt[0] }) : tr('Staffeln {liste} fehlen', { liste: staffelListe(fehlt) }));
  for (const k of (st.kommend || []).slice(0, 1)) {
    teile.push(k.datum ? tr('Staffel {n} ab {datum}', { n: k.nr, datum: kurzesDatum(k.datum) }) : tr('Staffel {n} angekündigt', { n: k.nr }));
  }
  return teile.join(' · ');
}

/* Das Feld. wert: vorbelegt (aus der Suche); symbol: das Plus von app.js. */
export function wunschFeld({ id = 'wunsch', wert = '', symbol = '', knopf = tr('Wünschen') } = {}) {
  const liste = `${id}-liste`;
  return `<form id="${escH(id)}" class="wunschfeld" data-wunschfeld autocomplete="off" novalidate>
    <div class="sfield wunschfeld-eingabe">
      ${symbol}<input name="title" type="text" role="combobox" aria-autocomplete="list" aria-expanded="false"
        aria-controls="${escH(liste)}" aria-haspopup="listbox" enterkeyhint="send" autocapitalize="sentences"
        value="${escH(wert)}" placeholder="${escH(tr('Titel wünschen …'))}" aria-label="${escH(tr('Titel wünschen'))}"
        maxlength="200"${wert ? ' data-wunsch-sofort' : ''}>
      <button class="btn btn-pill btn-pill--fill wunschfeld-knopf" type="submit">${escH(knopf)}</button>
    </div>
    <div class="wunschfeld-liste popover glass" id="${escH(liste)}" role="listbox"
      aria-label="${escH(tr('Vorschläge von TMDb'))}" hidden></div>
    <p class="sr-only" aria-live="polite" data-wunsch-status></p>
  </form>`;
}

/* Kleines Poster einer Zeile der Wunschliste (oder ein leerer Platz). */
function wunschBild(w) {
  return w.poster
    ? `<span class="wunsch-bild"><img src="${escH(mitSchluessel(w.poster))}" alt="" loading="lazy"></span>`
    : `<span class="wunsch-bild wunsch-bild--leer" aria-hidden="true"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="3.5" width="16" height="17" rx="2.5"/><path d="M8 3.5v17M16 3.5v17M4 12h16"/></svg></span>`;
}

/* Ein einzelner Wunsch im Fenster: „S1 F4", „S2" oder „Ganzer Titel". */
const einzelName = w => wunschUmfang([w]) || tr('Ganzer Titel');
/* In Sätzen ausgeschrieben: „Bergwacht – Staffel 1, Folge 4". */
const einzelLang = (titel, w) => [titel, wunschLang(w)].filter(Boolean).join(' – ');

/* „2021 · Film" */
function wunschZusatz(g) {
  const teile = [];
  if (g.jahr) teile.push(String(g.jahr));
  if (g.art) teile.push(artName(g.art));
  if (g.originaltitel && g.originaltitel !== g.titel) teile.push(g.originaltitel);
  return teile.join(' · ');
}

/* IMDb und TMDb: nachschauen, was es ist. */
function wunschVerweise(g) {
  const v = [];
  if (g.imdbId && /^tt\d+$/.test(g.imdbId)) {
    v.push(`<a class="wunsch-link" href="https://www.imdb.com/title/${escH(g.imdbId)}/" target="_blank" rel="noopener noreferrer">IMDb ↗</a>`); // sprache: fest – Name
  }
  if (g.tmdbId && /^\d+$/.test(g.tmdbId) && g.art) {
    const pfad = g.art === 'series' ? 'tv' : 'movie';
    v.push(`<a class="wunsch-link" href="https://www.themoviedb.org/${pfad}/${escH(g.tmdbId)}" target="_blank" rel="noopener noreferrer">TMDb ↗</a>`); // sprache: fest – Name
  }
  return v.length ? `<span class="wunsch-verweise">${v.join('')}</span>` : '';
}

const standName = () => ({ open: tr('offen'), working: tr('in Arbeit'), done: tr('erfüllt'), declined: tr('abgelehnt') });
const standMarke = (stand, text) => `<span class="badge wunsch-stand wunsch-stand--${escH(stand)}">${escH(text)}</span>`;

/* Ein Stand für alle, sonst der am wenigsten erledigte mit seiner Zahl
   („30 offen"); lang: alle Stände, fürs Fenster. */
function gruppenStand(g, lang = false) {
  const n = standName(), da = ['open', 'working', 'declined', 'done'].filter(k => g.staende[k]);
  if (da.length === 1) return standMarke(da[0], n[da[0]]);
  if (!lang) return standMarke(g.stand, `${g.staende[g.stand]} ${n[g.stand]}`);
  return `<span class="wunsch-staende">${da.map(k => standMarke(k, `${g.staende[k]} ${n[k]}`)).join('')}</span>`;
}

/* Alle, die sich etwas davon gewünscht haben — jede Person einmal, samt den Angeschlossenen. */
const werAlles = wuensche => [...new Set(wuensche.flatMap(w => [w.by, ...(w.auch || [])]).filter(Boolean))];

/* Wer: „von Mia, Jonas". */
function vonWem(wuensche) {
  const namen = werAlles(wuensche);
  if (!namen.length) return '';
  return tr('von {name}', { name: namen.length > 3 ? `${namen.slice(0, 2).join(', ')} +${namen.length - 2}` : namen.join(', ') });
}

/* Welche Knöpfe zum Stand der Gruppe passen: [neuer Stand, Text, Gefahr]. */
function gruppenKnoepfe(g) {
  const s = g.staende, k = [];
  if (s.open) k.push(['working', tr('In Arbeit')]);
  if (s.open || s.working) k.push(['done', tr('Erfüllt')], ['declined', tr('Ablehnen'), true]);
  if (!s.open && !s.working) k.push(['open', tr('Wieder offen')]);
  return k;
}
/* Für wen ein Knopf gilt: „In Arbeit" nur für offene, „Erfüllt" und
   „Ablehnen" für alles Unerledigte, „Wieder offen" für das Erledigte. */
export function wuenscheFuerStand(wuensche, neu) {
  const von = { working: ['open'], done: ['open', 'working'], declined: ['open', 'working'], open: ['done', 'declined'] }[neu] || [];
  return wuensche.filter(w => von.includes(w.state || 'open'));
}

const CHEV = `<svg class="wunsch-chev" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 5l7 7-7 7"/></svg>`;
/* Eine Zeile je Titel. teil: 'meine' | 'alle' | 'verwaltung' — das
   Fenster sucht die Gruppe darüber wieder. knoepfe: die Schnellwahl der
   Verwaltung gleich in der Zeile. */
export function wunschGruppeZeile(g, teil, { knoepfe = false } = {}) {
  const umfang = wunschUmfang(g.wuensche), anzahl = wunschAnzahl(g.wuensche);
  const wer = teil === 'meine' ? (g.wuensche.every(w => w.dabei) ? tr('Du hast dich angeschlossen') : '') : vonWem(g.wuensche);
  const ansehen = g.itemId && teil !== 'verwaltung';
  return `<div class="wunsch-gruppe" data-wunschzeile="${escH(g.schluessel)}">
    <button type="button" class="wunsch-gruppe-auf" data-wunschgruppe="${escH(teil)}|${escH(g.schluessel)}" aria-haspopup="dialog">
      ${wunschBild(g)}
      <span class="wunsch-gruppe-text">
        <span class="wunsch-titel">${escH(g.titel)}</span>
        <span class="wunsch-unter">${escH(wunschZusatz(g))}</span>
        ${umfang ? `<span class="wunsch-unter wunsch-umfang">${escH(umfang)}${anzahl ? `<span class="wunsch-anzahl">\u00a0·</span> <span class="wunsch-anzahl">${escH(anzahl)}</span>` : ''}</span>` : ''}
        ${wer ? `<span class="wunsch-unter">${escH(wer)}</span>` : ''}
      </span>
      <span class="wunsch-gruppe-rechts">${gruppenStand(g)}${knoepfe ? '' : CHEV}</span>
    </button>
    ${ansehen ? `<button type="button" class="btn btn-pill btn-pill--fill wunsch-ansehen" data-wunsch-ansehen="${escH(g.itemId)}"
        aria-label="${escH(tr('{titel} ansehen', { titel: g.titel }))}">${escH(tr('Ansehen'))}</button>` : ''}
    ${knoepfe ? `<span class="wunsch-gruppe-knoepfe">${gruppenKnoepfe(g).map(([zu, text, rot]) =>
      `<button type="button" class="btn btn-pill btn-pill--fill${rot ? ' btn-pill--gefahr' : ''}" data-wunschstand="${escH(teil)}|${zu}|${escH(g.schluessel)}"
        aria-label="${escH(`${g.titel}: ${text}`)}">${escH(text)}</button>`).join('')}</span>
      <span class="wunsch-chev-aus" data-wunschgruppe="${escH(teil)}|${escH(g.schluessel)}" aria-hidden="true">${CHEV}</span>` : ''}
  </div>`;
}

/* Löschen: die Verwaltung jeden Wunsch, wer ihn hat, den eigenen offenen;
   wer sich nur angeschlossen hat, tritt aus. '' = nichts davon. */
function wegArt(w, verwaltung) {
  return w.dabei ? 'dabei' : verwaltung ? 'verwaltung' : w.mine && (w.state || 'open') === 'open' ? 'eigen' : '';
}

/* Den Stand vieler Wünsche ändern: einer nach dem anderen über den Weg,
   den es für einen Wunsch gibt. Scheitert einer, hört es auf; was schon
   geändert ist, bleibt. */
export async function wuenscheStandSetzen(wuensche, neu, fortschritt) {
  const liste = wuenscheFuerStand(wuensche, neu);
  let n = 0;
  for (const w of liste) {
    fortschritt?.(n, liste.length);
    await api.adminWishState(w.id, neu);
    n++;
  }
  return n;
}

/* Das Fenster eines Titels: Poster, Angaben und jeder einzelne Wunsch.
 *   gruppe(): die Gruppe aus den aktuellen Daten (null = es gibt sie nicht mehr)
 *   neuLaden(): die Seite dahinter und die Daten neu holen
 *   rueckfrage(…): die Rückfrage von app.js */
export function wunschFenster({ gruppe, neuLaden, verwaltung, rueckfrage, toast, zu }) {
  let g = gruppe();
  if (!g) return null;
  const d = fenster({ titel: g.titel, klasse: 'wunsch-fenster', zu });

  const zeile = w => {
    const art = wegArt(w, verwaltung), n = standName();
    const wer = (vonWem([w]) + (w.mine ? ' ' + tr('(du)') : '')).trim();
    const dabei = w.dabei && !verwaltung ? tr('Du hast dich angeschlossen') : '';
    const einzeln = einzelName(w), lang = einzelLang(g.titel, w);
    const stand = w.state || 'open';
    return `<li class="wunsch-einzel">
      <span class="wunsch-einzel-text"><span class="wunsch-einzel-name">${escH(einzeln)}</span>
        <span class="wunsch-unter">${escH([wer, w.createdAt ? datum(w.createdAt) : '', dabei].filter(Boolean).join(' · '))}</span>
        ${w.note ? `<span class="wunsch-unter">${escH(tr('Notiz: {note}', { note: w.note }))}</span>` : ''}</span>
      ${verwaltung ? `<select class="takt wunsch-wahl" data-wunsch-wahl="${escH(w.id)}" aria-label="${escH(tr('Stand von „{titel}“', { titel: lang }))}">${
          Object.keys(n).map(k => `<option value="${k}"${k === stand ? ' selected' : ''}>${escH(n[k])}</option>`).join('')}</select>`
        : standMarke(stand, n[stand])}
      ${art ? `<button type="button" class="btn btn-round sm wunsch-weg" data-wunsch-weg="${escH(w.id)}"
          aria-label="${escH(art === 'dabei' ? tr('„{titel}“ nicht mehr wünschen', { titel: lang }) : tr('„{titel}“ löschen', { titel: lang }))}"
          title="${escH(art === 'dabei' ? tr('Nicht mehr wünschen') : tr('Löschen'))}"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 7h16M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2M6 7l1 12a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-12"/></svg></button>` : ''}
    </li>`;
  };

  const doppelte = () => {
    const nach = new Map();
    for (const w of g.wuensche) if (w.gruppe) nach.set(w.gruppe, [...(nach.get(w.gruppe) || []), w]);
    return [...nach.entries()].filter(([, l]) => l.length > 1);
  };

  const zeichnen = () => {
    const loeschbar = g.wuensche.filter(w => wegArt(w, verwaltung));
    const nurDabei = loeschbar.length && loeschbar.every(w => wegArt(w, verwaltung) === 'dabei');
    const doppel = verwaltung ? doppelte() : [];
    d.inhalt.innerHTML = `
      <div class="wunsch-kopf">
        ${wunschBild(g)}
        <div class="wunsch-kopf-text">
          ${wunschZusatz(g) ? `<span class="wunsch-unter">${escH(wunschZusatz(g))}</span>` : ''}
          ${wunschUmfang(g.wuensche) ? `<span class="wunsch-unter wunsch-umfang">${escH(wunschUmfang(g.wuensche))}</span>` : ''}
          ${gruppenStand(g, true)}
          ${wunschVerweise(g)}
        </div>
        ${g.itemId ? `<button type="button" class="btn btn-pill btn-pill--fill" data-wunsch-hin="${escH(g.itemId)}">${escH(tr('Ansehen'))}</button>` : ''}
      </div>
      ${verwaltung ? `<div class="wunsch-alle-knoepfe">${gruppenKnoepfe(g).map(([neu, text, rot]) =>
          `<button type="button" class="btn btn-pill btn-pill--fill${rot ? ' btn-pill--gefahr' : ''}" data-wunsch-alle="${neu}">${escH(text)}${
            wuenscheFuerStand(g.wuensche, neu).length > 1 ? ` (${wuenscheFuerStand(g.wuensche, neu).length})` : ''}</button>`).join('')}
        ${doppel.length ? `<button type="button" class="btn btn-pill btn-pill--fill" data-wunsch-doppel>${escH(tr('Doppelte zusammenführen'))}</button>` : ''}</div>` : ''}
      <p class="fenster-meldung" data-meldung hidden></p>
      <ul class="wunsch-einzeln">${g.wuensche.map(zeile).join('')}</ul>
      <div class="fenster-fuss">
        ${loeschbar.length > 1 ? `<button type="button" class="btn btn-pill btn-pill--gefahr" data-wunsch-alleweg>${escH(nurDabei ? tr('Alles nicht mehr wünschen') : tr('Alle {n} löschen', { n: loeschbar.length }))}</button>` : ''}
        <button type="button" class="btn btn-pill btn-pill--fill" data-fenster-zu>${escH(tr('Schliessen'))}</button>
      </div>`;
  };

  /* Während etwas läuft, ist das Fenster gesperrt; danach zeigt es den
     neuen Stand — oder schliesst sich, wenn nichts mehr da ist. */
  async function arbeiten(tun) {
    if (d.dataset.laeuft) return;
    d.dataset.laeuft = '1';
    d.inhalt.setAttribute('aria-busy', 'true');
    d.inhalt.querySelectorAll('button, select').forEach(x => { x.disabled = true; });
    let fehler = null;
    try {
      await tun((n, von) => { if (von > 1) meldung(d.inhalt, tr('{n} von {gesamt} …', { n: n + 1, gesamt: von }), 'info'); });
    } catch (err) { fehler = err; }
    await neuLaden().catch(() => {});
    delete d.dataset.laeuft;
    if (!d.isConnected) return;
    d.inhalt.removeAttribute('aria-busy');
    const neu = gruppe();
    if (!neu) {
      d.close();
      if (fehler) toast(fehlerText(fehler));
      return;
    }
    g = neu;
    zeichnen();
    if (fehler) meldung(d.inhalt, fehlerText(fehler));
    d.inhalt.querySelector('[data-fenster-zu]')?.focus({ preventScroll: true });
  }

  async function loeschen(liste) {
    const eins = liste.length === 1 ? liste[0] : null;
    const name = eins ? einzelLang(g.titel, eins) : g.titel;
    const nurDabei = liste.every(w => wegArt(w, verwaltung) === 'dabei');
    // Löscht die Verwaltung, was mehrere wünschten, ist es für alle weg.
    const leute = verwaltung ? werAlles(liste.filter(w => wegArt(w, verwaltung) === 'verwaltung')).length : 0;
    const ok = await rueckfrage(nurDabei
      ? { titel: tr('Nicht mehr wünschen?'), ja: tr('Nicht mehr wünschen'),
          text: tr('Du bist dann bei „{titel}“ nicht mehr dabei. Der Wunsch der anderen bleibt.', { titel: name }) }
      : { titel: eins ? tr('Wunsch löschen?') : tr('{n} Wünsche löschen?', { n: liste.length }), ja: tr('Löschen'), gefaehrlich: true,
          text: tr('„{titel}“ verschwindet aus der Liste.', { titel: name })
            + (leute > 1 ? ' ' + tr('Das gilt für alle, die sich den Titel gewünscht haben ({n} Personen).', { n: leute }) : '') });
    if (!ok) return;
    await arbeiten(async stand => {
      for (const [i, w] of liste.entries()) {
        stand(i, liste.length);
        if (wegArt(w, verwaltung) === 'verwaltung') await api.adminWunschLoeschen(w.id);
        else await api.wunschLoeschen(w.id);
      }
    });
  }

  d.addEventListener('change', e => {
    const sel = e.target.closest?.('[data-wunsch-wahl]');
    if (sel) arbeiten(() => api.adminWishState(sel.dataset.wunschWahl, sel.value));
  });
  d.addEventListener('click', e => {
    const k = e.target instanceof Element ? e.target.closest('button') : null;
    if (!k) return;
    if (k.dataset.wunschHin) { d.close(); return d.dispatchEvent(new CustomEvent('ansehen', { detail: k.dataset.wunschHin })); }
    if (k.dataset.wunschWeg) return loeschen(g.wuensche.filter(w => w.id === k.dataset.wunschWeg));
    if (k.hasAttribute('data-wunsch-alleweg')) return loeschen(g.wuensche.filter(w => wegArt(w, verwaltung)));
    if (k.dataset.wunschAlle) return arbeiten(stand => wuenscheStandSetzen(g.wuensche, k.dataset.wunschAlle, stand));
    if (k.hasAttribute('data-wunsch-doppel')) {
      return arbeiten(async () => {
        for (const [haupt, l] of doppelte()) {
          const erster = l.find(w => w.id === haupt) || l[0];
          await api.adminWuenscheZusammenfuehren(erster.id, l.filter(w => w !== erster).map(w => w.id));
        }
      });
    }
  });
  zeichnen();
  return d;
}

/* ---------------------------------------------------------- Verhalten */

function stand(form) {
  if (!form._wunsch) form._wunsch = { liste: [], aktiv: -1, timer: 0, nr: 0, ohne: false, text: '' };
  return form._wunsch;
}

function zu(form) {
  const st = stand(form), feld = form.title, liste = form.querySelector('[role="listbox"]');
  st.aktiv = -1;
  if (liste) { liste.hidden = true; liste.innerHTML = ''; }
  feld?.setAttribute('aria-expanded', 'false');
  feld?.removeAttribute('aria-activedescendant');
}

function zeichnen(form) {
  const st = stand(form), feld = form.title, liste = form.querySelector('[role="listbox"]');
  const name = feld.value.trim();
  if (!liste) return;
  if (!st.liste.length && !name) return zu(form);
  const id = liste.id;
  const zeilen = st.liste.map((v, i) => {
    const marke = v.schonDa
      ? `<span class="wv-marke wv-marke--da">${escH(tr('Schon da — ansehen'))}</span>`
      : v.schonGewuenscht ? `<span class="wv-marke">${escH(tr('Schon gewünscht'))}</span>` : '';
    const zusatz = [v.jahr ? String(v.jahr) : '', artName(v.art), v.originaltitel || ''].filter(Boolean).map(escH).join(' · ');
    const staffeln = v.schonDa ? staffelStand(v.staffeln) : '';
    const zeile = `<div class="wv" role="option" id="${id}-${i}" aria-selected="false" data-wv="${i}">
      <span class="wv-bild">${v.poster ? `<img src="${escH(mitSchluessel(v.poster))}" alt="" loading="lazy">` : ''}</span>
      <span class="wv-text"><span class="wv-titel">${escH(v.titel)}</span><span class="wv-zusatz">${zusatz}</span>
        ${staffeln ? `<span class="wv-zusatz wv-staffeln">${escH(staffeln)}</span>` : ''}</span>
      ${marke}</div>`;
    return zeile + (v.schonDa ? staffelOptionen(v, i, id) : '');
  });
  // Immer da: mit dem Namen allein wünschen.
  zeilen.push(`<div class="wv wv--name" role="option" id="${id}-name" aria-selected="false" data-wv="name">
    <span class="wv-text"><span class="wv-titel">${escH(tr('Nur den Namen wünschen'))}</span>
    <span class="wv-zusatz">„${escH(name)}“</span></span></div>`);
  liste.innerHTML = zeilen.join('');
  liste.hidden = false;
  feld.setAttribute('aria-expanded', 'true');
  st.aktiv = Math.min(st.aktiv, st.liste.length);
  markieren(form);
  const status = form.querySelector('[data-wunsch-status]');
  if (status) status.textContent = st.liste.length
    ? tr('{n} Vorschläge – mit den Pfeiltasten auswählen', { n: st.liste.length })
    : tr('Keine Vorschläge – Enter wünscht den Namen');
}

/* Bei einer Serie, die schon da ist, aber Staffeln fehlen: je fehlender
   Staffel eine eigene Zeile „Staffel 2 wünschen" (gewöhnliche Optionen der
   Liste, mit den Pfeiltasten erreichbar), bei mehreren dazu „Alle fehlenden
   Staffeln wünschen". „Schon da — ansehen" bleibt die Zeile darüber. */
function staffelOptionen(v, i, id) {
  const fehlt = v.staffeln?.fehlend || [];
  if (!fehlt.length) return '';
  const zeilen = fehlt.map(f => {
    const marke = f.wunsch ? `<span class="wv-marke wv-marke--gewuenscht">${escH(tr('Gewünscht'))}</span>`
      : f.schonGewuenscht ? `<span class="wv-marke">${escH(tr('Schon gewünscht'))}</span>` : '';
    const zusatz = [f.name && f.name !== tr('Staffel {n}', { n: f.nr }) ? f.name : '',
      f.folgen ? tr('{n} Folgen', { n: f.folgen }) : ''].filter(Boolean).map(escH).join(' · ');
    return `<div class="wv wv--staffel" role="option" id="${id}-${i}-s${f.nr}" aria-selected="false" data-wv="s:${i}:${f.nr}">
      <span class="wv-plus" aria-hidden="true">+</span>
      <span class="wv-text"><span class="wv-titel">${escH(tr('Staffel {n} wünschen', { n: f.nr }))}</span>
        ${zusatz ? `<span class="wv-zusatz">${zusatz}</span>` : ''}</span>${marke}</div>`;
  });
  const offen = fehlt.filter(f => !f.wunsch);
  if (fehlt.length > 1 && offen.length > 1) {
    zeilen.push(`<div class="wv wv--staffel" role="option" id="${id}-${i}-alle" aria-selected="false" data-wv="s:${i}:alle">
      <span class="wv-plus" aria-hidden="true">+</span>
      <span class="wv-text"><span class="wv-titel">${escH(tr('Alle fehlenden Staffeln wünschen'))}</span>
        <span class="wv-zusatz">${escH(tr('Staffeln {liste}', { liste: staffelListe(offen.map(f => f.nr)) }))}</span></span></div>`);
  }
  return zeilen.join('');
}

function markieren(form) {
  const st = stand(form), feld = form.title;
  const optionen = [...form.querySelectorAll('[role="option"]')];
  optionen.forEach((o, i) => o.setAttribute('aria-selected', i === st.aktiv ? 'true' : 'false'));
  const aktiv = optionen[st.aktiv];
  if (aktiv) {
    feld.setAttribute('aria-activedescendant', aktiv.id);
    aktiv.scrollIntoView({ block: 'nearest' });
  } else {
    feld.removeAttribute('aria-activedescendant');
  }
}

async function holen(form) {
  const st = stand(form), feld = form.title;
  const text = feld.value.trim();
  if (st.ohne) return;
  if (text.length < 2) { st.liste = []; st.text = text; return text ? zeichnen(form) : zu(form); }
  const nr = ++st.nr;
  let antwort;
  try {
    antwort = await api.wishSuggestions(text);
  } catch (err) {
    // Gebremst oder nicht erreichbar: die alten Vorschläge bleiben, der
    // Name lässt sich trotzdem wünschen.
    if (nr === st.nr && document.activeElement === feld) zeichnen(form);
    return;
  }
  if (nr !== st.nr || !form.isConnected) return; // inzwischen weitergetippt
  if (antwort?.ohneSchluessel) { st.ohne = true; return zu(form); }
  st.liste = antwort?.vorschlaege || [];
  st.text = text;
  st.aktiv = -1;
  if (document.activeElement === feld) zeichnen(form);
}

/* Einmal einrichten — über Ereignisse am Wurzelelement, weil app.js die
 * Seiten bei jedem Zeichnen neu aufbaut.
 *   gewuenscht(wunsch, schonGewuenscht): nach dem Abschicken
 *   ansehen(itemId): zur Titelseite
 *   fehler(meldung) */
export function wunschFeldEinrichten(wurzel, { gewuenscht, ansehen, fehler, staffelnGewuenscht }) {
  /* Fehlende Staffeln einer Serie wünschen, die schon da ist — eine nach
     der anderen; jede ist ein eigener Wunsch. */
  async function staffelnAbschicken(form, v, nummern) {
    if (form.dataset.laeuft || !nummern.length) return;
    form.dataset.laeuft = '1';
    form.setAttribute('aria-busy', 'true');
    zu(form);
    let n = 0, dabei = false, letzter = null;
    try {
      for (const nr of nummern) {
        const w = await api.wish(v.titel, v.jahr || 0, { art: 'series', tmdbId: v.tmdbId, staffel: nr });
        const f = (v.staffeln?.fehlend || []).find(x => x.nr === nr);
        if (f) f.wunsch = { id: w?.id || '', state: w?.state || 'open' };
        dabei = dabei || !!w?.dabei;
        letzter = w;
        n++;
      }
    } catch (err) {
      if (!n) fehler(err.message);
    } finally {
      delete form.dataset.laeuft;
      form.removeAttribute('aria-busy');
    }
    if (n > 1 && staffelnGewuenscht) await staffelnGewuenscht(n);
    else if (n) await gewuenscht(letzter, dabei);
  }

  async function abschicken(form, v) {
    if (form.dataset.laeuft) return;
    const feld = form.title;
    const name = feld.value.trim();
    if (!v && !name) return feld.focus();
    if (v?.schonDa && v.itemId) { zu(form); return ansehen(v.itemId); }
    form.dataset.laeuft = '1';
    form.setAttribute('aria-busy', 'true');
    zu(form);
    try {
      const w = v
        ? await api.wish(v.titel, v.jahr || 0, { art: v.art, tmdbId: v.tmdbId, imdbId: v.imdbId || '', originaltitel: v.originaltitel || '' })
        : await api.wish(name, 0);
      feld.value = '';
      stand(form).liste = [];
      await gewuenscht(w, !!(v?.schonGewuenscht || w?.dabei));
    } catch (err) {
      if (err.schonDa?.itemId) schonDaZeigen(form, err.schonDa);
      else fehler(err.message);
    } finally {
      delete form.dataset.laeuft;
      form.removeAttribute('aria-busy');
    }
  }

  /* Steht der Titel schon in der Bibliothek, sagt das Feld es gleich
     darunter — mit einem Knopf zur Titelseite statt eines Wunschs. */
  function schonDaZeigen(form, da) {
    form.querySelector('.wunsch-schon-da')?.remove();
    const name = da.jahr ? `${da.titel} (${da.jahr})` : da.titel;
    form.insertAdjacentHTML('beforeend', `<p class="wunsch-schon-da" role="status">
      <span>${escH(tr('Schon da: {titel}', { titel: name }))}</span>
      <button type="button" class="btn btn-pill btn-pill--fill wunsch-ansehen" data-wunsch-ansehen="${escH(da.itemId)}">${escH(tr('Ansehen'))}</button></p>`);
  }

  function waehlen(form, schluessel) {
    const st = stand(form);
    if (typeof schluessel === 'string' && schluessel.startsWith('s:')) {
      const [, i, nr] = schluessel.split(':');
      const v = st.liste[Number(i)];
      if (!v) return;
      const fehlt = v.staffeln?.fehlend || [];
      return staffelnAbschicken(form, v, nr === 'alle' ? fehlt.filter(f => !f.wunsch).map(f => f.nr) : [Number(nr)]);
    }
    if (schluessel === 'name' || schluessel === st.liste.length) return abschicken(form, null);
    const v = st.liste[Number(schluessel)];
    if (v) return abschicken(form, v);
  }

  wurzel.addEventListener('input', e => {
    const feld = e.target;
    if (!(feld instanceof HTMLInputElement) || !feld.matches('[data-wunschfeld] input[role="combobox"]')) return;
    const form = feld.form, st = stand(form);
    clearTimeout(st.timer);
    form.querySelector('.wunsch-schon-da')?.remove();
    // Die Zeile „Nur den Namen" folgt dem Tippen sofort, die Vorschläge
    // nach einer kurzen Pause.
    if (st.liste.length || feld.value.trim()) zeichnen(form); else zu(form);
    st.timer = setTimeout(() => holen(form), WARTEN_MS);
  });

  wurzel.addEventListener('keydown', e => {
    const feld = e.target;
    if (!(feld instanceof HTMLInputElement) || !feld.matches('[data-wunschfeld] input[role="combobox"]')) return;
    const form = feld.form, st = stand(form);
    const offen = feld.getAttribute('aria-expanded') === 'true';
    const anzahl = form.querySelectorAll('[role="option"]').length;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!offen) { zeichnen(form); if (!feld.value.trim()) return; }
      const n = form.querySelectorAll('[role="option"]').length;
      if (!n) return;
      st.aktiv = e.key === 'ArrowDown' ? (st.aktiv + 1) % n : (st.aktiv <= 0 ? n - 1 : st.aktiv - 1);
      markieren(form);
    } else if (e.key === 'Enter' && offen && st.aktiv >= 0 && st.aktiv < anzahl) {
      e.preventDefault();
      const o = form.querySelectorAll('[role="option"]')[st.aktiv];
      waehlen(form, o?.dataset.wv);
    } else if (e.key === 'Escape' && offen) {
      // Erst die Liste zu; ein zweites Escape gibt das Feld frei.
      e.preventDefault();
      e.stopPropagation();
      zu(form);
    } else if (e.key === 'Tab') {
      zu(form);
    }
  });

  // Ein Klick in die Liste nimmt dem Feld den Fokus nicht.
  wurzel.addEventListener('mousedown', e => {
    if (e.target instanceof Element && e.target.closest('[data-wunschfeld] [role="listbox"]')) e.preventDefault();
  });

  wurzel.addEventListener('click', e => {
    if (!(e.target instanceof Element)) return;
    const o = e.target.closest('[data-wunschfeld] [role="option"]');
    if (o) { e.preventDefault(); e.stopPropagation(); return waehlen(o.closest('form'), o.dataset.wv); }
    const ansehenKnopf = e.target.closest('[data-wunsch-ansehen]');
    if (ansehenKnopf) { e.preventDefault(); e.stopPropagation(); return ansehen(ansehenKnopf.dataset.wunschAnsehen); }
  }, true);

  wurzel.addEventListener('focusout', e => {
    const form = e.target instanceof Element ? e.target.closest('[data-wunschfeld]') : null;
    if (!form) return;
    setTimeout(() => { if (!form.contains(document.activeElement)) zu(form); }, 0);
  });

  wurzel.addEventListener('focusin', e => {
    const feld = e.target;
    if (!(feld instanceof HTMLInputElement) || !feld.matches('[data-wunschfeld] input[role="combobox"]')) return;
    const st = stand(feld.form);
    if (feld.value.trim() && (st.text === feld.value.trim())) zeichnen(feld.form);
  });

  // Enter ohne gewählten Vorschlag, der Knopf „Wünschen": der Name allein.
  wurzel.addEventListener('submit', e => {
    const form = e.target;
    if (!(form instanceof HTMLFormElement) || !form.matches('[data-wunschfeld]')) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    abschicken(form, null);
  }, true);

  return {
    /* Nach dem Zeichnen: ein vorbelegtes Feld (aus der Suche) fragt gleich. */
    nachZeichnen() {
      const feld = wurzel.querySelector('[data-wunschfeld] input[data-wunsch-sofort]');
      if (!feld || feld.dataset.gefragt) return;
      feld.dataset.gefragt = '1';
      feld.focus();
      feld.setSelectionRange(feld.value.length, feld.value.length);
      holen(feld.form);
    },
  };
}
