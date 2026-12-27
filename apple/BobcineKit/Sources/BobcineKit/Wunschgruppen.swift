// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Wünsche nach Titel zusammengefasst.
//
// Auf einem grossen Server stehen Hunderte Wünsche für ein paar Dutzend
// Titel — wer eine Serie wünscht, wünscht oft jede fehlende Folge einzeln.
// Eine Zeile je Titel sagt dasselbe auf einen Blick.
//
// DIE REGELN — in allen Apps und im Browser dieselben (Android:
// Wunschgruppen.kt, Web: wuensche.js). Wer hier etwas ändert, ändert es dort:
//
//   1. Derselbe Titel ist: gleiche `art` UND gleiche `tmdbId`, wenn beide da
//      sind. Sonst: Titel ohne Rand-Leerzeichen in Kleinbuchstaben und Jahr.
//      Gilt der Wunsch einer Staffel oder Folge, zählt der Titel ohne den
//      Zusatz dahinter („Dark – Staffel 2", „Dark – S01E04" → „Dark").
//   2. Meine Wünsche sind die eigenen (`mine`) und die, denen ich mich
//      angeschlossen habe (`dabei`). Alle übrigen stehen unter „Von allen".
//      Erst teilen, dann zusammenfassen: Ein Titel kann in beiden stehen.
//   3. Staffeln und Folgen kompakt: „S1: 4–24", mehrere Lücken mit Komma
//      („S1: 2, 4–6"), mehrere Staffeln mit „ · " („S1: 4–24 · S2"). Eine
//      ganze Staffel steht ohne Doppelpunkt und schluckt ihre Folgen.
//   4. Reihenfolge: die des Servers (das Neueste zuerst — nur er kennt sie
//      genau, das Datum sagt bloss den Tag); was noch offen oder in Arbeit
//      ist, steht vor dem Erledigten.
//   5. Stand: einer für alle, wenn alle gleich sind — sonst gezählt
//      („2 offen · 1 erfüllt").

/// Alle Wünsche zu einem Titel.
public struct WunschGruppe: Identifiable, Hashable, Sendable {
    /// Der Schlüssel des Titels — siehe Regel 1.
    public let id: String
    /// Nach Staffel und Folge geordnet, dann nach Alter.
    public let wuensche: [Wish]

    /// Der Titel ohne den Zusatz für Staffel oder Folge.
    public var titel: String { wuensche.first.map(Wunschgruppen.titel) ?? "" }
    public var jahr: Int? { wuensche.lazy.compactMap(\.year).first }
    public var art: String? { wuensche.lazy.compactMap(\.art).first }
    public var poster: String? { wuensche.lazy.compactMap(\.poster).first }
    /// Der Titel in der Mediathek, wenn es ihn inzwischen gibt.
    public var itemId: String? { wuensche.lazy.compactMap(\.itemId).first }

    /// „S1: 4–24 · S2" — leer bei einem Wunsch für den ganzen Titel.
    public var umfang: String { Wunschgruppen.umfang(wuensche) }

    /// Wie viele einzelne Folgen gewünscht sind.
    public var folgen: Int {
        Set(wuensche.filter { ($0.staffel ?? 0) > 0 && ($0.folge ?? 0) > 0 }.map(\.name)).count
    }

    /// Unter dem Titel: „S1: 4–24 · 21 Folgen", sonst „2021 · Film".
    public var zeile: String {
        let umfang = umfang
        if !umfang.isEmpty {
            guard folgen > 1 else { return umfang }
            return umfang + " · " + String(localized: "\(folgen) Folgen", bundle: .bobcineKit, locale: .bobcine)
        }
        return artZeile
    }

    /// „2022 · Serie" — die Zeile gleich unter dem Titel, auch bei Serien.
    public var artZeile: String {
        var teile: [String] = []
        if let jahr { teile.append(String(jahr)) }
        switch art ?? (umfang.isEmpty ? nil : "series") {
        case "series": teile.append(String(localized: "Serie", bundle: .bobcineKit, locale: .bobcine))
        case "movie": teile.append(String(localized: "Film", bundle: .bobcineKit, locale: .bobcine))
        default: break
        }
        return teile.joined(separator: " · ")
    }

    /// „S1: 1–3, 7 · 4 Folgen" — leer bei einem Wunsch für den ganzen Titel.
    public var umfangZeile: String { umfang.isEmpty ? "" : zeile }

    /// Der Stand, nach dem sich die Farbe richtet: der gemeinsame, sonst
    /// „open", solange noch etwas offen ist, sonst „working".
    public var zustand: String {
        let alle = Set(wuensche.map(\.state))
        if alle.count == 1, let einer = alle.first { return einer }
        if alle.contains("open") { return "open" }
        return alle.contains("working") ? "working" : "done"
    }

    /// „offen" — oder „2 offen · 1 erfüllt", wenn sie sich unterscheiden.
    public var zustandText: String {
        guard Set(wuensche.map(\.state)).count > 1 else { return wuensche.first?.stateLabel ?? "" }
        return ["open", "working", "done", "declined"].compactMap { stand in
            let teil = wuensche.filter { $0.state == stand }
            guard let einer = teil.first else { return nil }
            return "\(teil.count) \(einer.stateLabel)"
        }.joined(separator: " · ")
    }

    /// Für die Pille: der gemeinsame Stand, sonst nur der, nach dem sich die
    /// Farbe richtet, mit seiner Zahl („21 offen") — wie im Browser.
    public var zustandKurz: String {
        guard Set(wuensche.map(\.state)).count > 1 else { return zustandText }
        let teil = wuensche.filter { $0.state == zustand }
        return teil.first.map { "\(teil.count) \($0.stateLabel)" } ?? zustandText
    }

    /// Was sich löschen oder verlassen lässt.
    public var weg: [Wish] { wuensche.filter { $0.wegArt != nil } }

    /// Noch nicht erledigt oder abgelehnt.
    public var offen: Bool { wuensche.contains { $0.state == "open" || $0.state == "working" } }
}

public enum Wunschgruppen {

    /// Die eigenen (auch angeschlossene) und die übrigen — Regel 2.
    public static func teilen(_ wuensche: [Wish]) -> (meine: [WunschGruppe], andere: [WunschGruppe]) {
        (gruppieren(wuensche.filter { $0.mine || $0.dabei == true }),
         gruppieren(wuensche.filter { !($0.mine || $0.dabei == true) }))
    }

    /// Je Titel eine Gruppe — Regel 4.
    public static func gruppieren(_ wuensche: [Wish]) -> [WunschGruppe] {
        var reihenfolge: [String] = []
        var teile: [String: [Wish]] = [:]
        for w in wuensche {
            let k = schluessel(w)
            if teile[k] == nil { reihenfolge.append(k) }
            teile[k, default: []].append(w)
        }
        let gruppen = reihenfolge.map { k in WunschGruppe(id: k, wuensche: (teile[k] ?? []).sorted(by: vorher)) }
        return gruppen.filter(\.offen) + gruppen.filter { !$0.offen }
    }

    /// Regel 1.
    public static func schluessel(_ w: Wish) -> String {
        if let art = w.art, let id = w.tmdbId { return art + ":" + id }
        let name = titel(w).lowercased()
        return "titel:" + name + ":" + String(w.year ?? 0) // sprache: fest
    }

    private static func vorher(_ a: Wish, _ b: Wish) -> Bool {
        let x = (a.staffel ?? 0, a.folge ?? 0), y = (b.staffel ?? 0, b.folge ?? 0)
        return x == y ? a.createdAt < b.createdAt : x < y
    }

    /// Der Titel ohne „ – Staffel 2" oder „ – S01E04" am Ende — nur, wenn
    /// der Wunsch wirklich einer Staffel gilt.
    public static func titel(_ w: Wish) -> String {
        let name = w.title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard (w.staffel ?? 0) > 0,
              let r = name.range(of: #"\s+[–—-]\s+(S\d{1,3}(E\d{1,4})?|(Staffel|Season)\s+\d{1,3})$"#,
                                 options: [.regularExpression, .caseInsensitive]) else { return name }
        let kurz = String(name[..<r.lowerBound])
        return kurz.isEmpty ? name : kurz
    }

    /// Regel 3.
    public static func umfang(_ wuensche: [Wish]) -> String {
        var folgen: [Int: Set<Int>] = [:]
        var ganz = Set<Int>()
        for w in wuensche {
            guard let staffel = w.staffel, staffel > 0 else { continue }
            if let folge = w.folge, folge > 0 {
                folgen[staffel, default: []].insert(folge)
            } else {
                ganz.insert(staffel)
            }
        }
        return ganz.union(folgen.keys).sorted().map { nr in
            guard !ganz.contains(nr), let liste = folgen[nr] else { return "S\(nr)" }
            return "S\(nr): " + bereiche(liste)
        }.joined(separator: " · ")
    }

    /// [2, 4, 5, 6] → „2, 4–6".
    public static func bereiche(_ zahlen: Set<Int>) -> String {
        var teile: [String] = []
        var von: Int?, bis = 0
        func ablegen() {
            guard let v = von else { return }
            teile.append(v == bis ? String(v) : "\(v)–\(bis)")
        }
        for n in zahlen.sorted() {
            if von != nil, n == bis + 1 { bis = n; continue }
            ablegen()
            von = n
            bis = n
        }
        ablegen()
        return teile.joined(separator: ", ")
    }

    /// Für wie viele Titel eigene Wünsche noch offen oder in Arbeit sind —
    /// die Zahl neben „Wünsche" unter „Ich".
    public static func eigeneOffen(_ wuensche: [Wish]) -> Int {
        teilen(wuensche).meine.filter(\.offen).count
    }
}
