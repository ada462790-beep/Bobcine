// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Bewertungen: von IMDb übernehmen, mit TMDb und Trakt abgleichen
 * (Issue #10; server: api/abgleich.go, api/imdb_import.go).
 *
 * Nur für das eigene Profil. Bobcine sieht bei TMDb und Trakt nie ein
 * Passwort: Angemeldet wird auf der Seite des Dienstes, Bobcine bekommt
 * ein Token und behält es im Server — hierher kommt nur, ob verbunden,
 * mit welchem Namen und in welchem Modus. Kinderprofile verbinden keine
 * Dienste.
 *
 * IMDb nur als Import: IMDb hat keine Schnittstelle für persönliche
 * Bewertungen. Bobcine meldet sich dort nicht mit Konto und Passwort an. */

import { api } from './api.js';
import { U, escH, fenster, meldung, fehlerText, beschaeftigt } from './fenster.js';
import { tr, sprache, datum } from './sprache.js';

const NAME = { tmdb: 'TMDb', trakt: 'Trakt' };
const zahl = n => (n || 0).toLocaleString(sprache());

/* Ich › Bewertungen: drei Zeilen, jede öffnet ihr Fenster. */
export function einstellungenBewertungen(konto) {
  const zeile = (attr, name, text) => `<button class="btn row" style="width:100%;justify-content:flex-start;min-height:52px;gap:12px" ${attr}>
      <span style="flex:1;text-align:left"><span class="t-body">${name}</span>
      <span class="t-caption c-2" style="display:block">${text}</span></span>
      ${U.svg(U.I.chev, 14, 2.4)}</button>`;
  return zeile('data-bw-imdb', tr('Bewertungen von IMDb übernehmen'), tr('Export „Your Ratings“ als CSV-Datei'))
    + (konto?.isKid ? '' : zeile('data-bw-dienst="tmdb"', tr('Mit TMDb abgleichen'), tr('Bewertungen senden und holen'))
      + zeile('data-bw-dienst="trakt"', tr('Mit Trakt abgleichen'), tr('Bewertungen senden und holen')));
}

/* Klicks aus der Seite. true = erledigt. */
export function bewertungenKlick(e) {
  const n = e.target.closest('[data-bw-imdb],[data-bw-dienst]');
  if (!n) return false;
  if (n.hasAttribute('data-bw-imdb')) imdbOeffnen();
  else dienstOeffnen(n.dataset.bwDienst);
  return true;
}

/* ---------------------------------------------------------------- IMDb */

function imdbOeffnen() {
  const d = fenster({ titel: tr('Bewertungen von IMDb übernehmen') });
  d.inhalt.innerHTML = `
    <p class="t-body c-2" style="margin:4px 0 0;line-height:1.5">${tr('Auf imdb.com unter „Your Ratings“ über das Menü „⋯“ die Liste exportieren und die CSV-Datei hier auswählen. Zugeordnet wird über die IMDb-Nummer (etwa tt0133093), nicht über den Titel.')}</p>
    <form data-bw-imdbform autocomplete="off">
      <div class="ff"><div class="ff-kopf"><label for="bw-datei">${tr('CSV-Datei von IMDb')}</label></div>
        <input id="bw-datei" name="datei" type="file" accept=".csv,text/csv" required></div>
      <label class="wahl-check"><input type="checkbox" name="ueberschreiben">
        <span style="flex:1">${tr('Bestehende Bewertungen überschreiben')}
          <span class="ff-hinweis" style="display:block">${tr('Sonst bleibt, was du in Bobcine schon bewertet hast.')}</span></span></label>
      <label class="wahl-check"><input type="checkbox" name="wuensche">
        <span style="flex:1">${tr('Fehlende Titel als Wunsch anlegen')}
          <span class="ff-hinweis" style="display:block">${tr('Kommt der Titel später in die Mediathek, bekommt er deine Bewertung.')}</span></span></label>
      <div data-meldung hidden></div>
      <div class="fenster-fuss"><button class="btn btn-primary" style="height:40px" data-laeuft="${tr('Übernehme …')}">${tr('Übernehmen')}</button></div>
    </form>`;
  d.addEventListener('submit', async e => {
    e.preventDefault();
    const f = e.target;
    meldung(d.inhalt, '');
    const datei = f.datei.files?.[0];
    if (!datei) { meldung(d.inhalt, tr('Bitte eine Datei auswählen.')); return; }
    if (datei.size > 8 * 1024 * 1024) { meldung(d.inhalt, tr('Die Datei ist zu gross (höchstens 8 MB).')); return; }
    try {
      let erg;
      await beschaeftigt(f.querySelector('button'), async () => {
        erg = await api.imdbHochladen(datei, { ueberschreiben: f.ueberschreiben.checked, wuensche: f.wuensche.checked });
      });
      const teile = [tr('{uebernommen} übernommen, {nichtDa} nicht in der Mediathek', { uebernommen: zahl(erg.uebernommen), nichtDa: zahl(erg.nichtDa) })];
      if (erg.schonBewertet) teile.push(tr('{n} schon bewertet und behalten', { n: zahl(erg.schonBewertet) }));
      if (erg.alsWunsch) teile.push(tr('{n} als Wunsch angelegt', { n: zahl(erg.alsWunsch) }));
      if (erg.ungueltig) teile.push(tr('{n} Zeilen nicht lesbar', { n: zahl(erg.ungueltig) }));
      d.inhalt.innerHTML = `<div class="fenster-meldung fenster-meldung--info" role="status">${escH(teile.join(' · '))}</div>
        <div class="fenster-fuss"><button class="btn btn-primary" style="height:40px" data-fenster-zu>${tr('Fertig')}</button></div>`;
      if (erg.uebernommen) U.load?.();
    } catch (err) { meldung(d.inhalt, fehlerText(err)); }
  });
}

/* ---------------------------------------------------------------- TMDb und Trakt */

function dienstOeffnen(dienst) {
  if (!NAME[dienst]) return;
  let lauf = null; // Zeitgeber des Nachfragens (Trakt)
  let offen = true;
  const d = fenster({ titel: tr('Mit {dienst} abgleichen', { dienst: NAME[dienst] }), zu: () => { offen = false; clearTimeout(lauf); } });

  const hinweise = () => {
    const h = [tr('Bobcine sieht dein Passwort nicht. Du meldest dich auf der Seite von {dienst} an; Bobcine bekommt nur einen Zugang, den du hier jederzeit wieder trennst.', { dienst: NAME[dienst] }),
      tr('Deine Bewertungen fliessen bei {dienst} in die öffentlichen Durchschnitte ein.', { dienst: NAME[dienst] })];
    if (dienst === 'tmdb') h.push(tr('TMDb nimmt einen bewerteten Titel von deiner dortigen Merkliste.'));
    return `<ul class="ff-hinweis" style="margin:10px 0 0;padding-left:18px;line-height:1.5">${h.map(x => `<li>${escH(x)}</li>`).join('')}</ul>`;
  };

  const laden = async () => {
    d.inhalt.innerHTML = `<div class="fenster-laden" role="status"><span class="spin"></span>${escH(tr('Einen Moment …'))}</div>`;
    try {
      const st = await api.abgleichStand();
      if (!offen) return;
      zeigen((st.dienste || []).find(x => x.dienst === dienst) || {}, st.kind);
    } catch (err) {
      d.inhalt.innerHTML = '<div data-meldung hidden></div>';
      meldung(d.inhalt, fehlerText(err));
    }
  };

  const modusWahl = modus => `<div class="ff"><div class="ff-kopf"><label for="bw-modus">${tr('Richtung')}</label></div>
      <select id="bw-modus" name="modus" data-bw-modus>
        ${[['beides', tr('Senden und holen')], ['senden', tr('Nur senden (Bobcine → {dienst})', { dienst: NAME[dienst] })],
           ['holen', tr('Nur holen ({dienst} → Bobcine)', { dienst: NAME[dienst] })]]
          .map(([w, n]) => `<option value="${w}"${modus === w ? ' selected' : ''}>${escH(n)}</option>`).join('')}
      </select>
      <span class="ff-hinweis">${tr('Bewertest du in Bobcine, geht es sofort hinüber. Geholt wird einmal am Tag. Bei einem Widerspruch gewinnt die neuere Bewertung.')}</span></div>`;

  const fehlerZeile = f => !f ? '' : `<div class="fenster-meldung fenster-meldung--fehler" role="alert">${escH(f === 'abgemeldet'
    ? tr('{dienst} hat die Anmeldung beendet. Bitte trennen und neu verbinden.', { dienst: NAME[dienst] })
    : tr('{dienst} war beim letzten Abgleich nicht erreichbar. Bobcine versucht es wieder.', { dienst: NAME[dienst] }))}</div>`;

  const zeigen = (a, kind) => {
    if (kind) {
      d.inhalt.innerHTML = `<div class="fenster-meldung fenster-meldung--info">${escH(tr('Kinderprofile können keine Dienste verbinden.'))}</div>`;
      return;
    }
    if (!a.verfuegbar) {
      d.inhalt.innerHTML = `<div class="fenster-meldung fenster-meldung--info">${escH(a.grund === 'fehlt_app'
        ? tr('Für Trakt braucht dieser Server eine eigene App bei Trakt. Der Besitzer legt sie auf trakt.tv an und trägt sie unter Verwaltung › Metadaten ein.')
        : tr('Für TMDb braucht dieser Server einen TMDb-Schlüssel. Der Besitzer trägt ihn unter Verwaltung › Metadaten ein.'))}</div>
        ${a.verbunden ? `<div class="fenster-fuss"><button class="btn btn-pill btn-pill--fill" style="height:40px;color:var(--text-rot)" data-bw-trennen data-laeuft="${tr('Trenne …')}">${tr('Trennen')}</button></div>` : ''}`;
      return;
    }
    if (!a.verbunden) {
      d.inhalt.innerHTML = `<p class="t-body c-2" style="margin:4px 0 0;line-height:1.5">${escH(tr('Bewertungen aus Bobcine kommen bei {dienst} an, und was du dort bewertest, kommt nach Bobcine — nur für dein Profil.', { dienst: NAME[dienst] }))}</p>
        ${hinweise()}
        <div data-meldung hidden></div>
        <div class="fenster-fuss"><button class="btn btn-primary" style="height:40px" data-bw-verbinden data-laeuft="${tr('Verbinde …')}">${escH(tr('Mit {dienst} verbinden', { dienst: NAME[dienst] }))}</button></div>`;
      return;
    }
    d.inhalt.innerHTML = `<div class="abgleich-dienst">
        <span class="abgleich-text"><span class="t-body">${escH(a.konto ? tr('Verbunden als {name}', { name: a.konto }) : tr('Verbunden'))}</span>
          <span class="t-caption c-2" style="display:block">${a.laeuft ? escH(tr('Gleicht gerade ab …'))
            : a.geholtAm ? escH(tr('Zuletzt abgeglichen: {wann}', { wann: datum(a.geholtAm + 'T12:00:00Z', { day: 'numeric', month: 'long' }) }))
            : escH(tr('Noch nicht abgeglichen'))}${a.ausstehend ? ' · ' + escH(tr('{n} warten aufs Senden', { n: zahl(a.ausstehend) })) : ''}</span></span>
      </div>
      ${fehlerZeile(a.fehler)}
      ${modusWahl(a.modus)}
      ${hinweise()}
      <div data-meldung hidden></div>
      <div class="fenster-fuss">
        <button class="btn btn-pill btn-pill--fill" style="height:40px;color:var(--text-rot)" data-bw-trennen data-laeuft="${tr('Trenne …')}">${tr('Trennen')}</button>
        <button class="btn btn-primary" style="height:40px" data-bw-jetzt data-laeuft="${tr('Gleicht ab …')}">${tr('Jetzt abgleichen')}</button></div>`;
  };

  // TMDb: auf themoviedb.org bestätigen, dann „Ich habe bestätigt".
  const tmdbSchritt = adresse => {
    d.inhalt.innerHTML = `<p class="t-body c-2" style="margin:4px 0 0;line-height:1.5">${escH(tr('Bestätige auf themoviedb.org, dass Bobcine deine Bewertungen lesen und setzen darf. Danach hier weiter.'))}</p>
      <p style="margin:14px 0 0"><a class="btn btn-pill btn-pill--fill" style="height:40px;display:inline-flex;align-items:center" href="${escH(adresse)}" target="_blank" rel="noopener noreferrer">${tr('Auf themoviedb.org bestätigen')}</a></p>
      <div data-meldung hidden></div>
      <div class="fenster-fuss"><button class="btn btn-primary" style="height:40px" data-bw-pruefen data-laeuft="${tr('Prüfe …')}">${tr('Ich habe bestätigt')}</button></div>`;
  };

  // Trakt: Code eingeben; Bobcine fragt derweil selbst nach.
  const traktSchritt = a => {
    d.inhalt.innerHTML = `<p class="t-body c-2" style="margin:4px 0 0;line-height:1.5">${escH(tr('Öffne die Seite von Trakt und gib dort diesen Code ein:'))}</p>
      <p class="abgleich-code" style="margin:12px 0 0">${escH(a.code)}</p>
      <p style="margin:12px 0 0"><a class="btn btn-pill btn-pill--fill" style="height:40px;display:inline-flex;align-items:center" href="${escH(/^https:\/\//.test(a.adresse) ? a.adresse : 'https://trakt.tv/activate')}" target="_blank" rel="noopener noreferrer">${tr('trakt.tv öffnen')}</a></p>
      <div class="fenster-laden" role="status" aria-live="polite" style="margin-top:14px"><span class="spin"></span>${escH(tr('Wartet auf die Bestätigung …'))}</div>
      <div data-meldung hidden></div>`;
    const abstand = Math.max(2, a.abstand || 5) * 1000;
    const bis = Date.now() + (a.ablauf || 600) * 1000;
    const fragen = async () => {
      if (!offen) return;
      if (Date.now() > bis) { meldung(d.inhalt, tr('Der Code ist abgelaufen. Bitte noch einmal verbinden.')); return; }
      try {
        const r = await api.abgleichPruefen(dienst);
        if (!offen) return;
        if (r?.verbunden) { U.toast?.(tr('Mit {dienst} verbunden', { dienst: NAME[dienst] })); laden(); return; }
        lauf = setTimeout(fragen, abstand);
      } catch (err) { meldung(d.inhalt, fehlerText(err)); }
    };
    lauf = setTimeout(fragen, abstand);
  };

  d.addEventListener('click', async e => {
    const k = e.target.closest('button');
    if (!k) return;
    meldung(d.inhalt, '');
    try {
      if (k.hasAttribute('data-bw-verbinden')) {
        let a;
        await beschaeftigt(k, async () => { a = await api.abgleichVerbinden(dienst); });
        if (dienst === 'tmdb') tmdbSchritt(a.adresse);
        else traktSchritt(a);
      } else if (k.hasAttribute('data-bw-pruefen')) {
        let r;
        await beschaeftigt(k, async () => { r = await api.abgleichPruefen(dienst); });
        if (r?.verbunden) { U.toast?.(tr('Mit {dienst} verbunden', { dienst: NAME[dienst] })); laden(); }
        else meldung(d.inhalt, tr('Noch nicht bestätigt. Bitte auf themoviedb.org erlauben und dann noch einmal.'), 'info');
      } else if (k.hasAttribute('data-bw-jetzt')) {
        await beschaeftigt(k, () => api.abgleichJetzt(dienst));
        // Der Abgleich läuft im Hintergrund; kurz danach den Stand zeigen.
        clearTimeout(lauf);
        lauf = setTimeout(laden, 2500);
        meldung(d.inhalt, tr('Abgleich läuft …'), 'info');
      } else if (k.hasAttribute('data-bw-trennen')) {
        await beschaeftigt(k, () => api.abgleichTrennen(dienst));
        U.toast?.(tr('Von {dienst} getrennt', { dienst: NAME[dienst] }));
        laden();
      }
    } catch (err) { meldung(d.inhalt, fehlerText(err)); }
  });
  d.addEventListener('change', async e => {
    if (!e.target.matches('[data-bw-modus]')) return;
    try { await api.abgleichModus(dienst, e.target.value); U.toast?.(tr('Gespeichert')); }
    catch (err) { meldung(d.inhalt, fehlerText(err)); }
  });
  laden();
}
