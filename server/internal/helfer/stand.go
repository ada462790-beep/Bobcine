// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"bobcine/internal/helferapi"
)

// Zustände in Stand.Zustand.
const (
	ZustandBereit     = "bereit"     // wartet auf Arbeit
	ZustandArbeitet   = "arbeitet"   // ein Auftrag läuft
	ZustandPausiert   = "pausiert"   // mit Grund
	ZustandGetrennt   = "getrennt"   // Server nicht erreichbar
	ZustandEntkoppelt = "entkoppelt" // Schlüssel widerrufen
)

// Gründe in Stand.Grund (und HalloAnfrage.Grund).
const (
	GrundHand        = "hand"
	GrundZeitfenster = "zeitfenster"
	GrundBenutzung   = "benutzung"
	GrundVollbild    = "vollbild"
	GrundPlatz       = "platz"
	GrundVerwaltung  = "verwaltung" // in der Verwaltung des Servers angehalten
	GrundPlus        = "plus"       // der Server hat kein Bobcine Plus (402)
	GrundWiedergabe  = "wiedergabe" // die Windows-App spielt gerade einen Film
)

// StandAuftrag: der laufende Auftrag.
type StandAuftrag struct {
	ID        string  `json:"id"`
	Titel     string  `json:"titel,omitempty"` // vom Server, nur zur Anzeige
	Schritt   string  `json:"schritt"`         // laden, kodieren, hochladen
	Anteil    float64 `json:"anteil"`
	RestSek   int     `json:"restSek"`
	Verfahren string  `json:"verfahren"`
}

// StandZuletzt: der zuletzt abgeschlossene Auftrag — damit man auch
// hinterher sieht, dass der Helfer etwas getan hat.
type StandZuletzt struct {
	Titel  string `json:"titel,omitempty"`
	Zeit   int64  `json:"zeit"` // Unix-Sekunden
	Ok     bool   `json:"ok"`
	Fehler string `json:"fehler,omitempty"`
}

// fertigZaehlen zählt einen fertigen Film für heute (Ortszeit).
func (s *Stand) fertigZaehlen(jetzt time.Time) {
	tag := jetzt.Format("2006-01-02")
	if s.HeuteTag != tag {
		s.HeuteTag, s.FertigHeute = tag, 0
	}
	s.FertigHeute++
}

// Stand: was der Helfer gerade tut, für die Windows-App (Format im
// Bauplan).
type Stand struct {
	Zustand   string               `json:"zustand"`
	Grund     string               `json:"grund"`
	Verbunden bool                 `json:"verbunden"`
	Server    string               `json:"server"`
	Name      string               `json:"name"`
	Kodierer  []helferapi.Kodierer `json:"kodierer"`
	Gewaehlt  string               `json:"gewaehlt"`
	// Fehlversuche: Grafikkarten, die da sind, aber nicht kodieren
	// konnten, mit Grund (die App zeigt ihn an).
	Fehlversuche []helferapi.Fehlversuch `json:"fehlversuche,omitempty"`
	Auftrag      *StandAuftrag           `json:"auftrag"`
	Fehler       string                  `json:"fehler"`
	// Zuletzt: der letzte abgeschlossene Auftrag; FertigHeute: wie viele
	// Filme am Tag HeuteTag fertig wurden (seit der Helfer läuft).
	Zuletzt     *StandZuletzt `json:"zuletzt,omitempty"`
	FertigHeute int           `json:"fertigHeute,omitempty"`
	HeuteTag    string        `json:"heuteTag,omitempty"`
	Zeit        int64         `json:"zeit"`
}

// standSchreiber hält den Stand und schreibt ihn höchstens einmal je
// Sekunde — und mindestens alle 30 Sekunden, damit man an „zeit" sieht,
// dass der Helfer noch lebt (Docker-Gesundheitsprüfung).
type standSchreiber struct {
	pfad string

	mu        sync.Mutex
	s         Stand
	geaendert bool

	schreibMu sync.Mutex
	letztes   time.Time
}

func neuerStandSchreiber(pfad string) *standSchreiber {
	return &standSchreiber{pfad: pfad, s: Stand{Zustand: ZustandBereit, Kodierer: []helferapi.Kodierer{}}}
}

// aendern ändert den Stand; geschrieben wird beim nächsten Takt.
func (w *standSchreiber) aendern(f func(*Stand)) {
	w.mu.Lock()
	vorher, _ := json.Marshal(w.s)
	f(&w.s)
	nachher, _ := json.Marshal(w.s)
	if string(vorher) != string(nachher) {
		w.geaendert = true
	}
	w.mu.Unlock()
}

func (w *standSchreiber) lesen() Stand {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.s
	if s.Auftrag != nil {
		a := *s.Auftrag
		s.Auftrag = &a
	}
	return s
}

// laufen schreibt jede Sekunde, wenn sich etwas geändert hat.
func (w *standSchreiber) laufen(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.mu.Lock()
			faellig := w.geaendert
			w.mu.Unlock()
			w.schreibMu.Lock()
			alt := time.Since(w.letztes) >= 30*time.Second
			w.schreibMu.Unlock()
			if faellig || alt {
				_ = w.schreiben()
			}
		}
	}
}

// schreiben schreibt sofort (atomar).
func (w *standSchreiber) schreiben() error {
	w.schreibMu.Lock()
	defer w.schreibMu.Unlock()
	w.mu.Lock()
	w.s.Zeit = time.Now().Unix()
	b, err := json.MarshalIndent(w.s, "", "  ")
	w.geaendert = false
	w.mu.Unlock()
	if err != nil {
		return err
	}
	w.letztes = time.Now()
	return atomarSchreiben(w.pfad, append(b, '\n'), 0o600)
}

func kurzWarten(versuch int) {
	time.Sleep(time.Duration(versuch+1) * 25 * time.Millisecond)
}
