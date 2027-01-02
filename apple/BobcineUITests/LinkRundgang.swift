// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest

// Jemand, der noch nie zu Hause war, tippt auf den Link aus einer Nachricht:
// eine App ohne jeden Server, ein echter Server mit selbst ausgestelltem
// Zertifikat unter einem öffentlichen Namen (tools/simulator/
// einladung_labor.py), und der Link geht wirklich durch das System
// (`simctl openurl`, am Mac `open`). Ohne Test-Anmeldung, darum auch im
// Release-Bau. simulator.yml löscht das Gerät vor jedem dieser Gänge.

extension BobcineRundgang {

    private var linkGeraet: String {
        #if os(macOS)
        return "mac"
        #else
        return ProcessInfo.processInfo.environment["SIMULATOR_UDID"] ?? "booted"
        #endif
    }

    private var ersterBildschirm: String { "^(Verbinden|Connect)$" }
    private var frage: String { "^(Mit diesem Server verbinden\\?|Connect to This Server\\?)$" }
    private var startseite: String { "^(Startseite|Home|Weiterschauen|Continue Watching|Neu hinzugefügt|Recently Added)$" }

    /// Ohne Testnamen und Testserver: die App, wie sie jemand öffnet.
    private func appOeffnen() {
        app.launchEnvironment = ["BOBCINE_TEST_STEUERUNG": "1"]
        app.launchArguments = ["-AppleLanguages", "(de-CH)", "-AppleLocale", "de_CH"]
        #if os(macOS)
        app.launchArguments += ["-ApplePersistenceIgnoreState", "YES"]
        #endif
        app.launch()
    }

    /// Auf den Link tippen: Das System fragt „In Bobcine öffnen?" nach.
    private func linkTippen() {
        let a = regie("/labor/oeffnen?geraet=\(linkGeraet)")
        XCTAssertEqual(a["status"] as? Int, 0, "\(a["ausgabe"] ?? "")")
        #if os(iOS)
        let federbrett = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let oeffnen = federbrett.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "^(Öffnen|Open)$")).firstMatch
        if oeffnen.waitForExistence(timeout: 10) { oeffnen.tap() }
        #endif
        Thread.sleep(forTimeInterval: 2)
    }

    /// Ein Eingabefeld füllen — auch, wenn noch etwas darin steht.
    private func fuellen(_ feld: XCUIElement, _ text: String) {
        guard feld.waitForExistence(timeout: 8) else { XCTFail("kein Feld für „\(text.prefix(12))“"); return }
        #if os(macOS)
        feld.click()
        feld.typeKey("a", modifierFlags: .command)
        #else
        feld.tap()
        if let alt = feld.value as? String, !alt.isEmpty, alt != feld.placeholderValue {
            feld.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: alt.count))
        }
        #endif
        feld.typeText(text)
    }

    /// Ein Film spielt: Die Zeit läuft.
    private func filmSpielt(_ name: String) {
        #if os(iOS)
        guard suchen("Interstellar"), let karte = warte("^Interstellar.*", 15) else { _ = pruefe(name, false, "kein Weg zum Film"); return }
        druecken(karte)
        guard let ansehen = warte(abspielenMuster, 15) else { _ = pruefe(name, false, "kein Knopf zum Ansehen"); return }
        druecken(ansehen)
        Thread.sleep(forTimeInterval: 10)
        let a = stelle()
        Thread.sleep(forTimeInterval: 4)
        let b = stelle()
        pruefe(name, a != nil && b != nil && a != b, "\(a ?? "–") → \(b ?? "–")")
        playerSchliessen()
        #else
        guard bereich("filme", "^(Filme|Movies|Films)$"), let karte = warte("^Interstellar(, .*)?$", 15) else { _ = pruefe(name, false, "kein Weg zum Film"); return }
        druecken(karte)
        guard let ansehen = warte(abspielenMuster, 15) else { _ = pruefe(name, false, "kein Knopf zum Ansehen"); return }
        druecken(ansehen)
        Thread.sleep(forTimeInterval: 10)
        foto(name)
        Thread.sleep(forTimeInterval: 4)
        foto(name + "-weiter")
        app.typeKey("w", modifierFlags: .command)
        #endif
    }

    /// Beenden, neu öffnen: noch angemeldet, von unterwegs.
    private func neuStarten(_ name: String) {
        app.terminate()
        Thread.sleep(forTimeInterval: 2)
        appOeffnen()
        pruefe(name, warte(startseite, 40) != nil, "nach dem Neustart noch angemeldet")
    }

    /// „Neues Handy von unterwegs anmelden": der Link, den es seit v0.1.72
    /// gibt. App läuft noch nicht, App läuft schon, verbinden, anmelden.
    func testRegieLinkNeuesGeraet() throws {
        try regieNoetig()
        geraet = (telefon ? "iphone" : linkGeraet == "mac" ? "mac" : "ipad") + "-link-geraet"
        pruefeLink(regie("/labor/geraet"))
        #if os(iOS)
        // Kalt: Die App wurde noch nie geöffnet.
        linkTippen()
        Thread.sleep(forTimeInterval: 6)
        app.activate()
        pruefe("kalt-frage", warte(frage, 20) != nil, "App noch nie geöffnet: Der Link fragt nach")
        if let nein = warte("^(Abbrechen|Cancel)$", 3) { druecken(nein) }
        app.terminate()
        #endif
        appOeffnen()
        pruefe("erster-bildschirm", warte(ersterBildschirm, 40) != nil, "eine App ohne Server")
        linkTippen()
        guard pruefe("frage", warte(frage, 15) != nil, "App offen: Der Link fragt nach") else { berichtAnhaengen(); return }
        alertKnopf("^(Verbinden|Connect)$")
        guard pruefe("anmelden", warte("^(Von unterwegs anmelden|Sign In Away from Home)$", 30) != nil,
                     "verbunden, der Server fragt nach Name und PIN") else { berichtAnhaengen(); return }
        fuellen(flaeche.textFields.firstMatch, "Admin")
        fuellen(flaeche.secureTextFields.firstMatch, testPasswortFest + "\n")
        pruefe("startseite", warte(startseite, 45) != nil, "angemeldet")
        filmSpielt("film")
        neuStarten("neustart")
        berichtAnhaengen()
    }

    /// Schon bei diesem Server angemeldet, mit der Adresse zu Hause — und
    /// dann der Link. So hat es der Besitzer wohl zuerst probiert.
    func testRegieLinkSchonZuHause() throws {
        try regieNoetig()
        geraet = (telefon ? "iphone" : linkGeraet == "mac" ? "mac" : "ipad") + "-link-zu-hause"
        pruefeLink(regie("/labor/geraet"))
        appOeffnen()
        guard vonHandAnmelden("127.0.0.1:8397") else { berichtAnhaengen(); return }
        linkTippen()
        guard pruefe("frage", warte(frage, 15) != nil, "angemeldet: Der Link fragt nach") else { berichtAnhaengen(); return }
        alertKnopf("^(Verbinden|Connect)$")
        Thread.sleep(forTimeInterval: 1)
        foto("gleich-danach")
        pruefe("danach", warte(startseite, 40) != nil, "weiter angemeldet")
        berichtAnhaengen()
    }

    // MARK: - Gemeinsames

    var testPasswortFest: String { ProcessInfo.processInfo.environment["BOBCINE_TEST_PASSWORT"] ?? "lumen-sim-2026" }

    private func pruefeLink(_ a: [String: Any]) {
        XCTAssertTrue((a["link"] as? String)?.hasPrefix("bobcine://verbinden?") == true, "kein Link: \(a)")
    }

    private func alertKnopf(_ muster: String) {
        let p = NSPredicate(format: "label MATCHES[c] %@ OR title MATCHES[c] %@", muster, muster)
        #if os(macOS)
        let blatt = fenster.sheets.firstMatch.buttons.matching(p).firstMatch
        let k = blatt.waitForExistence(timeout: 3) ? blatt : app.dialogs.firstMatch.buttons.matching(p).firstMatch
        if k.waitForExistence(timeout: 3) { k.click() } else { XCTFail("kein Knopf \(muster)") }
        #else
        let k = app.alerts.firstMatch.buttons.matching(p).firstMatch
        if k.waitForExistence(timeout: 5) { k.tap() } else { XCTFail("kein Knopf \(muster)") }
        #endif
    }

    /// Adresse, Profil, Passwort — mit den Fingern, ohne Test-Anmeldung.
    private func vonHandAnmelden(_ adresse: String) -> Bool {
        guard warte(ersterBildschirm, 40) != nil else { return pruefe("erster-bildschirm", false, "kein Adressfeld") }
        fuellen(flaeche.textFields.firstMatch, adresse + "\n")
        guard let ich = warte("^Admin$", 40) else { return pruefe("profilwahl", false, "keine Profilwahl") }
        druecken(ich)
        fuellen(flaeche.secureTextFields.firstMatch, testPasswortFest + "\n")
        return pruefe("zu-hause", warte(startseite, 45) != nil, "zu Hause angemeldet")
    }
}
