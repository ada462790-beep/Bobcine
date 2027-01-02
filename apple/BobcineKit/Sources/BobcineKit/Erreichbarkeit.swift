// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Was die Apps tun, wenn der Server nicht antwortet.
//
// Das System wartet auf eine Antwort bis zu 60 Sekunden — und wenn Pakete
// einfach verschwinden (unterwegs mit der Adresse von zu Hause, das NAS aus),
// auch wirklich so lange. Bei mehreren Anfragen hintereinander drehte sich das
// Rad minutenlang. Darum zwei Dinge:
//
//   - Dauert eine Anfrage länger als `Wacht.ersteFrage`, fragt der Client
//     nebenher /hello. Kommt dort auch nichts, scheitert die Anfrage gleich
//     als „nicht erreichbar". Antwortet /hello, ist der Server da und nur
//     langsam: dann wird weiter gewartet.
//   - Die Sitzung zeigt nach `Wacht.geduld` eine klare Seite statt des Rads,
//     versucht es im Hintergrund weiter und geht von selbst hinein, sobald
//     der Server antwortet.

enum Wacht {
    /// So lange darf eine Anfrage dauern, bevor /hello gefragt wird.
    static let ersteFrage: TimeInterval = 2
    /// So lange hat /hello Zeit.
    static let halloFrist: TimeInterval = 2.5
    /// Dasselbe unter einer Adresse im Internet: Eine neue Verbindung über ein
    /// Mobilnetz zu einem kleinen NAS braucht manchmal so lange, und wer hier
    /// zu früh aufgibt, bricht eine Anfrage ab, die der Server gerade
    /// beantwortet.
    static let halloFristAussen: TimeInterval = 2.5
    /// Der Server ist da, aber langsam: so oft wird wieder gefragt.
    static let weitereFrage: TimeInterval = 8
    /// So lange dreht sich beim Verbinden nur das Rad.
    static let geduld: TimeInterval = 4

    /// Die Pausen zwischen zwei Versuchen, sich neu zu verbinden. Geht an
    /// einen Server, der gerade nicht antwortet, und hört auf, sobald er es
    /// tut — weckt also keine Platten.
    static func pause(_ versuch: Int) -> TimeInterval {
        let stufen: [TimeInterval] = [2, 3, 5, 5, 5, 5, 8, 8, 10, 10, 15]
        return versuch < stufen.count ? stufen[max(0, versuch)] : 20
    }
}

/// „Dein Server ist nicht erreichbar" — welcher, was versucht wurde, und ob
/// gerade wieder gesucht wird.
public struct Unerreichbar: Equatable, Sendable {
    /// Ein Weg zum Server und was dabei herauskam.
    public struct Versuch: Equatable, Sendable, Identifiable {
        public let adresse: String
        /// Über die Adresse von aussen statt der zu Hause.
        public let aussen: Bool
        /// In wenigen Worten; nil: läuft noch.
        public let grund: String?
        public var id: String { (aussen ? "a" : "h") + adresse }

        public init(adresse: String, aussen: Bool, grund: String?) {
            self.adresse = adresse
            self.aussen = aussen
            self.grund = grund
        }
    }

    public var name: String
    public var versuche: [Versuch]
    /// Das Gerät selbst hat kein Netz.
    public var ohneNetz = false
    /// Es gibt Netz, aber das System lehnt die Verbindung ins Heimnetz ab:
    /// Bobcine darf nicht ins lokale Netzwerk.
    public var lokalGesperrt = false
    /// Ein Versuch läuft gerade.
    public var sucht = false

    public init(name: String, versuche: [Versuch], ohneNetz: Bool = false, sucht: Bool = false) {
        self.name = name
        self.versuche = versuche
        self.ohneNetz = ohneNetz
        self.sucht = sucht
    }

    /// „Kein Netz" bei einer Adresse im Heimnetz, obwohl das Gerät eins hat:
    /// So meldet das System die fehlende Erlaubnis fürs lokale Netzwerk.
    static func nichtErlaubt(_ fehler: any Error, _ url: URL, netzDa: Bool) -> Bool {
        guard netzDa, Session.imHeimnetz(url), case .unreachable(let u)? = fehler as? BobcineError else { return false }
        return (u as? URLError)?.code == .notConnectedToInternet
    }

    public static var lokalHinweis: String {
        String(localized: "Hat das Gerät gefragt, ob Bobcine im lokalen Netzwerk suchen darf? Dann braucht es „Erlauben“ — nachträglich in den Einstellungen unter Datenschutz & Sicherheit › Lokales Netzwerk.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Warum es nicht klappte, für Menschen.
    static func grund(_ fehler: any Error) -> String {
        var innen = fehler
        if case .unreachable(let u)? = fehler as? BobcineError { innen = u }
        guard let u = innen as? URLError else { return Session.text(fehler) }
        switch u.code {
        case .cannotFindHost, .dnsLookupFailed:
            return String(localized: "Name nicht gefunden", bundle: .bobcineKit, locale: .bobcine)
        case .notConnectedToInternet, .dataNotAllowed, .internationalRoamingOff:
            return String(localized: "kein Netz", bundle: .bobcineKit, locale: .bobcine)
        case .cannotConnectToHost, .networkConnectionLost:
            return String(localized: "keine Verbindung", bundle: .bobcineKit, locale: .bobcine)
        case .secureConnectionFailed, .serverCertificateUntrusted, .serverCertificateHasBadDate,
             .serverCertificateHasUnknownRoot, .serverCertificateNotYetValid, .clientCertificateRejected:
            return String(localized: "keine sichere Verbindung", bundle: .bobcineKit, locale: .bobcine)
        default:
            return String(localized: "keine Antwort", bundle: .bobcineKit, locale: .bobcine)
        }
    }
}

extension APIClient {
    /// Ein Dienst vor dem Server (Vermittler, Proxy) sagt, dass der Server
    /// dahinter fehlt: 502, 503 oder 504 ohne die Antwort von Bobcine. Die
    /// eigenen Meldungen des Servers kommen als JSON mit „error".
    nonisolated static func nurDavor(_ status: Int, _ daten: Data) -> Bool {
        guard [502, 503, 504].contains(status) else { return false }
        return ((try? JSONSerialization.jsonObject(with: daten)) as? [String: Any])?["error"] == nil
    }

    /// Eine Anfrage schicken und dabei wachen: Lässt die Antwort auf sich
    /// warten, zeigt /hello, ob der Server überhaupt da ist.
    func bewacht(_ anfrage: URLRequest, ueber sitzung: URLSession) async throws -> (Data, URLResponse) {
        try await withThrowingTaskGroup(of: (Data, URLResponse).self) { gruppe in
            gruppe.addTask { try await Leitung.laden(anfrage, ueber: sitzung) }
            gruppe.addTask {
                var pause = Wacht.ersteFrage
                while true {
                    try await Task.sleep(for: .seconds(pause))
                    guard await self.istDa() else { throw URLError(.timedOut) }
                    pause = Wacht.weitereFrage
                }
            }
            defer { gruppe.cancelAll() }
            guard let antwort = try await gruppe.next() else { throw URLError(.unknown) }
            return antwort
        }
    }

    /// Mit Frist auch im Ganzen: Die des Systems zählt nur die Pausen
    /// zwischen zwei Päckchen.
    nonisolated static func begrenzt(_ anfrage: URLRequest, ueber sitzung: URLSession,
                                     frist: TimeInterval?, direkt: Bool = false, art: Leitung.Art = .anfragen) async throws -> (Data, URLResponse) {
        // `direkt`: eine Probe unter genau dieser Adresse, ohne `Leitung`.
        guard let frist else {
            return direkt ? try await sitzung.data(for: anfrage) : try await Leitung.laden(anfrage, ueber: sitzung, art)
        }
        return try await withThrowingTaskGroup(of: (Data, URLResponse).self) { gruppe in
            gruppe.addTask {
                direkt ? try await sitzung.data(for: anfrage) : try await Leitung.laden(anfrage, ueber: sitzung, art)
            }
            gruppe.addTask {
                try await Task.sleep(for: .seconds(frist + 1))
                throw URLError(.timedOut)
            }
            defer { gruppe.cancelAll() }
            guard let antwort = try await gruppe.next() else { throw URLError(.unknown) }
            return antwort
        }
    }

    /// Antwortet unter der jetzigen Adresse ein Server? Ohne Token, mit
    /// kurzer Frist und über eine eigene Leitung — hinter hängenden Bildern
    /// stünde die Frage sonst selbst an.
    public func istDa() async -> Bool {
        if let pruefung { return await pruefung.value }
        let frist = Leitung.noetig(baseURL) ? Wacht.halloFristAussen : Wacht.halloFrist
        let anfrage: URLRequest = {
            var a = URLRequest(url: url("/hello"))
            a.timeoutInterval = frist
            a.cachePolicy = .reloadIgnoringLocalCacheData
            return a
        }()
        let sitzung = probenSitzung()
        let neu = Task<Bool, Never> {
            guard let (daten, antwort) = try? await Self.begrenzt(anfrage, ueber: sitzung, frist: frist - 1, art: .probe),
                  let status = (antwort as? HTTPURLResponse)?.statusCode else { return false }
            return !Self.nurDavor(status, daten)
        }
        pruefung = neu
        let da = await neu.value
        pruefung = nil
        return da
    }
}
