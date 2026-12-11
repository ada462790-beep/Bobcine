# Bobcine für Android, Android TV und Fire TV

Ein Projekt, drei Geräteklassen. Die Logik steckt in `bobcine-core` und ist
überall gleich; nur die Oberfläche unterscheidet sich — zu Recht: auf dem
Fernseher gibt es keinen Zeiger, sondern einen Fokus, der springt.

```
bobcine-core/   Verbindung, Modelle, Anmeldung — reines Kotlin, kein Android
bobcine-texte/  Übersetzungen der Sätze aus bobcine-core, Wahl der Sprache
app/           Handy und Tablet (Compose)
tv/            Android TV und Fire TV (Compose für TV)
```

## Von Bobine (und Lumen) zu Bobcine

Früher hiess das Projekt Bobine, davor Lumen. Mit dem neuen Namen haben die
Apps neue Kennungen: `org.bobcine.app` (Handy) und `org.bobcine.tv`
(Fernseher) statt `org.bobine.app`/`org.bobine.tv` (davor `org.lumen.app`/
`org.lumen.tv`). Android hält sie für andere Apps: Bobcine lässt sich neben
einer alten Bobine- oder Lumen-App installieren, übernimmt aber deren
gespeicherte Server und Anmeldungen nicht — eine App darf die Daten einer
anderen nicht lesen. Server einmal neu eintragen, danach die alte App
deinstallieren. Das Gradle-Modul heisst jetzt `bobcine-core` bzw.
`bobcine-texte` (früher `bobine-core`, `bobine-texte`).

Ältere Server melden sich unter `/api/v1/hello` mit `"server":"Lumen"`,
eine Bobine-Fassung zusätzlich mit `"produkt":"Bobine"`, heutige mit
`"produkt":"Bobcine"`; die Apps erkennen alles (`Hello.istBobcine`).
Einladungslinks mit den alten Schemata `bobine://einladung/…` und
`lumen://einladung/…` öffnen weiterhin die Handy-App.

## Öffnen

In Android Studio den Ordner `android` öffnen. Gradle holt beim ersten Mal
alles Nötige.

## Der Teil, der wirklich geprüft ist

`bobcine-core` hat **keine einzige Abhängigkeit**: eigener JSON-Leser, HTTP
über das JDK. Darum lässt es sich ohne Android, ohne Gerät und ohne Gradle
übersetzen und testen — und genau das ist passiert:

```bash
kotlinc src/main/kotlin src/test/kotlin -include-runtime -d tests.jar
java -jar tests.jar 192.168.1.20:8097
```

Die Tests laufen gegen einen **echten Server**: anmelden, falscher PIN,
Startseite, Titelseite, Abspielplan, Fortschritt speichern und nachprüfen,
Merkliste, Haken, Bewertung bleibt privat, Wunsch, Verwaltung, abmelden.
122 Behauptungen.

Dabei fiel ein Fehler auf, der sonst erst beim Vertippen aufgefallen wäre:
ein falscher PIN wurde als „Die Anmeldung gilt nicht mehr" gemeldet statt
als „das stimmt nicht". Derselbe Fehler steckte im Apple-Code.

Die Oberfläche (`app/`, `tv/`) braucht das Android-SDK und ist **nicht**
übersetzt. Dafür hält `tools/schnittstelle_pruefen.py` vom Projektstamm aus
beide Apps gegen den Server.

## Wie abgespielt wird

ExoPlayer versteht HLS von Haus aus. Weil der Server die vollständige
Abspielliste vorab ausliefert, funktioniert damit auch das Springen in einen
Film, der gerade erst umgewandelt wird.

Welche Formate das Gerät wirklich kann, wird beim Start aus dem Codec-
Katalog gelesen, nicht geraten — ein billiges Fernsehgerät ohne HEVC bekäme
sonst 4K-Material und zeigte nichts.

## Zwei Dinge zum Wissen

**Unverschlüsseltes HTTP ist erlaubt.** Android verbietet es seit Fassung 9,
und zwar wortlos. Bobcine steht im eigenen Netz, meist unter einer IP-Adresse
und ohne Zertifikat — ohne diese Ausnahme käme keine Verbindung zustande.
Die naheliegende Lösung, nur private Adressbereiche freizugeben, geht nicht:
`<domain>` vergleicht Rechnernamen, keine Adressbereiche. Wer Bobcine von
aussen erreichbar macht, sollte HTTPS davorsetzen.

**Die Symbole.** Launcher-Symbol (adaptiv als Vektor, mit Monochrom-Ebene
für Android 13), TV-Kästchen, Benachrichtigungssymbol `ic_stat_bobcine` und
`symbol-512.png` stammen aus dem Bobcine-Logo („runde Filmspule"), erzeugt
mit `logo_bauen.py`.

## Für die Stores bauen

```bash
gradle :app:bundleRelease :tv:bundleRelease     # App Bundles für Google Play
gradle :tv:assembleRelease -PfireTv=true        # APK für den Appstore von Amazon
```

**Signatur.** Release-Fassungen sind nie `debuggable`. Signiert werden sie
nur, wenn die Umgebung den Schlüssel mitbringt — `BOBCINE_KEYSTORE` (Pfad zur
`.jks`), `BOBCINE_KEYSTORE_PASSWORT`, `BOBCINE_KEY_ALIAS`,
`BOBCINE_KEY_PASSWORT`. Fehlt etwas, bleibt Release unsigniert und Debug
signiert wie immer mit dem Debug-Schlüssel. In der CI (`apps.yml`) kommen
die Werte aus den Geheimnissen `ANDROID_KEYSTORE_BASE64`,
`ANDROID_KEYSTORE_PASSWORT`, `ANDROID_KEY_ALIAS` und `ANDROID_KEY_PASSWORT`;
Pull-Requests bekommen sie nie. Den Schlüssel gut aufheben: Google Play nimmt
Updates nur mit demselben Upload-Schlüssel an.

**Fire TV.** Dieselbe Fernseher-App; mit `-PfireTv=true` ist
`android.software.leanback` keine Pflicht (für Google Play bleibt es eine,
sonst böte Play die App auch Handys an). Ein Berührungsbildschirm ist nie
Pflicht. `minSdk 26` reicht für Fire OS 7 (API 28) und Fire OS 8 (API 30).

**Ziel-API.** Google Play verlangt seit dem 31. August 2026 für neue Apps
und Updates `targetSdk 36` (Fernseher: 34). Handy und Fernseher stehen auf
36 (übersetzt wird gegen `compileSdk 37.2`, weil Compose BOM 2026.12 das
verlangt; Android-Gradle-Plugin 9.5, Gradle 9.6). Was Android 16 dabei
ändert und wie die Apps darauf eingestellt sind: Ränder von Kante zu Kante
über `WindowInsets` (Systemleisten und Kamera-Aussparung), Zurück nur über
`BackHandler`, keine festen Ausrichtungen ausser im Player (die Android 16 auf
grossen Bildschirmen ohnehin übergeht).

**Fassungsnummer.** `versionCode` und `versionName` kommen aus dem
Versions-Tag: `-PbobcineFassung=v1.2.3` oder die Umgebungsvariable
`BOBCINE_FASSUNG` ergibt `versionCode` 10203 und `versionName` 1.2.3
(X·10000 + Y·100 + Z, Y und Z höchstens 99). Ohne Angabe gilt
`versionCode` 1. Die CI reicht den Tag durch (`release.yml`; in `apps.yml`
über einen Tag oder die Eingabe beim Start von Hand).

---

Lizenz: proprietär, © 2026 Die Bobcine-Autoren, alle Rechte vorbehalten — siehe
[LICENSE](../LICENSE) im Wurzelverzeichnis. Drittsoftware:
[DRITTSOFTWARE.md](../DRITTSOFTWARE.md).

## Sprachen

Deutsch (Schweiz, Deutschland, Österreich) und Englisch (USA, Vereinigtes
Königreich). Die Apps folgen der Sprache des Profils auf dem Server, vor der
Anmeldung der Vorgabe des Servers. Wo die Texte stehen, wie die Rückfallkette
aussieht und welche Begriffe gelten: [BEGRIFFE.md](BEGRIFFE.md). Geprüft wird
mit `python3 tools/sprache_android_pruefen.py` und mit Lint.

