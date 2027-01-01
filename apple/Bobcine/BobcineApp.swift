// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

@main
struct BobcineApp: App {
    @State private var session: Session

    init() {
        #if os(macOS)
        // Einstellungen der App unter ihrem alten Namen (Bobine), die macOS
        // in den Container umgezogen hat — vor allem anderen, damit Sprache
        // und Serverliste schon gelten (MacUebernahme in BobcineKit).
        MacUebernahme.ausEigenemContainer()
        #endif
        // Zuerst die Sprache, die zuletzt galt — so spricht schon der erste
        // Bildschirm sie, bevor der Server geantwortet hat.
        Sprache.setzen(Sprache.beimStart, merken: false)
        _session = State(initialValue: Session())
        Bildspeicher.einrichten()
    }
    /// Hell, dunkel oder wie das Gerät — wie im Browser gilt die Wahl für
    /// dieses Gerät, nicht fürs Konto.
    @AppStorage(Darstellung.schluessel) private var darstellung = Darstellung.dunkel.rawValue

    var body: some Scene {
        WindowGroup {
            RootView()
                // Die Sprache des Profils: Text("…") folgt der Locale, und
                // was ausserhalb der Ansichten zu Text wurde („3 neue
                // Folgen"), entsteht beim Neuaufbau in der neuen Sprache.
                // Neu baut sich nur der Inhalt auf (RootView, LibraryShell):
                // Am Mac verlor die Titelleiste mit dem ganzen Fenster ihre
                // Einteilung, und auf iPhone und iPad ginge ein Film aus den
                // Downloads zu, der darüber läuft.
                .environment(\.locale, session.locale)
                .environment(session)
                .preferredColorScheme((Darstellung(rawValue: darstellung) ?? .dunkel).schema)
                .tint(Theme.accent)
                // Bei den grössten Schriften: Werte unter die Bezeichnung.
                .labeledContentStyle(ZeileGrosseSchrift())
                .task {
                    #if !os(tvOS)
                    // Die Hintergrund-Downloads wieder aufnehmen: was fertig
                    // wurde, während die App ruhte, liefert das System jetzt ab.
                    Downloads.shared.vorbereiten()
                    #endif
                    #if os(iOS)
                    // Chromecast nur, wenn es in den Einstellungen an ist —
                    // sonst läuft kein Code von Google (Chromecast.swift).
                    CastEinstellung.beimStart()
                    #endif
                    #if DEBUG
                    // Nur für die UI-Tests (TestAnmeldung.swift).
                    if await TestAnmeldung.versuchen(session) { return }
                    #endif
                    await session.start()
                }
                // Ein Einladungslink öffnet die App und füllt den Code aus.
                .onOpenURL { url in
                    if let link = Verbindungslink(url) {
                        session.verbindungslink = link
                    } else if let code = Self.inviteCode(in: url) {
                        session.pendingInvite = code
                    }
                }
                #if os(macOS)
                // Kleiner wird das Fenster nicht: darunter schnitt die
                // Seitenleiste die Titelseite ab, und die Knöpfe im Kopf
                // brachen in drei Zeilen um.
                .frame(minWidth: 860, minHeight: 560)
                #endif
        }
        #if os(macOS)
        .defaultSize(width: 1280, height: 820)
        .windowResizability(.contentMinSize)
        .commands { BobcineBefehle() }
        #endif

        #if os(macOS)
        // Der Player in einem eigenen Fenster: verschiebbar, in den
        // Vollbildmodus zu schalten (grüner Knopf oder ⌃⌘F), und die
        // Mediathek bleibt daneben offen.
        WindowGroup("Wiedergabe", id: playerFensterKennung, for: PlayerAuftrag.self) { $auftrag in
            if let auftrag {
                PlayerView(auftrag: auftrag)
                    .environment(\.locale, session.locale)
                    .environment(session)
                    .tint(Theme.accent)
                    .frame(minWidth: 640, minHeight: 360)
            }
        }
        .defaultSize(width: 1280, height: 720)
        .windowResizability(.contentMinSize)

        // ⌘, öffnet die Einstellungen wie in jeder Mac-App: dieselbe
        // Ansicht wie „Profil" in der Seitenleiste.
        Settings {
            EinstellungenFenster()
                .id(session.sprache)
                .environment(\.locale, session.locale)
                .environment(session)
                .preferredColorScheme((Darstellung(rawValue: darstellung) ?? .dunkel).schema)
                .tint(Theme.accent)
        }
        #endif
    }

    /// `bobcine://einladung/ABC` oder `https://…/?einladung=ABC`. Die alten
    /// Schemata `bobine://` und `lumen://` aus der Zeit vor den Umbenennungen
    /// gelten weiter, damit schon verschickte Links noch öffnen.
    ///
    /// Ein Link kann von überall kommen. Darum gilt nur, was wie ein Code
    /// aussieht — Buchstaben, Ziffern, Bindestriche, höchstens 64 Zeichen —,
    /// und auch das füllt nur das Feld aus; einlösen muss man selbst.
    static func inviteCode(in url: URL) -> String? {
        let roh: String?
        if let schema = url.scheme?.lowercased(), ["bobcine", "bobine", "lumen"].contains(schema),
           url.host?.lowercased() == "einladung" {
            roh = url.lastPathComponent
        } else {
            roh = URLComponents(url: url, resolvingAgainstBaseURL: false)?
                .queryItems?.first { $0.name == "einladung" }?.value
        }
        guard let code = roh?.trimmingCharacters(in: .whitespaces), !code.isEmpty, code.count <= 64,
              code.unicodeScalars.allSatisfy({ ($0.isASCII && CharacterSet.alphanumerics.contains($0)) || $0 == "-" })
        else { return nil }
        return code
    }
}

#if os(macOS)
/// Die Einstellungen am Mac (⌘,). Ohne Anmeldung gibt es nichts
/// einzustellen — das Profil gehört zur Anmeldung.
struct EinstellungenFenster: View {
    @Environment(Session.self) private var session

    var body: some View {
        Group {
            if session.me != nil {
                NavigationStack { SettingsView() }
            } else {
                ContentUnavailableView("Nicht angemeldet", systemImage: "person.crop.circle",
                    description: Text("Wähle zuerst im Hauptfenster ein Profil."))
            }
        }
        .frame(minWidth: 520, idealWidth: 560, minHeight: 560, idealHeight: 720)
    }
}
#endif

/// Wie die App aussieht. Voreingestellt bleibt dunkel — so sieht ein Kino
/// aus, und so kennen es alle, die Bobcine schon haben (app.js: darstellung).
enum Darstellung: String, CaseIterable, Identifiable {
    case dunkel, hell, auto

    static let schluessel = "bobine.darstellung"

    var id: String { rawValue }

    var name: String {
        switch self {
        case .dunkel: String(localized: "Dunkel", bundle: .bobcine, locale: .bobcine)
        case .hell: String(localized: "Hell", bundle: .bobcine, locale: .bobcine)
        case .auto: String(localized: "Wie das Gerät", bundle: .bobcine, locale: .bobcine)
        }
    }

    /// nil heisst: dem Gerät folgen.
    var schema: ColorScheme? {
        switch self {
        case .dunkel: .dark
        case .hell: .light
        case .auto: nil
        }
    }
}

/// Entscheidet, was zu sehen ist: Server eintragen, einrichten, Profil
/// wählen, oder die Mediathek.
struct RootView: View {
    @Environment(Session.self) private var session
    @Environment(\.scenePhase) private var phase
    /// Die Downloads, geöffnet ohne Server. Sie bleiben offen — und ein Film
    /// daraus läuft weiter —, wenn der Server unterdessen zurückkommt.
    @State private var downloads = false
    /// Was dahinter steht, solange die Downloads offen sind. Tauschte sich
    /// dort „Server nicht erreichbar" gegen die Mediathek, schlösse iOS den
    /// Film mitten im Schauen; der Wechsel kommt beim Schliessen.
    @State private var dahinter: (stufe: Session.Stage, sprache: String)?

    private var stufe: Session.Stage { downloads ? dahinter?.stufe ?? session.stage : session.stage }

    var body: some View {
        ZStack {
            Theme.background.ignoresSafeArea()

            switch stufe {
            case .startingUp:
                ProgressView().controlSize(.large)

            case .unerreichbar(let stand):
                UnerreichbarView(stand: stand, downloads: Binding(
                    get: { downloads },
                    set: { auf in
                        if auf { dahinter = (session.stage, session.sprache) }
                        downloads = auf
                    }))

            case .needsServer(let message):
                ServerAddressView(message: message).id(session.sprache)

            case .choosingServer:
                ServerListeView().id(session.sprache)

            case .needsSetup:
                FirstRunView().id(session.sprache)

            case .choosingProfile(let profiles):
                ProfilesView(profiles: profiles).id(session.sprache)

            case .unlocking(let profile):
                UnlockView(profile: profile).id(session.sprache)

            case .unterwegs:
                UnterwegsAnmeldenView().id(session.sprache)

            case .signedIn:
                LibraryShell()
            }
        }
        #if !os(macOS)
        .id(downloads ? dahinter?.sprache ?? session.sprache : session.sprache)
        #endif
        .animation(.easeInOut(duration: 0.25), value: stufe)
        .sheet(isPresented: $downloads) { OfflineDownloads(offen: $downloads).environment(session) }
        .einladungen()
        // Der Link „Neues Gerät" aus der Verwaltung. Immer mit Rückfrage: Wer
        // ihm folgt, tippt gleich danach PIN oder Passwort ein.
        .alert("Mit diesem Server verbinden?", isPresented: Binding(
            get: { session.verbindungslink != nil },
            set: { if !$0 { session.verbindungslink = nil } }), presenting: session.verbindungslink) { link in
            Button("Verbinden") { Task { await session.linkVerbinden(link) } }
            Button("Abbrechen", role: .cancel) {}
        } message: { link in
            Text("\(link.adresseKurz)\nNur, wenn der Link von dir oder dem Besitzer des Servers kommt.")
        }
        // Wieder vorn: Der Server kann inzwischen fehlen — oder wieder da sein.
        .onChange(of: phase) { _, neu in
            if neu == .active { session.wiederVorn() }
        }
        #if os(macOS)
        // Bobcine hiess früher Bobine: deren Daten übernehmen (einmal
        // angeboten, sonst über das Menü).
        .macUebernahme()
        // Der erste Start in der App Sandbox: Einstellungen und Downloads
        // hat macOS umgezogen, die Anmeldung im Schlüsselbund nicht immer
        // (SandboxUebernahme in BobcineKit). Dann einmal sagen, warum die App
        // nach dem Profil fragt.
        .alert("Bitte neu anmelden", isPresented: Binding(
            get: { session.anmeldungNachSandboxVerloren },
            set: { session.anmeldungNachSandboxVerloren = $0 })) {
            Button("Verstanden") {}
        } message: {
            Text("Bobcine läuft jetzt in der App Sandbox von macOS. Einstellungen, Serverliste und Downloads sind übernommen, die gespeicherte Anmeldung aber nicht. Bitte melde dich einmal neu an.")
        }
        #endif
    }
}
