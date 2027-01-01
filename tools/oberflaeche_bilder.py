# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

# Bildschirmfotos der ganzen Web-App für eine Durchsicht von Auge.
#
# Baut bobcine, legt mit FFmpeg kleine Filme und eine Serie an, startet eine
# TMDb-Attrappe (Titel, Poster, Besetzung, fehlende Folgen — alles erfunden)
# und Bobcine auf 127.0.0.1, richtet drei Profile ein und fotografiert dann
# jede Seite und jeden Zustand in drei Breiten: Desktop (1440), Laptop
# (1280×800) und Handy (390, mit Berührung), auf Wunsch auch „schmal"
# (720, mit Maus) und „tablet" (820, Berührung). Kein Internet nötig.
#
#   python3 tools/oberflaeche_bilder.py [--ziel ORDNER] [--nur MUSTER] [--breiten desktop,laptop,handy]
#
# Braucht Go, FFmpeg und Playwright mit Chromium; Pillow macht schönere
# Poster, ohne geht es auch. Mit --axe prüft axe-core jede Seite auf die
# Regeln von WCAG 2 A und AA (Kontrast, Namen, Rollen) — die Funde stehen
# im Bericht unter „barrieren". Am Ende stehen im Zielordner die Bilder
# (<breite>-<seite>.png) und bericht.json mit allen Fehlern aus der Konsole
# und allen fehlgeschlagenen Anfragen je Seite. Der Rückgabewert ist 1,
# wenn die Konsole Fehler zeigte.
import argparse, atexit, hashlib, io, json, os, re, shutil, socket, struct, subprocess, sys, tempfile, threading, time
import urllib.parse, urllib.request, zlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

WURZEL = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PASSWORT = "einsehrgutespasswort"
PIN = "2468"

arg = argparse.ArgumentParser(description="Bildschirmfotos der Web-App")
arg.add_argument("--ziel", default="", help="Ordner für Bilder und Bericht (sonst ein neuer unter /tmp)")
arg.add_argument("--nur", default="", help="nur Seiten, deren Name diesen Text enthält (mehrere mit Komma)")
arg.add_argument("--breiten", default="desktop,laptop,handy,desktop-hell,handy-hell",
                 help="Breiten, mit „-hell“ in der hellen Darstellung")
arg.add_argument("--chrome", default="", help="Pfad zu einem Chrome/Chromium statt dem von Playwright")
arg.add_argument("--zufall", default="", help="feste Zahl für Math.random (0–1): immer derselbe Titel oben auf der Startseite")
arg.add_argument("--axe", default="", help="Pfad zu axe.min.js (npm i axe-core): prüft jede Seite auf WCAG 2 A/AA")
ARG = arg.parse_args()
ARBEIT = tempfile.mkdtemp(prefix="bobcine-bilder-")
ZIEL = ARG.ziel or ARBEIT + "/bilder"
os.makedirs(ZIEL, exist_ok=True)
BREITEN = {"desktop": dict(width=1440, height=900), "laptop": dict(width=1280, height=800),
           "handy": dict(width=390, height=844, touch=True),
           # Ein schmales Fenster am Computer (Windows-App halb so breit):
           # mit Maus, also mit Verwaltung.
           "schmal": dict(width=720, height=860), "tablet": dict(width=820, height=1180, touch=True),
           # Handy quer mit Kerbe: Die Ränder links, rechts und unten kommen
           # wie auf dem iPhone über env(safe-area-inset-…).
           "handy-quer": dict(width=844, height=390, touch=True, rand=dict(left=47, right=47, bottom=21)),
           "handy-kerbe": dict(width=402, height=874, touch=True, rand=dict(top=59, bottom=34)),
           "handy-klein": dict(width=320, height=568, touch=True),
           "tablet-quer": dict(width=1180, height=820, touch=True)}

def gewuenscht(name):
    """--nur: Gilt die Seite? Mehrere Muster mit Komma, eines muss passen."""
    return not ARG.nur or any(m and m in name for m in ARG.nur.split(","))

prozesse = []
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

# ------------------------------------------------------------- Testdaten
# Alles erfunden. Lange deutsche Titel mit Absicht: Sie zeigen, wo die
# Oberfläche abschneidet oder umbricht.
PERSONEN = {
    9001: ("Anna Keller", "1984-03-12", "Luzern, Schweiz"),
    9002: ("Marco Brunner", "1979-11-02", "Bern, Schweiz"),
    9003: ("Lea Steiner", "1991-06-30", "Zürich, Schweiz"),
    9004: ("Jonas Meier", "1988-01-17", "Basel, Schweiz"),
    9005: ("Sophie Graf", "1995-09-09", "St. Gallen, Schweiz"),
    9006: ("Luca Bernasconi", "1972-04-21", "Lugano, Schweiz"),
}
BESETZUNG = [9001, 9002, 9003, 9004, 9005, 9006]
FILME = {  # id: (titel, jahr, minuten, genres, reihe)
    101: ("Sonne über Zürich", 2020, 104, ["Drama", "Liebesfilm"], None),
    102: ("Nachtzug nach Lugano", 2013, 111, ["Thriller"], None),
    103: ("Alpenglühen", 2022, 96, ["Abenteuer", "Familie"], None),
    104: ("Das ausserordentlich lange und abenteuerliche Leben des Herrn Bartholomäus Grünspan", 2019, 158, ["Komödie", "Drama"], None),
    105: ("Ein Sommer am See", 2018, 89, ["Liebesfilm"], None),
    106: ("Föhnsturm", 2021, 101, ["Action", "Thriller"], None),
    107: ("Die Brücke am Fluss", 2016, 122, ["Drama"], None),
    201: ("Der Ring des Nordens: Die Gefährten", 2001, 178, ["Fantasy", "Abenteuer"], 900),
    202: ("Der Ring des Nordens: Die zwei Türme", 2002, 179, ["Fantasy", "Abenteuer"], 900),
    203: ("Der Ring des Nordens: Die Rückkehr", 2003, 201, ["Fantasy", "Abenteuer"], 900),  # fehlt in der Mediathek
}
REIHEN = {900: "Der Ring des Nordens – Filmreihe"}
SERIEN = {  # id: (titel, jahr, staffeln, folgen je staffel, genres)
    501: ("Bergwacht", 2015, 3, 6, ["Drama", "Krimi"]),
    502: ("Kommissar Huber ermittelt in der Innerschweiz", 2019, 1, 3, ["Krimi"]),
}
# Nur bei TMDb, nicht in der Mediathek: für Wünsche und die Personenseite.
FREMD_FILME = {301: ("Gletscherblut", 2010), 302: ("Die stille Stunde", 2017), 303: ("Zwischen den Gipfeln", 2024),
               304: ("Wintersonne", 2022)}
LOKAL_FILME = [101, 102, 103, 104, 105, 106, 107, 201, 202]
# Bergwacht: Staffel 1 ganz, Staffel 2 lückenhaft, Staffel 3 fehlt.
LOKAL_FOLGEN = {501: {1: [1, 2, 3, 4, 5, 6], 2: [1, 2, 4]}, 502: {1: [1, 2, 3]}}

TEXT = ("Als ein Unwetter das Tal von der Aussenwelt abschneidet, müssen die Bewohner des kleinen Dorfes "
        "zusammenhalten. Alte Geheimnisse kommen ans Licht, und nicht jeder ist, wer er zu sein scheint.")

def farbe(name):
    h = hashlib.sha1(name.encode()).digest()
    return (40 + h[0] % 150, 30 + h[1] % 120, 60 + h[2] % 160)

def bild(name, breite, hoehe, text=""):
    """Ein JPEG mit Verlauf und Titel — mit Pillow, sonst ein schlichtes PNG."""
    try:
        from PIL import Image, ImageDraw, ImageFont
    except ImportError:
        r, g, b = farbe(name)
        roh = b"".join(b"\x00" + bytes([r, g * y // hoehe % 256, b]) * breite for y in range(hoehe))
        def st(t, d): return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
        return b"\x89PNG\r\n\x1a\n" + st(b"IHDR", struct.pack(">IIBBBBB", breite, hoehe, 8, 2, 0, 0, 0)) + st(b"IDAT", zlib.compress(roh)) + st(b"IEND", b"")
    r, g, b = farbe(name)
    im = Image.new("RGB", (breite, hoehe))
    d = ImageDraw.Draw(im)
    for y in range(hoehe):
        f = y / hoehe
        d.line([(0, y), (breite, y)], fill=(int(r * (1 - f) + 10 * f), int(g * (1 - f) + 12 * f), int(b * (1 - f) + 20 * f)))
    d.ellipse([breite * .55, hoehe * .1, breite * 1.2, hoehe * .1 + breite * .65], fill=(min(255, r + 60), min(255, g + 50), min(255, b + 40)))
    if text:
        try:
            font = ImageFont.truetype("DejaVuSans-Bold.ttf", max(14, breite // 14))
        except OSError:
            font = ImageFont.load_default()
        zeilen, zeile = [], ""
        for wort in text.split():
            if len(zeile + " " + wort) > 16 and zeile:
                zeilen.append(zeile); zeile = wort
            else:
                zeile = (zeile + " " + wort).strip()
        zeilen.append(zeile)
        y = hoehe * .62
        for z in zeilen[:4]:
            d.text((breite * .08, y), z, fill=(255, 255, 255), font=font)
            y += breite // 12
    puffer = io.BytesIO()
    im.save(puffer, "JPEG", quality=82)
    return puffer.getvalue()

def bildpfad(art, i):
    return "/%s%d.jpg" % (art, i)

def besetzung(i):
    return [{"id": p, "name": PERSONEN[p][0], "character": ["Mara", "Kommissar Lenz", "Nina", "Tobias", "Frau Imhof", "Don Carlo"][k],
             "profile_path": bildpfad("person", p), "order": k} for k, p in enumerate(BESETZUNG[(i % 3):] + BESETZUNG[:(i % 3)])]

def film_json(i, mehr=False):
    t, j, mi, ge, re_ = FILME[i] if i in FILME else (FREMD_FILME[i] + (95, ["Drama"], None))
    d = {"id": i, "title": t, "original_title": t, "original_language": "de", "overview": TEXT,
         "release_date": "%d-05-01" % j, "poster_path": bildpfad("poster", i), "backdrop_path": bildpfad("backdrop", i),
         "popularity": 50.0 - i / 100, "vote_average": 6.5 + (i % 7) / 3, "vote_count": 1200, "media_type": "movie"}
    if mehr:
        d.update({"runtime": mi, "genres": [{"name": g} for g in ge], "imdb_id": "tt%07d" % i,
                  "belongs_to_collection": {"id": re_, "name": REIHEN[re_]} if re_ else None,
                  "credits": {"cast": besetzung(i)},
                  "releases": {"countries": [{"iso_3166_1": "CH", "certification": "12"}]},
                  "translations": {"translations": []}})
    return d

def serie_json(i, mehr=False):
    t, j, st, fo, ge = SERIEN[i]
    d = {"id": i, "name": t, "original_name": t, "original_language": "de", "overview": TEXT,
         "first_air_date": "%d-01-20" % j, "poster_path": bildpfad("poster", i), "backdrop_path": bildpfad("backdrop", i),
         "popularity": 80.0, "origin_country": ["CH"], "vote_average": 8.1, "vote_count": 4000, "media_type": "tv"}
    if mehr:
        d.update({"genres": [{"name": g} for g in ge], "last_air_date": "%d-12-01" % (j + st), "status": "Returning Series",
                  "in_production": True, "number_of_seasons": st,
                  "seasons": [{"season_number": n, "episode_count": fo, "name": "Staffel %d" % n, "air_date": "%d-01-20" % (j + n - 1)}
                              for n in range(1, st + 1)],
                  "credits": {"cast": besetzung(i)}, "external_ids": {"imdb_id": "tt9%06d" % i, "tvdb_id": i},
                  "content_ratings": {"results": [{"iso_3166_1": "CH", "rating": "12"}]}, "translations": {"translations": []}})
    return d

def folge_json(i, s, e):
    namen = ["Der Anfang", "Lawinengefahr", "Spuren im Schnee", "Die Hütte", "Nebel über dem Pass",
             "Ein ausserordentlich langer Folgentitel, der in keine Zeile passt"]
    return {"episode_number": e, "season_number": s, "name": namen[(e - 1) % len(namen)], "overview": TEXT,
            "air_date": "%d-%02d-01" % (SERIEN[i][1] + s - 1, e), "runtime": 47, "still_path": "/still%d_%d_%d.jpg" % (i, s, e),
            "vote_average": 7.9, "translations": {"translations": []}}

def staffel_json(i, s):
    return {"season_number": s, "name": "Staffel %d" % s, "poster_path": bildpfad("poster", i),
            "air_date": "%d-01-20" % (SERIEN[i][1] + s - 1),
            "episodes": [folge_json(i, s, e) for e in range(1, SERIEN[i][3] + 1)]}

def suche(text, katalog):
    t = text.lower().strip()
    return [i for i, v in katalog.items() if t and (t == v[0].lower() or t in v[0].lower())]

class Attrappe(BaseHTTPRequestHandler):
    """Antwortet wie TMDb (api.themoviedb.org/3) und wie dessen Bildserver."""
    def log_message(self, *a): pass

    def senden(self, daten, code=200, art="application/json"):
        roh = daten if isinstance(daten, bytes) else json.dumps(daten).encode()
        self.send_response(code)
        self.send_header("Content-Type", art)
        self.send_header("Content-Length", str(len(roh)))
        self.end_headers()
        self.wfile.write(roh)

    def do_GET(self):
        u = urllib.parse.urlparse(self.path)
        p, q = u.path, urllib.parse.parse_qs(u.query)
        query = (q.get("query") or [""])[0]
        m = re.fullmatch(r"/img/w\d+/(poster|backdrop|person|still)(\d+(?:_\d+_\d+)?)\.jpg", p)
        if m:
            art, nr = m.group(1), m.group(2)
            hauptnr = int(nr.split("_")[0])
            titel = ""
            if art in ("poster", "backdrop"):
                titel = (FILME.get(hauptnr) or SERIEN.get(hauptnr) or FREMD_FILME.get(hauptnr) or ("",))[0]
            if art == "person":
                titel = PERSONEN.get(hauptnr, ("",))[0]
            groesse = {"poster": (500, 750), "backdrop": (1280, 720), "person": (342, 513), "still": (780, 439)}[art]
            return self.senden(bild(art + nr, *groesse, titel if art != "backdrop" else ""), art="image/jpeg")
        if p == "/authentication":
            return self.senden({"success": True})
        if p == "/search/movie":
            return self.senden({"results": [film_json(i) for i in suche(query, {**FILME, **FREMD_FILME})]})
        if p == "/search/tv":
            return self.senden({"results": [serie_json(i) for i in suche(query, SERIEN)]})
        if p == "/search/multi":
            return self.senden({"results": [film_json(i) for i in suche(query, {**FILME, **FREMD_FILME})]
                                + [serie_json(i) for i in suche(query, SERIEN)]})
        if p == "/search/person":
            return self.senden({"results": [{"id": k, "name": v[0], "profile_path": bildpfad("person", k), "popularity": 10,
                                             "known_for_department": "Acting"} for k, v in PERSONEN.items() if v[0].lower() == query.lower()]})
        m = re.fullmatch(r"/person/(\d+)", p)
        if m and int(m.group(1)) in PERSONEN:
            n, geb, ort = PERSONEN[int(m.group(1))]
            return self.senden({"id": int(m.group(1)), "name": n, "birthday": geb, "place_of_birth": ort,
                                "biography": n + " wuchs in der Zentralschweiz auf und stand schon als Kind auf der Bühne. "
                                + "Nach der Schauspielschule in Zürich folgten Rollen in Film und Fernsehen. " * 3,
                                "translations": {"translations": []}})
        m = re.fullmatch(r"/person/(\d+)/combined_credits", p)
        if m:
            liste = [dict(film_json(i), character="Mara", genre_ids=[18]) for i in list(FREMD_FILME) + LOKAL_FILME[:3]]
            liste.append(dict(serie_json(501), character="Nina", episode_count=12, genre_ids=[18]))
            return self.senden({"cast": liste})
        m = re.fullmatch(r"/movie/(\d+)", p)
        if m and (int(m.group(1)) in FILME or int(m.group(1)) in FREMD_FILME):
            return self.senden(film_json(int(m.group(1)), True))
        m = re.fullmatch(r"/(movie|tv)/(\d+)/(alternative_titles|translations|images|videos|external_ids)", p)
        if m:
            return self.senden({"titles": [], "results": [], "translations": [], "posters": [], "backdrops": [], "logos": []})
        m = re.fullmatch(r"/tv/(\d+)", p)
        if m and int(m.group(1)) in SERIEN:
            i = int(m.group(1))
            d = serie_json(i, True)
            # Staffeln als Anhang („season/2"), wie TMDb sie mitliefert.
            for teil in (q.get("append_to_response") or [""])[0].split(","):
                if teil.startswith("season/"):
                    d[teil] = staffel_json(i, int(teil[7:]))
            return self.senden(d)
        m = re.fullmatch(r"/tv/(\d+)/season/(\d+)", p)
        if m and int(m.group(1)) in SERIEN:
            return self.senden(staffel_json(int(m.group(1)), int(m.group(2))))
        m = re.fullmatch(r"/tv/(\d+)/season/(\d+)/episode/(\d+)", p)
        if m and int(m.group(1)) in SERIEN:
            return self.senden(folge_json(*map(int, m.groups())))
        m = re.fullmatch(r"/collection/(\d+)(/translations)?", p)
        if m and int(m.group(1)) in REIHEN:
            i = int(m.group(1))
            return self.senden({"id": i, "name": REIHEN[i], "overview": "Drei Filme über eine Reise in den hohen Norden.",
                                "poster_path": bildpfad("poster", 201), "backdrop_path": bildpfad("backdrop", 202),
                                "parts": [film_json(k) for k, v in FILME.items() if v[4] == i], "translations": []})
        if p.startswith("/find/"):
            return self.senden({"movie_results": [], "tv_results": []})
        return self.senden({"status_message": "nicht gefunden", "status_code": 34}, 404)

def medien_anlegen():
    """Kleine, echte Dateien: H.264/AAC, zwei Tonspuren, zwei Untertitel."""
    roh = ARBEIT + "/roh"
    os.makedirs(roh, exist_ok=True)
    for sprache, text in (("deu", "Guten Abend."), ("eng", "Good evening.")):
        with open("%s/%s.srt" % (roh, sprache), "w") as f:
            f.write("1\n00:00:01,000 --> 00:00:20,000\n%s Eine Untertitelzeile zum Ansehen.\n" % text)
    muster = roh + "/muster.mkv"
    subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25:duration=30",
                    "-f", "lavfi", "-i", "sine=frequency=440:duration=30", "-f", "lavfi", "-i", "sine=frequency=550:duration=30",
                    "-i", roh + "/deu.srt", "-i", roh + "/eng.srt",
                    "-map", "0:v", "-map", "1:a", "-map", "2:a", "-map", "3:s", "-map", "4:s",
                    "-c:v", "libx264", "-preset", "veryfast", "-g", "50", "-pix_fmt", "yuv420p", "-c:a", "aac", "-c:s", "srt",
                    "-metadata:s:a:0", "language=deu", "-metadata:s:a:1", "language=eng",
                    "-metadata:s:s:0", "language=deu", "-metadata:s:s:1", "language=eng", "-shortest", muster], check=True)
    filme = ARBEIT + "/medien/filme"
    os.makedirs(filme, exist_ok=True)
    for i in LOKAL_FILME:
        t, j = FILME[i][0], FILME[i][1]
        os.link(muster, "%s/%s (%d).mkv" % (filme, t.replace(":", " -"), j))
    os.link(muster, filme + "/Unbekanntes Video (1999).mkv")  # bleibt ohne Treffer: Warteliste
    serien = ARBEIT + "/medien/serien"
    for i, staffeln in LOKAL_FOLGEN.items():
        for s, folgen in staffeln.items():
            ordner = "%s/%s/Staffel %d" % (serien, SERIEN[i][0], s)
            os.makedirs(ordner, exist_ok=True)
            for e in folgen:
                os.link(muster, "%s/%s S%02dE%02d.mkv" % (ordner, SERIEN[i][0], s, e))
    return filme, serien

class Bobcine:
    def __init__(self):
        self.url = ""
        self.token = ""

    def anfrage(self, methode, weg, daten=None, token=None, kopf=None):
        req = urllib.request.Request(self.url.rstrip("/") + "/api/v1" + weg, method=methode,
            data=json.dumps(daten).encode() if daten is not None else None,
            headers={"Content-Type": "application/json", **({"Authorization": "Bearer " + (token or self.token)} if (token or self.token) else {}), **(kopf or {})})
        with urllib.request.urlopen(req, timeout=30) as r:
            roh = r.read()
            return json.loads(roh) if roh else None

    def liste(self, weg):
        d = self.anfrage("GET", weg)
        return d.get("items", d) if isinstance(d, dict) else d

    def starten(self):
        bin_ = ARBEIT + "/bobcine"
        subprocess.run(["go", "build", "-mod=vendor", "-o", bin_, "./cmd/bobcine"], cwd=WURZEL + "/server", check=True)
        filme, serien = medien_anlegen()
        tport = freier_port()
        tmdb = ThreadingHTTPServer(("127.0.0.1", tport), Attrappe)
        threading.Thread(target=tmdb.serve_forever, daemon=True).start()
        port = freier_port()
        self.url = "http://127.0.0.1:%d/" % port
        daten = ARBEIT + "/daten"
        os.makedirs(daten)
        env = dict(os.environ, BOBCINE_ADDR="127.0.0.1:%d" % port, BOBCINE_DATA=daten, BOBCINE_HEIMNETZ="127.0.0.1",
                   BOBCINE_TMDB_URL="http://127.0.0.1:%d" % tport, BOBCINE_TMDB_IMG_URL="http://127.0.0.1:%d/img" % tport,
                   BOBCINE_OMDB_URL="http://127.0.0.1:9", BOBCINE_UPDATE_API="http://127.0.0.1:9",
                   BOBCINE_OPENSUBTITLES_URL="http://127.0.0.1:9", TZ="Europe/Zurich")
        prozesse.append(subprocess.Popen([bin_], env=env, stdout=open(ARBEIT + "/bobcine.log", "w"), stderr=subprocess.STDOUT))
        for _ in range(300):
            try:
                self.anfrage("GET", "/hello"); break
            except Exception:
                time.sleep(0.1)
        else:
            sys.exit("Bobcine startet nicht — siehe " + ARBEIT + "/bobcine.log")
        self.token = self.anfrage("POST", "/setup", {"name": "Alex", "password": PASSWORT, "deviceName": "Bilder",
                                                     "deviceKind": "browser"})["token"]
        self.anfrage("PUT", "/admin/metadata", {"tmdbKey": "eyJattrappe", "language": "de-CH", "region": "CH"})
        for name, art, pfad, mindest in (("Filme", "movie", filme, len(LOKAL_FILME) + 1), ("Serien", "series", serien, 12)):
            lib = self.anfrage("POST", "/admin/libraries", {"name": name, "kind": art, "path": pfad})
            self.anfrage("POST", "/admin/libraries/%s/scan" % lib["id"], {})
            art_ = "movie" if art == "movie" else "episode"
            for _ in range(600):
                if len(self.liste("/items?kind=%s&limit=200" % art_)) >= mindest: break
                time.sleep(0.2)
        # Warten, bis die Metadaten da sind (Poster des langen Titels).
        for _ in range(300):
            filme_ = self.liste("/items?kind=movie&limit=200")
            if sum(1 for f in filme_ if f.get("poster")) >= len(LOKAL_FILME): break
            time.sleep(0.3)
        # Weitere Profile: Mia mit PIN, Gast ohne Schutz.
        for name, art, geheim in (("Mia", "pin", PIN), ("Gast", "none", "")):
            try:
                code = self.anfrage("POST", "/admin/invites", {"days": 7})["code"]
                self.anfrage("POST", "/invite/redeem", {"code": code, "name": name, "lockKind": art, "secret": geheim,
                                                        "deviceName": "Bilder", "deviceKind": "browser"}, token="-")
            except Exception as e:
                print("Profil %s nicht angelegt: %s" % (name, e))
        # Weiterschauen, Merkliste, ein Wunsch.
        filme_ = {f["title"]: f for f in self.liste("/items?kind=movie&limit=200")}
        for titel, ms in (("Sonne über Zürich", 1200000), ("Föhnsturm", 2900000)):
            if titel in filme_:
                self.anfrage("POST", "/items/%s/progress" % filme_[titel]["id"], {"positionMs": ms, "durationMs": 6000000})
        for titel in ("Alpenglühen", "Die Brücke am Fluss"):
            if titel in filme_:
                self.anfrage("PUT", "/watchlist/%s" % filme_[titel]["id"])
        try:
            self.anfrage("POST", "/wishes", {"title": "Gletscherblut", "year": 2010, "tmdbId": 301, "art": "movie"})
        except Exception as e:
            print("Wunsch nicht angelegt:", e)
        self.viele_wuensche(daten)
        return self

    def viele_wuensche(self, daten):
        """Wie auf einem echten Server: Hunderte einzelne Wünsche für wenige
        Titel — eine Serie Folge um Folge, dazu alte Wünsche ohne Kennung.
        Direkt in die Datenbank: Über die Schnittstelle bräuchte es dafür
        die Serien in der Mediathek."""
        konten = {a["name"]: a["id"] for a in self.anfrage("GET", "/admin/accounts")}
        alex, mia = konten.get("Alex"), konten.get("Mia")
        if not alex or not mia:
            return
        tag = int(time.time()) // 86400 * 86400
        zeilen = []
        def dazu(konto, titel, jahr, art=None, tmdb=None, staffel=None, folge=None, stand="open", tage=0, poster=None):
            zeilen.append(("bild%04d" % len(zeilen), konto, titel, jahr, stand, tag - tage * 86400, tag - tage * 86400, art, tmdb, staffel, folge, poster))
        for f in (3, 5, 6):
            dazu(alex, "Bergwacht", 2015, "series", "501", 2, f, tage=1, poster="/poster501.jpg")
        lang = "Das ausserordentlich lange und abenteuerliche Leben des Herrn Bartholomäus Grünspan"
        for f in list(range(4, 25)) + [27, 29]:
            dazu(mia, "Hafen der verlorenen Schiffe", 2011, "series", "601", 1, f, tage=2, poster="/poster601.jpg")
        for f in range(1, 10):
            dazu(mia, "Hafen der verlorenen Schiffe", 2011, "series", "601", 2, f, tage=2, stand="working" if f < 3 else "open", poster="/poster601.jpg")
        for s in (2, 3):
            dazu(mia, lang, 2019, "series", "602", s, None, tage=3)
        dazu(mia, "Die stille Stunde", 2017, "movie", "302", tage=4, poster="/poster302.jpg")
        dazu(mia, "die Stille stunde", 2017, tage=5)
        dazu(alex, "Zwischen den Gipfeln", 2024, "movie", "303", tage=6, stand="done", poster="/poster303.jpg")
        dazu(mia, "Zwischen den Gipfeln", 2024, "movie", "303", tage=6, stand="done", poster="/poster303.jpg")
        dazu(mia, "Der letzte Zug", None, tage=7, stand="declined")
        for i in range(60):
            dazu(mia, "Wunschtitel Nummer %d" % (i + 1), 1960 + i, "movie", str(7000 + i), tage=8 + i)
        import sqlite3
        db = sqlite3.connect(max((os.path.join(daten, n) for n in os.listdir(daten) if n.endswith(".db")), key=os.path.getsize), timeout=20)
        with db:
            db.executemany("INSERT INTO wish (id, account_id, title, year, state, created_at, updated_at, art, tmdb_id, staffel, folge, poster) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)", zeilen)
        db.close()

# ------------------------------------------------------------- Fotos
bericht = {}
falsch = []  # Schritte, die nicht dort ankamen, wo sie sollten
def merke_fehler(text):
    print("  FALSCH:", text)
    falsch.append(text)

def main():
    from playwright.sync_api import sync_playwright
    b = Bobcine().starten()
    print("Bobcine läuft auf", b.url, "— Arbeitsordner", ARBEIT)
    ids = {f["title"]: f["id"] for f in b.liste("/items?kind=movie&limit=200")}
    serien = {s["title"]: s["id"] for s in b.liste("/items?kind=series&limit=50")}
    with sync_playwright() as p:
        start = dict(executable_path=ARG.chrome) if ARG.chrome else {}
        browser = p.chromium.launch(**start)
        for breite in [x for x in ARG.breiten.split(",") if x]:
            vp = BREITEN[breite.removesuffix("-hell")]
            touch = vp.get("touch", False)
            ctx = browser.new_context(viewport={"width": vp["width"], "height": vp["height"]}, has_touch=touch,
                                      is_mobile=touch, device_scale_factor=1, locale="de-CH", reduced_motion="reduce",
                                      color_scheme="light" if breite.endswith("-hell") else "dark",
                                      # axe kommt als eingeschobenes Skript; das verbietet die CSP sonst.
                                      bypass_csp=bool(ARG.axe))
            if ARG.zufall:
                ctx.add_init_script("Math.random = () => %f" % float(ARG.zufall))
            pg = ctx.new_page()
            if vp.get("rand"):
                ctx.new_cdp_session(pg).send("Emulation.setSafeAreaInsetsOverride", {"insets": vp["rand"]})
            aktuell = {"name": ""}
            def merken(art, text):
                eintrag = bericht.setdefault("%s-%s" % (breite, aktuell["name"]), {"konsole": [], "anfragen": []})
                eintrag[art].append(text)
            pg.on("console", lambda m: m.type in ("error", "warning") and merken("konsole", "%s: %s" % (m.type, m.text)))
            pg.on("pageerror", lambda e: merken("konsole", "pageerror: %s" % e))
            pg.on("requestfailed", lambda r: merken("anfragen", "%s %s (%s)" % (r.method, r.url, r.failure)))
            pg.on("response", lambda r: r.status >= 400 and merken("anfragen", "%d %s %s" % (r.status, r.request.method, r.url)))
            fotos(pg, b, breite, touch, ids, serien, aktuell)
            ctx.close()
            if breite.removesuffix("-hell") in ("desktop", "laptop", "schmal", "tablet"):
                windowsapp(browser, b, breite, vp, ids, serien)
            if breite in ("desktop", "laptop", "schmal"):
                serverwahl(browser, breite, vp)
        browser.close()
    with open(ZIEL + "/bericht.json", "w") as f:
        json.dump(bericht, f, ensure_ascii=False, indent=1)
    # Absichtlich herbeigeführt: falsche PIN, Server weg, gelöschter Titel.
    erwartet = ("-pin", "-offline", "-nicht-gefunden", "-konto-loeschen-fehler")
    schlecht = {k: v for k, v in bericht.items() if not k.endswith(erwartet) and any("error" in x for x in v["konsole"])}
    print("Bilder in", ZIEL)
    for k, v in sorted(bericht.items()):
        for x in v["konsole"] + v["anfragen"]:
            print("  %s: %s" % (k, x[:240]))
        for f in v.get("fokus", []):
            print("  %s: Fokus unsichtbar: %s" % (k, f))
        for f in v.get("barrieren", []):
            print("  %s: %s (%s) %s" % (k, f["regel"], f["gewicht"], "; ".join(x[0] for x in f["stellen"])[:240]))
    for x in falsch:
        print("  FALSCH: " + x)
    return 1 if schlecht or falsch else 0

def ruhig(pg, ms=500):
    try: pg.wait_for_load_state("networkidle", timeout=5000)
    except Exception: pass
    # Bilder fertig laden lassen, sonst sind Poster halb da.
    try:
        pg.wait_for_function("() => [...document.images].every(i => i.complete)", timeout=5000)
    except Exception: pass
    pg.wait_for_timeout(ms)

def foto(pg, breite, name, aktuell, unten=True):
    if not gewuenscht(name):
        return
    if name and not name.startswith("player"):
        v = pg.viewport_size
        pg.mouse.move(v["width"] - 2, v["height"] - 2)
    ruhig(pg)
    pg.screenshot(path="%s/%s-%s.png" % (ZIEL, breite, name))
    bericht.setdefault("%s-%s" % (breite, name), {"konsole": [], "anfragen": []})["titel"] = pg.title()
    unsichtbar = pg.evaluate(UNSICHTBARER_FOKUS)
    if unsichtbar:
        bericht.setdefault("%s-%s" % (breite, name), {"konsole": [], "anfragen": []})["fokus"] = unsichtbar
    if ARG.axe:
        barrieren(pg, "%s-%s" % (breite, name))
    # Lange Seiten: weitere Bilder, Bildschirm um Bildschirm (die App
    # scrollt in .page, nicht im Dokument) — höchstens fünf.
    if not unten:
        return
    hoehen = pg.evaluate("() => { const s = document.querySelector('.page'); return s ? [s.scrollHeight, s.clientHeight] : [0, 0] }")
    schritt = max(200, hoehen[1] - 120)
    nr, oben = 2, schritt
    while hoehen[0] > hoehen[1] + 40 and oben < hoehen[0] - 40 and nr <= 5:
        pg.evaluate("y => { document.querySelector('.page').scrollTop = y }", oben)
        ruhig(pg, 250)
        pg.screenshot(path="%s/%s-%s-%d.png" % (ZIEL, breite, name, nr))
        if oben >= hoehen[0] - hoehen[1]:
            break
        nr, oben = nr + 1, oben + schritt
    pg.evaluate("() => { const s = document.querySelector('.page'); if (s) s.scrollTop = 0 }")

# Was Tab erreicht, aber nicht zu sehen ist — auch nicht mit dem Fokus
# darauf (durchsichtig, ohne Grösse). Der Fokus wird dafür kurz gesetzt und
# danach zurückgegeben.
UNSICHTBARER_FOKUS = """() => {
  const vorher = document.activeElement;
  const sel = 'a[href], button:not([disabled]), input:not([disabled]):not([type=hidden]), select:not([disabled]), textarea:not([disabled]), summary, [tabindex]';
  const durchsichtig = el => { for (let e = el; e && e !== document.documentElement; e = e.parentElement) {
      const st = getComputedStyle(e); if (st.opacity === '0' || st.visibility === 'hidden') return true; } return false; };
  const funde = [];
  // Ist ein modaler Dialog offen, ist alles dahinter träge (inert) und
  // nimmt keinen Fokus — dann zählt nur, was im Dialog steht.
  const modal = [...document.querySelectorAll('dialog[open]')].find(d => d.matches(':modal'));
  for (const el of (modal || document).querySelectorAll(sel)) {
    if (el.tabIndex < 0 || el.closest('[inert], [hidden], [aria-hidden=true] [tabindex="-1"]') || !el.getClientRects().length) continue;
    if (!durchsichtig(el)) { const r = el.getBoundingClientRect(); if (r.width > 1 && r.height > 1) continue; }
    // focusVisible: so, wie mit der Tastatur — nach einem Mausklick zeigte
    // Chrome bei einem Aufruf von focus() sonst kein :focus-visible.
    el.focus({ preventScroll: true, focusVisible: true });
    const r = el.getBoundingClientRect();
    // Ein durchsichtiges Feld in einer Kapsel (Hochladen, Segment) zeigt den
    // Rahmen an der Kapsel (:focus-within, :has) — das zählt als sichtbar.
    let rahmen = false;
    for (let e = el.parentElement, n = 0; e && n < 3 && !rahmen; e = e.parentElement, n++) {
      const st = getComputedStyle(e);
      rahmen = st.outlineStyle !== 'none' && parseFloat(st.outlineWidth) > 0 && !durchsichtig(e);
    }
    if (!rahmen && (durchsichtig(el) || r.width <= 1 || r.height <= 1))
      funde.push((el.tagName + '.' + String(el.className).split(' ')[0] + ' ' + (el.getAttribute('aria-label') || el.textContent.trim() ||
        [el.type, el.name].filter(Boolean).join(' '))).slice(0, 80));
  }
  if (vorher && vorher.focus) vorher.focus({ preventScroll: true });
  return [...new Set(funde)];
}"""

def barrieren(pg, schluessel):
    if not pg.evaluate("() => !!window.axe"):
        pg.add_script_tag(path=ARG.axe)
    funde = pg.evaluate("""async () => {
        const r = await axe.run(document, { runOnly: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'] });
        return r.violations.map(v => ({ regel: v.id, gewicht: v.impact, hilfe: v.help,
            stellen: v.nodes.slice(0, 6).map(n => [n.target.join(' '), (n.failureSummary || '').split('\\n').slice(1, 2).join('')]) })) }""")
    if funde:
        bericht.setdefault(schluessel, {"konsole": [], "anfragen": []})["barrieren"] = funde

def seite(pg, b, adresse):
    pg.evaluate("a => { location.hash = a }", adresse)
    pg.wait_for_timeout(200)

def fotos(pg, b, breite, touch, ids, serien, aktuell):
    def schuss(name, unten=True):
        aktuell["name"] = name
        foto(pg, breite, name, aktuell, unten)
    def zu(name, adresse, unten=True):
        if not gewuenscht(name): return
        aktuell["name"] = name
        seite(pg, b, adresse)
        foto(pg, breite, name, aktuell, unten)

    def erwartet_seite(text):
        """Zeigt die Seite wirklich, was sie soll? Ein Bild von der falschen
        Seite beweist nichts — darum die Überschrift prüfen."""
        h1 = (pg.locator("main h1").first.text_content() or "").strip() if pg.locator("main h1").count() else ""
        if text.lower() not in h1.lower():
            merke_fehler("%s-%s: Überschrift „%s“ statt „%s“" % (breite, aktuell["name"], h1, text))
            return False
        return True

    aktuell["name"] = "profile"
    pg.goto(b.url)
    pg.wait_for_selector("[data-pick]")
    schuss("profile")
    # PIN-Eingabe (Mia), falsche PIN
    pg.click("[data-pick]:has-text('Mia')")
    pg.wait_for_selector("input[name=secret]")
    schuss("pin")
    pg.fill("input[name=secret]", "0000")
    pg.press("input[name=secret]", "Enter")
    pg.wait_for_selector(".err:not(:empty)")
    schuss("pin-falsch")
    pg.click("[data-go=profiles]")
    pg.click("[data-pick]:has-text('Alex')")
    pg.wait_for_selector("input[name=secret]")
    schuss("passwort")
    pg.fill("input[name=secret]", PASSWORT)
    pg.press("input[name=secret]", "Enter")
    pg.wait_for_selector(".hero")
    schuss("start")
    zu("filme", "#/filme")
    zu("serien", "#/serien")
    zu("film", "#/titel/" + ids["Sonne über Zürich"])
    lang = [v for k, v in ids.items() if k.startswith("Das ausserordentlich")]
    if lang: zu("film-langer-titel", "#/titel/" + lang[0])
    if "Bergwacht" in serien:
        zu("serie", "#/titel/" + serien["Bergwacht"])
        # Staffel 2 mit fehlenden Folgen, dann die fehlende Staffel 3.
        for nr, name in ((2, "serie-staffel2"), (3, "serie-staffel3-fehlt")):
            knopf = pg.locator("[data-season]").nth(nr - 1)
            if knopf.count():
                knopf.click(); pg.wait_for_timeout(600)
                pg.evaluate("() => document.querySelector('.staffeln')?.scrollIntoView()")
                schuss(name, unten=False)
                pg.evaluate("() => { const s = document.querySelector('.page'); s.scrollTop += s.clientHeight - 120 }")
                schuss(name + "-2", unten=False)
                pg.evaluate("() => { document.querySelector('.page').scrollTop = 0 }")
    reihe = pg.evaluate("""async () => { const t = localStorage.getItem('lumen.token') || sessionStorage.getItem('lumen.token');
        const r = await fetch('/api/v1/collections', { headers: { Authorization: 'Bearer ' + t } }); const d = await r.json();
        return (d.items || d || []).map(x => x.id) }""")
    zu("filmreihen", "#/filmreihen")
    if reihe: zu("filmreihe", "#/filmreihe/" + reihe[0])
    zu("suche-leer", "#/suche")
    zu("suche", "#/suche?q=" + urllib.parse.quote("ring"))
    suche_und_wuensche(pg, b, schuss, aktuell, erwartet_seite)
    zu("suche-ohne-treffer", "#/suche?q=" + urllib.parse.quote("xyzzy"))
    zu("person", "#/person/" + urllib.parse.quote("Anna Keller"))
    pg.wait_for_timeout(1500)
    schuss("person-weitere")
    zu("merkliste", "#/merkliste"); gewuenscht("merkliste") and erwartet_seite("Merkliste")
    zu("favoriten", "#/favoriten"); gewuenscht("favoriten") and erwartet_seite("Favoriten")
    zu("wuensche", "#/wuensche"); gewuenscht("wuensche") and erwartet_seite("Wünsche")
    zu("neuigkeiten", "#/neuigkeiten"); gewuenscht("neuigkeiten") and erwartet_seite("Neuigkeiten")
    zu("ich", "#/ich"); gewuenscht("ich") and erwartet_seite("Alex")
    # Am Handy sind die Einstellungen eigene Seiten (data-einstteil).
    teile = pg.evaluate("() => [...document.querySelectorAll('[data-einstteil]')].map(k => k.dataset.einstteil)")
    for teil in teile:
        seite(pg, b, "#/merkliste"); ruhig(pg, 100)
        seite(pg, b, "#/ich"); ruhig(pg, 200)
        k = pg.locator("[data-einstteil='%s']" % teil).first
        if k.count() and k.is_visible():
            k.click(); pg.wait_for_timeout(400)
            schuss("ich-" + teil)
    zu("listen", "#/listen")
    zu("sammlungen", "#/sammlungen")
    zu("nicht-gefunden", "#/titel/gibtesnicht123")
    # Verwaltung (auf dem Handy: Hinweis „am Computer").
    for name, adr in (("verwaltung", "verwaltung"), ("v-bibliotheken", "verwaltung/bibliotheken"),
                      ("v-konten", "verwaltung/konten"), ("v-aufraeumen", "verwaltung/aufraeumen"),
                      ("v-protokoll", "verwaltung/protokoll"), ("v-updates", "verwaltung/updates"),
                      ("v-metadaten", "verwaltung/metadaten"), ("v-wuensche", "verwaltung/wuensche"),
                      ("v-wiedergaben", "verwaltung/wiedergaben"), ("v-sicherung", "verwaltung/sicherung"),
                      ("v-gruppen", "verwaltung/gruppen"), ("v-sperre", "verwaltung/sperre"),
                      ("v-umwandeln", "verwaltung/umwandeln"), ("v-neukodieren", "verwaltung/neukodieren")):
        if touch and name != "verwaltung":
            continue
        zu(name, "#/" + adr)
        if name == "v-wuensche" and gewuenscht(name): erwartet_seite("Wünsche")
    if not touch:
        aussenwege(pg, schuss)
    # Player: Bedienelemente, Untertitel- und Tonmenü.
    aktuell["name"] = "player"
    seite(pg, b, "#/titel/" + ids["Sonne über Zürich"])
    ruhig(pg)
    knopf = pg.locator(".page [data-play]").first
    if knopf.count():
        knopf.click()
        try:
            pg.wait_for_selector(".player", timeout=10000)
            pg.wait_for_timeout(2500)
            pg.mouse.move(vp_mitte(pg)[0], vp_mitte(pg)[1])
            pg.wait_for_timeout(300)
            schuss("player", unten=False)
            for sel, name in (("[data-spuren=untertitel]", "player-untertitel"), ("[data-spuren=ton]", "player-ton"),
                              ("[data-spuren=qualitaet]", "player-qualitaet"), ("[data-spuren=tempo]", "player-tempo")):
                k = pg.locator(sel).first
                if k.count() and k.is_visible():
                    k.click(); pg.wait_for_timeout(400)
                    schuss(name, unten=False)
                    pg.keyboard.press("Escape"); pg.wait_for_timeout(300)
        except Exception as e:
            print("Player:", e)
        pg.keyboard.press("Escape")
        pg.wait_for_timeout(800)
    # Titelseite: Verwaltungsmenü, Bearbeiten-Fenster, „Zur Liste", Meldung nach „Merken".
    seite(pg, b, "#/titel/" + ids["Sonne über Zürich"])
    ruhig(pg)
    for sel, name in (("[data-mehrmenue]", "menue-verwaltung"), ("[data-fk-bearbeiten]", "fenster-bearbeiten")):
        k = pg.locator(sel).first
        if k.count() and k.is_visible():
            k.click(); pg.wait_for_timeout(500)
            schuss(name, unten=False)
    pg.keyboard.press("Escape"); pg.wait_for_timeout(300)
    # Ein zweites Esc führte zurück (tastatur.js): die Titelseite neu öffnen.
    seite(pg, b, "#/startseite"); ruhig(pg, 200)
    seite(pg, b, "#/titel/" + ids["Sonne über Zürich"]); ruhig(pg)
    k = pg.locator(".page [data-zurliste]").first
    if k.count():
        k.click(); pg.wait_for_timeout(500)
        schuss("fenster-liste", unten=False)
        pg.keyboard.press("Escape"); pg.wait_for_timeout(300)
    k = pg.locator(".page [data-fav]").first
    if k.count():
        k.click(); pg.wait_for_timeout(300)
        schuss("meldung", unten=False)
        k.click(); pg.wait_for_timeout(300)
    # Fokusrahmen für die Tastatur.
    if not touch:
        seite(pg, b, "#/startseite")
        ruhig(pg)
        for _ in range(6):
            pg.keyboard.press("Tab")
        schuss("tastatur-fokus", unten=False)
        for _ in range(8):
            pg.keyboard.press("Tab")
        schuss("tastatur-fokus-2", unten=False)
    # Ladezustand: Antworten bleiben eine Weile aus.
    # (Verzögert im Browser selbst: ein schlafender Route-Handler hielte
    # auch das Bildschirmfoto an.)
    aktuell["name"] = "laden"
    pg.evaluate("""() => { window.__fetch = window.fetch;
        window.fetch = (...a) => new Promise(r => setTimeout(() => r(window.__fetch(...a)), 3000)) }""")
    seite(pg, b, "#/serien")
    pg.wait_for_timeout(900)
    if gewuenscht("laden"):
        pg.screenshot(path="%s/%s-laden.png" % (ZIEL, breite))
    pg.wait_for_timeout(3500)
    pg.evaluate("() => { window.fetch = window.__fetch }")
    # Server weg: Fehlerzustand
    aktuell["name"] = "offline"
    pg.route("**/api/v1/**", lambda r: r.abort())
    seite(pg, b, "#/filme")
    pg.wait_for_timeout(1500)
    schuss("offline", unten=False)
    pg.unroute("**/api/v1/**")
    # Gast sieht keine Bibliothek: leere Zustände.
    pg.evaluate("() => { localStorage.clear(); sessionStorage.clear() }")
    pg.goto(b.url)
    pg.wait_for_selector("[data-pick]")
    pg.click("[data-pick]:has-text('Gast')")
    pg.wait_for_timeout(1500)
    for name, adr in (("leer-start", "#/startseite"), ("leer-merkliste", "#/merkliste"), ("leer-favoriten", "#/favoriten"),
                      ("leer-wuensche", "#/wuensche"), ("leer-neuigkeiten", "#/neuigkeiten"), ("leer-filme", "#/filme"),
                      ("leer-filmreihen", "#/filmreihen")):
        zu(name, adr)
    # Konto löschen (Gast: ohne PIN, mit „LÖSCHEN"), dann ein falsches Wort.
    seite(pg, b, "#/ich"); ruhig(pg, 300)
    k = pg.locator("[data-kontoloeschen]").first
    # Am Handy steht die Zeile auf einer der Unterseiten.
    for teil in pg.evaluate("() => [...document.querySelectorAll('[data-einstteil]')].map(k => k.dataset.einstteil)"):
        if k.count() and k.is_visible():
            break
        seite(pg, b, "#/merkliste"); ruhig(pg, 100)
        seite(pg, b, "#/ich"); ruhig(pg, 200)
        zeile = pg.locator("[data-einstteil='%s']" % teil).first
        if zeile.count() and zeile.is_visible():
            zeile.click(); pg.wait_for_timeout(400)
    if k.count() and k.is_visible() and (gewuenscht("konto-loeschen") or gewuenscht("konto-loeschen-fehler")):
        k.scroll_into_view_if_needed(); k.click(); pg.wait_for_timeout(400)
        schuss("konto-loeschen", unten=False)
        # Die Absage (428) gehört zum nächsten Bild, das sie erwartet.
        aktuell["name"] = "konto-loeschen-fehler"
        pg.fill("dialog input[name=code]", "falsch")
        pg.press("dialog input[name=code]", "Enter"); pg.wait_for_timeout(600)
        schuss("konto-loeschen-fehler", unten=False)
        pg.keyboard.press("Escape"); pg.wait_for_timeout(300)

def suche_und_wuensche(pg, b, schuss, aktuell, erwartet_seite):
    """„Zuletzt gesucht" mit Einträgen; dann der ganze Weg eines Wunschs:
    tippen → Vorschlag → gewünscht → steht unter „Meine Wünsche" → löschen.
    Dazu die Fenster einer Gruppe (eigene, fremde, Verwaltung)."""
    if gewuenscht("suche-verlauf"):
        aktuell["name"] = "suche-verlauf"
        seite(pg, b, "#/suche?q=ring"); ruhig(pg, 200)
        erwartet_seite("Suchen")
        # Ein Treffer geöffnet zählt, ebenso die Suchtaste; Tippen allein nicht.
        pg.locator("#suchtreffer [data-go=detail]").first.click(); ruhig(pg, 200)
        seite(pg, b, "#/suche"); ruhig(pg, 200)
        for text in ("Komödie 2019", "Anna Keller", "Ein ausserordentlich langer Suchtext, der in keine Zeile passt"):
            pg.fill("#q", text); pg.press("#q", "Enter"); pg.wait_for_timeout(350)
        pg.fill("#q", "nur getippt"); pg.wait_for_timeout(400)
        pg.fill("#q", ""); ruhig(pg, 300)
        da = pg.evaluate("() => [...document.querySelectorAll('[data-suchnochmal]')].map(x => x.dataset.suchnochmal)")
        if len(da) != 4 or da[-1] != "ring" or "nur getippt" in da:
            merke_fehler("Zuletzt gesucht: %s" % da)
        schuss("suche-verlauf")
        pg.locator("[data-suchweg]").first.click()
        if pg.locator("[data-suchweg]").count() != 3:
            merke_fehler("× entfernt keine Suche")
        pg.locator("[data-suchalleweg]").click()
        if pg.locator("[data-suchnochmal]").count():
            merke_fehler("„Verlauf löschen“ lässt Suchen stehen")
    if gewuenscht("wunsch-weg"):
        aktuell["name"] = "wunsch-weg"
        seite(pg, b, "#/wuensche"); ruhig(pg, 200)
        erwartet_seite("Wünsche")
        # Erst ein neuer Wunsch, dann einer, den jemand anders schon hat
        # (man schliesst sich an — auch der gehört unter „Meine Wünsche").
        for tippen, titel, name in (("Winters", "Wintersonne", "wunsch-weg"), ("Die stille", "tille", "wunsch-weg-dabei")):
            aktuell["name"] = name
            meine = "[data-wunschgruppe^='meine|']:has-text('%s')" % titel
            pg.locator("#wishform input").click()
            pg.keyboard.type(tippen, delay=20)
            pg.wait_for_selector("#wishform [data-wv='0']", timeout=8000); ruhig(pg, 200)
            schuss(name + "-vorschlag", unten=False)
            pg.locator("#wishform [data-wv='0']").click()
            try:
                pg.wait_for_selector(meine, timeout=8000)
            except Exception:
                merke_fehler("%s steht nicht unter „Meine Wünsche“" % titel)
                continue
            schuss(name + "-gewuenscht", unten=False)
            pg.locator(meine).first.click()
            pg.wait_for_selector("dialog.wunsch-fenster"); schuss(name + "-fenster", unten=False)
            pg.locator("dialog.wunsch-fenster [data-wunsch-weg]").first.click()
            pg.wait_for_selector("dialog.rueckfrage"); schuss(name + "-rueckfrage", unten=False)
            pg.locator("dialog.rueckfrage button").last.click()
            pg.wait_for_timeout(1500)
            if pg.locator(meine).count():
                merke_fehler("der gelöschte Wunsch „%s“ steht noch da" % titel)
            while pg.locator("dialog[open]").count():
                pg.keyboard.press("Escape"); pg.wait_for_timeout(200)
    if gewuenscht("wunsch-gruppe"):
        for teil, adresse, name in (("meine", "#/wuensche", "wunsch-gruppe-meine"), ("alle", "#/wuensche", "wunsch-gruppe-alle"),
                                    ("verwaltung", "#/verwaltung/wuensche", "wunsch-gruppe-verwaltung")):
            aktuell["name"] = name
            seite(pg, b, adresse); ruhig(pg, 300)
            k = pg.locator("[data-wunschgruppe^='%s|']:has-text('%s')" % (teil, "Bergwacht" if teil == "meine" else "Hafen")).first
            if not k.count():
                continue  # Verwaltung am Handy: gibt es nicht
            k.click(); pg.wait_for_selector("dialog.wunsch-fenster")
            schuss(name, unten=False)
            pg.keyboard.press("Escape"); pg.wait_for_timeout(300)

def qr_bild(text):
    """Ein echter QR-Code als data:-Adresse, gerechnet mit dem Paket des Servers."""
    import base64
    with tempfile.NamedTemporaryFile("w", suffix="_qr.go", dir=os.path.join(WURZEL, "server"), delete=False) as f:
        f.write('package main\nimport ("os"; "bobcine/internal/totp")\nfunc main() { b, err := totp.QR(os.Args[1]); if err != nil { panic(err) }; os.Stdout.Write(b) }\n')
    try:
        roh = subprocess.run(["go", "run", "-mod=vendor", f.name, text], cwd=os.path.join(WURZEL, "server"), check=True, capture_output=True).stdout
    finally:
        os.unlink(f.name)
    return "data:image/png;base64," + base64.b64encode(roh).decode()

# Die Wege von aussen in der Verwaltung, in allen Zuständen: nichts
# eingerichtet, Vermittler verbunden und getrennt, eigene Adresse gesehen,
# http, Portfreigabe, aus BOBCINE_HOSTS — die Antwort von /admin/remote
# wird dafür ersetzt. Dazu die Einladung mit dem Link für unterwegs.
def aussenwege(pg, schuss):
    jetzt = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - 600))
    fehlt_v = {"art": "vermittler", "stand": "fehlt", "verschluesselt": False}
    fehlt_a = {"art": "adresse", "stand": "fehlt", "verschluesselt": False, "hinweis": "Noch keine eigene Adresse eingetragen."}
    vermittler = {"an": True, "vermittler": "relay.example.org:443", "verbunden": True, "seit": jetzt,
                  "eigenerFingerabdruck": "SHA256:3f:a1:9c:44:0b:7e:d2:58:61:aa:0f:93:5c:e4:21:7d:b8:06:4f:c9:12:e3:77:5a:90:3b:c1:6d:08:fe:a4:52"}
    http_hinweis = ("Die Adresse beginnt mit http:// — unterwegs liefe alles unverschlüsselt, auch PIN und Passwort. "
                    "Besser https:// über einen Reverse-Proxy.")
    port_hinweis = ("Anfragen kommen ohne X-Forwarded-For an — Portfreigabe statt Proxy? Unverschlüsselt und unsicher: "
                    "Bitte einen Reverse-Proxy mit HTTPS davor stellen und die Portfreigabe im Router entfernen.")
    faelle = (
        ("v-aussen-keiner", {"an": False, "wege": [fehlt_v, fehlt_a]}),
        ("v-aussen-vermittler", dict(vermittler, wege=[{"art": "vermittler", "adresse": "relay.example.org:443", "stand": "verbunden", "verschluesselt": True}, fehlt_a])),
        ("v-aussen-getrennt", dict(vermittler, verbunden=False, versuche=4, letzterFehler="dial tcp relay.example.org:443: i/o timeout",
                                   wege=[{"art": "vermittler", "adresse": "relay.example.org:443", "stand": "eingetragen", "verschluesselt": True,
                                          "warnung": True, "hinweis": "dial tcp relay.example.org:443: i/o timeout"}, fehlt_a])),
        ("v-aussen-gesehen", {"an": False, "eigeneAdresse": "https://kino.example.org", "wege": [fehlt_v,
            {"art": "adresse", "adresse": "https://kino.example.org", "quelle": "verwaltung", "stand": "gesehen", "zuletztGesehen": jetzt,
             "verschluesselt": True, "hinweis": "Anfragen von aussen kommen an."}]}),
        ("v-aussen-eingetragen", {"an": False, "eigeneAdresse": "https://kino.example.org", "wege": [fehlt_v,
            {"art": "adresse", "adresse": "https://kino.example.org", "quelle": "verwaltung", "stand": "eingetragen",
             "verschluesselt": True, "hinweis": "Noch keine Anfrage von aussen gesehen — vom Handy ohne WLAN einmal öffnen."}]}),
        ("v-aussen-http", {"an": False, "eigeneAdresse": "http://kino.example.org:8097", "wege": [fehlt_v,
            {"art": "adresse", "adresse": "http://kino.example.org:8097", "quelle": "verwaltung", "stand": "eingetragen", "verschluesselt": False,
             "warnung": True, "hinweis": http_hinweis + " Noch keine Anfrage von aussen gesehen — vom Handy ohne WLAN einmal öffnen."}]}),
        ("v-aussen-portfreigabe", {"an": False, "eigeneAdresse": "http://kino.example.org:8097", "wege": [fehlt_v,
            {"art": "adresse", "adresse": "http://kino.example.org:8097", "quelle": "verwaltung", "stand": "gesehen", "zuletztGesehen": jetzt,
             "verschluesselt": False, "warnung": True, "hinweis": port_hinweis + " " + http_hinweis}]}),
        ("v-aussen-beide", dict(vermittler, eigeneAdresse="https://kino.example.org", umgebung=["bobcine.example.net"], wege=[
            {"art": "vermittler", "adresse": "relay.example.org:443", "stand": "verbunden", "verschluesselt": True},
            {"art": "adresse", "adresse": "https://kino.example.org", "quelle": "verwaltung", "stand": "gesehen", "zuletztGesehen": jetzt,
             "verschluesselt": True, "hinweis": "Anfragen von aussen kommen an."},
            {"art": "adresse", "adresse": "https://bobcine.example.net", "quelle": "umgebung", "stand": "eingetragen", "verschluesselt": True,
             "hinweis": "Noch keine Anfrage von aussen gesehen — vom Handy ohne WLAN einmal öffnen."}])),
    )
    # „Von unterwegs schauen": Schalter und Ampel (unterwegs.js). Die Codes
    # sind echte QR-Codes, damit die Bilder zeigen, was man scannt.
    def direkt(**k):
        return {"an": False, "wege": [fehlt_v, fehlt_a], "direkt": dict({"an": True, "name": ""}, **k)}
    def code(link):
        return {"link": link, "qr": qr_bild(link)}
    weiterleiten = "Im Router Port 8097 (TCP) an 192.0.2.20:8097 weiterleiten."
    kennung, abdruck = "0123456789abcdef01234567", "a7" * 32
    faelle += (
        ("v-unterwegs-aus", direkt(an=False, ampel="aus", titel="Ausgeschaltet",
            text="Bobcine ist nur zu Hause erreichbar. Die Apps kennen keine Adresse für unterwegs.")),
        ("v-unterwegs-gelb", direkt(ampel="gelb", titel="Noch nicht von aussen gesehen", nameFest="kino.example.org", adresse="https://kino.example.org:8097",
            text="Schalte am Handy das WLAN aus und scanne diesen Code. Oder öffne dort einfach die Bobcine-App.", notfalls=weiterleiten,
            test=code("http://kino.example.org:8097/von-unterwegs/abcdefghijklmnopqrstuvwx"))),
        ("v-unterwegs-gruen", direkt(ampel="gruen", titel="Funktioniert", name="kino.example.org:8097", adresse="https://kino.example.org:8097",
            text="Deine Apps finden den Server auch unterwegs, von selbst und verschlüsselt.", zuletzt=jetzt[:10],
            geraet=code(f"bobcine://verbinden?adresse=https%3A%2F%2Fkino.example.org%3A8097&kennung={kennung}&zertifikat={abdruck}"))),
        ("v-unterwegs-rot-name", direkt(ampel="rot", titel="Es fehlt noch ein Name",
            schritt="Trag oben den Namen ein, unter dem dein Anschluss erreichbar ist, zum Beispiel name.synology.me. "
                    "Auf einem Synology-NAS bekommst du ihn gratis unter Systemsteuerung › Externer Zugriff › DDNS.")),
        ("v-unterwegs-rot-router", direkt(ampel="rot", titel="Der Router lässt noch niemanden herein", name="kino.example.org:8097",
            adresse="https://kino.example.org:8097", schritt=weiterleiten)),
        ("v-unterwegs-rot-anbieter", direkt(ampel="rot", titel="Dein Internetanbieter gibt dir keine eigene Adresse", nameFest="kino.example.org",
            schritt="Darum kommt von aussen niemand direkt zu dir durch. Frag deinen Anbieter nach einer eigenen öffentlichen "
                    "IPv4-Adresse, oder nimm einen der anderen Wege weiter unten.")),
    )
    antwort = {"json": None}
    def remote(route):
        if route.request.method != "GET":
            return route.continue_()
        route.fulfill(status=200, content_type="application/json", body=json.dumps(antwort["json"]))
    pg.route("**/api/v1/admin/remote", remote)
    # „Testen": die Adresse antwortet wie Bobcine.
    pg.route("https://kino.example.org/api/v1/health", lambda r: r.fulfill(
        status=200, content_type="application/json", headers={"Access-Control-Allow-Origin": "*"}, body='{"status":"ok"}'))
    for name, daten in faelle:
        if not gewuenscht(name):
            continue
        antwort["json"] = daten
        seite(pg, None, "#/startseite"); ruhig(pg, 100)
        seite(pg, None, "#/verwaltung"); ruhig(pg, 300)
        pg.evaluate("() => (document.querySelector('#uw-gruppe, #aussenform') || document.body).scrollIntoView({ block: 'center' })")
        schuss(name, unten=False)
        if name in ("v-unterwegs-gruen", "v-unterwegs-gelb"):
            auf = pg.locator("#uw-gruppe summary").first
            auf.click(); pg.wait_for_timeout(300)
            auf.scroll_into_view_if_needed()
            schuss(name + "-offen", unten=False)
        if name == "v-unterwegs-rot-router":
            # Schalten: Der Server braucht eine Weile, die Seite sagt es.
            offen = []
            pg.route("**/api/v1/admin/remote/direkt/pruefen", lambda r: offen.append(r))
            pg.evaluate("() => document.querySelector('[data-uw-pruefen]').click()"); pg.wait_for_timeout(200)
            schuss(name + "-prueft", unten=False)
            for r in offen:
                r.fulfill(status=200, content_type="application/json", body="{}")
            pg.wait_for_timeout(300); pg.unroute("**/api/v1/admin/remote/direkt/pruefen")
        if name == "v-aussen-gesehen":
            k = pg.locator("[data-aussen-pruefen]").first
            if k.count():
                k.click(); pg.wait_for_timeout(800)
                schuss(name + "-getestet", unten=False)
    pg.unroute("**/api/v1/admin/remote")
    pg.unroute("https://kino.example.org/api/v1/health")
    # Einladung mit eigener Adresse von aussen.
    if not gewuenscht("v-einladung-aussen"):
        return
    def einladung(route):
        if route.request.method != "POST":
            return route.continue_()
        r = route.fetch()
        d = r.json()
        d["adresseAussen"] = "https://kino.example.org"
        route.fulfill(response=r, body=json.dumps(d))
    pg.route("**/api/v1/admin/invites", einladung)
    seite(pg, None, "#/verwaltung/konten"); ruhig(pg, 300)
    f = pg.locator("#inviteform button[type=submit]").first
    if f.count():
        f.click(); pg.wait_for_selector("#invitebox input", timeout=5000)
        pg.evaluate("() => document.querySelector('#invitebox').scrollIntoView({ block: 'center' })")
        schuss("v-einladung-aussen", unten=False)
    pg.unroute("**/api/v1/admin/invites")

# Die Brücke der Windows-App, nachgebaut (desktop/windows/bruecke.js): genug
# für die Downloads. Was bestellt wurde, steht in __dl.bestellt.
DL_BRUECKE = """(() => { const hoerer = new Set(); const L = window.__dl = { erlaubt: true, frei: 236.4e9, eintraege: %s, bestellt: [] };
  const liste = async () => ({ eintraege: JSON.parse(JSON.stringify(L.eintraege)), erlaubt: L.erlaubt, frei: L.frei, belegt: L.eintraege.reduce((a, e) => a + e.geladen, 0) });
  window.__dlNeu = () => hoerer.forEach(f => f());
  const jede = (ids, tun) => { L.eintraege.forEach(e => ids.includes(e.id) && tun(e)); return liste(); };
  Object.defineProperty(window, 'lumenDesktop', { value: { version: '0.1.71', plattform: 'windows', faehigkeiten: { player: null, downloads: true }, serverWechseln() {},
    downloads: { liste, laden: async b => { L.bestellt.push(b); b.itemIds.forEach(id => L.eintraege.push({ id: 'n' + L.eintraege.length, itemId: id, fileIds: ['x'], art: 'movie', titel: 'Neu', stufe: b.stufe, groesse: 4.2e9, geladen: 0, zustand: 'wartet' }));
        __dlNeu(); return { neu: b.itemIds.length, platz: true, frei: L.frei }; },
      anhalten: ids => jede(ids, e => { e.zustand = 'pause'; }), weiter: ids => jede(ids, e => { e.zustand = 'wartet'; e.grund = ''; }),
      loeschen: ids => { L.eintraege = L.eintraege.filter(e => !ids.includes(e.id)); return liste(); },
      kontoWeg: async () => {}, seite: async () => {}, beiAenderung: f => hoerer.add(f) } } }); })()"""

def windowsapp(browser, b, breite, vp, ids, serien):
    """Die Web-App, wie sie in Bobcine für Windows läuft: Downloads mit allen
    Zuständen, der Knopf beim Film und bei der Staffel, das Wahlfenster."""
    if ARG.nur and not any(gewuenscht(n) for n in ("windows-downloads", "windows-film", "windows-wahl", "windows-staffel", "windows-leer", "windows-loeschen", "windows-verboten")):
        return
    GB = 1e9
    filme = {f["title"]: f for f in b.liste("/items?kind=movie&limit=200")}
    serie = next(s for s in b.liste("/items?kind=series&limit=50") if s["title"] == "Bergwacht")
    staffel = b.anfrage("GET", "/items/" + serie["id"])["seasons"][0]
    folgen = b.anfrage("GET", "/items/%s/children" % staffel["id"])
    def e(nr, it, zustand, **k):
        return dict(dict(id="d%d" % nr, itemId=it["id"], fileIds=["f"], art=it["kind"], titel=it["title"], jahr=it.get("year", 0), poster=it.get("poster", ""),
                         stufe="original", groesse=4.21 * GB, geladen=4.21 * GB, zustand=zustand, dauerMs=6000000), **k)
    lang = "Das ausserordentlich lange und abenteuerliche Leben des Herrn Bartholomäus Grünspan"
    liste = [e(1, filme["Sonne über Zürich"], "laedt", geladen=1.32 * GB, tempo=28e6), e(2, filme[lang], "vorbereitung", prozent=43, groesse=0, geladen=0, stufe="720p"),
             e(3, filme["Föhnsturm"], "wartet", geladen=0), e(4, filme["Alpenglühen"], "pause", geladen=2 * GB),
             e(5, filme["Nachtzug nach Lugano"], "fehler", grund="kein_platz", geladen=.4 * GB), e(6, filme["Ein Sommer am See"], "wartet", grund="server_weg", geladen=.4 * GB),
             e(7, filme["Die Brücke am Fluss"], "fertig", stelleMs=2000000, stufe="1080p"), e(8, filme["Der Ring des Nordens: Die Gefährten"], "fertig", gesehen=True),
             e(9, filme["Der Ring des Nordens: Die zwei Türme"], "fertig", gesperrt=True)]
    liste += [e(20 + i, f, "fertig", serie="Bergwacht", serieId=serie["id"], staffel=1, folge=i + 1, poster=serie.get("poster", ""), groesse=1.1 * GB, geladen=1.1 * GB)
              for i, f in enumerate(folgen[:3])]
    touch = vp.get("touch", False)
    ctx = browser.new_context(viewport={"width": vp["width"], "height": vp["height"]}, has_touch=touch, is_mobile=touch, locale="de-CH", reduced_motion="reduce",
                              color_scheme="light" if breite.endswith("-hell") else "dark", bypass_csp=bool(ARG.axe))
    ctx.add_init_script("localStorage.setItem('lumen.token', %s);" % json.dumps(b.token) + DL_BRUECKE % json.dumps(liste))
    pg = ctx.new_page()
    aktuell = {"name": "windows"}
    pg.on("pageerror", lambda f: bericht.setdefault("%s-%s" % (breite, aktuell["name"]), {"konsole": [], "anfragen": []})["konsole"].append("pageerror: %s" % f))
    # Der Prüffilm ist klein, dafür gäbe es keine kleineren Stufen.
    pg.route("**/download/info", lambda r: r.fulfill(json={"erlaubt": True, "vorbereiten": True, "dateien": [{"fileId": "x", "dateiname": "x.mkv", "groesse": 62 * GB, "hoehe": 2160,
        "stufen": [{"id": "original", "groesse": 62 * GB, "hoehe": 2160}, {"id": "1080p", "groesse": 8.1 * GB, "hoehe": 1080}, {"id": "720p", "groesse": 3.6 * GB, "hoehe": 720}]}]}))
    def schuss(name, unten=False):
        aktuell["name"] = name
        foto(pg, breite, name, aktuell, unten)
    def erwarte(ok, text):
        if not ok: merke_fehler("%s-%s: %s" % (breite, aktuell["name"], text))
    pg.goto(b.url)
    pg.wait_for_selector(".page")
    seite(pg, b, "#/downloads"); schuss("windows-downloads", True)
    erwarte("Downloads" in pg.locator("main h1").first.inner_text(), "Die Seite Downloads fehlt")
    pg.locator("[data-dl-weg]").last.click(); pg.wait_for_timeout(300); schuss("windows-loeschen")
    erwarte(pg.locator("dialog[open]").count() == 1, "Löschen fragt nicht nach")
    pg.keyboard.press("Escape")
    seite(pg, b, "#/titel/" + ids["Sonne über Zürich"]); schuss("windows-film")
    erwarte("31" in pg.locator("[data-dl-knopf]").first.inner_text(), "Der Knopf zeigt den Fortschritt nicht")
    seite(pg, b, "#/titel/" + serie["id"]); pg.wait_for_selector("[data-dl-staffel]")
    pg.evaluate("() => document.querySelector('[data-dl-staffel]').scrollIntoView({ block: 'center' })"); schuss("windows-staffel")
    pg.locator("[data-dl-staffel]").click(); pg.wait_for_selector("dialog[open] [data-los]")
    pg.locator("dialog[open] input[value='720p']").check(); pg.wait_for_timeout(200); schuss("windows-wahl")
    pg.locator("dialog[open] [data-los]").click(); pg.wait_for_timeout(500)
    bestellt = pg.evaluate("() => __dl.bestellt")
    erwarte(len(bestellt) == 1 and len(bestellt[0]["itemIds"]) == len(folgen) - 3 and bestellt[0]["stufe"] == "720p" and bestellt[0]["dringend"], "Bestellt wurde %s" % bestellt)
    pg.evaluate("() => { __dl.eintraege = []; __dlNeu() }")
    seite(pg, b, "#/downloads"); schuss("windows-leer")
    pg.evaluate("() => { __dl.erlaubt = false; __dlNeu() }")
    seite(pg, b, "#/titel/" + ids["Föhnsturm"]); schuss("windows-verboten")
    erwarte(pg.locator("[data-dl-knopf]").first.get_attribute("aria-disabled") == "true", "Ohne Recht ist der Knopf nicht gesperrt")
    ctx.close()

def serverwahl(browser, breite, vp):
    """Die eingebaute Seite der Windows-App (desktop/windows/seite) mit
    einer nachgebauten Brücke: Liste, leeres Formular."""
    ordner = WURZEL + "/desktop/windows/seite"
    class Datei(BaseHTTPRequestHandler):
        def log_message(self, *a): pass
        def do_GET(self):
            weg = urllib.parse.urlparse(self.path).path.lstrip("/") or "index.html"
            pfad = os.path.join(ordner, os.path.basename(weg))
            if not os.path.isfile(pfad):
                self.send_response(404); self.end_headers(); return
            art = {"html": "text/html", "css": "text/css", "js": "text/javascript", "png": "image/png"}[pfad.rsplit(".", 1)[1]]
            roh = open(pfad, "rb").read()
            self.send_response(200); self.send_header("Content-Type", art + "; charset=utf-8"); self.end_headers(); self.wfile.write(roh)
    port = freier_port()
    srv = ThreadingHTTPServer(("127.0.0.1", port), Datei)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    zwei = [{"id": "a", "name": "Wohnzimmer-NAS", "adresse": "http://192.168.1.20:8097"},
            {"id": "b", "name": "Ferienwohnung", "adresse": "https://kino.example.org"}]
    mit_aussen = [dict(zwei[0], adresseAussen="https://nas.example.org", kennung="k1"), zwei[1]]
    # Downloads ohne Server: Filme, eine Serie, ein gesperrter Titel; dazu
    # Kinderprofil mit Bildschirmzeit und der Player (mpv ist eine Attrappe,
    # statt des Bildes steht ein Verlauf darunter).
    GB = 1e9
    def dl(i, art, titel, **k):
        return dict(dict(id="d%d" % i, itemId="i%d" % i, fileIds=["f%d" % i], art=art, titel=titel, stufe="original", groesse=4.2 * GB, geladen=4.2 * GB,
                         zustand="fertig", dauerMs=6000000), **k)
    downloads = [dl(1, "movie", "Sonne über Zürich", jahr=2020, stelleMs=2400000),
                 dl(2, "movie", "Das ausserordentlich lange und abenteuerliche Leben des Herrn Bartholomäus Grünspan", jahr=2019, gesehen=True, stufe="720p", groesse=1.3 * GB),
                 dl(3, "movie", "Föhnsturm", jahr=2021, gesperrt=True), dl(4, "movie", "Alpenglühen", zustand="wartet", geladen=0)]
    downloads += [dl(10 + n, "episode", t, serie="Bergwacht", serieId="s1", staffel=1, folge=n, groesse=1.1 * GB) for n, t in ((2, "Lawinengefahr"), (1, "Der Anfang"), (3, "Spuren im Schnee"))]
    offline = {"eintraege": downloads, "erlaubt": True, "name": "Alex", "frei": 236 * GB, "belegt": 9 * GB}
    uebersicht = {"ordner": "C:\\Users\\Alex\\AppData\\Local\\Bobcine\\Downloads", "eigener": False, "frei": 236 * GB, "player": True,
                  "server": [{"id": "a", "anzahl": 7, "belegt": 9 * GB}]}
    leer_ = {"eintraege": [], "erlaubt": True}
    weg = "?fehler=nicht_erreichbar&id=a"
    for name, liste, ueber, frage, lade in (("serverwahl", zwei, "", "", leer_), ("serverwahl-neu", [], "", "", leer_),
                                            ("serverwahl-aussen", mit_aussen, "a", "", leer_),
                                            ("serverwahl-anderer", mit_aussen, "", "?fehler=anderer_server&id=a", leer_),
                                            ("downloads-app", zwei, "", weg, offline),
                                            ("downloads-app-kind", zwei, "", weg, dict(offline, bildschirmzeit=True, name="Lea")),
                                            ("downloads-app-loeschen", zwei, "", weg, offline),
                                            ("downloads-app-entfernen", zwei, "", "", offline),
                                            ("downloads-app-player", zwei, "", weg, offline)):
        if not gewuenscht(name):
            continue
        ctx = browser.new_context(viewport={"width": vp["width"], "height": vp["height"]}, locale="de-CH", reduced_motion="reduce", bypass_csp=bool(ARG.axe),
                                  color_scheme="light" if breite.endswith("-hell") else "dark")
        ctx.add_init_script("""(() => { const antwort = %s, hoerer = new Set(); window.__befehle = [];
            window.__ereignis = e => hoerer.forEach(f => f(e));
            window.lumenDesktop = { _frage: async art => antwort[art] || {},
              player: { art: 'mpv', befehl: async (...a) => { window.__befehle.push(a); }, beiEreignis: f => hoerer.add(f) } } })()""" % json.dumps({
                "liste": {"server": liste, "aktiv": "a", "ueberAussen": ueber, "version": "0.1.71", "updateAutomatisch": True},
                "dlOffline": lade, "dlUebersicht": dict(uebersicht, server=uebersicht["server"] if lade["eintraege"] else []),
                "dlSpielen": {"startMs": 2400000, "dauerMs": 6000000}}))
        pg = ctx.new_page()
        pg.on("pageerror", lambda e: bericht.setdefault("%s-%s" % (breite, name), {"konsole": [], "anfragen": []})["konsole"].append("error: " + str(e)))
        pg.goto("http://127.0.0.1:%d/%s" % (port, frage))
        pg.wait_for_timeout(800)
        if name == "downloads-app-loeschen":
            pg.locator("[data-dl-weg]").first.click(); pg.wait_for_timeout(200)
        if name == "downloads-app-entfernen":
            pg.locator("[data-weg]").first.click(); pg.wait_for_timeout(200)
            if "7 Downloads" not in pg.locator("#liste").inner_text(): merke_fehler("Entfernen nennt die Downloads nicht")
        if name == "downloads-app-player":
            pg.evaluate("""() => { const v = document.createElement('div'); v.id = 'attrappe-video';
                v.style.cssText = 'position:fixed;inset:0;z-index:-1;background:linear-gradient(120deg,#8a5a3a,#d9b48a 55%,#3b5b7a)'; document.documentElement.append(v) }""")
            pg.locator("[data-dl-play=d11]").click()
            pg.evaluate("""() => { __ereignis({art:'geladen',dauer:6000,pausiert:false}); __ereignis({art:'zeit',pos:2400,dauer:6000});
                __ereignis({art:'spuren',ton:1,untertitel:-1,liste:[{index:1,typ:'audio',sprache:'de',codec:'ac3'},{index:2,typ:'audio',sprache:'en',titel:'Kommentar'},{index:3,typ:'sub',sprache:'de'}]}) }""")
            pg.wait_for_timeout(300)
            pg.screenshot(path="%s/%s-%s.png" % (ZIEL, breite, name))
            if ARG.axe: barrieren(pg, "%s-%s" % (breite, name))
            pg.locator("#pl-ton").click(); pg.wait_for_timeout(200)
            pg.screenshot(path="%s/%s-%s-ton.png" % (ZIEL, breite, name))
            pg.keyboard.press("Escape"); pg.keyboard.press("k"); pg.keyboard.press("ArrowRight")
            if [b[0] for b in pg.evaluate("() => __befehle")][-2:] != ["pause", "springen"]:
                merke_fehler("Tasten im Player ohne Server: %s" % pg.evaluate("() => __befehle"))
            pg.evaluate("() => __ereignis({art:'ende'})"); pg.wait_for_timeout(200)
            pg.screenshot(path="%s/%s-%s-ende.png" % (ZIEL, breite, name))
            pg.keyboard.press("Escape"); pg.wait_for_timeout(400)
            if pg.locator("#player").is_visible(): merke_fehler("Esc schliesst den Player ohne Server nicht")
            ctx.close()
            continue
        if ARG.axe: barrieren(pg, "%s-%s" % (breite, name))
        pg.screenshot(path="%s/%s-%s.png" % (ZIEL, breite, name), full_page=True)
        ctx.close()
    srv.shutdown()

def vp_mitte(pg):
    v = pg.viewport_size
    return v["width"] / 2, v["height"] / 2

if __name__ == "__main__":
    sys.exit(main())
