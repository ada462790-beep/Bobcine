# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

# Feindliche Namen überall: Wird irgendwo Text zu HTML?
#
# Titel, Handlung, Genres, Personen, Rollen, Filmreihen, Folgen, Dateinamen,
# Ordner, Untertitel, Profile, Gruppen, Bibliotheken, Listen, Wünsche und der
# Servername tragen alle dieselbe Falle: Anführungszeichen, spitze Klammern,
# ein eigenes Element, ein Bild mit onerror und Platzhalter. Dann geht ein
# Browser jede Seite durch und öffnet Menüs und Fenster — als Besitzer am
# Computer und als Profil am Handy. Gescheitert ist der Lauf, sobald aus
# einer Falle ein Element wird, Skript läuft, ein Dialog aufgeht oder die
# Content-Security-Policy etwas abfangen muss.
#
#   python3 tools/oberflaeche_feindlich.py [--ziel ORDNER]

import os, sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import oberflaeche_bilder as OB  # noqa: E402
from playwright.sync_api import sync_playwright  # noqa: E402

def falle(wo):
    return "%s\"'`><xss-probe data-xss=\"%s\" onclick=1></xss-probe><img src=x onerror=\"window.__xss='%s'\">{name}${1+1}" % (wo, wo, wo)

def kurz(wo):
    """Für Namen, die der Server auf 40 Zeichen begrenzt."""
    return "%s\"'><xss-probe data-xss=%s>" % (wo, wo)

# ------------------------------------------------------------- Testdaten

DATEI = "Boese \"'><xss-probe data-xss=datei onclick=1><img src=x onerror=alert(1)> (2005)"
ORDNER = "<xss-probe data-xss=ordner onclick=1> (2006)"
BOESE = {101: "Sonne ueber Zuerich", 103: "Alpengluehen", 201: "Ring Eins"}  # Dateien harmlos, Titel nicht

def vergiften():
    OB.TEXT = falle("text") + " " + OB.TEXT
    echt = dict(OB.FILME)
    for i in list(OB.FILME):
        t, j, m, g, r = OB.FILME[i]
        OB.FILME[i] = (falle("film%d" % i) if i in BOESE else t, j, m, [falle("genre")] + g, r)
    for i, (t, j) in list(OB.FREMD_FILME.items()): OB.FREMD_FILME[i] = (falle("fremd%d" % i), j)
    for i, (n, g, o) in list(OB.PERSONEN.items()): OB.PERSONEN[i] = (falle("person%d" % i) if i % 2 else n, g, falle("ort"))
    OB.REIHEN = {900: falle("reihe")}
    folge, besetzung, medien = OB.folge_json, OB.besetzung, OB.medien_anlegen
    OB.folge_json = lambda i, s, e: dict(folge(i, s, e), name=falle("folge%d" % e))
    OB.besetzung = lambda i: [dict(x, character=falle("rolle")) for x in besetzung(i)]
    def anlegen():
        giftig = dict(OB.FILME)
        for i in echt: OB.FILME[i] = (BOESE.get(i, echt[i][0]),) + giftig[i][1:]
        filme, serien = medien()
        OB.FILME.update(giftig)
        muster = OB.ARBEIT + "/roh/muster.mkv"
        os.link(muster, "%s/%s.mkv" % (filme, DATEI))
        for o in (filme, OB.ARBEIT + "/medien"): os.makedirs(o + "/" + ORDNER)
        os.link(muster, "%s/%s/film \"'><xss-probe data-xss=datei2>.mkv" % (filme, ORDNER))
        with open("%s/%s.de.srt" % (filme, DATEI), "w") as f:
            f.write("1\n00:00:01,000 --> 00:00:25,000\n<xss-probe data-xss=ut onclick=1></xss-probe><img src=x onerror=alert(1)> <i>kursiv</i> <b onclick=1>fett</b>\n")
        return filme, serien
    OB.medien_anlegen = anlegen

def einrichten(b):
    filme = {f["title"]: f["id"] for f in b.liste("/items?kind=movie&limit=200")}
    for nr, name in BOESE.items():
        for t, i in filme.items():
            if t.startswith(name): b.anfrage("POST", "/admin/items/%s/metadata/assign" % i, {"sourceId": str(nr)})
    b.anfrage("PUT", "/admin/server-name", {"name": kurz("server")})
    b.anfrage("POST", "/admin/libraries", {"name": kurz("bib"), "kind": "movie", "path": OB.ARBEIT + "/medien/" + ORDNER})
    b.anfrage("POST", "/admin/groups", {"name": kurz("gruppe"), "limits": {"maxAge": 12, "maxStreams": 2, "allowDownload": True}, "libraries": []},
              kopf={"X-Lumen-Bestaetigung": OB.PASSWORT})
    code = b.anfrage("POST", "/admin/invites", {"days": 7, "libraries": [l["id"] for l in b.liste("/admin/libraries")]})["code"]
    b.anfrage("POST", "/invite/redeem", {"code": code, "name": kurz("kind"), "lockKind": "pin", "secret": OB.PIN,
                                         "deviceName": kurz("geraet"), "deviceKind": "browser"}, token="-")
    liste = b.anfrage("POST", "/playlists", {"name": kurz("liste")})["id"]
    for f in b.liste("/items?kind=movie&limit=200")[:6]:
        b.anfrage("POST", "/playlists/%s/items" % liste, {"itemId": f["id"]})
        b.anfrage("PUT", "/favorites/" + f["id"]); b.anfrage("PUT", "/watchlist/" + f["id"])
    b.anfrage("POST", "/wishes", {"title": falle("wunsch"), "year": 2010})
    b.anfrage("POST", "/admin/backups", {})

# ------------------------------------------------------------- Durchgehen

WACHE = """(() => { window.__funde = [];
  const sehen = () => {
    for (const e of document.querySelectorAll('xss-probe,[data-xss]')) window.__funde.push(location.hash + ' ' + (e.parentElement?.outerHTML || '').slice(0, 200));
    if (window.__xss) window.__funde.push('Skript lief: ' + window.__xss);
  };
  new MutationObserver(sehen).observe(document, { subtree: true, childList: true, attributes: true });
  addEventListener('securitypolicyviolation', e => window.__funde.push('CSP ' + e.violatedDirective + ' ' + e.blockedURI + ' ' + (e.sample || '')));
})()"""
QUER = "%22%3E%3Cxss-probe%20data-xss%3D1%3E"
SEITEN = ["startseite", "filme", "serien", "merkliste", "gesehen", "favoriten", "filmreihen", "listen", "wuensche", "neuigkeiten", "suche",
          "suche?q=xss", "suche?q=" + QUER, "person/" + QUER, "ich"] + ["verwaltung" + x for x in (
          "", "/bibliotheken", "/wuensche", "/updates", "/sicherung", "/gruppen", "/sperre", "/wiedergaben", "/protokoll",
          "/aufraeumen", "/konten", "/metadaten", "/umwandeln", "/neukodieren")]
# Knöpfe, die nur etwas öffnen, nichts löschen.
OEFFNER = ["[data-mehrmenue]", "[data-fk-bearbeiten]", "[data-fk-sammlung]", "[data-fk-untertitel]", "[data-zurliste]", "[data-wunschgruppe]",
           "[data-person-info]", "[data-bildschirmzeit]", "[data-grenzen]", "[data-grpedit]", "[data-kontoweg]", "[data-pinreset]", "[data-liste-weg]",
           "[data-bearbeiten]", "[data-fehlend-info]", "[data-lib]", "[data-hk-hinzufuegen]", "[data-wiederherstellen]", "[data-geraetweg]",
           "[data-wunsch-ansehen]", "[data-fassung]", "[data-zuweisen]", "[data-bioganz]"]
HOLEN = """async () => {
  const g = async w => { const r = await fetch('/api/v1' + w, { headers: { Authorization: 'Bearer ' + localStorage.getItem('lumen.token') } }); if (!r.ok) return []; const d = await r.json(); return d.items || d || []; };
  const titel = [...await g('/items?kind=movie&limit=200'), ...await g('/items?kind=series')];
  return { boese: (titel.find(x => x.title.startsWith('Boese')) || {}).id,
    wege: [...titel.map(x => 'titel/' + x.id), ...(await g('/collections')).map(x => 'filmreihe/' + x.id), ...(await g('/playlists')).map(x => 'liste/' + x.id)] };
}"""

def durchgang(p, b, name, profil, geheim, verwaltung, **flaeche):
    browser = p.chromium.launch()
    ctx = browser.new_context(locale="de-CH", **flaeche); ctx.add_init_script(WACHE)
    pg = ctx.new_page(); funde, geoeffnet = [], 0
    pg.on("dialog", lambda d: (funde.append("Dialog: " + d.message), d.dismiss()))
    pg.on("pageerror", lambda e: funde.append("Fehler im Skript: " + str(e)[:300]))
    def ernte(): funde.extend(pg.evaluate("() => window.__funde.splice(0)"))
    def zu(s):
        pg.evaluate("a => { location.hash = '#/' + a }", s); pg.wait_for_timeout(600)
        try: pg.wait_for_load_state("networkidle", timeout=3000)
        except Exception: pass
    # Zuerst die Wache selbst: Ein echtes Falle-Element muss sie melden.
    pg.goto(b.url); pg.wait_for_selector("[data-pick]")
    pg.evaluate("() => { const e = document.createElement('xss-probe'); document.body.append(e); setTimeout(() => e.remove(), 50); }"); pg.wait_for_timeout(200); ernte()
    assert funde, "Die Wache sieht nichts"
    funde.clear()
    pg.locator("[data-pick]").filter(has_text=profil).first.click()
    pg.fill("input[name=secret]", geheim); pg.press("input[name=secret]", "Enter"); pg.wait_for_selector(".page", timeout=20_000); ernte()
    inhalt = pg.evaluate(HOLEN)
    seiten = [s for s in SEITEN if verwaltung or not s.startswith("verwaltung")] + inhalt["wege"]
    for s in seiten:
        zu(s); ernte()
        for sel in OEFFNER:
            q = pg.locator(".page %s, dialog %s" % (sel, sel))
            for n in range(min(2, q.count())):
                try:
                    if not q.nth(n).is_visible(): continue
                    q.nth(n).click(timeout=1500)
                except Exception: continue  # von einem Fenster verdeckt
                geoeffnet += 1; pg.wait_for_timeout(300); ernte()
                for _ in range(2):
                    if pg.locator("dialog[open]").count(): pg.keyboard.press("Escape"); pg.wait_for_timeout(150)
                if pg.evaluate("location.hash").lstrip("#/") != s: zu(s)
    # Der Player mit den Untertiteln des bösen Films.
    assert inhalt["boese"], "Der Film mit dem bösen Dateinamen fehlt"
    zu("titel/" + inhalt["boese"]); pg.locator(".page [data-play]").first.click(); pg.wait_for_selector(".player"); pg.wait_for_timeout(3000)
    pg.mouse.move(200, 200); pg.locator("[data-spuren=untertitel]").first.click(); pg.wait_for_timeout(400); ernte()
    pg.locator("[data-untertitel]").last.click(); pg.wait_for_timeout(5000); ernte()
    pg.screenshot(path="%s/feindlich-%s.png" % (OB.ZIEL, name)); browser.close()
    print("%s: %d Seiten, %d Fenster und Menüs, %d Funde" % (name, len(seiten), geoeffnet, len(funde)), flush=True)
    for f in sorted(set(funde))[:20]: print("  ✗ " + f)
    # Ohne geöffnete Fenster wäre das Ergebnis nichts wert.
    if verwaltung and geoeffnet < 40: funde.append("nur %d Fenster geöffnet" % geoeffnet); print("  ✗ " + funde[-1])
    return funde

def main():
    vergiften(); b = OB.Bobcine().starten(); einrichten(b)
    with sync_playwright() as p:
        funde = durchgang(p, b, "computer", "Alex", OB.PASSWORT, True, viewport={"width": 1400, "height": 900})
        funde += durchgang(p, b, "handy", "kind\"'", OB.PIN, False, viewport={"width": 390, "height": 844}, has_touch=True, is_mobile=True)
    return 1 if funde else 0

if __name__ == "__main__":
    sys.exit(main())
