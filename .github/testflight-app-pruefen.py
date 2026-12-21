# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Prüft vor dem Hochladen, ob es in App Store Connect die App mit der
# erwarteten Bundle-ID gibt. Nur für .github/workflows/testflight.yml.
#
# Das Protokoll eines öffentlichen Projekts ist öffentlich: Ausgegeben wird
# nur, was zu Bobcine gehört — nie Namen oder Kennungen anderer Apps des
# Teams.
#
#   testflight-app-pruefen.py <Bundle-ID> [<Bundle-ID> ...]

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


def holen(pfad, felder):
    url = API + pfad + "?" + urllib.parse.urlencode(felder)
    anfrage = urllib.request.Request(url, headers={"Authorization": "Bearer " + token()})
    try:
        with urllib.request.urlopen(anfrage, timeout=30) as antwort:
            return json.load(antwort).get("data", [])
    except urllib.error.HTTPError as e:
        print("::error::App Store Connect antwortet mit %d auf %s" % (e.code, pfad))
        sys.exit(1)


def main():
    fehlt = False
    for bundle in sys.argv[1:]:
        apps = holen("/apps", {"filter[bundleId]": bundle, "fields[apps]": "name,bundleId"})
        ids = holen("/bundleIds", {"filter[identifier]": bundle, "fields[bundleIds]": "identifier,platform"})
        # filter[bundleId] trifft auch Präfixe — nur genaue Treffer zählen.
        apps = [a for a in apps if a["attributes"]["bundleId"] == bundle]
        ids = [i for i in ids if i["attributes"]["identifier"] == bundle]
        print("%s: als Bundle-ID registriert: %s, App in App Store Connect: %s"
              % (bundle, "ja" if ids else "nein", "ja" if apps else "nein"))
        if not apps:
            fehlt = True
    if fehlt:
        # Welche Bundle-ID hat der Eintrag namens Bobcine stattdessen?
        for a in holen("/apps", {"filter[name]": "Bobcine", "fields[apps]": "name,bundleId"}):
            if "bobcine" in a["attributes"]["name"].lower():
                print("Der App-Eintrag „%s“ hat die Bundle-ID %s"
                      % (a["attributes"]["name"], a["attributes"]["bundleId"]))
        print("::error::In App Store Connect fehlt die App zur Bundle-ID — siehe oben.")
        sys.exit(1)


main()
