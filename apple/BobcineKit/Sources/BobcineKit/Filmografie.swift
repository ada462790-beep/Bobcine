// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Weitere Filme und Serien einer Person (Issue #9): Was sie laut TMDb
// sonst noch gespielt hat und was in der Mediathek fehlt — blass gezeigt,
// nicht abspielbar, aber zu wünschen. Wie im Browser (app.js:
// personWeitereHtml) und auf dem Server (api/person_filmografie.go).

/// Die Antwort von `GET /persons/{name}/filmografie`. Ohne TMDb-Schlüssel
/// ist `verfuegbar` falsch und beide Listen sind leer.
public struct Filmografie: Decodable, Sendable {
    public let verfuegbar: Bool
    /// Titel der Filmografie, die in der Mediathek stehen — auch solche,
    /// bei denen die Person in der gespeicherten Besetzung fehlt.
    public let vorhanden: [Item]
    /// Was fehlt, das Neueste zuerst.
    public let fehlend: [FilmografieTitel]

    public init(verfuegbar: Bool = false, vorhanden: [Item] = [], fehlend: [FilmografieTitel] = []) {
        self.verfuegbar = verfuegbar
        self.vorhanden = vorhanden
        self.fehlend = fehlend
    }

    private enum CodingKeys: String, CodingKey {
        case verfuegbar, vorhanden, fehlend
    }

    /// Nachsichtig: Ein unlesbarer Eintrag fällt weg, nicht die ganze Liste.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        verfuegbar = (try? c.decodeIfPresent(Bool.self, forKey: .verfuegbar)) ?? false
        let da = (try? c.decodeIfPresent([Nachsichtig<Item>].self, forKey: .vorhanden)) ?? []
        vorhanden = da.compactMap { $0.wert }
        let weg = (try? c.decodeIfPresent([Nachsichtig<FilmografieTitel>].self, forKey: .fehlend)) ?? []
        fehlend = weg.compactMap { $0.wert }
    }
}

/// Ein Film oder eine Serie aus der Filmografie, der in der Mediathek
/// fehlt. Die Angaben zum Titel selbst stehen in `film` — so zeigt ihn
/// dieselbe Karte wie einen fehlenden Film einer Reihe.
public struct FilmografieTitel: Decodable, Identifiable, Hashable, Sendable {
    /// „movie" oder „series".
    public let art: String
    public let film: FehlenderFilm
    public let rolle: String
    /// Nur bei Serien: in wie vielen Folgen (0 = unbekannt).
    public let folgen: Int

    public init(art: String, film: FehlenderFilm, rolle: String = "", folgen: Int = 0) {
        self.art = art
        self.film = film
        self.rolle = rolle
        self.folgen = folgen
    }

    private enum CodingKeys: String, CodingKey {
        case art, rolle, folgen
    }

    public init(from decoder: Decoder) throws {
        film = try FehlenderFilm(from: decoder)
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let a = (try? c.decodeIfPresent(String.self, forKey: .art)) ?? "movie"
        art = a == "series" ? "series" : "movie"
        rolle = (try? c.decodeIfPresent(String.self, forKey: .rolle)) ?? ""
        folgen = (try? c.decodeIfPresent(Int.self, forKey: .folgen)) ?? 0
    }

    /// „movie:123" — Filme und Serien zählen bei TMDb getrennt.
    public var id: String { "\(art):\(film.tmdbId)" }

    /// Derselbe Titel mit einem anderen Wunsch — gleich nach dem Wünschen.
    public func mit(wunsch: WunschStand?) -> FilmografieTitel {
        FilmografieTitel(art: art, film: film.mit(wunsch: wunsch), rolle: rolle, folgen: folgen)
    }

    /// „als Mara · 12 Folgen" — leer ohne Rolle und Folgen.
    public var rollenZeile: String {
        var teile: [String] = []
        let r = rolle.trimmingCharacters(in: .whitespaces)
        if !r.isEmpty {
            teile.append(String(localized: "als \(r)", bundle: .bobcineKit, locale: .bobcine))
        }
        if art == "series", folgen > 0 {
            teile.append(String(localized: "\(folgen) Folgen", bundle: .bobcineKit, locale: .bobcine))
        }
        return teile.joined(separator: " · ")
    }
}
