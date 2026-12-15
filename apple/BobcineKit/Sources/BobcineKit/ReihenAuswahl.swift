// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Filmreihen suchen, filtern und sortieren — wie im Browser
// (sammlungen.js: reihenAuswahl, reiheStand). Reine Funktionen, damit sie
// sich ohne Netz und ohne Oberfläche prüfen lassen.

/// Wie vollständig eine Filmreihe ist. Der Server schickt `teileGesamt`
/// (vorhandene und für das Profil fehlende Filme), sobald TMDb die Teile
/// genannt hat; sonst ist der Stand unbekannt.
public struct ReihenStand: Hashable, Sendable {
    public let bekannt: Bool
    public let vorhanden: Int
    public let gesamt: Int

    public init(anzahl: Int, teileGesamt: Int?) {
        let n = max(anzahl, 0)
        let g = teileGesamt ?? 0
        vorhanden = n
        if g > 0 {
            bekannt = true
            gesamt = max(g, n)
        } else {
            bekannt = false
            gesamt = n
        }
    }

    /// Wie viele Filme fehlen — 0, wenn unbekannt oder vollständig.
    public var fehlt: Int { bekannt ? max(gesamt - vorhanden, 0) : 0 }

    /// Anteil für die feine Linie unter der Karte (0…1), 0 wenn unbekannt.
    public var anteil: Double {
        guard bekannt, gesamt > 0 else { return 0 }
        return Double(vorhanden) / Double(gesamt)
    }
}

public enum ReihenAuswahl {
    /// Alle, nur unvollständige oder nur vollständige Reihen.
    public enum Filter: String, CaseIterable, Sendable, Identifiable {
        case alle, offen, voll
        public var id: String { rawValue }
        public var name: String {
            switch self {
            case .alle: String(localized: "Alle", bundle: .bobcineKit, locale: .bobcine)
            case .offen: String(localized: "Unvollständig", bundle: .bobcineKit, locale: .bobcine)
            case .voll: String(localized: "Vollständig", bundle: .bobcineKit, locale: .bobcine)
            }
        }
    }

    /// Die Sortierungen; „Unvollständig zuerst" nur bei Filmreihen.
    public enum Sortierung: String, CaseIterable, Sendable, Identifiable {
        case name, neu, anzahl, offen
        public var id: String { rawValue }
        public var name: String {
            switch self {
            case .name: String(localized: "A–Z", bundle: .bobcineKit, locale: .bobcine)
            case .neu: String(localized: "Zuletzt hinzugefügt", bundle: .bobcineKit, locale: .bobcine)
            case .anzahl: String(localized: "Anzahl Filme", bundle: .bobcineKit, locale: .bobcine)
            case .offen: String(localized: "Unvollständig zuerst", bundle: .bobcineKit, locale: .bobcine)
            }
        }
    }

    /// Wo die Sortierung auf diesem Gerät steht (wie im Browser je Gerät).
    public static let sortSchluessel = "bobcine.reihenSort"

    /// Die gemerkte Sortierung, sonst A–Z.
    public static func sortierung(_ gemerkt: String?) -> Sortierung {
        Sortierung(rawValue: gemerkt ?? "") ?? .name
    }

    /// Ob es den Filter überhaupt gibt: nur, wenn der Server für
    /// mindestens eine Reihe sagen kann, ob sie vollständig ist.
    public static func mitStand(_ reihen: [Reihe]) -> Bool {
        reihen.contains { $0.stand.bekannt }
    }

    /// Klein, ohne Akzente — „Amélie" findet man mit „amelie".
    static func klein(_ text: String) -> String {
        text.folding(options: [.diacriticInsensitive, .caseInsensitive], locale: nil).lowercased()
    }

    /// Gefiltert und sortiert. Der Name zählt, aber auch die Titel darin —
    /// „Matrix Reloaded" findet die Matrix-Reihe.
    public static func auswahl(_ reihen: [Reihe], suche: String = "", filter: Filter = .alle,
                               sortierung: Sortierung = .name) -> [Reihe] {
        let worte = klein(suche).split(whereSeparator: { $0.isWhitespace }).map(String.init)
        let passend = reihen.filter { r in
            if !worte.isEmpty {
                let heu = klein(([r.name] + r.items.map(\.title)).joined(separator: " "))
                if !worte.allSatisfy({ heu.contains($0) }) { return false }
            }
            let st = r.stand
            switch filter {
            case .alle: return true
            case .offen: return st.bekannt && st.fehlt > 0
            case .voll: return st.bekannt && st.fehlt == 0
            }
        }
        func vorName(_ a: Reihe, _ b: Reihe) -> Bool {
            a.name.localizedStandardCompare(b.name) == .orderedAscending
        }
        return passend.sorted { a, b in
            switch sortierung {
            case .name:
                return vorName(a, b)
            case .neu:
                let x = a.zuletztNeu ?? 0, y = b.zuletztNeu ?? 0
                return x != y ? x > y : vorName(a, b)
            case .anzahl:
                return a.anzahl != b.anzahl ? a.anzahl > b.anzahl : vorName(a, b)
            case .offen:
                let x = a.stand.fehlt > 0 ? 0 : 1, y = b.stand.fehlt > 0 ? 0 : 1
                return x != y ? x < y : vorName(a, b)
            }
        }
    }
}
