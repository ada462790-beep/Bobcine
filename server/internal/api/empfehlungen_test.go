// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"bobcine/internal/sprache"
	"bobcine/internal/store"
)

// ---------------------------------------------------------------- die Rechnung allein

type testTitel struct {
	id       string
	serie    bool
	jahr     int
	genres   []string
	personen []string // in der Reihenfolge der Besetzung
	reihe    string   // Filmreihe; Teile in der Reihenfolge der Liste
	wertung  float64
}

func testIndex(ts []testTitel) *store.MerkmalIndex {
	x := &store.MerkmalIndex{Je: map[string]int32{}}
	genre, person, reihe := map[string]int32{}, map[string]int32{}, map[string]int32{}
	var zahl []int
	for i, t := range ts {
		m := store.MerkmalTitel{ID: t.id, Serie: t.serie, Jahr: t.jahr, Wertung: t.wertung}
		for _, g := range t.genres {
			k, ok := genre[g]
			if !ok {
				k = int32(len(x.Genres))
				genre[g] = k
				x.Genres = append(x.Genres, g)
				zahl = append(zahl, 0)
			}
			zahl[k]++
			m.Genres = append(m.Genres, k)
		}
		for ord, p := range t.personen {
			k, ok := person[p]
			if !ok {
				k = int32(len(x.PersonTitel))
				person[p] = k
				x.PersonTitel = append(x.PersonTitel, nil)
			}
			x.PersonTitel[k] = append(x.PersonTitel[k], int32(i))
			m.Personen = append(m.Personen, store.MerkmalPerson{Person: k, Gewicht: 1 / (1 + 0.35*float32(ord))})
		}
		if t.reihe != "" {
			k, ok := reihe[t.reihe]
			if !ok {
				k = int32(len(x.ReiheTitel))
				reihe[t.reihe] = k
				x.ReiheTitel = append(x.ReiheTitel, nil)
			}
			x.ReiheTitel[k] = append(x.ReiheTitel[k], int32(i))
			m.Reihen = []int32{k}
		}
		x.Je[t.id] = int32(i)
		x.Titel = append(x.Titel, m)
	}
	for _, z := range zahl {
		x.GenreGewicht = append(x.GenreGewicht, float32(math.Log1p(float64(len(ts))/float64(z))))
	}
	return x
}

func alleSichtbar(ts []testTitel) map[string]bool {
	m := map[string]bool{}
	for _, t := range ts {
		m[t.id] = true
	}
	return m
}

func eingabe(ts []testTitel, verlauf map[string]*store.VerlaufTitel) empfehlungsEingabe {
	return empfehlungsEingabe{idx: testIndex(ts), verlauf: verlauf, sichtbar: alleSichtbar(ts),
		konto: "acc_test", tag: "2026-12-03", jetzt: time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)}
}

func reiheMit(rs []empfehlungsReihe, key string) []string {
	for _, r := range rs {
		if r.key == key {
			return r.ids
		}
	}
	return nil
}

// Eine kleine Mediathek: Krimis mit „Kommissarin", Komödien mit „Clown",
// dazu Füllstoff.
func kleineMediathek() []testTitel {
	var ts []testTitel
	for i := range 8 {
		ts = append(ts, testTitel{id: fmt.Sprintf("krimi%d", i), jahr: 2010 + i, genres: []string{"Krimi", "Thriller"},
			personen: []string{"Kommissarin", fmt.Sprintf("Neben%d", i)}, wertung: 7})
		ts = append(ts, testTitel{id: fmt.Sprintf("komoedie%d", i), jahr: 1990 + i, genres: []string{"Komödie"},
			personen: []string{"Clown", fmt.Sprintf("Spass%d", i)}, wertung: 7})
	}
	for i := range 20 {
		ts = append(ts, testTitel{id: fmt.Sprintf("doku%d", i), jahr: 1970, genres: []string{"Dokumentarfilm"},
			personen: []string{fmt.Sprintf("Sprecher%d", i)}, wertung: 6})
	}
	return ts
}

func TestEmpfehlungOhneVerlaufKeineReihe(t *testing.T) {
	ts := kleineMediathek()
	if r := empfehlungenRechnen(eingabe(ts, nil)); r != nil {
		t.Fatalf("ohne Verlauf kam %v", r)
	}
	// Nur Schlechtes: auch dann keine Reihe statt einer beliebigen.
	v := map[string]*store.VerlaufTitel{"krimi0": {ID: "krimi0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 1, Sterne: 1}}
	if r := empfehlungenRechnen(eingabe(ts, v)); r != nil {
		t.Fatalf("nur mit einem Verriss kam %v", r)
	}
}

func TestEmpfehlungGesehenesAusgeschlossenUndPassend(t *testing.T) {
	ts := kleineMediathek()
	v := map[string]*store.VerlaufTitel{
		"krimi0": {ID: "krimi0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 3},
		"krimi1": {ID: "krimi1", Angefangen: true, Anteil: 0.5, Reihe: 2},
		"krimi2": {ID: "krimi2", Angefangen: true, Anteil: 0.01, Reihe: 1}, // nur kurz hineingeschaut
		"krimi3": {ID: "krimi3", Merkliste: true},
	}
	ids := reiheMit(empfehlungenRechnen(eingabe(ts, v)), "fuerdich")
	if len(ids) < empfehlungMindestens {
		t.Fatalf("zu wenig: %v", ids)
	}
	for _, id := range []string{"krimi0", "krimi1", "krimi2", "krimi3"} {
		if slices.Contains(ids, id) {
			t.Errorf("%s ist gesehen, angefangen oder gemerkt und steht trotzdem in „Für dich“: %v", id, ids)
		}
	}
	if !strings.HasPrefix(ids[0], "krimi") {
		t.Errorf("nach Krimis sollte ein Krimi vorn stehen: %v", ids)
	}
	for _, id := range ids {
		if strings.HasPrefix(id, "doku") {
			t.Errorf("ohne jeden Bezug empfohlen: %s", id)
		}
	}
}

func TestEmpfehlungSchlechteNoteSenkt(t *testing.T) {
	ts := kleineMediathek()
	gut := map[string]*store.VerlaufTitel{
		"krimi0":    {ID: "krimi0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 2},
		"komoedie0": {ID: "komoedie0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 1},
	}
	vorher := reiheMit(empfehlungenRechnen(eingabe(ts, gut)), "fuerdich")
	platz := func(ids []string, praefix string) int {
		for i, id := range ids {
			if strings.HasPrefix(id, praefix) {
				return i
			}
		}
		return len(ids) + 100
	}
	if platz(vorher, "komoedie") > 3 {
		t.Fatalf("Komödien sollten vorn mitspielen: %v", vorher)
	}
	schlecht := map[string]*store.VerlaufTitel{
		"krimi0":    {ID: "krimi0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 2},
		"komoedie0": {ID: "komoedie0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 1, Sterne: 1},
	}
	nachher := reiheMit(empfehlungenRechnen(eingabe(ts, schlecht)), "fuerdich")
	for _, id := range nachher {
		if strings.HasPrefix(id, "komoedie") {
			t.Fatalf("nach einem Stern für eine Komödie noch Komödien empfohlen: %v", nachher)
		}
	}
	// Fünf Sterne heben dagegen.
	stark := map[string]*store.VerlaufTitel{
		"krimi0":    {ID: "krimi0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 2},
		"komoedie0": {ID: "komoedie0", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 1, Sterne: 5},
	}
	if ids := reiheMit(empfehlungenRechnen(eingabe(ts, stark)), "fuerdich"); !strings.HasPrefix(ids[0], "komoedie") {
		t.Errorf("fünf Sterne für eine Komödie: Komödie sollte vorn stehen: %v", ids)
	}
}

func TestEmpfehlungVielfalt(t *testing.T) {
	// 30 fast gleiche Actionfilme mit demselben Star, daneben ein paar
	// Abenteuerfilme mit einem anderen — beides wurde gesehen.
	var ts []testTitel
	for i := range 30 {
		ts = append(ts, testTitel{id: fmt.Sprintf("action%02d", i), jahr: 2015, genres: []string{"Action"},
			personen: []string{"Star", fmt.Sprintf("A%d", i)}, wertung: 7.5})
	}
	for i := range 8 {
		ts = append(ts, testTitel{id: fmt.Sprintf("abenteuer%d", i), jahr: 2015, genres: []string{"Abenteuer"},
			personen: []string{"Heldin", fmt.Sprintf("B%d", i)}, wertung: 6.5})
	}
	v := map[string]*store.VerlaufTitel{}
	for _, id := range []string{"action00", "action01", "action02", "abenteuer0"} {
		v[id] = &store.VerlaufTitel{ID: id, Angefangen: true, Fertig: true, Anteil: 1, Reihe: int64(len(v) + 1)}
	}
	ids := reiheMit(empfehlungenRechnen(eingabe(ts, v)), "fuerdich")
	abenteuer := 0
	for _, id := range ids[:10] {
		if strings.HasPrefix(id, "abenteuer") {
			abenteuer++
		}
	}
	if abenteuer < 2 {
		t.Errorf("die ersten zehn bestehen fast nur aus einer Sorte: %v", ids[:10])
	}
}

func TestEmpfehlungFilmreiheNurNaechsterTeil(t *testing.T) {
	ts := []testTitel{
		{id: "ring1", jahr: 2001, genres: []string{"Fantasy"}, personen: []string{"Zauberer"}, reihe: "ringe"},
		{id: "ring2", jahr: 2002, genres: []string{"Fantasy"}, personen: []string{"Zauberer"}, reihe: "ringe"},
		{id: "ring3", jahr: 2003, genres: []string{"Fantasy"}, personen: []string{"Zauberer"}, reihe: "ringe"},
		{id: "drache1", jahr: 2010, genres: []string{"Fantasy"}, personen: []string{"Ritter"}, reihe: "drachen"},
		{id: "drache2", jahr: 2012, genres: []string{"Fantasy"}, personen: []string{"Ritter"}, reihe: "drachen"},
		{id: "drache3", jahr: 2014, genres: []string{"Fantasy"}, personen: []string{"Ritter"}, reihe: "drachen"},
	}
	for i := range 6 {
		ts = append(ts, testTitel{id: fmt.Sprintf("fantasy%d", i), jahr: 2005, genres: []string{"Fantasy"},
			personen: []string{fmt.Sprintf("F%d", i)}})
	}
	v := map[string]*store.VerlaufTitel{
		"ring1": {ID: "ring1", Angefangen: true, Fertig: true, Anteil: 1, Reihe: 1, Sterne: 5},
	}
	ids := reiheMit(empfehlungenRechnen(eingabe(ts, v)), "fuerdich")
	if !slices.Contains(ids, "ring2") || slices.Contains(ids, "ring3") {
		t.Errorf("aus der gesehenen Reihe gehört genau der nächste Teil dazu: %v", ids)
	}
	if ids[0] != "ring2" {
		t.Errorf("der nächste Teil nach fünf Sternen gehört nach vorn: %v", ids)
	}
	if slices.Contains(ids, "drache2") || slices.Contains(ids, "drache3") {
		t.Errorf("aus einer ungesehenen Reihe nur der erste Teil: %v", ids)
	}
	// Ist Teil 2 für das Profil nicht sichtbar, kommt Teil 3 nicht an
	// seiner Stelle — doch: der nächste, den es sehen darf.
	e := eingabe(ts, v)
	delete(e.sichtbar, "ring2")
	ids = reiheMit(empfehlungenRechnen(e), "fuerdich")
	if slices.Contains(ids, "ring2") || !slices.Contains(ids, "ring3") {
		t.Errorf("ohne Teil 2 ist Teil 3 der nächste sichtbare: %v", ids)
	}
}

func TestEmpfehlungStabilUndAnlassJeTag(t *testing.T) {
	ts := kleineMediathek()
	v := map[string]*store.VerlaufTitel{}
	for i := range 4 {
		id := fmt.Sprintf("krimi%d", i)
		v[id] = &store.VerlaufTitel{ID: id, Angefangen: true, Fertig: true, Anteil: 1, Reihe: int64(10 + i)}
	}
	for i := range 3 {
		id := fmt.Sprintf("komoedie%d", i)
		v[id] = &store.VerlaufTitel{ID: id, Angefangen: true, Fertig: true, Anteil: 1, Reihe: int64(1 + i)}
	}
	e := eingabe(ts, v)
	erst := empfehlungenRechnen(e)
	for range 5 {
		if nochmal := empfehlungenRechnen(e); fmt.Sprint(nochmal) != fmt.Sprint(erst) {
			t.Fatalf("Neuladen ändert die Reihen:\n%v\n%v", erst, nochmal)
		}
	}
	weil := 0
	for _, r := range erst {
		if strings.HasPrefix(r.key, "weil:") {
			weil++
			if v[r.anlass] == nil || r.key != "weil:"+r.anlass {
				t.Errorf("Anlass %q nicht aus dem eigenen Verlauf", r.anlass)
			}
			for _, id := range r.ids {
				if v[id] != nil {
					t.Errorf("„Weil du …“ empfiehlt Gesehenes: %s", id)
				}
			}
		}
	}
	if weil == 0 || weil > weilReihen {
		t.Fatalf("%d Reihen „Weil du …“: %v", weil, erst)
	}
	// An anderen Tagen wechselt der Anlass (nicht an jedem, aber über
	// eine Woche sicher).
	anlaesse := map[string]bool{}
	for tag := 1; tag <= 7; tag++ {
		e.tag = fmt.Sprintf("2026-12-%02d", tag)
		for _, r := range empfehlungenRechnen(e) {
			if r.anlass != "" {
				anlaesse[r.anlass] = true
			}
		}
	}
	if len(anlaesse) < 3 {
		t.Errorf("über eine Woche nur diese Anlässe: %v", anlaesse)
	}
}

func TestEmpfehlungLeistung(t *testing.T) {
	// 20 000 Titel, 600 davon im Verlauf: Die Rechnung selbst (ohne
	// Datenbank) bleibt weit unter dem, was die Startseite sonst braucht.
	genres := []string{"Drama", "Komödie", "Action", "Thriller", "Krimi", "Abenteuer", "Animation",
		"Familie", "Science-Fiction", "Fantasy", "Dokumentarfilm", "Horror", "Romantik", "Mystery"}
	var ts []testTitel
	for i := range 20000 {
		t := testTitel{id: fmt.Sprintf("t%05d", i), serie: i%7 == 0, jahr: 1950 + i%75,
			genres: []string{genres[i%len(genres)], genres[(i/3)%len(genres)]}, wertung: float64(i%50) / 5}
		for k := range 10 {
			t.personen = append(t.personen, fmt.Sprintf("p%d", (i*7+k*131)%6000))
		}
		if i%40 < 3 {
			t.reihe = fmt.Sprintf("r%d", i/40)
		}
		ts = append(ts, t)
	}
	v := map[string]*store.VerlaufTitel{}
	for i := range 600 {
		id := fmt.Sprintf("t%05d", i*31)
		v[id] = &store.VerlaufTitel{ID: id, Angefangen: true, Fertig: i%3 != 0, Anteil: 0.6, Reihe: int64(i), Sterne: i % 6}
	}
	e := eingabe(ts, v)
	start := time.Now()
	r := empfehlungenRechnen(e)
	d := time.Since(start)
	t.Logf("20 000 Titel, 600 im Verlauf: %v, %d Reihen", d, len(r))
	if d > 250*time.Millisecond {
		t.Errorf("die Rechnung dauert %v", d)
	}
}

// ---------------------------------------------------------------- über die Schnittstelle

type startseite struct {
	Rows []struct {
		Key, Title string
		Items      []struct{ ID, Title string }
	}
}

func startseiteHolen(t *testing.T, h *harness, tok string) startseite {
	t.Helper()
	h.svr().antworten.leeren()
	resp, raw := h.do("GET", "/api/v1/home", "", tok)
	if resp.StatusCode != 200 {
		t.Fatalf("/home gab %d: %s", resp.StatusCode, raw)
	}
	var s startseite
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s startseite) reihe(key string) (string, []string) {
	for _, r := range s.Rows {
		if r.Key == key {
			var ids []string
			for _, it := range r.Items {
				ids = append(ids, it.ID)
			}
			return r.Title, ids
		}
	}
	return "", nil
}

// mediathek legt Krimis (ab 16) und Familienfilme (ab 6) an, dazu einen
// ungeprüften — alle mit derselben Hauptperson je Sorte.
func empfehlungsMediathek(t *testing.T, h *harness) (krimis, familie []string, ungeprueft string) {
	t.Helper()
	ctx := t.Context()
	lib, err := h.st.CreateLibrary(ctx, "Filme", "movie", h.root, "de")
	if err != nil {
		t.Fatal(err)
	}
	h.lib = lib
	neu := func(name string, alter *int, genres []string, star string) string {
		it := &store.Item{LibraryID: lib.ID, Kind: "movie", Title: name, Year: 2015, MatchState: "matched",
			RuntimeMS: 5_400_000, AgeYears: alter, Genres: genres}
		if err := h.st.UpsertItem(ctx, it); err != nil {
			t.Fatal(err)
		}
		if err := h.st.BesetzungSetzen(ctx, it.ID, []store.Person{{Name: star}, {Name: "Neben " + name}}); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	sechzehn, sechs := 16, 6
	for i := range 8 {
		krimis = append(krimis, neu(fmt.Sprintf("Krimi %d", i), &sechzehn, []string{"Krimi", "Thriller"}, "Kommissarin"))
		familie = append(familie, neu(fmt.Sprintf("Familie %d", i), &sechs, []string{"Familie", "Animation"}, "Zeichnerin"))
	}
	ungeprueft = neu("Ungeprüft", nil, []string{"Familie", "Animation"}, "Zeichnerin")
	return
}

func TestStartseiteFuerDich(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	krimis, familie, _ := empfehlungsMediathek(t, h)
	owner, _, err := h.st.LookupToken(ctx, h.tok)
	if err != nil {
		t.Fatal(err)
	}
	// Ohne Verlauf: keine Reihe (auch keine leere).
	s := startseiteHolen(t, h, h.tok)
	if titel, _ := s.reihe("fuerdich"); titel != "" {
		t.Fatalf("ohne Verlauf gibt es „Für dich“: %+v", s)
	}
	_ = h.st.SaveProgress(ctx, owner.ID, krimis[0], 5_400_000, 5_400_000) // fertig
	_ = h.st.SaveProgress(ctx, owner.ID, krimis[1], 1_800_000, 5_400_000) // angefangen
	_ = h.st.SetRating(ctx, owner.ID, familie[0], 1, false)

	s = startseiteHolen(t, h, h.tok)
	titel, ids := s.reihe("fuerdich")
	if titel != "Für dich" || len(ids) < empfehlungMindestens {
		t.Fatalf("„Für dich“ fehlt: %+v", s)
	}
	if s.Rows[0].Key != "resume" || s.Rows[1].Key != "fuerdich" {
		t.Errorf("„Für dich“ gehört direkt unter Weiterschauen: %v, %v", s.Rows[0].Key, s.Rows[1].Key)
	}
	for _, id := range ids {
		if id == krimis[0] || id == krimis[1] || id == familie[0] {
			t.Errorf("Gesehenes, Angefangenes oder Bewertetes empfohlen: %s", id)
		}
		if slices.Contains(familie, id) {
			t.Errorf("nach einem Stern für einen Familienfilm noch Familienfilme: %v", ids)
			break
		}
	}
	// „Weil du Krimi 0 geschaut hast"
	wt, wids := s.reihe("weil:" + krimis[0])
	if wt != "Weil du Krimi 0 geschaut hast" || len(wids) < empfehlungMindestens {
		t.Errorf("„Weil du Krimi 0 geschaut hast“ fehlt: %q %v", wt, wids)
	}

	// Ein Kind mit Grenze 12 und ohne Ungeprüftes sieht keinen Krimi und
	// nicht den ungeprüften Titel — auch nicht als Empfehlung.
	kind, _ := h.st.CreateAccount(ctx, store.NewAccount{Name: "Kind", IsKid: true, Avatar: "av-b"})
	_ = h.st.SetGrants(ctx, kind.ID, []string{h.lib.ID})
	_ = h.st.SetLimits(ctx, kind.ID, store.Limits{MaxAge: 12, MaxStreams: 1})
	ktok, _ := h.st.IssueToken(ctx, kind.ID, "Tablet", "tablet")
	_ = h.st.SaveProgress(ctx, kind.ID, familie[1], 5_400_000, 5_400_000)
	_ = h.st.SaveProgress(ctx, kind.ID, krimis[2], 5_400_000, 5_400_000) // von früher, jetzt gesperrt
	ks := startseiteHolen(t, h, ktok)
	_, kids := ks.reihe("fuerdich")
	if len(kids) < empfehlungMindestens {
		t.Fatalf("das Kind bekommt keine Empfehlungen: %+v", ks)
	}
	for _, id := range kids {
		if !slices.Contains(familie, id) {
			t.Errorf("Kind bekommt einen Titel über seiner Grenze oder ungeprüft: %s", id)
		}
	}
	for _, r := range ks.Rows {
		if r.Key == "weil:"+krimis[2] || strings.Contains(r.Title, "Krimi") {
			t.Errorf("gesperrter Titel als Anlass: %q", r.Title)
		}
	}
	// Ohne Freigabe der Bibliothek gar nichts.
	_ = h.st.SetGrants(ctx, kind.ID, nil)
	ks = startseiteHolen(t, h, ktok)
	if titel, _ := ks.reihe("fuerdich"); titel != "" {
		t.Errorf("ohne Freigabe trotzdem „Für dich“: %+v", ks)
	}
}

// Was ein anderes Profil schaut und bewertet, ändert an den eigenen
// Empfehlungen nichts — und die Verwaltung sieht sie nicht.
func TestEmpfehlungAnderesProfilOhneEinfluss(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	krimis, familie, _ := empfehlungsMediathek(t, h)
	owner, _, _ := h.st.LookupToken(ctx, h.tok)
	_ = h.st.SaveProgress(ctx, owner.ID, krimis[0], 5_400_000, 5_400_000)
	vorher := startseiteHolen(t, h, h.tok)

	gast, _ := h.st.CreateAccount(ctx, store.NewAccount{Name: "Gast", Avatar: "av-c"})
	_ = h.st.SetGrants(ctx, gast.ID, []string{h.lib.ID})
	gtok, _ := h.st.IssueToken(ctx, gast.ID, "Handy", "phone")
	for _, id := range append(krimis[1:5], familie[:4]...) {
		_ = h.st.SaveProgress(ctx, gast.ID, id, 5_400_000, 5_400_000)
	}
	_ = h.st.SetRating(ctx, gast.ID, krimis[5], 1, true)
	_ = h.st.AddFavorit(ctx, gast.ID, familie[5])

	nachher := startseiteHolen(t, h, h.tok)
	for _, key := range []string{"fuerdich", "weil:" + krimis[0]} {
		_, a := vorher.reihe(key)
		_, b := nachher.reihe(key)
		if !slices.Equal(a, b) {
			t.Errorf("%s ändert sich durch ein anderes Profil:\n%v\n%v", key, a, b)
		}
	}
	// Der Gast hat seine eigenen; der Besitzer sieht dessen Anlässe nicht.
	gs := startseiteHolen(t, h, gtok)
	if titel, _ := gs.reihe("fuerdich"); titel == "" {
		t.Errorf("der Gast bekommt keine eigenen Empfehlungen: %+v", gs)
	}
	for _, r := range nachher.Rows {
		if strings.HasPrefix(r.Key, "weil:") && r.Key != "weil:"+krimis[0] {
			t.Errorf("fremder Anlass auf der Startseite des Besitzers: %q", r.Title)
		}
	}
}

func TestEmpfehlungTexteUebersetzt(t *testing.T) {
	if got := sprache.T("en-US", "Weil du {titel} geschaut hast", "titel", "Heat"); got != "Because You Watched Heat" {
		t.Errorf("en-US: %q", got)
	}
	if got := sprache.T("en-GB", "Für dich", nil...); got != "For You" {
		t.Errorf("en-GB: %q", got)
	}
	if got := sprache.T("de-DE", "Weil du {titel} geschaut hast", "titel", "Heat"); got != "Weil du Heat geschaut hast" {
		t.Errorf("de-DE: %q", got)
	}
}
