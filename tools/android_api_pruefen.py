# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#!/usr/bin/env python3
"""Ruft bobcine-core etwas auf, das es auf alten Androiden nicht gibt?

Lint prüft das für die Apps, nicht aber für bobcine-core: Das ist reines
Kotlin für die JVM und läuft beim Übersetzen gegen ein Java, das alles kann.
So rief der Kern URLEncoder.encode(String, Charset) auf — die gibt es erst
seit Android 13, und auf Android 8 bis 12 stürzte die App gleich nach der
Anmeldung ab. Hier wird jeder Verweis in den übersetzten Klassen mit dem
Verzeichnis des Android-SDK (api-versions.xml) verglichen.

    python3 tools/android_api_pruefen.py [api-versions.xml]

Vorher übersetzen: gradle :bobcine-core:compileKotlin
"""
import glob
import os
import re
import struct
import sys
import xml.etree.ElementTree as ET

WURZEL = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
KLASSEN = [os.path.join(WURZEL, "android/bobcine-core/build/classes/kotlin/main")]

# Was die Entzuckerung (desugar_jdk_libs) auf alte Androiden mitbringt.
MITGEBRACHT = ("java/time/", "java/util/stream/", "java/util/function/",
               # Setzt D8 beim Übersetzen in gewöhnlichen Code um.
               "java/lang/invoke/LambdaMetafactory", "java/lang/invoke/StringConcatFactory")


def verweise(pfad):
    """Alle Methoden, Felder und Klassen, die eine .class-Datei nennt."""
    b = open(pfad, "rb").read()
    if b[:4] != b"\xca\xfe\xba\xbe":
        return []
    n, i, pool = struct.unpack(">H", b[8:10])[0], 10, {}
    k = 1
    while k < n:
        t = b[i]
        if t == 1:
            l = struct.unpack(">H", b[i + 1:i + 3])[0]
            pool[k] = (t, b[i + 3:i + 3 + l].decode("utf-8", "replace"))
            i += 3 + l
        elif t in (3, 4, 9, 10, 11, 12, 17, 18):
            pool[k] = (t, *struct.unpack(">HH", b[i + 1:i + 5]))
            i += 5
        elif t in (5, 6):
            i += 9
            k += 1
        elif t in (7, 8, 16, 19, 20):
            pool[k] = (t, struct.unpack(">H", b[i + 1:i + 3])[0])
            i += 3
        elif t == 15:
            i += 4
        else:
            raise SystemExit(f"{pfad}: unbekannter Eintrag {t}")
        k += 1
    aus = []
    for e in pool.values():
        if e[0] == 7:
            aus.append((pool[e[1]][1], None))
        elif e[0] in (9, 10, 11):
            klasse = pool[pool[e[1]][1]][1]
            name, art = (pool[x][1] for x in pool[e[2]][1:])
            aus.append((klasse, name if e[0] == 9 else name + art))
    return aus


def verzeichnis(pfad):
    aus = {}
    for k in ET.parse(pfad).getroot().iter("class"):
        seit = int(str(k.get("since", "1")).split(".")[0])
        aus[k.get("name")] = {
            "seit": seit,
            "oben": [o.get("name") for o in k if o.tag in ("extends", "implements")],
            "teile": {t.get("name"): int(str(t.get("since", seit)).split(".")[0]) for t in k if t.tag in ("method", "field")},
        }
    return aus


def seit(klassen, klasse, teil):
    """Ab welcher API es das gibt; None, wenn das SDK es gar nicht kennt."""
    k = klassen.get(klasse)
    if k is None:
        return None
    if teil is None:
        return k["seit"]
    funde = [k["teile"][teil]] if teil in k["teile"] else []
    funde += [s for s in (seit(klassen, o, teil) for o in k["oben"]) if s is not None]
    return max(k["seit"], min(funde)) if funde else None


def main():
    minsdk = int(re.search(r"minSdk\s*=\s*(\d+)", open(os.path.join(WURZEL, "android/app/build.gradle.kts")).read()).group(1))
    if len(sys.argv) > 1:
        xml = sys.argv[1]
    else:
        sdk = os.environ.get("ANDROID_HOME", "")
        lokal = os.path.join(WURZEL, "android/local.properties")
        if os.path.exists(lokal):
            m = re.search(r"^sdk\.dir=(.+)$", open(lokal).read(), re.M)
            sdk = m.group(1).strip() if m else sdk
        xml = max(glob.glob(os.path.join(sdk, "platforms/*/data/api-versions.xml")), default="", key=os.path.getmtime)
    if not xml or not os.path.exists(xml):
        raise SystemExit("api-versions.xml nicht gefunden — ANDROID_HOME setzen oder den Pfad angeben.")
    klassen = verzeichnis(xml)
    dateien = [f for o in KLASSEN for f in glob.glob(o + "/**/*.class", recursive=True)]
    if not dateien:
        raise SystemExit("Keine übersetzten Klassen — zuerst: gradle :bobcine-core:compileKotlin")
    fehler, gezaehlt = {}, 0
    for f in dateien:
        for klasse, teil in verweise(f):
            if not klasse.startswith(("java/", "javax/", "android/")) or klasse.startswith(MITGEBRACHT):
                continue
            gezaehlt += 1
            s = seit(klassen, klasse, teil)
            if s is None or s > minsdk:
                fehler.setdefault((klasse, teil or "", s), set()).add(os.path.basename(f))
    print(f"{len(dateien)} Klassen, {gezaehlt} Verweise auf Java und Android, minSdk {minsdk}")
    for (klasse, teil, s), wo in sorted(fehler.items(), key=str):
        print(f"  ✗ {klasse}.{teil} — {'kennt Android nicht' if s is None else f'erst ab API {s}'} — in {', '.join(sorted(wo)[:4])}")
    if fehler:
        sys.exit(1)
    print("✓ Der Kern ruft nur auf, was es ab minSdk gibt.")


if __name__ == "__main__":
    main()
