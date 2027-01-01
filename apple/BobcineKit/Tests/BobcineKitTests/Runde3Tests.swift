// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

// Dritte Prüfrunde: was mit Downloads geschieht, wenn die App beendet oder
// ein Server entfernt wird, was für ein Kinderprofil ohne Server gilt, und
// dass keine Antwort des Servers die App zum Absturz bringt.

// MARK: - Downloads

final class DownloadUnterbrochenTests: XCTestCase {

    private func eintrag(_ fileId: String, server: String = "srv") throws -> DownloadEintrag {
        let json = #"{"id":"it_\#(fileId)","libraryId":"l","kind":"movie","title":"T","matchState":"matched","addedAt":"2026-01-01T10:00:00Z"}"#
        return DownloadEintrag(fileId: fileId, item: try JSONDecoder.bobcine.decode(Item.self, from: Data(json.utf8)),
                               serverId: server, accountId: "acc", dateiname: "f.mp4", groesse: 1000, hoehe: 720)
    }

    /// Nach einem Beenden der App hängt an keinem Eintrag mehr ein Auftrag
    /// des Systems — er stünde sonst für immer bei „40 %".
    func testWasNiemandMehrLaedtGiltAlsUnterbrochen() throws {
        var k = DownloadKatalog()
        for id in ["laeuft", "wartet", "fertig", "vorbereitung", "system"] { k.aufnehmen(try eintrag(id)) }
        k.fortschritt("laeuft", geladen: 400)
        k.fertig("fertig", lokalerName: "fertig.mp4", groesse: 1000)
        k.vorbereitung("vorbereitung", prozent: 12)
        k.fortschritt("system", geladen: 10)
        XCTAssertEqual(Set(k.unterbrochene(laufend: ["system"]).map(\.fileId)), ["laeuft", "wartet"])
    }

    func testVerwaisteGehoerenZuKeinemServer() throws {
        var k = DownloadKatalog()
        k.aufnehmen(try eintrag("a", server: "zuhause"))
        k.aufnehmen(try eintrag("b", server: "entfernt"))
        XCTAssertEqual(k.verwaiste(server: ["zuhause"]).map(\.fileId), ["b"])
    }

    /// Viele Änderungen kurz hintereinander: Auf der Platte steht die letzte.
    func testDerLetzteStandGewinnt() throws {
        let ordner = FileManager.default.temporaryDirectory.appendingPathComponent("bobcine-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: ordner) }
        let ziel = ordner.appendingPathComponent("katalog.json")
        var k = DownloadKatalog()
        for n in 0..<120 { k.aufnehmen(try eintrag("f\(n)")); Downloads.schreiben(k, nach: ziel) }
        for n in 0..<119 { k.entfernen("f\(n)"); Downloads.schreiben(k, nach: ziel) }
        Downloads.schreibenAbwarten()
        let da = try JSONDecoder().decode(DownloadKatalog.self, from: Data(contentsOf: ziel))
        XCTAssertEqual(da.eintraege.map(\.fileId), ["f119"])
    }

    #if canImport(Darwin)
    /// Liste und Poster gehören so wenig in die Sicherung wie die Filme.
    func testOrdnerIstNichtInDerSicherung() throws {
        let ordner = FileManager.default.temporaryDirectory.appendingPathComponent("bobcine-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: ordner) }
        XCTAssertTrue(Downloads.ordnerAnlegen(ordner))
        XCTAssertEqual(try ordner.resourceValues(forKeys: [.isExcludedFromBackupKey]).isExcludedFromBackup, true)
    }

    func testAbbruchDurchDasSystemIstKeinLoeschen() {
        let vonHand = URLError(.cancelled)
        let vomSystem = URLError(.cancelled, userInfo: [NSURLErrorBackgroundTaskCancelledReasonKey:
                                                            NSURLErrorCancelledReasonUserForceQuitApplication])
        XCTAssertTrue(APIClient.istAbbruch(vomSystem))
        XCTAssertFalse(DownloadEmpfaenger.vomSystemAbgebrochen(vonHand))
        XCTAssertTrue(DownloadEmpfaenger.vomSystemAbgebrochen(vomSystem))
    }
    #endif

    func testAeltererKatalogOhneSperreBleibtLesbar() throws {
        var k = DownloadKatalog()
        k.aufnehmen(try eintrag("a"))
        var roh = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(k)) as? [String: Any])
        var liste = try XCTUnwrap(roh["eintraege"] as? [[String: Any]])
        liste[0]["gesperrt"] = nil
        roh["eintraege"] = liste
        let da = try JSONDecoder().decode(DownloadKatalog.self, from: JSONSerialization.data(withJSONObject: roh))
        XCTAssertNil(da["a"]?.gesperrt)
    }
}

// MARK: - Kinderprofil ohne Server

final class DownloadRegelTests: XCTestCase {

    func testOhneRegelSpieltDasGeraet() {
        XCTAssertEqual(Session.downloadWeg(zeitregel: false, angemeldet: true, gesperrt: false), .vomGeraet)
        XCTAssertEqual(Session.downloadWeg(zeitregel: false, angemeldet: false, gesperrt: false), .vomGeraet)
    }

    /// Nur der Server zählt die Bildschirmzeit: mit ihm über ihn, ohne ihn
    /// gar nicht — sonst genügte der Flugmodus.
    func testBildschirmzeitNurMitServer() {
        XCTAssertEqual(Session.downloadWeg(zeitregel: true, angemeldet: true, gesperrt: false), .vomServer)
        XCTAssertEqual(Session.downloadWeg(zeitregel: true, angemeldet: false, gesperrt: false),
                       .gesperrt(Session.ohneServerGesperrt))
    }

    func testNichtMehrFreigegebenerTitelBleibtZu() {
        for angemeldet in [true, false] {
            XCTAssertEqual(Session.downloadWeg(zeitregel: false, angemeldet: angemeldet, gesperrt: true),
                           .gesperrt(Session.titelGesperrt))
        }
    }
}

// MARK: - Einladung und Stand

final class AnfragenRunde3Tests: XCTestCase {

    private func rumpf(_ r: URLRequest) throws -> [String: Any] {
        let daten: Data
        if let d = r.httpBody { daten = d } else {
            let s = try XCTUnwrap(r.httpBodyStream)
            s.open(); defer { s.close() }
            var d = Data(), puffer = [UInt8](repeating: 0, count: 4096)
            while true {
                let n = s.read(&puffer, maxLength: puffer.count)
                if n <= 0 { break }
                d.append(contentsOf: puffer[0..<n])
            }
            daten = d
        }
        return try XCTUnwrap(JSONSerialization.jsonObject(with: daten) as? [String: Any])
    }

    /// Ohne die Art des Geräts galt ein iPhone, das eine Einladung einlöst,
    /// beim Server als Browser.
    func testEinladungNenntDasGeraet() async throws {
        AntwortServer.antworte { _ in .init(status: 400, rumpf: #"{"error":"x"}"#) }
        _ = try? await AntwortServer.client(token: nil).redeemInvite(code: "ABC", name: "Mara", lockKind: "pin", secret: "1234")
        let da = try rumpf(try XCTUnwrap(AntwortServer.letzte))
        XCTAssertEqual(da["deviceKind"] as? String, DeviceProfile.current.kind)
        XCTAssertEqual(da["deviceName"] as? String, DeviceProfile.current.name)
    }

    /// Ein Player ohne bekannte Länge meldet „keine Zahl" — das Umrechnen
    /// brachte die App zum Absturz.
    func testStandOhneZahl() async throws {
        AntwortServer.antworte { _ in .init(status: 204, rumpf: "") }
        let c = AntwortServer.client()
        for (position, dauer) in [(Double.nan, Double.nan), (.infinity, 10), (-5, -.infinity), (1e300, 1e300), (12.5, 60)] {
            try await c.saveProgress(itemId: "it", position: position, duration: dauer)
        }
        let da = try rumpf(try XCTUnwrap(AntwortServer.letzte))
        XCTAssertEqual(da["positionMs"] as? Int, 12_500)
        XCTAssertEqual(da["durationMs"] as? Int, 60_000)
    }

    /// Lässt sich die Datei selbst nicht öffnen, geht es über HLS.
    func testOhneDirektUeberHLS() async throws {
        let datei = try JSONDecoder.bobcine.decode(MediaFile.self, from: Data(Muster.datei.utf8))
        let plan = try JSONDecoder.bobcine.decode(PlaybackPlan.self, from: Data(Muster.plan.utf8))
        let c = AntwortServer.client()
        await c.setMedienSchluessel("k")
        let direkt = await c.streamURL(for: datei, plan: plan)
        let sonst = await c.streamURL(for: datei, plan: plan, ohneDirekt: true)
        XCTAssertFalse(APIClient.istHLS(direkt))
        XCTAssertTrue(APIClient.istHLS(sonst))
    }
}

// MARK: - Verdrehte Antworten

/// Vollständige Antworten, aus denen der Test unten kaputte macht.
enum Muster {
    static let titel = #"{"id":"it","libraryId":"l","kind":"episode","parentId":"p","title":"T","originalTitle":"O","year":2020,"endYear":2022,"laeuftNoch":false,"seasonNo":1,"episodeNo":2,"special":false,"overview":"x","ageRating":"FSK 12","ageYears":12,"runtimeMs":60000,"premiered":"2020-01-02","imdbId":"tt1","imdbRating":7.5,"imdbVotes":12,"rottenTomatoes":80,"tmdbRating":70,"tmdbVotes":5,"matchState":"matched","addedAt":"2026-01-01T10:00:00Z","genres":["Drama"],"progress":12.5,"finished":false,"myRating10":7,"myRating":4,"onList":true,"favorite":false,"resumeMs":5000,"poster":"/api/v1/art/it/poster?v=1","backdrop":"b","frame":"f","logo":"l","seriesId":"s","seriesTitle":"S","seriesPoster":"/x?v=2","naechsteFolge":true,"hinzugefuegtVon":"M","gesehen":2,"folgen":10,"neu":true,"neueFolgen":3,"qualitaet":"4K","hdr":"HDR10","kanaele":6}"#
    static let datei = #"{"id":"f","itemId":"it","path":"/x/f.mp4","sizeBytes":1000000,"partNo":1,"edition":"","container":"mp4","durationMs":60000,"bitrate":1000,"width":1920,"height":1080,"videoCodec":"hevc","hdr":"","missing":false,"preferred":true,"tracks":[{"index":1,"kind":"audio","codec":"aac","language":"de","title":"","channels":6,"forced":false}],"chapters":[{"index":0,"startMs":0,"endMs":1000,"title":"","kind":"intro"}]}"#
    static let plan = #"{"direct":true,"reason":"","videoCodec":"hevc","audioCodec":"copy","height":1080,"bitrate":1000}"#
    static let konto = #"{"id":"a","name":"Mara","avatar":"av-a","isOwner":false,"isKid":true,"lockKind":"pin","disabled":false,"createdAt":"2026-01-01T10:00:00+01:00","isAdmin":false,"adminLock":"none"}"#
    static let grenzen = #"{"maxAge":12,"allowUnrated":false,"maxStreams":2,"allowTranscode":true,"allowDownload":true,"maxDownloads":3,"remoteQuality":"1080p"}"#
}

final class VerdrehteAntwortenTests: XCTestCase {

    /// Eine Antwort und was die App daraus rechnet.
    private struct Fall {
        let name: String
        let json: String
        let lesen: (Data) throws -> Void
    }

    private func fall<T: Decodable>(_ typ: T.Type, _ json: String, _ rechnen: @escaping (T) -> Void = { _ in }) -> Fall {
        Fall(name: "\(typ)", json: json) { rechnen(try JSONDecoder.bobcine.decode(T.self, from: $0)) }
    }

    private static func titelRechnen(_ i: Item) {
        _ = (i.abzeichenNeu, i.abzeichenTechnik, i.folgenStand, i.folgenAnteil, i.jahresText, i.artUndJahr, i.subtitleLine)
        _ = (i.folgenNummer, i.folgenListenName, i.folgenKurz, i.folgeBarrierefrei, i.eigeneBewertung, i.posterArt, i.wideArt)
        _ = (i.bildStand("poster"), i.resumeSeconds, i.runtimeSeconds, i.istAngefangen)
        _ = (Weiterschauen.oben(i), Weiterschauen.unten(i), Weiterschauen.untenKurz(i), Weiterschauen.titelseite(i))
        _ = Wertungen.liste(i, links: nil, neutral: false)
        _ = AmStueck.anzeige(i, eintrag: nil)
        _ = APIClient.millisekunden(i.resumeSeconds)
        _ = Playback.clock(i.runtimeSeconds)
    }

    private var faelle: [Fall] {
        let t = Muster.titel, f = Muster.datei
        return [
            fall(Item.self, t, Self.titelRechnen),
            fall(Home.self, #"{"rows":[{"key":"resume","title":"W","wide":true,"items":[\#(t)]},{"key":"new","title":"N","items":[\#(t)]}]}"#) {
                let r = Startseite.aufbereitet($0.rows)
                _ = (Startseite.vorDenFilmreihen(r), Startseite.empfohlen(r))
                r.flatMap(\.items).forEach(Self.titelRechnen)
            },
            fall(ItemDetail.self, #"{"item":\#(t),"files":[\#(f)],"sharedRatings":[{"name":"N","avatar":"av-a","rating":8,"stars":4}],"seasons":[\#(t)],"intro":{"vonMs":1000,"bisMs":5000,"quelle":"serie"},"creditsMs":50000,"seriesId":"s","cast":[{"name":"N","rolle":"R","bild":"/api/v1/art/x/cast03"}],"similar":[\#(t)],"jeDatei":{"f":{"intro":{"vonMs":1,"bisMs":2,"quelle":"kapitel"},"creditsMs":3}},"tmdbId":"12","reiheTeil":{"nummer":1,"gesamt":3},"nfo":{"tagline":"x","regie":["A"]}}"#) {
                _ = ($0.playable, $0.marken(fuer: "f"), $0.wertungen, $0.reiheTeil?.text, $0.nfo?.zeilen)
                _ = ($0.sharedRatings ?? []).map(\.wert)
                _ = ($0.intro?.enthaelt(2), $0.cast?.map(\.bildArt))
                if let erste = Fassungen.datei($0.files, gewaehlt: nil) {
                    let teile = Fassungen.teile($0.files, erste: erste)
                    _ = (teile.stelle(1e12), teile.gesamtSekunden, teile.beschriftung(0))
                }
                _ = Fassungen.namen(Fassungen.liste($0.files))
                $0.files.forEach { _ = ($0.formatZeile, $0.techLine, $0.tonspuren.map(\.name), $0.textspuren) }
            },
            fall(Me.self, #"{"account":\#(Muster.konto),"limits":\#(Muster.grenzen),"prefs":{"a":"b"},"libraries":["l"],"neuigkeiten":3,"figuren":["fuchs"],"sprache":"de-CH"}"#) {
                _ = ($0.ungelesen, $0.account.initial, $0.account.darfVerwalten)
            },
            fall(Hello.self, #"{"server":"Lumen","produkt":"Bobcine","version":"0.1.71","setUp":true,"ffmpeg":true,"uptimeMs":5,"name":"NAS","sprache":"de-CH","sprachen":[{"id":"de-CH","name":"D"}],"adresseAussen":"https://x.example","kennung":"k","unterwegs":false}"#) {
                _ = ($0.istBobcine, Aussenweg.saubern($0.adresseAussen))
            },
            fall(Medienschluessel.self, #"{"key":"k","gueltigBis":"2026-01-01T10:00:00Z","gueltigSek":21600,"bildKey":"b","bildGueltigSek":600000}"#),
            fall(Neuigkeiten.self, #"{"eintraege":[{"art":"neu","itemId":"","titel":"T","text":"x","at":"2026-01-01T10:00:00Z","anzahl":5,"titelListe":[\#(t)]}],"ungelesen":2,"gelesenBis":"0001-01-01T00:00:00Z"}"#) {
                $0.eintraege.forEach { _ = ($0.id, $0.weitere, $0.klappbar, $0.symbol) }
            },
            fall(Suchergebnis.self, #"{"items":[\#(t)],"personen":[{"name":"N","anzahl":3,"itemId":"i","bild":"b"}],"genres":["D"],"deutung":{"text":"x","genre":"g","person":"p","jahrVon":1990,"jahrBis":1999},"folgen":[\#(t)],"meintest":"M"}"#) {
                _ = ($0.trefferzeile, $0.leer, $0.meintestText)
            },
            fall(Reihe.self, #"{"id":"r","name":"R","source":"tmdb","hidden":false,"anzahl":2,"items":[\#(t)],"reihenfolge":["it","tmdb:5"],"fehlend":[{"tmdbId":5,"titel":"F","jahr":2020,"datum":"2020-01-02","poster":"/api/v1/x","zustand":""}],"teileGesamt":3,"zuletztNeu":1700000000}"#) {
                _ = ($0.anzahlText, $0.stand)
            },
            fall(Trickplay.self, #"{"intervall":10,"breite":320,"hoehe":180,"spalten":5,"zeilen":4,"bilder":300,"blaetter":["a"]}"#) {
                for s in [0, 12.5, 1e12, -3, .infinity] { _ = $0.kachel(bei: s) }
            },
            fall(Bildschirmzeit.self, #"{"aktiv":true,"erlaubt":true,"genutztMinuten":5,"budgetMinuten":60,"restMinuten":55,"von":"07:00","bis":"20:00","meldung":"","weiterAb":""}"#) { _ = $0.hauptzeile },
            fall(DownloadInfo.self, #"{"erlaubt":true,"dateien":[{"fileId":"f","dateiname":"a.mkv","groesse":1000,"hoehe":1080,"stufen":[{"id":"original","hoehe":1080,"groesse":1000,"spielbar":false},{"id":"original-mp4","hoehe":1080,"groesse":1100},{"id":"480p","hoehe":480,"groesse":300,"groesseHevc":200}]}],"vorbereiten":true}"#) { i in
                i.dateien.forEach { _ = ($0.waehlbar(vorbereiten: i.vorbereiten), $0.stufe(vorbereiten: true), $0.beschriftung) }
            },
            fall(DownloadAuftrag.self, #"{"id":"d","fileId":"f","itemId":"it","stufe":"480p","dringend":true,"zustand":"laeuft","prozent":40,"groesse":100,"dateiname":"a.mp4","adresse":"/api/v1/downloads/d/datei"}"#),
            fall(ZusammenAntwort.self, #"{"sitzung":"s","itemId":"it","ticket":"t","code":"123456","bisMs":1700000000000,"stand":{"positionMs":1000,"pausiert":false,"zeitMs":1700000000000,"von":"M"},"jetztMs":1700000000000}"#) {
                guard let st = $0.stand else { return }
                let versatz = ZusammenSitzung.begrenzt($0.jetztMs) - ZusammenSitzung.jetztMs()
                _ = ZusammenSitzung.sollMs(st, versatzMs: versatz, jetztMs: ZusammenSitzung.jetztMs())
                _ = ZusammenSitzung.abgleich(st, versatzMs: versatz, istMs: 5000, spielt: true, bereit: true,
                                             nachSprung: false, jetztMs: ZusammenSitzung.jetztMs())
                _ = ZusammenSitzung.codeAnzeige($0.code)
            },
            fall(Uebersicht.self, #"{"version":"0.1.71","uptimeMs":5000,"load":{"total":1,"transcodes":0},"platz":{"datenMB":5000,"umwandlungMB":6000},"sicherung":"2026-01-01"}"#) {
                _ = ($0.platz?.knapp, $0.platz.map { FreierPlatz.text($0.datenMB) })
                _ = $0.load.map { KleineVerwaltung.wiedergaben($0.total) }
            },
            fall(Library.self, #"{"id":"l","name":"L","kind":"movie","path":"","language":"de","scannedAt":"2026-01-01T10:00:00Z","count":5,"scanning":true,"stand":{"laeuft":true,"gesamt":10,"gefunden":10,"fertig":4,"datei":"","seitMs":5},"erreichbar":true,"intervalMin":60,"scanAt":"","lastResult":{"at":"2026-01-01T10:00:00Z","added":1,"updated":1,"missing":1,"unmatched":1,"tookMs":5,"auto":true},"metadaten":{"laeuft":false,"gesamt":3,"fertig":1}}"#) {
                _ = ($0.beschaeftigt, $0.taktWahl, $0.stand?.anteil, $0.lastResult?.text, $0.metadaten?.anteil)
                _ = (KleineVerwaltung.anteil([$0, $0]), KleineVerwaltung.letztePruefung([$0]))
            },
            fall([LogLine].self, #"[{"at":"2026-01-01T10:00:00Z","level":"warn","area":"a","message":"m"}]"#) { _ = KleineVerwaltung.protokollText($0) },
            fall(AdminWuensche.self, #"{"wishes":[{"id":"w","by":"N","avatar":"av-a","title":"T","year":2020,"state":"open","createdAt":"2026-01-01T10:00:00Z","mine":false,"staffel":1,"folge":2,"art":"series","tmdbId":"5","auch":["M"]}]}"#) { a in
                Wunschgruppen.gruppieren((a.wishes ?? []).compactMap(\.wert)).forEach { _ = ($0.offen, $0.zustand, $0.titel) }
            },
            fall(WunschVorschlaege.self, #"{"vorschlaege":[{"art":"series","titel":"T","originaltitel":"O","jahr":2020,"tmdbId":"5","poster":"/api/v1/x","schonDa":false,"schonGewuenscht":false,"staffeln":{"vorhanden":[1,2],"fehlend":[{"nr":3,"name":"Staffel 3","folgen":8,"datum":"2020-01-02","schonGewuenscht":false}],"kommend":[{"nr":4}]}}]}"#) {
                $0.vorschlaege.forEach { _ = ($0.zeile, $0.staffeln?.stand, $0.staffeln?.offenZeile, $0.staffeln?.offen.map(\.zeile)) }
            },
            fall(FehlendeStaffel.self, #"{"staffel":3,"name":"","folgen":8,"datum":"2020-01-02","erschienen":true,"poster":"p","wunsch":{"id":"w","state":"open","mine":true}}"#) {
                _ = ($0.titel, $0.hinweis, $0.marke, $0.satz, $0.beschreibung, $0.wuenschbar)
            },
            fall(FehlendeFolgen.self, #"{"staffel":1,"anzahl":2,"folgen":[{"nr":3,"titel":"","datum":"2020-01-02","erschienen":false}]}"#) {
                _ = ($0.folgen ?? []).map { ($0.name, $0.hinweis, $0.marke) }
                _ = StaffelLuecken.liste(($0.folgen ?? []).map(\.nr) + [1, 2, 3])
            },
            fall(Filmografie.self, #"{"verfuegbar":true,"vorhanden":[\#(t)],"fehlend":[{"tmdbId":5,"titel":"F","jahr":2020,"datum":"2020-01-02","art":"series","rolle":"R","folgen":3}]}"#) {
                $0.fehlend.forEach { _ = ($0.id, $0.rollenZeile, $0.film.wunschJahr) }
            },
            fall(Liste.self, #"{"id":"l","name":"L","von":{"id":"a","name":"M","avatar":"av-a"},"meine":true,"geteilt":false,"gemeinsam":false,"darfAendern":true,"anzahl":3,"erstelltAm":"2026-01-01T10:00:00Z","enthaelt":true,"vorschau":[\#(t)]}"#) {
                _ = ($0.anzahlText, $0.von.initial)
            },
            fall(DownloadWarteschlange.self, #"{"wartenDringend":1,"wartenHatZeit":2,"laufend":1,"fertig":0,"belegtBytes":5,"grenzeBytes":10,"moeglich":true}"#) { _ = $0.offen },
            fall(MkvListe.self, #"{"formate":[{"endung":".avi","anzahl":3,"bytes":100,"inAllen":true}],"dateien":[{"fileId":"f","itemId":"i","pfad":"p","sizeBytes":5,"kind":"episode","titel":"T","jahr":2000,"serie":"S","staffel":1,"folge":2,"endung":".avi","inAllen":true}],"gesamt":3,"ffmpeg":true,"stand":{"laeuft":true,"aktuell":{"fileId":"f","name":"n"},"schritt":"kopieren","anteil":0.5,"restSek":90,"wartend":["a"],"fertig":1,"gescheitert":0,"ergebnisse":[{"fileId":"f","ergebnis":"ok"}]}}"#) {
                _ = (($0.dateien ?? []).map(\.anzeige), $0.stand?.offen, ($0.formate ?? []).map(\.name))
            },
            fall(Aufraeumen.self, #"{"duplicates":[{"itemId":"i","title":"T","year":2000,"files":[\#(f)],"art":"teile","identisch":["f"]}],"missing":[\#(f)],"unmatched":[\#(t)],"pending":1,"ausgelassen":[{"libraryId":"l","name":"L","liste":[{"grund":"scheibe","anzahl":1,"pfade":["a.iso"]}]}],"umgewandelt":["x"]}"#) {
                _ = ($0.scheiben, ($0.duplicates ?? []).map { ($0.sindTeile, $0.doppeltOderFalsch, $0.dateienGeordnet) })
            },
            fall(BildschirmzeitVerwaltung.self, #"{"regel":{"aktiv":true,"schultage":{"von":"16:00","bis":"19:00","minuten":60},"wochenende":{"von":"","bis":"","minuten":90}},"genutztMinuten":15,"budgetMinuten":60,"geschenkt":30,"verlaengertBis":"20:00","fensterHeute":true}"#) {
                _ = ($0.kontoText, $0.standText, $0.mehrMoeglich)
            },
            fall(Sicherungen.self, #"{"sicherungen":[{"nr":1,"tag":"2026-01-01","mb":5}],"zuletzt":"x","generationen":7}"#) {
                $0.liste.forEach { _ = ($0.name, $0.groesse, $0.tagText()) }
            },
            fall(UpdateStand.self, #"{"installiert":"0.1.71","container":true,"paket":"","einstellung":{"pruefen":"t","pruefZeit":"","auto":"","fensterVon":"","fensterBis":""},"protokoll":[{"at":"2026-01-01T10:00:00Z","von":"a","nach":"b","ergebnis":"fehler","notiz":"n","auto":false}],"laeuft":false,"wiedergaben":0,"tokenGesetzt":false,"tokenQuelle":"","tokenUngueltig":false,"releaseSeite":"","geprueft":"2026-01-01T10:00:00Z","neueste":{"version":"9","tag":"v9","url":"u","published":"2026-01-01T10:00:00Z"},"neuer":true,"aktualisierer":true,"aktualisiererStand":{"seit":"2026-01-01T10:00:00Z","nach":"9","code":"ok"}}"#) {
                _ = ($0.weg, $0.kurz, $0.fehlgeschlagen(seit: .distantPast), $0.gibtNeueres)
            },
        ]
    }

    private static let seltsam: [Any] = [
        NSNull(), "", "x", -1, 0, Int64.max, Int64.min, 1e300, -1e300, true, [Any](), [String: Any](), [NSNull()], ["x": 1],
        "\u{0}🎬\u{202E}", String(repeating: "ä", count: 5000), "0001-01-01T00:00:00Z", "9999-99-99",
    ]

    /// Jede Stelle im Baum einmal weggelassen und einmal durch jeden
    /// seltsamen Wert ersetzt.
    private func abarten(_ wert: Any) -> [Any] {
        var raus: [Any] = []
        if let o = wert as? [String: Any] {
            for (k, v) in o {
                var ohne = o; ohne[k] = nil; raus.append(ohne)
                for s in Self.seltsam { var x = o; x[k] = s; raus.append(x) }
                for a in abarten(v) { var x = o; x[k] = a; raus.append(x) }
            }
        } else if let l = wert as? [Any], let erstes = l.first {
            raus.append(l + l)
            for s in Self.seltsam { raus.append([s] + l.dropFirst()) }
            for a in abarten(erstes) { raus.append([a] + l.dropFirst()) }
        }
        return raus
    }

    /// Entweder ein Fehler, den die App zeigen kann, oder ein Wert, mit dem
    /// sie rechnen kann — nie ein Absturz.
    func testKeineAntwortBringtDieAppZumAbsturz() throws {
        var gelesen = 0, abgelehnt = 0
        for f in faelle {
            let daten = Data(f.json.utf8)
            XCTAssertNoThrow(try f.lesen(daten), "\(f.name): das Muster selbst muss lesbar sein")
            for a in abarten(try JSONSerialization.jsonObject(with: daten)) {
                let kaputt = try JSONSerialization.data(withJSONObject: a)
                do { try f.lesen(kaputt); gelesen += 1 } catch { abgelehnt += 1 }
            }
            for schnitt in stride(from: 0, to: daten.count, by: max(1, daten.count / 40)) {
                XCTAssertThrowsError(try f.lesen(daten.prefix(schnitt)), "\(f.name): abgeschnitten")
            }
        }
        XCTAssertGreaterThan(gelesen, 1000)
        XCTAssertGreaterThan(abgelehnt, 1000)
    }
}

/// Der Player soll auch zugehen, wenn der Server nicht mehr antwortet.
@MainActor
final class WarteHoechstensTests: XCTestCase {
    func testLangeArbeitHaeltNichtAuf() async {
        let beginn = ContinuousClock.now
        var fertig = false
        await warteHoechstens(.milliseconds(200)) {
            try? await Task.sleep(for: .seconds(3))
            fertig = true
        }
        XCTAssertLessThan(ContinuousClock.now - beginn, .seconds(2))
        XCTAssertFalse(fertig)
    }

    func testKurzeArbeitWirdAbgewartet() async {
        var fertig = false
        await warteHoechstens(.seconds(5)) { fertig = true }
        XCTAssertTrue(fertig)
    }
}

/// HEVC als „hev1": Ton ohne Bild auf jedem Apple-Gerät.
final class HevcKennungTests: XCTestCase {
    private func kasten(_ art: String, _ inhalt: Data) -> Data {
        var d = Data()
        withUnsafeBytes(of: UInt32(inhalt.count + 8).bigEndian) { d.append(contentsOf: $0) }
        return d + Data(art.utf8) + inhalt
    }

    private func film(_ kennung: String, gruppen: UInt8 = 3) -> Data {
        var hvcC = Data(repeating: 1, count: 23)
        hvcC[22] = gruppen
        let eintrag = kasten(kennung, Data(repeating: 0, count: 78) + kasten("hvcC", hvcC))
        let stsd = kasten("stsd", Data([0, 0, 0, 0, 0, 0, 0, 1]) + eintrag)
        let spur = kasten("trak", kasten("tkhd", Data(count: 20)) + kasten("mdia", kasten("minf", kasten("stbl", stsd))))
        // „hev1" in den Bilddaten ist kein Eintrag und muss bleiben.
        return kasten("ftyp", Data("isomhev1".utf8)) + kasten("mdat", Data("xxhev1xx".utf8))
            + kasten("moov", kasten("mvhd", Data(count: 30)) + spur)
    }

    private func gerichtet(_ daten: Data) throws -> (Bool, Data) {
        let datei = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString + ".mp4")
        defer { try? FileManager.default.removeItem(at: datei) }
        try daten.write(to: datei)
        return (HevcKennung.richten(datei), try Data(contentsOf: datei))
    }

    func testAendertNurDenEintrag() throws {
        let (ja, neu) = try gerichtet(film("hev1"))
        XCTAssertTrue(ja)
        // Gleich wie eine Datei, die von Anfang an „hvc1" hiess.
        XCTAssertEqual(neu, film("hvc1"))
    }

    func testLaesstAnderesInRuhe() throws {
        for d in [film("hvc1"), film("avc1"), film("hev1", gruppen: 0), Data(), Data("kein Film".utf8)] {
            let (ja, neu) = try gerichtet(d)
            XCTAssertFalse(ja)
            XCTAssertEqual(neu, d)
        }
    }

    func testAbgeschnittenUndVerdreht() throws {
        let gut = film("hev1")
        for n in 0..<gut.count { _ = try gerichtet(gut.prefix(n)) }
        for n in 0..<gut.count {
            var d = gut
            d[n] = 0xFF
            _ = try gerichtet(d)
        }
    }
}
