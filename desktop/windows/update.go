// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Der Update-Hinweis. Bobcine für Windows fragt höchstens einmal am Tag bei
// GitHub, ob es eine neuere Fassung gibt, und bietet sie dezent an. Lädt
// jemand sie, prüft die App sie wie ein Bobcine-Server sein eigenes Update
// (server/internal/update):
//
//  1. Die Unterschrift unter pruefsummen.txt muss vom Schlüssel der
//     Veröffentlichungen stammen (der öffentliche Teil steht unten).
//  2. pruefsummen.txt muss die Fassung nennen, unter der sie liegt — eine
//     alte, echt unterschriebene Veröffentlichung unter neuem Tag zählt
//     nicht.
//  3. Die Prüfsumme des Installers muss zu der in pruefsummen.txt passen.
//
// Erst dann liegt der Installer bereit, und gestartet wird er nur auf
// Knopfdruck — er zeigt dann seine eigenen Seiten.
//
// Ausser, jemand schaltet auf der Seite der App „Updates automatisch
// installieren" ein (Standard: aus). Dann lädt die App eine neue Fassung
// von selbst, prüft sie genauso, und installiert sie still (/S), wenn man
// Bobcine das nächste Mal beendet — nie mitten in einem Film.

import (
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
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// signierSchluessel: derselbe wie in server/internal/update. Eine
// Variable nur, damit Tests einen eigenen einsetzen können.
var signierSchluessel = "YqAofSZ1cBwbDGujXUZ4I7ufwml5UKphGbgawreXiHM="

// Die Fassungszeile in pruefsummen.txt — unter dem heutigen Namen und unter
// denen von früher (Bobcine hiess Bobine, davor Lumen). Gelesen werden alle;
// nennen sie verschiedene Fassungen, wird nichts angeboten.
const fassungsPraefix = "# bobcine-version:"

var altFassungsPraefixe = []string{"# bobine-version:", "# lumen-version:"}

// Installer, die grösser sind, sind keine.
const maxInstaller = 200 << 20

// InstallerName ist der Name, unter dem release.yml den Installer
// anhängt: Bobcine-Setup-0.4.0-windows-x64.exe.
func InstallerName(v string) string {
	return "Bobcine-Setup-" + strings.TrimPrefix(v, "v") + "-windows-x64.exe"
}

// AltInstallerNamen: so hiess der Installer, als Bobcine noch Bobine (davor
// Lumen) hiess. Die Veröffentlichungen hängen ihn eine Weile zusätzlich an
// (für die Windows-App einer Bobine- oder Lumen-Fassung); genommen wird er
// nur, wenn der neue fehlt.
func AltInstallerNamen(v string) []string {
	namen := make([]string, 0, len(altNamen))
	for _, n := range altNamen {
		namen = append(namen, n+"-Setup-"+strings.TrimPrefix(v, "v")+"-windows-x64.exe")
	}
	return namen
}

// installerName: der Installer, den diese Veröffentlichung hat — leer, wenn
// keiner.
func (v *Veroeffentlichung) installerName() string {
	for _, n := range append([]string{InstallerName(v.Version)}, AltInstallerNamen(v.Version)...) {
		if _, ok := v.dateien[n]; ok {
			return n
		}
	}
	return ""
}

type Aktualisierer struct {
	Repo string
	// Ersatz: weitere Repositories, falls es unter Repo (noch) keine
	// Veröffentlichung gibt (404).
	Ersatz  []string
	Version string // die laufende, ohne „v"
	API     string // zum Testen; sonst https://api.github.com
	HTTP    *http.Client
}

// Veroeffentlichung ist die neueste Fassung auf GitHub.
type Veroeffentlichung struct {
	Version string            `json:"version"`
	Tag     string            `json:"tag"`
	Seite   string            `json:"seite"`
	dateien map[string]string // Name → Adresse zum Laden
}

func neuerAktualisierer() *Aktualisierer {
	repo, ersatz := updateRepository()
	return &Aktualisierer{Repo: repo, Ersatz: ersatz, Version: version}
}

// errFehlt: GitHub kennt unter diesem Repository nichts (404).
var errFehlt = errors.New("GitHub antwortet mit 404")

func (u *Aktualisierer) client() *http.Client {
	if u.HTTP != nil {
		return u.HTTP
	}
	return &http.Client{Timeout: 60 * time.Second, CheckRedirect: nurVerschluesseltWeiter}
}

// ladeClient holt den Installer. Ohne eigene Gesamtzeit: Timeout gilt bei
// net/http auch für den Inhalt, und 118 MB in sechzig Sekunden schafft nur
// ein Anschluss ab 16 Mbit/s — darunter scheiterte jedes Update. Wie lange
// es dauern darf, bestimmt der Aufrufer über den Kontext (15 Minuten).
func (u *Aktualisierer) ladeClient() *http.Client {
	if u.HTTP != nil {
		return u.HTTP
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 60 * time.Second
	return &http.Client{Transport: t, CheckRedirect: nurVerschluesseltWeiter}
}

// errUnverschluesselt: Eine Adresse für das Update war nicht https.
var errUnverschluesselt = errors.New("das Update kommt nicht über https")

// nurVerschluesselt: Bei GitHub ist alles https — Prüfsummen, Unterschrift
// und Installer kommen nie über eine unverschlüsselte Verbindung, auch
// nicht über eine Weiterleitung dorthin. (Die Unterschrift schützt den
// Installer ohnehin; so verrät auch niemand im Netz, was geladen wird.)
// Nur in Tests (eigene API) gilt auch http.
func (u *Aktualisierer) nurVerschluesselt(adresse string) error {
	if u.API != "" {
		return nil
	}
	if !strings.HasPrefix(strings.ToLower(adresse), "https://") {
		return errUnverschluesselt
	}
	return nil
}

func nurVerschluesseltWeiter(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("zu viele Weiterleitungen")
	}
	if req.URL.Scheme != "https" {
		return errUnverschluesselt
	}
	return nil
}

func (u *Aktualisierer) holen(ctx context.Context, adresse, accept string) (*http.Response, error) {
	return u.holenMit(ctx, u.client(), adresse, accept)
}

func (u *Aktualisierer) holenMit(ctx context.Context, c *http.Client, adresse, accept string) (*http.Response, error) {
	if err := u.nurVerschluesselt(adresse); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", adresse, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "BobcineDesktop/"+u.Version)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		resp.Body.Close()
		return nil, errFehlt
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub antwortet mit %d", resp.StatusCode)
	}
	return resp, nil
}

// Neueste fragt GitHub nach der neuesten Veröffentlichung — erst unter
// Repo, dann, falls es dort keine gibt, unter den Ersatz-Repositories.
func (u *Aktualisierer) Neueste(ctx context.Context) (*Veroeffentlichung, error) {
	var erster error
	for _, repo := range append([]string{u.Repo}, u.Ersatz...) {
		v, err := u.neuesteVon(ctx, repo)
		if err == nil {
			return v, nil
		}
		if erster == nil {
			erster = fmt.Errorf("%s: %w", repo, err)
		}
		if !errors.Is(err, errFehlt) {
			break
		}
	}
	return nil, erster
}

func (u *Aktualisierer) neuesteVon(ctx context.Context, repo string) (*Veroeffentlichung, error) {
	api := u.API
	if api == "" {
		api = "https://api.github.com"
	}
	resp, err := u.holen(ctx, api+"/repos/"+repo+"/releases/latest", "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var d struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
			DL   string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&d); err != nil {
		return nil, err
	}
	v := &Veroeffentlichung{Version: strings.TrimPrefix(d.TagName, "v"), Tag: d.TagName,
		Seite: d.HTMLURL, dateien: map[string]string{}}
	for _, a := range d.Assets {
		v.dateien[a.Name] = a.DL
	}
	return v, nil
}

// HatInstaller sagt, ob die Veröffentlichung einen Windows-Installer hat.
// Ältere haben keinen; dann gibt es auch nichts anzubieten.
func (v *Veroeffentlichung) HatInstaller() bool {
	return v.installerName() != ""
}

// InstallerLaden holt den Installer in den Ordner und prüft ihn. Zurück
// kommt der Pfad der geprüften Datei.
func (u *Aktualisierer) InstallerLaden(ctx context.Context, v *Veroeffentlichung, ordner string) (string, error) {
	name := v.installerName()
	adresse, ok := v.dateien[name]
	if name == "" || !ok {
		return "", fmt.Errorf("%s hat keinen Windows-Installer", v.Tag)
	}
	summenAdr, ok1 := v.dateien["pruefsummen.txt"]
	sigAdr, ok2 := v.dateien["pruefsummen.txt.sig"]
	if !ok1 || !ok2 {
		return "", errors.New("der Veröffentlichung fehlen Prüfsummen oder Unterschrift")
	}
	summen, err := u.klein(ctx, summenAdr)
	if err != nil {
		return "", err
	}
	sig, err := u.klein(ctx, sigAdr)
	if err != nil {
		return "", err
	}
	if err := pruefeSummen(summen, sig, v.Tag); err != nil {
		return "", err
	}
	erwartet, ok := summeFuer(summen, name)
	if !ok {
		return "", fmt.Errorf("in pruefsummen.txt steht nichts zu %s", name)
	}

	if err := os.MkdirAll(ordner, 0o700); err != nil {
		return "", err
	}
	ziel := filepath.Join(ordner, name)
	resp, err := u.holenMit(ctx, u.ladeClient(), adresse, "application/octet-stream")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	// Eine eigene, frische Teildatei je Laden: Laufen zwei Ladevorgänge
	// zugleich (zweites Fenster, Einschalten während einer Prüfung), stören
	// sie sich nicht — unter Windows liesse sich eine offene Datei weder
	// löschen noch neu anlegen.
	f, err := os.CreateTemp(ordner, name+".*.teil")
	if err != nil {
		return "", err
	}
	teil := f.Name()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxInstaller+1))
	if err == nil && n > maxInstaller {
		err = errors.New("der Installer ist unerwartet gross")
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && hex.EncodeToString(h.Sum(nil)) != erwartet {
		err = errors.New("die Prüfsumme des Installers stimmt nicht")
	}
	if err != nil {
		_ = os.Remove(teil)
		return "", err
	}
	_ = os.Remove(ziel)
	if err := os.Rename(teil, ziel); err != nil {
		// Ein zweiter Ladevorgang (anderes Fenster, Einschalten während
		// einer Prüfung) war schneller und hält die Datei gerade offen —
		// unter Windows schlägt das Umbenennen dann fehl. Liegt dort schon
		// genau der geprüfte Installer, gilt der.
		_ = os.Remove(teil)
		if dateiSumme(ziel) == erwartet {
			altesAufraeumen(ordner, name)
			return ziel, nil
		}
		return "", err
	}
	altesAufraeumen(ordner, name)
	return ziel, nil
}

// altesAufraeumen löscht Installer früherer Updates (je bis 200 MB) und
// liegengebliebene Teildateien, die älter als ein Tag sind — eine frische
// gehört womöglich einem Ladevorgang, der gerade läuft. Was sich nicht
// löschen lässt (etwa weil der Installer noch läuft), bleibt bis zum
// nächsten Mal.
func altesAufraeumen(ordner, behalten string) {
	eintraege, err := os.ReadDir(ordner)
	if err != nil {
		return
	}
	for _, e := range eintraege {
		n := e.Name()
		if e.IsDir() || n == behalten {
			continue
		}
		installer := strings.HasSuffix(n, "-windows-x64.exe") && strings.Contains(n, "-Setup-")
		teil := strings.HasSuffix(n, ".teil")
		if !installer && !teil {
			continue
		}
		if teil {
			if info, err := e.Info(); err != nil || time.Since(info.ModTime()) < 24*time.Hour {
				continue
			}
		}
		_ = os.Remove(filepath.Join(ordner, n))
	}
}

func (u *Aktualisierer) klein(ctx context.Context, adresse string) ([]byte, error) {
	resp, err := u.holen(ctx, adresse, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// pruefeSummen: Unterschrift gültig und für genau diese Fassung.
func pruefeSummen(summen, sigB64 []byte, tag string) error {
	if !unterschrieben(summen, sigB64) {
		return errors.New("die Unterschrift der Veröffentlichung stimmt nicht")
	}
	v, widerspruch := "", false
	for _, z := range strings.Split(string(summen), "\n") {
		for _, p := range append([]string{fassungsPraefix}, altFassungsPraefixe...) {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(z), p); ok {
				rest = strings.TrimSpace(rest)
				if v != "" && rest != v {
					widerspruch = true
				}
				v = rest
			}
		}
	}
	if widerspruch {
		v = ""
	}
	ohneV := func(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "v") }
	if v == "" || ohneV(tag) == "" || ohneV(v) != ohneV(tag) {
		return fmt.Errorf("die Unterschrift gilt für Fassung %q, die Veröffentlichung heisst %q", v, tag)
	}
	return nil
}

func unterschrieben(inhalt, sigB64 []byte) bool {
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

// summeFuer sucht in pruefsummen.txt (Format von sha256sum) die Zeile
// zu name.
func summeFuer(summen []byte, name string) (string, bool) {
	for _, z := range strings.Split(string(summen), "\n") {
		f := strings.Fields(z)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), true
		}
	}
	return "", false
}

// Neuer sagt, ob a neuer ist als b — nach Zahlen: 0.1.10 > 0.1.9. „dev"
// oder Leeres ist nie neuer und nie älter.
func Neuer(a, b string) bool {
	if a == "" || b == "" || a == "dev" || b == "dev" {
		return false
	}
	pa, pb := fassungsTeile(a), fassungsTeile(b)
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func fassungsTeile(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	for i, t := range strings.SplitN(v, ".", 3) {
		n, _ := strconv.Atoi(strings.TrimFunc(t, func(r rune) bool { return r < '0' || r > '9' }))
		out[i] = n
	}
	return out
}

// ---------------------------------------------------------------- Stand

// updateDatei merkt sich, wann zuletzt gefragt wurde und was es gab —
// so fragt Bobcine höchstens einmal am Tag.
type updateDatei struct {
	Geprueft        time.Time `json:"geprueft"`
	Neueste         string    `json:"neueste,omitempty"`
	Seite           string    `json:"seite,omitempty"`
	AusgeblendetBis time.Time `json:"ausgeblendetBis,omitempty"`
	// Automatisch: Updates selbst laden und beim Beenden still
	// installieren. Nur die eingebaute Seite kann das umschalten.
	Automatisch bool `json:"automatisch,omitempty"`
}

// UpdateStand ist, was die Seite über ein Update weiss.
type UpdateStand struct {
	Verfuegbar bool   `json:"verfuegbar"`
	Version    string `json:"version,omitempty"`
	Seite      string `json:"seite,omitempty"`
	// Phase: angeboten, laedt, bereit, fehler.
	Phase  string `json:"phase,omitempty"`
	Fehler string `json:"fehler,omitempty"`
	// Automatisch: wird beim Beenden still installiert (updateDatei).
	Automatisch bool `json:"automatisch,omitempty"`
	pfad        string
}

// faellig sagt, ob wieder bei GitHub gefragt werden darf.
func (d updateDatei) faellig(jetzt time.Time) bool {
	return d.Geprueft.IsZero() || jetzt.Sub(d.Geprueft) >= 24*time.Hour || jetzt.Before(d.Geprueft)
}

// dateiSumme: SHA-256 einer Datei als Hex, leer, wenn sie sich nicht lesen lässt.
func dateiSumme(pfad string) string {
	f, err := os.Open(pfad)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
