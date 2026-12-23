// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// „Ich" auf dem iPhone: alles, was dem eigenen Profil gehört und nicht in
/// die fünf Reiter passt — Merkliste und Gesehen, Favoriten, Listen,
/// Filmreihen, Neuigkeiten, Wünsche, Downloads und die Einstellungen.
///
/// Eine Liste mit Links im selben Navigationsstapel wie der Reiter. Das ist
/// der Unterschied zu „Mehr", das iOS bei mehr als fünf Reitern selbst
/// anlegt: dort steckte jeder Reiter in einem zweiten Stapel, und die
/// Titelleisten doppelten sich.
struct IchView: View {
    @Environment(Session.self) private var session

    private var ungelesen: Int { session.me?.ungelesen ?? 0 }
    /// Wie viel Bildschirmzeit heute bleibt — nur bei Kinderprofilen.
    @State private var bildschirmzeit: Bildschirmzeit?

    var body: some View {
        List {
            if let account = session.me?.account {
                Section {
                    ProfilKopf(account: account, groesse: 48)
                }
            }

            BildschirmzeitAbschnitt(stand: bildschirmzeit)

            // Wie im Browser am Handy: zuerst „Mehr", jede Zeile sagt kurz,
            // was dahinter liegt.
            Section {
                zeile(Text("Merkliste"), Text("für später gemerkt"), symbol: "bookmark") { WatchlistView() }
                NavigationLink { NeuigkeitenView() } label: {
                    HStack(spacing: 12) {
                        Label("Neuigkeiten", systemImage: "bell")
                        Spacer(minLength: 8)
                        if ungelesen > 0 {
                            Text("\(ungelesen) ungelesen").font(.subheadline).foregroundStyle(Theme.label2)
                        } else {
                            Text("was dazugekommen ist").font(.subheadline).foregroundStyle(Theme.label2)
                        }
                    }
                }
                zeile(Text("Favoriten"), Text("was dir besonders gefallen hat"), symbol: "heart") { FavoritenView() }
                zeile(Text("Filmreihen"), Text("von Bobcine zusammengestellt"), symbol: "square.stack") { CollectionsView() }
                zeile(Text("Listen"), Text("eigene und geteilte"), symbol: "list.bullet.rectangle") { PlaylistsView() }
                zeile(Text("Wünsche"), Text("ansehen und wünschen"), symbol: "plus.circle") { WishesView() }
                zeile(Text("Downloads"), Text("zum Mitnehmen"), symbol: "arrow.down.circle") { DownloadsView() }
            } header: {
                Text("Mehr")
            }

            EinstellungsBereiche()

            ProfilUndServer()
        }
        .navigationTitle(String(localized: "Ich", bundle: .bobcine, locale: .bobcine))
        // Den Zähler der Neuigkeiten auffrischen, wenn man hereinschaut.
        .task {
            await session.refreshMe()
            bildschirmzeit = await BildschirmzeitAbschnitt.laden(session)
        }
    }

    /// Eine Zeile, die weiterführt: Name links, kurz was dahinter liegt.
    private func zeile<Ziel: View>(_ titel: Text, _ wert: Text, symbol: String,
                                   @ViewBuilder ziel: @escaping () -> Ziel) -> some View {
        NavigationLink { ziel() } label: {
            HStack(spacing: 12) {
                Label { titel } icon: { Image(systemName: symbol) }
                    .lineLimit(1)
                    .layoutPriority(1)
                Spacer(minLength: 8)
                wert.font(.subheadline).foregroundStyle(Theme.label2).lineLimit(1)
            }
        }
    }
}
