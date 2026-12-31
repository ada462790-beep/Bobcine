// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Fremde Kennungen auf jedem Weg: Wer die Kennung einer fremden Liste,
// eines fremden Wunschs, Downloads, Geräts oder eines gesperrten Films
// kennt (geraten, aus einem alten Stand, von einem anderen Gerät), erfährt
// damit nichts und ändert nichts.

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"bobcine/internal/store"
	"bobcine/internal/stream"
)

func TestFremdeKennungenAufJedemWeg(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	offen, _ := h.film("Offener Film", 1)
	geheim, geheimDatei := h.film("Geheimfilm", 1)
	null, achtzehn := 0, 18
	for id, alter := range map[string]*int{offen: &null, geheim: &achtzehn} {
		it, err := h.st.Item(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		it.AgeYears = alter
		if err := h.st.UpsertItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	andere, err := h.st.CreateLibrary(ctx, "Andere", "movie", t.TempDir(), "de")
	if err != nil {
		t.Fatal(err)
	}

	// Lea hat von allem etwas.
	lea := h.gast("Lea", false, h.lib.ID)
	leaID := h.idVon(lea)
	lies := func(method, pfad, rumpf, tok string, ziel any) {
		t.Helper()
		resp, raw := h.do(method, pfad, rumpf, tok)
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s %s: %d %s", method, pfad, resp.StatusCode, raw)
		}
		if ziel != nil {
			if err := json.Unmarshal(raw, ziel); err != nil {
				t.Fatalf("%s %s: %v %s", method, pfad, err, raw)
			}
		}
	}
	var liste, wunsch struct{ ID string }
	lies("POST", "/api/v1/playlists", `{"name":"Geheimliste"}`, lea, &liste)
	lies("POST", "/api/v1/playlists/"+liste.ID+"/items", `{"itemId":"`+geheim+`"}`, lea, nil)
	lies("POST", "/api/v1/wishes", `{"title":"Geheimwunsch","year":1999}`, lea, &wunsch)
	lies("POST", "/api/v1/items/"+geheim+"/progress", `{"positionMs":600000,"durationMs":5400000}`, lea, nil)
	lies("PUT", "/api/v1/items/"+geheim+"/rating", `{"rating":9}`, lea, nil)
	lies("PUT", "/api/v1/watchlist/"+geheim, "", lea, nil)
	lies("PUT", "/api/v1/favorites/"+geheim, "", lea, nil)
	// Ein fertig vorbereiteter Download und eine laufende Wiedergabe.
	h.api.dlv().mu.Lock()
	h.api.dlv().nach["dfremd"] = &dlAuftrag{ID: "dfremd", Konto: leaID, FileID: geheimDatei, ItemID: geheim,
		Stufe: dlStufen[0], Container: "mp4", zustand: dlWartet, geschaetzt: 1}
	h.api.dlv().mu.Unlock()
	sitzung := h.live.Start(&stream.Session{AccountID: leaID, DeviceName: "TV", FileID: geheimDatei})
	var geraete []struct{ ID string }
	lies("GET", "/api/v1/me/devices", "", lea, &geraete)
	if len(geraete) == 0 || geraete[0].ID == "" {
		t.Fatalf("Geräte: %+v", geraete)
	}

	// Was Lea sieht — vorher und nachher gleich.
	stand := func() string {
		t.Helper()
		var b strings.Builder
		for _, p := range []string{"/playlists", "/playlists/" + liste.ID, "/wishes", "/downloads", "/me/devices",
			"/me/playbacks", "/items/" + geheim, "/me"} {
			resp, raw := h.do("GET", "/api/v1"+p, "", lea)
			if resp.StatusCode != 200 {
				t.Fatalf("Lea, %s: %d %s", p, resp.StatusCode, raw)
			}
			b.WriteString(p + " " + string(raw) + "\n")
		}
		return b.String()
	}
	vorher := stand()
	if n := strings.Count(vorher, "Geheim"); n < 5 {
		t.Fatalf("der Test prüft nichts: %s", vorher)
	}

	kennungen := []string{liste.ID, wunsch.ID, "dfremd", sitzung.ID, geraete[0].ID, leaID, geheim, geheimDatei, h.lib.ID}
	// Kind: darf die Bibliothek sehen, den Film ab 18 aber nicht. Gast: nur
	// eine andere Bibliothek.
	angreifer := map[string]string{"Kind": h.idVon(h.gast("Kira", true, h.lib.ID)),
		"Gast": h.idVon(h.gast("Gast", false, andere.ID))}
	if err := h.st.GastSetzen(ctx, angreifer["Gast"], true); err != nil {
		t.Fatal(err)
	}
	for wer, konto := range angreifer {
		lim, _ := store.KinderGrenzen(6)
		if wer == "Gast" {
			lim = store.DefaultLimits(false)
		}
		lim.AllowDownload = true
		if err := h.st.SetLimits(ctx, konto, lim); err != nil {
			t.Fatal(err)
		}
		for weg, schutz := range alleWege(t) {
			if schutz != "profil" || weg == "DELETE /api/v1/me" || weg == "POST /api/v1/me/loeschen" {
				continue
			}
			methode, muster, _ := strings.Cut(weg, " ")
			ruempfe := []string{""}
			if methode != "GET" && methode != "HEAD" {
				ruempfe = append(ruempfe, `{"itemId":"`+geheim+`"}`, `{"itemIds":["`+geheim+`"]}`,
					`{"fileId":"`+geheimDatei+`","stufe":"720p"}`, `{"positionMs":1000,"durationMs":9000}`,
					`{"rating":1}`, `{"name":"Übernommen"}`)
			}
			for _, k := range kennungen {
				pfad := platzhalterImWeg.ReplaceAllString(muster, k)
				for _, rumpf := range ruempfe {
					tok, err := h.st.IssueToken(ctx, konto, "Gerät", "browser")
					if err != nil {
						t.Fatal(err)
					}
					resp, raw := h.do(methode, pfad, rumpf, tok)
					if strings.Contains(string(raw), "Geheim") {
						t.Errorf("%s: %s %s %s verrät: %d %s", wer, methode, pfad, rumpf, resp.StatusCode, raw)
					}
					if resp.StatusCode >= 500 && resp.StatusCode != http.StatusServiceUnavailable {
						t.Errorf("%s: %s %s %s: %d %s", wer, methode, pfad, rumpf, resp.StatusCode, raw)
					}
					if strings.Contains(muster, "{") && resp.StatusCode == http.StatusOK && len(raw) > 2 &&
						(k == geheim || k == geheimDatei) && !strings.Contains(muster, "{dienst}") && !strings.Contains(muster, "{name}") {
						t.Errorf("%s: %s %s %s antwortet mit 200: %.200s", wer, methode, pfad, rumpf, raw)
					}
				}
				if !strings.Contains(muster, "{") {
					break
				}
			}
		}
	}
	if nachher := stand(); nachher != vorher {
		t.Errorf("Leas Stand hat sich geändert:\nvorher  %s\nnachher %s", vorher, nachher)
	}
}
