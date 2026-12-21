// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

/// Fehlende Staffeln und Folgen einer Serie (serie_fehlend.go): lesen, in
/// die Staffel-Leiste einreihen, fehlende Folgen an ihren Platz, die
/// Staffeln in den Wunsch-Vorschlägen und der Name eines Staffelwunschs.
final class StaffelLueckenTests: XCTestCase {

    override func tearDown() {
        Sprache.setzen(Sprache.quelle, merken: false)
        super.tearDown()
    }

    private func item(_ id: String, _ kind: String, _ titel: String, staffel: Int? = nil, folge: Int? = nil) -> String {
        var extra = ""
        if let staffel { extra += #","seasonNo":\#(staffel)"# }
        if let folge { extra += #","episodeNo":\#(folge)"# }
        return #"{"id":"\#(id)","libraryId":"lib_1","kind":"\#(kind)","title":"\#(titel)","matchState":"matched","addedAt":"2026-10-23T13:35:52+02:00"\#(extra)}"#
    }

    private func serie(_ zusatz: String) throws -> ItemDetail {
        let json = #"{"item":\#(item("se", "series", "Stick")),"files":[],"seasons":[\#(item("s1", "season", "Staffel 1", staffel: 1)),\#(item("s0", "season", "Specials")),\#(item("s4", "season", "Staffel 4", staffel: 4))]\#(zusatz)}"#
        return try JSONDecoder.bobcine.decode(ItemDetail.self, from: Data(json.utf8))
    }

    /// Ein älterer Server schickt nichts davon: alles wie bisher.
    func testAlterServer() throws {
        let d = try serie("")
        XCTAssertNil(d.tmdbId)
        XCTAssertNil(d.fehlendeStaffeln)
        XCTAssertEqual(StaffelLuecken.eintraege(d.seasons ?? [], fehlend: []).map(\.id), ["s1", "s4", "s0"])
    }

    func testLeisteUndFolgen() throws {
        let d = try serie(#"""
        ,"tmdbId":"500",
        "fehlendeStaffeln":[{"staffel":2,"name":"Staffel 2","folgen":3,"datum":"2026-05-01","erschienen":true,"poster":"/api/v1/wishes/poster/w185/s2.jpg","wunsch":null},
                            {"staffel":4,"folgen":2,"erschienen":true,"wunsch":{"id":"w1","state":"open"}},
                            {"staffel":3,"datum":"2099-01-01","erschienen":false,"wunsch":null}],
        "fehlendeFolgen":[{"staffel":1,"anzahl":1,"folgen":[{"nr":3,"titel":"Drei","datum":"2025-06-11","erschienen":true},
                                                          {"nr":5,"datum":"2099-02-01","erschienen":false}]}]
        """#)
        XCTAssertEqual(d.tmdbId, "500")
        let leiste = StaffelLuecken.eintraege(d.seasons ?? [], fehlend: d.fehlendeStaffeln ?? [])
        XCTAssertEqual(leiste.map(\.id), ["s1", "fehlt:2", "fehlt:3", "s4", "s0"], "nach Nummer, Specials zuletzt")
        XCTAssertNil(leiste[0].fehlt)
        XCTAssertEqual(leiste[3].fehlt?.wunsch?.id, "w1", "die leere Staffel 4 ist ausgegraut")
        XCTAssertEqual(StaffelLuecken.fehltZu(d, "fehlt:2")?.staffel, 2)
        XCTAssertEqual(StaffelLuecken.fehltZu(d, "s4")?.staffel, 4)
        XCTAssertNil(StaffelLuecken.fehltZu(d, "s1"))
        XCTAssertFalse(d.fehlendeStaffeln?.first { $0.staffel == 3 }?.wuenschbar ?? true, "kommende nicht wünschbar")
        XCTAssertTrue(d.fehlendeStaffeln?.first { $0.staffel == 2 }?.wuenschbar ?? false)

        let folgen: [Item] = try [("e1", 1), ("e2", 2), ("e4", 4)].map { paar in
            try JSONDecoder.bobcine.decode(Item.self, from: Data(item(paar.0, "episode", "Folge", staffel: 1, folge: paar.1).utf8))
        }
        let zeilen = StaffelLuecken.folgenMitLuecken(folgen, staffel: 1, fehlend: d.fehlendeFolgen)
        XCTAssertEqual(zeilen.map(\.id), ["folge:e1", "folge:e2", "fehlt:3", "folge:e4", "fehlt:5"])
        XCTAssertEqual(StaffelLuecken.folgenMitLuecken(folgen, staffel: 2, fehlend: d.fehlendeFolgen).count, 3)
    }

    func testVorschlagUndWunsch() throws {
        Sprache.setzen("de-CH", merken: false)
        let v = try JSONDecoder.bobcine.decode(WunschVorschlag.self, from: Data(#"""
        {"art":"series","titel":"Stick","jahr":2025,"tmdbId":"500","schonDa":true,"itemId":"se","schonGewuenscht":false,
         "staffeln":{"vorhanden":[1],"fehlend":[{"nr":2,"folgen":3,"schonGewuenscht":true},{"nr":4,"wunsch":{"id":"w","state":"open"}}],"kommend":[{"nr":5}]}}
        """#.utf8))
        XCTAssertEqual(v.staffeln?.vorhanden, [1])
        XCTAssertEqual(v.staffeln?.offen.map(\.nr), [2], "die eigene gewünschte zählt nicht als offen")
        XCTAssertEqual(StaffelLuecken.liste([5, 2, 1, 3]), "1–3, 5")
        XCTAssertEqual(StaffelLuecken.liste([1, 2]), "1, 2")

        let w = try JSONDecoder.bobcine.decode(Wish.self, from: Data(#"""
        {"id":"w","by":"Alex","avatar":"av-a","title":"Stick","year":2025,"state":"open","createdAt":"2026-12-03T00:00:00Z","mine":true,"staffel":2}
        """#.utf8))
        XCTAssertEqual(w.staffel, 2)
        XCTAssertTrue(w.name.contains("Stick") && w.name.contains("2"))
    }

    /// Wünsche für eine einzelne Folge (wunsch_folge.go): der Stand an der
    /// fehlenden Folge, was „Fehlende Folgen wünschen" anlegen würde, der
    /// Name in der Wunschliste und die Antwort der Sammelaktion.
    func testFolgenWuenschen() throws {
        Sprache.setzen("de-CH", merken: false)
        let d = try serie(#"""
        ,"tmdbId":"500","fehlendeStaffeln":[{"staffel":2,"erschienen":true,"wunsch":null},{"staffel":3,"erschienen":false}],
         "fehlendeFolgen":[{"staffel":1,"anzahl":2,"folgen":[{"nr":3,"erschienen":true,"wunsch":{"id":"w","state":"open"}},
           {"nr":4,"erschienen":true,"wunsch":null},{"nr":5,"erschienen":false}]}]
        """#)
        let folgen = d.fehlendeFolgen?.first?.folgen ?? []
        XCTAssertEqual(folgen.map(\.wunsch?.id), ["w", nil, nil])
        XCTAssertEqual(folgen.map(\.wuenschbar), [false, true, false])
        XCTAssertEqual(StaffelLuecken.offenZuWuenschen(d), 2, "Staffel 2 und Folge 4")
        XCTAssertEqual(StaffelLuecken.folgenName(staffel: 3, folge: 6), "S03E06")

        let w = try JSONDecoder.bobcine.decode(Wish.self, from: Data(#"""
        {"id":"w","by":"Alex","avatar":"av-a","title":"9-1-1: Lone Star","state":"open","createdAt":"2026-12-03T00:00:00Z","mine":true,"staffel":3,"folge":6}
        """#.utf8))
        XCTAssertEqual(w.name, "9-1-1: Lone Star – S03E06")

        let n = try JSONDecoder.bobcine.decode(FehlendeGewuenscht.self, from: Data(#"{"staffeln":0,"folgen":12,"schonGewuenscht":3}"#.utf8))
        XCTAssertEqual(n.folgen, 12)
        XCTAssertTrue(n.satz.contains("12"))
        XCTAssertFalse(FehlendeGewuenscht(staffeln: 0, folgen: 0).satz.isEmpty)
    }
}
