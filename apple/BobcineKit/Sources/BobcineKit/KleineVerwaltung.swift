// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Die kleine Verwaltung am iPhone: Zustand des Servers, Updates, Mediathek
// prüfen, Protokoll und Wünsche. Alles Weitere bleibt am Computer. Der Server
// lässt am Handy nur diese Wege zu und verlangt dort immer einen Code (die
// Verwaltungssperre, sonst PIN oder Passwort des Profils).
//
// Hier steht, was ohne Oberfläche zu entscheiden ist — geprüft in
// KleineVerwaltungTests.

public enum KleineVerwaltung {

    /// Ab dieser Fassung kennt der Server die kleine Verwaltung.
    public static let abVersion = "0.1.71"

    /// Sagt dieser Fehler, dass es sie hier nicht gibt? Ein älterer Server
    /// weist jedes Handy mit dieser Kennung ab.
    public static func fehlt(_ error: any Error) -> Bool {
        (error as? BobcineError)?.code == "verwaltung_nur_desktop"
    }

    /// Das Profil hat weder PIN noch Passwort — ohne geht es nicht.
    public static func brauchtSchutz(_ error: any Error) -> Bool {
        (error as? BobcineError)?.code == "profil_sperre_fehlt"
    }

    /// Wie viele Wiedergaben laufen — so grob, wie der Server es sagt (er
    /// rundet ab, damit niemand daraus liest, wann jemand schaut).
    public static func wiedergaben(_ anzahl: Int) -> String {
        anzahl <= 0 ? String(localized: "keine", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "mind. \(anzahl)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Wann zuletzt nach neuen Dateien gesehen wurde: die jüngste Prüfung
    /// über alle Bibliotheken. nil: noch nie.
    public static func letztePruefung(_ bibliotheken: [Library]) -> Date? {
        bibliotheken.compactMap(\.scannedAt).max()
    }

    /// Wie weit die laufende Prüfung ist, über alle Bibliotheken — nil,
    /// solange der Server noch keine Zahl hat.
    public static func anteil(_ bibliotheken: [Library]) -> Double? {
        let laufend = bibliotheken.compactMap(\.stand).filter { $0.laeuft && $0.gesamt > 0 }
        let gesamt = laufend.reduce(0) { $0 + Double($1.gesamt) }
        guard gesamt > 0 else { return nil }
        return min(1, max(0, laufend.reduce(0) { $0 + Double($1.fertig) } / gesamt))
    }

    /// Das Protokoll als Text, die neueste Zeile zuerst — zum Teilen und
    /// Sichern. Zeiten nach ISO 8601, damit sie überall lesbar bleiben.
    public static func protokollText(_ zeilen: [LogLine]) -> String {
        let form = ISO8601DateFormatter()
        return zeilen.map { z in
            [form.string(from: z.at), z.level.uppercased(), z.area, z.message]
                .filter { !$0.isEmpty }.joined(separator: "  ")
        }.joined(separator: "\n") + (zeilen.isEmpty ? "" : "\n")
    }
}

/// Wie sich dieser Server aktualisieren lässt.
public enum UpdateWeg: Equatable, Sendable {
    /// Nicht von hier — die Anleitung des Servers sagt, wo.
    case vonHand
    /// Im Container über den Aktualisierer; der Server verlangt den Code.
    case container
    /// Der Server tauscht sich selbst aus.
    case selbst
}

extension UpdateStand {
    public var weg: UpdateWeg {
        if let paket, !paket.isEmpty { return .vonHand }
        if container { return perAktualisierer ? .container : .vonHand }
        return .selbst
    }

    /// Ging die letzte Aktualisierung schief, seit `seit`? Dann der Grund.
    public func fehlgeschlagen(seit: Date) -> String? {
        guard !laeuft else { return nil }
        if let code = aktualisiererFehler { return AktualisiererStand.fehlerText(code) }
        // Der Server schreibt ganze Sekunden: ein wenig Spiel.
        guard let letzte = protokoll?.first, letzte.ergebnis == "fehler",
              letzte.at > seit.addingTimeInterval(-5) else { return nil }
        return letzte.notiz.flatMap { $0.isEmpty ? nil : $0 } ?? letzte.ergebnisText
    }
}

/// GET /admin/wishes
struct AdminWuensche: Decodable {
    let wishes: [Nachsichtig<Wish>]?
}

extension APIClient {
    /// Alle Wünsche, die diese Verwaltung sieht.
    public func adminWuensche() async throws -> [Wish] {
        let a: AdminWuensche = try await get("/admin/wishes")
        return (a.wishes ?? []).compactMap(\.wert)
    }
}
