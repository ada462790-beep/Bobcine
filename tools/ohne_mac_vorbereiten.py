#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Bereitet die iPhone-App für den Bau ohne Mac vor (xtool unter Linux/WSL).

Xcode erledigt beim Bauen zwei Dinge, die es unter Linux nicht gibt:

  1. Es übersetzt die String-Kataloge (*.xcstrings) in die Dateien, die
     iOS zur Laufzeit liest: <sprache>.lproj/Localizable.strings und, für
     Mehrzahlformen, Localizable.stringsdict.
  2. Es schreibt die Info.plist aus project.yml.
  3. Es übersetzt den Bildkatalog; hier nur das TMDb-Logo (SVG → PNG), das
     Symbol nimmt xtool.yml direkt als PNG.

Dieses Skript macht beides nach. Es fasst den Code nicht an; alles, was es
erzeugt, liegt in Ordnern, die Git nicht sieht:

  apple/OhneMac/erzeugt/                         Info.plist, Texte der App
  apple/BobcineKit/Sources/BobcineKit/Uebersetzt/  Texte von BobcineKit

Aufruf vom Projektstamm (das macht apple/OhneMac/bauen.sh von selbst):

    python3 tools/ohne_mac_vorbereiten.py
"""

from __future__ import annotations

import json
import plistlib
import re
import shutil
import subprocess
import sys
from pathlib import Path

STAMM = Path(__file__).resolve().parent.parent
APPLE = STAMM / "apple"
ZIEL_APP = APPLE / "OhneMac" / "erzeugt"
ZIEL_KIT = APPLE / "BobcineKit" / "Sources" / "BobcineKit" / "Uebersetzt"

# Platzhalter wie %@, %lld, %1$@, %.1f — aber nicht %%.
PLATZHALTER = re.compile(
    r"%(?:(\d+)\$)?([-+ #0]*\d*(?:\.\d+)?)(hh|h|ll|l|q|z|t|j|L)?([@dDuUxXoOfFeEgGcCsSpaAi])"
)
ZAHLEN = set("dDuUxXoOi")


def platzhalter(text: str) -> list[re.Match]:
    """Alle Platzhalter, ohne die in „%%“."""
    gefunden = []
    i = 0
    while i < len(text):
        if text[i] != "%":
            i += 1
            continue
        if text.startswith("%%", i):
            i += 2
            continue
        m = PLATZHALTER.match(text, i)
        if m:
            gefunden.append(m)
            i = m.end()
        else:
            i += 1
    return gefunden


def mit_positionen(text: str) -> str:
    """%@ und %lld zu %1$@ und %2$lld — nötig, sobald in einer Mehrzahlform
    mehr als ein Platzhalter steht."""
    teile, letzte, zaehler = [], 0, 0
    for m in platzhalter(text):
        zaehler += 1
        nummer = m.group(1) or str(zaehler)
        teile.append(text[letzte:m.start()])
        teile.append(f"%{nummer}${m.group(2)}{m.group(3) or ''}{m.group(4)}")
        letzte = m.end()
    teile.append(text[letzte:])
    return "".join(teile)


def mehrzahl_eintrag(schluessel: str, formen: dict[str, str]) -> dict:
    """Ein Eintrag für Localizable.stringsdict, so wie Xcode ihn aus einer
    Mehrzahl-Variante im Katalog macht."""
    vorlage = next(iter(formen.values()))
    stellen = platzhalter(vorlage) or platzhalter(schluessel)
    zahl_nr, zahl_typ = 1, "lld"
    for nr, m in enumerate(stellen, start=1):
        if m.group(4) in ZAHLEN:
            zahl_nr = int(m.group(1) or nr)
            zahl_typ = (m.group(3) or "") + m.group(4)
            break
    regel = {
        "NSStringFormatSpecTypeKey": "NSStringPluralRuleType",
        "NSStringFormatValueTypeKey": zahl_typ,
    }
    for form, text in formen.items():
        regel[form] = mit_positionen(text)
    return {
        "NSStringLocalizedFormatKey": f"%{zahl_nr}$#@anzahl@",
        "anzahl": regel,
    }


def katalog_umsetzen(katalog: Path, tabelle: str, ziel: Path, sprachen: list[str]) -> int:
    daten = json.loads(katalog.read_text(encoding="utf-8"))
    einfach: dict[str, dict[str, str]] = {s: {} for s in sprachen}
    mehrzahl: dict[str, dict[str, dict]] = {s: {} for s in sprachen}

    for schluessel, eintrag in daten.get("strings", {}).items():
        for sprache, lok in eintrag.get("localizations", {}).items():
            if sprache not in einfach:
                continue
            if "stringUnit" in lok:
                wert = lok["stringUnit"].get("value")
                if wert is not None:
                    einfach[sprache][schluessel] = wert
            elif "plural" in lok.get("variations", {}):
                formen = {
                    form: v["stringUnit"]["value"]
                    for form, v in lok["variations"]["plural"].items()
                    if "stringUnit" in v
                }
                if formen:
                    mehrzahl[sprache][schluessel] = mehrzahl_eintrag(schluessel, formen)

    anzahl = 0
    for sprache in sprachen:
        ordner = ziel / f"{sprache}.lproj"
        ordner.mkdir(parents=True, exist_ok=True)
        # iOS liest .strings auch als Property-List — so gibt es keine
        # Fallstricke mit Anführungszeichen und Zeilenumbrüchen.
        with open(ordner / f"{tabelle}.strings", "wb") as f:
            plistlib.dump(einfach[sprache], f, sort_keys=True)
        if mehrzahl[sprache]:
            with open(ordner / f"{tabelle}.stringsdict", "wb") as f:
                plistlib.dump(mehrzahl[sprache], f, sort_keys=True)
        anzahl += len(einfach[sprache]) + len(mehrzahl[sprache])
    return anzahl


def projekt_lesen() -> dict:
    try:
        import yaml  # type: ignore
    except ImportError:
        sys.exit("PyYAML fehlt: sudo apt-get install python3-yaml")
    return yaml.safe_load((APPLE / "project.yml").read_text(encoding="utf-8"))


def info_plist_schreiben(projekt: dict, ziel: Path) -> list[str]:
    ziel_app = projekt["targets"]["Bobcine"]
    info = dict(ziel_app["info"]["properties"])
    einstellungen = projekt.get("settings", {}).get("base", {})
    info["CFBundleShortVersionString"] = str(einstellungen.get("MARKETING_VERSION", "0.1.0"))
    info["CFBundleVersion"] = str(einstellungen.get("CURRENT_PROJECT_VERSION", "1"))
    # Nur für den Mac App Store; auf dem iPhone ohne Wirkung.
    info.pop("LSApplicationCategoryType", None)
    ziel.mkdir(parents=True, exist_ok=True)
    with open(ziel / "Info.plist", "wb") as f:
        plistlib.dump(info, f, sort_keys=True)
    return list(info.get("CFBundleLocalizations", ["en"]))


def tmdb_logo(ziel: Path) -> None:
    """Image("TMDb") findet ohne Bildkatalog eine lose TMDb.png im Bündel.
    Gross genug für jede Bildschirmdichte; die Ansicht skaliert sie selbst."""
    svg = APPLE / "Bobcine" / "Assets.xcassets" / "TMDb.imageset" / "tmdb.svg"
    if shutil.which("rsvg-convert") is None:
        sys.exit("rsvg-convert fehlt: sudo apt-get install librsvg2-bin")
    subprocess.run(["rsvg-convert", "-h", "108", str(svg), "-o", str(ziel / "TMDb.png")], check=True)


def main() -> None:
    for alt in (ZIEL_APP, ZIEL_KIT):
        if alt.exists():
            shutil.rmtree(alt)

    projekt = projekt_lesen()
    sprachen = info_plist_schreiben(projekt, ZIEL_APP)
    tmdb_logo(ZIEL_APP)

    n = katalog_umsetzen(APPLE / "Sprache" / "Localizable.xcstrings", "Localizable", ZIEL_APP, sprachen)
    n += katalog_umsetzen(APPLE / "Sprache" / "InfoPlist.xcstrings", "InfoPlist", ZIEL_APP, sprachen)
    k = katalog_umsetzen(
        APPLE / "BobcineKit" / "Sources" / "BobcineKit" / "Resources" / "Localizable.xcstrings",
        "Localizable", ZIEL_KIT, sprachen,
    )
    print(f"Info.plist geschrieben, {n} Texte App, {k} Texte BobcineKit, Sprachen: {', '.join(sprachen)}")


if __name__ == "__main__":
    main()
