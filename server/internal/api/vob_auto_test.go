// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// vobDatei legt eine kleine echte DVD-artige Datei an (MPEG-2, AC3, MPEG-PS).
func vobDatei(t *testing.T, p string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ohne ffmpeg")
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=176x144:rate=25:duration=3",
		"-f", "lavfi", "-i", "sine=duration=3",
		"-c:v", "mpeg2video", "-c:a", "ac3", "-f", "vob", p).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v %s", err, out)
	}
}

func umwandlungLesen(t *testing.T, h *harness, methode, body string) map[string]any {
	t.Helper()
	resp, raw := h.do(methode, "/api/v1/admin/umwandlung", body, h.tok)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s /admin/umwandlung: %d %s", methode, resp.StatusCode, raw)
	}
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// Issue #2: „VOB-Dateien automatisch in MKV umpacken" ist zuerst aus —
// ein Durchlauf liest die .vob ein, verändert aber nichts. Eingeschaltet
// kommen die einzelnen .vob-Dateien in die Warteschlange (sofort und nach
// jedem Durchlauf), DVD-Stücke nie. Das Original bleibt in
// .lumen-original, solange „Original aufbewahren" an ist; was scheitert,
// wird nicht nach jedem Durchlauf wieder versucht.
func TestVOBAutoUmpacken(t *testing.T) {
	h := newHarness(t)
	h.film("Platzhalter", 1)
	ctx := t.Context()
	zimmer := filepath.Join(h.root, "Zimmer 1408 (2007).vob")
	vobDatei(t, zimmer)
	heidi := filepath.Join(h.root, "Heidi (2015)", "VIDEO_TS", "VTS_01_1.VOB")
	vobDatei(t, heidi)
	lose := filepath.Join(h.root, "Alien (1979)", "VTS_01_1.VOB")
	vobDatei(t, lose)
	durchlauf := func() {
		h.api.Nacheinander(ctx, func(c2 context.Context) { h.api.durchlaufGesperrt(c2, *h.lib, false) })
	}

	d := umwandlungLesen(t, h, "GET", "")
	if d["vobAutoUmpacken"] != false || d["vobOriginalBehalten"] != true {
		t.Fatalf("Vorgaben: auto=%v behalten=%v", d["vobAutoUmpacken"], d["vobOriginalBehalten"])
	}

	// Aus: eingelesen, aber nichts eingereiht.
	durchlauf()
	zimmerID := dateiZuPfad(t, h, zimmer)
	heidiID := dateiZuPfad(t, h, heidi)
	if zimmerID == "" || heidiID == "" {
		t.Fatalf("eingelesen: Zimmer %q, Heidi %q", zimmerID, heidiID)
	}
	if dateiZuPfad(t, h, lose) != "" {
		t.Error("loses VTS_01_1.VOB eingelesen")
	}
	// (Die Warteschlange ist für das ganze Paket eine; Ergebnisse anderer
	// Tests können darin stehen.)
	st := mkvStandLesen(t, h)
	if st.Laeuft || len(st.Wartend) > 0 {
		t.Fatalf("ausgeschaltet, trotzdem eingereiht: %+v", st)
	}
	for _, e := range st.Ergebnisse {
		if e.FileID == zimmerID {
			t.Fatalf("ausgeschaltet, trotzdem umgepackt: %+v", e)
		}
	}
	// Von Hand umwandeln: die DVD-Stücke stehen nicht in der Liste
	// (dafür gibt es „In MKV umwandeln" für Scheiben).
	if _, raw := h.do("GET", "/api/v1/admin/cleanup/mkv", "", h.tok); !strings.Contains(string(raw), zimmerID) ||
		strings.Contains(string(raw), heidiID) {
		t.Errorf("Liste Ältere Dateiformate: %s", raw)
	}

	// Einschalten reiht sofort ein.
	if d := umwandlungLesen(t, h, "PUT", `{"vobAutoUmpacken":true}`); d["vobAutoUmpacken"] != true {
		t.Fatalf("nicht gespeichert: %v", d)
	}
	if z := mkvWarten(t, h, zimmerID); z.Ergebnis != "fertig" {
		t.Fatalf("Zimmer 1408: %+v", z)
	}
	ziel := strings.TrimSuffix(zimmer, ".vob") + ".mkv"
	beiseite := filepath.Join(h.root, mkvOriginalOrdner, filepath.Base(zimmer))
	if !gibtEs(ziel) || gibtEs(zimmer) || !gibtEs(beiseite) {
		t.Fatalf("mkv=%v vob=%v beiseite=%v", gibtEs(ziel), gibtEs(zimmer), gibtEs(beiseite))
	}
	if !gibtEs(heidi) || !gibtEs(lose) {
		t.Error("ein DVD-Stück wurde angefasst")
	}
	for _, e := range mkvStandLesen(t, h).Ergebnisse {
		if e.FileID == heidiID {
			t.Error("DVD-Stück eingereiht")
		}
	}
	if f, err := h.st.File(ctx, zimmerID); err != nil || f.Path != ziel {
		t.Errorf("Datei nicht umgehängt: %+v %v", f, err)
	}

	// Nächster Durchlauf: nichts mehr zu tun, kein Doppel aus .lumen-original.
	if n := h.api.vobAutoEinreihen(ctx, h.lib.ID); n != 0 {
		t.Errorf("%d erneut eingereiht", n)
	}

	// Original löschen; eine kaputte Datei scheitert und bleibt danach draussen.
	umwandlungLesen(t, h, "PUT", `{"vobOriginalBehalten":false}`)
	brazil := filepath.Join(h.root, "Brazil (1985).vob")
	vobDatei(t, brazil)
	kaputt := filepath.Join(h.root, "Kaputt (2000).vob")
	if err := os.WriteFile(kaputt, []byte(strings.Repeat("Bobcine-kein-Film ", 4096)), 0o644); err != nil {
		t.Fatal(err)
	}
	durchlauf()
	brazilID, kaputtID := dateiZuPfad(t, h, brazil), dateiZuPfad(t, h, kaputt)
	if brazilID == "" || kaputtID == "" {
		t.Fatalf("eingelesen: Brazil %q, Kaputt %q", brazilID, kaputtID)
	}
	if z := mkvWarten(t, h, brazilID); z.Ergebnis != "fertig" {
		t.Fatalf("Brazil: %+v", z)
	}
	if z := mkvWarten(t, h, kaputtID); z.Ergebnis != "fehler" {
		t.Fatalf("Kaputt: %+v", z)
	}
	if gibtEs(brazil) || gibtEs(filepath.Join(h.root, mkvOriginalOrdner, filepath.Base(brazil))) {
		t.Error("Original trotz „löschen“ noch da")
	}
	if !gibtEs(kaputt) {
		t.Error("die kaputte Datei ist weg")
	}
	if n := h.api.vobAutoEinreihen(ctx, ""); n != 0 {
		t.Errorf("gescheiterte Datei erneut eingereiht (%d)", n)
	}
	// Das Gedächtnis steht in der Datenbank und überdauert so einen
	// Neustart (früher nach jedem Update alles wieder von vorn) …
	if v := h.st.Setting(ctx, einstVOBAutoAus, ""); !strings.Contains(v, kaputtID) {
		t.Errorf("gescheiterte Datei nicht dauerhaft vermerkt: %q", v)
	}
	// … gilt aber nur für dieselbe Fassung: Wird die Datei ersetzt, kommt
	// sie wieder dran.
	if f, err := os.OpenFile(kaputt, os.O_APPEND|os.O_WRONLY, 0); err == nil {
		_, _ = f.WriteString("neu")
		_ = f.Close()
	}
	if n := h.api.vobAutoEinreihen(ctx, ""); n != 1 {
		t.Errorf("ersetzte Datei nicht wieder eingereiht (%d)", n)
	}
	if z := mkvWarten(t, h, kaputtID); z.Ergebnis != "fehler" {
		t.Fatalf("Kaputt (ersetzt): %+v", z)
	}
	if n := h.api.vobAutoEinreihen(ctx, ""); n != 0 {
		t.Errorf("ersetzte, wieder gescheiterte Datei erneut eingereiht (%d)", n)
	}

	// Ausschalten: nichts mehr.
	umwandlungLesen(t, h, "PUT", `{"vobAutoUmpacken":false}`)
	vobDatei(t, filepath.Join(h.root, "Später (2010).vob"))
	durchlauf()
	if st := mkvStandLesen(t, h); st.Laeuft || len(st.Wartend) > 0 {
		t.Errorf("ausgeschaltet, trotzdem eingereiht: %+v", st)
	}
}

func dateiZuPfad(t *testing.T, h *harness, p string) string {
	t.Helper()
	id, err := h.st.ItemZuPfad(t.Context(), p)
	if err != nil || id == "" {
		return ""
	}
	files, _ := h.st.FilesFor(t.Context(), id)
	for _, f := range files {
		if f.Path == p {
			return f.ID
		}
	}
	return ""
}
