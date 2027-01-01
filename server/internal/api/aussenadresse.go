// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Die eigene Adresse von aussen: ein DDNS-Name („name.synology.me") oder
// eine eigene Domain hinter einem Reverse-Proxy, Tailscale und ähnliches.
//
// Bisher ging das nur über BOBCINE_HOSTS in der docker-compose.yml, und die
// Verwaltung kannte allein den Vermittler — mit einem laufenden Proxy
// stand dort trotzdem „Fernzugriff nicht eingerichtet". Jetzt trägt der
// Besitzer die Adresse in der Verwaltung ein:
//
//   - Der Name kommt zu den erlaubten Namen (Schutz vor DNS-Rebinding,
//     herkunft.go) — zusätzlich zu BOBCINE_HOSTS, das immer gilt.
//   - An der Einordnung „zu Hause oder unterwegs" ändert die Adresse
//     nichts. Eine Anfrage unter diesem Namen ist nicht „zu Hause", nur
//     weil der Name bekannt ist; es entscheidet weiter allein herkunftVon.
//   - Bobcine merkt sich im Arbeitsspeicher, wann zuletzt eine Anfrage
//     unter diesem Namen ankam und ob mit X-Forwarded-For und
//     verschlüsselt — ohne Adressen, ohne Profil, ohne Gerät. Kommen
//     Anfragen von aussen ohne Proxy-Kopfzeile an, ist das eine
//     Portfreigabe oder ein falsch eingestellter Proxy, und die Verwaltung
//     sagt es deutlich.

import (
	"bobcine/internal/umgebung"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// keyAussenAdresse: die eigene Adresse von aussen in der Tabelle setting.
// Leer heisst: keine eingetragen.
const keyAussenAdresse = "aussen.adresse"

// keyServerKennung: eine Zufallskennung dieses Servers, einmal erzeugt. Die
// Apps merken sie sich zu Hause und prüfen sie unter der Adresse von
// aussen, bevor sie dort ihr Token schicken — antwortet unter dem Namen
// ein anderer Server, bekommt er es nicht. Sie ist nicht die Kennung der
// Lizenz und verrät nichts.
const keyServerKennung = "server.kennung"

// Grenzen der Eingabe. Ein Hostname hat höchstens 253 Zeichen (RFC 1035),
// ein Teil davon höchstens 63.
const (
	aussenEingabeMax = 300
	aussenHostMax    = 253
	aussenTeilMax    = 63
)

// bobcineHTTPPort: der unverschlüsselte Eingang von Bobcine. Wer
// „name.example:8097" ohne http:// einträgt, hat diesen Port im Router
// freigegeben — https wäre dort falsch geraten.
const bobcineHTTPPort = "8097"

// aussenAdresse: eine geprüfte Adresse, in Normalform.
type aussenAdresse struct {
	Schema string // "https" oder "http"
	Host   string // klein, Punycode, IPv6 ohne Klammern
	Port   string // leer = Standard des Schemas
}

// Text: die Adresse so, wie Apps und Einladungen sie brauchen —
// „https://name.example" oder „http://name.example:8097".
func (a aussenAdresse) Text() string {
	h := a.Host
	if strings.Contains(h, ":") {
		h = "[" + h + "]"
	}
	if a.Port != "" {
		h += ":" + a.Port
	}
	return a.Schema + "://" + h
}

// Verschluesselt: über https erreichbar.
func (a aussenAdresse) Verschluesselt() bool { return a.Schema == "https" }

var errAussenAdresse = errors.New("ungültige adresse")

// aussenAdresseLesen prüft, was der Besitzer eingetippt hat, und bringt es
// in Normalform. Erlaubt sind ein Hostname oder eine IP-Adresse, dahinter
// wahlweise ein Port, davor wahlweise http:// oder https://. Kein Pfad,
// keine Abfrage, kein Benutzer — eine Adresse mit „user@" oder „/pfad"
// hätte in Einladungen nichts verloren.
func aussenAdresseLesen(roh string) (aussenAdresse, error) {
	roh = strings.TrimSpace(roh)
	if roh == "" || len(roh) > aussenEingabeMax || !utf8.ValidString(roh) {
		return aussenAdresse{}, errAussenAdresse
	}
	for _, r := range roh {
		if r <= ' ' || r == 0x7f || unicode.IsSpace(r) || unicode.IsControl(r) {
			return aussenAdresse{}, errAussenAdresse
		}
	}
	schema := ""
	rest := roh
	if i := strings.Index(rest, "://"); i >= 0 {
		schema = strings.ToLower(rest[:i])
		rest = rest[i+3:]
		if schema != "http" && schema != "https" {
			return aussenAdresse{}, errAussenAdresse
		}
	}
	// Ein Schrägstrich am Ende ist harmlos; alles andere dahinter nicht.
	rest = strings.TrimSuffix(rest, "/")
	if rest == "" || strings.ContainsAny(rest, "/?#@\\%") {
		return aussenAdresse{}, errAussenAdresse
	}
	u, err := url.Parse("x://" + rest)
	if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return aussenAdresse{}, errAussenAdresse
	}
	host, port := u.Hostname(), u.Port()
	// url.Parse nimmt „name:" mit leerem Port hin — wir nicht.
	if strings.HasSuffix(u.Host, ":") {
		return aussenAdresse{}, errAussenAdresse
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return aussenAdresse{}, errAussenAdresse
		}
	}
	host, ok := aussenHostPruefen(host)
	if !ok {
		return aussenAdresse{}, errAussenAdresse
	}
	if schema == "" {
		schema = "https"
		if port == "80" || port == bobcineHTTPPort {
			schema = "http"
		}
	}
	if (schema == "https" && port == "443") || (schema == "http" && port == "80") {
		port = ""
	}
	return aussenAdresse{Schema: schema, Host: host, Port: port}, nil
}

// aussenHostPruefen: eine IP-Adresse oder ein Name aus Teilen mit
// Buchstaben, Ziffern und Bindestrich. Umlaute und andere Schriften werden
// zu Punycode („bücher.example" → „xn--bcher-kva.example"), damit der
// Vergleich mit dem Host-Kopf stimmt, den Browser und Apps schicken.
func aussenHostPruefen(host string) (string, bool) {
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil {
		// Eine Zone („fe80::1%eth0") hat in einer Adresse von aussen nichts
		// verloren, ebenso wenig der Rechner selbst.
		if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
			return "", false
		}
		return ip.String(), true
	}
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", false
	}
	teile := strings.Split(host, ".")
	if len(teile) < 2 {
		// Ein Name ohne Punkt ist einer im Heimnetz, keiner von aussen.
		return "", false
	}
	for i, t := range teile {
		if t == "" {
			return "", false
		}
		if !nurASCII(t) {
			p, ok := punycode(t)
			if !ok {
				return "", false
			}
			t = "xn--" + p
		} else if p, ok := strings.CutPrefix(t, "xn--"); ok {
			// Schon Punycode: muss sich lesen und genau so wieder kodieren
			// lassen, aus erlaubten Zeichen.
			runen, ok := punycodeLesen(p)
			if !ok || nurASCII(string(runen)) {
				return "", false
			}
			if wieder, ok := punycode(string(runen)); !ok || wieder != p {
				return "", false
			}
		}
		if len(t) > aussenTeilMax || t[0] == '-' || t[len(t)-1] == '-' {
			return "", false
		}
		for j := 0; j < len(t); j++ {
			c := t[j]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", false
			}
		}
		teile[i] = t
	}
	// Die letzte Stelle (.ch, .com) ist nie nur Ziffern — sonst wäre es
	// eine kaputte IP-Adresse wie „1.2.3".
	if letzte := teile[len(teile)-1]; strings.Trim(letzte, "0123456789") == "" {
		return "", false
	}
	out := strings.Join(teile, ".")
	if len(out) > aussenHostMax {
		return "", false
	}
	return out, true
}

func nurASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// punycode kodiert einen Teil eines Namens nach RFC 3492 (ohne „xn--").
// Erlaubt sind nur Buchstaben, Ziffern, Zeichen, die zu einem Buchstaben
// gehören (Akzente), und der Bindestrich — kein Satzzeichen, kein Symbol,
// nichts, das einem Punkt oder Schrägstrich ähnlich sieht.
func punycode(teil string) (string, bool) {
	const (
		basis = 36
		tMin  = 1
		tMax  = 26
		skew  = 38
		damp  = 700
		start = 128
		bias0 = 72
	)
	var runen []rune
	for _, r := range teil {
		r = unicode.ToLower(r)
		if r < 0x80 {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", false
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r) {
			return "", false
		}
		runen = append(runen, r)
	}
	digit := func(d int) byte {
		if d < 26 {
			return byte('a' + d)
		}
		return byte('0' + d - 26)
	}
	adapt := func(delta, anzahl int, erstes bool) int {
		if erstes {
			delta /= damp
		} else {
			delta /= 2
		}
		delta += delta / anzahl
		k := 0
		for delta > ((basis-tMin)*tMax)/2 {
			delta /= basis - tMin
			k += basis
		}
		return k + (basis-tMin+1)*delta/(delta+skew)
	}
	var out []byte
	for _, r := range runen {
		if r < 0x80 {
			out = append(out, byte(r))
		}
	}
	b := len(out)
	h := b
	if b > 0 {
		out = append(out, '-')
	}
	n, delta, bias := start, 0, bias0
	for h < len(runen) {
		m := rune(0x7fffffff)
		for _, r := range runen {
			if int(r) >= n && r < m {
				m = r
			}
		}
		if (int(m)-n)*(h+1) > 1<<30 {
			return "", false
		}
		delta += (int(m) - n) * (h + 1)
		n = int(m)
		for _, r := range runen {
			if int(r) < n {
				delta++
			}
			if int(r) == n {
				q := delta
				for k := basis; ; k += basis {
					t := k - bias
					if t < tMin {
						t = tMin
					} else if t > tMax {
						t = tMax
					}
					if q < t {
						break
					}
					out = append(out, digit(t+(q-t)%(basis-t)))
					q = (q - t) / (basis - t)
				}
				out = append(out, digit(q))
				bias = adapt(delta, h+1, h == b)
				delta = 0
				h++
			}
		}
		delta++
		n++
	}
	return string(out), true
}

// punycodeLesen dekodiert einen Teil nach RFC 3492 (ohne „xn--"). Für
// Namen, die schon als Punycode eingetippt werden: Sie müssen sich zurück
// in erlaubte Zeichen lesen lassen und genau so wieder kodieren — sonst
// stünde ein „xn--0" in der Verwaltung, das kein Browser auflöst.
func punycodeLesen(s string) ([]rune, bool) {
	const (
		basis = 36
		tMin  = 1
		tMax  = 26
		skew  = 38
		damp  = 700
	)
	adapt := func(delta, anzahl int, erstes bool) int {
		if erstes {
			delta /= damp
		} else {
			delta /= 2
		}
		delta += delta / anzahl
		k := 0
		for delta > ((basis-tMin)*tMax)/2 {
			delta /= basis - tMin
			k += basis
		}
		return k + (basis-tMin+1)*delta/(delta+skew)
	}
	var out []rune
	rest := s
	if i := strings.LastIndexByte(s, '-'); i >= 0 {
		for _, c := range s[:i] {
			out = append(out, c)
		}
		rest = s[i+1:]
	}
	n, i, bias := 128, 0, 72
	for p := 0; p < len(rest); {
		alt, w := i, 1
		for k := basis; ; k += basis {
			if p >= len(rest) {
				return nil, false
			}
			c := rest[p]
			p++
			var d int
			switch {
			case c >= 'a' && c <= 'z':
				d = int(c - 'a')
			case c >= '0' && c <= '9':
				d = int(c-'0') + 26
			default:
				return nil, false
			}
			if d*w > 1<<30-i {
				return nil, false
			}
			i += d * w
			t := k - bias
			if t < tMin {
				t = tMin
			} else if t > tMax {
				t = tMax
			}
			if d < t {
				break
			}
			if w > 1<<30/(basis-t) {
				return nil, false
			}
			w *= basis - t
		}
		bias = adapt(i-alt, len(out)+1, alt == 0)
		n += i / (len(out) + 1)
		if n > unicode.MaxRune || len(out) >= aussenTeilMax {
			return nil, false
		}
		i %= len(out) + 1
		out = append(out[:i], append([]rune{rune(n)}, out[i:]...)...)
		i++
	}
	return out, true
}

// ---------------------------------------------------------------- Speicher

// aussenStelle: die eingetragene Adresse im Speicher und, je Name, was
// zuletzt unter ihm ankam. Nur Zeiten und Ja/Nein — keine Adressen.
type aussenStelle struct {
	mu      sync.Mutex
	geladen bool
	wert    *aussenAdresse
	spuren  map[string]*aussenSpur
	kennung string // keyServerKennung, nach dem ersten Lesen
}

// aussenSpur: was unter einem Namen zuletzt ankam.
type aussenSpur struct {
	// Über einen Reverse-Proxy (eine der weitergereicht-Kopfzeilen).
	proxy   time.Time
	mitXFF  bool // X-Forwarded-For (oder Forwarded) kam mit
	protoDa bool // der Proxy sagte, ob verschlüsselt (X-Forwarded-Proto)
	verschl bool // verschlüsselt angekommen (TLS oder X-Forwarded-Proto: https)
	// Ohne jede Proxy-Kopfzeile, von einer Adresse ausserhalb des
	// Heimnetzes: eine Portfreigabe direkt auf Bobcine.
	direkt        time.Time
	direktVerschl bool
	// direktEigen: zuletzt direkt am eigenen Port (istFreigabePort) — der
	// Router leitet ihn weiter.
	direktEigen time.Time
}

// aussenSpurenMax: mehr Namen merkt sich Bobcine nicht (BOBCINE_HOSTS und
// die eingetragene Adresse sind wenige).
const aussenSpurenMax = 16

// aussenWert: die eingetragene Adresse, beim ersten Mal aus der Datenbank.
func (s *Server) aussenWert() *aussenAdresse {
	s.aussen.mu.Lock()
	defer s.aussen.mu.Unlock()
	if !s.aussen.geladen && s.st != nil {
		s.aussen.geladen = true
		if roh := s.st.Setting(context.Background(), keyAussenAdresse, ""); roh != "" {
			if a, err := aussenAdresseLesen(roh); err == nil {
				s.aussen.wert = &a
			}
		}
	}
	return s.aussen.wert
}

// serverKennung: keyServerKennung, beim ersten Mal gelesen oder erzeugt und
// gespeichert (ein einziges Mal, nie wieder). Leer ohne Datenbank.
func (s *Server) serverKennung(ctx context.Context) string {
	s.aussen.mu.Lock()
	defer s.aussen.mu.Unlock()
	if s.aussen.kennung != "" || s.st == nil {
		return s.aussen.kennung
	}
	k := s.st.Setting(ctx, keyServerKennung, "")
	if !gueltigeServerKennung(k) {
		b := make([]byte, 12)
		if _, err := rand.Read(b); err != nil {
			return ""
		}
		k = hex.EncodeToString(b)
		if err := s.st.SetSetting(ctx, keyServerKennung, k); err != nil {
			return ""
		}
	}
	s.aussen.kennung = k
	return k
}

// gueltigeServerKennung: 24 Kleinbuchstaben-Hexziffern.
func gueltigeServerKennung(k string) bool {
	if len(k) != 24 {
		return false
	}
	for _, c := range k {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (s *Server) aussenSetzen(a *aussenAdresse) {
	s.aussen.mu.Lock()
	s.aussen.geladen, s.aussen.wert = true, a
	s.aussen.mu.Unlock()
}

// umgebungsHosts: die Namen aus BOBCINE_HOSTS, klein und ohne Port.
func umgebungsHosts() []string {
	var out []string
	for _, u := range umgebungsAdressen() {
		if !slices.Contains(out, u.Host) {
			out = append(out, u.Host)
		}
	}
	return out
}

// hostOhnePort: „Name:443" → „name".
func hostOhnePort(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if x, _, err := net.SplitHostPort(h); err == nil {
		h = x
	}
	return strings.TrimSuffix(strings.Trim(h, "[]"), ".")
}

// istAussenName: name ist die eingetragene Adresse oder steht in
// BOBCINE_HOSTS. Läuft bei jeder Anfrage — darum ohne Liste und Map.
func (s *Server) istAussenName(name string) bool {
	if name == "" {
		return false
	}
	if a := s.aussenWert(); a != nil && a.Host == name {
		return true
	}
	roh := umgebung.Wert("BOBCINE_HOSTS")
	if roh == "" || !strings.Contains(strings.ToLower(roh), name) {
		return false
	}
	for _, n := range umgebungsHosts() {
		if n == name {
			return true
		}
	}
	return false
}

// aussenSpurMerken (Middleware): Kommt eine Anfrage unter einem der Namen
// von aussen an, merkt sich Bobcine wann und wie. Die Einordnung der
// Anfrage selbst (herkunftVon) bleibt davon unberührt.
func (s *Server) aussenSpurMerken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.aussenAnfrage(r)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) aussenAnfrage(r *http.Request) {
	// Über den Vermittler: ein eigener Weg mit eigenem Zustand.
	if v, _ := r.Context().Value(ctxVonAussen).(bool); v {
		return
	}
	if r.Header.Get(kopfSelbsttest) == selbstKennzeichen() {
		return // Bobcine selbst (fern_direkt.go)
	}
	name := hostOhnePort(r.Host)
	if !s.istAussenName(name) {
		// Ein Proxy, der den Host umschreibt, nennt den alten in
		// X-Forwarded-Host.
		fh := hostOhnePort(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0])
		if !s.istAussenName(fh) {
			return
		}
		name = fh
	}
	weitergereicht := false
	for _, k := range weitergereichtKoepfe {
		if r.Header.Get(k) != "" {
			weitergereicht = true
			break
		}
	}
	// Zu Hause unter dem Namen von aussen (eigener DNS im Heimnetz,
	// Hairpin-NAT im Router): kein Weg von aussen, nichts zu merken.
	if !weitergereicht && herkunftVon(r).ZuHause {
		return
	}
	weg := s.internetWegVon(r)
	if weg.verdeckt {
		return
	}
	proto := weitergereichtProto(r)
	fwd := strings.ToLower(r.Header.Get("Forwarded"))
	_, port := hostUndPort(r.Host)
	eigen := s.istFreigabePort(port) && weg.direkt
	jetzt := time.Now()

	s.aussen.mu.Lock()
	defer s.aussen.mu.Unlock()
	if s.aussen.spuren == nil {
		s.aussen.spuren = map[string]*aussenSpur{}
	}
	sp := s.aussen.spuren[name]
	if sp == nil {
		if len(s.aussen.spuren) >= aussenSpurenMax {
			return
		}
		sp = &aussenSpur{}
		s.aussen.spuren[name] = sp
	}
	if weitergereicht {
		sp.proxy = jetzt
		sp.mitXFF = r.Header.Get("X-Forwarded-For") != "" || strings.Contains(fwd, "for=")
		sp.protoDa = proto != "" || r.TLS != nil
		sp.verschl = r.TLS != nil || proto == "https"
		return
	}
	sp.direkt = jetzt
	sp.direktVerschl = r.TLS != nil
	if eigen {
		sp.direktEigen = jetzt
	}
}

func (s *Server) aussenSpurVon(name string) aussenSpur {
	s.aussen.mu.Lock()
	defer s.aussen.mu.Unlock()
	if sp := s.aussen.spuren[name]; sp != nil {
		return *sp
	}
	return aussenSpur{}
}

// ---------------------------------------------------------------- Wege

// fernWeg: ein Weg von aussen, wie ihn GET /admin/remote beschreibt.
type fernWeg struct {
	Art            string     `json:"art"` // "vermittler" oder "adresse"
	Adresse        string     `json:"adresse,omitempty"`
	Quelle         string     `json:"quelle,omitempty"` // "verwaltung" oder "umgebung" (BOBCINE_HOSTS)
	Stand          string     `json:"stand"`            // "verbunden", "eingetragen", "gesehen", "fehlt"
	ZuletztGesehen *time.Time `json:"zuletztGesehen,omitempty"`
	Verschluesselt bool       `json:"verschluesselt"`
	Warnung        bool       `json:"warnung,omitempty"`
	Hinweis        string     `json:"hinweis,omitempty"`
}

// adresseWeg beschreibt einen Namen von aussen und das, was unter ihm
// zuletzt ankam.
func (s *Server) adresseWeg(w http.ResponseWriter, a aussenAdresse, quelle string) fernWeg {
	sp := s.aussenSpurVon(a.Host)
	weg := fernWeg{Art: "adresse", Adresse: a.Text(), Quelle: quelle, Stand: "eingetragen",
		Verschluesselt: a.Verschluesselt()}
	var hinweise []string
	if !sp.direkt.IsZero() && !sp.direktVerschl && sp.direkt.After(sp.proxy) {
		weg.Warnung = true
		if sp.direktEigen.Equal(sp.direkt) {
			hinweise = append(hinweise, tr(w, "Zuletzt kam hier eine unverschlüsselte Anfrage an (http://). Bobcine hat sie abgelehnt — die Adresse in der App muss mit https:// beginnen."))
		} else {
			hinweise = append(hinweise, tr(w, "Anfragen kommen ohne X-Forwarded-For an — Portfreigabe statt Proxy? "+
				"Unverschlüsselt und unsicher: Bitte einen Reverse-Proxy mit HTTPS davor stellen und die Portfreigabe im Router entfernen."))
		}
	}
	if !sp.proxy.IsZero() && !sp.mitXFF && sp.proxy.After(sp.direkt) {
		weg.Warnung = true
		hinweise = append(hinweise, tr(w, "Der Reverse-Proxy schickt kein X-Forwarded-For mit. Bitte die Kopfzeile im Proxy ergänzen."))
	}
	if !a.Verschluesselt() {
		weg.Warnung = true
		hinweise = append(hinweise, tr(w, "Die Adresse beginnt mit http:// — unterwegs liefe alles unverschlüsselt, auch PIN und Passwort. Besser https:// über einen Reverse-Proxy."))
	} else if !sp.proxy.IsZero() && sp.protoDa && !sp.verschl && sp.proxy.After(sp.direkt) {
		weg.Warnung = true
		hinweise = append(hinweise, tr(w, "Der Reverse-Proxy meldet unverschlüsselte Anfragen (X-Forwarded-Proto: http)."))
	}
	letzte := sp.proxy
	if sp.direkt.After(letzte) {
		letzte = sp.direkt
	}
	if letzte.IsZero() {
		hinweise = append(hinweise, tr(w, "Noch keine Anfrage von aussen gesehen — vom Handy ohne WLAN einmal öffnen."))
	} else {
		weg.Stand = "gesehen"
		t := letzte.UTC().Truncate(time.Minute)
		weg.ZuletztGesehen = &t
		if !weg.Warnung {
			hinweise = append(hinweise, tr(w, "Anfragen von aussen kommen an."))
		}
	}
	weg.Hinweis = strings.Join(hinweise, " ")
	return weg
}

// fernWege: alle Wege von aussen — der Vermittler, die eingetragene
// Adresse und die Namen aus BOBCINE_HOSTS.
func (s *Server) fernWege(w http.ResponseWriter, vermittler map[string]any) []fernWeg {
	var wege []fernWeg
	if vermittler != nil {
		weg := fernWeg{Art: "vermittler", Stand: "eingetragen", Verschluesselt: true}
		weg.Adresse, _ = vermittler["vermittler"].(string)
		if v, _ := vermittler["verbunden"].(bool); v {
			weg.Stand = "verbunden"
		} else if f, _ := vermittler["letzterFehler"].(string); f != "" {
			weg.Warnung, weg.Hinweis = true, f
		}
		wege = append(wege, weg)
	} else {
		wege = append(wege, fernWeg{Art: "vermittler", Stand: "fehlt"})
	}
	eigene := s.aussenWert()
	umg := umgebungsHosts()
	if eigene != nil {
		quelle := "verwaltung"
		for _, n := range umg {
			if n == eigene.Host {
				quelle = "umgebung"
			}
		}
		wege = append(wege, s.adresseWeg(w, *eigene, quelle))
	}
	// BOBCINE_HOSTS nennt meist nur Namen. Was davon funktioniert, weiss
	// fernMoeglich: die erste Adresse unter diesem Namen.
	moeglich := s.fernMoeglich()
	for _, n := range umg {
		if eigene != nil && n == eigene.Host {
			continue
		}
		for _, t := range append(moeglich[:len(moeglich):len(moeglich)], "https://"+n) {
			if a, err := aussenAdresseLesen(t); err == nil && a.Host == n {
				wege = append(wege, s.adresseWeg(w, a, "umgebung"))
				break
			}
		}
	}
	if eigene == nil && len(umg) == 0 {
		wege = append(wege, fernWeg{Art: "adresse", Stand: "fehlt",
			Hinweis: tr(w, "Noch keine eigene Adresse eingetragen.")})
	}
	return wege
}

// adresseAussenFuer: die eine Adresse von aussen für Apps bis 0.1.71 und für
// Einladungen — die beste aus fernAdressen; nur eine http://-Adresse in
// einem VPN bleibt, wie sie eingetragen ist (das eigene Zertifikat kennen
// diese Apps nicht). Nur für Anfragen von zu Hause oder angemeldete: Wer von
// unterwegs ohne Anmeldung fragt (etwa über den Vermittler), erfährt sie
// nicht.
func (s *Server) adresseAussenFuer() string {
	liste := s.fernAdressen()
	if len(liste) == 0 {
		return ""
	}
	if a := s.aussenWert(); a != nil && a.Schema == "http" && vpnHost(a.Host) {
		return a.Text()
	}
	return liste[0]
}

// adresseAussenZuHause: adresseAussenFuer, aber nur für Anfragen von zu
// Hause (für /hello, das ohne Anmeldung antwortet).
func (s *Server) adresseAussenZuHause(r *http.Request) string {
	if vonAussen(r) {
		return ""
	}
	return s.adresseAussenFuer()
}

// mitAdresseAussen ergänzt eine Antwort, die ein Token ausgibt (Anmelden,
// Einladung, Code vom Fernseher), um die Wege von aussen: „adressenAussen"
// (alle, die beste zuerst), „zertifikat" (der Fingerabdruck des eigenen
// Zertifikats) und für ältere Apps „adresseAussen". Das Gerät ist ab jetzt
// angemeldet und darf die Wege von unterwegs kennen.
func (s *Server) mitAdresseAussen(m map[string]any) map[string]any {
	liste := s.fernAdressen()
	if liste == nil {
		liste = []string{}
	}
	m["adressenAussen"] = liste
	if a := s.adresseAussenFuer(); a != "" {
		m["adresseAussen"] = a
	}
	if z := s.eigenesZertifikat(); z != "" && len(liste) > 0 {
		m["zertifikat"] = z
	}
	return m
}

// AussenUrsprung: die Adressen von aussen als Ursprünge für die
// Content-Security-Policy der Web-App (connect-src), mit Leerzeichen
// getrennt. Damit kann „Prüfen" in der Verwaltung vom Browser aus
// <adresse>/api/v1/health abfragen — nur dort, wo Bobcine selbst
// erreichbar sein soll. Jede Adresse ist geprüft (aussenAdresseLesen):
// kein Leerzeichen, kein Semikolon, nichts, was die Regel aufbrechen könnte.
func (s *Server) AussenUrsprung() string {
	out := s.fernMoeglich()
	// Dazu, was Apps von früher noch gemerkt haben: die Adresse genau so,
	// wie sie eingetragen ist, und „https://name".
	if a := s.aussenWert(); a != nil && !slices.Contains(out, a.Text()) {
		out = append(out, a.Text())
	}
	for _, n := range umgebungsHosts() {
		if a, err := aussenAdresseLesen("https://" + n); err == nil && !slices.Contains(out, a.Text()) {
			out = append(out, a.Text())
		}
	}
	return strings.Join(out, " ")
}

// AussenUrsprungFuer: AussenUrsprung, aber nicht für Fremde. Die Seite
// liefert Bobcine jedem aus, der den Port findet; der DDNS-Name verriete oft
// den Familiennamen, und die Adressen im VPN gehen auch niemanden etwas an.
func (s *Server) AussenUrsprungFuer(r *http.Request) string {
	if s.vielleichtFremd(r) {
		return ""
	}
	return s.AussenUrsprung()
}

// vielleichtFremd: Die Anfrage kommt von unterwegs — oder es lässt sich
// nicht ausschliessen.
func (s *Server) vielleichtFremd(r *http.Request) bool {
	h := herkunftVon(r)
	weg := s.internetWegVon(r) // in Docker verdeckt das Gateway, wer fragt
	return !h.ZuHause && (h.Grund == grundWeitergereicht || h.Grund == grundVermittler || weg.direkt && !weg.verdeckt)
}

// ---------------------------------------------------------------- Verwaltung

// adminAussenAdresse: GET /admin/remote/adresse — die eingetragene Adresse
// und die Namen aus BOBCINE_HOSTS (nur lesen).
func (s *Server) adminAussenAdresse(w http.ResponseWriter, r *http.Request) {
	adresse := ""
	if a := s.aussenWert(); a != nil {
		adresse = a.Text()
	}
	umg := umgebungsHosts()
	if umg == nil {
		umg = []string{}
	}
	ok(w, map[string]any{"adresse": adresse, "umgebung": umg})
}

// adminAussenAdresseSetzen: PUT /admin/remote/adresse — eintragen oder mit
// leerem Wert entfernen. Nur der Besitzer, mit dem Code noch einmal
// (api.go): Ein erlaubter Name schwächt den Schutz vor DNS-Rebinding für
// genau diesen Namen.
func (s *Server) adminAussenAdresseSetzen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Adresse string `json:"adresse"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	roh := strings.TrimSpace(in.Adresse)
	if roh == "" {
		if err := s.st.SetSetting(r.Context(), keyAussenAdresse, ""); err != nil {
			failErr(w, err)
			return
		}
		s.aussenSetzen(nil)
		s.st.Log(r.Context(), "info", "verwaltung", "Eigene Adresse von aussen entfernt")
		ok(w, map[string]any{"adresse": ""})
		return
	}
	a, err := aussenAdresseLesen(roh)
	if err != nil {
		fail(w, http.StatusBadRequest, "Diese Adresse versteht Bobcine nicht. Erlaubt ist ein Name oder eine IP-Adresse, "+
			"wahlweise mit Port und https:// davor — etwa https://name.synology.me. Kein Pfad, kein Benutzername.")
		return
	}
	if err := s.st.SetSetting(r.Context(), keyAussenAdresse, a.Text()); err != nil {
		failErr(w, err)
		return
	}
	s.aussenSetzen(&a)
	// Ins Protokoll nur, dass sie sich geändert hat und ob verschlüsselt —
	// der Name selbst kann auf den Haushalt zurückführen.
	if a.Verschluesselt() {
		s.st.Log(r.Context(), "info", "verwaltung", "Eigene Adresse von aussen eingetragen (https)")
	} else {
		s.st.Log(r.Context(), "warn", "verwaltung", "Eigene Adresse von aussen eingetragen (http, unverschlüsselt)")
	}
	ok(w, map[string]any{"adresse": a.Text()})
}
