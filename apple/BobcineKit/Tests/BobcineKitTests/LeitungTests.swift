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

    /// Ohne Fingerabdruck geht alles den gewöhnlichen Weg, und im Heimnetz
    /// auch mit einem.
    func testNurWennFestgenagelt() async {
        let name = URL(string: "https://ohne-abdruck.example:8097/api/v1/hello")!
        let a = await Leitung.weg(name)
        XCTAssertNil(a)
        let ip = URL(string: "https://192.168.1.9:8097/api/v1/hello")!
        Vertrauen.setzen(String(repeating: "a", count: 64), fuer: ip)
        let b = await Leitung.weg(ip)
        XCTAssertNil(b)
    }

    /// „Gemeinsam schauen" geht über wss — unter demselben Zertifikat.
    func testWebSocketIstFestgenagelt() {
        let server = URL(string: "https://socke.example:8097")!
        XCTAssertFalse(Vertrauen.festgenagelt(URL(string: "wss://socke.example:8097/x")!))
        Vertrauen.setzen(String(repeating: "d", count: 64), fuer: server)
        XCTAssertTrue(Vertrauen.festgenagelt(URL(string: "wss://socke.example:8097/x")!))
        XCTAssertFalse(Vertrauen.festgenagelt(URL(string: "ws://socke.example:8097/x")!))
        XCTAssertFalse(Vertrauen.festgenagelt(URL(string: "http://socke.example:8097/x")!))
    }

    #if canImport(Darwin)
    private func weg(_ text: String) async throws -> Leitung.Weg {
        let url = URL(string: text)!
        Vertrauen.setzen(String(repeating: "b", count: 64), fuer: url)
        let w = await Leitung.weg(url)
        return try XCTUnwrap(w)
    }

    func testLokalerNameUndSeinZertifikat() async throws {
        let a = try await weg("https://eins.example:8097/api/v1/hello?x=1"), b = try await weg("https://eins.example:8097/api/v1/x")
        let name = try XCTUnwrap(a.url.host)
        XCTAssertTrue(name.hasPrefix("bobcine-") && !name.contains("."), name)
        XCTAssertEqual(a.url.port, 8097)
        XCTAssertEqual(a.url.path + "?" + (a.url.query ?? ""), "/api/v1/hello?x=1")
        XCTAssertEqual(a.host, "eins.example:8097")
        XCTAssertEqual(b.url.host, name, "derselbe Server, derselbe Name")
        XCTAssertEqual(Vertrauen.erwartet(host: name, port: 8097), String(repeating: "b", count: 64))
        XCTAssertEqual(Leitung.echt(a.url).absoluteString, "https://eins.example:8097/api/v1/hello?x=1")
        let andere = try await weg("https://zwei.example:8097/")
        XCTAssertNotEqual(andere.url.host, name)
    }

    /// Der WebSocket muss durch die Leitung: Am echten Namen lehnt das System
    /// das eigene Zertifikat ab, und niemand schaut von unterwegs gemeinsam.
    func testWebSocketGehtDurchDieLeitung() async throws {
        let server = URL(string: "https://drei.example:8097")!
        Vertrauen.setzen(String(repeating: "b", count: 64), fuer: server)
        let ws = await APIClient(baseURL: server).webSocket("/zusammen/verbindung", ["ticket": "t"])
        defer { ws.cancel() }
        let url = try XCTUnwrap(ws.originalRequest?.url)
        XCTAssertEqual(url.scheme, "wss")
        XCTAssertTrue(url.host?.hasPrefix("bobcine-") == true, url.absoluteString)
        XCTAssertEqual(url.query, "ticket=t")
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

    // MARK: Wer anklopft, ohne die App zu sein

    /// Schickt `bytes` an den Vermittler; zurück kommt alles, was er antwortet,
    /// bis er auflegt (oder nach drei Sekunden).
    private func anklopfen(_ bytes: [UInt8]) async throws -> [UInt8] {
        let port = try XCTUnwrap(Vermittler.shared.portFuerTests)
        return await withCheckedContinuation { fertig in
            DispatchQueue.global().async {
                let s = socket(AF_INET, SOCK_STREAM, 0)
                defer { close(s) }
                var frist = timeval(tv_sec: 3, tv_usec: 0)
                setsockopt(s, SOL_SOCKET, SO_RCVTIMEO, &frist, socklen_t(MemoryLayout<timeval>.size))
                var z = sockaddr_in()
                z.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
                z.sin_family = sa_family_t(AF_INET)
                z.sin_port = port.bigEndian
                z.sin_addr.s_addr = inet_addr("127.0.0.1")
                _ = withUnsafePointer(to: &z) {
                    $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { connect(s, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) }
                }
                _ = bytes.withUnsafeBytes { send(s, $0.baseAddress, $0.count, 0) }
                var alles: [UInt8] = [], puffer = [UInt8](repeating: 0, count: 1024)
                while true {
                    let n = recv(s, &puffer, puffer.count, 0)
                    if n <= 0 { break }
                    alles += puffer[0..<n]
                }
                fertig.resume(returning: alles)
            }
        }
    }

    func testFremdeBekommenNichts() async throws {
        let w = try await weg("https://eins.example:8097/")
        let eigenes = Self.auftrag(w.url.host!, 8097)
        // Ohne Anmeldung: abgelehnt, und das Ziel wird gar nicht gelesen.
        let ohne = try await anklopfen(Self.zusammen([[5, 1, 0], eigenes]))
        XCTAssertEqual(ohne, [5, 0xFF])
        // Falsches Geheimnis, in der richtigen Länge.
        let falsch = [UInt8](repeating: 0x61, count: 64)
        let geraten = try await anklopfen(Self.zusammen([Self.ausweis(falsch), eigenes]))
        XCTAssertEqual(geraten, [5, 2, 1, 1])
        // Ein Browser oder ein anderes Programm mit HTTP: aufgelegt.
        for text in ["GET / HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n", "CONNECT eins.example:8097 HTTP/1.1\r\n\r\n"] {
            let http = try await anklopfen(Array(text.utf8))
            XCTAssertEqual(http, [], text)
        }
        // Mit dem Geheimnis, aber zu einem Ziel, das die App nie nannte.
        let ausweis = Self.ausweis(Vermittler.shared.geheimFuerTests)
        let anderswo = try await anklopfen(Self.zusammen([ausweis, Self.auftrag("example.org", 443)]))
        XCTAssertEqual(Array(anderswo.prefix(6)), [5, 2, 1, 0, 5, 2])
    }

    private static func zusammen(_ teile: [[UInt8]]) -> [UInt8] { Array(teile.joined()) }

    /// Gruss und Anmeldung nach RFC 1928/1929.
    private static func ausweis(_ geheim: [UInt8]) -> [UInt8] {
        zusammen([[5, 1, 2, 1, 7], Array("bobcine".utf8), [UInt8(geheim.count)], geheim])
    }

    private static func auftrag(_ host: String, _ port: Int) -> [UInt8] {
        let name = Array(host.utf8)
        return zusammen([[5, 1, 0, 3, UInt8(name.count)], name, [UInt8(port >> 8), UInt8(port & 0xFF)]])
    }

    /// Die Tür des Players: ohne Medienschlüssel, mit einem falschen oder aus
    /// einer Webseite heraus geht nichts zum Server.
    func testTuerDesPlayers() async throws {
        let film = URL(string: "https://eins.example:8097/api/v1/stream/f1?key=richtig")!
        Vertrauen.setzen(String(repeating: "b", count: 64), fuer: film)
        let offen = await Durchreiche.shared.adresse(fuer: film)
        let tuer = try XCTUnwrap(offen)
        XCTAssertEqual(tuer.host, "127.0.0.1")
        func status(_ key: String?, _ kopf: [String: String] = [:]) async throws -> Int {
            var t = URLComponents(url: tuer, resolvingAgainstBaseURL: false)!
            t.queryItems = key.map { [URLQueryItem(name: "key", value: $0)] }
            var r = URLRequest(url: t.url!)
            kopf.forEach { r.setValue($1, forHTTPHeaderField: $0) }
            return ((try await URLSession.shared.data(for: r)).1 as? HTTPURLResponse)?.statusCode ?? 0
        }
        let ohne = try await status(nil), falsch = try await status("geraten")
        let seite = try await status("richtig", ["Origin": "https://boese.example"])
        let richtig = try await status("richtig")
        XCTAssertEqual([ohne, falsch, seite], [400, 400, 400])
        XCTAssertEqual(richtig, 502, "kommt durch — nur gibt es den Server nicht")
    }

    /// Die App schlief, und iOS nahm ihr den Port weg: Der nächste Film
    /// bekommt eine Tür, hinter der wieder jemand steht.
    func testTuerDesPlayersNachDemAufwachen() async throws {
        let film = URL(string: "https://drei.example:8097/api/v1/stream/f1?key=k")!
        Vertrauen.setzen(String(repeating: "b", count: 64), fuer: film)
        let erste = await Durchreiche.shared.adresse(fuer: film)
        let nochmal = await Durchreiche.shared.adresse(fuer: film)
        XCTAssertNotNil(erste)
        XCTAssertEqual(erste, nochmal, "solange sie offen ist, bleibt es dieselbe")
        Durchreiche.shared.zuschlagen()
        try await Task.sleep(for: .milliseconds(300))
        let danach = await Durchreiche.shared.adresse(fuer: film)
        let tuer = try XCTUnwrap(danach)
        let status = ((try await URLSession.shared.data(from: tuer)).1 as? HTTPURLResponse)?.statusCode
        XCTAssertEqual(status, 502, "es nimmt wieder jemand ab — nur gibt es den Server nicht")
    }
    #endif
}
