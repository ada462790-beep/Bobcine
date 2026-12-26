// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Die kleine Verwaltung am Handy (Wunsch des Besitzers, v0.1.71).
//
// Die ganze Verwaltung bleibt am Computer. Die Handy-Apps kommen nur an
// die Wege unten: nachsehen, wie es dem Server geht, die Mediathek prüfen,
// aktualisieren, das Protokoll lesen, Wünsche beantworten. Nichts davon
// löscht etwas oder ändert Konten, Rechte, Ordner oder Schlüssel. Was hier
// nicht steht, bleibt zu — auch jeder Weg, der später dazukommt. Tablets
// und Fernseher kommen gar nicht hinein.
//
// Weil ein Handy eher liegen bleibt als ein Computer, geht dort nichts
// ohne Code: Hat die Person keine eigene Verwaltungssperre, gilt die PIN
// oder das Passwort ihres Profils. Und die Antworten nennen dort keine
// Pfade auf dem Server.

import (
	"net/http"
	"regexp"
	"strings"

	"bobcine/internal/store"
)

// kleineVerwaltung: die Wege fürs Handy, Methode und Muster genau so, wie
// sie in api.go eingetragen sind (r.Pattern). Ob ein Weg nur dem Besitzer
// gehört, entscheidet weiterhin requireOwner.
var kleineVerwaltung = map[string]bool{
	"GET /api/v1/admin/overview":             true,
	"GET /api/v1/admin/libraries":            true,
	"POST /api/v1/admin/libraries/{id}/scan": true,
	"GET /api/v1/admin/log":                  true,
	"GET /api/v1/admin/wishes":               true,
	"PUT /api/v1/admin/wishes/{id}":          true,
	"GET /api/v1/admin/update":               true,
	"POST /api/v1/admin/update/check":        true,
	"POST /api/v1/admin/update/run":          true,
	"POST /api/v1/admin/update/container":    true,
}

func istHandy(d *store.Device) bool {
	return d != nil && strings.EqualFold(strings.TrimSpace(d.Kind), "phone")
}

// sperreArt: womit die Verwaltung auf diesem Gerät aufgeht („none" = ohne
// Code offen; das gibt es nur am Computer).
func sperreArt(a *store.Account, handy bool) string {
	if a.AdminLock != "" && a.AdminLock != "none" {
		return a.AdminLock
	}
	if handy && a.LockKind != "" {
		return a.LockKind
	}
	return "none"
}

// sperrWeg: Stand der Sperre, Entsperren und Sperren laufen über
// requireAuth, weil sie gesperrt erreichbar sein müssen. Auf Tablet und
// Fernseher gibt es nichts zu entsperren — also auch keinen Ort, an dem
// sich der Code raten liesse.
func (s *Server) sperrWeg(h http.HandlerFunc) http.Handler {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if d := deviceOf(r); d != nil && !verwaltungsGeraet(d.Kind) && !istHandy(d) {
			nurDesktop(w)
			return
		}
		h(w, r)
	})
}

// pfadImText: ein Pfad auf dem Server (/volume1/…, C:\…, \\nas\…), am
// Anfang eines Worts. Er reicht bis zum Anführungszeichen, „: " oder
// Zeilenende, damit Namen mit Leerzeichen ganz verschwinden.
var pfadImText = regexp.MustCompile(`(^|[\s"'„“«(=])(?:[A-Za-z]:[\\/]|\\\\|/)[^\s"'„“»…][^"'„“»\n]*?(: |["'„“»\n]|$)`)

// ohnePfade nimmt Pfade aus einem Text der Verwaltung, fürs Handy.
func ohnePfade(text string) string {
	return pfadImText.ReplaceAllString(text, "${1}…${2}")
}

// fuersHandy: fällt der Text fürs Handy aus, dann ohne Pfade.
func fuersHandy(r *http.Request, text string) string {
	if istHandy(deviceOf(r)) {
		return ohnePfade(text)
	}
	return text
}
