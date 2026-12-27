// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

/// Wünsche zusammenfassen, „Zuletzt gesucht", Downloads eines Profils und
/// die kleine Verwaltung — alles ohne Oberfläche und ohne Netz.
final class DesignRundeTests: XCTestCase {

    override func setUp() {
        super.setUp()
        Sprache.setzen("de-CH", merken: false)
    }

    private func wunsch(_ id: String, _ felder: String, titel: String = "Dark",
                        am: String = "2026-12-20T10:00:00Z") throws -> Wish {
        let json = #"{"id":"\#(id)","by":"Mia","avatar":"av-b","title":"\#(titel)","createdAt":"\#(am)"\#(felder.isEmpty ? "" : ",")\#(felder)}"#
        return try JSONDecoder.bobcine.decode(Wish.self, from: Data(json.utf8))
    }

    // MARK: - Wünsche

    func testBereiche() {
        XCTAssertEqual(Wunschgruppen.bereiche([4, 5, 6, 2]), "2, 4–6")
        XCTAssertEqual(Wunschgruppen.bereiche(Set(4...24)), "4–24")
        XCTAssertEqual(Wunschgruppen.bereiche([7]), "7")
        XCTAssertEqual(Wunschgruppen.bereiche([]), "")
    }

    func testEineZeileJeSerie() throws {
        var liste: [Wish] = []
        for f in 4...24 {
            liste.append(try wunsch("w\(f)", #""art":"series","tmdbId":"70523","staffel":1,"folge":\#(f),"state":"open""#))
        }
        liste.append(try wunsch("s2", #""art":"series","tmdbId":"70523","staffel":2,"state":"open""#))
        liste.append(try wunsch("film", #""art":"movie","tmdbId":"70523","year":2021,"state":"open""#, titel: "Dune"))
        let gruppen = Wunschgruppen.gruppieren(liste)
        XCTAssertEqual(gruppen.count, 2, "dieselbe Nummer bei Film und Serie ist nicht derselbe Titel")
        XCTAssertEqual(gruppen[0].umfang, "S1: 4–24 · S2")
        XCTAssertEqual(gruppen[0].zeile, "S1: 4–24 · S2 · 21 Folgen")
        XCTAssertEqual(gruppen[1].zeile, "2021 · Film")
        XCTAssertEqual(gruppen[1].umfangZeile, "")
        XCTAssertEqual(gruppen[0].umfangZeile, "S1: 4–24 · S2 · 21 Folgen")
        XCTAssertEqual(gruppen[0].artZeile, "Serie")
        XCTAssertEqual(gruppen[1].wuensche[0].kurzname, "Ganzer Titel")
        XCTAssertEqual(gruppen[0].zustandText, "offen")
    }

    func testOhneKennungNachTitelUndJahr() throws {
        let a = try wunsch("a", #""year":2021"#, titel: "Dune")
        let b = try wunsch("b", #""year":2021"#, titel: " dune ")
        let c = try wunsch("c", #""year":1984"#, titel: "Dune")
        XCTAssertEqual(Wunschgruppen.gruppieren([a, b, c]).map(\.wuensche.count), [2, 1])
        // Der Zusatz für Staffel oder Folge gehört nicht zum Titel …
        let s = try wunsch("s", #""staffel":2"#, titel: "Dark – Staffel 2")
        let f = try wunsch("f", #""staffel":1,"folge":4"#, titel: "Dark – S01E04")
        let gruppen = Wunschgruppen.gruppieren([s, f])
        XCTAssertEqual(gruppen.count, 1)
        XCTAssertEqual(gruppen[0].titel, "Dark")
        XCTAssertEqual(gruppen[0].umfang, "S1: 4 · S2")
        // … ausser der Wunsch gilt gar keiner Staffel.
        XCTAssertEqual(Wunschgruppen.titel(try wunsch("x", "", titel: "Dark – Staffel 2")), "Dark – Staffel 2")
    }

    func testMeineUndAndere() throws {
        let mein = try wunsch("a", #""mine":true,"state":"open","art":"series","tmdbId":"1","staffel":1,"folge":1"#)
        let dabei = try wunsch("b", #""dabei":true,"state":"done","art":"series","tmdbId":"1","staffel":1,"folge":2"#)
        let fremd = try wunsch("c", #""state":"open","art":"series","tmdbId":"1","staffel":1,"folge":3"#)
        let (meine, andere) = Wunschgruppen.teilen([mein, dabei, fremd])
        XCTAssertEqual(meine.map(\.umfang), ["S1: 1–2"])
        XCTAssertEqual(andere.map(\.umfang), ["S1: 3"])
        XCTAssertEqual(meine[0].zustandText, "1 offen · 1 erfüllt")
        XCTAssertEqual(meine[0].zustand, "open")
        XCTAssertEqual(meine[0].zustandKurz, "1 offen")
        XCTAssertEqual(andere[0].zustandKurz, "offen")
        XCTAssertEqual(Wunschgruppen.eigeneOffen([mein, dabei, fremd]), 1)
        XCTAssertEqual(andere[0].weg, [])
    }

    func testOffeneZuerstSonstWieDerServer() throws {
        let liste = [try wunsch("a", #""state":"done""#, titel: "Fertig"),
                     try wunsch("b", #""state":"open""#, titel: "Neu"),
                     try wunsch("c", #""state":"working""#, titel: "Älter")]
        XCTAssertEqual(Wunschgruppen.gruppieren(liste).map(\.titel), ["Neu", "Älter", "Fertig"])
    }

    /// Ein Feld in anderer Gestalt oder ein kaputter Eintrag macht die
    /// Liste nicht unlesbar.
    func testNachsichtigLesen() throws {
        let json = #"[{"id":"a","title":"Dune","tmdbId":438631,"poster":"/api/v1/wishes/poster/w92/x.jpg","itemId":""},{"title":"ohne Kennung"},null]"#
        let liste = try JSONDecoder.bobcine.decode([Nachsichtig<Wish>].self, from: Data(json.utf8)).compactMap(\.wert)
        XCTAssertEqual(liste.map(\.id), ["a"])
        XCTAssertEqual(liste[0].tmdbId, "438631")
        XCTAssertEqual(liste[0].state, "open")
        XCTAssertNil(liste[0].itemId)
    }

    // MARK: - Zuletzt gesucht

    func testVerlaufOhneDoppelteUndHoechstensZehn() {
        var v = Suchverlauf()
        for i in 1...12 { v.merken("Film \(i)") }
        XCTAssertEqual(v.eintraege.count, 10)
        XCTAssertEqual(v.eintraege.first, "Film 12")
        v.merken("  film   5 ")
        XCTAssertEqual(v.eintraege.first, "film 5")
        XCTAssertEqual(v.eintraege.filter { $0.lowercased() == "film 5" }.count, 1)
        v.merken("   ")
        XCTAssertEqual(v.eintraege.count, 10)
        v.entfernen("FILM 12")
        XCTAssertFalse(v.eintraege.contains("Film 12"))
        v.leeren()
        XCTAssertTrue(v.leer)
    }

    func testVerlaufJeProfilUndServer() throws {
        let name = "bobcine-test-\(UUID().uuidString)"
        let speicher = try XCTUnwrap(UserDefaults(suiteName: name))
        defer { speicher.removePersistentDomain(forName: name) }
        SuchverlaufSpeicher.sichern(Suchverlauf(["Dark", "Matrix"]), serverId: "s1", accountId: "a", in: speicher)
        SuchverlaufSpeicher.sichern(Suchverlauf(["Pippi"]), serverId: "s1", accountId: "kind", in: speicher)
        SuchverlaufSpeicher.sichern(Suchverlauf(["Dune"]), serverId: "s2", accountId: "a", in: speicher)
        XCTAssertEqual(SuchverlaufSpeicher.laden(serverId: "s1", accountId: "a", aus: speicher).eintraege, ["Dark", "Matrix"])
        XCTAssertEqual(SuchverlaufSpeicher.laden(serverId: "s1", accountId: "kind", aus: speicher).eintraege, ["Pippi"])
        SuchverlaufSpeicher.vergessen(serverId: "s1", in: speicher)
        XCTAssertTrue(SuchverlaufSpeicher.laden(serverId: "s1", accountId: "a", aus: speicher).leer)
        XCTAssertTrue(SuchverlaufSpeicher.laden(serverId: "s1", accountId: "kind", aus: speicher).leer)
        XCTAssertEqual(SuchverlaufSpeicher.laden(serverId: "s2", accountId: "a", aus: speicher).eintraege, ["Dune"])
    }

    // MARK: - Downloads

    private func titel(_ id: String) throws -> Item {
        try JSONDecoder.bobcine.decode(Item.self, from: Data(#"{"id":"\#(id)","libraryId":"l","matchState":"nfo","addedAt":"2026-12-20T10:00:00Z","kind":"movie","title":"Titel \#(id)"}"#.utf8))
    }

    func testNurEigeneDownloads() throws {
        var k = DownloadKatalog()
        var a = DownloadEintrag(fileId: "f1", item: try titel("1"), serverId: "s", accountId: "ich",
                                dateiname: "a.mkv", groesse: 2_000_000_000, hoehe: 1080)
        a.zustand = .fertig
        k.aufnehmen(a)
        k.aufnehmen(DownloadEintrag(fileId: "f2", item: try titel("2"), serverId: "s", accountId: "mia",
                                    dateiname: "b.mkv", groesse: 1, hoehe: nil))
        XCTAssertEqual(k.eigene(serverId: "s", accountId: "ich").map(\.fileId), ["f1"])
        XCTAssertNil(k.fuer(itemId: "2", serverId: "s", accountId: "ich"))
        XCTAssertNotNil(k.fuer(itemId: "2", serverId: "s", accountId: "mia"))
        XCTAssertEqual(DownloadKatalog.kurz([]), "noch nichts geladen")
        XCTAssertTrue(DownloadKatalog.kurz(k.eigene(serverId: "s", accountId: "ich")).hasPrefix("1 Titel · "))
        XCTAssertEqual(DownloadKatalog.kurz(k.eigene(serverId: "s", accountId: "mia")), "1 Titel")
    }

    /// Eine MKV-Datei läuft ohne Server nicht (AVPlayer) — dann gibt es nur,
    /// was der Server vorbereitet, oder gar nichts.
    func testNurWasOhneServerSpielt() {
        let original = DownloadStufe(id: "original", hoehe: 1080, groesse: 10)
        let klein = DownloadStufe(id: "720p", hoehe: 720, groesse: 5)
        let mkv = DownloadDatei(fileId: "f", dateiname: "Film.mkv", groesse: 10, hoehe: 1080, stufen: [original, klein])
        XCTAssertEqual(mkv.waehlbar(vorbereiten: true), [klein])
        XCTAssertEqual(mkv.waehlbar(vorbereiten: false), [])
        let mp4 = DownloadDatei(fileId: "f", dateiname: "Film.MP4", groesse: 10, hoehe: 1080, stufen: [original, klein])
        XCTAssertEqual(mp4.waehlbar(vorbereiten: true), [original, klein])
        // Ein älterer Server nennt keine Stufen.
        let alt = DownloadDatei(fileId: "f", dateiname: "Film.mp4", groesse: 10, hoehe: 1080)
        XCTAssertEqual(alt.waehlbar(vorbereiten: false).map(\.istOriginal), [true])
    }

    // MARK: - Kleine Verwaltung

    private func stand(_ felder: String) throws -> UpdateStand {
        let json = #"{"installiert":"0.1.70","einstellung":{"pruefen":"aus","pruefZeit":"04:00","auto":"aus","fensterVon":"03:00","fensterBis":"05:00"},"laeuft":false,"wiedergaben":0,"tokenGesetzt":false,"tokenQuelle":"","tokenUngueltig":false,"releaseSeite":"",\#(felder)}"#
        return try JSONDecoder.bobcine.decode(UpdateStand.self, from: Data(json.utf8))
    }

    func testWelcherWegZumUpdate() throws {
        XCTAssertEqual(try stand(#""container":false"#).weg, .selbst)
        XCTAssertEqual(try stand(#""container":true,"aktualisierer":true"#).weg, .container)
        XCTAssertEqual(try stand(#""container":true,"aktualisierer":false"#).weg, .vonHand)
        XCTAssertEqual(try stand(#""container":false,"paket":"synology""#).weg, .vonHand)
    }

    func testUpdateFehlgeschlagen() throws {
        let u = try stand(#""container":false,"protokoll":[{"at":"2026-12-26T10:00:00Z","von":"0.1.70","nach":"0.1.71","ergebnis":"fehler","notiz":"Prüfsumme","auto":false}]"#)
        let um10 = try XCTUnwrap(ISO8601DateFormatter().date(from: "2026-12-26T10:00:00Z"))
        XCTAssertEqual(u.fehlgeschlagen(seit: um10), "Prüfsumme")
        XCTAssertNil(u.fehlgeschlagen(seit: um10.addingTimeInterval(60)), "ein alter Fehler zählt nicht")
    }

    func testWiedergabenGrob() {
        XCTAssertEqual(KleineVerwaltung.wiedergaben(0), "keine")
        XCTAssertEqual(KleineVerwaltung.wiedergaben(5), "mind. 5")
    }

    func testProtokollAlsText() throws {
        let json = #"[{"at":"2026-12-26T10:00:00Z","level":"warn","area":"scan","message":"Ordner fehlt"}]"#
        let zeilen = try JSONDecoder.bobcine.decode([LogLine].self, from: Data(json.utf8))
        XCTAssertEqual(KleineVerwaltung.protokollText(zeilen), "2026-12-26T10:00:00Z  WARN  scan  Ordner fehlt\n")
        XCTAssertEqual(KleineVerwaltung.protokollText([]), "")
    }

    func testFehlerDerKleinenVerwaltung() {
        XCTAssertTrue(KleineVerwaltung.fehlt(BobcineError.abgelehnt(code: "verwaltung_nur_desktop", meldung: "", status: 403)))
        XCTAssertFalse(KleineVerwaltung.fehlt(BobcineError.server("", 403)))
    }

    func testPosterNebenDemDownload() {
        XCTAssertEqual(DownloadKatalog.posterName("ab/../c1"), "abc1-poster")
        XCTAssertNotEqual(DownloadKatalog.posterName("abc1"), DownloadKatalog.lokalerName(fileId: "abc1", dateiname: "Film.mp4"))
        // Auch ohne Endung kommt der Film dem Poster nicht in die Quere.
        XCTAssertNotEqual(DownloadKatalog.posterName("abc1"), DownloadKatalog.lokalerName(fileId: "abc1", dateiname: "Film"))
    }
}
