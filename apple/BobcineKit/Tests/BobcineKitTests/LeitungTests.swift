// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation
import XCTest
@testable import BobcineKit

/// Die Leitung auf dem Gerät für selbst ausgestellte Zertifikate unter einem
/// öffentlichen Namen (App Transport Security lässt sie dort nicht direkt zu).
final class LeitungTests: XCTestCase {

    func testWannNoetig() {
        for (adresse, noetig) in [
            ("https://name.example:8097", true), ("https://NAME.synology.me", true), ("wss://name.example:8097/x", true),
            ("https://192.0.2.5:8097", true), ("https://[2001:db8::5]:8097", true),
            ("https://192.168.1.5:8097", false), ("https://127.0.0.1:8920", false), ("https://[fd00::5]:8097", false), ("https://nas.tail1.ts.net", true), ("https://nas:8097", false),
            ("https://nas.local:8097", false), ("http://name.example:8097", false), ("https://1.2.3.example", true),
        ] {
            XCTAssertEqual(Leitung.noetig(URL(string: adresse)!), noetig, adresse)
        }
    }

    /// Ohne Fingerabdruck geht alles den gewöhnlichen Weg, und über eine
    /// Adresse im Heimnetz auch mit einem.
    func testNurWennFestgenagelt() async {
        let name = URL(string: "https://ohne-abdruck.example:8097/api/v1/hello")!
        let a = await Leitung.adresse(name)
        XCTAssertEqual(a, name)
        let ip = URL(string: "https://192.168.1.9:8097/api/v1/hello")!
        Vertrauen.setzen(String(repeating: "a", count: 64), fuer: ip)
        let b = await Leitung.adresse(ip)
        XCTAssertEqual(b, ip)
    }

    #if canImport(Darwin)
    private func tuer(_ url: URL) async throws -> URL {
        Vertrauen.setzen(String(repeating: "b", count: 64), fuer: url)
        let a = await Leitung.anfrage(URLRequest(url: url))
        XCTAssertEqual(a.url?.host, "127.0.0.1")
        XCTAssertEqual(a.url?.path, url.path)
        XCTAssertEqual(a.value(forHTTPHeaderField: "Host"), "\(url.host!):\(url.port!)")
        return try XCTUnwrap(a.url)
    }

    func testDerselbePortUndSeinZertifikat() async throws {
        let url = URL(string: "https://eins.example:8097/api/v1/hello")!
        let a = try await tuer(url), b = try await tuer(url)
        XCTAssertEqual(a, b)
        XCTAssertEqual(Vertrauen.erwartet(host: "127.0.0.1", port: a.port!), String(repeating: "b", count: 64),
                       "an der Tür gilt das Zertifikat des Servers dahinter")
        let andere = try await tuer(URL(string: "https://zwei.example:8097/api/v1/hello")!)
        XCTAssertNotEqual(a.port, andere.port, "je Server eine Tür")
        // Nach dem Schliessen dieselbe Nummer: Der Zwischenspeicher der
        // Bilder und angefangene Downloads stehen unter dieser Adresse.
        XCTAssertTrue(Tunnel.shared.schliessen(port: a.port!))
        try await Task.sleep(for: .milliseconds(300))
        let wieder = try await tuer(url)
        XCTAssertEqual(wieder.port, a.port)
    }

    /// Den Namen gibt es nicht: Das soll auch dastehen, nicht „keine
    /// sichere Verbindung".
    func testWasWirklichLosWar() async throws {
        let url = URL(string: "https://gibt-es-nicht.invalid:8097/api/v1/hello")!
        Vertrauen.setzen(String(repeating: "c", count: 64), fuer: url)
        do {
            _ = try await Leitung.daten(von: url)
            XCTFail("darf nicht gehen")
        } catch {
            XCTAssertEqual((error as? URLError)?.code, .cannotFindHost, "\(error)")
        }
    }
    #endif
}
