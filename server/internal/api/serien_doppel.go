// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"net/http"

	"bobcine/internal/store"
)

// Doppelte Serien: zwei Serien derselben Mediathek mit derselben TMDb-
// Kennung, deren Ordner verschiedene Jahre nennen und die dieselben Folgen
// haben („Doctor Who (1963)" und „Doctor Who (2005)", beide mit S01E01). Der Hausmeister legt sie nicht mehr still zusammen
// (store/serien_doppel.go); Aufräumen zeigt sie mit „Zusammenlegen" und
// „Getrennt lassen".

func (s *Server) serienDoppel(r *http.Request, darf map[string]bool) []store.SerienDoppel {
	alle, err := s.st.SerienDoppelVorschlaege(r.Context())
	if err != nil {
		return []store.SerienDoppel{}
	}
	out := []store.SerienDoppel{}
	for _, d := range alle {
		if darf != nil {
			it, err := s.st.Item(r.Context(), d.A.ID)
			if err != nil || !darf[it.LibraryID] {
				continue
			}
		}
		out = append(out, d)
	}
	return out
}

// adminSerienDoppel: {"von","nach","aktion":"zusammen"|"getrennt"}.
// „zusammen" legt von in nach; „getrennt" merkt sich, dass beide bleiben.
func (s *Server) adminSerienDoppel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Von    string `json:"von"`
		Nach   string `json:"nach"`
		Aktion string `json:"aktion"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	// Beide nur in Mediatheken, die man verwalten darf.
	for _, id := range []string{in.Von, in.Nach} {
		if _, err := s.visibleItem(r, id); err != nil {
			failErr(w, err)
			return
		}
	}
	var err error
	switch in.Aktion {
	case "zusammen":
		err = s.st.SerienDoppelZusammenlegen(r.Context(), in.Von, in.Nach)
	case "getrennt":
		err = s.st.SerienGetrenntLassen(r.Context(), in.Von, in.Nach)
	default:
		fail(w, http.StatusBadRequest, "zusammen oder getrennt?")
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
