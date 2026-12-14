// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Bewertungen von IMDb übernehmen (Issue #10, Teil 3).
//
// IMDb hat keine Schnittstelle für persönliche Bewertungen. Was geht, ist
// der Export unter „Your Ratings" (CSV): hochladen, Bobcine ordnet jede
// Zeile über die IMDb-Nummer (Spalte „Const", etwa tt0133093) einem Titel
// der Mediathek zu — nie über den Namen. Bestehende Bewertungen bleiben,
// ausser man wählt „überschreiben". Titel, die nicht da sind, werden
// gezählt und auf Wunsch als Wunsch angelegt; die Bewertung merkt sich
// Bobcine dazu und setzt sie, sobald der Titel kommt.
//
// Sich mit Konto und Passwort bei IMDb anzumelden, tut Bobcine nicht: Es
// gibt dafür keine offizielle Schnittstelle — es hiesse, das Passwort zu
// speichern und die Webseite fernzusteuern.

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// imdbHoechstens: so gross darf ein Export sein. 10 000 Bewertungen sind
// rund 2 MB; mehr als 8 MB ist kein Export der eigenen Bewertungen.
const imdbHoechstens = 8 << 20

// imdbZeilenHoechstens: so viele Zeilen liest der Import höchstens.
const imdbZeilenHoechstens = 50_000

// imdbWuenscheHoechstens: so viele Wünsche legt ein Import höchstens an.
const imdbWuenscheHoechstens = 1000

// imdbLaeuft: ein Import zur Zeit, für den ganzen Server — der Export
// liegt dabei ganz im Speicher.
var imdbLaeuft sync.Mutex

// imdbErgebnis: was der Import getan hat.
type imdbErgebnis struct {
	Zeilen        int `json:"zeilen"`
	Uebernommen   int `json:"uebernommen"`
	SchonBewertet int `json:"schonBewertet"`
	NichtDa       int `json:"nichtDa"`
	AlsWunsch     int `json:"alsWunsch"`
	Ungueltig     int `json:"ungueltig"`
}

// imdbZeile: eine Bewertung aus dem Export.
type imdbZeile struct {
	kennung string
	wert    int
	tag     int64
	titel   string
	art     string // movie | series | episode | ""
	jahr    int
}

func (s *Server) imdbImport(w http.ResponseWriter, r *http.Request) {
	acc := accountOf(r)
	if r.ContentLength > imdbHoechstens {
		fail(w, http.StatusRequestEntityTooLarge, "Die Datei ist zu gross (höchstens 8 MB).")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, imdbHoechstens+1<<20)
	if !imdbLaeuft.TryLock() {
		fail(w, http.StatusConflict, "Gerade läuft schon eine Übernahme. Bitte gleich noch einmal.")
		return
	}
	defer imdbLaeuft.Unlock()

	var quelle io.Reader = r.Body
	if istFormular(r) {
		mr, err := r.MultipartReader()
		if err != nil {
			fail(w, http.StatusBadRequest, "Keine Datei im Feld „datei“.")
			return
		}
		quelle = nil
		for {
			teil, err := mr.NextPart()
			if err != nil {
				break
			}
			if teil.FormName() == "datei" {
				quelle = teil
				break
			}
		}
		if quelle == nil {
			fail(w, http.StatusBadRequest, "Keine Datei im Feld „datei“.")
			return
		}
	}
	roh, err := io.ReadAll(io.LimitReader(quelle, imdbHoechstens+1))
	if err != nil || len(roh) > imdbHoechstens {
		fail(w, http.StatusRequestEntityTooLarge, "Die Datei ist zu gross (höchstens 8 MB).")
		return
	}
	zeilen, ungueltig, err := imdbLesen(roh)
	if err != nil {
		fail(w, http.StatusBadRequest, "Das ist kein Export der IMDb-Bewertungen: Es fehlen die Spalten „Const“ und „Your Rating“.")
		return
	}
	q := r.URL.Query()
	ueberschreiben := q.Get("ueberschreiben") == "1"
	wuensche := q.Get("wuensche") == "1"

	erg, err := s.imdbUebernehmen(r.Context(), acc, zeilen, ueberschreiben, wuensche)
	if err != nil {
		failErr(w, err)
		return
	}
	erg.Ungueltig += ungueltig
	s.st.Log(r.Context(), "info", "abgleich", "Ein Profil hat Bewertungen von IMDb übernommen")
	ok(w, erg)
}

// imdbLesen liest den Export. Robust gegen das, was Tabellenprogramme
// daraus machen: BOM, Anführungszeichen, Semikolon statt Komma, andere
// Reihenfolge und Gross-/Kleinschreibung der Spalten.
func imdbLesen(roh []byte) (out []imdbZeile, ungueltig int, err error) {
	roh = bytes.TrimPrefix(roh, []byte("\xef\xbb\xbf"))
	erste, _, _ := bytes.Cut(roh, []byte("\n"))
	trenner := ','
	if bytes.Count(erste, []byte(";")) > bytes.Count(erste, []byte(",")) {
		trenner = ';'
	}
	cr := csv.NewReader(bytes.NewReader(roh))
	cr.Comma = trenner
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	kopf, err := cr.Read()
	if err != nil {
		return nil, 0, err
	}
	spalte := map[string]int{}
	for i, k := range kopf {
		k = strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimPrefix(k, "\ufeff"), `"`)))
		if _, da := spalte[k]; !da {
			spalte[k] = i
		}
	}
	finde := func(namen ...string) int {
		for _, n := range namen {
			if i, da := spalte[n]; da {
				return i
			}
		}
		return -1
	}
	iConst := finde("const", "tconst", "imdb id", "imdbid")
	iWert := finde("your rating", "yourrating", "my rating")
	if iConst < 0 || iWert < 0 {
		return nil, 0, errors.New("spalten_fehlen")
	}
	iTag := finde("date rated", "date_rated", "created")
	iTitel := finde("title", "original title")
	iArt := finde("title type", "titletype", "type")
	iJahr := finde("year")
	feld := func(z []string, i int) string {
		if i < 0 || i >= len(z) {
			return ""
		}
		return strings.TrimSpace(z[i])
	}
	gesehen := map[string]bool{}
	for len(out)+ungueltig < imdbZeilenHoechstens {
		z, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			ungueltig++
			continue
		}
		if len(z) == 1 && strings.TrimSpace(z[0]) == "" {
			continue
		}
		x := imdbZeile{kennung: strings.ToLower(feld(z, iConst)), titel: feld(z, iTitel), art: imdbArt(feld(z, iArt))}
		if !meta.IMDbGueltig(x.kennung) || gesehen[x.kennung] {
			ungueltig++
			continue
		}
		f, err := strconv.ParseFloat(strings.Replace(feld(z, iWert), ",", ".", 1), 64)
		if err != nil || math.IsNaN(f) || f < 1 || f > 10 {
			ungueltig++
			continue
		}
		x.wert = min(10, max(1, int(math.Floor(f+0.5))))
		if t, err := time.Parse("2006-01-02", firstN(feld(z, iTag), 10)); err == nil {
			x.tag = t.UTC().Unix()
		}
		x.jahr, _ = strconv.Atoi(firstN(feld(z, iJahr), 4))
		gesehen[x.kennung] = true
		out = append(out, x)
	}
	return out, ungueltig, nil
}

func firstN(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// imdbArt: „Movie", „TV Series", „tvMiniSeries" … → movie | series | episode.
func imdbArt(t string) string {
	t = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(t, " ", ""), "-", ""))
	switch t {
	case "movie", "tvmovie", "video", "short", "tvshort", "tvspecial", "film":
		return "movie"
	case "tvseries", "tvminiseries", "series", "miniseries":
		return "series"
	case "tvepisode", "episode":
		return "episode"
	}
	return ""
}

// imdbUebernehmen setzt die Bewertungen an die Titel, die das Profil sehen
// darf; was fehlt, wird gezählt und auf Wunsch als Wunsch angelegt.
func (s *Server) imdbUebernehmen(ctx context.Context, acc *store.Account, zeilen []imdbZeile,
	ueberschreiben, wuensche bool) (imdbErgebnis, error) {
	erg := imdbErgebnis{Zeilen: len(zeilen)}
	kennungen := make([]string, 0, len(zeilen))
	for _, z := range zeilen {
		kennungen = append(kennungen, z.kennung)
	}
	titel, err := s.st.TitelNachIMDb(ctx, kennungen)
	if err != nil {
		return erg, err
	}
	prefs, _ := s.st.Prefs(ctx, acc.ID)
	teilen := prefs["shareRatings"] == "1"
	for _, z := range zeilen {
		if ctx.Err() != nil {
			return erg, ctx.Err()
		}
		var sichtbar []store.TitelKennung
		for _, t := range titel[z.kennung] {
			if _, err := s.sichtbarFuer(ctx, acc, t.ItemID); err == nil {
				sichtbar = append(sichtbar, t)
			}
		}
		if len(sichtbar) == 0 {
			erg.NichtDa++
			if wuensche && (z.art == "movie" || z.art == "series") && erg.AlsWunsch < imdbWuenscheHoechstens &&
				strings.TrimSpace(z.titel) != "" {
				d := store.WunschDaten{Titel: kuerzen(z.titel, 200), Jahr: z.jahr, Art: z.art, IMDbID: z.kennung}
				if d.Jahr < 1800 || d.Jahr > 3000 {
					d.Jahr = 0
				}
				if _, err := s.st.WunschAnlegen(ctx, acc.ID, d); err == nil {
					erg.AlsWunsch++
					_ = s.st.BewertungVormerken(ctx, acc.ID, z.kennung, z.wert, z.tag)
				}
			}
			continue
		}
		neu := false
		for _, t := range sichtbar {
			geaendert, err := s.st.BewertungUebernehmen(ctx, acc.ID, t.ItemID, z.wert, z.tag, teilen, ueberschreiben)
			if err != nil {
				return erg, err
			}
			if geaendert {
				neu = true
				s.bewertungGeaendert(ctx, acc.ID, t.ItemID, z.wert, "")
			}
		}
		if neu {
			erg.Uebernommen++
		} else {
			erg.SchonBewertet++
		}
	}
	return erg, nil
}

// vorgemerkteEinloesen: Titel aus einem IMDb-Export, die als Wunsch
// angelegt wurden und jetzt da sind, bekommen ihre Bewertung.
func (s *Server) vorgemerkteEinloesen(ctx context.Context) {
	if !s.st.VorgemerktDa(ctx) {
		return
	}
	neu, err := s.st.VorgemerkteEinloesen(ctx)
	if err != nil {
		s.log.Warn("vorgemerkte Bewertungen", "err", err)
	}
	for konto, ids := range neu {
		werte, err := s.st.RatingsFor(ctx, konto, ids)
		if err != nil {
			continue
		}
		for id, wert := range werte {
			s.bewertungGeaendert(ctx, konto, id, wert, "")
		}
	}
}
