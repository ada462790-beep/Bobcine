// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI

/// Zeilen mit Bezeichnung und Wert (LabeledContent) bei den grössten
/// Schriften der Bedienungshilfen: der Wert unter die Bezeichnung statt
/// daneben. Nebeneinander blieb am iPhone für den Wert kaum Platz, und er
/// endete in „…". Sonst wie gewohnt.
struct ZeileGrosseSchrift: LabeledContentStyle {
    func makeBody(configuration: Configuration) -> some View {
        ZeileGrosseSchriftInhalt(configuration: configuration)
    }
}

private struct ZeileGrosseSchriftInhalt: View {
    let configuration: LabeledContentStyleConfiguration
    @Environment(\.dynamicTypeSize) private var schrift

    var body: some View {
        if schrift.isAccessibilitySize {
            VStack(alignment: .leading, spacing: 4) {
                configuration.label
                    .fixedSize(horizontal: false, vertical: true)
                configuration.content
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
        } else {
            LabeledContent(configuration)
                .labeledContentStyle(.automatic)
        }
    }
}
