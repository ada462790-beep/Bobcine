// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if os(macOS)
import SwiftUI
import BobcineKit

/// Verwaltung am Mac: „Bobcine Plus" — Stufe, Ablauf, Schlüssel eintragen,
/// automatisch verlängern (wie im Browser, plus.js). Sehen dürfen alle mit
/// Verwaltung, ändern nur der Besitzer.
///
/// Der Link „Preise auf bobcine.com": Eine Mac-App ausserhalb des App
/// Store darf auf den eigenen Shop verweisen. Für den App Store wird mit
/// der Bedingung BOBCINE_APP_STORE gebaut (SWIFT_ACTIVE_COMPILATION_CONDITIONS,
/// siehe README.md, „Bobcine Plus und Pro“) — dann fehlt der Link, und es bleibt beim
/// Eintragen eines Schlüssels.
@MainActor
struct PlusVerwaltungView: View {
    @Environment(Session.self) private var session
    @State private var stand: LizenzStand?
    @State private var schluessel = ""
    @State private var fehler: String?
    @State private var meldung: String?
    @State private var arbeitet = false
    @State private var entfernenFragen = false

    var body: some View {
        Form {
            if let meldung {
                Section { Label(meldung, systemImage: "checkmark.circle") }
            }
            if let fehler {
                Section { Text(verbatim: fehler).foregroundStyle(Theme.bad) }
            }
            if let s = stand {
                Section {
                    LabeledContent {
                        Text(verbatim: stufeText(s))
                    } label: {
                        Text("Stufe")
                    }
                    if let l = s.lizenz {
                        LabeledContent {
                            VStack(alignment: .trailing, spacing: 2) {
                                Text(verbatim: l.gueltigBis.map(tag) ?? String(localized: "ohne Ablauf", bundle: .bobcine, locale: .bobcine))
                                if s.kulanz == true, let bis = s.kulanzBis {
                                    Text("Abgelaufen – gilt noch bis \(tag(bis))")
                                        .font(.caption).foregroundStyle(Theme.warn)
                                } else if s.abgelaufen {
                                    Text("Abgelaufen – es gilt Gratis")
                                        .font(.caption).foregroundStyle(Theme.bad)
                                }
                            }
                        } label: {
                            Text("Gültig bis")
                        }
                    }
                    if let p = s.profile {
                        LabeledContent {
                            Text(verbatim: p.grenze > 0
                                 ? String(localized: "\(p.anzahl) von \(p.grenze)", bundle: .bobcine, locale: .bobcine)
                                 : String(localized: "\(p.anzahl), unbegrenzt", bundle: .bobcine, locale: .bobcine))
                        } label: {
                            Text("Profile")
                        }
                    }
                    LabeledContent {
                        Text(verbatim: s.serverKennung)
                            .font(.system(.body, design: .monospaced))
                            .textSelection(.enabled)
                    } label: {
                        Text("Server-Kennung")
                    }
                    if let f = s.fehler {
                        Text(verbatim: fehlerText(f)).foregroundStyle(Theme.bad)
                    }
                    if session.isOwner, let l = s.lizenz, !l.ultimate {
                        Toggle("Automatisch verlängern", isOn: Binding(
                            get: { s.automatisch },
                            set: { neu in Task { await automatisch(neu) } }))
                            .disabled(!s.erneuernMoeglich || arbeitet)
                    }
                } header: {
                    Text("Bobcine Plus")
                } footer: {
                    VStack(alignment: .leading, spacing: 6) {
                        if !s.paywall {
                            Text("Die Paywall ist ausgeschaltet (BOBCINE_PAYWALL) – alle Funktionen sind frei. Einen Schlüssel kannst du trotzdem schon eintragen.")
                        }
                        if s.platzhalter {
                            Text("Achtung: Eingebaut ist der Platzhalter-Prüfschlüssel. Damit kann jeder Schlüssel ausstellen – nur zum Testen.")
                        }
                        Text("Beim automatischen Verlängern schickt Bobcine nur die Lizenz-ID an bobcine.com – höchstens einmal am Tag und nur in der letzten Woche vor dem Ablauf.")
                    }
                }

                if session.isOwner {
                    Section {
                        TextField(text: $schluessel, prompt: Text(verbatim: "BOBC-…"), axis: .vertical) {
                            Text("Lizenzschlüssel")
                        }
                        .font(.system(.body, design: .monospaced))
                        .lineLimit(2...5)
                        HStack {
                            Button { Task { await eintragen() } } label: {
                                s.lizenz == nil ? Text("Eintragen") : Text("Ersetzen")
                            }
                                .disabled(arbeitet || schluessel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                            if s.lizenz != nil {
                                Button("Schlüssel entfernen", role: .destructive) { entfernenFragen = true }
                                    .disabled(arbeitet)
                            }
                            Spacer()
                            #if !BOBCINE_APP_STORE
                            if let adresse = s.preiseUrl, let url = URL(string: adresse), url.scheme == "https" {
                                Link(destination: url) { Text("Preise auf bobcine.com") }
                            }
                            #endif
                        }
                    } header: {
                        Text("Schlüssel")
                    } footer: {
                        Text("Abgerechnet wird pro Server. Ultimate ist Pro als Einmalkauf, ohne Ablauf.")
                    }
                }
            } else if fehler == nil {
                ProgressView()
            }
        }
        .formStyle(.grouped)
        .seitenGrund()
        .navigationTitle(String(localized: "Bobcine Plus", bundle: .bobcine, locale: .bobcine))
        .confirmationDialog(String(localized: "Schlüssel entfernen?", bundle: .bobcine, locale: .bobcine),
                            isPresented: $entfernenFragen) {
            Button("Entfernen", role: .destructive) { Task { await entfernen() } }
        } message: {
            Text("Bobcine fällt auf Gratis zurück. Profile und Einstellungen bleiben, nur die Funktionen der Stufe gehen aus.")
        }
        .task { await laden() }
    }

    private func tag(_ d: Date) -> String {
        Sprache.tag(d)
    }

    private func stufeText(_ s: LizenzStand) -> String {
        if !s.paywall { return String(localized: "Alles frei (Paywall aus)", bundle: .bobcine, locale: .bobcine) }
        if s.ultimate { return "Bobcine Ultimate" }  // sprache: fest (Markenname)
        switch s.stufe {
        case "plus": return "Bobcine Plus"  // sprache: fest (Markenname)
        case "pro": return "Bobcine Pro"    // sprache: fest (Markenname)
        default: return String(localized: "Gratis", bundle: .bobcine, locale: .bobcine)
        }
    }

    private func fehlerText(_ code: String) -> String {
        switch code {
        case "unterschrift":
            String(localized: "Der eingetragene Schlüssel ist nicht von Bobcine unterschrieben.", bundle: .bobcine, locale: .bobcine)
        case "anderer_server":
            String(localized: "Der eingetragene Schlüssel gehört zu einem anderen Server.", bundle: .bobcine, locale: .bobcine)
        case "fassung":
            String(localized: "Der eingetragene Schlüssel braucht eine neuere Fassung von Bobcine.", bundle: .bobcine, locale: .bobcine)
        case "pruefschluessel":
            String(localized: "Der eingebaute Prüfschlüssel fehlt oder ist beschädigt. Bitte Bobcine neu installieren.", bundle: .bobcine, locale: .bobcine)
        default:
            String(localized: "Der eingetragene Schlüssel ist beschädigt.", bundle: .bobcine, locale: .bobcine)
        }
    }

    private func laden() async {
        do {
            stand = try await session.verwaltet { try await session.client.adminLizenz() }
            fehler = nil
        } catch {
            if APIClient.istAbbruch(error) { return }
            fehler = error.localizedDescription
        }
    }

    private func eintragen() async {
        arbeitet = true
        defer { arbeitet = false }
        let text = schluessel.trimmingCharacters(in: .whitespacesAndNewlines)
        do {
            let neu = try await session.verwaltet { try await session.client.adminLizenzSetzen(text) }
            stand = neu
            schluessel = ""
            fehler = nil
            meldung = String(localized: "Schlüssel eingetragen: \(stufeText(neu))", bundle: .bobcine, locale: .bobcine)
        } catch {
            meldung = nil
            fehler = error.localizedDescription
        }
    }

    private func entfernen() async {
        arbeitet = true
        defer { arbeitet = false }
        do {
            try await session.verwaltet { try await session.client.adminLizenzEntfernen() }
            meldung = nil
            await laden()
        } catch {
            fehler = error.localizedDescription
        }
    }

    private func automatisch(_ an: Bool) async {
        arbeitet = true
        defer { arbeitet = false }
        do {
            stand = try await session.verwaltet { try await session.client.adminLizenzAutomatisch(an) }
            fehler = nil
        } catch {
            fehler = error.localizedDescription
        }
    }
}
#endif
