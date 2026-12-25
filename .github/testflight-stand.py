# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Zeigt, wie weit Apple die neuesten TestFlight-Builds der App zur
# Bundle-ID verarbeitet hat. Nur für .github/workflows/testflight-stand.yml.
# Das Protokoll ist öffentlich: ausgegeben wird nur, was zu dieser App
# gehört (Plattform, Version, Build, Stand) — nie andere Apps des Teams.
#
#   testflight-stand.py <Bundle-ID> [<Version, deren Builds ablaufen sollen>]
#
# Mit einer Version (etwa 1.0) lässt es zusätzlich alle noch gültigen Builds
# genau dieser Version ablaufen — auf allen Plattformen der App. Das lässt
# sich nicht rückgängig machen. Nie angefasst wird je Plattform die höchste
# noch gültige und die zuletzt hochgeladene Version.

import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

import jwt  # PyJWT

API = "https://api.appstoreconnect.apple.com/v1"


def token():
    pfad = os.path.join(os.environ["RUNNER_TEMP"], "asc",
                        "AuthKey_%s.p8" % os.environ["ASC_KEY_ID"])
    with open(pfad, encoding="utf-8") as f:
        schluessel = f.read()
    jetzt = int(time.time())
    return jwt.encode(
        {"iss": os.environ["ASC_ISSUER_ID"], "iat": jetzt, "exp": jetzt + 600,
         "aud": "appstoreconnect-v1"},
        schluessel, algorithm="ES256",
        headers={"kid": os.environ["ASC_KEY_ID"], "typ": "JWT"})


def holen(pfad, felder, methode="GET", inhalt=None):
    url = API + pfad + ("?" + urllib.parse.urlencode(felder) if felder else "")
    daten = json.dumps(inhalt).encode() if inhalt is not None else None
    anfrage = urllib.request.Request(url, data=daten, method=methode, headers={
        "Authorization": "Bearer " + token(), "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(anfrage, timeout=30) as antwort:
            return json.load(antwort)
    except urllib.error.HTTPError as e:
        print("::error::App Store Connect antwortet mit %d auf %s" % (e.code, pfad))
        sys.exit(1)


def stufen(version):
    """„1.0" → (1,), „1.0.2" → (1, 0, 2): 1, 1.0 und 1.0.0 sind dieselbe
    Version, und 1.10 ist neuer als 1.9. None, wenn es keine Zahlen sind."""
    try:
        teile = [int(x) for x in version.strip().split(".")]
    except ValueError:
        return None
    while len(teile) > 1 and teile[-1] == 0:
        teile.pop()
    return tuple(teile)


def main():
    bundle = sys.argv[1]
    apps = [a for a in holen("/apps", {"filter[bundleId]": bundle,
                                       "fields[apps]": "bundleId"})["data"]
            if a["attributes"]["bundleId"] == bundle]
    if not apps:
        print("::error::Keine App mit dieser Bundle-ID.")
        sys.exit(1)
    alt = sys.argv[2] if len(sys.argv) > 2 else ""
    antwort = holen("/builds", {
        "filter[app]": apps[0]["id"],
        "sort": "-uploadedDate",
        # Zum Ablaufenlassen alle (bis 200), damit auch ältere Builds der
        # Version mitgehen; angezeigt werden nur die neuesten 20.
        "limit": "200" if alt else "20",
        "fields[builds]": "version,processingState,uploadedDate,expired,preReleaseVersion,buildBetaDetail",
        "include": "preReleaseVersion,buildBetaDetail",
        "fields[preReleaseVersions]": "version,platform",
        "fields[buildBetaDetails]": "internalBuildState",
    })
    dazu = {(x["type"], x["id"]): x["attributes"] for x in antwort.get("included", [])}

    def fassung(b):
        pv = b.get("relationships", {}).get("preReleaseVersion", {}).get("data") or {}
        return dazu.get((pv.get("type"), pv.get("id")), {})

    if alt:
        ziel = stufen(alt)
        if ziel is None:
            # Sonst passten alle Builds ohne lesbare Version.
            print("::error::Version ungültig: %s" % alt)
            sys.exit(1)
        # Geschützt ist je Plattform die höchste noch gültige Version und
        # die zuletzt hochgeladene (iOS kann schon bei 1.1 sein, während
        # tvOS noch 1.0 ist — dann bleibt tvOS 1.0 stehen). So bleibt auf
        # jeder Plattform immer ein Build zum Testen.
        geschuetzt = set()
        hoechste = {}
        for b in antwort["data"]:
            v = fassung(b)
            n = stufen(v.get("version") or "")
            if b["attributes"].get("expired") or n is None:
                continue
            pf = v.get("platform") or "?"
            if pf not in hoechste:
                # Die Liste ist nach dem Hochladen sortiert, neueste zuerst.
                geschuetzt.add((pf, n))
            if pf not in hoechste or n > hoechste[pf]:
                hoechste[pf] = n
        geschuetzt |= set(hoechste.items())
        geschuetzt = sorted({pf for pf, n in geschuetzt if n == ziel})
        # Auf einer geschützten Plattform bleibt die Version stehen, auf
        # den anderen läuft sie ab.
        betroffen = [b for b in antwort["data"] if stufen(fassung(b).get("version") or "") == ziel
                     and (fassung(b).get("platform") or "?") not in geschuetzt]
        if geschuetzt:
            print("::warning::%s ist auf %s die neueste oder zuletzt hochgeladene gültige Version — dort bleibt sie stehen." % (alt, ", ".join(geschuetzt)))
        if not betroffen:
            print("Keine Builds der Version %s zum Ablaufen gefunden." % alt)
        for b in betroffen:
            v = fassung(b)
            if not b["attributes"].get("expired"):
                holen("/builds/" + b["id"], None, "PATCH",
                      {"data": {"type": "builds", "id": b["id"], "attributes": {"expired": True}}})
                b["attributes"]["expired"] = True
                print("abgelaufen: %s %s Build %s" % (v.get("platform"), v.get("version"), b["attributes"].get("version")))
    for b in antwort["data"][:20]:
        a = b["attributes"]
        rel = b.get("relationships", {})
        pv = rel.get("preReleaseVersion", {}).get("data") or {}
        bd = rel.get("buildBetaDetail", {}).get("data") or {}
        v = dazu.get((pv.get("type"), pv.get("id")), {})
        d = dazu.get((bd.get("type"), bd.get("id")), {})
        print("%-10s %-8s Build %-5s hochgeladen %s  Verarbeitung %-11s intern %s%s" % (
            v.get("platform", "?"), v.get("version", "?"), a.get("version"),
            (a.get("uploadedDate") or "")[:16], a.get("processingState"),
            d.get("internalBuildState", "?"), "  (abgelaufen)" if a.get("expired") else ""))


main()
