// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package api

// Vorbereitete Downloads: statt der Originaldatei eine kleinere Fassung
// (1080p, 720p, 480p), die der Server vorher umwandelt und die das Gerät
// danach als fertige Datei holt.
//
// Dazu die Originaldatei als MP4 für Geräte, die sonst nichts mit ihr
// anfangen können (download_umgepackt.go).
//
// Zwei Arten:
//
//   - „Dringend": sofort, mit Hardware-Beschleunigung, wenn eingerichtet
//     (dieselbe Bildkette und derselbe Rückfall wie beim Streamen). Ein
//     solcher Lauf zählt zur Grenze gleichzeitiger Umwandlungen
//     (maxUmwandlungen) — auch für das Streamen (umwandlungVoll).
//   - „Hat Zeit": in der Warteschlange, die nur nachts läuft (dasselbe
//     Fenster wie die Vorspann-Erkennung, 01–07 Uhr), einer zugleich, mit
//     niedriger Priorität und erst, wenn nichts abgespielt wird.
//
// Kein Pollen im Leerlauf: Ohne Aufträge läuft kein Wecker. Wartet ein
// Auftrag auf die Nacht, steht genau ein Wecker auf deren Beginn; liegt
// eine fertige Datei bereit, einer auf ihre Frist. Nur wenn ein Auftrag auf
// einen freien Platz wartet — dann laufen ohnehin Umwandlungen oder
// Wiedergaben, die Platten sind wach —, wird alle halbe Minute nachgesehen.
//
// Datenschutz:
//
//   - Die Aufträge stehen nur im Arbeitsspeicher, nicht in der Datenbank —
//     wie die Zählung der Downloads (download.go). Nach einem Neustart sind
//     sie weg, und der Ordner wird geleert.
//   - Jedes Profil sieht nur seine eigenen Aufträge; eine fremde Kennung
//     gibt 404, als gäbe es sie nicht. Ist ein Titel für das Profil nicht
//     mehr sichtbar (Freigabe entzogen, Altersgrenze), verschwindet der
//     Auftrag aus seiner Liste und wird nicht mehr ausgeliefert.
//   - Die Verwaltung sieht nur Zahlen: wie viele warten, laufen, fertig
//     sind, wie viel Platz das belegt. Keine Titel, keine Profile, keine
//     Kennungen.
//   - Die Dateien heissen zufällig, tragen keine Zeit (zeitlos) und liegen
//     in einem Ordner nur für Bobcine. Ins Protokoll kommt nie ein Titel
//     oder Pfad, nur „gescheitert".

import (
	"bobcine/internal/formate"
	"bobcine/internal/lizenz"
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobcine/internal/store"
	"bobcine/internal/stream"
	"bobcine/internal/umgebung"
)

// dlStufe ist eine wählbare Qualität.
type dlStufe struct {
	ID    string
	Hoehe int
	H264  int // Bit/s
	HEVC  int // Bit/s
}

// dlStufen: von gross nach klein. Die Bitraten liegen dort, wo ein
// Spielfilm auf einem Handy- oder Tabletbildschirm noch sauber aussieht.
var dlStufen = []dlStufe{
	{ID: "1080p", Hoehe: 1080, H264: 8_000_000, HEVC: 5_000_000},
	{ID: "720p", Hoehe: 720, H264: 4_000_000, HEVC: 2_500_000},
	{ID: "480p", Hoehe: 480, H264: 1_500_000, HEVC: 1_000_000},
}

const (
	// dlTonBitrate: AAC Stereo je Tonspur.
	dlTonBitrate = 160_000
	// dlFrist: so lange liegt eine fertige Datei bereit.
	dlFrist = 72 * time.Hour
	// dlNachAbholen: so lange bleibt sie nach dem vollständigen Abholen —
	// falls das Gerät die letzten Bytes doch nicht sichern konnte.
	dlNachAbholen = 15 * time.Minute
	// dlJeProfil: so viele offene Aufträge darf ein Profil haben.
	dlJeProfil = 20
	// dlPlatzVorgabe: wie viel Platz alle vorbereiteten Dateien zusammen
	// belegen dürfen, wenn BOBCINE_DOWNLOAD_PLATZ_GB nichts sagt.
	dlPlatzVorgabe = 50 << 30
	// dlNachsehen: so oft wird nachgesehen, solange ein Auftrag auf einen
	// freien Platz wartet.
	dlNachsehen = 30 * time.Second
	// Das Nachtfenster: wie die Vorspann-Erkennung.
	dlNachtVon = erkennungNachtVon
	dlNachtBis = erkennungNachtBis
)

// Zustände eines Auftrags.
const (
	dlWartet = "wartet"
	dlLaeuft = "laeuft"
	dlFertig = "fertig"
	dlFehler = "fehler"
)

// dlAuftrag ist ein vorbereiteter Download.
type dlAuftrag struct {
	ID        string
	Konto     string
	FileID    string
	ItemID    string
	Stufe     dlStufe
	Dringend  bool
	HEVC      bool
	Container string // mp4 oder mkv
	// Kopie: nur umpacken, das Bild bleibt (download_umgepackt.go); Ton
	// sagt, was dabei mit den Tonspuren geschieht.
	Kopie bool
	Ton   []dlTon
	nr    int64 // Reihenfolge der Anlage

	zustand    string
	prozent    int
	fehler     string // Code für die Apps
	pfad       string
	geschaetzt int64
	groesse    int64
	ablauf     time.Time
	abgeholt   bool
	abbrechen  context.CancelFunc
}

// dlUmwandeln wandelt um — in Tests ersetzt.
type dlUmwandeln func(ctx context.Context, a *dlAuftrag, f *store.MediaFile, ziel string, fortschritt func(float64)) error

// dlVorbereitung hält alle Aufträge des Servers.
type dlVorbereitung struct {
	einmal  sync.Once
	mu      sync.Mutex
	nach    map[string]*dlAuftrag
	zaehler int64
	laufend int
	// nachtLaeuft: Ein „Hat Zeit"-Auftrag läuft (immer nur einer).
	nachtLaeuft bool
	ordner      string
	weckerNacht *time.Timer
	weckerFrist *time.Timer
	weckerPlatz *time.Timer
	// naechsteNacht: worauf weckerNacht steht (für die Verwaltung).
	naechsteNacht time.Time

	umwandeln dlUmwandeln
	// platz: Grenze in Bytes; 0 = aus der Umgebung.
	platz int64
}

// dlv gibt die Aufträge des Servers und legt beim ersten Mal den Ordner an.
// Reste eines früheren Laufs werden weggeräumt — die Aufträge dazu gibt es
// nach einem Neustart nicht mehr.
func (s *Server) dlv() *dlVorbereitung {
	v := &s.vorbereitet
	v.einmal.Do(func() {
		v.nach = map[string]*dlAuftrag{}
		// Im Datenordner, nicht im Ordner für Umwandlungen: der liegt
		// manchmal im Arbeitsspeicher (tmpfs), und ein Film passt da nicht.
		v.ordner = filepath.Join(s.dataDir, "downloads-vorbereitet")
		_ = os.RemoveAll(v.ordner)
		_ = os.MkdirAll(v.ordner, 0o700)
		if v.umwandeln == nil {
			v.umwandeln = s.dlFFmpeg
		}
	})
	return v
}

// dlGrenze: wie viel Platz die vorbereiteten Dateien belegen dürfen.
func (v *dlVorbereitung) dlGrenze() int64 {
	if v.platz > 0 {
		return v.platz
	}
	if g, err := strconv.ParseFloat(umgebung.Wert("BOBCINE_DOWNLOAD_PLATZ_GB"), 64); err == nil && g > 0 {
		return int64(g * (1 << 30))
	}
	return dlPlatzVorgabe
}

// belegtGesperrt: was fertige Dateien belegen und laufende/wartende
// voraussichtlich belegen werden.
func (v *dlVorbereitung) belegtGesperrt() int64 {
	var n int64
	for _, a := range v.nach {
		switch a.zustand {
		case dlFertig:
			n += a.groesse
		case dlWartet, dlLaeuft:
			n += a.geschaetzt
		}
	}
	return n
}

// ------------------------------------------------------------ Stufen

// dlKlasse: die „p"-Klasse einer Datei. Ein Breitbildfilm mit 1920×800
// ist 1080p, nicht 800p — massgeblich ist, was in 16:9 passen würde.
func dlKlasse(f *store.MediaFile) int {
	k := f.Height
	if w := f.Width * 9 / 16; w > k {
		k = w
	}
	return k
}

// dlStufeInfo: eine Stufe, wie die Apps sie sehen.
type dlStufeInfo struct {
	ID          string `json:"id"`
	Hoehe       int    `json:"hoehe"`
	Bitrate     int    `json:"bitrate"`
	Groesse     int64  `json:"groesse"`
	GroesseHEVC int64  `json:"groesseHevc,omitempty"`
	// Spielbar steht nur beim Original und nur, wenn das Gerät seine
	// Fähigkeiten meldet: Spielt es die Datei ohne Server?
	Spielbar *bool `json:"spielbar,omitempty"`
}

// dlDauerMS: die Laufzeit der Datei. Fehlt sie (manche Container nennen
// keine), aus Dateigrösse und Bitrate geschätzt; 0, wenn auch das nicht
// geht — dann lässt sich nichts vernünftig schätzen und begrenzen, und
// es gibt keine Stufen.
func dlDauerMS(f *store.MediaFile) int64 {
	if f.DurationMS > 0 {
		return f.DurationMS
	}
	if f.Bitrate > 0 && f.SizeBytes > 0 {
		return f.SizeBytes * 8 * 1000 / int64(f.Bitrate)
	}
	return 0
}

func dlSchaetzung(bitrate int, f *store.MediaFile) int64 {
	dauer := dlDauerMS(f)
	if dauer <= 0 {
		return 0
	}
	ton := 0
	for _, t := range f.Spuren {
		if t.Kind == "audio" {
			ton++
		}
	}
	if ton == 0 {
		ton = 1
	}
	return int64(bitrate+ton*dlTonBitrate) * dauer / 1000 / 8
}

// dlHoechstGroesse: woran FFmpeg die Ausgabe begrenzt (-fs) — etwas Luft
// über der Schätzung, für Kopfdaten und Bitraten-Spitzen. Ohne Schätzung
// kein Lauf (dlStufeWaehlen bietet dann keine Stufe an).
func dlHoechstGroesse(geschaetzt int64) int64 {
	return geschaetzt + geschaetzt/2 + 16<<20
}

// downloadStufen: die Originaldatei und jede Stufe, die nicht grösser ist
// als sie. Eine Stufe in derselben Auflösung gibt es nur, wenn sie
// spürbar kleiner wird als das Original. Eine Stufe, deren Schätzung
// nicht kleiner ist als die Originaldatei, gibt es nicht — und keine
// angezeigte Schätzung ist grösser als das Original. Ohne Laufzeit (und
// ohne Bitrate, aus der sie sich schätzen liesse) gibt es nur das Original.
func downloadStufen(f *store.MediaFile) []dlStufeInfo {
	raus := []dlStufeInfo{{ID: "original", Hoehe: f.Height, Bitrate: dateiBitrate(f), Groesse: f.SizeBytes}}
	klasse := dlKlasse(f)
	quelle := dateiBitrate(f)
	for _, st := range dlStufen {
		if klasse <= 0 || klasse < st.Hoehe-8 {
			continue
		}
		if klasse <= st.Hoehe+8 && quelle > 0 && quelle <= st.H264*6/5 {
			continue // gleiche Auflösung, kaum kleiner: lieber das Original
		}
		gross, hevc := dlSchaetzung(st.H264, f), dlSchaetzung(st.HEVC, f)
		if gross <= 0 {
			continue // nichts zu schätzen, nichts zu begrenzen
		}
		if f.SizeBytes > 0 && gross >= f.SizeBytes {
			continue // würde nicht kleiner: lieber das Original
		}
		if f.SizeBytes > 0 && hevc > f.SizeBytes {
			hevc = f.SizeBytes
		}
		raus = append(raus, dlStufeInfo{ID: st.ID, Hoehe: st.Hoehe, Bitrate: st.H264,
			Groesse: gross, GroesseHEVC: hevc})
	}
	return raus
}

// dlStufeWaehlen: die Stufe, wenn es sie für diese Datei gibt
// („original" geht über den gewöhnlichen Download, nicht hierher).
func dlStufeWaehlen(f *store.MediaFile, id string) *dlStufe {
	for _, si := range downloadStufen(f)[1:] {
		if si.ID != id {
			continue
		}
		for i := range dlStufen {
			if dlStufen[i].ID == id {
				st := dlStufen[i]
				return &st
			}
		}
	}
	return nil
}

// dlKennung: zufällig, ohne Bezug zu Zeit, Profil oder Titel.
func dlKennung() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// dlMoeglich: Kann der Server überhaupt umwandeln?
func (s *Server) dlMoeglich() bool {
	return s.ff != nil && s.ff.Available()
}

// ------------------------------------------------------------ Reihenfolge

// dlNaechster wählt, was als Nächstes drankommt: dringende vor „hat
// Zeit", sonst nach Anlage. „Hat Zeit" nur nachts und nur, wenn nicht
// schon einer läuft. Ein Profil belegt mit „dringend" höchstens einen
// Umwandlungsplatz zugleich — sonst nähme es mit zwanzig dringenden
// Aufträgen allen anderen (auch dem Streamen) die Plätze weg.
func dlNaechster(liste []*dlAuftrag, nacht, nachtLaeuft bool) *dlAuftrag {
	dringendLaeuft := map[string]bool{}
	for _, a := range liste {
		if a.zustand == dlLaeuft && a.Dringend {
			dringendLaeuft[a.Konto] = true
		}
	}
	var best *dlAuftrag
	for _, a := range liste {
		if a.zustand != dlWartet {
			continue
		}
		if !a.Dringend && (!nacht || nachtLaeuft) {
			continue
		}
		if a.Dringend && dringendLaeuft[a.Konto] {
			continue
		}
		if best == nil || (a.Dringend && !best.Dringend) ||
			(a.Dringend == best.Dringend && a.nr < best.nr) {
			best = a
		}
	}
	return best
}

// dlWarteschlange: die wartenden Aufträge in der Reihenfolge, in der sie
// drankommen (für „Platz in der Warteschlange").
func dlWarteschlange(liste []*dlAuftrag) []*dlAuftrag {
	var w []*dlAuftrag
	for _, a := range liste {
		if a.zustand == dlWartet {
			w = append(w, a)
		}
	}
	sort.Slice(w, func(i, j int) bool {
		if w[i].Dringend != w[j].Dringend {
			return w[i].Dringend
		}
		return w[i].nr < w[j].nr
	})
	return w
}

func dlImNachtfenster(t time.Time) bool {
	h := t.Hour()
	return h >= dlNachtVon && h < dlNachtBis
}

// dlNaechsteNacht: wann das nächste Nachtfenster beginnt.
func dlNaechsteNacht(t time.Time) time.Time {
	n := time.Date(t.Year(), t.Month(), t.Day(), dlNachtVon, 0, 0, 0, t.Location())
	if !n.After(t) {
		n = n.AddDate(0, 0, 1)
	}
	return n
}

func (v *dlVorbereitung) liste() []*dlAuftrag {
	l := make([]*dlAuftrag, 0, len(v.nach))
	for _, a := range v.nach {
		l = append(l, a)
	}
	return l
}

// dlLaufend: wie viele Download-Umwandlungen gerade laufen — zählt zur
// Grenze gleichzeitiger Umwandlungen (hls.go).
func (s *Server) dlLaufend() int {
	v := s.dlv()
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.laufend
}

// dlPlanen startet, was starten darf, und stellt die Wecker. Nach jeder
// Änderung aufrufen.
func (s *Server) dlPlanen() {
	v := s.dlv()
	v.mu.Lock()
	defer v.mu.Unlock()
	jetzt := s.uhr()
	nacht := dlImNachtfenster(jetzt)
	warten := false
	for {
		a := dlNaechster(v.liste(), nacht, v.nachtLaeuft)
		if a == nil {
			break
		}
		voll := s.live != nil && s.live.Load().Transcodes+v.laufend >= s.maxUmwandlungen()
		if voll || (!a.Dringend && s.wiedergabeLaeuft()) {
			warten = true
			break
		}
		s.dlStarten(v, a)
	}
	// Wecker für einen freien Platz — nur, solange gewartet wird.
	if v.weckerPlatz != nil {
		v.weckerPlatz.Stop()
		v.weckerPlatz = nil
	}
	if warten {
		v.weckerPlatz = time.AfterFunc(dlNachsehen, s.dlPlanen)
	}
	// Wecker für die Nacht — nur, wenn ein „Hat Zeit"-Auftrag wartet und
	// es noch nicht Nacht ist.
	nachtNoetig := false
	for _, a := range v.nach {
		if a.zustand == dlWartet && !a.Dringend {
			nachtNoetig = true
			break
		}
	}
	if v.weckerNacht != nil {
		v.weckerNacht.Stop()
		v.weckerNacht = nil
		v.naechsteNacht = time.Time{}
	}
	if nachtNoetig && !nacht {
		v.naechsteNacht = dlNaechsteNacht(jetzt)
		v.weckerNacht = time.AfterFunc(v.naechsteNacht.Sub(jetzt), s.dlPlanen)
	}
	s.dlFristStellen(v, jetzt)
}

// dlFristStellen: ein Wecker auf die früheste Frist.
func (s *Server) dlFristStellen(v *dlVorbereitung, jetzt time.Time) {
	var frueh time.Time
	for _, a := range v.nach {
		if (a.zustand == dlFertig || a.zustand == dlFehler) && (frueh.IsZero() || a.ablauf.Before(frueh)) {
			frueh = a.ablauf
		}
	}
	if v.weckerFrist != nil {
		v.weckerFrist.Stop()
		v.weckerFrist = nil
	}
	if !frueh.IsZero() {
		d := frueh.Sub(jetzt)
		if d < time.Second {
			d = time.Second
		}
		v.weckerFrist = time.AfterFunc(d, s.dlAufraeumen)
	}
}

// dlAufraeumen löscht, was abgelaufen ist.
func (s *Server) dlAufraeumen() {
	v := s.dlv()
	v.mu.Lock()
	jetzt := s.uhr()
	for id, a := range v.nach {
		if (a.zustand == dlFertig || a.zustand == dlFehler) && !a.ablauf.After(jetzt) {
			if a.pfad != "" {
				_ = os.Remove(a.pfad)
			}
			delete(v.nach, id)
		}
	}
	s.dlFristStellen(v, jetzt)
	v.mu.Unlock()
}

// dlStarten: unter v.mu.
func (s *Server) dlStarten(v *dlVorbereitung, a *dlAuftrag) {
	a.zustand, a.prozent = dlLaeuft, 0
	a.pfad = filepath.Join(v.ordner, dlKennung()+"."+a.Container)
	v.laufend++
	if !a.Dringend {
		v.nachtLaeuft = true
	}
	ctx, abbrechen := context.WithCancel(s.hintergrund())
	a.abbrechen = abbrechen
	go func() {
		defer abbrechen()
		var err error
		f, ferr := s.st.File(ctx, a.FileID)
		switch {
		case ferr != nil || f.Missing:
			err = errDlFehlt
		case stream.FreierPlatz(v.ordner) > 0 && stream.FreierPlatz(v.ordner) < uint64(stream.MinFrei)+uint64(a.geschaetzt):
			err = stream.ErrKeinPlatz
		default:
			err = v.umwandeln(ctx, a, f, a.pfad, func(anteil float64) {
				p := int(math.Floor(anteil * 100))
				if p > 99 {
					p = 99
				}
				v.mu.Lock()
				if p > a.prozent {
					a.prozent = p
				}
				v.mu.Unlock()
			})
		}
		s.dlBeendet(a, ctx.Err() != nil, err)
	}()
}

var errDlFehlt = errors.New("die datei ist nicht mehr da")

// dlBeendet: ein Lauf ist vorbei — fertig, gescheitert oder abgebrochen.
func (s *Server) dlBeendet(a *dlAuftrag, abgebrochen bool, err error) {
	v := s.dlv()
	v.mu.Lock()
	v.laufend--
	if !a.Dringend {
		v.nachtLaeuft = false
	}
	_, gibtEs := v.nach[a.ID]
	jetzt := s.uhr()
	switch {
	case !gibtEs || abgebrochen:
		// Abgebrochen (DELETE) oder Bobcine fährt herunter.
		_ = os.Remove(a.pfad)
		delete(v.nach, a.ID)
	case err != nil:
		_ = os.Remove(a.pfad)
		a.zustand, a.pfad, a.ablauf = dlFehler, "", jetzt.Add(dlFrist)
		switch {
		case errors.Is(err, stream.ErrKeinPlatz):
			a.fehler = "kein_platz"
		case errors.Is(err, errDlFehlt):
			a.fehler = "datei_fehlt"
		default:
			a.fehler = "umwandlung_gescheitert"
		}
	default:
		zeitlos(a.pfad)
		if info, e := os.Stat(a.pfad); e == nil {
			a.groesse = info.Size()
		}
		a.zustand, a.prozent, a.ablauf = dlFertig, 100, jetzt.Add(dlFrist)
		// Erst jetzt zählt der Download zum Tageskontingent (maxDownloads).
		downloads.vermerken(a.Konto, a.FileID)
	}
	v.mu.Unlock()
	if err != nil && !abgebrochen && gibtEs {
		// Ohne Titel, ohne Pfad, ohne Profil.
		s.st.Log(context.Background(), "warn", "download", "Vorbereiten eines Downloads gescheitert")
		s.log.Debug("download vorbereiten", "err", stream.Bereinigt(err.Error()))
	}
	s.dlPlanen()
}

// ------------------------------------------------------------ FFmpeg

// dlFFmpeg wandelt mit FFmpeg um. Erst mit Hardware (wenn eingerichtet),
// scheitert die, noch einmal in Software — wie beim Streamen.
func (s *Server) dlFFmpeg(ctx context.Context, a *dlAuftrag, f *store.MediaFile, ziel string, fortschritt func(float64)) error {
	if a.Kopie {
		if err := s.dlLauf(ctx, s.dlKopieArgs(a, f, ziel), !a.Dringend, dlDauerMS(f), fortschritt); err != nil {
			return err
		}
		return dlGroessePruefen(a, ziel)
	}
	details, _ := s.ff.Feinmessung(ctx, f.Path)
	stufe := stream.StufeVoll
	for {
		args, verf := s.dlArgs(a, f, details, stufe, ziel)
		err := s.dlLauf(ctx, args, !a.Dringend, dlDauerMS(f), fortschritt)
		if err == nil {
			s.ff.HW.Erfolg(verf)
			return dlGroessePruefen(a, ziel)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if verf == "" || stufe == stream.StufeSoftware {
			return err
		}
		if m := s.ff.HW.Fehlschlag(verf); m != "" {
			s.st.Log(context.Background(), "warn", "umwandlung", m)
		}
		stufe = stream.StufeSoftware
	}
}

// dlArgs baut den Aufruf. Gibt auch das benutzte Hardware-Verfahren.
func (s *Server) dlArgs(a *dlAuftrag, f *store.MediaFile, d *stream.BildDetails, stufe int, ziel string) ([]string, string) {
	zielHoehe := 0
	if k := dlKlasse(f); f.Height > 0 && k > a.Stufe.Hoehe+8 {
		zielHoehe = int(math.Round(float64(f.Height)*float64(a.Stufe.Hoehe)/float64(k)/2)) * 2
	}
	bild := s.ff.BildBefehl(stream.BildAuftrag{Quelle: d, ZielHoehe: zielHoehe, Bitrate: a.Stufe.H264,
		Tonemap: f.HDR != "" || d.HDR(), Einbrennen: -1, Stufe: stufe})
	kodierer := stream.H264FesteRate(bild.Kodierer, a.Stufe.H264)
	if a.HEVC {
		if k, ok := s.ff.HEVCKodierer(bild.Verfahren, a.Stufe.HEVC); ok {
			kodierer = k
		}
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	args = append(args, bild.VorEingang...)
	args = append(args, stream.Eingang(f.Path)...)
	args = append(args, s.ff.EingangWeite(f.Path)...)
	args = append(args, formate.Sperre()...)
	args = append(args, "-i", f.Path, "-filter_complex", bild.Filter, "-map", "[v]", "-map", "0:a?")
	args = append(args, kodierer...)
	args = append(args, "-c:a", "aac", "-b:a", strconv.Itoa(dlTonBitrate/1000)+"k", "-ac", "2")
	if a.Container == "mkv" {
		// Text- und Bild-Untertitel aus der Datei kommen mit, so wie sie sind.
		for _, t := range f.Spuren {
			if t.Kind == "subtitle" && !t.External && dlUntertitelKopierbar(t.Codec) {
				args = append(args, "-map", "0:"+strconv.Itoa(t.Index))
			}
		}
		args = append(args, "-c:s", "copy", "-max_muxing_queue_size", "4096", "-f", "matroska")
	} else {
		args = append(args, "-max_muxing_queue_size", "4096", "-movflags", "+faststart", "-f", "mp4")
	}
	if a.geschaetzt > 0 {
		// Nie mehr als etwas über der Schätzung auf die Platte schreiben —
		// auch wenn die Laufzeit falsch gemeldet ist oder ein Kodierer die
		// Rate nicht hält.
		args = append(args, "-fs", strconv.FormatInt(dlHoechstGroesse(a.geschaetzt), 10))
	}
	args = append(args, "-map_metadata", "-1", "-progress", "pipe:1", "-nostats", "-y", ziel)
	return args, bild.Verfahren
}

// errDlZuGross: FFmpeg hat an der Grenze (-fs) aufgehört — die Datei
// wäre abgeschnitten.
var errDlZuGross = errors.New("ffmpeg_an_der_groessengrenze") // nur fürs Protokoll (Debug)

// dlGroessePruefen: Hat die Ausgabe die Grenze erreicht, ist sie
// unvollständig (FFmpeg hört dort still auf) und gilt als gescheitert.
func dlGroessePruefen(a *dlAuftrag, ziel string) error {
	if a.geschaetzt <= 0 {
		return nil
	}
	info, err := os.Stat(ziel)
	if err != nil {
		return err
	}
	if info.Size() >= dlHoechstGroesse(a.geschaetzt)-(1<<20) {
		return errDlZuGross
	}
	return nil
}

func dlUntertitelKopierbar(codec string) bool {
	switch strings.ToLower(codec) {
	case "subrip", "srt", "ass", "ssa", "hdmv_pgs_subtitle", "dvd_subtitle", "webvtt":
		return true
	}
	return false
}

// dlLauf startet FFmpeg und liest den Fortschritt aus -progress.
func (s *Server) dlLauf(ctx context.Context, args []string, niedrig bool, dauerMS int64, fortschritt func(float64)) error {
	cmd := exec.CommandContext(ctx, s.ff.FFmpegPath, args...)
	aus, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	fehl := &dlLetzteZeilen{}
	cmd.Stderr = fehl
	if niedrig {
		err = stream.NiedrigStarten(cmd)
	} else {
		err = cmd.Start()
	}
	if err != nil {
		return fmt.Errorf("ffmpeg startet nicht: %w", err)
	}
	sc := bufio.NewScanner(aus)
	for sc.Scan() {
		k, w, _ := strings.Cut(sc.Text(), "=")
		if (k == "out_time_us" || k == "out_time_ms") && dauerMS > 0 {
			if us, e := strconv.ParseInt(strings.TrimSpace(w), 10, 64); e == nil && us > 0 {
				fortschritt(float64(us) / 1000 / float64(dauerMS))
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%w: %s", err, fehl.String())
	}
	return nil
}

// dlLetzteZeilen behält nur das Ende der Fehlerausgabe.
type dlLetzteZeilen struct {
	mu  sync.Mutex
	buf []byte
}

func (d *dlLetzteZeilen) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.buf = append(d.buf, p...)
	if len(d.buf) > 4000 {
		d.buf = d.buf[len(d.buf)-4000:]
	}
	return len(p), nil
}

func (d *dlLetzteZeilen) String() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return strings.TrimSpace(string(d.buf))
}

// ------------------------------------------------------------ Wege

func (s *Server) routenDownloads(mux *http.ServeMux) {
	auth, admin := s.requireAuth, s.requireAdmin
	mux.Handle("GET /api/v1/downloads", auth(s.dlListe))
	// Vorbereiten in wählbarer Qualität gehört zu Plus (lizenz.go); das
	// Original herunterladen (download.go) geht immer.
	mux.Handle("POST /api/v1/downloads", auth(s.nurMit(lizenz.DownloadQualitaet, s.dlAnlegen)))
	mux.Handle("GET /api/v1/downloads/{id}", auth(s.dlEiner))
	mux.Handle("DELETE /api/v1/downloads/{id}", auth(s.dlLoeschen))
	mux.Handle("GET /api/v1/stream/{fileId}/vorbereitet/{auftrag}", auth(s.dlDatei))
	mux.Handle("HEAD /api/v1/stream/{fileId}/vorbereitet/{auftrag}", auth(s.dlDatei))
	mux.Handle("GET /api/v1/admin/downloads", admin(s.dlVerwaltung))
}

// dlAnsicht: ein Auftrag, wie sein Profil ihn sieht.
type dlAnsicht struct {
	ID        string     `json:"id"`
	FileID    string     `json:"fileId"`
	ItemID    string     `json:"itemId"`
	Titel     string     `json:"titel"`
	Stufe     string     `json:"stufe"`
	Hoehe     int        `json:"hoehe"`
	Dringend  bool       `json:"dringend"`
	Codec     string     `json:"codec"`
	Container string     `json:"container"`
	Zustand   string     `json:"zustand"`
	Prozent   int        `json:"prozent"`
	Platz     int        `json:"platz,omitempty"` // in der Warteschlange, ab 1
	Groesse   int64      `json:"groesse"`
	Fehler    string     `json:"fehler,omitempty"`
	Ablauf    *time.Time `json:"ablauf,omitempty"`
	NachtAb   *time.Time `json:"nachtAb,omitempty"`
	Dateiname string     `json:"dateiname"`
	Adresse   string     `json:"adresse,omitempty"`
}

// dlAnsehen: unter v.mu. it ist der sichtbare Titel.
func (s *Server) dlAnsehen(v *dlVorbereitung, a *dlAuftrag, it *store.Item, f *store.MediaFile) dlAnsicht {
	codec := "h264"
	if a.HEVC {
		codec = "hevc"
	}
	if a.Kopie && f != nil {
		codec = strings.ToLower(f.VideoCodec)
	}
	an := dlAnsicht{ID: a.ID, FileID: a.FileID, ItemID: a.ItemID, Titel: it.Title, Stufe: a.Stufe.ID,
		Hoehe: a.Stufe.Hoehe, Dringend: a.Dringend, Codec: codec, Container: a.Container,
		Zustand: a.zustand, Prozent: a.prozent, Groesse: a.geschaetzt, Fehler: a.fehler}
	stamm := it.Title
	if f != nil {
		stamm = strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
	}
	an.Dateiname = stamm + " (" + a.Stufe.ID + ")." + a.Container
	if a.Stufe.ID == dlUmgepackt {
		an.Dateiname = stamm + "." + a.Container
	}
	switch a.zustand {
	case dlFertig:
		an.Groesse = a.groesse
		ab := a.ablauf
		an.Ablauf = &ab
		an.Adresse = "/api/v1/stream/" + a.FileID + "/vorbereitet/" + a.ID
	case dlFehler:
		ab := a.ablauf
		an.Ablauf = &ab
	case dlWartet:
		for i, w := range dlWarteschlange(v.liste()) {
			if w == a {
				an.Platz = i + 1
			}
		}
		if !a.Dringend && !v.naechsteNacht.IsZero() {
			n := v.naechsteNacht
			an.NachtAb = &n
		}
	}
	return an
}

// dlEigener: der Auftrag, wenn er diesem Profil gehört und der Titel noch
// sichtbar ist. Sonst nil — wie nicht vorhanden.
func (s *Server) dlEigener(r *http.Request, id string) (*dlAuftrag, *store.Item, *store.MediaFile) {
	acc := accountOf(r)
	v := s.dlv()
	v.mu.Lock()
	a := v.nach[id]
	v.mu.Unlock()
	if a == nil || acc == nil || a.Konto != acc.ID {
		return nil, nil, nil
	}
	it, err := s.visibleItem(r, a.ItemID)
	if err != nil {
		return nil, nil, nil
	}
	f, _ := s.st.File(r.Context(), a.FileID)
	return a, it, f
}

// dlListe: GET /downloads — die eigenen Aufträge, neueste zuerst.
func (s *Server) dlListe(w http.ResponseWriter, r *http.Request) {
	acc := accountOf(r)
	v := s.dlv()
	v.mu.Lock()
	var eigene []*dlAuftrag
	for _, a := range v.nach {
		if a.Konto == acc.ID {
			eigene = append(eigene, a)
		}
	}
	v.mu.Unlock()
	sort.Slice(eigene, func(i, j int) bool { return eigene[i].nr > eigene[j].nr })
	raus := []dlAnsicht{}
	for _, a := range eigene {
		it, err := s.visibleItem(r, a.ItemID)
		if err != nil {
			continue // nicht mehr sichtbar: auch nicht in der Liste
		}
		f, _ := s.st.File(r.Context(), a.FileID)
		v.mu.Lock()
		raus = append(raus, s.dlAnsehen(v, a, it, f))
		v.mu.Unlock()
	}
	ok(w, map[string]any{"auftraege": raus})
}

// dlEiner: GET /downloads/{id}.
func (s *Server) dlEiner(w http.ResponseWriter, r *http.Request) {
	a, it, f := s.dlEigener(r, r.PathValue("id"))
	if a == nil {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	v := s.dlv()
	v.mu.Lock()
	an := s.dlAnsehen(v, a, it, f)
	v.mu.Unlock()
	ok(w, an)
}

// dlAnlegen: POST /downloads.
func (s *Server) dlAnlegen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FileID    string   `json:"fileId"`
		Stufe     string   `json:"stufe"`
		Dringend  bool     `json:"dringend"`
		Codecs    []string `json:"codecs"`
		Container string   `json:"container"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	acc := accountOf(r)
	ctx := r.Context()
	f, err := s.st.File(ctx, in.FileID)
	if err != nil {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	it, err := s.visibleItem(r, f.ItemID)
	if err != nil {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	lim, _ := s.st.Limits(ctx, acc.ID)
	if !lim.AllowDownload {
		streamFehler(w, http.StatusForbidden, "kein_download", "für dein profil ist das herunterladen ausgeschaltet")
		return
	}
	if s.bzOhneDownload(r, acc) {
		streamFehler(w, http.StatusForbidden, stream.GrundBildschirmzeit,
			"Mit einer Tagesgrenze für die Bildschirmzeit lässt sich nichts herunterladen — was so läuft, könnte Bobcine nicht zählen.")
		return
	}
	if s.bildschirmzeitGesperrt(w, r) {
		return
	}
	if f.Missing {
		fail(w, http.StatusGone, "die datei ist nicht mehr da")
		return
	}
	if !s.dlMoeglich() {
		streamFehler(w, http.StatusServiceUnavailable, "kein_ffmpeg", "ohne FFmpeg kann der server nicht umwandeln — nur die originaldatei lässt sich laden")
		return
	}
	dev := dlGeraet(r)
	var spuren []store.Track
	if dev != nil {
		spuren, _ = s.st.Spuren(ctx, f.ID)
	}
	stufe, kopie := dlStufeWaehlenFuer(f, spuren, dev, s.dlv().dlGrenze(), in.Stufe)
	if kopie {
		// Erst die Datei selbst verrät H.264 in 10 Bit: Das spielt kaum ein
		// Gerät, also neu rechnen — wie beim Streamen.
		if d, _ := s.ff.Feinmessung(ctx, f.Path); d.H264Selten() {
			kopie = false
			if stufe = dlErsatz(f); stufe != nil {
				if dlSchaetzung(stufe.H264, f) <= 0 {
					stufe = nil
				} else {
					stufe.ID = dlUmgepackt
				}
			}
		}
	}
	if stufe == nil {
		streamFehler(w, http.StatusBadRequest, "stufe_unbekannt", "diese qualität gibt es für die datei nicht")
		return
	}
	container := "mp4"
	if strings.EqualFold(in.Container, "mkv") && stufe.ID != dlUmgepackt {
		container = "mkv"
	}
	hevc := false
	for _, c := range in.Codecs {
		if c = strings.ToLower(strings.TrimSpace(c)); c == "hevc" || c == "h265" {
			hevc = s.dlHEVCMoeglich()
		}
	}
	geschaetzt := dlSchaetzung(stufe.H264, f)
	if hevc {
		geschaetzt = dlSchaetzung(stufe.HEVC, f)
	}
	var ton []dlTon
	if kopie {
		hevc = strings.EqualFold(f.VideoCodec, "hevc")
		ton = dlTonspuren(spuren, *dev)
		geschaetzt = dlKopieGroesse(f, ton)
	}

	// Prüfen und Eintragen in einem Sperrabschnitt: Sonst kämen viele
	// gleichzeitige Anfragen alle an der Platzgrenze und an den zwanzig
	// je Profil vorbei.
	v := s.dlv()
	v.mu.Lock()
	offen := 0
	var offeneDateien []string
	for _, a := range v.nach {
		if a.Konto != acc.ID {
			continue
		}
		// Derselbe Wunsch noch einmal: der vorhandene Auftrag.
		if a.FileID == f.ID && a.Stufe.ID == stufe.ID && a.Container == container && a.HEVC == hevc &&
			a.Kopie == kopie && slices.Equal(a.Ton, ton) && a.zustand != dlFehler {
			if in.Dringend && !a.Dringend && a.zustand == dlWartet {
				a.Dringend = true
			}
			an := s.dlAnsehen(v, a, it, f)
			v.mu.Unlock()
			s.dlPlanen()
			ok(w, an)
			return
		}
		if a.zustand == dlWartet || a.zustand == dlLaeuft {
			offen++
			offeneDateien = append(offeneDateien, a.FileID)
		}
	}
	if offen >= dlJeProfil {
		v.mu.Unlock()
		streamFehler(w, http.StatusTooManyRequests, "zu_viele_auftraege", "es warten schon genug downloads — lass erst welche fertig werden")
		return
	}
	if v.belegtGesperrt()+geschaetzt > v.dlGrenze() {
		v.mu.Unlock()
		streamFehler(w, http.StatusInsufficientStorage, "kein_platz", "auf dem server ist gerade nicht genug platz für vorbereitete downloads")
		return
	}
	// Gezählt wird erst, wenn die Datei fertig ist (dlBeendet) — ein
	// abgebrochener Auftrag kostet nichts vom Tageskontingent. Hier nur:
	// Ginge es noch, wenn alle offenen fertig würden?
	if !downloads.reichtNoch(acc.ID, f.ID, lim.MaxDownloads, offeneDateien) {
		v.mu.Unlock()
		streamFehler(w, http.StatusTooManyRequests, "zu_viele_downloads",
			fmt.Sprintf("du hast in den letzten 24 Stunden schon %d Dateien heruntergeladen — mehr erlaubt dein profil nicht", lim.MaxDownloads))
		return
	}
	v.zaehler++
	a := &dlAuftrag{ID: "d" + dlKennung(), Konto: acc.ID, FileID: f.ID, ItemID: f.ItemID, Stufe: *stufe,
		Dringend: in.Dringend, HEVC: hevc, Container: container, Kopie: kopie, Ton: ton, nr: v.zaehler,
		zustand: dlWartet, geschaetzt: geschaetzt}
	v.nach[a.ID] = a
	v.mu.Unlock()
	s.dlPlanen()
	v.mu.Lock()
	an := s.dlAnsehen(v, a, it, f)
	v.mu.Unlock()
	writeJSON(w, http.StatusAccepted, an)
}

// dlHEVCMoeglich: Hat FFmpeg einen HEVC-Kodierer — für das aktive
// Verfahren oder in Software?
func (s *Server) dlHEVCMoeglich() bool {
	if _, ok := s.ff.HEVCKodierer(s.ff.HW.Aktiv(), 1); ok {
		return true
	}
	_, ok := s.ff.HEVCKodierer("", 1)
	return ok
}

// dlLoeschen: DELETE /downloads/{id} — abbrechen oder die fertige Datei
// wegräumen (die Apps tun das nach dem Herunterladen).
func (s *Server) dlLoeschen(w http.ResponseWriter, r *http.Request) {
	a, _, _ := s.dlEigener(r, r.PathValue("id"))
	if a == nil {
		// Auch für einen fremden oder nicht mehr sichtbaren Auftrag: als
		// gäbe es ihn nicht. Ein fremder bleibt unberührt.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	v := s.dlv()
	v.mu.Lock()
	delete(v.nach, a.ID)
	if a.abbrechen != nil && a.zustand == dlLaeuft {
		a.abbrechen() // dlBeendet räumt die halbe Datei weg
	} else if a.pfad != "" {
		_ = os.Remove(a.pfad)
	}
	v.mu.Unlock()
	s.dlPlanen()
	w.WriteHeader(http.StatusNoContent)
}

// dlKontoEntfernen: alle Aufträge eines Kontos abbrechen und ihre Dateien
// wegräumen — wenn das Konto gelöscht wird. Sonst wandelte die Nacht noch
// für ein Konto um, das es nicht mehr gibt, und fertige Dateien lägen bis
// zu ihrer Frist im Datenordner.
func (s *Server) dlKontoEntfernen(konto string) {
	v := s.dlv()
	v.mu.Lock()
	n := 0
	for id, a := range v.nach {
		if a.Konto != konto {
			continue
		}
		delete(v.nach, id)
		n++
		if a.abbrechen != nil && a.zustand == dlLaeuft {
			a.abbrechen() // dlBeendet räumt die halbe Datei weg
		} else if a.pfad != "" {
			_ = os.Remove(a.pfad)
		}
	}
	v.mu.Unlock()
	if n > 0 {
		s.dlPlanen()
	}
}

// dlDatei: GET /stream/{fileId}/vorbereitet/{auftrag} — die fertige Datei.
// Anmeldung wie bei den Strömen (Kopfzeile oder Medienschlüssel).
func (s *Server) dlDatei(w http.ResponseWriter, r *http.Request) {
	a, _, f := s.dlEigener(r, r.PathValue("auftrag"))
	v := s.dlv()
	v.mu.Lock()
	fertig := a != nil && a.zustand == dlFertig && a.FileID == r.PathValue("fileId")
	pfad := ""
	if fertig {
		pfad = a.pfad
	}
	v.mu.Unlock()
	if !fertig {
		fail(w, http.StatusNotFound, "nicht gefunden")
		return
	}
	acc := accountOf(r)
	lim, _ := s.st.Limits(r.Context(), acc.ID)
	if !lim.AllowDownload {
		streamFehler(w, http.StatusForbidden, "kein_download", "für dein profil ist das herunterladen ausgeschaltet")
		return
	}
	// Kam seit dem Anlegen eine Tagesgrenze dazu, gibt es die Datei nicht
	// mehr — wie beim gewöhnlichen Download (download.go).
	if s.bzOhneDownload(r, acc) {
		streamFehler(w, http.StatusForbidden, stream.GrundBildschirmzeit,
			"Mit einer Tagesgrenze für die Bildschirmzeit lässt sich nichts herunterladen — was so läuft, könnte Bobcine nicht zählen.")
		return
	}
	if r.Method != http.MethodHead && s.bildschirmzeitGesperrt(w, r) {
		return
	}
	// Gezählt ist er seit dem Fertigwerden; liegt das über 24 Stunden
	// zurück, zählt das Abholen neu — wie beim gewöhnlichen Download.
	if r.Method != http.MethodHead && !downloads.zaehlen(acc.ID, a.FileID, lim.MaxDownloads) {
		streamFehler(w, http.StatusTooManyRequests, "zu_viele_downloads",
			fmt.Sprintf("du hast in den letzten 24 Stunden schon %d Dateien heruntergeladen — mehr erlaubt dein profil nicht", lim.MaxDownloads))
		return
	}
	fh, err := os.Open(pfad)
	if err != nil {
		fail(w, http.StatusGone, "die datei ist nicht mehr da")
		return
	}
	defer fh.Close()
	info, err := fh.Stat()
	if err != nil {
		fail(w, http.StatusGone, "die datei ist nicht mehr da")
		return
	}
	v.mu.Lock()
	name := s.dlAnsehen(v, a, &store.Item{}, f).Dateiname
	v.mu.Unlock()
	typ := "video/mp4"
	if a.Container == "mkv" {
		typ = "video/x-matroska"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", anhang(name))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	zw := &dlZaehlSchreiber{ResponseWriter: w}
	http.ServeContent(zw, r, "", info.ModTime(), fh)
	if r.Method == http.MethodGet && dlBisZumEnde(zw, info.Size()) {
		v.mu.Lock()
		a.abgeholt = true
		if bis := s.uhr().Add(dlNachAbholen); bis.Before(a.ablauf) {
			a.ablauf = bis
		}
		s.dlFristStellen(v, s.uhr())
		v.mu.Unlock()
	}
}

// dlBisZumEnde: Hat diese Antwort die Datei bis zum letzten Byte geliefert?
func dlBisZumEnde(zw *dlZaehlSchreiber, groesse int64) bool {
	switch zw.status {
	case 0, http.StatusOK:
		return zw.n == groesse
	case http.StatusPartialContent:
		var von, bis, ganz int64
		if _, err := fmt.Sscanf(zw.Header().Get("Content-Range"), "bytes %d-%d/%d", &von, &bis, &ganz); err != nil {
			return false
		}
		return bis == groesse-1 && zw.n == bis-von+1
	}
	return false
}

// dlZaehlSchreiber zählt, was wirklich hinausging.
type dlZaehlSchreiber struct {
	http.ResponseWriter
	status int
	n      int64
}

func (z *dlZaehlSchreiber) WriteHeader(c int) {
	if z.status == 0 {
		z.status = c
	}
	z.ResponseWriter.WriteHeader(c)
}

func (z *dlZaehlSchreiber) Write(p []byte) (int, error) {
	n, err := z.ResponseWriter.Write(p)
	z.n += int64(n)
	return n, err
}

func (z *dlZaehlSchreiber) ReadFrom(src io.Reader) (int64, error) {
	n, err := io.Copy(struct{ io.Writer }{z.ResponseWriter}, src)
	z.n += n
	return n, err
}

func (z *dlZaehlSchreiber) Unwrap() http.ResponseWriter { return z.ResponseWriter }

// dlVerwaltung: GET /admin/downloads — nur Zahlen. Keine Titel, keine
// Profile, keine Kennungen, keine Zeiten einzelner Aufträge.
func (s *Server) dlVerwaltung(w http.ResponseWriter, r *http.Request) {
	v := s.dlv()
	v.mu.Lock()
	var dringend, hatZeit, laufend, fertig int
	for _, a := range v.nach {
		switch a.zustand {
		case dlWartet:
			if a.Dringend {
				dringend++
			} else {
				hatZeit++
			}
		case dlLaeuft:
			laufend++
		case dlFertig:
			fertig++
		}
	}
	belegt, grenze := v.belegtGesperrt(), v.dlGrenze()
	var nacht *time.Time
	if !v.naechsteNacht.IsZero() {
		n := v.naechsteNacht
		nacht = &n
	}
	v.mu.Unlock()
	// Laufende Umwandlungen der Wiedergaben nur grob, als Stufe aus dem
	// Fünf-Minuten-Wert wie „Gerade aktiv" (last_grob.go); die
	// vorbereiteten Downloads (laufend) stehen ohnehin oben.
	umwandlungen := 0
	if s.live != nil {
		umwandlungen = s.grobeLast().Transcodes
	}
	ok(w, map[string]any{
		"wartenDringend":  dringend,
		"wartenHatZeit":   hatZeit,
		"laufend":         laufend,
		"fertig":          fertig,
		"belegtBytes":     belegt,
		"grenzeBytes":     grenze,
		"naechsteNacht":   nacht,
		"umwandlungen":    umwandlungen + laufend,
		"maxUmwandlungen": s.maxUmwandlungen(),
		"moeglich":        s.dlMoeglich(),
	})
}
