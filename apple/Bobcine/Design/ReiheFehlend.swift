// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import SwiftUI
import BobcineKit

// Fehlende Filme einer Filmreihe (Issue #3) — gemeinsam für iPhone, iPad,
// Mac und Apple TV: das blasse Poster und das Wünschen selbst.

/// Das Poster eines fehlenden Films: grau und blass, damit man auf einen
/// Blick sieht, was nicht da ist. Unten steht der Hinweis („Nicht
/// vorhanden", „Erscheint am …"). Das Bild kommt über den Server, mit dem
/// gewohnten Bildlader und `?w=`.
struct FehlendPoster: View {
    @Environment(Session.self) private var session
    let film: FehlenderFilm
    let breite: CGFloat
    let hoehe: CGFloat
    var corner: CGFloat = Theme.corner

    @State private var url: URL?

    var body: some View {
        Artwork(url: url, title: film.titel, corner: corner)
            .grayscale(1)
            .opacity(0.4)
            .frame(width: breite, height: hoehe)
            .overlay(alignment: .bottomLeading) {
                Text(film.hinweis)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.white)
                    .lineLimit(2)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(Capsule().fill(.black.opacity(0.6)))
                    .padding(8)
            }
            .overlay(alignment: .topTrailing) {
                if film.wunsch != nil {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.body)
                        .foregroundStyle(Theme.good)
                        .background(Circle().fill(.black.opacity(0.5)))
                        .padding(8)
                }
            }
            .task(id: film.id) {
                url = await session.client.fehlendPosterURL(film, breite: Bildbreite.karte)
            }
    }
}

/// Was ein Wunsch nach einem fehlenden Film ergeben hat: angelegt (dann
/// steht sofort „Gewünscht" da) oder „schon da" — der Film liegt
/// inzwischen in der Mediathek, dann gibt es „Ansehen".
@MainActor @Observable
final class FehlendWuensche {
    /// Nach TMDb-Kennung: Wünsche, die seit dem Laden dazukamen.
    var gewuenscht: [Int: WunschStand] = [:]
    /// TMDb-Kennungen, deren Wunsch gerade unterwegs ist.
    var laeuft: Set<Int> = []
    /// Der Film ist schon da: Kennung des Titels und der Satz des Servers.
    var schonDa: (itemId: String, meldung: String)?
    var fehler: String?

    /// Einen fehlenden Film wünschen. Läuft schon ein Wunsch für ihn,
    /// passiert nichts.
    @discardableResult
    func wuenschen(_ film: FehlenderFilm, session: Session) async -> Bool {
        guard !laeuft.contains(film.tmdbId) else { return false }
        laeuft.insert(film.tmdbId)
        defer { laeuft.remove(film.tmdbId) }
        fehler = nil
        schonDa = nil
        do {
            let w = try await session.client.wish(fehlend: film)
            gewuenscht[film.tmdbId] = WunschStand(w)
            return true
        } catch let e as BobcineError where e.schonDaItemId != nil {
            schonDa = (e.schonDaItemId ?? "", e.errorDescription ?? "")
        } catch {
            fehler = Session.text(error)
        }
        return false
    }
}
