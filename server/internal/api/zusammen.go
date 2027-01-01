// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Gemeinsam schauen: mehrere Profile schauen denselben Titel, jeder an
// seinem Gerät, und Abspielen, Pause und Spulen gelten für alle.
//
//  1. Wer gerade schaut, öffnet „Gemeinsam schauen" (POST /zusammen) und
//     bekommt einen Code aus sechs Ziffern — leicht abzutippen, auch mit
//     der Fernbedienung.
//  2. Andere geben ihn ein (POST /zusammen/beitreten). Beitreten darf nur,
//     wer den Titel auch selbst sehen darf: Bibliothek, Altersfreigabe,
//     Titel ohne Freigabe — wie überall sonst (visibleItem). Wer ihn nicht
//     sehen darf, hört dasselbe wie bei einem falschen Code, und der
//     Versuch zählt als Fehlversuch: Die Antwort verrät nicht, dass es
//     den Code gibt.
//  3. Alle verbinden sich mit einem Einmal-Ticket per WebSocket
//     (GET /zusammen/verbindung) und schicken sich darüber Abspielen,
//     Pause und Sprünge. Jeder darf steuern; die letzte Aktion, die beim
//     Server ankommt, gilt. Er stempelt sie mit seiner Uhr, und jedes
//     Gerät rechnet daraus, wo der Film jetzt sein müsste, und springt
//     nach, wenn es mehr als eine Sekunde daneben liegt.
//
//  4. Die Sitzung überdauert den Wechsel zum nächsten Titel: Wer die
//     nächste Folge startet (von Hand, „Nächste Folge" oder automatisch am
//     Ende), schickt „titel" mit der neuen Kennung, der Stelle und ob
//     angehalten. Der Server prüft für jedes Mitglied, ob es den neuen
//     Titel sehen darf (sichtbarFuer, wie beim Beitreten). Wer nicht darf,
//     bekommt „ende" mit dem Grund „kein_zugriff" und ist nicht mehr dabei;
//     alle anderen bekommen „titel", öffnen ihn und laufen synchron weiter.
//     Darf der Gastgeber den neuen Titel nicht sehen, bleibt die Sitzung
//     beim alten, und wer gewechselt hat, schaut allein weiter
//     („titel_abgelehnt").
//
// Was Bobcine darüber weiss, liegt nur im Arbeitsspeicher und ist weg,
// sobald die Sitzung endet: kein Protokolleintrag mit Titel, Code oder
// Namen, kein Verlauf. Den Fortschritt schreibt jedes Gerät selbst, wie
// bei jeder Wiedergabe, für sein eigenes Profil.
//
// Eine Sitzung endet, wenn der Gastgeber sie beendet oder eine Minute
// weg ist, wenn niemand mehr verbunden ist, nach vier Stunden ohne jede
// Aktion — und sofort für alle, wenn die Verwaltung die Funktion abschaltet.

import (
	"bobcine/internal/lizenz"
	"bobcine/internal/store"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// zusammenSchalter: die Einstellung der Verwaltung („1" an, „0" aus).
	zusammenSchalter = "zusammen.an"
	// Wie lange ein Code zum Beitreten taugt. Der Gastgeber kann ihn
	// erneuern; die Sitzung selbst läuft weiter.
	zusammenCodeGueltig = 15 * time.Minute
	// Ein Ticket für den WebSocket: einmal und nur kurz.
	zusammenTicketGueltig = time.Minute
	// So lange darf der Gastgeber weg sein (Netzwechsel, Lift), so lange
	// darf eine Sitzung ganz leer sein.
	zusammenGnadenfrist = time.Minute
	// Ohne jede Aktion endet eine Sitzung nach so langer Zeit.
	zusammenLeerlauf = 4 * time.Hour
	// So lange darf ein Gerät am WebSocket schweigen. Die Apps schicken
	// alle 25 Sekunden ein „ping".
	zusammenLesefrist = 75 * time.Second
	// Bremse: höchstens so viele falsche Codes je Konto und je Gerät in
	// zusammenFehlFenster.
	zusammenFehlGrenze  = 5
	zusammenFehlFenster = 15 * time.Minute
	// Mehr Teilnehmer nimmt eine Sitzung nicht auf.
	zusammenHoechstens = 16
	// So viele Verbindungen gleichzeitig je Mitglied (Konto und Gerät);
	// eine weitere verdrängt die älteste (etwa nach einem Netzwechsel).
	zusammenVerbindungenJeMitglied = 2
	// So lange heisst der Code einer beendeten Sitzung noch „vorbei"
	// statt „gibt es nicht" — und zählt nicht als Fehlversuch.
	zusammenBeendetMerken = 15 * time.Minute
)

// zusammenStelle hält alle laufenden Sitzungen — nur im Speicher.
type zusammenStelle struct {
	einmal    sync.Once
	mu        sync.Mutex
	sitzungen map[string]*zSitzung // nach Kennung
	nachCode  map[string]*zSitzung
	tickets   map[string]*zTicket
	fehl      map[string][]time.Time // Bremse: Fehlversuche je Schlüssel
	// beendet: Codes gerade beendeter Sitzungen, wann beendet. Nur der
	// Code, kein Titel, kein Name.
	beendet map[string]time.Time
	// jetzt: die Uhr; Tests stellen sie.
	jetzt func() time.Time
}

type zSitzung struct {
	id     string
	code   string
	bis    time.Time // Code gültig bis
	itemID string
	// Der Gastgeber: Konto und Gerät.
	gastKonto, gastGeraet string
	stand                 zusammenStand
	letzteAktion          time.Time
	beginn                time.Time
	// Verbunden gerade; mitglieder dürfen sich neu verbinden.
	verbunden  map[*zTeilnehmer]bool
	mitglieder map[string]bool // konto|gerät
	// Seit wann der Gastgeber fehlt, seit wann niemand verbunden ist
	// (Null: ist da).
	gastWeg, leer time.Time
	wecker        *time.Timer
	beendet       bool
}

type zTeilnehmer struct {
	konto, geraet, name string
	ws                  *wsVerbindung
	aus                 chan []byte
	seit                time.Time // verbunden seit
	// Einfache Bremse gegen ein Gerät, das Befehle spuckt.
	fenster time.Time
	anzahl  int
}

// zusammenTokenPruefen: so oft prüft eine offene Verbindung, ob das Token
// noch gilt (eine Variable, damit der Test nicht warten muss).
var zusammenTokenPruefen = 20 * time.Second

type zTicket struct {
	sitzung             *zSitzung
	konto, geraet, name string
	bis                 time.Time
	// token: Prüfwert des Geräte-Tokens, mit dem das Ticket geholt wurde.
	// Die Verbindung prüft ihn regelmässig — nach dem Abmelden, Löschen
	// des Kontos oder einer neuen PIN endet sie.
	token [32]byte
}

// zusammenStand: wo der Film steht. ZeitMs ist die Uhr des Servers, zu
// der PositionMs galt; läuft der Film, ist er seitdem weitergelaufen.
type zusammenStand struct {
	PositionMs int64  `json:"positionMs"`
	Pausiert   bool   `json:"pausiert"`
	ZeitMs     int64  `json:"zeitMs"`
	Von        string `json:"von,omitempty"`
}

type zusammenTeilnehmer struct {
	Name      string `json:"name"`
	Gastgeber bool   `json:"gastgeber"`
	Ich       bool   `json:"ich"`
}

// zusammenNachricht: alles, was über den WebSocket geht, in beide
// Richtungen. Art sagt, welche Felder gelten.
type zusammenNachricht struct {
	Art        string               `json:"art"`
	PositionMs *int64               `json:"positionMs,omitempty"`
	Pausiert   *bool                `json:"pausiert,omitempty"`
	Stand      *zusammenStand       `json:"stand,omitempty"`
	Teilnehmer []zusammenTeilnehmer `json:"teilnehmer,omitempty"`
	Code       string               `json:"code,omitempty"`
	BisMs      int64                `json:"bisMs,omitempty"`
	Grund      string               `json:"grund,omitempty"`
	JetztMs    int64                `json:"jetztMs,omitempty"`
	ItemID     string               `json:"itemId,omitempty"`
}

// zusammenAntwort: was Anlegen und Beitreten zurückgeben.
type zusammenAntwort struct {
	Sitzung string         `json:"sitzung"`
	ItemID  string         `json:"itemId"`
	Ticket  string         `json:"ticket"`
	Code    string         `json:"code,omitempty"`
	BisMs   int64          `json:"bisMs,omitempty"`
	Stand   *zusammenStand `json:"stand,omitempty"`
	JetztMs int64          `json:"jetztMs"`
}

func (z *zusammenStelle) bereit() {
	z.einmal.Do(func() {
		z.sitzungen = map[string]*zSitzung{}
		z.nachCode = map[string]*zSitzung{}
		z.tickets = map[string]*zTicket{}
		z.fehl = map[string][]time.Time{}
		z.beendet = map[string]time.Time{}
		if z.jetzt == nil {
			z.jetzt = time.Now
		}
	})
}

func msVon(t time.Time) int64 { return t.UnixMilli() }

// zusammenCode: sechs Ziffern, gleich verteilt.
func zusammenCode() string {
	var b strings.Builder
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			panic(err) // ohne Zufall keine Codes
		}
		b.WriteByte(byte('0' + n.Int64()))
	}
	return b.String()
}

func zusammenKennung() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// codeSaeubern: „482 913", „482-913" → „482913". Leer, wenn es keine sechs
// Ziffern sind.
func codeSaeubern(roh string) string {
	var b strings.Builder
	for _, r := range roh {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == ' ' || r == ' ':
		default:
			return ""
		}
	}
	if b.Len() != 6 {
		return ""
	}
	return b.String()
}

// neuerCode vergibt einen Code, den gerade keine Sitzung hat. Mit mu.
func (z *zusammenStelle) neuerCode(s *zSitzung) {
	if s.code != "" && z.nachCode[s.code] == s {
		delete(z.nachCode, s.code)
	}
	for {
		c := zusammenCode()
		if _, belegt := z.nachCode[c]; !belegt {
			delete(z.beendet, c)
			s.code = c
			break
		}
	}
	s.bis = z.jetzt().Add(zusammenCodeGueltig)
	z.nachCode[s.code] = s
}

// ticketAusgeben: mit mu.
func (z *zusammenStelle) ticketAusgeben(s *zSitzung, konto, geraet, name string) string {
	jetzt := z.jetzt()
	for k, t := range z.tickets {
		if jetzt.After(t.bis) {
			delete(z.tickets, k)
		}
	}
	// Je Mitglied gilt nur das neueste Ticket.
	for k, t := range z.tickets {
		if t.sitzung == s && t.konto == konto && t.geraet == geraet {
			delete(z.tickets, k)
		}
	}
	k := zusammenKennung()
	z.tickets[k] = &zTicket{sitzung: s, konto: konto, geraet: geraet, name: name, bis: jetzt.Add(zusammenTicketGueltig)}
	return k
}

// fehlAufraeumen vergisst (mit mu) Fehlversuche ausserhalb des Fensters
// und Codes beendeter Sitzungen, die länger her sind — bei jedem Zugriff,
// ohne Hintergrundjob.
func (z *zusammenStelle) fehlAufraeumen(jetzt time.Time) {
	for k, l := range z.fehl {
		frisch := l[:0]
		for _, t := range l {
			if jetzt.Sub(t) < zusammenFehlFenster {
				frisch = append(frisch, t)
			}
		}
		if len(frisch) == 0 {
			delete(z.fehl, k)
		} else {
			z.fehl[k] = frisch
		}
	}
	for c, t := range z.beendet {
		if jetzt.Sub(t) >= zusammenBeendetMerken {
			delete(z.beendet, c)
		}
	}
}

// gebremst (mit mu) sagt, ob dieser Absender gerade nicht raten darf, und
// wie lange noch. Erfolge setzen nichts zurück — sonst liesse sich die
// Bremse mit dem Code einer eigenen Sitzung immer wieder lösen.
func (z *zusammenStelle) gebremst(jetzt time.Time, schluessel ...string) (bool, time.Duration) {
	z.fehlAufraeumen(jetzt)
	var warten time.Duration
	for _, k := range schluessel {
		frisch := z.fehl[k]
		if len(frisch) >= zusammenFehlGrenze {
			if d := frisch[len(frisch)-zusammenFehlGrenze].Add(zusammenFehlFenster).Sub(jetzt); d > warten {
				warten = d
			}
		}
	}
	return warten > 0, warten
}

// fehlversuch (mit mu) zählt einen Fehlversuch und gibt seinen Zeitpunkt
// zurück — für fehlversuchZuruecknehmen.
func (z *zusammenStelle) fehlversuch(jetzt time.Time, schluessel ...string) time.Time {
	for _, k := range schluessel {
		z.fehl[k] = append(z.fehl[k], jetzt)
	}
	return jetzt
}

// fehlversuchZuruecknehmen (mit mu): Ein vorsorglich gezählter Versuch
// war doch ein Treffer.
func (z *zusammenStelle) fehlversuchZuruecknehmen(t time.Time, schluessel ...string) {
	for _, k := range schluessel {
		l := z.fehl[k]
		for i := len(l) - 1; i >= 0; i-- {
			if l[i].Equal(t) {
				z.fehl[k] = append(l[:i], l[i+1:]...)
				break
			}
		}
		if len(z.fehl[k]) == 0 {
			delete(z.fehl, k)
		}
	}
}

// ---------------------------------------------------------------- Lebenszeit

// pruefen beendet die Sitzung, wenn eine Frist um ist, und stellt sonst
// den Wecker auf die nächste. Mit mu.
func (z *zusammenStelle) pruefen(s *zSitzung) {
	if s.beendet {
		return
	}
	jetzt := z.jetzt()
	switch {
	case !s.gastWeg.IsZero() && jetzt.Sub(s.gastWeg) >= zusammenGnadenfrist:
		z.beenden(s, "gastgeber")
		return
	case !s.leer.IsZero() && jetzt.Sub(s.leer) >= zusammenGnadenfrist:
		z.beenden(s, "leerlauf")
		return
	case jetzt.Sub(s.letzteAktion) >= zusammenLeerlauf:
		z.beenden(s, "leerlauf")
		return
	}
	// Ein abgelaufener Code taugt nicht mehr zum Beitreten.
	if s.code != "" && !jetzt.Before(s.bis) && z.nachCode[s.code] == s {
		delete(z.nachCode, s.code)
	}
	naechste := s.letzteAktion.Add(zusammenLeerlauf)
	frueher := func(t time.Time) {
		if t.Before(naechste) {
			naechste = t
		}
	}
	if !s.gastWeg.IsZero() {
		frueher(s.gastWeg.Add(zusammenGnadenfrist))
	}
	if !s.leer.IsZero() {
		frueher(s.leer.Add(zusammenGnadenfrist))
	}
	if z.nachCode[s.code] == s {
		frueher(s.bis)
	}
	d := naechste.Sub(jetzt)
	if d < 10*time.Millisecond {
		d = 10 * time.Millisecond
	}
	if s.wecker != nil {
		s.wecker.Stop()
	}
	s.wecker = time.AfterFunc(d, func() {
		z.mu.Lock()
		defer z.mu.Unlock()
		z.pruefen(s)
	})
}

// beenden räumt die Sitzung ganz weg: aus allen Tabellen, Tickets und
// Code inklusive. Mit mu.
func (z *zusammenStelle) beenden(s *zSitzung, grund string) {
	if s.beendet {
		return
	}
	s.beendet = true
	if s.wecker != nil {
		s.wecker.Stop()
		s.wecker = nil
	}
	delete(z.sitzungen, s.id)
	if z.nachCode[s.code] == s {
		delete(z.nachCode, s.code)
		// Wer den Code gleich danach eingibt, hört „vorbei" — kein
		// Fehlversuch (zusammenBeitreten).
		if z.beendet != nil {
			z.beendet[s.code] = z.jetzt()
		}
	}
	for k, t := range z.tickets {
		if t.sitzung == s {
			delete(z.tickets, k)
		}
	}
	nachricht, _ := json.Marshal(zusammenNachricht{Art: "ende", Grund: grund})
	for t := range s.verbunden {
		z.schicken(t, nachricht)
		close(t.aus) // der Schreiber schickt den Rest und legt auf
	}
	s.verbunden = nil
	s.mitglieder = nil
}

// entfernen nimmt ein Mitglied (Konto und Gerät) aus der Sitzung: Seine
// Verbindungen bekommen „ende" mit dem Grund und werden geschlossen, seine
// Tickets verfallen. Mit mu.
func (z *zusammenStelle) entfernen(s *zSitzung, konto, geraet, grund string) {
	delete(s.mitglieder, konto+"|"+geraet)
	for k, t := range z.tickets {
		if t.sitzung == s && t.konto == konto && t.geraet == geraet {
			delete(z.tickets, k)
		}
	}
	nachricht, _ := json.Marshal(zusammenNachricht{Art: "ende", Grund: grund, JetztMs: msVon(z.jetzt())})
	for t := range s.verbunden {
		if t.konto == konto && t.geraet == geraet {
			delete(s.verbunden, t)
			z.schicken(t, nachricht)
			close(t.aus)
		}
	}
	if len(s.verbunden) == 0 && s.leer.IsZero() {
		s.leer = z.jetzt()
	}
}

// zuViel: höchstens 20 Befehle in fünf Sekunden je Gerät.
func (t *zTeilnehmer) zuViel(jetzt time.Time) bool {
	if jetzt.Sub(t.fenster) > 5*time.Second {
		t.fenster, t.anzahl = jetzt, 0
	}
	t.anzahl++
	return t.anzahl > 20
}

// schicken: ohne zu warten. Wer nicht mehr nachkommt, fliegt raus.
func (z *zusammenStelle) schicken(t *zTeilnehmer, nachricht []byte) {
	select {
	case t.aus <- nachricht:
	default:
		go t.ws.schliessenMit(1008)
	}
}

func (z *zusammenStelle) anAlle(s *zSitzung, n zusammenNachricht) {
	n.JetztMs = msVon(z.jetzt())
	b, _ := json.Marshal(n)
	for t := range s.verbunden {
		z.schicken(t, b)
	}
}

// teilnehmerMelden: jedem die Liste, mit „ich" für ihn selbst.
func (z *zusammenStelle) teilnehmerMelden(s *zSitzung) {
	for t := range s.verbunden {
		liste := make([]zusammenTeilnehmer, 0, len(s.verbunden))
		gesehen := map[string]bool{}
		for u := range s.verbunden {
			// Dasselbe Gerät zweimal verbunden (neu geladen): einmal zeigen.
			if gesehen[u.konto+"|"+u.geraet] {
				continue
			}
			gesehen[u.konto+"|"+u.geraet] = true
			liste = append(liste, zusammenTeilnehmer{Name: u.name,
				Gastgeber: u.konto == s.gastKonto && u.geraet == s.gastGeraet,
				Ich:       u.konto == t.konto && u.geraet == t.geraet})
		}
		b, _ := json.Marshal(zusammenNachricht{Art: "teilnehmer", Teilnehmer: liste, JetztMs: msVon(z.jetzt())})
		z.schicken(t, b)
	}
}

// alleBeenden: wenn die Verwaltung abschaltet.
func (z *zusammenStelle) alleBeenden(grund string) {
	z.bereit()
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, s := range z.sitzungen {
		z.beenden(s, grund)
	}
}

// abmelden nimmt ein Konto aus allen Sitzungen, soweit seine Geräte nicht
// mehr angemeldet sind (gilt(gerät) == false; nil: keines mehr, das Konto
// ist gelöscht). Der WebSocket hängt an einem Einmal-Ticket, nicht am
// Token — ohne das hörte ein abgemeldetes Gerät oder ein gelöschtes Konto
// weiter mit, was die Sitzung schaut, und könnte sie steuern. Ist der
// Gastgeber betroffen, endet die Sitzung für alle.
func (z *zusammenStelle) abmelden(konto string, gilt func(geraet string) bool) {
	if konto == "" {
		return
	}
	weg := func(geraet string) bool { return gilt == nil || !gilt(geraet) }
	z.bereit()
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, sz := range z.sitzungen {
		if sz.beendet {
			continue
		}
		if sz.gastKonto == konto && weg(sz.gastGeraet) {
			z.beenden(sz, "gastgeber")
			continue
		}
		geaendert := false
		for m := range sz.mitglieder {
			k, geraet, _ := strings.Cut(m, "|")
			if k == konto && weg(geraet) {
				z.entfernen(sz, k, geraet, "abgemeldet")
				geaendert = true
			}
		}
		// Auch Verbindungen, deren Mitgliedschaft schon weg ist.
		for t := range sz.verbunden {
			if t.konto == konto && weg(t.geraet) {
				z.entfernen(sz, t.konto, t.geraet, "abgemeldet")
				geaendert = true
			}
		}
		if geaendert {
			z.teilnehmerMelden(sz)
			z.pruefen(sz)
		}
	}
}

// zusammenNachAbmelden: nach dem Abmelden von Geräten oder dem Löschen
// eines Kontos alle Sitzungsplätze räumen, deren Gerät es nicht mehr gibt.
func (s *Server) zusammenNachAbmelden(ctx context.Context, konto string) {
	geraete, err := s.st.Devices(ctx, konto)
	if err != nil {
		return
	}
	angemeldet := make(map[string]bool, len(geraete))
	for i := range geraete {
		angemeldet[geraetKennung(&geraete[i])] = true
	}
	s.zusammen.abmelden(konto, func(g string) bool { return angemeldet[g] })
}

// ---------------------------------------------------------------- Handler

func (s *Server) zusammenAn(ctx context.Context) bool {
	return s.st.Setting(ctx, zusammenSchalter, "1") != "0"
}

func zusammenAusMelden(w http.ResponseWriter) {
	failCode(w, http.StatusForbidden, "zusammen_aus", "Gemeinsam schauen ist auf diesem Server ausgeschaltet.")
}

// GET /zusammen: ob es die Funktion gibt — die Apps zeigen den Knopf nur dann.
func (s *Server) zusammenStandAbfragen(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{"an": s.zusammenAn(r.Context())})
}

// POST /zusammen: eine Sitzung für den Titel, der gerade läuft.
func (s *Server) zusammenAnlegen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemID     string `json:"itemId"`
		PositionMs int64  `json:"positionMs"`
		Pausiert   bool   `json:"pausiert"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !s.zusammenAn(r.Context()) {
		zusammenAusMelden(w)
		return
	}
	it, err := s.visibleItem(r, in.ItemID)
	if err != nil {
		failErr(w, err)
		return
	}
	if it.Kind != "movie" && it.Kind != "episode" {
		fail(w, http.StatusBadRequest, "gemeinsam schauen geht nur mit einem Film oder einer Folge")
		return
	}
	acc, geraet := accountOf(r), geraetKennung(deviceOf(r))
	z := &s.zusammen
	z.bereit()
	z.mu.Lock()
	defer z.mu.Unlock()
	// Ein Gerät ist höchstens in einer Sitzung Gastgeber.
	for _, alt := range z.sitzungen {
		if alt.gastKonto == acc.ID && alt.gastGeraet == geraet {
			z.beenden(alt, "gastgeber")
		}
	}
	jetzt := z.jetzt()
	sz := &zSitzung{id: zusammenKennung(), itemID: it.ID, gastKonto: acc.ID, gastGeraet: geraet,
		stand:        zusammenStand{PositionMs: max(0, in.PositionMs), Pausiert: in.Pausiert, ZeitMs: msVon(jetzt)},
		letzteAktion: jetzt, beginn: jetzt, gastWeg: jetzt, leer: jetzt,
		verbunden: map[*zTeilnehmer]bool{}, mitglieder: map[string]bool{acc.ID + "|" + geraet: true}}
	z.neuerCode(sz)
	z.sitzungen[sz.id] = sz
	ticket := z.ticketAusgeben(sz, acc.ID, geraet, acc.Name)
	z.pruefen(sz)
	st := sz.stand
	ok(w, zusammenAntwort{Sitzung: sz.id, ItemID: sz.itemID, Ticket: ticket, Code: sz.code,
		BisMs: msVon(sz.bis), Stand: &st, JetztMs: msVon(jetzt)})
}

// POST /zusammen/beitreten: mit dem Code in eine Sitzung.
func (s *Server) zusammenBeitreten(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !s.zusammenAn(r.Context()) {
		zusammenAusMelden(w)
		return
	}
	acc, geraet := accountOf(r), geraetKennung(deviceOf(r))
	z := &s.zusammen
	z.bereit()
	// Je Konto und je Gerät gebremst — nicht je Adresse: Von unterwegs
	// kommen alle über den Vermittler, und einer allein sperrte sonst
	// den ganzen Haushalt aus.
	schluessel := []string{"konto:" + acc.ID}
	if geraet != "" {
		schluessel = append(schluessel, "geraet:"+geraet)
	}
	// Prüfen und Zählen in einem Sperrabschnitt: Sonst kämen viele
	// gleichzeitige Anfragen alle an der Bremse vorbei. Ein gültiger Code
	// zählt vorsorglich als Fehlversuch, bis feststeht, dass das Profil
	// den Titel sehen darf.
	unbekannt := func() {
		failCode(w, http.StatusNotFound, "zusammen_code_unbekannt", "Diesen Code gibt es nicht oder nicht mehr.")
	}
	code := codeSaeubern(in.Code)
	z.mu.Lock()
	jetzt := z.jetzt()
	if gebremst, d := z.gebremst(jetzt, schluessel...); gebremst {
		z.mu.Unlock()
		failCode(w, http.StatusTooManyRequests, "zu_viele_versuche", wartetext(w, d))
		return
	}
	if code == "" {
		z.fehlversuch(jetzt, schluessel...)
		z.mu.Unlock()
		failCode(w, http.StatusBadRequest, "zusammen_code_ungueltig", "Der Code hat sechs Ziffern.")
		return
	}
	sz := z.nachCode[code]
	if sz != nil && (sz.beendet || !jetzt.Before(sz.bis)) {
		sz = nil
	}
	if sz == nil {
		_, vorbei := z.beendet[code]
		if !vorbei {
			z.fehlversuch(jetzt, schluessel...)
		}
		z.mu.Unlock()
		if vorbei {
			failCode(w, http.StatusGone, "zusammen_vorbei", "Diese Sitzung ist vorbei.")
			return
		}
		unbekannt()
		return
	}
	itemID := sz.itemID
	vorsorglich := z.fehlversuch(jetzt, schluessel...)
	z.mu.Unlock()
	// Ausserhalb der Sperre: das fragt die Datenbank. Ohne Zugriff dieselbe
	// Antwort wie bei einem falschen Code — und der Versuch bleibt gezählt:
	// Sonst verriete die Antwort, dass es den Code gibt. Hat die Sitzung
	// inzwischen den Titel gewechselt, zählt der neue.
	for versuch := 0; ; versuch++ {
		if _, err := s.visibleItem(r, itemID); err != nil || versuch >= 10 {
			unbekannt()
			return
		}
		z.mu.Lock()
		if sz.beendet || sz.itemID == itemID {
			break
		}
		itemID = sz.itemID
		z.mu.Unlock()
	}
	defer z.mu.Unlock()
	z.fehlversuchZuruecknehmen(vorsorglich, schluessel...)
	if sz.beendet {
		failCode(w, http.StatusGone, "zusammen_vorbei", "Diese Sitzung ist vorbei.")
		return
	}
	if len(sz.mitglieder) >= zusammenHoechstens && !sz.mitglieder[acc.ID+"|"+geraet] {
		failCode(w, http.StatusConflict, "zusammen_voll", "Diese Sitzung ist voll.")
		return
	}
	sz.mitglieder[acc.ID+"|"+geraet] = true
	ticket := z.ticketAusgeben(sz, acc.ID, geraet, acc.Name)
	st := sz.stand
	ok(w, zusammenAntwort{Sitzung: sz.id, ItemID: sz.itemID, Ticket: ticket, Stand: &st, JetztMs: msVon(z.jetzt())})
}

// POST /zusammen/ticket: ein neues Ticket für ein Mitglied, das die
// Verbindung verloren hat.
func (s *Server) zusammenTicket(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Sitzung string `json:"sitzung"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	acc, geraet := accountOf(r), geraetKennung(deviceOf(r))
	z := &s.zusammen
	z.bereit()
	z.mu.Lock()
	defer z.mu.Unlock()
	// Gebremst wie das Beitreten: Wer fremde Sitzungskennungen probiert,
	// zählt Fehlversuche.
	schluessel := []string{"konto:" + acc.ID}
	if geraet != "" {
		schluessel = append(schluessel, "geraet:"+geraet)
	}
	jetzt := z.jetzt()
	if gebremst, d := z.gebremst(jetzt, schluessel...); gebremst {
		failCode(w, http.StatusTooManyRequests, "zu_viele_versuche", wartetext(w, d))
		return
	}
	sz := z.sitzungen[in.Sitzung]
	if sz == nil || sz.beendet || !sz.mitglieder[acc.ID+"|"+geraet] {
		z.fehlversuch(jetzt, schluessel...)
		failCode(w, http.StatusNotFound, "zusammen_vorbei", "Diese Sitzung ist vorbei.")
		return
	}
	k := z.ticketAusgeben(sz, acc.ID, geraet, acc.Name)
	if t := z.tickets[k]; t != nil {
		t.token = sha256.Sum256([]byte(bearer(r)))
	}
	ok(w, map[string]any{"ticket": k, "jetztMs": msVon(z.jetzt())})
}

// GET /admin/zusammen und PUT /admin/zusammen: der Schalter der Verwaltung.
func (s *Server) adminZusammen(w http.ResponseWriter, r *http.Request) {
	s.zusammen.bereit()
	s.zusammen.mu.Lock()
	n := len(s.zusammen.sitzungen)
	s.zusammen.mu.Unlock()
	// Nur die Zahl — nie, wer mit wem was schaut.
	ok(w, map[string]any{"an": s.zusammenAn(r.Context()), "laufend": n})
}

func (s *Server) adminZusammenSetzen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		An bool `json:"an"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	wert := "0"
	if in.An {
		wert = "1"
	}
	if err := s.st.SetSetting(r.Context(), zusammenSchalter, wert); err != nil {
		failErr(w, err)
		return
	}
	if !in.An {
		s.zusammen.alleBeenden("aus")
	}
	ok(w, map[string]any{"an": in.An, "laufend": 0})
}

// GET /zusammen/verbindung?ticket=…: der WebSocket.
func (s *Server) zusammenVerbindung(w http.ResponseWriter, r *http.Request) {
	// Eine fremde Webseite darf sich nicht mit dem Ticket eines Besuchers
	// verbinden. Apps schicken keinen Origin; der Browser immer.
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			fail(w, http.StatusForbidden, "verbindung von einer fremden seite abgelehnt")
			return
		}
	}
	z := &s.zusammen
	z.bereit()
	k := r.URL.Query().Get("ticket")
	z.mu.Lock()
	t := z.tickets[k]
	delete(z.tickets, k)
	z.mu.Unlock()
	if t == nil || z.jetzt().After(t.bis) || t.sitzung == nil {
		fail(w, http.StatusUnauthorized, "diese verbindung ist abgelaufen")
		return
	}
	if !s.zusammenAn(r.Context()) {
		zusammenAusMelden(w)
		return
	}
	ws, err := wsAnnehmen(w, r)
	if err != nil {
		return
	}
	tn := &zTeilnehmer{konto: t.konto, geraet: t.geraet, name: t.name, ws: ws, aus: make(chan []byte, 32)}
	go zusammenSchreiber(tn)

	sz := t.sitzung
	z.mu.Lock()
	if sz.beendet {
		z.mu.Unlock()
		b, _ := json.Marshal(zusammenNachricht{Art: "ende", Grund: "vorbei"})
		tn.aus <- b
		close(tn.aus)
		return
	}
	// Höchstens zusammenVerbindungenJeMitglied je Mitglied: Eine weitere
	// verdrängt die älteste (die Verbindung von vor dem Netzwechsel).
	var eigene []*zTeilnehmer
	for u := range sz.verbunden {
		if u.konto == tn.konto && u.geraet == tn.geraet {
			eigene = append(eigene, u)
		}
	}
	for len(eigene) >= zusammenVerbindungenJeMitglied {
		aeltester := 0
		for i, u := range eigene {
			if u.seit.Before(eigene[aeltester].seit) {
				aeltester = i
			}
		}
		alt := eigene[aeltester]
		delete(sz.verbunden, alt)
		close(alt.aus)
		eigene = append(eigene[:aeltester], eigene[aeltester+1:]...)
	}
	tn.seit = z.jetzt()
	sz.verbunden[tn] = true
	sz.leer = time.Time{}
	if tn.konto == sz.gastKonto && tn.geraet == sz.gastGeraet {
		sz.gastWeg = time.Time{}
	}
	st := sz.stand
	jetzt := msVon(z.jetzt())
	b, _ := json.Marshal(zusammenNachricht{Art: "stand", Stand: &st, JetztMs: jetzt, ItemID: sz.itemID})
	z.schicken(tn, b)
	if tn.konto == sz.gastKonto && tn.geraet == sz.gastGeraet && z.nachCode[sz.code] == sz {
		b, _ = json.Marshal(zusammenNachricht{Art: "code", Code: sz.code, BisMs: msVon(sz.bis), JetztMs: jetzt})
		z.schicken(tn, b)
	}
	z.teilnehmerMelden(sz)
	z.pruefen(sz)
	z.mu.Unlock()

	// Gilt das Token noch? Sonst hörte ein abgemeldetes Gerät weiter mit,
	// samt Beitrittscode beim Gastgeber.
	fertig := make(chan struct{})
	defer close(fertig)
	if t.token != ([32]byte{}) {
		go func() {
			takt := time.NewTicker(zusammenTokenPruefen)
			defer takt.Stop()
			for {
				select {
				case <-fertig:
					return
				case <-takt.C:
					if _, _, err := s.st.TokenStill(context.WithoutCancel(r.Context()), t.token); err != nil && store.AnmeldungUngueltig(err) {
						ws.schliessenMit(1008)
						return
					}
				}
			}
		}()
	}

	for {
		roh, err := ws.lesen(zusammenLesefrist)
		if err != nil {
			break
		}
		var n zusammenNachricht
		if json.Unmarshal(roh, &n) != nil {
			continue
		}
		if n.Art == "titel" {
			// Fragt die Datenbank — darum hier und nicht in verarbeiten.
			if !s.zusammenTitel(r.Context(), sz, tn, n) {
				break
			}
			continue
		}
		if !z.verarbeiten(sz, tn, n) {
			break
		}
	}

	z.mu.Lock()
	if !sz.beendet && sz.verbunden[tn] {
		delete(sz.verbunden, tn)
		close(tn.aus)
		jetztT := z.jetzt()
		gastDa := false
		for u := range sz.verbunden {
			if u.konto == sz.gastKonto && u.geraet == sz.gastGeraet {
				gastDa = true
			}
		}
		if !gastDa && sz.gastWeg.IsZero() {
			sz.gastWeg = jetztT
		}
		if len(sz.verbunden) == 0 {
			sz.leer = jetztT
		}
		z.teilnehmerMelden(sz)
		z.pruefen(sz)
	}
	z.mu.Unlock()
}

// zusammenSchreiber schickt, was für einen Teilnehmer anliegt, und legt
// auf, wenn sein Briefkasten geschlossen wird.
func zusammenSchreiber(t *zTeilnehmer) {
	for b := range t.aus {
		if err := t.ws.senden(b); err != nil {
			break
		}
	}
	t.ws.schliessenMit(1000)
	// Was noch im Briefkasten liegt, verfällt.
	for range t.aus {
	}
}

// verarbeiten nimmt eine Nachricht eines Teilnehmers an. false: auflegen.
func (z *zusammenStelle) verarbeiten(sz *zSitzung, tn *zTeilnehmer, n zusammenNachricht) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	if sz.beendet || !sz.verbunden[tn] {
		return false
	}
	jetzt := z.jetzt()
	gast := tn.konto == sz.gastKonto && tn.geraet == sz.gastGeraet
	switch n.Art {
	case "ping":
		b, _ := json.Marshal(zusammenNachricht{Art: "pong", JetztMs: msVon(jetzt)})
		z.schicken(tn, b)
	case "play", "pause", "seek":
		if tn.zuViel(jetzt) {
			return true
		}
		pos := sz.stand.PositionMs
		if !sz.stand.Pausiert {
			pos += msVon(jetzt) - sz.stand.ZeitMs
		}
		if n.PositionMs != nil {
			pos = *n.PositionMs
		}
		if pos < 0 {
			pos = 0
		}
		if pos > 1e10 {
			pos = 1e10
		}
		pausiert := sz.stand.Pausiert
		if n.Art == "play" {
			pausiert = false
		} else if n.Art == "pause" {
			pausiert = true
		}
		sz.stand = zusammenStand{PositionMs: pos, Pausiert: pausiert, ZeitMs: msVon(jetzt), Von: tn.name}
		sz.letzteAktion = jetzt
		st := sz.stand
		z.anAlle(sz, zusammenNachricht{Art: "stand", Stand: &st, ItemID: sz.itemID})
		z.pruefen(sz)
	case "code":
		if !gast {
			return true
		}
		// Erneuern, wenn er abgelaufen ist oder bald abläuft.
		if z.nachCode[sz.code] != sz || sz.bis.Sub(jetzt) < 5*time.Minute {
			z.neuerCode(sz)
			z.pruefen(sz)
		}
		b, _ := json.Marshal(zusammenNachricht{Art: "code", Code: sz.code, BisMs: msVon(sz.bis), JetztMs: msVon(jetzt)})
		z.schicken(tn, b)
	case "ende":
		if gast {
			z.beenden(sz, "gastgeber")
			return false
		}
		// Ein Gast geht: nicht mehr Mitglied, kein Wiederkommen ohne Code.
		delete(sz.mitglieder, tn.konto+"|"+tn.geraet)
		return false
	}
	return true
}

// zusammenTitel: Ein Mitglied hat den nächsten Titel gestartet (Punkt 4
// oben). Die Rechte prüft der Server ausserhalb der Sperre, für jedes
// Konto einmal; wer während der Prüfung dazukommt, wird nachgeprüft.
// false: auflegen.
func (s *Server) zusammenTitel(ctx context.Context, sz *zSitzung, tn *zTeilnehmer, n zusammenNachricht) bool {
	z := &s.zusammen
	z.mu.Lock()
	if sz.beendet || !sz.verbunden[tn] {
		z.mu.Unlock()
		return false
	}
	if tn.zuViel(z.jetzt()) || n.ItemID == "" || n.ItemID == sz.itemID {
		// Derselbe Titel: Ein anderes Gerät war schneller (alle springen
		// am Ende zugleich weiter) — nichts zu tun.
		z.mu.Unlock()
		return true
	}
	z.mu.Unlock()

	// Wer wechselt, muss den Titel selbst sehen dürfen — sonst bleibt die
	// Sitzung, wo sie ist, und er hört, wo.
	darf := map[string]bool{}
	pruefe := func(konto string) bool {
		acc, err := s.st.Account(ctx, konto)
		if err != nil || acc == nil {
			return false
		}
		_, err = s.sichtbarFuer(ctx, acc, n.ItemID)
		return err == nil
	}
	it, err := s.st.Item(ctx, n.ItemID)
	if err == nil && (it.Kind == "movie" || it.Kind == "episode") {
		darf[tn.konto] = pruefe(tn.konto)
	}
	if !darf[tn.konto] {
		z.mu.Lock()
		defer z.mu.Unlock()
		if sz.beendet || !sz.verbunden[tn] {
			return false
		}
		st := sz.stand
		b, _ := json.Marshal(zusammenNachricht{Art: "titel", ItemID: sz.itemID, Stand: &st, JetztMs: msVon(z.jetzt())})
		z.schicken(tn, b)
		return true
	}
	for {
		z.mu.Lock()
		if sz.beendet || !sz.verbunden[tn] {
			z.mu.Unlock()
			return false
		}
		var offen []string
		for m := range sz.mitglieder {
			konto, _, _ := strings.Cut(m, "|")
			if _, ok := darf[konto]; !ok {
				offen = append(offen, konto)
			}
		}
		if len(offen) == 0 {
			break // mit Sperre weiter
		}
		z.mu.Unlock()
		for _, k := range offen {
			if _, ok := darf[k]; !ok {
				darf[k] = pruefe(k)
			}
		}
	}
	defer z.mu.Unlock()
	jetzt := z.jetzt()
	if !darf[sz.gastKonto] {
		// Ohne den Gastgeber gibt es die Sitzung nicht: Sie bleibt beim
		// alten Titel, und wer gewechselt hat, schaut allein weiter.
		z.entfernen(sz, tn.konto, tn.geraet, "titel_abgelehnt")
		z.teilnehmerMelden(sz)
		z.pruefen(sz)
		return false
	}
	var pos int64
	if n.PositionMs != nil {
		pos = min(max(*n.PositionMs, 0), 1e10)
	}
	pausiert := n.Pausiert != nil && *n.Pausiert
	sz.itemID = n.ItemID
	sz.stand = zusammenStand{PositionMs: pos, Pausiert: pausiert, ZeitMs: msVon(jetzt), Von: tn.name}
	sz.letzteAktion = jetzt
	for m := range sz.mitglieder {
		konto, geraet, _ := strings.Cut(m, "|")
		if !darf[konto] {
			z.entfernen(sz, konto, geraet, "kein_zugriff")
		}
	}
	st := sz.stand
	z.anAlle(sz, zusammenNachricht{Art: "titel", ItemID: sz.itemID, Stand: &st})
	z.teilnehmerMelden(sz)
	z.pruefen(sz)
	return true
}

// zusammenWeiche: Der WebSocket läuft an Kompression, Messung und Vorrang
// vorbei — eine Verbindung, die stundenlang offen ist, soll weder als
// eine sehr lange Anfrage in die Messung eingehen noch die Arbeit im
// Hintergrund als „Bedienung" anhalten.
func (s *Server) zusammenWeiche(mux, rest http.Handler) http.Handler {
	direkt := s.withCommonHeaders(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/zusammen/verbindung" {
			direkt.ServeHTTP(w, r)
			return
		}
		rest.ServeHTTP(w, r)
	})
}

// routenZusammen hängt die Wege für „Gemeinsam schauen" ein.
func (s *Server) routenZusammen(mux *http.ServeMux) {
	auth := s.requireAuth
	mux.Handle("GET /api/v1/zusammen", auth(s.zusammenStandAbfragen))
	// Anlegen, beitreten, verbinden: gehört zu Pro (lizenz.go).
	pro := func(h http.HandlerFunc) http.HandlerFunc { return s.nurMit(lizenz.Zusammen, h) }
	mux.Handle("POST /api/v1/zusammen", auth(pro(s.zusammenAnlegen)))
	mux.Handle("POST /api/v1/zusammen/beitreten", auth(pro(s.zusammenBeitreten)))
	mux.Handle("POST /api/v1/zusammen/ticket", auth(pro(s.zusammenTicket)))
	// Ohne Anmeldung im Kopf: Ein Browser kann beim WebSocket keinen
	// schicken. Das Einmal-Ticket aus der Antwort oben ersetzt ihn.
	mux.HandleFunc("GET /api/v1/zusammen/verbindung", s.zusammenVerbindung)
	mux.Handle("GET /api/v1/admin/zusammen", s.requireAdmin(s.adminZusammen))
	mux.Handle("PUT /api/v1/admin/zusammen", s.requireOwner(s.adminZusammenSetzen))
}
