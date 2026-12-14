#!/usr/bin/env bash
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Baut die iPhone-App ohne Mac und spielt sie aufs angesteckte iPhone.
#
#   apple/OhneMac/bauen.sh            bauen, installieren, starten
#   apple/OhneMac/bauen.sh build      nur bauen (landet in apple/xtool/)
#   apple/OhneMac/bauen.sh build --ipa   .ipa-Datei bauen
#
# Mit Chromecast versuchen (siehe apple/Package.swift):
#   BOBCINE_MIT_CAST=1 apple/OhneMac/bauen.sh

set -euo pipefail

APPLE="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Texte und Info.plist, die sonst Xcode erzeugt.
python3 "$APPLE/../tools/ohne_mac_vorbereiten.py"

# BobcineKit nimmt damit die eben erzeugten Texte statt des String-Katalogs.
export BOBCINE_OHNE_MAC=1

cd "$APPLE"
exec xtool dev "$@"
