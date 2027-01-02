// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import CryptoKit
import Foundation
// SecTrustCopyCertificateChain und SecCertificateCopyData kommen von hier.
// Foundation reicht sie womöglich durch — darauf soll sich nichts
// verlassen; TokenStore.swift bindet es für dieselbe Sache ebenso ein.
import Security

/// Das Zertifikat des eigenen Servers festnageln.
///
/// Von unterwegs läuft alles über TLS — sonst könnte der Vermittler
/// mitlesen. Nur hat ein Heimserver selten einen Namen, für den eine
/// öffentliche Stelle ein Zertifikat ausstellt: er heisst „nas" und steht
/// hinter einer Adresse, die niemandem gehört. Bobcine stellt sich deshalb
/// selbst eines aus.
///
/// Für die App heisst das: die übliche Prüfung schlägt fehl. Die Antwort
/// darauf ist nicht, die Prüfung abzuschalten — dann wäre jede Verbindung
/// angreifbar und die ganze Verschlüsselung Theater. Die Antwort ist, das
/// eine erwartete Zertifikat zu merken und nur dieses zu akzeptieren.
///
/// Das ist strenger als das Übliche, nicht lockerer: ein öffentliches
/// Zertifikat akzeptiert jedes, das irgendeine der hundert eingebauten
/// Stellen unterschrieben hat. Hier gilt genau eines.
///
/// Den Fingerabdruck zeigt der Server in der Verwaltung unter „Von aussen
/// erreichbar".
public enum Pinnen {

    /// Doppelpunkte und Leerzeichen weg, alles klein — damit sich ein
    /// abgetippter Fingerabdruck mit einem kopierten vergleichen lässt.
    /// Gibt nil, wenn daraus kein SHA-256 wird.
    public static func saubern(_ roh: String?) -> String? {
        guard let roh else { return nil }
        let sauber = roh
            .replacingOccurrences(of: ":", with: "")
            .replacingOccurrences(of: " ", with: "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        guard sauber.count == 64,
              sauber.allSatisfy({ $0.isHexDigit && !$0.isUppercase })
        else { return nil }
        return sauber
    }

    /// SHA-256 eines Zertifikats als Hex — so, wie der Server ihn anzeigt.
    public static func fingerabdruck(_ roh: Data) -> String {
        SHA256.hash(data: roh).map { String(format: "%02x", $0) }.joined()
    }

    /// Vergleich in gleichbleibender Zeit. Ein gewöhnlicher Vergleich
    /// bricht beim ersten abweichenden Zeichen ab; wer die Zeit misst,
    /// könnte daraus Zeichen für Zeichen erraten, was erwartet wird.
    public static func gleichLang(_ a: String, _ b: String) -> Bool {
        let x = Array(a.utf8), y = Array(b.utf8)
        guard x.count == y.count else { return false }
        var unterschied: UInt8 = 0
        for i in x.indices { unterschied |= x[i] ^ y[i] }
        return unterschied == 0
    }
}

/// Prüft bei jeder Verbindung, ob das Zertifikat das erwartete ist.
///
/// Ohne Fingerabdruck tut dieser Prüfer gar nichts — dann gilt die übliche
/// Prüfung des Systems. Stillschweigend alles durchwinken tut er nie.
final class Zertifikatspruefer: NSObject, URLSessionDelegate, Sendable {
    let erwartet: String?

    init(erwartet: String?) {
        self.erwartet = Pinnen.saubern(erwartet)
    }

    func urlSession(
        _ session: URLSession,
        didReceive challenge: URLAuthenticationChallenge,
        completionHandler: @escaping @Sendable (URLSession.AuthChallengeDisposition,
                                                URLCredential?) -> Void
    ) {
        let (art, ausweis) = Pinnen.antwort(auf: challenge, erwartet: erwartet)
        completionHandler(art, ausweis)
    }
}

/// Merkt sich, welches Zertifikat eine Gegenstelle zeigt, wenn das System es
/// nicht anerkennt — nur für die zwei Fragen /hello und /hello/beweis, mit
/// denen ein Server von aussen sich ausweist. Darüber geht nie ein Token,
/// keine PIN und nichts anderes Geheimes (`Aussenweg.ausweisen`).
///
/// Die zweite Verbindung muss dasselbe Zertifikat zeigen wie die erste:
/// Sonst könnte jemand /hello beantworten und den Beweis woanders holen.
final class ZertifikatAuge: NSObject, URLSessionDelegate, @unchecked Sendable {
    private let schloss = NSLock()
    private var wert: String?

    /// `muss`: schon bekannt von einer Verbindung eben — ein anderes gilt
    /// dann nicht.
    init(muss: String? = nil) { wert = muss }

    /// Der Fingerabdruck — nil: Das System hat das Zertifikat anerkannt
    /// (oder es gab keines).
    var gesehen: String? { schloss.withLock { wert } }

    func urlSession(
        _ session: URLSession,
        didReceive challenge: URLAuthenticationChallenge,
        completionHandler: @escaping @Sendable (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
    ) {
        guard challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
              let trust = challenge.protectionSpace.serverTrust else {
            return completionHandler(.performDefaultHandling, nil)
        }
        let vorher = gesehen, beginn = Date()
        if vorher == nil, SecTrustEvaluateWithError(trust, nil) {
            return completionHandler(.performDefaultHandling, nil)
        }
        Spur.sagen("Zertifikat: geprüft in \(Spur.ms(beginn)) ms")
        guard let abdruck = Pinnen.abdruck(trust), vorher == nil || Pinnen.gleichLang(vorher ?? "", abdruck) else {
            return completionHandler(.cancelAuthenticationChallenge, nil)
        }
        schloss.withLock { wert = abdruck }
        completionHandler(.useCredential, URLCredential(trust: trust))
    }
}

#if DEBUG && canImport(Darwin)
/// Im Testbau: wie lange Name, Verbindung, Verschlüsselung und Antwort brauchten.
extension ZertifikatAuge: URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, didFinishCollecting metrics: URLSessionTaskMetrics) {
        for t in metrics.transactionMetrics {
            func ms(_ d: Date?) -> String { d.map { String(Int($0.timeIntervalSince(metrics.taskInterval.start) * 1000)) } ?? "–" }
            Spur.sagen("Zeiten: Beginn \(ms(t.fetchStartDate)), Name \(ms(t.domainLookupStartDate))–\(ms(t.domainLookupEndDate)), "
                + "verbunden \(ms(t.connectStartDate))–\(ms(t.connectEndDate)), TLS \(ms(t.secureConnectionStartDate))–\(ms(t.secureConnectionEndDate)), "
                + "gefragt \(ms(t.requestEndDate)), Antwort \(ms(t.responseStartDate)), Vermittler \(t.isProxyConnection)")
        }
    }
}
#endif

extension Pinnen {
    /// Der Fingerabdruck des Zertifikats, das der Server zeigt (das erste der Kette).
    static func abdruck(_ trust: SecTrust) -> String? {
        guard let kette = SecTrustCopyCertificateChain(trust) as? [SecCertificate], let erstes = kette.first else { return nil }
        return fingerabdruck(SecCertificateCopyData(erstes) as Data)
    }

    /// Die Antwort auf eine Rückfrage beim Verbindungsaufbau. Ohne
    /// erwarteten Fingerabdruck prüft das System wie üblich; mit einem gilt
    /// genau dieses Zertifikat und kein anderes.
    static func antwort(auf challenge: URLAuthenticationChallenge, erwartet: String?)
        -> (URLSession.AuthChallengeDisposition, URLCredential?) {
        guard challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
              let trust = challenge.protectionSpace.serverTrust,
              let erwartet = Pinnen.saubern(erwartet)
        else {
            // Kein Fingerabdruck hinterlegt: das System soll prüfen.
            return (.performDefaultHandling, nil)
        }
        guard passt(trust, erwartet: erwartet) else {
            // Ein anderes Zertifikat ist ein anderer Server.
            return (.cancelAuthenticationChallenge, nil)
        }
        return (.useCredential, URLCredential(trust: trust))
    }

    /// Ob das Zertifikat des Servers (das erste der Kette) das erwartete ist.
    static func passt(_ trust: SecTrust, erwartet: String) -> Bool {
        guard let kette = SecTrustCopyCertificateChain(trust) as? [SecCertificate],
              let erstes = kette.first
        else { return false }
        let roh = SecCertificateCopyData(erstes) as Data
        return gleichLang(erwartet, fingerabdruck(roh))
    }
}

// MARK: - Bilder, Wiedergabe und Downloads

/// Welcher Fingerabdruck für welche Gegenstelle gilt — für alles, was nicht
/// über den `APIClient` lädt: Poster und Standbilder, das Bild auf dem
/// Sperrbildschirm, den Film selbst (AVPlayer) und Downloads.
///
/// Vorher prüfte nur der `APIClient` gegen den Fingerabdruck. Bilder liefen
/// über `URLSession.shared` und der Film über AVPlayer, beide mit der
/// üblichen Prüfung des Systems — und die lehnt das selbst ausgestellte
/// Zertifikat eines Heimservers ab. Von unterwegs blieben darum Poster leer
/// und kein Film lief. Abgeschaltet wird die Prüfung auch hier nicht: Für
/// eine Gegenstelle mit Fingerabdruck gilt genau dieses Zertifikat, für
/// jede andere die übliche Prüfung.
public enum Vertrauen {

    private final class Liste: @unchecked Sendable {
        let lock = NSLock()
        var abdruecke: [String: String] = [:]
    }
    private static let liste = Liste()

    /// „host:port", klein geschrieben; ohne Port der übliche des Schemas.
    static func schluessel(host: String, port: Int) -> String { host.lowercased() + ":" + String(port) }

    static func schluessel(_ url: URL) -> String? {
        guard let host = url.host, !host.isEmpty else { return nil }
        let port = url.port ?? (url.scheme?.lowercased() == "http" ? 80 : 443)
        return schluessel(host: host, port: port)
    }

    /// Den Fingerabdruck für den Server unter dieser Adresse festhalten;
    /// nil heisst: dort gilt die übliche Prüfung (auch wenn die Serverliste
    /// für dieselbe Adresse noch einen anderen Eintrag kennt). Der
    /// `APIClient` ruft das beim Festnageln.
    public static func setzen(_ abdruck: String?, fuer url: URL) {
        guard let k = schluessel(url) else { return }
        liste.lock.lock(); defer { liste.lock.unlock() }
        liste.abdruecke[k] = Pinnen.saubern(abdruck) ?? ""
    }

    /// Der erwartete Fingerabdruck für diese Gegenstelle. Nach einem
    /// Neustart der App — ein Download, den das System im Hintergrund
    /// fortsetzt, bevor die Sitzung steht — kommt er aus der Serverliste.
    static func erwartet(host: String, port: Int) -> String? {
        // Ein lokaler Name der Leitung: Es gilt das Zertifikat des Servers dahinter.
        if host.hasPrefix("bobcine-"), let ziel = Leitung.ziel(name: host) { return erwartet(host: ziel.host, port: ziel.port) }
        let k = schluessel(host: host, port: port)
        liste.lock.lock()
        let bekannt = liste.abdruecke[k]
        liste.lock.unlock()
        if let bekannt { return bekannt.isEmpty ? nil : bekannt }
        let alle = TokenStore.shared.server
        if let e = alle.first(where: { $0.fingerabdruck != nil && schluessel($0.adresse) == k }) { return e.fingerabdruck }
        // Von aussen: das Zertifikat, mit dem der Server sich zuletzt auswies.
        return alle.first { $0.zertifikat != nil && $0.zuletztAussen.flatMap(schluessel) == k }?.zertifikat
    }

    /// Ob für die Gegenstelle dieser Adresse ein Fingerabdruck gilt. Auch für
    /// den WebSocket von „Gemeinsam schauen": Ohne den Weg durch die `Leitung`
    /// lehnt das System ihn von unterwegs ab.
    public static func festgenagelt(_ url: URL) -> Bool {
        guard let schema = url.scheme?.lowercased(), schema == "https" || schema == "wss", let host = url.host else { return false }
        return erwartet(host: host, port: url.port ?? 443) != nil
    }

    /// Die Antwort auf eine Rückfrage beim Verbindungsaufbau: für eine
    /// Gegenstelle mit Fingerabdruck genau dieses Zertifikat, sonst die
    /// übliche Prüfung des Systems.
    public static func antwort(auf challenge: URLAuthenticationChallenge)
        -> (URLSession.AuthChallengeDisposition, URLCredential?) {
        let raum = challenge.protectionSpace
        guard raum.authenticationMethod == NSURLAuthenticationMethodServerTrust else {
            return (.performDefaultHandling, nil)
        }
        return Pinnen.antwort(auf: challenge, erwartet: erwartet(host: raum.host, port: raum.port))
    }

    /// Eine Sitzung für Bilder und Ähnliches: derselbe Zwischenspeicher wie
    /// `URLSession.shared`, aber mit dem Fingerabdruck der Gegenstelle.
    public static let sitzung: URLSession = {
        let aufbau = URLSessionConfiguration.default
        aufbau.urlCache = URLCache.shared
        return neueSitzung(aufbau)
    }()

    /// Eine Sitzung, die je Gegenstelle das erwartete Zertifikat prüft.
    static func neueSitzung(_ aufbau: URLSessionConfiguration) -> URLSession {
        URLSession(configuration: aufbau, delegate: Pruefer(), delegateQueue: nil)
    }

    private final class Pruefer: NSObject, URLSessionDelegate, Sendable {
        func urlSession(
            _ session: URLSession,
            didReceive challenge: URLAuthenticationChallenge,
            completionHandler: @escaping @Sendable (URLSession.AuthChallengeDisposition,
                                                    URLCredential?) -> Void
        ) {
            let (art, ausweis) = Vertrauen.antwort(auf: challenge)
            completionHandler(art, ausweis)
        }
    }
}
