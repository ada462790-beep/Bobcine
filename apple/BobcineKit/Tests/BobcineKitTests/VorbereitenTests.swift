// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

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
