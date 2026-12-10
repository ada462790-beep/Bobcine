// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Die Bremse gegen Durchprobieren — für PIN und Passwort der Profile, die
// Verwaltungssperre, Einladungen und Codes.
//
// Ein vierstelliger PIN hat 10 000 Möglichkeiten. Mit 0,4 Sekunden
// Wartezeit je Versuch wäre er in gut einer Stunde durchprobiert, mit
// vielen gleichzeitigen Anfragen in Minuten. Darum:
//
//   - Je Schlüssel (ein Profil, ein Absender) läuft immer nur ein Versuch
//     gleichzeitig. Parallele Anfragen warten nicht, sie werden abgewiesen.
//   - Nach drei Fehlversuchen wächst die Pause: 30 Sekunden, 1, 2, 4 …
//     Minuten, höchstens eine Stunde. Ein Treffer setzt alles zurück.
//
// Das reicht, damit ein vierstelliger PIN Jahre statt Minuten hält, und
// wer sich einmal vertippt, merkt davon nichts.

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

type bremse struct {
	mu   sync.Mutex
	nach map[string]*bremsStand
	// aussen: Zeitpunkte der Fehlversuche von unterwegs je gemeinsamer
	// Obergrenze (Schlüssel mit „aussen:", etwa bremseAussen).
	aussen map[string][]time.Time
	// unterwegsFehl: Fehlversuche von unterwegs je Profil (Schlüssel mit
	// „:unterwegs") in den letzten 24 Stunden — für unterwegsTagesGrenze.
	unterwegsFehl map[string][]time.Time
	// melden bekommt jeden Moment, in dem die Bremse greift (siehe
	// bremsMeldung) — ausserhalb von mu. Darf nil sein.
	melden func(bremsMeldung)
}

// bremsMeldung: Die Bremse greift — ein Profil oder Absender wird nach
// wiederholten Fehlversuchen pausiert, ein Profil geht von unterwegs nur
// noch zu Hause auf, oder die gemeinsame Obergrenze von unterwegs ist voll.
// Gemeldet wird je Ereignis einmal (beim Übergang), nicht bei jedem
// weiteren abgewiesenen Versuch, damit Durchprobieren das Protokoll nicht
// flutet.
type bremsMeldung struct {
	art        string // pause | nur_zu_hause | obergrenze
	schluessel string
	fehl       int
	pause      time.Duration
}

// Von unterwegs kommen alle über den Vermittler (oder einen Reverse-Proxy)
// mit derselben Adresse an. Ein Zähler je Absender wäre dort einer für
// alle: Drei Fehlversuche eines Fremden sperrten jede Anmeldung von
// unterwegs, mit wachsender Pause bis zu einer Stunde. Darum gilt von
// unterwegs statt des Absenders nur eine grosszügige gemeinsame
// Obergrenze für Fehlversuche (gegen Durchprobieren über viele Namen
// hinweg und gegen Rechenlast); gebremst wird sonst je Profil
// (profilBremse) bzw. je Konto. Erfolge zählen nicht und setzen nichts
// zurück; eine laufende Anfrage reserviert hier nichts.
//
// Die Obergrenze ist kein Werkzeug zum Aussperren: Ist sie voll, weist
// sie nur Versuche ab, bei denen kein bekanntes Profil und kein Konto
// mitgebremst wird (unbekannte Profilnamen — die ohnehin nie passen).
// Bekannte Profile laufen weiter über ihre eigene Bremse.
const (
	bremseAussen          = "aussen:alle"
	bremseAussenEinladung = "aussen:einladung"
	aussenFenster         = 10 * time.Minute
	aussenFehlJeFenst     = 300
)

// Von unterwegs höchstens so viele Fehlversuche je Profil in 24 Stunden.
// Danach lässt sich das Profil nur noch zu Hause anmelden — wer über viele
// Profile hinweg PINs rät, kommt so je Profil nicht weit, und die
// wachsende Pause allein liesse über Tage hinweg doch einige hundert
// Versuche zu. Zu Hause gilt weiter nur die Bremse für zu Hause.
const (
	unterwegsTagesGrenze = 10
	unterwegsTag         = 24 * time.Hour
)

// nurZuHauseText: die Meldung, wenn ein Profil nach zu vielen
// Fehlversuchen von unterwegs nur noch zu Hause aufgeht.
const nurZuHauseText = "Zu viele falsche Versuche von unterwegs – dieses Profil lässt sich für bis zu 24 Stunden nur noch zu Hause anmelden."

// Warum ein Versuch abgewiesen wurde.
type bremsGrund int

const (
	bremsFrei       bremsGrund = iota
	bremsPause                 // eigene Pause oder es läuft schon ein Versuch
	bremsObergrenze            // gemeinsame Obergrenze von unterwegs voll
	bremsNurZuHause            // zu viele Fehlversuche von unterwegs in 24 h
)

type bremsStand struct {
	fehl    int
	bis     time.Time
	laeuft  bool
	zuletzt time.Time
}

// pinPruefPlaetze: so viele PIN-Prüfungen beim Anmelden laufen höchstens
// gleichzeitig (handlers.go, login).
var pinPruefPlaetze = make(chan struct{}, 4)

func neueBremse() *bremse {
	return &bremse{nach: map[string]*bremsStand{}, aussen: map[string][]time.Time{},
		unterwegsFehl: map[string][]time.Time{}}
}

func istObergrenze(k string) bool { return strings.HasPrefix(k, "aussen:") }

// bekannterSchluessel: ein Schlüssel für ein bestimmtes Profil oder Konto
// (nicht die gemeinsame Obergrenze, nicht ein unbekannter Profilname).
func bekannterSchluessel(k string) bool {
	return k != "" && !istObergrenze(k) && !strings.HasPrefix(k, "profil:?")
}

func istUnterwegsProfil(k string) bool {
	return strings.HasPrefix(k, "profil:") && strings.HasSuffix(k, ":unterwegs")
}

// pause ist die Wartezeit nach n Fehlversuchen.
func pause(n int) time.Duration {
	if n < 3 {
		return 0
	}
	d := 30 * time.Second << (n - 3)
	if d > time.Hour || d <= 0 {
		return time.Hour
	}
	return d
}

// anfangen reserviert einen Versuch für alle Schlüssel. Geht es nicht,
// kommt zurück, wie lange noch zu warten ist (0 = gerade läuft schon einer).
func (b *bremse) anfangen(schluessel ...string) (bool, time.Duration) {
	grund, warte := b.versuchen(schluessel...)
	return grund == bremsFrei, warte
}

// versuchen ist anfangen mit Grund der Abweisung.
func (b *bremse) versuchen(schluessel ...string) (bremsGrund, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	jetzt := time.Now()
	b.aufraeumen(jetzt)
	bekannt := false
	for _, k := range schluessel {
		if bekannterSchluessel(k) {
			bekannt = true
		}
	}
	for _, k := range schluessel {
		if istUnterwegsProfil(k) {
			if fehl := b.tagesFehl(k, jetzt); len(fehl) >= unterwegsTagesGrenze {
				return bremsNurZuHause, fehl[len(fehl)-unterwegsTagesGrenze].Add(unterwegsTag).Sub(jetzt)
			}
		}
	}
	for _, k := range schluessel {
		if istObergrenze(k) {
			if bekannt {
				continue
			}
			if voll, warte := b.aussenVoll(k, jetzt); voll {
				return bremsObergrenze, warte
			}
			continue
		}
		st := b.nach[k]
		if st == nil {
			continue
		}
		if st.laeuft {
			return bremsPause, time.Second
		}
		if jetzt.Before(st.bis) {
			return bremsPause, st.bis.Sub(jetzt)
		}
	}
	for _, k := range schluessel {
		if istObergrenze(k) || k == "" {
			continue
		}
		st := b.nach[k]
		if st == nil {
			st = &bremsStand{}
			b.nach[k] = st
		}
		st.laeuft, st.zuletzt = true, jetzt
	}
	return bremsFrei, 0
}

// beenden gibt die Versuche frei und zählt einen Fehlversuch oder setzt
// zurück. Die Zähler von unterwegs (Obergrenze, 24 Stunden je Profil)
// setzt ein Erfolg nicht zurück.
// freigeben beendet einen reservierten Versuch, ohne ihn zu zählen —
// weder als Fehlversuch noch als Erfolg (etwa wenn er gar nicht geprüft
// wurde).
func (b *bremse) freigeben(schluessel ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, k := range schluessel {
		if st := b.nach[k]; st != nil {
			st.laeuft = false
		}
	}
}

func (b *bremse) beenden(erfolg bool, schluessel ...string) {
	var meldungen []bremsMeldung
	b.mu.Lock()
	jetzt := time.Now()
	for _, k := range schluessel {
		if istObergrenze(k) {
			if !erfolg {
				b.aussenVoll(k, jetzt) // räumt das Fenster auf
				b.aussen[k] = append(b.aussen[k], jetzt)
				if len(b.aussen[k]) == aussenFehlJeFenst {
					meldungen = append(meldungen, bremsMeldung{art: "obergrenze", schluessel: k, fehl: aussenFehlJeFenst})
				}
			}
			continue
		}
		if !erfolg && istUnterwegsProfil(k) {
			b.unterwegsFehl[k] = append(b.tagesFehl(k, jetzt), jetzt)
			if len(b.unterwegsFehl[k]) == unterwegsTagesGrenze {
				meldungen = append(meldungen, bremsMeldung{art: "nur_zu_hause", schluessel: k, fehl: unterwegsTagesGrenze})
			}
		}
		st := b.nach[k]
		if st == nil {
			continue
		}
		st.laeuft, st.zuletzt = false, jetzt
		if erfolg {
			delete(b.nach, k)
			continue
		}
		st.fehl++
		st.bis = jetzt.Add(pause(st.fehl))
		// Beim ersten Mal, wenn eine Pause greift, und danach, wenn sie die
		// Stunde erreicht — nicht bei jeder Verdopplung dazwischen.
		if p := pause(st.fehl); p > 0 && (st.fehl == 3 || (p == time.Hour && pause(st.fehl-1) < time.Hour)) {
			meldungen = append(meldungen, bremsMeldung{art: "pause", schluessel: k, fehl: st.fehl, pause: p})
		}
	}
	melden := b.melden
	b.mu.Unlock()
	if melden != nil {
		for _, m := range meldungen {
			melden(m)
		}
	}
}

// tagesFehl (unter b.mu): die Fehlversuche von unterwegs für ein Profil
// in den letzten 24 Stunden; ältere werden dabei vergessen.
func (b *bremse) tagesFehl(k string, jetzt time.Time) []time.Time {
	alt := b.unterwegsFehl[k]
	frisch := alt[:0]
	for _, t := range alt {
		if jetzt.Sub(t) < unterwegsTag {
			frisch = append(frisch, t)
		}
	}
	if len(frisch) == 0 {
		delete(b.unterwegsFehl, k)
		return nil
	}
	b.unterwegsFehl[k] = frisch
	return frisch
}

// aussenVoll (unter b.mu): Ist die gemeinsame Obergrenze k erreicht? Wenn
// ja, wie lange noch, bis der älteste Fehlversuch aus dem Fenster fällt.
func (b *bremse) aussenVoll(k string, jetzt time.Time) (bool, time.Duration) {
	alt := b.aussen[k]
	frisch := alt[:0]
	for _, t := range alt {
		if jetzt.Sub(t) < aussenFenster {
			frisch = append(frisch, t)
		}
	}
	b.aussen[k] = frisch
	if len(frisch) < aussenFehlJeFenst {
		return false, 0
	}
	return true, frisch[len(frisch)-aussenFehlJeFenst].Add(aussenFenster).Sub(jetzt)
}

// aufraeumen vergisst Schlüssel, die seit einem Tag ruhig sind.
func (b *bremse) aufraeumen(jetzt time.Time) {
	if len(b.nach) >= 1000 {
		for k, st := range b.nach {
			if !st.laeuft && jetzt.Sub(st.zuletzt) > 24*time.Hour {
				delete(b.nach, k)
			}
		}
	}
	// Harte Grenze: Wer mit immer neuen erfundenen Namen probiert, füllte
	// sonst den Speicher. Unbekannte Namen (profil:?…) ohne Pause gehen
	// zuerst; bekannte Profile behalten ihren Zähler.
	if len(b.nach) >= 10000 {
		for k, st := range b.nach {
			if !st.laeuft && strings.HasPrefix(k, "profil:?") && !jetzt.Before(st.bis) {
				delete(b.nach, k)
			}
		}
	}
	if len(b.unterwegsFehl) >= 1000 {
		for k := range b.unterwegsFehl {
			b.tagesFehl(k, jetzt)
		}
	}
}

// wartetext sagt, wie lange es noch dauert, in Worten.
// Schon übersetzt, in der Sprache der Antwort w.
func wartetext(w http.ResponseWriter, d time.Duration) string {
	switch {
	case d <= 2*time.Second:
		return tr(w, "gerade läuft schon ein Versuch — kurz warten")
	case d < time.Minute:
		return tr(w, "zu viele Versuche — bitte {n} Sekunden warten", "n", itoaDauer(int(d.Seconds()+0.5)))
	default:
		return tr(w, "zu viele Versuche — bitte {n} Minuten warten", "n", itoaDauer(int(d.Minutes()+0.5)))
	}
}

func itoaDauer(n int) string {
	if n < 1 {
		n = 1
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
