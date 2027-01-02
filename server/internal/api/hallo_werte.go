// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"sync"
	"time"
)

// Was /hello aus der Datenbank braucht, ohne auf sie zu warten.
//
// An /hello entscheiden die Apps, ob der Server da ist, und sie geben ihm nur
// wenige Sekunden. Auf einem kleinen NAS ist die Datenbank manchmal länger
// beschäftigt (ein Suchlauf, viele Bilder auf einmal) — dann hielten alle
// Geräte den Server für ausgeschaltet, obwohl er lief. Darum gilt nach einer
// Viertelsekunde, was zuletzt galt; die Frage läuft weiter und bringt den
// neuen Stand für das nächste Mal.

const halloGeduld = 250 * time.Millisecond

type halloWerte struct {
	mu       sync.Mutex
	da       bool
	name     string
	besitzer bool
	laeuft   chan struct{} // geht zu, wenn die laufende Frage beantwortet ist
}

func (s *Server) halloAusDatenbank(ctx context.Context) (name string, besitzer bool) {
	w := &s.hallo
	w.mu.Lock()
	// Ohne Besitzer immer frisch: Gleich nach dem Einrichten fragt die App, ob
	// es geklappt hat.
	if !w.da || !w.besitzer {
		w.mu.Unlock()
		name, besitzer, err := s.st.HalloWerte(ctx)
		if err == nil {
			w.mu.Lock()
			w.name, w.besitzer, w.da = name, besitzer, true
			w.mu.Unlock()
		}
		return name, besitzer
	}
	if w.laeuft == nil {
		fertig := make(chan struct{})
		w.laeuft = fertig
		go func() {
			ctx, ab := context.WithTimeout(context.Background(), time.Minute)
			defer ab()
			name, besitzer, err := s.st.HalloWerte(ctx)
			w.mu.Lock()
			if err == nil {
				w.name, w.besitzer = name, besitzer
			}
			w.laeuft = nil
			w.mu.Unlock()
			close(fertig)
		}()
	}
	fertig := w.laeuft
	w.mu.Unlock()

	wecker := time.NewTimer(halloGeduld)
	defer wecker.Stop()
	select {
	case <-fertig:
	case <-wecker.C:
	case <-ctx.Done():
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.name, w.besitzer
}
