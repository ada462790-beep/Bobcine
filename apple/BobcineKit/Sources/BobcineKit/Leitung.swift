// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation
#if canImport(Darwin)
import Network
import os
import Security
#endif

/// Der Weg zu einem Server mit selbst ausgestelltem Zertifikat unter einer
/// öffentlichen Adresse („https://name.synology.me:8097").
///
/// iOS, tvOS und macOS (App Transport Security) lehnen dort jedes Zertifikat
/// ab, das keine öffentliche Stelle ausgestellt hat — auch wenn die App es
/// genau kennt und dem System sagt, dass es gilt (-1200, „-9802"; gemessen
/// auf macOS 26, iOS 26 und tvOS 26). Nur unter lokalen Namen zählt das Wort
/// der App. Eine Ausnahme im Info.plist gäbe es nur für alle Adressen der
/// Welt zugleich; damit ginge auch http wieder überallhin.
///
/// Darum ruft die URLSession in genau diesem Fall einen lokalen Namen
/// („https://bobcine-1f2e…:8097") über einen Vermittler in der App selbst
/// (SOCKS 5, RFC 1928/1929), und der verbindet mit dem Server:
///
///  - Verschlüsselt wird von der URLSession bis zum Server, mit genau dem
///    festgenagelten Zertifikat (`Vertrauen`, `ZertifikatAuge`). Der
///    Vermittler sieht nur Verschlüsseltes und kennt keinen Schlüssel; ein
///    Token geht wie überall erst nach dem Beweis (`Aussenweg`).
///  - Er lauscht nur auf 127.0.0.1, auf einem zufälligen Port, und verlangt
///    ein Geheimnis, das bei jedem Start der App neu gewürfelt wird. Andere
///    Programme auf dem Gerät und Seiten im Browser bekommen kein Byte.
///  - Er verbindet nur mit Servern, die die App ihm genannt hat.
///  - Geht er nicht auf, geht die Anfrage den gewöhnlichen Weg und scheitert
///    dort am System — nie ungeprüft, nie ohne Verschlüsselung.
public enum Leitung {

    /// Braucht ein festgenageltes Zertifikat unter dieser Adresse die Leitung?
    /// Nur, wenn sie ins Internet führt: Private Adressen, `.local` und blosse
    /// Gerätenamen nimmt App Transport Security aus (NSAllowsLocalNetworking).
    static func noetig(_ url: URL) -> Bool {
        guard let schema = url.scheme?.lowercased(), schema == "https" || schema == "wss",
              let host = url.host?.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "[].")) else { return false }
        if host.contains(":") {
            return !["fc", "fd", "fe8", "fe9", "fea", "feb"].contains { host.hasPrefix($0) } && host != "::1"
        }
        if !host.contains(".") || host.hasSuffix(".local") || host.hasPrefix("127.") || host.hasPrefix("169.254.") { return false }
        return host.hasSuffix(".ts.net") || !Aussenweg.privat(host)
    }

    /// „host:port", klein geschrieben — wie `Vertrauen.schluessel`.
    static func ursprung(_ url: URL) -> String? {
        guard let host = url.host?.lowercased(), !host.isEmpty else { return nil }
        return host + ":" + String(url.port ?? 443)
    }

    /// Wie eine Anfrage durch die Leitung geht.
    struct Weg: Sendable {
        /// Dieselbe Adresse unter dem lokalen Namen.
        let url: URL
        /// Der echte Name mit Port, für den Kopf „Host": Daraus lernt der
        /// Server, welche seiner Adressen von unterwegs funktioniert.
        let host: String
        /// Steigt, wenn der Vermittler neu aufgehen musste: Sitzungen von
        /// vorher finden ihn nicht mehr.
        let generation: Int
        #if canImport(Darwin)
        let vermittler: ProxyConfiguration
        #endif

        func einstellen(_ aufbau: URLSessionConfiguration) {
            #if canImport(Darwin)
            aufbau.proxyConfigurations = [vermittler]
            #endif
        }

        func anfrage(_ roh: URLRequest) -> URLRequest {
            var a = roh
            a.url = url
            a.setValue(host, forHTTPHeaderField: "Host")
            return a
        }
    }

    /// Der Weg durch die Leitung, ohne zu fragen, ob er nötig ist. nil: Sie
    /// geht nicht auf.
    static func durch(_ url: URL) async -> Weg? {
        #if canImport(Darwin)
        guard let host = url.host, let u = ursprung(url), let offen = await Vermittler.shared.offen(fuer: u),
              var teile = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return nil }
        teile.host = offen.name
        teile.port = url.port ?? 443
        guard let neu = teile.url else { return nil }
        let echt = host.contains(":") ? "[\(host)]" : host
        return Weg(url: neu, host: url.port.map { "\(echt):\($0)" } ?? echt, generation: offen.generation, vermittler: offen.proxy)
        #else
        return nil
        #endif
    }

    /// Der Weg durch die Leitung, wenn diese Adresse ihn braucht.
    static func weg(_ url: URL?) async -> Weg? {
        guard let url, noetig(url), Vertrauen.festgenagelt(url) else { return nil }
        return await durch(url)
    }

    /// Zu welchem Server ein lokaler Name führt.
    static func ziel(name: String) -> (host: String, port: Int)? {
        #if canImport(Darwin)
        guard let u = Vermittler.shared.ursprung(name: name), let i = u.lastIndex(of: ":"), let p = Int(u[u.index(after: i)...])
        else { return nil }
        return (String(u[..<i]), p)
        #else
        return nil
        #endif
    }

    /// Die echte Adresse zu einer unter dem lokalen Namen; jede andere bleibt.
    static func echt(_ url: URL) -> URL {
        guard let name = url.host, let z = ziel(name: name), var t = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return url }
        t.host = z.host.contains(":") ? "[\(z.host)]" : z.host
        return t.url ?? url
    }

    /// Was wirklich los war, wenn eine Anfrage durch die Leitung scheitert:
    /// Die URLSession sieht nur, dass der Vermittler ablehnt.
    static func fehler(_ error: any Error, _ url: URL?) -> any Error {
        #if canImport(Darwin)
        guard let name = url?.host, !APIClient.istAbbruch(error), let grund = Vermittler.shared.grund(name: name) else { return error }
        return URLError(grund)
        #else
        return error
        #endif
    }

    // MARK: - Sitzungen

    /// Wofür eine Sitzung durch die Leitung da ist. Die Probe („ist der
    /// Server noch da?") hat eine eigene: Hinter hängenden Anfragen stünde
    /// sie sonst selbst an.
    enum Art: Hashable { case anfragen, bilder, probe }

    private final class Sitzungen: @unchecked Sendable {
        let schloss = NSLock()
        var alle: [Art: (generation: Int, sitzung: URLSession)] = [:]
    }
    private static let sitzungen = Sitzungen()

    static func sitzung(_ art: Art, _ weg: Weg) -> URLSession {
        sitzungen.schloss.withLock {
            if let da = sitzungen.alle[art] {
                if da.generation == weg.generation { return da.sitzung }
                da.sitzung.finishTasksAndInvalidate()
            }
            let aufbau = art == .bilder ? URLSessionConfiguration.default : .ephemeral
            if art == .bilder { aufbau.urlCache = URLCache.shared }
            aufbau.waitsForConnectivity = false
            weg.einstellen(aufbau)
            let neu = Vertrauen.neueSitzung(aufbau)
            sitzungen.alle[art] = (weg.generation, neu)
            return neu
        }
    }

    /// Siehe `APIClient.neueVerbindungen`. Laufendes geht noch zu Ende.
    static func neueVerbindungen() {
        sitzungen.schloss.withLock {
            for art in [Art.anfragen, .probe] { sitzungen.alle.removeValue(forKey: art)?.sitzung.finishTasksAndInvalidate() }
        }
    }

    /// Bilder und Ähnliches: mit dem Zertifikat, das für diese Gegenstelle gilt.
    public static func daten(von url: URL) async throws -> (Data, URLResponse) {
        try await laden(URLRequest(url: url), ueber: Vertrauen.sitzung, .bilder)
    }

    /// Eine Anfrage schicken: über `sitzung`, oder wenn nötig durch die Leitung.
    static func laden(_ roh: URLRequest, ueber sitzung: URLSession, _ art: Art = .anfragen) async throws -> (Data, URLResponse) {
        guard let weg = await weg(roh.url) else { return try await sitzung.data(for: roh) }
        do {
            return try await self.sitzung(art, weg).data(for: weg.anfrage(roh))
        } catch {
            throw fehler(error, weg.url)
        }
    }
}

/// Was beim Verbinden geschieht, mit Zeiten — nur im Testbau, und ohne
/// Adresse. Im ausgelieferten Bau bleibt davon nichts übrig.
enum Spur {
    #if DEBUG && canImport(Darwin)
    private final class Heft: @unchecked Sendable {
        let schloss = NSLock()
        var zeilen: [String] = []
    }
    private static let heft = Heft()
    private static let protokoll = Logger(subsystem: "org.bobcine.app", category: "verbindung")

    /// Was seit dem letzten Mal geschah (für den Dauerlauf).
    static func abholen() -> [String] {
        heft.schloss.withLock {
            defer { heft.zeilen = [] }
            return heft.zeilen
        }
    }
    #endif

    static func sagen(_ text: @autoclosure () -> String) {
        #if DEBUG && canImport(Darwin)
        let t = text()
        protokoll.notice("\(t, privacy: .public)")
        heft.schloss.withLock { if heft.zeilen.count < 5000 { heft.zeilen.append(t) } }
        #endif
    }

    /// Millisekunden seit `beginn`.
    static func ms(_ beginn: Date) -> Int { Int(Date().timeIntervalSince(beginn) * 1000) }
}

#if canImport(Darwin)
/// Der Vermittler in der App (SOCKS 5): eine Tür auf 127.0.0.1, nur für die
/// App selbst.
final class Vermittler: @unchecked Sendable {
    static let shared = Vermittler()

    /// Name und Geheimnis gelten, bis die App endet.
    private static let benutzer = "bobcine"
    private let geheim: [UInt8]

    /// Lauscher und Verbindungen laufen auf dieser einen Warteschlange;
    /// `schloss` schützt, was auch von aussen gelesen wird.
    private let warteschlange = DispatchQueue(label: "org.bobcine.leitung")
    private var lauscher: NWListener?
    private var wartende: [(Bool) -> Void] = []
    private var verbindungen = 0
    /// So viele zugleich; eine URLSession öffnet je Gegenstelle höchstens sechs.
    private static let hoechstens = 64

    private let schloss = NSLock()
    private var port: UInt16?
    private var generation = 0
    private var zuletzt = Date.distantPast
    private var namen: [String: String] = [:]   // lokaler Name → „host:port"
    private var gruende: [String: URLError.Code] = [:]

    struct Offen: Sendable {
        let name: String
        let generation: Int
        let proxy: ProxyConfiguration
    }

    init() {
        var bytes = [UInt8](repeating: 0, count: 32)
        precondition(SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess, "kein Zufall")
        geheim = Array(bytes.map { String(format: "%02x", $0) }.joined().utf8)
    }

    /// Ein Name ohne Punkt ist für App Transport Security lokal. Er hängt nur
    /// an der Adresse, damit Bilder im Zwischenspeicher gültig bleiben.
    static func lokalerName(_ ursprung: String) -> String {
        "bobcine-" + Pinnen.fingerabdruck(Data(ursprung.utf8)).prefix(20)
    }

    func ursprung(name: String) -> String? { schloss.withLock { namen[name.lowercased()] } }

    /// Warum die letzte Verbindung zu diesem Server scheiterte; nil: Sie stand.
    func grund(name: String) -> URLError.Code? { schloss.withLock { gruende[name.lowercased()] } }

    func offen(fuer ursprung: String) async -> Offen? {
        let name = Self.lokalerName(ursprung)
        schloss.withLock { namen[name] = ursprung }
        guard await bereit() else { return nil }
        let (p, g) = schloss.withLock { (port, generation) }
        guard let p, let port = NWEndpoint.Port(rawValue: p) else { return nil }
        var proxy = ProxyConfiguration(socksv5Proxy: .hostPort(host: .ipv4(.loopback), port: port))
        proxy.applyCredential(username: Self.benutzer, password: String(decoding: geheim, as: UTF8.self))
        // Kommt der Vermittler nicht, dann nicht ohne ihn: Der lokale Name
        // führte sonst ins Netz hinaus.
        proxy.allowFailover = false
        return Offen(name: name, generation: g, proxy: proxy)
    }

    /// Geht die Tür? iOS nimmt einer App, die es schlafen legt, den Port weg,
    /// ohne es immer zu sagen — nach einer Pause darum kurz selbst anklopfen.
    private func bereit() async -> Bool {
        let (p, frisch) = schloss.withLock { (port, Date().timeIntervalSince(zuletzt) < 20) }
        if p != nil, frisch { return true }
        let beginn = Date()
        if let p, await Self.anklopfen(p, auf: warteschlange) {
            schloss.withLock { zuletzt = Date() }
            Spur.sagen("Tür: klopft an, offen (\(Spur.ms(beginn)) ms)")
            return true
        }
        let da = await withCheckedContinuation { fertig in
            warteschlange.async { self.oeffnen(statt: p) { fertig.resume(returning: $0) } }
        }
        Spur.sagen("Tür: neu geöffnet \(da) (\(Spur.ms(beginn)) ms)")
        return da
    }

    /// Nimmt auf diesem Port des Geräts noch jemand ab?
    static func anklopfen(_ p: UInt16, auf warteschlange: DispatchQueue) async -> Bool {
        guard let port = NWEndpoint.Port(rawValue: p) else { return false }
        let v = NWConnection(host: .ipv4(.loopback), port: port, using: .tcp)
        return await withCheckedContinuation { fertig in
            warteschlange.async {
                var gesagt = false
                func sagen(_ da: Bool) {
                    guard !gesagt else { return }
                    gesagt = true
                    v.stateUpdateHandler = nil
                    v.cancel()
                    fertig.resume(returning: da)
                }
                v.stateUpdateHandler = { zustand in
                    switch zustand {
                    case .ready: sagen(true)
                    case .failed, .waiting, .cancelled: sagen(false)
                    default: break
                    }
                }
                v.start(queue: warteschlange)
                warteschlange.asyncAfter(deadline: .now() + 1) { sagen(false) }
            }
        }
    }

    #if DEBUG
    var portFuerTests: UInt16? { schloss.withLock { port } }
    var geheimFuerTests: [UInt8] { geheim }

    /// Die Tür zuschlagen, wie es iOS tut, ohne dass der Vermittler es merkt.
    func zuschlagen() {
        warteschlange.sync {
            let alt = lauscher
            lauscher = nil
            alt?.cancel()
        }
        schloss.withLock { zuletzt = .distantPast }
    }
    #endif

    // MARK: - Lauschen (auf der Warteschlange)

    private func oeffnen(statt alt: UInt16?, _ fertig: @escaping (Bool) -> Void) {
        // Unterdessen hat jemand anders sie schon neu geöffnet.
        if let p = schloss.withLock({ port }), p != alt { return fertig(true) }
        wartende.append(fertig)
        guard wartende.count == 1 else { return }
        lauscher?.cancel()
        lauscher = nil
        let aufbau = NWParameters.tcp
        // Nur auf dem Gerät selbst, irgendein freier Port.
        aufbau.requiredLocalEndpoint = .hostPort(host: .ipv4(.loopback), port: .any)
        guard let neu = try? NWListener(using: aufbau) else { return melden(false) }
        neu.newConnectionHandler = { [weak self] v in self?.annehmen(v) }
        neu.stateUpdateHandler = { [weak self, weak neu] zustand in
            guard let self, let neu, self.lauscher === neu else { return }
            switch zustand {
            case .ready:
                guard let p = neu.port?.rawValue else { return }
                self.schloss.withLock {
                    self.port = p
                    self.generation += 1
                    self.zuletzt = Date()
                }
                self.melden(true)
            case .failed, .cancelled:
                self.lauscher = nil
                self.schloss.withLock { self.port = nil }
                neu.cancel()
                self.melden(false)
            default:
                break
            }
        }
        lauscher = neu
        neu.start(queue: warteschlange)
    }

    private func melden(_ da: Bool) {
        let alle = wartende
        wartende = []
        for f in alle { f(da) }
    }

    // MARK: - Eine Verbindung (SOCKS 5)

    private func annehmen(_ v: NWConnection) {
        guard case .hostPort(.ipv4(let wer), _) = v.endpoint, wer.isLoopback, verbindungen < Self.hoechstens else { return v.cancel() }
        verbindungen += 1
        let paar = Paar(v) { [weak self] in self?.verbindungen -= 1 }
        v.stateUpdateHandler = { zustand in
            switch zustand {
            case .failed, .cancelled: paar.ende()
            default: break
            }
        }
        v.start(queue: warteschlange)
        // Wer sich nicht ausweist, hält keinen Platz besetzt.
        warteschlange.asyncAfter(deadline: .now() + 5) { if !paar.ausgewiesen { paar.ende() } }
        gruss(v, paar)
    }

    private func lesen(_ v: NWConnection, _ n: Int, _ paar: Paar, _ weiter: @escaping ([UInt8]) -> Void) {
        v.receive(minimumIncompleteLength: n, maximumLength: n) { daten, _, _, _ in
            guard let daten, daten.count == n else { return paar.ende() }
            weiter([UInt8](daten))
        }
    }

    private func gruss(_ v: NWConnection, _ paar: Paar) {
        lesen(v, 2, paar) { a in
            guard a[0] == 5, a[1] > 0 else { return paar.ende() }
            self.lesen(v, Int(a[1]), paar) { arten in
                // Nur mit Name und Geheimnis (2).
                guard arten.contains(2) else { return paar.absagen([5, 0xFF]) }
                paar.senden([5, 2])
                self.ausweis(v, paar)
            }
        }
    }

    private func ausweis(_ v: NWConnection, _ paar: Paar) {
        lesen(v, 2, paar) { a in
            guard a[0] == 1, a[1] > 0 else { return paar.ende() }
            self.lesen(v, Int(a[1]) + 1, paar) { b in
                guard let n = b.last, n > 0 else { return paar.absagen([1, 1]) }
                self.lesen(v, Int(n), paar) { kennwort in
                    guard Self.gleich(Array(b.dropLast()), Array(Self.benutzer.utf8)), Self.gleich(kennwort, self.geheim) else {
                        return paar.absagen([1, 1])
                    }
                    paar.ausgewiesen = true
                    paar.senden([1, 0])
                    self.auftrag(v, paar)
                }
            }
        }
    }

    /// In gleichbleibender Zeit.
    private static func gleich(_ a: [UInt8], _ b: [UInt8]) -> Bool {
        guard a.count == b.count else { return false }
        return zip(a, b).reduce(UInt8(0)) { $0 | ($1.0 ^ $1.1) } == 0
    }

    private func auftrag(_ v: NWConnection, _ paar: Paar) {
        lesen(v, 5, paar) { a in
            // Nur „verbinden", nur mit einem Namen.
            guard a[0] == 5, a[1] == 1, a[3] == 3, a[4] > 0 else { return paar.absagen(Self.antwort(8)) }
            self.lesen(v, Int(a[4]) + 2, paar) { b in
                let name = String(decoding: b.dropLast(2), as: UTF8.self).lowercased()
                let port = Int(b[b.count - 2]) << 8 | Int(b[b.count - 1])
                // Nur zu Servern, die die App genannt hat.
                guard let ziel = self.ursprung(name: name), ziel.hasSuffix(":\(port)"),
                      let p = NWEndpoint.Port(rawValue: UInt16(port)) else { return paar.absagen(Self.antwort(2)) }
                self.verbinden(v, paar, name, NWEndpoint.Host(String(ziel.dropLast(String(port).count + 1))), p)
            }
        }
    }

    private static func antwort(_ code: UInt8) -> [UInt8] { [5, code, 0, 1, 0, 0, 0, 0, 0, 0] }

    private func verbinden(_ hier: NWConnection, _ paar: Paar, _ name: String, _ host: NWEndpoint.Host, _ port: NWEndpoint.Port) {
        let tcp = NWProtocolTCP.Options()
        tcp.noDelay = true
        tcp.connectionTimeout = 10
        let dort = NWConnection(host: host, port: port, using: NWParameters(tls: nil, tcp: tcp))
        paar.dort = dort
        let beginn = Date()
        func scheitern(_ e: NWError) {
            Spur.sagen("Leitung: scheitert nach \(Spur.ms(beginn)) ms: \(e)")
            merken(name, Self.code(e))
            paar.absagen(Self.antwort(4))
        }
        var steht = false
        dort.stateUpdateHandler = { zustand in
            switch zustand {
            case .ready:
                guard !steht else { return }
                steht = true
                Spur.sagen("Leitung: steht nach \(Spur.ms(beginn)) ms")
                self.merken(name, nil)
                paar.senden(Self.antwort(0))
                Self.pumpen(hier, dort, paar)
                Self.pumpen(dort, hier, paar)
            case .waiting(let e):
                // „Wartet" heisst hier: kein Weg dorthin. Nicht ausharren —
                // die App versucht es selbst wieder.
                steht ? paar.ende() : scheitern(e)
            case .failed(let e):
                steht ? paar.ende() : scheitern(e)
            case .cancelled:
                paar.ende()
            default:
                break
            }
        }
        dort.start(queue: warteschlange)
    }

    private func merken(_ name: String, _ grund: URLError.Code?) { schloss.withLock { gruende[name] = grund } }

    static func code(_ e: NWError) -> URLError.Code {
        switch e {
        case .dns: .cannotFindHost
        case .posix(.ENETDOWN), .posix(.ENETUNREACH): .notConnectedToInternet
        case .posix(.ETIMEDOUT): .timedOut
        default: .cannotConnectToHost
        }
    }

    /// Von einer Seite zur anderen, ein Stück nach dem anderen: Nimmt die
    /// eine nichts ab, liest die andere nichts nach.
    private static func pumpen(_ von: NWConnection, _ nach: NWConnection, _ paar: Paar) {
        von.receive(minimumIncompleteLength: 1, maximumLength: 512 * 1024) { daten, _, ende, fehler in
            if fehler != nil { return paar.ende() }
            func schluss() {
                nach.send(content: nil, contentContext: .finalMessage, isComplete: true, completion: .contentProcessed { _ in paar.halb() })
                // Hat die App aufgelegt, liest niemand mehr. Ist der Server
                // verschwunden, hielte die andere Hälfte sonst minutenlang
                // einen Platz besetzt.
                if paar.istApp(von) { von.queue?.asyncAfter(deadline: .now() + 10) { paar.ende() } }
            }
            guard let daten, !daten.isEmpty else { return ende ? schluss() : pumpen(von, nach, paar) }
            paar.zaehlen(daten.count, vonApp: paar.istApp(von))
            nach.send(content: daten, completion: .contentProcessed { fehler in
                if fehler != nil { return paar.ende() }
                if ende { schluss() } else { pumpen(von, nach, paar) }
            })
        }
    }

    /// Die beiden Enden einer Verbindung; alles auf der Warteschlange.
    private final class Paar: @unchecked Sendable {
        private let hier: NWConnection
        var dort: NWConnection?
        var ausgewiesen = false
        private let weg: () -> Void
        private var fertigeSeiten = 0, zu = false

        init(_ hier: NWConnection, _ weg: @escaping () -> Void) {
            self.hier = hier
            self.weg = weg
        }

        func istApp(_ v: NWConnection) -> Bool { v === hier }

        func senden(_ b: [UInt8]) { hier.send(content: Data(b), completion: .contentProcessed { _ in }) }

        /// Sagen, dass es nicht geht, und auflegen.
        func absagen(_ b: [UInt8]) {
            hier.send(content: Data(b), contentContext: .finalMessage, isComplete: true, completion: .contentProcessed { _ in self.ende() })
        }

        /// Für die `Spur`: Kam etwas an, und in welcher Richtung?
        func zaehlen(_ n: Int, vonApp: Bool) {
            #if DEBUG
            if vonApp { hinaus += n } else { herein += n }
            if (vonApp ? hinaus : herein) == n { Spur.sagen("Leitung \(nr): erste \(n) Bytes \(vonApp ? "hinaus" : "herein") nach \(Spur.ms(beginn)) ms") }
            #endif
        }
        #if DEBUG
        private var hinaus = 0, herein = 0
        private let beginn = Date(), nr = Int.random(in: 100...999)
        #endif

        /// Eine Richtung ist fertig; die andere darf noch reden.
        func halb() {
            fertigeSeiten += 1
            if fertigeSeiten == 2 { ende() }
        }

        func ende() {
            guard !zu else { return }
            zu = true
            #if DEBUG
            Spur.sagen("Leitung \(nr): zu nach \(Spur.ms(beginn)) ms, \(hinaus) hinaus, \(herein) herein")
            #endif
            hier.cancel()
            dort?.cancel()
            weg()
        }
    }
}
#endif
