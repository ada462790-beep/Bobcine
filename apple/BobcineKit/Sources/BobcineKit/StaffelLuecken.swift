// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Fehlende Staffeln und Folgen einer Serie — wie im Browser (app.js,
// staffelLeiste/staffelFehltInfo, wuensche.js) und auf Android
// (StaffelLuecken.kt). Der Server vergleicht die Staffeln bei TMDb mit der
// Mediathek (serie_fehlend.go):
//
//  - GET /items/{serie} nennt `fehlendeStaffeln` (gesendet und kommend,
//    nie Specials) und je vorhandener Staffel `fehlendeFolgen`;
//  - die Wunsch-Vorschläge nennen bei einer Serie, die schon da ist,
//    vorhandene, fehlende und kommende Staffeln;
//  - POST /wishes mit `staffel` wünscht eine Staffel, mit `staffel` und
//    `folge` eine fehlende Folge;
//  - POST /items/{serie}/fehlende-wuenschen wünscht alles, was fehlt und
//    schon gesendet ist (serie_fehlend_wuenschen.go).
//
// Ältere Server schicken nichts davon: dann bleibt alles wie bisher.
// Wünschen ist keine Verwaltung — das geht auf iPhone, iPad und TV.

// MARK: - Fehlende Staffeln und Folgen

/// Eine Staffel, die in der Mediathek fehlt (gesendet) oder noch kommt.
public struct FehlendeStaffel: Codable, Identifiable, Hashable, Sendable {
    public let staffel: Int
    public let name: String?
    public let folgen: Int?
    /// „2026-05-01" oder leer.
    public let datum: String?
    /// false: noch nicht gesendet. Fehlt das Feld, gilt sie als gesendet.
    public let erschienen: Bool?
    /// Pfad auf dem Server (`/api/v1/wishes/poster/…`), leer ohne Bild.
    public let poster: String?
    public let wunsch: WunschStand?

    /// Wie in der Staffel-Leiste: „fehlt:2".
    public var id: String { StaffelLuecken.fehlt + String(staffel) }

    public init(staffel: Int, name: String? = nil, folgen: Int? = nil, datum: String? = nil,
                erschienen: Bool? = nil, poster: String? = nil, wunsch: WunschStand? = nil) {
        self.staffel = staffel
        self.name = name
        self.folgen = folgen
        self.datum = datum
        self.erschienen = erschienen
        self.poster = poster
        self.wunsch = wunsch
    }

    private enum CodingKeys: String, CodingKey {
        case staffel, name, folgen, datum, erschienen, poster, wunsch
    }

    /// Nachsichtig: ein unlesbarer Wunsch zählt als keiner.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        staffel = try c.decode(Int.self, forKey: .staffel)
        name = try? c.decodeIfPresent(String.self, forKey: .name)
        folgen = try? c.decodeIfPresent(Int.self, forKey: .folgen)
        datum = try? c.decodeIfPresent(String.self, forKey: .datum)
        erschienen = try? c.decodeIfPresent(Bool.self, forKey: .erschienen)
        poster = try? c.decodeIfPresent(String.self, forKey: .poster)
        wunsch = try? c.decodeIfPresent(WunschStand.self, forKey: .wunsch)
    }

    /// Dieselbe Staffel mit einem anderen Wunsch — gleich nach dem Wünschen.
    public func mit(wunsch: WunschStand?) -> FehlendeStaffel {
        FehlendeStaffel(staffel: staffel, name: name, folgen: folgen, datum: datum,
                        erschienen: erschienen, poster: poster, wunsch: wunsch)
    }

    public var istErschienen: Bool { erschienen != false }

    /// Ob sich die Staffel wünschen lässt: gesendet und noch nicht gewünscht.
    public var wuenschbar: Bool { istErschienen && wunsch == nil }

    /// „Staffel 2" — oder der Name von TMDb, wenn er mehr sagt („Das Finale").
    public var titel: String {
        if let name, !name.isEmpty { return name }
        return String(localized: "Staffel \(staffel)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „Nicht vorhanden · 8 Folgen · seit 1.5.2026" oder „Kommt am 1.1.2099".
    public var hinweis: String {
        let tag = FehlenderFilm.datum(datum ?? "")
        if !istErschienen {
            if let tag { return String(localized: "Kommt am \(tag)", bundle: .bobcineKit, locale: .bobcine) }
            return String(localized: "Noch nicht ausgestrahlt", bundle: .bobcineKit, locale: .bobcine)
        }
        var teile = [String(localized: "Nicht vorhanden", bundle: .bobcineKit, locale: .bobcine)]
        if let folgen, folgen > 0 {
            teile.append(String(localized: "\(folgen) Folgen", bundle: .bobcineKit, locale: .bobcine))
        }
        if let tag { teile.append(String(localized: "seit \(tag)", bundle: .bobcineKit, locale: .bobcine)) }
        return teile.joined(separator: " · ")
    }

    /// Die Marke auf dem Poster: „Nicht vorhanden" oder „Noch nicht ausgestrahlt".
    public var marke: String {
        istErschienen
            ? String(localized: "Nicht vorhanden", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "Noch nicht ausgestrahlt", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Der Satz unter der Info.
    public var satz: String {
        istErschienen
            ? String(localized: "Diese Staffel liegt nicht in der Mediathek.", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "Diese Staffel wurde noch nicht ausgestrahlt.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Für VoiceOver: „Staffel 2 – nicht vorhanden" oder „– kommt noch".
    public var beschreibung: String {
        let name = String(localized: "Staffel \(staffel)", bundle: .bobcineKit, locale: .bobcine)
        return istErschienen
            ? String(localized: "\(name) – nicht vorhanden", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "\(name) – kommt noch", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// Eine Folge, die in einer vorhandenen Staffel fehlt (oder noch kommt).
/// `wunsch`: der eigene Wunsch für sie — oder ein offener für ihre ganze Staffel.
public struct FehlendeFolge: Codable, Identifiable, Hashable, Sendable {
    public let nr: Int
    public let titel: String?
    public let datum: String?
    public let erschienen: Bool?
    public let wunsch: WunschStand?

    public init(nr: Int, titel: String? = nil, datum: String? = nil, erschienen: Bool? = nil, wunsch: WunschStand? = nil) {
        self.nr = nr
        self.titel = titel
        self.datum = datum
        self.erschienen = erschienen
        self.wunsch = wunsch
    }

    private enum CodingKeys: String, CodingKey {
        case nr, titel, datum, erschienen, wunsch
    }

    /// Nachsichtig: ein unlesbarer Wunsch zählt als keiner.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        nr = try c.decode(Int.self, forKey: .nr)
        titel = try? c.decodeIfPresent(String.self, forKey: .titel)
        datum = try? c.decodeIfPresent(String.self, forKey: .datum)
        erschienen = try? c.decodeIfPresent(Bool.self, forKey: .erschienen)
        wunsch = try? c.decodeIfPresent(WunschStand.self, forKey: .wunsch)
    }

    /// Dieselbe Folge mit einem anderen Wunsch — gleich nach dem Wünschen.
    public func mit(wunsch: WunschStand?) -> FehlendeFolge {
        FehlendeFolge(nr: nr, titel: titel, datum: datum, erschienen: erschienen, wunsch: wunsch)
    }

    public var id: String { "fehlt:\(nr)" }
    public var istErschienen: Bool { erschienen != false }

    /// Ob sich die Folge wünschen lässt: gesendet und noch nicht gewünscht.
    public var wuenschbar: Bool { istErschienen && wunsch == nil }

    /// Die Marke auf dem leeren Bild: „Nicht vorhanden" oder „Noch nicht ausgestrahlt".
    public var marke: String {
        istErschienen
            ? String(localized: "Nicht vorhanden", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "Noch nicht ausgestrahlt", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „Folge 3", wenn TMDb keinen Titel kennt.
    public var name: String {
        if let titel, !titel.isEmpty { return titel }
        return String(localized: "Folge \(nr)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „Nicht vorhanden · 11.6.2025" oder „Kommt am 1.2.2099".
    public var hinweis: String {
        let tag = FehlenderFilm.datum(datum ?? "")
        if !istErschienen {
            if let tag { return String(localized: "Kommt am \(tag)", bundle: .bobcineKit, locale: .bobcine) }
            return String(localized: "Noch nicht ausgestrahlt", bundle: .bobcineKit, locale: .bobcine)
        }
        let nicht = String(localized: "Nicht vorhanden", bundle: .bobcineKit, locale: .bobcine)
        guard let tag else { return nicht }
        return nicht + " · " + tag
    }
}

/// Die fehlenden Folgen einer vorhandenen Staffel; `anzahl` zählt nur gesendete.
public struct FehlendeFolgen: Codable, Hashable, Sendable {
    public let staffel: Int
    public let anzahl: Int?
    public let folgen: [FehlendeFolge]?
}

/// Was „Fehlende Folgen wünschen" angelegt hat (serie_fehlend_wuenschen.go).
public struct FehlendeGewuenscht: Codable, Hashable, Sendable {
    public let staffeln: Int?
    public let folgen: Int?
    public let schonGewuenscht: Int?

    public init(staffeln: Int? = nil, folgen: Int? = nil, schonGewuenscht: Int? = nil) {
        self.staffeln = staffeln
        self.folgen = folgen
        self.schonGewuenscht = schonGewuenscht
    }

    /// „1 Staffel gewünscht · 12 Folgen gewünscht" oder „Schon alles gewünscht".
    public var satz: String {
        var teile: [String] = []
        if let s = staffeln, s > 0 {
            teile.append(String(localized: "\(s) Staffeln gewünscht", bundle: .bobcineKit, locale: .bobcine))
        }
        if let f = folgen, f > 0 {
            teile.append(String(localized: "\(f) Folgen gewünscht", bundle: .bobcineKit, locale: .bobcine))
        }
        if teile.isEmpty { return String(localized: "Schon alles gewünscht", bundle: .bobcineKit, locale: .bobcine) }
        return teile.joined(separator: " · ")
    }
}

// MARK: - Staffeln in den Wunsch-Vorschlägen

/// Eine Staffel in einem Wunsch-Vorschlag.
public struct WunschStaffel: Codable, Identifiable, Hashable, Sendable {
    public let nr: Int
    public let name: String?
    public let folgen: Int?
    public let datum: String?
    /// Jemand hat sie schon gewünscht (wer, steht nicht da).
    public let schonGewuenscht: Bool?
    /// Der eigene Wunsch dazu, wenn es einen gibt.
    public let wunsch: WunschStand?

    public var id: Int { nr }

    /// „Staffel 2 wünschen"
    public var knopf: String { String(localized: "Staffel \(nr) wünschen", bundle: .bobcineKit, locale: .bobcine) }

    /// „Das Finale · 2 Folgen" — der Name nur, wenn er mehr sagt als „Staffel 2".
    public var zeile: String {
        var teile: [String] = []
        if let name, !name.isEmpty, name != String(localized: "Staffel \(nr)", bundle: .bobcineKit, locale: .bobcine) {
            teile.append(name)
        }
        if let folgen, folgen > 0 {
            teile.append(String(localized: "\(folgen) Folgen", bundle: .bobcineKit, locale: .bobcine))
        }
        return teile.joined(separator: " · ")
    }
}

/// Bei einer Serie, die schon da ist: welche Staffeln vorhanden sind,
/// welche fehlen und welche noch kommen.
public struct WunschStaffeln: Codable, Hashable, Sendable {
    public let vorhanden: [Int]?
    public let fehlend: [WunschStaffel]?
    public let kommend: [WunschStaffel]?

    /// „Staffel 1 da · Staffel 2 fehlt · Staffel 3 ab 1.3.2027" — wie im Browser.
    public var stand: String { StaffelLuecken.stand(self) }

    /// Die fehlenden Staffeln, die dieses Profil noch nicht gewünscht hat.
    public var offen: [WunschStaffel] { (fehlend ?? []).filter { $0.wunsch == nil } }

    /// „Staffeln 2–4" — für „Alle fehlenden Staffeln wünschen".
    public var offenZeile: String {
        let liste = StaffelLuecken.liste(offen.map(\.nr))
        return String(localized: "Staffeln \(liste)", bundle: .bobcineKit, locale: .bobcine)
    }
}

// MARK: - Leiste und Folgenliste

/// Ein Knopf der Staffel-Leiste: eine vorhandene Staffel, eine fehlende —
/// oder eine leere, die TMDb als fehlend nennt.
public struct StaffelEintrag: Identifiable, Hashable, Sendable {
    public let id: String
    public let nr: Int
    public let staffel: Item?
    public let fehlt: FehlendeStaffel?

    /// „Staffel 2", „Specials" — bei vielen Staffeln nur die Zahl.
    public func knopf(art: Staffelleiste.Art) -> String {
        if let staffel { return Staffelleiste.knopf(staffel, art: art) }
        if art != .kapseln { return String(nr) }
        return String(localized: "Staffel \(nr)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Der volle Name; für eine fehlende mit „– nicht vorhanden".
    public var name: String {
        if let fehlt { return fehlt.beschreibung }
        if let staffel { return Staffelleiste.name(staffel) }
        return String(localized: "Staffel \(nr)", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// Eine Zeile der Folgenliste: eine vorhandene Folge oder eine fehlende an ihrem Platz.
public enum FolgenZeile: Identifiable, Hashable, Sendable {
    case da(Item)
    case fehlt(FehlendeFolge)

    public var id: String {
        switch self {
        case .da(let folge): "folge:" + folge.id
        case .fehlt(let f): f.id
        }
    }
}

public enum StaffelLuecken {
    /// Vorsatz der Kennung einer fehlenden Staffel in der Leiste.
    public static let fehlt = "fehlt:"

    /// Ob die Kennung eine fehlende Staffel ohne Eintrag beim Server meint.
    public static func istFehlend(_ id: String?) -> Bool { id?.hasPrefix(fehlt) == true }

    /// Die Staffel-Leiste: vorhandene Staffeln (geordnet, Specials zuletzt)
    /// und fehlende nach ihrer Nummer dazwischen — wie im Browser.
    public static func eintraege(_ staffeln: [Item], fehlend: [FehlendeStaffel]) -> [StaffelEintrag] {
        let geordnet = Titelseite.staffeln(staffeln)
        let regulaer = geordnet.filter { !Staffelleiste.istSpecial($0) }.map { s in
            StaffelEintrag(id: s.id, nr: s.seasonNo ?? 0, staffel: s,
                           fehlt: fehlend.first { $0.staffel == s.seasonNo })
        }
        let neu = fehlend.filter { f in !regulaer.contains { $0.nr == f.staffel } }
            .map { StaffelEintrag(id: $0.id, nr: $0.staffel, staffel: nil, fehlt: $0) }
        let specials = geordnet.filter(Staffelleiste.istSpecial).map {
            StaffelEintrag(id: $0.id, nr: 0, staffel: $0, fehlt: nil)
        }
        return (regulaer + neu).sorted { $0.nr < $1.nr } + specials
    }

    /// Die Darstellung der Leiste nach der Zahl der regulären Staffeln
    /// (fehlende mitgezählt) — wie `Staffelleiste.art`.
    public static func art(_ eintraege: [StaffelEintrag]) -> Staffelleiste.Art {
        let n = eintraege.filter { $0.nr > 0 }.count
        if n >= Staffelleiste.auswahlAb { return .auswahl }
        if n >= Staffelleiste.zahlenAb { return .zahlen }
        return .kapseln
    }

    /// Die fehlende Staffel zu einer gewählten Kennung („fehlt:2" oder eine
    /// leere, als fehlend genannte Staffel).
    public static func fehltZu(_ d: ItemDetail?, _ id: String?) -> FehlendeStaffel? {
        guard let d, let id else { return nil }
        let liste = d.fehlendeStaffeln ?? []
        if istFehlend(id) { return liste.first { $0.id == id } }
        guard let s = d.seasons?.first(where: { $0.id == id }), let nr = s.seasonNo, nr > 0 else { return nil }
        return liste.first { $0.staffel == nr }
    }

    /// Die Folgenliste einer Staffel mit den fehlenden Folgen an ihrem Platz
    /// (nach Nummer zwischen den vorhandenen; Folgen ohne Nummer bleiben am Ende).
    public static func folgenMitLuecken(_ folgen: [Item], staffel: Int?, fehlend: [FehlendeFolgen]?) -> [FolgenZeile] {
        var zeilen = folgen.map { FolgenZeile.da($0) }
        guard !folgen.isEmpty, let staffel, staffel > 0 else { return zeilen }
        func nr(_ z: FolgenZeile) -> Int {
            switch z {
            case .da(let f): if let n = f.episodeNo, n > 0 { return n } else { return Int.max }
            case .fehlt(let f): return f.nr
            }
        }
        for f in (fehlend ?? []).first(where: { $0.staffel == staffel })?.folgen ?? [] where f.nr > 0 {
            if let i = zeilen.firstIndex(where: { nr($0) > f.nr }) {
                zeilen.insert(.fehlt(f), at: i)
            } else {
                zeilen.append(.fehlt(f))
            }
        }
        return zeilen
    }

    /// „S3 F6" — so heisst eine einzelne Folge in jeder Liste.
    public static func folgenName(staffel: Int, folge: Int) -> String {
        String(localized: "S\(staffel) F\(folge)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Wie viel „Fehlende Folgen wünschen" anlegen würde: gesendete Staffeln,
    /// die ganz fehlen, und gesendete Folgen in vorhandenen Staffeln — je
    /// ohne Wunsch. 0: der Knopf bleibt weg.
    public static func offenZuWuenschen(_ d: ItemDetail?) -> Int {
        guard let d, let kennung = d.tmdbId, !kennung.isEmpty else { return 0 }
        let staffeln = (d.fehlendeStaffeln ?? []).filter(\.wuenschbar).count
        let folgen = (d.fehlendeFolgen ?? []).reduce(0) { $0 + ($1.folgen ?? []).filter(\.wuenschbar).count }
        return staffeln + folgen
    }

    /// Staffeln kurz: [1, 2, 3] → „1–3", [1, 3] → „1, 3".
    public static func liste(_ nummern: [Int]) -> String {
        let n = nummern.sorted()
        var teile: [String] = []
        var i = 0
        while i < n.count {
            var j = i
            while j + 1 < n.count, n[j + 1] == n[j] &+ 1 { j += 1 }
            if j > i + 1 { teile.append("\(n[i])–\(n[j])") }
            else if j == i + 1 { teile.append("\(n[i]), \(n[j])") }
            else { teile.append(String(n[i])) }
            i = j + 1
        }
        return teile.joined(separator: ", ")
    }

    static func stand(_ st: WunschStaffeln) -> String {
        var teile: [String] = []
        let da = st.vorhanden ?? []
        let fehlt = (st.fehlend ?? []).map(\.nr)
        if da.count == 1 {
            let n: Int = da[0]
            teile.append(String(localized: "Staffel \(n) da", bundle: .bobcineKit, locale: .bobcine))
        } else if !da.isEmpty {
            let l = liste(da)
            teile.append(String(localized: "Staffeln \(l) da", bundle: .bobcineKit, locale: .bobcine))
        }
        if fehlt.count == 1 {
            let n: Int = fehlt[0]
            teile.append(String(localized: "Staffel \(n) fehlt", bundle: .bobcineKit, locale: .bobcine))
        } else if !fehlt.isEmpty {
            let l = liste(fehlt)
            teile.append(String(localized: "Staffeln \(l) fehlen", bundle: .bobcineKit, locale: .bobcine))
        }
        if let k = st.kommend?.first {
            if let tag = FehlenderFilm.datum(k.datum ?? "") {
                teile.append(String(localized: "Staffel \(k.nr) ab \(tag)", bundle: .bobcineKit, locale: .bobcine))
            } else {
                teile.append(String(localized: "Staffel \(k.nr) angekündigt", bundle: .bobcineKit, locale: .bobcine))
            }
        }
        return teile.joined(separator: " · ")
    }
}
