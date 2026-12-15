// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Fälle aus dem Gutachten zum Neu-Kodieren: alles, was einen echten Film
// kosten könnte.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
	"bobcine/internal/store"
	"bobcine/internal/umpacken"
)

// zweiteDatei legt neben f eine zweite Datei mit gleichem Stamm an
// (anderer Inhalt, anderes Format) und hängt sie an denselben Titel.
func zweiteDatei(t *testing.T, h *harness, f *store.MediaFile, endung string) *store.MediaFile {
	t.Helper()
	p := strings.TrimSuffix(f.Path, filepath.Ext(f.Path)) + endung
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "smptebars=size=176x144:rate=25:duration=3",
		"-f", "lavfi", "-i", "sine=duration=3:frequency=880", "-c:v", "mpeg4", "-c:a", "aac", p).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v %s", err, out)
	}
	info, _ := os.Stat(p)
	g := &store.MediaFile{ItemID: f.ItemID, Path: p, SizeBytes: info.Size(), MTime: info.ModTime().Unix(),
		Container: strings.TrimPrefix(endung, "."), DurationMS: 3000, VideoCodec: "mpeg4", Width: 176, Height: 144}
	if err := h.st.UpsertFile(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	return g
}

// pruefenAnhalten: kodierPruefen wartet, bis los geschlossen ist, und
// meldet über drin, welche Datei es prüft.
func pruefenAnhalten(t *testing.T) (drin chan string, los chan struct{}) {
	t.Helper()
	drin, los = make(chan string, 4), make(chan struct{})
	alt := kodierPruefen
	kodierPruefen = func(_ context.Context, _ kodieren.Werkzeuge, _ []helferapi.Spur, _ string, _ int64, _, tmp string) error {
		drin <- tmp
		<-los
		return nil
	}
	t.Cleanup(func() { kodierPruefen = alt })
	return drin, los
}

func wartenBisDa(t *testing.T, p string) {
	t.Helper()
	bisWahr(t, "Datei "+filepath.Base(p), func() bool { return gibtEs(p) })
}

// Zwei Aufträge, gleicher Stamm im selben Ordner (Duo.avi, Duo.mp4), beide
// „ersetzen" nach Duo.mkv: Jeder hat seine eigene vorläufige Datei, keiner
// tauscht das Ergebnis des anderen ein, der zweite bekommt einen freien
// Namen. (Vorher: dieselbe „.Duo.bobcine-tmp.mkv" — Duo.avi wurde durch
// das Ergebnis von Duo.mp4 ersetzt.)
func TestKodierTmpKollision(t *testing.T) {
	h := kodierHarness(t)
	ctx := t.Context()
	_, fA := kodierFilm(t, h, "Duo", "mpeg4")
	fB := zweiteDatei(t, h, fA, ".mp4")
	drin, los := pruefenAnhalten(t)
	anm1, anm2 := h.helferKoppeln("PC1"), h.helferKoppeln("PC2")
	h.kodierEinreihen(`{"fileIds":["` + fA.ID + `","` + fB.ID + `"]}`)
	a1, _ := h.holen(anm1)
	a2, _ := h.holen(anm2)
	if a1 == nil || a2 == nil {
		t.Fatal("kein Auftrag")
	}
	anmA, idA, anmB, idB := anm1, a1.ID, anm2, a2.ID
	if h.auftrag(a1.ID).FileID != fA.ID {
		anmA, idA, anmB, idB = anm2, a2.ID, anm1, a1.ID
	}
	datA, datB := ergebnisBauen(t, fA.Path), ergebnisBauen(t, fB.Path)
	if bytes.Equal(datA, datB) {
		t.Fatal("Ergebnisse gleich")
	}
	h.ergebnisHochladen(anmA, idA, datA, len(datA))
	h.ergebnisHochladen(anmB, idB, datB, len(datB))

	fertigA := make(chan helferapi.FertigAntwort)
	go func() { fertigA <- h.fertig(anmA, idA, datA, "") }()
	tmpA := <-drin // A prüft und hält schwerMu
	fertigB := make(chan helferapi.FertigAntwort)
	go func() { fertigB <- h.fertig(anmB, idB, datB, "") }()
	tmpB := umpacken.TempFuer(fB.Path, idB)
	wartenBisDa(t, tmpB) // B hat sein Ergebnis abgelegt und wartet auf schwerMu
	if tmpA == tmpB {
		t.Fatal("gemeinsame vorläufige Datei")
	}
	if b, _ := os.ReadFile(tmpA); !bytes.Equal(b, datA) {
		t.Fatal("die vorläufige Datei von A wurde angefasst")
	}
	close(los)
	if o := <-fertigA; o.Ergebnis != "fertig" {
		t.Errorf("A: %+v", o)
	}
	if o := <-fertigB; o.Ergebnis != "fertig" {
		t.Errorf("B: %+v", o)
	}
	gA, _ := h.st.File(ctx, fA.ID)
	gB, _ := h.st.File(ctx, fB.ID)
	inA, _ := os.ReadFile(gA.Path)
	inB, _ := os.ReadFile(gB.Path)
	if !bytes.Equal(inA, datA) || !bytes.Equal(inB, datB) {
		t.Fatalf("vertauscht: A=%s (eigenes Ergebnis %v), B=%s (eigenes Ergebnis %v)",
			filepath.Base(gA.Path), bytes.Equal(inA, datA), filepath.Base(gB.Path), bytes.Equal(inB, datB))
	}
	if gA.Path == gB.Path || filepath.Base(gA.Path) != "Duo.mkv" || filepath.Base(gB.Path) != "Duo - HEVC.mkv" {
		t.Errorf("Namen: %s, %s", filepath.Base(gA.Path), filepath.Base(gB.Path))
	}
	for _, k := range []string{korbDatei(t, fA.Path, idA), korbDatei(t, fB.Path, idB)} {
		if !gibtEs(k) {
			t.Errorf("Original fehlt im Papierkorb: %s", filepath.Base(k))
		}
	}
}

// Umpacken von Duo.avi und ein Helfer-Ergebnis für Duo.mp4 gleichzeitig:
// eigene vorläufige Dateien; das Umpacken (das sein Original sofort
// löscht) tauscht nie das fremde Ergebnis ein.
func TestKodierTmpKollisionUmpacken(t *testing.T) {
	h := kodierHarness(t)
	ctx := t.Context()
	_, fA := altFilm(t, h, "Duo", ".avi", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "libmp3lame")
	fA.VideoCodec = "h264"
	_ = h.st.UpsertFile(ctx, fA)
	fB := zweiteDatei(t, h, fA, ".mp4")
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + fB.ID + `"]}`)
	a, _ := h.holen(anm)
	datB := ergebnisBauen(t, fB.Path)
	h.ergebnisHochladen(anm, a.ID, datB, len(datB))

	drin := make(chan struct{}, 1)
	los := make(chan struct{})
	alt := mkvPruefen
	mkvPruefen = func(context.Context, string, *umpacken.Plan, string, int64) error {
		drin <- struct{}{}
		<-los
		return nil
	}
	t.Cleanup(func() { mkvPruefen = alt })
	h.kodierEinreihen(`{"fileIds":["` + fA.ID + `"]}`) // → Umpacken
	<-drin                                             // das Umpacken hält schwerMu
	res := make(chan helferapi.FertigAntwort)
	go func() { res <- h.fertig(anm, a.ID, datB, "") }()
	wartenBisDa(t, umpacken.TempFuer(fB.Path, a.ID))
	if b, _ := os.ReadFile(umpacken.TempFuer(fA.Path, fA.ID)); bytes.Equal(b, datB) {
		t.Fatal("das Ergebnis von Duo.mp4 liegt in der vorläufigen Datei des Umpackens")
	}
	close(los)
	if o := <-res; o.Ergebnis != "fertig" {
		t.Errorf("Helfer: %+v", o)
	}
	bisWahr(t, "Umpacken fertig", func() bool { return !mkvStandLesen(t, h).Laeuft })
	gA, _ := h.st.File(ctx, fA.ID)
	gB, _ := h.st.File(ctx, fB.ID)
	inA, _ := os.ReadFile(gA.Path)
	inB, _ := os.ReadFile(gB.Path)
	if bytes.Equal(inA, datB) || !bytes.Equal(inB, datB) || gA.Path == gB.Path {
		t.Errorf("A=%s (fremdes Ergebnis: %v), B=%s (eigenes: %v)", filepath.Base(gA.Path), bytes.Equal(inA, datB),
			filepath.Base(gB.Path), bytes.Equal(inB, datB))
	}
}

// Abbrechen in der Verwaltung, während der Server prüft: nichts wird
// ausgetauscht, der Helfer erfährt es. (Vorher: Original trotzdem ersetzt.)
func TestKodierAbbrechenWaehrendPruefen(t *testing.T) {
	h := kodierHarness(t)
	ctx := t.Context()
	_, f := kodierFilm(t, h, "Stopp", "mpeg4")
	original, _ := os.ReadFile(f.Path)
	drin, los := pruefenAnhalten(t)
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	a, _ := h.holen(anm)
	dat := ergebnisBauen(t, f.Path)
	h.ergebnisHochladen(anm, a.ID, dat, len(dat))
	res := make(chan helferapi.FertigAntwort)
	go func() { res <- h.fertig(anm, a.ID, dat, "") }()
	<-drin
	// Während der Prüfung meldet sich der Helfer: weiter (die Lease zählt nicht).
	if _, raw := h.helferDo("POST", "/api/v1/helfer/auftraege/"+a.ID+"/puls", jsonVon(helferapi.PulsAnfrage{Schritt: "hochladen"}), anm, nil); !strings.Contains(string(raw), `"weiter":true`) {
		t.Errorf("Puls während der Prüfung: %s", raw)
	}
	if resp, _ := h.do("DELETE", "/api/v1/admin/kodieren/"+a.ID, "", h.tok); resp.StatusCode != 204 {
		t.Fatalf("abbrechen: %d", resp.StatusCode)
	}
	close(los)
	out := <-res
	if out.Ergebnis != "fehler" {
		t.Errorf("Antwort: %+v", out)
	}
	if b := h.auftrag(a.ID); b.Status != store.KodierAbgebrochen {
		t.Errorf("Auftrag: %s", b.Status)
	}
	if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, original) {
		t.Error("Original ersetzt")
	}
	if g, _ := h.st.File(ctx, f.ID); g.Path != f.Path {
		t.Errorf("Datenbank: %s", g.Path)
	}
	if gibtEs(strings.TrimSuffix(f.Path, ".avi")+".mkv") || gibtEs(filepath.Join(filepath.Dir(f.Path), kodierPapierkorb)) ||
		gibtEs(umpacken.TempFuer(f.Path, a.ID)) {
		t.Error("Reste im Ordner")
	}
}

// absturzVorbereiten: ein Auftrag mitten im Austausch („fertig" schon
// gesetzt, Vermerk geschrieben), die neue Datei als tmp.
func absturzVorbereiten(t *testing.T, h *harness, f *store.MediaFile, ziel string) (id, tmp, korb string, neu []byte) {
	t.Helper()
	ctx := t.Context()
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	a, _ := h.holen(anm)
	helfer := h.auftrag(a.ID).HelferID
	neu = ergebnisBauen(t, f.Path)
	tmp = umpacken.TempFuer(f.Path, a.ID)
	if err := os.WriteFile(tmp, neu, 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(tmp)
	_, _ = h.st.KodierUebergang(ctx, a.ID, helfer, store.KodierHelferLaufend, store.KodierPruefen, "", h.api.kodierJetzt())
	_, _ = h.st.KodierUebergang(ctx, a.ID, helfer, []string{store.KodierPruefen}, store.KodierFertig, "", h.api.kodierJetzt())
	ordner := filepath.Join(filepath.Dir(f.Path), kodierPapierkorb)
	_ = os.MkdirAll(ordner, 0o755)
	korb, _ = kodierPapierkorbName(ordner, f.Path, a.ID)
	if err := h.api.kodierVermerkSchreiben(a.ID, kodierVermerkDaten{tmp: tmp, original: f.Path, korb: korb, ziel: ziel,
		datei: f.ID, neuGr: info.Size(), neuZeit: info.ModTime().UnixNano()}); err != nil {
		t.Fatal(err)
	}
	return a.ID, tmp, korb, neu
}

func neustart(t *testing.T, h *harness) {
	t.Helper()
	h.api.kodierVerwaisteAufraeumen()
	h.api.kodierenEinrichten(t.Context())
}

// Absturz zwischen „Original in den Papierkorb" und „neue Datei an den
// Platz" (Original schon eine MKV): Der Start holt das Original zurück.
// (Vorher: neue Datei gelöscht, Original versteckt im Papierkorb.)
func TestKodierAbsturzMKVZurueck(t *testing.T) {
	h := kodierHarness(t)
	_, f := altFilm(t, h, "Kaputt", ".mkv", "-c:v", "mpeg2video", "-c:a", "mp2")
	f.VideoCodec = "mpeg2video"
	_ = h.st.UpsertFile(t.Context(), f)
	original, _ := os.ReadFile(f.Path)
	id, tmp, korb, _ := absturzVorbereiten(t, h, f, f.Path)
	if err := os.Rename(f.Path, korb); err != nil {
		t.Fatal(err)
	}
	neustart(t, h)
	if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, original) {
		t.Fatal("Original nicht zurück an seinem Platz")
	}
	if gibtEs(tmp) || gibtEs(korb) {
		t.Errorf("Reste: tmp=%v korb=%v", gibtEs(tmp), gibtEs(korb))
	}
	if b := h.auftrag(id); b.Status != store.KodierWartet {
		t.Errorf("Auftrag: %s", b.Status)
	}
}

// Absturz nach beiden Umbenennungen (Original schon eine MKV): Die neue,
// geprüfte Datei steht am Platz — sie bleibt, das Original kommt in die
// Liste des Papierkorbs.
func TestKodierAbsturzMKVDurch(t *testing.T) {
	h := kodierHarness(t)
	_, f := altFilm(t, h, "Fast", ".mkv", "-c:v", "mpeg2video", "-c:a", "mp2")
	f.VideoCodec = "mpeg2video"
	_ = h.st.UpsertFile(t.Context(), f)
	id, tmp, korb, neu := absturzVorbereiten(t, h, f, f.Path)
	_ = os.Rename(f.Path, korb)
	_ = os.Rename(tmp, f.Path)
	neustart(t, h)
	if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, neu) || !gibtEs(korb) {
		t.Fatal("neue Datei nicht am Platz oder Original weg")
	}
	if b, _ := os.ReadFile(h.api.kodierPapierkorbListe()); !strings.Contains(string(b), korb) {
		t.Errorf("nicht im Papierkorb vermerkt: %q", b)
	}
	if b := h.auftrag(id); b.Status != store.KodierFertig {
		t.Errorf("Auftrag: %s", b.Status)
	}
}

// AVI → MKV, beide umbenannt, die Datenbank aber noch nicht: zurückrollen —
// das Original an seinen Platz, die neue Datei weg (erst dann).
func TestKodierAbsturzAVIZurueck(t *testing.T) {
	h := kodierHarness(t)
	_, f := kodierFilm(t, h, "Halb", "mpeg4")
	original, _ := os.ReadFile(f.Path)
	ziel := strings.TrimSuffix(f.Path, ".avi") + ".mkv"
	id, tmp, korb, _ := absturzVorbereiten(t, h, f, ziel)
	_ = os.Rename(tmp, ziel)
	_ = os.Rename(f.Path, korb)
	neustart(t, h)
	if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, original) || gibtEs(ziel) || gibtEs(korb) {
		t.Fatalf("original=%v ziel=%v korb=%v", gibtEs(f.Path), gibtEs(ziel), gibtEs(korb))
	}
	if b := h.auftrag(id); b.Status != store.KodierWartet {
		t.Errorf("Auftrag: %s", b.Status)
	}
	// Und wenn die Datenbank schon umgehängt war: abschliessen.
	_, g := kodierFilm(t, h, "Durch", "mpeg4")
	ziel2 := strings.TrimSuffix(g.Path, ".avi") + ".mkv"
	id2, tmp2, korb2, _ := absturzVorbereiten(t, h, g, ziel2)
	_ = os.Rename(tmp2, ziel2)
	_ = os.Rename(g.Path, korb2)
	info, _ := os.Stat(ziel2)
	if err := h.st.DateiUmhaengen(t.Context(), g.ID, g.Path, &store.MediaFile{Path: ziel2, SizeBytes: info.Size(),
		MTime: info.ModTime().Unix(), Container: "mkv"}); err != nil {
		t.Fatal(err)
	}
	neustart(t, h)
	if !gibtEs(ziel2) || !gibtEs(korb2) || gibtEs(g.Path) || h.auftrag(id2).Status != store.KodierFertig {
		t.Errorf("abschliessen: ziel=%v korb=%v original=%v %s", gibtEs(ziel2), gibtEs(korb2), gibtEs(g.Path), h.auftrag(id2).Status)
	}
}

// Papierkorb: Steht derselbe Name zweimal in der Liste (Original
// zurückgeholt, später erneut kodiert), zählt der jüngste Eintrag; und
// gelöscht wird nur die vermerkte Datei. (Vorher: zu früh gelöscht.)
func TestKodierPapierkorbDoppelt(t *testing.T) {
	h := kodierHarness(t)
	ctx := t.Context()
	korb := filepath.Join(t.TempDir(), kodierPapierkorb)
	_ = os.MkdirAll(korb, 0o755)
	p := filepath.Join(korb, "Film.avi")
	_ = os.WriteFile(p, []byte("zweites Original"), 0o644)
	jetzt := h.api.kodierJetzt()
	i64 := func(n int64) string { return strconv.FormatInt(n, 10) }
	_ = os.WriteFile(h.api.kodierPapierkorbListe(), []byte(
		i64(jetzt-15*86400)+"\t"+p+"\n"+i64(jetzt-4*86400)+"\t"+p+"\n"), 0o600)
	if n := h.api.kodierPapierkorbLeeren(ctx); n != 0 || !gibtEs(p) {
		t.Errorf("Original nach 4 statt 14 Tagen gelöscht (%d)", n)
	}

	// Vermerkt mit Grösse und Zeit; dann liegt eine andere Datei dort.
	q := filepath.Join(korb, "Anders.avi")
	_ = os.WriteFile(q, []byte("vermerkt"), 0o644)
	h.api.kodierPapierkorbVermerken(q)
	_ = os.WriteFile(q, []byte("eine ganz andere Datei"), 0o644)
	h.api.jetzt = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
	defer func() { h.api.jetzt = nil }()
	h.api.kodierPapierkorbLeeren(ctx)
	if !gibtEs(q) {
		t.Error("fremde Datei gelöscht")
	}
	// Die Namen im Papierkorb werden nie wiederverwendet.
	a, _ := kodierPapierkorbName(korb, "/m/Film.avi", "k_eins")
	_ = os.WriteFile(a, nil, 0o644)
	b, _ := kodierPapierkorbName(korb, "/m/Film.avi", "k_zwei")
	if a == b || filepath.Base(a) != "Film.k_eins.avi" {
		t.Errorf("%s %s", a, b)
	}
}

// Kleinere Punkte: Name nicht in der Meldung an den Helfer, 503 statt 401
// bei hakender Datenbank, frische Lease nach dem Neustart.
func TestKodierKleinigkeiten(t *testing.T) {
	h := kodierHarness(t)
	ctx := t.Context()
	_, f := kodierFilm(t, h, "Geheimer Name", "mpeg4")
	anm := h.helferKoppeln("PC")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	a, _ := h.holen(anm)
	auftrag := h.auftrag(a.ID)

	// Ziel belegt: die Meldung nennt den Namen nicht.
	fremd := filepath.Join(filepath.Dir(f.Path), "Fremd.mkv")
	_ = os.WriteFile(fremd, []byte("x"), 0o644)
	tmp := umpacken.TempFuer(f.Path, a.ID)
	_ = os.WriteFile(tmp, []byte("neu"), 0o644)
	info, _ := os.Lstat(tmp)
	_, _, err := h.api.kodierAustauschen(ctx, auftrag, auftrag.HelferID, tmp, info, fremd, &store.MediaFile{})
	var af *apiFehler
	if !errors.As(err, &af) || len(af.werte) != 0 || strings.Contains(fehlerText(af), "Fremd") {
		t.Errorf("Meldung: %v", err)
	}
	_ = os.Remove(tmp)

	// Neustart: Die Lease wird erneuert, bevor der Wecker sie verfallen lässt.
	h.api.jetzt = func() time.Time { return time.Now().Add(100 * time.Second) }
	h.api.kodierenEinrichten(ctx)
	h.api.jetzt = func() time.Time { return time.Now().Add(150 * time.Second) }
	h.api.kodierFristen()
	if b := h.auftrag(a.ID); b.Status != store.KodierVergeben || b.Versuche != 0 {
		t.Errorf("nach Neustart verfallen: %+v", b)
	}
	h.api.jetzt = nil

	// Datenbank weg: 503, nicht 401 (sonst entkoppelte sich der Helfer).
	_ = h.st.Close()
	if resp, _ := h.helferDo("POST", helferapi.PfadHallo, jsonVon(helferapi.HalloAnfrage{}), anm, nil); resp.StatusCode != 503 {
		t.Errorf("Datenbank weg: %d", resp.StatusCode)
	}
}

// Das NAS nimmt einen Auftrag, den kein bereiter Helfer nehmen kann
// (hier: dort schon sicher gescheitert) — einen, den einer kann, nicht.
func TestNASNimmtAusgeschlossene(t *testing.T) {
	h := kodierHarness(t)
	nasErsatz(t)
	_, f := kodierFilm(t, h, "Ausgeschlossen", "mpeg4")
	anm := h.helferKoppeln("PC")
	_ = h.st.SetSetting(t.Context(), einstKodierNAS, "immer")
	h.kodierEinreihen(`{"fileIds":["` + f.ID + `"]}`)
	// Der Helfer ist bereit: Das NAS lässt den Auftrag liegen.
	bisWahr(t, "NAS fertig mit Planen", func() bool { l, _ := h.api.nasStand(); return !l })
	a, st := h.holen(anm)
	if st != 200 {
		t.Fatalf("Helfer bekommt den Auftrag nicht: %d", st)
	}
	// Er scheitert sicher daran: Jetzt darf das NAS.
	if resp, _ := h.helferDo("POST", "/api/v1/helfer/auftraege/"+a.ID+"/fehler",
		jsonVon(helferapi.FehlerAnfrage{Text: "Codec unbekannt", Wiederholbar: false}), anm, nil); resp.StatusCode != 204 {
		t.Fatalf("Fehler: %d", resp.StatusCode)
	}
	bisWahr(t, "NAS fertig", func() bool { return h.auftrag(a.ID).Status == store.KodierFertig })
	if b := h.auftrag(a.ID); b.HelferID != store.NASHelfer {
		t.Errorf("Auftrag: %+v", b)
	}
	bisWahr(t, "NAS hört auf", func() bool { l, _ := h.api.nasStand(); return !l })
}
