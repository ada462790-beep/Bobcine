// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Die Personenseite: Foto, Biografie, Quellen. Siehe
// meta/person.go.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"bobcine/internal/meta"
)

var (
	personBildName = regexp.MustCompile(`^person-\d+\.jpg$`)
	personHolenMu  sync.Mutex // eine Anfrage nach der anderen an TMDb
)

type personAntwort struct {
	meta.Person
	Bild string `json:"bild,omitempty"`
}

// person: GET /api/v1/persons/{name}
func (s *Server) person(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" || len(name) > 120 {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	// Nur Personen, die in einem Titel stehen, den dieses Profil sehen
	// darf. Sonst wäre Bobcine ein offener Durchgang zu TMDb.
	if !s.personSichtbar(r, name) {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}

	p := s.personLaden(r, name)
	p.Name = name
	a := personAntwort{Person: p}
	if p.BildDatei != "" {
		a.Bild = "/api/v1/persons/" + url.PathEscape(name) + "/bild"
	}
	ok(w, a)
}

// personLaden: die Angaben zu einer Person aus dem Zwischenspeicher —
// und von TMDb, wenn es keine gibt oder sie älter als 30 Tage sind. Die
// Personenseite und ihre Filmografie fragen zugleich; wer zweitens kommt,
// wartet und nimmt dann, was der erste geholt hat.
func (s *Server) personLaden(r *http.Request, name string) meta.Person {
	var p meta.Person
	daten, geholt, da := s.st.PersonInfo(r.Context(), name)
	veraltet := !da || time.Since(geholt) > 30*24*time.Hour
	if veraltet && s.metaR() != nil && s.metaR().Ready() {
		personHolenMu.Lock()
		// Inzwischen geholt (die andere Anfrage)? Dann das.
		if d2, g2, da2 := s.st.PersonInfo(r.Context(), name); da2 && time.Since(g2) <= 30*24*time.Hour {
			daten, da, veraltet = d2, true, false
		}
		if veraltet {
			neu, err := s.metaR().PersonHolen(r.Context(), name)
			if err == nil {
				personHolenMu.Unlock()
				if raw, err := json.Marshal(struct {
					meta.Person
					BildDatei string `json:"bildDatei,omitempty"`
				}{*neu, neu.BildDatei}); err == nil {
					_ = s.st.SetPersonInfo(r.Context(), name, string(raw))
				}
				return *neu
			}
		}
		personHolenMu.Unlock()
	}
	if da {
		_ = json.Unmarshal([]byte(daten), &p)
		var mitBild struct {
			BildDatei string `json:"bildDatei"`
		}
		_ = json.Unmarshal([]byte(daten), &mitBild)
		p.BildDatei = mitBild.BildDatei
	}
	return p
}

// personBild: GET /api/v1/persons/{name}/bild
func (s *Server) personBild(w http.ResponseWriter, r *http.Request) {
	// Wie bei der Personenseite: nur Personen aus Titeln, die dieses
	// Profil sehen darf. Sonst liesse sich über die Bilder abfragen, wer in
	// verborgenen Titeln mitspielt.
	if !s.personSichtbar(r, r.PathValue("name")) {
		fail(w, http.StatusNotFound, "kein bild")
		return
	}
	daten, _, da := s.st.PersonInfo(r.Context(), r.PathValue("name"))
	var mitBild struct {
		BildDatei string `json:"bildDatei"`
	}
	if da {
		_ = json.Unmarshal([]byte(daten), &mitBild)
	}
	if !da || !personBildName.MatchString(mitBild.BildDatei) || s.metaR() == nil {
		fail(w, http.StatusNotFound, "kein bild")
		return
	}
	f, err := os.Open(filepath.Join(s.metaR().ArtDir(), mitBild.BildDatei))
	if err != nil {
		fail(w, http.StatusNotFound, "kein bild")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		fail(w, http.StatusNotFound, "kein bild")
		return
	}
	bildAufbewahren(w, r, mitBild.BildDatei, info)
	http.ServeContent(w, r, "bild.jpg", info.ModTime(), f)
}

// personSichtbar: steht die Person in mindestens einem Titel, den dieses
// Profil sehen darf?
func (s *Server) personSichtbar(r *http.Request, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return false
	}
	q, err := s.scope(r)
	if err != nil {
		return false
	}
	// Die Abfrage sucht nach Teilen des Namens („Tom" fände „Tom Hanks");
	// hier zählt nur der genaue Name in der Besetzung.
	q.Person, q.Limit = name, 50
	treffer, err := s.st.Query(r.Context(), q)
	if err != nil {
		return false
	}
	for _, it := range treffer {
		leute, err := s.st.Besetzung(r.Context(), it.ID)
		if err != nil {
			continue
		}
		for _, p := range leute {
			if strings.EqualFold(strings.TrimSpace(p.Name), name) {
				return true
			}
		}
	}
	return false
}
