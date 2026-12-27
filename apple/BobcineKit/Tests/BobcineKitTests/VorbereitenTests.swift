// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

// Vorbereitete Downloads: Stufen aus download/info, Aufträge beim Server
// und die Buchhaltung im Katalog.
final class VorbereitenTests: XCTestCase {

    func testStufenAusDownloadInfo() throws {
        let info = try JSONDecoder.bobcine.decode(DownloadInfo.self, from: Data("""
        {"erlaubt":true,"vorbereiten":true,"dateien":[{"fileId":"f_1","dateiname":"Film.mkv","groesse":9000000000,"hoehe":1080,
          "stufen":[{"id":"original","hoehe":1080,"bitrate":20000000,"groesse":9000000000},
                    {"id":"720p","hoehe":720,"bitrate":4000000,"groesse":2800000000,"groesseHevc":1800000000}]}]}
        """.utf8))
        XCTAssertTrue(info.vorbereiten)
        let stufen = try XCTUnwrap(info.dateien.first?.stufen)
        XCTAssertEqual(stufen.map(\.id), ["original", "720p"])
        XCTAssertTrue(stufen[0].istOriginal)
        XCTAssertEqual(stufen[1].erwartet, 1_800_000_000)
        // Ein älterer Server ohne Stufen.
        let alt = try JSONDecoder.bobcine.decode(DownloadInfo.self, from: Data(#"{"erlaubt":true,"dateien":[{"fileId":"f","dateiname":"a.mkv","groesse":1,"hoehe":null}]}"#.utf8))
        XCTAssertFalse(alt.vorbereiten)
        XCTAssertNil(alt.dateien.first?.stufen)
    }

    private let original = DownloadStufe(id: "original", hoehe: 800, groesse: 4_000, spielbar: false)
    private let umgepackt = DownloadStufe(id: "original-mp4", hoehe: 800, groesse: 4_100)
    private let gross = DownloadStufe(id: "1080p", hoehe: 1080, groesse: 3_000)
    private let klein = DownloadStufe(id: "480p", hoehe: 480, groesse: 1_000)

    /// Eine MKV: Statt des Originals gibt es das umgepackte — und das geht
    /// der höchsten kleineren Stufe vor, auch bei einem Breitbildfilm (800
    /// Zeilen), der in der Klasse 1080p steckt.
    func testUmgepacktesOriginalGehtVor() throws {
        let mkv = DownloadDatei(fileId: "f", dateiname: "Film.mkv", groesse: 4_000, hoehe: 800,
                                stufen: [original, umgepackt, gross, klein])
        XCTAssertEqual(mkv.waehlbar(vorbereiten: true), [umgepackt, gross, klein])
        XCTAssertEqual(mkv.stufe(vorbereiten: true), umgepackt)
        XCTAssertNil(mkv.stufe(vorbereiten: false))
        // Noch einmal versuchen: dieselbe Stufe, sonst die beste.
        XCTAssertEqual(mkv.stufe(wunsch: "480p", vorbereiten: true), klein)
        XCTAssertEqual(mkv.stufe(wunsch: "original", vorbereiten: true), umgepackt)
    }

    /// Eine MP4, deren Ton das Gerät nicht kann: Der Server sagt es, und dann
    /// kommt die umgepackte. Ohne Alternative bleibt das Original.
    func testMP4MitFremdemTon() {
        let mp4 = DownloadDatei(fileId: "f", dateiname: "Film.mp4", groesse: 4_000, hoehe: 800, stufen: [original, umgepackt])
        XCTAssertEqual(mp4.waehlbar(vorbereiten: true), [umgepackt])
        XCTAssertEqual(mp4.waehlbar(vorbereiten: false), [original])
        let spielt = DownloadStufe(id: "original", hoehe: 800, groesse: 4_000, spielbar: true)
        let gut = DownloadDatei(fileId: "f", dateiname: "Film.mp4", groesse: 4_000, hoehe: 800, stufen: [spielt, klein])
        XCTAssertEqual(gut.waehlbar(vorbereiten: true), [spielt, klein])
        XCTAssertEqual(gut.stufe(vorbereiten: true), spielt)
    }

    func testSpielbarAusDownloadInfo() throws {
        let s = try JSONDecoder.bobcine.decode([DownloadStufe].self, from: Data(
            #"[{"id":"original","hoehe":800,"groesse":1,"spielbar":false},{"id":"original-mp4","hoehe":800,"groesse":1}]"#.utf8))
        XCTAssertEqual(s.map(\.spielbar), [false, nil])
        XCTAssertEqual(s.map(\.istUmgepackt), [false, true])
    }

    /// Beim Fragen und beim Bestellen nennt die App, was das Gerät ohne
    /// Server spielt — HLS gehört nicht dazu.
    func testAppNenntWasDasGeraetSpielt() async throws {
        AntwortServer.antworte { r in
            r.httpMethod == "POST"
                ? .init(status: 202, rumpf: """
                {"id":"d1","fileId":"f_1","itemId":"it_1","titel":"Film","stufe":"original-mp4","hoehe":800,"dringend":true,
                 "codec":"hevc","container":"mp4","zustand":"wartet","prozent":0,"groesse":4100,"dateiname":"Film.mp4"}
                """)
                : .init(status: 200, rumpf: #"{"erlaubt":true,"dateien":[]}"#)
        }
        func abfrage() throws -> [String: String] {
            let url = try XCTUnwrap(AntwortServer.letzte?.url)
            let teile = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
            return Dictionary(uniqueKeysWithValues: teile.map { ($0.name, $0.value ?? "") })
        }
        let client = AntwortServer.client()
        _ = try await client.downloadInfo(itemId: "it_1")
        let gefragt = try abfrage()
        XCTAssertEqual(gefragt["containers"], "mp4,mov")
        XCTAssertTrue(gefragt["codecs"]?.contains("h264") == true)
        XCTAssertTrue(gefragt["audio"]?.contains("aac") == true)
        let auftrag = try await client.downloadBestellen(fileId: "f_1", stufe: "original-mp4", dringend: true)
        XCTAssertEqual(auftrag.dateiname, "Film.mp4")
        XCTAssertEqual(try abfrage(), gefragt, "beim Bestellen gilt dasselbe wie beim Fragen")
    }

    func testAuftragLesenUndWeg() async throws {
        AntwortServer.antworte { r in
            if r.url?.path == "/api/v1/downloads/d1" {
                return .init(status: 200, rumpf: """
                {"id":"d1","fileId":"f_1","itemId":"it_1","titel":"Film","stufe":"720p","hoehe":720,"dringend":false,
                 "codec":"hevc","container":"mp4","zustand":"fertig","prozent":100,"groesse":1234,
                 "dateiname":"Film (720p).mp4","adresse":"/api/v1/stream/f_1/vorbereitet/d1"}
                """)
            }
            return .init(status: 404, rumpf: #"{"error":"nicht gefunden"}"#)
        }
        let client = AntwortServer.client()
        let geholt = try await client.downloadAuftrag(id: "d1")
        let a = try XCTUnwrap(geholt)
        XCTAssertEqual(a.zustand, .fertig)
        let roh = await client.vorbereitetAnfrage(a)
        let anfrage = try XCTUnwrap(roh)
        XCTAssertEqual(anfrage.url?.path, "/api/v1/stream/f_1/vorbereitet/d1")
        XCTAssertEqual(anfrage.value(forHTTPHeaderField: "Authorization"), "Bearer GEHEIM")
        XCTAssertNil(anfrage.url?.query)
        let weg = try await client.downloadAuftrag(id: "anderer")
        XCTAssertNil(weg)
    }

    func testKatalogVorbereitung() throws {
        let item = try JSONDecoder.bobcine.decode(Item.self, from: Data("""
        {"id":"it_1","libraryId":"lib_1","kind":"movie","title":"Film","matchState":"matched",
         "addedAt":"2026-01-01T10:00:00Z","runtimeMs":6000000}
        """.utf8))
        var e = DownloadEintrag(fileId: "f_1", item: item, serverId: "s", accountId: "a",
                                dateiname: "Film (720p).mp4", groesse: 1000, hoehe: 720)
        e.auftragId = "d1"
        e.zustand = .vorbereitung
        var k = DownloadKatalog()
        XCTAssertTrue(k.aufnehmen(e))
        XCTAssertEqual(k.offeneAuftraege(serverId: "s", accountId: "a").count, 1)
        XCTAssertTrue(k.offeneAuftraege(serverId: "s", accountId: "anderes").isEmpty)
        k.vorbereitung("f_1", prozent: 40)
        XCTAssertEqual(k["f_1"]?.anteil ?? 0, 0.4, accuracy: 0.001)
        XCTAssertEqual(k.nochNoetig, 1000)
        k.vorbereitet("f_1")
        XCTAssertEqual(k["f_1"]?.zustand, .wartet)
        k.fertig("f_1", lokalerName: "f_1.mp4", groesse: 1000)
        XCTAssertEqual(k.offeneAuftraege(serverId: "s", accountId: "a").count, 1, "fertig, aber beim Server noch nicht weggeräumt")
        k.auftragErledigt("f_1")
        XCTAssertTrue(k.offeneAuftraege(serverId: "s", accountId: "a").isEmpty)
    }
}
