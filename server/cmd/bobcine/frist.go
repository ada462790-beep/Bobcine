// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

// Frist für den Inhalt einer Anfrage an die Web-App. Die Schnittstelle hat
// ihre eigene (api/rumpf_frist.go); die Seiten daneben lesen nie einen
// Inhalt, aber net/http wartet nach der Antwort trotzdem auf ihn. Wer
// „Content-Length: 1000" ankündigt und nichts schickt, hielte seine
// Verbindung so beliebig lang offen — und belegte beim Vermittler Plätze.
//
// ReadTimeout des Servers taugt dafür nicht: Es gilt für die ganze
// Verbindung und bräche laufende Wiedergaben ab.
const (
	koerperFrist    = 30 * time.Second // für jede Anfrage mit Inhalt
	koerperTempo    = 16 << 10         // dazu eine Sekunde je so viele Bytes (langsames Mobilnetz)
	koerperOhneMass = 10 * time.Minute // Länge nicht angekündigt
)

// maxKopf: so gross dürfen die Kopfzeilen einer Anfrage werden (Vorgabe von
// net/http: 1 MB je Verbindung). Genug für die Cookies, die ein Browser für
// andere Dienste desselben NAS mitschickt.
const maxKopf = 64 << 10

// koerperMitFrist setzt die Lesefrist, solange der Inhalt einer Anfrage
// ankommt, und nimmt sie zurück, sobald er ganz da ist — danach darf die
// Antwort so lange dauern, wie sie will.
func koerperMitFrist(next http.Handler) http.Handler { return koerperMit(koerperFrist, next) }

func koerperMit(grund time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength == 0 || r.Body == nil || r.Body == http.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		frist := koerperOhneMass
		if r.ContentLength > 0 {
			frist = grund + time.Duration(r.ContentLength/koerperTempo)*time.Second
		}
		rc := http.NewResponseController(w)
		if rc.SetReadDeadline(time.Now().Add(frist)) == nil {
			r.Body = &koerper{ReadCloser: r.Body, rc: rc}
		}
		next.ServeHTTP(w, r)
	})
}

type koerper struct {
	io.ReadCloser
	rc     *http.ResponseController
	einmal sync.Once
}

func (k *koerper) Read(p []byte) (int, error) {
	n, err := k.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		k.einmal.Do(func() { _ = k.rc.SetReadDeadline(time.Time{}) })
	}
	return n, err
}
