#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Ein Rundgang durch die Android-Apps im Emulator — mit Bildschirmfotos.

    python3 tools/simulator/android_rundgang.py handy  fotos/android-handy
    python3 tools/simulator/android_rundgang.py tablet fotos/android-tablet
    python3 tools/simulator/android_rundgang.py tv     fotos/android-tv

Läuft im Simulator-Ablauf (.github/workflows/simulator.yml) neben einem
gestarteten Emulator und einem Bobcine-Server auf dem Rechner (für den
Emulator unter 10.0.2.2 erreichbar). Kein Testcode in der App: Das Skript
bedient sie wie ein Mensch — über `adb shell input` — und findet, worauf
es tippen soll, im Bildschirmaufbau von `uiautomator dump`. Am Fernseher
geht es wie mit der Fernbedienung: Pfeiltasten, bis der Fokus auf dem
Ziel liegt, dann OK.

Ein Schritt, der sein Ziel nicht findet, bricht den Rundgang nicht ab: es
gibt trotzdem ein Foto, und im Bericht steht, was fehlte. Neben jedem Foto
liegt eine .txt-Datei mit den Texten, die auf dem Bildschirm standen — so
lässt sich ein Schritt verbessern, ohne das Bild zu öffnen.

Umgebung: SERVER (10.0.2.2:8097), BOBCINE_TEST_NAME, BOBCINE_TEST_PASSWORT
(die alten BOBINE_TEST_* und LUMEN_TEST_* gelten weiter),
ANDROID_SERIAL (optional, wie bei adb), RUNDGANG (voll oder faelle: die
Sonderfälle in android_faelle.py — Netz weg, App abgeschossen, Kinderprofil …).

Die Debug-Fassung meldet, was den Hauptfaden aufhält oder offen liegen
bleibt (StrictMode); „strictmode.txt" fasst das je Stelle zusammen.
"""

from __future__ import annotations

import json
import os
import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET
from dataclasses import dataclass

ART = sys.argv[1] if len(sys.argv) > 1 else "handy"
AUS = sys.argv[2] if len(sys.argv) > 2 else f"fotos/android-{ART}"
TV = ART == "tv"
RUNDGANG = os.environ.get("RUNDGANG", "voll")
API = 34  # steht fest, sobald der Emulator da ist
# Dieselbe App wie am Telefon, auf einem Bildschirm von 800 × 1280 dp: jede
# Seite hochkant und quer.
TABLET = ART == "tablet"
PAKET = "org.bobcine.tv" if TV else "org.bobcine.app"
SERVER = os.environ.get("SERVER", "10.0.2.2:8097")
NAME = (os.environ.get("BOBCINE_TEST_NAME") or os.environ.get("BOBINE_TEST_NAME")
        or os.environ.get("LUMEN_TEST_NAME", "Admin"))
PASSWORT = (os.environ.get("BOBCINE_TEST_PASSWORT") or os.environ.get("BOBINE_TEST_PASSWORT")
            or os.environ.get("LUMEN_TEST_PASSWORT", "bobcine-test-2026"))

os.makedirs(AUS, exist_ok=True)
BERICHT: list[dict] = []
NR = [0]


# ---------------------------------------------------------------- adb

def adb(*args: str, timeout: int = 60, binaer: bool = False):
    try:
        r = subprocess.run(["adb", *args], capture_output=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        return b"" if binaer else ""
    return r.stdout if binaer else r.stdout.decode("utf-8", "replace")


def sh(befehl: str, timeout: int = 60) -> str:
    return adb("shell", befehl, timeout=timeout)


def taste(*codes: str, pause: float = 0.6):
    for c in codes:
        sh(f"input keyevent {c}")
        time.sleep(pause)


def tippen_bei(x: int, y: int):
    sh(f"input tap {x} {y}")


def eingeben(text: str):
    # `input text` kennt keine Leerzeichen; %s ist das Leerzeichen.
    sicher = text.replace("\\", "\\\\").replace(" ", "%s").replace("'", "\\'") \
                 .replace("&", "\\&").replace("(", "\\(").replace(")", "\\)")
    sh(f"input text '{sicher}'")
    time.sleep(0.8)


def tastatur_offen() -> bool:
    aus = sh("dumpsys input_method")
    return "mInputShown=true" in aus or "mIsInputViewShown=true" in aus


def tastatur_zu():
    """Die Bildschirmtastatur schliessen, falls sie offen ist — sie liegt
    sonst über den Knöpfen, und ein Tippen träfe eine Taste."""
    if tastatur_offen():
        # Nach dem Absenden meldet das System die Tastatur noch einen Moment
        # als offen. „Zurück" ginge dann aus der Seite hinaus — die
        # Escape-Taste schliesst nur die Tastatur.
        # Nur: Auf Android 16 schliesst Escape auch ein Fenster, und bis
        # Android 9 heisst es „Zurück" — dort warten, bis die Meldung stimmt.
        if not TV and (API <= 28 or API >= 36):
            time.sleep(1.5)
            if not tastatur_offen():
                return
            sh("input keyevent KEYCODE_BACK")
        else:
            sh("input keyevent KEYCODE_BACK" if TV else "input keyevent KEYCODE_ESCAPE")
        time.sleep(1)


def bildschirm() -> tuple[int, int]:
    m = re.search(r"(\d+)x(\d+)", sh("wm size"))
    return (int(m.group(1)), int(m.group(2))) if m else (1080, 1920)


# Breite und Höhe so, wie der Bildschirm gerade steht — [drehen] tauscht sie.
BREITE, HOEHE = 0, 0


def wischen(richtung: str = "hoch"):
    """Am Telefon: den Inhalt nach oben schieben (= weiter nach unten sehen)."""
    x = BREITE // 2
    if richtung == "hoch":
        sh(f"input swipe {x} {int(HOEHE * 0.75)} {x} {int(HOEHE * 0.30)} 350")
    else:
        sh(f"input swipe {x} {int(HOEHE * 0.30)} {x} {int(HOEHE * 0.75)} 350")
    time.sleep(1.2)


# ---------------------------------------------------------------- Bildschirmaufbau

@dataclass
class Knoten:
    text: str
    desc: str
    klasse: str
    paket: str
    x1: int
    y1: int
    x2: int
    y2: int
    fokus: bool
    klickbar: bool
    gewaehlt: bool

    @property
    def mitte(self) -> tuple[int, int]:
        return (self.x1 + self.x2) // 2, (self.y1 + self.y2) // 2

    @property
    def flaeche(self) -> int:
        return max(0, self.x2 - self.x1) * max(0, self.y2 - self.y1)

    def enthaelt(self, x: int, y: int) -> bool:
        return self.x1 <= x <= self.x2 and self.y1 <= y <= self.y2

    @property
    def beschriftung(self) -> str:
        return self.text or self.desc


LETZTER_AUFBAU: list[Knoten] = []


def aufbau(versuche: int = 3) -> list[Knoten]:
    global LETZTER_AUFBAU
    for _ in range(versuche):
        aus = sh("uiautomator dump /sdcard/bobcine-ui.xml", timeout=25)
        if "dumped" in aus:
            roh = adb("exec-out", "cat", "/sdcard/bobcine-ui.xml", binaer=True)
            try:
                wurzel = ET.fromstring(roh)
            except ET.ParseError:
                time.sleep(1)
                continue
            knoten = []
            for n in wurzel.iter("node"):
                m = re.match(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", n.get("bounds", ""))
                if not m:
                    continue
                knoten.append(Knoten(
                    text=n.get("text", "") or "", desc=n.get("content-desc", "") or "",
                    klasse=n.get("class", ""), paket=n.get("package", ""),
                    x1=int(m.group(1)), y1=int(m.group(2)), x2=int(m.group(3)), y2=int(m.group(4)),
                    fokus=n.get("focused") == "true", klickbar=n.get("clickable") == "true",
                    gewaehlt=n.get("selected") == "true" or n.get("checked") == "true"))
            LETZTER_AUFBAU = knoten
            return knoten
        time.sleep(1.5)
    LETZTER_AUFBAU = []
    return []


def finde(muster: str, knoten: list[Knoten] | None = None, bereich: str = "",
          nur_sichtbar: bool = True) -> Knoten | None:
    """Der beste Treffer für ein Muster (regulärer Ausdruck, ohne Gross/klein)."""
    knoten = aufbau() if knoten is None else knoten
    rx = re.compile(muster, re.I)
    # Nur in der eigenen App suchen — sonst träfe „Home" den Launcher.
    knoten = [k for k in knoten if k.paket in (PAKET, "")]
    treffer = [k for k in knoten if (k.text and rx.search(k.text)) or (k.desc and rx.search(k.desc))]
    if nur_sichtbar:
        # Der Player dreht das Telefon von selbst quer, ohne drehen(): Dann gilt
        # die Grösse aus dem Aufbau, sonst fiele alles rechts der Mitte weg.
        breit = max([BREITE] + [k.x2 for k in knoten])
        hoch = max([HOEHE] + [k.y2 for k in knoten])
        treffer = [k for k in treffer if k.flaeche > 0 and k.y1 < hoch and k.x1 < breit and k.y2 > 0]
    if bereich == "unten":
        treffer = [k for k in treffer if k.mitte[1] > HOEHE * 0.80] or treffer
        treffer.sort(key=lambda k: -k.mitte[1])
    elif bereich == "oben":
        treffer = [k for k in treffer if k.mitte[1] < HOEHE * 0.25] or treffer
        treffer.sort(key=lambda k: k.mitte[1])
    elif bereich == "links":
        treffer = [k for k in treffer if k.mitte[0] < BREITE * 0.25] or treffer
        treffer.sort(key=lambda k: k.mitte[0])
    else:
        # Genaue Treffer vor Teiltreffern, kleine (das Wort selbst) vor
        # grossen (die ganze Zeile, in der es vorkommt).
        treffer.sort(key=lambda k: (0 if rx.fullmatch(k.beschriftung.strip()) else 1, k.flaeche))
    return treffer[0] if treffer else None


def dialoge_weg(knoten: list[Knoten] | None = None):
    """Systemdialoge des Emulators („Pixel Launcher isn't responding")
    wegklicken — sie gehören nicht zu Bobcine und verdecken alles."""
    knoten = aufbau() if knoten is None else knoten
    if any(re.search(r"isn.t responding|reagiert nicht", k.beschriftung) for k in knoten):
        for k in knoten:
            if re.fullmatch(r"Wait|Warten", k.beschriftung.strip()):
                print("   Systemdialog weggeklickt", flush=True)
                tippen_bei(*k.mitte)
                time.sleep(1.5)
                return True
    return False


def warte(muster: str, sek: float = 20, bereich: str = "") -> Knoten | None:
    ende = time.time() + sek
    while time.time() < ende:
        dialoge_weg(LETZTER_AUFBAU)
        k = finde(muster, bereich=bereich)
        if k:
            return k
        time.sleep(1.5)
    return None


def textfelder(knoten: list[Knoten] | None = None) -> list[Knoten]:
    knoten = aufbau() if knoten is None else knoten
    return [k for k in knoten if k.klasse.endswith("EditText") and k.flaeche > 0]


# ---------------------------------------------------------------- Fernbedienung

RICHTUNG = {"hoch": "KEYCODE_DPAD_UP", "runter": "KEYCODE_DPAD_DOWN",
            "links": "KEYCODE_DPAD_LEFT", "rechts": "KEYCODE_DPAD_RIGHT"}


def fokussiert(knoten: list[Knoten]) -> Knoten | None:
    f = [k for k in knoten if k.fokus and k.flaeche > 0]
    # Das innerste fokussierte Element.
    return min(f, key=lambda k: k.flaeche) if f else None


def fokussiere(muster: str, max_schritte: int = 30, bereich: str = "") -> bool:
    """Mit den Pfeiltasten zum Ziel, wie mit der Fernbedienung."""
    letzte = None
    gleich = 0
    tabs = 0
    for _ in range(max_schritte):
        knoten = aufbau()
        ziel = finde(muster, knoten, bereich=bereich)
        if not ziel:
            return False
        f = fokussiert(knoten)
        if f is None:
            taste("KEYCODE_DPAD_DOWN", pause=0.5)
            continue
        zx, zy = ziel.mitte
        if f.enthaelt(zx, zy) or ziel.enthaelt(*f.mitte):
            return True
        fx, fy = f.mitte
        dx, dy = zx - fx, zy - fy
        # Erst in die Zeile, dann in der Zeile zum Ziel.
        if abs(dy) > max(40, (f.y2 - f.y1) // 2):
            r = "runter" if dy > 0 else "hoch"
        else:
            r = "rechts" if dx > 0 else "links"
        if f.klasse.endswith("EditText"):
            # Aus einem Textfeld heraus: Die Pfeiltasten von adb gelten dort
            # als Cursortasten (anders als die einer Fernbedienung).
            tabs += 1
            if tabs > 3:
                return False
            taste("KEYCODE_TAB", pause=0.7)
            continue
        stand = (f.x1, f.y1, f.x2, f.y2)
        if stand == letzte:
            gleich += 1
            if gleich >= 3:
                # Der Fokus bewegt sich nicht mehr: eine Querrichtung probieren.
                r = {"runter": "rechts", "hoch": "links", "rechts": "runter", "links": "hoch"}[r]
                gleich = 0
        else:
            gleich = 0
        letzte = stand
        taste(RICHTUNG[r], pause=0.5)
    return False


# ---------------------------------------------------------------- Schritte

def ansichten() -> list[tuple[str, bool, int, int, int, int]]:
    """Die Ansichten der App mit ihrer Lage — aus dem Dienst der Activity, nicht
    von uiautomator: Der wartet auf Ruhe, und die gibt es im Player nie."""
    aus, stapel = [], []
    for z in sh(f"dumpsys activity {PAKET}", timeout=30).splitlines():
        m = re.match(r"^(\s+)([\w.$]+)\{\w+ (\S{9}) \S+ (-?\d+),(-?\d+)-(-?\d+),(-?\d+)(.*)\}", z)
        if not m:
            continue
        tiefe = len(m.group(1))
        while stapel and stapel[-1][0] >= tiefe:
            stapel.pop()
        ox, oy, sichtbar = (stapel[-1][1:] if stapel else (0, 0, True))
        x1, y1, x2, y2 = (int(m.group(i)) for i in range(4, 8))
        da = sichtbar and m.group(3)[0] == "V"
        aus.append((m.group(2).split(".")[-1] + m.group(8), da, ox + x1, oy + y1, ox + x2, oy + y2))
        stapel.append((tiefe, ox + x1, oy + y1, da))
    return aus


def steuerung_da() -> bool:
    return any("exo_progress" in n and da and x2 > x1 for n, da, x1, _, x2, _ in ansichten())


LEER = [0]


def schirm() -> bytes:
    """Das Bild des Emulators. Antwortet er nicht mehr (auf Android 16 einmal
    ganz stehen geblieben), endet der Lauf — sonst stünde „ok" an leeren Bildern."""
    png = adb("exec-out", "screencap", "-p", binaer=True, timeout=30)
    LEER[0] = LEER[0] + 1 if len(png) < 1000 else 0
    if LEER[0] >= 3:
        raise RuntimeError("Der Emulator antwortet nicht mehr — kein Befund über die App")
    return png


def foto(name: str, notiz: str = "", ok: bool = True, fremd: bool = False, sofort: bool = False):
    """[fremd]: Vorne steht mit Absicht etwas vom System (Teilen-Blatt).
    [sofort]: ohne die Pause davor — für etwas, das von selbst wieder
    verschwindet (die Steuerung des Players nach 3,5 Sekunden)."""
    NR[0] += 1
    datei = f"{NR[0]:02d}-{name}"
    if not sofort:
        time.sleep(0.8)
    png = schirm()
    with open(os.path.join(AUS, datei + ".png"), "wb") as f:
        f.write(png)
    if len(png) < 1000:
        ok, notiz = False, (notiz + " " if notiz else "") + "kein Bild vom Emulator"
    knoten = aufbau()
    vorne = {k.paket for k in knoten if k.paket}
    if not fremd and knoten and PAKET not in vorne and not im_vordergrund():
        ok = False
        notiz = (notiz + " " if notiz else "") + f"App nicht im Vordergrund ({', '.join(sorted(vorne))})"
    stumm = ohne_namen(knoten)
    with open(os.path.join(AUS, datei + ".txt"), "w", encoding="utf-8") as f:
        for k in knoten:
            if k.beschriftung:
                zeichen = ("*" if k.fokus else " ") + ("+" if k.gewaehlt else " ") + ("@" if k.klickbar else " ")
                f.write(f"{zeichen} [{k.x1},{k.y1},{k.x2},{k.y2}] {k.beschriftung!r}\n")
        # Für Bildschirmleser: was sich antippen lässt, aber keinen Namen hat.
        for k in stumm:
            f.write(f"!! [{k.x1},{k.y1},{k.x2},{k.y2}] antippbar ohne Namen ({k.klasse.split('.')[-1]})\n")
    BERICHT.append({"foto": datei + ".png", "schritt": name, "ok": ok, "notiz": notiz, "ohneNamen": len(stumm)})
    print(f"{time.strftime('%H:%M:%S')} [{'ok' if ok else '--'}] {datei} {notiz}", flush=True)


def foto_blind(name: str):
    """Nur das Bild, ohne den Bildschirmaufbau — der Bericht sagt das dazu."""
    NR[0] += 1
    datei = f"{NR[0]:02d}-{name}"
    png = schirm()
    with open(os.path.join(AUS, datei + ".png"), "wb") as f:
        f.write(png)
    BERICHT.append({"foto": datei + ".png", "schritt": name, "ok": True, "notiz": "nur Bild, nicht geprüft"})
    print(f"{time.strftime('%H:%M:%S')} [??] {datei}", flush=True)


def ohne_namen(knoten: list[Knoten]) -> list[Knoten]:
    """Was sich antippen lässt, einem Bildschirmleser aber nichts sagt: weder
    ein eigener Text noch einer darin. (Nur die eigene App.)"""
    aus = []
    for k in knoten:
        if not k.klickbar or k.paket != PAKET or k.flaeche <= 0 or k.beschriftung:
            continue
        if any(x is not k and x.beschriftung and k.enthaelt(*x.mitte) for x in knoten):
            continue
        aus.append(k)
    return aus


def im_vordergrund() -> bool:
    aus = sh("dumpsys window | grep -E 'mCurrentFocus|mFocusedApp'")
    return PAKET in aus


def app_starten():
    sh(f"monkey -p {PAKET} -c android.intent.category.{'LEANBACK_LAUNCHER' if TV else 'LAUNCHER'} 1")
    time.sleep(5)


def sicherstellen():
    """Hat ein „Zurück" zu viel die App verlassen: wieder hinein."""
    if not im_vordergrund():
        print("   App war nicht mehr vorne — neu geöffnet", flush=True)
        app_starten()


def waehle(muster: str, bereich: str = "", warten: float = 8) -> bool:
    """Ein Element öffnen: tippen am Telefon, Fokus und OK am Fernseher."""
    sicherstellen()
    k = warte(muster, warten, bereich=bereich)
    if not k and not bereich:
        # Vielleicht weiter unten oder oben: scrollen und noch einmal suchen.
        # Am Fernseher braucht es mehr Drücke: erst durch die Wahlpillen
        # über einem Raster, dann Reihe um Reihe.
        schritte = ["hoch"] * 8 + ["runter"] * 12 if TV else ["hoch"] * 3 + ["runter"] * 6
        for richtung in schritte:
            if TV:
                taste("KEYCODE_DPAD_DOWN" if richtung == "hoch" else "KEYCODE_DPAD_UP")
            else:
                wischen(richtung)
            k = finde(muster)
            if k:
                break
    if not k:
        print(f"   nicht gefunden: {muster}", flush=True)
        return False
    if TV:
        if fokussiere(muster, bereich=bereich):
            taste("KEYCODE_DPAD_CENTER", pause=1.5)
            return True
        print(f"   Fokus kam nicht an: {muster} — tippe stattdessen", flush=True)
        k = finde(muster, bereich=bereich) or k
    tippen_bei(*k.mitte)
    time.sleep(1.5)
    return True


def schritt(name: str, muster: str, bereich: str = "", warten_danach: float = 3,
            notiz: str = "") -> bool:
    ok = waehle(muster, bereich=bereich)
    time.sleep(warten_danach)
    foto(name, notiz or ("" if ok else f"nicht gefunden: {muster}"), ok)
    return ok


def seite(name: str, ueberschrift: str, notiz: str = "", warten: float = 12) -> bool:
    """Steht die Überschrift der Zielseite wirklich da? Erst dann zählt das
    Foto. Ein Tipp, der danebenging, zeigte sonst die alte Seite unter dem
    Namen der neuen — und niemand merkte es."""
    k = warte(ueberschrift, warten)
    foto(name, notiz if k else f"falsche Seite: „{ueberschrift}“ fehlt. {notiz}", bool(k))
    return bool(k)


def oeffne(name: str, ziel: str, ueberschrift: str, bereich: str = "") -> bool:
    """Antippen und prüfen, dass die richtige Seite aufging."""
    if not waehle(ziel, bereich=bereich):
        foto(name, f"nicht gefunden: {ziel}", False)
        return False
    return seite(name, ueberschrift)


def reiter(muster: str):
    """Ein Reiter unten (quer flach, aber auch unten)."""
    ok = waehle(muster, bereich="unten")
    time.sleep(1.5)
    return ok


def drehen(quer: bool):
    """Hochkant oder quer — BREITE und HOEHE gelten danach für diese Lage."""
    global BREITE, HOEHE
    # `monkey` (app_starten) schaltet das Drehen von selbst wieder ein.
    sh("settings put system accelerometer_rotation 0")
    sh(f"settings put system user_rotation {1 if quer else 0}")
    kurz, lang = min(BREITE, HOEHE), max(BREITE, HOEHE)
    BREITE, HOEHE = (lang, kurz) if quer else (kurz, lang)
    time.sleep(3)


def quer_foto(name: str, notiz: str = "", ok: bool = True):
    """Dieselbe Seite noch einmal im Querformat."""
    drehen(True)
    foto(name, notiz, ok)
    drehen(False)


def pruefe(name: str, ok: bool, notiz: str = ""):
    foto(name, ("" if ok else "NICHT ERFÜLLT: ") + notiz, ok)


def zurueck(n: int = 1):
    taste(*(["KEYCODE_BACK"] * n), pause=1.2)


def suche_nach_unten(muster: str, max_wischer: int = 5) -> bool:
    """Am Telefon nach unten scrollen, bis das Ziel zu sehen ist."""
    for _ in range(max_wischer):
        if finde(muster):
            return True
        if TV:
            taste("KEYCODE_DPAD_DOWN")
        else:
            wischen("hoch")
    return bool(finde(muster))


# ---------------------------------------------------------------- Anmeldung

def anmelden():
    # Vor der Anmeldung spricht die App die Sprache des Geräts — im Emulator
    # oft Englisch; am Fernseher steht nur der Platzhalter im Feld.
    adresse_muster = r"^(Adresse|Address)$|bobcine\.local|bobine\.local|lumen\.local|192\.168\.1\.20|^(Verbinden|Connect)$"
    k = warte(adresse_muster + r"|Server hinzufügen|Add server|Mit Code|Profil hier|" + re.escape(NAME), 40)
    foto("erster-start", "" if k else "kein Anmeldebildschirm erkannt", bool(k))
    if finde(r"^Server hinzufügen$|^Add server$"):
        waehle(r"^Server hinzufügen$|^Add server$")
        time.sleep(2)
    felder = textfelder()
    if felder:
        f = felder[0]
        if TV:
            fokussiere_feld(f)
        else:
            tippen_bei(*f.mitte)
        time.sleep(0.8)
        eingeben(SERVER)
        # Geht die Tastatur gerade erst auf, verliert Android die Zeichen —
        # ein ganzer Lauf (254, handy 1) blieb so vor der Anmeldung stehen.
        for _ in range(3):
            felder = textfelder()
            if not felder or SERVER in felder[0].text:
                break
            if felder[0].text:
                taste("KEYCODE_MOVE_END", *(["KEYCODE_DEL"] * (len(felder[0].text) + 2)), pause=0.05)
            time.sleep(1.5)
            eingeben(SERVER)
        if not TV and tastatur_offen():
            # Mit offener Tastatur: muss „Verbinden" darüber zu sehen sein.
            foto("adresse-tastatur")
        tastatur_zu()
        foto("adresse")
        if finde(r"^Verbinden$|^Connect$"):
            waehle(r"^Verbinden$|^Connect$")
        time.sleep(4)
        # Erreicht der Emulator den Server überhaupt? (fürs Protokoll)
        print("   Server vom Emulator aus:", sh(
            f"printf 'GET /api/v1/hello HTTP/1.0\\r\\n\\r\\n' | nc -w 5 {SERVER.replace(':', ' ')} | tail -1")[:200],
            flush=True)
        # Nach „Verbinden" kann ein Ladekreis stehen bleiben (am Fernseher
        # gesehen: der Ablauf, der den Stand übernehmen sollte, wird mit der
        # Ansicht abgebrochen). Dann: Foto, App neu starten — der Server ist
        # da schon gespeichert.
        for versuch in range(3):
            if warte(r"Profil|Profile|Mit Code|With code|" + re.escape(NAME), 20):
                break
            foto("verbinden-haengt", "nach „Verbinden“ nach 20 s noch keine Profilauswahl — App neu gestartet", False)
            sh(f"am force-stop {PAKET}")
            app_starten()
    # Am Fernseher kommt zuerst „Mit Code anmelden"; das Profil steht daneben.
    if TV and warte(r"Profil hier wählen|Choose profile here|Pick a profile here", 10):
        foto("tv-code-anmelden")
        waehle(r"Profil hier wählen|Choose profile here|Pick a profile here")
        time.sleep(2)
    k = warte("^" + re.escape(NAME) + "$", 25)
    foto("profile", "" if k else "Profil nicht gefunden", bool(k))
    if k:
        waehle("^" + re.escape(NAME) + "$")
        time.sleep(2.5)
    felder = textfelder()
    if felder:
        if TV:
            fokussiere_feld(felder[0])
        else:
            tippen_bei(*felder[0].mitte)
        time.sleep(0.8)
        eingeben(PASSWORT)
        tastatur_zu()
        foto("passwort")
        knopf = r"^(Anmelden|Sign In|Entsperren|Unlock|Weiter|Continue|OK)$"
        if finde(knopf):
            waehle(knopf)
        else:
            taste("KEYCODE_ENTER", pause=2)
    else:
        print("   kein Passwortfeld gefunden", flush=True)
    k = warte(r"^(Startseite|Home)$|Weiterschauen|Continue Watching", 40)
    time.sleep(6)
    foto("startseite", "" if k else "nach der Anmeldung keine Startseite", bool(k))
    return bool(k)


def fokussiere_feld(feld: Knoten):
    """Am Fernseher ein Textfeld per Fokus erreichen und die Tastatur öffnen."""
    # Die Pfeiltasten bringen den Fokus hin; OK öffnete die Tastatur, deren
    # erste Taste dann den nächsten Druck schluckte. Ein Tippen aufs Feld
    # fokussiert es ebenso und lässt sich zuverlässig wiederholen.
    tippen_bei(*feld.mitte)
    time.sleep(1.2)


# ---------------------------------------------------------------- Rundgang

def player_verlassen():
    """Zurück aus dem Player, und das Telefon wieder hochkant."""
    for _ in range(4):
        # „Zurück" steht auch in einer Tafel über dem Film: Steht der Player
        # noch, geht es weiter zurück.
        im_player = any("exo_" in n for n, *_ in ansichten())
        if not im_player and finde(r"^(Startseite|Home|Merken|Zurück)$"):
            break
        taste("KEYCODE_BACK", pause=1.5)
    sicherstellen()


FOLGE_S2 = r"Sieben Dreissig Sieben"


def staffel_2_offen(knoten: list[Knoten]) -> bool:
    """Steht „Staffel 2" als gewählte Staffel da (Chip oder Pille)?"""
    return any(k.gewaehlt and re.search(r"^(Staffel 2|Season 2|2)$", k.beschriftung)
               for k in knoten)


def folge_von_startseite():
    """Eine Folge aus Staffel 2 in „Weiterschauen" (einrichten.py): die
    Serie soll mit Staffel 2 aufgehen und die Folge zeigen — nicht Staffel 1."""
    # Am Telefon spielt ein Tipp auf die Karte weiter; zur Serie geht es über ⓘ.
    muster = FOLGE_S2 + r"|S2 · F1|S2 · E1" if TV else r"^(Infos zu|More info about) Breaking Bad$"
    if not waehle(muster):
        foto("folge-startseite", "Breaking Bad S2 F1 nicht auf der Startseite", False)
        return
    time.sleep(3)
    if TV:
        # Am Fernseher öffnet die Karte die Folge; „Serie" führt weiter.
        foto("folge-startseite-folge")
        if not waehle(r"^(Serie|Show|Series)$"):
            foto("folge-startseite-serie", "Knopf „Serie“ nicht gefunden", False)
            zurueck()
            return
        time.sleep(4)
        knoten = aufbau()
        f = fokussiert(knoten)
        t = finde(FOLGE_S2, knoten)
        # Die Karte trägt den Fokus, ihr Name steht in einem Kind.
        auf_folge = bool(f and t and (f.enthaelt(*t.mitte) or re.search(FOLGE_S2, f.beschriftung)))
        foto("folge-startseite-serie",
             f"Fokus: {f.beschriftung if f else 'keiner'}; Staffel 2 gewählt: {staffel_2_offen(knoten)}",
             auf_folge)
        zurueck(2)
    else:
        knoten = aufbau()
        # Die Folge gibt es nur in Staffel 2 — steht sie da, ist Staffel 2
        # offen (den gewählten Chip meldet uiautomator nicht als „selected").
        sichtbar = bool(finde(FOLGE_S2, knoten))
        foto("folge-startseite-serie", f"Folge aus Staffel 2 zu sehen: {sichtbar}", sichtbar)
        zurueck()
    sicherstellen()


def serie_direkt():
    """Breaking Bad direkt aus dem Serien-Raster öffnen, nicht von einer
    Folge aus: S2 F1 ist angefangen (einrichten.py), also soll Staffel 2
    gewählt sein — wie im Browser, nicht Staffel 1. Läuft vor
    folge_von_startseite(), damit noch keine Staffel gemerkt ist."""
    oben_unten = "oben" if TV else "unten"
    if not waehle(r"^(Serien|Shows)$", bereich=oben_unten):
        foto("serie-direkt", "Serien nicht gefunden", False)
        return
    time.sleep(2)
    if not waehle(r"^Breaking Bad$"):
        foto("serie-direkt", "Breaking Bad nicht im Serien-Raster", False)
    else:
        time.sleep(4)
        if TV:
            # Der Fokus steht auf „Abspielen". Hinunter: auf die gewählte
            # Staffel; noch einmal: auf die nächste Folge (S2 F1).
            taste("KEYCODE_DPAD_DOWN", pause=1.2)
            knoten = aufbau()
            f = fokussiert(knoten)
            auf_s2 = bool(f and re.search(r"^(Staffel 2|Season 2|2)$", f.beschriftung)) or staffel_2_offen(knoten)
            foto("serie-direkt-staffel", f"Fokus: {f.beschriftung if f else 'keiner'}; Staffel 2 gewählt: {auf_s2}", auf_s2)
            # Weiter hinunter (über „Staffel als gesehen“) bis in die Folgen.
            auf_folge = False
            for _ in range(3):
                taste("KEYCODE_DPAD_DOWN", pause=1.2)
                knoten = aufbau()
                f = fokussiert(knoten)
                t = finde(FOLGE_S2, knoten)
                auf_folge = bool(f and (re.search(FOLGE_S2, f.beschriftung) or (t and f.enthaelt(*t.mitte))))
                # Ein Knopf ohne eigene Beschriftung (TvButton): sein Text
                # steht in einem Kind-Knoten. Ohne das brach die Schleife
                # schon auf „Staffel als gesehen“ ab.
                name = (f.beschriftung or " ".join(k.beschriftung for k in knoten
                                                   if k is not f and k.beschriftung and f.enthaelt(*k.mitte))) if f else ""
                if auf_folge or (f and not re.search(r"gesehen|watched", name, re.I)):
                    break
            foto("serie-direkt-folge", f"Fokus: {name if f else 'keiner'}", auf_folge)
        else:
            # Die Folge gibt es nur in Staffel 2 — steht sie in der Liste,
            # ist Staffel 2 offen (den Chip meldet uiautomator nicht als gewählt).
            sichtbar = suche_nach_unten(FOLGE_S2, 4)
            foto("serie-direkt-staffel", f"Folge aus Staffel 2 in der Liste: {sichtbar}", sichtbar)
        zurueck()
    time.sleep(1)
    sicherstellen()
    waehle(r"^(Startseite|Home)$", bereich=oben_unten)
    time.sleep(2)
    if TV:
        taste(*(["KEYCODE_DPAD_UP"] * 8), pause=0.4)


SUCHE = r"^(Suchen?|Search)$"
ICH = r"^(Ich|Me)$"
FILME = r"^(Filme|Movies)$"
START = r"^(Startseite|Home)$"


def systemfrage_erlauben():
    """„Allow Bobcine to send you notifications?" gehört dem System."""
    for k in aufbau():
        if re.fullmatch(r"Allow|Zulassen", k.beschriftung.strip()) and k.paket != PAKET:
            tippen_bei(*k.mitte)
            time.sleep(1.5)
            return


def dichte() -> float:
    """Bildpunkte je dp."""
    m = re.findall(r"(\d+)", sh("wm density"))
    return (int(m[-1]) if m else 420) / 160


def erste_reihe_ganz(k: list[Knoten]) -> bool:
    """Quer am Telefon: Steht die erste Reihe der Startseite ganz da — das
    Bild und darunter die Zeile mit dem Titel, nichts davon unter der Leiste?"""
    kopf = finde(r"^(Weiterschauen|Continue Watching|Für dich|For You)$", k)
    leiste = finde(START, k, bereich="unten")
    if not kopf or not leiste:
        return False
    d = dichte()
    # Die Titelzeile: die obersten Texte unterhalb der Bilder (99 dp hoch, auf kleinem Telefon 81).
    unter = sorted((x for x in k if x.text and x.paket == PAKET and x.flaeche > 0
                    and x.y1 > kopf.y2 + int(75 * d)), key=lambda x: x.y1)
    if not unter:
        return False
    zeile = [x for x in unter if abs(x.y1 - unter[0].y1) < 8]
    ganz = max(x.y2 - x.y1 for x in zeile) >= int(13 * d)
    return ganz and all(x.y2 <= leiste.y1 for x in zeile)


def startseite_pruefen():
    """Das Bild von Rand zu Rand, hochkant und quer; der Kopf beim Scrollen;
    und was seine Symbole öffnen."""
    wischen("hoch")
    foto("startseite-gescrollt")
    wischen("runter"); wischen("runter")
    drehen(True)
    pruefe("startseite-quer", erste_reihe_ganz(aufbau()), "die erste Reihe steht samt Titelzeile über der Leiste")
    wischen("hoch")
    foto("startseite-quer-gescrollt")
    drehen(False)
    wischen("runter"); wischen("runter")
    if oeffne("kopf-downloads-leer", r"^Downloads$", r"Noch nichts geladen|No Downloads Yet", bereich="oben"):
        zurueck()
    if oeffne("kopf-neuigkeiten", r"^(Neuigkeiten|News|What.s New)", r"neue Filme|new movies|Neue Folgen", bereich="oben"):
        zurueck()


def suche_pruefen():
    reiter(SUCHE)
    seite("suche-leer", r"^(Empfohlen|Recommended)$")
    felder = textfelder()
    if not felder:
        foto("suche", "kein Suchfeld", False)
        return
    tippen_bei(*felder[0].mitte); time.sleep(1)
    eingeben("Dark")
    foto("suche-tastatur")
    taste("KEYCODE_ENTER", pause=2)
    tastatur_zu()
    seite("suche-dark", r"Treffer|results|^Dark$")
    waehle(r"^(Leeren|Clear)$")
    # Nur getippt und einen Treffer geöffnet — auch das zählt.
    felder = textfelder()
    if felder:
        tippen_bei(*felder[0].mitte); time.sleep(1)
        eingeben("Pate"); time.sleep(2)
        tastatur_zu()
        waehle(r"^Der Pate$"); time.sleep(3)
        foto("suche-treffer-offen", "", bool(finde(r"^(Ansehen|▶.*|Merkliste)$")))
        zurueck()
        waehle(r"^(Leeren|Clear)$")
    tastatur_zu()
    k = aufbau()
    beide = bool(finde(r"^Pate$", k)) and bool(finde(r"^Dark$", k)) and bool(finde(r"Zuletzt gesucht|Recent", k))
    pruefe("suche-verlauf", beide, "„Pate“ und „Dark“ stehen unter „Zuletzt gesucht“")
    drehen(True); foto("suche-verlauf-quer"); drehen(False)
    waehle(r"„Pate“ aus|Remove “Pate”"); time.sleep(1)
    k = aufbau()
    pruefe("suche-einer-weg", bool(finde(r"Zuletzt gesucht|Recent", k)) and finde(r"^Pate$", k) is None
           and finde(r"^Dark$", k) is not None, "nur „Dark“ bleibt")


def download_pruefen():
    """Ein Film und eine Staffel aufs Gerät — und ohne Netz abspielen."""
    reiter(FILME)
    if not waehle(r"^Inception$"):
        foto("download-film", "Inception nicht gefunden", False)
        return
    time.sleep(3)
    waehle(r"^(Merken|Add to Watchlist|Merkliste)$"); time.sleep(1.5)
    waehle(r"^(Zu Favoriten|Favorit|Add to Favorites|Favorite)$"); time.sleep(1.5)
    pruefe("film-vor-download", bool(finde(r"^(Herunterladen|Download)$")), "Knopf „Download“ auf der Titelseite")
    waehle(r"^(Herunterladen|Download)$"); time.sleep(3)
    systemfrage_erlauben()
    if warte(r"^Original$", 6):
        foto("download-qualitaet")
        waehle(r"^Original$")
        waehle(r"^(Herunterladen|Download)$")
    k = warte(r"^(Geladen|Heruntergeladen|Downloaded)$", 40)
    foto("film-geladen", "", bool(k))
    zurueck()

    reiter(r"^(Serien|Shows)$")
    if waehle(r"^Breaking Bad$"):
        time.sleep(4)
        suche_nach_unten(r"Staffel herunterladen|Download Season", 4)
        k = aufbau()
        je_folge = len([x for x in k if re.fullmatch(r"(.+ )?[Hh]erunterladen|Download( .+)?", x.desc.strip())
                        and not re.search(r"Staffel|Season", x.desc)])
        pruefe("serie-download-knoepfe", je_folge > 0 and bool(finde(r"Staffel herunterladen|Download Season", k)),
               f"{je_folge} Folgen mit Download-Symbol, dazu „Staffel herunterladen“")
        waehle(r"Staffel herunterladen|Download Season"); time.sleep(3)
        systemfrage_erlauben()
        if warte(r"^(Frei auf diesem Gerät|Free on this device)", 10):
            foto("staffel-dialog")
            waehle(r"^Original$")
            waehle(r"^(Herunterladen|Download)$")
        time.sleep(1.5)
        foto("staffel-laedt")
        k = warte(r"^(Staffel geladen|Season Downloaded)$", 60)
        foto("staffel-geladen", "", bool(k))
        zurueck()

    reiter(ICH)
    sh("input swipe 500 500 500 1500 200"); time.sleep(2)
    if not oeffne("downloads-liste", r"^Downloads$", r"\d+ Titel · .*(MB|GB)|\d+ titles? · "):
        return
    pruefe("downloads-inhalt", bool(finde(r"^Inception$")) and bool(finde(r"^Breaking Bad · 2 (Folgen|episodes)$")) and bool(finde(r"^S2 [FE]1 · ")),
           "der Film für sich, die Folgen unter ihrer Serie")
    # Ohne Netz: erst aus der laufenden App, dann nach einem Kaltstart.
    sh("svc wifi disable"); sh("svc data disable"); time.sleep(4)
    waehle(r"^Inception$"); time.sleep(6)
    pruefe("offline-wiedergabe", finde(r"^Downloads$") is None and im_vordergrund(), "spielt ohne Netz")
    taste("KEYCODE_MEDIA_PAUSE", pause=2)
    foto("offline-wiedergabe-angehalten", "Steuerung mit Zeiten")
    zurueck(); time.sleep(1)
    drehen(False)
    sh(f"am force-stop {PAKET}")
    app_starten()
    k = warte(r"Downloads? ansehen|View \d+ Download|^Zu den Downloads$|^Go to Downloads$", 60)
    foto("offline-kaltstart", "" if k else "kein Weg zu den Downloads ohne Server", bool(k))
    if k:
        tippen_bei(*k.mitte); time.sleep(2)
        seite("offline-kaltstart-downloads", r"^Inception$")
        waehle(r"^Inception$"); time.sleep(6)
        pruefe("offline-kaltstart-wiedergabe", finde(r"^Downloads$") is None and im_vordergrund(), "spielt nach Kaltstart ohne Netz")
        zurueck(); time.sleep(1)
        drehen(False)
        # Wieder löschen: der Eintrag verschwindet.
        waehle(r"^(Löschen|Delete)$"); time.sleep(1.5)
        foto("download-loeschen-frage")
        k = [x for x in aufbau() if re.fullmatch(r"Löschen|Delete", x.text.strip())]
        if k:
            tippen_bei(*k[-1].mitte); time.sleep(2)
        foto("download-geloescht")
    sh("svc wifi enable"); sh("svc data enable"); time.sleep(12)
    sh(f"am force-stop {PAKET}")
    app_starten()
    warte(START, 40)
    time.sleep(3)


def ich_pruefen():
    reiter(ICH)
    seite("ich", r"^(Profil wechseln|Switch Profile)$")
    drehen(True); foto("ich-quer"); drehen(False)
    wischen("hoch")
    foto("ich-unten")
    suche_nach_unten(r"^Server$", 5)
    foto("ich-ganz-unten")
    suche_nach_oben(r"^(Merkliste|Watchlist)$")
    if oeffne("ich-merkliste-alle", r"^(Merkliste|Watchlist)$", r"Nur du siehst diese Liste|Only you"):
        waehle(r"^(Gesehen|Watched)$"); time.sleep(2)
        seite("ich-merkliste-gesehen", r"^Batman Begins$")
        zurueck()
    for name, ziel, titel in (
            ("ich-filmreihen", r"^(Filmreihen|Franchises)$", r"von Bobcine|Filmreihen durchsuchen|Reihe|franchise"),
            ("ich-listen", r"^(Listen|Playlists)$", r"Neue Liste|New Playlist"),
            ("ich-einstellungen", r"^(Einstellungen|Settings)$", EINSTELLUNGEN_DA)):
        if oeffne(name, ziel, titel):
            if name == "ich-einstellungen":
                wischen("hoch")
                foto("einstellungen-mitte")
                if suche_nach_unten(r"^(Konto löschen|Delete Account)$", 8):
                    foto("einstellungen-konto")
                if suche_nach_unten(r"^(Über Bobcine|About Bobcine)$", 8):
                    wischen("hoch")
                    foto("einstellungen-ueber")
                    if oeffne("einstellungen-drittsoftware", r"Drittsoftware|Third-party", r"Apache|MIT|BSD|Lizenz|Licen"):
                        zurueck()
            zurueck()
            time.sleep(1)


def suche_nach_oben(muster: str, max_wischer: int = 5) -> bool:
    for _ in range(max_wischer):
        if finde(muster):
            return True
        wischen("runter")
    return bool(finde(muster))


def wunsch_pruefen():
    """Der ganze Weg: öffnen, tippen, Vorschlag, wünschen, unter „Meine
    Wünsche" finden, löschen."""
    reiter(ICH)
    if not oeffne("wuensche", r"^(Wünsche|Requests)$", r"^(Meine Wünsche|My Requests)"):
        return
    felder = textfelder()
    if not felder:
        foto("wunsch-feld", "kein Feld", False)
        return
    tippen_bei(*felder[0].mitte); time.sleep(1)
    eingeben("dune"); time.sleep(3)
    k = finde(r"^Dune: Part Two$")
    foto("wunsch-vorschlaege", "", bool(k))
    if not k:
        return
    # In die leere Mitte der Zeile, nicht auf den Titel: Die ganze Zeile zählt.
    tippen_bei(int(BREITE * 0.80), k.mitte[1])
    k = warte(r"✓ (Gewünscht|Requested)", 15)
    foto("wunsch-gewuenscht", "", bool(k))
    waehle(r"^(Leeren|Clear)$"); tastatur_zu(); time.sleep(1)
    k = finde(r"^Dune: Part Two$")
    foto("wunsch-in-meinen", "" if k else "der neue Wunsch steht nicht unter „Meine Wünsche“", bool(k))
    if k:
        tippen_bei(*k.mitte); time.sleep(2)
        seite("wunsch-blatt", r"^(Ganzer Titel|Whole title)$")
        waehle(r"^(Wunsch „Dune|Delete request “Dune)"); time.sleep(1.5)
        seite("wunsch-loeschen-frage", r"Wunsch löschen\?|Delete request\?|Delete this")
        k = [x for x in aufbau() if re.fullmatch(r"Löschen|Delete", x.text.strip())]
        if k:
            tippen_bei(*k[-1].mitte); time.sleep(3)
        weg = finde(r"^Dune: Part Two$") is None
        pruefe("wunsch-geloescht", weg, "der Wunsch ist weg")
    if waehle(r"^Hafenwache"):
        seite("wunsch-eigene-serie", r"Alle 4 Wünsche löschen|Delete All 4")
        zurueck()
    k = finde(r"^Küstenlinie")
    if k is None:
        suche_nach_unten(r"^Küstenlinie", 3)
    if waehle(r"^Küstenlinie"):
        seite("wunsch-gruppe-serie", r"S1: 4–24")
        zurueck()
    zurueck()


def verwaltung_pruefen():
    reiter(ICH)
    if not oeffne("verwaltung-zu", r"^(Verwaltung|Administration)$", r"Zum Öffnen brauchst|Opening this requires|0\.1\.71|Computer"):
        return
    felder = textfelder()
    if not felder:
        return
    tippen_bei(*felder[0].mitte); time.sleep(1)
    eingeben("falsch123"); taste("KEYCODE_ENTER", pause=3)
    tastatur_zu()
    pruefe("verwaltung-falsch", bool(textfelder()) and finde(r"^(Zustand|Status)$") is None, "falscher Code öffnet nicht")
    # Nach einem Fehlversuch bremst der Server kurz.
    time.sleep(4)
    felder = textfelder()
    if felder:
        tippen_bei(*felder[0].mitte); time.sleep(1)
        eingeben(PASSWORT); taste("KEYCODE_ENTER", pause=3)
        tastatur_zu()
    # Nicht nur die Überschrift: Die Angaben des Servers müssen dastehen.
    if not seite("verwaltung", r"^(erreichbar|reachable)$"):
        return
    k = aufbau()
    pruefe("verwaltung-angaben", all(finde(m, k) for m in (r"^(Letzte Prüfung|Last scan)$", r"^(Freier Platz|Free space)$",
                                                          r"^(Installiert|Installed)$", r"^(Filme|Movies)$")),
           "Letzte Prüfung, freier Platz, installierte Fassung und Bibliotheken")
    waehle(r"^(Mediathek prüfen|Scan Library)$"); time.sleep(0.3)
    foto("verwaltung-prueft")
    time.sleep(5)
    pruefe("verwaltung-geprueft", bool(finde(r"^(Mediathek prüfen|Scan Library)$")), "Durchlauf fertig, Knopf wieder da")
    suche_nach_oben(r"^(Installiert|Installed)$", 2)
    # Die Attrappe bietet eine neuere Fassung an, die sich nicht laden lässt.
    if waehle(r"^(Nach Updates suchen|Check for Updates)$"):
        k = warte(r"^(Jetzt aktualisieren|Update Now)$", 40)
        foto("verwaltung-update-da", "", bool(k))
        if k:
            tippen_bei(*k.mitte); time.sleep(1.5)
            seite("verwaltung-update-frage", r"^(Jetzt aktualisieren\?|Update now\?)$")
            # Die Attrappe lässt das Update nach wenigen Sekunden scheitern:
            # gleich nach dem Tippen fotografieren, solange es läuft.
            k = finde(r"^(Jetzt aktualisieren|Update Now)$")
            if k:
                tippen_bei(*k.mitte); time.sleep(0.6)
            foto("verwaltung-update-laeuft", sofort=True)
            time.sleep(8)
            k = aufbau()
            pruefe("verwaltung-update-gescheitert",
                   bool(finde(r"Das Update hat nicht geklappt|The update didn", k)) and finde(r"linux/|amd64|kein Paket", k) is None,
                   "in Worten, die jeder versteht — der rohe Satz des Servers steht nur im Protokoll")
    wischen("hoch")
    foto("verwaltung-unten")
    suche_nach_unten(r"^(Protokoll|Log)$", 3)
    if oeffne("verwaltung-protokoll", r"^(Protokoll|Log)$", r"Wer was schaut|Who watches what"):
        waehle(r"^(Warnungen|Warnings)$"); time.sleep(2)
        foto("verwaltung-protokoll-warnungen")
        waehle(r"^(Teilen|Share)$"); time.sleep(3)
        foto("verwaltung-teilen", "Teilen-Blatt des Systems", not im_vordergrund(), fremd=True)
        taste("KEYCODE_BACK", pause=1.5)
        zurueck()
    if oeffne("verwaltung-wuensche", r"^(Wünsche der Familie|Family Requests)$", r"^Küstenlinie"):
        waehle(r"^Küstenlinie"); time.sleep(2)
        foto("verwaltung-wunsch-blatt")
        k = [x for x in aufbau() if re.fullmatch(r"in Arbeit|in progress", x.text.strip(), re.I)]
        if k:
            tippen_bei(*k[0].mitte); time.sleep(8)
        ok = len([x for x in aufbau() if re.fullmatch(r"in Arbeit|in progress", x.text.strip(), re.I)]) > 3
        pruefe("verwaltung-wunsch-in-arbeit", ok, "alle Folgen stehen auf „in Arbeit“")
        zurueck()
        waehle(r"^(In Arbeit|In Progress)$"); time.sleep(1.5)
        pruefe("verwaltung-wuensche-in-arbeit", bool(finde(r"^Küstenlinie")), "Küstenlinie steht jetzt unter „In Arbeit“")
        waehle(r"^(Erledigt|Done)$"); time.sleep(1.5)
        foto("verwaltung-wuensche-erledigt")
        zurueck()
    zurueck()


def zweites_profil():
    """Nina darf nicht herunterladen und nichts verwalten — und findet
    nichts vom Suchverlauf der anderen."""
    reiter(ICH)
    sh("input swipe 500 500 500 1500 200"); time.sleep(1)
    waehle(r"^(Profil wechseln|Switch Profile)$"); time.sleep(4)
    # Die Seiten vor der Anmeldung, die der erste Start nicht zeigt.
    foto("profilwahl", "", bool(finde(r"^Nina$")))
    if waehle(r"^(Mit Code von einem anderen Gerät|With a code from another device)", warten=3):
        time.sleep(3)
        foto("anmelden-mit-code")
        if not waehle(r"^(Zurück|Back)$", warten=3):
            zurueck()
        time.sleep(1.5)
    if waehle(r"^(Ich habe eine Einladung|I have an invit)", warten=3):
        time.sleep(2)
        foto("einladung")
        if not waehle(r"^(Zur Übersicht|Back to Overview|Back)$", warten=3):
            zurueck()
        time.sleep(1.5)
    if not waehle(r"^Nina$"):
        foto("nina", "Profil Nina nicht gefunden", False)
        return
    warte(START, 30); time.sleep(4)
    foto("nina-startseite")
    reiter(SUCHE)
    pruefe("nina-suche", finde(r"Zuletzt gesucht|Recent") is None, "kein fremder Suchverlauf")
    reiter(ICH)
    seite("nina-ich", r"Noch nichts gemerkt|Nothing saved")
    wischen("hoch")
    pruefe("nina-ich-unten", finde(r"^(Verwaltung|Administration)$") is None, "keine Verwaltung")
    reiter(FILME)
    if waehle(r"^Inception$"):
        time.sleep(3)
        pruefe("nina-film", bool(finde(r"Downloads nicht freigegeben|Downloads aren.t|not allowed")),
               "Download grau, mit Grund")
        zurueck()


def groessen():
    """Grosse Schrift und kleines Telefon — Startseite, Ich, Wünsche, Titelseite.
    (Das Tablet hat seinen eigenen Lauf: rundgang_tablet.)"""
    global BREITE, HOEHE
    def satz(name, titelseite=True):
        reiter(START); time.sleep(2); foto(f"{name}-startseite")
        reiter(ICH); time.sleep(2); foto(f"{name}-ich")
        if waehle(r"^(Wünsche|Requests)$"):
            time.sleep(2); foto(f"{name}-wuensche"); zurueck()
        if titelseite:
            reiter(FILME); time.sleep(1); foto(f"{name}-filme")
            if waehle(r"^Avatar"):
                time.sleep(3); foto(f"{name}-film"); zurueck()

    sh("settings put system font_scale 1.6"); time.sleep(4)
    satz("grosse-schrift")
    sh("settings put system font_scale 1.0"); time.sleep(3)

    alt = (BREITE, HOEHE)
    sh("wm size 720x1280"); sh("wm density 320"); time.sleep(5)
    BREITE, HOEHE = 720, 1280
    sicherstellen()
    satz("klein")
    reiter(START)
    drehen(True)
    pruefe("klein-startseite-quer", erste_reihe_ganz(aufbau()), "die erste Reihe steht samt Titelzeile über der Leiste")
    reiter(FILME); reiter(FILME); time.sleep(2); foto("klein-filme-quer")
    drehen(False)
    sh("wm size reset"); sh("wm density reset"); time.sleep(4)
    BREITE, HOEHE = alt


EINSTELLUNGEN = r"^(Einstellungen|Settings)$"
EINSTELLUNGEN_DA = r"^(Wiedergabe|Playback)$"


def bremse(an: bool):
    """Antworten des Servers auf rund 15 kB in der Sekunde begrenzen (nur sein
    Port, nicht adb). Geht nur auf dem Linux-Rechner von GitHub."""
    port = SERVER.rsplit(":", 1)[-1]
    if an:
        befehle = ["tc qdisc add dev lo root handle 1: prio priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0",
                   "tc qdisc add dev lo parent 1:3 handle 30: tbf rate 120kbit burst 70kb latency 2s",
                   f"tc filter add dev lo protocol ip parent 1:0 prio 1 u32 match ip sport {port} 0xffff flowid 1:3"]
    else:
        befehle = ["tc qdisc del dev lo root"]
    for b in befehle:
        r = subprocess.run(["sudo", "-n", *b.split()], capture_output=True, text=True)
        if r.returncode:
            print("   Bremse:", b, "→", r.stderr.strip(), flush=True)


def laufender_download():
    """Ein Download unterwegs: der Ring mit Prozent auf der Titelseite, die
    Zeile unter „Ich" und die Liste. Die Testdateien sind klein und wären
    sofort da — darum bremst der Rechner den Server, solange fotografiert wird
    (die Bremse des Emulators gilt nur fürs Mobilnetz, nicht fürs WLAN)."""
    reiter(FILME)
    if not suche_nach_unten(r"^Der Pate$", 8) or not waehle(r"^Der Pate$"):
        foto("download-laeuft", "Der Pate nicht gefunden", False)
        return
    time.sleep(3)
    try:
        bremse(True)
        waehle(r"^(Herunterladen|Download)$"); time.sleep(3)
        systemfrage_erlauben()
        if warte(r"^Original$", 8):
            waehle(r"^Original$")
            waehle(r"^(Herunterladen|Download)$")
        time.sleep(4)
        k = aufbau()
        prozent = finde(r"^\d+ %$|^\d+%$|^(Lädt …|Downloading…|Wartet|Waiting|Queued)$", k)
        pruefe("download-laeuft-film", bool(prozent), f"unter dem Ring steht „{prozent.beschriftung if prozent else '—'}“")
        zurueck()
        reiter(ICH); reiter(ICH); time.sleep(1)
        pruefe("download-laeuft-ich", bool(finde(r"wird geladen|werden geladen|downloading")), "„Ich“ nennt den laufenden Download")
        if waehle(r"^Downloads$"):
            time.sleep(2)
            pruefe("download-laeuft-liste", bool(finde(r"^Der Pate$")) and bool(finde(r"Lädt|Downloading|Wartet|Waiting|Queued|%")),
                   "die Liste zeigt den Fortschritt")
    finally:
        bremse(False)
    k = None
    for _ in range(20):
        if not finde(r"^(Lädt|Wartet|Downloading|Waiting|Queued)"):
            k = finde(r"\d+ Titel · .*(MB|GB)|\d+ titles? · ")
            break
        time.sleep(3)
    foto("download-laeuft-fertig", "" if k else "der gebremste Download wurde nicht fertig", bool(k))
    zurueck()


def unterseiten():
    """Seiten, die der übrige Rundgang auslässt: Profil schützen, Fernseher
    anmelden, eine Person aus der Besetzung, „Zur Liste" und eine Liste."""
    reiter(ICH)
    if oeffne("einstellungen", EINSTELLUNGEN, EINSTELLUNGEN_DA):
        if oeffne("profil-schuetzen", r"^(Passwort ändern|PIN ändern|PIN oder Passwort festlegen|Change (Password|PIN)|Set a PIN or Password)$",
                  r"^(Bisheriges Passwort|Current password|Neues Passwort|New password|Neue PIN|New PIN)"):
            quer_foto("profil-schuetzen-quer")
            zurueck()
        if suche_nach_unten(r"^(Fernseher anmelden|Sign In a TV|Sign in a TV)$", 8) and \
                oeffne("fernseher-anmelden", r"^(Fernseher anmelden|Sign In a TV|Sign in a TV)$", r"sechsstellig|six-digit|6-digit"):
            # Das Feld öffnet die Tastatur; ein „Zurück" schlösse nur sie.
            tastatur_zu()
            zurueck()
            if finde(r"sechsstellig|six-digit|6-digit"):
                zurueck()
        if suche_nach_unten(r"^(Verlauf löschen|Clear History)$", 6):
            waehle(r"^(Verlauf löschen|Clear History)$"); time.sleep(1.5)
            seite("verlauf-loeschen-frage", r"Verlauf löschen\?|Clear history\?")
            waehle(r"^(Abbrechen|Cancel)$")
        zurueck()
    # Die Titelseite: Besetzung, eine Person, „Zur Liste", bewerten.
    reiter(FILME)
    if suche_nach_unten(r"^Inception$", 8) and waehle(r"^Inception$"):
        time.sleep(3)
        if waehle(r"^(Zur Liste|Add to Playlist|Playlist|Liste)$"):
            time.sleep(2)
            seite("zur-liste", r"^(Neue Liste…|New Playlist…)$")
            waehle(r"^(Neue Liste…|New Playlist…)$"); time.sleep(1.5)
            felder = textfelder()
            if felder:
                tippen_bei(*felder[0].mitte); time.sleep(1)
                eingeben("Filmabend"); tastatur_zu()
                foto("neue-liste")
                waehle(r"^(Anlegen|Create)$"); time.sleep(3)
            if finde(r"^(Fertig|Done)$"):
                foto("zur-liste-mit-haken")
                waehle(r"^(Fertig|Done)$")
        if suche_nach_unten(r"^(Besetzung|Cast)$", 5):
            wischen("hoch")
            foto("film-besetzung")
            k = finde(r"^Leonardo DiCaprio$|^Christopher Nolan$|^Darsteller Eins$")
            if k:
                tippen_bei(*k.mitte); time.sleep(4)
                seite("person", r"^(Leonardo DiCaprio|Christopher Nolan|Darsteller Eins)$")
                zurueck()
        zurueck()
    reiter(ICH)
    if suche_nach_unten(r"^(Listen|Playlists)$", 6) and oeffne("listen-mit-liste", r"^(Listen|Playlists)$", r"^Filmabend$"):
        if oeffne("liste", r"^Filmabend$", r"^(Abspielen|Play)$"):
            quer_foto("liste-quer")
            zurueck()
        zurueck()


def quer_pruefen():
    """Die übrigen Seiten im Querformat — am Telefon ist dort jeder dp Höhe knapp."""
    for name, r in (("filme", FILME), ("serien", r"^(Serien|Shows)$"), ("suche", SUCHE), ("ich", ICH)):
        # Zweimal: der zweite Tipp führt an den Anfang der Seite.
        # (In der Suche öffnete er die Tastatur.)
        reiter(r)
        if r != SUCHE:
            reiter(r)
        time.sleep(1.5)
        quer_foto(f"quer-{name}")
    reiter(ICH)
    for name, ziel, da in (("wuensche", r"^(Wünsche|Requests)$", r"^(Meine Wünsche|My Requests)"),
                           ("downloads", r"^Downloads$", r"^Downloads$"),
                           ("einstellungen", EINSTELLUNGEN, EINSTELLUNGEN_DA),
                           ("verwaltung", r"^(Verwaltung|Administration)$", r"Zum Öffnen brauchst|Opening this requires|erreichbar|reachable")):
        suche_nach_oben(ziel, 3)
        if suche_nach_unten(ziel, 6) and waehle(ziel):
            warte(da, 10)
            quer_foto(f"quer-{name}")
            zurueck()
    reiter(r"^(Serien|Shows)$")
    if waehle(r"^Breaking Bad$"):
        time.sleep(3)
        quer_foto("quer-serie")
        wischen("hoch")
        quer_foto("quer-serie-folgen")
        zurueck()


def englisch_pruefen():
    """Die Hauptseiten auf Englisch: Passt, was auf Deutsch passt?"""
    sprache = r"^(Wie der Server|Same as (the )?[Ss]erver|Deutsch \(|English \()"
    def umstellen(ziel: str) -> bool:
        reiter(ICH)
        if not (suche_nach_unten(EINSTELLUNGEN, 6) and oeffne("sprache-einstellungen", EINSTELLUNGEN, EINSTELLUNGEN_DA)):
            return False
        if not (suche_nach_unten(sprache, 6) and waehle(sprache)):
            foto("sprache", "Zeile „Sprache“ nicht gefunden", False)
            zurueck()
            return False
        time.sleep(1.5)
        foto("sprache-wahl")
        ok = waehle(ziel)
        time.sleep(6)
        zurueck()
        return ok
    if not umstellen(r"^English \((United States|US|USA)\)$|^Englisch \((Vereinigte Staaten|USA)\)$"):
        return
    try:
        reiter(START); time.sleep(3)
        pruefe("englisch-startseite", bool(finde(r"^Continue Watching$")), "die Startseite spricht Englisch")
        quer_foto("englisch-startseite-quer")
        reiter(FILME); time.sleep(2); foto("englisch-filme")
        if suche_nach_unten(r"^Inception$", 8) and waehle(r"^Inception$"):
            time.sleep(3); foto("englisch-film")
            wischen("hoch"); foto("englisch-film-unten")
            zurueck()
        reiter(r"^(Serien|Shows|TV Shows)$"); time.sleep(2)
        if waehle(r"^Breaking Bad$"):
            time.sleep(3); wischen("hoch"); foto("englisch-serie")
            zurueck()
        reiter(SUCHE); time.sleep(2); tastatur_zu(); foto("englisch-suche")
        reiter(ICH); time.sleep(2)
        sh("input swipe 500 500 500 1500 200"); time.sleep(1.5)
        foto("englisch-ich")
        wischen("hoch"); foto("englisch-ich-unten")
        suche_nach_oben(r"^Requests$", 3)
        if oeffne("englisch-wuensche", r"^Requests$", r"^My Requests"):
            zurueck()
        if oeffne("englisch-downloads", r"^Downloads$", r"^Downloads$"):
            zurueck()
        if suche_nach_unten(r"^Administration$", 6) and waehle(r"^Administration$"):
            time.sleep(3)
            felder = textfelder()
            if felder:
                tippen_bei(*felder[0].mitte); time.sleep(1)
                # Ohne tastatur_zu: Das System meldet die Tastatur noch als
                # offen, und die Escape-Taste ginge aus der Seite hinaus.
                eingeben(PASSWORT); taste("KEYCODE_ENTER", pause=3)
                warte(r"^reachable$", 10)
            seite("englisch-verwaltung", r"^reachable$")
            wischen("hoch"); foto("englisch-verwaltung-unten")
            zurueck()
        if suche_nach_unten(EINSTELLUNGEN, 6) and oeffne("englisch-einstellungen", EINSTELLUNGEN, EINSTELLUNGEN_DA):
            wischen("hoch"); foto("englisch-einstellungen-2")
            zurueck()
    finally:
        zurueck_ok = umstellen(r"^Deutsch \(Schweiz\)$|^German \(Switzerland\)$")
        reiter(START); time.sleep(3)
        pruefe("deutsch-wieder", zurueck_ok and bool(finde(r"^(Weiterschauen|Startseite)$")), "die App spricht wieder Deutsch")


def teil(name, f):
    """Ein Abschnitt des Rundgangs. Bricht er ab, laufen die übrigen trotzdem;
    danach steht die App wieder hochkant auf der Startseite. Mit TEILE=a,b
    in der Umgebung laufen nur die genannten."""
    teile = os.environ.get("TEILE", "").split(",") if os.environ.get("TEILE") else None
    if teile and name not in teile:
        return
    try:
        f()
    except Exception as e:  # noqa: BLE001 — die übrigen Teile laufen trotzdem
        print(f"Teil {name} abgebrochen:", repr(e), flush=True)
        foto(f"abbruch-{name}", repr(e), False)
    drehen(False)
    # Von irgendwo zurück auf die Startseite.
    for _ in range(4):
        sicherstellen()
        if finde(START, bereich="unten"):
            break
        taste("KEYCODE_BACK", pause=1.2)
    waehle(START, bereich="unten")


def beide(name: str, notiz: str = "", ok: bool = True):
    """Dieselbe Seite hochkant und quer — am Tablet zählt beides."""
    foto(f"{name}-hoch", notiz, ok)
    drehen(True)
    foto(f"{name}-quer", notiz, ok)
    drehen(False)


def tablet_start():
    beide("startseite")
    wischen("hoch")
    beide("startseite-gescrollt")
    wischen("runter"); wischen("runter")
    if oeffne("kopf-downloads-leer-hoch", r"^Downloads$", r"Noch nichts geladen|No Downloads Yet", bereich="oben"):
        quer_foto("kopf-downloads-leer-quer")
        zurueck()
    if oeffne("neuigkeiten-hoch", r"^(Neuigkeiten|News|What.s New)", r"neue Filme|new movies|Neue Folgen", bereich="oben"):
        quer_foto("neuigkeiten-quer")
        zurueck()


def tablet_leiste():
    """Quer steht links die Seitenleiste mit allem — auch neben einer Titelseite."""
    drehen(True)
    for name, ziel, da in (("merkliste", r"^(Merkliste|Watchlist)$", r"Nur du siehst|Only you"),
                           ("favoriten", r"^(Favoriten|Favorites)$", r"Nur du siehst|Only you"),
                           ("filmreihen", r"^(Filmreihen|Franchises)$", r"stellt sie|puts them|durchsuchen"),
                           ("wuensche", r"^(Wünsche|Requests)$", r"^(Meine Wünsche|My Requests)"),
                           ("profil", "^" + re.escape(NAME) + "$", r"^(Profil wechseln|Switch Profile)$")):
        if waehle(ziel, bereich="links"):
            seite(f"leiste-{name}", da)
        else:
            foto(f"leiste-{name}", f"nicht gefunden: {ziel}", False)
    if waehle(FILME, bereich="links"):
        time.sleep(2)
        if waehle(r"^Inception$"):
            time.sleep(3)
            pruefe("leiste-titelseite", bool(finde(START, bereich="links")), "die Leiste bleibt neben der Titelseite stehen")
            zurueck()
    waehle(START, bereich="links")
    drehen(False)


def tablet_mediathek():
    reiter(FILME); time.sleep(2)
    beide("filme")
    if waehle(r"^(Filmreihen|Franchises)$", bereich="oben"):
        time.sleep(2)
        beide("filmreihen")
        if waehle(r"Dark Knight Collection|Dark Knight"):
            time.sleep(3)
            beide("filmreihe")
            zurueck()
        waehle(r"^(Alle Filme|All Movies)$", bereich="oben"); time.sleep(2)
    if waehle(r"^Inception$"):
        time.sleep(3)
        beide("film")
        wischen("hoch")
        beide("film-unten")
        wischen("runter"); wischen("runter")
        waehle(r"^(Merken|Add to Watchlist|Merkliste)$"); time.sleep(1.5)
        waehle(r"^(Herunterladen|Download)$"); time.sleep(3)
        systemfrage_erlauben()
        if warte(r"^Original$", 6):
            beide("download-qualitaet")
            waehle(r"^Original$")
            waehle(r"^(Herunterladen|Download)$")
        k = warte(r"^(Geladen|Heruntergeladen|Downloaded)$", 40)
        beide("film-geladen", "" if k else "Download nicht fertig geworden", bool(k))
        zurueck()
    reiter(r"^(Serien|Shows)$"); time.sleep(2)
    beide("serien")
    if waehle(r"^Breaking Bad$"):
        time.sleep(4)
        beide("serie")
        wischen("hoch")
        beide("serie-folgen")
        zurueck()


def tablet_suche():
    reiter(SUCHE)
    if not seite("suche-leer-hoch", r"^(Empfohlen|Recommended)$"):
        return
    quer_foto("suche-leer-quer")
    felder = textfelder()
    if felder:
        tippen_bei(*felder[0].mitte); time.sleep(1)
        eingeben("Dark")
        taste("KEYCODE_ENTER", pause=2)
        tastatur_zu()
        beide("suche-dark")
        pruefe("suche-dark-nach-drehen", bool(finde(r"Treffer|results")), "die Suche übersteht das Drehen")
        waehle(r"^(Leeren|Clear)$")
        tastatur_zu()
        beide("suche-verlauf")


def tablet_ich():
    reiter(ICH)
    if not seite("ich-hoch", r"^(Profil wechseln|Switch Profile)$"):
        return
    quer_foto("ich-quer")
    # Bis ganz unten: Die kleine Verwaltung gibt es nur am Telefon.
    suche_nach_unten(EINSTELLUNGEN, 6)
    k = aufbau()
    ohne = finde(r"^(Verwaltung|Administration)$", k) is None and finde(EINSTELLUNGEN, k) is not None
    pruefe("ich-unten-hoch", ohne, "am Tablet steht keine „Verwaltung“ (nur am Telefon)")
    quer_foto("ich-unten-quer")
    suche_nach_oben(r"^(Wünsche|Requests)$", 3)
    if oeffne("wuensche-hoch", r"^(Wünsche|Requests)$", r"^(Meine Wünsche|My Requests)"):
        quer_foto("wuensche-quer")
        felder = textfelder()
        if felder:
            tippen_bei(*felder[0].mitte); time.sleep(1)
            eingeben("dune"); time.sleep(3)
            tastatur_zu()
            beide("wunsch-vorschlaege")
            waehle(r"^(Leeren|Clear)$"); tastatur_zu(); time.sleep(1)
        if waehle(r"^Hafenwache"):
            time.sleep(2)
            beide("wunsch-blatt")
            zurueck()
        zurueck()
    for name, ziel, da in (("downloads", r"^Downloads$", r"\d+ Titel · .*(MB|GB)|\d+ titles? · |Noch nichts geladen"),
                           ("merkliste-alle", r"^(Merkliste|Watchlist)$", r"Nur du siehst diese Liste|Only you"),
                           ("ich-filmreihen", r"^(Filmreihen|Franchises)$", r"von Bobcine|Filmreihen durchsuchen|Reihe|franchise"),
                           ("ich-listen", r"^(Listen|Playlists)$", r"Neue Liste|New Playlist"),
                           ("einstellungen", EINSTELLUNGEN, EINSTELLUNGEN_DA)):
        suche_nach_oben(ziel, 3)
        if suche_nach_unten(ziel, 6) and oeffne(f"{name}-hoch", ziel, da):
            quer_foto(f"{name}-quer")
            if name == "einstellungen":
                wischen("hoch")
                beide("einstellungen-2")
                wischen("hoch")
                beide("einstellungen-3")
            zurueck()
            time.sleep(1)


def tablet_wiedergabe():
    reiter(START)
    if waehle(r"^(Infos zu|More info about) Interstellar$"):
        time.sleep(2)
        if waehle(r"(Weiterschauen|Fortsetzen|Weiter bei|Ansehen|Abspielen|Play|Resume|Continue)"):
            time.sleep(8)
            foto("wiedergabe")
            flaeche = max(aufbau() or [Knoten("", "", "", "", 0, 0, BREITE, HOEHE, False, False, False)],
                          key=lambda k: k.flaeche)
            if finde(r"Steuerelemente|controls", LETZTER_AUFBAU, nur_sichtbar=False) is None:
                time.sleep(4)
            tippen_bei(*flaeche.mitte)
            time.sleep(1)
            foto("wiedergabe-steuerung")
            player_felder(flaeche)
            player_verlassen()
            time.sleep(2)
            beide("nach-wiedergabe")


def tablet_profile():
    """Die Seiten vor der Anmeldung — am Ende, danach ist niemand mehr angemeldet."""
    reiter(ICH)
    sh("input swipe 500 500 500 1500 200"); time.sleep(1)
    if not waehle(r"^(Profil wechseln|Switch Profile)$"):
        return
    time.sleep(4)
    beide("profile")
    if waehle(r"^(Mit Code von einem anderen Gerät|With a code from another device)"):
        time.sleep(3)
        beide("mit-code")
        if not waehle(r"^(Zurück|Back)$", warten=3):
            zurueck()
        time.sleep(1.5)
    if waehle("^" + re.escape(NAME) + "$"):
        time.sleep(2.5)
        beide("passwort")


def rundgang_tablet():
    """Jede Seite hochkant und quer, auf 800 × 1280 dp."""
    sh("settings put system accelerometer_rotation 0")
    sh("settings put system user_rotation 0")
    teil("start", tablet_start)
    teil("leiste", tablet_leiste)
    teil("mediathek", tablet_mediathek)
    teil("suche", tablet_suche)
    teil("ich", tablet_ich)
    teil("wiedergabe", tablet_wiedergabe)
    # Zuletzt: Danach ist niemand mehr angemeldet.
    if not os.environ.get("TEILE") or "profile" in os.environ["TEILE"].split(","):
        try:
            tablet_profile()
        except Exception as e:  # noqa: BLE001
            foto("abbruch-profile", repr(e), False)
        drehen(False)


def kaltstart():
    """Der Moment des Starts: Bleibt es dunkel, auch wenn das Telefon hell
    eingestellt ist? Zwei Fotos gleich nach dem Antippen des Symbols — ohne
    Bildschirmaufbau, der dauerte zu lang."""
    sh(f"am force-stop {PAKET}")
    time.sleep(1)
    subprocess.Popen(["adb", "shell", f"monkey -p {PAKET} -c android.intent.category.LAUNCHER 1"],
                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for i in (1, 2):
        NR[0] += 1
        datei = f"{NR[0]:02d}-kaltstart-{i}"
        png = adb("exec-out", "screencap", "-p", binaer=True, timeout=30)
        with open(os.path.join(AUS, datei + ".png"), "wb") as f:
            f.write(png)
        BERICHT.append({"foto": datei + ".png", "schritt": f"kaltstart-{i}", "ok": True,
                        "notiz": "gleich nach dem Start, ohne Prüfung"})
        print(f"{time.strftime('%H:%M:%S')} [ok] {datei}", flush=True)
    warte(START, 40)
    time.sleep(2)


def rundgang_handy():
    # Hochkant festhalten: der Player dreht sonst ins Querformat.
    sh("settings put system accelerometer_rotation 0")
    sh("settings put system user_rotation 0")

    teil("start", startseite_pruefen)
    teil("suche", suche_pruefen)
    teil("download", download_pruefen)
    teil("ich", ich_pruefen)
    teil("wunsch", wunsch_pruefen)
    teil("verwaltung", verwaltung_pruefen)
    teil("mediathek", mediathek_handy)
    teil("wiedergabe", wiedergabe_handy)
    teil("unterseiten", unterseiten)
    teil("laufend", laufender_download)
    teil("quer", quer_pruefen)
    teil("englisch", englisch_pruefen)
    teil("groessen", groessen)
    teil("nina", zweites_profil)
    teil("kaltstart", kaltstart)


def mediathek_handy():
    serie_direkt()
    folge_von_startseite()

    schritt("filme", FILME, bereich="unten")
    schritt("filmreihen", r"^(Filmreihen|Franchises)$", bereich="oben")
    schritt("filmreihe-dark-knight", r"Dark Knight Collection|Dark Knight")
    zurueck()
    schritt("alle-filme", r"^(Alle Filme|All movies|All Movies)$", bereich="oben")
    schritt("filme-sortieren", r"^(Sortieren|Sort): ", warten_danach=1)
    zurueck()
    if schritt("film-inception", r"^Inception$"):
        wischen("hoch")
        foto("film-inception-unten")
        drehen(True)
        foto("film-quer-unten")
        wischen("runter"); wischen("runter")
        foto("film-quer")
        drehen(False)
        zurueck()
    if schritt("film-avatar", r"^Avatar"):
        zurueck()

    schritt("serien", r"^(Serien|Shows)$", bereich="unten")
    if schritt("serie-breaking-bad", r"^Breaking Bad$"):
        wischen("hoch")
        foto("serie-breaking-bad-folgen")
        schritt("serie-specials", r"^(Specials|Staffel 0|Season 0|Extras)$")
        schritt("serie-staffel-2", r"^(Staffel 2|Season 2)$")
        zurueck()

    # Die Serverliste mit beiden Adressen (zu Hause und unterwegs).
    reiter(ICH)
    if suche_nach_unten(r"^Server$", 8) and waehle(r"^Server$"):
        time.sleep(3)
        # einrichten.py trägt eine Adresse von aussen ein: zwei Zeilen.
        zwei = bool(finde(r"Unterwegs|Away")) and bool(finde(r"Zu Hause|At home"))
        foto("serverliste", "" if zwei else "Serverliste ohne „Zu Hause“/„Unterwegs“", zwei)
        if waehle(r"Zu Hause|At home|10\.0\.2\.2"):
            k = warte(START, 30)
            foto("serverliste-zurueck", "" if k else "nach der Serverliste keine Startseite", bool(k))
        else:
            zurueck()
    sicherstellen()


def player_felder(flaeche: Knoten):
    """Angehalten bleibt die Steuerung stehen: Zeit für ein Foto mit allen
    Knöpfen — und für das Feld hinter dem Zahnrad (Qualität, Fassung).

    Solange die Steuerung steht, liefert `uiautomator dump` hier nichts (der
    Bildschirm gilt ihm nie als ruhig). Das Zahnrad trifft das Skript darum
    über seine Stelle: 38 dp vom rechten Rand der Steuerung, 114 dp vom unteren."""
    # Die Steuerung ist wieder weg: dann sagt der Aufbau, wie breit das Bild ist
    # (der Rand mit der Aussparung gehört nicht dazu).
    time.sleep(4)
    bild = finde(r"Steuerelemente|controls", nur_sichtbar=False)
    rechts = bild.x2 if bild else flaeche.x2
    taste("KEYCODE_MEDIA_PAUSE", pause=2.5)
    foto("wiedergabe-angehalten", "Steuerung bleibt stehen; Textliste hier meist leer")
    d = dichte()
    x, y = int(rechts - 38 * d), int(flaeche.y2 - 114 * d)
    tippen_bei(x, y)
    time.sleep(2)
    foto("wiedergabe-qualitaet", "das Feld hinter dem Zahnrad")
    taste("KEYCODE_BACK", pause=1.2)


def wiedergabe_handy():
    # Wiedergabe: Interstellar aus „Weiterschauen".
    reiter(START)
    if waehle(r"^(Infos zu|More info about) Interstellar$"):
        time.sleep(2)
        foto("film-interstellar")
        if waehle(r"(Weiterschauen|Fortsetzen|Weiter bei|Ansehen|Abspielen|Play|Resume|Continue)"):
            time.sleep(8)
            foto("wiedergabe")
            # Der Player steht quer: die Mitte aus dem Bildschirmaufbau,
            # nicht aus `wm size` (das bleibt hochkant).
            flaeche = max(aufbau() or [Knoten("", "", "", "", 0, 0, BREITE, HOEHE, False, False, False)],
                          key=lambda k: k.flaeche)
            if finde(r"Steuerelemente|controls", LETZTER_AUFBAU, nur_sichtbar=False) is None:
                # Die Steuerung steht schon (zu Beginn eingeblendet): erst
                # ausblenden lassen, dann per Tippen wieder zeigen.
                time.sleep(4)
            tippen_bei(*flaeche.mitte)
            time.sleep(1)
            foto("wiedergabe-steuerung")
            player_felder(flaeche)
            player_verlassen()
            time.sleep(2)
            foto("nach-wiedergabe")
    # Der Tipp auf die Karte selbst spielt gleich weiter.
    drehen(False); zurueck()
    reiter(START); time.sleep(1)
    if waehle(r"^Interstellar$"):
        time.sleep(7)
        k = aufbau()
        pruefe("karte-spielt", finde(START, k) is None and finde(r"^Von vorn$", k) is None and im_vordergrund(), "ein Tipp auf die Karte in „Weiterschauen“ spielt weiter")
        player_verlassen()


def rundgang_tv():
    # Wo steht der Fokus nach der Anmeldung? (Soll: erste Karte der ersten Reihe.)
    f = fokussiert(aufbau())
    foto("startseite-fokus", f"Fokus: {f.beschriftung if f else 'keiner'}", bool(f))
    taste("KEYCODE_DPAD_DOWN")
    foto("startseite-zeile-2")
    taste("KEYCODE_DPAD_DOWN", "KEYCODE_DPAD_DOWN")
    foto("startseite-zeile-4")
    # Zurück: erst nach oben zur ersten Reihe, dann ein Hinweis, erst der
    # zweite Druck oben verlässt die App.
    taste("KEYCODE_BACK")
    time.sleep(1)
    f = fokussiert(aufbau())
    foto("startseite-nach-zurueck", f"Fokus: {f.beschriftung if f else 'keiner'}")
    taste("KEYCODE_BACK")
    time.sleep(0.5)
    foto("startseite-zurueck-hinweis", "", sofort=True)
    time.sleep(3.5)
    taste(*(["KEYCODE_DPAD_UP"] * 8), pause=0.4)
    foto("startseite-oben", "nach 8× hinauf")

    serie_direkt()
    folge_von_startseite()

    schritt("filme", r"^(Filme|Movies)$", bereich="oben")
    if schritt("film-inception", r"^Inception$"):
        taste("KEYCODE_DPAD_DOWN", "KEYCODE_DPAD_DOWN")
        foto("film-inception-unten")
        zurueck()
    if schritt("film-avatar", r"^Avatar"):
        if finde(r"Fassung|Version|Qualitäten|Qualität"):
            schritt("film-avatar-fassung", r"Fassung|Version|Qualitäten|Qualität")
            zurueck()
        zurueck()

    schritt("serien", r"^(Serien|Shows)$", bereich="oben")
    if schritt("serie-breaking-bad", r"^Breaking Bad$"):
        taste("KEYCODE_DPAD_DOWN")
        foto("serie-breaking-bad-runter")
        schritt("serie-specials", r"^(Specials|Staffel 0|Season 0|Extras)$")
        schritt("serie-staffel-2", r"^(Staffel 2|Season 2)$")
        zurueck()

    if schritt("suche", r"^(Suchen?|Search)$", bereich="oben"):
        felder = textfelder()
        if felder:
            fokussiere_feld(felder[0])
            eingeben("Dark")
            time.sleep(2)
            tastatur_zu()
        foto("suche-dark")

    schritt("ich", r"^(Ich|Me)$", bereich="oben")
    taste("KEYCODE_DPAD_DOWN", "KEYCODE_DPAD_DOWN", "KEYCODE_DPAD_DOWN")
    foto("ich-runter")
    if suche_nach_unten(r"^(Konto löschen|Delete Account)$", 25):
        foto("ich-konto-loeschen")
    if suche_nach_unten(r"^(Server wechseln|Switch Server)$", 10) and waehle(r"^(Server wechseln|Switch Server)$"):
        time.sleep(3)
        zwei = bool(finde(r"Unterwegs|Away")) and bool(finde(r"Zu Hause|At home"))
        foto("serverliste", "" if zwei else "Serverliste ohne „Zu Hause“/„Unterwegs“", zwei)
        if waehle(r"Zu Hause|At home|10\.0\.2\.2"):
            k = warte(r"^(Startseite|Home)$|Weiterschauen|Continue Watching", 30)
            foto("serverliste-zurueck", "" if k else "nach der Serverliste keine Startseite", bool(k))
        sicherstellen()
        schritt("ich-wieder", r"^(Ich|Me)$", bereich="oben")
    if schritt("filmreihen", r"^(Filmreihen|Franchises)$"):
        schritt("filmreihe-dark-knight", r"Dark Knight Collection|Dark Knight")
        zurueck(2)

    schritt("startseite-fuer-wiedergabe", r"^(Startseite|Home)$", bereich="oben")
    if waehle(r"^Interstellar$"):
        time.sleep(2)
        foto("film-interstellar")
        if waehle(r"(Weiterschauen|Fortsetzen|Weiter bei|Ansehen|Abspielen|Play|Resume|Continue)"):
            time.sleep(8)
            foto("wiedergabe")
            # Gleich nach der Taste: Die Steuerung blendet sich nach 3,5
            # Sekunden aus — mit den Pausen von vorher stand sie auf keinem
            # Bild, und im Bericht stand trotzdem „ok".
            taste("KEYCODE_DPAD_CENTER", pause=0.3)
            # Nicht aus dem Aufbau von uiautomator: Der wartet auf Ruhe, bis
            # dahin ist die Steuerung wieder weg — im Bericht stand „nicht im
            # Bild", obwohl das Bild sie zeigt.
            da = steuerung_da()
            foto("wiedergabe-steuerung", sofort=True)
            BERICHT[-1]["ok"] = BERICHT[-1]["ok"] and da
            if not da:
                BERICHT[-1]["notiz"] = "Steuerung nicht im Bild"
            time.sleep(4)
            taste("KEYCODE_DPAD_RIGHT", pause=0.3)
            foto("wiedergabe-spulen", sofort=True)
            # Hoch aus der Zeitleiste: auf Bobcines Leiste (Ton, Untertitel,
            # Zahnrad) — nicht auf „Pause" von Media3. Das Foto eben dauerte
            # fast so lang, wie die Steuerung stehen bleibt: erst noch einmal
            # spulen, damit sie sicher steht und die Zeitleiste den Fokus hat.
            taste("KEYCODE_DPAD_RIGHT", pause=0.5)
            taste("KEYCODE_DPAD_UP", pause=1)
            f = fokussiert(aufbau())
            leiste = r"^(Untertitel|Subtitles|Tonspur|Audio track|Qualität|Quality|Nächste Folge|Next episode)$"
            foto("wiedergabe-spuren", f"Fokus: {f.beschriftung if f else 'keiner'}",
                 bool(f and re.search(leiste, f.beschriftung)))
            # Zurück: erst die Leiste zu (Steuerung bleibt), dann die
            # Steuerung weg — der Player bleibt offen; erst dann zu.
            # (Beide Drücke rasch hintereinander: die Steuerung blendet sich
            # nach 3,5 Sekunden ohnehin aus.)
            taste("KEYCODE_BACK", pause=0.8)
            taste("KEYCODE_BACK", pause=1)
            foto("wiedergabe-zurueck-2", "Leiste zu, Steuerung weg, Player noch offen",
                 finde(r"^(Startseite|Home|Abspielen|Weiterschauen|Play|Resume)$") is None)
            taste("KEYCODE_BACK", pause=1.5)
            time.sleep(2)
            foto("nach-wiedergabe", "zurück auf der Titelseite", finde(r"^Interstellar$|^Weiter bei|^Von vorn$") is not None)

    try:
        rundgang_tv_mehr()
    except Exception as e:  # noqa: BLE001 — der Bericht soll trotzdem entstehen
        print("Abbruch im zweiten Teil:", repr(e), flush=True)
        foto("abbruch-teil-2", repr(e), False)


ICH = r"^(Ich|Me)$"


def fokus_name() -> str:
    """Was gerade den Fokus hat — die eigene Beschriftung, sonst die der Kinder."""
    knoten = aufbau()
    f = fokussiert(knoten)
    if not f:
        return "keiner"
    return f.beschriftung or " ".join(k.beschriftung for k in knoten
                                      if k is not f and k.beschriftung and f.enthaelt(*k.mitte))[:80] or "ohne Namen"


def fokus_im_inhalt() -> bool:
    """Steht der Fokus unter der Leiste oben (und nicht auf einem Reiter)?"""
    f = fokussiert(aufbau())
    return bool(f) and f.y1 > HOEHE * 0.12


def tv_bereich(name: str, zeile: str, ueberschrift: str) -> bool:
    """Ein Bereich unter „Ich": öffnen, prüfen, dass er es ist — und dass der
    Fokus im Inhalt steht, nicht auf „Startseite" in der Leiste."""
    if not waehle(ICH, bereich="oben"):
        foto(name, "Reiter „Ich“ nicht gefunden", False)
        return False
    time.sleep(2)
    if not waehle(zeile):
        foto(name, f"nicht gefunden: {zeile}", False)
        return False
    time.sleep(3)
    offen = warte(ueberschrift, 8) is not None
    wo = fokus_name()
    drin = fokus_im_inhalt()
    foto(name, f"Fokus: {wo}" + ("" if offen else f" — falsche Seite, „{ueberschrift}“ fehlt")
         + ("" if drin else " — Fokus nicht im Inhalt"), offen and drin)
    return offen


def tv_knopf(name: str, muster: str, max_rechts: int = 9) -> bool:
    """Ein Knopf der Titelseite: Die Reihe läuft nach rechts aus dem Bild,
    was dort liegt, gibt es im Aufbau noch nicht. Also durchgehen."""
    for _ in range(max_rechts):
        if re.search(muster, fokus_name()):
            taste("KEYCODE_DPAD_CENTER", pause=1.5)
            foto(name)
            return True
        taste("KEYCODE_DPAD_RIGHT", pause=0.5)
    foto(name, f"nicht gefunden: {muster}", False)
    return False


def zur_leiste():
    """Zurück, bis die Leiste mit den Reitern wieder da ist."""
    for _ in range(5):
        sicherstellen()
        if finde(r"^(Serien|Shows)$", bereich="oben") and finde(r"^(Ich|Me)$"):
            return
        taste("KEYCODE_BACK", pause=1.5)


def rundgang_tv_mehr():
    """Was der Rundgang bisher ausliess: Raster mit Fokus, Merkliste, die
    Bereiche unter „Ich", Dialoge, die Felder des Players, leere und
    fehlerhafte Seiten, die Profilwahl."""
    zurueck()
    sicherstellen()

    # Startseite: weiter unten und ganz rechts in einer Reihe.
    if waehle(r"^(Startseite|Home)$", bereich="oben"):
        time.sleep(2)
        taste(*(["KEYCODE_DPAD_DOWN"] * 3), pause=0.7)
        taste(*(["KEYCODE_DPAD_RIGHT"] * 6), pause=0.5)
        foto("startseite-reihe-rechts", f"Fokus: {fokus_name()}")
        taste(*(["KEYCODE_DPAD_DOWN"] * 3), pause=0.7)
        foto("startseite-unten", f"Fokus: {fokus_name()}")

    # Raster: der Fokus auf einer Karte, links und ganz rechts.
    if waehle(r"^(Filme|Movies)$", bereich="oben"):
        time.sleep(2)
        taste(*(["KEYCODE_DPAD_DOWN"] * 4), pause=0.7)
        foto("filme-karte-fokus", f"Fokus: {fokus_name()}")
        taste(*(["KEYCODE_DPAD_RIGHT"] * 5), pause=0.5)
        foto("filme-karte-rechts", f"Fokus: {fokus_name()}")
        taste("KEYCODE_DPAD_DOWN", pause=0.8)
        foto("filme-zweite-zeile", f"Fokus: {fokus_name()}")

    # Titelseite: Bewerten, Zur Liste, eine Person.
    if waehle(r"^(Filme|Movies)$", bereich="oben") and waehle(r"^Inception$"):
        time.sleep(3)
        if tv_knopf("film-bewerten", r"^(Bewerten|Rate)$|^\d+/10"):
            zurueck()
            foto("film-knoepfe-rechts", f"Fokus: {fokus_name()}")
            taste(*(["KEYCODE_DPAD_LEFT"] * 7), pause=0.4)
        if waehle(r"^(Zur Liste|Add to List|Add to list)$"):
            time.sleep(2)
            foto("film-zur-liste")
            # Eine Liste mit diesem Film: Von dort geöffnet hat die Titelseite
            # drei Knöpfe mehr (siehe „listen" weiter unten).
            if waehle(r"^(Neue Liste|New Playlist|New List)…?$"):
                time.sleep(1.5)
                eingeben("Filmabend")
                tastatur_zu()
                waehle(r"^(Anlegen|Create)$")
                time.sleep(2)
            if finde(r"^Filmabend"):
                zurueck()
        if waehle(r"^Darsteller Eins$"):
            time.sleep(3)
            foto("person", "", finde(r"Darsteller Eins") is not None)
            zurueck()
        taste(*(["KEYCODE_DPAD_DOWN"] * 5), pause=0.7)
        foto("film-ganz-unten", f"Fokus: {fokus_name()}")
        zurueck()
    sicherstellen()

    # Merkliste und „Gesehen".
    if schritt("merkliste", r"^(Merkliste|Watchlist)$", bereich="oben"):
        if waehle(r"^(Gesehen|Watched)$"):
            time.sleep(2.5)
            foto("merkliste-gesehen")

    # Die Bereiche unter „Ich" — und zurück auf ihre Zeile.
    if tv_bereich("neuigkeiten", r"^(Neuigkeiten|News|What.s New)$", r"^(Neuigkeiten|News|What.s New)$"):
        taste("KEYCODE_DPAD_DOWN", pause=0.8)
        foto("neuigkeiten-zeile", f"Fokus: {fokus_name()}")
        zurueck()
        time.sleep(1.5)
        foto("ich-nach-neuigkeiten", f"Fokus: {fokus_name()}", re.search(r"Neuigkeiten|News", fokus_name()) is not None)
    if tv_bereich("wuensche", r"^(Wünsche|Requests|Wishes)$", r"^(Wünsche|Requests|Wishes)$"):
        taste("KEYCODE_DPAD_DOWN", pause=0.7)
        foto("wuensche-meine", f"Fokus: {fokus_name()}")
        taste("KEYCODE_DPAD_CENTER", pause=1.5)
        frage = finde(r"^(Abbrechen|Cancel)$") is not None
        foto("wuensche-loeschen-frage", "" if frage else "keine Rückfrage", frage)
        if frage:
            zurueck()
        taste(*(["KEYCODE_DPAD_DOWN"] * 6), pause=0.5)
        foto("wuensche-von-allen", f"Fokus: {fokus_name()}")
        zurueck()
        time.sleep(1.5)
    # Tippen: die Vorschläge unter dem Feld, dann einen davon wünschen.
    if tv_bereich("wuensche-wieder", r"^(Wünsche|Requests|Wishes)$", r"^(Wünsche|Requests|Wishes)$"):
        felder = textfelder()
        if felder:
            fokussiere_feld(felder[0])
            eingeben("Dune")
            time.sleep(3)
            tastatur_zu()
            foto("wuensche-getippt", f"Fokus: {fokus_name()}")
            fokussiere(r"^Dune: Part Two$")
            da = finde(r"^Dune: Part Two$") is not None
            foto("wuensche-vorschlaege", f"Fokus: {fokus_name()}", da)
            if da and waehle(r"^Dune: Part Two$"):
                time.sleep(2.5)
                foto("wuensche-gewuenscht", "", finde(r"an den Besitzer geschickt|sent to the owner") is not None)
        zurueck()
        time.sleep(1.5)
    if tv_bereich("favoriten", r"^(Favoriten|Favorites|Favourites)$", r"^(Favoriten|Favorites|Favourites)$"):
        zurueck()
    if tv_bereich("listen", r"^(Listen|Playlists|Lists)$", r"^(Listen|Playlists|Lists)$"):
        if waehle(r"^(Neue Liste|New Playlist|New List)$"):
            time.sleep(1.5)
            tastatur_zu()
            foto("liste-neu-dialog")
            zurueck()
        if waehle(r"^Filmabend$"):
            time.sleep(2.5)
            foto("liste-offen", f"Fokus: {fokus_name()}")
            da = fokussiere(r"^Inception$")
            foto("liste-karte-fokus", f"Fokus: {fokus_name()}", bool(da))
            if waehle(r"^Inception$"):
                time.sleep(3)
                foto("liste-film", f"Fokus: {fokus_name()}", finde(r"^(Aus der Liste nehmen|Remove from Playlist|Remove from List)$") is not None)
                zurueck()
            zurueck()
        zurueck()

    # Die Einstellungen der Reihe nach, mit zwei Dialogen.
    if waehle(ICH, bereich="oben"):
        time.sleep(2)
        for n in range(1, 6):
            taste(*(["KEYCODE_DPAD_DOWN"] * 7), pause=0.45)
            foto(f"ich-einstellungen-{n}", f"Fokus: {fokus_name()}")
        # Unten auf der Seite: die Drittsoftware, solange man schon da ist.
        if waehle(r"^(Lizenzen der Drittsoftware|Third-Party Licenses|Third-party licences|Third-Party Licences)$"):
            time.sleep(2)
            foto("ich-drittsoftware")
            zurueck()
    if waehle(ICH, bereich="oben"):
        time.sleep(1.5)
        if suche_nach_unten(r"^(Tonsprache|Audio Language|Audio language)$", 20) and waehle(r"^(Tonsprache|Audio Language|Audio language)$"):
            time.sleep(1.5)
            foto("ich-tonsprache")
            zurueck()
        if waehle(r"^(PIN oder Passwort festlegen|PIN ändern|Passwort ändern|Change Password|Change PIN|Set PIN or Password)$"):
            time.sleep(1.5)
            tastatur_zu()
            foto("ich-profil-schuetzen")
            zurueck()

    # Suche: „Sitzung beitreten" und eine Suche ohne Treffer.
    if waehle(r"^(Suchen|Suche|Search)$", bereich="oben"):
        time.sleep(2)
        tastatur_zu()
        if waehle(r"^(Sitzung beitreten|Join Session|Join session)$"):
            time.sleep(1.5)
            foto("sitzung-beitreten", f"Fokus: {fokus_name()}")
            zurueck()
        felder = textfelder()
        if felder:
            fokussiere_feld(felder[0])
            eingeben("Zzyzx")
            time.sleep(3)
            tastatur_zu()
            foto("suche-nichts-gefunden")

    # Player bei einer Folge: Zeitleiste und die Felder darüber.
    sicherstellen()
    if waehle(r"^(Serien|Shows)$", bereich="oben") and waehle(r"^Breaking Bad$"):
        time.sleep(3)
        if waehle(r"^(Weiterschauen|Fortsetzen|Weiter mit.*|Weiter bei.*|Ansehen|Abspielen|Play|Resume.*|Continue.*)$"):
            time.sleep(6)
            # Die Testfolgen sind kurz: „Als Nächstes" steht gleich da.
            if warte(r"^(Als Nächstes|Up Next|Up next|Next up)", 12):
                foto("player-als-naechstes", f"Fokus: {fokus_name()}")
                fokussiere(r"^(Abbrechen|Cancel)$", 4)
                taste("KEYCODE_DPAD_CENTER", pause=1)
            # Ab hier blind: Solange die Steuerung steht, kommt der
            # Bildschirm nie zur Ruhe, und uiautomator liefert keinen Aufbau.
            # Was die Schritte zeigen, sagt nur das Bild.
            taste("KEYCODE_DPAD_CENTER", pause=0.8)
            taste("KEYCODE_DPAD_CENTER", pause=1)
            foto_blind("player-zeitleiste")
            taste("KEYCODE_DPAD_UP", pause=1)
            foto_blind("player-knoepfe")
            for n, was in enumerate(["folgen", "untertitel", "ton", "qualitaet", "gemeinsam"], 1):
                taste(*(["KEYCODE_DPAD_RIGHT"] * n), pause=0.4)
                foto_blind(f"player-{was}-knopf")
                taste("KEYCODE_DPAD_CENTER", pause=2)
                foto_blind(f"player-{was}")
                if was == "gemeinsam":
                    taste("KEYCODE_DPAD_CENTER", pause=4)
                    foto_blind("player-gemeinsam-code")
                    # „Zurück", daneben „Sitzung beenden".
                    taste("KEYCODE_DPAD_RIGHT", "KEYCODE_DPAD_CENTER", pause=1)
                    break
                taste("KEYCODE_BACK", pause=1.2)
                taste("KEYCODE_DPAD_UP", pause=0.8)
    zur_leiste()

    # Zuletzt: Profil wechseln — die Profilwahl mit zwei Profilen, dann Nina
    # (ohne PIN), bei der die Wünsche unter „Von allen" nicht stehen.
    if waehle(ICH, bereich="oben"):
        time.sleep(2)
        if waehle(r"^(Profil wechseln|Switch Profile|Switch profile)$"):
            time.sleep(4)
            foto("profilwahl", f"Fokus: {fokus_name()}", finde(r"^Nina$") is not None)
            # Ein Profil mit PIN: die Abfrage, dann eine falsche PIN.
            if waehle(r"^Leo$"):
                time.sleep(2)
                foto("profil-pin", "", bool(textfelder()))
                felder = textfelder()
                if felder:
                    fokussiere_feld(felder[0])
                    eingeben("1111")
                    foto("profil-pin-tastatur")
                    tastatur_zu()
                    waehle(r"^(Weiter|Continue)$")
                    time.sleep(2)
                    foto("profil-pin-falsch")
                zurueck()
                time.sleep(2)
            if waehle(r"^Nina$"):
                k = warte(r"^(Startseite|Home)$|Weiterschauen|Continue Watching|Für dich|For You", 30)
                time.sleep(3)
                foto("nina-startseite", "" if k else "keine Startseite", bool(k))
                if tv_bereich("nina-wuensche", r"^(Wünsche|Requests|Wishes)$", r"^(Wünsche|Requests|Wishes)$"):
                    taste(*(["KEYCODE_DPAD_DOWN"] * 3), pause=0.7)
                    foto("nina-wuensche-liste", f"Fokus: {fokus_name()}")

    # Ganz zuletzt, der Server kommt nicht wieder: Was zeigt eine Seite, die
    # nicht laden kann, und was der Start der App? (Der Flugmodus trennt den
    # Emulator nicht vom Rechner — also den Testserver anhalten.)
    subprocess.run(["pkill", "-f", "bobcine-linux"], check=False)
    time.sleep(2)
    zur_leiste()
    if waehle(r"^(Filme|Movies)$", bereich="oben"):
        time.sleep(1)
        waehle(r"^(Bewertung|Rating)$")
        time.sleep(6)
        foto("fehler-raster", f"Fokus: {fokus_name()}",
             finde(r"Nochmal versuchen|Try again|Try Again|nicht erreichbar|not reachable|unreachable") is not None)
    sh(f"am force-stop {PAKET}")
    # Erst den Startbildschirm fertig werden lassen — er drängte sich sonst vor.
    time.sleep(8)
    app_starten()
    sicherstellen()
    time.sleep(15)
    foto("fehler-beim-start", f"Fokus: {fokus_name()}")


def strictmode(zeilen: list[str]) -> list[tuple[int, str, list[str]]]:
    """Die Meldungen von StrictMode, je Stelle in Bobcine einmal: wie oft,
    welche Art, und die ersten Zeilen aus dem eigenen Code."""
    funde: dict[tuple[str, str], list] = {}
    # Nur die eigene App: Auch das System und Googles Dienste melden sich so.
    eigen = {m.group(1) for z in zeilen if (m := re.search(r"Start proc (\d+):" + re.escape(PAKET) + "/", z))}
    zeilen = [z for z in zeilen if (m := re.search(r"StrictMode\(\s*(\d+)\)", z)) and m.group(1) in eigen]
    i = 0
    while i < len(zeilen):
        m = re.search(r"StrictMode.*?(\w+(?:Violation|Exception))", zeilen[i])
        if not m or "\tat " in zeilen[i]:
            i += 1
            continue
        art, eigene, alle = m.group(1), [], []
        dauer = re.search(r"duration=(\d+)", zeilen[i])
        i += 1
        while i < len(zeilen) and "StrictMode" in zeilen[i] and re.search(r"\tat |Caused by", zeilen[i]):
            alle.append(zeilen[i].split("at ", 1)[-1].strip())
            if "org.bobcine" in zeilen[i]:
                eigene.append(alle[-1])
            i += 1
        k = (art, eigene[0] if eigene else "(aus einer Bibliothek) " + next((x for x in alle if not re.match(r"android\.os|libcore|java\.", x)), "?"))
        f = funde.setdefault(k, [0, 0, eigene[:6] or alle[:14]])
        f[0] += 1
        f[1] = max(f[1], int(dauer.group(1)) if dauer else 0)
    return sorted(((n, f"{a} · {wo} · längstens {ms} ms", e) for (a, wo), (n, ms, e) in funde.items()), key=lambda x: -x[0])


def main():
    global BREITE, HOEHE, API
    API = int(sh("getprop ro.build.version.sdk").strip() or 34)
    BREITE, HOEHE = (1600, 2560) if TABLET else bildschirm()
    print(f"Bildschirm {BREITE}x{HOEHE}, Paket {PAKET}, Server {SERVER}", flush=True)
    # „Pixel Launcher isn't responding": Der Startbildschirm des Emulators
    # hängt gern, vor allem nach einer anderen Bildschirmgrösse. Ohne diese
    # Einstellung legte sich sein Dialog über jedes Foto.
    sh("settings put global hide_error_dialogs 1")
    # Ohne Animationen bleibt der Bildschirmaufbau ruhig genug zum Lesen.
    for k in ("window_animation_scale", "transition_animation_scale", "animator_duration_scale"):
        sh(f"settings put global {k} 0")
    # Den Hinweis „Viewing full screen" im Player gleich als gelesen markieren.
    sh("settings put secure immersive_mode_confirmations confirmed")
    if RUNDGANG in ("faelle", "ohneserver"):
        # Startet adbd neu — darum vor dem Mitschreiben, sonst reisst es ab.
        print("   root:", adb("root").strip(), flush=True)
        time.sleep(3)
        adb("wait-for-device")
    # Mitschreiben statt am Ende auslesen: Der Ringpuffer fasst keine Stunde.
    adb("logcat", "-c")
    mitschrift = open(os.path.join(AUS, "logcat-voll.txt"), "wb")
    schreiber = subprocess.Popen(["adb", "logcat", "-v", "time"], stdout=mitschrift, stderr=subprocess.DEVNULL)
    sh(f"am force-stop {PAKET}")
    sh(f"monkey -p {PAKET} -c android.intent.category.{'LEANBACK_LAUNCHER' if TV else 'LAUNCHER'} 1")
    time.sleep(6)
    if TABLET:
        # Erst jetzt, mit der App vorn (der Startbildschirm verträgt den
        # Wechsel im Vordergrund schlecht) — und vor der Anmeldung: Neu
        # gestartet meldet sich die App als Tablet an.
        sh("wm size 1600x2560"); sh("wm density 320"); time.sleep(6)
        sh(f"am force-stop {PAKET}")
        app_starten()
    dialoge_weg()
    try:
        if RUNDGANG == "einladung":
            sys.modules["android_rundgang"] = sys.modules["__main__"]
            import android_einladung
            android_einladung.rundgang()
        elif RUNDGANG in ("faelle", "ohneserver"):
            # Dieses Skript läuft als __main__; die Fälle sollen dasselbe
            # Modul benutzen, nicht eine zweite Kopie mit eigenem Bericht.
            sys.modules["android_rundgang"] = sys.modules["__main__"]
            import android_faelle
            android_faelle.rundgang()
        elif anmelden():
            rundgang_tv() if TV else rundgang_tablet() if TABLET else rundgang_handy()
    except Exception as e:  # noqa: BLE001 — der Bericht soll trotzdem entstehen
        print("Abbruch:", repr(e), flush=True)
        foto("abbruch", repr(e), False)
    finally:
        time.sleep(2)
        schreiber.terminate()
        mitschrift.close()
        with open(os.path.join(AUS, "logcat-voll.txt"), encoding="utf-8", errors="replace") as f:
            log = f.read()
        rx = re.compile(r"FATAL|AndroidRuntime|ANR in|bobcine|bobine|lumen|" + re.escape(PAKET), re.I)
        with open(os.path.join(AUS, "logcat.txt"), "w", encoding="utf-8") as f:
            f.writelines(z + "\n" for z in log.splitlines() if rx.search(z))
        # Nur die eigenen: im Emulator stürzt auch mal der Launcher ab.
        zeilen = log.splitlines()
        absturz = []
        for i, z in enumerate(zeilen):
            if ("ANR in" in z and PAKET in z) or ("FATAL EXCEPTION" in z
                                                 and any(PAKET in n for n in zeilen[i:i + 4])):
                absturz.extend(zeilen[i:i + 12])
        streng = strictmode(zeilen)
        with open(os.path.join(AUS, "strictmode.txt"), "w", encoding="utf-8") as f:
            for n, was, wo in streng:
                f.write(f"{n:5d}x {was}\n" + "".join(f"         {z}\n" for z in wo))
        with open(os.path.join(AUS, "bericht.json"), "w", encoding="utf-8") as f:
            json.dump({"art": ART, "schritte": BERICHT, "abstuerze": absturz,
                       "strictmode": [[n, was] for n, was, _ in streng]}, f,
                      ensure_ascii=False, indent=1)
        print(f"{len(BERICHT)} Fotos, {sum(1 for b in BERICHT if not b['ok'])} Schritte ohne Ziel, "
              f"{len(absturz)} Abstürze, {sum(b.get('ohneNamen', 0) for b in BERICHT)}-mal Antippbares ohne Namen",
              flush=True)


if __name__ == "__main__":
    main()
