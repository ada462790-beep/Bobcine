// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Die häufigsten Antworten im Speicher: Startseite, Listen, /me.
//
// Auf einer NAS schlafen die Platten, wenn niemand schaut. Wer abends
// Bobcine öffnet, wartete dann, bis die Platten angelaufen sind — 10 bis
// 30 Sekunden —, denn die Startseite liest Dutzende Seiten der
// Datenbank, und die liegen nicht mehr im Arbeitsspeicher des NAS.
//
// Darum behält Bobcine die zuletzt gelieferte Antwort je Profil, Gerät und
// Adresse. Sie gilt, solange sich in der Datenbank nichts geändert hat
// (store.Stand): Ein neuer Film, ein gesehener Haken, eine geänderte
// Freigabe — alles, was geschrieben wird, rückt den Stand weiter, und die
// nächste Anfrage rechnet neu. Nach Zeit verfällt nichts: Früher wurde
// eine Antwort nach zehn Minuten im Hintergrund neu gerechnet — am Morgen
// also auf kalten Platten, gleichzeitig mit den übrigen Anfragen der
// Startseite. Was jemand selbst ändert (Haken, Merkliste, Freigaben),
// rückt StandHart weiter und ist sofort zu sehen.
//
// Hat seither nur die Arbeit im Hintergrund geschrieben — ein Durchlauf,
// Metadaten, die Wartung (store.StandHart blieb stehen) —, kommt die
// gemerkte Antwort sofort und wird daneben neu gerechnet.
//
// Im Voraus gerechnet (antwortenVorwaermen): Das Protokoll eines NAS
// zeigte jeden Morgen „GET /home 15,6 s, /collections 13,7 s" — fast nur
// Datenbank. Die Antworten vom Vorabend galten nicht mehr (jemand hatte
// danach weitergeschaut, Bobcine war nach einem Update neu gestartet),
// und den Seiten-Speicher des NAS hatte die Nacht geräumt. Darum rechnet
// Bobcine die Startseite, die Reihen und die erste Seite der Listen neu,
// sobald sich nach einer Änderung 20 Sekunden nichts mehr getan hat, und
// einmal nach dem Start — jeweils dann, wenn die Platten ohnehin laufen,
// nie in festen Abständen. Was zu rechnen ist, merkt sich Bobcine als
// Vorlage (Gerät, Weg, Abfrage; antwortVorlage) — auch über einen
// Neustart hinweg in antworten-vorlagen.json im Datenordner. Die erste
// Anfrage am Morgen kommt so aus dem Arbeitsspeicher, unabhängig davon,
// was das Betriebssystem in der Nacht aus seinem Speicher geworfen hat.
//
// Zeitabhängiges: „Weiterschauen", „Nochmal ansehen" und die Merkliste
// hängen an Schreiben des Profils (StandHart), „Neu dazugekommen" am
// Durchlauf (Stand) — beides wird bei der Änderung neu gerechnet. Die
// Zufallsreihen wechseln mit jeder Änderung, nicht mehr alle zehn Minuten.
//
// Der Kalendertag zählt doch: /me nennt, was in den letzten sieben Tagen
// neu dazukam (ungeleseneNeuigkeiten) — eine Zahl, die ohne jedes
// Schreiben veraltet. Eine Antwort von einem früheren Tag (Ortszeit) gilt
// darum nicht mehr (vonHeute). Meist rechnet sie der nächtliche Durchlauf
// samt Vorwärmen ohnehin am selben Morgen neu.

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"bobcine/internal/store"
)

const (
	// antwortHoechstens: so viel Speicher nehmen die Antworten zusammen;
	// darüber fliegen die am längsten nicht gebrauchten heraus.
	antwortHoechstens = 24 << 20
	// vorlagenHoechstens: so viele Vorlagen (Gerät, Weg, Abfrage) rechnet
	// Bobcine im Voraus; die am längsten nicht gebrauchten fallen weg.
	vorlagenHoechstens = 64
	// vorlagenAlter: eine Vorlage, die so lange niemand brauchte, fällt weg.
	vorlagenAlter = 30 * 24 * time.Hour
	// vorlagenDateiName: die Vorlagen über einen Neustart (im Datenordner).
	vorlagenDateiName = "antworten-vorlagen.json"
)

// antwortRuhe: so lange nach der letzten Änderung wird im Voraus gerechnet
// (Variable für Tests).
var antwortRuhe = 20 * time.Second

// antwortStartPause: so lange nach dem Start (Variable für Tests).
var antwortStartPause = 45 * time.Second

// antwortNachrechnen: so lange nach dem letzten Rechnen wird eine Antwort,
// die nur der Hintergrund überholt hat, nicht schon wieder neu gerechnet —
// ein Durchlauf schreibt ständig. (Variable nur für Tests.)
var antwortNachrechnen = 30 * time.Second

type antwortEintrag struct {
	status  int // 0 = 200
	stand   int64
	hart    int64 // store.StandHart beim Rechnen
	zeit    time.Time
	benutzt time.Time // zuletzt geliefert (fürs Verdrängen)
	kopf    http.Header
	inhalt  []byte
}

type antwortSpeicher struct {
	mu      sync.Mutex
	m       map[string]*antwortEintrag
	groesse int
	neu     map[string]bool // wird gerade im Hintergrund neu gerechnet
	// vergessenNr zählt vergessen: Eine Antwort, die vorher zu rechnen
	// begann, wird nicht mehr abgelegt — sie kennt den Grund noch nicht.
	vergessenNr int64
	// vorlagen: was im Voraus gerechnet wird (Schlüssel: Token, Weg, Abfrage).
	vorlagen        map[string]*antwortVorlage
	vorlagenGeladen bool
	vorlagenNeu     bool // seit dem letzten Speichern dazugekommen
}

// holen liefert die gemerkte Antwort und vermerkt, dass sie gebraucht wurde.
func (a *antwortSpeicher) holen(k string) *antwortEintrag {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.m[k]
	if e != nil {
		e.benutzt = time.Now()
	}
	return e
}

// ansehen liefert die gemerkte Antwort, ohne sie als gebraucht zu vermerken.
func (a *antwortSpeicher) ansehen(k string) *antwortEintrag {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.m[k]
}

func (a *antwortSpeicher) ablegen(k string, e *antwortEintrag) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ablegenGesperrt(k, e)
}

func (a *antwortSpeicher) ablegenGesperrt(k string, e *antwortEintrag) {
	if a.m == nil {
		a.m = map[string]*antwortEintrag{}
	}
	if alt := a.m[k]; alt != nil {
		a.groesse -= len(alt.inhalt)
		if e.benutzt.IsZero() {
			e.benutzt = alt.benutzt
		}
	}
	if e.benutzt.IsZero() {
		e.benutzt = e.zeit
	}
	a.m[k] = e
	a.groesse += len(e.inhalt)
	// Zu viel: die am längsten nicht gebrauchten weg, bis es wieder passt.
	for a.groesse > antwortHoechstens && len(a.m) > 1 {
		var aeltester string
		var t time.Time
		for kk, x := range a.m {
			if aeltester == "" || x.benutzt.Before(t) {
				aeltester, t = kk, x.benutzt
			}
		}
		a.groesse -= len(a.m[aeltester].inhalt)
		delete(a.m, aeltester)
	}
}

// vergessen wirft die gemerkten Antworten eines Weges weg (alle Profile,
// Geräte und Parameter). Für Änderungen, die Stand nicht weiterrücken,
// weil sie nur diesen einen Weg betreffen — etwa der Zwischenspeicher der
// TMDb-Sammlungen für die Liste der Reihen (reihe_einzeln.go).
func (a *antwortSpeicher) vergessen(pfad string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.vergessenNr++
	teil := "\x00" + pfad + "?"
	for k, e := range a.m {
		if strings.Contains(k, teil) {
			a.groesse -= len(e.inhalt)
			delete(a.m, k)
		}
	}
}

func (a *antwortSpeicher) nummer() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.vergessenNr
}

// ablegenSeit legt ab, wenn seit nr nichts vergessen wurde.
func (a *antwortSpeicher) ablegenSeit(k string, e *antwortEintrag, nr int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.vergessenNr == nr {
		a.ablegenGesperrt(k, e)
	}
}

// neuRechnen meldet, ob für k schon jemand im Hintergrund rechnet.
func (a *antwortSpeicher) neuRechnen(k string, an bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.neu == nil {
		a.neu = map[string]bool{}
	}
	if an && a.neu[k] {
		return false
	}
	if an {
		a.neu[k] = true
	} else {
		delete(a.neu, k)
	}
	return true
}

// leeren: für Tests.
func (a *antwortSpeicher) leeren() {
	a.mu.Lock()
	a.m, a.groesse = nil, 0
	a.mu.Unlock()
}

// gemerkt umgibt einen Weg, dessen Antwort nur aus der Datenbank kommt.
// Nur hinter requireAuth.
func (s *Server) gemerkt(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || strings.Contains(r.URL.RawQuery, "random") {
			h(w, r)
			return
		}
		k := antwortSchluessel(w, r)
		// Im Voraus rechnen (antwortenVorwaermen): nur, wenn die gemerkte
		// Antwort fehlt oder nicht mehr gilt — und dann gleich, nicht
		// daneben.
		if vw := vorwaermenVon(r.Context()); vw != nil {
			if e := s.antworten.ansehen(k); e == nil || e.stand != store.Stand() || !vonHeute(e.zeit, time.Now()) {
				if e := s.antwortRechnen(h, w.Header().Clone(), r, k); e.status == 0 {
					vw.gerechnet++
				}
			}
			return
		}
		s.vorlageMerken(r)
		if e := s.antworten.holen(k); e != nil && vonHeute(e.zeit, time.Now()) {
			jetzt, hart := store.Stand(), store.StandHart()
			// Nur vom Hintergrund überholt: sofort liefern und für das
			// nächste Mal neu rechnen.
			veraltet := e.stand != jetzt && e.hart == hart && time.Since(e.zeit) >= antwortNachrechnen
			if e.stand == jetzt || e.hart == hart {
				if veraltet && s.antworten.neuRechnen(k, true) {
					// Eigene Messung: Die Zeit des Nachrechnens gehört nicht
					// zu dieser Anfrage (Server-Timing, langsame Anfragen).
					nctx, _ := store.MitMessung(context.WithoutCancel(r.Context()))
					r2 := r.Clone(nctx)
					kopf := w.Header().Clone()
					s.begleitet(func(context.Context) {
						defer s.antworten.neuRechnen(k, false)
						s.antwortRechnen(h, kopf, r2, k)
					})
				}
				antwortSenden(w, e)
				return
			}
		}
		e := s.antwortRechnen(h, w.Header().Clone(), r, k)
		antwortSenden(w, e)
	}
}

// antwortRechnen ruft den Weg und legt die Antwort ab, wenn sie gelang
// und sich während des Rechnens nichts geändert hat.
func (s *Server) antwortRechnen(h http.HandlerFunc, kopf http.Header, r *http.Request, k string) *antwortEintrag {
	vorher, hart := store.Stand(), store.StandHart()
	nr := s.antworten.nummer()
	rec := &antwortAufnahme{kopf: kopf, status: http.StatusOK}
	h(rec, r)
	e := &antwortEintrag{stand: vorher, hart: hart, zeit: time.Now(), kopf: rec.kopf, inhalt: rec.inhalt.Bytes()}
	if rec.status != http.StatusOK {
		// Fehler werden nicht aufbewahrt.
		e.status = rec.status
		return e
	}
	// Hat während des Rechnens nur der Hintergrund geschrieben, gilt die
	// Antwort trotzdem (mit dem Stand von vorher — die nächste Anfrage
	// rechnet sie dann im Hintergrund nach).
	if store.StandHart() == hart {
		s.antworten.ablegenSeit(k, e, nr)
	}
	return e
}

// vonHeute: t liegt am selben Kalendertag (Ortszeit) wie jetzt.
func vonHeute(t, jetzt time.Time) bool {
	t, jetzt = t.Local(), jetzt.Local()
	return t.Year() == jetzt.Year() && t.YearDay() == jetzt.YearDay()
}

func antwortSenden(w http.ResponseWriter, e *antwortEintrag) {
	h := w.Header()
	for k, v := range e.kopf {
		h[k] = v
	}
	if e.status != 0 && e.status != http.StatusOK {
		w.WriteHeader(e.status)
	}
	_, _ = w.Write(e.inhalt)
}

// antwortSchluessel: Konto, Gerät, Sprache der Antwort und Adresse.
func antwortSchluessel(w http.ResponseWriter, r *http.Request) string {
	var b strings.Builder
	if a := accountOf(r); a != nil {
		b.WriteString(a.ID)
	}
	b.WriteByte(0)
	if d := deviceOf(r); d != nil && len(d.TokenHash) > 8 {
		b.WriteString(hex.EncodeToString(d.TokenHash[:8]))
	}
	b.WriteByte(0)
	b.WriteString(spracheVon(w))
	b.WriteByte(0)
	b.WriteString(r.URL.Path)
	b.WriteByte('?')
	b.WriteString(r.URL.RawQuery)
	return b.String()
}

// antwortAufnahme nimmt eine Antwort auf, statt sie zu senden.
type antwortAufnahme struct {
	kopf   http.Header
	status int
	inhalt bytes.Buffer
	raus   bool
}

func (a *antwortAufnahme) Header() http.Header { return a.kopf }
func (a *antwortAufnahme) WriteHeader(code int) {
	if !a.raus {
		a.status, a.raus = code, true
	}
}
func (a *antwortAufnahme) Write(b []byte) (int, error) {
	a.raus = true
	return a.inhalt.Write(b)
}

// ---------------------------------------------------------------- Im Voraus

// antwortVorlage: eine Anfrage, deren Antwort Bobcine im Voraus rechnet —
// welches Gerät (Prüfwert seines Tokens, wie er in der Datenbank steht),
// welcher Weg, welche Abfrage.
type antwortVorlage struct {
	Token   string `json:"t"`
	Pfad    string `json:"p"`
	Abfrage string `json:"q,omitempty"`
	Zuletzt int64  `json:"z"`
}

func (v *antwortVorlage) schluessel() string { return v.Token + "\x00" + v.Pfad + "?" + v.Abfrage }

// vorwaermbar: die Wege, die im Voraus gerechnet werden — Startseite,
// Reihen, Listen samt Buchstabenleiste. /me ist schnell und hängt an der
// Herkunft der Anfrage (zu Hause, unterwegs).
func vorwaermbar(pfad string) bool {
	switch pfad {
	case "/api/v1/home", "/api/v1/collections", "/api/v1/items", "/api/v1/items/letters":
		return true
	}
	return false
}

type vorwaermenKey struct{}

// vorwaermen hängt am Kontext einer im Voraus gerechneten Anfrage: in wessen
// Namen, und wie viele Antworten tatsächlich neu gerechnet wurden.
type vorwaermen struct {
	acc       *store.Account
	dev       *store.Device
	gerechnet int
}

func vorwaermenVon(ctx context.Context) *vorwaermen {
	v, _ := ctx.Value(vorwaermenKey{}).(*vorwaermen)
	return v
}

// vorlageMerken: Diese Anfrage (mit Token im Kopf, auf einem vorwärmbaren
// Weg) wird künftig im Voraus gerechnet. Neue Vorlagen kommen in die Datei
// (die Platte läuft gerade, die Anfrage liest ja); dass eine bekannte
// wieder gebraucht wurde, nur in den Speicher.
func (s *Server) vorlageMerken(r *http.Request) {
	if !vorwaermbar(r.URL.Path) || bearer(r) == "" {
		return
	}
	dev := deviceOf(r)
	if dev == nil || len(dev.TokenHash) != 32 {
		return
	}
	v := &antwortVorlage{Token: hex.EncodeToString(dev.TokenHash), Pfad: r.URL.Path, Abfrage: r.URL.RawQuery,
		Zuletzt: time.Now().Unix()}
	a := &s.antworten
	a.mu.Lock()
	s.vorlagenLadenGesperrt()
	k := v.schluessel()
	if alt := a.vorlagen[k]; alt != nil {
		alt.Zuletzt = v.Zuletzt
		a.mu.Unlock()
		return
	}
	a.vorlagen[k] = v
	a.vorlagenNeu = true
	vorlagenKuerzen(a.vorlagen)
	a.mu.Unlock()
	go s.vorlagenSpeichern()
}

// vorlagenKuerzen wirft zu alte und, über vorlagenHoechstens, die am
// längsten nicht gebrauchten Vorlagen weg.
func vorlagenKuerzen(m map[string]*antwortVorlage) {
	grenze := time.Now().Add(-vorlagenAlter).Unix()
	for k, v := range m {
		if v.Zuletzt < grenze {
			delete(m, k)
		}
	}
	for len(m) > vorlagenHoechstens {
		var aeltester string
		var z int64
		for k, v := range m {
			if aeltester == "" || v.Zuletzt < z {
				aeltester, z = k, v.Zuletzt
			}
		}
		delete(m, aeltester)
	}
}

func (s *Server) vorlagenDatei() string {
	if s.dataDir == "" {
		return ""
	}
	return filepath.Join(s.dataDir, vorlagenDateiName)
}

// vorlagenLadenGesperrt liest die Vorlagen einmal aus der Datei. Ruft nur,
// wer s.antworten.mu hält.
func (s *Server) vorlagenLadenGesperrt() {
	a := &s.antworten
	if a.vorlagenGeladen {
		return
	}
	a.vorlagenGeladen = true
	if a.vorlagen == nil {
		a.vorlagen = map[string]*antwortVorlage{}
	}
	pfad := s.vorlagenDatei()
	if pfad == "" {
		return
	}
	roh, err := os.ReadFile(pfad)
	if err != nil {
		return
	}
	var liste []*antwortVorlage
	if json.Unmarshal(roh, &liste) != nil {
		return
	}
	for _, v := range liste {
		if v != nil && vorwaermbar(v.Pfad) && len(v.Token) == 64 {
			if _, da := a.vorlagen[v.schluessel()]; !da {
				a.vorlagen[v.schluessel()] = v
			}
		}
	}
	vorlagenKuerzen(a.vorlagen)
}

// vorlagenSpeichern schreibt die Vorlagen in die Datei (nur, wer darf: 0600 —
// darin stehen die Prüfwerte der Tokens, wie in der Datenbank).
func (s *Server) vorlagenSpeichern() {
	pfad := s.vorlagenDatei()
	if pfad == "" {
		return
	}
	a := &s.antworten
	a.mu.Lock()
	liste := make([]antwortVorlage, 0, len(a.vorlagen))
	for _, v := range a.vorlagen {
		liste = append(liste, *v)
	}
	a.vorlagenNeu = false
	a.mu.Unlock()
	sort.Slice(liste, func(i, j int) bool { return liste[i].Zuletzt > liste[j].Zuletzt })
	roh, err := json.Marshal(liste)
	if err != nil {
		return
	}
	vorlagenSchreibMu.Lock()
	defer vorlagenSchreibMu.Unlock()
	// Gleich mit 0600 anlegen und erst dann an ihren Platz: Die Datei ist
	// nie, auch nicht kurz, für andere lesbar.
	tmp, err := os.CreateTemp(filepath.Dir(pfad), ".antworten-vorlagen-*")
	if err != nil {
		return
	}
	_ = tmp.Chmod(0o600)
	_, werr := tmp.Write(roh)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), pfad) != nil {
		_ = os.Remove(tmp.Name())
	}
}

var vorlagenSchreibMu sync.Mutex

// vorlagenListe: die Vorlagen, die zuletzt gebrauchten zuerst.
func (s *Server) vorlagenListe() []antwortVorlage {
	a := &s.antworten
	a.mu.Lock()
	defer a.mu.Unlock()
	s.vorlagenLadenGesperrt()
	out := make([]antwortVorlage, 0, len(a.vorlagen))
	for _, v := range a.vorlagen {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Zuletzt > out[j].Zuletzt })
	return out
}

func (s *Server) vorlageWeg(v antwortVorlage) {
	a := &s.antworten
	a.mu.Lock()
	delete(a.vorlagen, v.schluessel())
	a.mu.Unlock()
}

// antwortenVorwaermen rechnet für jede Vorlage die Antwort, wenn die
// gemerkte fehlt oder nicht mehr gilt — eine nach der anderen, hinter der
// Bedienung (store.HintergrundWarten). Gibt zurück, wie viele neu
// gerechnet wurden. Vorlagen, deren Gerät abgemeldet ist, fallen weg.
func (s *Server) antwortenVorwaermen(ctx context.Context) int {
	weg, _ := s.vorwaermWeg.Load().(http.Handler)
	if weg == nil {
		return 0
	}
	ctx = store.Hintergrund(ctx)
	n, entfernt := 0, false
	for _, v := range s.vorlagenListe() {
		if ctx.Err() != nil {
			break
		}
		roh, err := hex.DecodeString(v.Token)
		if err != nil || len(roh) != 32 {
			s.vorlageWeg(v)
			entfernt = true
			continue
		}
		var sum [32]byte
		copy(sum[:], roh)
		acc, dev, err := s.st.TokenStill(ctx, sum)
		if err != nil {
			if ctx.Err() == nil {
				// Abgemeldet, gesperrt, abgelaufen: nichts mehr im Voraus.
				s.vorlageWeg(v)
				entfernt = true
			}
			continue
		}
		store.HintergrundWarten(ctx)
		vw := &vorwaermen{acc: acc, dev: dev}
		adresse := v.Pfad
		if v.Abfrage != "" {
			adresse += "?" + v.Abfrage
		}
		req, err := http.NewRequestWithContext(context.WithValue(ctx, vorwaermenKey{}, vw), http.MethodGet,
			"http://bobcine.invalid"+adresse, nil)
		if err != nil {
			continue
		}
		req.RemoteAddr = "127.0.0.1:0"
		weg.ServeHTTP(&antwortAufnahme{kopf: http.Header{}, status: http.StatusOK}, req)
		n += vw.gerechnet
	}
	if entfernt {
		s.vorlagenSpeichern()
	}
	if n > 0 {
		s.log.Info("Antworten im Voraus gerechnet", "anzahl", n)
	}
	return n
}

// AntwortenWaechter rechnet die gemerkten Antworten im Voraus: einmal kurz
// nach dem Start und danach jedes Mal, wenn sich nach einer Änderung
// (store.StandSignal) antwortRuhe lang nichts mehr getan hat. Kein Takt —
// ohne Änderung geschieht nichts, und die Platten schlafen.
func (s *Server) AntwortenWaechter(ctx context.Context) {
	select {
	case <-time.After(antwortStartPause):
	case <-ctx.Done():
		return
	}
	s.antwortenVorwaermen(ctx)
	for {
		select {
		case <-store.StandSignal():
		case <-ctx.Done():
			return
		}
		ruhe := time.NewTimer(antwortRuhe)
	warten:
		for {
			select {
			case <-store.StandSignal():
				ruhe.Reset(antwortRuhe)
			case <-ruhe.C:
				break warten
			case <-ctx.Done():
				ruhe.Stop()
				return
			}
		}
		s.antwortenVorwaermen(ctx)
	}
}
