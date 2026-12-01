// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package meta

// Alle Filme einer TMDb-Sammlung (Issue #3: Filmreihen vollständig
// anzeigen). TMDb nennt bei /collection/{id} die Teile mit Titel, Datum
// und Poster, aber ohne Freigabe und ohne Stand („Released"). Beides holt
// Bobcine je Teil nach — die Freigabe braucht es für Kinderprofile, den
// Stand für „Erscheint am …". Das geschieht höchstens einmal pro Woche
// je Sammlung (Zwischenspeicher in der API); gefragt wird nur nach
// Kennungen, nie mit etwas über ein Profil.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// ReihenTeil: ein Film einer TMDb-Sammlung, so wie er im
// Zwischenspeicher liegt (JSON).
type ReihenTeil struct {
	TMDbID        int    `json:"tmdbId"`
	Titel         string `json:"titel"`
	Originaltitel string `json:"originaltitel,omitempty"`
	Erscheint     string `json:"erscheint,omitempty"` // YYYY-MM-DD
	Status        string `json:"status,omitempty"`    // „Released", „In Production" …
	PosterPfad    string `json:"poster,omitempty"`    // „/abc.jpg"
	Beschreibung  string `json:"beschreibung,omitempty"`
	IMDbID        string `json:"imdbId,omitempty"`
	Freigabe      string `json:"freigabe,omitempty"`
	Alter         *int   `json:"alter,omitempty"`
	// Details: ob Stand und Freigabe geholt werden konnten. Ohne gilt die
	// Freigabe als unbekannt (Kinderprofile sehen den Film nicht).
	Details bool `json:"details,omitempty"`
}

// maxReihenTeile: so viele Teile werden höchstens nachgeschlagen. Echte
// Reihen haben selten mehr als ein Dutzend; „James Bond" hat gut zwanzig.
const maxReihenTeile = 40

// ReiheTeile holt alle Filme einer Sammlung, nach Erscheinungsdatum
// geordnet (unbekannte zuletzt), samt Freigabe und Stand.
func (t *TMDb) ReiheTeile(ctx context.Context, collectionID string) ([]ReihenTeil, error) {
	_, teile, err := t.ReiheTeileUndName(ctx, collectionID)
	return teile, err
}

// ReiheTeileUndName: wie ReiheTeile, dazu der Name der Sammlung in der
// eingestellten Sprache (Sprachkette, ohne „Filmreihe"/„Collection" am
// Ende, wie reihenName). Er kommt mit derselben Anfrage; nur wenn die
// eigene Region keine Beschreibung hat — dann fehlt meist auch der
// übersetzte Name —, fragt es einmal die Übersetzungen der Sammlung.
// Die Filmreihen zeigen ihn statt des Namens aus einer NFO oder aus
// Emby (store/reihen_gruppen.go).
func (t *TMDb) ReiheTeileUndName(ctx context.Context, collectionID string) (string, []ReihenTeil, error) {
	if err := tmdbKennung(collectionID); err != nil {
		return "", nil, err
	}
	var d struct {
		Name     string `json:"name"`
		Overview string `json:"overview"`
		Parts    []struct {
			ID            int    `json:"id"`
			Title         string `json:"title"`
			OriginalTitle string `json:"original_title"`
			ReleaseDate   string `json:"release_date"`
			PosterPath    string `json:"poster_path"`
			Overview      string `json:"overview"`
			Adult         bool   `json:"adult"`
		} `json:"parts"`
	}
	if err := t.get(ctx, "/collection/"+collectionID, url.Values{"language": {t.Language}}, &d); err != nil {
		return "", nil, err
	}
	name := strings.TrimSpace(d.Name)
	if strings.TrimSpace(d.Overview) == "" {
		var u tmdbUebersetzungen
		if err := t.get(ctx, "/collection/"+collectionID+"/translations", url.Values{}, &u); err == nil {
			name = strings.TrimSpace(titelWaehlen(t.Language, name, u.Translations))
		} else if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
	}
	name = reihenName(name)
	var teile []ReihenTeil
	gesehen := map[int]bool{}
	for _, p := range d.Parts {
		if p.ID <= 0 || p.Adult || gesehen[p.ID] || strings.TrimSpace(p.Title) == "" {
			continue
		}
		gesehen[p.ID] = true
		teile = append(teile, ReihenTeil{
			TMDbID: p.ID, Titel: strings.TrimSpace(p.Title), Originaltitel: strings.TrimSpace(p.OriginalTitle),
			Erscheint: datumOderLeer(p.ReleaseDate), PosterPfad: posterPfad(p.PosterPath),
			Beschreibung: kurzeBeschreibung(p.Overview),
		})
		if len(teile) == maxReihenTeile {
			break
		}
	}
	regionen := []string{t.Region, "DE", "US"}
	for i := range teile {
		var m struct {
			Status       string `json:"status"`
			ReleaseDate  string `json:"release_date"`
			IMDbID       string `json:"imdb_id"`
			Title        string `json:"title"`
			Overview     string `json:"overview"`
			OriginalLang string `json:"original_language"`
			// Für die Sprachkette (sprachkette.go): in derselben Anfrage.
			Translations tmdbUebersetzungen `json:"translations"`
			Releases     struct {
				Countries []struct {
					ISO3166 string `json:"iso_3166_1"`
					Cert    string `json:"certification"`
				} `json:"countries"`
			} `json:"releases"`
		}
		err := t.get(ctx, "/movie/"+strconv.Itoa(teile[i].TMDbID),
			url.Values{"language": {t.Language}, "append_to_response": {"releases,translations"}}, &m)
		if err != nil {
			if ctx.Err() != nil {
				return "", nil, ctx.Err()
			}
			continue // dieser Teil bleibt ohne Freigabe
		}
		tl := &teile[i]
		tl.Details, tl.Status, tl.IMDbID = true, m.Status, imdbKennung(m.IMDbID)
		if tl.Erscheint == "" {
			tl.Erscheint = datumOderLeer(m.ReleaseDate)
		}
		// Titel und Beschreibung nach der Sprachkette: Bei language=de-CH
		// kam sonst die Beschreibung leer und der Titel englisch.
		if titel := strings.TrimSpace(titelWaehlen(t.Language, primaerOder(m.Title, tl.Titel), m.Translations.Translations)); titel != "" {
			tl.Titel = titel
		}
		if text, _, _ := inhaltWaehlen(t.Language, primaerOder(m.Overview, tl.Beschreibung), m.OriginalLang,
			m.Translations.Translations, uebersetzungInhalt); text != "" {
			tl.Beschreibung = kurzeBeschreibung(text)
		}
	suche:
		for _, want := range regionen {
			for _, r := range m.Releases.Countries {
				if r.ISO3166 == want && r.Cert != "" {
					if jahre := AgeYears(r.Cert); jahre != nil {
						tl.Freigabe, tl.Alter = r.Cert, jahre
						break suche
					}
				}
			}
		}
	}
	sort.SliceStable(teile, func(a, b int) bool {
		da, db := teile[a].Erscheint, teile[b].Erscheint
		if (da == "") != (db == "") {
			return db == ""
		}
		return da < db
	})
	return name, teile, nil
}

// primaerOder: a, wenn gesetzt, sonst b.
func primaerOder(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// datumOderLeer: nur ein Datum der Form YYYY-MM-DD, sonst "".
func datumOderLeer(s string) string {
	s = strings.TrimSpace(s)
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return ""
	}
	for i, c := range s {
		if i != 4 && i != 7 && (c < '0' || c > '9') {
			return ""
		}
	}
	return s
}

// kurzeBeschreibung: höchstens 600 Zeichen — mehr zeigt keine Info-Karte.
func kurzeBeschreibung(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 600 {
		return strings.TrimSpace(string(r[:599])) + "…"
	}
	return s
}

// ReiheTeile: wie TMDb.ReiheTeile, wenn TMDb eingerichtet ist.
func (r *Resolver) ReiheTeile(ctx context.Context, collectionID string) ([]ReihenTeil, error) {
	if r == nil || r.tmdb == nil {
		return nil, ErrOhneTMDb
	}
	return r.tmdb.ReiheTeile(ctx, collectionID)
}

// ReiheTeileUndName: wie TMDb.ReiheTeileUndName, wenn TMDb eingerichtet ist.
func (r *Resolver) ReiheTeileUndName(ctx context.Context, collectionID string) (string, []ReihenTeil, error) {
	if r == nil || r.tmdb == nil {
		return "", nil, ErrOhneTMDb
	}
	return r.tmdb.ReiheTeileUndName(ctx, collectionID)
}

// maxReihenPoster: ein Poster in w500 hat selten mehr als 150 KB.
const maxReihenPoster = 4 << 20

// ReihenPoster holt das Poster eines fehlenden Films (w500) von der
// Bilderadresse von TMDb. datei passt auf PosterDatei — die Adresse setzt
// sich nur aus festen Teilen zusammen.
func (r *Resolver) ReihenPoster(ctx context.Context, datei string) ([]byte, string, error) {
	if r == nil || r.tmdb == nil {
		return nil, "", ErrOhneTMDb
	}
	if !PosterDatei.MatchString(datei) {
		return nil, "", fmt.Errorf("kein poster")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.tmdb.ImageURL+"/w500/"+datei, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("antwortete mit %s", resp.Status)
	}
	art := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(art, "image/jpeg") && !strings.HasPrefix(art, "image/png") {
		return nil, "", fmt.Errorf("kein bild")
	}
	daten, err := io.ReadAll(io.LimitReader(resp.Body, maxReihenPoster+1))
	if err != nil {
		return nil, "", err
	}
	if len(daten) > maxReihenPoster {
		return nil, "", fmt.Errorf("poster zu gross")
	}
	return daten, art, nil
}
