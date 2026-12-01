// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package meta

// Die Sprachkette: Beschreibungen in der eingestellten Sprache, auch
// wenn TMDb sie für genau diese Region nicht hat.
//
// TMDb führt Übersetzungen je Sprache *und* Region. Für „de-CH" gibt es
// fast keine eigenen Texte; fragt Bobcine mit language=de-CH, kommt die
// Beschreibung leer zurück und der Titel als Standardtitel (meist der
// englische) — obwohl eine deutsche Fassung unter „de-DE" bereitliegt.
// Leer heisst dann in der Mediathek: Es steht die englische Beschreibung
// aus der NFO da, oder gar keine.
//
// Die Kette je Text:
//
//  1. was TMDb für die eingestellte Sprache und Region liefert,
//  2. dieselbe Sprache aus einer anderen Region (de-DE, de-AT …),
//  3. erst dann Englisch, dann die Originalsprache.
//
// Die Übersetzungen kommen mit append_to_response=translations in
// derselben Anfrage — keine zusätzliche Abfrage für Filme, Serien und
// Folgen. Nur Staffeln (alle Folgen auf einmal) und Reihen fragen, wenn
// etwas fehlt, ein weiteres Mal (staffel_speicher.go, Reihe).

import (
	"regexp"
	"sort"
	"strings"
)

// tmdbUebersetzung: ein Eintrag aus „translations" von TMDb. Filme und
// Reihen nennen den Titel „title", Serien, Staffeln und Folgen „name",
// Personen haben „biography".
type tmdbUebersetzung struct {
	Land    string `json:"iso_3166_1"`
	Sprache string `json:"iso_639_1"`
	Daten   struct {
		Title     string `json:"title"`
		Name      string `json:"name"`
		Overview  string `json:"overview"`
		Biography string `json:"biography"`
	} `json:"data"`
}

// tmdbUebersetzungen: so kommt „translations" an — als eigenes Feld
// einer Antwort (append_to_response) oder als ganze Antwort von
// /…/translations.
type tmdbUebersetzungen struct {
	Translations []tmdbUebersetzung `json:"translations"`
}

func (u tmdbUebersetzung) tag() string {
	if u.Land == "" {
		return strings.ToLower(u.Sprache)
	}
	return strings.ToLower(u.Sprache) + "-" + strings.ToUpper(u.Land)
}

func uebersetzungTitel(u tmdbUebersetzung) string {
	if t := strings.TrimSpace(u.Daten.Title); t != "" {
		return t
	}
	return strings.TrimSpace(u.Daten.Name)
}

func uebersetzungInhalt(u tmdbUebersetzung) string { return strings.TrimSpace(u.Daten.Overview) }
func uebersetzungBio(u tmdbUebersetzung) string    { return strings.TrimSpace(u.Daten.Biography) }

// sprachTeile: „de-CH" → „de", „CH"; „de" → „de", "".
func sprachTeile(tag string) (sprache, region string) {
	tag = strings.TrimSpace(tag)
	if i := strings.IndexAny(tag, "-_"); i > 0 {
		return strings.ToLower(tag[:i]), strings.ToUpper(tag[i+1:])
	}
	return strings.ToLower(tag), ""
}

// regionenVorrang: in welcher Reihenfolge die Regionen einer Sprache
// einspringen. Deutsch aus Deutschland ist bei TMDb am vollständigsten,
// dann Österreich; die Schweiz kommt selten vor.
var regionenVorrang = map[string][]string{
	"de": {"DE", "AT", "CH"},
	"en": {"US", "GB", "CA", "AU", "IE", "NZ"},
	"fr": {"FR", "CA", "BE", "CH"},
	"it": {"IT", "CH"},
	"es": {"ES", "MX", "AR"},
	"pt": {"PT", "BR"},
	"nl": {"NL", "BE"},
}

// NachbarSprachen: dieselbe Sprache in den anderen üblichen Regionen, in
// der Reihenfolge, in der sie einspringen. „de-CH" → de-DE, de-AT.
func NachbarSprachen(ziel string) []string {
	sp, reg := sprachTeile(ziel)
	var out []string
	for _, r := range regionenVorrang[sp] {
		if r != reg {
			out = append(out, sp+"-"+r)
		}
	}
	return out
}

// regionRang: je kleiner, desto eher springt die Region ein.
func regionRang(sprache, region string) int {
	for i, r := range regionenVorrang[sprache] {
		if r == region {
			return i
		}
	}
	return 100
}

// ausKette sucht in den Übersetzungen den ersten Text in der Sprache von
// ziel: erst genau diese Region, dann die anderen nach regionenVorrang,
// dann jede weitere Region derselben Sprache. tag sagt, woher er kam.
func ausKette(ziel string, liste []tmdbUebersetzung, feld func(tmdbUebersetzung) string) (text, tag string) {
	sp, reg := sprachTeile(ziel)
	var passend []tmdbUebersetzung
	for _, u := range liste {
		if strings.EqualFold(u.Sprache, sp) && feld(u) != "" {
			passend = append(passend, u)
		}
	}
	if len(passend) == 0 {
		return "", ""
	}
	sort.SliceStable(passend, func(a, b int) bool {
		la, lb := strings.ToUpper(passend[a].Land), strings.ToUpper(passend[b].Land)
		if (la == reg) != (lb == reg) {
			return la == reg
		}
		ra, rb := regionRang(sp, la), regionRang(sp, lb)
		if ra != rb {
			return ra < rb
		}
		return la < lb
	})
	return feld(passend[0]), passend[0].tag()
}

// inhaltWaehlen ist die Sprachkette für einen Text (Beschreibung,
// Biografie). primaer ist, was TMDb für ziel geliefert hat; orig die
// Originalsprache des Eintrags („ja"). fremd: Der Text ist nicht in der
// Sprache von ziel — es gab keinen.
func inhaltWaehlen(ziel, primaer, orig string, liste []tmdbUebersetzung,
	feld func(tmdbUebersetzung) string) (text, tag string, fremd bool) {
	if p := strings.TrimSpace(primaer); p != "" {
		return p, ziel, false
	}
	if t, tg := ausKette(ziel, liste, feld); t != "" {
		return t, tg, false
	}
	// Nichts in der eigenen Sprache: erst Englisch, dann die
	// Originalsprache. Besser ein fremder Text (und, wenn eingeschaltet,
	// seine Übersetzung) als gar keiner.
	sp, _ := sprachTeile(ziel)
	for _, ersatz := range []string{"en-US", orig} {
		esp, _ := sprachTeile(ersatz)
		if esp == "" || esp == sp {
			continue
		}
		if t, tg := ausKette(ersatz, liste, feld); t != "" {
			return t, tg, true
		}
	}
	return "", "", false
}

// titelWaehlen: der Titel in der Sprache von ziel. Hat TMDb für genau
// diese Region einen Titel, gilt der von TMDb gelieferte (primaer).
// Sonst springt dieselbe Sprache aus einer anderen Region ein — TMDb gibt
// bei fehlender Übersetzung den Standardtitel zurück, und der ist meist
// englisch („Spirited Away" statt „Chihiros Reise ins Zauberland"). Eine
// fremde Sprache ersetzt den Titel nie.
func titelWaehlen(ziel, primaer string, liste []tmdbUebersetzung) string {
	sp, reg := sprachTeile(ziel)
	for _, u := range liste {
		if strings.EqualFold(u.Sprache, sp) && strings.EqualFold(u.Land, reg) && uebersetzungTitel(u) != "" {
			return primaer
		}
	}
	if primaer != "" && !generischerFolgenname(primaer) {
		// Hat die eigene Region keinen Eintrag, aber die Sprache gar
		// keinen eigenen Titel (etwa weil er dem Original gleicht), bleibt
		// der von TMDb gelieferte.
		if t, _ := ausKette(ziel, liste, uebersetzungTitel); t != "" {
			return t
		}
		return primaer
	}
	if t, _ := ausKette(ziel, liste, uebersetzungTitel); t != "" && !generischerFolgenname(t) {
		return t
	}
	return primaer
}

// reGenerischeFolge: der Platzhalter, den TMDb für eine Folge ohne Titel
// in dieser Sprache liefert („Episode 5", „Folge 5").
var reGenerischeFolge = regexp.MustCompile(`(?i)^\s*(episode|folge|épisode|episodio|episódio|aflevering|afl\.?|odcinek|avsnitt|jakso)\s*#?\s*\d+\s*$`)

// generischerFolgenname: ein Platzhalter statt eines echten Titels.
func generischerFolgenname(s string) bool { return reGenerischeFolge.MatchString(s) }
