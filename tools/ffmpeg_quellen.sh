#!/bin/sh
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Legt den Quelltext des FFmpeg, das der Umwandlungs-Helfer der Windows-App
# mitbringt (desktop/windows/helfer/ffmpeg.txt), als Datei für die
# Veröffentlichung bereit. Das Archiv hat ffmpeg-windows.yml einmal
# gesammelt und in der Vorab-Veröffentlichung ffmpeg-windows-… abgelegt;
# hier wird es nur geholt, gegen QUELLEN_SHA256 geprüft und umbenannt.
# Die GPL verlangt, dass dieser Quelltext mit dem Programm angeboten wird.
#
# Aufruf: tools/ffmpeg_quellen.sh FASSUNG AUSGABE.tar
# Braucht curl und sha256sum. Läuft in GitHub Actions (quellen.yml).

set -eu
FASSUNG=$1
AUSGABE=$2
WURZEL=$(cd "$(dirname "$0")/.." && pwd)
QUELLEN='' QUELLEN_SHA256=''
eval "$(grep -E '^(QUELLEN|QUELLEN_SHA256)=[A-Za-z0-9._:/%?=&+-]*$' "$WURZEL/desktop/windows/helfer/ffmpeg.txt")"
: "${QUELLEN:?QUELLEN fehlt — FFmpeg-Quelltext nicht abgelegt (ffmpeg-windows.yml, desktop/windows/helfer/ffmpeg.txt)}"
: "${QUELLEN_SHA256:?QUELLEN_SHA256 fehlt in desktop/windows/helfer/ffmpeg.txt}"
curl -fsSL --retry 3 -o "$AUSGABE" "$QUELLEN"
SUMME=$(sha256sum "$AUSGABE" | cut -d' ' -f1)
if [ "$SUMME" != "$QUELLEN_SHA256" ]; then
  echo "Prüfsumme des FFmpeg-Quellenarchivs stimmt nicht: $SUMME statt $QUELLEN_SHA256" >&2
  rm -f "$AUSGABE"
  exit 1
fi
echo "Bobcine $FASSUNG — FFmpeg-Quellen (Windows-Helfer): $AUSGABE ($(du -h "$AUSGABE" | cut -f1), SHA-256 $SUMME)"
tar -xOf "$AUSGABE" ./LIESMICH.txt | head -n 8
