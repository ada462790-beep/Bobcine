#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren
#
# Veröffentlicht unter der GNU Affero General Public License v3.0.
# Der vollständige Text steht in der Datei LICENSE.
# SPDX-License-Identifier: AGPL-3.0-only
"""Baut das Bobcine-Logo („runde Filmspule") und verteilt es ins Repository.

    python3 tools/symbol_bauen.py            nur Dateien ersetzen, die es gibt
    python3 tools/symbol_bauen.py --alle     auch fehlende anlegen

Gezeichnet wird in tools/logo/logo_bauen.py (Geometrie und Farben dort,
gerendert mit rsvg-convert; die Wortmarke braucht fontTools und Inter
Display). Dieses Skript ruft es in einen Zwischenordner auf und kopiert die
Ergebnisse dorthin, wo Web-App, Windows-App, Apple- und Android-Apps und die
Doku sie erwarten.

Ohne --alle wird nur ersetzt, was im Repository schon liegt: Wer sich in
einer App für die Vektor- statt der PNG-Symbole entschieden und die PNGs
gelöscht hat, bekommt sie so nicht zurück. (Früher zeichnete dieses Skript
das Lumen-Symbol selbst; das gibt es nicht mehr.)
"""

import pathlib
import shutil
import subprocess
import sys
import tempfile

from PIL import Image

WURZEL = pathlib.Path(__file__).resolve().parent.parent
ALLE = "--alle" in sys.argv


def erster(*kandidaten):
    """Der erste vorhandene Ordner — Apple-Ordner hiessen früher Bobine…, davor Lumen…"""
    for k in kandidaten:
        if k.exists():
            return k
    return kandidaten[0]


def kopiere(von: pathlib.Path, nach: pathlib.Path, zaehler: list):
    if not von.exists():
        return
    if not nach.exists() and not ALLE:
        return
    nach.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(von, nach)
    zaehler.append(nach)


def ordner_kopieren(von: pathlib.Path, nach: pathlib.Path, zaehler: list):
    if not von.is_dir():
        return
    for d in sorted(von.rglob("*")):
        if d.is_file():
            kopiere(d, nach / d.relative_to(von), zaehler)


def main():
    erledigt: list = []
    with tempfile.TemporaryDirectory() as tmp:
        aus = pathlib.Path(tmp)
        subprocess.run([sys.executable, str(WURZEL / "tools/logo/logo_bauen.py"), str(aus)], check=True)

        # Doku: Wortmarken für die README, PNG für die PDF-Anleitung.
        for n in ("bobcine-wortmarke.svg", "bobcine-wortmarke-dunkel.svg"):
            kopiere(aus / n, WURZEL / "docs" / n, erledigt)
        marke = WURZEL / "docs/anleitung/bobcine-wortmarke.png"
        if marke.exists() or ALLE:
            subprocess.run(["rsvg-convert", "-h", "240", str(aus / "bobcine-wortmarke.svg"), "-o", str(marke)], check=True)
            erledigt.append(marke)

        # Web-App
        ordner_kopieren(aus / "web", WURZEL / "server/cmd/bobcine/web", erledigt)

        # Windows: das grosse Symbol, und die eigens gezeichneten kleinen
        # Grössen aus dem ICO (werkzeuge/ressourcen nimmt sie statt
        # verkleinerter).
        seite = WURZEL / "desktop/windows/seite"
        kopiere(aus / "windows/symbol.png", seite / "symbol.png", erledigt)
        for g in (16, 20, 24):
            ziel = seite / f"symbol-{g}.png"
            if ziel.exists() or ALLE:
                ico = Image.open(aus / "windows/bobcine.ico")
                ico.size = (g, g)
                ico.load()
                ico.convert("RGBA").save(ziel, optimize=True)
                erledigt.append(ziel)

        # Apple
        apple = WURZEL / "apple"
        app = erster(apple / "Bobcine", apple / "Bobine", apple / "Lumen") / "Assets.xcassets/AppIcon.appiconset"
        ordner_kopieren(aus / "apple/AppIcon.appiconset", app, erledigt)
        tv = erster(apple / "BobcineTV", apple / "BobineTV", apple / "LumenTV") / "Assets.xcassets/App Icon & Top Shelf Image.brandassets"
        ordner_kopieren(aus / "apple/tvOS", tv, erledigt)

        # Android: Handy und Fernseher
        for modul in ("app", "tv"):
            ordner_kopieren(aus / "android/res", WURZEL / "android" / modul / "src/main/res", erledigt)
        kopiere(aus / "android/symbol-512.png", WURZEL / "android/symbol-512.png", erledigt)

    for p in erledigt:
        print("  ", p.relative_to(WURZEL))
    print(f"{len(erledigt)} Dateien geschrieben.")


if __name__ == "__main__":
    main()
