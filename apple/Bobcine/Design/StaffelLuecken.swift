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

    // MARK: Fehlende Folgen

    /// Nach „Staffel:Folge": Wünsche für einzelne Folgen seit dem Laden.
    var folgeGewuenscht: [String: WunschStand] = [:]
    var folgeLaeuft: Set<String> = []
    var folgeMeldung: [String: String] = [:]
    /// „Fehlende Folgen wünschen" läuft gerade — und was dabei herauskam.
    var alleLaeuft = false
    var alleMeldung: String?

    static func schluessel(_ staffel: Int, _ f: FehlendeFolge) -> String { "\(staffel):\(f.nr)" }

    func wunsch(_ f: FehlendeFolge, staffel: Int) -> WunschStand? {
        folgeGewuenscht[Self.schluessel(staffel, f)] ?? f.wunsch
    }

    func wuenschen(_ f: FehlendeFolge, staffel: Int, serie: ItemDetail, session: Session) async {
        let k = Self.schluessel(staffel, f)
        guard staffel > 0, !folgeLaeuft.contains(k), wunsch(f, staffel: staffel) == nil, f.istErschienen else { return }
        folgeLaeuft.insert(k)
        defer { folgeLaeuft.remove(k) }
        folgeMeldung[k] = nil
        do {
            let w = try await session.client.wish(serie: serie, staffel: staffel, folge: f.nr)
            folgeGewuenscht[k] = WunschStand(w)
            folgeMeldung[k] = w.rueckmeldung
        } catch let e as BobcineError where e.schonDaItemId != nil {
            folgeMeldung[k] = e.errorDescription
            schonDa = true
        } catch {
            folgeMeldung[k] = Session.text(error)
        }
    }

    /// Ob „Fehlende Folgen wünschen" noch etwas anlegen würde — auch mit
    /// dem, was seit dem Laden schon gewünscht wurde.
    func nochOffen(_ d: ItemDetail?) -> Bool {
        guard let d, StaffelLuecken.offenZuWuenschen(d) > 0 else { return false }
        if (d.fehlendeStaffeln ?? []).contains(where: { $0.wuenschbar && gewuenscht[$0.staffel] == nil }) { return true }
        return (d.fehlendeFolgen ?? []).contains { s in
            (s.folgen ?? []).contains { $0.wuenschbar && folgeGewuenscht[Self.schluessel(s.staffel, $0)] == nil }
        }
    }

    /// Alle fehlenden, gesendeten Staffeln und Folgen auf einmal wünschen;
    /// danach lädt die Seite neu (schonDa), damit jede ihren Stand zeigt.
    func alleWuenschen(serie: ItemDetail, session: Session) async {
        guard !alleLaeuft else { return }
        alleLaeuft = true
        defer { alleLaeuft = false }
        alleMeldung = nil
        do {
            let n = try await session.client.fehlendeWuenschen(serie: serie.item.id)
            alleMeldung = n.satz
            gewuenscht = [:]
            folgeGewuenscht = [:]
            schonDa = true
        } catch {
            alleMeldung = Session.text(error)
        }
    }
}

/// „Fehlende Folgen wünschen" neben „Staffel als gesehen markieren" — wie
/// im Browser; darunter, was dabei herauskam.
struct FehlendeWuenschenKnopf: View {
    @Environment(Session.self) private var session
    let serie: ItemDetail
    let wuensche: StaffelWuensche

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if wuensche.nochOffen(serie) {
                Button {
                    Task { await wuensche.alleWuenschen(serie: serie, session: session) }
                } label: {
                    HStack(spacing: 8) {
                        Label("Fehlende Folgen wünschen", systemImage: "plus.circle")
                        // Das kann bei langen Serien ein paar Sekunden dauern.
                        if wuensche.alleLaeuft { ProgressView().kleinesRad() }
                    }
                }
                #if os(tvOS)
                .buttonStyle(.bordered)
                #else
                .buttonStyle(QuietButtonStyle())
                #endif
                .disabled(wuensche.alleLaeuft)
            }
            if let m = wuensche.alleMeldung {
                Text(m).font(.caption).foregroundStyle(Theme.label2)
            }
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
                        HStack(spacing: 8) {
                            Label("Wünschen", systemImage: "plus")
                            if wuensche.laeuft.contains(staffel.staffel) { ProgressView().kleinesRad() }
                        }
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

/// Eine fehlende Folge: blass, mit leerem Platz statt Bild, ohne Abspielen —
/// rechts statt „Ansehen" „Wünschen" oder der Stand des Wunschs (auch eines
/// offenen für die ganze Staffel), wie im Browser.
struct FehlendeFolgeZeile: View {
    @Environment(Session.self) private var session
    let folge: FehlendeFolge
    var staffel: Int = 0
    var serie: ItemDetail? = nil
    var wuensche: StaffelWuensche? = nil
    var bildBreite: CGFloat = 128

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 14) {
                inhalt
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(Text(verbatim: "\(folge.nr) \(folge.name), \(folge.hinweis)"))
                aktion
            }
            if let wuensche, let m = wuensche.folgeMeldung[StaffelWuensche.schluessel(staffel, folge)] {
                Text(m).font(.caption).foregroundStyle(Theme.label2).padding(.bottom, 6)
            }
        }
        .padding(.vertical, 10)
    }

    @ViewBuilder
    private var aktion: some View {
        if let wuensche, let serie, staffel > 0 {
            if let w = wuensche.wunsch(folge, staffel: staffel) {
                Label(w.text, systemImage: w.abgelehnt ? "xmark.circle" : "checkmark.circle.fill")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(w.abgelehnt ? Theme.bad : Theme.good)
                    .lineLimit(1)
            } else if wuensche.folgeLaeuft.contains(StaffelWuensche.schluessel(staffel, folge)) {
                // Statt des Knopfs, solange der Wunsch unterwegs ist.
                ProgressView().kleinesRad()
                    .accessibilityLabel(Text("Wird gewünscht …"))
            } else if folge.istErschienen {
                Button {
                    Task { await wuensche.wuenschen(folge, staffel: staffel, serie: serie, session: session) }
                } label: {
                    Label("Wünschen", systemImage: "plus")
                }
                .buttonStyle(QuietButtonStyle())
                .disabled(wuensche.folgeLaeuft.contains(StaffelWuensche.schluessel(staffel, folge)))
                .accessibilityLabel(Text("„\(folge.name)“ wünschen"))
            }
        }
    }

    private var inhalt: some View {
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
    }
}

private extension View {
    /// Ein kleines Rad neben einem Knopf — am Apple TV gibt es nur die eine Grösse.
    @ViewBuilder func kleinesRad() -> some View {
        #if os(tvOS)
        self
        #else
        self.controlSize(.small)
        #endif
    }
}
