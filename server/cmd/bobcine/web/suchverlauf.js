// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* „Zuletzt gesucht".
 *
 * Die letzten zehn Suchen, neueste zuerst, ohne Doppel. Sie bleiben in
 * diesem Browser, je Profil getrennt (und je Server, weil der Speicher zur
 * Adresse gehört) — der Server bekommt sie nie, sie stehen in keinem
 * Protokoll. Beim Abmelden und beim Löschen des Kontos sind sie weg.
 *
 * Eine Suche zählt, wenn man einen Treffer öffnet oder die Suchtaste
 * drückt, nicht bei jedem Buchstaben. */

const SCHLUESSEL = 'lumen.suchen';
export const SUCHEN_HOECHSTENS = 10;

function alles() {
  try {
    const a = JSON.parse(localStorage.getItem(SCHLUESSEL) || '{}');
    return a && typeof a === 'object' && !Array.isArray(a) ? a : {};
  } catch { return {}; }
}
function schreiben(a) {
  try {
    if (Object.keys(a).length) localStorage.setItem(SCHLUESSEL, JSON.stringify(a));
    else localStorage.removeItem(SCHLUESSEL);
  } catch {}
}
function setzen(profil, liste) {
  const a = alles();
  if (liste.length) a[profil] = liste; else delete a[profil];
  schreiben(a);
}
const gleich = (x, y) => x.toLocaleLowerCase() === y.toLocaleLowerCase();

export function suchenLesen(profil) {
  const l = profil ? alles()[profil] : null;
  return Array.isArray(l) ? l.filter(x => typeof x === 'string' && x).slice(0, SUCHEN_HOECHSTENS) : [];
}

export function sucheMerken(profil, text) {
  const t = String(text || '').trim().replace(/\s+/g, ' ').slice(0, 100);
  if (!profil || t.length < 2) return;
  setzen(profil, [t, ...suchenLesen(profil).filter(x => !gleich(x, t))].slice(0, SUCHEN_HOECHSTENS));
}

export function sucheVergessen(profil, text) {
  if (profil) setzen(profil, suchenLesen(profil).filter(x => !gleich(x, String(text))));
}

/* Alle Suchen dieses Profils: „Verlauf löschen", Abmelden, Konto löschen. */
export function suchenLoeschen(profil) {
  if (profil) setzen(profil, []);
}
/* Niemand angemeldet: alles weg. */
export function suchenAlleLoeschen() { schreiben({}); }
