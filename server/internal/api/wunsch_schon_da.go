// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Ein Wunsch nach etwas, das schon da ist: „Matrix" steht in der
// Bibliothek, und jemand wünscht es sich mit dem Namen. Statt eines
// Wunschs, der sich gleich wieder erfüllt (oder offen bleibt, weil der
// Name allein keine Kennung hat), antwortet der Server mit 409 und dem
// Code „schon_da" — samt Titel, damit die App „Schon da" mit einem
// Verweis zeigen kann. Ältere Apps zeigen den Satz als Fehler; auch das
// stimmt.

import (
	"net/http"
	"strconv"

	"bobcine/internal/store"
)

func init() {
	fehlerCodes[schonDaText] = "schon_da"
	fehlerCodes[schonDaStaffelText] = "schon_da"
	fehlerCodes[schonDaFolgeText] = "schon_da"
}

const (
	schonDaText = "„{titel}“ steht schon in der Bibliothek."
	// Ein Wunsch für eine Staffel, von der schon Folgen da sind
	// (serie_fehlend.go).
	schonDaStaffelText = "Staffel {staffel} von „{titel}“ steht schon in der Bibliothek."
	// Ein Wunsch für eine Folge, die schon da ist (wunsch_folge.go).
	schonDaFolgeText = "{folge} von „{titel}“ steht schon in der Bibliothek."
)

// wunschSchonDa: true, wenn der gewünschte Titel schon in einer
// Bibliothek steht, die dieses Profil sieht — dann ist die Antwort
// geschrieben.
func (s *Server) wunschSchonDa(w http.ResponseWriter, r *http.Request, d store.WunschDaten) bool {
	ctx := r.Context()
	scope, err := s.scope(r)
	if err != nil {
		return false
	}
	id := ""
	if d.TMDbID != "" || d.IMDbID != "" {
		ids, err := s.st.TitelDa(ctx, scope, []store.TitelKandidat{{Art: d.Art, TMDbID: d.TMDbID, IMDbID: d.IMDbID,
			Titel: d.Titel, Originaltitel: d.Originaltitel, Jahr: d.Jahr}})
		if err == nil && len(ids) == 1 {
			id = ids[0]
		}
	} else if it, err := s.st.TitelMitNamen(ctx, scope, d.Titel, d.Jahr); err == nil && it != nil {
		id = it.ID
	}
	if id == "" {
		return false
	}
	// Ein Wunsch für eine Staffel: schon da ist er erst, wenn eine Folge
	// dieser Staffel da ist — die Serie allein reicht nicht.
	// Bei einer Folge erst, wenn genau diese Folge da ist.
	if d.Staffel > 0 {
		b, err := s.st.SerieBestandVon(ctx, d.TMDbID)
		if err != nil || !b.HatStaffel(d.Staffel) {
			return false
		}
		if d.Folge > 0 && !b.Folgen[d.Staffel][d.Folge] {
			return false
		}
	}
	it, err := s.st.Item(ctx, id)
	if err != nil || it == nil {
		return false
	}
	titel := standardTitel(s.wirksameSprache(ctx, accountOf(r).ID), it)
	name := titel
	if it.Year > 0 {
		name += " (" + strconv.Itoa(it.Year) + ")"
	}
	satz := tr(w, schonDaText, "titel", name)
	if d.Folge > 0 {
		satz = tr(w, schonDaFolgeText, "titel", name, "folge", store.FolgenName(d.Staffel, d.Folge))
	} else if d.Staffel > 0 {
		satz = tr(w, schonDaStaffelText, "titel", name, "staffel", strconv.Itoa(d.Staffel))
	}
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":   satzAnfang(satz),
		"code":    "schon_da",
		"itemId":  it.ID,
		"titel":   titel,
		"jahr":    it.Year,
		"art":     it.Kind,
		"staffel": d.Staffel,
		"folge":   d.Folge,
	})
	return true
}
