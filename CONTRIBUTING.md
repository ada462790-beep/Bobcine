# Mitarbeit an Bobcine

Bobcine ist ab Version 0.1.44 **proprietäre Software** (siehe
[LICENSE](LICENSE)). Der Quelltext ist einsehbar, aber nicht frei nutzbar, und Beiträge von
aussen nehmen wir **nur mit einer vorherigen schriftlichen Vereinbarung**
an — etwa einem Arbeits- oder Werkvertrag, der die Rechte an dem Beitrag
den Bobcine-Autoren überträgt. Pull-Requests ohne eine solche Vereinbarung
werden ungelesen geschlossen. Die bisherige Beitragsvereinbarung
([CLA.md](CLA.md)) bleibt als Archiv für Beiträge bis v0.1.43. *English: Bobcine is proprietary software.
We only accept contributions under a prior written agreement; unsolicited
pull requests are closed without review.*

Diese Seite beschreibt die Regeln für alle, die mit einer solchen
Vereinbarung am Code arbeiten.

## Fehler, Wünsche, Sicherheitslücken

- **Fehler und Wünsche** zu den veröffentlichten Programmen gehören in ein
  [Issue](https://github.com/ada462790-beep/bobcine-releases/issues)
  im öffentlichen Release-Repository.
- **Sicherheitslücken nie öffentlich melden**, sondern vertraulich wie in
  [SECURITY.md](SECURITY.md) beschrieben.
- Es gilt der [Verhaltenskodex](CODE_OF_CONDUCT.md).

## Ablauf

1. Einen Zweig anlegen, ändern.
2. Lokal prüfen (siehe unten) — dieselben Prüfungen laufen im Pull-Request.
3. Pull-Request gegen `main` öffnen und die Vorlage ausfüllen.

In Pull-Requests laufen „Prüfen" und „Apps übersetzen" (nur bei Änderungen
unter `android/` oder `apple/`) — beide nur mit Leserechten und ohne
Geheimnisse.

## Lokal prüfen

```bash
# Server: bauen, prüfen, testen (Go 1.24; FFmpeg für die Umwandlungstests)
cd server && gofmt -l . | grep -v '^vendor/'   # darf nichts ausgeben
go vet ./... && go test -mod=vendor ./...
cd ..

# App und Server passen zusammen, Übersetzungen vollständig, Adressen da
for t in sprache_pruefen schnittstelle_pruefen adressen_pruefen \
         sprache_apple_pruefen sprache_android_pruefen; do
  python3 tools/$t.py
done

# Die Web-App ist reines JavaScript ohne Bauschritt — als Modul prüfen
for f in server/cmd/bobcine/web/*.js; do node --input-type=module --check < "$f"; done
```

Die Android-Apps baut `gradle :app:assembleDebug` (braucht das
Android-SDK), die Apple-Apps `cd apple && xcodegen` (braucht einen Mac).
Ohne beides genügt ein Push deines Zweigs: `.github/workflows/apps.yml`
übersetzt dort alles.

## Regeln

### Sprache im Code

- **Kommentare und Bezeichner sind deutsch** — Funktionen, Variablen,
  Dateinamen, Testnamen (`TestSerieBleibtNachUmbenennung`,
  `fassungWaehlen`). Umlaute in Bezeichnern umschreiben (`ae`, `oe`,
  `ue`), in Kommentaren und Texten normal schreiben.
- Kommentare erklären das **Warum**, nicht das Was.
- Schweizer Rechtschreibung im Quelltext: `ss` statt `ß`.

### Übersetzungen: alle fünf Sprachen

Jeder sichtbare Text steht in allen fünf Sprachen: **Deutsch (Schweiz)** als
Quelle, **Deutsch (Deutschland)**, **Deutsch (Österreich)**, **Englisch
(USA)** und **Englisch (Vereinigtes Königreich)**. Nichts Deutsches fest
verdrahten.

| Teil | Wo | Regeln |
|---|---|---|
| Web-App | `tr('…')`, Kataloge in `server/cmd/bobcine/web/sprachen/` | [BEGRIFFE.md](server/cmd/bobcine/web/sprachen/BEGRIFFE.md) |
| Server-Meldungen | `tr(w, …)`, Katalog in `server/internal/sprache/` | |
| Apple | `apple/Sprache/*.xcstrings`, BobcineKit eigener Katalog | [apple/BEGRIFFE.md](apple/BEGRIFFE.md) |
| Android | `values*/strings.xml`, Kern-Sätze in `bobcine-core/…/Texte.kt` | [android/BEGRIFFE.md](android/BEGRIFFE.md) |

Die Prüfskripte oben finden fehlende Übersetzungen, fest verdrahtete
Texte und ß-Wörter ohne Eintrag für Deutschland und Österreich.

### Datenschutz: die Verwaltung sieht nie, wer was schaut

Das ist die wichtigste Regel in Bobcine, und Tests sichern sie ab (siehe
„Die Datenschutz-Zusage im Code" im [README](README.md) und
[DATENSCHUTZ.md](DATENSCHUTZ.md)):

- Keine Abfrage über mehrere Profile hinweg auf Fortschritt, Bewertungen
  oder Merkliste; kein `count`/`sum`/`GROUP BY` auf diesen Tabellen.
- Kein Wiedergabe-Verlauf, keine Uhrzeiten, die mit Schauen zusammenhängen.
- Die Verwaltung bekommt bei laufenden Wiedergaben nur die Last — nie
  Titel, Person, Gerät, Ort oder Startzeit. Auch nicht im Protokoll, nicht
  in Dateinamen, nicht in Zwischendateien.
- Zugangsschlüssel nie in Adressen.
- Keine Telemetrie, keine Aufrufe zu Diensten, die die Verwaltung nicht
  ausdrücklich eingerichtet hat.

Ein Pull-Request, der einen dieser Tests lockert oder löscht, wird nicht
aufgenommen.

### Port 8097

Bobcine hört auf **8097** (HTTPS: 8920) — überall: Server, Abbild, Apps,
Beispiele, Doku. Den Port von Emby und Jellyfin bitte nirgends hinschreiben,
auch nicht in Kommentaren; „Prüfen" schlägt sonst fehl.

### Lizenzkopf

Jede neue Quelldatei (`.go`, `.swift`, `.kt`, `.kts`, `.js`, `.css`,
`.html`, `.py`, `.sql`) beginnt mit dem proprietären Kopf, etwa für Go:

```go
// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary
```

Copyright-Inhaber ist immer „Die Bobcine-Autoren", nicht eine einzelne
Person. Der Ablauf „Prüfen" findet Dateien ohne diesen Kopf und solche, die
noch den alten AGPL-Kopf tragen. Fremder Code (`server/vendor/` und
Ähnliches) behält seinen eigenen Kopf.

### Nichts Persönliches

Keine echten Namen, E-Mail-Adressen, Heimnetz-Adressen oder Pfade aus
deinem Rechner in Code, Tests oder Beispielen. Testprofile heissen „Alex",
„Mara", „Jonas" …; Adressen sind Beispiele wie `192.168.1.20` oder
`meinserver.example`.

### Abhängigkeiten

Der Server kommt mit der Standardbibliothek und SQLite aus; Abhängigkeiten
liegen in `server/vendor/`. Eine neue Abhängigkeit (auch in den Apps oder
der Web-App) bitte vorher besprechen — und ihre Lizenz prüfen: Bobcine wird
proprietär weitergegeben. Nichts unter GPL oder AGPL in eigenen Programmcode
linken; LGPL nur dynamisch gelinkt und austauschbar. Jede neue Abhängigkeit
kommt mit Lizenz und Pflichten in [DRITTSOFTWARE.md](DRITTSOFTWARE.md) und
[THIRD_PARTY.md](THIRD_PARTY.md). GitHub-Actions werden
auf einen Commit festgenagelt (`uses: …@<sha> # vX.Y.Z`).

### Commits

Kleine, in sich geschlossene Commits mit einer Nachricht, die sagt, was
sich ändert und warum — gern auf Deutsch, Englisch geht auch.
