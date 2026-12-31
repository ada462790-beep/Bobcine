// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package meta

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"bobcine/internal/store"
)

func TestFehlerSammlerEinzahl(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	f := fehlerSammler{}
	for name, n := range map[string]int{"einmal": 1, "zweimal": 2, "dreimal": 3} {
		for range n {
			f.erstesMal(errors.New(name))
		}
	}
	f.zusammenfassen(t.Context(), st)
	zeilen, err := st.RecentLog(t.Context(), "", 10)
	if err != nil {
		t.Fatal(err)
	}
	var texte []string
	for _, z := range zeilen {
		texte = append(texte, z.Message)
	}
	slices.Sort(texte)
	if !slices.Equal(texte, []string{"1 weiterer Titel: zweimal", "2 weitere Titel: dreimal"}) {
		t.Fatalf("%q", texte)
	}
}
