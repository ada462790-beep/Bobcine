// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Weitere Filme und Serien einer Person (Issue #9).
//
// GET /api/v1/persons/{name}/filmografie — was die Person laut TMDb sonst
// noch gespielt hat:
//
//   - fehlend: Filme und Serien, die nicht in der Mediathek stehen, das
//     Neueste zuerst — mit Poster, Jahr, Rolle, bei Serien der Zahl der
//     Folgen, und dem eigenen Wunsch dazu. Wünschen geht über den
//     gewöhnlichen Wunsch (POST /api/v1/wishes).
//   - vorhanden: Titel der Filmografie, die in der Mediathek stehen und
//     die das Profil sieht — auch solche, bei denen die Person in der
//     gespeicherten Besetzung fehlt. Die Apps legen sie zu „In der
//     Mediathek". Kommt ein gewünschter Titel dazu, erledigt sich der
//     Wunsch wie jeder andere über die Kennung (WuenscheErfuellenFuer), und
//     der Titel steht hier unter vorhanden statt unter fehlend.
//
// Aussortiert wird in meta/person_filmografie.go (sich selbst gespielt,
// Talk, Nachrichten, Reality, Serien unter drei Folgen).
//
// TMDb wird nur gefragt, wenn jemand die Seite öffnet, und je Person
// höchstens einmal pro Woche; das Ergebnis liegt in der Datenbank
// (person_filmografie). Ohne TMDb-Schlüssel oder ohne Treffer kommt
// {"verfuegbar": false} mit leeren Listen — die Apps lassen den Bereich
// dann weg.
//
// Kinderprofile (jedes Profil mit Altersgrenze) sehen einen fehlenden
// Titel nur, wenn sie ihn sehen dürften, wäre er da — dieselbe Regel wie
// beim Wünschen (wunschAnlegen). Die Freigabe kostet eine Anfrage je
// Titel; sie wird darum erst für solche Profile geholt, nach und nach
// (höchstens filmografieFreigabenJeAufruf je Aufruf), und bleibt im
// Zwischenspeicher. Was noch nicht geprüft ist, sieht das Profil nicht.
//
// Wie bei den Reihen gilt ein Titel, der irgendwo in der Mediathek liegt —
// auch in einer Bibliothek, die das Profil nicht sieht —, nicht als
// fehlend.

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

const (
	// filmografieAlter: so lange gilt, was TMDb über eine Person sagte.
	filmografieAlter = 7 * 24 * time.Hour
	// filmografiePause: nach einem Fehler so lange nicht wieder fragen.
	filmografiePause = time.Hour
	// filmografieFreigabenJeAufruf: so viele Freigaben holt ein Aufruf
	// eines Profils mit Altersgrenze höchstens.
	filmografieFreigabenJeAufruf = 24
)

// filmografieWarten: so lange wartet die erste Antwort auf TMDb (Variable
// für Tests).
var filmografieWarten = 8 * time.Second

// filmografieFehlend: ein fehlender Titel in der Antwort.
type filmografieFehlend struct {
	Art           string             `json:"art"` // movie | series
	TMDbID        int                `json:"tmdbId"`
	Titel         string             `json:"titel"`
	Originaltitel string             `json:"originaltitel"`
	Jahr          int                `json:"jahr"`
	Erscheint     string             `json:"erscheint"`
	Erschienen    bool               `json:"erschienen"`
	Poster        string             `json:"poster"`
	Rolle         string             `json:"rolle"`
	Folgen        int                `json:"folgen"`
	Beschreibung  string             `json:"beschreibung"`
	Wunsch        *store.WunschStand `json:"wunsch"`
}

type filmografieAntwort struct {
	Verfuegbar bool                 `json:"verfuegbar"`
	Vorhanden  []view               `json:"vorhanden"`
	Fehlend    []filmografieFehlend `json:"fehlend"`
}

// personFilmografie: GET /api/v1/persons/{name}/filmografie
func (s *Server) personFilmografie(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" || len(name) > 120 {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	// Wie die Personenseite: nur Personen aus Titeln, die das Profil sieht.
	if !s.personSichtbar(r, name) {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	a := filmografieAntwort{Vorhanden: []view{}, Fehlend: []filmografieFehlend{}}
	if s.metaR() == nil || !s.metaR().Ready() {
		ok(w, a)
		return
	}
	person := meta.PersonTMDbID(s.personLaden(r, name))
	if person <= 0 {
		ok(w, a)
		return
	}
	kennung := strconv.Itoa(person)
	titel := s.filmografieLesen(r.Context(), kennung)
	if titel == nil {
		ok(w, a)
		return
	}
	q, err := s.scope(r)
	if err != nil {
		failErr(w, err)
		return
	}
	var filme, serien []string
	for _, t := range titel {
		if t.Art == "movie" {
			filme = append(filme, strconv.Itoa(t.TMDbID))
		} else {
			serien = append(serien, strconv.Itoa(t.TMDbID))
		}
	}
	inMediathek, err := s.st.TitelZuTMDb(r.Context(), filme, serien)
	if err != nil {
		failErr(w, err)
		return
	}
	// Freigaben nachtragen, wo ein Profil mit Altersgrenze sie braucht.
	if mitAltersgrenze(q) {
		titel = s.filmografieFreigaben(r.Context(), accountOf(r).ID, kennung, titel, inMediathek)
	}
	vorhanden, fehlend := filmografieTeilen(q, titel, inMediathek)
	a.Verfuegbar = true
	if len(vorhanden) > 0 {
		if v, err := s.sichtbar(r, vorhanden); err == nil {
			a.Vorhanden = v
		}
	}
	a.Fehlend = s.filmografieWuensche(r, fehlend)
	ok(w, a)
}

// mitAltersgrenze: hat das Profil eine Altersgrenze (Kinderprofil)?
func mitAltersgrenze(q store.Query) bool { return q.MitAltersgrenze || q.MaxAge > 0 }

// filmografieFuerProfil: dürfte dieses Profil den Titel sehen, wäre er
// da? Dieselbe Regel wie beim Wünschen (wunschAnlegen) — und ohne
// geprüfte Freigabe nie.
func filmografieFuerProfil(q store.Query, t meta.FilmografieTitel) bool {
	if !mitAltersgrenze(q) {
		return true
	}
	if !t.AlterGeprueft {
		return false
	}
	if t.Alter == nil {
		return q.AllowUnrated
	}
	return *t.Alter <= q.MaxAge
}

// filmografieTeilen teilt die Filmografie in Titel der Mediathek (ihre
// Kennungen, in der Reihenfolge der Filmografie) und fehlende, die das
// Profil sehen darf (noch ohne Wunsch).
func filmografieTeilen(q store.Query, titel []meta.FilmografieTitel, inMediathek map[string][]string) (vorhanden []string, fehlend []filmografieFehlend) {
	gesehen := map[string]bool{}
	heute := reiheFehlendHeute()
	for _, t := range titel {
		if ids := inMediathek[t.Schluessel()]; len(ids) > 0 {
			for _, id := range ids {
				if !gesehen[id] {
					gesehen[id] = true
					vorhanden = append(vorhanden, id)
				}
			}
			continue
		}
		if !filmografieFuerProfil(q, t) {
			continue
		}
		f := filmografieFehlend{Art: t.Art, TMDbID: t.TMDbID, Titel: t.Titel, Originaltitel: t.Originaltitel,
			Jahr: jahrAus(t.Erscheint), Erscheint: t.Erscheint, Erschienen: t.Erscheint != "" && t.Erscheint <= heute,
			Poster: wunschPosterAdresse(t.PosterPfad, "w185"), Rolle: t.Rolle, Folgen: t.Folgen,
			Beschreibung: t.Beschreibung}
		if f.Originaltitel == "" {
			f.Originaltitel = f.Titel
		}
		fehlend = append(fehlend, f)
	}
	return vorhanden, fehlend
}

// filmografieWuensche setzt zu jedem fehlenden Titel den Wunsch des
// Profils (eigen oder angeschlossen).
func (s *Server) filmografieWuensche(r *http.Request, fehlend []filmografieFehlend) []filmografieFehlend {
	if len(fehlend) == 0 {
		return []filmografieFehlend{}
	}
	kennungen := map[string][]string{}
	for _, f := range fehlend {
		kennungen[f.Art] = append(kennungen[f.Art], strconv.Itoa(f.TMDbID))
	}
	for art, ids := range kennungen {
		w, err := s.st.WuenscheZuTMDb(r.Context(), accountOf(r).ID, art, ids)
		if err != nil {
			continue
		}
		for i := range fehlend {
			if fehlend[i].Art != art {
				continue
			}
			if ws, da := w[strconv.Itoa(fehlend[i].TMDbID)]; da {
				ws := ws
				fehlend[i].Wunsch = &ws
			}
		}
	}
	return fehlend
}

// filmografieLesen gibt die Filmografie aus dem Zwischenspeicher — und
// holt sie, wenn es keinen gibt oder er älter als eine Woche ist. Ohne
// Zwischenspeicher wartet es kurz (filmografieWarten); einen veralteten
// liefert es gleich und frischt ihn im Hintergrund auf. nil: (noch)
// nichts da.
func (s *Server) filmografieLesen(ctx context.Context, person string) []meta.FilmografieTitel {
	sprache := s.metaR().MetaSprache()
	lesen := func() ([]meta.FilmografieTitel, *store.PersonFilmografie) {
		z, err := s.st.PersonFilmografieLesen(ctx, person)
		if err != nil || z == nil {
			return nil, nil
		}
		var titel []meta.FilmografieTitel
		if json.Unmarshal([]byte(z.Daten), &titel) != nil {
			return nil, nil
		}
		if titel == nil {
			titel = []meta.FilmografieTitel{}
		}
		return titel, z
	}
	titel, z := lesen()
	if z != nil && z.Sprache == sprache && time.Since(z.Geholt) < filmografieAlter {
		return titel
	}
	fertig := s.filmografieHolen(person, sprache)
	if z != nil {
		return titel // veraltet: erst einmal das, was da ist
	}
	if fertig == nil {
		return nil
	}
	select {
	case <-fertig:
	case <-time.After(filmografieWarten):
		return nil
	case <-ctx.Done():
		return nil
	}
	titel, _ = lesen()
	return titel
}

// filmografieHolen fragt TMDb im Hintergrund — je Person nie zweimal
// gleichzeitig und nach einem Fehler eine Stunde lang nicht wieder. Der
// Kanal schliesst sich, wenn es fertig ist (nil = es wird nicht gefragt).
func (s *Server) filmografieHolen(person, sprache string) chan struct{} {
	h := &s.personenTMDb
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, da := h.laeuft[person]; da {
		return c
	}
	if t, da := h.fehler[person]; da && time.Since(t) < filmografiePause {
		return nil
	}
	if h.laeuft == nil {
		h.laeuft, h.fehler = map[string]chan struct{}{}, map[string]time.Time{}
	}
	c := make(chan struct{})
	h.laeuft[person] = c
	s.begleitet(func(ctx context.Context) {
		ok := false
		defer func() {
			h.mu.Lock()
			delete(h.laeuft, person)
			if ok {
				delete(h.fehler, person)
			} else {
				h.fehler[person] = time.Now()
			}
			h.mu.Unlock()
			close(c)
		}()
		tctx, ende := context.WithTimeout(ctx, 60*time.Second)
		defer ende()
		mt := s.metaR()
		if mt == nil {
			return
		}
		id, _ := strconv.Atoi(person)
		titel, err := mt.PersonFilmografie(tctx, id, sprache)
		if err != nil {
			s.log.Warn("filmografie bei tmdb", "person", person, "err", err)
			return
		}
		// Schon nachgetragene Freigaben bleiben (sie ändern sich kaum).
		if alt, err := s.st.PersonFilmografieLesen(ctx, person); err == nil && alt != nil {
			var vorher []meta.FilmografieTitel
			if json.Unmarshal([]byte(alt.Daten), &vorher) == nil {
				freigabenUebernehmen(titel, vorher)
			}
		}
		if titel == nil {
			titel = []meta.FilmografieTitel{}
		}
		roh, err := json.Marshal(titel)
		if err != nil {
			return
		}
		ok = s.st.PersonFilmografieSchreiben(ctx, person, sprache, string(roh), time.Now()) == nil
	})
	return c
}

// freigabenUebernehmen trägt geprüfte Freigaben aus einer früheren
// Fassung der Filmografie in die neue.
func freigabenUebernehmen(neu, alt []meta.FilmografieTitel) {
	nach := map[string]meta.FilmografieTitel{}
	for _, t := range alt {
		if t.AlterGeprueft {
			nach[t.Schluessel()] = t
		}
	}
	for i := range neu {
		if t, da := nach[neu[i].Schluessel()]; da {
			neu[i].AlterGeprueft, neu[i].Alter = true, t.Alter
		}
	}
}

// filmografieFreigabenMu: Freigaben trägt immer nur ein Aufruf zugleich
// nach — sonst schrieben zwei Kinderprofile gleichzeitig dieselbe Liste.
var filmografieFreigabenMu sync.Mutex

// filmografieFreigaben holt die Freigaben fehlender Titel, die noch keine
// geprüfte haben — die neuesten zuerst, höchstens
// filmografieFreigabenJeAufruf, aus dem Speicher der Wunsch-Vorschläge
// oder von TMDb (vier zugleich, mit Bremse je Profil) — und legt sie im
// Zwischenspeicher ab.
func (s *Server) filmografieFreigaben(ctx context.Context, konto, person string, titel []meta.FilmografieTitel,
	inMediathek map[string][]string) []meta.FilmografieTitel {
	var offen []int
	for i, t := range titel {
		if !t.AlterGeprueft && len(inMediathek[t.Schluessel()]) == 0 {
			offen = append(offen, i)
		}
	}
	if len(offen) == 0 {
		return titel
	}
	filmografieFreigabenMu.Lock()
	defer filmografieFreigabenMu.Unlock()
	geaendert := false
	var neu []int
	for _, i := range offen {
		k := titel[i].Art + ":" + strconv.Itoa(titel[i].TMDbID)
		if e, da := s.wuensche.detailHolen(k); da && e.voll {
			titel[i].AlterGeprueft, titel[i].Alter = true, e.v.AgeYears
			geaendert = true
			continue
		}
		if len(neu) < filmografieFreigabenJeAufruf {
			neu = append(neu, i)
		}
	}
	if len(neu) > 0 && s.wuensche.darf(konto) {
		tctx, fertig := context.WithTimeout(ctx, 8*time.Second)
		var wg sync.WaitGroup
		var mu sync.Mutex
		plaetze := make(chan struct{}, 4)
		spr := s.metaR().MetaSprache()
		for _, i := range neu {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				plaetze <- struct{}{}
				defer func() { <-plaetze }()
				d, err := s.metaR().WunschDetails(tctx, titel[i].Art, strconv.Itoa(titel[i].TMDbID), spr)
				if err != nil || d == nil {
					return
				}
				s.wuensche.detailMerken(*d)
				mu.Lock()
				titel[i].AlterGeprueft, titel[i].Alter = true, d.AgeYears
				geaendert = true
				mu.Unlock()
			}(i)
		}
		wg.Wait()
		fertig()
	}
	if geaendert {
		if roh, err := json.Marshal(titel); err == nil {
			_ = s.st.PersonFilmografieDaten(ctx, person, string(roh))
		}
	}
	return titel
}
