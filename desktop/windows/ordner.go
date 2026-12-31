// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Zwei Ordner, wie unter Windows üblich:
//
//	%APPDATA%\Bobcine       Einstellungen: Serverliste, Fenster, Update-Stand.
//	                      Wandert bei Roaming-Profilen mit.
//	%LOCALAPPDATA%\Bobcine  WebView2 (Anmeldung, Cookies, Zwischenspeicher)
//	                      und geladene Installer. Bleibt auf dem Rechner.
//
// BOBCINE_DESKTOP_DATEN legt beides unter einen Ordner (Selbsttest).
//
// Bobcine hiess früher Bobine, davor Lumen; die Ordner hiessen dann
// …\Bobine bzw. …\Lumen. Beim ersten Start ziehen sie um (datenUebernehmen).
func einstellungsOrdner() string {
	if d := umgebung("BOBCINE_DESKTOP_DATEN"); d != "" {
		return filepath.Join(d, "einstellungen")
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "Bobcine")
	}
	return filepath.Join(os.TempDir(), "Bobcine")
}

func lokalerOrdner() string {
	if d := umgebung("BOBCINE_DESKTOP_DATEN"); d != "" {
		return filepath.Join(d, "lokal")
	}
	// Unter Windows ist das %LOCALAPPDATA%.
	if d, err := os.UserCacheDir(); err == nil {
		return filepath.Join(d, "Bobcine")
	}
	return filepath.Join(os.TempDir(), "Bobcine")
}

// umgebung liest eine Umgebungsvariable BOBCINE_…, sonst die alten
// BOBINE_… und LUMEN_… (in dieser Reihenfolge).
func umgebung(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	if rest, ok := strings.CutPrefix(name, "BOBCINE_"); ok {
		for _, alt := range altNamen {
			if v := os.Getenv(strings.ToUpper(alt) + "_" + rest); v != "" {
				return v
			}
		}
	}
	return ""
}

// altNamen: die früheren Namen der App, der jüngste zuerst. So hiessen die
// Ordner unter %APPDATA% und %LOCALAPPDATA%.
var altNamen = []string{"Bobine", "Lumen"}

// datenUebernehmen holt die Ordner aus der Zeit, als Bobcine noch Bobine
// (davor Lumen) hiess: %APPDATA%\Bobine → %APPDATA%\Bobcine (Serverliste,
// Fenster, Update-Stand) und %LOCALAPPDATA%\Bobine → %LOCALAPPDATA%\Bobcine
// (WebView2-Profil mit den Anmeldungen bei den Servern und den
// Einstellungen der Web-App). Gibt es keinen Bobine-Ordner, aber einen von
// Lumen, kommt der; ist der neue Ordner schon da, bleibt alles, wie es ist. Meist hat das der
// Installer schon getan; das hier fängt den Rest ab (etwa wenn ein Ordner
// beim Installieren gesperrt war). Zurück kommen Zeilen fürs Protokoll.
func datenUebernehmen() []string {
	if umgebung("BOBCINE_DESKTOP_DATEN") != "" {
		return nil
	}
	var meldungen []string
	for _, alt := range altNamen {
		if d, err := os.UserConfigDir(); err == nil {
			meldungen = append(meldungen, ordnerUebernehmen(filepath.Join(d, alt), filepath.Join(d, "Bobcine"), true)...)
		}
		if d, err := os.UserCacheDir(); err == nil {
			meldungen = append(meldungen, ordnerUebernehmen(filepath.Join(d, alt), filepath.Join(d, "Bobcine"), false)...)
		}
	}
	return meldungen
}

// ordnerUebernehmen benennt alt in neu um, wenn es neu noch nicht gibt.
// Geht das nicht (eine Datei ist gesperrt, etwa weil die alte App noch
// läuft) und ist dateienKopieren gesetzt, werden wenigstens die Dateien
// der obersten Ebene kopiert — die Serverliste ist das Wichtigste. Das
// WebView2-Profil wird nie halb kopiert: Dann meldet man sich neu an.
func ordnerUebernehmen(alt, neu string, dateienKopieren bool) []string {
	if _, err := os.Stat(neu); err == nil {
		return nil
	}
	fi, err := os.Stat(alt)
	if err != nil || !fi.IsDir() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(neu), 0o700); err != nil {
		return []string{"Übernahme aus " + alt + ": " + err.Error()}
	}
	if err := os.Rename(alt, neu); err == nil {
		return []string{"übernommen: " + alt + " → " + neu}
	} else if !dateienKopieren {
		return []string{"nicht übernommen (" + err.Error() + "): " + alt + " — bei den Servern neu anmelden"}
	}
	eintraege, err := os.ReadDir(alt)
	if err != nil {
		return []string{"Übernahme aus " + alt + ": " + err.Error()}
	}
	if err := os.MkdirAll(neu, 0o700); err != nil {
		return []string{"Übernahme nach " + neu + ": " + err.Error()}
	}
	n := 0
	for _, e := range eintraege {
		if !e.Type().IsRegular() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(alt, e.Name()))
		if err != nil {
			continue
		}
		if os.WriteFile(filepath.Join(neu, e.Name()), b, 0o600) == nil {
			n++
		}
	}
	return []string{fmt.Sprintf("kopiert: %d Dateien aus %s → %s", n, alt, neu)}
}

// jsonLesen liest eine Datei in v. Fehlt sie, bleibt v, wie es ist.
func jsonLesen(pfad string, v any) error {
	b, err := os.ReadFile(pfad)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// jsonSchreiben schreibt erst daneben und benennt dann um: Stürzt der
// Rechner mittendrin ab, bleibt die alte Datei ganz statt halb.
func jsonSchreiben(pfad string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(pfad), 0o700); err != nil {
		return err
	}
	tmp := pfad + ".neu"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	// Erst auf die Platte, dann umbenennen: Sonst steht nach einem
	// Stromausfall unter dem Namen eine Datei voller Nullen.
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, pfad)
}
