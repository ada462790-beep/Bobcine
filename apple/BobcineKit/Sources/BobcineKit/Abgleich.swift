// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Bewertungen von IMDb übernehmen, mit TMDb und Trakt abgleichen (Issue
// #10; Server: api/abgleich.go, api/imdb_import.go) — wie im Browser unter
// Ich › Bewertungen (bewertungen.js). Nur für das eigene Profil. Bobcine
// sieht bei TMDb und Trakt nie ein Passwort: angemeldet wird auf der
// Seite des Dienstes; das Token bleibt im Server.
//
// Hier nur, was sich ohne Oberfläche prüfen lässt: die Sätze zum Stand.

public enum Abgleich {
    /// Mehr nimmt der Server nicht an (imdbHoechstens): 8 MB.
    public static let hoechstens = 8 << 20

    /// Die Richtungen, in der Reihenfolge der Auswahl.
    public static let modi = ["beides", "senden", "holen"]

    /// „Senden und holen", „Nur senden (Bobcine → Trakt)" …
    public static func modusName(_ modus: String, dienst: String) -> String {
        switch modus {
        case "senden": String(localized: "Nur senden (Bobcine → \(dienst))", bundle: .bobcineKit, locale: .bobcine)
        case "holen": String(localized: "Nur holen (\(dienst) → Bobcine)", bundle: .bobcineKit, locale: .bobcine)
        default: String(localized: "Senden und holen", bundle: .bobcineKit, locale: .bobcine)
        }
    }

    /// Unter „Verbunden als …": läuft gerade, wann zuletzt, was noch wartet.
    public static func standText(_ d: AbgleichDienst) -> String {
        var text: String
        if d.laeuft == true {
            text = String(localized: "Gleicht gerade ab …", bundle: .bobcineKit, locale: .bobcine)
        } else if let tag = tag(d.geholtAm) {
            let wann = tag.formatted(.dateTime.day().month(.wide).locale(.bobcine))
            text = String(localized: "Zuletzt abgeglichen: \(wann)", bundle: .bobcineKit, locale: .bobcine)
        } else {
            text = String(localized: "Noch nicht abgeglichen", bundle: .bobcineKit, locale: .bobcine)
        }
        if let n = d.ausstehend, n > 0 {
            text += " · " + String(localized: "\(n) warten aufs Senden", bundle: .bobcineKit, locale: .bobcine)
        }
        return text
    }

    /// „Verbunden als …" oder nur „Verbunden".
    public static func verbundenText(_ d: AbgleichDienst) -> String {
        if let konto = d.konto, !konto.isEmpty {
            return String(localized: "Verbunden als \(konto)", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "Verbunden", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Warum der Dienst auf diesem Server nicht geht.
    public static func nichtVerfuegbarText(_ d: AbgleichDienst) -> String {
        if d.grund == "fehlt_app" || d.dienst == "trakt" {
            return String(localized: "Für Trakt braucht dieser Server eine eigene App bei Trakt. Der Besitzer legt sie auf trakt.tv an und trägt sie unter Verwaltung › Metadaten ein.", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "Für TMDb braucht dieser Server einen TMDb-Schlüssel. Der Besitzer trägt ihn unter Verwaltung › Metadaten ein.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Was beim letzten Abgleich schiefging — nil, wenn nichts.
    public static func fehlerText(_ d: AbgleichDienst) -> String? {
        guard let f = d.fehler, !f.isEmpty else { return nil }
        if f == "abgemeldet" {
            return String(localized: "\(d.name) hat die Anmeldung beendet. Bitte trennen und neu verbinden.", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "\(d.name) war beim letzten Abgleich nicht erreichbar. Bobcine versucht es wieder.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Die Hinweise unter dem Knopf: Passwort, Durchschnitte, Merkliste.
    public static func hinweise(dienst: String, name: String) -> [String] {
        var h = [
            String(localized: "Bobcine sieht dein Passwort nicht. Du meldest dich auf der Seite von \(name) an; Bobcine bekommt nur einen Zugang, den du hier jederzeit wieder trennst.", bundle: .bobcineKit, locale: .bobcine),
            String(localized: "Deine Bewertungen fliessen bei \(name) in die öffentlichen Durchschnitte ein.", bundle: .bobcineKit, locale: .bobcine),
        ]
        if dienst == "tmdb" {
            h.append(String(localized: "TMDb nimmt einen bewerteten Titel von deiner dortigen Merkliste.", bundle: .bobcineKit, locale: .bobcine))
        }
        return h
    }

    /// „120 übernommen, 14 nicht in der Mediathek · 3 als Wunsch angelegt".
    public static func ergebnisText(_ e: ImdbErgebnis) -> String {
        var teile = [String(localized: "\(e.uebernommen) übernommen, \(e.nichtDa) nicht in der Mediathek", bundle: .bobcineKit, locale: .bobcine)]
        if e.schonBewertet > 0 {
            teile.append(String(localized: "\(e.schonBewertet) schon bewertet und behalten", bundle: .bobcineKit, locale: .bobcine))
        }
        if e.alsWunsch > 0 {
            teile.append(String(localized: "\(e.alsWunsch) als Wunsch angelegt", bundle: .bobcineKit, locale: .bobcine))
        }
        if e.ungueltig > 0 {
            teile.append(String(localized: "\(e.ungueltig) Zeilen nicht lesbar", bundle: .bobcineKit, locale: .bobcine))
        }
        return teile.joined(separator: " · ")
    }

    /// Eine Adresse des Dienstes — nur https, sonst der Ersatz. Was hier
    /// ankommt, stammt vom Server; ein „javascript:" wird kein Knopf.
    public static func sichereAdresse(_ text: String?, ersatz: String) -> URL? {
        if let text, text.hasPrefix("https://"), let url = URL(string: text) { return url }
        return URL(string: ersatz)
    }

    /// „2026-12-14" als Mittag dieses Tages in UTC — wie im Browser, damit
    /// der Tag in keiner Zeitzone verrutscht.
    static func tag(_ text: String?) -> Date? {
        guard let text, text.count == 10 else { return nil }
        var kal = Calendar(identifier: .gregorian)
        kal.timeZone = TimeZone(identifier: "UTC") ?? .current
        let teile = text.split(separator: "-").compactMap { Int($0) }
        guard teile.count == 3 else { return nil }
        return kal.date(from: DateComponents(year: teile[0], month: teile[1], day: teile[2], hour: 12))
    }
}
