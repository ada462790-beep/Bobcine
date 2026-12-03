// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// Eine fehlende Folge in der Folgenreihe des Fernsehers (StaffelLuecken.swift):
/// so gross wie eine vorhandene, aber blass und ohne Bild. Sie lässt sich
/// mit der Fernbedienung erreichen, damit man an ihr vorbeiblättern kann;
/// OK tut nichts — abspielen lässt sie sich nicht.
struct TVFehlendeFolgeKarte: View {
    let folge: FehlendeFolge

    var body: some View {
        Button {} label: {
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
            }
        }
        .buttonStyle(.card)
        .accessibilityLabel(Text(verbatim: "\(folge.nr) \(folge.name), \(folge.hinweis)"))
    }
}
