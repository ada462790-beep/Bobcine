// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
)

// BeweisKennung: unter diesem Namen fragt ein Gerät nach dem Beweis, dass
// eine Adresse wirklich zu seinem Server gehört (api/hallo_beweis.go) —
// die ersten 8 Byte von SHA-256 über den Prüfwert seines Tokens. Daraus
// lässt sich weder das Token noch der Prüfwert zurückrechnen.
func BeweisKennung(tokenHash []byte) [8]byte {
	sum := sha256.Sum256(tokenHash)
	var k [8]byte
	copy(k[:], sum[:8])
	return k
}

// TokenFuerBeweis sucht das Token zu einer BeweisKennung und gibt seinen
// Prüfwert zurück. Ohne eigene Spalte (TokenPruefwerte): Ein Haushalt hat
// Dutzende Geräte, nicht Tausende, und die Anfrage ist gebremst.
// Durchgesehen wird immer die ganze Liste — die Antwortzeit verrät nicht,
// ob und wo es einen Treffer gab.
func (s *Store) TokenFuerBeweis(ctx context.Context, kennung [8]byte) ([32]byte, bool, error) {
	var treffer [32]byte
	alle, err := s.TokenPruefwerte(ctx)
	if err != nil {
		return treffer, false, err
	}
	gefunden := 0
	for _, h := range alle {
		k := BeweisKennung(h[:])
		gleich := subtle.ConstantTimeCompare(k[:], kennung[:])
		// Ohne Verzweigung übernehmen: Bei einem Treffer der Prüfwert,
		// sonst bleibt, was da war.
		for i := range treffer {
			treffer[i] = byte(subtle.ConstantTimeSelect(gleich, int(h[i]), int(treffer[i])))
		}
		gefunden |= gleich
	}
	return treffer, gefunden == 1, nil
}
