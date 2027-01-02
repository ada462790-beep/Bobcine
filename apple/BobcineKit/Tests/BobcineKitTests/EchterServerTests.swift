// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if canImport(AVFoundation)
import AVFoundation
import XCTest
@testable import BobcineKit

/// Von unterwegs schauen, gegen einen echten Server mit selbst
/// ausgestelltem Zertifikat und einem Lauscher dazwischen. Läuft nur im
/// Labor (`tools/simulator/fern_labor.py`), sonst übersprungen.
@MainActor
final class EchterServerTests: XCTestCase {

    private var heim = "", ip = "", befehle = ""

    override func setUp() async throws {
        let u = ProcessInfo.processInfo.environment
        guard let h = u["BOBCINE_LABOR_HEIM"], let i = u["BOBCINE_LABOR_IP"], let b = u["BOBCINE_LABOR_BEFEHLE"] else {
            throw XCTSkip("nur im Labor (tools/simulator/fern_labor.py)")
        }
        (heim, ip, befehle) = (h, i, b)
    }

    private struct Bericht: Decodable { let anfragen: Int; let geheim: Int; let lauscher: String }

    @discardableResult
    private func labor(_ weg: String = "/bericht") async throws -> Bericht {
        let (d, _) = try await URLSession.shared.data(from: URL(string: befehle + weg)!)
        return try JSONDecoder().decode(Bericht.self, from: d)
    }

    private func speicher() -> TokenStore {
        TokenStore(fach: SpeicherGeheimfach(), defaults: UserDefaults(suiteName: "labor-\(UUID().uuidString)")!)
    }

    /// Einmal zu Hause anmelden, wie es jeder tut.
    private func zuHauseAnmelden(_ store: TokenStore) async throws -> ServerEintrag {
        let s = Session(store: store)
        await s.useServer(address: heim)
        guard case .choosingProfile(let karten) = s.stage, let chef = karten.first(where: { $0.name == "Admin" }) else {
            throw XCTSkip("keine Profilwahl: \(s.stage)")
        }
        await s.unlock(chef, secret: "lumen-sim-2026")
        guard case .signedIn = s.stage else {
            XCTFail("zu Hause: \(s.stage)")
            throw CancellationError()
        }
        return try XCTUnwrap(store.server.first)
    }

    /// Dasselbe Gerät, nur nicht mehr zu Hause: Dort verschwinden die Pakete.
    private func unterwegs(_ store: TokenStore, _ e: ServerEintrag, nur: [String]? = nil) {
        var fort = ServerEintrag(id: e.id, name: e.name, adresse: URL(string: "http://192.0.2.7:8097")!,
                                 adresseAussen: e.adresseAussen, kennung: e.kennung, heimBeweis: e.heimBeweis)
        fort.adressenAussen = nur.map { $0.compactMap(URL.init(string:)) } ?? e.adressenAussen
        fort.zertifikat = e.zertifikat
        fort.zuletztAussen = e.zuletztAussen
        store.speichern(fort)
    }

    private func start(_ store: TokenStore) async -> (Session, Double) {
        let s = Session(store: store), beginn = Date()
        let lauf = Task { await s.start() }
        while Date().timeIntervalSince(beginn) < 20 {
            if case .startingUp = s.stage {} else { break }
            try? await Task.sleep(for: .milliseconds(50))
        }
        lauf.cancel()
        let dauer = Date().timeIntervalSince(beginn)
        print("[labor] \(name): \(String(format: "%.1f", dauer)) s, Zertifikat \(store.server.first?.zertifikat?.prefix(8) ?? "-")")
        return (s, dauer)
    }

    private func drin(_ s: Session, file: StaticString = #filePath, line: UInt = #line) {
        guard case .signedIn = s.stage else { return XCTFail("\(s.stage)", file: file, line: line) }
        XCTAssertTrue(s.ueberAussen, file: file, line: line)
    }

    /// Der ganze Weg: zu Hause angemeldet, unterwegs ohne einen Handgriff
    /// drin — vorbei an einer Adresse, die keine Pakete annimmt, und einem
    /// Lauscher, der kein Token zu sehen bekommt. Danach laufen Bilder,
    /// Film und Tonspur über das festgenagelte Zertifikat.
    func testUnterwegsOhneEinrichten() async throws {
        let store = speicher()
        let e = try await zuHauseAnmelden(store)
        // Davor steht womöglich noch eine aus der Verwaltung.
        XCTAssertEqual(e.adressenAussen?.suffix(3).map(\.absoluteString),
                       ["https://192.0.2.1", "https://\(ip):8198", "https://\(ip):8197"])
        unterwegs(store, e)
        let vorher = try await labor()
        let (s, dauer) = await start(store)
        drin(s)
        XCTAssertLessThan(dauer, 5)
        let jetzt = try XCTUnwrap(store.server.first)
        XCTAssertEqual(jetzt.zuletztAussen?.absoluteString, "https://\(ip):8197")
        XCTAssertEqual(jetzt.zertifikat?.count, 64)
        let nachher = try await labor()
        XCTAssertGreaterThan(nachher.anfragen, vorher.anfragen, "der Lauscher wurde gefragt")
        XCTAssertEqual(nachher.geheim, vorher.geheim, "ihm ging nichts Geheimes zu")

        // Mediathek, Poster und Film über dieselbe Leitung.
        let filme = try await s.client.items(kind: "movie", limit: 30)
        XCTAssertFalse(filme.isEmpty)
        for f in filme {
            if let bild = await s.client.artworkURL(for: f) {
                let (d, a) = try await Vertrauen.sitzung.data(from: bild)
                XCTAssertEqual((a as? HTTPURLResponse)?.statusCode, 200)
                XCTAssertFalse(d.isEmpty)
                break
            }
        }
        var gespielt = 0
        for f in filme where gespielt < 3 {
            guard let datei = try await s.client.item(f.id).files.first else { continue }
            let plan = try await s.client.plan(fileId: datei.id)
            let url = await s.client.streamURL(for: datei, plan: plan.plan)
            XCTAssertEqual(url.scheme, "https")
            let durch = await Durchreiche.shared.adresse(fuer: url)
            XCTAssertEqual(durch?.host, "127.0.0.1", "AVPlayer kennt kein festgenageltes Zertifikat")
            let posten = AVPlayerItem(url: try XCTUnwrap(durch)), player = AVPlayer(playerItem: posten)
            player.isMuted = true
            player.play()
            for _ in 0..<200 where posten.currentTime().seconds < 0.5 && posten.status != .failed {
                try await Task.sleep(for: .milliseconds(100))
            }
            XCTAssertEqual(posten.status, .readyToPlay, "\(f.title): \(String(describing: posten.error))")
            XCTAssertGreaterThan(posten.currentTime().seconds, 0.3, f.title)
            // Springen: weit vor und wieder zurück, und jedes Mal läuft es weiter.
            let dauer = try await posten.asset.load(.duration).seconds
            for ziel in [dauer * 0.7, dauer * 0.2] where dauer.isFinite && dauer > 10 {
                await player.seek(to: CMTime(seconds: ziel, preferredTimescale: 600), toleranceBefore: .zero, toleranceAfter: .zero)
                player.play()
                for _ in 0..<150 where posten.currentTime().seconds < ziel + 0.5 { try await Task.sleep(for: .milliseconds(100)) }
                XCTAssertGreaterThan(posten.currentTime().seconds, ziel + 0.3, "\(f.title): nach dem Sprung auf \(Int(ziel)) s")
            }
            player.pause()
            gespielt += 1
        }
        XCTAssertGreaterThan(gespielt, 0)
    }

    /// Wie schnell ist der Weg durch die Leitung, verglichen mit dem
    /// direkten zur selben Gegenstelle?
    func testGeschwindigkeit() async throws {
        let direkt = try XCTUnwrap(ProcessInfo.processInfo.environment["BOBCINE_LABOR_DIREKT"])
        try XCTSkipIf(direkt == ip, "ohne Namen kein Unterschied")
        let zert = try await labor().lauscher, mb = 400
        func messen(_ host: String) async throws -> Double {
            let url = URL(string: "https://\(host):8195/\(mb)")!
            Vertrauen.setzen(zert, fuer: url)
            let beginn = Date(), (daten, _) = try await Leitung.daten(von: url)
            XCTAssertEqual(daten.count, mb << 20)
            return Double(mb) / Date().timeIntervalSince(beginn)
        }
        let a = try await messen(direkt), b = try await messen(ip)
        print("[labor] Durchsatz: direkt \(Int(a)) MB/s, durch die Leitung \(Int(b)) MB/s")
        XCTAssertGreaterThan(b, 40, "reicht für mehrere 4K-Filme zugleich")
    }

    /// Gemeinsam schauen: der WebSocket durch die Leitung, in beide Richtungen.
    func testGemeinsamSchauen() async throws {
        let store = speicher()
        unterwegs(store, try await zuHauseAnmelden(store))
        let (s, _) = await start(store)
        drin(s)
        let alle = try await s.client.items(kind: "movie", limit: 5), film = try XCTUnwrap(alle.first)
        let antwort = try await s.client.zusammenAnlegen(itemId: film.id, positionMs: 1000, pausiert: true)
        let sitzung = ZusammenSitzung(client: s.client, antwort: antwort, gastgeber: true)
        for _ in 0..<80 where sitzung.teilnehmer.isEmpty { try await Task.sleep(for: .milliseconds(100)) }
        XCTAssertEqual(sitzung.teilnehmer.count, 1, "die Liste kommt nur über den WebSocket")

        // Jemand zu Hause kommt dazu; der nächste Film geht von hier dorthin.
        let daheim = Session(store: speicher())
        await daheim.useServer(address: heim)
        guard case .choosingProfile(let karten) = daheim.stage, let chef = karten.first(where: { $0.name == "Admin" }) else {
            return XCTFail("\(daheim.stage)")
        }
        await daheim.unlock(chef, secret: "lumen-sim-2026")
        let dort = try await daheim.client.zusammenBeitreten(code: try XCTUnwrap(antwort.code))
        let zweite = ZusammenSitzung(client: daheim.client, antwort: dort, gastgeber: false)
        for _ in 0..<80 where sitzung.teilnehmer.count < 2 { try await Task.sleep(for: .milliseconds(100)) }
        XCTAssertEqual(sitzung.teilnehmer.count, 2)
        let naechster = try XCTUnwrap(alle.last)
        sitzung.titelWechseln(itemId: naechster.id, positionMs: 0, pausiert: true)
        for _ in 0..<80 where zweite.itemId != naechster.id { try await Task.sleep(for: .milliseconds(100)) }
        XCTAssertEqual(zweite.itemId, naechster.id)
        zweite.verlassen()
        sitzung.verlassen()
    }

    /// iOS nimmt einer schlafenden App den Port: Danach geht es weiter, auch
    /// mit vielen Anfragen auf einmal.
    func testLeitungNachDemAufwachen() async throws {
        let store = speicher()
        unterwegs(store, try await zuHauseAnmelden(store))
        let (s, _) = await start(store)
        drin(s)
        for _ in 0..<2 {
            Vermittler.shared.zuschlagen()
            let client = s.client
            let zahl = try await withThrowingTaskGroup(of: Int.self) { g in
                for _ in 0..<12 { g.addTask { try await client.items(kind: "movie", limit: 5).count } }
                return try await g.reduce(0, +)
            }
            XCTAssertEqual(zahl, 60)
        }
    }

    /// Gemeinsam schauen, und unterwegs wechselt das Netz: Die Verbindung ist
    /// tot, ohne dass es jemand sagt. Inzwischen geht zu Hause die nächste
    /// Folge los. Die Sitzung merkt es, kommt zurück und geht mit.
    func testGemeinsamNachNetzwechsel() async throws {
        try await labor("/ueber-leitung")
        do { try await nachNetzwechsel() } catch { XCTFail("\(error)") }
        try await labor("/ohne-leitung")
    }

    private func nachNetzwechsel() async throws {
        let store = speicher()
        unterwegs(store, try await zuHauseAnmelden(store), nur: ["https://\(ip):8194"])
        let (s, _) = await start(store)
        drin(s)
        let alle = try await s.client.items(kind: "movie", limit: 5), film = try XCTUnwrap(alle.first)
        let antwort = try await s.client.zusammenAnlegen(itemId: film.id, positionMs: 1000, pausiert: true)
        let sitzung = ZusammenSitzung(client: s.client, antwort: antwort, gastgeber: true)
        let daheim = Session(store: speicher())
        await daheim.useServer(address: heim)
        guard case .choosingProfile(let karten) = daheim.stage, let chef = karten.first(where: { $0.name == "Admin" }) else {
            return XCTFail("\(daheim.stage)")
        }
        await daheim.unlock(chef, secret: "lumen-sim-2026")
        let dort = try await daheim.client.zusammenBeitreten(code: try XCTUnwrap(antwort.code))
        let zweite = ZusammenSitzung(client: daheim.client, antwort: dort, gastgeber: false)
        for _ in 0..<80 where sitzung.teilnehmer.count < 2 { try await Task.sleep(for: .milliseconds(100)) }
        XCTAssertEqual(sitzung.teilnehmer.count, 2)

        try await labor("/einfrieren")
        let naechster = try XCTUnwrap(alle.last), beginn = Date()
        zweite.titelWechseln(itemId: naechster.id, positionMs: 0, pausiert: true)
        sitzung.verbindungPruefen()  // wie Session.netzGewechselt
        for _ in 0..<450 where sitzung.itemId != naechster.id { try await Task.sleep(for: .milliseconds(100)) }
        let dauer = Date().timeIntervalSince(beginn)
        print("[labor] nach dem Netzwechsel wieder dabei: \(String(format: "%.1f", dauer)) s")
        XCTAssertLessThan(dauer, 30)
        XCTAssertEqual(sitzung.wechselZiel, naechster.id, "die Folge, die inzwischen läuft")
        XCTAssertNil(sitzung.endeGrund)
        XCTAssertNil(zweite.endeGrund, "die Sitzung blieb für alle bestehen")
        zweite.verlassen()
        sitzung.verlassen()
    }

    /// Ein grosser Download von unterwegs, dessen Leitung zweimal mittendrin
    /// abreisst (das Gerät schlief, das Netz wechselte): Er macht dort
    /// weiter, wo er war, und am Ende stimmt jedes Byte.
    func testAbgerissenerDownloadGehtWeiter() async throws {
        struct Stand: Decodable { let lauscher: String; let abrufe: [[Zahl]]? }
        enum Zahl: Decodable {
            case ab(Int), ausweis(Bool)
            init(from d: Decoder) throws {
                let c = try d.singleValueContainer()
                if let b = try? c.decode(Bool.self) { self = .ausweis(b) } else { self = .ab(try c.decode(Int.self)) }
            }
        }
        func stand() async throws -> Stand {
            try JSONDecoder().decode(Stand.self, from: try await URLSession.shared.data(from: URL(string: befehle + "/bericht")!).0)
        }
        let client = APIClient(baseURL: URL(string: "https://\(ip):8195")!, token: "labor")
        await client.pinnen(try await labor().lauscher)
        let id = "labor-\(UUID().uuidString.prefix(8))", gross = Int64(40 << 20)
        let titel = try JSONDecoder.bobcine.decode(Item.self, from: Data(#"{"id":"\#(id)","libraryId":"l","kind":"movie","title":"Labor","matchState":"matched","addedAt":"2027-01-01T00:00:00Z"}"#.utf8))
        let datei = DownloadDatei(fileId: id, dateiname: "labor.mp4", groesse: gross, hoehe: 1080)
        let laden = Downloads.shared
        let begonnen = await laden.laden(item: titel, datei: datei, client: client, serverId: "labor", accountId: "labor")
        XCTAssertTrue(begonnen, laden.meldung ?? "")
        for _ in 0..<600 where [.laeuft, .wartet].contains(laden.katalog[id]?.zustand) { try await Task.sleep(for: .milliseconds(100)) }
        let eintrag = try XCTUnwrap(laden.katalog[id])
        defer { laden.loeschen(id) }
        XCTAssertEqual(eintrag.zustand, .fertig, eintrag.fehler ?? "")
        let daten = try Data(contentsOf: try XCTUnwrap(laden.lokaleDatei(eintrag)))
        XCTAssertEqual(daten.count, Int(gross))
        for i in stride(from: 0, to: daten.count / 32, by: 4001) {
            XCTAssertEqual(Pinnen.fingerabdruck(Data(String(i).utf8)), daten[(i * 32)..<(i * 32 + 32)].map { String(format: "%02x", $0) }.joined())
        }
        let abrufe = try await stand().abrufe ?? []
        print("[labor] Abrufe: \(abrufe)")
        XCTAssertEqual(abrufe.count, 3, "zweimal abgerissen, zweimal fortgesetzt")
    }

    /// Nur noch der Lauscher antwortet: dann lieber gar nicht hinein.
    func testNurDerLauscher() async throws {
        let store = speicher()
        let e = try await zuHauseAnmelden(store)
        unterwegs(store, e, nur: ["https://\(ip):8198"])
        let vorher = try await labor()
        let (s, dauer) = await start(store)
        XCTAssertLessThan(dauer, 6)
        if case .signedIn = s.stage { XCTFail("über den Lauscher hinein") }
        let nachher = try await labor()
        XCTAssertGreaterThan(nachher.anfragen, vorher.anfragen)
        XCTAssertEqual(nachher.geheim, vorher.geheim)
    }

    /// Der Server hat ein neues Zertifikat (neu aufgesetzt, gleiche
    /// Daten): Er weist sich damit aus, und die App nimmt das neue.
    func testNeuesZertifikat() async throws {
        let store = speicher()
        let e = try await zuHauseAnmelden(store)
        unterwegs(store, e)
        drin(await start(store).0)
        let alt = try XCTUnwrap(store.server.first?.zertifikat)
        try await labor("/zertifikat")
        drin(await start(store).0)
        XCTAssertNotEqual(store.server.first?.zertifikat, alt)
    }

    /// Ein neues Gerät über den Link aus der Verwaltung — und dasselbe mit
    /// einem falschen Fingerabdruck.
    func testLinkNeuesGeraet() async throws {
        let daheim = try await zuHauseAnmelden(speicher())
        struct Hallo: Decodable { let zertifikat: String? }
        let (roh, _) = try await URLSession.shared.data(from: URL(string: heim + "/api/v1/hello")!)
        let zert = try JSONDecoder().decode(Hallo.self, from: roh).zertifikat
        func link(_ z: String) throws -> Verbindungslink {
            var t = URLComponents(string: "bobcine://verbinden")!
            t.queryItems = [.init(name: "adresse", value: "https://\(ip):8197"), .init(name: "zertifikat", value: z),
                            .init(name: "kennung", value: daheim.kennung)]
            return try XCTUnwrap(Verbindungslink(t.url!))
        }
        let gut = Session(store: speicher())
        await gut.linkVerbinden(try link(try XCTUnwrap(zert)))
        XCTAssertEqual(gut.stage, .unterwegs)
        await gut.unlockUnterwegs(name: "Admin", secret: "lumen-sim-2026")
        guard case .signedIn = gut.stage else { return XCTFail("\(gut.stage)") }

        let falsch = Session(store: speicher())
        await falsch.linkVerbinden(try link(String(repeating: "a", count: 64)))
        guard case .needsServer(let grund?) = falsch.stage else { return XCTFail("\(falsch.stage)") }
        XCTAssertFalse(grund.isEmpty)
    }

    /// Noch nie zu Hause gewesen: Der Link trägt auch die Einladung. Verbinden,
    /// Profil anlegen, neu starten — und was geschieht, wenn es nicht geht.
    func testLinkMitEinladung() async throws {
        let chef = Session(store: speicher())
        await chef.useServer(address: heim)
        guard case .choosingProfile(let karten) = chef.stage, let admin = karten.first(where: { $0.name == "Admin" }) else { return XCTFail("\(chef.stage)") }
        await chef.unlock(admin, secret: "lumen-sim-2026")
        let einladung = try await chef.client.adminCreateInvite(libraries: [])
        struct Hallo: Decodable { let zertifikat: String?, kennung: String? }
        let (roh, _) = try await URLSession.shared.data(from: URL(string: heim + "/api/v1/hello")!)
        let hallo = try JSONDecoder().decode(Hallo.self, from: roh)
        func link(_ adresse: String, zertifikat: String? = hallo.zertifikat, kennung: String? = hallo.kennung, code: String? = einladung.code) throws -> Verbindungslink {
            var t = URLComponents(string: "bobcine://verbinden")!
            t.queryItems = [URLQueryItem(name: "adresse", value: adresse), .init(name: "zertifikat", value: zertifikat),
                            .init(name: "kennung", value: kennung), .init(name: "einladung", value: code)]
            return try XCTUnwrap(Verbindungslink(t.url!))
        }
        let echt = "https://\(ip):8197"

        // Was nicht passt, verbindet nicht und vergisst den Code.
        for (name, l) in [("falsches Zertifikat", try link(echt, zertifikat: String(repeating: "a", count: 64))),
                          ("anderer Server", try link(echt, kennung: String(repeating: "b", count: 24))),
                          ("niemand da", try link("https://\(ip):1"))] {
            let s = Session(store: speicher())
            await s.linkVerbinden(l)
            guard case .needsServer(let grund?) = s.stage else { XCTFail("\(name): \(s.stage)"); continue }
            print("[labor] \(name): \(grund)")
            XCTAssertNil(s.pendingInvite, name)
            XCTAssertTrue(s.server.isEmpty, name)
            XCTAssertNotEqual(grund, Session.text(BobcineError.unbekanntesGeraet), name)
        }

        let store = speicher()
        let s = Session(store: store)
        await s.linkVerbinden(try link(echt))
        XCTAssertEqual(s.stage, .unterwegs)
        XCTAssertEqual(s.pendingInvite, einladung.code)
        // Ohne PIN lässt der Server von unterwegs niemanden ein Profil anlegen.
        await s.redeemInvite(code: einladung.code, name: "Gast Link", pin: "")
        XCTAssertNotNil(s.lastError)
        await s.redeemInvite(code: einladung.code, name: "Gast Link", pin: "4711")
        guard case .signedIn = s.stage else { return XCTFail("\(s.stage) \(s.lastError ?? "")") }
        // Nach dem Neustart noch drin. Die Adresse aus dem Link ist hier die
        // einzige, nicht ein zweiter Weg (`ueberAussen`) — mit genau dem
        // Zertifikat, das im Link stand.
        let neu = await start(store).0
        guard case .signedIn = neu.stage else { return XCTFail("nach dem Neustart: \(neu.stage)") }
        XCTAssertEqual(neu.aktiverServer?.adresse.absoluteString, echt)
        XCTAssertEqual(neu.aktiverServer?.fingerabdruck, hallo.zertifikat)

        // Noch einmal derselbe Server, schon angemeldet: Das wird gesagt.
        await s.linkVerbinden(try link(echt, code: nil))
        guard case .signedIn = s.stage else { return XCTFail("\(s.stage)") }
        XCTAssertTrue(s.linkSchonAngemeldet)
        XCTAssertEqual(s.server.count, 1)

        // Im eigenen WLAN angemeldet, wo der Name von aussen nirgendwohin
        // führt: Man bleibt drin.
        await chef.linkVerbinden(try link("https://192.0.2.1", code: nil))
        guard case .signedIn = chef.stage else { return XCTFail("aus der Anmeldung geworfen: \(chef.stage)") }
        XCTAssertTrue(chef.linkSchonAngemeldet)
    }

    /// Das erste Mal auf einem schlechten Weg: Jede Verbindung steht erst
    /// sieben Sekunden, oder die ersten fallen gleich wieder. Der Server ist
    /// da, also kommt man hinein — auch durchs Formular, und die Einladung ist
    /// nicht verbraucht, ohne dass jemand drin wäre.
    func testLinkAufZaehemWeg() async throws {
        let chef = Session(store: speicher())
        await chef.useServer(address: heim)
        guard case .choosingProfile(let karten) = chef.stage, let admin = karten.first(where: { $0.name == "Admin" }) else { return XCTFail("\(chef.stage)") }
        await chef.unlock(admin, secret: "lumen-sim-2026")
        struct Hallo: Decodable { let zertifikat: String?, kennung: String? }
        let (roh, _) = try await URLSession.shared.data(from: URL(string: heim + "/api/v1/hello")!)
        let hallo = try JSONDecoder().decode(Hallo.self, from: roh)
        for (name, weg) in [("zäh", "/zaeh/7/0"), ("fällt dreimal", "/zaeh/0/3")] {
            try await labor(weg)
            let einladung = try await chef.client.adminCreateInvite(libraries: [])
            var t = URLComponents(string: "bobcine://verbinden")!
            t.queryItems = [URLQueryItem(name: "adresse", value: "https://\(ip):8193"), .init(name: "zertifikat", value: hallo.zertifikat),
                            .init(name: "kennung", value: hallo.kennung), .init(name: "einladung", value: einladung.code)]
            let link = try XCTUnwrap(Verbindungslink(t.url!))
            let s = Session(store: speicher()), beginn = Date()
            let arbeit = Task { await s.linkVerbinden(link) }
            try await Task.sleep(for: .milliseconds(300))
            XCTAssertEqual(s.linkVerbindet, link.adresseKurz, "man sieht, dass etwas geschieht")
            await arbeit.value
            print("[labor] Link, \(name): \(s.stage) nach \(String(format: "%.1f", Date().timeIntervalSince(beginn))) s")
            XCTAssertNil(s.linkVerbindet)
            XCTAssertEqual(s.stage, .unterwegs, name)
            XCTAssertEqual(s.pendingInvite, einladung.code, name)
            await s.redeemInvite(code: einladung.code, name: "Gast \(name)", pin: "4711")
            XCTAssertNil(s.lastError, name)
        }
        try await labor("/zaeh/0/0")
    }

    /// Warten, bis die App von selbst drin ist — so lange, wie ein Mensch
    /// vor der Seite „nicht erreichbar" sitzen bliebe.
    private func vonSelbst(_ s: Session, _ hoechstens: Double) async throws -> Double {
        let beginn = Date()
        while s.me == nil, Date().timeIntervalSince(beginn) < hoechstens { try await Task.sleep(for: .milliseconds(100)) }
        return Date().timeIntervalSince(beginn)
    }

    /// Angemeldet, unterwegs, und der kleine Server zu Hause braucht für jede
    /// Antwort sechs Sekunden: Die App kommt hinein, und was sie danach
    /// fragt, bricht sie nicht ab.
    func testTraegerServerUnterwegs() async throws {
        let store = speicher(), e = try await zuHauseAnmelden(store)
        try await labor("/ueber-zaeh")
        try await labor("/zaeh/0/0/6")
        addTeardownBlock { @MainActor in
            _ = try? await self.labor("/zaeh/0/0")
            _ = try? await self.labor("/ohne-leitung")
        }
        unterwegs(store, e, nur: ["https://\(ip):8193"])
        let s = Session(store: store)
        Task { await s.start() }
        let dauer = try await vonSelbst(s, 90)
        print("[labor] sechs Sekunden je Antwort: drin \(s.me != nil) nach \(String(format: "%.0f", dauer)) s")
        guard case .signedIn = s.stage else { return XCTFail("\(s.stage)") }
        XCTAssertTrue(s.ueberAussen)
        let titel = try await s.client.items()
        XCTAssertFalse(titel.isEmpty)
    }

    /// Ein Mobilnetz ohne IPv4: Der Name führt dort nur zu einer IPv6-Adresse
    /// (das Netz übersetzt). Die Leitung verbindet nach dem Namen.
    func testNurIPv6() async throws {
        guard let sechs = ProcessInfo.processInfo.environment["BOBCINE_LABOR_SECHS"], !sechs.isEmpty else { throw XCTSkip("ohne LABOR_SECHS") }
        let store = speicher(), e = try await zuHauseAnmelden(store)
        try await labor("/ueber-sechs")
        addTeardownBlock { @MainActor in _ = try? await self.labor("/ohne-leitung") }
        unterwegs(store, e, nur: ["https://\(sechs):8193"])
        let s = Session(store: store)
        Task { await s.start() }
        let dauer = try await vonSelbst(s, 30)
        print("[labor] nur IPv6: drin \(s.me != nil) nach \(String(format: "%.1f", dauer)) s")
        XCTAssertNotNil(s.me)
        XCTAssertTrue(s.ueberAussen)
    }

    /// Ein fremdes Gerät tippt nur die Adresse: Ohne Beweis geht weder PIN
    /// noch Passwort hin.
    func testGetipptOhneBeweis() async throws {
        let s = Session(store: speicher())
        await s.useServer(address: "https://\(ip):8197")
        guard case .needsServer(let grund?) = s.stage else { return XCTFail("\(s.stage)") }
        XCTAssertEqual(grund, Session.text(BobcineError.unbekanntesGeraet))
    }
}
#endif
