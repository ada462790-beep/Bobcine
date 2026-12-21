// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Fehlende Staffeln und Folgen einer Serie, Staffeln wünschen.
//
// Liegt von „Stick" (2025) nur Staffel 1 in der Mediathek, galt die Serie
// beim Wünschen als „Schon da" — obwohl TMDb längst Staffel 2 kennt. Jetzt
// vergleicht Bobcine die Staffeln von TMDb mit dem Bestand:
//
//   - GET /api/v1/items/{serienId} bekommt bei Serien mit TMDb-Kennung
//     tmdbId, fehlendeStaffeln (Nummer, Name, Folgenzahl, Datum, Poster, eigener
//     Wunsch) und fehlendeFolgen (je vorhandener Staffel die fehlenden
//     Folgen mit Nummer, Titel und Datum).
//   - Die Vorschläge beim Wünschen nennen bei Serien, die schon da sind,
//     welche Staffeln vorhanden sind und welche fehlen (wuensche_vorschlaege.go).
//   - Ein Wunsch kann einer Staffel gelten (POST /wishes mit staffel).
//
// Specials (Staffel 0) zählen nie als fehlend. Fehlend ist nur, was schon
// ausgestrahlt wurde; was noch kommt, steht mit erschienen=false und dem
// Datum da („kommt am …"), in der Zahl der fehlenden Folgen zählt es nicht.
//
// Was TMDb über die Staffeln weiss, liegt in der Datenbank (serie_tmdb)
// und wird höchstens einmal pro Woche neu gefragt: beim Öffnen einer
// Serie ohne frischen Zwischenspeicher und im Hintergrund nur beim Start
// und nach einem Metadaten-Lauf (SerienStaffelnVorholen) — nie in
// Abständen, damit die Platten schlafen können.
//
// Eine Staffel, die irgendwo in der Mediathek liegt — auch in einer
// Bibliothek, die das Profil nicht sieht —, ist nicht „fehlend"
// (store.SerieBestandVon), wie bei den Filmen einer Reihe.

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

const (
	// serieTMDbAlter: so lange gilt, was TMDb über die Staffeln sagt.
	serieTMDbAlter = 7 * 24 * time.Hour
	// serieTMDbPause: nach einem Fehler so lange nicht wieder fragen.
	serieTMDbPause = time.Hour
)

var (
	// serieTMDbWarten: so lange wartet die Seite einer Serie beim ersten
	// Öffnen auf TMDb (Variable für Tests). Dauert es länger, kommt sie
	// ohne die fehlenden Staffeln; beim nächsten Öffnen sind sie da.
	serieTMDbWarten = 3 * time.Second
	// serieVorholenPause: Luft zwischen zwei Serien beim Vorabholen. Die
	// Anfragen gehen ausserdem durch die Bremse von TMDb (meta.limiter).
	serieVorholenPause = 3 * time.Second
	// serieVorholenFehlerPause: nach einem Fehler so lange warten.
	serieVorholenFehlerPause = time.Minute
)

// staffelFehlt: eine fehlende Staffel in der Antwort einer Serie.
type staffelFehlt struct {
	Staffel    int                `json:"staffel"`
	Name       string             `json:"name,omitempty"`
	Folgen     int                `json:"folgen"`
	Datum      string             `json:"datum,omitempty"`
	Erschienen bool               `json:"erschienen"`
	Poster     string             `json:"poster,omitempty"`
	Wunsch     *store.WunschStand `json:"wunsch"`
	posterPfad string
}

// folgeFehlt: eine fehlende Folge einer vorhandenen Staffel. Wunsch: der
// eigene Wunsch für diese Folge — oder ein offener für ihre ganze Staffel,
// der sie deckt (wunsch_folge.go).
type folgeFehlt struct {
	Nr         int                `json:"nr"`
	Titel      string             `json:"titel,omitempty"`
	Datum      string             `json:"datum,omitempty"`
	Erschienen bool               `json:"erschienen"`
	Wunsch     *store.WunschStand `json:"wunsch"`
}

// folgenFehlen: die fehlenden Folgen einer vorhandenen Staffel. Anzahl
// zählt nur die ausgestrahlten.
type folgenFehlen struct {
	Staffel int          `json:"staffel"`
	Anzahl  int          `json:"anzahl"`
	Folgen  []folgeFehlt `json:"folgen"`
}

// staffelVergleich: was der Vergleich von TMDb und Bestand ergibt.
type staffelVergleich struct {
	Vorhanden []int
	Fehlend   []staffelFehlt // ausgestrahlte und kommende, nach Nummer
	Folgen    []folgenFehlen
}

// datumErschienen: ein Datum heute oder früher.
func datumErschienen(d string) bool { return d != "" && d <= reiheFehlendHeute() }

// staffelnVergleichen stellt die Staffeln von TMDb dem Bestand gegenüber.
// Specials fehlen nie. Eine Staffel gilt als vorhanden, sobald eine Folge
// daraus da ist; darin fehlen die Folgen, die TMDb kennt und die nicht da
// sind. Passt die Zählung nicht (Folgen ohne Nummer, Nummern über dem,
// was TMDb für die Staffel kennt — etwa absolute Zählung bei Anime), fehlt
// in dieser Staffel lieber nichts als zu viel.
func staffelnVergleichen(staffeln []meta.SerienStaffel, b store.SerieBestand) staffelVergleich {
	var v staffelVergleich
	for _, st := range staffeln {
		if st.Nummer <= 0 {
			continue
		}
		if b.HatStaffel(st.Nummer) {
			v.Vorhanden = append(v.Vorhanden, st.Nummer)
			da := b.Folgen[st.Nummer]
			if da[0] {
				continue
			}
			hoechste := 0
			for n := range da {
				hoechste = max(hoechste, n)
			}
			tmdbHoechste := 0
			for _, f := range st.Liste {
				tmdbHoechste = max(tmdbHoechste, f.Nr)
			}
			if len(st.Liste) == 0 || hoechste > tmdbHoechste {
				continue
			}
			ff := folgenFehlen{Staffel: st.Nummer, Folgen: []folgeFehlt{}}
			for _, f := range st.Liste {
				if da[f.Nr] {
					continue
				}
				e := datumErschienen(f.Datum)
				ff.Folgen = append(ff.Folgen, folgeFehlt{Nr: f.Nr, Titel: f.Titel, Datum: f.Datum, Erschienen: e})
				if e {
					ff.Anzahl++
				}
			}
			if len(ff.Folgen) > 0 {
				sort.Slice(ff.Folgen, func(i, j int) bool { return ff.Folgen[i].Nr < ff.Folgen[j].Nr })
				v.Folgen = append(v.Folgen, ff)
			}
			continue
		}
		e := datumErschienen(st.Datum)
		for _, f := range st.Liste {
			if datumErschienen(f.Datum) {
				e = true
				break
			}
		}
		v.Fehlend = append(v.Fehlend, staffelFehlt{Staffel: st.Nummer, Name: st.Name, Folgen: st.Folgen,
			Datum: st.Datum, Erschienen: e, posterPfad: st.PosterPfad})
	}
	sort.Ints(v.Vorhanden)
	sort.Slice(v.Fehlend, func(i, j int) bool { return v.Fehlend[i].Staffel < v.Fehlend[j].Staffel })
	sort.Slice(v.Folgen, func(i, j int) bool { return v.Folgen[i].Staffel < v.Folgen[j].Staffel })
	return v
}

// serieStaffelnLesen gibt die Staffeln einer TMDb-Serie aus dem
// Zwischenspeicher — und holt sie, wenn es keinen gibt oder er älter als
// eine Woche ist. Ohne Zwischenspeicher wartet es höchstens warten (0 =
// gar nicht); einen veralteten liefert es gleich und frischt ihn im
// Hintergrund auf. holen=false fragt TMDb gar nicht. nil: (noch) nichts da.
func (s *Server) serieStaffelnLesen(ctx context.Context, tmdbID string, warten time.Duration, holen bool) []meta.SerienStaffel {
	if s.metaR() == nil || !s.metaR().Ready() || !nurZiffern(tmdbID, 12) {
		return nil
	}
	sprache := s.metaR().MetaSprache()
	z, err := s.st.SerieTMDbLesen(ctx, tmdbID)
	if err != nil {
		return nil
	}
	var staffeln []meta.SerienStaffel
	if z != nil && json.Unmarshal([]byte(z.Daten), &staffeln) != nil {
		staffeln, z = nil, nil
	}
	if z != nil && z.Sprache == sprache && time.Since(z.Geholt) < serieTMDbAlter {
		return staffeln
	}
	if !holen {
		return staffeln
	}
	fertig := s.serieStaffelnHolen(tmdbID, sprache)
	if z != nil {
		return staffeln // veraltet: erst einmal das, was da ist
	}
	if fertig == nil || warten <= 0 {
		return nil
	}
	select {
	case <-fertig:
	case <-time.After(warten):
		return nil
	case <-ctx.Done():
		return nil
	}
	z, err = s.st.SerieTMDbLesen(ctx, tmdbID)
	if err != nil || z == nil || json.Unmarshal([]byte(z.Daten), &staffeln) != nil {
		return nil
	}
	return staffeln
}

// serieStaffelnHolen fragt TMDb im Hintergrund — je Serie nie zweimal
// gleichzeitig und nach einem Fehler eine Stunde lang nicht wieder. Der
// Kanal schliesst sich, wenn es fertig ist (nil = es wird nicht gefragt).
func (s *Server) serieStaffelnHolen(tmdbID, sprache string) chan struct{} {
	h := &s.serienTMDb
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, da := h.laeuft[tmdbID]; da {
		return c
	}
	if t, da := h.fehler[tmdbID]; da && time.Since(t) < serieTMDbPause {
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
		staffeln, err := mt.SerienStaffeln(tctx, tmdbID)
		if err != nil {
			s.log.Warn("staffeln bei tmdb", "serie", tmdbID, "err", err)
			return
		}
		if staffeln == nil {
			staffeln = []meta.SerienStaffel{}
		}
		roh, err := json.Marshal(staffeln)
		if err != nil {
			return
		}
		ok = s.st.SerieTMDbSchreiben(ctx, tmdbID, sprache, string(roh), time.Now()) == nil
	})
	return c
}

// serieHolenFehlgeschlagen: ging das letzte Holen dieser Serie schief?
func (s *Server) serieHolenFehlgeschlagen(tmdbID string) bool {
	h := &s.serienTMDb
	h.mu.Lock()
	defer h.mu.Unlock()
	_, da := h.fehler[tmdbID]
	return da
}

// serieVergleich: der Vergleich für eine Serie der Mediathek — nil ohne
// TMDb-Kennung oder ohne Staffeln von TMDb.
func (s *Server) serieVergleich(ctx context.Context, tmdbID string, warten time.Duration, holen bool) *staffelVergleich {
	staffeln := s.serieStaffelnLesen(ctx, tmdbID, warten, holen)
	if staffeln == nil {
		return nil
	}
	b, err := s.st.SerieBestandVon(ctx, tmdbID)
	if err != nil {
		return nil
	}
	v := staffelnVergleichen(staffeln, b)
	return &v
}

// serieFehlendErgaenzen setzt fehlendeStaffeln und fehlendeFolgen in die
// Antwort einer Serie (GET /items/{id}). Ohne TMDb-Kennung oder ohne
// Schlüssel bleibt sie, wie sie ist.
func (s *Server) serieFehlendErgaenzen(r *http.Request, it *store.Item, body map[string]any) {
	tmdb, _ := s.st.SourceID(r.Context(), it.ID, "tmdb")
	if !nurZiffern(tmdb, 12) {
		return
	}
	v := s.serieVergleich(r.Context(), tmdb, serieTMDbWarten, true)
	if v == nil {
		return
	}
	if len(v.Fehlend) > 0 || len(v.Folgen) > 0 {
		konto := accountOf(r).ID
		w, err := s.st.WuenscheZuStaffeln(r.Context(), konto, tmdb)
		if err == nil {
			for i := range v.Fehlend {
				if ws, da := w[v.Fehlend[i].Staffel]; da {
					ws := ws
					v.Fehlend[i].Wunsch = &ws
				}
			}
		}
		if len(v.Folgen) > 0 {
			if wf, err := s.st.WuenscheZuFolgen(r.Context(), konto, tmdb); err == nil {
				folgenWuenscheSetzen(v.Folgen, w, wf)
			}
		}
		for i := range v.Fehlend {
			v.Fehlend[i].Poster = wunschPosterAdresse(v.Fehlend[i].posterPfad, "w185")
		}
	}
	// Die Kennung der Serie: Damit wünschen die Apps eine Staffel.
	body["tmdbId"] = tmdb
	body["fehlendeStaffeln"] = nichtNil(v.Fehlend)
	body["fehlendeFolgen"] = nichtNil(v.Folgen)
}

// folgenWuenscheSetzen setzt an jede fehlende Folge den eigenen Wunsch —
// oder den offenen für ihre ganze Staffel, der sie deckt.
func folgenWuenscheSetzen(folgen []folgenFehlen, staffeln map[int]store.WunschStand, eigene map[store.FolgeNr]store.WunschStand) {
	for i := range folgen {
		for j := range folgen[i].Folgen {
			f := &folgen[i].Folgen[j]
			if ws, da := eigene[store.FolgeNr{Staffel: folgen[i].Staffel, Folge: f.Nr}]; da {
				ws := ws
				f.Wunsch = &ws
			} else if ws, da := store.StaffelWunschOffen(staffeln, folgen[i].Staffel); da {
				f.Wunsch = &ws
			}
		}
	}
}

func nichtNil[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}

// staffelPoster: das Poster einer Staffel aus dem Zwischenspeicher ("" =
// keins bekannt) — für einen Wunsch nach dieser Staffel.
func (s *Server) staffelPoster(ctx context.Context, tmdbID string, staffel int) string {
	for _, st := range s.serieStaffelnLesen(ctx, tmdbID, 0, false) {
		if st.Nummer == staffel {
			return st.PosterPfad
		}
	}
	return ""
}

// ---------------------------------------------------------- Vorabholen

// SerienStaffelnVorholen holt im Hintergrund, was TMDb über die Staffeln
// der Serien weiss, für die es keinen frischen Zwischenspeicher gibt —
// eine Serie nach der anderen, mit Pause dazwischen. Läuft nur, wenn es
// angestossen wird (beim Start, nach den Metadaten), nie in Abständen.
// Kommt ein Anstoss, während es läuft, läuft es danach noch einmal.
func (s *Server) SerienStaffelnVorholen(ctx context.Context) {
	v := &s.serienVorholen
	v.nochmal.Store(true)
	if !v.laeuft.CompareAndSwap(false, true) {
		return
	}
	s.begleitetMit(ctx, func(ctx context.Context) {
		defer v.laeuft.Store(false)
		for v.nochmal.Swap(false) && ctx.Err() == nil {
			s.serienStaffelnVorholenLauf(ctx)
		}
		v.gelaufen.Add(1)
	})
}

func (s *Server) serienStaffelnVorholenLauf(ctx context.Context) {
	if s.metaR() == nil || !s.metaR().Ready() {
		return
	}
	sprache := s.metaR().MetaSprache()
	alle, err := s.st.SerienTMDbKennungen(ctx)
	if err != nil || len(alle) == 0 {
		return
	}
	koepfe, err := s.st.SerienTMDbKoepfe(ctx)
	if err != nil {
		return
	}
	var kandidaten []string
	for _, id := range alle {
		if !nurZiffern(id, 12) {
			continue
		}
		if k, da := koepfe[id]; da && k.Sprache == sprache && time.Since(k.Geholt) < serieTMDbAlter {
			continue
		}
		kandidaten = append(kandidaten, id)
	}
	geholt, fehler := 0, 0
	defer func() {
		if geholt > 0 {
			s.log.Info("staffeln der serien", "bei tmdb geholt", geholt)
		}
	}()
	for i, id := range kandidaten {
		if ctx.Err() != nil {
			return
		}
		if i > 0 && !warten(ctx, serieVorholenPause) {
			return
		}
		fertig := s.serieStaffelnHolen(id, sprache)
		if fertig == nil {
			continue // nach einem Fehler vor Kurzem: diesmal nicht
		}
		select {
		case <-fertig:
		case <-ctx.Done():
			return
		}
		if s.serieHolenFehlgeschlagen(id) {
			if fehler++; fehler >= reiheVorholenFehlerHoechstens {
				s.log.Warn("staffeln der serien: tmdb antwortet nicht, später wieder",
					"offen", len(kandidaten)-i-1)
				return
			}
			if !warten(ctx, serieVorholenFehlerPause) {
				return
			}
			continue
		}
		fehler = 0
		geholt++
	}
}

// ---------------------------------------------------------- Vorschläge

// wunschStaffel: eine Staffel in einem Vorschlag beim Wünschen.
type wunschStaffel struct {
	Nr              int                `json:"nr"`
	Name            string             `json:"name,omitempty"`
	Folgen          int                `json:"folgen,omitempty"`
	Datum           string             `json:"datum,omitempty"`
	SchonGewuenscht bool               `json:"schonGewuenscht"`
	Wunsch          *store.WunschStand `json:"wunsch,omitempty"`
}

// wunschStaffeln: bei einer Serie, die schon da ist, welche Staffeln
// vorhanden sind, welche fehlen (ausgestrahlt) und welche noch kommen.
type wunschStaffeln struct {
	Vorhanden []int           `json:"vorhanden"`
	Fehlend   []wunschStaffel `json:"fehlend"`
	Kommend   []wunschStaffel `json:"kommend"`
}

// wunschStaffelnFuer: die Staffeln einer vorhandenen Serie für einen
// Vorschlag — nil, wenn nichts bekannt ist. Fragt TMDb nur, wenn das
// Profil noch darf (dieselbe Bremse wie die Suche), und wartet kurz.
func (s *Server) wunschStaffelnFuer(ctx context.Context, konto, tmdbID string, gewuenscht map[string]bool) *wunschStaffeln {
	holen := true
	if z, err := s.st.SerieTMDbLesen(ctx, tmdbID); err == nil && z == nil && !s.wuensche.darf(konto) {
		holen = false
	}
	v := s.serieVergleich(ctx, tmdbID, 2*time.Second, holen)
	if v == nil {
		return nil
	}
	eigene, _ := s.st.WuenscheZuStaffeln(ctx, konto, tmdbID)
	out := &wunschStaffeln{Vorhanden: nichtNil(v.Vorhanden), Fehlend: []wunschStaffel{}, Kommend: []wunschStaffel{}}
	for _, f := range v.Fehlend {
		ws := wunschStaffel{Nr: f.Staffel, Name: f.Name, Folgen: f.Folgen, Datum: f.Datum,
			SchonGewuenscht: gewuenscht["series:"+tmdbID+":s"+strconv.Itoa(f.Staffel)]}
		if w, da := eigene[f.Staffel]; da {
			w := w
			ws.Wunsch = &w
		}
		if f.Erschienen {
			out.Fehlend = append(out.Fehlend, ws)
		} else {
			out.Kommend = append(out.Kommend, ws)
		}
	}
	return out
}

// ---------------------------------------------------------- Wünschen

// wunschStaffelDaten: die Angaben für einen Wunsch nach einer Staffel
// (POST /wishes mit staffel). Die Serie muss in einer Bibliothek stehen,
// die das Profil sieht: Gewünscht wird ein Teil von etwas, das da ist.
// Damit gilt auch die Altersgrenze — wer die Serie sieht, darf sie. Sonst
// 404, wie für einen Titel, den es nicht gibt. Titel, Jahr und Kennungen
// kommen von der Serie in der Mediathek, das Poster von der Staffel.
func (s *Server) wunschStaffelDaten(w http.ResponseWriter, r *http.Request, tmdb string, staffel int, titel string) (store.WunschDaten, bool) {
	ctx := r.Context()
	scope, err := s.scope(r)
	if err != nil {
		failErr(w, err)
		return store.WunschDaten{}, false
	}
	ids, err := s.st.TitelDa(ctx, scope, []store.TitelKandidat{{Art: "series", TMDbID: tmdb}})
	if err != nil {
		failErr(w, err)
		return store.WunschDaten{}, false
	}
	if len(ids) != 1 || ids[0] == "" {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return store.WunschDaten{}, false
	}
	it, err := s.st.Item(ctx, ids[0])
	if err != nil || it == nil {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return store.WunschDaten{}, false
	}
	d := store.WunschDaten{Titel: it.Title, Jahr: it.Year, Art: "series", TMDbID: tmdb, IMDbID: it.IMDbID,
		Originaltitel: wennAnders(it.OriginalTitle, it.Title), Staffel: staffel}
	if d.Titel == "" {
		d.Titel = kuerzen(titel, 200)
	}
	if !meta.IMDbGueltig(d.IMDbID) {
		d.IMDbID = ""
	}
	d.PosterPfad = s.staffelPoster(ctx, tmdb, staffel)
	if d.PosterPfad == "" {
		if e, da := s.wuensche.detailHolen("series:" + tmdb); da {
			d.PosterPfad = e.v.PosterPfad
		}
	}
	return d, true
}
