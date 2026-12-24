# Bobcine als Container.
#
# Gebaut wird vom Wurzelverzeichnis aus, nicht aus server/ — die Lizenz
# gehört mit ins Abbild, und die liegt eine Ebene höher:
#
#   docker build -f server/Dockerfile -t bobcine .
#   docker run -d --name bobcine -p 8097:8097 \
#     -v /pfad/zu/bobcine-daten:/data -v /pfad/zu/filmen:/pfad/zu/filmen:rw bobcine
#
# Zwei Stufen: bauen in einem vollen Go-Abbild, ausliefern in einem kleinen.
# Was am Ende übrig bleibt, ist die Binärdatei plus FFmpeg.

FROM golang:1.27.5-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS bau

RUN apk add --no-cache build-base
WORKDIR /quelle

# Erst die Abhängigkeiten, dann der Rest: so muss Docker beim Ändern einer
# Zeile Code nicht alles neu holen.
COPY server/go.mod server/go.sum ./
COPY server/vendor ./vendor
COPY server/ .

ARG VERSION=0.1.0
RUN CGO_ENABLED=1 go build -mod=vendor -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /bobcine ./cmd/bobcine
# Der Umwandlungs-Helfer (BOBCINE_ROLE=helfer, siehe docker-start.sh und
# docker-compose.helfer.yml) braucht weder SQLite noch cgo.
RUN CGO_ENABLED=0 go build -mod=vendor -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /bobcine-helfer ./cmd/bobcine-helfer

# ---------------------------------------------------------------- ausliefern

FROM alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

# FFmpeg ist das Wichtigste, was Bobcine zur Laufzeit braucht. tzdata, damit
# Zeiten in der eigenen Zeitzone stimmen; ca-certificates für die
# Metadaten-Quellen. Die VAAPI-Treiber (Intel/AMD) machen die
# Hardware-Beschleunigung möglich, sobald /dev/dri durchgereicht wird —
# ohne Gerät schaden sie nicht. Den Intel-Treiber gibt es nur für x86_64.
# 7zip (Programm „7zz", 1,7 MB, LGPL) liest ISO-Abbilder für „In MKV
# umwandeln" unter Aufräumen — auch reine UDF-Abbilder von Blu-rays, an
# denen bsdtar und xorriso scheitern. Alpine baut es ohne den RAR-Teil.
RUN apk add --no-cache ffmpeg tzdata ca-certificates su-exec 7zip \
      libva mesa-va-gallium \
 && if [ "$(apk --print-arch)" = "x86_64" ]; then \
      apk add --no-cache intel-media-driver libva-intel-driver onevpl-intel-gpu || \
      apk add --no-cache intel-media-driver; fi \
 && addgroup -g 1000 bobcine \
 && adduser -D -u 1000 -G bobcine bobcine \
 && mkdir -p /data && chown bobcine:bobcine /data

COPY --from=bau /bobcine /usr/local/bin/bobcine
COPY --from=bau /bobcine-helfer /usr/local/bin/bobcine-helfer
COPY server/docker-start.sh /usr/local/bin/bobcine-start
# Bobcine hiess früher Bobine, davor Lumen. Anleitungen und Aufgaben im
# Synology-Aufgabenplaner von damals rufen „docker exec … bobine
# zuruecksetzen" (oder „… lumen zuruecksetzen") auf — das soll weiter gehen.
RUN ln -s bobcine /usr/local/bin/bobine && ln -s bobcine /usr/local/bin/lumen

# Die Lizenz (EULA) liegt in jedem Abbild — sie sagt, was man mit dieser
# Kopie darf und was nicht.
COPY LICENSE /usr/share/licenses/bobcine/LICENSE
# Die Bibliotheken in der Binärdatei (MIT, BSD) verlangen ihren Lizenzhinweis
# in jeder Kopie; die Liste der Drittsoftware nennt sie samt Text. Dazu die
# genauen Alpine-Pakete dieses Abbilds: FFmpeg (GPL-Fassung von Alpine),
# BusyBox, 7-Zip und die übrigen GPL/LGPL-Pakete sind eigene Programme, die
# Bobcine nur als Prozess aufruft, nicht hineinlinkt. Ihre Lizenzen
# verlangen, dass sich der passende Quelltext finden lässt — bei Alpine
# (aports und distfiles) unter genau diesen Fassungen, dazu das Angebot über
# quellen.yml (siehe DRITTSOFTWARE.md).
COPY THIRD_PARTY.md DRITTSOFTWARE.md /usr/share/licenses/bobcine/
# GPL und LGPL verlangen, dass ihr Text jede Kopie begleitet (FFmpeg, BusyBox
# …); Alpine legt die Texte nicht in die Pakete.
COPY lizenztexte/ /usr/share/licenses/bobcine/lizenztexte/
RUN { echo "Alpine Linux $(cat /etc/alpine-release)"; \
      echo "Quelltext: https://distfiles.alpinelinux.org/distfiles/ und https://gitlab.alpinelinux.org/alpine/aports"; \
      echo; apk info -v | sort; } > /usr/share/licenses/bobcine/alpine-pakete.txt

LABEL org.opencontainers.image.title="Bobcine" \
      org.opencontainers.image.description="Eigener Streaming-Server fürs Heimnetz" \
      org.opencontainers.image.licenses="LicenseRef-Bobcine-Proprietary" \
      org.opencontainers.image.source="https://github.com/ada462790-beep/bobcine" \
      org.opencontainers.image.url="https://bobcine.com"

# /data hält Datenbank, Bilder und Zwischenspeicher.
# Die Filme hängt man mit :rw ein: Bobcine führt Filme in Teilen (a/b/c,
# CD1/CD2) auf Wunsch zu einer Datei zusammen und legt den Hauptfilm einer
# ISO oder eines DVD-Ordners als MKV daneben. Siehe README.md.
VOLUME ["/data"]
# Die Vorgaben stehen absichtlich unter dem ältesten Namen (LUMEN_…):
# BOBCINE_… hat Vorrang vor BOBINE_…, das vor LUMEN_… (internal/umgebung).
# Stünde hier BOBCINE_ADDR, verdeckte es ein BOBINE_ADDR=:8098 oder
# LUMEN_ADDR=:8098 aus einer docker-compose.yml von früher. So gilt:
# BOBCINE_… aus der Compose-Datei, sonst BOBINE_…, sonst LUMEN_… aus der
# Compose-Datei, sonst diese Vorgabe.
ENV LUMEN_DATA=/data LUMEN_ADDR=:8097
EXPOSE 8097

# Unter welchem Namen das Abbild geschoben wurde (abbilder.yml baut es
# zusätzlich unter den alten Namen bobine und lumen-media). Steht hier der alte, zeigt
# die Verwaltung unter „Updates" einen Hinweis zum Umstellen.
ARG ABBILD=ghcr.io/ada462790-beep/bobcine
ENV BOBCINE_ABBILD=${ABBILD}

# Kein USER hier: der Container startet als root, damit bobcine-start den
# Datenordner passend machen kann, und gibt die Rechte dann ab. Bobcine
# selbst läuft nie als root. Siehe server/docker-start.sh.

# Der Port kommt aus BOBCINE_ADDR, BOBINE_ADDR oder LUMEN_ADDR (wer ihn ändert, soll keinen dauerhaft
# „ungesunden" Container bekommen). Beim ersten Start nach einem Update
# laufen Sicherung und Umbau der Datenbank — dafür die längere Anlaufzeit.
# Hört Bobcine nur auf einer festen Adresse (BOBCINE_ADDR=192.168.1.20:8097,
# etwa im Host-Netz), fragt die Prüfung dort; sonst 127.0.0.1.
# Als Helfer (BOBCINE_ROLE=helfer) gibt es keinen Port: Gesund ist er,
# solange er seinen Stand schreibt (mindestens alle 30 s) und nicht
# entkoppelt wurde.
HEALTHCHECK --interval=30s --timeout=5s --start-period=120s \
  CMD if [ "${BOBCINE_ROLE:-server}" = "helfer" ]; then \
        s="${BOBCINE_DATA:-${BOBINE_DATA:-${LUMEN_DATA:-/data}}}/helfer.json.stand.json"; \
        [ -n "$(find "$s" -mmin -2 2>/dev/null)" ] && ! grep -q '"zustand": "entkoppelt"' "$s" || exit 1; \
      else \
        a="${BOBCINE_ADDR:-${BOBINE_ADDR:-${LUMEN_ADDR:-:8097}}}"; h="${a%:*}"; case "$h" in ""|0.0.0.0|"[::]") h=127.0.0.1;; esac; \
        wget -qO- "http://$h:${a##*:}/api/v1/health" >/dev/null || exit 1; \
      fi

ENTRYPOINT ["/usr/local/bin/bobcine-start"]
