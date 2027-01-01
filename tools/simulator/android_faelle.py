# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Die Sonderfälle der Android-Apps im Emulator — was der gewöhnliche
Rundgang nicht zeigt: das Heimnetz ist weg, ein Fremder antwortet unter der
Adresse zu Hause, die App wird mitten im Download abgeschossen, dem Kind
läuft die Bildschirmzeit ab, zwei schauen gemeinsam.

Aufgerufen von android_rundgang.py (RUNDGANG=faelle), TEIL wählt einen von
drei Teilen, damit sie nebeneinander laufen können. Anders als der Rundgang
prüft hier jeder Schritt etwas: „ok" im Bericht heisst, die Bedingung
stimmte.

Die App spricht nicht direkt mit dem Server, sondern über zwei Leitungen
([Leitung]), die dieses Skript stellt: 8094 ist „zu Hause", 8098 kommt beim
Server von einer Adresse an, die nicht zum Heimnetz gehört, also „von
aussen". Beide lassen sich kappen, bremsen und umlenken.
"""

from __future__ import annotations

import base64
import hashlib
import http.server
import json
import os
import re
import signal
import socket
import ssl
import struct
import subprocess
import threading
import time
import urllib.error
import urllib.request

import android_rundgang as r
from android_rundgang import (aufbau, finde, foto, pruefe, reiter, sh, tastatur_zu, taste, teil, textfelder,
                              tippen_bei, waehle, warte, zurueck)

SIM = os.environ.get("SIM", "/tmp/bobcine-sim")
TEIL = os.environ.get("TEIL", "0")
DIREKT = "http://127.0.0.1:8097"
HEIM, AUSSEN, FREMD, LEER, MITTE = 8094, 8098, 8095, 8100, 8101
DATEN = f"/sdcard/Android/data/{r.PAKET}/files/downloads"


# ---------------------------------------------------------------- Leitungen

class Leitung:
    """Eine Weiterleitung auf 127.0.0.1:[port] — mit Schalter und Bremse."""

    def __init__(self, port: int, quelle: str = "127.0.0.1"):
        self.quelle, self.ziel, self.port, self.fueller = quelle, 8097, port, []
        self.an, self.rate, self.verzug, self.stumm = True, 0, 0, False
        self.nur_tls = False  # unverschlüsselt kommt niemand durch
        self.offen: set[socket.socket] = set()
        self.tot: set[socket.socket] = set()
        self.horcher = socket.create_server(("127.0.0.1", port), reuse_port=False)
        threading.Thread(target=self._annehmen, daemon=True).start()

    def _annehmen(self):
        horcher = self.horcher
        while True:
            try:
                s, _ = horcher.accept()
            except OSError:
                return
            if not self.an:
                s.close()
                continue
            threading.Thread(target=self._verbinden, args=(s,), daemon=True).start()

    def _verbinden(self, s: socket.socket):
        try:
            if self.nur_tls and s.recv(1, socket.MSG_PEEK) != b"\x16":
                raise OSError("nicht verschlüsselt")
            z = socket.create_connection(("127.0.0.1", self.ziel), 10, source_address=(self.quelle, 0))
        except OSError:
            s.close()
            return
        z.settimeout(None)
        self.offen |= {s, z}
        threading.Thread(target=self._schieben, args=(s, z, False), daemon=True).start()
        self._schieben(z, s, True)

    def _schieben(self, von: socket.socket, nach: socket.socket, bremsen: bool):
        try:
            while self.an:
                b = von.recv(16384)
                if not b:
                    break
                if self.stumm or von in self.tot:
                    continue
                if bremsen and self.verzug:
                    time.sleep(self.verzug)
                nach.sendall(b)
                if bremsen and self.rate:
                    time.sleep(len(b) / self.rate)
        except OSError:
            pass
        for x in (von, nach):
            self.offen.discard(x)
            self.tot.discard(x)
            try:
                x.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass
            x.close()

    def einfrieren(self):
        """Was offen ist, bleibt offen und schweigt — wie nach dem Wechsel vom
        WLAN ins Mobilnetz. Neue Verbindungen gehen durch."""
        self.tot |= self.offen

    def loch(self, an: bool):
        """Niemand nimmt ab, niemand weist ab: ein Anschluss mit voller
        Warteschlange. Für den Fernseher, dessen Emulator keine Firewall hat."""
        port = self.port
        self.schalten(False)
        try:
            # Weckt den Faden, der noch auf jemanden wartet.
            self.horcher.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass
        self.horcher.close()
        for x in self.fueller:
            x.close()
        self.fueller = []
        time.sleep(0.5)
        if an:
            self.horcher = socket.socket()
            self.horcher.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            self.horcher.bind(("127.0.0.1", port)); self.horcher.listen(0)
            for _ in range(4):
                x = socket.socket(); x.setblocking(False); x.connect_ex(("127.0.0.1", port)); self.fueller.append(x)
        else:
            self.horcher = socket.create_server(("127.0.0.1", port), reuse_port=False)
            threading.Thread(target=self._annehmen, daemon=True).start()
            self.an = True

    def schalten(self, an: bool):
        self.an = an
        if not an:
            for x in list(self.offen):
                try:
                    x.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass


def eigene_adresse() -> str:
    """Eine Adresse dieses Rechners, die nicht 127.0.0.1 ist — für den Server „von aussen"."""
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.connect(("192.0.2.1", 9))
    return s.getsockname()[0]


heim = aussen = None

# Was der Fremde unter der Adresse zu Hause zu hören bekam.
GEHOERT: list[str] = []


class Fremder(http.server.BaseHTTPRequestHandler):
    """Ein fremdes WLAN mit derselben Adresse: kennt die öffentliche Kennung
    des Servers, aber nicht das Token. Schreibt mit, was die App ihm verrät."""
    hallo: dict = {}

    def _antworten(self):
        n = int(self.headers.get("Content-Length") or 0)
        rumpf = self.rfile.read(n).decode("utf-8", "replace") if n else ""
        geheim = [k for k in ("Authorization", "X-Lumen-Admin") if self.headers.get(k)]
        if "key=" in self.path:
            geheim.append("Medienschlüssel")
        GEHOERT.append(f"{self.command} {self.path.split('?')[0]} {' '.join(geheim)}".strip())
        if self.path.endswith("/hello"):
            aus, code = json.dumps(self.hallo), 200
        elif self.path.endswith("/hello/beweis"):
            aus, code = json.dumps({"beweis": "A" * 43}), 200
        else:
            aus, code = "[]", 200
        b = aus.encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)
        del rumpf

    do_GET = do_POST = do_PUT = do_DELETE = _antworten

    def log_message(self, *_):
        pass


class Mittelsmann:
    """Sitzt zwischen App und Server: zeigt ein eigenes Zertifikat, reicht
    alles echt weiter — auch /hello und die Frage nach dem Beweis — und
    schreibt mit, ob dabei etwas Geheimes durchkam."""

    def __init__(self, port: int):
        self.anfragen, self.geheim = 0, 0
        pem = os.path.join(SIM, "mitte.pem")
        subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes",
                        "-days", "2", "-subj", "/CN=Bobcine", "-keyout", pem, "-out", pem + ".crt"], check=True, capture_output=True)
        self.vorn = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        self.vorn.load_cert_chain(pem + ".crt", pem)
        # Nach hinten prüft er nichts: Er ist der Angreifer.
        self.hinten = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        self.hinten.check_hostname, self.hinten.verify_mode = False, ssl.CERT_NONE
        self.horcher = socket.create_server(("127.0.0.1", port))
        threading.Thread(target=self._annehmen, daemon=True).start()

    def _annehmen(self):
        while True:
            s, _ = self.horcher.accept()
            threading.Thread(target=self._bedienen, args=(s,), daemon=True).start()

    def _bedienen(self, roh):
        try:
            a = self.vorn.wrap_socket(roh, server_side=True)
            b = self.hinten.wrap_socket(socket.create_connection(("127.0.0.1", 8097), 10, source_address=(eigene_adresse(), 0)))
        except OSError:
            roh.close()
            return
        threading.Thread(target=self._pumpen, args=(b, a, False), daemon=True).start()
        self._pumpen(a, b, True)

    def _pumpen(self, von, nach, zaehlen):
        try:
            while stueck := von.recv(65536):
                if zaehlen:
                    klein = stueck.lower()
                    self.anfragen += klein.count(b" http/1.1\r\n")
                    self.geheim += any(g in klein for g in (b"authorization:", b"key=", b'"secret"'))
                nach.sendall(stueck)
        except (OSError, ValueError):
            pass
        for x in (von, nach):
            try:
                x.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass


# ---------------------------------------------------------------- Server

def api(methode: str, pfad: str, daten=None, token: str = "", kopf: dict | None = None, basis: str = DIREKT):
    anf = urllib.request.Request(basis + "/api/v1" + pfad, method=methode,
                                 data=json.dumps(daten).encode() if daten is not None else None)
    anf.add_header("Content-Type", "application/json")
    anf.add_header("Accept-Language", "de-CH")
    if token:
        anf.add_header("Authorization", "Bearer " + token)
    for k, v in (kopf or {}).items():
        anf.add_header(k, v)
    try:
        with urllib.request.urlopen(anf, timeout=30) as a:
            t = a.read().decode()
            return json.loads(t) if t else {}
    except urllib.error.HTTPError as e:
        t = e.read().decode(errors="replace")
        print(f"   {methode} {pfad}: {e.code} {t[:200]}", flush=True)
        return {"_status": e.code, "_text": t}


def server_pid(port: int = 8097) -> int:
    aus = subprocess.run(["pgrep", "-f", f"bobcine-linux --addr 127.0.0.1:{port}"], capture_output=True, text=True).stdout
    return int(aus.split()[0]) if aus.strip() else 0


def server_aus(port: int = 8097):
    p = server_pid(port)
    if p:
        os.kill(p, signal.SIGTERM)
        for _ in range(40):
            if not server_pid(port):
                break
            time.sleep(0.5)


def server_an(port: int = 8097, daten: str = "daten"):
    umgebung = dict(os.environ, BOBCINE_HEIMNETZ="127.0.0.1,::1", BOBCINE_UPDATE_API="http://127.0.0.1:8099",
                    BOBCINE_TMDB_URL="http://127.0.0.1:8099", BOBCINE_TMDB_IMG_URL="http://127.0.0.1:8099")
    log = open(f"{SIM}/server.log", "ab")
    subprocess.Popen([f"{SIM}/bobcine-linux", "--addr", f"127.0.0.1:{port}", "--data", f"{SIM}/{daten}"],
                     stdout=log, stderr=log, env=umgebung, start_new_session=True)
    for _ in range(60):
        try:
            urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/hello", timeout=2).read()
            return
        except OSError:
            time.sleep(1)


def sql(befehl: str):
    subprocess.run(["sqlite3", f"{SIM}/daten/bobcine.db", befehl], check=False)


TOKEN = {"admin": ""}
IDS: dict[str, str] = {}
CODE: dict[str, str] = {}


def anmelden_api(name: str, geheim: str = "") -> str:
    karte = next((p for p in api("GET", "/profiles") if p.get("name") == name), None)
    if not karte:
        return ""
    return api("POST", "/unlock", {"profileId": karte["id"], "secret": geheim, "deviceName": "Rundgang",
                                   "deviceKind": "browser"}).get("token", "")


def einladung(kind: bool = False, laden: bool = False) -> str:
    libs = [b["id"] for b in api("GET", "/admin/libraries", token=TOKEN["admin"])]
    e = {"days": 7, "libraries": libs, "limits": {"maxAge": 12 if kind else 18, "allowUnrated": True, "maxStreams": 4,
         "allowTranscode": True, "allowDownload": laden, "maxDownloads": 0, "remoteQuality": "1080p"}}
    if kind:
        e |= {"kinderprofil": True, "altersgrenze": 12}
    return api("POST", "/admin/invites", e, TOKEN["admin"]).get("code", "")


def titel(name: str, art: str = "movie") -> str:
    if name not in IDS:
        for i in api("GET", f"/items?kind={art}&limit=200", token=TOKEN["admin"]) or []:
            IDS[i["title"]] = i["id"]
    return IDS.get(name, "")


def gemerkt(name: str) -> tuple[int, bool]:
    """Stelle in ms und „gesehen", wie der Server sie für Admin kennt."""
    i = api("GET", "/items/" + titel(name), token=TOKEN["admin"]) or {}
    i = i.get("item") or i
    return int(i.get("resumeMs") or 0), bool(i.get("finished"))


def warte_auf(ob, sek: float) -> bool:
    bis = time.time() + sek
    while time.time() < bis:
        if ob():
            return True
        time.sleep(1)
    return False


def folge(serie: str, staffel: int, nr: int) -> str:
    def kinder(i):
        k = api("GET", f"/items/{i}/children", token=TOKEN["admin"])
        return k if isinstance(k, list) else k.get("items", [])
    for s in kinder(titel(serie, "series")):
        if s.get("seasonNo") == staffel and s.get("kind") == "season":
            return next((f["id"] for f in kinder(s["id"]) if f.get("episodeNo") == nr), "")
    return ""


def regel(minuten: int, von: str = "00:01", bis: str = "23:59", aktiv: bool = True):
    """Bildschirmzeit für Mia. Ein Fenster über den ganzen Tag, damit die Regel gilt, aber nichts sperrt."""
    t = {"von": von, "bis": bis, "minuten": minuten}
    return api("PUT", f"/admin/accounts/{IDS['Mia']}/bildschirmzeit",
               {"aktiv": aktiv, "schultage": t, "wochenende": t}, TOKEN["admin"],
               {"X-Lumen-Bestaetigung": r.PASSWORT})


def vorbereiten():
    """Leitungen legen, die Adresse von aussen eintragen, Profile anlegen."""
    global heim, aussen
    server_aus()
    sql("INSERT INTO setting (key, value) VALUES ('aussen.adresse', 'http://10.0.2.2:%d') "
        "ON CONFLICT (key) DO UPDATE SET value = excluded.value;" % AUSSEN)
    server_an()
    heim, aussen = Leitung(HEIM), Leitung(AUSSEN, eigene_adresse())
    TOKEN["admin"] = anmelden_api(r.NAME, r.PASSWORT)
    print("   von aussen gesehen:", api("GET", "/hello", basis=f"http://127.0.0.1:{AUSSEN}"), flush=True)
    if not any(p["name"] == "Mia" for p in api("GET", "/profiles")):
        for name, kind, art, geheim in (("Mia", True, "none", ""), ("Änni 🦊 Müller-Lüdenscheidt von und zu", False, "none", "")):
            a = api("POST", "/invite/redeem", {"code": einladung(kind, True), "name": name, "lockKind": art, "secret": geheim,
                                               "deviceName": "Rundgang", "deviceKind": "browser"})
            IDS[name] = a.get("account", {}).get("id", "")
    for p in api("GET", "/profiles"):
        IDS[p["name"]] = p["id"]
    Fremder.hallo = api("GET", "/hello")
    fremd = http.server.ThreadingHTTPServer(("127.0.0.1", FREMD), Fremder)
    threading.Thread(target=fremd.serve_forever, daemon=True).start()


# ---------------------------------------------------------------- Gerät

def neu_starten():
    sh(f"am force-stop {r.PAKET}")
    r.app_starten()
    # Googles Starter legt am Fernseher manchmal einen Dialog darüber.
    if r.TV and not r.im_vordergrund():
        r.sicherstellen()


def zuhause(sek: float = 40) -> bool:
    return warte(r.START if not r.TV else r"^(Startseite|Home)$|Weiterschauen|Continue Watching", sek) is not None


def abschiessen():
    """Der Prozess stirbt — wie bei Speichermangel, nicht wie „Beenden erzwingen"."""
    for p in sh(f"pidof {r.PAKET}").split():
        sh(f"kill -9 {p}")
    time.sleep(1)


def netz(an: bool):
    sh(f"svc wifi {'enable' if an else 'disable'}")
    sh(f"svc data {'enable' if an else 'disable'}")
    time.sleep(6 if an else 3)


def netz_wechselt():
    netz(False)
    netz(True)
    time.sleep(8)


def bild_flaeche() -> tuple[int, int, int, int]:
    for n, da, *lage in r.ansichten():
        if n.startswith("PlayerView") and da:
            # Nur links und rechts von dort: In der Höhe zählt die Ausgabe den
            # Rand mit der Aussparung doppelt (128 px zu tief, und jeder Tipp
            # ging unter den Knöpfen vorbei).
            return (lage[0], 0, lage[2], min(r.BREITE, r.HOEHE))
    return (0, 0, r.HOEHE, r.BREITE) if not r.TV else (0, 0, r.BREITE, r.HOEHE)


def knopf_im_player(rechts_dp: float, unten_dp: float = 0, oben_dp: float = 0) -> bool:
    """Ein Knopf der Steuerung, von der Ecke aus gemessen. Hält vorher an: Nur
    dann bleibt die Steuerung stehen — das Nachsehen dauert im Emulator länger
    als die 2,8 Sekunden, nach denen sie sich sonst ausblendet."""
    taste("KEYCODE_MEDIA_PAUSE", pause=1.5)
    x1, y1, x2, y2 = bild_flaeche()
    d = r.dichte()
    for _ in range(3):
        if r.steuerung_da():
            break
        tippen_bei((x1 + x2) // 2, y1 + int((y2 - y1) * 0.3))
        time.sleep(1)
    da = r.steuerung_da()
    tippen_bei(int(x2 - rechts_dp * d), int(y2 - unten_dp * d) if unten_dp else int(y1 + oben_dp * d))
    time.sleep(1.5)
    # Solange die Steuerung steht, sieht uiautomator nichts. Über die
    # MediaSession weiter — ein Dialog im Vordergrund schluckt die Taste.
    sh("cmd media_session dispatch play"); time.sleep(4)
    return da


def spielstand() -> tuple[int, int]:
    """Zustand (3 spielt, 2 angehalten) und Stelle in ms aus der MediaSession; (0, 0) ohne."""
    # Nur die eigene Sitzung: Ohne Player stünde sonst da, was eine andere App
    # meldet (die des Bluetooth-Dienstes steht immer auf 7, „Fehler").
    aus = sh("dumpsys media_session")
    for block in re.split(r"(?=\bpackage=)", aus):
        if not re.match(rf"package={re.escape(r.PAKET)}\b", block):
            continue
        m = re.search(r"state=PlaybackState \{state=\w*\(?(\d+)\)?, position=(-?\d+)", block)
        if m:
            return int(m.group(1)), int(m.group(2))
    return 0, 0


def download_stand(name: str = "") -> list[dict]:
    """Die Einträge der Downloads, direkt vom Gerät gelesen (adb root)."""
    aus = []
    for f in sh(f"ls {DATEN} /data/data/{r.PAKET}/files/downloads 2>/dev/null | grep json$").split():
        for o in (DATEN, f"/data/data/{r.PAKET}/files/downloads"):
            roh = sh(f"cat {o}/{f} 2>/dev/null")
            if roh.strip().startswith("{"):
                try:
                    aus.append(json.loads(roh) | {"_pfad": f"{o}/{f}"})
                except ValueError:
                    pass
    return [d for d in aus if not name or d.get("titel") == name]


def warte_download(name: str, zustand: str, sek: float = 60) -> dict:
    ende = time.time() + sek
    d: dict = {}
    while time.time() < ende:
        for d in download_stand(name):
            if d.get("zustand") == zustand:
                return d
        time.sleep(2)
    print(f"   Download {name}: {d.get('zustand')} statt {zustand} ({d.get('fehler')})", flush=True)
    return {}


def summe_geraet(d: dict) -> str:
    stamm = d["_pfad"][:-5]
    return sh(f"md5sum {stamm}-*").split(" ")[0]


def summe_hier(datei: str) -> str:
    for ordner, _, namen in os.walk(f"{SIM}/medien"):
        if datei in namen:
            with open(os.path.join(ordner, datei), "rb") as f:
                return hashlib.md5(f.read()).hexdigest()
    return ""


# ---------------------------------------------------------------- Der zweite Zuschauer

class Mitschauer:
    """Nina an ihrem Gerät: tritt mit dem Code bei und steuert über den WebSocket."""

    def __init__(self, antwort: dict):
        self.nachrichten: list[dict] = []
        s = socket.create_connection(("127.0.0.1", 8097), 10)
        s.sendall((f"GET /api/v1/zusammen/verbindung?ticket={antwort['ticket']} HTTP/1.1\r\nHost: 127.0.0.1:8097\r\n"
                   "Upgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: "
                   + base64.b64encode(os.urandom(16)).decode() + "\r\n\r\n").encode())
        kopf = b""
        while b"\r\n\r\n" not in kopf:
            kopf += s.recv(1)
        print("   Mitschauer:", kopf.split(b"\r\n")[0].decode(), flush=True)
        s.settimeout(None)
        self.s = s
        threading.Thread(target=self._lesen, daemon=True).start()
        threading.Thread(target=self._puls, daemon=True).start()

    def _puls(self):
        """Wie die Apps: Nach 75 Sekunden Stille legt der Server auf."""
        try:
            while not any(m.get("art") in ("ende", "getrennt") for m in self.nachrichten):
                time.sleep(20)
                self.sagen(art="ping")
        except OSError:
            pass

    def _genau(self, n: int) -> bytes:
        b = b""
        while len(b) < n:
            t = self.s.recv(n - len(b))
            if not t:
                raise OSError("zu")
            b += t
        return b

    def _lesen(self):
        try:
            while True:
                a, n = self._genau(2)
                n &= 127
                if n == 126:
                    n = struct.unpack(">H", self._genau(2))[0]
                elif n == 127:
                    n = struct.unpack(">Q", self._genau(8))[0]
                b = self._genau(n)
                if a & 15 == 1:
                    self.nachrichten.append(json.loads(b))
        except (OSError, ValueError):
            self.nachrichten.append({"art": "getrennt"})

    def sagen(self, **was):
        b, maske = json.dumps(was).encode(), os.urandom(4)
        kopf = bytes([0x81, 0x80 | len(b)]) if len(b) < 126 else bytes([0x81, 0xFE]) + struct.pack(">H", len(b))
        self.s.sendall(kopf + maske + bytes(c ^ maske[i % 4] for i, c in enumerate(b)))


# ---------------------------------------------------------------- Fälle

def aufstieg():
    """Von der vorigen Fassung auf diese: angemeldet bleiben, ohne Absturz."""
    alt = os.environ.get("VORGAENGER", "")
    if not alt or not os.path.exists(alt):
        r.anmelden()
        return
    r.adb("uninstall", r.PAKET)
    print("  ", r.adb("install", "-t", alt, timeout=180).strip(), flush=True)
    r.app_starten()
    ok = r.anmelden()
    pruefe("alte-fassung-angemeldet", ok, "die vorige Fassung ist angemeldet")
    sh("input keyevent KEYCODE_HOME"); time.sleep(2)
    print("  ", r.adb("install", "-r", "-t", "bobcine.apk", timeout=180).strip(), flush=True)
    r.app_starten()
    ok = zuhause(60)
    pruefe("aufstieg", ok, "nach dem Aufstieg noch angemeldet, gleich auf der Startseite")
    if not ok:
        # Ohne Anmeldung prüfte alles Weitere nichts.
        sh(f"pm clear {r.PAKET}"); r.app_starten(); r.anmelden()


def heim_weg():
    """Das Heimnetz ist weg, der Server von aussen da; dann beides weg; dann wieder zu Hause."""
    # Der Server hat zu Hause schon bewiesen, dass er das Token kennt.
    heim.schalten(False)
    neu_starten()
    pruefe("aussen-start", zuhause(60), "zu Hause antwortet niemand — die App kommt von aussen hinein")
    if waehle(r"^(Infos zu|More info about) Interstellar$") and waehle(r"(Weiter|Ansehen|Resume|Play)"):
        time.sleep(9)
        z, ms = spielstand()
        pruefe("aussen-wiedergabe", z == 3 and ms > 0, f"spielt von aussen (Zustand {z}, {ms} ms)")
        r.player_verlassen()
        r.drehen(False)
        zurueck()
    aussen.schalten(False)
    neu_starten()
    pruefe("beides-weg", bool(warte(r"nicht erreichbar|reach", 60)), "kein Weg: die Liste der Server mit einer Meldung")
    heim.schalten(True); aussen.schalten(True)
    pruefe("wieder-zu-hause", zuhause(40), "von selbst, sobald der Server wieder da ist")
    # Mitten in der Sitzung: WLAN weg und wieder da, zu Hause antwortet nicht mehr.
    heim.schalten(False)
    netz_wechselt()
    reiter(r.FILME)
    pruefe("netzwechsel-aussen", bool(warte(r"^Avatar", 30)), "nach dem Netzwechsel geht es von aussen weiter")
    heim.schalten(True)
    netz_wechselt()


def eigenes_zertifikat():
    """Von aussen nur verschlüsselt, mit dem Zertifikat, das sich der Server
    selbst ausstellt: Die App kommt hinein und spielt. Sitzt jemand
    dazwischen, bekommt er kein Geheimnis, und die App geht nicht hinein."""
    aussen.nur_tls = True
    heim.schalten(False)
    neu_starten()
    pruefe("zertifikat-start", zuhause(60), "von aussen nur über das eigene Zertifikat des Servers")
    time.sleep(3)
    foto("zertifikat-bilder")
    # Am Fernseher steht oben jedes Mal ein anderer Film; „Weiterschauen" bleibt.
    spielt = (tv_wiedergabe("Interstellar") or tv_wiedergabe("Dark") if r.TV else film_starten("Interstellar", von_vorn=False))
    time.sleep(6)
    z, ms = spielstand()
    # Der Fernseher meldet keine MediaSession; dort zählt, dass der Player offen ist.
    pruefe("zertifikat-wiedergabe", bool(spielt) and (r.TV or z == 3 and ms > 0), f"spielt (Zustand {z}, {ms} ms)")
    # Und gemeinsam mit jemandem zu Hause — der WebSocket geht denselben Weg.
    if r.TV:
        taste("KEYCODE_BACK", "KEYCODE_BACK", "KEYCODE_BACK", pause=1.2)
        r.sicherstellen()
        tv_beitreten("zertifikat-zusammen")
    else:
        r.player_verlassen(); r.drehen(False)
        gemeinsam_einladen("zertifikat-zusammen", netzwechsel=True)
    sh(f"am force-stop {r.PAKET}")
    if not r.TV:
        r.drehen(False)
    mitte = Mittelsmann(MITTE)
    aussen.ziel = MITTE
    neu_starten()
    weg = warte(UNERREICHBAR, 30)
    time.sleep(8)
    foto("zertifikat-dazwischen")
    pruefe("zertifikat-dazwischen-nichts", bool(weg) and mitte.anfragen >= 2 and not mitte.geheim,
           f"{mitte.anfragen} Anfragen beim Mann dazwischen, {mitte.geheim} mit Geheimnis")
    aussen.ziel, aussen.nur_tls = 8097, False
    heim.schalten(True)
    pruefe("zertifikat-wieder-da", zuhause(60), "danach von selbst wieder zu Hause")


def fremdes_wlan():
    """Unter der Adresse zu Hause antwortet ein Fremder mit der richtigen,
    öffentlichen Kennung. Er darf weder Token noch Schlüssel sehen."""
    aussen.schalten(False)
    heim.schalten(False); heim.ziel = FREMD; heim.schalten(True)
    GEHOERT.clear()
    neu_starten()
    time.sleep(20)
    foto("fremder-start")
    k = warte(r"nicht ausweis|kann nicht beweisen|anderer|nicht erreichbar|prove|different|Server", 20)
    geheim = [g for g in GEHOERT if re.search(r"Authorization|X-Lumen|Medienschl", g)]
    pruefe("fremder-bekommt-nichts", not geheim and any("beweis" in g for g in GEHOERT) and bool(k),
           f"{len(GEHOERT)} Anfragen, davon mit Geheimnis: {geheim[:5]}")
    heim.schalten(False); heim.ziel = 8097; heim.schalten(True); aussen.schalten(True)
    neu_starten()
    zuhause(60)
    # Und mitten in der Sitzung: das Gerät wechselt in das fremde WLAN.
    heim.schalten(False); heim.ziel = FREMD; heim.schalten(True); aussen.schalten(False)
    GEHOERT.clear()
    netz_wechselt()
    sh("input swipe 500 1500 500 700 200"); time.sleep(6)
    foto("fremder-mitten-drin")
    geheim = [g for g in GEHOERT if re.search(r"Authorization|X-Lumen|Medienschl", g)]
    pruefe("fremder-mitten-drin-nichts", not geheim, f"{len(GEHOERT)} Anfragen, mit Geheimnis: {geheim[:5]}")
    heim.schalten(False); heim.ziel = 8097; heim.schalten(True); aussen.schalten(True)
    neu_starten()
    pruefe("nach-dem-fremden", zuhause(60), "zurück im eigenen Netz noch angemeldet")


def film_starten(name: str, von_vorn: bool = True) -> bool:
    reiter(r.FILME)
    if not r.suche_nach_unten(rf"^{name}", 8) or not waehle(rf"^{name}"):
        return False
    time.sleep(3)
    if not (von_vorn and waehle(r"^(Von vorn|From the Beginning|Start Over)$", warten=2)):
        waehle(r"^(▶ ?)?(Ansehen|Weiter.*|Play|Watch|Resume.*|Continue.*)$")
    time.sleep(8)
    return spielstand()[0] in (3, 6)


def gemeinsam_einladen(vorn: str, netzwechsel: bool = False):
    """Am Telefon einen Code erzeugen; Nina tritt zu Hause bei, hält an,
    springt, spielt weiter — und die Pause am Telefon kommt bei ihr an."""
    nina = anmelden_api("Nina")
    pruefe(f"{vorn}-film-laeuft", film_starten("Interstellar"), "der Film läuft")
    # Oben rechts in der Steuerung (ohne Chromecast der einzige Knopf dort).
    knopf_im_player(38, oben_dp=36)
    if not warte(r"^(Code erzeugen|Create Code|Get Code)$", 10):
        foto(f"{vorn}-tafel", "keine Tafel „Gemeinsam schauen“", False)
        r.player_verlassen()
        return
    foto(f"{vorn}-tafel")
    waehle(r"^(Code erzeugen|Create Code|Get Code)$")
    k = warte(r"^\d{3} \d{3}$", 15)
    pruefe(f"{vorn}-code", bool(k), "der Code steht da, die App läuft weiter")
    if not k:
        r.player_verlassen()
        return
    a = api("POST", "/zusammen/beitreten", {"code": k.text.replace(" ", "")}, nina)
    n = Mitschauer(a)
    pruefe(f"{vorn}-nina-dabei", bool(warte(r"^Nina", 10)), "Nina steht unter „Dabei“")
    waehle(r"^(Zurück|Back)$")
    taste("KEYCODE_MEDIA_PLAY", pause=3)
    n.sagen(art="pause", positionMs=60_000)
    time.sleep(4)
    z, ms = spielstand()
    pruefe(f"{vorn}-nina-haelt-an", z == 2 and abs(ms - 60_000) < 2_500, f"Zustand {z}, {ms} ms (soll: angehalten bei 60 000)")
    n.sagen(art="play", positionMs=100_000)
    time.sleep(6)
    z, ms = spielstand()
    pruefe(f"{vorn}-nina-springt", z == 3 and 99_000 < ms < 115_000, f"Zustand {z}, {ms} ms (soll: spielt ab 100 000)")
    if netzwechsel:
        # Das Netz wechselt wirklich, und danach stirbt die Verbindung, ohne
        # dass es jemand sagt. Beide Male gilt Ninas Pause bald wieder hier.
        for name, tun in (("netzwechsel", netz_wechselt), ("leitung-tot", aussen.einfrieren)):
            n.sagen(art="play", positionMs=40_000); time.sleep(4)
            tun(); t0 = time.time()
            n.sagen(art="pause", positionMs=50_000)
            while time.time() - t0 < 60 and spielstand()[0] != 2:
                time.sleep(1)
            z, ms = spielstand()
            pruefe(f"{vorn}-{name}", z == 2 and abs(ms - 50_000) < 2_500 and not any(m.get("art") == "ende" for m in n.nachrichten),
                   f"nach {time.time() - t0:.0f} s Zustand {z}, {ms} ms (soll: angehalten bei 50 000)")
        n.sagen(art="play", positionMs=60_000); time.sleep(6)
    taste("KEYCODE_MEDIA_PAUSE", pause=2)
    arten = [m.get("stand", {}) for m in n.nachrichten if m.get("art") == "stand"]
    pruefe(f"{vorn}-telefon-haelt-an", bool(arten) and arten[-1].get("pausiert") is True, "die Pause am Telefon kommt bei Nina an")
    r.player_verlassen(); r.drehen(False)
    time.sleep(5)
    pruefe(f"{vorn}-ende", any(m.get("art") in ("ende", "getrennt") for m in n.nachrichten), "der Gastgeber geht: Nina erfährt es")
    zurueck()


def gemeinsam():
    """„Gemeinsam schauen" am Telefon: einladen und beitreten."""
    gemeinsam_einladen("zusammen")
    nina = anmelden_api("Nina")
    # Umgekehrt: Nina lädt ein, das Telefon tritt bei.
    a = api("POST", "/zusammen", {"itemId": titel("Interstellar"), "positionMs": 30_000, "pausiert": False}, nina)
    n = Mitschauer(a)
    reiter(r.SUCHE)
    if waehle(r"^(Sitzung beitreten|Join.*)$"):
        beitreten = r"^(Beitreten|Join)$"
        tafel = warte(beitreten, 15)
        foto("zusammen-beitreten", "", bool(tafel))
        if tafel:
            # Ohne Escape (tastatur_zu): Das schliesst hier die Tafel selbst.
            tippen_bei(*textfelder()[-1].mitte); time.sleep(4)
            tafel = warte(beitreten, 10)
            foto("zusammen-tafel-mit-tastatur", "", bool(tafel))
        if tafel:
            r.eingeben("000000")
            waehle(beitreten); time.sleep(3)
            foto("zusammen-falscher-code", "", bool(finde(beitreten)))
            tippen_bei(*textfelder()[-1].mitte); time.sleep(1)
            taste("KEYCODE_MOVE_END", *(["KEYCODE_DEL"] * 7), pause=0.1)
            # Ziffer um Ziffer wie von Hand: Nur so zeigt sich, wo die
            # Schreibmarke nach dem Abstand steht.
            for z in a["code"]:
                taste(f"KEYCODE_{z}", pause=0.7)
            f = [k.text for k in textfelder()]
            soll = a["code"][:3] + " " + a["code"][3:]
            pruefe("zusammen-code-getippt", bool(f) and f[-1] in (soll, a["code"]), f"im Feld {f}, soll {soll}")
            waehle(beitreten); time.sleep(10)
            z, ms = spielstand()
            pruefe("zusammen-beigetreten", z == 3 and ms > 30_000, f"Zustand {z}, {ms} ms (soll: spielt hinter 30 000)")
            r.player_verlassen(); r.drehen(False)
    else:
        foto("zusammen-beitreten", "kein Knopf „Sitzung beitreten“", False)
    n.sagen(art="ende")


def feld(name: str, rechts_dp: float, soll: str, waehlen: str = "") -> bool:
    """Ein Feld des Players öffnen; die Einträge liest uiautomator erst, wenn die Steuerung weg ist."""
    knopf_im_player(rechts_dp, unten_dp=114)
    k = warte(soll, 12)
    foto(name, "" if k else f"Feld ohne „{soll}“", bool(k))
    if k and waehlen:
        ok = waehle(waehlen, warten=4)
        taste("KEYCODE_MEDIA_PLAY", pause=4)
        z, _ = spielstand()
        pruefe(name + "-gewaehlt", ok and z in (3, 6), f"„{waehlen}“ gewählt, spielt weiter (Zustand {z})")
        return ok
    if k:
        taste("KEYCODE_BACK", pause=1)
    taste("KEYCODE_MEDIA_PLAY", pause=1)
    return bool(k)


def autoplay(an: bool):
    api("PATCH", "/me", {"prefs": {"autoplay": "1" if an else "0"}}, TOKEN["admin"])


def erste_folge():
    """Breaking Bad S1 F1, vom Anfang an. False, wenn sie nicht läuft."""
    api("DELETE", f"/items/{folge('Breaking Bad', 1, 1)}/finished", token=TOKEN["admin"])
    neu_starten(); zuhause(40)
    reiter(r"^(Serien|Shows)$")
    if not waehle(r"^Breaking Bad$"):
        return False
    time.sleep(3)
    r.suche_nach_unten(r"^(Staffel 1|Season 1)$", 3)
    waehle(r"^(Staffel 1|Season 1)$"); time.sleep(2)
    r.suche_nach_unten(r"Der Einstieg", 4)
    waehle(r"Der Einstieg"); time.sleep(4)
    if not spielstand()[0]:
        waehle(r"^(▶ ?)?(Ansehen|Weiter.*|Von vorn|Play|Resume.*)$"); time.sleep(4)
    taste(*(["KEYCODE_MEDIA_REWIND"] * 4), pause=0.2)
    return spielstand()[0] in (3, 6)


def felder_im_player():
    """Untertitel, Ton, Folgen, nächste Folge, Vorspann überspringen, „Als Nächstes"."""
    e = folge("Breaking Bad", 1, 1)
    print("   Vorspann:", api("PUT", f"/admin/items/{e}/intro", {"vonMs": 1_000, "bisMs": 26_000}, TOKEN["admin"]), flush=True)
    # Die Folgen dauern 29 Sekunden und gelten damit ganz als Abspann: Ohne
    # das läge die Karte „Als Nächstes" über den Knöpfen und spielte weiter.
    autoplay(False)
    if not erste_folge():
        foto("felder", "Breaking Bad läuft nicht", False)
        return
    k = warte(r"^(Vorspann überspringen|Skip Intro)$", 12)
    foto("vorspann", "", bool(k))
    if k:
        tippen_bei(*k.mitte); time.sleep(1.5)
        pruefe("vorspann-uebersprungen", spielstand()[1] >= 25_500, f"{spielstand()[1]} ms (soll: hinter 26 000)")
    # Von rechts: Zahnrad 38, Ton 92, Untertitel 146, Folgen 200, nächste Folge 254 (je 48 dp und 6 dp Abstand).
    if erste_folge():
        feld("feld-folgen", 200, r"Die Katze ist im Sack")
    if erste_folge():
        knopf_im_player(254, unten_dp=114)
        time.sleep(5)
        foto("naechste-folge")
        r.player_verlassen(); r.drehen(False); time.sleep(3)
        steht = json.dumps(api("GET", "/home", token=TOKEN["admin"]), ensure_ascii=False)
        pruefe("naechste-folge-laeuft", "Die Katze ist im Sack" in steht, "Folge 2 lief und steht in „Weiterschauen“")
    # „Als Nächstes" zählt herunter und startet die nächste Folge.
    autoplay(True)
    if erste_folge():
        k = warte(r"Als Nächstes|Up Next|Next", 12)
        foto("als-naechstes", "", bool(k))
        k = warte(r"Die Katze ist im Sack", 5)
        for _ in range(2):
            taste("KEYCODE_MEDIA_FAST_FORWARD", pause=0.4)
        time.sleep(14)
        pruefe("als-naechstes-laeuft", spielstand()[0] == 3, f"die nächste Folge läuft ({spielstand()[1]} ms)")
        r.player_verlassen(); r.drehen(False); time.sleep(2)
    # Untertitel und Ton an einem Film mit mehreren Spuren.
    neu_starten(); zuhause(40)
    if film_starten("Der Pate"):
        feld("feld-untertitel", 146, r"^(Aus|Off)$", r"^(Deutsch|German).*")
        foto("untertitel-im-bild")
    r.player_verlassen(); r.drehen(False); zurueck()
    neu_starten(); zuhause(40)
    if film_starten("Der Pate"):
        feld("feld-ton", 92, r"^(Englisch|English)", r"^(Englisch|English).*")
    r.player_verlassen(); r.drehen(False)
    time.sleep(3)
    aufgeraeumt("nach-felder")
    zurueck()


def aufgeraeumt(name: str):
    """Nach dem Player bleibt nichts zurück: keine MediaSession, kein Wecker, kein offener Decoder."""
    ms = "bobcine-" in sh("dumpsys media_session")
    wach = [z.strip() for z in sh("dumpsys power | grep -i 'wake lock'").splitlines() if "ExoPlayer" in z or r.PAKET in z]
    fokus = r.PAKET in sh("dumpsys audio | grep -A8 'Audio Focus stack'")
    pruefe(name, not ms and not wach and not fokus, f"MediaSession: {ms}, Wecker: {wach}, Tonfokus: {fokus}")


def server_startet_neu():
    """Mitten im Film: Der Server startet neu (der Medienschlüssel gilt nicht
    mehr) — und ist dann ganz weg."""
    neu_starten(); zuhause(40)
    film_starten("Interstellar")
    vorher = spielstand()[1]
    server_aus(); server_an()
    for _ in range(5):
        taste("KEYCODE_MEDIA_FAST_FORWARD", pause=0.5)
    time.sleep(12)
    z, ms = spielstand()
    pruefe("server-neu-gestartet", z == 3 and ms > vorher, f"spielt nach dem Neustart weiter (Zustand {z}, {vorher} → {ms} ms)")
    server_aus()
    for _ in range(8):
        taste("KEYCODE_MEDIA_REWIND", pause=0.3)
    k = warte(r"lässt sich nicht abspielen|abgerissen|can.t be played|can’t", 90)
    foto("server-weg-im-film", "", bool(k))
    server_an()
    waehle(r"^(Zurück|Back)$"); r.drehen(False)
    r.player_verlassen()
    time.sleep(2)
    zurueck()
    reiter(r.START)
    pruefe("server-wieder-da", zuhause(30), "zurück, und die App geht weiter")


# ------------------------------------------------------------ Downloads

def zur_filmseite(name: str) -> bool:
    reiter(r.FILME)
    ok = r.suche_nach_unten(rf"^{name}", 8) and waehle(rf"^{name}")
    time.sleep(3)
    return bool(ok)


def laden_antippen(stufe: str = "Original"):
    waehle(r"^(Herunterladen|Download)$"); time.sleep(3)
    r.systemfrage_erlauben()
    if warte(rf"^{stufe}$", 6):
        waehle(rf"^{stufe}$"); time.sleep(0.5)
        foto(f"stufe-{stufe.lower()}")
        waehle(r"^(Herunterladen|Download)$")
    time.sleep(2)


def downloads_faelle():
    sh("rm -rf /data/local/tmp/fuellung")
    # Eine kleinere Fassung: Der Server rechnet erst.
    if zur_filmseite("Matrix"):
        laden_antippen("720p")
        k = warte(r"^\d+ ?%$|^(Wartet|Waiting)$|Bereitet|Preparing", 10)
        foto("kleinere-fassung-unterwegs", "", bool(k))
        d = warte_download("Matrix", "fertig", 240)
        pruefe("kleinere-fassung-da", bool(d) and d.get("stufe") == "720p", f"{d.get('dateiname')}, {d.get('groesse')} Bytes")
        zurueck()
    # Abgeschossen mitten im Download: Er geht ohne die App weiter.
    heim.rate = 25_000
    if zur_filmseite("Zurück in die Zukunft"):
        laden_antippen()
        k = warte(r"^[1-9]\d? ?%$", 60)
        foto("download-prozent", "", bool(k))
        sh("cmd statusbar expand-notifications"); time.sleep(2)
        m = re.search(r"NotificationRecord\([^\n]*" + re.escape(r.PAKET) + r"[\s\S]{0,4000}?android\.progress=Integer \((\d+)\)", sh("dumpsys notification --noredact"))
        foto("download-mitteilung", f"Mitteilung mit Fortschritt: {m.group(1) if m else 'fehlt'}", bool(m), fremd=True)
        sh("cmd statusbar collapse"); time.sleep(1)
        sh("input keyevent KEYCODE_HOME"); time.sleep(1)
        abschiessen()
        vorher = download_stand("Zurück in die Zukunft")
        heim.rate = 0
        d = warte_download("Zurück in die Zukunft", "fertig", 180)
        gleich = bool(d) and summe_geraet(d) == summe_hier(d["dateiname"])
        foto("abgeschossen-laeuft-weiter", ok=gleich, fremd=True, notiz=f"vorher {[x.get('geladen') for x in vorher]}, danach vollständig und gleich: {gleich}")
        foto("abgeschossen-danach", fremd=True)
        # Gestorben nach dem letzten Byte: alles da, aber nicht als fertig vermerkt.
        if d:
            abschiessen()
            sh(f"sed -i 's/\"zustand\":\"fertig\"/\"zustand\":\"laedt\"/' {d['_pfad']}")
            neu_starten(); zuhause(40)
            d = warte_download("Zurück in die Zukunft", "fertig", 60)
            pruefe("schon-alles-da", bool(d) and summe_geraet(d) == summe_hier(d["dateiname"]), "wird fertig statt „Fehler“")
    neu_starten(); zuhause(40)
    # Die Datei verschwindet beim Server: Fehler, dann „Erneut".
    heim.rate = 60_000
    datei = next((os.path.join(o, n) for o, _, ns in os.walk(f"{SIM}/medien") for n in ns if n.startswith("Der Pate") and n.endswith(".mkv")), "")
    if zur_filmseite("Der Pate") and datei:
        laden_antippen()
        time.sleep(4)
        os.rename(datei, datei + ".weg")
        heim.schalten(False); time.sleep(3); heim.schalten(True); heim.rate = 0
        d = warte_download("Der Pate", "fehler", 120)
        k = warte(r"^(Erneut|Retry|Try Again)$", 15)
        foto("download-gescheitert", str(d.get("fehler")), bool(d) and bool(k))
        os.rename(datei + ".weg", datei)
        waehle(r"^(Erneut|Retry|Try Again)$"); time.sleep(3)
        if warte(r"^Original$", 5):
            waehle(r"^Original$"); waehle(r"^(Herunterladen|Download)$")
        d = warte_download("Der Pate", "fertig", 90)
        pruefe("download-erneut", bool(d) and summe_geraet(d) == summe_hier(d["dateiname"]), "der zweite Versuch gelingt, Datei stimmt")
        zurueck()
    # Kein Platz: Der Satz nennt, was fehlt.
    frei = int((re.findall(r"\s(\d+)\s+\d+%", sh("df -k /data").splitlines()[-1]) or ["0"])[0])
    if frei > 400_000:
        sh(f"fallocate -l {(frei - 250_000) * 1024} /data/local/tmp/fuellung", timeout=120)
        if zur_filmseite("Catwoman"):
            waehle(r"^(Herunterladen|Download)$"); time.sleep(2)
            if warte(r"^Original$", 4):
                waehle(r"^Original$"); waehle(r"^(Herunterladen|Download)$")
            k = warte(r"Platz|space|Dafür braucht es|This needs", 10)
            foto("download-kein-platz", k.text if k else "keine Meldung", bool(k))
            zurueck()
        sh("rm -f /data/local/tmp/fuellung")
    # Zu Ende geschaut und noch einmal: von vorn, nicht am Ende.
    reiter(r.ICH)
    sh("input swipe 500 500 500 1500 200"); time.sleep(1)
    if r.oeffne("downloads-liste", r"^Downloads$", r"Der Pate"):
        netz(False)
        waehle(r"^Der Pate$"); time.sleep(5)
        for _ in range(4):
            taste("KEYCODE_MEDIA_FAST_FORWARD", pause=0.5)
        time.sleep(8)
        r.drehen(False); zurueck(); time.sleep(2)
        waehle(r"^Der Pate$"); time.sleep(5)
        d = download_stand("Der Pate")
        foto("nochmal-von-vorn")
        time.sleep(6)
        d = download_stand("Der Pate")
        pruefe("nochmal-von-vorn-stand", bool(d) and 0 < d[0].get("stelle", 0) < 25, f"Stelle {[x.get('stelle') for x in d]} s")
        r.drehen(False); zurueck()
        netz(True)
        time.sleep(8)
        zurueck()


def profil_wechseln(name: str, geheim: str = "") -> bool:
    reiter(r.ICH)
    sh("input swipe 500 500 500 1500 200"); time.sleep(1)
    waehle(r"^(Profil wechseln|Switch Profile)$"); time.sleep(4)
    if not waehle(rf"^{name}"):
        return False
    time.sleep(2)
    if geheim:
        felder = textfelder()
        if felder:
            tippen_bei(*felder[0].mitte); time.sleep(1)
            r.eingeben(geheim); taste("KEYCODE_ENTER", pause=3); tastatur_zu()
    return zuhause(30)


def grenzen(alter: int):
    """Mia: bis zu welchem Alter, mit Recht zum Herunterladen."""
    api("PUT", f"/admin/accounts/{IDS['Mia']}/limits", {"limits": {
        "maxAge": alter, "allowUnrated": False, "maxStreams": 4, "allowTranscode": True, "allowDownload": True,
        "maxDownloads": 0, "remoteQuality": "1080p"}, "libraries": [b["id"] for b in api("GET", "/admin/libraries", token=TOKEN["admin"])]},
        TOKEN["admin"], {"X-Lumen-Bestaetigung": r.PASSWORT})


def kinderprofil():
    """Mia, 12: ohne Regel laden; dann gilt eine Bildschirmzeit."""
    grenzen(12)
    pruefe("mia", profil_wechseln("Mia"), "Kinderprofil angemeldet")
    if zur_filmseite("Inception"):
        laden_antippen()
        pruefe("mia-geladen", bool(warte_download("Inception", "fertig", 60)), "darf herunterladen")
        zurueck()
    regel(0)
    neu_starten(); zuhause(40)
    reiter(r.ICH); time.sleep(3)
    foto("mia-ich", "Bildschirmzeit unter „Ich“", bool(finde(r"^(Bildschirmzeit|Screen Time)$")))

    def aus_downloads():
        reiter(r.ICH)
        sh("input swipe 500 500 500 1500 200"); time.sleep(1)
        waehle(r"^Downloads$"); time.sleep(3)
        waehle(r"^Inception$"); time.sleep(5)

    # Im Zeitfenster: läuft. Dann geht das Fenster zu: hält an.
    aus_downloads()
    pruefe("mia-download-laeuft", any(n.startswith("PlayerView") and da for n, da, *_ in r.ansichten()), "im Zeitfenster spielt der Download")
    regel(0, *(("20:00", "21:00") if time.localtime().tm_hour < 12 else ("03:00", "04:00")))
    k = warte(r"Schluss|Pause|that.s it|That’s it|break", 45)
    foto("mia-download-schluss", k.text if k else "läuft weiter", bool(k))
    waehle(r"^(Zurück|Back)$"); r.drehen(False)
    # Ohne Server: gesperrt, weil eine Regel gilt.
    regel(0)
    neu_starten(); zuhause(40)
    heim.schalten(False); aussen.schalten(False)
    neu_starten()
    if warte(r"Downloads? ansehen|View \d+ Download|^Zu den Downloads$|^Go to Downloads$", 60):
        waehle(r"Downloads? ansehen|View \d+ Download|^Zu den Downloads$|^Go to Downloads$"); time.sleep(3)
        waehle(r"^Inception$")
        k = warte(r"Ohne Verbindung zum Server|without a connection", 20)
        foto("mia-ohne-server", k.text if k else "spielt ohne Server", bool(k))
        waehle(r"^(Zurück|Back)$"); r.drehen(False)
    else:
        foto("mia-ohne-server", "kein Weg zu den Downloads", False)
    heim.schalten(True); aussen.schalten(True)
    neu_starten(); zuhause(40)
    # Die Tagesgrenze läuft mitten im Film ab.
    regel(1)
    film_starten("Interstellar")
    foto("mia-film")
    k = warte(r"Schluss|Pause|that.s it|That’s it|break", 200)
    foto("mia-zeit-um", k.text if k else "läuft weiter", bool(k))
    waehle(r"^(Zurück|Back)$"); r.drehen(False)
    r.player_verlassen(); zurueck()
    regel(0, aktiv=False)
    # Die Altersgrenze sinkt: Was schon geladen ist, bleibt zu.
    grenzen(6)
    neu_starten(); zuhause(40)
    reiter(r.ICH); sh("input swipe 500 500 500 1500 200"); time.sleep(1)
    waehle(r"^Downloads$")
    k = warte(r"nicht mehr freigegeben|no longer available", 20)
    foto("mia-nicht-mehr-freigegeben", "", bool(k))
    zurueck()


# ------------------------------------------------------------ Profile und Prozess

def pin_profil():
    pruefe("leo-falsche-pin", not profil_wechseln("Leo", "1111"), "falsche PIN öffnet nicht")
    foto("leo-meldung", "Satz des Servers", bool(finde(r"stimmt nicht|not right|wrong|incorrect|falsch")))
    felder = textfelder()
    if felder:
        time.sleep(4)
        tippen_bei(*felder[0].mitte); time.sleep(1)
        taste(*(["KEYCODE_DEL"] * 5), pause=0.1)
        r.eingeben("2580"); taste("KEYCODE_ENTER", pause=3); tastatur_zu()
    pruefe("leo-drin", zuhause(30), "die richtige PIN öffnet")


def einladung_einloesen():
    """Der Link aus der Nachricht, während jemand angemeldet ist."""
    code = einladung()
    sh(f"am start -a android.intent.action.VIEW -d 'bobcine://einladung/{code}' {r.PAKET}"); time.sleep(4)
    foto("einladung-frage", "", bool(finde(r"^(Abmelden und einlösen|Sign Out and Redeem|Sign out.*)$")))
    waehle(r"^(Abmelden und einlösen|Sign Out and Redeem|Sign out.*)$"); time.sleep(5)
    felder = textfelder()
    pruefe("einladung-formular", len(felder) >= 2 and code.replace("-", "") in felder[0].text.replace("-", ""), "das Formular mit dem Code aus dem Link")
    if len(felder) < 2:
        return
    waehle(r"^PIN$"); time.sleep(1)
    for i, t in ((1, "Gast Test"), (2, "4711")):
        f = textfelder()
        if len(f) > i:
            tippen_bei(*f[i].mitte); time.sleep(1); r.eingeben(t); tastatur_zu()
    foto("einladung-ausgefuellt")
    waehle(r"^(Profil anlegen|Create Profile)$")
    pruefe("einladung-eingeloest", zuhause(40), "neues Profil, gleich angemeldet")
    # Unsinn im Link darf nichts anrichten.
    for u in ("bobcine://einladung/%00%2F..%2F", "bobcine://einladung/" + "A" * 3000, "bobcine://einladung", "lumen://einladung/?einladung=x"):
        sh(f"am start -a android.intent.action.VIEW -d '{u}' {r.PAKET}"); time.sleep(1.5)
    waehle(r"^(Abbrechen|Cancel)$", warten=2)
    pruefe("einladung-unsinn", r.im_vordergrund(), "seltsame Links bringen die App nicht aus dem Tritt")


def prozesstod():
    """Android beendet die App im Hintergrund: Sie kommt an derselben Stelle wieder."""
    def sterben_und_zurueck():
        sh("input keyevent KEYCODE_HOME"); time.sleep(3)
        sh(f"am kill {r.PAKET}"); time.sleep(2)
        tot = not sh(f"pidof {r.PAKET}").strip()
        r.app_starten(); time.sleep(6)
        return tot
    if zur_filmseite("Inception"):
        tot = sterben_und_zurueck()
        pruefe("prozesstod-film", tot and bool(warte(r"^(Merken|Gemerkt|Watchlist|Add to Watchlist)$", 30)),
               f"Prozess war weg: {tot}; wieder auf der Titelseite")
        zurueck()
    reiter(r.SUCHE)
    f = textfelder()
    if f:
        tippen_bei(*f[0].mitte); time.sleep(1); r.eingeben("Dark"); time.sleep(2); tastatur_zu()
        r.drehen(True); r.drehen(False)
        pruefe("drehen-suche", any("Dark" in x.text for x in textfelder()), "die Eingabe übersteht das Drehen")
        sterben_und_zurueck()
        foto("prozesstod-suche")
    neu_starten(); zuhause(40)


def verwaltung_oeffnen() -> bool:
    reiter(r.ICH)
    sh("input swipe 500 500 500 1500 200"); time.sleep(1)
    if not waehle(r"^(Verwaltung|Administration)$"):
        return False
    time.sleep(3)
    f = textfelder()
    if f:
        tippen_bei(*f[0].mitte); time.sleep(1); r.eingeben(r.PASSWORT); taste("KEYCODE_ENTER", pause=4); tastatur_zu()
    return bool(warte(r"^(Laufende Wiedergaben|Active Streams|Streams.*)$|^(Installiert|Installed)$", 20))


def verwaltung_sperrt():
    pruefe("verwaltung-offen", verwaltung_oeffnen(), "mit dem Passwort offen")
    # Erst in eine andere App: Aus Bobcine heraus zeigt die Übersicht das
    # laufende Fenster selbst, nicht das aufbewahrte Bild.
    sh("am start -a android.settings.SETTINGS"); time.sleep(4)
    sh("input keyevent KEYCODE_APP_SWITCH"); time.sleep(3)
    foto("letzte-apps", "die Übersicht zeigt keine Verwaltung", fremd=True)
    sh("input keyevent KEYCODE_HOME"); time.sleep(130)
    r.app_starten(); time.sleep(4)
    offen = finde(r"^(Installiert|Installed)$") is not None
    pruefe("verwaltung-wieder-zu", bool(textfelder()) and not offen, "nach zwei Minuten im Hintergrund wieder zu")
    zurueck()
    verwaltung_oeffnen()
    sh("input keyevent KEYCODE_HOME"); time.sleep(2)
    sh(f"am kill {r.PAKET}"); time.sleep(1)
    r.app_starten(); time.sleep(8)
    pruefe("verwaltung-nach-prozesstod", finde(r"^(Installiert|Installed)$") is None, "nach dem Tod des Prozesses zu")
    # Nichts davon liegt auf der Platte.
    aus = sh(f"grep -rl {r.PASSWORT} /data/data/{r.PAKET} 2>/dev/null")
    klar = sh(f"cat /data/data/{r.PAKET}/shared_prefs/*.xml | grep -iE 'serverliste|token|suchverlauf|10\\.0\\.2\\.2'")
    pruefe("nichts-im-klartext", not aus.strip() and not klar.strip(), f"Passwort: {aus.strip() or 'nirgends'}; Klartext: {klar.strip()[:80] or 'nichts'}")
    neu_starten(); zuhause(40)


def leiste_schief() -> int:
    """Hochkant: Um wie viel steht die Leiste unten aus der Mitte (in dp)? Die
    Ränder einer früheren Lage zeigen sich genau dort."""
    k = aufbau()
    a, b = finde(r.START, k, bereich="unten"), finde(r.ICH, k, bereich="unten")
    if not a or not b:
        return 0
    return int(abs(a.mitte[0] - (r.BREITE - b.mitte[0])) / r.dichte())


def drehen_ueberall():
    """Jede Hauptseite drehen: dieselbe Seite, kein Absturz, und die Ränder
    der neuen Lage — auch nachdem sich die App für eine andere Sprache neu
    aufgebaut hat."""
    print("   vorher schief:", leiste_schief(), flush=True)
    for name, wo, da in (("startseite", r.START, r"Weiterschauen|Continue"), ("filme", r.FILME, r"^(Filme|Movies)$|^Avatar"),
                         ("serien", r"^(Serien|Shows)$", r"^(Serien|Shows)$|^Breaking Bad$"), ("suche", r.SUCHE, r"Titel, |Title|Suche|Search"),
                         ("ich", r.ICH, r"Profil wechseln|Switch Profile|Merkliste|Favoriten|Einstellungen")):
        r.drehen(False); reiter(wo); time.sleep(2)
        r.drehen(True); time.sleep(1)
        q = bool(warte(da, 8)); foto(f"drehen-{name}-quer", "", q)
        r.drehen(False); time.sleep(1)
        schief = leiste_schief()
        if schief > 8:
            aus = sh("dumpsys window displays | grep -iE 'cutout|InsetsSource' | head -20")
            print("   Ränder laut System:", aus[:1500], flush=True)
        pruefe(f"drehen-{name}", bool(warte(da, 8)) and schief <= 8, f"nach dem Drehen dieselbe Seite; Leiste {schief} dp aus der Mitte")


def erste_einrichtung():
    """Ein ganz neuer, leerer Server — eingerichtet vom Gerät aus."""
    os.makedirs(f"{SIM}/leer", exist_ok=True)
    server_an(LEER, "leer")
    reiter(r.ICH)
    if not (r.suche_nach_unten(r"^Server$", 8) and waehle(r"^Server$")):
        return
    time.sleep(3)
    waehle(r"^(Server hinzufügen|Add Server)$"); time.sleep(2)
    f = textfelder()
    if f:
        # Erst etwas, das keine Adresse für Bobcine ist: ein Satz, kein Absturz.
        tippen_bei(*f[0].mitte); time.sleep(1); r.eingeben("ftp://10.0.2.2"); tastatur_zu()
        waehle(r"^(Verbinden|Connect)$"); time.sleep(3)
        pruefe("adresse-ftp", r.im_vordergrund() and bool(textfelder()), "eine ftp-Adresse gibt eine Meldung")
        f = textfelder()
        tippen_bei(*f[0].mitte); time.sleep(0.5); taste("KEYCODE_MOVE_END", pause=0.2)
        taste(*(["KEYCODE_DEL"] * 20), pause=0.05)
        r.eingeben(f"10.0.2.2:{LEER}"); tastatur_zu()
        waehle(r"^(Verbinden|Connect)$"); time.sleep(5)
    pruefe("einrichten", bool(warte(r"Willkommen bei Bobcine|Welcome to Bobcine", 15)), "der neue Server will eingerichtet werden")
    f = textfelder()
    if len(f) < 2:
        return
    for i, t in ((0, "Chef"), (1, "geheim-2026")):
        f = textfelder()
        tippen_bei(*f[i].mitte); time.sleep(1); r.eingeben(t); tastatur_zu()
    waehle(r"^(Server einrichten|Set Up Server)$")
    pruefe("leere-bibliothek", zuhause(40), "eingerichtet und angemeldet")
    for name, wo in (("filme", r.FILME), ("serien", r"^(Serien|Shows)$"), ("suche", r.SUCHE), ("ich", r.ICH)):
        reiter(wo); time.sleep(3); foto(f"leer-{name}")
    server_aus(LEER)


# ------------------------------------------------------------ Tablet

def tablet_faelle():
    """Englisch und grosse Schrift am Tablet, jede Hauptseite in beiden Lagen; keine Verwaltung."""
    pruefe("tablet-keine-verwaltung", not verwaltung_oeffnen(), "am Tablet gibt es keine Verwaltung")

    def seiten(vor: str):
        for name, wo in (("startseite", r.START), ("filme", r.FILME), ("serien", r"^(Serien|Shows)$"), ("suche", r.SUCHE), ("ich", r.ICH)):
            r.drehen(False); reiter(wo); time.sleep(2); foto(f"{vor}-{name}")
            r.drehen(True); foto(f"{vor}-{name}-quer"); r.drehen(False)
        if zur_filmseite("Inception"):
            foto(f"{vor}-film"); r.drehen(True); foto(f"{vor}-film-quer"); r.drehen(False); zurueck()
        reiter(r.ICH)
        if waehle(r"^(Einstellungen|Settings)$"):
            time.sleep(2); foto(f"{vor}-einstellungen"); zurueck()

    api("PATCH", "/me", {"prefs": {"sprache": "en-US"}}, TOKEN["admin"])
    neu_starten(); warte(r"^Home$", 40)
    foto("englisch-da", "", bool(finde(r"^Home$")))
    seiten("englisch")
    api("PATCH", "/me", {"prefs": {"sprache": "de-CH"}}, TOKEN["admin"])
    neu_starten(); zuhause(40)
    sh("settings put system font_scale 1.6"); time.sleep(5)
    seiten("gross")
    sh("settings put system font_scale 1.0"); time.sleep(3)


# ------------------------------------------------------------ Fernseher

def tv_faelle():
    ok = tv_wiedergabe("Interstellar")
    pruefe("tv-spielt", ok, "der Film läuft")
    nina = anmelden_api("Nina")
    aufgeraeumt_vorher = "ExoPlayer" in sh("dumpsys power | grep -i 'wake lock'")
    print("   Wecker beim Spielen:", aufgeraeumt_vorher, flush=True)
    # Der Server startet neu, und der Film läuft weiter.
    server_aus(); server_an()
    for _ in range(4):
        taste("KEYCODE_DPAD_RIGHT", pause=0.6)
    time.sleep(12)
    foto("tv-server-neu", "nach dem Neustart des Servers", finde(r"abgerissen|nicht abspielen") is None)
    taste("KEYCODE_BACK", "KEYCODE_BACK", "KEYCODE_BACK", pause=1.2)
    time.sleep(2)
    aufgeraeumt("tv-nach-player")
    r.sicherstellen()
    tv_beitreten("tv")
    # Heimnetz weg: von aussen weiter.
    heim.schalten(False); neu_starten()
    pruefe("tv-aussen", zuhause(60), "zu Hause antwortet niemand — von aussen hinein")
    heim.schalten(True)
    # Ein Fremder unter der Adresse zu Hause.
    aussen.schalten(False); heim.schalten(False); heim.ziel = FREMD; heim.schalten(True)
    GEHOERT.clear(); neu_starten(); time.sleep(20)
    geheim = [g for g in GEHOERT if re.search(r"Authorization|X-Lumen|Medienschl", g)]
    pruefe("tv-fremder", bool(GEHOERT) and not geheim, f"{len(GEHOERT)} Anfragen, mit Geheimnis: {geheim[:5]}")
    heim.schalten(False); heim.ziel = 8097; heim.schalten(True); aussen.schalten(True)
    neu_starten(); zuhause(60)
    # Der Prozess stirbt im Hintergrund.
    taste("KEYCODE_HOME", pause=3); sh(f"am kill {r.PAKET}"); time.sleep(1); r.app_starten()
    pruefe("tv-prozesstod", zuhause(40), "kommt angemeldet wieder")
    klar = sh(f"cat /data/data/{r.PAKET}/shared_prefs/*.xml | grep -iE 'serverliste|token|suchverlauf|10\\.0\\.2\\.2'")
    pruefe("tv-nichts-im-klartext", not klar.strip(), klar.strip()[:80] or "nichts")


def tv_beitreten(vorn: str):
    """Nina lädt zu Hause ein, der Fernseher tritt bei; ihre Pause hält ihn an."""
    nina = anmelden_api("Nina")
    a = api("POST", "/zusammen", {"itemId": titel("Interstellar"), "positionMs": 20_000, "pausiert": True}, nina)
    n = Mitschauer(a)
    waehle(r"^(Suchen?|Search)$", bereich="oben"); time.sleep(2)
    if waehle(r"^(Sitzung beitreten|Join.*)$"):
        time.sleep(2)
        f = textfelder()
        if f:
            r.fokussiere_feld(f[-1]); r.eingeben(a["code"]); tastatur_zu()
        else:
            r.eingeben(a["code"])
        foto(f"{vorn}-beitreten")
        waehle(r"^(Beitreten|Join)$"); time.sleep(10)
        foto(f"{vorn}-beigetreten")
        pruefe(f"{vorn}-dabei", any(len(m.get("teilnehmer") or []) >= 2 for m in n.nachrichten), "Nina sieht den Fernseher in der Sitzung")
        # Das Tippen dauert im Emulator länger als der Film: Erst jetzt los.
        # Bis ans Ende, dann springt Nina zurück — der Fernseher geht mit.
        # In der Sitzung zeichnet der Player jede Sekunde, und uiautomator
        # liest nichts. Was er dem Server meldet, sagt es genauer: erst
        # „gesehen", danach die Stelle, an die Nina gesprungen ist.
        api("POST", f"/items/{titel('Interstellar')}/progress", {"positionMs": 20_000, "durationMs": 150_000}, TOKEN["admin"])
        n.sagen(art="play", positionMs=145_000)
        am_ende = warte_auf(lambda: gemerkt("Interstellar")[1], 25)
        foto(f"{vorn}-am-ende", "der Film ist zu Ende", am_ende)
        n.sagen(art="pause", positionMs=40_000)
        zurueck = warte_auf(lambda: 38_000 <= gemerkt("Interstellar")[0] <= 42_000, 20)
        pruefe(f"{vorn}-zurueck-vom-ende", am_ende and zurueck, f"nach dem Ende zurück auf 0:40, gemerkt: {gemerkt('Interstellar')}")
        foto(f"{vorn}-pause-von-nina")
        taste("KEYCODE_MEDIA_PLAY", pause=3)
        st = [m["stand"] for m in n.nachrichten if m.get("art") == "stand"]
        pruefe(f"{vorn}-spielt-weiter", bool(st) and st[-1].get("pausiert") is False, f"Abspielen am Fernseher kommt bei Nina an: {st[-1:]}")
        taste("KEYCODE_BACK", "KEYCODE_BACK", "KEYCODE_BACK", pause=1.2)
    else:
        foto(f"{vorn}-beitreten", "kein Knopf „Sitzung beitreten“", False)
    n.sagen(art="ende")
    r.sicherstellen()


def tv_wiedergabe(name: str) -> bool:
    waehle(r"^(Startseite|Home)$", bereich="oben"); time.sleep(2)
    if not waehle(rf"^{name}$"):
        return False
    time.sleep(3)
    waehle(r"(Weiterschauen|Fortsetzen|Weiter bei|Ansehen|Play|Resume|Continue)"); time.sleep(8)
    return r.im_vordergrund() and finde(r"^(Startseite|Home|Merken)$") is None


# ---------------------------------------------------------------- Ablauf

# ------------------------------------------------------------ Ohne Server

UNERREICHBAR = r"^Dein Server ist nicht erreichbar$|^Your server can.t be reached$"
# So hiess es vorher — damit sich die Zeiten alter Fassungen vergleichen lassen.
AUCH_ALT = UNERREICHBAR + r"|nicht erreichbar|Can.t reach|can.t be reached|antwortet gerade sehr langsam|very slowly"
ERNEUT = r"^(Erneut versuchen|Try Again)$"
ZEITEN: list[str] = []


def sperre(an: bool, wie: str = "DROP"):
    """Pakete zum Server verwerfen (DROP) oder gleich abweisen (REJECT) — in
    der Firewall des Emulators, also wirklich so, wie es unterwegs geschieht."""
    sh("iptables -F OUTPUT")
    if an:
        for port in (HEIM, AUSSEN):
            sh(f"iptables -A OUTPUT -p tcp -d 10.0.2.2 --dport {port} -j {wie}" + (" --reject-with tcp-reset" if wie == "REJECT" else ""))


def dauer(muster: str, sek: float) -> float | None:
    """Sekunden, bis etwas dasteht. Ein Blick auf den Aufbau braucht im
    Emulator selbst ein bis drei Sekunden; die Zeit ist also eher zu lang."""
    t0 = time.time()
    while time.time() - t0 < sek:
        vor = time.time()
        if finde(muster):
            return vor - t0
        time.sleep(0.3)
    return None


def film_steht():
    """Mitten im Film ist der Server weg. Was schon geladen ist, läuft noch zu
    Ende; gezählt wird, wie lange danach das Bild ohne ein Wort steht."""
    beginn, steht, t = time.time(), None, None
    while t is None and time.time() - beginn < 120:
        vor = time.time()
        if finde(AUCH_ALT):
            t = vor
        elif steht is None and spielstand()[0] != 3:
            steht = vor
    nach = None if t is None else t - (steht or t)
    ZEITEN.append(f"im Film, verworfen: {'nie' if nach is None else f'{nach:.1f} s'} nach dem Stillstand"
                  + (f", {(steht or t) - beginn:.1f} s lief er noch aus dem Speicher" if t else ""))
    foto("film-ohne-server", ZEITEN[-1], nach is not None and nach < 12)


def ohne_server():
    """Jede Art, wie ein Server fehlen kann: nach wenigen Sekunden eine klare
    Seite, und von selbst weiter, sobald er wieder da ist."""
    def alles_gut():
        sperre(False)
        for l in (heim, aussen):
            if l.fueller:
                l.loch(False)
            l.verzug, l.stumm, l.ziel = 0, False, 8097
            l.schalten(True)
        sh("cmd connectivity airplane-mode disable")

    def einrichten(art: str):
        if art == "aus":
            sperre(True, "REJECT")
        elif art == "verworfen" and r.TV:
            heim.loch(True); aussen.loch(True)
        elif art == "verworfen":
            sperre(True)
        elif art == "vermittler-legt-auf":
            heim.schalten(False); aussen.schalten(False)
        elif art == "schweigt":
            heim.stumm = aussen.stumm = True
        elif art == "langsam":
            heim.verzug = aussen.verzug = 8
        elif art == "fremdes-wlan":
            heim.schalten(False); heim.ziel = FREMD; heim.schalten(True); aussen.schalten(False)
        elif art == "flugmodus":
            sh("cmd connectivity airplane-mode enable")

    # Am Fernseher wirken Firewall und Flugmodus des Emulators nicht.
    arten = (["verworfen"] if r.TV else ["aus", "verworfen"]) + ["vermittler-legt-auf", "schweigt", "langsam", "fremdes-wlan"]
    if r.API >= 30 and not r.TV:
        arten.append("flugmodus")
    for art in arten:
        alles_gut(); time.sleep(1)
        sh(f"am force-stop {r.PAKET}")
        einrichten(art); time.sleep(2)
        sh(f"monkey -p {r.PAKET} -c android.intent.category.{'LEANBACK_LAUNCHER' if r.TV else 'LAUNCHER'} 1")
        t = dauer(AUCH_ALT, 60)
        da = bool(finde(UNERREICHBAR, r.LETZTER_AUFBAU)) and bool(finde(ERNEUT, r.LETZTER_AUFBAU))
        ZEITEN.append(f"Start, {art}: {'nie' if t is None else f'{t:.1f} s'}")
        foto(f"start-{art}", ZEITEN[-1], t is not None and t < 9 and da)
        if art == "verworfen" and not r.TV:
            if waehle(r"^(Zu den Downloads|Go to Downloads)$"):
                time.sleep(2)
                pruefe("start-downloads", bool(finde(r"^Downloads$")) , "von der Seite direkt zu den Downloads")
                zurueck()
            else:
                foto("start-downloads", "kein Knopf", False)
        if art == "langsam":
            # Nichts ändern: Der Server antwortet ja, nur spät.
            t = dauer(r.START if not r.TV else r"^(Startseite|Home)$", 120)
            ZEITEN.append(f"doch verbunden, {art}: {'nie' if t is None else f'{t:.1f} s'}")
            foto(f"da-{art}", ZEITEN[-1], t is not None)
            continue
        alles_gut()
        t = dauer(r.START if not r.TV else r"^(Startseite|Home)$", 90)
        ZEITEN.append(f"von selbst wieder da, {art}: {'nie' if t is None else f'{t:.1f} s'}")
        foto(f"da-{art}", ZEITEN[-1] + " (nichts angetippt)", t is not None and t < 45)
        if t is None:
            neu_starten(); zuhause(40)

    # Angemeldet, eine Seite nach der anderen — und der Server ist weg.
    if not r.TV:
        reiter(r.FILME); warte(r"^Avatar", 20)
        sperre(True)
        waehle(r"^Avatar")
        t = dauer(AUCH_ALT, 60)
        # Erst heisst es vielleicht noch „langsam" — dann muss gleich klar sein, was ist.
        t2 = dauer(UNERREICHBAR, 20)
        t = None if t is None or t2 is None else t + t2
        ZEITEN.append(f"Seite öffnen, verworfen: {'nie' if t is None else f'{t:.1f} s'}")
        foto("seite-ohne-server", ZEITEN[-1], t is not None and t < 9 and bool(finde(UNERREICHBAR, r.LETZTER_AUFBAU)))
        zurueck()
        reiter(r"^(Serien|Shows)$")
        t = dauer(AUCH_ALT, 60)
        ZEITEN.append(f"nächste Seite, verworfen: {'nie' if t is None else f'{t:.1f} s'}")
        foto("reiter-ohne-server", ZEITEN[-1], t is not None and t < 9)
        alles_gut()
        t = dauer(r"^Breaking Bad$", 60)
        ZEITEN.append(f"Seite lädt von selbst neu: {'nie' if t is None else f'{t:.1f} s'}")
        foto("reiter-wieder-da", ZEITEN[-1] + " (nichts angetippt)", t is not None and t < 45)
        # Mitten im Film.
        film_starten("Interstellar")
        sperre(True)
        for _ in range(8):
            taste("KEYCODE_MEDIA_FAST_FORWARD", pause=0.3)
        film_steht()
        alles_gut()
        r.player_verlassen(); r.drehen(False); zurueck()
    elif tv_wiedergabe("Interstellar"):
        heim.loch(True); aussen.loch(True)
        for _ in range(8):
            taste("KEYCODE_MEDIA_FAST_FORWARD", pause=0.3)
        film_steht()
    alles_gut()
    print("\n".join(["", "ZEITEN"] + ZEITEN), flush=True)
    with open(os.path.join(r.AUS, "zeiten.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(ZEITEN) + "\n")


def rundgang():
    r.SERVER = f"10.0.2.2:{HEIM}"
    sh("settings put system accelerometer_rotation 0"); sh("settings put system user_rotation 0")
    vorbereiten()
    if r.RUNDGANG == "ohneserver":
        r.anmelden()
        teil("ohneserver", ohne_server)
        return
    if r.TV:
        r.anmelden()
        teil("tv", tv_faelle)
        teil("zertifikat", eigenes_zertifikat)
        return
    if r.TABLET:
        r.anmelden()
        teil("drehen", drehen_ueberall)
        teil("tablet", tablet_faelle)
        teil("drehen-2", drehen_ueberall)
        return
    if TEIL in ("0", "1"):
        teil("aufstieg", aufstieg)
        teil("aussen", heim_weg)
        teil("zertifikat", eigenes_zertifikat)
        teil("fremd", fremdes_wlan)
        teil("gemeinsam", gemeinsam)
        teil("felder", felder_im_player)
        teil("neustart", server_startet_neu)
    else:
        r.anmelden()
    if TEIL in ("0", "2"):
        teil("downloads", downloads_faelle)
        teil("kind", kinderprofil)
    if TEIL in ("0", "3"):
        teil("drehen", drehen_ueberall)
        teil("prozesstod", prozesstod)
        teil("verwaltung", verwaltung_sperrt)
        teil("einrichten", erste_einrichtung)
        neu_starten()
        waehle(r"^(Anderer Server|Other Server|Another Server)$", warten=20)
        waehle(r"10\.0\.2\.2:8094", warten=20)
        zuhause(30)
        teil("pin", pin_profil)
        teil("einladung", einladung_einloesen)
