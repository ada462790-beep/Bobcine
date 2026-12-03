// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Persönliche Empfehlungen auf der Startseite: „Für dich" und „Weil du …
// geschaut hast".
//
// Alles geschieht hier auf dem Server, für das eigene Profil und nur aus
// dem eigenen Verlauf (store.Verlauf): was es gesehen, angefangen,
// bewertet, mit einem Herz versehen oder gemerkt hat. Nichts geht nach
// aussen — kein TMDb „similar", kein Dienst —, nichts wird über Profile
// hinweg verglichen („Leute, die … schauten"), nichts landet im Protokoll,
// und die Verwaltung sieht davon nichts. Gemerkt wird das Ergebnis nur als
// Teil der Startseite dieses Profils (antwortspeicher.go).
//
// Verglichen wird über die Merkmale der Titel (store.Merkmale): Genres
// (seltene zählen mehr als „Drama"), Personen (Hauptrollen und Regie mehr
// als Nebenrollen), Filmreihe, Jahrzehnt und Art. Wie stark ein Titel aus
// dem Verlauf zählt, hängt davon ab, was das Profil mit ihm tat — gesehen,
// angefangen, 4 bis 5 Sterne (stark), 1 bis 2 Sterne (dagegen), Herz,
// Merkliste — und wie kürzlich (die laufende Nummer des Fortschritts, der
// Tag der Sterne; keine Uhrzeit).
//
// Empfohlen wird nur, was das Profil sehen darf (Freigaben, Altersgrenze,
// ungeprüfte Titel — dieselbe Bedingung wie überall) und noch nicht
// angefangen hat; keine einzelnen Folgen, und aus einer Filmreihe nur der
// nächste ungesehene Teil. Ohne Verlauf gibt es die Reihen nicht: Neues,
// Gut bewertetes und noch nicht Angefangenes zeigt die Startseite schon.

import (
	"context"
	"hash/fnv"
	"math"
	"net/http"
	"sort"
	"time"

	"bobcine/internal/store"
)

const (
	empfehlungLaenge = 20
	// empfehlungMindestens: mit weniger Titeln kommt die Reihe nicht.
	empfehlungMindestens = 4
	// angefangenAb: ab so viel eines Films zählt Angefangenes als Zuspruch.
	angefangenAb = 0.2
	// weilReihen: so viele „Weil du … geschaut hast".
	weilReihen = 2
)

// empfehlungsReihe: eine fertige Reihe — Schlüssel, bei „weil:" der
// Anlass, und die Titel in ihrer Reihenfolge.
type empfehlungsReihe struct {
	key    string
	anlass string
	ids    []string
}

// empfehlungsEingabe: alles, was die Rechnung braucht. Sie selbst liest
// nichts — so lässt sie sich prüfen (empfehlungen_test.go).
type empfehlungsEingabe struct {
	idx      *store.MerkmalIndex
	verlauf  map[string]*store.VerlaufTitel
	sichtbar map[string]bool
	konto    string
	tag      string // Datum (JJJJ-MM-TT): die Anlässe wechseln täglich, nicht bei jedem Laden
	jetzt    time.Time
}

// empfehlungen: die Reihen für die Startseite dieses Profils.
func (s *Server) empfehlungen(r *http.Request, q store.Query) []empfehlungsReihe {
	ctx := r.Context()
	acc := accountOf(r)
	verlauf, err := s.st.Verlauf(ctx, acc.ID)
	if err != nil || len(verlauf) == 0 {
		return nil
	}
	idx, err := s.st.Merkmale(ctx)
	if err != nil || len(idx.Titel) == 0 {
		return nil
	}
	sichtbar, err := s.st.SichtbareTitel(ctx, q)
	if err != nil || len(sichtbar) == 0 {
		return nil
	}
	jetzt := time.Now()
	return empfehlungenRechnen(empfehlungsEingabe{idx: idx, verlauf: verlauf, sichtbar: sichtbar,
		konto: acc.ID, tag: jetzt.Format("2006-01-02"), jetzt: jetzt})
}

// ---------------------------------------------------------------- Rechnung

// profil: was das Profil mag (positiv) und nicht mag (negativ), je Merkmal.
type profil struct {
	genre     []float64
	person    map[int32]float64
	reihe     map[int32]float64
	jahrzehnt map[int]float64
	art       [2]float64 // Film, Serie
	zuspruch  float64    // Summe der positiven Gewichte
}

// gesehen: ein Titel, mit dem das Profil schon etwas zu tun hatte (Stand,
// Sterne, Herz). Die Merkliste allein heisst nicht gesehen.
func gesehen(v *store.VerlaufTitel) bool {
	return v != nil && (v.Angefangen || v.Sterne > 0 || v.Favorit)
}

// signalGewicht: wie viel ein Titel aus dem Verlauf über den Geschmack
// sagt — negativ bei schlechter Note. rang: Platz nach der letzten
// Aktivität (0 = zuletzt), -1 ohne Stand.
func signalGewicht(v *store.VerlaufTitel, serie bool, rang int, jetzt time.Time) float64 {
	w := 0.0
	switch {
	case serie && v.Folgen > 0:
		w = math.Min(1.2, 0.3+0.15*float64(v.Folgen))
	case serie && v.Angefangen:
		w = 0.3
	case v.Fertig:
		w = 1
	case v.Anteil >= angefangenAb:
		w = 0.6
	case v.Angefangen && v.Anteil >= 0.02 && rang >= 5:
		// Nach ein paar Minuten liegen gelassen (und nicht eben erst):
		// ein leises Nein.
		w = -0.2
	}
	switch v.Sterne {
	case 5:
		w = math.Max(w, 0) + 1.5
	case 4:
		w = math.Max(w, 0) + 0.8
	case 3:
		w = math.Max(w, 0.3) * 0.6
	case 2:
		w = -1
	case 1:
		w = -1.6
	}
	if v.Favorit && (v.Sterne == 0 || v.Sterne >= 3) {
		w += 1.2
	}
	if v.Merkliste && !v.Angefangen {
		w += 0.35
	}
	// Jüngeres zählt mehr; Älteres verschwindet nie ganz.
	m := 0.0
	if rang >= 0 {
		m = 0.4 + 0.6*math.Exp(-float64(rang)/25)
	}
	if v.Tag > 0 {
		tage := jetzt.Sub(time.Unix(v.Tag, 0)).Hours() / 24
		m = math.Max(m, 0.4+0.6*math.Exp(-math.Max(tage, 0)/120))
	}
	if m == 0 {
		m = 0.7 // nur gemerkt
	}
	return w * m
}

// raenge: Platz jedes Titels nach der letzten Aktivität (0 = zuletzt).
func raenge(verlauf map[string]*store.VerlaufTitel) map[string]int {
	var mit []*store.VerlaufTitel
	for _, v := range verlauf {
		if v.Reihe > 0 {
			mit = append(mit, v)
		}
	}
	sort.Slice(mit, func(i, j int) bool {
		if mit[i].Reihe != mit[j].Reihe {
			return mit[i].Reihe > mit[j].Reihe
		}
		return mit[i].ID < mit[j].ID
	})
	out := make(map[string]int, len(mit))
	for i, v := range mit {
		out[v.ID] = i
	}
	return out
}

func profilBilden(e empfehlungsEingabe, rang map[string]int) *profil {
	p := &profil{genre: make([]float64, len(e.idx.Genres)), person: map[int32]float64{},
		reihe: map[int32]float64{}, jahrzehnt: map[int]float64{}}
	for id, v := range e.verlauf {
		i, ok := e.idx.Je[id]
		if !ok {
			continue
		}
		t := &e.idx.Titel[i]
		rg, mitStand := rang[id]
		if !mitStand {
			rg = -1
		}
		w := signalGewicht(v, t.Serie, rg, e.jetzt)
		if w == 0 {
			continue
		}
		if w > 0 {
			p.zuspruch += w
		}
		if n := len(t.Genres); n > 0 {
			gw := w / math.Sqrt(float64(n))
			for _, g := range t.Genres {
				p.genre[g] += gw
			}
		}
		for _, pe := range t.Personen {
			p.person[pe.Person] += w * float64(pe.Gewicht)
		}
		for _, k := range t.Reihen {
			p.reihe[k] += w
		}
		if t.Jahr > 0 {
			p.jahrzehnt[t.Jahr/10] += w
		}
		p.art[b2i(t.Serie)] += w
	}
	return p
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// kandidaten: was empfohlen werden darf — sichtbar, nicht gesehen, nicht
// auf der Merkliste (die hat ihre eigene Reihe), und aus jeder Filmreihe
// nur der nächste ungesehene Teil, den das Profil sehen darf.
func kandidaten(e empfehlungsEingabe) []int32 {
	gesperrt := map[int32]bool{}
	for _, glieder := range e.idx.ReiheTitel {
		naechster := int32(-1)
		for _, i := range glieder {
			id := e.idx.Titel[i].ID
			if naechster < 0 && e.sichtbar[id] && !gesehen(e.verlauf[id]) {
				naechster = i
				continue
			}
			gesperrt[i] = true
		}
	}
	var out []int32
	for i := range e.idx.Titel {
		t := &e.idx.Titel[i]
		if !e.sichtbar[t.ID] || gesperrt[int32(i)] {
			continue
		}
		if v := e.verlauf[t.ID]; v != nil {
			continue
		}
		out = append(out, int32(i))
	}
	return out
}

// wertungsTeil: ein wenig Gewicht für gut Bewertetes (IMDb, NFO).
func wertungsTeil(w float64) float64 {
	if w <= 0 {
		return 0
	}
	return math.Max(-0.4, math.Min(0.4, (w-6.5)/3))
}

type treffer struct {
	i      int32
	punkte float64
	grund  int32 // das Genre, das am meisten beitrug (-1 = keins)
}

func empfehlungenRechnen(e empfehlungsEingabe) []empfehlungsReihe {
	if e.idx == nil || len(e.verlauf) == 0 {
		return nil
	}
	rang := raenge(e.verlauf)
	p := profilBilden(e, rang)
	if p.zuspruch <= 0 {
		return nil // kein Verlauf, der etwas sagt: keine Reihe statt einer leeren
	}
	kand := kandidaten(e)
	if len(kand) == 0 {
		return nil
	}

	// Je Kandidat die Teile, danach auf den grössten positiven Wert geteilt.
	type teile struct{ g, pe, d, a, r float64 }
	roh := make([]teile, len(kand))
	gruende := make([]int32, len(kand))
	var gMax, pMax, dMax, aMax float64
	for k, i := range kand {
		t := &e.idx.Titel[i]
		var x teile
		gruende[k] = -1
		if n := len(t.Genres); n > 0 {
			best := 0.0
			for _, g := range t.Genres {
				beitrag := p.genre[g] * float64(e.idx.GenreGewicht[g])
				x.g += beitrag
				if beitrag > best {
					best, gruende[k] = beitrag, g
				}
			}
			x.g /= math.Sqrt(float64(n))
		}
		for _, pe := range t.Personen {
			x.pe += p.person[pe.Person] * float64(pe.Gewicht)
		}
		for _, r := range t.Reihen {
			x.r += p.reihe[r]
		}
		if t.Jahr > 0 {
			x.d = p.jahrzehnt[t.Jahr/10]
		}
		x.a = p.art[b2i(t.Serie)]
		roh[k] = x
		gMax, pMax = math.Max(gMax, x.g), math.Max(pMax, x.pe)
		dMax, aMax = math.Max(dMax, x.d), math.Max(aMax, x.a)
	}
	teil := func(v, m float64) float64 {
		if m <= 0 {
			return math.Min(v, 0)
		}
		return math.Max(-1.5, math.Min(1, v/m))
	}
	neuGrenze := e.jetzt.Add(-60 * 24 * time.Hour).Unix()
	gesamt := make(map[int32]float64, len(kand))
	var liste []treffer
	for k, i := range kand {
		x := roh[k]
		t := &e.idx.Titel[i]
		pkt := 0.45*teil(x.g, gMax) + 0.35*teil(x.pe, pMax) + 0.10*teil(x.d, dMax) + 0.05*teil(x.a, aMax)
		// Der nächste Teil einer Reihe, deren frühere Teile gefielen.
		pkt += 0.5 * math.Max(-1, math.Min(1, x.r))
		pkt += 0.12 * wertungsTeil(t.Wertung)
		if t.Neu >= neuGrenze {
			pkt += 0.05
		}
		gesamt[i] = pkt
		if (x.g > 0 || x.pe > 0 || x.r > 0) && pkt > 0.15 {
			liste = append(liste, treffer{i: i, punkte: pkt, grund: gruende[k]})
		}
	}
	var out []empfehlungsReihe
	fuer := auswaehlen(e.idx, liste, empfehlungLaenge)
	if len(fuer) >= empfehlungMindestens {
		out = append(out, empfehlungsReihe{key: "fuerdich", ids: ids(e.idx, fuer)})
	}

	// „Weil du … geschaut hast": möglichst nicht wiederholen, was oben
	// schon steht (die ersten zehn von „Für dich" sieht man ohne
	// Blättern) — solche Titel rücken nach hinten. Ganz weglassen hiesse
	// bei einer kleinen Mediathek: gar keine Reihe.
	schon := map[int32]bool{}
	for k, i := range fuer {
		if k < 10 {
			schon[i] = true
		}
	}
	weil := 0
	for _, a := range anlaesse(e, rang) {
		if weil >= weilReihen {
			break
		}
		ai := e.idx.Je[a]
		at := &e.idx.Titel[ai]
		var nah []treffer
		for _, i := range kand {
			if gesamt[i] < -0.2 {
				continue // was das Profil sonst ablehnt, auch hier nicht
			}
			if pkt, ok := aehnlichkeit(e.idx, at, &e.idx.Titel[i]); ok {
				if schon[i] {
					pkt *= 0.25
				}
				nah = append(nah, treffer{i: i, punkte: pkt, grund: -1})
			}
		}
		gewaehlt := auswaehlen(e.idx, nah, empfehlungLaenge)
		if len(gewaehlt) < empfehlungMindestens {
			continue
		}
		for _, i := range gewaehlt {
			schon[i] = true
		}
		out = append(out, empfehlungsReihe{key: "weil:" + a, anlass: a, ids: ids(e.idx, gewaehlt)})
		weil++
	}
	return out
}

func ids(idx *store.MerkmalIndex, is []int32) []string {
	out := make([]string, len(is))
	for k, i := range is {
		out[k] = idx.Titel[i].ID
	}
	return out
}

// aehnlichkeit: wie nah b an a liegt. Nur mit einem echten Bezug — einer
// geteilten Person, derselben Reihe oder mindestens zwei Genres.
func aehnlichkeit(idx *store.MerkmalIndex, a, b *store.MerkmalTitel) (float64, bool) {
	gemeinsam, g := 0, 0.0
	for _, x := range a.Genres {
		for _, y := range b.Genres {
			if x == y {
				gemeinsam++
				g += float64(idx.GenreGewicht[x])
			}
		}
	}
	if gemeinsam > 0 {
		g /= math.Sqrt(float64(len(a.Genres) * len(b.Genres)))
	}
	pe := 0.0
	for _, x := range a.Personen {
		for _, y := range b.Personen {
			if x.Person == y.Person {
				pe += float64(x.Gewicht * y.Gewicht)
			}
		}
	}
	r := 0.0
	for _, x := range a.Reihen {
		for _, y := range b.Reihen {
			if x == y {
				r = 2
			}
		}
	}
	if pe == 0 && r == 0 && gemeinsam < 2 {
		return 0, false
	}
	pkt := g + 1.2*pe + r + 0.1*wertungsTeil(b.Wertung)
	if a.Jahr > 0 && b.Jahr > 0 {
		switch d := a.Jahr/10 - b.Jahr/10; {
		case d == 0:
			pkt += 0.3
		case d == 1 || d == -1:
			pkt += 0.1
		}
	}
	if a.Serie == b.Serie {
		pkt += 0.2
	}
	return pkt, true
}

// auswaehlen nimmt die besten, aber nicht alle aus demselben Grund: Jeder
// weitere Titel mit demselben tragenden Genre oder derselben Hauptperson
// (Hauptrolle, Regie) wie schon gewählte zählt etwas weniger. Gleichstand
// entscheidet die Kennung — dieselbe Lage gibt dieselbe Reihe.
func auswaehlen(idx *store.MerkmalIndex, liste []treffer, n int) []int32 {
	sort.Slice(liste, func(i, j int) bool {
		if liste[i].punkte != liste[j].punkte {
			return liste[i].punkte > liste[j].punkte
		}
		return idx.Titel[liste[i].i].ID < idx.Titel[liste[j].i].ID
	})
	if len(liste) > 6*n {
		liste = liste[:6*n]
	}
	genreZahl := map[int32]int{}
	personZahl := map[int32]int{}
	genommen := make([]bool, len(liste))
	var out []int32
	for len(out) < n {
		best, bestPkt := -1, math.Inf(-1)
		for k, t := range liste {
			if genommen[k] {
				continue
			}
			pkt := t.punkte
			if t.grund >= 0 {
				pkt *= math.Pow(0.82, float64(genreZahl[t.grund]))
			}
			haupt := 0
			for _, pe := range idx.Titel[t.i].Personen {
				if pe.Gewicht >= 0.7 {
					haupt = max(haupt, personZahl[pe.Person])
				}
			}
			pkt *= math.Pow(0.7, float64(haupt))
			if pkt > bestPkt || (pkt == bestPkt && best >= 0 && idx.Titel[t.i].ID < idx.Titel[liste[best].i].ID) {
				best, bestPkt = k, pkt
			}
		}
		if best < 0 {
			break
		}
		genommen[best] = true
		t := liste[best]
		out = append(out, t.i)
		if t.grund >= 0 {
			genreZahl[t.grund]++
		}
		for _, pe := range idx.Titel[t.i].Personen {
			if pe.Gewicht >= 0.7 {
				personZahl[pe.Person]++
			}
		}
	}
	return out
}

// anlaesse: die Titel für „Weil du … geschaut hast" — kürzlich gesehene
// oder gut bewertete, die das Profil noch sehen darf. Aus den Kandidaten
// wählt der Tag (und das Profil) aus: Über den Tag bleibt es dieselbe
// Reihe, am nächsten Tag kommt eine andere dran.
func anlaesse(e empfehlungsEingabe, rang map[string]int) []string {
	type anlass struct {
		id   string
		rang int
		tag  int64
		gut  bool
	}
	var alle []anlass
	for id, v := range e.verlauf {
		i, ok := e.idx.Je[id]
		if !ok || !e.sichtbar[id] {
			continue
		}
		t := &e.idx.Titel[i]
		if v.Sterne == 1 || v.Sterne == 2 {
			continue
		}
		gut := v.Sterne >= 4 || v.Favorit
		if !(gut || (!t.Serie && v.Fertig) || (t.Serie && v.Folgen >= 2)) {
			continue
		}
		rg, mit := rang[id]
		if !mit {
			rg = 1 << 30
		}
		alle = append(alle, anlass{id: id, rang: rg, tag: v.Tag, gut: gut})
	}
	if len(alle) == 0 {
		return nil
	}
	// Die vier zuletzt gesehenen und die zwei zuletzt gut bewerteten.
	sort.Slice(alle, func(i, j int) bool {
		if alle[i].rang != alle[j].rang {
			return alle[i].rang < alle[j].rang
		}
		if alle[i].tag != alle[j].tag {
			return alle[i].tag > alle[j].tag
		}
		return alle[i].id < alle[j].id
	})
	var auswahl []string
	drin := map[string]bool{}
	for _, a := range alle {
		if len(auswahl) >= 4 {
			break
		}
		auswahl, drin[a.id] = append(auswahl, a.id), true
	}
	gute := 0
	sort.SliceStable(alle, func(i, j int) bool { return alle[i].tag > alle[j].tag })
	for _, a := range alle {
		if gute >= 2 {
			break
		}
		if a.gut && !drin[a.id] {
			auswahl, drin[a.id] = append(auswahl, a.id), true
			gute++
		}
	}
	// Ab hier entscheidet der Tag, mit welchem es losgeht; danach der
	// Reihe nach — zwei aus derselben Filmreihe gäben dieselbe Reihe.
	h := fnv.New64a()
	_, _ = h.Write([]byte(e.konto + "|" + e.tag))
	start := int(h.Sum64() % uint64(len(auswahl)))
	var out []string
	reihen := map[int32]bool{}
	for k := 0; k < len(auswahl); k++ {
		id := auswahl[(start+k)%len(auswahl)]
		t := &e.idx.Titel[e.idx.Je[id]]
		doppelt := false
		for _, r := range t.Reihen {
			doppelt = doppelt || reihen[r]
		}
		if doppelt {
			continue
		}
		for _, r := range t.Reihen {
			reihen[r] = true
		}
		out = append(out, id)
	}
	return out
}

// empfehlungsTitel holt die Titel der Reihen (und der Anlässe) in einer
// Abfrage — mit derselben Sicht wie alles andere — und gibt sie je Reihe
// in der gerechneten Reihenfolge zurück.
func (s *Server) empfehlungsTitel(ctx context.Context, q store.Query, reihen []empfehlungsReihe) (map[string]store.Item, error) {
	var alle []string
	schon := map[string]bool{}
	for _, r := range reihen {
		for _, id := range append(append([]string{}, r.ids...), r.anlass) {
			if id != "" && !schon[id] {
				schon[id] = true
				alle = append(alle, id)
			}
		}
	}
	if len(alle) == 0 {
		return nil, nil
	}
	rq := q
	rq.IDs, rq.Kinds, rq.Limit, rq.Sort = alle, []string{"movie", "series"}, len(alle), ""
	its, err := s.st.Query(ctx, rq)
	if err != nil {
		return nil, err
	}
	out := make(map[string]store.Item, len(its))
	for _, it := range its {
		out[it.ID] = it
	}
	return out, nil
}
