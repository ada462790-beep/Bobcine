#!/bin/sh
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Baut aus einer Bobcine-Binärdatei ein Synology-Paket (SPK) für DSM 7.2,
# zum Einspielen im Paket-Zentrum über „Manuelle Installation".
#
#   tools/synology_paket.sh BINAERDATEI BAUART FASSUNG AUSGABE.spk
#
#   BINAERDATEI  bobcine für Linux, statisch gelinkt (siehe unten)
#   BAUART       x86_64 oder aarch64
#   FASSUNG      v1.2.3 (aus dem Tag) oder leer für einen Probebau (0.0.0)
#
# Die Binärdatei muss statisch gelinkt sein: DSM bringt eine eigene, je nach
# Fassung ältere glibc mit, und eine gegen die glibc von Ubuntu gebaute Datei
# startete dort womöglich nicht. Gelinkt wird gegen musl (MIT) — glibc
# statisch einzubinden verlangte nach der LGPL, dass jeder Bobcine neu
# linken kann. So entsteht sie (release.yml macht es so; Zig bringt musl
# und den C-Übersetzer für beide Bauarten mit):
#
#   CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC="zig cc -target x86_64-linux-musl" \
#     go build -mod=vendor -trimpath \
#     -tags 'netgo osusergo sqlite_omit_load_extension' \
#     -ldflags "-s -w -X main.version=… -linkmode external -extldflags '-static -s'" \
#     -o bobcine ./cmd/bobcine
#
# (aarch64: GOARCH=arm64, -target aarch64-linux-musl.)
#
# Ein SPK ist ein unkomprimiertes tar mit INFO, package.tgz (wird nach
# /var/packages/bobcine/target ausgepackt), scripts/, conf/, den Symbolen
# und den Texten für die Assistenten. Die festen Teile liegen in
# tools/synology/; hier kommen Binärdatei, Fassung, Symbole und Lizenzen
# dazu. Braucht tar, gzip, md5sum und rsvg-convert (librsvg2-bin) — ohne
# rsvg-convert werden die Symbole mit Python/Pillow aus symbol-512.png
# verkleinert.

set -eu

if [ $# -ne 4 ]; then
  echo "Aufruf: $0 BINAERDATEI BAUART FASSUNG AUSGABE.spk" >&2
  exit 2
fi
BINAER=$1
BAUART=$2
FASSUNG=$3
AUSGABE=$4

WURZEL=$(cd "$(dirname "$0")/.." && pwd)
VORLAGE="$WURZEL/tools/synology"
LOGO="$WURZEL/server/cmd/bobcine/web/favicon.svg"
LOGO_PNG="$WURZEL/server/cmd/bobcine/web/symbol-512.png"

# Welche Geräte das Paket annehmen. DSM vergleicht mit der Plattform des
# Geräts; die Familie (x86_64, armv8) und die einzelnen Plattformen
# (Synology Developer Guide, Anhang A) stehen beide drin.
case "$BAUART" in
  x86_64)
    ARCH="x86_64 apollolake avoton braswell broadwell broadwellnk broadwellnkv2 broadwellntb broadwellntbap bromolow cedarview coffeelake denverton epyc7002 epyc7003 epyc7003ntb geminilake geminilakenk grantley icelaked kvmx64 purley r1000 r1000nk skylaked v1000 v1000nk"
    ELF="x86-64"
    ;;
  aarch64)
    ARCH="armv8 rtd1296 rtd1619 rtd1619b armada37xx"
    ELF="aarch64"
    ;;
  *)
    echo "Bauart $BAUART gibt es nicht — x86_64 oder aarch64." >&2
    exit 2
    ;;
esac

[ -f "$BINAER" ] || { echo "$BINAER fehlt." >&2; exit 1; }
# Lieber hier scheitern als auf dem NAS: falsche Bauart oder dynamisch
# gelinkt.
if command -v file >/dev/null 2>&1; then
  ART=$(file -b "$BINAER")
  case "$ART" in
    *"$ELF"*) ;;
    *) echo "$BINAER ist nicht für $BAUART: $ART" >&2; exit 1 ;;
  esac
  case "$ART" in
    *"statically linked"*|*"static-pie linked"*) ;;
    *) echo "$BINAER ist nicht statisch gelinkt: $ART" >&2; exit 1 ;;
  esac
fi

# Fassung im DSM-Format: [Funktionsnummer]-[Baunummer], nur Ziffern.
# v0.1.60 → 0.1.60-0001. Die Baunummer bleibt 0001; DSM vergleicht die
# ganze Zeichenkette, und mit jeder Fassung steigt ohnehin die erste Hälfte.
case "$FASSUNG" in
  '') DSM_FASSUNG="0.0.0-0001" ;;
  v[0-9]*.[0-9]*.[0-9]*)
    ROH=${FASSUNG#v}
    case "$ROH" in
      *[!0-9.]*) echo "Fassung $FASSUNG: nur v1.2.3" >&2; exit 2 ;;
    esac
    DSM_FASSUNG="$ROH-0001"
    ;;
  *) echo "Fassung $FASSUNG: nur v1.2.3 oder leer" >&2; exit 2 ;;
esac

ARB=$(mktemp -d)
trap 'rm -rf "$ARB"' EXIT
ZIEL="$ARB/ziel"   # wird zu package.tgz
SPK="$ARB/spk"     # wird zum SPK
mkdir -p "$ZIEL/bin" "$ZIEL/ui/images" "$ZIEL/share" "$SPK/scripts" "$SPK/conf" "$SPK/WIZARD_UIFILES"

# ---------------------------------------------------------------- Symbole

# symbol GROESSE ZIEL: das Logo als PNG.
symbol() {
  if command -v rsvg-convert >/dev/null 2>&1; then
    rsvg-convert -w "$1" -h "$1" -o "$2" "$LOGO"
  else
    python3 - "$LOGO_PNG" "$1" "$2" <<'PY'
import sys
from PIL import Image
bild = Image.open(sys.argv[1]).convert("RGBA")
n = int(sys.argv[2])
bild.resize((n, n), Image.LANCZOS).save(sys.argv[3])
PY
  fi
}

# DSM 7: PACKAGE_ICON.PNG 64×64 (bis DSM 6 waren es 72), dazu 256×256.
symbol 64 "$SPK/PACKAGE_ICON.PNG"
symbol 256 "$SPK/PACKAGE_ICON_256.PNG"
# Das Symbol im DSM-Hauptmenü, in den Grössen, die DSM je nach Anzeige nimmt.
for N in 16 24 32 48 64 72 256; do
  symbol "$N" "$ZIEL/ui/images/bobcine-$N.png"
done

# ---------------------------------------------------------------- package.tgz

cp "$BINAER" "$ZIEL/bin/bobcine"
chmod 0755 "$ZIEL/bin/bobcine"
cp "$VORLAGE/ui/config" "$VORLAGE/ui/bobcine.sc" "$ZIEL/ui/"
# Lizenz (EULA) und die Hinweise der eingebauten Bibliotheken begleiten
# jede Kopie — wie in den übrigen Paketen der Veröffentlichung.
cp "$WURZEL/LICENSE" "$WURZEL/THIRD_PARTY.md" "$WURZEL/DRITTSOFTWARE.md" "$ZIEL/share/"
cp -R "$WURZEL/lizenztexte" "$ZIEL/share/"
echo "$DSM_FASSUNG" > "$ZIEL/share/fassung.txt"

# Feste Besitzer und Zeiten: dasselbe Paket ergibt dieselben Bytes.
STEMPEL="@0"
if [ -n "${SOURCE_DATE_EPOCH:-}" ]; then STEMPEL="@$SOURCE_DATE_EPOCH"; fi
TAR_FEST="--owner=0 --group=0 --numeric-owner --sort=name --mtime=$STEMPEL"
# shellcheck disable=SC2086 # TAR_FEST sind mehrere Schalter
(cd "$ZIEL" && tar $TAR_FEST -cf - .) | gzip -9n > "$SPK/package.tgz"

# ---------------------------------------------------------------- scripts, conf

cp "$VORLAGE/scripts/start-stop-status" "$SPK/scripts/"
for S in preinst postinst preuninst postuninst preupgrade postupgrade; do
  cp "$VORLAGE/scripts/installer" "$SPK/scripts/$S"
done
chmod 0755 "$SPK/scripts/"*
cp "$VORLAGE/conf/privilege" "$VORLAGE/conf/resource" "$SPK/conf/"
cp "$VORLAGE/WIZARD_UIFILES/"* "$SPK/WIZARD_UIFILES/"
# Liegt LICENSE oben im SPK, zeigt das Paket-Zentrum sie vor dem
# Installieren zum Zustimmen an.
cp "$WURZEL/LICENSE" "$SPK/LICENSE"

# ---------------------------------------------------------------- INFO

GROESSE_KB=$(du -sk "$ZIEL" | cut -f1)
PRUEFSUMME=$(md5sum "$SPK/package.tgz" | cut -d' ' -f1)
cat > "$SPK/INFO" <<EOF
package="bobcine"
version="$DSM_FASSUNG"
os_min_ver="7.2-64570"
displayname="Bobcine"
description="Your own streaming server for the home network: movies and shows from your NAS on TV, phone and in the browser."
description_enu="Your own streaming server for the home network: movies and shows from your NAS on TV, phone and in the browser."
description_ger="Dein eigener Streaming-Server fürs Heimnetz: Filme und Serien vom NAS auf Fernseher, Handy und im Browser."
maintainer="Die Bobcine-Autoren"
maintainer_url="https://bobcine.com"
distributor="Die Bobcine-Autoren"
distributor_url="https://bobcine.com"
helpurl="https://bobcine.com"
arch="$ARCH"
thirdparty="yes"
ctl_stop="yes"
adminport="8097"
adminprotocol="http"
adminurl="/"
dsmuidir="ui"
dsmappname="SYNO.SDS._ThirdParty.App.bobcine"
install_dep_packages="ffmpeg8"
checkport="yes"
extractsize="$GROESSE_KB"
checksum="$PRUEFSUMME"
EOF

# ---------------------------------------------------------------- SPK

# Ein SPK ist ein tar ohne Kompression. INFO zuerst — DSM liest es vorab.
# shellcheck disable=SC2086,SC2046 # mehrere Schalter; Namen ohne Leerzeichen
(cd "$SPK" && tar $TAR_FEST --format=ustar -cf "$ARB/paket.spk" INFO -- \
  $(find . -mindepth 1 -maxdepth 1 ! -name INFO -printf '%f\n' | sort))
mkdir -p "$(dirname "$AUSGABE")"
mv "$ARB/paket.spk" "$AUSGABE"
echo "Fertig: $AUSGABE ($DSM_FASSUNG, $BAUART, $(du -h "$AUSGABE" | cut -f1))"
