// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

/// Was auf einer Karte in „Weiterschauen" steht — wie im Browser
/// (app.js: weiterKarte, folgenName, weiterText). Bei einer Folge oben die
/// Serie, darunter „S1 F6 · Folgentitel · Weiter bei 12:34"; das Bild ist
/// das Poster der Serie, nicht das Standbild der Folge. Ein Tipp spielt ab,
/// zur Titelseite (bei Folgen der Serie) geht es über das Info-Symbol.
public enum Weiterschauen {
    /// Die obere Zeile: bei Folgen die Serie, sonst der Titel.
    public static func oben(_ item: Item) -> String {
        if item.kind == "episode", let serie = item.seriesTitle, !serie.isEmpty { return serie }
        return item.title
    }

    /// „Weiter bei 12:34", „Nächste Folge" oder nichts.
    public static func weiterText(_ item: Item) -> String? {
        if item.naechsteFolge == true {
            return String(localized: "Nächste Folge", bundle: .bobcineKit, locale: .bobcine)
        }
        let sek = item.resumeSeconds
        guard sek > 0 else { return nil }
        return String(localized: "Weiter bei \(Playback.clock(sek))", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „S1 F6 · Pilot" — bei einem Special ohne Nummer nur der Titel.
    public static func folgenName(_ item: Item) -> String {
        if item.specialOhneNummer {
            let platzhalter = item.title == "Special" // sprache: fest (Titel vom Server)
            return platzhalter ? String(localized: "Special", bundle: .bobcineKit, locale: .bobcine) : item.title
        }
        guard let kurz = item.folgenKurz else { return item.title }
        return kurz + " · " + item.title
    }

    /// Die untere Zeile.
    public static func unten(_ item: Item) -> String {
        var teile: [String] = []
        if item.kind == "episode" {
            let mitSerie = !(item.seriesTitle ?? "").isEmpty
            if mitSerie {
                teile.append(folgenName(item))
            } else if let kurz = item.folgenKurz {
                teile.append(kurz)
            }
            if let w = weiterText(item) { teile.append(w) }
        } else if let w = weiterText(item) {
            teile.append(w)
        } else if let jahr = item.jahresText {
            teile.append(jahr)
        }
        return teile.joined(separator: " · ")
    }

    /// Die untere Zeile ohne den Namen der Folge: „S1 F2 · Weiter bei 0:12" —
    /// für Karten, auf denen die ganze nicht in eine Zeile passt.
    public static func untenKurz(_ item: Item) -> String {
        guard item.kind == "episode", let kurz = item.folgenKurz else { return unten(item) }
        return [kurz, weiterText(item)].compactMap { $0 }.joined(separator: " · ")
    }

    /// Wohin das Info-Symbol führt: bei einer Folge zur Serie.
    public static func titelseite(_ item: Item) -> String {
        if item.kind == "episode", let serie = item.seriesId, !serie.isEmpty { return serie }
        return item.id
    }

    /// Der Pfad des Bilds: bei einer Folge das Poster der Serie, wenn der
    /// Server es kennt — sonst nil (dann das gewohnte Bild des Titels).
    public static func serienPoster(_ item: Item) -> String? {
        guard item.kind == "episode", let p = item.seriesPoster, !p.isEmpty else { return nil }
        return p
    }
}
