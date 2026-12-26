// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// „Zuletzt gesucht" auf der Seite „Suchen".
//
// Bleibt auf diesem Gerät: je Server und Profil eine kurze Liste in den
// UserDefaults. Sie geht nie an den Server und steht in keinem Protokoll.
// Wer sich abmeldet, den Server entfernt oder das Konto löscht, nimmt sie mit
// (Session.signOutLocally, serverEntfernen).
//
// Regeln, in allen Apps und im Browser gleich: höchstens zehn, die neueste
// zuerst, keine doppelten (ohne Gross/klein), und nur, was wirklich gesucht
// wurde — Eingabetaste oder ein geöffneter Treffer, nicht jede Taste.

/// Die Liste selbst, ohne Speicher — so lässt sie sich prüfen.
public struct Suchverlauf: Equatable, Sendable {
    public static let hoechstens = 10
    /// Länger ist keine Suche, sondern ein Versehen aus der Zwischenablage.
    static let laengste = 100

    public private(set) var eintraege: [String]

    public init(_ eintraege: [String] = []) {
        self.eintraege = []
        // Von hinten einfügen: So gelten für Gespeichertes dieselben Regeln.
        for text in eintraege.reversed() { merken(text) }
    }

    public var leer: Bool { eintraege.isEmpty }

    /// Neu oder schon da: steht danach zuoberst.
    public mutating func merken(_ text: String) {
        let sauber = Self.sauber(text)
        guard !sauber.isEmpty else { return }
        entfernen(sauber)
        eintraege.insert(sauber, at: 0)
        if eintraege.count > Self.hoechstens { eintraege.removeLast(eintraege.count - Self.hoechstens) }
    }

    public mutating func entfernen(_ text: String) {
        let k = Self.sauber(text).lowercased()
        eintraege.removeAll { $0.lowercased() == k }
    }

    public mutating func leeren() { eintraege = [] }

    /// Mehrfache Leerzeichen und Umbrüche zu einem, die Ränder weg.
    static func sauber(_ text: String) -> String {
        String(text.split(whereSeparator: \.isWhitespace).joined(separator: " ").prefix(laengste))
    }
}

/// Wo die Listen liegen: je Server und Profil eine.
public enum SuchverlaufSpeicher {
    static let vorsatz = "bobcine.suchverlauf."

    static func schluessel(serverId: String, accountId: String) -> String {
        vorsatz + serverId + "." + accountId
    }

    public static func laden(serverId: String, accountId: String,
                             aus speicher: UserDefaults = .standard) -> Suchverlauf {
        Suchverlauf(speicher.stringArray(forKey: schluessel(serverId: serverId, accountId: accountId)) ?? [])
    }

    public static func sichern(_ verlauf: Suchverlauf, serverId: String, accountId: String,
                               in speicher: UserDefaults = .standard) {
        let k = schluessel(serverId: serverId, accountId: accountId)
        if verlauf.leer { speicher.removeObject(forKey: k) } else { speicher.set(verlauf.eintraege, forKey: k) }
    }

    /// Alles, was auf diesem Gerät bei einem Server gesucht wurde — von
    /// jedem Profil. Angemeldet ist je Server immer nur eins; nach dem
    /// Abmelden soll keins etwas zurücklassen.
    public static func vergessen(serverId: String, in speicher: UserDefaults = .standard) {
        let anfang = vorsatz + serverId + "."
        for k in speicher.dictionaryRepresentation().keys where k.hasPrefix(anfang) {
            speicher.removeObject(forKey: k)
        }
    }
}

extension Startseite {
    /// „Empfohlen" auf der leeren Suchseite: aus den Reihen der Startseite
    /// „Für dich", sonst „Gut bewertet", sonst „Neu dazugekommen".
    public static func empfohlen(_ rows: [HomeRow], hoechstens: Int = 12) -> [Item] {
        for key in ["fuerdich", "top", "new"] {
            if let reihe = rows.first(where: { $0.key == key && !$0.items.isEmpty }) {
                return Array(reihe.items.prefix(hoechstens))
            }
        }
        return []
    }
}
