// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

/// Was die iPhone-App vom Browser übernommen hat: Weiterschauen als Poster,
/// Filmreihen suchen und filtern, technische Angaben, der Knopf einer
/// Serie, Bewertungen abgleichen, NFO-Angaben und die Suche mit Folgen.
final class WebAbgleichTests: XCTestCase {
    private var vorher = ""

    override func setUp() {
        super.setUp()
        vorher = Sprache.aktuell
        Sprache.setzen("de-CH", merken: false)
    }

    override func tearDown() {
        Sprache.setzen(vorher, merken: false)
        super.tearDown()
    }

    private func item(_ id: String, kind: String = "movie", titel: String? = nil, _ zusatz: String = "") throws -> Item {
        let name = titel ?? "Titel \(id)"
        let json = #"{"id":"\#(id)","libraryId":"lib_1","kind":"\#(kind)","title":"\#(name)","matchState":"matched","addedAt":"2026-10-23T13:35:52+02:00"\#(zusatz)}"#
        return try JSONDecoder.bobcine.decode(Item.self, from: Data(json.utf8))
    }

    private func reihe(_ id: String, name: String, anzahl: Int, gesamt: Int? = nil,
                       neu: Int64? = nil, titel: [String] = []) throws -> Reihe {
        let items = try titel.enumerated().map { i, t in
            #"{"id":"\#(id)_\#(i)","libraryId":"l","kind":"movie","title":"\#(t)","matchState":"matched","addedAt":"2026-10-23T13:35:52Z"}"#
        }.joined(separator: ",")
        var json = #"{"id":"\#(id)","name":"\#(name)","source":"tmdb","anzahl":\#(anzahl),"items":[\#(items)]"#
        if let gesamt { json += #","teileGesamt":\#(gesamt)"# }
        if let neu { json += #","zuletztNeu":\#(neu)"# }
        json += "}"
        return try JSONDecoder.bobcine.decode(Reihe.self, from: Data(json.utf8))
    }

    // MARK: - Weiterschauen

    func testFolgeZeigtSerieUndPosterDerSerie() throws {
        let folge = try item("e1", kind: "episode", titel: "Pilot",
            #","seasonNo":1,"episodeNo":6,"seriesId":"s1","seriesTitle":"Breaking Bad","seriesPoster":"/api/v1/art/s1/poster?v=3","resumeMs":754000"#)
        XCTAssertEqual(Weiterschauen.oben(folge), "Breaking Bad")
        XCTAssertEqual(Weiterschauen.unten(folge), "S1 F6 · Pilot · Weiter bei 12:34")
        XCTAssertEqual(Weiterschauen.titelseite(folge), "s1", "das Info-Symbol führt zur Serie")
        XCTAssertEqual(Weiterschauen.serienPoster(folge), "/api/v1/art/s1/poster?v=3")
    }

    func testNaechsteFolgeStattStelle() throws {
        let folge = try item("e2", kind: "episode", titel: "Gift",
            #","seasonNo":2,"episodeNo":1,"seriesTitle":"Breaking Bad","naechsteFolge":true,"resumeMs":0"#)
        XCTAssertEqual(Weiterschauen.unten(folge), "S2 F1 · Gift · Nächste Folge")
    }

    func testFilmOhneStandZeigtJahr() throws {
        let film = try item("m1", #","year":2014"#)
        XCTAssertEqual(Weiterschauen.oben(film), "Titel m1")
        XCTAssertEqual(Weiterschauen.unten(film), "2014")
        XCTAssertNil(Weiterschauen.serienPoster(film))
        XCTAssertEqual(Weiterschauen.titelseite(film), "m1")
    }

    func testFolgeOhneSerienposterNimmtEigenesBild() throws {
        let folge = try item("e3", kind: "episode", #","seasonNo":1,"episodeNo":1,"seriesTitle":"X""#)
        XCTAssertNil(Weiterschauen.serienPoster(folge))
    }

    // MARK: - Filmreihen

    func testReihenStandUndText() throws {
        let offen = try reihe("r1", name: "Matrix", anzahl: 2, gesamt: 4)
        XCTAssertTrue(offen.stand.bekannt)
        XCTAssertEqual(offen.stand.fehlt, 2)
        XCTAssertEqual(offen.stand.anteil, 0.5, accuracy: 0.001)
        XCTAssertEqual(offen.anzahlText, "2 von 4 Filmen")

        let voll = try reihe("r2", name: "Dark Knight", anzahl: 3, gesamt: 3)
        XCTAssertEqual(voll.stand.fehlt, 0)
        XCTAssertEqual(voll.anzahlText, "3 Filme · vollständig")

        let unbekannt = try reihe("r3", name: "Eigene", anzahl: 2)
        XCTAssertFalse(unbekannt.stand.bekannt)
        XCTAssertEqual(unbekannt.anzahlText, "2 Filme")
    }

    func testReihenSucheFilterUndSortierung() throws {
        let reihen = [
            try reihe("a", name: "Zurück in die Zukunft", anzahl: 3, gesamt: 3, neu: 10, titel: ["Zurück in die Zukunft II"]),
            try reihe("b", name: "Matrix", anzahl: 1, gesamt: 4, neu: 30, titel: ["Matrix Reloaded"]),
            try reihe("c", name: "Amélie", anzahl: 2, neu: 20),
        ]
        // Die Titel darin zählen mit, Akzente nicht.
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen, suche: "reloaded").map(\.id), ["b"])
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen, suche: "amelie").map(\.id), ["c"])
        // Filter: Unbekanntes fällt bei „offen" und „voll" weg.
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen, filter: .offen).map(\.id), ["b"])
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen, filter: .voll).map(\.id), ["a"])
        // Sortierungen.
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen).map(\.id), ["c", "b", "a"])
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen, sortierung: .neu).map(\.id), ["b", "c", "a"])
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen, sortierung: .anzahl).map(\.id), ["a", "c", "b"])
        XCTAssertEqual(ReihenAuswahl.auswahl(reihen, sortierung: .offen).first?.id, "b")
        XCTAssertTrue(ReihenAuswahl.mitStand(reihen))
        XCTAssertEqual(ReihenAuswahl.sortierung("unsinn"), .name)
        XCTAssertEqual(ReihenAuswahl.sortierung("anzahl"), .anzahl)
    }

    // MARK: - Technische Angaben

    func testMedieninfo() throws {
        let datei = MediaFile(
            id: "f", itemId: "i", path: "/medien/Filme/Inception (2010).mkv", sizeBytes: 4_200_000_000,
            partNo: 1, edition: nil, container: "mkv", durationMs: 8_880_000,
            bitrate: 12_500_000, width: 1920, height: 1080, videoCodec: "h264",
            hdr: "HDR10", missing: nil, preferred: nil, tracks: nil, chapters: nil)
        XCTAssertEqual(Medieninfo.bild(datei), "1920×1080 · H.264 · HDR10")
        XCTAssertEqual(Medieninfo.dateiname(datei), "Inception (2010).mkv")
        let zeile = Medieninfo.datei(datei)
        XCTAssertTrue(zeile.hasPrefix("MKV · 4.2 GB · 12.5 Mbit/s · "), zeile)
        XCTAssertEqual(Medieninfo.kanaele(6), "5.1")
        XCTAssertEqual(Medieninfo.kanaele(2), "Stereo")
        XCTAssertEqual(Medieninfo.kanaele(3), "3 Kanäle")
        XCTAssertNil(Medieninfo.kanaele(nil))
        XCTAssertEqual(Medieninfo.codec("eac3"), "Dolby Digital Plus")
        XCTAssertEqual(Medieninfo.codec("xyz"), "XYZ")
        XCTAssertNil(Medieninfo.sprachName("und"))

        let spur = try JSONDecoder.bobcine.decode(Track.self, from: Data(
            #"{"index":2,"kind":"audio","codec":"ac3","language":"und","channels":6,"forced":true,"title":"Kommentar"}"#.utf8))
        XCTAssertEqual(Medieninfo.spur(spur), "Dolby Digital · 5.1 · erzwungen · „Kommentar“")
    }

    /// Auf der Titelseite wie im Browser: „ab 12" vorn, Sprachen ausgeschrieben,
    /// mehr als drei als Anzahl; ohne Datei bleibt die Freigabe allein.
    func testTechnikAusgeschrieben() throws {
        let film = try item("m", #","qualitaet":"HD","ageYears":12"#)
        let datei = try JSONDecoder.bobcine.decode(MediaFile.self, from: Data("""
        {"id":"f1","itemId":"m","path":"/m/a.mkv","sizeBytes":1,"partNo":1,"height":1080,
         "tracks":[{"index":1,"kind":"audio","language":"en","channels":2},
                   {"index":2,"kind":"subtitle","language":"de"},
                   {"index":3,"kind":"subtitle","language":"en"}]}
        """.utf8))
        let zeile = Technik.zeile(item: film, file: datei, plan: nil, ausgeschrieben: true)
        XCTAssertEqual(zeile.first, Technik.Abzeichen("ab 12", art: .alter))
        XCTAssertEqual(zeile.map(\.text), ["ab 12", "HD", "Stereo", "Englisch", "Untertitel Deutsch · Englisch"])
        // Ohne den Schalter bleibt alles wie bisher (Apple TV).
        XCTAssertEqual(Technik.zeile(item: film, file: datei, plan: nil).map(\.text),
                       ["HD", "Stereo", "EN", "Untertitel DE · EN"])
        let nurAlter = try item("n", #","ageYears":6"#)
        XCTAssertEqual(Technik.zeile(item: nurAlter, file: nil, plan: nil, ausgeschrieben: true).map(\.text), ["ab 6"])

        let viele = try JSONDecoder.bobcine.decode(MediaFile.self, from: Data("""
        {"id":"f2","itemId":"m","path":"/m/b.mkv","sizeBytes":1,"partNo":1,"height":1080,
         "tracks":[{"index":1,"kind":"audio","language":"de"},{"index":2,"kind":"audio","language":"en"},
                   {"index":3,"kind":"audio","language":"fr"},{"index":4,"kind":"audio","language":"it"}]}
        """.utf8))
        XCTAssertTrue(Technik.zeile(item: film, file: viele, plan: nil, ausgeschrieben: true)
                        .map(\.text).contains("4 Sprachen"))
    }

    // MARK: - Knopf einer Serie, Folgen

    func testSerienKnopfWieImBrowser() throws {
        let neu = try item("s", kind: "series", #","gesehen":0,"folgen":10"#)
        let erste = try item("e", kind: "episode", #","seasonNo":1,"episodeNo":1"#)
        XCTAssertEqual(Titelseite.serienKnopf(neu, weiter: erste), "Ansehen")
        XCTAssertEqual(Titelseite.serienKnopf(neu, weiter: nil), "Ansehen")

        let dran = try item("s", kind: "series", #","gesehen":4,"folgen":10"#)
        let naechste = try item("e", kind: "episode", #","seasonNo":2,"episodeNo":3"#)
        XCTAssertEqual(Titelseite.serienKnopf(dran, weiter: naechste), "Weiter mit S2 F3")

        let angefangen = try item("e", kind: "episode", #","seasonNo":2,"episodeNo":3,"resumeMs":754000"#)
        XCTAssertEqual(Titelseite.serienKnopf(dran, weiter: angefangen), "Weiter bei 12:34 · S2 F3")

        let fertig = try item("s", kind: "series", #","gesehen":10,"folgen":10,"finished":true"#)
        XCTAssertEqual(Titelseite.serienKnopf(fertig, weiter: erste), "Nochmal ansehen")
    }

    func testFolgenAngaben() throws {
        let folge = try item("e", kind: "episode", #","runtimeMs":2820000,"premiered":"2008-01-20""#)
        XCTAssertEqual(Titelseite.folgenAngaben(folge), "47 Min. · 20.1.2008")
        let ohne = try item("e", kind: "episode")
        XCTAssertEqual(Titelseite.folgenAngaben(ohne), "")
    }

    // MARK: - NFO

    func testNfoZeilen() throws {
        let detailJSON = #"{"item":{"id":"m","libraryId":"l","kind":"movie","title":"T","matchState":"lokal","addedAt":"2026-10-23T13:35:52Z"},"files":[],"sharedRatings":[],"nfo":{"tagline":" Ein Traum. ","regie":["Christopher Nolan"],"studios":["Warner Bros.","Legendary"],"tags":[]}}"#
        let d = try JSONDecoder.bobcine.decode(ItemDetail.self, from: Data(detailJSON.utf8))
        let nfo = try XCTUnwrap(d.nfo)
        XCTAssertEqual(nfo.taglineText, "Ein Traum.")
        XCTAssertEqual(nfo.zeilen.map(\.titel), ["Regie", "Studio"])
        XCTAssertEqual(nfo.zeilen.last?.wert, "Warner Bros., Legendary")
        XCTAssertNil(NfoAngaben().taglineText)
        XCTAssertTrue(NfoAngaben().zeilen.isEmpty)
    }

    // MARK: - Suche

    func testSucheMitFolgenUndMeintest() throws {
        let json = #"{"items":[],"personen":[],"genres":[],"reihen":[],"sammlungen":[],"deutung":null,"meintest":"Matrix","folgen":[{"id":"e","libraryId":"l","kind":"episode","title":"Der Bunker","matchState":"matched","addedAt":"2026-10-23T13:35:52Z"},{"kaputt":true}]}"#
        let s = try JSONDecoder.bobcine.decode(Suchergebnis.self, from: Data(json.utf8))
        XCTAssertEqual(s.folgen?.map(\.id), ["e"], "eine unlesbare Folge fällt allein weg")
        XCTAssertEqual(s.meintestText, "Matrix")
        XCTAssertFalse(s.leer, "nur Folgen ist nicht „nichts gefunden“")

        let alt = try JSONDecoder.bobcine.decode(Suchergebnis.self, from: Data(#"{"items":[]}"#.utf8))
        XCTAssertNil(alt.folgen)
        XCTAssertNil(alt.meintestText)
        XCTAssertTrue(alt.leer)
    }

    // MARK: - Bewertungen abgleichen

    func testAbgleichStandUndTexte() throws {
        let json = #"{"dienste":[{"dienst":"tmdb","name":"TMDb","verfuegbar":false,"grund":"fehlt_schluessel","verbunden":false},{"dienst":"trakt","name":"Trakt","verfuegbar":true,"verbunden":true,"konto":"anna","modus":"senden","geholtAm":"2026-12-14","ausstehend":3,"fehler":"abgemeldet"}],"kind":false}"#
        let st = try JSONDecoder.bobcine.decode(AbgleichStand.self, from: Data(json.utf8))
        let tmdb = try XCTUnwrap(st.dienst("tmdb"))
        let trakt = try XCTUnwrap(st.dienst("trakt"))
        XCTAssertTrue(Abgleich.nichtVerfuegbarText(tmdb).hasPrefix("Für TMDb braucht"))
        XCTAssertEqual(Abgleich.verbundenText(trakt), "Verbunden als anna")
        let stand = Abgleich.standText(trakt)
        XCTAssertTrue(stand.hasPrefix("Zuletzt abgeglichen: 14."), stand)
        XCTAssertTrue(stand.hasSuffix(" · 3 warten aufs Senden"), stand)
        XCTAssertEqual(Abgleich.fehlerText(trakt), "Trakt hat die Anmeldung beendet. Bitte trennen und neu verbinden.")
        XCTAssertNil(Abgleich.fehlerText(tmdb))
        XCTAssertEqual(Abgleich.modusName("holen", dienst: "Trakt"), "Nur holen (Trakt → Bobcine)")
        XCTAssertEqual(Abgleich.hinweise(dienst: "tmdb", name: "TMDb").count, 3)
        XCTAssertEqual(Abgleich.hinweise(dienst: "trakt", name: "Trakt").count, 2)

        let laeuft = AbgleichDienst(dienst: "trakt", name: "Trakt", verfuegbar: true, verbunden: true, laeuft: true)
        XCTAssertEqual(Abgleich.standText(laeuft), "Gleicht gerade ab …")
        let nie = AbgleichDienst(dienst: "trakt", name: "Trakt", verfuegbar: true, verbunden: true)
        XCTAssertEqual(Abgleich.standText(nie), "Noch nicht abgeglichen")
    }

    func testImdbErgebnisUndAdressen() {
        let e = ImdbErgebnis(zeilen: 140, uebernommen: 120, schonBewertet: 0, nichtDa: 14, alsWunsch: 3, ungueltig: 2)
        XCTAssertEqual(Abgleich.ergebnisText(e),
                       "120 übernommen, 14 nicht in der Mediathek · 3 als Wunsch angelegt · 2 Zeilen nicht lesbar")
        XCTAssertEqual(Abgleich.sichereAdresse("https://trakt.tv/activate", ersatz: "https://x")?.absoluteString,
                       "https://trakt.tv/activate")
        XCTAssertEqual(Abgleich.sichereAdresse("javascript:alert(1)", ersatz: "https://trakt.tv/activate")?.absoluteString,
                       "https://trakt.tv/activate", "nur https wird ein Knopf")
        XCTAssertEqual(Abgleich.hoechstens, 8 * 1024 * 1024)
    }

    // MARK: - Bildadressen aus dem Server

    func testPfadBildURLBehaeltStand() async {
        let client = APIClient(baseURL: URL(string: "http://nas:8097")!, token: "T")
        await client.setMedienSchluessel("K")
        let url = await client.pfadBildURL("/api/v1/art/s1/poster?v=3", breite: 342)?.absoluteString
        XCTAssertEqual(url, "http://nas:8097/api/v1/art/s1/poster?key=K&v=3&w=342")
        let fremd = await client.pfadBildURL("https://boese.example/x.jpg")
        XCTAssertNil(fremd, "nur Pfade des eigenen Servers")
        let ohne = APIClient(baseURL: URL(string: "http://nas:8097")!, token: nil)
        let keins = await ohne.pfadBildURL("/api/v1/art/s1/poster")
        XCTAssertNil(keins)
    }
}
