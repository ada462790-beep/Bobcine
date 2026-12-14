// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Bewertungen mit TMDb und Trakt abgleichen (Issue #10) — die Wege.
//
// Alles hier gilt dem angemeldeten Profil selbst: Die Wege tragen keine
// Kennung eines Kontos, also kann niemand — auch nicht der Besitzer —
// einen Dienst für ein anderes Profil verbinden, dessen Stand sehen oder
// es trennen. Kinderprofile verbinden keine Dienste. Die Verwaltung
// erfährt nur, ob ein Profil verbunden ist (adminAccounts), nie, was es
// bewertet hat.
//
// Tokens bleiben im Server (store/bewertung_dienste.go); hinaus geht nur,
// ob verbunden, mit welchem Namen beim Dienst, in welchem Modus und wann
// zuletzt geholt.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bobcine/internal/abgleich"
	"bobcine/internal/store"
	"bobcine/internal/umgebung"
)

// Die App-Kennung für Trakt, wenn sie nicht aus der Umgebung kommt
// (Verwaltung › Metadaten, nur der Besitzer).
const (
	keyTraktID     = "abgleich.trakt_id"
	keyTraktGeheim = "abgleich.trakt_geheim"
)

// abgleichStelle: was der Abgleich im Speicher hält.
type abgleichStelle struct {
	mu sync.Mutex
	// Angefangene Anmeldungen je Profil — das Anfrage-Token von TMDb und
	// der Gerätecode von Trakt bleiben im Server.
	tmdbAnfragen map[string]tmdbAnfrage
	traktCodes   map[string]traktAnfrage
	// laeuft: Profil+Dienst, deren Abgleich gerade läuft.
	laeuft map[string]bool

	// Der Ausgang (abgleich_lauf.go): ein Wecker für den einen Sender.
	wecker      chan struct{}
	senderStart sync.Once
	// Wann der Hausmeister zuletzt nach Ausgang und fälligem Holen sah.
	ausgangGeprueft time.Time
	holenGeprueft   time.Time
	holenLaeuft     atomic.Bool
}

type tmdbAnfrage struct {
	token string
	bis   time.Time
}

type traktAnfrage struct {
	code          *abgleich.Geraetecode
	naechsteFrage time.Time
}

func (a *abgleichStelle) init() {
	if a.tmdbAnfragen == nil {
		a.tmdbAnfragen = map[string]tmdbAnfrage{}
		a.traktCodes = map[string]traktAnfrage{}
		a.laeuft = map[string]bool{}
		a.wecker = make(chan struct{}, 1)
	}
}

// tmdbAbgleich: TMDb mit dem Schlüssel des Servers; nil ohne Schlüssel.
func (s *Server) tmdbAbgleich(ctx context.Context) *abgleich.TMDb {
	k := s.st.Setting(ctx, keyTMDb, "")
	if k == "" {
		return nil
	}
	return abgleich.NeuTMDb(k, umgebung.Wert("BOBCINE_TMDB_URL"), umgebung.Wert("BOBCINE_TMDB_WEB_URL"))
}

// traktZugang: die App-Kennung für Trakt — aus der Umgebung, sonst aus der
// Verwaltung. ausUmgebung: Die Verwaltung kann sie dann nicht ändern.
func (s *Server) traktZugang(ctx context.Context) (id, geheim string, ausUmgebung bool) {
	id, idDa := umgebung.Suchen("BOBCINE_TRAKT_CLIENT_ID")
	geheim, gDa := umgebung.Suchen("BOBCINE_TRAKT_CLIENT_SECRET")
	if idDa && gDa {
		return id, geheim, true
	}
	return s.st.Setting(ctx, keyTraktID, ""), s.st.Setting(ctx, keyTraktGeheim, ""), false
}

// traktAbgleich: Trakt mit der App-Kennung; nil, wenn keine eingerichtet ist.
func (s *Server) traktAbgleich(ctx context.Context) *abgleich.Trakt {
	id, geheim, _ := s.traktZugang(ctx)
	if id == "" || geheim == "" {
		return nil
	}
	return abgleich.NeuTrakt(id, geheim, umgebung.Wert("BOBCINE_TRAKT_URL"), s.version)
}

// dienstAusWeg: der Dienst aus dem Weg — oder 404.
func dienstAusWeg(w http.ResponseWriter, r *http.Request) (string, bool) {
	d := r.PathValue("dienst")
	if !store.DienstGueltig(d) {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return "", false
	}
	return d, true
}

// keinKind: Kinderprofile verbinden keine Dienste.
func keinKind(w http.ResponseWriter, r *http.Request) bool {
	if acc := accountOf(r); acc == nil || acc.IsKid {
		fail(w, http.StatusForbidden, "Kinderprofile können keine Dienste verbinden.")
		return false
	}
	return true
}

// dienstAnsicht: was das Profil über seine Verbindung sieht.
type dienstAnsicht struct {
	Dienst     string `json:"dienst"`
	Name       string `json:"name"`
	Verfuegbar bool   `json:"verfuegbar"`
	// Grund: warum nicht verfügbar (fehlt_schluessel, fehlt_app).
	Grund      string `json:"grund,omitempty"`
	Verbunden  bool   `json:"verbunden"`
	Konto      string `json:"konto,omitempty"`
	Modus      string `json:"modus,omitempty"`
	GeholtAm   string `json:"geholtAm,omitempty"`
	Fehler     string `json:"fehler,omitempty"`
	Ausstehend int    `json:"ausstehend,omitempty"`
	Laeuft     bool   `json:"laeuft,omitempty"`
}

func (s *Server) abgleichStand(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc := accountOf(r)
	verb, err := s.st.DienstVerbindungen(ctx, acc.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	je := map[string]store.DienstVerbindung{}
	for _, v := range verb {
		je[v.Dienst] = v
	}
	s.abgleich.mu.Lock()
	s.abgleich.init()
	laeuft := map[string]bool{}
	for _, d := range []string{store.DienstTMDb, store.DienstTrakt} {
		laeuft[d] = s.abgleich.laeuft[acc.ID+"|"+d]
	}
	s.abgleich.mu.Unlock()

	out := []dienstAnsicht{}
	for _, d := range []string{store.DienstTMDb, store.DienstTrakt} {
		a := dienstAnsicht{Dienst: d, Name: map[string]string{store.DienstTMDb: "TMDb", store.DienstTrakt: "Trakt"}[d]}
		switch {
		case d == store.DienstTMDb && s.st.Setting(ctx, keyTMDb, "") == "":
			a.Grund = "fehlt_schluessel"
		case d == store.DienstTrakt && s.traktAbgleich(ctx) == nil:
			a.Grund = "fehlt_app"
		default:
			a.Verfuegbar = true
		}
		if v, da := je[d]; da {
			a.Verbunden = true
			a.Konto, a.Modus, a.Fehler = v.KontoName, v.Modus, v.Fehler
			if v.GeholtAm > 0 {
				a.GeholtAm = time.Unix(v.GeholtAm, 0).UTC().Format("2006-01-02")
			}
			a.Ausstehend = s.st.AusgangZahl(ctx, acc.ID, d)
			a.Laeuft = laeuft[d]
		}
		out = append(out, a)
	}
	ok(w, map[string]any{"dienste": out, "kind": acc.IsKid})
}

// abgleichVerbinden beginnt die Anmeldung beim Dienst.
//
//	TMDb:  {"adresse": "https://www.themoviedb.org/authenticate/…"} — dort
//	       bestätigen, danach „pruefen".
//	Trakt: {"code": "ABCD1234", "adresse": "https://trakt.tv/activate",
//	       "abstand": 5, "ablauf": 600} — den Code dort eingeben, derweil
//	       alle „abstand" Sekunden „pruefen".
func (s *Server) abgleichVerbinden(w http.ResponseWriter, r *http.Request) {
	d, gut := dienstAusWeg(w, r)
	if !gut || !keinKind(w, r) {
		return
	}
	ctx, fertig := context.WithTimeout(r.Context(), 20*time.Second)
	defer fertig()
	acc := accountOf(r)
	switch d {
	case store.DienstTMDb:
		t := s.tmdbAbgleich(ctx)
		if t == nil {
			fail(w, http.StatusConflict, "Für TMDb fehlt auf diesem Server der Schlüssel. Der Besitzer trägt ihn unter Verwaltung › Metadaten ein.")
			return
		}
		token, err := t.AnfrageToken(ctx)
		if err != nil {
			s.log.Warn("TMDb-Anmeldung", "err", err)
			fail(w, http.StatusBadGateway, "TMDb ist gerade nicht erreichbar. Bitte später noch einmal.")
			return
		}
		s.abgleich.mu.Lock()
		s.abgleich.init()
		s.abgleich.tmdbAnfragen[acc.ID] = tmdbAnfrage{token: token, bis: time.Now().Add(55 * time.Minute)}
		s.abgleich.mu.Unlock()
		ok(w, map[string]any{"adresse": t.BestaetigenAdresse(token)})
	case store.DienstTrakt:
		t := s.traktAbgleich(ctx)
		if t == nil {
			fail(w, http.StatusConflict, "Für Trakt ist auf diesem Server keine App eingerichtet. Der Besitzer trägt sie unter Verwaltung › Metadaten ein.")
			return
		}
		c, err := t.GeraetecodeHolen(ctx)
		if err != nil {
			s.log.Warn("Trakt-Anmeldung", "err", err)
			fail(w, http.StatusBadGateway, "Trakt ist gerade nicht erreichbar. Bitte später noch einmal.")
			return
		}
		s.abgleich.mu.Lock()
		s.abgleich.init()
		s.abgleich.traktCodes[acc.ID] = traktAnfrage{code: c}
		s.abgleich.mu.Unlock()
		ok(w, map[string]any{"code": c.Code, "adresse": c.Adresse,
			"abstand": int(c.Abstand / time.Second), "ablauf": int(time.Until(c.Ablauf) / time.Second)})
	}
}

// abgleichPruefen: Hat die Person beim Dienst bestätigt? Dann ist das
// Profil verbunden, und der erste Abgleich läuft im Hintergrund an.
// Antwort: {"verbunden": true} oder {"warten": true}.
func (s *Server) abgleichPruefen(w http.ResponseWriter, r *http.Request) {
	d, gut := dienstAusWeg(w, r)
	if !gut || !keinKind(w, r) {
		return
	}
	ctx, fertig := context.WithTimeout(r.Context(), 20*time.Second)
	defer fertig()
	acc := accountOf(r)
	var v store.DienstVerbindung
	switch d {
	case store.DienstTMDb:
		s.abgleich.mu.Lock()
		s.abgleich.init()
		a, da := s.abgleich.tmdbAnfragen[acc.ID]
		s.abgleich.mu.Unlock()
		t := s.tmdbAbgleich(ctx)
		if !da || time.Now().After(a.bis) || t == nil {
			fail(w, http.StatusConflict, "Die Anmeldung ist abgelaufen. Bitte noch einmal verbinden.")
			return
		}
		sitzung, err := t.SitzungAnlegen(ctx, a.token)
		if errors.Is(err, abgleich.ErrNochNicht) {
			ok(w, map[string]any{"warten": true})
			return
		}
		if err != nil {
			s.log.Warn("TMDb-Anmeldung", "err", err)
			fail(w, http.StatusBadGateway, "TMDb ist gerade nicht erreichbar. Bitte später noch einmal.")
			return
		}
		id, name, err := t.Konto(ctx, sitzung)
		if err != nil {
			_ = t.Abmelden(ctx, sitzung)
			s.log.Warn("TMDb-Konto", "err", err)
			fail(w, http.StatusBadGateway, "TMDb ist gerade nicht erreichbar. Bitte später noch einmal.")
			return
		}
		v = store.DienstVerbindung{Dienst: d, Modus: store.ModusBeides, Token: sitzung, Konto: id, KontoName: name}
		s.abgleich.mu.Lock()
		delete(s.abgleich.tmdbAnfragen, acc.ID)
		s.abgleich.mu.Unlock()
	case store.DienstTrakt:
		s.abgleich.mu.Lock()
		s.abgleich.init()
		a, da := s.abgleich.traktCodes[acc.ID]
		zuFrueh := da && time.Now().Before(a.naechsteFrage)
		if da && !zuFrueh {
			a.naechsteFrage = time.Now().Add(a.code.Abstand)
			s.abgleich.traktCodes[acc.ID] = a
		}
		s.abgleich.mu.Unlock()
		t := s.traktAbgleich(ctx)
		if !da || time.Now().After(a.code.Ablauf) || t == nil {
			fail(w, http.StatusConflict, "Die Anmeldung ist abgelaufen. Bitte noch einmal verbinden.")
			return
		}
		// Trakt will nicht öfter gefragt werden als vereinbart.
		if zuFrueh {
			ok(w, map[string]any{"warten": true})
			return
		}
		tok, err := t.TokenAbfragen(ctx, a.code.Geheim)
		switch {
		case errors.Is(err, abgleich.ErrNochNicht), errors.Is(err, abgleich.ErrLangsamer):
			ok(w, map[string]any{"warten": true})
			return
		case errors.Is(err, abgleich.ErrAbgelehnt):
			s.traktCodeVergessen(acc.ID)
			fail(w, http.StatusConflict, "Die Anmeldung wurde bei Trakt abgelehnt.")
			return
		case errors.Is(err, abgleich.ErrAbgelaufen):
			s.traktCodeVergessen(acc.ID)
			fail(w, http.StatusConflict, "Die Anmeldung ist abgelaufen. Bitte noch einmal verbinden.")
			return
		case err != nil:
			s.log.Warn("Trakt-Anmeldung", "err", err)
			fail(w, http.StatusBadGateway, "Trakt ist gerade nicht erreichbar. Bitte später noch einmal.")
			return
		}
		name, err := t.Benutzer(ctx, tok.Zugang)
		if err != nil {
			s.log.Warn("Trakt-Konto", "err", err)
			name = ""
		}
		v = store.DienstVerbindung{Dienst: d, Modus: store.ModusBeides, Token: tok.Zugang, Erneuern: tok.Erneuern,
			Ablauf: tok.Ablauf.Unix(), Konto: name, KontoName: name}
		if tok.Ablauf.IsZero() {
			v.Ablauf = 0
		}
		s.traktCodeVergessen(acc.ID)
	}
	if err := s.st.DienstVerbinden(r.Context(), acc.ID, v); err != nil {
		failErr(w, err)
		return
	}
	s.st.Log(r.Context(), "info", "abgleich", "Ein Profil hat "+d+" verbunden")
	// Der erste Abgleich: im Hintergrund, die Antwort wartet nicht.
	s.abgleichStarten(acc.ID, d)
	ok(w, map[string]any{"verbunden": true})
}

func (s *Server) traktCodeVergessen(konto string) {
	s.abgleich.mu.Lock()
	delete(s.abgleich.traktCodes, konto)
	s.abgleich.mu.Unlock()
}

// abgleichModus: {"modus": "senden" | "holen" | "beides"}.
func (s *Server) abgleichModus(w http.ResponseWriter, r *http.Request) {
	d, gut := dienstAusWeg(w, r)
	if !gut {
		return
	}
	var in struct {
		Modus string `json:"modus"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !store.ModusGueltig(in.Modus) {
		fail(w, http.StatusBadRequest, "Modus: senden, holen oder beides.")
		return
	}
	if err := s.st.DienstModusSetzen(r.Context(), accountOf(r).ID, d, in.Modus); err != nil {
		failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// abgleichJetzt: „Jetzt abgleichen" — läuft im Hintergrund; der Stand
// (abgleichStand) zeigt, wann es fertig ist.
func (s *Server) abgleichJetzt(w http.ResponseWriter, r *http.Request) {
	d, gut := dienstAusWeg(w, r)
	if !gut {
		return
	}
	acc := accountOf(r)
	if _, err := s.st.DienstVerbindung(r.Context(), acc.ID, d); err != nil {
		failErr(w, err)
		return
	}
	s.abgleichStarten(acc.ID, d)
	writeJSON(w, http.StatusAccepted, map[string]any{"laeuft": true})
}

// abgleichTrennen: Token löschen und beim Dienst abmelden. Gelingt das
// Abmelden nicht (Dienst nicht erreichbar), ist die Verbindung in Bobcine
// trotzdem weg — das Token gibt es danach nirgends mehr bei uns.
func (s *Server) abgleichTrennen(w http.ResponseWriter, r *http.Request) {
	d, gut := dienstAusWeg(w, r)
	if !gut {
		return
	}
	acc := accountOf(r)
	ctx := r.Context()
	v, err := s.st.DienstVerbindung(ctx, acc.ID, d)
	if errors.Is(err, store.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.DienstTrennen(ctx, acc.ID, d); err != nil {
		failErr(w, err)
		return
	}
	actx, fertig := context.WithTimeout(ctx, 10*time.Second)
	defer fertig()
	var abmelden error
	switch d {
	case store.DienstTMDb:
		if t := s.tmdbAbgleich(actx); t != nil {
			abmelden = t.Abmelden(actx, v.Token)
		}
	case store.DienstTrakt:
		if t := s.traktAbgleich(actx); t != nil {
			abmelden = t.Widerrufen(actx, v.Token)
		}
	}
	if abmelden != nil {
		s.log.Warn("Abmelden beim Dienst", "dienst", d, "err", abmelden)
	}
	s.st.Log(ctx, "info", "abgleich", "Ein Profil hat "+d+" getrennt")
	ok(w, map[string]any{"abgemeldet": abmelden == nil})
}

// traktVerwaltung: Stand der App-Kennung für die Verwaltung — nie das
// Geheimnis selbst.
func (s *Server) traktVerwaltung(ctx context.Context) map[string]any {
	id, geheim, ausUmgebung := s.traktZugang(ctx)
	return map[string]any{"configured": id != "" && geheim != "", "ausUmgebung": ausUmgebung}
}

// traktSetzen: App-Kennung aus der Verwaltung (nur der Besitzer, über
// adminSetMetaSources). Leere Werte löschen sie.
func (s *Server) traktSetzen(ctx context.Context, id, geheim *string) error {
	if id != nil {
		if err := s.st.SetSetting(ctx, keyTraktID, strings.TrimSpace(*id)); err != nil {
			return err
		}
	}
	if geheim != nil {
		if err := s.st.SetSetting(ctx, keyTraktGeheim, strings.TrimSpace(*geheim)); err != nil {
			return err
		}
	}
	return nil
}
