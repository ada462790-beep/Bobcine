// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

#if os(macOS)
import AppKit
import SwiftUI
import BobcineKit

extension Notification.Name {
    /// „Von Bobine übernehmen …" aus dem Menü des Mac.
    static let bobcineVonBobine = Notification.Name("org.bobcine.vonbobine")
}

/// Mac: Bobcine hiess früher Bobine. Lief die Bobine-App schon in der App
/// Sandbox, liegen Serverliste, Einstellungen und Downloads in deren
/// Container, an den die neue App nicht von selbst darf (MacUebernahme in
/// BobcineKit). Ist die alte App noch installiert und kennt die neue noch
/// keinen Server, fragt sie einmal; sonst geht es jederzeit über das Menü.
@MainActor
struct MacUebernahmeAngebot: ViewModifier {
    @Environment(Session.self) private var session
    @State private var fragen = false
    @State private var ergebnis: String?
    @State private var laeuft = false

    func body(content: Content) -> some View {
        content
            .task {
                if MacUebernahme.lohntSich(),
                   NSWorkspace.shared.urlForApplication(withBundleIdentifier: MacUebernahme.alteKennung) != nil {
                    fragen = true
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: .bobcineVonBobine)) { _ in
                ordnerWaehlen()
            }
            .alert("Daten von Bobine übernehmen?", isPresented: $fragen) {
                Button("Ordner wählen …") { ordnerWaehlen() }
                Button("Nicht jetzt", role: .cancel) {
                    UserDefaults.standard.set(true, forKey: MacUebernahme.erledigtSchluessel)
                }
            } message: {
                Text("Bobcine hiess früher Bobine. Serverliste, Einstellungen und Downloads der Bobine-App lassen sich übernehmen: Wähle im nächsten Fenster ihren Ordner „Data“ (er ist schon ausgewählt) und klicke auf „Übernehmen“. Kopiert wird nur, die Bobine-App bleibt, bis du sie löschst.")
            }
            .alert("Von Bobine übernehmen", isPresented: Binding(
                get: { ergebnis != nil }, set: { if !$0 { ergebnis = nil } })) {
                Button("OK") {}
            } message: {
                Text(verbatim: ergebnis ?? "")
            }
    }

    private func ordnerWaehlen() {
        guard !laeuft else { return }
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.showsHiddenFiles = true
        panel.directoryURL = MacUebernahme.alterContainer
        panel.prompt = String(localized: "Übernehmen", bundle: .bobcine, locale: .bobcine)
        panel.message = String(localized: "Den Ordner „Data“ der Bobine-App wählen (~/Library/Containers/org.bobine.app/Data).", bundle: .bobcine, locale: .bobcine)
        guard panel.runModal() == .OK, let ordner = panel.url else { return }
        laeuft = true
        Task {
            let ziel = Downloads.ordner
            let ausgang = await Task.detached { () -> Result<MacUebernahme.Ergebnis, Error> in
                Result { try MacUebernahme.ausOrdner(ordner, downloads: ziel) }
            }.value
            laeuft = false
            switch ausgang {
            case .success:
                ergebnis = String(localized: "Serverliste, Einstellungen und Downloads sind übernommen. Melde dich einmal neu an — die Anmeldung kommt aus Sicherheitsgründen nicht mit. Die Downloads erscheinen nach einem Neustart von Bobcine.", bundle: .bobcine, locale: .bobcine)
                await session.start()
            case .failure(let fehler) where (fehler as? MacUebernahme.Fehler) == .schonEingerichtet:
                ergebnis = String(localized: "Bobcine kennt schon einen Server. Damit nichts verloren geht, wurde nichts übernommen.", bundle: .bobcine, locale: .bobcine)
            case .failure:
                ergebnis = String(localized: "In diesem Ordner liegen keine Daten der Bobine-App. Gemeint ist der Ordner „Data“ in ~/Library/Containers/org.bobine.app.", bundle: .bobcine, locale: .bobcine)
            }
        }
    }
}

extension View {
    /// Siehe `MacUebernahmeAngebot`.
    func macUebernahme() -> some View { modifier(MacUebernahmeAngebot()) }
}
#endif
