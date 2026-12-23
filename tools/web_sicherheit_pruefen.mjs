// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Prüft die Web-App (server/cmd/bobcine/web) und die Seiten der
// Windows-App (desktop/windows) auf das, was ein eingeschleuster Titel,
// Dateiname oder Profilname ausnutzen könnte — ohne Browser:
//
//     node tools/web_sicherheit_pruefen.mjs
//
// 1. Die Escape-Helfer (esc in app.js und schutz.js, escH in fenster.js)
//    sind gleich und machen aus jedem der fünf HTML-Zeichen eine Entität;
//    Steuerzeichen für die Schreibrichtung fallen weg.
// 2. nurHttp lässt nur http- und https-Adressen durch.
// 3. Im Quelltext: kein eval, kein new Function, keine Inline-Handler
//    (onclick=…) und kein javascript: in Markup — die Seite läuft unter
//    einer strengen Content-Security-Policy (script-src 'self'), die das
//    ohnehin sperrte —, kein document.write, kein target="_blank" ohne
//    rel="noopener", und jede Adresse in href="${…}" / src="${…}" geht
//    durch esc/escH (oder ist eine eigene Ansicht der App).

import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join, basename } from 'node:path';

const wurzel = fileURLToPath(new URL('..', import.meta.url));
const web = join(wurzel, 'server/cmd/bobcine/web');
const dateien = [
  ...readdirSync(web).filter(n => n.endsWith('.js')).map(n => join(web, n)),
  join(wurzel, 'desktop/windows/bruecke.js'),
  join(wurzel, 'desktop/windows/seite/seite.js'),
];

let fehler = 0;
const pruefe = (name, ok, mehr = '') => {
  if (ok) console.log('✓', name);
  else { fehler++; console.log('✗', name, mehr); }
};

// ---------------------------------------------------------------- 1. Escape

const quelle = n => readFileSync(join(web, n), 'utf8');
// Die Helfer stehen als Pfeilfunktion in den Modulen; sie werden hier
// herausgelöst und für sich ausgewertet (die Module selbst brauchen ein DOM).
function helfer(datei, name) {
  const m = new RegExp(`(?:const|export const) ${name} = (s => String[\\s\\S]*?);\\n`).exec(quelle(datei));
  if (!m) return null;
  return (0, eval)(m[1]);
}
const kandidaten = [['app.js', 'esc'], ['fenster.js', 'escH'], ['schutz.js', 'esc']];
const probe = '<img src=x onerror="a(\'b\')">&\u202Egnp.exe';
const soll = '&lt;img src=x onerror=&quot;a(&#39;b&#39;)&quot;&gt;&amp;gnp.exe';
for (const [datei, name] of kandidaten) {
  const f = helfer(datei, name);
  pruefe(`${datei}: ${name} gefunden`, typeof f === 'function');
  if (typeof f !== 'function') continue;
  pruefe(`${datei}: ${name} entschärft HTML und Schreibrichtung`, f(probe) === soll, JSON.stringify(f(probe)));
  pruefe(`${datei}: ${name} mit null/undefined/Zahl`, f(null) === '' && f(undefined) === '' && f(0) === '0');
}

// ---------------------------------------------------------------- 2. nurHttp

{
  const m = /function nurHttp\(raw\) \{[\s\S]*?\n\}/.exec(quelle('app.js'));
  pruefe('app.js: nurHttp gefunden', !!m);
  if (m) {
    const nurHttp = (0, eval)(`(${m[0]})`);
    const gut = ['https://www.imdb.com/title/tt1', 'http://192.168.1.2:8097/'];
    const boese = ['javascript:alert(1)', ' JavaScript:alert(1)', 'data:text/html,<b>', 'vbscript:x', 'file:///etc/passwd', '//evil.example', '', null];
    pruefe('nurHttp lässt http(s) durch', gut.every(a => nurHttp(a) !== '#'));
    pruefe('nurHttp sperrt alles andere', boese.every(a => nurHttp(a) === '#'), boese.filter(a => nurHttp(a) !== '#').join(', '));
  }
}

// ---------------------------------------------------------------- 3. Quelltext

// Kommentare weg (grob, aber genug: // am Zeilenanfang oder nach Leerraum,
// und /* … */), damit Erklärungen wie „javascript: unterschieben" nicht zählen.
const ohneKommentare = s => s.replace(/\/\*[\s\S]*?\*\//g, m => m.replace(/[^\n]/g, ' '))
  .replace(/(^|[\s;{}(,])\/\/.*$/gm, (m, a) => a);

const verboten = [
  [/\beval\s*\(/, 'eval('],
  [/\bnew\s+Function\s*\(/, 'new Function('],
  [/\bset(?:Timeout|Interval)\s*\(\s*['"`]/, 'setTimeout/setInterval mit Text'],
  [/\bdocument\.write(?:ln)?\s*\(/, 'document.write'],
  [/<[a-z][^<>]*\son[a-z]+\s*=/i, 'Inline-Handler im Markup'],
  [/<script\b/i, '<script> im Markup'],
  [/\bjavascript:/i, 'javascript:'],
];
// Adressen in Attributen: esc/escH, oder eine Ansicht der App (#/…).
const adresseOk = /^(?:esc|escH|U\.esc|adresseFuer)\(/;

for (const pfad of dateien) {
  const name = pfad.startsWith(web) ? basename(pfad) : pfad.slice(wurzel.length);
  const zeilen = ohneKommentare(readFileSync(pfad, 'utf8')).split('\n');
  const befunde = [];
  zeilen.forEach((z, i) => {
    for (const [re, was] of verboten) if (re.test(z)) befunde.push(`${i + 1}: ${was}`);
    for (const m of z.matchAll(/target="_blank"([^>]*)/g)) {
      if (!/rel="[^"]*noopener/.test(m[1])) befunde.push(`${i + 1}: target="_blank" ohne rel="noopener"`);
    }
    for (const m of z.matchAll(/\b(?:href|src)="\$\{([^}]*)/g)) {
      if (!adresseOk.test(m[1].trim())) befunde.push(`${i + 1}: Adresse ohne esc: \${${m[1].trim()}…`);
    }
  });
  pruefe(`${name}: Quelltext ohne gefährliche Muster`, befunde.length === 0, '\n    ' + befunde.join('\n    '));
}

process.exit(fehler ? 1 : 0);
