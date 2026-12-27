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
/// Mit `titelBeimWarten` steht der Titel auch dann da, wenn der Schriftzug
/// nach einer Sekunde noch nicht gekommen ist (langsame Verbindung von
/// unterwegs) — sonst stünde im grossen Bild so lange gar kein Titel.
/// App und Apple TV teilen sich diese Ansicht.
struct TitelLogo<Ersatz: View>: View {
    let url: URL
    let titel: String
    var maxBreite: CGFloat
    var maxHoehe: CGFloat
    var titelBeimWarten = false
    @ViewBuilder var ersatz: () -> Ersatz
    @State private var dauert = false

    var body: some View {
        ServerBild(url: url) { phase in
            switch phase {
            case .success(let image):
                image.resizable().scaledToFit()
                    .frame(maxWidth: maxBreite, maxHeight: maxHoehe, alignment: .leading)
                    .accessibilityLabel(titel)
                    .accessibilityAddTraits(.isHeader)
            case .failure:
                ersatz()
            default:
                if titelBeimWarten, dauert {
                    ersatz()
                } else {
                    Color.clear.frame(width: 1, height: maxHoehe * 0.8)
                }
            }
        }
        .task(id: url) {
            dauert = false
            guard titelBeimWarten else { return }
            try? await Task.sleep(for: .seconds(1))
            if !Task.isCancelled { dauert = true }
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
