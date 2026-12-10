// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
	"time"
)

// Ein Kopf, der zu viele Punkte behauptet, wird abgewiesen, bevor der Rest
// des Rumpfs da ist — der Server wartet nicht auf die 16 MB dahinter.
func TestProfilbildKopfVorDemRest(t *testing.T) {
	h := newHarness(t)
	fuellung := make([]byte, 300<<10)
	for _, formular := range []bool{false, true} {
		pr, pw := io.Pipe()
		art := "image/png"
		mw := multipart.NewWriter(pw)
		if formular {
			art = mw.FormDataContentType()
		}
		go func() {
			if formular {
				fw, _ := mw.CreateFormFile("bild", "gross.png")
				_, _ = fw.Write(pngKopf(5000, 3000))
				_, _ = fw.Write(fuellung)
			} else {
				_, _ = pw.Write(pngKopf(5000, 3000))
				_, _ = pw.Write(fuellung)
			}
			// Der Rest kommt nie: Erst wenn der Server antwortet, geht die
			// Leitung zu. (Die Füllung braucht nur der Test: Der Client
			// puffert, und net/http liest nach der Antwort noch bis
			// 256 KB weg, bevor es sie abschickt.)
		}()
		req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/me/avatar", pr)
		req.Header.Set("Authorization", "Bearer "+h.tok)
		req.Header.Set("Content-Type", art)
		fertig := make(chan int, 1)
		go func() {
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				fertig <- -1
				return
			}
			resp.Body.Close()
			fertig <- resp.StatusCode
		}()
		select {
		case code := <-fertig:
			if code != http.StatusRequestEntityTooLarge {
				t.Errorf("formular=%v: %d, erwartet 413", formular, code)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("formular=%v: Server wartet auf den ganzen Rumpf", formular)
		}
		_ = pw.Close()
	}
}

// Was kein Bild ist, wird am Kopf erkannt (415) — auch als Formular.
func TestProfilbildKeinBild(t *testing.T) {
	h := newHarness(t)
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, _ := mw.CreateFormFile("bild", "film.mkv")
	_, _ = fw.Write(bytes.Repeat([]byte("kein bild "), 10000))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/me/avatar", &b)
	req.Header.Set("Authorization", "Bearer "+h.tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("kein Bild: %d, erwartet 415", resp.StatusCode)
	}
}

// Ist das Budget für hochgeladene Bilder aufgebraucht, wartet eine Anfrage
// nur kurz und bekommt 503; danach geht es wieder.
func TestBildBudget(t *testing.T) {
	altBudget, altWarten := bildBudget, bildBudgetWarten
	bildBudget = &byteBudget{frei: 1 << 20, gesamt: 1 << 20, wecker: make(chan struct{})}
	bildBudgetWarten = 50 * time.Millisecond
	t.Cleanup(func() { bildBudget, bildBudgetWarten = altBudget, altWarten })

	h := newHarness(t)
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 300, 300)))
	hochladen := func() int {
		req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/me/avatar", bytes.NewReader(buf.Bytes()))
		req.Header.Set("Authorization", "Bearer "+h.tok)
		req.Header.Set("Content-Type", "image/png")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	belegt, err := bildBudget.nehmen(t.Context(), 1<<20, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if code := hochladen(); code != http.StatusServiceUnavailable {
		t.Fatalf("Budget belegt: %d, erwartet 503", code)
	}
	belegt()
	belegt() // zweimal zurückgeben schadet nicht
	if code := hochladen(); code != http.StatusOK {
		t.Fatalf("Budget frei: %d, erwartet 200", code)
	}
	// Nach der Anfrage ist alles zurückgegeben.
	bildBudget.mu.Lock()
	frei := bildBudget.frei
	bildBudget.mu.Unlock()
	if frei != 1<<20 {
		t.Fatalf("nach dem Hochladen %d Bytes frei, erwartet %d", frei, 1<<20)
	}
}
