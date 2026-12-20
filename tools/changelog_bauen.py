#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
"""Schreibt CHANGELOG.md aus den Git-Tags (v0.1.19 …).

Je Fassung: Gibt es docs/versionen/vX.Y.Z.md, steht deren deutscher Teil
(alles vor der ersten Linie „---") darin — das sind die Notizen, die auch
über der Veröffentlichung auf GitHub stehen. Sonst die Betreffzeilen der
Commits seit der Fassung davor (ohne Merges). Neueste zuerst.

Aufruf (nach dem Anlegen eines neuen Tags, vor dem nächsten Commit):
    git fetch --tags && python3 tools/changelog_bauen.py
"""
import pathlib, re, subprocess

WURZEL = pathlib.Path(__file__).resolve().parent.parent
REPO = "https://github.com/ada462790-beep/Bobcine"


def git(*a):
    return subprocess.run(["git", *a], cwd=WURZEL, check=True, capture_output=True, text=True).stdout


def schluessel(t):
    return tuple(int(x) for x in re.findall(r"\d+", t))


tags = sorted((t for t in git("tag", "-l", "v*").split() if re.fullmatch(r"v\d+\.\d+\.\d+", t)), key=schluessel)
teile = [
    "# Änderungen\n",
    "Was sich von Fassung zu Fassung geändert hat, neueste zuerst. Die Programme",
    f"liegen bei den [Veröffentlichungen]({REPO}/releases).\n",
    "Diese Datei entsteht mit `tools/changelog_bauen.py` aus den Notizen in",
    "`docs/versionen/` bzw. aus den Commits zwischen zwei Fassungen.\n",
]
for i in range(len(tags) - 1, -1, -1):
    tag = tags[i]
    datum = git("log", "-1", "--format=%cs", tag).strip()
    teile.append(f"## [{tag[1:]}]({REPO}/releases/tag/{tag}) – {datum}\n")
    notiz = WURZEL / "docs" / "versionen" / f"{tag}.md"
    if notiz.exists():
        text = notiz.read_text(encoding="utf-8").split("\n---", 1)[0].strip()
        # Überschriften eine Stufe tiefer, unter die Fassung.
        text = re.sub(r"^(#+) ", lambda m: "#" + m.group(1) + " ", text, flags=re.M)
        teile.append(text + "\n")
        continue
    bereich = tag if i == 0 else f"{tags[i - 1]}..{tag}"
    zeilen = [z for z in git("log", "--no-merges", "--format=%s", bereich).splitlines() if z.strip()]
    if i == 0:
        zeilen = zeilen[:1]  # vor der ersten Fassung: nur der Stand selbst
        teile.append("Erste Fassung mit Tag.\n")
        continue
    for z in zeilen:
        z = z.strip()
        if len(z) > 220:
            z = z[:217].rstrip() + " …"
        teile.append(f"- {z}")
    teile.append("")
(WURZEL / "CHANGELOG.md").write_text("\n".join(teile).rstrip() + "\n", encoding="utf-8")
print(f"CHANGELOG.md: {len(tags)} Fassungen")
