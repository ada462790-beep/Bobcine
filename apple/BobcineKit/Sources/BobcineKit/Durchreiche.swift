// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if canImport(Network)
import Foundation
import Network

/// Reicht den Film eines Servers mit festgenageltem Zertifikat an AVPlayer
/// durch.
///
/// AVPlayer lädt selbst und prüft das Zertifikat wie das System: Das selbst
/// ausgestellte eines Heimservers, von unterwegs über den Vermittler,
/// lehnt er ab — und anders als eine URLSession lässt er sich dafür nichts
/// sagen. Darum spielt er in diesem Fall von einer Adresse auf dem Gerät
/// selbst (`http://127.0.0.1:…`, nur von innen erreichbar), und die
/// Durchreiche holt jede Anfrage über eine URLSession, die genau das
/// erwartete Zertifikat zulässt (`Vertrauen`).
///
/// Die Pfade bleiben, wie sie sind: aus `https://vermittler:8443/api/v1/…`
/// wird `http://127.0.0.1:PORT/api/v1/…`. Die Abspiellisten des Servers
/// nennen ihre Teile mit absoluten Pfaden (`/api/v1/stream/…`); die landen
/// so von selbst wieder hier. Je Server gibt es einen eigenen Port.
///
/// Verschlüsselt ist nur der Weg zum Server; der kurze Weg von AVPlayer zur
/// Durchreiche bleibt im Gerät. Etwas Neues öffnet sie nicht: Sie reicht
/// nur Strom und Bilder durch (`weiterreichbar`), und nur, was den
/// Medienschlüssel trägt, mit dem die App selbst abspielt — ohne ihn geht
/// keine Anfrage hinaus. Eine andere App auf dem Gerät oder eine Webseite
/// (sie nennt ihre Herkunft, oder gibt sich per DNS-Rebinding als 127.0.0.1
/// aus) bekommt so nichts. Umleitungen folgt
/// sie nicht, sonst führte `/api/v1/stream/../profiles` doch dorthin.
public final class Durchreiche: @unchecked Sendable {

    public static let shared = Durchreiche()

    /// Alles hier geschieht auf dieser einen Warteschlange — auch die
    /// Rückmeldungen der URLSession. Darum braucht es kein Schloss.
    private let warteschlange = DispatchQueue(label: "org.bobcine.durchreiche")
    private var lauscher: [String: NWListener] = [:]
    private var ports: [String: UInt16] = [:]
    /// Unter einer öffentlichen Adresse geht es durch die `Leitung`, je
    /// Server mit einer eigenen Sitzung.
    private var wege: [String: (weg: Leitung.Weg, sitzung: URLSession)] = [:]
    /// Die Medienschlüssel, mit denen die App hier abspielt.
    private var schluessel: [String: [String]] = [:]
    private var wartende: [String: [(UInt16?) -> Void]] = [:]
    private var auftraege: [ObjectIdentifier: Auftrag] = [:]
    private lazy var sitzung: URLSession = {
        let aufbau = URLSessionConfiguration.ephemeral
        aufbau.urlCache = nil
        aufbau.requestCachePolicy = .reloadIgnoringLocalCacheData
        aufbau.timeoutIntervalForRequest = 60
        let reihe = OperationQueue()
        reihe.maxConcurrentOperationCount = 1
        reihe.underlyingQueue = warteschlange
        return URLSession(configuration: aufbau, delegate: Empfaenger(self), delegateQueue: reihe)
    }()

    /// Wie `sitzung`, aber durch die Leitung.
    private func sitzung(durch weg: Leitung.Weg) -> URLSession {
        let aufbau = sitzung.configuration
        weg.einstellen(aufbau)
        return URLSession(configuration: aufbau, delegate: Empfaenger(self), delegateQueue: sitzung.delegateQueue)
    }

    private func merken(_ ursprung: String, _ weg: Leitung.Weg?, _ key: String?) {
        if let key, schluessel[ursprung]?.contains(key) != true {
            // Ein Film hält einen Schlüssel; mehr als ein paar gelten nie zugleich.
            schluessel[ursprung] = Array((schluessel[ursprung] ?? []).suffix(7)) + [key]
        }
        guard let weg else { wege.removeValue(forKey: ursprung)?.sitzung.finishTasksAndInvalidate(); return }
        if let da = wege[ursprung], da.weg.generation == weg.generation { return }
        wege[ursprung]?.sitzung.finishTasksAndInvalidate()
        wege[ursprung] = (weg, sitzung(durch: weg))
    }

    /// Der Medienschlüssel einer Adresse („?key=…").
    static func key(_ ziel: String) -> String? {
        URLComponents(string: ziel)?.queryItems?.first { $0.name == "key" }?.value.flatMap { $0.isEmpty ? nil : $0 }
    }

    /// Ab so vielen noch nicht abgegebenen Bytes hält die Durchreiche den
    /// Abruf an, bis AVPlayer nachgelesen hat — sonst läge bei einem
    /// langsam lesenden Player bald der halbe Film im Speicher.
    static let anhaltenAb = 8 * 1024 * 1024
    static let weiterUnter = 2 * 1024 * 1024

    /// Die Adresse, unter der AVPlayer diesen Film abspielt: für einen
    /// Server mit Fingerabdruck die der Durchreiche, sonst die eigene. nil
    /// nur, wenn die Durchreiche nicht starten konnte.
    public func adresse(fuer url: URL) async -> URL? {
        guard Vertrauen.festgenagelt(url), let ursprung = Self.ursprung(url) else { return url }
        await pruefen(ursprung)
        let port: UInt16? = await withCheckedContinuation { fertig in
            warteschlange.async { self.port(fuer: ursprung) { fertig.resume(returning: $0) } }
        }
        let weg = await Leitung.weg(url), key = Self.key(url.absoluteString)
        warteschlange.async { self.merken(ursprung, weg, key) }
        guard let port, var teile = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return nil }
        teile.scheme = "http"
        teile.host = "127.0.0.1"
        teile.port = Int(port)
        return teile.url
    }

    /// Nimmt dort noch jemand ab? iOS nimmt einer App, die es schlafen legt,
    /// den Port weg, ohne es immer zu sagen — der nächste Film fände sonst
    /// niemanden. Dann geht gleich eine neue Tür auf.
    private func pruefen(_ ursprung: String) async {
        let alt: UInt16? = await withCheckedContinuation { fertig in
            warteschlange.async { fertig.resume(returning: self.ports[ursprung]) }
        }
        guard let alt, await !Vermittler.anklopfen(alt, auf: warteschlange) else { return }
        await withCheckedContinuation { (fertig: CheckedContinuation<Void, Never>) in
            warteschlange.async {
                if self.ports[ursprung] == alt {
                    let weg = self.lauscher.removeValue(forKey: ursprung)
                    self.ports[ursprung] = nil
                    weg?.cancel()
                }
                fertig.resume()
            }
        }
    }

    #if DEBUG
    /// Die Tür zuschlagen, wie es iOS tut, ohne dass die Durchreiche es merkt.
    func zuschlagen() {
        warteschlange.sync {
            for l in lauscher.values { l.stateUpdateHandler = nil; l.cancel() }
        }
    }
    #endif

    /// „https://host:port" — ohne Pfad, Port immer ausgeschrieben.
    static func ursprung(_ url: URL) -> String? {
        guard url.scheme?.lowercased() == "https", let host = url.host, !host.isEmpty else { return nil }
        let rechner = host.contains(":") ? "[\(host)]" : host
        return "https://\(rechner):\(url.port ?? 443)"
    }

    // MARK: - Lauschen (auf der Warteschlange)

    private func port(fuer ursprung: String, _ fertig: @escaping (UInt16?) -> Void) {
        if let port = ports[ursprung] { return fertig(port) }
        if wartende[ursprung] != nil {
            wartende[ursprung]?.append(fertig)
            return
        }
        wartende[ursprung] = [fertig]
        let aufbau = NWParameters.tcp
        // Nur auf dem Gerät selbst — aus dem Netz ist die Durchreiche nicht zu erreichen.
        aufbau.requiredLocalEndpoint = .hostPort(host: .ipv4(.loopback), port: .any)
        guard let neu = try? NWListener(using: aufbau) else {
            return melden(ursprung, nil)
        }
        neu.newConnectionHandler = { [weak self] verbindung in self?.annehmen(verbindung, ursprung: ursprung) }
        neu.stateUpdateHandler = { [weak self, weak neu] zustand in
            guard let self else { return }
            switch zustand {
            case .ready:
                if let port = neu?.port?.rawValue {
                    self.ports[ursprung] = port
                    self.melden(ursprung, port)
                }
            case .failed, .cancelled:
                // Etwa nachdem iOS die App schlafen gelegt hat: beim
                // nächsten Film neu starten.
                // Ein schon abgelöster geht niemanden mehr etwas an — auch
                // nicht die, die gerade auf seinen Nachfolger warten.
                guard self.lauscher[ursprung] === neu else { return }
                self.lauscher[ursprung] = nil
                self.ports[ursprung] = nil
                neu?.cancel()
                self.melden(ursprung, nil)
            default:
                break
            }
        }
        lauscher[ursprung] = neu
        neu.start(queue: warteschlange)
    }

    private func melden(_ ursprung: String, _ port: UInt16?) {
        let alle = wartende.removeValue(forKey: ursprung) ?? []
        for f in alle { f(port) }
    }

    // MARK: - Eine Anfrage von AVPlayer

    private func annehmen(_ verbindung: NWConnection, ursprung: String) {
        // Nur vom Gerät selbst.
        if case .hostPort(let host, _) = verbindung.endpoint {
            let lokal: Bool
            switch host {
            case .ipv4(let a): lokal = a.isLoopback
            case .ipv6(let a): lokal = a.isLoopback
            default: lokal = false
            }
            guard lokal else { verbindung.cancel(); return }
        }
        verbindung.start(queue: warteschlange)
        kopfLesen(verbindung, ursprung: ursprung, puffer: Data())
    }

    private func kopfLesen(_ verbindung: NWConnection, ursprung: String, puffer: Data) {
        verbindung.receive(minimumIncompleteLength: 1, maximumLength: 16 * 1024) { [weak self] daten, _, ende, fehler in
            guard let self else { return }
            var p = puffer
            if let daten { p.append(daten) }
            if let grenze = p.range(of: Data("\r\n\r\n".utf8)) {
                self.bearbeiten(verbindung, ursprung: ursprung, kopf: p[p.startIndex..<grenze.lowerBound])
            } else if fehler != nil || ende || p.count > 32 * 1024 {
                verbindung.cancel()
            } else {
                self.kopfLesen(verbindung, ursprung: ursprung, puffer: p)
            }
        }
    }

    /// Ob eine Anfrage an die Durchreiche weiter zum Server darf: nur Strom
    /// und Bilder (`/api/v1/stream/…`, `/api/v1/art/…`), ohne Punkte,
    /// doppelte oder verschlüsselte Schrägstriche, und nur mit dem
    /// Host-Kopf 127.0.0.1 — eine Seite, die per DNS-Rebinding hierher
    /// findet, schickt ihren eigenen Namen.
    static func weiterreichbar(ziel: String, host: String?, port: UInt16?) -> Bool {
        guard ziel.hasPrefix("/api/v1/stream/") || ziel.hasPrefix("/api/v1/art/") else { return false }
        let pfad = (ziel.split(separator: "?", maxSplits: 1, omittingEmptySubsequences: false).first)
            .map { String($0).lowercased() } ?? ""
        for verboten in ["..", "//", "\\", "%2e", "%2f", "%5c"] where pfad.contains(verboten) {
            return false
        }
        guard let host = host?.lowercased() else { return false }
        if host == "127.0.0.1" { return true }
        guard let port else { return false }
        return host == "127.0.0.1:\(port)"
    }

    private func bearbeiten(_ verbindung: NWConnection, ursprung: String, kopf: Data) {
        let zeilen = String(decoding: kopf, as: UTF8.self).components(separatedBy: "\r\n")
        let teile = (zeilen.first ?? "").split(separator: " ")
        let host = zeilen.dropFirst().first { $0.lowercased().hasPrefix("host:") }
            .map { $0.dropFirst(5).trimmingCharacters(in: .whitespaces) }
        guard teile.count >= 2, ["GET", "HEAD"].contains(String(teile[0])),
              Self.weiterreichbar(ziel: String(teile[1]), host: host, port: ports[ursprung]),
              // Eine Seite im Browser sagt, woher sie kommt; AVPlayer nie.
              !zeilen.dropFirst().contains(where: { let z = $0.lowercased(); return z.hasPrefix("origin:") || z.hasPrefix("sec-fetch-") }),
              let key = Self.key(String(teile[1])), (schluessel[ursprung] ?? []).contains(where: { Pinnen.gleichLang($0, key) }),
              let ziel = URL(string: ursprung + teile[1])
        else {
            return antwortOhneInhalt(verbindung, "400 Bad Request")  // sprache: fest (HTTP)
        }
        var anfrage = URLRequest(url: ziel)
        anfrage.httpMethod = String(teile[0])
        // Nicht gepackt: sonst passte die Länge nicht mehr zu dem, was
        // URLSession entpackt weitergibt.
        anfrage.setValue("identity", forHTTPHeaderField: "Accept-Encoding")
        for zeile in zeilen.dropFirst() {
            guard let doppelpunkt = zeile.firstIndex(of: ":") else { continue }
            let name = zeile[..<doppelpunkt].trimmingCharacters(in: .whitespaces)
            let wert = zeile[zeile.index(after: doppelpunkt)...].trimmingCharacters(in: .whitespaces)
            if ["range", "if-range", "accept", "user-agent", "x-playback-session-id"].contains(name.lowercased()) {
                anfrage.setValue(wert, forHTTPHeaderField: name)
            }
        }
        let weg = wege[ursprung]
        if let weg, let durch = URL(string: (Self.ursprung(weg.weg.url) ?? "") + teile[1]) {
            anfrage.url = durch
            anfrage.setValue(weg.weg.host, forHTTPHeaderField: "Host")
        }
        let task = (weg?.sitzung ?? sitzung).dataTask(with: anfrage)
        let auftrag = Auftrag(verbindung: verbindung, task: task)
        auftraege[ObjectIdentifier(task)] = auftrag
        // AVPlayer bricht Bereiche oft ab, sobald er genug hat: dann auch
        // den Abruf beim Server.
        verbindung.stateUpdateHandler = { [weak self, weak task] zustand in
            switch zustand {
            case .failed, .cancelled:
                task?.cancel()
                if let task { self?.auftraege[ObjectIdentifier(task)] = nil }
            default:
                break
            }
        }
        task.resume()
    }

    private func antwortOhneInhalt(_ verbindung: NWConnection, _ status: String) {
        let text = "HTTP/1.1 \(status)\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"  // sprache: fest (HTTP)
        verbindung.send(content: Data(text.utf8), contentContext: .finalMessage, isComplete: true,
                        completion: .contentProcessed { _ in verbindung.cancel() })
    }

    // MARK: - Antworten des Servers (auf der Warteschlange)

    fileprivate func kopf(_ task: URLSessionTask, _ antwort: URLResponse) {
        guard let auftrag = auftraege[ObjectIdentifier(task)], let http = antwort as? HTTPURLResponse else { return }
        // Der Grund hinter der Zahl ist nur Beiwerk; AVPlayer liest die Zahl.
        let grund = [200: "OK", 206: "Partial Content", 304: "Not Modified", 401: "Unauthorized",  // sprache: fest (HTTP)
                     403: "Forbidden", 404: "Not Found", 416: "Range Not Satisfiable"][http.statusCode] ?? "Status"  // sprache: fest (HTTP)
        var text = "HTTP/1.1 \(http.statusCode) \(grund)\r\n"
        let gepackt = http.value(forHTTPHeaderField: "Content-Encoding").map { $0.lowercased() != "identity" } ?? false
        for name in ["Content-Type", "Content-Length", "Content-Range", "Accept-Ranges",
                     "Cache-Control", "Last-Modified", "ETag"] {
            if gepackt && name == "Content-Length" { continue }
            if let wert = http.value(forHTTPHeaderField: name) { text += "\(name): \(wert)\r\n" }
        }
        text += "Connection: close\r\n\r\n"  // sprache: fest (HTTP)
        auftrag.kopfGesendet = true
        senden(auftrag, Data(text.utf8))
    }

    fileprivate func daten(_ task: URLSessionTask, _ daten: Data) {
        guard let auftrag = auftraege[ObjectIdentifier(task)] else { return }
        senden(auftrag, daten)
        if auftrag.ausstehend > Durchreiche.anhaltenAb, !auftrag.angehalten {
            auftrag.angehalten = true
            task.suspend()
        }
    }

    fileprivate func ende(_ task: URLSessionTask, _ fehler: (any Error)?) {
        guard let auftrag = auftraege.removeValue(forKey: ObjectIdentifier(task)) else { return }
        if !auftrag.kopfGesendet {
            return antwortOhneInhalt(auftrag.verbindung, "502 Bad Gateway")  // sprache: fest (HTTP)
        }
        let verbindung = auftrag.verbindung
        if fehler != nil {
            // Mitten im Film abgebrochen: die Verbindung hart schliessen,
            // damit AVPlayer nicht eine zu kurze Antwort für vollständig hält.
            verbindung.cancel()
            return
        }
        verbindung.send(content: nil, contentContext: .finalMessage, isComplete: true,
                        completion: .contentProcessed { _ in verbindung.cancel() })
    }

    private func senden(_ auftrag: Auftrag, _ daten: Data) {
        auftrag.ausstehend += daten.count
        auftrag.verbindung.send(content: daten, completion: .contentProcessed { [weak auftrag] fehler in
            guard let auftrag else { return }
            auftrag.ausstehend -= daten.count
            if fehler != nil {
                auftrag.task?.cancel()
                return
            }
            if auftrag.angehalten, auftrag.ausstehend < Durchreiche.weiterUnter {
                auftrag.angehalten = false
                auftrag.task?.resume()
            }
        })
    }

    /// Eine laufende Anfrage: die Verbindung zu AVPlayer und der Abruf beim Server.
    private final class Auftrag {
        let verbindung: NWConnection
        weak var task: URLSessionDataTask?
        var ausstehend = 0
        var angehalten = false
        var kopfGesendet = false

        init(verbindung: NWConnection, task: URLSessionDataTask) {
            self.verbindung = verbindung
            self.task = task
        }
    }

    /// Die Rückmeldungen der URLSession — sie kommen auf `warteschlange` an.
    private final class Empfaenger: NSObject, URLSessionDataDelegate, @unchecked Sendable {
        weak var durchreiche: Durchreiche?

        init(_ durchreiche: Durchreiche) { self.durchreiche = durchreiche }

        func urlSession(_ session: URLSession, didReceive challenge: URLAuthenticationChallenge,
                        completionHandler: @escaping @Sendable (URLSession.AuthChallengeDisposition,
                                                                URLCredential?) -> Void) {
            let (art, ausweis) = Vertrauen.antwort(auf: challenge)
            completionHandler(art, ausweis)
        }

        /// Keiner Umleitung folgen: Die 3xx-Antwort selbst geht an AVPlayer
        /// (siehe `weiterreichbar` — ein umgeleiteter Weg wäre nicht geprüft).
        func urlSession(_ session: URLSession, task: URLSessionTask,
                        willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
                        completionHandler: @escaping @Sendable (URLRequest?) -> Void) {
            completionHandler(nil)
        }

        func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse,
                        completionHandler: @escaping @Sendable (URLSession.ResponseDisposition) -> Void) {
            durchreiche?.kopf(dataTask, response)
            completionHandler(.allow)
        }

        func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
            durchreiche?.daten(dataTask, data)
        }

        func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
            durchreiche?.ende(task, error)
        }
    }
}
#endif
