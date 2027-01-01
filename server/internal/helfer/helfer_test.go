// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package helfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
	"bobcine/internal/umpacken"
)

// ---------------------------------------------------------------- Server

// spielServer spielt den Server nach, so wie helferapi ihn beschreibt.
type spielServer struct {
	t   *testing.T
	srv *httptest.Server

	mu         sync.Mutex
	id         string
	schluessel string
	code       string
	quelle     string // Pfad der Quelle
	auftraege  []helferapi.Auftrag
	empfangen  map[string]*bytes.Buffer
	ergebnis   string // hierhin schreibt Fertig die empfangene Datei

	// Verhalten
	halloStatus     int
	holenStatus     int
	pulsStatus      int
	pulsWeiter      bool
	quelleSperren   bool  // Quelle antwortet erst, wenn die Anfrage abbricht
	quelleAbreissen int64 // erste Anfrage: nach so vielen Bytes abbrechen
	konflikte       int   // so oft beim Hochladen 409 und Daten „verlieren“
	quelleStroemen  bool  // Quelle ohne Content-Length (chunked)
	beiQuelle       func()
	fertigWarten    time.Duration // so lange „prüft“ der Server bei Fertig
	pulsAbreissen   bool          // jeder Puls: Verbindung reisst ab
	imFertig        bool
	pulseImFertig   int

	// Mitschrift
	hallos         []helferapi.HalloAnfrage
	holen          int
	pulse          []helferapi.PulsAnfrage
	quelleRanges   []string
	puts           int
	konfliktGehabt int
	abgemeldet     bool
	quelleLaeuft   chan struct{}
	fertig         chan helferapi.FertigAnfrage
	fehler         chan helferapi.FehlerAnfrage
}

func neuerSpielServer(t *testing.T) *spielServer {
	s := &spielServer{t: t, id: "h1", schluessel: "geheim", code: "K7PM-3QXD", pulsWeiter: true,
		empfangen: map[string]*bytes.Buffer{}, quelleLaeuft: make(chan struct{}, 10),
		fertig: make(chan helferapi.FertigAnfrage, 10), fehler: make(chan helferapi.FehlerAnfrage, 10)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+helferapi.PfadKoppeln, s.koppeln)
	mux.HandleFunc("POST "+helferapi.PfadHallo, s.angemeldet(s.hallo))
	mux.HandleFunc("POST "+helferapi.PfadHolen, s.angemeldet(s.holenH))
	mux.HandleFunc("POST "+helferapi.PfadAbmelden, s.angemeldet(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.abgemeldet = true
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/v1/helfer/auftraege/{id}/quelle", s.angemeldet(s.quelleH))
	mux.HandleFunc("POST /api/v1/helfer/auftraege/{id}/puls", s.angemeldet(s.puls))
	mux.HandleFunc("PUT /api/v1/helfer/auftraege/{id}/ergebnis", s.angemeldet(s.ergebnisPut))
	mux.HandleFunc("GET /api/v1/helfer/auftraege/{id}/ergebnis", s.angemeldet(s.ergebnisGet))
	mux.HandleFunc("POST /api/v1/helfer/auftraege/{id}/fertig", s.angemeldet(s.fertigH))
	mux.HandleFunc("POST /api/v1/helfer/auftraege/{id}/fehler", s.angemeldet(s.fehlerH))
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

func antworten(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fehlerAntwort(w http.ResponseWriter, code int) {
	antworten(w, code, map[string]string{"error": http.StatusText(code)})
}

func (s *spielServer) angemeldet(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		soll := helferapi.AnmeldeArt + " " + s.id + "." + s.schluessel
		s.mu.Unlock()
		if r.Header.Get(helferapi.KopfAnmeldung) != soll {
			fehlerAntwort(w, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *spielServer) koppeln(w http.ResponseWriter, r *http.Request) {
	var a helferapi.KoppelnAnfrage
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		fehlerAntwort(w, http.StatusBadRequest)
		return
	}
	if strings.ToUpper(strings.ReplaceAll(a.Code, "-", "")) != strings.ReplaceAll(s.code, "-", "") ||
		r.Header.Get(helferapi.KopfAnmeldung) != "" || a.Vertrag != helferapi.Version || len(a.Kodierer) == 0 {
		fehlerAntwort(w, http.StatusForbidden)
		return
	}
	antworten(w, http.StatusOK, helferapi.KoppelnAntwort{HelferID: s.id, Schluessel: s.schluessel, ServerName: "NAS"})
}

func (s *spielServer) hallo(w http.ResponseWriter, r *http.Request) {
	var a helferapi.HalloAnfrage
	_ = json.NewDecoder(r.Body).Decode(&a)
	s.mu.Lock()
	s.hallos = append(s.hallos, a)
	code := s.halloStatus
	s.mu.Unlock()
	if code != 0 {
		fehlerAntwort(w, code)
		return
	}
	antworten(w, http.StatusOK, helferapi.HalloAntwort{Name: "Wohnzimmer-PC", ServerName: "NAS"})
}

func (s *spielServer) holenH(w http.ResponseWriter, r *http.Request) {
	var a helferapi.HolenAnfrage
	_ = json.NewDecoder(r.Body).Decode(&a)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holen++
	if s.holenStatus != 0 {
		fehlerAntwort(w, s.holenStatus)
		return
	}
	if len(s.auftraege) == 0 || a.FreiBytes < s.auftraege[0].QuelleBytes {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	x := s.auftraege[0]
	s.auftraege = s.auftraege[1:]
	antworten(w, http.StatusOK, x)
}

func (s *spielServer) quelleH(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.quelleRanges = append(s.quelleRanges, r.Header.Get("Range"))
	erste := len(s.quelleRanges) == 1
	sperren, abreissen, stroemen, bei := s.quelleSperren, s.quelleAbreissen, s.quelleStroemen, s.beiQuelle
	s.mu.Unlock()
	s.quelleLaeuft <- struct{}{}
	if bei != nil {
		bei()
	}
	if sperren {
		<-r.Context().Done()
		return
	}
	f, err := os.Open(s.quelle)
	if err != nil {
		fehlerAntwort(w, http.StatusInternalServerError)
		return
	}
	defer f.Close()
	if stroemen {
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		_, _ = io.Copy(w, f)
		return
	}
	if erste && abreissen > 0 {
		info, _ := f.Stat()
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		w.WriteHeader(http.StatusOK)
		_, _ = io.CopyN(w, f, abreissen)
		http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler) // Verbindung reisst ab
	}
	http.ServeContent(w, r, "quelle", time.Unix(1700000000, 0), f)
}

func (s *spielServer) puls(w http.ResponseWriter, r *http.Request) {
	var p helferapi.PulsAnfrage
	_ = json.NewDecoder(r.Body).Decode(&p)
	s.mu.Lock()
	s.pulse = append(s.pulse, p)
	code, weiter, abreissen := s.pulsStatus, s.pulsWeiter, s.pulsAbreissen
	if s.imFertig {
		s.pulseImFertig++
		code = http.StatusConflict // der Auftrag wird gerade abgeschlossen
	}
	s.mu.Unlock()
	if abreissen {
		panic(http.ErrAbortHandler)
	}
	if code != 0 {
		fehlerAntwort(w, code)
		return
	}
	antworten(w, http.StatusOK, helferapi.PulsAntwort{Weiter: weiter})
}

func (s *spielServer) ergebnisPut(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ab, err := strconv.ParseInt(r.URL.Query().Get("ab"), 10, 64)
	if err != nil || r.ContentLength < 0 || r.Header.Get(helferapi.KopfGesamt) == "" {
		fehlerAntwort(w, http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.puts++
	b := s.empfangen[id]
	if b == nil {
		b = &bytes.Buffer{}
		s.empfangen[id] = b
	}
	if s.konflikte > 0 && ab > 0 && b.Len() > 0 {
		// Der Server hat die letzten Bytes verloren (Neustart mitten im
		// Schreiben): Er hat weniger, als der Helfer glaubt.
		s.konflikte--
		s.konfliktGehabt++
		b.Truncate(b.Len() / 2)
		antworten(w, http.StatusConflict, helferapi.ErgebnisStand{Empfangen: int64(b.Len())})
		return
	}
	if ab != int64(b.Len()) {
		antworten(w, http.StatusConflict, helferapi.ErgebnisStand{Empfangen: int64(b.Len())})
		return
	}
	n, _ := io.Copy(b, r.Body)
	if n != r.ContentLength {
		fehlerAntwort(w, http.StatusBadRequest)
		return
	}
	antworten(w, http.StatusOK, helferapi.ErgebnisStand{Empfangen: int64(b.Len())})
}

func (s *spielServer) ergebnisGet(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	if b := s.empfangen[r.PathValue("id")]; b != nil {
		n = int64(b.Len())
	}
	antworten(w, http.StatusOK, helferapi.ErgebnisStand{Empfangen: n})
}

func (s *spielServer) fertigH(w http.ResponseWriter, r *http.Request) {
	var f helferapi.FertigAnfrage
	_ = json.NewDecoder(r.Body).Decode(&f)
	s.mu.Lock()
	b := s.empfangen[r.PathValue("id")]
	var daten []byte
	if b != nil {
		daten = b.Bytes()
	}
	ziel := s.ergebnis
	warten := s.fertigWarten
	s.imFertig = true
	s.mu.Unlock()
	if warten > 0 {
		time.Sleep(warten)
	}
	defer s.mit(func(s *spielServer) { s.imFertig = false })
	summe := sha256.Sum256(daten)
	if hex.EncodeToString(summe[:]) != f.SHA256 || int64(len(daten)) != f.Bytes {
		antworten(w, http.StatusOK, helferapi.FertigAntwort{Ergebnis: "fehler", Fehler: "Prüfsumme stimmt nicht"})
		s.fertig <- f
		return
	}
	if ziel != "" {
		_ = os.WriteFile(ziel, daten, 0o600)
	}
	antworten(w, http.StatusOK, helferapi.FertigAntwort{Ergebnis: "fertig"})
	s.fertig <- f
}

func (s *spielServer) fehlerH(w http.ResponseWriter, r *http.Request) {
	var f helferapi.FehlerAnfrage
	_ = json.NewDecoder(r.Body).Decode(&f)
	s.fehler <- f
	w.WriteHeader(http.StatusNoContent)
}

func (s *spielServer) mit(f func(s *spielServer)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s)
}

// ---------------------------------------------------------------- Helfer

type testLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *testLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func softwareKodierer() []helferapi.Kodierer {
	return []helferapi.Kodierer{{Verfahren: helferapi.VerfahrenSoftware, Codecs: []string{"hevc", "h264"}, Tempo: 10}}
}

// testHelfer legt Konfiguration und Helfer an, mit kurzen Takten.
func testHelfer(t *testing.T, s *spielServer) (*Helfer, string) {
	t.Helper()
	dir := t.TempDir()
	konfig := filepath.Join(dir, "helfer.json")
	k := NeueKonfig()
	k.Server, k.HelferID, k.Schluessel, k.Name = s.srv.URL, "h1", "geheim", "Test-PC"
	k.Arbeitsordner = filepath.Join(dir, "arbeit")
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		k.FFmpeg = p
	}
	if p, err := exec.LookPath("ffprobe"); err == nil {
		k.FFprobe = p
	}
	if err := SpeichereKonfig(konfig, k); err != nil {
		t.Fatal(err)
	}
	protokoll := &testLog{}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("Protokoll des Helfers:\n%s", protokoll.buf.String())
		}
	})
	h := Neu(Optionen{KonfigPfad: konfig, Version: "test", Log: log.New(protokoll, "", log.Lmicroseconds)})
	h.takt = takt{konfig: 30 * time.Millisecond, pause: 30 * time.Millisecond, puls: 80 * time.Millisecond,
		hallo: time.Second, holen: 50 * time.Millisecond, netzMin: 10 * time.Millisecond,
		netzMax: 100 * time.Millisecond, erkennen: time.Hour, stueck: 8 << 10, groesse: 20 * time.Millisecond}
	h.erkennen = func(context.Context, kodieren.Werkzeuge) (kodieren.Ergebnis, error) {
		return kodieren.Ergebnis{Kodierer: softwareKodierer()}, nil
	}
	h.benutzt = func() bool { return false }
	h.vollbild = func() bool { return false }
	h.platz = func(string) int64 { return 100 << 30 }
	return h, konfig
}

// starten lässt den Helfer im Hintergrund laufen. ende ist zu, sobald
// Laufen zurückkehrt; das Ergebnis steht dann in *ergebnis.
func starten(t *testing.T, h *Helfer) (context.CancelFunc, func() error) {
	ctx, ab := context.WithCancel(context.Background())
	ende := make(chan struct{})
	var err error
	go func() {
		err = h.Laufen(ctx)
		close(ende)
	}()
	warten := func() error {
		select {
		case <-ende:
		case <-time.After(30 * time.Second):
			t.Fatal("Helfer endet nicht")
		}
		return err
	}
	t.Cleanup(func() {
		ab()
		select {
		case <-ende:
		case <-time.After(30 * time.Second):
			t.Error("Helfer endet nicht")
		}
	})
	return ab, warten
}

func warteAuf[T any](t *testing.T, ch <-chan T, was string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(60 * time.Second):
		t.Fatalf("kein %s", was)
	}
	var leer T
	return leer
}

func bisWahr(t *testing.T, was string, f func() bool) {
	t.Helper()
	ende := time.Now().Add(20 * time.Second)
	for !f() {
		if time.Now().After(ende) {
			t.Fatalf("wartet vergeblich: %s", was)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// testQuelle baut eine kleine XviD-AVI mit MP3-Ton und den Auftrag dazu.
func testQuelle(t *testing.T, id string) (string, helferapi.Auftrag) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg fehlt")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe fehlt")
	}
	quelle := filepath.Join(t.TempDir(), "Mein Film (1999).avi")
	if out, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=25:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "mpeg4", "-vtag", "XVID", "-q:v", "4", "-c:a", "libmp3lame", "-b:a", "64k", quelle).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg kann keine XviD-AVI bauen: %v %s", err, out)
	}
	b, err := umpacken.Lesen(context.Background(), ffprobe, quelle, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := umpacken.Planen(quelle, b)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(quelle)
	a := helferapi.Auftrag{ID: id, Endung: ".avi", Titel: "Der Pate (1972)", QuelleBytes: info.Size(), DauerMS: b.DauerMS,
		Ziel: helferapi.CodecHEVC, LeaseSek: helferapi.LeaseSek}
	for _, s := range p.Spuren {
		a.Spuren = append(a.Spuren, helferapi.Spur{Index: s.Index, Art: s.Art, Codec: s.Codec, Neu: s.Neu})
	}
	return quelle, a
}

func leer(t *testing.T, dir string) {
	t.Helper()
	e, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, x := range e {
		if x.Name() != markierung {
			t.Errorf("Arbeitsordner nicht leer: %v", e)
			break
		}
	}
}

// ---------------------------------------------------------------- Tests

// Der ganze Weg: Laden (die Verbindung reisst mittendrin ab), Kodieren
// (die „Hardware“ scheitert, Software übernimmt), Hochladen (der Server
// verliert Daten und antwortet 409), Fertig mit richtiger Prüfsumme.
func TestDurchlauf(t *testing.T) {
	s := neuerSpielServer(t)
	quelle, a := testQuelle(t, "auftrag-1")
	s.quelle = quelle
	s.auftraege = []helferapi.Auftrag{a}
	s.quelleAbreissen = a.QuelleBytes / 2
	s.konflikte = 1
	s.ergebnis = filepath.Join(t.TempDir(), "empfangen.mkv")

	h, konfig := testHelfer(t, s)
	h.erkennen = func(context.Context, kodieren.Werkzeuge) (kodieren.Ergebnis, error) {
		// Ein Verfahren, das FFmpeg nicht kennt, ist das „schnellste“ —
		// es scheitert an der Datei, dann rechnet die Software.
		return kodieren.Ergebnis{Kodierer: append([]helferapi.Kodierer{{Verfahren: "kaputt", Codecs: []string{"hevc"}, Tempo: 999}},
			softwareKodierer()...)}, nil
	}
	ab, ende := starten(t, h)

	f := warteAuf(t, s.fertig, "Fertig")
	s.mit(func(s *spielServer) {
		summe := sha256.Sum256(s.empfangen["auftrag-1"].Bytes())
		if f.SHA256 != hex.EncodeToString(summe[:]) || f.Bytes != int64(s.empfangen["auftrag-1"].Len()) {
			t.Errorf("Prüfsumme/Grösse: %+v", f)
		}
		if len(s.quelleRanges) < 2 || s.quelleRanges[1] != "bytes="+strconv.FormatInt(a.QuelleBytes/2, 10)+"-" {
			t.Errorf("Laden nicht fortgesetzt: %q", s.quelleRanges)
		}
		if s.konfliktGehabt != 1 {
			t.Error("kein 409 beim Hochladen")
		}
		if s.puts < 3 {
			t.Errorf("nur %d Stücke hochgeladen", s.puts)
		}
		if len(s.hallos) == 0 || s.hallos[0].Vertrag != helferapi.Version || s.hallos[0].Name != "Test-PC" ||
			len(s.hallos[0].Kodierer) != 2 || s.hallos[0].Gewaehlt != "kaputt" {
			t.Errorf("Hallo: %+v", s.hallos)
		}
	})
	if f.Verfahren != helferapi.VerfahrenSoftware || f.Sekunden < 0 {
		t.Errorf("Fertig: %+v", f)
	}
	w := Werkzeuge(h.konfigJetzt())
	if err := kodieren.Pruefen(context.Background(), w, a.Spuren, "hevc", a.DauerMS, s.ergebnis); err != nil {
		t.Errorf("die hochgeladene Datei besteht die Prüfung nicht: %v", err)
	}
	select {
	case x := <-s.fehler:
		t.Errorf("unerwarteter Fehler: %+v", x)
	default:
	}

	ab()
	if err := ende(); err != nil {
		t.Errorf("Laufen: %v", err)
	}
	leer(t, h.arbeit)
	var st Stand
	b, err := os.ReadFile(StandPfad(konfig))
	if err != nil || json.Unmarshal(b, &st) != nil {
		t.Fatalf("Stand: %v %s", err, b)
	}
	if st.Zustand != ZustandBereit || !st.Verbunden || st.Name != "Wohnzimmer-PC" || len(st.Kodierer) != 2 || st.Zeit == 0 {
		t.Errorf("Stand: %+v", st)
	}
	// Hinterher sieht man, was fertig wurde (die App zeigt es).
	if st.Zuletzt == nil || !st.Zuletzt.Ok || st.Zuletzt.Titel != "Der Pate (1972)" || st.FertigHeute != 1 {
		t.Errorf("Zuletzt: %+v, heute %d", st.Zuletzt, st.FertigHeute)
	}
	if info, _ := os.Stat(StandPfad(konfig)); info != nil && info.Mode().Perm()&0o077 != 0 {
		t.Errorf("Stand ist für andere lesbar: %v", info.Mode())
	}
}

// Puls mit Weiter=false: sofort aufhören, nichts zurückmelden, aufräumen.
func TestAbbruchPerPuls(t *testing.T) {
	s := neuerSpielServer(t)
	s.quelle = filepath.Join(t.TempDir(), "egal")
	s.auftraege = []helferapi.Auftrag{{ID: "a2", Endung: ".avi", QuelleBytes: 1000, DauerMS: 1000, Ziel: "hevc",
		Spuren: []helferapi.Spur{{Index: 0, Art: "video", Codec: "mpeg4"}}}}
	s.quelleSperren = true
	s.pulsWeiter = false
	h, _ := testHelfer(t, s)
	starten(t, h)
	warteAuf(t, s.quelleLaeuft, "Laden")
	bisWahr(t, "Holen nach dem Abbruch", func() bool {
		var n int
		s.mit(func(s *spielServer) { n = s.holen })
		return n >= 2
	})
	s.mit(func(s *spielServer) {
		if len(s.pulse) == 0 || s.pulse[0].Schritt != "laden" || s.pulse[0].Verfahren != "software" {
			t.Errorf("Puls: %+v", s.pulse)
		}
	})
	select {
	case f := <-s.fehler:
		t.Errorf("nach einem Abbruch keine Rückmeldung, bekam %+v", f)
	default:
	}
	leer(t, h.arbeit)
}

// Pause von Hand mitten im Auftrag: Auftrag zurückgeben, dann pausieren.
func TestPauseMittenImAuftrag(t *testing.T) {
	s := neuerSpielServer(t)
	s.quelle = filepath.Join(t.TempDir(), "egal")
	s.auftraege = []helferapi.Auftrag{{ID: "a3", Endung: ".avi", QuelleBytes: 1000, DauerMS: 1000, Ziel: "hevc",
		Spuren: []helferapi.Spur{{Index: 0, Art: "video", Codec: "mpeg4"}}}}
	s.quelleSperren = true
	h, konfig := testHelfer(t, s)
	starten(t, h)
	warteAuf(t, s.quelleLaeuft, "Laden")
	k, _ := LadeKonfig(konfig)
	k.Pausiert = true
	// Die Änderungszeit muss sich sichtbar ändern (grobe Dateisysteme).
	time.Sleep(20 * time.Millisecond)
	if err := SpeichereKonfig(konfig, k); err != nil {
		t.Fatal(err)
	}
	f := warteAuf(t, s.fehler, "Rückgabe")
	if f.Text != "Helfer pausiert" || !f.Wiederholbar {
		t.Errorf("Rückgabe: %+v", f)
	}
	bisWahr(t, "Hallo mit Pause", func() bool {
		var ok bool
		s.mit(func(s *spielServer) {
			l := s.hallos[len(s.hallos)-1]
			ok = l.Pausiert && l.Grund == GrundHand
		})
		return ok
	})
	bisWahr(t, "Stand pausiert", func() bool {
		st := h.stand.lesen()
		return st.Zustand == ZustandPausiert && st.Grund == GrundHand && st.Auftrag == nil
	})
	leer(t, h.arbeit)
	var n int
	s.mit(func(s *spielServer) { n = s.holen })
	time.Sleep(200 * time.Millisecond)
	s.mit(func(s *spielServer) {
		if s.holen != n {
			t.Error("holt trotz Pause")
		}
	})
}

// Beenden mitten im Auftrag: ffmpeg/Laden endet, Auftrag geht zurück.
func TestBeendenMittenImAuftrag(t *testing.T) {
	s := neuerSpielServer(t)
	s.quelle = filepath.Join(t.TempDir(), "egal")
	s.auftraege = []helferapi.Auftrag{{ID: "a4", Endung: ".avi", QuelleBytes: 1000, DauerMS: 1000, Ziel: "hevc",
		Spuren: []helferapi.Spur{{Index: 0, Art: "video", Codec: "mpeg4"}}}}
	s.quelleSperren = true
	h, _ := testHelfer(t, s)
	ab, ende := starten(t, h)
	warteAuf(t, s.quelleLaeuft, "Laden")
	ab()
	if err := ende(); err != nil {
		t.Errorf("Laufen: %v", err)
	}
	select {
	case f := <-s.fehler:
		if f.Text != "Helfer beendet" || !f.Wiederholbar {
			t.Errorf("Rückgabe: %+v", f)
		}
	default:
		t.Error("Auftrag nicht zurückgegeben")
	}
	if _, err := os.Stat(h.arbeit); !os.IsNotExist(err) {
		leer(t, h.arbeit)
	}
}

// Beenden während des Kodierens: ffmpeg endet, Auftrag geht zurück.
func TestBeendenBeimKodieren(t *testing.T) {
	s := neuerSpielServer(t)
	quelle, a := testQuelle(t, "a5")
	s.quelle = quelle
	s.auftraege = []helferapi.Auftrag{a}
	h, _ := testHelfer(t, s)
	ab, ende := starten(t, h)
	bisWahr(t, "Kodieren", func() bool {
		st := h.stand.lesen()
		return st.Auftrag != nil && st.Auftrag.Schritt == "kodieren"
	})
	ab()
	_ = ende()
	select {
	case f := <-s.fehler:
		if f.Text != "Helfer beendet" {
			t.Errorf("Rückgabe: %+v", f)
		}
	case f := <-s.fertig:
		t.Logf("schneller fertig als beendet: %+v", f) // kleine Datei, schneller Rechner
	}
}

func TestEntkoppelt(t *testing.T) {
	for _, fall := range []string{"hallo", "holen", "puls"} {
		t.Run(fall, func(t *testing.T) {
			s := neuerSpielServer(t)
			switch fall {
			case "hallo":
				s.halloStatus = http.StatusUnauthorized
			case "holen":
				s.holenStatus = http.StatusUnauthorized
			case "puls":
				s.quelle = filepath.Join(t.TempDir(), "egal")
				s.auftraege = []helferapi.Auftrag{{ID: "a6", Endung: ".avi", QuelleBytes: 1000, Ziel: "hevc",
					Spuren: []helferapi.Spur{{Index: 0, Art: "video"}}}}
				s.quelleSperren = true
				s.pulsStatus = http.StatusUnauthorized
			}
			h, konfig := testHelfer(t, s)
			_, ende := starten(t, h)
			if err := ende(); !errors.Is(err, ErrEntkoppelt) {
				t.Fatalf("Laufen: %v", err)
			}
			b, _ := os.ReadFile(StandPfad(konfig))
			var st Stand
			_ = json.Unmarshal(b, &st)
			if st.Zustand != ZustandEntkoppelt {
				t.Errorf("Stand: %s", b)
			}
		})
	}
}

func TestOhnePlus(t *testing.T) {
	s := neuerSpielServer(t)
	s.holenStatus = http.StatusPaymentRequired
	h, _ := testHelfer(t, s)
	starten(t, h)
	bisWahr(t, "pausiert wegen Plus", func() bool {
		st := h.stand.lesen()
		return st.Zustand == ZustandPausiert && st.Grund == GrundPlus
	})
}

func TestGetrennt(t *testing.T) {
	s := neuerSpielServer(t)
	h, _ := testHelfer(t, s)
	s.srv.Close() // Server weg
	starten(t, h)
	bisWahr(t, "getrennt", func() bool {
		st := h.stand.lesen()
		return st.Zustand == ZustandGetrennt && !st.Verbunden && st.Fehler != ""
	})
	if h.abstand(1) != h.takt.netzMin || h.abstand(2) != 2*h.takt.netzMin || h.abstand(50) != h.takt.netzMax {
		t.Error("abstand")
	}
}

func TestVerwaltungHaeltAn(t *testing.T) {
	s := neuerSpielServer(t)
	s.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == helferapi.PfadHallo {
			antworten(w, http.StatusOK, helferapi.HalloAntwort{Angehalten: true, Name: "X"})
			return
		}
		t.Errorf("unerwartete Anfrage %s", r.URL.Path)
		fehlerAntwort(w, http.StatusTeapot)
	})
	h, _ := testHelfer(t, s)
	starten(t, h)
	bisWahr(t, "pausiert (Verwaltung)", func() bool {
		st := h.stand.lesen()
		return st.Zustand == ZustandPausiert && st.Grund == GrundVerwaltung && st.Name == "X"
	})
}

func TestZuWenigPlatz(t *testing.T) {
	s := neuerSpielServer(t)
	h, _ := testHelfer(t, s)
	h.platz = func(string) int64 { return 1 << 30 }
	starten(t, h)
	bisWahr(t, "pausiert (Platz)", func() bool {
		st := h.stand.lesen()
		return st.Zustand == ZustandPausiert && st.Grund == GrundPlatz
	})
	s.mit(func(s *spielServer) {
		if s.holen != 0 {
			t.Error("holt ohne Platz")
		}
	})
}

func TestZeitfenster(t *testing.T) {
	um := func(h, m int) time.Time { return time.Date(2026, 12, 14, h, m, 0, 0, time.Local) }
	fall := []struct {
		z    Zeitfenster
		zeit time.Time
		soll bool
	}{
		{Zeitfenster{An: false, Von: "22:00", Bis: "07:00"}, um(12, 0), true},
		{Zeitfenster{An: true, Von: "22:00", Bis: "07:00"}, um(12, 0), false},
		{Zeitfenster{An: true, Von: "22:00", Bis: "07:00"}, um(22, 0), true},
		{Zeitfenster{An: true, Von: "22:00", Bis: "07:00"}, um(23, 59), true},
		{Zeitfenster{An: true, Von: "22:00", Bis: "07:00"}, um(0, 0), true},
		{Zeitfenster{An: true, Von: "22:00", Bis: "07:00"}, um(6, 59), true},
		{Zeitfenster{An: true, Von: "22:00", Bis: "07:00"}, um(7, 0), false},
		{Zeitfenster{An: true, Von: "21:59", Bis: "22:00"}, um(21, 59), true},
		{Zeitfenster{An: true, Von: "9:30", Bis: "17:00"}, um(9, 29), false},
		{Zeitfenster{An: true, Von: "9:30", Bis: "17:00"}, um(9, 30), true},
		{Zeitfenster{An: true, Von: "9:30", Bis: "17:00"}, um(17, 0), false},
		{Zeitfenster{An: true, Von: "00:00", Bis: "24:00"}, um(13, 0), true}, // ganzer Tag
		{Zeitfenster{An: true, Von: "08:00", Bis: "08:00"}, um(3, 0), true},
		{Zeitfenster{An: true, Von: "Unsinn", Bis: "07:00"}, um(12, 0), true},
		{Zeitfenster{An: true, Von: "25:00", Bis: "07:00"}, um(12, 0), true},
	}
	for _, f := range fall {
		if ist := imZeitfenster(f.z, f.zeit); ist != f.soll {
			t.Errorf("%+v um %s: %v", f.z, f.zeit.Format("15:04"), ist)
		}
	}

	// Und als Pausen-Grund, mit den übrigen in der richtigen Reihenfolge.
	h := Neu(Optionen{})
	h.jetzt = func() time.Time { return um(12, 0) }
	benutzt, vollbild := false, false
	h.benutzt = func() bool { return benutzt }
	h.vollbild = func() bool { return vollbild }
	k := Konfig{PauseBeiVollbild: true, PauseBeiBenutzung: true}
	if g := h.pauseGrund(k); g != "" {
		t.Error(g)
	}
	benutzt = true
	if g := h.pauseGrund(k); g != GrundBenutzung {
		t.Error(g)
	}
	vollbild = true
	if g := h.pauseGrund(k); g != GrundVollbild {
		t.Error(g)
	}
	k.Zeitfenster = Zeitfenster{An: true, Von: "22:00", Bis: "07:00"}
	if g := h.pauseGrund(k); g != GrundZeitfenster {
		t.Error(g)
	}
	k.PauseWiedergabe = true
	if g := h.pauseGrund(k); g != GrundWiedergabe {
		t.Error(g)
	}
	k.Pausiert = true // die Pause von Hand geht vor
	if g := h.pauseGrund(k); g != GrundHand {
		t.Error(g)
	}
	k = Konfig{}
	if g := h.pauseGrund(k); g != "" {
		t.Errorf("ohne Einstellungen pausiert: %s", g)
	}
}

func TestKonfig(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "unter", "helfer.json")
	// Eine neuere App hat ein Feld, das dieses Programm nicht kennt.
	if err := os.MkdirAll(filepath.Dir(pfad), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pfad, []byte("\xef\xbb\xbf"+`{"server":"http://nas:8097/","name":"PC","neuesFeld":{"a":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	k, err := LadeKonfig(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if k.Server != "http://nas:8097" || !k.PauseBeiVollbild || k.Gekoppelt() {
		t.Errorf("%+v", k)
	}
	k.HelferID, k.Schluessel = "id", "s"
	if err := SpeichereKonfig(pfad, k); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(pfad)
	// Unter Windows steht statt des Schlüssels nur die Marke „dpapi" in
	// der Datei (schluessel_windows.go), und Unix-Rechte gibt es dort
	// nicht — die Datei schützt das Benutzerprofil.
	klar := `"schluessel": "s"`
	if runtime.GOOS == "windows" {
		klar = `"schluessel": "dpapi"`
	}
	if !strings.Contains(string(b), `"neuesFeld"`) || !strings.Contains(string(b), klar) {
		t.Errorf("%s", b)
	}
	info, _ := os.Stat(pfad)
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("Rechte %v", info.Mode().Perm())
	}
	k2, err := LadeKonfig(pfad)
	if err != nil || !k2.Gekoppelt() {
		t.Errorf("%+v %v", k2, err)
	}
	if _, err := LadeKonfig(filepath.Join(t.TempDir(), "fehlt.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
	reste, _ := filepath.Glob(filepath.Join(filepath.Dir(pfad), ".*.tmp"))
	if len(reste) > 0 {
		t.Errorf("temporäre Dateien liegen herum: %v", reste)
	}
}

func TestKoppelnUndAbmelden(t *testing.T) {
	s := neuerSpielServer(t)
	pfad := filepath.Join(t.TempDir(), "helfer.json")
	erkennen := func(context.Context, kodieren.Werkzeuge) ([]helferapi.Kodierer, error) {
		return softwareKodierer(), nil
	}
	o := KoppelnOptionen{KonfigPfad: pfad, Server: strings.TrimPrefix(s.srv.URL, "http://"), Code: "falsch",
		Version: "test", Erkennen: erkennen}
	if _, err := Koppeln(context.Background(), o); statusVon(err) != http.StatusForbidden {
		t.Fatalf("falscher Code: %v", err)
	}
	if _, err := os.Stat(pfad); !os.IsNotExist(err) {
		t.Error("Konfiguration trotz Fehler geschrieben")
	}
	o.Code, o.Name = "k7pm-3qxd", "Büro"
	k, err := Koppeln(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if k.Server != s.srv.URL || k.HelferID != "h1" || k.Schluessel != "geheim" || k.Name != "Büro" || k.Verfahren != "auto" {
		t.Errorf("%+v", k)
	}
	if err := Abmelden(context.Background(), pfad); err != nil {
		t.Fatal(err)
	}
	k, _ = LadeKonfig(pfad)
	if k.Gekoppelt() || k.Name != "Büro" || k.Server != s.srv.URL {
		t.Errorf("nach dem Abmelden: %+v", k)
	}
	s.mit(func(s *spielServer) {
		if !s.abgemeldet {
			t.Error("Server weiss nichts vom Abmelden")
		}
	})
	if err := Abmelden(context.Background(), pfad); err != nil {
		t.Errorf("zweimal abmelden: %v", err)
	}
}

func TestKleinigkeiten(t *testing.T) {
	for ein, soll := range map[string]string{
		"nas:8097": "http://nas:8097", "https://kino.example/": "https://kino.example", " http://1.2.3.4:8097 ": "http://1.2.3.4:8097",
	} {
		if ist, err := ServerAdresse(ein); err != nil || ist != soll {
			t.Errorf("ServerAdresse(%q) = %q, %v", ein, ist, err)
		}
	}
	for _, schlecht := range []string{"", "ftp://x", "http://"} {
		if _, err := ServerAdresse(schlecht); err == nil {
			t.Errorf("ServerAdresse(%q) ohne Fehler", schlecht)
		}
	}
	if n, ok := rangeStart("bytes 100-999/1000"); !ok || n != 100 {
		t.Error("rangeStart")
	}
	if _, ok := rangeStart("bytes */1000"); ok {
		t.Error("rangeStart ungültig")
	}
	if sicherName("../../etc") != "_etc" || sicherName("a-1_B") != "a-1_B" || sicherName("") != "auftrag" {
		t.Error(sicherName("../../etc"))
	}
	if sichereEndung(".AVI") != ".avi" || sichereEndung("mkv") != ".mkv" || sichereEndung("../x") != ".bin" ||
		sichereEndung(".sehrlangeendung") != ".bin" {
		t.Error("sichereEndung")
	}
	if g := gewaehltAus([]helferapi.Kodierer{{Verfahren: "qsv", Codecs: []string{"h264"}}, {Verfahren: "software", Codecs: []string{"hevc"}}}, "nvenc"); g != "software" {
		t.Errorf("gewaehlt %s", g)
	}
	if !voruebergehend(errors.New("netz")) || voruebergehend(&StatusFehler{Code: 409}) || !voruebergehend(&StatusFehler{Code: 503}) ||
		voruebergehend(context.Canceled) {
		t.Error("voruebergehend")
	}
	if e := (&StatusFehler{Code: 402}).Error(); !strings.Contains(e, "402") {
		t.Error(e)
	}
}

func TestFehlerart(t *testing.T) {
	faelle := []struct {
		err  error
		soll string
	}{
		{&StatusFehler{Code: http.StatusPaymentRequired}, FehlerartPlus},
		{&StatusFehler{Code: http.StatusUpgradeRequired}, FehlerartVeraltet},
		{&StatusFehler{Code: http.StatusTooManyRequests}, FehlerartBremse},
		{&StatusFehler{Code: http.StatusNotFound}, FehlerartCode},
		{&StatusFehler{Code: http.StatusInternalServerError}, FehlerartAnderes},
		{fmt.Errorf("holen: %w", &net.OpError{Op: "dial", Err: errors.New("connection refused")}), FehlerartErreichbar},
		{errors.New("FFmpeg: nicht gefunden"), FehlerartAnderes},
	}
	for _, f := range faelle {
		if ist := Fehlerart(f.err); ist != f.soll {
			t.Errorf("%v → %s, soll %s", f.err, ist, f.soll)
		}
	}
}

// ---------------------------------------------------------------- Gutachten

func leiseHelfer(t *testing.T, basis string) *Helfer {
	return Neu(Optionen{KonfigPfad: filepath.Join(basis, "helfer.json"), Arbeitsordner: basis,
		Log: log.New(io.Discard, "", 0)})
}

func schreiben(t *testing.T, pfad, inhalt string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(pfad), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pfad, []byte(inhalt), 0o600); err != nil {
		t.Fatal(err)
	}
}

func gibtEs(pfad string) bool {
	_, err := os.Stat(pfad)
	return err == nil
}

// 1. Der Arbeitsordner kann irgendein Ordner sein (D:\, mit eigenem
// „Auftraege"). Der Helfer arbeitet nur in seinem markierten Unterordner
// und löscht dort nur seine eigenen Dateien.
func TestArbeitsordnerSicher(t *testing.T) {
	basis := t.TempDir()
	fremd := []string{
		filepath.Join(basis, "Auftraege", "Rechnung.pdf"),
		filepath.Join(basis, "auftraege", "quelle.avi"),
		filepath.Join(basis, "auftrag-1", "quelle.avi"),
		filepath.Join(basis, "ergebnis.mkv"),
	}
	for _, f := range fremd {
		schreiben(t, f, "gehört dem Benutzer")
	}
	h := leiseHelfer(t, basis)
	if err := h.arbeitVorbereiten(Konfig{}); err != nil {
		t.Fatal(err)
	}
	if h.arbeit != filepath.Join(basis, ArbeitsUnterordner) || !istEigen(h.arbeit) {
		t.Fatalf("arbeit %s", h.arbeit)
	}

	// Reste eines Absturzes — und Fremdes, das jemand hineingelegt hat.
	eigen := []string{
		filepath.Join(h.arbeit, "auftrag-alt", "quelle.avi"),
		filepath.Join(h.arbeit, "auftrag-alt", "ergebnis.mkv"),
		filepath.Join(h.arbeit, "auftrag-gemischt", "quelle.mpg"),
	}
	fremdInnen := []string{
		filepath.Join(h.arbeit, "auftrag-gemischt", "notizen.txt"),
		filepath.Join(h.arbeit, "Urlaub", "quelle.avi"),
		filepath.Join(h.arbeit, "ergebnis.mkv"),
	}
	for _, f := range append(append([]string{}, eigen...), fremdInnen...) {
		schreiben(t, f, "x")
	}
	if err := leiseHelfer(t, basis).arbeitVorbereiten(Konfig{}); err != nil {
		t.Fatal(err)
	}
	for _, f := range eigen {
		if gibtEs(f) {
			t.Errorf("Rest nicht weggeräumt: %s", f)
		}
	}
	if gibtEs(filepath.Join(h.arbeit, "auftrag-alt")) {
		t.Error("leerer Auftragsordner bleibt")
	}
	for _, f := range append(fremd, fremdInnen...) {
		if !gibtEs(f) {
			t.Errorf("fremde Datei gelöscht: %s", f)
		}
	}

	// Ein Ordner gleichen Namens ohne Markierung gehört nicht dem Helfer.
	basis2 := t.TempDir()
	foto := filepath.Join(basis2, ArbeitsUnterordner, "auftrag-1", "quelle.avi")
	schreiben(t, foto, "x")
	if err := leiseHelfer(t, basis2).arbeitVorbereiten(Konfig{}); !errors.Is(err, errFremderOrdner) {
		t.Errorf("fremder Ordner: %v", err)
	}
	if !gibtEs(foto) || istEigen(filepath.Join(basis2, ArbeitsUnterordner)) {
		t.Error("fremder Ordner angefasst")
	}

	// Ohne Markierung räumt aufraeumen gar nichts weg.
	ohne := t.TempDir()
	rest := filepath.Join(ohne, "auftrag-x", "quelle.avi")
	schreiben(t, rest, "x")
	aufraeumen(ohne, nil)
	if !gibtEs(rest) {
		t.Error("ohne Markierung aufgeräumt")
	}
}

// 2. Ein kaputter oder bösartiger Server kann die Platte nicht füllen.
func TestGrenzenGegenKaputtenServer(t *testing.T) {
	unbrauchbar := func(t *testing.T, groesse int64) {
		s := neuerSpielServer(t)
		s.quelle = filepath.Join(t.TempDir(), "egal")
		s.auftraege = []helferapi.Auftrag{{ID: "g1", Endung: ".avi", QuelleBytes: groesse, DauerMS: 1000, Ziel: "hevc",
			Spuren: []helferapi.Spur{{Index: 0, Art: "video", Codec: "mpeg4"}}}}
		h, _ := testHelfer(t, s)
		h.platz = func(string) int64 { return -1 } // Platz unbekannt: der Server entscheidet allein
		starten(t, h)
		f := warteAuf(t, s.fehler, "Rückgabe")
		if f.Wiederholbar || !strings.Contains(f.Text, "Grösse") {
			t.Errorf("Rückgabe: %+v", f)
		}
		s.mit(func(s *spielServer) {
			if len(s.quelleRanges) != 0 {
				t.Error("trotzdem geladen")
			}
		})
	}
	t.Run("ohne Grösse", func(t *testing.T) { unbrauchbar(t, 0) })
	t.Run("riesig", func(t *testing.T) { unbrauchbar(t, 1<<50) })

	t.Run("mehr als angekündigt", func(t *testing.T) {
		for _, stroemen := range []bool{false, true} {
			s := neuerSpielServer(t)
			quelle, a := testQuelle(t, "g2")
			s.quelle, s.quelleStroemen = quelle, stroemen
			a.QuelleBytes -= 1000
			h, konfig := testHelfer(t, s)
			k, _ := LadeKonfig(konfig)
			h.konfigSetzen(k)
			ziel := filepath.Join(t.TempDir(), "quelle.avi")
			l := &lauf{h: h, a: &a}
			_, err := l.ladenVersuch(context.Background(), ziel, 0)
			if err == nil || !strings.Contains(err.Error(), "mehr als angekündigt") {
				t.Errorf("stroemen=%v: %v", stroemen, err)
			}
			if g := dateiGroesse(ziel); g > a.QuelleBytes {
				t.Errorf("stroemen=%v: %d Bytes geschrieben, angekündigt %d", stroemen, g, a.QuelleBytes)
			}
		}
	})

	t.Run("Ergebnis zu gross", func(t *testing.T) {
		s := neuerSpielServer(t)
		quelle, a := testQuelle(t, "g3")
		s.quelle, s.auftraege = quelle, []helferapi.Auftrag{a}
		h, _ := testHelfer(t, s)
		h.takt.ergebnisMax = 2000 // statt 3 × Quelle
		starten(t, h)
		f := warteAuf(t, s.fehler, "Rückgabe")
		if f.Wiederholbar || !strings.Contains(f.Text, "grösser") {
			t.Errorf("Rückgabe: %+v", f)
		}
		s.mit(func(s *spielServer) {
			if s.puts != 0 {
				t.Error("trotzdem hochgeladen")
			}
		})
		bisWahr(t, "aufgeräumt", func() bool {
			return !gibtEs(h.auftragOrdner("g3"))
		})
	})

	t.Run("Platz vor dem Kodieren", func(t *testing.T) {
		s := neuerSpielServer(t)
		quelle, a := testQuelle(t, "g4")
		s.quelle, s.auftraege = quelle, []helferapi.Auftrag{a}
		h, _ := testHelfer(t, s)
		var frei atomic.Int64
		frei.Store(100 << 30)
		h.platz = func(string) int64 { return frei.Load() }
		s.beiQuelle = func() { frei.Store(a.QuelleBytes / 2) } // ein anderes Programm füllt die Platte
		starten(t, h)
		f := warteAuf(t, s.fehler, "Rückgabe")
		if !f.Wiederholbar || !strings.Contains(f.Text, "Platz") {
			t.Errorf("Rückgabe: %+v", f)
		}
	})

	if platzVorher(maxQuelleBytes) <= 0 || platzVorher(1000) != 1760 || platzKodieren(1000) != 660 {
		t.Error("platz-rechnung")
	}
}

// 3. Fertig dauert länger als ein Pulsabstand: kein Puls mehr, ein 409 in
// dieser Zeit ist kein Abbruch.
func TestFertigDauertLaenger(t *testing.T) {
	if fertigZeit < 5*time.Minute {
		t.Errorf("Fertig wartet nur %v", fertigZeit)
	}
	s := neuerSpielServer(t)
	quelle, a := testQuelle(t, "f1")
	s.quelle, s.auftraege = quelle, []helferapi.Auftrag{a}
	s.fertigWarten = 6 * 80 * time.Millisecond // sechs Pulsabstände
	h, _ := testHelfer(t, s)
	protokoll := &testLog{}
	h.log = log.New(protokoll, "", 0)
	starten(t, h)
	f := warteAuf(t, s.fertig, "Fertig")
	if f.Verfahren != "software" {
		t.Errorf("%+v", f)
	}
	bisWahr(t, "nächstes Holen", func() bool {
		var n int
		s.mit(func(s *spielServer) { n = s.holen })
		return n >= 2
	})
	s.mit(func(s *spielServer) {
		if s.pulseImFertig != 0 {
			t.Errorf("%d Pulse während Fertig", s.pulseImFertig)
		}
	})
	select {
	case x := <-s.fehler:
		t.Errorf("Rückgabe nach Fertig: %+v", x)
	default:
	}
	protokoll.mu.Lock()
	text := protokoll.buf.String()
	protokoll.mu.Unlock()
	if strings.Contains(text, "abgebrochen") || !strings.Contains(text, "fertig (software") {
		t.Errorf("Protokoll:\n%s", text)
	}
	if st := h.stand.lesen(); st.Fehler != "" {
		t.Errorf("Stand: %+v", st)
	}
}

// 4. Netzfehler im Puls (nicht 409): weiterrechnen. 409 (Lease verfallen,
// Auftrag woanders) bricht ab — gewollt.
func TestPulsNetzfehler(t *testing.T) {
	t.Run("weiterrechnen", func(t *testing.T) {
		for _, fall := range []string{"abgerissen", "503"} {
			s := neuerSpielServer(t)
			quelle, a := testQuelle(t, "n1")
			s.quelle, s.auftraege = quelle, []helferapi.Auftrag{a}
			if fall == "abgerissen" {
				s.pulsAbreissen = true
			} else {
				s.pulsStatus = http.StatusServiceUnavailable
			}
			h, _ := testHelfer(t, s)
			h.takt.puls = 15 * time.Millisecond
			starten(t, h)
			warteAuf(t, s.fertig, "Fertig trotz Netzfehlern ("+fall+")")
			s.mit(func(s *spielServer) {
				if len(s.pulse) == 0 {
					t.Errorf("%s: kein Puls versucht", fall)
				}
			})
			select {
			case x := <-s.fehler:
				t.Errorf("%s: Rückgabe %+v", fall, x)
			default:
			}
		}
	})
	t.Run("409 bricht ab", func(t *testing.T) {
		s := neuerSpielServer(t)
		s.quelle = filepath.Join(t.TempDir(), "egal")
		s.auftraege = []helferapi.Auftrag{{ID: "n2", Endung: ".avi", QuelleBytes: 1000, DauerMS: 1000, Ziel: "hevc",
			Spuren: []helferapi.Spur{{Index: 0, Art: "video", Codec: "mpeg4"}}}}
		s.quelleSperren = true
		s.pulsStatus = http.StatusConflict
		h, _ := testHelfer(t, s)
		starten(t, h)
		bisWahr(t, "Holen nach dem Abbruch", func() bool {
			var n int
			s.mit(func(s *spielServer) { n = s.holen })
			return n >= 2
		})
		select {
		case x := <-s.fehler:
			t.Errorf("Rückgabe nach 409: %+v", x)
		default:
		}
	})
}

// Eine wacklige Verbindung: Jede Übertragung der Quelle reisst nach einem
// Stück ab. Solange es vorangeht, macht der Helfer weiter — auch nach mehr
// als acht Abrissen. Kommt nie etwas Neues dazu, gibt er auf.
func TestQuelleTrotzVielerAbrisse(t *testing.T) {
	soll := bytes.Repeat([]byte("0123456789abcdef"), 20000)
	const stueck = 16000 // zwanzig Abrisse
	for _, voran := range []bool{true, false} {
		t.Run(fmt.Sprintf("voran=%v", voran), func(t *testing.T) {
			var anfragen atomic.Int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				anfragen.Add(1)
				ab := 0
				if voran { // sonst: immer von vorn, ohne Range
					_, _ = fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &ab)
				}
				w.Header().Set("Content-Length", strconv.Itoa(len(soll)-ab))
				if ab > 0 {
					w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", ab, len(soll)-1, len(soll)))
					w.WriteHeader(http.StatusPartialContent)
				}
				_, _ = w.Write(soll[ab:min(ab+stueck, len(soll))])
				_ = http.NewResponseController(w).Flush()
				if ab+stueck < len(soll) {
					panic(http.ErrAbortHandler)
				}
			}))
			defer srv.Close()
			srv.Config.ErrorLog = log.New(io.Discard, "", 0)
			h := Neu(Optionen{KonfigPfad: filepath.Join(t.TempDir(), "helfer.json"), Log: log.New(io.Discard, "", 0)})
			h.takt.netzMin, h.takt.netzMax = time.Millisecond, 2*time.Millisecond
			h.client = NeuerClient(srv.URL, "h", "s")
			ziel := filepath.Join(t.TempDir(), "quelle.avi")
			l := &lauf{h: h, a: &helferapi.Auftrag{ID: "w1", QuelleBytes: int64(len(soll))}}
			err := l.laden(context.Background(), ziel)
			if !voran {
				if err == nil || anfragen.Load() > 12 {
					t.Fatalf("ohne Fortschritt nach %d Anfragen: %v", anfragen.Load(), err)
				}
				return
			}
			if err != nil {
				t.Fatalf("aufgegeben bei %d von %d Bytes: %v", dateiGroesse(ziel), len(soll), err)
			}
			if ist, _ := os.ReadFile(ziel); !bytes.Equal(ist, soll) {
				t.Error("die zusammengesetzte Datei weicht von der Quelle ab")
			}
		})
	}
}

// Die Verbindung steht noch, liefert aber nichts mehr: Der Helfer wartet
// nicht ewig, sondern setzt neu an — beim Laden wie beim Hochladen.
func TestStilleVerbindungSetztNeuAn(t *testing.T) {
	altL, altH := stilleLaden, stilleHochladen
	stilleLaden, stilleHochladen = 200*time.Millisecond, 200*time.Millisecond
	defer func() { stilleLaden, stilleHochladen = altL, altH }()
	soll := bytes.Repeat([]byte("0123456789abcdef"), 4000)
	ende := make(chan struct{})
	var gets, puts atomic.Int64
	var empfangen bytes.Buffer
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		haengen := func() {
			select {
			case <-ende:
			case <-r.Context().Done():
			}
		}
		switch r.Method {
		case http.MethodGet:
			if strings.HasSuffix(r.URL.Path, "ergebnis") {
				antworten(w, 200, helferapi.ErgebnisStand{Empfangen: 0})
				return
			}
			if gets.Add(1) == 1 {
				w.Header().Set("Content-Length", strconv.Itoa(len(soll)))
				_, _ = w.Write(soll[:1000])
				_ = http.NewResponseController(w).Flush()
				haengen()
				return
			}
			http.ServeContent(w, r, "q", time.Unix(1, 0), bytes.NewReader(soll))
		case http.MethodPut:
			if puts.Add(1) == 1 {
				haengen()
				return
			}
			n, _ := io.Copy(&empfangen, r.Body)
			antworten(w, 200, helferapi.ErgebnisStand{Empfangen: n})
		}
	}))
	defer srv.Close()
	defer close(ende)
	h := Neu(Optionen{KonfigPfad: filepath.Join(t.TempDir(), "helfer.json"), Log: log.New(io.Discard, "", 0)})
	h.takt.netzMin, h.takt.netzMax = time.Millisecond, 2*time.Millisecond
	h.client = NeuerClient(srv.URL, "h", "s")
	l := &lauf{h: h, a: &helferapi.Auftrag{ID: "st", QuelleBytes: int64(len(soll))}}
	ctx, ab := context.WithTimeout(context.Background(), 10*time.Second)
	defer ab()
	ziel := filepath.Join(t.TempDir(), "quelle.avi")
	if err := l.laden(ctx, ziel); err != nil {
		t.Fatalf("Laden: %v", err)
	}
	if ist, _ := os.ReadFile(ziel); !bytes.Equal(ist, soll) {
		t.Error("geladen ist nicht die Quelle")
	}
	if err := l.hochladen(ctx, ziel, int64(len(soll))); err != nil {
		t.Fatalf("Hochladen: %v", err)
	}
	if !bytes.Equal(empfangen.Bytes(), soll) {
		t.Error("angekommen ist nicht das Ergebnis")
	}
}

// Auch beim Hochladen zählt nur, was nicht vorangeht: Reisst jedes Stück
// nach ein paar Bytes ab, kommt das Ergebnis trotzdem an.
func TestHochladenTrotzVielerAbrisse(t *testing.T) {
	soll := bytes.Repeat([]byte("0123456789abcdef"), 20000)
	const stueck = 16000 // zwanzig Abrisse
	var mu sync.Mutex
	var da []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(io.LimitReader(r.Body, stueck))
			da = append(da, b...)
			if len(da) < len(soll) {
				panic(http.ErrAbortHandler)
			}
		}
		antworten(w, 200, helferapi.ErgebnisStand{Empfangen: int64(len(da))})
	}))
	defer srv.Close()
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	h := Neu(Optionen{KonfigPfad: filepath.Join(t.TempDir(), "helfer.json"), Log: log.New(io.Discard, "", 0)})
	h.takt.netzMin, h.takt.netzMax = time.Millisecond, 2*time.Millisecond
	h.client = NeuerClient(srv.URL, "h", "s")
	ergebnis := filepath.Join(t.TempDir(), "ergebnis.mkv")
	if err := os.WriteFile(ergebnis, soll, 0o600); err != nil {
		t.Fatal(err)
	}
	l := &lauf{h: h, a: &helferapi.Auftrag{ID: "ho", QuelleBytes: int64(len(soll))}}
	if err := l.hochladen(context.Background(), ergebnis, int64(len(soll))); err != nil {
		t.Fatalf("aufgegeben bei %d von %d Bytes: %v", len(da), len(soll), err)
	}
	if !bytes.Equal(da, soll) {
		t.Error("angekommen ist nicht das Ergebnis")
	}
}
