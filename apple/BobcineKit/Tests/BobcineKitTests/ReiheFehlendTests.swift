// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import XCTest
@testable import BobcineKit

/// Filmreihen vollständig (Issue #3): fehlende Filme lesen, mit den
/// vorhandenen in die Reihenfolge von TMDb bringen, Hinweise und Wünsche.
final class ReiheFehlendTests: XCTestCase {

    override func tearDown() {
        Sprache.setzen(Sprache.quelle, merken: false)
        super.tearDown()
    }

    private func item(_ id: String, _ titel: String) -> String {
        #"{"id":"\#(id)","libraryId":"lib_1","kind":"movie","title":"\#(titel)","matchState":"matched","addedAt":"2026-10-23T13:35:52+02:00"}"#
    }

    private func reihe(_ zusatz: String) throws -> Reihe {
        let json = #"{"id":"rh_1","name":"47 Ronin","source":"tmdb","anzahl":2,"items":[\#(item("it_1", "47 Ronin")),\#(item("it_3", "Eigener Film"))]\#(zusatz)}"#
        return try JSONDecoder.bobcine.decode(Reihe.self, from: Data(json.utf8))
    }

    /// Ein älterer Server schickt weder `reihenfolge` noch `fehlend`: alles
    /// wie bisher, nur die vorhandenen Filme.
    func testAlterServer() throws {
        let r = try reihe("")
        XCTAssertNil(r.reihenfolge)
        XCTAssertNil(r.fehlend)
        XCTAssertFalse(r.hatFehlende)
        XCTAssertEqual(r.alleFilme().map(\.id), ["it_1", "it_3"])
        XCTAssertEqual(r.anzahlText, "2 Filme", "gezählt werden nur vorhandene")
    }

    func testZusammenfuehren() throws {
        let r = try reihe(#"""
        ,"reihenfolge":["it_1","tmdb:1234","tmdb:5678","tmdb:999"],
        "fehlend":[
         {"tmdbId":5678,"titel":"47 Ronin 3","originaltitel":"47 Ronin 3","jahr":0,"erscheint":"2027-03-04",
          "erschienen":false,"poster":"","beschreibung":"","wunsch":null},
         {"tmdbId":1234,"titel":"47 Ronin 2","originaltitel":"47 Ronin 2","jahr":2022,"erscheint":"2022-10-25",
          "erschienen":true,"poster":"/api/v1/collections/rh_1/fehlend/1234/poster","beschreibung":"kurz",
          "wunsch":{"id":"w_abc","state":"open"}}
        ]
        """#)
        // tmdb:999 kam nicht mit (Kinderprofil): fällt weg. it_3 zählt TMDb
        // nicht zur Sammlung: hängt hinten an.
        XCTAssertEqual(r.alleFilme().map(\.id), ["it_1", "tmdb:1234", "tmdb:5678", "it_3"])
        XCTAssertTrue(r.hatFehlende)
        XCTAssertEqual(r.naechsterFilm?.id, "it_1", "abgespielt wird nur Vorhandenes")

        let zwei = try XCTUnwrap(r.alleFilme()[1].fehlenderFilm)
        XCTAssertEqual(zwei.hinweis, "Nicht vorhanden")
        XCTAssertEqual(zwei.jahrText, "2022")
        XCTAssertEqual(zwei.wunsch, WunschStand(id: "w_abc", state: "open"))
        XCTAssertEqual(zwei.wunsch?.text, "Gewünscht")

        let drei = try XCTUnwrap(r.alleFilme()[2].fehlenderFilm)
        XCTAssertFalse(drei.istErschienen)
        XCTAssertEqual(drei.hinweis, "Erscheint am 4.3.2027")
        XCTAssertEqual(drei.jahrText, "")
        XCTAssertNil(drei.wunsch)
        XCTAssertNil(r.alleFilme()[2].item)
    }

    /// Gleich nach dem Wünschen steht „Gewünscht" da, ohne neu zu laden.
    func testGewuenschtUeberschreibt() throws {
        let r = try reihe(#","reihenfolge":["tmdb:7","it_1"],"fehlend":[{"tmdbId":7,"titel":"Vorher"}]"#)
        XCTAssertNil(r.alleFilme().first?.fehlenderFilm?.wunsch)
        let neu = r.alleFilme(gewuenscht: [7: WunschStand(id: "w_1", state: "open")])
        XCTAssertEqual(neu.map(\.id), ["tmdb:7", "it_1", "it_3"])
        XCTAssertEqual(neu.first?.fehlenderFilm?.wunsch?.id, "w_1")
        XCTAssertEqual(neu.first?.fehlenderFilm?.titel, "Vorher")
    }

    /// Unlesbares kostet nie die ganze Reihe: ein kaputter Eintrag fällt
    /// allein weg, eine kaputte Reihenfolge lässt `items` stehen.
    func testNachsichtig() throws {
        let r = try reihe(#","reihenfolge":"kaputt","fehlend":[{"titel":"ohne Kennung"},{"tmdbId":"42","titel":"Als Text","wunsch":{"x":1}}]"#)
        XCTAssertNil(r.reihenfolge)
        XCTAssertEqual(r.fehlend?.map(\.tmdbId), [42])
        XCTAssertNil(r.fehlend?.first?.wunsch)
        // Ohne Reihenfolge: vorhandene, dann die fehlenden hinten.
        XCTAssertEqual(r.alleFilme().map(\.id), ["it_1", "it_3"])

        let kaputt = try reihe(#","fehlend":{"nein":true}"#)
        XCTAssertNil(kaputt.fehlend)
        XCTAssertEqual(kaputt.items.count, 2)
    }

    /// Nennt die Reihenfolge einen Film doppelt, erscheint er einmal; ein
    /// fehlender Film, den sie nicht nennt, hängt ganz hinten an.
    func testNichtsDoppelt() throws {
        let r = try reihe(#","reihenfolge":["it_3","it_3","tmdb:1"],"fehlend":[{"tmdbId":1,"titel":"A"},{"tmdbId":2,"titel":"B"}]"#)
        XCTAssertEqual(r.alleFilme().map(\.id), ["it_3", "tmdb:1", "it_1", "tmdb:2"])
    }

    func testHinweiseUndWunschStand() {
        let ohneDatum = FehlenderFilm(tmdbId: 1, titel: "X", erscheint: "", erschienen: false)
        XCTAssertEqual(ohneDatum.hinweis, "Noch nicht erschienen")
        let ohneFeld = FehlenderFilm(tmdbId: 1, titel: "X")
        XCTAssertEqual(ohneFeld.hinweis, "Nicht vorhanden", "ohne `erschienen` gilt er als erschienen")
        XCTAssertEqual(WunschStand(id: "w", state: "working").text, "Gewünscht · in Arbeit")
        XCTAssertEqual(WunschStand(id: "w", state: "done").text, "Gewünscht · erfüllt")
        XCTAssertTrue(WunschStand(id: "w", state: "declined").abgelehnt)
        XCTAssertTrue(WunschStand(id: "w", state: "rejected").abgelehnt)
        XCTAssertEqual(WunschStand(id: "w", state: "declined").text, "Wunsch abgelehnt")

        // Der Tag steht so, wie man ihn in der Sprache schreibt. (Die
        // Übersetzung selbst lädt `swift test` nicht — der Katalog wird
        // nur in Xcode übersetzt; geprüft wird sie mit sprache_apple_pruefen.)
        XCTAssertTrue(Sprache.setzen("en-US", merken: false))
        let bald = FehlenderFilm(tmdbId: 1, titel: "X", erscheint: "2027-03-04", erschienen: false)
        XCTAssertTrue(bald.hinweis.hasSuffix("3/4/2027"), bald.hinweis)
        XCTAssertEqual(FehlenderFilm.datum("2027-13-01"), nil, "kein Monat 13")
    }

    func testPosterWegIstBildWeg() {
        XCTAssertTrue(APIClient.istBildWeg("/api/v1/collections/rh_1/fehlend/1234/poster"))
        XCTAssertFalse(APIClient.istBildWeg("/api/v1/collections/rh_1"))
    }
}
