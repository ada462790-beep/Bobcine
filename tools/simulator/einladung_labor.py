# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Jemand, der noch nie zu Hause war, kommt mit einem Link herein: der
Server dazu, für die Rundgänge am Mac (regie.py) und im Android-Emulator
(android_einladung.py).

Ein zweiter, echter Bobcine-Server mit einer Kopie der Testbibliothek und
eigener Kennung, mit dem Zertifikat, das er sich selbst ausstellt. Erreichbar
ist er für die App nur unter einem öffentlich aussehenden Namen
(bobcine.example.org) mit einer öffentlichen Adresse aus dem Netz für
Beispiele (203.0.113.10, RFC 5737), die es nur auf diesem Rechner gibt. So
sieht er die App wie jemanden aus dem Internet: keine Profilauswahl, kein
http, PIN oder Passwort ist Pflicht. Zu Hause ist nur 127.0.0.1.

Vorher, mit sudo (simulator.yml):
    Linux: ip addr add 203.0.113.10/32 dev lo
    Mac:   ifconfig lo0 alias 203.0.113.10
    und „203.0.113.10 bobcine.example.org" in /etc/hosts
"""

from __future__ import annotations

import json
import os
import shutil
import socket
import sqlite3
import ssl
import subprocess
import time
import urllib.error
import urllib.request

ADRESSE, NAME, PORT = "203.0.113.10", "bobcine.example.org", 8397
HIER = f"http://127.0.0.1:{PORT}"
SIM = os.environ.get("SIM", "/tmp/bobcine-sim")
CHEF = os.environ.get("LUMEN_TEST_NAME") or "Admin"
GEHEIM = os.environ.get("LUMEN_TEST_PASSWORT") or "lumen-sim-2026"
ohne_proxy = urllib.request.build_opener(urllib.request.ProxyHandler({}))


class Labor:
    def __init__(self, programm: str):
        self.programm, self.daten, self.p, self.token = programm, f"{SIM}/einladung", None, ""
        self.protokoll = f"{SIM}/einladung.log"

    def vorbereiten(self):
        """Die Kopie: dieselbe Bibliothek, aber ein anderer Server."""
        if os.path.isdir(self.daten):
            return
        shutil.copytree(f"{SIM}/daten", self.daten,
                        ignore=shutil.ignore_patterns("bobcine.db*", "*.pem", "*.crt", "*.key"))
        von, nach = sqlite3.connect(f"{SIM}/daten/bobcine.db"), sqlite3.connect(f"{self.daten}/bobcine.db")
        von.backup(nach)
        # Auch ohne die eingetragene Adresse der Testbibliothek: Der Name kommt
        # wie beim Besitzer aus der Umgebung (BOBCINE_HOSTS).
        nach.execute("DELETE FROM setting WHERE key IN ('server.kennung', 'aussen.adresse') OR key LIKE 'fern.%'")
        nach.commit()
        von.close()
        nach.close()

    def an(self):
        self.vorbereiten()
        if self.p and self.p.poll() is None:
            return
        umgebung = dict(os.environ, BOBCINE_HEIMNETZ="127.0.0.1", BOBCINE_HOSTS=f"{NAME}:{PORT}")
        self.p = subprocess.Popen([self.programm, "--addr", f"0.0.0.0:{PORT}", "--data", self.daten], env=umgebung,
                                  stdout=open(self.protokoll, "ab"), stderr=subprocess.STDOUT, start_new_session=True)
        for _ in range(120):
            try:
                ohne_proxy.open(f"{HIER}/api/v1/hello", timeout=2).read()
                break
            except OSError:
                time.sleep(0.5)
        else:
            raise RuntimeError("der Server im Labor kam nicht hoch")
        if not self.token:
            self.token = self.anmelden(CHEF, GEHEIM)

    def aus(self):
        if self.p:
            self.p.terminate()
            self.p.wait(timeout=30)
            self.p = None

    def api(self, methode: str, pfad: str, daten=None, token: str | None = None):
        anf = urllib.request.Request(HIER + "/api/v1" + pfad, method=methode,
                                     data=json.dumps(daten).encode() if daten is not None else None)
        anf.add_header("Content-Type", "application/json")
        anf.add_header("X-Lumen-Bestaetigung", GEHEIM)
        token = self.token if token is None else token
        if token:
            anf.add_header("Authorization", "Bearer " + token)
        try:
            with ohne_proxy.open(anf, timeout=30) as a:
                return json.loads(a.read().decode() or "null")
        except urllib.error.HTTPError as e:
            raise RuntimeError(f"{methode} {pfad}: {e.code} {e.read().decode(errors='replace')[:300]}") from e

    def anmelden(self, name: str, geheim: str) -> str:
        karte = next(p for p in self.api("GET", "/profiles", token="") if p["name"] == name)
        return self.api("POST", "/unlock", {"profileId": karte["id"], "secret": geheim,
                                            "deviceName": "Regie", "deviceKind": "browser"}, token="")["token"]

    def von_draussen(self) -> int:
        """Ein angemeldetes Gerät fragt aus dem Internet — danach nennt die
        Verwaltung den Link „Neues Gerät". Der Kopf der Antwort zählt."""
        t = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        # Der eigene Server auf diesem Rechner: Sein Zertifikat kennt niemand.
        t.check_hostname, t.verify_mode = False, ssl.CERT_NONE
        with t.wrap_socket(socket.create_connection((ADRESSE, PORT), 10, source_address=(ADRESSE, 0)), server_hostname=NAME) as s:
            s.sendall(f"GET /api/v1/me/verbindung HTTP/1.1\r\nHost: {NAME}:{PORT}\r\n"
                      f"Authorization: Bearer {self.token}\r\nConnection: close\r\n\r\n".encode())
            return int(s.recv(4096).split(b" ")[1])

    def geraet(self) -> dict:
        """Der Link „Neues Handy von unterwegs anmelden" aus der Verwaltung."""
        self.an()
        status = self.von_draussen()
        stand = self.api("GET", "/admin/remote")["direkt"]
        return {"link": (stand.get("geraet") or {}).get("link", ""), "ampel": stand.get("ampel"), "von_draussen": status}

    def einladung(self, tage: int = 7) -> dict:
        """Eine neue Einladung, wie die Verwaltung sie anlegt."""
        self.an()
        libs = [b["id"] for b in self.api("GET", "/admin/libraries")]
        return self.api("POST", "/admin/invites", {"days": tage, "libraries": libs, "limits": {}})

    def verbraucht(self) -> dict:
        """Eine Einladung, die schon jemand benutzt hat."""
        e = self.einladung()
        self.api("POST", "/invite/redeem", {"code": e["code"], "name": f"Schon da {int(time.time()) % 10000}", "lockKind": "pin",
                                            "secret": "4711", "deviceName": "Regie", "deviceKind": "browser"}, token="")
        return e

    def anfragen(self) -> list[str]:
        """Die Profile dieses Servers."""
        return [k["name"] for k in self.api("GET", "/admin/accounts")]
