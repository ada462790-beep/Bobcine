<!--
Bitte kurz ausfüllen. Englisch geht auch. Beiträge nur mit vorheriger
schriftlicher Vereinbarung (siehe CONTRIBUTING.md).
-->

## Was ändert sich und warum?

<!-- Ein, zwei Sätze. Gehört ein Issue dazu: „Behebt #…" -->

## Wie geprüft?

- [ ] `go vet ./...` und `go test -mod=vendor ./...` (in `server/`)
- [ ] `tools/*_pruefen.py` (Übersetzungen, Schnittstelle, Adressen)
- [ ] Von Hand ausprobiert (Browser / App / Gerät):

## Regeln

- [ ] Sichtbare Texte stehen in allen fünf Sprachen (de-CH, de-DE, de-AT, en-US, en-GB)
- [ ] Die Verwaltung erfährt dadurch nicht, wer was schaut (siehe CONTRIBUTING.md)
- [ ] Neue Quelldateien tragen den proprietären Kopf („Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.")
- [ ] Neue fremde Abhängigkeiten stehen mit Lizenz in DRITTSOFTWARE.md und THIRD_PARTY.md
