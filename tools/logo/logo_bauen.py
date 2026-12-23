#!/usr/bin/env python3
# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
"""Zeichnet das Bobcine-Logo („runde Filmspule") und legt alle Formate an.

Die Bildmarke: eine runde Filmspule von vorn. Fünf runde Fenster, eine
Nabe in der Mitte, und in der Nabe – als Achsloch – ein kleines
Abspiel-Dreieck. Das Dreieck ist der Faden zum alten Lumen-Symbol (das ein
Abspiel-Dreieck war) und macht die Spule unverwechselbar, ohne sie zu
überladen. Klein (16 px) liest man nur noch „Scheibe mit Löchern" – genau
das soll man lesen.

Die Geometrie wird hier berechnet und als SVG geschrieben; gerendert wird
mit rsvg-convert, Mehrfach-ICOs baut Pillow aus den einzelnen Grössen.

    python3 tools/logo/logo_bauen.py [ausgabeordner]

Ins Repository verteilt die Dateien tools/symbol_bauen.py.
"""

from __future__ import annotations

import io
import math
import pathlib
import subprocess
import sys

from PIL import Image

HIER = pathlib.Path(__file__).resolve().parent
AUS = pathlib.Path(sys.argv[1]) if len(sys.argv) > 1 else HIER.parent

# ------------------------------------------------------------------ Farben
# Übernommen aus dem früheren Lumen-Symbol und behutsam
# weiterentwickelt: derselbe nachtblaue Grund, derselbe Verlauf von warmem
# Weiss nach kühlem Blau – nur mit einer Zwischenstufe, damit die grössere
# Fläche der Spule nicht fleckig wirkt.
GRUND_OBEN = "#0E1222"
GRUND_UNTEN = "#070914"
SCHEIN = "#5AA0FF"
SPULE = [(0.00, "#FFF8EC"), (0.42, "#BFD8FF"), (1.00, "#4A8FFF")]
# Für helle Untergründe (README im hellen GitHub-Thema): derselbe Verlauf
# eine Stufe tiefer, sonst verschwindet das warme Weiss im Weiss.
SPULE_TIEF = [(0.00, "#7DB0FF"), (0.50, "#4A8FFF"), (1.00, "#2357D6")]
TEXT_DUNKEL = "#0E1222"
TEXT_HELL = "#F0F4FF"

# --------------------------------------------------------------- Geometrie
LOECHER = 5
LOCH_ABSTAND = 0.555   # Lochmitte, Anteil vom Radius
LOCH_R = 0.245         # Lochradius, Anteil vom Radius
NABE_R = 0.235         # sichtbare Nabe (nur in der farbigen Fassung)
DREIECK = 0.175        # „Radius" des Achsloch-Dreiecks


def f(v: float) -> str:
    s = f"{v:.2f}".rstrip("0").rstrip(".")
    return "0" if s == "-0" else s


def kreis(cx, cy, r) -> str:
    return (f"M{f(cx + r)} {f(cy)}"
            f"A{f(r)} {f(r)} 0 1 0 {f(cx - r)} {f(cy)}"
            f"A{f(r)} {f(r)} 0 1 0 {f(cx + r)} {f(cy)}Z")


def rundes_dreieck(cx, cy, r, rund) -> str:
    """Nach rechts zeigendes Dreieck mit gerundeten Ecken. Optisch
    zentriert: ein Dreieck wirkt links-lastig, darum ein Stück nach rechts."""
    cx += r * 0.08
    ecken = [(cx + r * math.cos(a), cy + r * math.sin(a))
             for a in (0, 2 * math.pi / 3, 4 * math.pi / 3)]
    teile = []
    n = len(ecken)
    for i in range(n):
        p0, p1, p2 = ecken[i - 1], ecken[i], ecken[(i + 1) % n]
        # Rundung bei p1: auf beiden Kanten um d zurückgehen.
        d = rund / math.tan(math.radians(30))  # Innenwinkel 60°
        def weg(a, b, l):
            dx, dy = b[0] - a[0], b[1] - a[1]
            L = math.hypot(dx, dy)
            return (a[0] + dx * l / L, a[1] + dy * l / L)
        a = weg(p1, p0, d)
        b = weg(p1, p2, d)
        teile.append((a, b))
    d = f"M{f(teile[0][1][0])} {f(teile[0][1][1])}"
    for i in range(1, n + 1):
        a, b = teile[i % n]
        d += f"L{f(a[0])} {f(a[1])}A{f(rund)} {f(rund)} 0 0 1 {f(b[0])} {f(b[1])}"
    return d + "Z"


def spule_pfad(cx, cy, R, achse=True) -> str:
    """Die ganze Spule als ein Pfad (evenodd): Scheibe minus Fenster minus
    Achsloch."""
    d = kreis(cx, cy, R)
    for i in range(LOECHER):
        a = -math.pi / 2 + i * 2 * math.pi / LOECHER   # ein Fenster oben
        d += kreis(cx + R * LOCH_ABSTAND * math.cos(a),
                   cy + R * LOCH_ABSTAND * math.sin(a), R * LOCH_R)
    if achse:
        d += rundes_dreieck(cx, cy, R * DREIECK, R * 0.035)
    return d


def stops(liste, extra="") -> str:
    return "".join(f'<stop offset="{o}" stop-color="{c}"{extra}/>' for o, c in liste)


def spule_svg(cx, cy, R, id_="s", verlauf=SPULE, glas=True, achse=True) -> tuple[str, str]:
    """Liefert (defs, inhalt) der farbigen Spule. achse=False lässt das
    Achsloch weg – für 16–24 px, wo es nur noch ein grauer Fleck wäre."""
    p = spule_pfad(cx, cy, R, achse)
    defs = (
        f'<linearGradient id="{id_}v" x1="{f(cx - R)}" y1="{f(cy - R)}" '
        f'x2="{f(cx + R)}" y2="{f(cy + R)}" gradientUnits="userSpaceOnUse">'
        f'{stops(verlauf)}</linearGradient>'
        # Glas: oben ein Hauch Licht, nach unten auslaufend.
        f'<linearGradient id="{id_}g" x1="0" y1="{f(cy - R)}" x2="0" y2="{f(cy + R * 0.25)}" '
        f'gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#fff" stop-opacity=".28"/>'
        f'<stop offset="1" stop-color="#fff" stop-opacity="0"/></linearGradient>'
        # Kante: oben eine feine helle Linie, unten eine feine dunkle.
        f'<linearGradient id="{id_}k" x1="0" y1="{f(cy - R)}" x2="0" y2="{f(cy + R)}" '
        f'gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#fff" stop-opacity=".55"/>'
        f'<stop offset=".5" stop-color="#fff" stop-opacity="0"/>'
        f'<stop offset="1" stop-color="#0A1A40" stop-opacity=".25"/></linearGradient>'
        f'<radialGradient id="{id_}n" cx="{f(cx - R * 0.06)}" cy="{f(cy - R * 0.08)}" r="{f(R * NABE_R * 1.3)}" '
        f'gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#fff" stop-opacity=".30"/>'
        f'<stop offset="1" stop-color="#fff" stop-opacity=".06"/></radialGradient>'
        f'<clipPath id="{id_}c"><path clip-rule="evenodd" d="{p}"/></clipPath>'
    )
    inhalt = f'<path fill="url(#{id_}v)" fill-rule="evenodd" d="{p}"/>'
    if glas:
        inhalt += (
            f'<g clip-path="url(#{id_}c)">'
            f'<path fill="url(#{id_}g)" d="{kreis(cx, cy, R)}"/>'
            # Die Nabe: eine leicht erhabene Scheibe um das Achsloch.
            f'<circle cx="{f(cx)}" cy="{f(cy)}" r="{f(R * NABE_R)}" fill="url(#{id_}n)"/>'
            f'<circle cx="{f(cx)}" cy="{f(cy)}" r="{f(R * NABE_R)}" fill="none" '
            f'stroke="#0A1A40" stroke-opacity=".10" stroke-width="{f(R * 0.012)}"/>'
            f'<circle cx="{f(cx)}" cy="{f(cy)}" r="{f(R * 0.994)}" fill="none" '
            f'stroke="url(#{id_}k)" stroke-width="{f(R * 0.014)}"/>'
            f'</g>'
        )
    return defs, inhalt


def svg(w, h, defs, inhalt, titel="Bobcine") -> str:
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {f(w)} {f(h)}" '
            f'width="{f(w)}" height="{f(h)}"><title>{titel}</title>'
            f'<defs>{defs}</defs>{inhalt}</svg>\n')


def grund(w, h, id_="b", schein=True, gx=None, gy=None, gr=None) -> tuple[str, str]:
    gx = w / 2 if gx is None else gx
    gy = h / 2 if gy is None else gy
    gr = min(w, h) * 0.55 if gr is None else gr
    defs = (f'<linearGradient id="{id_}l" x1="0" y1="0" x2="0" y2="{f(h)}" gradientUnits="userSpaceOnUse">'
            f'<stop offset="0" stop-color="{GRUND_OBEN}"/><stop offset="1" stop-color="{GRUND_UNTEN}"/>'
            f'</linearGradient>'
            f'<radialGradient id="{id_}r" cx="{f(gx)}" cy="{f(gy)}" r="{f(gr)}" gradientUnits="userSpaceOnUse">'
            f'<stop offset="0" stop-color="{SCHEIN}" stop-opacity=".24"/>'
            f'<stop offset=".55" stop-color="{SCHEIN}" stop-opacity=".07"/>'
            f'<stop offset="1" stop-color="{SCHEIN}" stop-opacity="0"/></radialGradient>')
    inhalt = f'<rect width="{f(w)}" height="{f(h)}" fill="url(#{id_}l)"/>'
    if schein:
        inhalt += f'<rect width="{f(w)}" height="{f(h)}" fill="url(#{id_}r)"/>'
    return defs, inhalt


def gerundetes_quadrat(x, y, s, r) -> str:
    """Apple-Vorlage macOS: 824er Fläche, Eckradius 185,4 (bei 1024)."""
    return (f"M{f(x + r)} {f(y)}H{f(x + s - r)}A{f(r)} {f(r)} 0 0 1 {f(x + s)} {f(y + r)}"
            f"V{f(y + s - r)}A{f(r)} {f(r)} 0 0 1 {f(x + s - r)} {f(y + s)}"
            f"H{f(x + r)}A{f(r)} {f(r)} 0 0 1 {f(x)} {f(y + s - r)}"
            f"V{f(y + r)}A{f(r)} {f(r)} 0 0 1 {f(x + r)} {f(y)}Z")


def squircle(x, y, s, n=5.0, punkte=240) -> str:
    """Abgerundetes Quadrat mit stetiger Krümmung (Superellipse), wie Apple
    es für App-Symbole nutzt."""
    cx, cy, a = x + s / 2, y + s / 2, s / 2
    d = ""
    for i in range(punkte):
        t = 2 * math.pi * i / punkte
        c, si = math.cos(t), math.sin(t)
        px = cx + a * math.copysign(abs(c) ** (2 / n), c)
        py = cy + a * math.copysign(abs(si) ** (2 / n), si)
        d += ("M" if i == 0 else "L") + f"{f(px)} {f(py)}"
    return d + "Z"


# ---------------------------------------------------------------- Schrift

def schriftzug(text, x, grundlinie, versalhoehe, farbe, sperren=0.0) -> tuple[str, float]:
    """Text als Pfade aus Inter Display SemiBold (SIL OFL 1.1).
    Liefert (svg-Pfad, Breite)."""
    from fontTools.pens.svgPathPen import SVGPathPen
    from fontTools.pens.transformPen import TransformPen
    from fontTools.ttLib import TTFont

    font = TTFont("/usr/share/fonts/opentype/inter/InterDisplay-SemiBold.otf")
    gs = font.getGlyphSet()
    cmap = font.getBestCmap()
    cap = font["OS/2"].sCapHeight
    k = versalhoehe / cap
    # Paar-Unterschneidung aus GPOS wäre schöner; bei „Bobcine" genügt eine
    # kleine Korrektur zwischen B und o.
    korrektur = {("B", "o"): -12}
    pen = SVGPathPen(gs)
    lauf = 0.0
    vorher = None
    for z in text:
        g = cmap[ord(z)]
        if vorher:
            lauf += korrektur.get((vorher, z), 0)
        tp = TransformPen(pen, (k, 0, 0, -k, x + lauf * k, grundlinie))
        gs[g].draw(tp)
        lauf += gs[g].width + sperren
        vorher = z
    breite = (lauf - sperren) * k
    return f'<path fill="{farbe}" d="{pen.getCommands()}"/>', breite


# ---------------------------------------------------------------- Ausgabe

def schreibe(pfad: pathlib.Path, text: str):
    pfad.parent.mkdir(parents=True, exist_ok=True)
    pfad.write_text(text, encoding="utf-8")


def render(svg_text: str, w: int, h: int | None = None) -> Image.Image:
    h = h or w
    png = subprocess.run(["rsvg-convert", "-w", str(w), "-h", str(h), "-f", "png"],
                         input=svg_text.encode(), capture_output=True, check=True).stdout
    return Image.open(io.BytesIO(png)).convert("RGBA")


def png(bild: Image.Image, pfad: pathlib.Path, modus="RGBA"):
    pfad.parent.mkdir(parents=True, exist_ok=True)
    if modus == "RGB" and bild.mode == "RGBA":
        weiss = Image.new("RGBA", bild.size, GRUND_UNTEN)
        bild = Image.alpha_composite(weiss, bild)
    bild.convert(modus).save(pfad, "PNG", optimize=True)


def ico(bilder: list[Image.Image], pfad: pathlib.Path):
    pfad.parent.mkdir(parents=True, exist_ok=True)
    bilder = sorted(bilder, key=lambda b: b.size[0], reverse=True)
    bilder[0].save(pfad, format="ICO", sizes=[b.size for b in bilder],
                   append_images=bilder[1:])


# --------------------------------------------------------- die Varianten

def symbol_svg(verlauf=SPULE, id_="s") -> str:
    """bobcine.svg – nur die Spule, transparent, 512er Raster."""
    d, i = spule_svg(256, 256, 240, id_, verlauf)
    return svg(512, 512, d, i)


def einfarbig_svg(farbe="#000") -> str:
    return svg(512, 512, "", f'<path fill="{farbe}" fill-rule="evenodd" d="{spule_pfad(256, 256, 240)}"/>')


def kachel_svg(groesse=1024, spule_anteil=0.335, form="voll", achse=True) -> str:
    """App-Symbol: nachtblauer Grund, Schein, Spule. form = voll (iOS,
    randlos), rund (Web/Android-Legacy: gerundetes Quadrat), mac (Apple-
    Raster mit Rand und Schatten)."""
    g = groesse
    if form == "mac":
        # macOS-Raster (1024): Fläche 824 × 824, 100 Rand, Schatten nach unten.
        s, o = g * 824 / 1024, g * 100 / 1024
        bd, bi = grund(g, g, gy=g * 0.5)
        sd2, si2 = spule_svg(g / 2, g / 2, s * spule_anteil, "s", achse=achse)
        form_d = gerundetes_quadrat(o, o, s, s * 185.4 / 824)
        defs = (bd + sd2 +
                f'<clipPath id="q"><path d="{form_d}"/></clipPath>'
                f'<filter id="sch" x="-20%" y="-20%" width="140%" height="150%">'
                f'<feGaussianBlur stdDeviation="{f(g * 0.012)}"/></filter>'
                f'<linearGradient id="rand" x1="0" y1="{f(o)}" x2="0" y2="{f(o + s)}" gradientUnits="userSpaceOnUse">'
                f'<stop offset="0" stop-color="#fff" stop-opacity=".16"/>'
                f'<stop offset=".35" stop-color="#fff" stop-opacity="0"/></linearGradient>')
        inhalt = (f'<path d="{form_d}" fill="#000" opacity=".32" transform="translate(0 {f(g * 0.012)})" filter="url(#sch)"/>'
                  f'<g clip-path="url(#q)">{bi}{si2}</g>'
                  f'<path d="{form_d}" fill="none" stroke="url(#rand)" stroke-width="{f(g * 0.003)}"/>')
        return svg(g, g, defs, inhalt)
    bd, bi = grund(g, g)
    sd, si = spule_svg(g / 2, g / 2, g * spule_anteil, "s", achse=achse)
    if form == "rund":
        r = g * 0.2237
        defs = bd + sd + f'<clipPath id="q"><rect width="{g}" height="{g}" rx="{f(r)}"/></clipPath>'
        return svg(g, g, defs, f'<g clip-path="url(#q)">{bi}{si}</g>')
    return svg(g, g, bd + sd, bi + si)


def wortmarke_svg(hell_auf_dunkel=False) -> str:
    """Spule + „Bobcine". Höhe 200, Breite ergibt sich."""
    h = 200
    R = 84
    cx, cy = 16 + R, h / 2
    versal = 92
    verlauf = SPULE if hell_auf_dunkel else SPULE_TIEF
    sd, si = spule_svg(cx, cy, R, "s", verlauf)
    x = cx + R + 44
    text, breite = schriftzug("Bobcine", x, cy + versal / 2, versal,
                              TEXT_HELL if hell_auf_dunkel else TEXT_DUNKEL, sperren=-8)
    w = x + breite + 20
    return svg(w, h, sd, si + text, "Bobcine")


def banner_svg(w, h, mitte=False) -> str:
    """Breites Bild mit Spule und Schriftzug: Android-TV-Banner, tvOS-Top-Shelf."""
    # Erst messen, dann setzen: Breite des Schriftzugs je Einheit Versalhöhe.
    _, je = schriftzug("Bobcine", 0, 0, 1.0, TEXT_HELL, sperren=-8)
    R = h * (0.25 if not mitte else 0.17)
    # Alles zusammen darf höchstens 78 % der Breite belegen (TV-Banner:
    # Android schneidet nichts ab, aber am Rand wirkt es gedrängt).
    R = min(R, w * 0.78 / (2 + 0.52 + 1.02 * je))
    versal = R * 1.02
    breite = versal * je
    abstand = R * 0.52
    gesamt = 2 * R + abstand + breite
    x0 = (w - gesamt) / 2
    cx, cy = x0 + R, h / 2
    bd, bi = grund(w, h, gx=cx, gy=cy, gr=R * 3.2)
    sd, si = spule_svg(cx, cy, R, "s")
    text, _ = schriftzug("Bobcine", cx + R + abstand, cy + versal / 2, versal, TEXT_HELL, sperren=-8)
    return svg(w, h, bd + sd, bi + si + text)


def tv_ebenen(w, h) -> tuple[str, str]:
    bd, bi = grund(w, h, gr=h * 0.75)
    hinten = svg(w, h, bd, bi)
    R = h * 0.34
    sd, si = spule_svg(w / 2, h / 2, R, "s")
    vorn = svg(w, h, sd, si)
    return hinten, vorn


# ------------------------------------------------------- Android-Vektoren

def vd_spule(cx, cy, R, fuellung: str) -> str:
    return (f'    <path\n        android:fillType="evenOdd"\n'
            f'        android:pathData="{spule_pfad(cx, cy, R)}"{fuellung}')


def android_vektoren(ziel: pathlib.Path):
    kopf = ('<?xml version="1.0" encoding="utf-8"?>\n'
            '<!-- Bobcine – erzeugt von logo_bauen.py, nicht von Hand ändern. -->\n')
    # Vordergrund: Spule in der sicheren Zone (Kreis Ø 66 dp von 108).
    R = 30.0
    vorn = (kopf +
            '<vector xmlns:android="http://schemas.android.com/apk/res/android"\n'
            '    xmlns:aapt="http://schemas.android.com/aapt"\n'
            '    android:width="108dp" android:height="108dp"\n'
            '    android:viewportWidth="108" android:viewportHeight="108">\n' +
            vd_spule(54, 54, R, '>\n') +
            '        <aapt:attr name="android:fillColor">\n'
            f'            <gradient android:type="linear" android:startX="{f(54 - R)}" android:startY="{f(54 - R)}"\n'
            f'                android:endX="{f(54 + R)}" android:endY="{f(54 + R)}">\n' +
            "".join(f'                <item android:offset="{o}" android:color="{c}"/>\n' for o, c in SPULE) +
            '            </gradient>\n        </aapt:attr>\n    </path>\n</vector>\n')
    hinten = (kopf +
              '<vector xmlns:android="http://schemas.android.com/apk/res/android"\n'
              '    xmlns:aapt="http://schemas.android.com/aapt"\n'
              '    android:width="108dp" android:height="108dp"\n'
              '    android:viewportWidth="108" android:viewportHeight="108">\n'
              '    <path android:pathData="M0,0h108v108h-108z">\n'
              '        <aapt:attr name="android:fillColor">\n'
              '            <gradient android:type="linear" android:startX="0" android:startY="0"\n'
              '                android:endX="0" android:endY="108">\n'
              f'                <item android:offset="0" android:color="{GRUND_OBEN}"/>\n'
              f'                <item android:offset="1" android:color="{GRUND_UNTEN}"/>\n'
              '            </gradient>\n        </aapt:attr>\n    </path>\n'
              '    <path android:pathData="M0,0h108v108h-108z">\n'
              '        <aapt:attr name="android:fillColor">\n'
              '            <gradient android:type="radial" android:centerX="54" android:centerY="54"\n'
              '                android:gradientRadius="60">\n'
              f'                <item android:offset="0" android:color="#3D{SCHEIN[1:]}"/>\n'
              f'                <item android:offset="0.55" android:color="#12{SCHEIN[1:]}"/>\n'
              f'                <item android:offset="1" android:color="#00{SCHEIN[1:]}"/>\n'
              '            </gradient>\n        </aapt:attr>\n    </path>\n</vector>\n')
    mono = (kopf +
            '<!-- Monochrom-Ebene (Android 13, „Designfarben"). Nur die Form zählt. -->\n'
            '<vector xmlns:android="http://schemas.android.com/apk/res/android"\n'
            '    android:width="108dp" android:height="108dp"\n'
            '    android:viewportWidth="108" android:viewportHeight="108">\n' +
            vd_spule(54, 54, R, '\n        android:fillColor="#FFFFFFFF" />\n') + '</vector>\n')
    benachr = (kopf +
               '<!-- Benachrichtigungs-Symbol: weiss, Android färbt selbst. -->\n'
               '<vector xmlns:android="http://schemas.android.com/apk/res/android"\n'
               '    android:width="24dp" android:height="24dp"\n'
               '    android:viewportWidth="24" android:viewportHeight="24">\n' +
               vd_spule(12, 12, 10.5, '\n        android:fillColor="#FFFFFFFF" />\n') + '</vector>\n')
    adaptiv = ('<?xml version="1.0" encoding="utf-8"?>\n'
               '<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">\n'
               '    <background android:drawable="@drawable/ic_launcher_background" />\n'
               '    <foreground android:drawable="@drawable/ic_launcher_foreground" />\n'
               '    <monochrome android:drawable="@drawable/ic_launcher_monochrome" />\n'
               '</adaptive-icon>\n')
    d = ziel / "drawable"
    schreibe(d / "ic_launcher_foreground.xml", vorn)
    schreibe(d / "ic_launcher_background.xml", hinten)
    schreibe(d / "ic_launcher_monochrome.xml", mono)
    schreibe(d / "ic_stat_bobcine.xml", benachr)
    schreibe(ziel / "mipmap-anydpi" / "ic_launcher.xml", adaptiv)
    schreibe(ziel / "mipmap-anydpi" / "ic_launcher_round.xml", adaptiv)
    return vorn, hinten, mono, benachr


# ----------------------------------------------------------------- Haupt

def main():
    AUS.mkdir(parents=True, exist_ok=True)
    s = symbol_svg()
    schreibe(AUS / "bobcine.svg", s)
    schreibe(AUS / "bobcine-auf-hell.svg", symbol_svg(SPULE_TIEF))
    schreibe(AUS / "bobcine-einfarbig.svg", einfarbig_svg())
    schreibe(AUS / "bobcine-wortmarke.svg", wortmarke_svg(False))
    schreibe(AUS / "bobcine-wortmarke-dunkel.svg", wortmarke_svg(True))
    kachel = kachel_svg(1024)
    schreibe(AUS / "bobcine-kachel.svg", kachel)
    mac = kachel_svg(1024, form="mac")
    schreibe(AUS / "bobcine-macos.svg", mac)
    rund = kachel_svg(1024, form="rund")

    # Für kleine Grössen sitzt die Spule grösser in der Kachel – bei 16 px
    # zählt jeder Pixel.
    kachel_klein = kachel_svg(1024, spule_anteil=0.40, form="rund")
    kachel_winzig = kachel_svg(1024, spule_anteil=0.40, form="rund", achse=False)
    sym_winzig = svg(512, 512, *spule_svg(256, 256, 240, "s", achse=False))

    # PNG-Grössen
    p = AUS / "png"
    for n in (16, 32, 48, 64, 128, 180, 192, 256, 512, 1024):
        png(render(s if n > 24 else sym_winzig, n), p / f"bobcine-{n}.png")
        png(render(rund if n > 48 else kachel_klein if n > 24 else kachel_winzig, n),
            p / f"bobcine-kachel-{n}.png")

    # Web
    w = AUS / "web"
    fav = [render(kachel_winzig if n <= 24 else kachel_klein, n) for n in (16, 32, 48)]
    ico(fav, w / "favicon.ico")
    png(fav[0], w / "favicon-16.png")
    png(fav[1], w / "favicon-32.png")
    png(render(kachel, 180), w / "apple-touch-icon.png", "RGB")
    png(render(rund, 192), w / "symbol-192.png")
    png(render(rund, 512), w / "symbol-512.png")
    schreibe(w / "safari-pinned-tab.svg", einfarbig_svg("#000"))
    schreibe(w / "favicon.svg", kachel_klein)

    # Windows
    win = AUS / "windows"
    ico([render(kachel_winzig if n <= 24 else kachel_klein if n <= 48 else rund, n) for n in (256, 128, 64, 48, 40, 32, 24, 20, 16)],
        win / "bobcine.ico")
    png(render(rund, 512), win / "symbol.png")

    # Apple
    a = AUS / "apple"
    png(render(kachel, 1024), a / "AppIcon.appiconset" / "bobcine-1024.png", "RGB")
    for n in (16, 32, 64, 128, 256, 512, 1024):
        quelle = mac if n > 32 else kachel_svg(1024, form="mac", achse=False)
        png(render(quelle, n), a / "AppIcon.appiconset" / f"mac-{n}.png")
    for name, (bw, bh) in (("App Icon - App Store", (1280, 768)), ("App Icon", (400, 240))):
        hinten, vorn = tv_ebenen(bw, bh)
        o = a / "tvOS" / f"{name}.imagestack"
        png(render(hinten, bw, bh), o / "Back.imagestacklayer/Content.imageset/back.png", "RGB")
        png(render(vorn, bw, bh), o / "Front.imagestacklayer/Content.imageset/front.png")
        if bw == 400:  # @2x für den Simulator/Apple TV 4K
            hinten2, vorn2 = tv_ebenen(800, 480)
            png(render(hinten2, 800, 480), o / "Back.imagestacklayer/Content.imageset/back@2x.png", "RGB")
            png(render(vorn2, 800, 480), o / "Front.imagestacklayer/Content.imageset/front@2x.png")
    png(render(banner_svg(1920, 720, mitte=True), 1920, 720),
        a / "tvOS" / "Top Shelf Image.imageset" / "topshelf.png", "RGB")
    png(render(banner_svg(2320, 720, mitte=True), 2320, 720),
        a / "tvOS" / "Top Shelf Image Wide.imageset" / "topshelf-wide.png", "RGB")
    # @2x für das Apple TV 4K — sonst vergrössert es das Bild ganz oben
    # unscharf. Dieselbe Zeichnung, doppelt so fein gerendert.
    png(render(banner_svg(1920, 720, mitte=True), 3840, 1440),
        a / "tvOS" / "Top Shelf Image.imageset" / "topshelf@2x.png", "RGB")
    png(render(banner_svg(2320, 720, mitte=True), 4640, 1440),
        a / "tvOS" / "Top Shelf Image Wide.imageset" / "topshelf-wide@2x.png", "RGB")

    # Android
    an = AUS / "android"
    res = an / "res"
    vorn, hinten, mono, benachr = android_vektoren(res)
    # PNG-Ersatz (falls Vektoren nicht gewollt) + Legacy-Symbole
    R108 = 30.0
    sd, si = spule_svg(54, 54, R108, "s", glas=False)
    vorn_svg = svg(108, 108, sd, si)
    bd, bi = grund(108, 108, gr=60)
    hinten_svg = svg(108, 108, bd, bi)
    mono_svg = svg(108, 108, "", f'<path fill="#fff" fill-rule="evenodd" d="{spule_pfad(54, 54, R108)}"/>')
    stat_svg = svg(24, 24, "", f'<path fill="#fff" fill-rule="evenodd" d="{spule_pfad(12, 12, 10.5)}"/>')
    for dichte, fak in (("mdpi", 1), ("hdpi", 1.5), ("xhdpi", 2), ("xxhdpi", 3), ("xxxhdpi", 4)):
        n = round(108 * fak)
        png(render(vorn_svg, n), res / f"mipmap-{dichte}/ic_launcher_foreground.png")
        png(render(hinten_svg, n), res / f"mipmap-{dichte}/ic_launcher_background.png")
        png(render(mono_svg, n), res / f"mipmap-{dichte}/ic_launcher_monochrome.png")
        l = round(48 * fak)
        png(render(kachel_svg(1024, spule_anteil=0.36, form="rund"), l), res / f"mipmap-{dichte}/ic_launcher.png")
        rb = render(kachel_svg(1024, spule_anteil=0.36), l)
        maske = render(svg(l, l, "", f'<circle cx="{l/2}" cy="{l/2}" r="{l/2}" fill="#fff"/>'), l).split()[3]
        rb.putalpha(maske)
        png(rb, res / f"mipmap-{dichte}/ic_launcher_round.png")
        png(render(stat_svg, round(24 * fak)), res / f"drawable-{dichte}/ic_stat_bobcine.png")
    png(render(banner_svg(320, 180), 320, 180), res / "drawable-xhdpi/tv_banner.png", "RGB")
    png(render(banner_svg(480, 270), 480, 270), res / "drawable-xxhdpi/tv_banner.png", "RGB")
    png(render(kachel, 512), an / "symbol-512.png", "RGB")

    # Vorschau: alles auf einen Blick
    vorschau(AUS)
    print("Fertig:", AUS)


def vorschau(aus: pathlib.Path):
    """Zwei Übersichtsbilder zum Ansehen – nicht zum Einbauen."""
    v = aus / "vorschau"
    v.mkdir(exist_ok=True)
    hell = (aus / "bobcine-auf-hell.svg").read_text()

    # 1) Kleine Grössen: links in Originalgrösse, daneben 4-fach (nächster
    #    Nachbar), damit man die Pixel sieht. Oben dunkel, unten hell.
    blatt = Image.new("RGBA", (980, 760), "#1b1d24")
    blatt.paste(Image.new("RGBA", (980, 380), "#f4f5f7"), (0, 380))
    x = 20
    for n in (16, 32, 48, 64):
        m = 4
        kachel = Image.open(aus / f"png/bobcine-kachel-{n}.png").convert("RGBA")
        dunkel = Image.open(aus / f"png/bobcine-{n}.png").convert("RGBA")
        auf_hell = render(hell, n)
        blatt.alpha_composite(kachel, (x, 20))
        blatt.alpha_composite(dunkel, (x + n + 10, 20))
        blatt.alpha_composite(kachel.resize((n * m, n * m), Image.NEAREST), (x, 40 + n))
        blatt.alpha_composite(kachel, (x, 400))
        blatt.alpha_composite(auf_hell, (x + n + 10, 400))
        blatt.alpha_composite(auf_hell.resize((n * m, n * m), Image.NEAREST), (x, 420 + n))
        x += n * m + 24
    blatt.save(v / "klein-vergroessert.png")

    # 2) Übersicht der grossen Formate.
    b = Image.new("RGBA", (1240, 900), "#5a5d66")
    def setze(pfad, xy, breite=None):
        bild = Image.open(aus / pfad).convert("RGBA")
        if breite:
            bild = bild.resize((breite, round(bild.height * breite / bild.width)), Image.LANCZOS)
        b.alpha_composite(bild, xy)
    setze("apple/AppIcon.appiconset/bobcine-1024.png", (20, 20), 260)
    setze("apple/AppIcon.appiconset/mac-1024.png", (300, 20), 260)
    setze("android/res/drawable-xxhdpi/tv_banner.png", (580, 20), 320)
    setze("png/bobcine-kachel-512.png", (920, 20), 260)
    setze("apple/tvOS/Top Shelf Image.imageset/topshelf.png", (20, 300), 590)
    setze("apple/tvOS/Top Shelf Image Wide.imageset/topshelf-wide.png", (630, 300), 590)
    setze("apple/tvOS/App Icon - App Store.imagestack/Back.imagestacklayer/Content.imageset/back.png", (20, 540), 400)
    setze("apple/tvOS/App Icon - App Store.imagestack/Front.imagestacklayer/Content.imageset/front.png", (20, 540), 400)
    def wortmarke(name):
        # Höhe aus der viewBox ableiten – rsvg-convert verzerrt sonst, wenn
        # Breite und Höhe nicht zum Seitenverhältnis passen.
        t = (aus / name).read_text()
        vb = [float(z) for z in t.split('viewBox="')[1].split('"')[0].split()]
        hoehe = 90
        return render(t, round(360), round(360 * vb[3] / vb[2])) if 360 * vb[3] / vb[2] <= hoehe \
            else render(t, round(hoehe * vb[2] / vb[3]), hoehe)
    wm = wortmarke("bobcine-wortmarke.svg")
    weiss = Image.new("RGBA", (380, 110), "#ffffff")
    weiss.alpha_composite(wm, ((380 - wm.width) // 2, (110 - wm.height) // 2))
    b.alpha_composite(weiss, (440, 540))
    wmd = wortmarke("bobcine-wortmarke-dunkel.svg")
    dunkel = Image.new("RGBA", (380, 110), "#0d1117")
    dunkel.alpha_composite(wmd, ((380 - wmd.width) // 2, (110 - wmd.height) // 2))
    b.alpha_composite(dunkel, (440, 670))
    setze("android/res/mipmap-xxxhdpi/ic_launcher_round.png", (840, 540), 150)
    setze("android/res/mipmap-xxxhdpi/ic_launcher_monochrome.png", (1010, 520), 190)
    setze("android/res/drawable-xxxhdpi/ic_stat_bobcine.png", (850, 720))
    setze("png/bobcine-128.png", (960, 720), 128)
    b.save(v / "uebersicht.png")


if __name__ == "__main__":
    main()
