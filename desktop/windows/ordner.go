// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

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
//	%APPDATA%\Bobine       Einstellungen: Serverliste, Fenster, Update-Stand.
//	                      Wandert bei Roaming-Profilen mit.
//	%LOCALAPPDATA%\Bobine  WebView2 (Anmeldung, Cookies, Zwischenspeicher)
//	                      und geladene Installer. Bleibt auf dem Rechner.
//
// BOBINE_DESKTOP_DATEN legt beides unter einen Ordner (Selbsttest).
//
// Bobine hiess früher Lumen; die Ordner hiessen dann …\Lumen. Beim ersten
// Start ziehen sie um (datenUebernehmen).
func einstellungsOrdner() string {
	if d := umgebung("BOBINE_DESKTOP_DATEN"); d != "" {
		return filepath.Join(d, "einstellungen")
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "Bobine")
	}
	return filepath.Join(os.TempDir(), "Bobine")
}

func lokalerOrdner() string {
	if d := umgebung("BOBINE_DESKTOP_DATEN"); d != "" {
		return filepath.Join(d, "lokal")
	}
	// Unter Windows ist das %LOCALAPPDATA%.
	if d, err := os.UserCacheDir(); err == nil {
		return filepath.Join(d, "Bobine")
	}
	return filepath.Join(os.TempDir(), "Bobine")
}

// umgebung liest eine Umgebungsvariable BOBINE_…, sonst die alte LUMEN_….
func umgebung(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	if rest, ok := strings.CutPrefix(name, "BOBINE_"); ok {
		return os.Getenv("LUMEN_" + rest)
	}
	return ""
}

// datenUebernehmen holt die Ordner aus der Zeit, als Bobine noch Lumen
// hiess: %APPDATA%\Lumen → %APPDATA%\Bobine (Serverliste, Fenster,
// Update-Stand) und %LOCALAPPDATA%\Lumen → %LOCALAPPDATA%\Bobine
// (WebView2-Profil mit den Anmeldungen bei den Servern). Meist hat das der
// Installer schon getan; das hier fängt den Rest ab (etwa wenn ein Ordner
// beim Installieren gesperrt war). Zurück kommen Zeilen fürs Protokoll.
func datenUebernehmen() []string {
	if umgebung("BOBINE_DESKTOP_DATEN") != "" {
		return nil
	}
	var meldungen []string
	if d, err := os.UserConfigDir(); err == nil {
		meldungen = append(meldungen, ordnerUebernehmen(filepath.Join(d, "Lumen"), filepath.Join(d, "Bobine"), true)...)
	}
	if d, err := os.UserCacheDir(); err == nil {
		meldungen = append(meldungen, ordnerUebernehmen(filepath.Join(d, "Lumen"), filepath.Join(d, "Bobine"), false)...)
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
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, pfad)
}
