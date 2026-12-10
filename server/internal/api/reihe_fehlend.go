// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Filmreihen vollständig anzeigen, fehlende Filme wünschen (Issue #3).
//
// GET /api/v1/collections/{id} bekommt bei Reihen, die einer TMDb-Sammlung
// zugeordnet sind, zwei Felder dazu:
//
//   - reihenfolge: alle Filme der Sammlung nach Erscheinungsdatum —
//     vorhandene mit ihrer Kennung, fehlende als „tmdb:<id>". Vorhandene
//     Filme, die TMDb nicht zur Sammlung zählt, hängen hinten an.
//   - fehlend: die Filme, die in der Mediathek fehlen, mit Poster-Adresse,
//     Erscheinungsdatum und dem eigenen Wunsch dazu.
//
// Gezählt (anzahl) wird weiter nur, was vorhanden ist.
//
// Was TMDb über die Sammlung weiss, liegt in der Datenbank (reihe_tmdb)
// und wird höchstens einmal pro Woche neu gefragt. Beim allerersten Öffnen
// wartet die Antwort kurz darauf; dauert es länger, kommt sie ohne die
// neuen Felder, und beim nächsten Öffnen sind sie da.
//
// Kinderprofile sehen einen fehlenden Film nur, wenn sie ihn sehen
// dürften, wäre er da — nach denselben Regeln wie beim Wünschen
// (wunschAnlegen): Freigabe innerhalb der Grenze, ohne Freigabe nur mit
// „Ohne Freigabe erlauben".
//
// Ein Film, der irgendwo in der Mediathek liegt — auch in einer Bibliothek,
// die das Profil nicht sieht —, ist nicht „fehlend": Sonst böte Bobcine an,
// ihn zu wünschen, und verriete beim Wünschen („schon da"), dass es ihn gibt.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/ablage"
	"bobcine/internal/meta"
	"bobcine/internal/store"
)

const (
	// reiheTMDbAlter: so lange gilt, was TMDb über eine Sammlung gesagt hat.
	reiheTMDbAlter = 7 * 24 * time.Hour
	// reiheTMDbPause: nach einem Fehler so lange nicht wieder fragen.
	reiheTMDbPause = time.Hour
	// reiheFehlendOrdner: die Poster fehlender Filme (im Datenordner).
	reiheFehlendOrdner = "reihe-fehlend"
)

// reiheTMDbWarten: so lange wartet die erste Antwort auf TMDb (Variable
// für Tests).
var reiheTMDbWarten = 3 * time.Second

// reihenTMDbHolen: welche Sammlungen gerade geholt werden und wann es
// zuletzt schiefging. Der Nullwert ist bereit.
type reihenTMDbHolen struct {
	mu     sync.Mutex
	laeuft map[string]chan struct{}
	fehler map[string]time.Time
}

// reiheFehlend: ein fehlender Film in der Antwort einer Reihe.
type reiheFehlend struct {
	TMDbID        int                `json:"tmdbId"`
	Titel         string             `json:"titel"`
	Originaltitel string             `json:"originaltitel"`
	Jahr          int                `json:"jahr"`
	Erscheint     string             `json:"erscheint"`
	Erschienen    bool               `json:"erschienen"`
	Poster        string             `json:"poster"`
	Beschreibung  string             `json:"beschreibung"`
	IMDbID        string             `json:"imdbId,omitempty"`
	Wunsch        *store.WunschStand `json:"wunsch"`
}

// reiheTeileLesen gibt die Teile einer TMDb-Sammlung aus dem
// Zwischenspeicher — und holt sie, wenn es keinen gibt oder er älter als
// eine Woche ist. Ohne Zwischenspeicher wartet es kurz (reiheTMDbWarten);
// einen veralteten liefert es gleich und frischt ihn im Hintergrund auf.
// nil ohne Fehler: (noch) nichts da.
func (s *Server) reiheTeileLesen(ctx context.Context, tmdbID string) []meta.ReihenTeil {
	if s.metaR() == nil || !s.metaR().Ready() {
		return nil
	}
	sprache := s.metaR().MetaSprache()
	z, err := s.st.ReiheTMDbLesen(ctx, tmdbID)
	if err != nil {
		return nil
	}
	var teile []meta.ReihenTeil
	if z != nil {
		if json.Unmarshal([]byte(z.Daten), &teile) != nil {
			teile, z = nil, nil
		}
	}
	frisch := z != nil && z.Sprache == sprache && time.Since(z.Geholt) < reiheTMDbAlter
	if frisch {
		return teile
	}
	fertig := s.reiheTeileHolen(tmdbID, sprache)
	if z != nil {
		return teile // veraltet: erst einmal das, was da ist
	}
	if fertig == nil {
		return nil
	}
	select {
	case <-fertig:
	case <-time.After(reiheTMDbWarten):
		return nil
	case <-ctx.Done():
		return nil
	}
	z, err = s.st.ReiheTMDbLesen(ctx, tmdbID)
	if err != nil || z == nil || json.Unmarshal([]byte(z.Daten), &teile) != nil {
		return nil
	}
	return teile
}

// reiheTeileHolen fragt TMDb im Hintergrund — je Sammlung nie zweimal
// gleichzeitig und nach einem Fehler eine Stunde lang nicht wieder. Zurück
// kommt ein Kanal, der sich schliesst, wenn es fertig ist (nil = es wird
// gerade nicht gefragt).
func (s *Server) reiheTeileHolen(tmdbID, sprache string) chan struct{} {
	return s.reiheTeileHolenMit(tmdbID, sprache, true)
}

// reiheTeileHolenMit: wie reiheTeileHolen. Mit listeVergessen rechnet die
// Liste der Reihen danach neu — eine Reihe mit einem Film kann dadurch
// sichtbar werden (reihe_einzeln.go). Das Vorabholen lässt es weg und tut
// es einmal am Ende.
func (s *Server) reiheTeileHolenMit(tmdbID, sprache string, listeVergessen bool) chan struct{} {
	h := &s.reihenTMDb
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, da := h.laeuft[tmdbID]; da {
		return c
	}
	if t, da := h.fehler[tmdbID]; da && time.Since(t) < reiheTMDbPause {
		return nil
	}
	if h.laeuft == nil {
		h.laeuft, h.fehler = map[string]chan struct{}{}, map[string]time.Time{}
	}
	c := make(chan struct{})
	h.laeuft[tmdbID] = c
	s.begleitet(func(ctx context.Context) {
		ok := false
		defer func() {
			h.mu.Lock()
			delete(h.laeuft, tmdbID)
			if ok {
				delete(h.fehler, tmdbID)
			} else {
				h.fehler[tmdbID] = time.Now()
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
		name, teile, err := mt.ReiheTeileUndName(tctx, tmdbID)
		if err != nil {
			s.log.Warn("filmreihe bei tmdb", "sammlung", tmdbID, "err", err)
			return
		}
		if teile == nil {
			teile = []meta.ReihenTeil{}
		}
		roh, err := json.Marshal(teile)
		if err != nil {
			return
		}
		ok = s.st.ReiheTMDbSchreibenMitName(ctx, tmdbID, sprache, name, string(roh), time.Now()) == nil
		if ok && listeVergessen {
			s.antworten.vergessen("/api/v1/collections")
		}
	})
	return c
}

// reiheFehlendHeute: das heutige Datum (YYYY-MM-DD); für Tests stellbar.
var reiheFehlendHeute = func() string { return time.Now().Format("2006-01-02") }

// teilErschienen: Datum heute oder früher — oder ohne Datum, wenn TMDb
// „Released" sagt.
func teilErschienen(t meta.ReihenTeil) bool {
	if t.Erscheint != "" {
		return t.Erscheint <= reiheFehlendHeute()
	}
	return t.Status == "Released"
}

// teilFuerProfil: dürfte dieses Profil den Film sehen, wäre er da?
// Dieselbe Regel wie beim Wünschen (wunschAnlegen).
func teilFuerProfil(q store.Query, t meta.ReihenTeil) bool {
	if !(q.MitAltersgrenze || q.MaxAge > 0) {
		return true
	}
	if t.Alter == nil {
		return q.AllowUnrated
	}
	return *t.Alter <= q.MaxAge
}

// reiheFehlendErgaenzen setzt reihenfolge und fehlend in die Antwort einer
// Reihe. Ohne TMDb-Sammlung oder ohne Schlüssel bleibt sie, wie sie ist.
//
// Die Sammlung ist die eigene Kennung der Reihe oder — bei NFO-, Emby-
// und erkannten Reihen ohne eine — die aus ihren Filmen hergeleitete
// (store.Reihe.TMDbSammlung, reihe_sammlung.go). Name, Bild und Filme der
// Reihe bleiben dabei, wie sie sind; nur die fehlenden kommen dazu.
func (s *Server) reiheFehlendErgaenzen(r *http.Request, x *store.Reihe, a *reiheAntwort) {
	sammlung := x.TMDbSammlung()
	if sammlung == "" {
		return
	}
	teile := s.reiheTeileLesen(r.Context(), sammlung)
	if teile == nil {
		return
	}
	reihenfolge, fehlend, fehlendeKennungen, gut := s.reihenfolgeBilden(r, x, a, teile)
	if !gut {
		return
	}
	if len(fehlend) > 0 {
		if w, err := s.st.WuenscheZuTMDb(r.Context(), accountOf(r).ID, "movie", fehlendeKennungen); err == nil {
			for i := range fehlend {
				if ws, da := w[strconv.Itoa(fehlend[i].TMDbID)]; da {
					ws := ws
					fehlend[i].Wunsch = &ws
				}
			}
		}
	}
	a.Reihenfolge, a.Fehlend = reihenfolge, fehlend
}

// reihenfolgeBilden: alle Filme der Sammlung in der Reihenfolge von TMDb —
// vorhandene, die das Profil sieht, mit ihrer Kennung, fehlende als
// „tmdb:<id>" — und die fehlenden selbst (ohne Wunsch). Vorhandene Filme,
// die TMDb nicht zur Sammlung zählt, hängen hinten an. gut: false, wenn
// sich das nicht sagen liess.
func (s *Server) reihenfolgeBilden(r *http.Request, x *store.Reihe, a *reiheAntwort,
	teile []meta.ReihenTeil) (reihenfolge []string, fehlend []reiheFehlend, fehlendeKennungen []string, gut bool) {
	q, err := s.scope(r)
	if err != nil {
		return nil, nil, nil, false
	}
	kennungen := make([]string, 0, len(teile))
	for _, t := range teile {
		kennungen = append(kennungen, strconv.Itoa(t.TMDbID))
	}
	inMediathek, err := s.st.FilmeMitTMDb(r.Context(), kennungen)
	if err != nil {
		return nil, nil, nil, false
	}
	sichtbar := make(map[string]bool, len(a.Items))
	for _, v := range a.Items {
		sichtbar[v.ID] = true
	}
	platziert := map[string]bool{}
	reihenfolge = []string{}
	for _, t := range teile {
		k := strconv.Itoa(t.TMDbID)
		if ids := inMediathek[k]; len(ids) > 0 {
			// Vorhanden: an dieser Stelle, wenn das Profil ihn in der Reihe
			// sieht; sonst gar nicht.
			for _, id := range ids {
				if sichtbar[id] && !platziert[id] {
					reihenfolge = append(reihenfolge, id)
					platziert[id] = true
				}
			}
			continue
		}
		if !teilFuerProfil(q, t) {
			continue
		}
		f := reiheFehlend{TMDbID: t.TMDbID, Titel: t.Titel, Originaltitel: t.Originaltitel,
			Jahr: jahrAus(t.Erscheint), Erscheint: t.Erscheint, Erschienen: teilErschienen(t),
			Beschreibung: t.Beschreibung, IMDbID: t.IMDbID}
		if f.Originaltitel == "" {
			f.Originaltitel = f.Titel
		}
		if t.PosterPfad != "" {
			f.Poster = "/api/v1/collections/" + x.ID + "/fehlend/" + k + "/poster"
		}
		reihenfolge = append(reihenfolge, "tmdb:"+k)
		fehlend = append(fehlend, f)
		fehlendeKennungen = append(fehlendeKennungen, k)
	}
	// Was TMDb nicht zur Sammlung zählt, kommt hinten dran — in der
	// bisherigen Reihenfolge.
	for _, v := range a.Items {
		if !platziert[v.ID] {
			reihenfolge = append(reihenfolge, v.ID)
			platziert[v.ID] = true
		}
	}
	return reihenfolge, fehlend, fehlendeKennungen, true
}

func jahrAus(datum string) int {
	if len(datum) < 4 {
		return 0
	}
	j, err := strconv.Atoi(datum[:4])
	if err != nil {
		return 0
	}
	return j
}

// reiheFehlendPoster: GET /api/v1/collections/{id}/fehlend/{tmdbId}/poster
//
// Nur für einen Film, den die Reihe diesem Profil als fehlend zeigt — ein
// Kind bekommt das Poster eines Films ab 16 auch über die Adresse nicht.
// Das Bild kommt einmal von TMDb und liegt danach im Datenordner; ?w=
// verkleinert wie bei allen Postern (bildgroesse.go).
func (s *Server) reiheFehlendPoster(w http.ResponseWriter, r *http.Request) {
	stand := store.Stand()
	x, a, err := s.reiheFuer(r)
	if err != nil {
		failErr(w, err)
		return
	}
	s.reiheFehlendErgaenzen(r, x, a)
	kennung := r.PathValue("tmdbId")
	gefunden := false
	for _, f := range a.Fehlend {
		if strconv.Itoa(f.TMDbID) == kennung && f.Poster != "" {
			gefunden = true
			break
		}
	}
	if !gefunden || s.dataDir == "" {
		fail(w, http.StatusNotFound, "kein bild")
		return
	}
	var datei string
	for _, t := range s.reiheTeileLesen(r.Context(), x.TMDbSammlung()) {
		if strconv.Itoa(t.TMDbID) == kennung {
			datei = strings.TrimPrefix(t.PosterPfad, "/")
		}
	}
	if !meta.PosterDatei.MatchString(datei) {
		fail(w, http.StatusNotFound, "kein bild")
		return
	}
	ordner := filepath.Join(s.dataDir, reiheFehlendOrdner)
	// Der Name trägt die TMDb-Kennung und die Datei bei TMDb: Ändert TMDb
	// das Poster, ist es eine neue Datei.
	name := "rf-" + kennung + "-" + datei
	if _, err := os.Stat(filepath.Join(ordner, name)); err != nil {
		tctx, ende := context.WithTimeout(r.Context(), 15*time.Second)
		daten, _, err := s.metaR().ReihenPoster(tctx, datei)
		ende()
		if err != nil {
			fail(w, http.StatusNotFound, "kein bild")
			return
		}
		if err := os.MkdirAll(ordner, 0o755); err != nil {
			fail(w, http.StatusNotFound, "kein bild")
			return
		}
		ziel := filepath.Join(ordner, name)
		if err := ablage.Einmal(ziel, func() error {
			return ablage.Schreiben(ziel, bytes.NewReader(daten), 0)
		}); err != nil {
			fail(w, http.StatusNotFound, "kein bild")
			return
		}
	}
	s.bildSenden(w, r, ordner, name, "poster", stand)
}

// reiheFuer: die Reihe mit den Filmen, die dieses Profil daraus sieht —
// oder ErrNotFound, wenn sie für das Profil nicht da ist.
func (s *Server) reiheFuer(r *http.Request) (*store.Reihe, *reiheAntwort, error) {
	x, err := s.st.Reihe(r.Context(), r.PathValue("id"))
	if err != nil {
		return nil, nil, err
	}
	// Eine aufgelöste Reihe sieht nur noch der Besitzer — damit er sie
	// wiederherstellen kann.
	if x.Hidden && !accountOf(r).IsAdmin {
		return nil, nil, store.ErrNotFound
	}
	items, err := s.sichtbar(r, x.ItemIDs)
	if err != nil {
		return nil, nil, err
	}
	if !accountOf(r).IsAdmin && !s.reihenSicht(r).zeigt(x, len(items)) {
		return nil, nil, store.ErrNotFound
	}
	a := &reiheAntwort{ID: x.ID, Name: x.Name, Overview: x.Overview, Source: x.Source,
		Hidden: x.Hidden, Anzahl: len(items), Items: items, ZuletztNeu: zuletztNeu(items)}
	reiheBilder(x, a)
	return x, a, nil
}

// reiheFehlendPosterWeg: die Adresse des Posters eines fehlenden Films —
// darauf gilt wie bei jedem Bild der Bild- oder Medienschlüssel.
func reiheFehlendPosterWeg(p string) bool {
	if !strings.HasPrefix(p, "/api/v1/collections/") || !strings.HasSuffix(p, "/poster") {
		return false
	}
	teile := strings.Split(strings.TrimPrefix(p, "/api/v1/collections/"), "/")
	return len(teile) == 4 && teile[1] == "fehlend"
}

// reiheFehlendOriginale: die Namen der Poster fehlender Filme ohne Endung
// — damit verwaisteKleineWeg ihre verkleinerten Fassungen stehen lässt.
func (s *Server) reiheFehlendOriginale() []string {
	if s.dataDir == "" {
		return nil
	}
	eintraege, err := os.ReadDir(filepath.Join(s.dataDir, reiheFehlendOrdner))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range eintraege {
		out = append(out, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
	}
	return out
}
