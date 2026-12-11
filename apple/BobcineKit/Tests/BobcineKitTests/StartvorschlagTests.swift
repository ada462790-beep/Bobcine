// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

/// Der Vorschlag oben auf der Startseite (Startseite.vorschlag) — dieselbe
/// Wahl wie im Browser (app.js: heldWahl).
final class StartvorschlagTests: XCTestCase {

    /// Ein Titel, wie ihn der Server schickt; `zusatz` hängt Felder an
    /// (`"progress":40` …). Ohne `bild: false` hat er einen Hintergrund.
    private func item(_ id: String, kind: String = "movie", bild: Bool = true,
                      _ zusatz: String = "") throws -> Item {
        let hintergrund = bild ? #","backdrop":"/api/v1/art/\#(id)/backdrop?v=1""# : ""
        let json = #"{"id":"\#(id)","libraryId":"lib_1","kind":"\#(kind)","title":"Titel \#(id)","matchState":"matched","addedAt":"2026-10-23T13:35:52+02:00"\#(hintergrund)\#(zusatz)}"#
        return try JSONDecoder.bobcine.decode(Item.self, from: Data(json.utf8))
    }

    private func reihe(_ key: String, _ titel: String, _ items: [Item]) -> HomeRow {
        HomeRow(key: key, title: titel, wide: nil, items: items)
    }

    /// Ohne Zufall: immer der erste Kandidat.
    private let erster: (Int) -> Int = { _ in 0 }

    func testErsteQuelleMitKandidat() throws {
        let rows = [
            reihe("resume", "Weiterschauen", [try item("a", #","progress":40"#)]),
            reihe("fuerdich", "Für dich", [try item("f1"), try item("f2")]),
            reihe("top", "Gut bewertet", [try item("t1")]),
        ]
        let v = try XCTUnwrap(Startseite.vorschlag(rows, zufall: erster))
        XCTAssertEqual(v.item.id, "f1")
        XCTAssertEqual(v.quelle, "Für dich")
    }

    func testReihenfolgeDerQuellenNichtDerReihen() throws {
        // „unberuehrt" steht beim Server weiter oben — es zählt trotzdem
        // erst „new".
        let rows = [
            reihe("unberuehrt", "Noch nicht angefangen", [try item("u1")]),
            reihe("new", "Neu dazugekommen", [try item("n1")]),
        ]
        XCTAssertEqual(Startseite.vorschlag(rows, zufall: erster)?.item.id, "n1")
    }

    func testNurUnberuehrteFilmeUndSerienMitBild() throws {
        let rows = [
            reihe("fuerdich", "Für dich", [
                try item("ohneBild", bild: false),
                try item("folge", kind: "episode"),
                try item("angefangen", #","progress":12.5"#),
                try item("fertig", #","finished":true"#),
                try item("serieGesehen", kind: "series", #","gesehen":2,"folgen":10"#),
            ]),
            reihe("top", "Gut bewertet", [try item("s1", kind: "series", #","gesehen":0,"folgen":10"#)]),
        ]
        let v = try XCTUnwrap(Startseite.vorschlag(rows, zufall: erster))
        XCTAssertEqual(v.item.id, "s1", "„Für dich“ hat keinen passenden Titel")
        XCTAssertEqual(v.quelle, "Gut bewertet")
    }

    func testNichtsAusWeiterschauen() throws {
        // Eine Folge unter „Weiterschauen" sperrt ihre Serie.
        let rows = [
            reihe("resume", "Weiterschauen", [
                try item("e1", kind: "episode", #","seriesId":"serie1","seriesTitle":"Tiefsee""#),
                try item("film1", #","progress":30"#),
            ]),
            reihe("fuerdich", "Für dich", [
                try item("serie1", kind: "series"), try item("film1"), try item("film2"),
            ]),
        ]
        XCTAssertEqual(Startseite.vorschlag(rows, zufall: erster)?.item.id, "film2")
    }

    func testZufallNurUnterDenErstenAcht() throws {
        let items = try (1...12).map { try item("f\($0)") }
        let rows = [reihe("fuerdich", "Für dich", items)]
        var gefragt: Int?
        let v = Startseite.vorschlag(rows) { n in gefragt = n; return n - 1 }
        XCTAssertEqual(gefragt, 8)
        XCTAssertEqual(v?.item.id, "f8")
        // Ein Zufall ausserhalb des Bereichs läuft nicht über.
        XCTAssertEqual(Startseite.vorschlag(rows) { _ in 99 }?.item.id, "f8")
    }

    func testBisherBleibtSolangeErPasst() throws {
        let rows = [reihe("fuerdich", "Für dich", try (1...5).map { try item("f\($0)") })]
        XCTAssertEqual(Startseite.vorschlag(rows, bisher: "f4", zufall: erster)?.item.id, "f4")
        // Inzwischen angefangen: es kommt ein anderer.
        let spaeter = [reihe("fuerdich", "Für dich", [
            try item("f1"), try item("f4", #","progress":5"#),
        ])]
        XCTAssertEqual(Startseite.vorschlag(spaeter, bisher: "f4", zufall: erster)?.item.id, "f1")
    }

    func testOhneKandidatNil() throws {
        let rows = [
            reihe("resume", "Weiterschauen", [try item("a", #","progress":40"#)]),
            reihe("genre-drama", "Drama", [try item("d1")]),
            reihe("fuerdich", "Für dich", [try item("x", bild: false)]),
        ]
        XCTAssertNil(Startseite.vorschlag(rows, zufall: erster))
        XCTAssertNil(Startseite.vorschlag([], zufall: erster))
    }

    func testLogoUndSerieWerdenGelesen() throws {
        let i = try item("m1", #","logo":"/api/v1/art/m1/logo?v=abc""#)
        XCTAssertEqual(i.logo, "/api/v1/art/m1/logo?v=abc")
        XCTAssertEqual(i.bildStand("logo"), "abc")
        let f = try item("e1", kind: "episode", #","seriesId":"s1","seriesTitle":"Tiefsee""#)
        XCTAssertEqual(f.seriesId, "s1")
        XCTAssertEqual(f.seriesTitle, "Tiefsee")
    }
}
