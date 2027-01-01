// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

/// Gemeinsam schauen: Modelle und der Abgleich mit dem Stand des Servers —
/// dieselben Fälle wie in bobcine-core (ZusammenTests.kt).
final class ZusammenTests: XCTestCase {

    func testAntwortLesen() throws {
        let json = """
        {"sitzung":"s1","itemId":"i1","ticket":"t1","code":"482913","bisMs":1700000900000,
         "stand":{"positionMs":60000,"pausiert":false,"zeitMs":1700000000000,"von":"Mara"},"jetztMs":1700000000500}
        """
        let a = try JSONDecoder().decode(ZusammenAntwort.self, from: Data(json.utf8))
        XCTAssertEqual(a.sitzung, "s1")
        XCTAssertEqual(a.code, "482913")
        XCTAssertEqual(a.jetztMs, 1_700_000_000_500)
        XCTAssertEqual(a.stand, ZusammenStand(positionMs: 60000, pausiert: false, zeitMs: 1_700_000_000_000, von: "Mara"))
        XCTAssertEqual(ZusammenSitzung.codeAnzeige("482913"), "482 913")
    }

    /// Verspätete Nachrichten (volle Leitung) stellen die Uhr nicht zurück.
    func testUhrversatz() {
        var u = Uhrversatz()
        XCTAssertEqual(u.neu(500), 500)
        XCTAssertEqual(u.neu(-1_500), 500)
        XCTAssertEqual(u.neu(540), 540)
        for _ in 0..<12 { _ = u.neu(100) }
        XCTAssertEqual(u.neu(90), 100, "Altes verfällt")
    }

    func testAbgleich() {
        let t0: Int64 = 1_000_000
        let laeuft = ZusammenStand(positionMs: 60_000, pausiert: false, zeitMs: t0)
        // Läuft seit 3 s laut Server, die Uhr des Geräts geht 500 ms nach.
        XCTAssertEqual(ZusammenSitzung.sollMs(laeuft, versatzMs: 500, jetztMs: t0 + 2_500), 63_000)
        let halt = ZusammenStand(positionMs: 60_000, pausiert: true, zeitMs: t0)
        XCTAssertEqual(ZusammenSitzung.sollMs(halt, versatzMs: 0, jetztMs: t0 + 9_000), 60_000)

        var a = ZusammenSitzung.abgleich(laeuft, versatzMs: 0, istMs: 60_700, spielt: true, bereit: true, nachSprung: false, jetztMs: t0)
        XCTAssertTrue(a.nichts, "unter einer Sekunde bleibt alles")
        a = ZusammenSitzung.abgleich(laeuft, versatzMs: 0, istMs: 58_000, spielt: true, bereit: true, nachSprung: false, jetztMs: t0)
        XCTAssertEqual(a, ZusammenAbgleich(springenMs: 60_000, spielen: nil))
        a = ZusammenSitzung.abgleich(laeuft, versatzMs: 0, istMs: 58_000, spielt: true, bereit: true, nachSprung: true, jetztMs: t0)
        XCTAssertTrue(a.nichts, "kurz nach einem Sprung gilt eine grössere Toleranz")
        a = ZusammenSitzung.abgleich(halt, versatzMs: 0, istMs: 60_000, spielt: true, bereit: true, nachSprung: false, jetztMs: t0)
        XCTAssertEqual(a, ZusammenAbgleich(springenMs: nil, spielen: false))
        a = ZusammenSitzung.abgleich(laeuft, versatzMs: 0, istMs: 10_000, spielt: false, bereit: true, nachSprung: false, jetztMs: t0 + 1_000)
        XCTAssertEqual(a, ZusammenAbgleich(springenMs: 61_000, spielen: true))
        a = ZusammenSitzung.abgleich(halt, versatzMs: 0, istMs: 10_000, spielt: true, bereit: false, nachSprung: false, jetztMs: t0)
        XCTAssertEqual(a, ZusammenAbgleich(springenMs: nil, spielen: false), "Pause gilt auch, während der Player lädt")
        a = ZusammenSitzung.abgleich(halt, versatzMs: 0, istMs: 20_000, spielt: false, bereit: true, nachSprung: false, jetztMs: t0)
        XCTAssertEqual(a, ZusammenAbgleich(springenMs: 60_000, spielen: nil), "auch pausiert an die richtige Stelle")
    }

    /// Filme in Teilen: Die Sitzung rechnet über alle Teile (wie Web und
    /// Android), der Player springt im laufenden Teil — oder gar nicht,
    /// wenn die Stelle in einem anderen liegt (dann startet jener Teil).
    func testStelleImTeil() {
        XCTAssertEqual(ZusammenSitzung.imTeil(65_000, vorherMs: 0, teilMs: 0, mehrereTeile: false), 65_000)
        XCTAssertEqual(ZusammenSitzung.imTeil(65_000, vorherMs: 3_600_000, teilMs: 0, mehrereTeile: false), 65_000,
                       "eine einzelne Datei kennt kein Davor")
        // Teil 2 läuft (Teil 1 dauert eine Stunde, Teil 2 eine halbe).
        XCTAssertEqual(ZusammenSitzung.imTeil(3_700_000, vorherMs: 3_600_000, teilMs: 1_800_000, mehrereTeile: true), 100_000)
        XCTAssertNil(ZusammenSitzung.imTeil(1_000_000, vorherMs: 3_600_000, teilMs: 1_800_000, mehrereTeile: true),
                     "die Stelle liegt in Teil 1")
        XCTAssertNil(ZusammenSitzung.imTeil(5_400_000, vorherMs: 3_600_000, teilMs: 1_800_000, mehrereTeile: true),
                     "die Stelle liegt hinter Teil 2")
        XCTAssertEqual(ZusammenSitzung.imTeil(1_000_000, vorherMs: 0, teilMs: 3_600_000, mehrereTeile: true), 1_000_000)
    }
}
