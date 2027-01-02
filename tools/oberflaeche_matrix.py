# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

# Funktionsmatrix der Web-App: jede Seite und jede Aktion wirklich bedient.
#
# Nimmt die reiche Testbibliothek von oberflaeche_bilder.py (Filme, Serien,
# Reihe, Profile, Wünsche; TMDb-Attrappe) und klickt dann durch: als
# Besitzer am Computer mit allen Fenstern der Verwaltung, als
# Kinderprofil am Handy, auf Englisch, mit grosser Schrift, nur mit der
# Tastatur, mit zwei Tabs, abgelaufener Anmeldung und einem Server, der
# verschwindet und wiederkommt — auf Wunsch auch in Firefox und WebKit.
# Nach jedem Fall zählen auch Fehler in der Konsole und Seiten, die breiter
# sind als der Bildschirm.
#
#   python3 tools/oberflaeche_matrix.py [--ziel ORDNER] [--nur MUSTER] [--motoren chromium,firefox,webkit]
#
# Am Ende stehen im Zielordner matrix.json und matrix.md (Funktion, Ergebnis)
# und ein Bild je gescheitertem Fall. Rückgabewert 1, wenn einer scheitert.
# Gegen einen schon laufenden Server aus einem früheren Lauf:
# BOBCINE_TEST_INFO=<ziel>/server.json (nur zum Entwickeln — die Fälle
# verändern die Daten).
import argparse, json, os, re, signal, subprocess, sys, threading, time, traceback, urllib.error, urllib.parse, urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

arg = argparse.ArgumentParser(description="Funktionsmatrix der Web-App")
arg.add_argument("--ziel", default="", help="Ordner für Matrix und Bilder (sonst ein neuer unter /tmp)")
arg.add_argument("--nur", default="", help="nur Fälle, deren Name diesen Text enthält (mehrere mit Komma)")
arg.add_argument("--motoren", default="chromium", help="chromium, firefox, webkit — der ganze Durchgang läuft in Chromium, die anderen prüfen Seiten, Anmeldung und Wiedergabe")
ARG = arg.parse_args()
sys.argv = [sys.argv[0]]  # oberflaeche_bilder liest seine eigenen Angaben
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import oberflaeche_bilder as OB  # noqa: E402
from playwright.sync_api import expect, sync_playwright  # noqa: E402
expect.set_options(timeout=15_000)

ZIEL = ARG.ziel or OB.ARBEIT + "/matrix"
os.makedirs(ZIEL, exist_ok=True)

# ------------------------------------------------------------- Server

GROSS = "Ein Sommer am See"

def mit_grossem_film(anlegen):
    """Einer der Filme mit 20 Mbit/s: Die kleinen passen ganz in die Puffer
    zwischen Server und Browser, dann ist die Wiedergabe schon vorbei, bevor
    die Liste in der Verwaltung sie zeigen kann."""
    def neu():
        filme, serien = anlegen()
        datei = next(filme + "/" + n for n in os.listdir(filme) if n.startswith(GROSS))
        os.remove(datei)
        subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", OB.ARBEIT + "/roh/muster.mkv", "-map", "0", "-vf", "noise=alls=80:allf=t", "-c:a", "copy", "-c:s", "copy",
                        "-c:v", "libx264", "-preset", "ultrafast", "-g", "50", "-pix_fmt", "yuv420p", "-b:v", "20M", datei], check=True)
        return filme, serien
    return neu

class Server:
    """Bobcine samt Testdaten; lässt sich anhalten und wieder starten."""
    def __init__(self):
        datei = os.environ.get("BOBCINE_TEST_INFO", "")
        self.pr = None
        if datei:
            d = json.load(open(datei))
            self.url, self.token, self.pid = d["url"], d["token"], d["pid"]
        else:
            OB.medien_anlegen = mit_grossem_film(OB.medien_anlegen)
            b = OB.Bobcine().starten()
            self.url, self.token, self.pr = b.url, b.token, OB.prozesse[0]
            self.pid = self.pr.pid
        with open("/proc/%d/environ" % self.pid, "rb") as f:
            self.umgebung = dict(z.decode().split("=", 1) for z in f.read().split(b"\0") if b"=" in z)
        self.programm = os.readlink("/proc/%d/exe" % self.pid)
        self.datei = datei

    def anfrage(self, methode, weg, daten=None, token=None, bestaetigt=False):
        req = urllib.request.Request(self.url.rstrip("/") + "/api/v1" + weg, method=methode,
            data=json.dumps(daten).encode() if daten is not None else None,
            headers={"Content-Type": "application/json", "Authorization": "Bearer " + (token or self.token),
                     **({"X-Lumen-Bestaetigung": OB.PASSWORT} if bestaetigt else {})})
        with urllib.request.urlopen(req, timeout=30) as r:
            roh = r.read()
            return json.loads(roh) if roh else None

    def liste(self, weg):
        d = self.anfrage("GET", weg)
        return d.get("items", d) if isinstance(d, dict) else d

    def anhalten(self):
        os.kill(self.pid, signal.SIGTERM)
        for _ in range(200):
            if self.pr: self.pr.poll()
            try: os.kill(self.pid, 0)
            except ProcessLookupError: return
            with open("/proc/%d/stat" % self.pid) as f:
                if f.read().rsplit(")", 1)[1].split()[0] == "Z": return
            time.sleep(0.1)

    def starten(self):
        self.pr = subprocess.Popen([self.programm], env=self.umgebung, stdout=open(ZIEL + "/bobcine.log", "a"),
                                   stderr=subprocess.STDOUT, start_new_session=bool(self.datei))
        self.pid = self.pr.pid
        if self.datei:
            d = json.load(open(self.datei)); d["pid"] = self.pid
            json.dump(d, open(self.datei, "w"))
        else:
            OB.prozesse.append(self.pr)
        self.warten()

    def warten(self, neustart=False):
        for _ in range(300):
            try:
                urllib.request.urlopen(self.url + "api/v1/hello", timeout=3); return
            except (urllib.error.URLError, OSError): time.sleep(0.1)
        raise AssertionError("Bobcine kommt nicht wieder")

    def profil(self, name, geheim=OB.PIN, **grenzen):
        """Ein frisches Profil; gibt (Konto-ID, Token) zurück."""
        for a in self.anfrage("GET", "/admin/accounts"):
            if a["name"] == name: self.anfrage("DELETE", "/admin/accounts/" + a["id"], bestaetigt=True)
        code = self.anfrage("POST", "/admin/invites", {"days": 7, **grenzen})["code"]
        r = self.anfrage("POST", "/invite/redeem", {"code": code, "name": name, "lockKind": "pin" if geheim else "none",
                                                     "secret": geheim, "deviceName": "Matrix", "deviceKind": "browser"}, token="-")
        return r["account"]["id"], r["token"]

# ------------------------------------------------------------- Rahmen

faelle, ergebnis = [], []

def fall(name, motor="chromium", **kw):
    """Ein Fall der Matrix. Er bekommt Seite und Server; kw geht an seite_neu."""
    def ein(fn):
        faelle.append((name, motor, kw, fn))
        return fn
    return ein

class Meldungen(list):
    """Konsole einer Seite; erlaubt: was ein Fall absichtlich auslöst."""
    erlaubt = ()

def seite_neu(browser, breite=1400, hoehe=900, touch=False, sprache="de-CH", schema="dark", ctx=None, firefox=False):
    eigen = ctx is None
    if eigen:
        ctx = browser.new_context(viewport={"width": breite, "height": hoehe}, has_touch=touch, locale=sprache,
                                  color_scheme=schema, reduced_motion="reduce", **({} if firefox else {"is_mobile": touch}))
    pg = ctx.new_page()
    m = Meldungen()
    pg.on("console", lambda x: x.type == "error" and m.append(x.text[:300]))
    pg.on("pageerror", lambda e: m.append("Seitenfehler: %s" % str(e)[:300]))
    pg.on("dialog", lambda d: (m.append("Browserdialog: " + d.message), d.dismiss()))
    pg.meldungen = m
    return pg

def rein(pg, srv, name="Alex", geheim=OB.PASSWORT, gehe=True):
    if gehe: pg.goto(srv.url)
    pg.wait_for_selector("[data-pick]")
    pg.locator("[data-pick]").filter(has=pg.get_by_text(name, exact=True)).first.click()
    if geheim:
        pg.fill("input[name=secret]", geheim)
        pg.press("input[name=secret]", "Enter")
    pg.wait_for_selector("main.page")
    ruhig(pg)

def ruhig(pg, ms=150):
    try: pg.wait_for_load_state("networkidle", timeout=6000)
    except Exception: pass
    pg.wait_for_timeout(ms)

def zu(pg, adresse, titel=None):
    """Zu einer Ansicht über ihre Adresse; prüft Überschrift und Breite."""
    pg.evaluate("a => { location.hash = '#/startseite'; location.hash = '#/' + a }", adresse)
    if titel is not None:
        expect(pg.locator("main h1").first).to_contain_text(titel)
    ruhig(pg)
    breite_ok(pg, adresse)

def breite_ok(pg, wo):
    zu_breit = pg.evaluate("""() => { const p = document.querySelector('main.page') || document.documentElement;
        if (p.scrollWidth <= p.clientWidth + 1) return '';
        const w = p.clientWidth; const e = [...p.querySelectorAll('*')].find(x => x.getBoundingClientRect().right > w + 1 && !x.closest('.rail, .staffel-roll, [style*=overflow]'));
        return p.scrollWidth + ' statt ' + w + (e ? ' — ' + e.outerHTML.slice(0, 120) : '') }""")
    assert not zu_breit, "%s ist zu breit: %s" % (wo, zu_breit)

def meldung(pg, text):
    expect(pg.locator("#toast, .toast").first).to_contain_text(text)

def ja(pg, knopf=None):
    """Die Rückfrage (dialog.rueckfrage) bestätigen."""
    d = pg.locator("dialog.rueckfrage")
    expect(d).to_be_visible()
    if knopf: expect(d.locator("button[value=ja]")).to_have_text(knopf)
    d.locator("button[value=ja]").click()

def code(pg, geheim=OB.PASSWORT):
    """„Änderung bestätigen": den eigenen Code noch einmal."""
    f = pg.locator("dialog input[name=code][type=password]")
    expect(f).to_be_visible()
    f.fill(geheim); f.press("Enter")
    expect(f).to_have_count(0)

def film(srv, titel, art="movie"):
    return next(x["id"] for x in srv.liste("/items?kind=%s&limit=200" % art) if x["title"].startswith(titel))

def spielt(pg, ab=0.5, frist=25):
    pg.wait_for_function("s => { const v = document.querySelector('#v'); return v && !v.paused && v.currentTime > s }", arg=ab, timeout=frist * 1000)

def laufen(p, srv):
    motoren = [m for m in ARG.motoren.split(",") if m]
    offen = {}
    muster = [m for m in ARG.nur.split(",") if m]
    for name, motor, kw, fn in faelle:
        if motor not in motoren or (muster and not any(m.lower() in name.lower() for m in muster)):
            continue
        if motor not in offen:
            offen[motor] = getattr(p, motor).launch()
        t0 = time.time()
        pg = seite_neu(offen[motor], firefox=motor == "firefox", **kw)
        fehler = ""
        try:
            fn(pg, srv)
            rest = [x for x in pg.meldungen if not any(re.search(e, x) for e in pg.meldungen.erlaubt)]
            if rest: fehler = "Konsole: " + " | ".join(dict.fromkeys(rest))
        except Exception as e:
            z = traceback.extract_tb(e.__traceback__)
            ort = next((f"Zeile {x.lineno}: {x.line}" for x in reversed(z) if x.filename == __file__), "")
            fehler = "%s — %s" % (ort[:160], str(e).split("Call log")[0].strip()[:600])
            if pg.meldungen: fehler += " | Konsole: " + " | ".join(pg.meldungen[:4])
            try: pg.screenshot(path="%s/%s.png" % (ZIEL, re.sub(r"\W+", "-", motor + "-" + name)))
            except Exception: pass
        try: pg.context.close()
        except Exception: pass
        ergebnis.append({"fall": name, "motor": motor, "ok": not fehler, "fehler": fehler, "sekunden": round(time.time() - t0, 1)})
        print("%s %s%s (%.1f s)%s" % ("✓" if not fehler else "✗", "" if motor == "chromium" else "[%s] " % motor, name,
                                      time.time() - t0, "\n    " + fehler if fehler else ""), flush=True)
    for b in offen.values(): b.close()

def main():
    srv = Server()
    if not srv.datei:
        json.dump({"url": srv.url, "token": srv.token, "pid": srv.pid, "passwort": OB.PASSWORT, "pin": OB.PIN}, open(ZIEL + "/server.json", "w"))
    print("Bobcine läuft auf", srv.url, "— Zielordner", ZIEL, flush=True)
    with sync_playwright() as p:
        laufen(p, srv)
    with open(ZIEL + "/matrix.json", "w") as f:
        json.dump(ergebnis, f, ensure_ascii=False, indent=1)
    with open(ZIEL + "/matrix.md", "w") as f:
        f.write("| Funktion | Motor | Ergebnis |\n|---|---|---|\n")
        for e in ergebnis:
            f.write("| %s | %s | %s |\n" % (e["fall"], e["motor"], "✓" if e["ok"] else "✗ " + e["fehler"].replace("|", "/").replace("\n", " ")))
    schlecht = [e for e in ergebnis if not e["ok"]]
    print("%d Fälle, %d gescheitert — %s/matrix.md" % (len(ergebnis), len(schlecht), ZIEL))
    return 1 if schlecht or not ergebnis else 0

# ------------------------------------------------------------- Anmeldung, Profil, Sitzung

@fall("Anmelden: Profilwahl, falsches Passwort, richtig, Abmelden")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 401",)
    pg.goto(srv.url)
    pg.locator("[data-pick]:has-text('Alex')").click()
    pg.fill("input[name=secret]", "falsch-falsch"); pg.press("input[name=secret]", "Enter")
    expect(pg.locator(".err")).to_contain_text("Falsches Passwort")
    pg.click("[data-go=profiles]")
    rein(pg, srv, gehe=False)
    expect(pg.locator(".hero")).to_be_visible()
    zu(pg, "ich", "Alex")
    pg.locator("button.btn-pill[data-signout='']").click(); ja(pg, "Abmelden")
    expect(pg.locator("[data-pick]").first).to_be_visible()
    assert not pg.evaluate("localStorage.getItem('lumen.token')"), "Token nach dem Abmelden noch da"

@fall("Profil wechseln: Speicher leer, keine Seiten und Suchen des alten Profils")
def _(pg, srv):
    rein(pg, srv)
    zu(pg, "suche?q=ring", "Suchen"); pg.press("#q", "Enter"); ruhig(pg)
    assert "ring" in (pg.evaluate("localStorage.getItem('lumen.suchen')") or ""), "Suche nicht gemerkt"
    zu(pg, "filme", "Filme"); zu(pg, "ich", "Alex")
    pg.locator("[data-signout=wechsel]").click(); ja(pg)
    rein(pg, srv, "Gast", "", gehe=False)
    speicher = pg.evaluate("JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage)])")
    assert "ring" not in speicher and "lumen.verwaltung" not in speicher, "Reste im Speicher: " + speicher
    for _ in range(4):
        pg.go_back(); ruhig(pg)
        ort = pg.evaluate("location.hash")
        assert "ring" not in ort and "filme" not in ort, "Zurück führt zu einer Seite des alten Profils: " + ort

@fall("Anmeldung abgelaufen: Hinweis, zurück zur Seite nur für dasselbe Profil")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 401",)
    rein(pg, srv)
    zu(pg, "suche?q=ring", "Suchen"); pg.press("#q", "Enter"); ruhig(pg)
    srv.anfrage("DELETE", "/me/device", token=pg.evaluate("localStorage.getItem('lumen.token')"))
    pg.evaluate("location.hash = '#/wuensche'")
    expect(pg.locator("body")).to_contain_text("Deine Anmeldung ist abgelaufen")
    assert not pg.evaluate("localStorage.getItem('lumen.suchen')"), "Suchen des abgemeldeten Profils noch da"
    rein(pg, srv, "Gast", "", gehe=False)
    expect(pg.locator("main h1").first).not_to_contain_text("Wünsche")
    zu(pg, "ich", "Gast"); pg.locator("button.btn-pill[data-signout='']").click(); ja(pg)
    # Dasselbe Profil landet wieder, wo es war.
    rein(pg, srv, gehe=False); zu(pg, "merkliste", "Merkliste")
    srv.anfrage("DELETE", "/me/device", token=pg.evaluate("localStorage.getItem('lumen.token')"))
    pg.evaluate("location.hash = '#/favoriten'"); pg.wait_for_selector("[data-pick]")
    rein(pg, srv, gehe=False)
    expect(pg.locator("main h1").first).to_contain_text("Favoriten")

@fall("Zwei Tabs: Der alte meldet das neue Profil nicht ab")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 401",)
    rein(pg, srv)
    zwei = seite_neu(None, ctx=pg.context); zwei.goto(srv.url); zwei.wait_for_selector(".hero")
    zu(pg, "ich", "Alex"); pg.locator("[data-signout=wechsel]").click(); ja(pg)
    rein(pg, srv, "Gast", "", gehe=False)
    zwei.evaluate("location.hash = '#/filme'"); zwei.wait_for_selector("[data-pick]")
    pg.reload(); pg.wait_for_selector("main.page"); zu(pg, "ich", "Gast")

@fall("Server weg und wieder da: Seite, Start und Rückkehr")
def _(pg, srv):
    pg.meldungen.erlaubt = ("Failed to load resource", "ERR_CONNECTION")
    rein(pg, srv)
    srv.anhalten()
    pg.evaluate("location.hash = '#/serien'")
    expect(pg.locator("body")).to_contain_text("Der Server ist nicht erreichbar", timeout=25_000)
    srv.starten()
    pg.locator("[data-retry]").click()
    expect(pg.locator("main h1").first).to_contain_text("Serien")
    # Beim Laden antwortet nur der Reverse-Proxy: angemeldet bleiben.
    pg.route("**/api/v1/me", lambda r: r.fulfill(status=503, body="<html>Service Unavailable</html>"))
    pg.reload()
    expect(pg.locator("[data-retry]")).to_be_visible()
    expect(pg.locator("body")).to_contain_text("Der Server ist nicht erreichbar")
    assert "Noch keine Profile" not in pg.locator("body").inner_text(), "„Noch keine Profile“ statt „nicht erreichbar“"
    pg.unroute("**/api/v1/me")
    pg.locator("[data-retry]").click()
    expect(pg.locator("main h1").first).to_contain_text("Serien")

@fall("Einladung einlösen (Link), PIN ändern, Konto löschen")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 40[13]", "status of 428")
    c = srv.anfrage("POST", "/admin/invites", {"days": 7})["code"]
    pg.goto(srv.url + "?einladung=" + c)
    pg.fill("#rname", "Ösi Müller-Lüdenscheidt 🎬"); pg.fill("#rsecret", "1357"); pg.press("#rsecret", "Enter")
    pg.wait_for_selector("main.page"); ruhig(pg)
    assert "einladung" not in pg.url, "Der Code steht noch in der Adresse"
    zu(pg, "ich", "Ösi Müller-Lüdenscheidt 🎬")
    pg.locator("[data-schutz]").first.click()
    d = pg.locator("dialog[open]"); felder = d.locator("input[type=password]")
    felder.nth(0).fill("1357")
    for i in range(1, felder.count()): felder.nth(i).fill("8642")
    d.locator("button").last.click()
    meldung(pg, "Gespeichert")
    pg.locator("[data-kontoloeschen]").click()
    pg.fill("dialog input[name=code]", "0000"); pg.press("dialog input[name=code]", "Enter")
    expect(pg.locator("#konto-loeschen-fehler")).to_be_visible()
    pg.fill("dialog input[name=code]", "8642"); pg.press("dialog input[name=code]", "Enter")
    pg.wait_for_selector("[data-pick]")
    expect(pg.locator("body")).not_to_contain_text("Ösi")
    rest = pg.evaluate("Object.keys(localStorage).filter(k => /token|suchen|ausgang|schluessel/.test(k))")
    assert not rest, "Nach dem Löschen im Speicher: %s" % rest

@fall("Einstellungen: jeder Schalter, Bild, Farbe, Sprache, Schrift, Darstellung")
def _(pg, srv):
    _, tok = srv.profil("Matrix Ein")
    rein(pg, srv, "Matrix Ein", OB.PIN)
    zu(pg, "ich", "Matrix Ein")
    for sel in ("[data-pref=autoplay]", "[data-pref=skipIntro]"):
        k = pg.locator(sel); vorher = k.get_attribute("aria-checked"); k.click()
        expect(pg.locator(sel)).not_to_have_attribute("aria-checked", vorher)
        ruhig(pg); pg.reload(); pg.wait_for_selector(sel)
        assert pg.locator(sel).get_attribute("aria-checked") != vorher, sel + " nicht gespeichert"
    for k in pg.locator("[data-prefwert]").evaluate_all("l => l.map(x => x.dataset.prefwert)"):
        pg.locator("[data-prefwert='%s']" % k).click(); ruhig(pg, 50)
        expect(pg.locator("[data-prefwert='%s']" % k)).to_have_attribute("aria-pressed", "true")
    pg.locator("[data-avatar]").nth(3).click(); meldung(pg, "Profilbild geändert")
    with open(ZIEL + "/avatar.jpg", "wb") as f: f.write(OB.bild("avatar", 300, 300, "Ich"))
    pg.locator("[data-avatarbild]").set_input_files(ZIEL + "/avatar.jpg"); meldung(pg, "Profilbild gesetzt")
    with open(ZIEL + "/kein-bild.jpg", "wb") as f: f.write(b"<svg onload=alert(1)>")
    pg.meldungen.erlaubt = ("status of 4",)
    pg.locator("[data-avatarbild]").set_input_files(ZIEL + "/kein-bild.jpg"); pg.wait_for_timeout(600)
    expect(pg.locator(".toast--fehler, .toast").first).not_to_contain_text("gesetzt")
    pg.locator("[data-darstellung=hell]").click(); assert pg.evaluate("document.documentElement.classList.contains('hell')"), "Hell greift nicht"
    pg.locator("[data-darstellung=dunkel]").click(); assert not pg.evaluate("document.documentElement.classList.contains('hell')"), "Dunkel greift nicht"
    for g in ("gross", "normal"):
        pg.locator("[data-textgroesse=%s]" % g).click(); ruhig(pg, 50)
    pg.select_option("[data-prefsprache]", "en-US"); expect(pg.locator("body")).to_contain_text("Sign Out")
    pg.select_option("[data-prefsprache]", "de-CH"); expect(pg.locator("body")).to_contain_text("Abmelden")
    pg.locator("[data-clearhistory]").click(); ja(pg, "Löschen"); meldung(pg, "Verlauf gelöscht")

@fall("Geräte: anderes Gerät abmelden, Fernseher mit Code, überall abmelden")
def _(pg, srv):
    kid, tok = srv.profil("Matrix Ger")
    rein(pg, srv, "Matrix Ger", OB.PIN)
    zu(pg, "ich", "Matrix Ger")
    expect(pg.locator("[data-geraetweg]")).to_have_count(1)
    pg.locator("[data-geraetweg]").click()
    if pg.locator("dialog.rueckfrage").count(): ja(pg)
    expect(pg.locator("[data-geraetweg]")).to_have_count(0)
    try:
        srv.anfrage("GET", "/me", token=tok); raise AssertionError("abgemeldetes Gerät kommt noch hinein")
    except urllib.error.HTTPError as e: assert e.code == 401
    st = srv.anfrage("POST", "/code/start", {"deviceName": "Fernseher", "deviceKind": "tv"}, token="-")
    pg.fill("#codeform input[name=code]", st["code"]); pg.press("#codeform input[name=code]", "Enter")
    meldung(pg, "ist angemeldet")
    pg.locator("[data-signoutall]").click(); ja(pg, "Überall abmelden")
    pg.wait_for_selector("[data-pick]")

# ------------------------------------------------------------- Seiten in allen Breiten und Sprachen

SEITEN = [("startseite", None, None), ("filme", "Filme", "Movies"), ("serien", "Serien", "Shows"), ("merkliste", "Merkliste", "Watchlist"),
          ("gesehen", "Gesehen", "Watched"), ("favoriten", "Favoriten", "Favorites"), ("filmreihen", "Filmreihen", "Franchises"),
          ("sammlungen", "Sammlungen", ""), ("listen", "Listen", "Lists"), ("wuensche", "Wünsche", "Requests"), ("neuigkeiten", "Neuigkeiten", ""),
          ("suche", "Suchen", "Search"), ("suche?q=ring", "Suchen", "Search"), ("ich", "Alex", "Alex")]
VERWALTUNG = [("verwaltung", "Verwaltung"), ("verwaltung/bibliotheken", "Bibliotheken"), ("verwaltung/wuensche", "Wünsche"),
              ("verwaltung/updates", "Updates"), ("verwaltung/sicherung", "Sicherung"), ("verwaltung/gruppen", "Gruppen"),
              ("verwaltung/sperre", "Verwaltungssperre"), ("verwaltung/wiedergaben", "Aktive Wiedergaben"), ("verwaltung/protokoll", "Protokoll"),
              ("verwaltung/aufraeumen", "Aufräumen"), ("verwaltung/konten", "Konten"), ("verwaltung/metadaten", "Poster"),
              ("verwaltung/umwandeln", "Umwandeln"), ("verwaltung/neukodieren", "Neu kodieren")]

def alle_seiten(pg, srv, verwaltung=True, titel=True):
    for adr, de, _ in SEITEN: zu(pg, adr, de if titel else None)
    if verwaltung:
        for adr, de in VERWALTUNG: zu(pg, adr, de if titel else None)
    for t in ("Sonne über", "Das ausserordentlich"): zu(pg, "titel/" + film(srv, t))
    zu(pg, "titel/" + film(srv, "Bergwacht", "series"), "Bergwacht" if titel else None)
    zu(pg, "filmreihe/" + srv.liste("/collections")[0]["id"])
    zu(pg, "person/" + urllib.parse.quote("Anna Keller"), "Anna Keller")

for _name, _b, _h, _t in (("Desktop 1440", 1440, 900, False), ("Laptop 1024", 1024, 700, False), ("schmales Fenster 720", 720, 860, False),
                          ("Tablet 820", 820, 1180, True), ("Handy 390", 390, 844, True), ("Handy klein 320", 320, 568, True)):
    def _seiten(pg, srv, touch=_t):
        rein(pg, srv); alle_seiten(pg, srv, verwaltung=not touch)
    fall("Alle Seiten, Überschrift und Breite: " + _name, breite=_b, hoehe=_h, touch=_t)(_seiten)

# Wörter, die auf einer englischen Oberfläche nichts verloren haben (Titel
# und Texte aus der Mediathek zählen nicht: Die Attrappe spricht Deutsch).
DEUTSCH = re.compile(r"\b(und|oder|nicht|keine?|noch|wird|werden|Einstellungen|Verwaltung|Löschen|Abbrechen|Speichern|Bibliothek(?:en)?|Folgen?|Staffel|gesehen|Suche|Wünsche|Seite|Stunde|Minuten?|Fehler|Gerät|Profil|Passwort|Konto)\b")

@fall("Englisch: alle Seiten und die Titelseite ohne deutsche Wörter")
def _(pg, srv):
    rein(pg, srv); zu(pg, "ich", "Alex")
    pg.select_option("[data-prefsprache]", "en-US"); expect(pg.locator("body")).to_contain_text("Sign Out")
    funde = {}
    try:
        def pruefen(wo):
            text = pg.evaluate("""() => { const w = document.body.cloneNode(true);
                w.querySelectorAll('option, .karte-titel, .poster, .mono, [lang], .wunsch-zeile, .clamp-1, .clamp-2, .clamp-3, .clamp-6, svg, #bio').forEach(x => x.remove());
                return [...w.querySelectorAll('h1,h2,h3,p,label,button,.t-caption,.t-body,.hint,.section-h,legend')].filter(x => !x.querySelector('p,h2,button,label')).map(x => x.textContent.trim().replace(/\\s+/g, ' ')) }""")
            for z in text:
                if len(DEUTSCH.findall(z)) >= 1 and not any(t in z for t in ("Hafen der", "Bergwacht", "Kommissar", "Als ein Unwetter", "Der Anfang", "Die ", "Das ", "Der ", "Ein ")):
                    funde.setdefault(z[:140], wo)
        for adr, _, en in SEITEN: zu(pg, adr, en or None); pruefen(adr)
        for adr, _ in VERWALTUNG: zu(pg, adr); pruefen(adr)
        zu(pg, "titel/" + film(srv, "Sonne über")); pruefen("Titelseite")
        zu(pg, "titel/" + film(srv, "Bergwacht", "series")); pruefen("Serie")
    finally:
        srv.anfrage("PATCH", "/me", {"prefs": {"sprache": ""}})
    assert not funde, "Deutsch auf der englischen Oberfläche: %s" % funde

for _name, _b, _h, _t in (("Desktop", 1280, 800, False), ("Handy", 390, 844, True)):
    def _gross(pg, srv, touch=_t):
        # Mit einer breiten Schrift, egal welche auf diesem Rechner voreingestellt ist.
        pg.add_init_script("addEventListener('DOMContentLoaded', () => { const s = new CSSStyleSheet(); s.replaceSync('* { font-family:\"DejaVu Sans\", Verdana, sans-serif !important }'); document.adoptedStyleSheets = [s]; })")
        # Wie „Sehr gross" in den Einstellungen von Chrome: Grundschrift 32 statt 16.
        pg.context.new_cdp_session(pg).send("Page.setFontSizes", {"fontSizes": {"standard": 32, "fixed": 26}})
        rein(pg, srv)
        assert pg.evaluate("getComputedStyle(document.documentElement).fontSize") == "32px", "grosse Schrift greift nicht"
        alle_seiten(pg, srv, verwaltung=not touch, titel=False)
        # Nichts Bedienbares ragt aus dem Bild (WCAG 1.4.4, 1.4.10).
        for adr in ("startseite", "titel/" + film(srv, "Sonne über"), "ich"):
            zu(pg, adr)
            raus = pg.evaluate("""() => [...document.querySelectorAll('main.page button, main.page a, main.page input, main.page select')].filter(e => { const r = e.getBoundingClientRect();
                return r.width && (r.right > innerWidth + 2 || r.left < -2) && !e.closest('.rail, .staffel-roll') }).map(e => (e.getAttribute('aria-label') || e.textContent || e.name).trim().slice(0, 50))""")
            assert not raus, "%s bei 200 %% Schrift ausserhalb: %s" % (adr, raus)
    fall("Schrift 200 %: alle Seiten, " + _name, breite=_b, hoehe=_h, touch=_t)(_gross)

# ------------------------------------------------------------- Titel, Listen, Suche, Wünsche

@fall("Titelseite: Merken, Favorit, Gesehen, Bewerten, wieder zurück; gefüllte Merkliste und Favoriten")
def _(pg, srv):
    rein(pg, srv)
    f = "titel/" + film(srv, "Nachtzug")
    zu(pg, f, "Nachtzug nach Lugano")
    pg.click("main [data-list=on]"); meldung(pg, "Zur Merkliste hinzugefügt"); expect(pg.locator("main [data-list=off], main [data-list]:not([data-list=on])").first).to_be_visible()
    pg.click("main [data-fav=on]"); meldung(pg, "Zu den Favoriten")
    pg.click("main [data-seen]"); meldung(pg, "Als gesehen markiert"); expect(pg.locator("main [data-unseen]")).to_be_visible()
    pg.click("main [data-rate='7']"); meldung(pg, "Bewertung gespeichert"); expect(pg.locator("main .stern--an")).to_have_count(7)
    zu(pg, "merkliste", "Merkliste"); expect(pg.locator(".poster:has-text('Nachtzug')")).to_have_count(1)
    pg.click(".segment [data-go=gesehen]"); expect(pg.locator(".poster:has-text('Nachtzug')")).to_have_count(1)
    zu(pg, "favoriten", "Favoriten"); expect(pg.locator(".poster:has-text('Nachtzug')")).to_have_count(1)
    pg.click("[data-favart=series]"); expect(pg.locator(".poster:has-text('Nachtzug')")).to_have_count(0)
    zu(pg, f)
    pg.click("main [data-list]"); meldung(pg, "Aus der Merkliste"); pg.click("main [data-fav]"); meldung(pg, "Aus den Favoriten")
    pg.click("main [data-unseen]"); meldung(pg, "Nicht mehr als gesehen"); pg.click("main [data-rate='0'], main [data-rate='7']"); ruhig(pg)
    zu(pg, "merkliste"); expect(pg.locator(".poster:has-text('Nachtzug')")).to_have_count(0)

@fall("Serie: Staffeln, Folge und Staffel gesehen, „bis hier“, fehlende Folgen wünschen")
def _(pg, srv):
    rein(pg, srv)
    s = film(srv, "Bergwacht", "series"); zu(pg, "titel/" + s, "Bergwacht")
    pg.locator("[data-season]").nth(0).click(); ruhig(pg)
    pg.locator("[data-folge-gesehen]").nth(2).click()
    expect(pg.locator("[data-vorherige-ja]")).to_be_visible(); pg.click("[data-vorherige-ja]"); meldung(pg, "bis hier")
    expect(pg.locator("[data-folge-gesehen][aria-pressed=true]")).to_have_count(3)
    pg.click("[data-staffel-gesehen]"); meldung(pg, "Staffel als gesehen"); expect(pg.locator("[data-folge-gesehen][aria-pressed=true]")).to_have_count(6)
    pg.click("[data-staffel-gesehen]"); meldung(pg, "nicht mehr"); expect(pg.locator("[data-folge-gesehen][aria-pressed=true]")).to_have_count(0)
    pg.locator("[data-season]").nth(1).click(); ruhig(pg)
    k = pg.locator("[data-folge-wunsch]")
    if k.count(): k.first.click(); ruhig(pg, 400)
    k = pg.locator("[data-fehlende-wuenschen]")
    if k.count():
        k.first.click(); pg.wait_for_timeout(400)
        if pg.locator("dialog.rueckfrage").count(): ja(pg)
        ruhig(pg, 400)

@fall("Listen: anlegen, füllen, ordnen, umbenennen, teilen, abspielen, löschen")
def _(pg, srv):
    rein(pg, srv); zu(pg, "listen", "Listen")
    pg.fill("#listeform input[name=name]", "Matrixabend „&<b>“"); pg.press("#listeform input[name=name]", "Enter")
    expect(pg.locator("main h1")).to_contain_text("Matrixabend „&<b>“")
    liste = pg.evaluate("location.hash").split("/")[-1]
    for t in ("Föhnsturm", "Alpenglühen", "Ein Sommer"):
        zu(pg, "titel/" + film(srv, t)); pg.click("main [data-zurliste]")
        pg.locator("[data-lpanel='%s']" % liste).click(); meldung(pg, "In die Liste gelegt"); pg.keyboard.press("Escape")
    zu(pg, "liste/" + liste); titel = lambda: pg.locator("main .orow .t-body.clamp-1").all_inner_texts()
    expect(pg.locator("[data-lweg]")).to_have_count(3); v = titel()
    pg.locator("[data-lrunter]").nth(0).click(); ruhig(pg); assert titel() == [v[1], v[0], v[2]], "Ordnen: %s" % titel()
    pg.locator("[data-lhoch]").nth(2).click(); ruhig(pg); assert titel() == [v[1], v[2], v[0]], "Ordnen: %s" % titel()
    for i in range(pg.locator("[data-lsw]").count()):
        k = pg.locator("[data-lsw]").nth(i); a = k.get_attribute("aria-checked"); k.click(); expect(pg.locator("[data-lsw]").nth(i)).not_to_have_attribute("aria-checked", a)
    pg.locator("[data-lweg]").last.click(); expect(pg.locator("[data-lweg]")).to_have_count(2)
    pg.click("[data-bearbeiten=liste]"); pg.fill("#listenameform input", "Umbenannt"); pg.press("#listenameform input", "Enter"); expect(pg.locator("main h1")).to_have_text("Umbenannt")
    pg.click("[data-liste-abspielen]"); pg.wait_for_selector(".player"); spielt(pg); expect(pg.locator(".player")).to_contain_text("Umbenannt")
    pg.keyboard.press("Escape"); expect(pg.locator(".player")).to_have_count(0); ruhig(pg)
    zu(pg, "liste/" + liste); pg.click("[data-liste-weg]"); ja(pg, "Löschen"); meldung(pg, "Liste gelöscht")

@fall("Suche: Treffer, Person, ohne Treffer, Verlauf, löschen")
def _(pg, srv):
    rein(pg, srv); zu(pg, "suche", "Suchen")
    pg.fill("#q", "Ring"); expect(pg.locator("#suchtreffer .poster").first).to_be_visible(); pg.locator("#suchtreffer .poster").first.click(); pg.wait_for_selector("h1.t-hero")
    pg.go_back(); expect(pg.locator("#q")).to_have_value("Ring")
    pg.fill("#q", "Keller"); expect(pg.locator("#suchtreffer")).to_contain_text("Anna Keller"); pg.press("#q", "Enter")
    pg.fill("#q", "gibtesnicht"); expect(pg.locator("#suchtreffer")).to_contain_text(re.compile("Nichts|Kein", re.I)); pg.press("#q", "Enter")
    pg.click("[data-clear]"); expect(pg.locator("[data-suchnochmal]")).to_have_count(3)
    pg.locator("[data-suchweg]").first.click(); expect(pg.locator("[data-suchnochmal]")).to_have_count(2)
    pg.locator("[data-suchnochmal]").first.click(); expect(pg.locator("#q")).to_have_value("Keller")
    pg.click("[data-clear]"); pg.click("[data-suchalleweg]"); expect(pg.locator("[data-suchnochmal]")).to_have_count(0)

@fall("Filme: Sortieren, Richtung, Genre, Buchstabe, Zurück an dieselbe Stelle")
def _(pg, srv):
    rein(pg, srv); zu(pg, "filme", "Filme"); t = lambda: pg.locator(".grid .karte-titel").all_inner_texts()
    auf = t(); pg.click("[data-sortrichtung]"); ruhig(pg, 300); assert t() == auf[::-1], "Richtung: %s" % t()
    pg.click("[data-sortrichtung]"); ruhig(pg, 300)
    for w in pg.locator("[data-sortwahl] option").evaluate_all("l => l.map(o => o.value)"):
        pg.select_option("[data-sortwahl]", w); ruhig(pg, 200); assert len(t()) == len(auf), "Sortierung %s verliert Titel" % w
        if pg.locator("[data-sortmischen]").count(): pg.click("[data-sortmischen]"); ruhig(pg, 200)
    pg.select_option("[data-sortwahl]", index=0); ruhig(pg, 200)
    pg.locator("[data-filter=Thriller]").click(); ruhig(pg, 200); assert 0 < len(t()) < len(auf), "Genre filtert nicht"
    pg.locator(".grid .poster").first.click(); pg.wait_for_selector("h1.t-hero"); pg.go_back(); pg.wait_for_selector(".grid .poster"); expect(pg.locator("[data-filter=Thriller]")).to_have_attribute("aria-pressed", "true")
    pg.locator("[data-filter=Alle]").click(); ruhig(pg, 200); pg.locator("[data-buchstabe=N]").click(); ruhig(pg, 200); assert all(x.startswith("N") for x in t()) and t(), "Buchstabe: %s" % t()

@fall("Filme: Nachladen scheitert, „Nochmal versuchen“, und lädt auch auf einem hohen Bildschirm bis zum Ende")
def _(pg, srv):
    rein(pg, srv)
    # Der Server liefert hier seine Filme in Seiten zu drei; die zweite scheitert einmal.
    pg.meldungen.erlaubt = ("status of 500",)
    kaputt = [1]
    def seiten(r):
        q = dict(urllib.parse.parse_qsl(urllib.parse.urlsplit(r.request.url).query))
        ab = int(q.get("offset") or 0)
        if ab == 3 and kaputt:
            kaputt.pop()
            return r.fulfill(status=500, json={"error": "Die Platte schläft."})
        a = r.fetch(url=re.sub(r"([?&]offset=)\d+", r"\g<1>0", r.request.url)).json()
        alle = a["items"]
        r.fulfill(json={**a, "items": alle[ab:ab + 3], "offset": ab, "weiter": ab + 3 < len(alle)})
    pg.route(re.compile(r"/api/v1/items\?.*kind=movie"), seiten)
    zu(pg, "filme")
    unten = pg.locator("#mehr")
    expect(unten).to_contain_text("Die Platte schläft.")
    expect(unten.locator(".spin")).to_have_count(0)
    unten.get_by_role("button", name="Nochmal versuchen").click()
    expect(unten).to_have_count(0)
    gesamt = len(srv.liste("/items?kind=movie&limit=500"))
    expect(pg.locator("#raster > *")).to_have_count(gesamt)
    pg.unroute_all(behavior="ignoreErrors")

@fall("Wünsche: Vorschlag, freier Text, Fenster, löschen; Verwaltung setzt den Stand")
def _(pg, srv):
    kid, tok = srv.profil("Matrix Wun")
    w = pg.context.browser.new_context(viewport={"width": 390, "height": 844}, has_touch=True, is_mobile=True); h = seite_neu(None, ctx=w)
    rein(h, srv, "Matrix Wun", OB.PIN); zu(h, "wuensche", "Wünsche")
    h.locator("#wishform input").click(); h.keyboard.type("Wintersonne", delay=15); h.wait_for_selector("#wishform [data-wv='0']"); h.locator("#wishform [data-wv='0']").click()
    expect(h.locator("[data-wunschgruppe^='meine|']:has-text('Wintersonne')")).to_be_visible()
    h.locator("#wishform input").fill("Freier Wunsch <b>&"); h.locator("#wishform button[type=submit], #wishform .btn").last.click(); ruhig(h, 500)
    expect(h.locator("[data-wunschgruppe^='meine|']:has-text('Freier Wunsch <b>&')")).to_be_visible()
    rein(pg, srv); zu(pg, "verwaltung/wuensche", "Wünsche")
    zeile = pg.locator("[data-wunschgruppe]:has-text('Freier Wunsch')"); expect(zeile).to_be_visible(); zeile.click()
    d = pg.locator("dialog.wunsch-fenster"); expect(d).to_be_visible(); expect(d).to_contain_text("Matrix Wun")
    d.locator("[data-wunschstand], [data-wunsch-status], button:has-text('In Arbeit')").first.click(); ruhig(pg, 500)
    while pg.locator("dialog[open]").count(): pg.keyboard.press("Escape"); pg.wait_for_timeout(150)
    h.reload(); h.wait_for_selector("main.page"); zu(h, "wuensche"); expect(h.locator("[data-wunschgruppe^='meine|']:has-text('Freier Wunsch')")).to_contain_text("in Arbeit", ignore_case=True)
    # Löschen lässt sich nur, was noch offen ist.
    g = h.locator("[data-wunschgruppe^='meine|']:has-text('Wintersonne')"); g.click(); h.locator("dialog.wunsch-fenster [data-wunsch-weg]").first.click(); ja(h); expect(g).to_have_count(0)
    assert not h.meldungen, h.meldungen
    w.close()

@fall("Filmreihe umbenennen, auflösen, zurückholen; fehlenden Teil wünschen")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 409",)
    rein(pg, srv); r = srv.liste("/collections")[0]["id"]; zu(pg, "filmreihe/" + r)
    alt = pg.locator("main h1").inner_text()
    for name in ("Neue Reihe", alt):
        pg.click("[data-bearbeiten=reihe]"); pg.fill("#reiheform input[name=name]", name); pg.press("#reiheform input[name=name]", "Enter"); expect(pg.locator("main h1")).to_have_text(name)
    if pg.locator("[data-fehlend-info]").count(): pg.locator("[data-fehlend-info]").click(); expect(pg.locator("dialog[open]")).to_be_visible(); pg.wait_for_timeout(300); pg.keyboard.press("Escape"); expect(pg.locator("dialog[open]")).to_have_count(0)
    k = pg.locator("main [data-fehlend-wunsch]").first
    if k.count() and k.is_enabled(): k.click(); ruhig(pg, 400)
    pg.click("[data-reihe-aufloesen]"); ja(pg, "Auflösen"); meldung(pg, "Reihe aufgelöst")
    zu(pg, "verwaltung/aufraeumen", "Aufräumen"); pg.locator("[data-reihe-zurueck]").click(); meldung(pg, "Reihe wiederhergestellt")
    zu(pg, "filmreihen"); expect(pg.locator("main")).to_contain_text(alt)

@fall("Startseite: Weiterschauen spielt gleich, ausblenden und Rückgängig")
def _(pg, srv):
    kid, tok = srv.profil("Matrix Wei", libraries=[l["id"] for l in srv.anfrage("GET", "/admin/libraries")])
    srv.anfrage("POST", "/items/%s/progress" % film(srv, "Föhnsturm"), {"positionMs": 1200000, "durationMs": 6000000}, token=tok)
    rein(pg, srv, "Matrix Wei", OB.PIN)
    k = pg.locator(".weiter-huelle:has-text('Föhnsturm')"); expect(k).to_be_visible()
    pg.locator("[data-weiter-aus]").first.click(); meldung(pg, "entfernt"); expect(pg.locator(".weiter-huelle:has-text('Föhnsturm')")).to_have_count(0)
    pg.locator(".toast-knopf").click(); expect(k).to_be_visible()
    k.locator("[data-play]").click(); pg.wait_for_selector(".player"); spielt(pg); pg.keyboard.press("Escape"); expect(pg.locator(".player")).to_have_count(0)

# ------------------------------------------------------------- Player

@fall("Player: Pause, Spulen, Lautstärke, Tempo, Spuren, Qualität, Vollbild, nächste Folge, Stand")
def _(pg, srv):
    rein(pg, srv); s = film(srv, "Kommissar", "series"); zu(pg, "titel/" + s)
    pg.locator("[data-serie-play]").first.click(); pg.wait_for_selector(".player"); spielt(pg, 1)
    maus = lambda: (pg.mouse.move(600, 420), pg.mouse.move(640, 430))
    V = lambda a: pg.evaluate("(() => { const v = document.querySelector('#v'); return %s })()" % a)
    stelle = lambda: V("Number(new URL(v.src).searchParams.get('t') || 0) + v.currentTime")
    maus(); pg.click("[data-toggle]"); pg.wait_for_function("() => document.querySelector('#v').paused")
    a = stelle(); pg.keyboard.press("l"); pg.wait_for_timeout(1500); assert stelle() > a + 5, "10 s vor: %s → %s" % (a, stelle())  # umgepackt: ab dem Schlüsselbild davor
    pg.keyboard.press("j"); pg.wait_for_timeout(1500); assert stelle() < a + 4, "10 s zurück"
    pg.keyboard.press("k"); spielt(pg, 0.2)
    pg.keyboard.press("m"); assert V("v.muted"), "stumm"; pg.keyboard.press("m"); assert not V("v.muted")
    pg.keyboard.press("ArrowDown"); assert V("v.volume") < 1, "leiser"
    for was in ("tempo", "untertitel", "ton", "qualitaet"):
        maus(); pg.click("[data-spuren=%s]" % was); expect(pg.locator(".spuren")).to_be_visible()
        eintraege = pg.locator(".spuren button"); assert eintraege.count() >= 2, was + ": leeres Menü"
        eintraege.nth(1).click(); pg.wait_for_timeout(900)
        if pg.locator(".spuren").is_visible(): pg.keyboard.press("Escape")
        assert pg.locator(".player").count(), was + " schliesst den Player"
    pg.wait_for_function("() => { const v = document.querySelector('#v'); return v && v.readyState >= 2 }", timeout=20000)
    pg.keyboard.press("f"); pg.wait_for_function("() => !!document.fullscreenElement"); pg.keyboard.press("f"); pg.wait_for_function("() => !document.fullscreenElement")
    maus(); pg.click("[data-naechste-folge]"); expect(pg.locator(".player")).to_contain_text("Folge 2"); spielt(pg, 1)
    pg.keyboard.press("Escape"); expect(pg.locator(".player")).to_have_count(0); ruhig(pg, 400)
    zu(pg, "startseite"); expect(pg.locator(".weiter-huelle:has-text('Kommissar')")).to_be_visible()

@fall("Player: schnell hintereinander spulen, dabei Abspielen drücken")
def _(pg, srv):
    rein(pg, srv); zu(pg, "titel/" + film(srv, "Sonne über")); pg.locator("main [data-play][data-from='0']").first.click(); pg.wait_for_selector(".player"); spielt(pg, 2)
    # Antwort auf /seek verzögert (im Browser selbst), wie unterwegs: Der letzte Sprung zählt, nicht die letzte Antwort.
    pg.evaluate("""() => { const f = window.fetch; let n = 0; window.fetch = (...a) => String(a[0]).includes('/seek?') ? new Promise(r => setTimeout(() => r(f(...a)), n++ ? 100 : 900)) : f(...a) }""")
    pg.keyboard.press("k"); pg.keyboard.press("l"); pg.wait_for_timeout(60); pg.keyboard.press("j"); pg.wait_for_timeout(60); pg.keyboard.press("k")
    pg.wait_for_timeout(2500); s = pg.evaluate("(() => { const v = document.querySelector('#v'); return [Number(new URL(v.src).searchParams.get('t') || 0) + v.currentTime, v.paused] })()")
    assert not s[1], "„Abspielen“ während des Spulens ging verloren"
    assert s[0] < 10, "Der frühere Sprung hat den letzten überholt (Stelle %.1f s)" % s[0]

@fall("Player: Server fällt mitten im Film aus und kommt wieder; Stand geht nach")
def _(pg, srv):
    pg.meldungen.erlaubt = ("Failed to load resource", "ERR_")
    rein(pg, srv); f = film(srv, "Die Brücke"); zu(pg, "titel/" + f)
    pg.locator("main [data-play]").first.click(); pg.wait_for_selector(".player"); spielt(pg, 2)
    srv.anhalten(); pg.wait_for_timeout(1500); pg.mouse.move(600, 400); pg.keyboard.press("Escape"); pg.wait_for_timeout(1500)
    assert pg.evaluate("localStorage.getItem('lumen.ausgang')"), "Stand liegt nicht im Browser bereit"
    srv.starten(); pg.goto(srv.url); pg.wait_for_selector(".hero"); ruhig(pg, 1500)
    assert srv.anfrage("GET", "/items/" + f)["item"].get("resumeMs", 0) > 1000, "Stand nicht nachgereicht"
    assert not pg.evaluate("localStorage.getItem('lumen.ausgang')"), "Ausgang nicht geleert"

# ------------------------------------------------------------- nur Tastatur

@fall("Nur Tastatur: anmelden, Film finden, abspielen, schliessen; Fokus sichtbar und nie verloren")
def _(pg, srv):
    pg.goto(srv.url); pg.wait_for_selector("[data-pick]")
    def bis(sel, taste="Tab", hoechstens=90):
        for _ in range(hoechstens):
            pg.keyboard.press(taste)
            if pg.evaluate("s => !!document.activeElement?.matches(s)", sel):
                rahmen = pg.evaluate("(() => { for (let e = document.activeElement, n = 0; e && n < 4; e = e.parentElement, n++) { const s = getComputedStyle(e); if ((s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0) || s.boxShadow !== 'none') return true } return [...document.activeElement.querySelectorAll('*')].some(c => { const s = getComputedStyle(c); return (s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0) || /0px 0px 0px [23]px/.test(s.boxShadow) }) })()")
                assert rahmen, "Kein sichtbarer Fokus auf " + sel
                return
        raise AssertionError("Mit %s nicht erreichbar: %s" % (taste, sel))
    alex = pg.locator("[data-pick]:has-text('Alex')").get_attribute("data-pick")
    bis("[data-pick='%s']" % alex); pg.keyboard.press("Enter"); pg.wait_for_selector("input[name=secret]")
    assert pg.evaluate("document.activeElement.name") == "secret", "Fokus nicht im Passwortfeld"
    pg.keyboard.type(OB.PASSWORT); pg.keyboard.press("Enter"); pg.wait_for_selector(".hero"); ruhig(pg)
    pg.reload(); pg.wait_for_selector(".hero"); ruhig(pg)
    bis(".sidebar [data-go=movies]"); pg.keyboard.press("Enter"); expect(pg.locator("main h1")).to_contain_text("Filme"); ruhig(pg)
    bis(".grid [data-go=detail]"); pg.keyboard.press("Enter"); pg.wait_for_selector("h1.t-hero"); ruhig(pg)
    assert pg.evaluate("document.activeElement !== document.body"), "Fokus nach dem Seitenwechsel verloren"
    bis("main [data-mehrmenue]"); pg.keyboard.press("Enter"); pg.wait_for_timeout(200); pg.keyboard.press("Escape"); assert pg.evaluate("!!document.activeElement.closest('[data-mehrmenue]')"), "Esc im Menü verliert den Fokus"
    bis("main [data-zurliste]", "Shift+Tab"); pg.keyboard.press("Enter"); pg.wait_for_selector("dialog[open]")
    for _ in range(12):
        pg.keyboard.press("Tab"); assert pg.evaluate("!!document.activeElement.closest('dialog') || document.activeElement === document.body"), "Tab verlässt das Fenster"
    pg.keyboard.press("Escape"); expect(pg.locator("dialog[open]")).to_have_count(0); assert pg.evaluate("!!document.activeElement.closest('[data-zurliste]')"), "Fokus nach dem Fenster nicht zurück"
    bis("main [data-play]", "Shift+Tab"); pg.keyboard.press("Enter"); pg.wait_for_selector(".player"); spielt(pg)
    bis("[data-spuren=untertitel]"); pg.keyboard.press("Enter"); pg.wait_for_selector(".spuren"); assert pg.evaluate("!!document.activeElement.closest('.spuren')"), "Fokus nicht im Menü"
    pg.keyboard.press("ArrowDown"); pg.keyboard.press("Enter"); pg.wait_for_timeout(500)
    if pg.locator(".spuren").is_visible(): pg.keyboard.press("Escape"); expect(pg.locator(".spuren")).to_be_hidden()
    pg.keyboard.press("Escape"); expect(pg.locator(".player")).to_have_count(0); ruhig(pg, 300); assert pg.evaluate("document.activeElement?.matches('[data-play]')"), "Fokus nach dem Film: " + pg.evaluate("document.activeElement.outerHTML.slice(0, 120)")

# ------------------------------------------------------------- Verwaltung

def frei(pg):
    """Verlangt die Verwaltung hier noch einmal den Code? Dann eingeben."""
    f = pg.locator("#adminunlock input[name=code], dialog input[name=code][type=password]")
    try: f.first.wait_for(state="visible", timeout=1500)
    except Exception: return
    f.first.fill(OB.PASSWORT); f.first.press("Enter"); ruhig(pg, 300)

@fall("Verwaltung: Bibliothek über Ordnerwahl anlegen, prüfen, Takt, löschen")
def _(pg, srv):
    ordner = os.path.dirname(srv.umgebung["BOBCINE_DATA"]) + "/medien/zusatz mit Ümläut & <b>"
    os.makedirs(ordner, exist_ok=True)
    quelle = os.path.dirname(srv.umgebung["BOBCINE_DATA"]) + "/roh/muster.mkv"
    subprocess.run(["ffmpeg", "-v", "error", "-y", "-stream_loop", "6", "-i", quelle, "-map", "0:v", "-map", "0:a", "-c", "copy", ordner + "/Langer Abend (2017).mkv"], check=True)
    pg.meldungen.erlaubt = ("status of 4",)
    rein(pg, srv); zu(pg, "verwaltung/bibliotheken", "Bibliotheken")
    pg.click("[data-browse]"); expect(pg.locator("#bibwaehler [data-into]").first).to_be_visible()
    # Der Wähler beginnt bei den freigegebenen Ordnern dieses Rechners; der
    # erste führt hier zum Ordner der Testdaten.
    pg.evaluate("o => { document.querySelector('#bibwaehler [data-into]:not(.btn)').dataset.into = o }", os.path.dirname(ordner))
    pg.locator("#bibwaehler [data-into]:not(.btn)").first.click(); ruhig(pg)
    pg.locator("#bibwaehler [data-into]:not(.btn)").filter(has_text="Ümläut & <b>").click(); ruhig(pg)
    expect(pg.locator("#bibwaehler")).to_contain_text("liegt eine Videodatei")
    pg.click("#bibwaehler [data-take]"); assert pg.input_value("#lpath") == ordner, pg.input_value("#lpath")
    assert pg.input_value("#lname"), "kein Name vorgeschlagen"
    pg.fill("#lname", "Zusatz <i>"); pg.click("#libform button.btn-primary"); meldung(pg, "Angelegt")
    zeile = pg.locator("[data-lib]:has-text('Zusatz <i>')"); expect(zeile).to_contain_text("1 ", timeout=30_000)
    # Derselbe Ordner noch einmal: klare Absage.
    pg.fill("#lname", "Doppelt"); pg.fill("#lpath", ordner); pg.click("#libform button.btn-primary"); meldung(pg, "gehört schon")
    zeile.locator("select[data-takt]").select_option(index=1); ruhig(pg, 300)
    zeile.locator("[data-scan]").click(); ruhig(pg, 500)
    pg.locator("[data-metaneu]:not([data-metaneu=''])").last.click(); ja(pg, "Neu laden"); ruhig(pg, 300)
    # Mit dem langen Film: „Weiterschauen" beginnt an der gemerkten Stelle.
    f = film(srv, "Langer Abend"); srv.anfrage("POST", "/items/%s/progress" % f, {"positionMs": 90000, "durationMs": 210000})
    zu(pg, "startseite"); pg.locator(".weiter-huelle:has-text('Langer Abend') [data-play]").click(); pg.wait_for_selector(".player"); spielt(pg)
    s = pg.evaluate("(() => { const v = document.querySelector('#v'); return Number(new URL(v.src).searchParams.get('t') || 0) + v.currentTime })()")
    assert 85 < s < 110, "Weiterschauen beginnt bei %.1f statt 90 s" % s
    pg.keyboard.press("Escape"); expect(pg.locator(".player")).to_have_count(0)
    zu(pg, "verwaltung/bibliotheken"); zeile.locator("[data-del]").click(); ja(pg, "Löschen"); meldung(pg, "Bibliothek gelöscht")
    expect(zeile).to_have_count(0); assert os.path.exists(ordner + "/Langer Abend (2017).mkv"), "Datei gelöscht!"

@fall("Verwaltung: Gruppe anlegen, bearbeiten, zuordnen, auflösen — mit Bestätigung")
def _(pg, srv):
    srv.profil("Matrix Gru")
    pg.meldungen.erlaubt = ("status of 4(28|03)",)
    rein(pg, srv); zu(pg, "verwaltung/gruppen", "Gruppen")
    pg.fill("#gname", "Gäste & <Co>"); pg.locator("[data-zahl-schritt='1']").first.click(); assert pg.input_value("#gstreams") == "3", "Plus-Knopf"
    pg.select_option("#gage", "12"); pg.click("#grpform button[type=submit]")
    # Abbrechen geht, danach steht alles noch da.
    expect(pg.locator("dialog input[name=code]")).to_be_visible(); pg.locator("dialog button[value=ab]").click(); assert pg.input_value("#gname") == "Gäste & <Co>"
    pg.click("#grpform button[type=submit]"); code(pg, "falsch-falsch"); code(pg); meldung(pg, "Gespeichert")
    z = pg.locator(".orow:has-text('Gäste & <Co>')"); expect(z).to_contain_text("höchstens 3")
    pg.locator("label.row:has-text('Matrix Gru') [data-grpacc]").select_option(label="Gäste & <Co>"); code(pg); meldung(pg, "Zugeordnet"); expect(z).to_contain_text("1 ")
    z.locator("[data-grpedit]").click(); expect(pg.locator("#gname")).to_be_focused(); assert pg.input_value("#gage") == "12"
    for b in pg.locator("#grpform input[name=lib]").all(): b.uncheck()
    pg.click("#grpform button[type=submit]"); ja(pg, "Speichern"); code(pg); meldung(pg, "Gespeichert"); expect(z).to_contain_text("0 Bibliotheken")
    z.locator("[data-grpdel]").click(); ja(pg, "Auflösen"); code(pg); meldung(pg, "Gruppe aufgelöst"); expect(z).to_have_count(0)

@fall("Verwaltung: Einladung für jemanden ausserhalb – eine Nachricht, kein Link vor die Zertifikatswarnung")
def _(pg, srv):
    rein(pg, srv); name = "kino.example.org:%d" % urllib.parse.urlparse(srv.url).port
    try:
        srv.anfrage("PUT", "/admin/remote/direkt", {"an": True, "name": name}, bestaetigt=True)
        zu(pg, "verwaltung/konten", "Konten und Rechte"); pg.click("#inviteform button[type=submit]"); expect(pg.locator("#einladungstext")).to_be_visible()
        text = pg.input_value("#einladungstext"); link = re.search(r"^bobcine://verbinden\?\S+$", text, re.M)
        assert link and "Einladung einfügen" in text, text
        q = urllib.parse.parse_qs(link.group(0).split("?", 1)[1]); code = q["einladung"][0]
        assert q["adresse"] == ["https://" + name] and len(q["zertifikat"][0]) == 64 and len(q["kennung"][0]) == 24, q
        expect(pg.locator(".einl-qr img")).to_be_visible(); assert name + "/?einladung" not in pg.content(), "der Browser landete vor der Warnung"
        # Teilen, wo das Gerät es kann, sonst kopieren.
        pg.evaluate("""() => { window.__geteilt = ''; navigator.share = async d => { window.__geteilt = d.text; };
            Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async t => { window.__kopiert = t; } } }); }""")
        pg.click("#inviteform button[type=submit]"); pg.locator("[data-teilen]").click(); assert "bobcine://verbinden?" in pg.evaluate("() => window.__geteilt")
        pg.locator(".einl [data-kopieren]").click(); meldung(pg, "Nachricht kopiert"); assert pg.evaluate("() => window.__kopiert === window.__geteilt"); breite_ok(pg, "Einladung für aussen")
        pg.locator(".einl-heim summary").click(); expect(pg.locator("#einladungslink")).to_be_visible(); assert pg.input_value("#einladungslink").startswith(srv.url + "?einladung=")
        assert code not in json.dumps(srv.anfrage("GET", "/admin/invites")), "der Code gehört nicht in die Liste"
    finally:
        srv.anfrage("PUT", "/admin/remote/direkt", {"an": False, "name": ""}, bestaetigt=True)

@fall("Verwaltung: Einladung Kind, Grenzen, Bildschirmzeit, Rolle, PIN zurücksetzen, Profil entfernen")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 4",)
    srv.profil("Matrix Kon")
    rein(pg, srv); zu(pg, "verwaltung/konten", "Konten und Rechte")
    pg.locator("#inviteform input[value=kind]").check(force=True); expect(pg.locator("[data-einladung-alter]")).to_be_visible(); pg.select_option("#ialter", "6")
    pg.click("#inviteform button[type=submit]"); expect(pg.locator("#einladungslink")).to_be_visible(); meldung(pg, "Kinderprofil")
    link = pg.input_value("#einladungslink"); assert link.startswith(srv.url + "?einladung="), link
    expect(pg.locator("#offene-einladungen")).to_contain_text("Kind"); n = pg.locator("[data-einladung-weg]").count(); pg.locator("[data-einladung-weg]").first.click(); ja(pg, "Zurückziehen"); meldung(pg, "zurückgezogen"); expect(pg.locator("[data-einladung-weg]")).to_have_count(n - 1)
    z = pg.locator(".konto-zeile:has(.t-body:text-is('Matrix Kon'))")
    # Nach dem Speichern lädt die Seite im Hintergrund nach: erst dann das nächste Menü.
    menue = lambda a: (ruhig(pg), z.locator("[data-mehrmenue]").click(), z.locator("[data-%s]" % a).click())
    menue("grenzen"); d = pg.locator("dialog.fenster"); expect(d).to_be_visible()
    d.locator("[data-grenzen-kind]").check(force=True); d.locator("[name=maxAge]").select_option("6")
    for b in d.locator("[name=lib]").all(): b.check(force=True)
    d.locator(".btn-primary").click(); code(pg); expect(d).to_have_count(0); expect(z).to_contain_text("Kinderprofil")
    menue("bildschirmzeit"); d.locator("[name=aktiv]").check(force=True); d.locator("[name=schultage-min]").fill("60"); d.locator("[name=wochenende-min]").fill("60")
    d.locator(".btn-primary").click(); code(pg); expect(d).to_have_count(0); expect(z).to_contain_text("von 60 Min.")
    menue("bildschirmzeit"); d.locator("[data-bz-mehr='30']").click(); code(pg) if pg.locator("dialog input[name=code][type=password]").count() else None; expect(d).to_contain_text("30 Minuten mehr"); d.locator("[data-bz-zurueck]").click(); expect(d).to_contain_text("Zurückgenommen"); pg.keyboard.press("Escape")
    menue("pinreset"); ja(pg, "Zurücksetzen"); frei(pg); m = pg.locator("dialog[open]"); expect(m).to_contain_text("Einmal-Code"); einmal = re.search(r"\d{4,}|[A-Z0-9]{4,}(?:-[A-Z0-9]{4,})*", m.locator(".t-body, p").last.inner_text()).group(0); pg.keyboard.press("Escape")
    # Anmelden mit dem Einmal-Code: eigene PIN festlegen.
    h = seite_neu(pg.context.browser); h.goto(srv.url); h.locator("[data-pick]:has-text('Matrix Kon')").click(); h.fill("input[name=secret]", einmal); h.press("input[name=secret]", "Enter")
    e = h.locator("dialog[open] input[type=password]"); expect(e.first).to_be_visible()
    for i in range(e.count()): e.nth(i).fill("7531")
    h.locator("dialog[open] button").last.click(); h.wait_for_selector("main.page"); h.context.close()
    zu(pg, "verwaltung/konten"); srv.profil("Matrix Rol"); zu(pg, "verwaltung/konten"); r = pg.locator(".konto-zeile:has(.t-body:text-is('Matrix Rol'))")
    r.locator("[data-rolle]").select_option("verwalten"); code(pg); meldung(pg, "Verwaltet jetzt mit"); r.locator("[data-rolle]").select_option("schauen"); code(pg); meldung(pg, "Nur noch schauen")
    for name in ("Matrix Rol", "Matrix Kon"):
        q = pg.locator(".konto-zeile:has(.t-body:text-is('%s'))" % name); q.locator("[data-mehrmenue]").click(); q.locator("[data-kontoweg]").click(); ja(pg, "Entfernen"); code(pg); meldung(pg, "ist entfernt"); expect(q).to_have_count(0)

@fall("Verwaltung: Sperre mit PIN setzen, entsperren, sperren, wieder aufheben; Authenticator-QR")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 4",)
    rein(pg, srv); zu(pg, "verwaltung/sperre", "Verwaltungssperre")
    pg.locator("#lockform input[value=totp]").check(force=True); pg.click("[data-totpqr]"); expect(pg.locator("#totpbox img")).to_be_visible(); pg.fill("#lcode", "000000"); pg.click("#lockform button.btn-primary"); frei(pg); meldung(pg, re.compile("Code|stimmt", re.I))
    pg.locator("#lockform input[value=pin]").check(force=True); pg.fill("#lsecret", "9753"); pg.click("#lockform button.btn-primary"); frei(pg); meldung(pg, "Sperre gesetzt")
    pg.locator("[data-relock]").first.click(); meldung(pg, "Verwaltung gesperrt")
    pg.evaluate("location.hash = '#/verwaltung/konten'"); expect(pg.locator("#adminunlock")).to_be_visible()
    pg.fill("#adminunlock input[name=code]", "1111"); pg.press("#adminunlock input[name=code]", "Enter"); expect(pg.locator(".err")).to_contain_text(re.compile("falsch|stimmt nicht", re.I))
    pg.fill("#adminunlock input[name=code]", "9753"); pg.press("#adminunlock input[name=code]", "Enter"); expect(pg.locator("main h1")).to_contain_text("Konten")
    zu(pg, "verwaltung/sperre"); pg.locator("#lockform input[value=none]").check(force=True); pg.click("#lockform button.btn-primary"); f = pg.locator("dialog input[name=code][type=password]")
    if f.count() or pg.wait_for_timeout(800) or f.count(): f.fill("9753"); f.press("Enter")
    meldung(pg, "Keine Sperre mehr")

@fall("Verwaltung: Servername, Sprache des Servers, eigene Adresse, Poster-Schlüssel, Umwandeln")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 4", "kino.example", "ERR_NAME")
    rein(pg, srv); zu(pg, "verwaltung", "Verwaltung")
    pg.fill("#servernameform input[name=name]", "Heim & <b>Kino</b>"); pg.press("#servernameform input[name=name]", "Enter"); meldung(pg, "Heim & <b>Kino</b>")
    pg.locator("[data-uw-andere] > summary").click()  # „Andere Wege" ist zusammengeklappt
    pg.fill("#aussenform input[name=adresse]", "ftp://quatsch"); pg.press("#aussenform input[name=adresse]", "Enter"); frei(pg); expect(pg.locator(".toast").first).to_be_visible()
    pg.fill("#aussenform input[name=adresse]", "https://kino.example.org"); pg.press("#aussenform input[name=adresse]", "Enter"); frei(pg); expect(pg.locator("[data-aussen-entfernen]")).to_be_visible()
    pg.locator("[data-aussen-entfernen]").click(); pg.locator("dialog[open] button[value=ok]").click(); frei(pg); expect(pg.locator("[data-aussen-entfernen]")).to_have_count(0)
    pg.select_option("[data-serversprache]", "de-DE"); meldung(pg, "Sprache des Servers"); ruhig(pg); pg.select_option("[data-serversprache]", "de-CH"); ruhig(pg, 300)
    k = pg.locator("[data-zusammen-schalter]"); a = k.get_attribute("aria-checked"); k.click(); expect(k).not_to_have_attribute("aria-checked", a); k.click(); expect(k).to_have_attribute("aria-checked", a)
    zu(pg, "verwaltung/metadaten"); pg.click("#metaform button.btn-primary"); frei(pg); meldung(pg, "Gespeichert"); pg.click("[data-resolve]"); meldung(pg, "Metadaten werden geholt")
    pg.click("[data-fk-ut-verwaltung]"); expect(pg.locator("dialog.fenster")).to_be_visible(); pg.keyboard.press("Escape")
    zu(pg, "verwaltung/umwandeln")
    for s in pg.locator("#umwandlungform [data-sw]").all(): s.click()
    pg.click("#umwandlungform button.btn-primary"); meldung(pg, "Gespeichert")
    for s in pg.locator("#umwandlungform [data-sw]").all(): s.click()
    pg.click("#umwandlungform button.btn-primary"); meldung(pg, "Gespeichert"); pg.click("[data-hwpruefen]"); meldung(pg, "Hardware wird geprüft")

def uw(pg, ampel, titel=None, an=True):
    """Der Abschnitt „Von unterwegs schauen": Ampel, Titel und Schalter."""
    expect(pg.locator(f"#uw-gruppe [data-ampel={ampel}]")).to_be_visible(timeout=40000)
    expect(pg.locator("[data-uw-schalter]")).to_have_attribute("aria-checked", "true" if an else "false")
    if titel: expect(pg.locator("#uw-gruppe .uw-titel")).to_have_text(titel)

@fall("Verwaltung: Von unterwegs schauen — Schalter, Name, Testcode, Andere Wege")
def _(pg, srv):
    # Der echte Server. Er hört hier nur auf 127.0.0.1 und fragt darum keinen
    # Router; 203.0.113.7 gibt es nicht (RFC 5737).
    pg.meldungen.erlaubt = ("status of 4",)
    rein(pg, srv); zu(pg, "verwaltung", "Verwaltung"); uw(pg, "aus", an=False)
    expect(pg.locator("#uwform")).to_have_count(0)
    pg.click("[data-uw-schalter]"); frei(pg); uw(pg, "rot", "Es fehlt noch ein Name")
    expect(pg.locator("#uw-gruppe .uw-schritt")).to_contain_text("DDNS"); expect(pg.locator("[data-uw-pruefen]")).to_have_count(0)
    pg.fill("#uwname", "kein name/pfad"); pg.press("#uwname", "Enter"); frei(pg); meldung(pg, "Diesen Namen versteht Bobcine nicht"); uw(pg, "rot")
    pg.fill("#uwname", "203.0.113.7"); pg.press("#uwname", "Enter"); frei(pg); uw(pg, "gelb", "Noch nicht von aussen gesehen")
    assert srv.anfrage("GET", "/admin/remote/adresse")["adresse"] == "https://203.0.113.7:" + srv.url.rstrip("/").rsplit(":", 1)[1]
    expect(pg.locator("#uwname")).to_have_value("203.0.113.7:" + srv.url.rstrip("/").rsplit(":", 1)[1])
    assert pg.locator("#uw-gruppe .uw-code img").evaluate("b => b.complete && b.naturalWidth") > 100, "kein lesbarer Testcode"
    expect(pg.locator("#uw-gruppe .uw-code")).to_contain_text("weiterleiten")
    # Die Testseite selbst: von hier aus ist man noch zu Hause, die Ampel sagt es.
    link = srv.anfrage("GET", "/admin/remote")["direkt"]["test"]["link"]
    with urllib.request.urlopen(srv.url.rstrip("/") + link[link.index("/von-unterwegs/"):]) as r: assert "noch zu Hause" in r.read().decode()
    expect(pg.locator("#uw-gruppe")).to_contain_text("noch im WLAN", timeout=10000)
    pg.click("[data-uw-pruefen]"); expect(pg.locator("[data-ampel=laeuft]")).to_be_visible(); expect(pg.locator("[data-uw-schalter]")).to_be_disabled(); uw(pg, "gelb")
    # „Andere Wege" bleibt offen, auch wenn sich der Abschnitt neu zeichnet.
    expect(pg.locator("#aussenform")).to_be_hidden(); pg.locator("[data-uw-andere] > summary").click(); expect(pg.locator("#aussenform")).to_be_visible()
    pg.click("[data-uw-schalter]"); pg.locator("dialog[open] button[value=ok]").click(); frei(pg); uw(pg, "aus", an=False)
    expect(pg.locator("#aussenform")).to_be_visible(); assert srv.anfrage("GET", "/hello")["adressenAussen"] == [], "ausgeschaltet, aber /hello nennt noch Adressen"
    pg.locator("[data-aussen-entfernen]").click(); pg.locator("dialog[open] button[value=ok]").click(); frei(pg); expect(pg.locator("[data-aussen-entfernen]")).to_have_count(0)

@fall("Verwaltung: Von unterwegs schauen — alle Farben der Ampel, grün von selbst")
def _(pg, srv):
    # Was nur im echten Internet entsteht, kommt hier vom Testskript.
    stand = {}
    def antwort(r):
        o = r.fetch(); d = o.json(); d["direkt"] = dict({"an": True, "name": "kino.example:8097"}, **stand); r.fulfill(response=o, body=json.dumps(d))
    pg.route("**/api/v1/admin/remote", antwort)
    bild = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
    def setzen(**k): stand.clear(); stand.update(k)
    setzen(ampel="rot", titel="Der Router lässt noch niemanden herein", schritt="Im Router Port 8097 (TCP) an 192.0.2.20:8097 weiterleiten.", adresse="https://kino.example:8097")
    rein(pg, srv); zu(pg, "verwaltung", "Verwaltung"); uw(pg, "rot", stand["titel"])
    expect(pg.locator("#uw-gruppe .uw-schritt")).to_have_text(stand["schritt"]); expect(pg.locator("#uw-gruppe .uw-code")).to_have_count(0); expect(pg.locator("[data-uw-pruefen]")).to_be_visible()
    setzen(ampel="rot", titel="Dein Internetanbieter gibt dir keine eigene Adresse", schritt="<b>roh</b>", nameFest="kino.example")
    zu(pg, "startseite"); zu(pg, "verwaltung", "Verwaltung"); uw(pg, "rot", stand["titel"]); expect(pg.locator("#uwform")).to_have_count(0)
    expect(pg.locator("#uw-gruppe .uw-schritt")).to_have_text("<b>roh</b>")
    setzen(ampel="gelb", titel="Fast fertig", text="Scanne diesen Code.", adresse="https://kino.example:8097", test={"link": "http://kino.example:8097/von-unterwegs/x", "qr": bild})
    zu(pg, "startseite"); zu(pg, "verwaltung", "Verwaltung"); uw(pg, "gelb", "Fast fertig"); expect(pg.locator("#uw-gruppe .uw-code")).not_to_contain_text("Lädt die Seite")
    # Wer gerade tippt, behält sein Feld; danach wird es von selbst grün.
    pg.fill("#uwname", "halb getippt")
    setzen(ampel="gruen", titel="Funktioniert", text="Deine Apps finden den Server.", zuletzt=time.strftime("%Y-%m-%d", time.gmtime()), adresse="https://kino.example:8097",
           geraet={"link": "bobcine://verbinden?adresse=x", "qr": bild})
    pg.wait_for_timeout(5500); expect(pg.locator("#uwname")).to_have_value("halb getippt"); pg.locator("#uwname").blur(); uw(pg, "gruen", "Funktioniert")
    expect(pg.locator("#uwform")).to_have_count(0); expect(pg.locator("#uw-gruppe")).to_contain_text("heute"); expect(pg.locator("#uw-gruppe .uw-adresse")).to_contain_text("https://kino.example:8097")
    expect(pg.locator("[data-uw-geraet] img")).to_be_hidden(); pg.locator("[data-uw-geraet] > summary").click(); expect(pg.locator("[data-uw-geraet] img")).to_be_visible()
    expect(pg.locator("[data-uw-geraet] [data-kopieren]")).to_have_attribute("data-kopieren", "bobcine://verbinden?adresse=x")

@fall("Verwaltung: Updates — prüfen, Einstellungen, „Update läuft“, abgelehnt")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 5", "status of 4")
    rein(pg, srv); zu(pg, "verwaltung/updates", "Updates")
    pg.click("[data-updpruefen]"); ruhig(pg, 500)
    pg.locator("#updform select[name=pruefen]").select_option(index=0); pg.click("#updform button.btn-primary"); frei(pg); meldung(pg, "Gespeichert")
    u = srv.anfrage("GET", "/admin/update")
    u.update({"neuer": True, "fehler": "", "installiert": "0.1.70", "neueste": {"version": "99.0.0", "published": "2026-12-28T10:00:00Z", "url": "javascript:alert(1)"}})
    pg.route("**/api/v1/admin/update", lambda r: r.fulfill(status=200, content_type="application/json", body=json.dumps(u)))
    lauf = []
    def einsetzen(r):
        lauf.append(r.request.url)
        # Erst: Es schaut jemand (Rückfrage), dann läuft es.
        if len(lauf) == 1: r.fulfill(status=409, content_type="application/json", body='{"error":"Gerade schaut jemand","wiedergaben":2}')
        else: r.fulfill(status=200, content_type="application/json", body='{"nach":"99.0.0"}')
    pg.route("**/api/v1/admin/update/run*", einsetzen)
    zu(pg, "verwaltung/konten"); zu(pg, "verwaltung/updates"); expect(pg.locator("main")).to_contain_text("99.0.0")
    assert pg.locator("a[href^='javascript']").count() == 0, "javascript: in einer Adresse"
    k = pg.locator("[data-updjetzt]")
    if k.count():
        k.click(); expect(pg.locator("#updfrage")).to_contain_text("2"); pg.locator("#updfrage [data-updnein]").click(); expect(pg.locator("#updfrage")).to_be_empty()
        lauf.clear(); k.click(); pg.locator("#updfrage [data-updtrotzdem]").click(); meldung(pg, "99.0.0 wird eingesetzt"); expect(k.first).to_be_disabled()
        u.update({"protokoll": [{"at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 5)), "ergebnis": "fehler", "notiz": "Prüfsumme <b>falsch</b>"}]})
        expect(pg.locator(".toast").first).to_contain_text("liess sich nicht einsetzen", timeout=20_000)
    pg.unroute("**/api/v1/admin/update"); pg.unroute("**/api/v1/admin/update/run*")

@fall("Verwaltung: Neu kodieren — Helfer hinzufügen (Code), Schalter, Datei einreihen")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 40[29]",)
    rein(pg, srv); zu(pg, "verwaltung/neukodieren", "Neu kodieren")
    pg.locator("[data-hk-hinzufuegen]").first.click(); ruhig(pg, 400); d = pg.locator("dialog.hk-fenster")
    if d.count():
        expect(d.locator("[data-hk-code]")).to_have_text(re.compile(r"\w{3,}")); expect(d.locator("[data-hk-ablauf]")).to_contain_text("Gültig noch"); breite_ok(pg, "Helfer-Fenster"); d.locator("[data-fenster-zu]").last.click(); expect(d).to_have_count(0)
    else: expect(pg.locator("dialog[open]")).to_contain_text("Plus"); pg.keyboard.press("Escape")
    for w in ("h264", "hevc"): pg.locator("[data-hk-seg=ziel][data-wert=%s]" % w).click(); expect(pg.locator("[data-hk-seg=ziel][data-wert=%s]" % w)).to_have_attribute("aria-pressed", "true"); ruhig(pg, 100)
    pg.locator("[data-hk-nas]").select_option(index=1); ruhig(pg, 300); pg.locator("[data-hk-nas]").select_option(index=0)

@fall("Kinderprofil am Handy: nur Passendes, keine Verwaltung, Bildschirmzeit um", breite=390, hoehe=844, touch=True)
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 40[34]",)
    libs = [l["id"] for l in srv.anfrage("GET", "/admin/libraries")]
    kid, tok = srv.profil("Matrix Kind", libraries=libs, kinderprofil=True, altersgrenze=12)
    rein(pg, srv, "Matrix Kind", OB.PIN); zu(pg, "filme", "Filme"); expect(pg.locator(".grid .poster").first).to_be_visible()
    expect(pg.locator("main")).not_to_contain_text("Unbekanntes Video")
    for a, _ in VERWALTUNG:
        pg.evaluate("a => { location.hash = '#/' + a }", a); ruhig(pg, 100); assert pg.locator("[data-kontoweg], [data-del], #grpform, #lockform, [data-sichern]").count() == 0, "Verwaltung für ein Kind: " + a
    zu(pg, "titel/" + film(srv, "Unbekanntes")); expect(pg.locator("main h1")).to_contain_text("gibt es nicht")
    zu(pg, "titel/" + film(srv, "Alpenglühen")); expect(pg.locator("[data-fk-download], [data-mehrmenue]")).to_have_count(0)
    pg.locator("main [data-play]").first.click(); pg.wait_for_selector(".player"); spielt(pg, 1)
    t = time.localtime(); von = "%02d:00" % ((t.tm_hour + 3) % 24); bis = "%02d:00" % ((t.tm_hour + 4) % 24)
    art = {"von": von, "bis": bis, "minuten": 0}
    srv.anfrage("PUT", "/admin/accounts/%s/bildschirmzeit" % kid, {"aktiv": True, "schultage": art, "wochenende": art}, bestaetigt=True)
    pg.keyboard.press("Escape"); expect(pg.locator(".player")).to_have_count(0); ruhig(pg)
    pg.locator("main [data-play]").first.click(); expect(pg.locator(".bz-schluss")).to_be_visible(); breite_ok(pg, "Bildschirmzeit um"); pg.click("[data-bz-ok]"); expect(pg.locator(".bz-schluss, .player")).to_have_count(0)
    zu(pg, "startseite"); expect(pg.locator(".bz-band")).to_be_visible()

class Vermittler:
    """Ein kleiner Reverse-Proxy davor: antwortet mit 502, solange aus."""
    def __init__(self, ziel):
        v = self; self.aus = False
        class H(BaseHTTPRequestHandler):
            def log_message(self, *a): pass
            def do_GET(self):
                if v.aus: return self.raus(502, {"Content-Type": "text/html"}, b"<h1>502 Bad Gateway</h1>")
                kopf = {k: w for k, w in self.headers.items() if k.lower() in ("authorization", "accept")}
                try: a = urllib.request.urlopen(urllib.request.Request(ziel.rstrip("/") + self.path, headers=kopf), timeout=30)
                except urllib.error.HTTPError as e: a = e
                self.raus(a.status, {k: a.headers[k] for k in ("Content-Type", "Cache-Control") if a.headers.get(k)}, a.read())
            def raus(self, code, kopf, b):
                self.send_response(code)
                for k, w in kopf.items(): self.send_header(k, w)
                self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
        self.dienst = ThreadingHTTPServer(("127.0.0.1", 0), H); threading.Thread(target=self.dienst.serve_forever, daemon=True).start()
        self.url = "http://127.0.0.1:%d/" % self.dienst.server_port

@fall("Hinter einem Proxy: 502 beim Neuladen zeigt Bobcine statt der Fehlerseite des Proxys")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 502", "Failed to load resource")
    v = Vermittler(srv.url)
    try:
        pg.goto(v.url); pg.wait_for_selector("[data-pick]")
        pg.evaluate("() => navigator.serviceWorker.ready.then(() => 1)"); ruhig(pg, 1500)
        if not pg.evaluate("() => caches.keys().then(k => k.length)"):
            assert srv.datei, "Der Service Worker bewahrt keine Hülle auf"
            return  # Entwicklerserver mit --web: der Worker tut dort nichts
        v.aus = True; pg.reload(); expect(pg.locator("body")).to_contain_text("Der Server ist nicht erreichbar")
        v.aus = False; pg.locator("[data-retry]").first.click(); expect(pg.locator("[data-pick]").first).to_be_visible()
    finally:
        v.dienst.shutdown()

@fall("Bildschirmzeit: Gehen die Fragen beim Start verloren, endet der Film trotzdem mit der Zeit")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 5", "Failed to load resource")
    libs = [l["id"] for l in srv.anfrage("GET", "/admin/libraries")]
    kid, tok = srv.profil("Matrix Kind", libraries=libs, kinderprofil=True, altersgrenze=12)
    rein(pg, srv, "Matrix Kind", OB.PIN); zu(pg, "titel/" + film(srv, "Alpenglühen")); n = [0]
    def antwort(r):  # eine Frage vor dem Player, eine beim Öffnen, danach die Wache
        n[0] += 1
        if n[0] <= 2: r.fulfill(status=500, content_type="application/json", body='{"code":"fehler","message":"Test"}')
        else: r.fulfill(status=200, content_type="application/json", body=json.dumps({"aktiv": True, "erlaubt": False, "meldung": "Zeit um (Test)"}))
    pg.route("**/me/bildschirmzeit", antwort)
    pg.locator("main [data-play]").first.click(); expect(pg.locator(".bz-schluss")).to_contain_text("Zeit um (Test)", timeout=20000)
    expect(pg.locator(".player")).to_have_count(0); pg.unroute("**/me/bildschirmzeit")

@fall("Verwaltung: Aufräumen — Titel zuweisen, so behalten; Bearbeiten und Zuweisen auf der Titelseite")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 4", "Loading the image 'http://127.0.0.1")  # die Attrappe ist nicht image.tmdb.org
    rein(pg, srv); zu(pg, "verwaltung/aufraeumen", "Aufräumen")
    pg.locator("[data-zuo-suchen]").first.click(); d = pg.locator("[data-zuweisenform]").first; expect(d).to_be_visible(); d.locator("input[name=q]").fill("Wintersonne"); d.locator("input[name=q]").press("Enter")
    expect(pg.locator("[data-treffer]").first).to_be_visible(); pg.locator("[data-treffer]").first.click(); meldung(pg, "Zugewiesen"); ruhig(pg, 400)
    i = film(srv, "Wintersonne"); zu(pg, "titel/" + i, "Wintersonne")
    pg.click("main [data-mehrmenue]"); pg.click("[data-fk-bearbeiten]"); f = pg.locator("dialog.fenster"); f.locator("[name=title]").fill("Unbekanntes Video"); f.locator("[data-speichern]").click(); expect(f).to_have_count(0); expect(pg.locator("h1.t-hero")).to_have_text("Unbekanntes Video")

@fall("Verwaltung: Protokoll filtern und laden, laufende Wiedergabe beenden")
def _(pg, srv):
    pg.meldungen.erlaubt = ("status of 404",)
    rein(pg, srv); zu(pg, "verwaltung/protokoll", "Protokoll"); pg.click("[data-logf=error]"); ruhig(pg); pg.click("[data-logf=all]"); ruhig(pg)
    with pg.expect_download() as dl: pg.click("[data-log-laden]")
    text = open(dl.value.path(), encoding="utf-8").read(); assert len(text) > 50 and srv.token not in text, "Protokoll leer oder mit Token"
    h = seite_neu(pg.context.browser); rein(h, srv); zu(h, "titel/" + film(srv, GROSS))
    h.context.new_cdp_session(h).send("Network.emulateNetworkConditions", {"offline": False, "latency": 0, "downloadThroughput": 3_000_000, "uploadThroughput": -1})
    h.locator("main [data-play]").first.click(); h.wait_for_selector(".player"); spielt(h, 1)
    zu(pg, "verwaltung/wiedergaben", "Aktive Wiedergaben"); expect(pg.locator("[data-kill]")).to_have_count(1); expect(pg.locator("main")).not_to_contain_text(GROSS); pg.locator("[data-kill]").click()
    meldung(pg, "Wiedergabe beendet"); expect(pg.locator("[data-kill]")).to_have_count(0); h.context.close()

@fall("Verwaltung: Sichern und Wiederherstellen samt Neustart")
def _(pg, srv):
    pg.meldungen.erlaubt = ("Failed to load resource", "ERR_")
    rein(pg, srv); zu(pg, "verwaltung/sicherung", "Sicherung"); pg.locator("[data-sichern]").first.click()
    pg.wait_for_timeout(500)
    if pg.locator("dialog.rueckfrage").count(): ja(pg, "Sichern")
    meldung(pg, "Gesichert"); expect(pg.locator("[data-wiederherstellen]").first).to_be_visible()
    neu, _t = srv.profil("Matrix Nach")
    pg.locator("[data-wiederherstellen='1']").click(); ja(pg, "Wiederherstellen"); code(pg)
    pg.wait_for_timeout(2500)
    try: os.kill(srv.pid, 0); lebt = srv.pr is None or srv.pr.poll() is None
    except ProcessLookupError: lebt = False
    if not lebt or open("/proc/%d/stat" % srv.pid).read().rsplit(")", 1)[1].split()[0] == "Z": srv.starten()
    srv.warten()
    expect(pg.locator("body")).to_contain_text("wiederhergestellt", timeout=60_000)
    assert not any(a["id"] == neu for a in srv.anfrage("GET", "/admin/accounts")), "Sicherung nicht eingespielt"

# ------------------------------------------------------------- Kinderprofil

@fall("Besitzer am Handy: Verwaltung verweist auf den Computer", breite=390, hoehe=844, touch=True)
def _(pg, srv):
    rein(pg, srv)
    for a, _ in VERWALTUNG:
        pg.evaluate("a => { location.hash = '#/' + a }", a); ruhig(pg, 60); assert pg.locator("[data-kontoweg], [data-del], #grpform, #lockform, [data-sichern]").count() == 0, "Verwaltung am Handy: " + a

@fall("Download im Browser: Datei kommt ganz an; ohne Recht kein Knopf")
def _(pg, srv):
    rein(pg, srv); zu(pg, "titel/" + film(srv, "Alpenglühen")); k = pg.locator("[data-fk-download]").first
    with pg.expect_download() as dl:
        k.click(); pg.wait_for_timeout(700)
        d = pg.locator("dialog.fenster")
        if d.count(): d.locator("input[value=original]").check(); d.locator(".btn-primary, [data-dl-holen]").first.click()
    echt = os.path.getsize(os.path.dirname(srv.umgebung["BOBCINE_DATA"]) + "/medien/filme/Alpenglühen (2022).mkv")
    assert os.path.getsize(dl.value.path()) == echt, "%d statt %d Bytes" % (os.path.getsize(dl.value.path()), echt)

# ------------------------------------------------------------- andere Browser

for _m in ("firefox", "webkit"):
    def _mot(pg, srv):
        rein(pg, srv); alle_seiten(pg, srv)
    fall("Alle Seiten, Überschrift und Breite", motor=_m)(_mot)
    def _film(pg, srv):
        rein(pg, srv); zu(pg, "titel/" + film(srv, "Alpenglühen"), "Alpenglühen"); pg.locator("main [data-play]").first.click(); pg.wait_for_selector(".player"); spielt(pg, 1, 40)
        pg.mouse.move(600, 420); pg.keyboard.press("k"); pg.wait_for_function("() => document.querySelector('#v').paused")
        pg.keyboard.press("l"); pg.wait_for_timeout(1500); pg.keyboard.press("k"); spielt(pg, 0.3, 40)
        pg.mouse.move(640, 430); pg.click("[data-spuren=untertitel]"); pg.locator(".spuren button").nth(1).click(); pg.wait_for_timeout(1000)
        assert pg.evaluate("[...document.querySelector('#v').textTracks].some(t => t.mode === 'showing' && t.cues && t.cues.length)"), "keine Untertitel"
        pg.keyboard.press("Escape"); expect(pg.locator(".player")).to_have_count(0)
    fall("Film: abspielen, Pause, Spulen, Untertitel", motor=_m)(_film)

# FAELLE

if __name__ == "__main__":
    sys.exit(main())
