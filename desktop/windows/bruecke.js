// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Die Brücke zwischen Seite und App. WebView2 legt dieses Skript in jede
// Seite, bevor deren eigene Skripte laufen — in die eingebaute Seite und
// in die Web-App des gewählten Servers. Fremde Seiten kommen gar nicht
// ins Fenster (App.Wohin), also auch nicht an die Brücke.
//
// Die Web-App erkennt die Hülle an window.lumenDesktop (und am Zusatz
// „BobcineDesktop/<Fassung>" im User-Agent) und zeigt dann „Server
// wechseln". Mehr braucht sie nicht zu wissen. Der Name lumenDesktop
// bleibt aus der Zeit, als Bobcine Lumen hiess: Server mit einer
// Lumen-Fassung suchen genau ihn.

(() => {
  'use strict';
  const wv = window.chrome && window.chrome.webview;
  if (!wv || window.lumenDesktop || window.top !== window) return;

  let nr = 0;
  const offen = new Map();
  // Antworten kommen über ExecuteScript, nicht über postMessage: WebView2
  // schickt jede Nachricht als Echo zurück, das wäre nicht zu unterscheiden.
  Object.defineProperty(window, '__lumenAntwort', {
    value: a => {
      const p = offen.get(a && a.id);
      if (!p) return;
      offen.delete(a.id);
      if (a.ok) p.ja(a.daten);
      else p.nein(Object.assign(new Error(a.fehler || 'unbekannt'), { code: a.fehler || 'unbekannt' }));
    },
  });
  const frage = (art, daten) => new Promise((ja, nein) => {
    const id = ++nr;
    offen.set(id, { ja, nein });
    wv.postMessage(JSON.stringify({ id, art, daten: daten || {} }));
  });

  // ---------------------------------------------------------- Update-Hinweis
  //
  // Eine kleine Pille unten rechts, nur wenn es eine neuere Fassung gibt.
  // Im Schatten-DOM, damit sich Seite und Pille nicht in die Quere kommen.
  const DE = (navigator.language || 'de').toLowerCase().startsWith('de');
  const T = DE ? {
    da: 'Bobcine {v} ist da.', laden: 'Herunterladen', laedt: 'Bobcine {v} wird geladen …',
    bereit: 'Bobcine {v} ist bereit.', installieren: 'Installieren', fehler: 'Das Laden hat nicht geklappt.',
    erneut: 'Erneut', seite: 'Auf GitHub', spaeter: 'Später',
    beimBeenden: 'Bobcine {v} wird beim Beenden installiert.', jetzt: 'Jetzt installieren',
  } : {
    da: 'Bobcine {v} is available.', laden: 'Download', laedt: 'Downloading Bobcine {v} …',
    bereit: 'Bobcine {v} is ready.', installieren: 'Install', fehler: 'The download didn’t work.',
    erneut: 'Retry', seite: 'On GitHub', spaeter: 'Later',
    beimBeenden: 'Bobcine {v} will be installed when you quit.', jetzt: 'Install Now',
  };
  let pille = null;
  let stand = null;

  function zeigeUpdate(s) {
    stand = s;
    if (!document.documentElement) return;
    // Automatisch (Einstellung auf der Seite der App): Laden geschieht
    // still im Hintergrund — die Pille kommt erst, wenn das Update bereit
    // ist oder etwas schiefging.
    const still = s && s.automatisch && (s.phase === 'angeboten' || s.phase === 'laedt');
    if (!s || !s.verfuegbar || still) { if (pille) { pille.remove(); pille = null; } return; }
    if (!pille) {
      pille = document.createElement('bobcine-desktop-update');
      const wurzel = pille.attachShadow({ mode: 'closed' });
      pille._wurzel = wurzel;
      document.documentElement.appendChild(pille);
    }
    const w = pille._wurzel;
    const v = String(s.version || '');
    const bereitText = s.automatisch ? T.beimBeenden : T.bereit;
    const satz = (s.phase === 'laedt' ? T.laedt : s.phase === 'bereit' ? bereitText : s.phase === 'fehler' ? T.fehler : T.da).replace('{v}', v);
    w.innerHTML = `<style>
      :host { all:initial; position:fixed; right:20px; bottom:20px; z-index:2147483647; }
      .p { display:flex; align-items:center; gap:10px; padding:8px 8px 8px 16px; border-radius:999px;
           font:500 13px/1.2 -apple-system,"Segoe UI Variable Text","Segoe UI",system-ui,sans-serif; letter-spacing:-.01em;
           color:rgba(255,255,255,.94); background:rgba(30,30,34,.82);
           -webkit-backdrop-filter:blur(30px) saturate(160%); backdrop-filter:blur(30px) saturate(160%);
           box-shadow:inset 0 1px 0 rgba(255,255,255,.12), inset 0 0 0 .5px rgba(255,255,255,.08), 0 10px 30px rgba(0,0,0,.4) }
      button { all:unset; cursor:pointer; height:28px; padding:0 12px; border-radius:999px; font-weight:600; font-size:12px;
               background:rgba(255,255,255,.12); color:inherit; display:inline-flex; align-items:center }
      button.haupt { background:#fff; color:#000 }
      button:focus-visible { outline:2px solid #fff; outline-offset:2px }
      button.zu { width:28px; padding:0; justify-content:center; background:transparent; color:rgba(235,235,245,.6) }
      button.zu:hover { background:rgba(255,255,255,.1) }
      .spin { width:12px; height:12px; border-radius:50%; border:2px solid rgba(255,255,255,.15); border-top-color:rgba(255,255,255,.7);
              animation:d .8s linear infinite }
      @keyframes d { to { transform:rotate(360deg) } }
    </style>
    <div class="p" role="status"><span></span></div>`;
    const box = w.querySelector('.p');
    box.firstElementChild.textContent = satz;
    const knopf = (text, klasse, art) => {
      const b = document.createElement('button');
      b.textContent = text;
      if (klasse) b.className = klasse;
      b.addEventListener('click', art);
      box.appendChild(b);
      return b;
    };
    if (s.phase === 'laedt') {
      const sp = document.createElement('span'); sp.className = 'spin'; box.appendChild(sp);
      return;
    }
    if (s.phase === 'bereit') knopf(s.automatisch ? T.jetzt : T.installieren, 'haupt', () => frage('updateStarten'));
    else if (s.phase === 'fehler') {
      knopf(T.erneut, 'haupt', () => frage('updateLaden'));
      if (s.seite) knopf(T.seite, '', () => frage('extern', { adresse: s.seite }));
    } else knopf(T.laden, 'haupt', () => frage('updateLaden'));
    const zu = knopf('', 'zu', () => { frage('updateSpaeter'); zeigeUpdate(null); });
    zu.setAttribute('aria-label', T.spaeter);
    zu.title = T.spaeter;
    zu.innerHTML = '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>';
  }

  // ---------------------------------------------------------- Eigener Player
  //
  // Liegt libmpv bei, spielt die App Filme selbst (player_windows.go): Die
  // Web-App übergibt mit abspielen(), was sie sonst in ihr <video> legte,
  // und zeichnet darüber weiter ihre Bedienelemente. Was mpv meldet
  // (Zeit, Pause, Ende …), kommt über _player an die Hörer zurück
  // (server/cmd/bobcine/web/desktopplayer.js).
  const PLAYER = '__BOBCINE_PLAYER__';
  const hoerer = new Set();
  const player = PLAYER ? Object.freeze({
    art: PLAYER,
    // Was mpv dem Server als abspielbar meldet (für /plan und den Strom).
    faehigkeiten: '__BOBCINE_FAEHIGKEITEN__',
    abspielen: auftrag => frage('playerAbspielen', auftrag),
    befehl: (art, wert, mehr) => frage('playerBefehl', Object.assign({ art, wert }, mehr || {})),
    beiEreignis: fn => { hoerer.add(fn); return () => hoerer.delete(fn); },
  }) : null;

  // ---------------------------------------------------------- Downloads
  //
  // Die App lädt Titel auf diesen Computer (downloads.go). Jede Nachricht
  // trägt das Token aus dem Speicher dieser Seite: Daran erkennt die App,
  // welches Profil gerade fragt — die Seite kann sich für kein anderes
  // ausgeben. _downloads meldet nur, dass sich etwas geändert hat.
  const dlHoerer = new Set();
  const dl = (art, daten) => {
    let token = '';
    try { token = localStorage.getItem('lumen.token') || ''; } catch { /* ohne Speicher keine Anmeldung */ }
    return frage(art, Object.assign({}, daten || {}, { token }));
  };
  const downloads = Object.freeze({
    liste: () => dl('dlListe'),
    laden: b => dl('dlLaden', b),
    anhalten: ids => dl('dlAnhalten', { ids }),
    weiter: ids => dl('dlWeiter', { ids }),
    loeschen: ids => dl('dlLoeschen', { ids }),
    // Nach „Konto löschen": auch die Dateien dieses Profils.
    kontoWeg: () => dl('dlKontoWeg'),
    // Zur eingebauten Seite: Zielordner wählen, ohne Server schauen.
    seite: () => dl('dlOrdner'),
    beiAenderung: fn => { dlHoerer.add(fn); return () => dlHoerer.delete(fn); },
  });

  Object.defineProperty(window, 'lumenDesktop', {
    value: Object.freeze({
      version: '__BOBCINE_VERSION__',
      plattform: 'windows',
      // Was die Hülle kann: player 'mpv' — Filme spielt die App selbst.
      // downloads: Titel auf diesen Computer laden.
      faehigkeiten: Object.freeze({ player: PLAYER || null, downloads: true }),
      player,
      abspielen: player ? player.abspielen : undefined,
      _player: e => { for (const fn of hoerer) { try { fn(e); } catch { /* ein Hörer bricht die anderen nicht */ } } },
      // Zeigt die Serverauswahl der App (wie Strg+Umschalt+S).
      serverWechseln: () => frage('serverWechseln'),
      // Tonausgabe (server/cmd/bobcine/web/tonausgabe.js): Die App erlaubt
      // dem Server still, die Lautsprecher zu sehen und zu wählen — nur
      // seinem eigenen Ursprung, und nur, solange ein Gerät gewählt ist.
      tonausgabe: Object.freeze({
        freigeben: () => frage('tonausgabe', { an: true }),
        zuruecknehmen: () => frage('tonausgabe', { an: false }),
      }),
      // Für die eingebaute Seite; die App prüft selbst, wer fragt.
      _frage: frage,
      downloads,
      _downloads: () => { for (const fn of dlHoerer) { try { fn(); } catch { /* ein Hörer bricht die anderen nicht */ } } },
      _update: zeigeUpdate,
    }),
  });

  // Bobcine nimmt nie etwas auf. Die Erlaubnis, mit der die Tonausgabe die
  // Geräte sieht, soll kein Mikrofon öffnen können — die App lehnt solche
  // Anfragen ausserdem selbst ab (berechtigungGefragt in ton_windows.go).
  const md = navigator.mediaDevices;
  if (md && typeof md.getUserMedia === 'function') {
    try {
      Object.defineProperty(md, 'getUserMedia', {
        value: () => Promise.reject(new DOMException('Bobcine does not record.', 'NotAllowedError')),
      });
    } catch { /* bleibt die Ablehnung in der App */ }
  }

  // ---------------------------------------------------------- Beweis für unterwegs
  //
  // Unter der Adresse von aussen prüft die App, dass dort wirklich dieser
  // Server antwortet: Er muss beweisen, dass er das Token dieses Geräts
  // kennt (aussenweg.go). Den Schlüssel dafür rechnet die App aus dem Token
  // der Web-App (api.js, „lumen.token") und merkt sich nur ihn. Gemeldet
  // wird beim Laden und wenn es sich ändert (Anmelden, Abmelden, anderes
  // Profil) — nur auf der Seite eines Servers; welche das ist, prüft die App.
  let gemeldet;
  const tokenMelden = () => {
    if (location.protocol !== 'http:' && location.protocol !== 'https:') return;
    let t = '';
    try { t = localStorage.getItem('lumen.token') || ''; } catch { return; }
    if (t === gemeldet) return;
    gemeldet = t;
    frage('beweisSchluessel', { token: t }).catch(() => {});
  };
  tokenMelden();
  // Nur lesen, was im Speicher dieser Seite liegt — kein Netz.
  setInterval(tokenMelden, 5000);
  addEventListener('pagehide', tokenMelden);

  const nachLaden = () => frage('updateStand').then(s => { if (s && s.verfuegbar) zeigeUpdate(s); }).catch(() => {});
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', nachLaden, { once: true });
  else nachLaden();
  // Eine Seite, die ihr <html> neu aufbaut, verliert die Pille — wieder anhängen.
  document.addEventListener('DOMContentLoaded', () => { if (stand && stand.verfuegbar && pille && !pille.isConnected) document.documentElement.appendChild(pille); });
})();
