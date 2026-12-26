// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Vorbereitete Downloads: statt der Originaldatei eine kleinere Stufe
// (1080p, 720p, 480p — nie grösser als das Original), die der Server
// vorher umwandelt. „Dringend" heisst sofort, „hat Zeit" nachts. Ist die
// Datei fertig, lädt `Downloads` sie wie jede andere über die
// Hintergrund-Sitzung und räumt sie danach beim Server weg.
//
// Jedes Profil sieht beim Server nur seine eigenen Aufträge.

/// Eine Qualität aus `download/info`.
public struct DownloadStufe: Codable, Sendable, Hashable, Identifiable {
    public let id: String
    public let hoehe: Int?
    /// Geschätzt, in Bytes.
    public let groesse: Int64?
    public let groesseHevc: Int64?

    public static let original = "original" // sprache: fest

    public init(id: String, hoehe: Int?, groesse: Int64?, groesseHevc: Int64? = nil) {
        self.id = id
        self.hoehe = hoehe
        self.groesse = groesse
        self.groesseHevc = groesseHevc
    }

    public var istOriginal: Bool { id == Self.original }

    /// Die Grösse, mit der ein Apple-Gerät rechnen kann: Es spielt HEVC,
    /// darum die kleinere Schätzung, wenn es eine gibt.
    public var erwartet: Int64 { groesseHevc ?? groesse ?? 0 }
}

extension DownloadDatei {
    /// Spielt dieses Gerät die Originaldatei ohne Server? Der Player des
    /// Systems (AVPlayer) öffnet nur MP4 und Verwandte. Beim Streamen packt
    /// der Server eine MKV-Datei um — im Flugzeug tut das niemand.
    public var originalSpielbar: Bool {
        ["mp4", "m4v", "mov"].contains((dateiname as NSString).pathExtension.lowercased())
    }

    /// Die Endung in Grossbuchstaben, für Hinweise: „MKV".
    public var format: String { (dateiname as NSString).pathExtension.uppercased() }

    /// Was sich von dieser Datei zum Mitnehmen wählen lässt: das Original,
    /// wenn es hier ohne Server läuft, und was der Server vorbereiten kann
    /// (immer MP4). Leer: Damit wäre nichts anzufangen.
    public func waehlbar(vorbereiten: Bool) -> [DownloadStufe] {
        let original = stufen?.first(where: \.istOriginal)
            ?? DownloadStufe(id: DownloadStufe.original, hoehe: hoehe, groesse: groesse)
        return (originalSpielbar ? [original] : [])
            + (vorbereiten ? (stufen ?? []).filter { !$0.istOriginal } : [])
    }
}

/// Ein Auftrag beim Server: GET /downloads/{id}.
public struct DownloadAuftrag: Codable, Sendable, Equatable, Identifiable {
    public enum Zustand: String, Codable, Sendable {
        case wartet, laeuft, fertig, fehler
    }

    public let id: String
    public let fileId: String
    public let itemId: String
    public let stufe: String
    public let dringend: Bool
    public let zustand: Zustand
    public let prozent: Int
    public let groesse: Int64
    public let dateiname: String
    /// Wo die fertige Datei liegt — ab dem Server, mit /api/v1.
    public let adresse: String?
    public let fehler: String?
}

/// POST /downloads
struct DownloadBestellung: Encodable {
    let fileId: String
    let stufe: String
    let dringend: Bool
    let codecs: [String]
    let container: String
}

extension APIClient {
    /// Eine kleinere Fassung beim Server bestellen. Apple-Geräte spielen
    /// HEVC und MP4 — so wird die Datei am kleinsten.
    public func downloadBestellen(fileId: String, stufe: String, dringend: Bool) async throws -> DownloadAuftrag {
        try await send("POST", "/downloads", body: DownloadBestellung(
            fileId: fileId, stufe: stufe, dringend: dringend, codecs: ["h264", "hevc"], container: "mp4"))
    }

    /// Der Stand eines Auftrags; nil, wenn es ihn beim Server nicht mehr gibt.
    public func downloadAuftrag(id: String) async throws -> DownloadAuftrag? {
        do {
            return try await get("/downloads/\(id)") as DownloadAuftrag
        } catch BobcineError.server(_, 404) {
            return nil
        }
    }

    /// Abbrechen oder die fertige Datei beim Server wegräumen.
    public func downloadAuftragLoeschen(id: String) async throws {
        _ = try await request("DELETE", "/downloads/\(id)")
    }

    /// Die Anfrage für die fertige Datei — mit dem Token im Kopf, für die
    /// Hintergrund-Sitzung.
    public func vorbereitetAnfrage(_ auftrag: DownloadAuftrag) -> URLRequest? {
        guard let a = auftrag.adresse, a.hasPrefix("/api/v1/") else { return nil }
        var req = URLRequest(url: adresse(String(a.dropFirst("/api/v1".count))))
        if let token { req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization") }
        return req
    }
}
