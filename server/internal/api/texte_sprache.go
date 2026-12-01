// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package api

// Beschreibungen in der eingestellten Sprache nachholen.
//
// Neue Titel bekommen ihre Beschreibung schon beim Zuordnen nach der
// Sprachkette (meta/sprachkette.go). Was vorher in die Mediathek kam,
// hat oft eine englische oder gar keine — TMDb hatte für „de-CH" nichts,
// oder die NFO aus Emby war englisch. Dieser Lauf sucht solche Titel
// (leer, oder laut Spracherkennung sicher fremd) und holt sie nach:
// einer nach dem anderen, mit Pausen, durch die Bremse von TMDb, unter
// der Arbeitssperre in kleinen Häppchen. Von Hand bearbeitete
// Beschreibungen bleiben (gesperrt).
//
// Er läuft nur, wenn er angestossen wird — beim Start und nach einem
// Metadaten-Lauf, nach dem Eintragen eines Übersetzungsdienstes —, nie in
// Abständen im Leerlauf. Was nachgeschaut wurde, merkt sich die
// Datenbank (text_versucht) für textNochmalNach; so fragt nicht jeder
// Start wieder nach Titeln, für die TMDb nichts Passendes hat.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bobcine/internal/meta"
	"bobcine/internal/store"
)

// texteNachholen: läuft der Lauf gerade, soll er danach noch einmal
// laufen, wie weit ist er? Der Nullwert ist bereit.
type texteNachholen struct {
	laeuft   atomic.Bool
	nochmal  atomic.Bool
	gelaufen atomic.Int64 // abgeschlossene Läufe (für Tests)

	mu     sync.Mutex
	gesamt int
	fertig int
}

// TexteStand: für die Verwaltung (Datenquellen).
type TexteStand struct {
	Laeuft bool `json:"laeuft"`
	Gesamt int  `json:"gesamt"`
	Fertig int  `json:"fertig"`
}

func (t *texteNachholen) stand() TexteStand {
	t.mu.Lock()
	defer t.mu.Unlock()
	return TexteStand{Laeuft: t.laeuft.Load(), Gesamt: t.gesamt, Fertig: t.fertig}
}

func (t *texteNachholen) setze(gesamt, fertig int) {
	t.mu.Lock()
	t.gesamt, t.fertig = gesamt, fertig
	t.mu.Unlock()
}

var (
	// textePause: Luft nach jedem Titel. Folgen derselben Staffel kosten
	// keine Anfrage (Staffel-Speicher); TMDb bremst ausserdem selbst.
	textePause = 150 * time.Millisecond
	// texteHaeppchen: so viele Titel je Arbeitssperre, dann kurz Luft für
	// Durchläufe und die Bedienung.
	texteHaeppchen = 25
	// texteFehlerPause: nach einem Fehler von TMDb so lange warten.
	texteFehlerPause = 30 * time.Second
	// textNochmalNach: so lange gilt „nachgeschaut, nichts Besseres".
	textNochmalNach = 30 * 24 * time.Hour
)

// texteFehlerHoechstens: nach so vielen Fehlern hintereinander hört der
// Lauf auf (kein Internet, Schlüssel falsch); beim Übersetzungsdienst
// wird er für diesen Lauf abgeschaltet.
const texteFehlerHoechstens = 3

// einstellungReihenTexte: wann für welche Reihe zuletzt nachgeschaut
// wurde (Reihen sind keine Titel und haben keine Zeile in text_versucht).
const einstellungReihenTexte = "meta.reihen_text_versucht"

// TexteSpracheNachholen stösst den Lauf an. Läuft er schon, läuft er
// danach noch einmal.
func (s *Server) TexteSpracheNachholen(ctx context.Context) {
	t := &s.texte
	t.nochmal.Store(true)
	if !t.laeuft.CompareAndSwap(false, true) {
		return
	}
	s.begleitetMit(ctx, func(ctx context.Context) {
		defer t.laeuft.Store(false)
		for t.nochmal.Swap(false) && ctx.Err() == nil {
			s.texteLauf(ctx)
		}
		t.gelaufen.Add(1)
	})
}

func (s *Server) texteLauf(ctx context.Context) {
	if s.meta == nil || !s.meta.Ready() {
		return
	}
	res := s.meta
	ziel := res.MetaSprache()
	alle, err := s.st.TexteZumPruefen(ctx, ziel, time.Now().Add(-textNochmalNach))
	if err != nil {
		return
	}
	var offen []store.TextKandidat
	for _, k := range alle {
		if res.TextBraucht(k.Overview) {
			offen = append(offen, k)
		}
	}
	ue := meta.UebersetzerAus(ctx, s.st)
	defer s.texte.setze(0, 0)
	if len(offen) > 0 {
		s.st.Log(ctx, "info", "metadaten", fmt.Sprintf(
			"Beschreibungen: %d Titel ohne Text oder in anderer Sprache als %s — werden nachgeholt", len(offen), ziel))
	}
	geaendert, uebersetzt, fehler, dienstFehler := 0, 0, 0, 0
	for i := 0; i < len(offen) && ctx.Err() == nil; {
		ende := min(i+texteHaeppchen, len(offen))
		abbruch, pause := false, false
		s.Nacheinander(ctx, func(ctx context.Context) {
			for ; i < ende && ctx.Err() == nil; i++ {
				store.HintergrundWarten(ctx)
				s.texte.setze(len(offen), i)
				e := res.TextNachholen(ctx, offen[i], ue)
				if e.Fehler != nil && !e.DienstFehler {
					i++ // dieser Titel bleibt offen, der nächste Lauf versucht ihn wieder
					if fehler++; fehler >= texteFehlerHoechstens {
						s.st.Log(ctx, "warn", "metadaten", fmt.Sprintf(
							"Beschreibungen: TMDb antwortet nicht (%v) — der nächste Lauf versucht es wieder", e.Fehler))
						abbruch = true
					}
					// Die Pause ausserhalb der Arbeitssperre.
					pause = true
					return
				}
				fehler = 0
				if e.DienstFehler {
					if dienstFehler++; dienstFehler >= texteFehlerHoechstens && ue != nil {
						s.st.Log(ctx, "warn", "metadaten", fmt.Sprintf(
							"Beschreibungen: Der Übersetzungsdienst scheitert (%v) — für diesen Lauf ausgeschaltet", e.Fehler))
						ue = nil
					}
				} else {
					dienstFehler = 0
				}
				_ = s.st.TextVersucht(ctx, offen[i].ID, ziel)
				if e.Geaendert {
					geaendert++
					if e.Uebersetzt {
						uebersetzt++
					}
				}
				warten(ctx, textePause)
			}
		})
		if abbruch {
			break
		}
		if pause {
			warten(ctx, texteFehlerPause)
		} else {
			warten(ctx, haeppchenPause)
		}
	}
	reihen := s.reihenTexteNachholen(ctx, res)
	if geaendert+reihen > 0 {
		s.st.Log(ctx, "info", "metadaten", fmt.Sprintf(
			"Beschreibungen: %d Titel und %d Reihen in der eingestellten Sprache nachgeholt, davon %d maschinell übersetzt",
			geaendert, reihen, uebersetzt))
	}
}

// reihenTexteNachholen: die Beschreibungen der TMDb-Reihen. Gibt zurück,
// wie viele sich geändert haben.
func (s *Server) reihenTexteNachholen(ctx context.Context, res *meta.Resolver) int {
	reihen, err := s.st.TMDbReihenTexte(ctx)
	if err != nil {
		return 0
	}
	versucht := map[string]int64{}
	_ = json.Unmarshal([]byte(s.st.Setting(ctx, einstellungReihenTexte, "{}")), &versucht)
	ziel := res.MetaSprache()
	geaendert, gefragt := 0, false
	for _, x := range reihen {
		if ctx.Err() != nil {
			break
		}
		schluessel := ziel + "/" + x.ID
		if tag, da := versucht[schluessel]; da && time.Since(time.Unix(tag, 0)) < textNochmalNach {
			continue
		}
		if !res.TextBraucht(x.Overview) {
			continue
		}
		store.HintergrundWarten(ctx)
		ok, err := res.ReiheTextNachholen(ctx, x)
		if err != nil {
			continue
		}
		gefragt = true
		versucht[schluessel] = time.Now().Unix()
		if ok {
			geaendert++
		}
		warten(ctx, textePause)
	}
	if gefragt {
		for k, tag := range versucht {
			if time.Since(time.Unix(tag, 0)) >= textNochmalNach {
				delete(versucht, k)
			}
		}
		b, _ := json.Marshal(versucht)
		_ = s.st.SetSetting(context.WithoutCancel(ctx), einstellungReihenTexte, string(b))
	}
	if geaendert > 0 {
		s.antworten.vergessen("/api/v1/collections")
	}
	return geaendert
}

// ---------------------------------------------------------- Übersetzungsdienst

// uebersetzenEingabe: die Einstellungen der maschinellen Übersetzung, wie
// sie die Verwaltung (Datenquellen) schickt. nil heisst: nicht angefasst.
// Schlüssel gehen nie wieder heraus — nur, ob einer hinterlegt ist.
type uebersetzenEingabe struct {
	Dienst   *string `json:"dienst"` // "" (aus) | deepl | libretranslate
	DeepLKey *string `json:"deeplKey"`
	LibreURL *string `json:"libreUrl"`
	LibreKey *string `json:"libreKey"`
}

// uebersetzenStand: was die Verwaltung über den Übersetzungsdienst zeigt.
func (s *Server) uebersetzenStand(ctx context.Context) map[string]any {
	return map[string]any{
		"dienst":          s.st.Setting(ctx, meta.EinstellungUebersetzen, ""),
		"deeplHinterlegt": s.st.Setting(ctx, meta.EinstellungDeepLSchluessel, "") != "",
		"libreUrl":        s.st.Setting(ctx, meta.EinstellungLibreAdresse, ""),
		"libreHinterlegt": s.st.Setting(ctx, meta.EinstellungLibreSchluessel, "") != "",
		"bereit":          meta.UebersetzerAus(ctx, s.st) != nil,
	}
}

// uebersetzenPruefen: false (und die Antwort geschrieben), wenn die
// Eingabe nicht taugt.
func uebersetzenPruefen(w http.ResponseWriter, in *uebersetzenEingabe) bool {
	if in == nil {
		return true
	}
	if in.Dienst != nil {
		switch *in.Dienst {
		case "", "deepl", "libretranslate":
		default:
			fail(w, http.StatusBadRequest, "Unbekannter Übersetzungsdienst.")
			return false
		}
	}
	if in.LibreURL != nil && strings.TrimSpace(*in.LibreURL) != "" && !meta.LibreAdresseGueltig(*in.LibreURL) {
		fail(w, http.StatusBadRequest, "Die Adresse von LibreTranslate muss mit http:// oder https:// beginnen.")
		return false
	}
	return true
}

// uebersetzenSetzen speichert die Einstellungen; gibt zurück, ob sich
// etwas geändert hat.
func (s *Server) uebersetzenSetzen(ctx context.Context, in *uebersetzenEingabe) bool {
	if in == nil {
		return false
	}
	geaendert := false
	set := func(key string, v *string) {
		if v == nil {
			return
		}
		neu := strings.TrimSpace(*v)
		if s.st.Setting(ctx, key, "") != neu {
			_ = s.st.SetSetting(ctx, key, neu)
			geaendert = true
		}
	}
	set(meta.EinstellungUebersetzen, in.Dienst)
	set(meta.EinstellungDeepLSchluessel, in.DeepLKey)
	set(meta.EinstellungLibreAdresse, in.LibreURL)
	set(meta.EinstellungLibreSchluessel, in.LibreKey)
	return geaendert
}
