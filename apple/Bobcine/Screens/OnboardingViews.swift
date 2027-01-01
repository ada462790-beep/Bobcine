// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Die Schritte bis zur Mediathek: Server eintragen, einrichten oder
// einlösen, Profil wählen, entsperren.

// MARK: - Server eintragen

struct ServerAddressView: View {
    @Environment(Session.self) private var session
    let message: String?

    @State private var address = ""
    @State private var fingerabdruck = ""
    @State private var vonAussen = false
    @State private var working = false
    @FocusState private var focused: Bool

    var body: some View {
        VStack(spacing: 26) {
            VStack(spacing: 10) {
                Text("Bobcine")
                    .font(.largeTitle.weight(.bold))
                Text("Gib die Adresse deines Servers ein. Die steht in der Zeile, die Bobcine beim Starten ausgibt — oft etwas wie 192.168.1.20.")
                    .font(.callout)
                    .foregroundStyle(Theme.label2)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: 420)
            }

            VStack(alignment: .leading, spacing: 10) {
                TextField("bobcine.local:8097", text: $address)
                    .textFieldStyle(.plain)
                    .font(.body)
                    .padding(.horizontal, 15).padding(.vertical, 13)
                    .background(RoundedRectangle(cornerRadius: 12).fill(Theme.fill))
                    .focused($focused)
                    #if !os(macOS)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    #endif
                    .onSubmit(connect)

                // Von unterwegs läuft die Verbindung verschlüsselt, und ein
                // Heimserver stellt sein Zertifikat meist selbst aus. Dann
                // braucht die App einmal dessen Fingerabdruck — der steht
                // in der Verwaltung unter „Von aussen erreichbar".
                DisclosureGroup("Von unterwegs verbinden", isExpanded: $vonAussen) {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("Trag die Adresse deines Vermittlers ein und darunter den Fingerabdruck, den der Server in der Verwaltung anzeigt. Er sorgt dafür, dass sich kein anderer dazwischenschiebt.")
                            .font(.footnote)
                            .foregroundStyle(Theme.label2)
                            .fixedSize(horizontal: false, vertical: true)

                        TextField("Fingerabdruck (64 Zeichen)", text: $fingerabdruck,
                                  axis: .vertical)
                            .textFieldStyle(.plain)
                            .font(.system(.footnote, design: .monospaced))
                            .lineLimit(2...3)
                            .padding(.horizontal, 15).padding(.vertical, 11)
                            .background(RoundedRectangle(cornerRadius: 12).fill(Theme.fill))
                            #if !os(macOS)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            #endif

                        if !fingerabdruck.isEmpty && Pinnen.saubern(fingerabdruck) == nil {
                            Text("Das sind nicht 64 Zeichen aus 0–9 und a–f. Am einfachsten in der Verwaltung kopieren.")
                                .font(.caption)
                                .foregroundStyle(Theme.bad)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .padding(.top, 6)
                }
                .font(.footnote)
                .tint(Theme.label2)

                if let message {
                    Text(message)
                        .font(.footnote)
                        .foregroundStyle(Theme.bad)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .frame(maxWidth: 420)

            Button(action: connect) {
                if working { ProgressView().controlSize(.small) } else { Text("Verbinden") }
            }
            .buttonStyle(PrimaryButtonStyle())
            .disabled(address.trimmingCharacters(in: .whitespaces).isEmpty || working)

            // Ohne Netz oder Server: Was auf dem Gerät liegt, läuft trotzdem.
            OhneServerDownloads()
        }
        .padding(40)
        .mittigScrollbar()
        // Sind schon Server gespeichert, führt ein Pfeil zurück zur Liste —
        // wer „Server hinzufügen" nur aus Versehen getippt hat, oder wessen
        // Server gerade nicht antwortet, nimmt einen anderen.
        .overlay(alignment: .topLeading) {
            if !session.server.isEmpty {
                Button {
                    session.zurueckZurServerliste()
                } label: {
                    Image(systemName: "chevron.left").font(.callout.weight(.semibold))
                        .frame(width: 42, height: 42)
                        .background(Circle().fill(Theme.fill))
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Zur Liste der Server")
                .padding(28)
            }
        }
        .onAppear {
            if address.isEmpty, let vorschlag = session.adressVorschlag { address = vorschlag }
            // Steht die Adresse schon da, antwortete der Server nicht: Die
            // Tastatur läge dann über „Verbinden" und „Downloads ansehen".
            focused = address.isEmpty
        }
    }

    private func connect() {
        guard !working else { return }
        working = true
        Task {
            await session.useServer(address: address,
                                    fingerabdruck: Pinnen.saubern(fingerabdruck))
            working = false
        }
    }
}

/// Der gespeicherte Server antwortet nicht: was versucht wurde, und wie es
/// weitergeht. Bobcine versucht es unterdessen von selbst weiter.
struct UnerreichbarView: View {
    @Environment(Session.self) private var session
    let stand: Unerreichbar
    /// Öffnet die Downloads — das Blatt hängt an der Wurzel (`RootView`):
    /// Hier verschwände es samt laufendem Film, sobald der Server zurück ist.
    @Binding var downloads: Bool

    var body: some View {
        VStack(spacing: 26) {
            Image(systemName: "wifi.exclamationmark")
                .font(.system(size: 44, weight: .regular))
                .foregroundStyle(Theme.label2)
                .accessibilityHidden(true)
            VStack(spacing: 8) {
                Text("Dein Server ist nicht erreichbar").font(.title2.weight(.bold))
                if !stand.name.isEmpty {
                    Text(verbatim: stand.name).font(.callout).foregroundStyle(Theme.label2)
                }
            }
            .multilineTextAlignment(.center)

            VersuchteWege(stand: stand)
                .font(.subheadline)
                .padding(16)
                .frame(maxWidth: 420)
                .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.fill))

            Text("Ist er eingeschaltet? Sobald er antwortet, geht es hier von selbst weiter.")
                .font(.footnote).foregroundStyle(Theme.label2)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 380)
                .fixedSize(horizontal: false, vertical: true)

            VStack(spacing: 12) {
                Button { session.erneutVerbinden() } label: {
                    HStack(spacing: 8) {
                        if stand.sucht { ProgressView().controlSize(.small) }
                        Text("Erneut versuchen")
                    }
                }
                .buttonStyle(PrimaryButtonStyle())
                .accessibilityIdentifier("erneut-versuchen")
                Button { downloads = true } label: {
                    Label("Zu den Downloads", systemImage: "arrow.down.circle")
                }
                .buttonStyle(QuietButtonStyle())
                Button("Anderer Server") { session.serverWechseln() }
                    .buttonStyle(QuietButtonStyle())
            }
        }
        .padding(32)
        .mittigScrollbar()
    }
}

/// Die Downloads als Blatt, wenn keine Mediathek dahinter liegt.
struct OfflineDownloads: View {
    @Binding var offen: Bool

    var body: some View {
        NavigationStack {
            DownloadsView()
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Schliessen") { offen = false }
                    }
                }
        }
        #if os(macOS)
        .frame(minWidth: 520, minHeight: 480)
        #endif
    }
}

/// Der Weg zu den Downloads, wenn der Server nicht antwortet — im Zug, im
/// Flugzeug. Nur, wenn das Profil, das hier angemeldet blieb, welche hat.
private struct OhneServerDownloads: View {
    @Environment(Session.self) private var session
    @State private var offen = false

    private var eigene: [DownloadEintrag] {
        guard let k = session.downloadKonto else { return [] }
        return Downloads.shared.katalog.eigene(serverId: k.serverId, accountId: k.accountId)
            .filter { $0.zustand == .fertig }
    }

    var body: some View {
        if !eigene.isEmpty {
            VStack(spacing: 10) {
                Text("Geladene Titel laufen auch ohne Server.")
                    .font(.footnote).foregroundStyle(Theme.label2)
                Button { offen = true } label: {
                    Label("Downloads ansehen", systemImage: "arrow.down.circle")
                }
                .buttonStyle(QuietButtonStyle())
            }
            .sheet(isPresented: $offen) { OfflineDownloads(offen: $offen).environment(session) }
        }
    }
}

// MARK: - Ersteinrichtung

struct FirstRunView: View {
    @Environment(Session.self) private var session
    @State private var name = ""
    @State private var password = ""
    @State private var working = false
    @State private var showInvite = false

    var body: some View {
        VStack(spacing: 24) {
            VStack(spacing: 10) {
                Text("Willkommen bei Bobcine").font(.title.weight(.bold))
                Text("Du richtest diesen Server ein und wirst sein Besitzer. Später lädst du andere mit einem Link dazu ein — jede Person bekommt ein eigenes Profil.")
                    .font(.callout).foregroundStyle(Theme.label2)
                    .multilineTextAlignment(.center).frame(maxWidth: 440)
            }

            VStack(spacing: 14) {
                Labeled(String(localized: "Dein Name", bundle: .bobcine, locale: .bobcine)) {
                    TextField("", text: $name).textFieldStyle(.plain)
                        .textContentType(.username)
                }
                Labeled(String(localized: "Passwort", bundle: .bobcine, locale: .bobcine), hint: String(localized: "Mindestens acht Zeichen. Damit meldest du dich auf allen Geräten an.", bundle: .bobcine, locale: .bobcine)) {
                    // Der Schlüsselbund darf ein starkes Passwort vorschlagen und merkt es sich.
                    SecureField("", text: $password).textFieldStyle(.plain)
                        #if os(iOS)
                        .textContentType(.newPassword)
                        #endif
                }
                if let error = session.lastError {
                    Text(error).font(.footnote).foregroundStyle(Theme.bad)
                }
            }
            .frame(maxWidth: 420)

            Button {
                working = true
                Task { await session.setUpOwner(name: name, password: password); working = false }
            } label: {
                if working { ProgressView().controlSize(.small) } else { Text("Server einrichten") }
            }
            .buttonStyle(PrimaryButtonStyle())
            .disabled(name.isEmpty || password.count < 8 || working)

            Button("Du wurdest eingeladen? Einladung einlösen") { showInvite = true }
                .font(.footnote).foregroundStyle(Theme.accent).buttonStyle(.plain)
        }
        .padding(40)
        .mittigScrollbar()
        .sheet(isPresented: $showInvite) { InviteView() }
    }
}

// MARK: - Einladung einlösen

struct InviteView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss

    @State private var code = ""
    @State private var name = ""
    @State private var pin = ""
    @State private var arbeitet = false

    private var bereit: Bool {
        !code.trimmingCharacters(in: .whitespaces).isEmpty
            && !name.trimmingCharacters(in: .whitespaces).isEmpty
            && (pin.isEmpty || (pin.count >= 4 && pin.allSatisfy(\.isNumber)))
    }

    var body: some View {
        VStack(spacing: 22) {
            Text("Einladung einlösen").font(.title2.weight(.semibold))
            VStack(spacing: 14) {
                Labeled(String(localized: "Code aus dem Link", bundle: .bobcine, locale: .bobcine)) {
                    TextField("", text: $code).textFieldStyle(.plain)
                        .autocorrectionDisabled()
                        .accessibilityIdentifier("einladung-code")
                }
                Labeled(String(localized: "Dein Name", bundle: .bobcine, locale: .bobcine)) {
                    TextField("", text: $name).textFieldStyle(.plain)
                        .accessibilityIdentifier("einladung-name")
                }
                Labeled("PIN", hint: String(localized: "Vier Ziffern, damit niemand sonst dein Profil öffnet. Kann leer bleiben.", bundle: .bobcine, locale: .bobcine)) {
                    SecureField("", text: $pin).textFieldStyle(.plain)
                        #if os(iOS)
                        .keyboardType(.numberPad)
                        #endif
                }
                if let error = session.lastError {
                    Text(error).font(.footnote).foregroundStyle(Theme.bad)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .frame(maxWidth: 420)
            // Auf dem iPad quer liegt die Tastatur über dem Knopf.
            .submitLabel(.go)
            .onSubmit { if bereit && !arbeitet { Task { await einloesen() } } }
            HStack(spacing: 12) {
                Button("Abbrechen") { dismiss() }.buttonStyle(QuietButtonStyle())
                Button { Task { await einloesen() } } label: {
                    if arbeitet { ProgressView().controlSize(.small) } else { Text("Loslegen") }
                }
                .buttonStyle(PrimaryButtonStyle())
                .disabled(!bereit || arbeitet)
            }
        }
        .padding(34)
        .mittigScrollbar()
        #if os(macOS)
        .frame(minWidth: 420, minHeight: 440)
        #endif
        .background(Theme.background)
        // Auch, wenn der Link kommt, während das Blatt schon offen ist.
        .onChange(of: session.pendingInvite, initial: true) { _, neu in
            guard let neu else { return }
            if !neu.isEmpty { code = neu }
            session.pendingInvite = nil
        }
    }

    private func einloesen() async {
        arbeitet = true
        defer { arbeitet = false }
        await session.redeemInvite(code: code.trimmingCharacters(in: .whitespaces),
                                   name: name.trimmingCharacters(in: .whitespaces), pin: pin)
        if session.me != nil { dismiss() }
    }
}

extension View {
    /// Eine Einladung aus einem Link oder von Hand (`Session.pendingInvite`;
    /// leer heisst: Formular offen, der Code fehlt noch). Hängt an der
    /// Wurzel: Das Formular stand früher nur auf der Seite für einen noch
    /// nicht eingerichteten Server — dort gibt es aber keine Einladungen, und
    /// an der Profilwahl tat der Link nichts.
    func einladungen() -> some View { modifier(EinladungenModifier()) }
}

private struct EinladungenModifier: ViewModifier {
    @Environment(Session.self) private var session
    @State private var formular = false
    @State private var frage = false

    func body(content: Content) -> some View {
        content
            .onChange(of: session.pendingInvite, initial: true) { pruefen() }
            .onChange(of: session.stage) { pruefen() }
            .sheet(isPresented: $formular, onDismiss: { session.lastError = nil }) {
                InviteView().environment(session)
            }
            // Angemeldet: Eine Einladung legt ein neues Profil an, das geht
            // nur von der Profilwahl aus — wie auf Android.
            .alert("Einladung erhalten", isPresented: $frage) {
                Button("Abmelden und einlösen") { Task { await session.signOut() } }
                Button("Abbrechen", role: .cancel) { session.pendingInvite = nil }
            } message: {
                Text("Mit einer Einladung legst du ein neues Profil an. Dafür meldest du dich hier ab — dein bisheriges Profil bleibt, wie es ist.")
            }
    }

    private func pruefen() {
        guard session.pendingInvite != nil, !formular else { return }
        switch session.stage {
        case .choosingProfile, .unlocking, .unterwegs:
            session.lastError = nil
            formular = true
        case .signedIn:
            frage = true
        case .startingUp, .needsServer, .unerreichbar, .choosingServer, .needsSetup:
            break
        }
    }
}

// MARK: - Profilwahl

struct ProfilesView: View {
    @Environment(Session.self) private var session
    let profiles: [ProfileCard]
    @State private var mitCode = false

    private var columns: [GridItem] {
        [GridItem(.adaptive(minimum: 130, maximum: 180), spacing: 34)]
    }

    var body: some View {
        VStack(spacing: 40) {
            Text("Wer schaut?").font(.title.weight(.bold))

            LazyVGrid(columns: columns, spacing: 30) {
                ForEach(profiles) { profile in
                    Button {
                        Task { await session.chooseProfile(profile) }
                    } label: {
                        VStack(spacing: 12) {
                            ProfilAvatar(name: profile.name, avatar: profile.avatar, accountId: profile.id, size: 96)
                            HStack(spacing: 5) {
                                Text(profile.name).font(.body)
                                if profile.needsCode {
                                    Image(systemName: "lock.fill")
                                        .font(.caption2)
                                        .foregroundStyle(Theme.label3)
                                }
                            }
                        }
                    }
                    .buttonStyle(.plain)
                    // VoiceOver liest den Namen, nicht erst den Anfangsbuchstaben im Bild.
                    .accessibilityLabel(Text(verbatim: profile.name))
                }
            }
            // Nicht breiter als die Profile brauchen: Ein einzelnes Profil
            // stand sonst in der ersten von drei Spalten, links unter dem
            // mittigen Titel.
            .frame(maxWidth: min(620, CGFloat(max(profiles.count, 1)) * (180 + 34)))

            if let error = session.lastError {
                Text(error).font(.footnote).foregroundStyle(Theme.bad)
            }

            // Ohne Passwort tippen: ein anderes Gerät, auf dem man schon
            // angemeldet ist, gibt einen Code frei.
            ViewThatFits {
                HStack(spacing: 12) { andereWege }
                VStack(spacing: 12) { andereWege }
            }
        }
        .padding(40)
        .mittigScrollbar()
        .sheet(isPresented: $mitCode) { CodeAnmeldenView().environment(session) }
    }

    @ViewBuilder
    private var andereWege: some View {
        Button {
            mitCode = true
        } label: {
            Label("Mit Code von einem anderen Gerät", systemImage: "number")
        }
        .buttonStyle(QuietButtonStyle())

        Button {
            session.pendingInvite = ""
        } label: {
            Label("Einladung einlösen", systemImage: "envelope.open")
        }
        .buttonStyle(QuietButtonStyle())

        Button {
            session.serverWechseln()
        } label: {
            Label(session.server.count > 1 ? "Server wechseln" : "Anderer Server",
                  systemImage: "server.rack")
        }
        .buttonStyle(QuietButtonStyle())
    }
}

// MARK: - Entsperren

struct UnlockView: View {
    @Environment(Session.self) private var session
    let profile: ProfileCard

    @State private var secret = ""
    @State private var working = false
    @FocusState private var focused: Bool

    var body: some View {
        VStack(spacing: 24) {
            ProfilAvatar(name: profile.name, avatar: profile.avatar, accountId: profile.id, size: 88)
            Text(profile.name).font(.title3.weight(.semibold))

            // Nach einem Zurücksetzen: „Neue PIN festlegen", dann „Noch
            // einmal" — der Text kommt fertig übersetzt aus BobcineKit.
            if let schutz = session.neuerSchutz {
                Text(verbatim: schutz.titel).font(.headline)
            }

            SecureField(art == "pin" ? "••••" : "Passwort", text: $secret)
                .textFieldStyle(.plain)
                .multilineTextAlignment(.center)
                .font(.title3.weight(.medium))
                .padding(.vertical, 13)
                .frame(width: 240)
                .background(RoundedRectangle(cornerRadius: 12).fill(Theme.fill))
                .focused($focused)
                .onSubmit(unlock)
                #if !os(macOS)
                .keyboardType(art == "pin" ? .numberPad : .default)
                #endif

            if let error = session.lastError {
                Text(error).font(.footnote).foregroundStyle(Theme.bad)
            }

            Button(action: unlock) {
                if working { ProgressView().controlSize(.small) } else { Text("Weiter") }
            }
            .buttonStyle(PrimaryButtonStyle())
            .disabled(secret.isEmpty || working)
        }
        .padding(40)
        .mittigScrollbar()
        .overlay(alignment: .topLeading) {
            Button {
                session.neuenSchutzAbbrechen()
                Task { await session.signOut() }
            } label: {
                Image(systemName: "chevron.left").font(.callout.weight(.semibold))
                    .frame(width: 42, height: 42)
                    .background(Circle().fill(Theme.fill))
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Zurück zur Profilauswahl")
            .padding(28)
        }
        .onAppear { focused = true }
        // PIN oder Passwort falsch: spürbar, nicht nur rot.
        .sensoryFeedback(.error, trigger: session.lastError, condition: Self.fehlerNeu)
    }

    /// Womit gerade gefragt wird: beim Festlegen nach einem Zurücksetzen
    /// die Art, die der Server nannte, sonst die des Profils.
    private var art: String { session.neuerSchutz?.art ?? profile.lockKind }

    /// Eine neue Fehlermeldung, nicht das Verschwinden der alten.
    private static func fehlerNeu(_ alt: String?, _ neu: String?) -> Bool { neu != nil }

    private func unlock() {
        guard !working else { return }
        working = true
        Task {
            await session.unlock(profile, secret: secret)
            working = false
            // Nach einem Fehlversuch neu tippen, und jeder Schritt beim
            // Festlegen beginnt mit einem leeren Feld.
            if session.me == nil { secret = "" }
        }
    }
}

// MARK: - Von unterwegs anmelden

/// Von unterwegs gibt der Server keine Profilauswahl heraus — sie verriete
/// die Namen im Haushalt, oft auch die der Kinder. Angemeldet wird dann mit
/// Profilname und PIN oder Passwort, oder mit einem Code von einem Gerät,
/// das schon angemeldet ist. Was der Server dazu sagt (falsch, zu viele
/// Versuche, Profil ohne PIN), steht unverändert darunter.
struct UnterwegsAnmeldenView: View {
    @Environment(Session.self) private var session

    @State private var name = ""
    @State private var secret = ""
    @State private var working = false
    @State private var mitCode = false
    @FocusState private var feld: Feld?

    private enum Feld { case name, secret }

    var body: some View {
        VStack(spacing: 24) {
            VStack(spacing: 10) {
                Text("Von unterwegs anmelden").font(.title.weight(.bold))
                Text("Von ausserhalb deines Heimnetzes zeigt Bobcine keine Profile. Gib den Namen deines Profils und deinen PIN oder dein Passwort ein.")
                    .font(.callout).foregroundStyle(Theme.label2)
                    .multilineTextAlignment(.center).frame(maxWidth: 440)
                    .fixedSize(horizontal: false, vertical: true)
            }

            VStack(spacing: 14) {
                Labeled(String(localized: "Profilname", bundle: .bobcine, locale: .bobcine)) {
                    TextField("", text: $name)
                        .textFieldStyle(.plain)
                        .textContentType(.username)
                        .focused($feld, equals: .name)
                        .onSubmit { feld = .secret }
                        #if !os(macOS)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        #endif
                }
                Labeled(session.neuerSchutz?.titel ?? String(localized: "PIN oder Passwort", bundle: .bobcine, locale: .bobcine),
                        hint: String(localized: "Ein Profil ohne PIN lässt sich nur zu Hause öffnen.", bundle: .bobcine, locale: .bobcine)) {
                    SecureField("", text: $secret)
                        .textFieldStyle(.plain)
                        .textContentType(.password)
                        .focused($feld, equals: .secret)
                        .onSubmit(anmelden)
                }
                if let error = session.lastError {
                    Text(error).font(.footnote).foregroundStyle(Theme.bad)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .frame(maxWidth: 420)

            Button(action: anmelden) {
                if working { ProgressView().controlSize(.small) } else { Text("Anmelden") }
            }
            .buttonStyle(PrimaryButtonStyle())
            .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || secret.isEmpty || working)

            // Ohne Tippen: ein Gerät, auf dem man schon angemeldet ist,
            // gibt einen Code frei — das geht auch von unterwegs.
            ViewThatFits {
                HStack(spacing: 12) { andereWege }
                VStack(spacing: 12) { andereWege }
            }
        }
        .padding(40)
        .mittigScrollbar()
        .sheet(isPresented: $mitCode) { CodeAnmeldenView().environment(session) }
        .onAppear { feld = .name }
    }

    @ViewBuilder
    private var andereWege: some View {
        Button {
            mitCode = true
        } label: {
            Label("Mit Code von einem anderen Gerät", systemImage: "number")
        }
        .buttonStyle(QuietButtonStyle())

        Button {
            session.pendingInvite = ""
        } label: {
            Label("Einladung einlösen", systemImage: "envelope.open")
        }
        .buttonStyle(QuietButtonStyle())

        Button {
            session.serverWechseln()
        } label: {
            Label(session.server.count > 1 ? "Server wechseln" : "Anderer Server",
                  systemImage: "server.rack")
        }
        .buttonStyle(QuietButtonStyle())
    }

    private func anmelden() {
        guard !working, !name.trimmingCharacters(in: .whitespaces).isEmpty, !secret.isEmpty
        else { return }
        working = true
        Task {
            await session.unlockUnterwegs(name: name, secret: secret)
            working = false
            // Nach einem Fehlversuch neu tippen — der Name bleibt stehen.
            if session.me == nil { secret = "" }
        }
    }
}

// MARK: - Kleiner Baustein

struct Labeled<Content: View>: View {
    let title: String
    var hint: String?
    @ViewBuilder let content: Content

    init(_ title: String, hint: String? = nil, @ViewBuilder content: () -> Content) {
        self.title = title
        self.hint = hint
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            Text(title).font(.footnote).foregroundStyle(Theme.label2)
            content
                .font(.callout)
                .padding(.horizontal, 15).padding(.vertical, 12)
                .background(RoundedRectangle(cornerRadius: 12).fill(Theme.fill))
            if let hint {
                Text(hint).font(.caption).foregroundStyle(Theme.label3)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

extension View {
    /// Ein Anmeldeschritt steht in der Mitte, lässt sich aber scrollen, wenn
    /// er nicht passt — am kleinen iPhone mit offener Tastatur, quer oder
    /// mit grosser Schrift. Vorher war „Verbinden" dann nicht mehr zu
    /// erreichen.
    func mittigScrollbar() -> some View {
        GeometryReader { geo in
            ScrollView {
                self.frame(maxWidth: .infinity, minHeight: geo.size.height)
            }
            .scrollBounceBehavior(.basedOnSize)
            #if os(iOS)
            .scrollDismissesKeyboard(.interactively)
            #endif
        }
    }
}
