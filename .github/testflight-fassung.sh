#!/usr/bin/env bash
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Gibt die Fassung aus, unter der dieser Stand zu TestFlight darf: X.Y.Z
# des neusten Tags. Für testflight-hochladen.sh; ändert nichts und lässt
# sich überall aufrufen, um vorher nachzusehen.
#
# Der Tag muss vor dem Hochladen da sein. Sonst trüge der neue Bau die
# Nummer der Fassung davor — so geschehen mit 0.1.70, das in TestFlight als
# 0.1.69 erschien. Darum endet das Skript mit Fehler 1, wenn
#   - sich kein Tag lesen lässt, oder
#   - sich an der App (apple/) seit dem neusten Tag etwas geändert hat.
# Änderungen ausserhalb der App (dieser Ablauf, Server, Doku) stören nicht.

set -euo pipefail
cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"

fehler() {
  echo "::error::$1" >&2
  exit 1
}

# Der Checkout ist flach und kennt keine Tags; darum fragt git den Server.
TAGS=$(git ls-remote --tags --refs origin 'v*') || fehler "Die Tags liessen sich nicht lesen — nichts hochgeladen."
FASSUNG=$(printf '%s\n' "$TAGS" \
  | sed -n 's#.*refs/tags/v\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$#\1#p' \
  | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1)
[ -n "$FASSUNG" ] || fehler "Es gibt noch keinen Tag vX.Y.Z — zuerst veröffentlichen, dann hochladen."

git fetch --quiet --depth 1 origin "refs/tags/v$FASSUNG" || fehler "Der Tag v$FASSUNG liess sich nicht holen — nichts hochgeladen."
# Tests und der Bau ohne Mac kommen nicht in die App.
APP=(apple ':(exclude,glob)apple/**/*Tests/**' ':(exclude)apple/UITestsGemeinsam' ':(exclude)apple/OhneMac')
if ! git diff --quiet FETCH_HEAD HEAD -- "${APP[@]}"; then
  git diff --stat FETCH_HEAD HEAD -- "${APP[@]}" | tail -n 15 >&2
  fehler "Die App hat sich seit v$FASSUNG geändert. Hochgeladen würde sie in TestFlight trotzdem $FASSUNG heissen. Zuerst die neue Fassung veröffentlichen (Tag), dann noch einmal starten."
fi
echo "$FASSUNG"
