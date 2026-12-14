// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Bewertungen mit TMDb und Trakt abgleichen (Issue #10) — der Ablauf.
//
//   - Senden: Wer in Bobcine bewertet, ändert oder löscht, landet im
//     Ausgang (store/bewertung_dienste.go). Ein einzelner Sender im
//     Hintergrund schickt es sofort los — die Anfrage wartet nicht darauf.
//     Scheitert es, bleibt der Eintrag und kommt später wieder dran
//     (Stunde, vier Stunden, dann täglich).
//   - Holen: einmal am Tag je Verbindung, angestossen vom Hausmeister,
//     und mit „Jetzt abgleichen". Dabei wird nur das Netz und die
//     Datenbank im Datenordner gebraucht — keine Platte der Mediathek.
//   - Widersprüche entscheidet abgleich.Entscheiden: Die neuere Bewertung
//     gewinnt; der zuletzt abgeglichene Wert je Dienst und Titel verhindert,
//     dass eine Bewertung zwischen den Diensten hin und her springt.

import (
	"context"
	"errors"
	"strings"
	"time"

	"bobcine/internal/abgleich"
	"bobcine/internal/store"
)

// Wie oft der Hausmeister nach Ausgang und fälligem Holen schaut, und wie
// lange ein gescheitertes Senden wartet.
var (
	ausgangPruefAbstand = 10 * time.Minute
	holenPruefAbstand   = 30 * time.Minute
	ausgangRueckzug     = []time.Duration{time.Hour, 4 * time.Hour, 24 * time.Hour}
)

// bewertungGeaendert: Das Profil hat einen Titel bewertet (wert 1..10)
// oder die Bewertung gelöscht (0). Jeder verbundene Dienst, der Bewertungen
// bekommen soll, bekommt sie — ausser dem, von dem sie gerade kam.
// Nur Datenbank; gesendet wird im Hintergrund.
func (s *Server) bewertungGeaendert(ctx context.Context, accountID, itemID string, wert int, ausser string) {
	verb, err := s.st.DienstVerbindungen(ctx, accountID)
	if err != nil || len(verb) == 0 {
		return
	}
	k, err := s.st.TitelKennungVon(ctx, itemID)
	if err != nil {
		return
	}
	schluessel := k.Schluessel()
	if schluessel == "" {
		return // Folgen und Titel ohne Kennung kennt kein Dienst
	}
	neu := false
	for _, v := range verb {
		if v.Dienst == ausser || !v.Senden() {
			continue
		}
		if v.Dienst == store.DienstTMDb && k.TMDbID == "" {
			continue
		}
		e := store.AusgangEintrag{AccountID: accountID, Dienst: v.Dienst, Schluessel: schluessel,
			Art: k.Art, TMDbID: k.TMDbID, IMDbID: k.IMDbID, Wert: wert}
		if err := s.st.AusgangEintragen(ctx, e); err == nil {
			neu = true
		}
	}
	if neu {
		s.ausgangWecken()
	}
}

// ausgangWecken: Der Sender soll nachsehen. Er wird beim ersten Mal
// gestartet und läuft, bis Bobcine herunterfährt.
func (s *Server) ausgangWecken() {
	s.abgleich.mu.Lock()
	s.abgleich.init()
	wecker := s.abgleich.wecker
	s.abgleich.mu.Unlock()
	s.abgleich.senderStart.Do(func() {
		ctx := s.hintergrund()
		go s.sender(ctx, wecker)
	})
	select {
	case wecker <- struct{}{}:
	default: // er ist schon geweckt
	}
}

func (s *Server) sender(ctx context.Context, wecker chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-wecker:
		}
		s.ausgangAbarbeiten(ctx)
	}
}

// ausgangAbarbeiten schickt, was fällig ist, bis nichts Fälliges mehr da ist.
func (s *Server) ausgangAbarbeiten(ctx context.Context) {
	for runde := 0; runde < 1000 && ctx.Err() == nil; runde++ {
		faellig, err := s.st.AusgangFaellig(ctx, 50)
		if err != nil || len(faellig) == 0 {
			return
		}
		// Je Profil und Dienst zusammen.
		gruppen := map[string][]store.AusgangEintrag{}
		var reihe []string
		for _, e := range faellig {
			k := e.AccountID + "|" + e.Dienst
			if _, da := gruppen[k]; !da {
				reihe = append(reihe, k)
			}
			gruppen[k] = append(gruppen[k], e)
		}
		for _, k := range reihe {
			if ctx.Err() != nil {
				return
			}
			s.gruppeSenden(ctx, gruppen[k])
		}
	}
}

// gruppeSenden: die fälligen Einträge eines Profils an einen Dienst.
func (s *Server) gruppeSenden(ctx context.Context, liste []store.AusgangEintrag) {
	konto, dienst := liste[0].AccountID, liste[0].Dienst
	v, err := s.st.DienstVerbindung(ctx, konto, dienst)
	if errors.Is(err, store.ErrNotFound) {
		// Inzwischen getrennt: nichts mehr zu senden.
		for _, e := range liste {
			_ = s.st.AusgangErledigt(ctx, e)
		}
		return
	}
	if err != nil {
		s.spaeter(ctx, liste)
		return
	}
	erledigt := func(e store.AusgangEintrag) {
		_ = s.st.AbgleichMerken(ctx, konto, dienst, e.Schluessel, e.Wert)
		_ = s.st.AusgangErledigt(ctx, e)
	}
	switch dienst {
	case store.DienstTMDb:
		t := s.tmdbAbgleich(ctx)
		if t == nil {
			s.spaeter(ctx, liste)
			return
		}
		for i, e := range liste {
			if e.TMDbID == "" {
				_ = s.st.AusgangErledigt(ctx, e) // ohne TMDb-Kennung geht es nicht
				continue
			}
			err := s.mitWiederholung(ctx, func(c context.Context) error {
				return t.Bewerten(c, v.Token, e.Art, e.TMDbID, e.Wert)
			})
			if errors.Is(err, abgleich.ErrAbgemeldet) {
				_ = s.st.DienstFehler(ctx, konto, dienst, "abgemeldet")
				s.spaeter(ctx, liste[i:])
				return
			}
			if err != nil {
				s.log.Warn("Bewertung an TMDb", "err", err)
				s.spaeter(ctx, liste[i:i+1])
				continue
			}
			erledigt(e)
			// TMDb verträgt viel, aber nicht beliebig viel am Stück.
			select {
			case <-ctx.Done():
				return
			case <-time.After(60 * time.Millisecond):
			}
		}
	case store.DienstTrakt:
		t := s.traktAbgleich(ctx)
		if t == nil {
			s.spaeter(ctx, liste)
			return
		}
		token, err := s.traktTokenFrisch(ctx, konto, t, v)
		if err != nil {
			if errors.Is(err, abgleich.ErrAbgemeldet) {
				_ = s.st.DienstFehler(ctx, konto, dienst, "abgemeldet")
			}
			s.spaeter(ctx, liste)
			return
		}
		var setzen, weg []store.AusgangEintrag
		for _, e := range liste {
			if e.Wert > 0 {
				setzen = append(setzen, e)
			} else {
				weg = append(weg, e)
			}
		}
		for _, teil := range [][]store.AusgangEintrag{setzen, weg} {
			if len(teil) == 0 {
				continue
			}
			eintraege := make([]abgleich.Eintrag, 0, len(teil))
			for _, e := range teil {
				eintraege = append(eintraege, abgleich.Eintrag{Art: e.Art, TMDbID: e.TMDbID, IMDbID: e.IMDbID,
					Wert: e.Wert, Zeit: time.Unix(e.Tag, 0)})
			}
			err := s.mitWiederholung(ctx, func(c context.Context) error {
				if teil[0].Wert > 0 {
					return t.Senden(c, token, eintraege)
				}
				return t.Entfernen(c, token, eintraege)
			})
			if errors.Is(err, abgleich.ErrAbgemeldet) {
				_ = s.st.DienstFehler(ctx, konto, dienst, "abgemeldet")
			}
			if err != nil {
				s.log.Warn("Bewertungen an Trakt", "err", err)
				s.spaeter(ctx, teil)
				continue
			}
			for _, e := range teil {
				erledigt(e)
			}
		}
	default:
		for _, e := range liste {
			_ = s.st.AusgangErledigt(ctx, e)
		}
	}
}

// mitWiederholung: ein kurzer zweiter Versuch, wenn das Netz kurz weg war.
// Abgemeldet heisst abgemeldet — da hilft kein zweiter Versuch.
func (s *Server) mitWiederholung(ctx context.Context, f func(context.Context) error) error {
	var err error
	for versuch := 0; versuch < 2; versuch++ {
		c, fertig := context.WithTimeout(ctx, 30*time.Second)
		err = f(c)
		fertig()
		if err == nil || errors.Is(err, abgleich.ErrAbgemeldet) || ctx.Err() != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(3 * time.Second):
		}
	}
	return err
}

// spaeter: gescheitert — mit wachsendem Abstand noch einmal.
func (s *Server) spaeter(ctx context.Context, liste []store.AusgangEintrag) {
	for _, e := range liste {
		i := min(e.Versuche, len(ausgangRueckzug)-1)
		_ = s.st.AusgangVerschieben(ctx, e, time.Now().Add(ausgangRueckzug[i]))
	}
}

// traktTokenFrisch: das Token, erneuert, wenn es bald abläuft.
func (s *Server) traktTokenFrisch(ctx context.Context, konto string, t *abgleich.Trakt, v *store.DienstVerbindung) (string, error) {
	if v.Ablauf == 0 || time.Until(time.Unix(v.Ablauf, 0)) > time.Hour || v.Erneuern == "" {
		return v.Token, nil
	}
	tok, err := t.Erneuern(ctx, v.Erneuern)
	if err != nil {
		return "", err
	}
	ablauf := int64(0)
	if !tok.Ablauf.IsZero() {
		ablauf = tok.Ablauf.Unix()
	}
	if tok.Erneuern == "" {
		tok.Erneuern = v.Erneuern
	}
	if err := s.st.DienstTokenSetzen(ctx, konto, v.Dienst, tok.Zugang, tok.Erneuern, ablauf); err != nil {
		return "", err
	}
	v.Token, v.Erneuern, v.Ablauf = tok.Zugang, tok.Erneuern, ablauf
	return tok.Zugang, nil
}

// abgleichStarten: Abgleich für ein Profil und einen Dienst im
// Hintergrund — nicht zweimal gleichzeitig.
func (s *Server) abgleichStarten(konto, dienst string) {
	k := konto + "|" + dienst
	s.abgleich.mu.Lock()
	s.abgleich.init()
	if s.abgleich.laeuft[k] {
		s.abgleich.mu.Unlock()
		return
	}
	s.abgleich.laeuft[k] = true
	s.abgleich.mu.Unlock()
	ctx := s.hintergrund()
	s.begleiter.dazu()
	go func() {
		defer s.begleiter.fertig()
		defer func() {
			s.abgleich.mu.Lock()
			delete(s.abgleich.laeuft, k)
			s.abgleich.mu.Unlock()
		}()
		if err := s.abgleichen(ctx, konto, dienst); err != nil {
			s.log.Warn("Abgleich der Bewertungen", "dienst", dienst, "err", err)
		}
	}()
}

// abgleichTick: vom Hausmeister jede Minute. Höchstens alle zehn Minuten
// ein Blick in den Ausgang, höchstens alle halbe Stunde, ob eine
// Verbindung heute noch holen soll. Nur die Datenbank im Datenordner.
func (s *Server) abgleichTick(ctx context.Context) {
	jetzt := time.Now()
	s.abgleich.mu.Lock()
	s.abgleich.init()
	ausgang := jetzt.Sub(s.abgleich.ausgangGeprueft) >= ausgangPruefAbstand
	if ausgang {
		s.abgleich.ausgangGeprueft = jetzt
	}
	holen := jetzt.Sub(s.abgleich.holenGeprueft) >= holenPruefAbstand
	if holen {
		s.abgleich.holenGeprueft = jetzt
	}
	s.abgleich.mu.Unlock()
	if ausgang && s.st.AusgangOffen(ctx) {
		s.ausgangWecken()
	}
	if holen && s.abgleich.holenLaeuft.CompareAndSwap(false, true) {
		faellig, err := s.st.DienstHolenFaellig(ctx)
		if err != nil || len(faellig) == 0 {
			s.abgleich.holenLaeuft.Store(false)
			return
		}
		s.begleiter.dazu()
		go func() {
			defer s.begleiter.fertig()
			defer s.abgleich.holenLaeuft.Store(false)
			for _, f := range faellig {
				if ctx.Err() != nil {
					return
				}
				k := f.AccountID + "|" + f.Dienst
				s.abgleich.mu.Lock()
				schon := s.abgleich.laeuft[k]
				if !schon {
					s.abgleich.laeuft[k] = true
				}
				s.abgleich.mu.Unlock()
				if schon {
					continue
				}
				if err := s.abgleichen(ctx, f.AccountID, f.Dienst); err != nil {
					s.log.Warn("Abgleich der Bewertungen", "dienst", f.Dienst, "err", err)
				}
				s.abgleich.mu.Lock()
				delete(s.abgleich.laeuft, k)
				s.abgleich.mu.Unlock()
			}
		}()
	}
}

// fernTitel: eine Bewertung beim Dienst, einem Bobcine-Titel zugeordnet.
type fernTitel struct {
	wert  int
	tag   int64
	titel []store.TitelKennung
}

// lokalTitel: eine eigene Bewertung in Bobcine.
type lokalTitel struct {
	wert  int
	tag   int64
	titel []store.TitelKennung
}

// abgleichen holt die Bewertungen beim Dienst und gleicht sie mit denen in
// Bobcine ab (siehe abgleich.Entscheiden).
func (s *Server) abgleichen(ctx context.Context, konto, dienst string) error {
	v, err := s.st.DienstVerbindung(ctx, konto, dienst)
	if err != nil {
		return err
	}
	acc, err := s.st.Account(ctx, konto)
	if err != nil {
		return err
	}
	fern, vollstaendig, err := s.fernHolen(ctx, konto, v)
	if err != nil {
		grund := "nicht_erreichbar"
		if errors.Is(err, abgleich.ErrAbgemeldet) {
			grund = "abgemeldet"
		}
		_ = s.st.DienstGeholt(ctx, konto, dienst, grund)
		return err
	}

	titel, err := s.st.TitelKennungen(ctx)
	if err != nil {
		return err
	}
	nachTMDb := map[string][]store.TitelKennung{}
	nachIMDb := map[string][]store.TitelKennung{}
	for _, k := range titel {
		if k.TMDbID != "" {
			nachTMDb[k.Art+":"+k.TMDbID] = append(nachTMDb[k.Art+":"+k.TMDbID], k)
		}
		if k.IMDbID != "" {
			nachIMDb[k.Art+":"+k.IMDbID] = append(nachIMDb[k.Art+":"+k.IMDbID], k)
		}
	}
	fernJe := map[string]*fernTitel{}
	for _, e := range fern {
		var treffer []store.TitelKennung
		if e.TMDbID != "" {
			treffer = nachTMDb[e.Art+":"+e.TMDbID]
		}
		if len(treffer) == 0 && e.IMDbID != "" {
			treffer = nachIMDb[e.Art+":"+e.IMDbID]
		}
		if len(treffer) == 0 {
			continue // nicht in der Mediathek
		}
		k := treffer[0].Schluessel()
		tag := abgleich.Tag(e.Zeit)
		if alt, da := fernJe[k]; da && alt.tag >= tag {
			continue
		}
		fernJe[k] = &fernTitel{wert: e.Wert, tag: tag, titel: treffer}
	}

	eigene, err := s.st.BewertungenMitKennung(ctx, konto)
	if err != nil {
		return err
	}
	lokalJe := map[string]*lokalTitel{}
	for _, b := range eigene {
		k := b.Schluessel()
		if k == "" || (dienst == store.DienstTMDb && b.TMDbID == "") {
			continue
		}
		l := lokalJe[k]
		if l == nil {
			l = &lokalTitel{}
			lokalJe[k] = l
		}
		l.titel = append(l.titel, b.TitelKennung)
		// Zwei Titel mit derselben Kennung: Die neuere Bewertung zählt
		// (sortiert nach Tag, store.BewertungenMitKennung).
		if b.Tag >= l.tag {
			l.wert, l.tag = b.Wert, b.Tag
		}
	}

	zuletzt, err := s.st.AbgleichStand(ctx, konto, dienst)
	if err != nil {
		return err
	}
	// Kam beim Dienst gar nichts oder nicht alles, obwohl wir Bewertungen
	// abgeglichen hatten, ist eher die Antwort kaputt als alles gelöscht:
	// Was fehlt, gilt dann als unverändert.
	fehlendHeisstGeloescht := vollstaendig && !(len(fern) == 0 && len(zuletzt) > 3)

	prefs, _ := s.st.Prefs(ctx, konto)
	teilen := prefs["shareRatings"] == "1"
	heute := time.Now().UTC().Truncate(24 * time.Hour).Unix()

	schluessel := map[string]bool{}
	for k := range fernJe {
		schluessel[k] = true
	}
	for k := range lokalJe {
		schluessel[k] = true
	}
	for k := range zuletzt {
		schluessel[k] = true
	}
	geaendert := 0
	for k := range schluessel {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		l := abgleichLage(k, lokalJe, fernJe, zuletzt, heute, fehlendHeisstGeloescht, v)
		tat := abgleich.Entscheiden(l)
		switch {
		case tat.Merken:
			_ = s.st.AbgleichMerken(ctx, konto, dienst, k, l.Lokal)
		case tat.LokalSetzen:
			if s.lokalSetzen(ctx, acc, k, l, lokalJe[k], fernJe[k], teilen, dienst) {
				geaendert++
			}
		case tat.Senden:
			e := ausgangFuer(konto, dienst, k, lokalJe[k])
			e.Wert = l.Lokal
			if l.Lokal > 0 {
				e.Tag = l.LokalTag
			}
			if dienst == store.DienstTMDb && e.TMDbID == "" {
				continue
			}
			_ = s.st.AusgangEintragen(ctx, e)
		}
	}
	_ = s.st.DienstGeholt(ctx, konto, dienst, "")
	if geaendert > 0 {
		s.log.Info("Bewertungen abgeglichen", "dienst", dienst, "übernommen", geaendert)
	}
	s.ausgangWecken()
	return nil
}

// abgleichLage: was über einen Titel bekannt ist (für abgleich.Entscheiden).
func abgleichLage(k string, lokalJe map[string]*lokalTitel, fernJe map[string]*fernTitel, zuletzt map[string]store.AbgleichWert,
	heute int64, fehlendHeisstGeloescht bool, v *store.DienstVerbindung) abgleich.Lage {
	l := abgleich.Lage{Heute: heute, Holen: v.Holen(), Senden: v.Senden()}
	if x := lokalJe[k]; x != nil {
		l.Lokal, l.LokalTag = x.wert, x.tag
	}
	z, mitStand := zuletzt[k]
	if mitStand {
		l.Zuletzt = z.Wert
	}
	if f := fernJe[k]; f != nil {
		l.Fern, l.FernTag = f.wert, f.tag
	} else if mitStand && !fehlendHeisstGeloescht {
		l.Fern = z.Wert // unbekannt: als unverändert behandeln
	}
	return l
}

// lokalSetzen: Der Dienst gewinnt — Bobcine übernimmt seinen Wert (oder
// löscht die Bewertung). Nur an Titeln, die das Profil sehen darf. Die
// anderen verbundenen Dienste bekommen die Änderung auch.
func (s *Server) lokalSetzen(ctx context.Context, acc *store.Account, k string, l abgleich.Lage,
	lokal *lokalTitel, fern *fernTitel, teilen bool, dienst string) bool {
	geaendert := false
	if l.Fern <= 0 {
		if lokal == nil {
			_ = s.st.AbgleichMerken(ctx, acc.ID, dienst, k, 0)
			return false
		}
		for _, t := range lokal.titel {
			if err := s.st.ClearRating(ctx, acc.ID, t.ItemID); err == nil {
				geaendert = true
				s.bewertungGeaendert(ctx, acc.ID, t.ItemID, 0, dienst)
			}
		}
		_ = s.st.AbgleichMerken(ctx, acc.ID, dienst, k, 0)
		return geaendert
	}
	tag := l.FernTag
	if tag <= 0 {
		tag = l.Heute
	}
	var ziele []store.TitelKennung
	if fern != nil {
		ziele = fern.titel
	} else if lokal != nil {
		ziele = lokal.titel
	}
	for _, t := range ziele {
		if _, err := s.sichtbarFuer(ctx, acc, t.ItemID); err != nil {
			continue
		}
		ok, err := s.st.BewertungUebernehmen(ctx, acc.ID, t.ItemID, l.Fern, tag, teilen, true)
		if err != nil {
			continue
		}
		if ok {
			geaendert = true
			s.bewertungGeaendert(ctx, acc.ID, t.ItemID, l.Fern, dienst)
		}
	}
	_ = s.st.AbgleichMerken(ctx, acc.ID, dienst, k, l.Fern)
	return geaendert
}

// ausgangFuer: ein Eintrag für den Ausgang — Kennungen aus dem Titel,
// sonst aus dem Schlüssel (movie:tmdb:603).
func ausgangFuer(konto, dienst, k string, lokal *lokalTitel) store.AusgangEintrag {
	e := store.AusgangEintrag{AccountID: konto, Dienst: dienst, Schluessel: k}
	if lokal != nil && len(lokal.titel) > 0 {
		t := lokal.titel[0]
		e.Art, e.TMDbID, e.IMDbID = t.Art, t.TMDbID, t.IMDbID
		return e
	}
	teile := strings.SplitN(k, ":", 3)
	if len(teile) == 3 {
		e.Art = teile[0]
		if teile[1] == "tmdb" {
			e.TMDbID = teile[2]
		} else {
			e.IMDbID = teile[2]
		}
	}
	return e
}

// fernHolen: alle Bewertungen beim Dienst.
func (s *Server) fernHolen(ctx context.Context, konto string, v *store.DienstVerbindung) ([]abgleich.Eintrag, bool, error) {
	hctx, fertig := context.WithTimeout(ctx, 5*time.Minute)
	defer fertig()
	switch v.Dienst {
	case store.DienstTMDb:
		t := s.tmdbAbgleich(hctx)
		if t == nil {
			return nil, false, errors.New("kein_tmdb_schluessel")
		}
		return t.Bewertungen(hctx, v.Token, v.Konto)
	case store.DienstTrakt:
		t := s.traktAbgleich(hctx)
		if t == nil {
			return nil, false, errors.New("keine_trakt_app")
		}
		token, err := s.traktTokenFrisch(hctx, konto, t, v)
		if err != nil {
			return nil, false, err
		}
		e, err := t.Bewertungen(hctx, token)
		return e, err == nil, err
	}
	return nil, false, errors.New("unbekannter_dienst")
}
