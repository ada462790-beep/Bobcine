// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
#if os(iOS)
import UIKit
#endif

/// Gemeinsames für die Rundgänge im Simulator-Ablauf
/// (.github/workflows/simulator.yml): anmelden lassen, Elemente finden,
/// Bildschirmfotos machen.
///
/// Ein Rundgang ist kein Test, der etwas behauptet, sondern ein Gang durch
/// die Seiten mit einem Foto nach jedem Schritt. Was nicht gefunden wird,
/// steht im Bericht (`bericht.txt`) — der Rundgang geht trotzdem weiter.
/// Neben jedem Foto liegt der Elementbaum als Text, damit sich ein Schritt
/// ohne das Bild verbessern lässt.
class Rundgang: XCTestCase {

    let app = XCUIApplication()
    private var nummer = 0
    private var bericht: [String] = []
    /// Präfix für die Dateinamen, etwa „iphone" oder „ipad".
    var geraet = "geraet"

    #if os(macOS)
    /// Das vorderste Fenster, als Kind der App gesucht: Eine Abfrage über den
    /// ganzen Baum (`app.buttons`, `app.windows`) läuft durch die Menüleiste,
    /// und auf macOS 26 blieb sie dort in den Menüs hängen („Timed out while
    /// evaluating UI query") — kein Rundgang kam über das erste Bild hinaus.
    var fenster: XCUIElement { app.children(matching: .window).firstMatch }
    #endif

    /// Worin gesucht wird: am Mac das vorderste Fenster, sonst die App.
    var flaeche: XCUIElement {
        #if os(macOS)
        return fenster
        #else
        return app
        #endif
    }

    override func setUp() {
        super.setUp()
        continueAfterFailure = true
    }

    /// Server, Name und Passwort kommen über die Umgebung des Testlaufs
    /// (TEST_RUNNER_BOBCINE_TEST_SERVER usw., siehe simulator.yml) und gehen
    /// an die App weiter — die meldet sich damit selbst an (TestAnmeldung).
    ///
    /// `erststart`: nicht anmelden, sondern abgemeldet bei der Profilwahl
    /// stehen bleiben — mit einer Adresse von aussen in der Serverliste
    /// (TestAnmeldung.swift).
    ///
    /// `wieSonst`: ohne Test-Anmeldung, so wie die App beim zweiten Öffnen
    /// startet — sie nimmt den Server, den sie schon kennt.
    func starten(erststart: Bool = false, wieSonst: Bool = false, sprache: String = "de-CH") {
        let umgebung = ProcessInfo.processInfo.environment
        for schluessel in ["BOBCINE_TEST_SERVER", "BOBCINE_TEST_NAME", "BOBCINE_TEST_PASSWORT"] {
            // Was ein Test schon gesetzt hat (die Leitung der Regie), bleibt.
            if let wert = umgebung[schluessel], app.launchEnvironment[schluessel] == nil {
                app.launchEnvironment[schluessel] = wert
            }
        }
        if erststart {
            app.launchEnvironment["BOBCINE_TEST_ERSTSTART"] = "1"
            app.launchEnvironment["BOBCINE_TEST_AUSSEN"] = "https://kino.example.ch"
        }
        if app.launchEnvironment["BOBCINE_TEST_SERVER"] == nil {
            app.launchEnvironment["BOBCINE_TEST_SERVER"] = "http://127.0.0.1:8097"
        }
        // Nur die Steuerung des Players bleibt länger stehen: Mit den 3,5 s
        // von sonst war „Schliessen" schon weg, wenn der Tipp ankam.
        if wieSonst { app.launchEnvironment = ["BOBCINE_TEST_STEUERUNG": "1"] }
        // Das Gerät spricht Schweizer Hochdeutsch, wie bei den meisten, die
        // Bobcine nutzen — sonst stünden die Teile, die das System selbst
        // beschriftet (Suchfeld: „Cancel", „Clear text"), auf Englisch da.
        app.launchArguments += ["-AppleLanguages", "(\(sprache))", "-AppleLocale", sprache.replacingOccurrences(of: "-", with: "_")]
        #if os(macOS)
        // Keine Fenster vom letzten Mal: Der wieder geöffnete Player lag sonst
        // vor der Mediathek, und der Rundgang fand nichts.
        app.launchArguments += ["-ApplePersistenceIgnoreState", "YES"]
        #endif
        app.launch()
    }

    // MARK: - Fotos

    /// `vorab`: ein schon gemachtes Bild (iPhone, iPad) — etwa eins, das
    /// während einer Geste entstand, die den Test so lange festhält.
    func foto(_ name: String, _ notiz: String = "", ok: Bool = true, vorab: XCUIScreenshot? = nil) {
        nummer += 1
        let datei = String(format: "%02d-%@-%@", nummer, geraet, name)
        if vorab == nil { Thread.sleep(forTimeInterval: 0.8) }
        #if os(tvOS)
        // Am Fernseher verlässt ein „Menü" zu viel die App. Das Foto zeigte
        // dann die Einstellungen von tvOS — unter dem Namen einer Seite von
        // Bobcine und mit „ok" im Bericht. So ein Bild zählt nicht.
        var ok = ok, notiz = notiz
        let vorne = app.state == .runningForeground
        if !vorne {
            ok = false
            notiz = (notiz.isEmpty ? "" : notiz + " — ") + "App nicht im Vordergrund"
        }
        defer {
            if !vorne {
                app.activate()
                Thread.sleep(forTimeInterval: 3)
            }
        }
        #endif
        #if os(macOS)
        let bild = fenster.exists ? fenster.screenshot() : XCUIScreen.main.screenshot()
        let png = bild.pngRepresentation
        let anhang = XCTAttachment(screenshot: bild)
        #elseif os(iOS)
        let bild = vorab ?? XCUIScreen.main.screenshot()
        let (png, aufrecht) = Self.aufrecht(bild)
        let anhang = XCTAttachment(image: aufrecht)
        #else
        let bild = XCUIScreen.main.screenshot()
        let png = bild.pngRepresentation
        let anhang = XCTAttachment(screenshot: bild)
        #endif
        anhang.name = datei
        anhang.lifetime = .keepAlways
        add(anhang)
        #if os(macOS)
        // Nur das Fenster: Für den Baum der ganzen App klappt XCTest auch die
        // Menüs der Menüleiste auf — auf macOS 26 hing der Rundgang dort.
        let baum = fenster.exists ? fenster.debugDescription : "(kein Fenster)"
        #else
        let baum = app.debugDescription
        #endif
        let text = XCTAttachment(string: baum)
        text.name = datei + ".txt"
        text.lifetime = .keepAlways
        add(text)
        let zeile = "[\(ok ? "ok" : "--")] \(datei) \(notiz)"
        bericht.append(zeile)
        print(zeile)
        if let ordner = ProcessInfo.processInfo.environment["SIM_FOTOS"] {
            let basis = URL(fileURLWithPath: ordner)
            try? FileManager.default.createDirectory(at: basis, withIntermediateDirectories: true)
            try? png.write(to: basis.appendingPathComponent(datei + ".png"))
            try? baum.write(to: basis.appendingPathComponent(datei + ".txt"), atomically: true, encoding: .utf8)
            try? bericht.joined(separator: "\n")
                .write(to: basis.appendingPathComponent("bericht-\(geraet).txt"), atomically: true, encoding: .utf8)
        }
    }

    #if os(iOS)
    /// Im Querformat liefert der Simulator das Bild hochkant — das iPad lag
    /// in den Fotos auf der Seite. Hier wird es aufgerichtet.
    static func aufrecht(_ bild: XCUIScreenshot) -> (Data, UIImage) {
        let img = bild.image
        let lage = XCUIDevice.shared.orientation
        guard lage.isLandscape, img.size.height > img.size.width else { return (bild.pngRepresentation, img) }
        let groesse = CGSize(width: img.size.height, height: img.size.width)
        let format = UIGraphicsImageRendererFormat()
        format.scale = img.scale
        let neu = UIGraphicsImageRenderer(size: groesse, format: format).image { ctx in
            let c = ctx.cgContext
            c.translateBy(x: groesse.width / 2, y: groesse.height / 2)
            // Querformat links: die Oberseite des Bilds zeigt nach rechts.
            c.rotate(by: lage == .landscapeLeft ? -.pi / 2 : .pi / 2)
            img.draw(in: CGRect(x: -img.size.width / 2, y: -img.size.height / 2,
                                width: img.size.width, height: img.size.height))
        }
        return (neu.pngData() ?? bild.pngRepresentation, neu)
    }
    #endif

    /// Das Passwort des Testprofils, wie es die App bekommt.
    var testPasswort: String {
        app.launchEnvironment["BOBCINE_TEST_PASSWORT"] ?? ""
    }

    func berichtAnhaengen() {
        let a = XCTAttachment(string: bericht.joined(separator: "\n"))
        a.name = "bericht-\(geraet).txt"
        a.lifetime = .keepAlways
        add(a)
    }

    // MARK: - Finden

    /// Alle Elemente, deren Beschriftung oder Kennung zum Muster passt
    /// (regulärer Ausdruck über den ganzen Text, ohne Gross/klein).
    func alle(_ muster: String, in wurzel: XCUIElement? = nil) -> XCUIElementQuery {
        // Nicht über `value`: am Mac liess das die Abfrage in eine Zeitüberschreitung
        // laufen (die Bedienungshilfen der App hingen danach).
        let p = NSPredicate(format: "label MATCHES[c] %@ OR identifier MATCHES[c] %@ OR title MATCHES[c] %@",
                            muster, muster, muster)
        #if os(macOS)
        // Nur im Fenster: Die Menüleiste hat Einträge mit denselben Namen
        // („Filme"), die sich so nicht anklicken lassen — der ganze
        // Rundgang blieb darum auf der Startseite stehen.
        let start = wurzel ?? fenster
        #else
        let start = wurzel ?? app
        #endif
        return start.descendants(matching: .any).matching(p)
    }

    /// Das erste Element zum Muster — Knöpfe zuerst. Bewusst nur
    /// `firstMatch`: jede weitere Abfrage liest den ganzen Elementbaum neu,
    /// und auf dem Intel-Mac kostet das Sekunden.
    func element(_ muster: String, in wurzel: XCUIElement? = nil) -> XCUIElement? {
        let p = NSPredicate(format: "label MATCHES[c] %@ OR identifier MATCHES[c] %@", muster, muster)
        let knopf = (wurzel ?? flaeche).buttons.matching(p).firstMatch
        if knopf.exists { return knopf }
        let e = alle(muster, in: wurzel).firstMatch
        #if os(macOS)
        return e.exists ? e : zeilentext(muster)
        #else
        return e.exists ? e : nil
        #endif
    }

    #if os(macOS)
    /// Eine Zeile einer Liste: Am Mac steht ihr Text nur im `value` des
    /// Textfelds, ein label hat sie nicht. Nur unter den Texten des Fensters
    /// gesucht — über den ganzen Baum lief die Abfrage in eine Zeitüberschreitung.
    /// Aus „Name, Beschreibung" zählt der Name: Es sind zwei Texte.
    func zeilentext(_ muster: String, in wurzel: XCUIElement? = nil) -> XCUIElement? {
        let kurz = muster.replacingOccurrences(of: ", .*", with: "").replacingOccurrences(of: "(,.*)?$", with: "$")
        let p = NSPredicate(format: "value MATCHES[c] %@", kurz)
        let e = (wurzel ?? fenster).staticTexts.matching(p).firstMatch
        return e.exists ? e : nil
    }
    #endif

    @discardableResult
    func warte(_ muster: String, _ sekunden: TimeInterval = 15, in wurzel: XCUIElement? = nil) -> XCUIElement? {
        let ende = Date().addingTimeInterval(sekunden)
        repeat {
            if let e = element(muster, in: wurzel) { return e }
            Thread.sleep(forTimeInterval: 1)
        } while Date() < ende
        return nil
    }

    /// `scrollen`: nein für Knöpfe der Titelleiste (Mac) — die liegen
    /// ausserhalb dessen, was als Inhalt des Fensters zählt.
    func druecken(_ e: XCUIElement, scrollen: Bool = true) {
        #if os(macOS)
        // Nicht `click()` auf ein Element ausserhalb des Fensters: das
        // bricht den ganzen Rundgang ab („Unable to find hit point").
        // Erst hinscrollen, dann über Koordinaten klicken.
        var n = 0
        while scrollen && e.exists && !imFenster(e) && n < 6 {
            fensterScrollen(e.frame.midY > fenster.frame.midY ? -300 : 300)
            n += 1
        }
        if e.exists && !e.frame.isEmpty && (!scrollen || imFenster(e)) {
            fenster.coordinate(withNormalizedOffset: .zero)
                .withOffset(CGVector(dx: e.frame.midX - fenster.frame.minX, dy: e.frame.midY - fenster.frame.minY))
                .click()
        }
        #elseif os(tvOS)
        _ = fokussieren(e)
        XCUIRemote.shared.press(.select)
        #else
        // Liegt es ausserhalb des Bildschirms: hinscrollen. Nicht über
        // `isHittable` — das lässt den Test scheitern, wenn das Element
        // gerade keinen gültigen Rahmen hat (auf dem iPad gesehen).
        var n = 0
        while !sichtbar(e) && n < 4 {
            if e.exists && e.frame.minY > app.frame.midY { app.swipeUp() } else { app.swipeDown() }
            n += 1
        }
        // Am Rand des Bildschirms, aber unter der Navigationsleiste oder der
        // Leiste unten: Der Tipp träfe die Leiste. So kam einmal ein Bild
        // „Wünsche" zustande, das „Ich" zeigte. Den Inhalt ein Stück rücken.
        n = 0
        while let weg = verdecktVonLeiste(e), n < 5 {
            // Mitten im freien Teil anfassen — am iPad reicht die Tastatur
            // bis über die Mitte des Bildschirms.
            let tasten = app.keyboards.firstMatch
            let hoehe = tasten.exists ? tasten.frame.minY / max(1, app.frame.height) : 1
            let mitte = app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: 0.25 + 0.3 * hoehe))
            mitte.press(forDuration: 0.05, thenDragTo: mitte.withOffset(CGVector(dx: 0, dy: weg)))
            Thread.sleep(forTimeInterval: 0.8)
            n += 1
        }
        if e.exists && !e.frame.isEmpty {
            app.coordinate(withNormalizedOffset: .zero)
                .withOffset(CGVector(dx: e.frame.midX, dy: e.frame.midY)).tap()
        }
        #endif
    }

    #if os(iOS)
    /// Liegt das Element unter einer Leiste? Dann, um wie viel der Inhalt
    /// rücken muss. nil: Es ist frei — oder gehört selbst zur Leiste.
    private func verdecktVonLeiste(_ e: XCUIElement) -> CGFloat? {
        guard sichtbar(e) else { return nil }
        let y = e.frame.midY
        let kopf = app.navigationBars.firstMatch, fuss = app.tabBars.firstMatch, tasten = app.keyboards.firstMatch
        let oben = kopf.exists ? kopf.frame.maxY : 0
        var unten = fuss.exists ? fuss.frame.minY : app.frame.maxY
        if tasten.exists { unten = min(unten, tasten.frame.minY) }
        guard y < oben + 8 || y > unten - 8 else { return nil }
        // Gehört es selbst zur Leiste, ist es dort richtig. `isHittable`
        // taugt dafür nicht: Unter der schwebenden Leiste von iOS 26 meldete
        // es auch die Zeile dahinter als erreichbar.
        let gleich = NSPredicate(format: "label == %@", e.label)
        for leiste in [kopf, fuss] where leiste.exists {
            let darin = leiste.descendants(matching: .any).matching(gleich).firstMatch
            if darin.exists, darin.frame.intersects(e.frame) { return nil }
        }
        return y < oben + 8 ? 150 : -150
    }
    #endif

    // MARK: - Seiten prüfen

    /// Der Titel der Seite, auf der man gerade ist, soweit eine
    /// Navigationsleiste ihn nennt.
    func seitenTitel() -> String {
        #if os(macOS)
        return fenster.exists ? fenster.title : ""
        #else
        return app.navigationBars.firstMatch.exists ? app.navigationBars.firstMatch.identifier : ""
        #endif
    }

    /// Ob die Seite mit diesem Titel offen ist (regulärer Ausdruck).
    func seiteOffen(_ titel: String, _ sekunden: TimeInterval = 8) -> Bool {
        #if os(macOS)
        let da = app.children(matching: .window).matching(NSPredicate(format: "title MATCHES[c] %@", titel)).firstMatch
        #else
        let da = app.navigationBars.matching(NSPredicate(format: "identifier MATCHES[c] %@", titel)).firstMatch
        #endif
        return da.waitForExistence(timeout: sekunden)
    }

    /// Ein Schritt auf eine andere Seite: drücken, warten, Foto — und
    /// prüfen, dass die Seite wirklich so heisst. Ein Bild unter falschem
    /// Namen beweist nichts, darum ist das hier ein Testfehler und nicht nur
    /// eine Notiz; der Rundgang geht trotzdem weiter.
    @discardableResult
    func seite(_ name: String, _ muster: String, ziel: String, in wurzel: XCUIElement? = nil,
               warten: TimeInterval = 2) -> Bool {
        guard let e = warte(muster, 8, in: wurzel) else {
            foto(name, "nicht gefunden: \(muster)", ok: false)
            XCTFail("\(name): nicht gefunden: \(muster)")
            return false
        }
        druecken(e)
        var offen = seiteOffen(ziel)
        var zweiter = false
        #if os(iOS)
        // Ein Tipp mitten im Seitenwechsel geht auf einem ausgelasteten
        // Simulator verloren. Einmal nachfassen — es steht im Bericht.
        if !offen, let nochmal = warte(muster, 1, in: wurzel), sichtbar(nochmal) {
            druecken(nochmal)
            offen = seiteOffen(ziel)
            zweiter = true
        }
        #endif
        Thread.sleep(forTimeInterval: warten)
        foto(name, offen ? (zweiter ? "erst der zweite Tipp kam an" : "") : "falsche Seite: „\(seitenTitel())“ statt \(ziel)", ok: offen)
        XCTAssertTrue(offen, "\(name): „\(seitenTitel())“ statt \(ziel)")
        return offen
    }

    /// Etwas, das jetzt da sein (oder weg sein) muss — mit Foto.
    @discardableResult
    func erwarte(_ name: String, _ muster: String, da soll: Bool = true, _ sekunden: TimeInterval = 8) -> Bool {
        var ist = warte(muster, soll ? sekunden : 1) != nil
        if !soll {
            let ende = Date().addingTimeInterval(sekunden)
            while ist, Date() < ende {
                Thread.sleep(forTimeInterval: 1)
                ist = element(muster) != nil
            }
        }
        let ok = ist == soll
        foto(name, ok ? "" : (soll ? "fehlt: " : "noch da: ") + muster, ok: ok)
        XCTAssertTrue(ok, "\(name): " + (soll ? "fehlt: " : "noch da: ") + muster)
        return ok
    }

    #if os(macOS)
    /// Ob die Mitte des Elements im Fenster liegt (unter der Titelleiste).
    func imFenster(_ e: XCUIElement) -> Bool {
        let f = fenster.frame.insetBy(dx: 0, dy: 30)
        let r = e.frame
        return !r.isEmpty && f.contains(CGPoint(x: r.midX, y: r.midY))
    }

    /// Scrollen mit dem Mausrad über dem Inhalt rechts der Seitenleiste —
    /// über eine Koordinate, nicht über ein Element: `scroll` an Fenster
    /// oder ScrollView sucht einen Trefferpunkt und brach den Rundgang ab.
    func fensterScrollen(_ delta: CGFloat) {
        guard fenster.exists else { return }
        fenster.coordinate(withNormalizedOffset: CGVector(dx: 0.62, dy: 0.55))
            .scroll(byDeltaX: 0, deltaY: delta)
        Thread.sleep(forTimeInterval: 0.4)
    }
    #endif

    /// Ob die Mitte des Elements auf dem Bildschirm liegt.
    func sichtbar(_ e: XCUIElement) -> Bool {
        guard e.exists else { return false }
        let f = e.frame
        return !f.isEmpty && app.frame.contains(CGPoint(x: f.midX, y: f.midY))
    }

    /// Ein Schritt: finden, drücken, warten, Foto.
    @discardableResult
    func schritt(_ name: String, _ muster: String, in wurzel: XCUIElement? = nil,
                 warten: TimeInterval = 3) -> Bool {
        guard let e = warte(muster, 8, in: wurzel) else {
            foto(name, "nicht gefunden: \(muster)", ok: false)
            return false
        }
        druecken(e)
        Thread.sleep(forTimeInterval: warten)
        foto(name)
        return true
    }

    /// Breaking Bad direkt aus den Serien geöffnet (nicht von einer Folge
    /// aus): S2 F1 ist angefangen (tools/simulator/einrichten.py), also soll
    /// Staffel 2 gewählt sein — wie im Browser, nicht Staffel 1. Die Folge
    /// S2 F1 („Sieben Dreissig Sieben") gibt es nur in Staffel 2. Am
    /// Fernseher dazu: hinunter auf die gewählte Staffel, dann auf die
    /// nächste Folge — danach wieder hinauf zu den Knöpfen.
    func staffelDerNaechstenFolge() {
        Thread.sleep(forTimeInterval: 2)
        let staffel2 = "^(Staffel 2|Season 2|2)$"
        let folge = ".*(Sieben Dreissig Sieben|Seven Thirty-Seven).*"
        let gewaehlt = alle(staffel2).matching(NSPredicate(format: "selected == true")).firstMatch.exists
        let folgeDa = alle(folge).firstMatch.exists
        foto("serie-direkt-staffel", "Staffel 2 gewählt: \(gewaehlt), Folge S2 F1 da: \(folgeDa)",
             ok: gewaehlt || folgeDa)
        #if os(tvOS)
        XCUIRemote.shared.press(.down)
        Thread.sleep(forTimeInterval: 1.2)
        let aufStaffel = fokus().map { $0.label.range(of: staffel2, options: .regularExpression) != nil } ?? false
        foto("serie-direkt-fokus-staffel", "Fokus: \(fokus()?.label ?? "keiner")", ok: aufStaffel)
        // Weiter hinunter — über „Staffel gesehen" hinweg — bis in die Folgen.
        var hinunter = 1
        var aufFolge = false
        for _ in 0..<3 {
            XCUIRemote.shared.press(.down)
            hinunter += 1
            Thread.sleep(forTimeInterval: 1.2)
            let name = fokus()?.label ?? ""
            aufFolge = name.range(of: folge, options: .regularExpression) != nil
            if aufFolge || name.range(of: "(?i)gesehen|watched", options: .regularExpression) == nil { break }
        }
        foto("serie-direkt-fokus-folge", "Fokus: \(fokus()?.label ?? "keiner")", ok: aufFolge)
        for _ in 0..<hinunter {
            XCUIRemote.shared.press(.up)
            Thread.sleep(forTimeInterval: 0.6)
        }
        #endif
    }

    func zurueck() {
        #if os(tvOS)
        XCUIRemote.shared.press(.menu)
        #elseif os(macOS)
        // Der Zurück-Knopf der Titelleiste; ⌘[ kennt die App nicht.
        let knopf = fenster.buttons.matching(identifier: "chevron.backward").firstMatch
        if knopf.exists { druecken(knopf, scrollen: false) }
        #else
        // Der Zurück-Knopf — am iPad ist der erste Knopf der Leiste der für
        // die Seitenleiste.
        let knopf = app.navigationBars.buttons.matching(NSPredicate(
            format: "identifier == 'BackButton' OR label MATCHES[c] %@",
            "^(Zurück|Back|Filme|Serien|Startseite|Suchen|Ich|Filmreihen|Movies|Shows|Home|Search)$")).firstMatch
        if sichtbar(knopf) {
            knopf.tap()
        } else {
            // Wischen vom linken Rand, wie mit dem Daumen.
            let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.01, dy: 0.5))
            start.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.8, dy: 0.5)))
        }
        #endif
        Thread.sleep(forTimeInterval: 1.5)
    }

    #if os(iOS)
    /// Am iPhone hochkant mit Schwung wischen. Quer und am iPad dagegen mit
    /// dem Finger ziehen, mitten im Inhalt: `swipeDown` begann dort so weit
    /// oben, dass es die Mitteilungszentrale aufzog oder das Fenster wegschob.
    private func wischen(von: CGFloat, nach: CGFloat) {
        let telefon = UIDevice.current.userInterfaceIdiom == .phone
        if telefon, app.frame.height > app.frame.width {
            if von > nach { app.swipeUp() } else { app.swipeDown() }
            return
        }
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: von))
            .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.6, dy: nach)))
    }
    #endif

    func nachUnten(_ mal: Int = 1) {
        for _ in 0..<mal {
            #if os(tvOS)
            XCUIRemote.shared.press(.down)
            #elseif os(macOS)
            fensterScrollen(-400)
            // Falls das Mausrad nicht ankommt: Bild ab.
            app.typeKey(.pageDown, modifierFlags: [])
            #else
            wischen(von: 0.75, nach: 0.25)
            #endif
            Thread.sleep(forTimeInterval: 1)
        }
    }

    func nachOben(_ mal: Int = 1) {
        for _ in 0..<mal {
            #if os(tvOS)
            XCUIRemote.shared.press(.up)
            #elseif os(macOS)
            fensterScrollen(400)
            app.typeKey(.pageUp, modifierFlags: [])
            #else
            wischen(von: 0.35, nach: 0.85)
            #endif
            Thread.sleep(forTimeInterval: 0.8)
        }
    }

    // MARK: - Fernbedienung (tvOS)

    #if os(tvOS)
    func fokus() -> XCUIElement? {
        let f = app.descendants(matching: .any).matching(NSPredicate(format: "hasFocus == true"))
        return f.count > 0 ? f.element(boundBy: f.count - 1) : nil
    }

    /// Mit den Pfeiltasten zum Element, wie mit der Fernbedienung.
    @discardableResult
    func fokussieren(_ ziel: XCUIElement, schritte: Int = 30) -> Bool {
        var letzter = CGRect.null
        var gleich = 0
        for _ in 0..<schritte {
            guard ziel.exists else { return false }
            if ziel.hasFocus { return true }
            guard let f = fokus() else {
                XCUIRemote.shared.press(.down)
                continue
            }
            let z = ziel.frame, ff = f.frame
            if ff.contains(CGPoint(x: z.midX, y: z.midY)) || z.contains(CGPoint(x: ff.midX, y: ff.midY)) {
                return true
            }
            let dx = z.midX - ff.midX, dy = z.midY - ff.midY
            var richtung: XCUIRemote.Button =
                abs(dy) > max(40, ff.height / 2) ? (dy > 0 ? .down : .up) : (dx > 0 ? .right : .left)
            if ff == letzter {
                gleich += 1
                if gleich >= 3 {
                    switch richtung {
                    case .down: richtung = .right
                    case .up: richtung = .left
                    case .right: richtung = .down
                    default: richtung = .up
                    }
                    gleich = 0
                }
            } else {
                gleich = 0
            }
            letzter = ff
            XCUIRemote.shared.press(richtung)
            Thread.sleep(forTimeInterval: 0.4)
        }
        return false
    }
    #endif
}
