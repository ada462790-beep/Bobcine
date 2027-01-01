// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation
#if canImport(Darwin)
import Network
#endif

/// Der Weg zu einem Server mit selbst ausgestelltem Zertifikat unter einem
/// öffentlichen Namen („https://name.synology.me:8097").
///
/// iOS, tvOS und macOS (App Transport Security) lehnen dort jedes Zertifikat
/// ab, das keine öffentliche Stelle ausgestellt hat — auch wenn die App es
/// genau kennt und dem System sagt, dass es gilt (-1200, „-9802"). Nur unter
/// einer IP-Adresse zählt das Wort der App. Eine Ausnahme im Info.plist gäbe
/// es nur für alle Adressen der Welt zugleich; damit ginge auch http wieder
/// überallhin.
///
/// Darum verbindet sich die App in diesem Fall mit sich selbst: Hinter
/// `https://127.0.0.1:PORT` reicht die Leitung die Bytes unverändert an den
/// Server weiter. Verschlüsselt wird von der URLSession bis zum Server, mit
/// genau dem festgenagelten Zertifikat (`Vertrauen`, `Zertifikatspruefer`);
/// die Leitung sieht nur Verschlüsseltes und kennt keinen Schlüssel. Wer auf
/// dem Gerät sonst an diesen Port kommt, erreicht, was er unter dem Namen im
/// Internet ohnehin erreicht.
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

    /// Dieselbe Adresse durch die Leitung, oder nil, wenn sie nicht aufgeht.
    static func durch(_ url: URL) async -> URL? {
        #if canImport(Darwin)
        guard let u = ursprung(url), let port = await Tunnel.shared.port(fuer: u),
              var teile = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return nil }
        teile.host = "127.0.0.1"
        teile.port = Int(port)
        return teile.url
        #else
        return nil
        #endif
    }

    /// Die Adresse, über die das festgenagelte Zertifikat gilt: meist sie
    /// selbst.
    public static func adresse(_ url: URL) async -> URL {
        guard noetig(url), Vertrauen.festgenagelt(url) else { return url }
        return await durch(url) ?? url
    }

    /// Dasselbe für eine ganze Anfrage. Der Server erfährt weiter, unter
    /// welchem Namen er gerufen wurde: Daraus lernt er, welche seiner
    /// Adressen von unterwegs funktioniert.
    static func anfrage(_ roh: URLRequest) async -> URLRequest {
        guard let url = roh.url else { return roh }
        let neu = await adresse(url)
        guard neu != url, let host = url.host else { return roh }
        var anfrage = roh
        anfrage.url = neu
        anfrage.setValue(url.port.map { "\(host):\($0)" } ?? host, forHTTPHeaderField: "Host")
        return anfrage
    }

    /// Zu welchem Server dieser Port auf dem Gerät führt.
    static func ziel(port: Int) -> (host: String, port: Int)? {
        #if canImport(Darwin)
        guard let u = Tunnel.shared.ursprung(port: port), let i = u.lastIndex(of: ":"), let p = Int(u[u.index(after: i)...])
        else { return nil }
        return (String(u[..<i]), p)
        #else
        return nil
        #endif
    }

    /// Was wirklich los war, wenn eine Anfrage durch die Leitung scheitert:
    /// Die URLSession sieht nur, dass 127.0.0.1 auflegt.
    static func fehler(_ error: any Error, _ url: URL?) -> any Error {
        #if canImport(Darwin)
        guard let url, url.host == "127.0.0.1", let port = url.port, let u = error as? URLError,
              [.secureConnectionFailed, .networkConnectionLost, .cannotConnectToHost, .timedOut].contains(u.code),
              let grund = Tunnel.shared.grund(port: port) else { return error }
        return URLError(grund)
        #else
        return error
        #endif
    }

    /// Nahm der Port auf dem Gerät nichts mehr an (iOS hatte die App
    /// schlafen gelegt), ihn neu öffnen. true: noch einmal versuchen lohnt.
    static func auffrischen(_ error: any Error, _ url: URL?) -> Bool {
        #if canImport(Darwin)
        guard let url, url.host == "127.0.0.1", let port = url.port,
              (error as? URLError)?.code == .cannotConnectToHost, Tunnel.shared.grund(port: port) == nil else { return false }
        return Tunnel.shared.schliessen(port: port)
        #else
        return false
        #endif
    }

    /// Eine Anfrage von Bildern und Ähnlichem über `Vertrauen.sitzung`.
    public static func daten(von url: URL) async throws -> (Data, URLResponse) {
        try await laden(URLRequest(url: url), ueber: Vertrauen.sitzung)
    }

    /// Eine Anfrage schicken, wenn nötig durch die Leitung.
    static func laden(_ roh: URLRequest, ueber sitzung: URLSession) async throws -> (Data, URLResponse) {
        let gefuehrt = await anfrage(roh)
        do {
            return try await sitzung.data(for: gefuehrt)
        } catch {
            guard auffrischen(error, gefuehrt.url) else { throw fehler(error, gefuehrt.url) }
            return try await sitzung.data(for: await anfrage(roh))
        }
    }
}

#if canImport(Darwin)
/// Die offenen Türen auf dem Gerät: je Server eine.
final class Tunnel: @unchecked Sendable {
    static let shared = Tunnel()

    /// Lauscher und Verbindungen laufen auf dieser einen Warteschlange;
    /// `schloss` schützt nur, was auch von aussen gelesen wird.
    private let warteschlange = DispatchQueue(label: "org.bobcine.leitung")
    private var lauscher: [String: NWListener] = [:]
    private var wartende: [String: [(UInt16?) -> Void]] = [:]
    private let schloss = NSLock()
    private var ports: [String: UInt16] = [:]
    private var gruende: [String: URLError.Code] = [:]

    func port(fuer ursprung: String) async -> UInt16? {
        if let p = schloss.withLock({ ports[ursprung] }) { return p }
        return await withCheckedContinuation { fertig in
            warteschlange.async { self.oeffnen(ursprung) { fertig.resume(returning: $0) } }
        }
    }

    func ursprung(port: Int) -> String? {
        schloss.withLock { ports.first { Int($0.value) == port }?.key }
    }

    /// Warum die letzte Verbindung zum Server scheiterte; nil: Sie steht.
    func grund(port: Int) -> URLError.Code? {
        guard let u = ursprung(port: port) else { return nil }
        return schloss.withLock { gruende[u] }
    }

    @discardableResult
    func schliessen(port: Int) -> Bool {
        guard let u = ursprung(port: port) else { return false }
        schloss.withLock { ports[u] = nil }
        warteschlange.async { self.lauscher.removeValue(forKey: u)?.cancel() }
        return true
    }

    // MARK: - Lauschen (auf der Warteschlange)

    /// Derselbe Port wie beim letzten Mal, wenn er noch frei ist: Bilder im
    /// Zwischenspeicher und angefangene Downloads stehen unter dieser Adresse.
    private static func merkname(_ ursprung: String) -> String {
        "bobcine.leitung." + Pinnen.fingerabdruck(Data(ursprung.utf8)).prefix(16)
    }

    private func oeffnen(_ ursprung: String, _ fertig: @escaping (UInt16?) -> Void) {
        if let p = schloss.withLock({ ports[ursprung] }) { return fertig(p) }
        if wartende[ursprung] != nil {
            wartende[ursprung]?.append(fertig)
            return
        }
        wartende[ursprung] = [fertig]
        let alt = UserDefaults.standard.integer(forKey: Self.merkname(ursprung))
        lauschen(ursprung, wunsch: (1024...65535).contains(alt) ? UInt16(alt) : nil)
    }

    private func lauschen(_ ursprung: String, wunsch: UInt16?) {
        let aufbau = NWParameters.tcp
        // Nur auf dem Gerät selbst.
        aufbau.requiredLocalEndpoint = .hostPort(host: .ipv4(.loopback), port: wunsch.flatMap { NWEndpoint.Port(rawValue: $0) } ?? .any)
        aufbau.allowLocalEndpointReuse = true
        guard let neu = try? NWListener(using: aufbau) else {
            return wunsch == nil ? melden(ursprung, nil) : lauschen(ursprung, wunsch: nil)
        }
        neu.newConnectionHandler = { [weak self] v in self?.annehmen(v, ursprung) }
        neu.stateUpdateHandler = { [weak self, weak neu] zustand in
            guard let self, let neu else { return }
            switch zustand {
            case .ready:
                guard let p = neu.port?.rawValue else { return }
                self.schloss.withLock { self.ports[ursprung] = p }
                UserDefaults.standard.set(Int(p), forKey: Self.merkname(ursprung))
                self.melden(ursprung, p)
            case .failed, .cancelled:
                let warAktuell = self.lauscher[ursprung] === neu
                if warAktuell {
                    self.lauscher[ursprung] = nil
                    self.schloss.withLock { self.ports[ursprung] = nil }
                }
                neu.cancel()
                guard warAktuell, self.wartende[ursprung] != nil else { return }
                // Der Port vom letzten Mal ist belegt: irgendeinen nehmen.
                if wunsch != nil { self.lauschen(ursprung, wunsch: nil) } else { self.melden(ursprung, nil) }
            default:
                break
            }
        }
        lauscher[ursprung] = neu
        neu.start(queue: warteschlange)
    }

    private func melden(_ ursprung: String, _ port: UInt16?) {
        for f in wartende.removeValue(forKey: ursprung) ?? [] { f(port) }
    }

    // MARK: - Eine Verbindung

    private func annehmen(_ hier: NWConnection, _ ursprung: String) {
        guard let i = ursprung.lastIndex(of: ":"), let zahl = UInt16(ursprung[ursprung.index(after: i)...]),
              let port = NWEndpoint.Port(rawValue: zahl) else { return hier.cancel() }
        let tcp = NWProtocolTCP.Options()
        tcp.noDelay = true
        tcp.connectionTimeout = 8
        let dort = NWConnection(host: NWEndpoint.Host(String(ursprung[..<i])), port: port, using: NWParameters(tls: nil, tcp: tcp))
        let paar = Paar(hier, dort)
        hier.stateUpdateHandler = { zustand in
            switch zustand {
            case .failed, .cancelled: paar.ende()
            default: break
            }
        }
        dort.stateUpdateHandler = { [weak self] zustand in
            guard let self else { return paar.ende() }
            switch zustand {
            case .ready:
                self.merken(ursprung, nil)
                Self.pumpen(hier, dort, paar)
                Self.pumpen(dort, hier, paar)
            case .waiting(let e):
                // „Wartet" heisst hier: kein Weg dorthin. Nicht ausharren —
                // die App versucht es selbst wieder.
                self.merken(ursprung, Self.code(e))
                paar.ende()
            case .failed(let e):
                self.merken(ursprung, Self.code(e))
                paar.ende()
            case .cancelled:
                paar.ende()
            default:
                break
            }
        }
        hier.start(queue: warteschlange)
        dort.start(queue: warteschlange)
    }

    private func merken(_ ursprung: String, _ grund: URLError.Code?) {
        schloss.withLock { gruende[ursprung] = grund }
    }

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
        von.receive(minimumIncompleteLength: 1, maximumLength: 256 * 1024) { daten, _, ende, fehler in
            if fehler != nil { return paar.ende() }
            guard let daten, !daten.isEmpty else {
                if ende {
                    nach.send(content: nil, contentContext: .finalMessage, isComplete: true,
                              completion: .contentProcessed { _ in paar.halb() })
                } else {
                    pumpen(von, nach, paar)
                }
                return
            }
            nach.send(content: daten, completion: .contentProcessed { fehler in
                if fehler != nil { return paar.ende() }
                if ende {
                    nach.send(content: nil, contentContext: .finalMessage, isComplete: true,
                              completion: .contentProcessed { _ in paar.halb() })
                } else {
                    pumpen(von, nach, paar)
                }
            })
        }
    }

    /// Die beiden Enden einer Verbindung; alles auf der Warteschlange.
    private final class Paar: @unchecked Sendable {
        private let hier: NWConnection, dort: NWConnection
        private var fertigeSeiten = 0, zu = false

        init(_ hier: NWConnection, _ dort: NWConnection) {
            self.hier = hier
            self.dort = dort
        }

        /// Eine Richtung ist fertig; die andere darf noch reden.
        func halb() {
            fertigeSeiten += 1
            if fertigeSeiten == 2 { ende() }
        }

        func ende() {
            guard !zu else { return }
            zu = true
            hier.cancel()
            dort.cancel()
        }
    }
}
#endif
