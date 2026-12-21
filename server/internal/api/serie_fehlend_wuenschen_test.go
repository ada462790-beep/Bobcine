// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"encoding/json"
	"strings"
	"testing"

	"bobcine/internal/store"
)

// fehlendeFolgenWuensche: je fehlender Folge (Staffel → Folge) der Wunsch,
// den die Seite der Serie nennt.
func (h *harness) fehlendeFolgenWuensche(tok, serie string) map[[2]int]*store.WunschStand {
	h.t.Helper()
	_, raw := h.do("GET", "/api/v1/items/"+serie, "", tok)
	var s struct {
		FehlendeFolgen []struct {
			Staffel int `json:"staffel"`
			Folgen  []struct {
				Nr     int                `json:"nr"`
				Wunsch *store.WunschStand `json:"wunsch"`
			} `json:"folgen"`
		} `json:"fehlendeFolgen"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		h.t.Fatalf("%v: %s", err, raw)
	}
	out := map[[2]int]*store.WunschStand{}
	for _, ff := range s.FehlendeFolgen {
		for _, f := range ff.Folgen {
			out[[2]int{ff.Staffel, f.Nr}] = f.Wunsch
		}
	}
	return out
}

// Eine Folge wünschen: ein eigener Wunsch je Folge mit der Kennung
// „series:500:s1e3", wer ihn noch einmal wünscht, schliesst sich an; eine
// vorhandene Folge ist „schon da"; folge ohne Staffel ist ein Fehler. Die
// Seite der Serie nennt den Wunsch an der Folge. Erfüllt ist er, sobald
// genau diese Folge da ist.
func TestFolgeWuenschenUndErfuellen(t *testing.T) {
	h, _ := mitSerienTMDb(t)
	serie := h.stick()
	h.serieLesen(h.tok, serie)
	lea := h.gast("Lea", false, h.lib.ID)
	noa := h.gast("Noa", false, h.lib.ID)

	resp, raw := h.do("POST", "/api/v1/wishes", `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":3}`, lea)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"staffel":1`) || !strings.Contains(string(raw), `"folge":3`) {
		t.Fatalf("Folge 3: %d %s", resp.StatusCode, raw)
	}
	var a wunschZeile
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if a.State != "open" || a.TMDbID != "500" {
		t.Errorf("Folge 3: %+v", a)
	}
	code, b := h.wuenschen(noa, `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":3}`)
	if code != 200 || b.ID != a.ID || !b.Dabei {
		t.Errorf("anschliessen: %d %+v", code, b)
	}
	code, c := h.wuenschen(noa, `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":4}`)
	if code != 200 || c.ID == a.ID {
		t.Errorf("Folge 4 ist ein eigener Wunsch: %d %+v", code, c)
	}
	kennungen, err := h.st.WunschKennungen(t.Context())
	if err != nil || !kennungen["series:500:s1e3"] || !kennungen["series:500:s1e4"] || kennungen["series:500:s1"] {
		t.Errorf("Kennungen: %v %v", kennungen, err)
	}
	// Folge 1 ist da.
	if resp, raw := h.do("POST", "/api/v1/wishes", `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":1}`, lea); resp.StatusCode != 409 ||
		!strings.Contains(string(raw), "schon_da") || !strings.Contains(string(raw), `"folge":1`) || !strings.Contains(string(raw), "S01E01") {
		t.Errorf("Folge 1 schon da: %d %s", resp.StatusCode, raw)
	}
	// Eine Folge ohne Staffel (oder ohne Serie) geht nicht.
	for _, body := range []string{
		`{"title":"Stick","art":"series","tmdbId":"500","folge":3}`,
		`{"title":"Stick","art":"movie","tmdbId":"500","staffel":1,"folge":3}`,
		`{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":-2}`,
	} {
		if resp, raw := h.do("POST", "/api/v1/wishes", body, lea); resp.StatusCode != 400 || !strings.Contains(string(raw), "folge_ohne_staffel") {
			t.Errorf("%s: %d %s", body, resp.StatusCode, raw)
		}
	}

	// Die Seite der Serie nennt den eigenen Wunsch je Folge.
	ws := h.fehlendeFolgenWuensche(lea, serie)
	if w := ws[[2]int{1, 3}]; w == nil || w.ID != a.ID {
		t.Errorf("Folge 3 für Lea: %+v", ws)
	}
	if ws[[2]int{1, 4}] != nil || ws[[2]int{1, 5}] != nil {
		t.Errorf("Folge 4 und 5 hat Lea nicht gewünscht: %+v", ws)
	}
	if w := h.fehlendeFolgenWuensche(noa, serie)[[2]int{1, 4}]; w == nil || w.ID != c.ID {
		t.Errorf("Folge 4 für Noa: %+v", w)
	}

	// Ein Durchlauf ohne die Folge erfüllt nichts.
	if n, err := h.st.WuenscheErfuellenFuer(t.Context(), h.api.wunschSicht); err != nil || n != 0 {
		t.Fatalf("zu früh erfüllt: %d %v", n, err)
	}
	// Folge 3 kommt dazu: Ihr Wunsch ist erfüllt, Folge 4 bleibt offen.
	h.stickFolge(serie, 1, 3)
	if n, err := h.st.WuenscheErfuellenFuer(t.Context(), h.api.wunschSicht); err != nil || n != 1 {
		t.Fatalf("erfüllt: %d %v", n, err)
	}
	stand := map[string]wunschZeile{}
	for _, w := range h.wuensche(noa) {
		stand[w.ID] = w
	}
	if w := stand[a.ID]; w.State != "done" || w.ItemID != serie {
		t.Errorf("Folge 3 erfüllt, mit der Serie: %+v", w)
	}
	if w := stand[c.ID]; w.State != "open" {
		t.Errorf("Folge 4 bleibt offen: %+v", w)
	}
	// Die Verwaltung sieht die Folge.
	_, raw = h.do("GET", "/api/v1/admin/wishes", "", h.tok)
	if !strings.Contains(string(raw), `"folge":4`) {
		t.Errorf("Verwaltung sieht die Folge nicht: %s", raw)
	}
}

// Ein offener Wunsch für die ganze Staffel deckt ihre Folgen: Wer danach
// eine Folge daraus wünscht, schliesst sich dem der Staffel an, und die
// Seite der Serie nennt die Folgen als gewünscht.
func TestStaffelWunschDecktFolgen(t *testing.T) {
	h, _ := mitSerienTMDb(t)
	serie := h.stick()
	h.serieLesen(h.tok, serie)
	lea := h.gast("Lea", false, h.lib.ID)
	noa := h.gast("Noa", false, h.lib.ID)
	leaID := h.idVon(lea)
	// Ein Wunsch für die ganze Staffel 1 (von früher, als sie noch fehlte).
	st, err := h.st.WunschAnlegen(t.Context(), leaID, store.WunschDaten{Titel: "Stick", Art: "series", TMDbID: "500", Staffel: 1})
	if err != nil {
		t.Fatal(err)
	}
	code, w := h.wuenschen(lea, `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":3}`)
	if code != 200 || w.ID != st.ID {
		t.Errorf("Folge 3 gehört zum Wunsch der Staffel: %d %+v", code, w)
	}
	code, w = h.wuenschen(noa, `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":4}`)
	if code != 200 || w.ID != st.ID || !w.Dabei {
		t.Errorf("Noa schliesst sich der Staffel an: %d %+v", code, w)
	}
	ws := h.fehlendeFolgenWuensche(lea, serie)
	for _, nr := range []int{3, 4, 5} {
		if x := ws[[2]int{1, nr}]; x == nil || x.ID != st.ID {
			t.Errorf("Folge %d durch die Staffel gewünscht: %+v", nr, x)
		}
	}
	// Die Sammelaktion legt für Lea keine Folge der Staffel 1 an.
	n := h.fehlendeWuenschenAufrufen(lea, serie, 200)
	if n.Folgen != 0 || n.Staffeln != 1 || n.SchonGewuenscht != 2 {
		t.Errorf("Sammelaktion mit Staffelwunsch: %+v", n)
	}
}

type fehlendeGewuenscht struct {
	Staffeln        int `json:"staffeln"`
	Folgen          int `json:"folgen"`
	SchonGewuenscht int `json:"schonGewuenscht"`
}

func (h *harness) fehlendeWuenschenAufrufen(tok, id string, status int) fehlendeGewuenscht {
	h.t.Helper()
	resp, raw := h.do("POST", "/api/v1/items/"+id+"/fehlende-wuenschen", "", tok)
	if resp.StatusCode != status {
		h.t.Fatalf("fehlende wünschen: %d %s", resp.StatusCode, raw)
	}
	var n fehlendeGewuenscht
	if status == 200 {
		if err := json.Unmarshal(raw, &n); err != nil {
			h.t.Fatalf("%v: %s", err, raw)
		}
	}
	return n
}

// Alle fehlenden Folgen auf einmal wünschen: die ganz fehlende, gesendete
// Staffel 2 als Staffel, in Staffel 1 die gesendeten Folgen 3 und 4 —
// nicht die kommende Folge 5, nicht die kommende Staffel 3, nie Specials.
// Ein zweiter Aufruf legt nichts mehr an; was jemand anders schon
// gewünscht hat, schliesst an.
func TestFehlendeFolgenAlleWuenschen(t *testing.T) {
	h, _ := mitSerienTMDb(t)
	serie := h.stick()
	lea := h.gast("Lea", false, h.lib.ID)
	noa := h.gast("Noa", false, h.lib.ID)
	if code, _ := h.wuenschen(noa, `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":3}`); code != 200 {
		t.Fatal(code)
	}
	if code, _ := h.wuenschen(noa, `{"title":"Stick","art":"series","tmdbId":"500","staffel":1,"folge":4}`); code != 200 {
		t.Fatal(code)
	}

	n := h.fehlendeWuenschenAufrufen(lea, serie, 200)
	if n.Staffeln != 1 || n.Folgen != 2 || n.SchonGewuenscht != 0 {
		t.Errorf("erster Aufruf: %+v", n)
	}
	liste := h.wuensche(lea)
	if len(liste) != 3 {
		t.Fatalf("drei Wünsche für Lea: %+v", liste)
	}
	dabei := 0
	for _, w := range liste {
		if w.Dabei {
			dabei++
		}
	}
	if dabei != 2 {
		t.Errorf("Folgen 3 und 4 hatte Noa schon — Lea ist dabei: %+v", liste)
	}
	_, raw := h.do("GET", "/api/v1/wishes", "", lea)
	if !strings.Contains(string(raw), `"staffel":2`) || strings.Contains(string(raw), `"folge":5`) || strings.Contains(string(raw), `"staffel":3`) {
		t.Errorf("Wunschliste: %s", raw)
	}
	n = h.fehlendeWuenschenAufrufen(lea, serie, 200)
	if n.Staffeln != 0 || n.Folgen != 0 || n.SchonGewuenscht != 3 {
		t.Errorf("zweiter Aufruf: %+v", n)
	}
	ws := h.fehlendeFolgenWuensche(lea, serie)
	if ws[[2]int{1, 3}] == nil || ws[[2]int{1, 4}] == nil || ws[[2]int{1, 5}] != nil {
		t.Errorf("Seite der Serie: %+v", ws)
	}

	// Wer die Serie nicht sieht, kann nichts wünschen; ein Film ist keine Serie.
	ohne := h.gast("Mia", false)
	h.fehlendeWuenschenAufrufen(ohne, serie, 404)
	film, _ := h.film("Nordlicht 2", 1)
	h.fehlendeWuenschenAufrufen(lea, film, 404)
}
