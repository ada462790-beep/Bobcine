// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if canImport(AVFoundation)
import Foundation
import XCTest
@testable import BobcineKit

/// Immer wieder zum ersten Mal verbinden: Wie lange dauert es, und geht es
/// jedes Mal? Läuft nur im Labor (`tools/simulator/fern_labor.py`) mit
/// BOBCINE_DAUERLAUF=<Anzahl>, auf dem Mac und im iPhone-Simulator.
@MainActor
final class VerbindungsDauerlaufTests: XCTestCase {
    private var heim = "", ziel = URL(string: "https://x.example")!, anzahl = 0

    override func setUp() async throws {
        let u = ProcessInfo.processInfo.environment
        guard let h = u["BOBCINE_LABOR_HEIM"], let i = u["BOBCINE_LABOR_IP"], let n = u["BOBCINE_DAUERLAUF"].flatMap(Int.init), n > 0 else {
            throw XCTSkip("nur im Labor, mit BOBCINE_DAUERLAUF")
        }
        (heim, ziel, anzahl) = (h, URL(string: "https://\(i):8197")!, n)
    }

    private struct Ergebnis: Sendable { let dauer: Double, fehler: String?, spur: [String] }

    /// Ein frischer Client fragt /hello unter der öffentlichen Adresse, mit
    /// viel Geduld: Was länger dauert als die Frist der App, soll sichtbar
    /// werden und nicht als „nicht erreichbar" verschwinden.
    private func fragen(_ ziel: URL, frist: TimeInterval = 60) async -> Ergebnis {
        let beginn = Date()
        do {
            let b = try await APIClient(baseURL: ziel).schauen(ziel, frist: frist)
            b.ueber.finishTasksAndInvalidate()
            return Ergebnis(dauer: Date().timeIntervalSince(beginn), fehler: nil, spur: [])
        } catch {
            return Ergebnis(dauer: Date().timeIntervalSince(beginn), fehler: APIClient.spurText(error), spur: [])
        }
    }

    private func bericht(_ name: String, _ e: [Ergebnis]) {
        let d = e.map(\.dauer).sorted()
        func p(_ x: Double) -> String { String(format: "%.2f", d[min(d.count - 1, Int(Double(d.count) * x))]) }
        let fehler = Dictionary(grouping: e.compactMap(\.fehler), by: { $0 }).mapValues(\.count)
        print("[dauer] \(name): \(e.count)×, Mitte \(p(0.5)) s, 95 % \(p(0.95)) s, längste \(p(1)) s, über 4 s: \(d.filter { $0 > 4 }.count), Fehler \(fehler)")
    }

    private func reihe(_ name: String, kalt: Bool, _ n: Int) async -> [Ergebnis] {
        var alle: [Ergebnis] = []
        for i in 0..<n {
            if kalt { Vermittler.shared.zuschlagen() }
            _ = Spur.abholen()
            let e = await fragen(ziel), spur = Spur.abholen()
            if e.fehler != nil || e.dauer > 2 || i == 0 {
                print("[dauer] \(name) Nr. \(i): \(String(format: "%.2f", e.dauer)) s \(e.fehler ?? "ok")")
                for z in spur { print("[dauer]     \(z)") }
            }
            alle.append(e)
        }
        bericht(name, alle)
        return alle
    }

    private final class Last: @unchecked Sendable {
        private let schloss = NSLock()
        private var aus = false
        init() {
            for _ in 0..<(ProcessInfo.processInfo.activeProcessorCount * 4) {
                let t = Thread { [self] in
                    var x = 1.0
                    while !schloss.withLock({ aus }) { for i in 1..<200_000 { x = (x + Double(i)).squareRoot() } }
                    if x < 0 { print(x) }
                }
                t.qualityOfService = .userInitiated
                t.start()
            }
        }
        func ende() { schloss.withLock { aus = true } }
    }

    /// Zuerst, was die App wirklich tut: eine neue App, ein Link, ihre Fristen.
    func test1LinkMitDenFristenDerApp() async throws {
        struct Hallo: Decodable { let zertifikat: String?, kennung: String? }
        let (roh, _) = try await URLSession.shared.data(from: URL(string: heim + "/api/v1/hello")!)
        let hallo = try JSONDecoder().decode(Hallo.self, from: roh)
        var t = URLComponents(string: "bobcine://verbinden")!
        t.queryItems = [.init(name: "adresse", value: ziel.absoluteString), .init(name: "zertifikat", value: hallo.zertifikat),
                        .init(name: "kennung", value: hallo.kennung)]
        let link = try XCTUnwrap(Verbindungslink(t.url!))
        var schlecht = 0
        for name in ["ruhig", "unter Last"] {
            let last = name == "ruhig" ? nil : Last()
            var alle: [Ergebnis] = []
            for i in 0..<anzahl {
                Vermittler.shared.zuschlagen()
                _ = Spur.abholen()
                let s = Session(store: TokenStore(fach: SpeicherGeheimfach(), defaults: UserDefaults(suiteName: "dauer-\(UUID().uuidString)")!))
                let beginn = Date()
                await s.linkVerbinden(link)
                let da = s.stage == .unterwegs, dauer = Date().timeIntervalSince(beginn)
                alle.append(Ergebnis(dauer: dauer, fehler: da ? nil : "nicht verbunden", spur: []))
                let spur = Spur.abholen()
                if !da || dauer > 2 || i == 0 {
                    print("[dauer] Link \(name) Nr. \(i): \(String(format: "%.2f", dauer)) s \(da ? "ok" : "\(s.stage)")")
                    for z in spur { print("[dauer]     \(z)") }
                }
            }
            last?.ende()
            bericht("Link, \(name)", alle)
            schlecht += alle.filter { $0.fehler != nil }.count
        }
        XCTAssertEqual(schlecht, 0, "der Server lief die ganze Zeit")
    }

    /// Nach dem ersten Blick geht alles Weitere über eine andere Sitzung
    /// (`Leitung.sitzung`). Dort blieb im Rundgang das Einlösen hängen.
    func test3GleichDanachFragen() async throws {
        struct Hallo: Decodable { let zertifikat: String? }
        let (roh, _) = try await URLSession.shared.data(from: URL(string: heim + "/api/v1/hello")!)
        let zert = try JSONDecoder().decode(Hallo.self, from: roh).zertifikat
        for (name, pause) in [("gleich danach", 0.0), ("nach 21 s Pause", 21.0)] {
            var alle: [Ergebnis] = []
            for i in 0..<(pause > 0 ? 12 : anzahl) {
                _ = Spur.abholen()
                let client = APIClient(baseURL: ziel)
                _ = await fragen(ziel)
                await client.pinnen(zert)
                await client.neueVerbindungen()
                if pause > 0 { try await Task.sleep(for: .seconds(pause)) }
                let beginn = Date()
                var fehler: String?
                do { _ = try await client.hello(frist: 60) } catch { fehler = APIClient.spurText(error) }
                let e = Ergebnis(dauer: Date().timeIntervalSince(beginn), fehler: fehler, spur: [])
                let spur = Spur.abholen()
                if fehler != nil || e.dauer > 2 || i == 0 {
                    print("[dauer] \(name) Nr. \(i): \(String(format: "%.2f", e.dauer)) s \(fehler ?? "ok")")
                    for z in spur { print("[dauer]     \(z)") }
                }
                alle.append(e)
            }
            bericht(name, alle)
            XCTAssertEqual(alle.filter { $0.fehler != nil || $0.dauer > 9 }.count, 0, name)
        }
    }

    func test2Dauer() async throws {
        var alle = await reihe("kalte Leitung", kalt: true, anzahl)
        alle += await reihe("warme Leitung", kalt: false, anzahl)
        let last = Last()
        alle += await reihe("kalt unter Last", kalt: true, anzahl)
        var viele: [Ergebnis] = []
        for _ in 0..<max(1, anzahl / 10) {
            Vermittler.shared.zuschlagen()
            let ziel = ziel
            viele += await withTaskGroup(of: Ergebnis.self) { g in
                for _ in 0..<10 { g.addTask { await self.fragen(ziel) } }
                var a: [Ergebnis] = []
                for await e in g { a.append(e) }
                return a
            }
        }
        last.ende()
        bericht("zehn zugleich, kalt, unter Last", viele)
        alle += viele
        XCTAssertEqual(alle.filter { $0.fehler != nil }.count, 0, "der Server lief die ganze Zeit")
    }
}
#endif
