#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Richtet einen frisch gestarteten Bobcine-Server für den Simulator-Ablauf ein.

    python3 tools/simulator/einrichten.py http://127.0.0.1:8097 /tmp/bobcine-sim/medien

Legt über die Schnittstelle an, was die Apps danach vorfinden sollen:
den Besitzer (Name und Passwort aus BOBCINE_TEST_NAME/BOBCINE_TEST_PASSWORT),
die Bibliotheken „Filme" und „Serien" aus bibliothek.sh, wartet, bis der
Durchlauf fertig ist, und setzt Fortschritt für einen Film und eine Folge,
damit „Weiterschauen" etwas zeigt.

Die Rotten-Tomatoes-Werte kommen sonst nur über OMDb; hier schreibt sie
`tomaten.sql` direkt in die Datenbank (nach dem Anhalten des Servers),
siehe simulator.yml. Dieses Skript gibt die Kennungen dafür aus.

Nur Standardbibliothek — es läuft auf dem Ubuntu- wie auf dem Mac-Rechner.
"""

from __future__ import annotations

import json
import os
import sys
import time
import urllib.error
import urllib.request

BASIS = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else "http://127.0.0.1:8097"
MEDIEN = sys.argv[2] if len(sys.argv) > 2 else "/tmp/bobcine-sim/medien"
# BOBCINE_TEST_…, sonst die Namen von früher (BOBINE_TEST_…, LUMEN_TEST_…), die die
# UI-Tests der Apps und simulator.yml noch setzen können. Die Vorgabe passt
# zu tools/simulator/android_rundgang.py.
NAME = (os.environ.get("BOBCINE_TEST_NAME") or os.environ.get("BOBINE_TEST_NAME")
        or os.environ.get("LUMEN_TEST_NAME") or "Admin")
PASSWORT = (os.environ.get("BOBCINE_TEST_PASSWORT") or os.environ.get("BOBINE_TEST_PASSWORT")
            or os.environ.get("LUMEN_TEST_PASSWORT") or "lumen-test-2026")
TOKEN = ""


def rufe(methode: str, pfad: str, daten=None, erwarte_fehler=False):
    url = BASIS + "/api/v1" + pfad
    roh = json.dumps(daten).encode() if daten is not None else None
    anf = urllib.request.Request(url, data=roh, method=methode)
    anf.add_header("Content-Type", "application/json")
    anf.add_header("Accept-Language", "de-CH")
    if TOKEN:
        anf.add_header("Authorization", "Bearer " + TOKEN)
    try:
        with urllib.request.urlopen(anf, timeout=30) as antw:
            text = antw.read().decode() or "null"
            return json.loads(text)
    except urllib.error.HTTPError as e:
        text = e.read().decode(errors="replace")
        if erwarte_fehler:
            return {"_status": e.code, "_text": text}
        raise SystemExit(f"{methode} {pfad}: {e.code} {text}")


def warte_auf_server():
    for _ in range(120):
        try:
            return rufe("GET", "/hello")
        except Exception:  # noqa: BLE001 — Server startet noch
            time.sleep(1)
    raise SystemExit("Server antwortet nicht")


def familie(sql):
    """Ein zweites Profil („Nina", ohne PIN, ohne Downloads) mit so vielen
    Wünschen, wie sie auf einem echten Server liegen: gut hundert Titel,
    dreihundert Einträge, eine Serie allein mit 21 Folgen. Damit zeigt sich,
    ob die Wunschseite sie bündelt. Dazu ein paar eigene vom Besitzer.

    Die Wünsche kommen als SQL dazu: Für eine Folge verlangt die
    Schnittstelle eine Serie mit TMDb-Kennung, und die gibt es hier nicht.
    """
    global TOKEN
    besitzer = TOKEN
    ich = rufe("GET", "/me")["account"]["id"]
    if any(p.get("name") == "Nina" for p in rufe("GET", "/profiles") or []):
        return
    libs = [b["id"] for b in rufe("GET", "/admin/libraries") or []]
    inv = rufe("POST", "/admin/invites", {"days": 7, "libraries": libs, "limits": {
        "maxAge": 18, "allowUnrated": True, "maxStreams": 2, "allowTranscode": True,
        "allowDownload": False, "maxDownloads": 1, "remoteQuality": "1080p"}}, erwarte_fehler=True)
    if "_status" in inv:
        print("WARNUNG: keine Einladung für Nina:", inv, file=sys.stderr)
        return
    TOKEN = ""
    neu = rufe("POST", "/invite/redeem", {"code": inv["code"], "name": "Nina", "lockKind": "none", "secret": "",
                                          "deviceName": "Simulator-Einrichtung", "deviceKind": "browser"})
    TOKEN = besitzer
    nina = neu["account"]["id"]
    print("zweites Profil Nina", nina)

    # Ein drittes mit PIN: für die PIN-Abfrage nach der Profilwahl.
    TOKEN = besitzer
    inv = rufe("POST", "/admin/invites", {"days": 7, "libraries": libs, "limits": {
        "maxAge": 18, "allowUnrated": True, "maxStreams": 2, "allowTranscode": True,
        "allowDownload": False, "maxDownloads": 1, "remoteQuality": "1080p"}}, erwarte_fehler=True)
    if "_status" not in inv:
        TOKEN = ""
        rufe("POST", "/invite/redeem", {"code": inv["code"], "name": "Leo", "lockKind": "pin", "secret": "2580",
                                        "deviceName": "Simulator-Einrichtung", "deviceKind": "browser"},
             erwarte_fehler=True)
        TOKEN = besitzer

    # Wie der Server nur der Tag — alle vor heute, damit ein neuer Wunsch im
    # Rundgang wirklich der neueste ist und zuoberst steht.
    jetzt = int(time.time()) // 86400 * 86400
    nr = [0]

    def wunsch(konto, titel, jahr, art, tmdb, staffel=0, folge=0, stand="open"):
        nr[0] += 1
        sql.write("INSERT INTO wish (id, account_id, title, year, tmdb_id, art, staffel, folge, state, "
                  "created_at, updated_at) VALUES ("
                  f"'w_sim{nr[0]:04d}', '{konto}', '{titel}', {jahr}, '{tmdb}', '{art}', "
                  f"{staffel or 'NULL'}, {folge or 'NULL'}, '{stand}', {jetzt - nr[0] * 60}, {jetzt - nr[0] * 60});\n")

    # Die eigenen: ein Film, einer in Arbeit, eine Serie mit mehreren Folgen.
    wunsch(ich, "Der lange Weg nach Hause durch den Schnee", 2024, "movie", "900001")
    wunsch(ich, "Nordlicht", 2023, "movie", "900002", stand="working")
    for f in (1, 2, 3, 7):
        wunsch(ich, "Hafenwache", 2022, "series", "900003", 1, f)
    # Die der anderen: eine Serie mit 21 Folgen, dann viele Titel.
    for f in range(4, 25):
        wunsch(nina, "Küstenlinie", 2021, "series", "910000", 1, f)
    for f in (1, 2):
        wunsch(nina, "Küstenlinie", 2021, "series", "910000", 2, f)
    for i in range(1, 107):
        serie = i % 3 != 0
        stand = "open" if i % 11 else ("working" if i % 2 else "declined")
        if serie:
            for f in range(1, 5):
                wunsch(nina, f"Beispielserie {i}", 2000 + i % 25, "series", str(910000 + i), 1 + i % 3, f, stand)
        else:
            wunsch(nina, f"Beispielfilm {i}", 1990 + i % 35, "movie", str(910000 + i), stand=stand)
    print(nr[0], "Wünsche")


def main():
    global TOKEN
    hallo = warte_auf_server()
    print("hello:", json.dumps(hallo)[:300])

    antw = rufe("POST", "/setup", {
        "name": NAME, "password": PASSWORT, "sprache": "de-CH",
        "deviceName": "Simulator-Einrichtung", "deviceKind": "browser",
    }, erwarte_fehler=True)
    if "_status" in antw:
        # Schon eingerichtet (zweiter Lauf mit demselben Datenordner).
        profile = rufe("GET", "/profiles")
        karte = next(p for p in (profile if isinstance(profile, list) else profile.get("profiles", []))
                     if p.get("name") == NAME)
        antw = rufe("POST", "/unlock", {"profileId": karte["id"], "secret": PASSWORT,
                                        "deviceName": "Simulator-Einrichtung", "deviceKind": "browser"})
    TOKEN = antw["token"]
    print("angemeldet als", NAME)

    vorhanden = {b.get("name") for b in (rufe("GET", "/admin/libraries") or [])}
    libs = []
    for name, art, ordner in (("Filme", "movie", "Filme"), ("Serien", "series", "Serien")):
        if name in vorhanden:
            continue
        lib = rufe("POST", "/admin/libraries", {
            "name": name, "kind": art, "path": os.path.join(MEDIEN, ordner), "language": "de-CH"})
        libs.append(lib)
        print("Bibliothek", name, lib.get("id"))
    for lib in rufe("GET", "/admin/libraries") or []:
        rufe("POST", f"/admin/libraries/{lib['id']}/scan", {}, erwarte_fehler=True)

    # Warten, bis alle Titel da sind: 8 Filme (Avatar zählt einmal) und 2 Serien.
    filme = serien = []
    for _ in range(180):
        filme = rufe("GET", "/items?kind=movie&limit=200") or []
        serien = rufe("GET", "/items?kind=series&limit=200") or []
        if len(filme) >= 9 and len(serien) >= 2:
            break
        time.sleep(2)
    print(f"{len(filme)} Filme, {len(serien)} Serien")
    for f in filme:
        print("  Film:", f.get("title"), f.get("year"), f.get("id"))
    if len(filme) < 9 or len(serien) < 2:
        print("WARNUNG: nicht alle Titel erkannt", file=sys.stderr)
    # Noch etwas Ruhe für Spuren, Bilder und Filmreihen.
    time.sleep(10)

    def kinder(id_: str) -> list:
        k = rufe("GET", f"/items/{id_}/children") or []
        if isinstance(k, dict):
            k = k.get("items") or k.get("children") or []
        return [x for x in k if isinstance(x, dict)]

    nach_titel = {f.get("title"): f for f in filme}
    # Weiterschauen: Interstellar zur Hälfte, Dark S01E02 angefangen.
    if "Interstellar" in nach_titel:
        rufe("POST", f"/items/{nach_titel['Interstellar']['id']}/progress",
             {"positionMs": 70_000, "durationMs": 150_000})
    for s in serien:
        if s.get("title") == "Breaking Bad":
            # Eine Folge aus Staffel 2 angefangen: von der Startseite aus
            # soll die Serie mit Staffel 2 aufgehen, nicht mit Staffel 1.
            for st in kinder(s["id"]):
                if st.get("kind") != "season" or st.get("seasonNo") != 2:
                    continue
                for fo in kinder(st["id"]):
                    if fo.get("episodeNo") == 1:
                        rufe("POST", f"/items/{fo['id']}/progress", {"positionMs": 9_000, "durationMs": 30_000})
                        print("Fortschritt: Breaking Bad", fo.get("title"))
            continue
        if s.get("title") != "Dark":
            continue
        staffeln = rufe("GET", f"/items/{s['id']}/children") or []
        if isinstance(staffeln, dict):
            staffeln = staffeln.get("items") or staffeln.get("children") or []
        for st in staffeln:
            folgen = rufe("GET", f"/items/{st['id']}/children") if st.get("kind") == "season" else [st]
            if isinstance(folgen, dict):
                folgen = folgen.get("items") or folgen.get("children") or []
            for fo in folgen or []:
                if fo.get("episodeNo") == 1:
                    rufe("POST", f"/items/{fo['id']}/finished", {}, erwarte_fehler=True)
                if fo.get("episodeNo") == 2:
                    rufe("POST", f"/items/{fo['id']}/progress", {"positionMs": 12_000, "durationMs": 30_000})
                    print("Fortschritt: Dark", fo.get("title"))

    # Merkliste, Favoriten und ein gesehener Film, damit „Ich" etwas zu zeigen hat.
    for weg, titelliste in (("watchlist", ("Matrix", "Der Pate", "Das Leben der Anderen")),
                            ("favorites", ("Inception", "Zurück in die Zukunft"))):
        for titel in titelliste:
            if titel in nach_titel:
                rufe("PUT", f"/{weg}/{nach_titel[titel]['id']}", {}, erwarte_fehler=True)
    if "Batman Begins" in nach_titel:
        rufe("POST", f"/items/{nach_titel['Batman Begins']['id']}/finished", {}, erwarte_fehler=True)

    # Rotten Tomatoes: frisch, faul — als SQL für danach.
    tomaten = {"Der Pate": 97, "The Dark Knight": 94, "Inception": 87,
               "Batman Begins": 85, "Matrix": 83, "Catwoman": 9, "Avatar – Aufbruch nach Pandora": 81}
    with open(os.environ.get("TOMATEN_SQL", "tomaten.sql"), "w", encoding="utf-8") as sql:
        for titel, prozent in tomaten.items():
            if titel in nach_titel:
                sql.write(f"UPDATE item SET rt_wertung = {prozent} WHERE id = '{nach_titel[titel]['id']}';\n")
        # Eine eigene Adresse von aussen (nur ein Beispielname): Die Apps
        # zeigen in der Serverliste dann „Zu Hause" und „Unterwegs".
        # Über die Datenbank, weil die Verwaltung dafür den Code noch einmal
        # verlangt; verbunden wird zu Hause, die Adresse nie benutzt.
        sql.write("INSERT INTO setting (key, value) VALUES ('aussen.adresse', 'https://kino.example.org') "
                  "ON CONFLICT (key) DO UPDATE SET value = excluded.value;\n")

        familie(sql)

    home = rufe("GET", "/home")
    print("Startseite:", json.dumps(home, ensure_ascii=False)[:1500])


if __name__ == "__main__":
    main()
