// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
	"bobcine/internal/scan"
	"bobcine/internal/store"
	"bobcine/internal/stream"
	"bobcine/internal/umpacken"
)

// kodierHarness: ein Server, auf dem das NAS nicht selbst rechnet, mit
// Ersatz für die (anderswo gebaute) Umsetzung von internal/kodieren.
func kodierHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	kodierErsatz(t)
	if err := h.st.SetSetting(t.Context(), einstKodierNAS, "nie"); err != nil {
		t.Fatal(err)
	}
	return h
}

func kodierErsatz(t *testing.T) {
	t.Helper()
	altB, altP := kodierBraucht, kodierPruefen
	kodierBraucht = func(c string) bool {
		switch c {
		case "mpeg4", "msmpeg4v3", "wmv3", "mpeg2video", "vc1":
			return true
		}
		return false
	}
	kodierPruefen = func(context.Context, kodieren.Werkzeuge, []helferapi.Spur, string, int64, string, string) error {
		return nil
	}
	t.Cleanup(func() { kodierBraucht, kodierPruefen = altB, altP })
}

// kodierFilm: ein echter kleiner Film im alten Behälter, mit Bildcodec in
// der Datenbank.
func kodierFilm(t *testing.T, h *harness, name, codec string) (string, *store.MediaFile) {
	t.Helper()
	itemID, f := altFilm(t, h, name, ".avi", "-c:v", "mpeg4", "-c:a", "libmp3lame")
	f.VideoCodec, f.Width, f.Height = codec, 176, 144
	if err := h.st.UpsertFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	return itemID, f
}

// helferDo: eine Anfrage als Helfer (anmeldung: "<id>.<schluessel>" oder "").
func (h *harness) helferDo(method, pfad string, body []byte, anmeldung string, koepfe map[string]string) (*http.Response, []byte) {
	h.t.Helper()
	req, err := http.NewRequest(method, h.srv.URL+pfad, bytes.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	if anmeldung != "" {
		req.Header.Set(helferapi.KopfAnmeldung, helferapi.AnmeldeArt+" "+anmeldung)
	}
	for k, v := range koepfe {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, raw
}

func jsonVon(v any) []byte { b, _ := json.Marshal(v); return b }

// kopplungscode holt in der Verwaltung einen Code.
func (h *harness) kopplungscode() string {
	h.t.Helper()
	resp, raw := h.do("POST", "/api/v1/admin/helfer/code", "", h.tok)
	var out struct {
		Code       string
		GueltigBis int64
	}
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode != 200 || len(out.Code) != 9 || out.Code[4] != '-' || out.GueltigBis <= time.Now().Unix() {
		h.t.Fatalf("Code: %d %s", resp.StatusCode, raw)
	}
	if strings.ContainsAny(out.Code, "0O1I") {
		h.t.Fatalf("Code mit verwechselbaren Zeichen: %s", out.Code)
	}
	return out.Code
}

func koppelnAnfrage(code, name string) []byte {
	return jsonVon(helferapi.KoppelnAnfrage{Code: code, Faehigkeiten: helferapi.Faehigkeiten{
		Name: name, System: "windows/amd64", Version: "test", Vertrag: helferapi.Version, Gewaehlt: "nvenc",
		Kodierer: []helferapi.Kodierer{{Verfahren: "nvenc", Geraet: "GPU", Codecs: []string{"hevc", "h264"}, Tempo: 400}}}})
}

// helferKoppeln koppelt einen Helfer und gibt seine Anmeldung zurück.
func (h *harness) helferKoppeln(name string) string {
	h.t.Helper()
	resp, raw := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage(h.kopplungscode(), name), "", nil)
	var out helferapi.KoppelnAntwort
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode != 200 || out.HelferID == "" || len(out.Schluessel) < 32 {
		h.t.Fatalf("Koppeln: %d %s", resp.StatusCode, raw)
	}
	return out.HelferID + "." + out.Schluessel
}

func (h *harness) holen(anmeldung string) (*helferapi.Auftrag, int) {
	h.t.Helper()
	resp, raw := h.helferDo("POST", helferapi.PfadHolen, jsonVon(helferapi.HolenAnfrage{FreiBytes: 1 << 40}), anmeldung, nil)
	if resp.StatusCode != 200 {
		return nil, resp.StatusCode
	}
	var a helferapi.Auftrag
	if err := json.Unmarshal(raw, &a); err != nil {
		h.t.Fatal(err)
	}
	return &a, 200
}

func (h *harness) kodierEinreihen(body string) map[string]int {
	h.t.Helper()
	resp, raw := h.do("POST", "/api/v1/admin/kodieren", body, h.tok)
	var out map[string]int
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode != http.StatusAccepted {
		h.t.Fatalf("Einreihen: %d %s", resp.StatusCode, raw)
	}
	return out
}

// ergebnisBauen: eine „neu kodierte" MKV — hier nur umgepackt, geprüft
// wird ohnehin mit Ersatz.
func ergebnisBauen(t *testing.T, quelle string) []byte {
	t.Helper()
	ziel := filepath.Join(t.TempDir(), "ergebnis.mkv")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-i", quelle, "-c", "copy", ziel).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v %s", err, out)
	}
	b, _ := os.ReadFile(ziel)
	return b
}

func (h *harness) ergebnisHochladen(anmeldung, id string, daten []byte, stueck int) {
	h.t.Helper()
	for ab := 0; ab < len(daten); ab += stueck {
		ende := min(ab+stueck, len(daten))
		resp, raw := h.helferDo("PUT", fmt.Sprintf(helferapi.PfadErgebnis, id)+fmt.Sprintf("?ab=%d", ab), daten[ab:ende],
			anmeldung, map[string]string{helferapi.KopfGesamt: fmt.Sprint(len(daten))})
		var st helferapi.ErgebnisStand
		_ = json.Unmarshal(raw, &st)
		if resp.StatusCode != 200 || st.Empfangen != int64(ende) {
			h.t.Fatalf("Hochladen ab %d: %d %s", ab, resp.StatusCode, raw)
		}
	}
}

func (h *harness) fertig(anmeldung, id string, daten []byte, summe string) helferapi.FertigAntwort {
	h.t.Helper()
	if summe == "" {
		s := sha256.Sum256(daten)
		summe = hex.EncodeToString(s[:])
	}
	resp, raw := h.helferDo("POST", fmt.Sprintf(helferapi.PfadFertig, id),
		jsonVon(helferapi.FertigAnfrage{Bytes: int64(len(daten)), SHA256: summe, Verfahren: "nvenc", Sekunden: 720}), anmeldung, nil)
	var out helferapi.FertigAntwort
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode != 200 {
		h.t.Fatalf("Fertig: %d %s", resp.StatusCode, raw)
	}
	return out
}

func (h *harness) auftrag(id string) *store.KodierAuftrag {
	h.t.Helper()
	a, err := h.st.KodierLesen(h.t.Context(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return a
}

// Koppeln: Code nur einmal, abgelaufen, falsch, Ratenbremse; Anmeldung mit
// falschem oder widerrufenem Schlüssel → 401.
func TestHelferKoppelnUndAnmelden(t *testing.T) {
	h := kodierHarness(t)
	code := h.kopplungscode()
	// Klein geschrieben und ohne Bindestrich geht auch.
	klein := strings.ToLower(strings.ReplaceAll(code, "-", ""))
	resp, raw := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage(klein, "Wohnzimmer-PC"), "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("Koppeln: %d %s", resp.StatusCode, raw)
	}
	var out helferapi.KoppelnAntwort
	_ = json.Unmarshal(raw, &out)
	anmeldung := out.HelferID + "." + out.Schluessel
	// Der Server kennt nur den SHA-256.
	he, _ := h.st.HelferLesen(t.Context(), out.HelferID)
	if he.SchluesselHash == out.Schluessel || he.SchluesselHash != schluesselHash(out.Schluessel) || he.Name != "Wohnzimmer-PC" {
		t.Fatalf("gespeichert: %+v", he)
	}
	// Einmal.
	if resp, _ := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage(code, "x"), "", nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("zweimal derselbe Code: %d", resp.StatusCode)
	}
	// Abgelaufen.
	alt := h.kopplungscode()
	h.api.jetzt = func() time.Time { return time.Now().Add(11 * time.Minute) }
	if resp, _ := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage(alt, "x"), "", nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("abgelaufener Code: %d", resp.StatusCode)
	}
	h.api.jetzt = nil

	// Hallo mit dem Schlüssel; falscher Schlüssel, fremde Art → 401.
	hallo := jsonVon(helferapi.HalloAnfrage{Faehigkeiten: helferapi.Faehigkeiten{Vertrag: helferapi.Version,
		System: "linux/amd64", Kodierer: []helferapi.Kodierer{{Verfahren: "software", Codecs: []string{"hevc"}}}}})
	resp, raw = h.helferDo("POST", helferapi.PfadHallo, hallo, anmeldung, nil)
	var ha helferapi.HalloAntwort
	_ = json.Unmarshal(raw, &ha)
	if resp.StatusCode != 200 || ha.Name != "Wohnzimmer-PC" || ha.Angehalten {
		t.Fatalf("Hallo: %d %s", resp.StatusCode, raw)
	}
	for _, falsch := range []string{out.HelferID + ".falsch", "gibtsnicht." + out.Schluessel, out.HelferID, ""} {
		if resp, _ := h.helferDo("POST", helferapi.PfadHallo, hallo, falsch, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Anmeldung %q: %d", falsch, resp.StatusCode)
		}
	}
	req, _ := http.NewRequest("POST", h.srv.URL+helferapi.PfadHallo, bytes.NewReader(hallo))
	req.Header.Set("Authorization", "Bearer "+h.tok) // ein Benutzerkonto ist kein Helfer
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("Bearer als Helfer: %v %v", resp.StatusCode, err)
	}
	// Falscher Vertrag → 426.
	if resp, _ := h.helferDo("POST", helferapi.PfadHallo, jsonVon(helferapi.HalloAnfrage{}), anmeldung, nil); resp.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("alter Vertrag: %d", resp.StatusCode)
	}

	// Verwaltung: anhalten, umbenennen, Liste.
	if resp, raw := h.do("PATCH", "/api/v1/admin/helfer/"+out.HelferID, `{"name":"Büro","pausiert":true}`, h.tok); resp.StatusCode != 204 {
		t.Fatalf("PATCH: %d %s", resp.StatusCode, raw)
	}
	if resp, _ := h.do("PATCH", "/api/v1/admin/helfer/"+out.HelferID, `{"name":"   "}`, h.tok); resp.StatusCode != 400 {
		t.Errorf("leerer Name: %d", resp.StatusCode)
	}
	_, raw = h.do("GET", "/api/v1/admin/helfer", "", h.tok)
	var liste struct {
		Helfer []helferJSONZeile
		Plus   bool
	}
	_ = json.Unmarshal(raw, &liste)
	if len(liste.Helfer) != 1 || !liste.Plus || liste.Helfer[0].Name != "Büro" || !liste.Helfer[0].PausiertHier ||
		!liste.Helfer[0].Online || liste.Helfer[0].System != "linux/amd64" || len(liste.Helfer[0].Kodierer) != 1 {
		t.Fatalf("Liste: %s", raw)
	}
	_, raw = h.helferDo("POST", helferapi.PfadHallo, hallo, anmeldung, nil)
	if !strings.Contains(string(raw), `"angehalten":true`) {
		t.Errorf("Hallo nach Anhalten: %s", raw)
	}
	if _, st := h.holen(anmeldung); st != http.StatusNoContent {
		t.Errorf("angehalten holt: %d", st)
	}

	// Entfernt: Schlüssel widerrufen.
	if resp, _ := h.do("DELETE", "/api/v1/admin/helfer/"+out.HelferID, "", h.tok); resp.StatusCode != 204 {
		t.Fatalf("DELETE: %d", resp.StatusCode)
	}
	if resp, _ := h.helferDo("POST", helferapi.PfadHallo, hallo, anmeldung, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("widerrufen: %d", resp.StatusCode)
	}
	// Abmelden durch den Helfer selbst.
	zweiter := h.helferKoppeln("Laptop")
	if resp, _ := h.helferDo("POST", helferapi.PfadAbmelden, nil, zweiter, nil); resp.StatusCode != 204 {
		t.Errorf("Abmelden: %d", resp.StatusCode)
	}
	if resp, _ := h.helferDo("POST", helferapi.PfadHallo, hallo, zweiter, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("nach Abmelden: %d", resp.StatusCode)
	}

	// Ratenbremse: nach 5 falschen Codes in einer Minute auch der richtige
	// nicht. (Die Fehlversuche oben sind dann länger als eine Minute her.)
	h.api.jetzt = func() time.Time { return time.Now().Add(20 * time.Minute) }
	richtig := h.kopplungscode()
	for i := 0; i < koppelnFehlerMax; i++ {
		if resp, _ := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage("ZZZZ-ZZZZ", "x"), "", nil); resp.StatusCode != http.StatusForbidden {
			t.Fatalf("falscher Code %d: %d", i, resp.StatusCode)
		}
	}
	if resp, _ := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage(richtig, "x"), "", nil); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("Ratenbremse: %d", resp.StatusCode)
	}
	h.api.jetzt = func() time.Time { return time.Now().Add(22 * time.Minute) }
	defer func() { h.api.jetzt = nil }()
	if resp, _ := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage(richtig, "x"), "", nil); resp.StatusCode != 200 {
		t.Errorf("nach der Minute: %d", resp.StatusCode)
	}
}

// Ohne Plus: Koppeln und Holen antworten 402.
func TestHelferOhnePlus(t *testing.T) {
	h := paywallHarness(t, "")
	kodierErsatz(t)
	resp, raw := h.helferDo("POST", helferapi.PfadKoppeln, koppelnAnfrage(h.kopplungscode(), "PC"), "", nil)
	if resp.StatusCode != http.StatusPaymentRequired || !strings.Contains(string(raw), `"funktion":"helfer"`) {
		t.Errorf("Koppeln ohne Plus: %d %s", resp.StatusCode, raw)
	}
	he := &store.Helfer{Name: "PC", SchluesselHash: schluesselHash("geheim"), Faehigkeiten: "{}"}
	if err := h.st.HelferAnlegen(t.Context(), he); err != nil {
		t.Fatal(err)
	}
	if _, st := h.holen(he.ID + ".geheim"); st != http.StatusPaymentRequired {
		t.Errorf("Holen ohne Plus: %d", st)
	}
	_, raw = h.do("GET", "/api/v1/admin/helfer", "", h.tok)
	if !strings.Contains(string(raw), `"plus":false`) {
		t.Errorf("Liste: %s", raw)
	}
}

// Nur der Besitzer kommt an die Verwaltung.
func TestKodierVerwaltungNurBesitzer(t *testing.T) {
	h := kodierHarness(t)
	mtok, _ := h.mitverwalter("Carla")
	for _, weg := range []struct{ methode, pfad, rumpf string }{
		{"GET", "/api/v1/admin/helfer", ""},
		{"POST", "/api/v1/admin/helfer/code", ""},
		{"PATCH", "/api/v1/admin/helfer/x", `{"pausiert":true}`},
		{"DELETE", "/api/v1/admin/helfer/x", ""},
		{"GET", "/api/v1/admin/kodieren", ""},
		{"POST", "/api/v1/admin/kodieren", `{"alle":true}`},
		{"PATCH", "/api/v1/admin/kodieren/x", `{"prioritaet":1}`},
		{"POST", "/api/v1/admin/kodieren/x/neu", ""},
		{"DELETE", "/api/v1/admin/kodieren/x", ""},
		{"GET", "/api/v1/admin/kodieren/kandidaten", ""},
		{"GET", "/api/v1/admin/kodieren/einstellungen", ""},
		{"PUT", "/api/v1/admin/kodieren/einstellungen", `{"auto":true}`},
	} {
		resp, _ := h.do(weg.methode, weg.pfad, weg.rumpf, mtok)
		if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
			t.Errorf("Mitverwalter %s %s: %d", weg.methode, weg.pfad, resp.StatusCode)
		}
		if resp, _ := h.do(weg.methode, weg.pfad, weg.rumpf, ""); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("ohne Anmeldung %s %s: %d", weg.methode, weg.pfad, resp.StatusCode)
		}
	}
	// Ein Helfer kommt nicht an die Verwaltung.
	anm := h.helferKoppeln("PC")
	if resp, _ := h.helferDo("GET", "/api/v1/admin/kodieren", nil, anm, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("Helfer in der Verwaltung: %d", resp.StatusCode)
	}
}

// Einreihen: altes Bild → Auftrag, modernes Bild in altem Behälter →
// Umpacken, sonst nichts. Kandidaten, Einstellungen, die Regel „auto".
func TestKodierEinreihenLogik(t *testing.T) {
	h := kodierHarness(t)
	_, alt := kodierFilm(t, h, "Alt", "mpeg4")
	// H.264 in AVI (echt: nach dem Umpacken misst Bobcine die MKV neu).
	_, modernAlt := altFilm(t, h, "Modern", ".avi", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "libmp3lame")
	modernAlt.VideoCodec = "h264"
	_ = h.st.UpsertFile(t.Context(), modernAlt)
	_, mkv := h.film("Schon gut", 1) // H.264 in MKV
	out := h.kodierEinreihen(fmt.Sprintf(`{"fileIds":[%q,%q,%q]}`, alt.ID, modernAlt.ID, mkv))
	if out["neu"] != 1 || out["umpacken"] != 1 || out["nichts"] != 1 {
		t.Fatalf("Ergebnis %v", out)
	}
	if z := mkvWarten(t, h, modernAlt.ID); z.Ergebnis != "fertig" {
		t.Fatalf("Umpacken: %+v", z)
	}
	// Ein zweites Mal: schon in der Warteschlange.
	if out := h.kodierEinreihen(`{"fileIds":["` + alt.ID + `"]}`); out["neu"] != 0 || out["nichts"] != 0 {
		t.Errorf("doppelt eingereiht: %v", out)
	}
	// „Alle" eines Codecs: nur Dateien mit diesem Bildcodec.
	if out := h.kodierEinreihen(`{"alle":true,"codec":"WMV3"}`); out["neu"] != 0 || out["nichts"] != 0 || out["umpacken"] != 0 {
		t.Errorf("alle wmv3: %v", out)
	}
	for _, falsch := range []string{`{}`, `{"alle":true,"ziel":"av1"}`, `{"alle":true,"original":"weg"}`,
		`{"alle":true,"itemId":"x"}`, `{"codec":"mpeg4","fileIds":["x"]}`, `{"alle":true,"codec":"mp eg"}`} {
		if resp, _ := h.do("POST", "/api/v1/admin/kodieren", falsch, h.tok); resp.StatusCode != 400 {
			t.Errorf("%s: %d", falsch, resp.StatusCode)
		}
	}
	_, raw := h.do("GET", "/api/v1/admin/kodieren", "", h.tok)
	var liste struct {
		Auftraege []kodierAuftragJSON
		Zaehler   map[string]int
	}
	_ = json.Unmarshal(raw, &liste)
	if len(liste.Auftraege) != 1 || liste.Auftraege[0].Titel != "Alt (1999)" || liste.Auftraege[0].Name != "Alt.avi" ||
		liste.Auftraege[0].Von != "mpeg4" || liste.Auftraege[0].Ziel != "hevc" || liste.Auftraege[0].Original != "ersetzen" ||
		liste.Auftraege[0].Status != "wartet" || liste.Zaehler["wartet"] != 1 {
		t.Fatalf("Liste: %s", raw)
	}
	id := liste.Auftraege[0].ID
	if resp, _ := h.do("PATCH", "/api/v1/admin/kodieren/"+id, `{"prioritaet":3}`, h.tok); resp.StatusCode != 204 {
		t.Errorf("Priorität: %d", resp.StatusCode)
	}
	if resp, _ := h.do("POST", "/api/v1/admin/kodieren/"+id+"/neu", "", h.tok); resp.StatusCode != 409 {
		t.Errorf("wartenden neu starten: %d", resp.StatusCode)
	}
	// Abbrechen, dann aus der Liste entfernen.
	if resp, _ := h.do("DELETE", "/api/v1/admin/kodieren/"+id, "", h.tok); resp.StatusCode != 204 || h.auftrag(id).Status != store.KodierAbgebrochen {
		t.Errorf("abbrechen: %d", resp.StatusCode)
	}
	if resp, _ := h.do("POST", "/api/v1/admin/kodieren/"+id+"/neu", "", h.tok); resp.StatusCode != 204 || h.auftrag(id).Status != store.KodierWartet {
		t.Errorf("neu starten: %d", resp.StatusCode)
	}
	_, _ = h.do("DELETE", "/api/v1/admin/kodieren/"+id, "", h.tok)
	if resp, _ := h.do("DELETE", "/api/v1/admin/kodieren/"+id, "", h.tok); resp.StatusCode != 204 {
		t.Errorf("entfernen: %d", resp.StatusCode)
	}
	if _, err := h.st.KodierLesen(t.Context(), id); err == nil {
		t.Error("noch in der Liste")
	}

	// Kandidaten: nur die alte Datei.
	_, raw = h.do("GET", "/api/v1/admin/kodieren/kandidaten", "", h.tok)
	if !strings.Contains(string(raw), `"gesamt":1`) || !strings.Contains(string(raw), `"name":"DivX/XviD"`) ||
		!strings.Contains(string(raw), alt.ID) {
		t.Errorf("Kandidaten: %s", raw)
	}

	// Einstellungen.
	_, raw = h.do("GET", "/api/v1/admin/kodieren/einstellungen", "", h.tok)
	var e kodierEinst
	_ = json.Unmarshal(raw, &e)
	if e.Auto || e.Ziel != "hevc" || e.Original != "ersetzen" || e.PapierkorbTage != 14 || e.NasRechnet != "nie" ||
		len(e.AutoCodecs) != 4 {
		t.Errorf("Vorgaben: %s", raw)
	}
	for _, falsch := range []string{`{"ziel":"av1"}`, `{"qualitaet":6}`, `{"papierkorbTage":0}`, `{"nasRechnet":"oft"}`,
		`{"autoCodecs":["mpeg4; rm"]}`, `{"unbekannt":1}`} {
		if resp, _ := h.do("PUT", "/api/v1/admin/kodieren/einstellungen", falsch, h.tok); resp.StatusCode != 400 {
			t.Errorf("%s: %d", falsch, resp.StatusCode)
		}
	}
	// „auto" einschalten: die alte Datei kommt sofort in die Warteschlange.
	resp, raw := h.do("PUT", "/api/v1/admin/kodieren/einstellungen", `{"auto":true,"original":"fassung","ziel":"h264","autoCodecs":["MPEG4"]}`, h.tok)
	_ = json.Unmarshal(raw, &e)
	if resp.StatusCode != 200 || !e.Auto || e.Original != "fassung" || e.Ziel != "h264" || len(e.AutoCodecs) != 1 || e.AutoCodecs[0] != "mpeg4" {
		t.Fatalf("Setzen: %d %s", resp.StatusCode, raw)
	}
	// Die Antwort sagt, wie viele Dateien jetzt warten (die Seite zeigt es).
	if !strings.Contains(string(raw), `"eingereiht":1`) {
		t.Errorf("eingereiht fehlt: %s", raw)
	}
	l, _ := h.st.KodierListe(t.Context(), 50)
	if len(l) != 1 || l[0].FileID != alt.ID || !l[0].Auto || l[0].Original != "fassung" || l[0].Ziel != "h264" {
		t.Fatalf("auto: %+v", l)
	}
	// Ein zweiter Durchlauf reiht nichts doppelt ein.
	if n := h.api.kodierAutoEinreihen(t.Context(), ""); n != 0 {
		t.Errorf("auto doppelt: %d", n)
	}
}

// Der ganze Weg mit „ersetzen": holen, Quelle (Range), Puls, fortsetzbar
// hochladen (409 bei falschem ab), fertig. Die Datei behält ihre Kennung
// und ihren Stand, das Original liegt im Papierkorb, das Protokoll nennt
// keinen Titel. Später leert der Hausmeister den Papierkorb.
func TestHelferErsetzen(t *testing.T) {
	h := kodierHarness(t)
	ctx := t.Context()
	itemID, f := kodierFilm(t, h, "Geheim", "mpeg4")
	gast, _ := h.st.CreateAccount(ctx, store.NewAccount{Name: "Mara", LockKind: "pin", Secret: "4711"})
	if err := h.st.SaveProgress(ctx, gast.ID, itemID, 1500, 3000); err != nil {
		t.Fatal(err)
	}
	// Vorschaubilder dieser Fassung liegen schon da.
	tp := h.api.trickplayOrdner(f.ID)
	_ = os.MkdirAll(tp, 0o755)
	_ = os.WriteFile(filepath.Join(tp, stream.TrickplayQuelle), []byte(dateiKennung(f)), 0o644)
	anm := h.helferKoppeln("Wohnzimmer-PC")
	h.kodierEinreihen(`{"itemId":"` + itemID + `"}`)
	a, st := h.holen(anm)
	if st != 200 || a.Endung != ".avi" || a.Ziel != "hevc" || a.LeaseSek != helferapi.LeaseSek || len(a.Spuren) != 2 ||
		a.QuelleBytes != f.SizeBytes || a.DauerMS < 2500 {
		t.Fatalf("Auftrag: %d %+v", st, a)
	}
	// Der Titel kommt mit (nur zur Anzeige auf dem Helfer), nie ein Pfad
	// oder Dateiname.
	if a.Titel != "Geheim (1999)" {
		t.Errorf("Titel: %q", a.Titel)
	}
	ohneTitel := *a
	ohneTitel.Titel = ""
	if b, _ := json.Marshal(ohneTitel); strings.Contains(string(b), "Geheim") || strings.Contains(string(b), "/") {
		t.Errorf("Auftrag verrät Pfad: %s", b)
	}
	if h.api.kodier.wecker == nil {
		t.Error("kein Wecker auf die Lease-Frist")
	}

	// Das Original ist für die Gruppe lesbar (NAS-Freigabe) — die neue Datei
	// soll es auch sein.
	if err := os.Chmod(f.Path, 0o640); err != nil {
		t.Fatal(err)
	}

	// Quelle mit Range.
	original, _ := os.ReadFile(f.Path)
	resp, teil := h.helferDo("GET", fmt.Sprintf(helferapi.PfadQuelle, a.ID), nil, anm, map[string]string{"Range": "bytes=10-19"})
	if resp.StatusCode != http.StatusPartialContent || !bytes.Equal(teil, original[10:20]) {
		t.Fatalf("Range: %d", resp.StatusCode)
	}
	resp, ganz := h.helferDo("GET", fmt.Sprintf(helferapi.PfadQuelle, a.ID), nil, anm, nil)
	if resp.StatusCode != 200 || !bytes.Equal(ganz, original) || strings.Contains(resp.Header.Get("Content-Disposition"), "Geheim") {
		t.Fatalf("Quelle: %d", resp.StatusCode)
	}

	resp, raw := h.helferDo("POST", fmt.Sprintf(helferapi.PfadPuls, a.ID),
		jsonVon(helferapi.PulsAnfrage{Schritt: "kodieren", Anteil: 0.5, RestSek: 60, Verfahren: "nvenc"}), anm, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"weiter":true`) {
		t.Fatalf("Puls: %d %s", resp.StatusCode, raw)
	}
	if b := h.auftrag(a.ID); b.Status != store.KodierKodiert || b.Anteil != 0.5 || b.Verfahren != "nvenc" {
		t.Errorf("nach Puls: %+v", b)
	}

	// Hochladen: falsches ab → 409 mit Stand; zu gross → 413.
	daten := ergebnisBauen(t, f.Path)
	resp, raw = h.helferDo("PUT", fmt.Sprintf(helferapi.PfadErgebnis, a.ID)+"?ab=5", daten[:10], anm,
		map[string]string{helferapi.KopfGesamt: fmt.Sprint(len(daten))})
	if resp.StatusCode != 409 || !strings.Contains(string(raw), `"empfangen":0`) {
		t.Errorf("falsches ab: %d %s", resp.StatusCode, raw)
	}
	resp, _ = h.helferDo("PUT", fmt.Sprintf(helferapi.PfadErgebnis, a.ID)+"?ab=0", daten[:10], anm,
		map[string]string{helferapi.KopfGesamt: fmt.Sprint(f.SizeBytes*3 + 1)})
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("zu gross: %d", resp.StatusCode)
	}
	haelfte := len(daten) / 2
	resp, raw = h.helferDo("PUT", fmt.Sprintf(helferapi.PfadErgebnis, a.ID)+"?ab=0", daten[:haelfte], anm,
		map[string]string{helferapi.KopfGesamt: fmt.Sprint(len(daten))})
	if resp.StatusCode != 200 {
		t.Fatalf("erste Hälfte: %d %s", resp.StatusCode, raw)
	}
	// Die Gesamtgrösse darf sich danach nicht mehr ändern.
	resp, _ = h.helferDo("PUT", fmt.Sprintf(helferapi.PfadErgebnis, a.ID)+fmt.Sprintf("?ab=%d", haelfte), daten[haelfte:], anm,
		map[string]string{helferapi.KopfGesamt: fmt.Sprint(len(daten) + 1)})
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("andere Gesamtgrösse: %d", resp.StatusCode)
	}
	// Abgerissen und neu angesetzt: der Helfer fragt nach.
	_, raw = h.helferDo("GET", fmt.Sprintf(helferapi.PfadErgebnis, a.ID), nil, anm, nil)
	if !strings.Contains(string(raw), fmt.Sprintf(`"empfangen":%d`, haelfte)) {
		t.Fatalf("Stand: %s", raw)
	}
	resp, raw = h.helferDo("PUT", fmt.Sprintf(helferapi.PfadErgebnis, a.ID)+fmt.Sprintf("?ab=%d", haelfte), daten[haelfte:], anm,
		map[string]string{helferapi.KopfGesamt: fmt.Sprint(len(daten))})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), fmt.Sprintf(`"empfangen":%d`, len(daten))) {
		t.Fatalf("zweite Hälfte: %d %s", resp.StatusCode, raw)
	}

	if out := h.fertig(anm, a.ID, daten, ""); out.Ergebnis != "fertig" {
		t.Fatalf("Fertig: %+v", out)
	}
	ziel := strings.TrimSuffix(f.Path, ".avi") + ".mkv"
	korb := korbDatei(t, f.Path, a.ID)
	if !gibtEs(ziel) || gibtEs(f.Path) || !gibtEs(korb) || gibtEs(umpacken.TempFuer(f.Path, a.ID)) {
		t.Fatalf("mkv=%v avi=%v korb=%v tmp=%v", gibtEs(ziel), gibtEs(f.Path), gibtEs(korb), gibtEs(umpacken.TempFuer(f.Path, a.ID)))
	}
	if info, err := os.Stat(ziel); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("Rechte der neuen Datei: %v %v, soll 0640 wie das Original", info.Mode().Perm(), err)
	}
	if b, _ := os.ReadFile(korb); !bytes.Equal(b, original) {
		t.Error("Original im Papierkorb verändert")
	}
	if gibtEs(h.api.kodierEingang(a.ID)) || gibtEs(h.api.kodierVermerk(a.ID)) {
		t.Error("Eingang oder Vermerk blieb liegen")
	}
	neu, err := h.st.File(ctx, f.ID)
	if err != nil || neu.Path != ziel || neu.ItemID != itemID || neu.Container != "mkv" {
		t.Fatalf("Datenbank: %+v %v", neu, err)
	}
	// Gleiche Laufzeit, gleiche Bildgrösse: Die Vorschaubilder gelten weiter.
	if b, _ := os.ReadFile(filepath.Join(tp, stream.TrickplayQuelle)); string(b) != dateiKennung(neu) {
		t.Errorf("Vorschaubilder: %q statt %q", b, dateiKennung(neu))
	}
	if p, err := h.st.Progress(ctx, gast.ID, itemID); err != nil || p == nil || p.PositionMS != 1500 {
		t.Errorf("Stand verloren: %+v %v", p, err)
	}
	if b := h.auftrag(a.ID); b.Status != store.KodierFertig || b.Anteil != 1 {
		t.Errorf("Auftrag: %+v", b)
	}
	logs, _ := h.st.RecentLog(ctx, "", 100)
	gefunden := false
	for _, l := range logs {
		if strings.Contains(l.Message, "Geheim") || strings.Contains(l.Message, h.root) {
			t.Errorf("Protokoll verrät Titel oder Pfad: %q", l.Message)
		}
		if strings.HasPrefix(l.Message, "Neu kodiert (DivX/XviD → HEVC, nvenc, 12 min)") {
			gefunden = true
		}
	}
	if !gefunden {
		t.Error("keine Protokollzeile „Neu kodiert …“")
	}
	// Danach ist der Auftrag nicht mehr seiner.
	if resp, _ := h.helferDo("POST", fmt.Sprintf(helferapi.PfadPuls, a.ID), jsonVon(helferapi.PulsAnfrage{}), anm, nil); resp.StatusCode != 200 {
		t.Errorf("Puls nach fertig: %d", resp.StatusCode)
	}

	// Der Scanner liest Papierkorb und vorläufige Dateien nicht.
	if !scan.IstSystemOrdner(kodierPapierkorb) || !umpacken.IstTemp(umpacken.Temp(ziel)) {
		t.Error("Papierkorb oder vorläufige Datei sähe der Scanner")
	}
	// Der Hausmeister leert den Papierkorb nach den eingestellten Tagen.
	if n := h.api.kodierPapierkorbLeeren(ctx); n != 0 || !gibtEs(korb) {
		t.Fatal("zu früh geleert")
	}
	h.api.jetzt = func() time.Time { return time.Now().Add(15 * 24 * time.Hour) }
	defer func() { h.api.jetzt = nil }()
	if n := h.api.kodierPapierkorbLeeren(ctx); n != 1 || gibtEs(korb) || gibtEs(filepath.Dir(korb)) {
		t.Errorf("Papierkorb: %d %v", n, gibtEs(korb))
	}
}

// „fassung": die neue Datei kommt daneben und hängt als weitere Fassung am
// selben Titel; das Original bleibt.
func TestHelferFassung(t *testing.T) {
	h := kodierHarness(t)
	itemID, f := kodierFilm(t, h, "Zwei", "wmv3")
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"],"original":"fassung","ziel":"h264"}`)
	a, st := h.holen(anm)
	if st != 200 || a.Ziel != "h264" {
		t.Fatalf("holen: %d %+v", st, a)
	}
	daten := ergebnisBauen(t, f.Path)
	h.ergebnisHochladen(anm, a.ID, daten, 1<<20)
	if out := h.fertig(anm, a.ID, daten, ""); out.Ergebnis != "fertig" {
		t.Fatalf("Fertig: %+v", out)
	}
	neuPfad := strings.TrimSuffix(f.Path, ".avi") + " - H264.mkv"
	if !gibtEs(neuPfad) || !gibtEs(f.Path) || gibtEs(filepath.Join(filepath.Dir(f.Path), kodierPapierkorb)) {
		t.Fatalf("neu=%v original=%v", gibtEs(neuPfad), gibtEs(f.Path))
	}
	g := scan.Parse(neuPfad, nil)
	if o := scan.Parse(f.Path, nil); !gleicherFilm(o, g) {
		t.Errorf("Scanner liest die Fassung als anderen Film: %+v / %+v", o, g)
	}
	bisWahr(t, "Durchlauf nach der Fassung", func() bool { return !h.api.laeuftOderWartet(h.lib.ID) })
	dateien, _ := h.st.FilesFor(t.Context(), itemID)
	pfade := map[string]bool{}
	for _, d := range dateien {
		if !d.Missing {
			pfade[d.Path] = true
		}
	}
	if !pfade[f.Path] || !pfade[neuPfad] {
		t.Errorf("Fassungen am Titel: %+v", dateien)
	}
}

// Hat sich die Datei verändert, wird nichts geschrieben.
func TestHelferDateiVeraendert(t *testing.T) {
	h := kodierHarness(t)
	_, f := kodierFilm(t, h, "Anders", "mpeg4")
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	a, _ := h.holen(anm)
	daten := ergebnisBauen(t, f.Path)
	h.ergebnisHochladen(anm, a.ID, daten, len(daten))
	// Jemand ersetzt den Film in der Zwischenzeit.
	vorher, _ := os.ReadFile(f.Path)
	neuInhalt := append(vorher, []byte("mehr")...)
	_ = os.WriteFile(f.Path, neuInhalt, 0o644)
	out := h.fertig(anm, a.ID, daten, "")
	if out.Ergebnis != "fehler" || !strings.Contains(strings.ToLower(out.Fehler), "verändert") {
		t.Fatalf("Fertig: %+v", out)
	}
	if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, neuInhalt) {
		t.Error("Datei angefasst")
	}
	ordner, _ := os.ReadDir(filepath.Dir(f.Path))
	for _, e := range ordner {
		if e.Name() != filepath.Base(f.Path) {
			t.Errorf("geschrieben: %s", e.Name())
		}
	}
	if g, _ := h.st.File(t.Context(), f.ID); g.Path != f.Path {
		t.Error("Datenbank verändert")
	}
	if b := h.auftrag(a.ID); b.Status != store.KodierFehler {
		t.Errorf("Auftrag: %+v", b)
	}
}

// Falsche Prüfsumme: Fehler, der Auftrag kommt noch einmal dran.
func TestHelferFalscheSHA(t *testing.T) {
	h := kodierHarness(t)
	_, f := kodierFilm(t, h, "Kaputt", "mpeg4")
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	a, _ := h.holen(anm)
	daten := ergebnisBauen(t, f.Path)
	h.ergebnisHochladen(anm, a.ID, daten, len(daten))
	out := h.fertig(anm, a.ID, daten, strings.Repeat("ab", 32))
	if out.Ergebnis != "fehler" || out.Fehler == "" {
		t.Fatalf("Fertig: %+v", out)
	}
	if b := h.auftrag(a.ID); b.Status != store.KodierWartet || b.Versuche != 1 {
		t.Errorf("Auftrag: %+v", b)
	}
	if gibtEs(h.api.kodierEingang(a.ID)) || !gibtEs(f.Path) {
		t.Error("Eingang blieb oder Original weg")
	}
}

// Zwei Helfer holen gleichzeitig: einer bekommt den Auftrag, der andere
// nichts; die Quelle gibt es nur für den Besitzer, Puls nur von ihm.
// Lease abgelaufen → zurück in die Warteschlange; abgebrochen → weiter=false.
func TestHelferVergabeLeaseUndAbbruch(t *testing.T) {
	h := kodierHarness(t)
	_, f := kodierFilm(t, h, "Einer", "mpeg4")
	eins, zwei := h.helferKoppeln("Eins"), h.helferKoppeln("Zwei")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)

	var wg sync.WaitGroup
	var mu sync.Mutex
	ergebnis := map[string]int{}
	var gewinner, verlierer string
	var auftragID string
	for _, anm := range []string{eins, zwei} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, st := h.holen(anm)
			mu.Lock()
			defer mu.Unlock()
			ergebnis[anm] = st
			if st == 200 {
				gewinner, auftragID = anm, a.ID
			} else {
				verlierer = anm
			}
		}()
	}
	wg.Wait()
	if ergebnis[eins]+ergebnis[zwei] != 200+204 {
		t.Fatalf("Vergabe: %v", ergebnis)
	}
	if resp, _ := h.helferDo("GET", fmt.Sprintf(helferapi.PfadQuelle, auftragID), nil, verlierer, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("Quelle für den anderen: %d", resp.StatusCode)
	}
	if resp, _ := h.helferDo("POST", fmt.Sprintf(helferapi.PfadPuls, auftragID), jsonVon(helferapi.PulsAnfrage{}), verlierer, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("Puls des anderen: %d", resp.StatusCode)
	}
	// Nach einem Neustart des Helfers bekommt er seinen Auftrag wieder.
	if a, st := h.holen(gewinner); st != 200 || a.ID != auftragID {
		t.Errorf("noch einmal holen: %d %+v", st, a)
	}
	_ = os.MkdirAll(filepath.Dir(h.api.kodierEingang(auftragID)), 0o700)
	_ = os.WriteFile(h.api.kodierEingang(auftragID), []byte("halb"), 0o600)

	// Lease abgelaufen: zurück, ein Versuch mehr, halber Upload weg.
	h.api.jetzt = func() time.Time { return time.Now().Add(helferapi.LeaseSek*time.Second + 10*time.Second) }
	h.api.kodierFristen()
	b := h.auftrag(auftragID)
	if b.Status != store.KodierWartet || b.Versuche != 1 || b.HelferID != "" || gibtEs(h.api.kodierEingang(auftragID)) {
		t.Fatalf("nach Ablauf: %+v", b)
	}
	if resp, _ := h.helferDo("GET", fmt.Sprintf(helferapi.PfadQuelle, auftragID), nil, gewinner, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("Quelle nach Ablauf: %d", resp.StatusCode)
	}
	if resp, _ := h.helferDo("POST", fmt.Sprintf(helferapi.PfadPuls, auftragID), jsonVon(helferapi.PulsAnfrage{}), gewinner, nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("Puls nach Ablauf: %d", resp.StatusCode)
	}
	h.api.jetzt = nil

	// Wieder geholt, dann in der Verwaltung abgebrochen: weiter=false.
	a, st := h.holen(verlierer)
	if st != 200 || a.ID != auftragID {
		t.Fatalf("wieder holen: %d", st)
	}
	if resp, _ := h.do("DELETE", "/api/v1/admin/kodieren/"+auftragID, "", h.tok); resp.StatusCode != 204 {
		t.Fatalf("abbrechen: %d", resp.StatusCode)
	}
	resp, raw := h.helferDo("POST", fmt.Sprintf(helferapi.PfadPuls, auftragID), jsonVon(helferapi.PulsAnfrage{Schritt: "laden"}), verlierer, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"weiter":false`) {
		t.Errorf("Puls nach Abbruch: %d %s", resp.StatusCode, raw)
	}

	// Ein Fehler, der auf diesem Helfer sicher wieder kommt: der Auftrag
	// geht an einen anderen.
	_, _ = h.do("POST", "/api/v1/admin/kodieren/"+auftragID+"/neu", "", h.tok)
	if a, st := h.holen(eins); st != 200 || a.ID != auftragID {
		t.Fatalf("nach neu: %d", st)
	}
	if resp, _ := h.helferDo("POST", fmt.Sprintf(helferapi.PfadFehler, auftragID),
		jsonVon(helferapi.FehlerAnfrage{Text: "Codec unbekannt", Wiederholbar: false}), eins, nil); resp.StatusCode != 204 {
		t.Fatalf("Fehler: %d", resp.StatusCode)
	}
	if _, st := h.holen(eins); st != http.StatusNoContent {
		t.Errorf("derselbe Helfer bekommt ihn wieder: %d", st)
	}
	if a, st := h.holen(zwei); st != 200 || a.ID != auftragID {
		t.Errorf("der andere bekommt ihn nicht: %d", st)
	}
	// Datei gelöscht: weiter=false.
	_ = os.Remove(f.Path)
	_, raw = h.helferDo("POST", fmt.Sprintf(helferapi.PfadPuls, auftragID), jsonVon(helferapi.PulsAnfrage{Schritt: "laden"}), zwei, nil)
	if !strings.Contains(string(raw), `"weiter":false`) {
		t.Errorf("Puls nach Löschen: %s", raw)
	}
	// Ein entfernter Helfer bekommt 401.
	if resp, _ := h.do("DELETE", "/api/v1/admin/helfer/"+strings.Split(zwei, ".")[0], "", h.tok); resp.StatusCode != 204 {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ := h.helferDo("POST", fmt.Sprintf(helferapi.PfadPuls, auftragID), jsonVon(helferapi.PulsAnfrage{}), zwei, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("entfernter Helfer: %d", resp.StatusCode)
	}
}

// Wie die neue Datei heisst: derselbe Film für den Scanner, nie ein
// Name, den es schon gibt.
func TestKodierZielName(t *testing.T) {
	h := kodierHarness(t)
	ctx := t.Context()
	dir := t.TempDir()
	f := &store.MediaFile{ItemID: "x", Path: filepath.Join(dir, "Der Film (1999).avi")}
	_ = os.WriteFile(f.Path, nil, 0o644)
	for _, fall := range []struct{ original, ziel, soll string }{
		{"ersetzen", "hevc", "Der Film (1999).mkv"},
		{"fassung", "hevc", "Der Film (1999) - HEVC.mkv"},
		{"fassung", "h264", "Der Film (1999) - H264.mkv"},
	} {
		p, err := h.api.kodierZielName(ctx, f, fall.ziel, fall.original)
		if err != nil || filepath.Base(p) != fall.soll {
			t.Errorf("%+v: %s %v", fall, p, err)
		}
	}
	// Belegt: der nächste freie, den der Scanner als denselben Film liest.
	_ = os.WriteFile(filepath.Join(dir, "Der Film (1999).mkv"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "Der Film (1999) - HEVC.mkv"), nil, 0o644)
	p, err := h.api.kodierZielName(ctx, f, "hevc", "ersetzen")
	if err != nil || !gleicherFilm(scan.Parse(f.Path, nil), scan.Parse(p, nil)) || gibtEs(p) {
		t.Errorf("belegt: %s %v", p, err)
	}
	// Schon eine MKV (MPEG-2 in MKV): „ersetzen" nimmt ihren Platz.
	m := &store.MediaFile{ItemID: "x", Path: filepath.Join(dir, "Alt.mkv")}
	if p, err := h.api.kodierZielName(ctx, m, "hevc", "ersetzen"); err != nil || p != m.Path {
		t.Errorf("MKV: %s %v", p, err)
	}
	if dauerText(720) != "12 min" || dauerText(45) != "45 s" || dauerText(3900) != "1 h 5 min" {
		t.Error("dauerText")
	}
}

// Ist das Original schon eine MKV, kommt die neue an ihren Platz und das
// Original trotzdem in den Papierkorb.
func TestHelferErsetztMKV(t *testing.T) {
	h := kodierHarness(t)
	itemID, f := altFilm(t, h, "Scheibe", ".mkv", "-c:v", "mpeg2video", "-c:a", "mp2")
	f.VideoCodec = "mpeg2video"
	_ = h.st.UpsertFile(t.Context(), f)
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"itemId":"` + itemID + `"}`)
	a, st := h.holen(anm)
	if st != 200 {
		t.Fatalf("holen: %d", st)
	}
	original, _ := os.ReadFile(f.Path)
	daten := ergebnisBauen(t, f.Path)
	daten = append(daten[:0:0], daten...)
	h.ergebnisHochladen(anm, a.ID, daten, len(daten))
	if out := h.fertig(anm, a.ID, daten, ""); out.Ergebnis != "fertig" {
		t.Fatalf("Fertig: %+v", out)
	}
	korb := korbDatei(t, f.Path, a.ID)
	if b, _ := os.ReadFile(korb); !bytes.Equal(b, original) {
		t.Error("Original nicht im Papierkorb")
	}
	if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, daten) {
		t.Error("neue Datei nicht an ihrem Platz")
	}
	if g, _ := h.st.File(t.Context(), f.ID); g.Path != f.Path || g.SizeBytes != int64(len(daten)) {
		t.Errorf("Datenbank: %+v", g)
	}
}

// Das NAS rechnet selbst, wenn kein Helfer da ist.
func TestNASRechnetSelbst(t *testing.T) {
	h := kodierHarness(t)
	_, f := kodierFilm(t, h, "Nachts", "mpeg4")
	nasErsatz(t)
	_ = h.st.SetSetting(t.Context(), einstKodierNAS, "immer")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	// Der Auftrag steht schon kurz vor dem Umhängen in der Datenbank auf
	// „fertig" (Abbrechen ist ab da nicht mehr möglich) — darum auch auf
	// die umgehängte Datei warten.
	bisWahr(t, "NAS fertig", func() bool {
		l, _ := h.st.KodierListe(t.Context(), 5)
		if len(l) != 1 || !store.KodierErledigt(l[0].Status) {
			return false
		}
		g, _ := h.st.File(t.Context(), f.ID)
		return l[0].Status != store.KodierFertig || (g != nil && strings.HasSuffix(g.Path, ".mkv"))
	})
	l, _ := h.st.KodierListe(t.Context(), 5)
	if l[0].Status != store.KodierFertig || l[0].HelferID != store.NASHelfer || l[0].Verfahren != "software" {
		t.Fatalf("Auftrag: %+v", l[0])
	}
	if g, _ := h.st.File(t.Context(), f.ID); !strings.HasSuffix(g.Path, ".mkv") || !gibtEs(g.Path) {
		t.Errorf("nicht ersetzt: %+v", g)
	}
	bisWahr(t, "NAS hört auf", func() bool { l, _ := h.api.nasStand(); return !l })
}

// Andere Bildgrösse oder Laufzeit: Die Vorschaubilder passen nicht mehr
// und bleiben als veraltet liegen (sie werden neu gerechnet).
func TestKodierVorschaubilderNeu(t *testing.T) {
	h := kodierHarness(t)
	alt := &store.MediaFile{ID: "f_test", ItemID: "it_x", SizeBytes: 100, MTime: 5, Width: 720, Height: 576, DurationMS: 60000}
	tp := h.api.trickplayOrdner(alt.ID)
	_ = os.MkdirAll(tp, 0o755)
	quelle := filepath.Join(tp, stream.TrickplayQuelle)
	_ = os.WriteFile(quelle, []byte(dateiKennung(alt)), 0o644)
	for _, neu := range []*store.MediaFile{
		{ID: alt.ID, SizeBytes: 50, MTime: 9, Width: 704, Height: 576, DurationMS: 60000},
		{ID: alt.ID, SizeBytes: 50, MTime: 9, Width: 720, Height: 576, DurationMS: 58000},
	} {
		h.api.kodierVorbereitetesNachziehen(alt, neu)
		if b, _ := os.ReadFile(quelle); string(b) != dateiKennung(alt) {
			t.Errorf("%+v: Vermerk umgeschrieben (%q)", neu, b)
		}
	}
	h.api.kodierVorbereitetesNachziehen(alt, &store.MediaFile{ID: alt.ID, SizeBytes: 50, MTime: 9, Width: 720, Height: 576, DurationMS: 60400})
	if b, _ := os.ReadFile(quelle); string(b) != fmt.Sprintf("%s:50:9", alt.ID) {
		t.Errorf("gleiche Bilder: %q", b)
	}
}

// korbDatei: das Original eines Auftrags im Papierkorb („Name.<auftrag>.avi").
func korbDatei(t *testing.T, original, auftrag string) string {
	t.Helper()
	endung := filepath.Ext(original)
	return filepath.Join(filepath.Dir(original), kodierPapierkorb,
		strings.TrimSuffix(filepath.Base(original), endung)+"."+auftrag+endung)
}

// nasErsatz: Erkennen, Wählen, Bild lesen und Kodieren für das NAS ohne
// echtes Neu-Kodieren (die neue Datei ist die umgepackte Quelle).
func nasErsatz(t *testing.T) {
	t.Helper()
	e1, e2, e3, e4 := kodierErkennen, kodierWaehlen, kodierBildLesen, kodierAusfuehren
	t.Cleanup(func() { kodierErkennen, kodierWaehlen, kodierBildLesen, kodierAusfuehren = e1, e2, e3, e4 })
	kodierErkennen = func(context.Context, kodieren.Werkzeuge) ([]helferapi.Kodierer, error) {
		return []helferapi.Kodierer{{Verfahren: "software", Codecs: []string{"hevc", "h264"}}}, nil
	}
	kodierWaehlen = func(l []helferapi.Kodierer, _, _ string) (helferapi.Kodierer, bool) {
		if len(l) == 0 {
			return helferapi.Kodierer{}, false
		}
		return l[0], true
	}
	kodierBildLesen = func(context.Context, kodieren.Werkzeuge, string, int) (kodieren.Bild, error) {
		return kodieren.Bild{Breite: 176, Hoehe: 144, BitTiefe: 8}, nil
	}
	kodierAusfuehren = func(ctx context.Context, w kodieren.Werkzeuge, e kodieren.Einstellung, _ int64, melden kodieren.Fortschritt) error {
		melden(0.5, 1)
		out, err := exec.CommandContext(ctx, "ffmpeg", "-loglevel", "error", "-y", "-i", e.Quelle, "-c", "copy", "-f", "matroska", e.Ziel).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v %s", err, out)
		}
		return nil
	}
}

// Ein Helfer bekommt nie eine Datei aus dem Datenordner — auch nicht, wenn
// der Film nach dem Einreihen durch einen Verweis dorthin ersetzt wird
// (gleiche Grösse und Zeit, damit die Prüfung auf Veränderung nicht greift).
func TestHelferQuelleNieAusDemDatenordner(t *testing.T) {
	h := kodierHarness(t)
	_, f := kodierFilm(t, h, "Verweis", "mpeg4")
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	a, _ := h.holen(anm)
	if a == nil {
		t.Fatal("kein Auftrag")
	}
	info, err := os.Stat(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	geheim := filepath.Join(h.daten, "geheim.bin")
	if err := os.WriteFile(geheim, bytes.Repeat([]byte("G"), int(info.Size())), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(geheim, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(geheim, f.Path); err != nil {
		t.Skip("keine Verweise auf diesem System:", err)
	}
	resp, raw := h.helferDo("GET", "/api/v1/helfer/auftraege/"+a.ID+"/quelle", nil, anm, nil)
	if resp.StatusCode == http.StatusOK || bytes.Contains(raw, []byte("GGGG")) {
		t.Fatalf("Datei aus dem Datenordner ausgeliefert: %d", resp.StatusCode)
	}
}

// Ein Stück, das noch unterwegs ist, während derselbe Helfer schon
// „fertig" meldet, darf die geprüfte Datei nicht mehr verändern.
func TestHelferHaengtNachDemPruefenNichtsAn(t *testing.T) {
	h := kodierHarness(t)
	_, f := kodierFilm(t, h, "Nachschub", "mpeg4")
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	a, _ := h.holen(anm)
	daten := ergebnisBauen(t, f.Path)
	const mehr = 1000
	gesamt := fmt.Sprint(len(daten) + mehr)
	pfad := fmt.Sprintf(helferapi.PfadErgebnis, a.ID)
	if resp, raw := h.helferDo("PUT", pfad+"?ab=0", daten, anm, map[string]string{helferapi.KopfGesamt: gesamt}); resp.StatusCode != 200 {
		t.Fatalf("Hochladen: %d %s", resp.StatusCode, raw)
	}
	// Das zweite Stück beginnt und bleibt mittendrin stehen (von Hand
	// geschickt: http.Client hielte ein so kleines Stück zurück).
	leitung, err := net.Dial("tcp", h.srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer leitung.Close()
	fmt.Fprintf(leitung, "PUT %s?ab=%d HTTP/1.1\r\nHost: 127.0.0.1\r\n%s: %s %s\r\n%s: %s\r\nContent-Length: %d\r\n\r\n",
		pfad, len(daten), helferapi.KopfAnmeldung, helferapi.AnmeldeArt, anm, helferapi.KopfGesamt, gesamt, mehr)
	_, _ = leitung.Write(make([]byte, mehr/2))
	time.Sleep(300 * time.Millisecond)
	summe := sha256.Sum256(daten)
	ergebnis := make(chan helferapi.FertigAntwort, 1)
	go func() {
		var out helferapi.FertigAntwort
		_, raw := h.helferDo("POST", fmt.Sprintf(helferapi.PfadFertig, a.ID),
			jsonVon(helferapi.FertigAnfrage{Bytes: int64(len(daten)) + mehr/2, SHA256: hex.EncodeToString(summe[:])}), anm, nil)
		_ = json.Unmarshal(raw, &out)
		ergebnis <- out
	}()
	select {
	case out := <-ergebnis:
		t.Fatalf("„fertig“ wartet nicht auf das Stück, das noch ankommt: %+v", out)
	case <-time.After(500 * time.Millisecond):
	}
	_, _ = leitung.Write(make([]byte, mehr/2))
	if out := <-ergebnis; out.Ergebnis != "fehler" {
		t.Fatalf("angenommen, obwohl nach der gemeldeten Grösse noch etwas kam: %+v", out)
	}
	if !gibtEs(f.Path) {
		t.Error("das Original ist weg")
	}
}
