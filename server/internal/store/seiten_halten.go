// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Die Datenbank im Arbeitsspeicher halten, ohne die Platten zu wecken.
//
// SQLite verwirft den Seitenvorrat einer Verbindung ganz, sobald eine
// andere Verbindung etwas schreibt — und Bobcine schreibt ständig ein
// wenig (Protokoll, Fortschritt, „zuletzt gesehen"). Gelesen wird darum
// fast immer aus dem Datei-Speicher des Systems. Den räumt eine NAS nach
// ein paar Stunden Ruhe für anderes; dann las die Startseite Hunderte
// Seiten einzeln von einer eben erst anlaufenden Platte — 5 bis 20
// Sekunden für Startseite und Filmreihen.
//
// Darum:
//   - Beim Start wird die Datei einmal am Stück gelesen (die Platten
//     laufen dann ohnehin). Am Stück dauert das bei 100 MB etwa eine
//     Sekunde; einzeln verstreut wären es Minuten.
//   - Danach berührt Bobcine alle paar Minuten die Seiten, die noch im
//     Speicher liegen — nur diese. Wer oft gebraucht wird, wird nicht
//     verdrängt. Was schon verdrängt wurde, liest das Halten nie selbst
//     nach: Es fragt das System vorher, was im Speicher liegt (mincore).
//     So schlafen die Platten im Leerlauf weiter.
//   - Nach langer Ruhe oder wenn eine Anfrage kommt, nachdem ein guter Teil
//     verdrängt wurde (vorwaermen.go), liest Bobcine die Datei noch einmal
//     am Stück — dann laufen die Platten wegen der Anfrage ohnehin an.
//   - Läuft Hintergrundarbeit, die die Platten ohnehin beschäftigt (FFmpeg
//     beim Umpacken, Neu kodieren, Durchlauf), und hat sie die Datenbank
//     verdrängt, lädt das Halten sie gleich wieder am Stück — sonst wartete
//     die nächste Anfrage darauf. Wer das meldet, sagt PlattenWachVon.
//
// Nur unter Linux (seiten_halten_linux.go); anderswo tut es nichts.

import (
	"context"
	"time"
)

const (
	// haltenAlle: so oft werden die Seiten im Speicher berührt.
	haltenAlle = 4 * time.Minute
	// vorladenBis: grössere Datenbanken werden nicht ganz vorgeladen —
	// sie würden einer kleinen NAS den Speicher füllen.
	vorladenBis = 512 << 20
	// vorladenUnter: nach langer Ruhe wird nur vorgeladen, wenn weniger
	// als dieser Anteil noch im Speicher liegt.
	vorladenUnter = 0.8
)

// haltDateien: die Datenbank und ihr Schreibprotokoll.
func (s *Store) haltDateien() []string {
	if s.pfad == "" || s.pfad == ":memory:" {
		return nil
	}
	return []string{s.pfad, s.pfad + "-wal"}
}

// dateiVorladen liest eine Datei am Stück, damit sie im Datei-Speicher
// liegt. Grössere als vorladenBis bleiben, wie sie sind.
func dateiVorladen(ctx context.Context, pfad string) {
	f, zu, err := nebenherOeffnen(pfad)
	if err != nil {
		return
	}
	defer zu()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > vorladenBis {
		return
	}
	puffer := make([]byte, 1<<20)
	for ab := int64(0); ctx.Err() == nil; ab += int64(len(puffer)) {
		if _, err := f.ReadAt(puffer, ab); err != nil {
			return // io.EOF: fertig
		}
	}
}

// vorladen: die Datenbank am Stück lesen. immer=false: nur, wenn ein
// guter Teil nicht mehr im Speicher liegt (und sich das feststellen lässt).
func (s *Store) vorladen(ctx context.Context, immer bool) {
	for _, p := range s.haltDateien() {
		if !immer {
			anteil, ok := imSpeicherAnteil(p)
			if !ok || anteil >= vorladenUnter {
				continue
			}
		}
		dateiVorladen(ctx, p)
	}
}

// PlattenWachVon: f meldet, ob gerade Hintergrundarbeit die Platten
// beschäftigt (stream.PlattenWach). Vor SeitenHalten setzen.
func (s *Store) PlattenWachVon(f func() bool) { s.plattenWach = f }

// SeitenHalten berührt bis zum Ende von ctx alle haltenAlle die Seiten
// der Datenbank, die noch im Speicher liegen. Liest nie von der Platte —
// ausser die Platten laufen wegen Hintergrundarbeit ohnehin (PlattenWachVon)
// und ein guter Teil wurde verdrängt.
func (s *Store) SeitenHalten(ctx context.Context) {
	if !seitenHaltenMoeglich {
		return
	}
	t := time.NewTicker(haltenAlle)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.haltenDurchgang(ctx)
	}
}

// haltenDurchgang: ein Durchgang von SeitenHalten.
func (s *Store) haltenDurchgang(ctx context.Context) {
	for _, p := range s.haltDateien() {
		if ctx.Err() != nil {
			return
		}
		seitenBeruehren(p)
	}
	if s.plattenWach != nil && s.plattenWach() && s.verdraengt() {
		s.waermenAnstossen(true)
	}
}
