// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Das Format der Lizenzschlüssel — dasselbe wie in
// server/internal/lizenz/lizenz.go (dort steht es ausführlich). Das
// Werkzeug ist ein eigenes Go-Modul ohne Abhängigkeiten, damit der spätere
// Shop-Dienst es ohne den Server bauen kann; darum steht das Format hier
// ein zweites Mal. Der Test TestGleichWieServer hält beide Seiten gleich
// (server/internal/lizenz/testdata/golden.txt).

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strings"
	"time"
)

const (
	praefix     = "BOBC-"
	fassung     = 1
	idLaenge    = 10
	kopfLaenge  = 21
	signDomaene = "BOBC1\x00"
	// Wie im Server (schluessel.go): offen bekannt, nur zum Testen.
	platzhalterSatz = "bobcine-lizenz-platzhalter: nur zum testen, nie zum verkaufen"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

type stufe int

const (
	plus stufe = 1
	pro  stufe = 2
)

func (s stufe) String() string {
	if s == pro {
		return "pro"
	}
	return "plus"
}

type lizenz struct {
	ID          string
	Stufe       stufe
	Ausgestellt time.Time
	GueltigBis  time.Time // Null = ohne Ablauf
	Server      string
}

func neueID() string {
	b := make([]byte, idLaenge)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b32.EncodeToString(b)
}

func gueltigeID(s string) bool {
	b, err := b32.DecodeString(s)
	return err == nil && len(b) == idLaenge
}

func platzhalter() ed25519.PrivateKey {
	seed := sha256.Sum256([]byte(platzhalterSatz))
	return ed25519.NewKeyFromSeed(seed[:])
}

func ausstellen(geheim ed25519.PrivateKey, l lizenz) (string, error) {
	if l.Stufe != plus && l.Stufe != pro {
		return "", errors.New("stufe muss plus oder pro sein")
	}
	id, err := b32.DecodeString(l.ID)
	if err != nil || len(id) != idLaenge {
		return "", errors.New("ungültige lizenz-id (16 zeichen base32)")
	}
	var srv []byte
	if l.Server != "" {
		srv, err = b32.DecodeString(l.Server)
		if err != nil || len(srv) != idLaenge {
			return "", errors.New("ungültige server-kennung (16 zeichen base32, bindestriche erlaubt)")
		}
	}
	if l.Ausgestellt.Unix() <= 0 || l.Ausgestellt.Unix() > 1<<32-1 {
		return "", errors.New("ungültiges ausstellungsdatum")
	}
	bis := int64(0)
	if !l.GueltigBis.IsZero() {
		bis = l.GueltigBis.Unix()
		if bis <= l.Ausgestellt.Unix() || bis > 1<<32-1 {
			return "", errors.New("ablauf muss nach dem ausstellen liegen")
		}
	}
	b := make([]byte, kopfLaenge, kopfLaenge+len(srv)+ed25519.SignatureSize)
	b[0] = fassung
	b[1] = byte(l.Stufe)
	copy(b[2:12], id)
	binary.BigEndian.PutUint32(b[12:16], uint32(l.Ausgestellt.Unix()))
	binary.BigEndian.PutUint32(b[16:20], uint32(bis))
	b[20] = byte(len(srv))
	b = append(b, srv...)
	sig := ed25519.Sign(geheim, append([]byte(signDomaene), b...))
	return praefix + b32.EncodeToString(append(b, sig...)), nil
}

func bereinigen(text string) string {
	t := strings.ToUpper(strings.TrimSpace(text))
	rest, ok := strings.CutPrefix(t, praefix)
	if !ok {
		if rest, ok = strings.CutPrefix(t, "BOBC"); !ok {
			return t
		}
	}
	return praefix + strings.NewReplacer("-", "", " ", "", "\n", "", "\r", "", "\t", "").Replace(rest)
}

func pruefen(oeff ed25519.PublicKey, text string) (lizenz, error) {
	rest, ok := strings.CutPrefix(bereinigen(text), praefix)
	if !ok {
		return lizenz{}, errors.New("kein bobcine-schlüssel")
	}
	roh, err := b32.DecodeString(rest)
	if err != nil || len(roh) < kopfLaenge+ed25519.SignatureSize {
		return lizenz{}, errors.New("schlüssel unvollständig")
	}
	if roh[0] != fassung {
		return lizenz{}, errors.New("unbekannte fassung")
	}
	n := int(roh[20])
	if (n != 0 && n != idLaenge) || len(roh) != kopfLaenge+n+ed25519.SignatureSize {
		return lizenz{}, errors.New("schlüssel unvollständig")
	}
	inhalt, sig := roh[:kopfLaenge+n], roh[kopfLaenge+n:]
	if !ed25519.Verify(oeff, append([]byte(signDomaene), inhalt...), sig) {
		return lizenz{}, errors.New("unterschrift passt nicht")
	}
	l := lizenz{
		ID:          b32.EncodeToString(inhalt[2:12]),
		Stufe:       stufe(inhalt[1]),
		Ausgestellt: time.Unix(int64(binary.BigEndian.Uint32(inhalt[12:16])), 0).UTC(),
	}
	if l.Stufe != plus && l.Stufe != pro {
		return lizenz{}, errors.New("unbekannte stufe")
	}
	if bis := binary.BigEndian.Uint32(inhalt[16:20]); bis != 0 {
		l.GueltigBis = time.Unix(int64(bis), 0).UTC()
	}
	if n > 0 {
		l.Server = b32.EncodeToString(inhalt[kopfLaenge:])
	}
	return l, nil
}
