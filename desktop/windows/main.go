// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Bobcine für Windows — ein Fenster für die Web-App eines Bobcine-Servers.
//
// Die Oberfläche bleibt die des Servers: Was dort neu dazukommt, hat die
// App ohne eigenes Update. Die Hülle selbst kümmert sich nur um das, was
// ein Browser-Tab nicht kann — mehrere Server merken und wechseln, ein
// eigenes Fenster mit Symbol in der Taskleiste, Vollbild über das ganze
// Fenster, Medientasten, Links im Standardbrowser und ein Hinweis, wenn
// es eine neue Fassung gibt.
//
// Gezeichnet wird mit WebView2, dem Chromium von Windows, das auf jedem
// Windows 10/11 ohnehin bereitliegt. Darum ist das Programm klein: kein
// eigener Browser, kein Electron.
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// version kommt beim Bauen aus dem Tag der Veröffentlichung:
//
//	go build -ldflags "-X main.version=0.4.0"
//
// „dev" heisst: selbst gebaut. Dann fragt Bobcine nie nach Updates.
var version = "dev"

// standardRepository: wo die Fassungen liegen (Update-Hinweis) — das
// öffentliche Release-Repository mit den fertigen Programmen, ohne
// Quelltext. BOBCINE_UPDATE_REPO (owner/name) nimmt ein anderes.
const standardRepository = "ada462790-beep/bobcine-releases"

// fruehereRepositories: Dort erschienen die Fassungen bis v0.1.43. Solange
// es das Release-Repository noch nicht gibt (404), sieht die App hier nach.
var fruehereRepositories = []string{"ada462790-beep/bobcine"}

// repoMuster: owner/name, wie GitHub sie erlaubt.
var repoMuster = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)

// updateRepository: wo die App nach Updates sieht, und wo sonst noch. Eine
// unbrauchbare Angabe in BOBCINE_UPDATE_REPO legt die Updates nicht still.
func updateRepository() (repo string, ersatz []string) {
	if r := strings.TrimSpace(umgebung("BOBCINE_UPDATE_REPO")); repoMuster.MatchString(r) {
		return r, nil
	}
	return standardRepository, fruehereRepositories
}

// webseite: die Webseite des Projekts. Nur zum Anzeigen (Über Bobcine) —
// die App ruft sie nie von selbst auf.
const webseite = "https://bobcine.com"

// Standardanschluss eines Bobcine-Servers.
const standardPort = "8097"

func main() {
	zeigeVersion := flag.Bool("version", false, "Fassung ausgeben und beenden")
	selbsttest := flag.String("selbsttest", "", "Fenster öffnen, Bilder in diesen Ordner schreiben, beenden (für die Prüfung beim Bauen)")
	selbsttestWeb := flag.String("selbsttest-web", "", "Ordner der Web-App (server/cmd/bobcine/web), die der Schein-Server im Selbsttest ausliefert")
	selbsttestFilm := flag.String("selbsttest-film", "", "Testfilm (MKV), den der Schein-Server im Selbsttest für den eigenen Player ausliefert")
	debug := flag.Bool("debug", false, "Entwicklerwerkzeuge (F12) erlauben")
	// „Mit Windows starten" (Umwandlungs-Helfer, helfer.go): minimiert in
	// der Taskleiste, ohne sich nach vorn zu drängen.
	hintergrund := flag.Bool("hintergrund", false, "minimiert starten (bei der Anmeldung an Windows)")
	flag.Parse()

	if *zeigeVersion {
		fmt.Println("Bobcine für Windows", version)
		return
	}
	os.Exit(starten(optionen{selbsttest: *selbsttest, selbsttestWeb: *selbsttestWeb, selbsttestFilm: *selbsttestFilm, debug: *debug,
		hintergrund: *hintergrund}))
}

type optionen struct {
	selbsttest     string
	selbsttestWeb  string
	selbsttestFilm string
	debug          bool
	hintergrund    bool
}
