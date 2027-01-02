#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Die Regie für die Rundgänge im Simulator: Was ein Test nicht selbst kann.

    python3 tools/simulator/regie.py http://127.0.0.1:8097

Zwei Türen, beide nur auf diesem Rechner:

  8095  Eine Leitung zum Testserver, die sich stören lässt. Die App spricht
        im Rundgang hierüber, und der Test stellt sie: gedrosselt (ein
        Download dauert dann lange genug, um Prozente zu sehen), abgerissen
        mitten in einer Antwort, ganz weg („der Server ist aus"),
        verworfen (Pakete verschwinden, wie hinter einer Firewall), stumm
        (nimmt an und sagt nichts) oder mit einem Fehler 500 auf bestimmte
        Wege (`nur=`, ein Stück der Adresse).
  8098  Die Befehle dafür und der zweite Mensch im Haushalt: legt eine
        Einladung an, richtet ein Kinderprofil mit Bildschirmzeit ein, tritt
        einer gemeinsamen Sitzung bei und drückt dort auf Pause.

        GET /leitung?art=normal|langsam|abriss|weg|verworfen|stumm|fehler[&kb=200][&nach=400][&nur=/files/]
        GET /aussen?name=bobcine.example.org:8097 | name=
                                     → diese Adresse von unterwegs nennen, oder keine
        GET /einladung               → {"code": …}
        GET /kind?minuten=&download= → richtet „Kim" ein (Altersgrenze 6)
        GET /sprache?name=Nina&id=en-GB
        GET /geraete?name=           → die Geräte eines Profils ohne Schutz
        GET /zusammen/start?titel=   → {"code": …}
        GET /zusammen/dazu?code=
        GET /zusammen/pause|play|seek?ms=|stand|ende
        GET /labor/geraet|einladung|verbraucht → der Server für „noch nie zu
                                     Hause gewesen" (einladung_labor.py); merkt
                                     sich den Link daraus
        GET /labor/oeffnen?geraet=<UDID>|mac  → diesen Link öffnen, wie ein Tipp
                                     darauf (simctl openurl, am Mac open)
        GET /labor/ablage?geraet=[&text=] → die Nachricht (oder text) in die Zwischenablage
        GET /labor/falsch            → derselbe Link mit falschem Zertifikat
        GET /labor/an|aus|profile

Nur Standardbibliothek. Die Anmeldedaten gelten für den Wegwerf-Server.
"""

from __future__ import annotations

import base64
import json
import os
import re
import socket
import struct
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from socketserver import TCPServer
from urllib.parse import parse_qs, urlparse

from einladung_labor import Labor

BASIS = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8097").rstrip("/")
ZIEL = (urlparse(BASIS).hostname or "127.0.0.1", urlparse(BASIS).port or 80)
LEITUNG, BEFEHLE = int(os.environ.get("REGIE_LEITUNG", 8095)), int(os.environ.get("REGIE_BEFEHLE", 8098))
NAME = os.environ.get("LUMEN_TEST_NAME") or "Admin"
PASSWORT = os.environ.get("LUMEN_TEST_PASSWORT") or "lumen-sim-2026"


# ---------------------------------------------------------------- Leitung

class Stand:
    art = "normal"
    kb = 200        # KB je Sekunde bei „langsam"
    nach = 400      # KB, nach denen „abriss" die Verbindung kappt
    nur = ""        # „fehler" trifft nur Anfragen, deren Adresse das enthält
    offen: set[socket.socket] = set()
    schloss = threading.Lock()


def zu(*s: socket.socket):
    for x in s:
        try:
            # Hart (RST), wie ein Rechner, der ausgeht.
            x.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("ii", 1, 0))
        except OSError:
            pass
        try:
            x.close()
        except OSError:
            pass
        Stand.offen.discard(x)


def pumpen(von: socket.socket, nach: socket.socket, zurueck: bool):
    """Bytes weiterreichen. `zurueck`: vom Server zur App — nur dort wird gestört."""
    n = 0
    try:
        while True:
            daten = von.recv(16 * 1024)
            if not daten:
                break
            if not zurueck and Stand.art == "fehler":
                erste = daten.split(b"\r\n", 1)[0]
                if b" HTTP/1." in erste and Stand.nur.encode() in erste:
                    text = json.dumps({"error": "Testfehler der Regie"}).encode()
                    print(time.strftime("%H:%M:%S"), "Testfehler auf", erste.decode("latin-1")[:80], flush=True)
                    # `nach` bleibt noch offen: Sonst wacht die Gegenrichtung auf
                    # und kappt die App hart, bevor sie den Fehler gelesen hat.
                    von.sendall(b"HTTP/1.1 500 Internal Server Error\r\nContent-Type: application/json\r\n"
                                b"Connection: close\r\nContent-Length: %d\r\n\r\n" % len(text) + text)
                    # Ausreden lassen: Ein hartes Ende (RST) verwirft auf einem
                    # langsamen Rechner die noch ungelesene Antwort. Dann sieht
                    # die App einen Abriss statt des Fehlers, und das System
                    # versucht es im Hintergrund von selbst weiter.
                    try:
                        von.shutdown(socket.SHUT_WR)
                        von.settimeout(10)
                        while von.recv(16 * 1024):
                            pass
                    except OSError:
                        pass
                    zu(von, nach)
                    return
            if zurueck:
                n += len(daten)
                if Stand.art == "langsam":
                    time.sleep(len(daten) / (Stand.kb * 1024))
                elif Stand.art == "abriss" and n > Stand.nach * 1024:
                    zu(von, nach)
                    return
            nach.sendall(daten)
        nach.shutdown(socket.SHUT_WR)
    except OSError:
        zu(von, nach)


def bedienen(app: socket.socket):
    if Stand.art == "stumm":
        Stand.offen.add(app)
        return
    try:
        server = socket.create_connection(ZIEL, timeout=10)
        server.settimeout(None)
    except OSError:
        return zu(app)
    with Stand.schloss:
        Stand.offen.update((app, server))
    t = threading.Thread(target=pumpen, args=(app, server, False), daemon=True)
    t.start()
    pumpen(server, app, True)
    t.join(timeout=30)
    zu(app, server)


class Leitung:
    lauscher: socket.socket | None = None
    stopfen: list[socket.socket] = []

    @classmethod
    def verstopfen(cls):
        """Lauschen, aber nie annehmen, und die Warteschlange füllen: Danach
        verwirft der Kern jedes weitere Paket, statt abzulehnen."""
        cls.ab()
        s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        s.bind(("127.0.0.1", LEITUNG))
        s.listen(0)
        cls.stopfen = [s]
        for _ in range(160):
            c = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            c.setblocking(False)
            c.connect_ex(("127.0.0.1", LEITUNG))
            cls.stopfen.append(c)
        time.sleep(0.3)

    @classmethod
    def auf(cls):
        if cls.lauscher:
            return
        s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        s.bind(("127.0.0.1", LEITUNG))
        s.listen(128)
        cls.lauscher = s

        def annehmen():
            while True:
                try:
                    app, _ = s.accept()
                except OSError:
                    return
                threading.Thread(target=bedienen, args=(app,), daemon=True).start()
        threading.Thread(target=annehmen, daemon=True).start()

    @classmethod
    def ab(cls):
        zu(*cls.stopfen)
        cls.stopfen = []
        s, cls.lauscher = cls.lauscher, None
        if s:
            try:
                s.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass
            s.close()
        with Stand.schloss:
            offen = list(Stand.offen)
        zu(*offen)


def leitung(q: dict) -> dict:
    Stand.kb = int(q.get("kb", Stand.kb))
    Stand.nach = int(q.get("nach", Stand.nach))
    Stand.nur = q.get("nur", "")
    neu = q.get("art", "normal")
    if neu == "weg":
        Stand.art = neu
        Leitung.ab()
    elif neu == "verworfen":
        Stand.art = neu
        Leitung.verstopfen()
    else:
        if Leitung.stopfen:
            Leitung.ab()
        if Stand.art == "stumm":
            zu(*list(Stand.offen))
        Stand.art = neu
        Leitung.auf()
    if q.get("sek"):
        # Von selbst wieder normal: Auf einem langsamen Mac dauerte ein kurzer
        # Ausfall sonst, bis der Rundgang wieder dran kam — Minuten.
        threading.Timer(float(q["sek"]), leitung, ({"art": "normal"},)).start()
    return {"art": Stand.art, "kb": Stand.kb}


# ---------------------------------------------------------------- Server

def rufe(methode: str, pfad: str, daten=None, token: str = "", kopf: dict | None = None):
    roh = json.dumps(daten).encode() if daten is not None else None
    anf = urllib.request.Request(BASIS + "/api/v1" + pfad, data=roh, method=methode)
    anf.add_header("Content-Type", "application/json")
    if token:
        anf.add_header("Authorization", "Bearer " + token)
    for k, v in (kopf or {}).items():
        anf.add_header(k, v)
    try:
        with urllib.request.urlopen(anf, timeout=30) as a:
            return json.loads(a.read().decode() or "null")
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"{methode} {pfad}: {e.code} {e.read().decode(errors='replace')[:300]}") from e


TOKEN: dict[str, str] = {}


def token(name: str, geheim: str = "") -> str:
    if name not in TOKEN:
        karte = next(p for p in rufe("GET", "/profiles") if p["name"] == name)
        TOKEN[name] = rufe("POST", "/unlock", {"profileId": karte["id"], "secret": geheim,
                                               "deviceName": "Regie", "deviceKind": "browser"})["token"]
    return TOKEN[name]


def chef() -> str:
    return token(NAME, PASSWORT)


def einladung(_: dict) -> dict:
    libs = [b["id"] for b in rufe("GET", "/admin/libraries", token=chef())]
    return {"code": rufe("POST", "/admin/invites", {"days": 7, "libraries": libs, "limits": {}}, chef())["code"]}


def aussen(q: dict) -> dict:
    """„Von unterwegs schauen" unter diesem Namen einschalten — ohne: aus."""
    name = q.get("name", "")
    rufe("PUT", "/admin/remote/direkt", {"an": bool(name), "name": name}, chef(), {"X-Lumen-Bestaetigung": PASSWORT})
    return {"adressen": rufe("GET", "/hello").get("adressenAussen")}


def kind(q: dict) -> dict:
    """„Kim": Kinderprofil ohne PIN. Ohne `minuten` und `fenster` gilt keine
    Bildschirmzeit; `fenster=zu` ist ein Zeitfenster, das heute schon vorbei ist."""
    konten = rufe("GET", "/admin/accounts", token=chef())
    kim = next((k for k in konten if k["name"] == "Kim"), None)
    if not kim:
        libs = [b["id"] for b in rufe("GET", "/admin/libraries", token=chef())]
        code = rufe("POST", "/admin/invites", {"days": 7, "libraries": libs, "limits": {}, "kinderprofil": True,
                                               "altersgrenze": int(q.get("alter", 12))}, chef())["code"]
        neu = rufe("POST", "/invite/redeem", {"code": code, "name": "Kim", "lockKind": "none", "secret": "",
                                              "deviceName": "Regie", "deviceKind": "browser"})
        TOKEN["Kim"] = neu["token"]
        kim = next(k for k in rufe("GET", "/admin/accounts", token=chef()) if k["name"] == "Kim")
    sicher = {"X-Lumen-Bestaetigung": PASSWORT}
    grenzen = dict(kim["limits"], allowDownload=q.get("download") == "1", maxDownloads=20,
                   maxAge=int(q.get("alter", 12)), allowUnrated=False)
    rufe("PUT", f"/admin/accounts/{kim['id']}/limits",
         {"limits": grenzen, "libraries": kim.get("libraries") or []}, chef(), sicher)
    minuten = int(q.get("minuten", 0))
    von, bis = ("", "")
    if q.get("fenster") == "zu":
        h = time.localtime().tm_hour
        von, bis = (f"{h - 3:02d}:00", f"{h - 2:02d}:00") if h >= 4 else (f"{h + 3:02d}:00", f"{h + 4:02d}:00")
    tag = {"von": von, "bis": bis, "minuten": minuten}
    rufe("PUT", f"/admin/accounts/{kim['id']}/bildschirmzeit",
         {"aktiv": bool(minuten or von), "schultage": tag, "wochenende": tag}, chef(), sicher)
    return {"id": kim["id"], "stand": rufe("GET", "/me/bildschirmzeit", token=token("Kim"))}


def sprache(q: dict) -> dict:
    name = q.get("name", "Nina")
    rufe("PATCH", "/me", {"prefs": {"sprache": q.get("id", "")}}, chef() if name == NAME else token(name))
    return {"ok": True}


def geraete(q: dict) -> dict:
    return {"geraete": rufe("GET", "/me/devices", token=token(q["name"], q.get("geheim", "")))}


# ---------------------------------------------------------------- gemeinsam schauen

class Mitschauer:
    """Ein zweites Gerät in der Sitzung, ohne Bild: hält den WebSocket, merkt
    sich den letzten Stand und schickt Pause, Abspielen und Sprünge."""

    jetzt: "Mitschauer | None" = None

    def __init__(self, antwort: dict):
        self.stand = antwort.get("stand") or {}
        self.teilnehmer: list = []
        self.code = antwort.get("code")
        self.ende = None
        s = socket.create_connection(ZIEL, timeout=10)
        schluessel = base64.b64encode(os.urandom(16)).decode()
        s.sendall((f"GET /api/v1/zusammen/verbindung?ticket={antwort['ticket']} HTTP/1.1\r\n"
                   f"Host: {ZIEL[0]}:{ZIEL[1]}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
                   f"Sec-WebSocket-Key: {schluessel}\r\nSec-WebSocket-Version: 13\r\n\r\n").encode())
        kopf = b""
        while b"\r\n\r\n" not in kopf:
            kopf += s.recv(1)
        if b" 101 " not in kopf.split(b"\r\n")[0]:
            raise RuntimeError(kopf.decode(errors="replace"))
        s.settimeout(None)
        self.s = s
        threading.Thread(target=self.lesen, daemon=True).start()
        threading.Thread(target=self.puls, daemon=True).start()

    def genau(self, n: int) -> bytes:
        b = b""
        while len(b) < n:
            x = self.s.recv(n - len(b))
            if not x:
                raise OSError("zu")
            b += x
        return b

    def lesen(self):
        try:
            while True:
                a, b = self.genau(2)
                n = b & 127
                if n == 126:
                    n = struct.unpack(">H", self.genau(2))[0]
                elif n == 127:
                    n = struct.unpack(">Q", self.genau(8))[0]
                daten = self.genau(n)
                art = a & 15
                if art == 9:
                    self.rahmen(10, daten)
                elif art == 8:
                    break
                elif art == 1:
                    m = json.loads(daten)
                    if m.get("stand"):
                        self.stand = m["stand"]
                    if m.get("art") == "teilnehmer":
                        self.teilnehmer = m.get("teilnehmer") or []
                    if m.get("art") == "code":
                        self.code = m.get("code")
                    if m.get("art") == "ende":
                        self.ende = m.get("grund") or "ende"
        except OSError:
            pass
        self.ende = self.ende or "zu"

    def rahmen(self, art: int, daten: bytes):
        maske = os.urandom(4)
        kopf = bytes([0x80 | art]) + (bytes([0x80 | len(daten)]) if len(daten) < 126
                                      else bytes([0x80 | 126]) + struct.pack(">H", len(daten)))
        self.s.sendall(kopf + maske + bytes(b ^ maske[i % 4] for i, b in enumerate(daten)))

    def sagen(self, **m):
        self.rahmen(1, json.dumps(m).encode())

    def puls(self):
        try:
            while not self.ende:
                time.sleep(20)
                self.sagen(art="ping")
        except OSError:
            pass

    def bild(self) -> dict:
        return {"stand": self.stand, "teilnehmer": self.teilnehmer, "code": self.code, "ende": self.ende}


def zusammen(was: str, q: dict) -> dict:
    nina = token("Nina")
    if was == "start":
        titel = next(i for i in rufe("GET", "/items?kind=movie&limit=200", token=nina) if i["title"] == q["titel"])
        Mitschauer.jetzt = Mitschauer(rufe("POST", "/zusammen", {
            "itemId": titel["id"], "positionMs": int(q.get("ms", 0)), "pausiert": q.get("pausiert") == "1"}, nina))
        time.sleep(1)
        return Mitschauer.jetzt.bild()
    if was == "dazu":
        Mitschauer.jetzt = Mitschauer(rufe("POST", "/zusammen/beitreten", {"code": q["code"]}, nina))
        time.sleep(1)
        return Mitschauer.jetzt.bild()
    m = Mitschauer.jetzt
    if not m:
        raise RuntimeError("keine Sitzung")
    if was in ("pause", "play", "seek"):
        m.sagen(art=was, positionMs=int(q.get("ms") or m.stand.get("positionMs") or 0))
        time.sleep(1)
    elif was == "ende":
        m.sagen(art="ende")
        time.sleep(1)
        Mitschauer.jetzt = None
    return m.bild()


# ---------------------------------------------------------------- noch nie zu Hause gewesen

class Draussen:
    labor: "Labor | None" = None
    letzte: dict = {}


def labor(was: str, q: dict) -> dict:
    if not Draussen.labor:
        Draussen.labor = Labor(os.environ["REGIE_PROGRAMM"])
    l = Draussen.labor
    if was in ("geraet", "einladung", "verbraucht"):
        Draussen.letzte = a = getattr(l, was)()
        a["link"] = a.get("link") or a.get("linkApp") or "bobcine://einladung/" + a.get("code", "")
        return a
    if was == "falsch":
        Draussen.letzte["link"] = re.sub("zertifikat=[0-9a-f]{64}", "zertifikat=" + "ab" * 32, Draussen.letzte["link"])
        return {"ok": True}
    if was == "oeffnen":
        link = Draussen.letzte["link"]
        if q.get("geraet") == "mac":
            r = subprocess.run(["open", "-b", "org.bobcine.app", link], capture_output=True, text=True)
        else:
            r = subprocess.run(["xcrun", "simctl", "openurl", q["geraet"], link], capture_output=True, text=True)
        return {"status": r.returncode, "ausgabe": (r.stdout + r.stderr)[-300:]}
    if was == "ablage":
        text = q.get("text") or Draussen.letzte.get("nachricht") or Draussen.letzte["link"]
        ziel = ["pbcopy"] if q.get("geraet") == "mac" else ["xcrun", "simctl", "pbcopy", q["geraet"]]
        r = subprocess.run(ziel, input=text.encode(), capture_output=True, env=dict(os.environ, LC_ALL="en_US.UTF-8"))
        return {"status": r.returncode, "text": text}
    if was == "profile":
        return {"profile": l.anfragen()}
    {"an": l.an, "aus": l.aus}[was]()
    return {"ok": True}


# ---------------------------------------------------------------- Befehle

class Befehl(BaseHTTPRequestHandler):
    def do_GET(self):  # noqa: N802 — so heisst es in der Standardbibliothek
        u = urlparse(self.path)
        q = {k: v[0] for k, v in parse_qs(u.query).items()}
        wege = {"/leitung": leitung, "/einladung": einladung, "/kind": kind, "/sprache": sprache, "/geraete": geraete, "/aussen": aussen}
        try:
            if u.path.startswith("/zusammen/"):
                antwort = zusammen(u.path.rsplit("/", 1)[1], q)
            elif u.path.startswith("/labor/"):
                antwort = labor(u.path.rsplit("/", 1)[1], q)
            else:
                antwort = wege[u.path](q)
            code = 200
        except Exception as e:  # noqa: BLE001 — der Test soll den Grund sehen
            code, antwort = 500, {"fehler": f"{type(e).__name__}: {e}"}
        print(self.path, code, json.dumps(antwort, ensure_ascii=False)[:300], flush=True)
        daten = json.dumps(antwort).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(daten)))
        self.end_headers()
        self.wfile.write(daten)

    def log_message(self, *_):
        pass


class Ohr(ThreadingHTTPServer):
    def server_bind(self):
        # Nicht HTTPServer.server_bind: Das schlägt den Namen des Rechners
        # nach, und der Mac fragt dann mitten im Rundgang, ob „Python" im
        # lokalen Netz suchen darf — das Fenster lag über den Knöpfen.
        TCPServer.server_bind(self)
        self.server_name, self.server_port = "127.0.0.1", self.server_address[1]


if __name__ == "__main__":
    Leitung.auf()
    Ohr(("127.0.0.1", BEFEHLE), Befehl).serve_forever()
