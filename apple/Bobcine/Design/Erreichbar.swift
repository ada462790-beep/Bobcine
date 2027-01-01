// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Was alle Apps zeigen, wenn der Server nicht antwortet: ein Rad, das nicht
// ewig stumm dreht, ein Balken über der Seite, und das Neuladen, sobald der
// Server zurück ist. Die Logik steht in BobcineKit (Erreichbarkeit.swift).

/// Das Rad, während eine Seite lädt. Nach fünf Sekunden sagt es dazu, was
/// los ist: Der Server ist langsam — oder gar nicht da.
struct LadeRad: View {
    @Environment(Session.self) private var session
    @State private var lange = false

    var body: some View {
        VStack(spacing: 14) {
            ProgressView().controlSize(.large)
            if session.ohneServer {
                Text("Dein Server antwortet nicht. Bobcine verbindet sich von selbst wieder.")
            } else if lange {
                Text("Das dauert länger als sonst …")
            }
        }
        .font(.callout)
        .foregroundStyle(Theme.label2)
        .multilineTextAlignment(.center)
        .frame(maxWidth: 420)
        .task {
            try? await Task.sleep(for: .seconds(5))
            if !Task.isCancelled { lange = true }
        }
    }
}

extension View {
    /// Noch einmal laden, sobald der Server nach einem Ausfall wieder
    /// antwortet — so steht nie eine Seite mit „nicht erreichbar" da, obwohl
    /// er längst zurück ist.
    func wennWiederDa(_ tun: @escaping @MainActor () async -> Void) -> some View {
        modifier(WiederDaModifier(tun: tun))
    }
}

private struct WiederDaModifier: ViewModifier {
    @Environment(Session.self) private var session
    let tun: @MainActor () async -> Void
    func body(content: Content) -> some View {
        content.onChange(of: session.wiederDa) { Task { await tun() } }
    }
}

/// Angemeldet, aber der Server ist weg: ein schmaler Balken, der stehen
/// bleibt, bis er wieder da ist.
struct OhneServerBalken: View {
    @Environment(Session.self) private var session

    var body: some View {
        if session.ohneServer {
            Button { session.erneutVerbinden() } label: {
                Label("Server nicht erreichbar – Bobcine verbindet sich von selbst", systemImage: "wifi.slash")
                    .font(.footnote.weight(.medium))
                    .multilineTextAlignment(.leading)
                    .padding(.horizontal, 16).padding(.vertical, 10)
                    .foregroundStyle(.white)
                    .background(Capsule().fill(Color(white: 0.16)))
                    .overlay(Capsule().strokeBorder(.white.opacity(0.12)))
            }
            .buttonStyle(.plain)
            .accessibilityHint(Text("Erneut versuchen"))
            .accessibilityIdentifier("ohne-server")
            .padding(.horizontal, 16)
            .transition(.opacity)
        }
    }
}

/// Die Zeilen, die auf jeder Seite „nicht erreichbar" gleich sind: was
/// versucht wurde und was dabei herauskam.
struct VersuchteWege: View {
    let stand: Unerreichbar

    #if os(tvOS)
    private static let symbolBreite: CGFloat = 52
    #else
    private static let symbolBreite: CGFloat = 24
    #endif

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if stand.ohneNetz {
                Label("Dieses Gerät hat gerade kein Netz.", systemImage: "wifi.slash")
            }
            if stand.lokalGesperrt {
                Text(verbatim: Unerreichbar.lokalHinweis)
                    .fixedSize(horizontal: false, vertical: true)
            }
            ForEach(stand.versuche) { v in
                HStack(alignment: .firstTextBaseline, spacing: 10) {
                    Image(systemName: v.aussen ? "globe" : "house")
                        .frame(width: Self.symbolBreite)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(v.aussen ? "Unterwegs" : "Zu Hause")
                        Text(verbatim: v.adresse).foregroundStyle(Theme.label2)
                    }
                    Spacer(minLength: 12)
                    if let grund = v.grund {
                        Text(verbatim: grund).foregroundStyle(Theme.label2)
                    } else if stand.sucht {
                        ProgressView().controlSize(.small)
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}
