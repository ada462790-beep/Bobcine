// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// „Lizenzen der Drittsoftware" unter Einstellungen › Über — auf iPhone,
// iPad, Mac und Apple TV.
//
// Apache-2.0 und die Open-Source-Teile im Cast-SDK verlangen, dass Lizenztext
// und Hinweise jede Kopie begleiten. Ein Link ins Release-Repository reicht
// dafür nicht (DRITTSOFTWARE.md, offener Punkt 2): Die Texte liegen im
// App-Bündel — apple/Lizenzen/drittsoftware.json nennt die Pakete, die
// Texte kommen aus apple/Lizenzen und lizenztexte/. Was ein Paket nur auf
// einer Plattform einbaut (das Cast-SDK nur auf iPhone und iPad), steht nur
// dort.

/// Ein Paket von Dritten, wie drittsoftware.json es nennt.
struct DrittPaket: Decodable, Identifiable, Hashable {
    let name: String
    let fassung: String
    let lizenz: String
    let quelle: String?
    /// Die Bedingungen des Herausgebers, wenn es keinen Lizenztext gibt,
    /// den die App mitbringen darf (das Cast-SDK selbst ist proprietär).
    let bedingungen: String?
    let plattformen: [String]
    /// Dateinamen im App-Bündel.
    let texte: [String]

    var id: String { name }

    /// „4.8.6 · Apache-2.0"
    var zeile: String { [fassung, lizenz].filter { !$0.isEmpty }.joined(separator: " · ") }
}

enum Drittsoftware {
    private struct Datei: Decodable { let pakete: [DrittPaket] }

    /// Wie drittsoftware.json die laufende Plattform nennt.
    static var plattform: String {
        #if os(tvOS)
        "tvos"
        #elseif os(macOS)
        "macos"
        #else
        "ios"
        #endif
    }

    /// Die Pakete, die in dieser App stecken. Leer, wenn keine — oder wenn
    /// die Liste im Bündel fehlt (dann sagt die Seite das).
    static func pakete(in bundle: Bundle = .main) -> [DrittPaket]? {
        guard let url = bundle.url(forResource: "drittsoftware", withExtension: "json"),
              let daten = try? Data(contentsOf: url),
              let datei = try? JSONDecoder().decode(Datei.self, from: daten) else { return nil }
        return datei.pakete.filter { $0.plattformen.contains(plattform) }
    }

    /// Ein Text aus dem Bündel, in Abschnitte geteilt — ein einziger
    /// riesiger Text (die Hinweise des Cast-SDK sind rund 180 KB) wäre für
    /// SwiftUI eine teure Ansicht; Abschnitte lassen sich faul zeichnen.
    static func abschnitte(_ datei: String, in bundle: Bundle = .main) -> [String] {
        let url = URL(fileURLWithPath: datei)
        guard let pfad = bundle.url(forResource: url.deletingPathExtension().lastPathComponent,
                                    withExtension: url.pathExtension),
              let text = try? String(contentsOf: pfad, encoding: .utf8) else { return [] }
        var teile: [String] = []
        var stueck = ""
        for absatz in text.components(separatedBy: "\n\n") {
            if !stueck.isEmpty { stueck += "\n\n" }
            stueck += absatz
            if stueck.count > 1500 {
                teile.append(stueck)
                stueck = ""
            }
        }
        if !stueck.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { teile.append(stueck) }
        return teile
    }
}

/// Die Liste der Pakete.
struct DrittsoftwareView: View {
    private let pakete = Drittsoftware.pakete()

    var body: some View {
        List {
            if let pakete, !pakete.isEmpty {
                Section {
                    ForEach(pakete) { paket in
                        NavigationLink {
                            LizenztextView(paket: paket)
                        } label: {
                            VStack(alignment: .leading, spacing: 3) {
                                Text(verbatim: paket.name)
                                Text(verbatim: paket.zeile).font(.caption).foregroundStyle(Theme.label2)
                            }
                        }
                    }
                } footer: {
                    Text("Dazu kommen nur Systemframeworks von Apple; sie gehören zum Betriebssystem.").abschnittFuss()
                }
            } else {
                Text("Diese App enthält keine Software von Dritten — nur Systemframeworks von Apple, die zum Betriebssystem gehören.")
                    .foregroundStyle(Theme.label2)
            }
        }
        .seitenGrund()
        .seitenTitel(String(localized: "Lizenzen der Drittsoftware", bundle: .bobcine, locale: .bobcine))
    }
}

/// Ein Paket mit seinen Lizenztexten.
struct LizenztextView: View {
    let paket: DrittPaket
    @State private var abschnitte: [String] = []

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 12) {
                Text(verbatim: paket.name).font(.title2.weight(.semibold))
                Text(verbatim: paket.zeile).font(.subheadline).foregroundStyle(Theme.label2)
                #if os(tvOS)
                // Kein Browser auf dem Fernseher: die Adressen nur zeigen.
                if let quelle = paket.quelle { Text(verbatim: quelle).font(.caption).foregroundStyle(Theme.label2) }
                if let bedingungen = paket.bedingungen {
                    Text(verbatim: bedingungen).font(.caption).foregroundStyle(Theme.label2)
                }
                #else
                if let quelle = paket.quelle, let url = URL(string: quelle) {
                    Link("Website des Herausgebers", destination: url)
                }
                if let bedingungen = paket.bedingungen, let url = URL(string: bedingungen) {
                    Link("Bedingungen des Herausgebers", destination: url)
                }
                #endif
                ForEach(Array(abschnitte.enumerated()), id: \.offset) { _, text in
                    abschnitt(text)
                }
            }
            .padding(20)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .seitenGrund()
        .seitenTitel(paket.name)
        .task {
            abschnitte = paket.texte.flatMap { Drittsoftware.abschnitte($0) }
        }
    }

    @ViewBuilder
    private func abschnitt(_ text: String) -> some View {
        #if os(tvOS)
        // Ohne Fokus scrollt tvOS nicht: jeder Abschnitt nimmt ihn an.
        Text(verbatim: text).font(.caption2.monospaced())
            .frame(maxWidth: .infinity, alignment: .leading)
            .focusable()
        #else
        Text(verbatim: text).font(.footnote.monospaced())
            .textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
        #endif
    }
}
