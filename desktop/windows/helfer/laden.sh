#!/usr/bin/env bash
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Legt den Umwandlungs-Helfer neben Bobcine.exe: bobcine-helfer.exe (aus
# dem Server-Modul gebaut, ohne cgo) und ffmpeg.exe/ffprobe.exe aus dem
# gepinnten Archiv in ffmpeg.txt. Läuft im Ablauf „Windows-App" (Git Bash
# auf windows-latest) aus desktop/windows:
#
#   bash helfer/laden.sh dist
#
# Gibt es das Programm im Server-Modul noch nicht (server/cmd/bobcine-helfer),
# geschieht nichts — die App zeigt dann „Helfer fehlt in dieser
# Installation". STRENG=1 (Veröffentlichung): Ist der Helfer da, muss
# FFmpeg mit Prüfsumme gepinnt sein.

set -euo pipefail
ziel=${1:?Zielordner fehlt}
hier=$(cd "$(dirname "$0")" && pwd)
wurzel=$(cd "$hier/../../.." && pwd)
URL='' SHA256='' QUELLEN=''
# shellcheck source=/dev/null
. <(grep -E '^(URL|SHA256|QUELLEN)=[A-Za-z0-9._:/%?=&+-]*$' "$hier/ffmpeg.txt")
mkdir -p "$ziel"
ziel=$(cd "$ziel" && pwd)

if [ ! -d "$wurzel/server/cmd/bobcine-helfer" ]; then
  echo "::notice::Umwandlungs-Helfer: server/cmd/bobcine-helfer gibt es (noch) nicht — der Installer kommt ohne Helfer."
  exit 0
fi

echo "Baue bobcine-helfer.exe (windows/amd64, ohne cgo)"
(cd "$wurzel/server" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -mod=vendor -trimpath -ldflags "-s -w -X main.version=${FASSUNG:-dev}" -o "$ziel/bobcine-helfer.exe" ./cmd/bobcine-helfer)
ls -l "$ziel/bobcine-helfer.exe"

if [ -z "$URL" ] || [ -z "$SHA256" ]; then
  if [ "${STRENG:-0}" = 1 ]; then
    echo "::error::FFmpeg für den Umwandlungs-Helfer ist nicht gepinnt (URL, SHA256 in desktop/windows/helfer/ffmpeg.txt)."
    exit 1
  fi
  echo "::warning::FFmpeg für den Umwandlungs-Helfer ist nicht gepinnt — der Installer kommt ohne ffmpeg.exe/ffprobe.exe."
  exit 0
fi

arb=$(mktemp -d)
trap 'rm -rf "$arb"' EXIT
echo "Lade FFmpeg: $URL"
curl -fsSL --retry 3 -o "$arb/ffmpeg.zip" "$URL"
summe=$(sha256sum "$arb/ffmpeg.zip" | cut -d' ' -f1)
if [ "$summe" != "$SHA256" ]; then
  echo "::error::Prüfsumme des FFmpeg-Archivs stimmt nicht: $summe statt $SHA256"
  exit 1
fi
# Git Bash auf Windows hat kein unzip; tar (bsdtar) von Windows kann ZIP.
if command -v unzip > /dev/null 2>&1; then
  (cd "$arb" && unzip -q ffmpeg.zip)
elif [ -x /c/Windows/System32/tar.exe ]; then
  (cd "$arb" && /c/Windows/System32/tar.exe -xf ffmpeg.zip)
else
  echo "::error::Weder unzip noch tar.exe zum Entpacken des FFmpeg-Archivs"; exit 1
fi
for p in ffmpeg ffprobe; do
  f=$(find "$arb" -type f -iname "$p.exe" | head -n1)
  [ -n "$f" ] || { echo "::error::$p.exe fehlt im FFmpeg-Archiv"; exit 1; }
  cp "$f" "$ziel/$p.exe"
done
"$ziel/ffmpeg.exe" -hide_banner -version | head -n1
ls -l "$ziel/ffmpeg.exe" "$ziel/ffprobe.exe"
echo "FFmpeg: $URL (SHA-256 $summe)${QUELLEN:+, Quelltext: $QUELLEN}"
