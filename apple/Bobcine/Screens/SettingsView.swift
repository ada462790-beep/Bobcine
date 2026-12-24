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

/// Die Seite „Profil" (iPad, Mac; am iPhone dasselbe unter „Ich"): oben
/// wer man ist, darunter die Bereiche der Einstellungen — jeder öffnet sich
/// allein, wie im Browser (EinstellungsBereiche). Dann Verwaltung (nur
/// Mac), Profil und Server wechseln.
struct SettingsView: View {
    @Environment(Session.self) private var session
    /// Wie viel Bildschirmzeit heute bleibt — nur bei Kinderprofilen.
    @State private var bildschirmzeit: Bildschirmzeit?

    private var account: Account? { session.me?.account }

    var body: some View {
        List {
            if let account {
                Section {
                    ProfilKopf(account: account)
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
                } footer: {
                    Text("Auch in der Verwaltung zeigt Bobcine nicht, wer was schaut.")
                }
            }

            ProfilUndServer()
        }
        .navigationTitle(String(localized: "Profil", bundle: .bobcine, locale: .bobcine))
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
                Text(account.name).font(.title3.weight(.semibold))
                Text(Self.rolle(account)).font(.caption).foregroundStyle(Theme.label2)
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

/// Profil wechseln, Server wechseln — unten auf „Ich" und „Profil".
struct ProfilUndServer: View {
    @Environment(Session.self) private var session

    var body: some View {
        Section {
            Button("Profil wechseln") { Task { await session.signOut() } }
        }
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
        } footer: {
            Text("Du bleibst auf jedem Server angemeldet und kannst jederzeit zurückwechseln.")
        }
    }
}

// MARK: - Wünsche

struct WishesView: View {
    @Environment(Session.self) private var session
    @State private var wishes: [Wish] = []
    @State private var newTitle = ""
    @State private var loading = true
    /// Was nach dem Wünschen gemeldet wird: neu, schon eigen, angeschlossen.
    @State private var hinweis: String?
    /// Fehler beim Laden, Wünschen oder Löschen — sichtbar statt verschluckt.
    @State private var problem: String?
    /// Löschen oder austreten: erst nach einer Rückfrage.
    @State private var weg: Wish?
    /// Vorschläge von TMDb zur Eingabe — wie im Browser.
    @State private var vorschlaege: [WunschVorschlag] = []
    /// Der Wunsch stand schon in der Bibliothek (409 „schon_da").
    @State private var schonDa: (itemId: String, meldung: String)?

    var body: some View {
        List {
            Section {
                HStack {
                    TextField("Titel wünschen …", text: $newTitle)
                        .textFieldStyle(.plain)
                        .onSubmit(send)
                    Button("Wünschen", action: send)
                        .disabled(newTitle.trimmingCharacters(in: .whitespaces).isEmpty)
                }
                if let schonDa {
                    NavigationLink { DetailView(itemId: schonDa.itemId) } label: {
                        HStack {
                            Label(schonDa.meldung, systemImage: "checkmark.circle.fill")
                                .font(.callout).foregroundStyle(Theme.good)
                            Spacer()
                            Text("Ansehen").font(.callout.weight(.medium)).foregroundStyle(Theme.accent)
                        }
                    }
                } else if let hinweis {
                    Label(hinweis, systemImage: "checkmark.circle.fill")
                        .font(.callout).foregroundStyle(Theme.good)
                }
            } footer: {
                Text("Der Besitzer sieht den Titel und wer ihn gewünscht hat — sonst nichts.")
            }

            if !vorschlaege.isEmpty {
                Section("Vorschläge") {
                    ForEach(vorschlaege) { v in
                        vorschlagZeile(v)
                        // Bei einer Serie, die schon da ist: je fehlender
                        // Staffel „Staffel 2 wünschen", bei mehreren auch alle.
                        if v.schonDa, let st = v.staffeln {
                            ForEach(st.fehlend ?? []) { f in staffelZeile(v, f) }
                            if (st.fehlend ?? []).count > 1, st.offen.count > 1 {
                                Button {
                                    Task { await staffelnWuenschen(v, st.offen.map(\.nr)) }
                                } label: {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Label("Alle fehlenden Staffeln wünschen", systemImage: "plus.circle")
                                            .foregroundStyle(Theme.accent)
                                        Text(st.offenZeile).font(.caption).foregroundStyle(Theme.label2)
                                    }
                                    .padding(.leading, 46)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }
                }
            }

            ForEach(wishes) { wish in
                VStack(alignment: .leading, spacing: 3) {
                    HStack {
                        Text(wish.name + (wish.year.map { " (\($0))" } ?? ""))
                        Spacer()
                        Text(wish.stateLabel)
                            .font(.caption.weight(.medium))
                            .foregroundStyle(color(for: wish.state))
                    }
                    HStack {
                        Text("von \(wish.by)" + (wish.mine ? " (du)" : ""))
                            .font(.caption).foregroundStyle(Theme.label2)
                        Spacer()
                        // Den eigenen offenen Wunsch löschen, einen
                        // angeschlossenen verlassen.
                        if let art = wish.wegArt {
                            Button {
                                weg = wish
                            } label: {
                                Text(art == .austreten ? String(localized: "Nicht mehr wünschen", bundle: .bobcine, locale: .bobcine)
                                                       : String(localized: "Löschen", bundle: .bobcine, locale: .bobcine))
                                    .font(.caption.weight(.medium))
                            }
                            .buttonStyle(.borderless)
                            .foregroundStyle(art == .austreten ? Theme.accent : Theme.bad)
                        }
                    }
                }
                .padding(.vertical, 3)
            }
        }
        .overlay {
            if !loading && wishes.isEmpty {
                ContentUnavailableView("Noch keine Wünsche", systemImage: "plus.circle")
            }
        }
        .navigationTitle(String(localized: "Wünsche", bundle: .bobcine, locale: .bobcine))
        .confirmationDialog(wegTitel, isPresented: Binding(
            get: { weg != nil },
            set: { if !$0 { weg = nil } }), titleVisibility: .visible, presenting: weg) { wish in
            if wish.wegArt == .austreten {
                Button("Nicht mehr wünschen") { Task { await loeschen(wish) } }
            } else {
                Button("Löschen", role: .destructive) { Task { await loeschen(wish) } }
            }
            Button("Abbrechen", role: .cancel) {}
        } message: { wish in
            if wish.wegArt == .austreten {
                Text("Du bist dann bei „\(wish.name)“ nicht mehr dabei. Der Wunsch der anderen bleibt.")
            } else {
                Text("„\(wish.name)“ verschwindet aus der Liste.")
            }
        }
        .problemAlert($problem)
        .task { await load() }
        .refreshable { await load() }
        // Beim Tippen: kurz warten, ältere Anfragen verfallen (task(id:)).
        .task(id: newTitle) {
            let text = newTitle.trimmingCharacters(in: .whitespaces)
            guard text.count >= 2 else { vorschlaege = []; return }
            try? await Task.sleep(for: .milliseconds(300))
            if Task.isCancelled { return }
            let neu = (try? await session.client.wunschVorschlaege(text))?.vorschlaege ?? []
            if !Task.isCancelled { vorschlaege = Array(neu.prefix(8)) }
        }
    }

    @ViewBuilder
    private func vorschlagZeile(_ v: WunschVorschlag) -> some View {
        let inhalt = HStack(spacing: 12) {
            WunschPoster(vorschlag: v)
            VStack(alignment: .leading, spacing: 2) {
                Text(v.titel).lineLimit(2)
                Text(v.zeile).font(.caption).foregroundStyle(Theme.label2)
                // „Staffel 1 da · Staffel 2 fehlt" bei einer Serie, die schon da ist.
                if v.schonDa, let stand = v.staffeln?.stand, !stand.isEmpty {
                    Text(stand).font(.caption)
                }
            }
            Spacer()
            if v.schonDa {
                Text("Schon da").font(.caption.weight(.medium)).foregroundStyle(Theme.good)
            } else if v.schonGewuenscht {
                Text("Schon gewünscht").font(.caption.weight(.medium)).foregroundStyle(Theme.label2)
            } else {
                Image(systemName: "plus.circle").foregroundStyle(Theme.accent)
            }
        }
        if v.schonDa, let itemId = v.itemId {
            NavigationLink { DetailView(itemId: itemId) } label: { inhalt }
        } else {
            Button {
                Task { await wuenschen(v) }
            } label: { inhalt }
            .buttonStyle(.plain)
            .disabled(v.schonGewuenscht)
        }
    }

    /// „+ Staffel 2 wünschen" unter einer Serie, die schon da ist — rechts
    /// der Stand, wenn sie schon gewünscht ist.
    private func staffelZeile(_ v: WunschVorschlag, _ f: WunschStaffel) -> some View {
        Button {
            Task { await staffelnWuenschen(v, [f.nr]) }
        } label: {
            HStack(spacing: 10) {
                Image(systemName: "plus.circle").foregroundStyle(Theme.accent)
                VStack(alignment: .leading, spacing: 2) {
                    Text(f.knopf).foregroundStyle(Theme.accent)
                    if !f.zeile.isEmpty {
                        Text(f.zeile).font(.caption).foregroundStyle(Theme.label2)
                    }
                }
                Spacer()
                if let w = f.wunsch {
                    Text(w.text).font(.caption.weight(.medium)).foregroundStyle(Theme.label2)
                } else if f.schonGewuenscht == true {
                    Text("Schon gewünscht").font(.caption.weight(.medium)).foregroundStyle(Theme.label2)
                }
            }
            .padding(.leading, 46)
        }
        .buttonStyle(.plain)
    }

    /// Fehlende Staffeln wünschen — eine nach der anderen, jede ist ein
    /// eigener Wunsch (wie im Browser).
    private func staffelnWuenschen(_ v: WunschVorschlag, _ nummern: [Int]) async {
        hinweis = nil
        schonDa = nil
        var letzter: Wish?
        var n = 0
        do {
            for nr in nummern {
                letzter = try await session.client.wish(vorschlag: v, staffel: nr)
                n += 1
            }
        } catch let e as BobcineError where e.schonDaItemId != nil {
            schonDa = (e.schonDaItemId ?? "", e.errorDescription ?? "")
        } catch {
            problem = Session.text(error)
        }
        if n > 1 {
            hinweis = String(localized: "\(n) Staffeln gewünscht", bundle: .bobcine, locale: .bobcine)
        } else if let letzter {
            hinweis = letzter.rueckmeldung
        }
        if n > 0 {
            newTitle = ""
            vorschlaege = []
        }
        await load()
    }

    private func wuenschen(_ v: WunschVorschlag) async {
        hinweis = nil
        schonDa = nil
        do {
            let w = try await session.client.wish(vorschlag: v)
            hinweis = w.rueckmeldung
            newTitle = ""
            vorschlaege = []
        } catch let e as BobcineError where e.schonDaItemId != nil {
            schonDa = (e.schonDaItemId ?? "", e.errorDescription ?? "")
        } catch {
            problem = Session.text(error)
        }
        await load()
    }

    private var wegTitel: String {
        weg?.wegArt == .austreten
            ? String(localized: "Nicht mehr wünschen?", bundle: .bobcine, locale: .bobcine)
            : String(localized: "Wunsch löschen?", bundle: .bobcine, locale: .bobcine)
    }

    private func color(for state: String) -> Color {
        switch state {
        case "working": Theme.accent
        case "done": Theme.good
        case "declined": Theme.bad
        default: Theme.label2
        }
    }

    private func load() async {
        do {
            wishes = try await session.client.wishes()
        } catch {
            problem = Session.text(error)
        }
        loading = false
    }

    private func send() {
        let title = newTitle.trimmingCharacters(in: .whitespaces)
        guard !title.isEmpty else { return }
        newTitle = ""
        hinweis = nil
        schonDa = nil
        Task {
            do {
                let w = try await session.client.wish(title: title)
                hinweis = w.rueckmeldung
            } catch let e as BobcineError where e.schonDaItemId != nil {
                // Steht schon in der Bibliothek: „Ansehen" statt eines Fehlers.
                schonDa = (e.schonDaItemId ?? "", e.errorDescription ?? "")
            } catch {
                // Sichtbar statt still verschluckt; der Titel bleibt im Feld.
                newTitle = title
                problem = Session.text(error)
            }
            await load()
        }
    }

    /// `DELETE /wishes/{id}` — bei 409 `nicht_offen` sagt der Satz des
    /// Servers, warum es nicht geht.
    private func loeschen(_ wish: Wish) async {
        hinweis = nil
        do {
            try await session.client.wunschLoeschen(wish.id)
        } catch {
            problem = Session.text(error)
        }
        await load()
    }
}

/// Das kleine Poster eines Wunsch-Vorschlags.
struct WunschPoster: View {
    @Environment(Session.self) private var session
    let vorschlag: WunschVorschlag
    @State private var url: URL?

    var body: some View {
        Artwork(url: url, title: "", corner: 4)
            .frame(width: 34, height: 51)
            .task(id: vorschlag.id) { url = await session.client.wunschPosterURL(vorschlag) }
    }
}
