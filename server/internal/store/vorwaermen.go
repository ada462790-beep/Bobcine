// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

// Vorwärmen: die kleinen, oft gebrauchten Teile der Datenbank einmal lesen,
// damit sie im Arbeitsspeicher der NAS liegen, bevor jemand sie braucht.
//
// Nach dem Start liegt nichts davon im Speicher, nach ein paar Stunden
// Ruhe oft auch nicht mehr (die NAS braucht ihn für anderes). Dann liest
// die erste Seite jeden Indexblock einzeln von der Platte. Vorgewärmt wird
// beim Start, beim ersten Zugriff nach langer Ruhe und bei jedem Zugriff,
// vor dem ein guter Teil der Datei aus dem Speicher verdrängt wurde — nie
// von selbst in Abständen: Im Leerlauf sollen die Platten schlafen dürfen.
// Was im Speicher liegt, hält seiten_halten.go dort — ohne je die Platte zu
// lesen.
//
// Verdrängt wird nicht nur in der Ruhe: Läuft im Hintergrund etwas, das
// Gigabytes liest (VOB umpacken, Neu kodieren, der nächtliche Durchlauf),
// schiebt es die Datenbank aus dem Speicher, obwohl ständig Anfragen
// kommen. Darum fragt Zugriff höchstens einmal je Minute das System, wie
// viel noch da ist (mincore, ohne die Platte zu lesen). Fehlt ein guter
// Teil, liest Bobcine die Datei am Stück — und lässt die Anfrage so lange
// warten (höchstens wartenHoechstens): Am Stück dauern 160 MB ein, zwei
// Sekunden, Seite für Seite verstreut 10 bis 20.

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"time"
)

const (
	// ruheAb: so lange ohne Anfrage gilt als Ruhe.
	ruheAb = 30 * time.Minute
	// pruefenAlle: so oft fragt Zugriff höchstens nach, wie viel der
	// Datei noch im Speicher liegt.
	pruefenAlle = time.Minute
	// wartenHoechstens: so lange wartet eine Anfrage höchstens auf das
	// Vorladen am Stück. Danach geht sie ihren Weg wie bisher.
	wartenHoechstens = 8 * time.Second
)

// nachladenAbstand: so lange nach einem Nachladen am Stück wird nicht
// erneut nachgeladen, auch wenn die Datei schon wieder verdrängt ist.
// Liest auf der NAS etwas anderes Gigabytes (eine Sicherung, die
// Datenträgerprüfung, ein langer Kopiervorgang), verdrängt es die
// Datenbank gleich wieder — dann brachte jedes Nachladen nur 5 bis 20
// Sekunden zusätzliches Lesen, jede Minute, die ganze Nacht (so gesehen im
// Protokoll, ausgelöst von den Anfragen des Umwandlungs-Helfers). Eine
// Variable, damit Tests sie verkürzen können.
var nachladenAbstand = 15 * time.Minute

// knappGemeldetAbstand: so oft höchstens die Zeile „Arbeitsspeicher knapp".
const knappGemeldetAbstand = 6 * time.Hour

// vorwaermIndizes: die schmalen Indizes (schmal.go) und was die Startseite
// sonst braucht — zusammen wenige Megabyte. Nichts aus den Tabellen eines
// Profils: Den eigenen Fortschritt liest jedes Profil für sich
// (abbildMitBaum).
var vorwaermIndizes = [][2]string{
	{"item", "item_baum"},
	{"item", "item_by_parent"},
	{"item", "item_ord_neu"},
	{"item", "item_ord_titel"},
	{"item", "item_ord_wertung"},
	{"media_file", "file_kennzahl"},
	{"collection_item", "collection_item_by_item"},
	{"genre", "genre_by_name"},
}

var (
	letzterZugriff atomic.Int64 // Unix-Sekunden
	letztePruefung atomic.Int64 // Unix-Sekunden
	waermtGerade   atomic.Bool
	// letztesNachladen: wann zuletzt wegen Verdrängung am Stück geladen
	// wurde (Unix-Sekunden); knappGemeldet: wann zuletzt gemeldet, dass es
	// gleich wieder verdrängt war.
	letztesNachladen atomic.Int64
	knappGemeldet    atomic.Int64
	// laedtGerade: offen, solange die Datei am Stück gelesen wird; zu,
	// sobald sie im Speicher liegt. nil: es wird gerade nicht geladen.
	laedtGerade atomic.Pointer[chan struct{}]
)

// Zugriff meldet eine Anfrage (api/messen.go). War vorher lange Ruhe,
// wärmt Bobcine einmal im Hintergrund vor. Wurde die Datenbank aus dem
// Speicher verdrängt, liest Bobcine sie am Stück und die Anfrage wartet
// darauf (siehe oben).
func (s *Store) Zugriff() {
	jetzt := time.Now()
	vorher := letzterZugriff.Swap(jetzt.Unix())
	nachRuhe := vorher != 0 && jetzt.Sub(time.Unix(vorher, 0)) >= ruheAb
	verdraengt := false
	if lp := letztePruefung.Load(); jetzt.Sub(time.Unix(lp, 0)) >= pruefenAlle &&
		letztePruefung.CompareAndSwap(lp, jetzt.Unix()) {
		verdraengt = s.verdraengt()
	}
	if nachRuhe || verdraengt {
		s.waermenAnstossen(verdraengt)
	}
	// Lädt gerade jemand am Stück (diese oder eine andere Anfrage), kurz
	// warten: Danach kommt alles aus dem Speicher.
	if ch := laedtGerade.Load(); ch != nil {
		t := time.NewTimer(wartenHoechstens)
		defer t.Stop()
		select {
		case <-*ch:
		case <-t.C:
		}
	}
}

// verdraengt: Liegt ein guter Teil der Datenbank nicht mehr im Speicher?
// Fragt das System, liest nie von der Platte. Wo sich das nicht
// feststellen lässt (ausser Linux) oder die Datei zu gross zum Vorladen
// ist: false.
func (s *Store) verdraengt() bool {
	if !seitenHaltenMoeglich || s.pfad == "" || s.pfad == ":memory:" {
		return false
	}
	if info, err := os.Stat(s.pfad); err != nil || info.Size() > vorladenBis {
		return false
	}
	anteil, ok := imSpeicherAnteil(s.pfad)
	return ok && anteil < vorladenUnter
}

// waermenAnstossen startet das Vorwärmen im Hintergrund (wenn es nicht
// schon läuft). Das Lesen am Stück ist darin der erste Schritt; solange er
// läuft, steht sein Kanal in laedtGerade. immer: am Stück lesen, auch wenn
// vorladen selbst es nicht nötig fände.
func (s *Store) waermenAnstossen(immer bool) {
	if immer && !s.nachladenErlaubt(time.Now()) {
		return
	}
	if !waermtGerade.CompareAndSwap(false, true) {
		return
	}
	ch := make(chan struct{})
	laedtGerade.Store(&ch)
	go func() {
		defer waermtGerade.Store(false)
		ctx := Hintergrund(context.Background())
		start := time.Now()
		s.vorladen(ctx, immer)
		laedtGerade.Store(nil)
		close(ch)
		if immer {
			s.Log(ctx, "info", "server", fmt.Sprintf(
				"Datenbank war aus dem Arbeitsspeicher verdrängt — am Stück neu geladen (%d ms)",
				time.Since(start).Milliseconds()))
		}
		s.indizesWaermen(ctx)
	}()
}

// Vorwaermen beim Start: die Indizes und, was im Speicher bleibt (der
// Fortschritt jedes Profils samt Serien, die Filmreihen).
func (s *Store) Vorwaermen(ctx context.Context) {
	letzterZugriff.CompareAndSwap(0, time.Now().Unix())
	s.vorwaermen(Hintergrund(ctx), true)
}

func (s *Store) vorwaermen(ctx context.Context, mitSpeicher bool) {
	if !waermtGerade.CompareAndSwap(false, true) {
		return
	}
	defer waermtGerade.Store(false)
	// Erst die ganze Datei am Stück (seiten_halten.go): Danach kommen die
	// Abfragen unten und die der ersten Anfragen aus dem Speicher statt
	// Seite für Seite von der Platte.
	s.vorladen(ctx, mitSpeicher)
	s.indizesWaermen(ctx)
	if !mitSpeicher || ctx.Err() != nil {
		return
	}
	_, _ = s.Reihen(ctx, true)
	// Filme und Serien: ihre Zeilen, Bilder und Abzeichen
	// (mediathek_merken.go, kennzahlen.go) — das, was Startseite und
	// Raster zeigen. Höchstens so viele, wie der Speicher behält.
	if rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM item INDEXED BY item_ord_neu WHERE kind IN ('movie','series') LIMIT ?`, itemMerkHoechstens/2); err == nil {
		ids, err := collectStrings(rows)
		rows.Close()
		if err == nil && ctx.Err() == nil {
			if items, err := s.itemsInReihenfolge(ctx, ids); err == nil {
				_, _, _ = s.ArtworkMitStand(ctx, ids)
				_, _ = s.KennzahlenFuer(ctx, items)
			}
		}
	}
	konten, err := s.Accounts(ctx)
	if err != nil {
		return
	}
	for _, a := range konten {
		if ctx.Err() != nil {
			return
		}
		// Füllt das Abbild des eigenen Fortschritts und den Baum der
		// Serien (fortschritt_abbild.go) — je Profil für sich.
		_, _, _ = s.abbildMitBaum(ctx, a.ID)
	}
}

// indizesWaermen: die schmalen Indizes einmal ganz lesen.
func (s *Store) indizesWaermen(ctx context.Context) {
	for _, x := range vorwaermIndizes {
		if ctx.Err() != nil {
			return
		}
		var n int
		// Zählen über den Index liest jeden seiner Blöcke einmal.
		_ = s.db.QueryRowContext(ctx, `SELECT count(*) FROM `+x[0]+` INDEXED BY `+x[1]).Scan(&n)
	}
}

// nachladenErlaubt: Liegt das letzte Nachladen am Stück weniger als
// nachladenAbstand zurück, ist die Datenbank schon wieder verdrängt — die
// NAS braucht den Speicher gerade für anderes. Dann nicht dagegen
// anlesen, nur selten melden, und die Anfragen gehen ihren Weg wie
// bisher (sie warten nicht).
func (s *Store) nachladenErlaubt(jetzt time.Time) bool {
	vorher := letztesNachladen.Load()
	if vorher != 0 && jetzt.Sub(time.Unix(vorher, 0)) < nachladenAbstand {
		if k := knappGemeldet.Load(); jetzt.Sub(time.Unix(k, 0)) >= knappGemeldetAbstand &&
			knappGemeldet.CompareAndSwap(k, jetzt.Unix()) {
			go s.Log(Hintergrund(context.Background()), "info", "server", fmt.Sprintf(
				"Arbeitsspeicher der NAS knapp: Die Datenbank war kurz nach dem Nachladen schon wieder verdrängt (etwas anderes liest gerade viel, etwa eine Sicherung). Bobcine lädt sie frühestens nach %d Minuten wieder am Stück.",
				int(nachladenAbstand.Minutes())))
		}
		return false
	}
	return letztesNachladen.CompareAndSwap(vorher, jetzt.Unix())
}
