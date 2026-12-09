// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"net/http"
)

// weiterAus: POST nimmt einen Film oder eine Serie aus „Weiterschauen",
// DELETE holt ihn zurück. Gemeint ist immer der ganze Titel — bei einer
// Folge oder Staffel ihre Serie. Stand und Haken bleiben; schaut man
// wieder, ist er wieder da (store/weiter_aus.go).
func (s *Server) weiterAus(w http.ResponseWriter, r *http.Request) {
	it, err := s.visibleItem(r, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	titel := it.ID
	if it.Kind == "episode" || it.Kind == "season" {
		sid, err := s.st.SerieZuTitel(r.Context(), it.ID)
		if err != nil {
			failErr(w, err)
			return
		}
		if sid != "" {
			titel = sid
		}
	}
	if err := s.st.WeiterAusblenden(r.Context(), accountOf(r).ID, titel, r.Method == http.MethodPost); err != nil {
		failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
