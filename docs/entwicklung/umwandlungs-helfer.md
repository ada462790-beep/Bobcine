# Umwandlungs-Helfer – Bauplan

Ein zweiter Rechner (meist der Windows-PC mit Grafikkarte) rechnet für den
Bobcine-Server auf dem NAS Filme neu. Der Server bleibt der Chef: Bibliothek,
Datenbank, Wiedergabe, Prüfung und Austausch der Datei. Der Helfer rechnet nur.

## Was wo passiert

| Fall | Wer | Wie |
| --- | --- | --- |
| Alter Behälter, modernes Bild (AVI mit H.264) | NAS | bestehendes Umpacken (`api/mkv_umpacken.go`), Sekunden |
| Altes Bild (DivX/XviD, MPEG-2, WMV, VC-1, RealVideo …) | Helfer | Neu-Kodieren nach HEVC (oder H.264) in MKV |
| Altes Bild, kein Helfer online | wartet, oder NAS rechnet selbst nachts (Einstellung) | `internal/kodieren` auf dem NAS |

`kodieren.BrauchtNeukodieren(codec)` entscheidet, ob neu kodiert wird.

## Pakete und Programme

| Teil | Ort |
| --- | --- |
| Vertrag Server ↔ Helfer | `server/internal/helferapi` |
| Kodieren, Erkennen, Prüfen (gemeinsam) | `server/internal/kodieren` |
| Server: Warteschlange, Helfer-API, Verwaltung | `server/internal/api/helfer*.go`, `kodier*.go`, `server/internal/store/helfer.go` |
| Helfer-Programm | `server/cmd/bobcine-helfer`, `server/internal/helfer` |
| Docker-Rolle | `BOBCINE_ROLE=helfer` in `server/docker-start.sh`, Vorlage `docker-compose.helfer.yml` |
| Web-Verwaltung | `server/cmd/bobcine/web/helfer.js` (+ Einbindung in `app.js`) |
| Windows-App | `desktop/windows/helfer*.go`, Einstellungen in `desktop/windows/seite` |

`bobcine-helfer` ist ein eigenes Programm aus dem Server-Modul, ohne cgo
(`CGO_ENABLED=0`), für `linux/amd64`, `linux/arm64` und `windows/amd64`. Die
Windows-App liefert `bobcine-helfer.exe` und `ffmpeg.exe`/`ffprobe.exe` mit und
startet den Helfer als Kindprozess.

## Lizenz

Neue Funktion `lizenz.Helfer = "helfer"`, ab **Plus**. Ohne Plus: Koppeln und
Holen antworten 402; die Verwaltung zeigt den Hinweis wie bei der
Hardware-Beschleunigung.

## Datenbank

```sql
CREATE TABLE IF NOT EXISTS helfer (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  schluessel_hash TEXT NOT NULL,      -- SHA-256 hex
  faehigkeiten TEXT NOT NULL,         -- JSON helferapi.Faehigkeiten
  pausiert_hier INTEGER NOT NULL DEFAULT 0,  -- in der Verwaltung angehalten
  pausiert_dort INTEGER NOT NULL DEFAULT 0,  -- meldet der Helfer selbst
  grund TEXT NOT NULL DEFAULT '',
  erstellt INTEGER NOT NULL,
  zuletzt INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS kodier_auftrag (
  id TEXT PRIMARY KEY,
  file_id TEXT NOT NULL,
  item_id TEXT NOT NULL,
  library_id TEXT NOT NULL,
  pfad TEXT NOT NULL,                 -- zum Prüfen, ob sich die Datei verändert hat
  groesse INTEGER NOT NULL,
  mtime INTEGER NOT NULL,
  ziel TEXT NOT NULL,                 -- hevc | h264
  original TEXT NOT NULL,             -- ersetzen | fassung
  status TEXT NOT NULL,               -- wartet, vergeben, laedt, kodiert, hochladen, pruefen, fertig, fehler, abgebrochen
  helfer_id TEXT NOT NULL DEFAULT '', -- '' oder 'nas'
  lease_bis INTEGER NOT NULL DEFAULT 0,
  anteil REAL NOT NULL DEFAULT 0,
  rest_sek INTEGER NOT NULL DEFAULT 0,
  versuche INTEGER NOT NULL DEFAULT 0,
  fehler TEXT NOT NULL DEFAULT '',
  prioritaet INTEGER NOT NULL DEFAULT 0,
  auto INTEGER NOT NULL DEFAULT 0,    -- von einer Regel eingereiht
  erstellt INTEGER NOT NULL,
  geaendert INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS kodier_auftrag_offen
  ON kodier_auftrag(file_id) WHERE status NOT IN ('fertig','fehler','abgebrochen');
```

Fertige, gescheiterte und abgebrochene Aufträge werden nach 30 Tagen
gelöscht. Kopplungscodes stehen nur im Arbeitsspeicher (10 Minuten, einmal).

## Ablauf je Auftrag auf dem Server

1. **Einreihen** (Verwaltung oder Regel): Datei aus der Datenbank, nie ein Pfad
   vom Gerät. Bild modern + Behälter alt → an `mkvEinreihen` weiterreichen.
   Bild alt → Kodier-Auftrag `wartet`. Pro Datei höchstens ein offener Auftrag.
2. **Holen**: ältester Auftrag mit höchster Priorität, der in `FreiBytes` passt
   (Quelle + Quelle×0,6 + 10 %). Spurplan per `umpacken.Lesen`/`Planen`.
   `XSUB` (passt nicht in MKV) → Auftrag `fehler` mit verständlichem Text.
3. **Quelle**: `http.ServeContent` auf die Datei (Range). Nur für den Helfer,
   dem der Auftrag gehört, nur solange die Lease läuft.
4. **Ergebnis**: Stücke nach `<dataDir>/helfer-eingang/<auftrag>.mkv`, nur am
   Ende anhängen (`?ab=` muss = aktuelle Grösse sein, sonst 409 mit Stand).
   Gesamtgrösse höchstens Quelle × 3.
5. **Fertig**: SHA-256 prüfen, dann in den Medienordner neben das Original
   als versteckte `.Name.bobcine-tmp.mkv` verschieben (kopieren, wenn anderes
   Volume), `kodieren.Pruefen`, dann unter `schwerMu` und `Nacheinander`
   austauschen – Bauweise wie `mkvErsetzen`:
   - **ersetzen** (Vorgabe): MKV an den Platz, Datei in der DB umhängen,
     Original in `.bobcine-papierkorb/` im selben Ordner; endgültig gelöscht
     nach `papierkorbTage` (Vorgabe 14) vom Hausmeister.
   - **fassung**: neue Datei `Name - HEVC.mkv` daneben; der Scan nimmt sie als
     zweite Fassung desselben Films auf (siehe `fassungen.go`).
   Gesehen-Status, Bewertung, Listen hängen am Titel und bleiben.
6. **Lease abgelaufen**: zurück auf `wartet`, Eingangsdatei weg, `versuche+1`.
   Nach 3 Versuchen `fehler`.

Protokoll: nie Titel oder Pfad (wie beim Umpacken), nur „Neu kodiert (XviD →
HEVC, nvenc, 12 min)".

## Verwaltungs-API (nur Besitzer)

Alle unter `/api/v1/admin/`. Texte kommen übersetzt (`tr`).

### Helfer

- `GET helfer` →
  ```json
  {"helfer":[{"id":"…","name":"Wohnzimmer-PC","system":"windows/amd64","version":"…",
    "docker":false,"online":true,"zuletzt":1765740000,"pausiert":false,
    "pausiertHier":false,"grund":"","gewaehlt":"nvenc",
    "kodierer":[{"verfahren":"nvenc","geraet":"NVIDIA GeForce RTX 3060","codecs":["hevc","h264"],"tempo":412.5}],
    "fehlversuche":[],
    "auftrag":"<auftragId oder leer>"}],
   "plus":true}
  ```
  `online` = letzter Kontakt vor höchstens 2 × HalloSek.
- `POST helfer/code` → `{"code":"K7PM-3QXD","gueltigBis":1765740600}`
- `PATCH helfer/{id}` `{"name":"…"}` und/oder `{"pausiert":true}` → 204
- `DELETE helfer/{id}` → 204 (Schlüssel ungültig, laufender Auftrag zurück auf `wartet`)

### Aufträge

- `GET kodieren` →
  ```json
  {"auftraege":[{"id":"…","fileId":"…","itemId":"…","titel":"Der Film (1999)",
    "name":"Der Film (1999).avi","von":"mpeg4","ziel":"hevc","original":"ersetzen",
    "status":"kodiert","anteil":0.42,"restSek":640,"helfer":"Wohnzimmer-PC",
    "verfahren":"nvenc","fehler":"","prioritaet":0,"erstellt":1765740000}],
   "zaehler":{"wartet":3,"laeuft":1,"fertig":12,"fehler":0}}
  ```
  Offene zuerst (laufende, dann wartende nach Priorität), dann die letzten 50 erledigten.
- `POST kodieren` `{"fileIds":[…]}` | `{"itemId":"…"}` | `{"alle":true}`, optional
  `"ziel":"hevc"|"h264"`, `"original":"ersetzen"|"fassung"` (sonst aus den
  Einstellungen) → `202 {"neu":4,"umpacken":2,"nichts":1}`
  (`umpacken` = an das bestehende Umpacken weitergereicht, `nichts` = schon modern).
  Mit `"alle":true` zusätzlich `"codec":"mpeg4"` möglich: nur Dateien mit diesem Bildcodec.
- `PATCH kodieren/{id}` `{"prioritaet":1}` → 204
- `POST kodieren/{id}/neu` → neu starten (`fehler`/`abgebrochen` → `wartet`, versuche=0)
- `DELETE kodieren/{id}` → abbrechen (läuft) bzw. aus der Liste entfernen (erledigt)
- `GET kodieren/kandidaten` →
  `{"gesamt":37,"codecs":[{"codec":"mpeg4","name":"DivX/XviD","anzahl":30,"bytes":…}],"dateien":[{"fileId","itemId","titel","name","codec","bytes"}]}`
  (höchstens 2000 Dateien)
- `GET kodieren/einstellungen`, `PUT kodieren/einstellungen`:
  ```json
  {"auto":false,"autoCodecs":["mpeg4","msmpeg4v3","wmv3","mpeg2video"],
   "ziel":"hevc","qualitaet":0,"original":"ersetzen","papierkorbTage":14,
   "nasRechnet":"nachts"}
  ```
  `nasRechnet`: `nie` | `nachts` (01–07 Uhr wie die Vorspann-Erkennung, nur wenn
  kein Helfer online ist) | `immer` (wenn kein Helfer online ist).
  `auto`: neue und vorhandene Dateien mit einem dieser Codecs reiht der Scan
  automatisch ein (wie `vob_auto.go`).
  `PUT` nimmt nur die Felder, die mitkommen (die Seite speichert jede
  Änderung sofort), und antwortet mit den Einstellungen plus `eingereiht`:
  Wird `auto` eingeschaltet (oder ändern sich bei laufender Automatik die
  Codecs), reiht der Server die passenden Dateien gleich ein und sagt, wie
  viele — die Seite zeigt es und lädt die Warteschlange neu.

Einstellungs-Schlüssel in `setting`: `kodieren.auto`, `kodieren.auto_codecs`,
`kodieren.ziel`, `kodieren.qualitaet`, `kodieren.original`,
`kodieren.papierkorb_tage`, `kodieren.nas_rechnet`.

## Helfer-Programm `bobcine-helfer`

```
bobcine-helfer erkennen [--ffmpeg P] [--json]       Kodierer erkennen, ausgeben
bobcine-helfer koppeln --server URL --code CODE [--name N] --konfig DATEI
bobcine-helfer laufen --konfig DATEI                 arbeiten, bis beendet
bobcine-helfer abmelden --konfig DATEI
bobcine-helfer version
```

Konfiguration (JSON, nur für den Benutzer lesbar):

```json
{"server":"http://192.168.1.10:8097","helferId":"…","schluessel":"…",
 "name":"Wohnzimmer-PC","arbeitsordner":"C:\\Users\\…\\AppData\\Local\\Bobcine\\Helfer",
 "verfahren":"auto","ffmpeg":"","ffprobe":"",
 "zeitfenster":{"an":false,"von":"22:00","bis":"07:00"},
 "pauseBeiBenutzung":false,"pauseBeiVollbild":true,"pausiert":false,
 "pauseWiedergabe":false}
```

Unter Windows steht der Schlüssel nicht im Klartext darin: Der Helfer
schützt ihn mit DPAPI (an das Windows-Konto gebunden) unter
`schluesselGeschuetzt` (Base64), in `schluessel` steht dann nur `dpapi`.
Die App sieht daran weiter, ob der Helfer gekoppelt ist, und leert
`schluessel` beim Abmelden. Eine ältere Datei mit Klartext-Schlüssel
schreibt der Helfer beim ersten Lesen geschützt neu. Eine auf ein anderes
Konto oder einen anderen PC kopierte Datei gilt dort nicht — dann neu
koppeln.

Der Helfer liest die Datei bei jeder Änderung neu (alle 2 s auf mtime
schauen) – so steuert die Windows-App Pause, Zeitfenster und Verfahren.
Felder, die er nicht kennt, lässt er beim Schreiben (koppeln, abmelden)
stehen; die App macht es umgekehrt genauso.

Zwei Pausen, zwei Felder: `pausiert` setzt und löscht nur der Mensch
(„Pausieren" in der App, Grund `hand`). `pauseWiedergabe` setzt die
Windows-App, solange ihr eigener Player einen Film abspielt, und nimmt es
danach zurück (Grund `wiedergabe`). Der Helfer ruht, wenn eines davon
gesetzt ist; `hand` geht als Grund vor.

Stand (JSON, schreibt der Helfer höchstens jede Sekunde nach `<konfig>.stand.json`,
also `helfer.json.stand.json`, atomar über eine temporäre Datei; die App
liest zur Sicherheit auch `helfer.stand.json` und nimmt den neueren):

```json
{"zustand":"arbeitet","grund":"","verbunden":true,"server":"…","name":"…",
 "kodierer":[…],"gewaehlt":"nvenc",
 "fehlversuche":[{"verfahren":"amf","geraet":"AMD Radeon …","grund":"treiber_alt","treiber":"…","text":"…"}],
 "auftrag":{"id":"…","titel":"Der Pate (1972)","schritt":"kodieren","anteil":0.42,"restSek":640,"verfahren":"nvenc"},
 "zuletzt":{"titel":"Matrix (1999)","zeit":1765739000,"ok":true},"fertigHeute":2,"heuteTag":"2026-12-15",
 "fehler":"","zeit":1765740000}
```

`fehlversuche`: Grafikkarten, die im Rechner stecken (Windows: WMI, Linux:
nvidia-smi bzw. das Render-Gerät), beim Probe-Kodieren aber scheiterten — mit
Grund (`treiber_alt`, `kein_treiber`, `nicht_faehig`, `besetzt`, `zeit`,
`ffmpeg`, `unbekannt`), bei `treiber_alt` der Mindesttreiber, den FFmpeg
nennt. Dieselbe Liste geht in `Faehigkeiten.fehlversuche` an den Server;
Verwaltung und App zeigen „… wird nicht benutzt: Grafiktreiber zu alt".
`auftrag.titel` schickt der Server mit dem Auftrag (`Auftrag.titel`), nur zur
Anzeige — Pfade bleiben auf dem Server.

Das Windows-FFmpeg ist ein Bau mit NVENC-Schnittstelle 13.0 (FFmpeg 8.1,
Treiber ab 570): Ab FFmpeg 9 verlangt NVENC Treiber 610, die es für die
GTX-10er-Reihe (Pascal) nicht mehr gibt.

`zustand`: `bereit` (wartet auf Arbeit), `arbeitet`, `pausiert` (mit `grund`:
`hand`, `wiedergabe`, `zeitfenster`, `benutzung`, `vollbild`, `platz`, `verwaltung`),
`getrennt` (Server nicht erreichbar), `entkoppelt` (Schlüssel widerrufen).

Docker: `BOBCINE_ROLE=helfer` startet `bobcine-helfer laufen` mit
`/data/helfer.json`; beim ersten Start mit `BOBCINE_SERVER_URL` und
`BOBCINE_KOPPLUNGSCODE` koppelt er vorher selbst.

Beim Beenden (Signal, Fenster der App zu und „mit Windows beenden") gibt der
Helfer einen laufenden Auftrag sauber zurück: Puls ist nicht nötig, der
Server merkt es spätestens nach der Lease; besser `POST fehler` mit
`wiederholbar:true` und Text „Helfer beendet".

## Abnahme

Siehe Auftrag (Abschnitt „Fehlerfälle, Tests und Abnahme").
