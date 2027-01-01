#!/usr/bin/env bash
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Sieht in die fertig gebauten Apps hinein, so wie sie ausgeliefert werden
# (Release, unsigniert wie das TestFlight-Archiv):
#
#   - Kein Testschalter darin (BOBCINE_TEST_… und die alten Namen). Mit
#     ihnen meldete sich die App an einem fremden Server an.
#   - Was iPhone und Apple TV zum Arbeiten brauchen, steht in der
#     Info.plist. Eigene Berechtigungen haben beide nicht — kämen welche
#     dazu, gingen sie im unsignierten Archiv verloren
#     (.github/testflight-hochladen.sh).
#
#   tools/apple_release_pruefen.sh <Ordner mit iphone/, tv/, mac/> [<Debug-Bau zur Gegenprobe>]

set -euo pipefail

BAUTEN="$1"
DEBUG="${2:-}"
MUSTER='(BOBCINE|BOBINE|LUMEN)_TEST_'
fehler=0
melden() { echo "✗ $1"; fehler=1; }

# Die Gegenprobe: Im Debug-Bau müssen sie zu finden sein, sonst sagte ein
# leeres Ergebnis unten nichts.
if [ -n "$DEBUG" ]; then
  if grep -rqaE "$MUSTER" "$DEBUG"; then echo "✓ Gegenprobe: Debug-Bau hat die Testschalter"
  else melden "Gegenprobe: im Debug-Bau $DEBUG nichts gefunden — die Suche taugt nicht"; fi
fi

app() { find "$BAUTEN/$1" -maxdepth 6 -type d -name 'Bobcine.app' | head -1; }
wert() { /usr/libexec/PlistBuddy -c "Print $2" "$1" 2>/dev/null || true; }
braucht() { # <Info.plist> <Schlüssel> <erwarteter Teil>
  case "$(wert "$1" "$2")" in *"$3"*) echo "  ✓ $2: $3";; *) melden "$1: $2 ohne „$3“";; esac
}

for ziel in iphone tv mac; do
  a=$(app $ziel)
  [ -n "$a" ] || { melden "$ziel: keine App gebaut"; continue; }
  echo "== $ziel: $a"
  if grep -rlaE "$MUSTER" "$a"; then melden "$ziel: Testschalter im Release-Bau"
  else echo "  ✓ keine Testschalter"; fi
  # Der Quelltext darf nichts anderes hineinbringen als der Übersetzer.
  if find "$a" -name '*.debug.dylib' | grep -q .; then melden "$ziel: Debug-Bibliothek im Release-Bau"; fi
  plist="$a/Info.plist"; [ -f "$plist" ] || plist="$a/Contents/Info.plist"
  braucht "$plist" NSAppTransportSecurity:NSAllowsLocalNetworking true
  [ -z "$(wert "$plist" NSAppTransportSecurity:NSAllowsArbitraryLoads)" ] || melden "$ziel: NSAllowsArbitraryLoads gesetzt"
  case $ziel in
    iphone)
      braucht "$plist" UIBackgroundModes audio
      braucht "$plist" NSBonjourServices _googlecast._tcp
      braucht "$plist" NSBonjourServices _CC1AD845._googlecast._tcp
      [ -n "$(wert "$plist" NSLocalNetworkUsageDescription)" ] || melden "iphone: NSLocalNetworkUsageDescription fehlt"
      braucht "$plist" CFBundleURLTypes bobcine
      [ -d "$a/Frameworks/GoogleCast.framework" ] || melden "iphone: GoogleCast.framework fehlt"
      ;;
    tv) braucht "$plist" UIBackgroundModes audio ;;
  esac
done

# iPhone und Apple TV ohne Berechtigungsdatei — sonst muss
# testflight-hochladen.sh neu überlegt werden.
hier="$(cd "$(dirname "$0")/.." && pwd)"
if grep -nE '^ +("?CODE_SIGN_ENTITLEMENTS|entitlements)' "$hier/apple/project.yml" | grep -v 'sdk=macosx'; then
  melden "project.yml: Berechtigungen ausserhalb des Macs"
else
  echo "✓ Berechtigungen nur am Mac"
fi
exit $fehler
