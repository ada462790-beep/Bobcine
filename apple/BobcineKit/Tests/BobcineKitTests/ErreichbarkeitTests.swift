// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import BobcineKit

/// „Ohne erreichbaren Server lädt es die ganze Zeit": Jede Art, wie ein
/// Server fehlen kann, gegen echte Leitungen auf diesem Rechner — mit
/// gemessener Zeit, bis statt des Rads eine klare Seite dasteht.
@MainActor
final class ErreichbarkeitTests: XCTestCase {

    private var server: [MiniServer] = []

    override func tearDown() async throws {
        server.forEach { $0.aufhoeren() }
        server = []
    }

    private func mini(_ art: MiniServer.Art) throws -> MiniServer {
        let s = try MiniServer(art)
        server.append(s)
        return s
    }

    private func sitzung(_ adresse: String, aussen: String? = nil) -> Session {
        let defaults = UserDefaults(suiteName: "erreichbar-\(UUID().uuidString)")!
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        var e = ServerEintrag(id: "s1", name: "Zuhause", adresse: URL(string: adresse)!, kennung: "k-1")
        e.adresseAussen = aussen.flatMap { URL(string: $0) }
        store.speichern(e)
        store.setzeToken("TOKEN", fuer: "s1")
        store.zuletztBenutzt = "s1"
        return Session(store: store)
    }

    /// Kaltstart; zurück kommt, wie lange sich nur das Rad drehte.
    private func kaltstart(_ s: Session) async -> Double {
        let beginn = ContinuousClock.now
        let start = Task { await s.start() }
        while true {
            if case .startingUp = s.stage {} else { break }
            if ContinuousClock.now - beginn > .seconds(30) { break }
            try? await Task.sleep(for: .milliseconds(50))
        }
        start.cancel()
        let dauer = ContinuousClock.now - beginn
        return Double(dauer.components.seconds) + Double(dauer.components.attoseconds) / 1e18
    }

    private func klareSeite(_ name: String, _ s: Session, _ dauer: Double, file: StaticString = #filePath, line: UInt = #line) {
        print("[erreichbar] \(name): \(String(format: "%.1f", dauer)) s")
        XCTAssertLessThan(dauer, 5, name, file: file, line: line)
        guard case .unerreichbar(let u) = s.stage else {
            return XCTFail("\(name): \(s.stage)", file: file, line: line)
        }
        XCTAssertEqual(u.name, "Zuhause", file: file, line: line)
        XCTAssertFalse(u.versuche.isEmpty, file: file, line: line)
    }

    func testServerAus() async throws {
        let s = sitzung("http://127.0.0.1:\(try MiniServer.freierPort())")
        klareSeite("aus (abgelehnt)", s, await kaltstart(s))
    }

    func testPaketeVerworfen() async throws {
        let m = try mini(.verwirft)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        klareSeite("Pakete verworfen", s, await kaltstart(s))
    }

    func testStumm() async throws {
        let m = try mini(.stumm)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        klareSeite("nimmt an, sagt nichts", s, await kaltstart(s))
    }

    func testTroepfelt() async throws {
        let m = try mini(.troepfelt)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        klareSeite("Byte um Byte", s, await kaltstart(s))
    }

    func testNameUnbekannt() async throws {
        let s = sitzung("http://gibt-es-nicht.invalid:8097")
        klareSeite("DNS", s, await kaltstart(s))
    }

    func testAuchVonAussenNicht() async throws {
        let m = try mini(.verwirft), a = try mini(.verwirft)
        let s = sitzung("http://127.0.0.1:\(m.port)", aussen: "https://127.0.0.1:\(a.port)")
        klareSeite("zu Hause und von aussen verworfen", s, await kaltstart(s))
        guard case .unerreichbar(let u) = s.stage else { return }
        XCTAssertEqual(u.versuche.map(\.aussen), [false, true], "beide Wege stehen da")
    }

    func testVerstummtNachHallo() async throws {
        let m = try mini(.nurHallo)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        klareSeite("antwortet nur auf /hello", s, await kaltstart(s))
    }

    /// Eine Einladung gilt einmal: Bricht die App das Einlösen ab, während der
    /// Server noch rechnet, ist sie verbraucht, und die Person steht draussen.
    /// Auf einer zähen Leitung wartet sie darum, statt nach vier Sekunden
    /// „nicht erreichbar" zu sagen. Das gilt auch fürs Anmelden von unterwegs.
    func testEinloesenBrichtNichtAb() async throws {
        let m = try mini(.zaeh(6))
        let client = APIClient(baseURL: URL(string: "http://127.0.0.1:\(m.port)")!)
        async let ein = client.redeemInvite(code: "CODE", name: "Mara", lockKind: "pin", secret: "4711")
        let zweiter = APIClient(baseURL: URL(string: "http://127.0.0.1:\(m.port)")!)
        async let an = zweiter.unlock(name: "Mara", secret: "4711", deviceName: "Test")
        let (a, b) = try await (ein, an)
        XCTAssertEqual(a.token, "T")
        XCTAssertEqual(b.token, "T")
    }

    /// Eingelöst, und gleich danach reisst die Leitung ab: Das Profil gibt es,
    /// die Anmeldung auch. Ein Fehler im Formular liesse die Person noch einmal
    /// tippen — und dann heisst es „schon benutzt".
    func testEingeloestUndDannAbgerissen() async throws {
        let m = try mini(.ohneMe)
        let s = sitzung("http://127.0.0.1:\(try MiniServer.freierPort())")
        await s.useServer(address: "http://127.0.0.1:\(m.port)")
        guard case .choosingProfile = s.stage else { return XCTFail("\(s.stage)") }
        await s.redeemInvite(code: "CODE", name: "Mara", pin: "4711")
        XCTAssertNil(s.lastError, "das Formular hat seine Arbeit getan")
        guard case .unerreichbar = s.stage else { return XCTFail("\(s.stage)") }
        m.art = .gesund
        try await bis(12, "angemeldet, ohne noch einmal zu tippen") { s.me != nil }
    }

    /// Wird der erste Versuch abgebrochen (die Ansicht baut sich neu auf),
    /// geht es trotzdem von selbst weiter — nicht vors Adressfeld.
    func testAbgebrochenerStartSuchtWeiter() async throws {
        let m = try mini(.stumm)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        let start = Task { await s.start() }
        try await Task.sleep(for: .seconds(1))
        start.cancel()
        try await Task.sleep(for: .milliseconds(300))
        guard case .unerreichbar = s.stage else { return XCTFail("\(s.stage)") }
        m.art = .gesund
        try await bis(12, "angemeldet") { s.me != nil }
    }

    /// Ist der Server wieder da, geht es ohne einen Tipp hinein.
    func testVonSelbstWieder() async throws {
        let m = try mini(.stumm)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        _ = await kaltstart(s)
        m.art = .gesund
        s.erneutVerbinden()
        try await bis(8, "angemeldet") { s.me != nil }
        XCTAssertFalse(s.ohneServer)
    }

    /// Angemeldet, dann verstummt der Server: die Anfrage scheitert gleich,
    /// die App merkt es und merkt auch, wenn er zurück ist.
    func testVerschwindetUndKommtWieder() async throws {
        let m = try mini(.gesund)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        await s.start()
        XCTAssertNotNil(s.me, "\(s.stage)")

        m.art = .stumm
        let beginn = ContinuousClock.now
        do {
            _ = try await s.client.request("GET", "/items")
            XCTFail("es kam eine Antwort")
        } catch {
            guard case .unreachable? = error as? BobcineError else { return XCTFail("\(error)") }
        }
        let dauer = ContinuousClock.now - beginn
        print("[erreichbar] Seite offen, Server verstummt: \(dauer)")
        XCTAssertLessThan(dauer, .seconds(6))
        try await bis(2, "gemeldet") { s.ohneServer }
        XCTAssertNotNil(s.me, "die Seite bleibt stehen")

        let vorher = s.wiederDa
        m.art = .gesund
        try await bis(12, "wieder da") { !s.ohneServer }
        XCTAssertEqual(s.wiederDa, vorher + 1)
    }

    /// War der Server genau beim Netzwechsel weg, blieb die App früher bis
    /// zum nächsten Wechsel ohne ihn.
    func testWeckenNachNetzwechsel() async throws {
        let m = try mini(.gesund)
        let s = sitzung("http://127.0.0.1:\(m.port)")
        await s.start()
        m.art = .stumm
        s.netzGewechselt()
        try await bis(20, "gemerkt") { s.ohneServer }
        m.art = .gesund
        try await bis(15, "wieder da") { !s.ohneServer }
    }

    /// Ein Server, der da ist und nur lange rechnet, ist nicht „weg".
    func testLangsamIstNichtWeg() async throws {
        let m = try mini(.langsam(5))
        let client = APIClient(baseURL: URL(string: "http://127.0.0.1:\(m.port)")!)
        let beginn = ContinuousClock.now
        _ = try await client.request("GET", "/items")
        XCTAssertGreaterThan(ContinuousClock.now - beginn, .seconds(4))
    }

    /// Der Vermittler steht, der Server dahinter fehlt: 502 ohne JSON.
    func testNurDerVermittlerAntwortet() {
        XCTAssertTrue(APIClient.nurDavor(502, Data("Der Heimserver ist gerade nicht verbunden.\n".utf8)))
        XCTAssertFalse(APIClient.nurDavor(503, Data(#"{"error":"Zu viele Umwandlungen"}"#.utf8)))
        XCTAssertFalse(APIClient.nurDavor(500, Data()))
    }

    private func bis(_ sekunden: Double, _ was: String, _ ja: () -> Bool) async throws {
        let ende = ContinuousClock.now + .seconds(sekunden)
        while ContinuousClock.now < ende {
            if ja() { return }
            try await Task.sleep(for: .milliseconds(50))
        }
        XCTFail("nicht nach \(sekunden) s: \(was)")
    }
}

/// Fernzugriff ab 0.1.72 (docs der API: adressenAussen, Beweis v2).
final class FernzugriffTests: XCTestCase {

    /// Derselbe Testwert wie beim Server: Der Beweis schliesst das gesehene
    /// Zertifikat ein.
    func testBeweisV2Testwert() {
        let k = Aussenweg.beweisSchluessel("bob_test")
        XCTAssertEqual(Aussenweg.beweisGeraet(k), "bdb24f4f3b12f6d5")
        XCTAssertEqual(Aussenweg.beweisRechnen(k, nonce: String(repeating: "A", count: 43),
                                               kennung: "0123456789abcdef01234567",
                                               adresse: "https://name.example:8097",
                                               gesehen: String(repeating: "a", count: 64)),
                       "Rr6SNPqH1ysTzKvi1zwI6ozCSPd4xZgghukF9rbhE0c")
    }

    /// Öffentlich nur verschlüsselt; http höchstens in private Netze.
    func testListeWirdGesiebt() {
        let roh = ["https://Name.Example:8097/", "http://name.example:8097", "http://100.100.1.2:8097",
                   "http://nas.tail1.ts.net:8097", "https://name.example", "https://nutzer@name.example", "ftp://x"]
        XCTAssertEqual(Aussenweg.sauberListe(roh).map(\.absoluteString),
                       ["https://name.example:8097", "http://100.100.1.2:8097", "http://nas.tail1.ts.net:8097", "https://name.example"]
                        .filter { Aussenweg.sauberListe(roh).map(\.absoluteString).contains($0) })
        XCTAssertFalse(Aussenweg.sauberListe(roh).contains { $0.scheme == "http" && $0.host == "name.example" })
        for (host, ja) in [("10.1.2.3", true), ("172.16.0.1", true), ("172.32.0.1", false), ("192.168.1.1", true),
                           ("100.64.0.1", true), ("100.128.0.1", false), ("8.8.8.8", false), ("ts.net.example.com", false)] {
            XCTAssertEqual(Aussenweg.privat(host), ja, host)
        }
    }

    /// Was zuletzt trug, kommt als Erstes dran; ein Fernzugriff, der zu Hause
    /// ausgeschaltet wurde, vergisst alles.
    func testReihenfolgeUndAusschalten() throws {
        let defaults = try XCTUnwrap(UserDefaults(suiteName: "fern-\(UUID().uuidString)"))
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        store.speichern(ServerEintrag(id: "s", name: "NAS", adresse: URL(string: "http://nas:8097")!, kennung: "k"))
        store.aussenListeVomServer(id: "s", adressen: ["https://a.example:8097", "https://a.example"], leeren: true)
        let z = String(repeating: "b", count: 64)
        store.aussenBewiesen(id: "s", adresse: URL(string: "https://a.example")!, zertifikat: z)
        // Neu gelesen: alles noch da.
        var e = try XCTUnwrap(TokenStore(fach: SpeicherGeheimfach(), defaults: defaults).server.first)
        XCTAssertEqual(Aussenweg.aussenwege(e).map(\.absoluteString), ["https://a.example", "https://a.example:8097"])
        XCTAssertEqual(e.zertifikat, z)
        // Eine leere Liste von unterwegs löscht nichts, eine von zu Hause alles.
        XCTAssertFalse(store.aussenListeVomServer(id: "s", adressen: [], leeren: false))
        XCTAssertTrue(store.aussenListeVomServer(id: "s", adressen: [], leeren: true))
        e = try XCTUnwrap(store.server.first)
        XCTAssertTrue(Aussenweg.aussenwege(e).isEmpty)
        XCTAssertNil(e.zertifikat)
    }

    /// Wer eine Seite verlässt, bevor etwas kam, hat keinen Fehler gesehen —
    /// früher stand dort „Swift.CancellationError-Fehler 1".
    @MainActor func testAbgebrochenesRasterZeigtKeinenFehler() async throws {
        let stumm = try MiniServer(.stumm)
        defer { stumm.aufhoeren() }
        let raster = Raster(client: APIClient(baseURL: URL(string: "http://127.0.0.1:\(stumm.port)")!, token: "t"), kind: "series")
        let laden = Task { await raster.neu() }
        try await Task.sleep(for: .milliseconds(300))
        laden.cancel()
        await laden.value
        XCTAssertNil(raster.error)
        XCTAssertFalse(raster.laedt)
        XCTAssertFalse(raster.geladen, "beim nächsten Mal lädt es von vorn")
        XCTAssertFalse(Session.text(CancellationError()).contains("Cancellation"))
        XCTAssertEqual(Session.text(URLError(.cancelled)), Session.text(BobcineError.unreachable(URLError(.timedOut))))
    }

    /// Der Server hat zu Hause eine neue Adresse bekommen, und jemand tippt
    /// sie ein: Die App geht dorthin — und nicht zum Eintrag mit der alten,
    /// unter der niemand mehr antwortet. Das Token bekommt die neue erst
    /// nach einer Anmeldung: Eine Kennung kann jeder nennen.
    @MainActor func testNeueAdresseZuHause() async throws {
        let neu = try MiniServer(.gesund), alt = try MiniServer.freierPort()
        defer { neu.aufhoeren() }
        let defaults = try XCTUnwrap(UserDefaults(suiteName: "neue-adresse-\(UUID().uuidString)"))
        let fach = SpeicherGeheimfach()
        let store = TokenStore(fach: fach, defaults: defaults)
        store.speichern(ServerEintrag(id: "alt", name: "Zuhause", adresse: URL(string: "http://127.0.0.1:\(alt)")!, kennung: "k-1"))
        fach.schreiben("TOK", konto: TokenStore.konto("alt"))
        let s = Session(store: store)
        await s.useServer(address: "http://127.0.0.1:\(neu.port)")
        guard case .choosingProfile = s.stage else { return XCTFail("\(s.stage)") }
        let (wo, token) = (await s.client.baseURL, await s.client.token)
        XCTAssertEqual(wo.port, Int(neu.port))
        XCTAssertNil(token)
    }

    /// Aufstieg von 0.1.71: die Ablage, wie jene Fassung sie schrieb. Wer nur
    /// über den Vermittler kommt, bekommt vom neuen Server eine leere Liste —
    /// Server, Zertifikat und Anmeldung bleiben trotzdem.
    func testAufstiegVon0171() throws {
        let defaults = try XCTUnwrap(UserDefaults(suiteName: "aufstieg-\(UUID().uuidString)"))
        let z = String(repeating: "c", count: 64)
        defaults.set(Data(#"""
        [{"id":"v","name":"Ferien","adresse":"https:\/\/vermittler.example:8443","fingerabdruck":"\#(z)","selbstBenannt":false,"kennung":"k1","heimBeweis":false},
         {"id":"h","name":"Zuhause","adresse":"http:\/\/nas:8097","selbstBenannt":true,"adresseAussen":"https:\/\/kino.example.ch","kennung":"k2","heimBeweis":true}]
        """#.utf8), forKey: TokenStore.schluesselListe)
        let fach = SpeicherGeheimfach()
        fach.schreiben("TOK", konto: TokenStore.konto("v"))
        let store = TokenStore(fach: fach, defaults: defaults)
        XCTAssertEqual(store.server.map(\.id), ["v", "h"])
        XCTAssertEqual(Aussenweg.aussenwege(store.server[1]).map(\.absoluteString), ["https://kino.example.ch"], "bis der Server etwas Neues sagt")
        // Der neue Server beim Anmelden über den Vermittler, dann zu Hause.
        store.aussenVomServer(id: "v", adresse: nil)
        store.aussenListeVomServer(id: "v", adressen: [], leeren: true)
        store.aussenListeVomServer(id: "h", adressen: ["https://kino.example.ch"], leeren: true)
        let danach = TokenStore(fach: fach, defaults: defaults)
        let v = try XCTUnwrap(danach.server.first)
        XCTAssertEqual([v.adresse.absoluteString, v.fingerabdruck, danach.token(fuer: "v")], ["https://vermittler.example:8443", z, "TOK"])
        XCTAssertTrue(Aussenweg.aussenwege(v).isEmpty)
        let h = danach.server[1]
        XCTAssertEqual(Aussenweg.aussenwege(h).map(\.absoluteString), ["https://kino.example.ch"], "der Reverse-Proxy bleibt")
        XCTAssertTrue(h.heimBeweis && h.selbstBenannt)
    }
}

/// Eine eingetippte Adresse und der Link „Neues Gerät".
final class AdresssucheTests: XCTestCase {
    private func k(_ s: String) -> [String] { Adresssuche.kandidaten(s).map(\.absoluteString) }

    func testKandidaten() {
        XCTAssertEqual(k("192.168.1.20"), ["http://192.168.1.20:8097", "https://192.168.1.20:8097"])
        XCTAssertEqual(k("nas.local:9000"), ["http://nas.local:9000", "https://nas.local:9000"])
        XCTAssertEqual(k("Name.Example"), ["https://name.example:8097", "https://name.example", "http://name.example:8097"])
        XCTAssertEqual(k("name.example:8097"), ["https://name.example:8097", "http://name.example:8097"])
        XCTAssertEqual(k("https://name.example/web/"), ["https://name.example", "https://name.example:8097", "http://name.example:8097"])
        XCTAssertEqual(k("http://name.example").first, "http://name.example:8097")
        for schlecht in ["", "  ", "ftp://x", "https://a@b.example", "http://"] { XCTAssertEqual(k(schlecht), [], schlecht) }
    }

    /// Über http nur, wo der Server uns als „zu Hause" sieht.
    func testAnmeldungNieImKlartextDurchsInternet() throws {
        func hallo(_ unterwegs: Bool?) throws -> Hello {
            let u = unterwegs.map { #","unterwegs":\#($0)"# } ?? ""
            return try JSONDecoder.bobcine.decode(Hello.self, from: Data(#"{"version":"1","setUp":true,"ffmpeg":true,"uptimeMs":1\#(u)}"#.utf8))
        }
        let name = URL(string: "http://name.example:8097")!
        XCTAssertFalse(Adresssuche.erlaubt(name, try hallo(true)))
        XCTAssertTrue(Adresssuche.erlaubt(name, try hallo(false)), "eigener Name im Heimnetz")
        XCTAssertTrue(Adresssuche.erlaubt(URL(string: "http://100.100.1.1:8097")!, try hallo(true)), "VPN")
        XCTAssertTrue(Adresssuche.erlaubt(URL(string: "https://name.example")!, try hallo(true)))
    }

    /// Die erste Adresse schweigt, die zweite antwortet.
    func testFindetDenRichtigenPort() async throws {
        let stumm = try MiniServer(.stumm), gut = try MiniServer(.gesund)
        defer { stumm.aufhoeren(); gut.aufhoeren() }
        let client = APIClient(baseURL: URL(string: "http://127.0.0.1:1")!)
        let fund = try await Adresssuche.suchen(client, [URL(string: "http://127.0.0.1:\(stumm.port)")!,
                                                         URL(string: "http://127.0.0.1:\(gut.port)")!])
        XCTAssertEqual(fund.adresse.port, Int(gut.port))
    }

    func testLink() throws {
        let z = String(repeating: "ab", count: 32)
        let gut = try XCTUnwrap(Verbindungslink(URL(string: "bobcine://verbinden?adresse=https%3A%2F%2Fname.example%3A8097&zertifikat=\(z)&kennung=0123456789abcdef01234567")!))
        XCTAssertEqual(gut.adresse.absoluteString, "https://name.example:8097")
        XCTAssertEqual(gut.zertifikat, z)
        XCTAssertEqual(gut.adresseKurz, "name.example:8097")
        for schlecht in ["bobcine://verbinden?adresse=http%3A%2F%2Fname.example", "bobcine://verbinden?adresse=https%3A%2F%2Fa@b.example",
                         "bobcine://verbinden?adresse=https%3A%2F%2Fname.example&zertifikat=abc", "bobcine://einladung/ABC",
                         "https://verbinden?adresse=https%3A%2F%2Fname.example", "bobcine://verbinden"] {
            XCTAssertNil(Verbindungslink(URL(string: schlecht)!), schlecht)
        }
    }

    /// Der Link mit Einladung, und die ganze Nachricht, in der er steckt.
    func testEinladungAusEinerNachricht() throws {
        let z = String(repeating: "ab", count: 32), code = "AB12CD34EF56GH78"
        let roh = "bobcine://verbinden?adresse=https%3A%2F%2Fname.example%3A8097&einladung=\(code)&kennung=0123456789abcdef01234567&zertifikat=\(z)"
        let gut = try XCTUnwrap(Verbindungslink(URL(string: roh)!))
        XCTAssertEqual(gut.einladung, code)
        XCTAssertEqual(gut.zertifikat, z)
        for (name, text) in [
            ("ganze Nachricht", "Du bist zu Bobcine eingeladen.\n\n1. Installiere …\n2. … „Einladung einfügen“.\n\n\(roh)\n\nDie Einladung gilt 7 Tage und nur einmal."),
            ("Kopf des Messengers", "[02.01.27, 14:05] Alex: \(roh)"), ("Zeilen zu Leerzeichen", "eingeladen. \(roh) Die Einladung gilt"),
            ("Satzzeichen danach", "Hier: \(roh)."), ("in Anführungszeichen", "„\(roh)“"), ("in Klammern", "<\(roh)>"), ("fett", "*\(roh)*"),
            ("gross geschrieben", roh.replacingOccurrences(of: "bobcine://verbinden", with: "Bobcine://Verbinden")),
            ("zwei Einladungen: die neuere", roh.replacingOccurrences(of: "AB12", with: "ALT1") + "\n" + roh),
            ("eine kaputte danach", roh + "\nbobcine://verbinden?adresse=http%3A%2F%2Fb.example"),
        ] { XCTAssertEqual(Verbindungslink(nachricht: text), gut, name) }
        for (name, text) in [
            ("leer", ""), ("kein Link", "Kommst du heute?"), ("abgeschnitten", String(roh.dropLast(7))),
            ("http", roh.replacingOccurrences(of: "https%3A", with: "http%3A")), ("mit Benutzer", roh.replacingOccurrences(of: "name.example", with: "x%40name.example")),
            ("mit Pfad", roh.replacingOccurrences(of: "%3A8097", with: "%3A8097%2Fx")), ("doppeltes Feld", roh + "&adresse=https%3A%2F%2Fboese.example"),
            ("Code mit Zeichen", roh.replacingOccurrences(of: "AB12CD34", with: "AB%2F..%2F")), ("zu lang", String(repeating: "x", count: 20_001) + roh),
            ("Browserlink ohne Verschlüsselung", "http://name.example/?einladung=\(code)"),
        ] { XCTAssertNil(Verbindungslink(nachricht: text), name) }
        let browser = try XCTUnwrap(Verbindungslink(nachricht: "Schau: https://name.example/?einladung=\(code) bis bald"))
        XCTAssertEqual(browser.adresse.absoluteString, "https://name.example")
        XCTAssertEqual(browser.einladung, code)
        XCTAssertNil(browser.zertifikat)
        XCTAssertTrue(Verbindungslink.angefangen(String(roh.dropLast(7))))
        XCTAssertFalse(Verbindungslink.angefangen("hallo"))
    }
}
