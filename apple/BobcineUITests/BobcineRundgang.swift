// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest

/// Ein Gang durch iPhone-, iPad- und Mac-App mit Bildschirmfotos
/// (Simulator-Ablauf, .github/workflows/simulator.yml).
final class BobcineRundgang: Rundgang {

    /// Am iPhone die Reiter unten, an iPad und Mac die Seitenleiste.
    var telefon: Bool {
        #if os(iOS)
        return UIDevice.current.userInterfaceIdiom == .phone
        #else
        return false
        #endif
    }

    /// Nach dem Start auf die Startseite warten. Auf einem ausgelasteten
    /// Rechner antwortete der Testserver beim ersten Start einmal erst nach
    /// einer halben Minute — die App zeigte da schon „Der Server ist nicht
    /// erreichbar", und der ganze Rundgang lief ins Leere. Dann die App
    /// einmal neu starten; sie meldet sich wieder selbst an.
    func aufStartseiteWarten() -> XCUIElement? {
        let muster = "^(Startseite|Home|Weiterschauen|Continue Watching)$"
        for _ in 0..<2 {
            if let da = warte(muster, 45) { return da }
            guard element("^(Verbinden|Connect)$") != nil else { return nil }
            app.terminate()
            Thread.sleep(forTimeInterval: 3)
            app.launch()
        }
        return warte(muster, 45)
    }

    func bereich(_ name: String, _ muster: String) -> Bool {
        #if os(iOS)
        if telefon {
            let p = NSPredicate(format: "label MATCHES[c] %@", muster)
            let knopf = app.tabBars.buttons.matching(p).firstMatch
            if knopf.waitForExistence(timeout: 5) {
                knopf.tap()
                Thread.sleep(forTimeInterval: 3)
                foto(name)
                return true
            }
        }
        #elseif os(macOS)
        // Die Zeile der Seitenleiste, nicht eine gleichnamige Überschrift
        // auf der Seite („Filmreihen").
        let leiste = fenster.outlines.firstMatch
        if leiste.waitForExistence(timeout: 5), let zeile = zeilentext(muster, in: leiste) {
            druecken(zeile)
            Thread.sleep(forTimeInterval: 3)
            foto(name)
            return true
        }
        #endif
        return schritt(name, muster)
    }

    /// Der erste Start nach dem Verbinden: Profilwahl, die Serverliste mit
    /// beiden Adressen („Zu Hause" und „Unterwegs"), Passwort, angemeldet.
    /// Läuft vor den anderen (XCTest ordnet nach Namen) und meldet sich
    /// dabei an.
    func testErststart() {
        #if os(iOS)
        geraet = telefon ? "iphone-erst" : "ipad-erst"
        if !telefon { XCUIDevice.shared.orientation = .landscapeLeft }
        #elseif os(macOS)
        geraet = "mac-erst"
        #endif
        starten(erststart: true)
        let wer = warte("^Admin.*", 45)
        Thread.sleep(forTimeInterval: 2)
        foto("profilwahl", wer == nil ? "keine Profilwahl" : "", ok: wer != nil)
        if schritt("serverliste", "^(Server wechseln|Anderer Server|Switch Server|Other Server)$") {
            let zuHause = warte(".*(Zu Hause|At home).*", 4)
            foto("serverliste-wege", zuHause == nil ? "keine zwei Adressen in der Zeile" : "", ok: zuHause != nil)
            // Wieder hinein: ein Tipp auf den Server.
            if let zuHause { druecken(zuHause) }
            Thread.sleep(forTimeInterval: 3)
        }
        guard let admin = warte("^Admin.*", 20) else {
            foto("profilwahl-wieder", "keine Profilwahl nach der Serverliste", ok: false)
            berichtAnhaengen()
            return
        }
        druecken(admin)
        Thread.sleep(forTimeInterval: 2)
        foto("passwort")
        let feld = flaeche.secureTextFields.firstMatch
        if feld.waitForExistence(timeout: 5) {
            druecken(feld)
            feld.typeText(testPasswort + "\n")
        }
        let start = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 30)
        Thread.sleep(forTimeInterval: 3)
        foto("angemeldet", start == nil ? "nach dem Passwort nicht angemeldet" : "", ok: start != nil)
        berichtAnhaengen()
    }

    #if os(iOS)
    /// Mit sehr grosser Schrift (Bedienungshilfen › Grössere Schrift):
    /// Startseite, eine Titelseite, „Ich" und die Einstellungen. Nur am
    /// iPhone — dort wird es zuerst eng.
    func testGrosseSchrift() throws {
        guard telefon else { throw XCTSkip("nur am iPhone") }
        geraet = "iphone-gross"
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityL"]
        starten()
        let start = aufStartseiteWarten()
        Thread.sleep(forTimeInterval: 4)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        nachUnten()
        foto("startseite-unten")
        if bereich("filme", "^(Filme|Movies)$") {
            // Mit so grosser Schrift steht der Film weiter unten im Raster.
            for _ in 0..<6 where warte("^Inception.*", 1) == nil { nachUnten() }
            if schritt("film-inception", "^Inception.*") {
                nachUnten()
                foto("film-inception-unten")
                nachUnten()
                foto("film-inception-ganz-unten")
                zurueck()
            }
        }
        if bereich("ich", "^(Ich|Me|Admin)$") {
            nachUnten(2)
            foto("ich-unten")
            if seite("einstellungen", einstellungenMuster, ziel: "^(Einstellungen|Settings)$") {
                if seite("einstellungen-profil", "^(Profil|Profile), .*", ziel: "^(Profil|Profile)$") {
                    nachUnten(3)
                    foto("einstellungen-profil-unten")
                    zurueck()
                }
                zurueck()
            }
        }
        berichtAnhaengen()
    }
    #endif

    func testRundgang() {
        #if os(iOS)
        geraet = telefon ? "iphone" : "ipad"
        if !telefon { XCUIDevice.shared.orientation = .landscapeLeft }
        #elseif os(macOS)
        geraet = "mac"
        #endif
        starten()

        let start = aufStartseiteWarten()
        Thread.sleep(forTimeInterval: 4)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        nachUnten()
        foto("startseite-weiter-unten")
        nachUnten(2)
        foto("startseite-ganz-unten")
        nachOben(4)

        // Filme, Filmreihen
        if bereich("filme", "^(Filme|Movies)$") {
            if schritt("film-inception", "^Inception.*") {
                nachUnten()
                foto("film-inception-unten")
                // Aus der Besetzung zur Personenseite (Foto oder Initialen,
                // „In der Mediathek", „Weitere Filme und Serien").
                #if os(iOS)
                // Die Besetzung liegt nach dem Scrollen oft unter der
                // Navigationsleiste — erst ein Stück zurück in die Mitte.
                if let p = warte("^(Alles mit|Everything with) .*", 5), p.frame.midY < app.frame.height * 0.35 {
                    app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.4))
                        .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.7)))
                    Thread.sleep(forTimeInterval: 1)
                }
                #endif
                if schritt("person", "^(Alles mit|Everything with) .*", warten: 4) {
                    nachUnten()
                    foto("person-unten")
                    zurueck()
                }
                nachUnten()
                foto("film-inception-ganz-unten")
                zurueck()
            }
            if schritt("film-avatar", "^Avatar.*") {
                if let fassung = warte("(?i).*(Fassung|Version).*", 3) {
                    druecken(fassung)
                    Thread.sleep(forTimeInterval: 1.5)
                    foto("film-avatar-fassung")
                    #if os(iOS)
                    app.swipeDown()
                    #else
                    app.typeKey(.escape, modifierFlags: [])
                    #endif
                }
                zurueck()
            }
            // Das Raster lädt nur, was in der Nähe ist: nach Person und
            // Titelseiten erst wieder an den Anfang.
            nachOben(4)
            // „Der Pate" steht unter P (ohne Artikel sortiert), ganz unten im
            // Raster, das nur lädt, was in der Nähe ist: hinunterscrollen.
            for _ in 0..<5 where warte("^Der Pate.*", 2) == nil {
                nachUnten()
            }
            if schritt("film-der-pate", "^Der Pate.*") { zurueck() }
        }
        // Filmreihen: am iPhone über die Zeile auf der Startseite, an iPad
        // und Mac in der Seitenleiste.
        if telefon {
            if bereich("startseite-filmreihen", "^(Startseite|Home)$"),
               schritt("filmreihen", "^(Filmreihen|Franchises|Collections).*") {
                if schritt("filmreihe-dark-knight", ".*Dark Knight Collection.*") { zurueck() }
                zurueck()
            }
        } else if bereich("filmreihen", "^(Filmreihen|Franchises|Collections)$") {
            if schritt("filmreihe-dark-knight", ".*Dark Knight Collection.*") { zurueck() }
        }

        // Serien mit Staffelwahl
        if bereich("serien", "^(Serien|Shows|TV Shows)$") {
            if schritt("serie-breaking-bad", "^Breaking Bad.*") {
                staffelDerNaechstenFolge()
                nachUnten()
                foto("serie-folgen")
                if schritt("serie-staffelwahl", "^(Staffel 1|Season 1|Staffel 01).*") {
                    if schritt("serie-specials", "^(Specials|Staffel 0|Season 0|Extras).*") {
                        _ = schritt("serie-staffelwahl-2", "^(Specials|Staffel 0|Season 0|Extras).*", warten: 1.5)
                    }
                    _ = schritt("serie-staffel-2", "^(Staffel 2|Season 2).*")
                }
                zurueck()
            }
        }

        // Suche
        if bereich("suche", "^(Suchen|Suche|Search)$") {
            let feld = flaeche.searchFields.firstMatch.exists ? flaeche.searchFields.firstMatch : flaeche.textFields.firstMatch
            if feld.waitForExistence(timeout: 5) {
                druecken(feld)
                feld.typeText("Dark")
                Thread.sleep(forTimeInterval: 3)
                foto("suche-dark")
                #if os(iOS)
                // Die Tastatur wieder weg — sie lag sonst über der Leiste
                // unten, und „Ich" liess sich nicht mehr tippen.
                feld.typeText("\n")
                Thread.sleep(forTimeInterval: 1)
                #endif
            }
        }

        // Profil und Einstellungen
        if bereich("ich", "^(Ich|Me|Admin)$") {
            nachUnten()
            foto("ich-unten")
            nachUnten(2)
            foto("ich-ganz-unten")
            // Am iPhone führt unter „Ich" eine Zeile zu den Einstellungen;
            // an iPad und Mac stehen sie gleich auf der Seite „Profil". In
            // Bereichen, wie im Browser.
            if telefon { seite("einstellungen", einstellungenMuster, ziel: "^(Einstellungen|Settings)$") }
            if seite("einstellungen-wiedergabe", "^(Wiedergabe|Playback), .*", ziel: "^(Wiedergabe|Playback)$") { zurueck() }
            // Profil: ganz unten „Konto löschen" — für den Besitzer
            // ausgegraut, mit dem Grund darunter.
            if seite("einstellungen-profil", "^(Profil|Profile), .*", ziel: "^(Profil|Profile)$") {
                for _ in 0..<4 where warte("^(Konto löschen|Delete Account)$", 1).map({ !sichtbar($0) }) ?? true {
                    nachUnten()
                }
                let knopf = warte("^(Konto löschen|Delete Account)$", 3)
                foto("konto-loeschen", knopf == nil ? "kein „Konto löschen“" : "", ok: knopf != nil)
                zurueck()
            }
            if seite("einstellungen-privat", "^(Privatsphäre|Privacy), .*", ziel: "^(Privatsphäre|Privacy)$") {
                nachUnten()
                foto("einstellungen-privat-unten")
                if schritt("bewertungen-tmdb", "^(Mit TMDb abgleichen|Sync with TMDb).*", warten: 4) { zurueck() }
                zurueck()
            }
            if telefon { zurueck() }
            // Wünsche: am iPhone eine Zeile unter „Ich", an iPad und Mac
            // ein Eintrag der Seitenleiste.
            if seite("wuensche", "^(Wünsche|Requests)(,.*)?$", ziel: "^(Wünsche|Requests)$") {
                nachUnten()
                foto("wuensche-unten")
                if telefon { zurueck() }
            }
        }

        #if os(macOS)
        // Am Mac noch, was in der Seitenleiste steht und oben nicht vorkam.
        for (name, muster) in [
            ("merkliste", "^(Merkliste|Watchlist)$"),
            ("favoriten", "^(Favoriten|Favorites|Favourites)$"),
            ("listen", "^(Listen|Lists|Playlists)$"),
            ("neuigkeiten", "^(Neuigkeiten|News|What.s New)(,.*)?$"),
            ("downloads", "^Downloads$"),
        ] {
            _ = bereich(name, muster)
        }
        #endif

        // Wiedergabe aus „Weiterschauen"
        if bereich("startseite-wiedergabe", "^(Startseite|Home)$") {
            // „Weiterschauen" spielt beim Tipp gleich ab, wie im Browser —
            // die Karte heisst „Interstellar, Weiter bei … ansehen".
            // Steht im Stapel der Startseite noch eine Seite (Filmreihen),
            // erst zurück an den Anfang.
            // Nur am iPhone: am iPad zog das Wischen vom Rand das Fenster weg,
            // und die Seitenleiste setzt den Stapel ohnehin zurück.
            if telefon {
                for _ in 0..<3 where warte(weiterKarte, 3) == nil {
                    zurueck()
                }
            }
            if schritt("wiedergabe", weiterKarte, warten: 12) {
                #if os(iOS)
                app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
                #endif
                Thread.sleep(forTimeInterval: 1)
                foto("wiedergabe-steuerung")
                #if os(iOS)
                playerSchliessen()
                #endif
            }
        }
        #if os(iOS)
        // Ganz zuletzt die Profilwahl: Danach ist niemand mehr angemeldet
        // (der nächste Start meldet sich wieder selbst an).
        if bereich("profilwahl-ich", "^(Ich|Me|Admin)$") {
            for _ in 0..<5 where warte("^(Profil wechseln|Switch Profile)$", 2) == nil { nachUnten() }
            _ = schritt("profilwahl", "^(Profil wechseln|Switch Profile)$", warten: 4)
        }
        #endif
        berichtAnhaengen()
    }

    #if os(macOS)
    // MARK: - Mac: Verwaltung und „Hell"

    /// Die Unterseiten der Verwaltung, wie sie in der Liste stehen.
    let verwaltungsSeiten: [(String, String)] = [
        ("bibliotheken", "^(Bibliotheken|Libraries)$"),
        ("wuensche", "^(Wünsche|Requests)$"),
        ("aufraeumen", "^(Aufräumen|Clean ?Up)$"),
        ("sammlungen", "^(Sammlungen|Collections)$"),
        ("untertitel", "^(Untertitel von OpenSubtitles|Subtitles from OpenSubtitles)$"),
        ("wiedergaben", "^(Aktive Wiedergaben|Active .*)$"),
        ("protokoll", "^(Protokoll|Log)$"),
        ("konten", "^(Konten und Rechte|Accounts and .*)$"),
        ("server", "^(Name, Sprache, Metadaten, Fernzugriff|Name, Language, .*)$"),
        ("plus", "^Bobcine Plus$"),
        ("umwandeln", "^(Umwandeln|Transcoding|Conversion)$"),
        ("mkv", "^(In MKV umwandeln|Convert to MKV)$"),
        ("gruppen", "^(Gruppen|Groups)$"),
        ("updates", "^Updates(,.*)?$"),
        ("sicherung", "^(Sicherung|Backup)$"),
        ("sperre", "^(Verwaltungssperre|Admin Lock)$"),
    ]

    /// Das Element am weitesten rechts im Fenster — die Zeile im Inhalt,
    /// nicht der gleichnamige Eintrag der Seitenleiste („Wünsche").
    func rechts(_ muster: String) -> XCUIElement? {
        let p = NSPredicate(format: "value MATCHES[c] %@", muster)
        let l = NSPredicate(format: "label MATCHES[c] %@", muster.replacingOccurrences(of: "$", with: "(,.*)?$"))
        // Mehrmals: Gleich nach dem Zurück ist die Liste noch nicht da.
        for _ in 0..<5 {
            let da = (fenster.staticTexts.matching(p).allElementsBoundByIndex
                      + fenster.buttons.matching(l).allElementsBoundByIndex)
                .filter { $0.exists && !$0.frame.isEmpty && $0.frame.minX > fenster.frame.minX + 215 }
                // „Sicherung" steht oben auch beim Zustand des Servers: Von
                // zwei etwa gleich weit rechts zählt die untere, die Zeile.
                .max { abs($0.frame.minX - $1.frame.minX) > 40 ? $0.frame.minX < $1.frame.minX : $0.frame.minY < $1.frame.minY }
            if let da { return da }
            Thread.sleep(forTimeInterval: 1.5)
        }
        return nil
    }

    /// In die Verwaltung und durch ihre Unterseiten: je ein Bild oben und
    /// eins weiter unten.
    func verwaltungAnsehen(_ seiten: [(String, String)]) {
        guard bereich("verwaltung", "^(Verwaltung|Admin)$") else { return }
        // Mit einer Verwaltungssperre fragt der Mac zuerst nach dem Code.
        let feld = flaeche.secureTextFields.firstMatch
        if feld.waitForExistence(timeout: 3) {
            feld.click()
            feld.typeText(testPasswort + "\n")
            Thread.sleep(forTimeInterval: 2)
            foto("verwaltung-entsperrt")
        }
        nachUnten()
        foto("verwaltung-unten")
        nachOben(2)
        for (name, muster) in seiten {
            // Weit unten in der Liste gibt es die Zeile erst nach dem Scrollen.
            if ["sicherung", "sperre"].contains(name) { nachUnten(2) }
            guard let zeile = rechts(muster) else {
                foto("verwaltung-" + name, "nicht gefunden: \(muster)", ok: false)
                continue
            }
            druecken(zeile)
            Thread.sleep(forTimeInterval: 3)
            foto("verwaltung-" + name)
            if name == "wuensche" { wuenscheAufklappen() }
            nachUnten()
            foto("verwaltung-" + name + "-unten")
            zurueck()
        }
    }

    /// Eine Serie mit mehreren Folgen: aufklappen, die Rückfrage vor dem
    /// Löschen (und abbrechen), eine einzelne Folge erfüllen, den Rest in Arbeit.
    func wuenscheAufklappen() {
        guard let serie = warte("^.*, S1: \\d+–.*", 6) else {
            foto("verwaltung-wuensche-einzeln", "keine gebündelte Serie", ok: false)
            return
        }
        let titel = serie.label.components(separatedBy: ", ")[0]
        druecken(serie)
        Thread.sleep(forTimeInterval: 1.5)
        foto("verwaltung-wuensche-einzeln", titel)
        let name = NSRegularExpression.escapedPattern(for: titel)
        if let weg = warte("^(\(name) löschen|Delete \(name))$", 4) {
            druecken(weg)
            Thread.sleep(forTimeInterval: 1.5)
            foto("verwaltung-wuensche-loeschen-frage")
            app.typeKey(.escape, modifierFlags: [])
            Thread.sleep(forTimeInterval: 1)
        }
        if let eine = warte("^\(name) – .*: (Erfüllt|Fulfilled)$", 4) {
            druecken(eine)
            Thread.sleep(forTimeInterval: 4)
            foto("verwaltung-wuensche-eine-erfuellt", titel)
        }
        if let ja = warte("^\(name): (In Arbeit|In Progress)$", 4) {
            druecken(ja)
            Thread.sleep(forTimeInterval: 5)
            foto("verwaltung-wuensche-in-arbeit", titel)
        }
    }

    /// Der Mac: Suche mit Verlauf, ein Wunsch von Anfang bis Ende, Downloads
    /// (Qualität, Film, Staffel) und der Player mit der eigenen Steuerung.
    func testWegeMac() {
        geraet = "mac-wege"
        starten()
        let start = aufStartseiteWarten()
        Thread.sleep(forTimeInterval: 3)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        fensterScrollen(-120)
        Thread.sleep(forTimeInterval: 1)
        foto("startseite-angescrollt")
        sucheMac()
        wunschMac()
        downloadsMac()
        playerMac()
        berichtAnhaengen()
    }

    func suchfeldMac(_ text: String) {
        let feld = flaeche.searchFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else { return }
        feld.click()
        app.typeKey("a", modifierFlags: .command)
        feld.typeText(text)
        Thread.sleep(forTimeInterval: 3)
    }

    func sucheMac() {
        guard bereich("suche-leer", "^(Suchen|Suche|Search)$") else { return }
        suchfeldMac("Dark")
        foto("suche-treffer")
        suchfeldMac("Matrix\n")
        app.typeKey("a", modifierFlags: .command)
        app.typeKey(.delete, modifierFlags: [])
        Thread.sleep(forTimeInterval: 2)
        foto("suche-verlauf")
    }

    func wunschMac() {
        guard bereich("wuensche", "^(Wünsche|Requests)$") else { return }
        let feld = fenster.textFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else { foto("wuensche-feld", "kein Feld", ok: false); return }
        feld.click()
        feld.typeText("Dune")
        Thread.sleep(forTimeInterval: 3)
        foto("wuensche-vorschlaege")
        guard schritt("wuensche-gewuenscht", "^Dune, 2021.*", warten: 1) else { return }
        Thread.sleep(forTimeInterval: 3)
        foto("wuensche-meine")
        if schritt("wuensche-gruppe", "^Küstenlinie, .*S1: 4–24.*") { zurueck() }
        nachOben(2)
        if schritt("wuensche-einer", "^Dune, 2021.*") {
            if let weg = warte("^(Dune löschen|Delete Dune)$", 4) { druecken(weg) }
            Thread.sleep(forTimeInterval: 1.5)
            foto("wuensche-loeschen-frage")
            // Die Rückfrage ist am Mac ein eigenes Blatt; die Eingabetaste wählt
            // dort nicht „Löschen" — darum über den Knopf.
            let ja = fenster.sheets.firstMatch.buttons
                .matching(NSPredicate(format: "label MATCHES %@ OR title MATCHES %@", "^(Löschen|Delete)$", "^(Löschen|Delete)$")).firstMatch
            if ja.waitForExistence(timeout: 3) { ja.click() } else { app.typeKey(.escape, modifierFlags: []) }
            Thread.sleep(forTimeInterval: 2)
            foto("wuensche-geloescht")
        }
    }

    /// Ein Knopf in einem Blatt des Fensters.
    func blattKnopf(_ muster: String) {
        let p = NSPredicate(format: "label MATCHES %@ OR title MATCHES %@", muster, muster)
        let e = fenster.sheets.firstMatch.buttons.matching(p).firstMatch
        if e.waitForExistence(timeout: 4) { e.click() }
        Thread.sleep(forTimeInterval: 1.5)
    }

    func downloadsMac() {
        guard bereich("filme", "^(Filme|Movies)$") else { return }
        for _ in 0..<5 where warte("^Matrix, .*", 2) == nil { nachUnten() }
        if schritt("film-matrix", "^Matrix, .*"), let knopf = warte("^(Herunterladen|Download)$", 6) {
            druecken(knopf)
            Thread.sleep(forTimeInterval: 2)
            foto("download-qualitaet")
            blattKnopf("^(Abbrechen|Cancel)$")
            nachUnten()
            foto("film-matrix-unten")
            zurueck()
        }
        nachOben(4)
        for _ in 0..<5 where warte("^Das Leben der Anderen.*", 2) == nil { nachUnten() }
        if schritt("film-download", "^Das Leben der Anderen.*"), let knopf = warte("^(Herunterladen|Download)$", 6) {
            druecken(knopf)
            Thread.sleep(forTimeInterval: 6)
            foto("download-fertig")
            zurueck()
        }
        if bereich("serien", "^(Serien|Shows|TV Shows)$"), schritt("serie", "^Dark(,.*)?$") {
            nachUnten()
            if schritt("staffel-frage", "^(Staffel herunterladen|Download Season)$") {
                blattKnopf("^(Herunterladen|Download)$")
                Thread.sleep(forTimeInterval: 12)
                foto("staffel-geladen")
            }
        }
        _ = bereich("downloads", "^Downloads$")
    }

    func playerMac() {
        guard bereich("startseite-player", "^(Startseite|Home)$"),
              schritt("player", weiterKarte, warten: 8) else { return }
        fenster.coordinate(withNormalizedOffset: CGVector(dx: 0.4, dy: 0.3)).hover()
        fenster.coordinate(withNormalizedOffset: CGVector(dx: 0.45, dy: 0.35)).hover()
        foto("player-steuerung")
        app.typeKey(.space, modifierFlags: [])
        Thread.sleep(forTimeInterval: 1)
        fenster.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.3)).hover()
        foto("player-pause")
    }

    /// Die Verwaltung am Mac, jede Unterseite einmal.
    func testVerwaltung() {
        geraet = "mac-verwaltung"
        starten()
        let start = aufStartseiteWarten()
        Thread.sleep(forTimeInterval: 3)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        verwaltungAnsehen(verwaltungsSeiten)
        berichtAnhaengen()
    }

    /// Der Mac in „Hell": Startseite, Raster, Titelseiten, was in der
    /// Seitenleiste steht, und ein Teil der Verwaltung.
    func testHellMac() {
        geraet = "mac-hell"
        app.launchArguments += ["-bobine.darstellung", "hell"]
        starten()
        let start = aufStartseiteWarten()
        Thread.sleep(forTimeInterval: 4)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        nachUnten()
        foto("startseite-unten")
        nachOben(2)
        if bereich("filme", "^(Filme|Movies)$"), schritt("film", "^Inception.*") {
            nachUnten()
            foto("film-unten")
            zurueck()
        }
        if bereich("serien", "^(Serien|Shows|TV Shows)$"), schritt("serie", "^Breaking Bad.*") {
            nachUnten()
            foto("serie-folgen")
            zurueck()
        }
        for (name, muster) in [
            ("suche", "^(Suchen|Suche|Search)$"),
            ("merkliste", "^(Merkliste|Watchlist)$"),
            ("favoriten", "^(Favoriten|Favorites|Favourites)$"),
            ("filmreihen", "^(Filmreihen|Franchises|Collections)$"),
            ("listen", "^(Listen|Lists|Playlists)$"),
            ("neuigkeiten", "^(Neuigkeiten|News|What.s New)(,.*)?$"),
            ("wuensche", "^(Wünsche|Requests)$"),
            ("downloads", "^Downloads$"),
            ("profil", "^Admin$"),
        ] {
            _ = bereich(name, muster)
        }
        if schritt("einstellungen-darstellung", "^(Darstellung|Appearance), .*") { zurueck() }
        verwaltungAnsehen(verwaltungsSeiten.filter {
            ["bibliotheken", "wuensche", "konten", "server", "updates"].contains($0.0)
        })
        berichtAnhaengen()
    }
    #endif

    #if os(iOS)
    /// Der Player für sich, in einem frischen Start. Läuft vor dem Rundgang
    /// (XCTest ordnet nach Namen): Am iPad verschob ein Wischen im Rundgang
    /// zuweilen das ganze Fenster (Fenster-Modus von iPadOS 26), danach
    /// trafen Tipps daneben — mit dem Player hatte das nichts zu tun.
    func testPlayer() {
        geraet = telefon ? "iphone-player" : "ipad-player"
        if !telefon { XCUIDevice.shared.orientation = .landscapeLeft }
        starten()
        let start = aufStartseiteWarten()
        Thread.sleep(forTimeInterval: 4)
        foto("start", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        // „Weiterschauen" spielt beim Tipp gleich ab. Steht Interstellar dort
        // nicht mehr (am iPad nach dem Lauf am iPhone, derselbe Server),
        // über die Suche.
        // Nur die Karte aus „Weiterschauen" („Interstellar, Weiter bei 1:10
        // ansehen"). Das frühere Muster „Interstellar, .*" traf auch eine
        // gewöhnliche Posterkarte weiter unten, ausserhalb des Bildschirms —
        // der Tipp ging daneben, eine Titelseite ging auf, und alle Schritte
        // am Player scheiterten („Pause wirkt nicht"), obwohl er ging.
        var offen = false
        if warte(weiterInterstellar, 5) != nil {
            offen = schritt("wiedergabe", weiterInterstellar, warten: 8)
        } else if suchen("Interstellar"), schritt("film-interstellar", "^Interstellar.*") {
            offen = schritt("wiedergabe", abspielenMuster, warten: 8)
        }
        if offen {
            // Erst prüfen, dass wirklich der Player offen ist.
            steuerungZeigen()
            let da = steuerungDa
            XCTAssertTrue(da, "nach dem Tipp ist kein Player offen")
            if da { playerRundgang() } else { foto("wiedergabe-kein-player", "kein Player offen", ok: false) }
        }
        // Untertitel und Ton: Der Pate hat zwei Tonspuren und Untertitel.
        if suchen("Der Pate"), schritt("film-der-pate", "^Der Pate.*") {
            if schritt("spuren-wiedergabe", abspielenMuster, warten: 6) {
                spurenRundgang()
            }
        }
        // Eine Folge: Titel „S1 F1 · …", Serie darunter, Folgen.
        // Über die Suche — im Raster der Serien lag Dark am iPad ausserhalb.
        if suchen("Dark"), schritt("serie-dark", "^Dark(,.*)?$") {
            if schritt("folge-wiedergabe", abspielenMuster, warten: 6) {
                folgeRundgang()
            }
        }
        berichtAnhaengen()
    }
    #endif

    #if os(iOS)
    // MARK: - Startseite, Suche, Ich, Wünsche, Downloads, Verwaltung

    let ichMuster = "^(Ich|Me)$"

    func drehen(_ lage: UIDeviceOrientation) {
        XCUIDevice.shared.orientation = lage
        Thread.sleep(forTimeInterval: 3)
    }

    /// Den Inhalt mit dem Finger ziehen, in Anteilen der Höhe — ohne Schwung,
    /// und nicht vom Rand aus wie `swipeUp`, das quer die Leiste unten traf.
    func ziehen(von: CGFloat, nach: CGFloat) {
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: von))
            .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: nach)))
        Thread.sleep(forTimeInterval: 1.5)
    }

    func anfang() {
        let start = aufStartseiteWarten()
        Thread.sleep(forTimeInterval: 5)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        XCTAssertNotNil(start, "keine Startseite nach der Anmeldung")
    }

    /// Text ins Suchfeld; mit „\n" wird gesucht.
    func eintippen(_ text: String) {
        let feld = flaeche.searchFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else { XCTFail("kein Suchfeld"); return }
        feld.tap()
        feld.typeText(text)
        Thread.sleep(forTimeInterval: 2.5)
    }

    /// Die Tastatur schliessen, ohne die Suche abzuschicken: ein kurzes
    /// Ziehen im Inhalt (die Seite schliesst sie beim Scrollen). In iOS 26
    /// lag sie über den Treffern, und der Tipp auf einen Treffer dahinter
    /// ging ins Leere — das Bild „geöffnet" zeigte dann weiter die Suche.
    func tastaturWeg() {
        let tasten = app.keyboards.firstMatch
        guard tasten.exists else { return }
        let oben = max(0.2, min(0.45, tasten.frame.minY / max(1, app.frame.height) - 0.1))
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: oben))
            .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: oben - 0.08)))
        Thread.sleep(forTimeInterval: 1.2)
    }

    func suchfeldLeeren() {
        let leeren = flaeche.searchFields.firstMatch.buttons.firstMatch
        if leeren.exists { leeren.tap() }
        Thread.sleep(forTimeInterval: 1)
    }

    /// Der Gang durch alles, was zusammen neu gestaltet wurde (v0.1.71). Jede
    /// Seite wird an ihrem Titel erkannt; was nicht stimmt, ist ein Fehler.
    func testDesign() {
        // Der Ordner für die Fotos nennt das Gerät (simulator.yml): „iphone",
        // „iphone-klein", „ipad".
        let ordner = ProcessInfo.processInfo.environment["SIM_FOTOS"] ?? ""
        geraet = (ordner.isEmpty ? (telefon ? "iphone" : "ipad") : (ordner as NSString).lastPathComponent) + "-design"
        drehen(telefon ? .portrait : .landscapeLeft)
        starten()
        anfang()

        // Startseite: gescrollt, im Querformat, und die Knöpfe der Leiste.
        ziehen(von: 0.7, nach: 0.35)
        foto("startseite-gescrollt")
        ziehen(von: 0.35, nach: 0.85)
        drehen(telefon ? .landscapeLeft : .portrait)
        foto(telefon ? "startseite-quer" : "startseite-hochkant")
        ziehen(von: 0.6, nach: 0.15)
        Thread.sleep(forTimeInterval: 1)
        foto(telefon ? "startseite-quer-gescrollt" : "startseite-hochkant-gescrollt")
        // Nicht `swipeDown`: Quer begann es so weit oben, dass die
        // Mitteilungszentrale aufging.
        ziehen(von: 0.35, nach: 0.85)
        drehen(telefon ? .portrait : .landscapeLeft)
        // Am iPad ist die erste Leiste die der Seitenleiste.
        // Gesucht wird darum über das Symbol, nicht über den Namen.
        let leiste: XCUIElement? = telefon ? app.navigationBars.firstMatch : nil
        if seite("start-downloads", telefon ? "^Downloads$" : "^arrow\\.down\\.circle$", ziel: "^Downloads$", in: leiste) { zurueck() }
        if seite("start-neuigkeiten", telefon ? "^(Neuigkeiten|News)(,.*)?$" : "^bell$", ziel: "^(Neuigkeiten|News|What.s New)$",
                 in: leiste) { zurueck() }

        suchgang()
        if telefon {
            _ = bereich("ich", ichMuster)
            nachUnten()
            foto("ich-mitte")
            nachUnten(2)
            foto("ich-unten")
            nachOben(4)
        }
        wunschgang()
        downloadgang()
        if telefon { verwaltungsgang() }
        uebrigeSeiten()
        berichtAnhaengen()
    }

    func suchgang() {
        guard bereich("suche-leer", "^(Suchen|Suche|Search)$") else { return }
        // Ein geöffneter Treffer zählt …
        eintippen("Dark")
        // Auf den Treffer warten — sonst zeigt das Bild nur das Laderad.
        let treffer = warte("^Dark(,.*)?$", 15)
        foto("suche-treffer", treffer == nil ? "kein Treffer für Dark" : "", ok: treffer != nil)
        tastaturWeg()
        if seite("suche-geoeffnet", "^Dark(,.*)?$", ziel: "^Dark$") { zurueck() }
        suchfeldLeeren()
        // … und die Eingabetaste; blosses Tippen nicht.
        eintippen("Matrix\n")
        suchfeldLeeren()
        eintippen("Verworfen")
        suchfeldLeeren()
        if app.buttons["Abbrechen"].exists { app.buttons["Abbrechen"].tap() }
        Thread.sleep(forTimeInterval: 1)
        tastaturWeg()
        erwarte("suche-verlauf", "^(Matrix)$")
        XCTAssertNotNil(element("^Dark$"), "der geöffnete Treffer fehlt im Verlauf")
        XCTAssertNil(element("^Verworfen$"), "blosses Tippen zählt als Suche")
        nachUnten()
        foto("suche-empfohlen")
        nachOben(2)
        // Einen Eintrag entfernen, dann alle.
        if let x = warte("^Matrix (aus dem Verlauf entfernen|.*history.*)$", 3) { druecken(x) }
        erwarte("suche-eintrag-weg", "^Matrix$", da: false)
        if let alle = warte("^(Verlauf löschen|Delete History|Clear History)$", 3) { druecken(alle) }
        erwarte("suche-verlauf-weg", "^(Zuletzt gesucht|Recent Searches)$", da: false)
    }

    /// Ein Wunsch von Anfang bis Ende: tippen, Vorschlag, wünschen, unter
    /// „Meine Wünsche" finden, löschen. Getippt wird mitten auf die Zeile —
    /// dort, wo früher nichts geschah.
    func wunschgang() {
        guard seite("wuensche", "^(Wünsche|Requests)(,.*)?$", ziel: "^(Wünsche|Requests)$") else { return }
        let feld = flaeche.textFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else { XCTFail("kein Eingabefeld"); return }
        feld.tap()
        feld.typeText("Dune")
        Thread.sleep(forTimeInterval: 3)
        foto("wuensche-vorschlaege")
        let vorschlag = "^Dune, 2021.*"
        guard let zeile = warte(vorschlag, 6) else {
            foto("wuensche-gewuenscht", "kein Vorschlag", ok: false)
            XCTFail("kein Vorschlag zu Dune")
            return
        }
        app.coordinate(withNormalizedOffset: .zero)
            .withOffset(CGVector(dx: zeile.frame.minX + zeile.frame.width * 0.72, dy: zeile.frame.midY)).tap()
        erwarte("wuensche-gewuenscht", ".*(Gewünscht|Requested|Wunsch an den Besitzer|Request sent).*", 6)
        Thread.sleep(forTimeInterval: 3)
        guard erwarte("wuensche-meine", "^Dune, 2021.*(offen|open)$") else { return }
        nachUnten()
        foto("wuensche-von-allen")
        // Eine Serie mit 23 einzelnen Folgen: eine Zeile.
        if seite("wuensche-gruppe", "^Küstenlinie, .*S1: 4–24.*", ziel: "^Küstenlinie$") { zurueck() }
        nachOben(3)
        guard seite("wuensche-einer", "^Dune, 2021.*(offen|open)$", ziel: "^Dune$") else { return }
        if let weg = warte("^(Dune löschen|Delete Dune)$", 4) { druecken(weg) }
        Thread.sleep(forTimeInterval: 1)
        foto("wuensche-loeschen-frage")
        if let ja = warte("^(Löschen|Delete)$", 4) { druecken(ja) }
        _ = seiteOffen("^(Wünsche|Requests)$")
        erwarte("wuensche-geloescht", "^Dune, 2021.*(offen|open)$", da: false)
        if telefon { zurueck() }
    }

    /// Der Knopf rechts oben im Blatt („Herunterladen").
    @discardableResult
    func blattLos() -> Bool {
        let los = app.navigationBars.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Herunterladen|Download)$")).firstMatch
        guard los.waitForExistence(timeout: 4) else { return false }
        los.tap()
        return true
    }

    /// Matrix liegt in 1080p mit hoher Bitrate da: Der Server bietet kleinere
    /// Stufen an. Nur ansehen, dann abbrechen.
    func qualitaetsgang() {
        guard suchen("Matrix"), seite("film-qualitaeten", "^Matrix, .*", ziel: "^Matrix$"),
              let knopf = warte("^(Herunterladen|Download)$", 6) else { return }
        druecken(knopf)
        erwarte("download-qualitaet", "^720p.*", 8)
        if let kleiner = warte("^720p.*", 2) {
            druecken(kleiner)
            Thread.sleep(forTimeInterval: 1)
            foto("download-qualitaet-wann")
        } else if let geladen = warte("^(Heruntergeladen|Downloaded).*", 20) {
            // Ohne FFmpeg gibt es nur das Original, und es lädt sofort: wieder weg.
            druecken(geladen)
            if let weg = warte("^(Download löschen|Delete Download)$", 4) { druecken(weg) }
        }
        if let ab = warte("^(Abbrechen|Cancel)$", 3) { druecken(ab) }
        Thread.sleep(forTimeInterval: 1)
        // Das Suchfeld bleibt gefüllt: Beim Leeren käme die Tastatur zurück
        // und läge in iOS 26 über den Reitern.
        zurueck()
    }

    /// Herunterladen: Knopf auf der Titelseite, Fortschritt, die Liste,
    /// abspielen vom Gerät, löschen. Und die Frage bei einer ganzen Staffel.
    func downloadgang() {
        qualitaetsgang()
        guard bereich("filme-downloads", "^(Filme|Movies)$") else { return }
        // Das Raster lädt seine Zeilen erst beim Scrollen.
        for _ in 0..<5 where warte("^Das Leben der Anderen.*", 2) == nil { ziehen(von: 0.7, nach: 0.35) }
        guard seite("download-knopf", "^Das Leben der Anderen.*", ziel: "^Das Leben der Anderen$") else { return }
        guard let knopf = warte("^(Herunterladen|Download)$", 6) else {
            foto("download-gewaehlt", "kein Download-Knopf", ok: false)
            XCTFail("kein Download-Knopf auf der Titelseite")
            return
        }
        druecken(knopf)
        Thread.sleep(forTimeInterval: 2)
        // Mehrere Stufen: das Original nehmen.
        if let original = warte("^Original.*", 2) {
            druecken(original)
            let los = app.navigationBars.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Herunterladen|Download)$"))
            if los.firstMatch.exists { los.firstMatch.tap() }
        }
        erwarte("download-fertig", "^(Heruntergeladen|Downloaded).*", 40)
        zurueck()
        if telefon {
            _ = bereich("ich-mit-download", ichMuster)
            seite("downloads", "^Downloads(,.*)?$", ziel: "^Downloads$")
        } else {
            seite("downloads", "^Downloads$", ziel: "^Downloads$")
        }
        if let film = warte("^Das Leben der Anderen.*", 4) {
            druecken(film)
            Thread.sleep(forTimeInterval: 8)
            foto("downloads-spielt")
            playerSchliessen()
        }
        if let weg = warte("^(Das Leben der Anderen löschen|Delete Das Leben der Anderen)$", 4) { druecken(weg) }
        Thread.sleep(forTimeInterval: 1)
        if let ja = warte("^(Löschen|Delete)$", 3) { druecken(ja) }
        erwarte("downloads-leer", "^(Noch nichts geladen|Nothing Downloaded.*|No Downloads.*)$")
        if telefon { zurueck() }
        guard bereich("serien-downloads", "^(Serien|Shows|TV Shows)$"),
              seite("serie", "^Dark(,.*)?$", ziel: "^Dark$") else { return }
        nachUnten()
        let folge = warte("^(Herunterladen|Download).*(Geheimnisse|Lügen|Secrets|Lies).*|.*(Geheimnisse|Lügen).*(herunterladen|download).*", 4)
        foto("serie-folgen-downloads", folge == nil ? "kein Download-Knopf an der Folge" : "", ok: folge != nil)
        XCTAssertNotNil(folge, "kein Download-Knopf an der Folge")
        // Eine einzelne Folge wirklich laden — bis der Knopf „geladen" zeigt.
        if let folge {
            druecken(folge)
            if let original = warte("^Original.*", 2) {
                druecken(original)
                let los = app.navigationBars.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Herunterladen|Download)$"))
                if los.firstMatch.exists { los.firstMatch.tap() }
            }
            erwarte("folge-geladen", "^(Heruntergeladen|Downloaded).*", 40)
        }
        // Dann die ganze Staffel: die Frage mit Anzahl und Grösse, und ja.
        if let staffel = warte("^(Staffel herunterladen|Download Season)$", 4) {
            druecken(staffel)
            if erwarte("staffel-frage", ".*\\d (Folgen|episodes) · .*", 10), blattLos() {
                erwarte("staffel-geladen", "^(Staffel geladen|Season downloaded)$", 60)
            }
        } else {
            foto("staffel-frage", "kein Knopf für die Staffel", ok: false)
            XCTFail("kein Knopf „Staffel herunterladen“")
        }
        zurueck()
        // In der Liste: alle Folgen fertig auf dem Gerät. Danach wieder weg,
        // damit der nächste Lauf leer beginnt.
        if telefon {
            _ = bereich("ich-mit-staffel", ichMuster)
            seite("downloads-staffel", "^Downloads(,.*)?$", ziel: "^Downloads$")
        } else {
            seite("downloads-staffel", "^Downloads$", ziel: "^Downloads$")
        }
        erwarte("downloads-staffel-fertig", "^(Wird geladen|Downloading)$", da: false, 90)
        let folgeLoeschen = "^(.+ · .+ löschen|Delete .+ · .+)$"
        for _ in 0..<6 {
            guard let weg = warte(folgeLoeschen, 3) else { break }
            druecken(weg)
            Thread.sleep(forTimeInterval: 1)
            if let ja = warte("^(Löschen|Delete)$", 3) { druecken(ja) }
            Thread.sleep(forTimeInterval: 1.5)
        }
        erwarte("downloads-staffel-weg", "^(Noch nichts geladen|Nothing Downloaded.*|No Downloads.*)$")
        if telefon { zurueck() }
    }

    /// Was unter „Ich" (iPhone) bzw. in der Seitenleiste (iPad) noch steht
    /// und sonst kein Rundgang ansieht: Merkliste, Favoriten, Filmreihen,
    /// Listen, Neuigkeiten, Downloads, am iPad die Einstellungen.
    func uebrigeSeiten() {
        if telefon {
            _ = bereich("ich-uebrige", ichMuster)
            for (name, muster, ziel) in [
                ("merkliste", "^(Merkliste|Watchlist), (Alle|All)$", "^(Merkliste|Watchlist)$"),
                ("favoriten", "^(Favoriten|Favorites|Favourites), (Alle|All)$", "^(Favoriten|Favorites|Favourites)$"),
                ("zuletzt-gesehen", "^(Zuletzt gesehen|Recently Watched), (Alle|All)$", "^(Gesehen|Watched)$"),
                ("filmreihen", "^(Filmreihen|Franchises|Collections)$", "^(Filmreihen|Franchises|Collections)$"),
                ("listen", "^(Listen|Lists|Playlists)$", "^(Listen|Lists|Playlists)$"),
            ] {
                // Die Reihen stehen weiter unten; fehlt eine (leer), ist das kein Fehler.
                for _ in 0..<4 where warte(muster, 1).map({ !sichtbar($0) }) ?? true { nachUnten() }
                if warte(muster, 2) != nil, seite(name, muster, ziel: ziel) { zurueck() }
                nachOben(4)
            }
        } else {
            for (name, muster, ziel) in [
                ("merkliste", "^(Merkliste|Watchlist)$", "^(Merkliste|Watchlist)$"),
                ("favoriten", "^(Favoriten|Favorites|Favourites)$", "^(Favoriten|Favorites|Favourites)$"),
                ("filmreihen", "^(Filmreihen|Franchises|Collections)$", "^(Filmreihen|Franchises|Collections)$"),
                ("listen", "^(Listen|Lists|Playlists)$", "^(Listen|Lists|Playlists)$"),
                ("neuigkeiten", "^(Neuigkeiten|News|What.s New)(,.*)?$", "^(Neuigkeiten|News|What.s New)$"),
                ("downloads", "^Downloads$", "^Downloads$"),
                ("profil", "^Admin$", "^(Ich|Me)$"),
            ] {
                seite(name, muster, ziel: ziel)
            }
            if schritt("einstellungen-darstellung", "^(Darstellung|Appearance), .*") { zurueck() }
            if schritt("einstellungen-geraete", "^(Geräte|Devices), .*") { zurueck() }
            if schritt("einstellungen-ueber", "^(Über Bobcine|About Bobcine), .*") { zurueck() }
        }
    }

    /// Die kleine Verwaltung: Code, Zustand, prüfen, Protokoll, Wünsche.
    /// `kurz`: nur ansehen — ohne Update, ohne Prüfung, ohne einen Wunsch zu
    /// ändern.
    func verwaltungsgang(kurz: Bool = false) {
        guard bereich("ich-verwaltung", ichMuster) else { return }
        guard let zeile = warte("^(Verwaltung|Admin)(,.*)?$", 6) else {
            foto("verwaltung", "keine Zeile „Verwaltung“", ok: false)
            XCTFail("keine Zeile „Verwaltung“")
            return
        }
        druecken(zeile)
        let feld = flaeche.secureTextFields.firstMatch
        XCTAssertTrue(feld.waitForExistence(timeout: 10), "am Handy muss die Verwaltung nach dem Code fragen")
        foto("verwaltung-code", feld.exists ? "" : "keine Frage nach dem Code", ok: feld.exists)
        if feld.exists {
            feld.tap()
            feld.typeText(testPasswort + "\n")
        }
        erwarte("verwaltung", "^(Installiert|Installed)(,.*)?$", 15)
        XCTAssertTrue(seiteOffen("^(Verwaltung|Admin)$", 3))
        if !kurz { updategang() }
        nachUnten()
        foto("verwaltung-unten")
        if !kurz, let pruefen = warte("^(Mediathek prüfen|Scan library)$", 4) {
            druecken(pruefen)
            Thread.sleep(forTimeInterval: 1)
            foto("verwaltung-prueft")
        }
        if seite("verwaltung-protokoll", "^(Protokoll|Log)$", ziel: "^(Protokoll|Log)$") {
            if let warnungen = warte("^(Warnungen|Warnings)$", 3) { druecken(warnungen); Thread.sleep(forTimeInterval: 2) }
            foto("verwaltung-protokoll-warnungen")
            zurueck()
        }
        if seite("verwaltung-wuensche", "^(Wünsche der Familie|Family Requests)(,.*)?$",
                 ziel: "^(Wünsche der Familie|Family Requests)$") {
            if !kurz, let titel = warte("^Beispielfilm 3,.*", 4) {
                druecken(titel)
                Thread.sleep(forTimeInterval: 1)
                foto("verwaltung-wunsch-menue")
                // Der Eintrag des Menüs, nicht der gleichnamige Reiter oben.
                if warte("^(In Arbeit|In Progress)$", 3) != nil,
                   let ziel = app.buttons.matching(NSPredicate(format: "label MATCHES %@", "^(In Arbeit|In Progress)$"))
                    .allElementsBoundByIndex.filter({ $0.exists }).max(by: { $0.frame.midY < $1.frame.midY }) {
                    app.coordinate(withNormalizedOffset: .zero)
                        .withOffset(CGVector(dx: ziel.frame.midX, dy: ziel.frame.midY)).tap()
                    Thread.sleep(forTimeInterval: 1)
                }
                erwarte("verwaltung-wunsch-geaendert", "^Beispielfilm 3,.*(offen|open).*", da: false)
            }
            zurueck()
        }
        zurueck()
    }

    /// Ein Update vom Handy aus. Die Attrappe (tools/simulator/tmdb_attrappe.py)
    /// meldet eine neuere Fassung ohne Dateien: Es geht also bis zur Meldung
    /// des Servers, dass es nicht klappte — der Testserver bleibt, wie er ist.
    func updategang() {
        guard let suchen = warte("^(Nach Updates suchen|Check for Updates)$", 5) else { return }
        druecken(suchen)
        guard erwarte("verwaltung-update-da", "^(Jetzt aktualisieren|Update Now)$", 30),
              let los = warte("^(Jetzt aktualisieren|Update Now)$", 3) else { return }
        druecken(los)
        erwarte("verwaltung-update-frage", "^(Bobcine wird aktualisiert|Bobcine will update).*")
        let gleiche = app.buttons.matching(NSPredicate(format: "label == %@", los.label))
        // Zwei Knöpfe heissen so; der in der Liste liegt jetzt dahinter.
        guard let ja = gleiche.allElementsBoundByIndex.first(where: { $0.isHittable }) else {
            XCTFail("kein Knopf „Jetzt aktualisieren“ in der Rückfrage")
            return
        }
        ja.tap()
        Thread.sleep(forTimeInterval: 1)
        foto("verwaltung-update-laeuft")
        erwarte("verwaltung-update-gescheitert", "^(Das Update läuft|Updating)\\..*", da: false, 60)
    }

    /// Downloads ohne Server, in zwei Aufrufen (simulator.yml): „laden" holt
    /// einen Film aufs Gerät; danach hält der Ablauf den Server an, und
    /// „ohne" öffnet die App noch einmal.
    func testOhneServer() throws {
        let teil = ProcessInfo.processInfo.environment["OHNE_SERVER"] ?? ""
        try XCTSkipIf(teil.isEmpty, "nur im eigenen Schritt von simulator.yml")
        geraet = (telefon ? "iphone-klein" : "ipad") + "-ohne-server-" + teil
        // Hochkant klappt das iPad seine Seitenleiste ein.
        XCUIDevice.shared.orientation = telefon ? .portrait : .landscapeLeft
        starten(wieSonst: teil == "ohne")
        if teil == "laden" {
            anfang()
            guard suchen("Zurück in die Zukunft"),
                  seite("film", "^Zurück in die Zukunft.*", ziel: "^Zurück in die Zukunft$"),
                  let knopf = warte("^(Herunterladen|Download)$", 6) else { XCTFail("kein Download-Knopf"); return }
            druecken(knopf)
            if let original = warte("^Original.*", 2) { druecken(original) }
            erwarte("geladen", "^(Heruntergeladen|Downloaded).*", 40)
        } else {
            guard erwarte("start", "^(Zu den Downloads|Go to Downloads|Downloads ansehen|View Downloads)$", 90),
                  seite("downloads", "^(Zu den Downloads|Go to Downloads|Downloads ansehen|View Downloads)$", ziel: "^Downloads$"),
                  let film = warte("^Zurück in die Zukunft.*", 6) else { XCTFail("kein Weg zu den Downloads"); return }
            druecken(film)
            Thread.sleep(forTimeInterval: 8)
            foto("spielt")
            playerSchliessen()
            foto("danach")
        }
        berichtAnhaengen()
    }

    /// MKV-Dateien mitnehmen: iPhone und iPad spielen sie nicht selbst, der
    /// Server packt sie vorher um. Zwei Durchgänge wie `testOhneServer`:
    /// „laden" holt einen Film, eine Folge und den Rest der Staffel (darin
    /// eine Folge in HEVC mit Dolby Digital), „ohne" spielt alle drei, nachdem
    /// der Server angehalten ist.
    func testMKVOhneServer() throws {
        let teil = ProcessInfo.processInfo.environment["OHNE_SERVER"] ?? ""
        try XCTSkipIf(teil.isEmpty, "nur im eigenen Schritt von simulator.yml")
        geraet = (telefon ? "iphone-klein" : "ipad") + "-mkv-" + teil
        // Hochkant klappt das iPad seine Seitenleiste ein.
        XCUIDevice.shared.orientation = telefon ? .portrait : .landscapeLeft
        starten(wieSonst: teil == "ohne")
        if teil == "laden" { mkvLaden() } else { mkvSpielen() }
        berichtAnhaengen()
    }

    func mkvLaden() {
        anfang()
        guard suchen("Interstellar"), seite("film", "^Interstellar.*", ziel: "^Interstellar$"),
              let knopf = warte("^(Herunterladen|Download)$", 6) else { XCTFail("kein Download-Knopf"); return }
        druecken(knopf)
        originalNehmen("film-qualitaet")
        erwarte("film-geladen", "^(Heruntergeladen|Downloaded).*", 60)

        // Die Serie öffnet bei Staffel 2 (S2 F1 ist angefangen).
        guard suchen("Breaking Bad"), seite("serie", "^Breaking Bad(,.*)?$", ziel: "^Breaking Bad$") else { return }
        let folge = "^(Sieben Dreissig Sieben herunterladen|Download Sieben Dreissig Sieben)$"
        for _ in 0..<4 where warte(folge, 2).map({ !sichtbar($0) }) ?? true { nachUnten() }
        guard let eine = warte(folge, 4) else {
            foto("folge", "kein Download-Knopf an der Folge", ok: false)
            XCTFail("kein Download-Knopf an der Folge")
            return
        }
        druecken(eine)
        originalNehmen("folge-qualitaet")
        erwarte("folge-geladen", "^(Heruntergeladen|Downloaded).*", 60)

        guard let staffel = warte("^(Staffel herunterladen|Download Season)$", 4) else {
            foto("staffel", "kein Knopf für die Staffel", ok: false)
            XCTFail("kein Knopf „Staffel herunterladen“")
            return
        }
        druecken(staffel)
        // Die eine Folge ist schon da: Es fehlt noch eine.
        erwarte("staffel-frage", ".*1 (Folgen?|episodes?) · .*", 15)
        guard blattLos() else { XCTFail("keine Rückfrage zur Staffel"); return }
        Thread.sleep(forTimeInterval: 3)
        foto("staffel-laedt")
        if telefon { _ = bereich("ich", ichMuster) }
        guard seite("downloads", "^Downloads(,.*)?$", ziel: "^Downloads$") else { return }
        for titel in ["Interstellar", "Sieben Dreissig Sieben", "Grilled"] {
            // Erst fertig heisst der Knopf rechts „löschen", vorher „abbrechen".
            erwarte("fertig-" + titel.lowercased().replacingOccurrences(of: " ", with: "-"),
                    "^(.*\(titel) löschen|Delete .*\(titel))$", 90)
        }
        // Die App fragt alle fünf Sekunden nach und räumt Geladenes beim
        // Server weg — das prüft danach der Schritt in simulator.yml.
        Thread.sleep(forTimeInterval: 12)
        XCTAssertNil(element("^(Hat nicht geklappt|Did.*Work)$"), "ein Download ist gescheitert")
    }

    /// Die Wahl der Qualität: Es muss ein „Original" geben, obwohl die Datei
    /// eine MKV ist — und es ist schon gewählt.
    func originalNehmen(_ name: String) {
        erwarte(name, "^Original.*", 10)
        let los = app.navigationBars.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Herunterladen|Download)$")).firstMatch
        XCTAssertTrue(los.exists, "\(name): kein Knopf zum Herunterladen")
        if los.exists { los.tap() }
        Thread.sleep(forTimeInterval: 1)
    }

    func mkvSpielen() {
        guard erwarte("start", "^(Zu den Downloads|Go to Downloads|Downloads ansehen|View Downloads)$", 90),
              seite("downloads", "^(Zu den Downloads|Go to Downloads|Downloads ansehen|View Downloads)$", ziel: "^Downloads$") else { return }
        for titel in ["Interstellar", "Sieben Dreissig Sieben", "Grilled"] {
            let name = titel.lowercased().replacingOccurrences(of: " ", with: "-")
            guard let zeile = warte("^(?!.*(löschen|Delete)).*\(titel).*", 6) else {
                foto(name, "nicht in der Liste", ok: false)
                XCTFail("\(titel) fehlt in der Liste")
                continue
            }
            druecken(zeile)
            Thread.sleep(forTimeInterval: 2)
            // Der richtige Titel muss oben im Player stehen — sonst zeigte ein
            // Player, der noch vom vorigen Titel offen ist, dasselbe Bild.
            let da = steuerungAbwarten() && element("^(.* · )?\(titel)$") != nil
            // Die Stelle gleich ablesen, vor dem Foto: Danach ist die
            // Steuerung oft schon wieder weg. Die Folgen dauern nur 30 s.
            let vorher = da ? stelle() : nil
            foto(name + "-spielt", da ? "" : "kein Player mit \(titel) offen", ok: da)
            XCTAssertTrue(da, "\(titel): kein Player offen")
            // Die Filme dauern höchstens 2:30, in den Metadaten stehen zwei
            // Stunden: Die Restzeit muss aus der Datei kommen.
            XCTAssertNil(element("^−\\d+:\\d\\d:\\d\\d$"), "\(titel): Restzeit aus den Metadaten")
            // Läuft er wirklich? Die Zeitleiste muss weiterrücken.
            let nachher = steuerungAbwarten() ? stelle() : nil
            let laeuft = vorher != nil && nachher != nil && vorher != nachher
            foto(name + "-spielt-weiter", "\(vorher ?? "–") → \(nachher ?? "–")", ok: laeuft)
            XCTAssertTrue(laeuft, "\(titel): steht bei \(vorher ?? "–")")
            _ = steuerungAbwarten()
            playerSchliessen()
            erwarte(name + "-zu", "^(Auf diesem Gerät|On This Device)$")
        }
    }

    /// Wo der Player steht, wie die Zeitleiste es vorliest („0:11").
    func stelle() -> String? {
        // Beim ersten Titel kommt die Zeitleiste erst, wenn die Länge bekannt
        // ist — auf einem ausgelasteten Rechner nach Sekunden.
        for _ in 0..<3 {
            guard steuerungAbwarten() else { return nil }
            let leiste = kennung("zeitleiste")
            if leiste.waitForExistence(timeout: 3), let wo = (try? leiste.snapshot())?.value as? String, !wo.isEmpty { return wo }
        }
        return nil
    }

    /// Wie `steuerungZeigen`, aber mit mehr Geduld: Auf einem ausgelasteten
    /// Rechner erscheint die Steuerung erst nach Sekunden, und ein zweiter
    /// Tipp blendete sie gleich wieder aus.
    func steuerungAbwarten() -> Bool {
        for _ in 0..<3 {
            if steuerungDa { return true }
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.3)).tap()
            if kennung("player-schliessen").waitForExistence(timeout: 8) { return true }
        }
        return false
    }

    /// Hell statt dunkel — dieselben Seiten, nur angesehen.
    func testHell() {
        geraet = telefon ? "iphone-hell" : "ipad-hell"
        app.launchArguments += ["-bobine.darstellung", "hell"]
        drehen(telefon ? .portrait : .landscapeLeft)
        starten()
        anfang()
        app.swipeUp(velocity: .slow)
        Thread.sleep(forTimeInterval: 1)
        foto("startseite-gescrollt")
        nachOben(2)
        _ = bereich("suche", "^(Suchen|Suche|Search)$")
        if telefon { _ = bereich("ich", ichMuster) }
        if seite("wuensche", "^(Wünsche|Requests)(,.*)?$", ziel: "^(Wünsche|Requests)$"), telefon { zurueck() }
        // Drehen und zurück: Das Raster muss wieder schmal werden.
        if bereich("filme", "^(Filme|Movies)$") {
            drehen(telefon ? .landscapeLeft : .portrait)
            foto(telefon ? "filme-quer" : "filme-hochkant")
            drehen(telefon ? .portrait : .landscapeLeft)
            foto("filme-zurueckgedreht")
        }
        if schritt("film", "^Interstellar.*") {
            nachUnten()
            foto("film-unten")
            zurueck()
        }
        if bereich("serien", "^(Serien|Shows|TV Shows)$"), schritt("serie", "^Dark(,.*)?$") {
            nachUnten()
            foto("serie-folgen")
            zurueck()
        }
        uebrigeSeiten()
        if telefon {
            // Downloads (leer), Einstellungen und die kleine Verwaltung.
            _ = bereich("ich-unten", ichMuster)
            if seite("downloads", "^Downloads(,.*)?$", ziel: "^Downloads$") { zurueck() }
            nachUnten(2)
            foto("ich-ganz-unten")
            if seite("einstellungen", einstellungenMuster, ziel: "^(Einstellungen|Settings)$") {
                if seite("einstellungen-wiedergabe", "^(Wiedergabe|Playback), .*", ziel: "^(Wiedergabe|Playback)$") { zurueck() }
                if seite("einstellungen-profil", "^(Profil|Profile), .*", ziel: "^(Profil|Profile)$") { zurueck() }
                zurueck()
            }
            verwaltungsgang(kurz: true)
        }
        berichtAnhaengen()
    }

    /// Ein Profil ohne Download-Recht und ohne Verwaltung („Nina",
    /// tools/simulator/einrichten.py): Der Download-Knopf ist blass, der
    /// Grund steht darunter und erscheint beim Tippen; unter „Ich" fehlt die
    /// Verwaltung. Läuft als Letztes (XCTest ordnet nach Namen) und meldet
    /// sich am Ende ab — der nächste Start meldet wieder den Besitzer an.
    func testZweitesProfil() {
        geraet = (telefon ? "iphone" : "ipad") + "-nina"
        drehen(telefon ? .portrait : .landscapeLeft)
        starten(erststart: true)
        guard let nina = warte("^Nina.*", 45) else {
            foto("profilwahl", "kein Profil Nina", ok: false)
            XCTFail("kein Profil Nina in der Profilwahl")
            berichtAnhaengen()
            return
        }
        foto("profilwahl")
        druecken(nina)
        anfang()
        if telefon {
            _ = bereich("ich", ichMuster)
            nachUnten(2)
            let verwaltung = element("^(Verwaltung|Admin)(,.*)?$")
            foto("ich-unten", verwaltung == nil ? "" : "Verwaltung trotz fehlendem Recht", ok: verwaltung == nil)
            XCTAssertNil(verwaltung, "Nina darf nichts verwalten, sieht aber die Zeile")
            nachOben(3)
        }
        if bereich("filme", "^(Filme|Movies)$"), seite("film", "^Inception.*", ziel: "^Inception$") {
            let grund = "^(Für dieses Profil sind Downloads nicht freigegeben|Downloads aren.t allowed for this profile)\\.$"
            erwarte("download-gesperrt", grund, 8)
            if let knopf = warte("^(Herunterladen|Download)$", 6) {
                druecken(knopf)
                erwarte("download-gesperrt-meldung", ".*(nicht erlaubt|not allowed|isn.t allowed).*", 6)
                if let ok = warte("^OK$", 2) { druecken(ok) }
                Thread.sleep(forTimeInterval: 1)
            } else {
                foto("download-gesperrt-meldung", "kein Download-Knopf", ok: false)
                XCTFail("der Download-Knopf fehlt — er soll blass da sein, nicht weg")
            }
            zurueck()
        }
        if bereich("serien", "^(Serien|Shows|TV Shows)$"), seite("serie", "^Dark(,.*)?$", ziel: "^Dark$") {
            nachUnten()
            foto("serie-gesperrt")
            zurueck()
        }
        // Abmelden: zurück zur Profilwahl.
        if telefon {
            _ = bereich("ich-abmelden", ichMuster)
            nachOben(3)
            _ = schritt("abgemeldet", "^(Profil wechseln|Switch Profile)$", warten: 4)
        } else if bereich("profil", "^Nina$") {
            for _ in 0..<5 where warte("^(Profil wechseln|Switch Profile)$", 2) == nil { nachUnten() }
            _ = schritt("abgemeldet", "^(Profil wechseln|Switch Profile)$", warten: 4)
        }
        berichtAnhaengen()
    }
    #endif

    let einstellungenMuster = "^(Einstellungen|Settings)$"

    /// Eine Karte aus „Weiterschauen" — sie heisst „Titel, … ansehen" und
    /// spielt beim Tipp gleich ab. Eine gewöhnliche Posterkarte heisst nur
    /// nach Titel, Jahr und Wertung.
    let weiterKarte = "^(.+, .+ ansehen|Watch .+, .+)$"
    let weiterInterstellar = "^(Interstellar, .+ ansehen|Watch Interstellar, .+)$"

    let abspielenMuster = "^(Weiterschauen|Fortsetzen|Weiter bei.*|Weiter mit.*|Abspielen|Ansehen.*|Nochmal ansehen|Play|Resume.*|Continue.*)$"

    #if os(iOS)
    // MARK: - Player (eigene Steuerung, PlayerSteuerung.swift)

    /// Ein Element der Player-Steuerung über seine Kennung
    /// (accessibilityIdentifier in PlayerSteuerung.swift) — nicht über
    /// Koordinaten: am iPad quer trafen die daneben.
    func kennung(_ k: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: k).firstMatch
    }

    /// Ob die eigene Steuerung gerade zu sehen ist. Ausgeblendet ist sie
    /// ganz weg — dann fehlt der Schliessen-Knopf.
    var steuerungDa: Bool { kennung("player-schliessen").exists }

    /// Ein Tipp ins Bild, falls die Steuerung ausgeblendet ist (oben in der
    /// Mitte: dort liegt kein Knopf) — notfalls ein zweites Mal.
    func steuerungZeigen() {
        for _ in 0..<3 {
            // Erst kurz warten: Auf einem langsamen Rechner erschien die
            // Steuerung nach dem ersten Tipp so spät, dass der zweite sie
            // wieder ausblendete — der Player blieb dann offen.
            if kennung("player-schliessen").waitForExistence(timeout: 1.5) { return }
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.3)).tap()
            if kennung("player-schliessen").waitForExistence(timeout: 5) { return }
        }
    }

    /// Ein offenes Feld schliessen: ein Tipp links ins Bild, neben das Feld.
    func feldSchliessen() {
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.12, dy: 0.45)).tap()
        Thread.sleep(forTimeInterval: 0.8)
    }

    /// Ein Knopf der Steuerung über seine Kennung, danach ein Foto.
    func knopf(_ name: String, kennung k: String) -> Bool {
        steuerungZeigen()
        let e = kennung(k)
        guard e.waitForExistence(timeout: 3) else {
            foto(name, "nicht gefunden: \(k)", ok: false)
            return false
        }
        guard e.exists else {
            foto(name, "verschwunden: \(k)", ok: false)
            return false
        }
        mittig(e)
        Thread.sleep(forTimeInterval: 1.5)
        foto(name)
        return true
    }

    /// In die Mitte tippen. `tap()` will auf dem iPad erst hinscrollen, und
    /// über dem Film scheitert das („kAXErrorCannotComplete").
    func mittig(_ e: XCUIElement) {
        e.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
    }

    /// Ob der Knopf in der Mitte gerade „Abspielen" heisst, also angehalten ist.
    var angehalten: Bool {
        // Nur über die Abfrage, nie über ein Element, das es nicht mehr
        // gibt — das wäre ein Testfehler mit Anhang, dessen Name den
        // Artefakt-Upload bricht.
        let p = NSPredicate(format: "identifier == 'player-abspielen' AND label MATCHES %@", "^(Abspielen|Play)$")
        return app.buttons.matching(p).firstMatch.exists
    }

    /// Abspielen (true) oder anhalten (false) über den Knopf in der Mitte;
    /// gibt zurück, ob der Zustand danach stimmt.
    @discardableResult
    func abspielen(_ soll: Bool) -> Bool {
        steuerungZeigen()
        let k = kennung("player-abspielen")
        guard k.waitForExistence(timeout: 3) else { return false }
        if angehalten == soll, k.exists { mittig(k) }
        Thread.sleep(forTimeInterval: 1.2)
        steuerungZeigen()
        return angehalten != soll
    }

    /// Auf der Zeitleiste an eine Stelle tippen (Anteil 0…1).
    func springeAuf(_ anteil: CGFloat) {
        steuerungZeigen()
        let leiste = kennung("zeitleiste")
        guard leiste.waitForExistence(timeout: 3), leiste.exists else { return }
        leiste.coordinate(withNormalizedOffset: CGVector(dx: anteil, dy: 0.5)).tap()
        Thread.sleep(forTimeInterval: 1.5)
    }

    func playerSchliessen() {
        steuerungZeigen()
        let zu = kennung("player-schliessen")
        if zu.waitForExistence(timeout: 3), zu.exists { mittig(zu) }
        Thread.sleep(forTimeInterval: 3)
    }

    /// Über die Suche zu einem Titel: Suchfeld leeren, Namen eingeben.
    func suchen(_ name: String) -> Bool {
        guard bereich("suche-" + name.lowercased().replacingOccurrences(of: " ", with: "-"),
                      "^(Suchen|Suche|Search)$") else { return false }
        #if os(iOS)
        // „Suchen" merkt sich die Filmseite, die dort zuletzt offen war.
        for _ in 0..<2 where !flaeche.searchFields.firstMatch.waitForExistence(timeout: 2) { zurueck() }
        // Ein Tipp setzt die Schreibmarke mitten in den alten Text.
        suchfeldLeeren()
        #endif
        let feld = flaeche.searchFields.firstMatch.exists ? flaeche.searchFields.firstMatch : flaeche.textFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else { return false }
        druecken(feld)
        let loeschen = String(repeating: XCUIKeyboardKey.delete.rawValue, count: 24)
        feld.typeText(loeschen + name + "\n")
        Thread.sleep(forTimeInterval: 3)
        return true
    }

    func playerRundgang() {
        // An den Anfang und anhalten: Der Stand kommt vom Server, und
        // nach dem Lauf am iPhone lag er kurz vor dem Ende — am iPad lief der
        // Film dann mitten im Rundgang aus, und der Player ging regulär zu
        // (Ende des Titels, kein Tipp).
        // Solange er noch lädt, steht dort ein Rad statt des Knopfs.
        for _ in 0..<20 where !kennung("player-abspielen").exists { Thread.sleep(forTimeInterval: 1) }
        Thread.sleep(forTimeInterval: 2)
        // Erst zurück an den Anfang: Auf einem langsamen Rechner liefe der
        // kurze Film sonst aus, bevor er angehalten ist.
        springeAuf(0.06)
        let pause = abspielen(false)
        foto("wiedergabe-steuerung", pause ? "" : "Pause wirkt nicht", ok: pause && steuerungDa)

        // Weiter, und nach mehr als vier Sekunden ohne Berührung: ausgeblendet.
        let laeuft = abspielen(true)
        // Im Test blendet die Steuerung erst nach 20 s aus
        // (PlayerSteuerung.swift) — jeder Schritt dauert hier Sekunden.
        Thread.sleep(forTimeInterval: 23)
        let weg = !steuerungDa
        foto("wiedergabe-ausgeblendet", weg ? (laeuft ? "" : "Abspielen wirkt nicht") : "Steuerung noch da",
             ok: weg && laeuft)

        // Doppeltipp rechts: 10 s vor, mit kurzer Anzeige — der Player
        // bleibt offen.
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.45)).doubleTap()
        foto("wiedergabe-doppeltipp", vorab: XCUIScreen.main.screenshot())
        Thread.sleep(forTimeInterval: 1.5)
        steuerungZeigen()
        let offen = steuerungDa
        foto("wiedergabe-nach-doppeltipp", offen ? "" : "Player nach Doppeltipp zu", ok: offen)

        // Anhalten: Die Steuerung bleibt dann stehen.
        let angehaltenOk = abspielen(false)
        foto("wiedergabe-pause", angehaltenOk ? "" : "Pause wirkt nicht", ok: angehaltenOk)
        Thread.sleep(forTimeInterval: 22)
        foto("wiedergabe-pause-bleibt", steuerungDa ? "" : "Steuerung trotz Pause weg", ok: steuerungDa)
        if knopf("wiedergabe-tempo", kennung: "player-tempo") { feldSchliessen() }
        if knopf("wiedergabe-qualitaet", kennung: "player-qualitaet") { feldSchliessen() }

        spulen()

        // Im Querformat (am iPad hochkant — es läuft quer).
        let quer = telefon
        XCUIDevice.shared.orientation = quer ? .landscapeLeft : .portrait
        Thread.sleep(forTimeInterval: 2.5)
        steuerungZeigen()
        foto(quer ? "wiedergabe-quer" : "wiedergabe-hochkant")
        if knopf(quer ? "wiedergabe-quer-tempo" : "wiedergabe-hochkant-tempo", kennung: "player-tempo") {
            feldSchliessen()
        }
        abspielen(true)
        Thread.sleep(forTimeInterval: 23)
        foto(quer ? "wiedergabe-quer-ausgeblendet" : "wiedergabe-hochkant-ausgeblendet",
             steuerungDa ? "Steuerung noch da" : "", ok: !steuerungDa)
        XCUIDevice.shared.orientation = quer ? .portrait : .landscapeLeft
        Thread.sleep(forTimeInterval: 2.5)

        playerSchliessen()
        foto("wiedergabe-zu")
    }

    /// Die Zeitleiste ziehen und mitten im Ziehen fotografieren: Die Geste
    /// hält den Test fest, das Bild entsteht darum nebenher.
    func spulen() {
        steuerungZeigen()
        let leiste = app.descendants(matching: .any).matching(identifier: "zeitleiste").firstMatch
        guard leiste.waitForExistence(timeout: 4) else {
            foto("wiedergabe-spulen", "Zeitleiste nicht gefunden", ok: false)
            return
        }
        let start = leiste.coordinate(withNormalizedOffset: CGVector(dx: 0.25, dy: 0.5))
        let ende = leiste.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: 0.5))
        let ablage = FotoAblage()
        DispatchQueue.global().asyncAfter(deadline: .now() + 2.0) {
            ablage.setzen(XCUIScreen.main.screenshot())
        }
        start.press(forDuration: 0.3, thenDragTo: ende, withVelocity: .slow, thenHoldForDuration: 2.5)
        if let bild = ablage.bild {
            foto("wiedergabe-spulen", vorab: bild)
        } else {
            foto("wiedergabe-spulen", "kein Bild während des Ziehens", ok: false)
        }
        Thread.sleep(forTimeInterval: 1)
        foto("wiedergabe-nach-spulen")
    }

    func spurenRundgang() {
        // Angehalten bei 0:08 — dort steht die zweite Zeile der deutschen
        // Untertitel (tools/simulator/bibliothek.sh). Sie muss gleich nach
        // der Wahl erscheinen, nicht erst beim Weiterspielen.
        let pause = abspielen(false)
        springeAuf(8.0 / 30.0)
        foto("spuren-pause", pause ? "" : "Pause wirkt nicht", ok: pause)
        if knopf("spuren-untertitel", kennung: "player-untertitel") {
            if let deutsch = warte("^(Deutsch|German).*", 3) {
                deutsch.tap()
                Thread.sleep(forTimeInterval: 3)
                let text = alle("^Untertitel: .*").firstMatch.exists
                foto("spuren-untertitel-an", text ? "" : "kein Untertitel-Text bei Pause", ok: text)
            }
        }
        if knopf("spuren-ton", kennung: "player-ton") { feldSchliessen() }
        playerSchliessen()
        foto("spuren-zu")
    }

    func folgeRundgang() {
        let pause = abspielen(false)
        foto("folge-steuerung", pause ? "" : "Pause wirkt nicht", ok: pause && steuerungDa)
        if knopf("folge-folgen", kennung: "player-folgen") {
            Thread.sleep(forTimeInterval: 1.5)
            foto("folge-folgen-geladen")
            feldSchliessen()
        }
        playerSchliessen()
        foto("folge-zu")
    }
    #endif
}

#if os(iOS)
/// Ein Bild, das ein anderer Thread ablegt.
private final class FotoAblage: @unchecked Sendable {
    let schloss = NSLock()
    var gespeichert: XCUIScreenshot?

    func setzen(_ bild: XCUIScreenshot) {
        schloss.lock()
        gespeichert = bild
        schloss.unlock()
    }

    var bild: XCUIScreenshot? {
        schloss.lock()
        defer { schloss.unlock() }
        return gespeichert
    }
}
#endif
