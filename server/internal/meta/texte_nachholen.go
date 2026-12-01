// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package meta

// Beschreibungen in falscher Sprache nachholen — für Titel, die schon in
// der Mediathek stehen. Der Ablauf (gedrosselt, sequenziell, wann er
// läuft) steht in api/texte_sprache.go; hier ist, was je Titel geschieht.

import (
	"context"
	"errors"
	"strings"

	"bobcine/internal/store"
)

// TextBraucht: Muss die Beschreibung angesehen werden? Leer, oder sicher
// in einer anderen Sprache als der eingestellten.
func (r *Resolver) TextBraucht(overview string) bool {
	ziel := r.MetaSprache()
	if ziel == "" {
		return false
	}
	return strings.TrimSpace(overview) == "" || textFremd(overview, ziel)
}

// TextErgebnis: was das Nachholen für einen Titel gebracht hat.
type TextErgebnis struct {
	Geaendert    bool
	Uebersetzt   bool  // maschinell übersetzt (oder aus dem Speicher)
	Fehler       error // TMDb oder der Übersetzungsdienst scheiterten
	DienstFehler bool  // der Fehler kam vom Übersetzungsdienst
}

// TextNachholen holt für einen Titel die Beschreibung nach der
// Sprachkette (sprachkette.go), wägt sie gegen die NFO ab wie beim
// Zuordnen (inhaltNachSprache) und lässt, wenn eingeschaltet (ue != nil),
// einen weiterhin fremden Text übersetzen. Eine von Hand bearbeitete
// Beschreibung bleibt (store.BeschreibungSetzen).
func (r *Resolver) TextNachholen(ctx context.Context, k store.TextKandidat, ue Uebersetzer) TextErgebnis {
	ziel := r.MetaSprache()
	if r.tmdb == nil || ziel == "" {
		return TextErgebnis{}
	}
	c, err := r.textVonTMDb(ctx, k)
	if err != nil {
		return TextErgebnis{Fehler: err}
	}
	neu := ""
	if c != nil {
		neu = c.Overview
	}
	// Die NFO geht vor, wenn der Besitzer das so will — ausser sie ist in
	// fremder Sprache und TMDb hat eine passende.
	if NFOBevorzugt(ctx, r.st) {
		if n := r.nfoZu(ctx, k.ID); n != nil && n.Inhalt != "" {
			neu = inhaltNachSprache(n.Inhalt, neu, ziel, n.Inhalt)
		}
	}
	if neu == "" {
		// Nichts Besseres gefunden: Was dasteht, bleibt.
		neu = k.Overview
	}
	var res TextErgebnis
	if neu != "" && textFremd(neu, ziel) {
		if t, err := r.uebersetzt(ctx, k.ID, neu, ziel, ue); err != nil {
			res.Fehler, res.DienstFehler = err, true
		} else if t != "" {
			neu, res.Uebersetzt = t, true
		}
	}
	if neu != "" && neu != k.Overview {
		ok, err := r.st.BeschreibungSetzen(ctx, k.ID, neu)
		if err != nil {
			return TextErgebnis{Fehler: err}
		}
		res.Geaendert = ok
	}
	return res
}

// textVonTMDb: der Treffer mit der Beschreibung nach der Sprachkette —
// nil, wenn es zu diesem Titel nichts bei TMDb gibt.
func (r *Resolver) textVonTMDb(ctx context.Context, k store.TextKandidat) (*Candidate, error) {
	switch k.Kind {
	case "movie", "series":
		src, err := r.st.SourceID(ctx, k.ID, "tmdb")
		if err != nil || src == "" {
			return nil, nil
		}
		if k.Kind == "series" {
			return r.tmdb.SeriesDetails(ctx, src)
		}
		return r.tmdb.Details(ctx, src)
	case "episode":
		zusatz := r.st.ZusatzZu(ctx, k.ID)
		if zusatz.Special || zusatz.Absolut || k.SeasonNo >= 1900 || k.EpisodeNo <= 0 {
			// Durchgezählt, Tagesfolge, Special: Staffel und Nummer stimmen
			// nicht mit TMDb überein. Das macht der nächste Metadaten-Lauf.
			return nil, nil
		}
		serie, err := r.st.SeriesOf(ctx, k.ID)
		if err != nil {
			return nil, nil
		}
		src, err := r.st.SourceID(ctx, serie, "tmdb")
		if err != nil || src == "" {
			return nil, nil
		}
		c, err := r.tmdb.FolgeAusStaffel(ctx, src, k.SeasonNo, k.EpisodeNo)
		if err != nil && strings.Contains(err.Error(), "nicht gefunden") {
			return nil, nil
		}
		return c, err
	}
	return nil, nil
}

// uebersetzt: der Text in der Sprache ziel — aus dem Speicher, wenn
// derselbe Ausgangstext schon übersetzt wurde, sonst vom Dienst (wenn
// einer eingerichtet ist). "" ohne Dienst.
func (r *Resolver) uebersetzt(ctx context.Context, itemID, text, ziel string, ue Uebersetzer) (string, error) {
	abdruck := store.TextAbdruck(text)
	if u, err := r.st.UebersetzungZu(ctx, itemID); err == nil && u != nil && u.Quelle == abdruck && u.Sprache == ziel {
		return u.Text, nil
	}
	if ue == nil {
		return "", nil
	}
	t, err := ue.Uebersetzen(ctx, text, ziel)
	if err != nil {
		return "", err
	}
	if t == "" {
		return "", errors.New("leere übersetzung")
	}
	if err := r.st.UebersetzungMerken(ctx, itemID, store.Uebersetzung{
		Sprache: ziel, Quelle: abdruck, Text: t, Dienst: ue.Name()}); err != nil {
		return "", err
	}
	return t, nil
}

// uebersetzungAusSpeicher: Ist die Beschreibung, die ein Durchgang eben
// gesetzt hat, ein schon einmal übersetzter Ausgangstext, gilt wieder die
// gespeicherte Übersetzung — ohne den Dienst zu fragen. Sonst stünde nach
// jedem „Metadaten neu laden" bis zum nächsten Nachhol-Lauf wieder der
// fremde Text da.
func (r *Resolver) uebersetzungAusSpeicher(ctx context.Context, it *store.Item) {
	ziel := r.MetaSprache()
	if it.Overview == "" || ziel == "" {
		return
	}
	u, err := r.st.UebersetzungZu(ctx, it.ID)
	if err != nil || u == nil || u.Sprache != ziel || u.Quelle != store.TextAbdruck(it.Overview) {
		return
	}
	it.Overview = u.Text
}

// ReiheTextNachholen: die Beschreibung einer TMDb-Reihe nach der
// Sprachkette (Reihe fragt die Übersetzungen nur, wenn die eigene Region
// leer ist). Ohne Übersetzungsdienst — Reihen sind wenige, und ihre
// Beschreibung hat keinen Platz für den Hinweis.
func (r *Resolver) ReiheTextNachholen(ctx context.Context, x store.ReiheText) (bool, error) {
	if r.tmdb == nil {
		return false, nil
	}
	d, err := r.tmdb.Reihe(ctx, x.TMDbID)
	if err != nil {
		return false, err
	}
	if d.Overview == "" || d.Overview == x.Overview {
		return false, nil
	}
	ziel := r.MetaSprache()
	if textFremd(d.Overview, ziel) && x.Overview != "" {
		return false, nil // nichts Besseres
	}
	return r.st.ReiheBeschreibungSetzen(ctx, x.ID, d.Overview)
}
