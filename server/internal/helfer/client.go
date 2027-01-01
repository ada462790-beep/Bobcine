// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bobcine/internal/helferapi"
)

// Client spricht mit dem Bobcine-Server (helferapi).
type Client struct {
	Server     string // „http://192.168.1.10:8097", ohne Schrägstrich am Ende
	HelferID   string
	Schluessel string
	HTTP       *http.Client
}

// jsonZeit: so lange darf eine kleine Anfrage (Hallo, Puls, Fertig …)
// höchstens dauern. Fertig wartet, bis der Server geprüft hat — ffprobe
// über eine grosse Datei auf einem NAS braucht eine Weile.
const (
	jsonZeit   = 30 * time.Second
	fertigZeit = 10 * time.Minute
)

// NeuerClient legt einen Client an. Die Server-Adresse darf ohne
// „http://" kommen.
func NeuerClient(server, helferID, schluessel string) *Client {
	s, err := ServerAdresse(server)
	if err != nil {
		s = server
	}
	return &Client{Server: s, HelferID: helferID, Schluessel: schluessel,
		HTTP: &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: fertigZeit,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConnsPerHost:   2,
		}}}
}

// ServerAdresse macht aus der Eingabe eine Basisadresse: „nas:8097" →
// „http://nas:8097".
func ServerAdresse(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("keine server-adresse")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("server-adresse %q ist ungültig", s)
	}
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/"), nil
}

// StatusFehler: der Server hat mit einem Fehlerstatus geantwortet.
type StatusFehler struct {
	Code int
	Text string // {"error": "…"} des Servers
}

func (e *StatusFehler) Error() string {
	if e.Text != "" {
		return fmt.Sprintf("server: %d %s", e.Code, e.Text)
	}
	return fmt.Sprintf("server: %d %s", e.Code, http.StatusText(e.Code))
}

// statusVon: der HTTP-Status hinter einem Fehler, 0 = kein StatusFehler
// (Netz, Zeitüberschreitung …).
func statusVon(err error) int {
	var s *StatusFehler
	if errors.As(err, &s) {
		return s.Code
	}
	return 0
}

// voruebergehend: lohnt es sich, es gleich noch einmal zu versuchen?
// Netzfehler und Fehler des Servers (5xx, etwa beim Neustart) ja.
func voruebergehend(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	c := statusVon(err)
	return c == 0 || c >= 500 || c == http.StatusTooManyRequests
}

// Wie lange beim Übertragen nichts ankommen oder abgehen darf. Eine
// Verbindung, die noch steht, aber nichts mehr liefert (NAS hängt, Router
// hat sie vergessen), hielt sonst den ganzen Helfer fest: Der Puls lief
// weiter und verlängerte die Lease, also bekam den Auftrag auch niemand
// anderes. Beim Hochladen länger — nach dem letzten Byte schreibt der
// Server das Stück noch auf die Platte.
var (
	stilleLaden     = 2 * time.Minute
	stilleHochladen = 5 * time.Minute
)

var errStille = errors.New("die Verbindung liefert nichts mehr")

// beiStille gibt einen Kontext, der endet, wenn weiter frist lang nicht
// gerufen wurde. ende räumt auf und macht aus dem Abbruch errStille.
func beiStille(ctx context.Context, frist time.Duration) (c context.Context, weiter func(), ende func(error) error) {
	c, ab := context.WithCancelCause(ctx)
	uhr := time.AfterFunc(frist, func() { ab(errStille) })
	return c, func() { uhr.Reset(frist) }, func(err error) error {
		uhr.Stop()
		if err != nil && ctx.Err() == nil && errors.Is(context.Cause(c), errStille) {
			err = errStille
		}
		ab(nil)
		return err
	}
}

// leserMitRuf ruft bei jedem gelesenen Stück weiter.
type leserMitRuf struct {
	io.Reader
	weiter func()
}

func (l leserMitRuf) Read(p []byte) (int, error) {
	n, err := l.Reader.Read(p)
	if n > 0 {
		l.weiter()
	}
	return n, err
}

func (c *Client) pfad(muster, id string) string {
	return fmt.Sprintf(muster, url.PathEscape(id))
}

// anfrage schickt eine Anfrage mit Anmeldung. Ein Status ausserhalb 2xx
// kommt als *StatusFehler zurück (Antwort schon geschlossen).
// laenge >= 0 setzt die Länge des Bodys ausdrücklich (beim Hochladen).
func (c *Client) anfrage(ctx context.Context, methode, pfad string, body io.Reader, laenge int64, kopf http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, methode, c.Server+pfad, body)
	if err != nil {
		return nil, err
	}
	if laenge >= 0 {
		req.ContentLength = laenge
		if laenge == 0 {
			req.Body = http.NoBody
		}
	}
	for k, v := range kopf {
		req.Header[k] = v
	}
	if c.HelferID != "" {
		req.Header.Set(helferapi.KopfAnmeldung, helferapi.AnmeldeArt+" "+c.HelferID+"."+c.Schluessel)
	}
	req.Header.Set("User-Agent", "bobcine-helfer")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var j struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &j)
		return nil, &StatusFehler{Code: resp.StatusCode, Text: j.Error}
	}
	return resp, nil
}

// json schickt ein (oder nil) als JSON und liest die Antwort nach aus
// (nil = nicht lesen). Gibt den Status zurück (204 = keine Antwort).
func (c *Client) json(ctx context.Context, methode, pfad string, ein, aus any, zeit time.Duration) (int, error) {
	ctx, ab := context.WithTimeout(ctx, zeit)
	defer ab()
	var body io.Reader
	kopf := http.Header{}
	if ein != nil {
		b, err := json.Marshal(ein)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
		kopf.Set("Content-Type", "application/json")
	}
	resp, err := c.anfrage(ctx, methode, pfad, body, -1, kopf)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || aus == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode, nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(aus); err != nil {
		return resp.StatusCode, fmt.Errorf("antwort des servers unlesbar: %w", err)
	}
	return resp.StatusCode, nil
}

// Koppeln: mit dem Code aus der Verwaltung, ohne Anmeldung.
func (c *Client) Koppeln(ctx context.Context, a helferapi.KoppelnAnfrage) (helferapi.KoppelnAntwort, error) {
	var ant helferapi.KoppelnAntwort
	ohne := *c
	ohne.HelferID, ohne.Schluessel = "", ""
	_, err := ohne.json(ctx, http.MethodPost, helferapi.PfadKoppeln, a, &ant, jsonZeit)
	if err == nil && (ant.HelferID == "" || ant.Schluessel == "") {
		err = errors.New("der server hat keinen schlüssel geschickt")
	}
	return ant, err
}

// Hallo meldet den Helfer und seine Fähigkeiten.
func (c *Client) Hallo(ctx context.Context, a helferapi.HalloAnfrage) (helferapi.HalloAntwort, error) {
	var ant helferapi.HalloAntwort
	_, err := c.json(ctx, http.MethodPost, helferapi.PfadHallo, a, &ant, jsonZeit)
	return ant, err
}

// Holen fragt nach Arbeit; nil ohne Fehler heisst: nichts zu tun (204).
func (c *Client) Holen(ctx context.Context, freiBytes int64) (*helferapi.Auftrag, error) {
	var a helferapi.Auftrag
	code, err := c.json(ctx, http.MethodPost, helferapi.PfadHolen, helferapi.HolenAnfrage{FreiBytes: freiBytes}, &a, jsonZeit)
	if err != nil || code == http.StatusNoContent || a.ID == "" {
		return nil, err
	}
	return &a, nil
}

// Puls meldet den Fortschritt und verlängert die Lease.
func (c *Client) Puls(ctx context.Context, id string, p helferapi.PulsAnfrage) (helferapi.PulsAntwort, error) {
	var ant helferapi.PulsAntwort
	_, err := c.json(ctx, http.MethodPost, c.pfad(helferapi.PfadPuls, id), p, &ant, jsonZeit)
	return ant, err
}

// Quelle öffnet die Quelle ab Byte ab (Range). Der Aufrufer liest und
// schliesst den Body.
func (c *Client) Quelle(ctx context.Context, id string, ab int64) (*http.Response, error) {
	kopf := http.Header{}
	if ab > 0 {
		kopf.Set("Range", "bytes="+strconv.FormatInt(ab, 10)+"-")
	}
	return c.anfrage(ctx, http.MethodGet, c.pfad(helferapi.PfadQuelle, id), nil, -1, kopf)
}

// ErgebnisSenden lädt n Bytes ab Versatz ab hoch.
func (c *Client) ErgebnisSenden(ctx context.Context, id string, r io.Reader, ab, n, gesamt int64) (st helferapi.ErgebnisStand, err error) {
	ctx, weiter, ende := beiStille(ctx, stilleHochladen)
	defer func() { err = ende(err) }()
	kopf := http.Header{}
	kopf.Set("Content-Type", "application/octet-stream")
	kopf.Set(helferapi.KopfGesamt, strconv.FormatInt(gesamt, 10))
	pfad := c.pfad(helferapi.PfadErgebnis, id) + "?ab=" + strconv.FormatInt(ab, 10)
	resp, err := c.anfrage(ctx, http.MethodPut, pfad, io.LimitReader(leserMitRuf{r, weiter}, n), n, kopf)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&st); err != nil {
		return st, fmt.Errorf("antwort des servers unlesbar: %w", err)
	}
	return st, nil
}

// ErgebnisStand fragt, wie viel der Server schon hat.
func (c *Client) ErgebnisStand(ctx context.Context, id string) (helferapi.ErgebnisStand, error) {
	var st helferapi.ErgebnisStand
	_, err := c.json(ctx, http.MethodGet, c.pfad(helferapi.PfadErgebnis, id), nil, &st, jsonZeit)
	return st, err
}

// Fertig meldet das vollständige Ergebnis; der Server prüft gleich.
func (c *Client) Fertig(ctx context.Context, id string, f helferapi.FertigAnfrage) (helferapi.FertigAntwort, error) {
	var ant helferapi.FertigAntwort
	_, err := c.json(ctx, http.MethodPost, c.pfad(helferapi.PfadFertig, id), f, &ant, fertigZeit)
	return ant, err
}

// Fehler gibt einen Auftrag mit Begründung zurück.
func (c *Client) Fehler(ctx context.Context, id string, f helferapi.FehlerAnfrage) error {
	_, err := c.json(ctx, http.MethodPost, c.pfad(helferapi.PfadFehler, id), f, nil, jsonZeit)
	return err
}

// Abmelden: der Server vergisst den Schlüssel.
func (c *Client) Abmelden(ctx context.Context) error {
	_, err := c.json(ctx, http.MethodPost, helferapi.PfadAbmelden, struct{}{}, nil, jsonZeit)
	return err
}
