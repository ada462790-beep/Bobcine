#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Eine kleine Attrappe von TMDb für den Simulator-Ablauf.

    python3 tools/simulator/tmdb_attrappe.py 8099

Der Testserver hat kein Netz und keinen Schlüssel — damit gäbe es beim
Wünschen nie einen Vorschlag, und genau dieser Weg (tippen, Vorschlag
antippen, „Gewünscht") bliebe ungeprüft. Die Attrappe kennt eine Handvoll
Titel und einfarbige Plakate. Der Server findet sie über BOBCINE_TMDB_URL
und BOBCINE_TMDB_IMG_URL; einen Schlüssel braucht er trotzdem, irgendeinen
(`meta.tmdb_key`).

Nebenbei spielt sie die Stelle, an der der Server nach Updates sieht
(BOBCINE_UPDATE_API): Es gibt eine neuere Fassung, aber ohne Dateien —
so lässt sich „Jetzt aktualisieren" in den Apps bis zur Meldung prüfen,
dass es nicht ging, ohne den Testserver je zu tauschen.

Alles, was die Attrappe nicht kennt, beantwortet sie mit 404 — für den
Server heisst das „bei TMDb gibt es das nicht".
"""

from __future__ import annotations

import json
import re
import struct
import sys
import zlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from socketserver import TCPServer
from urllib.parse import parse_qs, urlparse

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8099

# (Kennung, Art, Titel, Originaltitel, Jahr, Farbe)
TITEL = [
    (438631, "movie", "Dune", "Dune", 2021, (150, 104, 60)),
    (693134, "movie", "Dune: Part Two", "Dune: Part Two", 2024, (176, 84, 40)),
    (841, "movie", "Der Wüstenplanet", "Dune", 1984, (120, 90, 70)),
    (90228, "tv", "Dune: Prophecy", "Dune: Prophecy", 2024, (70, 70, 96)),
    (447365, "movie", "Guardians of the Galaxy Vol. 3", "Guardians of the Galaxy Vol. 3", 2023, (80, 60, 130)),
    (103340, "tv", "Der sehr lange Titel einer Serie, die es wirklich nur zum Prüfen gibt",
     "The Very Long Title", 2023, (40, 110, 90)),
]


def plakat(farbe: tuple[int, int, int], b: int = 92, h: int = 138) -> bytes:
    """Ein PNG mit senkrechtem Verlauf — ohne fremde Bibliothek."""
    zeilen = b""
    for y in range(h):
        f = 1.0 - 0.75 * y / h
        zeilen += b"\0" + bytes(int(k * f) for k in farbe) * b
    def stueck(art: bytes, daten: bytes) -> bytes:
        return struct.pack(">I", len(daten)) + art + daten + struct.pack(">I", zlib.crc32(art + daten))
    return (b"\x89PNG\r\n\x1a\n" + stueck(b"IHDR", struct.pack(">IIBBBBB", b, h, 8, 2, 0, 0, 0))
            + stueck(b"IDAT", zlib.compress(zeilen)) + stueck(b"IEND", b""))


def eintrag(t: tuple) -> dict:
    nr, art, titel, original, jahr, _ = t
    e = {"id": nr, "media_type": art, "poster_path": f"/plakat{nr}.png", "popularity": 10.0,
         "overview": "Ein Titel der Attrappe.", "adult": False}
    if art == "movie":
        e |= {"title": titel, "original_title": original, "release_date": f"{jahr}-06-01"}
    else:
        e |= {"name": titel, "original_name": original, "first_air_date": f"{jahr}-06-01"}
    return e


class Antwort(BaseHTTPRequestHandler):
    def _schicken(self, code: int, daten: bytes, typ: str = "application/json"):
        self.send_response(code)
        self.send_header("Content-Type", typ)
        self.send_header("Content-Length", str(len(daten)))
        self.end_headers()
        self.wfile.write(daten)

    def do_GET(self):  # noqa: N802 — so heisst es in der Standardbibliothek
        u = urlparse(self.path)
        if m := re.search(r"/plakat(\d+)\.png$", u.path):
            for t in TITEL:
                if t[0] == int(m.group(1)):
                    return self._schicken(200, plakat(t[5]), "image/png")
        if u.path.endswith("/search/multi"):
            frage = (parse_qs(u.query).get("query") or [""])[0].lower()
            treffer = [eintrag(t) for t in TITEL if frage in t[2].lower() or frage in t[3].lower()]
            return self._schicken(200, json.dumps({"page": 1, "results": treffer}).encode())
        if m := re.search(r"/(movie|tv)/(\d+)$", u.path):
            for t in TITEL:
                if t[0] == int(m.group(2)) and t[1] == m.group(1):
                    return self._schicken(200, json.dumps(eintrag(t)).encode())
        if u.path.endswith("/releases/latest"):
            return self._schicken(200, json.dumps({
                "tag_name": "v9.9.9", "html_url": "https://example.org/", "published_at": "2026-12-01T00:00:00Z",
                "body": "Nur zum Prüfen.", "assets": []}).encode())
        self._schicken(404, b'{"status_code":34,"status_message":"not found"}')

    def log_message(self, *_):  # still: das Protokoll des Servers genügt
        pass


if __name__ == "__main__":
    class Ohr(ThreadingHTTPServer):
        def server_bind(self):
            # Ohne den Namen des Rechners nachzuschlagen (siehe regie.py).
            TCPServer.server_bind(self)
            self.server_name, self.server_port = "127.0.0.1", self.server_address[1]

    Ohr(("127.0.0.1", PORT), Antwort).serve_forever()
