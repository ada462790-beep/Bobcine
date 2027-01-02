<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/bobcine-wortmarke-dunkel.svg">
  <img src="docs/bobcine-wortmarke.svg" alt="Bobcine" height="64">
</picture>

# Bobcine

> **Der Quellcode ist einsehbar, aber nicht frei nutzbar.** Kopieren, Verändern, Weitergeben und eigenes Betreiben sind ohne Lizenz nicht erlaubt. Fassungen bis und mit v0.1.43 bleiben unter der AGPL-3.0 (siehe [LICENSE](LICENSE)).

*[English summary](README.en.md)* · *[bobcine.com](https://bobcine.com)* · *Bobcine hiess früher Bobine, davor Lumen —
[was das für bestehende Installationen heisst](#aus-bobine-wird-bobcine).*

Dein eigener Streaming-Dienst für zu Hause. Filme und Serien von der
eigenen Platte, auf jedem Gerät im Haus — ruhig, aufgeräumt, mit einer
Oberfläche, die aussieht, als hätte Apple sie gebaut. Bobcine läuft als
ein einziger Docker-Container auf dem NAS und braucht weder Konto noch
Cloud. Ab Version 0.1.44 ist Bobcine proprietäre Software (siehe
[Lizenz](#lizenz)).

Bobcine ist bewusst ein Server für **Filme und Serien** — und nur dafür.
Musik- und Fotobibliotheken gibt es nicht.

- **Ein Server, alle Geräte:** Browser, Windows-App, iPhone, iPad, Mac,
  Apple TV, Android, Android TV und Fire TV.
- **Erkennt deine Sammlung:** Filme, Serien, Filmreihen, mehrere Fassungen
  eines Films, Filme in Teilen, NFO-Dateien und lokale Poster.
- **Spielt alles ab:** direkt, wenn das Gerät die Datei kann, sonst
  umgewandelt — auf Wunsch mit Hardware-Beschleunigung. Untertitel,
  Tonspuren, Vorspann überspringen, Weiterschauen, Downloads.
- **Für jede Person:** eigene Profile, Merkliste, Bewertungen, geteilte
  Listen, Kinderprofile mit Altersgrenze.
- **Von unterwegs mit einem Schalter:** verschlüsselt und direkt zu deinem
  Server. Geht das an deinem Anschluss nicht, hilft ein kleiner Vermittler,
  der selbst nicht hineinsehen kann.
- **Umzug aus Emby oder Jellyfin:** Gesehen-Haken, Fortschritte und
  Favoriten kommen mit.

**Das Versprechen: Die Verwaltung sieht nie, wer was schaut.**
Du betreibst den Server, du bestimmst, wer dazugehört und was er sehen darf.
Aber wann jemand etwas anschaut, wie lange und was — das bleibt bei ihm.
Bobcine speichert keinen Verlauf, die Verwaltung zeigt es nicht, und es gibt
keine Abfrage dafür. Tests sorgen dafür, dass das so bleibt.

Ehrlich dazu: Wer als Besitzer vollen Zugriff auf das NAS hat (root), kann
laufende Programme, gerade geöffnete Dateien und die Datenbank selbst
einsehen. Ganz verhindern lässt sich das auf fremder Hardware nicht. Bobcine
hält die Spuren so klein wie möglich — was genau gespeichert wird und was
nicht, steht in [DATENSCHUTZ.md](DATENSCHUTZ.md).

---

## Loslegen

> **Anleitung als PDF:** [Bobcine-Installationsanleitung.pdf](docs/Bobcine-Installationsanleitung.pdf) —
> Schritt für Schritt auf einem Synology-NAS, ohne Terminal (zum Ausdrucken).

Bobcine läuft am einfachsten als Docker-Container. Das fertige Abbild gibt es
für **amd64** (Intel/AMD) und **arm64** (64-Bit-ARM) — siehe
[Welches NAS passt](#welches-nas-passt).

Das Abbild ist öffentlich: **`ghcr.io/ada462790-beep/bobcine`**. Keine
Anmeldung bei ghcr.io, kein Token — die mitgelieferte
[`docker-compose.yml`](docker-compose.yml) genügt. Wer Bobcine schon mit einem
früheren Namen (Bobine, Lumen) betreibt: siehe [Aus Bobine wird Bobcine](#aus-bobine-wird-bobcine).

### Synology Schritt für Schritt (Container Manager, ohne SSH)

Gilt für DSM 7.2 mit dem Paket **Container Manager**. Kein Terminal, kein
git — alles in der Weboberfläche des NAS.

**1. Ordner anlegen.** In der **File Station** im freigegebenen Ordner
`docker` (gibt es ihn nicht, unter *Systemsteuerung › Freigegebener Ordner*
anlegen) den Ordner `bobcine` und darin `daten` anlegen:

```
/volume1/docker/bobcine          hier liegt die docker-compose.yml
/volume1/docker/bobcine/daten    Datenbank, Poster, tägliche Sicherung
```

**2. Projekt erstellen.** *Container Manager › Projekt › Erstellen*:
Projektname `bobcine`, Pfad `/docker/bobcine`, Quelle *docker-compose.yml
erstellen*, und den Inhalt der [`docker-compose.yml`](docker-compose.yml)
aus diesem Repository hineinkopieren. Darin prüfen:

- **Medien:** die Zeile `/volume1/video:/volume1/video:rw` — links und
  rechts der Pfad zu deinen Filmen, so wie die File Station ihn zeigt
  (Freigabe `video` = `/volume1/video`). Weitere Ordner als weitere Zeilen.
- **Benutzer:** `PUID` und `PGID` (siehe [unten](#benutzer-puid-und-pgid)).
- **Zeitzone:** `TZ` — Vorgabe ist `Europe/Zurich`.
- **Netz:** `network_mode: host` bleibt so stehen. Bobcine läuft damit im
  Netz des NAS und sieht die echten Adressen der Geräte — nur so weiss es,
  wer zu Hause ist (siehe [unten](#zu-hause-oder-unterwegs-docker-und-die-adressen)).
  Ein `ports:`-Block gehört dann nicht dazu; Bobcine hört direkt auf Port
  8097 des NAS.

Ein Webportal über Web Station braucht es nicht. *Fertig* — der Container
Manager lädt das Abbild und startet Bobcine.

**3. Firewall.** Ist die Firewall des NAS an (*Systemsteuerung › Sicherheit
› Firewall*), unter *Regeln bearbeiten* eine Regel anlegen: Port
**8097/TCP**, Quelle **nur dein Heimnetz** (etwa `192.168.1.0/24`),
*Zulassen* — oder Quelle *Alle*, wenn du auch
[von unterwegs](#von-unterwegs-schauen) schauen willst. Wer HTTPS auf 8920 nutzt, gibt diesen Port genauso frei — auch
nur fürs Heimnetz. Mit `network_mode: host` gilt die Firewall des NAS für
Bobcine wie für jeden anderen Dienst; ohne diese Regel kommt dann niemand
an Bobcine heran.

**4. Öffnen.** `http://<adresse-des-nas>:8097` im Browser. Beim ersten Start
legst du dich als Besitzer an und sagst Bobcine, wo die Filme liegen: unter
„Durchsuchen" stehen die Ordner, die in der `docker-compose.yml` bei
`volumes` freigegeben sind, ganz oben.

**Aktualisieren:** *Projekt › bobcine › Aktion › Erstellen*. Weil in der
Datei `pull_policy: always` steht, holt der Container Manager dabei das
neue Abbild; die Daten im Ordner `daten` bleiben. Alte, nicht mehr
benutzte Abbilder kann man unter *Image* löschen. Per Knopfdruck in der
Verwaltung oder von selbst nachts: siehe
[Updates per Knopfdruck](#updates-per-knopfdruck).

#### Zu Hause oder unterwegs: Docker und die Adressen

Ob ein Gerät zu Hause ist, erkennt Bobcine an seiner Adresse. Zu Hause gibt
es die Profilauswahl, das Einrichten, die Übernahme aus Emby oder Jellyfin
und keine Qualitätsgrenze für unterwegs. Im Bridge-Betrieb (der alte
Block `ports: - "8097:8097"`) reicht Docker auf manchen NAS — auch auf
Synology — jede Verbindung über das Gateway des Container-Netzes weiter
(`172.17.0.1` o. ä.). Dann sieht Bobcine für alle Geräte dieselbe Adresse
und behandelt sicherheitshalber alle als unterwegs. Typische Meldung: „Die
Übernahme aus Emby oder Jellyfin geht nur zu Hause im Heimnetz."

Was Bobcine sieht, steht in der **Verwaltung unter „Dieses Gerät"**: die
Adresse, ob sie als zu Hause gilt und warum. Kommen Anfragen über das
Gateway von Docker, steht dort ein Hinweis.

**Umstellen** (Container Manager › Projekt › bobcine › *Stoppen*, dann
*YAML-Konfiguration*):

1. Beim Dienst `bobcine` den Block `ports:` samt seinen Zeilen löschen und
   stattdessen `network_mode: host` eintragen (auf derselben Höhe wie
   `restart`). `BOBCINE_ADDR=:8097` bleibt.
2. Ist der Aktualisierer eingeschaltet: bei Bobcine
   `BOBCINE_AKTUALISIERER_URL=http://127.0.0.1:8080`, beim Aktualisierer
   `ports:` mit der Zeile `- "127.0.0.1:8080:8080"` (siehe
   [Updates per Knopfdruck](#updates-per-knopfdruck)).
3. Läuft Emby oder Jellyfin auf demselben NAS mit HTTPS und hat Bobcine
   HTTPS an (`BOBCINE_TLS` oder Fernzugriff): `BOBCINE_TLS_ADDR=:8921`, denn
   8920 ist dann schon belegt.
4. Firewall des NAS: Port 8097 fürs Heimnetz erlauben (Schritt 3 oben).
5. *Speichern*, dann *Aktion › Erstellen*. In der Verwaltung unter
   „Dieses Gerät" nachsehen: Dort sollte jetzt die Adresse des Geräts
   stehen (etwa `192.168.1.35`) und „Gilt als zu Hause".

Sicher bleibt es trotzdem: Anfragen vom NAS selbst (etwa über seinen
Reverse-Proxy), aus anderen Containern, über den Router, mit
`X-Forwarded-For` oder über den Vermittler gelten weiter als unterwegs.

#### Wenn das Abbild nicht lädt

- **Name prüfen:** Es heisst `ghcr.io/ada462790-beep/bobcine:latest`.
  Unter den früheren Namen `…/bobine` und `…/lumen-media` gibt es seit
  v0.1.67 keine neuen Fassungen mehr. Das ganz alte Abbild
  `…/lumen` ohne `-media` gibt es nicht öffentlich
  (siehe [Aus Bobine wird Bobcine](#aus-bobine-wird-bobcine)).
- **„denied" oder „unauthorized"** heisst bei einem öffentlichen Abbild
  meist: Der Name ist falsch geschrieben, oder im Container Manager ist
  unter *Registry* noch eine alte Anmeldung mit abgelaufenem Token für
  `ghcr.io` eingetragen. Die Anmeldung entfernen, dann neu *Erstellen*.
- **Eigenes, privates Abbild**: Dann braucht
  Docker eine Anmeldung bei ghcr.io mit einem Token (classic) mit nur dem
  Bereich `read:packages` — im Container Manager unter *Registry* oder per
  `sudo docker login ghcr.io -u DEIN_GITHUB_NAME`.

### Kurzweg per SSH (Synology, Linux, jedes NAS)

```bash
sudo mkdir -p /volume1/docker/bobcine/daten && cd /volume1/docker/bobcine
# docker-compose.yml aus diesem Repository hierher kopieren, Pfade anpassen
sudo docker compose up -d
```

Aktualisieren: `sudo docker compose pull && sudo docker compose up -d`.

### Andere Plattformen

- **Linux mit Docker:** wie der Kurzweg; Pfade nach Geschmack, etwa
  `/srv/bobcine/daten:/data` und `/srv/filme:/srv/filme:rw`. `PUID`/`PGID`
  ist meist `1000`/`1000` (`id` zeigt sie).
- **Unraid:** über das Plugin *Docker Compose Manager* mit derselben Datei,
  oder im Terminal wie beim Kurzweg. Üblich sind `PUID=99`, `PGID=100`,
  Daten unter `/mnt/user/appdata/bobcine:/data`, Medien etwa
  `/mnt/user/Filme:/mnt/user/Filme:rw`.
- **Ohne Docker:** siehe [unten](#ohne-docker) — eine Datei, auch für
  32-Bit-ARM.

### Aus Bobine wird Bobcine

Bobcine hiess bis Dezember 2026 **Bobine** (Repository `Bobine`, Abbild
`ghcr.io/ada462790-beep/bobine`), davor bis Ende 2026 **Lumen**
(Repository `lumen-media`, Abbild `ghcr.io/ada462790-beep/lumen-media`).
Die Webseite des Projekts ist [bobcine.com](https://bobcine.com).
**Eine bestehende Installation läuft weiter**, Updates gibt es aber nur
noch unter dem neuen Namen:

- **Abbild:** Neue Fassungen erscheinen seit v0.1.67 nur noch als
  `ghcr.io/ada462790-beep/bobcine` (und `…/bobcine-relay`, signiert).
  `…/bobine` und `…/lumen-media` bleiben auf v0.1.66 stehen — wer dort
  noch zieht, stellt um wie unten beschrieben. Läuft der Container noch
  unter einem alten Namen, zeigt die Verwaltung unter *Updates* einen
  Hinweis.
- **Umgebungsvariablen:** Sie heissen jetzt `BOBCINE_…`. Die alten
  `BOBINE_…` und `LUMEN_…` (etwa `BOBINE_ADDR`, `BOBINE_AKTUALISIERER_TOKEN`
  in der `.env`) gelten weiter; steht mehreres da, gilt `BOBCINE_…`, dann
  `BOBINE_…`, dann `LUMEN_…`.
- **Daten:** Beim ersten Start benennt Bobcine `bobine.db` (oder `lumen.db`)
  samt `-wal`/`-shm` und den Begleitern (`.vor-umbau`, `.wiederherstellen` …)
  in `bobcine.db` um und die Sicherungen `sicherungen/bobine-N.db`
  (`lumen-N.db`) in `bobcine-N.db` — vorher wird die Datenbank sauber
  abgeschlossen. Der Datenordner selbst (`/data`, auf dem Synology etwa
  `/volume1/docker/bobine/daten`) bleibt, wo er ist. Anmeldungen, Profile
  und Einstellungen bleiben.
- **Dienst- und Containername** (`bobine`, `lumen`), Ordnernamen und Port
  8097 dürfen bleiben. Auch `docker exec bobine bobine zuruecksetzen` (und
  `… lumen zuruecksetzen`) geht weiter — im Abbild liegen `bobine` und
  `lumen` als Verweise auf `bobcine`.
- **Update-Prüfung:** Bobcine fragt bei `ada462790-beep/bobcine` nach neuen
  Fassungen. Server bis v0.1.42 fragen noch bei `ada462790-beep/bobine`
  (bzw. `lumen-media`); GitHub leitet die alten Adressen nach der
  Umbenennung des Repositorys weiter, und jede Veröffentlichung trägt die
  Pakete eine Weile auch unter den alten Namen (`bobine-<system>`,
  `lumen-<system>`) — sie finden ihr Update also ohne Zutun.
- **Apps:** Die Android- und Apple-Apps heissen jetzt Bobcine und haben eine
  neue App-Kennung (`org.bobcine.app`, `org.bobcine.tv` bzw.
  `org.bobcine.app.tv`). Auf Android, iPhone, iPad und Apple TV ist das eine
  neue App: Sie lässt sich neben der alten installieren; die alte danach
  deinstallieren. Die Serverliste wird dabei nicht übernommen — Server
  einmal neu hinzufügen. Einladungslinks mit `bobine://` und `lumen://`
  öffnen weiter die neue App. **Am Mac** übernimmt die Bobcine-App
  Serverliste, Einstellungen und Downloads der Bobine-App (siehe
  [apple/README.md](apple/README.md#mac-app-sandbox)); anmelden muss man
  sich dort einmal neu. Die **Windows-App** aktualisiert sich wie gewohnt:
  Ihr Update-Hinweis bietet das Bobcine-Setup an, das Serverliste und
  Anmeldungen übernimmt und die alte Bobine- (oder Lumen-)App samt
  Verknüpfungen entfernt.

**Umstellen, wenn du magst** (eine Zeile, die Daten bleiben): in der
bestehenden `docker-compose.yml`

```yaml
image: ghcr.io/ada462790-beep/bobine:latest
```

(oder `…/lumen-media:latest`) ersetzen durch

```yaml
image: ghcr.io/ada462790-beep/bobcine:latest
```

Sonst nichts ändern — vor allem nicht die Zeilen bei `volumes`. Auf einem
Synology: *Container Manager › Projekt › bobine › Stoppen*, dann
*YAML-Konfiguration* bearbeiten (oder die Datei in der File Station unter
`/docker/bobine` öffnen) und *Aktion › Erstellen*; per SSH
`sudo docker compose pull && sudo docker compose up -d`. Die neue
[`docker-compose.yml`](docker-compose.yml) **nicht** über eine bestehende
kopieren: Sie nennt andere Ordner (`/volume1/docker/bobcine/daten`), und
Bobcine fände dort keine Daten.

**Noch älter — `ghcr.io/ada462790-beep/lumen` (ohne `-media`):** Das Abbild
war privat und bekommt keine Updates mehr. Dieselbe Zeile wie oben auf
`ghcr.io/ada462790-beep/bobcine:latest` ändern. Danach braucht es die
Anmeldung bei ghcr.io (Container Manager › *Registry*, oder
`sudo docker logout ghcr.io`), die Zugangsdaten bei Watchtower
(`REPO_USER`/`REPO_PASS` oder die eingehängte `config.json`) und ein
GitHub-Token nicht mehr. Das alte Abbild kann unter *Image* weg.

**Vermittler:** Neue Fassungen erscheinen nur noch als
`ghcr.io/ada462790-beep/bobcine-relay`; `…/bobine-relay` und
`…/lumen-media-relay` bleiben auf v0.1.66 stehen. Zum
Umstellen in der `docker-compose.relay.yml` die `image:`-Zeile ändern und
neu starten. Das Zertifikat und damit der Fingerabdruck bleiben;
`BOBINE_RELAY_…` und `LUMEN_RELAY_…` gelten weiter.

**Ohne Docker:** Die Verwaltung findet das Update wie bisher (die
Veröffentlichung trägt eine Weile auch die Pakete `bobine-<system>` und
`lumen-<system>` von früher). Danach heisst das Paket `bobcine-<system>`
und die Datei darin `bobcine`; der Datenordner bleibt (ohne `--data`
nimmt Bobcine einen vorhandenen Ordner `bobine` bzw. `lumen` im
Konfigurationsordner weiter). Wer `./bobine` von Hand oder als Dienst
startet, passt den Namen beim nächsten Mal an.

### Welches NAS passt

| Bauart | Abbild | Beispiele |
|---|---|---|
| Intel/AMD (x86-64) | ✓ `amd64` | Synology „+“-Modelle wie DS220+, DS224+, DS423+, DS723+, DS920+, DS923+, DS1522+; die meisten Eigenbau-NAS, Unraid, TrueNAS |
| 64-Bit-ARM | ✓ `arm64` | Synology mit Realtek RTD1296/RTD1619B (etwa DS218, DS220j, DS223, DS423) — sofern Synology dort den Container Manager anbietet, sonst als [Synology-Paket](#synology-ohne-docker-paket-zentrum); Raspberry Pi 4/5 mit 64-Bit-System |
| 32-Bit-ARM (armv7) | ✗ | ältere Einsteigermodelle. Kein Docker-Abbild; das Paket `bobcine-linux-arm` ohne Docker geht |

Welcher Prozessor drinsteckt, steht unter *Systemsteuerung › Info-Center*.
Für das Umwandeln zählt die Rechenleistung: Ein ARM-Modell spielt direkt
ab, was das Gerät kann, kommt beim Umwandeln aber schnell an seine Grenze
(siehe `BOBCINE_MAX_UMWANDLUNGEN` unten).

### Die Ordner: Daten und Medien

- **Daten (`/data`).** Datenbank, Poster, Zwischenspeicher und die
  tägliche Sicherung. In der mitgelieferten Datei ist das der Ordner
  `/volume1/docker/bobcine/daten` — ein gewöhnlicher Ordner, den File
  Station und Hyper Backup sehen. Bobcine macht ihn beim Start selbst für
  den Benutzer aus `PUID`/`PGID` beschreibbar.
- **Medien.** Ein Container sieht vom NAS nur, was bei `volumes` steht —
  am besten links und rechts derselbe Pfad, etwa
  `/volume1/video:/volume1/video:rw`. Das **`:rw`** (lesen und schreiben)
  ist gewollt. Von selbst schreibt Bobcine nichts in die Medienordner — nur,
  wenn du es in der Verwaltung auslöst:
  - **Teile zusammenführen** (`Film a.avi`, `Film b.avi`, `CD1`, `CD2`):
    eine Datei daraus, ohne neu zu rechnen; die Teile wandern in den
    Unterordner `.lumen-teile`.
  - **ISO / DVD / Blu-ray in MKV:** die MKV entsteht daneben, die ISO bzw.
    der Ordner bleibt, wie er ist.
  - **Ältere Formate in MKV umpacken** (AVI, WMV, MPG …): die MKV entsteht
    daneben; das Original wird je nach Wahl gelöscht oder in
    `.lumen-original` aufbewahrt.
  - **Neu kodieren** (Umwandlungs-Helfer): die neue MKV entsteht daneben;
    das Original kommt 14 Tage in `.bobcine-papierkorb` oder bleibt als
    zweite Fassung.
- **Zugriffszeiten (`noatime`).** Jede Datei trägt eine Zugriffszeit: wann
  sie zuletzt gelesen wurde. Wer an die Medienfreigabe kommt, könnte daraus
  ablesen, welcher Film wann lief. Bobcine öffnet Mediendateien unter Linux
  darum ohne diese Spur (`O_NOATIME`) — das erlaubt Linux aber nur, wenn
  die Datei dem Benutzer aus `PUID` gehört, und FFmpeg (Umwandeln,
  Umpacken) liest die Dateien ohnehin selbst. Sicher ist es erst, wenn der
  Medienordner mit `noatime` eingehängt ist. Auf einem Synology stellst du im
  Speicher-Manager in den Einstellungen des Volumes die Aufzeichnung der
  Dateizugriffszeit auf *Nie*. Unter Linux in `/etc/fstab` bei der
  Medienplatte `noatime` statt `relatime` eintragen. Ein Bind-Mount in der
  `docker-compose.yml` kann das nicht selbst einstellen.

**Schon eine Installation mit `lumen-daten:/data`?** Ältere Fassungen der
`docker-compose.yml` legten die Daten in ein benanntes Volume. Das läuft
weiter, auch mit allen Updates — **behalte dann einfach deine bisherige
Datei**. Ersetzt du sie durch die neue, sieht Bobcine einen leeren
Datenordner und beginnt von vorn (die alten Daten sind dann nicht weg,
nur nicht eingehängt). Umziehen geht so: siehe
[Sichern und Wiederherstellen](#vom-volume-in-einen-ordner-umziehen).

### Benutzer: PUID und PGID

Bobcine läuft im Container nie als root, sondern als der Benutzer, den
`PUID` (Benutzernummer) und `PGID` (Gruppennummer) nennen. Dieser Benutzer
muss die Medienordner lesen dürfen — und, fürs Zusammenführen von Teilen,
auch schreiben.

**Auf einem Synology** hat der erste selbst angelegte Benutzer meist
`1026`, der nächste `1027` usw.; die Gruppe `users` ist `100`. Darum steht
in der mitgelieferten Datei `PUID=1026` und `PGID=100`.

- **Rechte prüfen (ohne SSH):** *Systemsteuerung › Freigegebener Ordner ›
  video › Bearbeiten › Berechtigungen*. Der Benutzer, dessen Nummer du
  einträgst, braucht dort *Lesen/Schreiben*.
- **Nummer herausfinden (ohne SSH):** *Systemsteuerung › Aufgabenplaner ›
  Erstellen › Geplante Aufgabe › Benutzerdefiniertes Skript*, Benutzer
  root, Skript `id DEIN_NAS_BENUTZER > /volume1/docker/bobcine/id.txt`.
  Einmal ausführen, `id.txt` in der File Station öffnen
  (`uid=1026(…) gid=100(users)`), dann Aufgabe und Datei löschen. Mit SSH:
  `id DEIN_NAS_BENUTZER`.

**Was passiert, wenn es nicht stimmt:** Der Datenordner ist kein Problem —
Bobcine passt ihn beim Start an. Die Medien aber nicht: Darf der Benutzer
einen Ordner nicht lesen, sagt Bobcine das beim „Durchsuchen", und eine
Bibliothek dort bleibt leer. Fehlt nur das Schreibrecht, läuft alles
ausser dem Zusammenführen von Teilen („Bobcine darf in diesen Ordner nicht
schreiben"). Nummern ändern und das Projekt neu *Erstellen* genügt.

### Updates per Knopfdruck

Im Container kann sich Bobcine nicht selbst ersetzen — das Abbild wird als
Ganzes getauscht. Das übernimmt ein kleiner Begleiter, der
**Aktualisierer** ([Watchtower](https://github.com/nicholas-fedor/watchtower)
in der gepflegten Fassung von Nick Fedor). Ist er eingerichtet, zeigt die
Verwaltung unter *Updates* den Knopf **Jetzt aktualisieren**, und „Von
selbst aktualisieren" geht auch im Container.

Was beim Drücken passiert: Bobcine fragt nach, falls gerade jemand schaut,
und will deine PIN oder dein Passwort noch einmal. Dann schreibt es die
Datenbank sauber auf die Platte, trägt das Update ins Protokoll ein und
sagt dem Aktualisierer „jetzt". Der holt das neue Abbild, stoppt Bobcine
(30 Sekunden Zeit zum sauberen Herunterfahren), startet es mit dem neuen
Abbild und löscht das alte. Die Seite zeigt solange „Wird aktualisiert" und
meldet sich, sobald die neue Fassung läuft. Nachts im Zeitfenster
(Verwaltung › Updates › *Von selbst aktualisieren*) läuft es genauso —
aber nur, wenn niemand schaut.

**Sicherheit:** Nur der Aktualisierer bekommt Zugriff auf Docker
(`/var/run/docker.sock`), Bobcine nicht. Er hört nur auf `127.0.0.1:8080`
des NAS selbst (andere Geräte erreichen ihn nicht) und nimmt nur Anfragen
mit dem geheimen Token an. Bobcine kann ihm damit genau eines sagen: „aktualisiere jetzt".
Er tauscht nur Container mit dem Label
`com.centurylinklabs.watchtower.enable=true` — also nur Bobcine. Das Token
steht in keiner Antwort, keinem Protokoll und keiner Fehlermeldung; die
Adresse lässt sich nur in der `docker-compose.yml` festlegen, nicht in der
Oberfläche.

In der `docker-compose.yml` dieses Repositorys sind die Zeilen beim Dienst
`bobcine` schon drin; der Aktualisierer selbst steht auskommentiert darunter,
weil er Zugriff auf Docker bekommt — einschalten soll ihn jeder bewusst.
Wer ihn will (oder eine ältere Datei hat), geht so vor:

**1. Das Token anlegen** — eine Zeile in der Datei `.env` neben der
`docker-compose.yml`. Ohne SSH: *Systemsteuerung › Aufgabenplaner ›
Erstellen › Geplante Aufgabe › Benutzerdefiniertes Skript*, Benutzer
**root**, unter *Aufgabeneinstellungen* dieses Skript:

```sh
grep -qs BOBCINE_AKTUALISIERER_TOKEN /volume1/docker/bobcine/.env || \
  echo "BOBCINE_AKTUALISIERER_TOKEN=$(openssl rand -hex 32)" >> /volume1/docker/bobcine/.env
```

Bei einer Installation aus der Zeit, als Bobcine Bobine (oder Lumen) hiess,
liegt alles unter `/volume1/docker/bobine` (bzw. `/volume1/docker/lumen`)
und der Dienst heisst `bobine` (bzw. `lumen`) — dort die Pfade und Namen
entsprechend nehmen.

Speichern, die Aufgabe markieren, *Ausführen* — danach kann sie wieder
weg. Per SSH ist es derselbe Befehl. Es geht auch jede andere zufällige
Zeichenfolge aus 64 Buchstaben und Ziffern. Wer keine `.env` mag, schreibt
das Token an beiden Stellen unten direkt statt `${BOBCINE_AKTUALISIERER_TOKEN:-}`
hin.

**2. Die `docker-compose.yml` ergänzen:** *Container Manager › Projekt ›
bobcine*, *Stoppen*, dann *YAML-Konfiguration* bearbeiten. Beim Dienst
`bobcine` dazu (`labels` auf derselben Höhe wie `restart`, die zwei Zeilen
unter `environment`):

```yaml
    labels:
      - com.centurylinklabs.watchtower.enable=true
    environment:
      # … was schon da ist, und dazu:
      - BOBCINE_AKTUALISIERER_URL=http://127.0.0.1:8080
      - BOBCINE_AKTUALISIERER_TOKEN=${BOBCINE_AKTUALISIERER_TOKEN:-}
```

Und unter `services:` einen zweiten Dienst, auf derselben Höhe wie
`bobcine:` (zwei Leerzeichen eingerückt):

```yaml
  bobcine-aktualisierer:
    image: nickfedor/watchtower:1.24.0
    container_name: bobcine-aktualisierer
    restart: unless-stopped
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
    ports:
      - "127.0.0.1:8080:8080"
    command: ["--http-api-update"]   # nur die Update-Schnittstelle (POST /v1/update)
    environment:
      - TZ=Europe/Zurich
      - WATCHTOWER_HTTP_API_TOKEN=${BOBCINE_AKTUALISIERER_TOKEN:-}
      - WATCHTOWER_LABEL_ENABLE=true
      - WATCHTOWER_CLEANUP=true
      - WATCHTOWER_TIMEOUT=30s
      - WATCHTOWER_NO_STARTUP_MESSAGE=true
```

Bobcine läuft im Netz des NAS (`network_mode: host`) und erreicht den
Aktualisierer darum über `127.0.0.1:8080`, nicht über seinen Namen. Die
Zeile `127.0.0.1:8080:8080` gibt den Port nur auf dem NAS selbst frei,
nicht im Heimnetz. Ist 8080 auf dem NAS schon belegt, links eine andere
Zahl nehmen (etwa `127.0.0.1:18080:8080`) und bei Bobcine
`http://127.0.0.1:18080`. Wer Bobcine noch im Bridge-Betrieb mit `ports:`
laufen hat, kann bei `http://bobcine-aktualisierer:8080` (ältere Vorlagen: `http://aktualisierer:8080`) bleiben.

**3. Speichern, dann *Aktion › Erstellen*.** Der Container Manager holt
den Aktualisierer und startet beide. In der Verwaltung unter *Updates*
erscheint der Knopf, sobald es eine neuere Fassung gibt (*Jetzt prüfen*).

Gut zu wissen:

- Von selbst tut der Aktualisierer nichts — mit eingeschalteter
  HTTP-Schnittstelle sind seine eigenen Zeitpläne aus. Nachts aktualisiert
  Bobcine über sein Zeitfenster, weil nur Bobcine weiss, ob gerade jemand
  schaut. (Wer trotzdem einen festen Zeitplan will:
  `WATCHTOWER_HTTP_API_PERIODIC_POLLS=true` und
  `WATCHTOWER_SCHEDULE=0 0 4 * * *` — dann aber ohne Rücksicht auf
  laufende Wiedergaben.)
- Die Fassung des Aktualisierers ist fest (`1.24.0`). Ab und zu eine
  neuere eintragen und *Erstellen* — er aktualisiert sich nicht selbst.
- Der Synology meldet beim Update womöglich, der Container „bobcine" sei
  unerwartet gestoppt worden. Das ist der Aktualisierer und harmlos.
- Klappt es nicht, sagt die Seite warum: *Token abgelehnt* (die beiden
  Token-Zeilen müssen denselben Wert bekommen — steht die `.env` am
  richtigen Ort?), *nicht erreichbar* (läuft `bobcine-aktualisierer` im
  selben Projekt, mit `127.0.0.1:8080:8080` bei `ports`?), *kein neueres Abbild* (es wird nach einer
  Veröffentlichung noch ein paar Minuten gebaut). Näheres steht im
  Protokoll des Containers `bobcine-aktualisierer`.
- Weil das Abbild öffentlich ist, braucht der Aktualisierer keine
  Zugangsdaten. Nur wer ein eigenes, privates Abbild nutzt, trägt dort
  `REPO_USER` (GitHub-Name) und `REPO_PASS` (Token mit `read:packages`) ein.

Ohne Aktualisierer bleibt es beim Weg oben: *Projekt › bobcine › Aktion ›
Erstellen* (mit `pull_policy: always`) oder per SSH
`sudo docker compose pull && sudo docker compose up -d`.

#### Abbilder prüfen (Signatur)

Jedes Abbild ist mit [cosign](https://docs.sigstore.dev/) signiert — ohne
eigenen Schlüssel: GitHub bestätigt, dass genau der Ablauf
`abbilder.yml` in diesem Repository das Abbild gebaut hat, und die
Signatur steht im öffentlichen Transparenzprotokoll von Sigstore. Das gilt
für `bobcine` und `bobcine-relay` (bis v0.1.66 auch für die alten Namen
`bobine`, `lumen-media`, `bobine-relay` und `lumen-media-relay`; Abbilder
vor der Einführung der Signatur sind nicht signiert).

Der Aktualisierer (Watchtower) kann Signaturen **nicht** prüfen — er
zieht, was unter dem Tag liegt (Stand Dezember 2026, auch in der
gepflegten Fassung von nickfedor). Wer sichergehen will, prüft selbst,
etwa vor dem ersten Start oder nach einem Update, mit cosign 3:

```sh
cosign verify ghcr.io/ada462790-beep/bobcine:latest \
  --certificate-identity-regexp '^https://github\.com/ada462790-beep/[^/]+/\.github/workflows/abbilder\.yml@refs/(tags/v[0-9.]+|heads/main)$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Meldet cosign `The following checks were performed …` und endet ohne
Fehler, ist das Abbild echt. Für den Vermittler `bobcine-relay` statt `bobcine`.
Wer nur geprüfte Abbilder laufen lassen will, schaltet den Aktualisierer
nicht ein, prüft wie oben und trägt den Digest fest ein
(`image: ghcr.io/ada462790-beep/bobcine@sha256:…`, den Digest nennt
`cosign verify` in seiner Ausgabe unter `docker-manifest-digest`).

### Ohne Docker

Lade das Paket für deine Plattform herunter, pack es aus und starte:

```bash
tar xzf bobcine-linux-amd64.tar.gz
cd bobcine-linux-amd64 && ./bobcine
```

Dann **von einem anderen Gerät im Heimnetz** `http://<adresse-des-rechners>:8097`
öffnen und dich als Besitzer anlegen. Vom Rechner selbst aus (`localhost`)
lehnt Bobcine das Einrichten ab, weil dort auch ein Reverse-Proxy sitzen
könnte, der Anfragen aus dem Internet weiterreicht. Wer trotzdem am selben
Rechner einrichten und schauen will, startet mit
`BOBCINE_HEIMNETZ=192.168.1.0/24,127.0.0.1,::1` (das eigene Heimnetz einsetzen).

Mehr braucht es nicht: eine Datei, keine Installation. Unter Linux läuft
sie ab glibc 2.34 (Debian 12, Ubuntu 22.04 oder neuer); auf älteren
Systemen nimmt man den Container. Nur
**FFmpeg** muss auf dem Rechner sein — ohne läuft Bobcine auch, kann dann aber
nur Dateien ausliefern, die das Gerät ohnehin abspielen kann. Pakete gibt
es für Linux (amd64, arm64, arm), macOS (Apple Silicon, Intel) und Windows.

Jede Einstellung geht als Schalter oder als Umgebungsvariable — siehe
[Einstellungen](#einstellungen-umgebungsvariablen).

**Aktuell bleiben:** In der Verwaltung unter „Updates" sieht Bobcine täglich
nach, ob es eine neue Fassung gibt, und setzt sie auf Knopfdruck oder von
selbst in einem Zeitfenster (etwa 03:00–05:00) ein — aber nie, während
jemand schaut. Eingesetzt wird nur, was mit dem Schlüssel der
Veröffentlichung unterschrieben ist: `pruefsummen.txt` samt der Fassung,
für die sie gilt. Vorher startet Bobcine die neue Datei einmal zur Probe;
läuft sie auf diesem Rechner nicht, bleibt es bei der alten. Gibt die neue
Fassung beim ersten Start auf, legt sie die vorige (`bobcine.alt`) wieder
hin und startet diese; der Grund steht dann unter „Updates". Gefragt
werden die [Veröffentlichungen](https://github.com/ada462790-beep/Bobcine/releases) dieses Repositorys
(ein anderes stellt `BOBCINE_UPDATE_REPO` ein; ist das öffentliche
Release-Repository `ada462790-beep/bobcine-releases` eingerichtet, kommt es
zuerst dran). Ein GitHub-Token braucht es dafür
nicht. *Optional*, nur falls die Updates aus einem privaten Repository
kommen sollen: ein Token, das die Veröffentlichungen lesen darf (klassisch
mit Bereich `repo`, oder fein-granular mit Lesezugriff auf *Contents*), in
der Verwaltung eintragen oder `BOBCINE_GITHUB_TOKEN` setzen. Im Container setzt
Bobcine nichts selbst ein: dort holt der Aktualisierer das neue Abbild (siehe
[Updates per Knopfdruck](#updates-per-knopfdruck)).

Im Paket liegt neben `bobcine` noch `bobcine-relay` — der gehört nicht hierhin,
sondern auf eine Maschine mit öffentlicher Adresse. Siehe „Von unterwegs
schauen" weiter unten.

### Synology ohne Docker (Paket-Zentrum)

Bobcine gibt es auch als DSM-Paket (SPK) für **DSM 7.2 und neuer** — ohne
Container Manager, installiert und aktualisiert im Paket-Zentrum. Zwei
Dateien je Veröffentlichung: `bobcine-vX-synology-x86_64.spk` für
Intel/AMD (die „+"-Modelle) und `bobcine-vX-synology-aarch64.spk` für
64-Bit-ARM (Realtek RTD1296/RTD1619B, etwa DS218, DS220j, DS223, DS124).
Hintergründe, Grenzen und die Antworten auf Issue #1:
[docs/synology-paket.md](docs/synology-paket.md).

**Installieren**

1. *Paket-Zentrum › Einstellungen › Paketquellen › Hinzufügen*: Name
   `SynoCommunity`, Ort `https://packages.synocommunity.com`. Dann unter
   *Community* das Paket **FFmpeg 8** installieren (Bobcine braucht es zum
   Umwandeln; das Paket-Zentrum verlangt es als Abhängigkeit).
2. Das passende SPK von der
   [Veröffentlichung](https://github.com/ada462790-beep/Bobcine/releases/latest)
   herunterladen (*Systemsteuerung › Info-Center* zeigt den Prozessor).
3. *Paket-Zentrum › Manuelle Installation › Durchsuchen* → SPK wählen →
   Lizenz bestätigen. DSM fragt nach, weil das Paket nicht von Synology
   stammt — mit *Ja* bestätigen.
4. **Medienordner freigeben:** *Systemsteuerung › Freigegebener Ordner*,
   den Ordner mit den Filmen wählen › *Bearbeiten › Berechtigungen*, oben
   im Auswahlfeld **Systeminterner Benutzer**, bei **bobcine** *Lesen*
   anhaken (*Lesen/Schreiben*, wenn Bobcine Filme zusammenführen oder ISOs
   in MKV umwandeln soll). Für jeden Medienordner wiederholen.
5. Bobcine im Hauptmenü öffnen (oder `http://NAS-Adresse:8097`), Besitzer
   anlegen, Bibliothek hinzufügen: Der Ordnerwähler zeigt `/volume1` (und
   weitere Volumes); gesperrte Ordner sind die ohne Leserecht aus Schritt 4.

**Update:** Unter *Verwaltung › Updates* meldet Bobcine eine neue Fassung
und verlinkt das passende SPK. Das SPK über *Manuelle Installation* darüber
installieren — Daten und Einstellungen bleiben. Im Paket ersetzt sich
Bobcine nie selbst; „Von selbst aktualisieren" ist dort darum aus.

**Deinstallieren** löscht mit dem Paket auch dessen Datenordner
(`/var/packages/bobcine/var/daten`: Datenbank, Profile, Gesehen-Stand,
Sicherungen). Die Filme bleiben. Für ein Update also nie deinstallieren.

**Grenzen:** Hardware-Transkodierung (`/dev/dri`) gibt DSM einem Drittpaket
nicht von selbst — Bobcine wandelt dann mit der CPU um. Wie man den
Paketbenutzer per SSH in die Gruppe `videodriver` aufnimmt, steht in
[docs/synology-paket.md](docs/synology-paket.md#grenzen). Wer
Hardware-Beschleunigung ohne Basteln will, bleibt beim Container (siehe
[Hardware-Beschleunigung](#hardware-beschleunigung)). Eigene Einstellungen
(`BOBCINE_…`) kommen in die Datei `/var/packages/bobcine/var/umgebung`.

### Selbst bauen

```bash
cd server && make        # baut ./bobcine für diesen Rechner
make test                # alle Tests
make release             # für alle Plattformen (braucht Zig, s. Makefile)
```

---

## Bobcine für Windows

Bobcine gibt es auch als eigenes Programm für Windows 10 und 11 (64 Bit) —
mit Eintrag im Startmenü, Symbol auf dem Desktop und in der Taskleiste.
Darin läuft die Oberfläche deines Servers, so wie im Browser, nur in einem
eigenen Fenster:

- **Mehrere Server:** Beim ersten Start gibst du die Adresse ein, etwa
  `192.168.1.10:8097` (ohne Anschluss nimmt Bobcine 8097). Bobcine prüft, ob
  dort ein Bobcine-Server antwortet, und zeigt seinen Namen. Weitere Server
  kommen dazu wie in Emby; wechseln mit **Strg+Umschalt+S**, über
  „Server wechseln" (bei „Wer schaut?" und unter *Ich*) oder im
  Fenstermenü (Alt+Leertaste). Angemeldet bleibst du auf jedem Server.
- **Eigener Player (mpv):** Filme und Folgen spielt die App selbst, mit
  [mpv](https://mpv.io) — die Originaldatei direkt vom Server, ohne dass
  das NAS umwandeln muss: MKV, HEVC und AV1 (auch 10 Bit, 4K, HDR), Ton in
  AC3, E-AC3, DTS und TrueHD, Untertitel in PGS und ASS (mit Stil). Die
  Bedienung bleibt die gewohnte der Web-App — Zeitleiste mit
  Vorschaubildern, ±10 s, Ton, Untertitel, Kapitel, Vorspann überspringen,
  nächste Folge mit Countdown, Vollbild (Doppelklick, F, F11), Esc zurück.
  Den Ton spielt dabei **Bobcine.exe selbst**: Im Lautstärkemixer und in
  Mischprogrammen wie Logi MIXLINE heisst er „Bobcine". Im Zahnrad wählst du
  das Ausgabegerät. Unterwegs, wenn der Server die Bandbreite begrenzt,
  spielt mpv die umgewandelte Fassung (HLS). Fortschritt und „gesehen"
  gehen wie im Browser an den Server.
- **Downloads für unterwegs:** „Herunterladen" auf der Seite eines Films,
  bei einer Folge oder für eine ganze Staffel, als Originaldatei oder in
  kleinerer Qualität (wenn der Server sie vorbereiten kann). Die Seite
  *Downloads* zeigt Fortschritt und freien Platz; anhalten, fortsetzen und
  löschen geht dort. Geladen wird, solange Bobcine offen und das Profil
  angemeldet ist; nach einem Abbruch oder Neustart geht es an derselben
  Stelle weiter. Antwortet der Server nicht, stehen die Downloads des zuletzt
  angemeldeten Profils auf der Startseite der App und laufen mit mpv; die
  Stelle geht an den Server, sobald er wieder da ist. Es gelten die Regeln
  des Servers: Wer nicht herunterladen darf, kann es auch hier nicht, und mit
  einer Bildschirmzeit läuft ohne Server nichts. Die Dateien liegen unter
  `%LOCALAPPDATA%\Bobcine\Downloads` oder in einem Ordner deiner Wahl. Sie
  sind nicht verschlüsselt: Wer dasselbe Windows-Konto benutzt, kann sie im
  Explorer öffnen.
- **Vollbild:** F11 (oder Alt+Eingabe) für das ganze Fenster; der
  Vollbild-Knopf im Player füllt den ganzen Bildschirm.
- **Medientasten und Mediensteuerung von Windows:** Abspielen/Pause,
  Weiter, Zurück und Stopp auf der Tastatur. Titel, Folge, Poster und
  Abspielstand erscheinen im Medien-Overlay von Windows (Lautstärketasten,
  Schnelleinstellungen) und auf dem Sperrbildschirm; die Knöpfe dort
  steuern den Player — im eigenen Player (mpv) wie im Browser-Player.
- **Hardware-Beschleunigung und HDR (eigener Player):** mpv dekodiert über
  die Grafikkarte (D3D11VA, NVDEC), wo es sicher geht, sonst in Software.
  Ist HDR in Windows an, kommt ein HDR-Film als HDR auf den Bildschirm;
  sonst bildet mpv ihn sauber auf SDR ab. Unter *Ich › Wiedergabe* lässt
  sich die Hardware-Beschleunigung für diesen Computer ausschalten, falls
  ein Grafiktreiber Probleme macht.
- **Tonausgabe (Trailer, Browser-Player):** Unter *Ich › Wiedergabe* wählst
  du, über welches Gerät der Ton kommt — Systemstandard oder ein bestimmter
  Lautsprecher, Kopfhörer oder ein virtuelles Gerät. Das hilft, wenn ein
  Audio-Mischprogramm (etwa Logi MIXLINE) den Ton der App sonst nicht
  bekommt: Den spielt nämlich WebView2 (`msedgewebview2.exe`), nicht
  Bobcine selbst. Die Wahl gilt für diesen Computer. Damit die Geräte
  erscheinen, erlaubt die App dem Server still die Geräteliste (nie eine
  Aufnahme) und behandelt gemerkte Server über `http://` als sicheren
  Ursprung; ein neu hinzugefügter Server braucht dafür einen Neustart der
  App.
- **Links zu IMDb, TMDb und Co.** gehen im Standardbrowser auf.
- **Updates:** Höchstens einmal am Tag fragt Bobcine bei GitHub nach einer
  neuen Fassung und bietet sie unten rechts an. Geladen wird nur auf
  Knopfdruck; vor dem Start prüft Bobcine Unterschrift und Prüfsumme wie
  beim Server-Update. Wer möchte, schaltet auf der Startseite der App
  (Serverauswahl, Strg+Umschalt+S) **Updates automatisch installieren**
  ein (Standard: aus): Dann lädt und prüft Bobcine neue Fassungen selbst und
  installiert sie still, wenn du Bobcine beendest — nie mitten in einem Film.

**Herunterladen:** `Bobcine-Setup-<Fassung>-windows-x64.exe` unter
[Releases](https://github.com/ada462790-beep/Bobcine/releases/latest).
Der Installer braucht keine Administratorrechte (er installiert nur für
dich nach `%LOCALAPPDATA%\Programs\Bobcine`). Fehlt die
WebView2-Laufzeit von Microsoft — auf Windows 11 ist sie immer da, auf
Windows 10 fast immer —, holt er sie nach.

**Windows warnt beim ersten Start („Der Computer wurde durch Windows
geschützt").** Das liegt daran, dass der Installer nicht mit einem
gekauften Code-Signatur-Zertifikat unterschrieben ist — nicht an Bobcine.
Klicke auf **Weitere Informationen › Trotzdem ausführen**. Wer sichergehen
will, vergleicht vorher die Prüfsumme mit `pruefsummen.txt` derselben
Veröffentlichung (`Get-FileHash Bobcine-Setup-….exe` in PowerShell).

Entfernen geht unter *Einstellungen › Apps*. Dabei fragt Bobcine, ob auch die
Serverliste, die Anmeldungen und die Downloads weg sollen
(`%APPDATA%\Bobcine`, `%LOCALAPPDATA%\Bobcine`). Downloads in einem selbst
gewählten Ordner bleiben liegen.

Gebaut wird die App mit Go und WebView2, dem Chromium, das in Windows
steckt — kein eigener Browser, kein Electron. Dazu kommt `libmpv-2.dll`
(mpv mit FFmpeg, GPL-3.0-or-later, selbst gebaut aus festen Fassungen in
[`desktop/windows/mpv/bau/`](desktop/windows/mpv/bau/), Quellen an jeder
Veröffentlichung, siehe [DRITTSOFTWARE.md](DRITTSOFTWARE.md)); damit ist
der Installer rund 20 MB gross. Fehlt die DLL, spielt Bobcine im Player der Web-App.
Der Quelltext liegt in [`desktop/windows/`](desktop/windows/).

---

## Funktionen

<!--
  FUNKTIONEN — hier ergänzen.
  Jede Funktion ein Absatz, der mit **Name.** beginnt. Nur beschreiben,
  was im Stand von main wirklich drin ist; Geplantes gehört unter
  „Noch offen" ganz unten.
-->

**Mediathek.** Liest deine Ordner ein und versteht, wie Dateien in echten
Sammlungen heissen: `Die.Bucht.2019.German.1080p.BluRay.x264-GRUPPE.mkv` wird
zum Film „Die Bucht" von 2019. Staffelordner, Doppelfolgen, Mehrteiler,
Director's Cut, 4K und HDR erkennt es mit. Was es nicht sicher zuordnen kann,
meldet es als „nicht erkannt", statt still den falschen Film einzutragen.

**Fassungen und Qualität.** Liegt derselbe Film mehrfach vor — etwa als
MKV in 1080p und als alte AVI —, ist das ein Titel, nicht zwei. „Ansehen"
spielt gleich los: mit der Fassung, die die Verwaltung am Computer als
Standard festgelegt hat. Ist keine festgelegt, nimmt Bobcine eine, die das
Gerät ohne Umwandeln abspielen kann (etwa H.264 statt HEVC für einen
Browser, der kein HEVC kann), sonst die mit der höchsten Auflösung. Eine
andere Fassung wählt jedes Profil selbst im Player unter dem Zahnrad
(Qualität), wie bei YouTube — dafür braucht es keine Verwaltung.

**Filme in Teilen.** `Film a.avi`, `Film b.avi`, `Film c.avi` (mit oder
ohne Jahr im Namen, sobald mindestens zwei Teile im selben Ordner liegen)
oder `CD1`, `CD2` erkennt Bobcine als einen Film. In der Verwaltung lassen sich die
Teile zu einer Datei zusammenführen — ohne neu zu rechnen, die Teile
wandern in den Unterordner `.lumen-teile`. Dafür sind die Medienordner
mit `:rw` eingehängt.

**Lokale Metadaten.** NFO-Dateien (Kodi, Emby, Jellyfin, tinyMediaManager)
und Bilder neben den Dateien (`poster.jpg`, `fanart.jpg`, `logo.png`,
`landscape.jpg`, Staffelposter, Folgenbilder auch in `metadata/`)
übernimmt Bobcine mit; was du dort gepflegt hast, geht beim Umzug nicht
verloren. Aus der NFO kommen auch Besetzung (mit Bildern aus `.actors/`),
Regie, Drehbuch, Studio, Land, Schlagworte, Tagline und die Altersfreigabe
in jeder Emby-Schreibweise (`DE-16`, `CH-12`, `FSK 16`, `PG-13` …); eine
Sammlung aus `<set>` wird zur Filmreihe mit ihrem Namen aus Emby.
**Ohne TMDb-Schlüssel** gilt ein Titel mit vollständiger NFO (Titel,
Inhalt, Jahr) als erkannt; Kennungen aus NFO und Namen werden trotzdem
gespeichert, und kommt später ein Schlüssel dazu, holt Bobcine diese Titel
einmal nach. Extras (Ordner `trailers/`, `featurettes/`, `behind the
scenes/`, `deleted scenes/`, `interviews/`, `scenes/`, `shorts/`, `clips/`,
`extras/`, `other/` oder Endungen wie `-trailer`, `-featurette`, `-clip`)
werden nie zu Filmen; die Titelseite bietet sie unter „Extras" zum
Abspielen an. Die Verwaltung kann jeden Titel auch von Hand bearbeiten —
was du änderst, bleibt gesperrt und wird nicht mehr überschrieben.

**Zuordnen: Welcher Film ist das?** Bobcine sucht bei TMDb mit dem Titel und
Jahr aus dem Datei- oder Ordnernamen. Bringt das nichts Sicheres, versucht
es weitere Schreibweisen: ohne Fassungswörter („Director's Cut",
„Extended", „Kinofassung", „3D", „IMAX" …), „Herr der Ringe, Der"
umgestellt, „&" als „und"/„and", römische Zahlen als Ziffern und
umgekehrt („Teil II" / „Teil 2"), ohne Satzzeichen, „oe" als „ö" und
umgekehrt, die englischen Titel und die Alternativtitel von TMDb, das Jahr
eins daneben. Genommen wird ein Treffer nur, wenn Titel und Jahr gut genug
passen und kein zweiter gleich gut ist — lieber „nicht erkannt" als der
falsche Film. Ist TMDb gerade nicht erreichbar, bleibt der Titel
„ausstehend" und kommt beim nächsten Durchgang wieder dran.

Am sichersten ist eine **Kennung im Namen** — dann sucht Bobcine gar nicht.
Diese Schreibweisen (von Radarr, Sonarr, Jellyfin und Emby) versteht es,
im Dateinamen oder im Ordner des Films bzw. der Serie:

| Schreibweise | Beispiel |
|---|---|
| IMDb | `The Matrix (1999) {imdb-tt0133093}` oder `[imdbid-tt0133093]` |
| TMDb | `The Matrix (1999) {tmdb-603}` oder `[tmdbid-603]` |
| TheTVDB (Serien) | `Breaking Bad (2008) {tvdb-81189}` oder `[tvdbid-81189]` |
| IMDb frei im Namen | `Matrix.1999.tt0133093.German.1080p.mkv` |

Die Kennung gehört bei Serien an den Serienordner, nicht an die Folgen.
Auch NFO-Dateien mit Kennung gelten (`<uniqueid type="imdb|tmdb|tvdb">`,
`<imdbid>`, `<tmdbid>`, `<tvdbid>`, `<id>` oder eine IMDb-/TMDb-Adresse in
der Datei) — so, wie Emby sie mit eingeschaltetem NFO-Speicher als
`movie.nfo`, `<Dateiname>.nfo` oder `tvshow.nfo` schreibt. Vorrang hat,
was von Hand zugewiesen ist, dann die NFO, dann die Kennung im Namen, dann
die Suche.

**Nicht erkannt? Von Hand zuweisen.** Unter Verwaltung › Aufräumen stehen
alle Filme und Serien, die nicht erkannt sind oder noch warten — mit
Pfad, dem Titel und Jahr, nach denen gesucht wurde, und dem Grund (keine
Treffer, zu unsicher, zwei gleich gute, TMDb nicht erreichbar). Dazu, was
der letzte Durchlauf mit Absicht ausgelassen hat: Dateien, die wie ein
Trailer oder Sample heissen, Extras-Ordner, ISO-Abbilder und andere
Endungen, die Bobcine nicht abspielt, und Unlesbares. „Suchen" sucht frei
bei TMDb, „ID eingeben" nimmt eine Kennung oder einen Link:

- IMDb: `tt0133093` oder `https://www.imdb.com/title/tt0133093/`
- TMDb: `603` (Film oder Serie, je nach Titel),
  `https://www.themoviedb.org/movie/603-the-matrix`,
  `https://www.themoviedb.org/tv/1399-game-of-thrones?language=de`
- TheTVDB: `tvdb:121361`, `https://thetvdb.com/?tab=series&id=121361`,
  `https://thetvdb.com/dereferrer/series/121361`. Ein Link mit Namen
  statt Nummer (`thetvdb.com/series/game-of-thrones`) genügt nicht — die
  Nummer steht auf der Seite der Serie unter „TheTVDB.com Series ID".

IMDb- und TheTVDB-Kennungen löst Bobcine über TMDb auf; einen eigenen
TheTVDB-Schlüssel braucht es nicht. Vor dem Zuweisen zeigt Bobcine den
Eintrag mit Titel, Jahr und Poster; nach „Nehmen" gilt der Titel als von
Hand zugewiesen, kein Durchlauf ändert das mehr, Metadaten, Bilder und bei
Serien alle Folgen kommen neu. Dasselbe geht auf jeder Titelseite unter
Verwaltung › „Anderen Titel zuweisen".

**Beschreibungen, Poster und Noten** holt es von TMDb; die IMDb-Note und
den Rotten-Tomatoes-Wert über OMDb. Das richtest du einmal ein, dann gilt
es für alle — niemand im Haushalt braucht ein eigenes Konto. Die
Altersfreigabe richtet sich nach der Region, die du einstellst. Auf jeder
Titelseite führen Links zu IMDb, TheMovieDb, TheTVDB und Trakt.

**Abspielen.** Kann das Gerät die Datei direkt, bekommt es sie direkt: keine
Last, volle Bildqualität. Sonst wandelt Bobcine um — und zwar so, dass Springen
funktioniert: die Abspielliste steht vollständig da, bevor eine Sekunde
gerechnet ist, und FFmpeg setzt genau dort an, wo du hinspringst.

**Ton und Untertitel** wählt man im Player: jede Tonspur der Datei,
Untertitel eingebettet oder als `.srt` daneben (`Film.de.srt`,
`Film.en.forced.srt`). Die Sprache merkt sich Bobcine pro Konto. Den
**Vorspann** überspringt ein Knopf — aus den Kapiteln der Datei, weil
jemand ihn markiert hat, oder weil Bobcine ihn selbst erkannt hat (siehe
[Vorspann und Abspann erkennen](#vorspann-und-abspann-erkennen)) —, und im
Abspann steht schon da, was als Nächstes kommt. Hat die Datei **Kapitel**,
stehen sie als Marken auf der Zeitleiste und im Menü „Kapitel" zum Springen.

**Suchen** geht nach Titel, Schauspieler, Genre und Jahr, auch zusammen:
„Filme mit Tom Hanks aus den 90ern", „Komödie 2019". Filmreihen, eigene
Sammlungen und Folgen (nach ihrem Titel) findet sie mit.

Im Browser geht es ohne Fremdbibliothek: Bobcine fragt, was der Browser kann,
und schickt genau das. Auch einem Browser ohne H.264 — manche Linux-Ausgaben
lassen die lizenzpflichtigen Decoder weg — liefert es ein Bild, nämlich VP9.

**Für jede Person.** Eigene Merkliste, eigene Bewertungen, eigener Stand im
Film. Merkliste, **Gesehen** und eigene Listen liegen unter einem Reiter
(Merkliste | Gesehen | Listen); „Gesehen" zeigt, was du fertig geschaut
hast — nur dir. Einladen geht mit einem Link, der sieben Tage gilt und nur
einmal. Kinderprofile sehen nur, was altersfrei ist und ausdrücklich
geprüft wurde.

**Bewertungen 1 bis 10.** Bewertet wird wie bei IMDb. Unter Ich ›
Bewertungen übernimmt jedes Profil seine Bewertungen aus dem IMDb-Export
(„Your Ratings", CSV) und kann sie mit **TMDb** und **Trakt** abgleichen —
senden, holen oder beides; die neuere Bewertung gewinnt. Angemeldet wird auf
der Seite des Dienstes, Bobcine sieht kein Passwort. Für Trakt braucht der
Server eine eigene App (siehe `BOBCINE_TRAKT_CLIENT_ID` unten), für TMDb den
TMDb-Schlüssel. Kinderprofile verbinden keine Dienste; die Verwaltung sieht
nur, ob ein Profil verbunden ist. Mehr in [DATENSCHUTZ.md](DATENSCHUTZ.md).

**Wünsche mit Titelvorschlägen.** Fehlt ein Film oder eine Serie, wünscht
man ihn sich unter „Wünsche" oder direkt aus der Suche („„X" wünschen").
Beim Tippen erscheinen darunter die passenden Einträge von TMDb — mit
Poster, Jahr und ob Film oder Serie, mit Pfeiltasten und Enter wählbar.
Gewählt wird ein Treffer (dann kennt der Wunsch die TMDb- und die
IMDb-Kennung), oder man wünscht mit Enter bzw. „Nur den Namen wünschen"
nur den Namen. Steht ein Titel schon in einer Bibliothek, die man sehen
darf, heisst es „Schon da — ansehen"; hat ihn jemand schon gewünscht,
„Schon gewünscht" — wer, steht nicht da, und ein zweites Wünschen
schliesst sich dem ersten an, statt einen doppelten Wunsch anzulegen.
Kinderprofile sehen nur Vorschläge, deren Freigabe bei TMDb zu ihrer
Altersgrenze passt (ohne bekannte Freigabe keine). Kommt der Titel später
in die Bibliothek (gleiche TMDb- oder IMDb-Kennung, sonst gleicher Titel
und Jahr), ist der Wunsch von selbst erfüllt: mit „Ansehen" in der
Wunschliste und als Neuigkeit für alle, die ihn sich gewünscht haben —
aber nur für die, die den Titel auch sehen dürfen. Liegt er in einer
Bibliothek, die ein Kind nicht sieht, bleibt sein Wunsch offen. Wer sich
angeschlossen hat, sieht die Notiz der Verwaltung an die erste Person
nicht; wird deren Konto gelöscht, geht der Wunsch an die Person, die sich
zuerst angeschlossen hat.
Die Verwaltung sieht zu jedem Wunsch Poster, Jahr, Art und Verweise auf
IMDb und TMDb. Bobcine fragt TMDb sparsam (Zwischenspeicher, Bremse je
Profil), die Poster laufen über den eigenen Server; der Browser spricht
nie selbst mit TMDb. Ohne TMDb-Schlüssel gibt es keine Vorschläge,
gewünscht wird dann mit dem Namen. Die Apps wünschen weiterhin mit dem
Namen.

**Verwaltung.** Bibliotheken, laufende Wiedergaben (nur die Last, nicht
wer was schaut), Protokoll, Aufräumen (Filme in Teilen, fehlende Dateien,
nicht erkannte Titel, ausgelassene Dateien),
Rechte pro Person oder Gruppe, Updates, tägliche Sicherung. Rechte in der
Verwaltung gibt es in drei Stufen: *keine* (nur schauen), *verwaltet mit*
(Bibliotheken, Konten ohne Verwaltung, Wünsche, Protokoll) und
*Vollzugriff* (alles wie der Besitzer, auch Gruppen, Rechte, Updates und
Sicherungen). Wer was schaut, sieht auch mit Vollzugriff niemand.

Die ganze Verwaltung gibt es **nur am Computer** (Browser oder Mac-App), mit
Absicht: Auf Handy und Tablet bleibt Bobcine zum Schauen, und ein Tipp
daneben ändert dort keine Rechte. Die Handy-Apps haben ab Version 0.1.71
eine kleine Verwaltung unter *Ich*: Zustand des Servers, Update, Mediathek
prüfen, Protokoll und die Wünsche der Familie. Sie öffnet sich immer erst
nach dem Code der Verwaltung (oder, ohne eigene Verwaltungssperre, nach der
PIN des Profils) und kann nichts löschen und keine Konten, Rechte oder
Ordner ändern; der Server lässt vom Handy aus nur diese Anfragen zu, von
Tablet und Fernseher aus gar keine. Wer `#/verwaltung` auf dem Handy öffnet,
bekommt einen Hinweis statt der Seiten. Einladungen lassen sich unter
*Verwaltung › Konten* auch wieder zurückziehen, solange sie niemand
eingelöst hat; der Code für den Fernseher hat 16 Zeichen in Vierergruppen
(Bindestriche und Kleinbuchstaben sind egal, ebenso 0/O und 1/I).

**Bedienung mit Tastatur und Fernbedienung.** Pfeiltasten bewegen den
Fokus zwischen Karten und Knöpfen (auch mit dem Steuerkreuz eines
Fernseher-Browsers), Enter öffnet, Backspace oder die Zurück-Taste führt
eine Seite zurück, F6 springt zwischen Inhalt und Navigation, `/` in die
Suche. Im Player: Leertaste/K, J/L oder ←/→, ↑/↓, F (Vollbild), P (Bild im
Bild), M, N, S, C, Esc. Die Schrift folgt der Textgrösse von Browser und
System; unter *Ich › Darstellung* gibt es zusätzlich „Gross" und „Sehr
gross".

**Apps** für iPhone, iPad, Mac, Apple TV, Android, Android TV und Fire TV
— siehe [unten](#die-apps-bauen-ohne-mac-und-ohne-android-studio).

---

**Schauen.** Weiterschauen wie bei Netflix, auch mit der nächsten Folge
nach einer fertigen; Gesehen für Folge, Staffel oder ganze Serie;
Vorschaubilder beim Spulen; Untertitel suchen und herunterladen
(OpenSubtitles, Schlüssel in der Verwaltung); Downloads für unterwegs, wenn
die Verwaltung sie erlaubt — als Originaldatei oder kleiner (1080p, 720p,
480p, nie grösser als das Original). Kleinere Fassungen bereitet der Server
vor: „Dringend“ sofort, „Hat Zeit“ nachts zwischen 01 und 07 Uhr. Jedes
Profil sieht nur seine eigenen Aufträge; die Verwaltung sieht nur, wie viele
es sind und wie viel Platz sie belegen. Fertige Dateien liegen höchstens
drei Tage bereit und verschwinden, sobald sie abgeholt sind.

**Eigene Sammlungen** („Weihnachtsfilme“, „Marvel in Reihenfolge“) neben
den automatisch erkannten Filmreihen.

**Umzug aus Emby oder Jellyfin.** Jedes Profil holt unter Ich › Umzug seine
eigenen Gesehen-Haken, Fortschritte und Favoriten herüber. Das Passwort
wird nicht gespeichert, und die Verwaltung sieht davon nichts.

Wer die Mediathek verwaltet, kann am Schreibtisch dabei auch **die
Zuordnungen übernehmen** („Zuordnungen (IMDb/TMDb/TVDb) übernehmen" beim
Anmelden; auch über den Knopf unter Aufräumen erreichbar): Was in Emby
mit „Identifizieren" richtiggestellt wurde, gilt dann auch in Bobcine — für
alle Profile. Bobcine findet die Titel über die Dateien, nicht über den
Namen: Emby und Bobcine sehen dieselbe Platte meist unter verschiedenen
Pfaden (`/media/Filme/…` im Emby-Container, `/volume1/video/Filme/…` auf
dem NAS), darum zählt das gemeinsame Ende des Pfads (Dateiname und bis zu
zwei Ordner darüber, bei Serien der Serienordner); ist das mehrdeutig,
entscheidet die Dateigrösse, sonst bleibt der Titel unverändert. Die
Vorschau zeigt, wie viele Zuordnungen neu sind, wie viele schon stimmen,
wie viele in Bobcine von Hand zugewiesen sind (die bleiben, ausser du wählst
„überschreiben") und welche Emby-Titel Bobcine nicht gefunden hat.
Übernommene Titel gelten als von Hand zugewiesen; Bilder und Folgen
kommen danach im Hintergrund. Ins Protokoll kommt nur die Anzahl.

**Kinderprofile.** Beim Einladen wählbar, mit Altersgrenze; Gruppen und
Rechte können Grenzen nie lockerer machen. Wer verwaltet, braucht eine PIN
und hat selbst keine Grenzen. Unter Verwaltung › Konten lässt sich bei
jedem Konto ohne Verwaltung nachträglich ändern, was es darf
(„Bearbeiten": Kinderprofil, Altersgrenze, Bibliotheken, gleichzeitige
Wiedergaben, Herunterladen) — und ein Konto lässt sich dort auch wieder
entfernen. Serien bekommen ihre Altersfreigabe von TMDb wie Filme.

**Bildschirmzeit für Kinderprofile.** Unter Verwaltung › Konten ›
„Bildschirmzeit" bekommt ein Kinderprofil je ein Zeitfenster und eine
Tagesgrenze für Schultage (Montag bis Freitag) und das Wochenende — etwa
„Schultage 07:00–19:30, höchstens 90 Minuten; Wochenende 08:00–20:30,
120 Minuten". Ein Fenster darf über Mitternacht gehen (18:00–02:00); die
Zeit nach Mitternacht zählt dann noch zum Vortag, mit dessen Tagesgrenze —
um Mitternacht gibt es kein zweites Budget. Die Verwaltung sieht ungefähr,
wie viel heute genutzt ist, in Viertelstunden abgerundet („heute genutzt:
ungefähr 45 von 90 Min."), und das als älteren Stand: Die Zahl erneuert
sich erst eine Weile, nachdem das Kind aufgehört hat (oder spätestens nach
einer Stunde). Wer die Liste immer wieder lädt, soll nicht ablesen können,
wann ein Kind zu schauen beginnt oder aufhört. Mit „heute einmalig mehr"
(15, 30 oder 60 Min., mit „Rückgängig") wächst die Tagesgrenze und das
Zeitfenster — ist es schon zu, ab jetzt. Die Verwaltung gibt es nur am
Computer, nicht auf Handy und Tablet.

- Durchgesetzt wird auf dem Server, nicht in den Apps: Ausserhalb der Zeit
  beginnt keine Wiedergabe und kein Download (HTTP 403, Code
  `bildschirmzeit`, mit einem Satz wie „Für heute ist Schluss — morgen ab
  07:00 geht es weiter."). Läuft gerade etwas, endet es nach ein bis zwei
  Minuten Nachfrist; Browser, iPhone, Apple TV und Android zeigen dann die Meldung.
- Gezählt wird nur Video, solange es wirklich läuft, auf die Sekunde: von
  Meldung zu Meldung der Geräte (eine Pause zählt nicht, nach dem Anhalten
  läuft nichts nach). Zwei Geräte gleichzeitig zählen einmal —
  Bildschirmzeit ist Uhrzeit, nicht die Summe der Geräte.
- Viel schneller als in Echtzeit gibt es für ein Kinderprofil mit
  Bildschirmzeit keinen Film: Direktstrom, Browser-Strom und HLS-Segmente
  kommen höchstens doppelt so schnell, wie sie im Mittel laufen (Anlauf:
  ein Viertel der Laufzeit, 20 bis 60 Sekunden) — genug Luft für Szenen
  mit hoher Bitrate. Holt ein Programm trotzdem schneller, als die Uhr
  läuft, zählt die ausgelieferte Filmzeit statt der Uhrzeit.
- Es gilt die Uhr des Servers (Zeitzone aus `TZ`); um Mitternacht beginnt
  ein neuer Tag, ausser mitten in einem Fenster über Mitternacht. Die Uhr
  eines Geräts zählt nie. Lässt sich die Regel nicht lesen, bleibt das
  Profil gesperrt, bis die Verwaltung sie neu speichert.
- Das Kind sieht unter „Ich", wie viel heute noch geht, und beim Schauen
  einen leisen Hinweis bei zehn und bei zwei Minuten.
- Gespeichert wird je Profil nur die Zahl für heute — kein Titel, keine
  Uhrzeit, kein Verlauf. Was in diesen Minuten lief, sieht niemand.
- Was von einem Download läuft, sieht der Server nicht. Darum gibt es mit
  einer Tagesgrenze keine Downloads; mit einem blossen Zeitfenster nur im
  Fenster. Downloads sind für Kinderprofile ohnehin ab Werk aus.

### Vorspann und Abspann erkennen

Folgen einer Staffel teilen sich die Titelmusik. Bobcine hört sich darum im
Hintergrund jede Folge an und sucht, was sie mit ihren Nachbarfolgen
gemeinsam hat — so findet es Vorspann und Abspann auch ohne Kapitel in der
Datei, und auch dann, wenn der Vorspann erst nach einer Szene („Cold Open")
kommt.

So geht es:

- Von jeder Folge liest FFmpeg den Ton der ersten zehn Minuten und der
  letzten fünf (bei kurzen Folgen das erste Drittel und das letzte
  Viertel), in Mono und mit 5512 Hz. Video wird gar nicht erst decodiert.
  Daraus rechnet Bobcine einen kleinen Fingerabdruck — 32 Bit je
  Zehntelsekunde — und vergisst den Ton gleich wieder. Chromaprint braucht es
  dafür nicht (das FFmpeg im Container hat es nicht).
- Jede Folge wird mit bis zu vier Nachbarfolgen derselben Staffel
  verglichen (hat die Staffel zu wenige, mit den nächsten Folgen der
  Serie). Ein gemeinsamer Abschnitt von 15 bis 120 Sekunden am Anfang ist
  ein Vorspann-Kandidat, einer von mindestens 10 Sekunden, der bis kurz vor
  das Ende reicht, ein Abspann-Kandidat.
- Es gewinnt, was die meisten Nachbarn an derselben Stelle wiederfinden.
  Eine Rückblende („Was bisher geschah") teilt eine Folge nur mit der
  einen, aus der sie stammt — das reicht nie. Benutzt wird ein Ergebnis
  nur ab einer Mindestsicherheit; lieber gar kein „Vorspann überspringen"
  als eines, das in die Handlung springt.
- Was gilt, in dieser Reihenfolge: Vorspann von Hand an der Folge
  markiert, Kapitel der Datei, von Hand an der Serie markiert, erkannt.
  Beim Abspann: von Hand an der Folge, Kapitel, dann erkannt. Liegt die
  Erkennung bei einer Folge daneben, markiert man den Vorspann an der Folge
  (`PUT /api/v1/admin/items/{folge}/intro`) oder an der Serie. Wer die
  Verwaltung darf, findet im Player der Web-App unter den Spuren auch
  „Kein Vorspann bei dieser Folge/Serie", „Abspann beginnt hier" und „Kein
  Abspann bei dieser Folge/Serie" (`{"keiner": true}` an `…/intro` oder
  `…/abspann`): „keiner" an der Serie schaltet auch Kapitel und Erkennung
  ab. Die Apps bekommen dann einfach keinen Vorspann oder Abspann.
- Hat eine Folge mehrere Fassungen, gelten Kapitel und Erkanntes der
  Datei, die läuft (`jeDatei` in der Antwort von `/items/{id}`); oben in
  der Antwort stehen wie bisher die Zeiten der ersten Datei.

Die Arbeit läuft wie Vorschaubilder und Untertitel: nacheinander, mit
niedrigster Rechen- und Plattenpriorität, und jede Datei genau einmal —
das Ergebnis steht in der Datenbank und gilt, bis sich die Datei ändert.
Sie wartet, solange irgendetwas abgespielt wird (auch direkt oder im
Browser), und läuft ab Werk nur nachts zwischen 1 und 7 Uhr (Uhr des
Servers). Je Folge sind es auf einem schwachen NAS einige Sekunden bis
wenige Dutzend, vor allem fürs Lesen von der Platte. Ein- und ausschalten,
„Nur nachts (1–7 Uhr)" abwählen und sehen, wie weit sie ist, kann man in
der Verwaltung unter „Umwandeln".

Fehlt eine Datei gerade (Netzlaufwerk nicht eingehängt), überspringt die
Erkennung sie, ohne etwas zu speichern. Lässt sich eine Datei nicht lesen
oder dauert es zu lange, versucht sie es später noch einmal — nach einer
Stunde, nach sechs, nach einem Tag, danach wöchentlich. Im Protokoll steht
je Durchgang höchstens eine Zeile mit den Zahlen, ohne Dateinamen.

Grenzen:

- Es braucht mindestens zwei Folgen derselben Serie. Eine einzelne Folge
  wird untersucht, sobald eine zweite dazukommt.
- Serien ohne gemeinsame Titelmusik (jede Folge mit eigenem Vorspann,
  Abspann über wechselnden Liedern) erkennt Bobcine nicht — dann gibt es
  eben keinen Knopf, und „Als Nächstes" kommt wie bisher kurz vor Schluss.
- Gesucht wird nur in den ersten zehn Minuten; ein noch späterer Vorspann
  wird nicht gefunden.
- Ist der Vorspann nur teilweise gleich (Szenen mit Dialog über der Musik,
  verschieden lange Fassungen), findet Bobcine eher den gemeinsamen Kern:
  Der Sprung landet dann ein wenig zu früh, nicht mitten in der Handlung.
- Filme werden nicht untersucht; dort gibt es keine nächste Folge, und ein
  falsch erkannter Abspann wäre ärgerlicher als keiner.
- Eine Folge in mehreren Dateien (Teil 1/2) bekommt einen Vorspann, aber
  keinen erkannten Abspann.

### Hardware-Beschleunigung

Mit Intel- oder AMD-Grafik (die meisten Synology-Modelle mit Intel-CPU)
rechnet Bobcine Filme deutlich schneller und stromsparender um. Dafür in der
Compose-Datei den Block zur Hardware einkommentieren: `/dev/dri` durchreichen
und die Gruppe von `renderD128` mitgeben (auf der Synology meist `937`,
sonst mit `ls -ln /dev/dri` nachsehen). NVIDIA braucht das NVIDIA Container
Toolkit und `gpus: all`. Was erkannt wurde, zeigt die Verwaltung unter
„Umwandeln“; klappt etwas nicht, fällt Bobcine von selbst auf Software zurück.

### Neu kodieren mit dem Umwandlungs-Helfer

Alte Filme (DivX/XviD, MPEG-2, WMV …) lassen sich unter Verwaltung › Neu
kodieren nach HEVC oder H.264 in MKV umwandeln. Rechnen kann ein zweiter
Rechner oder nachts der Server selbst. Der Helfer erkennt die Grafikkarte
selbst (NVIDIA, Intel, AMD, sonst rechnet der Prozessor). Das Original kommt
14 Tage in `.bobcine-papierkorb` im selben Ordner oder bleibt als zweite
Fassung; Gesehen-Status, Bewertungen und Listen bleiben erhalten.

- **Windows-App:** „Helfer hinzufügen“ in der Verwaltung zeigt einen Code,
  den man in der App eingibt. Während die App etwas abspielt, pausiert der
  Helfer. Mit einer NVIDIA-Karte die beste Wahl.
- **Docker auf einem zweiten Rechner:** Vorlage
  [`docker-compose.helfer.yml`](docker-compose.helfer.yml) (hängt auch an
  jeder Veröffentlichung): Adresse des Servers und den Code eintragen, dann
  `docker compose -f docker-compose.helfer.yml up -d`. Dasselbe Abbild wie
  der Server, mit `BOBCINE_ROLE=helfer`. NVENC geht im Abbild (Alpine)
  wahrscheinlich nicht.

Teil von Bobcine Plus (solange es keine Bezahlstufen gibt, für alle frei).

## Bobcine Plus und Pro

Bobcine gibt es in drei Stufen, abgerechnet pro Server:

| Stufe | Was dazukommt |
|---|---|
| **Gratis** | Heimnetz, alle Apps, bis 2 Profile |
| **Plus** | bis 6 Profile, Kinderprofile und Bildschirmzeit, Umwandeln mit Hardware-Beschleunigung, Downloads in wählbarer Qualität |
| **Pro** | unbegrenzt viele Profile, dazu unterwegs schauen über den Vermittler und Gemeinsam schauen |
| **Ultimate** | Pro als Einmalkauf, ohne Ablauf |

Welche Funktion zu welcher Stufe gehört, steht an einer Stelle:
`server/internal/lizenz/stufen.go` (Tabelle `Benoetigt` und `Profilgrenze`).
Preise stehen nirgends im Code und in keiner App — nur in
`tools/lizenz/preise.json` (für den späteren Shop) und auf bobcine.com. Die
Web-App und die Mac-App ausserhalb des App Store verlinken „Preise auf
bobcine.com“; iPhone, iPad, Apple TV und Android zeigen nur den neutralen
Hinweis, dass die Funktion zu Plus oder Pro gehört und der Besitzer sie
freischalten kann (Store-Regeln). Für eine Mac-App aus dem App Store mit
`SWIFT_ACTIVE_COMPILATION_CONDITIONS: BOBCINE_APP_STORE` bauen, dann fehlt
der Link auch dort.

**Die Paywall ist ausgeschaltet**, solange `BOBCINE_PAYWALL` nicht gesetzt
ist: Dann ist alles frei wie bisher, und niemand sieht ein Abzeichen.
Einschalten mit `BOBCINE_PAYWALL=1` — aber erst, wenn ein echter
öffentlicher Schlüssel eingebaut ist (siehe unten).

### Schlüssel eintragen

Der Besitzer trägt den Lizenzschlüssel (`BOBC-…`) am Computer ein: Web-App
oder Windows-App unter Verwaltung › „Bobcine Plus“, am Mac unter Verwaltung ›
Bobcine Plus. Geprüft wird offline gegen den eingebauten öffentlichen
Schlüssel; der Server muss dafür nirgends anfragen.

- **Ablauf:** Ein Abo gilt bis zum Datum im Schlüssel, danach noch 30 Tage
  Kulanz, dann gilt Gratis. Gelöscht wird nichts: Profile über der Grenze
  bleiben und lassen sich weiter öffnen, nur neue lassen sich nicht
  anlegen. Gesperrte Funktionen antworten an ihrem Einstiegspunkt mit HTTP
  402 und `plus_noetig` oder `pro_noetig`; Abspielen geht immer (ohne Plus
  wandelt Bobcine in Software statt mit Hardware um).
- **Automatisch verlängern** (Schalter in der Verwaltung, Vorgabe aus):
  Läuft ein Abo in weniger als sieben Tagen ab, fragt der Server höchstens
  einmal am Tag bei `BOBCINE_LIZENZ_URL` nach einem neuen Schlüssel —
  gesendet wird nur die Lizenz-ID. Kein Zeitgeber: Er fragt nur, wenn
  ohnehin jemand Bobcine benutzt. Geht das nicht, bleibt es still beim alten
  Schlüssel. Siehe [DATENSCHUTZ.md](DATENSCHUTZ.md#bobcine-plus-und-pro).
- **Server-Bindung:** Die Verwaltung zeigt eine Server-Kennung. Wer sie
  beim Kauf angibt, bekommt einen Schlüssel, der nur auf diesem Server gilt.
  Ohne Kennung gilt der Schlüssel überall — eine Bindung beim Eintragen
  bräuchte eine Verbindung zum Shop, und die verlangt Bobcine nicht.

### Schlüsselpaar und Lizenzen (für den Shop)

Das Werkzeug `tools/lizenz` (eigenes Go-Modul, keine Abhängigkeiten) erzeugt
Schlüsselpaare und stellt Lizenzen aus:

```sh
cd tools/lizenz && go build -o bobcine-lizenz .
./bobcine-lizenz schluessel -datei geheim.txt      # neues Paar; geheim.txt nie ins Repository
./bobcine-lizenz produkte                          # Produkte aus preise.json
BOBCINE_LIZENZ_GEHEIM=$(cat geheim.txt) ./bobcine-lizenz ausstellen -produkt plus-jahr -json
./bobcine-lizenz ausstellen -geheim-datei geheim.txt -stufe ultimate -server ABCD-EFGH-IJKL-MNOP
./bobcine-lizenz pruefen -oeffentlich <Base64> BOBC-…
```

Den öffentlichen Teil in `server/internal/lizenz/oeffentlicher_schluessel.txt`
eintragen oder beim Bauen setzen:
`go build -ldflags "-X bobcine/internal/lizenz.Schluessel=<Base64>" ./cmd/bobcine`.
Bis dahin ist ein **Platzhalter** eingebaut, dessen geheimer Teil offen
bekannt ist (`bobcine-lizenz ausstellen -platzhalter …` für Tests) — der
Server warnt im Protokoll und in der Verwaltung davor. Beim Verlängern
dieselbe ID mitgeben: `-id <Lizenz-ID> -ab <alter Ablauf>`.

## Einstellungen (Umgebungsvariablen)

Im Container stehen sie bei `environment`, ohne Docker gehen sie genauso
(oder als Schalter, zweite Spalte). Alles ist optional. Vor der Umbenennung
in Bobcine hiessen sie `BOBINE_…`, davor `LUMEN_…` (etwa `BOBINE_ADDR`,
`LUMEN_ADDR`); die alten Namen gelten weiter, und wo mehrere stehen, gilt
`BOBCINE_…`, dann `BOBINE_…`, dann `LUMEN_…`.

| Variable | Schalter | Vorgabe | Wofür |
|---|---|---|---|
| `TZ` | — | `Europe/Zurich` (in der Compose-Datei) | Zeitzone. **Anpassen**, falls du woanders wohnst: Danach richten sich Update-Fenster und nächtliche Sicherung |
| `PUID`, `PGID` | — | `1000` im Abbild, `1026`/`100` in der Compose-Datei | Benutzer, unter dem Bobcine im Container läuft (nur Docker) |
| `BOBCINE_ADDR` | `--addr` | `:8097` | Adresse und Port. Mit `network_mode: host` (Vorlage) der Port auf dem NAS; im Bridge-Betrieb `:8097` lassen und nur den Port nach aussen ändern |
| `BOBCINE_DATA` | `--data` | `/data` im Container, sonst der Konfigurationsordner des Systems | Datenbank, Poster, Zwischenspeicher, Sicherungen |
| `BOBCINE_UMWANDLUNG_DIR` | — | der Datenordner | Wohin die Zwischendateien beim Umwandeln kommen. Auf einem schwachen NAS gern in den Arbeitsspeicher: `tmpfs` (in der Compose-Datei vorbereitet) und `BOBCINE_UMWANDLUNG_DIR=/umwandlung` |
| `BOBCINE_MAX_UMWANDLUNGEN` | — | nach Rechner: ohne Hardware `1` bei höchstens zwei Kernen, `2` bis sieben Kerne, darüber ein Viertel der Kerne; mit Hardware-Beschleunigung `4` (auf zwei Kernen `2`) | Wie viele Filme gleichzeitig umgewandelt werden dürfen. Auf einem ARM-NAS ohne Hardware eher `1` |
| `BOBCINE_DOWNLOAD_PLATZ_GB` | — | `50` | Wie viel Platz vorbereitete Downloads (kleinere Fassungen zum Mitnehmen und Originale, die der Server für iPhone, iPad und Mac als MP4 verpackt) zusammen belegen dürfen. Sie liegen im Datenordner (`downloads-vorbereitet`) |
| `BOBCINE_HARDWARE` | — | `auto` | Hardware-Beschleunigung: `auto`, `aus`, `vaapi`, `qsv` oder `nvenc`. Hat Vorrang vor der Einstellung in der Verwaltung (Umwandeln) |
| `BOBCINE_VAAPI_GERAET` | — | `/dev/dri/renderD128` | Welches Grafikgerät VAAPI nutzt, falls es mehrere gibt |
| `BOBCINE_FFMPEG`, `BOBCINE_FFPROBE` | `--ffmpeg`, `--ffprobe` | `ffmpeg`, `ffprobe` | Pfad zu FFmpeg (im Abbild schon dabei) |
| `BOBCINE_WEB` | `--web` | eingebaut | Web-App aus einem Ordner statt der eingebauten (zum Entwickeln) |
| `BOBCINE_TLS` | `--tls` | aus | `1` (oder `ja`, `true`) schaltet einen zweiten, nur verschlüsselten Eingang (HTTPS) ein, `0`/`nein` lässt ihn aus. Nötig ist er nicht mehr: `8097` spricht selbst auch HTTPS. Mit `BOBCINE_RELAY` geht er von selbst an |
| `BOBCINE_TLS_ADDR` | `--tls-addr` | `:8920` | Adresse des verschlüsselten Eingangs. Mit `network_mode: host` liegt er direkt auf dem NAS — läuft dort Emby oder Jellyfin mit HTTPS, ist 8920 belegt, dann etwa `:8921`. Im Bridge-Betrieb den Port veröffentlichen, wenn Geräte im Heimnetz ihn direkt nutzen sollen |
| `BOBCINE_TLS_NAME` | `--tls-name` | — | Name oder Adresse des NAS fürs eigene Zertifikat (im Container sieht Bobcine nur seine Container-Adresse). Gilt auch als bekannter Name |
| `BOBCINE_TLS_CERT`, `BOBCINE_TLS_KEY` | `--tls-cert`, `--tls-key` | eigenes Zertifikat | Ein mitgebrachtes Zertifikat, etwa von Let's Encrypt; wird nach Erneuerung von selbst neu gelesen |
| `BOBCINE_HOSTS` | — | — | Weitere Namen, unter denen Bobcine erreichbar ist (Reverse-Proxy, DDNS wie `name.synology.me`), mit Komma getrennt, wahlweise mit Port. Sonst lehnt Bobcine Anmeldung und Einrichtung unter diesem Namen ab (Schutz vor DNS-Rebinding) |
| `BOBCINE_HEIMNETZ` | — | — | Welche Netze als „zu Hause“ gelten, etwa `192.168.1.0/24,fd00::/8`. Ohne Angabe gelten private Adressen — ausser den Gateways der eigenen Netze, dem NAS selbst und anderen Containern, damit Anfragen von aussen über Docker oder einen Proxy nicht als „zu Hause“ durchgehen. Gelten Geräte im Heimnetz als „unterwegs“, zuerst in der Verwaltung unter „Dieses Gerät“ nachsehen (meist hilft `network_mode: host`, siehe [hier](#zu-hause-oder-unterwegs-docker-und-die-adressen)) |
| `BOBCINE_OPENSUBTITLES_URL` | — | OpenSubtitles | Eigener Spiegel für den Untertitel-Download (selten nötig) |
| `BOBCINE_TRAKT_CLIENT_ID`, `BOBCINE_TRAKT_CLIENT_SECRET` | — | — | Die eigene App bei Trakt (auf trakt.tv unter „Your API Apps“ anlegen, Redirect URI `urn:ietf:wg:oauth:2.0:oob`). Nur damit können die Profile ihre Bewertungen mit Trakt abgleichen. Geht auch in der Verwaltung (Metadaten); die Umgebung hat Vorrang |
| `BOBCINE_RELAY` | `--relay` | aus | Adresse des Vermittlers für den Fernzugriff, etwa `meinserver.example:8444` |
| `BOBCINE_RELAY_SECRET` | `--relay-secret` | — | Gemeinsames Geheimnis mit dem Vermittler |
| `BOBCINE_RELAY_FINGERPRINT` | `--relay-fingerprint` | — | Fingerabdruck des Vermittler-Zertifikats (gibt der Vermittler beim Start aus) |
| `BOBCINE_PAYWALL` | — | aus | `1` schaltet die Stufen ein (siehe [Bobcine Plus und Pro](#bobcine-plus-und-pro)). Aus: alles frei wie bisher |
| `BOBCINE_LIZENZ_URL` | — | `https://bobcine.com/api/lizenz/erneuern` | Wo „automatisch verlängern“ einen neuen Schlüssel holt; `aus` schaltet es ganz ab |
| `BOBCINE_PREISE_URL` | — | `https://bobcine.com/preise` | Der Link „Preise auf bobcine.com“ in Web-App und Mac-App |
| `BOBCINE_GITHUB_TOKEN` | — | — | *Optional.* Die Update-Prüfung braucht kein Token; nur für Updates aus einem privaten Repository (siehe „Aktuell bleiben"). Ein Token aus der Verwaltung hat Vorrang |
| `BOBCINE_AKTUALISIERER_URL` | — | — | Adresse des Aktualisierers für Updates per Knopfdruck im Container, etwa `http://127.0.0.1:8080` mit `network_mode: host` oder `http://bobcine-aktualisierer:8080` (ältere Vorlagen: `http://aktualisierer:8080`) im Bridge-Betrieb (siehe [Updates per Knopfdruck](#updates-per-knopfdruck)). Nur hier einstellbar, nicht in der Verwaltung |
| `BOBCINE_AKTUALISIERER_TOKEN` | — | — | Geheimes Token für den Aktualisierer, dasselbe wie dort `WATCHTOWER_HTTP_API_TOKEN` (am besten über die Datei `.env`). Wird nie angezeigt, nie protokolliert und nie an Geräte geschickt |
| `BOBCINE_TMDB_URL`, `BOBCINE_TMDB_IMG_URL`, `BOBCINE_OMDB_URL` | — | die echten Dienste | Andere Adressen für die Metadaten-Quellen — nur für Tests oder einen eigenen Spiegel. Absichtlich nicht in der Verwaltung einstellbar |
| `BOBCINE_TMDB_WEB_URL`, `BOBCINE_TRAKT_URL` | — | `https://www.themoviedb.org`, `https://api.trakt.tv` | Andere Adressen für die Anmeldung bei TMDb und für Trakt (Abgleich der Bewertungen) — nur für Tests |
| `BOBCINE_UPDATE_REPO` | — | `ada462790-beep/bobcine-releases` | Wo die Update-Prüfung nachsieht (`owner/name` auf GitHub). Gilt auch für Bobcine für Windows |
| `BOBCINE_UPDATE_API` | — | `https://api.github.com` | Nur für Tests |

Der Vermittler (`bobcine-relay`) kennt: `BOBCINE_RELAY_SECRET` (Pflicht),
`BOBCINE_RELAY_ADDR` (Besucher, `:8443`), `BOBCINE_RELAY_TUNNEL` (Heimserver,
`:8444`), `BOBCINE_RELAY_DATA` (Ordner fürs Zertifikat), `BOBCINE_RELAY_NAME`,
`BOBCINE_RELAY_CERT`/`BOBCINE_RELAY_KEY` (eigenes Zertifikat),
`BOBCINE_RELAY_STATUS` (Statusseite, Vorgabe aus),
`BOBCINE_RELAY_MAX_VISITORS` und `BOBCINE_RELAY_MAX_PER_IP` (Grenzen für
gleichzeitige Besucher).

---

## Sichern und Wiederherstellen

**Was Bobcine selbst sichert.** Einmal am Tag, nach 4:30 Uhr, prüft Bobcine
die Datenbank und legt eine Kopie in den Unterordner `sicherungen` des
Datenordners: `bobcine-1.db` (neueste) und `bobcine-2.db` (die davor). Genau
zwei — mehr wären ein Tagebuch darüber, wer wann wo im Film stand. Eine
beschädigte Datenbank überschreibt nie eine gute Sicherung. In der
Verwaltung unter „Sicherung" siehst du den Stand, kannst sofort sichern
und eine Sicherung wiederherstellen (Bobcine startet dann neu).

**Was du dazu sichern solltest:** den ganzen Datenordner — auf einem
Synology `/volume1/docker/bobcine/daten` mit **Hyper Backup** (Ordner in der
Auswahl anhaken). Am besten ein Zeitplan nach 5:00 Uhr: Dann ist die
Sicherung von Bobcine frisch, und auf sie kommt es an — `bobcine.db` selbst
ist im laufenden Betrieb in Bewegung, die Dateien in `sicherungen` nicht.
Poster und Bilder lassen sich jederzeit neu laden; wichtig sind
`sicherungen/`, `bobcine.db` und — wenn du HTTPS oder den Fernzugriff nutzt —
`eigenes-zertifikat.pem` und `eigener-schluessel.pem`. Gehen die beiden
verloren, ändert sich der Fingerabdruck, und jede App muss den Server neu
kennenlernen.

Zwei Dinge dabei: Die Sicherungen enthalten die Prüfwerte der PINs und das
Geheimnis der Authenticator-App — das Sicherungsziel verschlüsselt
ablegen. Und jede Version, die Hyper Backup aufhebt, ist wieder ein Stand
von „wer steht wo in welchem Film"; wer Bobcines Zusage ernst nimmt, behält
dort nur wenige Versionen (*Rotation*).

**Wiederherstellen nach einem Fehler** (Datenbank kaputt, falsch
aufgeräumt): in der Verwaltung unter „Sicherung" die gewünschte wählen.
Startet Bobcine gar nicht mehr, geht es auch von Hand: in der File Station
`daten/sicherungen/bobcine-1.db` nach `daten/bobcine.db.wiederherstellen`
kopieren und das Projekt neu starten. Bobcine prüft die Datei und setzt sie
ein; die bisherige Datenbank wird dabei ersetzt.

**Musik und Fotos aus älteren Fassungen.** Frühere Fassungen kannten
auch Bibliotheken für Musik und Fotos. Beim ersten Start einer neueren
Fassung entfernt Bobcine solche Bibliotheken samt Hörstand, Musik-Favoriten,
Musiklisten und den zwischengespeicherten Covern und Vorschaubildern
(`daten/mediathek`) — einmal, und nur, was Bobcine dort selbst angelegt
hat. Die Dateien auf der Platte bleiben, wo sie sind;
Filme und Serien sind nicht betroffen. Vorher legt Bobcine wie bei jedem
Umbau `bobcine.db.vor-umbau` an.

**Zurück auf eine ältere Fassung** nach einem Update: Vor jedem Umbau der
Datenbank legt Bobcine `daten/bobcine.db.vor-umbau` an. Eine ältere Fassung
startet mit der umgebauten Datenbank absichtlich nicht (sie kennt den neuen
Aufbau nicht). Zurück geht es so: `bobcine.db.vor-umbau` nach
`bobcine.db.wiederherstellen` kopieren und die ältere Fassung starten — was
seit dem Update dazukam (Fortschritt, Merkliste …), fehlt dann. Im
Container dabei in der Projektdatei statt `:latest` die alte Fassung
eintragen (etwa `ghcr.io/ada462790-beep/bobcine:v0.1.24`), sonst holt
`pull_policy: always` gleich wieder die neueste. Den Stand vor dem
vorletzten Update hebt Bobcine als `bobcine.db.vor-umbau.alt` auf. Scheitert ein
Umbau mittendrin, steht daneben `bobcine.db.umbau-offen`; beim nächsten Start
macht Bobcine beim erreichten Schritt weiter und lässt die Sicherung von vor
dem Update unangetastet. Die Marke verschwindet, sobald der Umbau durch ist.
Zurück auf eine Fassung aus der Zeit, als Bobcine noch Bobine hiess: Dort
heisst die Datei `bobine.db` — also `bobcine.db.vor-umbau` nach
`bobine.db.wiederherstellen` kopieren (aus der Lumen-Zeit entsprechend
`lumen.db.wiederherstellen`). Kommt danach wieder Bobcine, übernimmt es die
neuere `bobine.db` und legt die ältere `bobcine.db` als
`bobcine.db.vor-bobine` (bzw. `.vor-lumen`) beiseite.

**Auf ein neues NAS umziehen** oder nach einem Plattenausfall: Bobcine
stoppen, den Datenordner aus Hyper Backup an dieselbe Stelle
zurückspielen, Projekt mit derselben `docker-compose.yml` erstellen. Die
Medien müssen unter denselben Pfaden liegen wie vorher, sonst meldet Bobcine
die Titel als „fehlend".

### Vom Volume in einen Ordner umziehen

Nur für Installationen mit `lumen-daten:/data` (siehe oben; sie stammen
alle aus der Zeit, als Bobcine Lumen hiess — darum die Namen unten), und nur wenn
du die Daten in File Station und Hyper Backup sehen willst. Sonst: einfach
die alte Datei behalten.

1. Ordner `/volume1/docker/lumen/daten` anlegen (File Station).
2. Bobcine stoppen (*Projekt › lumen › Aktion › Stoppen*).
3. Die Daten kopieren — per SSH oder als einmalige geplante Aufgabe
   (Benutzer root, siehe oben). Den genauen Namen des Volumes zeigt
   `docker volume ls`; der Container Manager stellt den Projektnamen
   voran, meist `lumen_lumen-daten`:

   ```bash
   docker run --rm --entrypoint cp \
     -v lumen_lumen-daten:/von -v /volume1/docker/lumen/daten:/nach \
     ghcr.io/ada462790-beep/bobcine:latest -a /von/. /nach/
   ```

4. In der `docker-compose.yml` die Zeile `- lumen-daten:/data` durch
   `- /volume1/docker/lumen/daten:/data` ersetzen; den Block `volumes:` /
   `lumen-daten:` ganz unten **stehen lassen**, damit das alte Volume nicht
   verwaist.
5. Projekt neu *Erstellen*, anmelden, prüfen: Konten, Bibliotheken,
   Merklisten sind da.
6. Erst wenn alles stimmt — ein paar Tage später — das alte Volume
   löschen (*Container Manager › Volume*) und den Block unten entfernen.

Geht etwas schief: Zeile zurück auf `lumen-daten:/data`, neu erstellen —
das Volume ist unberührt.

### PIN vergessen

Hat ein Profil seinen PIN vergessen, setzt die Verwaltung ihn in der App
zurück (*Verwaltung › Konten*). Bobcine zeigt dann einmal einen Einmal-Code
mit sechs Ziffern. Mit ihm meldet sich die Person an und legt dabei ihre
eigene PIN fest (zweimal, gegen Tippfehler) — die Verwaltung kennt sie
danach nicht. Erst dann sagt Bobcine der Person, dass ihre PIN zurückgesetzt
und ihr Verlauf gelöscht wurde. Der Einmal-Code gilt 72 Stunden; danach
vergibt die Verwaltung einen neuen. App-Versionen vor dieser Version können
das Festlegen nicht abschliessen — dann in der Web-App anmelden oder die
App zuerst aktualisieren.
Hat der Besitzer seinen eigenen PIN oder
den PIN der Verwaltungssperre vergessen, geht das **nur auf dem Server
selbst** — mit Absicht, sonst könnte es jeder im Heimnetz. Auf einem
Synology geht es auch **ohne SSH**, über den Aufgabenplaner (wie beim
Herausfinden von PUID/PGID oben):

1. *Systemsteuerung › Aufgabenplaner › Erstellen › Geplante Aufgabe ›
   Benutzerdefiniertes Skript*, Benutzer **root**, Zeitplan egal.
2. Unter *Aufgabeneinstellungen* dieses Skript (Name und neuen PIN
   anpassen; die Zahl steht zweimal, weil Bobcine sie zur Kontrolle noch
   einmal verlangt):

   ```sh
   printf '2580\n2580\n' | /usr/local/bin/docker exec -i bobcine bobcine zuruecksetzen --konto Alex --verwaltung > /volume1/docker/bobcine/zuruecksetzen.txt 2>&1
   ```

3. Die Aufgabe einmal *Ausführen*, in der File Station
   `docker/bobcine/zuruecksetzen.txt` öffnen (dort steht „Erledigt: …"),
   dann **Aufgabe und Datei löschen** — im Skript steht der neue PIN.
   Danach in Bobcine gleich einen eigenen PIN wählen.

Ohne `--verwaltung` bleibt die Verwaltungssperre, wie sie ist. Mit SSH
geht dasselbe im Terminal:

```sh
sudo docker exec -it bobcine bobcine zuruecksetzen                 # Profile auflisten
sudo docker exec -it bobcine bobcine zuruecksetzen --konto Alex    # neuen PIN setzen
```

`--art password` setzt ein Passwort statt eines PINs, `--verwaltung` hebt
zusätzlich den Verwaltungs-PIN auf. Ohne Docker:
`bobcine zuruecksetzen --data /pfad/zu/bobcine-daten --konto Alex`.

Beim Besitzer bleibt alles erhalten; alle seine Geräte werden abgemeldet.
Setzt man so das Profil von jemand anderem zurück, werden dessen Verlauf,
Merkliste und Bewertungen gelöscht — genau wie in der App —, und der
gesetzte PIN gilt nur als Einmal-Code (72 Stunden). Mit `--art password`
legt die Person danach ein eigenes Passwort statt einer PIN fest.

---

## Von unterwegs schauen

*Verwaltung › Von unterwegs schauen* einschalten. Bobcine sieht dann selbst
nach, ob es von aussen antwortet, bittet sonst deinen Router um die nötige
Weiterleitung und sagt in einem Satz, wie es steht:

- **Grün, «Funktioniert»:** So war schon jemand von unterwegs da. Fertig.
- **Gelb, «Noch nicht von aussen gesehen»:** Am Handy das WLAN ausschalten
  und den Code auf dem Bildschirm scannen. Erscheint auf dem Handy «Es
  funktioniert!», wird die Ampel von selbst grün. Läuft Bobcine in Docker,
  sieht es oft nicht, woher eine Anfrage kommt; dann fragt die Seite auf dem
  Handy nach, ob das WLAN wirklich aus ist. Ein Gerät im eigenen WLAN macht
  die Ampel nie grün, auch wenn es den Namen von aussen benutzt.
- **Rot:** Darunter steht das eine, was noch fehlt.

Danach gibt es nichts mehr einzurichten: **Jedes Gerät, das einmal zu Hause
angemeldet war, findet den Server unterwegs von selbst.** Dafür braucht es
Server und Apps ab 0.1.72.

**Jemanden einladen, der nie bei dir zu Hause war:** *Verwaltung › Konten und
Rechte › Einladungslink erzeugen*. Dort steht eine fertige Nachricht, zum
Beispiel für den Familienchat. Wer sie bekommt, installiert die Bobcine-App
(ab 0.1.73), kopiert die ganze Nachricht und tippt in der App auf *Einladung
einfügen*. Dann noch Name und PIN, fertig. Der Link darin gilt nur einmal und
läuft nach sieben Tagen ab.

Für ein neues Handy von jemandem, der schon ein Profil hat, zeigt die
Verwaltung unter *Neues Handy von unterwegs anmelden* einen eigenen Code (App
ab 0.1.72).

Beide Links beginnen mit `bobcine://` und gehören in die App. Im Browser
warnt es unter deiner Adresse von aussen, weil dein Server sein Zertifikat
selbst ausstellt. Die App prüft stattdessen genau dieses Zertifikat.

### Wenn es nicht grün wird

| Was dasteht | Was zu tun ist |
|---|---|
| *Es fehlt noch ein Name* | Dein Anschluss bekommt vom Anbieter oft eine neue Nummer; ein Name zeigt immer auf die aktuelle. Auf einem Synology-NAS gratis: *Systemsteuerung › Externer Zugriff › DDNS › Hinzufügen*, Anbieter *Synology*. Den Namen (`name.synology.me`) in Bobcine eintragen. |
| *Im Router Port 8097 (TCP) an 192.168.… weiterleiten* | In der Oberfläche des Routers heisst das *Portfreigabe*, *Portweiterleitung* oder *NAT*. Genau die Zahlen eintragen, die Bobcine nennt. Wer den Router nicht selbst verwaltet, schickt diesen Satz der Person, die es tut. |
| Gelb, und die Seite auf dem Handy lädt nicht | Ist im NAS die Firewall an (*Systemsteuerung › Sicherheit › Firewall*), die Regel für Port 8097 von «nur Heimnetz» auf *Alle* stellen. Sonst stimmt die Weiterleitung im Router noch nicht. |
| *Dein Internetanbieter gibt dir keine eigene Adresse* | Mehrere Kunden teilen sich eine Adresse (CGNAT, oft bei Mobilfunk und günstigen Anschlüssen). Beim Anbieter nach einer öffentlichen IPv4-Adresse fragen oder einen der [anderen Wege](#andere-wege) nehmen. |

**Port 8097 genügt**, und nur der. Den Port 8920 (`BOBCINE_TLS`) brauchst du
dafür nicht im Router. Läuft Bobcine noch im alten Bridge-Betrieb von Docker,
fragt es den Router nicht selbst — dann die Weiterleitung von Hand
eintragen, besser aber auf `network_mode: host` umstellen (siehe
[Docker und die Adressen](#zu-hause-oder-unterwegs-docker-und-die-adressen)).

### Wie sicher ist das?

- **Aus dem Internet nur verschlüsselt.** Port 8097 spricht zu Hause HTTP wie
  immer und daneben HTTPS. Unverschlüsselte Anfragen aus dem Internet
  lehnt Bobcine ab, bevor eine PIN oder ein Film über die Leitung geht.
- **Die Apps prüfen, mit wem sie reden.** Bobcine stellt sich sein Zertifikat
  selbst aus. Die Apps vertrauen ihm nicht blind: Der Server muss beweisen,
  dass er die Anmeldung dieses Geräts kennt, und der Beweis gilt nur für
  genau dieses Zertifikat. Wer sich dazwischensetzt, bekommt nichts.
- **Fremde erfahren wenig.** Wer den Port findet, sieht, dass dort ein
  Bobcine läuft, und die Fassung — keine Namen, keine Profile, keine Titel.
  Es gelten die [Regeln für unterwegs](#was-von-unterwegs-anders-ist).
- **Aus heisst aus.** Der Schalter nimmt die eigene Weiterleitung im Router
  zurück und weist Anfragen aus dem Internet ab, auch wenn im Router noch
  eine steht. Heimnetz, VPN, Reverse-Proxy und Vermittler sind davon nicht
  betroffen.

Im **Browser** erscheint unterwegs eine Warnung vor dem selbst ausgestellten
Zertifikat. In den Apps nicht. Wer den Browser unterwegs oft braucht, nimmt
einen Reverse-Proxy oder ein [richtiges Zertifikat](#das-zertifikat).

Trotzdem gilt: Ein Port im Internet ist eine Tür. Halte Bobcine aktuell (die
Verwaltung macht das auf Knopfdruck) und gib Profilen mit Zugang zur
Verwaltung ein Passwort statt einer vierstelligen PIN.

### Andere Wege

In der Verwaltung stehen sie zusammengeklappt unter *Andere Wege*: ein
Vermittler (ganz ohne offenen Port, auch hinter CGNAT), ein eigener
Reverse-Proxy mit Zertifikat, oder ein VPN wie Tailscale.

#### Der Vermittler

Hier bleibt der Router zu. Auf einer Maschine mit öffentlicher Adresse — der
billigste Mietserver genügt — läuft ein kleines Programm, der **Vermittler**.
Der Heimserver wählt sich bei ihm ein und hält die Leitung offen. Kommt ein
Besucher beim Vermittler an, sagt der über diese Leitung Bescheid, und der
Heimserver baut von sich aus eine zweite Verbindung auf.

```
   dein Handy  ───►  Vermittler  ◄───  dein Server  ───►  Bobcine
   (unterwegs)      (öffentlich)      (wählt sich         (zu Hause)
                                       nach aussen)
```

Für den Router ist das eine ganz gewöhnliche ausgehende Verbindung, wie sie
jeder Browser aufbaut. Es muss nichts freigegeben werden, und es gibt nichts,
was jemand von aussen anklopfen könnte.

**Der Vermittler sieht nicht, was du schaust.** Bobcine verschlüsselt selbst,
der Schlüssel bleibt zu Hause. Durch den Vermittler laufen Bytes, mit denen
er nichts anfangen kann — keine Adressen, keine Titel, keine Namen. Das ist
kein Versprechen, sondern eine Folge der Bauweise, und ein Test schickt einen
Titel durch die ganze Kette und sieht nach, was beim Vermittler ankommt.
Dieselbe Regel wie überall sonst in Bobcine: der Besitzer sieht nicht, wer was
schaut; wer den Vermittler betreibt, erst recht nicht.

**Einrichten.** Auf dem Mietserver:

```bash
head -c 32 /dev/urandom | base64 > geheimnis.txt && cat geheimnis.txt
BOBCINE_RELAY_SECRET="$(cat geheimnis.txt)" ./bobcine-relay
```

Die Datei behalten: Nach jedem Neustart braucht der Vermittler dasselbe
Geheimnis wieder.

Er gibt beim Start einen **Fingerabdruck** aus. Den und das Geheimnis trägst
du zu Hause ein:

```bash
./bobcine \
  --relay meinserver.example:8444 \
  --relay-secret "dasselbe-geheimnis" \
  --relay-fingerprint "60:62:a4:…"
```

Danach ist Bobcine unter `https://meinserver.example:8443` erreichbar.

**Mit Docker:** Auf dem Mietserver genügt die Datei
[`docker-compose.relay.yml`](docker-compose.relay.yml) — sie nimmt das
fertige, öffentliche Abbild `ghcr.io/ada462790-beep/bobcine-relay`;
ein Quelltext und eine Anmeldung bei ghcr.io sind dort nicht nötig. Das
Geheimnis kommt in eine Datei
`.env` daneben (`BOBCINE_RELAY_SECRET=…`), der Fingerabdruck steht nach dem
Start in `docker compose -f docker-compose.relay.yml logs`. Zu Hause die
drei Zeilen `BOBCINE_RELAY`, `BOBCINE_RELAY_SECRET` und
`BOBCINE_RELAY_FINGERPRINT` in der `docker-compose.yml` einkommentieren.
Die Ports 8443 und 8444 öffnest du auf dem Mietserver, nicht zu Hause.

Sobald `BOBCINE_RELAY` gesetzt ist, schaltet Bobcine die Verschlüsselung von
selbst ein (auch den Eingang auf 8920). Für den Vermittler braucht es
diesen Port nicht — der Vermittler bekommt einen eigenen Eingang, der nur
auf `127.0.0.1` erreichbar ist und jede Anfrage als „unterwegs" behandelt,
auch mit `network_mode: host`.

### Was von unterwegs anders ist

Bobcine erkennt, ob eine Anfrage von zu Hause kommt oder von unterwegs (über
den Vermittler, einen Reverse-Proxy oder eine Adresse ausserhalb des
Heimnetzes). Von unterwegs gilt:

- **Keine Profilauswahl.** Sie verriete die Namen im Haushalt. Man meldet
  sich mit Profilname und PIN oder Passwort an, mit einem Code vom
  Fernseher oder mit einer Einladung.
- **Ein Profil ohne PIN lässt sich von aussen nicht öffnen.** Wer ein
  Kinderprofil ohne PIN hat, meldet das Gerät einmal zu Hause an — danach
  funktioniert es auch unterwegs.
- **Durchprobieren lohnt sich nicht.** Nach drei falschen Versuchen wächst
  die Pause (30 Sekunden, 1, 2, 4 … Minuten, höchstens eine Stunde).
- **Einrichten geht nur zu Hause.**

Geräte, die schon angemeldet sind, merken davon nichts.

**Reverse-Proxy (Synology, Nginx Proxy Manager, Traefik, Caddy …):** Das
geht, aber Bobcine behandelt dann jede Anfrage als „von unterwegs" — woran
es sie erkennt, ist die Kopfzeile `X-Forwarded-For`, die der Proxy setzen
**muss**. Den Namen, unter dem Bobcine erreichbar ist, trägst du in
`BOBCINE_HOSTS` ein (mehrere mit Komma) oder in der Verwaltung als
[eigene Adresse von aussen](#eigene-adresse-von-aussen), sonst lehnt Bobcine die Anmeldung ab —
das schützt vor einem Angriff, bei dem eine fremde Webseite ihren Namen auf
dein NAS umbiegt (DNS-Rebinding).

*Synology mit DDNS* (`name.synology.me`) und eingebautem Reverse-Proxy:
*Systemsteuerung › Anmeldeportal › Erweitert › Reverse Proxy › Erstellen*,
Quelle `HTTPS`, `name.synology.me`, Port 443; Ziel `HTTP`, `localhost`,
Port `8097`. Unter *Benutzerdefinierte Kopfzeile* „WebSocket" hinzufügen
und dazu eine Zeile `X-Forwarded-For` mit dem Wert
`$proxy_add_x_forwarded_for`. In der `docker-compose.yml`:
`BOBCINE_HOSTS=name.synology.me`. Danach von aussen (etwa übers Handynetz)
prüfen: Es darf **keine Profilauswahl** erscheinen, nur die Anmeldung mit
Name und PIN. Erscheint sie doch, kommt die Kopfzeile nicht an — dann den
Proxy abschalten, bis das stimmt.

**Achtung, Docker und die Absender-Adresse.** „Zu Hause" heisst für Bobcine:
die Anfrage kommt von einer privaten Adresse (192.168.x, 10.x, 172.16–31.x,
fe80::) und ohne Proxy-Kopfzeilen. Docker reicht die echte Adresse im
Bridge-Betrieb aber nicht immer durch: Bei IPv6-Zugriffen, bei manchen
NAS (auch Synology) und bei einem Proxy auf demselben Gerät sieht Bobcine
statt des Absenders das Gateway des Docker-Netzes (etwa `172.17.0.1`).
Das zählt nie als zu Hause — sonst gälte eine Anfrage aus dem Internet als
„zu Hause": mit Profilauswahl, ohne PIN-Pflicht, mit Einrichten. Genauso
wenig zählen der NAS selbst (seine Adressen und, mit `network_mode: host`,
`127.0.0.1`), andere Container und der Router. Die Kehrseite: Sieht Bobcine
nur das Gateway, gilt auch das Sofa als unterwegs — die Lösung ist
`network_mode: host` (siehe [Docker und die Adressen](#zu-hause-oder-unterwegs-docker-und-die-adressen)).
Eine öffentliche IPv6-Adresse gilt ebenfalls nie als zu Hause; im
Heimnetz Bobcine darum über die IPv4-Adresse des NAS öffnen. Und: einen
Reverse-Proxy nur mit `X-Forwarded-For` betreiben.
Zugangsschlüssel stehen bei Bobcine nie in Adressen, also auch nicht im
Protokoll des Proxys; Bilder und Videos tragen nur einen kurzlebigen
Medienschlüssel, der zu niemandem zurückführt.

**Tailscale oder WireGuard** sind ein gleichwertiger Weg nach Hause, ganz
ohne Vermittler. Auch dann gelten die Regeln für unterwegs.

**Bandbreite:** Alles, was unterwegs geschaut wird, läuft zweimal durch den
Mietserver des Vermittlers (rein und raus). Ein Film in 1080p sind etwa
3–6 GB pro Stunde; das sollte der Tarif des Mietservers hergeben.

### Eigene Adresse von aussen

Wer Bobcine schon über einen eigenen Namen erreicht — einen DDNS-Namen wie
`name.synology.me`, eine eigene Domain hinter einem Reverse-Proxy, einen
Tailscale-Namen —, trägt ihn in der Verwaltung ein: *Verwaltung › Von unterwegs
schauen › Andere Wege › Eigene Adresse von aussen*, etwa `https://name.synology.me`.
Erlaubt sind ein Name oder eine IP-Adresse, wahlweise mit Port und
`https://` bzw. `http://` davor; ohne Angabe nimmt Bobcine `https://` an
(ausser bei Port 80 und 8097). Pfad, Abfrage und Benutzername lehnt Bobcine
ab, Umlaute werden zu Punycode. Ändern darf nur der Besitzer, mit dem Code
der Verwaltung noch einmal.

Was die Adresse bewirkt:

- **Der Name ist erlaubt** — wie mit `BOBCINE_HOSTS`, nur ohne die
  `docker-compose.yml` anzufassen. `BOBCINE_HOSTS` gilt weiter; die Namen
  daraus stehen in der Verwaltung zum Lesen da.
- **Die Verwaltung sieht den Weg.** Unter *Andere Wege* steht
  jeder Weg mit seinem Stand: der Vermittler (verbunden oder nicht) und die
  eigene Adresse — *eingetragen*, oder wann zuletzt eine Anfrage von aussen
  darüber ankam. Bobcine merkt sich dafür nur Zeit und Ja/Nein (kam
  `X-Forwarded-For` mit, war es verschlüsselt), keine Adressen, im
  Arbeitsspeicher. Kommen Anfragen **ohne** `X-Forwarded-For` von aussen
  an, ist das eine Portfreigabe statt eines Proxys; unverschlüsselte lehnt
  Bobcine ab.
- **„Testen"** fragt `<adresse>/api/v1/health` direkt aus dem Browser ab.
  Im Heimnetz scheitert das oft, weil der Router Anfragen an die eigene
  öffentliche Adresse nicht zurückleitet (kein Hairpin-NAT) — dann vom
  Handy ohne WLAN prüfen.
- **Einladungen und Apps kennen sie.** Eine neue Einladung bringt eine
  Nachricht mit einem Link für die App, und hinter einem Reverse-Proxy oder
  mit anerkanntem Zertifikat auch einen für den Browser. `/hello`
  nennt sie Geräten im Heimnetz als `adresseAussen`, ebenso jede Antwort,
  die ein Token ausgibt (Anmelden, Einladung, Code vom Fernseher).
- **Die Apps wechseln von selbst.** Antwortet die Adresse im Heimnetz
  nicht (2–3 Sekunden), versuchen die Apps fürs Handy, Tablet, den Mac,
  Fernseher und Windows die Adresse von aussen — mit dem gewöhnlichen
  Zertifikat (Let's Encrypt), nie mit dem festgenagelten des Vermittlers.
  (Bei einer direkten Adresse weist sich Bobcine mit einem eigenen
  Zertifikat aus; dann gilt der an dieses Zertifikat gebundene Beweis v2,
  siehe unten.) Ihr Token schicken sie dort erst, wenn `kennung` in `/hello` dieselbe ist
  wie zu Hause. Nach einem Netzwechsel (WLAN ↔ mobil) kommt zuerst wieder
  das Heimnetz dran.
- **Doppelt geschützt.** Die Kennung allein ist öffentlich — wer zu Hause
  ein falsches `/hello` unterschiebt, könnte eine eigene Adresse mit der
  echten Kennung eintragen lassen. Darum muss der Server unter der Adresse
  von aussen zusätzlich beweisen, dass er das Token des Geräts kennt:
  `POST /api/v1/hello/beweis` mit einer frischen Zufallszahl, Antwort ein
  HMAC-SHA256 mit SHA-256(Token) als Schlüssel (den speichert der Server
  ohnehin statt des Tokens) über Zufallszahl, Kennung und die Adresse, die
  die App anspricht. Das Token selbst geht dabei nicht über die Leitung.
  Den Beweis rechnet der Server nur für seine eigene Adresse von aussen
  (und zu Hause für Adressen im Heimnetz) — eine falsche Adresse, die die
  Frage einfach an den echten Server weiterreicht, bekommt keinen
  passenden. Für unbekannte Geräte antwortet er gleich aussehend mit einem
  Zufallsschlüssel. Ohne Token (nicht angemeldet) wechseln die Apps nicht
  nach aussen; ein Server ohne den Beweis (älter) bekommt dort kein Token.
  Kennt das Gerät das Zertifikat nicht, verlangt die App die Fassung 2
  (`"v": 2`): Dort steckt zusätzlich SHA-256 des Zertifikats im HMAC, mit
  dem sich Bobcine auf dieser Verbindung ausgewiesen hat. Die App rechnet
  mit dem, das sie selbst gesehen hat — sitzt jemand dazwischen, sind es
  zwei verschiedene. Danach gilt für diese Adresse nur noch dieses eine.
  Windows merkt sich dafür nur SHA-256 des Tokens der Web-App. Dasselbe
  gilt zu Hause unter http: In einem fremden WLAN mit derselben Adresse
  (etwa 192.168.1.10) kann jemand die kopierte Kennung zeigen. Hat der
  Server den Beweis unter der Adresse zu Hause einmal erbracht, merkt sich
  die App das und verlangt ihn dort nach jedem Start und Netzwechsel,
  bevor das Token hingeht (Windows lädt die Web-App vorher nicht und
  lässt keine Anfrage durch). Gelingt er nicht, geht es von aussen weiter
  oder die App sagt, warum. Hinter einer Docker-Bridge (oder ohne passendes
  `BOBCINE_HEIMNETZ`) sieht der Server zu Hause nur das Gateway und
  erbringt den Beweis nie — solche Server merkt sich die App nicht, für sie
  bleibt es wie bisher. Wer den Server neu einrichtet und danach
  ausgesperrt ist, entfernt ihn in der App und fügt ihn neu hinzu. Was bleibt:
  Wer den Namen der eigenen Adresse übernimmt (DNS), sich dafür ein
  gültiges Zertifikat ausstellen lässt und Anfragen laufend an den echten
  Server durchreicht, ist davon nicht aufzuhalten — dagegen hilft nur ein
  Name, den niemand sonst kontrolliert.

An der Einordnung ändert die Adresse **nichts**: Eine Anfrage über den
eigenen Namen ist nicht „zu Hause", nur weil der Name bekannt ist. Es gilt
weiter, was oben steht — über einen Proxy (mit `X-Forwarded-For`) oder von
einer Adresse ausserhalb des Heimnetzes ist sie unterwegs.

### Das Zertifikat

Sobald der Fernzugriff an ist, schaltet Bobcine die Verschlüsselung von selbst
ein. Ein Heimserver hat aber selten einen Namen, für den eine öffentliche
Stelle ein Zertifikat ausstellt — also stellt Bobcine sich selbst eines aus.

Die Apps nageln es fest: in der Verwaltung unter **Von unterwegs schauen › Andere Wege**
steht ein Fingerabdruck, den trägt man beim Verbinden einmal ein, und danach
gilt genau dieses eine Zertifikat. Das ist strenger als das Übliche, nicht
lockerer — ein öffentliches Zertifikat akzeptiert jedes, das irgendeine der
hundert eingebauten Stellen unterschrieben hat.

Im Browser erscheint beim ersten Mal eine Warnung, durch die man einmal
hindurchklickt. Wer das nicht will, legt ein richtiges Zertifikat daneben
(`--tls-cert`/`--tls-key`, etwa von Let's Encrypt über DNS-01); Bobcine nimmt
dann das und liest es neu ein, sobald es erneuert wurde — ein Neustart ist
nicht nötig. Mit einem öffentlichen Zertifikat in den Apps den Fingerabdruck
nicht festnageln: Er ändert sich mit jeder Erneuerung.

---

## Die Datenschutz-Zusage im Code

Das ist kein Abschnitt in den Einstellungen, sondern die Bauweise:

| Zusage | Wie sie abgesichert ist |
|---|---|
| Keine Abfrage über mehrere Profile hinweg | Ein Test liest den Quelltext und verlangt, dass jede Abfrage auf Fortschritt, Bewertungen und Merkliste genau ein Konto nennt |
| „Wer schaut am meisten" ist nicht beantwortbar | Ein Test verbietet `count`, `sum` und `GROUP BY` auf diesen Tabellen |
| Es gibt keinen Wiedergabe-Verlauf | Ein Test verbietet die entsprechenden Tabellen im Schema |
| Der Besitzer sieht nur die Last — nicht Titel, Person, Gerät, Ort oder Startzeit | Was er zu sehen bekommt, ist eine eigene Struktur mit zwei Feldern (Einmalkennung, direkt oder umgewandelt); ein Test lässt genau diese zu und keines mehr |
| Auch im Betrieb nicht | Ein Test spielt wirklich einen Film ab und durchsucht die Antwort an den Besitzer nach Titel, Pfad, Kennung, Person und Gerät |
| Keine Spuren auf der Platte | Ein Test spielt einen Film samt Untertiteln ab und prüft jede neu entstandene Datei: kein Name darf auf den Film zeigen |
| Keine Uhrzeiten, die mit Schauen zusammenhängen | Der Fortschritt trägt eine laufende Nummer statt einer Uhrzeit; Geräte merken sich nur den Tag |
| Das Protokoll ist kein Verlauf | Beim Abspielen steht dort nur „Umwandlung gestartet" und der technische Grund — kein Gerät, keine Person, keine Datei |
| Bewertungen nur mit Freigabe | Nur mit „Bewertungen im Haushalt zeigen" taucht etwas im Haushalt auf; ausschalten nimmt auch die bisherigen zurück; Gäste (von unterwegs eingeladen) sehen nichts davon |
| Zurücksetzen heisst vergessen | Nach „PIN zurücksetzen" ist der private Stand auch aus der WAL-Datei und den beiden Sicherungen gelöscht; die Verwaltung vergibt nur einen Einmal-Code, die neue PIN legt die Person selbst fest |
| Die Übersicht verrät nicht, wann jemand schaut | Der Zähler „Gerade aktiv" der Verwaltungsübersicht gilt je Fünf-Minuten-Block und kommt nur als Stufe (0, 1, 5, 10, 20, 50 – „mindestens"); ein Test startet Wiedergaben und verlangt, dass die Zahl innerhalb des Blocks stehen bleibt |
| Keine Zugriffszeiten auf den Medien | Mediendateien öffnet Bobcine unter Linux mit `O_NOATIME` (wo Linux es erlaubt); ein Test verlangt, dass die Zugriffszeit beim Lesen stehen bleibt. Für FFmpeg hilft nur `noatime` beim Einhängen, siehe [Die Ordner](#die-ordner-daten-und-medien) |
| Bildschirmzeit ist kein Verlauf | Je Kinderprofil steht nur eine Zahl für heute in der Datenbank; ein Test verlangt, dass jede Abfrage darauf genau ein Konto nennt, und gestern wird beim Zählen gelöscht; die Verwaltung sieht die Minuten nur in Viertelstunden und erst eine Weile, nachdem das Kind aufgehört hat; ein Test zählt während des Schauens weiter und verlangt, dass die Zahl der Verwaltung dabei stehen bleibt |

Wer das ändern will, muss Tests löschen. Das soll man merken.

---

## Wie es gebaut ist

```
server/     Go — der Server, die Web-App ist mit eingebaut
  cmd/bobcine/web/    Oberfläche (reines JavaScript, kein Bauschritt)
  cmd/bobcine-relay/  Der Vermittler für den Fernzugriff
  internal/store/   Datenbank und Abfragen
  internal/scan/    Dateinamen lesen
  internal/meta/    TMDb, OMDb, Zuordnen
  internal/stream/  Abspielen, Umwandeln
  internal/relay/   Tunnel nach draussen, ohne Portfreigabe
  internal/cert/    Legt bei Bedarf ein eigenes Zertifikat an
  internal/api/     HTTP-Schnittstelle
```

Eine einzige Abhängigkeit (SQLite), sonst nur die Standardbibliothek. Die
Oberfläche steckt in der Binärdatei. Die fertigen Pakete und das
Docker-Abbild enthalten daneben die Lizenz, die Liste der Drittsoftware und
die Lizenztexte, siehe unten.

```
apple/      Swift — iPhone, iPad, Mac und Apple TV
  BobcineKit/  Verbindung, Modelle, Anmeldung, Wiedergabe (ohne Oberfläche)
  Bobcine/     Oberfläche für iPhone, iPad, Mac
  BobcineTV/   Oberfläche für Apple TV
tools/      Prüft, ob App und Server zusammenpassen; baut das Logo (tools/logo)
```

```
android/    Kotlin — Handy, Tablet, Android TV und Fire TV
  bobcine-core/ Verbindung, Modelle, Anmeldung — ohne Android, darum testbar
  app/        Oberfläche für Handy und Tablet
  tv/         Oberfläche für Android TV und Fire TV
```

---

## Lizenz

**Proprietär.** © 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten. Der
ganze Text (deutsch, mit englischer Übersetzung) steht in [LICENSE](LICENSE),
und jede Quelldatei nennt ihn in der Kopfzeile
(`SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary`).

Was das heisst, in Klartext:

- Du darfst die veröffentlichten Programme installieren und für dich und
  deinen Haushalt benutzen.
- Kopieren, Verändern, Zurückentwickeln (soweit das Gesetz es nicht
  erlaubt), das Umgehen von Lizenz- oder Bezahlprüfungen, Weitergeben,
  Vermieten, der Betrieb als Dienst für Dritte und die Verwendung des Codes
  in anderen Projekten sind nicht erlaubt.
- Für Bestandteile von Dritten gelten deren Lizenzen (siehe unten); für die
  LGPL-Bibliothek libmpv der Windows-App erlaubt die Lizenz ausdrücklich
  den Austausch und die Fehlersuche (Ziffer 5.2).

**Frühere Fassungen.** Bobcine bis und mit **v0.1.43** wurde unter der GNU
Affero General Public License v3.0 (AGPL-3.0-only) veröffentlicht, mit
zusätzlichen Erlaubnissen nach §7 (Google Cast, App-Stores). Wer eine dieser
Fassungen erhalten hat, behält die Rechte aus der AGPL für genau diese
Fassung — das lässt sich nicht zurücknehmen und soll es auch nicht. Die
proprietäre Lizenz gilt ab v0.1.44.

Seit der Umstellung nennt `GET /api/v1/hello` als Lizenz
`LicenseRef-Bobcine-Proprietary` und keine Fundstelle des Quelltexts mehr
(früher `sourceUrl` und `BOBCINE_SOURCE_URL`, AGPL §13). Unter **Über
Bobcine** stehen Links zur Lizenz und zur Liste der Drittsoftware.

Die LICENSE ist ein Entwurf: Vor kommerziellem Einsatz (Bezahlfunktionen)
sollte sie juristisch geprüft und der Gerichtsstand eingetragen werden.

### Lizenzen und Drittsoftware

Was nicht von den Bobcine-Autoren stammt, steht mit Fassung, Lizenz und
Fundstelle in [DRITTSOFTWARE.md](DRITTSOFTWARE.md) (englisch:
[THIRD_PARTY.md](THIRD_PARTY.md)). Kurz:

- In die Binärdatei eingebaut sind nur `go-sqlite3` (MIT, mit SQLite,
  gemeinfrei), `go-qrcode` (MIT, für den QR-Code der Authenticator-App)
  und die Go-Standardbibliothek (BSD-3-Clause). Ihre Lizenztexte liegen dem
  Release-Paket und dem Docker-Abbild bei.
- FFmpeg wird nur aufgerufen, nicht eingebaut, und bleibt unter seiner
  eigenen Lizenz (im Abbild: das Alpine-Paket, GPL). Welche Alpine-Pakete in
  einem Abbild stecken und wo ihr Quelltext liegt, steht darin unter
  `/usr/share/licenses/bobcine/`; der Quelltext aller GPL- und
  LGPL-Bestandteile hängt an jeder Veröffentlichung.
- Die Windows-App lädt libmpv (`libmpv-2.dll`) als **LGPL-Fassung** —
  dynamisch und austauschbar, mit Lizenztexten im Ordner `lizenztexte` und
  Quelltext an jeder Veröffentlichung.
- Die Android-App enthält Googles Cast-Bibliothek, die iPhone-App das
  Google Cast SDK für iOS (beide proprietär, von Google).
- Die Web-App enthält kein Programm von Google. Nur wer in Chrome
  „Chromecast im Browser" einschaltet (Standard: aus) und im Player auf Cast
  drückt, lädt Googles Cast-Programm zur Laufzeit von Google
  (siehe [DATENSCHUTZ.md](DATENSCHUTZ.md#chromecast-im-browser)).
- Der Aktualisierer (Watchtower, Apache-2.0) ist **nicht Teil von Bobcine**:
  Wer ihn einschaltet, lädt ihn selbst vom Docker Hub seines Herausgebers.
- Poster und Beschreibungen kommen von TMDB, mit deinem eigenen Schlüssel.
  This product uses the TMDB API but is not endorsed or certified by TMDB.
  Wertungen kommen über OMDb (CC BY-NC 4.0), Biografien teils aus der
  Wikipedia (CC BY-SA 4.0). In der App steht das unter **Einstellungen ›
  Datenquellen und Drittsoftware**.

---

## Mitmachen

Fehler melden und Wünsche äussern geht über die
[Issues](https://github.com/ada462790-beep/Bobcine/issues) im
öffentlichen Release-Repository. **Sicherheitslücken bitte nicht als
Issue**, sondern vertraulich, siehe [SECURITY.md](SECURITY.md).

Bobcine ist proprietär. Beiträge am Code nehmen wir nur mit einer
vorherigen schriftlichen Vereinbarung an; Pull-Requests ohne eine solche
werden geschlossen. Die Regeln für alle, die mit Vereinbarung am Code
arbeiten (deutsche Bezeichner, Port 8097, Übersetzungen in allen fünf
Sprachen, die Datenschutzregeln, Lizenzkopf), stehen in
[CONTRIBUTING.md](CONTRIBUTING.md). Es gilt der
[Verhaltenskodex](CODE_OF_CONDUCT.md).

**Was in einem Pull-Request läuft:** „Prüfen" (Server, Tests, Übersetzungen,
Lizenzköpfe) und „Apps übersetzen" (Android und Apple, wenn sich dort etwas
ändert). Beide nur mit Leserechten und ohne Geheimnisse.

---

## Die Apps bauen, ohne Mac und ohne Android Studio

Server und Weboberfläche lassen sich überall bauen. Die vier App-Oberflächen
nicht: Android braucht das Android-SDK, Apple braucht einen Mac mit Xcode.
(Die Windows-App baut `.github/workflows/desktop.yml` auf einem
Windows-Rechner von GitHub, bei jeder Änderung unter `desktop/windows/`:
Sie startet die App dort einmal im Selbsttest — mit Bildern unter
*Artifacts › selbsttest-windows* — und legt den Installer als Artefakt
`bobcine-windows-app` ab.)

Beides steht auf den Maschinen von GitHub bereit. Schieb das Projekt dorthin,
und `.github/workflows/apps.yml` übersetzt alles:

```bash
git push
```

Ein paar Minuten später liegen unter **Actions → Apps übersetzen → Artifacts**
zwei fertige Dateien — und bei einer Veröffentlichung hängen dieselben zwei
gleich mit an den Dateien dran:

| | |
|---|---|
| `bobcine-handy.apk` | Handy und Tablet |
| `bobcine-fernseher.apk` | Android TV und Fire TV |

Die APKs lassen sich direkt aufs Gerät schieben (`adb install bobcine-handy.apk`)
oder auf dem Fernseher über eine Datei-App installieren — „Unbekannte Quellen"
muss dafür einmal erlaubt sein.

Es sind Debug-Fassungen, und das ist Absicht: eine Release-Fassung muss mit
einem Schlüssel signiert werden, und der gehört dem, der die App herausgibt
— dir, nicht einem Bauablauf. Zum Verschenken im Bekanntenkreis genügt die
Debug-Fassung. Für den Play Store brauchst du einen eigenen Schlüssel.

Für Apple wird **übersetzt, aber nicht verpackt**. Eine `.ipa` braucht ein
Entwicklerkonto und eine Signatur, und die gehören dir, nicht einem
Bauablauf. Der Ablauf sagt dir aber, ob der Code fehlerfrei durchgeht — und
genau das ist der Teil, den man ohne Mac nicht herausfindet.

### Eine Veröffentlichung anlegen

Zwei Wege, je nachdem, was du darfst:

```bash
git tag v0.1.0 && git push --tags
```

Oder unter **Actions → Veröffentlichung → Run workflow** die Fassungsnummer
eintragen (etwa `v0.1.0`) und starten. Das legt den Tag mit an. Lässt man
das Feld leer, wird nur gebaut und nichts veröffentlicht — praktisch, um
vorher zu sehen, ob alles durchgeht. Die Fassung muss genau so aussehen:
`v` und drei Zahlen; alles andere lehnt der Ablauf ab.

Veröffentlichen kann nur der Besitzer des Repositorys: Der Ablauf braucht
das Geheimnis `BOBCINE_SIGNIER_SCHLUESSEL` (*Settings › Secrets and
variables › Actions*; solange es fehlt, gilt das frühere
`BOBINE_SIGNIER_SCHLUESSEL` bzw. `LUMEN_SIGNIER_SCHLUESSEL` — derselbe
Schlüssel). In einem Fork fehlt es, und der Ablauf bricht an
dieser Stelle mit einer klaren Meldung ab — der Rest (bauen, testen) läuft
trotzdem.

**Öffentliches Release-Repository.** Ist das Geheimnis `RELEASE_REPO_TOKEN`
angelegt (feingranulares Token mit *Contents: Read and write* nur auf
`ada462790-beep/bobcine-releases`; ein anderes Ziel über die Variable
`RELEASE_REPO`), legt der Ablauf dieselbe Veröffentlichung samt Prüfsummen,
Unterschrift, `LICENSE.txt`, `DRITTSOFTWARE.md` und `THIRD_PARTY.md` auch
dort an, und `quellen.yml` hängt die GPL/LGPL-Quellen an. Server und
Windows-App suchen ihre Updates dort; so kann dieses Repository privat
sein. Ohne das Geheimnis bleibt alles wie bisher.

Veröffentlicht wird erst, wenn alles durch ist: Tests, alle Plattformen,
die Android-Apps und die Apple-Tests (die nur dann nicht, wenn ausdrücklich
„ohne Mac" gewählt ist). `pruefsummen.txt` nennt in den ersten Zeilen die
Fassung (`# bobcine-version: v0.1.0` und, für Server und Windows-Apps mit
einer Bobine- oder Lumen-Fassung, `# bobine-version: v0.1.0` und
`# lumen-version: v0.1.0`) und wird mit dem Geheimnis
unterschrieben; gleich danach prüft der Ablauf
die Unterschrift so, wie ein Server es beim Update tut — gegen den
öffentlichen Schlüssel, der in Bobcine eingebaut ist. Passen die beiden
nicht zusammen, scheitert die Veröffentlichung dort und nicht später auf
jedem Server.

Die Pakete erscheinen seit v0.1.67 nur noch unter dem Namen Bobcine, nicht
mehr zusätzlich als `bobine-…` und `lumen-…`.

**TestFlight erst nach dem Tag.** Die App bekommt in TestFlight die Nummer
des neusten Tags. Hat sich die App seit diesem Tag geändert, bricht der
Ablauf „TestFlight" darum gleich zu Beginn ab, statt sie unter der alten
Nummer hochzuladen. Vorher nachsehen: `.github/testflight-fassung.sh`.

Die Docker-Abbilder haben einen eigenen Ablauf (**Abbilder**). Er startet
bei jedem geschobenen Versions-Tag, lässt zuerst die Tests laufen und
baut erst danach. `:latest` bekommt nur die neueste Fassung. Klemmt an
einem Abbild etwas, lässt es sich allein neu bauen (*Run workflow* mit der
Fassung), ohne den ganzen Veröffentlichungslauf samt sechs Plattformen zu
wiederholen. **Wichtig:** Wurde die Veröffentlichung von Hand gestartet
(Tag vom Ablauf angelegt), startet GitHub den Ablauf „Abbilder" nicht von
selbst — dann ihn einmal von Hand mit derselben Fassung starten.

Heraus kommt eine Seite mit allem darauf: der Server für sechs Plattformen,
der Vermittler, die Synology-Pakete (`bobcine-vX-synology-x86_64.spk`,
`-aarch64.spk`), beide APKs, der Windows-Installer, Prüfsummen. Die Zwischenergebnisse der Abläufe
(Artefakte) bleiben nur drei Tage liegen, damit der Speicher dafür nicht
voll läuft.

Lokal geht beides natürlich auch:

```bash
cd android && gradle :app:assembleDebug        # braucht das Android-SDK
cd apple && xcodegen && open Bobcine.xcodeproj  # braucht einen Mac
```

---

## Noch offen

- Die Metadaten-Quellen sind gegen einen nachgebauten Dienst getestet, nicht
  gegen die echten. Einmal mit eigenem Schlüssel gegenprüfen.
