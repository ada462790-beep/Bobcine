# Bobcine als Synology-Paket (ohne Docker)

Seit dieser Fassung gibt es Bobcine auch als richtiges DSM-Paket (SPK) für
DSM 7.2 und neuer — installiert und aktualisiert im Paket-Zentrum wie jede
andere App, ohne Container Manager. Diese Seite beantwortet die Fragen aus
Issue #1 und beschreibt, wie das Paket gebaut ist. Die Anleitung zum
Installieren steht im [README](../README.md#synology-ohne-docker-paket-zentrum).

## Kurz: die Fragen aus dem Issue

**Lässt sich Bobcine eigenständig bauen?** Ja. Bobcine ist ohnehin eine
einzelne Datei; der Container bringt nur FFmpeg dazu. Fürs Paket wird die
Datei *statisch* gebaut (gegen musl, mit Zig als C-Übersetzer für SQLite),
damit sie nicht an der C-Bibliothek von DSM hängt — die ist je nach
DSM-Fassung älter als die, gegen die die gewöhnlichen Linux-Pakete gebaut
sind. Nichts an Bobcine braucht den Container: Datenordner, Port, FFmpeg
kommen aus Umgebungsvariablen, die das Startskript des Pakets setzt.

**Welche Architekturen?** Zwei SPKs je Veröffentlichung:

| SPK | Geräte |
|---|---|
| `bobcine-vX-synology-x86_64.spk` | Intel/AMD — die „+"-Modelle (DS220+, DS224+, DS423+, DS723+, DS920+, DS923+, DS1522+ …) |
| `bobcine-vX-synology-aarch64.spk` | 64-Bit-ARM: Realtek RTD1296/RTD1619/RTD1619B (DS218, DS220j, DS223, DS124, DS423 …), Marvell Armada 37xx |

32-Bit-ARM (armv7, etwa ältere j-Modelle) gibt es nicht: Für Bobcine gibt es
dort keine Datei, die zuverlässig gebaut und geprüft wird, und Umwandeln
wäre auf diesen Geräten ohnehin zu langsam. Welcher Prozessor drin steckt:
*Systemsteuerung › Info-Center*. Das Paket-Zentrum lehnt ein unpassendes SPK
von selbst ab.

**DSM 7 ohne root — reicht ein eigener Paketbenutzer?** Ja. Das Paket läuft
als systeminterner Benutzer `bobcine` (`conf/privilege`: `run-as: package`).
Bobcine braucht nur zwei Dinge: Schreibrecht auf den eigenen Datenordner
(den legt DSM unter `/var/packages/bobcine/var` an und gibt ihn dem
Paketbenutzer) und **Leserecht auf die Medienordner** — das gibt man in der
Systemsteuerung (siehe unten). Wer Filme zusammenführen oder ISOs in MKV
umwandeln lassen will, gibt Lesen/Schreiben. Root braucht Bobcine nie.

**Wie kommen Updates aufs Gerät?** Über das Paket-Zentrum: das neue SPK
herunterladen und über *Manuelle Installation* darüber installieren. Daten
und Einstellungen bleiben (DSM behält `/var/packages/bobcine/var` beim
Update). Bobcine prüft weiter täglich, ob es eine neue Fassung gibt, und
zeigt unter *Verwaltung › Updates* den direkten Link zum passenden SPK —
ersetzt sich im Paket aber **nie selbst** (`BOBCINE_PAKET=synology`, siehe
`server/internal/api/paket.go`): Sonst zeigte das Paket-Zentrum weiter die
alte Fassung, und eine Reparatur legte die alte Datei zurück. Automatische
Updates wie bei Paketen aus einer Paketquelle bräuchten eine eigene
Paketquelle (ein Server, den DSM nach `packages.json` fragt) — das ist
machbar, aber ein eigener Schritt.

**FFmpeg mitliefern oder ein vorhandenes Paket nehmen?** Ein vorhandenes:
das Paket **FFmpeg 8** (`ffmpeg8`) von [SynoCommunity](https://synocommunity.com).
Es steht in `INFO` als Abhängigkeit (`install_dep_packages="ffmpeg8"`). Gründe:

- *Lizenz:* Ein mitgeliefertes FFmpeg mit x264/x265 ist GPL. Dann müsste zu
  jedem SPK der vollständige Quelltext aller Bestandteile angeboten werden —
  für Docker leistet das `quellen.yml` über die Alpine-Pakete; für eigene
  statische Builds bräuchte es einen eigenen Bau samt Quellenarchiv.
- *Grösse und Pflege:* FFmpeg und FFprobe statisch wären je Bauart rund
  150 MB, achtmal so viel wie Bobcine selbst, und Sicherheitsupdates von
  FFmpeg kämen nur mit einer neuen Bobcine-Fassung.
- *Hardware:* Das SynoCommunity-FFmpeg ist mit den Jellyfin-Patches und
  VAAPI/QSV gebaut und nutzt die Treiber aus *SynoCli Video Driver*.
- *Nicht das FFmpeg von DSM:* `/usr/bin/ffmpeg` hat Synology beschnitten
  (unter anderem HEVC und AAC fehlen je nach Modell); Bobcine schlüge damit
  erst beim Abspielen fehl.

Nachteil: Man muss einmal die Paketquelle von SynoCommunity eintragen.
Wer ein anderes FFmpeg nimmt, trägt es in der Datei `umgebung` ein (unten).

## Was im Paket steckt

```
bobcine-vX-synology-<bauart>.spk   (tar, unkomprimiert)
├── INFO                    package=bobcine, version=X-0001, os_min_ver=7.2-64570,
│                           arch, adminport=8097, dsmuidir=ui, install_dep_packages=ffmpeg8 …
├── LICENSE                 zeigt das Paket-Zentrum vor dem Installieren
├── PACKAGE_ICON.PNG        64×64 (DSM 7), PACKAGE_ICON_256.PNG
├── WIZARD_UIFILES/         Hinweise beim Installieren und Deinstallieren (de/en)
├── conf/privilege          run-as: package, Benutzer „bobcine"
├── conf/resource           port-config → ui/bobcine.sc (Firewall: 8097, 8920/tcp; port_forward="no": DSM bietet die Ports nicht zur Freigabe im Router an — für unterwegs gibt es den Vermittler)
├── scripts/                start-stop-status, preinst … postupgrade
└── package.tgz             → /var/packages/bobcine/target
    ├── bin/bobcine         statisch (musl)
    ├── ui/config, images/  Eintrag im DSM-Hauptmenü, öffnet http://NAS:8097/
    └── share/              LICENSE, THIRD_PARTY.md, DRITTSOFTWARE.md, lizenztexte/
```

Gebaut wird es mit `tools/synology_paket.sh` (in `release.yml`, Job
„Synology"); die festen Teile liegen in `tools/synology/`. Signiert ist das
SPK nicht — DSM 7 installiert Drittpakete ohne Unterschrift nach einer
Rückfrage. Echt ist es, wenn seine SHA-256 in der unterschriebenen
`pruefsummen.txt` der Veröffentlichung steht.

### Ordner auf dem NAS

| Pfad | Inhalt |
|---|---|
| `/var/packages/bobcine/target` | das Programm (wird bei jedem Update ersetzt) |
| `/var/packages/bobcine/var/daten` | Datenbank, Bilder, Sicherungen (= `/volume1/@appdata/bobcine/daten`) |
| `/var/packages/bobcine/var/bobcine.log` | Protokoll (auch im Paket-Zentrum unter *Protokoll*) |
| `/var/packages/bobcine/var/umgebung` | optional: eigene Einstellungen, siehe unten |

### Eigene Einstellungen: die Datei `umgebung`

Alles, was es sonst als Umgebungsvariable gibt (siehe README,
*Einstellungen*), lässt sich in `/var/packages/bobcine/var/umgebung` setzen —
eine Zeile je Einstellung, nur `BOBCINE_…`; ausgeführt wird nichts davon.
Danach das Paket im Paket-Zentrum stoppen und wieder starten.

```
BOBCINE_TLS=1
BOBCINE_HOSTS=name.synology.me
BOBCINE_FFMPEG=/volume1/tools/ffmpeg
BOBCINE_FFPROBE=/volume1/tools/ffprobe
```

Den Port nicht hier ändern: Firewall-Regel und Menüeintrag kennen 8097.

## Grenzen

- **Hardware-Transkodierung.** `/dev/dri/renderD128` gehört auf dem
  Synology der Gruppe `videodriver`. DSM lässt Drittpakete dieser Gruppe
  nicht von selbst beitreten (`join-groupname` in `conf/privilege` nimmt
  nach den Erfahrungen von SynoCommunity nur `http` und `system`; Plex hat
  den Zugang mit Synology eigens geklärt).
  Ohne die Gruppe wandelt Bobcine mit der CPU um — es erkennt das selbst.
  Wer es trotzdem will, nimmt den Paketbenutzer per SSH in die Gruppe auf
  (auf eigenes Risiko, nach DSM-Updates prüfen):

  ```bash
  sudo synogroup --get videodriver              # wer schon drin ist
  sudo synogroup --memberadd videodriver bobcine
  ```

  Kennt das eigene DSM `--memberadd` nicht, `--member videodriver` mit
  **allen** bisherigen Mitgliedern plus `bobcine` — `--member` ersetzt die
  Liste. Danach Bobcine im Paket-Zentrum neu starten. Dazu gehört das Paket
  *SynoCli Video Driver* (SynoCommunity) für die Intel-Treiber.
- **Deinstallieren löscht die Daten.** DSM entfernt beim Deinstallieren den
  Datenordner des Pakets. Für ein Update nie deinstallieren, sondern das
  neue SPK darüber installieren. Wer Bobcine ganz entfernen und später
  wieder einrichten will, kopiert vorher `/var/packages/bobcine/var/daten`
  weg.
- **Hyper Backup** sichert `@appdata` nicht mit den freigegebenen Ordnern.
  Bobcine sichert seine Datenbank selbst täglich nach `daten/sicherungen`;
  wer sie zusätzlich auf einem freigegebenen Ordner haben will, legt mit
  `BOBCINE_DATA=/volume1/…` in `umgebung` den ganzen Datenordner dorthin
  (und gibt `bobcine` dort Lesen/Schreiben).
- **Umziehen von Docker.** Den Inhalt des bisherigen Datenordners
  (`/volume1/docker/bobcine/daten`) bei gestopptem Paket nach
  `/var/packages/bobcine/var/daten` kopieren und dem Benutzer `bobcine`
  geben (`sudo cp -a … && sudo chown -R bobcine:bobcine …`). Die Pfade der
  Mediatheken müssen gleich bleiben — im Container meist `/volume1/video`,
  im Paket genauso.

## Selbst bauen und prüfen

```bash
cd server
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC="zig cc -target x86_64-linux-musl" \
  go build -mod=vendor -trimpath -tags 'netgo osusergo sqlite_omit_load_extension' \
  -ldflags "-s -w -X main.version=0.1.60 -linkmode external -extldflags '-static -s'" \
  -o bobcine ./cmd/bobcine
cd ..
tools/synology_paket.sh server/bobcine x86_64 v0.1.60 bobcine-v0.1.60-synology-x86_64.spk
```

Das Startskript lässt sich ohne NAS ausprobieren: `package.tgz` in einen
Ordner auspacken, `SYNOPKG_PKGDEST` (dieser Ordner) und `SYNOPKG_PKGVAR`
(ein leerer, beschreibbarer Ordner) setzen und als gewöhnlicher Benutzer
`scripts/start-stop-status start|status|stop` aufrufen. `status` gibt 0,
solange Bobcine läuft, sonst 3.
