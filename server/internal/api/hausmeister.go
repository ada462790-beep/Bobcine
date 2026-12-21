// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bobcine/internal/scan"
	"bobcine/internal/store"
)

// Der Hausmeister hält die Bibliotheken von selbst aktuell.
//
// Kommen neue Filme oder Folgen in die Ordner, sollen sie von allein
// auftauchen — samt Beschreibung, Poster und Hintergrund. Bisher musste
// jemand auf „Prüfen" drücken, und was er nicht prüfte, blieb unsichtbar.
//
// Jede Bibliothek hat ein Intervall (Vorgabe: täglich um 4 Uhr). Der
// Hausmeister sieht jede Minute nach, was fällig ist, und arbeitet es
// eines nach dem anderen ab — nie zwei Durchläufe gleichzeitig, und nie
// einen zweiten für dieselbe Bibliothek, solange der erste läuft. Das ist
// Rücksicht auf ein NAS mit schwachem Prozessor: ein Durchlauf, dazu
// FFprobe je Datei, ist genug. Läuft dabei eine Wiedergabe, die
// umgewandelt wird, bremst der Durchlauf von selbst (siehe scan.Bremse).

// arbeitMu stellt sicher, dass Durchläufe und Metadaten nacheinander
// laufen — egal, ob der Hausmeister oder ein Knopf sie anstösst. Wer
// zuerst wartet, kommt zuerst dran (faireSperre).
//
// Echte Gleichzeitigkeit je Bibliothek gibt es bewusst nicht: Nach jedem
// Durchlauf räumt Bobcine bibliotheksübergreifend auf (Filme ohne Datei,
// leere Folgen, Filmreihen) — liefe daneben ein zweiter Durchlauf, sähe
// das Aufräumen dessen eben angelegte Titel, bevor ihre Dateien
// eingetragen sind. Und auf einem NAS sind zwei FFprobe-Durchläufe auf
// denselben Platten nicht schneller als einer.
var arbeitMu faireSperre

// faireSperre ist eine Sperre, die der Reihe nach vergibt.
//
// sync.Mutex verspricht keine Reihenfolge: Die Metadaten holen sich die
// Sperre in Häppchen zu 50 Titeln immer wieder neu, und ein wartender
// Durchlauf einer anderen Bibliothek konnte dazwischen leer ausgehen —
// ein schneller Film-Durchlauf wartete hinter einer langen Serie samt
// allen ihren Metadaten. Hier kommt dran, wer am längsten wartet.
type faireSperre struct {
	mu     sync.Mutex
	belegt bool
	warte  []chan struct{}
}

func (f *faireSperre) Lock() {
	f.mu.Lock()
	if !f.belegt {
		f.belegt = true
		f.mu.Unlock()
		return
	}
	c := make(chan struct{})
	f.warte = append(f.warte, c)
	f.mu.Unlock()
	<-c // die Sperre wird direkt übergeben, belegt bleibt true
}

func (f *faireSperre) Unlock() {
	f.mu.Lock()
	if len(f.warte) > 0 {
		c := f.warte[0]
		f.warte = f.warte[1:]
		f.mu.Unlock()
		close(c)
		return
	}
	f.belegt = false
	f.mu.Unlock()
}

// Wartende: wie viele gerade auf die Sperre warten.
func (f *faireSperre) Wartende() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.warte)
}

// wartend: Bibliotheken, deren „Prüfen" angenommen ist, die aber warten,
// bis eine andere fertig ist. Ohne das sah ein Klick auf „Prüfen" aus, als
// passiere nichts — der Durchlauf hing still an arbeitMu.
//
// Je Bibliothek wartet höchstens ein Auftrag (*auftrag). Angemeldet wird
// mit LoadOrStore — Nachsehen und Eintragen in einem Schritt; früher lagen
// Load und Store auseinander, und zwei schnelle Klicks reihten zwei
// Durchläufe ein. Wer drankommt, trägt nur seinen eigenen Auftrag aus
// (CompareAndDelete): Früher löschte der erste den Merker der Bibliothek
// und damit den eines anderen, der noch wartete.
var wartend sync.Map

// inArbeit: Bibliotheken, deren Durchlauf (samt Metadaten und Aufräumen
// danach) gerade läuft. Der Scanner allein weiss nur vom Einlesen.
var inArbeit sync.Map

type auftrag struct{ _ byte } // nur seine Adresse zählt

// anmelden reiht einen Durchlauf für die Bibliothek ein — oder sagt
// false, wenn schon einer wartet.
func anmelden(libraryID string) (*auftrag, bool) {
	a := &auftrag{}
	if _, schon := wartend.LoadOrStore(libraryID, a); schon {
		return nil, false
	}
	return a, true
}

// laeuftOderWartet: Für diese Bibliothek ist schon etwas unterwegs.
func (s *Server) laeuftOderWartet(libraryID string) bool {
	_, w := wartend.Load(libraryID)
	_, l := inArbeit.Load(libraryID)
	return w || l || s.scanner.Running(libraryID)
}

// nachholenMu: Was nur nachgetragen wird (Zeiträume, IMDb, Rotten
// Tomatoes), läuft ausserhalb von arbeitMu und höchstens einmal zugleich.
// Hunderte Abfragen bei TMDb und OMDb sollen keinen Durchlauf aufhalten.
var nachholenMu sync.Mutex

// Durchlauf prüft eine Bibliothek und holt danach die Metadaten. Das ist
// der eine Weg, den „Prüfen", „Anlegen" und der Hausmeister gemeinsam
// nehmen.
//
// Wartet für die Bibliothek schon ein Durchlauf, kommt kein zweiter dazu:
// Der wartende sieht ohnehin alles, was bis zu seinem Beginn dazukommt.
func (s *Server) Durchlauf(ctx context.Context, lib store.Library, vonSelbst bool) {
	if a, ok := anmelden(lib.ID); ok {
		s.durchlaufMitAuftrag(ctx, lib, vonSelbst, a)
	}
}

func (s *Server) durchlaufMitAuftrag(ctx context.Context, lib store.Library, vonSelbst bool, a *auftrag) {
	arbeitMu.Lock()
	inArbeit.Store(lib.ID, true)
	wartend.CompareAndDelete(lib.ID, a)
	// Fährt Bobcine gerade herunter, fängt nichts Neues mehr an.
	if ctx.Err() == nil {
		s.durchlaufGesperrt(ctx, lib, vonSelbst)
	}
	inArbeit.Delete(lib.ID)
	arbeitMu.Unlock()
	if !vonSelbst {
		// Von Hand geprüft: Der Rückzug des Hausmeisters beginnt von vorn.
		vonHandGeprueft.Store(lib.ID, time.Now())
	}
	if ctx.Err() == nil {
		go s.nachholen(ctx)
	}
}

// Nacheinander führt fn unter der Arbeitssperre aus — wie einen
// Durchlauf. Metadaten holen und Filmreihen bilden liefen sonst neben
// einem Durchlauf her: doppelte Anfragen bei TMDb, zwei Downloads ins
// selbe Bild, und der Stand in der Verwaltung zeigte mal den einen, mal
// den anderen.
func (s *Server) Nacheinander(ctx context.Context, fn func(context.Context)) {
	arbeitMu.Lock()
	defer arbeitMu.Unlock()
	if ctx.Err() == nil {
		fn(ctx)
	}
}

// ArbeitAbwarten wartet beim Herunterfahren, bis laufende Durchläufe,
// Metadaten und Nachträge aufgehört haben — höchstens so lange wie
// angegeben. Vorher muss der Kontext dieser Arbeit beendet sein (main),
// sonst wartet es nur auf das natürliche Ende. Danach schliesst main die
// Datenbank; ohne das Warten lief ein Durchlauf noch in eine
// geschlossene Datenbank hinein.
func (s *Server) ArbeitAbwarten(hoechstens time.Duration) bool {
	fertig := make(chan struct{})
	go func() {
		arbeitMu.Lock()
		arbeitMu.Unlock() // nur warten, bis sie frei ist
		nachholenMu.Lock()
		nachholenMu.Unlock()
		// Und was über begleitet läuft (Hintergrund-Durchgang,
		// Zusammenführen, Durchlauf danach).
		<-s.begleiter.alleFertig()
		close(fertig)
	}()
	select {
	case <-fertig:
		return true
	case <-time.After(hoechstens):
		return false
	}
}

func (s *Server) nachholen(ctx context.Context) {
	m := s.metaR()
	if m == nil || !nachholenMu.TryLock() {
		return
	}
	defer nachholenMu.Unlock()
	m.SerienZeitraeumeNachholen(ctx, 200)
	m.SerienFreigabenNachholen(ctx, 200)
	m.SerienWertungenNachholen(ctx, 300)
	m.TomatenNachholen(ctx, 300)
	// Poster, deren Download scheiterte, beim nächsten Mal nachholen.
	m.PosterNachholen(ctx, 100)
	// Besetzung nur aus der NFO (ohne Bilder, falsche Reihenfolge): mit
	// TMDb zusammenlegen — einige hundert je Lauf, bis alle durch sind.
	m.BesetzungNachholen(ctx, 400)
}

func (s *Server) durchlaufGesperrt(ctx context.Context, lib store.Library, vonSelbst bool) {
	if vonSelbst {
		ctx = scan.VonSelbst(ctx)
	}
	if _, err := s.scanner.Scan(ctx, lib); err != nil {
		s.log.Error("scan", "library", lib.Name, "err", err)
		return
	}
	if s.metaR() != nil && s.metaR().Ready() {
		res, err := s.metaR().ResolvePending(ctx, lib.ID, 500)
		if err != nil {
			s.log.Error("metadaten", "library", lib.Name, "err", err)
		} else if res != nil && res.Checked >= 500 {
			// Mehr als ein Häppchen wartet (eine grosse Serien-Mediathek hat
			// tausende Folgen): den Rest gleich danach im Hintergrund holen,
			// nicht erst in den nächsten Nächten zu je 500.
			s.metadatenImHintergrund(lib.ID)
		}
	}
	// Leere Doppel von Serien aus älteren Fassungen gehen in
	// der Serie mit den Dateien auf — samt dem Stand der Leute.
	if n, err := s.st.SerienZusammenfuehren(ctx); err == nil && n > 0 {
		s.st.Log(ctx, "info", "scan", fmt.Sprintf("%d doppelte Serien zusammengeführt", n))
	}
	if n, err := s.st.FilmeOhneDatei(ctx); err == nil && n > 0 {
		s.st.Log(ctx, "info", "scan", fmt.Sprintf("%d Filme ohne Datei entfernt", n))
	}
	// Leere Folgen (Geisterfolgen älterer Fassungen) und leere Staffeln.
	if n, err := s.st.FolgenOhneDatei(ctx); err == nil && n > 0 {
		s.st.Log(ctx, "info", "scan", fmt.Sprintf("%d leere Folgen oder Staffeln entfernt", n))
	}
	s.ReihenBilden(ctx)
	// Viele neue Zeilen: Statistik für den Abfrageplaner nachführen
	// (store.Optimieren) — sonst wählt er für manche Abfragen den falschen Index.
	if err := s.st.Optimieren(ctx); err != nil {
		s.log.Warn("statistik", "err", err)
	}
	s.verwaisteBilderWeg(ctx)
	// Neue Dateien: Vorschaubilder und Untertitel vorbereiten (hintergrund.go).
	s.hintergrundAnstossen()
	// Neue Dateien: fehlende Untertitel beim nächsten Blick holen
	// (untertitel_auto.go).
	s.untertitelAnstossen()
	// Poster und Hintergründe in den gängigen Breiten verkleinern, solange
	// die Platten laufen (bildgroesse.go: bilderAufVorrat).
	s.bilderAufVorrat()
	// Ist ein gewünschter Titel jetzt da, schliesst sich der Wunsch selbst.
	if n, err := s.st.WuenscheErfuellenFuer(ctx, s.wunschSicht); err == nil && n > 0 {
		s.st.Log(ctx, "info", "wuensche", fmt.Sprintf("%d Wunsch/Wünsche von selbst erfüllt", n))
	}
	// Vorgemerkte Bewertungen aus einem IMDb-Export (imdb_import.go).
	s.vorgemerkteEinloesen(ctx)
	// „VOB-Dateien automatisch in MKV umpacken" (vob_auto.go): nur
	// einreihen — umgepackt wird im Hintergrund, nach diesem Durchlauf.
	s.vobAutoEinreihen(ctx, lib.ID)
	// „Alte Filme automatisch neu kodieren" (kodier_verwaltung.go), dazu
	// den Papierkorb der Originale leeren und alte Aufträge löschen.
	s.kodierAutoEinreihen(ctx, lib.ID)
	s.kodierWartung(ctx)
	// Protokoll kürzen, verlorene Geräte abmelden — jetzt, wo die Platten
	// ohnehin laufen, höchstens alle sechs Stunden.
	wartungFaellig(ctx, s.st)
}

// Aufbewahrung: Protokollzeilen 14 Tage (die Fehler darin, die ein
// späteres Update überholt hat, stehen als Info da — updateFehlerErledigen),
// der Verlauf der Updates 50 Einträge, Anmeldungen von Geräten, die ein
// halbes Jahr nicht da waren, verfallen.
const (
	protokollAufbewahren = 14 * 24 * time.Hour
	geraeteAufbewahren   = 180 * 24 * time.Hour
	wartungAbstand       = 6 * time.Hour
)

var wartungZuletzt struct {
	sync.Mutex
	um time.Time
}

// WartungJetzt kürzt das Protokoll und meldet verlorene Geräte ab (beim
// Start, aus main).
func WartungJetzt(ctx context.Context, st *store.Store) {
	wartungZuletzt.Lock()
	wartungZuletzt.um = time.Now()
	wartungZuletzt.Unlock()
	_ = st.TrimLog(ctx, protokollAufbewahren)
	// Ein Gerät, das ein halbes Jahr nicht da war, ist meist verloren,
	// verkauft oder ersetzt. Seine Anmeldung gilt dann nicht mehr.
	_ = st.AlteGeraeteAbmelden(ctx, geraeteAufbewahren)
}

// wartungFaellig: WartungJetzt, wenn die letzte länger als wartungAbstand
// her ist — nach einem Durchlauf, nie in festen Abständen.
func wartungFaellig(ctx context.Context, st *store.Store) {
	wartungZuletzt.Lock()
	faellig := time.Since(wartungZuletzt.um) >= wartungAbstand
	wartungZuletzt.Unlock()
	if faellig {
		WartungJetzt(ctx, st)
	}
}

// vonHandGeprueft: Bibliotheken, die seit dem letzten Blick des
// Hausmeisters von Hand geprüft wurden, mit der Zeit — dann beginnt sein
// Rückzug (versuch) von vorn.
var vonHandGeprueft sync.Map // Kennung → time.Time

// versuch: der letzte Durchlauf, den der Hausmeister für eine Bibliothek
// anstiess, und wie oft hintereinander „zuletzt geprüft" dabei nicht
// weiterrückte.
type versuch struct {
	um       time.Time
	vorher   *time.Time
	versuche int
}

// rueckzugAbstaende: Ging ein Durchlauf schief, ohne dass „zuletzt
// geprüft" weiterrückte (Lesefehler, unlesbare Ordner, Datenbank
// gesperrt), ist die Bibliothek eine Minute später wieder fällig. Dann
// nicht jede Minute neu über die ganze Sammlung, sondern nach 15 Minuten,
// einer Stunde, vier Stunden — danach erst wieder zur nächsten regulären
// Planzeit. Früher ging es fest alle 15 Minuten weiter; bei dauerhaft
// unlesbaren Ordnern liefen die Platten so rund um die Uhr.
var rueckzugAbstaende = []time.Duration{15 * time.Minute, time.Hour, 4 * time.Hour}

func gleicheZeit(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

// nochWarten sagt, ob der Hausmeister eine fällige Bibliothek nach einem
// gescheiterten Versuch v noch nicht wieder anfassen soll.
func nochWarten(v versuch, da bool, lib store.Library, jetzt time.Time) bool {
	if !da || v.versuche == 0 || !gleicheZeit(v.vorher, lib.ScannedAt) {
		return false // erster Versuch, oder „zuletzt geprüft" rückte weiter
	}
	if i := v.versuche - 1; i < len(rueckzugAbstaende) {
		return jetzt.Sub(v.um) < rueckzugAbstaende[i]
	}
	return !store.FaelligSeit(lib, v.um, jetzt)
}

// naechsterVersuch: was sich der Hausmeister merkt, wenn er jetzt einen
// Durchlauf anstösst.
func naechsterVersuch(v versuch, da bool, lib store.Library, jetzt time.Time) versuch {
	n := 1
	if da && v.versuche > 0 && gleicheZeit(v.vorher, lib.ScannedAt) {
		n = v.versuche + 1
	}
	return versuch{um: jetzt, vorher: lib.ScannedAt, versuche: n}
}

// Hausmeister läuft, bis der Zusammenhang endet.
func (s *Server) Hausmeister(ctx context.Context) {
	// Nicht sofort beim Start: erst soll der Server erreichbar sein.
	select {
	case <-time.After(90 * time.Second):
	case <-ctx.Done():
		return
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	versucht := map[string]versuch{}
	for {
		faellig, err := s.st.Faellig(ctx)
		if err == nil {
			for _, lib := range faellig {
				if ctx.Err() != nil {
					return
				}
				// Von Hand geprüft und noch immer fällig (also gescheitert):
				// zählt als erster Versuch, der Rückzug beginnt von vorn.
				if um, ok := vonHandGeprueft.LoadAndDelete(lib.ID); ok {
					versucht[lib.ID] = versuch{um: um.(time.Time), vorher: lib.ScannedAt, versuche: 1}
				}
				if s.laeuftOderWartet(lib.ID) || pfadPruefen(lib.Path) != nil {
					// Fehlt die Platte, wird nicht gewartet, sondern beim
					// nächsten Mal neu geschaut — und die Zeile in der
					// Verwaltung sagt derweil, was los ist.
					continue
				}
				v, da := versucht[lib.ID]
				jetzt := time.Now()
				if nochWarten(v, da, lib, jetzt) {
					continue
				}
				versucht[lib.ID] = naechsterVersuch(v, da, lib, jetzt)
				// Der geplante Durchlauf zur festen Uhrzeit (Vorgabe 4 Uhr)
				// ist der Nachtlauf — höchstens einmal am Tag.
				if lib.ScanAt != "" && lib.ScannedAt != nil {
					s.Nachtlauf(ctx, jetzt)
				}
				s.Durchlauf(ctx, lib, true)
			}
		}
		// Bewertungen an TMDb und Trakt: liegen gebliebenes Senden, das
		// tägliche Holen (abgleich_lauf.go) — nur Netz und Datenbank.
		s.abgleichTick(ctx)
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}

// nachtlaufAbstand: so lange nach einem Nachtlauf kommt keiner mehr —
// auch wenn mehrere Bibliotheken zu verschiedenen Uhrzeiten prüfen.
const nachtlaufAbstand = 12 * time.Hour

// Nachtlauf räumt einmal am Tag auf, bevor der geplante Durchlauf beginnt
// (store/nachtlauf.go): erfüllte Wünsche weg, die Neuigkeiten beginnen von
// vorn. Kein eigener Wecker — er hängt am Durchlauf, der die Platten
// ohnehin weckt. true, wenn er gelaufen ist.
func (s *Server) Nachtlauf(ctx context.Context, jetzt time.Time) bool {
	if z := s.st.NachtlaufZuletzt(ctx); !z.IsZero() && jetzt.Sub(z) < nachtlaufAbstand {
		return false
	}
	if err := s.st.NachtlaufMerken(ctx, jetzt); err != nil {
		s.log.Warn("nachtlauf", "err", err)
		return false
	}
	if n, err := s.st.ErfuellteWuenscheAbraeumen(ctx); err != nil {
		s.log.Warn("nachtlauf: wünsche", "err", err)
	} else if n > 0 {
		s.st.Log(ctx, "info", "wuensche", fmt.Sprintf("%d erfüllte Wünsche abgeräumt", n))
	}
	return true
}

// verwaisteBilderWeg löscht Standbilder und Vorschau-Clips von Titeln, die
// es nicht mehr gibt, und verkleinerte Poster ohne Original. Sonst wächst
// der Ordner mit jedem gelöschten Film und jedem neuen Poster.
func (s *Server) verwaisteBilderWeg(ctx context.Context) int {
	n := 0
	// Die Kennungen einmal lesen, statt je Datei nachzufragen. Klappt das
	// Lesen nicht, bleibt alles liegen — lieber ein Bild zu viel als eines
	// zu wenig.
	var vorhanden map[string]struct{}
	for _, ordner := range []string{s.standbildOrdner(), s.vorschauOrdner()} {
		eintraege, err := os.ReadDir(ordner)
		if err != nil {
			continue
		}
		for _, e := range eintraege {
			if !e.Type().IsRegular() {
				continue
			}
			if vorhanden == nil {
				if vorhanden, err = s.st.ItemKennungen(ctx); err != nil {
					return n + s.verwaisteKleineWeg()
				}
			}
			id, _, _ := strings.Cut(e.Name(), ".")
			if _, da := vorhanden[id]; !da {
				if os.Remove(filepath.Join(ordner, e.Name())) == nil {
					n++
				}
			}
		}
	}
	return n + s.verwaisteKleineWeg()
}
