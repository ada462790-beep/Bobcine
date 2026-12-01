// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

// TMDb-Sammlungen für NFO- und Emby-Reihen nachholen (Issue #3).
//
// Reihen aus NFO-Sets und aus der Übernahme aus Emby haben oft keine
// eigene TMDb-Kennung. Welche Sammlung sie meinen, steht bei TMDb an
// jedem Film (belongs_to_collection); der Metadaten-Lauf merkt sich das
// seit Stand 20 je Film (store/film_sammlung.go). Für Filme, die schon
// vorher zugeordnet waren, fragt Bobcine es hier im Hintergrund nach —
// ohne einen neuen vollen Metadaten-Lauf.
//
// Je Reihe nur so viele Filme, bis feststeht, welche Sammlung gilt
// (store.SammlungOffen) — bei einem Film einer, sonst meist zwei. Eine
// Anfrage nach der anderen, mit Pause dazwischen und durch dieselbe
// Bremse wie alle Anfragen an TMDb; nach Fehlern eine längere Pause, nach
// mehreren hintereinander Schluss bis zum nächsten Anstoss. Es läuft mit
// dem Vorabholen (ReihenEinzelnVorholen): beim Start und nach einem Lauf
// der Metadaten, nie in Abständen im Leerlauf. Was einmal geprüft ist,
// wird nicht wieder gefragt.
//
// An TMDb geht nur die Kennung des Films.

import (
	"context"
	"strings"
	"time"

	"bobcine/internal/store"
)

// reiheSammlungPause: Luft zwischen zwei Filmen (Variable für Tests).
var reiheSammlungPause = time.Second

// sammlungenNachholenLauf: ein Durchgang über alle NFO- und Emby-Reihen,
// deren Sammlung noch offen ist.
func (s *Server) sammlungenNachholenLauf(ctx context.Context) {
	if s.meta == nil || !s.meta.Ready() {
		return
	}
	offen, err := s.st.SammlungenOffen(ctx)
	if err != nil || len(offen) == 0 {
		return
	}
	geprueft, fehler, erste := 0, 0, true
	defer func() {
		if geprueft > 0 {
			// Die Liste der Reihen rechnet neu: Eine Reihe mit einem Film
			// kann jetzt fehlende Filme haben (reihe_einzeln.go).
			s.antworten.vergessen("/api/v1/collections")
			s.log.Info("filmreihen: sammlungen bei tmdb nachgefragt", "filme", geprueft)
		}
	}()
	for _, r := range offen {
		stimmen := make(map[string]int, len(r.Stimmen))
		for k, v := range r.Stimmen {
			stimmen[k] = v
		}
		rest := r.Offen
		for len(rest) > 0 && store.SammlungOffen(stimmen, len(rest), r.N) {
			f := rest[0]
			rest = rest[1:]
			if !erste && !warten(ctx, reiheSammlungPause) {
				return
			}
			erste = false
			tctx, ende := context.WithTimeout(ctx, 30*time.Second)
			sammlung, err := s.meta.FilmSammlung(tctx, f.TMDb)
			ende()
			if err != nil && strings.Contains(err.Error(), "nicht gefunden") {
				// TMDb kennt den Film nicht (mehr): zählt wie ohne Sammlung.
				sammlung, err = "", nil
			}
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				s.log.Warn("filmreihen: sammlung bei tmdb", "err", err)
				if fehler++; fehler >= reiheVorholenFehlerHoechstens {
					s.log.Warn("filmreihen: tmdb antwortet nicht, später wieder")
					return
				}
				if !warten(ctx, reiheVorholenFehlerPause) {
					return
				}
				continue
			}
			fehler = 0
			if s.st.FilmSammlungMerken(ctx, f.ItemID, sammlung, "tmdb") != nil {
				return
			}
			geprueft++
			if sammlung != "" {
				stimmen[sammlung]++
			}
		}
	}
}
