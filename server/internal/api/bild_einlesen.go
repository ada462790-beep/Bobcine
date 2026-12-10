// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Hochgeladene Bilder einlesen — mit Grenzen, bevor der Speicher belegt ist.
//
// Profilbild und eigene Bilder lasen früher den ganzen Rumpf (bis 16 bzw.
// 20 MB) in den Speicher, bevor irgendeine Grenze griff; ein Formular
// behielt ParseMultipartForm sogar zuerst ganz im Speicher. Sechzig
// gleichzeitige Uploads belegten so ein Gigabyte. Jetzt:
//
//   - Ein Rumpf, dessen Content-Length schon über der Grenze liegt, wird
//     gar nicht gelesen.
//   - Ein Formular wird Teil für Teil gelesen (MultipartReader), nur das
//     Feld „bild" zählt.
//   - Zuerst nur der Kopf (image.DecodeConfig, höchstens bildKopfHoechstens
//     Bytes): Was kein JPEG, PNG oder GIF ist oder zu viele Bildpunkte
//     behauptet, wird abgewiesen, bevor der Rest kommt.
//   - Der Rest nur mit einem Anteil am gemeinsamen Budget (bildBudget).
//     Ist es aufgebraucht, wartet die Anfrage kurz und bekommt dann 503.

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"bobcine/internal/netz"
)

// bildKopfHoechstens: so viel liest Bobcine höchstens, um den Kopf eines
// Bildes zu finden. Ein JPEG trägt vor dem Kopf (SOF) mitunter EXIF-Daten,
// ein Vorschaubild und ein Farbprofil — selten mehr als einige hundert
// Kilobyte.
const bildKopfHoechstens = 1 << 20

// bildBudgetBytes: so viele Bytes hochgeladener Bilder liegen höchstens
// zugleich im Speicher (alle Anfragen zusammen).
const bildBudgetBytes = 64 << 20

var bildBudget = &byteBudget{frei: bildBudgetBytes, gesamt: bildBudgetBytes, wecker: make(chan struct{})}

// bildBudgetWarten: so lange wartet eine Anfrage auf ihren Anteil. Eine
// Variable nur für Tests.
var bildBudgetWarten = 20 * time.Second

var errBudgetBelegt = errors.New("bild_budget_belegt")

// byteBudget: ein Vorrat an Bytes, aus dem jede Anfrage ihren Anteil nimmt
// und nach getaner Arbeit zurückgibt.
type byteBudget struct {
	mu     sync.Mutex
	frei   int64
	gesamt int64
	wecker chan struct{} // wird geschlossen, wenn etwas frei wird
}

// nehmen wartet, bis n Bytes frei sind (höchstens warten lang). Das
// Ergebnis gibt sie zurück; mehrfaches Aufrufen schadet nicht.
func (b *byteBudget) nehmen(ctx context.Context, n int64, warten time.Duration) (func(), error) {
	if n > b.gesamt {
		n = b.gesamt
	}
	if n < 1 {
		n = 1
	}
	uhr := time.NewTimer(warten)
	defer uhr.Stop()
	for {
		b.mu.Lock()
		if b.frei >= n {
			b.frei -= n
			b.mu.Unlock()
			var einmal sync.Once
			return func() {
				einmal.Do(func() {
					b.mu.Lock()
					b.frei += n
					close(b.wecker)
					b.wecker = make(chan struct{})
					b.mu.Unlock()
				})
			}, nil
		}
		w := b.wecker
		b.mu.Unlock()
		select {
		case <-w:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-uhr.C:
			return nil, errBudgetBelegt
		}
	}
}

// bildKopfPruefen: Hält der Kopf eines Bildes die Grenzen ein?
func bildKopfPruefen(kopf image.Config, g bildGrenzen) error {
	punkte := g.punkte
	if punkte <= 0 || punkte > bildPixelHoechstens {
		punkte = bildPixelHoechstens
	}
	if kopf.Width <= 0 || kopf.Height <= 0 || kopf.Width > g.seite || kopf.Height > g.seite ||
		int64(kopf.Width)*int64(kopf.Height) > int64(punkte) {
		return &apiFehler{status: http.StatusRequestEntityTooLarge,
			text:  "das Bild hat zu viele Bildpunkte (höchstens {n} Megapixel, {seite} Punkte je Seite)",
			werte: []any{"n", punkte / 1_000_000, "seite", g.seite}}
	}
	return nil
}

// bildEingang: was ein Weg zum Hochladen annimmt und was er meldet.
type bildEingang struct {
	hoechstens int64       // Bytes
	grenzen    bildGrenzen // für den Kopf
	zuGross    error       // Rumpf über hoechstens
	unlesbar   error       // leer oder abgebrochen
}

// bildEinlesen liest ein Bild aus rd: erst den Kopf, dann — mit einem
// Anteil am Budget — den Rest, höchstens ein.hoechstens Bytes. erwartet
// ist die angekündigte Grösse (Content-Length; 0 oder weniger:
// unbekannt). frei gibt den Anteil zurück; der Aufrufer ruft es, sobald
// die Bytes nicht mehr gebraucht werden (nach dem Dekodieren).
func bildEinlesen(ctx context.Context, rd io.Reader, erwartet int64, ein bildEingang) (raw []byte, frei func(), err error) {
	hoechstens := ein.hoechstens
	if erwartet > hoechstens {
		return nil, nil, ein.zuGross
	}
	var kopf bytes.Buffer
	cfg, _, err := image.DecodeConfig(io.TeeReader(io.LimitReader(rd, bildKopfHoechstens), &kopf))
	if err != nil {
		var zuViel *http.MaxBytesError
		switch {
		case errors.As(err, &zuViel):
			return nil, nil, ein.zuGross
		case kopf.Len() == 0:
			return nil, nil, ein.unlesbar
		}
		return nil, nil, &apiFehler{status: http.StatusUnsupportedMediaType, text: "nur JPEG, PNG oder GIF"}
	}
	if err := bildKopfPruefen(cfg, ein.grenzen); err != nil {
		return nil, nil, err
	}
	anteil := hoechstens
	if erwartet > 0 {
		anteil = erwartet
	}
	frei, err = bildBudget.nehmen(ctx, anteil, bildBudgetWarten)
	if err != nil {
		if errors.Is(err, errBudgetBelegt) {
			return nil, nil, &apiFehler{status: http.StatusServiceUnavailable,
				text: "Gerade werden viele Bilder verarbeitet. Bitte gleich noch einmal."}
		}
		return nil, nil, err
	}
	raw, err = netz.Lesen(io.MultiReader(&kopf, rd), hoechstens)
	if err != nil {
		frei()
		var zuViel *http.MaxBytesError
		if errors.Is(err, netz.ErrZuGross) || errors.As(err, &zuViel) {
			return nil, nil, ein.zuGross
		}
		return nil, nil, ein.unlesbar
	}
	return raw, frei, nil
}

// bildTeil sucht im Formular das Feld „bild" und gibt es zum Lesen
// zurück — ohne das Formular in den Speicher oder in temporäre Dateien zu
// legen. nil: kein solches Feld.
func bildTeil(r *http.Request) (io.Reader, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		teil, err := mr.NextPart()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, nil
			}
			return nil, err
		}
		if teil.FormName() == "bild" {
			return teil, nil
		}
	}
}

// istFormular: ein Rumpf als multipart/form-data.
func istFormular(r *http.Request) bool {
	art, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && strings.HasPrefix(art, "multipart/")
}
