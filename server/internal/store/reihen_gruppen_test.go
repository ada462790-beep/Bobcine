// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package store

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func gruppenStore(t *testing.T) (*Store, func(titel string, jahr int) string) {
	t.Helper()
	ctx := t.Context()
	st, err := Open(t.TempDir() + "/l.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	lib, err := st.CreateLibrary(ctx, "Filme", "movie", t.TempDir(), "de")
	if err != nil {
		t.Fatal(err)
	}
	return st, func(titel string, jahr int) string {
		it := &Item{LibraryID: lib.ID, Kind: "movie", Title: titel, Year: jahr, MatchState: "matched"}
		if err := st.UpsertItem(ctx, it); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
}

func reihenMit(t *testing.T, st *Store, itemID string) []Reihe {
	t.Helper()
	alle, err := st.Reihen(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	var out []Reihe
	for _, r := range alle {
		for _, id := range r.ItemIDs {
			if id == itemID {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// Der Fall vom Bildschirmfoto: „Cars" steht in einer Emby-Reihe mit
// eigenem Namen, „Cars 2" und „Cars 3" in einer NFO-Reihe, und ein
// späterer Film kam über TMDb in eine TMDb-Reihe. Alle tragen die Sammlung
// 87118 — es ist eine Reihe, mit allen Filmen, nach Erscheinen.
func TestDoppelteReihenZusammen(t *testing.T) {
	ctx := t.Context()
	st, film := gruppenStore(t)
	cars, cars2, cars3, cars4 := film("Cars", 2006), film("Cars 2", 2011), film("Cars 3", 2017), film("Cars 4", 2027)
	emby, err := st.EmbyReiheAnlegen(ctx, "Collection - The Little Cars", "", []string{cars})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{cars2, cars3} {
		if err := st.NFOReiheZuordnen(ctx, "Cars Filmreihe", "87118", id, 2011); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.TMDbReiheZuordnen(ctx, "87118", "Cars", cars4, 2027); err != nil {
		t.Fatal(err)
	}
	if err := st.FilmSammlungMerken(ctx, cars, "87118", "tmdb"); err != nil {
		t.Fatal(err)
	}

	alle, err := st.Reihen(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(alle) != 1 {
		t.Fatalf("%d Reihen, erwartet eine: %+v", len(alle), alle)
	}
	r := alle[0]
	if strings.Join(r.ItemIDs, ",") != strings.Join([]string{cars, cars2, cars3, cars4}, ",") {
		t.Errorf("Filme: %v", r.ItemIDs)
	}
	// Ohne Namen im Zwischenspeicher gilt der Name der TMDb-Reihe.
	if r.Name != "Cars" || r.TMDbSammlung() != "87118" || len(r.Mitglieder) != 3 {
		t.Errorf("Reihe: %+v", r)
	}
	// Die NFO-Reihe führt (ID, Quelle); jede ID führt zur ganzen Reihe.
	if r.Source != "nfo" {
		t.Errorf("führend: %s", r.Source)
	}
	for _, id := range r.Mitglieder {
		x, err := st.Reihe(ctx, id)
		if err != nil || x.ID != r.ID || len(x.ItemIDs) != 4 {
			t.Fatalf("Reihe(%s): %+v %v", id, x, err)
		}
	}
	if x, _ := st.ReiheVon(ctx, cars); x == nil || x.ID != r.ID {
		t.Errorf("ReiheVon: %+v", x)
	}
	// Einzeln stehen sie noch so in der Datenbank — für die Übernahme.
	roh, _ := st.ReihenRoh(ctx, false)
	if len(roh) != 3 {
		t.Errorf("%d Reihen in der Datenbank", len(roh))
	}

	// Mit dem Namen aus dem Zwischenspeicher (eingestellte Sprache) gilt
	// der — für alle, auch die aus Emby.
	if err := st.ReiheTMDbSchreibenMitName(ctx, "87118", "de-CH", "Cars – Die Reihe", "[]", time.Now()); err != nil {
		t.Fatal(err)
	}
	if x, _ := st.Reihe(ctx, emby); x == nil || x.Name != "Cars – Die Reihe" {
		t.Errorf("Name aus dem Zwischenspeicher: %+v", x)
	}

	// Der Besitzer benennt um (über irgendeine ID) — sein Name bleibt.
	neu := "Lightning McQueen"
	if err := st.ReiheAendern(ctx, emby, &neu, nil); err != nil {
		t.Fatal(err)
	}
	if x, _ := st.Reihe(ctx, r.Mitglieder[1]); x == nil || x.Name != neu || len(x.ItemIDs) != 4 {
		t.Errorf("eigener Name: %+v", x)
	}

	// Auflösen nimmt die ganze Reihe weg, nicht nur einen Teil.
	ja := true
	if err := st.ReiheAendern(ctx, r.Mitglieder[2], nil, &ja); err != nil {
		t.Fatal(err)
	}
	if sichtbar, _ := st.Reihen(ctx, false); len(sichtbar) != 0 {
		t.Fatalf("nach dem Auflösen: %+v", sichtbar)
	}
	if x, _ := st.ReiheVon(ctx, cars); x != nil {
		t.Errorf("aufgelöst, aber noch an der Titelseite: %+v", x)
	}
	versteckt, _ := st.Reihen(ctx, true)
	if len(versteckt) != 1 || !versteckt[0].Hidden || len(versteckt[0].ItemIDs) != 4 {
		t.Fatalf("aufgelöst: %+v", versteckt)
	}
	// Wiederherstellen holt alle Teile zurück.
	nein := false
	if err := st.ReiheAendern(ctx, emby, nil, &nein); err != nil {
		t.Fatal(err)
	}
	if sichtbar, _ := st.Reihen(ctx, false); len(sichtbar) != 1 || len(sichtbar[0].ItemIDs) != 4 {
		t.Fatalf("wiederhergestellt: %+v", sichtbar)
	}
}

// Verschiedene Sammlungen bleiben getrennt — auch wenn der Name ähnlich
// klingt. „The Little Cars" (eine eigene Sammlung) ist nicht „Cars".
func TestVerschiedeneSammlungenGetrennt(t *testing.T) {
	ctx := t.Context()
	st, film := gruppenStore(t)
	cars, cars2 := film("Cars", 2006), film("Cars 2", 2011)
	klein1, klein2 := film("The Little Cars", 2006), film("The Little Cars 2", 2007)
	for _, id := range []string{cars, cars2} {
		if err := st.TMDbReiheZuordnen(ctx, "87118", "Cars", id, 2006); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.EmbyReiheAnlegen(ctx, "Collection - The Little Cars", "", []string{klein1, klein2}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{klein1, klein2} {
		if err := st.FilmSammlungMerken(ctx, id, "555", "tmdb"); err != nil {
			t.Fatal(err)
		}
	}
	alle, _ := st.Reihen(ctx, false)
	if len(alle) != 2 {
		t.Fatalf("%d Reihen: %+v", len(alle), alle)
	}
	namen := alle[0].Name + "|" + alle[1].Name
	// Ohne Namen der Sammlung 555: der Emby-Name ohne „Collection - ".
	if namen != "Cars|The Little Cars" {
		t.Errorf("Namen: %s", namen)
	}

	// Eine gemischte Reihe (keine Sammlung hat die Mehrheit) bleibt für
	// sich, auch neben einer gleichen Sammlung.
	x := film("Ganz anderes", 2001)
	if err := st.NFOReiheZuordnen(ctx, "Pixar-Abend", "", cars, 2006); err != nil {
		t.Fatal(err)
	}
	if err := st.NFOReiheZuordnen(ctx, "Pixar-Abend", "", x, 2001); err != nil {
		t.Fatal(err)
	}
	if err := st.FilmSammlungMerken(ctx, x, "", "tmdb"); err != nil {
		t.Fatal(err)
	}
	if err := st.FilmSammlungMerken(ctx, cars, "87118", "tmdb"); err != nil {
		t.Fatal(err)
	}
	// Pixar-Abend: Cars (87118) und ein Film ohne Sammlung — die Hälfte
	// genügt, also 87118: zusammen mit der TMDb-Reihe (Cars 2).
	if r := reihenMit(t, st, cars2); len(r) != 1 || len(r[0].ItemIDs) != 3 || r[0].Name != "Cars" {
		t.Errorf("Hälfte: %+v", r)
	}
	y := film("Noch was", 2002)
	if err := st.NFOReiheZuordnen(ctx, "Pixar-Abend", "", y, 2002); err != nil {
		t.Fatal(err)
	}
	// Jetzt nur noch ein Drittel: eine eigene Reihe, mit ihrem Namen.
	if r := reihenMit(t, st, y); len(r) != 1 || r[0].Name != "Pixar-Abend" || r[0].TMDbSammlung() != "" {
		t.Errorf("gemischt: %+v", r)
	}
}

// Reihen ohne Sammlung (ohne TMDb-Schlüssel) mit gleichem Namen bis auf
// „Collection"/„Filmreihe": eine Reihe. Ein bloss ähnlicher Name nicht.
func TestGleicheNamenOhneSammlung(t *testing.T) {
	ctx := t.Context()
	st, film := gruppenStore(t)
	m1, m2, m3 := film("Matrix", 1999), film("Matrix Reloaded", 2003), film("Matrix Resurrections", 2021)
	_ = st.NFOReiheZuordnen(ctx, "Matrix Collection", "", m1, 1999)
	_ = st.NFOReiheZuordnen(ctx, "Matrix Collection", "", m2, 2003)
	_ = st.NFOReiheZuordnen(ctx, "Matrix Filmreihe", "", m3, 2021)
	a, b := film("Alien", 1979), film("Aliens", 1986)
	_ = st.NFOReiheZuordnen(ctx, "Alien", "", a, 1979)
	_ = st.NFOReiheZuordnen(ctx, "Aliens Sammlung", "", b, 1986)
	alle, _ := st.Reihen(ctx, false)
	var namen []string
	for _, r := range alle {
		namen = append(namen, r.Name+":"+strconv.Itoa(len(r.ItemIDs)))
	}
	// Ohne Sammlung bleibt der Name aus der NFO (nur ein Vorsatz fiele weg).
	if got := strings.Join(namen, ","); got != "Alien:1,Aliens Sammlung:1,Matrix Collection:3" {
		t.Errorf("Reihen: %s", got)
	}
}

// Eine aufgelöste Reihe holt eine sichtbare derselben Sammlung nicht
// zurück, und ihre Filme kommen nicht in die sichtbare.
func TestAufgeloesteBleibtWeg(t *testing.T) {
	ctx := t.Context()
	st, film := gruppenStore(t)
	a, b := film("Rocky", 1976), film("Rocky II", 1979)
	if err := st.TMDbReiheZuordnen(ctx, "1575", "Rocky", a, 1976); err != nil {
		t.Fatal(err)
	}
	tmdb, _ := st.ReiheVon(ctx, a)
	ja := true
	if err := st.ReiheAendern(ctx, tmdb.ID, nil, &ja); err != nil {
		t.Fatal(err)
	}
	if err := st.NFOReiheZuordnen(ctx, "Rocky Collection", "1575", b, 1979); err != nil {
		t.Fatal(err)
	}
	sichtbar, _ := st.Reihen(ctx, false)
	if len(sichtbar) != 1 || len(sichtbar[0].ItemIDs) != 1 || sichtbar[0].ItemIDs[0] != b {
		t.Fatalf("sichtbar: %+v", sichtbar)
	}
	alle, _ := st.Reihen(ctx, true)
	if len(alle) != 2 {
		t.Fatalf("mit aufgelösten: %+v", alle)
	}
}

// Namen bereinigen: nur Vorsätze, der Rest bleibt.
func TestReiheNameBereinigen(t *testing.T) {
	for roh, want := range map[string]string{
		"Collection - The Little Cars": "The Little Cars",
		"collection: Alien":            "Alien",
		"Chronicle Collection":         "Chronicle Collection",
		"Collection - ":                "Collection -",
		"Code 8 Filmreihe":             "Code 8 Filmreihe",
	} {
		if got := reiheNameBereinigen(roh); got != want {
			t.Errorf("%q → %q, erwartet %q", roh, got, want)
		}
	}
	if got := reiheNameOhneZusatz("Collection - Matrix Collection"); got != "Matrix" {
		t.Errorf("ohne Zusatz: %q", got)
	}
}

// Cars 1 ohne jede Reihe (keine Sammlung in der NFO, kein film_sammlung),
// aber mit TMDb-Kennung, die laut Zwischenspeicher zur Sammlung gehört:
// Er steht trotzdem in der Reihe, an der richtigen Stelle, und ReiheVon
// findet sie.
func TestReiheErgaenztAusTMDbTeilen(t *testing.T) {
	ctx := t.Context()
	st, film := gruppenStore(t)
	cars, cars2, cars3 := film("Cars", 2006), film("Cars 2", 2011), film("Cars 3", 2017)
	if _, err := st.db.ExecContext(ctx, `UPDATE item SET tmdb_id = '920' WHERE id = ?`, cars); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{cars2, cars3} {
		if err := st.NFOReiheZuordnen(ctx, "Cars Filmreihe", "87118", id, 2011); err != nil {
			t.Fatal(err)
		}
	}
	if len(reihenMit(t, st, cars)) != 0 {
		t.Fatal("ohne Zwischenspeicher sollte Cars noch fehlen")
	}
	teile := `[{"tmdbId":920,"titel":"Cars"},{"tmdbId":49013,"titel":"Cars 2"},{"tmdbId":260514,"titel":"Cars 3"}]`
	if err := st.ReiheTMDbSchreiben(ctx, "87118", "de-CH", teile, time.Now()); err != nil {
		t.Fatal(err)
	}
	r := reihenMit(t, st, cars)
	if len(r) != 1 {
		t.Fatalf("Cars in %d Reihen", len(r))
	}
	if strings.Join(r[0].ItemIDs, ",") != strings.Join([]string{cars, cars2, cars3}, ",") {
		t.Errorf("Filme: %v", r[0].ItemIDs)
	}
	von, err := st.ReiheVon(ctx, cars)
	if err != nil || von == nil || von.ID != r[0].ID {
		t.Errorf("ReiheVon: %+v %v", von, err)
	}
}
