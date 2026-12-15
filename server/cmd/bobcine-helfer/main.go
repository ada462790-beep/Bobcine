// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// bobcine-helfer ist der Umwandlungs-Helfer: Er rechnet auf einem zweiten
// Rechner (meist dem PC mit Grafikkarte) alte Filme für den
// Bobcine-Server neu. Ein eigenes, kleines Programm ohne cgo, damit es
// ohne Weiteres unter Windows, Linux und in Docker läuft; die Windows-App
// startet es als Kindprozess und steuert es über die Konfigurationsdatei.
//
//	bobcine-helfer erkennen [--ffmpeg P] [--json]
//	bobcine-helfer koppeln --server URL --code CODE [--name N] --konfig DATEI
//	bobcine-helfer laufen --konfig DATEI [--arbeitsordner ORDNER]
//	bobcine-helfer abmelden --konfig DATEI
//	bobcine-helfer version
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"bobcine/internal/helfer"
	"bobcine/internal/helferapi"
	"bobcine/internal/kodieren"
)

// version wird beim Bauen gesetzt (-ldflags "-X main.version=…").
var version = "dev"

// Rückgabewerte: 3 heisst „entkoppelt" — die Windows-App bietet dann
// das Koppeln neu an, statt den Helfer wieder zu starten.
const (
	codeFehler     = 1
	codeAufruf     = 2
	codeEntkoppelt = 3
)

const hilfe = `bobcine-helfer — rechnet für Bobcine alte Filme neu (HEVC/H.264 in MKV)

  bobcine-helfer erkennen [--ffmpeg P] [--json]     Kodierer erkennen und ausgeben
  bobcine-helfer koppeln --server URL --code CODE [--name N] --konfig DATEI
  bobcine-helfer laufen --konfig DATEI              arbeiten, bis beendet
  bobcine-helfer abmelden --konfig DATEI
  bobcine-helfer version

Den Kopplungscode gibt es in Bobcine unter Verwaltung → Umwandeln → Helfer.
`

func main() {
	os.Exit(ausfuehren(os.Args[1:], os.Stdout, os.Stderr))
}

func ausfuehren(args []string, aus, fehl io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(fehl, hilfe)
		return codeAufruf
	}
	befehl, rest := args[0], args[1:]
	switch befehl {
	case "erkennen":
		return erkennen(rest, aus, fehl)
	case "koppeln":
		return koppeln(rest, aus, fehl)
	case "laufen":
		return laufen(rest, fehl)
	case "abmelden":
		return abmelden(rest, aus, fehl)
	case "version", "--version", "-v":
		fmt.Fprintf(aus, "bobcine-helfer %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return 0
	case "hilfe", "help", "-h", "--help":
		fmt.Fprint(aus, hilfe)
		return 0
	}
	fmt.Fprintf(fehl, "unbekannter Befehl %q\n\n%s", befehl, hilfe)
	return codeAufruf
}

func flags(name string, fehl io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("bobcine-helfer "+name, flag.ContinueOnError)
	fs.SetOutput(fehl)
	return fs
}

// signalKontext endet bei Ctrl-C, Ctrl-Break und SIGTERM. Unter Windows
// kommen auch „Fenster schliessen", Abmelden und Herunterfahren als
// SIGTERM an — der Helfer hat dann ein paar Sekunden, um den Auftrag
// zurückzugeben.
func signalKontext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// imDocker: im Container (nur zur Anzeige in der Verwaltung).
func imDocker() bool {
	if os.Getenv("BOBCINE_ROLE") == "helfer" {
		return true
	}
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

func erkennen(args []string, aus, fehl io.Writer) int {
	fs := flags("erkennen", fehl)
	ffmpeg := fs.String("ffmpeg", "", "Pfad zu ffmpeg (sonst neben dem Programm oder im PATH)")
	ffprobe := fs.String("ffprobe", "", "Pfad zu ffprobe")
	alsJSON := fs.Bool("json", false, "als JSON ausgeben")
	if fs.Parse(args) != nil {
		return codeAufruf
	}
	ctx, ab := signalKontext()
	defer ab()
	w := helfer.Werkzeuge(helfer.Konfig{FFmpeg: *ffmpeg, FFprobe: *ffprobe})
	erg, err := kodieren.ErkennenGenau(ctx, w)
	k := erg.Kodierer
	if err != nil {
		fmt.Fprintf(fehl, "Erkennen gescheitert: %v\n", err)
		fehlversucheAusgeben(fehl, erg.Fehlversuche)
		return codeFehler
	}
	if *alsJSON {
		e := json.NewEncoder(aus)
		e.SetIndent("", "  ")
		_ = e.Encode(k)
		return 0
	}
	tw := tabwriter.NewWriter(aus, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "VERFAHREN\tGERÄT\tCODECS\tTEMPO")
	for _, x := range k {
		geraet := x.Geraet
		if geraet == "" {
			geraet = "–"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%.0f Bilder/s\n", x.Verfahren, geraet, strings.Join(x.Codecs, ", "), x.Tempo)
	}
	_ = tw.Flush()
	fehlversucheAusgeben(aus, erg.Fehlversuche)
	return 0
}

// fehlversucheAusgeben: Grafikkarten, die da sind, aber nicht kodieren.
func fehlversucheAusgeben(aus io.Writer, fehl []helferapi.Fehlversuch) {
	for _, f := range fehl {
		geraet := f.Geraet
		if geraet == "" {
			geraet = f.Verfahren
		}
		fmt.Fprintf(aus, "\nNicht benutzt: %s (%s) – %s\n", geraet, f.Verfahren, grundText(f))
		if f.Text != "" {
			fmt.Fprintf(aus, "  FFmpeg: %s\n", strings.ReplaceAll(f.Text, "\n", "\n          "))
		}
	}
}

func grundText(f helferapi.Fehlversuch) string {
	switch f.Grund {
	case helferapi.GrundTreiberAlt:
		if f.Treiber != "" {
			return "Treiber zu alt für dieses FFmpeg (nötig: " + f.Treiber + " oder neuer)"
		}
		return "Treiber zu alt für dieses FFmpeg"
	case helferapi.GrundKeinTreiber:
		return "Treiber fehlt oder lässt sich nicht laden"
	case helferapi.GrundNichtFaehig:
		return "die Karte kann so nicht kodieren"
	case helferapi.GrundBesetzt:
		return "keine freie Kodier-Sitzung (anderes Programm oder Remotedesktop?)"
	case helferapi.GrundZeit:
		return "Probe-Kodieren hing"
	case helferapi.GrundFFmpeg:
		return "dieses FFmpeg kennt das Verfahren nicht"
	}
	return "unbekannter Fehler"
}

func koppeln(args []string, aus, fehl io.Writer) int {
	fs := flags("koppeln", fehl)
	server := fs.String("server", "", "Adresse des Bobcine-Servers, etwa http://192.168.1.10:8097")
	code := fs.String("code", "", "Kopplungscode aus der Verwaltung")
	name := fs.String("name", "", "Name in der Verwaltung (sonst der Rechnername)")
	konfig := fs.String("konfig", "", "Konfigurationsdatei")
	if fs.Parse(args) != nil {
		return codeAufruf
	}
	if *server == "" || *code == "" || *konfig == "" {
		fmt.Fprintln(fehl, "koppeln braucht --server, --code und --konfig")
		return codeAufruf
	}
	ctx, ab := signalKontext()
	defer ab()
	ctx, ab2 := context.WithTimeout(ctx, 2*time.Minute)
	defer ab2()
	k, err := helfer.Koppeln(ctx, helfer.KoppelnOptionen{KonfigPfad: *konfig, Server: *server, Code: *code,
		Name: *name, Version: version, Docker: imDocker()})
	if err != nil {
		fmt.Fprintf(fehl, "Koppeln gescheitert: %v\n", err)
		fmt.Fprintf(fehl, "fehlerart=%s\n", helfer.Fehlerart(err))
		return codeFehler
	}
	fmt.Fprintf(aus, "Gekoppelt mit %s als „%s“.\n", k.Server, k.Name)
	return 0
}

func laufen(args []string, fehl io.Writer) int {
	fs := flags("laufen", fehl)
	konfig := fs.String("konfig", "", "Konfigurationsdatei")
	arbeit := fs.String("arbeitsordner", "", "Arbeitsordner (hat Vorrang vor der Konfiguration); der Helfer arbeitet darin im Unterordner bobcine-helfer-arbeit")
	if fs.Parse(args) != nil {
		return codeAufruf
	}
	if *konfig == "" {
		fmt.Fprintln(fehl, "laufen braucht --konfig")
		return codeAufruf
	}
	ctx, ab := signalKontext()
	defer ab()
	h := helfer.Neu(helfer.Optionen{KonfigPfad: *konfig, Version: version, Arbeitsordner: *arbeit, Docker: imDocker()})
	err := h.Laufen(ctx)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, helfer.ErrEntkoppelt):
		fmt.Fprintln(fehl, err)
		return codeEntkoppelt
	case errors.Is(err, helfer.ErrNichtGekoppelt), errors.Is(err, os.ErrNotExist):
		fmt.Fprintln(fehl, err)
		if imDocker() {
			fmt.Fprintln(fehl, "Im Container: BOBCINE_SERVER_URL und BOBCINE_KOPPLUNGSCODE setzen, dann koppelt der Helfer beim Start selbst.")
		}
		return codeEntkoppelt
	}
	fmt.Fprintln(fehl, err)
	return codeFehler
}

func abmelden(args []string, aus, fehl io.Writer) int {
	fs := flags("abmelden", fehl)
	konfig := fs.String("konfig", "", "Konfigurationsdatei")
	if fs.Parse(args) != nil {
		return codeAufruf
	}
	if *konfig == "" {
		fmt.Fprintln(fehl, "abmelden braucht --konfig")
		return codeAufruf
	}
	ctx, ab := context.WithTimeout(context.Background(), 30*time.Second)
	defer ab()
	if err := helfer.Abmelden(ctx, *konfig); err != nil {
		fmt.Fprintf(fehl, "Abmelden gescheitert: %v\n", err)
		return codeFehler
	}
	fmt.Fprintln(aus, "Abgemeldet.")
	return 0
}
