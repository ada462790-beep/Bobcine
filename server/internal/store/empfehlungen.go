// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Was die Empfehlungen der Startseite brauchen („Für dich", „Weil du …
// geschaut hast"; api/empfehlungen.go) — in zwei streng getrennten Teilen:
//
//   - Merkmale: Genres, Besetzung, Regie, Filmreihe, Jahr und Wertung aller
//     Filme und Serien. Das beschreibt die Mediathek, nicht wer was schaut,
//     und gilt für alle Profile gleich. Es liegt im Speicher, bis sich die
//     Mediathek ändert (StandMediathek) — einmal gelesen statt bei jeder
//     Startseite Tausende Zeilen aus genre und besetzung.
//   - Verlauf: der eigene Stand, die eigenen Sterne, Favoriten und die
//     Merkliste eines Profils. Jede Abfrage nennt das Konto (wie alles in
//     playback.go, privacy_test.go); nichts davon wird über Profile hinweg
//     zusammengelegt, gezählt oder aufbewahrt.

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// MerkmalPerson: eine Person in einem Titel und wie viel sie dort zählt
// (Hauptrolle mehr als Nebenrolle, Regie viel).
type MerkmalPerson struct {
	Person  int32
	Gewicht float32
}

// MerkmalTitel: ein Film oder eine Serie mit allem, was zum Vergleichen
// gebraucht wird.
type MerkmalTitel struct {
	ID       string
	Serie    bool
	Jahr     int
	Wertung  float64
	Neu      int64 // zuletzt_neu: der Titel oder bei Serien die neueste Folge
	Genres   []int32
	Personen []MerkmalPerson
	Reihen   []int32
}

// MerkmalIndex: die Merkmale aller Filme und Serien samt umgekehrter
// Verzeichnisse. Nicht verändern — er wird geteilt.
type MerkmalIndex struct {
	Stand  int64
	Titel  []MerkmalTitel
	Je     map[string]int32
	Genres []string
	// GenreGewicht: wie viel ein geteiltes Genre sagt — seltene mehr als
	// „Drama" (log(1 + Titel / Titel mit dem Genre)).
	GenreGewicht []float32
	// PersonTitel und ReiheTitel: welche Titel eine Person, eine Reihe
	// haben. Eine Reihe in ihrer Reihenfolge (Jahr, Titel).
	PersonTitel [][]int32
	ReiheTitel  [][]int32
	// regieAktuell: mit der Regie nach dem neuesten Stand der NFOs.
	regieAktuell bool
}

type merkmalSpeicher struct {
	mu sync.Mutex // auch während des Lesens: zwei Startseiten lesen nicht doppelt
	v  *MerkmalIndex
	// regie: die Regie je Titel aus den gemerkten NFOs. Sie steht mitten
	// im JSON der NFO (im Schnitt 2,5 KB je Titel); das zu lesen kostete
	// auf kalter Platte dreimal so viel wie der ganze Rest (50 von 70 ms
	// in der Messdatenbank). Darum gilt sie, bis eine NFO geschrieben oder
	// vergessen wird (regieStand), nicht nur bis zum nächsten
	// StandMediathek — und gelesen wird sie hinter der Bedienung
	// (regieNachladen), nicht in der Anfrage der Startseite. Bis sie da
	// ist, zählt die Besetzung allein (oder die vorige Regie).
	regie      map[string][]string
	regieStand int64
	regieDa    bool
	regieLaedt bool
}

// regieStand rückt weiter, wenn eine NFO gemerkt oder vergessen wird
// (lokal.go).
var regieStand atomic.Int64

// personGewicht: Hauptrollen zählen mehr; ab Platz zehn nichts mehr.
func personGewicht(ord int) float32 {
	if ord >= 10 {
		return 0
	}
	return 1 / (1 + 0.35*float32(ord))
}

// regieGewicht: Regie sagt über den Stil mehr als eine Nebenrolle.
const regieGewicht = 1.1

// Merkmale liefert den Merkmal-Index, aus dem Speicher oder einmal gelesen.
func (s *Store) Merkmale(ctx context.Context) (*MerkmalIndex, error) {
	sp := &s.merkmale
	sp.mu.Lock()
	defer sp.mu.Unlock()
	stand := StandMediathek()
	regieNeu := sp.regieDa && sp.regieStand == regieStand.Load()
	if sp.v != nil && sp.v.Stand == stand && (sp.v.regieAktuell || !regieNeu) {
		return sp.v, nil
	}
	v, err := s.merkmaleLesen(ctx, stand)
	if err != nil {
		return nil, err
	}
	if StandMediathek() == stand {
		sp.v = v
	}
	return v, nil
}

func (s *Store) merkmaleLesen(ctx context.Context, stand int64) (*MerkmalIndex, error) {
	x := &MerkmalIndex{Stand: stand, Je: map[string]int32{}}
	titel := []string{}
	// Nur aus den Sortier-Indizes (schmal.go), ohne die Zeilen selbst —
	// die tragen Inhaltsangaben und lägen auf einer NAS am Morgen nicht
	// mehr im Speicher.
	if err := s.zeilen(ctx,
		`SELECT id, kind, COALESCE(imdb_rating, 0), sort_title FROM item INDEXED BY item_ord_wertung
		  WHERE kind IN ('movie', 'series')`, func(r *sql.Rows) error {
			var t MerkmalTitel
			var art, st string
			if err := r.Scan(&t.ID, &art, &t.Wertung, &st); err != nil {
				return err
			}
			t.Serie = art == "series"
			x.Je[t.ID] = int32(len(x.Titel))
			x.Titel = append(x.Titel, t)
			titel = append(titel, st)
			return nil
		}); err != nil {
		return nil, err
	}
	if err := s.zeilen(ctx,
		`SELECT id, COALESCE(premiered, CAST(year AS TEXT)) FROM item INDEXED BY item_ord_erschienen
		  WHERE kind IN ('movie', 'series')`, func(r *sql.Rows) error {
			var id string
			var erschienen sql.NullString
			if err := r.Scan(&id, &erschienen); err != nil {
				return err
			}
			if i, ok := x.Je[id]; ok && len(erschienen.String) >= 4 {
				j, _ := strconv.Atoi(erschienen.String[:4])
				x.Titel[i].Jahr = j
			}
			return nil
		}); err != nil {
		return nil, err
	}
	if err := s.zeilen(ctx,
		`SELECT id, COALESCE(zuletzt_neu, 0) FROM item INDEXED BY item_ord_neu
		  WHERE kind IN ('movie', 'series')`, func(r *sql.Rows) error {
			var id string
			var neu int64
			if err := r.Scan(&id, &neu); err != nil {
				return err
			}
			if i, ok := x.Je[id]; ok {
				x.Titel[i].Neu = neu
			}
			return nil
		}); err != nil {
		return nil, err
	}

	// Genres.
	genreNr := map[string]int32{}
	var genreZahl []int
	if err := s.zeilen(ctx, `SELECT item_id, name FROM genre`, func(r *sql.Rows) error {
		var id, name string
		if err := r.Scan(&id, &name); err != nil {
			return err
		}
		i, ok := x.Je[id]
		if !ok {
			return nil
		}
		g, ok := genreNr[name]
		if !ok {
			g = int32(len(x.Genres))
			genreNr[name] = g
			x.Genres = append(x.Genres, name)
			genreZahl = append(genreZahl, 0)
		}
		x.Titel[i].Genres = append(x.Titel[i].Genres, g)
		genreZahl[g]++
		return nil
	}); err != nil {
		return nil, err
	}
	n := float64(max(len(x.Titel), 1))
	x.GenreGewicht = make([]float32, len(x.Genres))
	for g, z := range genreZahl {
		x.GenreGewicht[g] = float32(math.Log1p(n / float64(max(z, 1))))
	}

	// Besetzung (nach Platz) und Regie (aus der NFO, wo es eine gibt).
	personNr := map[string]int32{}
	person := func(i int32, name string, w float32) {
		name = strings.TrimSpace(name)
		if name == "" || w <= 0 {
			return
		}
		p, ok := personNr[name]
		if !ok {
			p = int32(len(x.PersonTitel))
			personNr[name] = p
			x.PersonTitel = append(x.PersonTitel, nil)
		}
		for k, schon := range x.Titel[i].Personen {
			if schon.Person == p { // spielt mit und führt Regie
				if w > schon.Gewicht {
					x.Titel[i].Personen[k].Gewicht = w
				}
				return
			}
		}
		x.Titel[i].Personen = append(x.Titel[i].Personen, MerkmalPerson{Person: p, Gewicht: w})
		x.PersonTitel[p] = append(x.PersonTitel[p], i)
	}
	if err := s.zeilen(ctx, `SELECT item_id, ord, name FROM besetzung WHERE ord < 10`, func(r *sql.Rows) error {
		var id, name string
		var ord int
		if err := r.Scan(&id, &ord, &name); err != nil {
			return err
		}
		if i, ok := x.Je[id]; ok {
			person(i, name, personGewicht(ord))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	regie, aktuell := s.regieFuer()
	x.regieAktuell = aktuell
	for id, namen := range regie {
		if i, ok := x.Je[id]; ok {
			for _, name := range namen {
				person(i, name, regieGewicht)
			}
		}
	}

	// Filmreihen (ohne die vom Besitzer aufgelösten), in ihrer Reihenfolge.
	reiheNr := map[string]int32{}
	type glied struct {
		i   int32
		ord int
	}
	var glieder [][]glied
	if err := s.zeilen(ctx,
		`SELECT ci.collection_id, ci.item_id, ci.ord FROM collection_item ci
		   JOIN collection c ON c.id = ci.collection_id WHERE c.hidden = 0`, func(r *sql.Rows) error {
			var c, id string
			var ord int
			if err := r.Scan(&c, &id, &ord); err != nil {
				return err
			}
			i, ok := x.Je[id]
			if !ok {
				return nil
			}
			k, ok := reiheNr[c]
			if !ok {
				k = int32(len(glieder))
				reiheNr[c] = k
				glieder = append(glieder, nil)
			}
			glieder[k] = append(glieder[k], glied{i, ord})
			return nil
		}); err != nil {
		return nil, err
	}
	x.ReiheTitel = make([][]int32, len(glieder))
	for k, gs := range glieder {
		if len(gs) < 2 {
			continue // eine Reihe mit einem Film sagt nichts
		}
		sort.Slice(gs, func(a, b int) bool {
			ga, gb := gs[a], gs[b]
			ja, jb := ga.ord, gb.ord
			if ja == 0 {
				ja = x.Titel[ga.i].Jahr
			}
			if jb == 0 {
				jb = x.Titel[gb.i].Jahr
			}
			if ja != jb {
				return ja < jb
			}
			return titel[ga.i] < titel[gb.i]
		})
		for _, g := range gs {
			x.ReiheTitel[k] = append(x.ReiheTitel[k], g.i)
			x.Titel[g.i].Reihen = append(x.Titel[g.i].Reihen, int32(k))
		}
	}
	return x, nil
}

// regieFuer: die gemerkte Regie und ob sie aktuell ist. Fehlt sie oder ist
// eine NFO dazugekommen, wird sie im Hintergrund (neu) gelesen. Ruft nur,
// wer s.merkmale.mu hält.
func (s *Store) regieFuer() (map[string][]string, bool) {
	sp := &s.merkmale
	if sp.regieDa && sp.regieStand == regieStand.Load() {
		return sp.regie, true
	}
	if !sp.regieLaedt {
		sp.regieLaedt = true
		go s.regieNachladen(Hintergrund(context.Background()))
	}
	return sp.regie, false
}

// regieNachladen liest die Regie, sobald gerade niemand eine Seite lädt.
func (s *Store) regieNachladen(ctx context.Context) {
	HintergrundWarten(ctx)
	stand := regieStand.Load()
	m, err := s.regieLesen(ctx)
	sp := &s.merkmale
	sp.mu.Lock()
	defer sp.mu.Unlock()
	sp.regieLaedt = false
	if err == nil {
		sp.regie, sp.regieStand, sp.regieDa = m, stand, true
	}
}

// regieLesen: die Regie aus den gemerkten NFOs der Filme und Serien — nur
// das Feld, nicht die ganze NFO (SQLite zieht es heraus).
func (s *Store) regieLesen(ctx context.Context) (map[string][]string, error) {
	out := map[string][]string{}
	err := s.zeilen(ctx,
		`SELECT n.item_id, json_extract(n.daten, '$.regie')
		   FROM item i INDEXED BY item_ord_titel CROSS JOIN lokal_nfo n ON n.item_id = i.id
		  WHERE i.kind IN ('movie', 'series') AND json_valid(n.daten)
		    AND json_type(n.daten, '$.regie') = 'array'`, func(r *sql.Rows) error {
			var id string
			var roh sql.NullString
			if err := r.Scan(&id, &roh); err != nil {
				return err
			}
			var namen []string
			if roh.Valid && json.Unmarshal([]byte(roh.String), &namen) == nil && len(namen) > 0 {
				out[id] = namen
			}
			return nil
		})
	return out, err
}

func (s *Store) zeilen(ctx context.Context, q string, je func(*sql.Rows) error) error {
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := je(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// SichtbareTitel: die Filme und Serien, die ein Profil mit dieser Abfrage
// sehen darf (Freigaben, Altersgrenze, ungeprüfte Titel, fehlende Dateien —
// dieselbe Bedingung wie das Raster), nur über den Sortier-Index ohne eine
// Zeile (wie Aehnliche).
func (s *Store) SichtbareTitel(ctx context.Context, q Query) (map[string]bool, error) {
	q.Kinds = []string{"movie", "series"}
	q.IDs, q.NotIDs, q.Genre, q.Text, q.Person, q.Buchstabe = nil, nil, "", "", "", ""
	q.NeuSeit, q.JahrVon, q.JahrBis = 0, 0, 0
	where, args, ok := bedingung(q)
	out := map[string]bool{}
	if !ok {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id FROM item i INDEXED BY item_ord_wertung WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- Verlauf

// VerlaufTitel: was ein Profil mit einem Film oder einer Serie zu tun
// hatte. Folgen zählen bei ihrer Serie.
type VerlaufTitel struct {
	ID string
	// Angefangen: es gibt irgendeinen Stand (auch Sekunden) — solche
	// Titel empfiehlt Bobcine nicht mehr.
	Angefangen bool
	Fertig     bool    // Film zu Ende gesehen
	Anteil     float64 // wie weit, 0…1 (bei Filmen)
	Folgen     int     // gesehene Folgen einer Serie
	// Reihe: die laufende Nummer des eigenen Fortschritts (grösser =
	// später; keine Uhrzeit, playback.go). 0 = kein Stand.
	Reihe     int64
	Sterne    int // 1–5 aus der Bewertung 1–10 (SterneAus), 0 = keine
	Favorit   bool
	Merkliste bool
	Tag       int64 // Tag der Sterne oder des Herzens (Unix, Mitternacht), 0 = keiner
}

// Verlauf: alles, was dieses eine Profil gesehen, angefangen, bewertet,
// mit einem Herz versehen oder gemerkt hat — je Film oder Serie. Gelesen
// wird nur das eigene Konto; es wird nichts zusammengezählt.
func (s *Store) Verlauf(ctx context.Context, accountID string) (map[string]*VerlaufTitel, error) {
	a, b, err := s.abbildMitBaum(ctx, accountID)
	if err != nil {
		return nil, err
	}
	out := map[string]*VerlaufTitel{}
	eintrag := func(id string) *VerlaufTitel {
		v := out[id]
		if v == nil {
			v = &VerlaufTitel{ID: id}
			out[id] = v
		}
		return v
	}
	for _, z := range a.zeilen {
		e := b[z.id]
		if !e.da {
			continue
		}
		id := z.id
		switch e.kind {
		case "episode", "season":
			if e.serie == "" {
				continue
			}
			id = e.serie
		case "movie", "series":
		default:
			continue
		}
		v := eintrag(id)
		v.Angefangen = true
		if z.reihe > v.Reihe {
			v.Reihe = z.reihe
		}
		switch e.kind {
		case "episode":
			if z.fertig {
				v.Folgen++
			}
		case "movie":
			v.Fertig = v.Fertig || z.fertig
			if z.dauer > 0 {
				v.Anteil = max(v.Anteil, float64(z.pos)/float64(z.dauer))
			}
			if z.fertig {
				v.Anteil = 1
			}
		}
	}

	// Sterne, Herzen, Merkliste: kleine Tabellen, nur das eigene Konto.
	type zusatz struct {
		id     string
		sterne int
		tag    int64
		art    byte // s(terne) f(avorit) m(erkliste)
	}
	var alle []zusatz
	lesen := func(q string, art byte) error {
		rows, err := s.db.QueryContext(ctx, q, accountID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			z := zusatz{art: art}
			if err := rows.Scan(&z.id, &z.sterne, &z.tag); err != nil {
				return err
			}
			alle = append(alle, z)
		}
		return rows.Err()
	}
	// Die Bewertung 1–10 zählt hier als Sterne 1–5 (halbiert, x,5 nach
	// oben): Die Gewichte der Empfehlungen sind auf fünf Stufen gerechnet.
	if err := lesen(`SELECT item_id, (rating + 1) / 2, updated_at FROM rating WHERE account_id = ?`, 's'); err != nil {
		return nil, err
	}
	if err := lesen(`SELECT item_id, 0, added_at FROM favorit WHERE account_id = ?`, 'f'); err != nil {
		return nil, err
	}
	if err := lesen(`SELECT item_id, 0, added_at FROM watchlist WHERE account_id = ?`, 'm'); err != nil {
		return nil, err
	}
	if len(alle) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(alle))
	for _, z := range alle {
		ids = append(ids, z.id)
	}
	wo, err := s.baum(ctx, ids)
	if err != nil {
		return nil, err
	}
	// Erst die Sterne an Serie und Film selbst, dann die an Folgen — die
	// eigene Note einer Serie geht der einer einzelnen Folge vor.
	sort.SliceStable(alle, func(i, j int) bool {
		return wo[alle[i].id].kind != "episode" && wo[alle[j].id].kind == "episode"
	})
	for _, z := range alle {
		e := wo[z.id]
		if !e.da {
			continue
		}
		id := z.id
		folge := false
		switch e.kind {
		case "episode", "season":
			if e.serie == "" {
				continue
			}
			id, folge = e.serie, true
		case "movie", "series":
		default:
			continue
		}
		v := eintrag(id)
		switch z.art {
		case 's':
			if !folge || v.Sterne == 0 {
				v.Sterne = z.sterne
			}
		case 'f':
			v.Favorit = true
		case 'm':
			v.Merkliste = true
		}
		if z.art != 'm' && z.tag > v.Tag {
			v.Tag = z.tag
		}
	}
	return out, nil
}
