// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// Der Schriftzug eines Titels (freigestellt) statt des Titels in Schrift —
/// im Vorschlag oben auf der Startseite, wie im Browser (hero-logo). Anders
/// als `MedienBild` eingepasst, nicht beschnitten. Lädt er nicht, steht der
/// Titel da (`ersatz`); solange er lädt, hält eine leere Fläche den Platz.
/// App und Apple TV teilen sich diese Ansicht.
struct TitelLogo<Ersatz: View>: View {
    let url: URL
    let titel: String
    var maxBreite: CGFloat
    var maxHoehe: CGFloat
    @ViewBuilder var ersatz: () -> Ersatz

    var body: some View {
        AsyncImage(url: url) { phase in
            switch phase {
            case .success(let image):
                image.resizable().scaledToFit()
                    .frame(maxWidth: maxBreite, maxHeight: maxHoehe, alignment: .leading)
                    .accessibilityLabel(titel)
                    .accessibilityAddTraits(.isHeader)
            case .failure:
                ersatz()
            default:
                Color.clear.frame(width: 1, height: maxHoehe * 0.8)
            }
        }
    }
}

extension APIClient {
    /// Die Adresse des Schriftzugs; nil, wenn der Titel keinen hat. Ohne
    /// Breite: der Server rechnet Schriftzüge nicht herunter (bildgroesse.go).
    func logoURL(for item: Item) -> URL? {
        guard let logo = item.logo, !logo.isEmpty else { return nil }
        return artworkURL(itemId: item.id, kind: "logo", stand: item.bildStand("logo"))
    }
}
