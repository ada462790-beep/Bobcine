#!/usr/bin/env bash
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Archiviert ein Schema und lädt es zu TestFlight hoch. Nur für
# .github/workflows/testflight.yml (erwartet dessen Umgebung).
#
#   testflight-hochladen.sh <Schema> <Ziel>

set -euo pipefail

SCHEMA="$1"
ZIEL="$2"
ARCHIV="$RUNNER_TEMP/$SCHEMA.xcarchive"
AUSGABE="$RUNNER_TEMP/$SCHEMA-export"

# Xcode meldet sich mit dem API-Schlüssel an und legt Zertifikat und
# Profile bei Bedarf selbst an (-allowProvisioningUpdates).
ANMELDUNG=(
  -allowProvisioningUpdates
  -authenticationKeyPath "$RUNNER_TEMP/asc/AuthKey_$ASC_KEY_ID.p8"
  -authenticationKeyID "$ASC_KEY_ID"
  -authenticationKeyIssuerID "$ASC_ISSUER_ID"
)

# Das Archiv wird unsigniert gebaut, signiert wird erst beim Export mit dem
# Verteilungszertifikat. Sonst signierte Xcode das Archiv für die
# Entwicklung, und das scheitert im Bau-Rechner auf zwei Arten:
#   - Apple TV: verlangt ein angemeldetes Gerät („Your team has no devices").
#   - iPhone: Xcode legt je Rechner ein Entwicklungszertifikat an; trifft es
#     einen Rechnernamen wieder, will es das alte widerrufen. Zertifikate im
#     Konto fasst dieser Ablauf nicht an.
# Weder die iPhone- noch die TV-App hat Berechtigungen (Entitlements), die
# dabei verloren gingen; nur die Mac-App hat welche, und sie geht nicht
# diesen Weg. Kommen welche dazu, muss das hier neu überlegt werden.
SIGNIERUNG=(CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO)

# Die Fassung, die TestFlight und der App Store zeigen: die der neusten
# Veröffentlichung (Tag vX.Y.Z) statt der festen 0.1.0 aus project.yml —
# so steht in TestFlight dieselbe Nummer wie beim Server. Der Checkout ist
# flach und kennt keine Tags; darum fragt git den Server. Klappt das nicht
# oder sieht die Nummer nicht nach X.Y.Z aus, bleibt es bei project.yml.
FASSUNG=$(git ls-remote --tags --refs origin 'v*' 2>/dev/null \
  | sed -n 's#.*refs/tags/v\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$#\1#p' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1 || true)
FASSUNG_EINSTELLUNG=()
if [ -n "$FASSUNG" ]; then
  FASSUNG_EINSTELLUNG=(MARKETING_VERSION="$FASSUNG")
  echo "Fassung $FASSUNG (neuster Tag)"
fi

echo "::group::$SCHEMA archivieren (Build $BUILDNUMMER)"
xcodebuild archive \
  -project Bobcine.xcodeproj \
  -scheme "$SCHEMA" \
  -configuration Release \
  -destination "$ZIEL" \
  -archivePath "$ARCHIV" \
  DEVELOPMENT_TEAM="$APPLE_TEAM_ID" \
  CODE_SIGN_STYLE=Automatic \
  CURRENT_PROJECT_VERSION="$BUILDNUMMER" \
  ${FASSUNG_EINSTELLUNG[@]+"${FASSUNG_EINSTELLUNG[@]}"} \
  "${SIGNIERUNG[@]}" \
  "${ANMELDUNG[@]}" \
  -quiet
echo "::endgroup::"

echo "::group::$SCHEMA signieren und hochladen"
if ! xcodebuild -exportArchive \
  -archivePath "$ARCHIV" \
  -exportOptionsPlist "$RUNNER_TEMP/ExportOptions.plist" \
  -exportPath "$AUSGABE" \
  "${ANMELDUNG[@]}"; then
  # Xcode nennt nur „Error Downloading App Information"; der Grund steht
  # im Verteilprotokoll. Nur Fehlerzeilen, damit nichts anderes ins
  # öffentliche Protokoll gerät.
  find "${TMPDIR:-/tmp}" -name 'IDEDistribution*.log' -path '*xcdistributionlogs*' 2>/dev/null \
    | while read -r f; do grep -iE 'error|failed|status code|NSLocalizedDescription' "$f" | tail -n 40; done
  exit 1
fi
echo "::endgroup::"

echo "$SCHEMA Build $BUILDNUMMER ist bei App Store Connect. Nach der Verarbeitung (meist 5–30 Minuten) erscheint er in TestFlight." \
  | tee -a "$GITHUB_STEP_SUMMARY"
