// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// „Von unterwegs schauen": ein Schalter und eine Ampel in der Verwaltung.
//
// Wer einschaltet, soll nichts über Ports wissen müssen. Bobcine prüft
// selbst, ob es unter seinem Namen von aussen antwortet, bittet sonst den
// Router um die Portfreigabe (internal/portfreigabe) und sagt danach in
// einem Satz, wie es steht:
//
//   - grün: So eine Adresse hat von unterwegs schon funktioniert.
//   - gelb: Nichts spricht dagegen, aber gesehen hat es noch niemand — den
//     Code mit dem Handy scannen.
//   - rot: So geht es nicht, und genau das ist zu tun.
//
// Grün wird es nie auf Verdacht. Erreicht sich Bobcine über den Router
// selbst (Hairpin-NAT), ist das ein gutes Zeichen und bestimmt die
// Reihenfolge der Adressen, aber kein Beweis: Der Anbieter könnte den Port
// von aussen trotzdem sperren.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"bobcine/internal/netz"
	"bobcine/internal/portfreigabe"
	"bobcine/internal/totp"
)

// keyFernRouter: „1", wenn Bobcine die Portfreigabe selbst im Router
// angelegt hat — dann erneuert es sie nach einem Neustart.
const keyFernRouter = "fern.router"

// Was der Selbsttest unter einer Adresse fand.
type selbstErgebnis string

const (
	selbstOffen    selbstErgebnis = "offen"    // dieser Server antwortet
	selbstZu       selbstErgebnis = "zu"       // niemand — oder der Router kann kein Hairpin-NAT
	selbstAnderer  selbstErgebnis = "anderer"  // dort antwortet etwas anderes
	selbstOhneName selbstErgebnis = "ohneName" // den Namen gibt es nicht
	selbstHeimisch selbstErgebnis = "heimisch" // der Name führt hier ins Heimnetz, das sagt nichts
	selbstWoanders selbstErgebnis = "woanders" // der Name zeigt auf einen anderen Anschluss
	selbstNichtsDa selbstErgebnis = ""         // nicht geprüft
	selbstFrist                   = 4 * time.Second
	fernPruefFrist                = 25 * time.Second
	kopfSelbsttest                = "X-Bobcine-Selbsttest"
)

// fernRouter: was über den Router bekannt ist (unter fernStelle.mu).
type fernRouter struct {
	freigabe *portfreigabe.Freigabe
	weg      portfreigabe.Router
	port     string // der dort geöffnete Port
	extern   string // seine öffentliche Adresse
	geteilt  bool   // seine Adresse ist keine öffentliche (CGNAT, Router hinter Router)
	fehler   error  // warum er nicht geöffnet hat
	gefragt  bool
}

// Austauschbar für Tests.
var (
	trennenNach      = 2 * time.Second
	routerFinden     = portfreigabe.Finden
	routerOeffnen    = portfreigabe.Oeffnen
	routerSchliessen = portfreigabe.Schliessen
	nameAufloesen    = func(ctx context.Context, name string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	}
)

// selbstKennzeichen: daran erkennt Bobcine seine eigenen Testanfragen; sie
// zählen nicht als Besuch von unterwegs.
var selbstKennzeichen = sync.OnceValue(func() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
})

func (s *Server) selbstOffen(adresse string) bool {
	s.fern.mu.Lock()
	defer s.fern.mu.Unlock()
	return s.fern.selbst[adresse] == selbstOffen
}

// selbstPruefen: Antwortet unter adresse dieser Server? Bobcine fragt dafür
// sich selbst über den Router. Nur öffentliche Adressen; was dort antwortet,
// wird nirgends angezeigt.
func (s *Server) selbstPruefen(ctx context.Context, adresse string) selbstErgebnis {
	a, err := aussenAdresseLesen(adresse)
	if err != nil || vpnHost(a.Host) {
		return selbstNichtsDa
	}
	ctx, ab := context.WithTimeout(ctx, selbstFrist)
	defer ab()
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(a.Host); err == nil {
		ips = []netip.Addr{ip}
	} else if ips, err = nameAufloesen(ctx, a.Host); err != nil {
		var dns *net.DNSError
		if errors.As(err, &dns) && dns.IsNotFound {
			return selbstOhneName
		}
		return selbstNichtsDa
	}
	s.fern.mu.Lock()
	extern := s.fern.router.extern
	s.fern.mu.Unlock()
	draussen, v4, passt := false, false, false
	for _, ip := range ips {
		ip = ip.Unmap()
		draussen = draussen || oeffentlicheIP(ip.AsSlice())
		v4 = v4 || ip.Is4()
		passt = passt || ip.String() == extern
	}
	if !draussen {
		return selbstHeimisch
	}
	if extern != "" && v4 && !passt {
		return selbstWoanders
	}
	dialer := &net.Dialer{Timeout: selbstFrist, Control: func(_, ziel string, _ syscall.RawConn) error {
		h, _, err := net.SplitHostPort(ziel)
		if ip := net.ParseIP(h); err != nil || !oeffentlicheIP(ip) || !netz.IPErlaubt(ip, true) {
			return netz.ErrAdresse
		}
		return nil
	}}
	client := &http.Client{
		Timeout:       selbstFrist,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true,
			MaxResponseHeaderBytes: 16 << 10,
			// Welches Zertifikat dort liegt, ist hier egal: Gefragt wird nur
			// nach der öffentlichen Kennung, und geschickt wird nichts.
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Text()+"/api/v1/hello", nil)
	if err != nil {
		return selbstNichtsDa
	}
	req.Header.Set(kopfSelbsttest, selbstKennzeichen())
	resp, err := client.Do(req)
	if err != nil {
		return selbstZu
	}
	defer resp.Body.Close()
	var h struct {
		Kennung string `json:"kennung"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&h)
	if h.Kennung != "" && h.Kennung == s.serverKennung(ctx) {
		if t := resp.TLS; t != nil && len(t.PeerCertificates) > 0 {
			sum := sha256.Sum256(t.PeerCertificates[0].Raw)
			if hex.EncodeToString(sum[:]) == s.eigenesZertifikat() {
				s.fernDirektMerken(a.Text())
			}
		}
		return selbstOffen
	}
	return selbstAnderer
}

func (s *Server) alleSelbstPruefen(ctx context.Context) {
	adressen := s.fernMoeglich()
	erg := make([]selbstErgebnis, len(adressen))
	var wg sync.WaitGroup
	for i, a := range adressen {
		wg.Go(func() { erg[i] = s.selbstPruefen(ctx, a) })
	}
	wg.Wait()
	neu := map[string]selbstErgebnis{}
	for i, a := range adressen {
		neu[a] = erg[i]
	}
	s.fern.mu.Lock()
	s.fern.selbst = neu
	s.fern.mu.Unlock()
}

// fernPruefen: ein ganzer Durchgang nach dem Einschalten oder auf Wunsch.
func (s *Server) fernPruefen(ctx context.Context) {
	s.fern.mu.Lock()
	if s.fern.pruefung {
		s.fern.mu.Unlock()
		return
	}
	s.fern.pruefung = true
	s.fern.mu.Unlock()
	defer func() {
		s.fern.mu.Lock()
		s.fern.pruefung = false
		s.fern.mu.Unlock()
	}()
	ctx, ab := context.WithTimeout(ctx, fernPruefFrist)
	defer ab()
	s.alleSelbstPruefen(ctx)
	if s.fernWegBekannt() {
		return // die Freigabe gibt es schon, der Router bleibt in Ruhe
	}
	if s.routerFreigeben(ctx) {
		s.alleSelbstPruefen(ctx)
	}
}

// fernWegBekannt: Eine Adresse hat sich bewährt oder antwortet schon.
func (s *Server) fernWegBekannt() bool {
	s.fern.mu.Lock()
	selbstGeoeffnet := s.fern.router.freigabe != nil
	s.fern.mu.Unlock()
	if selbstGeoeffnet {
		return false // die eigene Freigabe erneuern
	}
	jetzt := time.Now()
	frisch := map[string]bool{}
	for _, b := range s.fernBewiesenListe() {
		frisch[b.Adresse] = b.frisch(jetzt)
	}
	for _, a := range s.fernMoeglich() {
		if frisch[a] || s.selbstOffen(a) {
			return true
		}
	}
	return false
}

// routerFreigeben bittet den Router um die Freigabe (oder erneuert sie).
// true, wenn sie steht.
func (s *Server) routerFreigeben(ctx context.Context) bool {
	_, _, _, sicht := netze.aktuell()
	s.fern.mu.Lock()
	nurHier := s.fern.nurHier
	s.fern.mu.Unlock()
	if sicht.bruecke || nurHier {
		// Im eigenen Container-Netz ist das „Gateway" Docker, nicht der
		// Router, und die eigene Adresse kennt draussen niemand. Hört Bobcine
		// nur auf 127.0.0.1, käme über den Router ohnehin niemand an.
		s.routerMerken(func(r *fernRouter) { *r = fernRouter{} })
		return false
	}
	weg, da := routerFinden()
	s.fern.mu.Lock()
	eigener, vorher := s.fern.port, s.fern.router.freigabe
	s.fern.mu.Unlock()
	intern, err := strconv.ParseUint(eigener, 10, 16)
	if !da || err != nil || intern == 0 {
		s.routerMerken(func(r *fernRouter) { *r = fernRouter{gefragt: true, fehler: portfreigabe.ErrKeinRouter} })
		return false
	}
	// Der eigene Port, sonst einer daneben, falls ein anderes Gerät ihn hat.
	ports := []uint16{uint16(intern)}
	for _, mehr := range []uint64{10000, 20000, 30000} {
		if intern+mehr <= 65535 {
			ports = append(ports, uint16(intern+mehr))
		}
	}
	if vorher != nil {
		ports = append([]uint16{vorher.Port}, ports...)
	}
	var f *portfreigabe.Freigabe
	for _, p := range ports {
		if f, err = routerOeffnen(ctx, weg, p, uint16(intern), vorher); !errors.Is(err, portfreigabe.ErrBelegt) {
			break
		}
	}
	if err != nil {
		s.routerMerken(func(r *fernRouter) { *r = fernRouter{gefragt: true, fehler: err} })
		return false
	}
	neu := vorher == nil || vorher.Port != f.Port
	s.routerMerken(func(r *fernRouter) {
		*r = fernRouter{gefragt: true, freigabe: f, weg: weg, port: strconv.Itoa(int(f.Port))}
		if f.Extern.IsValid() {
			if oeffentlicheIP(f.Extern.AsSlice()) {
				r.extern = f.Extern.String()
			} else {
				r.geteilt = true
			}
		}
	})
	if neu && s.st != nil {
		if s.st.Setting(ctx, keyFernRouter, "") != "1" {
			_ = s.st.SetSetting(context.WithoutCancel(ctx), keyFernRouter, "1")
		}
		s.st.Log(context.WithoutCancel(ctx), "info", "verwaltung", "Portfreigabe im Router angelegt")
	}
	return true
}

func (s *Server) routerMerken(f func(*fernRouter)) {
	s.fern.mu.Lock()
	f(&s.fern.router)
	s.fern.mu.Unlock()
}

// routerZurueck nimmt die eigene Freigabe aus dem Router.
func (s *Server) routerZurueck(ctx context.Context) {
	s.fern.mu.Lock()
	r := s.fern.router
	s.fern.router = fernRouter{}
	s.fern.mu.Unlock()
	if r.freigabe == nil && s.st.Setting(ctx, keyFernRouter, "") == "1" {
		// Vor einem Neustart angelegt: noch einmal dieselbe verlangen, damit
		// Bobcine sie in der Hand hat und zurückgeben kann.
		if s.routerFreigeben(ctx) {
			s.fern.mu.Lock()
			r = s.fern.router
			s.fern.router = fernRouter{}
			s.fern.mu.Unlock()
		}
	}
	if r.freigabe != nil {
		if err := routerSchliessen(ctx, r.weg, r.freigabe); err != nil {
			s.log.Warn("Portfreigabe im Router nicht entfernt — sie läuft von selbst ab", "err", err)
		}
	}
	if s.st.Setting(ctx, keyFernRouter, "") != "" {
		_ = s.st.SetSetting(ctx, keyFernRouter, "")
	}
}

// FernWaechter erneuert die eigene Portfreigabe, solange Bobcine läuft. Ohne
// eigene Freigabe tut er nichts. Er schreibt nichts auf die Platte.
func (s *Server) FernWaechter(ctx context.Context) {
	warte := 15 * time.Second // nach einem Stromausfall startet der Router langsamer
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(warte):
		}
		warte = 10 * time.Minute
		if s.fernSchalter() != "an" {
			continue
		}
		s.fern.mu.Lock()
		f := s.fern.router.freigabe
		s.fern.mu.Unlock()
		if f == nil && s.st.Setting(ctx, keyFernRouter, "") != "1" {
			continue
		}
		anlauf, ab := context.WithTimeout(ctx, fernPruefFrist)
		if s.routerFreigeben(anlauf) {
			s.fern.mu.Lock()
			if f = s.fern.router.freigabe; f != nil {
				warte = max(f.Dauer/2, time.Minute)
			}
			s.fern.mu.Unlock()
		}
		ab()
	}
}

// ---------------------------------------------------------------- Ampel

// fernStand: was die Verwaltung über den direkten Weg zeigt. Die Texte sind
// fertige Sätze in der Sprache der Anfrage.
type fernStand struct {
	An       bool   `json:"an"`
	Ampel    string `json:"ampel"` // "aus", "gruen", "gelb", "rot"
	Titel    string `json:"titel"`
	Text     string `json:"text,omitempty"`
	Schritt  string `json:"schritt,omitempty"`  // rot: das eine, was zu tun ist
	Notfalls string `json:"notfalls,omitempty"` // gelb: falls die Testseite nicht lädt
	Adresse  string `json:"adresse,omitempty"`  // die beste
	Zuletzt  string `json:"zuletzt,omitempty"`  // grün: der Tag, an dem es zuletzt ging (UTC)
	Name     string `json:"name"`               // fürs Eingabefeld
	NameFest string `json:"nameFest,omitempty"` // aus BOBCINE_HOSTS
	Router   bool   `json:"router,omitempty"`   // Bobcine hat den Port selbst geöffnet
	Laeuft   bool   `json:"laeuft,omitempty"`   // eine Prüfung ist im Gang
	// Test: der Code fürs Handy; Geraet: ein neues Gerät von unterwegs
	// anmelden. Nur für den Besitzer.
	Test   *fernCode `json:"test,omitempty"`
	Geraet *fernCode `json:"geraet,omitempty"`
	// Fingerabdruck: das eigene Zertifikat an diesem Port.
	Fingerabdruck string `json:"fingerabdruck,omitempty"`
}

type fernCode struct {
	Link string `json:"link"`
	QR   string `json:"qr"`
}

// qrBild: ein QR-Code als data:-Adresse. Die letzten bleiben im Speicher,
// weil die Seite alle paar Sekunden nachsieht.
func qrBild(text string) string {
	qrVorrat.Lock()
	defer qrVorrat.Unlock()
	if b, da := qrVorrat.bild[text]; da {
		return b
	}
	b := qrZeichnen(text)
	if b == "" {
		return ""
	}
	if len(qrVorrat.bild) >= 8 || qrVorrat.bild == nil {
		qrVorrat.bild = map[string]string{}
	}
	qrVorrat.bild[text] = b
	return b
}

// qrZeichnen: dasselbe, ohne dass der Text im Speicher bleibt.
func qrZeichnen(text string) string {
	png, err := totp.QR(text)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

var qrVorrat struct {
	sync.Mutex
	bild map[string]string
}

// fernTestAdresse: unter welcher Adresse das Handy probieren soll. Spricht
// nichts für eine bestimmte und stammt der Name ohne Port aus
// BOBCINE_HOSTS, dann am eigenen Port: dort lässt sich die Portfreigabe
// prüfen.
func (s *Server) fernTestAdresse(liste []string) string {
	var oben string
	for _, t := range liste {
		if a, err := aussenAdresseLesen(t); err == nil && a.Schema == "https" && !vpnHost(a.Host) {
			oben = t
			break
		}
	}
	if oben == "" || s.aussenWert() != nil || s.selbstOffen(oben) {
		return oben
	}
	a, _ := aussenAdresseLesen(oben)
	sp := s.aussenSpurVon(a.Host)
	if !sp.proxy.IsZero() {
		return oben
	}
	for _, b := range s.fernBewiesenListe() {
		if b.Adresse == oben {
			return oben
		}
	}
	for _, t := range liste {
		if x, err := aussenAdresseLesen(t); err == nil && x.Host == a.Host && s.istFreigabePort(x.Port) {
			return t
		}
	}
	return oben
}

func (s *Server) fernStandBauen(w http.ResponseWriter, r *http.Request) fernStand {
	schalter := s.fernSchalter()
	liste := s.fernMoeglich()
	st := fernStand{An: schalter == "an" || schalter == "" && len(liste) > 0}
	if a := s.aussenWert(); a != nil {
		st.Name = strings.TrimPrefix(a.Text(), "https://")
	}
	if u := umgebungsHosts(); len(u) > 0 {
		st.NameFest = strings.Join(u, ", ")
	}
	st.Fingerabdruck = s.eigenesZertifikat()
	s.fern.mu.Lock()
	router, laeuft := s.fern.router, s.fern.pruefung
	zuHause, unklar := s.fern.test.zuHause, s.fern.unklar
	s.fern.mu.Unlock()
	st.Router, st.Laeuft = router.freigabe != nil, laeuft
	if !st.An {
		st.Ampel, st.Titel = "aus", tr(w, "Ausgeschaltet")
		st.Text = tr(w, "Bobcine ist nur zu Hause erreichbar. Die Apps kennen keine Adresse für unterwegs.")
		return st
	}
	besitzer := accountOf(r) != nil && accountOf(r).Besitzerrechte()

	// Grün: eine Adresse, die in den letzten Tagen funktioniert hat.
	jetzt := time.Now()
	for _, b := range s.fernBewiesenListe() {
		a, err := aussenAdresseLesen(b.Adresse)
		if err != nil || !b.frisch(jetzt) || !s.fernNameBekannt(a.Host) {
			continue
		}
		st.Ampel, st.Adresse = "gruen", b.Adresse
		st.Titel = tr(w, "Funktioniert")
		st.Text = tr(w, "Deine Apps finden den Server auch unterwegs, von selbst und verschlüsselt.")
		st.Zuletzt = b.Tag
		if besitzer {
			st.Geraet = s.neuesGeraet(r)
		}
		return st
	}

	rot := func(titel, schritt string) fernStand {
		st.Ampel, st.Titel, st.Schritt = "rot", titel, schritt
		return st
	}
	if router.geteilt {
		return rot(tr(w, "Dein Internetanbieter gibt dir keine eigene Adresse"),
			tr(w, "Darum kommt von aussen niemand direkt zu dir durch. Frag deinen Anbieter nach einer eigenen öffentlichen IPv4-Adresse, oder nimm einen der anderen Wege weiter unten."))
	}
	if len(liste) == 0 {
		return rot(tr(w, "Es fehlt noch ein Name"),
			tr(w, "Trag oben den Namen ein, unter dem dein Anschluss erreichbar ist, zum Beispiel name.synology.me. Auf einem Synology-NAS bekommst du ihn gratis unter Systemsteuerung › Externer Zugriff › DDNS."))
	}
	test := s.fernTestAdresse(liste)
	st.Adresse = orElse(test, liste[0])
	a, _ := aussenAdresseLesen(st.Adresse)
	s.fern.mu.Lock()
	selbst := s.fern.selbst[st.Adresse]
	s.fern.mu.Unlock()
	switch selbst {
	case selbstOhneName:
		return rot(tr(w, "Den Namen {name} gibt es nicht", "name", a.Host),
			tr(w, "Sieh nach, ob er richtig geschrieben ist."))
	case selbstWoanders:
		return rot(tr(w, "{name} zeigt auf einen anderen Anschluss", "name", a.Host),
			tr(w, "Der Name muss auf {adresse} zeigen. Sieh nach, ob DDNS auf dem NAS oder im Router noch läuft.", "adresse", router.extern))
	}
	freigeben := tr(w, "Im Router Port {port} (TCP) an {ziel} weiterleiten.",
		"port", orElse(a.Port, "443"), "ziel", s.fernZiel(w, r))
	if selbst != selbstOffen && errors.Is(router.fehler, portfreigabe.ErrAbgelehnt) && s.istFreigabePort(a.Port) {
		return rot(tr(w, "Der Router lässt noch niemanden herein"), freigeben)
	}
	st.Ampel, st.Titel = "gelb", tr(w, "Noch nicht von aussen gesehen")
	st.Text = tr(w, "Schalte am Handy das WLAN aus und scanne diesen Code. Oder öffne dort einfach die Bobcine-App.")
	if selbst == selbstOffen || router.freigabe != nil {
		st.Titel = tr(w, "Fast fertig")
	}
	if s.istFreigabePort(a.Port) && selbst != selbstOffen && router.freigabe == nil {
		st.Notfalls = freigeben
	}
	if jetzt.Sub(unklar) < time.Hour {
		st.Text = tr(w, "Deine Geräte kommen unter diesem Namen herein. Ob auch von unterwegs, kann Bobcine hier nicht erkennen. Schalte am Handy das WLAN aus und scanne diesen Code.")
	}
	if jetzt.Sub(zuHause) < 2*time.Minute {
		st.Text = tr(w, "Das Handy war noch im WLAN. Schalte es dort aus und lade die Seite auf dem Handy neu.")
	}
	if besitzer {
		// Auch gelb: Ob der Weg von aussen geht, zeigt sich am schnellsten,
		// wenn ihn jemand nimmt.
		st.Geraet = s.neuesGeraet(r)
	}
	if besitzer && test != "" {
		if code, _ := s.testCode(); code != "" {
			ziel := test
			if s.istFreigabePort(a.Port) && s.eigenesZertifikat() != "" {
				// Ohne Verschlüsselung, damit das Handy nicht zuerst vor dem
				// eigenen Zertifikat warnt. Auf der Seite steht nichts Geheimes.
				ziel = "http://" + strings.TrimPrefix(test, "https://")
			}
			link := ziel + testPfad + code
			st.Test = &fernCode{Link: link, QR: qrBild(link)}
		}
	}
	return st
}

// fernZiel: wohin der Router weiterleiten soll. Am genauesten weiss es die
// Anfrage selbst: Der Besitzer sitzt zu Hause und hat die Adresse des NAS in
// der Adresszeile — auch wenn Bobcine in Docker sie nicht kennt.
func (s *Server) fernZiel(w http.ResponseWriter, r *http.Request) string {
	name, port := hostUndPort(r.Host)
	s.fern.mu.Lock()
	eigener := orElse(s.fern.port, bobcineHTTPPort)
	s.fern.mu.Unlock()
	if ip := net.ParseIP(name); ip != nil && ip.IsPrivate() && ip.To4() != nil {
		if r.TLS != nil || port == "" {
			port = eigener
		}
		return net.JoinHostPort(name, port)
	}
	if _, _, _, sicht := netze.aktuell(); !sicht.bruecke {
		if weg, da := routerFinden(); da {
			return net.JoinHostPort(weg.Eigene.String(), eigener)
		}
	}
	return tr(w, "die Adresse deines NAS, Port {port}", "port", eigener)
}

// ---------------------------------------------------------------- Verwaltung

// adminFernDirekt: PUT /admin/remote/direkt {"an": bool, "name"?: string} —
// nur der Besitzer, mit dem Code noch einmal: Der Schalter öffnet das Haus
// nach aussen, und ein neuer Name ist ein erlaubter Name.
func (s *Server) adminFernDirekt(w http.ResponseWriter, r *http.Request) {
	var in struct {
		An   bool    `json:"an"`
		Name *string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	if in.Name != nil {
		if roh := strings.TrimSpace(*in.Name); roh == "" {
			if s.aussenWert() != nil {
				if err := s.st.SetSetting(ctx, keyAussenAdresse, ""); err != nil {
					failErr(w, err)
					return
				}
				s.aussenSetzen(nil)
			}
		} else {
			a, err := s.fernNameLesen(roh)
			if err != nil {
				fail(w, http.StatusBadRequest, "Diesen Namen versteht Bobcine nicht. Gemeint ist etwas wie name.synology.me, wahlweise mit Port dahinter.")
				return
			}
			if err := s.st.SetSetting(ctx, keyAussenAdresse, a.Text()); err != nil {
				failErr(w, err)
				return
			}
			s.aussenSetzen(&a)
		}
	}
	wert := "aus"
	if in.An {
		wert = "an"
	}
	if alt := s.fernSchalter(); alt != wert {
		if err := s.st.SetSetting(ctx, keyFernSchalter, wert); err != nil {
			failErr(w, err)
			return
		}
		s.fern.mu.Lock()
		s.fern.schalter = wert
		s.fern.mu.Unlock()
		if in.An {
			s.st.Log(ctx, "info", "verwaltung", "Von unterwegs schauen eingeschaltet")
		} else {
			s.st.Log(ctx, "info", "verwaltung", "Von unterwegs schauen ausgeschaltet")
		}
	}
	// Die Arbeit mit dem Router läuft zu Ende, auch wenn die Seite zugeht.
	arbeit, ab := context.WithTimeout(context.WithoutCancel(ctx), fernPruefFrist+5*time.Second)
	defer ab()
	if in.An {
		s.fernBeweiseVerjaehren(arbeit)
		s.fernPruefen(arbeit)
	} else {
		s.routerZurueck(arbeit)
		// Ein Film ist eine einzige, lange Antwort: Er liefe sonst bis zum
		// Ende weiter. Etwas später, damit auch diese Antwort noch ankommt.
		s.fern.mu.Lock()
		trennen := s.fern.trennen
		s.fern.mu.Unlock()
		if trennen != nil {
			time.AfterFunc(trennenNach, func() {
				if s.fernAusgeschaltet() {
					trennen()
				}
			})
		}
	}
	ok(w, s.fernStandBauen(w, r))
}

// fernNameLesen: wie aussenAdresseLesen, aber immer https und — ohne Port
// und ohne Schema — am eigenen Port: Wer hier einen Namen eintippt, meint
// die Portfreigabe auf Bobcine.
func (s *Server) fernNameLesen(roh string) (aussenAdresse, error) {
	a, err := aussenAdresseLesen(roh)
	if err != nil {
		return a, err
	}
	if a.Schema == "http" {
		if a.Port == "" {
			a.Port = "80"
		}
		a.Schema = "https"
	} else if a.Port == "" && !strings.Contains(roh, "://") && !strings.HasSuffix(strings.TrimSuffix(roh, "/"), ":443") {
		// Hat sich dort schon ein Reverse-Proxy gemeldet, bleibt es dabei.
		if s.aussenSpurVon(a.Host).proxy.IsZero() {
			a.Port = s.freigabePort()
		}
	}
	return a, nil
}

// adminFernPruefen: POST /admin/remote/direkt/pruefen — noch einmal alles
// durchgehen. Nur, wenn eingeschaltet.
func (s *Server) adminFernPruefen(w http.ResponseWriter, r *http.Request) {
	if !s.fernAusgeschaltet() {
		arbeit, ab := context.WithTimeout(context.WithoutCancel(r.Context()), fernPruefFrist+5*time.Second)
		defer ab()
		// Alles noch einmal, auch bei Grün: Der Router kann ersetzt, die
		// Weiterleitung gelöscht sein.
		s.fernBeweiseVerjaehren(arbeit)
		if s.fernSchalter() == "an" {
			s.fernPruefen(arbeit)
		} else {
			// Nie ausdrücklich eingeschaltet: nur nachsehen, den Router
			// nicht fragen.
			s.alleSelbstPruefen(arbeit)
		}
	}
	ok(w, s.fernStandBauen(w, r))
}
