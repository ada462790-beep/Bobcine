// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Obergrenze für das Wandeln von Untertiteln.
//
// Jede Untertitelspur, die noch nicht fertig daliegt, kostet einen
// FFmpeg-Lauf, der die ganze Datei liest. Ein Gast, der nacheinander die
// Untertitel vieler Filme anfragt, startete früher für jede Datei einen
// eigenen Lauf — in einer Prüfung 59 gleichzeitig, und das NAS stand. Jetzt
// laufen alle Wege (Herausziehen im Hintergrund, Rückfall in der Anfrage,
// Untertitel-Dateien daneben) über dieselben wenigen Plätze, mit
// niedrigster Priorität, und ein Lauf, auf den niemand mehr wartet, hört auf.

import (
	"context"
	"sync"
)

// untertitelGleichzeitig: so viele FFmpeg-Läufe für Untertitel höchstens
// zugleich, im ganzen Server.
const untertitelGleichzeitig = 3

var untertitelPlaetze = make(chan struct{}, untertitelGleichzeitig)

// untertitelPlatz wartet auf einen freien Platz. Das Ergebnis gibt ihn
// wieder frei. Wird ctx vorher abgebrochen, gibt es keinen Platz.
func untertitelPlatz(ctx context.Context) (func(), error) {
	select {
	case untertitelPlaetze <- struct{}{}:
		var einmal sync.Once
		return func() { einmal.Do(func() { <-untertitelPlaetze }) }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// vttEinmal sorgt dafür, dass dieselbe Spur nur einmal gewandelt wird,
// auch wenn sie mehrere Anfragen zugleich wollen. Der Lauf hängt an keiner
// einzelnen Anfrage: Er hört erst auf, wenn alle Wartenden gegangen sind.
type vttEinmal struct {
	mu      sync.Mutex
	laufend map[string]*vttLauf
}

type vttLauf struct {
	fertig    chan struct{}
	inhalt    []byte
	err       error
	wartende  int
	abbrechen context.CancelFunc
}

var vttEinmalig = &vttEinmal{laufend: map[string]*vttLauf{}}

// tun liefert das Ergebnis von erzeugen für schluessel — von einem schon
// laufenden Aufruf, sonst von einem neuen. ctx ist der des Wartenden.
func (e *vttEinmal) tun(ctx context.Context, schluessel string,
	erzeugen func(context.Context) ([]byte, error)) ([]byte, error) {
	e.mu.Lock()
	l, da := e.laufend[schluessel]
	if !da {
		lctx, ab := context.WithCancel(context.WithoutCancel(ctx))
		l = &vttLauf{fertig: make(chan struct{}), abbrechen: ab}
		e.laufend[schluessel] = l
		go func() {
			defer ab()
			l.inhalt, l.err = erzeugen(lctx)
			e.mu.Lock()
			if e.laufend[schluessel] == l {
				delete(e.laufend, schluessel)
			}
			e.mu.Unlock()
			close(l.fertig)
		}()
	}
	l.wartende++
	e.mu.Unlock()

	select {
	case <-l.fertig:
		e.mu.Lock()
		l.wartende--
		e.mu.Unlock()
		return l.inhalt, l.err
	case <-ctx.Done():
		e.mu.Lock()
		l.wartende--
		if l.wartende == 0 {
			// Niemand wartet mehr: aufhören und vergessen, damit die
			// nächste Anfrage frisch beginnt statt einen Abbruch zu erben.
			l.abbrechen()
			if e.laufend[schluessel] == l {
				delete(e.laufend, schluessel)
			}
		}
		e.mu.Unlock()
		return nil, ctx.Err()
	}
}
