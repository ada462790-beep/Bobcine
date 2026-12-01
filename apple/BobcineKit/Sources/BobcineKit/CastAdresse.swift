// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import Foundation

/// Auf einen Chromecast schicken: Wie kommt der Chromecast an den Strom?
///
/// Der Chromecast holt den Film selbst beim Server — iPhone oder iPad sind
/// nur die Fernbedienung. Er braucht dafür eine Adresse, die *er* erreicht.
/// Dieselben Regeln wie im Browser (web/cast.js) und auf Android
/// (bobcine-core, CastAdresse):
///  - eine IP-Adresse im Heimnetz — ein Chromecast kennt keine Namen wie
///    „nas.local"; einen solchen Namen löst das Gerät vorher auf,
///  - oder https mit einem richtigen Namen (das Zertifikat gilt für den
///    Namen, nicht für die IP),
///  - nie von unterwegs: Der Vermittler steht ausserhalb des Netzes, und
///    ein festgenageltes Zertifikat kann der Chromecast nicht prüfen.
/// Geht nichts davon, bleibt Cast aus — mit einem Satz, warum.
public enum CastAdresse {

    /// Wohin der Chromecast soll — oder warum es nicht geht.
    public enum Ergebnis: Equatable, Sendable {
        /// Die Basisadresse, die der Chromecast erreicht: „http://192.168.1.20:8097".
        case im(URL)
        case nicht(String)
    }

    public static var unterwegs: String {
        String(localized: "Auf einen Chromecast schicken geht nur, wenn dein Server im selben Heimnetz erreichbar ist. Von unterwegs (über den Vermittler) kann der Chromecast den Film nicht selbst holen.", bundle: .bobcineKit, locale: .bobcine)
    }

    public static var nichtImNetz: String {
        String(localized: "Der Chromecast findet den Server unter dieser Adresse nicht. Verbinde Bobcine mit der IP-Adresse im Heimnetz, etwa http://192.168.1.20:8097.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Aus der Adresse des Servers die für den Chromecast machen.
    /// `vonUnterwegs`: über den Vermittler mit festgenageltem Zertifikat.
    /// `aufloesen` macht aus einem Namen eine IPv4-Adresse — nil, wenn das
    /// nicht geht (in der App: getaddrinfo, abseits des Hauptfadens).
    public static func fuer(server: URL, vonUnterwegs: Bool,
                            aufloesen: (String) -> String?) -> Ergebnis {
        if vonUnterwegs { return .nicht(unterwegs) }
        guard let host = server.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")),
              !host.isEmpty
        else { return .nicht(nichtImNetz) }
        let schema = server.scheme?.lowercased() ?? "http"
        let basis = server.absoluteString.hasSuffix("/")
            ? URL(string: String(server.absoluteString.dropLast())) ?? server : server

        if istIPv4(host) {
            return imHeimnetz(host) ? .im(basis) : .nicht(nichtImNetz)
        }
        // https mit einem richtigen Namen: Den löst auch der Chromecast auf,
        // und das Zertifikat passt nur zum Namen. Wie im Browser.
        if schema == "https" {
            return richtigerName(host) ? .im(basis) : .nicht(nichtImNetz)
        }
        // http mit einem Namen („nas.local", „bobcine"): selbst auflösen und
        // die IP-Adresse schicken — wenn sie im Heimnetz liegt.
        guard let ip = aufloesen(host), istIPv4(ip), imHeimnetz(ip),
              var teile = URLComponents(url: basis, resolvingAgainstBaseURL: false)
        else { return .nicht(nichtImNetz) }
        teile.host = ip
        return teile.url.map { .im($0) } ?? .nicht(nichtImNetz)
    }

    /// Eine Adresse dieses Servers auf die für den Chromecast umschreiben.
    /// Was nicht mit der Serveradresse beginnt, bleibt, wie es ist.
    public static func umschreiben(_ adresse: URL, server: URL, basis: URL) -> URL {
        let von = server.absoluteString.hasSuffix("/") ? String(server.absoluteString.dropLast()) : server.absoluteString
        let nach = basis.absoluteString.hasSuffix("/") ? String(basis.absoluteString.dropLast()) : basis.absoluteString
        let text = adresse.absoluteString
        guard text.hasPrefix(von) else { return adresse }
        return URL(string: nach + text.dropFirst(von.count)) ?? adresse
    }

    public static func istIPv4(_ s: String) -> Bool {
        let teile = s.split(separator: ".", omittingEmptySubsequences: false)
        return teile.count == 4 && teile.allSatisfy { t in
            !t.isEmpty && t.count <= 3 && t.allSatisfy(\.isASCII) && (Int(t).map { (0...255).contains($0) } ?? false)
        }
    }

    /// 10/8, 172.16/12, 192.168/16 — und 169.254/16 für Netze ohne Router.
    public static func imHeimnetz(_ ipv4: String) -> Bool {
        guard istIPv4(ipv4) else { return false }
        let z = ipv4.split(separator: ".").compactMap { Int($0) }
        let a = z[0], b = z[1]
        return a == 10 || (a == 172 && (16...31).contains(b)) || (a == 192 && b == 168) || (a == 169 && b == 254)
    }

    /// Ein Name, den auch der Chromecast über DNS findet — mit Punkt, und
    /// nicht nur im Heimnetz bekannt (.local, .lan, .home, .internal).
    static func richtigerName(_ host: String) -> Bool {
        let h = host.lowercased()
        guard h.contains(".") else { return false }
        return ![".local", ".lan", ".home", ".internal"].contains { h.hasSuffix($0) }
    }
}

public extension DeviceProfile {
    /// Ein Chromecast mit dem Standard-Empfänger von Google: H.264 bis
    /// 1080p, AAC und MP3, als HLS. Neuere Geräte können mehr — aber welches
    /// gerade dran ist, verrät die Sitzung nicht verlässlich, und ein
    /// schwarzes Bild auf dem Fernseher ist schlimmer als einmal zu viel
    /// umgewandelt. Wie im Browser und auf Android.
    static let chromecast = DeviceProfile(
        name: "Chromecast", kind: "tv", // sprache: fest
        codecs: ["h264"], containers: ["mp4", "hls"], audio: ["aac", "mp3"],
        maxHeight: 1080, hdr: false)
}
