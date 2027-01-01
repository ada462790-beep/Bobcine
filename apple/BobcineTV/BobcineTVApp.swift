// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import AVKit
import BobcineKit

// Apple TV.
//
// Dasselbe BobcineKit, eine eigene Oberfläche — und das ist kein Luxus,
// sondern nötig: auf dem Fernseher gibt es keinen Zeiger, sondern einen
// Fokus, der von Element zu Element springt. Alles ist grösser, weil man
// drei Meter entfernt sitzt, und alles Wichtige muss ohne Zielen
// erreichbar sein.

@main
struct BobcineTVApp: App {
    @State private var session: Session

    init() {
        // Zuerst die Sprache, die zuletzt galt (siehe `Sprache`).
        Sprache.setzen(Sprache.beimStart, merken: false)
        _session = State(initialValue: Session())
        Bildspeicher.einrichten()
    }

    var body: some Scene {
        WindowGroup {
            TVRootView()
                // Die Sprache des Profils: Text("…") folgt der Locale, und
                // was ausserhalb der Ansichten zu Text wurde, entsteht beim
                // Neuaufbau neu (siehe `Sprache`).
                .id(session.sprache)
                .environment(\.locale, session.locale)
                .environment(session)
                .preferredColorScheme(.dark)
                .task {
                    #if DEBUG
                    // Nur für die UI-Tests (TestAnmeldung.swift).
                    if await TestAnmeldung.versuchen(session) { return }
                    #endif
                    await session.start()
                }
        }
    }
}

struct TVRootView: View {
    @Environment(Session.self) private var session
    @Environment(\.scenePhase) private var phase

    var body: some View {
        ZStack {
            Theme.background.ignoresSafeArea()

            switch session.stage {
            case .startingUp:
                ProgressView()
            case .unerreichbar(let stand):
                TVUnerreichbarView(stand: stand)
            case .needsServer(let message):
                TVServerView(message: message)
            case .choosingServer:
                TVServerListeView()
            case .needsSetup:
                TVMessageView(
                    title: String(localized: "Dieser Server ist noch nicht eingerichtet", bundle: .bobcine, locale: .bobcine),
                    text: String(localized: "Richte ihn im Browser ein — am Fernseher einen Namen und ein Passwort einzutippen, möchte niemand.", bundle: .bobcine, locale: .bobcine))
            case .choosingProfile(let profiles):
                // Am Fernseher zuerst der Code: tippen mit der Fernbedienung
                // möchte niemand. Die Profilauswahl bleibt daneben.
                TVAnmeldenView(profiles: profiles)
            case .unlocking(let profile):
                TVUnlockView(profile: profile)
            case .unterwegs:
                // Von unterwegs: keine Profilauswahl. Am Fernseher zuerst
                // der Code — Name und PIN mit der Fernbedienung zu tippen,
                // geht, ist aber mühsam.
                TVUnterwegsView()
            case .signedIn:
                // Die Leiste oben mit allen Bereichen, jeder mit seinem
                // eigenen Stapel. Die Menü-Taste der Fernbedienung führt
                // von selbst zurück.
                TVShell()
                    .overlay(alignment: .topTrailing) {
                        OhneServerBalken().focusable(false).allowsHitTesting(false).padding(60)
                    }
                    // Die Verwaltungssperre: meldet der Server
                    // „gesperrt", erscheint hier der Entsperr-Dialog. Die
                    // Sperre selbst richtet man im Browser oder am iPhone
                    // ein — der Fernseher braucht nur den Schlüssel.
                    .sheet(isPresented: Binding(
                        get: { session.adminSperre != nil },
                        set: { if !$0 { session.adminEntsperrenAbbrechen() } })) {
                        AdminUnlockView().environment(session)
                    }
            }
        }
        // Aus dem Ruhezustand: Der Server kann inzwischen fehlen — oder
        // wieder da sein.
        .onChange(of: phase) { _, neu in
            if neu == .active { session.wiederVorn() }
        }
    }
}

// MARK: - Server antwortet nicht

/// Der gespeicherte Server antwortet nicht — wie am iPhone, ohne Downloads:
/// Die gibt es am Fernseher nicht.
struct TVUnerreichbarView: View {
    @Environment(Session.self) private var session
    let stand: Unerreichbar

    var body: some View {
        VStack(spacing: 44) {
            VStack(spacing: 14) {
                Text("Dein Server ist nicht erreichbar").font(.title2.weight(.bold))
                if !stand.name.isEmpty {
                    Text(verbatim: stand.name).font(.title3).foregroundStyle(Theme.label2)
                }
            }
            VersuchteWege(stand: stand)
                .font(.callout)
                .padding(36)
                .frame(width: 1000)
                .background(RoundedRectangle(cornerRadius: 24, style: .continuous).fill(Theme.surface))
            Text("Ist er eingeschaltet? Sobald er antwortet, geht es hier von selbst weiter.")
                .font(.callout).foregroundStyle(Theme.label2)
            HStack(spacing: 40) {
                Button { session.erneutVerbinden() } label: { Text("Erneut versuchen") }
                Button("Anderer Server") { session.serverWechseln() }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

// MARK: - Server eintragen

struct TVServerView: View {
    @Environment(Session.self) private var session
    let message: String?
    @State private var address = ""

    var body: some View {
        VStack(spacing: 30) {
            Text("Bobcine").font(.system(size: 64, weight: .bold))
            Text("Gib die Adresse deines Servers ein.")
                .font(.title3).foregroundStyle(Theme.label2)

            TextField("192.168.1.20:8097", text: $address)
                .textFieldStyle(.plain)
                .frame(width: 620)

            if let message {
                Text(message).font(.callout).foregroundStyle(Theme.bad)
            }

            HStack(spacing: 40) {
                Button("Verbinden") {
                    Task { await session.useServer(address: address) }
                }
                .disabled(address.isEmpty)

                // Schon Server gespeichert: zurück zur Liste.
                if !session.server.isEmpty {
                    Button("Gespeicherte Server") { session.zurueckZurServerliste() }
                }
            }
        }
        .padding(80)
        .onAppear {
            if address.isEmpty, let vorschlag = session.adressVorschlag { address = vorschlag }
        }
    }
}

struct TVMessageView: View {
    let title: String
    let text: String

    var body: some View {
        VStack(spacing: 20) {
            Text(title).font(.system(size: 44, weight: .bold)).multilineTextAlignment(.center)
            Text(text).font(.title3).foregroundStyle(Theme.label2)
                .multilineTextAlignment(.center).frame(maxWidth: 760)
        }
        .padding(80)
    }
}

// MARK: - Profile

struct TVProfilesView: View {
    @Environment(Session.self) private var session
    let profiles: [ProfileCard]
    /// Zurück zum Code. nil: kein solcher Knopf.
    var mitCode: (() -> Void)? = nil
    @State private var einladung = false
    /// Der Fokus beginnt beim ersten Profil — nicht beim Knopf darunter,
    /// der zurück zum Code führt (ein Klick gleich nach dem Öffnen ging
    /// sonst dorthin zurück, von wo man kam).
    @FocusState private var fokus: String?

    var body: some View {
        VStack(spacing: 60) {
            Text("Wer schaut?").font(.system(size: 54, weight: .bold))
            HStack(spacing: 60) {
                ForEach(profiles) { profile in
                    Button {
                        Task { await session.chooseProfile(profile) }
                    } label: {
                        VStack(spacing: 18) {
                            ProfilAvatar(name: profile.name, avatar: profile.avatar, accountId: profile.id, size: 160)
                            Text(profile.name).font(.title3)
                                .lineLimit(1)
                                .frame(maxWidth: 220)
                        }
                        .padding(.horizontal, 30)
                        .padding(.vertical, 26)
                    }
                    .buttonStyle(.card)
                    .focused($fokus, equals: profile.id)
                    .accessibilityLabel(Text(verbatim: profile.name))
                }
            }
            if let error = session.lastError {
                Text(error).foregroundStyle(Theme.bad)
            }

            HStack(spacing: 40) {
                if let mitCode {
                    Button(action: mitCode) {
                        Label("Mit Code anmelden", systemImage: "number")
                    }
                }
                Button {
                    einladung = true
                } label: {
                    Label("Einladung einlösen", systemImage: "envelope.open")
                }
                Button {
                    session.serverWechseln()
                } label: {
                    Label("Server wechseln", systemImage: "server.rack")
                }
            }
        }
        .defaultFocus($fokus, profiles.first?.id)
        .fullScreenCover(isPresented: $einladung) {
            TVEinladungView().environment(session)
        }
    }
}

struct TVUnlockView: View {
    @Environment(Session.self) private var session
    let profile: ProfileCard
    @State private var secret = ""
    @State private var working = false

    var body: some View {
        VStack(spacing: 30) {
            ProfilAvatar(name: profile.name, avatar: profile.avatar, accountId: profile.id, size: 140)
            Text(profile.name).font(.system(size: 40, weight: .semibold))
            // Nach einem Zurücksetzen: „Neue PIN festlegen", dann „Noch
            // einmal" — der Text kommt fertig übersetzt aus BobcineKit.
            if let schutz = session.neuerSchutz {
                Text(verbatim: schutz.titel).font(.system(size: 30, weight: .semibold))
            }
            SecureField(art == "pin" ? "PIN" : "Passwort", text: $secret)
                .frame(width: 460)
                // Für eine PIN die Zifferntastatur — mit der Fernbedienung
                // sind das ein paar Klicks statt einer Reise durchs Alphabet.
                .keyboardType(art == "pin" ? .numberPad : .default)
                .onSubmit(weiter)
            if let error = session.lastError {
                Text(error).foregroundStyle(Theme.bad)
                    .multilineTextAlignment(.center).frame(maxWidth: 900)
            }
            HStack(spacing: 40) {
                Button(action: weiter) {
                    if working { ProgressView() } else { Text("Weiter") }
                }
                .disabled(secret.isEmpty || working)
                Button(action: zurueck) {
                    Label("Zurück zur Profilauswahl", systemImage: "chevron.left")
                }
            }
        }
        .padding(80)
        // Die Menü-Taste führt zurück zu den Profilen, statt die App zu verlassen.
        .onExitCommand(perform: zurueck)
    }

    /// Beim Festlegen nach einem Zurücksetzen die Art, die der Server
    /// nannte, sonst die des Profils.
    private var art: String { session.neuerSchutz?.art ?? profile.lockKind }

    private func zurueck() {
        session.neuenSchutzAbbrechen()
        session.lastError = nil
        Task { await session.signOut() }
    }

    private func weiter() {
        guard !working, !secret.isEmpty else { return }
        working = true
        Task {
            await session.unlock(profile, secret: secret)
            working = false
            // Jeder Schritt beim Festlegen beginnt mit einem leeren Feld —
            // und nach einem Fehler muss niemand erst Zeichen löschen.
            if session.neuerSchutz != nil || session.me == nil { secret = "" }
        }
    }
}

// MARK: - Startseite

struct TVHomeView: View {
    @Environment(Session.self) private var session
    @State private var rows: [HomeRow] = []
    @State private var reihen: [Reihe] = []
    @State private var listen: [Liste] = []
    @State private var focused: Item?
    @State private var playing: Abspielstart?
    @State private var geladen = false
    @State private var fehler: String?
    /// Der Vorschlag oben (Startseite.vorschlag), wie im Browser; nil: wie
    /// bisher der fokussierte oder der erste Titel.
    @State private var vorschlag: Startvorschlag?
    /// Ging „Aus „Weiterschauen“ entfernen" schief, steht hier, warum.
    @State private var meldung: String?

    var body: some View {
        ZStack(alignment: .topLeading) {
            // Das Bild des gerade fokussierten Titels im Hintergrund — so
            // sieht man schon beim Durchblättern, worum es geht. Steht der
            // Fokus oben beim Vorschlag (oder noch nirgends), dessen Bild.
            TVBackdrop(item: focused ?? vorschlag?.item ?? rows.first?.items.first)

            ScrollView {
                VStack(alignment: .leading, spacing: 50) {
                    if let vorschlag {
                        // Der Vorschlag mit „Ansehen" und „Mehr Infos" — der
                        // erste Fokus der Seite, wie in der TV-App von Apple.
                        // Kommt der Fokus hierher zurück, zeigt der
                        // Hintergrund wieder ihn.
                        TVVorschlag(vorschlag: vorschlag,
                                    abspielen: { playing = $0 },
                                    fokusOben: { focused = nil })
                            .padding(.top, 60)
                    } else if let item = focused ?? rows.first?.items.first {
                        VStack(alignment: .leading, spacing: 12) {
                            Text(item.title).font(.system(size: 62, weight: .bold)).lineLimit(2).minimumScaleFactor(0.7)
                            Text([item.subtitleLine, Wertungen.kurz(item) ?? ""].filter { !$0.isEmpty }.joined(separator: " · "))
                                .font(.title3).foregroundStyle(Theme.label2)
                            if let overview = item.overview, !overview.isEmpty {
                                Text(overview).font(.body).foregroundStyle(Theme.label2)
                                    .lineLimit(3).frame(maxWidth: 1200, alignment: .leading)
                            }
                        }
                        .padding(.top, 60)
                    }

                    // Ein Klick öffnet die Titelseite; wer gleich schauen
                    // will, drückt lang und wählt „Abspielen".
                    // Wie im Browser: die erste Reihe des Servers, dann die
                    // Filmreihen, dann der Rest („Für dich" bleibt unter
                    // Weiterschauen).
                    ForEach(rows.prefix(Startseite.vorDenFilmreihen(rows))) { row in
                        TVRail(title: row.title, items: row.items, focused: $focused, ohneNeu: row.key == "resume" || row.key == "watchlist", menu: { item in
                            tvKartenMenue(item, session: session) { playing = $0 }
                            // Nur in „Weiterschauen" — im Browser das × an der Karte.
                            if row.key == "resume" {
                                Button {
                                    Task { await ausblenden(item) }
                                } label: {
                                    Label("Aus „Weiterschauen“ entfernen", systemImage: "xmark.circle")
                                }
                            }
                        })
                    }
                    if !reihen.isEmpty {
                        TVReihenRail(reihen: reihen)
                    }
                    ForEach(rows.dropFirst(Startseite.vorDenFilmreihen(rows))) { row in
                        TVRail(title: row.title, items: row.items, focused: $focused, ohneNeu: row.key == "resume" || row.key == "watchlist", menu: { item in
                            tvKartenMenue(item, session: session) { playing = $0 }
                            // Nur in „Weiterschauen" — im Browser das × an der Karte.
                            if row.key == "resume" {
                                Button {
                                    Task { await ausblenden(item) }
                                } label: {
                                    Label("Aus „Weiterschauen“ entfernen", systemImage: "xmark.circle")
                                }
                            }
                        })
                    }

                    // Nach den Reihen des Servers: die eigenen und geteilten
                    // Listen. Sie öffnen eine eigene Seite, statt gleich
                    // abzuspielen — eine Liste ist keine einzelne Datei. Die
                    // Listen stehen immer da: dort lässt sich auch eine neue
                    // anlegen.
                    if geladen {
                        TVListenRail(listen: listen)
                    }

                    // Laden, Fehler, leer — jeweils mit etwas, das den
                    // Fokus bekommen kann, sonst stünde man vor einer
                    // leeren Fläche ohne Ausweg.
                    if let fehler, rows.isEmpty {
                        TVFehler(text: fehler) { await laden() }
                            .padding(.top, 80)
                    } else if !geladen {
                        LadeRad().frame(maxWidth: .infinity).padding(.top, 160)
                    } else if rows.isEmpty, reihen.isEmpty {
                        VStack(alignment: .leading, spacing: 16) {
                            Text("Noch nichts da").font(.title2.weight(.semibold))
                            Text("Sobald auf dem Server Filme oder Serien liegen, erscheinen sie hier.")
                                .font(.title3).foregroundStyle(Theme.label2)
                            Button("Nochmal versuchen") { Task { await laden() } }
                        }
                        .padding(.top, 80)
                    }
                }
                .padding(.horizontal, 60)
                .padding(.bottom, 60)
            }
        }
        // Nicht `?? Home(rows: [])`: der Erbauer, den Swift einer Struktur
        // von selbst mitgibt, ist nur innerhalb ihres Moduls sichtbar —
        // auch wenn alle Felder öffentlich sind. Von hier aus, aus einem
        // anderen Ziel, wäre er unerreichbar. Die leere Liste tut es auch.
        .task { await laden() }
        // Zurück von einer Liste oder einer Titelseite: dort kann eine
        // Liste entstanden, umbenannt oder gelöscht worden sein.
        .onAppear {
            if geladen { Task { await ladeListen() } }
        }
        // Zurück aus dem Player oder nach einem Haken: „Weiterschauen" gleich neu.
        .onChange(of: session.standAenderung) { Task { await laden() } }
        .fullScreenCover(item: $playing) { s in
            TVPlayerView(item: s.item, vonVorn: s.vonVorn).environment(session)
        }
        .onChange(of: playing == nil) { _, zu in
            if zu { session.standGeaendert() }
        }
        .alert("Das hat nicht geklappt", isPresented: Binding(
            get: { meldung != nil }, set: { if !$0 { meldung = nil } })) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(meldung ?? "")
        }
    }

    /// Einen Titel aus „Weiterschauen" nehmen (bei einer Folge die Serie —
    /// das erledigt der Server). Stand und Haken bleiben; schaut man ihn
    /// wieder, ist er wieder da. Danach die Startseite neu.
    private func ausblenden(_ item: Item) async {
        do {
            try await session.client.weiterschauenAusblenden(item.id)
        } catch {
            if !APIClient.istAbbruch(error) { meldung = Session.text(error) }
            return
        }
        if focused?.id == item.id { focused = nil }
        await laden()
    }

    private func ladeListen() async {
        listen = (try? await session.client.playlists()) ?? []
    }

    private func laden() async {
        fehler = nil
        // Startseite und Filmreihen gleichzeitig; für die Reihe genügen
        // zwölf Filmreihen mit mindestens zwei Filmen (?limit=12).
        let client = session.client
        async let filmreihen = try? client.collections(limit: 12)
        do {
            // Leere Reihen gar nicht erst zeigen: eine Überschrift ohne
            // Karten ist ein Fokus-Loch.
            rows = Startseite.aufbereitet(try await client.home().rows)
            // Der Vorschlag bleibt, solange er passt — auch über Neuladen
            // hinweg, bis die App neu startet (Session.startVorschlag).
            vorschlag = Startseite.vorschlag(rows, bisher: session.startVorschlag)
            if let vorschlag { session.startVorschlag = vorschlag.item.id }
        } catch {
            if !APIClient.istAbbruch(error) { fehler = Session.text(error) }
        }
        await ladeListen()
        reihen = await filmreihen ?? []
        geladen = true
        // Der Zähler der Neuigkeiten in der Leiste — wie im Browser
        // nebenbei aufgefrischt.
        await session.refreshMe()
    }
}

/// Der Vorschlag oben auf der Startseite: klein die Reihe, aus der er
/// kommt („Für dich"), der Schriftzug des Titels (sonst der Titel), die
/// Angaben und die Knöpfe „Ansehen" und „Mehr Infos" — wie im Browser.
struct TVVorschlag: View {
    @Environment(Session.self) private var session
    let vorschlag: Startvorschlag
    let abspielen: (Abspielstart) -> Void
    /// Ein Knopf hier hat den Fokus bekommen.
    let fokusOben: () -> Void
    @State private var logo: URL?
    /// Welcher der beiden Knöpfe den Fokus hat. „Runter" aus der Leiste
    /// landet auf „Ansehen" — sonst nähme tvOS den Knopf, der gerade
    /// darunter steht, und das war „Mehr Infos".
    @FocusState private var fokus: Knopf?

    private enum Knopf: Hashable { case ansehen, infos }

    private var item: Item { vorschlag.item }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(vorschlag.quelle)
                .font(.headline).foregroundStyle(Theme.label2)
            if let logo {
                TitelLogo(url: logo, titel: item.title, maxBreite: 640, maxHoehe: 180) { titel }
            } else {
                titel
            }
            Text([item.subtitleLine, Wertungen.kurz(item) ?? ""].filter { !$0.isEmpty }.joined(separator: " · "))
                .font(.title3).foregroundStyle(Theme.label2)
            if let overview = item.overview, !overview.isEmpty {
                Text(overview).font(.body).foregroundStyle(Theme.label2)
                    .lineLimit(3).frame(maxWidth: 1200, alignment: .leading)
            }
            HStack(spacing: 30) {
                Button {
                    abspielen(Abspielstart(item: item))
                } label: {
                    Label("Ansehen", systemImage: "play.fill")
                }
                .focused($fokus, equals: .ansehen)
                NavigationLink {
                    TVDetailView(itemId: item.id, vorschau: item)
                } label: {
                    Text("Mehr Infos")
                }
                .focused($fokus, equals: .infos)
            }
            .padding(.top, 16)
        }
        // Die Knöpfe sind ein eigener Fokus-Bereich: von der ersten Reihe
        // nach oben landet man hier, auch wenn darüber nichts genau steht.
        .focusSection()
        .defaultFocus($fokus, .ansehen, priority: .userInitiated)
        .onChange(of: fokus) { _, neu in if neu != nil { fokusOben() } }
        .task(id: item.id) {
            logo = await session.client.logoURL(for: item)
        }
    }

    private var titel: some View {
        Text(item.title).font(.system(size: 62, weight: .bold)).lineLimit(2).minimumScaleFactor(0.7)
    }
}

struct TVBackdrop: View {
    @Environment(Session.self) private var session
    let item: Item?
    @State private var url: URL?

    var body: some View {
        ZStack {
            Theme.background
            if let url {
                MedienBild(url: url)
                    .ignoresSafeArea()
                    .overlay(LinearGradient(
                        colors: [.black.opacity(0.95), .black.opacity(0.55), .black.opacity(0.9)],
                        startPoint: .leading, endPoint: .trailing))
            }
        }
        .ignoresSafeArea()
        .animation(.easeInOut(duration: 0.4), value: url)
        .task(id: item?.id) {
            guard let item else { url = nil; return }
            url = await session.client.artworkURL(for: item, wide: true, breite: Bildbreite.kopf)
        }
    }
}

/// Eine Reihe von Karten. Ein Klick öffnet die Titelseite — ausser die
/// Reihe gibt mit `play` etwas anderes vor, etwa „die Liste ab hier
/// spielen". Ein langer Druck auf die Fernbedienung öffnet `menu`, je
/// Titel: dort steht, was sonst einen Umweg bräuchte.
struct TVRail<Menu: View>: View {
    let title: String
    let items: [Item]
    @Binding var focused: Item?
    var play: ((Item) -> Void)? = nil
    /// Ohne „Neu": in allem Persönlichen (Weiterschauen, Merkliste, Listen).
    var ohneNeu = false
    @ViewBuilder var menu: (Item) -> Menu
    /// Welche Karte dieser Reihe gerade den Fokus hat — für die bewegte
    /// Vorschau. Anders als `focused` wird das beim Verlassen wieder leer.
    @State private var fokusId: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text(title).font(.title2.weight(.semibold))
            TVQuerReihe {
                LazyHStack(alignment: .top, spacing: 40) {
                    ForEach(items) { item in
                        // Kein `.focusable()` darum: die Karte ist schon ein
                        // Knopf mit `.card`-Stil, und ein zweiter Fokus-
                        // Halter darüber schluckte den Klick.
                        TVCard(item: item, play: play == nil ? nil : { if let play { play(item) } },
                               vorschauAn: fokusId == item.id, ohneNeu: ohneNeu,
                               menu: { menu(item) })
                            .onFocusChangeCompat { jetzt in
                                if jetzt {
                                    focused = item
                                    fokusId = item.id
                                } else if fokusId == item.id {
                                    fokusId = nil
                                }
                            }
                    }
                }
                .padding(.vertical, 24)
            }
        }
        // Eine Reihe ist ein Fokus-Bereich: nach unten geht es in die
        // nächste Reihe, auch wenn sie kürzer ist und rechts nichts steht.
        .focusSection()
    }
}

struct TVCard<Menu: View>: View {
    @Environment(Session.self) private var session
    let item: Item
    /// Was ein Klick tut. nil: die Titelseite öffnen.
    var play: (() -> Void)? = nil
    /// Die Karte hat den Fokus: nach einer Sekunde läuft im Bild eine
    /// stumme Vorschau, wie auf dem Apple TV üblich.
    var vorschauAn = false
    /// Ohne das rote „Neu" links oben.
    var ohneNeu = false
    @ViewBuilder var menu: () -> Menu
    @Environment(\.tvKartenBreite) private var breite
    @State private var url: URL?
    @State private var vorschau: URL?

    var body: some View {
        Group {
            if let play {
                Button(action: play) { karte }
            } else {
                NavigationLink {
                    TVDetailView(itemId: item.id, vorschau: item)
                } label: {
                    karte
                }
            }
        }
        .buttonStyle(.card)
        .contextMenu { menu() }
        .task { url = await session.client.artworkURL(for: item, breite: Bildbreite.karte) }
        .task(id: vorschauAn) {
            guard vorschauAn else { vorschau = nil; return }
            try? await Task.sleep(for: .seconds(1))
            if Task.isCancelled { return }
            vorschau = await session.client.vorschauURL(itemId: item.id)
        }
    }

    private var karte: some View {
        VStack(alignment: .leading, spacing: 10) {
            Artwork(url: url, title: item.title, corner: 10)
                .frame(width: breite, height: breite * 1.5)
                .overlay {
                    if let vorschau {
                        StummeVorschau(url: vorschau)
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                }
                .overlay(alignment: .top) { KartenAbzeichen(item: item, gross: true, ohneNeu: ohneNeu) }
                .overlay(alignment: .bottomTrailing) { if item.isSeen { TVGesehenMarke() } }
                .overlay(alignment: .bottom) {
                    // Bei Serien zählt der Balken die gesehenen Folgen.
                    if balken > 1 && !item.isSeen {
                        TVBalken(prozent: balken)
                    }
                }
            // Bei einer Folge oben die Serie, darunter „S2 F1 · Titel" — wie
            // im Browser und auf Android TV. „Lügen" allein sagte nicht, wozu
            // die Folge gehört.
            Text(Weiterschauen.oben(item)).font(.body).lineLimit(1).tvKartenText(breite)
            // Die zweite Zeile steht immer da, notfalls leer: Sonst sind die
            // Karten einer Reihe verschieden hoch.
            Text(unterzeile.isEmpty ? " " : unterzeile).font(.caption).foregroundStyle(Theme.label2)
                .lineLimit(1).tvKartenText(breite)
        }
        .padding(.bottom, 14)
    }

    /// „4 von 10 Folgen" bei einer Serie mit Stand (nur für dieses Profil),
    /// „S2 F1 · Titel" bei einer Folge, sonst Jahr und Wertung.
    private var unterzeile: String {
        if let stand = item.folgenStand { return stand }
        if item.kind == "episode" {
            return (item.seriesTitle ?? "").isEmpty ? (item.folgenKurz ?? "") : Weiterschauen.folgenName(item)
        }
        return [item.jahresText, Wertungen.kurz(item)].compactMap { $0 }.joined(separator: " · ")
    }

    private var balken: Double {
        item.kind == "series" ? max(item.percent, item.folgenAnteil) : item.percent
    }
}

// MARK: - Fokus

extension View {
    /// `onFocusChange` heisst je nach Fassung anders; dieser Umweg hält die
    /// Ansichten frei von Versionsabfragen.
    @ViewBuilder
    func onFocusChangeCompat(_ action: @escaping (Bool) -> Void) -> some View {
        modifier(FocusReporter(action: action))
    }
}

private struct FocusReporter: ViewModifier {
    let action: (Bool) -> Void
    @FocusState private var focused: Bool

    func body(content: Content) -> some View {
        content
            .focused($focused)
            .onChange(of: focused) { _, now in action(now) }
    }
}
