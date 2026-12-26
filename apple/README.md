# Bobcine für iPhone, iPad, Mac und Apple TV

Ein Projekt, vier Geräte. Die Logik steckt in `BobcineKit` und ist auf allen
gleich; nur die Oberfläche unterscheidet sich — und das zu Recht: auf dem
Fernseher gibt es keinen Zeiger, sondern einen Fokus, der springt, und man
sitzt drei Meter entfernt.

```
BobcineKit/     Verbindung zum Server, Modelle, Anmeldung, Wiedergabe
Bobcine/        Oberfläche für iPhone, iPad und Mac
BobcineTV/      Oberfläche für Apple TV
project.yml   erzeugt daraus das Xcode-Projekt
```

## Öffnen

```bash
brew install xcodegen
cd apple && xcodegen && open Bobcine.xcodeproj
```

Dann in Xcode unter *Signing & Capabilities* die eigene Team-Kennung
eintragen und auf ein Gerät schieben.

Ohne XcodeGen geht es auch von Hand: in Xcode ein neues Multiplatform-App-
Projekt anlegen, `BobcineKit` über *File → Add Package Dependencies → Add
Local* hinzufügen und die Ordner `Bobcine` beziehungsweise `BobcineTV` in die
jeweiligen Ziele ziehen.

## Ohne Mac (Windows/Linux)

Für iPhone und iPad geht es auch ohne Mac, mit xtool unter WSL oder Linux —
zum Entwickeln und Testen auf dem eigenen Gerät. Einrichten und bauen:
[`OhneMac/LIESMICH.md`](OhneMac/LIESMICH.md).

## Prüfen, ohne zu bauen

`BobcineKit` lässt sich ohne Xcode testen:

```bash
cd apple/BobcineKit && swift test
```

Und vom Projektstamm aus hält ein Skript App und Server gegeneinander —
es findet falsche Pfade und falsche Feldnamen, bevor sie als leerer
Bildschirm auffallen:

```bash
python3 tools/schnittstelle_pruefen.py
```

Ein zweites prüft die Texte: jeder Text aus dem Code steht im Katalog und
ist in allen fünf Sprachen übersetzt, und kein deutscher Satz ist fest
verdrahtet:

```bash
python3 tools/sprache_apple_pruefen.py
```

## Sprachen

Deutsch (Schweiz, Deutschland, Österreich) und Englisch (USA,
Grossbritannien). Die Apps sprechen die Sprache des **Profils** auf dem
Server — wer am Fernseher der Familie sein Profil wählt, liest seine.
Vor der Anmeldung gilt die Vorgabe des Servers, bei einem älteren Server
die des Geräts. Gewählt wird unter Ich › Einstellungen › Sprache; die
Vorgabe des Servers stellt der Besitzer am Mac unter Verwaltung › „Name, Sprache,
Metadaten, Fernzugriff“ ein.

- Der Code ist Schweizer Hochdeutsch; die Kataloge `Sprache/Localizable.xcstrings`
  (Apps) und `BobcineKit/Sources/BobcineKit/Resources/Localizable.xcstrings`
  enthalten die übrigen vier Sprachen. Neue Texte legt Xcode beim Bauen
  selbst an; übersetzen im Katalog-Editor, Begriffe nach `BEGRIFFE.md`.
- `Text("…")` folgt `.environment(\.locale, …)`. Was ausserhalb einer
  Ansicht zu Text wird, schreibt man
  `String(localized: "…", bundle: .bobcine, locale: .bobcine)` (in BobcineKit
  `bundle: .bobcineKit`) — `Bundle.main` allein spräche die Sprache des Geräts.
- Zahlen und Daten mit `.locale(.bobcine)`, nie fest „de_CH".
- Nach einem Wechsel baut sich die App neu auf; beim nächsten Start
  beschriftet auch das System (Menüleiste am Mac, Dialoge) in der Sprache
  des Profils.

## Was auf Apple-Geräten einfacher ist

Abgespielt wird über AVPlayer. Der versteht HLS von Haus aus, und weil der
Server die vollständige Abspielliste vorab ausliefert, funktioniert
Springen sofort — auch mitten in einen Film, der gerade erst umgewandelt
wird. Dazu kommen AirPlay, Bild-in-Bild und die Steuerung auf dem
Sperrbildschirm, ohne dass eine Zeile dafür nötig wäre.

Die Web-Fassung muss sich dafür mehr Mühe geben; sie hat keinen AVPlayer.

## Was überall gleich ist

Dieselben Funktionen wie im Browser, auf jedem Gerät so, wie es dort
üblich ist:

- **Navigation:** auf dem iPhone unten fünf Reiter — Startseite, Filme,
  Serien, Suchen, Ich. Die Startseite hat keine Titelleiste: Das grosse Bild
  läuft bis unter die Statusleiste, darüber stehen nur das Zeichen,
  Chromecast (wenn eingeschaltet), Downloads und Neuigkeiten. Unter „Ich"
  der Reihe nach: Neuigkeiten, Downloads und Wünsche, die Reihen
  Weiterschauen, Merkliste, Favoriten und Zuletzt gesehen, dann Filmreihen
  und Listen, die kleine Verwaltung, Einstellungen und Server. Auf iPad und Mac
  alles in der Seitenleiste links (am Mac dazu die Verwaltung). Auf dem
  Apple TV oben sechs Punkte — Startseite, Filme, Serien, Merkliste, Suche
  und der eigene Name, darunter der Rest.
- **Suchen:** solange nichts im Feld steht, „Zuletzt gesucht" und
  „Empfohlen". Der Verlauf bleibt auf dem Gerät, je Profil und Server, und
  verschwindet beim Abmelden (`Suchverlauf` in BobcineKit).
- **Wünsche:** je Titel eine Zeile, erst die eigenen, dann die der anderen;
  die Regeln zum Zusammenfassen stehen in `Wunschgruppen` (BobcineKit) und
  gelten in allen Apps und im Browser.
- **Mac:** der Player läuft in einem eigenen Fenster (Vollbild mit ⌃⌘F);
  ⌘F springt zur Suche, die Leertaste spielt und hält an, ⌘, öffnet die
  Einstellungen.
- **Downloads** (iPhone, iPad, Mac): auf jeder Titelseite, neben jeder
  Folge und für eine ganze Staffel. Darf das Profil nicht laden, ist der
  Knopf blass und sagt warum; geladen wird im Hintergrund. Antwortet der
  Server beim Start nicht, führt ein Knopf direkt zu den Downloads. Offline gespielt
  merkt sich die App die Stelle und reicht sie nach, sobald der Server
  wieder erreichbar ist.
- **Filme und Serien:** die Genres des Servers als Filter, das Raster lädt
  beim Scrollen seitenweise nach (`Raster` in BobcineKit).
- **Suche:** Personen, Genres, die Deutung der Eingabe, Treffer — und wenn
  nichts passt, gleich wünschen.
- **Titelseite:** Bild, Technik-Zeile, Abspielen/Weiter bei, Von vorn,
  Merken, Zur Liste, gesehen, Bewertung, Im Haushalt, Staffeln und Folgen,
  Besetzung (führt zu „alles mit …"), Filmreihe, Ähnliche Titel — und
  „Untertitel suchen", wenn die Verwaltung OpenSubtitles eingerichtet hat
  (nicht in Kinderprofilen).
- **Player:** Ton und Untertitel, Untertitel-Darstellung, Vorspann
  überspringen, Als Nächstes mit Countdown, Nächste Folge, Folgen-Feld.
  Unter „Qualität" wählt jede Person die Fassung (etwa eine andere Sprache
  oder Auflösung) und die Stufe fürs Umwandeln — wie im Browser. Ohne Wahl
  spielt die erste Fassung in der Reihenfolge des Servers (der Standard). Auf
  iPhone, iPad und Mac gibt es im Untertitel-Feld „Untertitel suchen …";
  die geholte Spur ist sofort eingeschaltet.
- **Vorschaubilder beim Spulen:** auf iPhone, iPad und Mac als eigene
  Leiste über der von AVKit. Auf dem Apple TV über „Spulen mit Vorschau" in
  der Leiste des Players (`BobcineTV/TVSpulen.swift`): links/rechts mit der
  Siri Remote spult (schnell hintereinander immer weiter), Klicken springt,
  Zurück bricht ab. AVKit selbst nimmt dort keine eigenen Bilder an — es zeigt
  nur, was als I-Frame-Liste im HLS-Strom steht, und Bildlisten mit Kacheln
  (EXT-X-IMAGES-ONLY, wie Roku sie kennt) liest AVFoundation nicht.
- **Profil:** Profil wechseln, Ton- und Untertitelsprache, Untertitel-
  Darstellung, Folgen automatisch weiter, Vorspann überspringen,
  Profilbild, Privatsphäre, Verlauf; auf iPhone, iPad und Mac auch hell
  oder dunkel.
- **Mehrere Server:** jede App merkt sich eine Liste (Name, Adresse,
  Fingerabdruck; das Token je Server getrennt im Schlüsselbund). Beim Start
  geht es zum zuletzt benutzten; „Server wechseln" steht im Profil und in
  der Profilauswahl. Wer von einer älteren Fassung kommt, bleibt angemeldet.
- **Anmelden mit Code:** auf dem Apple TV der Hauptweg — sechs Ziffern, die
  man am Handy oder im Browser unter Geräte → Fernseher anmelden eingibt;
  auf iPhone, iPad und Mac als „Mit Code von einem anderen Gerät".
- **Bewegte Vorschau:** auf dem Mac beim Drüberfahren, auf dem Apple TV
  beim Fokus — auf iPhone und iPad nicht.
- **Chromecast** (iPhone und iPad, siehe unten).

## Chromecast (iPhone und iPad)

Über das Google Cast SDK (Swift-Paket `google-cast-ios-sdk`, Produkt
`GoogleCastDynamic`, fest auf 4.8.6), das `project.yml` nur fürs iOS-Ziel
einbindet (`destinationFilters: [iOS]`); der Code steht in
`Bobcine/Screens/Chromecast.swift` hinter `#if canImport(GoogleCast) && os(iOS)`.
Der Mac baut ohne SDK, das Apple TV auch.

- **Aus, bis man es einschaltet:** Ich › Einstellungen › Wiedergabe ›
  Chromecast, für dieses Gerät. Erst dann richtet die App das SDK ein; auch
  dann sucht es erst nach Geräten, wenn jemand im Player auf das Cast-Symbol
  tippt, und sein Analytics-Protokoll ist aus. Siehe DATENSCHUTZ.md.
- **Ablauf wie im Browser und auf Android:** Default Media Receiver
  (CC1AD845). Ein Cast-Schlüssel nur für die laufende Datei
  (`GET /me/cast-key?datei=`), HLS mit dem Profil des Chromecasts (H.264 bis
  1080p, AAC/MP3), der gewählte Ton, der gewählte Text-Untertitel als WebVTT,
  als Angabe nur der Titel. Gestartet wird an der Stelle, an der der Player
  hier steht; das Bild hier hält an. Über dem Bild liegt dann die
  Fernbedienung: Spulen, Pause, „Hier weiterschauen" (Cast beenden, hier an
  derselben Stelle weiter) und „Beenden". Den Stand meldet die App alle
  zehn Sekunden, am Ende „gesehen".
- **Nur, wo der Chromecast den Server erreicht** (`CastAdresse` in
  BobcineKit, gleiche Regeln wie `web/cast.js`): eine IP-Adresse im Heimnetz
  — einen Namen wie `nas.local` löst die App dafür selbst auf — oder https
  mit einem echten Namen. Von unterwegs oder unter einer fremden Adresse ist
  das Cast-Symbol ausgegraut und sagt beim Antippen, warum.
- **Info.plist:** `NSBonjourServices` (`_googlecast._tcp`,
  `_CC1AD845._googlecast._tcp`) und `NSLocalNetworkUsageDescription`
  (übersetzt in `Sprache/InfoPlist.xcstrings`).
- **Lizenz:** Das SDK ist proprietär (Google). Mit der proprietären
  Bobcine-App verträgt es sich; Googles Bedingungen gelten (siehe
  DRITTSOFTWARE.md).

## Verwaltung

Die ganze Verwaltung gehört an den Schreibtisch: es gibt sie nur in der
Mac-App (und im Browser am Computer). Am iPhone gibt es für Besitzer und
Mitverwalter eine kleine (`HandyVerwaltung.swift`): Zustand, Update,
Mediathek prüfen, Protokoll und Wünsche, immer mit Code. iPad und Apple TV
sind zum Schauen da — dort gibt es keine Verwaltungsaktionen, auch nicht für den Besitzer
(kein „Diese Fassung als Standard", kein Vorspann-Markieren, keine fremden
Wünsche). Was der eigenen Person gehört — eigene Wünsche, Geräte, eigene
Wiedergaben, Profil schützen — bleibt überall.

Auf dem Mac: Bibliotheken prüfen und einlesen, Wünsche bearbeiten,
Aufräumen (samt aufgelöster Filmreihen), Konten und Rechte samt
Bildschirmzeit der Kinderprofile, Einladungen, Gruppen, aktive Wiedergaben,
Protokoll, Name, Sprache, Metadaten-Quellen und Fernzugriff, Umwandeln und
Hardware-Beschleunigung, OpenSubtitles, eigene Sammlungen, Metadaten eines
Titels von Hand bearbeiten, Updates (auch per Aktualisierer im Container),
Sicherung und die Verwaltungssperre.

## Mac: App Sandbox

Die Mac-App läuft in der App Sandbox (`Signierung/Bobcine-macOS.entitlements`).
Wer von einer älteren Fassung ohne Sandbox kommt, verliert dabei nichts:

- **Einstellungen und Downloads** zieht macOS beim ersten Start selbst in
  den Container um (`~/Library/Containers/org.bobcine.app/Data/…`). Was
  umzieht, steht in `Signierung/container-migration.plist` (im Mac-Bündel
  unter `Contents/Resources`): die Einstellungsdatei der Bobine-App ohne
  Sandbox, `~/Library/Preferences/org.bobine.app.plist` (Serverliste,
  Sprache, Darstellung …), und der Ordner
  `~/Library/Application Support/Bobine` mit den Downloads samt Katalog.
  Die Einstellungen übernimmt die App beim Start Schlüssel für Schlüssel
  (`MacUebernahme` in BobcineKit). Downloads, die gerade liefen, beginnen
  neu. Der Bilder-Zwischenspeicher zieht nicht mit, er füllt sich wieder.
- **Die Anmeldung** (das Token je Server) liegt im Schlüsselbund, nicht in
  einer Datei, und zieht darum nicht um. Mit derselben Signatur (Team-Kennung)
  wie vorher bleibt sie lesbar. War die alte Fassung anders signiert oder ohne
  Team gebaut, kommt die App nicht mehr an den Eintrag. Dann sagt sie das
  beim ersten Start einmal („Bitte neu anmelden“, `SandboxUebernahme` in
  BobcineKit), statt still vor der Profilauswahl zu stehen. Einstellungen und
  Downloads bleiben auch dann erhalten.

Der Umzug geschieht nur beim ersten Start mit Sandbox, wenn der Container
neu angelegt wird; danach verschiebt macOS nichts mehr.

### Von Bobine zu Bobcine (neue Kennung)

Mit dem Namen Bobcine haben die Apps neue Kennungen: `org.bobcine.app`
(iPhone, iPad, Mac) und `org.bobcine.app.tv` (Apple TV) statt
`org.bobine.app` und `org.bobine.app.tv`. Das URL-Schema heisst `bobcine://`;
`bobine://` und `lumen://` öffnen Einladungslinks weiter.

- **iPhone, iPad, Apple TV:** Für iOS und tvOS ist das eine neue App. Sie
  lässt sich neben der alten installieren, sieht deren Serverliste aber
  nicht — eine App darf die Daten einer anderen nicht lesen. Server einmal
  neu hinzufügen, danach die Bobine-App löschen.
- **Mac:** Die Bobcine-App hat einen eigenen Container. Lief die Bobine-App
  noch ohne Sandbox, kommt alles von selbst (siehe oben). Lief sie schon in
  der Sandbox, liegt alles in `~/Library/Containers/org.bobine.app`. Dorthin
  darf die neue App nicht von selbst schauen. Ist die Bobine-App noch
  installiert und kennt Bobcine noch keinen Server, fragt Bobcine darum
  einmal „Daten von Bobine übernehmen?“ und öffnet den Öffnen-Dialog schon
  im richtigen Ordner (`…/org.bobine.app/Data`); jederzeit geht es auch über
  das Menü *Bobcine › Von Bobine übernehmen …*. Kopiert werden Serverliste,
  Einstellungen und Downloads (nichts wird verschoben oder gelöscht). Eine
  Bobcine-App, die schon einen Server kennt, wird nicht überschrieben.
- **Anmeldung:** Das Token liegt im Schlüsselbund der alten App
  (Dienst `org.bobine.app`). Eine App mit anderer Kennung darf es nicht
  lesen — ohne eine geteilte Schlüsselbund-Gruppe, die nur mit
  Bereitstellungsprofil ginge und Bauten ohne Team am Mac beim Start
  scheitern liesse. Man meldet sich darum einmal neu an.
- **Bewusst gleich geblieben:** die Schlüssel in den Einstellungen
  (`bobine.serverliste`, `bobine.sprache` …), der Dienstname im
  Schlüsselbund (`org.bobine.app`) und der Downloads-Ordner
  (`Application Support/Bobine`). So passt alles, was übernommen wird,
  ohne Umschreiben; ein neuer Name brächte nur einen weiteren Umzug.

## Was noch fehlt

- In der Verwaltung des Macs: Bibliotheken anlegen samt Ordnerwähler, offene
  Einladungen zurückziehen, Einladungen für Kinderprofile, Konten entfernen,
  ISO/DVD und alte Formate in MKV umwandeln — dafür der Browser
- Vorschaubilder direkt in der Spulleiste von AVKit auf dem Apple TV: ginge
  nur über eine I-Frame-Liste (etwa M-JPEG in fMP4), die der Server eigens
  schreiben müsste — bis dahin die eigene Leiste „Spulen mit Vorschau"
- Eine Apple-Watch-Fernbedienung wäre nett, ist aber kein Muss

---

Lizenz: proprietär, © 2026 Die Bobcine-Autoren, alle Rechte vorbehalten — siehe
[LICENSE](../LICENSE) im Wurzelverzeichnis. Drittsoftware:
[DRITTSOFTWARE.md](../DRITTSOFTWARE.md).
