// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"net/http"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"bobcine/internal/store"
)

// Viele Geräte eines Profils fragen im selben Augenblick nach einem
// Browser-Strom: Mehr als erlaubt laufen nie.
func TestBrowserStroemeGleichzeitig(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ohne FFmpeg nicht prüfbar")
	}
	h := newHarness(t)
	_, datei := h.film("Nordlicht", 1)
	f, _ := h.st.File(t.Context(), datei)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=640x480:rate=25:duration=120",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", f.Path).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v %s", err, out)
	}
	konto := h.idVon(h.gast("Ben", false, h.lib.ID))
	lim := store.DefaultLimits(false)
	lim.MaxStreams = 2
	if err := h.st.SetLimits(t.Context(), konto, lim); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var offen atomic.Int32
	los := make(chan struct{})
	var antworten []*http.Response
	var mu sync.Mutex
	for i := range 16 {
		tok, _ := h.st.IssueToken(t.Context(), konto, "Gerät "+strconv.Itoa(i), "browser")
		wg.Go(func() {
			req, _ := http.NewRequest("GET", h.srv.URL+"/api/v1/stream/"+datei+"/browser.mp4?codecs=h264&containers=mp4", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			<-los
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			mu.Lock()
			antworten = append(antworten, resp)
			mu.Unlock()
			if resp.StatusCode == http.StatusOK {
				offen.Add(1)
			}
		})
	}
	close(los)
	wg.Wait()
	laufen := h.live.CountFor(konto) // die Antworten liest noch niemand
	for _, r := range antworten {
		r.Body.Close()
	}
	if laufen > 2 || offen.Load() == 0 {
		t.Fatalf("%d Ströme laufen (%d begonnen), erlaubt sind 2", laufen, offen.Load())
	}
}
