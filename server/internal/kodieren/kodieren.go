// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package kodieren rechnet das Bild einer Datei neu (HEVC oder H.264) und
// legt alles in eine MKV — für den Umwandlungs-Helfer (cmd/bobcine-helfer)
// und für den Server, wenn er ohne Helfer selbst rechnet.
//
// Es kennt die Kodierer aller Plattformen (NVENC, Quick Sync, AMF, VAAPI,
// Software), erkennt sie durch Probe-Kodieren, baut den FFmpeg-Aufruf aus
// dem Spurplan des Servers (helferapi.Spur) und prüft das Ergebnis.
//
// Warum ein eigenes Paket und nicht internal/stream: Der Helfer läuft auf
// einem anderen Rechner, ohne Datenbank und ohne cgo, und rechnet ganze
// Filme statt Segmente für eine laufende Wiedergabe. Er braucht nur
// FFmpeg, den Spurplan und dieses Paket. Der Server benutzt dasselbe
// Paket, wenn er nachts selbst rechnet — so gibt es genau einen Ort, an
// dem steht, wie Bobcine neu kodiert.
//
// Der Grundsatz ist derselbe wie beim Umpacken (internal/umpacken): Nur
// das Bild wird neu gerechnet, alles andere kommt unverändert mit (Ton,
// Untertitel, Kapitel, Titel, Sprachen). Die Qualität soll aussehen wie
// das Original; kleiner wird die Datei trotzdem fast immer, weil HEVC
// und H.264 so viel besser packen als DivX, MPEG-2 oder WMV.
package kodieren

import (
	"context"
	"errors"
	"strings"

	"bobcine/internal/helferapi"
)

// ErrNochNichtGebaut stammt aus der Zeit, als nur die Signaturen standen.
// Kein Aufruf gibt ihn mehr zurück; er bleibt, damit Code, der ihn prüft,
// weiter übersetzt.
var ErrNochNichtGebaut = errors.New("kodieren: noch nicht umgesetzt")

// ErrKeinKodierer: FFmpeg läuft, kann aber weder HEVC noch H.264 schreiben
// (weder mit Hardware noch mit libx265/libx264).
var ErrKeinKodierer = errors.New("kodieren: kein kodierer für hevc oder h264 gefunden")

// Werkzeuge: wo ffmpeg und ffprobe liegen.
type Werkzeuge struct {
	FFmpeg  string
	FFprobe string
	// VAAPIGeraet: Render-Knoten unter Linux („/dev/dri/renderD128");
	// leer = den ersten nehmen, den es gibt.
	VAAPIGeraet string
}

// Erkennen probiert jedes Verfahren der Plattform mit einem kurzen
// Testbild aus (2 s, 1080p; HEVC und H.264 je einzeln) und gibt die
// zurück, die fehlerfrei liefen, schnellstes zuerst. Software ist immer
// dabei (zuletzt), sofern libx265/libx264 vorhanden sind.
// Windows: nvenc, qsv, amf. Linux: nvenc, vaapi, qsv. macOS: nur software.
// Höchstens etwa 30 s insgesamt; ctx bricht ab.
func Erkennen(ctx context.Context, w Werkzeuge) ([]helferapi.Kodierer, error) {
	return erkennen(ctx, w, plattform())
}

// Ergebnis: was Erkennen gefunden hat, samt den Grafikkarten, die da sind,
// aber nicht kodieren konnten (mit Grund).
type Ergebnis struct {
	Kodierer     []helferapi.Kodierer
	Fehlversuche []helferapi.Fehlversuch
}

// ErkennenGenau: wie Erkennen, sagt aber auch, warum eine vorhandene
// Grafikkarte nicht benutzt wird.
func ErkennenGenau(ctx context.Context, w Werkzeuge) (Ergebnis, error) {
	return erkennenGenau(ctx, w, plattform())
}

// Waehlen: aus den erkannten Kodierern den zu benutzenden — wunsch ("" oder
// "auto" = den ersten, also schnellsten, der ziel kann; sonst genau dieses
// Verfahren, falls erkannt). ok=false: keiner kann ziel.
func Waehlen(erkannt []helferapi.Kodierer, wunsch, ziel string) (helferapi.Kodierer, bool) {
	wunsch = strings.ToLower(strings.TrimSpace(wunsch))
	for _, k := range erkannt {
		if wunsch != "" && wunsch != "auto" && k.Verfahren != wunsch {
			continue
		}
		for _, c := range k.Codecs {
			if c == ziel {
				return k, true
			}
		}
	}
	return helferapi.Kodierer{}, false
}

// Bild: was Argumente über die Bildspur der Quelle wissen muss (aus ffprobe).
type Bild struct {
	Breite, Hoehe int
	BitTiefe      int  // 8 oder 10
	Zeilensprung  bool // interlaced (DVD, TV-Aufnahmen): dann bwdif
	HDR           bool // HDR bleibt HDR (nur HEVC, 10 Bit)

	// Farbangaben, wie ffprobe sie nennt („bt2020", „smpte2084",
	// „bt2020nc", „tv"); leer = unbekannt. Beim Neu-Kodieren werden sie
	// ausdrücklich mitgegeben, damit ein HDR-Film HDR bleibt.
	Primaries, Transfer, Matrix, Bereich string
	// MasterDisplay und MaxCLL: HDR10-Angaben der Quelle im Format von
	// x265 („G(13250,34500)B(…)R(…)WP(…)L(10000000,1)", „1000,400");
	// leer = nicht vorhanden.
	MasterDisplay, MaxCLL string
}

// HLG: Hybrid Log-Gamma (Fernsehen) statt PQ (HDR10).
func (b Bild) HLG() bool { return b.Transfer == "arib-std-b67" }

// BildLesen liest die Bildspur index der Datei mit ffprobe.
func BildLesen(ctx context.Context, w Werkzeuge, pfad string, index int) (Bild, error) {
	return bildLesen(ctx, w, pfad, index)
}

// Einstellung: ein Kodierauftrag, fertig zum Ausführen.
type Einstellung struct {
	Quelle    string
	Eingang   []string // Angaben vor -i (stream.Eingang), darf leer sein
	Ziel      string   // Pfad der neuen MKV
	Spuren    []helferapi.Spur
	Bild      Bild
	Codec     string // helferapi.CodecHEVC oder CodecH264
	Qualitaet int    // 0 = Vorgabe, sonst 1..5
	Kodierer  helferapi.Kodierer
}

// Argumente baut den FFmpeg-Aufruf (ohne den Programmnamen): Bild neu nach
// Codec mit dem Verfahren des Kodierers, übrige Spuren wie im Plan (kopieren
// oder srt/flac), Metadaten und Kapitel bleiben, Ausgabe Matroska, dazu
// „-progress pipe:1 -nostats" für den Fortschritt.
func Argumente(e Einstellung) []string {
	return argumente(e, plattform())
}

// Fortschritt meldet den Anteil 0..1 und die geschätzte Restzeit.
type Fortschritt func(anteil float64, restSek int)

// Ausfuehren startet ffmpeg mit Argumente(e) und meldet den Fortschritt
// (aus -progress, gemessen an dauerMS). ausfuehren: nil = direkt starten;
// sonst startet der Aufrufer den Befehl selbst (der Server senkt dort die
// Priorität). Scheitert das Verfahren an der Datei (Hardware kennt den
// Codec nicht), kommt *Gescheitert zurück; der Aufrufer kann mit
// Software neu ansetzen. Ein abgebrochener ctx räumt e.Ziel weg.
//
// Ausfuehren startet ffmpeg selbst, mit gesenkter Priorität (Windows
// „niedriger als normal", Linux nice 19 und Platten-Klasse „idle"): Der
// Rechner soll beim Kodieren benutzbar bleiben. Wer den Start selbst in
// der Hand haben will, nimmt AusfuehrenMit.
func Ausfuehren(ctx context.Context, w Werkzeuge, e Einstellung, dauerMS int64, melden Fortschritt) error {
	return AusfuehrenMit(ctx, w, e, dauerMS, melden, nil)
}

// Gescheitert: ffmpeg lief nicht durch. Protokoll: die letzten Zeilen,
// ohne Pfade. Verfahren: womit es versucht wurde.
type Gescheitert struct {
	Verfahren string
	Protokoll string
}

func (g *Gescheitert) Error() string { return "kodieren mit " + g.Verfahren + " gescheitert" }

// Pruefen vergleicht die fertige MKV mit dem Plan: dieselbe Zahl Spuren je
// Art, die Bildspur im Ziel-Codec, Laufzeit höchstens 2 s neben dauerMS,
// Datei bis zum Ende lesbar (ffprobe über die letzten Pakete). Bei einer
// Abweichung kommt *Abweichung zurück.
func Pruefen(ctx context.Context, w Werkzeuge, spuren []helferapi.Spur, codec string, dauerMS int64, mkv string) error {
	return pruefen(ctx, w, spuren, codec, dauerMS, mkv)
}

// Abweichung: was an der neuen Datei nicht stimmt.
type Abweichung struct {
	Art          string // spuren, codec, dauer, lesbar
	Soll, Ist    int64
	Beschreibung string
}

func (a *Abweichung) Error() string { return "prüfung: " + a.Beschreibung }

// BrauchtNeukodieren sagt, ob eine Bildspur mit diesem Codec neu kodiert
// werden sollte, damit Bobcine-Apps sie ohne Live-Umwandlung abspielen:
// ja für mpeg4 (DivX/XviD), msmpeg4v1-3, wmv1-3, vc1, mpeg1video,
// mpeg2video, h263, flv1, rv10-40, theora, vp6/vp6f, cinepak, indeo …;
// nein für h264, hevc, av1, vp9 und Unbekanntes.
func BrauchtNeukodieren(videoCodec string) bool {
	return alteCodecs[strings.ToLower(strings.TrimSpace(videoCodec))]
}

// alteCodecs: Bildformate, die kein Bobcine-Gerät selbst abspielt (Namen
// wie ffprobe sie nennt). Was hier fehlt, bleibt, wie es ist — auch
// Unbekanntes: lieber einmal zu wenig neu rechnen als einen Film, den
// FFmpeg gar nicht kennt, vergeblich anfassen.
var alteCodecs = map[string]bool{
	// DivX, XviD und Verwandte (MPEG-4 Part 2), samt Microsofts Vorläufern.
	"mpeg4": true, "msmpeg4v1": true, "msmpeg4v2": true, "msmpeg4v3": true, "msmpeg4": true,
	// Windows Media und VC-1 (auch auf Blu-rays und HD-DVDs).
	"wmv1": true, "wmv2": true, "wmv3": true, "wmv3image": true, "vc1": true, "vc1image": true,
	// MPEG-1 (VCD) und MPEG-2 (DVD, Fernsehaufnahmen).
	"mpeg1video": true, "mpeg2video": true,
	// Videotelefonie und Flash.
	"h261": true, "h263": true, "h263i": true, "h263p": true, "flv1": true, "flashsv": true, "flashsv2": true,
	// RealVideo.
	"rv10": true, "rv20": true, "rv30": true, "rv40": true,
	// Ogg Theora und On2 (frühes Flash).
	"theora": true, "vp3": true, "vp5": true, "vp6": true, "vp6f": true, "vp6a": true,
	// Uralte Formate aus CD-ROM- und QuickTime-Zeiten.
	"cinepak": true, "indeo2": true, "indeo3": true, "indeo4": true, "indeo5": true,
	"svq1": true, "svq3": true, "msvideo1": true, "rpza": true, "smc": true, "qtrle": true,
	// Camcorder: DV und Motion-JPEG (riesig, auf Fernsehern selten abspielbar).
	"dvvideo": true, "mjpeg": true,
}
