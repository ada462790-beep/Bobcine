// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Eigene Sammlungen: von der Verwaltung zusammengestellt („Weihnachtsfilme",
// „Marvel in Reihenfolge"), für alle sichtbar — jedes Profil sieht darin
// nur, was es ohnehin sehen darf. Sie stehen neben den Filmreihen, wie im
// Browser (sammlungen.js): für die Leute im Haushalt ist beides dasselbe,
// Titel, die zusammengehören. Zusammenstellen geht nur im Browser.

// MARK: - Karte

/// Eine Sammlung im Raster: ihr eigenes Bild, sonst das Poster des ersten
/// Titels — darunter Name und Anzahl. So gross wie eine Filmreihe.
struct SammlungCard: View {
    @Environment(Session.self) private var session
    let sammlung: Sammlung
    var breite: CGFloat = Theme.posterWidth
    @State private var url: URL?

    var body: some View {
        // Abstände und Schrift wie bei den Filmreihen daneben (CollectionCard).
        VStack(alignment: .leading, spacing: 3) {
            Artwork(url: url, title: sammlung.name)
                .frame(width: breite, height: breite / Theme.posterRatio)
                .padding(.bottom, 5)
            Text(sammlung.name).font(.subheadline.weight(.medium)).lineLimit(1)
            Text(sammlung.anzahlText).font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
        }
        .frame(width: breite, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(sammlung.name), \(sammlung.anzahlText)"))
        .task(id: sammlung.id) {
            url = await session.client.sammlungBildURL(sammlung, breite: Bildbreite.karte)
        }
    }
}

// MARK: - Alle Sammlungen

/// Die Sammlungen als Raster — der zweite Teil von „Filmreihen".
struct SammlungenRaster: View {
    let sammlungen: [Sammlung]

    var body: some View {
        KartenRaster(daten: sammlungen) { sammlung, breite in
            NavigationLink {
                SammlungView(sammlungId: sammlung.id, name: sammlung.name)
            } label: {
                SammlungCard(sammlung: sammlung, breite: breite)
            }
            .buttonStyle(.plain)
        }
    }
}

// MARK: - Eine Sammlung

/// Die Titel einer Sammlung, in der Reihenfolge, die die Verwaltung
/// gewählt hat. Ein Tipp öffnet die gewohnte Titelseite.
struct SammlungView: View {
    @Environment(Session.self) private var session
    let sammlungId: String
    /// Der Name aus der Übersicht, damit der Titel nicht erst nach dem
    /// Laden erscheint.
    var name: String = ""

    @State private var sammlung: Sammlung?
    @State private var loading = true
    @State private var error: String?

    var body: some View {
        ScrollView {
            if let sammlung {
                VStack(alignment: .leading, spacing: 18) {
                    Text(sammlung.anzahlText).font(.subheadline).foregroundStyle(Theme.label2)
                    if let text = sammlung.beschreibungText {
                        Text(text).font(.body).lineSpacing(3)
                            .frame(maxWidth: 680, alignment: .leading)
                    }
                    PosterRaster(items: sammlung.items)
                }
                .padding(.horizontal, Theme.seitenRand).padding(.vertical, 20)
            }
        }
        .overlay { Loading(loading: loading, error: error, retry: load) }
        // Derselbe Grund wie Startseite und „Ich" — in „Hell" war diese Seite
        // weiss, die anderen hellgrau.
        .background(Theme.background)
        .navigationTitle(sammlung?.name ?? name)
        .kleinerTitel()
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        error = nil
        do { sammlung = try await session.client.sammlung(sammlungId) }
        catch { if !APIClient.istAbbruch(error) { self.error = Session.text(error) } }
        loading = false
    }
}

// MARK: - In der Suche

/// „Filmreihen und Sammlungen" oben in der Suche: was zum Namen passt,
/// als Reihe von Karten. „Harry Potter" findet so die Reihe, nicht nur die
/// einzelnen Filme — wie im Browser.
struct ReihenUndSammlungenReihe: View {
    let reihen: [Reihe]
    let sammlungen: [Sammlung]
    var geoeffnet: (() -> Void)? = nil

    /// Am iPhone klein: Die Reihe steht über den Treffern, und in voller
    /// Grösse schob sie diese hinter die Tastatur.
    private var breite: CGFloat {
        #if os(iOS)
        return UIDevice.current.userInterfaceIdiom == .phone ? 88 : Theme.posterWidth
        #else
        return Theme.posterWidth
        #endif
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Filmreihen und Sammlungen").font(.title3.weight(.semibold)).padding(.horizontal, Theme.seitenRand)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 18) {
                    ForEach(reihen) { reihe in
                        NavigationLink {
                            CollectionView(reiheId: reihe.id, name: reihe.name).onAppear { geoeffnet?() }
                        } label: {
                            CollectionCard(reihe: reihe, breite: breite, inReihe: breite < Theme.posterWidth)
                        }
                        .buttonStyle(.plain)
                    }
                    ForEach(sammlungen) { sammlung in
                        NavigationLink {
                            SammlungView(sammlungId: sammlung.id, name: sammlung.name).onAppear { geoeffnet?() }
                        } label: {
                            SammlungCard(sammlung: sammlung, breite: breite)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, Theme.seitenRand)
            }
        }
    }
}
