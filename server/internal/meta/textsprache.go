// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package meta

// In welcher Sprache ist eine Beschreibung geschrieben?
//
// NFO-Dateien aus Emby (mit englischer Metadaten-Sprache) tragen eine
// englische <plot>; mit „NFO bevorzugen" stand dann Englisch in einer
// deutschen Mediathek. Um das zu merken, braucht es keinen fremden Dienst:
// Die häufigsten kurzen Wörter einer Sprache („der", „und", „nicht" —
// „the", „and", „with") verraten sie schon in zwei Sätzen zuverlässig.
//
// Vorsichtig bei kurzen Texten: Unter textMindestWoerter Wörtern, ohne
// genug Treffer oder ohne klaren Abstand zur zweitbesten Sprache heisst
// die Antwort „unsicher" — und unsicher ersetzt Bobcine nichts.

import (
	"strings"
	"unicode"
)

// textMindestWoerter: darunter gibt es kein sicheres Urteil.
const textMindestWoerter = 8

// stoppwoerter: häufige Funktionswörter je Sprache. Wörter, die in
// mehreren Sprachen gleich häufig sind („de", „la", „in"), zählen für
// jede davon; den Ausschlag geben die eindeutigen.
var stoppwoerter = map[string]map[string]bool{
	"de": wortMenge("der die das und ist nicht ein eine einen einem einer sich mit auf für von dem den des zu im als auch wird werden er sie es sein seine seiner ihr ihre ihren nach bei aus wie doch noch aber wenn dass daß nur um über vor ihm ihn hat haben kann durch zum zur war wieder immer schon muss gegen zwei neue jedoch dabei"),
	"en": wortMenge("the and is of to in a his her with for on that as by an are he she it they their from who when be has have was but not this must after into its one while what which him them two new however becomes find finds"),
	"fr": wortMenge("le la les et est un une des du de dans que qui pour sur avec il elle son sa ses au aux ne pas mais par se lui leur plus ce cette ont être sont deux"),
	"es": wortMenge("el la los las y es un una de del en que con por para su sus se al lo como pero más cuando él ella está son dos tras"),
	"it": wortMenge("il lo la gli le e è un una di del della che con per su suo sua nel nella non si al alla come ma dei delle sono due dopo"),
	"nl": wortMenge("de het een en is van dat die in met voor op zijn haar hij zij niet aan om naar ook maar wordt als bij door er nog twee"),
}

func wortMenge(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// TextSprache schätzt die Sprache eines Textes: „de", „en", „fr", „es",
// „it" oder „nl". sicher ist nur wahr, wenn der Text lang genug ist und
// eine Sprache klar vorne liegt.
func TextSprache(text string) (sprache string, sicher bool) {
	woerter := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && r != '\''
	})
	if len(woerter) < textMindestWoerter {
		return "", false
	}
	punkte := map[string]float64{}
	for _, w := range woerter {
		w = strings.Trim(w, "'")
		for sp, menge := range stoppwoerter {
			if menge[w] {
				punkte[sp]++
			}
		}
		// Umlaute und ß gibt es unter diesen Sprachen nur im Deutschen.
		if strings.ContainsAny(w, "äöüß") {
			punkte["de"] += 0.5
		}
	}
	beste, zweite := "", ""
	for _, sp := range []string{"de", "en", "fr", "es", "it", "nl"} {
		switch {
		case beste == "" || punkte[sp] > punkte[beste]:
			beste, zweite = sp, beste
		case zweite == "" || punkte[sp] > punkte[zweite]:
			zweite = sp
		}
	}
	b, z := punkte[beste], punkte[zweite]
	// Genug Treffer (absolut und als Anteil), und klar vor der nächsten.
	if b < 3 || b/float64(len(woerter)) < 0.12 || b < 1.5*z {
		return beste, false
	}
	return beste, true
}

// textFremd: Ist der Text sicher in einer anderen Sprache als ziel
// („de-CH")? Unsichere und leere Texte sind nicht fremd.
func textFremd(text, ziel string) bool {
	sp, sicher := TextSprache(text)
	zielSp, _ := sprachTeile(ziel)
	if !sicher || zielSp == "" {
		return false
	}
	if _, bekannt := stoppwoerter[zielSp]; !bekannt {
		// Eine Sprache, die die Schätzung nicht kennt: nichts behaupten.
		return false
	}
	return sp != zielSp
}

// TextFremd: wie textFremd, für andere Pakete.
func TextFremd(text, ziel string) bool { return textFremd(text, ziel) }
