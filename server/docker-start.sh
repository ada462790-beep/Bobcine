#!/bin/sh
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Startet Bobcine im Container — mit den Rechten, die zum Datenordner passen.
#
# Warum es das braucht: Das Abbild lief fest als Benutzer 1000. Der
# Datenordner /data gehörte aber root — bei einem benannten Volume, weil
# Docker ihn so aus dem Abbild übernimmt, und auf einem NAS, weil dort die
# freigegebenen Ordner einem anderen Benutzer gehören. Bobcine konnte seine
# Datenbank nicht anlegen, beendete sich, und Docker startete es wieder
# und wieder.
#
# Jetzt startet der Container als root, macht /data für Bobcine beschreibbar
# und gibt die Rechte dann ab. Mit PUID und PGID läuft Bobcine unter einem
# bestimmten Benutzer — auf einem Synology etwa PUID=1026, PGID=100 —, so
# dass es die Medienordner lesen darf, die diesem Benutzer gehören.
#
# Wer den Container selbst mit `user:` startet, bekommt genau das: dann
# rührt dieses Skript nichts an.
#
# Mit BOBCINE_ROLE=helfer startet derselbe Container statt des Servers den
# Umwandlungs-Helfer (bobcine-helfer): Er rechnet für einen Bobcine-Server
# woanders alte Filme neu (docker-compose.helfer.yml). Konfiguration und
# Arbeitsordner liegen dann im Datenordner. Beim ersten Start koppelt er
# sich selbst, wenn BOBCINE_SERVER_URL und BOBCINE_KOPPLUNGSCODE gesetzt
# sind.
set -e

DATEN="${BOBCINE_DATA:-${BOBINE_DATA:-${LUMEN_DATA:-/data}}}"
ROLLE="${BOBCINE_ROLE:-server}"
# ALS: wie die Programme laufen — „su-exec bobcine" nach dem Abgeben der
# Rechte, sonst leer (absichtlich ohne Anführungszeichen benutzt).
ALS=""

starten() {
  if [ "$ROLLE" = "helfer" ]; then
    KONFIG="$DATEN/helfer.json"
    if [ ! -f "$KONFIG" ] && [ -n "${BOBCINE_SERVER_URL:-}" ] && [ -n "${BOBCINE_KOPPLUNGSCODE:-}" ]; then
      echo "Helfer: koppeln mit $BOBCINE_SERVER_URL …"
      if [ -n "${BOBCINE_HELFER_NAME:-}" ]; then
        $ALS /usr/local/bin/bobcine-helfer koppeln --server "$BOBCINE_SERVER_URL" \
          --code "$BOBCINE_KOPPLUNGSCODE" --name "$BOBCINE_HELFER_NAME" --konfig "$KONFIG"
      else
        $ALS /usr/local/bin/bobcine-helfer koppeln --server "$BOBCINE_SERVER_URL" \
          --code "$BOBCINE_KOPPLUNGSCODE" --konfig "$KONFIG"
      fi
    fi
    exec $ALS /usr/local/bin/bobcine-helfer laufen --konfig "$KONFIG" \
      --arbeitsordner "$DATEN/helfer-arbeit" "$@"
  fi
  exec $ALS /usr/local/bin/bobcine "$@"
}

if [ "$(id -u)" = "0" ]; then
  PUID="${PUID:-1000}"
  PGID="${PGID:-1000}"

  gruppe_zu() { awk -F: -v g="$1" '$3 == g { print $1; exit }' /etc/group; }

  # Den Benutzer bobcine auf PUID/PGID bringen.
  if [ "$(id -u bobcine 2>/dev/null)" != "$PUID" ] || [ "$(id -g bobcine 2>/dev/null)" != "$PGID" ]; then
    deluser bobcine 2>/dev/null || true
    G="$(gruppe_zu "$PGID")"
    if [ -z "$G" ]; then addgroup -g "$PGID" bobcine; G=bobcine; fi
    adduser -D -H -u "$PUID" -G "$G" bobcine
  fi

  # Grafikeinheit fürs Umwandeln: bobcine kommt in die Gruppe des Geräts,
  # sonst sieht es /dev/dri nach dem Abgeben der Rechte nicht mehr.
  for geraet in /dev/dri/renderD* /dev/dri/card*; do
    [ -e "$geraet" ] || continue
    GID="$(stat -c %g "$geraet")"
    G="$(gruppe_zu "$GID")"
    if [ -z "$G" ]; then G="dri$GID"; addgroup -g "$GID" "$G"; fi
    addgroup bobcine "$G" 2>/dev/null || true
  done

  mkdir -p "$DATEN"
  # Nur wenn nötig, und dann alles darin: Poster und Zwischenspeicher aus
  # einem früheren Lauf als root sollen Bobcine nicht im Weg stehen.
  if [ "$(stat -c %u "$DATEN")" != "$PUID" ] || [ "$(stat -c %g "$DATEN")" != "$PGID" ]; then
    chown -R "$PUID:$PGID" "$DATEN"
  fi

  # Über den Namen, nicht die Nummer: so gelten auch die Gruppen von eben.
  ALS="su-exec bobcine"
fi

starten "$@"
