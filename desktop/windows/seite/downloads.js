// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Downloads ohne Server (downloads_app.go): Antwortet der Server nicht,
// zeigt die eingebaute Seite, was das angemeldete Profil auf diesen
// Computer geladen hat, und spielt es mit mpv. Das Bild liegt in einem
// Fenster unter der Seite; sie wird dabei durchsichtig und zeichnet nur
// die Bedienelemente. Wo man ist, merkt sich die App und meldet es dem
// Server, sobald er wieder da ist.
//
// Teilt sich mit seite.js: T, S, el, knopf, fuellen, frage, $, params.

'use strict';

const TD = DE ? {
  titel: 'Deine Downloads', titelVon: 'Downloads von {name}', film: 'Film', gesehen: 'gesehen',
  folgen: '{n} Folgen', eineFolge: '1 Folge', loeschen: '{titel} löschen', loeschenFrage: 'Vom Computer löschen?', loeschenJa: 'Löschen', abbrechen: 'Abbrechen',
  laedtNoch: '{n} Downloads sind noch nicht fertig. Es geht weiter, sobald der Server antwortet.',
  laedtNochEiner: '1 Download ist noch nicht fertig. Es geht weiter, sobald der Server antwortet.',
  bildschirmzeit: 'Für dieses Profil gilt eine Bildschirmzeit. Ohne Verbindung zum Server lässt sich darum nichts abspielen.',
  verboten: 'Für dieses Profil ist das Herunterladen ausgeschaltet. Darum lässt sich hier nichts abspielen.',
  gesperrt: 'Dein Profil sieht diesen Titel nicht mehr.', weg: 'Die Datei ist nicht mehr da.', keinPlayer: 'Der Player fehlt (libmpv). Bitte Bobcine neu installieren.',
  weiterBei: 'weiter bei {zeit}',
  einst: 'Downloads', ordner: 'Zielordner', aendern: 'Ändern', ueblich: 'Üblicher Ordner', frei: '{gb} frei',
  einstHinweis: 'Ein neuer Ordner gilt für neue Downloads. Was schon da ist, bleibt, wo es ist.',
  ordnerFehler: 'In diesen Ordner lässt sich nicht schreiben. Wähl einen anderen.',
  serverWeg: 'Entfernen? {n} Downloads ({gb}) werden mitgelöscht.', serverWegEiner: 'Entfernen? 1 Download ({gb}) wird mitgelöscht.',
  p: { zu: 'Schliessen', zurueck: '10 Sekunden zurück', vor: '10 Sekunden vor', abspielen: 'Abspielen', pause: 'Pause', stumm: 'Stumm', ton: 'Ton an', laut: 'Lautstärke',
    tonspur: 'Ton', tonspurTitel: 'Tonspur', untertitel: 'Untertitel', aus: 'Aus', spur: 'Spur {n}', voll: 'Vollbild', vollAus: 'Vollbild beenden', stelle: 'Wiedergabeposition',
    fehler: 'Das lässt sich nicht abspielen.', naechste: 'Nächste Folge', von: '{pos} von {gesamt}' },
} : {
  titel: 'Your Downloads', titelVon: 'Downloads for {name}', film: 'Movie', gesehen: 'watched',
  folgen: '{n} episodes', eineFolge: '1 episode', loeschen: 'Delete {titel}', loeschenFrage: 'Delete from this computer?', loeschenJa: 'Delete', abbrechen: 'Cancel',
  laedtNoch: '{n} downloads aren’t finished yet. They continue as soon as the server answers.',
  laedtNochEiner: '1 download isn’t finished yet. It continues as soon as the server answers.',
  bildschirmzeit: 'This profile has a screen time limit. That’s why nothing can be played without a connection to the server.',
  verboten: 'Downloading is turned off for this profile. That’s why nothing can be played here.',
  gesperrt: 'Your profile can no longer see this title.', weg: 'The file is no longer there.', keinPlayer: 'The player is missing (libmpv). Please reinstall Bobcine.',
  weiterBei: 'resume at {zeit}',
  einst: 'Downloads', ordner: 'Download folder', aendern: 'Change', ueblich: 'Default folder', frei: '{gb} free',
  einstHinweis: 'A new folder applies to new downloads. What you already have stays where it is.',
  ordnerFehler: 'Bobcine can’t write to this folder. Choose another one.',
  serverWeg: 'Remove? {n} downloads ({gb}) will be deleted too.', serverWegEiner: 'Remove? 1 download ({gb}) will be deleted too.',
  p: { zu: 'Close', zurueck: 'Back 10 seconds', vor: 'Forward 10 seconds', abspielen: 'Play', pause: 'Pause', stumm: 'Mute', ton: 'Unmute', laut: 'Volume',
    tonspur: 'Audio', tonspurTitel: 'Audio Track', untertitel: 'Subtitles', aus: 'Off', spur: 'Track {n}', voll: 'Full screen', vollAus: 'Exit full screen', stelle: 'Playback position',
    fehler: 'This can’t be played.', naechste: 'Next Episode', von: '{pos} of {gesamt}' },
};

const svgIcon = (pfad, g = 20, breite = 2) => `<svg width="${g}" height="${g}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${breite}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${pfad}</svg>`;
const voll = (pfad, g) => `<svg width="${g}" height="${g}" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">${pfad}</svg>`;
const BILD = {
  play: g => voll('<path d="M7 4.8v14.4c0 .8.9 1.3 1.6.9l11.3-7.2c.6-.4.6-1.4 0-1.8L8.6 3.9C7.9 3.5 7 4 7 4.8z"/>', g),
  pause: g => voll('<rect x="6" y="4.5" width="4.2" height="15" rx="1.3"/><rect x="13.8" y="4.5" width="4.2" height="15" rx="1.3"/>', g),
  weg: '<path d="M4 7h16M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2M6 7l1 12a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-12"/>',
  zurueck: '<path d="M15 5l-7 7 7 7"/>', film: '<rect x="4" y="4" width="16" height="16" rx="2.5"/><path d="M8 4v16M16 4v16M4 12h16"/>',
  // Dieselben Zeichen wie im Player der Web-App (app.js: back10, fwd10, untertitel, ton).
  minus10: '<path d="M10.6 4.2A8.4 8.4 0 1 1 4 9.8"/><path d="M13 1.4 10.1 4.2l2.9 2.8"/><g stroke-width="1.5"><path d="M8.3 10.9l1.5-1.1v5.6"/><rect x="12" y="9.8" width="3.6" height="5.6" rx="1.8"/></g>',
  plus10: '<path d="M13.4 4.2A8.4 8.4 0 1 0 20 9.8"/><path d="M11 1.4l2.9 2.8L11 7"/><g stroke-width="1.5"><path d="M8.3 10.9l1.5-1.1v5.6"/><rect x="12" y="9.8" width="3.6" height="5.6" rx="1.8"/></g>',
  laut: '<path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5z"/><path d="M15.5 9a4 4 0 0 1 0 6M18 6.5a7.5 7.5 0 0 1 0 11"/>',
  stumm: '<path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5z"/><path d="M16 9.5l5 5M21 9.5l-5 5"/>',
  untertitel: '<path d="M4 5h16a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1h-7l-4 3v-3H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z"/><path d="M7 10h6M15 10h2M7 13.5h3M12 13.5h5"/>',
  tonspur: '<path d="M4 14v3M8 9v8M12 5v12M16 10v7M20 13v4"/>',
  voll: '<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>', vollAus: '<path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5"/>',
};

const dlGb = b => (b >= 1e9 ? (b / 1e9).toLocaleString(DE ? 'de-CH' : 'en-US', { maximumFractionDigits: 1 }) + ' GB' : Math.max(b > 0 ? 1 : 0, Math.round(b / 1e6)) + ' MB').replace(' ', '\u00a0');
const dlZeit = s => {
  s = Math.max(0, Math.floor(s));
  const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, zwei = n => String(n).padStart(2, '0');
  return h ? `${h}:${zwei(m)}:${zwei(s % 60)}` : `${m}:${zwei(s % 60)}`;
};

// ---------------------------------------------------------- Liste

const D = { server: '', liste: null, uebersicht: null, fragt: '', fehler: '' };

async function dlHolen() {
  // Kam die Seite wegen eines Servers, dann dessen Downloads, sonst die
  // des zuletzt gewählten.
  const id = params.get('id');
  D.server = S.server.some(s => s.id === id) ? id : S.aktiv;
  try { D.uebersicht = await frage('dlUebersicht'); } catch { D.uebersicht = null; }
  try { D.liste = D.server ? await frage('dlOffline', { id: D.server }) : null; } catch { D.liste = null; }
  // Für die Rückfrage beim Entfernen eines Servers (seite.js).
  S.downloads = new Map((D.uebersicht && D.uebersicht.server || []).map(s => [s.id, s]));
  dlZeichnen();
}

// „Entfernen?" sagt, was mit verschwindet.
function dlEntfernenFrage(id) {
  const s = S.downloads && S.downloads.get(id);
  if (!s) return '';
  return s.anzahl === 1 ? fuellen(TD.serverWegEiner, { gb: dlGb(s.belegt) }) : fuellen(TD.serverWeg, { n: s.anzahl, gb: dlGb(s.belegt) });
}

const folgeKurz = e => (e.staffel || e.folge ? `S${e.staffel || 0} F${e.folge || 0}${e.folgeBis > e.folge ? '–' + e.folgeBis : ''}` : '');

function dlZeichnen() {
  const alle = (D.liste && D.liste.eintraege) || [];
  const da = alle.filter(e => e.zustand === 'fertig' || (e.zustand === 'fehler' && e.grund === 'datei_weg'));
  const offen = alle.length - da.length;
  $('dl-block').hidden = !da.length && !offen;
  const name = D.liste && D.liste.name;
  $('dl-titel').textContent = name ? fuellen(TD.titelVon, { name }) : TD.titel;
  const player = !D.uebersicht || D.uebersicht.player;
  const sperre = !D.liste ? '' : D.liste.bildschirmzeit ? TD.bildschirmzeit : !D.liste.erlaubt ? TD.verboten : !player ? TD.keinPlayer : '';
  const hinweis = [D.fehler, sperre, offen === 1 ? TD.laedtNochEiner : offen ? fuellen(TD.laedtNoch, { n: offen }) : ''].filter(Boolean).join(' ');
  $('dl-hinweis').textContent = hinweis;
  $('dl-hinweis').hidden = !hinweis;
  const liste = $('dl-liste');
  liste.replaceChildren();
  liste.hidden = !da.length;
  // Filme zuerst, dann Serien, ihre Folgen der Reihe nach.
  const filme = da.filter(e => e.art !== 'episode' || !e.serie), serien = new Map();
  for (const e of da) if (e.art === 'episode' && e.serie) serien.set(e.serieId || e.serie, [...(serien.get(e.serieId || e.serie) || []), e]);
  for (const e of filme) liste.append(dlZeile(e, false, !!sperre));
  for (const l of serien.values()) {
    l.sort((a, b) => (a.staffel || 0) - (b.staffel || 0) || (a.folge || 0) - (b.folge || 0));
    const kopf = el('div', 'zeile dl-zeile dl-serie' + (sperre || l.every(e => e.gesperrt || e.zustand === 'fehler') ? ' dl-serie--zu' : ''));
    kopf.setAttribute('role', 'listitem');
    const text = el('span', 'zeile-text');
    text.append(el('span', 't-headline', l[0].serie), el('span', 't-caption c-2', l.length === 1 ? TD.eineFolge : fuellen(TD.folgen, { n: l.length })));
    kopf.append(dlBild(l[0]), text);
    liste.append(kopf);
    for (const e of l) liste.append(dlZeile(e, true, !!sperre));
  }
  dlEinstellungen();
}

function dlBild(e) {
  const b = el('span', 'dl-bild');
  b.innerHTML = svgIcon(BILD.film, 18, 1.6);
  if (e.mitBild) {
    const i = document.createElement('img');
    i.alt = '';
    i.src = '/dlbild/' + encodeURIComponent(e.id);
    i.addEventListener('error', () => i.remove());
    b.append(i);
  }
  return b;
}

function dlZeile(e, inSerie, gesperrt) {
  const z = el('div', 'zeile dl-zeile' + (inSerie ? ' dl-folge' : ''));
  z.setAttribute('role', 'listitem');
  const titel = e.titel;
  const name = inSerie ? [folgeKurz(e), titel].filter(Boolean).join(' · ') : titel;
  const weg = e.zustand === 'fehler', zu = weg || e.gesperrt || gesperrt;
  const p = !e.gesehen && e.dauerMs > 0 && e.stelleMs > 0 ? Math.min(100, e.stelleMs / e.dauerMs * 100) : 0;
  const unter = weg ? TD.weg : e.gesperrt ? TD.gesperrt
    : [inSerie ? '' : TD.film, !inSerie && e.jahr ? String(e.jahr) : '', e.stufe !== 'original' ? e.stufe : '', dlGb(e.groesse),
      e.gesehen ? TD.gesehen : p > 1 ? fuellen(TD.weiterBei, { zeit: dlZeit(e.stelleMs / 1000) }) : ''].filter(Boolean).join(' · ');
  if (D.fragt === e.id) {
    const text = el('span', 'zeile-text');
    text.append(el('span', 't-headline', name), el('span', 't-caption c-2', TD.loeschenFrage));
    const box = el('div', 'frage');
    const nein = knopf(TD.abbrechen, 'btn btn-pill btn-pill--fill', () => { D.fragt = ''; dlZeichnen(); fokus(`[data-dl-weg="${e.id}"]`); });
    box.append(nein, knopf(TD.loeschenJa, 'btn btn-pill btn-rot', async () => {
      D.fragt = '';
      try { D.liste = await frage('dlOfflineLoeschen', { id: D.server, eintrag: e.id }); } catch { /* bleibt */ }
      dlHolen();
    }));
    z.append(text, box);
    setTimeout(() => nein.focus(), 0);
    return z;
  }
  const haupt = el('button', 'zeile-haupt');
  haupt.type = 'button';
  haupt.disabled = zu;
  haupt.dataset.dlPlay = e.id;
  if (!inSerie) haupt.append(dlBild(e));
  const text = el('span', 'zeile-text');
  text.append(el('span', 't-headline', name), el('span', 't-caption c-2' + (weg || e.gesperrt ? ' helfer-fehlertext' : ''), unter));
  if (p > 1) {
    const b = el('span', 'fortschritt dl-stand'); const i = el('span'); i.style.width = p + '%'; b.append(i); text.append(b);
  }
  haupt.append(text);
  if (!zu) { const s = el('span', 'dl-play'); s.innerHTML = BILD.play(14); haupt.append(s); }
  haupt.addEventListener('click', () => dlSpielen(e));
  const k = knopf('', 'btn weg', () => { D.fragt = e.id; dlZeichnen(); });
  k.innerHTML = svgIcon(BILD.weg, 16, 2);
  k.dataset.dlWeg = e.id;
  k.setAttribute('aria-label', fuellen(TD.loeschen, { titel: name }));
  k.title = k.getAttribute('aria-label');
  z.append(haupt, k);
  return z;
}

// ---------------------------------------------------------- Zielordner

function dlEinstellungen() {
  const u = D.uebersicht;
  // Zu sehen, sobald es Server gibt — gebraucht wird es selten.
  $('dl-einst-block').hidden = !u || !S.server.length || S.modus !== 'liste';
  if (!u) return;
  $('dl-einst-titel').textContent = TD.einst;
  $('dl-einst-hinweis').textContent = D.ordnerFehler || TD.einstHinweis;
  $('dl-einst-hinweis').classList.toggle('helfer-fehlertext', !!D.ordnerFehler);
  const z = el('div', 'zeile');
  const text = el('span', 'zeile-text');
  text.append(el('span', 't-headline', TD.ordner), el('span', 't-caption c-2 umbruch dl-pfad', String(u.ordner || '').replace(/([\\/])/g, '$1\u200b')), el('span', 't-caption c-2', fuellen(TD.frei, { gb: dlGb(u.frei) })));
  z.append(text);
  const setzen = art => async () => {
    try { await frage(art); D.ordnerFehler = ''; } catch (e) { D.ordnerFehler = TD.ordnerFehler; }
    await dlHolen();
    fokus('#dl-ordner');
  };
  if (u.eigener) z.append(knopf(TD.ueblich, 'btn btn-pill btn-pill--fill', setzen('dlOrdnerUeblich')));
  const k = knopf(TD.aendern, 'btn btn-pill btn-pill--fill', setzen('dlOrdnerWaehlen'));
  k.id = 'dl-ordner';
  z.append(k);
  $('dl-einst').replaceChildren(z);
}

// ---------------------------------------------------------- Player

const P = { e: null, pos: 0, dauer: 0, pausiert: true, zieht: false, spuren: [], ton: -1, ut: -1, laut: 1, stumm: false, menue: '', uhr: 0, ende: false };
const plBefehl = (art, wert, mehr) => { const p = window.lumenDesktop && window.lumenDesktop.player; return p ? p.befehl(art, wert, mehr).catch(() => {}) : Promise.resolve(); };

async function dlSpielen(e, vonVorn) {
  D.fehler = '';
  Object.assign(P, { e, pos: 0, dauer: e.dauerMs / 1000 || 0, pausiert: false, spuren: [], ton: -1, ut: -1, menue: '', ende: false });
  try {
    const r = await frage('dlSpielen', { id: D.server, eintrag: e.id, vonVorn: !!vonVorn, lautstaerke: P.laut });
    P.pos = (r && r.startMs || 0) / 1000;
  } catch (f) {
    D.fehler = f.code === 'bildschirmzeit' ? TD.bildschirmzeit : f.code === 'datei_weg' ? TD.weg : TD.p.fehler;
    P.e = null;
    return dlHolen();
  }
  if (P.stumm) plBefehl('stumm', true);
  document.documentElement.classList.add('spielt');
  $('player').hidden = false;
  $('seite').inert = true;
  $('pl-titel').textContent = e.art === 'episode' && e.serie ? e.serie : e.titel;
  $('pl-unter').textContent = e.art === 'episode' ? [folgeKurz(e), e.titel].filter(Boolean).join(' · ') : e.jahr ? String(e.jahr) : '';
  plMeldung('');
  plZeichnen();
  plZeigen();
  $('pl-toggle').focus({ preventScroll: true });
}

function plSchliessen(gestoppt) {
  if (!P.e) return;
  const id = P.e.id;
  P.e = null;
  if (!gestoppt) plBefehl('stopp');
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  clearTimeout(P.uhr);
  document.documentElement.classList.remove('spielt', 'pl-ruhig');
  $('player').hidden = true;
  $('seite').inert = false;
  // Der Stand steht einen Moment später in der Liste.
  setTimeout(() => dlHolen().then(() => fokus(`[data-dl-play="${id}"]`)), 250);
}

function plMeldung(text, naechste) {
  const m = $('pl-meldung');
  m.replaceChildren();
  m.hidden = !text && !naechste;
  if (text) m.append(el('span', '', text));
  if (naechste) m.append(knopf(TD.p.naechste, 'btn btn-primary', () => dlSpielen(naechste)));
}

// Die nächste Folge der Serie, wenn auch sie hier liegt.
function naechsteFolge() {
  const e = P.e;
  if (!e || e.art !== 'episode') return null;
  const nach = (a, b) => (a.staffel || 0) - (b.staffel || 0) || (a.folge || 0) - (b.folge || 0);
  return ((D.liste && D.liste.eintraege) || []).filter(x => x.zustand === 'fertig' && !x.gesperrt && x.serieId === e.serieId && x.serie === e.serie && nach(x, e) > 0).sort(nach)[0] || null;
}

function plZeichnen() {
  const setz = (id, html, text) => { const k = $(id); if (k.dataset.bild !== text) { k.innerHTML = html; k.dataset.bild = text; k.setAttribute('aria-label', text); k.title = text; } };
  setz('pl-zu', svgIcon(BILD.zurueck, 20, 2.2), TD.p.zu);
  setz('pl-zurueck10', svgIcon(BILD.minus10, 28, 1.8), TD.p.zurueck);
  setz('pl-vor10', svgIcon(BILD.plus10, 28, 1.8), TD.p.vor);
  setz('pl-toggle', P.pausiert ? BILD.play(30) : BILD.pause(30), P.pausiert ? TD.p.abspielen : TD.p.pause);
  setz('pl-stumm', svgIcon(P.stumm ? BILD.stumm : BILD.laut, 22, 1.8), P.stumm ? TD.p.ton : TD.p.stumm);
  $('pl-stumm').setAttribute('aria-pressed', String(P.stumm));
  setz('pl-ut', svgIcon(BILD.untertitel, 22, 1.7), TD.p.untertitel);
  setz('pl-ton', svgIcon(BILD.tonspur, 22, 2), TD.p.tonspur);
  const vb = !!document.fullscreenElement;
  setz('pl-voll', svgIcon(vb ? BILD.vollAus : BILD.voll, 20, 2), vb ? TD.p.vollAus : TD.p.voll);
  $('pl-laut').setAttribute('aria-label', TD.p.laut);
  $('pl-laut').style.setProperty('--wert', `${(P.stumm ? 0 : P.laut) * 100}%`);
  $('pl-zeit').setAttribute('aria-label', TD.p.stelle);
  $('pl-ut-huelle').hidden = !P.spuren.some(s => s.typ === 'sub');
  $('pl-ton-huelle').hidden = P.spuren.filter(s => s.typ === 'audio').length < 2;
  plZeitZeichnen();
}
function plZeitZeichnen() {
  const z = $('pl-zeit');
  z.max = String(Math.floor(P.dauer || 0));
  if (!P.zieht) z.value = String(Math.floor(P.pos));
  const pos = P.zieht ? Number(z.value) : P.pos;
  z.style.setProperty('--wert', `${P.dauer > 0 ? Math.min(100, pos / P.dauer * 100) : 0}%`);
  z.setAttribute('aria-valuetext', fuellen(TD.p.von, { pos: dlZeit(pos), gesamt: dlZeit(P.dauer) }));
  $('pl-pos').textContent = dlZeit(pos);
  $('pl-rest').textContent = P.dauer > 0 ? (P.dauer - pos >= 1 ? '−' : '') + dlZeit(P.dauer - pos) : '';
}

// Bedienelemente zeigen und nach drei Sekunden Ruhe ausblenden — nie bei
// Pause oder offenem Menü.
function plZeigen() {
  document.documentElement.classList.remove('pl-ruhig');
  clearTimeout(P.uhr);
  P.uhr = setTimeout(() => {
    if (P.e && !P.pausiert && !P.menue && !P.zieht && $('pl-meldung').hidden) document.documentElement.classList.add('pl-ruhig');
  }, 3000);
}
const plSpringen = s => { P.pos = Math.max(0, Math.min(P.dauer || s, s)); P.ende = false; plMeldung(''); plBefehl('springen', P.pos); plZeitZeichnen(); plZeigen(); };
const plUmschalten = () => { if (P.ende) { plSpringen(0); plBefehl('pause', false); } else plBefehl('pause', !P.pausiert); plZeigen(); };
const plLaut = v => { P.laut = Math.max(0, Math.min(1, v)); if (P.stumm && v > 0) { P.stumm = false; plBefehl('stumm', false); } plBefehl('lautstaerke', P.laut); $('pl-laut').value = String(P.laut); plZeichnen(); plZeigen(); };
const plVollbild = () => { if (document.fullscreenElement) document.exitFullscreen().catch(() => {}); else document.documentElement.requestFullscreen().catch(() => {}); };

const spurName = (s, i) => {
  let sprache = '';
  if (s.sprache && s.sprache !== 'und') {
    try { sprache = new Intl.DisplayNames([document.documentElement.lang], { type: 'language' }).of(s.sprache) || s.sprache; } catch { sprache = s.sprache; }
  }
  return [sprache || (s.titel ? '' : fuellen(TD.p.spur, { n: i + 1 })), s.titel].filter(Boolean).join(' · ');
};
function plMenue(art) {
  const m = $('pl-menue');
  P.menue = P.menue === art ? '' : art;
  m.hidden = !P.menue;
  $('pl-ut').setAttribute('aria-expanded', String(P.menue === 'ut'));
  $('pl-ton').setAttribute('aria-expanded', String(P.menue === 'ton'));
  plZeigen();
  if (!P.menue) return;
  const typ = art === 'ut' ? 'sub' : 'audio';
  m.setAttribute('aria-label', art === 'ut' ? TD.p.untertitel : TD.p.tonspur);
  m.replaceChildren(el('div', 'pl-menue-titel', art === 'ut' ? TD.p.untertitel : TD.p.tonspurTitel));
  const zeile = (name, an, tun) => {
    const k = knopf(name, 'pl-spur', () => { tun(); plMenue(art); $(art === 'ut' ? 'pl-ut' : 'pl-ton').focus(); });
    k.setAttribute('role', 'menuitemradio');
    k.setAttribute('aria-checked', String(an));
    m.append(k);
  };
  if (art === 'ut') zeile(TD.p.aus, P.ut < 0, () => plBefehl('untertitel', null, { index: -1 }));
  P.spuren.filter(s => s.typ === typ).forEach((s, i) => zeile(spurName(s, i), (art === 'ut' ? P.ut : P.ton) === s.index,
    () => plBefehl(art === 'ut' ? 'untertitel' : 'ton', null, { index: s.index })));
  (m.querySelector('[aria-checked=true]') || m.querySelector('.pl-spur'))?.focus();
}

function plEreignis(e) {
  if (!P.e || !e) return;
  switch (e.art) {
    case 'geladen': P.pausiert = !!e.pausiert; if (e.dauer > 0) P.dauer = e.dauer; break;
    case 'zeit': P.pos = Number(e.pos) || 0; if (e.dauer > 0) P.dauer = e.dauer; return plZeitZeichnen();
    case 'dauer': if (e.dauer > 0) P.dauer = e.dauer; break;
    case 'pause': P.pausiert = !!e.wert; plZeigen(); break;
    case 'spuren': if (Array.isArray(e.liste)) P.spuren = e.liste; P.ton = e.ton; P.ut = e.untertitel; break;
    case 'stumm': P.stumm = !!e.wert; break;
    case 'ende': {
      P.ende = true; P.pausiert = true; P.pos = P.dauer;
      const n = naechsteFolge();
      plZeigen();
      if (n) plMeldung('', n); else return plSchliessen();
      break;
    }
    case 'fehler': plMeldung(TD.p.fehler); P.pausiert = true; plZeigen(); break;
    case 'taste':
      if (e.taste === 'abspielen') plUmschalten();
      else if (e.taste === 'stopp') plSchliessen();
      else if (e.taste === 'zurueck') plSpringen(P.pos - 10);
      else if (e.taste === 'naechste') { const n = naechsteFolge(); if (n) dlSpielen(n); }
      return;
    case 'geschlossen': return plSchliessen(true);
    default: return;
  }
  plZeichnen();
}

function plTaste(ev) {
  if (!P.e || ev.ctrlKey || ev.altKey || ev.metaKey) return;
  const imRegler = ev.target instanceof HTMLInputElement, imMenue = $('pl-menue').contains(ev.target);
  const taste = ev.key.length === 1 ? ev.key.toLowerCase() : ev.key;
  let hier = true;
  if (taste === 'Escape') { if (P.menue) { const a = P.menue; plMenue(a); $(a === 'ut' ? 'pl-ut' : 'pl-ton').focus(); } else if (!document.fullscreenElement) plSchliessen(); }
  else if (imMenue && (taste === 'ArrowDown' || taste === 'ArrowUp')) {
    const l = [...$('pl-menue').querySelectorAll('.pl-spur')], i = l.indexOf(document.activeElement);
    l[(i + (taste === 'ArrowDown' ? 1 : l.length - 1)) % l.length].focus();
  } else if (taste === 'k' || (taste === ' ' && !(ev.target instanceof HTMLButtonElement))) plUmschalten();
  else if (taste === 'j' || (taste === 'ArrowLeft' && !imRegler)) plSpringen(P.pos - 10);
  else if (taste === 'l' || (taste === 'ArrowRight' && !imRegler)) plSpringen(P.pos + 10);
  else if (taste === 'ArrowUp' && !imRegler) plLaut(P.laut + 0.05);
  else if (taste === 'ArrowDown' && !imRegler) plLaut(P.laut - 0.05);
  else if (taste === 'f') plVollbild();
  else if (taste === 'm') $('pl-stumm').click();
  else hier = false;
  if (hier) ev.preventDefault();
  plZeigen();
}

(() => {
  document.addEventListener('bobcine-liste', dlHolen);
  if (S.geladen) dlHolen();
  const p = window.lumenDesktop && window.lumenDesktop.player;
  if (p && p.beiEreignis) p.beiEreignis(plEreignis);
  $('pl-zu').addEventListener('click', () => plSchliessen());
  $('pl-toggle').addEventListener('click', plUmschalten);
  $('pl-zurueck10').addEventListener('click', () => plSpringen(P.pos - 10));
  $('pl-vor10').addEventListener('click', () => plSpringen(P.pos + 10));
  $('pl-stumm').addEventListener('click', () => { P.stumm = !P.stumm; plBefehl('stumm', P.stumm); plZeichnen(); plZeigen(); });
  $('pl-laut').addEventListener('input', ev => plLaut(Number(ev.target.value)));
  $('pl-voll').addEventListener('click', plVollbild);
  $('pl-ut').addEventListener('click', () => plMenue('ut'));
  $('pl-ton').addEventListener('click', () => plMenue('ton'));
  $('pl-zeit').addEventListener('input', () => { P.zieht = true; plZeitZeichnen(); plZeigen(); });
  $('pl-zeit').addEventListener('change', ev => { P.zieht = false; plSpringen(Number(ev.target.value)); });
  const pl = $('player');
  pl.addEventListener('mousemove', plZeigen);
  pl.addEventListener('focusin', plZeigen);
  pl.addEventListener('click', ev => { if (ev.target === pl) { if (P.menue) plMenue(P.menue); else plUmschalten(); } });
  pl.addEventListener('dblclick', ev => { if (ev.target === pl) plVollbild(); });
  document.addEventListener('keydown', plTaste);
  document.addEventListener('fullscreenchange', () => { if (P.e) plZeichnen(); });
  // Die Seite geht weg (Server gewählt, Bobcine zu): mpv hört auf.
  addEventListener('pagehide', () => { if (P.e) plBefehl('stopp'); });
})();
