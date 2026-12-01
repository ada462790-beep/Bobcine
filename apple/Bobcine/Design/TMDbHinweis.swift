// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import SwiftUI
import BobcineKit

/// Der Hinweis auf TMDB in den Einstellungen — auf iPhone, iPad, Mac und
/// Apple TV. TMDB verlangt sein Logo unverändert und kleiner als das
/// eigene, dazu den Satz, dass Bobcine die API nutzt, aber nicht von TMDB
/// unterstützt wird. Das Logo ist TMDBs offizielles („Primary short"),
/// dasselbe wie im Browser (web/tmdb.svg), im Bildkatalog als „TMDb".
struct TMDbHinweis: View {
    var body: some View {
        Section {
            VStack(alignment: .leading, spacing: 8) {
                logo
                Text("Dieses Produkt verwendet die TMDB-API, wird aber von TMDB weder unterstützt noch zertifiziert.")
                    .font(.caption)
                    .foregroundStyle(Theme.label2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.vertical, 4)
            #if os(tvOS)
            // Der Fernseher öffnet keine Webseiten; die Adresse steht da.
            .focusable()
            #endif
        } header: {
            Text("Daten")
        }
    }

    @ViewBuilder
    private var logo: some View {
        let bild = Image("TMDb")
            .resizable()
            .scaledToFit()
            .frame(height: Self.hoehe)
            .accessibilityLabel(Text(verbatim: "The Movie Database (TMDB)"))  // sprache: fest (Name)
        #if os(tvOS)
        HStack(spacing: 16) {
            bild
            Text(verbatim: "themoviedb.org").font(.caption).foregroundStyle(Theme.label2)
        }
        #else
        Link(destination: URL(string: "https://www.themoviedb.org")!) { bild }
            .buttonStyle(.plain)
        #endif
    }

    private static var hoehe: CGFloat {
        #if os(tvOS)
        20
        #else
        12
        #endif
    }
}
