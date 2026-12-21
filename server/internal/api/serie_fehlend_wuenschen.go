// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Alle fehlenden Folgen einer Serie auf einmal wünschen.
//
//	POST /api/v1/items/{serienId}/fehlende-wuenschen
//
// wünscht jede ausgestrahlte Staffel, die ganz fehlt (ein Wunsch je
// Staffel), und in den vorhandenen Staffeln jede ausgestrahlte Folge, die
// fehlt (ein Wunsch je Folge, wunsch_folge.go). Specials nie, was noch
// nicht gesendet ist auch nicht. Was dieses Profil schon gewünscht hat —
// auch eine Folge, deren ganze Staffel es offen gewünscht hat —, bleibt,
// wie es ist, und zählt als schonGewuenscht. Hat jemand anders dasselbe
// schon gewünscht, schliesst sich das Profil an (store.WunschAnlegen).
//
// Antwort: {"staffeln": 1, "folgen": 12, "schonGewuenscht": 3}.

import (
	"context"
	"net/http"
	"strings"
	"time"

	"bobcine/internal/store"
)

func init() { fehlerCodes[folgeOhneStaffelText] = "folge_ohne_staffel" }

// folgeOhneStaffelText: POST /wishes mit folge, aber ohne Staffel einer
// Serie (wuensche_vorschlaege.go).
const folgeOhneStaffelText = "Eine Folge lässt sich nur zusammen mit ihrer Staffel und Serie wünschen."

// fehlendeWuenschenHoechstens: so viele Wünsche legt ein Aufruf höchstens
// an — eine Serie mit Hunderten fehlender Folgen soll die Wunschliste
// nicht auf einen Schlag fluten.
const fehlendeWuenschenHoechstens = 500

func (s *Server) fehlendeWuenschen(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	it, err := s.visibleItem(r, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	if it.Kind != "series" {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	tmdb, _ := s.st.SourceID(ctx, it.ID, "tmdb")
	if !nurZiffern(tmdb, 12) {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	v := s.serieVergleich(ctx, tmdb, serieTMDbWarten, true)
	out := map[string]int{"staffeln": 0, "folgen": 0, "schonGewuenscht": 0}
	if v == nil {
		ok(w, out)
		return
	}
	konto := accountOf(r).ID
	staffelW, err := s.st.WuenscheZuStaffeln(ctx, konto, tmdb)
	if err != nil {
		failErr(w, err)
		return
	}
	folgeW, err := s.st.WuenscheZuFolgen(ctx, konto, tmdb)
	if err != nil {
		failErr(w, err)
		return
	}
	// Was gewünscht wird: zuerst die ganzen Staffeln, dann die Folgen.
	var offen []store.FolgeNr
	for _, f := range v.Fehlend {
		if !f.Erschienen || f.Staffel <= 0 {
			continue
		}
		if _, da := staffelW[f.Staffel]; da {
			out["schonGewuenscht"]++
			continue
		}
		offen = append(offen, store.FolgeNr{Staffel: f.Staffel})
	}
	for _, ff := range v.Folgen {
		if ff.Staffel <= 0 {
			continue
		}
		for _, f := range ff.Folgen {
			if !f.Erschienen {
				continue
			}
			if _, da := folgeW[store.FolgeNr{Staffel: ff.Staffel, Folge: f.Nr}]; da {
				out["schonGewuenscht"]++
				continue
			}
			if _, da := store.StaffelWunschOffen(staffelW, ff.Staffel); da {
				out["schonGewuenscht"]++
				continue
			}
			offen = append(offen, store.FolgeNr{Staffel: ff.Staffel, Folge: f.Nr})
		}
	}
	if len(offen) == 0 {
		ok(w, out)
		return
	}
	// Titel, Jahr und Kennungen kommen von der Serie (wie beim Wünschen
	// einer Staffel); das Poster je Staffel.
	basis, gut := s.wunschStaffelDaten(w, r, tmdb, offen[0].Staffel, it.Title)
	if !gut {
		return
	}
	poster := map[int]string{offen[0].Staffel: basis.PosterPfad}
	for i, f := range offen {
		if i >= fehlendeWuenschenHoechstens {
			break
		}
		d := basis
		d.Staffel, d.Folge = f.Staffel, f.Folge
		p, da := poster[f.Staffel]
		if !da {
			p = s.staffelPoster(ctx, tmdb, f.Staffel)
			if p == "" {
				p = basis.PosterPfad
			}
			poster[f.Staffel] = p
		}
		d.PosterPfad = p
		wunsch, err := s.st.WunschAnlegen(ctx, konto, d)
		if err != nil {
			failErr(w, err)
			return
		}
		switch {
		case wunsch.Vorhanden && wunsch.Folge != f.Folge:
			// Ein offener Wunsch für die ganze Staffel deckt die Folge.
			out["schonGewuenscht"]++
		case f.Folge > 0:
			out["folgen"]++
		default:
			out["staffeln"]++
		}
	}
	// Die Poster gleich auf die Platte (wie wunschAnlegenFertig).
	for _, p := range poster {
		if p == "" {
			continue
		}
		pfad := p
		wunschPosterWG.Add(1)
		go func() {
			defer wunschPosterWG.Done()
			bctx, fertig := context.WithTimeout(s.hintergrund(), 20*time.Second)
			defer fertig()
			_, _, _ = s.wunschPosterLaden(bctx, "w185", strings.TrimPrefix(pfad, "/"))
		}()
	}
	ok(w, out)
}
