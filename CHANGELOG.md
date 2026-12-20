# Änderungen

Was sich von Fassung zu Fassung geändert hat, neueste zuerst. Die Programme
liegen bei den [Veröffentlichungen](https://github.com/ada462790-beep/Bobcine/releases).

Diese Datei entsteht mit `tools/changelog_bauen.py` aus den Notizen in
`docs/versionen/` bzw. aus den Commits zwischen zwei Fassungen.

## [0.1.64](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.64) – 2026-12-17

### Wieder schnell, auch nach Hintergrundarbeit

- **Startseite, Wünsche und Verwaltung brauchten wieder 10 bis 20 Sekunden:** Liest die NAS im Hintergrund Gigabytes (VOB in MKV umpacken, Neu kodieren, der nächtliche Durchlauf), schiebt sie die Datenbank aus dem Arbeitsspeicher. Bobcine lud sie bisher nur nach 30 Minuten ganz ohne Anfrage am Stück zurück — dazwischen las jede Seite ihre Teile einzeln von der Platte. Jetzt schaut Bobcine bei Anfragen höchstens einmal pro Minute nach, wie viel der Datenbank noch im Speicher liegt, ohne die Platte zu lesen. Fehlt ein guter Teil, lädt Bobcine sie am Stück zurück (ein, zwei Sekunden) und die Anfrage wartet so lange. Läuft Hintergrundarbeit, holt Bobcine die Datenbank gleich nach, weil die Platten dann ohnehin laufen. Im Leerlauf dürfen sie weiter schlafen.
- **VOB-Dateien, deren automatisches Umpacken scheitert, bleiben draussen, auch nach einem Neustart:** Bisher merkte sich Bobcine das nur bis zum nächsten Start. Nach jedem Update las die NAS darum dieselben Dutzend VOBs nachts wieder stundenlang ganz durch. Wird die Datei ersetzt, kommt sie wieder dran. Von Hand (Aufräumen › Ältere Dateiformate) geht es weiterhin.

## [0.1.63](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.63) – 2026-12-15

### Umwandlungs-Helfer: Korrekturen und klarere Anzeige

- **Fertig umgewandelte Filme kamen nicht an:** Der Helfer verwarf das Ergebnis bei langen Filmen in seiner eigenen Prüfung («die Datei endet bei …» bzw. «Laufzeit … statt …»). Ursache war die Prüfung, nicht der Film: Nach dem Springen ans Dateiende lieferte FFmpeg manchmal keine Pakete, und die Laufzeit im Kopf alter AVI stimmt oft nicht. Jetzt liest die Prüfung im Zweifel die ganze Datei und vergleicht mit dem echten Ende der Quelle.
- **Grafikkarten der GTX-10er-Reihe (z. B. 1080 Ti) werden erkannt:** Die Windows-App bringt FFmpeg 8.1 mit (NVENC für Treiber ab 570) statt 9.1 (verlangte Treiber 610, den es für diese Karten nicht gibt).
- **Grund statt Rätsel:** Kann eine Grafikkarte nicht kodieren, steht in der App und in der Verwaltung, warum (etwa «Grafiktreiber zu alt»). Gescheiterte Versuche zeigen ihren Grund in der Warteschlange; im Protokoll steht er nicht mehr abgeschnitten.
- **Verwaltung › Neu kodieren:** Oben steht «Jetzt»: welcher Film gerade auf welchem PC gerechnet wird (mit Fortschritt), oder warum nichts passiert. Jede Datei hat einen eigenen Knopf «Neu kodieren». Einstellungen gelten sofort. Die Automatik reiht beim Einschalten gleich ein und sagt, wie viele. Darf Bobcine nicht in die Medienordner schreiben, steht das oben.
- **Windows-App:** Der Helfer zeigt den Film, an dem er rechnet, was zuletzt fertig wurde und warum er gerade nichts tut. Neu im Systemmenü (Alt+Leertaste): «Umwandlungs-Helfer …».
- **Umpacken in MKV:** Bei langen VOB-Filmen fiel die Prüfung schon bei gut einer Sekunde Unterschied durch; jetzt gilt 0,05 % der Laufzeit (mindestens 1 s).

## [0.1.62](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.62) – 2026-12-15

- Rundgang Player: Interstellar und Dark notfalls über die Suche (am iPad nach dem iPhone-Lauf)
- Player: Verläufe nur so hoch, wie Platz ist — im Querformat rutschte die untere Leiste hinaus
- Rundgang: Player als eigener Test in frischem Start, längere Wartezeiten im Test
- iPhone/iPad: eigene Player-Steuerung statt AVPlayerViewController
- Rundgang: „Der Pate“ durch Hinunterscrollen finden; Zurück vor der Wiedergabe nur am iPhone
- Rundgang: „Der Pate“ über die Buchstabenleiste, Wiedergabe erst nach dem Zurück an den Anfang der Startseite
- Testbibliothek: Hintergründe ohne Titel in der Mitte, freigestellte Schriftzüge (logo.png) für vier Filme; Rundgang: vor „Der Pate“ an den Anfang des Rasters
- Ich: Zähler der Neuigkeiten nur einmal; Filmreihen: Suchfeld fest oben; Rundgang: Besetzung vor dem Tippen in die Mitte
- Bewertungen-Abschnitt: Kopf vor Fuss; Kinderprofile: Band, wenn die Bildschirmzeit aufgebraucht ist
- Titelseite: Freigabe und ausgeschriebene Sprachen bei den Abzeichen, Links, „Noch nicht bewertet“; Bewertungen unter Privatsphäre wie im Browser; Test korrigiert
- iPhone/iPad auf Stand der Web-App: Weiterschauen als Poster, Titelseite mit Schriftzug und runden Aktionen, Einstellungen in Bereichen, Bewertungen abgleichen

## [0.1.61](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.61) – 2026-12-15

### Neu kodieren mit dem Umwandlungs-Helfer

**Neu kodieren:** Filme mit alten Bildformaten (DivX/XviD, MPEG-2, WMV …) lassen sich nach HEVC oder H.264 in MKV umwandeln – auf einem zweiten Rechner (Umwandlungs-Helfer in der Windows-App oder als Docker-Container) oder nachts auf dem Server selbst. Zu finden unter Verwaltung › Neu kodieren.

- Der Helfer erkennt die Grafikkarte selbst (NVIDIA, Intel, AMD, sonst rechnet der Prozessor).
- Das Original kommt 14 Tage in einen Papierkorb (`.bobcine-papierkorb` im selben Ordner) oder bleibt als zweite Fassung erhalten.
- Gesehen-Status, Bewertungen und Listen bleiben erhalten.
- Während in der Windows-App etwas läuft, pausiert der Helfer dort.
- Helfer als Docker-Container: Vorlage `docker-compose.helfer.yml` hängt an dieser Veröffentlichung.
- **Hinweis:** Wer eine NVIDIA-Karte hat, nimmt besser den Helfer in der Windows-App. Im Docker-Abbild (Alpine) geht NVENC wahrscheinlich nicht.
- Teil von Bobcine Plus. Solange es keine Bezahlstufen gibt, ist die Funktion für alle frei.

**Wichtig – Datenbank:** Mit dieser Fassung steigt die Datenbank auf Schema-Stand 24. Eine ältere Bobcine-Fassung startet danach nicht mehr mit dieser Datenbank. Zurück geht es nur mit einer Sicherung von vor dem Update (Bobcine legt beim Umbau selbst eine an; Verwaltung › Sicherung).

Der Quelltext des FFmpeg, das der Helfer unter Windows mitbringt (GPL), hängt als `bobcine-v0.1.61-ffmpeg-windows-quellen.tar.teil00`, `.teil01` … (zusammenfügen mit `cat`) an der Veröffentlichung.

## [0.1.60](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.60) – 2026-12-14

- Doku: Bewertungen 1 bis 10, Abgleich mit TMDb und Trakt, IMDb-Import
- Android und Apple: Bewertung 1 bis 10
- Web: Bewertung 1 bis 10, Ich › Bewertungen (IMDb, TMDb, Trakt), Trakt-App in der Verwaltung
- Bewertungen 1 bis 10, Abgleich mit TMDb und Trakt, IMDb-Import (Server, Issue #10)
- Personenseite: weitere Filme und Serien laut TMDb, fehlende wünschen (Issue #9)
- Synology-Paket (SPK) für DSM 7.2 — Bobcine ohne Docker im Paket-Zentrum (#1)
- Abbilder: :latest direkt vor dem Schieben neu prüfen — ein Neustart fehlgeschlagener Jobs einer alten Fassung schob sonst :latest zurück
- wsl-einrichten.sh: zip mitinstallieren, swiftly-Hinweis bricht nicht mehr ab
- Test Besitzer-Ansicht: Zufallskennungen nicht auf Lecks prüfen
- iPhone-App ohne Mac bauen: xtool unter Windows (WSL) und Linux

## [0.1.59](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.59) – 2026-12-11

- Android: AGP 9.5.3, Gradle 9.6.1, Kotlin 2.5.0, Compose BOM 2026.12, Cast 23, WorkManager 2.12 (Dependabot #8); eingebautes Kotlin, compileSdk 37.2
- Rauchtest: Untertitel-Datei über docker exec -i schreiben; Drittsoftware-Liste auf Alpine 3.25 (FFmpeg 9.1, x265 4.2, 7-Zip 26.06, oneVPL)
- Alpine 3.25 (FFmpeg 9.1): Abbild-Prüfung in der CI mit seinem eigenen FFmpeg und Rauchtest; GPL-Quellen folgen der Alpine-Fassung des Abbilds

## [0.1.58](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.58) – 2026-12-11

- Go 1.27.5 (sechs Sicherheits-Fixes in net/http, encoding/json, mime/multipart); Swift-Fix
- Apps mit Weiterschauen ausblenden und Vorschlag oben; doppelte Serien vorschlagen
- Bauteil-Liste: go-sqlite3 1.14.53 (SQLite 3.54.1), x/sys 0.51.0
- Abgleich: Titel mit Untertitel bei passendem Jahr sicher, keine Artikel zusammenschreiben
- Bump the actions group across 1 directory with 11 updates
- Bump the go group across 2 directories with 2 updates
- Seitenleiste: Bobcine-Zeichen neben dem Namen, Klick zur Startseite

## [0.1.57](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.57) – 2026-12-10

- Nicht erkannt: mehr Titel automatisch; Serien mit Film-Angaben; Seite lädt nach Updates neu
- Lizenzkopf in fünf neuen Testdateien
- Sicherheitsprüfung, zweite Runde: Funde behoben
- Besetzung: Hauptrollen und Fotos von TMDb, auch wenn NFO-Werte vorgehen

## [0.1.56](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.56) – 2026-12-10

- Server: Funde der Prüfung behoben (Datenverlust, Platten, Rechte, Rennen)
- Verwaltung: Funde der Prüfung behoben, Treffer und Verschobenes besser erkannt
- Ohne Treffer: „So behalten“ für Titel, die TMDb nicht kennt
- Startseite: oben ein Vorschlag statt der laufenden Folge

## [0.1.55](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.55) – 2026-12-09

- Fehlende Dateien: gleicher Film als zweiter Eintrag, Film→Folge, leere alte Ordner

## [0.1.54](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.54) – 2026-12-09

- Fehlende Dateien: umbenannt und verschoben in einem; Ordner ganz weg

## [0.1.53](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.53) – 2026-12-09

- Fehlende Dateien: verschobene Dateien erkennen (Ordner umbenannt)

## [0.1.52](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.52) – 2026-12-09

- Weiterschauen: Filme und Serien ausblenden
- Fehlende Dateien: umgewandelte Dateien erkennen (AVI fehlt, MKV daneben)

## [0.1.51](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.51) – 2026-12-08

- Weiterschauen als Poster; umbenannte Dateien sofort austragen
- Weiterschauen: Folgen zeigen das Bild der Serie, darunter die Folge

## [0.1.50](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.50) – 2026-12-08

- Windows-App: zwei Tests mit gofmt aus Go 1.27 neu formatiert (Ausrichtung der Tabellen)
- Sicherheitsprüfung: Go 1.27, Bremse im Protokoll, HSTS unterwegs, Geheimnisse aus der Hilfe, Prüfung in CI

## [0.1.49](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.49) – 2026-12-06

- Übernahme aus Emby: kleinere Seiten (100) und grössere Grenzen – Emby schickt je Datei alle Spuren mit, grosse Mediatheken scheiterten mit „unerwartet grosse Antwort“

## [0.1.48](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.48) – 2026-12-06

- Antwort-Vorlagen gleich mit 0600 anlegen (kein kurzes Fenster mit 0644)
- Player: „Als Nächstes“ im Abspann wie bei Netflix – kleiner Knopf, der sich füllt, ohne die ganze Leiste

## [0.1.47](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.47) – 2026-12-03

- Merge arbeit/fuerdich; Server-Katalog: Meldung zu „endung“
- Startseite: „Für dich" bleibt unter „Weiterschauen", vor den Filmreihen
- Startseite: „Für dich" und „Weil du … geschaut hast"
- Aufräumen: „Alle AVI/VOB/… umwandeln“ – Knöpfe je Format für das Umwandeln in MKV

## [0.1.46](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.46) – 2026-12-03

- Morgens schnell: Startseite, Reihen und Listen im Voraus rechnen
- Bilder nach Läufen auf Vorrat verkleinern
- Vorspann-Erkennung: nach drei Fehlschlägen aufgeben, in der Verwaltung zeigen
- Protokoll: überholte Update-Fehler als behoben, Wartung nur nach Läufen
- Nächtlicher Durchlauf ohne Änderung: nichts aktualisiert, kein Stand weiter
- Simulator: continue-on-error für die Rundgänge bleibt (Intel-Mac zu unzuverlässig)
- Simulator: Rundgänge auf iPhone und iPad ohne continue-on-error, Fehlschlag macht den Lauf rot
- Browser-Test Gemeinsam schauen: längere Testfolgen und Nachgleich-Zeit statt Augenblicksbild – keine Wackler mehr
- Mac: Rechteprüfung fürs Entfernen ausdrücklich auf dem Hauptfaden
- Simulator-Rundgang: ohne Übergangsanimationen im Test, Stichproben im Hintergrund
- Android: Lizenzen der Drittsoftware in der App, Teil n von m, maschinell übersetzt
- Web: Teil n von m, Hinweis „maschinell übersetzt“, Einstellungen auf dem Tablet
- Server: reiheTeil und beschreibungMaschinell an der Titelseite
- Doku: Bobcine Plus und Pro in README und DATENSCHUTZ
- Apple: 402 als neutraler Hinweis, Mac-Verwaltung Bobcine Plus (Link per BOBCINE_APP_STORE abschaltbar)
- Android: 402 plus_noetig/pro_noetig als neutraler Hinweis ohne Kauf-Link
- Web und Windows: Abschnitt Bobcine Plus, Abzeichen und Blatt bei 402
- Werkzeug bobcine-lizenz: Schlüsselpaare erzeugen, Lizenzen ausstellen
- Paywall im Server: Lizenzschlüssel, Stufen, 402 (BOBCINE_PAYWALL, Vorgabe aus)
- Webseite bobcine.com: statische Seite auf Deutsch und Englisch
- Mac-Verwaltung: Bibliotheken mit Ordnerwähler des Servers, Einladungen für Kinderprofile und Zurückziehen, Profile entfernen, In MKV umwandeln
- Apple: Seite „Lizenzen der Drittsoftware“ unter Einstellungen › Über
- Titelseite: „Teil n von m“ in der Reihe und Hinweis „maschinell übersetzt“
- Mac: grober Wiedergabe-Zähler als „mindestens n“ wie im Browser
- iPhone: Filmreihe ohne leeres Element in der Navigationsleiste; Simulator-Stichproben finden die App

## [0.1.45](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.45) – 2026-12-03

- Apple: fehlende Staffeln und Folgen, Staffeln wünschen
- Android: fehlende Staffeln und Folgen, Staffeln wünschen
- Fehlende Staffeln und Folgen: Server und Web

## [0.1.44](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.44) – 2026-12-02

- Windows-App: LGPL-libmpv libmpv-20261202 statt der GPL-Fassung
- Lizenz: CLA als Archiv behalten, Hinweis „einsehbar, aber nicht frei nutzbar“ in README und LICENSE
- Doku: Lizenz, Release-Repository und Datenschutz nach der Umstellung
- Drittsoftware: Lizenz-Audit, libmpv als LGPL-Fassung, Quellen öffentlich
- Über-Seiten: Lizenz und Drittsoftware statt Quelltext-Link
- Updates: aus dem öffentlichen Release-Repository, einstellbar
- Lizenz: Bobcine wird ab v0.1.44 proprietär (EULA statt AGPL)
- Kopfzeilen: eigener Code proprietär statt AGPL

## [0.1.43](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.43) – 2026-12-01

- Doku und Wortmarke: Aus Bobine wird Bobcine, Webseite bobcine.com
- Apple: Bobine-Server erkennen, Mac übernimmt die Daten der Bobine-App
- Android: Bobine-Server und bobine://-Einladungen weiter erkennen
- Windows-App: übernimmt Bobine- und Lumen-Installationen
- Server, Docker und Veröffentlichung: Bobine-Installationen laufen unter Bobcine weiter
- Bobine heisst jetzt Bobcine: Namen, Pfade und Module (mechanisch)
- Filmreihen: Filme, die laut TMDb zur Sammlung gehören, stehen in der Reihe, auch ohne eigene Zuordnung

## [0.1.42](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.42) – 2026-12-01

- iPhone/iPad: Cast-Benachrichtigung unter ihrem Swift-Namen
- iPhone/iPad: Cast-Benachrichtigung ist schon ein Notification.Name
- Android: compileSdk/targetSdk 36, AGP 8.9.3, versionCode aus dem Versions-Tag
- Android 16: Ränder samt Kamera-Aussparung, Zurück auf dem Fernseher nur über BackHandler
- iPhone/iPad: Spul-Regler der Chromecast-Fernbedienung mit ausdrücklichem onEditingChanged
- Apple TV: Spulen mit Vorschaubild — eigene Leiste für die Siri Remote aus den Trickplay-Blättern
- iPhone/iPad: Chromecast über das Google Cast SDK — erst nach dem Einschalten, wie im Browser und auf Android
- Gemeinsam schauen auf Apple: Folgenwechsel, Filme in Teilen über alle Teile
- Gemeinsam schauen auf Android: Folgenwechsel auf Telefon und Fernseher
- Gemeinsam schauen im Browser: nächste Folge nimmt die Sitzung mit
- Gemeinsam schauen: Sitzung überdauert den Wechsel zur nächsten Folge (Server)
- Mac: Übernahme in die App Sandbox — Einstellungen und Downloads ziehen um, Hinweis bei verlorener Anmeldung

## [0.1.41](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.41) – 2026-12-01

- Windows-Update: war ein zweiter Ladevorgang schneller, dessen geprüften Installer nehmen statt zu scheitern
- Windows-Update: eigene Teildatei je Ladevorgang, damit zwei gleichzeitige Downloads sich nicht sperren
- Windows-Test: Hintergrund-Download der ersten App abwarten, bevor die zweite lädt
- Web: Abdunkler im hellen Kopfbild auf dem Tablet ohne harte Kante
- Bewertung: fehlendes „stars" ist ein Fehler, Fehlertext richtig geschrieben
- Verwaltung: Warteschlange der vorbereiteten Downloads, grober Zähler als „mindestens"
- „Standard" bei Fassungen nur, wenn die Verwaltung eine festgelegt hat
- Gemeinsam schauen auf Android und Apple: dieselben Logikfehler behoben
- Gemeinsam schauen im Browser: verlässlicher Abgleich von Stelle, Pause und Spulen
- Chromecast: eigener Schlüssel nur für eine Datei (Web und Android); DATENSCHUTZ: Gemeinsam schauen, vorbereitete Downloads, Medien- und Cast-Schlüssel, genaue Liste der Wiedergaben, ffprobe ohne O_NOATIME
- Web: Design-Prüfung umgesetzt – Kopfbild, Folgenliste, Player am Handy, Raster, Kleinigkeiten
- Web: Fenster als Blatt am Handy, sauberer Fuss, im Player immer dunkel; Download mit Primärknopf
- CI Windows: Signatur-Secrets nur auf main und Versions-Tags
- Anspielen mit eigenem Kurzzeit-Ticket statt Verwaltungs-Token in der Adresse; Personenseite: Geburtsdatum escapen
- Vorbereitete Downloads: Laufzeit schätzen oder keine Stufe, FFmpeg mit -fs, Prüfen und Eintragen in einem Sperrabschnitt, dringend ein Platz je Profil, keine Stufe grösser als das Original, Kontingent erst beim Fertig …
- Gemeinsam schauen: kein Zugriff wie falscher Code, Bremse in einem Sperrabschnitt, beendete Codes ohne Fehlversuch, Tickets gebremst, zwei Verbindungen je Mitglied; Android: negative Rahmenlänge abfangen
- gofmt
- Bremse: Proxy wie Vermittler, Obergrenze sperrt keine bekannten Profile, TV-Codes verdrängen statt ablehnen, 10 Fehlversuche je Profil und Tag von unterwegs, grobe Live-Zähler
- Apple: Gerätefähigkeiten bei /items/{id} mitschicken, damit der Server die direkt abspielbare Fassung vorn stellt
- CI-Fehler nach dem Zusammenführen: gofmt, Swift-Test, Browser-Ablauf mit gegliederten Handy-Einstellungen
- Android Handy und TV: Gemeinsam schauen
- Web: Zurück-Knopf auf dem Kopfbild lesbar, README zur Fassungswahl im Player
- Android: Downloads in wählbarer Qualität auf dem Handy
- Apple: Gemeinsam schauen auf iPhone, iPad, Mac und Apple TV, Schalter in der Mac-Verwaltung
- Web: Nachspringen nicht gleich nach eigener Aktion, Ruhefenster nur nach echtem Abgleich
- Apple: vorbereitete Downloads in wählbarer Qualität (iPhone, iPad, Mac)
- Android: Store-Bereitschaft — Release-Signatur, App Bundles, Fire TV
- Web: Qualität und Dringlichkeit beim Herunterladen wählen
- Server: Downloads in wählbarer Qualität vorbereiten
- CI: go test -race und Oberflächentest im Browser
- Apple: Store-Bereitschaft — Datenschutz-Angaben, Mac-Sandbox, iPad-Ausrichtungen
- apple/README: Verwaltung nur am Mac, Downloads vorhanden, Stand der Funktionen
- Mac-Verwaltung auf Stand der Web-Verwaltung
- Doku: Fassungen, noatime, Datenschutz; Beispieladresse 192.168.1.x
- Server: Rechte, Fassungswahl, Bewertung, grober Zähler, Bremse unterwegs
- Mediendateien ohne Zugriffszeit-Spur öffnen (O_NOATIME)
- Aktualisierer: Startzeit unter dem Schloss lesen (Data Race)
- Web: Verwaltung nur am Computer, NFO-Genres escapen, Seitenleiste ohne Hover-Reste, ruhigeres Design
- Apple: Untertitel von OpenSubtitles holen, TMDB-Hinweis in den Einstellungen
- Android: Wunsch-Vorschläge, Untertitel holen, TMDb-Hinweis; Fassung wählt der Server
- Web und Windows-App: Gemeinsam schauen im Player, Beitreten auf der Suchseite, Schalter in der Verwaltung
- Docker-Abbilder mit cosign signieren (keyless)
- Windows: Authenticode vorbereiten, Updates optional automatisch
- Gemeinsam schauen: Sitzungen mit Code, WebSocket-Abgleich, Schalter der Verwaltung
- Chromecast im Browser (Web Sender), standardmässig aus
- Android: Verwaltungsaktionen raus aus Handy und TV
- Apple TV: tote Verwaltungsaktionen aus dem Player entfernt

## [0.1.40](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.40) – 2026-11-30

- Datenbank im Arbeitsspeicher halten, ohne schlafende Platten zu wecken

## [0.1.39](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.39) – 2026-11-30

- Filmreihen: Doppel zusammenfassen, einheitliche Namen, „1 von 3 Filmen"
- Lumen heisst jetzt Bobine: Server, Web-App, Windows-App, CI und Doku
- Apple-Apps: neues Bobine-Symbol (iOS, macOS, tvOS-Ebenen, Top Shelf); Hello-Feld doppelt behoben
- Android: Bobine-Logo (runde Filmspule) eingebaut
- Android: Lumen heisst jetzt Bobine
- Apple-Apps: Lumen heisst jetzt Bobine

## [0.1.38](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.38) – 2026-11-29

- Beschreibungen in der eingestellten Sprache: Sprachkette, NFO-Spracherkennung, Nachhol-Lauf
- Filmreihen: fehlende Filme auch bei NFO- und Emby-Reihen ohne Kennung

## [0.1.37](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.37) – 2026-11-29

- Filmreihen: TMDb-Reihen mit einem Film zeigen, wenn die Sammlung mehr hat
- Filmreihen vollständig: fehlende Filme aus der TMDb-Sammlung zeigen und wünschen
- Android: Filmreihen vollständig anzeigen, fehlende Filme wünschen
- LumenKit-Test: Hinweis auf Englisch nur am Datum prüfen
- Apple: Filmreihen vollständig zeigen, fehlende Filme wünschen
- Scan: RealMedia, OGV, F4V, WTV/DVR-MS, M2V, MOD/TOD und MXF als Filme aufnehmen; ausser RealMedia auch in MKV umwandelbar

## [0.1.36](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.36) – 2026-11-29

- Einzelne .vob-Dateien als Film erkennen, spät beginnende Spuren finden, VOB automatisch in MKV umpacken

## [0.1.35](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.35) – 2026-11-27

- Aufräumen: ältere Dateiformate (AVI, WMV, MPG, VOB, MOV, TS …) verlustfrei in MKV umwandeln
- Wünsche: Knopf «IMDb ↗» (sonst TMDb) bei jedem Wunsch, um vor dem Annehmen nachzuschauen

## [0.1.34](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.34) – 2026-11-26

- Test: feste statt zufälliger Bytes für die kaputte Datei, damit FFmpeg nicht zufällig etwas Lesbares findet
- libmpv: auf die Vorab-Veröffentlichung libmpv-20261126 festlegen
- Test: auf Wunsch-Poster im Hintergrund warten, bevor der Testordner gelöscht wird
- Doku: Installer rund 20 MB, Zeilen umbrochen
- Rundgang Apple TV: Tastatur nach dem Wunsch mit „Fertig“ schliessen
- libmpv: selbst gebaute DLL aus Lauf 45673501629 pinnen
- libmpv: Prüfung der Importe genauer (AVRT.dll ist Windows); mpv-Funktionen ins LIESMICH
- libmpv: SPIRV-Cross-Teilbibliotheken in der pkg-config-Datei; Doku: selbst gebaute libmpv, offener Punkt 5 erledigt
- libmpv: dlltool in der Cross-Datei (libplacebo)
- libmpv: shaderc mit Install-Regeln konfigurieren; Shader-Teile zuerst bauen
- Eigener Player: Protokoll ohne leere Bildausgabe beim Schliessen, Postergrösse in Bytes
- Eigener Player: Mediensteuerung von Windows, Hardware-Beschleunigung und HDR
- libmpv: Laden aus eigener Veröffentlichung/Lauf, Quellen aus demselben Lauf; Host-GCC für FFmpeg
- Abgleich: falsche eigene Treffer beim Neuladen nach dem Dateinamen nachprüfen
- libmpv selbst bauen: feste Quellen (pakete.txt), Bau im gepinnten Debian-Container (libmpv.yml)
- Apple: Ton und Untertitel je Serie merken, Wunschvorschläge und „Schon da“ auf dem Apple TV
- libmpv-Quellen: Tag ohne Git-Namen nicht als Commit weiterreichen, fehlende Pakete nicht als Abbruch

## [0.1.32](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.32) – 2026-11-24

- Eigener Player: Untertitel über der Leiste, Geräte nur WASAPI, Medientaste im Selbsttest
- Eigener Player: WebView2 zieht in eine durchsichtige Ebene über dem Video
- Selbsttest: Abspielen-Knopf in #app (dort hört die Web-App)
- Selbsttest: Player-Teil lädt die Web-App neu; Scream 3.6
- Windows-App: libmpv gepinnt, Quellen der libmpv, Doku
- Windows-App: eigener Player mit libmpv (Lumen.exe spielt den Ton)
- Tonausgabe: Erlaubnis nur, solange ein Gerät gewählt ist
- Windows-App: Tonausgabe wählen (Lautsprecher, Kopfhörer, MIXLINE)

## [0.1.31](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.31) – 2026-11-22

- Windows-App: Titelleiste folgt Hell/Dunkel von Windows; kein Doppellauf bei Tags
- Windows-App: Selbsttest als Ablauf, mit der echten Web-App
- Windows-App: User-Agent direkt setzen, Selbsttest klickt das Player-Vollbild
- Windows-App: WebView2-Ereignisse direkt über die Methodentabellen
- Windows-App: Zeilenenden beim Auschecken unter Windows nicht umwandeln
- Windows-App: Lumen als eigenes Programm mit Installer

## [0.1.30](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.30) – 2026-11-17

- Mac/iPad: Plakate heben sich unter dem Zeiger wie im Browser
- Web: Plakate von Filmen und Serien heben sich beim Darüberfahren wie die Filmreihen

## [0.1.29](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.29) – 2026-11-17

- Lizenz-Kopfzeile in fünf Testdateien ergänzt
- Rundgang Apple TV: über „Staffel gesehen“ hinunter bis auf die nächste Folge
- Rundgang: am TV über „Staffel als gesehen“ hinunter bis auf die nächste Folge
- Apple: Serie öffnet mit der Staffel der nächsten Folge (iPhone, iPad, Mac, Apple TV)
- Serie öffnet mit der Staffel der nächsten Folge (Android Handy und TV)
- Rundgang: Staffel 2 am Handy an ihrer Folge erkennen (der gewählte Chip meldet sich nicht als selected)
- Folge im Bild: Effekt nicht mit dem eigenen Merker neu starten, TV fasst den Fokus nach; Folgenzeile mit Fortschritt in fester Grösse; Rundgang liest „checked“
- Android: Hoch aus der Zeitleiste zu Lumens Leiste, Zurück schliesst erst die Steuerung; Folge öffnet die Serie mit ihrer Staffel; Wunsch „schon da“ mit Ansehen; Ton und Untertitel je Serie
- Android: Dezimalpunkt für de-CH wie im Browser und in den Apple-Apps (7.9), de-DE bleibt beim Komma
- Apple TV: Punkt am Reiter „Ich" statt badge (gibt es auf tvOS nicht)
- Abläufe: weitere Mac-Rechner wählbar (macos-26, macos-15), wenn die üblichen keine Maschine bekommen
- TV: Vorschauvideo als View beschnitten, Hoch aus der Zeitleiste zur Leiste, Tastenmodus für den Startfokus; Rundgang: Foto mit Tastatur
- Startseite: kein Titel als Platzhalter im grossen Bild (stand doppelt da)
- Rundgang: UIKit für das Aufrichten der iPad-Fotos
- TV: Startfokus mit Nachfassen, Platz für vergrösserte Karten; Media3-Zahnrad ausgeblendet; Rundgang scrollt am TV weiter
- Apple-Apps: Knöpfe am Fernseher, beide Sprachen, „Ich", Folgenzeilen, Titel am Mac, Rundgang robuster
- Android: Fehler aus dem Emulator-Rundgang behoben
- Simulator: Systemdialoge des Emulators wegklicken [nur android]
- Simulator: FFmpeg auf dem Mac-Rechner für die Wiedergabe [nur android]
- Simulator: Zurück-Knopf am iPad, keine value-Abfrage am Mac [nur apple]
- Simulator: iPad ohne isHittable, Mac-Seitenleiste über value, Anhänge lesbar benennen, Absturzberichte [nur apple]
- Simulator: Teilläufe per Commit-Nachricht, Startseite am Fernseher von oben [nur android]
- Simulator: Passwort mit Knopf bestätigen, Player verlassen, hochkant bleiben
- Simulator: App wieder nach vorn holen, Hänger nach Verbinden am Fernseher umgehen
- Simulator: schnellere UI-Tests, Android-Schritte mit Scrollen; iOS-App mit UILaunchScreen
- Apple-Apps: Wünschen mit Vorschlägen von TMDb (iPhone, iPad, Mac)
- Simulator: Tastatur schliessen, nur in der eigenen App suchen, Intel-Mac beim Hochschieben
- Android: .kotlin-Protokolle nicht mehr im Repo
- Android-Apps: Filmreihen suchen und sortieren, Specials als gesehen markieren
- Apple-Apps: Heimnetz am Mac, Folgen bis hier, Startseite wie im Browser
- Android-Apps: Lücken zur Web-App geschlossen (Wertungen, Staffeln, Bilder, Filmreihen, Spuren, Wünsche)
- Apple-Apps: Abgleich mit der Web-App
- Simulator-Ablauf: Apps im Emulator und Simulator mit Bildschirmfotos
- Kalte Datenbank: schmale Indizes, Gemerktes je Stand, Startseite nach Ruhe

## [0.1.28](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.28) – 2026-11-15

- Beiwerk: Samples und Trailer von Folgen bleiben Beiwerk; de-DE-Text mit ß
- Sammelordner-Sprachfassungen, Specials „- Extra", .divx, leere Downloads

## [0.1.27](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.27) – 2026-11-15

- Fehlende Dateien: ganzer Pfad lesbar (umbrochen), wie gewünscht
- Englische Texte für das Zusammenlegen von Fassungen
- Aussehen: eigene Bedienelemente, helles Design, Rückfragen und einheitliche Knöpfe
- Weniger erwartete Fehler in der Konsole: Bestätigung, defekt, Bildschirmzeit
- Aufräumen schlägt Sprachfassungen mit verschiedenen Titeln vor
- createdAt der Wünsche überall als Tag in UTC
- Umbenennen im selben Ordner zählt als „umbenannt"
- Als Teile zusammenfügen übernimmt das Jahr, Abtrennen mit addedAt
- Rückfragen vor Zusammenführen und Endgültig-Entfernen, klarere Fassungsnamen
- Bewegte Vorschau im Hintergrund vorbereiten
- Standbild „noch nicht fertig" ohne 503 für die Web-App
- Suche sagt auch Personen, Reihen und Sammlungen als Treffer an
- Tonspur nach Profilsprache vorwählen, Wahl „Originalton" im Profil
- Bildadressen mit Stand: neues Poster sofort überall sichtbar
- Fehlende Teile nach DVD-Umwandlung und Zusammenführen austragen
- Wertungen in Kacheln mit genau einer Nachkommastelle (6.8 statt 6.799)
- Erstes Öffnen: keine Wartezeit auf die Schreibsperre, Startseite aus dem Speicher, Poster in passender Grösse
- Aufräumen: Fassungen nur mit Titel oder anderer Sprache, Zweiteiler als Teile, Anspielen, gründlicheres Messen, umbenannte Folgen
- Aufräumen: ISO und DVD-/Blu-ray-Ordner „In MKV umwandeln"
- Vorschaukarte gibt das Mausrad weiter, Auswahllisten dunkel

## [0.1.26](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.26) – 2026-11-14

- Apps: „Ansehen" startet die Standard-Fassung, Wahl im Player
- Meldung beim Einrichten am Rechner selbst: Gross- und Kleinschreibung
- Befunde aus dem Browser-Durchgang v0.1.25 behoben
- Apps gegen Server 0.1.25: Fassungen, Qualität, Wünsche, Neuigkeiten, TMDb, Specials
- Update-Weg und Vorlage: Befunde der Robustheitsprüfung
- Review 0.1.25: Specials, Sprachfassungen, Wünsche, Heimnetz und Kleinigkeiten

## [0.1.25](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.25) – 2026-11-14

- Tempo: Metadaten staffelweise und gedrosselt, Bilder ohne Wettlauf, Bedienung zuerst
- Abtrennen: verschiedene Zahlen ja, deutscher/englischer Name nein
- Heimnetz-Anzeige, Host-Netz-Vorlage, Filmreihen aus Emby, Wünsche pflegen
- Zuordnung: Specials, strenge Fassungen, stabile Serien, Defekte nur einmal
- Oberfläche: Suche, Staffeln, Wertungen, Neuigkeiten, Reihen, Aufräumen
- Player: Qualität und Fassung über das Zahnrad wählen
- Untertitel: unbrauchbare Spuren nicht mehr anbieten und umwandeln
- GPL-Quellen: Rezepte ohne set -u einlesen
- GPL-Quellen: aports vom GitHub-Spiegel holen
- App-Store-Erlaubnis nach AGPL §7 und TMDB-Logo
- GPL-Quellen des Abbilds an jede Veröffentlichung hängen
- Zusätzliche Erlaubnis nach AGPL §7 für Google Cast
- Lizenzen: Drittsoftware aufgelistet, TMDB-Hinweis in der App
- Relay-Test: Wiederverbinden ohne Wettlauf prüfen
- Installationsanleitung als PDF

## [0.1.24](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.24) – 2026-11-12

- Aktualisierer in der Vorlage ausgeschaltet
- Updates: Hinweis „anleitung" für die Mac-App behalten
- Web: Warten aufs Update sichtbar machen
- README: Updates per Knopfdruck Schritt für Schritt
- docker-compose.yml: Aktualisierer statt auskommentiertem Watchtower
- Web: „Jetzt aktualisieren" im Container über den Aktualisierer
- Updates im Container per Knopfdruck über einen Aktualisierer

## [0.1.23](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.23) – 2026-11-12

- Bildschirmzeit: Verlängerung in der Zeitzone des Servers anzeigen
- Web: letzte Schriftgrössen in px auf rem
- DATENSCHUTZ: Marker je Fortschritt beschrieben
- Stand-Ausgang: veraltete Stände verwerfen, ohne Uhrzeit zu speichern

## [0.1.22](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.22) – 2026-11-10

- Apple: Tonspurwechsel scheitert nur an der Bildschirmzeit
- Vorspann und Abspann: „keiner" von Hand, Abspann-Beginn, Zeiten je Fassung
- Vorspann-Erkennung: Lesefehler nicht für immer, Vorrang für jede Wiedergabe, nachts
- Datenbank-Umbau: Sicherung bleibt sauber, Reste nur einmal und nur eigene
- Bildschirmzeit: Web-App und Texte passend zum Server
- Bildschirmzeit: Schautag, Sekunden, Viertelstunden, keine Downloads mit Grenze
- Bildschirmzeit: Hinweise auf Musik und Fotos entfernt
- Bildschirmzeit in Web-App und Apps zeigen, im README beschreiben
- Bildschirmzeit auf dem Server durchsetzen
- Bildschirmzeit: Regel, Tageszähler und Schema-Stand 12
- Vorspann-Erkennung als Schema-Stand 11
- Web-App und Lesemich: Vorspann-Erkennung
- Vorspann-Erkennung im Hintergrund, gespeichert je Datei
- Vorspann und Abspann am Ton erkennen: Abdruck, Vergleich, Abstimmung
- Doku: Lumen ist für Filme und Serien
- Web: Musik und Fotos entfernen
- Server: Musik und Fotos entfernen

## [0.1.21](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.21) – 2026-11-10

- Nachbesserungen aus der Schlussprüfung
- Web: Fehler aus der Durchsicht der Oberfläche behoben
- Android: neue Sortierungen mit Richtung, im Profil gemerkt; Folgen wie überall
- Datenschutz: Chromecast erwähnen
- tvOS: Menüs im Player übersetzen
- Apple: Untertitel, die noch gezogen werden, später noch einmal holen
- iOS: Audio-Sitzung für Filme und Bild-in-Bild
- Android: Hinweis bei unverschlüsseltem http nach draussen
- Android-Player: Untertitel erst wenn fertig, HLS-Sitzung beenden, Stand sparsamer
- Android: Anmeldung nur bei 401 verwerfen, 401 überall melden
- Apple: neue Sortierungen mit Richtung, im Profil gemerkt; Folgen wie überall
- Zuweisen und Neu laden holen alle Folgen dieser Serie
- Web: Sortierung je Ansicht wählen, Richtung umkehren, Wahl merken
- Neustart nach Update oder Wiederherstellen erst nach sauberem Beenden
- Betrieb: Grenzen, Standbilder, Wiederherstellen, Healthcheck
- Stabile Sortierungen mit Richtung, eindeutiger Reihenfolge und Relevanz
- Sicherheit und Betrieb: Lücken aus der Durchsicht geschlossen
- Neue Sortierschlüssel für Titel und Musik, Umbau auf Stand 9
- Folgenbilder und -titel: das TMDb-Standbild statt eines Zufallsbilds
- Sortierschlüssel nach DIN 5007-1 mit natürlicher Zahlenfolge

## [0.1.20](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.20) – 2026-11-09

- Verwalter sehen den vollen Dateipfad im Bearbeiten-Fenster
- Vergessenen PIN per SSH zurücksetzen: lumen zuruecksetzen

## [0.1.19](https://github.com/ada462790-beep/Bobcine/releases/tag/v0.1.19) – 2026-11-09

Erste Fassung mit Tag.
