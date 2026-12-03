// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Titelvorschläge beim Wünschen auf dem Fernseher — dieselben wie auf
// iPhone, iPad, Mac und im Browser (GET /wishes/vorschlaege, von TMDb).
//
// Auf dem Fernseher verdeckt die Bildschirmtastatur die Seite, solange
// getippt wird. Darum stehen die Vorschläge nicht in einer Liste unter dem
// Feld, sondern als Reihe von Postern darunter: Nach „Fertig" geht der
// Fokus auf den ersten, mit links und rechts durch die Titel, OK wünscht
// genau diesen. Was schon da ist, öffnet mit OK die Titelseite; was schon
// gewünscht ist, bleibt erreichbar, tut aber nichts.

enum TVWunschVorschlaege {
    /// Die Vorschläge zur Eingabe (ab zwei Zeichen), höchstens zehn. nil,
    /// wenn es keine geben kann: der Server hat keinen TMDb-Schlüssel oder
    /// kennt den Weg noch nicht — dann wünscht „Fertig" gleich den Text.
    static func laden(_ session: Session, _ text: String) async -> [WunschVorschlag]? {
        guard text.count >= 2 else { return [] }
        do {
            let antwort = try await session.client.wunschVorschlaege(text)
            if antwort.ohneSchluessel == true { return nil }
            return Array(antwort.vorschlaege.prefix(10))
        } catch {
            return BobcineError.fehltAufServer(error) ? nil : []
        }
    }
}

/// Eine Reihe Vorschläge mit Überschrift.
struct TVWunschVorschlagReihe: View {
    let vorschlaege: [WunschVorschlag]
    /// Wohin der Fokus gehen soll, wenn die Reihe nach der Eingabe kommt.
    var fokus: FocusState<String?>.Binding
    /// Fehlende Staffeln einer Serie wünschen, die schon da ist
    /// (StaffelLuecken.swift) — nil: keine Staffel-Knöpfe.
    var staffelnWaehlen: ((WunschVorschlag, [Int]) -> Void)? = nil
    let waehlen: (WunschVorschlag) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Vorschläge").font(.title3.weight(.semibold))
            ScrollView(.horizontal, showsIndicators: false) {
                LazyHStack(alignment: .top, spacing: 40) {
                    ForEach(vorschlaege) { v in
                        TVWunschVorschlagKarte(vorschlag: v, waehlen: waehlen)
                            .focused(fokus, equals: v.id)
                    }
                }
                .padding(.vertical, 30)
                .padding(.horizontal, 10)
            }
            // Serien, die schon da sind, aber Staffeln fehlen: „Staffel 1 da
            // · Staffel 2 fehlt" und je fehlender Staffel ein Knopf.
            if let staffelnWaehlen {
                ForEach(vorschlaege.filter { $0.schonDa && !($0.staffeln?.fehlend ?? []).isEmpty }) { v in
                    TVStaffelVorschlaege(vorschlag: v, waehlen: staffelnWaehlen)
                }
            }
        }
    }
}

/// Die fehlenden Staffeln einer Serie, die schon da ist: der Stand und
/// „Staffel 2 wünschen" je Staffel, bei mehreren auch alle auf einmal.
struct TVStaffelVorschlaege: View {
    let vorschlag: WunschVorschlag
    let waehlen: (WunschVorschlag, [Int]) -> Void

    var body: some View {
        let st = vorschlag.staffeln
        VStack(alignment: .leading, spacing: 12) {
            Text(verbatim: vorschlag.titel + " · " + (st?.stand ?? ""))
                .font(.callout.weight(.medium))
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 24) {
                    ForEach(st?.fehlend ?? []) { f in
                        Button {
                            if f.wunsch == nil { waehlen(vorschlag, [f.nr]) }
                        } label: {
                            HStack(spacing: 10) {
                                Image(systemName: f.wunsch == nil ? "plus.circle" : "checkmark.circle.fill")
                                Text(verbatim: f.wunsch.map { f.knopf + " · " + $0.text }
                                     ?? (f.schonGewuenscht == true ? f.knopf + " · " + Self.schonGewuenscht : f.knopf))
                            }
                            .font(.callout)
                        }
                    }
                    if let st, (st.fehlend ?? []).count > 1, st.offen.count > 1 {
                        Button {
                            waehlen(vorschlag, st.offen.map(\.nr))
                        } label: {
                            Label("Alle fehlenden Staffeln wünschen", systemImage: "plus.circle.fill")
                                .font(.callout)
                        }
                    }
                }
                .padding(.vertical, 12)
                .padding(.horizontal, 10)
            }
            .focusSection()
        }
    }

    private static var schonGewuenscht: String {
        String(localized: "Schon gewünscht", bundle: .bobcine, locale: .bobcine)
    }
}

/// Ein Vorschlag: Poster, Titel, „2021 · Film" — und oben am Poster, ob er
/// schon da oder schon gewünscht ist.
struct TVWunschVorschlagKarte: View {
    @Environment(Session.self) private var session
    let vorschlag: WunschVorschlag
    let waehlen: (WunschVorschlag) -> Void
    @State private var url: URL?

    var body: some View {
        Group {
            if vorschlag.schonDa, let itemId = vorschlag.itemId, !itemId.isEmpty {
                NavigationLink { TVDetailView(itemId: itemId) } label: { karte }
            } else {
                Button {
                    if !vorschlag.schonDa && !vorschlag.schonGewuenscht { waehlen(vorschlag) }
                } label: { karte }
            }
        }
        .buttonStyle(.card)
        .task(id: vorschlag.id) { url = await session.client.wunschPosterURL(vorschlag) }
    }

    private var karte: some View {
        VStack(alignment: .leading, spacing: 8) {
            Artwork(url: url, title: vorschlag.titel, corner: 10)
                .frame(width: 200, height: 300)
                .overlay(alignment: .topTrailing) { abzeichen.padding(10) }
            Text(vorschlag.titel).font(.callout.weight(.medium)).lineLimit(2)
                .frame(width: 200, alignment: .leading)
            Text(vorschlag.zeile).font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
                .frame(width: 200, alignment: .leading)
        }
        .padding(.bottom, 8)
    }

    @ViewBuilder
    private var abzeichen: some View {
        if vorschlag.schonDa {
            Text("Schon da")
                .font(.caption.weight(.semibold)).foregroundStyle(.white)
                .padding(.horizontal, 12).padding(.vertical, 5)
                .background(Capsule().fill(Theme.good))
        } else if vorschlag.schonGewuenscht {
            Text("Schon gewünscht")
                .font(.caption.weight(.semibold)).foregroundStyle(.white)
                .padding(.horizontal, 12).padding(.vertical, 5)
                .background(Capsule().fill(.black.opacity(0.65)))
        } else {
            Image(systemName: "plus.circle.fill")
                .font(.system(size: 34)).symbolRenderingMode(.palette)
                .foregroundStyle(.white, Theme.accent)
        }
    }
}

/// „Steht schon in der Bibliothek" — nach einem Wunsch, den der Server mit
/// 409 „schon_da" beantwortet hat. „Ansehen" öffnet den Titel.
struct TVSchonDaHinweis: View {
    let itemId: String
    let meldung: String

    var body: some View {
        HStack(spacing: 30) {
            Label(meldung, systemImage: "checkmark.circle.fill")
                .font(.title3.weight(.medium)).foregroundStyle(Theme.good)
            NavigationLink { TVDetailView(itemId: itemId) } label: {
                Text("Ansehen")
            }
        }
    }
}
