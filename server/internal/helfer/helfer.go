// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
)

// ErrEntkoppelt: der Server kennt den Schlüssel nicht mehr (401) — der
// Helfer wurde in der Verwaltung entfernt. Er hört auf.
var ErrEntkoppelt = errors.New("der Server kennt diesen Helfer nicht mehr (in der Verwaltung entfernt?) — neu koppeln")

// Platz: unter minFrei pausiert der Helfer (Grund „platz"); reserve
// bleibt beim Holen immer frei.
const (
	minFrei = 2 << 30
	reserve = 1 << 30
)

// Optionen für Neu.
type Optionen struct {
	KonfigPfad string
	Version    string
	// Arbeitsordner: hat Vorrang vor der Konfiguration (Docker:
	// /data/helfer-arbeit).
	Arbeitsordner string
	Docker        bool
	Log           *log.Logger // nil = Standardfehler
}

// takt: alle Abstände an einem Ort, damit die Tests sie kürzen können.
type takt struct {
	konfig  time.Duration // Konfig auf Änderungen ansehen
	pause   time.Duration // Pausen-Gründe während eines Auftrags prüfen
	puls    time.Duration
	hallo   time.Duration
	holen   time.Duration // ohne Arbeit so oft nachfragen
	netzMin time.Duration // erster Abstand nach einem Netzfehler
	netzMax time.Duration
	// erkennen: so oft die Kodierer neu probieren (neue Grafikkarte,
	// neuer Treiber), nur ohne Auftrag.
	erkennen time.Duration
	stueck   int64 // Grösse eines Stücks beim Hochladen
	// groesse: so oft beim Kodieren Ergebnisgrösse und Platz ansehen.
	groesse time.Duration
	// ergebnisMax: Obergrenze fürs Ergebnis, 0 = ergebnisFaktor × Quelle
	// (nur Tests setzen sie).
	ergebnisMax int64
}

func vorgabeTakt() takt {
	return takt{
		konfig:   2 * time.Second,
		pause:    2 * time.Second,
		puls:     helferapi.PulsSek * time.Second,
		hallo:    helferapi.HalloSek * time.Second,
		holen:    15 * time.Second,
		netzMin:  time.Second,
		netzMax:  60 * time.Second,
		erkennen: 6 * time.Hour,
		stueck:   helferapi.StueckBytes,
		groesse:  time.Second,
	}
}

// Helfer: ein laufender Umwandlungs-Helfer.
type Helfer struct {
	opt  Optionen
	log  *log.Logger
	takt takt

	mu            sync.Mutex
	konfig        Konfig
	konfigZeit    time.Time
	konfigGroesse int64
	client        *Client
	kodierer      []helferapi.Kodierer
	fehlversuche  []helferapi.Fehlversuch // Karten, die nicht kodieren konnten
	erkennenNeu   bool                    // Werkzeuge haben sich geändert

	stand     *standSchreiber
	arbeit    string        // <Arbeitsordner>/bobcine-helfer-arbeit (arbeitsordner.go)
	geaendert chan struct{} // Konfig neu gelesen

	// System — in Tests ersetzt.
	jetzt    func() time.Time
	benutzt  func() bool
	vollbild func() bool
	platz    func(string) int64
	erkennen func(context.Context, kodieren.Werkzeuge) (kodieren.Ergebnis, error)
}

// Neu legt einen Helfer an; Laufen startet ihn.
func Neu(opt Optionen) *Helfer {
	l := opt.Log
	if l == nil {
		l = log.New(os.Stderr, "", log.LstdFlags)
	}
	return &Helfer{opt: opt, log: l, takt: vorgabeTakt(), geaendert: make(chan struct{}, 1),
		stand: neuerStandSchreiber(StandPfad(opt.KonfigPfad)), jetzt: time.Now, benutzt: benutzt, vollbild: vollbild, platz: freierPlatz, erkennen: kodieren.ErkennenGenau}
}

// Werkzeuge: ffmpeg und ffprobe aus der Konfiguration, sonst neben dem
// Programm (die Windows-App liefert sie dort mit), sonst aus dem PATH.
// Den Render-Knoten für VAAPI nennt BOBCINE_VAAPI_GERAET wie beim Server
// (Docker mit mehreren Grafikeinheiten).
func Werkzeuge(k Konfig) kodieren.Werkzeuge {
	return kodieren.Werkzeuge{FFmpeg: werkzeugSuchen(k.FFmpeg, "ffmpeg"), FFprobe: werkzeugSuchen(k.FFprobe, "ffprobe"),
		VAAPIGeraet: os.Getenv("BOBCINE_VAAPI_GERAET")}
}

func werkzeugSuchen(wert, name string) string {
	if wert != "" {
		return wert
	}
	endung := ""
	if runtime.GOOS == "windows" {
		endung = ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name+endung)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

// Rechnername: Vorschlag für den Namen in der Verwaltung.
func Rechnername() string {
	if n, err := os.Hostname(); err == nil && n != "" {
		return n
	}
	return "Helfer"
}

func (h *Helfer) konfigJetzt() Konfig {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.konfig
}

func (h *Helfer) clientJetzt() *Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.client
}

func (h *Helfer) kodiererJetzt() []helferapi.Kodierer {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]helferapi.Kodierer(nil), h.kodierer...)
}

func (h *Helfer) fehlversucheJetzt() []helferapi.Fehlversuch {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]helferapi.Fehlversuch(nil), h.fehlversuche...)
}

// konfigSetzen übernimmt eine (neu gelesene) Konfiguration.
func (h *Helfer) konfigSetzen(k Konfig) {
	h.mu.Lock()
	alt := h.konfig
	h.konfig = k
	if h.client == nil || alt.Server != k.Server || alt.HelferID != k.HelferID || alt.Schluessel != k.Schluessel {
		c := NeuerClient(k.Server, k.HelferID, k.Schluessel)
		if h.client != nil {
			c.HTTP = h.client.HTTP
		}
		h.client = c
	}
	if alt.FFmpeg != k.FFmpeg || alt.FFprobe != k.FFprobe {
		h.erkennenNeu = true
	}
	h.mu.Unlock()
	if h.stand != nil {
		h.stand.aendern(func(s *Stand) {
			s.Server = k.Server
			if s.Name == "" {
				s.Name = k.Name
			}
		})
	}
}

// konfigBeobachten liest die Konfiguration neu, sobald sie sich ändert
// (Grösse oder Änderungszeit), und weckt die Hauptschleife.
func (h *Helfer) konfigBeobachten(ctx context.Context) {
	t := time.NewTicker(h.takt.konfig)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		info, err := os.Stat(h.opt.KonfigPfad)
		if err != nil {
			continue
		}
		h.mu.Lock()
		gleich := info.ModTime().Equal(h.konfigZeit) && info.Size() == h.konfigGroesse
		h.mu.Unlock()
		if gleich {
			continue
		}
		k, err := LadeKonfig(h.opt.KonfigPfad)
		if err != nil {
			continue // halb geschrieben? Beim nächsten Mal.
		}
		h.mu.Lock()
		h.konfigZeit, h.konfigGroesse = info.ModTime(), info.Size()
		h.mu.Unlock()
		h.konfigSetzen(k)
		select {
		case h.geaendert <- struct{}{}:
		default:
		}
	}
}

// warten schläft d lang, kürzer bei einer Änderung der Konfiguration
// oder beim Beenden.
func (h *Helfer) warten(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	case <-h.geaendert:
	}
}

// schlafen: wie warten, aber ohne Wecken durch die Konfiguration.
func schlafen(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// abstand: wachsender Abstand nach dem n-ten Fehlschlag (1, 2, 4 … bis
// netzMax).
func (h *Helfer) abstand(n int) time.Duration {
	d := h.takt.netzMin
	for i := 1; i < n && d < h.takt.netzMax; i++ {
		d *= 2
	}
	return min(d, h.takt.netzMax)
}

// arbeitsordner: der gewählte Ordner — der Helfer arbeitet darin nur in
// seinem eigenen Unterordner (arbeitsordner.go). Der aus den Optionen,
// sonst aus der Konfiguration, sonst
// der Zwischenspeicher des Benutzers (Windows: %LOCALAPPDATA%\Bobcine\
// Helfer), sonst neben der Konfiguration.
func (h *Helfer) arbeitsordner(k Konfig) string {
	if h.opt.Arbeitsordner != "" {
		return h.opt.Arbeitsordner
	}
	if k.Arbeitsordner != "" {
		return k.Arbeitsordner
	}
	if d, err := os.UserCacheDir(); err == nil {
		p := filepath.Join(d, "Bobcine", "Helfer")
		if os.MkdirAll(p, 0o700) == nil {
			return p
		}
	}
	return filepath.Join(filepath.Dir(h.opt.KonfigPfad), "helfer-arbeit")
}

// freiBytes im Arbeitsordner, -1 = unbekannt.
func (h *Helfer) freiBytes() int64 {
	return h.platz(h.arbeit)
}

// gewaehlt: das Verfahren, das der Helfer für HEVC (sonst H.264) nimmt.
func gewaehltAus(kodierer []helferapi.Kodierer, wunsch string) string {
	for _, w := range []string{wunsch, "auto"} {
		for _, c := range []string{helferapi.CodecHEVC, helferapi.CodecH264} {
			if k, ok := kodieren.Waehlen(kodierer, w, c); ok {
				return k.Verfahren
			}
		}
	}
	return ""
}

func (h *Helfer) faehigkeiten() helferapi.Faehigkeiten {
	k := h.konfigJetzt()
	kod := h.kodiererJetzt()
	if kod == nil {
		kod = []helferapi.Kodierer{}
	}
	name := k.Name
	if name == "" {
		name = Rechnername()
	}
	return helferapi.Faehigkeiten{Name: name, System: runtime.GOOS + "/" + runtime.GOARCH,
		Version: h.opt.Version, Vertrag: helferapi.Version, Kodierer: kod,
		Gewaehlt: gewaehltAus(kod, k.Verfahren), Fehlversuche: h.fehlversucheJetzt(), Docker: h.opt.Docker}
}

// kodiererErkennen probiert die Kodierer (neu) aus. true = anders als
// vorher.
func (h *Helfer) kodiererErkennen(ctx context.Context) bool {
	k := h.konfigJetzt()
	erg, err := h.erkennen(ctx, Werkzeuge(k))
	kod := erg.Kodierer
	if err != nil && ctx.Err() == nil {
		h.log.Printf("Kodierer erkennen: %v", err)
	}
	for _, f := range erg.Fehlversuche {
		h.log.Printf("Grafikkarte %s (%s) kodiert nicht: %s %s", f.Geraet, f.Verfahren, f.Grund, f.Text)
	}
	h.mu.Lock()
	alt, _ := json.Marshal([]any{h.kodierer, h.fehlversuche})
	neu, _ := json.Marshal([]any{kod, erg.Fehlversuche})
	h.kodierer = kod
	h.fehlversuche = erg.Fehlversuche
	h.erkennenNeu = false
	h.mu.Unlock()
	h.stand.aendern(func(s *Stand) {
		s.Kodierer = kod
		if s.Kodierer == nil {
			s.Kodierer = []helferapi.Kodierer{}
		}
		s.Fehlversuche = erg.Fehlversuche
		s.Gewaehlt = gewaehltAus(kod, k.Verfahren)
		if err != nil {
			s.Fehler = "FFmpeg: " + err.Error()
		}
	})
	return string(alt) != string(neu)
}

// Laufen arbeitet, bis ctx endet (nil) oder der Helfer entkoppelt wurde
// (ErrEntkoppelt). Ein laufender Auftrag wird beim Beenden sauber
// zurückgegeben.
func (h *Helfer) Laufen(ctx context.Context) error {
	k, err := LadeKonfig(h.opt.KonfigPfad)
	if err != nil {
		return err
	}
	if !k.Gekoppelt() {
		return ErrNichtGekoppelt
	}
	if info, err := os.Stat(h.opt.KonfigPfad); err == nil {
		h.konfigZeit, h.konfigGroesse = info.ModTime(), info.Size()
	}
	h.konfigSetzen(k)
	if err := h.arbeitVorbereiten(k); err != nil {
		return err
	}
	h.stand.aendern(func(s *Stand) { s.Name = k.Name; s.Server = k.Server })

	hctx, ab := context.WithCancel(ctx)
	defer ab()
	var wg sync.WaitGroup
	wg.Go(func() { h.stand.laufen(hctx) })
	wg.Go(func() { h.konfigBeobachten(hctx) })

	h.kodiererErkennen(ctx)
	err = h.schleife(ctx)

	ab()
	wg.Wait()
	aufraeumen(h.arbeit, h.log.Printf)
	if errors.Is(err, ErrEntkoppelt) {
		h.stand.aendern(func(s *Stand) {
			s.Zustand, s.Grund, s.Auftrag, s.Verbunden = ZustandEntkoppelt, "", nil, true
			s.Fehler = ErrEntkoppelt.Error()
		})
	} else if s := h.stand.lesen(); s.Zustand == ZustandArbeitet {
		h.stand.aendern(func(s *Stand) { s.Zustand, s.Auftrag = ZustandBereit, nil })
	}
	_ = h.stand.schreiben()
	return err
}

func (h *Helfer) zustand(z, grund string) {
	h.stand.aendern(func(s *Stand) {
		s.Zustand, s.Grund = z, grund
		if z != ZustandArbeitet {
			s.Auftrag = nil
		}
		if z != ZustandGetrennt {
			s.Verbunden = true
		}
	})
}

func (h *Helfer) getrennt(err error) {
	h.stand.aendern(func(s *Stand) {
		s.Zustand, s.Grund, s.Verbunden, s.Auftrag = ZustandGetrennt, "", false, nil
		s.Fehler = kurz(err.Error())
	})
}

// schleife: Hallo, Holen, Arbeiten — bis ctx endet.
func (h *Helfer) schleife(ctx context.Context) error {
	var (
		letztesHallo    time.Time
		letztesErkennen = time.Now()
		gemeldet        string // Fähigkeiten beim letzten Hallo
		letzterGrund    = "-"
		angehalten      bool
		fehlschlaege    int
	)
	netzFehler := func(err error) {
		fehlschlaege++
		if fehlschlaege == 1 || fehlschlaege%10 == 0 {
			h.log.Printf("Server nicht erreichbar: %v", err)
		}
		h.getrennt(err)
		h.warten(ctx, h.abstand(fehlschlaege))
	}
	for ctx.Err() == nil {
		k := h.konfigJetzt()
		if !k.Gekoppelt() {
			return ErrEntkoppelt
		}
		h.mu.Lock()
		neuErkennen := h.erkennenNeu
		h.mu.Unlock()
		if neuErkennen || time.Since(letztesErkennen) >= h.takt.erkennen {
			h.kodiererErkennen(ctx)
			letztesErkennen = time.Now()
		}

		grund := h.pauseGrund(k)
		frei := h.freiBytes()
		if grund == "" && frei >= 0 && frei < minFrei {
			grund = GrundPlatz
		}
		f := h.faehigkeiten()
		h.stand.aendern(func(s *Stand) { s.Gewaehlt = f.Gewaehlt })
		fb, _ := json.Marshal(f)
		if string(fb) != gemeldet || grund != letzterGrund || time.Since(letztesHallo) >= h.takt.hallo {
			ant, err := h.clientJetzt().Hallo(ctx, helferapi.HalloAnfrage{Faehigkeiten: f, Pausiert: grund != "", Grund: grund})
			switch {
			case ctx.Err() != nil:
				return nil
			case statusVon(err) == http.StatusUnauthorized:
				return ErrEntkoppelt
			case statusVon(err) == http.StatusUpgradeRequired:
				h.log.Printf("Der Server verlangt eine neuere Fassung des Helfers: %v", err)
				h.getrennt(errors.New("der Server verlangt eine neuere Fassung des Helfers — bitte aktualisieren"))
				h.warten(ctx, h.takt.netzMax)
				continue
			case err != nil:
				netzFehler(err)
				continue
			}
			if fehlschlaege > 0 {
				h.log.Printf("Server wieder erreichbar")
			}
			fehlschlaege = 0
			letztesHallo, gemeldet, letzterGrund, angehalten = time.Now(), string(fb), grund, ant.Angehalten
			h.stand.aendern(func(s *Stand) {
				s.Verbunden, s.Fehler = true, ""
				if ant.Name != "" {
					s.Name = ant.Name
				}
			})
		}
		if grund == "" && angehalten {
			grund = GrundVerwaltung
		}
		if grund != "" {
			h.zustand(ZustandPausiert, grund)
			h.warten(ctx, h.takt.pause)
			continue
		}

		anbieten := int64(1 << 50) // Platz unbekannt: der Server entscheidet
		if frei >= 0 {
			anbieten = max(frei-reserve, 0)
		}
		a, err := h.clientJetzt().Holen(ctx, anbieten)
		switch {
		case ctx.Err() != nil:
			return nil
		case statusVon(err) == http.StatusUnauthorized:
			return ErrEntkoppelt
		case statusVon(err) == http.StatusPaymentRequired:
			h.zustand(ZustandPausiert, GrundPlus)
			h.warten(ctx, h.takt.hallo)
			continue
		case voruebergehend(err):
			netzFehler(err)
			continue
		case err != nil:
			h.log.Printf("Holen: %v", err)
			h.stand.aendern(func(s *Stand) { s.Fehler = kurz(err.Error()) })
			h.zustand(ZustandBereit, "")
			h.warten(ctx, h.takt.holen)
			continue
		case a == nil:
			h.zustand(ZustandBereit, "")
			h.warten(ctx, h.takt.holen)
			continue
		}
		fehlschlaege = 0
		if err := h.bearbeiten(ctx, a); errors.Is(err, ErrEntkoppelt) {
			return err
		}
	}
	return nil
}

func kurz(s string) string {
	if r := []rune(s); len(r) > 300 {
		return string(r[:300]) + "…"
	}
	return s
}

// leeren liest einen Body zu Ende (für die Wiederverwendung der
// Verbindung) und schliesst ihn.
func leeren(r io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r, 1<<16))
	r.Close()
}
