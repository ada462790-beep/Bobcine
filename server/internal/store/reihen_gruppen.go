// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

// Doppelte Filmreihen zusammenfassen, Namen vereinheitlichen.
//
// Woher die Doppel kamen: Eine Reihe aus einer NFO-Datei oder aus Emby
// geht vor TMDb (TMDbReiheZuordnen lässt Filme in Ruhe, die schon in so
// einer Reihe stehen). Steht nur ein Teil der Filme einer Sammlung in der
// NFO-/Emby-Reihe, kommen die übrigen in die TMDb-Reihe — und es gibt zwei
// halbe Reihen derselben Sammlung: „Cars Filmreihe · 2 Filme" (NFO) neben
// „Collection - The Little Cars" (Emby) mit dem dritten Film. Ebenso zwei
// NFO-Sets mit verschiedenen Namen („Matrix Collection", „Matrix
// Filmreihe"), eine Emby-Reihe neben einer NFO-Reihe, oder eine selbst
// erkannte Reihe neben einer TMDb-Reihe.
//
// Zusammengefasst wird beim Lesen, nicht in der Datenbank: Die Reihen
// bleiben, wie die Quellen sie anlegen (ein Durchlauf, die NFO, die
// Übernahme schreiben sie jedes Mal neu — eine Zusammenlegung in der
// Datenbank müsste nach jedem Durchlauf wieder laufen und würde sich mit
// NFOReiheZuordnen streiten). Auflösen, Umbenennen und alte Verweise
// bleiben so gültig, und nichts geht verloren, wenn sich die Regel einmal
// ändert.
//
// Die Regel: Reihen mit derselben wirksamen TMDb-Sammlung (die eigene
// Kennung oder die aus ihren Filmen hergeleitete, Reihe.TMDbSammlung —
// also die Mehrheit ihrer Filme, nicht der Name) sind eine Reihe. Reihen
// ohne Sammlung kommen nur dazu, wenn ihr Name ohne „Collection"-Zusatz
// genau gleich ist. Aufgelöste Reihen werden nur mit aufgelösten
// zusammengefasst — sonst holte eine sichtbare Reihe zurück, was der
// Besitzer weggeräumt hat.
//
// Name: vom Besitzer in Bobcine umbenannt > Name der TMDb-Sammlung in der
// eingestellten Sprache (Zwischenspeicher reihe_tmdb, sonst der Name der
// TMDb-Reihe) > Name aus NFO oder Emby, ohne „Collection - " davor.

import (
	"sort"
	"strings"
)

// reihenQuellenRang: welche Reihe bei einer Zusammenfassung führt (Name,
// Bild, ID), wenn keine umbenannt ist.
func reihenQuellenRang(src string) int {
	switch src {
	case "nfo", "emby":
		return 0
	case "tmdb":
		return 1
	}
	return 2
}

// reiheNameBereinigen nimmt Vorsätze weg, die Emby oder Kodi vor den Namen
// einer Sammlung setzen: „Collection - The Little Cars" → „The Little Cars".
func reiheNameBereinigen(n string) string {
	n = strings.TrimSpace(n)
	klein := strings.ToLower(n)
	for _, vor := range []string{"collection - ", "collection – ", "collection: ", "sammlung - ",
		"sammlung – ", "sammlung: ", "filmreihe - ", "filmreihe – ", "filmreihe: "} {
		if strings.HasPrefix(klein, vor) && len(n) > len(vor) {
			return strings.TrimSpace(n[len(vor):])
		}
	}
	return n
}

// reiheNameOhneZusatz: ohne „Filmreihe", „Collection" … am Ende — wie
// meta.reihenName. Nur zum Vergleichen von Namen.
func reiheNameOhneZusatz(n string) string {
	n = reiheNameBereinigen(n)
	for _, weg := range []string{" - Filmreihe", " – Filmreihe", " - Collection",
		" – Collection", " - Sammlung", " – Sammlung", " - Reihe", " – Reihe",
		" Filmreihe", " Collection", " Sammlung", " Reihe"} {
		if strings.HasSuffix(strings.ToLower(n), strings.ToLower(weg)) && len(n) > len(weg)+1 {
			return strings.TrimSpace(n[:len(n)-len(weg)])
		}
	}
	return n
}

// ReihenZusammenfassen fasst Reihen derselben TMDb-Sammlung zusammen und
// setzt die Namen (siehe oben). alle: die Reihen wie in der Datenbank,
// mit ItemIDs und SammlungTMDb; namen: TMDb-Sammlung → Name in der
// eingestellten Sprache; rang: Film → Stelle in der Reihenfolge nach
// Erscheinen. Rein rechnerisch, damit es sich ohne Datenbank prüfen lässt.
func ReihenZusammenfassen(alle []Reihe, namen map[string]string, rang map[string]int) []Reihe {
	type gruppe struct {
		schluessel string // TMDb-Sammlung, "" ohne
		teile      []*Reihe
	}
	var gruppen []*gruppe
	for _, hidden := range []bool{false, true} {
		nachSammlung := map[string]*gruppe{}
		nachName := map[string][]*gruppe{} // Vergleichsname → Gruppen mit Sammlung
		var ohne []*Reihe
		for i := range alle {
			r := &alle[i]
			if r.Hidden != hidden {
				continue
			}
			k := r.TMDbSammlung()
			if k == "" {
				ohne = append(ohne, r)
				continue
			}
			g := nachSammlung[k]
			if g == nil {
				g = &gruppe{schluessel: k}
				nachSammlung[k] = g
				gruppen = append(gruppen, g)
			}
			g.teile = append(g.teile, r)
		}
		// Die Namen der Gruppen mit Sammlung — eine Reihe ohne Sammlung
		// gleichen Namens kommt dazu, wenn es genau eine solche gibt.
		for _, g := range gruppen {
			if len(g.teile) == 0 || g.teile[0].Hidden != hidden || g.schluessel == "" {
				continue
			}
			gesehen := map[string]bool{}
			merke := func(name string) {
				if vn := normSchluessel(reiheNameOhneZusatz(name)); vn != "" && !gesehen[vn] {
					gesehen[vn] = true
					nachName[vn] = append(nachName[vn], g)
				}
			}
			merke(namen[g.schluessel])
			for _, r := range g.teile {
				merke(r.Name)
			}
		}
		ohneNachName := map[string]*gruppe{}
		for _, r := range ohne {
			vn := normSchluessel(reiheNameOhneZusatz(r.Name))
			if kand := nachName[vn]; vn != "" && len(kand) == 1 {
				kand[0].teile = append(kand[0].teile, r)
				continue
			}
			if vn == "" {
				vn = "\x00" + r.ID // ohne Namen: für sich
			}
			g := ohneNachName[vn]
			if g == nil {
				g = &gruppe{}
				ohneNachName[vn] = g
				gruppen = append(gruppen, g)
			}
			g.teile = append(g.teile, r)
		}
	}

	out := make([]Reihe, 0, len(gruppen))
	for _, g := range gruppen {
		out = append(out, gruppeBauen(g.schluessel, g.teile, namen, rang))
	}
	nachNamenSortieren(out, func(r *Reihe) string { return r.Name }, func(r *Reihe) string { return r.ID }, nil)
	return out
}

// gruppeBauen macht aus den Reihen einer Gruppe eine.
func gruppeBauen(schluessel string, teile []*Reihe, namen map[string]string, rang map[string]int) Reihe {
	sort.SliceStable(teile, func(a, b int) bool {
		x, y := teile[a], teile[b]
		if x.EigenerName != y.EigenerName {
			return x.EigenerName
		}
		if rx, ry := reihenQuellenRang(x.Source), reihenQuellenRang(y.Source); rx != ry {
			return rx < ry
		}
		if len(x.ItemIDs) != len(y.ItemIDs) {
			return len(x.ItemIDs) > len(y.ItemIDs)
		}
		return x.ID < y.ID
	})
	vorn := teile[0]
	r := Reihe{ID: vorn.ID, Name: vorn.Name, Overview: vorn.Overview, Source: vorn.Source,
		Hidden: vorn.Hidden, PosterDatei: vorn.PosterDatei, BackdropDatei: vorn.BackdropDatei,
		EigenerName: vorn.EigenerName}

	// Name.
	var tmdbName string
	for _, t := range teile {
		if t.Source == "tmdb" && !t.EigenerName && strings.TrimSpace(t.Name) != "" {
			tmdbName = t.Name
			break
		}
	}
	switch {
	case vorn.EigenerName:
	case schluessel != "" && strings.TrimSpace(namen[schluessel]) != "":
		r.Name = strings.TrimSpace(namen[schluessel])
	case tmdbName != "":
		r.Name = tmdbName
	default:
		r.Name = reiheNameBereinigen(vorn.Name)
	}

	// Beschreibung und Bilder: die der führenden, sonst die erste, die eine
	// hat — die von TMDb (in der eingestellten Sprache) zuerst.
	weitere := make([]*Reihe, 0, len(teile)-1)
	for _, t := range teile[1:] {
		if t.Source == "tmdb" {
			weitere = append(weitere, t)
		}
	}
	for _, t := range teile[1:] {
		if t.Source != "tmdb" {
			weitere = append(weitere, t)
		}
	}
	for _, t := range weitere {
		if r.Overview == "" {
			r.Overview = t.Overview
		}
		if r.PosterDatei == "" && t.PosterDatei != "" {
			// Poster und Hintergrund aus derselben Reihe, damit sie
			// zusammenpassen.
			r.PosterDatei = t.PosterDatei
			if r.BackdropDatei == "" {
				r.BackdropDatei = t.BackdropDatei
			}
		}
		if r.BackdropDatei == "" {
			r.BackdropDatei = t.BackdropDatei
		}
	}

	// Sammlung.
	if schluessel != "" {
		for _, t := range teile {
			if t.TMDbID == schluessel {
				r.TMDbID = schluessel
				break
			}
		}
		if r.TMDbID == "" {
			r.SammlungTMDb = schluessel
		}
	}

	// Filme: alle, ohne Doppel, nach Erscheinen.
	gesehen := map[string]bool{}
	r.ItemIDs = []string{}
	for _, t := range teile {
		r.Mitglieder = append(r.Mitglieder, t.ID)
		for _, id := range t.ItemIDs {
			if !gesehen[id] {
				gesehen[id] = true
				r.ItemIDs = append(r.ItemIDs, id)
			}
		}
	}
	if len(teile) > 1 {
		sort.SliceStable(r.ItemIDs, func(a, b int) bool {
			ra, oka := rang[r.ItemIDs[a]]
			rb, okb := rang[r.ItemIDs[b]]
			if oka != okb {
				return oka
			}
			return ra < rb
		})
	}
	return r
}
