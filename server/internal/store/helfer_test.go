// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package store

import (
	"errors"
	"sync"
	"testing"
)

// kodierDatei legt einen Film mit einer Datei an.
func kodierDatei(t *testing.T, s *Store, lib *Library, name, codec string) *MediaFile {
	t.Helper()
	ctx := t.Context()
	it := &Item{LibraryID: lib.ID, Kind: "movie", Title: name, Year: 1999}
	if err := s.UpsertItem(ctx, it); err != nil {
		t.Fatal(err)
	}
	f := &MediaFile{ItemID: it.ID, Path: "/m/" + name + ".avi", SizeBytes: 1000, MTime: 10, Container: "avi",
		VideoCodec: codec, DurationMS: 60000}
	if err := s.UpsertFile(ctx, f); err != nil {
		t.Fatal(err)
	}
	return f
}

func kodierAuftragFuer(f *MediaFile, libID string) *KodierAuftrag {
	return &KodierAuftrag{FileID: f.ID, ItemID: f.ItemID, LibraryID: libID, Pfad: f.Path, Groesse: f.SizeBytes,
		MTime: f.MTime, Ziel: "hevc", Original: "ersetzen", Von: f.VideoCodec}
}

func TestHelferTabelle(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	h := &Helfer{Name: "Wohnzimmer-PC", SchluesselHash: "ab", Faehigkeiten: "{}", Erstellt: 5}
	if err := s.HelferAnlegen(ctx, h); err != nil || h.ID == "" {
		t.Fatal(h.ID, err)
	}
	if err := s.HelferUmbenennen(ctx, h.ID, "Büro"); err != nil {
		t.Fatal(err)
	}
	if err := s.HelferPausieren(ctx, h.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.HelferMelden(ctx, h.ID, `{"system":"windows/amd64"}`, true, "vollbild", 77); err != nil {
		t.Fatal(err)
	}
	g, err := s.HelferLesen(ctx, h.ID)
	if err != nil || g.Name != "Büro" || !g.PausiertHier || !g.PausiertDort || g.Grund != "vollbild" || g.Zuletzt != 77 ||
		g.Faehigkeiten != `{"system":"windows/amd64"}` {
		t.Fatalf("%+v %v", g, err)
	}
	if err := s.HelferUmbenennen(ctx, "gibtsnicht", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unbekannt: %v", err)
	}
	if l, _ := s.HelferListe(ctx); len(l) != 1 {
		t.Errorf("Liste %+v", l)
	}

	// Löschen gibt den laufenden Auftrag frei, ohne Versuch zu zählen.
	lib, _ := s.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	f := kodierDatei(t, s, lib, "Alt", "mpeg4")
	a := kodierAuftragFuer(f, lib.ID)
	if ok, err := s.KodierEinreihen(ctx, a); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if v, err := s.KodierVergeben(ctx, h.ID, 100, 220, nil); err != nil || v == nil || v.ID != a.ID {
		t.Fatalf("vergeben %+v %v", v, err)
	}
	frei, err := s.HelferLoeschen(ctx, h.ID, 130)
	if err != nil || len(frei) != 1 {
		t.Fatal(frei, err)
	}
	if b, _ := s.KodierLesen(ctx, a.ID); b.Status != KodierWartet || b.HelferID != "" || b.Versuche != 0 {
		t.Errorf("nach Löschen: %+v", b)
	}
	if _, err := s.HelferLesen(ctx, h.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Helfer noch da: %v", err)
	}
}

// Höchstens ein offener Auftrag je Datei; zwei Helfer, die gleichzeitig
// holen, bekommen nie denselben.
func TestKodierVergebenOhneDoppel(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	lib, _ := s.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	var dateien []*MediaFile
	for _, n := range []string{"Eins", "Zwei", "Drei", "Vier", "Fuenf", "Sechs"} {
		dateien = append(dateien, kodierDatei(t, s, lib, n, "mpeg4"))
	}
	for _, f := range dateien {
		if ok, err := s.KodierEinreihen(ctx, kodierAuftragFuer(f, lib.ID)); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if ok, _ := s.KodierEinreihen(ctx, kodierAuftragFuer(dateien[0], lib.ID)); ok {
		t.Error("zweiter offener Auftrag für dieselbe Datei")
	}

	var mu sync.Mutex
	gesehen := map[string]string{}
	var wg sync.WaitGroup
	for _, helfer := range []string{"h1", "h2", "h3"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				a, err := s.KodierVergeben(ctx, helfer, 100, 220, nil)
				if err != nil {
					t.Error(err)
					return
				}
				if a == nil {
					return
				}
				mu.Lock()
				if anderer, da := gesehen[a.ID]; da {
					t.Errorf("Auftrag %s doppelt vergeben (%s und %s)", a.ID, anderer, helfer)
				}
				gesehen[a.ID] = helfer
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(gesehen) != len(dateien) {
		t.Errorf("vergeben: %d von %d", len(gesehen), len(dateien))
	}
}

// Priorität vor Alter, passt filtert, Puls nur für den Besitzer.
func TestKodierPrioritaetUndPuls(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	lib, _ := s.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	alt := kodierAuftragFuer(kodierDatei(t, s, lib, "Alt", "mpeg4"), lib.ID)
	alt.Erstellt = 1
	neu := kodierAuftragFuer(kodierDatei(t, s, lib, "Neu", "wmv3"), lib.ID)
	neu.Erstellt = 2
	gross := kodierAuftragFuer(kodierDatei(t, s, lib, "Gross", "wmv3"), lib.ID)
	gross.Erstellt, gross.Groesse = 0, 1<<40
	for _, a := range []*KodierAuftrag{alt, neu, gross} {
		_, _ = s.KodierEinreihen(ctx, a)
	}
	if err := s.KodierPrioritaet(ctx, neu.ID, 1, 3); err != nil {
		t.Fatal(err)
	}
	klein := func(a *KodierAuftrag) bool { return a.Groesse < 1<<30 }
	if a, _ := s.KodierVergeben(ctx, "h1", 10, 130, klein); a == nil || a.ID != neu.ID {
		t.Fatalf("zuerst die höhere Priorität: %+v", a)
	}
	if a, _ := s.KodierVergeben(ctx, "h1", 10, 130, klein); a == nil || a.ID != alt.ID {
		t.Fatalf("dann der ältere, der passt: %+v", a)
	}
	if a, _ := s.KodierVergeben(ctx, "h1", 10, 130, klein); a != nil {
		t.Fatalf("der zu grosse passt nicht: %+v", a)
	}
	if ok, _ := s.KodierPuls(ctx, neu.ID, "h2", KodierKodiert, 0.5, 60, "nvenc", 200, 20); ok {
		t.Error("Puls eines fremden Helfers angenommen")
	}
	if ok, _ := s.KodierPuls(ctx, neu.ID, "h1", KodierKodiert, 0.5, 60, "nvenc", 200, 20); !ok {
		t.Error("Puls abgelehnt")
	}
	b, _ := s.KodierLesen(ctx, neu.ID)
	if b.Status != KodierKodiert || b.Anteil != 0.5 || b.RestSek != 60 || b.Verfahren != "nvenc" || b.LeaseBis != 200 {
		t.Errorf("nach Puls: %+v", b)
	}
	if l, _ := s.KodierLaufendVon(ctx, "h1"); l == nil || (l.ID != neu.ID && l.ID != alt.ID) {
		t.Errorf("laufend: %+v", l)
	}
	// Abgebrochen: Puls nicht mehr möglich.
	if ok, _ := s.KodierStatus(ctx, neu.ID, "", KodierAbgebrochen, "", 30); !ok {
		t.Fatal("abbrechen")
	}
	if ok, _ := s.KodierPuls(ctx, neu.ID, "h1", KodierKodiert, 0.6, 50, "", 260, 31); ok {
		t.Error("Puls nach Abbruch angenommen")
	}
	if n, _ := s.KodierNaechsteFrist(ctx); n != 130 {
		t.Errorf("nächste Frist %d", n)
	}
}

// Lease abgelaufen: zurück, ein Versuch mehr; nach dem dritten Fehler.
func TestKodierLeaseAbgelaufen(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	lib, _ := s.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	a := kodierAuftragFuer(kodierDatei(t, s, lib, "Alt", "mpeg4"), lib.ID)
	_, _ = s.KodierEinreihen(ctx, a)
	jetzt := int64(1000)
	for runde := 1; runde <= KodierHoechstVersuche; runde++ {
		if v, _ := s.KodierVergeben(ctx, "h1", jetzt, jetzt+120, nil); v == nil {
			t.Fatalf("Runde %d: nicht vergeben", runde)
		}
		if ids, _ := s.KodierAbgelaufen(ctx, jetzt+60, "weg", "zu oft"); len(ids) != 0 {
			t.Fatalf("zu früh abgelaufen: %v", ids)
		}
		ids, err := s.KodierAbgelaufen(ctx, jetzt+121, "weg", "zu oft")
		if err != nil || len(ids) != 1 {
			t.Fatalf("Runde %d: %v %v", runde, ids, err)
		}
		b, _ := s.KodierLesen(ctx, a.ID)
		want := KodierWartet
		if runde == KodierHoechstVersuche {
			want = KodierFehler
		}
		if b.Status != want || b.Versuche != runde || b.HelferID != "" {
			t.Fatalf("Runde %d: %+v", runde, b)
		}
		jetzt += 1000
	}
	if b, _ := s.KodierLesen(ctx, a.ID); b.Fehler != "zu oft" {
		t.Errorf("Fehlertext %q", b.Fehler)
	}
	// Neu starten: null Versuche; dabei ein zweiter offener Auftrag → Fehler.
	if err := s.KodierNeuStarten(ctx, a.ID, jetzt); err != nil {
		t.Fatal(err)
	}
	if err := s.KodierNeuStarten(ctx, a.ID, jetzt); !errors.Is(err, ErrKodierNichtErledigt) {
		t.Errorf("wartenden neu starten: %v", err)
	}
	if b, _ := s.KodierLesen(ctx, a.ID); b.Status != KodierWartet || b.Versuche != 0 || b.Fehler != "" {
		t.Errorf("neu gestartet: %+v", b)
	}
	_, _ = s.KodierStatus(ctx, a.ID, "", KodierAbgebrochen, "", jetzt)
	zweit := kodierAuftragFuer(&MediaFile{ID: a.FileID, ItemID: a.ItemID, Path: a.Pfad}, lib.ID)
	if ok, _ := s.KodierEinreihen(ctx, zweit); !ok {
		t.Fatal("nach Abbruch neu einreihen")
	}
	if err := s.KodierNeuStarten(ctx, a.ID, jetzt); !errors.Is(err, ErrKodierSchonOffen) {
		t.Errorf("zweiter offener: %v", err)
	}
	// Erledigtes entfernen, Wartendes nicht.
	if err := s.KodierLoeschen(ctx, zweit.ID); !errors.Is(err, ErrKodierNichtErledigt) {
		t.Errorf("wartenden entfernt: %v", err)
	}
	if err := s.KodierLoeschen(ctx, a.ID); err != nil {
		t.Error(err)
	}
	if err := s.KodierLoeschen(ctx, "gibtsnicht"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}

// Neustart des Servers: Geprüftes und vom NAS Gerechnetes kommt zurück,
// Helfer-Aufträge mit gültiger Lease laufen weiter. Alte erledigte
// verschwinden nach 30 Tagen.
func TestKodierNeustartUndAufraeumen(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	lib, _ := s.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	var ids []string
	for _, n := range []string{"A", "B", "C", "D"} {
		a := kodierAuftragFuer(kodierDatei(t, s, lib, n, "mpeg4"), lib.ID)
		_, _ = s.KodierEinreihen(ctx, a)
		ids = append(ids, a.ID)
	}
	_, _ = s.KodierVergeben(ctx, "h1", 10, 130, func(a *KodierAuftrag) bool { return a.ID == ids[0] })
	_, _ = s.KodierVergeben(ctx, "h1", 10, 130, func(a *KodierAuftrag) bool { return a.ID == ids[1] })
	_, _ = s.KodierStatus(ctx, ids[1], "h1", KodierPruefen, "", 20)
	_, _ = s.KodierVergeben(ctx, NASHelfer, 10, 0, func(a *KodierAuftrag) bool { return a.ID == ids[2] })
	zurueck, err := s.KodierNachNeustart(ctx, "neu", "zu oft", 30)
	if err != nil || len(zurueck) != 2 {
		t.Fatal(zurueck, err)
	}
	if b, _ := s.KodierLesen(ctx, ids[0]); b.Status != KodierVergeben {
		t.Errorf("Helfer-Auftrag: %+v", b)
	}
	// Das NAS hat keine Lease: nie abgelaufen.
	_, _ = s.KodierVergeben(ctx, NASHelfer, 10, 0, func(a *KodierAuftrag) bool { return a.ID == ids[3] })
	if abg, _ := s.KodierAbgelaufen(ctx, 1000, "", ""); len(abg) != 1 || abg[0] != ids[0] {
		t.Errorf("abgelaufen: %v", abg)
	}
	_, _ = s.KodierStatus(ctx, ids[3], NASHelfer, KodierFertig, "", 40)
	if z, _ := s.KodierZaehler(ctx); z[KodierFertig] != 1 || z[KodierWartet] != 3 {
		t.Errorf("Zähler %v", z)
	}
	if m, _ := s.KodierDateienMitAuftrag(ctx); len(m) != 4 {
		t.Errorf("Dateien mit Auftrag: %v", m)
	}
	if n, _ := s.KodierAufraeumen(ctx, 41); n != 1 {
		t.Errorf("aufgeräumt: %d", n)
	}
	if n, _ := s.KodierWartende(ctx); n != 3 {
		t.Errorf("wartend: %d", n)
	}
}

// Kandidaten nach Bildcodec, Liste mit Titeln und Helfernamen.
func TestDateienMitBildcodecUndListe(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	lib, _ := s.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	alt := kodierDatei(t, s, lib, "Alt", "MPEG4")
	_ = kodierDatei(t, s, lib, "Modern", "h264")
	codecs, _ := s.BildCodecs(ctx)
	if len(codecs) != 2 {
		t.Errorf("Codecs %v", codecs)
	}
	d, err := s.DateienMitBildcodec(ctx, CodecAuswahl{Codecs: []string{"mpeg4"}})
	if err != nil || len(d) != 1 || d[0].FileID != alt.ID || d[0].Codec != "mpeg4" || d[0].Titel != "Alt" || d[0].DauerMS != 60000 {
		t.Fatalf("%+v %v", d, err)
	}
	if d, _ := s.DateienMitBildcodec(ctx, CodecAuswahl{FileIDs: []string{alt.ID}}); len(d) != 1 {
		t.Errorf("nach Kennung: %+v", d)
	}
	if d, _ := s.DateienMitBildcodec(ctx, CodecAuswahl{ItemID: alt.ItemID}); len(d) != 1 {
		t.Errorf("nach Titel: %+v", d)
	}
	if d, _ := s.DateienMitBildcodec(ctx, CodecAuswahl{Codecs: []string{}}); len(d) != 0 {
		t.Errorf("leere Auswahl: %+v", d)
	}
	h := &Helfer{Name: "Wohnzimmer-PC", SchluesselHash: "x", Faehigkeiten: "{}"}
	_ = s.HelferAnlegen(ctx, h)
	a := kodierAuftragFuer(alt, lib.ID)
	_, _ = s.KodierEinreihen(ctx, a)
	_, _ = s.KodierVergeben(ctx, h.ID, 1, 200, nil)
	l, err := s.KodierListe(ctx, 50)
	if err != nil || len(l) != 1 || l[0].Titel != "Alt" || l[0].Jahr != 1999 || l[0].HelferName != "Wohnzimmer-PC" ||
		l[0].JetztPfad != alt.Path || l[0].Von != "MPEG4" {
		t.Fatalf("%+v %v", l, err)
	}
}

// Übergänge nur aus den erlaubten Zuständen: Zweimal „fertig" läuft nicht
// zweimal los, Abbrechen während der Prüfung hält den Austausch auf.
func TestKodierUebergang(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	lib, _ := s.CreateLibrary(ctx, "Filme", "movie", "/m", "de")
	a := kodierAuftragFuer(kodierDatei(t, s, lib, "Alt", "mpeg4"), lib.ID)
	_, _ = s.KodierEinreihen(ctx, a)
	_, _ = s.KodierVergeben(ctx, "h1", 10, 130, nil)
	if ok, _ := s.KodierUebergang(ctx, a.ID, "h2", KodierHelferLaufend, KodierPruefen, "", 20); ok {
		t.Error("fremder Helfer")
	}
	if ok, _ := s.KodierUebergang(ctx, a.ID, "h1", KodierHelferLaufend, KodierPruefen, "", 20); !ok {
		t.Fatal("pruefen")
	}
	if ok, _ := s.KodierUebergang(ctx, a.ID, "h1", KodierHelferLaufend, KodierPruefen, "", 21); ok {
		t.Error("pruefen → pruefen")
	}
	_, _ = s.KodierStatus(ctx, a.ID, "", KodierAbgebrochen, "", 22)
	if ok, _ := s.KodierUebergang(ctx, a.ID, "h1", []string{KodierPruefen}, KodierFertig, "", 23); ok {
		t.Error("abgebrochen → fertig")
	}
	// Neustart: Leases frisch.
	b := kodierAuftragFuer(kodierDatei(t, s, lib, "Neu", "mpeg4"), lib.ID)
	_, _ = s.KodierEinreihen(ctx, b)
	_, _ = s.KodierVergeben(ctx, "h1", 10, 130, nil)
	if err := s.KodierLeasesErneuern(ctx, 500); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.KodierLesen(ctx, b.ID); g.LeaseBis != 500 {
		t.Errorf("Lease %d", g.LeaseBis)
	}
}
