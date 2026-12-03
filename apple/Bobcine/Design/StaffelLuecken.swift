// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Fehlende Staffeln und Folgen einer Serie (StaffelLuecken.swift in
// BobcineKit) — gemeinsam für iPhone, iPad, Mac und Apple TV: das blasse
// Poster einer fehlenden Staffel und das Wünschen selbst. Wünschen ist
// keine Verwaltung; es geht auf jedem Gerät.

/// Das Poster einer fehlenden Staffel: grau und blass wie ein fehlender
/// Film einer Reihe, unten der Hinweis („Nicht vorhanden", „Kommt am …").
struct StaffelFehltPoster: View {
    @Environment(Session.self) private var session
    let staffel: FehlendeStaffel
    let breite: CGFloat
    let hoehe: CGFloat
    var corner: CGFloat = Theme.corner

    @State private var url: URL?

    var body: some View {
        Artwork(url: url, title: staffel.titel, corner: corner)
            .grayscale(1)
            .opacity(0.4)
            .frame(width: breite, height: hoehe)
            .overlay(alignment: .bottomLeading) {
                Text(staffel.marke)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.white)
                    .lineLimit(1)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(Capsule().fill(.black.opacity(0.6)))
                    .padding(8)
            }
            .accessibilityHidden(true)
            .task(id: staffel.id) { url = await session.client.staffelPosterURL(staffel) }
    }
}

/// Wünsche nach fehlenden Staffeln auf der Seite einer Serie: was gerade
/// unterwegs ist, was gewünscht wurde (sofort „Gewünscht", ohne die Seite
/// neu zu laden) und was der Server dazu sagte.
@MainActor @Observable
final class StaffelWuensche {
    /// Nach Staffelnummer: Wünsche, die seit dem Laden dazukamen.
    var gewuenscht: [Int: WunschStand] = [:]
    var laeuft: Set<Int> = []
    var meldung: [Int: String] = [:]
    /// Die Staffel ist inzwischen da (409 „schon_da"): die Seite neu laden.
    var schonDa = false

    func wunsch(_ f: FehlendeStaffel) -> WunschStand? { gewuenscht[f.staffel] ?? f.wunsch }

    func wuenschen(_ f: FehlendeStaffel, serie: ItemDetail, session: Session) async {
        guard !laeuft.contains(f.staffel), wunsch(f) == nil, f.istErschienen else { return }
        laeuft.insert(f.staffel)
        defer { laeuft.remove(f.staffel) }
        meldung[f.staffel] = nil
        do {
            let w = try await session.client.wish(serie: serie, staffel: f.staffel)
            gewuenscht[f.staffel] = WunschStand(w)
            meldung[f.staffel] = w.rueckmeldung
        } catch let e as BobcineError where e.schonDaItemId != nil {
            meldung[f.staffel] = e.errorDescription
            schonDa = true
        } catch {
            meldung[f.staffel] = Session.text(error)
        }
    }
}

/// Die Info zu einer gewählten fehlenden Staffel: Poster, Name, Stand und
/// „Wünschen" — oder, ist sie schon gewünscht, der Stand des Wunschs.
struct StaffelFehltInfo: View {
    @Environment(Session.self) private var session
    let staffel: FehlendeStaffel
    let serie: ItemDetail
    let wuensche: StaffelWuensche
    var posterBreite: CGFloat = 96

    var body: some View {
        HStack(alignment: .top, spacing: 16) {
            StaffelFehltPoster(staffel: staffel, breite: posterBreite, hoehe: posterBreite * 1.5, corner: 10)
            VStack(alignment: .leading, spacing: 6) {
                Text(staffel.titel).font(.headline)
                Text(staffel.hinweis).font(.subheadline).foregroundStyle(Theme.label2)
                Text(staffel.satz).font(.footnote).foregroundStyle(Theme.label3)
                if let w = wuensche.wunsch(staffel) {
                    Label(w.text, systemImage: w.abgelehnt ? "xmark.circle" : "checkmark.circle.fill")
                        .font(.callout.weight(.semibold))
                        .foregroundStyle(w.abgelehnt ? Theme.bad : Theme.good)
                        .padding(.top, 6)
                } else if staffel.istErschienen {
                    Button {
                        Task { await wuensche.wuenschen(staffel, serie: serie, session: session) }
                    } label: {
                        Label("Wünschen", systemImage: "plus")
                    }
                    .disabled(wuensche.laeuft.contains(staffel.staffel))
                    .padding(.top, 6)
                }
                if let m = wuensche.meldung[staffel.staffel] {
                    Text(m).font(.caption).foregroundStyle(Theme.label2)
                }
            }
            Spacer(minLength: 0)
        }
        .accessibilityElement(children: .contain)
    }
}

/// Eine fehlende Folge: blass, mit leerem Platz statt Bild, ohne Abspielen.
struct FehlendeFolgeZeile: View {
    let folge: FehlendeFolge
    var bildBreite: CGFloat = 128

    var body: some View {
        HStack(alignment: .top, spacing: 14) {
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(Theme.hairline, lineWidth: 1)
                .background(RoundedRectangle(cornerRadius: 8).fill(Theme.fill.opacity(0.5)))
                .frame(width: bildBreite, height: bildBreite * 9 / 16)
                .overlay(alignment: .bottomLeading) {
                    Text(folge.marke)
                        .font(.caption2.weight(.semibold)).foregroundStyle(.white).lineLimit(1)
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(Capsule().fill(.black.opacity(0.6)))
                        .padding(6)
                }
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 8) {
                    Text(String(folge.nr)).foregroundStyle(Theme.label3).monospacedDigit()
                    Text(folge.name).lineLimit(1)
                }
                .font(.subheadline)
                Text(folge.hinweis).font(.caption).foregroundStyle(Theme.label3)
            }
            .opacity(0.62)
            Spacer(minLength: 0)
        }
        .padding(.vertical, 10)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(folge.nr) \(folge.name), \(folge.hinweis)"))
    }
}
