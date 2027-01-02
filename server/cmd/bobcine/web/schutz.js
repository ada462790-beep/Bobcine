// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Profile schützen: PIN und Passwort ändern, Kinderprofile, Einladungen.
 *
 * Eigene Datei, damit app.js nicht noch länger wird. Hier stehen die
 * Dialoge und Bausteine; app.js ruft sie auf und hält den Zustand.
 *
 * Alle Texte sind ganze Sätze (mit Platzhaltern wie {name}), damit sie
 * sich später übersetzen lassen, ohne Satzteile zusammenzusetzen.
 */

import { tr, texte } from './sprache.js';
import { plusAbzeichen } from './plus.js';

// Wie esc in app.js: auch ' und Steuerzeichen für die Schreibrichtung
// (sonst liesse sich ein Name optisch umdrehen).
const esc = s => String(s ?? '').replace(/[\u202A-\u202E\u2066-\u2069]/g, '').replace(/[&<>"']/g,
  c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);

/* Die Texte an einer Stelle. {x} wird ersetzt. texte() übersetzt beim
   Lesen – so gilt ein Wechsel der Sprache auch für diese Tabelle. */
export const T = texte({
  ohneGrenze: 'ohne Grenze',
  bisFsk: 'bis FSK {n}',
  kinderprofil: 'Kinderprofil',
  kinderprofilBis: 'Kinderprofil · bis FSK {n}',
  schutzPin: 'Geschützt mit einer PIN.',
  schutzPasswort: 'Geschützt mit einem Passwort.',
  schutzOhne: 'Ohne Schutz – jeder im Haushalt kann dein Profil öffnen.',
  schutzOhneKurz: 'ohne Schutz',
  schutzPinKurz: 'mit PIN',
  schutzPasswortKurz: 'mit Passwort',
  falschHilfePin: 'Falls du sie vergessen hast, kann {name} sie in der Verwaltung zurücksetzen.',
  falschHilfePasswort: 'Falls du es vergessen hast, kann {name} es in der Verwaltung zurücksetzen.',
  falschHilfeBesitzer: 'Du bist selbst der Besitzer — deine PIN lässt sich nur auf dem Server zurücksetzen: mit „bobcine zuruecksetzen“, auf einer Synology über eine Aufgabe im Aufgabenplaner (Anleitung, Abschnitt „PIN vergessen“).',
  falschHilfeBesitzerPasswort: 'Du bist selbst der Besitzer — dein Passwort lässt sich nur auf dem Server zurücksetzen: mit „bobcine zuruecksetzen“, auf einer Synology über eine Aufgabe im Aufgabenplaner (Anleitung, Abschnitt „PIN vergessen“).',
  falschPin: 'Falsche PIN.',
  falschPasswort: 'Falsches Passwort.',
  verwaltungBrauchtSchutz: 'Bevor du die Verwaltung öffnest, schütze dein Profil mit einer PIN oder einem Passwort. Sonst könnte jeder im Haushalt mit einem Klick hinein.',
  unterwegsFrage: 'Diese Anmeldung kommt von unterwegs, nicht aus deinem Heimnetz. Gib den Code nur frei, wenn „{geraet}“ wirklich dein Gerät ist – niemand von Bobcine fragt dich je nach so einem Code.',
});

// t: früher eigene Ersetzung, jetzt die Übersetzung selbst (sprache.js).
export { tr as t };

/* Altersgrenzen: -1 heisst „ohne Grenze", 0 ist „nur FSK 0". */
export const ALTERSSTUFEN = [-1, 0, 6, 12, 16, 18];
export const KINDERSTUFEN = [0, 6, 12, 16];

export function altersName(n) {
  return n < 0 ? T.ohneGrenze : tr(T.bisFsk, { n });
}

export function altersOptionen(wert, stufen = ALTERSSTUFEN) {
  return stufen.map(n => `<option value="${n}"${Number(wert) === n ? ' selected' : ''}>${esc(altersName(n))}</option>`).join('');
}

/* Wie ein Profil geschützt ist — kurz für Listen, lang für „Ich". */
export function schutzText(art, kurz = false) {
  if (art === 'pin') return kurz ? T.schutzPinKurz : T.schutzPin;
  if (art === 'password') return kurz ? T.schutzPasswortKurz : T.schutzPasswort;
  return kurz ? T.schutzOhneKurz : T.schutzOhne;
}

/* Die Meldung bei falschem PIN: was nicht stimmt, und wer helfen kann. */
/* wer: der Name des Profils, das entsperrt werden soll. Ist es der
   Besitzer selbst, hilft „{Besitzer} kann es zurücksetzen" nicht — dann
   der Weg über den Server. */
/* Falsche PIN, falsches Passwort: eine kurze Zeile, die sagt, was es
   war. Wer helfen kann, steht in falschHilfe — die Anmeldung zeigt das
   erst ab dem zweiten Fehlversuch, leise darunter. */
export function falschMeldung(err) {
  if (err.art === 'password') return T.falschPasswort;
  if (err.art === 'pin') return T.falschPin;
  return err.message || '';
}
export function falschHilfe(err, wer = '') {
  const selbst = wer && err.hilfe && wer.trim().toLocaleLowerCase() === String(err.hilfe).trim().toLocaleLowerCase();
  if (selbst) return err.art === 'password' ? T.falschHilfeBesitzerPasswort : T.falschHilfeBesitzer;
  if (err.hilfe) return tr(err.art === 'password' ? T.falschHilfePasswort : T.falschHilfePin, { name: err.hilfe });
  return '';
}

/* ---------------------------------------------------------------- Dialoge */

function dialogRahmen(titelId) {
  const d = document.createElement('dialog');
  d.className = 'lumen glass glass--thick dialog-karte';
  if (document.documentElement.classList.contains('hell')) d.classList.add('light');
  d.setAttribute('aria-labelledby', titelId);
  // Wie der Bestätigungsdialog in app.js: Schrift, Lage und Grösse
  // ausdrücklich, weil ein <dialog> sie nicht von der Seite erbt.
  d.style.cssText = 'position:fixed;inset:0;margin:auto;height:fit-content;max-height:calc(100vh - 32px);' +
    'border:0;border-radius:22px;padding:22px;width:min(380px,calc(100vw - 32px));' +
    'box-sizing:border-box;overflow:auto;color:var(--label)';
  return d;
}

const FELD = 'width:100%;box-sizing:border-box;height:44px;border-radius:12px;border:0;outline:none;' +
  'background:var(--fill);color:var(--label);padding:0 14px;font:inherit;font-size:1rem';

/* Eine Frage mit Ja/Abbrechen. Gibt true zurück, wenn bestätigt. */
export function frage(titel, text, ja) {
  return new Promise(fertig => {
    const d = dialogRahmen('frage-t');
    d.innerHTML = `<form method="dialog" style="display:flex;flex-direction:column;gap:12px">
      <div id="frage-t" class="t-title" style="font-size:1.1875rem;font-weight:700">${esc(titel)}</div>
      <div class="t-body c-2">${esc(text)}</div>
      <div style="display:flex;gap:10px;justify-content:flex-end">
        <button type="button" class="btn btn-pill" value="ab">${tr('Abbrechen')}</button>
        <button class="btn btn-pill btn-pill--fill" value="ok">${esc(ja)}</button></div></form>`;
    document.body.appendChild(d);
    let ok = false;
    d.querySelector('button[value="ab"]').addEventListener('click', () => d.close());
    d.querySelector('form').addEventListener('submit', () => { ok = true; });
    d.addEventListener('close', () => { d.remove(); fertig(ok); });
    d.showModal();
  });
}

/* Eine Mitteilung mit nur einem Knopf – für Hinweise, bei denen es
   nichts zu entscheiden gibt. */
export function mitteilung(titel, text) {
  return new Promise(fertig => {
    const d = dialogRahmen('mitteilung-t');
    d.setAttribute('role', 'alertdialog');
    d.innerHTML = `<form method="dialog" style="display:flex;flex-direction:column;gap:12px">
      <div id="mitteilung-t" class="t-title" style="font-size:1.1875rem;font-weight:700">${esc(titel)}</div>
      <div class="t-body c-2">${esc(text)}</div>
      <div style="display:flex;justify-content:flex-end">
        <button class="btn btn-pill btn-pill--fill" value="ok">${tr('OK')}</button></div></form>`;
    document.body.appendChild(d);
    d.addEventListener('close', () => { d.remove(); fertig(); });
    d.showModal();
  });
}

/* PIN oder Passwort setzen.
 *   mitAlt:    erst den bisherigen Code fragen (eigenes Profil)
 *   altArt:    womit das Profil bisher geschützt ist
 *   ohneErlaubt: „Ohne Schutz" anbieten (nicht für Verwaltungsprofile)
 *   warnung:   was das Speichern sonst noch bewirkt – hervorgehoben, weil
 *              es nicht rückgängig zu machen ist
 *   senden(werte) → Promise; wirft einen Fehler, bleibt der Dialog offen
 *   und zeigt die Meldung. */
export function schutzDialog({ titel, hinweis = '', warnung = '', mitAlt = false, altArt = 'none', ohneErlaubt = true, senden }) {
  return new Promise(fertig => {
    const d = dialogRahmen('schutz-t');
    const arten = [['pin', 'PIN'], ['password', tr('Passwort')]];
    if (ohneErlaubt) arten.push(['none', tr('Ohne Schutz')]);
    let art = altArt === 'password' ? 'password' : 'pin';
    const zeichnen = fehler => {
      d.innerHTML = `<form method="dialog" style="display:flex;flex-direction:column;gap:12px">
        <div id="schutz-t" class="t-title" style="font-size:1.1875rem;font-weight:700">${esc(titel)}</div>
        ${hinweis ? `<div class="t-caption c-2">${esc(hinweis)}</div>` : ''}
        ${warnung ? `<div class="t-caption" role="note" style="color:var(--text-rot);font-weight:600">${esc(warnung)}</div>` : ''}
        ${mitAlt && altArt !== 'none' ? `<label class="t-caption c-2">${altArt === 'password' ? tr('Bisheriges Passwort') : tr('Bisherige PIN')}
          <input type="password" name="alt" autocomplete="current-password" required style="${FELD};margin-top:6px"
            inputmode="${altArt === 'pin' ? 'numeric' : 'text'}"></label>` : ''}
        <div role="tablist" style="display:inline-flex;padding:3px;border-radius:999px;background:var(--fill);gap:2px;align-self:flex-start">
          ${arten.map(([v, n]) => `<button type="button" class="tab-pill" role="tab" aria-selected="${art === v}" data-art="${v}"
            style="height:30px;font-size:.875rem">${n}</button>`).join('')}</div>
        ${art === 'none' ? `<div class="t-caption c-2">${esc(T.schutzOhne)}</div>` : `
          <label class="t-caption c-2">${art === 'pin' ? tr('Neue PIN – mindestens vier Ziffern') : tr('Neues Passwort – mindestens acht Zeichen')}
            <input type="password" name="neu" autocomplete="new-password" required minlength="${art === 'pin' ? 4 : 8}"
              ${art === 'pin' ? 'inputmode="numeric" pattern="[0-9]*"' : ''} style="${FELD};margin-top:6px"></label>
          <label class="t-caption c-2">${tr('Noch einmal')}
            <input type="password" name="neu2" autocomplete="new-password" required style="${FELD};margin-top:6px"
              ${art === 'pin' ? 'inputmode="numeric"' : ''}></label>`}
        <div class="err" role="alert">${esc(fehler || '')}</div>
        <div style="display:flex;gap:10px;justify-content:flex-end">
          <button type="button" class="btn btn-pill" value="ab">${tr('Abbrechen')}</button>
          <button class="btn btn-pill btn-pill--fill" value="ok">${tr('Speichern')}</button></div></form>`;
      d.querySelector('button[value="ab"]').addEventListener('click', () => { d.close(); });
      d.querySelectorAll('[data-art]').forEach(b => b.addEventListener('click', () => {
        art = b.dataset.art; zeichnen('');
      }));
      d.querySelector('form').addEventListener('submit', async e => {
        e.preventDefault();
        const f = e.target;
        const neu = f.neu ? f.neu.value : '';
        if (f.neu2 && f.neu2.value !== neu) return zeichnen(tr('Die beiden Eingaben stimmen nicht überein.'));
        try {
          await senden({ alt: f.alt ? f.alt.value : '', art, neu });
          fertig(true); d.close();
        } catch (err) {
          // Am Merkmal, nicht am Text erkennen: der Text ist übersetzt.
          if (err?.abgebrochen) return;
          zeichnen(err?.message || tr('Das hat nicht geklappt.'));
        }
      });
      const erstes = d.querySelector('input');
      if (erstes) erstes.focus();
    };
    zeichnen('');
    document.body.appendChild(d);
    d.addEventListener('close', () => { d.remove(); fertig(false); });
    d.showModal();
    const erstes = d.querySelector('input');
    if (erstes) erstes.focus();
  });
}

/* Das eigene Konto löschen. Fragt PIN oder Passwort — ein Profil ohne
   Schutz tippt stattdessen das Wort „LÖSCHEN" (englisch „DELETE"; der
   Server nimmt beide). Roter Knopf, der Fokus steht im Feld, Abbrechen
   geht immer.
 *   art:    womit das Profil geschützt ist (pin | password | none)
 *   senden(code, wort) → Promise; wirft einen Fehler, bleibt der Dialog
 *   offen und zeigt die Meldung. Gibt true zurück, wenn gelöscht. */
export function kontoLoeschenDialog({ art = 'none', senden }) {
  return new Promise(fertig => {
    const d = dialogRahmen('konto-loeschen-t');
    d.setAttribute('role', 'alertdialog');
    const wort = tr('LÖSCHEN');
    let geloescht = false;
    const zeichnen = (fehler, wert = '') => {
      d.innerHTML = `<form method="dialog" style="display:flex;flex-direction:column;gap:12px">
        <div id="konto-loeschen-t" class="t-title" style="font-size:1.1875rem;font-weight:700">${tr('Konto löschen?')}</div>
        <div class="t-body c-2">${tr('Dein Profil verschwindet von allen Geräten, samt Verlauf, Merkliste, Favoriten, Bewertungen und eigenen Listen. Was du in geteilte Listen anderer gelegt hast, bleibt dort.')}</div>
        <div class="t-caption" role="note" style="color:var(--text-rot);font-weight:600">${tr('Das lässt sich nicht rückgängig machen.')}</div>
        <label class="t-caption c-2">${art === 'password' ? tr('Zur Bestätigung dein Passwort')
          : art === 'pin' ? tr('Zur Bestätigung deine PIN') : esc(tr('Zur Bestätigung „{wort}“ eingeben', { wort }))}
          <input ${art === 'none' ? `type="text" autocapitalize="characters" autocomplete="off" spellcheck="false" value="${esc(wert)}"`
            : `type="password" autocomplete="current-password"${art === 'pin' ? ' inputmode="numeric"' : ''}`}
            name="code" required style="${FELD};margin-top:6px"${fehler ? ' aria-invalid="true" aria-describedby="konto-loeschen-fehler"' : ''}></label>
        <div class="err" id="konto-loeschen-fehler" role="alert"${fehler ? '' : ' hidden'}>${esc(fehler || '')}</div>
        <div style="display:flex;gap:10px;justify-content:flex-end;margin-top:4px">
          <button type="button" class="btn btn-pill btn-pill--fill" value="ab">${tr('Abbrechen')}</button>
          <button class="btn btn-pill btn-pill--rot" value="ok">${tr('Konto löschen')}</button></div></form>`;
      d.querySelector('button[value="ab"]').addEventListener('click', () => { d.close(); });
      d.querySelector('form').addEventListener('submit', async e => {
        e.preventDefault();
        const wert = e.target.code.value;
        // Nur einmal schicken, auch bei einem Doppelklick.
        const knopf = d.querySelector('button[value="ok"]');
        if (knopf.disabled) return;
        knopf.disabled = true;
        try {
          await senden(art === 'none' ? '' : wert, art === 'none' ? wert : '');
          geloescht = true; d.close();
        } catch (err) {
          knopf.disabled = false;
          if (err?.abgebrochen) return;
          // Das Bestätigungswort bleibt stehen (ein Tippfehler); PIN und
          // Passwort tippt man neu.
          zeichnen(err?.message || tr('Das hat nicht geklappt.'), art === 'none' ? wert : '');
        }
      });
      d.querySelector('input')?.focus();
    };
    zeichnen('');
    document.body.appendChild(d);
    d.addEventListener('close', () => { d.remove(); fertig(geloescht); });
    d.showModal();
    d.querySelector('input')?.focus();
  });
}

/* ---------------------------------------------------------------- Einladen */

/* Das Formular in „Konten und Rechte": Erwachsener oder Kind, bei Kindern
   die Altersgrenze, und welche Bibliotheken. Früher gab ein Knopf ohne
   Rückfrage alles frei und legte immer ein Erwachsenenkonto an. */
export function einladungsFormular(bibliotheken, kind) {
  return `<form id="inviteform" style="display:grid;gap:14px">
    <div role="radiogroup" aria-label="${tr('Art des Profils')}" class="segment segment--wahl" style="margin:0;justify-self:start">
      <label class="segment-knopf"><input type="radio" name="art" value="erwachsen"${kind ? '' : ' checked'} data-einladungsart>${tr('Erwachsenes Profil')}</label>
      <label class="segment-knopf"><input type="radio" name="art" value="kind"${kind ? ' checked' : ''} data-einladungsart>${esc(T.kinderprofil)}${plusAbzeichen('kinderprofile')}</label>
    </div>
    <div class="field" data-einladung-alter${kind ? '' : ' hidden'}><label for="ialter">${tr('Altersgrenze')}</label>
      <select id="ialter" name="alter">${altersOptionen(12, KINDERSTUFEN)}</select>
      <span class="hint">${tr('Ein Kinderprofil sieht nur Titel mit passender Freigabe – ungeprüfte Titel bleiben verborgen, Herunterladen ist aus.')}</span></div>
    <div class="field"><label>${tr('Bibliotheken')}</label>
      ${bibliotheken.length ? `<div class="schalter-liste">${bibliotheken.map(l => `<label class="schalter-zeile">
        <span class="t-body">${esc(l.name)}</span><input type="checkbox" name="lib" value="${esc(l.id)}" checked></label>`).join('')}</div>`
        : `<span class="hint">${tr('Noch keine Bibliotheken.')}</span>`}</div>
    <div class="form-fuss" style="margin-top:0"><button class="btn btn-primary" type="submit">${tr('Einladungslink erzeugen')}</button></div>
  </form>`;
}

// „2IH44II3V7DNNZNY" → „2IH4-4II3-V7DN-NZNY": in Vierergruppen liest
// und tippt man ihn am Fernseher leichter. Der Server nimmt ihn mit und
// ohne Bindestriche.
const codeGruppen = code => String(code).match(/.{1,4}/g)?.join('-') || code;

/* Nach dem Anlegen. inv: die Antwort des Servers, url: der Link im Heimnetz.
 * Mit einem Weg von aussen (inv.linkApp) steht zuoberst eine Nachricht zum
 * Weiterschicken: Sie trägt Server, Zertifikat und Code in einem, und die App
 * findet den Link darin selbst. Der Link für den Browser ist nur dabei, wo
 * der das Zertifikat kennt — sonst endete er vor einer Warnung. */
export function einladungsBox(url, inv) {
  const linkFeld = (id, titel, u, hinweis = '') => `
    <div class="field" style="margin-top:14px">
      <label for="${id}">${titel}</label>
      <div style="display:flex;gap:8px;align-items:center">
        <input id="${id}" class="mono" readonly style="flex:1;min-width:0" value="${esc(u)}" data-auswahl>
        <button type="button" class="btn btn-pill btn-pill--fill" style="flex:none" data-kopieren="${esc(u)}">${tr('Kopieren')}</button>
      </div>${hinweis ? `
      <span class="hint">${hinweis}</span>` : ''}
    </div>`;
  const nurCode = `
    <div class="field" style="margin-top:10px">
      <label>${tr('Oder nur der Code')}</label>
      <div style="display:flex;gap:8px;align-items:center">
        <span class="mono t-title3" style="flex:1;letter-spacing:.08em">${esc(codeGruppen(inv.code))}</span>
        <button type="button" class="btn btn-pill btn-pill--fill" style="flex:none" data-kopieren="${esc(inv.code)}">${tr('Kopieren')}</button>
      </div>
      <span class="hint">${tr('In der App auf dem Fernseher ist der Code einfacher als der Link.')}</span>
    </div>`;
  const aussen = inv.adresseAussen && inv.adresseAussen !== location.origin
    ? `${inv.adresseAussen}/?einladung=${encodeURIComponent(inv.code)}` : '';
  if (inv.linkApp && inv.nachricht) {
    const teilen = typeof navigator.share === 'function';
    return `<div class="einl">
      <div class="field"><label for="einladungstext">${tr('Diese Nachricht weiterschicken')}</label>
        <textarea id="einladungstext" readonly rows="9" spellcheck="false" data-auswahl>${esc(inv.nachricht)}</textarea>
        <div class="einl-knoepfe">${teilen ? `<button type="button" class="btn btn-primary" data-teilen="${esc(inv.nachricht)}">${tr('Teilen')}</button>` : ''}
          <button type="button" class="btn ${teilen ? 'btn-pill btn-pill--fill' : 'btn-primary'}" data-kopieren="${esc(inv.nachricht)}" data-kopiert="${esc(tr('Nachricht kopiert'))}">${tr('Nachricht kopieren')}</button></div>
        <span class="hint">${tr('Geht von überall, auch wenn jemand noch nie bei dir zu Hause war. Schick sie nur der Person, die du meinst.')}</span></div>
      <figure class="einl-qr"><img class="uw-qr" src="${esc(inv.qrApp)}" alt="${esc(tr('Einladung als Code'))}" width="232" height="232">
        <figcaption>${tr('Steht die Person neben dir? Bobcine-App installieren, dann diesen Code mit der Kamera scannen.')}</figcaption></figure>
    </div>
    <details class="uw-mehr einl-heim"><summary><span class="uw-chev"><svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 5 7 7-7 7"/></svg></span>${tr('Bei dir zu Hause oder am Fernseher')}</summary>
      ${linkFeld('einladungslink', tr('Link für den Browser, nur im Heimnetz'), url)}${nurCode}</details>${aussen
        ? linkFeld('einladungslink-aussen', tr('Ohne App, im Browser'), aussen, tr('Funktioniert auch unterwegs.')) : ''}`;
  }
  // Mit einer eigenen Adresse von aussen zuerst der Link für unterwegs —
  // wer die Einladung im Chat bekommt, sitzt selten im selben WLAN.
  return (aussen
    ? linkFeld('einladungslink', tr('Diesen Link weitergeben'), aussen, tr('Funktioniert auch unterwegs.')) +
      linkFeld('einladungslink-heim', tr('Nur im Heimnetz'), url)
    : linkFeld('einladungslink', tr('Diesen Link weitergeben'), url)) + nurCode;
}
