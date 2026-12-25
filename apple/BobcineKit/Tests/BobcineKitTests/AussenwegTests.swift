// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
@testable import BobcineKit

// Zwei Wege zum selben Server (Aussenweg): zu Hause zuerst, sonst die
// eigene Adresse von aussen — das Token erst nach geprüfter Kennung, der
// Fingerabdruck nie dort.

/// Antwortet je nach Rechner: „zu Hause" nicht erreichbar oder mit
/// Antwort, „von aussen" mit einer Kennung. Merkt sich jede Anfrage.
final class Weiche: URLProtocol {
    struct Regel: Sendable {
        var heimDa = false
        var heimKennung = "k-echt"
        var aussenKennung = "k-echt"
        /// So lange lässt sich die Adresse von aussen Zeit — für Anfragen,
        /// die unterdessen gleichzeitig laufen.
        var aussenVerzoegerung: TimeInterval = 0
        /// Kennt der Server von aussen das Token („GEHEIM")? Ein Fälscher
        /// kennt nur die öffentliche Kennung.
        var aussenKenntToken = true
        /// false: ein alter Server ohne /hello/beweis (404).
        var aussenBeweis = true
        /// Rechnet den Beweis für diese Adresse statt für die genannte —
        /// wie der echte Server, dem ein Fälscher die Frage weiterreicht.
        var aussenBeweisFuer: String?
    }

    private static let lock = NSLock()
    nonisolated(unsafe) private static var regel = Regel()
    nonisolated(unsafe) private static var anfragen: [URLRequest] = []

    static func setzen(_ r: Regel) {
        lock.lock(); defer { lock.unlock() }
        regel = r
        anfragen = []
    }

    static var alle: [URLRequest] {
        lock.lock(); defer { lock.unlock() }
        return anfragen
    }

    static func client(basis: String = "http://nas:8097", token: String? = "GEHEIM") -> APIClient {
        let aufbau = URLSessionConfiguration.ephemeral
        aufbau.protocolClasses = [Weiche.self]
        return APIClient(baseURL: URL(string: basis)!, token: token, session: URLSession(configuration: aufbau))
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        Self.lock.lock()
        Self.anfragen.append(request)
        let r = Self.regel
        Self.lock.unlock()
        let host = request.url?.host ?? ""
        let pfad = request.url?.path ?? ""
        let zuHause = host != "kino.example.ch"
        if zuHause && !r.heimDa {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotConnectToHost))
            return
        }
        let kennung = zuHause ? r.heimKennung : r.aussenKennung
        let rumpf: String
        var status = 200
        switch pfad {
        case "/api/v1/hello":
            rumpf = #"{"server":"Lumen","produkt":"Bobcine","version":"1","setUp":true,"ffmpeg":true,"uptimeMs":1,"kennung":"\#(kennung)","adresseAussen":"https://kino.example.ch"}"#
        case "/api/v1/hello/beweis" where zuHause || r.aussenBeweis:
            rumpf = Self.beweis(request, kenntToken: zuHause || r.aussenKenntToken, kennung: kennung,
                                adresseStatt: zuHause ? nil : r.aussenBeweisFuer)
        case "/api/v1/hello/beweis":
            status = 404
            rumpf = "404 page not found"
        default:
            rumpf = "{}"
        }
        let http = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: "HTTP/1.1",
                                   headerFields: ["Content-Type": "application/json"])!
        let antwort = Antwort(protokoll: self, http: http, rumpf: Data(rumpf.utf8))
        if !zuHause, r.aussenVerzoegerung > 0 {
            DispatchQueue.global().asyncAfter(deadline: .now() + r.aussenVerzoegerung) { antwort.schicken() }
        } else {
            antwort.schicken()
        }
    }

    override func stopLoading() {}

    /// POST /hello/beweis wie der Server (hallo_beweis.go).
    private static func beweis(_ request: URLRequest, kenntToken: Bool, kennung: String,
                               adresseStatt: String?) -> String {
        var daten = request.httpBody ?? Data()
        if daten.isEmpty, let strom = request.httpBodyStream {
            strom.open()
            defer { strom.close() }
            var puffer = [UInt8](repeating: 0, count: 4096)
            while strom.hasBytesAvailable {
                let n = strom.read(&puffer, maxLength: puffer.count)
                if n <= 0 { break }
                daten.append(puffer, count: n)
            }
        }
        struct Frage: Decodable { let nonce: String, geraet: String, adresse: String }
        guard let f = try? JSONDecoder().decode(Frage.self, from: daten) else { return "{}" }
        let schluessel = Aussenweg.beweisSchluessel(kenntToken ? "GEHEIM" : "geraten")
        let passt = kenntToken && f.geraet == Aussenweg.beweisGeraet(schluessel)
        let b = Aussenweg.beweisRechnen(passt ? schluessel : Data(count: 32), nonce: f.nonce,
                                        kennung: kennung, adresse: adresseStatt ?? f.adresse)
        return #"{"beweis":"\#(b)"}"#
    }

    /// Eine Antwort, die auch etwas später gehen darf.
    private final class Antwort: @unchecked Sendable {
        let protokoll: Weiche
        let http: HTTPURLResponse
        let rumpf: Data

        init(protokoll: Weiche, http: HTTPURLResponse, rumpf: Data) {
            self.protokoll = protokoll
            self.http = http
            self.rumpf = rumpf
        }

        func schicken() {
            protokoll.client?.urlProtocol(protokoll, didReceive: http, cacheStoragePolicy: .notAllowed)
            protokoll.client?.urlProtocol(protokoll, didLoad: rumpf)
            protokoll.client?.urlProtocolDidFinishLoading(protokoll)
        }
    }
}

final class AussenwegTests: XCTestCase {

    private func url(_ text: String) -> URL { URL(string: text)! }

    private var eintrag: ServerEintrag {
        ServerEintrag(name: "NAS", adresse: url("http://nas:8097"),
                      adresseAussen: url("https://kino.example.ch"), kennung: "k-echt")
    }

    // MARK: - Was der Server nennt

    func testSaubern() {
        XCTAssertEqual(Aussenweg.saubern(" https://Kino.example.ch/ "), url("https://kino.example.ch"))
        XCTAssertEqual(Aussenweg.saubern("https://kino.example.ch:8443"), url("https://kino.example.ch:8443"))
        XCTAssertEqual(Aussenweg.saubern("http://kino.example.ch"), url("http://kino.example.ch"),
                       "http nur, weil der Server es genannt hat")
        XCTAssertNil(Aussenweg.saubern("https://kino.example.ch/pfad"))
        XCTAssertNil(Aussenweg.saubern("https://a@kino.example.ch"))
        XCTAssertNil(Aussenweg.saubern("ftp://kino.example.ch"))
        XCTAssertNil(Aussenweg.saubern("javascript:alert(1)"))
        XCTAssertNil(Aussenweg.saubern(""))
        XCTAssertNil(Aussenweg.saubern(nil))
    }

    func testNurMitKennungUndAndererAdresse() {
        var e = eintrag
        XCTAssertEqual(Aussenweg.fuer(e), url("https://kino.example.ch"))
        e.kennung = nil
        XCTAssertNil(Aussenweg.fuer(e), "ohne Kennung lässt sich dort nichts prüfen")
        e.kennung = "k"
        e.adresseAussen = url("http://nas:8097")
        XCTAssertNil(Aussenweg.fuer(e), "dieselbe Adresse ist kein zweiter Weg")
        XCTAssertNil(Aussenweg.fuer(ServerEintrag(name: "alt", adresse: url("http://alt:8097"))),
                     "ein älterer Server: wie bisher")
    }

    // MARK: - Liste

    func testListeMerktBeidesUndLiestAlteListen() throws {
        let suite = "bobcine.test." + UUID().uuidString
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        // Eine Liste aus einer Fassung ohne die neuen Felder.
        let alt = #"[{"id":"s1","name":"NAS","adresse":"http:\/\/nas:8097","selbstBenannt":false}]"#
        defaults.set(Data(alt.utf8), forKey: TokenStore.schluesselListe)
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        let vorher = try XCTUnwrap(store.server.first)
        XCTAssertNil(vorher.adresseAussen)
        XCTAssertNil(vorher.kennung)

        XCTAssertTrue(store.aussenVomServer(id: "s1", adresse: "https://kino.example.ch/"))
        XCTAssertFalse(store.aussenVomServer(id: "s1", adresse: "https://kino.example.ch"), "unverändert")
        XCTAssertTrue(store.kennungVomServer(id: "s1", kennung: "k1"))
        XCTAssertFalse(store.kennungVomServer(id: "s1", kennung: nil), "leer ändert nichts")

        let wieder = try XCTUnwrap(TokenStore(fach: SpeicherGeheimfach(), defaults: defaults).server.first)
        XCTAssertEqual(wieder.adresseAussen, url("https://kino.example.ch"))
        XCTAssertEqual(wieder.adresseAussenKurz, "kino.example.ch")
        XCTAssertEqual(wieder.kennung, "k1")

        XCTAssertTrue(store.aussenVomServer(id: "s1", adresse: nil), "der Besitzer hat sie entfernt")
        XCTAssertNil(store.server.first?.adresseAussen)
    }

    func testHelloLiestDieNeuenFelder() throws {
        let mit = #"{"server":"Lumen","version":"1","setUp":true,"ffmpeg":true,"uptimeMs":1,"adresseAussen":"https://kino.example.ch","kennung":"k1","unterwegs":false}"#
        let h = try JSONDecoder.bobcine.decode(Hello.self, from: Data(mit.utf8))
        XCTAssertEqual(h.adresseAussen, "https://kino.example.ch")
        XCTAssertEqual(h.kennung, "k1")
        let ohne = #"{"server":"Lumen","version":"1","setUp":true,"ffmpeg":true,"uptimeMs":1}"#
        let alt = try JSONDecoder.bobcine.decode(Hello.self, from: Data(ohne.utf8))
        XCTAssertNil(alt.adresseAussen)
        XCTAssertNil(alt.kennung)
        let anmeldung = #"{"token":"T","account":{"id":"a","name":"Jo","avatar":"av-a","isOwner":false,"isKid":false,"lockKind":"pin","disabled":false,"createdAt":"2026-10-23T13:35:52+02:00"},"adresseAussen":"https://kino.example.ch"}"#
        XCTAssertEqual(try JSONDecoder.bobcine.decode(SignIn.self, from: Data(anmeldung.utf8)).adresseAussen,
                       "https://kino.example.ch")
    }

    // MARK: - Den Weg wählen

    func testHelloGehtOhneToken() async throws {
        Weiche.setzen(.init(heimDa: true))
        _ = try await Weiche.client().hello()
        XCTAssertNil(Weiche.alle.last?.value(forHTTPHeaderField: "Authorization"))
    }

    func testZuHauseBleibtZuHause() async throws {
        Weiche.setzen(.init(heimDa: true))
        let client = Weiche.client()
        let weg = try await Aussenweg.waehlen(client, eintrag)
        XCTAssertFalse(weg.aussen)
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("http://nas:8097"))
        XCTAssertFalse(Weiche.alle.contains { $0.url?.host == "kino.example.ch" })
    }

    func testOhneHeimnetzVonAussen() async throws {
        Weiche.setzen(.init(heimDa: false))
        let client = Weiche.client()
        let weg = try await Aussenweg.waehlen(client, eintrag)
        XCTAssertTrue(weg.aussen)
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("https://kino.example.ch"), "Bilder, Film und Downloads bauen ihre Adressen hiervon")
        XCTAssertFalse(Vertrauen.festgenagelt(url("https://kino.example.ch/api/v1/hello")),
                       "von aussen gilt die gewöhnliche Prüfung")
        let dort = Weiche.alle.filter { $0.url?.host == "kino.example.ch" }
        XCTAssertFalse(dort.isEmpty)
        XCTAssertTrue(dort.allSatisfy { $0.value(forHTTPHeaderField: "Authorization") == nil },
                      "das Token geht erst nach der Prüfung hin")
        XCTAssertEqual(dort.map { $0.url?.path ?? "" }, ["/api/v1/hello", "/api/v1/hello/beweis"],
                       "erst die Kennung, dann der Beweis")
    }

    func testAndererServerBekommtNichts() async {
        Weiche.setzen(.init(heimDa: false, aussenKennung: "k-fremd"))
        let client = Weiche.client()
        do {
            _ = try await Aussenweg.waehlen(client, eintrag)
            XCTFail("darf nicht durchgehen")
        } catch BobcineError.andererServer {
            // so soll es sein
        } catch {
            XCTFail("falscher Fehler: \(error)")
        }
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("http://nas:8097"), "zurück auf die Adresse zu Hause")
        XCTAssertFalse(Weiche.alle.contains { $0.value(forHTTPHeaderField: "Authorization") != nil })
        XCTAssertNotNil(BobcineError.andererServer.errorDescription)
    }

    /// Derselbe Testwert wie in server/internal/api/hallo_beweis_test.go,
    /// Aussenweg.kt und aussenweg.go: Alle rechnen den Beweis gleich.
    func testBeweisTestwert() {
        let k = Aussenweg.beweisSchluessel("TOK")
        XCTAssertEqual(Aussenweg.beweisGeraet(k), "07d76087f29916ff")
        XCTAssertEqual(Aussenweg.beweisRechnen(k, nonce: String(repeating: "A", count: 43),
                                               kennung: "0123456789abcdef01234567",
                                               adresse: "https://kino.example.ch"),
                       "MuE31DfpEZxTLDw5fr6a5dmJr1yrU2rNTLcT23wkQZ0")
        XCTAssertEqual(Aussenweg.beweisAdresse(url("https://kino.example.ch")), "https://kino.example.ch")
        XCTAssertTrue(Aussenweg.gleich("abc", "abc"))
        XCTAssertFalse(Aussenweg.gleich("abc", "abd"))
        XCTAssertFalse(Aussenweg.gleich("abc", "ab"))
    }

    /// Der Kern: Ein Fälscher mit der richtigen (öffentlichen) Kennung, der
    /// das Token nicht kennt, bekommt es nicht.
    func testFaelscherMitRichtigerKennungBekommtKeinToken() async {
        Weiche.setzen(.init(heimDa: false, aussenKenntToken: false))
        let client = Weiche.client()
        do {
            _ = try await Aussenweg.waehlen(client, eintrag)
            XCTFail("darf nicht durchgehen")
        } catch BobcineError.andererServer {
            // so soll es sein
        } catch {
            XCTFail("falscher Fehler: \(error)")
        }
        XCTAssertTrue(Weiche.alle.contains { $0.url?.path == "/api/v1/hello/beweis" }, "Beweis verlangt")
        XCTAssertFalse(Weiche.alle.contains { $0.value(forHTTPHeaderField: "Authorization") != nil },
                       "kein Token an den Fälscher")
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("http://nas:8097"))
    }

    /// Reicht ein Fälscher die Frage an den echten Server weiter, rechnet der
    /// den Beweis für seine eigene Adresse — passt nicht.
    func testWeitergereichterBeweisZaehltNicht() async {
        Weiche.setzen(.init(heimDa: false, aussenBeweisFuer: "https://echt.example.ch"))
        let client = Weiche.client()
        do {
            _ = try await Aussenweg.waehlen(client, eintrag)
            XCTFail("darf nicht durchgehen")
        } catch BobcineError.andererServer {
            // so soll es sein
        } catch {
            XCTFail("falscher Fehler: \(error)")
        }
        XCTAssertFalse(Weiche.alle.contains { $0.value(forHTTPHeaderField: "Authorization") != nil })
    }

    /// Ein Server ohne Beweis: Die Kennung allein genügt nicht.
    func testAlterServerOhneBeweisBekommtKeinToken() async {
        Weiche.setzen(.init(heimDa: false, aussenBeweis: false))
        let client = Weiche.client()
        do {
            _ = try await Aussenweg.waehlen(client, eintrag)
            XCTFail("darf nicht durchgehen")
        } catch BobcineError.serverZuAlt {
            // so soll es sein
        } catch {
            XCTFail("falscher Fehler: \(error)")
        }
        XCTAssertFalse(Weiche.alle.contains { $0.value(forHTTPHeaderField: "Authorization") != nil })
        XCTAssertNotNil(BobcineError.serverZuAlt.errorDescription)
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("http://nas:8097"))
    }

    /// Nicht angemeldet: kein Beweis möglich, also nie nach aussen (PIN und
    /// Passwort gingen sonst ungeprüft dorthin).
    func testOhneTokenNieNachAussen() async {
        Weiche.setzen(.init(heimDa: false))
        let client = Weiche.client(token: nil)
        _ = try? await Aussenweg.waehlen(client, eintrag)
        XCTAssertFalse(Weiche.alle.contains { $0.url?.host == "kino.example.ch" })
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("http://nas:8097"))
    }

    func testGleichzeitigeAnfrageGehtNieMitTokenNachAussenVorDerPruefung() async throws {
        // Während die Adresse von aussen noch geprüft wird, lädt die App
        // weiter (Bilder, Listen). Keine dieser Anfragen darf mit dem
        // Token dort landen — hier antwortet ein fremder Server.
        Weiche.setzen(.init(heimDa: false, aussenKennung: "k-fremd", aussenVerzoegerung: 0.6))
        let client = Weiche.client()
        let e = eintrag
        let wahl = Task { try await Aussenweg.waehlen(client, e) }
        try await Task.sleep(for: .milliseconds(250))
        _ = try? await client.me()
        _ = try? await wahl.value
        let mitToken = Weiche.alle.filter {
            $0.url?.host == "kino.example.ch" && $0.value(forHTTPHeaderField: "Authorization") != nil
        }
        XCTAssertTrue(mitToken.isEmpty, "das Token ging an eine ungeprüfte Adresse")
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("http://nas:8097"))
    }

    func testVerspaeteteWahlLaesstDenNeuenServerStehen() async throws {
        // Die Person wechselt den Server, während die Wahl für den alten
        // noch läuft: Der Client bleibt beim neuen.
        Weiche.setzen(.init(heimDa: false, aussenVerzoegerung: 0.6))
        let client = Weiche.client()
        let e = eintrag
        let wahl = Task { try await Aussenweg.waehlen(client, e) }
        try await Task.sleep(for: .milliseconds(250))
        await client.setBaseURL(url("http://anderer:8097"))
        do {
            _ = try await wahl.value
            XCTFail("eine verspätete Wahl darf nichts umstellen")
        } catch is CancellationError {
            // so soll es sein
        }
        let basis = await client.baseURL
        XCTAssertEqual(basis, url("http://anderer:8097"))
    }

    func testWegStellenNurFuerDenselbenServer() async {
        let client = Weiche.client()
        await client.setMedienSchluessel("S")
        let umgestellt = await client.wegStellen(url("https://kino.example.ch"), abdruck: nil,
                                                 falls: [url("http://nas:8097"), url("https://kino.example.ch")])
        XCTAssertTrue(umgestellt)
        let schluessel = await client.medienSchluessel
        XCTAssertEqual(schluessel, "S", "derselbe Server: der Schlüssel gilt weiter")
        let fremd = await client.wegStellen(url("http://nas:8097"), abdruck: nil, falls: [url("http://x:1")])
        XCTAssertFalse(fremd)
    }

    func testBildDerAnderenAdresseLaedtUeberDieJetzige() async throws {
        // Nach einem Netzwechsel: ein Poster, gebaut für die Adresse zu
        // Hause, lädt über die Adresse von aussen.
        let client = Weiche.client(basis: "https://kino.example.ch")
        let alt = url("http://nas:8097/api/v1/art/i1/poster?key=K&w=300")
        let neu = await client.nachFehlschlag(alt)
        XCTAssertEqual(neu, url("https://kino.example.ch/api/v1/art/i1/poster?key=K&w=300"))
        XCTAssertNil(APIClient.ueberJetzigeAdresse(
            URLComponents(string: "https://kino.example.ch/api/v1/art/i1/poster?key=K")!,
            basis: url("https://kino.example.ch")), "schon die jetzige")
    }

    func testAlterServerWieBisher() async throws {
        Weiche.setzen(.init(heimDa: true))
        let client = Weiche.client()
        let weg = try await Aussenweg.waehlen(client, ServerEintrag(name: "NAS", adresse: url("http://nas:8097")))
        XCTAssertFalse(weg.aussen)
        XCTAssertNotEqual(Weiche.alle.first?.timeoutInterval, Aussenweg.halloFrist,
                          "ohne zweiten Weg die gewohnte Frist")
    }
}

// MARK: - Die Sitzung: ein anderer Server unter der Adresse zu Hause

@MainActor
final class AussenwegSitzungTests: XCTestCase {

    override func tearDown() {
        URLProtocol.unregisterClass(Weiche.self)
        super.tearDown()
    }

    /// Unter der Adresse zu Hause meldet sich ein anderer Bobcine-Server
    /// (ein fremdes WLAN mit derselben Adresse): Er bekommt das Token nicht,
    /// und die gemerkte Kennung bleibt.
    func testAndererServerZuHauseBekommtKeinToken() async throws {
        Weiche.setzen(.init(heimDa: true, heimKennung: "k-fremd", aussenKennung: "k-fremd"))
        // Die Sitzung lädt über URLSession.shared — dort hört die Weiche
        // nur, wenn sie angemeldet ist.
        URLProtocol.registerClass(Weiche.self)
        let defaults = try XCTUnwrap(UserDefaults(suiteName: "bobcine.test.\(UUID().uuidString)"))
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        let eintrag = ServerEintrag(id: "s1", name: "NAS", adresse: URL(string: "http://nas:8097")!,
                                    adresseAussen: URL(string: "https://kino.example.ch")!, kennung: "k-echt")
        store.speichern(eintrag)
        store.setzeToken("GEHEIM", fuer: "s1")
        let session = Session(store: store)

        await session.serverWaehlen(eintrag)

        let mitToken = Weiche.alle.filter { $0.value(forHTTPHeaderField: "Authorization") != nil }
        XCTAssertTrue(mitToken.isEmpty, "das Token ging an einen anderen Server: \(mitToken.compactMap(\.url))")
        XCTAssertEqual(store.server.first?.kennung, "k-echt", "die Kennung des eigenen Servers bleibt")
        let token = await session.client.token
        XCTAssertNil(token)
        XCTAssertEqual(store.token(fuer: "s1"), "GEHEIM", "das Token bleibt für den eigenen Server")
    }
}
