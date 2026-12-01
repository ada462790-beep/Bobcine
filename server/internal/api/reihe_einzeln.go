// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

// TMDb-Reihen mit nur einem vorhandenen Film (Issue #3).
//
// Eine TMDb-Reihe zeigt sich sonst erst ab zwei vorhandenen Filmen
// (reiheMindestens). Hat man von „47 Ronin" nur den ersten Film, blieb die
// Reihe unsichtbar — und damit auch die fehlenden Filme, die man sich
// wünschen könnte. Darum zeigt sich eine TMDb-Reihe auch mit einem
// sichtbaren Film, wenn die Sammlung laut Zwischenspeicher (reihe_tmdb)
// mindestens einen weiteren Teil hat, den die Reihe diesem Profil als
// fehlend zeigen würde — nach denselben Regeln wie fehlend
// (reiheFehlendErgaenzen): Kinderprofile zählen nur Teile innerhalb ihrer
// Grenze, und ein Film, der irgendwo in der Mediathek liegt (auch in einer
// verborgenen Bibliothek), zählt nicht als fehlend. Kurz: Die Reihe
// erscheint, wenn sie beim Öffnen mindestens zwei Filme zeigen würde.
//
// Die Reihe „Filmreihen" der Startseite (?limit=, ?mindestens=) zählt
// weiter nur vorhandene Filme.
//
// Weil der Zwischenspeicher sonst erst beim Öffnen einer Reihe entsteht,
// holt Bobcine ihn für solche Reihen vorab (ReihenEinzelnVorholen) — beim
// Start und nach einem Lauf der Metadaten, nie in Abständen im Leerlauf.

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// ---------------------------------------------------------- Teile im Speicher

// reihenTMDbKurz: zu jeder Sammlung im Zwischenspeicher die Teile — nur
// Kennung und Freigabe, mehr braucht die Frage „zeigt sich die Reihe?"
// nicht. Einmal ganz gelesen; danach liest es nur die Sammlungen neu, die
// seither geschrieben wurden (store.ReiheTMDbGeaendertSeit). So liest eine
// Liste der Reihen nicht bei jeder Anfrage alle Teile als JSON. Der
// Nullwert ist bereit.
type reihenTMDbKurz struct {
	mu     sync.Mutex
	bereit bool
	stand  int64
	teile  map[string][]meta.ReihenTeil
}

// teileKurz: nur TMDbID und Alter aus dem JSON des Zwischenspeichers.
func teileKurz(daten string) ([]meta.ReihenTeil, bool) {
	var voll []meta.ReihenTeil
	if json.Unmarshal([]byte(daten), &voll) != nil {
		return nil, false
	}
	kurz := make([]meta.ReihenTeil, 0, len(voll))
	for _, t := range voll {
		kurz = append(kurz, meta.ReihenTeil{TMDbID: t.TMDbID, Alter: t.Alter})
	}
	return kurz, true
}

// reihenTeileKurz: die Teile aller zwischengespeicherten Sammlungen (nur
// TMDbID und Alter gesetzt). Die Karte wird nicht mehr verändert — wer
// sie hat, darf sie ohne Sperre lesen.
func (s *Server) reihenTeileKurz(ctx context.Context) map[string][]meta.ReihenTeil {
	m := &s.reihenKurz
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.bereit {
		// Den Stand vorher: Was währenddessen geschrieben wird, liest das
		// nächste Mal noch einmal.
		stand := s.st.ReiheTMDbStand()
		alle, err := s.st.ReihenTMDbAlle(ctx)
		if err != nil {
			return nil
		}
		teile := make(map[string][]meta.ReihenTeil, len(alle))
		for id, daten := range alle {
			if kurz, ok := teileKurz(daten); ok {
				teile[id] = kurz
			}
		}
		m.bereit, m.stand, m.teile = true, stand, teile
		return teile
	}
	ids, jetzt := s.st.ReiheTMDbGeaendertSeit(m.stand)
	if len(ids) == 0 {
		m.stand = jetzt
		return m.teile
	}
	teile := make(map[string][]meta.ReihenTeil, len(m.teile)+len(ids))
	for id, t := range m.teile {
		teile[id] = t
	}
	for _, id := range ids {
		z, err := s.st.ReiheTMDbLesen(ctx, id)
		if err != nil {
			return m.teile // nächstes Mal noch einmal
		}
		delete(teile, id)
		if z != nil {
			if kurz, ok := teileKurz(z.Daten); ok {
				teile[id] = kurz
			}
		}
	}
	m.stand, m.teile = jetzt, teile
	return teile
}

// ---------------------------------------------------------- Sichtbarkeit

// reihenSicht entscheidet für eine Anfrage, ob sich eine Reihe zeigt. Was
// sie dafür nachschlagen muss (Teile, Rechte, welche Teile in der
// Mediathek liegen), holt sie erst, wenn eine TMDb-Reihe mit genau einem
// sichtbaren Film vorkommt — und dann für alle Reihen aus vorab auf
// einmal, nicht Reihe für Reihe.
type reihenSicht struct {
	s     *Server
	r     *http.Request
	vorab []store.Reihe

	geladen     bool
	ok          bool
	q           store.Query
	teile       map[string][]meta.ReihenTeil
	gefragt     map[string]bool // Sammlungen, deren Teile schon nachgeschlagen sind
	inMediathek map[string]bool // TMDb-Kennungen von Filmen, die irgendwo liegen
}

func (s *Server) reihenSicht(r *http.Request, vorab ...store.Reihe) *reihenSicht {
	return &reihenSicht{s: s, r: r, vorab: vorab}
}

// reiheEinzelnMoeglich: Nur Reihen mit einer TMDb-Sammlung (eigener oder
// hergeleiteter, store.Reihe.TMDbSammlung) können sich wegen fehlender
// Filme mit einem Film zeigen. NFO- und Emby-Reihen zeigen sich ohnehin
// ab einem Film (reiheMindestensFuer).
func reiheEinzelnMoeglich(x *store.Reihe) bool {
	return x.TMDbSammlung() != ""
}

// zeigt: ob sich die Reihe x mit vorhanden sichtbaren Filmen diesem Profil
// zeigt.
func (v *reihenSicht) zeigt(x *store.Reihe, vorhanden int) bool {
	if vorhanden >= reiheMindestensFuer(x.Source) {
		return true
	}
	if vorhanden != 1 || !reiheEinzelnMoeglich(x) {
		return false
	}
	v.laden(x)
	teile := v.teile[x.TMDbSammlung()]
	if !v.ok || len(teile) < reiheMindestens {
		return false
	}
	n := vorhanden
	for _, t := range teile {
		if v.inMediathek[strconv.Itoa(t.TMDbID)] || !teilFuerProfil(v.q, t) {
			continue
		}
		if n++; n >= reiheMindestens {
			return true
		}
	}
	return false
}

// fehlendAnzahl: wie viele Teile der Sammlung von x dieses Profil beim
// Öffnen als fehlend sähe — nach denselben Regeln wie fehlend
// (reiheFehlendErgaenzen): nicht irgendwo in der Mediathek, für ein
// Kinderprofil nur innerhalb seiner Grenze. da: die Teile sind bekannt
// (Zwischenspeicher); sonst lässt sich nichts sagen.
func (v *reihenSicht) fehlendAnzahl(x *store.Reihe) (n int, da bool) {
	if !reiheEinzelnMoeglich(x) {
		return 0, false
	}
	v.laden(x)
	teile := v.teile[x.TMDbSammlung()]
	if !v.ok || len(teile) == 0 {
		return 0, false
	}
	for _, t := range teile {
		if v.inMediathek[strconv.Itoa(t.TMDbID)] || !teilFuerProfil(v.q, t) {
			continue
		}
		n++
	}
	return n, true
}

func (v *reihenSicht) laden(x *store.Reihe) {
	if !v.geladen {
		v.geladen = true
		s := v.s
		if s.meta == nil || !s.meta.Ready() {
			return // ohne TMDb zeigt die Reihe keine fehlenden Filme
		}
		q, err := s.scope(v.r)
		if err != nil {
			return
		}
		v.q, v.ok = q, true
		v.teile = s.reihenTeileKurz(v.r.Context())
		v.gefragt, v.inMediathek = map[string]bool{}, map[string]bool{}
		v.nachschlagen(append([]store.Reihe{*x}, v.vorab...))
		return
	}
	if v.ok && !v.gefragt[x.TMDbSammlung()] {
		v.nachschlagen([]store.Reihe{*x})
	}
}

// nachschlagen: welche Teile der Sammlungen dieser Reihen in der
// Mediathek liegen — in wenigen Abfragen.
func (v *reihenSicht) nachschlagen(reihen []store.Reihe) {
	var kennungen []string
	for i := range reihen {
		x := &reihen[i]
		sammlung := x.TMDbSammlung()
		if sammlung == "" || v.gefragt[sammlung] {
			continue
		}
		v.gefragt[sammlung] = true
		if teile := v.teile[sammlung]; len(teile) > 0 {
			for _, t := range teile {
				kennungen = append(kennungen, strconv.Itoa(t.TMDbID))
			}
		}
	}
	const stueck = 500
	for a := 0; a < len(kennungen); a += stueck {
		da, err := v.s.st.FilmeMitTMDb(v.r.Context(), kennungen[a:min(a+stueck, len(kennungen))])
		if err != nil {
			v.ok = false // lieber verborgen als falsch gezählt
			return
		}
		for k, ids := range da {
			if len(ids) > 0 {
				v.inMediathek[k] = true
			}
		}
	}
}

// ---------------------------------------------------------- Vorabholen

// reihenVorholen: läuft das Vorabholen gerade, und soll es danach noch
// einmal laufen? Der Nullwert ist bereit.
type reihenVorholen struct {
	laeuft   atomic.Bool
	nochmal  atomic.Bool
	gelaufen atomic.Int64 // abgeschlossene Läufe (für Tests)
}

var (
	// reiheVorholenPause: Luft zwischen zwei Sammlungen. Die Anfragen an
	// TMDb gehen ausserdem durch dieselbe Bremse wie alle (meta.limiter).
	reiheVorholenPause = 2 * time.Second
	// reiheVorholenFehlerPause: nach einem Fehler so lange warten.
	reiheVorholenFehlerPause = time.Minute
)

// reiheVorholenFehlerHoechstens: nach so vielen Fehlern hintereinander
// hört ein Lauf auf (kein Internet, Schlüssel falsch) — der nächste Start
// oder Metadaten-Lauf versucht es wieder.
const reiheVorholenFehlerHoechstens = 3

// ReihenEinzelnVorholen holt im Hintergrund, was TMDb über die Sammlungen
// der TMDb-Reihen mit genau einem vorhandenen Film weiss, wenn es dazu
// keinen frischen Zwischenspeicher gibt — eine Sammlung nach der anderen,
// mit Pause dazwischen. Ohne das erschiene so eine Reihe nie: Der
// Zwischenspeicher entstand bisher erst beim Öffnen der Reihe.
//
// Davor leitet es die Sammlungen der NFO- und Emby-Reihen ohne eigene
// Kennung her (sammlungenNachholenLauf, reihe_sammlung.go).
//
// Läuft nur, wenn es angestossen wird (beim Start, nach den Metadaten),
// nie in Abständen — im Leerlauf sollen die Platten schlafen. Kommt ein
// Anstoss, während es läuft, läuft es danach noch einmal.
func (s *Server) ReihenEinzelnVorholen(ctx context.Context) {
	v := &s.reihenVorholen
	v.nochmal.Store(true)
	if !v.laeuft.CompareAndSwap(false, true) {
		return
	}
	s.begleitetMit(ctx, func(ctx context.Context) {
		defer v.laeuft.Store(false)
		for v.nochmal.Swap(false) && ctx.Err() == nil {
			// Erst die Sammlungen der NFO- und Emby-Reihen herleiten
			// (reihe_sammlung.go), dann deren Teile holen.
			s.sammlungenNachholenLauf(ctx)
			s.reihenEinzelnVorholenLauf(ctx)
		}
		v.gelaufen.Add(1)
	})
}

// reiheVorholenKandidaten: die Sammlungen, die vorab zu holen sind — die
// der Reihen mit einem Film ohne frischen Zwischenspeicher, und die der
// NFO- und Emby-Reihen, für die es noch gar keinen gibt (etwa weil die
// Sammlung eben erst hergeleitet wurde, reihe_sammlung.go). Veraltete
// Zwischenspeicher mehrerer Filme frischt das Öffnen der Reihe auf.
func (s *Server) reiheVorholenKandidaten(ctx context.Context, sprache string) ([]string, error) {
	alle, err := s.st.Reihen(ctx, false)
	if err != nil {
		return nil, err
	}
	koepfe, err := s.st.ReihenTMDbKoepfe(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	gesehen := map[string]bool{}
	for i := range alle {
		x := &alle[i]
		sammlung := x.TMDbSammlung()
		if sammlung == "" || gesehen[sammlung] {
			continue
		}
		k, da := koepfe[sammlung]
		eigen := x.Source == "nfo" || x.Source == "emby"
		// Eine NFO- oder Emby-Reihe zeigt den Namen der Sammlung, sobald er
		// bekannt ist (store/reihen_gruppen.go) — darum auch holen, wenn ein
		// älterer Zwischenspeicher ihn noch nicht hat.
		ohneName := eigen && da && !k.MitName
		if da && k.Sprache == sprache && time.Since(k.Geholt) < reiheTMDbAlter && !ohneName {
			gesehen[sammlung] = true
			continue
		}
		if len(x.ItemIDs) != 1 && !(eigen && !da) && !ohneName {
			continue
		}
		gesehen[sammlung] = true
		out = append(out, sammlung)
	}
	return out, nil
}

func (s *Server) reihenEinzelnVorholenLauf(ctx context.Context) {
	if s.meta == nil || !s.meta.Ready() {
		return
	}
	sprache := s.meta.MetaSprache()
	kandidaten, err := s.reiheVorholenKandidaten(ctx, sprache)
	if err != nil || len(kandidaten) == 0 {
		return
	}
	geholt, fehler := 0, 0
	defer func() {
		if geholt > 0 {
			// Einmal am Ende, nicht bei jeder Sammlung: Die Liste der
			// Reihen rechnet neu und zeigt die neu sichtbaren Reihen.
			s.antworten.vergessen("/api/v1/collections")
			s.log.Info("filmreihen mit einem film", "sammlungen bei tmdb geholt", geholt)
		}
	}()
	for i, id := range kandidaten {
		if ctx.Err() != nil {
			return
		}
		if i > 0 && !warten(ctx, reiheVorholenPause) {
			return
		}
		fertig := s.reiheTeileHolenMit(id, sprache, false)
		if fertig == nil {
			continue // nach einem Fehler vor Kurzem: diesmal nicht
		}
		select {
		case <-fertig:
		case <-ctx.Done():
			return
		}
		if s.reiheHolenFehlgeschlagen(id) {
			if fehler++; fehler >= reiheVorholenFehlerHoechstens {
				s.log.Warn("filmreihen mit einem film: tmdb antwortet nicht, später wieder",
					"offen", len(kandidaten)-i-1)
				return
			}
			if !warten(ctx, reiheVorholenFehlerPause) {
				return
			}
			continue
		}
		fehler = 0
		geholt++
	}
}

// warten: d lang, oder bis ctx endet (dann false).
func warten(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// reiheHolenFehlgeschlagen: ging das letzte Holen dieser Sammlung schief?
func (s *Server) reiheHolenFehlgeschlagen(tmdbID string) bool {
	h := &s.reihenTMDb
	h.mu.Lock()
	defer h.mu.Unlock()
	_, da := h.fehler[tmdbID]
	return da
}
