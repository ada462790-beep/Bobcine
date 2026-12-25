// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Bobcine Plus und Pro: Lizenz eintragen, Stufe prüfen, Abo erneuern.
//
// Der Schalter BOBCINE_PAYWALL (Vorgabe: aus) entscheidet über alles:
// Solange er aus ist, gilt jeder Server als Pro — es ändert sich nichts
// für die, die Bobcine schon benutzen. Erst wer ihn bewusst einschaltet,
// bekommt Stufen.
//
// Geprüft wird offline: Der Schlüssel ist unterschrieben (internal/lizenz),
// der öffentliche Schlüssel eingebaut. Ins Netz geht der Server nur für
// eine Sache, und nur wenn der Besitzer „automatisch verlängern"
// einschaltet: Läuft ein Abo in weniger als sieben Tagen ab, fragt er
// höchstens einmal am Tag bei BOBCINE_LIZENZ_URL nach einem neuen
// Schlüssel. Gesendet wird nur die Lizenz-ID — nichts darüber, wer was
// schaut, wie viele Profile es gibt oder welche Funktionen laufen.
// Scheitert das (die Adresse gibt es noch nicht, kein Netz), bleibt es
// still beim alten Schlüssel.
//
// Kein Zeitgeber: Ob eine Erneuerung fällig ist, fragt der Server nur,
// wenn ohnehin jemand die Stufe braucht (eine Anfrage an /lizenz oder eine
// gesperrte Funktion). Ein unbenutzter Server bleibt ruhig, die Platten
// schlafen.
//
// Nach dem Ablauf gelten noch 30 Tage Kulanz, danach Gratis. Gelöscht wird
// dabei nichts. Profile über der Grenze bleiben und lassen sich weiter
// öffnen — nur neue lassen sich nicht mehr anlegen. Das ist für alle
// angenehmer als ein Haushalt, in dem plötzlich die Kinder ausgesperrt
// sind, und kostet die Paywall nichts: Wer mehr Profile will, braucht
// trotzdem die Stufe.
//
// Die Server-Bindung ist weich: Ein Schlüssel kann eine Server-Kennung
// tragen (die zeigt die Verwaltung; beim Kauf angeben). Dann gilt er nur
// auf diesem Server. Ohne Kennung gilt er überall — eine Bindung beim
// Eintragen bräuchte eine Verbindung zum Shop, und die verlangt Bobcine
// bewusst nicht. Welche Funktion welche Stufe braucht, steht in
// internal/lizenz/stufen.go.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/lizenz"
	"bobcine/internal/umgebung"
)

const (
	einstLizenz          = "lizenz.schluessel"
	einstLizenzAuto      = "lizenz.automatisch"
	einstLizenzVersuch   = "lizenz.erneuern_versuch"
	einstServerKennung   = "lizenz.server_kennung"
	vorgabeErneuernURL   = "https://bobcine.com/api/lizenz/erneuern"
	vorgabePreiseURL     = "https://bobcine.com/preise"
	erneuernAbstand      = 24 * time.Hour
	erneuernFrist        = 20 * time.Second
	erneuernAntwortMax   = 8 << 10
	codePlusNoetig       = "plus_noetig"
	codeProNoetig        = "pro_noetig"
	statusStufeNoetig    = http.StatusPaymentRequired
	lizenzFehlerFormat   = "format"
	lizenzFehlerSignatur = "unterschrift"
	lizenzFehlerServer   = "anderer_server"
)

// Meldungen (übersetzt über den Katalog, siehe sprache.go).
const (
	plusNoetigText       = "Diese Funktion gehört zu Bobcine Plus. Der Besitzer kann sie in der Verwaltung freischalten."
	proNoetigText        = "Diese Funktion gehört zu Bobcine Pro. Der Besitzer kann sie in der Verwaltung freischalten."
	profilGrenzeText     = "Mit der jetzigen Stufe sind höchstens {n} Profile möglich. Die bestehenden bleiben – für weitere braucht es eine höhere Stufe."
	lizenzFormatText     = "Das ist kein gültiger Bobcine-Schlüssel. Bitte den ganzen Schlüssel einfügen, er beginnt mit BOBC-."
	lizenzSignaturText   = "Dieser Schlüssel ist nicht von Bobcine unterschrieben."
	lizenzFassungText    = "Dieser Schlüssel ist für eine neuere Fassung von Bobcine. Bitte zuerst aktualisieren."
	lizenzServerText     = "Dieser Schlüssel gehört zu einem anderen Server."
	lizenzAbgelaufenText = "Dieser Schlüssel ist abgelaufen."
	lizenzKaputtText     = "Der eingebaute Prüfschlüssel fehlt oder ist beschädigt. Bitte Bobcine neu installieren."
)

// lizenzStelle hält den Stand im Speicher; die Datenbank liest sie einmal.
type lizenzStelle struct {
	mu      sync.Mutex
	geladen bool

	paywall     bool
	oeff        ed25519.PublicKey
	platzhalter bool
	kaputt      bool // eingebauter Schlüssel unlesbar

	lz     *lizenz.Lizenz // eingetragen und gültig unterschrieben
	fehler string         // eingetragen, aber nicht (mehr) gültig: Kennung

	auto           bool
	kennung        string // Server-Kennung (16 Zeichen Base32)
	letzterVersuch time.Time
	laeuft         bool

	erneuernURL string
	preiseURL   string
	client      *http.Client
}

// jetzt: die Uhr der Lizenzen; Tests stellen s.jetzt.
func (s *Server) lizenzJetzt() time.Time { return s.uhr() }

// paywallAus: BOBCINE_PAYWALL ist nicht eingeschaltet.
func paywallAn(wert string) bool {
	switch strings.ToLower(strings.TrimSpace(wert)) {
	case "1", "an", "ein", "ja", "true", "on", "yes":
		return true
	}
	return false
}

// lizenzLaden liest den Stand einmal. Ruft man mit gehaltenem mu.
func (s *Server) lizenzLaden(ctx context.Context) {
	l := &s.lz
	if l.geladen {
		return
	}
	l.geladen = true
	l.paywall = paywallAn(umgebung.Wert("BOBCINE_PAYWALL"))
	l.erneuernURL = strings.TrimSpace(umgebung.Oder("BOBCINE_LIZENZ_URL", vorgabeErneuernURL))
	if strings.EqualFold(l.erneuernURL, "aus") {
		l.erneuernURL = ""
	}
	l.preiseURL = strings.TrimSpace(umgebung.Oder("BOBCINE_PREISE_URL", vorgabePreiseURL))
	if l.client == nil {
		l.client = &http.Client{Timeout: erneuernFrist}
	}
	oeff, platzhalter, err := lizenz.Oeffentlich()
	l.oeff, l.platzhalter, l.kaputt = oeff, platzhalter, err != nil
	if s.log != nil {
		switch {
		case err != nil:
			s.log.Error("Lizenz: eingebauter Prüfschlüssel unlesbar", "err", err)
		case l.paywall && platzhalter:
			s.log.Warn("Lizenz: Paywall an, aber mit dem Platzhalter-Schlüssel — jeder kann sich Lizenzen ausstellen (README.md, „Bobcine Plus und Pro“)")
		}
	}
	if s.st == nil {
		return
	}
	l.kennung = s.st.Setting(ctx, einstServerKennung, "")
	if !lizenz.GueltigeID(l.kennung) {
		l.kennung = lizenz.NeueID()
		_ = s.st.SetSetting(ctx, einstServerKennung, l.kennung)
	}
	l.auto = s.st.Setting(ctx, einstLizenzAuto, "") == "1"
	if n, err := strconv.ParseInt(s.st.Setting(ctx, einstLizenzVersuch, ""), 10, 64); err == nil && n > 0 {
		l.letzterVersuch = time.Unix(n, 0)
	}
	if roh := s.st.Setting(ctx, einstLizenz, ""); roh != "" {
		lz, code := s.lizenzLesen(roh)
		l.lz, l.fehler = lz, code
	}
}

// lizenzLesen prüft einen Schlüssel gegen den eingebauten öffentlichen
// Schlüssel und die Server-Kennung. Zurück: die Lizenz oder eine Kennung
// des Fehlers. Ruft man mit gehaltenem mu (nach lizenzLaden).
func (s *Server) lizenzLesen(roh string) (*lizenz.Lizenz, string) {
	l := &s.lz
	if l.kaputt {
		return nil, lizenzFehlerSignatur
	}
	lz, err := lizenz.Pruefen(l.oeff, roh)
	switch {
	case errors.Is(err, lizenz.ErrUnterschrift):
		return nil, lizenzFehlerSignatur
	case errors.Is(err, lizenz.ErrFassung):
		return nil, "fassung"
	case err != nil:
		return nil, lizenzFehlerFormat
	case lz.Server != "" && lz.Server != l.kennung:
		return nil, lizenzFehlerServer
	}
	return &lz, ""
}

// lizenzStand: die wirksame Stufe jetzt. Ist die Paywall aus, ist alles
// frei (Pro). Stösst nebenbei eine fällige Erneuerung an.
func (s *Server) lizenzStand() (lizenz.Stufe, lizenz.Stand, bool) {
	l := &s.lz
	l.mu.Lock()
	s.lizenzLaden(context.Background())
	stand := lizenz.Wirksam(l.lz, s.lizenzJetzt())
	paywall := l.paywall
	l.mu.Unlock()
	s.erneuernAnstossen()
	if !paywall {
		return lizenz.Pro, stand, false
	}
	return stand.Stufe, stand, true
}

// stufe: kurz für lizenzStand.
func (s *Server) stufe() lizenz.Stufe {
	st, _, _ := s.lizenzStand()
	return st
}

// darf sagt, ob dieser Server Funktion f gerade hat.
func (s *Server) darf(f lizenz.Funktion) bool { return lizenz.Darf(s.stufe(), f) }

// failStufe antwortet mit 402 und der Kennung plus_noetig oder pro_noetig.
func failStufe(w http.ResponseWriter, noetig lizenz.Stufe, f lizenz.Funktion, text string, werte ...any) {
	code := codePlusNoetig
	if noetig >= lizenz.Pro {
		code = codeProNoetig
	}
	writeJSON(w, statusStufeNoetig, map[string]any{
		"error": satzAnfang(tr(w, text, werte...)), "code": code,
		"stufe": noetig.String(), "funktion": string(f)})
}

// failFunktion: die Funktion f fehlt in der jetzigen Stufe.
func failFunktion(w http.ResponseWriter, f lizenz.Funktion) {
	noetig := lizenz.Benoetigt[f]
	if noetig >= lizenz.Pro {
		failStufe(w, noetig, f, proNoetigText)
		return
	}
	failStufe(w, noetig, f, plusNoetigText)
}

// nurMit lässt h nur durch, wenn der Server Funktion f hat — der
// Einstiegspunkt einer Funktion (Gemeinsam schauen, Download vorbereiten).
func (s *Server) nurMit(f lizenz.Funktion, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.darf(f) {
			failFunktion(w, f)
			return
		}
		h(w, r)
	}
}

// NurMitPro steht vor dem Eingang des Vermittlers (cmd/bobcine/fern.go):
// Unterwegs schauen gehört zu Pro. Die Oberfläche selbst und /hello
// bleiben erreichbar, damit Browser und Apps sagen können, warum nichts
// weiter geht.
func (s *Server) NurMitPro(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		frei := !strings.HasPrefix(p, "/api/") || p == "/api/v1/hello" || p == "/api/v1/hello/beweis" || p == "/api/v1/health"
		if !frei && !s.darf(lizenz.Unterwegs) {
			w.Header().Set(kopfSprache, s.anfrageSprache(r))
			failFunktion(w, lizenz.Unterwegs)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// profilPlatz: Lässt sich noch ein Profil anlegen? Sonst antwortet es
// selbst (402) und gibt false.
func (s *Server) profilPlatz(w http.ResponseWriter, r *http.Request) bool {
	st := s.stufe()
	g := lizenz.Grenze(st)
	if g == 0 {
		return true
	}
	konten, err := s.st.Accounts(r.Context())
	if err != nil {
		failErr(w, err)
		return false
	}
	if len(konten) < g {
		return true
	}
	failStufe(w, lizenz.StufeFuerProfile(len(konten)+1), "profile", profilGrenzeText, "n", g)
	return false
}

// ---------------------------------------------------------------- Ansicht

// profilZahlen: wie viele Profile es gibt und wie viele die Stufe erlaubt
// (0 = unbegrenzt).
type profilZahlen struct {
	Anzahl int `json:"anzahl"`
	Grenze int `json:"grenze"`
}

// lizenzKurzAntwort: GET /api/v1/lizenz.
type lizenzKurzAntwort struct {
	Paywall  bool   `json:"paywall"`
	Stufe    string `json:"stufe"` // gratis, plus, pro
	Ultimate bool   `json:"ultimate"`
	Kulanz   bool   `json:"kulanz"`
	// Die Seite mit den Preisen. Die Apps zeigen keine Preise, nur diesen
	// Link — und auf iPhone, iPad und Android nicht einmal den.
	PreiseURL  string            `json:"preiseUrl"`
	Funktionen map[string]string `json:"funktionen"` // Funktion → nötige Stufe
	Frei       map[string]bool   `json:"frei"`       // Funktion → jetzt verfügbar
	// Profilgrenzen je Stufe (0 = unbegrenzt), für das Blatt mit dem Nutzen.
	Grenzen map[string]int `json:"grenzen"`
	// Nur für die Verwaltung.
	Profile *profilZahlen `json:"profile,omitempty"`
}

// lizenzDaten: die eingetragene Lizenz, wie die Verwaltung sie sieht.
type lizenzDaten struct {
	ID          string     `json:"id"`
	Stufe       string     `json:"stufe"`
	Ausgestellt time.Time  `json:"ausgestellt"`
	GueltigBis  *time.Time `json:"gueltigBis,omitempty"` // fehlt = ohne Ablauf
	Gebunden    bool       `json:"gebunden"`
	Ultimate    bool       `json:"ultimate"`
}

// lizenzAnsichtAntwort: GET/PUT /api/v1/admin/lizenz.
type lizenzAnsichtAntwort struct {
	lizenzKurzAntwort
	Automatisch      bool         `json:"automatisch"`
	ErneuernMoeglich bool         `json:"erneuernMoeglich"`
	ServerKennung    string       `json:"serverKennung"`
	Platzhalter      bool         `json:"platzhalter"`
	Abgelaufen       bool         `json:"abgelaufen"`
	KulanzBis        *time.Time   `json:"kulanzBis,omitempty"`
	LetzterVersuch   *time.Time   `json:"letzterVersuch,omitempty"`
	Fehler           string       `json:"fehler,omitempty"` // Kennung: unterschrift, anderer_server …
	Lizenz           *lizenzDaten `json:"lizenz,omitempty"`
}

func (s *Server) kurzAntwort(ctx context.Context, st lizenz.Stufe, stand lizenz.Stand, paywall, verwaltung bool) lizenzKurzAntwort {
	s.lz.mu.Lock()
	ultimate := paywall && s.lz.lz != nil && s.lz.lz.Ultimate() && st == lizenz.Pro
	preise := s.lz.preiseURL
	s.lz.mu.Unlock()
	out := lizenzKurzAntwort{
		Paywall: paywall, Stufe: st.String(), Ultimate: ultimate, Kulanz: paywall && stand.Kulanz,
		PreiseURL: preise, Funktionen: map[string]string{}, Frei: map[string]bool{},
		Grenzen: map[string]int{"gratis": lizenz.Grenze(lizenz.Gratis),
			"plus": lizenz.Grenze(lizenz.Plus), "pro": lizenz.Grenze(lizenz.Pro)},
	}
	for f, noetig := range lizenz.Benoetigt {
		out.Funktionen[string(f)] = noetig.String()
		out.Frei[string(f)] = lizenz.Darf(st, f)
	}
	if verwaltung {
		p := profilZahlen{Grenze: lizenz.Grenze(st)}
		if konten, err := s.st.Accounts(ctx); err == nil {
			p.Anzahl = len(konten)
		}
		out.Profile = &p
	}
	return out
}

// lizenzKurz: GET /api/v1/lizenz — für alle Apps: welche Stufe gilt und
// welche Funktion frei ist. Ohne Lizenz-ID, ohne Ablauf (das sieht nur
// die Verwaltung).
func (s *Server) lizenzKurz(w http.ResponseWriter, r *http.Request) {
	st, stand, paywall := s.lizenzStand()
	a := accountOf(r)
	ok(w, s.kurzAntwort(r.Context(), st, stand, paywall, a != nil && a.IsAdmin))
}

// adminLizenz: GET /api/v1/admin/lizenz — der ganze Stand für die
// Verwaltung.
func (s *Server) adminLizenz(w http.ResponseWriter, r *http.Request) {
	ok(w, s.lizenzAnsicht(r.Context()))
}

func (s *Server) lizenzAnsicht(ctx context.Context) lizenzAnsichtAntwort {
	st, stand, paywall := s.lizenzStand()
	out := lizenzAnsichtAntwort{lizenzKurzAntwort: s.kurzAntwort(ctx, st, stand, paywall, true)}
	l := &s.lz
	l.mu.Lock()
	defer l.mu.Unlock()
	out.Automatisch = l.auto
	out.ErneuernMoeglich = l.erneuernURL != ""
	out.ServerKennung = kennungLesbar(l.kennung)
	out.Platzhalter = l.platzhalter
	out.Kulanz = stand.Kulanz
	out.Abgelaufen = stand.Abgelaufen
	if !stand.KulanzBis.IsZero() {
		k := stand.KulanzBis
		out.KulanzBis = &k
	}
	out.Fehler = l.fehler
	if l.kaputt {
		out.Fehler = "pruefschluessel"
	}
	if !l.letzterVersuch.IsZero() {
		v := l.letzterVersuch.UTC()
		out.LetzterVersuch = &v
	}
	if l.lz != nil {
		d := lizenzDaten{ID: l.lz.ID, Stufe: l.lz.Stufe.String(), Ausgestellt: l.lz.Ausgestellt,
			Gebunden: l.lz.Server != "", Ultimate: l.lz.Ultimate()}
		if !l.lz.Unbegrenzt() {
			bis := l.lz.GueltigBis
			d.GueltigBis = &bis
		}
		out.Lizenz = &d
	}
	return out
}

// kennungLesbar: ABCD-EFGH-IJKL-MNOP.
func kennungLesbar(k string) string {
	var b strings.Builder
	for i, r := range k {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// nurBesitzer: Lizenz eintragen und entfernen darf nur der Besitzer
// selbst — nicht ein Mitverwalter mit Vollzugriff.
func nurBesitzer(w http.ResponseWriter, r *http.Request) bool {
	if a := accountOf(r); a == nil || !a.IsOwner {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return false
	}
	return true
}

// adminLizenzSetzen: PUT /api/v1/admin/lizenz {"schluessel"} — prüft
// offline und speichert.
func (s *Server) adminLizenzSetzen(w http.ResponseWriter, r *http.Request) {
	if !nurBesitzer(w, r) {
		return
	}
	var in struct {
		Schluessel string `json:"schluessel"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	roh := lizenz.Bereinigen(in.Schluessel)
	l := &s.lz
	l.mu.Lock()
	s.lizenzLaden(r.Context())
	lz, code := s.lizenzLesen(roh)
	if code == "" && lizenz.Wirksam(lz, s.lizenzJetzt()).Abgelaufen {
		code = "abgelaufen"
	}
	if code != "" {
		l.mu.Unlock()
		text := map[string]string{
			lizenzFehlerFormat: lizenzFormatText, lizenzFehlerSignatur: lizenzSignaturText,
			"fassung": lizenzFassungText, lizenzFehlerServer: lizenzServerText, "abgelaufen": lizenzAbgelaufenText,
		}[code]
		if l.kaputt {
			text = lizenzKaputtText
		}
		failCode(w, http.StatusBadRequest, "lizenz_"+code, text)
		return
	}
	if err := s.st.SetSetting(r.Context(), einstLizenz, roh); err != nil {
		l.mu.Unlock()
		failErr(w, err)
		return
	}
	l.lz, l.fehler = lz, ""
	l.mu.Unlock()
	s.st.Log(r.Context(), "info", "lizenz", "Lizenz eingetragen: "+strings.ToUpper(lz.Stufe.String()))
	s.antworten.leeren()
	ok(w, s.lizenzAnsicht(r.Context()))
}

// adminLizenzEntfernen: DELETE /api/v1/admin/lizenz.
func (s *Server) adminLizenzEntfernen(w http.ResponseWriter, r *http.Request) {
	if !nurBesitzer(w, r) {
		return
	}
	l := &s.lz
	l.mu.Lock()
	s.lizenzLaden(r.Context())
	err := s.st.SetSetting(r.Context(), einstLizenz, "")
	if err == nil {
		l.lz, l.fehler = nil, ""
	}
	l.mu.Unlock()
	if err != nil {
		failErr(w, err)
		return
	}
	s.st.Log(r.Context(), "info", "lizenz", "Lizenz entfernt")
	s.antworten.leeren()
	w.WriteHeader(http.StatusNoContent)
}

// adminLizenzAutomatisch: PUT /api/v1/admin/lizenz/automatisch {"an"}.
func (s *Server) adminLizenzAutomatisch(w http.ResponseWriter, r *http.Request) {
	if !nurBesitzer(w, r) {
		return
	}
	var in struct {
		An bool `json:"an"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	v := "0"
	if in.An {
		v = "1"
	}
	l := &s.lz
	l.mu.Lock()
	s.lizenzLaden(r.Context())
	err := s.st.SetSetting(r.Context(), einstLizenzAuto, v)
	if err == nil {
		l.auto = in.An
	}
	l.mu.Unlock()
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, s.lizenzAnsicht(r.Context()))
}

// ---------------------------------------------------------------- Erneuern

// erneuernAnstossen holt einen neuen Schlüssel, wenn alles zutrifft:
// automatisch verlängern ist an, ein Abo läuft in weniger als sieben Tagen
// ab (oder ist abgelaufen), der letzte Versuch ist über einen Tag her, und
// es läuft nicht schon einer.
func (s *Server) erneuernAnstossen() {
	l := &s.lz
	l.mu.Lock()
	jetzt := s.lizenzJetzt()
	if !l.auto || l.lz == nil || l.erneuernURL == "" || l.laeuft || s.st == nil ||
		!l.lz.ErneuernFaellig(jetzt) || (!l.letzterVersuch.IsZero() && jetzt.Sub(l.letzterVersuch) < erneuernAbstand) {
		l.mu.Unlock()
		return
	}
	l.laeuft = true
	l.letzterVersuch = jetzt
	id, url, client := l.lz.ID, l.erneuernURL, l.client
	l.mu.Unlock()

	s.begleitetMit(s.hintergrund(), func(ctx context.Context) {
		// Der Versuch zählt auch, wenn Bobcine gleich neu startet: höchstens
		// einmal am Tag, nicht bei jedem Start.
		_ = s.st.SetSetting(ctx, einstLizenzVersuch, strconv.FormatInt(jetzt.Unix(), 10))
		neu, err := lizenzHolen(ctx, client, url, id)
		l.mu.Lock()
		defer l.mu.Unlock()
		l.laeuft = false
		if err != nil || neu == "" {
			if s.log != nil {
				s.log.Debug("Lizenz: Erneuern ging nicht (wird still übergangen)", "err", err)
			}
			return
		}
		lz, code := s.lizenzLesen(neu)
		if code != "" || lz.ID != id || l.lz == nil || l.lz.ID != id {
			return
		}
		if !lz.Unbegrenzt() && !l.lz.Unbegrenzt() && !lz.GueltigBis.After(l.lz.GueltigBis) {
			return // nichts Neues
		}
		if err := s.st.SetSetting(ctx, einstLizenz, lizenz.Bereinigen(neu)); err != nil {
			return
		}
		l.lz, l.fehler = lz, ""
		s.st.Log(ctx, "info", "lizenz", "Lizenz automatisch verlängert")
	})
}

// lizenzHolen fragt den Shop nach einem neuen Schlüssel. Gesendet wird
// nur {"lizenz": "<ID>"}; erwartet {"schluessel": "BOBC-…"}.
func lizenzHolen(ctx context.Context, client *http.Client, url, id string) (string, error) {
	rumpf, _ := json.Marshal(map[string]string{"lizenz": id})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(rumpf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	// Kein Name, keine Fassung: Der Shop braucht nur die Lizenz-ID.
	req.Header.Set("User-Agent", "Bobcine")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, erneuernAntwortMax))
		return "", errors.New("antwort " + resp.Status)
	}
	var out struct {
		Schluessel string `json:"schluessel"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, erneuernAntwortMax)).Decode(&out); err != nil {
		return "", err
	}
	return out.Schluessel, nil
}

// routenLizenz hängt die Wege an (api.go).
func (s *Server) routenLizenz(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/lizenz", s.requireAuth(s.lizenzKurz))
	mux.Handle("GET /api/v1/admin/lizenz", s.requireAdmin(s.adminLizenz))
	mux.Handle("PUT /api/v1/admin/lizenz", s.requireOwner(s.adminLizenzSetzen))
	mux.Handle("DELETE /api/v1/admin/lizenz", s.requireOwner(s.adminLizenzEntfernen))
	mux.Handle("PUT /api/v1/admin/lizenz/automatisch", s.requireOwner(s.adminLizenzAutomatisch))
}

// hardwareFreigabe: Die Hardware-Beschleunigung fragt bei jedem Umwandeln
// hier nach (stream.Hardware.Freigabe). Ohne Plus wandelt Bobcine in
// Software um — abspielen geht weiter.
func (s *Server) hardwareFreigabe() bool { return s.darf(lizenz.HardwareUmwandlung) }
