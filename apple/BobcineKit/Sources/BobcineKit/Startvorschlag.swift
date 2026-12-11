// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

/// Der Vorschlag oben auf der Startseite: ein Titel und die Überschrift
/// der Reihe, aus der er kommt („Für dich") — vom Server schon in der
/// eingestellten Sprache.
public struct Startvorschlag: Sendable {
    public let item: Item
    public let quelle: String

    public init(item: Item, quelle: String) {
        self.item = item
        self.quelle = quelle
    }
}

extension Startseite {
    /// Aus diesen Reihen kommt der Vorschlag, in dieser Reihenfolge — wie im
    /// Browser (app.js: HELD_QUELLEN): „Für dich", „Gut bewertet", „Neu
    /// dazugekommen", „Noch nicht angefangen".
    public static let vorschlagQuellen = ["fuerdich", "top", "new", "unberuehrt"]

    /// Unter so vielen passenden Titeln einer Reihe wird gewählt.
    public static let vorschlagAuswahl = 8

    /// Der Vorschlag oben auf der Startseite (app.js: heldWahl) — wie bei
    /// Netflix ein Film oder eine Serie, die man noch nicht angefangen hat,
    /// statt der Folge, die ohnehin unter „Weiterschauen" steht.
    ///
    /// Der Reihe nach aus `vorschlagQuellen`; nur Filme und Serien mit
    /// Hintergrundbild, ohne Stand (kein Fortschritt, keine gesehene Folge,
    /// nicht fertig) und nicht unter „Weiterschauen" — dort zählt bei einer
    /// Folge ihre Serie. Gewählt wird zufällig unter den ersten acht. Steht
    /// `bisher` (der zuletzt gewählte Titel) noch unter ihnen, bleibt er:
    /// Neu laden wechselt den Vorschlag nicht, solange er passt.
    ///
    /// `zufall(n)` gibt eine Zahl in `0..<n` — austauschbar für die Tests.
    /// nil, wenn keine Reihe einen passenden Titel hat; dann bleibt es beim
    /// ersten Titel der ersten Reihe.
    public static func vorschlag(_ rows: [HomeRow], bisher: String? = nil,
                                 zufall: (Int) -> Int = { Int.random(in: 0..<$0) }) -> Startvorschlag? {
        var imWeiter = Set<String>()
        for i in rows.first(where: { $0.key == "resume" })?.items ?? [] {
            imWeiter.insert(i.id)
            if let s = i.seriesId, !s.isEmpty { imWeiter.insert(s) }
        }
        func passt(_ i: Item) -> Bool {
            (i.kind == "movie" || i.kind == "series")
                && !(i.backdrop ?? "").isEmpty
                && i.finished != true
                && (i.progress ?? 0) <= 0
                && (i.gesehen ?? 0) <= 0
                && !imWeiter.contains(i.id)
        }
        for key in vorschlagQuellen {
            guard let reihe = rows.first(where: { $0.key == key }) else { continue }
            let kandidaten = Array(reihe.items.filter(passt).prefix(vorschlagAuswahl))
            guard !kandidaten.isEmpty else { continue }
            if let bisher, let alt = kandidaten.first(where: { $0.id == bisher }) {
                return Startvorschlag(item: alt, quelle: reihe.title)
            }
            let n = min(max(zufall(kandidaten.count), 0), kandidaten.count - 1)
            return Startvorschlag(item: kandidaten[n], quelle: reihe.title)
        }
        return nil
    }
}
