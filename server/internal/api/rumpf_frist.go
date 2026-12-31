// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Eine Frist für den Rumpf jeder Anfrage.
//
// Für die Kopfzeilen gilt eine Frist (main.go, ReadHeaderTimeout), für den
// Rumpf galt keine: Wer „Content-Length: 100" ankündigte und nichts
// schickte, hielt seine Verbindung und einen Platz im Server, solange er
// wollte — auch ohne Anmeldung (POST /unlock), und beim IMDb-Import samt
// der Sperre, die dort nur einen zugleich hineinlässt. Eine Frist für alles
// (ReadTimeout) geht nicht: Ergebnisse des Umwandlungs-Helfers laden lange.

import (
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	// rumpfFrist: so lange darf ein gewöhnlicher Rumpf (JSON, höchstens
	// 1 MB) insgesamt brauchen.
	rumpfFrist = 60 * time.Second
	// rumpfStille: Bei Dateien (Bilder, IMDb-Export, Ergebnisse des
	// Helfers) zählt nur, wie lange nichts mehr kommt.
	rumpfStille = 60 * time.Second
)

// rumpfDatei: Wege, auf denen eine Datei kommt.
func rumpfDatei(pfad string) bool {
	return strings.HasPrefix(pfad, "/api/v1/helfer/") || strings.HasSuffix(pfad, "/avatar") ||
		strings.HasSuffix(pfad, "/bild") || strings.Contains(pfad, "/artwork/") ||
		strings.HasSuffix(pfad, "/abgleich/imdb")
}

type rumpfMitFrist struct {
	io.ReadCloser
	rc *http.ResponseController
	// stille > 0: Jedes Stück verlängert die Frist.
	stille time.Duration
}

func (b *rumpfMitFrist) Read(p []byte) (int, error) {
	if b.stille > 0 {
		_ = b.rc.SetReadDeadline(time.Now().Add(b.stille))
	}
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		// Ganz gelesen: Ab hier horcht der Server nur noch, ob das Gerät
		// weggeht. Liefe die Frist weiter, bräche sie die Antwort ab.
		_ = b.rc.SetReadDeadline(time.Time{})
	}
	return n, err
}

// rumpfFristSetzen gibt r mit befristetem Rumpf zurück. Liest niemand ihn
// zu Ende, gilt die Frist auch für den Rest, den der Server nach der Antwort
// verwirft. Die nächste Anfrage der Verbindung setzt ihre eigene.
func rumpfFristSetzen(w http.ResponseWriter, r *http.Request) *http.Request {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return r
	}
	b := &rumpfMitFrist{ReadCloser: r.Body, rc: http.NewResponseController(w)}
	frist := rumpfFrist
	if rumpfDatei(r.URL.Path) {
		b.stille, frist = rumpfStille, rumpfStille
	}
	if b.rc.SetReadDeadline(time.Now().Add(frist)) != nil {
		return r // ohne Verbindung (im Voraus gerechnet, Tests)
	}
	r2 := *r
	r2.Body = b
	return &r2
}
