// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"bobcine/internal/store"
)

// allePlaetzeBelegen belegt alle Plätze für Untertitel, bis der Test endet
// oder frei aufgerufen wird.
func allePlaetzeBelegen(t *testing.T) (frei func()) {
	t.Helper()
	var freigaben []func()
	for range untertitelGleichzeitig {
		f, err := untertitelPlatz(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		freigaben = append(freigaben, f)
	}
	frei = func() {
		for _, f := range freigaben {
			f()
		}
	}
	t.Cleanup(frei)
	return frei
}

// Nie mehr als untertitelGleichzeitig Läufe zugleich; wer wartet und
// aufgibt, bekommt keinen Platz.
func TestUntertitelPlaetzeBegrenzt(t *testing.T) {
	frei := allePlaetzeBelegen(t)
	ctx, ab := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer ab()
	if f, err := untertitelPlatz(ctx); err == nil {
		f()
		t.Fatal("Platz über der Grenze bekommen")
	}
	frei()
	f, err := untertitelPlatz(t.Context())
	if err != nil {
		t.Fatalf("nach dem Freigeben kein Platz: %v", err)
	}
	f()
	f() // zweimal freigeben schadet nicht
	if n := len(untertitelPlaetze); n != 0 {
		t.Fatalf("%d Plätze noch belegt", n)
	}
}

// Dieselbe Spur wird für mehrere Wartende nur einmal gewandelt, und der
// Lauf hört auf, sobald der letzte Wartende geht.
func TestVttEinmalTeiltUndBrichtAb(t *testing.T) {
	e := &vttEinmal{laufend: map[string]*vttLauf{}}

	// Geteilt: zwei Wartende, ein Lauf.
	var laeufe atomic.Int32
	los := make(chan struct{})
	ergebnis := make(chan error, 2)
	for range 2 {
		go func() {
			b, err := e.tun(t.Context(), "a", func(context.Context) ([]byte, error) {
				laeufe.Add(1)
				<-los
				return []byte("WEBVTT"), nil
			})
			if err == nil && string(b) != "WEBVTT" {
				err = fmt.Errorf("inhalt %q", b)
			}
			ergebnis <- err
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(los)
	for range 2 {
		if err := <-ergebnis; err != nil {
			t.Fatal(err)
		}
	}
	if n := laeufe.Load(); n != 1 {
		t.Fatalf("%d Läufe statt einem", n)
	}

	// Verwaist: Beide Wartenden gehen, der Lauf wird abgebrochen.
	abgebrochen := make(chan struct{})
	ctx1, ab1 := context.WithCancel(t.Context())
	ctx2, ab2 := context.WithCancel(t.Context())
	erzeugen := func(ctx context.Context) ([]byte, error) {
		<-ctx.Done()
		close(abgebrochen)
		return nil, ctx.Err()
	}
	fertig := make(chan struct{}, 2)
	go func() { _, _ = e.tun(ctx1, "b", erzeugen); fertig <- struct{}{} }()
	time.Sleep(20 * time.Millisecond)
	go func() { _, _ = e.tun(ctx2, "b", erzeugen); fertig <- struct{}{} }()
	time.Sleep(20 * time.Millisecond)
	ab1()
	<-fertig
	select {
	case <-abgebrochen:
		t.Fatal("abgebrochen, obwohl noch jemand wartet")
	case <-time.After(50 * time.Millisecond):
	}
	ab2()
	<-fertig
	select {
	case <-abgebrochen:
	case <-time.After(2 * time.Second):
		t.Fatal("Lauf ohne Wartende läuft weiter")
	}
}

// Ein Auftrag, nach dem niemand mehr fragt, gibt auf — auch wenn er noch
// auf einen Platz wartet — und bleibt nicht als Fehler stehen.
func TestVttAuftragVerwaistHoertAuf(t *testing.T) {
	h := newHarness(t)
	_, fileID := h.film("Leerlauf", 1)
	if err := h.st.SpurenSetzen(t.Context(), fileID, []store.Track{
		{Index: 2, Kind: "subtitle", Codec: "subrip", Language: "de"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	f, err := h.st.File(t.Context(), fileID)
	if err != nil {
		t.Fatal(err)
	}
	altLeer, altPruef := vttLeerlauf, vttLeerlaufPruefen
	vttLeerlauf, vttLeerlaufPruefen = 50*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { vttLeerlauf, vttLeerlaufPruefen = altLeer, altPruef })
	allePlaetzeBelegen(t)

	a := h.api.vttAuftragFuer(f, false)
	select {
	case <-a.fertig:
	case <-time.After(3 * time.Second):
		t.Fatal("verwaister Auftrag wartet weiter")
	}
	if !errors.Is(a.err, context.Canceled) {
		t.Fatalf("Fehler: %v", a.err)
	}
	// Gleich vergessen: Die nächste Anfrage beginnt frisch.
	deadline := time.Now().Add(2 * time.Second)
	for {
		vttAuftraegeMu.Lock()
		_, da := vttAuftraege[fileID]
		vttAuftraegeMu.Unlock()
		if !da {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("abgebrochener Auftrag bleibt stehen")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Eine „Film.en.ass", in der ein DASH-Manifest steht, liest FFmpeg nur als
// ASS — es holt nichts aus dem Heimnetz.
func TestUntertitelDateiMitDashManifest(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ohne FFmpeg nicht prüfbar")
	}
	var abrufe atomic.Int32
	heimnetz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		abrufe.Add(1)
		http.NotFound(w, r)
	}))
	defer heimnetz.Close()

	h := newHarness(t)
	_, fileID := h.film("Manifest", 1)
	mpd := `<?xml version="1.0" encoding="UTF-8"?>
<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static" mediaPresentationDuration="PT10S"
     minBufferTime="PT1S" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011">
 <Period><AdaptationSet mimeType="video/mp4">
  <Representation id="1" bandwidth="1000" codecs="avc1.42c01e" width="320" height="240">
   <BaseURL>` + heimnetz.URL + `/x.mp4</BaseURL>
  </Representation>
 </AdaptationSet></Period>
</MPD>
`
	if err := os.WriteFile(filepath.Join(h.root, "Manifest.en.ass"), []byte(mpd), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, body := h.do("GET", "/api/v1/stream/"+fileID+"/subtitles/1000.vtt", "", h.tok)
	if n := abrufe.Load(); n > 0 {
		t.Fatalf("FFmpeg hat %d-mal im Heimnetz geholt (%d %s)", n, resp.StatusCode, body)
	}
	if resp.StatusCode == http.StatusOK && len(body) > len("WEBVTT\n\n") {
		t.Fatalf("Manifest als Untertitel ausgeliefert: %s", body)
	}
}
