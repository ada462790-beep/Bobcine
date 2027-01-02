# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Jemand, der noch nie zu Hause war, tippt auf den Link aus einer Nachricht.

Aufgerufen von android_rundgang.py (RUNDGANG=einladung). Eine App ohne jeden
Server, ein echter Server mit selbst ausgestelltem Zertifikat unter einem
öffentlichen Namen (einladung_labor.py), und der Link geht wirklich durch das
System (`am start`). Jeder Schritt prüft etwas: „ok" heisst, die Bedingung
stimmte.
"""

from __future__ import annotations

import os
import re
import time

import android_rundgang as r
from android_rundgang import finde, foto, pruefe, sh, tastatur_zu, taste, teil, textfelder, tippen_bei, waehle, warte
from einladung_labor import GEHEIM, NAME, PORT, SIM, Labor

labor = Labor(f"{SIM}/bobcine-linux")
FRAGE = r"^(Mit diesem Server verbinden\?|Connect to this server\?)$"
ERSTER = r"^(Verbinden|Connect)$"
UNTERWEGS = r"^(Von unterwegs anmelden|Sign In Remotely)$"
START = r"^(Startseite|Home)$|Weiterschauen|Continue Watching"


def frisch():
    """Die App, wie gerade erst installiert."""
    sh(f"pm clear {r.PAKET}")
    time.sleep(1)


def oeffnen(sek: float = 5):
    sh(f"monkey -p {r.PAKET} -c android.intent.category.LAUNCHER 1")
    time.sleep(sek)


def link_tippen(link: str, sek: float = 5):
    """Wie ein Tipp in einer Nachricht — ohne zu sagen, welche App gemeint ist."""
    aus = sh(f"am start -a android.intent.action.VIEW -c android.intent.category.BROWSABLE -d '{link}'")
    print("   am start:", re.sub(r"\?.*", "?…", aus.strip().splitlines()[0]) if aus.strip() else "–", flush=True)
    time.sleep(sek)


def fuellen(nr: int, text: str):
    f = textfelder()
    if len(f) > nr:
        tippen_bei(*f[nr].mitte)
        time.sleep(1)
        r.eingeben(text)
        tastatur_zu()


def start(sek: float = 45) -> bool:
    return bool(warte(START, sek))


def film_spielt(name: str):
    """Die Zeit läuft — nach der MediaSession des Players."""
    def stand() -> tuple[int, int]:
        aus = sh("dumpsys media_session")
        m = re.search(r"state=(?:PlaybackState \{state=)?(?:[A-Z]+\()?(\d)\)?, position=(\d+)", aus)
        return (int(m.group(1)), int(m.group(2))) if m else (0, 0)
    r.reiter(r.FILME)
    if not r.suche_nach_unten(r"^Interstellar", 8) or not waehle(r"^Interstellar"):
        pruefe(name, False, "kein Weg zum Film")
        return
    time.sleep(3)
    if not waehle(r"^(Von vorn|From the Beginning|Start Over)$", warten=2):
        waehle(r"^(▶ ?)?(Ansehen|Weiter.*|Play|Watch|Resume.*|Continue.*)$")
    time.sleep(9)
    z, a = stand()
    time.sleep(4)
    z2, b = stand()
    pruefe(name, z2 == 3 and b > a > 0, f"Zustand {z} → {z2}, {a} → {b} ms")
    r.player_verlassen()
    r.drehen(False)


def neustart(name: str):
    sh(f"am force-stop {r.PAKET}")
    oeffnen()
    pruefe(name, start(), "nach dem Neustart noch angemeldet")


def neues_geraet():
    """„Neues Handy von unterwegs anmelden": der Link, den es seit v0.1.72 gibt."""
    a = labor.geraet()
    frisch()
    link_tippen(a["link"])
    pruefe("geraet-kalt-frage", bool(warte(FRAGE, 20)), "App noch nie geöffnet: Der Link fragt nach")
    waehle(r"^(Abbrechen|Cancel)$", warten=3)
    frisch()
    oeffnen()
    pruefe("geraet-erster-bildschirm", bool(warte(ERSTER, 30)), "eine App ohne Server")
    link_tippen(a["link"])
    pruefe("geraet-frage", bool(warte(FRAGE, 15)), "App offen: Der Link fragt nach")
    waehle(ERSTER)
    pruefe("geraet-anmelden", bool(warte(UNTERWEGS, 30)), "verbunden, der Server fragt nach Name und PIN")
    fuellen(0, r.NAME)
    fuellen(1, GEHEIM)
    waehle(r"^(Anmelden|Sign In)$")
    pruefe("geraet-startseite", start(), "angemeldet")
    film_spielt("geraet-film")
    neustart("geraet-neustart")


def zu_hause_anmelden(vorn: str, adresse: str) -> bool:
    frisch()
    oeffnen()
    warte(ERSTER, 30)
    fuellen(0, adresse)
    waehle(ERSTER)
    if not warte(rf"^{r.NAME}$", 30):
        pruefe(f"{vorn}-profilwahl", False, "keine Profilwahl")
        return False
    waehle(rf"^{r.NAME}$")
    time.sleep(2)
    fuellen(0, GEHEIM)
    waehle(r"^(Anmelden|Sign In|Entsperren|Unlock|Weiter|Continue|OK)$", warten=3)
    da = start()
    pruefe(f"{vorn}-zu-hause", da, f"zu Hause angemeldet ({adresse})")
    return da


def schon_zu_hause():
    """Schon bei diesem Server angemeldet, mit der Adresse zu Hause."""
    a = labor.geraet()
    if not zu_hause_anmelden("dort", f"10.0.2.2:{PORT}"):
        return
    link_tippen(a["link"])
    pruefe("dort-frage", bool(warte(FRAGE, 15)), "angemeldet: Der Link fragt nach")
    waehle(ERSTER)
    time.sleep(1)
    foto("dort-gleich-danach")
    pruefe("dort-danach", start(), "weiter angemeldet")


def rundgang():
    sh("settings put system accelerometer_rotation 0"); sh("settings put system user_rotation 0")
    labor.an()
    # Der Name muss auch im Emulator zur öffentlich aussehenden Adresse führen.
    print("   Name im Emulator:", sh(f"ping -c 1 -W 1 {NAME} | head -1").strip(), flush=True)
    teil("neues-geraet", neues_geraet)
    teil("schon-zu-hause", schon_zu_hause)
