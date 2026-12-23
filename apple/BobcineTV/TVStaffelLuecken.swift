// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// Eine fehlende Folge in der Folgenreihe des Fernsehers (StaffelLuecken.swift):
/// so gross wie eine vorhandene, aber blass und ohne Bild. Sie lässt sich
/// mit der Fernbedienung erreichen, damit man an ihr vorbeiblättern kann.
/// Abspielen lässt sie sich nicht; ist sie gesendet und noch nicht
/// gewünscht, wünscht OK sie (wie „Wünschen" im Browser).
struct TVFehlendeFolgeKarte: View {
    @Environment(Session.self) private var session
    let folge: FehlendeFolge
    var staffel: Int = 0
    var serie: ItemDetail? = nil
    var wuensche: StaffelWuensche? = nil

    private var wunsch: WunschStand? { wuensche?.wunsch(folge, staffel: staffel) ?? folge.wunsch }
    private var wuenschbar: Bool { wuensche != nil && serie != nil && staffel > 0 && folge.istErschienen && wunsch == nil }

    var body: some View {
        Button {
            guard wuenschbar, let wuensche, let serie else { return }
            Task { await wuensche.wuenschen(folge, staffel: staffel, serie: serie, session: session) }
        } label: {
            VStack(alignment: .leading, spacing: 10) {
                RoundedRectangle(cornerRadius: 10)
                    .strokeBorder(Theme.hairline, lineWidth: 2)
                    .background(RoundedRectangle(cornerRadius: 10).fill(Theme.fill.opacity(0.4)))
                    .frame(width: 400, height: 225)
                    .overlay(alignment: .bottomLeading) {
                        Text(folge.marke)
                            .font(.caption.weight(.semibold)).foregroundStyle(.white)
                            .padding(.horizontal, 12).padding(.vertical, 5)
                            .background(Capsule().fill(.black.opacity(0.6)))
                            .padding(12)
                    }
                Group {
                    Text(verbatim: "\(folge.nr). \(folge.name)")
                        .font(.body).lineLimit(1)
                    Text(folge.hinweis)
                        .font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
                }
                .frame(width: 400, alignment: .leading)
                .opacity(0.62)
                if let w = wunsch {
                    Label(w.text, systemImage: w.abgelehnt ? "xmark.circle" : "checkmark.circle.fill")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(w.abgelehnt ? Theme.bad : Theme.good)
                        .lineLimit(1)
                        .frame(width: 400, alignment: .leading)
                } else if wuensche?.folgeLaeuft.contains(StaffelWuensche.schluessel(staffel, folge)) == true {
                    HStack(spacing: 10) {
                        ProgressView()
                        Text("Wird gewünscht …")
                    }
                    .font(.caption.weight(.semibold)).foregroundStyle(Theme.label2)
                    .frame(width: 400, alignment: .leading)
                } else if wuenschbar {
                    Label("Wünschen", systemImage: "plus")
                        .font(.caption.weight(.semibold)).foregroundStyle(Theme.label2)
                        .frame(width: 400, alignment: .leading)
                }
                if let wuensche, let m = wuensche.folgeMeldung[StaffelWuensche.schluessel(staffel, folge)] {
                    Text(m).font(.caption2).foregroundStyle(Theme.label2).lineLimit(2)
                        .frame(width: 400, alignment: .leading)
                }
            }
        }
        .buttonStyle(.card)
        .accessibilityLabel(Text(verbatim: "\(folge.nr) \(folge.name), \(folge.hinweis)"))
        .accessibilityHint(wuenschbar ? Text("Wünschen") : Text(verbatim: ""))
    }
}
