// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Neu kodieren und Umwandlungs-Helfer in der Verwaltung.
 *
 * Alte Bildformate (DivX/XviD, MPEG-2, WMV, VC-1 …) lassen sich nicht nur
 * umpacken wie unter Aufräumen › Ältere Dateiformate: Das Bild muss neu
 * gerechnet werden, nach HEVC oder H.264 in MKV. Das übernimmt meist ein
 * zweiter Rechner mit Grafikkarte, der „Helfer"; der Server führt die
 * Warteschlange und tauscht die Datei aus (Bauplan:
 * docs/entwicklung/umwandlungs-helfer.md, Abschnitt „Verwaltungs-API").
 *
 * Eine Seite der Verwaltung (adminKodieren) mit vier Teilen: Helfer,
 * Warteschlange, was neu kodiert werden kann, Einstellungen. app.js lädt
 * die Daten (kodierenLaden) und rahmt die Seite (kodierenSeite); alles
 * andere — Klicks, Formular, Nachfragen — lebt hier.
 *
 * Nachgefragt wird nur, solange die Seite offen und sichtbar ist und etwas
 * läuft oder wartet (alle paar Sekunden); dabei werden nur die Teile neu
 * gezeichnet, die sich ändern. Die Einstellungen bleiben, wie sie gerade
 * getippt werden. */

import { api } from './api.js';
import { tr, texte, zahl, datumZeit } from './sprache.js';
import { U, escH, fenster } from './fenster.js';
import { plusGesperrt, plusAbzeichen } from './plus.js';

export const ANSICHT = 'adminKodieren';

// Bildformate in Worten (ffprobe-Namen). Unbekannte in Grossbuchstaben.
const CODEC_NAMEN = {
  mpeg4: 'DivX/XviD', msmpeg4v1: 'MS-MPEG-4 v1', msmpeg4v2: 'MS-MPEG-4 v2', msmpeg4v3: 'DivX 3', // sprache: fest
  wmv1: 'WMV 7', wmv2: 'WMV 8', wmv3: 'WMV 9', vc1: 'VC-1', mpeg1video: 'MPEG-1', mpeg2video: 'MPEG-2', // sprache: fest
  rv10: 'RealVideo', rv20: 'RealVideo', rv30: 'RealVideo', rv40: 'RealVideo', h263: 'H.263', flv1: 'Sorenson (FLV)', // sprache: fest
  vp6: 'VP6', vp6f: 'VP6', theora: 'Theora', svq3: 'Sorenson 3', cinepak: 'Cinepak', indeo5: 'Indeo', // sprache: fest
  hevc: 'HEVC', h264: 'H.264', av1: 'AV1', vp9: 'VP9', // sprache: fest
};
export const codecName = c => CODEC_NAMEN[c] || String(c || '').toUpperCase();
// Was beim Titel „Neu kodieren" anbietet (wie kodieren.BrauchtNeukodieren).
const ALT = new Set(['mpeg4', 'msmpeg4v1', 'msmpeg4v2', 'msmpeg4v3', 'wmv1', 'wmv2', 'wmv3', 'vc1', 'mpeg1video',
  'mpeg2video', 'rv10', 'rv20', 'rv30', 'rv40', 'h263', 'flv1', 'vp6', 'vp6f', 'theora', 'svq3', 'cinepak', 'indeo5']);
export const brauchtNeukodieren = c => ALT.has(String(c || '').toLowerCase());
// Für „Automatisch neu kodieren": immer diese, dazu alles, was in der
// Mediathek vorkommt.
const AUTO_VORSCHLAG = ['mpeg4', 'msmpeg4v3', 'wmv3', 'vc1', 'mpeg2video'];

const VERFAHREN = { nvenc: 'NVIDIA NVENC', qsv: 'Intel Quick Sync', amf: 'AMD AMF', vaapi: 'VAAPI' }; // sprache: fest
const verfahrenName = v => (v === 'software' ? tr('Prozessor') : VERFAHREN[v] || v || '');
const SCHRITT = texte({
  wartet: 'Wartet', vergeben: 'Wird gestartet …', laedt: 'Wird geladen …', kodiert: 'Wird kodiert …',
  hochladen: 'Wird hochgeladen …', pruefen: 'Wird geprüft …', fertig: 'Fertig', fehler: 'Gescheitert', abgebrochen: 'Abgebrochen',
});
const GRUND = texte({
  hand: 'von Hand pausiert', zeitfenster: 'ausserhalb des Zeitfensters', benutzung: 'der Rechner wird benutzt',
  vollbild: 'ein Spiel oder Vollbild läuft', platz: 'zu wenig Platz im Arbeitsordner', verwaltung: 'hier in der Verwaltung pausiert',
  wiedergabe: 'auf dem Rechner läuft ein Film',
});
// Warum eine Grafikkarte des Helfers nicht kodiert (helferapi.Grund…).
const FEHLGRUND = texte({
  treiber_alt: 'Grafiktreiber zu alt', kein_treiber: 'Grafiktreiber fehlt oder lässt sich nicht laden',
  nicht_faehig: 'die Karte kann so nicht kodieren', besetzt: 'keine freie Kodier-Sitzung – läuft ein anderes Programm oder Remotedesktop?',
  zeit: 'der Test hing', ffmpeg: 'das FFmpeg dieses Helfers kennt das Verfahren nicht', unbekannt: 'unbekannter Fehler',
});
const fehlgrund = f => (f.grund === 'treiber_alt' && f.treiber
  ? tr('Grafiktreiber zu alt (nötig: {v} oder neuer)', { v: f.treiber })
  : FEHLGRUND[f.grund] || FEHLGRUND.unbekannt);
const LAEUFT = new Set(['vergeben', 'laedt', 'kodiert', 'hochladen', 'pruefen']);
const ERLEDIGT = new Set(['fertig', 'fehler', 'abgebrochen']);

const voll = () => !!(U.S?.me?.account?.isOwner || U.S?.me?.account?.vollzugriff);
const groesse = b => {
  if (!b) return '';
  const gb = b / 1073741824;
  return gb >= 1 ? tr('{n} GB', { n: zahl(gb, { maximumFractionDigits: gb >= 10 ? 0 : 1 }) })
    : tr('{n} MB', { n: zahl(b / 1048576, { maximumFractionDigits: 0 }) });
};
const restText = sek => !sek ? '' : sek < 90 ? tr('noch knapp eine Minute')
  : sek < 5400 ? tr('noch etwa {n} Min.', { n: Math.round(sek / 60) }) : tr('noch etwa {n} Std.', { n: zahl(sek / 3600, { maximumFractionDigits: 1 }) });
const svg = (d, s = 16, w = 2) => U.svg ? U.svg(d, s, w) : '';

/* ---------------------------------------------------------------- Laden */

// Alle vier zugleich. Fehlt ein Teil (ältere Fassung des Servers, keine
// Rechte), bleibt er leer — die Seite zeigt den Rest.
export async function kodierenLaden() {
  const leise = p => p.catch(err => ({ fehler: err?.message || tr('Unerwarteter Fehler.'), status: err?.status }));
  const [helfer, kodieren, kandidaten, einstellungen] = await Promise.all([
    leise(api.call('/admin/helfer')), leise(api.call('/admin/kodieren')),
    leise(api.call('/admin/kodieren/kandidaten')), leise(api.call('/admin/kodieren/einstellungen'))]);
  entwurf = einstellungen && !einstellungen.fehler ? { ...einstellungen, autoCodecs: [...(einstellungen.autoCodecs || [])] } : null;
  auswahl.clear();
  return { helfer, kodieren, kandidaten, einstellungen };
}

const daten = () => (U.S?.view === ANSICHT ? U.S.data || {} : {});
const ohnePlus = () => daten().helfer?.plus === false || plusGesperrt('helfer');

/* ---------------------------------------------------------------- Seite */

export function kodierenSeite() {
  const d = daten();
  // Nach dem Zeichnen: nachfragen, falls etwas läuft (sonst nichts).
  if (U.S?.view === ANSICHT) setTimeout(() => beobachten(), 0);
  if (d.helfer?.status === 404 && d.kodieren?.status === 404) {
    return `<div class="group group--inset" style="margin-top:24px"><div class="row" style="min-height:56px">
      <span class="t-sub c-2">${escH(tr('Dieser Server kennt das Neu-Kodieren noch nicht. Bitte Bobcine aktualisieren.'))}</span></div></div>`;
  }
  return `${plusHinweis()}
    <section style="margin-top:24px" aria-labelledby="hk-h-helfer">
      <div class="section-h" id="hk-h-helfer">${escH(tr('Helfer'))}</div>
      <div data-hk-helfer>${helferListe()}</div>
      <p class="t-caption c-2" style="margin:8px 16px 0;line-height:1.5">${escH(tr('Ein Helfer ist ein zweiter Rechner, am besten mit Grafikkarte. Er holt sich Filme mit alten Bildformaten, rechnet sie neu und schickt sie zurück; Bobcine prüft das Ergebnis und tauscht die Datei aus. Der Helfer sieht nur die einzelne Datei, keine Mediathek.'))}</p>
    </section>
    <section style="margin-top:26px" aria-labelledby="hk-h-schlange">
      <div data-hk-schlange>${warteschlange()}</div>
    </section>
    <section style="margin-top:26px" aria-labelledby="hk-h-kandidaten">${kandidatenTeil()}</section>
    <section style="margin-top:26px" aria-labelledby="hk-h-einst" data-hk-einst>${einstellungenTeil()}</section>
    <div style="height:40px"></div>`;
}

function plusHinweis() {
  if (!ohnePlus()) return '';
  return `<div class="group group--inset" style="margin-top:22px"><div class="row" style="min-height:56px;gap:12px">
    <span style="flex:1;min-width:0"><span class="t-body">${escH(tr('Umwandlungs-Helfer gehören zu Bobcine Plus'))}${plusAbzeichen('helfer')}</span>
      <span class="t-caption c-2" style="display:block">${escH(tr('Ohne Plus lassen sich keine Helfer koppeln. Die Warteschlange und die Einstellungen bleiben sichtbar.'))}</span></span>
    <button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-plus-blatt="helfer">${escH(tr('Mehr erfahren'))}</button></div></div>`;
}

/* ---------------------------------------------------------------- Helfer */

function zuletztText(t) {
  if (!t) return tr('noch nie gesehen');
  const ms = t * 1000, vor = Date.now() - ms;
  if (vor < 120000) return tr('gerade eben');
  if (vor < 3600000) return tr('vor {n} Min.', { n: Math.round(vor / 60000) });
  return tr('zuletzt {wann}', { wann: datumZeit(ms, { dateStyle: 'medium', timeStyle: 'short' }) });
}

function helferZeile(h, auftraege) {
  const k = (h.kodierer || []).find(x => x.verfahren === h.gewaehlt) || (h.kodierer || [])[0];
  const geraet = [k?.geraet || (h.docker ? tr('Docker') : ''), (k?.codecs || []).map(codecName).join(', '),
    h.gewaehlt ? verfahrenName(h.gewaehlt) : ''].filter(Boolean).join(' · ');
  // Karten, die da sind, aber nicht kodieren — sonst rätselt man, warum
  // der Prozessor rechnet.
  const fehl = (h.fehlversuche || []).map(f => `<span class="t-caption auslass-fehler" style="display:block"${f.text ? ` title="${escH(f.text)}"` : ''}>${
    escH(tr('{geraet} wird nicht benutzt: {grund}', { geraet: f.geraet || verfahrenName(f.verfahren), grund: fehlgrund(f) }))}</span>`).join('');
  const a = h.auftrag ? auftraege.find(x => x.id === h.auftrag) : null;
  let zustand;
  if (!h.online) zustand = tr('offline · {wann}', { wann: zuletztText(h.zuletzt) });
  else if (h.pausiertHier) zustand = tr('Pausiert – {grund}', { grund: GRUND.verwaltung });
  else if (h.pausiert) zustand = tr('Pausiert – {grund}', { grund: GRUND[h.grund] || h.grund || GRUND.hand });
  else if (a) zustand = tr('Arbeitet an „{titel}“ · {p} %', { titel: a.titel || a.name || '', p: Math.round((a.anteil || 0) * 100) });
  else if (h.auftrag) zustand = tr('Arbeitet');
  else zustand = tr('Bereit');
  const id = 'hk-mehr-' + h.id;
  const punkt = !h.online ? 'aus' : (h.pausiert || h.pausiertHier) ? 'pause' : 'an';
  const punktText = { aus: tr('offline'), pause: tr('pausiert'), an: tr('online') }[punkt];
  return `<div class="row hk-helfer" style="min-height:64px;gap:12px">
    <span class="hk-punkt hk-punkt--${punkt}" role="img" aria-label="${escH(punktText)}" title="${escH(punktText)}"></span>
    <span style="flex:1;min-width:0">
      <span class="t-body hk-name">${escH(h.name || tr('Helfer'))}</span>
      ${geraet ? `<span class="t-caption c-2" style="display:block">${escH(geraet)}</span>` : ''}
      ${fehl}
      <span class="t-caption ${h.online && !h.pausiert && !h.pausiertHier ? 'c-2' : 'hk-gedaempft'}" style="display:block">${escH(zustand)}</span></span>
    <div class="mehr-huelle">
      <button class="btn btn-round sm btn-round--fill" data-mehrmenue aria-haspopup="menu" aria-expanded="false" aria-controls="${escH(id)}"
        aria-label="${escH(tr('Weitere Aktionen für {name}', { name: h.name || '' }))}">${svg('<circle cx="5" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="19" cy="12" r="1.3"/>', 18, 2)}</button>
      <div class="mehr-menue mehr-menue--rechts popover glass" id="${escH(id)}" role="menu" aria-label="${escH(h.name || '')}" hidden>
        <button role="menuitem" tabindex="-1" class="mehr-eintrag" data-hk-umbenennen="${escH(h.id)}">${escH(tr('Umbenennen …'))}</button>
        <button role="menuitem" tabindex="-1" class="mehr-eintrag" data-hk-pause="${escH(h.id)}" data-an="${h.pausiertHier ? '0' : '1'}">${escH(h.pausiertHier ? tr('Fortsetzen') : tr('Pausieren'))}</button>
        <button role="menuitem" tabindex="-1" class="mehr-eintrag mehr-eintrag--gefahr" data-hk-entfernen="${escH(h.id)}">${escH(tr('Entfernen …'))}</button>
      </div></div></div>`;
}

function helferListe() {
  const d = daten();
  const liste = d.helfer?.helfer || [];
  const auftraege = d.kodieren?.auftraege || [];
  const fehler = d.helfer?.fehler && d.helfer.status !== 404 ? `<div class="row"><span class="t-caption auslass-fehler">${escH(d.helfer.fehler)}</span></div>` : '';
  const zeilen = liste.map(h => helferZeile(h, auftraege)).join('');
  const leer = !liste.length && !fehler ? `<div class="row" style="min-height:56px"><span class="t-sub c-2">${escH(tr('Noch kein Helfer gekoppelt. Ohne Helfer rechnet der Server selbst – so, wie unten unter „Server rechnet selbst“ eingestellt.'))}</span></div>` : '';
  // Ohne Plus öffnet der Knopf das Blatt mit dem Nutzen (plus.js).
  const darf = !ohnePlus();
  return `<div class="group group--inset">${fehler}${zeilen}${leer}
    ${voll() ? `<div class="row" style="min-height:52px"><button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" ${darf ? 'data-hk-hinzufuegen' : 'data-plus-blatt="helfer"'}>${svg('<path d="M12 5v14M5 12h14"/>', 14, 2.4)} ${escH(tr('Helfer hinzufügen'))}</button></div>` : ''}</div>`;
}

/* ---------------------------------------------------------------- Warteschlange */

let erledigtOffen = false;

function auftragZeile(a) {
  const titel = escH(a.titel || a.name || '');
  const von = [codecName(a.von) && `${codecName(a.von)} → ${codecName(a.ziel)}`, a.verfahren ? verfahrenName(a.verfahren) : '',
    a.helfer === 'nas' ? tr('auf dem Server') : a.helfer].filter(Boolean).join(' · ');
  const datei = a.name && a.name !== a.titel ? `<div class="mono c-2 pfad-kurz" title="${escH(a.name)}">${escH(a.name)}</div>` : '';
  if (LAEUFT.has(a.status)) {
    const p = Math.round((a.anteil || 0) * 100);
    const rest = restText(a.restSek);
    return `<div class="orow hk-auftrag" style="height:auto;padding:12px 16px;display:block">
      <div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap">
        <div class="t-body" style="flex:1 1 220px;min-width:0">${titel}</div>
        <button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-hk-abbrechen="${escH(a.id)}">${escH(tr('Abbrechen'))}</button></div>
      ${datei}
      <div class="auslass-fortschritt" style="margin-top:8px" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${p}" aria-label="${escH(tr('Neu kodieren: {titel}', { titel: a.titel || a.name || '' }))}"><span style="width:${p}%"></span></div>
      <div class="t-caption c-2" style="margin-top:6px">${escH([`${SCHRITT[a.status] || a.status} ${p} %`, rest, von].filter(Boolean).join(' · '))}</div></div>`;
  }
  if (a.status === 'wartet') {
    return `<div class="orow hk-auftrag" style="height:auto;padding:10px 16px;gap:10px">
      <div style="flex:1;min-width:0"><div class="t-body">${titel}</div>
        <div class="t-caption c-2">${escH([SCHRITT.wartet, von, a.prioritaet ? tr('Priorität {n}', { n: a.prioritaet }) : ''].filter(Boolean).join(' · '))}</div></div>
      <button type="button" class="btn btn-round sm btn-round--fill" data-hk-prio="${escH(a.id)}" data-um="1" aria-label="${escH(tr('Weiter nach vorn'))}" title="${escH(tr('Weiter nach vorn'))}">${svg('<path d="M6 15l6-6 6 6"/>', 16, 2.2)}</button>
      <button type="button" class="btn btn-round sm btn-round--fill" data-hk-prio="${escH(a.id)}" data-um="-1" aria-label="${escH(tr('Weiter nach hinten'))}" title="${escH(tr('Weiter nach hinten'))}">${svg('<path d="M6 9l6 6 6-6"/>', 16, 2.2)}</button>
      <button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-hk-abbrechen="${escH(a.id)}">${escH(tr('Entfernen'))}</button></div>`;
  }
  const badge = a.status === 'fertig' ? 'badge--gruen' : a.status === 'fehler' ? 'badge--rot' : 'badge--grau';
  return `<div class="orow hk-auftrag" style="height:auto;padding:10px 16px;gap:10px">
    <div style="flex:1;min-width:0"><div class="t-body" style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">${titel}
      <span class="badge ${badge}">${escH(SCHRITT[a.status] || a.status)}</span></div>
      <div class="t-caption c-2">${escH(von)}</div>
      ${a.status === 'fehler' && a.fehler ? `<div class="t-caption auslass-fehler" style="margin-top:2px;overflow-wrap:anywhere">${escH(a.fehler)}</div>` : ''}</div>
    ${a.status !== 'fertig' ? `<button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-hk-neu="${escH(a.id)}">${escH(tr('Neu starten'))}</button>` : ''}
    <button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-hk-weg="${escH(a.id)}">${escH(tr('Entfernen'))}</button></div>`;
}

function warteschlange() {
  const d = daten();
  const alle = d.kodieren?.auftraege || [];
  const z = d.kodieren?.zaehler || {};
  const offen = alle.filter(a => !ERLEDIGT.has(a.status));
  const erledigt = alle.filter(a => ERLEDIGT.has(a.status));
  const kopf = [z.laeuft ? tr('{n} läuft', { n: z.laeuft }) : '', z.wartet ? tr('{n} warten', { n: z.wartet }) : '',
    z.fehler ? tr('{n} gescheitert', { n: z.fehler }) : ''].filter(Boolean).join(' · ');
  const fehler = d.kodieren?.fehler && d.kodieren.status !== 404 ? `<div class="row"><span class="t-caption auslass-fehler">${escH(d.kodieren.fehler)}</span></div>` : '';
  const inhalt = offen.map(auftragZeile).join('') || (!fehler ? `<div class="row" style="min-height:52px"><span class="t-sub c-2">${escH(tr('Nichts in der Warteschlange.'))}</span></div>` : '');
  return `<div class="section-h" id="hk-h-schlange">${escH(tr('Warteschlange'))}${kopf ? ` · <span class="tnum">${escH(kopf)}</span>` : ''}</div>
    <div class="group group--inset">${fehler}${inhalt}
      ${erledigt.length ? `<details class="auslass" data-hk-erledigt${erledigtOffen ? ' open' : ''}>
        <summary class="auslass-kopf">
          <span class="auslass-chev" aria-hidden="true">${svg('<path d="M9 5l7 7-7 7"/>', 13, 2.6)}</span>
          <span class="t-body auslass-titel">${escH(tr('Erledigt'))}</span>
          <span class="t-caption c-2 auslass-ort">${escH(tr('die letzten 30 Tage'))}</span>
          <span class="auslass-zahl">${erledigt.length}</span></summary>
        <div>${erledigt.map(auftragZeile).join('')}</div></details>` : ''}</div>`;
}

/* ---------------------------------------------------------------- Kandidaten */

const auswahl = new Set();

function kandidatenTeil() {
  const k = daten().kandidaten || {};
  const titel = `<div class="section-h" id="hk-h-kandidaten">${escH(tr('Alte Bildformate · {n}', { n: k.gesamt || 0 }))}</div>`;
  if (k.fehler) return titel + (k.status === 404 ? '' : `<div class="group group--inset"><div class="row"><span class="t-caption auslass-fehler">${escH(k.fehler)}</span></div></div>`);
  const dateien = k.dateien || [];
  if (!dateien.length && !(k.codecs || []).length) {
    return titel + `<div class="group group--inset"><div class="row" style="min-height:52px"><span class="t-sub c-2">${escH(tr('Alle Filme haben ein modernes Bildformat. Hier gibt es nichts neu zu kodieren.'))}</span></div></div>`;
  }
  const codecs = (k.codecs || []).map(c => `<div class="row" style="min-height:52px;gap:12px">
      <span style="flex:1;min-width:0"><span class="t-body">${escH(c.name || codecName(c.codec))}</span>
        <span class="t-caption c-2" style="display:block">${escH(tr('{n} Dateien · {groesse}', { n: c.anzahl || 0, groesse: groesse(c.bytes) }))}</span></span>
      ${voll() ? `<button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-hk-codec="${escH(c.codec)}">${escH(tr('Alle neu kodieren'))}</button>` : ''}</div>`).join('');
  const zeile = f => `<label class="orow hk-datei" style="height:auto;padding:10px 16px;gap:12px;cursor:pointer">
      ${voll() ? `<input type="checkbox" class="hk-haken" data-hk-wahl="${escH(f.fileId)}"${auswahl.has(f.fileId) ? ' checked' : ''}>` : ''}
      <span style="flex:1;min-width:0"><span class="t-body" style="display:block">${escH(f.titel || f.name)}</span>
        <span class="mono c-2 pfad-kurz" style="display:block" title="${escH(f.name)}">${escH(f.name || '')}</span></span>
      <span class="badge badge--grau">${escH(codecName(f.codec))}</span>
      <span class="t-caption c-2 tnum">${escH(groesse(f.bytes))}</span></label>`;
  return `${titel}<div class="group group--inset">
      ${codecs}
      ${voll() && k.gesamt ? `<div class="row" style="min-height:52px"><button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-hk-alle>${escH(tr('Alle {n} Dateien neu kodieren', { n: k.gesamt }))}</button></div>` : ''}
      ${dateien.length ? `<details class="auslass">
        <summary class="auslass-kopf">
          <span class="auslass-chev" aria-hidden="true">${svg('<path d="M9 5l7 7-7 7"/>', 13, 2.6)}</span>
          <span class="t-body auslass-titel">${escH(tr('Einzelne Dateien'))}</span>
          <span class="t-caption c-2 auslass-ort">${escH(tr('auswählen und neu kodieren'))}</span>
          <span class="auslass-zahl">${dateien.length}</span></summary>
        <div>${dateien.map(zeile).join('')}
          ${voll() ? `<div class="row" style="min-height:52px;gap:10px;position:sticky;bottom:0" data-hk-auswahlzeile>${auswahlKnopf()}</div>` : ''}</div></details>` : ''}
    </div>
    <p class="t-caption c-2" style="margin:8px 16px 0;line-height:1.5">${escH(tr('Diese Dateien lassen sich nicht nur umpacken: Das Bild wird neu gerechnet, nach HEVC oder H.264 in MKV. Ton, Untertitel und Kapitel bleiben. Bobcine prüft die neue Datei, bevor sie das Original ersetzt; Gesehen-Status, Bewertung und Listen bleiben am Titel.'))}
      ${(k.gesamt || 0) > dateien.length ? escH(tr('Gezeigt werden die ersten {m}.', { m: dateien.length })) : ''}</p>`;
}

const auswahlKnopf = () => `<button type="button" class="btn btn-pill btn-pill--fill zeilen-knopf" data-hk-auswahl${auswahl.size ? '' : ' disabled'}>${escH(auswahl.size
  ? tr('Auswahl neu kodieren ({n})', { n: auswahl.size }) : tr('Dateien auswählen'))}</button>
  ${auswahl.size ? `<button type="button" class="btn btn-pill zeilen-knopf" data-hk-auswahl-weg>${escH(tr('Auswahl aufheben'))}</button>` : ''}`;

/* ---------------------------------------------------------------- Einstellungen */

let entwurf = null;

const segment = (label, feld, wert, eintraege) => `<div class="segment" role="group" aria-label="${escH(label)}">${eintraege.map(([v, n]) =>
  `<button type="button" class="segment-knopf" aria-pressed="${wert === v}" data-hk-seg="${feld}" data-wert="${escH(v)}">${escH(n)}</button>`).join('')}</div>`;

function einstellungenTeil() {
  const gespeichert = daten().einstellungen;
  if (!entwurf && gespeichert && !gespeichert.fehler) entwurf = { ...gespeichert, autoCodecs: [...(gespeichert.autoCodecs || [])] };
  const e = entwurf;
  const titel = `<div class="section-h" id="hk-h-einst">${escH(tr('Einstellungen'))}</div>`;
  if (!e) {
    const f = daten().einstellungen;
    return f?.fehler && f.status !== 404 ? titel + `<div class="group group--inset"><div class="row"><span class="t-caption auslass-fehler">${escH(f.fehler)}</span></div></div>` : '';
  }
  const darf = voll();
  const aus = darf ? '' : ' disabled';
  const vorhanden = (daten().kandidaten?.codecs || []).map(c => c.codec);
  const codecs = [...new Set([...AUTO_VORSCHLAG, ...vorhanden, ...(e.autoCodecs || [])])];
  const qual = e.qualitaet || 0;
  return `${titel}<form id="hkform" class="group group--inset">
    <div class="row" style="min-height:56px;gap:12px">
      <span style="flex:1;min-width:0"><span class="t-body" id="hk-auto">${escH(tr('Automatisch neu kodieren'))}</span>
        <span class="t-caption c-2" style="display:block">${escH(tr('Neue und vorhandene Dateien mit diesen Bildformaten reiht der Scan selbst ein.'))}</span></span>
      <button type="button" class="switch" role="switch" aria-checked="${!!e.auto}" data-hk-schalter="auto" aria-labelledby="hk-auto"${aus}><i></i></button></div>
    <div class="row hk-codecs" data-hk-autocodecs${e.auto ? '' : ' hidden'} style="flex-wrap:wrap;gap:8px 16px">
      ${codecs.map(c => `<label class="t-sub" style="display:inline-flex;gap:6px;align-items:center"><input type="checkbox" data-hk-autocodec="${escH(c)}"${(e.autoCodecs || []).includes(c) ? ' checked' : ''}${aus}> ${escH(codecName(c))}</label>`).join('')}</div>
    <div class="row" style="min-height:56px;gap:12px;flex-wrap:wrap">
      <span class="t-body" style="flex:1 1 180px">${escH(tr('Ziel'))}</span>
      ${segment(tr('Ziel'), 'ziel', e.ziel || 'hevc', [['hevc', tr('HEVC (empfohlen)')], ['h264', tr('H.264 (ältere Geräte)')]])}</div>
    <div class="row" style="min-height:56px;gap:12px;flex-wrap:wrap">
      <span style="flex:1 1 180px"><span class="t-body">${escH(tr('Qualität'))}</span>
        <span class="t-caption c-2" style="display:block" data-hk-qualtext>${escH(qualText(qual))}</span></span>
      ${segment(tr('Qualität'), 'qualmodus', qual ? 'eigen' : 'vorgabe', [['vorgabe', tr('Vorgabe')], ['eigen', tr('Eigene')]])}</div>
    <div class="row" data-hk-qualregler${qual ? '' : ' hidden'} style="min-height:52px;gap:12px">
      <span class="t-caption c-2">${escH(tr('kleiner'))}</span>
      <input type="range" class="hk-regler" min="1" max="5" step="1" value="${qual || 3}" data-hk-qual aria-label="${escH(tr('Qualitätsstufe'))}"${aus}>
      <span class="t-caption c-2">${escH(tr('besser'))}</span></div>
    <div class="row" style="min-height:56px;gap:12px;flex-wrap:wrap">
      <span style="flex:1 1 180px"><span class="t-body">${escH(tr('Original'))}</span>
        <span class="t-caption c-2" style="display:block" data-hk-originaltext>${escH(originalText(e))}</span></span>
      ${segment(tr('Original'), 'original', e.original || 'ersetzen', [['ersetzen', tr('Ersetzen')], ['fassung', tr('Zweite Fassung')]])}</div>
    <div class="row" data-hk-papierkorb${(e.original || 'ersetzen') === 'ersetzen' ? '' : ' hidden'} style="min-height:52px;gap:12px">
      <label for="hk-tage" class="t-body" style="flex:1">${escH(tr('Papierkorb leeren nach'))}</label>
      <input id="hk-tage" type="number" min="1" max="365" step="1" inputmode="numeric" value="${e.papierkorbTage || 14}" data-hk-tage class="hk-zahl"${aus}>
      <span class="t-sub c-2">${escH(tr('Tagen'))}</span></div>
    <div class="row" style="min-height:56px;gap:12px;flex-wrap:wrap">
      <span style="flex:1 1 180px"><label for="hk-nas" class="t-body">${escH(tr('Server rechnet selbst'))}</label>
        <span class="t-caption c-2" style="display:block">${escH(tr('Nur, wenn kein Helfer online ist. Auf einer NAS ohne Grafikkarte dauert ein Film viele Stunden.'))}</span></span>
      <select id="hk-nas" class="hk-wahl" data-hk-nas${aus}>
        ${[['nie', tr('Nie')], ['nachts', tr('Nachts (1–7 Uhr)')], ['immer', tr('Immer')]].map(([v, n]) =>
          `<option value="${v}"${(e.nasRechnet || 'nachts') === v ? ' selected' : ''}>${escH(n)}</option>`).join('')}</select></div>
  </form>
  ${darf ? `<div class="form-fuss"><button type="button" class="btn btn-primary" data-hk-speichern>${escH(tr('Speichern'))}</button></div>` : ''}`;
}

const qualText = q => !q ? tr('Sieht aus wie das Original, bei meist deutlich kleinerer Datei.')
  : [tr('Stufe 1: möglichst kleine Dateien'), tr('Stufe 2: kleiner, kaum sichtbar schlechter'), tr('Stufe 3: wie die Vorgabe'),
    tr('Stufe 4: besser, grössere Dateien'), tr('Stufe 5: beste Qualität, grosse Dateien')][q - 1] || '';
const originalText = e => (e.original || 'ersetzen') === 'ersetzen'
  ? tr('Das Original kommt in den Papierkorb „.bobcine-papierkorb“ im selben Ordner und wird nach {n} Tagen gelöscht.', { n: e.papierkorbTage || 14 })
  : tr('Die neue Datei kommt als zweite Fassung neben das Original („Name - HEVC.mkv“). Beide bleiben.');

/* ---------------------------------------------------------------- Neu zeichnen */

function teilMalen(sel, html) {
  const el = document.querySelector(sel);
  if (!el) return;
  // Ein offenes Menü nicht unter der Hand wegzeichnen.
  if (el.querySelector('[data-mehrmenue][aria-expanded="true"]')) return;
  const fokus = document.activeElement && el.contains(document.activeElement)
    ? [...document.activeElement.attributes].find(a => a.name.startsWith('data-hk-')) : null;
  el.innerHTML = html;
  if (fokus) el.querySelector(`[${fokus.name}="${CSS.escape(fokus.value)}"]`)?.focus();
}
function malen() {
  if (U.S?.view !== ANSICHT) return;
  teilMalen('[data-hk-helfer]', helferListe());
  teilMalen('[data-hk-schlange]', warteschlange());
}

/* ---------------------------------------------------------------- Nachfragen */

let uhr = 0;
const TAKT = 3000;

// Läuft etwas, oder wartet etwas auf einen Helfer, der online ist? Nur dann
// lohnt sich das Nachfragen.
function lohnt() {
  const d = daten();
  const z = d.kodieren?.zaehler || {};
  if (z.laeuft) return true;
  const online = (d.helfer?.helfer || []).some(h => h.online && !h.pausiert && !h.pausiertHier);
  return !!z.wartet && (online || d.einstellungen?.nasRechnet === 'immer');
}

async function beobachten({ sofort = false } = {}) {
  clearTimeout(uhr);
  if (U.S?.view !== ANSICHT || document.hidden) return;
  if (sofort) {
    const [h, k] = await Promise.all([api.call('/admin/helfer').catch(() => null), api.call('/admin/kodieren').catch(() => null)]);
    if (U.S?.view !== ANSICHT) return;
    const vorher = daten().kodieren?.zaehler?.fertig || 0;
    if (h) U.S.data.helfer = h;
    if (k) U.S.data.kodieren = k;
    malen();
    if (k && (k.zaehler?.fertig || 0) > vorher) U.toast?.(tr('Fertig neu kodiert.'));
  }
  if (lohnt()) uhr = setTimeout(() => beobachten({ sofort: true }), TAKT);
}
if (typeof document !== 'undefined') {
  document.addEventListener('visibilitychange', () => { if (!document.hidden && U.S?.view === ANSICHT) beobachten({ sofort: true }); });
}

/* ---------------------------------------------------------------- Kopplungscode */

async function codeZeigen() {
  let antwort;
  try { antwort = await api.call('/admin/helfer/code', { method: 'POST' }); }
  catch (err) { return U.toast?.(err.message); }
  const bekannt = new Set((daten().helfer?.helfer || []).map(h => h.id));
  let ende = 0, takt = 0, frage = 0;
  const setzen = a => {
    // Die Uhr des Servers kann gehen, wie sie will: Liegt der Ablauf nicht
    // plausibel in der Zukunft, gelten die 10 Minuten aus dem Bauplan.
    const rest = (a.gueltigBis || 0) * 1000 - Date.now();
    ende = Date.now() + (rest > 0 && rest <= 15 * 60000 ? rest : 10 * 60000);
  };
  setzen(antwort);
  const d = fenster({ titel: tr('Helfer hinzufügen'), klasse: 'hk-fenster', zu: () => { clearInterval(takt); clearTimeout(frage); } });
  const adresse = location.origin;
  const zeichnen = () => {
    d.inhalt.innerHTML = `
      <p style="margin:0;line-height:1.45">${escH(tr('Gib diesen Code auf dem Rechner ein, der helfen soll:'))}</p>
      <div class="hk-code" aria-live="off" data-hk-code>${escH(antwort.code)}</div>
      <p class="t-caption c-2 hk-ablauf" aria-live="polite" data-hk-ablauf></p>
      <div class="hk-anleitung">
        <div><div class="t-body" style="font-weight:600">${escH(tr('Bobcine für Windows'))}</div>
          <p class="t-caption c-2" style="margin:2px 0 0;line-height:1.5">${escH(tr('In der App „Server wechseln“ (Strg+Umschalt+S) öffnen, unter „Umwandlungs-Helfer“ diesen Server wählen und den Code eingeben.'))}</p></div>
        <div><div class="t-body" style="font-weight:600">${escH(tr('Docker'))}</div>
          <p class="t-caption c-2" style="margin:2px 0 6px;line-height:1.5">${escH(tr('Den Helfer-Container mit diesen Umgebungsvariablen starten (Vorlage: docker-compose.helfer.yml):'))}</p>
          <pre class="mono hk-umgebung" data-auswahl tabindex="0">BOBCINE_ROLE=helfer
BOBCINE_SERVER_URL=${escH(adresse)}
BOBCINE_KOPPLUNGSCODE=${escH(antwort.code)}</pre></div>
      </div>
      <p class="t-caption c-2" style="margin:12px 0 0">${escH(tr('Der Code gilt einmal. Sobald sich der Helfer meldet, steht er in der Liste.'))}</p>
      <div class="fenster-fuss">
        <button type="button" class="btn btn-pill btn-pill--fill" data-hk-neuercode hidden>${escH(tr('Neuer Code'))}</button>
        <button type="button" class="btn btn-primary" data-fenster-zu>${escH(tr('Fertig'))}</button></div>`;
    ticken();
  };
  const ticken = () => {
    const rest = Math.max(0, Math.round((ende - Date.now()) / 1000));
    const el = d.querySelector('[data-hk-ablauf]');
    if (!el) return;
    const mmss = `${Math.floor(rest / 60)}:${String(rest % 60).padStart(2, '0')}`;
    el.textContent = rest ? tr('Gültig noch {zeit}', { zeit: mmss }) : tr('Abgelaufen – hol einen neuen Code.');
    d.querySelector('[data-hk-code]')?.classList.toggle('hk-code--alt', !rest);
    const neu = d.querySelector('[data-hk-neuercode]');
    if (neu) neu.hidden = !!rest;
  };
  // Hat sich ein neuer Helfer gemeldet? Dann gleich zeigen und zumachen.
  const nachsehen = async () => {
    if (!d.isConnected) return;
    const h = await api.call('/admin/helfer').catch(() => null);
    const neu = (h?.helfer || []).find(x => !bekannt.has(x.id));
    if (neu) {
      if (U.S?.view === ANSICHT) { U.S.data.helfer = h; malen(); }
      U.toast?.(tr('{name} ist als Helfer gekoppelt.', { name: neu.name || tr('Helfer') }));
      d.close();
      return;
    }
    frage = setTimeout(nachsehen, 3000);
  };
  zeichnen();
  takt = setInterval(ticken, 1000);
  frage = setTimeout(nachsehen, 3000);
  d.addEventListener('click', async e => {
    if (!e.target.closest('[data-hk-neuercode]')) return;
    try { antwort = await api.call('/admin/helfer/code', { method: 'POST' }); setzen(antwort); zeichnen(); }
    catch (err) { U.toast?.(err.message); }
  });
}

/* ---------------------------------------------------------------- Umbenennen */

function umbenennen(h) {
  const d = fenster({ titel: tr('Helfer umbenennen') });
  d.inhalt.innerHTML = `<form data-hk-nameform style="display:flex;flex-direction:column;gap:14px">
      <div class="field"><label for="hk-name">${escH(tr('Name'))}</label>
        <input id="hk-name" name="name" maxlength="60" required value="${escH(h.name || '')}" autocomplete="off"></div>
      <div class="fenster-meldung" data-meldung hidden></div>
      <div class="fenster-fuss" style="margin-top:0">
        <button type="button" class="btn btn-pill btn-pill--fill" data-fenster-zu>${escH(tr('Abbrechen'))}</button>
        <button class="btn btn-primary">${escH(tr('Speichern'))}</button></div></form>`;
  const feld = d.querySelector('#hk-name');
  feld.focus(); feld.select();
  d.querySelector('form').addEventListener('submit', async e => {
    e.preventDefault();
    const name = feld.value.trim();
    if (!name) return feld.focus();
    try {
      await api.call(`/admin/helfer/${encodeURIComponent(h.id)}`, { method: 'PATCH', body: { name } });
      d.close();
      beobachten({ sofort: true });
    } catch (err) {
      const box = d.querySelector('[data-meldung]');
      box.hidden = false; box.textContent = err.message; box.setAttribute('role', 'alert');
    }
  });
}

/* ---------------------------------------------------------------- Einreihen */

// Fragt nach und reiht ein. body: { fileIds } | { itemId } | { alle: true }.
async function einreihen(body, { titel, text }) {
  // Ausserhalb der Seite (Menü eines Titels) die Einstellungen nachfragen —
  // die Rückfrage soll sagen, was mit dem Original geschieht.
  const e = (daten().einstellungen && !daten().einstellungen.fehler ? daten().einstellungen : null)
    || await api.call('/admin/kodieren/einstellungen').catch(() => null) || {};
  const was = (e.original || 'ersetzen') === 'fassung'
    ? tr('Die neue Datei kommt als zweite Fassung dazu; das Original bleibt.')
    : tr('Die neue Datei ersetzt das Original erst, wenn sie geprüft ist. Das Original liegt danach {n} Tage im Papierkorb.', { n: e.papierkorbTage || 14 });
  const ohneHelfer = !(daten().helfer?.helfer || []).some(h => h.online) && U.S?.view === ANSICHT
    ? ' ' + tr('Gerade ist kein Helfer online – die Aufträge warten, bis einer kommt (oder der Server nach Einstellung selbst rechnet).') : '';
  if (!(await U.rueckfrage?.({ titel, text: `${text} ${was}${ohneHelfer}`, ja: tr('Neu kodieren') }))) return false;
  let r;
  try { r = await api.call('/admin/kodieren', { method: 'POST', body }); }
  catch (err) { U.toast?.(err.message); return false; }
  const teile = [r?.neu ? tr('{n} eingereiht', { n: r.neu }) : '', r?.umpacken ? tr('{n} werden nur umgepackt', { n: r.umpacken }) : '',
    r?.nichts ? tr('{n} schon modern', { n: r.nichts }) : ''].filter(Boolean);
  U.toast?.(teile.length ? teile.join(' · ') : tr('Nichts zu tun.'));
  return true;
}

async function nachEinreihen() {
  auswahl.clear();
  if (U.S?.view === ANSICHT) {
    const [k, ka] = await Promise.all([api.call('/admin/kodieren').catch(() => null), api.call('/admin/kodieren/kandidaten').catch(() => null)]);
    if (k) U.S.data.kodieren = k;
    if (ka) U.S.data.kandidaten = ka;
    U.render?.();
    beobachten();
  }
}

/* ---------------------------------------------------------------- Titel */

// Eintrag im Menü „Verwaltung" eines Titels: nur für den Besitzer, nur
// wenn eine Datei ein altes Bildformat hat (bei Serien: die Folgen, die
// der Server dann selbst heraussucht).
export function kodierenTitelEintrag(it, dateien) {
  if (!voll()) return '';
  const alt = (dateien || []).some(f => !f.missing && brauchtNeukodieren(f.videoCodec));
  if (it.kind !== 'series' && !alt) return '';
  return `<button role="menuitem" tabindex="-1" class="mehr-eintrag" data-hk-titel="${escH(it.id)}" data-kind="${escH(it.kind)}">${escH(
    it.kind === 'series' ? tr('Folgen neu kodieren …') : tr('Neu kodieren …'))}</button>`;
}

/* ---------------------------------------------------------------- Ereignisse */

async function klick(e) {
  const t = e.target instanceof Element ? e.target : null;
  if (!t) return;
  const hit = a => t.closest(`[${a}]`);
  let n;
  if ((n = hit('data-hk-titel'))) {
    const serie = n.dataset.kind === 'series';
    await einreihen({ itemId: n.dataset.hkTitel }, {
      titel: serie ? tr('Folgen neu kodieren?') : tr('Neu kodieren?'),
      text: serie ? tr('Alle Folgen mit altem Bildformat kommen in die Warteschlange (Verwaltung › Neu kodieren).')
        : tr('Das Bild wird nach HEVC oder H.264 neu gerechnet. Den Fortschritt zeigt Verwaltung › Neu kodieren.') });
    return;
  }
  if (U.S?.view !== ANSICHT) return;
  const d = daten();
  if (hit('data-hk-hinzufuegen')) return codeZeigen();
  if ((n = hit('data-hk-umbenennen'))) {
    const h = (d.helfer?.helfer || []).find(x => x.id === n.dataset.hkUmbenennen);
    if (h) umbenennen(h);
    return;
  }
  if ((n = hit('data-hk-pause'))) {
    try { await api.call(`/admin/helfer/${encodeURIComponent(n.dataset.hkPause)}`, { method: 'PATCH', body: { pausiert: n.dataset.an === '1' } }); }
    catch (err) { U.toast?.(err.message); }
    return beobachten({ sofort: true });
  }
  if ((n = hit('data-hk-entfernen'))) {
    const h = (d.helfer?.helfer || []).find(x => x.id === n.dataset.hkEntfernen);
    if (!(await U.rueckfrage?.({ titel: tr('„{name}“ entfernen?', { name: h?.name || tr('Helfer') }),
      text: tr('Der Helfer kann danach keine Aufträge mehr holen; um wieder zu helfen, muss er neu gekoppelt werden. Ein laufender Auftrag kommt zurück in die Warteschlange.'),
      ja: tr('Entfernen'), gefaehrlich: true }))) return;
    try { await api.call(`/admin/helfer/${encodeURIComponent(n.dataset.hkEntfernen)}`, { method: 'DELETE' }); U.toast?.(tr('Helfer entfernt')); }
    catch (err) { U.toast?.(err.message); }
    return beobachten({ sofort: true });
  }
  if ((n = hit('data-hk-abbrechen'))) {
    const a = (d.kodieren?.auftraege || []).find(x => x.id === n.dataset.hkAbbrechen);
    if (a && LAEUFT.has(a.status) && !(await U.rueckfrage?.({ titel: tr('Neu kodieren abbrechen?'),
      text: tr('Was schon gerechnet ist, geht verloren. Das Original bleibt, wie es ist.'), ja: tr('Abbrechen'), gefaehrlich: true }))) return;
    try { await api.call(`/admin/kodieren/${encodeURIComponent(n.dataset.hkAbbrechen)}`, { method: 'DELETE' }); }
    catch (err) { U.toast?.(err.message); }
    return beobachten({ sofort: true });
  }
  if ((n = hit('data-hk-weg'))) {
    try { await api.call(`/admin/kodieren/${encodeURIComponent(n.dataset.hkWeg)}`, { method: 'DELETE' }); }
    catch (err) { U.toast?.(err.message); }
    return beobachten({ sofort: true });
  }
  if ((n = hit('data-hk-neu'))) {
    try { await api.call(`/admin/kodieren/${encodeURIComponent(n.dataset.hkNeu)}/neu`, { method: 'POST' }); }
    catch (err) { U.toast?.(err.message); }
    return beobachten({ sofort: true });
  }
  if ((n = hit('data-hk-prio'))) {
    const a = (d.kodieren?.auftraege || []).find(x => x.id === n.dataset.hkPrio);
    const prioritaet = (a?.prioritaet || 0) + Number(n.dataset.um);
    try { await api.call(`/admin/kodieren/${encodeURIComponent(n.dataset.hkPrio)}`, { method: 'PATCH', body: { prioritaet } }); }
    catch (err) { U.toast?.(err.message); }
    return beobachten({ sofort: true });
  }
  if ((n = hit('data-hk-codec'))) {
    const codec = n.dataset.hkCodec;
    const c = (d.kandidaten?.codecs || []).find(x => x.codec === codec);
    const ids = (d.kandidaten?.dateien || []).filter(f => f.codec === codec).map(f => f.fileId);
    if (!ids.length) return;
    if (await einreihen({ fileIds: ids }, { titel: tr('Alle {n} {format}-Dateien neu kodieren?', { n: ids.length, format: c?.name || codecName(codec) }),
      text: tr('Eine Datei nach der anderen, auf einem Helfer oder dem Server.') })) nachEinreihen();
    return;
  }
  if (hit('data-hk-alle')) {
    if (await einreihen({ alle: true }, { titel: tr('Alle {n} Dateien neu kodieren?', { n: d.kandidaten?.gesamt || 0 }),
      text: tr('Eine Datei nach der anderen, auf einem Helfer oder dem Server. Das kann Tage dauern.') })) nachEinreihen();
    return;
  }
  if (hit('data-hk-auswahl')) {
    if (!auswahl.size) return;
    if (await einreihen({ fileIds: [...auswahl] }, { titel: tr('{n} Dateien neu kodieren?', { n: auswahl.size }),
      text: tr('Eine Datei nach der anderen, auf einem Helfer oder dem Server.') })) nachEinreihen();
    return;
  }
  if (hit('data-hk-auswahl-weg')) {
    auswahl.clear();
    for (const el of document.querySelectorAll('[data-hk-wahl]')) el.checked = false;
    const z = document.querySelector('[data-hk-auswahlzeile]');
    if (z) z.innerHTML = auswahlKnopf();
    return;
  }
  if (!entwurf) return;
  if ((n = hit('data-hk-schalter'))) {
    const an = n.getAttribute('aria-checked') !== 'true';
    n.setAttribute('aria-checked', String(an));
    entwurf.auto = an;
    const reihe = document.querySelector('[data-hk-autocodecs]');
    if (reihe) reihe.hidden = !an;
    return;
  }
  if ((n = hit('data-hk-seg'))) {
    const feld = n.dataset.hkSeg, wert = n.dataset.wert;
    for (const b of n.parentElement.querySelectorAll('[data-hk-seg]')) b.setAttribute('aria-pressed', String(b === n));
    if (feld === 'ziel') entwurf.ziel = wert;
    if (feld === 'original') {
      entwurf.original = wert;
      const pk = document.querySelector('[data-hk-papierkorb]');
      if (pk) pk.hidden = wert !== 'ersetzen';
      const tx = document.querySelector('[data-hk-originaltext]');
      if (tx) tx.textContent = originalText(entwurf);
    }
    if (feld === 'qualmodus') {
      const regler = document.querySelector('[data-hk-qual]');
      entwurf.qualitaet = wert === 'eigen' ? Number(regler?.value || 3) : 0;
      const zeile = document.querySelector('[data-hk-qualregler]');
      if (zeile) zeile.hidden = wert !== 'eigen';
      const tx = document.querySelector('[data-hk-qualtext]');
      if (tx) tx.textContent = qualText(entwurf.qualitaet);
    }
    return;
  }
  if (hit('data-hk-speichern')) {
    const e2 = { ...entwurf, papierkorbTage: Math.min(365, Math.max(1, Math.round(Number(entwurf.papierkorbTage) || 14))) };
    try {
      const neu = await api.call('/admin/kodieren/einstellungen', { method: 'PUT', body: e2 });
      U.S.data.einstellungen = neu && typeof neu === 'object' && 'ziel' in neu ? neu : e2;
      entwurf = { ...U.S.data.einstellungen, autoCodecs: [...(U.S.data.einstellungen.autoCodecs || [])] };
      U.toast?.(tr('Gespeichert'));
    } catch (err) { U.toast?.(err.message); }
  }
}

function eingabe(e) {
  const t = e.target;
  if (!(t instanceof HTMLElement) || U.S?.view !== ANSICHT) return;
  if (t.matches('[data-hk-wahl]')) {
    if (t.checked) auswahl.add(t.dataset.hkWahl); else auswahl.delete(t.dataset.hkWahl);
    const z = document.querySelector('[data-hk-auswahlzeile]');
    if (z) z.innerHTML = auswahlKnopf();
    return;
  }
  if (!entwurf) return;
  if (t.matches('[data-hk-autocodec]')) {
    const c = t.dataset.hkAutocodec;
    entwurf.autoCodecs = (entwurf.autoCodecs || []).filter(x => x !== c);
    if (t.checked) entwurf.autoCodecs.push(c);
  } else if (t.matches('[data-hk-qual]')) {
    entwurf.qualitaet = Number(t.value);
    const tx = document.querySelector('[data-hk-qualtext]');
    if (tx) tx.textContent = qualText(entwurf.qualitaet);
  } else if (t.matches('[data-hk-tage]')) {
    entwurf.papierkorbTage = Number(t.value) || 14;
    const tx = document.querySelector('[data-hk-originaltext]');
    if (tx) tx.textContent = originalText(entwurf);
  } else if (t.matches('[data-hk-nas]')) {
    entwurf.nasRechnet = t.value;
  }
}

if (typeof document !== 'undefined' && document.addEventListener) {
  document.addEventListener('click', klick);
  document.addEventListener('input', eingabe);
  document.addEventListener('change', eingabe);
  // Ob „Erledigt" offen ist, bleibt beim Nachzeichnen.
  document.addEventListener('toggle', e => {
    if (e.target instanceof HTMLDetailsElement && e.target.matches('[data-hk-erledigt]')) erledigtOffen = e.target.open;
  }, true);
  // Enter im Formular speichert nicht aus Versehen (es gibt kein submit).
  document.addEventListener('submit', e => { if (e.target?.id === 'hkform') e.preventDefault(); }, true);
}
