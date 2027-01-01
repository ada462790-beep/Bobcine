# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

# Oberflächentest (Playwright) für Handbearbeitung, Sammlungen, Untertitel
# und die Übernahme aus Emby/Jellyfin.
#
# Ohne weitere Angaben bereitet sich der Test selbst vor (so läuft er auch in
# der CI, pruefen.yml): Er baut bobcine und bobcine-nachbau (Nachbau von
# OpenSubtitles und Jellyfin), legt mit FFmpeg kleine Filme an, startet
# beides auf 127.0.0.1, richtet den Besitzer „Alex" ein und legt die
# Mediathek an. Braucht Go, FFmpeg und Playwright mit Chromium.
#
#   python3 tools/oberflaeche_funktionen.py
#
# Gegen einen schon laufenden Server (wie früher):
#   1. go run ./cmd/bobcine-nachbau $ARBEIT/nachbau.env
#   2. Bobcine mit BOBCINE_OPENSUBTITLES_URL=<OS aus nachbau.env>, Daten in $ARBEIT/funktionen-daten,
#      Filme (mit „Sonne (2020).mkv") in $ARBEIT/funktionen-medien/filme, Profil Alex.
#   3. BOBCINE_TEST_ARBEIT=$ARBEIT BOBCINE_TEST_URL=http://127.0.0.1:18661/ python3 tools/oberflaeche_funktionen.py
#   Dann setzt der Test den Stand der Datenbank zu Beginn zurück und ist wiederholbar.
#
# Bildschirmfotos landen im Arbeitsordner (BOBCINE_TEST_ARBEIT, sonst ein
# frischer Ordner unter /tmp).
import atexit, json, os, shutil, socket, struct, subprocess, sys, tempfile, time, urllib.request, zlib
from playwright.sync_api import sync_playwright, expect
# Auf einem langsamen Rechner (CI, zwei Kerne) dauert ein Durchgang länger.
expect.set_options(timeout=20_000)

WURZEL=os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
URL=os.environ.get("BOBCINE_TEST_URL", "")
SELBST=URL==""
SP=os.environ.get("BOBCINE_TEST_ARBEIT") or (tempfile.mkdtemp(prefix="bobcine-oberflaeche-") if SELBST else ".")
MEDIEN=SP+"/funktionen-medien/filme"
SERIEN=SP+"/funktionen-medien/serien"
PASSWORT="einsehrgutespasswort"
prozesse=[]

def aufraeumen():
    for pr in prozesse:
        pr.terminate()
        try: pr.wait(10)
        except subprocess.TimeoutExpired: pr.kill()
atexit.register(aufraeumen)

def freier_port():
    with socket.socket() as so:
        so.bind(("127.0.0.1", 0))
        return so.getsockname()[1]

def anfrage(methode, weg, daten=None, token=None):
    req=urllib.request.Request(URL.rstrip("/")+weg, method=methode,
        data=json.dumps(daten).encode() if daten is not None else None,
        headers={"Content-Type":"application/json", **({"Authorization":"Bearer "+token} if token else {})})
    with urllib.request.urlopen(req, timeout=30) as r:
        roh=r.read()
        return json.loads(roh) if roh else None

def selbst_vorbereiten():
    """Baut, startet und richtet alles ein (siehe oben)."""
    global URL
    bin_=SP+"/bin"; os.makedirs(bin_, exist_ok=True)
    for ziel, quelle in (("bobcine", "./cmd/bobcine"), ("bobcine-nachbau", "./cmd/bobcine-nachbau")):
        subprocess.run(["go", "build", "-mod=vendor", "-o", bin_+"/"+ziel, quelle], cwd=WURZEL+"/server", check=True)
    # Kleine, echte Filme: H.264/AAC, zwei Sekunden. Die Namen braucht die
    # Übernahme (Nachbau von Jellyfin, cmd/bobcine-nachbau).
    os.makedirs(MEDIEN, exist_ok=True)
    muster=SP+"/muster.mkv"
    subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25:duration=2",
                    "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p",
                    "-c:a", "aac", "-shortest", muster], check=True)
    for name in ("Sonne (2020)", "American Psycho (2000)", "Apocalypse Now (1979)"):
        shutil.copy(muster, MEDIEN+"/"+name+".mkv")
    # Für „Gemeinsam schauen": eine Minute, alle zwei Sekunden ein Schlüsselbild.
    subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=60",
                    "-f", "lavfi", "-i", "sine=frequency=440:duration=60", "-c:v", "libx264", "-g", "50", "-pix_fmt", "yuv420p",
                    "-c:a", "aac", "-shortest", MEDIEN+"/Lang (2021).mkv"], check=True)
    # Für den Folgenwechsel beim gemeinsamen Schauen: eine Serie mit zwei
    # Folgen zu je 75 Sekunden (genug Luft, damit der Abgleich nicht mit dem Folgenende wettläuft).
    staffel=SERIEN+"/Zweiteiler/Staffel 1"
    os.makedirs(staffel, exist_ok=True)
    for nr in (1, 2):
        subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=75",
                        "-f", "lavfi", "-i", "sine=frequency=%d:duration=75" % (330*nr), "-c:v", "libx264", "-g", "50",
                        "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", staffel+"/Zweiteiler S01E0%d.mkv" % nr], check=True)
    umgebung=SP+"/nachbau.env"
    if os.path.exists(umgebung): os.remove(umgebung)
    prozesse.append(subprocess.Popen([bin_+"/bobcine-nachbau", umgebung]))
    for _ in range(100):
        if os.path.exists(umgebung) and "EMBY=" in open(umgebung).read(): break
        time.sleep(0.1)
    nb=dict(l.strip().split("=",1) for l in open(umgebung) if "=" in l)
    port=freier_port()
    URL=f"http://127.0.0.1:{port}/"
    daten=SP+"/funktionen-daten"
    shutil.rmtree(daten, ignore_errors=True); os.makedirs(daten)
    env=dict(os.environ, BOBCINE_ADDR=f"127.0.0.1:{port}", BOBCINE_DATA=daten,
             # Einrichten geht nur „zu Hause"; der Rechner selbst zählt nur so.
             BOBCINE_HEIMNETZ="127.0.0.1", BOBCINE_OPENSUBTITLES_URL=nb["OS"],
             # Kein Weg ins Internet: Metadaten und Updates ins Leere.
             BOBCINE_TMDB_URL="http://127.0.0.1:9", BOBCINE_TMDB_IMG_URL="http://127.0.0.1:9",
             BOBCINE_OMDB_URL="http://127.0.0.1:9", BOBCINE_UPDATE_API="http://127.0.0.1:9", TZ="Europe/Zurich")
    prozesse.append(subprocess.Popen([bin_+"/bobcine"], env=env, stdout=open(SP+"/bobcine.log","w"), stderr=subprocess.STDOUT))
    for _ in range(300):
        try:
            anfrage("GET", "/api/v1/hello"); break
        except Exception: time.sleep(0.1)
    else:
        sys.exit("Bobcine startet nicht — siehe "+SP+"/bobcine.log")
    tok=anfrage("POST", "/api/v1/setup", {"name":"Alex","password":PASSWORT,"deviceName":"Test","deviceKind":"browser"})["token"]
    lib=anfrage("POST", "/api/v1/admin/libraries", {"name":"Filme","kind":"movie","path":SP+"/funktionen-medien/filme"}, tok)
    anfrage("POST", "/api/v1/admin/libraries/%s/scan" % lib["id"], {}, tok)
    for _ in range(600):
        titel=anfrage("GET", "/api/v1/items?kind=movie", None, tok)
        liste=titel.get("items", titel) if isinstance(titel, dict) else titel
        if len(liste)>=4: break
        time.sleep(0.2)
    else:
        sys.exit("Der Durchlauf findet die Filme nicht — siehe "+SP+"/bobcine.log")
    serien=anfrage("POST", "/api/v1/admin/libraries", {"name":"Serien","kind":"series","path":SERIEN}, tok)
    anfrage("POST", "/api/v1/admin/libraries/%s/scan" % serien["id"], {}, tok)
    for _ in range(600):
        titel=anfrage("GET", "/api/v1/items?kind=episode", None, tok)
        liste=titel.get("items", titel) if isinstance(titel, dict) else titel
        if len(liste)>=2: break
        time.sleep(0.2)
    else:
        sys.exit("Der Durchlauf findet die Folgen nicht — siehe "+SP+"/bobcine.log")
    return nb

if SELBST:
    env=selbst_vorbereiten()
else:
    env=dict(l.strip().split("=",1) for l in open(SP+"/nachbau.env") if "=" in l)

def png(w,h):
    raw=b"".join(b"\x00"+b"".join(bytes([(x*3)%256,(y*2)%256,160]) for x in range(w)) for y in range(h))
    def ch(t,d): return struct.pack(">I",len(d))+t+d+struct.pack(">I",zlib.crc32(t+d)&0xffffffff)
    return b"\x89PNG\r\n\x1a\n"+ch(b"IHDR",struct.pack(">IIBBBBB",w,h,8,2,0,0,0))+ch(b"IDAT",zlib.compress(raw))+ch(b"IEND",b"")
open(SP+"/poster.png","wb").write(png(200,300))

def anmelden(pg):
    pg.goto(URL)
    pg.click("[data-pick]:has-text('Alex')")
    pg.fill("input[name=secret]", PASSWORT)
    pg.press("input[name=secret]", "Enter")
    pg.wait_for_selector(".hero")

def bearbeiten(pg):
    """„Bearbeiten" steckt im Verwaltungsmenü der Titelseite ([data-mehrmenue])."""
    pg.click("[data-mehrmenue]")
    pg.click("[data-fk-bearbeiten]")

def zu_sonne(pg):
    pg.click(".sidebar [data-go=movies]")
    pg.click(".poster:has-text('Sonne')")
    pg.wait_for_selector("h1.t-hero")

# Ausgangslage herstellen, damit der Test wiederholbar ist (gegen einen
# schon laufenden Server; selbst vorbereitet ist alles frisch).
import sqlite3, glob
if not SELBST:
  db=sqlite3.connect(SP+"/funktionen-daten/bobcine.db")
  db.executescript("""DELETE FROM sammlung; DELETE FROM feld_sperre; DELETE FROM favorit; DELETE FROM progress; DELETE FROM rating;
  DELETE FROM artwork WHERE path LIKE '%-hand-%';
  DELETE FROM genre WHERE item_id IN (SELECT id FROM item WHERE title LIKE 'Sonne%');
  UPDATE item SET title='Sonne', sort_title='sonne', overview=NULL, match_state='pending' WHERE title LIKE 'Sonne%';
  DELETE FROM setting WHERE key LIKE 'untertitel.%';""")
  db.commit(); db.close()
for f in glob.glob(MEDIEN+"/*.srt"): os.remove(f)

fehler=[]
with sync_playwright() as p:
    b=p.chromium.launch()
    pg=b.new_page(viewport={"width":1400,"height":900})
    pg.on("pageerror", lambda e: fehler.append(str(e)))
    anmelden(pg)
    zu_sonne(pg)

    # 1. Bearbeiten
    bearbeiten(pg)
    d=pg.locator("dialog.fenster")
    d.locator("[name=title]").fill("Sonne über Zürich")
    d.locator("[name=overview]").fill("Ein Sommer am See.")
    d.locator("[data-genre-eingabe]").fill("Drama")
    d.locator("[data-genre-eingabe]").press("Enter")
    expect(d.locator("[data-speichern]")).to_have_text("3 Änderungen speichern")
    d.locator("input[data-bild-datei=poster]").set_input_files(SP+"/poster.png")
    expect(d.locator("[data-meldung]")).to_contain_text("Bild gesetzt")
    expect(d.locator("[data-bildbox=poster] img")).to_be_visible()
    d.locator("[data-speichern]").click()
    expect(d).to_have_count(0)
    expect(pg.locator("h1.t-hero")).to_have_text("Sonne über Zürich")
    pg.screenshot(path=SP+"/1-nach-bearbeiten.png")
    # Sperren sichtbar und einzeln aufhebbar
    bearbeiten(pg)
    expect(d.locator("[data-schloss=title]")).to_be_visible()
    expect(d.locator("[data-schloss=poster]")).to_be_visible()
    d.locator("[data-schloss=overview]").click()
    expect(d.locator("[data-schloss=overview]")).to_have_count(0)
    expect(d.locator("[data-meldung]")).to_contain_text("Sperre ist aufgehoben")
    pg.screenshot(path=SP+"/2-sperren.png")
    pg.keyboard.press("Escape")
    expect(d).to_have_count(0)
    # Fehlerfall: leerer Titel
    bearbeiten(pg)
    d.locator("[name=title]").fill("")
    d.locator("[data-speichern]").click()
    expect(d.locator("[data-meldung]")).to_contain_text("nicht leer")
    d.locator("[name=ageRating]").fill("quatsch")
    d.locator("[name=title]").fill("Sonne über Zürich")
    d.locator("[data-speichern]").click()
    expect(d.locator("[data-meldung]")).to_contain_text("Altersfreigabe")
    pg.keyboard.press("Escape")

    # 2. Sammlungen
    pg.click("[data-mehrmenue]")
    pg.click("[data-fk-sammlung]")
    d.locator("[name=name]").fill("Sommerfilme")
    d.locator("[data-sam-neuform] button").click()
    expect(d.locator("[data-sam-wahl][aria-pressed=true]")).to_have_count(1)
    pg.keyboard.press("Escape")
    pg.click(".sidebar [data-go=collections]")
    # Filmreihen und Sammlungen teilen sich eine Seite mit Umschalter.
    pg.click(".segment [data-go=sammlungen]")
    expect(pg.locator(".reihe-karte:has-text('Sommerfilme')")).to_be_visible()
    pg.screenshot(path=SP+"/3-sammlungen.png")
    pg.click(".reihe-karte:has-text('Sommerfilme')")
    expect(pg.locator(".poster:has-text('Sonne über Zürich')")).to_be_visible()
    pg.click("[data-sam-bearbeiten]")
    d.locator("[name=beschreibung]").fill("Für warme Abende.")
    d.locator("[name=aufStart]").check()
    d.locator("[data-sam-bild]").set_input_files(SP+"/poster.png")
    expect(d.locator("[data-meldung]")).to_contain_text("Bild gesetzt")
    d.locator("button[type=submit]").click()
    expect(d).to_have_count(0)
    expect(pg.locator("text=Für warme Abende.")).to_be_visible()
    pg.wait_for_function("() => { const i = document.querySelector('header img.art-img'); return i && i.complete && i.naturalWidth > 0 }")
    pg.screenshot(path=SP+"/4-sammlung.png")
    pg.click(".sidebar [data-go=home]")
    # Die Startseite blendet eine Reihe aus, deren Titel schon weiter oben
    # stehen (reihenOhneWiederholung) — bei einer Sammlung mit einem Film,
    # der auch unter „Neu dazugekommen" steht, ist das der Fall. Darum hier
    # die Reihen der Startseite selbst prüfen.
    reihen=pg.evaluate("""async () => {
      const t = localStorage.getItem('lumen.token') || sessionStorage.getItem('lumen.token');
      const d = await (await fetch('/api/v1/home', { headers: { Authorization: 'Bearer ' + t } })).json();
      return (d.rows || []).map(r => r.title); }""")
    assert "Sommerfilme" in reihen, "Sammlung nicht auf der Startseite: %r" % reihen

    # 3. Untertitel: erst einrichten
    pg.click(".sidebar [data-go=admin]")
    pg.click("[data-go=metadata]")
    pg.click("[data-fk-ut-verwaltung]")
    d.locator("[name=apiKey]").fill("schluessel-123")
    d.locator("button.btn-primary").click()
    expect(d.locator("[data-meldung]")).to_contain_text("OpenSubtitles antwortet")
    pg.screenshot(path=SP+"/5-ut-verwaltung.png")
    pg.keyboard.press("Escape")
    zu_sonne(pg)
    pg.click("[data-fk-untertitel]")
    # Der Titel ist jetzt von Hand geändert — der Nachbau kennt nur „Sonne".
    expect(d.locator(".wahl-leer")).to_contain_text("Nichts gefunden")
    d.locator("[name=name]").fill("Sonne")
    d.locator("[data-ut-form] .btn-primary").click()
    expect(d.locator("[data-ut-holen]").first).to_be_visible()
    pg.screenshot(path=SP+"/6-ut-suche.png")
    d.locator("[data-ut-holen]").first.click()
    expect(d.locator("[data-meldung]")).to_contain_text("jetzt als Spur da")
    # Geholte Untertitel liegen im Datenordner, nicht neben dem Film — eine
    # neue Datei im Medienordner verriete, was gerade geschaut wird
    # (DATENSCHUTZ.md). Als Spur sind sie trotzdem da (Player unten).
    assert not glob.glob(MEDIEN+"/*.srt"), "Untertitel neben dem Film abgelegt"
    pg.keyboard.press("Escape")
    # Im Player: Eintrag im Untertitel-Menü
    pg.click("[data-play]")
    pg.wait_for_selector(".player")
    pg.mouse.move(700,450)
    pg.click("[data-spuren=untertitel]")
    expect(pg.locator("[data-fk-player-untertitel]")).to_be_visible()
    expect(pg.locator(".spuren .spur:has-text('Deutsch')")).to_be_visible()
    pg.screenshot(path=SP+"/7-player-menue.png")
    pg.click("[data-fk-player-untertitel]")
    expect(d).to_be_visible()
    pg.keyboard.press("Escape")
    expect(pg.locator(".player")).to_be_visible()   # Esc schliesst das Fenster, nicht den Film
    pg.click("[data-stop]")

    # 4. Übernahme (Ich-Bereich)
    pg.click(".sidebar [data-go=settings]")
    pg.click("[data-fk-uebernahme]")
    d.locator("[name=adresse]").fill(env["EMBY"])
    d.locator("[data-ue1] button").click()
    d.locator("[name=benutzer]").fill("alex")
    d.locator("[name=passwort]").fill("falsch")
    d.locator("[data-ue2] button.btn-primary").click()
    expect(d.locator("[data-meldung]")).to_contain_text("Passwort stimmt nicht")
    # Nach einem Fehlversuch zeichnet das Fenster die Felder neu.
    d.locator("[name=benutzer]").fill("alex")
    d.locator("[name=passwort]").fill("geheim")
    d.locator("[data-ue2] button.btn-primary").click()
    expect(d.locator(".zahlen")).to_be_visible()
    pg.screenshot(path=SP+"/8-uebernahme-vorschau.png")
    # „Gibt es nicht" fehlt wirklich; „Sonne" heisst in Bobcine inzwischen anders.
    expect(d.locator(".zahl:has-text('nicht gefunden') b")).to_have_text("2")
    expect(d.locator(".zahl:has-text('gesehen') b").first).to_have_text("1")
    d.locator("[data-ue3] button.btn-primary").click()
    expect(d.locator(".fenster-meldung--gut")).to_contain_text("Übernommen")
    pg.screenshot(path=SP+"/9-uebernahme-fertig.png")
    d.locator(".fenster-fuss [data-fenster-zu]").click()

    # 5. Handy: keine Verwaltung, aber Übernahme
    ctx=b.new_context(viewport={"width":390,"height":844}, has_touch=True, is_mobile=True)
    m=ctx.new_page()
    m.on("pageerror", lambda e: fehler.append(str(e)))
    anmelden(m)
    m.goto(URL)
    m.wait_for_selector(".hero")
    m.click(".tabbar [data-go=movies]")
    m.click(".poster:has-text('Sonne')")
    m.wait_for_selector("h1.t-hero")
    assert m.locator("[data-fk-bearbeiten]").count()==0, "Bearbeiten auf dem Handy"
    expect(m.locator("[data-fk-untertitel]")).to_be_visible()
    m.click(".tabbar [data-go=settings]")
    # Auf dem Handy ist „Ich“ in Bereiche gegliedert; der Umzug steht unter Profil.
    m.click("[data-einstteil=profil]")
    m.click("[data-fk-uebernahme]")
    expect(m.locator("dialog.fenster [name=adresse]")).to_be_visible()
    m.screenshot(path=SP+"/10-handy-uebernahme.png")
    ctx.close()

    # 6. Gemeinsam schauen: zwei Browser bleiben beieinander — Pause,
    # Spulen und Abspielen gelten für beide, wer auch drückt.
    film=pg.evaluate("""async () => {
      const t = localStorage.getItem('lumen.token') || sessionStorage.getItem('lumen.token');
      const d = await (await fetch('/api/v1/items?kind=movie', { headers: { Authorization: 'Bearer ' + t } })).json();
      return ((d.items || d).find(x => x.title.startsWith('Lang')) || {}).id || null; }""")
    if not film:
        print("Gemeinsam schauen: kein Film „Lang“ in der Mediathek — übersprungen")
    else:
        # Die Stelle im Film: Anfang des Stroms (t) plus Zeit darin.
        STELLE="""() => { const v = document.querySelector('#v'); if (!v || !v.src || v.readyState < 2) return null;
          return parseFloat(new URL(v.src).searchParams.get('t') || '0') + v.currentTime }"""
        LAEUFT="() => { const v = document.querySelector('#v'); return !!v && !v.paused }"
        g_ctx=b.new_context(viewport={"width":1400,"height":900})
        # Der Gast hängt an einer Leitung, die sterben kann, ohne dass es
        # jemand sagt: offen, aber es kommt nichts mehr an.
        leitung={"nr": 0, "tot": 0}
        def strecke(ws):
            leitung["nr"]+=1; nr=leitung["nr"]; dort=ws.connect_to_server()
            ws.on_message(lambda m: dort.send(m) if nr > leitung["tot"] else None)
            dort.on_message(lambda m: ws.send(m) if nr > leitung["tot"] else None)
        g_ctx.route_web_socket(lambda u: "/zusammen/verbindung" in u, strecke)
        g=g_ctx.new_page()
        g.on("pageerror", lambda e: fehler.append(str(e)))
        def warte(bed, sek, was):
            ende=time.time()+sek
            while time.time()<ende:
                try:
                    if bed(): return
                except Exception: pass
                g.wait_for_timeout(250)
            raise AssertionError("Gemeinsam schauen: "+was+" — Gastgeber %r, Gast %r" % (pg.evaluate(STELLE), g.evaluate(STELLE)))
        def beieinander(spielen, abstand=1.0):
            a, z = pg.evaluate(STELLE), g.evaluate(STELLE)
            return (a is not None and z is not None and abs(a-z) < abstand
                    and pg.evaluate(LAEUFT) == spielen and g.evaluate(LAEUFT) == spielen)
        pg.goto(URL+"#/titel/"+film)
        pg.wait_for_selector("h1.t-hero")
        pg.click("[data-play]")
        pg.wait_for_selector(".player")
        pg.wait_for_timeout(1500)
        pg.mouse.move(700,450)
        pg.click("[data-zusammen]")
        pg.click("[data-zs-starten]")
        expect(d.locator("p.tnum")).to_be_visible()
        code="".join(ch for ch in d.locator("p.tnum").inner_text() if ch.isdigit())
        pg.screenshot(path=SP+"/11-zusammen-code.png")
        pg.keyboard.press("Escape")
        anmelden(g)
        g.goto(URL+"#/suche")
        g.click("[data-zusammen-beitreten]")
        g.fill("#zs-code", code)
        g.click("dialog.fenster .fenster-fuss button")
        g.wait_for_selector(".player")
        warte(lambda: beieinander(True), 25, "laufen nicht gemeinsam")
        # Der Gastgeber hält an (Taste k wie Leertaste).
        pg.mouse.move(700,450); pg.keyboard.press("k")
        warte(lambda: beieinander(False), 5, "Pause kommt beim Gast nicht an")
        # Der Gast spult zehn Sekunden vor — der Gastgeber folgt.
        vorher=pg.evaluate(STELLE)
        g.mouse.move(700,450); g.keyboard.press("l")
        warte(lambda: beieinander(False) and pg.evaluate(STELLE) > vorher+5, 12, "Spulen des Gasts gilt nicht beim Gastgeber")
        # Der Gast spielt weiter — beide laufen.
        g.keyboard.press("k")
        warte(lambda: beieinander(True), 12, "Abspielen des Gasts gilt nicht für beide")
        # Der Gastgeber spult, während es läuft.
        vorher=g.evaluate(STELLE)
        pg.keyboard.press("l")
        warte(lambda: beieinander(True) and g.evaluate(STELLE) > vorher+5, 15, "Spulen im Lauf gilt nicht für beide")
        g.wait_for_timeout(3000)
        # Kurz nach dem Spulen gleicht der Abgleich noch über das Tempo nach;
        # ein Augenblicksbild kann dann knapp daneben liegen. Gefordert ist,
        # dass beide binnen weniger Sekunden wieder beieinander laufen.
        time.sleep(2)
        warte(lambda: beieinander(True), 5, "Gemeinsam schauen: laufen nach dem Spulen auseinander")
        pg.screenshot(path=SP+"/12-zusammen-gastgeber.png"); g.screenshot(path=SP+"/13-zusammen-gast.png")

        # Der Gast wechselt vom WLAN ins Mobilnetz: Seine Verbindung ist tot.
        # Er merkt es, kommt mit einem neuen Ticket zurück, und die Pause
        # gilt auch bei ihm.
        leitung["tot"]=leitung["nr"]
        g.evaluate("dispatchEvent(new Event('online'))")
        pg.mouse.move(700,450); pg.keyboard.press("k")
        warte(lambda: beieinander(False), 40, "nach dem Netzwechsel kommt der Gast nicht zurück")
        assert leitung["nr"] > leitung["tot"], "keine neue Verbindung"
        pg.keyboard.press("k")
        warte(lambda: beieinander(True), 12, "nach dem Netzwechsel laufen sie nicht weiter")

        # Folgenwechsel: Die Sitzung bleibt bestehen, wenn der Gastgeber zur
        # nächsten Folge geht — der Gast wechselt mit, beide laufen weiter.
        folgen=pg.evaluate("""async () => {
          const t = localStorage.getItem('lumen.token') || sessionStorage.getItem('lumen.token');
          const holen = async w => (await fetch('/api/v1' + w, { headers: { Authorization: 'Bearer ' + t } })).json();
          const s = await holen('/items?kind=series');
          const serie = (s.items || s).find(x => x.title.startsWith('Zweiteiler'));
          if (!serie) return null;
          const d = await holen('/items/' + serie.id);
          const staffel = (d.seasons || [])[0];
          if (!staffel) return null;
          const f = await holen('/items/' + staffel.id + '/children');
          return (f.items || f).map(x => x.id); }""")
        if not folgen or len(folgen) < 2:
            print("Gemeinsam schauen: keine Serie „Zweiteiler“ mit zwei Folgen — Folgenwechsel übersprungen")
        else:
            # Welcher Titel im Player läuft (app.js zeigt ihn im Kopf).
            FOLGE="() => { const k = document.querySelector('.player .t-caption'); return k ? k.textContent : '' }"
            # Beide schliessen den Film; der Gastgeber startet Folge 1 und
            # erzeugt einen neuen Code.
            pg.mouse.move(700,450); pg.click("[data-stop]")
            g.mouse.move(700,450); g.click("[data-stop]")
            pg.goto(URL+"#/titel/"+folgen[0])
            pg.wait_for_selector("h1.t-hero, [data-play]")
            pg.click("[data-play]")
            pg.wait_for_selector(".player")
            pg.wait_for_timeout(1500)
            pg.mouse.move(700,450)
            pg.click("[data-zusammen]")
            pg.click("[data-zs-starten]")
            expect(d.locator("p.tnum")).to_be_visible()
            code="".join(ch for ch in d.locator("p.tnum").inner_text() if ch.isdigit())
            pg.keyboard.press("Escape")
            g.goto(URL+"#/suche")
            g.click("[data-zusammen-beitreten]")
            g.fill("#zs-code", code)
            g.click("dialog.fenster .fenster-fuss button")
            g.wait_for_selector(".player")
            warte(lambda: beieinander(True) and "Folge 1" in g.evaluate(FOLGE), 25, "laufen bei Folge 1 nicht gemeinsam")
            # Der Gastgeber geht zur nächsten Folge.
            pg.mouse.move(700,450)
            pg.click("[data-naechste-folge]")
            warte(lambda: "Folge 2" in pg.evaluate(FOLGE) and "Folge 2" in g.evaluate(FOLGE), 25, "Gast wechselt nicht zu Folge 2")
            warte(lambda: beieinander(True), 25, "laufen bei Folge 2 nicht gemeinsam")
            # Und die Sitzung gilt weiter: Der Gast hält an, der Gastgeber auch.
            g.mouse.move(700,450); g.keyboard.press("k")
            warte(lambda: beieinander(False), 8, "Pause des Gasts gilt bei Folge 2 nicht")
            pg.screenshot(path=SP+"/14-zusammen-folge2-gastgeber.png"); g.screenshot(path=SP+"/15-zusammen-folge2-gast.png")
        g_ctx.close()
    b.close()
print("Seitenfehler:", fehler)
assert not fehler
print("OK")
