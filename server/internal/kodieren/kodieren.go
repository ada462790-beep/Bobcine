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
// Was hier steht, ist der Vertrag: die Signaturen sind festgelegt, die
// Umsetzung folgt (siehe Kommentare).
package kodieren

import (
	"context"
	"errors"

	"bobcine/internal/helferapi"
)

// ErrNochNichtGebaut: Platzhalter, bis die Umsetzung steht.
var ErrNochNichtGebaut = errors.New("kodieren: noch nicht umgesetzt")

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
	return nil, ErrNochNichtGebaut
}

// Waehlen: aus den erkannten Kodierern den zu benutzenden — wunsch ("" oder
// "auto" = den ersten, also schnellsten, der ziel kann; sonst genau dieses
// Verfahren, falls erkannt). ok=false: keiner kann ziel.
func Waehlen(erkannt []helferapi.Kodierer, wunsch, ziel string) (helferapi.Kodierer, bool) {
	return helferapi.Kodierer{}, false
}

// Bild: was Argumente über die Bildspur der Quelle wissen muss (aus ffprobe).
type Bild struct {
	Breite, Hoehe int
	BitTiefe      int  // 8 oder 10
	Zeilensprung  bool // interlaced (DVD, TV-Aufnahmen): dann bwdif
	HDR           bool // HDR bleibt HDR (nur HEVC, 10 Bit)
}

// BildLesen liest die Bildspur index der Datei mit ffprobe.
func BildLesen(ctx context.Context, w Werkzeuge, pfad string, index int) (Bild, error) {
	return Bild{}, ErrNochNichtGebaut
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
	return nil
}

// Fortschritt meldet den Anteil 0..1 und die geschätzte Restzeit.
type Fortschritt func(anteil float64, restSek int)

// Ausfuehren startet ffmpeg mit Argumente(e) und meldet den Fortschritt
// (aus -progress, gemessen an dauerMS). ausfuehren: nil = direkt starten;
// sonst startet der Aufrufer den Befehl selbst (der Server senkt dort die
// Priorität). Scheitert das Verfahren an der Datei (Hardware kennt den
// Codec nicht), kommt *Gescheitert zurück; der Aufrufer kann mit
// Software neu ansetzen. Ein abgebrochener ctx räumt e.Ziel weg.
func Ausfuehren(ctx context.Context, w Werkzeuge, e Einstellung, dauerMS int64, melden Fortschritt) error {
	return ErrNochNichtGebaut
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
	return ErrNochNichtGebaut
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
	return false
}
