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
# sich nicht rückgängig machen; die neueste Version wird nie angefasst.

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


def main():
    bundle = sys.argv[1]
    apps = [a for a in holen("/apps", {"filter[bundleId]": bundle,
                                       "fields[apps]": "bundleId"})["data"]
            if a["attributes"]["bundleId"] == bundle]
    if not apps:
        print("::error::Keine App mit dieser Bundle-ID.")
        sys.exit(1)
    antwort = holen("/builds", {
        "filter[app]": apps[0]["id"],
        "sort": "-uploadedDate",
        "limit": "20",
        "fields[builds]": "version,processingState,uploadedDate,expired,preReleaseVersion,buildBetaDetail",
        "include": "preReleaseVersion,buildBetaDetail",
        "fields[preReleaseVersions]": "version,platform",
        "fields[buildBetaDetails]": "internalBuildState",
    })
    dazu = {(x["type"], x["id"]): x["attributes"] for x in antwort.get("included", [])}
    alt = sys.argv[2] if len(sys.argv) > 2 else ""
    if alt:
        versionen = {dazu.get(("preReleaseVersions", (b.get("relationships", {}).get("preReleaseVersion", {}).get("data") or {}).get("id")), {}).get("version") for b in antwort["data"]}
        neueste = (dazu.get(("preReleaseVersions", (antwort["data"][0].get("relationships", {}).get("preReleaseVersion", {}).get("data") or {}).get("id")), {}) if antwort["data"] else {}).get("version")
        if alt == neueste:
            print("::error::%s ist die zuletzt hochgeladene Version — die lasse ich nicht ablaufen." % alt)
            sys.exit(1)
        if alt not in versionen:
            print("Keine Builds der Version %s unter den neuesten." % alt)
        for b in antwort["data"]:
            pv = (b.get("relationships", {}).get("preReleaseVersion", {}).get("data") or {})
            v = dazu.get((pv.get("type"), pv.get("id")), {})
            if v.get("version") == alt and not b["attributes"].get("expired"):
                holen("/builds/" + b["id"], None, "PATCH",
                      {"data": {"type": "builds", "id": b["id"], "attributes": {"expired": True}}})
                b["attributes"]["expired"] = True
                print("abgelaufen: %s %s Build %s" % (v.get("platform"), alt, b["attributes"].get("version")))
    for b in antwort["data"]:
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
