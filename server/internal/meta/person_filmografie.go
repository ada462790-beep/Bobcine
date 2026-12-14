// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

// Die Filmografie einer Person bei TMDb (Issue #9): Worin hat sie
// mitgespielt — Filme und Serien, mit Rolle, Datum und Poster.
//
// Hier steht nur das Gespräch mit TMDb und das Aussortieren. Was davon in
// der Mediathek steht, Zwischenspeicher, Freigaben und Wünsche liegen in
// der API (api/person_filmografie.go).
//
// Nicht in die Liste kommen:
//   - Auftritte als sie selbst („Self", „Himself (archive footage)",
//     „Herself - Guest" …),
//   - Talkshows, Nachrichten und Reality-Serien (TMDb-Genres 10767,
//     10763, 10764),
//   - Serien mit weniger als drei Folgen (ein Gastauftritt).

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Genres von TMDb-Serien, die nicht in die Filmografie gehören.
const (
	tmdbGenreNews    = 10763
	tmdbGenreReality = 10764
	tmdbGenreTalk    = 10767
)

// FilmografieMinFolgen: so viele Folgen braucht eine Serie mindestens —
// darunter ist es ein Gastauftritt.
const FilmografieMinFolgen = 3

// FilmografieTitel ist ein Film oder eine Serie aus der Filmografie.
type FilmografieTitel struct {
	Art           string `json:"art"` // movie | series
	TMDbID        int    `json:"tmdbId"`
	Titel         string `json:"titel"`
	Originaltitel string `json:"originaltitel,omitempty"`
	Erscheint     string `json:"erscheint,omitempty"` // JJJJ-MM-TT
	PosterPfad    string `json:"poster,omitempty"`    // „/abc.jpg"
	Rolle         string `json:"rolle,omitempty"`
	Folgen        int    `json:"folgen,omitempty"` // nur Serien; 0 = unbekannt
	Genres        []int  `json:"genres,omitempty"`
	Beschreibung  string `json:"beschreibung,omitempty"`
	// Die Freigabe trägt erst die API nach, und nur, wenn ein Profil mit
	// Altersgrenze die Seite öffnet: Das kostet eine Anfrage je Titel.
	AlterGeprueft bool `json:"alterGeprueft,omitempty"`
	Alter         *int `json:"alter,omitempty"`
}

// Schluessel: „movie:123" oder „series:456" — Filme und Serien zählen bei
// TMDb getrennt.
func (t FilmografieTitel) Schluessel() string { return fmt.Sprintf("%s:%d", t.Art, t.TMDbID) }

// selbstRolle: „Self", „Himself", „Herself", „Themselves" — auch mit
// Zusatz („Self - Host", „Himself (archive footage)").
var selbstRolle = regexp.MustCompile(`(?i)^\s*(him|her|them|it|your|my|one)?sel(f|ves)\b`)

// SelbstRolle: spielt die Person hier sich selbst?
func SelbstRolle(rolle string) bool { return selbstRolle.MatchString(rolle) }

// PersonFilmografie fragt TMDb nach allen Rollen einer Person
// (/person/{id}/combined_credits) und gibt sie aufbereitet zurück
// (FilmografieAufbereiten). Nur die Kennung der Person und die Sprache
// gehen an TMDb.
func (r *Resolver) PersonFilmografie(ctx context.Context, personID int, sprache string) ([]FilmografieTitel, error) {
	if r == nil || r.tmdb == nil {
		return nil, ErrOhneTMDb
	}
	if personID <= 0 {
		return nil, fmt.Errorf("ungültige personen-kennung")
	}
	if sprache == "" {
		sprache = r.tmdb.Language
	}
	var d struct {
		Cast []struct {
			MediaType     string  `json:"media_type"`
			ID            int     `json:"id"`
			Title         string  `json:"title"`
			Name          string  `json:"name"`
			OriginalTitle string  `json:"original_title"`
			OriginalName  string  `json:"original_name"`
			ReleaseDate   string  `json:"release_date"`
			FirstAirDate  string  `json:"first_air_date"`
			PosterPath    string  `json:"poster_path"`
			Character     string  `json:"character"`
			EpisodeCount  int     `json:"episode_count"`
			GenreIDs      []int   `json:"genre_ids"`
			Overview      string  `json:"overview"`
			Adult         bool    `json:"adult"`
			Popularity    float64 `json:"popularity"`
		} `json:"cast"`
	}
	if err := r.tmdb.get(ctx, fmt.Sprintf("/person/%d/combined_credits", personID),
		url.Values{"language": {sprache}}, &d); err != nil {
		return nil, err
	}
	roh := make([]FilmografieTitel, 0, len(d.Cast))
	for _, c := range d.Cast {
		if c.Adult || c.ID <= 0 {
			continue
		}
		t := FilmografieTitel{TMDbID: c.ID, PosterPfad: posterPfad(c.PosterPath),
			Rolle: strings.TrimSpace(c.Character), Genres: c.GenreIDs, Beschreibung: kurzeBeschreibung(c.Overview)}
		switch c.MediaType {
		case "movie":
			t.Art, t.Titel, t.Originaltitel, t.Erscheint = "movie", c.Title, c.OriginalTitle, datumOderLeer(c.ReleaseDate)
		case "tv":
			t.Art, t.Titel, t.Originaltitel, t.Erscheint = "series", c.Name, c.OriginalName, datumOderLeer(c.FirstAirDate)
			t.Folgen = c.EpisodeCount
		default:
			continue
		}
		t.Titel, t.Originaltitel = strings.TrimSpace(t.Titel), strings.TrimSpace(t.Originaltitel)
		if t.Titel == "" {
			t.Titel = t.Originaltitel
		}
		if t.Titel == "" {
			continue
		}
		roh = append(roh, t)
	}
	return FilmografieAufbereiten(roh), nil
}

// FilmografieAufbereiten sortiert aus, was nicht in die Filmografie
// gehört, legt doppelte Einträge zusammen (zwei Rollen im selben Film)
// und ordnet nach Datum, das Neueste zuerst. Titel ohne Datum stehen am
// Ende.
func FilmografieAufbereiten(roh []FilmografieTitel) []FilmografieTitel {
	nach := map[string]int{}
	out := make([]FilmografieTitel, 0, len(roh))
	for _, t := range roh {
		// Sich selbst gespielt: weg. Hat dieselbe Person im selben Titel
		// noch eine echte Rolle, bleibt diese.
		if SelbstRolle(t.Rolle) {
			continue
		}
		k := t.Schluessel()
		if i, da := nach[k]; da {
			z := &out[i]
			if t.Rolle != "" && !rolleEnthalten(z.Rolle, t.Rolle) {
				if z.Rolle == "" {
					z.Rolle = t.Rolle
				} else {
					z.Rolle += " / " + t.Rolle
				}
			}
			// Je Rolle nennt TMDb die Folgen; dieselben Folgen zählten
			// sonst doppelt.
			z.Folgen = max(z.Folgen, t.Folgen)
			continue
		}
		nach[k] = len(out)
		out = append(out, t)
	}
	behalten := out[:0]
	for _, t := range out {
		if t.Art == "series" {
			if genreAusgeschlossen(t.Genres) {
				continue
			}
			// 0 heisst: TMDb nennt keine Zahl — dann bleibt die Serie.
			if t.Folgen > 0 && t.Folgen < FilmografieMinFolgen {
				continue
			}
		}
		behalten = append(behalten, t)
	}
	FilmografieSortieren(behalten)
	return behalten
}

// FilmografieSortieren: das Neueste zuerst, ohne Datum ans Ende; bei
// gleichem Datum nach Titel, dann nach Kennung (stabil).
func FilmografieSortieren(liste []FilmografieTitel) {
	sort.SliceStable(liste, func(i, j int) bool {
		a, b := liste[i], liste[j]
		if (a.Erscheint == "") != (b.Erscheint == "") {
			return a.Erscheint != ""
		}
		if a.Erscheint != b.Erscheint {
			return a.Erscheint > b.Erscheint
		}
		if a.Titel != b.Titel {
			return strings.ToLower(a.Titel) < strings.ToLower(b.Titel)
		}
		return a.Schluessel() < b.Schluessel()
	})
}

func genreAusgeschlossen(genres []int) bool {
	for _, g := range genres {
		if g == tmdbGenreTalk || g == tmdbGenreNews || g == tmdbGenreReality {
			return true
		}
	}
	return false
}

func rolleEnthalten(alle, rolle string) bool {
	for _, r := range strings.Split(alle, " / ") {
		if strings.EqualFold(strings.TrimSpace(r), strings.TrimSpace(rolle)) {
			return true
		}
	}
	return false
}
