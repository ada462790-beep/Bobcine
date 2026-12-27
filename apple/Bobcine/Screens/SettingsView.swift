// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import PhotosUI
import BobcineKit
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

/// Die Seite „Ich" auf iPad und Mac (am iPhone: `IchView`): oben
/// wer man ist, darunter die Bereiche der Einstellungen — jeder öffnet sich
/// allein, wie im Browser (EinstellungsBereiche). Dann Verwaltung (nur
/// Mac) und Server wechseln.
struct SettingsView: View {
    @Environment(Session.self) private var session
    /// Wie viel Bildschirmzeit heute bleibt — nur bei Kinderprofilen.
    @State private var bildschirmzeit: Bildschirmzeit?

    private var account: Account? { session.me?.account }

    var body: some View {
        KartenListe {
            if let account {
                Section {
                    // „Profil wechseln" steht beim Namen, wie am iPhone.
                    HStack(spacing: 12) {
                        ProfilKopf(account: account)
                        Spacer(minLength: 8)
                        ProfilWechselKnopf()
                    }
                }
            }

            BildschirmzeitAbschnitt(stand: bildschirmzeit)

            EinstellungsBereiche()

            // Für Besitzer und Mitverwalter — nur in der Mac-App:
            // Die Verwaltung gibt es nur dort und im Browser.
            if session.verwaltungHier {
                Section {
                    NavigationLink { AdminView() } label: {
                        Label("Verwaltung", systemImage: "gearshape")
                    }
                    NavigationLink { AdminLockView() } label: {
                        LabeledContent {
                            Text(Verwaltungssperre.name(account?.adminLock ?? "none"))
                        } label: {
                            Label("Verwaltungssperre", systemImage: "lock.shield")
                        }
                    }
                } header: {
                    Text("Verwaltung")
                } footer: { Group {
                    Text("Auch in der Verwaltung zeigt Bobcine nicht, wer was schaut.")
                }.fussnote() }
            }

            ServerAbschnitt()
        }
        .navigationTitle(String(localized: "Ich", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
        .task { bildschirmzeit = await BildschirmzeitAbschnitt.laden(session) }
    }

    /// Ein Bild beliebigen Formats als JPEG, die längere Seite höchstens `kante`.
    static func alsJPEG(_ daten: Data, kante: CGFloat) -> Data? {
        #if canImport(UIKit)
        guard let bild = UIImage(data: daten) else { return nil }
        let gross = max(bild.size.width, bild.size.height)
        let faktor = gross > kante ? kante / gross : 1
        let ziel = CGSize(width: (bild.size.width * faktor).rounded(), height: (bild.size.height * faktor).rounded())
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let klein = UIGraphicsImageRenderer(size: ziel, format: format).image { _ in
            bild.draw(in: CGRect(origin: .zero, size: ziel))
        }
        return klein.jpegData(compressionQuality: 0.88)
        #elseif canImport(AppKit)
        var gelesen = NSBitmapImageRep(data: daten)
        if gelesen == nil, let tiff = NSImage(data: daten)?.tiffRepresentation {
            gelesen = NSBitmapImageRep(data: tiff)
        }
        guard let quelle = gelesen else { return nil }
        let breite = CGFloat(quelle.pixelsWide), hoehe = CGFloat(quelle.pixelsHigh)
        guard breite > 0, hoehe > 0 else { return nil }
        let faktor = max(breite, hoehe) > kante ? kante / max(breite, hoehe) : 1
        let zb = Int((breite * faktor).rounded()), zh = Int((hoehe * faktor).rounded())
        guard let ziel = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: zb, pixelsHigh: zh,
                                          bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true,
                                          isPlanar: false, colorSpaceName: .deviceRGB,
                                          bytesPerRow: 0, bitsPerPixel: 0) else { return nil }
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: ziel)
        _ = quelle.draw(in: NSRect(x: 0, y: 0, width: zb, height: zh))
        NSGraphicsContext.restoreGraphicsState()
        return ziel.representation(using: .jpeg, properties: [.compressionFactor: 0.88])
        #else
        return nil
        #endif
    }

}

/// Bild, Name und Rolle oben auf „Ich" und „Profil".
struct ProfilKopf: View {
    let account: Account
    var groesse: CGFloat = 54

    var body: some View {
        HStack(spacing: 14) {
            ProfilAvatar(name: account.name, avatar: account.avatar, accountId: account.id, size: groesse)
            VStack(alignment: .leading, spacing: 2) {
                Text(account.name).font(.zeile(.title3, .semibold))
                Text(Self.rolle(account)).font(.zeile(.caption)).foregroundStyle(Theme.label2)
            }
        }
        .padding(.vertical, 6)
        .accessibilityElement(children: .combine)
    }

    /// Wie im Browser: Besitzer, Vollzugriff, Mitverwalter (mit Gruppe),
    /// Kinderprofil, sonst die Gruppe oder „Haushalt".
    static func rolle(_ account: Account) -> String {
        if account.isOwner { return String(localized: "Besitzer dieses Servers", bundle: .bobcine, locale: .bobcine) }
        if account.vollzugriff == true { return String(localized: "Vollzugriff", bundle: .bobcine, locale: .bobcine) }
        if account.darfVerwalten {
            let gruppe = account.groupName.map { " · " + $0 } ?? ""
            return String(localized: "Mitverwalter", bundle: .bobcine, locale: .bobcine) + gruppe
        }
        if account.isKid { return String(localized: "Kinderprofil", bundle: .bobcine, locale: .bobcine) }
        if let gruppe = account.groupName, !gruppe.isEmpty { return gruppe }
        return String(localized: "Haushalt", bundle: .bobcine, locale: .bobcine)
    }
}

/// „Profil wechseln" neben Name und Rolle. Die Fläche zum Tippen ist 44 hoch,
/// auch wenn der Knopf kleiner aussieht.
struct ProfilWechselKnopf: View {
    @Environment(Session.self) private var session

    var body: some View {
        Button { Task { await session.signOut() } } label: {
            Text("Profil wechseln")
                .font(.zeile(.footnote, .medium))
                .foregroundStyle(Theme.label)
                .padding(.horizontal, 14)
                .frame(minHeight: 36)
                .background(Capsule().fill(Theme.fill))
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .fixedSize()
    }
}

/// Mit welchem Server verbunden, und zu einem anderen wechseln — am iPhone
/// eine eigene Seite unter „Ich".
struct ServerAbschnitt: View {
    @Environment(Session.self) private var session

    var body: some View {
        Section {
            if let aktiv = session.aktiverServer {
                LabeledContent("Verbunden mit", value: aktiv.name)
                // Mit einer eigenen Adresse von aussen: über welche gerade.
                if let adresse = session.aktiveAdresseKurz, aktiv.adresseAussen != nil {
                    LabeledContent("Adresse", value: session.ueberAussen
                        ? String(localized: "Unterwegs: \(adresse)", bundle: .bobcine, locale: .bobcine)
                        : String(localized: "Zu Hause: \(adresse)", bundle: .bobcine, locale: .bobcine))
                }
            }
            Button("Server wechseln") { session.serverWechseln() }
        } header: {
            Text("Server")
        } footer: { Group {
            Text("Du bleibst auf jedem Server angemeldet und kannst jederzeit zurückwechseln.")
        }.fussnote() }
    }
}
