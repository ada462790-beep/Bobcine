// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

/// Weitere Filme und Serien einer Person (Issue #9): nachsichtig lesen,
/// Art, Rolle und Folgen.
final class FilmografieTests: XCTestCase {

    override func tearDown() {
        Sprache.setzen(Sprache.quelle, merken: false)
        super.tearDown()
    }

    func testLesen() throws {
        let json = #"""
        {"verfuegbar":true,
         "vorhanden":[{"id":"it_1","libraryId":"lib_1","kind":"movie","title":"Da","matchState":"matched","addedAt":"2026-10-23T13:35:52+02:00"}],
         "fehlend":[
           {"art":"series","tmdbId":4004,"titel":"Hauptrolle","originaltitel":"Main Part","jahr":2020,
            "erscheint":"2020-01-01","erschienen":true,"poster":"/api/v1/wishes/poster/w185/haupt.jpg",
            "rolle":"Kommissarin","folgen":12,"beschreibung":"","wunsch":{"id":"w1","state":"open"}},
           {"art":"movie","tmdbId":"3003","titel":"Kommt","erscheint":"2099-03-01","erschienen":false,"rolle":"","folgen":0,"wunsch":null},
           {"art":"movie","titel":"ohne Kennung"}]}
        """#
        let f = try JSONDecoder.bobcine.decode(Filmografie.self, from: Data(json.utf8))
        XCTAssertTrue(f.verfuegbar)
        XCTAssertEqual(f.vorhanden.map(\.id), ["it_1"])
        XCTAssertEqual(f.fehlend.map(\.id), ["series:4004", "movie:3003"])
        XCTAssertEqual(f.fehlend[0].rollenZeile, "als Kommissarin · 12 Folgen")
        XCTAssertEqual(f.fehlend[0].film.wunsch?.state, "open")
        XCTAssertEqual(f.fehlend[1].rollenZeile, "")
        XCTAssertFalse(f.fehlend[1].film.istErschienen)
        let neu = f.fehlend[1].mit(wunsch: WunschStand(id: "w2", state: "open"))
        XCTAssertEqual(neu.film.wunsch?.id, "w2")
        XCTAssertEqual(neu.id, "movie:3003")
    }

    func testLeer() throws {
        let f = try JSONDecoder.bobcine.decode(Filmografie.self, from: Data("{}".utf8))
        XCTAssertFalse(f.verfuegbar)
        XCTAssertTrue(f.fehlend.isEmpty)
        XCTAssertTrue(f.vorhanden.isEmpty)
    }
}
