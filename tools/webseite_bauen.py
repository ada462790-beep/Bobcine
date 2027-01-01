# Bobcine — eigener Streaming-Server fürs Heimnetz.
# Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
#
# Proprietär – siehe LICENSE.
# SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

"""Baut die statische Webseite bobcine.com in den Ordner webseite/.

Aufruf (aus dem Repository):  python3 tools/webseite_bauen.py

Nur die Python-Standardbibliothek. Erzeugt alle HTML-Seiten auf Deutsch
(Hauptsprache, Schweizer Schreibweise mit „ss“) und Englisch (unter /en/)
aus den Texten unten. Stil, Bilder und Dateien liegen fest in webseite/
(assets/, bilder/, dateien/) und werden hier nicht angefasst.

Die Seite lädt nichts von fremden Servern: keine Skripte, keine Schriften,
keine Tracker, keine Cookies. Es gibt kein JavaScript.

EINE STELLE ZUM UMSTELLEN: RELEASE_REPO unten. Danach dieses Skript
erneut laufen lassen und den Ordner webseite/ neu hochladen.
"""

import html
import os
import re

# ----------------------------------------------------------------------------
# Einstellungen
# ----------------------------------------------------------------------------

# Woher die Downloads kommen (GitHub-Releases, jeweils die neueste
# Veröffentlichung). Später: "ada462790-beep/bobcine-releases".
RELEASE_REPO = "ada462790-beep/Bobcine"

# Das öffentliche Docker-Abbild.
ABBILD = "ghcr.io/ada462790-beep/bobcine:latest"

# Die Adresse der Webseite (für kanonische Links und Vorschaubilder).
WEBSEITE = "https://bobcine.com"

# ----------------------------------------------------------------------------

WURZEL = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ZIEL = os.path.join(WURZEL, "webseite")

RELEASES = f"https://github.com/{RELEASE_REPO}/releases/latest"
APK_HANDY = f"{RELEASES}/download/bobcine-handy.apk"
APK_TV = f"{RELEASES}/download/bobcine-fernseher.apk"
ISSUES = f"https://github.com/{RELEASE_REPO}/issues"

KOPF_KOMMENTAR = """<!--
  © 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
  SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
  Erzeugt von tools/webseite_bauen.py – Änderungen dort vornehmen.
-->"""

# Seiten: Schlüssel → (deutscher Pfad, englischer Pfad)
SEITEN = {
    "start": ("", "en/"),
    "download": ("download/", "en/download/"),
    "preise": ("preise/", "en/pricing/"),
    "anleitung": ("anleitung/", "en/guide/"),
    "faq": ("faq/", "en/faq/"),
    "impressum": ("impressum/", "en/legal-notice/"),
    "datenschutz": ("datenschutz/", "en/privacy/"),
    "lizenz": ("lizenz/", "en/license/"),
}

NAV = {
    "de": [("start", "Übersicht"), ("download", "Download"), ("preise", "Preise"),
           ("anleitung", "Anleitung"), ("faq", "Fragen")],
    "en": [("start", "Overview"), ("download", "Download"), ("preise", "Pricing"),
           ("anleitung", "Guide"), ("faq", "FAQ")],
}

# ----------------------------------------------------------------------------
# Symbole (eigene, einfache Linien-Symbole, 24 × 24)
# ----------------------------------------------------------------------------

def _svg(pfade):
    return ('<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" '
            'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">'
            + pfade + "</svg>")

SYM = {
    "reihe": _svg('<rect x="3" y="6" width="12" height="15" rx="2"/><path d="M7 3h10a2 2 0 0 1 2 2v12"/><path d="M21 7v11"/>'),
    "wunsch": _svg('<circle cx="12" cy="12" r="9"/><path d="M12 8v8M8 12h8"/>'),
    "gemeinsam": _svg('<circle cx="9" cy="8" r="3.2"/><path d="M3 20c0-3.3 2.7-6 6-6s6 2.7 6 6"/><circle cx="17" cy="9" r="2.6"/><path d="M16 14.2c2.9.2 5 2.6 5 5.8"/>'),
    "download": _svg('<path d="M12 3v12"/><path d="M7 10l5 5 5-5"/><path d="M4 20h16"/>'),
    "geraete": _svg('<rect x="2" y="4" width="15" height="11" rx="1.6"/><path d="M6 19h7"/><rect x="18" y="8" width="4.5" height="11" rx="1.2"/>'),
    "unterwegs": _svg('<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3c2.5 2.6 3.8 5.6 3.8 9s-1.3 6.4-3.8 9c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3z"/>'),
    "kind": _svg('<path d="M12 3l7 3v5c0 4.6-3 8.4-7 10-4-1.6-7-5.4-7-10V6l7-3z"/><path d="M9 12l2 2 4-4"/>'),
    "abspielen": _svg('<circle cx="12" cy="12" r="9"/><path d="M10 8.5l5.5 3.5-5.5 3.5z"/>'),
    "schloss": _svg('<rect x="4.5" y="10.5" width="15" height="10" rx="2"/><path d="M8 10.5V7.5a4 4 0 0 1 8 0v3"/>'),
    "server": _svg('<rect x="3.5" y="3.5" width="17" height="7" rx="1.8"/><rect x="3.5" y="13.5" width="17" height="7" rx="1.8"/><path d="M7.5 7h.01M7.5 17h.01"/>'),
    "umzug": _svg('<path d="M4 8h13"/><path d="M14 4l4 4-4 4"/><path d="M20 16H7"/><path d="M10 12l-4 4 4 4"/>'),
    "auge": _svg('<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><path d="M4 20L20 4"/>'),
    "docker": _svg('<path d="M3 12.5h16.5c.5 3.5-2.5 7-8 7-4.6 0-7.6-2.6-8.5-7z"/><path d="M5 12.5V9h3v3.5M8 12.5V9h3v3.5M11 12.5V9h3v3.5M8 9V5.5h3V9M17 11c.6-1 1.8-1.6 3.5-1.3"/>'),
    "windows": _svg('<path d="M3.5 5.6L10.5 4.6v6.9h-7zM12.5 4.3L20.5 3v8.5h-8zM3.5 13.5h7v6.9l-7-1zM12.5 13.5h8V21l-8-1.2z"/>'),
    "android": _svg('<path d="M5 10.5a7 7 0 0 1 14 0V18H5z"/><path d="M7.5 5l-1.5-2M16.5 5l1.5-2"/><path d="M9.5 8h.01M14.5 8h.01"/><path d="M8 18v3M16 18v3"/>'),
    "apple": _svg('<rect x="6.5" y="2.5" width="11" height="19" rx="2.5"/><path d="M10.5 18.5h3"/>'),
    "paket": _svg('<path d="M12 2.8l8 4.4v9.6l-8 4.4-8-4.4V7.2z"/><path d="M4 7.2l8 4.4 8-4.4M12 11.6V21"/>'),
    "pruefen": _svg('<path d="M12 3l7 3v5c0 4.6-3 8.4-7 10-4-1.6-7-5.4-7-10V6l7-3z"/><path d="M9 12l2 2 4-4"/>'),
}

# ----------------------------------------------------------------------------
# Hilfen
# ----------------------------------------------------------------------------

def pfad(sprache, schluessel):
    return SEITEN[schluessel][0 if sprache == "de" else 1]


def rel(von, nach):
    """Relativer Link von einer Seite (Pfad wie "en/faq/") zu einem Ziel."""
    tiefe = von.count("/")
    vorne = "../" * tiefe
    ziel = vorne + nach
    return ziel if ziel else "./"


def ph(text):
    """Ein deutlich markierter Platzhalter, der vor dem Livegang ersetzt werden muss."""
    return f'<span class="platzhalter">{text}</span>'


def esc(t):
    return html.escape(t, quote=False)


def bild(seite, name_hell, name_dunkel, alt, breite, hoehe, laden="lazy", mobil=None):
    """<picture> mit heller und dunkler Fassung (folgt der Systemeinstellung)."""
    b = rel(seite, "bilder/")
    q = []
    if mobil:
        mh, md = mobil
        q.append(f'<source media="(max-width: 600px) and (prefers-color-scheme: dark)" srcset="{b}{md}">')
        q.append(f'<source media="(max-width: 600px)" srcset="{b}{mh}">')
    q.append(f'<source media="(prefers-color-scheme: dark)" srcset="{b}{name_dunkel}">')
    return (f'<picture>{"".join(q)}<img src="{b}{name_hell}" alt="{alt}" width="{breite}" '
            f'height="{hoehe}" loading="{laden}" decoding="async"></picture>')


def wortmarke(seite, hoehe_klasse=""):
    b = rel(seite, "bilder/")
    return (f'<picture><source media="(prefers-color-scheme: dark)" srcset="{b}wortmarke-dunkel.svg">'
            f'<img src="{b}wortmarke.svg" alt="Bobcine" width="712" height="200"></picture>')


# ----------------------------------------------------------------------------
# Rahmen: Kopf, Navigation, Fuss
# ----------------------------------------------------------------------------

def rahmen(sprache, schluessel, titel, beschreibung, inhalt, seite_override=None):
    seite = seite_override if seite_override is not None else pfad(sprache, schluessel)
    andere = "en" if sprache == "de" else "de"
    a = rel(seite, "assets/")
    de_url = WEBSEITE + "/" + (pfad("de", schluessel) if schluessel else "")
    en_url = WEBSEITE + "/" + (pfad("en", schluessel) if schluessel else "en/")
    kanonisch = de_url if sprache == "de" else en_url

    def navlinks(liste_klasse=""):
        teile = []
        for k, name in NAV[sprache]:
            aktuell = ' aria-current="page"' if k == schluessel else ""
            teile.append(f'<a href="{rel(seite, pfad(sprache, k))}"{aktuell}>{name}</a>')
        return "".join(teile)

    if schluessel:
        ziel_andere = rel(seite, pfad(andere, schluessel))
    else:
        ziel_andere = rel(seite, "" if andere == "de" else "en/")
    sprachlink = (f'<a class="sprache" href="{ziel_andere}" hreflang="{andere}" lang="{andere}" '
                  f'aria-label="{"English" if andere == "en" else "Deutsch"}">{andere.upper()}</a>')

    t = TEXTE[sprache]
    titel_voll = f"{titel} – Bobcine" if schluessel != "start" else titel

    fuss_spalten = [
        (t["fuss_produkt"], [("start", NAV[sprache][0][1]), ("download", "Download"),
                             ("preise", NAV[sprache][2][1])]),
        (t["fuss_hilfe"], [("anleitung", NAV[sprache][3][1]), ("faq", NAV[sprache][4][1])]),
        (t["fuss_rechtliches"], [("impressum", t["impressum"]), ("datenschutz", t["datenschutz"]),
                                 ("lizenz", t["lizenz"])]),
    ]
    spalten = ""
    for kopf, links in fuss_spalten:
        li = "".join(f'<li><a href="{rel(seite, pfad(sprache, k))}">{n}</a></li>' for k, n in links)
        spalten += f'<div><h2>{kopf}</h2><ul>{li}</ul></div>'

    return f"""<!doctype html>
{KOPF_KOMMENTAR}
<html lang="{'de-CH' if sprache == 'de' else 'en'}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>{esc(titel_voll)}</title>
<meta name="description" content="{html.escape(beschreibung)}">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#fbfbfd" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#050507" media="(prefers-color-scheme: dark)">
<meta name="referrer" content="strict-origin-when-cross-origin">
<link rel="canonical" href="{kanonisch}">
<link rel="alternate" hreflang="de" href="{de_url}">
<link rel="alternate" hreflang="en" href="{en_url}">
<link rel="alternate" hreflang="x-default" href="{de_url}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="Bobcine">
<meta property="og:title" content="{html.escape(titel_voll)}">
<meta property="og:description" content="{html.escape(beschreibung)}">
<meta property="og:url" content="{kanonisch}">
<meta property="og:image" content="{WEBSEITE}/bilder/teilen.jpg">
<meta name="twitter:card" content="summary_large_image">
<link rel="icon" href="{rel(seite, 'favicon.ico')}" sizes="any">
<link rel="icon" type="image/svg+xml" href="{rel(seite, 'bilder/symbol.svg')}">
<link rel="apple-touch-icon" href="{rel(seite, 'apple-touch-icon.png')}">
<link rel="stylesheet" href="{a}stil.css">
</head>
<body>
<a class="springen" href="#inhalt">{t['springen']}</a>
<header class="kopf">
  <div class="breite kopf-innen">
    <a class="marke" href="{rel(seite, pfad(sprache, 'start'))}" aria-label="{t['zur_start']}">{wortmarke(seite)}</a>
    <nav class="haupt" aria-label="{t['navigation']}">{navlinks()}{sprachlink}</nav>
    <details class="menue">
      <summary aria-label="{t['menue']}"><svg class="auf" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h16"/></svg><svg class="zu" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg></summary>
      <nav aria-label="{t['navigation']}">{navlinks()}<a href="{ziel_andere}" hreflang="{andere}" lang="{andere}">{'English' if andere == 'en' else 'Deutsch'}</a></nav>
    </details>
  </div>
</header>
<main id="inhalt" tabindex="-1">
{inhalt}
</main>
<footer class="fuss">
  <div class="breite">
    <div class="fuss-raster">
      <div><a class="marke" href="{rel(seite, pfad(sprache, 'start'))}" aria-label="{t['zur_start']}">{wortmarke(seite)}</a><p>{t['fuss_satz']}</p></div>
      {spalten}
    </div>
    <div class="fuss-unten">
      <p>© 2026 {t['autoren']}. {t['rechte']}</p>
      <p>{t['fuss_privat']}</p>
    </div>
  </div>
</footer>
</body>
</html>
"""


TEXTE = {
    "de": {
        "springen": "Zum Inhalt springen", "zur_start": "Bobcine – zur Startseite",
        "navigation": "Hauptnavigation", "menue": "Menü",
        "fuss_produkt": "Bobcine", "fuss_hilfe": "Hilfe", "fuss_rechtliches": "Rechtliches",
        "impressum": "Impressum", "datenschutz": "Datenschutz", "lizenz": "Lizenz",
        "fuss_satz": "Dein eigener Film- und Serienserver für zu Hause.",
        "autoren": "Die Bobcine-Autoren", "rechte": "Alle Rechte vorbehalten.",
        "fuss_privat": "Diese Webseite setzt keine Cookies, lädt nichts von fremden Servern und zählt niemanden.",
    },
    "en": {
        "springen": "Skip to content", "zur_start": "Bobcine – home",
        "navigation": "Main navigation", "menue": "Menu",
        "fuss_produkt": "Bobcine", "fuss_hilfe": "Help", "fuss_rechtliches": "Legal",
        "impressum": "Legal notice", "datenschutz": "Privacy", "lizenz": "License",
        "fuss_satz": "Your own movie and TV server at home.",
        "autoren": "The Bobcine authors", "rechte": "All rights reserved.",
        "fuss_privat": "This website sets no cookies, loads nothing from other servers and counts no one.",
    },
}

# ----------------------------------------------------------------------------
# Startseite
# ----------------------------------------------------------------------------

FUNKTIONEN = {
    "de": [
        ("reihe", "Filmreihen mit fehlenden Teilen",
         "Bobcine stellt Filmreihen von selbst zusammen – und zeigt ausgegraut, welcher Teil dir noch fehlt. Ein Klick, und er steht auf der Wunschliste."),
        ("wunsch", "Staffeln wünschen",
         "Fehlt eine Staffel oder ein Film? Wünsch ihn dir, mit Vorschlägen beim Tippen. Kommt er in die Bibliothek, meldet Bobcine sich bei dir."),
        ("gemeinsam", "Gemeinsam schauen",
         "Mit einem Code schaut ihr denselben Film gleichzeitig, jeder auf seinem Gerät. Pause und Spulen gelten für alle – auch über die nächste Folge hinweg."),
        ("download", "Downloads in Wunschqualität",
         "Für Zug und Flugzeug: als Originaldatei oder kleiner, in 1080p, 720p oder 480p. Der Server bereitet sie vor, auf Wunsch nachts."),
        ("geraete", "Apps für alle Bildschirme",
         "Browser, Windows, Android, Android TV und Fire TV. iPhone, iPad, Mac und Apple TV folgen."),
        ("unterwegs", "Unterwegs schauen",
         "Ohne Portfreigabe im Router: über einen kleinen Vermittler, der selbst nicht hineinsehen kann. Verschlüsselt wird bei dir zu Hause."),
        ("kind", "Kinderprofile",
         "Mit Altersgrenze, eigenen Bibliotheken und Bildschirmzeit. Der Server setzt die Regeln durch, nicht die App."),
        ("abspielen", "Spielt einfach alles",
         "Direkt, wenn das Gerät die Datei kann, sonst umgewandelt – auf Wunsch mit Hardware-Beschleunigung. Untertitel, Tonspuren, Vorspann überspringen."),
    ],
    "en": [
        ("reihe", "Collections with missing parts",
         "Bobcine builds movie collections on its own – and shows greyed out which part you are still missing. One click puts it on the wish list."),
        ("wunsch", "Wish for seasons",
         "Missing a season or a movie? Wish for it, with suggestions as you type. Once it reaches the library, Bobcine lets you know."),
        ("gemeinsam", "Watch together",
         "With a code you watch the same movie at the same time, each on your own device. Pause and seek apply to everyone – right into the next episode."),
        ("download", "Downloads in the quality you want",
         "For trains and planes: as the original file or smaller, in 1080p, 720p or 480p. The server prepares them, overnight if you like."),
        ("geraete", "Apps for every screen",
         "Browser, Windows, Android, Android TV and Fire TV. iPhone, iPad, Mac and Apple TV are coming."),
        ("unterwegs", "Watch on the go",
         "No port forwarding on your router: through a small relay that cannot see inside. Encryption happens at home."),
        ("kind", "Kids' profiles",
         "With age limits, their own libraries and screen time. The server enforces the rules, not the app."),
        ("abspielen", "Plays just about anything",
         "Direct play when the device can handle the file, otherwise transcoded – with hardware acceleration if you like. Subtitles, audio tracks, skip intro."),
    ],
}

GERAETE = {
    "de": [("Browser", "jeder moderne", True), ("Windows", "10 und 11", True), ("Android", "Handy und Tablet", True),
           ("Android TV", "und Fire TV", True), ("iPhone und iPad", "folgt", False), ("Mac", "folgt", False),
           ("Apple TV", "folgt", False)],
    "en": [("Browser", "any modern one", True), ("Windows", "10 and 11", True), ("Android", "phone and tablet", True),
           ("Android TV", "and Fire TV", True), ("iPhone and iPad", "coming", False), ("Mac", "coming", False),
           ("Apple TV", "coming", False)],
}


def startseite(sprache):
    s = pfad(sprache, "start")
    de = sprache == "de"
    karten = "".join(
        f'<div class="karte"><div class="symbol">{SYM[sym]}</div><h3>{titel}</h3><p>{text}</p></div>'
        for sym, titel, text in FUNKTIONEN[sprache])
    geraete = "".join(
        f'<div class="geraet{"" if da else " bald"}"><strong>{n}</strong><span>{z}</span></div>'
        for n, z, da in GERAETE[sprache])
    held_bild = bild(s, "oberflaeche-start-hell.webp", "oberflaeche-start-dunkel.webp",
                     ("Die Startseite von Bobcine im Browser: Seitenleiste mit Filmen, Serien und Merkliste, "
                      "oben ein grosses Titelbild, darunter neu dazugekommene Titel. Alle Titel und Cover sind Platzhalter."
                      if de else
                      "The Bobcine home screen in a browser: sidebar with movies, shows and watchlist, a large "
                      "featured title on top and recently added titles below. All titles and covers are placeholders."),
                     1600, 1000, laden="eager",
                     mobil=("handy-start-hell.webp", "handy-start-dunkel.webp"))
    titel_bild = bild(s, "oberflaeche-titel-hell.webp", "oberflaeche-titel-dunkel.webp",
                      ("Die Titelseite eines Films mit Knöpfen für Ansehen, Merken, Favorit, Gesehen, Zur Liste und "
                       "Herunterladen. Titel und Bild sind Platzhalter." if de else
                       "A movie's detail page with buttons for Play, Watchlist, Favorite, Watched, Add to list and "
                       "Download. Title and artwork are placeholders."), 1600, 1000)
    handy_bild = bild(s, "handy-titel-hell.webp", "handy-titel-dunkel.webp",
                      ("Dieselbe Titelseite auf dem Handy, mit Leiste unten für Startseite, Filme, Serien, Suchen und Ich."
                       if de else
                       "The same detail page on a phone, with a bar at the bottom for Home, Movies, Shows, Search and Me."),
                      780, 1688)
    symbol = rel(s, "bilder/symbol.svg")
    dl = rel(s, pfad(sprache, "download"))
    an = rel(s, pfad(sprache, "anleitung"))
    pr = rel(s, pfad(sprache, "preise"))
    faq = rel(s, pfad(sprache, "faq"))

    if de:
        inhalt = f"""
<section class="held zentriert" aria-labelledby="held-titel">
  <div class="breite">
    <img class="held-symbol" src="{symbol}" alt="" width="76" height="76">
    <h1 id="held-titel">Dein eigenes Kino.<br> Zu Hause.</h1>
    <p class="einleitung">Bobcine ist ein Film- und Serienserver für dein Heimnetz. Deine Sammlung, auf jedem Gerät im Haus – ruhig, aufgeräumt und privat. Ohne Konto, ohne Cloud, ohne Werbung.</p>
    <div class="knoepfe"><a class="knopf knopf-haupt" href="{dl}">Bobcine laden</a><a class="knopf knopf-zweit" href="{an}">So richtest du es ein</a></div>
    <p class="held-zusatz">Ein Docker-Container auf dem NAS · Port 8097 · Deutsch und Englisch</p>
  </div>
  <div class="held-bild"><div class="fenster">{held_bild}</div><p class="bildunterschrift">Alle Titel und Cover in den Bildern sind Platzhalter.</p></div>
</section>

<section class="abschnitt" aria-labelledby="was-titel">
  <div class="breite">
    <p class="ueber">Was ist Bobcine?</p>
    <h2 id="was-titel">Wie ein Streamingdienst.<br>Nur gehört er dir.</h2>
    <p class="einleitung">Bobcine liest deine Filme und Serien von der eigenen Platte, erkennt sie, holt Poster und Beschreibungen und spielt sie auf jedem Gerät im Haus ab. Mit einer Oberfläche, die aussieht, als hätte Apple sie gebaut.</p>
    <div class="raster-3" style="margin-top:40px">
      <div class="karte"><div class="symbol">{SYM['server']}</div><h3>Für dein Heimnetz</h3><p>Ein einziger Container auf dem NAS – Synology, Unraid, TrueNAS, Raspberry Pi oder ein Linux-Rechner. Es geht auch ohne Docker, als eine einzige Datei.</p></div>
      <div class="karte"><div class="symbol">{SYM['umzug']}</div><h3>Die Emby-Alternative</h3><p>Umziehen ohne Neuanfang: Jedes Profil nimmt seine Gesehen-Haken, Fortschritte und Favoriten aus Emby oder Jellyfin mit. NFO-Dateien und lokale Poster gelten weiter.</p></div>
      <div class="karte"><div class="symbol">{SYM['auge']}</div><h3>Privat von Grund auf</h3><p>Bobcine speichert keinen Verlauf. Auch wer den Server verwaltet, sieht nicht, wer wann was schaut – dafür gibt es schlicht keine Abfrage.</p></div>
    </div>
  </div>
</section>

<section class="abschnitt flaeche" id="funktionen" aria-labelledby="fn-titel">
  <div class="breite">
    <div class="zentriert">
      <p class="ueber">Funktionen</p>
      <h2 id="fn-titel">Alles, was ein Filmabend braucht.</h2>
      <p class="einleitung" style="margin-bottom:48px">Bewusst nur für Filme und Serien – dafür richtig.</p>
    </div>
    <div class="raster">{karten}</div>
  </div>
</section>

<section class="abschnitt" aria-labelledby="bilder-titel">
  <div class="breite">
    <div class="paar">
      <div><div class="fenster">{titel_bild}</div></div>
      <div>
        <p class="ueber">Oberfläche</p>
        <h2 id="bilder-titel">Ruhig. Aufgeräumt. Vertraut.</h2>
        <p class="einleitung">Grosse Bilder, klare Schrift, nichts, was ablenkt. Hell oder dunkel, ganz nach deinem Gerät, und gut bedienbar mit Tastatur, Fernbedienung und Bildschirmleser.</p>
        <ul class="liste-haken">
          <li><strong>Weiterschauen</strong> wie bei den Grossen, auch mit der nächsten Folge.</li>
          <li><strong>Suche</strong> nach Titel, Person, Genre und Jahr – auch zusammen.</li>
          <li><strong>Profile</strong> mit eigener Merkliste, eigenen Bewertungen und eigenem Stand.</li>
        </ul>
      </div>
    </div>
  </div>
</section>

<section class="abschnitt" aria-labelledby="geraete-titel">
  <div class="breite">
    <div class="paar paar-umgekehrt">
      <div><div class="handy">{handy_bild}</div></div>
      <div>
        <p class="ueber">Apps</p>
        <h2 id="geraete-titel">Ein Server. Jeder Bildschirm.</h2>
        <p class="einleitung">Im Browser ohne Installation, als Programm für Windows mit eigenem Player für 4K und HDR, auf Android-Handys und am Fernseher. Die Apps für Apple-Geräte folgen.</p>
        <div class="geraete">{geraete}</div>
      </div>
    </div>
  </div>
</section>

<section class="abschnitt flaeche" id="datenschutz" aria-labelledby="ds-titel">
  <div class="breite">
    <div class="paar">
      <div>
        <p class="ueber">Datenschutz</p>
        <h2 id="ds-titel">Die Verwaltung sieht nie, wer was schaut.</h2>
        <p class="einleitung">Du betreibst den Server und bestimmst, wer dazugehört. Aber wann jemand etwas schaut, wie lange und was – das bleibt bei ihm.</p>
      </div>
      <div>
        <ul class="liste-haken">
          <li><strong>Kein Verlauf, keine Statistik.</strong> Bobcine merkt sich, wo du in einem Film stehst – aber nicht, wann du geschaut hast.</li>
          <li><strong>Kein Konto bei uns, keine Cloud.</strong> Deine Sammlung und deine Daten bleiben auf deinem Gerät.</li>
          <li><strong>Keine Telemetrie, keine Werbung.</strong> Bobcine schickt uns nichts. Poster holt es mit deinem eigenen TMDb-Schlüssel.</li>
          <li><strong>Unterwegs verschlüsselt.</strong> Der Vermittler leitet nur Bytes weiter, mit denen er nichts anfangen kann.</li>
          <li><strong>Mit Tests abgesichert.</strong> Ändert jemand etwas daran, schlagen die Tests im Code fehl.</li>
        </ul>
        <p class="klein">Ehrlich dazu: Wer vollen Zugriff auf das NAS hat (root), kann laufende Programme und die Datenbank selbst einsehen. Bobcine hält die Spuren so klein wie möglich. <a href="{faq}#besitzer">Mehr dazu</a></p>
      </div>
    </div>
  </div>
</section>

<section class="abschnitt zentriert" aria-labelledby="los-titel">
  <div class="breite schmal">
    <h2 id="los-titel">In zwanzig Minuten läuft dein Kino.</h2>
    <p class="einleitung" style="margin-bottom:32px">Eine Datei in den Container Manager kopieren, Ordner wählen, fertig. Die Anleitung führt dich Schritt für Schritt durch – ganz ohne Terminal.</p>
    <div class="knoepfe"><a class="knopf knopf-haupt" href="{dl}">Zum Download</a><a class="knopf knopf-zweit" href="{pr}">Preise ansehen</a></div>
  </div>
</section>
"""
        titel = "Bobcine – dein eigener Film- und Serienserver"
        beschr = ("Bobcine ist ein Film- und Serienserver für dein Heimnetz: Emby-Alternative mit Apple-Design, "
                  "Apps für alle Geräte und dem Versprechen, dass niemand sieht, wer was schaut.")
    else:
        inhalt = f"""
<section class="held zentriert" aria-labelledby="held-titel">
  <div class="breite">
    <img class="held-symbol" src="{symbol}" alt="" width="76" height="76">
    <h1 id="held-titel">Your own cinema.<br> At home.</h1>
    <p class="einleitung">Bobcine is a movie and TV server for your home network. Your collection on every device in the house – calm, tidy and private. No account, no cloud, no ads.</p>
    <div class="knoepfe"><a class="knopf knopf-haupt" href="{dl}">Get Bobcine</a><a class="knopf knopf-zweit" href="{an}">How to set it up</a></div>
    <p class="held-zusatz">One Docker container on your NAS · port 8097 · German and English</p>
  </div>
  <div class="held-bild"><div class="fenster">{held_bild}</div><p class="bildunterschrift">All titles and covers in these pictures are placeholders. The screenshots show the German interface.</p></div>
</section>

<section class="abschnitt" aria-labelledby="was-titel">
  <div class="breite">
    <p class="ueber">What is Bobcine?</p>
    <h2 id="was-titel">Like a streaming service.<br>Except you own it.</h2>
    <p class="einleitung">Bobcine reads your movies and shows from your own disks, recognises them, fetches posters and descriptions and plays them on every device in the house. With an interface that looks like Apple built it.</p>
    <div class="raster-3" style="margin-top:40px">
      <div class="karte"><div class="symbol">{SYM['server']}</div><h3>For your home network</h3><p>A single container on your NAS – Synology, Unraid, TrueNAS, Raspberry Pi or any Linux box. It also runs without Docker, as a single file.</p></div>
      <div class="karte"><div class="symbol">{SYM['umzug']}</div><h3>The Emby alternative</h3><p>Move without starting over: each profile brings its watched state, progress and favorites from Emby or Jellyfin. NFO files and local artwork keep working.</p></div>
      <div class="karte"><div class="symbol">{SYM['auge']}</div><h3>Private by design</h3><p>Bobcine keeps no watch history. Even whoever runs the server cannot see who watched what and when – there simply is no query for it.</p></div>
    </div>
  </div>
</section>

<section class="abschnitt flaeche" id="features" aria-labelledby="fn-titel">
  <div class="breite">
    <div class="zentriert">
      <p class="ueber">Features</p>
      <h2 id="fn-titel">Everything movie night needs.</h2>
      <p class="einleitung" style="margin-bottom:48px">Deliberately just movies and TV shows – and done properly.</p>
    </div>
    <div class="raster">{karten}</div>
  </div>
</section>

<section class="abschnitt" aria-labelledby="bilder-titel">
  <div class="breite">
    <div class="paar">
      <div><div class="fenster">{titel_bild}</div></div>
      <div>
        <p class="ueber">Interface</p>
        <h2 id="bilder-titel">Calm. Tidy. Familiar.</h2>
        <p class="einleitung">Large artwork, clear type, nothing to distract. Light or dark, following your device, and easy to use with keyboard, remote and screen reader.</p>
        <ul class="liste-haken">
          <li><strong>Continue watching</strong> like the big services, including the next episode.</li>
          <li><strong>Search</strong> by title, person, genre and year – or all at once.</li>
          <li><strong>Profiles</strong> with their own watchlist, ratings and progress.</li>
        </ul>
      </div>
    </div>
  </div>
</section>

<section class="abschnitt" aria-labelledby="geraete-titel">
  <div class="breite">
    <div class="paar paar-umgekehrt">
      <div><div class="handy">{handy_bild}</div></div>
      <div>
        <p class="ueber">Apps</p>
        <h2 id="geraete-titel">One server. Every screen.</h2>
        <p class="einleitung">In the browser without installing anything, as a Windows program with its own player for 4K and HDR, on Android phones and on your TV. The apps for Apple devices are coming.</p>
        <div class="geraete">{geraete}</div>
      </div>
    </div>
  </div>
</section>

<section class="abschnitt flaeche" id="privacy" aria-labelledby="ds-titel">
  <div class="breite">
    <div class="paar">
      <div>
        <p class="ueber">Privacy</p>
        <h2 id="ds-titel">The admin never sees who watches what.</h2>
        <p class="einleitung">You run the server and decide who belongs. But when someone watches something, for how long and what – that stays with them.</p>
      </div>
      <div>
        <ul class="liste-haken">
          <li><strong>No history, no statistics.</strong> Bobcine remembers where you are in a movie – not when you watched it.</li>
          <li><strong>No account with us, no cloud.</strong> Your collection and your data stay on your device.</li>
          <li><strong>No telemetry, no ads.</strong> Bobcine sends us nothing. Artwork comes with your own TMDb key.</li>
          <li><strong>Encrypted on the go.</strong> The relay only forwards bytes it cannot make sense of.</li>
          <li><strong>Backed by tests.</strong> If anyone changes this, the tests in the code fail.</li>
        </ul>
        <p class="klein">To be honest: whoever has full access to the NAS (root) can inspect running programs and the database itself. Bobcine keeps the traces as small as possible. <a href="{faq}#owner">More on this</a></p>
      </div>
    </div>
  </div>
</section>

<section class="abschnitt zentriert" aria-labelledby="los-titel">
  <div class="breite schmal">
    <h2 id="los-titel">Your cinema runs in twenty minutes.</h2>
    <p class="einleitung" style="margin-bottom:32px">Paste one file into Container Manager, pick your folders, done. The guide walks you through it step by step – no terminal needed.</p>
    <div class="knoepfe"><a class="knopf knopf-haupt" href="{dl}">Go to download</a><a class="knopf knopf-zweit" href="{pr}">See pricing</a></div>
  </div>
</section>
"""
        titel = "Bobcine – your own movie and TV server"
        beschr = ("Bobcine is a movie and TV server for your home network: an Emby alternative with Apple-style "
                  "design, apps for every device and the promise that nobody sees who watches what.")
    return rahmen(sprache, "start", titel, beschr, inhalt)


# ----------------------------------------------------------------------------
# Download
# ----------------------------------------------------------------------------

def compose(sprache):
    if sprache == "de":
        k = ["# Im Netz des NAS: nur so sieht Bobcine, wer zu Hause ist.",
             "# Bobcine hört direkt auf Port 8097 – ein „ports:“-Block gehört nicht dazu.",
             "# Datenordner vorher anlegen.", "# Deine Filme und Serien, links und rechts derselbe Pfad.",
             "# Deine Zeitzone", "# Benutzer, der die Filme lesen darf (Synology meist 1026/100)"]
    else:
        k = ["# On the NAS network: the only way Bobcine sees who is at home.",
             "# Bobcine listens on port 8097 directly – no “ports:” block needed.",
             "# Create the data folder first.", "# Your movies and shows, same path on both sides.",
             "# Your time zone", "# User allowed to read your movies (Synology usually 1026/100)"]
    return f"""services:
  bobcine:
    image: {ABBILD}
    pull_policy: always
    container_name: bobcine
    restart: unless-stopped
    stop_grace_period: 30s
    init: true
    security_opt:
      - no-new-privileges:true
    {k[0]}
    {k[1]}
    network_mode: host
    volumes:
      {k[2]}
      - type: bind
        source: /volume1/docker/bobcine/daten
        target: /data
        bind:
          create_host_path: false
      {k[3]}
      - /volume1/video:/volume1/video:rw
    environment:
      - TZ=Europe/Zurich          {k[4]}
      - PUID=1026                 {k[5]}
      - PGID=100
      - BOBCINE_ADDR=:8097"""


def downloadseite(sprache):
    s = pfad(sprache, "download")
    de = sprache == "de"
    an = rel(s, pfad(sprache, "anleitung"))
    c = esc(compose(sprache))
    if de:
        inhalt = f"""
<section class="seitenkopf">
  <div class="breite">
    <p class="ueber">Download</p>
    <h1>Bobcine laden</h1>
    <p class="einleitung">Zuerst kommt der Server – er läuft zu Hause auf dem NAS oder einem Rechner. Danach öffnest du Bobcine im Browser oder in einer der Apps.</p>
  </div>
</section>
<section class="abschnitt" style="padding-top:0">
  <div class="breite">
    <div class="ladeliste">

      <article class="lade" aria-labelledby="dl-docker">
        <div class="symbol">{SYM['docker']}</div>
        <div>
          <p class="plakette gruen">Empfohlen</p>
          <h2 id="dl-docker">Server mit Docker</h2>
          <p>Das fertige Abbild für Intel/AMD (amd64) und 64-Bit-ARM (arm64) ist öffentlich – keine Anmeldung, kein Token. Auf einem Synology fügst du diese Datei im <strong>Container Manager</strong> unter <em>Projekt › Erstellen</em> ein:</p>
          <pre><code>{c}</code></pre>
          <ol>
            <li>Den Pfad zu deinen Filmen (<code>/volume1/video</code>) und <code>PUID</code>/<code>PGID</code> anpassen.</li>
            <li>Starten – im Container Manager mit <em>Fertig</em>, sonst mit <code>docker compose up -d</code>.</li>
            <li>Im Browser <code>http://adresse-des-nas:8097</code> öffnen und dich als Besitzer anlegen.</li>
          </ol>
          <div class="knoepfe"><a class="knopf knopf-zweit pfeil" href="{an}">Schritt für Schritt für Synology</a></div>
          <p class="klein">Port 8097 nie im Router freigeben – für unterwegs gibt es den Vermittler. Jedes Abbild ist mit cosign signiert.</p>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-win">
        <div class="symbol">{SYM['windows']}</div>
        <div>
          <h2 id="dl-win">Windows-App</h2>
          <p>Für Windows 10 und 11 (64 Bit), mit eigenem Player für MKV, HEVC, AV1, 4K und HDR, Medientasten und Startmenü-Eintrag. Der Installer braucht keine Administratorrechte.</p>
          <div class="knoepfe"><a class="knopf knopf-haupt" href="{RELEASES}">{SYM['download']}Bobcine-Setup für Windows</a></div>
          <p class="klein">Die Datei heisst <code>Bobcine-Setup-…-windows-x64.exe</code>. Warnt Windows beim ersten Start („Der Computer wurde durch Windows geschützt“), klicke auf <em>Weitere Informationen › Trotzdem ausführen</em> – der Installer ist nicht mit einem gekauften Zertifikat unterschrieben. Die Prüfsumme steht in <code>pruefsummen.txt</code> derselben Veröffentlichung.</p>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-android">
        <div class="symbol">{SYM['android']}</div>
        <div>
          <h2 id="dl-android">Android, Android TV und Fire TV</h2>
          <p>Zwei Apps: eine fürs Handy und Tablet, eine für den Fernseher. Zum Installieren „Unbekannte Apps installieren“ für den Browser oder die Dateiverwaltung erlauben.</p>
          <div class="knoepfe"><a class="knopf knopf-haupt" href="{APK_HANDY}">{SYM['download']}Handy und Tablet (APK)</a><a class="knopf knopf-zweit" href="{APK_TV}">{SYM['download']}Fernseher (APK)</a></div>
          <p class="klein">Dateien <code>bobcine-handy.apk</code> und <code>bobcine-fernseher.apk</code> aus der neuesten Veröffentlichung.</p>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-apple">
        <div class="symbol">{SYM['apple']}</div>
        <div>
          <p class="plakette">Folgt</p>
          <h2 id="dl-apple">iPhone, iPad, Mac und Apple TV</h2>
          <p>Die Apps für Apple-Geräte sind gebaut und werden für den App Store vorbereitet. Bis dahin läuft Bobcine auf allen Apple-Geräten im Browser – auf dem iPhone auch als Symbol auf dem Home-Bildschirm.</p>
          <div class="knoepfe"><button class="knopf" type="button" disabled>Bald verfügbar</button></div>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-ohne">
        <div class="symbol">{SYM['paket']}</div>
        <div>
          <h2 id="dl-ohne">Server ohne Docker</h2>
          <p>Eine einzige Datei, keine Installation: Pakete für Linux (amd64, arm64, 32-Bit-ARM), macOS (Apple Silicon, Intel) und Windows. Auf dem Rechner braucht es nur FFmpeg.</p>
          <pre><code>tar xzf bobcine-linux-amd64.tar.gz
cd bobcine-linux-amd64 &amp;&amp; ./bobcine</code></pre>
          <div class="knoepfe"><a class="knopf knopf-zweit pfeil" href="{RELEASES}">Alle Pakete der neuesten Fassung</a></div>
          <p class="klein">Updates setzt Bobcine auf Knopfdruck oder nachts selbst ein – nur, was mit dem Schlüssel der Veröffentlichung unterschrieben ist, und nie, während jemand schaut.</p>
        </div>
      </article>

    </div>
  </div>
</section>
"""
        return rahmen(sprache, "download", "Download",
                      "Bobcine laden: Server als Docker-Container (Port 8097), Windows-App, Android-Apps. Die Apps für Apple folgen.",
                      inhalt)
    inhalt = f"""
<section class="seitenkopf">
  <div class="breite">
    <p class="ueber">Download</p>
    <h1>Get Bobcine</h1>
    <p class="einleitung">The server comes first – it runs at home on your NAS or a computer. Then you open Bobcine in a browser or in one of the apps.</p>
  </div>
</section>
<section class="abschnitt" style="padding-top:0">
  <div class="breite">
    <div class="ladeliste">

      <article class="lade" aria-labelledby="dl-docker">
        <div class="symbol">{SYM['docker']}</div>
        <div>
          <p class="plakette gruen">Recommended</p>
          <h2 id="dl-docker">Server with Docker</h2>
          <p>The ready-made image for Intel/AMD (amd64) and 64-bit ARM (arm64) is public – no login, no token. On a Synology, paste this file into <strong>Container Manager</strong> under <em>Project › Create</em>:</p>
          <pre><code>{c}</code></pre>
          <ol>
            <li>Adjust the path to your movies (<code>/volume1/video</code>) and <code>PUID</code>/<code>PGID</code>.</li>
            <li>Start it – in Container Manager with <em>Done</em>, elsewhere with <code>docker compose up -d</code>.</li>
            <li>Open <code>http://address-of-your-nas:8097</code> in a browser and create yourself as the owner.</li>
          </ol>
          <div class="knoepfe"><a class="knopf knopf-zweit pfeil" href="{an}">Step by step for Synology</a></div>
          <p class="klein">Never forward port 8097 on your router – there is the relay for remote access. Every image is signed with cosign.</p>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-win">
        <div class="symbol">{SYM['windows']}</div>
        <div>
          <h2 id="dl-win">Windows app</h2>
          <p>For Windows 10 and 11 (64-bit), with its own player for MKV, HEVC, AV1, 4K and HDR, media keys and a Start menu entry. The installer needs no admin rights.</p>
          <div class="knoepfe"><a class="knopf knopf-haupt" href="{RELEASES}">{SYM['download']}Bobcine Setup for Windows</a></div>
          <p class="klein">The file is called <code>Bobcine-Setup-…-windows-x64.exe</code>. If Windows warns on first launch (“Windows protected your PC”), click <em>More info › Run anyway</em> – the installer is not signed with a purchased certificate. The checksum is in <code>pruefsummen.txt</code> of the same release.</p>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-android">
        <div class="symbol">{SYM['android']}</div>
        <div>
          <h2 id="dl-android">Android, Android TV and Fire TV</h2>
          <p>Two apps: one for phones and tablets, one for the TV. To install, allow “Install unknown apps” for your browser or file manager.</p>
          <div class="knoepfe"><a class="knopf knopf-haupt" href="{APK_HANDY}">{SYM['download']}Phone and tablet (APK)</a><a class="knopf knopf-zweit" href="{APK_TV}">{SYM['download']}TV (APK)</a></div>
          <p class="klein">Files <code>bobcine-handy.apk</code> and <code>bobcine-fernseher.apk</code> from the latest release.</p>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-apple">
        <div class="symbol">{SYM['apple']}</div>
        <div>
          <p class="plakette">Coming</p>
          <h2 id="dl-apple">iPhone, iPad, Mac and Apple TV</h2>
          <p>The apps for Apple devices are built and being prepared for the App Store. Until then Bobcine runs on every Apple device in the browser – on iPhone also as an icon on the home screen.</p>
          <div class="knoepfe"><button class="knopf" type="button" disabled>Coming soon</button></div>
        </div>
      </article>

      <article class="lade" aria-labelledby="dl-ohne">
        <div class="symbol">{SYM['paket']}</div>
        <div>
          <h2 id="dl-ohne">Server without Docker</h2>
          <p>A single file, no installation: packages for Linux (amd64, arm64, 32-bit ARM), macOS (Apple silicon, Intel) and Windows. The computer only needs FFmpeg.</p>
          <pre><code>tar xzf bobcine-linux-amd64.tar.gz
cd bobcine-linux-amd64 &amp;&amp; ./bobcine</code></pre>
          <div class="knoepfe"><a class="knopf knopf-zweit pfeil" href="{RELEASES}">All packages of the latest release</a></div>
          <p class="klein">Bobcine installs updates at the push of a button or overnight – only what is signed with the release key, and never while someone is watching.</p>
        </div>
      </article>

    </div>
  </div>
</section>
"""
    return rahmen(sprache, "download", "Download",
                  "Get Bobcine: server as a Docker container (port 8097), Windows app, Android apps. Apple apps are coming.",
                  inhalt)


# ----------------------------------------------------------------------------
# Preise
# ----------------------------------------------------------------------------

# Entwurf: welche Funktion in welcher Stufe. (Gratis, Plus, Pro, Ultimate)
VERGLEICH = {
    "de": [
        ("Grundlage", [
            ("Eigener Server für Filme und Serien (Docker oder eine Datei)", "1111"),
            ("Web-App im Browser", "1111"),
            ("Datenschutz-Zusage: niemand sieht, wer was schaut", "1111"),
            ("Profile, Merkliste, Bewertungen", "1111"),
            ("Kinderprofile mit Altersgrenze", "1111"),
            ("Umzug aus Emby und Jellyfin", "1111"),
        ]),
        ("Schauen", [
            ("Direkt abspielen", "1111"),
            ("Umwandeln, mit Hardware-Beschleunigung", "0111"),
            ("Neu kodieren: alte Filme nach HEVC/H.264, auch auf einem zweiten Rechner (Umwandlungs-Helfer)", "0111"),
            ("Filmreihen mit fehlenden Teilen, Staffeln wünschen", "0111"),
            ("Downloads in Wunschqualität", "0111"),
            ("Gemeinsam schauen", "0011"),
        ]),
        ("Geräte und unterwegs", [
            ("Apps für Windows, Android, Android TV (Apple folgt)", "0111"),
            ("Unterwegs schauen über den Vermittler", "0011"),
        ]),
        ("Familie und mehr", [
            ("Bildschirmzeit für Kinderprofile", "0011"),
            ("Früher Zugang zu neuen Fassungen", "0001"),
            ("Vorrang bei Fragen und Fehlern", "0001"),
        ]),
    ],
    "en": [
        ("Basics", [
            ("Your own server for movies and shows (Docker or a single file)", "1111"),
            ("Web app in the browser", "1111"),
            ("Privacy promise: nobody sees who watches what", "1111"),
            ("Profiles, watchlist, ratings", "1111"),
            ("Kids' profiles with age limits", "1111"),
            ("Move from Emby and Jellyfin", "1111"),
        ]),
        ("Watching", [
            ("Direct play", "1111"),
            ("Transcoding, with hardware acceleration", "0111"),
            ("Re-encode old movies to HEVC/H.264, also on a second computer (conversion helper)", "0111"),
            ("Collections with missing parts, wish for seasons", "0111"),
            ("Downloads in the quality you want", "0111"),
            ("Watch together", "0011"),
        ]),
        ("Devices and on the go", [
            ("Apps for Windows, Android, Android TV (Apple coming)", "0111"),
            ("Watch on the go through the relay", "0011"),
        ]),
        ("Family and more", [
            ("Screen time for kids' profiles", "0011"),
            ("Early access to new versions", "0001"),
            ("Priority for questions and bugs", "0001"),
        ]),
    ],
}

STUFEN = {
    "de": [("Gratis", "Für den Einstieg: Server, Web-App und Profile für den ganzen Haushalt.",
            ["Eigener Server", "Web-App im Browser", "Profile und Kinderprofile", "Umzug aus Emby und Jellyfin"]),
           ("Plus", "Für jeden Bildschirm im Haus.",
            ["Alles aus Gratis", "Apps für Windows und Android", "Umwandeln mit Hardware-Beschleunigung", "Downloads, Filmreihen, Wünsche"]),
           ("Pro", "Für Familien, die auch unterwegs schauen.",
            ["Alles aus Plus", "Unterwegs schauen", "Gemeinsam schauen", "Bildschirmzeit"]),
           ("Ultimate", "Für alle, die Bobcine unterstützen wollen.",
            ["Alles aus Pro", "Früher Zugang zu neuen Fassungen", "Vorrang bei Fragen und Fehlern"])],
    "en": [("Free", "To get started: server, web app and profiles for the whole household.",
            ["Your own server", "Web app in the browser", "Profiles and kids' profiles", "Move from Emby and Jellyfin"]),
           ("Plus", "For every screen in the house.",
            ["Everything in Free", "Apps for Windows and Android", "Transcoding with hardware acceleration", "Downloads, collections, wishes"]),
           ("Pro", "For families who also watch on the go.",
            ["Everything in Plus", "Watch on the go", "Watch together", "Screen time"]),
           ("Ultimate", "For everyone who wants to support Bobcine.",
            ["Everything in Pro", "Early access to new versions", "Priority for questions and bugs"])],
}


def preisseite(sprache):
    de = sprache == "de"
    stufen = ""
    for i, (name, text, punkte) in enumerate(STUFEN[sprache]):
        betont = " betont" if i == 2 else ""
        if i == 0:
            preis = ph("0.– · Platzhalter" if de else "0 · placeholder")
        else:
            preis = ph("Preis folgt" if de else "Price to follow")
        zusatz = ("Preis und Abrechnung (einmalig oder im Jahr) stehen noch nicht fest."
                  if de else "Price and billing (one-off or yearly) are not decided yet.")
        li = "".join(f"<li>{p}</li>" for p in punkte)
        knopf = "Bald verfügbar" if de else "Coming soon"
        stufen += (f'<article class="stufe{betont}" aria-labelledby="stufe-{i}">'
                   f'<h2 id="stufe-{i}">{name}</h2><p class="stufe-text">{text}</p>'
                   f'<p class="preis">{preis}</p><p class="preis-zusatz">{zusatz}</p>'
                   f'<ul>{li}</ul>'
                   f'<button class="knopf knopf-haupt" type="button" disabled aria-describedby="hinweis-bald">{knopf}</button>'
                   f'</article>')
    kopf = ["Gratis", "Plus", "Pro", "Ultimate"] if de else ["Free", "Plus", "Pro", "Ultimate"]
    ja = '<span class="ja" aria-hidden="true">✓</span><span class="vh">{}</span>'.format("enthalten" if de else "included")
    nein = '<span class="nein" aria-hidden="true">–</span><span class="vh">{}</span>'.format("nicht enthalten" if de else "not included")
    zeilen = ""
    for gruppe, eintraege in VERGLEICH[sprache]:
        zeilen += f'<tr class="gruppe"><th colspan="5" scope="colgroup">{gruppe}</th></tr>'
        for name, muster in eintraege:
            zellen = "".join(f"<td>{ja if c == '1' else nein}</td>" for c in muster)
            zeilen += f'<tr><th scope="row">{name}</th>{zellen}</tr>'
    th = "".join(f'<th scope="col">{k}</th>' for k in kopf)
    erste = "Funktion" if de else "Feature"
    tabelle = (f'<div class="tabelle-huelle" role="region" aria-labelledby="vergleich-titel" tabindex="0">'
               f'<table class="vergleich"><thead><tr><th scope="col">{erste}</th>{th}</tr></thead>'
               f'<tbody>{zeilen}</tbody></table></div>')
    if de:
        inhalt = f"""
<section class="seitenkopf">
  <div class="breite">
    <p class="ueber">Preise</p>
    <h1>Eine Stufe für jeden Haushalt.</h1>
    <p class="einleitung">Bobcine gibt es in vier Stufen. Der Datenschutz ist in jeder gleich – auch in der kostenlosen.</p>
  </div>
</section>
<section class="abschnitt" style="padding-top:0">
  <div class="breite">
    <div class="entwurf" role="note" id="hinweis-bald"><p><strong>Entwurf – noch nicht zu kaufen.</strong> Preise und die genaue Aufteilung der Funktionen auf die Stufen stehen noch nicht fest; alles auf dieser Seite kann sich ändern. Die Kaufknöpfe werden freigeschaltet, sobald es so weit ist.</p></div>
    <div class="stufen">{stufen}</div>
  </div>
</section>
<section class="abschnitt" aria-labelledby="vergleich-titel">
  <div class="breite">
    <h2 id="vergleich-titel">Alle Funktionen im Vergleich</h2>
    <p class="einleitung" style="margin-bottom:28px">Vorschlag für die Aufteilung (Entwurf).</p>
    {tabelle}
    <p class="klein">Genutzt werden darf Bobcine für dich und deinen Haushalt, nach den Bedingungen der <a href="{rel(pfad('de','preise'), pfad('de','lizenz'))}">Lizenz</a>.</p>
  </div>
</section>
"""
        return rahmen(sprache, "preise", "Preise",
                      "Bobcine in vier Stufen: Gratis, Plus, Pro und Ultimate. Preise folgen.", inhalt)
    inhalt = f"""
<section class="seitenkopf">
  <div class="breite">
    <p class="ueber">Pricing</p>
    <h1>A plan for every household.</h1>
    <p class="einleitung">Bobcine comes in four plans. Privacy is the same in every one of them – including the free one.</p>
  </div>
</section>
<section class="abschnitt" style="padding-top:0">
  <div class="breite">
    <div class="entwurf" role="note" id="hinweis-bald"><p><strong>Draft – not for sale yet.</strong> Prices and the exact split of features between plans are not decided; everything on this page may change. The buy buttons will be switched on when the time comes.</p></div>
    <div class="stufen">{stufen}</div>
  </div>
</section>
<section class="abschnitt" aria-labelledby="vergleich-titel">
  <div class="breite">
    <h2 id="vergleich-titel">All features compared</h2>
    <p class="einleitung" style="margin-bottom:28px">Proposed split (draft).</p>
    {tabelle}
    <p class="klein">You may use Bobcine for yourself and your household under the terms of the <a href="{rel(pfad('en','preise'), pfad('en','lizenz'))}">license</a>.</p>
  </div>
</section>
"""
    return rahmen(sprache, "preise", "Pricing",
                  "Bobcine in four plans: Free, Plus, Pro and Ultimate. Prices to follow.", inhalt)


# ----------------------------------------------------------------------------
# Anleitung (aus docs/anleitung/erzeugen.py, als HTML)
# ----------------------------------------------------------------------------

COMPOSE_ANLEITUNG = f"""services:
  bobcine:
    image: {ABBILD}
    pull_policy: always
    container_name: bobcine
    restart: unless-stopped
    labels:
      - com.centurylinklabs.watchtower.enable=true
    stop_grace_period: 30s
    init: true
    security_opt:
      - no-new-privileges:true
    # Im Netz des NAS: nur so sieht Bobcine, wer zu Hause ist.
    network_mode: host
    volumes:
      - type: bind
        source: /volume1/docker/bobcine/daten
        target: /data
        bind:
          create_host_path: false
      - /volume1/video:/volume1/video:rw
    environment:
      - TZ=Europe/Zurich
      - PUID=1026
      - PGID=100
      - BOBCINE_ADDR=:8097
      - BOBCINE_AKTUALISIERER_URL=http://127.0.0.1:8080
      - BOBCINE_AKTUALISIERER_TOKEN=${{BOBCINE_AKTUALISIERER_TOKEN:-}}

  # Optional: der Aktualisierer für den Knopf "Jetzt aktualisieren"
  # (Watchtower von Nick Fedor, Apache-2.0, eigenes Abbild vom Docker Hub
  # des Herausgebers - nicht Teil von Bobcine). Ohne ihn diesen Block weglassen.
  bobcine-aktualisierer:
    image: nickfedor/watchtower:1.24.0
    container_name: bobcine-aktualisierer
    restart: unless-stopped
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
    ports:
      - "127.0.0.1:8080:8080"
    command: ["--http-api-update"]
    environment:
      - TZ=Europe/Zurich
      - WATCHTOWER_HTTP_API_TOKEN=${{BOBCINE_AKTUALISIERER_TOKEN:-}}
      - WATCHTOWER_LABEL_ENABLE=true
      - WATCHTOWER_CLEANUP=true
      - WATCHTOWER_TIMEOUT=30s
      - WATCHTOWER_NO_STARTUP_MESSAGE=true"""

TOKEN_SKRIPT = """grep -qs BOBCINE_AKTUALISIERER_TOKEN /volume1/docker/bobcine/.env || \\
  echo "BOBCINE_AKTUALISIERER_TOKEN=$(openssl rand -hex 32)" >> /volume1/docker/bobcine/.env"""

PIN_SKRIPT = """printf '2580\\n2580\\n' | /usr/local/bin/docker exec -i bobcine bobcine zuruecksetzen --konto DEIN_NAME --verwaltung \\
  > /volume1/docker/bobcine/zuruecksetzen.txt 2>&1"""


def anleitung_de():
    return [
        ("ordner", "Ordner anlegen", f"""
<p>In der <strong>File Station</strong> im freigegebenen Ordner <strong>docker</strong> den Ordner <strong>bobcine</strong> anlegen und darin <strong>daten</strong>. Gibt es den Ordner <strong>docker</strong> noch nicht, legst du ihn unter <em>Systemsteuerung › Freigegebener Ordner</em> an.</p>
<pre><code>/volume1/docker/bobcine          hier liegt die Projektdatei (docker-compose.yml)
/volume1/docker/bobcine/daten    Datenbank, Poster, tägliche Sicherung</code></pre>"""),
        ("benutzer", "Benutzernummer herausfinden (PUID und PGID)", f"""
<p>Bobcine läuft im Container nie als Administrator, sondern als ein normaler Benutzer deines NAS. Dieser Benutzer braucht im Ordner mit den Filmen <strong>Lesen/Schreiben</strong> (Schreiben nur, damit Bobcine Filme in Teilen – CD1/CD2 – auf Wunsch zu einer Datei zusammenfügen kann; sonst schreibt es dort nichts).</p>
<p>Auf einem Synology hat der erste selbst angelegte Benutzer meist die Nummer <strong>1026</strong>, die Gruppe <em>users</em> ist <strong>100</strong>. So findest du es sicher heraus:</p>
<ul>
<li><em>Systemsteuerung › Aufgabenplaner › Erstellen › Geplante Aufgabe › Benutzerdefiniertes Skript</em>, Name beliebig, Benutzer <strong>root</strong>.</li>
<li>Unter <em>Aufgabeneinstellungen</em> dieses Skript eintragen (deinen NAS-Benutzernamen einsetzen):</li>
</ul>
<pre><code>id DEIN_NAS_BENUTZER &gt; /volume1/docker/bobcine/id.txt</code></pre>
<ul>
<li>Speichern, die Aufgabe markieren, <em>Ausführen</em>. In der File Station <code>docker/bobcine/id.txt</code> öffnen: dort steht etwa <code>uid=1026(...) gid=100(users)</code>.</li>
<li>Danach Aufgabe und Datei löschen.</li>
<li>Rechte prüfen: <em>Systemsteuerung › Freigegebener Ordner › video › Bearbeiten › Berechtigungen</em> – der Benutzer braucht <em>Lesen/Schreiben</em>.</li>
</ul>"""),
        ("schluessel", "Schlüssel für Updates per Knopfdruck (optional)", f"""
<p>Im Container kann sich Bobcine nicht selbst austauschen. Wer Updates später mit einem Knopf in der Verwaltung (oder nachts von selbst) machen will, braucht einen kleinen Begleiter, den <strong>Aktualisierer</strong>, und einen geheimen Schlüssel, mit dem Bobcine ihm Bescheid gibt. Ohne ihn geht alles genauso – Updates machst du dann im Container Manager (Schritt 9).</p>
<p>Den Schlüssel legt wieder eine Aufgabe im Aufgabenplaner an (Benutzer <strong>root</strong>), mit diesem Skript:</p>
<pre><code>{esc(TOKEN_SKRIPT)}</code></pre>
<p>Einmal <em>Ausführen</em>, danach kann die Aufgabe weg. In <code>/volume1/docker/bobcine/.env</code> steht jetzt eine zufällige, 64-stellige Zeichenfolge. Diese Datei niemandem geben.</p>
<div class="hinweis"><p><strong>Fremde Software:</strong> Der Aktualisierer ist <strong>nicht Teil von Bobcine</strong>. Es ist <strong>Watchtower</strong> in der gepflegten Fassung von Nick Fedor, veröffentlicht unter der Apache-Lizenz 2.0. Der Container Manager lädt ihn direkt vom Herausgeber (Docker Hub <code>nickfedor/watchtower</code>, Quelle: <a href="https://github.com/nicholas-fedor/watchtower">github.com/nicholas-fedor/watchtower</a>). Nur er bekommt Zugriff auf Docker; Bobcine kann ihm mit dem Schlüssel genau eines sagen: „aktualisiere jetzt“. Er tauscht nur Container mit dem Bobcine-Etikett aus.</p></div>"""),
        ("projekt", "Projekt im Container Manager erstellen", f"""
<ul>
<li><em>Container Manager › Projekt › Erstellen</em>.</li>
<li>Projektname <strong>bobcine</strong>, Pfad <strong>/docker/bobcine</strong>, Quelle <em>docker-compose.yml erstellen</em>.</li>
<li>Diesen Inhalt hineinkopieren und die Stellen aus der Tabelle anpassen:</li>
</ul>
<pre><code>{esc(COMPOSE_ANLEITUNG)}</code></pre>
<div class="tabelle-huelle" role="region" aria-label="Was anpassen" tabindex="0"><table>
<thead><tr><th scope="col">Zeile</th><th scope="col">Anpassen</th></tr></thead>
<tbody>
<tr><td><code>/volume1/video:/volume1/video:rw</code></td><td>Links und rechts der Pfad zu deinen Filmen, so wie die File Station ihn zeigt. Weitere Ordner als weitere Zeilen darunter (gleich eingerückt).</td></tr>
<tr><td>PUID / PGID</td><td>Die Nummern aus Schritt 2.</td></tr>
<tr><td>TZ</td><td>Deine Zeitzone. Wichtig für Bildschirmzeit und Zeitpläne.</td></tr>
<tr><td>network_mode: host</td><td>So stehen lassen. Bobcine läuft damit im Netz des NAS und sieht die echten Adressen der Geräte – nur so weiss es, wer zu Hause ist (Profilauswahl, Übernahme aus Emby). Einen Block „ports:“ gibt es darum nicht.</td></tr>
<tr><td>bobcine-aktualisierer: …</td><td>Nur mit Schritt 3. Ohne Aktualisierer den ganzen Block ab „# Optional“ weglassen. Ist Port 8080 auf dem NAS belegt: links eine andere Zahl (etwa 127.0.0.1:18080:8080) und bei Bobcine http://127.0.0.1:18080.</td></tr>
</tbody></table></div>
<p>Ein Webportal über Web Station braucht es nicht. <em>Weiter › Fertig</em> – der Container Manager lädt das Abbild und startet Bobcine.</p>
<div class="hinweis"><p><strong>Datenschutz:</strong> Jede Datei merkt sich, wann sie zuletzt gelesen wurde. Damit niemand an der Freigabe ablesen kann, welcher Film wann lief, im <em>Speicher-Manager</em> in den Einstellungen des Volumes die Aufzeichnung der Dateizugriffszeit auf <strong>Nie</strong> stellen (unter Linux: <code>noatime</code> in /etc/fstab).</p></div>
<div class="hinweis warnung"><p><strong>Es lädt nicht?</strong> Prüfe den Namen <code>{ABBILD}</code>. Steht unter <em>Container Manager › Registry</em> eine alte Anmeldung für ghcr.io, entfernen und neu <em>Erstellen</em>. Das Abbild ist öffentlich, es braucht keine Anmeldung.</p></div>"""),
        ("firewall", "Firewall", """
<p>Ist die Firewall des NAS eingeschaltet (<em>Systemsteuerung › Sicherheit › Firewall</em>), unter <em>Regeln bearbeiten</em> eine Regel anlegen: Port <strong>8097/TCP</strong>, Quelle <strong>nur dein Heimnetz</strong> (zum Beispiel <code>192.168.1.0/24</code>), <em>Zulassen</em>. Weil Bobcine im Netz des NAS läuft (<code>network_mode: host</code>), gilt die Firewall für Bobcine wie für jeden anderen Dienst – ohne diese Regel kommt bei eingeschalteter Firewall niemand an Bobcine heran.</p>
<div class="hinweis warnung"><p>Bobcine nie ungeschützt ins Internet stellen und Port 8097 nicht im Router freigeben – für unterwegs gibt es einen eigenen, sicheren Weg: den Vermittler (oder Tailscale/WireGuard).</p></div>"""),
        ("start", "Erster Start", """
<p>Im Browser <code>http://ADRESSE-DES-NAS:8097</code> öffnen (die Adresse steht in <em>Systemsteuerung › Netzwerk</em>).</p>
<ul>
<li><strong>Sprache und Region</strong> wählen (Deutsch Schweiz, Deutschland, Österreich, Englisch).</li>
<li>Dich als <strong>Besitzer</strong> anlegen, mit PIN oder Passwort. Der Besitzer verwaltet alles.</li>
<li><strong>Bibliothek hinzufügen:</strong> <em>Durchsuchen</em> zeigt oben die Ordner, die du in der Projektdatei freigegeben hast. Eine Bibliothek für Filme, eine für Serien – je mit dem passenden Ordner. Bei grossen Sammlungen dauert der erste Durchlauf eine Weile.</li>
<li>Nicht erkannte Titel stehen danach unter <em>Verwaltung › Aufräumen</em>, mit dem Grund. Dort lässt sich jeder Titel über <strong>ID eingeben</strong> von Hand zuordnen: IMDb-, TMDb- oder TheTVDB-Nummer oder einfach den Link von der jeweiligen Webseite einfügen.</li>
</ul>"""),
        ("tmdb", "TMDb-Schlüssel für Poster und Beschreibungen", """
<p>Poster, Beschreibungen, Besetzung, Folgentitel und die Vorschläge beim Wünschen kommen von <strong>TMDb</strong> (The Movie Database). Der Schlüssel ist kostenlos:</p>
<ul>
<li>Auf <a href="https://www.themoviedb.org">themoviedb.org</a> ein Konto anlegen.</li>
<li><em>Einstellungen › API</em> – einen API-Zugang beantragen (private Nutzung).</li>
<li>Den langen <strong>API-Lesezugriffstoken</strong> (API Read Access Token) kopieren – nicht den kurzen API-Schlüssel.</li>
<li>In Bobcine unter <em>Verwaltung › Metadaten</em> einfügen. Bobcine prüft ihn beim Speichern.</li>
</ul>
<p class="klein">Ohne Schlüssel geht es auch: Liegen von Emby, Jellyfin oder Kodi NFO-Dateien und Poster neben den Filmen, liest Bobcine Titel, Beschreibung, Altersfreigabe, Besetzung und Sammlungen daraus. Dieses Produkt nutzt die TMDB-API, ist aber nicht von TMDB unterstützt oder zertifiziert.</p>"""),
        ("familie", "Familie, Apps und Fernseher", f"""
<ul>
<li><strong>Profile:</strong> <em>Verwaltung › Konten</em> – Einladungen für Familienmitglieder, mit Kinderprofil, Altersgrenze und Bibliotheken. Offene Einladungen lassen sich dort sehen und zurückziehen.</li>
<li><strong>Bildschirmzeit</strong> für Kinder: erlaubte Zeiten an Schultagen und am Wochenende, Höchstdauer pro Tag, „heute einmalig mehr“. Bobcine setzt sie selbst durch.</li>
<li><strong>Privatsphäre:</strong> Niemand – auch der Besitzer nicht – sieht, wer was wann schaut. Bei Kindern sieht die Verwaltung nur ungefähr, wie viel heute geschaut wurde.</li>
<li><strong>Apps:</strong> Android und Android TV verbinden sich mit der Adresse deines NAS; die Apps für iPhone, iPad, Mac und Apple TV folgen. Am Fernseher meldet man sich mit einem Code an, den man auf dem Handy oder im Browser bestätigt.</li>
<li><strong>Windows:</strong> <code>Bobcine-Setup-…-windows-x64.exe</code> von der <a href="{RELEASES}">Release-Seite</a> installieren (ohne Administratorrechte) und beim ersten Start die Adresse eingeben, etwa <code>192.168.1.10:8097</code>. Warnt Windows („Der Computer wurde durch Windows geschützt“), auf <strong>Weitere Informationen › Trotzdem ausführen</strong> klicken – der Installer ist nicht mit einem gekauften Zertifikat unterschrieben.</li>
</ul>"""),
        ("updates", "Updates", """
<p><strong>Mit Aktualisierer (Schritt 3):</strong> <em>Verwaltung › Updates</em> zeigt, wenn eine neue Fassung da ist, den Knopf <strong>Jetzt aktualisieren</strong>. Bobcine fragt nach, falls gerade jemand schaut, sichert die Datenbank und startet mit der neuen Fassung neu. Unter <em>Von selbst aktualisieren</em> lässt sich ein Zeitfenster in der Nacht einstellen – dann nur, wenn niemand schaut.</p>
<p><strong>Ohne Aktualisierer:</strong> <em>Container Manager › Projekt › bobcine › Aktion › Erstellen</em>. Weil <code>pull_policy: always</code> in der Datei steht, holt er dabei das neue Abbild; deine Daten bleiben.</p>
<p class="klein">Vor jedem Umbau der Datenbank legt Bobcine selbst eine Sicherung an.</p>"""),
        ("sichern", "Sichern und PIN vergessen", f"""
<ul>
<li><strong>Sicherung:</strong> Bobcine sichert die Datenbank täglich in <code>daten/sicherungen</code> (zwei Generationen). Zum Mitsichern, etwa mit Hyper Backup: der ganze Ordner <code>daten</code> – vor allem <code>bobcine.db</code>, <code>sicherungen/</code> und, wenn du HTTPS oder den Fernzugriff nutzt, die beiden Zertifikatsdateien.</li>
<li><strong>Wiederherstellen:</strong> <em>Verwaltung › Sicherung</em> zeigt jede Sicherung mit Datum und Uhrzeit.</li>
<li><strong>PIN eines Familienmitglieds vergessen:</strong> <em>Verwaltung › Konten › PIN zurücksetzen</em>. Bobcine zeigt einmal einen Einmal-Code; damit legt die Person ihre neue PIN selbst fest. Dabei wird ihr privater Stand gelöscht.</li>
<li><strong>Eigene Besitzer-PIN vergessen:</strong> geht absichtlich nur auf dem NAS selbst – ohne SSH mit einer Aufgabe im Aufgabenplaner (Benutzer root):</li>
</ul>
<pre><code>{esc(PIN_SKRIPT)}</code></pre>
<p class="klein">Die neue PIN steht zweimal im Skript. Einmal ausführen, <code>zuruecksetzen.txt</code> prüfen (dort steht „Erledigt“), dann Aufgabe und Datei löschen und in Bobcine gleich eine eigene PIN wählen.</p>"""),
        ("probleme", "Wenn etwas nicht klappt", f"""
<div class="tabelle-huelle" role="region" aria-label="Probleme und Lösungen" tabindex="0"><table>
<thead><tr><th scope="col">Was du siehst</th><th scope="col">Was hilft</th></tr></thead>
<tbody>
<tr><td>Seite lädt nicht</td><td>Läuft der Container (Container Manager › Container)? Firewall-Regel für 8097? Richtige Adresse und Port?</td></tr>
<tr><td>„Geht nur zu Hause im Heimnetz“, obwohl du zu Hause bist</td><td><em>Verwaltung › Dieses Gerät</em> zeigt, welche Adresse Bobcine sieht und warum. Steht dort ein Gateway wie 172.17.0.1, fehlt <code>network_mode: host</code> in der Projektdatei: Projekt stoppen, den Block „ports:“ durch „network_mode: host“ ersetzen wie in Schritt 4, dann <em>Aktion › Erstellen</em>.</td></tr>
<tr><td>Bibliothek bleibt leer</td><td>Darf der Benutzer aus PUID/PGID den Ordner lesen? Ist der Ordner unter volumes freigegeben? Bobcine sagt es beim „Durchsuchen“.</td></tr>
<tr><td>Keine Poster, Titel wie Dateinamen</td><td>TMDb-Schlüssel fehlt oder ist der kurze statt des langen. Aufräumen zeigt oben einen Hinweis.</td></tr>
<tr><td>Film steht doppelt oder falsch</td><td>Aufräumen › ID eingeben, oder in den Dateinamen die Nummer schreiben, etwa <code>Mein Film (1979) {{tmdb-348}}</code>.</td></tr>
<tr><td>Knopf „Jetzt aktualisieren“ fehlt</td><td>Aktualisierer nicht eingerichtet, oder Schlüssel in .env fehlt. Die Updates-Seite sagt, was fehlt.</td></tr>
<tr><td>Etwas anderes</td><td>Protokoll unter Verwaltung › Protokoll. Fragen und Fehler: <a href="{ISSUES}">GitHub</a>.</td></tr>
</tbody></table></div>"""),
    ]


def anleitung_en():
    return [
        ("folders", "Create the folders", """
<p>In <strong>File Station</strong>, inside the shared folder <strong>docker</strong>, create the folder <strong>bobcine</strong> and inside it <strong>daten</strong> (“data”). If there is no <strong>docker</strong> folder yet, create it under <em>Control Panel › Shared Folder</em>.</p>
<pre><code>/volume1/docker/bobcine          the project file (docker-compose.yml) lives here
/volume1/docker/bobcine/daten    database, artwork, daily backup</code></pre>"""),
        ("user", "Find your user number (PUID and PGID)", """
<p>Inside the container Bobcine never runs as administrator, but as a normal user of your NAS. That user needs <strong>Read/Write</strong> access to your movie folder (write only so that Bobcine can join movies split into parts – CD1/CD2 – into one file on request; otherwise it writes nothing there).</p>
<p>On a Synology the first user you created usually has the number <strong>1026</strong>, the group <em>users</em> is <strong>100</strong>. To be sure:</p>
<ul>
<li><em>Control Panel › Task Scheduler › Create › Scheduled Task › User-defined script</em>, any name, user <strong>root</strong>.</li>
<li>Under <em>Task Settings</em> enter this script (with your NAS user name):</li>
</ul>
<pre><code>id YOUR_NAS_USER &gt; /volume1/docker/bobcine/id.txt</code></pre>
<ul>
<li>Save, select the task, <em>Run</em>. Open <code>docker/bobcine/id.txt</code> in File Station: it says something like <code>uid=1026(...) gid=100(users)</code>.</li>
<li>Then delete the task and the file.</li>
<li>Check permissions: <em>Control Panel › Shared Folder › video › Edit › Permissions</em> – the user needs <em>Read/Write</em>.</li>
</ul>"""),
        ("key", "Key for one-click updates (optional)", f"""
<p>Inside a container Bobcine cannot replace itself. If you want to update later with a button in the admin pages (or automatically at night), you need a small companion, the <strong>updater</strong>, and a secret key Bobcine uses to tell it. Without it everything works the same – you then update in Container Manager (step 9).</p>
<p>Again a task in Task Scheduler (user <strong>root</strong>) creates the key, with this script:</p>
<pre><code>{esc(TOKEN_SKRIPT)}</code></pre>
<p><em>Run</em> it once, then the task can go. <code>/volume1/docker/bobcine/.env</code> now holds a random 64-character string. Do not give this file to anyone.</p>
<div class="hinweis"><p><strong>Third-party software:</strong> the updater is <strong>not part of Bobcine</strong>. It is <strong>Watchtower</strong> in the maintained version by Nick Fedor, published under the Apache License 2.0. Container Manager downloads it straight from its publisher (Docker Hub <code>nickfedor/watchtower</code>, source: <a href="https://github.com/nicholas-fedor/watchtower">github.com/nicholas-fedor/watchtower</a>). Only the updater gets access to Docker; with the key Bobcine can tell it exactly one thing: “update now”. It only replaces containers carrying the Bobcine label.</p></div>"""),
        ("project", "Create the project in Container Manager", f"""
<ul>
<li><em>Container Manager › Project › Create</em>.</li>
<li>Project name <strong>bobcine</strong>, path <strong>/docker/bobcine</strong>, source <em>Create docker-compose.yml</em>.</li>
<li>Paste this content and adjust the places listed in the table:</li>
</ul>
<pre><code>{esc(COMPOSE_ANLEITUNG)}</code></pre>
<div class="tabelle-huelle" role="region" aria-label="What to adjust" tabindex="0"><table>
<thead><tr><th scope="col">Line</th><th scope="col">Adjust</th></tr></thead>
<tbody>
<tr><td><code>/volume1/video:/volume1/video:rw</code></td><td>The path to your movies on both sides, as File Station shows it. More folders as more lines below (same indentation).</td></tr>
<tr><td>PUID / PGID</td><td>The numbers from step 2.</td></tr>
<tr><td>TZ</td><td>Your time zone. Matters for screen time and schedules.</td></tr>
<tr><td>network_mode: host</td><td>Leave as is. Bobcine then runs on the NAS network and sees the real addresses of your devices – the only way it knows who is at home (profile picker, import from Emby). That is why there is no “ports:” block.</td></tr>
<tr><td>bobcine-aktualisierer: …</td><td>Only with step 3. Without the updater, leave out the whole block from “# Optional”. If port 8080 is taken on the NAS: another number on the left (e.g. 127.0.0.1:18080:8080) and http://127.0.0.1:18080 for Bobcine.</td></tr>
</tbody></table></div>
<p>No Web Station portal is needed. <em>Next › Done</em> – Container Manager downloads the image and starts Bobcine.</p>
<div class="hinweis"><p><strong>Privacy:</strong> every file records when it was last read. So that nobody can tell from the share which movie ran when, set the file access time recording to <strong>Never</strong> in the volume settings in <em>Storage Manager</em> (on Linux: <code>noatime</code> in /etc/fstab).</p></div>
<div class="hinweis warnung"><p><strong>It does not download?</strong> Check the name <code>{ABBILD}</code>. If <em>Container Manager › Registry</em> lists an old login for ghcr.io, remove it and <em>Create</em> again. The image is public and needs no login.</p></div>"""),
        ("firewall", "Firewall", """
<p>If the NAS firewall is on (<em>Control Panel › Security › Firewall</em>), add a rule under <em>Edit Rules</em>: port <strong>8097/TCP</strong>, source <strong>only your home network</strong> (e.g. <code>192.168.1.0/24</code>), <em>Allow</em>. Because Bobcine runs on the NAS network (<code>network_mode: host</code>), the firewall applies to Bobcine like to any other service – without this rule nobody reaches Bobcine while the firewall is on.</p>
<div class="hinweis warnung"><p>Never put Bobcine on the internet unprotected and do not forward port 8097 on your router – remote access has its own safe way: the relay (or Tailscale/WireGuard).</p></div>"""),
        ("first-start", "First start", """
<p>Open <code>http://NAS-ADDRESS:8097</code> in a browser (the address is under <em>Control Panel › Network</em>).</p>
<ul>
<li>Pick <strong>language and region</strong> (German for Switzerland, Germany, Austria; English).</li>
<li>Create yourself as the <strong>owner</strong>, with a PIN or password. The owner manages everything.</li>
<li><strong>Add a library:</strong> <em>Browse</em> lists the folders you shared in the project file at the top. One library for movies, one for shows – each with its folder. With large collections the first scan takes a while.</li>
<li>Titles that were not recognised are listed under <em>Admin › Clean up</em>, with the reason. There you can match any title by hand with <strong>Enter ID</strong>: an IMDb, TMDb or TheTVDB number, or simply paste the link from that website.</li>
</ul>"""),
        ("tmdb", "TMDb key for artwork and descriptions", """
<p>Posters, descriptions, cast, episode titles and the suggestions when wishing come from <strong>TMDb</strong> (The Movie Database). The key is free:</p>
<ul>
<li>Create an account at <a href="https://www.themoviedb.org">themoviedb.org</a>.</li>
<li><em>Settings › API</em> – request API access (personal use).</li>
<li>Copy the long <strong>API Read Access Token</strong> – not the short API key.</li>
<li>Paste it in Bobcine under <em>Admin › Metadata</em>. Bobcine checks it when saving.</li>
</ul>
<p class="klein">It works without a key too: if NFO files and artwork from Emby, Jellyfin or Kodi sit next to your movies, Bobcine reads title, description, rating, cast and collections from them. This product uses the TMDB API but is not endorsed or certified by TMDB.</p>"""),
        ("family", "Family, apps and TV", f"""
<ul>
<li><strong>Profiles:</strong> <em>Admin › Accounts</em> – invitations for family members, with kids' profile, age limit and libraries. Pending invitations can be seen and withdrawn there.</li>
<li><strong>Screen time</strong> for kids: allowed times on school days and weekends, maximum per day, “a bit more today”. Bobcine enforces it itself.</li>
<li><strong>Privacy:</strong> nobody – not even the owner – sees who watches what and when. For kids the admin pages only show roughly how much was watched today.</li>
<li><strong>Apps:</strong> Android and Android TV connect to your NAS address; the apps for iPhone, iPad, Mac and Apple TV are coming. On the TV you sign in with a code you confirm on your phone or in a browser.</li>
<li><strong>Windows:</strong> install <code>Bobcine-Setup-…-windows-x64.exe</code> from the <a href="{RELEASES}">releases page</a> (no admin rights needed) and enter the address on first launch, e.g. <code>192.168.1.10:8097</code>. If Windows warns (“Windows protected your PC”), click <strong>More info › Run anyway</strong> – the installer is not signed with a purchased certificate.</li>
</ul>"""),
        ("updates", "Updates", """
<p><strong>With the updater (step 3):</strong> when a new version is out, <em>Admin › Updates</em> shows the button <strong>Update now</strong>. Bobcine asks if someone is watching, backs up the database and restarts with the new version. <em>Update automatically</em> lets you set a time window at night – then only when nobody is watching.</p>
<p><strong>Without the updater:</strong> <em>Container Manager › Project › bobcine › Action › Build</em>. Because the file says <code>pull_policy: always</code>, it fetches the new image; your data stays.</p>
<p class="klein">Before every database migration Bobcine makes a backup by itself.</p>"""),
        ("backup", "Backups and forgotten PINs", f"""
<ul>
<li><strong>Backup:</strong> Bobcine backs up its database daily to <code>daten/sicherungen</code> (two generations). To include in your own backups, e.g. Hyper Backup: the whole <code>daten</code> folder – above all <code>bobcine.db</code>, <code>sicherungen/</code> and, if you use HTTPS or remote access, the two certificate files.</li>
<li><strong>Restore:</strong> <em>Admin › Backup</em> lists every backup with date and time.</li>
<li><strong>A family member forgot their PIN:</strong> <em>Admin › Accounts › Reset PIN</em>. Bobcine shows a one-time code once; with it the person sets their new PIN themselves. Their private state is deleted in the process.</li>
<li><strong>You forgot your own owner PIN:</strong> deliberately only possible on the NAS itself – without SSH via a Task Scheduler task (user root):</li>
</ul>
<pre><code>{esc(PIN_SKRIPT.replace('DEIN_NAME', 'YOUR_NAME'))}</code></pre>
<p class="klein">The new PIN appears twice in the script. Run once, check <code>zuruecksetzen.txt</code> (it says “Erledigt”, done), then delete the task and the file and choose your own PIN in Bobcine right away.</p>"""),
        ("troubleshooting", "If something does not work", f"""
<div class="tabelle-huelle" role="region" aria-label="Problems and fixes" tabindex="0"><table>
<thead><tr><th scope="col">What you see</th><th scope="col">What helps</th></tr></thead>
<tbody>
<tr><td>Page does not load</td><td>Is the container running (Container Manager › Container)? Firewall rule for 8097? Right address and port?</td></tr>
<tr><td>“Only at home on the home network” although you are at home</td><td><em>Admin › This device</em> shows which address Bobcine sees and why. If it shows a gateway such as 172.17.0.1, <code>network_mode: host</code> is missing: stop the project, replace the “ports:” block with “network_mode: host” as in step 4, then <em>Action › Build</em>.</td></tr>
<tr><td>Library stays empty</td><td>May the PUID/PGID user read the folder? Is the folder shared under volumes? Bobcine tells you when browsing.</td></tr>
<tr><td>No artwork, titles look like file names</td><td>TMDb key missing, or the short key instead of the long token. Clean up shows a note at the top.</td></tr>
<tr><td>Movie listed twice or wrong</td><td>Clean up › Enter ID, or put the number into the file name, e.g. <code>My Movie (1979) {{tmdb-348}}</code>.</td></tr>
<tr><td>“Update now” button missing</td><td>Updater not set up, or key missing in .env. The Updates page says what is missing.</td></tr>
<tr><td>Something else</td><td>Log under Admin › Log. Questions and bugs: <a href="{ISSUES}">GitHub</a>.</td></tr>
</tbody></table></div>"""),
    ]


def anleitungsseite(sprache):
    s = pfad(sprache, "anleitung")
    de = sprache == "de"
    schritte = anleitung_de() if de else anleitung_en()
    toc = "".join(f'<li><a href="#{k}">{t}</a></li>' for k, t, _ in schritte)
    teile = "".join(
        f'<section class="schritt" aria-labelledby="{k}"><div class="schritt-nr" aria-hidden="true">{i}</div>'
        f'<div><h2 id="{k}"><span class="vh">{"Schritt" if de else "Step"} {i}: </span>{t}</h2>{body}</div></section>'
        for i, (k, t, body) in enumerate(schritte, 1))
    pdf = rel(s, "dateien/Bobcine-Installationsanleitung.pdf")
    if de:
        kopf = f"""
<section class="seitenkopf">
  <div class="breite schmal">
    <p class="ueber">Anleitung</p>
    <h1>Bobcine auf einem Synology einrichten</h1>
    <p class="einleitung">Schritt für Schritt mit DSM 7.2 und dem Container Manager – ganz ohne Terminal. Die Einrichtung dauert etwa 20 Minuten.</p>
    <div class="knoepfe"><a class="knopf knopf-zweit" href="{pdf}" type="application/pdf">{SYM['download']}Als PDF zum Ausdrucken (130 KB)</a></div>
  </div>
</section>"""
        vorab = """
<h2 id="brauchst" style="margin-top:0">Was du brauchst</h2>
<ul>
<li>Ein Synology-NAS mit Intel/AMD-Prozessor (die meisten „+“-Modelle) oder 64-Bit-ARM, auf dem der <strong>Container Manager</strong> läuft (Paket-Zentrum). Welcher Prozessor drin ist: <em>Systemsteuerung › Info-Center</em>.</li>
<li>Deine Filme und Serien in einem freigegebenen Ordner, zum Beispiel <strong>video</strong> (<code>/volume1/video</code>).</li>
<li>Einen Browser im Heimnetz, zum Einrichten und Verwalten an einem Computer. Zustand, Update, Protokoll und Wünsche gehen auch in der Handy-App.</li>
</ul>
<div class="hinweis"><p><strong>Tipp zur Ordnung:</strong> Filme in einen Ordner (etwa <strong>_filme</strong>), Serien in einen anderen (<strong>_serien</strong>), jede Serie in einem eigenen Ordner mit Unterordnern <strong>Staffel 1</strong>, <strong>Staffel 2</strong>. Bobcine erkennt auch andere Schemata, aber so klappt es am zuverlässigsten.</p></div>
<div class="hinweis"><p><strong>Schon Bobine oder Lumen installiert?</strong> Bobcine hiess früher Bobine, davor Lumen. Eine bestehende Installation läuft weiter und bekommt Updates wie bisher – nichts neu einrichten. Wer umstellen will, trägt in der bestehenden docker-compose.yml bei „image:“ <code>ghcr.io/ada462790-beep/bobcine:latest</code> ein und erstellt das Projekt neu; Ordner, Daten und Einstellungen bleiben.</p></div>
"""
        nav = "Inhalt"
        titel, beschr = "Anleitung", "Bobcine Schritt für Schritt auf einem Synology-NAS einrichten – mit Container Manager, ohne Terminal."
        andere = ('<p class="klein" style="margin-top:3em">Linux, Unraid oder ohne Docker? Die '
                  f'<a href="{rel(s, pfad("de", "download"))}">Download-Seite</a> zeigt die Kurzform; ausführlich steht alles in der README des Projekts.</p>')
    else:
        kopf = f"""
<section class="seitenkopf">
  <div class="breite schmal">
    <p class="ueber">Guide</p>
    <h1>Set up Bobcine on a Synology</h1>
    <p class="einleitung">Step by step with DSM 7.2 and Container Manager – no terminal needed. Setup takes about 20 minutes.</p>
    <div class="knoepfe"><a class="knopf knopf-zweit" href="{pdf}" type="application/pdf" hreflang="de">{SYM['download']}Printable PDF (German, 130 KB)</a></div>
  </div>
</section>"""
        vorab = """
<h2 id="you-need" style="margin-top:0">What you need</h2>
<ul>
<li>A Synology NAS with an Intel/AMD processor (most “+” models) or 64-bit ARM that runs <strong>Container Manager</strong> (Package Center). Which processor it has: <em>Control Panel › Info Center</em>.</li>
<li>Your movies and shows in a shared folder, for example <strong>video</strong> (<code>/volume1/video</code>).</li>
<li>A browser on your home network, on a computer for setup and admin. Status, updates, log and wishes also work in the phone app.</li>
</ul>
<div class="hinweis"><p><strong>Tip:</strong> movies in one folder (say <strong>_movies</strong>), shows in another (<strong>_shows</strong>), each show in its own folder with subfolders <strong>Season 1</strong>, <strong>Season 2</strong>. Bobcine understands other layouts too, but this is the most reliable.</p></div>
<div class="hinweis"><p><strong>Already running Bobine or Lumen?</strong> Bobcine used to be called Bobine, and Lumen before that. An existing installation keeps running and keeps getting updates – nothing to set up again. To switch, put <code>ghcr.io/ada462790-beep/bobcine:latest</code> after “image:” in your existing docker-compose.yml and build the project again; folders, data and settings stay.</p></div>
"""
        nav = "Contents"
        titel, beschr = "Guide", "Set up Bobcine step by step on a Synology NAS – with Container Manager, no terminal."
        andere = ('<p class="klein" style="margin-top:3em">Linux, Unraid or without Docker? The '
                  f'<a href="{rel(s, pfad("en", "download"))}">download page</a> has the short version; the project README covers everything in detail.</p>')
    inhalt = f"""{kopf}
<section class="abschnitt" style="padding-top:0">
  <div class="breite schmal text">
    <nav class="inhalt-liste" aria-label="{nav}"><ol>{toc}</ol></nav>
    {vorab}
    {teile}
    {andere}
  </div>
</section>
"""
    return rahmen(sprache, "anleitung", titel, beschr, inhalt)


# ----------------------------------------------------------------------------
# FAQ
# ----------------------------------------------------------------------------

def faqseite(sprache):
    s = pfad(sprache, "faq")
    de = sprache == "de"
    L = lambda k: rel(s, pfad(sprache, k))
    if de:
        fragen = [
            ("kosten", "Was kostet Bobcine?",
             f"<p>Die Preise stehen noch nicht fest. Geplant sind vier Stufen – Gratis, Plus, Pro und Ultimate –, und der Datenschutz ist in jeder gleich. Den aktuellen Stand zeigt die Seite <a href=\"{L('preise')}\">Preise</a>.</p>"),
            ("konto", "Brauche ich ein Konto bei euch oder eine Cloud?",
             "<p>Nein. Bobcine läuft bei dir zu Hause und braucht weder ein Konto bei uns noch eine Cloud. Nach draussen spricht der Server nur, wenn du es willst: mit TMDb für Poster (mit deinem eigenen Schlüssel), mit OpenSubtitles für Untertitel und einmal am Tag mit GitHub, um nach Updates zu fragen.</p>"),
            ("hardware", "Auf welcher Hardware läuft Bobcine?",
             "<p>Als Docker-Container auf jedem NAS oder Rechner mit Intel/AMD (amd64) oder 64-Bit-ARM (arm64): Synology „+“-Modelle, Unraid, TrueNAS, Raspberry Pi 4/5 mit 64-Bit-System oder ein Linux-Rechner. Ohne Docker gibt es Pakete für Linux (auch 32-Bit-ARM), macOS und Windows. Zum Umwandeln braucht es FFmpeg; mit Intel- oder AMD-Grafik geht es schneller und stromsparender.</p>"),
            ("emby", "Was unterscheidet Bobcine von Emby, Jellyfin oder Plex?",
             "<p>Bobcine ist bewusst nur für Filme und Serien da – Musik und Fotos gibt es nicht. Dafür gibt es eine ruhige Oberfläche im Stil von Apple und eine klare Datenschutz-Zusage: Die Verwaltung sieht nie, wer was schaut. Der Umzug aus Emby oder Jellyfin nimmt Gesehen-Haken, Fortschritte und Favoriten mit, NFO-Dateien und lokale Poster gelten weiter.</p>"),
            ("besitzer", "Kann der Besitzer des Servers sehen, was ich schaue?",
             "<p>In Bobcine nicht. Bobcine speichert keinen Verlauf, die Verwaltung zeigt ihn nicht, und es gibt keine Abfrage dafür. Bei laufenden Wiedergaben sieht die Verwaltung nur, wie viele laufen und ob umgewandelt wird – nicht Titel, Profil oder Gerät.</p><p>Ehrlich dazu: Wer vollen Zugriff auf das NAS hat (root), kann laufende Programme, offene Dateien und die Datenbank selbst einsehen. Das lässt sich auf fremder Hardware nicht ganz verhindern; Bobcine hält die Spuren so klein wie möglich.</p>"),
            ("unterwegs", "Wie schaue ich von unterwegs?",
             "<p>Über den Vermittler: Ein kleines Programm auf einem gemieteten Server mit öffentlicher Adresse. Dein Server zu Hause wählt sich dort ein – im Router muss nichts freigegeben werden. Bobcine verschlüsselt selbst, der Schlüssel bleibt zu Hause; der Vermittler sieht keine Titel, Namen oder Adressen. Tailscale oder WireGuard gehen genauso.</p>"),
            ("geraete", "Auf welchen Geräten kann ich schauen?",
             f"<p>Im Browser auf jedem Gerät, mit der Windows-App, auf Android-Handys und -Tablets sowie auf Android TV und Fire TV. Die Apps für iPhone, iPad, Mac und Apple TV folgen. Alles auf der <a href=\"{L('download')}\">Download-Seite</a>.</p>"),
            ("poster", "Woher kommen Poster und Beschreibungen?",
             "<p>Von TMDb (The Movie Database), mit deinem eigenen, kostenlosen Schlüssel – niemand im Haushalt braucht ein eigenes Konto. Ohne Schlüssel liest Bobcine NFO-Dateien und Bilder, die neben den Filmen liegen. Bewertungen von IMDb und Rotten Tomatoes kommen auf Wunsch über OMDb. Dieses Produkt nutzt die TMDB-API, ist aber nicht von TMDB unterstützt oder zertifiziert.</p>"),
            ("opensource", "Ist Bobcine Open Source?",
             f"<p>Nein. Ab Version 0.1.44 ist Bobcine proprietäre Software: Du darfst die veröffentlichten Programme für dich und deinen Haushalt installieren und benutzen. Fassungen bis und mit 0.1.43 bleiben unter der GNU AGPL-3.0. Die Bedingungen stehen in der <a href=\"{L('lizenz')}\">Lizenz</a>.</p>"),
            ("windows", "Windows warnt beim Installieren – ist das normal?",
             "<p>Ja. Der Installer ist nicht mit einem gekauften Code-Signatur-Zertifikat unterschrieben, darum zeigt Windows „Der Computer wurde durch Windows geschützt“. Klicke auf <em>Weitere Informationen › Trotzdem ausführen</em>. Wer sichergehen will, vergleicht die Prüfsumme mit <code>pruefsummen.txt</code> der Veröffentlichung.</p>"),
            ("musik", "Gibt es Musik oder Fotos?",
             "<p>Nein, mit Absicht. Bobcine ist ein Server für Filme und Serien – und nur dafür.</p>"),
            ("bobine", "Bobcine hiess früher Bobine oder Lumen?",
             f"<p>Ja. Eine bestehende Installation läuft unverändert weiter und bekommt weiter Updates. Wer umstellen will, ändert in der <code>docker-compose.yml</code> nur die Zeile <code>image:</code> auf <code>{ABBILD}</code>; Daten und Einstellungen bleiben.</p>"),
            ("webseite", "Zählt diese Webseite ihre Besucher?",
             f"<p>Nein. Keine Cookies, keine Analyse, keine Schriften oder Skripte von fremden Servern. Was der Webhoster technisch protokolliert, steht in der <a href=\"{L('datenschutz')}\">Datenschutzerklärung</a>.</p>"),
        ]
        titel, h1, einl = "Häufige Fragen", "Häufige Fragen", "Kurze Antworten auf das, was oft gefragt wird."
        beschr = "Antworten auf häufige Fragen zu Bobcine: Kosten, Hardware, Datenschutz, Apps, unterwegs schauen."
        rest = f'<p class="klein" style="margin-top:2em">Keine Antwort gefunden? Die <a href="{L("anleitung")}">Anleitung</a> hilft beim Einrichten, Fragen und Fehler gehen an <a href="{ISSUES}">GitHub</a>.</p>'
    else:
        fragen = [
            ("cost", "How much does Bobcine cost?",
             f"<p>Prices are not decided yet. Four plans are planned – Free, Plus, Pro and Ultimate – and privacy is the same in every one. The <a href=\"{L('preise')}\">pricing</a> page shows the current state.</p>"),
            ("account", "Do I need an account with you or a cloud?",
             "<p>No. Bobcine runs at your home and needs neither an account with us nor a cloud. The server only talks to the outside when you want it to: to TMDb for artwork (with your own key), to OpenSubtitles for subtitles, and once a day to GitHub to check for updates.</p>"),
            ("hardware", "What hardware does Bobcine run on?",
             "<p>As a Docker container on any NAS or computer with Intel/AMD (amd64) or 64-bit ARM (arm64): Synology “+” models, Unraid, TrueNAS, Raspberry Pi 4/5 with a 64-bit system or a Linux box. Without Docker there are packages for Linux (including 32-bit ARM), macOS and Windows. Transcoding needs FFmpeg; with Intel or AMD graphics it is faster and uses less power.</p>"),
            ("emby", "How is Bobcine different from Emby, Jellyfin or Plex?",
             "<p>Bobcine is deliberately just for movies and TV shows – there is no music or photos. In return you get a calm, Apple-style interface and a clear privacy promise: the admin never sees who watches what. Moving from Emby or Jellyfin brings watched state, progress and favorites; NFO files and local artwork keep working.</p>"),
            ("owner", "Can the server owner see what I watch?",
             "<p>Not in Bobcine. Bobcine keeps no history, the admin pages don't show it, and there is no query for it. For running playback the admin only sees how many streams run and whether they are transcoded – not title, profile or device.</p><p>To be honest: whoever has full access to the NAS (root) can inspect running programs, open files and the database itself. That cannot be fully prevented on someone else's hardware; Bobcine keeps the traces as small as possible.</p>"),
            ("remote", "How do I watch away from home?",
             "<p>Through the relay: a small program on a rented server with a public address. Your server at home dials out to it – nothing needs to be opened on your router. Bobcine encrypts by itself and the key stays at home; the relay sees no titles, names or addresses. Tailscale or WireGuard work just as well.</p>"),
            ("devices", "Which devices can I watch on?",
             f"<p>In the browser on any device, with the Windows app, on Android phones and tablets and on Android TV and Fire TV. The apps for iPhone, iPad, Mac and Apple TV are coming. Everything is on the <a href=\"{L('download')}\">download page</a>.</p>"),
            ("artwork", "Where do posters and descriptions come from?",
             "<p>From TMDb (The Movie Database), with your own free key – nobody in the household needs their own account. Without a key Bobcine reads NFO files and pictures next to your movies. IMDb and Rotten Tomatoes ratings can come via OMDb. This product uses the TMDB API but is not endorsed or certified by TMDB.</p>"),
            ("opensource", "Is Bobcine open source?",
             f"<p>No. From version 0.1.44 on, Bobcine is proprietary software: you may install and use the published programs for yourself and your household. Versions up to and including 0.1.43 remain under the GNU AGPL-3.0. The terms are in the <a href=\"{L('lizenz')}\">license</a>.</p>"),
            ("windows", "Windows warns when installing – is that normal?",
             "<p>Yes. The installer is not signed with a purchased code signing certificate, so Windows shows “Windows protected your PC”. Click <em>More info › Run anyway</em>. To be sure, compare the checksum with <code>pruefsummen.txt</code> of the release.</p>"),
            ("music", "Is there music or photos?",
             "<p>No, on purpose. Bobcine is a server for movies and TV shows – and only that.</p>"),
            ("bobine", "Bobcine used to be called Bobine or Lumen?",
             f"<p>Yes. An existing installation keeps running unchanged and keeps getting updates. To switch, only change the <code>image:</code> line in your <code>docker-compose.yml</code> to <code>{ABBILD}</code>; data and settings stay.</p>"),
            ("website", "Does this website count its visitors?",
             f"<p>No. No cookies, no analytics, no fonts or scripts from other servers. What the web host logs for technical reasons is in the <a href=\"{L('datenschutz')}\">privacy policy</a>.</p>"),
        ]
        titel, h1, einl = "FAQ", "Frequently asked questions", "Short answers to what people often ask."
        beschr = "Answers to common questions about Bobcine: cost, hardware, privacy, apps, remote viewing."
        rest = f'<p class="klein" style="margin-top:2em">No answer here? The <a href="{L("anleitung")}">guide</a> helps with setup; questions and bugs go to <a href="{ISSUES}">GitHub</a>.</p>'
    liste = "".join(
        f'<details id="{k}"><summary>{f}</summary><div class="antwort">{a}</div></details>' for k, f, a in fragen)
    inhalt = f"""
<section class="seitenkopf">
  <div class="breite schmal"><p class="ueber">{titel}</p><h1>{h1}</h1><p class="einleitung">{einl}</p></div>
</section>
<section class="abschnitt" style="padding-top:0">
  <div class="breite schmal fragen">{liste}{rest}</div>
</section>
"""
    return rahmen(sprache, "faq", titel, beschr, inhalt)


# ----------------------------------------------------------------------------
# Impressum, Datenschutz, Lizenz
# ----------------------------------------------------------------------------

def impressumseite(sprache):
    de = sprache == "de"
    if de:
        text = f"""
<div class="entwurf" role="note"><p><strong>Vorlage.</strong> Alle markierten Felder vor dem Livegang ausfüllen. Bei Geschäftstätigkeit (Verkauf von Lizenzen) rechtlich prüfen lassen, welche Angaben in der Schweiz und – für Kundschaft in der EU – in Deutschland und Österreich nötig sind.</p></div>
<h2 style="margin-top:0">Betreiber dieser Webseite</h2>
<p>{ph('[NAME]')}<br>{ph('[ADRESSE]')}<br>{ph('[PLZ ORT]')}, {ph('[LAND]')}</p>
<p>E-Mail: {ph('[E-MAIL]')}</p>
<p>Unternehmens-Identifikationsnummer (UID) / Handelsregister: {ph('[UID ODER „ENTFÄLLT“]')}<br>Mehrwertsteuernummer: {ph('[MWST-NR. ODER „ENTFÄLLT“]')}</p>
<h2>Verantwortlich für den Inhalt</h2>
<p>{ph('[NAME]')}, Anschrift wie oben.</p>
<h2>Haftungsausschluss</h2>
<p>Die Inhalte dieser Webseite werden mit Sorgfalt erstellt. Für Richtigkeit, Vollständigkeit und Aktualität übernehmen wir keine Gewähr. Für Inhalte verlinkter fremder Webseiten sind ausschliesslich deren Betreiber verantwortlich.</p>
<h2>Urheberrecht und Marken</h2>
<p>Texte, Bilder und Software auf dieser Webseite: © 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten. Die Titel und Cover in den Bildschirmfotos sind erfundene Platzhalter.</p>
<p>Apple, iPhone, iPad, Mac und Apple TV sind Marken der Apple Inc. Android, Android TV und Google Cast sind Marken der Google LLC. Windows ist eine Marke der Microsoft Corporation. Fire TV ist eine Marke der Amazon.com, Inc. Synology ist eine Marke der Synology Inc. Docker ist eine Marke der Docker, Inc. Emby, Jellyfin und Plex sind Marken ihrer jeweiligen Inhaber. Bobcine steht mit diesen Unternehmen in keiner Verbindung.</p>
<p>Dieses Produkt nutzt die TMDB-API, ist aber nicht von TMDB unterstützt oder zertifiziert.</p>
"""
        return rahmen(sprache, "impressum", "Impressum", "Impressum von bobcine.com.",
                      f'<section class="seitenkopf"><div class="breite schmal"><h1>Impressum</h1></div></section>'
                      f'<section class="abschnitt" style="padding-top:0"><div class="breite schmal text">{text}</div></section>')
    text = f"""
<div class="entwurf" role="note"><p><strong>Template.</strong> Fill in all marked fields before going live. The German version is authoritative.</p></div>
<h2 style="margin-top:0">Operator of this website</h2>
<p>{ph('[NAME]')}<br>{ph('[ADRESSE]')}<br>{ph('[PLZ ORT]')}, {ph('[LAND]')}</p>
<p>Email: {ph('[E-MAIL]')}</p>
<p>Business ID (UID) / commercial register: {ph('[UID OR “NONE”]')}<br>VAT number: {ph('[VAT NO. OR “NONE”]')}</p>
<h2>Responsible for the content</h2>
<p>{ph('[NAME]')}, address as above.</p>
<h2>Disclaimer</h2>
<p>The content of this website is created with care. We give no guarantee for its accuracy, completeness or timeliness. The operators of linked external websites are solely responsible for their content.</p>
<h2>Copyright and trademarks</h2>
<p>Texts, images and software on this website: © 2026 The Bobcine authors. All rights reserved. The titles and covers in the screenshots are invented placeholders.</p>
<p>Apple, iPhone, iPad, Mac and Apple TV are trademarks of Apple Inc. Android, Android TV and Google Cast are trademarks of Google LLC. Windows is a trademark of Microsoft Corporation. Fire TV is a trademark of Amazon.com, Inc. Synology is a trademark of Synology Inc. Docker is a trademark of Docker, Inc. Emby, Jellyfin and Plex are trademarks of their respective owners. Bobcine is not affiliated with these companies.</p>
<p>This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
"""
    return rahmen(sprache, "impressum", "Legal notice", "Legal notice of bobcine.com.",
                  f'<section class="seitenkopf"><div class="breite schmal"><h1>Legal notice</h1></div></section>'
                  f'<section class="abschnitt" style="padding-top:0"><div class="breite schmal text">{text}</div></section>')


def datenschutzseite(sprache):
    de = sprache == "de"
    s = pfad(sprache, "datenschutz")
    if de:
        text = f"""
<div class="entwurf" role="note"><p><strong>Vorlage.</strong> Markierte Felder vor dem Livegang ausfüllen und die Erklärung rechtlich prüfen lassen (Schweiz: revDSG; für Besucherinnen und Besucher aus der EU: DSGVO).</p></div>
<h2 style="margin-top:0">Kurz gesagt</h2>
<p>Diese Webseite setzt <strong>keine Cookies</strong>, verwendet <strong>keine Analyse- oder Trackingwerkzeuge</strong> und lädt <strong>nichts von fremden Servern</strong> – keine Schriften, keine Skripte, keine Bilder, keine eingebetteten Videos. Alle Dateien kommen von unserem eigenen Webspace. Es gibt kein Kontaktformular und kein Kundenkonto.</p>
<h2>Verantwortlich</h2>
<p>{ph('[NAME]')}, {ph('[ADRESSE]')}, {ph('[PLZ ORT]')}, {ph('[LAND]')}<br>E-Mail: {ph('[E-MAIL]')}</p>
<h2>Was beim Aufruf protokolliert wird</h2>
<p>Wie bei jeder Webseite verarbeitet unser Webhoster {ph('[NAME DES HOSTERS, LAND]')} beim Aufruf technisch notwendige Daten: IP-Adresse, Datum und Uhrzeit, aufgerufene Seite, übertragene Datenmenge, Browser und Betriebssystem (User-Agent) sowie die zuvor besuchte Seite (Referrer). Diese Daten dienen nur dem sicheren Betrieb der Webseite, werden nicht mit anderen Daten zusammengeführt und nach {ph('[ANZAHL]')} Tagen gelöscht. Rechtsgrundlage ist unser berechtigtes Interesse an einem sicheren und stabilen Betrieb (Art. 6 Abs. 1 lit. f DSGVO).</p>
<p>Mit dem Webhoster besteht {ph('[EIN VERTRAG ZUR AUFTRAGSBEARBEITUNG / „KEIN“ – PRÜFEN]')}.</p>
<h2>Links zu anderen Webseiten</h2>
<p>Die Downloads liegen bei GitHub (GitHub, Inc., USA). Erst wenn du einen solchen Link anklickst, verbindet sich dein Browser mit GitHub; dann gilt die Datenschutzerklärung von GitHub. Dasselbe gilt für Links zu TMDb, Docker Hub und anderen fremden Seiten.</p>
<h2>Kontakt per E-Mail</h2>
<p>Schreibst du uns eine E-Mail, verwenden wir deine Angaben nur, um deine Anfrage zu beantworten, und löschen sie, wenn sie nicht mehr gebraucht werden.</p>
<h2>Deine Rechte</h2>
<p>Du kannst Auskunft über deine bei uns gespeicherten Daten verlangen, sie berichtigen oder löschen lassen, ihrer Bearbeitung widersprechen und – in der EU – die Einschränkung der Bearbeitung und die Herausgabe verlangen. Wende dich dafür an {ph('[E-MAIL]')}. Du kannst dich ausserdem beim Eidgenössischen Datenschutz- und Öffentlichkeitsbeauftragten (EDÖB) oder bei der Datenschutzbehörde deines Landes beschweren.</p>
<h2>Und die Software Bobcine?</h2>
<p>Diese Erklärung gilt für die Webseite. Bobcine selbst läuft bei dir und schickt uns keine Daten: kein Konto, keine Telemetrie. Was Bobcine auf deinem Server speichert und was die Verwaltung davon sieht, steht ausführlich in der Datei <code>DATENSCHUTZ.md</code> des Projekts; die wichtigsten Punkte stehen auf der <a href="{rel(s, pfad('de', 'start'))}#datenschutz">Startseite</a>.</p>
<p class="klein">Stand: {ph('[DATUM]')}</p>
"""
        return rahmen(sprache, "datenschutz", "Datenschutz", "Datenschutzerklärung von bobcine.com: keine Cookies, kein Tracking, keine fremden Server.",
                      f'<section class="seitenkopf"><div class="breite schmal"><h1>Datenschutzerklärung</h1></div></section>'
                      f'<section class="abschnitt" style="padding-top:0"><div class="breite schmal text">{text}</div></section>')
    text = f"""
<div class="entwurf" role="note"><p><strong>Template.</strong> Fill in the marked fields before going live and have the policy reviewed (Switzerland: revFADP; visitors from the EU: GDPR). The German version is authoritative.</p></div>
<h2 style="margin-top:0">In short</h2>
<p>This website sets <strong>no cookies</strong>, uses <strong>no analytics or tracking tools</strong> and loads <strong>nothing from other servers</strong> – no fonts, no scripts, no images, no embedded videos. All files come from our own web space. There is no contact form and no customer account.</p>
<h2>Controller</h2>
<p>{ph('[NAME]')}, {ph('[ADRESSE]')}, {ph('[PLZ ORT]')}, {ph('[LAND]')}<br>Email: {ph('[E-MAIL]')}</p>
<h2>What is logged when you visit</h2>
<p>Like any website, our web host {ph('[NAME OF HOST, COUNTRY]')} processes technically necessary data when a page is requested: IP address, date and time, page requested, amount of data transferred, browser and operating system (user agent) and the previous page (referrer). This data only serves the secure operation of the website, is not combined with other data and is deleted after {ph('[NUMBER]')} days. The legal basis is our legitimate interest in secure and stable operation (Art. 6(1)(f) GDPR).</p>
<p>With the web host there is {ph('[A DATA PROCESSING AGREEMENT / “NONE” – CHECK]')}.</p>
<h2>Links to other websites</h2>
<p>The downloads are hosted on GitHub (GitHub, Inc., USA). Only when you click such a link does your browser connect to GitHub; GitHub's privacy policy then applies. The same goes for links to TMDb, Docker Hub and other external sites.</p>
<h2>Contact by email</h2>
<p>If you email us, we only use your details to answer your request and delete them once they are no longer needed.</p>
<h2>Your rights</h2>
<p>You may request information about the data we hold about you, have it corrected or deleted, object to its processing and – in the EU – request restriction of processing and data portability. Contact {ph('[E-MAIL]')}. You may also lodge a complaint with the Swiss Federal Data Protection and Information Commissioner (FDPIC) or the data protection authority of your country.</p>
<h2>And the Bobcine software?</h2>
<p>This policy covers the website. Bobcine itself runs at your place and sends us no data: no account, no telemetry. What Bobcine stores on your server and what the admin can see of it is described in detail in the project's <code>DATENSCHUTZ.md</code>; the key points are on the <a href="{rel(s, pfad('en', 'start'))}#privacy">home page</a>.</p>
<p class="klein">Last updated: {ph('[DATE]')}</p>
"""
    return rahmen(sprache, "datenschutz", "Privacy policy", "Privacy policy of bobcine.com: no cookies, no tracking, no third-party servers.",
                  f'<section class="seitenkopf"><div class="breite schmal"><h1>Privacy policy</h1></div></section>'
                  f'<section class="abschnitt" style="padding-top:0"><div class="breite schmal text">{text}</div></section>')


def lizenzseite(sprache):
    de = sprache == "de"
    with open(os.path.join(WURZEL, "LICENSE"), encoding="utf-8") as f:
        lizenz = f.read()
    if de:
        text = f"""
<p class="einleitung">Bobcine ist ab Version 0.1.44 proprietäre Software. Hier die Bedingungen in Kürze und darunter der vollständige Text des Endnutzer-Lizenzvertrags (EULA).</p>
<h2>In Kürze</h2>
<ul>
<li>Du darfst die veröffentlichten Programme installieren und für dich und deinen Haushalt benutzen.</li>
<li>Kopieren, Verändern, Zurückentwickeln (soweit das Gesetz es nicht erlaubt), das Umgehen von Lizenz- oder Bezahlprüfungen, Weitergeben, Vermieten, der Betrieb als Dienst für Dritte und die Verwendung des Codes in anderen Projekten sind nicht erlaubt.</li>
<li>Für Bestandteile von Dritten (etwa FFmpeg, libmpv, SQLite) gelten deren eigene Lizenzen; die Liste liegt jeder Veröffentlichung als <code>DRITTSOFTWARE.md</code> bei.</li>
<li>Fassungen bis und mit 0.1.43 erschienen unter der GNU AGPL-3.0 und bleiben unter dieser Lizenz.</li>
</ul>
<p>Massgebend ist der deutsche Text (Teil A). Die Lizenz liegt außerdem jeder <a href="{RELEASES}">Veröffentlichung</a> als Datei <code>LICENSE</code> bei.</p>
<h2 id="eula">Endnutzer-Lizenzvertrag (EULA)</h2>
<div class="lizenztext" role="region" aria-label="Lizenztext" tabindex="0">{esc(lizenz)}</div>
"""
        titel, h1, beschr = "Lizenz", "Lizenz", "Lizenz und Endnutzer-Lizenzvertrag (EULA) von Bobcine."
    else:
        text = f"""
<p class="einleitung">From version 0.1.44 on, Bobcine is proprietary software. Here are the terms in short, followed by the full text of the End User License Agreement (EULA).</p>
<h2>In short</h2>
<ul>
<li>You may install the published programs and use them for yourself and your household.</li>
<li>Copying, modifying, reverse engineering (unless the law allows it), circumventing license or payment checks, redistributing, renting, running it as a service for third parties and using the code in other projects are not permitted.</li>
<li>Third-party components (such as FFmpeg, libmpv, SQLite) are under their own licenses; the list is included with every release as <code>DRITTSOFTWARE.md</code> / <code>THIRD_PARTY.md</code>.</li>
<li>Versions up to and including 0.1.43 were released under the GNU AGPL-3.0 and remain under that license.</li>
</ul>
<p>The German text (Part A) is authoritative; Part B is an English translation. The license is also included with every <a href="{RELEASES}">release</a> as the file <code>LICENSE</code>.</p>
<h2 id="eula">End User License Agreement (EULA)</h2>
<div class="lizenztext" role="region" aria-label="License text" tabindex="0" lang="de">{esc(lizenz)}</div>
"""
        titel, h1, beschr = "License", "License", "License and End User License Agreement (EULA) of Bobcine."
    text = text.replace("außerdem", "ausserdem")
    return rahmen(sprache, "lizenz", titel, beschr,
                  f'<section class="seitenkopf"><div class="breite schmal"><h1>{h1}</h1></div></section>'
                  f'<section class="abschnitt" style="padding-top:0"><div class="breite schmal text">{text}</div></section>')


def seite404():
    inhalt = """
<section class="seitenkopf zentriert">
  <div class="breite schmal">
    <p class="ueber">404</p>
    <h1>Diese Seite gibt es nicht.</h1>
    <p class="einleitung">Vielleicht hat sich die Adresse geändert. <a href="/">Zur Startseite</a></p>
    <p class="einleitung" lang="en">This page does not exist. <a href="/en/">Go to the home page</a></p>
  </div>
</section>
"""
    # Die 404-Seite liefert der Webserver unter beliebigen Adressen aus;
    # darum hier Links ab der Wurzel.
    seite = rahmen("de", "", "Seite nicht gefunden", "Diese Seite gibt es nicht.", inhalt, seite_override="")

    def absolut(m):
        wert = m.group(2)
        if re.match(r"(https?:|#|/|mailto:)", wert):
            return m.group(0)
        return f'{m.group(1)}="/{"" if wert == "./" else wert}"'
    seite = re.sub(r'(href|src|srcset)="([^"]*)"', absolut, seite)
    return seite.replace('<meta name="description"', '<meta name="robots" content="noindex">\n<meta name="description"')


# ----------------------------------------------------------------------------

def schreiben(rel_pfad, inhalt):
    ziel = os.path.join(ZIEL, rel_pfad)
    if rel_pfad.endswith(".html"):
        # Codeblöcke scrollen waagrecht: mit der Tastatur erreichbar machen.
        inhalt = inhalt.replace("<pre>", '<pre tabindex="0">')
    os.makedirs(os.path.dirname(ziel), exist_ok=True)
    with open(ziel, "w", encoding="utf-8") as f:
        f.write(inhalt)
    return rel_pfad


def main():
    erzeugt = []
    bauer = {"start": startseite, "download": downloadseite, "preise": preisseite, "anleitung": anleitungsseite,
             "faq": faqseite, "impressum": impressumseite, "datenschutz": datenschutzseite, "lizenz": lizenzseite}
    for sprache in ("de", "en"):
        for k, f in bauer.items():
            erzeugt.append(schreiben(pfad(sprache, k) + "index.html", f(sprache)))
    erzeugt.append(schreiben("404.html", seite404()))
    erzeugt.append(schreiben("robots.txt", f"User-agent: *\nAllow: /\nSitemap: {WEBSEITE}/sitemap.xml\n"))
    urls = "".join(f"  <url><loc>{WEBSEITE}/{pfad(sp, k)}</loc></url>\n" for sp in ("de", "en") for k in SEITEN)
    erzeugt.append(schreiben("sitemap.xml", '<?xml version="1.0" encoding="UTF-8"?>\n'
                             '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n' + urls + "</urlset>\n"))
    print(f"{len(erzeugt)} Dateien in {os.path.relpath(ZIEL, WURZEL)}/ geschrieben (Downloads: {RELEASE_REPO})")


if __name__ == "__main__":
    main()
