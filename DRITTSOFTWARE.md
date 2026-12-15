# Drittsoftware und Datenquellen

*Stand: 2. Dezember 2026 · [English version](THIRD_PARTY.md)*

Bobcine selbst ist ab Version 0.1.44 **proprietär** (© 2026 Die
Bobcine-Autoren, alle Rechte vorbehalten; siehe [LICENSE](LICENSE)).
Fassungen bis 0.1.43 erschienen unter der AGPL-3.0-only und bleiben unter
dieser Lizenz. Diese Datei listet alles, was **nicht** von den Bobcine-Autoren
stammt: was in Bobcine eingebaut ist, was in den Docker-Abbildern und Apps
mitkommt, was du selbst getrennt beziehst, und welche Online-Dienste Bobcine
abfragt — und für jeden Baustein, ob er sich mit proprietärer Weitergabe
verträgt und welche Pflichten daraus folgen.

Die vollständigen Lizenztexte der Bibliotheken, die in der Bobcine-Binärdatei
stecken, stehen im Anhang von [THIRD_PARTY.md](THIRD_PARTY.md#appendix-license-texts);
die Texte von GPL-2.0, GPL-3.0, LGPL-2.1, LGPL-3.0 und Apache-2.0 liegen
unverändert im Ordner [`lizenztexte/`](lizenztexte/) und kommen mit jedem
Paket, jedem Abbild und jeder Windows-Installation mit.

## Übersicht: Verträglich mit proprietärer Weitergabe?

| Baustein | Lizenz | Wie verbunden | Verträglich? | Pflichten und wie Bobcine sie erfüllt |
|---|---|---|---|---|
| Go, go-sqlite3, SQLite, go-qrcode (Server) | BSD-3-Clause, MIT, gemeinfrei | eingebaut (statisch) | ja | Lizenzhinweise in jeder Kopie: THIRD_PARTY.md liegt in Paket und Abbild |
| go-webview2, go-winloader, x/sys (Windows) | MIT, ISC, BSD-3-Clause | eingebaut | ja | Hinweise im Installationsordner (THIRD_PARTY.md) |
| **libmpv** (Windows, `libmpv-2.dll`) | **LGPL-3.0-or-later** als Ganzes (ab dem nächsten Bau, siehe Abschnitt 9) | dynamisch, zur Laufzeit geladen, austauschbar | **ja, nur als LGPL-Fassung** | Lizenztexte beilegen (`lizenztexte/`), Hinweis im Über-Fenster, Quelltext anbieten (`bobcine-vX-libmpv-quellen.tar.xz`), Austausch der DLL und Zurückentwickeln zur Fehlersuche erlauben (LICENSE Ziffer 5.2) |
| FFmpeg für den Umwandlungs-Helfer (Windows, `ffmpeg.exe`, `ffprobe.exe`) | GPL-3.0-or-later (statischer GPL-Bau mit x264, x265 u. a.) | eigene Programme, vom Helfer als Prozess aufgerufen (Aggregat) | ja | Lizenztexte beilegen (`lizenztexte/`), Quelltext genau dieses Baus anbieten (Abschnitt 9, Punkt 6; `bobcine-vX-ffmpeg-windows-quellen.tar.teil00` …) |
| FFmpeg, x264, x265, BusyBox, 7-Zip u. a. (Docker-Abbild) | GPL-2.0/3.0-or-later, GPL-2.0-only, LGPL | eigene Programme, als Prozess aufgerufen (Aggregat) | ja | Lizenztexte im Abbild, Quelltext anbieten (`bobcine-vX-gpl-quellen.tar`, schriftliches Angebot unten) |
| AndroidX, Compose, Media3, Coil, Kotlin, Tink (Android) | Apache-2.0 | eingebaut | ja | Lizenztext und NOTICE weitergeben — Android: in der App unter Einstellungen › Über › „Lizenzen der Drittsoftware“; iOS: offener Punkt 2 |
| desugar_jdk_libs (Android) | GPL-2.0-only WITH Classpath-exception-2.0 | eingebaut | ja (Classpath-Ausnahme) | Hinweis und Lizenztext (`lizenztexte/GPL-2.0.txt`, `lizenztexte/Classpath-exception-2.0.txt`), in der App unter „Lizenzen der Drittsoftware“ |
| Google Play services Cast (Android), Google Cast iOS SDK | proprietär (Google) | eingebaut | ja | Googles Bedingungen; mitgelieferte Open-Source-Hinweise des SDK |
| GTMSessionFetcher (iOS) | Apache-2.0 | eingebaut | ja | wie Apache-2.0 oben |
| Inter Display (nur Buchstabenformen in der Wortmarke) | OFL-1.1 | in Pfade umgewandelt | ja | keine Schriftdatei weitergegeben |
| TMDB-Logo | Marke von TMDB | Bild | ja | unverändert, nach TMDBs Bedingungen |

**Nichts unter GPL oder AGPL ist in Bobcines eigenen Programmcode gelinkt**,
sobald die Windows-App mit der neuen LGPL-libmpv gebaut ist (siehe
Abschnitt 9 und offenen Punkt 1). Bis dahin enthält die zuletzt
veröffentlichte DLL (`libmpv-20261126`) eine GPL-Fassung von mpv — mit einer
proprietären `Bobcine.exe` darf sie **nicht** mehr weitergegeben werden.

Spalte **„Wie"**:

- **eingebaut** – steckt in der Bobcine-Binärdatei bzw. App, die das Projekt verbreitet
- **im Abbild** – liegt im Docker-Abbild `ghcr.io/ada462790-beep/bobcine`, ist aber ein eigenes Programm
- **getrennt** – nicht Teil von Bobcine; du lädst es selbst vom Herausgeber
- **Dienst** – ein Online-Dienst, den dein Server abfragt (mit deinem eigenen Schlüssel)
- **nur Bau** – wird nur zum Bauen oder Prüfen gebraucht, nicht ausgeliefert

---

## 1. Bobcine-Server (Binärdatei `bobcine`, `bobcine-relay`)

| Name | Fassung | Lizenz (SPDX) | Quelle | Wie | Pflichten / erfüllt |
|---|---|---|---|---|---|
| Go-Standardbibliothek und -Laufzeit | 1.27 (Bau-Abbild `golang:1.27-alpine`) | BSD-3-Clause | <https://go.dev/LICENSE> | eingebaut | Lizenzhinweis in jeder Kopie: Text im Anhang von THIRD_PARTY.md, die Datei liegt im Abbild und im Release-Paket |
| github.com/mattn/go-sqlite3 | v1.14.53 | MIT | <https://github.com/mattn/go-sqlite3> | eingebaut (nur `bobcine`) | wie oben; Text in `server/vendor/github.com/mattn/go-sqlite3/LICENSE` |
| SQLite (Amalgamation, in go-sqlite3 enthalten) | 3.54.1 | blessing (gemeinfrei) | <https://sqlite.org/copyright.html> | eingebaut (nur `bobcine`) | keine |
| github.com/skip2/go-qrcode | v0.0.0-20200617195104-da1b6568686e | MIT | <https://github.com/skip2/go-qrcode> | eingebaut | wie oben; Text in `server/vendor/github.com/skip2/go-qrcode/LICENSE` |
| musl (C-Bibliothek, über Zig 0.17.1) | 1.2.5 | MIT | <https://musl.libc.org> | eingebaut, statisch — nur `bobcine` im Synology-Paket (SPK) | Lizenzhinweis in jeder Kopie: Text im Anhang von THIRD_PARTY.md, liegt im SPK unter `share/` |

Alle diese Lizenzen erlauben proprietäre Weitergabe. Sie verlangen nur,
dass ihr Urheberrechts- und Lizenzhinweis jede Kopie begleitet — erfüllt:
THIRD_PARTY.md (mit den Texten im Anhang) liegt im Release-Paket und im
Abbild unter `/usr/share/licenses/bobcine/`.

Auf Linux ist `bobcine` dynamisch gegen die C-Bibliothek des Systems gelinkt
(glibc im Release-Paket, musl im Abbild) – das sind Systembibliotheken im
Sinne der GPL. Auf Windows kommen Laufzeitteile von MinGW-w64 dazu
(GCC Runtime Library Exception bzw. MIT/ZPL), die das erlauben.

Ausnahme: Im **Synology-Paket** (`bobcine-vX-synology-*.spk`) ist `bobcine`
statisch gegen musl gelinkt (MIT, Hinweis siehe oben), damit es nicht an der
glibc von DSM hängt — bewusst nicht gegen glibc, deren LGPL bei statischem
Linken verlangte, dass sich Bobcine neu linken lässt. Die Laufzeitteile von
Zig (compiler-rt) stehen unter Apache-2.0 mit LLVM-Ausnahme und verlangen
für Programme keinen Hinweis. **FFmpeg liegt nicht im SPK:** Das Paket hängt
vom Paket „FFmpeg 8" (`ffmpeg8`) von SynoCommunity ab, das der Benutzer aus
deren Paketquelle installiert und das SynoCommunity samt Quelltext
weitergibt; Bobcine ruft es nur als eigenes Programm auf.

## 2. Docker-Abbild `bobcine` (früher `bobine`, davor `lumen-media`)

Das Abbild beruht auf **Alpine Linux 3.25** (`alpine:3.25`). Ausser der
Bobcine-Binärdatei und `docker-start.sh` stammt alles aus den Paketen von
Alpine. Bobcine ruft FFmpeg (und 7-Zip) als **eigene Programme** auf und
linkt sie nicht; sie bleiben unter ihrer eigenen Lizenz (das ist ein
„Aggregat" im Sinne der GPL, keine Verbindung zu einem Werk). Das gilt auch
mit einer proprietären Bobcine-Binärdatei: Die Weitergabe ist erlaubt,
solange Lizenztexte und Quelltext-Angebot für die GPL-Programme mitkommen.
**Das Abbild enthält eine GPL-Fassung von FFmpeg** (Alpine baut mit
`--enable-gpl --enable-version3`, also GPL-3.0-or-later) samt x264 und
x265 — für ein eigenes Programm, das nur aufgerufen wird, ist das in
Ordnung.

Fassungen nach Alpine 3.25 (x86_64, Stand 11.12.2026; die genaue Liste jedes
Abbilds liegt darin unter `/usr/share/licenses/bobcine/alpine-pakete.txt`):

| Paket | Fassung | Lizenz laut Alpine | Wie |
|---|---|---|---|
| ffmpeg, ffmpeg-libav* | 9.1-r0 | GPL-2.0-or-later AND LGPL-2.1-or-later; gebaut mit `--enable-gpl --enable-version3` (also insgesamt **GPL-3.0-or-later**), ohne `--enable-nonfree` | im Abbild |
| x264-libs | 0.164.3108-r1 | GPL-2.0-or-later | im Abbild (von ffmpeg gezogen) |
| x265-libs | 4.2-r0 | GPL-2.0-or-later | im Abbild (von ffmpeg gezogen) |
| weitere Codec-Bibliotheken von ffmpeg (dav1d, aom, opus, vorbis, vpx, lame, libass …) | je nach Alpine | BSD, LGPL, MIT u. a. | im Abbild |
| libssl3 / libcrypto3 (OpenSSL) | 3.5.x | Apache-2.0 | im Abbild |
| 7zip (7-Zip, Programm `7zz`) | 26.06-r0 | LGPL-2.0-only laut Alpine (7-Zip selbst: LGPL-2.1-or-later, einzelne Teile BSD-3-Clause); Alpine baut ohne den RAR-Code (`DISABLE_RAR=1`), die unRAR-Einschränkung gilt darum nicht | im Abbild; Bobcine ruft es als eigenes Programm auf (ISO-Abbilder auspacken für „In MKV umwandeln“), Quelltext über `tools/gpl_quellen.sh` |
| busybox | 1.38.0-r9 | GPL-2.0-only | im Abbild (Basis) |
| musl | 1.2.6-r7 | MIT | im Abbild (Basis) |
| alpine-baselayout, apk-tools | 3.8.0-r0, 3.0.11-r0 | GPL-2.0-only | im Abbild (Basis) |
| zlib | 1.4-r0 | Zlib | im Abbild |
| tzdata | 2026f-r0 | Public-Domain | im Abbild |
| ca-certificates | 20261020-r0 | MPL-2.0 AND MIT | im Abbild |
| su-exec | 0.3-r0 | MIT | im Abbild |
| libva | 2.24.1-r0 | MIT | im Abbild |
| mesa-va-gallium | 26.3.1-r0 | MIT AND SGI-B-2.0 AND BSL-1.0 | im Abbild |
| intel-media-driver (nur x86_64) | 26.2.4-r0 | BSD-3-Clause AND MIT | im Abbild |
| libva-intel-driver (nur x86_64) | 2.4.1-r2 | MIT | im Abbild |
| onevpl-intel-gpu, libvpl (nur x86_64) | 26.2.4-r0, 2.17.0-r0 | MIT | im Abbild |

Hinweis: Fehlt das Paket `onevpl-intel-gpu` einmal (in älteren Alpine-Fassungen
gab es es nicht), fällt das Dockerfile auf `intel-media-driver` allein zurück.

**Pflichten aus der GPL und wie Bobcine sie erfüllt.** Wer ein Abbild mit
GPL-Programmen weitergibt, muss den Lizenztext beilegen und den
dazugehörigen Quelltext zugänglich machen. Die Texte von GPL und LGPL
liegen im Abbild unter `/usr/share/licenses/bobcine/lizenztexte/`. An jeder
Veröffentlichung hängt `bobcine-vX-gpl-quellen.tar` mit Alpines Rezepten und
den geprüften Quellarchiven aller GPL- und LGPL-Pakete des Abbilds
(`quellen.yml`) — mit dem Geheimnis `RELEASE_REPO_TOKEN` auch im
öffentlichen Release-Repository, damit das Angebot erreichbar bleibt, wenn
das Code-Repository privat ist. Das Abbild nennt ausserdem:

- die genaue Alpine-Fassung und jede Paketfassung in
  `/usr/share/licenses/bobcine/alpine-pakete.txt` (beim Bauen erzeugt),
- die Bauanleitungen und Patches: Alpine *aports*, Zweig `3.25-stable`,
  <https://gitlab.alpinelinux.org/alpine/aports/-/tree/3.25-stable>
  (Spiegel: <https://github.com/alpinelinux/aports/tree/3.25-stable>),
- die unveränderten Quellarchive: <https://distfiles.alpinelinux.org/distfiles/v3.25/>
  (dort liegen z. B. `ffmpeg-9.1.tar.xz`, `x265_4.2.tar.gz`, `busybox-1.38.0.tar.bz2`).

**Schriftliches Angebot (GPL-2.0 §3 b, GPL-3.0 §6 b, LGPL).** Die
Bobcine-Autoren senden jedem, der danach fragt, für mindestens drei Jahre
nach der letzten Weitergabe einer Fassung den vollständigen entsprechenden
Quelltext der GPL- und LGPL-Bestandteile dieser Fassung (Docker-Abbild und
`libmpv-2.dll`) auf einem üblichen Datenträger oder zum Herunterladen, gegen
höchstens die Kosten der Weitergabe. Anfragen über ein Issue im öffentlichen
Release-Repository <https://github.com/ada462790-beep/bobcine-releases/issues>.

**Vermittler-Abbild `bobcine-relay`** (früher `bobine-relay`, davor `lumen-media-relay`): `scratch` ohne Alpine-Pakete;
enthält nur `bobcine-relay` (eigener Code, proprietär, mit der
Go-Standardbibliothek unter BSD-3-Clause), `LICENSE` und `THIRD_PARTY.md`.

## 3. Web-Oberfläche (`server/cmd/bobcine/web`)

Keine fremden Skripte, Stylesheets, Schriften oder Bilder.

- Alle Dateien tragen die Bobcine-Kopfzeile (proprietär,
  `LicenseRef-Bobcine-Proprietary`).
- Symbole sind eigene, einfache SVG-Pfade im Code (`I = {…}` in `app.js`);
  das Bobcine-Symbol entsteht mit `tools/symbol_bauen.py`.
- Schrift: nur ein Verweis auf Systemschriften (`-apple-system`,
  `"SF Pro Text"`, `Inter`, `system-ui`). Es wird **keine** Schriftdatei
  mitgeliefert; auf Apple-Geräten nimmt der Browser die vorhandene
  Systemschrift. Keine SF-Symbols-Grafiken, keine kopierten Apple-Bilder.
- 🍅 ist ein Emoji der Systemschrift. „IMDb" und „Rotten Tomatoes" werden
  nur als Namen der Quelle genannt (beschreibende Nennung, keine Logos).
- Das **TMDB-Logo** (`web/tmdb.svg`) ist TMDBs offizielles Logo, unverändert,
  wie es TMDBs API-Bedingungen im „Über"-Teil verlangen. Es ist eine Marke
  von TMDB und fällt nicht unter Bobcines Lizenz.

## 4. Android-Apps (`android/`)

| Name | Fassung | Lizenz (SPDX) | Quelle | Wie |
|---|---|---|---|---|
| AndroidX Core, Lifecycle, Activity, WorkManager, Security-Crypto, MediaRouter | 1.15.0 / 2.8.7 / 1.9.3 / 2.12.0 / 1.1.0 / 1.9.0 | Apache-2.0 | <https://android.googlesource.com/platform/frameworks/support> | eingebaut |
| Jetpack Compose (UI, Material 3, Material Icons Extended) | BOM 2026.12.00 | Apache-2.0 | wie oben | eingebaut |
| AndroidX TV (tv-foundation, tv-material) | 1.0.0 / 1.1.0 | Apache-2.0 | wie oben | eingebaut (TV-App) |
| AndroidX Media3 (ExoPlayer, HLS, UI, Session) | 1.5.1 | Apache-2.0 | <https://github.com/androidx/media> | eingebaut |
| Coil (mit OkHttp, Okio) | 2.7.0 | Apache-2.0 | <https://github.com/coil-kt/coil> | eingebaut |
| Kotlin-Standardbibliothek, kotlinx-coroutines | 2.5.0 | Apache-2.0 | <https://github.com/JetBrains/kotlin> | eingebaut |
| Google Tink (über security-crypto) | – | Apache-2.0 | <https://github.com/tink-crypto> | eingebaut |
| desugar_jdk_libs | 2.1.5 | GPL-2.0-only WITH Classpath-exception-2.0 | <https://github.com/google/desugar_jdk_libs> | eingebaut |
| **Google Play services Cast Framework** (mit play-services-base, -basement, -cast, -tasks, datatransport) | 23.0.0 | **proprietär** (Android Software Development Kit License) | <https://developers.google.com/cast> | eingebaut (**nur Handy-App**) |
| JUnit | 4.13.2 | EPL-1.0 | <https://junit.org/junit4/> | nur Bau |
| Android Gradle Plugin, Gradle, Kotlin-Compiler | 9.5.3 / 9.6.1 / 2.5.0 | Apache-2.0 | – | nur Bau |

Alle Bausteine erlauben eine proprietäre App. Apache-2.0 verlangt, dass
eine Kopie der Lizenz und die NOTICE-Dateien der Bibliotheken mit der App
weitergegeben werden. Beide Apps zeigen sie darum selbst unter
Einstellungen › Über › „Lizenzen der Drittsoftware“: Der Gradle-Task in
`android/drittsoftware.gradle.kts` sammelt beim Bauen aus den
Laufzeit-Abhängigkeiten jeder Variante Name, Fassung, Lizenz (aus der POM)
und die NOTICE-/LICENSE-/third_party_licenses-Dateien aus JAR und AAR und
legt sie mit den Texten aus `lizenztexte/` als Asset ab. `desugar_jdk_libs` steht unter der GPL
mit Classpath-Ausnahme: Die Ausnahme erlaubt ausdrücklich, sie mit Code
unter beliebiger Lizenz zu verbinden. Das **Cast-SDK** ist proprietär; mit
der AGPL brauchte es eine zusätzliche Erlaubnis (LICENSE-EXCEPTIONS bis
v0.1.43), mit einer proprietären App ist es kein Widerspruch mehr.
Die TV-App enthält kein Cast und keine Google-Play-Bibliothek.

## 5. Apple-Apps (`apple/`)

- `BobcineKit` ist Bobcines eigenes Paket.
- **Google Cast iOS SDK** (nur im Bau für iPhone und iPad, nicht am Mac und
  nicht auf dem Apple TV), siehe Tabelle. Es startet erst, wenn Chromecast
  unter Einstellungen › Wiedergabe eingeschaltet ist (Standard: aus).

| Name | Version | Lizenz (SPDX) | Quelle | Wie |
|---|---|---|---|---|
| **Google Cast iOS SDK** (`GoogleCast.xcframework`, Produkt `GoogleCastDynamic`) | 4.8.6 | **proprietär** (Google APIs Terms of Service und Google Cast SDK Additional Developer Terms of Service) | <https://developers.google.com/cast/docs/ios_sender>, Binärdatei von dl.google.com | eingebaut (**nur iPhone/iPad**); seine eigenen Open-Source-Hinweise (`OpenSourceLicenses` im Archiv) liegen als `apple/Lizenzen/GoogleCast-OpenSource.txt` in der App (erzeugt mit `tools/apple_cast_lizenzen.py`) |
| google-cast-ios-sdk (nur das Swift-Paket-Manifest) | 4.8.6 | Apache-2.0 | <https://github.com/googlecast/google-cast-ios-sdk> | nur Bau |
| GTMSessionFetcher (Abhängigkeit des Cast-SDK) | 3.x | Apache-2.0 | <https://github.com/google/gtm-session-fetcher> | eingebaut (nur iPhone/iPad) |

Das proprietäre Cast-SDK und eine proprietäre App vertragen sich; der
frühere offene Punkt (die AGPL-Ausnahme deckte das iOS-SDK nicht ab) ist
damit erledigt. Lizenztext von GTMSessionFetcher (Apache-2.0, ohne NOTICE)
und die Open-Source-Hinweise des Cast-SDK liegen im App-Bündel und stehen
unter Einstellungen › Über › Lizenzen der Drittsoftware (iPhone, iPad, Mac,
Apple TV; die Liste dazu: `apple/Lizenzen/drittsoftware.json`). Mac und
Apple TV bauen kein Paket von Dritten ein; die Seite sagt das.

- Benutzt nur Systemframeworks von Apple (SwiftUI, AVKit, AVFoundation,
  UIKit/AppKit, CryptoKit, Security, ImageIO, PhotosUI, Observation) – sie
  gehören zum Betriebssystem und werden nicht mitgeliefert.
- Symbole aus SF Symbols werden nur über `Image(systemName:)` vom System
  geholt, nicht kopiert; Apple erlaubt das in Apps für Apple-Plattformen.
- App-Symbole entstehen mit `tools/symbol_bauen.py` (eigene Grafik).
- XcodeGen und XCTest: nur Bau.

## 6. Optionaler Begleiter: Aktualisierer (Watchtower)

| Name | Fassung | Lizenz | Quelle | Wie |
|---|---|---|---|---|
| Watchtower (gepflegte Fassung) | `nickfedor/watchtower:1.24.0` | Apache-2.0 | <https://github.com/nicholas-fedor/watchtower> | **getrennt** |

**Nicht Teil von Bobcine.** Bobcine liefert Watchtower nicht aus und baut es
nicht. Die Zeilen in `docker-compose.yml` sind auskommentiert; wer sie
einschaltet, lädt das Abbild selbst vom Docker Hub des Herausgebers
(`nickfedor/watchtower`). Es gelten dessen Lizenz (Apache-2.0) und Hinweise.
Watchtower geht auf `containrrr/watchtower` zurück (ebenfalls Apache-2.0);
das Label `com.centurylinklabs.watchtower.enable` ist nur ein Name, den
Watchtower erwartet.

## 7. Online-Dienste

Bobcine fragt diese Dienste nur ab, wenn die Verwaltung dafür **einen eigenen
Schlüssel** hinterlegt (bzw. bei der Wikipedia: wenn TMDb keine Biografie
hat). Es gelten die Bedingungen des jeweiligen Dienstes; wer den Schlüssel
anlegt, stimmt ihnen zu.

| Dienst | Was Bobcine holt | Bedingungen | Hinweis in Bobcine |
|---|---|---|---|
| **TMDB** (The Movie Database) | Poster, Beschreibungen, Besetzung, Folgen | <https://www.themoviedb.org/api-terms-of-use>; kostenlos nur nicht-kommerziell; Nennung im „Über"-Teil verlangt | Einstellungen › „Datenquellen und Drittsoftware" und Verwaltung › Poster und Beschreibungen: „This product uses the TMDB API but is not endorsed or certified by TMDB." (übersetzt in der Oberflächensprache, wörtlich auf Englisch) |
| **OMDb** | IMDb- und Rotten-Tomatoes-Wertungen | Inhalte unter CC BY-NC 4.0, <https://www.omdbapi.com/legal.htm> | Einstellungen › „Datenquellen und Drittsoftware" |
| **Wikipedia** | Kurzbiografien von Personen | Texte unter CC BY-SA 4.0, <https://foundation.wikimedia.org/wiki/Policy:Terms_of_Use> | Personenseite: „Quelle: Wikipedia" mit Link zum Artikel; Lizenz in den Einstellungen |
| **OpenSubtitles** | Untertitel | Bedingungen auf <https://www.opensubtitles.com>, API: <https://opensubtitles.tawk.help/article/about-the-api> | Einstellungen › „Datenquellen und Drittsoftware" |
| **GitHub** (api.github.com) | Prüfung auf neue Fassungen im öffentlichen Release-Repository `ada462790-beep/bobcine-releases` (einstellbar mit `BOBCINE_UPDATE_REPO`) | GitHub-Nutzungsbedingungen | – |
| **TMDB-Konto** eines Profils | Abgleich der Bewertungen (senden und holen), nur wenn das Profil sich selbst verbindet; über `api.themoviedb.org`, Anmeldung auf `www.themoviedb.org` | wie oben | Ich › Bewertungen, mit Hinweis auf öffentliche Durchschnitte und die Merkliste dort |
| **Trakt** | Abgleich der Bewertungen eines Profils über `api.trakt.tv`, nur mit einer eigenen App des Besitzers (`BOBCINE_TRAKT_CLIENT_ID`/`BOBCINE_TRAKT_CLIENT_SECRET` oder Verwaltung › Metadaten) und wenn das Profil sich selbst verbindet | <https://trakt.tv/terms>, API: <https://trakt.docs.apiary.io> | Ich › Bewertungen |
| TheTVDB, IMDb | nur Links auf deren Seiten, keine Daten (IMDb: Bewertungen nur als hochgeladener Export, ohne Anfrage an IMDb) | – | – |
| Google Cast (Default Media Receiver) | Wiedergabe auf dem Chromecast (Android, iPhone/iPad, Chrome) | Google-Bedingungen, siehe [DATENSCHUTZ.md](DATENSCHUTZ.md#chromecast) | – |

## 8. Werkzeuge und CI

GitHub Actions (nur benutzt, nicht ausgeliefert): `actions/checkout`,
`actions/setup-go`, `actions/setup-java`, `actions/upload-artifact`,
`actions/download-artifact` (MIT), `docker/setup-qemu-action`,
`docker/setup-buildx-action`, `docker/login-action`,
`docker/build-push-action` (Apache-2.0), `gradle/actions/setup-gradle`
(MIT), `softprops/action-gh-release` (MIT). Für die Windows-App kommt NSIS
dazu (auf dem Windows-Rechner von GitHub, nötigenfalls über Chocolatey). Die Skripte in `tools/` sind
eigene Arbeit; `tools/symbol_bauen.py` und `tools/logo/logo_bauen.py`
benutzen Pillow (MIT-CMU), fontTools (MIT) und rsvg-convert (LGPL), die
nicht ausgeliefert werden. Die Wortmarke (Spule + „Bobcine", `docs/bobcine-wortmarke*.svg`
und das Bild in der PDF-Anleitung) enthält Buchstabenformen aus **Inter
Display** (© The Inter Project Authors, SIL Open Font License 1.1, in
Pfade umgewandelt; die OFL erlaubt das ausdrücklich). Eine Schriftdatei
wird nicht ausgeliefert.

## 9. Windows-App (`desktop/windows/`)

| Name | Fassung | Lizenz (SPDX) | Quelle | Wie | Pflichten / erfüllt |
|---|---|---|---|---|---|
| Go-Standardbibliothek und -Laufzeit | 1.27 | BSD-3-Clause | <https://go.dev/LICENSE> | eingebaut (`Bobcine.exe`) | Text im Anhang; THIRD_PARTY.md liegt im Installationsordner |
| github.com/wailsapp/go-webview2 (Pakete `edge`, `webviewloader`) | v1.0.23 | MIT (`webviewloader`: ISC) | <https://github.com/wailsapp/go-webview2> | eingebaut | Texte im Anhang von THIRD_PARTY.md |
| github.com/jchv/go-winloader | v0.0.0-20210711035445-715c2860da7e | ISC | <https://github.com/jchv/go-winloader> | eingebaut | Text im Anhang von THIRD_PARTY.md |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause | <https://go.googlesource.com/sys> | eingebaut | derselbe Text wie für Go (Anhang) |
| github.com/tc-hib/winres (mit nfnt/resize, golang.org/x/image) | v0.3.1 | 0BSD-artig (ISC ohne Hinweispflicht); ISC; BSD-3-Clause | <https://github.com/tc-hib/winres> | nur Bau | legt Symbol, Manifest und Versionsangaben der `.exe` an (`werkzeuge/ressourcen`) |
| NSIS (Installer-Rahmen) | 3.x | zlib/libpng (einzelne Teile bzip2, CPL) | <https://nsis.sourceforge.io/License> | im Installer (der kleine Entpacker, der den Installer ausführt) | zlib verlangt keinen Hinweis in Binärdateien; genannt der Vollständigkeit halber |
| FFmpeg für den Umwandlungs-Helfer (`ffmpeg.exe`, `ffprobe.exe`: FFmpeg mit x264, x265 und weiteren Bibliotheken, statisch gebaut, mit den Hardware-Kodierern NVENC, QSV und AMF) | gepinnt in [`desktop/windows/helfer/ffmpeg.txt`](desktop/windows/helfer/ffmpeg.txt) (Archiv und SHA-256) | **GPL-3.0-or-later** als Ganzes (FFmpeg mit `--enable-gpl --enable-version3`; x264, x265 GPL-2.0-or-later; übrige Bibliotheken LGPL, BSD, MIT u. a.) | <https://ffmpeg.org/> und die Quellen-Adresse in `ffmpeg.txt` | im Installer neben `Bobcine.exe`, unverändert; **eigene Programme**, die `bobcine-helfer.exe` als Prozess startet — weder `Bobcine.exe` noch der Helfer laden sie in den eigenen Prozess (Aggregat wie FFmpeg im Docker-Abbild) | Lizenztexte (GPL-2.0, GPL-3.0, LGPL) liegen im Ordner `lizenztexte`; Quelltext genau dieses Baus anbieten — `bobcine-vX-ffmpeg-windows-quellen.tar.teil00` … an jeder Veröffentlichung (Punkt 6); beim Bau mit Prüfsumme geladen ([`helfer/laden.sh`](desktop/windows/helfer/laden.sh)), steht nicht im Repository |
| Umwandlungs-Helfer (`bobcine-helfer.exe`) | wie Bobcine | proprietär (Bobcine) | `server/cmd/bobcine-helfer` | im Installer neben `Bobcine.exe`; die App startet ihn als Kindprozess | keine Drittsoftware — Bibliotheken wie beim Server (Abschnitt 1) |
| Microsoft Edge WebView2 Runtime | Evergreen | Microsoft-Lizenz (proprietär) | <https://developer.microsoft.com/microsoft-edge/webview2/> | **getrennt** – Teil von Windows bzw. von Microsoft geladen | Bobcine liefert sie nicht aus und linkt sie nicht; sie ist eine Systemkomponente |
| WebView2-Bootstrapper (`MicrosoftEdgeWebview2Setup.exe`) | aktuell beim Bau | Microsoft, weitergeben erlaubt (WebView2 Distribution) | <https://developer.microsoft.com/microsoft-edge/webview2/#download> | im Installer, unverändert; läuft nur, wenn WebView2 fehlt | beim Bau von Microsoft geladen und auf Microsofts Unterschrift geprüft; steht nicht im Repository |
| libmpv (`libmpv-2.dll`: mpv mit FFmpeg, libplacebo, libass, HarfBuzz, FreeType, FriBidi, dav1d, Little CMS, shaderc mit glslang und SPIRV-Tools, SPIRV-Cross, zlib; alles statisch in einer DLL) | selbst gebaut aus festen Fassungen: [`desktop/windows/mpv/bau/pakete.txt`](desktop/windows/mpv/bau/pakete.txt) (Tag und Commit je Paket, u. a. mpv v0.42.0, FFmpeg n9.0.2, libplacebo v7.387.0); welche DLL eingebaut wird: [`desktop/windows/mpv/libmpv.txt`](desktop/windows/mpv/libmpv.txt) (Vorab-Veröffentlichung `libmpv-JJJJMMTT`, SHA-256) | **LGPL-3.0-or-later** als Ganzes, ab dem nächsten Bau (mpv mit `-Dgpl=false` LGPL-2.1-or-later; FFmpeg LGPL-2.1-or-later, ohne `--enable-gpl` und ohne `--enable-nonfree`; libplacebo und FriBidi LGPL-2.1-or-later; libass ISC; HarfBuzz und Little CMS MIT; FreeType unter der FreeType License (FTL); dav1d BSD-2-Clause; glslang BSD-3-Clause u. a. (der Bison-Parser mit Bison-Ausnahme); shaderc, SPIRV-Tools, SPIRV-Cross Apache-2.0; SPIRV-Headers MIT-artig; zlib zlib-Lizenz; dazu die MinGW-w64-Laufzeit: libgcc und libstdc++ GPL-3.0 mit GCC-Laufzeitausnahme, winpthreads MIT). Die bis jetzt gepinnte DLL `libmpv-20261126` ist noch mit `-Dgpl=true` gebaut (GPL-3.0-or-later) | <https://github.com/mpv-player/mpv> und die Quellen in `pakete.txt` | im Installer neben `Bobcine.exe`, unverändert; `Bobcine.exe` lädt sie zur Laufzeit in den eigenen Prozess (eigener Player, `mpv_windows.go`); sie lässt sich austauschen (auch über `BOBCINE_LIBMPV`) | siehe unten; gebaut in [`libmpv.yml`](.github/workflows/libmpv.yml), beim Bau der App mit Prüfsumme geladen, steht nicht im Repository |

Die eingebauten Lizenzen (MIT, ISC, BSD-3-Clause) erlauben eine proprietäre
`Bobcine.exe`. Die WebView2-Laufzeit ist eine Komponente des Betriebssystems:
Bobcine ruft sie zur Laufzeit auf, wie ein Programm Windows aufruft.
`go-webview2` enthält auch eine Kopie von Microsofts `WebView2Loader.dll`;
die wird nur mit dem Bau-Schalter `native_webview2loader` eingebunden, den
Bobcine nicht setzt — `Bobcine.exe` enthält sie nicht (der Lader ist in Go
nachgebaut).

**libmpv und die proprietäre `Bobcine.exe`.** `Bobcine.exe` lädt
`libmpv-2.dll` in den eigenen Prozess und ruft ihre Funktionen auf — das
ist, anders als bei FFmpeg im Docker-Abbild, ein *kombiniertes Werk*. Mit
einer GPL-Bibliothek darf ein proprietäres Programm das nicht. Mit einer
**LGPL**-Bibliothek schon (LGPL-3.0 Abschnitt 4, LGPL-2.1 Abschnitt 6), wenn

1. sie als eigene, austauschbare DLL zur Laufzeit geladen wird (so ist es:
   `LoadLibraryEx` auf `libmpv-2.dll` neben der `.exe`, keine Prüfsumme zur
   Laufzeit, Pfad über `BOBCINE_LIBMPV` änderbar);
2. jede Kopie deutlich sagt, dass libmpv darin steckt und unter der LGPL
   steht, und GPL- und LGPL-Text beiliegen (Über-Fenster der App,
   `lizenztexte/` im Installationsordner, diese Datei);
3. der Quelltext der Bibliothek angeboten wird (siehe unten);
4. die Lizenz der App den Austausch der Bibliothek und das
   Zurückentwickeln zur Fehlersuche an solchen Änderungen nicht verbietet
   (LICENSE Ziffer 5.2).

Darum baut Bobcine libmpv als **LGPL-Fassung**: mpv mit `-Dgpl=false` (dabei
entfällt nur die alte Direct3D-9-Ausgabe `vo_direct3d`; Bobcine nimmt
gpu-next/gpu über Direct3D 11), FFmpeg ohne `--enable-gpl` und ohne
`--enable-nonfree`, mit `--disable-autodetect` — es kommt nur hinein, was in
[`bauen.sh`](desktop/windows/mpv/bau/bauen.sh) steht, also keine
GPL-only-Bibliotheken wie x264, x265, libvidstab oder librubberband. libass
(ISC), HarfBuzz (MIT), FreeType (FTL) und FriBidi (LGPL) sind verträglich.
`bauen.sh` bricht ab, wenn FFmpeg (`CONFIG_GPL`, `CONFIG_NONFREE`) oder mpv
(`HAVE_GPL`) doch als GPL konfiguriert wären, und `bauen.sh` wie `laden.sh`
lesen die Lizenz, die FFmpeg und mpv in der DLL vermerken; der Bau einer
Veröffentlichung bricht bei einer GPL-DLL ab. Weil shaderc, SPIRV-Tools und
SPIRV-Cross unter Apache-2.0 stehen, die sich mit LGPL-2.1 nicht, mit
LGPL-3.0 aber schon verbinden lassen, ist die DLL als Ganzes
LGPL-3.0-or-later (alle LGPL-Teile erlauben „or later").

FreeType verlangt unter der FTL eine Nennung in der Dokumentation:
*Portions of this software are copyright © 2026 The FreeType Project
(www.freetype.org). All rights reserved.*

**Was noch zu tun ist (offener Punkt 1):** Die neue LGPL-DLL ist noch nicht
gebaut und veröffentlicht. Bis dahin zeigt `libmpv.txt` auf
`libmpv-20261126` (GPL-Fassung). Vor der ersten proprietären Veröffentlichung
der Windows-App muss `libmpv.yml` die LGPL-Fassung bauen und veröffentlichen
und `libmpv.txt` auf den neuen Tag zeigen — siehe offenen Punkt 1 unten.

**Quelltext von libmpv.** Wer `libmpv-2.dll` weitergibt, muss den
zugehörigen Quelltext anbieten (LGPL-3.0 Abschnitt 4 d, GPL-3.0 Abschnitt 6).
Bobcine baut die DLL darum selbst (Ablauf [`libmpv.yml`](.github/workflows/libmpv.yml)):
Jedes Paket ist in [`pakete.txt`](desktop/windows/mpv/bau/pakete.txt) mit Tag
*und* Commit festgelegt, der Bau bricht ab, wenn ein Tag woanders hinzeigt,
und die Werkzeuge (MinGW-w64-GCC, Binutils, Meson …) kommen aus einem
festen Stand von Debian (Abbild per Digest, `snapshot.debian.org`).
Derselbe Lauf packt genau die gebauten Quellbäume, das Bau-Skript und ein
Verzeichnis aller Commits und Werkzeug-Fassungen in
`libmpv-quellen.tar.xz` (rund 55 MB) und prüft nach dem Bau, dass die
Quellen unverändert sind. DLL und Archiv hängen zusammen an einer eigenen
Vorab-Veröffentlichung `libmpv-JJJJMMTT`; beide Prüfsummen stehen in
[`libmpv.txt`](desktop/windows/mpv/libmpv.txt).
[`tools/mpv_quellen.sh`](tools/mpv_quellen.sh) holt zu jeder
Bobcine-Veröffentlichung genau dieses Archiv, prüft die Prüfsumme und
`quellen.yml` hängt es als `bobcine-vX-libmpv-quellen.tar.xz` an — mit
`RELEASE_REPO_TOKEN` auch im öffentlichen Release-Repository (die
Vorab-Veröffentlichungen `libmpv-JJJJMMTT` liegen im Code-Repository und
sind nicht mehr öffentlich, wenn es privat wird).

Der Installer legt neben `Bobcine.exe` auch `libmpv-2.dll`, `LICENSE.txt`
(die Lizenz, die er vorher als Lizenzseite zeigt), `THIRD_PARTY.md`,
`DRITTSOFTWARE.md` und den Ordner `lizenztexte` ab — und, sobald der
Umwandlungs-Helfer mitkommt, `bobcine-helfer.exe`, `ffmpeg.exe` und
`ffprobe.exe`.

**FFmpeg im Umwandlungs-Helfer.** Anders als libmpv lädt kein Bobcine-
Programm FFmpeg in den eigenen Prozess: `bobcine-helfer.exe` startet
`ffmpeg.exe` und `ffprobe.exe` als eigene Programme und spricht mit ihnen
nur über Aufrufparameter, Dateien und Ausgabe — wie der Server im
Docker-Abbild. Darum darf es hier ein GPL-Bau sein (mit x264/x265 und den
Hardware-Kodierern), ohne dass die GPL auf Bobcine übergreift. Pflichten
der GPL bleiben: Lizenztexte in jeder Installation (`lizenztexte/`) und
das Angebot des vollständigen Quelltexts genau dieses Baus (offener
Punkt 6).

---

## Offene Punkte (Entscheid der Bobcine-Autoren)

1. **LGPL-libmpv bauen und pinnen (Pflicht vor der nächsten
   Windows-Veröffentlichung).** `libmpv.yml` auf `main` mit
   „veroeffentlichen" laufen lassen (baut die LGPL-Fassung aus
   `bauen.sh`), dann `desktop/windows/mpv/libmpv.txt` auf den neuen Tag
   `libmpv-JJJJMMTT` und dessen Prüfsummen setzen. Die bisherige DLL
   `libmpv-20261126` ist eine GPL-Fassung und darf mit einer proprietären
   `Bobcine.exe` nicht weitergegeben werden.
2. **Apache-Hinweise in den Mobil-Apps.** Erledigt: Android und Apple zeigen
   Lizenztexte und NOTICE-Dateien in der App (Einstellungen › Über ›
   „Lizenzen der Drittsoftware“; Android erzeugt aus den Gradle-Abhängigkeiten,
   `android/drittsoftware.gradle.kts`; Apple mit den Texten im Bündel).
3. **Rechtliche Prüfung der LICENSE (EULA)** vor kommerziellem Einsatz,
   Gerichtsstand eintragen.
4. **Erledigt durch die Umstellung:** Die früheren AGPL-Ausnahmen für das
   Cast-SDK (Android) und für App-Stores (LICENSE-EXCEPTIONS, erteilt am
   12.11.2026) gelten weiter für die AGPL-Fassungen bis v0.1.43; für die
   proprietären Fassungen braucht es sie nicht. Das iOS-Cast-SDK
   (früher offener Punkt 6) ist kein Widerspruch mehr.
5. **Erledigt:** Quelltext der GPL-Pakete im Abbild (`quellen.yml`),
   TMDB-Logo, selbst gebaute libmpv mit Quellenarchiv.
6. **Erledigt: FFmpeg für den Umwandlungs-Helfer gepinnt.** Monatsbau
   von BtbN/FFmpeg-Builds (`autobuild-2026-11-30-12-45`, FFmpeg n8.1.3 (NVENC-Schnittstelle 13.0, Treiber ab 570 — läuft auch auf der GTX-10er-Reihe),
   win64, GPL, statisch, mit x264, x265, NVENC, QSV und AMF, ohne
   „nonfree"). Archiv und SHA-256 in `desktop/windows/helfer/ffmpeg.txt`.
   Den vollständigen Quelltext genau dieses Baus (FFmpeg-Commit, die
   Bau-Skripte von FFmpeg-Builds auf dem Tag und jede eingebaute Bibliothek
   auf ihrem Commit) sammelt `ffmpeg-windows.yml` einmal
   (`tools/ffmpeg_windows_sammeln.sh`) und legt ihn mit einem Spiegel des
   Archivs als Vorab-Veröffentlichung `ffmpeg-windows-<Datum>` ab;
   `quellen.yml` hängt ihn als `bobcine-vX-ffmpeg-windows-quellen.tar.teil00` … an
   jede Veröffentlichung (`tools/ffmpeg_quellen.sh`, mit Prüfsumme).
