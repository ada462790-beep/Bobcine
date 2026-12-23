// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package lokal

import (
	"encoding/json"
	"testing"
)

// FuzzNFOAus: NFO-Dateien liegen in den Medienordnern und können von
// überall stammen (mitgeladen, von einem anderen Programm geschrieben).
// Keine darf den Durchlauf abstürzen lassen, und was gelesen wird, muss
// sich wieder als JSON speichern lassen (so landet es in der Datenbank).
//
//	go test ./internal/lokal -run '^$' -fuzz FuzzNFOAus -fuzztime 30s
func FuzzNFOAus(f *testing.F) {
	for _, s := range []string{
		`<?xml version="1.0" encoding="UTF-8"?><movie><title>Matrix</title><year>1999</year>` +
			`<uniqueid type="imdb">tt0133093</uniqueid><actor><name>A</name><role>B</role></actor></movie>`,
		`<?xml version="1.0" encoding="ISO-8859-1"?><tvshow><title>F` + "\xfc" + `r</title></tvshow>`,
		`<episodedetails><season>1</season><episode>2</episode></episodedetails><episodedetails/>`,
		`https://www.imdb.com/title/tt0133093/`,
		`https://www.themoviedb.org/movie/603`,
		`<movie><ratings><rating name="imdb" max="10"><value>8.7</value><votes>1</votes></rating></ratings></movie>`,
		`<!DOCTYPE movie [<!ENTITY a "aaaa">]><movie><title>&a;&a;</title></movie>`,
		`<movie><runtime>99999999999999999999</runtime><year>-5</year></movie>`,
		`<movie><rating>NaN</rating><ratings><rating name="imdb"><value>+Inf</value></rating></ratings></movie>`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, daten []byte) {
		n, err := NFOAus(daten)
		if err != nil {
			return
		}
		if n == nil {
			t.Fatal("kein Fehler, aber auch keine NFO")
		}
		if _, err := json.Marshal(n); err != nil {
			t.Fatalf("NFO lässt sich nicht speichern: %v", err)
		}
	})
}
