// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest

// Was im gewöhnlichen Rundgang nie vorkam, weil es dazu mehr als eine App und
// einen gesunden Server braucht: eine langsame oder abgerissene Leitung, ein
// Mitschauer, ein Kinderprofil mit Bildschirmzeit, eine Einladung. Die Regie
// (tools/simulator/regie.py) spielt das dazu; simulator.yml startet sie und
// setzt REGIE.

private let prozentMuster = "^(Wird geladen, \\d+ Prozent|Downloading, \\d+ percent).*"
private let ladenMuster = "^(Herunterladen|Download)$"
private let nochmalMuster = "^(Der Download hat nicht geklappt|The download didn.t work|Download failed).*"
private let geladenMuster = "^(Heruntergeladen|Downloaded).*"

extension BobcineRundgang {

    // MARK: - Downloads

    /// Der Stand am Download-Knopf, in Prozent.
    private func prozent() -> Int? {
        guard let e = element(prozentMuster), e.exists else { return nil }
        return Int(e.label.filter(\.isNumber))
    }

    /// Auf der Titelseite: herunterladen, wenn gefragt das Original.
    private func herunterladen(_ name: String) -> Bool {
        guard let knopf = warte(ladenMuster, 10) else { return pruefe(name, false, "kein Download-Knopf") }
        druecken(knopf)
        blattOriginal()
        return true
    }

    /// Im Blatt „Download" das Original wählen und loslegen. Am Mac sind die
    /// Stufen Auswahlknöpfe im Blatt, nicht Zeilen wie auf iPhone und iPad.
    private func blattOriginal() {
        #if os(macOS)
        let blatt = fenster.sheets.firstMatch
        guard blatt.waitForExistence(timeout: 6) else { return }
        // „Qualität, Original, Originaldatei, sofort · etwa 15 MB"
        let original = blatt.radioButtons.matching(NSPredicate(format: "label CONTAINS ', Original,'")).firstMatch
        if original.exists { original.click() }
        pruefe("original", original.exists && "\(original.value ?? "")" == "1", "das Original ist gewählt")
        foto("blatt")
        blattLosdruecken()
        #else
        if let original = warte("^Original.*", 5) {
            druecken(original)
            blattLosdruecken()
        }
        #endif
    }

    /// Der Knopf „Herunterladen" des Blatts, nicht der gleichnamige auf der
    /// Titelseite dahinter.
    private func blattLosdruecken() {
        let p = NSPredicate(format: "label MATCHES[c] %@ OR title MATCHES[c] %@", ladenMuster, ladenMuster)
        #if os(macOS)
        let los = fenster.sheets.firstMatch.buttons.matching(p).firstMatch
        if los.waitForExistence(timeout: 4) { los.click() }
        #else
        let los = app.navigationBars.buttons.matching(p).firstMatch
        if los.waitForExistence(timeout: 4) { los.tap() }
        #endif
        Thread.sleep(forTimeInterval: 1)
    }

    private func zuFilm(_ titel: String) -> Bool {
        let da = zuFilmGehen(titel)
        if !da { XCTFail("kein Weg zu „\(titel)“") }
        return da
    }

    private func zuFilmGehen(_ titel: String) -> Bool {
        #if os(macOS)
        guard bereich("filme", "^(Filme|Movies|Films)$") else { return false }
        let karte = "^\(titel)(, .*)?$"
        for _ in 0..<6 where warte(karte, 2) == nil { nachUnten() }
        return schritt("film-" + titel.lowercased(), karte)
        #else
        return suchen(titel) && seite("film-" + titel.lowercased(), "^\(titel).*", ziel: "^\(titel)$")
        #endif
    }

    private func zuDownloads(_ name: String) {
        #if os(iOS)
        if telefon {
            _ = bereich(name + "-ich", ichMuster)
            _ = schritt(name, "^Downloads(,.*)?$")
            return
        }
        #endif
        _ = bereich(name, "^Downloads$")
    }

    /// Prozente sehen, abbrechen, scheitern, nochmal, und was nach dem
    /// Beenden der App mitten im Laden dasteht.
    func testRegieDownload() throws {
        try regieNoetig()
        geraet = geraetName + "-download"
        ueberLeitung()
        starten()
        guard start() else { return }
        guard zuFilm("Matrix") else { berichtAnhaengen(); return }

        // Gedrosselt: 15 MB mit 350 KB/s sind eine gute halbe Minute.
        regie("/leitung?art=langsam&kb=350")
        if let da = warte(geladenMuster, 2) {
            // Von einem früheren Rundgang: erst weg damit.
            druecken(da)
            if let weg = warte("^(Download löschen|Delete Download)$", 4) { druecken(weg) }
            Thread.sleep(forTimeInterval: 2)
        }
        guard herunterladen("prozent") else { berichtAnhaengen(); return }
        _ = bis(40) { (prozent() ?? 0) > 2 }
        let erst = prozent()
        foto("prozent-erst", "\(erst.map(String.init) ?? "–") %", ok: erst != nil)
        _ = bis(40) { (prozent() ?? 0) > (erst ?? 0) }
        let dann = prozent()
        pruefe("prozent-dann", (dann ?? 0) > (erst ?? 0), "\(erst.map(String.init) ?? "–") → \(dann.map(String.init) ?? "–") %")

        // Abbrechen: ein Tipp auf den Knopf.
        if let e = element(prozentMuster) { druecken(e) }
        pruefe("abgebrochen", warte(ladenMuster, 10) != nil, "nach dem Abbrechen steht wieder „Download“ da")

        // Der Server antwortet mit einem Fehler: Das muss dastehen, und
        // „Nochmal" muss danach gehen.
        regie("/leitung?art=fehler&nur=/stream/")
        if herunterladen("fehler") {
            // Der Dienst des Systems, der im Hintergrund lädt, fängt am Mac nach
            // einem Abbruch manchmal erst nach einer halben Minute an.
            let los = Date()
            let da = warte(nochmalMuster, 90) != nil
            pruefe("gescheitert", da, String(format: "nach einem Fehler steht „Nochmal“ da, %.0f s", Date().timeIntervalSince(los)))
            zuDownloads("gescheitert-liste")
            pruefe("gescheitert-grund", warte("^(Hat nicht geklappt|Didn.t Work|Failed.*)$", 5) != nil, "die Liste nennt, was nicht klappte")
            regie("/leitung?art=normal")
            #if os(iOS)
            zurueck()
            #endif
            _ = bereich("nochmal", "^(Suchen|Suche|Search)$")
            if element(nochmalMuster) == nil { _ = zuFilm("Matrix") }
            if let nochmal = warte(nochmalMuster, 6) {
                druecken(nochmal)
                blattOriginal()
            }
            pruefe("nochmal-geladen", warte(geladenMuster, 60) != nil, "der zweite Versuch lädt")
        }

        // Löschen und noch einmal, diesmal reisst die Leitung mitten drin ab.
        loeschenAufTitelseite()
        regie("/leitung?art=abriss&nach=4000")
        if herunterladen("abriss") {
            _ = bis(25) { element(geladenMuster) != nil || element(nochmalMuster) != nil }
            let zustand = element(geladenMuster) != nil ? "geladen" : element(nochmalMuster) != nil ? "Nochmal"
                : "lädt weiter, \(prozent().map(String.init) ?? "–") %"
            foto("abriss", zustand)
            regie("/leitung?art=normal")
            // Entweder nimmt das System den Faden selbst wieder auf, oder es
            // steht „Nochmal" da. Hängen bleiben darf es nicht.
            let fertig = bis(120) { element(geladenMuster) != nil || element(nochmalMuster) != nil }
            pruefe("abriss-danach", fertig, element(geladenMuster) != nil ? "geladen" : "Nochmal: \(element(nochmalMuster) != nil)")
            if let nochmal = element(nochmalMuster) {
                druecken(nochmal)
                blattOriginal()
                pruefe("abriss-nochmal", warte(geladenMuster, 60) != nil, "nach dem Abriss lädt es beim zweiten Mal")
            }
        }

        // Die App mitten im Laden beenden.
        loeschenAufTitelseite()
        regie("/leitung?art=langsam&kb=350")
        if herunterladen("beendet") {
            _ = bis(40) { (prozent() ?? 0) > 8 }
            foto("beendet-vorher", "\(prozent().map(String.init) ?? "–") %")
            app.terminate()
            Thread.sleep(forTimeInterval: 6)
            app.launch()
            guard start("beendet-start") else { return }
            zuDownloads("beendet-liste")
            regie("/leitung?art=normal")
            let fertig = "^(.*Matrix löschen|Delete .*Matrix)$"
            let ruhe = bis(120) { element(fertig) != nil }
            let gescheitert = element("^(Hat nicht geklappt|Didn.t Work|Failed.*)$") != nil
            pruefe("beendet-danach", ruhe, gescheitert ? "steht als gescheitert da" : "ist fertig geladen")
        }
        // Aufräumen für den nächsten Gang.
        if let weg = warte("^(.*Matrix löschen|Delete .*Matrix)$", 4) {
            druecken(weg)
            if let ja = warte("^(Löschen|Delete)$", 4) { druecken(ja) }
        }
        berichtAnhaengen()
    }

    #if os(iOS)
    /// Mitten im Film aus dem Haus: Zu Hause antwortet niemand mehr, unter
    /// dem Namen von aussen schon. Der Film geht dort weiter, an derselben
    /// Stelle, ohne einen Tipp. Dann war die App im Hintergrund, und zu
    /// Hause antwortet wieder jemand: Er läuft immer noch.
    func testRegieWegwechsel() throws {
        try regieNoetig()
        geraet = geraetName + "-wegwechsel"
        regie("/aussen?name=bobcine.example.org:8097")
        addTeardownBlock { [weak self] in
            self?.regie("/leitung?art=normal")
            self?.regie("/aussen?name=")
        }
        ueberLeitung()
        starten()
        guard start() else { return }
        guard zuFilm("Interstellar"), let ansehen = warte(abspielenMuster, 8) else { berichtAnhaengen(); return }
        druecken(ansehen)
        Thread.sleep(forTimeInterval: 8)
        foto("zu-hause", ok: steuerungAbwarten())
        func laeuft(_ name: String, _ notiz: String) {
            var vor: String?, nach: String?
            let ok = bis(30, alle: 1) {
                vor = stelle()
                Thread.sleep(forTimeInterval: 3)
                nach = stelle()
                return vor != nil && nach != nil && vor != nach && !kennung("ohne-server").exists
            }
            pruefe(name, ok, "\(vor ?? "–") → \(nach ?? "–"), \(notiz)")
        }
        regie("/leitung?art=verworfen")
        springeAuf(0.4)  // dort ist nichts gepuffert
        laeuft("unterwegs", "ohne einen Tipp weiter, über den Namen von aussen")
        XCUIDevice.shared.press(.home)
        Thread.sleep(forTimeInterval: 15)
        regie("/leitung?art=normal")
        app.activate()
        Thread.sleep(forTimeInterval: 3)
        _ = steuerungAbwarten()
        abspielen(true)
        springeAuf(0.7)
        laeuft("wieder-vorn", "nach dem Hintergrund, zu Hause wieder erreichbar")
        playerSchliessen()
        berichtAnhaengen()
    }

    /// Im Zug: Ohne Server einen Download schauen, und mitten im Film kommt
    /// das Netz zurück. Die App verbindet sich — der Film läuft weiter.
    func testRegieOfflineFilm() throws {
        try regieNoetig()
        geraet = geraetName + "-offline-film"
        ueberLeitung()
        starten()
        guard start() else { return }
        guard zuFilm("Interstellar") else { berichtAnhaengen(); return }
        if element(geladenMuster) == nil { _ = herunterladen("laden") }
        pruefe("geladen", warte(geladenMuster, 120) != nil, "der Film liegt auf dem Gerät")
        app.terminate()
        regie("/leitung?art=weg")
        app.launchEnvironment = ["BOBCINE_TEST_STEUERUNG": "1"]
        app.launch()
        guard let downloads = warte("^(Zu den Downloads|Go to Downloads)$", 20) else {
            XCTFail("keine Seite ohne Server")
            berichtAnhaengen()
            return
        }
        druecken(downloads)
        foto("downloads")
        guard let film = warte("^(?!.*(löschen|Delete)).*Interstellar.*", 8) else { XCTFail("kein Download in der Liste"); berichtAnhaengen(); return }
        druecken(film)
        Thread.sleep(forTimeInterval: 3)
        let erst = stelle()
        foto("spielt-ohne-server", ok: erst != nil)
        regie("/leitung?art=normal")
        // Spätestens nach ein paar Sekunden ist die App wieder verbunden.
        // (Nicht „Matrix": Die dauert hier nur zehn Sekunden.)
        Thread.sleep(forTimeInterval: 20)
        let dann = stelle()
        pruefe("spielt-nach-der-rueckkehr", erst != nil && dann != nil && erst != dann, "\(erst ?? "–") → \(dann ?? "–")")
        playerSchliessen()
        foto("danach")
        if let zu = warte("^(Schliessen|Close)$", 4) { druecken(zu) }
        pruefe("drin", warte("^(Startseite|Home|Weiterschauen|Continue Watching)$", 10) != nil, "dahinter steht die Startseite")
        berichtAnhaengen()
    }
    #endif

    private func loeschenAufTitelseite() {
        guard let e = warte(geladenMuster, 3) else { return }
        druecken(e)
        #if os(macOS)
        Thread.sleep(forTimeInterval: 1)
        app.typeKey(.downArrow, modifierFlags: [])
        app.typeKey(.return, modifierFlags: [])
        #else
        if let ja = warte("^(Download löschen|Delete Download)$", 5) { druecken(ja) }
        #endif
        _ = warte(ladenMuster, 6)
    }

    // MARK: - Server fällt aus

    /// Kaltstart ohne Server, und einer, der bei offener Seite verschwindet.
    func testRegieOhneServer() throws {
        try regieNoetig()
        geraet = geraetName + "-ohne-server"
        ueberLeitung()
        starten()
        guard start() else { return }
        ohneServerDurchgehen(erwartet: "^(Startseite|Home|Weiterschauen|Continue Watching)$")

        // Bei offener Seite: ein Bereich, der noch nicht geladen ist.
        regie("/leitung?art=verworfen")
        let beginn = Date()
        _ = bereich("offen-serien", "^(Serien|Shows|TV Shows)$")
        let hinweis = bis(20, alle: 0.3) { element("(?s).*(nicht erreichbar|antwortet nicht|can.t be reached|isn.t responding).*") != nil }
        pruefe("offen-verschwunden", hinweis, String(format: "%.1f s bis zum Hinweis", Date().timeIntervalSince(beginn)))
        Thread.sleep(forTimeInterval: 4)
        foto("offen-verschwunden-spaeter")
        regie("/leitung?art=normal")
        let zurueck = Date()
        let da = bis(40, alle: 0.5) { element("^Breaking Bad.*") != nil && element("^ohne-server$") == nil }
        pruefe("offen-wieder-da", da, String(format: "%.1f s, ohne Tipp", Date().timeIntervalSince(zurueck)))

        // Zu den Downloads.
        app.terminate()
        regie("/leitung?art=verworfen")
        app.launch()
        if let knopf = warte("^(Zu den Downloads|Go to Downloads)$", 15) { druecken(knopf) }
        erwarte("downloads-ohne-server", "^(Noch nichts geladen|Auf diesem Gerät|No Downloads.*|On This Device)$")
        regie("/leitung?art=normal")
        berichtAnhaengen()
    }

    /// Von unterwegs über den öffentlichen Namen und das eigene Zertifikat:
    /// Startseite, Listen, Bilder, ein Film und ein Download.
    func testRegieUnterwegs() throws {
        try regieNoetig()
        geraet = geraetName + "-unterwegs"
        guard unterwegsStarten(erwartet: "^(Weiterschauen|Continue Watching)$") else { berichtAnhaengen(); return }
        if zuFilm("Interstellar"), let ansehen = warte(abspielenMuster, 8) {
            druecken(ansehen)
            Thread.sleep(forTimeInterval: 10)
            #if os(iOS)
            foto("spielt", ok: steuerungAbwarten())
            let a = stelle()
            Thread.sleep(forTimeInterval: 4)
            let b = stelle()
            pruefe("spielt-weiter", a != nil && b != nil && a != b, "\(a ?? "–") → \(b ?? "–")")
            // Von unterwegs gemeinsam mit jemandem zu Hause: Der WebSocket
            // geht durch dieselbe festgenagelte Leitung wie alles andere.
            // Von einem Gang davor steht der Film oft kurz vor dem Ende.
            springeAuf(0.05)
            _ = steuerungAbwarten()
            _ = gemeinsamMitNina()
            playerSchliessen()
            Thread.sleep(forTimeInterval: 4)
            let ende = regie("/zusammen/stand")["ende"] as? String
            pruefe("gemeinsam-zu", ende != nil, "wer gestartet hat, geht: Nina erfährt es (\(ende ?? "–"))")
            #else
            foto("spielt")
            Thread.sleep(forTimeInterval: 4)
            foto("spielt-weiter")
            app.typeKey("w", modifierFlags: .command)
            Thread.sleep(forTimeInterval: 2)
            #endif
        }
        if zuFilm("Matrix") {
            loeschenAufTitelseite()  // von einem Gang davor
            _ = herunterladen("download")
            pruefe("geladen", warte(geladenMuster, 90) != nil, "der Download kommt an")
        }
        #if os(iOS)
        if telefon { _ = bereich("ich", ichMuster) } else { _ = bereich("ich", "^Admin.*") }
        #else
        _ = bereich("ich", "^Admin.*")
        #endif
        for _ in 0..<3 { nachUnten() }
        foto("adresse")
        berichtAnhaengen()
    }

    #if os(iOS)
    /// Mitten im Film ist der Server weg: Es muss dastehen, was los ist, und
    /// nach der Rückkehr muss es weitergehen.
    func testRegieServerWeg() throws {
        try regieNoetig()
        geraet = geraetName + "-server-weg"
        ueberLeitung()
        starten()
        guard start() else { return }
        guard zuFilm("Interstellar"), let ansehen = warte(abspielenMuster, 8) else { berichtAnhaengen(); return }
        druecken(ansehen)
        Thread.sleep(forTimeInterval: 8)
        foto("laeuft", ok: steuerungAbwarten())
        // Kurz weg (ein Neustart): Der Film sagt es und läuft danach von
        // selbst weiter. Weit nach vorn: Dort ist nichts gepuffert.
        regie("/leitung?art=weg&sek=10")
        springeAuf(0.5)
        let zeile = bis(9, alle: 0.5) { kennung("ohne-server").exists }
        foto("kurz-weg", zeile ? "Hinweis im Player" : "kein Hinweis gesehen")
        Thread.sleep(forTimeInterval: 15)
        let vor = stelle()
        Thread.sleep(forTimeInterval: 4)
        let nach = stelle()
        pruefe("kurz-weg-spielt-weiter", vor != nil && nach != nil && vor != nach && !kennung("ohne-server").exists,
               "\(vor ?? "–") → \(nach ?? "–"), ohne einen Tipp")
        foto("kurz-weg-weiter")
        playerSchliessen()
        // Ganz weg. Auf einer schnellen Leitung läge der kurze Film schon
        // ganz im Gerät und liefe einfach zu Ende: darum langsam, von vorn.
        regie("/leitung?art=langsam&kb=70")
        guard let nochmal = warte("^(Von vorn|From the Beginning|Start Over|Play from Beginning)$", 4) ?? warte(abspielenMuster, 8) else {
            pruefe("nochmal", false, "kein Knopf zum Abspielen"); berichtAnhaengen(); return
        }
        druecken(nochmal)
        Thread.sleep(forTimeInterval: 12)
        foto("langsam", ok: steuerungAbwarten())
        regie("/leitung?art=weg")
        let gesagt = bis(120, alle: 1) { kennung("ohne-server").exists }
        pruefe("server-weg", gesagt, "der Player sagt, dass der Server weg ist")
        // Erst sucht der Player eine Viertelminute, dann gibt er auf.
        let aufgegeben = bis(40, alle: 2) { element("^(Das lässt sich nicht abspielen|Can.t Play This|This can.t be played.*)$") != nil }
        foto("server-weg-aufgegeben", ok: aufgegeben)
        XCTAssertTrue(aufgegeben, "der Player gibt nicht auf")
        playerZu()
        foto("server-weg-titelseite")
        zurueck()
        _ = bereich("server-weg-serien", "^(Serien|Shows|TV Shows)$")
        Thread.sleep(forTimeInterval: 8)
        foto("server-weg-serien-spaeter")
        regie("/leitung?art=normal")
        let da = warte("^Breaking Bad.*", 30) != nil
        pruefe("wieder-da", da, "nach der Rückkehr des Servers sind die Serien von selbst da")
        if zuFilm("Interstellar"), let ansehen = warte(abspielenMuster, 8) {
            druecken(ansehen)
            Thread.sleep(forTimeInterval: 8)
            let a = stelle()
            Thread.sleep(forTimeInterval: 4)
            let b = stelle()
            pruefe("spielt-wieder", a != nil && b != nil && a != b, "\(a ?? "–") → \(b ?? "–")")
            playerSchliessen()
        }

        // Der Server nimmt an und sagt nichts mehr.
        regie("/leitung?art=stumm")
        _ = bereich("stumm-filme", "^(Filme|Movies|Films)$")
        Thread.sleep(forTimeInterval: 25)
        foto("stumm-filme-spaeter")
        regie("/leitung?art=normal")
        berichtAnhaengen()
    }

    /// „1:12 von 2:30" → 72.
    private static func sekunden(_ text: String) -> Double? {
        guard let r = text.range(of: "^\\d+:\\d\\d(:\\d\\d)?", options: .regularExpression) else { return nil }
        return text[r].split(separator: ":").compactMap { Double($0) }.reduce(0) { $0 * 60 + $1 }
    }

    /// Den Player schliessen — auch, wenn nur noch die Meldung dasteht.
    private func playerZu() {
        if let zu = warte("^(Schliessen|Close|OK|Player schliessen|Close Player|Zurück|Back)$", 3) { druecken(zu) }
        Thread.sleep(forTimeInterval: 2)
        if steuerungDa { playerSchliessen() }
    }

    // MARK: - Zu zweit

    /// Im offenen Player einen Code erzeugen; Nina tritt (zu Hause) bei, hält
    /// an, springt, spielt weiter — und die Pause von hier kommt bei ihr an.
    private func gemeinsamMitNina() -> Bool {
        let gemeinsam = "^(Gemeinsam schauen|Watch Together)$"
        guard let knopf = warte(gemeinsam, 6) else {
            pruefe("knopf", false, "kein Knopf „Gemeinsam schauen“")
            return false
        }
        mittig(knopf)
        if let erzeugen = warte("^(Code erzeugen|Create Code|Generate Code)$", 6) { druecken(erzeugen) }
        let zahl = warte("^\\d \\d \\d \\d \\d \\d$", 12)
        let code = zahl?.label.filter(\.isNumber) ?? ""
        pruefe("code", code.count == 6, "Code „\(code)“")
        guard code.count == 6 else { return false }
        // Länger, als die Steuerung ohne Berührung stehen bleibt: Den Code
        // muss man in Ruhe ablesen können.
        Thread.sleep(forTimeInterval: 6)
        pruefe("code-bleibt", zahl?.exists == true, "die Tafel steht noch")
        regie("/zusammen/dazu?code=\(code)")
        pruefe("nina-dabei", warte("^Nina.*", 10) != nil, "der zweite Mensch steht in der Liste")
        if let zu = warte("^(Zurück|Back)$", 3) { druecken(zu) }
        Thread.sleep(forTimeInterval: 2)

        regie("/zusammen/pause")
        Thread.sleep(forTimeInterval: 3)
        _ = steuerungAbwarten()
        pruefe("pause-von-dort", bis(6) { angehalten }, "die Pause von Nina hält hier an")
        regie("/zusammen/seek?ms=90000")
        Thread.sleep(forTimeInterval: 4)
        let wo = stelle()
        pruefe("sprung-von-dort", wo?.contains("1:3") == true || wo?.contains("1:2") == true, "Sprung auf 1:30: \(wo ?? "–")")
        regie("/zusammen/play")
        Thread.sleep(forTimeInterval: 4)
        _ = steuerungAbwarten()
        pruefe("weiter-von-dort", bis(6) { !angehalten }, "weiter, wenn Nina weiterspielt")
        abspielen(false)
        Thread.sleep(forTimeInterval: 2)
        let stand = regie("/zusammen/stand")["stand"] as? [String: Any]
        pruefe("pause-von-hier", stand?["pausiert"] as? Bool == true, "die Pause von hier kommt an: \(stand ?? [:])")
        return true
    }

    /// Gemeinsam schauen, beide Richtungen: hier gestartet und jemand kommt
    /// dazu, dann dort gestartet und hier beigetreten.
    func testRegieZuZweit() throws {
        try regieNoetig()
        geraet = geraetName + "-zu-zweit"
        starten()
        guard start() else { return }
        guard zuFilm("Interstellar"), let ansehen = warte(abspielenMuster, 8) else { berichtAnhaengen(); return }
        druecken(ansehen)
        Thread.sleep(forTimeInterval: 6)
        _ = steuerungAbwarten()
        guard gemeinsamMitNina() else { berichtAnhaengen(); return }
        playerSchliessen()
        foto("zu")

        // Andersherum.
        // Von vorn: Auf einem langsamen Rechner dauert das Tippen Minuten, und
        // der Film nur zweieinhalb.
        let dort = regie("/zusammen/start?titel=Interstellar&ms=3000")["code"] as? String ?? ""
        let beginn = Date()
        _ = bereich("beitreten-suche", "^(Suchen|Suche|Search)$")
        suchfeldLeeren()
        if telefon, let ab = warte("^(Abbrechen|Cancel|Schliessen|Close)$", 2) { druecken(ab) }
        for _ in 0..<4 where warte("^(Sitzung beitreten|Join Session)$", 2) == nil { nachUnten() }
        guard schritt("beitreten", "^(Sitzung beitreten|Join Session)$") else {
            XCTFail("kein Knopf „Sitzung beitreten“")
            berichtAnhaengen()
            return
        }
        let feld = app.textFields.firstMatch
        if feld.waitForExistence(timeout: 5) {
            feld.tap()
            feld.typeText("000000")
            if let los = warte("^(Beitreten|Join)$", 3) { druecken(los) }
            Thread.sleep(forTimeInterval: 3)
            foto("beitreten-falsch")
            feld.tap()
            feld.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 8) + dort)
            if let los = warte("^(Beitreten|Join)$", 3) { druecken(los) }
        }
        Thread.sleep(forTimeInterval: 10)
        let hier = stelle()
        // Wo die anderen jetzt sind — gelesen wird vor dem Ausrechnen.
        let soll = 3 + Date().timeIntervalSince(beginn)
        let ist = hier.flatMap { Self.sekunden($0) }
        pruefe("beigetreten", ist.map { abs($0 - soll) < 8 } ?? false, "läuft mit: \(hier ?? "–"), die anderen bei \(Int(soll)) s")
        regie("/zusammen/ende")
        Thread.sleep(forTimeInterval: 3)
        foto("beendet-von-dort")
        if let ok = warte("^OK$", 3) { druecken(ok) }
        playerSchliessen()
        berichtAnhaengen()
    }

    // MARK: - Kinderprofil

    /// Bildschirmzeit und Altersgrenze eines Kindes, mit und ohne Server.
    func testRegieKind() throws {
        try regieNoetig()
        geraet = geraetName + "-kind"
        regie("/kind?download=1&alter=12")
        ueberLeitung()
        starten(erststart: true)
        guard let kim = warte("^Kim.*", 60) else { pruefe("profilwahl", false, "kein Profil Kim"); return }
        druecken(kim)
        guard start() else { return }
        // Matrix ist ab 16.
        _ = suchen("Matrix")
        pruefe("ab-16-fehlt", element("^Matrix, .*") == nil, "ein Film ab 16 darf nicht erscheinen")
        guard zuFilm("Zurück in die Zukunft") else { berichtAnhaengen(); return }
        if herunterladen("kind-laden") {
            pruefe("geladen", warte(geladenMuster, 40) != nil, "das Kind darf laden")
        }
        zuDownloads("downloads")
        geladenesTippen("ohne-regel")
        let spielt = steuerungAbwarten()
        pruefe("ohne-regel-spielt", spielt, "ohne Bildschirmzeit spielt der Download")
        playerSchliessen()

        // Das Zeitfenster ist zu.
        regie("/kind?download=1&alter=12&fenster=zu")
        Thread.sleep(forTimeInterval: 2)
        geladenesTippen("fenster-zu")
        Thread.sleep(forTimeInterval: 4)
        pruefe("fenster-zu-gesperrt", !steuerungDa, "ausserhalb der Zeit spielt kein Download")
        if let ok = warte("^(OK|Schliessen|Close|Zurück|Back)$", 3) { druecken(ok) }
        if zuFilm("Zurück in die Zukunft"), let ansehen = warte(abspielenMuster, 6) {
            druecken(ansehen)
            Thread.sleep(forTimeInterval: 5)
            foto("fenster-zu-vom-server")
            playerZu()
        }

        // Ohne Server gilt die Regel weiter.
        regie("/leitung?art=weg")
        app.terminate()
        Thread.sleep(forTimeInterval: 2)
        app.launchEnvironment = ["BOBCINE_TEST_STEUERUNG": "1"]
        app.launch()
        if let ansehen = warte("^(Zu den Downloads|Go to Downloads)$", 90) {
            druecken(ansehen)
            Thread.sleep(forTimeInterval: 3)
            geladenesTippen("ohne-server")
            Thread.sleep(forTimeInterval: 8)
            pruefe("ohne-server-gesperrt", !steuerungDa, "mit Bildschirmzeit spielt ohne Server nichts")
            if let ok = warte("^OK$", 3) { druecken(ok) }
        } else {
            pruefe("ohne-server", false, "kein Weg zu den Downloads")
        }

        // Neue Altersgrenze: Der geladene Film ab 12 ist nichts mehr für ein
        // Kind mit 6.
        regie("/leitung?art=normal")
        regie("/kind?download=1&alter=6")
        app.terminate()
        app.launch()
        Thread.sleep(forTimeInterval: 8)
        if let kim = warte("^Kim.*", 20) { druecken(kim) }
        if start("alter-start") {
            zuDownloads("alter-downloads")
            geladenesTippen("alter-6")
            Thread.sleep(forTimeInterval: 6)
            pruefe("alter-6-gesperrt", !steuerungDa, "ein Film ab 12 spielt nicht mehr, wenn die Grenze 6 ist")
            if let ok = warte("^OK$", 3) { druecken(ok) }
        }
        regie("/kind?download=1&alter=12")
        berichtAnhaengen()
    }

    private func geladenesTippen(_ name: String) {
        guard let zeile = warte("^(?!.*(löschen|Delete)).*Zurück in die Zukunft.*", 6) else {
            pruefe(name, false, "Download fehlt in der Liste")
            return
        }
        druecken(zeile)
        Thread.sleep(forTimeInterval: 3)
        foto(name)
    }

    // MARK: - Einladung und PIN

    /// Eine Einladung einlösen: aus der Profilwahl, mit falschem und mit
    /// richtigem Code — und beim Server steht dieses Gerät als Handy da.
    func testRegieEinladung() throws {
        try regieNoetig()
        geraet = geraetName + "-einladung"
        let code = regie("/einladung")["code"] as? String ?? ""
        let name = telefon ? "Mia" : "Tim"
        starten(erststart: true)
        guard warte("^Admin.*", 60) != nil else { pruefe("profilwahl", false, "keine Profilwahl"); return }
        guard schritt("formular", "^(Einladung einlösen|Redeem Invitation|Redeem Invite)$") else {
            XCTFail("an der Profilwahl lässt sich keine Einladung einlösen")
            berichtAnhaengen()
            return
        }
        let feldCode = app.textFields["einladung-code"].firstMatch
        let feldName = app.textFields["einladung-name"].firstMatch
        guard feldCode.waitForExistence(timeout: 5) else { pruefe("felder", false, "keine Felder"); return }
        feldCode.tap()
        feldCode.typeText("FALSCH-1234")
        feldName.tap()
        feldName.typeText(name)
        let pin = app.secureTextFields.firstMatch
        pin.tap()
        pin.typeText("4711")
        foto("ausgefuellt")
        if let los = warte("^(Loslegen|Get Started|Start)$", 3) { druecken(los) }
        Thread.sleep(forTimeInterval: 4)
        pruefe("falscher-code", feldCode.exists, "ein falscher Code meldet niemanden an")
        feldCode.tap()
        feldCode.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 40) + code)
        foto("richtiger-code")
        // Mit der Eingabetaste: Auf dem iPad liegt die Tastatur über dem Knopf.
        feldCode.typeText("\n")
        guard start("angemeldet") else { return }
        let geraete = regie("/geraete?name=\(name)&geheim=4711")["geraete"] as? [[String: Any]] ?? []
        let arten = geraete.map { "\($0["name"] ?? "") (\($0["kind"] ?? ""))" }.joined(separator: ", ")
        let soll = telefon ? "phone" : "tablet"
        pruefe("geraeteart", geraete.contains { $0["kind"] as? String == soll }, arten)
        berichtAnhaengen()
    }

    /// Ein Profil mit PIN: falsch, dann richtig.
    func testRegiePin() throws {
        try regieNoetig()
        geraet = geraetName + "-pin"
        starten(erststart: true)
        guard let leo = warte("^Leo.*", 60) else { pruefe("profilwahl", false, "kein Profil Leo"); return }
        druecken(leo)
        let feld = app.secureTextFields.firstMatch
        guard feld.waitForExistence(timeout: 8) else { pruefe("pin", false, "keine PIN-Abfrage"); return }
        feld.tap()
        feld.typeText("11111")
        foto("pin-tastatur")
        weiterMitPin()
        pruefe("pin-falsch", feld.waitForExistence(timeout: 5) && feld.value as? String != "•••••", "falsche PIN: weiter bei der Abfrage, mit leerem Feld")
        feld.tap()
        feld.typeText("2580")
        weiterMitPin()
        _ = start("angemeldet")
        berichtAnhaengen()
    }

    private func weiterMitPin() {
        if let weiter = warte("^(Weiter|Continue|Öffnen|Open|Entsperren|Unlock|Anmelden|Sign In)$", 2) { druecken(weiter) }
        Thread.sleep(forTimeInterval: 3)
    }

    // MARK: - Verwaltung am Handy

    /// Die kleine Verwaltung im App-Umschalter und nach dem Weglegen: Weder
    /// Code noch Seite dürfen dort zu sehen sein, und nach der Frist ist zu.
    func testRegieVerwaltungZu() throws {
        try regieNoetig()
        geraet = geraetName + "-verwaltung-zu"
        try XCTSkipUnless(telefon, "nur am iPhone gibt es die kleine Verwaltung")
        app.launchEnvironment["BOBCINE_TEST_SPERRE"] = "20"
        starten()
        guard start() else { return }
        _ = bereich("ich", ichMuster)
        guard let zeile = warte("^(Verwaltung|Admin)(,.*)?$", 6) else { pruefe("verwaltung", false, "keine Zeile"); return }
        druecken(zeile)
        let feld = app.secureTextFields.firstMatch
        guard feld.waitForExistence(timeout: 10) else { pruefe("code", false, "keine Frage nach dem Code"); return }
        feld.tap()
        feld.typeText("geheim")
        umschalter("umschalter-code")
        app.activate()
        Thread.sleep(forTimeInterval: 2)
        foto("zurueck-beim-code")
        if feld.exists {
            feld.tap()
            feld.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 10) + testPasswort + "\n")
        }
        let offen = "^(Installiert|Installed)(,.*)?$"
        pruefe("offen", warte(offen, 15) != nil, "mit dem Code offen")
        umschalter("umschalter-verwaltung")
        app.activate()
        pruefe("gleich-zurueck", warte(offen, 6) != nil, "gleich zurück: noch offen")
        XCUIDevice.shared.press(.home)
        Thread.sleep(forTimeInterval: 26)
        app.activate()
        Thread.sleep(forTimeInterval: 2)
        pruefe("nach-der-frist", element(offen) == nil, "nach der Frist ist die Verwaltung zu")
        berichtAnhaengen()
    }

    /// In den App-Umschalter: vom unteren Rand hinauf und halten.
    private func umschalter(_ name: String) {
        let federbrett = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let unten = federbrett.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.998))
        let mitte = federbrett.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.55))
        unten.press(forDuration: 0.1, thenDragTo: mitte, withVelocity: .slow, thenHoldForDuration: 1.2)
        Thread.sleep(forTimeInterval: 1.5)
        foto(name, "App-Zustand \(app.state.rawValue)")
    }

    // MARK: - Player

    /// Ton und Untertitel wechseln, nächste Folge, AirPlay, Bild im Bild.
    func testRegieSpuren() throws {
        try regieNoetig()
        geraet = geraetName + "-spuren"
        starten()
        guard start() else { return }
        if zuFilm("Der Pate"), let ansehen = warte(abspielenMuster, 8) {
            druecken(ansehen)
            Thread.sleep(forTimeInterval: 7)
            abspielen(false)
            springeAuf(8.0 / 30.0)
            if knopf("ton", kennung: "player-ton") {
                if let englisch = warte("^(Englisch|English).*", 4) {
                    druecken(englisch)
                    Thread.sleep(forTimeInterval: 6)
                }
                feldSchliessen()
                if knopf("ton-englisch", kennung: "player-ton") {
                    let gewaehlt = alle("^(Englisch|English).*").matching(NSPredicate(format: "selected == true")).firstMatch.exists
                    foto("ton-gewaehlt", "Englisch gewählt: \(gewaehlt)")
                    feldSchliessen()
                }
            }
            springeAuf(2.0 / 30.0)
            abspielen(false)
            if knopf("untertitel", kennung: "player-untertitel") {
                if let englisch = warte("^(Englisch|English).*", 4) { druecken(englisch); Thread.sleep(forTimeInterval: 3) }
                let text = alle("^(Untertitel|Subtitles?): .*").firstMatch
                pruefe("untertitel-an", text.waitForExistence(timeout: 5), text.exists ? text.label : "kein Untertitel zu sehen")
                feldSchliessen()
                if knopf("untertitel-wieder", kennung: "player-untertitel"), let aus = warte("^(Aus|Off|Keine|None)$", 4) {
                    druecken(aus)
                    Thread.sleep(forTimeInterval: 2)
                    pruefe("untertitel-aus", !alle("^(Untertitel|Subtitles?): .*").firstMatch.exists, "Untertitel wieder aus")
                }
                feldSchliessen()
            }
            _ = steuerungAbwarten()
            let airplay = app.buttons.matching(NSPredicate(format: "label CONTAINS[c] 'AirPlay'")).firstMatch
            pruefe("airplay-knopf", airplay.waitForExistence(timeout: 4), airplay.exists ? airplay.label : "kein AirPlay-Knopf")
            if airplay.exists {
                airplay.tap()
                Thread.sleep(forTimeInterval: 3)
                foto("airplay-auswahl")
                app.coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: 0.12)).tap()
                Thread.sleep(forTimeInterval: 1)
            }
            _ = steuerungAbwarten()
            if let bild = warte("^(Bild im Bild|Picture in Picture)$", 8) {
                abspielen(true)
                druecken(bild)
                Thread.sleep(forTimeInterval: 4)
                foto("bild-im-bild")
            } else if telefon {
                foto("bild-im-bild", "kein Knopf (der Simulator des iPhones kann es nicht)")
            } else {
                pruefe("bild-im-bild", false, "kein Knopf nach dem Wechsel der Tonspur")
            }
            if steuerungAbwarten() { playerSchliessen() }
            foto("pate-zu")
        }

        // Bis ans Ende der Folge: „Als Nächstes", dann die nächste.
        if suchen("Dark"), seite("serie", "^Dark(,.*)?$", ziel: "^Dark$"), let ansehen = warte(abspielenMuster, 8) {
            druecken(ansehen)
            Thread.sleep(forTimeInterval: 7)
            _ = steuerungAbwarten()
            let vorher = element("^.*(Geheimnisse|Lügen|Vergangenheit und Gegenwart)$")?.label ?? "–"
            springeAuf(0.5)
            let naechstes = "^(Als Nächstes|Next Up|Up Next|Jetzt abspielen|Play Now).*"
            // Die Folgen dauern 30 s: Die Karte steht gleich da.
            foto("als-naechstes", element(naechstes) != nil ? "Karte da" : "keine Karte (schon weiter?)")
            var nachher = "–"
            _ = bis(40, alle: 2) {
                _ = steuerungAbwarten()
                nachher = element("^.*(Geheimnisse|Lügen|Vergangenheit und Gegenwart)$")?.label ?? "–"
                return nachher != "–" && nachher != vorher
            }
            pruefe("naechste-folge", vorher != nachher && nachher != "–", "\(vorher) → \(nachher)")
            if steuerungDa { playerSchliessen() }
        }
        berichtAnhaengen()
    }
    #endif

    // MARK: - Englisch

    /// Alles einmal auf Englisch, mit einem Gerät auf Englisch: Bleibt
    /// irgendwo Deutsch stehen?
    func testRegieEnglisch() throws {
        try regieNoetig()
        geraet = geraetName + "-englisch"
        regie("/sprache?name=Admin&id=en-GB")
        starten(sprache: "en-GB")
        guard start() else { regie("/sprache?name=Admin&id="); return }
        nachUnten()
        foto("home-down")
        nachOben(2)
        for (name, muster) in [("movies", "^(Movies|Films)$"), ("shows", "^((TV )?Shows|TV Programmes)$"), ("search", "^Search$")] {
            _ = bereich(name, muster)
        }
        if zuFilm("Matrix") {
            nachUnten()
            foto("film-down")
            zurueck()
        }
        #if os(iOS)
        let ueberIch = telefon
        #else
        let ueberIch = false
        #endif
        if ueberIch { _ = bereich("me", "^Me$") }
        for (name, muster) in [("watchlist", "^Watchlist(,.*)?$"), ("requests", "^Requests(,.*)?$"),
                               ("news", "^(News|What.s New)(,.*)?$"), ("downloads", "^Downloads(,.*)?$"),
                               ("settings", "^Settings$")] {
            if ueberIch {
                for _ in 0..<3 where warte(muster, 2) == nil { nachUnten() }
                if schritt(name, muster) { nachUnten(); foto(name + "-down"); zurueck(); nachOben(2) }
            } else if name != "settings" {
                _ = bereich(name, muster)
            }
        }
        regie("/sprache?name=Admin&id=")
        berichtAnhaengen()
    }

    // MARK: - Mac

    #if os(macOS)
    /// Was in den Einstellungen am Mac abgeschnitten war: „mind. N" bei der
    /// Bewertung und „Original" bei der Qualität von unterwegs.
    func testRegieEinstellungenMac() throws {
        try regieNoetig()
        geraet = "mac-einstellungen"
        starten()
        guard start() else { return }
        _ = bereich("profil", "^Admin$")
        for n in 1...5 { nachUnten(); foto("profil-\(n)") }
        nachOben(8)
        for muster in ["^(Wiedergabe|Playback), .*", "^(Profil|Profile), .*", "^(Darstellung|Appearance), .*"] {
            if schritt("seite-" + muster.filter(\.isLetter).prefix(6), muster) { nachUnten(); foto("seite-unten"); zurueck() }
        }
        _ = bereich("filme", "^(Filme|Movies|Films)$")
        if schritt("filme-filter", "^(Filter|Filters|Alle Filter)(,.*)?$") { foto("filme-filter-offen"); app.typeKey(.escape, modifierFlags: []) }
        berichtAnhaengen()
    }

    /// MKV am Mac: laden, Server weg, vom Gerät spielen — und ein Film, bei
    /// dem der Server mittendrin ausfällt.
    func testRegieMkvMac() throws {
        try regieNoetig()
        geraet = "mac-mkv"
        ueberLeitung()
        starten()
        guard start() else { return }
        guard zuFilm("Interstellar") else { berichtAnhaengen(); return }
        if herunterladen("mkv-laden") {
            pruefe("mkv-geladen", warte(geladenMuster, 90) != nil, "die MKV ist umgepackt und geladen")
        }
        zuDownloads("downloads")
        regie("/leitung?art=weg")
        if let zeile = warte("^(?!.*(löschen|Delete)).*Interstellar.*", 6) {
            druecken(zeile)
            Thread.sleep(forTimeInterval: 10)
            foto("mkv-spielt-ohne-server", "\(app.children(matching: .window).count) Fenster")
            // In den Metadaten stehen zwei Stunden, der Film dauert 2:30.
            pruefe("mkv-restzeit", element("^−\\d+:\\d\\d:\\d\\d$") == nil, "die Restzeit kommt aus der Datei")
            Thread.sleep(forTimeInterval: 3)
            foto("mkv-spielt-weiter")
            app.typeKey("w", modifierFlags: .command)
            Thread.sleep(forTimeInterval: 2)
        }
        regie("/leitung?art=normal")
        if bereich("startseite", "^(Startseite|Home)$"), schritt("player", weiterInterstellar, warten: 10) {
            pruefe("player-offen", app.children(matching: .window).count > 1, "das Fenster des Players ist offen")
            regie("/leitung?art=weg")
            for _ in 0..<3 { app.typeKey(.rightArrow, modifierFlags: []) }
            Thread.sleep(forTimeInterval: 45)
            foto("server-weg")
            regie("/leitung?art=normal")
            app.typeKey("w", modifierFlags: .command)
        }
        berichtAnhaengen()
    }
    #endif

    // MARK: - Gemeinsames

    private var geraetName: String {
        #if os(macOS)
        return "mac"
        #else
        return telefon ? "iphone" : "ipad"
        #endif
    }

    /// Bis zur Startseite; ohne sie lohnt der Rest nicht.
    private func start(_ name: String = "startseite") -> Bool {
        let da = aufStartseiteWarten() != nil
        Thread.sleep(forTimeInterval: 3)
        pruefe(name, da, da ? "" : "keine Startseite nach der Anmeldung")
        if !da { berichtAnhaengen() }
        return da
    }
}
