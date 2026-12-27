// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// Neuigkeiten: neue Folgen der Serien, die ich schaue oder gemerkt habe,
/// neue Filme in Reihen, aus denen ich etwas gesehen habe, und was in der
/// Woche dazukam. Alles aus dem eigenen Stand — die Liste sieht niemand
/// sonst, und sie verrät nichts über den Rest des Haushalts.
///
/// Öffnen heisst gelesen, wie im Browser: erst wird die Liste geholt
/// (damit das Neue noch als neu markiert ist), dann gilt alles bis jetzt
/// als gesehen, und der Punkt in der Navigation verschwindet.
struct NeuigkeitenView: View {
    @Environment(Session.self) private var session
    @State private var daten: Neuigkeiten?
    @State private var loading = true
    @State private var error: String?
    /// Welche Zeilen aufgeklappt sind.
    @State private var offen: Set<Int> = []

    var body: some View {
        KartenListe {
            Section {
                ForEach(Array((daten?.eintraege ?? []).enumerated()), id: \.offset) { nr, n in
                    zeile(n, nr)
                }
            } footer: { Group {
                Text("Nur für dich — aus dem, was du schaust und gemerkt hast.")
            }.fussnote() }
        }
        .overlay {
            if let error {
                ContentUnavailableView {
                    Label("Das hat nicht geklappt", systemImage: "exclamationmark.triangle")
                } description: { Text(error) }
            } else if loading {
                ProgressView().controlSize(.large)
            } else if (daten?.eintraege ?? []).isEmpty {
                ContentUnavailableView("Nichts Neues", systemImage: "bell",
                    description: Text("Bobcine meldet sich, sobald eine Serie, die du schaust, neue Folgen bekommt."))
            }
        }
        .navigationTitle(String(localized: "Neuigkeiten", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
        .task { await load() }
        .refreshable { await load() }
    }

    @ViewBuilder
    private func zeile(_ n: Neuigkeit, _ nr: Int) -> some View {
        let neu = n.istNeu(gelesenBis: daten?.gelesenBis)
        let inhalt = HStack(spacing: 14) {
            Image(systemName: n.symbol)
                .font(.callout.weight(.medium))
                .foregroundStyle(neu ? Theme.accent : Theme.label2)
                .frame(width: 38, height: 38)
                .background(RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(neu ? Theme.accent.opacity(0.18) : Theme.fill))
            VStack(alignment: .leading, spacing: 2) {
                Text(n.titel)
                    .font(.zeile(.body, neu ? .semibold : .regular))
                    .lineLimit(1)
                Text("\(n.text) · \(Sprache.tag(n.at))")
                    .font(.zeile(.caption)).foregroundStyle(Theme.label2).lineLimit(2)
            }
            Spacer(minLength: 8)
            if neu {
                Circle().fill(Theme.bad).frame(width: 9, height: 9)
                    .accessibilityLabel("neu")
            }
        }
        .padding(.vertical, 4)

        if let itemId = n.itemId, !itemId.isEmpty {
            NavigationLink { DetailView(itemId: itemId) } label: { inhalt }
        } else if n.klappbar {
            // „{n} neue Titel": aufklappen und die Titel mit Poster zeigen —
            // wie im Browser, statt ins Leere zu führen.
            // Mit ⌄ rechts wie überall sonst, was sich öffnet; das › des
            // Systems versprach eine neue Seite.
            let auf = offen.contains(nr)
            Button {
                withAnimation(.easeInOut(duration: 0.2)) {
                    if auf { offen.remove(nr) } else { offen.insert(nr) }
                }
            } label: {
                HStack(spacing: 8) {
                    inhalt
                    Image(systemName: "chevron.down")
                        .font(.footnote.weight(.semibold)).foregroundStyle(Theme.label3)
                        .rotationEffect(.degrees(auf ? 180 : 0))
                        .accessibilityHidden(true)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint(auf ? "Zuklappen" : "Aufklappen")
            if auf {
                VStack(alignment: .leading, spacing: 8) {
                    RailInhalt(items: n.titelListe ?? [])
                        .padding(.horizontal, -Theme.seitenRand)
                    if n.weitere > 0 {
                        Text("und \(n.weitere) weitere — alle unter „Filme“ und „Serien“, sortiert nach „Hinzugefügt“.")
                            .font(.zeile(.caption)).foregroundStyle(Theme.label2)
                    }
                }
                .padding(.vertical, 6)
            }
        } else {
            inhalt
        }
    }

    private func load() async {
        error = nil
        do {
            let neu = try await session.client.news()
            daten = neu
            // Die Liste steht da: Das Laderad darf nicht darüber stehen
            // bleiben, bis auch „gelesen“ gemeldet ist.
            loading = false
            if neu.ungelesen > 0 { await session.neuigkeitenGelesen() }
        } catch {
            self.error = Session.text(error)
        }
        loading = false
    }
}
