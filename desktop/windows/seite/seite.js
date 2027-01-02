// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Die eingebaute Seite: Server hinzufügen, wählen, entfernen. Sie spricht
// über die Brücke (bruecke.js) mit der App; die prüft die Adresse (aus Go,
// nicht aus der Seite — ein Bobcine-Server erlaubt fremden Seiten keine
// Abfragen, und das soll so bleiben) und merkt sich die Liste in
// %APPDATA%\Bobcine\server.json.

'use strict';

const DE = (navigator.language || 'de').toLowerCase().startsWith('de');
document.documentElement.lang = DE ? 'de' : 'en';

// Zwei Sprachen: Deutsch (Schweizer Schreibweise, wie die Web-App für
// de-CH) und Englisch für alles andere. Die Texte meiden ß-Wörter, damit
// sie auch in Deutschland und Österreich stimmen.
const T = DE ? {
  untertitelNeu: 'Verbinde dich mit deinem Bobcine-Server.',
  untertitelListe: 'Wähle einen Server.',
  listeTitel: 'Deine Server',
  neu: 'Server hinzufügen',
  einl: {
    titel: 'Einladung einfügen',
    hinweis: 'Hast du eine Nachricht mit einer Einladung bekommen? Kopiere sie ganz und setze sie hier ein.',
    weiter: 'Weiter', verbinden: 'Verbinden', abbrechen: 'Abbrechen', laeuft: 'Verbindet …',
    frage: 'Mit {adresse} verbinden?',
    frageEinladung: 'Danach wählst du einen Namen und eine PIN oder ein Passwort. Verbinde dich nur, wenn du die Einladung von jemandem hast, den du kennst.',
    frageLink: 'Verbinde dich nur, wenn der Link von dir oder dem Besitzer des Servers kommt.',
    frageSchon: 'Dieser PC ist bei {name} schon angemeldet. Bobcine merkt sich die Adresse für unterwegs.',
  },
  formTitel: 'Server hinzufügen',
  adresse: 'Adresse',
  hinweis: 'Die Adresse, unter der Bobcine im Browser läuft – etwa 192.168.1.10:8097 oder bobcine.example.org. Ohne Anschluss versucht Bobcine 8097.',
  verbinden: 'Verbinden',
  abbrechen: 'Abbrechen',
  suche: 'Suche Bobcine …',
  gefunden: 'Gefunden: {name}',
  entfernen: '{name} entfernen',
  entfernenFrage: 'Entfernen?',
  entfernenJa: 'Entfernen',
  aktiv: 'zuletzt gewählt',
  zuHause: 'Zu Hause: {adresse}',
  unterwegs: 'Unterwegs: {adresse}',
  erneut: 'Erneut versuchen',
  fuss: 'Bobcine für Windows {v} · Server wechseln: Strg+Umschalt+S',
  einstellungen: 'Einstellungen',
  autoUpdate: 'Updates automatisch installieren',
  autoUpdateHinweis: 'Bobcine lädt neue Fassungen selbst, prüft ihre Unterschrift und installiert sie, wenn du Bobcine beendest – nie mitten in einem Film. Ist das aus, bietet Bobcine Updates nur an.',
  autoUpdateFehler: 'Die Einstellung konnte nicht gespeichert werden.',
  helfer: {
    titel: 'Umwandlungs-Helfer',
    an: 'Diesen PC als Umwandlungs-Helfer verwenden',
    hinweis: 'Der PC rechnet für deinen Bobcine-Server Filme mit alten Bildformaten (DivX/XviD, MPEG-2, WMV …) neu, am liebsten mit der Grafikkarte. Er arbeitet nur, solange Bobcine läuft, und ruht, während du hier einen Film schaust.',
    fehlt: 'Diese Installation bringt den Helfer nicht mit (bobcine-helfer.exe fehlt). Bitte Bobcine neu installieren.',
    koppelnTitel: 'Mit einem Server koppeln',
    server: 'Server',
    code: 'Kopplungscode',
    name: 'Name dieses PCs',
    codeHinweis: 'Den Code zeigt die Web-App unter Verwaltung › Neu kodieren › Helfer hinzufügen. Er gilt 10 Minuten.',
    koppeln: 'Koppeln',
    koppelt: 'Koppelt …',
    gekoppelt: 'Gekoppelt.',
    zustand: {
      aus: 'Ausgeschaltet', startet: 'Startet …', neustart: 'Startet neu …', bereit: 'Bereit – gerade nichts zu tun',
      arbeitet: 'Rechnet gerade', getrennt: 'Keine Verbindung zum Server', entkoppelt: 'Auf dem Server entfernt – bitte neu koppeln',
      pausiert: 'Pausiert – {grund}',
    },
    grund: {
      hand: 'von Hand', wiedergabe: 'hier läuft ein Film', zeitfenster: 'ausserhalb des Zeitfensters',
      benutzung: 'der PC wird benutzt', vollbild: 'ein Spiel oder Vollbild läuft', platz: 'zu wenig Platz im Arbeitsordner',
      verwaltung: 'in der Verwaltung angehalten',
    },
    schritt: { laden: 'Lädt …', kodieren: 'Kodiert …', hochladen: 'Lädt hoch …' },
    rest: 'noch etwa {n} Min.', restKurz: 'noch knapp eine Minute', restStd: 'noch etwa {n} Std.',
    mit: 'Mit {server}', geraet: 'Grafikkarte: {geraet}', prozessor: 'Prozessor (keine Grafikkarte gefunden)',
    prozessorKurz: 'Rechnet mit dem Prozessor', zitat: '„{t}“', nichtBenutzt: '{geraet} wird nicht benutzt: {grund}',
    rechnet: 'Rechnet: {titel}', bereitHinweis: 'Keine Filme in der Warteschlange. Filme einreihen: in Bobcine unter Verwaltung › Neu kodieren.',
    zuletzt: 'Zuletzt fertig: {titel} · {wann}', zuletztFehler: 'Zuletzt gescheitert: {titel} · {wann}', heute: 'Heute {n} fertig',
    gerade: 'gerade eben', vorMin: 'vor {n} Min.', vorStd: 'vor {n} Std.', einFilm: 'ein Film',
    fehlgrund: {
      treiber_alt: 'Grafiktreiber zu alt – bitte aktualisieren', treiber_alt_v: 'Grafiktreiber zu alt (nötig: {v} oder neuer) – bitte aktualisieren',
      kein_treiber: 'Grafiktreiber fehlt oder lässt sich nicht laden', nicht_faehig: 'die Karte kann so nicht kodieren',
      besetzt: 'keine freie Kodier-Sitzung – läuft ein anderes Programm oder Remotedesktop?', zeit: 'der Test hing',
      ffmpeg: 'das mitgelieferte FFmpeg kennt das Verfahren nicht', unbekannt: 'unbekannter Fehler',
    },
    pausieren: 'Pausieren', weiter: 'Weiter',
    einstellungen: 'Einstellungen des Helfers',
    zeitfenster: 'Nur in einem Zeitfenster', von: 'von', bis: 'bis',
    benutzung: 'Pause, wenn ich den PC benutze', vollbild: 'Pause bei Vollbild und Spielen',
    verfahren: 'Grafikkarte', auto: 'Automatisch (empfohlen)', software: 'Prozessor',
    ordner: 'Arbeitsordner', ordnerHinweis: 'Hier liegt der Film, solange der Helfer daran rechnet – etwa doppelt so viel Platz wie der grösste Film.',
    autostart: 'Mit Windows starten',
    autostartHinweis: 'Bobcine startet bei der Anmeldung minimiert in der Taskleiste, damit der Helfer arbeiten kann. Schliesst du das Fenster, ruht auch der Helfer.',
    trennen: 'Helfer trennen', trennenFrage: 'Vom Server trennen?', abbrechen: 'Abbrechen',
    fehler: {
      code_ungueltig: 'Der Code stimmt nicht oder ist abgelaufen. Hol in der Verwaltung einen neuen.',
      plus_noetig: 'Umwandlungs-Helfer gehören zu Bobcine Plus. Der Besitzer des Servers kann es freischalten.',
      nicht_erreichbar: 'Der Server antwortet nicht. Läuft er, und ist dieser PC im selben Netz?',
      helfer_fehlt: 'bobcine-helfer.exe fehlt. Bitte Bobcine neu installieren.',
      veraltet: 'Helfer und Server passen nicht zusammen. Bitte Bobcine auf beiden aktualisieren.',
      zeit: 'Der Helfer hat nicht rechtzeitig geantwortet. Versuche es noch einmal.',
      bremse: 'Zu viele Versuche mit falschem Code. Warte ein paar Minuten und versuche es dann noch einmal.',
      eingabe: 'Das lässt sich so nicht speichern. Bitte die Eingabe prüfen.',
      helfer_fehler: 'Das Koppeln hat nicht geklappt: {text}',
      unbekannt: 'Das hat nicht geklappt. Versuche es noch einmal.',
    },
  },
  fehler: {
    adresse_ungueltig: 'Das sieht nicht nach einer Adresse aus. Beispiel: 192.168.1.10:8097',
    nicht_erreichbar: 'Unter dieser Adresse antwortet nichts. Läuft der Server, und ist dieser Rechner im selben Netz?',
    kein_bobcine: 'Dort antwortet etwas, aber kein Bobcine-Server.',
    zertifikat: 'Dieser PC kennt deinen Server noch nicht. Verbinde ihn einmal zu Hause und melde dich dort an – danach geht es auch unterwegs.',
    link_keiner: 'Darin ist keine Einladung von Bobcine. Kopiere die ganze Nachricht und versuch es noch einmal.',
    link_unvollstaendig: 'Der Link ist nicht vollständig. Kopiere die ganze Nachricht noch einmal, vom Anfang bis zum Ende.',
    link_nicht_erreichbar: 'Der Server antwortet gerade nicht. Ist er eingeschaltet, und hat dieser PC Internet? Im selben Netz wie der Server geht es manchmal nur über seine Adresse zu Hause.',
    link_zertifikat: 'Verbunden wurde nichts: Der Server weist sich anders aus, als es im Link steht. Vielleicht wurde er neu eingerichtet – lass dir einen neuen Link schicken.',
    link_anderer_server: 'Verbunden wurde nichts: Unter dieser Adresse antwortet ein anderer Server als der im Link. Lass dir einen neuen Link schicken.',
    unbekannt: 'Das hat nicht geklappt. Versuche es noch einmal.',
  },
  ladenFehler: {
    nicht_erreichbar: '{name} ist gerade nicht erreichbar.',
    zertifikat: 'Das Zertifikat von {name} ist nicht gültig.',
    anderer_server: 'Unter der Adresse für unterwegs antwortet ein anderer Server als {name}. Bobcine lädt ihn nicht – prüf die eigene Adresse in der Verwaltung.',
    server_zu_alt: '{name} ist für den Wechsel nach unterwegs zu alt. Aktualisiere Bobcine auf dem Server.',
    beweis_fehlt: '{name} ist von hier aus nicht erreichbar. Für den Weg von unterwegs einmal zu Hause in {name} anmelden.',
    heim_unbewiesen: 'Unter der Heimadresse von {name} antwortet ein Gerät, das sich nicht als dein Server ausweisen kann – Bobcine lädt es nicht, und deine Anmeldung geht nicht hin. Das kommt auch vor, wenn dieser Rechner anderswo abgemeldet wurde (etwa nach einer PIN-Änderung) oder {name} neu aufgesetzt oder anders eingerichtet ist. Bist du zu Hause in deinem eigenen WLAN, entferne {name} hier und füge ihn neu hinzu.',
  },
} : {
  untertitelNeu: 'Connect to your Bobcine server.',
  untertitelListe: 'Choose a server.',
  listeTitel: 'Your Servers',
  neu: 'Add Server',
  einl: {
    titel: 'Paste Invitation',
    hinweis: 'Got a message with an invitation? Copy all of it and paste it here.',
    weiter: 'Continue', verbinden: 'Connect', abbrechen: 'Cancel', laeuft: 'Connecting …',
    frage: 'Connect to {adresse}?',
    frageEinladung: 'Next you’ll choose a name and a PIN or password. Only connect if the invitation came from someone you know.',
    frageLink: 'Only connect if the link comes from you or the owner of the server.',
    frageSchon: 'This PC is already signed in to {name}. Bobcine will remember the address for use away from home.',
  },
  formTitel: 'Add Server',
  adresse: 'Address',
  hinweis: 'The address you use for Bobcine in the browser – for example 192.168.1.10:8097 or bobcine.example.org. Without a port, Bobcine tries 8097.',
  verbinden: 'Connect',
  abbrechen: 'Cancel',
  suche: 'Looking for Bobcine …',
  gefunden: 'Found: {name}',
  entfernen: 'Remove {name}',
  entfernenFrage: 'Remove?',
  entfernenJa: 'Remove',
  aktiv: 'last used',
  zuHause: 'At home: {adresse}',
  unterwegs: 'Away: {adresse}',
  erneut: 'Try Again',
  fuss: 'Bobcine for Windows {v} · Switch server: Ctrl+Shift+S',
  einstellungen: 'Settings',
  autoUpdate: 'Install updates automatically',
  autoUpdateHinweis: 'Bobcine downloads new versions itself, checks their signature and installs them when you quit Bobcine – never in the middle of a movie. When this is off, Bobcine only offers updates.',
  autoUpdateFehler: 'The setting couldn’t be saved.',
  helfer: {
    titel: 'Conversion Helper',
    an: 'Use this PC as a conversion helper',
    hinweis: 'This PC re-encodes movies with old video formats (DivX/XviD, MPEG-2, WMV …) for your Bobcine server, using the graphics card where possible. It only works while Bobcine is running, and it rests while you watch a movie here.',
    fehlt: 'This installation doesn’t include the helper (bobcine-helfer.exe is missing). Please reinstall Bobcine.',
    koppelnTitel: 'Pair with a Server',
    server: 'Server',
    code: 'Pairing code',
    name: 'Name of this PC',
    codeHinweis: 'The web app shows the code under Admin › Re-encode › Add Helper. It is valid for 10 minutes.',
    koppeln: 'Pair',
    koppelt: 'Pairing …',
    gekoppelt: 'Paired.',
    zustand: {
      aus: 'Turned off', startet: 'Starting …', neustart: 'Restarting …', bereit: 'Ready – nothing to do right now',
      arbeitet: 'Working now', getrennt: 'No connection to the server', entkoppelt: 'Removed on the server – please pair again',
      pausiert: 'Paused – {grund}',
    },
    grund: {
      hand: 'by hand', wiedergabe: 'a movie is playing here', zeitfenster: 'outside the time window',
      benutzung: 'the PC is in use', vollbild: 'a game or full screen app is running', platz: 'not enough space in the work folder',
      verwaltung: 'paused in Admin',
    },
    schritt: { laden: 'Downloading …', kodieren: 'Encoding …', hochladen: 'Uploading …' },
    rest: 'about {n} min left', restKurz: 'less than a minute left', restStd: 'about {n} hr left',
    mit: 'With {server}', geraet: 'Graphics: {geraet}', prozessor: 'CPU (no graphics card found)',
    prozessorKurz: 'Using the CPU', zitat: '“{t}”', nichtBenutzt: '{geraet} is not used: {grund}',
    rechnet: 'Encoding: {titel}', bereitHinweis: 'No movies in the queue. To add some: in Bobcine under Admin › Re-encode.',
    zuletzt: 'Last finished: {titel} · {wann}', zuletztFehler: 'Last failed: {titel} · {wann}', heute: '{n} finished today',
    gerade: 'just now', vorMin: '{n} min ago', vorStd: '{n} hr ago', einFilm: 'a movie',
    fehlgrund: {
      treiber_alt: 'graphics driver too old – please update', treiber_alt_v: 'graphics driver too old (needs {v} or newer) – please update',
      kein_treiber: 'graphics driver is missing or cannot be loaded', nicht_faehig: 'the card can’t encode this way',
      besetzt: 'no free encoding session – is another program or Remote Desktop running?', zeit: 'the test got stuck',
      ffmpeg: 'the bundled FFmpeg doesn’t support this method', unbekannt: 'unknown error',
    },
    pausieren: 'Pause', weiter: 'Resume',
    einstellungen: 'Helper Settings',
    zeitfenster: 'Only within a time window', von: 'from', bis: 'to',
    benutzung: 'Pause while I use the PC', vollbild: 'Pause for full screen and games',
    verfahren: 'Graphics', auto: 'Automatic (recommended)', software: 'CPU',
    ordner: 'Work folder', ordnerHinweis: 'The movie stays here while the helper works on it – about twice the space of the largest movie.',
    autostart: 'Start with Windows',
    autostartHinweis: 'Bobcine starts minimized in the taskbar when you sign in, so the helper can work. If you close the window, the helper rests too.',
    trennen: 'Disconnect Helper', trennenFrage: 'Disconnect from the server?', abbrechen: 'Cancel',
    fehler: {
      code_ungueltig: 'The code is wrong or has expired. Get a new one in Admin.',
      plus_noetig: 'Conversion helpers are part of Bobcine Plus. The owner of the server can unlock it.',
      nicht_erreichbar: 'The server doesn’t answer. Is it running, and is this PC on the same network?',
      helfer_fehlt: 'bobcine-helfer.exe is missing. Please reinstall Bobcine.',
      veraltet: 'Helper and server don’t match. Please update Bobcine on both.',
      zeit: 'The helper didn’t answer in time. Please try again.',
      bremse: 'Too many attempts with a wrong code. Wait a few minutes, then try again.',
      eingabe: 'That can’t be saved like this. Please check the input.',
      helfer_fehler: 'Pairing didn’t work: {text}',
      unbekannt: 'That didn’t work. Please try again.',
    },
  },
  fehler: {
    adresse_ungueltig: 'That doesn’t look like an address. Example: 192.168.1.10:8097',
    nicht_erreichbar: 'Nothing answers at this address. Is the server running, and is this computer on the same network?',
    kein_bobcine: 'Something answers there, but it isn’t a Bobcine server.',
    zertifikat: 'This PC doesn’t know your server yet. Connect it once at home and sign in there – after that it works away from home too.',
    link_keiner: 'There’s no Bobcine invitation in this. Copy the whole message and try again.',
    link_unvollstaendig: 'The link isn’t complete. Copy the whole message again, from start to finish.',
    link_nicht_erreichbar: 'The server isn’t responding right now. Is it switched on, and does this PC have internet? On the same network as the server, it sometimes only works with its home address.',
    link_zertifikat: 'Nothing was connected: the server identifies itself differently than the link says. It may have been set up again – ask for a new link.',
    link_anderer_server: 'Nothing was connected: a different server than the one in the link answers at this address. Ask for a new link.',
    unbekannt: 'That didn’t work. Please try again.',
  },
  ladenFehler: {
    nicht_erreichbar: '{name} can’t be reached right now.',
    zertifikat: 'The certificate of {name} isn’t valid.',
    anderer_server: 'A different server than {name} answers at the away-from-home address. Bobcine won’t load it – check your own address in Admin.',
    server_zu_alt: '{name} is too old to switch to the away-from-home address. Update Bobcine on the server.',
    beweis_fehlt: '{name} can’t be reached from here. To use the away-from-home address, sign in to {name} once at home.',
    heim_unbewiesen: 'A device at the home address of {name} can’t prove it’s your server – Bobcine won’t load it, and your sign-in isn’t sent. This also happens if this computer was signed out elsewhere (for example after a PIN change) or {name} was reinstalled or set up differently. If you’re at home on your own Wi-Fi, remove {name} here and add it again.',
  },
};
const fuellen = (s, w) => s.replace(/\{(\w+)\}/g, (_, k) => (w[k] ?? ''));

const $ = id => document.getElementById(id);
const frage = (art, daten) => {
  const d = window.lumenDesktop;
  if (!d) return Promise.reject(Object.assign(new Error('ohne App'), { code: 'unbekannt' }));
  return d._frage(art, daten);
};

// fehlerBei: der Server, zu dem oben gerade «… nicht erreichbar» steht —
// sein Punkt in der Liste ist dann rot statt wie sonst «zuletzt gewählt».
const S = { server: [], aktiv: '', ueberAussen: '', version: '', modus: 'liste', fragtWeg: '', autoUpdate: false, fehlerBei: '' };
const params = new URLSearchParams(location.search);

const ICON_WEG = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>';
const ICON_PFEIL = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="pfeil"><path d="M9 5l7 7-7 7"/></svg>';

function zeichnen() {
  const mitListe = S.server.length > 0;
  if (!mitListe) S.modus = 'form';
  $('untertitel').textContent = mitListe && S.modus === 'liste' ? T.untertitelListe : T.untertitelNeu;
  $('liste-block').hidden = S.modus !== 'liste';
  $('form-block').hidden = S.modus !== 'form';
  $('einl-block').hidden = S.modus !== 'form';
  $('abbrechen').hidden = !mitListe;
  $('fuss').textContent = fuellen(T.fuss, { v: S.version || '' });
  // Selbst gebaute Fassungen (dev) fragen nie nach Updates — dort gibt es
  // die Einstellung nicht.
  $('einstellungen-block').hidden = !S.version || S.version === 'dev';
  $('auto-update').setAttribute('aria-checked', String(!!S.autoUpdate));
  // Der Helfer braucht einen gemerkten Server.
  $('helfer-block').hidden = !(mitListe && S.modus === 'liste');
  helferZeichnen();
  if (S.geladen) dlEinstellungen();

  const liste = $('liste');
  liste.replaceChildren();
  for (const s of S.server) {
    const zeile = document.createElement('div');
    zeile.className = 'zeile';
    zeile.setAttribute('role', 'listitem');
    if (S.fragtWeg === s.id) {
      const text = document.createElement('div');
      text.className = 'zeile-haupt';
      text.style.cursor = 'default';
      text.innerHTML = '<span class="zeile-text"><span class="t-headline"></span><span class="t-caption c-2"></span></span>';
      text.querySelector('.t-headline').textContent = s.name;
      text.querySelector('.t-caption').textContent = dlEntfernenFrage(s.id) || T.entfernenFrage;
      text.querySelector('.t-caption').classList.add('umbruch');
      const frageBox = document.createElement('div');
      frageBox.className = 'frage';
      const nein = knopf(T.abbrechen, 'btn btn-pill btn-pill--fill', () => { S.fragtWeg = ''; zeichnen(); fokus(`[data-weg="${s.id}"]`); });
      const ja = knopf(T.entfernenJa, 'btn btn-pill btn-rot', () => entfernen(s.id));
      frageBox.append(nein, ja);
      zeile.append(text, frageBox);
      liste.append(zeile);
      setTimeout(() => nein.focus(), 0);
      continue;
    }
    const haupt = document.createElement('button');
    haupt.type = 'button';
    haupt.className = 'zeile-haupt';
    haupt.dataset.waehlen = s.id;
    haupt.innerHTML = `<span class="punkt${s.id === S.fehlerBei ? ' punkt--weg' : s.id === S.aktiv ? ' punkt--an' : ''}" aria-hidden="true"></span>
      <span class="zeile-text"><span class="t-headline"></span><span class="t-caption c-2"></span></span>`;
    haupt.querySelector('.t-headline').textContent = s.name;
    const kurz = a => String(a || '').replace(/^https?:\/\//, '');
    if (s.adresseAussen) {
      // Mit einer eigenen Adresse von aussen: beide Wege, und über welchen
      // das Fenster diesen Server zuletzt geladen hat. Nicht „verbunden":
      // Wer diese Seite sieht, ist gerade mit keinem Server verbunden —
      // oft genau, weil der Weg nicht ging.
      const aussen = S.ueberAussen === s.id;
      const zuletzt = s.id === S.aktiv ? ' · ' + T.aktiv : '';
      haupt.querySelector('.t-caption').textContent = fuellen(T.zuHause, { adresse: kurz(s.adresse) }) + (aussen ? '' : zuletzt);
      const zweite = document.createElement('span');
      zweite.className = 't-caption c-2';
      zweite.textContent = fuellen(T.unterwegs, { adresse: kurz(s.adresseAussen) }) + (aussen ? zuletzt : '');
      haupt.querySelector('.zeile-text').append(zweite);
    } else {
      haupt.querySelector('.t-caption').textContent = s.adresse.replace(/^http:\/\//, '') + (s.id === S.aktiv ? ' · ' + T.aktiv : '');
    }
    haupt.insertAdjacentHTML('beforeend', ICON_PFEIL);
    haupt.addEventListener('click', () => waehlen(s.id));
    const weg = knopf('', 'btn weg', () => { S.fragtWeg = s.id; zeichnen(); });
    weg.innerHTML = ICON_WEG;
    weg.dataset.weg = s.id;
    weg.setAttribute('aria-label', fuellen(T.entfernen, { name: s.name }));
    weg.title = weg.getAttribute('aria-label');
    zeile.append(haupt, weg);
    liste.append(zeile);
  }
}

function knopf(text, klasse, aktion) {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = klasse;
  b.textContent = text;
  b.addEventListener('click', aktion);
  return b;
}
const fokus = sel => setTimeout(() => document.querySelector(sel)?.focus(), 0);

function meldung(text, mitErneut) {
  // Ohne Meldung gilt auch der rote Punkt nicht mehr (ein Stand je Seite).
  if (!text && S.fehlerBei) { S.fehlerBei = ''; if (S.geladen) zeichnen(); }
  $('meldung').hidden = !text;
  $('meldung-text').textContent = text || '';
  $('erneut').hidden = !mitErneut;
}

function status(text, art, wo = 'status') {
  const st = $(wo);
  st.className = 'status' + (art ? ' status--' + art : '');
  st.replaceChildren();
  if (!text) return;
  if (art === 'suche') {
    const s = document.createElement('span');
    s.className = 'spin';
    s.setAttribute('aria-hidden', 'true');
    st.append(s);
  }
  st.append(document.createTextNode(text));
}

async function laden() {
  try {
    const d = await frage('liste');
    S.server = d.server || [];
    S.aktiv = d.aktiv || '';
    S.ueberAussen = d.ueberAussen || '';
    S.version = d.version || '';
    S.autoUpdate = !!d.updateAutomatisch;
  } catch { /* ohne Liste bleibt das Formular */ }
  S.geladen = true;
  S.fehlerBei = params.get('fehler') && S.server.some(x => x.id === params.get('id')) ? params.get('id') : '';
  zeichnen();
  // Downloads ohne Server (downloads.js)
  document.dispatchEvent(new Event('bobcine-liste'));
}

async function waehlen(id) {
  meldung('');
  try { await frage('waehlen', { id }); } catch (e) { meldung(T.fehler[e.code] || T.fehler.unbekannt); }
}

async function entfernen(id) {
  S.fragtWeg = '';
  try {
    const d = await frage('entfernen', { id });
    S.server = d.server || [];
    S.aktiv = d.aktiv || '';
  } catch { /* Liste bleibt */ }
  if (params.get('id') === id) meldung('');
  zeichnen();
  document.dispatchEvent(new Event('bobcine-liste'));
  if (S.modus === 'liste') fokus('#neu'); else fokus('#adresse');
}

async function autoUpdateUmschalten() {
  const knopf = $('auto-update');
  const an = !S.autoUpdate;
  knopf.disabled = true;
  try {
    const d = await frage('updateAutomatisch', { an });
    S.autoUpdate = !!d.updateAutomatisch;
    meldung('');
  } catch {
    meldung(T.autoUpdateFehler);
  }
  knopf.disabled = false;
  zeichnen();
}

async function verbinden(ev) {
  ev.preventDefault();
  const feld = $('adresse');
  const adresse = feld.value.trim();
  feld.removeAttribute('aria-invalid');
  if (!adresse) { feld.focus(); return; }
  // Landet die Nachricht hier, ist sie auch recht.
  if (/bobcine:\/\//i.test(adresse)) { feld.value = ''; $('einl-text').value = adresse; $('einl').requestSubmit(); return; }
  $('verbinden').disabled = true;
  status(T.suche, 'suche');
  try {
    const s = await frage('hinzufuegen', { adresse });
    status(fuellen(T.gefunden, { name: s.name }), 'ok');
    // Den Namen einen Moment zeigen, dann die Web-App laden.
    setTimeout(() => waehlen(s.id), 700);
  } catch (e) {
    $('verbinden').disabled = false;
    feld.setAttribute('aria-invalid', 'true');
    status(T.fehler[e.code] || T.fehler.unbekannt, 'fehler');
    feld.focus();
  }
}

/* „Einladung einfügen": erst lesen (die App prüft den Link), dann die
 * Rückfrage, dann verbinden. Die App lädt danach selbst die Web-App. */
const einlSetzen = frageText => {
  $('einl-eingabe').hidden = !!frageText;
  $('einl-frage').hidden = !frageText;
  $('einl-frage').textContent = frageText || '';
  $('einl-ab').hidden = !frageText;
  $('einl-weiter').textContent = frageText ? T.einl.verbinden : T.einl.weiter;
  $('einl-weiter').disabled = false;
};
async function einladung(ev) {
  ev.preventDefault();
  const text = $('einl-text').value;
  const fragt = !$('einl-frage').hidden;
  if (!fragt && !text.trim()) { $('einl-text').focus(); return; }
  $('einl-weiter').disabled = true;
  status(fragt ? T.einl.laeuft : '', 'suche', 'einl-status');
  try {
    if (fragt) { await frage('einladungVerbinden', { text }); return; }
    const l = await frage('einladungLesen', { text });
    const satz = l.angemeldet ? fuellen(T.einl.frageSchon, { name: l.angemeldet }) : l.einladung ? T.einl.frageEinladung : T.einl.frageLink;
    einlSetzen(fuellen(T.einl.frage, { adresse: l.adresse }) + '\n\n' + satz);
    $('einl-frage').focus();
  } catch (e) {
    einlSetzen('');
    status(T.fehler[e.code] || T.fehler.unbekannt, 'fehler', 'einl-status');
    $('einl-text').focus();
  }
}

function start() {
  $('einl-titel').textContent = T.einl.titel;
  $('einl-hinweis').textContent = T.einl.hinweis;
  $('einl-ab').textContent = T.einl.abbrechen;
  einlSetzen('');
  $('einl').addEventListener('submit', einladung);
  $('einl-ab').addEventListener('click', () => { einlSetzen(''); status('', '', 'einl-status'); $('einl-text').focus(); });
  $('liste-titel').textContent = T.listeTitel;
  $('neu').textContent = T.neu;
  $('form-titel').textContent = T.formTitel;
  $('adresse-label').textContent = T.adresse;
  $('hinweis').textContent = T.hinweis;
  $('verbinden').textContent = T.verbinden;
  $('abbrechen').textContent = T.abbrechen;
  $('erneut').textContent = T.erneut;
  $('einstellungen-titel').textContent = T.einstellungen;
  $('auto-update-label').textContent = T.autoUpdate;
  $('auto-update-hinweis').textContent = T.autoUpdateHinweis;
  $('auto-update').addEventListener('click', autoUpdateUmschalten);
  $('helfer-titel').textContent = T.helfer.titel;
  $('helfer-an-label').textContent = T.helfer.an;
  $('helfer-hinweis').textContent = T.helfer.hinweis;
  $('helfer-an').addEventListener('click', helferUmschalten);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) helferLaden(); });

  $('neu').addEventListener('click', () => { S.modus = 'form'; meldung(''); status(''); zeichnen(); fokus('#adresse'); });
  $('abbrechen').addEventListener('click', () => { S.modus = 'liste'; status(''); zeichnen(); fokus('#neu'); });
  $('form').addEventListener('submit', verbinden);
  $('erneut').addEventListener('click', () => { const id = params.get('id'); if (id) waehlen(id); });

  laden().then(() => {
    helferLaden();
    // Systemmenü „Umwandlungs-Helfer …": gleich dorthin.
    if (params.get('helfer') === '1' && !$('helfer-block').hidden) {
      $('helfer-block').scrollIntoView({ block: 'start' });
      $('helfer-an').focus({ preventScroll: true });
    }
    // „Ordner ändern" in den Downloads der Web-App: gleich dorthin.
    if (params.get('downloads') === '1') setTimeout(() => { $('dl-einst-block').scrollIntoView({ block: 'center' }); $('dl-ordner')?.focus({ preventScroll: true }); }, 300);
    // Kam die Seite, weil ein Server nicht lud? Dann sagen, welcher.
    const art = params.get('fehler'), id = params.get('id');
    const s = S.server.find(x => x.id === id);
    if (art && s) {
      const satz = T.ladenFehler[art] || T.ladenFehler.nicht_erreichbar;
      meldung(fuellen(satz, { name: s.name }), true);
      fokus('#erneut');
      if (!T.ladenFehler[art] || art === 'nicht_erreichbar') vonSelbst(s.id);
    } else if (S.modus === 'form') {
      fokus('#adresse');
    }
  });
}


/* Nicht erreichbar: von selbst wieder nachsehen, mit wachsendem Abstand —
 * im Hintergrund, die Seite bleibt dabei stehen. Erst wenn der Server
 * antwortet, lädt seine Web-App. Wer hier schon etwas anderes tut (ein
 * Download läuft, eine Adresse wird eingetippt), wird nicht unterbrochen. */
function vonSelbst(id) {
  const PAUSEN = [2, 5, 15, 30];
  let n = 0, beruehrt = false;
  for (const e of ['pointerdown', 'keydown', 'click']) addEventListener(e, () => { beruehrt = true; }, { once: true, capture: true });
  const weiter = () => setTimeout(versuch, PAUSEN[Math.min(n++, PAUSEN.length - 1)] * 1000);
  const versuch = async () => {
    if (beruehrt) return;
    if (document.hidden) return document.addEventListener('visibilitychange', versuch, { once: true });
    try {
      await frage('erreichbar', { id });
      if (!beruehrt) waehlen(id);
    } catch { weiter(); }
  };
  weiter();
}

// ---------------------------------------------------------- Umwandlungs-Helfer
//
// Dieser PC rechnet für einen Bobcine-Server alte Filme neu (helfer.go).
// Der Stand kommt aus der App (sie liest <konfig>.stand.json); die Seite
// fragt alle zwei Sekunden nach, solange sie sichtbar ist und der Helfer
// an oder gekoppelt ist. Formularteile werden nur neu gebaut, wenn sich
// ihr Aufbau ändert — nie unter den Fingern.

const H = { d: null, uhr: 0, aufbau: '', fragtTrennen: false, koppelnLaeuft: false, meldung: '', meldungArt: '' };

function el(tag, klasse, text) {
  const e = document.createElement(tag);
  if (klasse) e.className = klasse;
  if (text != null) e.textContent = text;
  return e;
}

async function helferLaden() {
  clearTimeout(H.uhr);
  try { H.d = await frage('helferStand'); } catch { H.d = null; }
  helferZeichnen();
  if (H.d && (H.d.an || H.d.gekoppelt) && !document.hidden && !$('helfer-block').hidden) {
    H.uhr = setTimeout(helferLaden, 2000);
  }
}

async function helferSetzen(aend) {
  try {
    H.d = await frage('helferSetzen', aend);
    H.meldung = '';
  } catch (e) {
    H.meldung = T.helfer.fehler[e.code] || T.helfer.fehler.unbekannt;
    H.meldungArt = 'fehler';
  }
  H.aufbau = '';
  helferZeichnen();
  helferLaden();
}

function helferUmschalten() {
  if (!H.d) return;
  helferSetzen({ an: !H.d.an });
}

const restText = sek => !sek ? '' : sek < 90 ? T.helfer.restKurz
  : sek < 5400 ? fuellen(T.helfer.rest, { n: Math.round(sek / 60) }) : fuellen(T.helfer.restStd, { n: (sek / 3600).toFixed(1) });

function serverName(adresse) {
  const s = S.server.find(x => x.adresse === adresse);
  return s ? s.name : String(adresse || '').replace(/^https?:\/\//, '');
}

// Was der Helfer gerade tut, in einem Satz.
function zustandText(d) {
  const st = d.stand && !d.standAlt ? d.stand : null;
  if (!d.an) return T.helfer.zustand.aus;
  if (d.stand && d.stand.zustand === 'entkoppelt' && !d.laeuft) return T.helfer.zustand.entkoppelt;
  if (d.pausiert) return fuellen(T.helfer.zustand.pausiert, { grund: T.helfer.grund[d.grund] || d.grund || T.helfer.grund.hand });
  if (!d.laeuft || !st) return d.abstuerze ? T.helfer.zustand.neustart : T.helfer.zustand.startet;
  if (st.zustand === 'arbeitet' && st.auftrag) return fuellen(T.helfer.rechnet, { titel: st.auftrag.titel ? fuellen(T.helfer.zitat, { t: st.auftrag.titel }) : T.helfer.einFilm });
  return T.helfer.zustand[st.zustand] || st.zustand;
}

// „vor 5 Min." für den zuletzt fertigen Film.
function vorText(sek) {
  const vor = Math.max(0, Date.now() / 1000 - (sek || 0));
  if (vor < 90) return T.helfer.gerade;
  if (vor < 5400) return fuellen(T.helfer.vorMin, { n: Math.round(vor / 60) });
  return fuellen(T.helfer.vorStd, { n: Math.round(vor / 3600) });
}

function helferZeichnen() {
  const d = H.d;
  const block = $('helfer-block');
  if (block.hidden) return;
  const schalter = $('helfer-an');
  schalter.setAttribute('aria-checked', String(!!(d && d.an)));
  schalter.disabled = !d || !d.vorhanden;
  const zustand = $('helfer-zustand'), form = $('helfer-form'), einst = $('helfer-einst');
  if (!d) { zustand.replaceChildren(); form.replaceChildren(); einst.replaceChildren(); return; }
  if (!d.vorhanden) {
    zustand.replaceChildren(el('p', 'hint helfer-meldung', T.helfer.fehlt));
    form.replaceChildren(); einst.replaceChildren();
    return;
  }
  const entkoppelt = d.stand && d.stand.zustand === 'entkoppelt' && !d.laeuft;
  const koppelnZeigen = d.an && (!d.gekoppelt || entkoppelt);
  helferZustandZeichnen(d, zustand);
  // Aufbau der Formulare: nur neu, wenn er sich ändert und niemand darin tippt.
  const kodierer = (d.stand && d.stand.kodierer || []).map(k => k.verfahren + ':' + (k.geraet || '')).join(',');
  const fehlv = (d.stand && d.stand.fehlversuche || []).map(f => f.verfahren + ':' + f.grund).join(',');
  const aufbau = JSON.stringify([koppelnZeigen, d.gekoppelt, S.server.map(s => s.id), kodierer, fehlv, H.fragtTrennen, H.koppelnLaeuft]);
  const tippt = block.contains(document.activeElement) && /^(INPUT|SELECT)$/.test(document.activeElement.tagName);
  if (aufbau !== H.aufbau && !tippt) {
    H.aufbau = aufbau;
    if (koppelnZeigen) koppelnFormular(d, form); else form.replaceChildren();
    if (d.gekoppelt) helferEinstellungen(d, einst); else einst.replaceChildren();
  }
}

function helferZustandZeichnen(d, ziel) {
  ziel.replaceChildren();
  if (H.meldung) {
    const m = el('p', 'helfer-meldung helfer-meldung--' + (H.meldungArt || 'fehler'), H.meldung);
    m.setAttribute('role', H.meldungArt === 'ok' ? 'status' : 'alert');
    ziel.append(m);
  }
  if (!d.gekoppelt) return;
  const gruppe = el('div', 'gruppe helfer-gruppe');
  const kopf = el('div', 'zeile');
  const st = d.stand && !d.standAlt ? d.stand : null;
  const arbeitet = d.an && !d.pausiert && st && st.zustand === 'arbeitet';
  const punkt = el('span', 'hpunkt ' + (!d.an || !d.laeuft ? '' : d.pausiert || (st && st.zustand !== 'bereit' && st.zustand !== 'arbeitet') ? 'hpunkt--pause'
    : arbeitet ? 'hpunkt--an hpunkt--laeuft' : 'hpunkt--an'));
  punkt.setAttribute('aria-hidden', 'true');
  const text = el('span', 'zeile-text');
  const titel = el('span', 't-headline', zustandText(d));
  text.append(titel);
  const unter = [fuellen(T.helfer.mit, { server: serverName(d.server) })];
  if (st) {
    const k = (st.kodierer || []).find(x => x.verfahren === st.gewaehlt) || (st.kodierer || [])[0];
    const fehl = st.fehlversuche || [];
    unter.push(k && k.verfahren !== 'software' ? fuellen(T.helfer.geraet, { geraet: [k.geraet, k.verfahren.toUpperCase()].filter(Boolean).join(' · ') })
      : fehl.length ? T.helfer.prozessorKurz : T.helfer.prozessor);
  }
  for (const u of unter) text.append(el('span', 't-caption c-2', u));
  // Karten, die da sind, aber nicht kodieren: mit Grund, damit man weiss,
  // warum der Prozessor rechnet (z. B. Treiber zu alt).
  for (const f of (st && st.fehlversuche) || []) {
    const g = f.grund === 'treiber_alt' && f.treiber ? fuellen(T.helfer.fehlgrund.treiber_alt_v, { v: f.treiber })
      : T.helfer.fehlgrund[f.grund] || T.helfer.fehlgrund.unbekannt;
    const z = el('span', 't-caption helfer-fehlertext', fuellen(T.helfer.nichtBenutzt, { geraet: f.geraet || String(f.verfahren || '').toUpperCase(), grund: g }));
    if (f.text) z.title = f.text;
    text.append(z);
  }
  kopf.append(punkt, text);
  if (d.an) {
    const k = knopf(d.handPause ? T.helfer.weiter : T.helfer.pausieren, 'btn btn-pill btn-pill--fill', () => helferSetzen({ pausiert: !d.handPause }));
    kopf.append(k);
  }
  gruppe.append(kopf);
  if (arbeitet && st.auftrag) {
    const a = st.auftrag;
    const p = Math.round((a.anteil || 0) * 100);
    const zeile = el('div', 'zeile helfer-auftrag');
    const box = el('div', 'zeile-text');
    const balken = el('div', 'fortschritt');
    balken.setAttribute('role', 'progressbar');
    balken.setAttribute('aria-valuemin', '0'); balken.setAttribute('aria-valuemax', '100'); balken.setAttribute('aria-valuenow', String(p));
    const fuellung = el('span'); fuellung.style.width = p + '%';
    balken.append(fuellung);
    box.append(balken, el('span', 't-caption c-2', [`${T.helfer.schritt[a.schritt] || a.schritt} ${p} %`, restText(a.restSek),
      a.verfahren ? a.verfahren.toUpperCase() : ''].filter(Boolean).join(' · ')));
    zeile.append(box);
    gruppe.append(zeile);
  }
  // Nichts zu tun: sagen, dass das an der leeren Warteschlange liegt (und
  // wo man Filme einreiht) — sonst sieht „Bereit" aus wie „geht nicht".
  if (d.an && !d.pausiert && st && st.zustand === 'bereit') {
    const z = el('div', 'zeile');
    z.append(el('span', 't-caption c-2', T.helfer.bereitHinweis));
    gruppe.append(z);
  }
  // Was zuletzt fertig wurde: Beweis, dass er etwas tut.
  if (st && st.zuletzt) {
    const zl = st.zuletzt;
    const z = el('div', 'zeile');
    const box = el('div', 'zeile-text');
    box.append(el('span', 't-caption ' + (zl.ok ? 'c-2' : 'helfer-fehlertext'),
      fuellen(zl.ok ? T.helfer.zuletzt : T.helfer.zuletztFehler, { titel: zl.titel ? fuellen(T.helfer.zitat, { t: zl.titel }) : T.helfer.einFilm, wann: vorText(zl.zeit) })));
    // heuteTag ist das Datum des Helfers in Ortszeit (JJJJ-MM-TT).
    if (st.fertigHeute && st.heuteTag === new Date().toLocaleDateString('sv-SE')) {
      box.append(el('span', 't-caption c-2', fuellen(T.helfer.heute, { n: st.fertigHeute })));
    }
    z.append(box);
    gruppe.append(z);
  }
  if (st && st.fehler) {
    const z = el('div', 'zeile');
    z.append(el('span', 't-caption helfer-fehlertext', st.fehler));
    gruppe.append(z);
  }
  ziel.append(gruppe);
}

function feld(label, eingabe, hinweis) {
  const f = el('div', 'field');
  const l = el('label', '', label);
  eingabe.id = eingabe.id || 'h-' + Math.random().toString(36).slice(2, 8);
  l.htmlFor = eingabe.id;
  f.append(l, eingabe);
  if (hinweis) f.append(el('p', 'hint', hinweis));
  return f;
}

function koppelnFormular(d, ziel) {
  const form = el('form', 'panel helfer-panel');
  form.noValidate = true;
  form.append(el('h3', 't-title3', T.helfer.koppelnTitel));
  const wahl = el('select', 'wahl');
  for (const s of S.server) {
    const o = el('option', '', s.name);
    o.value = s.id;
    if (s.id === S.aktiv) o.selected = true;
    wahl.append(o);
  }
  const code = el('input', 'mono');
  code.placeholder = 'K7PM-3QXD';
  code.autocomplete = 'off'; code.spellcheck = false; code.maxLength = 12;
  code.setAttribute('autocapitalize', 'characters');
  const name = el('input');
  name.value = d.name || d.rechner || '';
  name.maxLength = 60;
  const status = el('div', 'status');
  status.setAttribute('aria-live', 'polite');
  const los = el('button', 'btn btn-primary', H.koppelnLaeuft ? T.helfer.koppelt : T.helfer.koppeln);
  los.type = 'submit';
  los.disabled = H.koppelnLaeuft;
  const knoepfe = el('div', 'knoepfe');
  knoepfe.append(los);
  form.append(feld(T.helfer.server, wahl), feld(T.helfer.code, code, T.helfer.codeHinweis), feld(T.helfer.name, name), status, knoepfe);
  form.addEventListener('submit', async ev => {
    ev.preventDefault();
    if (!code.value.trim()) { code.focus(); return; }
    H.koppelnLaeuft = true;
    los.disabled = true; los.textContent = T.helfer.koppelt;
    status.className = 'status';
    status.replaceChildren(el('span', 'spin'), document.createTextNode(T.helfer.koppelt));
    let r = null;
    try { r = await frage('helferKoppeln', { serverId: wahl.value, code: code.value, name: name.value }); }
    catch (e) { r = { fehler: e.code || 'unbekannt' }; }
    H.koppelnLaeuft = false;
    if (r && !r.fehler) {
      H.d = r.helfer || H.d;
      H.meldung = T.helfer.gekoppelt; H.meldungArt = 'ok';
      H.aufbau = '';
      helferZeichnen();
      helferLaden();
      return;
    }
    los.disabled = false; los.textContent = T.helfer.koppeln;
    status.className = 'status status--fehler';
    status.textContent = fuellen(T.helfer.fehler[r.fehler] || T.helfer.fehler.unbekannt, { text: r.text || '' });
    code.setAttribute('aria-invalid', String(r.fehler === 'code_ungueltig'));
    code.focus();
  });
  ziel.replaceChildren(form);
}

function schalterZeile(text, an, aendern, hinweis) {
  const z = el('div', 'zeile');
  const t = el('span', 'zeile-text');
  const label = el('span', 't-headline', text);
  label.id = 'h-' + Math.random().toString(36).slice(2, 8);
  t.append(label);
  if (hinweis) t.append(el('span', 't-caption c-2 umbruch', hinweis));
  const s = el('button', 'schalter');
  s.type = 'button';
  s.setAttribute('role', 'switch');
  s.setAttribute('aria-checked', String(!!an));
  s.setAttribute('aria-labelledby', label.id);
  s.append(el('i'));
  s.addEventListener('click', () => { const neu = s.getAttribute('aria-checked') !== 'true'; s.setAttribute('aria-checked', String(neu)); aendern(neu); });
  z.append(t, s);
  return z;
}

function helferEinstellungen(d, ziel) {
  ziel.replaceChildren();
  ziel.append(el('h3', 't-overline c-3 helfer-unter', T.helfer.einstellungen));
  const g = el('div', 'gruppe');
  // Zeitfenster: Schalter, darunter von/bis.
  const zf = d.zeitfenster || { an: false, von: '22:00', bis: '07:00' };
  const zeiten = el('div', 'zeile helfer-zeiten');
  zeiten.hidden = !zf.an;
  const von = el('input', 'zeit'); von.type = 'time'; von.value = zf.von || '22:00';
  const bis = el('input', 'zeit'); bis.type = 'time'; bis.value = zf.bis || '07:00';
  const vonL = el('label', 't-caption c-2', T.helfer.von); vonL.htmlFor = von.id = 'h-von';
  const bisL = el('label', 't-caption c-2', T.helfer.bis); bisL.htmlFor = bis.id = 'h-bis';
  zeiten.append(vonL, von, bisL, bis);
  const zeitSpeichern = an => helferSetzen({ zeitfenster: { an, von: von.value || '22:00', bis: bis.value || '07:00' } });
  g.append(schalterZeile(T.helfer.zeitfenster, zf.an, an => { zeiten.hidden = !an; zeitSpeichern(an); }));
  von.addEventListener('change', () => zeitSpeichern(true));
  bis.addEventListener('change', () => zeitSpeichern(true));
  g.append(zeiten);
  g.append(schalterZeile(T.helfer.benutzung, d.pauseBeiBenutzung, an => helferSetzen({ pauseBeiBenutzung: an })));
  g.append(schalterZeile(T.helfer.vollbild, d.pauseBeiVollbild, an => helferSetzen({ pauseBeiVollbild: an })));
  // Grafikkarte: automatisch oder eines der erkannten Verfahren.
  const vz = el('div', 'zeile');
  const vl = el('label', 't-headline zeile-text', T.helfer.verfahren);
  const wahl = el('select', 'wahl wahl--schmal');
  wahl.id = vl.htmlFor = 'h-verfahren';
  const optionen = [['auto', T.helfer.auto]];
  for (const k of (d.stand && d.stand.kodierer) || []) {
    optionen.push([k.verfahren, k.verfahren === 'software' ? T.helfer.software : [k.geraet, k.verfahren.toUpperCase()].filter(Boolean).join(' · ')]);
  }
  if (!optionen.some(([v]) => v === d.verfahren)) optionen.push([d.verfahren, d.verfahren === 'software' ? T.helfer.software : String(d.verfahren || '').toUpperCase()]);
  for (const [v, n] of optionen) { const o = el('option', '', n); o.value = v; o.selected = v === (d.verfahren || 'auto'); wahl.append(o); }
  wahl.addEventListener('change', () => helferSetzen({ verfahren: wahl.value }));
  vz.append(vl, wahl);
  g.append(vz);
  // Arbeitsordner: speichern beim Verlassen des Feldes oder mit Enter.
  const oz = el('div', 'zeile zeile--feld');
  const ordner = el('input', 'mono feld-ordner');
  ordner.value = d.arbeitsordner || '';
  ordner.spellcheck = false;
  const ol = el('label', 't-caption c-2', T.helfer.ordner); ol.htmlFor = ordner.id = 'h-ordner';
  const ot = el('div', 'zeile-text');
  ot.append(ol, ordner, el('span', 't-caption c-2 umbruch', T.helfer.ordnerHinweis));
  oz.append(ot);
  const ordnerSpeichern = () => { if (ordner.value.trim() !== (d.arbeitsordner || '')) helferSetzen({ arbeitsordner: ordner.value }); };
  ordner.addEventListener('change', ordnerSpeichern);
  ordner.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); ordner.blur(); } });
  g.append(oz);
  g.append(schalterZeile(T.helfer.autostart, d.autostart, an => helferSetzen({ autostart: an }), T.helfer.autostartHinweis));
  ziel.append(g);
  // Trennen, mit Rückfrage an Ort und Stelle (wie beim Entfernen eines Servers).
  const fuss = el('div', 'knoepfe helfer-fuss');
  if (H.fragtTrennen) {
    fuss.append(el('span', 't-body', T.helfer.trennenFrage));
    const nein = knopf(T.helfer.abbrechen, 'btn btn-pill btn-pill--fill', () => { H.fragtTrennen = false; H.aufbau = ''; helferZeichnen(); });
    const ja = knopf(T.helfer.trennen, 'btn btn-pill btn-rot', async () => {
      H.fragtTrennen = false;
      try { H.d = await frage('helferAbmelden'); } catch { /* Stand kommt mit dem nächsten Laden */ }
      H.aufbau = ''; H.meldung = '';
      helferZeichnen();
      helferLaden();
    });
    fuss.append(nein, ja);
    setTimeout(() => nein.focus(), 0);
  } else {
    fuss.append(knopf(T.helfer.trennen, 'btn btn-pill btn-rot', () => { H.fragtTrennen = true; H.aufbau = ''; helferZeichnen(); }));
  }
  ziel.append(fuss);
}

// Erst wenn auch downloads.js geladen ist (beide „defer"): zeichnen() braucht
// ihre Funktionen, und eine schnelle Antwort der App käme sonst zu früh.
document.addEventListener('DOMContentLoaded', start);
