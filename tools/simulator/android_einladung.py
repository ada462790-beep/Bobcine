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


# ------------------------------------------------------------ die Einladung

EINFUEGEN = r"^(Einladung einfügen|Paste Invitation)$"
FORMULAR = r"^(Du bist eingeladen|You.re Invited|You.ve Been Invited|You.re invited.*)$"


def verbinden_bestaetigen(name: str, mehr: str = "") -> bool:
    k = warte(FRAGE, 20)
    da = bool(k) and bool(finde(re.escape(NAME))) and (not mehr or bool(finde(mehr)))
    pruefe(name, da, "gefragt wird, bevor etwas verbunden ist" + (f" („{mehr}“)" if mehr else ""))
    return da and waehle(ERSTER)


def formular_ausfuellen(vorn: str, name: str, code: str) -> bool:
    """Name und PIN. Der Code steht schon da, und „Ohne" gibt es von unterwegs nicht."""
    warte(r"^PIN$", 30)
    f = textfelder()
    steht = len(f) >= 3 and code.replace("-", "") in f[0].text.replace("-", "")
    ohne = finde(r"^(Ohne|None|Without)$")
    pflicht = finde(r"braucht dein Profil eine PIN|needs a PIN")
    pruefe(f"{vorn}-formular", steht and not ohne and bool(pflicht),
           f"der Code steht schon da: {steht}, „Ohne“ angeboten: {bool(ohne)}, sagt die Pflicht vorher: {bool(pflicht)}")
    if len(f) < 3:
        return False
    waehle(r"^PIN$")
    fuellen(1, name)
    f = textfelder()
    tippen_bei(*f[2].mitte)
    time.sleep(1)
    r.eingeben("4711")
    foto(f"{vorn}-ausgefuellt")
    # „Fertig" auf der Tastatur, sonst der Knopf.
    taste("KEYCODE_ENTER", pause=3)
    if finde(FORMULAR):
        tastatur_zu()
        waehle(r"^(Profil anlegen|Create Profile)$", warten=3)
    return True


def einladung_link():
    """(a) Der Link, angetippt, in einer App ohne jeden Server — bis zum Film."""
    e = labor.einladung()
    frisch()
    link_tippen(e["linkApp"])
    if not verbinden_bestaetigen("link-frage"):
        return
    formular_ausfuellen("link", "Lina", e["code"])
    pruefe("link-startseite", start(), "neues Profil, gleich angemeldet")
    film_spielt("link-film")
    neustart("link-neustart")
    pruefe("link-profil", "Lina" in labor.anfragen(), "beim Server gibt es das Profil")


def einladung_nachricht():
    """(b) Die ganze Nachricht: kopieren, „Einladung einfügen", fertig."""
    e = labor.einladung()
    frisch()
    oeffnen()
    pruefe("nachricht-erster-bildschirm", bool(warte(EINFUEGEN, 30)), "der Knopf steht gleich auf dem ersten Bildschirm")
    waehle(EINFUEGEN)
    time.sleep(2)
    f = textfelder()
    pruefe("nachricht-leere-ablage", bool(f), "nichts kopiert: ein Feld zum Einsetzen")
    if not f:
        return
    # Die Zwischenablage füllt ein Mensch in einer anderen App. Hier: die
    # Nachricht Zeile für Zeile in das Feld tippen, alles markieren, kopieren.
    feld = f[-1]
    tippen_bei(*feld.mitte)
    time.sleep(1)
    for zeile in e["nachricht"].split("\n"):
        ascii_zeile = zeile.replace("„", "").replace("“", "").replace("ü", "ue").replace("ä", "ae").replace("ö", "oe").replace("’", "")
        for i in range(0, len(ascii_zeile), 60):
            # Nicht r.eingeben: Das setzt vor „&" und Klammern einen Schrägstrich,
            # der hier stehen bliebe.
            sh("input text '" + ascii_zeile[i:i + 60].replace(" ", "%s") + "'")
            time.sleep(0.4)
        taste("KEYCODE_ENTER", pause=0.2)
    foto("nachricht-eingesetzt")
    sh("input keycombination 113 29"); time.sleep(0.5)   # Strg+A
    sh("input keycombination 113 31"); time.sleep(1)     # Strg+C
    tastatur_zu()
    waehle(r"^(Abbrechen|Cancel)$")
    time.sleep(1)
    waehle(EINFUEGEN)
    time.sleep(2)
    if not verbinden_bestaetigen("nachricht-frage"):
        return
    formular_ausfuellen("nachricht", "Milo", e["code"])
    pruefe("nachricht-startseite", start(), "aus der Nachricht hinein")
    neustart("nachricht-neustart")


def anderer_server():
    """Schon bei einem anderen Server angemeldet: Die Anmeldung dort bleibt."""
    if not zu_hause_anmelden("anderer", "10.0.2.2:8097"):
        return
    e = labor.einladung()
    link_tippen(e["linkApp"])
    if not verbinden_bestaetigen("anderer-frage", r"Deine Anmeldung bei|You stay signed in"):
        return
    formular_ausfuellen("anderer", "Nora", e["code"])
    pruefe("anderer-startseite", start(), "beim neuen Server angemeldet")
    r.reiter(r.ICH)
    time.sleep(2)
    r.suche_nach_unten(r"^Server$", 8)
    waehle(r"^Server$")
    time.sleep(3)
    k = [x.beschriftung for x in r.aufbau()]
    pruefe("anderer-beide", any("8397" in t or NAME in t for t in k) and any("8097" in t for t in k), "beide Server in der Liste")


def gleicher_server():
    """Schon bei genau diesem Server angemeldet."""
    if not zu_hause_anmelden("gleicher", f"10.0.2.2:{PORT}"):
        return
    link_tippen(labor.geraet()["link"])
    verbinden_bestaetigen("gleicher-frage")
    pruefe("gleicher-gesagt", bool(warte(r"^(Dieses Gerät ist schon angemeldet|This Device Is Already Signed In)$", 20)), "es steht da, was los ist")
    waehle(r"^(Verstanden|Got It)$")
    e = labor.einladung()
    link_tippen(e["linkApp"])
    verbinden_bestaetigen("gleicher-einladung")
    pruefe("gleicher-einladung-frage", bool(warte(r"^(Abmelden und einlösen|Sign Out and Redeem|Sign out.*)$", 20)), "ein neues Profil gibt es nur nach dem Abmelden")
    waehle(r"^(Abmelden und einlösen|Sign Out and Redeem|Sign out.*)$")
    time.sleep(4)
    f = textfelder()
    pruefe("gleicher-formular", bool(f) and e["code"] in f[0].text, "danach das Formular mit dem Code")


def fehlerfaelle():
    """Was schiefgehen kann, steht verständlich da — und es geht nichts hinaus."""
    frisch()
    e = labor.verbraucht()
    link_tippen(e["linkApp"])
    verbinden_bestaetigen("benutzt-frage")
    formular_ausfuellen("benutzt", "Otto", e["code"])
    pruefe("benutzt", bool(warte(r"schon benutzt|already been used", 20)), "die Einladung ist schon benutzt")
    frisch()
    e = labor.einladung()
    falsch = re.sub(r"zertifikat=[0-9a-f]{64}", "zertifikat=" + "ab" * 32, e["linkApp"])
    link_tippen(falsch)
    verbinden_bestaetigen("zertifikat-frage")
    pruefe("zertifikat", bool(warte(r"weist sich anders aus|identifies itself differently", 20)) and not finde(UNTERWEGS), "falsches Zertifikat: nichts verbunden")
    frisch()
    labor.aus()
    link_tippen(e["linkApp"])
    verbinden_bestaetigen("weg-frage")
    pruefe("weg", bool(warte(r"antwortet gerade nicht|responding right now", 25)), "der Server ist aus")
    labor.an()
    # Kaputtes und Fremdes tut nichts.
    for u in ("bobcine://verbinden?adresse=http%3A%2F%2Fboese.example&kennung=" + "a" * 24, "bobcine://verbinden", e["linkApp"][:-9],
              "bobcine://verbinden?adresse=https%3A%2F%2Fa%40boese.example&kennung=" + "a" * 24 + "&einladung=" + "A" * 3000):
        link_tippen(u, 1.5)
    pruefe("unsinn", not finde(FRAGE) and r.im_vordergrund(), "kaputte Links fragen nicht einmal")


def alte_app():
    """Der neue Link in einer App, die „einladung" darin noch nicht kennt:
    Sie verbindet wenigstens."""
    e = labor.einladung()
    frisch()
    link_tippen(e["linkApp"])
    pruefe("alt-frage", bool(warte(FRAGE, 20)), "fragt nach")
    waehle(ERSTER)
    pruefe("alt-verbunden", bool(warte(UNTERWEGS + "|" + FORMULAR, 30)), "verbunden")


def rundgang():
    sh("settings put system accelerometer_rotation 0"); sh("settings put system user_rotation 0")
    labor.an()
    # Der Name muss auch im Emulator zur öffentlich aussehenden Adresse führen.
    print("   Name im Emulator:", sh(f"ping -c 1 -W 1 {NAME} | head -1").strip(), flush=True)
    for name, f in (("neues-geraet", neues_geraet), ("link", einladung_link), ("nachricht", einladung_nachricht), ("anderer", anderer_server),
                    ("gleicher", gleicher_server), ("fehler", fehlerfaelle)):
        teil(name, f)
    if "alte-app" in os.environ.get("TEILE", ""):
        teil("alte-app", alte_app)
