// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package meta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"bobcine/internal/store"
)

const (
	textDE = "Die zehnjährige Chihiro gerät mit ihren Eltern in eine geheimnisvolle Welt, in der die Eltern in Schweine verwandelt werden. Sie muss nun für eine Hexe arbeiten, um sie zu retten."
	textEN = "A young girl, Chihiro, becomes trapped in a strange new world of spirits. When her parents undergo a mysterious transformation, she must call upon the courage she never knew she had."
	textFR = "Chihiro, une fillette de dix ans, est en route vers sa nouvelle demeure en compagnie de ses parents. Au cours du voyage, la famille fait une étrange découverte."
	// Englisch, wie es Emby mit englischer Metadaten-Sprache in die NFO schreibt.
	textNFOEN = "When a young girl and her parents take a wrong turn, they end up in a world of spirits and the girl has to work in a bathhouse to save them."
)

// sprachQuelle spielt TMDb mit Texten je Sprache: Für de-CH gibt es (wie
// meist) nichts Eigenes, für de-DE schon. gefragt zählt Pfad?language.
func sprachQuelle(t *testing.T) (*httptest.Server, func(string) int) {
	t.Helper()
	var mu sync.Mutex
	gefragt := map[string]int{}
	antworte := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	ue := func(sprache, land string, daten map[string]string) map[string]any {
		return map[string]any{"iso_639_1": sprache, "iso_3166_1": land, "data": daten}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, sprache := r.URL.Path, r.URL.Query().Get("language")
		mu.Lock()
		gefragt[p+"?"+sprache]++
		gefragt[p]++
		mu.Unlock()
		mitUe := strings.Contains(r.URL.Query().Get("append_to_response"), "translations")
		switch p {
		// Ein Film mit deutscher Fassung nur unter de-DE.
		case "/movie/100":
			d := map[string]any{"id": 100, "title": "Spirited Away", "original_title": "千と千尋の神隠し",
				"original_language": "ja", "overview": "", "release_date": "2001-07-20"}
			if sprache == "de-DE" {
				d["title"], d["overview"] = "Chihiros Reise ins Zauberland", textDE
			}
			if mitUe {
				d["translations"] = map[string]any{"translations": []any{
					ue("en", "US", map[string]string{"title": "Spirited Away", "overview": textEN}),
					ue("de", "DE", map[string]string{"title": "Chihiros Reise ins Zauberland", "overview": textDE}),
					ue("fr", "FR", map[string]string{"title": "Le Voyage de Chihiro", "overview": textFR}),
				}}
			}
			antworte(w, d)
		// Ein Film, den es nur englisch gibt.
		case "/movie/200":
			d := map[string]any{"id": 200, "title": "Lonely Film", "original_language": "en", "overview": ""}
			if sprache == "en-US" {
				d["overview"] = textEN
			}
			if mitUe {
				d["translations"] = map[string]any{"translations": []any{
					ue("en", "US", map[string]string{"title": "Lonely Film", "overview": textEN})}}
			}
			antworte(w, d)
		// Eine Serie; Staffel 1 hat für de-CH nur Platzhalter.
		case "/tv/300":
			d := map[string]any{"id": 300, "name": "Mystery Show", "original_language": "en", "overview": ""}
			if mitUe {
				d["translations"] = map[string]any{"translations": []any{
					ue("de", "AT", map[string]string{"name": "Rätselserie", "overview": "Eine Serie voller Rätsel, die man nicht so schnell vergisst."}),
					ue("en", "US", map[string]string{"name": "Mystery Show", "overview": textEN})}}
			}
			antworte(w, d)
		case "/tv/300/season/1":
			folgen := []map[string]any{
				{"episode_number": 1, "name": "Episode 1", "overview": "", "air_date": "2020-01-01"},
				{"episode_number": 2, "name": "Episode 2", "overview": "", "air_date": "2020-01-08"},
				// Noch nicht gesendet: fragt keine weitere Sprache ab.
				{"episode_number": 3, "name": "Episode 3", "overview": "", "air_date": "2999-01-01"},
			}
			switch sprache {
			case "de-DE":
				folgen[0]["name"], folgen[0]["overview"] = "Der Anfang", "Alles beginnt in einer kleinen Stadt."
			case "en-US":
				folgen[0]["name"], folgen[0]["overview"] = "The Beginning", "It all starts in a small town."
				folgen[1]["name"], folgen[1]["overview"] = "The Middle", "Nobody knows what happened to the boy."
			}
			antworte(w, map[string]any{"episodes": folgen})
		// Eine Serie, deren Staffel unter de-DE vollständig ist.
		case "/tv/301/season/1":
			folgen := []map[string]any{{"episode_number": 1, "name": "Episode 1", "overview": "", "air_date": "2020-01-01"}}
			if sprache == "de-DE" {
				folgen[0]["name"], folgen[0]["overview"] = "Erste Folge", "Hier geht es los."
			}
			antworte(w, map[string]any{"episodes": folgen})
		case "/tv/300/season/9/episode/1":
			d := map[string]any{"name": "Episode 1", "overview": "", "air_date": "2020-01-01"}
			if mitUe {
				d["translations"] = map[string]any{"translations": []any{
					ue("de", "DE", map[string]string{"name": "Einzeln", "overview": "Eine einzelne Folge."})}}
			}
			antworte(w, d)
		// Eine Person: Biografie nur unter de-DE.
		case "/search/person":
			antworte(w, map[string]any{"results": []map[string]any{{"id": 7, "name": "Hayao Miyazaki", "popularity": 9}}})
		case "/person/7":
			d := map[string]any{"biography": "", "birthday": "1941-01-05"}
			if mitUe {
				d["translations"] = map[string]any{"translations": []any{
					ue("en", "US", map[string]string{"biography": "Hayao Miyazaki is a Japanese animator."}),
					ue("de", "DE", map[string]string{"biography": "Hayao Miyazaki ist ein japanischer Trickfilmzeichner."})}}
			}
			antworte(w, d)
		// Eine Reihe: für de-CH ohne Beschreibung.
		case "/collection/400":
			antworte(w, map[string]any{"id": 400, "name": "Spirit Collection", "overview": "",
				"parts": []map[string]any{{"id": 100, "title": "Spirited Away", "release_date": "2001-07-20"}}})
		case "/collection/400/translations":
			antworte(w, map[string]any{"translations": []any{
				ue("de", "DE", map[string]string{"title": "Geister - Filmreihe", "overview": "Alle Filme mit Geistern."})}})
		default:
			w.WriteHeader(http.StatusNotFound)
			antworte(w, map[string]string{"status_message": "nix"})
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func(k string) int { mu.Lock(); defer mu.Unlock(); return gefragt[k] }
}

func sprachResolver(t *testing.T, st *store.Store, srv *httptest.Server, sprache string) *Resolver {
	t.Helper()
	r, err := NewResolver(st, t.TempDir(), Config{TMDbKey: "schluessel", Language: sprache, Region: "CH"})
	if err != nil {
		t.Fatal(err)
	}
	r.tmdb.BaseURL, r.tmdb.ImageURL = srv.URL, srv.URL+"/bild"
	return r
}

// de-CH leer, de-DE vorhanden → de-DE; ohne weitere Anfrage.
func TestSprachketteFilmDeutschAusDeutschland(t *testing.T) {
	srv, gefragt := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	c, err := r.tmdb.Details(context.Background(), "100")
	if err != nil {
		t.Fatal(err)
	}
	if c.Title != "Chihiros Reise ins Zauberland" || c.Overview != textDE {
		t.Errorf("Titel %q, Inhalt %q", c.Title, c.Overview)
	}
	if c.InhaltSprache != "de-DE" || c.InhaltFremd {
		t.Errorf("Sprache %q, fremd %v", c.InhaltSprache, c.InhaltFremd)
	}
	if n := gefragt("/movie/100"); n != 1 {
		t.Errorf("%d Anfragen, erwartet eine (Übersetzungen in derselben)", n)
	}
}

// Nur Englisch → Englisch, als fremd gekennzeichnet; der Titel bleibt.
func TestSprachketteNurEnglisch(t *testing.T) {
	srv, _ := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	c, err := r.tmdb.Details(context.Background(), "200")
	if err != nil {
		t.Fatal(err)
	}
	if c.Overview != textEN || !c.InhaltFremd || c.InhaltSprache != "en-US" || c.Title != "Lonely Film" {
		t.Errorf("%q %q fremd=%v %q", c.Title, c.Overview, c.InhaltFremd, c.InhaltSprache)
	}
}

// Die Reihenfolge: eigene Region, andere Regionen derselben Sprache
// (nach Vorrang), dann Englisch, dann die Originalsprache.
func TestSprachketteReihenfolge(t *testing.T) {
	ue := func(sp, land, text string) tmdbUebersetzung {
		u := tmdbUebersetzung{Sprache: sp, Land: land}
		u.Daten.Overview = text
		return u
	}
	liste := []tmdbUebersetzung{ue("fr", "FR", "fr"), ue("de", "CH", ""), ue("de", "AT", "at"), ue("de", "DE", "de"), ue("en", "GB", "gb")}
	for _, f := range []struct {
		ziel, orig, text, tag string
		fremd                 bool
		liste                 []tmdbUebersetzung
	}{
		{"de-CH", "fr", "de", "de-DE", false, liste},
		{"de-CH", "fr", "at", "de-AT", false, liste[:3]},
		{"de-CH", "fr", "gb", "en-GB", true, []tmdbUebersetzung{liste[0], liste[4]}},
		{"de-CH", "fr", "fr", "fr-FR", true, liste[:1]},
		{"en-US", "fr", "gb", "en-GB", false, liste},
		{"it-IT", "ja", "", "", false, liste[1:2]},
	} {
		text, tag, fremd := inhaltWaehlen(f.ziel, "", f.orig, f.liste, uebersetzungInhalt)
		if text != f.text || tag != f.tag || fremd != f.fremd {
			t.Errorf("%s: %q %q %v, erwartet %q %q %v", f.ziel, text, tag, fremd, f.text, f.tag, f.fremd)
		}
	}
	if got, _, _ := inhaltWaehlen("de-CH", "Eigener Text.", "", liste, uebersetzungInhalt); got != "Eigener Text." {
		t.Errorf("ein Text für die eigene Region muss bleiben: %q", got)
	}
}

// Folgen: für de-CH nur Platzhalter. Die Staffel kommt in de-DE, dann
// de-AT, dann Englisch — je einmal; Folge 2 bekommt nur die englische
// Beschreibung, ihr Titel bleibt deutsch (hier der Platzhalter). Eine noch
// nicht gesendete Folge löst keine Anfrage aus.
func TestSprachketteFolgeOhneDeutsch(t *testing.T) {
	srv, gefragt := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	ctx := context.Background()
	f1, err := r.tmdb.FolgeAusStaffel(ctx, "300", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if f1.Title != "Der Anfang" || f1.Overview != "Alles beginnt in einer kleinen Stadt." || f1.InhaltFremd {
		t.Errorf("Folge 1: %q %q fremd=%v", f1.Title, f1.Overview, f1.InhaltFremd)
	}
	f2, _ := r.tmdb.FolgeAusStaffel(ctx, "300", 1, 2)
	if f2.Title != "Episode 2" || f2.Overview != "Nobody knows what happened to the boy." || !f2.InhaltFremd {
		t.Errorf("Folge 2: %q %q fremd=%v", f2.Title, f2.Overview, f2.InhaltFremd)
	}
	for _, sp := range []string{"de-CH", "de-DE", "de-AT", "en-US"} {
		if n := gefragt("/tv/300/season/1?" + sp); n != 1 {
			t.Errorf("Staffel in %s %d-mal gefragt, erwartet einmal", sp, n)
		}
	}
	// Ist die Staffel unter de-DE vollständig, endet die Kette dort.
	if _, err := r.tmdb.FolgeAusStaffel(ctx, "301", 1, 1); err != nil {
		t.Fatal(err)
	}
	if gefragt("/tv/301/season/1?de-AT")+gefragt("/tv/301/season/1?en-US") != 0 {
		t.Error("vollständige Staffel und trotzdem weiter gefragt")
	}
	// Eine einzeln geholte Folge nimmt die Übersetzungen derselben Anfrage.
	e, err := r.tmdb.Episode(ctx, "300", 9, 1)
	if err != nil || e.Title != "Einzeln" || e.Overview != "Eine einzelne Folge." {
		t.Errorf("einzelne Folge: %+v %v", e, err)
	}
}

// Die Serie: Titel und Beschreibung aus de-AT, wenn de-CH und de-DE fehlen.
func TestSprachketteSerie(t *testing.T) {
	srv, _ := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	c, err := r.tmdb.SeriesDetails(context.Background(), "300")
	if err != nil {
		t.Fatal(err)
	}
	if c.Title != "Rätselserie" || !strings.HasPrefix(c.Overview, "Eine Serie voller Rätsel") || c.InhaltSprache != "de-AT" {
		t.Errorf("%q %q %q", c.Title, c.Overview, c.InhaltSprache)
	}
}

// Reihen: ohne Beschreibung für de-CH fragt Bobcine die Übersetzungen der
// Reihe — und nur dann.
func TestSprachketteReihe(t *testing.T) {
	srv, gefragt := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	d, err := r.tmdb.Reihe(context.Background(), "400")
	if err != nil {
		t.Fatal(err)
	}
	if d.Overview != "Alle Filme mit Geistern." || d.Name != "Geister" {
		t.Errorf("%q %q", d.Name, d.Overview)
	}
	if gefragt("/collection/400/translations") != 1 {
		t.Error("Übersetzungen der Reihe nicht gefragt")
	}
}

// Personen: die Biografie aus de-DE, wenn de-CH leer ist — ohne die
// Wikipedia und ohne zweite Anfrage.
func TestSprachkettePerson(t *testing.T) {
	srv, gefragt := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	p, err := r.PersonHolen(context.Background(), "Hayao Miyazaki")
	if err != nil {
		t.Fatal(err)
	}
	if p.Bio != "Hayao Miyazaki ist ein japanischer Trickfilmzeichner." || p.BioSprache != "de" {
		t.Errorf("%q %q", p.Bio, p.BioSprache)
	}
	if gefragt("/person/7") != 1 {
		t.Errorf("%d Anfragen", gefragt("/person/7"))
	}
}

// Die fehlenden Filme einer Reihe: Titel und Beschreibung nach der Kette,
// in derselben Anfrage je Film wie bisher.
func TestReiheTeileSprachkette(t *testing.T) {
	srv, gefragt := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	teile, err := r.tmdb.ReiheTeile(context.Background(), "400")
	if err != nil || len(teile) != 1 {
		t.Fatalf("%v %v", teile, err)
	}
	if teile[0].Titel != "Chihiros Reise ins Zauberland" || teile[0].Beschreibung != textDE {
		t.Errorf("%q %q", teile[0].Titel, teile[0].Beschreibung)
	}
	if n := gefragt("/movie/100"); n != 1 {
		t.Errorf("%d Anfragen je Film, erwartet eine", n)
	}
}

// NFO englisch (Emby) + TMDb deutsch → deutsch; der Titel aus der NFO
// bleibt. Eine deutsche NFO bleibt, wie sie ist.
func TestNFOEnglischTMDbDeutsch(t *testing.T) {
	for _, f := range []struct{ nfo, want string }{
		{textNFOEN, textDE},
		{"Ein Mädchen und ihre Eltern geraten in eine Welt der Geister, und sie muss in einem Badehaus arbeiten.", "Ein Mädchen und ihre Eltern geraten in eine Welt der Geister, und sie muss in einem Badehaus arbeiten."},
		// Zu kurz für ein sicheres Urteil: die NFO bleibt.
		{"A girl. Spirits.", "A girl. Spirits."},
	} {
		ctx := context.Background()
		srv, _ := sprachQuelle(t)
		st := testStore(t)
		lib, _ := st.CreateLibrary(ctx, "Filme", "movie", t.TempDir(), "de")
		it := &store.Item{LibraryID: lib.ID, Kind: "movie", Title: "Spirited Away", Year: 2001, MatchState: "pending"}
		_ = st.UpsertItem(ctx, it)
		roh, _ := json.Marshal(map[string]any{"art": "movie", "titel": "Spirited Away (Emby)", "inhalt": f.nfo, "tmdb": "100"})
		_ = st.LokaleNFOSetzen(ctx, it.ID, store.LokaleNFO{Pfad: "/x/movie.nfo", MTime: 1, Daten: string(roh)})
		if _, err := sprachResolver(t, st, srv, "de-CH").ResolvePending(ctx, lib.ID, 10); err != nil {
			t.Fatal(err)
		}
		got, _ := st.Item(ctx, it.ID)
		if got.Overview != f.want || got.Title != "Spirited Away (Emby)" {
			t.Errorf("NFO %q: %q %q, erwartet %q", f.nfo[:12], got.Title, got.Overview, f.want)
		}
	}
}

// filmMitText legt einen zugeordneten Film mit TMDb-Kennung an.
func filmMitText(t *testing.T, st *store.Store, libID, tmdb, text string) *store.Item {
	t.Helper()
	ctx := context.Background()
	it := &store.Item{LibraryID: libID, Kind: "movie", Title: "Film " + tmdb, Overview: text, MatchState: "matched"}
	if err := st.UpsertItem(ctx, it); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSourceID(ctx, it.ID, "tmdb", tmdb)
	return it
}

func kandidat(it *store.Item) store.TextKandidat {
	return store.TextKandidat{ID: it.ID, Kind: it.Kind, Overview: it.Overview, SeasonNo: it.SeasonNo, EpisodeNo: it.EpisodeNo}
}

// Nachholen für bestehende Titel: englisch → deutsch; von Hand
// bearbeitet → bleibt; Folge ohne Deutsch → englisch (ohne Übersetzung).
func TestTextNachholen(t *testing.T) {
	ctx := context.Background()
	srv, _ := sprachQuelle(t)
	st := testStore(t)
	lib, _ := st.CreateLibrary(ctx, "Filme", "movie", t.TempDir(), "de")
	r := sprachResolver(t, st, srv, "de-CH")

	englisch := filmMitText(t, st, lib.ID, "100", textEN)
	if !r.TextBraucht(englisch.Overview) || r.TextBraucht(textDE) || !r.TextBraucht("") || r.TextBraucht("Kurz.") {
		t.Error("TextBraucht urteilt falsch")
	}
	if e := r.TextNachholen(ctx, kandidat(englisch), nil); !e.Geaendert || e.Fehler != nil {
		t.Errorf("nicht nachgeholt: %+v", e)
	}
	if got, _ := st.Item(ctx, englisch.ID); got.Overview != textDE {
		t.Errorf("Film: %q", got.Overview)
	}

	vonHand := filmMitText(t, st, lib.ID, "100", textEN)
	eigen := "My own words about this film, which I wrote myself and want to keep as they are."
	if err := st.MetadatenVonHand(ctx, vonHand.ID, store.Handbearbeitung{Overview: &eigen}); err != nil {
		t.Fatal(err)
	}
	_ = r.TextNachholen(ctx, store.TextKandidat{ID: vonHand.ID, Kind: "movie", Overview: eigen}, nil)
	if got, _ := st.Item(ctx, vonHand.ID); got.Overview != eigen {
		t.Errorf("von Hand bearbeitet und überschrieben: %q", got.Overview)
	}
	if ks, _ := st.TexteZumPruefen(ctx, "de-CH", englisch.AddedAt); len(ks) == 0 {
		t.Error("keine Kandidaten")
	} else {
		for _, k := range ks {
			if k.ID == vonHand.ID {
				t.Error("gesperrte Beschreibung unter den Kandidaten")
			}
		}
	}

	ep := serieMitFolge(t, st, lib.ID, "300", 1, 2, "2020-01-08")
	ep.MatchState = "matched"
	_ = st.UpsertItem(ctx, ep)
	if e := r.TextNachholen(ctx, kandidat(ep), nil); !e.Geaendert || e.Uebersetzt {
		t.Errorf("Folge: %+v", e)
	}
	if got, _ := st.Item(ctx, ep.ID); got.Overview != "Nobody knows what happened to the boy." {
		t.Errorf("Folge: %q", got.Overview)
	}
}

// fakeUebersetzer übersetzt alles in denselben deutschen Satz.
type fakeUebersetzer struct {
	mu    sync.Mutex
	texte []string
}

func (f *fakeUebersetzer) Name() string { return "deepl" }
func (f *fakeUebersetzer) Uebersetzen(_ context.Context, text, ziel string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texte = append(f.texte, text+"|"+ziel)
	return "Ein einsamer Film über eine grosse Stadt.", nil
}

// Nur Englisch und Übersetzung eingeschaltet → übersetzt, gekennzeichnet,
// zwischengespeichert: Ein neues Zuordnen setzt die Übersetzung wieder
// ein, ohne den Dienst zu fragen.
func TestTextNachholenMitUebersetzung(t *testing.T) {
	ctx := context.Background()
	srv, _ := sprachQuelle(t)
	st := testStore(t)
	lib, _ := st.CreateLibrary(ctx, "Filme", "movie", t.TempDir(), "de")
	r := sprachResolver(t, st, srv, "de-CH")
	it := filmMitText(t, st, lib.ID, "200", "")
	ue := &fakeUebersetzer{}
	e := r.TextNachholen(ctx, kandidat(it), ue)
	if !e.Geaendert || !e.Uebersetzt {
		t.Fatalf("%+v", e)
	}
	got, _ := st.Item(ctx, it.ID)
	if got.Overview != "Ein einsamer Film über eine grosse Stadt." {
		t.Errorf("%q", got.Overview)
	}
	if len(ue.texte) != 1 || ue.texte[0] != textEN+"|de-CH" {
		t.Errorf("an den Dienst ging: %q", ue.texte)
	}
	if st.MaschinellUebersetzt(ctx, it.ID) != "deepl" {
		t.Error("nicht als maschinell übersetzt gekennzeichnet")
	}
	// Neu zuweisen: TMDb bringt wieder den englischen Text, der Speicher
	// die Übersetzung — ohne zweite Anfrage beim Dienst.
	if err := r.Zuweisen(ctx, got, "200"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Item(ctx, it.ID); got.Overview != "Ein einsamer Film über eine grosse Stadt." || len(ue.texte) != 1 {
		t.Errorf("Speicher nicht genutzt: %q, %d Anfragen", got.Overview, len(ue.texte))
	}
	if e := r.TextNachholen(ctx, kandidat(got), ue); e.Geaendert || len(ue.texte) != 1 {
		t.Errorf("zweites Nachholen: %+v, %d Anfragen", e, len(ue.texte))
	}
	// Von Hand bearbeitet: kein Hinweis mehr.
	eigen := "Eigener Text."
	_ = st.MetadatenVonHand(ctx, it.ID, store.Handbearbeitung{Overview: &eigen})
	if st.MaschinellUebersetzt(ctx, it.ID) != "" {
		t.Error("Hinweis trotz eigenem Text")
	}
}

// Die Spracherkennung: deutsch, englisch, französisch sicher; kurze Texte
// unsicher.
func TestTextSprache(t *testing.T) {
	for text, want := range map[string]string{
		textDE: "de", textEN: "en", textFR: "fr", textNFOEN: "en",
		"Ein Polizist ermittelt in einem Mordfall, der ihn an seine eigene Vergangenheit erinnert.":                  "de",
		"Un uomo cerca di salvare la sua famiglia dopo che la città è stata distrutta da una tempesta.":              "it",
		"Un hombre intenta salvar a su familia después de que la ciudad fuera destruida por una tormenta.":           "es",
		"Een man probeert zijn familie te redden nadat de stad door een storm is verwoest en er niets meer over is.": "nl",
	} {
		if got, sicher := TextSprache(text); got != want || !sicher {
			t.Errorf("%q: %q sicher=%v, erwartet %q", text[:20], got, sicher, want)
		}
	}
	for _, kurz := range []string{"", "Der Film.", "A girl. Spirits.", "Die Rückkehr des Königs", "Matrix Reloaded 2003"} {
		if _, sicher := TextSprache(kurz); sicher {
			t.Errorf("%q gilt als sicher", kurz)
		}
	}
	if textFremd("Kurz und knapp.", "de-CH") || !textFremd(textEN, "de-CH") || textFremd(textEN, "en-GB") || textFremd(textEN, "ja-JP") {
		t.Error("textFremd urteilt falsch")
	}
}

func TestGenerischerFolgenname(t *testing.T) {
	for s, want := range map[string]bool{"Episode 5": true, "Folge 12": true, "épisode 3": true, "Folge 5: Der Plan": false, "Pilot": false} {
		if generischerFolgenname(s) != want {
			t.Errorf("%q", s)
		}
	}
}

// Der Name der Sammlung kommt mit den Teilen — nach der Sprachkette (für
// de-CH der deutsche aus de-DE) und ohne „Filmreihe" am Ende, wie bei
// reihenName. Die Übersetzungen fragt es nur, weil die Beschreibung fehlt.
func TestReiheTeileUndNameSprachkette(t *testing.T) {
	srv, gefragt := sprachQuelle(t)
	r := sprachResolver(t, testStore(t), srv, "de-CH")
	name, teile, err := r.ReiheTeileUndName(context.Background(), "400")
	if err != nil || len(teile) != 1 {
		t.Fatalf("%v %v", teile, err)
	}
	if name != "Geister" {
		t.Errorf("Name %q", name)
	}
	if gefragt("/collection/400/translations") != 1 {
		t.Error("Übersetzungen der Reihe nicht gefragt")
	}
}
