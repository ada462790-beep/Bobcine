// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Bobcine Plus und Pro (Server: api/lizenz.go, Stufen in
// internal/lizenz/stufen.go).
//
// iPhone, iPad und Apple TV zeigen zu einer gesperrten Funktion nur einen
// neutralen Satz (`BobcineError.abgelehnt` mit `plus_noetig`/`pro_noetig`,
// HTTP 402) — ohne Preis, ohne Link, ohne Kaufknopf: Die Regeln des App
// Store erlauben keinen Verweis auf einen Kauf ausserhalb der App. Den
// Schlüssel eintragen geht nur in der Verwaltung am Mac.

/// GET /lizenz: welche Stufe gilt und welche Funktion frei ist.
public struct LizenzKurz: Decodable, Sendable {
    /// Ist die Paywall aus (Vorgabe), ist alles frei.
    public let paywall: Bool
    /// gratis, plus oder pro.
    public let stufe: String
    public let ultimate: Bool
    public let kulanz: Bool?
    public let preiseUrl: String?
    /// Funktion → nötige Stufe (plus/pro).
    public let funktionen: [String: String]
    /// Funktion → jetzt verfügbar.
    public let frei: [String: Bool]
    public let grenzen: [String: Int]?
    public let profile: LizenzProfile?

    /// Ist Funktion `f` gerade gesperrt?
    public func gesperrt(_ f: String) -> Bool { paywall && frei[f] == false }
}

/// Wie viele Profile es gibt und wie viele die Stufe erlaubt (0 = unbegrenzt).
public struct LizenzProfile: Decodable, Sendable, Equatable {
    public let anzahl: Int
    public let grenze: Int
}

/// Die eingetragene Lizenz, wie die Verwaltung sie sieht.
public struct LizenzDaten: Decodable, Sendable {
    public let id: String
    public let stufe: String
    public let ausgestellt: Date
    /// nil = ohne Ablauf.
    public let gueltigBis: Date?
    /// An die Server-Kennung dieses Servers gebunden.
    public let gebunden: Bool
    public let ultimate: Bool
}

/// GET/PUT /admin/lizenz: der ganze Stand für die Verwaltung.
public struct LizenzStand: Decodable, Sendable {
    public let paywall: Bool
    public let stufe: String
    public let ultimate: Bool
    public let kulanz: Bool?
    public let preiseUrl: String?
    public let funktionen: [String: String]
    public let frei: [String: Bool]
    public let profile: LizenzProfile?
    public let automatisch: Bool
    public let erneuernMoeglich: Bool
    public let serverKennung: String
    public let platzhalter: Bool
    public let abgelaufen: Bool
    public let kulanzBis: Date?
    /// Kennung, wenn der eingetragene Schlüssel nicht (mehr) gilt:
    /// unterschrift, anderer_server, format, fassung, pruefschluessel.
    public let fehler: String?
    public let lizenz: LizenzDaten?
}

extension APIClient {
    /// Stufe und freie Funktionen — für alle Profile.
    public func lizenz() async throws -> LizenzKurz { try await get("/lizenz") }

    /// Der Stand für die Verwaltung (Mac).
    public func adminLizenz() async throws -> LizenzStand { try await get("/admin/lizenz") }

    /// Einen Schlüssel eintragen — nur der Besitzer. Der Server prüft ihn
    /// offline; ein falscher kommt als `BobcineError.server` mit Meldung.
    public func adminLizenzSetzen(_ schluessel: String) async throws -> LizenzStand {
        struct Body: Encodable { let schluessel: String }
        return try await send("PUT", "/admin/lizenz", body: Body(schluessel: schluessel))
    }

    /// Den Schlüssel entfernen — zurück auf Gratis, nichts wird gelöscht.
    public func adminLizenzEntfernen() async throws {
        _ = try await request("DELETE", "/admin/lizenz")
    }

    /// „Automatisch verlängern": höchstens einmal am Tag, nur kurz vor dem
    /// Ablauf, gesendet wird nur die Lizenz-ID.
    public func adminLizenzAutomatisch(_ an: Bool) async throws -> LizenzStand {
        struct Body: Encodable { let an: Bool }
        return try await send("PUT", "/admin/lizenz/automatisch", body: Body(an: an))
    }
}

extension BobcineError {
    /// Gehört der Fehler zu einer fehlenden Stufe (HTTP 402)?
    public var stufeNoetig: Bool {
        code == APIClient.plusNoetig || code == APIClient.proNoetig
    }
}

extension APIClient {
    /// Die Kennungen des Servers für „gehört zu Plus/Pro" (HTTP 402).
    public static let plusNoetig = "plus_noetig"  // sprache: fest (Kennung des Servers)
    public static let proNoetig = "pro_noetig"    // sprache: fest (Kennung des Servers)
}
