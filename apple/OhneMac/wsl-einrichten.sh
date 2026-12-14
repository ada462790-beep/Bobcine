#!/usr/bin/env bash
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
#
# Richtet Ubuntu (WSL) für den iPhone-Bau ohne Mac ein (Schritt 2 von 2).
# Vorher: windows-einrichten.ps1 als Administrator (siehe LIESMICH.md).
#
#   bash wsl-einrichten.sh
#
# Darf man beliebig oft laufen lassen; was schon da ist, wird übersprungen.

set -euo pipefail

SWIFT_VERSION="6.4"          # verlangt xtool (Installation-Linux.md)
REPO_URL="https://github.com/ada462790-beep/Bobcine"
REPO_ORDNER="$HOME/Bobcine"
ZWEIG_OHNE_MAC="ohne-mac"    # bis er in main ist
BASHRC="$HOME/.bashrc"
MARKE="# >>> bobcine-ohne-mac >>>"

schritt() { printf '\n\033[1;36m==> %s\033[0m\n' "$*"; }
hinweis() { printf '    \033[33m%s\033[0m\n' "$*"; }

if ! grep -qi microsoft /proc/version 2>/dev/null; then
    hinweis "Das sieht nicht nach WSL aus — weiter geht es trotzdem (reines Linux geht auch)."
fi

# --- Pakete ---------------------------------------------------------------
schritt "Linux-Pakete (fragt einmal nach deinem Linux-Passwort)"
sudo apt-get update -qq
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq \
    curl git zip unzip python3 python3-yaml librsvg2-bin \
    libimobiledevice-utils \
    binutils gnupg2 libc6-dev libcurl4-openssl-dev libedit2 libgcc-13-dev \
    libncurses-dev libpython3-dev libsqlite3-0 libstdc++-13-dev libxml2-dev \
    libz3-dev pkg-config tzdata zlib1g-dev

# --- Swift ------------------------------------------------------------------
schritt "Swift $SWIFT_VERSION (über swiftly)"
SWIFTLY_ENV="$HOME/.local/share/swiftly/env.sh"
if [ ! -f "$SWIFTLY_ENV" ]; then
    tmp="$(mktemp -d)"
    curl -fsSL "https://download.swift.org/swiftly/linux/swiftly-$(uname -m).tar.gz" -o "$tmp/swiftly.tar.gz"
    tar -xzf "$tmp/swiftly.tar.gz" -C "$tmp"
    "$tmp/swiftly" init --assume-yes --quiet-shell-followup --skip-install
    rm -rf "$tmp"
fi
# shellcheck disable=SC1090
. "$SWIFTLY_ENV"
hash -r
if ! swift --version 2>/dev/null | grep -q "Swift version $SWIFT_VERSION"; then
    # swiftly meldet fehlende Systempakete als Fehler, obwohl Swift schon
    # installiert ist — die Pakete stehen oben; ob Swift läuft, prüft die
    # Zeile danach.
    swiftly install "$SWIFT_VERSION" --use --assume-yes || true
    hash -r
fi
swift --version | head -1

# --- xtool ------------------------------------------------------------------
schritt "xtool"
mkdir -p "$HOME/.local/bin"
curl -fL --progress-bar \
    "https://github.com/xtool-org/xtool/releases/latest/download/xtool-$(uname -m).AppImage" \
    -o "$HOME/.local/bin/xtool"
chmod +x "$HOME/.local/bin/xtool"

# --- Umgebung für jede neue Konsole ----------------------------------------
schritt "Einstellungen in ~/.bashrc"
if ! grep -qF "$MARKE" "$BASHRC" 2>/dev/null; then
    cat >> "$BASHRC" <<'EOF'
# >>> bobcine-ohne-mac >>>
export PATH="$HOME/.local/bin:$PATH"
# AppImages ohne FUSE starten — unter WSL fehlt FUSE oft.
export APPIMAGE_EXTRACT_AND_RUN=1
# Mit dem iPhone spricht der Apple-Dienst von Windows (Apple Devices), nicht
# ein usbmuxd in WSL. Bei „mirrored“-Netz ist Windows unter 127.0.0.1
# erreichbar, sonst über das Gateway (Portweiterleitung, windows-einrichten.ps1).
if [ "$(wslinfo --networking-mode 2>/dev/null)" = "mirrored" ]; then
    export USBMUXD_SOCKET_ADDRESS="127.0.0.1:27015"
elif grep -qi microsoft /proc/version 2>/dev/null; then
    export USBMUXD_SOCKET_ADDRESS="$(ip route show default | awk '{print $3; exit}'):27015"
fi
# <<< bobcine-ohne-mac <<<
EOF
    hinweis "Eingetragen."
else
    hinweis "Steht schon drin."
fi
# Für den Rest dieses Skripts gleich übernehmen.
export PATH="$HOME/.local/bin:$PATH" APPIMAGE_EXTRACT_AND_RUN=1
if [ "$(wslinfo --networking-mode 2>/dev/null)" = "mirrored" ]; then
    export USBMUXD_SOCKET_ADDRESS="127.0.0.1:27015"
elif grep -qi microsoft /proc/version 2>/dev/null; then
    USBMUXD_SOCKET_ADDRESS="$(ip route show default | awk '{print $3; exit}'):27015"
    export USBMUXD_SOCKET_ADDRESS
fi
xtool --help >/dev/null && hinweis "xtool läuft."

# --- Bobcine holen ----------------------------------------------------------
schritt "Bobcine nach $REPO_ORDNER"
if [ -d "$REPO_ORDNER/.git" ]; then
    git -C "$REPO_ORDNER" pull --ff-only || hinweis "git pull ging nicht — lasse den Stand, wie er ist."
else
    # Im Linux-Dateisystem, nicht unter /mnt/c: dort baut Swift ein Vielfaches langsamer.
    git clone "$REPO_URL" "$REPO_ORDNER"
fi
if [ ! -f "$REPO_ORDNER/apple/xtool.yml" ]; then
    git -C "$REPO_ORDNER" fetch origin "$ZWEIG_OHNE_MAC" 2>/dev/null \
        && git -C "$REPO_ORDNER" checkout "$ZWEIG_OHNE_MAC" \
        || hinweis "apple/xtool.yml fehlt im Repo — ist der Zweig $ZWEIG_OHNE_MAC schon gemergt?"
fi

# --- iPhone erreichbar? -----------------------------------------------------
schritt "iPhone (per USB angesteckt, entsperrt, „Vertrauen“ getippt)"
if ideviceinfo -k DeviceName 2>/dev/null; then
    hinweis "iPhone gefunden."
else
    hinweis "Noch kein iPhone sichtbar. Anstecken, entsperren, „Diesem Computer vertrauen“ tippen."
    hinweis "Apple Devices auf Windows muss installiert sein. Später prüfen mit: ideviceinfo -k DeviceName"
fi

# --- xtool setup ------------------------------------------------------------
schritt "xtool setup: Apple-ID und iOS-SDK aus Xcode.xip"
WIN_HOME=""
if command -v cmd.exe >/dev/null 2>&1; then
    WIN_HOME="$(wslpath "$(cmd.exe /c 'echo %USERPROFILE%' 2>/dev/null | tr -d '\r')" 2>/dev/null || true)"
fi
XIP=""
if [ -n "$WIN_HOME" ] && [ -d "$WIN_HOME/Downloads" ]; then
    XIP="$(ls -t "$WIN_HOME"/Downloads/Xcode*.xip 2>/dev/null | head -1 || true)"
fi

if swift sdk list 2>/dev/null | grep -q darwin; then
    hinweis "iOS-SDK ist schon eingerichtet — xtool setup ist erledigt."
elif [ -n "$XIP" ]; then
    hinweis "Gefunden: $XIP"
    hinweis "xtool fragt gleich nach der Anmeldung (für ein Gratis-Konto: 1 = Password)"
    hinweis "und dann nach dem Pfad zu Xcode.xip. Diesen hier einfügen:"
    printf '\n    %s\n\n' "$XIP"
    xtool setup
else
    hinweis "Xcode.xip fehlt noch. Im Browser laden (Apple-ID nötig, mehrere GB):"
    hinweis "  https://developer.apple.com/download/all/?q=Xcode   → die Version, die xtool verlangt"
    hinweis "In den Windows-Ordner Downloads speichern und dieses Skript nochmals starten."
    exit 0
fi

schritt "Fertig"
cat <<EOF
    Bauen und aufs iPhone (neue Konsole oder vorher: source ~/.bashrc):

        cd "$REPO_ORDNER" && apple/OhneMac/bauen.sh

EOF
