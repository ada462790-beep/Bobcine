// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	"bobcine/internal/store"
)

// Das eigene Konto löschen.
//
// Wer ein Konto in der App anlegen kann (Einladung, Einrichtung), muss es
// dort auch wieder löschen können — so verlangt es der App Store
// (Richtlinie 5.1.1(v)), und es ist ohnehin richtig: Wer nicht mehr
// mitschauen will, soll nicht die Verwaltung bitten müssen.
//
//   - DELETE /api/v1/me {"code": "…"} oder {"bestaetigen": "LÖSCHEN"}
//   - POST /api/v1/me/loeschen mit demselben Rumpf. Android kennt nur
//     HttpURLConnection, und die schickt bei DELETE keinen Rumpf mit.
//
// Bestätigt wird mit PIN oder Passwort des eigenen Profils — mit demselben
// Zähler wie beim Anmelden (profilBremse), sonst gäbe es hier doppelt so
// viele Versuche am PIN. Ein Profil ohne Schutz bestätigt mit dem Wort
// „LÖSCHEN“: Ein Klick aus Versehen soll nie ein Konto kosten. Fehlt die
// Bestätigung, heisst der Code „loeschen_bestaetigen“ — nicht
// „bestaetigen“: darauf fragen die Oberflächen nach dem Verwaltungscode
// und schickten ihn im Kopf, den dieser Weg nicht liest.
//
// Nie der Besitzer: Sein Konto gehört zum Server (eine Übergabe gibt es
// nicht; wer aufhören will, entfernt den Server samt Datenordner). Nie
// die letzte Person mit Vollzugriff, nie ein Kinderprofil (das legt die
// Verwaltung an und entfernt es auch).
//
// Was geht, ist dasselbe wie beim Entfernen durch die Verwaltung
// (kontoLoeschen): Verlauf, Merkliste, Favoriten, Bewertungen, eigene
// Listen, Geräte und Anmeldungen, Verbindungen zu TMDb und Trakt, das
// Profilbild. Wünsche, denen sich niemand angeschlossen hat, gehen mit;
// hat sich jemand angeschlossen, bleibt der Wunsch für diese Person stehen
// — ohne die Notiz der Verwaltung an die bisherige. Was in fremden geteilten
// Listen liegt, bleibt dort (store.DeleteAccount).

// Die Wörter, mit denen ein Profil ohne PIN das Löschen bestätigt.
// „LOESCHEN“ gilt auch (nicht jede Tastatur hat ein Ö), „DELETE“ für die
// englische Oberfläche. Gross oder klein ist gleich.
var loeschWoerter = map[string]bool{"LÖSCHEN": true, "LOESCHEN": true, "DELETE": true}

const besitzerLoeschtNichtText = "Das Konto des Besitzers gehört zum Server und lässt sich nicht löschen. Wer Bobcine nicht mehr betreiben will, entfernt den Server samt Datenordner – damit ist alles weg."
const letzterVollzugriffText = "Du bist die letzte Person mit Vollzugriff. Gib zuerst jemand anderem Vollzugriff, dann lässt sich dein Konto löschen."
const kindLoeschtNichtText = "Ein Kinderprofil entfernt die Verwaltung."

// kontoLoeschen nimmt ein Konto mit allem, was ihm gehört, aus dem
// Haushalt. Gemeinsam für die Verwaltung und das eigene Konto.
func (s *Server) kontoLoeschen(ctx context.Context, id string) error {
	if err := s.st.DeleteAccount(ctx, id); err != nil {
		return err
	}
	_ = s.st.GastSetzen(ctx, id, false)
	// Offene Verwaltungen dieses Kontos sind zu.
	sperre.schliessen(id)
	// Das eigene Profilbild liegt als Datei neben der Datenbank.
	if err := os.Remove(s.avatarPfad(id)); err != nil && !errors.Is(err, os.ErrNotExist) && s.log != nil {
		s.log.Warn("Profilbild liess sich nicht löschen", "err", err)
	}
	// Vorbereitete Downloads: abbrechen, Dateien weg.
	s.dlKontoEntfernen(id)
	// Weg heisst weg: auch aus der WAL-Datei und den Sicherungen.
	s.privatesAusschreiben(id)
	// Was noch läuft, endet nach einer Weile (siehe spaeterBeenden).
	s.spaeterBeenden(id)
	return nil
}

// meinKontoLoeschen: DELETE /api/v1/me, POST /api/v1/me/loeschen → 204.
func (s *Server) meinKontoLoeschen(w http.ResponseWriter, r *http.Request) {
	acc := accountOf(r)
	var in struct {
		Code        string `json:"code"`
		Bestaetigen string `json:"bestaetigen"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if acc.IsOwner {
		failCode(w, http.StatusConflict, "besitzer", besitzerLoeschtNichtText)
		return
	}
	if acc.IsKid {
		failCode(w, http.StatusForbidden, "kinderprofil", kindLoeschtNichtText)
		return
	}
	if acc.Besitzerrechte() {
		letzte, err := s.letzterMitVollzugriff(r.Context(), acc.ID)
		if err != nil {
			failErr(w, err)
			return
		}
		if letzte {
			failCode(w, http.StatusConflict, "letzter_vollzugriff", letzterVollzugriffText)
			return
		}
	}

	if acc.LockKind == "" || acc.LockKind == "none" {
		if !loeschWoerter[strings.ToUpper(strings.TrimSpace(in.Bestaetigen))] {
			failCode(w, http.StatusPreconditionRequired, "loeschen_bestaetigen",
				"Bitte zur Bestätigung „LÖSCHEN“ eingeben.")
			return
		}
	} else {
		if in.Code == "" {
			failCode(w, http.StatusPreconditionRequired, "loeschen_bestaetigen", "bitte zur bestätigung pin oder passwort eingeben")
			return
		}
		// Derselbe Zähler wie beim Anmelden und beim Ändern der PIN.
		schluessel := s.profilBremse(r, acc.ID, "")
		grund, warte := s.bremse.versuchen(schluessel...)
		if grund == bremsNurZuHause {
			failCode(w, http.StatusForbidden, "nur_zu_hause_anmelden", nurZuHauseText)
			return
		}
		if grund != bremsFrei {
			fail(w, http.StatusTooManyRequests, wartetext(w, warte))
			return
		}
		err := s.st.CheckSecret(r.Context(), acc.ID, in.Code)
		s.bremse.beenden(err == nil, schluessel...)
		if err != nil {
			if errors.Is(err, store.ErrLocked) {
				s.st.Log(r.Context(), "warn", "konto", "Bestätigung für das Löschen eines Kontos fehlgeschlagen")
				if acc.LockKind == "password" {
					failCode(w, http.StatusForbidden, "falsch", "Das Passwort stimmt nicht.")
				} else {
					failCode(w, http.StatusForbidden, "falsch", "Die PIN stimmt nicht.")
				}
				return
			}
			failErr(w, err)
			return
		}
	}

	if err := s.kontoLoeschen(r.Context(), acc.ID); err != nil {
		failErr(w, err)
		return
	}
	// Ohne Namen, wie beim Entfernen durch die Verwaltung.
	s.st.Log(r.Context(), "info", "konto", "Ein Konto wurde von der Person selbst gelöscht")
	w.WriteHeader(http.StatusNoContent)
}

// letzterMitVollzugriff: ob ausser diesem Konto niemand mehr (aktiv) die
// Rechte des Besitzers hat. Der Besitzer zählt mit; solange es ihn gibt,
// ist niemand mit Vollzugriff der letzte.
func (s *Server) letzterMitVollzugriff(ctx context.Context, id string) (bool, error) {
	accs, err := s.st.Accounts(ctx)
	if err != nil {
		return false, err
	}
	for _, a := range accs {
		if a.ID != id && !a.Disabled && a.Besitzerrechte() {
			return false, nil
		}
	}
	return true, nil
}
