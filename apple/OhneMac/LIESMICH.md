# iPhone-App ohne Mac bauen (Windows/Linux, mit xtool)

Mit [xtool](https://xtool.sh) lässt sich die Bobcine-App für iPhone und iPad
unter Windows (über WSL) oder Linux bauen und aufs eigene Gerät spielen —
zum Entwickeln und Testen. Für den App Store und für Apple TV braucht es
weiterhin einen Mac (oder den macOS-Ablauf auf GitHub).

## Einmal einrichten

**1. Windows** — PowerShell mit Rechtsklick „Als Administrator ausführen“:

```powershell
Set-ExecutionPolicy -Scope Process Bypass
.\windows-einrichten.ps1
```

Installiert WSL mit Ubuntu 24.04 und Apple Devices und verbindet beides.
Sagt das Skript „neu starten“, dann neu starten.

**2. Xcode.xip laden** — im Browser unter
<https://developer.apple.com/download/all/?q=Xcode> (Apple-ID nötig, mehrere
GB) in den Windows-Ordner *Downloads*. Welche Version xtool gerade verlangt,
steht in dessen [Anleitung](https://xtool.sh/documentation/xtooldocs/installation-linux).

**3. Ubuntu** — „Ubuntu 24.04“ im Startmenü öffnen (beim ersten Mal Linux-
Benutzer und Passwort festlegen), dann:

```bash
bash /mnt/c/…/wsl-einrichten.sh     # Pfad zeigt windows-einrichten.ps1 am Ende an
```

Installiert Swift 6.4 und xtool, holt Bobcine nach `~/Bobcine` und startet
`xtool setup`. Dort:

- **Anmeldung:** `1` (Password) für eine Apple-ID ohne bezahltes
  Entwicklerkonto, `0` (API Key) mit Apple Developer Program.
  Die Daten gehen nur an Apple.
- **Pfad zu Xcode.xip:** den, den das Skript anzeigt. Das Entpacken dauert.

## Bauen

iPhone per USB anstecken, entsperren, „Vertrauen“ tippen. Dann in Ubuntu:

```bash
cd ~/Bobcine && apple/OhneMac/bauen.sh
```

Beim ersten Start auf dem iPhone: *Einstellungen → Allgemein → VPN und
Geräteverwaltung* → Entwickler-App vertrauen, und *Datenschutz & Sicherheit →
Entwicklermodus* einschalten.

Mit einer kostenlosen Apple-ID läuft die App nach 7 Tagen ab — dann einfach
nochmals `bauen.sh`.

## Was anders ist als in Xcode

| In Xcode | Ohne Mac |
|---|---|
| String-Kataloge (`*.xcstrings`) übersetzt Xcode | `tools/ohne_mac_vorbereiten.py` macht daraus `.lproj`-Ordner |
| Info.plist aus `project.yml` | dasselbe Skript schreibt `OhneMac/erzeugt/Info.plist` |
| Bildkatalog `Assets.xcassets` | Symbol als PNG, TMDb-Logo vom Skript aus dem SVG gerendert |
| Chromecast | aus — `BOBCINE_MIT_CAST=1` zum Ausprobieren |
| Bundle-ID `org.bobcine.app` | `org.bobcine.app.dev` |
| Debugger | keiner (xtool kann das noch nicht) |

Nur iPhone und iPad: Mac- und Apple-TV-Ziele baut xtool nicht.

## Wenn etwas nicht geht

- **`ideviceinfo` findet kein iPhone:** Apple Devices auf Windows öffnen und
  schauen, ob das iPhone dort erscheint. Danach in Ubuntu
  `echo $USBMUXD_SOCKET_ADDRESS` — leer? Dann `source ~/.bashrc`.
- **`AFCClient.Error.muxError`:** siehe
  [xtool-Issue 19](https://github.com/xtool-org/xtool/issues/19); genau dafür
  geht die Verbindung hier schon über den Apple-Dienst von Windows.
- **Fehler beim Bauen:** Ausgabe ab der ersten Zeile mit `error:` kopieren
  und schicken.
