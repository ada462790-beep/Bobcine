// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest

// Am Fernseher, was mehr als eine App und einen gesunden Server braucht —
// siehe BobcineUITests/RegieRundgang.swift.

extension BobcineTVRundgang {

    private var abspielKnopf: String {
        "^(Ansehen|Weiterschauen|Fortsetzen|Weiter mit.*|Weiter bei.*|Abspielen|Nochmal ansehen|Play|Resume.*|Continue.*)$"
    }

    private func start(_ name: String = "startseite") -> Bool {
        let da = warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 60) != nil
        Thread.sleep(forTimeInterval: 4)
        pruefe(name, da, da ? "" : "keine Startseite nach der Anmeldung")
        if !da { berichtAnhaengen() }
        return da
    }

    /// Über „Filme" zu einem Titel und ihn abspielen.
    private func filmAnsehen(_ titel: String, _ name: String) -> Bool {
        guard reiter(name + "-filme", "^(Filme|Movies|Films)$") else { return false }
        // Das Raster kennt nur, was in der Nähe ist.
        for _ in 0..<6 where element("^\(titel).*") == nil { taste(.down) }
        guard schritt(name + "-film", "^\(titel).*") else { return false }
        return schritt(name + "-player", abspielKnopf, warten: 10)
    }

    /// Mitten im Film ist der Server weg.
    func testRegieServerWeg() throws {
        try regieNoetig()
        geraet = "appletv-server-weg"
        ueberLeitung()
        starten()
        guard start() else { return }
        guard filmAnsehen("Interstellar", "vorher") else {
            XCTFail("kein Film")
            berichtAnhaengen()
            return
        }
        regie("/leitung?art=weg")
        let meldung = "(?s).*(Wiedergabe ist abgebrochen|nicht erreichbar|Playback stopped|isn.t reachable|can.t be reached).*"
        // Vorspulen, damit nichts Gepuffertes mehr da ist.
        for _ in 0..<12 { taste(.right) }
        let gesagt = bis(150, alle: 3) { element(meldung) != nil }
        pruefe("server-weg", gesagt, gesagt ? (element(meldung)?.label ?? "") : "kein Wort dazu, dass der Server weg ist")
        taste(.select)
        Thread.sleep(forTimeInterval: 2)
        foto("server-weg-zu", "Fokus: \(fokusName())")
        if element(meldung) != nil { taste(.menu) }
        _ = reiter("server-weg-serien", "^(Serien|Shows|TV Shows)$")
        Thread.sleep(forTimeInterval: 10)
        foto("server-weg-serien-spaeter", "Fokus: \(fokusName())")
        regie("/leitung?art=normal")
        if let nochmal = warte("^(Nochmal versuchen|Try Again)$", 4) { druecken(nochmal) }
        pruefe("wieder-da", warte("^Breaking Bad.*", 25) != nil, "nach der Rückkehr sind die Serien da")
        berichtAnhaengen()
    }

    /// Von unterwegs über den öffentlichen Namen und das eigene Zertifikat.
    func testRegieUnterwegs() throws {
        try regieNoetig()
        geraet = "appletv-unterwegs"
        guard unterwegsStarten(erwartet: "^(Weiterschauen|Continue Watching)$") else { berichtAnhaengen(); return }
        if filmAnsehen("Interstellar", "film") {
            foto("spielt")
            Thread.sleep(forTimeInterval: 5)
            foto("spielt-weiter")
            fernbedienung.press(.menu)
            Thread.sleep(forTimeInterval: 2)
            fernbedienung.press(.menu)
            Thread.sleep(forTimeInterval: 2)
        }
        // Von unterwegs gemeinsam mit jemandem zu Hause.
        beitretenUndSteuern()
        berichtAnhaengen()
    }

    /// Kaltstart ohne Server; nach der Rückkehr ist man noch angemeldet.
    func testRegieOhneServer() throws {
        try regieNoetig()
        geraet = "appletv-ohne-server"
        ueberLeitung()
        starten()
        guard start() else { return }
        ohneServerDurchgehen(erwartet: "^(Startseite|Home)$")
        berichtAnhaengen()
    }

    /// Nina hat (zu Hause) gestartet; hier mit dem Code dazu, und Pause und
    /// Abspielen gelten in beide Richtungen.
    private func beitretenUndSteuern() {
        let code = regie("/zusammen/start?titel=Interstellar&ms=60000")["code"] as? String ?? ""
        guard reiter("suche", "^(Suche|Suchen|Search)$"),
              schritt("beitreten", "^(Sitzung beitreten|Join Session)$") else {
            XCTFail("kein Beitreten")
            return
        }
        for z in code.filter(\.isNumber) {
            guard let knopf = warte("^\(z)$", 4) else { break }
            fokussieren(knopf)
            taste(.select)
        }
        Thread.sleep(forTimeInterval: 12)
        foto("beigetreten", "Code \(code)")
        let dabei = regie("/zusammen/stand")["teilnehmer"] as? [[String: Any]] ?? []
        pruefe("beide-dabei", dabei.count == 2, "\(dabei.count) in der Sitzung")
        regie("/zusammen/pause")
        Thread.sleep(forTimeInterval: 3)
        foto("pause-von-dort")
        fernbedienung.press(.playPause)
        Thread.sleep(forTimeInterval: 3)
        let stand = regie("/zusammen/stand")["stand"] as? [String: Any]
        pruefe("weiter-von-hier", stand?["pausiert"] as? Bool == false, "Abspielen am Fernseher gilt auch dort: \(stand ?? [:])")
        regie("/zusammen/ende")
        Thread.sleep(forTimeInterval: 3)
        foto("beendet-von-dort", "Fokus: \(fokusName())")
    }

    /// Jemand hat gestartet, am Fernseher tritt man bei.
    func testRegieZuZweit() throws {
        try regieNoetig()
        geraet = "appletv-zu-zweit"
        starten()
        guard start() else { return }
        beitretenUndSteuern()
        berichtAnhaengen()
    }

    /// Ein Kind ausserhalb seiner Zeit: Der Player muss den Grund nennen.
    func testRegieKind() throws {
        try regieNoetig()
        geraet = "appletv-kind"
        regie("/kind?alter=12&fenster=zu")
        starten(erststart: true)
        if warte("^(Profil hier wählen|Choose Profile Here)$", 45) != nil {
            _ = schritt("profile", "^(Profil hier wählen|Choose Profile Here)$")
        }
        guard let kim = warte("^Kim$", 10) else { pruefe("profilwahl", false, "kein Profil Kim"); return }
        druecken(kim)
        guard start() else { return }
        foto("bildschirmzeit")
        if filmAnsehen("Inception", "kind") {
            let gesperrt = warte("(?s).*(Pause|Bildschirmzeit|Für heute ist Schluss|Screen time|break|for today).*", 6) != nil
            pruefe("gesperrt", gesperrt, "der Grund steht da")
        }
        regie("/kind?alter=12")
        berichtAnhaengen()
    }

    /// Ein Profil mit PIN, diesmal mit der richtigen.
    func testRegiePin() throws {
        try regieNoetig()
        geraet = "appletv-pin"
        starten(erststart: true)
        if warte("^(Profil hier wählen|Choose Profile Here)$", 45) != nil {
            _ = schritt("profile", "^(Profil hier wählen|Choose Profile Here)$")
        }
        guard let leo = warte("^Leo$", 10) else { pruefe("profilwahl", false, "kein Profil Leo"); return }
        druecken(leo)
        let feld = app.secureTextFields.firstMatch
        guard feld.waitForExistence(timeout: 6) else { pruefe("pin", false, "keine PIN-Abfrage"); return }
        druecken(feld)
        Thread.sleep(forTimeInterval: 2)
        app.typeText("2580")
        foto("pin-tastatur")
        if let fertig = warte("^(Fertig|Done)$", 3) { druecken(fertig) }
        _ = start("angemeldet")
        berichtAnhaengen()
    }

    /// Eine Einladung am Fernseher einlösen.
    func testRegieEinladung() throws {
        try regieNoetig()
        geraet = "appletv-einladung"
        let code = regie("/einladung")["code"] as? String ?? ""
        starten(erststart: true)
        if warte("^(Profil hier wählen|Choose Profile Here)$", 45) != nil {
            _ = schritt("profile", "^(Profil hier wählen|Choose Profile Here)$")
        }
        guard schritt("formular", "^(Einladung einlösen|Redeem Invitation)$") else {
            XCTFail("kein Knopf für die Einladung")
            berichtAnhaengen()
            return
        }
        for (n, text) in [(0, code), (1, "Oma")] {
            // „Weiter" auf der Tastatur springt gleich ins nächste Feld.
            if !app.keyboards.firstMatch.exists {
                let feld = app.textFields.element(boundBy: n)
                guard feld.waitForExistence(timeout: 5) else { pruefe("feld-\(n)", false, "Feld fehlt"); return }
                druecken(feld)
                Thread.sleep(forTimeInterval: 2)
            }
            guard tippen(text) else { pruefe("tastatur-\(n)", false, "Tastatur nicht offen"); return }
            if let fertig = warte("^(Fertig|Done|Weiter|Next|Continue)$", 3) { druecken(fertig) }
            Thread.sleep(forTimeInterval: 2)
        }
        // Die PIN ist freiwillig: ihre Tastatur gleich wieder zu.
        if app.keyboards.firstMatch.exists, let fertig = warte("^(Fertig|Done)$", 3) { druecken(fertig) }
        Thread.sleep(forTimeInterval: 2)
        foto("ausgefuellt", "Fokus: \(fokusName())")
        if let los = warte("^(Einlösen|Redeem)$", 4) { druecken(los) }
        _ = start("angemeldet")
        berichtAnhaengen()
    }

    /// Der Fernseher auf Englisch.
    func testRegieEnglisch() throws {
        try regieNoetig()
        geraet = "appletv-englisch"
        regie("/sprache?name=Admin&id=en-GB")
        starten(sprache: "en-GB")
        if start() {
            for (name, muster) in [("movies", "^(Movies|Films)$"), ("shows", "^((TV )?Shows|TV Programmes)$"), ("watchlist", "^Watchlist$"),
                                   ("search", "^Search$"), ("me", "^(Me|Profile|Admin.*)$")] {
                _ = reiter(name, muster)
            }
            for n in 1...4 { taste(.down, 6); foto("me-\(n)", "Fokus: \(fokusName())") }
            if reiter("movies-again", "^(Movies|Films)$"), schritt("film", "^Inception.*") {
                taste(.down, 2)
                foto("film-down")
            }
        }
        regie("/sprache?name=Admin&id=")
        berichtAnhaengen()
    }
}
