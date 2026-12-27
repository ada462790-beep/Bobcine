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
    private var telefon: Bool {
        #if os(iOS)
        return UIDevice.current.userInterfaceIdiom == .phone
        #else
        return false
        #endif
    }

    private func bereich(_ name: String, _ muster: String) -> Bool {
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
        let feld = app.secureTextFields.firstMatch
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
        let start = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        nachUnten()
        foto("startseite-unten")
        if bereich("filme", "^(Filme|Movies)$"), schritt("film-inception", "^Inception.*") {
            nachUnten()
            foto("film-inception-unten")
            zurueck()
        }
        if bereich("ich", "^(Ich|Me|Profil|Profile)$") {
            nachUnten(2)
            foto("ich-unten")
            if seite("einstellungen", einstellungenMuster, ziel: "^(Einstellungen|Settings)$") {
                if schritt("einstellungen-profil", "^(Profil|Profile), .*") {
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

        let start = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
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
            let feld = app.searchFields.firstMatch.exists ? app.searchFields.firstMatch : app.textFields.firstMatch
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
        if bereich("ich", "^(Ich|Me|Profil|Profile)$") {
            nachUnten()
            foto("ich-unten")
            nachUnten(2)
            foto("ich-ganz-unten")
            // Am iPhone führt unter „Ich" eine Zeile zu den Einstellungen;
            // an iPad und Mac stehen sie gleich auf der Seite „Profil". In
            // Bereichen, wie im Browser.
            if telefon { seite("einstellungen", einstellungenMuster, ziel: "^(Einstellungen|Settings)$") }
            if schritt("einstellungen-wiedergabe", "^(Wiedergabe|Playback), .*") { zurueck() }
            // Profil: ganz unten „Konto löschen" — für den Besitzer
            // ausgegraut, mit dem Grund darunter.
            if schritt("einstellungen-profil", "^(Profil|Profile), .*") {
                for _ in 0..<4 where warte("^(Konto löschen|Delete Account)$", 1).map({ !sichtbar($0) }) ?? true {
                    nachUnten()
                }
                let knopf = warte("^(Konto löschen|Delete Account)$", 3)
                foto("konto-loeschen", knopf == nil ? "kein „Konto löschen“" : "", ok: knopf != nil)
                zurueck()
            }
            if schritt("einstellungen-privat", "^(Privatsphäre|Privacy), .*") {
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

        // Wiedergabe aus „Weiterschauen"
        if bereich("startseite-wiedergabe", "^(Startseite|Home)$") {
            // „Weiterschauen" spielt beim Tipp gleich ab, wie im Browser —
            // die Karte heisst „Interstellar, Weiter bei … ansehen".
            // Steht im Stapel der Startseite noch eine Seite (Filmreihen),
            // erst zurück an den Anfang.
            // Nur am iPhone: am iPad zog das Wischen vom Rand das Fenster weg,
            // und die Seitenleiste setzt den Stapel ohnehin zurück.
            if telefon {
                for _ in 0..<3 where warte("^Interstellar, .*", 3) == nil {
                    zurueck()
                }
            }
            if schritt("wiedergabe", "^Interstellar, .*", warten: 12) {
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
        if bereich("profilwahl-ich", "^(Ich|Me|Profil|Profile)$") {
            for _ in 0..<5 where warte("^(Profil wechseln|Switch Profile)$", 2) == nil { nachUnten() }
            _ = schritt("profilwahl", "^(Profil wechseln|Switch Profile)$", warten: 4)
        }
        #endif
        berichtAnhaengen()
    }

    #if os(iOS)
    /// Der Player für sich, in einem frischen Start. Läuft vor dem Rundgang
    /// (XCTest ordnet nach Namen): Am iPad verschob ein Wischen im Rundgang
    /// zuweilen das ganze Fenster (Fenster-Modus von iPadOS 26), danach
    /// trafen Tipps daneben — mit dem Player hatte das nichts zu tun.
    func testPlayer() {
        geraet = telefon ? "iphone-player" : "ipad-player"
        if !telefon { XCUIDevice.shared.orientation = .landscapeLeft }
        starten()
        let start = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        foto("start", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        // „Weiterschauen" spielt beim Tipp gleich ab. Steht Interstellar dort
        // nicht mehr (am iPad nach dem Lauf am iPhone, derselbe Server),
        // über die Suche.
        if warte("^Interstellar, .*", 5) != nil {
            if schritt("wiedergabe", "^Interstellar, .*", warten: 8) { playerRundgang() }
        } else if suchen("Interstellar"), schritt("film-interstellar", "^Interstellar.*") {
            if schritt("wiedergabe", abspielenMuster, warten: 8) { playerRundgang() }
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

    private let ichMuster = "^(Ich|Me)$"

    private func drehen(_ lage: UIDeviceOrientation) {
        XCUIDevice.shared.orientation = lage
        Thread.sleep(forTimeInterval: 3)
    }

    /// Den Inhalt mit dem Finger ziehen, in Anteilen der Höhe — ohne Schwung,
    /// und nicht vom Rand aus wie `swipeUp`, das quer die Leiste unten traf.
    private func ziehen(von: CGFloat, nach: CGFloat) {
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: von))
            .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: nach)))
        Thread.sleep(forTimeInterval: 1.5)
    }

    private func anfang() {
        let start = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 5)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        XCTAssertNotNil(start, "keine Startseite nach der Anmeldung")
    }

    /// Text ins Suchfeld; mit „\n" wird gesucht.
    private func eintippen(_ text: String) {
        let feld = app.searchFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else { XCTFail("kein Suchfeld"); return }
        feld.tap()
        feld.typeText(text)
        Thread.sleep(forTimeInterval: 2.5)
    }

    private func suchfeldLeeren() {
        let leeren = app.searchFields.firstMatch.buttons.firstMatch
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
        let leiste = app.navigationBars.element(boundBy: telefon ? 0 : 1)
        if seite("start-downloads", "^Downloads$", ziel: "^Downloads$", in: leiste) { zurueck() }
        if seite("start-neuigkeiten", "^(Neuigkeiten|News)(,.*)?$", ziel: "^(Neuigkeiten|News|What.s New)$",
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
        berichtAnhaengen()
    }

    private func suchgang() {
        guard bereich("suche-leer", "^(Suchen|Suche|Search)$") else { return }
        // Ein geöffneter Treffer zählt …
        eintippen("Dark")
        foto("suche-treffer")
        if seite("suche-geoeffnet", "^Dark(,.*)?$", ziel: "^Dark$") { zurueck() }
        suchfeldLeeren()
        // … und die Eingabetaste; blosses Tippen nicht.
        eintippen("Matrix\n")
        suchfeldLeeren()
        eintippen("Verworfen")
        suchfeldLeeren()
        if app.buttons["Abbrechen"].exists { app.buttons["Abbrechen"].tap() }
        Thread.sleep(forTimeInterval: 1)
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
    private func wunschgang() {
        guard seite("wuensche", "^(Wünsche|Requests)(,.*)?$", ziel: "^(Wünsche|Requests)$") else { return }
        let feld = app.textFields.firstMatch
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
        if seite("wuensche-gruppe", "^Küstenlinie, S1: 4–24.*", ziel: "^Küstenlinie$") { zurueck() }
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

    /// Herunterladen: Knopf auf der Titelseite, Fortschritt, die Liste,
    /// abspielen vom Gerät, löschen. Und die Frage bei einer ganzen Staffel.
    private func downloadgang() {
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
        foto("download-qualitaet")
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
        if let staffel = warte("^(Staffel herunterladen|Download Season)$", 4) {
            druecken(staffel)
            erwarte("staffel-frage", ".*\\d (Folgen|episodes), .*", 10)
            // Als Sprechblase (iOS 26) hat die Frage kein „Abbrechen": ein
            // Tipp daneben schliesst sie.
            if let nein = warte("^(Abbrechen|Cancel)$", 2) { druecken(nein) } else {
                app.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.85)).tap()
            }
            Thread.sleep(forTimeInterval: 1.5)
        } else {
            foto("staffel-frage", "kein Knopf für die Staffel", ok: false)
            XCTFail("kein Knopf „Staffel herunterladen“")
        }
        zurueck()
    }

    /// Die kleine Verwaltung: Code, Zustand, prüfen, Protokoll, Wünsche.
    private func verwaltungsgang() {
        guard bereich("ich-verwaltung", ichMuster) else { return }
        guard let zeile = warte("^(Verwaltung|Admin)(,.*)?$", 6) else {
            foto("verwaltung", "keine Zeile „Verwaltung“", ok: false)
            XCTFail("keine Zeile „Verwaltung“")
            return
        }
        druecken(zeile)
        let feld = app.secureTextFields.firstMatch
        XCTAssertTrue(feld.waitForExistence(timeout: 10), "am Handy muss die Verwaltung nach dem Code fragen")
        foto("verwaltung-code", feld.exists ? "" : "keine Frage nach dem Code", ok: feld.exists)
        if feld.exists {
            feld.tap()
            feld.typeText(testPasswort + "\n")
        }
        erwarte("verwaltung", "^(Installiert|Installed)(,.*)?$", 15)
        XCTAssertTrue(seiteOffen("^(Verwaltung|Admin)$", 3))
        updategang()
        nachUnten()
        foto("verwaltung-unten")
        if let pruefen = warte("^(Mediathek prüfen|Scan library)$", 4) {
            druecken(pruefen)
            Thread.sleep(forTimeInterval: 1)
            foto("verwaltung-prueft")
        }
        if seite("verwaltung-protokoll", "^(Protokoll|Log)$", ziel: "^(Protokoll|Log)$") {
            if let warnungen = warte("^(Warnungen|Warnings)$", 3) { druecken(warnungen); Thread.sleep(forTimeInterval: 2) }
            foto("verwaltung-protokoll-warnungen")
            zurueck()
        }
        if seite("verwaltung-wuensche", "^(Wünsche der Familie|Family Requests)$",
                 ziel: "^(Wünsche der Familie|Family Requests)$") {
            if let titel = warte("^Beispielfilm 3,.*", 4) {
                druecken(titel)
                Thread.sleep(forTimeInterval: 1)
                foto("verwaltung-wunsch-menue")
                if let ziel = warte("^(In Arbeit|In Progress)$", 3) { app.buttons.matching(NSPredicate(format: "label == %@", ziel.label)).allElementsBoundByIndex.last?.tap() }
                erwarte("verwaltung-wunsch-geaendert", "^Beispielfilm 3,.*(offen|open).*", da: false)
            }
            zurueck()
        }
        zurueck()
    }

    /// Ein Update vom Handy aus. Die Attrappe (tools/simulator/tmdb_attrappe.py)
    /// meldet eine neuere Fassung ohne Dateien: Es geht also bis zur Meldung
    /// des Servers, dass es nicht klappte — der Testserver bleibt, wie er ist.
    private func updategang() {
        guard let suchen = warte("^(Nach Updates suchen|Check for Updates)$", 5) else { return }
        druecken(suchen)
        guard erwarte("verwaltung-update-da", "^(Jetzt aktualisieren|Update Now)$", 30),
              let los = warte("^(Jetzt aktualisieren|Update Now)$", 3) else { return }
        druecken(los)
        erwarte("verwaltung-update-frage", "^(Der Server startet dabei neu|The server restarts).*")
        let gleiche = app.buttons.matching(NSPredicate(format: "label == %@", los.label))
        // Zwei Knöpfe heissen so; der in der Liste liegt jetzt dahinter.
        guard let ja = gleiche.allElementsBoundByIndex.first(where: { $0.isHittable }) else {
            XCTFail("kein Knopf „Jetzt aktualisieren“ in der Rückfrage")
            return
        }
        ja.tap()
        Thread.sleep(forTimeInterval: 1)
        foto("verwaltung-update-laeuft")
        erwarte("verwaltung-update-gescheitert", "^(Wird aktualisiert|Updating)$", da: false, 60)
    }

    /// Downloads ohne Server, in zwei Aufrufen (simulator.yml): „laden" holt
    /// einen Film aufs Gerät; danach hält der Ablauf den Server an, und
    /// „ohne" öffnet die App noch einmal.
    func testOhneServer() throws {
        let teil = ProcessInfo.processInfo.environment["OHNE_SERVER"] ?? ""
        try XCTSkipIf(teil.isEmpty, "nur im eigenen Schritt von simulator.yml")
        geraet = "iphone-klein-ohne-server-" + teil
        XCUIDevice.shared.orientation = .portrait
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
            guard erwarte("start", "^(Downloads ansehen|View Downloads)$", 90),
                  seite("downloads", "^(Downloads ansehen|View Downloads)$", ziel: "^Downloads$"),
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
        geraet = "iphone-klein-mkv-" + teil
        XCUIDevice.shared.orientation = .portrait
        starten(wieSonst: teil == "ohne")
        if teil == "laden" { mkvLaden() } else { mkvSpielen() }
        berichtAnhaengen()
    }

    private func mkvLaden() {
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
        erwarte("staffel-frage", ".*1 (Folgen?|episodes?), .*", 15)
        guard let ja = warte("^(Herunterladen|Download)$", 4) else { XCTFail("keine Rückfrage zur Staffel"); return }
        druecken(ja)
        Thread.sleep(forTimeInterval: 3)
        foto("staffel-laedt")
        _ = bereich("ich", ichMuster)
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
    private func originalNehmen(_ name: String) {
        erwarte(name, "^Original.*", 10)
        let los = app.navigationBars.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Herunterladen|Download)$")).firstMatch
        XCTAssertTrue(los.exists, "\(name): kein Knopf zum Herunterladen")
        if los.exists { los.tap() }
        Thread.sleep(forTimeInterval: 1)
    }

    private func mkvSpielen() {
        guard erwarte("start", "^(Downloads ansehen|View Downloads)$", 90),
              seite("downloads", "^(Downloads ansehen|View Downloads)$", ziel: "^Downloads$") else { return }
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
    private func stelle() -> String? {
        // Beim ersten Titel kommt die Zeitleiste erst, wenn die Länge bekannt
        // ist — auf einem ausgelasteten Rechner nach Sekunden.
        for _ in 0..<3 {
            guard steuerungAbwarten() else { return nil }
            let leiste = kennung("zeitleiste")
            if leiste.waitForExistence(timeout: 3), leiste.exists, let wo = leiste.value as? String, !wo.isEmpty { return wo }
        }
        return nil
    }

    /// Wie `steuerungZeigen`, aber mit mehr Geduld: Auf einem ausgelasteten
    /// Rechner erscheint die Steuerung erst nach Sekunden, und ein zweiter
    /// Tipp blendete sie gleich wieder aus.
    private func steuerungAbwarten() -> Bool {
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
        if bereich("filme", "^(Filme|Movies)$"), schritt("film", "^Interstellar.*") { zurueck() }
        berichtAnhaengen()
    }
    #endif

    private let einstellungenMuster = "^(Einstellungen|Settings)$"

    private let abspielenMuster = "^(Weiterschauen|Fortsetzen|Weiter bei.*|Weiter mit.*|Abspielen|Ansehen.*|Nochmal ansehen|Play|Resume.*|Continue.*)$"

    #if os(iOS)
    // MARK: - Player (eigene Steuerung, PlayerSteuerung.swift)

    /// Ein Element der Player-Steuerung über seine Kennung
    /// (accessibilityIdentifier in PlayerSteuerung.swift) — nicht über
    /// Koordinaten: am iPad quer trafen die daneben.
    private func kennung(_ k: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: k).firstMatch
    }

    /// Ob die eigene Steuerung gerade zu sehen ist. Ausgeblendet ist sie
    /// ganz weg — dann fehlt der Schliessen-Knopf.
    private var steuerungDa: Bool { kennung("player-schliessen").exists }

    /// Ein Tipp ins Bild, falls die Steuerung ausgeblendet ist (oben in der
    /// Mitte: dort liegt kein Knopf) — notfalls ein zweites Mal.
    private func steuerungZeigen() {
        for _ in 0..<2 {
            if steuerungDa { return }
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.3)).tap()
            _ = kennung("player-schliessen").waitForExistence(timeout: 2)
        }
    }

    /// Ein offenes Feld schliessen: ein Tipp links ins Bild, neben das Feld.
    private func feldSchliessen() {
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.12, dy: 0.45)).tap()
        Thread.sleep(forTimeInterval: 0.8)
    }

    /// Ein Knopf der Steuerung über seine Kennung, danach ein Foto.
    private func knopf(_ name: String, kennung k: String) -> Bool {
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
        e.tap()
        Thread.sleep(forTimeInterval: 1.5)
        foto(name)
        return true
    }

    /// Ob der Knopf in der Mitte gerade „Abspielen" heisst, also angehalten ist.
    private var angehalten: Bool {
        // Nur über die Abfrage, nie über ein Element, das es nicht mehr
        // gibt — das wäre ein Testfehler mit Anhang, dessen Name den
        // Artefakt-Upload bricht.
        let p = NSPredicate(format: "identifier == 'player-abspielen' AND label MATCHES %@", "^(Abspielen|Play)$")
        return app.buttons.matching(p).firstMatch.exists
    }

    /// Abspielen (true) oder anhalten (false) über den Knopf in der Mitte;
    /// gibt zurück, ob der Zustand danach stimmt.
    @discardableResult
    private func abspielen(_ soll: Bool) -> Bool {
        steuerungZeigen()
        let k = kennung("player-abspielen")
        guard k.waitForExistence(timeout: 3) else { return false }
        if angehalten == soll, k.exists { k.tap() }
        Thread.sleep(forTimeInterval: 1.2)
        steuerungZeigen()
        return angehalten != soll
    }

    /// Auf der Zeitleiste an eine Stelle tippen (Anteil 0…1).
    private func springeAuf(_ anteil: CGFloat) {
        steuerungZeigen()
        let leiste = kennung("zeitleiste")
        guard leiste.waitForExistence(timeout: 3), leiste.exists else { return }
        leiste.coordinate(withNormalizedOffset: CGVector(dx: anteil, dy: 0.5)).tap()
        Thread.sleep(forTimeInterval: 1.5)
    }

    private func playerSchliessen() {
        steuerungZeigen()
        let zu = kennung("player-schliessen")
        if zu.waitForExistence(timeout: 3), zu.exists { zu.tap() }
        Thread.sleep(forTimeInterval: 3)
    }

    /// Über die Suche zu einem Titel: Suchfeld leeren, Namen eingeben.
    private func suchen(_ name: String) -> Bool {
        guard bereich("suche-" + name.lowercased().replacingOccurrences(of: " ", with: "-"),
                      "^(Suchen|Suche|Search)$") else { return false }
        let feld = app.searchFields.firstMatch.exists ? app.searchFields.firstMatch : app.textFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else { return false }
        druecken(feld)
        let loeschen = String(repeating: XCUIKeyboardKey.delete.rawValue, count: 24)
        feld.typeText(loeschen + name + "\n")
        Thread.sleep(forTimeInterval: 3)
        return true
    }

    private func playerRundgang() {
        // Erst anhalten und an den Anfang: Der Stand kommt vom Server, und
        // nach dem Lauf am iPhone lag er kurz vor dem Ende — am iPad lief der
        // Film dann mitten im Rundgang aus, und der Player ging regulär zu
        // (Ende des Titels, kein Tipp).
        let pause = abspielen(false)
        springeAuf(0.06)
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
    private func spulen() {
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

    private func spurenRundgang() {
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

    private func folgeRundgang() {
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
    private let schloss = NSLock()
    private var gespeichert: XCUIScreenshot?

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
