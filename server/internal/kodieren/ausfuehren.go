// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package kodieren

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/helferapi"
)

// Starter startet einen vorbereiteten Befehl (cmd.Start), etwa mit
// gesenkter Priorität. Warten ist Sache von AusfuehrenMit.
type Starter func(*exec.Cmd) error

// ProtokollZeilen: so viele Zeilen von ffmpeg kommen höchstens in
// Gescheitert.Protokoll (helferapi.FehlerAnfrage verlangt höchstens 20).
const ProtokollZeilen = 20

// AusfuehrenMit ist Ausfuehren mit eigenem Start: starten nil heisst
// selbst starten mit niedriger Priorität; sonst ruft AusfuehrenMit
// starten(cmd) statt cmd.Start() (der Server senkt dort die Priorität
// auf seine Weise).
func AusfuehrenMit(ctx context.Context, w Werkzeuge, e Einstellung, dauerMS int64, melden Fortschritt, starten Starter) error {
	verfahren := e.Kodierer.Verfahren
	if verfahren == "" {
		verfahren = helferapi.VerfahrenSoftware
	}
	cmd := exec.CommandContext(ctx, ffmpegVon(w), Argumente(e)...)
	// Nach dem Abbruch nicht ewig auf Kinder warten, die die Rohre offen
	// halten.
	cmd.WaitDelay = 5 * time.Second
	fehl := &letzteZeilen{max: ProtokollZeilen}
	cmd.Stderr = fehl
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if starten == nil {
		vorbereiten(cmd, true)
		err = cmd.Start()
		if err == nil {
			senken(cmd.Process.Pid)
		}
	} else {
		err = starten(cmd)
	}
	if err != nil {
		return fmt.Errorf("ffmpeg startet nicht: %w", err)
	}

	f := neuerFortschritt(dauerMS, melden)
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		f.zeile(sc.Text())
	}
	_, _ = io.Copy(io.Discard, out)
	err = cmd.Wait()

	if ctx.Err() != nil {
		_ = os.Remove(e.Ziel)
		return context.Cause(ctx)
	}
	if err != nil {
		_ = os.Remove(e.Ziel)
		return &Gescheitert{Verfahren: verfahren,
			Protokoll: Bereinigen(fehl.String(), e.Quelle, e.Ziel)}
	}
	if melden != nil {
		melden(1, 0)
	}
	return nil
}

// fortschritt liest die Ausgabe von „-progress pipe:1": Blöcke von
// „schluessel=wert", jeder mit „progress=continue" (oder „end") am Ende.
type fortschritt struct {
	dauerUS int64
	melden  Fortschritt
	start   time.Time
	jetzt   func() time.Time
	zeitUS  int64
}

func neuerFortschritt(dauerMS int64, melden Fortschritt) *fortschritt {
	return &fortschritt{dauerUS: dauerMS * 1000, melden: melden, start: time.Now(), jetzt: time.Now}
}

func (f *fortschritt) zeile(z string) {
	k, w, ok := strings.Cut(strings.TrimSpace(z), "=")
	if !ok {
		return
	}
	switch k {
	case "out_time_us":
		if n, err := strconv.ParseInt(w, 10, 64); err == nil && n >= 0 {
			f.zeitUS = n
		}
	case "progress":
		if f.melden == nil || f.dauerUS <= 0 || w == "end" {
			return
		}
		anteil := float64(f.zeitUS) / float64(f.dauerUS)
		if anteil > 0.999 {
			anteil = 0.999 // 1 erst, wenn ffmpeg wirklich fertig ist
		}
		if anteil < 0 {
			anteil = 0
		}
		f.melden(anteil, restZeit(f.jetzt().Sub(f.start), anteil))
	}
}

// restZeit schätzt aus der bisherigen Dauer und dem Anteil die Restzeit
// in Sekunden. Ganz am Anfang (unter 1 % oder 3 s) ist jede Schätzung
// Unsinn: dann 0 (= unbekannt).
func restZeit(bisher time.Duration, anteil float64) int {
	if anteil < 0.01 || bisher < 3*time.Second {
		return 0
	}
	rest := bisher.Seconds() * (1 - anteil) / anteil
	return int(rest + 0.5)
}

// letzteZeilen hält die letzten max Zeilen eines Datenstroms.
type letzteZeilen struct {
	mu     sync.Mutex
	max    int
	zeilen []string
	rest   []byte
}

func (l *letzteZeilen) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rest = append(l.rest, p...)
	for {
		i := strings.IndexAny(string(l.rest), "\r\n")
		if i < 0 {
			break
		}
		l.neu(string(l.rest[:i]))
		l.rest = l.rest[i+1:]
	}
	if len(l.rest) > 4096 { // eine endlose Zeile
		l.neu(string(l.rest))
		l.rest = nil
	}
	return len(p), nil
}

func (l *letzteZeilen) neu(z string) {
	if strings.TrimSpace(z) == "" {
		return
	}
	l.zeilen = append(l.zeilen, z)
	if len(l.zeilen) > l.max {
		l.zeilen = l.zeilen[len(l.zeilen)-l.max:]
	}
}

func (l *letzteZeilen) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	z := append([]string(nil), l.zeilen...)
	if strings.TrimSpace(string(l.rest)) != "" {
		z = append(z, string(l.rest))
	}
	if len(z) > l.max {
		z = z[len(z)-l.max:]
	}
	return strings.Join(z, "\n")
}

// pfadMuster: wie stream.Bereinigt — ein Pfad beginnt bei einem
// Schrägstrich (oder „C:\") und reicht bis zum nächsten „: ",
// Anführungszeichen oder Zeilenende.
var pfadMuster = regexp.MustCompile(`(?:\b[A-Za-z]:)?[/\\][^'"\n]*?(?:: |['"]|\n|$)`)

// Bereinigen macht aus der Fehlerausgabe von ffmpeg ein Protokoll, das
// den Rechner verlassen darf: höchstens ProtokollZeilen Zeilen, je
// höchstens 200 Zeichen, ohne Pfade (die genannten zuerst wörtlich, dann
// alles, was nach Pfad aussieht) und ohne Text in Anführungszeichen —
// bei FFmpeg ist das fast immer ein Dateiname.
func Bereinigen(protokoll string, pfade ...string) string {
	for _, p := range pfade {
		if p == "" {
			continue
		}
		protokoll = strings.ReplaceAll(protokoll, p, "…")
		if d := filepath.Dir(p); len(d) > 1 {
			protokoll = strings.ReplaceAll(protokoll, d, "…")
		}
	}
	var aus []string
	for _, z := range strings.Split(protokoll, "\n") {
		z = pfadMuster.ReplaceAllStringFunc(z, func(m string) string {
			switch {
			case strings.HasSuffix(m, ": "):
				return "…: "
			case strings.HasSuffix(m, `'`), strings.HasSuffix(m, `"`):
				return "…" + m[len(m)-1:]
			}
			return "…"
		})
		for _, q := range []string{`'`, `"`} {
			for {
				a := strings.Index(z, q)
				if a < 0 {
					break
				}
				b := strings.Index(z[a+1:], q)
				if b < 0 {
					break
				}
				z = z[:a] + "…" + z[a+1+b+1:]
			}
		}
		z = strings.TrimSpace(z)
		if z == "" {
			continue
		}
		if r := []rune(z); len(r) > 200 {
			z = string(r[:200]) + "…"
		}
		aus = append(aus, z)
	}
	if len(aus) > ProtokollZeilen {
		aus = aus[len(aus)-ProtokollZeilen:]
	}
	return strings.Join(aus, "\n")
}
