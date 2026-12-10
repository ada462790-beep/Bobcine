// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import "testing"

// Ein Zustandswechsel ohne neue Notiz lässt eine Notiz der Verwaltung
// stehen; nur Bobcines „Ist jetzt in der Bibliothek" fällt weg, sobald der
// Wunsch nicht mehr erfüllt ist.
func TestWunschZustandBehaeltNotiz(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	acc, err := st.CreateAccount(ctx, NewAccount{Name: "A", LockKind: "pin", Secret: "1234", IsOwner: true})
	must(t, err)
	w, err := st.CreateWish(ctx, acc.ID, "Film", 2000)
	must(t, err)
	notiz := func() string {
		var n *string
		must(t, st.db.QueryRow(`SELECT note FROM wish WHERE id = ?`, w.ID).Scan(&n))
		if n == nil {
			return ""
		}
		return *n
	}
	must(t, st.SetWishState(ctx, w.ID, "declined", "Haben wir auf DVD"))
	must(t, st.SetWishState(ctx, w.ID, "open", ""))
	if n := notiz(); n != "Haben wir auf DVD" {
		t.Errorf("Notiz weg: %q", n)
	}
	must(t, st.SetWishState(ctx, w.ID, "done", WunschNotizErfuellt))
	must(t, st.SetWishState(ctx, w.ID, "open", ""))
	if n := notiz(); n != "" {
		t.Errorf("„erfüllt“ steht noch an einem offenen Wunsch: %q", n)
	}
}
