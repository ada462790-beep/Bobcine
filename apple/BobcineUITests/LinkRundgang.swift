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
// Release-Bau. simulator.yml löscht das Gerät vor jedem dieser Gänge und führt
// den Namen auf eine öffentlich aussehende Adresse — darum laufen sie nur, wenn
// „test" mit testRegieLink beginnt, nicht im ganzen Rundgang.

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
        // Ein ausgelasteter Simulator fragt erst nach einer halben Minute, und
        // ein Tipp, während die Frage noch hereinfährt, geht verloren.
        let gefragt = oeffnen.waitForExistence(timeout: 45)
        print("[link] das System fragt: \(gefragt)")
        for _ in 0..<4 where oeffnen.exists {
            Thread.sleep(forTimeInterval: 1)
            if oeffnen.exists { oeffnen.tap() }
            _ = oeffnen.waitForNonExistence(timeout: 6)
        }
        #endif
        Thread.sleep(forTimeInterval: 2)
    }

    #if os(iOS)
    /// Kalt: Die App läuft nicht und wird allein vom Link geöffnet — der Test
    /// startet sie nicht selbst, sonst bewiese er nichts.
    private func linkKalt(_ name: String) -> Bool {
        linkTippen()
        let offen = app.wait(for: .runningForeground, timeout: 40)
        let bild = XCUIScreen.main.screenshot()
        foto(name + "-geoeffnet", "allein vom Link geöffnet: \(offen)", ok: offen, vorab: bild)
        XCTAssertTrue(offen, "der Link öffnet die App nicht")
        if !offen { app.activate() }
        return offen
    }
    #endif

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
        // Gleich nach dem Anmelden geht auf einem ausgelasteten Simulator ein
        // Tipp auf den Reiter verloren.
        Thread.sleep(forTimeInterval: 4)
        guard suchen("Interstellar") || suchen("Interstellar"), let karte = warte("^Interstellar.*", 15) else { _ = pruefe(name, false, "kein Weg zum Film"); return }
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
        // Steht die Zertifikatsprüfung des Simulators (simulator.yml), kommt die
        // App erst danach von selbst hinein. Wie lange es dauerte, steht dabei.
        let beginn = Date(), da = warte(startseite, 120) != nil
        pruefe(name, da, "nach dem Neustart noch angemeldet (\(Int(Date().timeIntervalSince(beginn))) s)")
    }

    /// „Neues Handy von unterwegs anmelden": der Link, den es seit v0.1.72
    /// gibt. App läuft noch nicht, App läuft schon, verbinden, anmelden.
    func testRegieLinkNeuesGeraet() throws {
        try regieNoetig()
        geraet = (telefon ? "iphone" : linkGeraet == "mac" ? "mac" : "ipad") + "-link-geraet"
        pruefeLink(regie("/labor/geraet"))
        #if os(iOS)
        // Kalt: Die App wurde noch nie geöffnet.
        _ = linkKalt("kalt")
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
        pruefe("startseite", warte(startseite, 120) != nil, "angemeldet")
        filmSpielt("film")
        neuStarten("neustart")
        berichtAnhaengen()
    }

    // MARK: - Die Einladung: ein Link für alles

    private var linkName: String { telefon ? "iphone" : linkGeraet == "mac" ? "mac" : "ipad" }

    /// Jeder Name nur einmal: Derselbe Gang läuft auch mehrmals gegen
    /// denselben Server.
    private func kuerzel(_ e: [String: Any]) -> String { String((e["code"] as? String ?? "").suffix(4)) }

    /// Gefragt wird immer, und mit der Adresse.
    private func bestaetigen(_ name: String, mehr: String? = nil) -> Bool {
        let gefragt = warte(frage, 20) != nil
        func steht(_ t: String) -> Bool {
            #if os(macOS)
            let p = NSPredicate(format: "value CONTAINS %@ OR label CONTAINS %@", t, t)
            return fenster.descendants(matching: .staticText).matching(p).firstMatch.exists || app.dialogs.staticTexts.matching(p).firstMatch.exists
            #else
            return app.alerts.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", t)).firstMatch.exists
            #endif
        }
        let da = gefragt && steht("bobcine.example.org:8397") && (mehr.map(steht) ?? true)
        guard pruefe(name, da, "gefragt wird, bevor etwas verbunden ist" + (mehr.map { " („\($0)“)" } ?? "")) else { return false }
        alertKnopf("^(Verbinden|Connect)$")
        return true
    }

    /// Name und PIN. Der Code steht schon da, und dass es eine PIN braucht, auch.
    private func formular(_ vorn: String, name: String, code: String) -> Bool {
        let feld = app.textFields["einladung-code"].firstMatch
        let da = feld.waitForExistence(timeout: 40)
        let ende = Date().addingTimeInterval(4)
        while da, (feld.value as? String) != code, Date() < ende { Thread.sleep(forTimeInterval: 0.3) }
        let steht = da && (feld.value as? String) == code
        let pflicht = warte("^(Mindestens vier Ziffern\\. Du bist nicht im Heimnetz|At least four digits\\. You.re not on).*", 3) != nil
        guard pruefe(vorn + "-formular", steht && pflicht, "der Code steht schon da: \(steht), die PIN-Pflicht auch: \(pflicht)") else { return false }
        fuellen(app.textFields["einladung-name"].firstMatch, name)
        let los = NSPredicate(format: "label MATCHES[c] %@ OR title MATCHES[c] %@", "^(Loslegen|Get Started|Start)$", "^(Loslegen|Get Started|Start)$")
        XCTAssertFalse(app.buttons.matching(los).firstMatch.isEnabled, "ohne PIN geht es nicht weiter")
        fuellen(app.secureTextFields["einladung-pin"].firstMatch, "4711")
        foto(vorn + "-ausgefuellt")
        app.secureTextFields["einladung-pin"].firstMatch.typeText("\n")
        Thread.sleep(forTimeInterval: 1)
        // Die Eingabetaste der Zifferntastatur gibt es nicht überall.
        let k = app.buttons.matching(los).firstMatch
        if k.exists, k.isEnabled { druecken(k) }
        return true
    }

    /// (a) Der Link, angetippt, in einer App ohne jeden Server — bis zum Film.
    func testRegieLinkEinladung() throws {
        try regieNoetig()
        geraet = linkName + "-link-einladung"
        let e = regie("/labor/einladung")
        pruefeLink(e)
        #if os(macOS)
        appOeffnen()
        _ = warte(ersterBildschirm, 40)
        linkTippen()
        #else
        _ = linkKalt("kalt")
        #endif
        guard bestaetigen("frage") else { berichtAnhaengen(); return }
        guard formular("link", name: "Lina \(linkName) \(kuerzel(e))", code: e["code"] as? String ?? "") else { berichtAnhaengen(); return }
        pruefe("startseite", warte(startseite, 120) != nil, "neues Profil, gleich angemeldet")
        filmSpielt("film")
        neuStarten("neustart")
        let profile = regie("/labor/profile")["profile"] as? [String] ?? []
        pruefe("profil", profile.contains("Lina \(linkName) \(kuerzel(e))"), "beim Server gibt es das Profil")
        berichtAnhaengen()
    }

    /// (b) Die ganze Nachricht kopiert, „Einladung einfügen", fertig.
    func testRegieLinkNachricht() throws {
        try regieNoetig()
        geraet = linkName + "-link-nachricht"
        let e = regie("/labor/einladung")
        appOeffnen()
        guard let knopf = warte("^einladung-einfuegen$", 40) else { _ = pruefe("erster-bildschirm", false, "kein Knopf „Einladung einfügen“"); return }
        foto("erster-bildschirm")
        // Erst etwas anderes in der Ablage: Ein Feld geht auf, und der Inhalt
        // steht nicht darin.
        kopieren("text=Kommst du heute")
        einfuegenTippen(knopf)
        #if os(macOS)
        let feld = fenster.sheets.firstMatch.textViews.firstMatch
        #else
        let feld = app.textViews.firstMatch
        #endif
        pruefe("leeres-feld", feld.waitForExistence(timeout: 10) && ((feld.value as? String) ?? "").isEmpty, "nichts Brauchbares kopiert: ein leeres Feld zum Einsetzen")
        fuellen(feld, "Kommst du heute?")
        if let weiter = warte("^(Weiter|Continue)$", 3) { druecken(weiter) }
        pruefe("keine-einladung", warte("^(Darin ist keine Einladung|There.s no Bobcine invitation).*", 5) != nil, "es steht da, was fehlt")
        #if os(iOS)
        // Ein Link, während noch ein Blatt offen ist: Die Frage kommt trotzdem.
        linkTippen()
        pruefe("frage-trotz-blatt", warte(frage, 15) != nil, "der Link fragt auch, wenn ein Blatt offen war")
        alertKnopf("^(Abbrechen|Cancel)$")
        #else
        if let ab = warte("^(Abbrechen|Cancel)$", 3) { druecken(ab) }
        #endif
        Thread.sleep(forTimeInterval: 1)
        kopieren("was=nachricht")
        if let knopf = warte("^einladung-einfuegen$", 10) { einfuegenTippen(knopf) }
        guard bestaetigen("frage") else { berichtAnhaengen(); return }
        guard formular("nachricht", name: "Milo \(linkName) \(kuerzel(e))", code: e["code"] as? String ?? "") else { berichtAnhaengen(); return }
        pruefe("startseite", warte(startseite, 120) != nil, "aus der Nachricht hinein")
        neuStarten("neustart")
        berichtAnhaengen()
    }

    /// Schon bei einem anderen Server angemeldet: Die Anmeldung dort bleibt.
    func testRegieLinkAndererServer() throws {
        try regieNoetig()
        geraet = linkName + "-link-anderer"
        let e = regie("/labor/einladung")
        appOeffnen()
        guard vonHandAnmelden("127.0.0.1:8097") else { berichtAnhaengen(); return }
        linkTippen()
        guard bestaetigen("frage", mehr: "bleibt.") else { berichtAnhaengen(); return }
        guard formular("anderer", name: "Nora \(linkName) \(kuerzel(e))", code: e["code"] as? String ?? "") else { berichtAnhaengen(); return }
        pruefe("startseite", warte(startseite, 120) != nil, "beim neuen Server angemeldet")
        berichtAnhaengen()
    }

    /// Schon bei diesem Server angemeldet, mit der Adresse zu Hause — und
    /// dann der Link. So hat es der Besitzer wohl zuerst probiert.
    func testRegieLinkSchonZuHause() throws {
        try regieNoetig()
        geraet = linkName + "-link-zu-hause"
        pruefeLink(regie("/labor/geraet"))
        appOeffnen()
        guard vonHandAnmelden("127.0.0.1:8397") else { berichtAnhaengen(); return }
        linkTippen()
        guard bestaetigen("frage") else { berichtAnhaengen(); return }
        pruefe("gesagt", warte("^(Dieses Gerät ist schon angemeldet|This Device Is Already Signed In)$", 30) != nil, "es steht da, was los ist")
        alertKnopf("^(Verstanden|Got It|OK)$")
        pruefe("danach", warte(startseite, 20) != nil, "weiter angemeldet")
        // Und mit einer Einladung: ein neues Profil nur nach dem Abmelden.
        let e = regie("/labor/einladung")
        linkTippen()
        guard bestaetigen("einladung-frage") else { berichtAnhaengen(); return }
        pruefe("abmelden-frage", warte("^(Einladung erhalten|Invitation Received)$", 30) != nil, "erst fragen, dann abmelden")
        alertKnopf("^(Abmelden und einlösen|Sign Out and Redeem)$")
        let feld = app.textFields["einladung-code"].firstMatch
        pruefe("danach-formular", feld.waitForExistence(timeout: 30) && feld.value as? String == e["code"] as? String, "danach das Formular mit dem Code")
        berichtAnhaengen()
    }

    /// Was schiefgehen kann, steht verständlich da.
    func testRegieLinkFehler() throws {
        try regieNoetig()
        geraet = linkName + "-link-fehler"
        appOeffnen()
        _ = warte(ersterBildschirm, 40)
        let e = regie("/labor/verbraucht")
        linkTippen()
        if bestaetigen("benutzt-frage"), formular("benutzt", name: "Otto", code: e["code"] as? String ?? "") {
            pruefe("benutzt", warte("^(Diese Einladung wurde schon benutzt|This invitation has already been used).*", 20) != nil, "die Einladung ist schon benutzt")
        }
        if let ab = warte("^(Abbrechen|Cancel)$", 3) { druecken(ab) }
        regie("/labor/falsch")
        linkTippen()
        if bestaetigen("zertifikat-frage") {
            pruefe("zertifikat", warte("^(Verbunden wurde nichts|Nothing was connected).*", 25) != nil, "falsches Zertifikat: nichts verbunden")
        }
        regie("/labor/einladung")
        regie("/labor/aus")
        addTeardownBlock { [weak self] in self?.regie("/labor/an") }
        linkTippen()
        if bestaetigen("weg-frage") {
            pruefe("weg", warte(".*(antwortet gerade nicht|responding right now).*", 30) != nil, "der Server ist aus")
        }
        berichtAnhaengen()
    }

    /// Der neue Link in einer App, die „einladung" darin noch nicht kennt: Sie
    /// verbindet wenigstens. Nur für den Bau einer früheren Fassung.
    func testRegieLinkAlteApp() throws {
        try regieNoetig()
        geraet = linkName + "-link-alte-app"
        pruefeLink(regie("/labor/einladung"))
        appOeffnen()
        _ = warte(ersterBildschirm, 40)
        linkTippen()
        guard pruefe("frage", warte(frage, 15) != nil, "fragt nach") else { berichtAnhaengen(); return }
        alertKnopf("^(Verbinden|Connect)$")
        pruefe("verbunden", warte("^(Von unterwegs anmelden|Sign In Away from Home)$", 30) != nil, "verbunden, der Code lässt sich von Hand eintippen")
        berichtAnhaengen()
    }

    /// Etwas in die Ablage des Geräts legen. Auf einem ausgelasteten Rechner
    /// scheitert das manchmal — dann läge nichts darin, und der Gang bewiese
    /// etwas anderes.
    private func kopieren(_ was: String) {
        for _ in 0..<4 {
            if regie("/labor/ablage?geraet=\(linkGeraet)&\(was)")["status"] as? Int == 0 { return }
            Thread.sleep(forTimeInterval: 3)
        }
        XCTFail("die Ablage liess sich nicht füllen")
    }

    /// Tippen und erlauben. Im Simulator geht ein Tipp manchmal verloren (das
    /// Protokoll der App kennt ihn dann nicht): noch einmal, wie ein Mensch.
    private func einfuegenTippen(_ knopf: XCUIElement) {
        druecken(knopf)
        #if os(iOS)
        if einsetzenErlauben() || app.textViews.firstMatch.exists || app.alerts.firstMatch.waitForExistence(timeout: 5) { return }
        print("[link] der Tipp auf „Einladung einfügen“ kam nicht an")
        if knopf.exists { druecken(knopf) }
        einsetzenErlauben()
        #endif
    }

    /// „Bobcine möchte einsetzen": erlauben, wie ein Mensch.
    @discardableResult
    private func einsetzenErlauben() -> Bool {
        var gefragt = false
        defer { Thread.sleep(forTimeInterval: 1) }
        #if os(iOS)
        let federbrett = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let p = NSPredicate(format: "label MATCHES[c] %@", "^(Einsetzen erlauben|Einfügen erlauben|Allow Paste)$")
        let ja = federbrett.buttons.matching(p).firstMatch
        gefragt = ja.waitForExistence(timeout: 8)
        if gefragt { ja.tap() }
        #endif
        return gefragt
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
        guard k.waitForExistence(timeout: 5) else { return XCTFail("kein Knopf \(muster)") }
        k.tap()
        // Steht dieselbe Frage noch da, ging der Tipp im Simulator verloren; ob
        // er ankam, sagt das Protokoll der App (spur-….txt).
        if !k.waitForNonExistence(timeout: 8) {
            print("[link] „\(k.label)“ steht noch da — noch einmal")
            if k.exists { k.tap() }
        }
        #endif
    }

    /// Adresse, Profil, Passwort — mit den Fingern, ohne Test-Anmeldung.
    private func vonHandAnmelden(_ adresse: String) -> Bool {
        guard warte(ersterBildschirm, 40) != nil else { return pruefe("erster-bildschirm", false, "kein Adressfeld") }
        fuellen(flaeche.textFields.firstMatch, adresse + "\n")
        guard let ich = warte("^Admin$", 40) else { return pruefe("profilwahl", false, "keine Profilwahl") }
        druecken(ich)
        fuellen(flaeche.secureTextFields.firstMatch, testPasswortFest + "\n")
        return pruefe("zu-hause", warte(startseite, 120) != nil, "zu Hause angemeldet")
    }
}
