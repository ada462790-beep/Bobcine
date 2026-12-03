// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import "net/http"

// „Teil 2 von 5" auf der Titelseite eines Films in einer Reihe.
//
// GET /items/{id} schickt dazu reiheTeil: {nummer, gesamt}. Gezählt wird
// wie auf der Seite der Reihe (GET /collections/{id}): Kennt der Server die
// Teile der TMDb-Sammlung, ist es deren Reihenfolge samt den Filmen, die
// diesem Profil fehlen (gesamt = teileGesamt); sonst die vorhandenen Filme
// der Reihe, wie die Reihe sie ordnet (gesamt = anzahl). Die Titelseite
// wartet dafür nie auf TMDb: Ohne Zwischenspeicher zählt sie nur, was da ist.

type reiheTeil struct {
	Nummer int `json:"nummer"`
	Gesamt int `json:"gesamt"`
}

// reiheTeilFuer: der Platz des Films itemID in seiner Reihe rh (aus
// reiheZumTitel). nil, wenn er sich nicht sagen lässt oder die Reihe nur
// einen Film zählt.
func (s *Server) reiheTeilFuer(r *http.Request, itemID string, rh *reiheAntwort) *reiheTeil {
	if rh == nil {
		return nil
	}
	reihenfolge := make([]string, 0, len(rh.Items))
	for _, v := range rh.Items {
		reihenfolge = append(reihenfolge, v.ID)
	}
	if x, err := s.st.ReiheVon(r.Context(), itemID); err == nil && x != nil {
		if sammlung := x.TMDbSammlung(); sammlung != "" {
			// Nur aus dem Zwischenspeicher — reiheTeileLesen würde ohne
			// ihn bis zu reiheTMDbWarten auf TMDb warten.
			if z, err := s.st.ReiheTMDbLesen(r.Context(), sammlung); err == nil && z != nil {
				a := *rh
				s.reiheFehlendErgaenzen(r, x, &a)
				if len(a.Reihenfolge) > 0 {
					reihenfolge = a.Reihenfolge
				}
			}
		}
	}
	if len(reihenfolge) < 2 {
		return nil
	}
	for i, id := range reihenfolge {
		if id == itemID {
			return &reiheTeil{Nummer: i + 1, Gesamt: len(reihenfolge)}
		}
	}
	return nil
}
