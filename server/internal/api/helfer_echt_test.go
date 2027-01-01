// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"bytes"
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"bobcine/internal/helfer"
	"bobcine/internal/store"
)

// Ein echter Durchlauf: echter Server, echter Helfer, echtes FFmpeg, echtes
// Prüfen — nichts ersetzt. Am Ende muss die neue MKV am Platz des Originals
// liegen und der Auftrag „fertig" sein.
func TestHelferEchterDurchlauf(t *testing.T) {
	echterDurchlauf(t, "", 3)
}

// Ein langer Film: Die Prüfung springt ans Ende (-read_intervals) — bei 3 s
// liest sie die ganze Datei und übersieht, was beim Springen schiefgeht.
func TestHelferEchterDurchlaufLang(t *testing.T) {
	echterDurchlauf(t, "", 150)
}

// Wie alte Filme aus dem Netz: XviD mit B-Bildern, MP3 mit wechselnder
// Bitrate (VBR) in AVI — die Laufzeit im Kopf stimmt dann oft nicht genau.
func TestHelferEchterDurchlaufVBR(t *testing.T) {
	filmArgs = []string{"-c:v", "mpeg4", "-vtag", "XVID", "-bf", "2", "-c:a", "libmp3lame", "-q:a", "5"}
	defer func() { filmArgs = nil }()
	echterDurchlauf(t, "", 300)
}

// filmArgs: Kodier-Optionen für langerFilm (nil = XviD, MP3 mit fester Bitrate).
var filmArgs []string

// Die Medien auf einem anderen Dateisystem als der Datenordner (wie im
// Docker-Container: /config und /media) — die Datei muss kopiert werden.
func TestHelferEchterDurchlaufAndereplatte(t *testing.T) {
	if info, err := os.Stat("/dev/shm"); err != nil || !info.IsDir() {
		t.Skip("kein /dev/shm")
	}
	// In Containern ist /dev/shm oft nur 64 MB gross; der Server verlangt
	// Platz mit Reserve.
	if frei := freierPlatz("/dev/shm"); frei < 2<<30 {
		t.Skipf("/dev/shm hat nur %d MB frei", frei>>20)
	}
	echterDurchlauf(t, "/dev/shm", 3)
}

func echterDurchlauf(t *testing.T, medienBasis string, sekunden int) {
	if testing.Short() {
		t.Skip("echter Durchlauf")
	}
	h := newHarness(t)
	ctx := t.Context()
	if medienBasis != "" {
		d, err := os.MkdirTemp(medienBasis, "bobcine-medien-")
		if err != nil {
			t.Skip(err)
		}
		t.Cleanup(func() { os.RemoveAll(d) })
		if h.lib == nil {
			h.film("Platzhalter", 1)
		}
		h.root = d
	}
	if err := h.st.SetSetting(ctx, einstKodierNAS, "nie"); err != nil {
		t.Fatal(err)
	}
	itemID, f := langerFilm(t, h, "Echt", sekunden)

	konfig := filepath.Join(t.TempDir(), "helfer.json")
	if _, err := helfer.Koppeln(ctx, helfer.KoppelnOptionen{KonfigPfad: konfig, Server: h.srv.URL,
		Code: h.kopplungscode(), Name: "Test-PC", Version: "test"}); err != nil {
		t.Fatalf("Koppeln: %v", err)
	}
	h.kodierEinreihen(`{"itemId":"` + itemID + `"}`)

	var protokoll sicherPuffer
	hf := helfer.Neu(helfer.Optionen{KonfigPfad: konfig, Version: "test", Arbeitsordner: t.TempDir(),
		Log: log.New(&protokoll, "", log.Lmicroseconds)})
	lctx, ab := context.WithCancel(ctx)
	fertig := make(chan error, 1)
	go func() { fertig <- hf.Laufen(lctx) }()
	defer func() {
		ab()
		<-fertig
		if t.Failed() {
			t.Logf("Protokoll des Helfers:\n%s", protokoll.String())
			logs, _ := h.st.RecentLog(context.Background(), "", 50)
			for _, l := range logs {
				t.Logf("Server: %s %s %s", l.Level, l.Area, l.Message)
			}
		}
	}()

	var a store.KodierZeile
	// Grosszügig: Kodiert wird wirklich, und auf einem ausgelasteten Rechner
	// (zwei Kerne, -race, andere Tests daneben) dauerten 300 Sekunden Film
	// schon knapp zwei Minuten — ein Abbruch hier sagt dann nichts.
	ende := time.Now().Add(6 * time.Minute)
	for time.Now().Before(ende) {
		l, err := h.st.KodierListe(ctx, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(l) == 1 {
			a = l[0]
			if a.Status == store.KodierFertig || a.Status == store.KodierFehler || a.Versuche > 0 {
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if a.Status != store.KodierFertig {
		t.Fatalf("Auftrag: Zustand %q, Versuche %d, Fehler %q", a.Status, a.Versuche, a.Fehler)
	}
	neu := strings.TrimSuffix(f.Path, ".avi") + ".mkv"
	// „fertig" steht schon, bevor die Datei getauscht ist (kodierAustauschen:
	// erst der Übergang, damit ein Abbrechen ab da nichts mehr anrichtet,
	// dann das Umbenennen). Unter -race dauert das Tauschen spürbar —
	// darum kurz warten, bis es durch ist.
	for bis := time.Now().Add(20 * time.Second); time.Now().Before(bis); time.Sleep(100 * time.Millisecond) {
		_, errNeu := os.Stat(neu)
		_, errAlt := os.Stat(f.Path)
		if errNeu == nil && errAlt != nil {
			break
		}
	}
	if _, err := os.Stat(neu); err != nil {
		t.Errorf("neue MKV fehlt: %v", err)
	}
	if _, err := os.Stat(f.Path); err == nil {
		t.Error("das Original liegt noch an seinem Platz")
	}
}

type sicherPuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (p *sicherPuffer) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.b.Write(b)
}

func (p *sicherPuffer) String() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.b.String()
}

// langerFilm: wie altFilm (XviD mit MP3 in AVI), aber so lang wie gewünscht.
func langerFilm(t *testing.T, h *harness, name string, sekunden int) (string, *store.MediaFile) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ohne ffmpeg")
	}
	if h.lib == nil {
		h.film("Platzhalter", 1)
	}
	ordner := filepath.Join(h.root, name)
	_ = os.MkdirAll(ordner, 0o755)
	p := filepath.Join(ordner, name+".avi")
	d := strconv.Itoa(sekunden)
	args := []string{"-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=176x144:rate=25:duration=" + d,
		"-f", "lavfi", "-i", "sine=duration=" + d}
	args = append(append(args, kodierArgs()...), p)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v %s", err, out)
	}
	info, _ := os.Stat(p)
	it := &store.Item{LibraryID: h.lib.ID, Kind: "movie", Title: name, Year: 1999, MatchState: "matched"}
	if err := h.st.UpsertItem(t.Context(), it); err != nil {
		t.Fatal(err)
	}
	f := &store.MediaFile{ItemID: it.ID, Path: p, SizeBytes: info.Size(), MTime: info.ModTime().Unix(),
		Container: "avi", DurationMS: int64(sekunden) * 1000, VideoCodec: "mpeg4", Width: 176, Height: 144,
		Spuren: []store.Track{{Index: 1, Kind: "audio", Codec: "mp3", Language: "deu"}}}
	if err := h.st.UpsertFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	return it.ID, f
}

func kodierArgs() []string {
	if filmArgs != nil {
		return filmArgs
	}
	return []string{"-c:v", "mpeg4", "-vtag", "XVID", "-c:a", "libmp3lame"}
}
