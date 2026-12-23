// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Package helfer ist der Umwandlungs-Helfer (cmd/bobcine-helfer): ein
// Programm auf einem zweiten Rechner, das für den Bobcine-Server alte
// Filme neu kodiert.
//
// Warum ein eigenes Programm statt eines zweiten Bobcine-Servers: Der
// Helfer soll auf einem Spiele-PC laufen, ohne dass man es merkt. Er hat
// keine Bibliothek, keine Datenbank, keine Oberfläche und keinen offenen
// Port — er fragt den Server nach Arbeit (helferapi), lädt die Quelle,
// rechnet mit internal/kodieren, lädt das Ergebnis hoch und räumt auf.
// Alles, was entscheidet (welche Datei, ersetzen oder daneben legen,
// Prüfung), bleibt beim Server.
//
// Gesteuert wird er über eine kleine JSON-Datei (Konfig), die er alle
// zwei Sekunden neu liest; was er gerade tut, schreibt er in eine zweite
// (Stand). So braucht die Windows-App keine eigene Schnittstelle zum
// Helfer — sie schreibt die eine Datei und liest die andere.
package helfer

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Zeitfenster: Arbeiten nur zwischen Von und Bis (Ortszeit, „22:00").
// Über Mitternacht geht (Von > Bis). Von = Bis heisst den ganzen Tag.
type Zeitfenster struct {
	An  bool   `json:"an"`
	Von string `json:"von"`
	Bis string `json:"bis"`
}

// Konfig: die Datei, mit der der Helfer gesteuert wird (Format im
// Bauplan docs/entwicklung/umwandlungs-helfer.md).
type Konfig struct {
	Server     string `json:"server"`
	HelferID   string `json:"helferId"`
	Schluessel string `json:"schluessel"`
	// SchluesselGeschuetzt: unter Windows der Schlüssel mit DPAPI an das
	// Windows-Konto gebunden (Base64). In schluessel steht dann nur
	// schluesselMarke — die Windows-App sieht daran weiter, dass der
	// Helfer gekoppelt ist, und leert das Feld beim Abmelden.
	SchluesselGeschuetzt string `json:"schluesselGeschuetzt,omitempty"`
	Name                 string `json:"name"`
	// Arbeitsordner: hier liegen Quelle und Ergebnis während eines
	// Auftrags. Leer = Vorgabe (siehe Arbeitsordner).
	Arbeitsordner string `json:"arbeitsordner"`
	// Verfahren: „auto" (oder leer) = das schnellste, sonst nvenc, qsv,
	// amf, vaapi, software.
	Verfahren         string      `json:"verfahren"`
	FFmpeg            string      `json:"ffmpeg"`
	FFprobe           string      `json:"ffprobe"`
	Zeitfenster       Zeitfenster `json:"zeitfenster"`
	PauseBeiBenutzung bool        `json:"pauseBeiBenutzung"`
	PauseBeiVollbild  bool        `json:"pauseBeiVollbild"`
	Pausiert          bool        `json:"pausiert"`
	// PauseWiedergabe setzt die Windows-App, solange ihr eigener Player
	// einen Film abspielt, und nimmt es danach zurück. Getrennt von
	// Pausiert, damit sie eine Pause von Hand nie überschreibt.
	PauseWiedergabe bool `json:"pauseWiedergabe,omitempty"`
}

// NeueKonfig: die Vorgaben für einen frisch gekoppelten Helfer.
func NeueKonfig() Konfig {
	return Konfig{Verfahren: "auto", PauseBeiVollbild: true,
		Zeitfenster: Zeitfenster{Von: "22:00", Bis: "07:00"}}
}

// Gekoppelt: hat der Helfer einen Schlüssel?
func (k Konfig) Gekoppelt() bool {
	return k.Server != "" && k.HelferID != "" && k.Schluessel != ""
}

// ErrNichtGekoppelt: die Konfiguration hat keinen Schlüssel.
var ErrNichtGekoppelt = errors.New("der Helfer ist nicht gekoppelt (zuerst „bobcine-helfer koppeln“)")

// LadeKonfig liest die Konfiguration. Fehlende Felder bleiben leer;
// pauseBeiVollbild gilt als an, wenn es in der Datei nicht steht.
func LadeKonfig(pfad string) (Konfig, error) {
	b, err := os.ReadFile(pfad)
	if err != nil {
		return Konfig{}, err
	}
	k := NeueKonfig()
	k.Verfahren = ""
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &k); err != nil {
		return Konfig{}, fmt.Errorf("konfiguration unlesbar: %w", err)
	}
	k.Server = strings.TrimRight(strings.TrimSpace(k.Server), "/")
	switch {
	case k.Schluessel == schluesselMarke:
		roh, err := base64.StdEncoding.DecodeString(k.SchluesselGeschuetzt)
		if err == nil {
			roh, err = auspacken(roh)
		}
		if err != nil {
			return Konfig{}, errSchluesselUnlesbar
		}
		k.Schluessel = string(roh)
	case k.Schluessel != "" && schutzMoeglich:
		// Eine Datei von früher mit dem Schlüssel im Klartext: gleich
		// geschützt neu schreiben. Scheitert das, läuft der Helfer mit
		// dem gelesenen Schlüssel trotzdem weiter.
		_ = SpeichereKonfig(pfad, k)
	}
	k.SchluesselGeschuetzt = ""
	return k, nil
}

// schluesselMarke steht in „schluessel", wenn der echte Schlüssel
// geschützt in „schluesselGeschuetzt" liegt.
const schluesselMarke = "dpapi"

// errSchluesselUnlesbar: Der geschützte Schlüssel gehört einem anderen
// Windows-Konto oder PC (kopierte helfer.json) oder ist beschädigt.
var errSchluesselUnlesbar = errors.New("der gespeicherte Schlüssel lässt sich unter diesem Windows-Konto nicht lesen — bitte den Helfer neu koppeln")

// SpeichereKonfig schreibt die Konfiguration atomar und nur für den
// Benutzer lesbar (0600 — der Schlüssel steht darin). Felder, die dieses
// Programm nicht kennt (eine neuere Windows-App), bleiben erhalten.
func SpeichereKonfig(pfad string, k Konfig) error {
	// Unter Windows nie im Klartext: DPAPI, gebunden an das Konto.
	k.SchluesselGeschuetzt = ""
	if k.Schluessel != "" && k.Schluessel != schluesselMarke && schutzMoeglich {
		geschuetzt, err := schuetzen([]byte(k.Schluessel))
		if err != nil {
			return fmt.Errorf("schlüssel schützen: %w", err)
		}
		k.Schluessel, k.SchluesselGeschuetzt = schluesselMarke, base64.StdEncoding.EncodeToString(geschuetzt)
	}
	neu, err := json.Marshal(k)
	if err != nil {
		return err
	}
	var alles map[string]json.RawMessage
	if alt, err := os.ReadFile(pfad); err == nil {
		_ = json.Unmarshal(bytes.TrimPrefix(alt, []byte("\xef\xbb\xbf")), &alles)
	}
	if alles == nil {
		alles = map[string]json.RawMessage{}
	}
	var bekannt map[string]json.RawMessage
	if err := json.Unmarshal(neu, &bekannt); err != nil {
		return err
	}
	for s, v := range bekannt {
		alles[s] = v
	}
	if k.SchluesselGeschuetzt == "" && k.Schluessel != schluesselMarke {
		// Ohne Schlüssel (abgemeldet) oder ohne DPAPI: kein alter
		// geschützter Wert bleibt liegen.
		delete(alles, "schluesselGeschuetzt")
	}
	b, err := json.MarshalIndent(alles, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(pfad), 0o700); err != nil {
		return err
	}
	return atomarSchreiben(pfad, append(b, '\n'), 0o600)
}

// StandPfad: wohin der Helfer schreibt, was er tut.
func StandPfad(konfigPfad string) string { return konfigPfad + ".stand.json" }

// atomarSchreiben: erst eine temporäre Datei daneben, dann umbenennen —
// wer liest, sieht nie eine halbe Datei. Unter Windows kann das
// Umbenennen kurz scheitern, wenn die App die Datei gerade offen hat;
// dann ein paar Mal neu versuchen.
func atomarSchreiben(pfad string, inhalt []byte, rechte os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(pfad), "."+filepath.Base(pfad)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(inhalt); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, rechte); err != nil {
		os.Remove(tmp)
		return err
	}
	for i := 0; ; i++ {
		err = os.Rename(tmp, pfad)
		if err == nil || i >= 4 {
			break
		}
		kurzWarten(i)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
