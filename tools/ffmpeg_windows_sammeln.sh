#!/usr/bin/env bash
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Sammelt das FFmpeg für den Umwandlungs-Helfer der Windows-App
# (desktop/windows/helfer/ffmpeg.txt) samt dem vollständigen Quelltext
# genau dieses Baus — für die Vorab-Veröffentlichung ffmpeg-windows-…
# (.github/workflows/ffmpeg-windows.yml), wie bei libmpv.
#
# Der Bau stammt von BtbN/FFmpeg-Builds. Dort ist jede Bibliothek in
# scripts.d/ auf einen Commit festgelegt (SCRIPT_REPO/SCRIPT_COMMIT). Darum
# lässt sich der Quelltext vollständig nachziehen:
#   1. das Bau-Repository auf genau dem Tag des Baus (die Skripte, die den
#      Bau steuern — die GPL verlangt auch sie),
#   2. FFmpeg selbst auf dem Commit aus dem Dateinamen,
#   3. jede Bibliothek, die für win64/gpl mit dem Zusatz der FFmpeg-Fassung
#      gebaut wird — mit BtbNs eigenem download.sh (im Docker-Abbild mit
#      allen Werkzeugen: git, svn, autoreconf, meson, cargo …), danach nur
#      die Stufen behalten, die für diesen Bau eingeschaltet sind.
#
# Aufruf: tools/ffmpeg_windows_sammeln.sh AUSGABEORDNER
# Ergebnis: <ZIP aus URL>, ffmpeg-windows-quellen.tar.teil00 …, LIESMICH.txt,
# SHA256SUMS. Braucht docker, git, curl, sha256sum.

set -euo pipefail
aus=${1:?Ausgabeordner fehlt}
wurzel=$(cd "$(dirname "$0")/.." && pwd)
SHA256='' BTBN_TAG='' BTBN_COMMIT='' FFMPEG_COMMIT='' ZIEL='' VARIANTE='' ZUSATZ='' QUELLE=''
# Werte lesen, nicht ausführen.
while IFS='=' read -r k v; do
  case "$k" in
    QUELLE|BTBN_TAG|BTBN_COMMIT|FFMPEG_COMMIT|ZIEL|VARIANTE|ZUSATZ|SHA256) printf -v "$k" '%s' "$v" ;;
  esac
done < <(grep -E '^(QUELLE|BTBN_TAG|BTBN_COMMIT|FFMPEG_COMMIT|ZIEL|VARIANTE|ZUSATZ|SHA256)=[A-Za-z0-9._:/%?=&+-]*$' \
           "$wurzel/desktop/windows/helfer/ffmpeg.txt")
: "${QUELLE:?QUELLE fehlt in ffmpeg.txt}" "${SHA256:?SHA256 fehlt}" "${BTBN_TAG:?}" "${BTBN_COMMIT:?}"
: "${FFMPEG_COMMIT:?}" "${ZIEL:?}" "${VARIANTE:?}"

mkdir -p "$aus"
aus=$(cd "$aus" && pwd)
arb=$(mktemp -d)
trap 'rm -rf "$arb"' EXIT

# 1. Der Bau selbst, geprüft.
zip=$(basename "$QUELLE")
echo "Lade $QUELLE"
curl -fsSL --retry 3 -o "$aus/$zip" "$QUELLE"
summe=$(sha256sum "$aus/$zip" | cut -d' ' -f1)
[ "$summe" = "$SHA256" ] || { echo "::error::Prüfsumme $summe statt $SHA256"; exit 1; }

# 2. Das Bau-Repository auf genau dem Tag des Baus.
git init -q "$arb/btbn"
git -C "$arb/btbn" fetch -q --depth 1 https://github.com/BtbN/FFmpeg-Builds.git "refs/tags/$BTBN_TAG"
git -C "$arb/btbn" -c advice.detachedHead=false checkout -q FETCH_HEAD
[ "$(git -C "$arb/btbn" rev-parse HEAD)" = "$BTBN_COMMIT" ] \
  || { echo "::error::Tag $BTBN_TAG zeigt nicht mehr auf $BTBN_COMMIT"; exit 1; }

# 3. Welche Stufen gehören zu diesem Bau? Genau wie generate.sh: jedes
#    Skript laden und ffbuild_enabled fragen.
(
  cd "$arb/btbn"
  # shellcheck disable=SC2086
  source util/vars.sh "$ZIEL" "$VARIANTE" $ZUSATZ > /dev/null
  for s in scripts.d/*.sh scripts.d/*/*.sh; do
    (
      source util/dl_functions.sh
      # shellcheck source=/dev/null
      source "$s"
      ffbuild_enabled || exit 0
      [ -n "$(ffbuild_dockerdl)" ] || exit 0
      basename "$s" .sh
    )
  done
) > "$arb/stufen.txt"
echo "Stufen für $ZIEL-$VARIANTE${ZUSATZ:+-$ZUSATZ}: $(wc -l < "$arb/stufen.txt")"

# 4. Quellen aller Stufen holen (BtbNs download.sh, im Abbild mit allen
#    Werkzeugen). Lädt alle Stufen aller Ziele; behalten wird unten nur,
#    was zu diesem Bau gehört.
# GITHUB_REPOSITORY wählt bei BtbN das Docker-Abbild mit den Werkzeugen
# (ghcr.io/btbn/ffmpeg-builds/base) — in unserem Ablauf stünde dort sonst
# unser eigenes Repository.
(cd "$arb/btbn" && GITHUB_REPOSITORY=btbn/ffmpeg-builds ./download.sh)

mkdir -p "$arb/quellen/bibliotheken"
fehlt=0
while read -r st; do
  f="$arb/btbn/.cache/downloads/$st.tar.xz"
  if [ -e "$f" ]; then
    cp -L "$f" "$arb/quellen/bibliotheken/$st.tar.xz"
  else
    echo "::error::Quellen der Stufe $st fehlen"; fehlt=1
  fi
done < "$arb/stufen.txt"
[ "$fehlt" = 0 ] || exit 1

# 5. FFmpeg selbst, genau der Commit des Baus.
git init -q "$arb/ff"
git -C "$arb/ff" fetch -q --depth 1 https://github.com/FFmpeg/FFmpeg.git "$FFMPEG_COMMIT"
git -C "$arb/ff" archive --format=tar --prefix="ffmpeg-$FFMPEG_COMMIT/" FETCH_HEAD | xz -T0 > "$arb/quellen/ffmpeg-$FFMPEG_COMMIT.tar.xz"

# Die Bau-Skripte (ohne den Zwischenspeicher der Downloads).
git -C "$arb/btbn" archive --format=tar --prefix="FFmpeg-Builds-$BTBN_TAG/" HEAD | xz -T0 > "$arb/quellen/FFmpeg-Builds-$BTBN_TAG.tar.xz"

# Verzeichnis: Stufe → Repository → Commit.
{
  echo "Quelltext zu $zip"
  echo "(FFmpeg für den Umwandlungs-Helfer von Bobcine unter Windows)"
  echo
  echo "Gebaut von BtbN/FFmpeg-Builds, Tag $BTBN_TAG (Commit $BTBN_COMMIT),"
  echo "Ziel $ZIEL, Variante $VARIANTE${ZUSATZ:+, Zusatz $ZUSATZ}. Lizenz des Ganzen: GPL-3.0-or-later."
  echo "Archiv: $QUELLE"
  echo "SHA-256 des Archivs: $SHA256"
  echo
  echo "Inhalt:"
  echo "  ffmpeg-$FFMPEG_COMMIT.tar.xz            FFmpeg, genau dieser Commit"
  echo "  FFmpeg-Builds-$BTBN_TAG.tar.xz  die Skripte, die den Bau steuern"
  echo "                                          (build.sh, scripts.d/, patches/, images/)"
  echo "  bibliotheken/<Stufe>.tar.xz             Quellen jeder eingebauten Bibliothek,"
  echo "                                          so wie download.sh sie holt"
  echo
  echo "Bauen: FFmpeg-Builds entpacken, die Archive aus bibliotheken/ nach"
  echo ".cache/downloads/ legen, dann ./build.sh $ZIEL $VARIANTE${ZUSATZ:+ $ZUSATZ}"
  echo "(siehe README.md von FFmpeg-Builds)."
  echo
  echo "Stufen (Repository und Commit laut scripts.d):"
  while read -r st; do
    s=$(find "$arb/btbn/scripts.d" -name "$st.sh" | head -n1)
    r=$(grep -m1 -E '^SCRIPT_(REPO|URL)=' "$s" | cut -d= -f2- | tr -d '"' || true)
    c=$(grep -m1 -E '^SCRIPT_(COMMIT|REV|TAG)=' "$s" | cut -d= -f2- | tr -d '"' || true)
    printf '  %-28s %s %s\n' "$st" "${r:--}" "${c:-}"
  done < "$arb/stufen.txt"
} > "$arb/quellen/LIESMICH.txt"
cp "$arb/quellen/LIESMICH.txt" "$aus/LIESMICH.txt"

tar -C "$arb/quellen" -cf "$aus/ffmpeg-windows-quellen.tar" .
# GitHub nimmt Dateien bis 2 GiB an; die Quellen sind grösser. Darum in
# Teile (…tar.teil00, …teil01 …), zusammen mit cat wieder das Archiv.
# Die Prüfsumme in ffmpeg.txt (QUELLEN_SHA256) gilt für das ganze Archiv.
(cd "$aus" && split -b 1900M -d -a 2 ffmpeg-windows-quellen.tar ffmpeg-windows-quellen.tar.teil \
  && sha256sum -- "$zip" ffmpeg-windows-quellen.tar ffmpeg-windows-quellen.tar.teil* LIESMICH.txt > SHA256SUMS \
  && rm ffmpeg-windows-quellen.tar && cat SHA256SUMS)
ls -lh "$aus"
