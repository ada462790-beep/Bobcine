// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import Foundation

// Filmreihen vollständig (Issue #3): Neben den Filmen der Mediathek
// schickt der Server die übrigen Filme der TMDb-Sammlung mit — blass
// gezeigt, nicht abspielbar, aber zu wünschen.

// MARK: - Ein fehlender Film

/// Wie es um den Wunsch nach einem fehlenden Film steht: Kennung und
/// Zustand wie bei den Wünschen (open | working | done | declined).
public struct WunschStand: Codable, Hashable, Sendable {
    public let id: String
    public let state: String

    public init(id: String, state: String) {
        self.id = id
        self.state = state
    }

    /// Aus der Antwort aufs Wünschen.
    public init(_ wish: Wish) {
        self.init(id: wish.id, state: wish.state)
    }

    /// „Gewünscht", mit dem Zustand, sobald sich etwas getan hat.
    public var text: String {
        switch state {
        case "working": String(localized: "Gewünscht · in Arbeit", bundle: .bobcineKit, locale: .bobcine)
        case "done": String(localized: "Gewünscht · erfüllt", bundle: .bobcineKit, locale: .bobcine)
        // Der Server sagt „declined"; die Schnittstelle nennt es „rejected".
        case "declined", "rejected": String(localized: "Wunsch abgelehnt", bundle: .bobcineKit, locale: .bobcine)
        default: String(localized: "Gewünscht", bundle: .bobcineKit, locale: .bobcine)
        }
    }

    public var abgelehnt: Bool { state == "declined" || state == "rejected" }
}

/// Ein Film der TMDb-Sammlung, der nicht in der Mediathek liegt.
public struct FehlenderFilm: Codable, Identifiable, Hashable, Sendable {
    public let tmdbId: Int
    public let titel: String
    public let originaltitel: String?
    /// 0 oder nil, wenn unbekannt.
    public let jahr: Int?
    /// „2022-10-25" oder leer.
    public let erscheint: String?
    /// false: noch nicht erschienen. Fehlt das Feld, gilt er als erschienen.
    public let erschienen: Bool?
    /// Pfad auf dem Server, leer ohne Bild — `APIClient.fehlendPosterURL`.
    public let poster: String?
    public let beschreibung: String?
    public let wunsch: WunschStand?

    /// Wie in `reihenfolge`: „tmdb:1234".
    public var id: String { "tmdb:\(tmdbId)" }

    public init(tmdbId: Int, titel: String, originaltitel: String? = nil, jahr: Int? = nil,
                erscheint: String? = nil, erschienen: Bool? = nil, poster: String? = nil,
                beschreibung: String? = nil, wunsch: WunschStand? = nil) {
        self.tmdbId = tmdbId
        self.titel = titel
        self.originaltitel = originaltitel
        self.jahr = jahr
        self.erscheint = erscheint
        self.erschienen = erschienen
        self.poster = poster
        self.beschreibung = beschreibung
        self.wunsch = wunsch
    }

    private enum CodingKeys: String, CodingKey {
        case tmdbId, titel, originaltitel, jahr, erscheint, erschienen, poster, beschreibung, wunsch
    }

    /// Nachsichtig: die TMDb-Kennung als Zahl oder als Text, ein
    /// unlesbarer Wunsch zählt als keiner.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        if let zahl = try? c.decode(Int.self, forKey: .tmdbId) {
            tmdbId = zahl
        } else if let text = try? c.decode(String.self, forKey: .tmdbId), let zahl = Int(text) {
            tmdbId = zahl
        } else {
            throw DecodingError.dataCorruptedError(forKey: .tmdbId, in: c,
                                                   debugDescription: "tmdbId fehlt")
        }
        titel = try c.decode(String.self, forKey: .titel)
        originaltitel = try? c.decodeIfPresent(String.self, forKey: .originaltitel)
        jahr = try? c.decodeIfPresent(Int.self, forKey: .jahr)
        erscheint = try? c.decodeIfPresent(String.self, forKey: .erscheint)
        erschienen = try? c.decodeIfPresent(Bool.self, forKey: .erschienen)
        poster = try? c.decodeIfPresent(String.self, forKey: .poster)
        beschreibung = try? c.decodeIfPresent(String.self, forKey: .beschreibung)
        wunsch = try? c.decodeIfPresent(WunschStand.self, forKey: .wunsch)
    }

    /// Derselbe Film mit einem anderen Wunsch — gleich nach dem Wünschen.
    public func mit(wunsch: WunschStand?) -> FehlenderFilm {
        FehlenderFilm(tmdbId: tmdbId, titel: titel, originaltitel: originaltitel, jahr: jahr,
                      erscheint: erscheint, erschienen: erschienen, poster: poster,
                      beschreibung: beschreibung, wunsch: wunsch)
    }

    public var istErschienen: Bool { erschienen != false }

    /// „Nicht vorhanden" — oder „Erscheint am 25.10.2026", wenn der Film
    /// noch nicht erschienen ist. Ohne lesbares Datum: „Noch nicht erschienen".
    public var hinweis: String {
        if istErschienen {
            return String(localized: "Nicht vorhanden", bundle: .bobcineKit, locale: .bobcine)
        }
        if let datum = Self.datum(erscheint ?? "") {
            return String(localized: "Erscheint am \(datum)", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "Noch nicht erschienen", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „2022" — die Zeile unter dem Titel, leer ohne Jahr.
    public var jahrText: String {
        if let jahr, jahr > 0 { return String(jahr) }
        return ""
    }

    /// „2022-10-25" → „25.10.2022" (bzw. wie man in der Sprache schreibt).
    static func datum(_ text: String) -> String? {
        let t = text.prefix(10).split(separator: "-")
        guard t.count == 3, let j = Int(t[0]), let m = Int(t[1]), let d = Int(t[2]),
              (1...12).contains(m), (1...31).contains(d) else { return nil }
        return Sprache.datum(jahr: j, monat: m, tag: d)
    }

    /// Für den Wunsch: Titel und Jahr, wie der Server sie erwartet.
    var wunschJahr: Int { max(0, jahr ?? 0) }
}

// MARK: - Die ganze Reihe

/// Ein Platz in der Reihe: ein Film der Mediathek oder einer, der fehlt.
public enum ReihenEintrag: Identifiable, Hashable, Sendable {
    case vorhanden(Item)
    case fehlend(FehlenderFilm)

    public var id: String {
        switch self {
        case .vorhanden(let item): item.id
        case .fehlend(let film): film.id
        }
    }

    public var item: Item? {
        if case .vorhanden(let item) = self { return item }
        return nil
    }

    public var fehlenderFilm: FehlenderFilm? {
        if case .fehlend(let film) = self { return film }
        return nil
    }
}

extension Reihe {
    /// Gibt es Filme der Sammlung, die nicht da sind?
    public var hatFehlende: Bool { !(fehlend ?? []).isEmpty }

    /// Alle Filme der Reihe in der Reihenfolge von TMDb: vorhandene und
    /// fehlende. `gewuenscht` überschreibt den Wunsch einzelner fehlender
    /// Filme (nach TMDb-Kennung) — so steht gleich nach dem Wünschen
    /// „Gewünscht" da, ohne neu zu laden.
    ///
    /// Ohne `reihenfolge` (älterer Server, Reihe ohne TMDb-Sammlung) bleibt
    /// es bei `items`. Was `reihenfolge` nicht nennt, hängt hinten an:
    /// vorhandene Filme in ihrer bisherigen Reihenfolge, dann fehlende.
    /// Nennt sie etwas, das nicht mitkam (für dieses Profil nicht
    /// sichtbar), fällt es weg; nichts erscheint zweimal.
    public func alleFilme(gewuenscht: [Int: WunschStand] = [:]) -> [ReihenEintrag] {
        let fehlende = (fehlend ?? []).map { f in gewuenscht[f.tmdbId].map { f.mit(wunsch: $0) } ?? f }
        guard let reihenfolge, !reihenfolge.isEmpty else {
            return items.map(ReihenEintrag.vorhanden)
        }
        var vorhandenNach: [String: Item] = [:]
        for item in items where vorhandenNach[item.id] == nil { vorhandenNach[item.id] = item }
        var fehlendNach: [String: FehlenderFilm] = [:]
        for film in fehlende where fehlendNach[film.id] == nil { fehlendNach[film.id] = film }

        var schon = Set<String>()
        var ergebnis: [ReihenEintrag] = []
        for schluessel in reihenfolge {
            if let item = vorhandenNach[schluessel], !schon.contains("i:" + item.id) {
                schon.insert("i:" + item.id)
                ergebnis.append(.vorhanden(item))
            } else if let film = fehlendNach[schluessel], !schon.contains(film.id) {
                schon.insert(film.id)
                ergebnis.append(.fehlend(film))
            }
        }
        for item in items where !schon.contains("i:" + item.id) {
            schon.insert("i:" + item.id)
            ergebnis.append(.vorhanden(item))
        }
        for film in fehlende where !schon.contains(film.id) {
            schon.insert(film.id)
            ergebnis.append(.fehlend(film))
        }
        return ergebnis
    }
}

// MARK: - Nachsichtig lesen

/// Ein Eintrag einer Liste, der beim Lesen scheitern darf, ohne die ganze
/// Liste mitzureissen.
struct Nachsichtig<Wert: Decodable>: Decodable {
    let wert: Wert?

    init(from decoder: Decoder) throws {
        wert = try? Wert(from: decoder)
    }
}
