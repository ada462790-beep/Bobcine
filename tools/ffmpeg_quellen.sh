#!/bin/sh
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Legt den Quelltext des FFmpeg, das der Umwandlungs-Helfer der Windows-App
# mitbringt (desktop/windows/helfer/ffmpeg.txt), als Dateien für die
# Veröffentlichung bereit. Das Archiv hat ffmpeg-windows.yml einmal
# gesammelt und in der Vorab-Veröffentlichung ffmpeg-windows-… abgelegt —
# in Teilen (…tar.teil00, …teil01), weil GitHub Dateien nur bis 2 GiB
# annimmt. Hier: die Teile holen, das ganze Archiv gegen QUELLEN_SHA256
# prüfen und die Teile unter dem Namen der Fassung ablegen
# (AUSGABE.teil00 …; zusammen mit cat wieder das Archiv).
# Die GPL verlangt, dass dieser Quelltext mit dem Programm angeboten wird.
#
# Aufruf: tools/ffmpeg_quellen.sh FASSUNG AUSGABE.tar
# Braucht curl und sha256sum. Läuft in GitHub Actions (quellen.yml).

set -eu
FASSUNG=$1
AUSGABE=$2
WURZEL=$(cd "$(dirname "$0")/.." && pwd)
QUELLEN='' QUELLEN_SHA256='' QUELLEN_TEILE=''
eval "$(grep -E '^(QUELLEN|QUELLEN_SHA256|QUELLEN_TEILE)=[A-Za-z0-9._:/%?=&+-]*$' "$WURZEL/desktop/windows/helfer/ffmpeg.txt")"
: "${QUELLEN:?QUELLEN fehlt — FFmpeg-Quelltext nicht abgelegt (ffmpeg-windows.yml, desktop/windows/helfer/ffmpeg.txt)}"
: "${QUELLEN_SHA256:?QUELLEN_SHA256 fehlt in desktop/windows/helfer/ffmpeg.txt}"
: "${QUELLEN_TEILE:?QUELLEN_TEILE fehlt in desktop/windows/helfer/ffmpeg.txt}"
i=0
while [ "$i" -lt "$QUELLEN_TEILE" ]; do
  teil=$(printf 'teil%02d' "$i")
  curl -fsSL --retry 3 -o "$AUSGABE.$teil" "$QUELLEN.$teil"
  i=$((i + 1))
done
SUMME=$(cat "$AUSGABE".teil* | sha256sum | cut -d' ' -f1)
if [ "$SUMME" != "$QUELLEN_SHA256" ]; then
  echo "Prüfsumme des FFmpeg-Quellenarchivs stimmt nicht: $SUMME statt $QUELLEN_SHA256" >&2
  rm -f "$AUSGABE".teil*
  exit 1
fi
echo "Bobcine $FASSUNG — FFmpeg-Quellen (Windows-Helfer): $QUELLEN_TEILE Teile, SHA-256 des Archivs $SUMME"
ls -lh "$AUSGABE".teil*
cat "$AUSGABE".teil* | tar -xOf - ./LIESMICH.txt | head -n 8
