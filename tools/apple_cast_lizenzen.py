#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Schreibt die Open-Source-Hinweise des Google Cast iOS SDK als Text.

Das SDK bringt sie im Ordner OpenSourceLicenses des XCFramework-Archivs mit
(oss_licenses_index.plist: Name, Versatz, Länge; oss_licenses.bin: die Texte
hintereinander). In die App kommt der Ordner nicht von selbst — darum liegt
der Text als apple/Lizenzen/GoogleCast-OpenSource.txt im Bündel und erscheint
unter Einstellungen › Über › Lizenzen der Drittsoftware.

    python3 tools/apple_cast_lizenzen.py GoogleCastSDK-ios-4.8.6_dynamic.zip

Das Archiv kommt von dl.google.com (Adresse im Package.swift des Pakets
google-cast-ios-sdk). Nach einem neuen SDK in project.yml: neu erzeugen.
"""

import pathlib
import plistlib
import re
import sys
import zipfile

ZIEL = pathlib.Path(__file__).resolve().parent.parent / "apple/Lizenzen/GoogleCast-OpenSource.txt"


def main() -> int:
    if len(sys.argv) != 2:
        print(__doc__)
        return 2
    archiv = zipfile.ZipFile(sys.argv[1])
    namen = archiv.namelist()
    index = next(n for n in namen if n.endswith("OpenSourceLicenses/oss_licenses_index.plist"))
    daten = next(n for n in namen if n.endswith("OpenSourceLicenses/oss_licenses.bin"))
    fassung = re.search(r"ios-([0-9.]+)_", index)
    eintraege = plistlib.loads(archiv.read(index))
    roh = archiv.read(daten)
    teile = [f"Google Cast iOS SDK {fassung.group(1) if fassung else ''}".strip()
             + " — Open-Source-Bestandteile / open-source components", ""]
    for e in sorted(eintraege, key=lambda e: e["name"].lower()):
        text = roh[e["offset"]:e["offset"] + e["size"]].decode("utf-8", "replace").strip()
        teile += ["=" * 72, e["name"], "=" * 72, "", text, ""]
    ZIEL.write_text("\n".join(teile).rstrip() + "\n", encoding="utf-8")
    print(f"{ZIEL}: {len(eintraege)} Bestandteile")
    return 0


if __name__ == "__main__":
    sys.exit(main())
