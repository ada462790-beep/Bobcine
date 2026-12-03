// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

// Alle Staffeln einer Serie bei TMDb — damit eine Serie, von der nur
// Staffel 1 in der Mediathek liegt, nicht als „schon da" gilt, obwohl es
// Staffel 2 längst gibt (fehlende Staffeln und Folgen, api/serie_fehlend.go).
//
// Eine Anfrage nennt die Staffeln (Nummer, Name, Folgenzahl, Erstausstrahlung,
// Poster) samt den Übersetzungen der Serie; weitere holen die Folgen aller
// Staffeln, bis zu zwanzig je Anfrage (append_to_response=season/1,…).
// Gefragt wird nur mit der Kennung der Serie, nie mit etwas über ein Profil;
// höchstens einmal pro Woche je Serie (Zwischenspeicher in der API).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// SerienStaffel: eine Staffel einer Serie bei TMDb, wie sie im
// Zwischenspeicher liegt (JSON). Staffel 0 sind die Specials.
type SerienStaffel struct {
	Nummer     int           `json:"nr"`
	Name       string        `json:"name,omitempty"`
	Folgen     int           `json:"folgen"`          // episode_count
	Datum      string        `json:"datum,omitempty"` // Erstausstrahlung, YYYY-MM-DD
	PosterPfad string        `json:"poster,omitempty"`
	Liste      []SerienFolge `json:"liste,omitempty"`
}

// SerienFolge: eine Folge einer Staffel bei TMDb.
type SerienFolge struct {
	Nr    int    `json:"nr"`
	Titel string `json:"titel,omitempty"`
	Datum string `json:"datum,omitempty"`
}

// maxSerienStaffeln: so viele Staffeln werden höchstens nachgeschlagen
// (Die Simpsons haben gut dreissig; mehr bringt eine Seite nicht unter).
const maxSerienStaffeln = 80

// staffelnJeAnfrage: TMDb nimmt bis zu zwanzig Anhänge je Anfrage.
const staffelnJeAnfrage = 20

type tmdbStaffelKopf struct {
	Nummer     int    `json:"season_number"`
	Name       string `json:"name"`
	Folgen     int    `json:"episode_count"`
	Datum      string `json:"air_date"`
	PosterPfad string `json:"poster_path"`
}

type tmdbStaffelFolgen struct {
	Episodes []struct {
		Nr    int    `json:"episode_number"`
		Name  string `json:"name"`
		Datum string `json:"air_date"`
	} `json:"episodes"`
}

// staffelSprache: in welcher Sprache die Namen geholt werden — nach der
// Sprachkette (sprachkette.go): die eingestellte, wenn TMDb für genau
// diese Region eine Übersetzung der Serie führt, sonst dieselbe Sprache
// aus der nächsten Region, die eine hat (de-CH → de-DE). Fremde Sprachen
// springen für Namen nie ein.
func staffelSprache(ziel string, liste []tmdbUebersetzung) string {
	_, reg := sprachTeile(ziel)
	hat := func(tag string) bool {
		s, r := sprachTeile(tag)
		for _, u := range liste {
			if strings.EqualFold(u.Sprache, s) && strings.EqualFold(u.Land, r) {
				return true
			}
		}
		return false
	}
	if reg == "" || hat(ziel) {
		return ziel
	}
	for _, n := range NachbarSprachen(ziel) {
		if hat(n) {
			return n
		}
	}
	return ziel
}

// SerienStaffeln holt alle Staffeln einer Serie samt ihren Folgen.
func (t *TMDb) SerienStaffeln(ctx context.Context, seriesID string) ([]SerienStaffel, error) {
	if err := tmdbKennung(seriesID); err != nil {
		return nil, err
	}
	var kopf struct {
		Seasons      []tmdbStaffelKopf  `json:"seasons"`
		Translations tmdbUebersetzungen `json:"translations"`
	}
	pfad := "/tv/" + url.PathEscape(seriesID)
	if err := t.get(ctx, pfad, url.Values{"language": {t.Language}, "append_to_response": {"translations"}}, &kopf); err != nil {
		return nil, err
	}
	sprache := staffelSprache(t.Language, kopf.Translations.Translations)
	var out []SerienStaffel
	index := map[int]int{}
	for _, s := range kopf.Seasons {
		if s.Nummer < 0 || len(out) >= maxSerienStaffeln {
			continue
		}
		if _, da := index[s.Nummer]; da {
			continue
		}
		index[s.Nummer] = len(out)
		out = append(out, SerienStaffel{Nummer: s.Nummer, Name: strings.TrimSpace(s.Name), Folgen: s.Folgen,
			Datum: datumOderLeer(s.Datum), PosterPfad: posterPfad(s.PosterPfad)})
	}
	// Die Folgen aller regulären Staffeln, zwanzig je Anfrage — in der
	// Sprache der Kette; dabei kommen auch die Namen der Staffeln in ihr.
	var nummern []int
	for _, s := range out {
		if s.Nummer > 0 {
			nummern = append(nummern, s.Nummer)
		}
	}
	for a := 0; a < len(nummern); a += staffelnJeAnfrage {
		teil := nummern[a:min(a+staffelnJeAnfrage, len(nummern))]
		anhang := make([]string, len(teil))
		for i, n := range teil {
			anhang[i] = "season/" + strconv.Itoa(n)
		}
		var roh map[string]json.RawMessage
		if err := t.get(ctx, pfad, url.Values{"language": {sprache}, "append_to_response": {strings.Join(anhang, ",")}}, &roh); err != nil {
			return nil, err
		}
		if sprache != t.Language {
			var k struct {
				Seasons []tmdbStaffelKopf `json:"seasons"`
			}
			if json.Unmarshal(roh["seasons"], &k) == nil {
				for _, s := range k.Seasons {
					if i, da := index[s.Nummer]; da && strings.TrimSpace(s.Name) != "" {
						out[i].Name = strings.TrimSpace(s.Name)
					}
				}
			}
		}
		for _, n := range teil {
			var f tmdbStaffelFolgen
			r := roh[fmt.Sprintf("season/%d", n)]
			if len(r) == 0 || json.Unmarshal(r, &f) != nil {
				continue
			}
			st := &out[index[n]]
			gesehen := map[int]bool{}
			for _, e := range f.Episodes {
				if e.Nr <= 0 || gesehen[e.Nr] {
					continue
				}
				gesehen[e.Nr] = true
				st.Liste = append(st.Liste, SerienFolge{Nr: e.Nr, Titel: strings.TrimSpace(e.Name), Datum: datumOderLeer(e.Datum)})
			}
			if len(st.Liste) > st.Folgen {
				st.Folgen = len(st.Liste)
			}
		}
	}
	return out, nil
}

// SerienStaffeln: siehe TMDb.SerienStaffeln.
func (r *Resolver) SerienStaffeln(ctx context.Context, seriesID string) ([]SerienStaffel, error) {
	if r == nil || r.tmdb == nil {
		return nil, ErrOhneTMDb
	}
	return r.tmdb.SerienStaffeln(ctx, seriesID)
}
