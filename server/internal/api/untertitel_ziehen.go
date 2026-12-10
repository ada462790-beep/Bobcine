// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Eingebettete Text-Untertitel herausziehen.
//
// Untertitel stecken in einer MKV verstreut über die ganze Datei. Um eine
// Spur als WebVTT zu bekommen, muss FFmpeg die Datei einmal ganz lesen —
// bei einem 60-GB-Remux auf einem NAS dauert das Minuten. Früher geschah
// das in der Anfrage, mit einer Grenze von zwei Minuten: Bei grossen
// Dateien kamen die Untertitel nie.
//
// Jetzt:
//   - Bild und Ton werden schon beim Lesen verworfen (-discard), nur die
//     Untertitel gehen durch FFmpeg;
//   - alle Text-Spuren einer Datei in einem Durchgang — wer umschaltet,
//     wartet nicht noch einmal;
//   - es läuft im Hintergrund, ohne Zeitgrenze der Anfrage. Die Anfrage
//     wartet ein Weilchen; ist es dann nicht fertig, antwortet sie mit 202
//     und dem Fortschritt, und das Gerät fragt wieder;
//   - meist liegt die Spur ohnehin schon fertig da (hintergrund.go);
//   - alle Läufe teilen sich wenige Plätze und laufen mit niedrigster
//     Priorität; ein Auftrag, nach dem niemand mehr fragt, hört auf
//     (untertitel_grenze.go).

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/formate"
	"bobcine/internal/store"
	"bobcine/internal/stream"
)

// textUntertitelZiehen zieht die genannten Spuren in einem Durchgang —
// sobald einer der wenigen Plätze für Untertitel frei ist.
// niedrig: ohne Fortschritt (Vorbereitung im Hintergrund).
// fortschritt bekommt Werte zwischen 0 und 1 (darf nil sein).
func (s *Server) textUntertitelZiehen(ctx context.Context, f *store.MediaFile, spuren []store.Track,
	niedrig bool, fortschritt func(float64)) (map[int][]byte, error) {
	if s.ff == nil || !s.ff.Available() {
		return nil, fmt.Errorf("ohne FFmpeg nur .srt-Dateien")
	}
	if len(spuren) == 0 {
		return map[int][]byte{}, nil
	}
	frei, err := untertitelPlatz(ctx)
	if err != nil {
		return nil, err
	}
	defer frei()
	return s.untertitelZiehenAmPlatz(ctx, f, spuren, niedrig, fortschritt)
}

// untertitelZiehenAmPlatz: wie textUntertitelZiehen, der Platz ist schon
// belegt. Auch mit Fortschritt läuft FFmpeg mit niedrigster Priorität: Das
// Bild der laufenden Wiedergabe geht vor.
func (s *Server) untertitelZiehenAmPlatz(ctx context.Context, f *store.MediaFile, spuren []store.Track,
	niedrig bool, fortschritt func(float64)) (map[int][]byte, error) {
	if s.ff == nil || !s.ff.Available() {
		return nil, fmt.Errorf("ohne FFmpeg nur .srt-Dateien")
	}
	if len(spuren) == 0 {
		return map[int][]byte{}, nil
	}
	tmp, err := os.MkdirTemp(s.dataDir, "vtt-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	var indizes []int
	for _, t := range spuren {
		indizes = append(indizes, t.Index)
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-discard:v", "all", "-discard:a", "all"}
	// Spät beginnende Spuren (TS, VOB): weit genug hineinschauen.
	args = append(args, s.ff.EingangWeite(f.Path, indizes...)...)
	args = append(args, formate.Sperre()...)
	args = append(args, "-i", f.Path)
	for _, t := range spuren {
		args = append(args, "-map", fmt.Sprintf("0:%d", t.Index), "-c:s", "webvtt", "-f", "webvtt",
			filepath.Join(tmp, strconv.Itoa(t.Index)+".vtt"))
	}
	if niedrig {
		cmd := exec.CommandContext(ctx, s.ff.FFmpegPath, args...)
		if out, err := stream.Niedrig(cmd, true); err != nil {
			return nil, fmt.Errorf("ffmpeg: %s", strings.TrimSpace(string(out)))
		}
	} else {
		args = append(args, "-progress", "pipe:1", "-nostats")
		cmd := exec.CommandContext(ctx, s.ff.FFmpegPath, args...)
		var fehl strings.Builder
		cmd.Stderr = &fehl
		aus, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err := stream.NiedrigStarten(cmd); err != nil {
			return nil, err
		}
		dauer := float64(f.DurationMS) * 1000 // Mikrosekunden
		sc := bufio.NewScanner(aus)
		for sc.Scan() {
			z := sc.Text()
			if v, ok := strings.CutPrefix(z, "out_time_us="); ok && fortschritt != nil && dauer > 0 {
				if us, err := strconv.ParseFloat(v, 64); err == nil && us > 0 {
					fortschritt(min(us/dauer, 0.99))
				}
			}
		}
		if err := cmd.Wait(); err != nil {
			return nil, fmt.Errorf("ffmpeg: %s", strings.TrimSpace(fehl.String()))
		}
	}
	out := map[int][]byte{}
	for _, t := range spuren {
		b, err := os.ReadFile(filepath.Join(tmp, strconv.Itoa(t.Index)+".vtt"))
		if err != nil {
			return nil, err
		}
		out[t.Index] = b
	}
	return out, nil
}

// vttAuftrag ist ein laufendes Herausziehen für eine Datei.
type vttAuftrag struct {
	fertig chan struct{}
	mu     sync.Mutex
	anteil float64
	err    error
	// zuletzt: wann zuletzt jemand nach dem Auftrag gefragt hat.
	zuletzt time.Time
	// laeuft: Der Auftrag hat einen Platz und FFmpeg arbeitet.
	laeuft bool
}

// vttLeerlauf: Fragt so lange niemand mehr nach einem Auftrag, hört er
// auf. Das Gerät fragt alle paar Sekunden nach (Retry-After), HLS nach
// spätestens 55 s. Eine Vorbereitung (niedrig), die schon läuft, darf zu
// Ende laufen — sie ist für die Wiedergabe, die gerade begonnen hat.
var (
	vttLeerlauf        = 3 * time.Minute
	vttLeerlaufPruefen = 15 * time.Second
)

func (a *vttAuftrag) beruehren() {
	a.mu.Lock()
	a.zuletzt = time.Now()
	a.mu.Unlock()
}

func (a *vttAuftrag) verwaist(niedrig bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if niedrig && a.laeuft {
		return false
	}
	return time.Since(a.zuletzt) > vttLeerlauf
}

func (a *vttAuftrag) stand() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.anteil
}

var (
	vttAuftraegeMu sync.Mutex
	vttAuftraege   = map[string]*vttAuftrag{}
)

// vttAuftragFuer startet (oder findet) das Herausziehen aller eingebetteten
// Text-Untertitel einer Datei in den Arbeitsspeicher. niedrig: als
// Vorbereitung, wenn eine Wiedergabe beginnt — dann soll es ihr nicht in
// die Quere kommen.
func (s *Server) vttAuftragFuer(f *store.MediaFile, niedrig bool) *vttAuftrag {
	vttAuftraegeMu.Lock()
	defer vttAuftraegeMu.Unlock()
	if a, ok := vttAuftraege[f.ID]; ok {
		a.beruehren()
		return a
	}
	a := &vttAuftrag{fertig: make(chan struct{}), zuletzt: time.Now()}
	vttAuftraege[f.ID] = a
	datei := *f
	ctx, abbrechen := context.WithCancel(context.Background())
	go func() {
		// Wächter: Fragt niemand mehr, hört der Auftrag auf — auch wenn er
		// noch auf einen Platz wartet.
		t := time.NewTicker(vttLeerlaufPruefen)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if a.verwaist(niedrig) {
					abbrechen()
					return
				}
			}
		}
	}()
	go func() {
		defer func() {
			abgebrochen := ctx.Err() != nil && a.err != nil
			abbrechen()
			close(a.fertig)
			// Ein gescheiterter Auftrag bleibt eine Weile stehen (sonst
			// läuft jede Anfrage wieder in denselben Fehler), ein
			// gelungener wird gleich vergessen — sein Ergebnis liegt im
			// Zwischenspeicher. Ein verwaister (abgebrochener) auch: Wer
			// später fragt, soll frisch beginnen.
			warten := time.Duration(0)
			if a.err != nil && !abgebrochen {
				warten = 10 * time.Minute
			}
			time.AfterFunc(warten, func() {
				vttAuftraegeMu.Lock()
				if vttAuftraege[datei.ID] == a {
					delete(vttAuftraege, datei.ID)
				}
				vttAuftraegeMu.Unlock()
			})
		}()
		spuren, err := s.st.Spuren(ctx, datei.ID)
		if err != nil {
			a.err = err
			return
		}
		var text []store.Track
		for _, t := range spuren {
			if t.Kind == "subtitle" && !t.Bitmap && !t.External {
				if _, da := vttZwischen.holen(fmt.Sprintf("%s-%d", datei.ID, t.Index)); !da {
					text = append(text, t)
				}
			}
		}
		frei, err := untertitelPlatz(ctx)
		if err != nil {
			a.err = err
			return
		}
		defer frei()
		a.mu.Lock()
		a.laeuft = true
		a.mu.Unlock()
		inhalte, err := s.untertitelZiehenAmPlatz(ctx, &datei, text, niedrig, func(v float64) {
			a.mu.Lock()
			a.anteil = v
			a.mu.Unlock()
		})
		if err != nil {
			a.err = err
			return
		}
		for idx, b := range inhalte {
			vttZwischen.ablegen(fmt.Sprintf("%s-%d", datei.ID, idx), b)
		}
		a.mu.Lock()
		a.anteil = 1
		a.mu.Unlock()
	}()
	return a
}

// untertitelVorab: Beginnt eine Wiedergabe über HLS, werden die
// eingebetteten Text-Untertitel schon einmal gezogen — leise im
// Hintergrund. Wählt jemand dann eine Spur, ist sie meist schon da.
func (s *Server) untertitelVorab(f *store.MediaFile) {
	if s.ff == nil || !s.ff.Available() {
		return
	}
	spuren, err := s.st.Spuren(context.Background(), f.ID)
	if err != nil {
		return
	}
	s.vorratPruefen(f)
	for _, t := range spuren {
		if t.Kind == "subtitle" && !t.Bitmap && !t.External {
			if _, err := os.Stat(s.vorratPfad(f.ID, t.Index)); err == nil {
				continue
			}
			if _, da := vttZwischen.holen(fmt.Sprintf("%s-%d", f.ID, t.Index)); da {
				continue
			}
			s.vttAuftragFuer(f, true)
			return
		}
	}
}

// eingebetteteUntertitel liefert eine eingebettete Text-Spur: vom Vorrat
// auf der Platte, aus dem Arbeitsspeicher oder frisch gezogen. Ist sie
// nach warten nicht fertig, antwortet sie selbst (202 bzw. 503) und gibt
// nil zurück.
func (s *Server) eingebetteteUntertitel(w http.ResponseWriter, r *http.Request, f *store.MediaFile, idx int) []byte {
	s.vorratPruefen(f)
	if b, err := os.ReadFile(s.vorratPfad(f.ID, idx)); err == nil {
		return b
	}
	schluessel := fmt.Sprintf("%s-%d", f.ID, idx)
	if b, da := vttZwischen.holen(schluessel); da {
		return b
	}
	// Der Player von Apple fragt für HLS-Untertitel nicht nach, wenn er
	// 202 bekommt — er liest die Antwort als Untertitel. Darum wartet die
	// Liste für HLS länger (warten=55) und bekommt am Ende 503.
	warten := 20 * time.Second
	hls := false
	if v := qInt(r, "warten", 0); v > 0 {
		warten, hls = time.Duration(min(v, 55))*time.Second, true
	}
	a := s.vttAuftragFuer(f, false)
	select {
	case <-a.fertig:
	case <-time.After(warten):
	case <-r.Context().Done():
		return nil
	}
	select {
	case <-a.fertig:
		if a.err != nil {
			s.log.Warn("untertitel", "err", stream.Bereinigt(a.err.Error()))
			streamFehler(w, http.StatusUnprocessableEntity, "untertitel_unlesbar", "diese untertitel lassen sich nicht lesen")
			return nil
		}
		if b, da := vttZwischen.holen(schluessel); da {
			return b
		}
		// Zu gross für den Zwischenspeicher oder gerade verdrängt: noch
		// einmal, diesmal nur diese Spur.
		t, err := s.st.Spur(r.Context(), f.ID, idx)
		if err != nil {
			fail(w, http.StatusNotFound, "diese untertitelspur gibt es nicht")
			return nil
		}
		inhalte, err := s.textUntertitelZiehen(r.Context(), f, []store.Track{*t}, false, nil)
		if err != nil {
			streamFehler(w, http.StatusUnprocessableEntity, "untertitel_unlesbar", "diese untertitel lassen sich nicht lesen")
			return nil
		}
		return inhalte[idx]
	default:
	}
	w.Header().Set("Retry-After", "3")
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusAccepted
	if hls {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{"code": "wird_vorbereitet",
		"fortschritt": float64(int(a.stand()*100)) / 100})
	return nil
}
