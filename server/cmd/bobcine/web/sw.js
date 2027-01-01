// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

/* Der Service Worker: nur die Hülle der App, sonst nichts.
 *
 * Wer Bobcine unterwegs ohne Netz öffnet (oder als App vom Startbildschirm),
 * soll Bobcine sehen — mit „Du bist offline" — und nicht die Fehlerseite des
 * Browsers. Dafür liegen index.html, die Skripte, die Gestaltung und die
 * Symbole hier. Was persönlich ist oder gross, bleibt draussen: keine
 * Antworten der Schnittstelle, keine Bilder, keine Filme.
 *
 * Updates: Fassung und Dateiliste setzt der Server beim Ausliefern ein
 * (web.go). Kommt Bobcine neu, ändert sich diese Datei, der Browser
 * installiert sie neu, und der alte Vorrat wird weggeräumt. Seiten holt
 * der Worker immer zuerst aus dem Netz; nur wenn das nicht geht, nimmt er
 * die aufbewahrte Hülle. So bleibt niemand auf einer alten Fassung sitzen.
 */

const FASSUNG = '__BOBCINE_FASSUNG__';
const DATEIEN = "__BOBCINE_DATEIEN__";
// Ohne eingesetzte Fassung (beim Entwickeln mit --web) tut der Worker nichts.
const AN = /^[0-9a-f]{12}$/.test(FASSUNG) && Array.isArray(DATEIEN);
const VORRAT = 'bobcine-huelle-' + FASSUNG;
// So lange darf das Netz für eine Seite brauchen, bevor die Hülle kommt.
const SEITE_FRIST = 8000;

self.addEventListener('install', e => {
  if (!AN) { self.skipWaiting(); return; }
  e.waitUntil((async () => {
    const c = await caches.open(VORRAT);
    // Einzeln, damit eine fehlende Datei nicht alles verhindert. Was der
    // Browser schon hat (die Seite hat sie eben geladen), kommt aus seinem
    // Zwischenspeicher — nichts wird doppelt übers Netz geholt.
    await Promise.all(['/', ...DATEIEN].map(u => c.add(new Request(u, { cache: 'default' })).catch(() => {})));
    self.skipWaiting();
  })());
});

self.addEventListener('activate', e => {
  e.waitUntil((async () => {
    for (const k of await caches.keys()) {
      // Auch die Hüllen von früher, als Bobcine noch Bobine (davor Lumen) hiess.
      if (['bobcine-huelle-', 'bobine-huelle-', 'lumen-huelle-'].some(p => k.startsWith(p)) && k !== VORRAT) await caches.delete(k);
    }
    await self.clients.claim();
  })());
});

self.addEventListener('fetch', e => {
  if (!AN) return;
  const req = e.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  // Schnittstelle, Bilder, Filme: nie anfassen.
  if (url.pathname.startsWith('/api/')) return;

  if (req.mode === 'navigate') {
    e.respondWith(seite(req));
    return;
  }
  // Dateien mit der richtigen Fassung ändern sich nie: erst im Vorrat
  // nachsehen. Sprachkataloge kommen dazu, sobald sie einmal geladen sind.
  if (url.searchParams.get('v') === FASSUNG) {
    e.respondWith((async () => {
      const c = await caches.open(VORRAT);
      const da = await c.match(req);
      if (da) return da;
      const res = await fetch(req);
      if (res.ok && url.pathname.startsWith('/sprachen/')) c.put(req, res.clone()).catch(() => {});
      return res;
    })());
  }
});

const huelle = async () => (await caches.open(VORRAT)).match('/');

// Eine Seite: zuerst das Netz (neue Fassungen kommen sofort an), sonst die
// aufbewahrte Hülle. Die App merkt dann selbst, dass sie offline ist.
async function seite(req) {
  const ctrl = new AbortController();
  const t = setTimeout(() => ctrl.abort(), SEITE_FRIST);
  try {
    const res = await fetch(req, { signal: ctrl.signal });
    // Der Reverse-Proxy meldet, dass Bobcine dahinter gerade nicht antwortet
    // (Neustart, Update): die Hülle statt seiner nackten Fehlerseite.
    return res.status >= 502 && res.status <= 504 ? await huelle() || res : res;
  } catch (err) {
    const h = await huelle();
    if (h) return h;
    throw err;
  } finally {
    clearTimeout(t);
  }
}
