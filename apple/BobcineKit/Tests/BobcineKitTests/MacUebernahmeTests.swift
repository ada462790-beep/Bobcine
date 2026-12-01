// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import XCTest
@testable import BobcineKit

// Mac: Einstellungen und Downloads der App unter ihrem alten Namen (Bobine,
// org.bobine.app) übernehmen — ohne eine schon benutzte Bobcine-App zu
// überschreiben.

final class MacUebernahmeTests: XCTestCase {

    private func frisch() -> UserDefaults {
        UserDefaults(suiteName: "bobcine.test." + UUID().uuidString)!
    }

    private func liste(_ adressen: [String]) -> Data {
        let eintraege = adressen.map { ServerEintrag(name: "nas", adresse: URL(string: $0)!) }
        return try! JSONEncoder().encode(eintraege)
    }

    private func alteEinstellungen() -> [String: Any] {
        [
            "bobine.serverliste": liste(["http://192.168.1.20:8097"]),
            "bobine.sprache": "de-CH",
            "bobine.darstellung": "hell",
            "bobine.sandbox.geprueft": true,
            "NSWindow Frame Haupt": "0 0 800 600",
        ]
    }

    func testEinstellungenKommenMit() {
        let defaults = frisch()
        XCTAssertTrue(MacUebernahme.lohntSich(defaults: defaults))
        let n = MacUebernahme.einstellungen(alteEinstellungen(), nach: defaults)
        XCTAssertEqual(n, 3)
        XCTAssertEqual(defaults.string(forKey: "bobine.sprache"), "de-CH")
        XCTAssertEqual(defaults.string(forKey: "bobine.darstellung"), "hell")
        XCTAssertNil(defaults.object(forKey: "NSWindow Frame Haupt"), "nur die eigenen Schlüssel")
        XCTAssertFalse(defaults.bool(forKey: "bobine.sandbox.geprueft"), "der Sandbox-Hinweis prüft für die neue App neu")
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        XCTAssertEqual(store.server.map(\.adresse.absoluteString), ["http://192.168.1.20:8097"])
        XCTAssertFalse(MacUebernahme.lohntSich(defaults: defaults))
    }

    func testBenutzteAppBleibtUnberuehrt() {
        let defaults = frisch()
        defaults.set(liste(["http://10.0.0.5:8097"]), forKey: "bobine.serverliste")
        defaults.set("en-US", forKey: "bobine.sprache")
        XCTAssertEqual(MacUebernahme.einstellungen(alteEinstellungen(), nach: defaults), 0)
        XCTAssertEqual(defaults.string(forKey: "bobine.sprache"), "en-US")
        XCTAssertFalse(MacUebernahme.lohntSich(defaults: defaults))
    }

    func testLeereListeZaehltAlsUnbenutzt() {
        // TokenStore legt beim ersten Lesen eine leere Liste an.
        let defaults = frisch()
        _ = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults).server
        XCTAssertEqual(MacUebernahme.einstellungen(alteEinstellungen(), nach: defaults), 3)
    }

    func testOhneAlteServerNichts() {
        let defaults = frisch()
        XCTAssertEqual(MacUebernahme.einstellungen(["bobine.sprache": "de-CH"], nach: defaults), 0)
        XCTAssertNil(defaults.object(forKey: "bobine.sprache"))
    }

    func testAusOrdnerMitDownloads() throws {
        let fm = FileManager.default
        let wurzel = fm.temporaryDirectory.appendingPathComponent("uebernahme-" + UUID().uuidString)
        defer { try? fm.removeItem(at: wurzel) }
        let data = wurzel.appendingPathComponent("org.bobine.app/Data")
        let prefs = data.appendingPathComponent("Library/Preferences")
        let dl = data.appendingPathComponent("Library/Application Support/Bobine/Downloads")
        try fm.createDirectory(at: prefs, withIntermediateDirectories: true)
        try fm.createDirectory(at: dl, withIntermediateDirectories: true)
        let plist = try PropertyListSerialization.data(fromPropertyList: alteEinstellungen(), format: .binary, options: 0)
        try plist.write(to: prefs.appendingPathComponent("org.bobine.app.plist"))
        try Data("film".utf8).write(to: dl.appendingPathComponent("a1.mp4"))
        try Data("[]".utf8).write(to: dl.appendingPathComponent("katalog.json"))

        let ziel = wurzel.appendingPathComponent("neu/Downloads")
        let defaults = frisch()
        // Gewählt wird der Ordner über „Data" — auch das geht.
        let e = try MacUebernahme.ausOrdner(wurzel.appendingPathComponent("org.bobine.app"),
                                            defaults: defaults, downloads: ziel)
        XCTAssertEqual(e, MacUebernahme.Ergebnis(einstellungen: 3, downloads: 1))
        XCTAssertTrue(fm.fileExists(atPath: ziel.appendingPathComponent("a1.mp4").path))
        XCTAssertTrue(fm.fileExists(atPath: ziel.appendingPathComponent("katalog.json").path))
        XCTAssertTrue(fm.fileExists(atPath: dl.appendingPathComponent("a1.mp4").path), "kopiert, nicht verschoben")

        // Ein zweites Mal: schon eingerichtet.
        XCTAssertThrowsError(try MacUebernahme.ausOrdner(data, defaults: defaults, downloads: ziel)) {
            XCTAssertEqual($0 as? MacUebernahme.Fehler, .schonEingerichtet)
        }
        // Ein falscher Ordner.
        XCTAssertThrowsError(try MacUebernahme.ausOrdner(wurzel, defaults: frisch(), downloads: ziel)) {
            XCTAssertEqual($0 as? MacUebernahme.Fehler, .keineDaten)
        }
    }
}
