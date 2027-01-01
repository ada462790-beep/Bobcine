// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Die Adressen von unterwegs, die Bobcine den Apps nennt.
//
// Früher war das eine einzige, und oft eine geratene: Aus dem blossen Namen
// in BOBCINE_HOSTS wurde „https://name", auch wenn im Router Port 8097
// weitergeleitet war. Auf 443 antwortete dort nie jemand, und die Apps luden
// endlos. Jetzt gilt:
//
//   - Was schon funktioniert hat, kommt zuerst (fernBewiesen). Als Beweis
//     zählt nur, was sich nicht fälschen lässt: die Anfrage eines
//     angemeldeten Geräts von unterwegs, oder der Code der Testseite. Der
//     Host-Kopf allein genügt nicht — den setzt jeder, wie er will.
//   - Kam unter einem erlaubten Namen schon jemand direkt am eigenen Port
//     an, ist die Portfreigabe da; dieser Port kommt dann vor dem üblichen.
//   - Der Rest sind Möglichkeiten in vernünftiger Reihenfolge. Die Apps
//     probieren alle gleichzeitig.
//
// Gespeichert wird eine bewiesene Adresse nur, wenn sie neu ist oder an
// einem anderen Tag zuletzt ging — höchstens einmal am Tag, und nur, wenn
// ohnehin gerade jemand schaut.

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"bobcine/internal/store"
	"bobcine/internal/umgebung"
)

const (
	// keyFernSchalter: der Schalter „Von unterwegs schauen" — „an", „aus"
	// oder leer (nie angefasst: an, sobald eine Adresse bekannt ist).
	keyFernSchalter = "fern.schalter"
	// keyFernBewiesen: die Adressen, die funktioniert haben (JSON).
	keyFernBewiesen = "fern.bewiesen"
)

const (
	fernAdressenMax = 6
	fernBewiesenMax = 8
	// fernFrisch: So lange gilt eine Adresse ohne neue Anfrage noch als
	// „funktioniert". Danach kann sich im Router viel geändert haben.
	fernFrisch = 14 * 24 * time.Hour
)

// fernStelle: der Stand des direkten Wegs im Speicher.
type fernStelle struct {
	mu       sync.Mutex
	geladen  bool
	schalter string
	bewiesen []fernBeweis

	// Von cmd/bobcine: eigener Port und Zertifikat (SetzeEingang).
	port       string
	nurHier    bool // hört nur auf 127.0.0.1, etwa hinter einem Reverse-Proxy
	zertifikat func() (abdruck string, eigenes bool)
	trennen    func() // SetzeFremdeTrennen

	// Testseite, Selbsttest und Router (fern_direkt.go, fern_test_seite.go).
	test     fernTest
	selbst   map[string]selbstErgebnis
	pruefung bool // ein Durchgang läuft
	router   fernRouter
}

// fernBeweis: eine Adresse, unter der Bobcine von unterwegs erreicht wurde.
type fernBeweis struct {
	Adresse string `json:"a"`
	Tag     string `json:"t"` // zuletzt, 2006-01-02 (UTC); leer: zählt nicht mehr als frisch
	// Proxy: über einen Reverse-Proxy, nicht über eine Portfreigabe.
	Proxy bool `json:"p,omitempty"`
}

// SetzeEingang nennt den eigenen Port (aus BOBCINE_ADDR) und das Zertifikat
// am gemeinsamen Eingang: Fingerabdruck in Hex und ob es selbst ausgestellt
// ist. nil: Dieser Port spricht gerade kein HTTPS.
func (s *Server) SetzeEingang(addr string, zertifikat func() (abdruck string, eigenes bool)) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		port = ""
	}
	ip := net.ParseIP(host)
	s.fern.mu.Lock()
	s.fern.nurHier = host == "localhost" || ip != nil && ip.IsLoopback()
	s.fern.port, s.fern.zertifikat = port, zertifikat
	s.fern.mu.Unlock()
}

// SetzeFremdeTrennen nennt die Funktion, die alle Verbindungen aus dem
// Internet trennt (eingang.Teiler) — fürs Ausschalten.
func (s *Server) SetzeFremdeTrennen(f func()) {
	s.fern.mu.Lock()
	s.fern.trennen = f
	s.fern.mu.Unlock()
}

// zertifikatAbdruck: der Fingerabdruck am gemeinsamen Eingang, leer ohne.
func (s *Server) zertifikatAbdruck() string {
	a, _ := s.zertifikatStand()
	return a
}

func (s *Server) zertifikatStand() (string, bool) {
	s.fern.mu.Lock()
	f := s.fern.zertifikat
	s.fern.mu.Unlock()
	if f == nil {
		return "", false
	}
	return f()
}

// ctxZertifikat: der Fingerabdruck des Zertifikats, mit dem sich der Eingang
// dieser Anfrage ausgewiesen hat.
const ctxZertifikat ctxHerkunft = 1

// MitZertifikat sagt den Anfragen eines Eingangs, welches Zertifikat er zeigt.
// Der Beweis v2 hängt daran (hallo_beweis.go), und nicht jeder Eingang hat
// dasselbe.
func MitZertifikat(abdruck func() string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxZertifikat, abdruck)))
	})
}

// zertifikatDerVerbindung: leer ohne TLS bis zu Bobcine.
func zertifikatDerVerbindung(r *http.Request) string {
	f, _ := r.Context().Value(ctxZertifikat).(func() string)
	if f == nil || r.TLS == nil {
		return ""
	}
	return f()
}

// eigenesZertifikat: der Fingerabdruck, wenn Bobcine das Zertifikat selbst
// ausgestellt hat — Apps nageln nur so eines fest. Ein mitgebrachtes wird
// alle paar Wochen erneuert und prüft sich auf dem üblichen Weg.
func (s *Server) eigenesZertifikat() string {
	if a, eigen := s.zertifikatStand(); eigen {
		return a
	}
	return ""
}

// fernLaden (unter s.fern.mu): Schalter und Beweise, beim ersten Mal aus der
// Datenbank.
func (s *Server) fernLaden() {
	if s.fern.geladen || s.st == nil {
		return
	}
	s.fern.geladen = true
	ctx := context.Background()
	if v := s.st.Setting(ctx, keyFernSchalter, ""); v == "an" || v == "aus" {
		s.fern.schalter = v
	}
	var alle []fernBeweis
	if json.Unmarshal([]byte(s.st.Setting(ctx, keyFernBewiesen, "[]")), &alle) != nil {
		return
	}
	for _, b := range alle {
		if a, err := aussenAdresseLesen(b.Adresse); err == nil && a.Text() == b.Adresse && len(s.fern.bewiesen) < fernBewiesenMax {
			s.fern.bewiesen = append(s.fern.bewiesen, b)
		}
	}
}

func (s *Server) fernSchalter() string {
	s.fern.mu.Lock()
	defer s.fern.mu.Unlock()
	s.fernLaden()
	return s.fern.schalter
}

// fernAusgeschaltet: Der Besitzer hat den direkten Weg ausdrücklich
// abgeschaltet.
func (s *Server) fernAusgeschaltet() bool { return s.fernSchalter() == "aus" }

// freigabePort: der Port, unter dem der Router Bobcine weiterleitet — der
// selbst geöffnete, sonst der eigene.
func (s *Server) freigabePort() string {
	s.fern.mu.Lock()
	defer s.fern.mu.Unlock()
	if s.fern.router.port != "" {
		return s.fern.router.port
	}
	if s.fern.port != "" {
		return s.fern.port
	}
	return bobcineHTTPPort
}

// istFreigabePort: Steht dieser Port in einer Anfrage, kam sie direkt und
// nicht über einen Reverse-Proxy? Der eigene, der im Router geöffnete und
// einer, den der Besitzer mit http:// eingetragen hat.
func (s *Server) istFreigabePort(port string) bool {
	if port == "" || port == "443" {
		return false
	}
	s.fern.mu.Lock()
	eigen := port == s.fern.port || port == s.fern.router.port || s.fern.port == "" && port == bobcineHTTPPort
	s.fern.mu.Unlock()
	if eigen {
		return true
	}
	a := s.aussenWert()
	return a != nil && a.Schema == "http" && a.Port == port
}

// umgebungsAdresse: ein Eintrag aus BOBCINE_HOSTS — ein Name, wahlweise mit
// Port.
type umgebungsAdresse struct{ Host, Port string }

func umgebungsAdressen() []umgebungsAdresse {
	var out []umgebungsAdresse
	for _, n := range strings.Split(umgebung.Wert("BOBCINE_HOSTS"), ",") {
		n = strings.TrimSpace(n)
		if i := strings.Index(n, "://"); i >= 0 {
			n = n[i+3:] // jemand hat die ganze Adresse eingetragen
		}
		n = strings.TrimSuffix(n, "/")
		port := ""
		if h, p, err := net.SplitHostPort(n); err == nil {
			n, port = h, p
		}
		n = strings.TrimSuffix(strings.Trim(strings.ToLower(n), "[]"), ".")
		if n != "" {
			out = append(out, umgebungsAdresse{n, port})
		}
	}
	return out
}

// fernAdressen: was die Apps von unterwegs probieren sollen, das Beste
// zuerst. Nur https:// — http:// einzig für Adressen in einem VPN.
func (s *Server) fernAdressen() []string {
	if s.fernAusgeschaltet() {
		return nil
	}
	return s.fernMoeglich()
}

// fernMoeglich: fernAdressen, ohne auf den Schalter zu sehen.
func (s *Server) fernMoeglich() []string {
	port := s.freigabePort()
	var liste []string
	dazu := func(schema, host, p string) {
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		if p != "" {
			host += ":" + p
		}
		if a, err := aussenAdresseLesen(schema + "://" + host); err == nil && !slices.Contains(liste, a.Text()) {
			liste = append(liste, a.Text())
		}
	}
	if a := s.aussenWert(); a != nil {
		p := a.Port
		if a.Schema == "http" && p == "" {
			p = "80"
		}
		dazu("https", a.Host, p)
		if a.Schema == "http" && vpnHost(a.Host) {
			dazu("http", a.Host, a.Port)
		}
		// Ohne Port eingetragen: meist ein Reverse-Proxy auf 443, vielleicht
		// aber doch eine Portfreigabe auf den eigenen Port.
		if a.Port == "" && !vpnHost(a.Host) {
			dazu("https", a.Host, port)
		}
	}
	for _, u := range umgebungsAdressen() {
		if u.Port != "" {
			dazu("https", u.Host, u.Port)
			continue
		}
		dazu("https", u.Host, "")
		dazu("https", u.Host, port)
	}
	// Ohne Namen: die öffentliche Adresse, die der Router nennt.
	s.fern.mu.Lock()
	extern, offen := s.fern.router.extern, s.fern.router.port
	s.fern.mu.Unlock()
	if len(liste) == 0 && extern != "" && offen != "" {
		dazu("https", extern, offen)
	}

	bewiesen := s.fernBewiesenListe()
	rang := map[string]int{}
	for i, b := range bewiesen {
		// Nur, was zu einem heute noch erlaubten Namen gehört: Wer den Namen
		// austrägt, will ihn los sein.
		if a, err := aussenAdresseLesen(b.Adresse); err == nil && s.fernNameBekannt(a.Host) {
			if !slices.Contains(liste, b.Adresse) {
				liste = append(liste, b.Adresse)
			}
			rang[b.Adresse] = i - len(bewiesen) - 2
		}
	}
	for _, t := range liste {
		if _, da := rang[t]; da {
			continue
		}
		a, _ := aussenAdresseLesen(t)
		if s.selbstOffen(t) || s.istFreigabePort(a.Port) && !s.aussenSpurVon(a.Host).direktEigen.IsZero() {
			rang[t] = -1
		}
	}
	slices.SortStableFunc(liste, func(x, y string) int { return rang[x] - rang[y] })
	if len(liste) > fernAdressenMax {
		liste = liste[:fernAdressenMax]
	}
	return liste
}

// fernNameBekannt: die eingetragene Adresse, ein Name aus BOBCINE_HOSTS oder
// die öffentliche Adresse, die der Router nennt.
func (s *Server) fernNameBekannt(host string) bool {
	if s.istAussenName(host) {
		return true
	}
	s.fern.mu.Lock()
	defer s.fern.mu.Unlock()
	return host != "" && host == s.fern.router.extern
}

func (s *Server) fernBewiesenListe() []fernBeweis {
	s.fern.mu.Lock()
	defer s.fern.mu.Unlock()
	s.fernLaden()
	return slices.Clone(s.fern.bewiesen)
}

// fernBeweisFrisch: Ging diese Adresse in den letzten Tagen?
func (b fernBeweis) frisch(jetzt time.Time) bool {
	t, err := time.Parse(time.DateOnly, b.Tag)
	return err == nil && jetzt.Sub(t) < fernFrisch
}

// fernBewiesen merkt sich: Unter adresse ist Bobcine von unterwegs
// erreichbar. Die jüngste steht vorn.
func (s *Server) fernBewiesen(ctx context.Context, adresse string, proxy bool) {
	neu := fernBeweis{Adresse: adresse, Tag: time.Now().UTC().Format(time.DateOnly), Proxy: proxy}
	s.fern.mu.Lock()
	s.fernLaden()
	if i := slices.Index(s.fern.bewiesen, neu); i == 0 || i > 0 && s.fern.bewiesen[0].Tag == neu.Tag {
		s.fern.mu.Unlock()
		return // heute schon gemerkt; zwei Wege am selben Tag wechseln nicht hin und her
	}
	liste := []fernBeweis{neu}
	for _, b := range s.fern.bewiesen {
		if b.Adresse != adresse && len(liste) < fernBewiesenMax {
			liste = append(liste, b)
		}
	}
	s.fern.bewiesen = liste
	s.fern.mu.Unlock()
	roh, err := json.Marshal(liste)
	if s.st == nil || err != nil {
		return
	}
	// Ohne fern.mu: Auf die Datenbank wartet hier nur diese eine Anfrage.
	if err := s.st.SetSetting(context.WithoutCancel(ctx), keyFernBewiesen, string(roh)); err != nil {
		s.log.Warn("bewährte Adresse von unterwegs nicht gespeichert", "err", err)
	}
}

// fernBeweiseVerjaehren: Ab jetzt zählt nur, was neu ankommt. Was früher
// ging, bestimmt weiter die Reihenfolge, macht die Ampel aber nicht mehr
// grün — nach dem Einschalten oder auf Wunsch wird frisch geprüft.
func (s *Server) fernBeweiseVerjaehren(ctx context.Context) {
	s.fern.mu.Lock()
	s.fernLaden()
	liste := slices.Clone(s.fern.bewiesen)
	geaendert := false
	for i := range liste {
		geaendert = geaendert || liste[i].Tag != ""
		liste[i].Tag = ""
	}
	s.fern.bewiesen = liste
	s.fern.mu.Unlock()
	if roh, err := json.Marshal(liste); geaendert && err == nil && s.st != nil {
		_ = s.st.SetSetting(ctx, keyFernBewiesen, string(roh))
	}
}

// fernAnmeldungGesehen: Ein angemeldetes Gerät fragt — kommt es von
// unterwegs und verschlüsselt, ist seine Adresse bewiesen. Läuft bei jeder
// angemeldeten Anfrage, darum zuerst die billigen Fragen.
//
// Der Port in der Anfrage kommt vom Gerät. Einen, den Bobcine nicht ohnehin
// für möglich hält, glaubt es nur dem Besitzer: Ein Gast könnte sonst eine
// Adresse nach vorn schieben, unter der niemand antwortet.
func (s *Server) fernAnmeldungGesehen(r *http.Request, acc *store.Account) {
	if v, _ := r.Context().Value(ctxVonAussen).(bool); v {
		return
	}
	name, port := hostUndPort(r.Host)
	if !s.fernNameBekannt(name) {
		return
	}
	proxy := false
	if weg := s.internetWegVon(r); weg.direkt {
		if r.TLS == nil || weg.verdeckt {
			return
		}
	} else if weitergereichtProto(r) == "https" && !herkunftVon(r).ZuHause {
		proxy = true
	} else {
		return
	}
	a, err := aussenAdresseLesen("https://" + net.JoinHostPort(name, orElse(port, "443")))
	if err != nil {
		return
	}
	heute := time.Now().UTC().Format(time.DateOnly)
	for _, b := range s.fernBewiesenListe() {
		if b.Adresse == a.Text() && b.Tag == heute {
			return
		}
	}
	if !acc.Besitzerrechte() && !slices.Contains(s.fernMoeglich(), a.Text()) {
		return
	}
	s.fernBewiesen(r.Context(), a.Text(), proxy)
}

// meineVerbindung: GET /me/verbindung — die Wege von unterwegs für ein
// angemeldetes Gerät. Ändert sich die Adresse, während jemand in den Ferien
// ist, erfährt das Gerät es über den alten Weg, solange er noch geht.
func (s *Server) meineVerbindung(w http.ResponseWriter, r *http.Request) {
	out := s.mitAdresseAussen(map[string]any{})
	out["kennung"] = s.serverKennung(r.Context())
	ok(w, out)
}
