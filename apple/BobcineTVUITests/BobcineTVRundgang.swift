// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest

/// Ein Gang durch die Apple-TV-App, nur mit der Fernbedienung
/// (Simulator-Ablauf, .github/workflows/simulator.yml).
final class BobcineTVRundgang: Rundgang {

    private let fernbedienung = XCUIRemote.shared

    private func taste(_ knopf: XCUIRemote.Button, _ mal: Int = 1) {
        for _ in 0..<mal {
            fernbedienung.press(knopf)
            Thread.sleep(forTimeInterval: 0.6)
        }
    }

    /// Ob der Fokus schon in der Leiste oben steht.
    private func inLeiste() -> Bool {
        app.tabBars.buttons.matching(NSPredicate(format: "hasFocus == true")).firstMatch.exists
    }

    /// Was gerade den Fokus hat — für die Notiz am Foto.
    private func fokusName() -> String {
        fokus()?.label ?? "keiner"
    }

    /// Hinunter, bis die Zeile den Fokus hat, dann OK. Nicht über den Rahmen
    /// des Elements: Eine Liste meldet für Zeilen ausserhalb des Bilds alte
    /// Rahmen — so landete der Druck einmal auf „Profil wechseln".
    @discardableResult
    private func oeffne(_ name: String, _ muster: String, runter: Int = 34, warten: TimeInterval = 3) -> Bool {
        for _ in 0..<runter {
            if fokusName().range(of: muster, options: [.regularExpression, .caseInsensitive]) != nil {
                taste(.select)
                Thread.sleep(forTimeInterval: warten)
                foto(name, "Fokus: \(fokusName())")
                return true
            }
            taste(.down)
        }
        foto(name, "nicht gefunden: \(muster)", ok: false)
        return false
    }

    /// Zu einem Reiter oben: erst hinauf zur Leiste, dann hin.
    @discardableResult
    private func reiter(_ name: String, _ muster: String) -> Bool {
        // „Menü" nur, wenn der Fokus nicht schon oben steht: Dort verlässt
        // die Taste die App — der Rundgang fotografierte danach die
        // Einstellungen von tvOS.
        if app.state != .runningForeground {
            app.activate()
            Thread.sleep(forTimeInterval: 3)
        }
        if !inLeiste() { taste(.menu) }
        Thread.sleep(forTimeInterval: 1)
        if app.state != .runningForeground {
            app.activate()
            Thread.sleep(forTimeInterval: 3)
        }
        let p = NSPredicate(format: "label MATCHES[c] %@", muster)
        let knopf = app.tabBars.buttons.matching(p).firstMatch
        let ziel = knopf.waitForExistence(timeout: 4) ? knopf : element(muster)
        guard let ziel else {
            foto(name, "Reiter nicht gefunden: \(muster)", ok: false)
            return false
        }
        let angekommen = fokussieren(ziel)
        taste(.select)
        Thread.sleep(forTimeInterval: 2)
        // Vom Reiter hinunter in den Inhalt.
        taste(.down)
        Thread.sleep(forTimeInterval: 1.5)
        foto(name, angekommen ? "" : "Fokus kam nicht beim Reiter an", ok: angekommen)
        return true
    }

    /// Der erste Start, wie ihn jemand mit neuem Apple TV sieht: Code,
    /// Profilwahl, Passwort mit der Fernbedienung, dann die Serverliste mit
    /// beiden Adressen. Läuft vor dem Rundgang (XCTest ordnet nach Namen)
    /// und meldet sich dabei an — der Rundgang danach ebenso von selbst.
    func testErststart() {
        geraet = "appletv-erst"
        starten(erststart: true)
        let code = warte("^(Profil hier wählen|Mit Code anmelden|Choose Profile Here|Sign In with Code)$", 45)
        Thread.sleep(forTimeInterval: 4)
        foto("code", code == nil ? "keine Code-Anmeldung" : "", ok: code != nil)
        if warte("^(Profil hier wählen|Choose Profile Here)$", 3) != nil {
            _ = schritt("profile", "^(Profil hier wählen|Choose Profile Here)$")
        }
        let wer = warte("^Admin$", 8)
        foto("profilwahl", wer == nil ? "Profil Admin nicht da" : "", ok: wer != nil)
        profilMitPin()
        if let wer = warte("^Admin$", 8) {
            druecken(wer)
            Thread.sleep(forTimeInterval: 2)
            foto("passwort")
            let feld = app.secureTextFields.firstMatch
            if feld.waitForExistence(timeout: 5) {
                druecken(feld)
                Thread.sleep(forTimeInterval: 2)
                foto("passwort-tastatur")
                app.typeText(testPasswort + "\n")
                Thread.sleep(forTimeInterval: 2)
                let fertig = app.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Fertig|Done)$")).firstMatch
                if fertig.exists { druecken(fertig) }
                // Meist ist man da schon drin: Der Druck auf „Weiter" landete
                // sonst auf der Startseite und öffnete dort eine Seite.
                Thread.sleep(forTimeInterval: 4)
                if app.secureTextFields.firstMatch.exists, let weiter = warte("^(Weiter|Continue)$", 3) {
                    druecken(weiter)
                }
            } else {
                foto("passwort-feld", "kein Passwortfeld", ok: false)
            }
        }
        let start = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 30)
        Thread.sleep(forTimeInterval: 3)
        foto("angemeldet", start == nil ? "nach dem Passwort nicht angemeldet" : "", ok: start != nil)
        guard start != nil else { berichtAnhaengen(); return }

        // Ich › Konto löschen: für den Besitzer ausgegraut, mit dem Grund.
        // Vor der Serverliste: Im Simulator (ohne Signatur) hält der
        // Schlüsselbund kein Token, danach steht wieder die Profilwahl da.
        if reiter("ich-konto", "^(Ich|Me|Profil|Profile|Admin.*)$") {
            for _ in 0..<14 where warte("^(Meine Geräte|My Devices)$", 1).map({ !$0.hasFocus }) ?? true {
                taste(.down)
            }
            taste(.down, 2)
            let da = warte(".*(Konto löschen|Delete Account).*", 3) != nil
            foto("konto-loeschen", da ? "" : "„Konto löschen“ nicht im Bild", ok: da)
        }

        // Ich › Server wechseln: die Liste mit „Zu Hause" und „Unterwegs".
        if reiter("ich", "^(Ich|Me|Profil|Profile|Admin.*)$"),
           schritt("serverliste", "^(Server wechseln|Switch Server).*", warten: 3) {
            let zuHause = warte(".*(Zu Hause|At home).*", 4)
            foto("serverliste-wege", zuHause == nil ? "keine zwei Adressen in der Karte" : "", ok: zuHause != nil)
            // Wieder hinein: derselbe Server.
            taste(.select)
            Thread.sleep(forTimeInterval: 4)
            foto("serverliste-wieder-drin")
        }
        berichtAnhaengen()
    }

    /// Ein Profil mit PIN (tools/simulator/einrichten.py): die Abfrage, die
    /// Zifferntastatur, eine falsche PIN — und zurück zur Profilwahl.
    private func profilMitPin() {
        guard let leo = warte("^Leo$", 3) else {
            foto("profil-pin", "Profil mit PIN nicht da", ok: false)
            return
        }
        druecken(leo)
        Thread.sleep(forTimeInterval: 2)
        let feld = app.secureTextFields.firstMatch
        foto("profil-pin", "", ok: feld.exists)
        if feld.exists {
            druecken(feld)
            Thread.sleep(forTimeInterval: 2)
            foto("profil-pin-tastatur")
            app.typeText("1111")
            if let fertig = warte("^(Fertig|Done)$", 3) { druecken(fertig) }
            Thread.sleep(forTimeInterval: 2)
            // „Fertig" schickt gleich ab — kein „Weiter" nötig.
            Thread.sleep(forTimeInterval: 2)
            foto("profil-pin-falsch")
            if app.keyboards.firstMatch.exists { taste(.menu) }
        }
        if warte("^Admin$", 2) == nil { taste(.menu) }
        Thread.sleep(forTimeInterval: 2)
    }

    /// Nur tippen, wenn ein Textfeld die Tastatur hat: Sonst bricht
    /// `typeText` den ganzen Test ab, und alles danach fehlt.
    private func tippen(_ text: String) -> Bool {
        let hat = app.descendants(matching: .any).matching(NSPredicate(format: "hasKeyboardFocus == true")).firstMatch
        guard hat.waitForExistence(timeout: 3) else { return false }
        app.typeText(text)
        return true
    }

    /// Kein Server erreichbar: was dasteht, und wie es weitergeht.
    func testOhneServer() {
        geraet = "appletv-ohne"
        app.launchEnvironment["BOBCINE_TEST_SERVER"] = "http://127.0.0.1:9"
        app.launchArguments += ["-AppleLanguages", "(de-CH)", "-AppleLocale", "de_CH"]
        app.launch()
        Thread.sleep(forTimeInterval: 20)
        let da = warte("^(Verbinden|Connect|Server hinzufügen|Add Server|Nochmal versuchen|Try Again)$", 25) != nil
        foto("server-antwortet-nicht", "Fokus: \(fokusName())", ok: da)
        berichtAnhaengen()
    }

    // Der Rundgang in Teilen, jeder mit eigenem Start: Bricht einer ab,
    // fehlen nur seine Bilder — vorher fehlte alles, was danach kam.

    func testRundgangStart() {
        geraet = "appletv-1"
        starten()
        let start = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        foto("startseite", start == nil ? "keine Startseite nach der Anmeldung" : "", ok: start != nil)
        taste(.down)
        foto("startseite-zeile-2")
        taste(.down, 2)
        foto("startseite-zeile-4")
        taste(.right, 2)
        foto("startseite-rechts")
        taste(.right, 5)
        foto("startseite-ganz-rechts", "Fokus: \(fokusName())")
        taste(.down, 3)
        foto("startseite-unten", "Fokus: \(fokusName())")
        taste(.down, 3)
        foto("startseite-listen", "Fokus: \(fokusName())")

        berichtAnhaengen()
    }

    func testRundgangFilme() {
        geraet = "appletv-2"
        starten()
        _ = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        if reiter("filme", "^(Filme|Movies)$") {
            // Hinunter bis auf die erste Karte des Rasters, dann nach rechts.
            taste(.down, 3)
            foto("filme-karte-fokus", "Fokus: \(fokusName())")
            taste(.right, 5)
            foto("filme-karte-rechts", "Fokus: \(fokusName())")
            taste(.down)
            foto("filme-zweite-zeile", "Fokus: \(fokusName())")
            if schritt("film-inception", "^Inception.*") {
                // Der erste runde Knopf im Fokus, sein Wort steht darunter.
                taste(.right)
                foto("film-knopf-fokus", "Fokus: \(fokusName())")
                taste(.left)
                taste(.down, 2)
                foto("film-inception-unten")
                taste(.down, 2)
                foto("film-inception-ganz-unten", "Fokus: \(fokusName())")
                taste(.up, 6)
                if schritt("film-zur-liste", "^(Zur Liste|Add to List)$") {
                    zurueck()
                }
                // „Bewerten" springt hinunter auf die Sterne.
                if schritt("film-bewerten", "^(Bewerten|Rate).*$") {
                    foto("film-bewerten-sterne", "Fokus: \(fokusName())",
                         ok: fokusName().range(of: "von 10|out of 10|of 10", options: .regularExpression) != nil)
                    taste(.up, 6)
                }
                if schritt("person", "^(Alles mit Darsteller Eins|Everything with Darsteller Eins|.*Darsteller Eins.*)$") {
                    zurueck()
                }
                zurueck()
            }
            if schritt("film-avatar", "^Avatar.*") {
                if let fassung = warte(".*(Fassung|Version).*", 3) {
                    druecken(fassung)
                    Thread.sleep(forTimeInterval: 1.5)
                    foto("film-avatar-fassung")
                    zurueck()
                }
                zurueck()
            }
        }

        berichtAnhaengen()
    }

    func testRundgangSerien() {
        geraet = "appletv-3"
        starten()
        _ = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        if reiter("serien", "^(Serien|Shows|TV Shows)$") {
            if schritt("serie-breaking-bad", "^Breaking Bad.*") {
                staffelDerNaechstenFolge()
                taste(.down)
                foto("serie-runter")
                _ = schritt("serie-specials", "^(Specials|Staffel 0|Season 0|Extras).*")
                _ = schritt("serie-staffel-2", "^(Staffel 2|Season 2).*")
                taste(.down)
                foto("serie-folgen")
                zurueck()
            }
        }

        berichtAnhaengen()
    }

    func testRundgangSuche() {
        geraet = "appletv-4"
        starten()
        _ = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        if reiter("merkliste", "^(Merkliste|Watchlist)$") {
            if schritt("merkliste-gesehen", "^(Gesehen|Watched)$") {
                taste(.down)
                foto("merkliste-gesehen-karte", "Fokus: \(fokusName())")
            }
        }

        if reiter("suche", "^(Suche|Suchen|Search)$") {
            taste(.down)
            foto("suche-tastatur")
            // „Sitzung beitreten": das Ziffernfeld.
            if schritt("sitzung-beitreten", "^(Sitzung beitreten|Join Session)$") {
                zurueck()
            }
        }
        if reiter("suche-tippen", "^(Suche|Suchen|Search)$") {
            // Steht der Fokus in der Tastaturzeile, nimmt sie getippten Text.
            for _ in 0..<3 where !(app.keyboards.firstMatch.exists && app.keyboards.firstMatch.hasFocus) { taste(.up) }
            if inLeiste() { taste(.down) }
            _ = tippen("Dark")
            Thread.sleep(forTimeInterval: 4)
            let treffer = warte(".*Dark Knight.*", 4) != nil
            foto("suche-treffer", treffer ? "" : "kein Treffer zu sehen (Tippen kam nicht an?)", ok: treffer)
            taste(.down, 2)
            foto("suche-treffer-fokus", "Fokus: \(fokusName())")
        }
        berichtAnhaengen()
    }

    /// Eigener Start: Beim zweiten Öffnen steht noch die alte Suche da.
    func testRundgangSucheLeer() {
        geraet = "appletv-8"
        starten()
        _ = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        if reiter("suche-leer", "^(Suche|Suchen|Search)$") {
            _ = tippen("zzyzx")
            Thread.sleep(forTimeInterval: 4)
            let leer = warte(".*(Nichts gefunden|Nothing found|No results).*", 4) != nil
            foto("suche-nichts-gefunden", "", ok: leer)
        }
        berichtAnhaengen()
    }

    func testRundgangIch() {
        geraet = "appletv-5"
        starten()
        _ = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        if reiter("ich", "^(Ich|Me|Profil|Profile|Admin.*)$") {
            taste(.down, 3)
            foto("ich-runter")
            // Die ganze Seite, Stück für Stück.
            for n in 2...6 {
                taste(.down, 6)
                foto("ich-\(n)", "Fokus: \(fokusName())")
            }
        }
        berichtAnhaengen()
    }

    func testRundgangSeiten() {
        geraet = "appletv-6"
        starten()
        _ = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        if reiter("ich-seiten", "^(Ich|Me|Profil|Profile|Admin.*)$") {
            // Der Reihe nach, wie sie untereinander stehen.
            if oeffne("profilbild", "^(Profilbild|Profile Picture)$") { zurueck() }
            if oeffne("neuigkeiten", "^(Neuigkeiten|News|What.s New).*") { zurueck() }
            wuensche()
            if oeffne("favoriten", "^(Favoriten|Favorites|Favourites)$") { zurueck() }
            if oeffne("filmreihen", "^(Filmreihen|Franchises|Collections)$") {
                _ = schritt("filmreihe-dark-knight", ".*Dark Knight.*")
                zurueck()
                zurueck()
            }
            if oeffne("listen", "^(Listen|Playlists|Lists)$") {
                if schritt("liste-neu", "^(Neue Liste|New Playlist|New List)$") { zurueck() }
                zurueck()
            }
            if oeffne("profil-schuetzen", "^(Profil schützen|Protect Profile).*") { zurueck() }
            if oeffne("geraete", "^(Meine Geräte|My Devices)$") { zurueck() }
            if oeffne("ton", "^(Ton|Audio)(,.*)?$") { zurueck() }
            if oeffne("drittsoftware", "^(Lizenzen der Drittsoftware|Third-Party Licenses|Third-Party Licences)$") { zurueck() }
        }

        berichtAnhaengen()
    }

    /// Heisst nicht „testRundgang…“, damit es zuletzt läuft: Danach ist eine
    /// Folge weiter, und die Serienseite wählt eine andere Staffel vor.
    func testWiedergabe() {
        geraet = "appletv-7"
        starten()
        _ = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 45)
        Thread.sleep(forTimeInterval: 4)
        // Der Player bei einer Folge: Leiste, eigene Menüs, „Gemeinsam schauen".
        if reiter("serien-player", "^(Serien|Shows|TV Shows)$"), schritt("serie-fuer-player", "^Breaking Bad.*") {
            if schritt("player-folge", "^(Ansehen|Weiterschauen|Fortsetzen|Weiter mit.*|Weiter bei.*|Abspielen|Play|Resume.*|Continue.*)$",
                       warten: 10) {
                // Die Testfolgen sind kurz: „Als Nächstes" steht gleich da.
                // „Abbrechen" hat den Fokus; der Elementbaum kennt es nicht.
                taste(.select)
                Thread.sleep(forTimeInterval: 1)
                // Anhalten blendet die Leiste ein, und sie bleibt stehen.
                fernbedienung.press(.playPause)
                Thread.sleep(forTimeInterval: 1.2)
                foto("player-leiste", "Fokus: \(fokusName())")
                // Hinunter zur Info, dann hinauf zu den Knöpfen: Die Taste
                // gehörte sonst noch dem Knopf „Nächste Folge".
                taste(.down)
                taste(.up, 2)
                spielerMenues("folge")
                zurueck()
            }
            zurueck()
        }

        if reiter("startseite-wiedergabe", "^(Startseite|Home)$") {
            // Steht Interstellar nicht mehr in „Weiterschauen" (nach dem Lauf
            // am iPhone), spielt der Vorschlag oben mit „Ansehen".
            if warte("^Interstellar.*", 3) == nil {
                taste(.up, 3)
                if schritt("wiedergabe", "^(Ansehen|Play)$", warten: 10) {
                    taste(.select)
                    foto("wiedergabe-steuerung")
                    taste(.down)
                    foto("wiedergabe-spuren")
                    taste(.up, 2)
                    foto("wiedergabe-info")
                    zurueck()
                }
            } else if schritt("film-interstellar", "^Interstellar.*") {
                if schritt("wiedergabe", "^(Weiterschauen|Fortsetzen|Weiter bei.*|Abspielen|Ansehen|Play|Resume.*|Continue.*)$",
                           warten: 8) {
                    taste(.select)
                    foto("wiedergabe-steuerung")
                    taste(.down)
                    foto("wiedergabe-spuren")
                    // Hinauf: das Infofeld mit Titel, Jahr, Laufzeit und Inhalt.
                    taste(.up, 2)
                    foto("wiedergabe-info")
                    spielerMenues("film")
                    zurueck()
                }
            }
        }
        berichtAnhaengen()
    }

    /// Die Knöpfe rechts über der Zeitleiste, einer nach dem anderen: Jeder
    /// öffnet sein Menü, „Menü" schliesst es wieder. Der Film steht dabei.
    private func spielerMenues(_ wovon: String) {
        if fokusName() == "keiner" { taste(.up) }
        foto("\(wovon)-knoepfe", "Fokus: \(fokusName())")
        for n in 1...7 {
            let vorher = fokusName()
            taste(.select)
            Thread.sleep(forTimeInterval: 1.2)
            foto("\(wovon)-menue-\(n)", "Knopf: \(vorher)")
            if vorher.range(of: "Gemeinsam|together", options: [.regularExpression, .caseInsensitive]) != nil,
               let code = warte("^(Code erzeugen|Create Code|Generate Code)$", 3) {
                druecken(code)
                Thread.sleep(forTimeInterval: 3)
                foto("\(wovon)-gemeinsam-code")
                if let ende = warte("^(Sitzung beenden|End Session)$", 3) { druecken(ende) }
            } else {
                taste(.menu)
            }
            Thread.sleep(forTimeInterval: 1)
            // Schloss das Menü den Player gleich mit, ist Schluss.
            if inLeiste() || element("^(Zur Liste|Add to List)$")?.isHittable == true { break }
            taste(.right)
            if fokusName() == vorher { break }
        }
    }

    /// In das Feld, tippen, „Fertig". „\n" schickt ab (onSubmit), die
    /// Tastatur bleibt aber offen — erst „Fertig" zeigt die Seite wieder.
    private func wunschTippen(_ text: String) -> Bool {
        let feld = app.textFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else {
            foto("wuensche-feld", "kein Eingabefeld", ok: false)
            return false
        }
        druecken(feld)
        Thread.sleep(forTimeInterval: 2)
        guard tippen(text) else {
            foto("wuensche-tastatur", "Tastatur nicht offen", ok: false)
            return false
        }
        Thread.sleep(forTimeInterval: 1)
        foto("wuensche-tastatur")
        app.typeText("\n")
        Thread.sleep(forTimeInterval: 2)
        let fertig = app.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Fertig|Done)$")).firstMatch
        if fertig.exists { druecken(fertig) }
        Thread.sleep(forTimeInterval: 2)
        return true
    }

    /// Wünsche: die Seite, dann „Dune" — die Attrappe von TMDb
    /// (tools/simulator/tmdb_attrappe.py) kennt vier Titel dazu, einer davon
    /// wird gewünscht. Danach „Inception": Das steht in der Bibliothek, der
    /// Server antwortet mit 409 „schon_da", und die Seite zeigt „Ansehen".
    private func wuensche() {
        guard oeffne("wuensche", "^(Wünsche|Wishes|Requests)$") else { return }
        guard wunschTippen("Dune") else { zurueck(); return }
        let da = warte(".*Dune: Part Two.*", 6) != nil
        foto("wuensche-vorschlaege", (da ? "" : "keine Vorschläge — ") + "Fokus: \(fokusName())", ok: da)
        if da {
            taste(.right)
            foto("wuensche-vorschlag-rechts", "Fokus: \(fokusName())")
            taste(.select)
            Thread.sleep(forTimeInterval: 3)
            let geschickt = warte(".*(an den Besitzer geschickt|sent to the owner).*", 4) != nil
            foto("wuensche-gewuenscht", "Fokus: \(fokusName())", ok: geschickt)
        }
        guard wunschTippen("Inception") else { zurueck(); return }
        // Mit Vorschlägen (der Server kennt TMDb) schickt „Fertig" nichts ab:
        // den Text, wie er dasteht, wünscht der Knopf daneben.
        if warte("^(Ansehen|View|Watch)$", 1) == nil, let knopf = warte("^(Wünschen|Request)$", 3) {
            druecken(knopf)
            Thread.sleep(forTimeInterval: 2)
        }
        let ansehen = warte("^(Ansehen|View|Watch)$", 8)
        foto("wuensche-schon-da", ansehen == nil ? "kein „Ansehen“ nach dem Wunsch" : "", ok: ansehen != nil)
        // Die Liste: je Titel eine Zeile, „Meine Wünsche" vor „Von allen".
        let meine = warte("^(Meine Wünsche|My Requests)$", 4) != nil
        taste(.down, 3)
        foto("wuensche-liste", (meine ? "" : "„Meine Wünsche“ fehlt — ") + "Fokus: \(fokusName())", ok: meine)
        taste(.select)
        Thread.sleep(forTimeInterval: 1.5)
        foto("wuensche-loeschen-frage", "Fokus: \(fokusName())")
        if warte("^(Abbrechen|Cancel)$", 2) != nil { taste(.menu) }
        taste(.down, 5)
        foto("wuensche-liste-weiter", "Fokus: \(fokusName())")
        zurueck()
    }
}
