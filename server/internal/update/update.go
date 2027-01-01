// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package update hält Bobcine auf dem neuesten Stand: nachsehen, ob es auf
// GitHub eine neuere Fassung gibt, und sie einsetzen.
//
// Einsetzen heisst: die Unterschrift unter pruefsummen.txt prüfen, das
// Paket für diese Plattform laden, die Prüfsumme gegen pruefsummen.txt
// halten, die Binärdatei neben die laufende legen, umbenennen, neu
// starten.
//
// Die Unterschrift ist der eigentliche Schutz. Die Prüfsumme allein kommt
// aus derselben Veröffentlichung wie das Paket — wer dort ein Paket
// austauschen kann (etwa mit einem gestohlenen GitHub-Token), tauscht die
// Prüfsumme gleich mit. Die Unterschrift dagegen entsteht mit einem
// Schlüssel, der nur im Veröffentlichungs-Ablauf liegt; der öffentliche
// Gegenpart steht unten fest im Code. Ohne gültige Unterschrift setzt
// Bobcine nichts ein. Geht irgendwo etwas schief, bleibt die alte
// Datei unberührt — ein halb geschriebenes Bobcine gibt es nicht.
//
// Im Container geht das nicht: dort ist die Binärdatei Teil des Abbilds,
// und das Abbild tauscht man als Ganzes. Bobcine sagt dann, dass es eine
// neue Fassung gibt, und wie man sie holt.
package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Release ist eine Veröffentlichung auf GitHub, soweit es hier zählt.
type Release struct {
	Version   string    `json:"version"` // ohne „v"
	Tag       string    `json:"tag"`
	URL       string    `json:"url"` // die Seite zum Lesen
	Published time.Time `json:"published"`
	Notizen   string    `json:"notizen,omitempty"`
	// Repo: wo sie gefunden wurde (owner/name) — das Release-Repository
	// oder, solange es das noch nicht gibt, eines aus Pruefer.Ersatz.
	Repo   string `json:"repo"`
	assets map[string]asset
}

type asset struct {
	name, browserURL, apiURL string
	size                     int64
}

type Pruefer struct {
	Repo string // owner/name
	// Ersatz: weitere Repositories, falls es unter Repo (noch) keine
	// Veröffentlichung gibt (GitHub antwortet 404). So findet ein Server
	// seine Updates auch dann, wenn das öffentliche Release-Repository
	// noch nicht angelegt ist und die Fassungen noch im Code-Repository
	// erscheinen.
	Ersatz  []string
	Version string // die laufende, ohne „v"
	Token   string // nur bei einem privaten Repository (etwa einem privaten Fork); sonst leer
	HTTP    *http.Client
	API     string // zum Testen; sonst https://api.github.com
}

func (p *Pruefer) api() string {
	if p.API != "" {
		return p.API
	}
	return "https://api.github.com"
}

func (p *Pruefer) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: weiterleitungPruefen}
}

// ladeClient holt das Paket. Ohne feste Gesamtzeit: Timeout gilt bei
// net/http auch für den Inhalt, und dreissig Sekunden reichen für ein paar
// Dutzend MB an einem langsamen Anschluss nicht. Dafür bricht laden ab,
// sobald eine Weile gar nichts mehr kommt.
func (p *Pruefer) ladeClient() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	return &http.Client{Transport: t, CheckRedirect: weiterleitungPruefen}
}

// weiterleitungPruefen: GitHub leitet Downloads auf einen anderen Rechner
// weiter — aber nie von https auf http. Was ankommt, schützt zwar die
// Unterschrift; unverschlüsselt sähe trotzdem jeder unterwegs mit, welche
// Fassung hier läuft, und könnte den Abruf beliebig stören.
func weiterleitungPruefen(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("zu viele Weiterleitungen")
	}
	if req.URL.Scheme != "https" && via[len(via)-1].URL.Scheme == "https" {
		return errors.New("GitHub leitet auf eine unverschlüsselte Adresse weiter — abgebrochen")
	}
	return nil
}

func (p *Pruefer) anfrage(ctx context.Context, url, accept string) (*http.Response, error) {
	return p.anfrageMit(ctx, p.client(), url, accept)
}

func (p *Pruefer) anfrageMit(ctx context.Context, c *http.Client, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "Bobcine/"+p.Version)
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 && p.Token == "" {
		resp.Body.Close()
		// Ein öffentliches Repository braucht kein Token. 404 heisst dann:
		// noch keine Veröffentlichung — oder doch ein privates (Fork).
		return nil, fehltErr{errors.New("Auf GitHub gibt es zu " + p.Repo + " noch keine Veröffentlichung. " +
			"Ist das Repository privat (etwa ein eigener Fork), braucht Bobcine ein Token (BOBCINE_GITHUB_TOKEN)")}
	}
	// 403 mit aufgebrauchtem Kontingent ist kein kaputtes Token, sondern
	// „zu oft gefragt" — das soll nicht als „Token ungültig" erscheinen.
	// Ebenso die „zweite" Grenze (Retry-After, ohne X-RateLimit-Remaining).
	// Ohne Token kann ein 403 ohnehin nichts mit einem Token zu tun haben:
	// Dann ist es das Kontingent für Abfragen ohne Anmeldung (60 je Stunde
	// und Adresse — hinter einem gemeinsamen Anschluss schnell erreicht).
	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		begrenzt := resp.StatusCode == 429 || resp.Header.Get("X-RateLimit-Remaining") == "0" ||
			resp.Header.Get("Retry-After") != ""
		if begrenzt || p.Token == "" {
			resp.Body.Close()
			return nil, ErrKontingent
		}
	}
	if resp.StatusCode == 401 || resp.StatusCode == 403 || (resp.StatusCode == 404 && p.Token != "") {
		resp.Body.Close()
		// Was die Antwort heisst, genauer sagen: 401 = abgelaufen oder
		// falsch abgeschrieben; 404 mit Token = gültig, sieht aber das
		// Repository nicht (beim Erstellen nicht ausgewählt).
		grund := ""
		switch resp.StatusCode {
		case 401:
			grund = "Das Token ist abgelaufen oder falsch eingefügt."
		case 404:
			grund = "Das Token gilt, sieht das Repository aber nicht: Beim Erstellen unter „Repository access“ das Repository " +
				p.Repo + " auswählen und bei „Contents“ Lesezugriff geben — oder ein klassisches Token mit dem Bereich „repo“ nehmen."
		}
		err := fmt.Errorf("%w (GitHub antwortet %d). %s", ErrTokenUngueltig, resp.StatusCode, grund)
		if resp.StatusCode == 404 {
			return nil, fehltErr{err}
		}
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub antwortet mit %d", resp.StatusCode)
	}
	return resp, nil
}

// ErrKontingent: GitHub lässt gerade keine weiteren Abfragen zu. Ohne
// Token sind es 60 je Stunde und öffentlicher Adresse.
var ErrKontingent = errors.New("GitHub lässt gerade keine weiteren Abfragen zu (Kontingent aufgebraucht) — in einer Stunde nochmal. " +
	"Ohne Token erlaubt GitHub nur wenige Abfragen je Stunde und Internetanschluss")

// ErrTokenUngueltig: GitHub nimmt das Token nicht an — meist ist es
// abgelaufen oder hat keinen Zugriff auf das Repository.
var ErrTokenUngueltig = errors.New("GitHub nimmt das Token nicht an — es ist abgelaufen oder hat keinen Zugriff auf das Repository. " +
	"Wer nicht Besitzer des Repositorys ist, braucht ein klassisches Token mit dem Bereich „repo“ (feingranulare Tokens gelten nur für eigene Repositories). " +
	"In der Verwaltung unter „Updates“ ein neues eintragen")

// fehltErr: GitHub kennt unter diesem Repository nichts (404). Nur dann
// versucht Neueste die Ersatz-Repositories.
type fehltErr struct{ error }

func (e fehltErr) Unwrap() error { return e.error }

// Neueste fragt GitHub nach der neuesten Veröffentlichung — erst unter
// Repo, dann, falls es dort keine gibt, unter den Ersatz-Repositories.
// Schlägt alles fehl, gilt der Fehler des ersten.
func (p *Pruefer) Neueste(ctx context.Context) (*Release, error) {
	var erster error
	for _, repo := range append([]string{p.Repo}, p.Ersatz...) {
		q := *p
		q.Repo = repo
		r, err := q.neuesteVon(ctx)
		if err == nil {
			return r, nil
		}
		if erster == nil {
			erster = err
		}
		var f fehltErr
		if !errors.As(err, &f) {
			break
		}
	}
	return nil, erster
}

func (p *Pruefer) neuesteVon(ctx context.Context) (*Release, error) {
	resp, err := p.anfrage(ctx, p.api()+"/repos/"+p.Repo+"/releases/latest", "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var d struct {
		TagName     string    `json:"tag_name"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Body        string    `json:"body"`
		Assets      []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
			DL   string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	// Notizen und Dateiliste sind ein paar hundert KB; mehr als 8 MB ist keine
	// Antwort von GitHub.
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&d); err != nil {
		return nil, err
	}
	r := &Release{Version: strings.TrimPrefix(d.TagName, "v"), Tag: d.TagName, URL: d.HTMLURL,
		Published: d.PublishedAt, Notizen: d.Body, Repo: p.Repo, assets: map[string]asset{}}
	for _, a := range d.Assets {
		r.assets[a.Name] = asset{name: a.Name, browserURL: a.DL, apiURL: a.URL, size: a.Size}
	}
	return r, nil
}

// Neuer sagt, ob a neuer ist als b — nach Zahlen, nicht nach Buchstaben:
// 0.1.10 ist neuer als 0.1.9. „dev" ist nie neuer und nie älter: wer
// aus dem Quelltext baut, bekommt keine Aufforderung.
func Neuer(a, b string) bool {
	if a == "dev" || b == "dev" || a == "" || b == "" {
		return false
	}
	pa, pb := teile(a), teile(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func teile(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	for i, t := range strings.SplitN(v, ".", 3) {
		if i >= 3 {
			break
		}
		n, _ := strconv.Atoi(strings.TrimFunc(t, func(r rune) bool { return r < '0' || r > '9' }))
		out[i] = n
	}
	return out
}

// Paketname für diese Plattform, so wie die Veröffentlichung ihn nennt.
func Paketname() string {
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return "bobcine-" + runtime.GOOS + "-" + runtime.GOARCH + ext
}

// AltNamen: so hiessen Paket und Binärdatei früher, der jüngste Name
// zuerst — Bobine, davor Lumen.
var AltNamen = []string{"bobine", "lumen"}

// AltPaketnamen: so hiess das Paket, als Bobcine noch Bobine (davor Lumen)
// hiess. Die Veröffentlichungen hängen es eine Weile zusätzlich an, damit
// Server mit einer Bobine- oder Lumen-Fassung ihr Update noch finden;
// Bobcine nimmt es nur, wenn das neue fehlt.
func AltPaketnamen() []string {
	rest := strings.TrimPrefix(Paketname(), "bobcine")
	namen := make([]string, 0, len(AltNamen))
	for _, n := range AltNamen {
		namen = append(namen, n+rest)
	}
	return namen
}

// Herunterladen holt das Paket für diese Plattform in den Ordner dir,
// prüft die Prüfsumme und packt die Binärdatei aus. Zurück kommt der
// Pfad der ausgepackten Datei.
func (p *Pruefer) Herunterladen(ctx context.Context, r *Release, dir string) (string, error) {
	a, ok := r.assets[Paketname()]
	for _, alt := range AltPaketnamen() {
		if ok {
			break
		}
		a, ok = r.assets[alt]
	}
	if !ok {
		return "", fmt.Errorf("für %s/%s gibt es in %s kein Paket", runtime.GOOS, runtime.GOARCH, r.Tag)
	}
	summen, ok := r.assets["pruefsummen.txt"]
	if !ok {
		return "", errors.New("der Veröffentlichung fehlen die Prüfsummen — so wird nichts eingesetzt")
	}

	sig, ok := r.assets["pruefsummen.txt.sig"]
	if !ok {
		return "", errors.New("die Veröffentlichung ist nicht unterschrieben — so wird nichts eingesetzt")
	}

	erwartet, err := p.pruefsumme(ctx, r, summen, sig, a.name)
	if err != nil {
		return "", err
	}

	paket := filepath.Join(dir, a.name)
	if err := p.laden(ctx, a, paket); err != nil {
		return "", err
	}
	ist, err := sha256Datei(paket)
	if err != nil {
		return "", err
	}
	if ist != erwartet {
		_ = os.Remove(paket)
		return "", errors.New("die Prüfsumme des Pakets stimmt nicht — es wird nicht eingesetzt")
	}

	bin := filepath.Join(dir, "bobcine-neu"+exeExt())
	// Im Paket heisst die Binärdatei bobcine; in einem Paket unter einem
	// alten Namen (siehe AltPaketnamen) bobine oder lumen.
	if err := auspacken(paket, "bobcine"+exeExt(), bin); err != nil {
		gefunden := false
		for _, n := range AltNamen {
			if auspacken(paket, n+exeExt(), bin) == nil {
				gefunden = true
				break
			}
		}
		if !gefunden {
			return "", err
		}
	}
	_ = os.Remove(paket)
	return bin, nil
}

func (p *Pruefer) pruefsumme(ctx context.Context, r *Release, summen, sig asset, name string) (string, error) {
	var buf bytes.Buffer
	raw, err := p.ladenKlein(ctx, summen)
	if err != nil {
		return "", err
	}
	sigRaw, err := p.ladenKlein(ctx, sig)
	if err != nil {
		return "", err
	}
	if err := PruefeSummen(raw, sigRaw, r.Tag); err != nil {
		return "", err
	}
	buf.Write(raw)
	for _, zeile := range strings.Split(buf.String(), "\n") {
		f := strings.Fields(zeile)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("in pruefsummen.txt steht nichts zu %s", name)
}

// laden holt eine Datei — ohne Token über die gewöhnliche Adresse (der
// Normalfall, das Repository ist öffentlich), mit Token über die API
// (bei einem privaten Fork der einzige Weg).
func (p *Pruefer) laden(ctx context.Context, a asset, ziel string) error {
	url, accept := a.browserURL, "application/octet-stream"
	if p.Token != "" && a.apiURL != "" {
		url = a.apiURL
	}
	// Kommt ladeStille lang kein Byte mehr, endet der Versuch.
	ctx, abbrechen := context.WithCancelCause(ctx)
	defer abbrechen(nil)
	stille := time.AfterFunc(ladeStille, func() { abbrechen(errLadenSteht) })
	defer stille.Stop()
	resp, err := p.anfrageMit(ctx, p.ladeClient(), url, accept)
	if err != nil {
		if errors.Is(context.Cause(ctx), errLadenSteht) {
			return errLadenSteht
		}
		return err
	}
	defer resp.Body.Close()
	// O_EXCL: Liegt dort schon etwas (auch ein Verweis, den jemand
	// hingelegt hat), wird nicht hineingeschrieben.
	_ = os.Remove(ziel)
	f, err := os.OpenFile(ziel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	// Ein Bobcine-Paket ist ein paar Dutzend MB gross; mehr als 300 MB ist
	// kein Paket, sondern ein Versuch, die Platte zu füllen.
	n, err := io.Copy(f, io.LimitReader(leserMitTakt{resp.Body, stille}, maxPaket+1))
	if err == nil && n > maxPaket {
		err = errors.New("das paket ist unerwartet gross")
	}
	if err != nil && errors.Is(context.Cause(ctx), errLadenSteht) {
		err = errLadenSteht
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = errors.New("der Download brach mittendrin ab — bitte noch einmal versuchen")
	}
	if err == nil {
		err = f.Close()
	} else {
		f.Close()
	}
	if err != nil {
		_ = os.Remove(ziel)
	}
	return err
}

const maxPaket = 300 << 20

// ladeStille: so lange darf beim Laden des Pakets nichts ankommen
// (Variable nur für die Tests).
var ladeStille = time.Minute

var errLadenSteht = errors.New("das Laden des Pakets steht — die Verbindung liefert nichts mehr")

// leserMitTakt schiebt die Frist mit jedem Stück hinaus.
type leserMitTakt struct {
	r     io.Reader
	frist *time.Timer
}

func (l leserMitTakt) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if n > 0 {
		l.frist.Reset(ladeStille)
	}
	return n, err
}

// ladenKlein holt eine kleine Datei (Prüfsummen, Unterschrift) in den
// Speicher, ohne Umweg über eine Datei mit vorhersagbarem Namen.
func (p *Pruefer) ladenKlein(ctx context.Context, a asset) ([]byte, error) {
	url, accept := a.browserURL, "application/octet-stream"
	if p.Token != "" && a.apiURL != "" {
		url = a.apiURL
	}
	resp, err := p.anfrage(ctx, url, accept)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// signierSchluessel ist der öffentliche Teil des Schlüssels, mit dem jede
// Veröffentlichung unterschrieben wird (cmd/bobcine-signieren).
// (Eine Variable nur, damit Tests einen eigenen Schlüssel einsetzen können.)
var signierSchluessel = "YqAofSZ1cBwbDGujXUZ4I7ufwml5UKphGbgawreXiHM="

// FassungsPraefix leitet die Zeile in pruefsummen.txt ein, die sagt, zu
// welcher Fassung die Datei gehört:
//
//	# bobcine-version: v0.1.20
//	# bobine-version: v0.1.20
//	# lumen-version: v0.1.20
//
// Warum: Die Unterschrift deckt pruefsummen.txt. Stünde die Fassung nicht
// darin, liesse sich eine ältere, echt unterschriebene Veröffentlichung
// samt Unterschrift unter einem neuen Tag noch einmal hochladen — und
// jeder Server spielte die alte Fassung (mit ihren alten Fehlern) als
// „Update" ein. Mit der Zeile gehört die Unterschrift zu genau einer
// Fassung.
//
// Die Zeilen mit den alten Namen stehen für Server, die noch eine Bobine-
// oder Lumen-Fassung haben: Sie suchen genau „# bobine-version:" (bzw.
// „# lumen-version:") und setzen ohne diese Zeile nichts ein. Stehen
// mehrere da, müssen alle dieselbe Fassung nennen.
//
// Noch ältere Lumen-Fassungen lesen pruefsummen.txt Zeile für Zeile und nehmen
// nur Zeilen mit genau zwei Feldern, deren zweites der Paketname ist. Die
// Kommentarzeile hat drei Felder und fällt dort durch — sie prüfen die
// Unterschrift (über die ganze Datei, Zeile eingeschlossen) und setzen
// neue Veröffentlichungen weiter ein.
const FassungsPraefix = "# bobcine-version:"

// AltFassungsPraefixe: dieselbe Zeile mit den Namen von früher (Bobine,
// davor Lumen).
var AltFassungsPraefixe = []string{"# bobine-version:", "# lumen-version:"}

// SignierteFassung liest die Fassung aus pruefsummen.txt — leer, wenn
// keine Zeile sie nennt (Veröffentlichungen vor dieser Regel).
//
// Gelesen werden alle Schreibweisen (FassungsPraefix und
// AltFassungsPraefixe). Nennen sie verschiedene Fassungen, gilt die Datei
// als ohne Fassung — es wird dann nichts eingesetzt.
func SignierteFassung(summen []byte) string {
	gefunden := ""
	for _, zeile := range strings.Split(string(summen), "\n") {
		zeile = strings.TrimSpace(zeile)
		for _, p := range append([]string{FassungsPraefix}, AltFassungsPraefixe...) {
			v, ok := strings.CutPrefix(zeile, p)
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			if gefunden != "" && v != gefunden {
				return ""
			}
			gefunden = v
		}
	}
	return gefunden
}

// PruefeSummen prüft pruefsummen.txt einer Veröffentlichung: Die
// Unterschrift muss vom eingebauten Schlüssel stammen, und die
// unterschriebene Fassung muss die sein, unter der die Veröffentlichung
// steht (tag, mit oder ohne „v").
//
// Fehlt die Fassungszeile, wird nichts eingesetzt. Das bricht nichts: Ein
// Server mit diesem Code kommt aus einer Veröffentlichung, die die Zeile
// schon trägt, und aktualisiert nur auf neuere — die tragen sie auch.
// Fehlt sie, ist es eine ältere Veröffentlichung unter neuem Namen.
func PruefeSummen(summen, sigB64 []byte, tag string) error {
	if !Unterschrieben(summen, sigB64) {
		return errors.New("die Unterschrift der Veröffentlichung stimmt nicht — es wird nichts eingesetzt")
	}
	v := SignierteFassung(summen)
	if v == "" {
		return errors.New("pruefsummen.txt nennt keine Fassung — womöglich eine ältere Veröffentlichung unter neuem Namen; es wird nichts eingesetzt")
	}
	ohneV := func(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "v") }
	if ohneV(tag) == "" || ohneV(v) != ohneV(tag) {
		return fmt.Errorf("die Unterschrift gilt für Fassung %s, die Veröffentlichung heisst aber %s — es wird nichts eingesetzt", v, tag)
	}
	return nil
}

// Unterschrieben prüft die Unterschrift (Base64) über inhalt.
func Unterschrieben(inhalt, sigB64 []byte) bool {
	pub, err := base64.StdEncoding.DecodeString(signierSchluessel)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), inhalt, sig)
}

func sha256Datei(pfad string) (string, error) {
	f, err := os.Open(pfad)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func exeExt() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// auspacken holt genau eine Datei aus dem Paket — die Binärdatei. Alles
// andere (Lizenz, Lesemich) liegt beim Benutzer schon.
func auspacken(paket, gesucht, ziel string) error {
	schreiben := func(r io.Reader) error {
		f, err := os.OpenFile(ziel, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		// Auch ausgepackt höchstens 300 MB — ein Paket, das beim Auspacken
		// wächst und wächst, ist kein Bobcine.
		n, err := io.Copy(f, io.LimitReader(r, maxPaket+1))
		if err == nil && n > maxPaket {
			err = errors.New("die ausgepackte datei ist unerwartet gross")
		}
		if err != nil {
			f.Close()
			_ = os.Remove(ziel)
			return err
		}
		return f.Close()
	}
	if strings.HasSuffix(paket, ".zip") {
		z, err := zip.OpenReader(paket)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, f := range z.File {
			if filepath.Base(f.Name) == gesucht && !f.FileInfo().IsDir() {
				rc, err := f.Open()
				if err != nil {
					return err
				}
				defer rc.Close()
				return schreiben(rc)
			}
		}
		return fmt.Errorf("im Paket liegt kein %s", gesucht)
	}
	f, err := os.Open(paket)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == gesucht {
			return schreiben(tr)
		}
	}
	return fmt.Errorf("im Paket liegt kein %s", gesucht)
}

// eigenerPfad wird beim Start festgehalten. Nach dem Umbenennen zeigt
// /proc/self/exe nämlich auf die beiseitegelegte alte Datei — und ein
// Neustart darüber würde die alte Fassung starten.
var eigenerPfad, _ = os.Executable()

// Einsetzen ersetzt die laufende Binärdatei durch die neue. Vorher muss die
// neue zeigen, dass sie auf diesem Rechner überhaupt startet (startprobe).
// Die alte bleibt als bobcine.alt (bzw. <name>.alt) liegen: Scheitert die
// neue beim Start, geht es mit ihr weiter (ZurueckNachFehlstart).
func Einsetzen(neu string) (alt string, err error) {
	self := eigenerPfad
	if self == "" {
		return "", errors.New("der eigene Pfad ist unbekannt")
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return "", err
	}
	// Muss auf derselben Platte liegen, sonst geht das Umbenennen nicht.
	nebenan := self + ".neu"
	_ = os.Remove(nebenan)
	if err := kopieren(neu, nebenan); err != nil {
		// Volle Platte: kein halbes Bobcine liegen lassen.
		_ = os.Remove(nebenan)
		return "", err
	}
	if err := startprobe(nebenan); err != nil {
		_ = os.Remove(nebenan)
		return "", fmt.Errorf("die neue Fassung startet auf diesem Rechner nicht — es bleibt bei der alten: %w", err)
	}
	alt = self + ".alt"
	_ = os.Remove(alt)
	_ = os.Remove(self + ".fehlgeschlagen") // von einem früheren Versuch
	// Am liebsten ohne Lücke: die alte Datei bekommt einen zweiten Namen,
	// dann ersetzt die neue sie in einem Schritt. Fällt der Strom dazwischen
	// aus, liegt unter dem eigenen Namen immer ein ganzes Bobcine.
	if os.Link(self, alt) == nil {
		if err := os.Rename(nebenan, self); err == nil {
			return alt, nil
		}
		// Windows ersetzt keine laufende Datei: dann in zwei Schritten.
		_ = os.Remove(alt)
	}
	if err := os.Rename(self, alt); err != nil {
		_ = os.Remove(nebenan)
		return "", fmt.Errorf("die laufende Datei lässt sich nicht beiseitelegen: %w", err)
	}
	if err := os.Rename(nebenan, self); err != nil {
		// Zurück, wie es war.
		_ = os.Rename(alt, self)
		_ = os.Remove(nebenan)
		return "", fmt.Errorf("die neue Datei lässt sich nicht einsetzen: %w", err)
	}
	return alt, nil
}

// startprobe startet die neue Binärdatei einmal mit „-h": Sie druckt ihre
// Hilfe und endet, ohne Daten oder Ports anzufassen. Das zeigt, was keine
// Prüfsumme sieht — dass sie für diesen Rechner gebaut ist und ihre
// Bibliotheken findet (eine ältere glibc etwa liesse sie gar nicht erst
// anlaufen). Eine Variable nur für die Tests.
var startprobe = func(pfad string) error {
	ctx, ab := context.WithTimeout(context.Background(), 30*time.Second)
	defer ab()
	cmd := exec.CommandContext(ctx, pfad, "-h")
	cmd.WaitDelay = 2 * time.Second
	aus, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	zeile, _, _ := strings.Cut(strings.TrimSpace(string(aus)), "\n")
	if r := []rune(zeile); len(r) > 200 {
		zeile = string(r[:200]) + "…"
	}
	if zeile != "" {
		return fmt.Errorf("%w (%s)", err, zeile)
	}
	return err
}

// Umgebungsvariablen zwischen zwei Fassungen: Neustart sagt der neuen, von
// welcher sie kommt; geht sie wieder zurück, sagt sie der alten, warum.
const (
	umgebungNach    = "BOBCINE_NACH_UPDATE_VON"
	umgebungZurueck = "BOBCINE_UPDATE_ZURUECK"
)

// NachUpdate: Startet dieser Prozess gerade nach einem Selbst-Update? von
// ist die Fassung davor. Gilt nur für diesen einen Start.
func NachUpdate() (von string) {
	von = os.Getenv(umgebungNach)
	_ = os.Unsetenv(umgebungNach)
	return von
}

// Zurueckgenommen: Hat eine neue Fassung beim Start aufgegeben und wieder
// diese hier gestartet? Leer, wenn nicht.
func Zurueckgenommen() (fassung, grund string) {
	fassung, grund, _ = strings.Cut(os.Getenv(umgebungZurueck), "|")
	_ = os.Unsetenv(umgebungZurueck)
	return fassung, grund
}

// ZurueckNachFehlstart legt nach einem gescheiterten ersten Start die
// vorige Fassung wieder hin und startet sie. Kehrt nur zurück, wenn auch
// das nicht geht. Die gescheiterte bleibt als <name>.fehlgeschlagen liegen.
func ZurueckNachFehlstart(fassung string, grund error) error {
	self, err := filepath.EvalSymlinks(eigenerPfad)
	if err != nil {
		return err
	}
	if err := zuruecktauschen(self); err != nil {
		return err
	}
	text := strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		return r
	}, grund.Error())
	if r := []rune(text); len(r) > 500 {
		text = string(r[:500]) + "…"
	}
	return starten(self, umgebungZurueck+"="+fassung+"|"+text)
}

// zuruecktauschen: <name>.alt wieder an den Platz von <name>.
func zuruecktauschen(self string) error {
	alt, weg := self+".alt", self+".fehlgeschlagen"
	if info, err := os.Lstat(alt); err != nil || !info.Mode().IsRegular() {
		return errors.New("die vorige Fassung liegt nicht mehr da")
	}
	_ = os.Remove(weg)
	if err := os.Rename(self, weg); err != nil {
		return err
	}
	if err := os.Rename(alt, self); err != nil {
		_ = os.Rename(weg, self)
		return err
	}
	return nil
}

func kopieren(von, nach string) error {
	in, err := os.Open(von)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(nach, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	// Auf der Platte, bevor umbenannt wird — sonst liegt nach einem
	// Stromausfall eine leere Datei unter dem eigenen Namen.
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Neustart startet Bobcine neu — mit denselben Argumenten. Auf Unix wird
// der laufende Prozess ersetzt; auf Windows startet ein neuer, und dieser
// hier geht. von: nach einem Selbst-Update die Fassung, die bisher lief
// (NachUpdate), sonst leer.
func Neustart(von string) error {
	if eigenerPfad == "" {
		return errors.New("der eigene Pfad ist unbekannt")
	}
	if von == "" {
		return starten(eigenerPfad, "")
	}
	return starten(eigenerPfad, umgebungNach+"="+von)
}

func starten(pfad, zusatz string) error {
	env := os.Environ()
	if zusatz != "" {
		env = append(env, zusatz)
	}
	if runtime.GOOS == "windows" {
		cmd := exec.Command(pfad, os.Args[1:]...)
		cmd.Env = env
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		if err := cmd.Start(); err != nil {
			return err
		}
		os.Exit(0)
		return nil
	}
	return neuAusfuehren(pfad, os.Args, env)
}
