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

    /// Zu einem Reiter oben: erst hinauf zur Leiste, dann hin.
    @discardableResult
    private func reiter(_ name: String, _ muster: String) -> Bool {
        taste(.menu)
        Thread.sleep(forTimeInterval: 1)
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
        if let wer {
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

        // Ich › Server wechseln: die Liste mit „Zu Hause" und „Unterwegs".
        if reiter("ich", "^(Ich|Me|Profil|Profile|Admin.*)$"),
           schritt("serverliste", "^(Server wechseln|Switch Server).*", warten: 3) {
            let zuHause = warte(".*(Zu Hause|At home).*", 4)
            foto("serverliste-wege", zuHause == nil ? "keine zwei Adressen in der Karte" : "", ok: zuHause != nil)
            // Wieder hinein: derselbe Server, die Anmeldung bleibt.
            taste(.select)
            Thread.sleep(forTimeInterval: 4)
            foto("serverliste-wieder-drin")
        }

        // Ich › Konto löschen: für den Besitzer ausgegraut, mit dem Grund.
        if reiter("ich-konto", "^(Ich|Me|Profil|Profile|Admin.*)$") {
            for _ in 0..<12 where warte("^(Meine Geräte|My Devices)$", 1).map({ !$0.hasFocus }) ?? true {
                taste(.down)
            }
            taste(.down, 2)
            foto("konto-loeschen")
        }
        berichtAnhaengen()
    }

    func testRundgang() {
        geraet = "appletv"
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

        if reiter("filme", "^(Filme|Movies)$") {
            if schritt("film-inception", "^Inception.*") {
                taste(.down, 2)
                foto("film-inception-unten")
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

        if reiter("suche", "^(Suche|Suchen|Search)$") {
            // Tippen mit der Bildschirmtastatur lässt der Rundgang aus;
            // das Foto zeigt, ob Suchfeld und Tastatur erreichbar sind.
            taste(.down)
            foto("suche-tastatur")
        }

        if reiter("ich", "^(Ich|Me|Profil|Profile|Admin.*)$") {
            taste(.down, 3)
            foto("ich-runter")
            if schritt("filmreihen", "^(Filmreihen|Franchises|Collections)$") {
                _ = schritt("filmreihe-dark-knight", ".*Dark Knight.*")
                zurueck()
                zurueck()
            }
            wuensche()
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
                    zurueck()
                }
            }
        }
        berichtAnhaengen()
    }

    /// Wünsche: die Seite, dann „Inception" wünschen. Das steht in der
    /// Bibliothek, also antwortet der Server mit 409 „schon_da", und die
    /// Seite zeigt „Ansehen" — das geht ohne Netz. Vorschläge von TMDb
    /// gibt es im Simulator nicht (kein Schlüssel); dann wünscht „Fertig"
    /// den Text gleich.
    private func wuensche() {
        guard schritt("wuensche", "^(Wünsche|Wishes|Requests)$") else { return }
        let feld = app.textFields.firstMatch
        guard feld.waitForExistence(timeout: 5) else {
            foto("wuensche-feld", "kein Eingabefeld", ok: false)
            zurueck()
            return
        }
        druecken(feld)
        Thread.sleep(forTimeInterval: 2)
        app.typeText("Inception")
        Thread.sleep(forTimeInterval: 1)
        foto("wuensche-tastatur")
        // „\n" schickt ab (onSubmit), die Tastatur bleibt aber offen —
        // „Fertig" schliesst sie, dann ist die Seite wieder zu sehen.
        app.typeText("\n")
        Thread.sleep(forTimeInterval: 2)
        let fertig = app.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Fertig|Done)$")).firstMatch
        if fertig.exists { druecken(fertig) }
        Thread.sleep(forTimeInterval: 2)
        let ansehen = warte("^(Ansehen|View|Watch)$", 8)
        foto("wuensche-schon-da", ansehen == nil ? "kein „Ansehen“ nach dem Wunsch" : "", ok: ansehen != nil)
        if let ansehen {
            druecken(ansehen)
            Thread.sleep(forTimeInterval: 3)
            foto("wuensche-ansehen")
            zurueck()
        }
        zurueck()
    }
}
