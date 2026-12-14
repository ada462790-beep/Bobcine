// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"context"
	"path/filepath"
	"testing"
)

// TestBewertungenGenauEinmalVerdoppelt: Eine Datenbank von Stand 22 mit
// 1 bis 5 Sternen kommt auf 1 bis 10 — jede Bewertung genau einmal mal
// zwei, auch wenn Bobcine danach noch mehrmals startet oder der Stand
// (etwa durch eine zurückgespielte Sicherung) wieder auf 22 steht.
func TestBewertungenGenauEinmalVerdoppelt(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "bobcine.db")
	ctx := context.Background()
	st, err := Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := st.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	mustExec(t, st, `INSERT INTO library (id,name,kind,path) VALUES ('lib','Filme','movie','/x')`)
	for _, id := range []string{"i1", "i3", "i5"} {
		mustExec(t, st, `INSERT INTO item (id,library_id,kind,title,sort_title,added_at,updated_at)
		                 VALUES ('`+id+`','lib','movie','T','t',0,0)`)
	}
	// So sah die Tabelle bis Stand 22 aus.
	mustExec(t, st, `ALTER TABLE rating RENAME COLUMN rating TO stars`)
	for id, sterne := range map[string]int{"i1": 1, "i3": 3, "i5": 5} {
		if _, err := st.db.Exec(`INSERT INTO rating (account_id, item_id, stars, shared, updated_at) VALUES (?,?,?,1,0)`,
			a.ID, id, sterne); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, st, `PRAGMA user_version = 22`)
	_ = st.Close()

	erwartet := map[string]int{"i1": 2, "i3": 6, "i5": 10}
	for runde := 0; runde < 3; runde++ {
		st, err := Open(pfad)
		if err != nil {
			t.Fatalf("Runde %d: %v", runde, err)
		}
		got, err := st.RatingsFor(ctx, a.ID, []string{"i1", "i3", "i5"})
		if err != nil {
			t.Fatal(err)
		}
		for id, w := range erwartet {
			if got[id] != w {
				t.Errorf("Runde %d: %s = %d, erwartet %d", runde, id, got[id], w)
			}
		}
		// Geteilt bleibt geteilt.
		if g, _ := st.SharedRatings(ctx, "", "i5"); len(g) != 1 || g[0].Rating != 10 || g[0].Stars != 5 {
			t.Errorf("Runde %d: geteilte Bewertung %+v", runde, g)
		}
		// Ein zweiter Aufruf direkt tut nichts.
		if err := bewertungAufZehn(st.db); err != nil {
			t.Fatal(err)
		}
		// Als käme eine ältere Sicherung zurück: Stand wieder 22.
		mustExec(t, st, `PRAGMA user_version = 22`)
		_ = st.Close()
	}
}

func TestSterneAus(t *testing.T) {
	for wert, sterne := range map[int]int{0: 0, 1: 1, 2: 1, 3: 2, 7: 4, 8: 4, 9: 5, 10: 5} {
		if got := SterneAus(wert); got != sterne {
			t.Errorf("SterneAus(%d) = %d, erwartet %d", wert, got, sterne)
		}
	}
}

func TestSetRatingEinsBisZehn(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, _ := s.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	mustExec(t, s, `INSERT INTO library (id,name,kind,path) VALUES ('lib','Filme','movie','/x')`)
	mustExec(t, s, `INSERT INTO item (id,library_id,kind,title,sort_title,added_at,updated_at)
	                VALUES ('it','lib','movie','Kupfer','kupfer',0,0)`)
	for _, w := range []int{1, 7, 10} {
		if err := s.SetRating(ctx, a.ID, "it", w, false); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.RatingsFor(ctx, a.ID, []string{"it"}); r["it"] != w {
			t.Fatalf("Bewertung %d: %v", w, r)
		}
	}
	// 11 und 0 löschen (wie bisher alles ausserhalb der Skala).
	_ = s.SetRating(ctx, a.ID, "it", 11, false)
	if r, _ := s.RatingsFor(ctx, a.ID, []string{"it"}); len(r) != 0 {
		t.Fatalf("11 hat nicht gelöscht: %v", r)
	}
}

// TestAbgleichDatenGehoerenDemProfil: Trennen, Konto beim Dienst wechseln
// und PIN-Zurücksetzen nehmen Token, Abgleich-Stand und Ausgang mit.
func TestAbgleichDatenGehoerenDemProfil(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, _ := s.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	b, _ := s.CreateAccount(ctx, NewAccount{Name: "B"})
	for _, k := range []string{a.ID, b.ID} {
		if err := s.DienstVerbinden(ctx, k, DienstVerbindung{Dienst: DienstTrakt, Token: "geheim-" + k, Konto: "x"}); err != nil {
			t.Fatal(err)
		}
		_ = s.AbgleichMerken(ctx, k, DienstTrakt, "movie:tmdb:1", 8)
		_ = s.AusgangEintragen(ctx, AusgangEintrag{AccountID: k, Dienst: DienstTrakt, Schluessel: "movie:tmdb:2", Art: "movie", TMDbID: "2", Wert: 7})
	}
	if v, _ := s.DienstVerbindung(ctx, a.ID, DienstTrakt); v == nil || v.Token != "geheim-"+a.ID || v.Modus != ModusBeides {
		t.Fatalf("Verbindung: %+v", v)
	}
	// Anderes Konto beim Dienst: der alte Abgleich gilt nicht mehr.
	_ = s.DienstVerbinden(ctx, a.ID, DienstVerbindung{Dienst: DienstTrakt, Token: "neu", Konto: "y", Modus: ModusHolen})
	if st, _ := s.AbgleichStand(ctx, a.ID, DienstTrakt); len(st) != 0 {
		t.Fatalf("Abgleich nach Kontowechsel: %v", st)
	}
	if s.AusgangZahl(ctx, a.ID, DienstTrakt) != 0 {
		t.Fatal("Ausgang nach Kontowechsel nicht leer")
	}
	if err := s.DienstTrennen(ctx, a.ID, DienstTrakt); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DienstVerbindung(ctx, a.ID, DienstTrakt); err != ErrNotFound {
		t.Fatalf("nach Trennen: %v", err)
	}
	// B bleibt unberührt.
	if st, _ := s.AbgleichStand(ctx, b.ID, DienstTrakt); st["movie:tmdb:1"].Wert != 8 {
		t.Fatalf("B verloren: %v", st)
	}
	if d, _ := s.VerbundeneDienste(ctx); len(d[b.ID]) != 1 || len(d[a.ID]) != 0 {
		t.Fatalf("VerbundeneDienste: %v", d)
	}
	// PIN zurücksetzen vergisst auch die Verbindung.
	t2, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := privatesVergessen(ctx, t2, b.ID); err != nil {
		t.Fatal(err)
	}
	_ = t2.Commit()
	if _, err := s.DienstVerbindung(ctx, b.ID, DienstTrakt); err != ErrNotFound {
		t.Fatalf("Verbindung nach Vergessen: %v", err)
	}
	if s.AusgangZahl(ctx, b.ID, DienstTrakt) != 0 {
		t.Fatal("Ausgang nach Vergessen nicht leer")
	}
}

func TestAusgangNeuererWertBleibt(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, _ := s.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	e := AusgangEintrag{AccountID: a.ID, Dienst: DienstTMDb, Schluessel: "movie:tmdb:9", Art: "movie", TMDbID: "9", Wert: 6}
	_ = s.AusgangEintragen(ctx, e)
	faellig, _ := s.AusgangFaellig(ctx, 10)
	if len(faellig) != 1 || faellig[0].Wert != 6 {
		t.Fatalf("fällig: %+v", faellig)
	}
	// Während gesendet wird, bewertet das Profil neu.
	e2 := e
	e2.Wert = 9
	_ = s.AusgangEintragen(ctx, e2)
	_ = s.AusgangErledigt(ctx, faellig[0])
	if faellig, _ = s.AusgangFaellig(ctx, 10); len(faellig) != 1 || faellig[0].Wert != 9 {
		t.Fatalf("neuerer Wert verloren: %+v", faellig)
	}
}

func TestVorgemerkteBewertungKommtMitDemTitel(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	a, _ := s.CreateAccount(ctx, NewAccount{Name: "A", IsOwner: true})
	if err := s.BewertungVormerken(ctx, a.ID, "tt0133093", 9, 0); err != nil {
		t.Fatal(err)
	}
	if neu, _ := s.VorgemerkteEinloesen(ctx); len(neu) != 0 {
		t.Fatalf("ohne Titel eingelöst: %v", neu)
	}
	mustExec(t, s, `INSERT INTO library (id,name,kind,path) VALUES ('lib','Filme','movie','/x')`)
	mustExec(t, s, `INSERT INTO item (id,library_id,kind,title,sort_title,added_at,updated_at,imdb_id)
	                VALUES ('m','lib','movie','Matrix','matrix',0,0,'tt0133093')`)
	neu, err := s.VorgemerkteEinloesen(ctx)
	if err != nil || len(neu[a.ID]) != 1 {
		t.Fatalf("eingelöst: %v %v", neu, err)
	}
	if r, _ := s.RatingsFor(ctx, a.ID, []string{"m"}); r["m"] != 9 {
		t.Fatalf("Bewertung: %v", r)
	}
	if s.VorgemerktDa(ctx) {
		t.Fatal("vorgemerkt bleibt liegen")
	}
}
