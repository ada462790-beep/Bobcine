// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package lizenz

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"strings"
)

// Der öffentliche Schlüssel, gegen den der Server Lizenzen prüft.
//
// Woher er kommt, in dieser Reihenfolge:
//
//  1. Build-Variable: go build -ldflags "-X bobcine/internal/lizenz.Schluessel=<Base64>"
//  2. die Datei oeffentlicher_schluessel.txt neben dieser (eingebaut)
//
// Bewusst nicht aus der Umgebung oder einer Datei zur Laufzeit: Sonst
// könnte jeder seinem Server einen eigenen Schlüssel unterschieben und sich
// selbst Lizenzen ausstellen.
//
// In der Datei steht zunächst der Platzhalter: ein Schlüsselpaar, das sich
// aus einem öffentlich bekannten Satz ableitet (Platzhalter()). Damit kann
// jeder Lizenzen ausstellen — gut für Tests, nichts für den Verkauf. Vor
// dem Einschalten der Paywall gehört ein echter Schlüssel hinein:
//
//	cd tools/lizenz && go run . schluessel   → Paar erzeugen (README.md, „Bobcine Plus und Pro“)
//
// Der Server meldet beim Start und in der Verwaltung, wenn er noch den
// Platzhalter benutzt.
var Schluessel string

//go:embed oeffentlicher_schluessel.txt
var eingebaut string

// platzhalterSatz: Aus diesem Satz entsteht das Platzhalter-Paar. Er
// steht hier offen — genau darum taugt das Paar nur zum Testen.
const platzhalterSatz = "bobcine-lizenz-platzhalter: nur zum testen, nie zum verkaufen"

// Platzhalter gibt das Test-Schlüsselpaar. Das Werkzeug stellt damit mit
// „-platzhalter" Lizenzen für Tests aus.
func Platzhalter() (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := sha256.Sum256([]byte(platzhalterSatz))
	geheim := ed25519.NewKeyFromSeed(seed[:])
	return geheim.Public().(ed25519.PublicKey), geheim
}

// SchluesselLesen liest einen öffentlichen Schlüssel als Base64 (32 Byte).
func SchluesselLesen(text string) (ed25519.PublicKey, error) {
	var zeilen []string
	for _, z := range strings.Split(text, "\n") {
		z = strings.TrimSpace(z)
		if z == "" || strings.HasPrefix(z, "#") {
			continue
		}
		zeilen = append(zeilen, z)
	}
	if len(zeilen) != 1 {
		return nil, errors.New("lizenz: genau eine zeile mit dem schlüssel erwartet")
	}
	b, err := base64.StdEncoding.DecodeString(zeilen[0])
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("lizenz: öffentlicher schlüssel ungültig (32 byte base64 erwartet)")
	}
	return ed25519.PublicKey(b), nil
}

// Oeffentlich gibt den eingebauten Schlüssel und ob es der Platzhalter ist.
func Oeffentlich() (oeff ed25519.PublicKey, platzhalter bool, err error) {
	quelle := eingebaut
	if strings.TrimSpace(Schluessel) != "" {
		quelle = Schluessel
	}
	oeff, err = SchluesselLesen(quelle)
	if err != nil {
		return nil, false, err
	}
	p, _ := Platzhalter()
	return oeff, bytes.Equal(oeff, p), nil
}
