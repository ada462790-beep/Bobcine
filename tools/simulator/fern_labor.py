#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Von unterwegs schauen, mit einem echten Server: das Labor für die Apps.

    fern_labor.py <bobcine> <datenordner> -- swift test --filter EchterServerTests

Startet einen zweiten Server mit einer Kopie des Datenordners. Zu Hause ist
dort nur 127.0.0.1; wer ihn über die eigene Adresse des Rechners erreicht,
kommt „von unterwegs". Als Adressen nennt der Server drei:

  https://192.0.2.1          nimmt keine Pakete an (Dokumentationsnetz,
                             RFC 5737) — wie Port 443 hinter einem Router,
                             der ihn nicht weiterleitet
  https://<eigene>:8198      ein Lauscher: zeigt sein eigenes Zertifikat und
                             reicht alles an den echten Server weiter
  https://<eigene>:8197      der Server selbst

GET http://127.0.0.1:8196/ nennt dem Test, was er braucht:
  /bericht      was beim Lauscher ankam ({"anfragen": n, "geheim": n})
  /zertifikat   startet den Server mit einem neuen Zertifikat neu

Nur Standardbibliothek und openssl. Am Ende ist alles wieder weg.
"""

from __future__ import annotations

import json
import os
import shutil
import socket
import sqlite3
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

SERVER, LAUSCHER, BEFEHLE = 8197, 8198, 8196
GEHEIM = (b"authorization:", b"bobcine-token", b'"secret"', b'"password"', b"key=")
ohne_proxy = urllib.request.build_opener(urllib.request.ProxyHandler({}))
stand = {"anfragen": 0, "geheim": 0}


def eigene_adresse() -> str:
    """Die Adresse, mit der dieser Rechner hinausginge (es geht nichts hinaus)."""
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    try:
        s.connect(("198.51.100.1", 9))
        return s.getsockname()[0]
    finally:
        s.close()


class Server:
    def __init__(self, programm: str, daten: Path, ip: str):
        self.programm, self.daten, self.ip, self.p = programm, daten, ip, None

    def an(self):
        umgebung = dict(os.environ, BOBCINE_HEIMNETZ="127.0.0.1",
                        BOBCINE_HOSTS=f"192.0.2.1:443,{self.ip}:{LAUSCHER},{self.ip}:{SERVER}")
        self.p = subprocess.Popen([self.programm, "--addr", f"0.0.0.0:{SERVER}", "--data", str(self.daten)],
                                  env=umgebung, stdout=open(self.daten / "labor.log", "ab"), stderr=subprocess.STDOUT)
        for _ in range(120):
            try:
                ohne_proxy.open(f"http://127.0.0.1:{SERVER}/api/v1/hello", timeout=2).read()
                return
            except OSError:
                time.sleep(0.5)
        raise SystemExit("der Server im Labor kam nicht hoch")

    def aus(self):
        if self.p:
            self.p.terminate()
            self.p.wait(timeout=30)

    def neues_zertifikat(self):
        self.aus()
        for name in ("port-zertifikat.pem", "port-schluessel.pem"):
            (self.daten / name).unlink()
        self.an()


def lauschen(ip: str, ordner: Path, bereit: threading.Event):
    """Der Mann in der Mitte: eigenes Zertifikat, alles andere echt."""
    zert, schl = ordner / "lauscher.crt", ordner / "lauscher.key"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-subj", "/CN=lauscher",
                    "-keyout", str(schl), "-out", str(zert)], check=True, capture_output=True)
    vorn = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    vorn.load_cert_chain(zert, schl)
    # Nach hinten prüft der Lauscher nichts: Er ist der Angreifer, und der
    # echte Server hat ein selbst ausgestelltes Zertifikat.
    hinten = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    hinten.check_hostname = False
    hinten.verify_mode = ssl.CERT_NONE
    tuer = socket.create_server((ip, LAUSCHER))
    bereit.set()

    def pumpen(von, nach, zaehlen):
        try:
            while stueck := von.recv(65536):
                if zaehlen:
                    klein = stueck.lower()
                    stand["anfragen"] += klein.count(b" http/1.1\r\n")
                    stand["geheim"] += any(g in klein for g in GEHEIM)
                nach.sendall(stueck)
        except (OSError, ValueError):
            pass
        for s in (von, nach):
            try:
                s.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass

    def bedienen(roh):
        try:
            a = vorn.wrap_socket(roh, server_side=True)
            b = hinten.wrap_socket(socket.create_connection((ip, SERVER), timeout=10), server_hostname=ip)
        except OSError:
            roh.close()
            return
        threading.Thread(target=pumpen, args=(b, a, False), daemon=True).start()
        pumpen(a, b, True)

    while True:
        roh, _ = tuer.accept()
        threading.Thread(target=bedienen, args=(roh,), daemon=True).start()


def main() -> int:
    trenner = sys.argv.index("--")
    programm, quelle = os.path.abspath(sys.argv[1]), Path(sys.argv[2])
    befehl = sys.argv[trenner + 1:]
    ip = eigene_adresse()
    with tempfile.TemporaryDirectory(prefix="fernlabor-") as t:
        daten = Path(t) / "daten"
        shutil.copytree(quelle, daten, ignore=shutil.ignore_patterns("bobcine.db*"))
        von, nach = sqlite3.connect(quelle / "bobcine.db"), sqlite3.connect(daten / "bobcine.db")
        von.backup(nach)
        von.close()
        nach.close()
        server = Server(programm, daten, ip)
        server.an()
        bereit = threading.Event()
        threading.Thread(target=lauschen, args=(ip, Path(t), bereit), daemon=True).start()
        if not bereit.wait(30):
            raise SystemExit("der Lauscher im Labor kam nicht hoch")

        class Befehle(BaseHTTPRequestHandler):
            def do_GET(self):  # noqa: N802 — so heisst es in der Standardbibliothek
                if self.path == "/zertifikat":
                    server.neues_zertifikat()
                roh = json.dumps(stand).encode()
                self.send_response(200)
                self.send_header("Content-Length", str(len(roh)))
                self.end_headers()
                self.wfile.write(roh)

            def log_message(self, *_):
                pass

        tuer = ThreadingHTTPServer(("127.0.0.1", BEFEHLE), Befehle)
        threading.Thread(target=tuer.serve_forever, daemon=True).start()
        print(f"[labor] Server {ip}:{SERVER}, Lauscher {ip}:{LAUSCHER}", flush=True)
        try:
            return subprocess.run(befehl, env=dict(
                os.environ, BOBCINE_LABOR_HEIM=f"http://127.0.0.1:{SERVER}", BOBCINE_LABOR_IP=ip,
                BOBCINE_LABOR_BEFEHLE=f"http://127.0.0.1:{BEFEHLE}")).returncode
        finally:
            server.aus()
            if os.environ.get("LABOR_PROTOKOLL"):
                print((daten / "labor.log").read_text(errors="replace")[-4000:], flush=True)


if __name__ == "__main__":
    sys.exit(main())
