// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// Das Gerüst nach der Anmeldung.
///
/// Auf dem iPhone unten eine Leiste mit fünf Reitern — mehr fasst sie
/// nicht, ohne dass iOS den Rest unter „Mehr" versteckt (und dort jeden
/// Reiter in einen zweiten Navigationsstapel steckt). Was seltener der
/// erste Griff ist, steht unter „Ich". Auf iPad und Mac die Seitenleiste
/// links, dort ist Platz für alles. Der Inhalt ist derselbe.
struct LibraryShell: View {
    @Environment(Session.self) private var session
    @State private var tab: Tab = LibraryShell.zuletzt

    /// Der zuletzt offene Reiter. Wechselt die Sprache, baut sich die App
    /// neu auf (siehe `BobcineApp`) — ohne das hier stünde man danach wieder
    /// auf der Startseite statt bei den Einstellungen, wo man sie gewählt hat.
    private static var zuletzt: Tab = .home

    /// Der eine Player für alles, was eine Karte direkt abspielt (das
    /// Kontextmenü, `titelMenue`). Titelseiten haben ihren eigenen.
    @State private var abspielstart: Abspielstart?

    enum Tab: Hashable, CaseIterable {
        case home, movies, series, search, watchlist, favorites, collections, playlists, news, wishes
        case downloads, ich, verwaltung

        var title: LocalizedStringKey {
            switch self {
            case .home: "Startseite"
            case .movies: "Filme"
            case .series: "Serien"
            case .search: "Suchen"
            case .watchlist: "Merkliste"
            case .favorites: "Favoriten"
            case .collections: "Filmreihen"
            case .playlists: "Listen"
            case .wishes: "Wünsche"
            case .news: "Neuigkeiten"
            case .downloads: "Downloads"
            case .ich: "Ich"
            case .verwaltung: "Verwaltung"
            }
        }
        var symbol: String {
            switch self {
            case .home: "house"
            case .movies: "film"
            case .series: "tv"
            case .search: "magnifyingglass"
            case .watchlist: "bookmark"
            case .favorites: "heart"
            case .collections: "square.stack"
            case .playlists: "list.bullet.rectangle"
            case .wishes: "plus.circle"
            case .news: "bell"
            case .downloads: "arrow.down.circle"
            case .ich: "person.crop.circle"
            case .verwaltung: "gearshape"
            }
        }

        /// Die Ziele im Menü „Gehe zu" des Macs (⌘1 …).
        static func ausMenue(_ name: String) -> Tab? {
            switch name {
            case "home": .home
            case "movies": .movies
            case "series": .series
            case "watchlist": .watchlist
            case "collections": .collections
            case "search": .search
            default: nil
            }
        }

        /// Die fünf Reiter des iPhones.
        static let telefon: [Tab] = [.home, .movies, .series, .search, .ich]
        /// Die Seitenleiste von iPad und Mac, oberer Teil.
        static let seitenleiste: [Tab] = [.home, .movies, .series, .search, .watchlist, .favorites,
                                          .collections, .playlists, .news, .wishes, .downloads]
    }

    var body: some View {
        Group {
            #if os(iOS)
            if UIDevice.current.userInterfaceIdiom == .phone {
                phoneLayout
            } else {
                splitLayout
            }
            #else
            splitLayout
            #endif
        }
        // Die Verwaltungssperre: antwortet der Server auf eine
        // Verwaltungs-Anfrage mit „gesperrt", merkt sich die Sitzung das,
        // und hier erscheint der Dialog — egal, aus welcher Ansicht die
        // Anfrage kam. Nach dem Entsperren läuft sie von selbst weiter.
        //
        // Derselbe Platz für die Bestätigung beim Ändern von Rechten
        // (Gruppen, Grenzen eines Kontos): ein Blatt, nicht zwei — zwei
        // Blätter an derselben Ansicht vertragen sich nicht immer. Das
        // Blatt bleibt offen, bis die Anfrage durch ist oder abgebrochen
        // wird; schliesst es sich von aussen, wird die wartende Anfrage
        // abgebrochen, damit sie nie hängen bleibt.
        .sheet(isPresented: Binding(
            get: { session.adminSperre != nil || session.bestaetigungOffen },
            set: { offen in
                guard !offen else { return }
                if session.adminSperre != nil { session.adminEntsperrenAbbrechen() }
                if session.bestaetigungOffen { session.bestaetigenAbbrechen() }
            })) {
            if session.adminSperre != nil {
                AdminUnlockView().environment(session)
            } else {
                BestaetigenView().environment(session)
            }
        }
        // Abspielen aus dem Kontextmenü einer Karte, von überall her.
        .environment(\.abspielen, { start in abspielstart = start })
        .playerZeigen(item: $abspielstart) { start in
            PlayerAuftrag(item: start.item, vonVorn: start.vonVorn)
        }
        // Offline entstandener Stand geht an den Server, sobald er wieder
        // erreichbar ist — beim Hineinkommen und bei jedem Wechsel des Profils.
        .task(id: session.me?.account.id) { await standNachreichen() }
        .onChange(of: tab) { Self.zuletzt = tab }
        #if os(macOS)
        // ⌘F aus dem Menü: zur Suche.
        .onReceive(NotificationCenter.default.publisher(for: .bobcineSuchen)) { _ in tab = .search }
        // ⌘1 … ⌘6 aus dem Menü „Gehe zu".
        .onReceive(NotificationCenter.default.publisher(for: .bobcineGeheZu)) { n in
            if let ziel = n.object as? String, let neu = Tab.ausMenue(ziel) { tab = neu }
        }
        // Ein Player-Fenster ging zu: „Weiterschauen", Haken und Merkliste
        // überall neu — nicht erst beim nächsten Öffnen.
        .onReceive(NotificationCenter.default.publisher(for: .bobcinePlayerZu)) { _ in
            session.standGeaendert()
        }
        #else
        .onChange(of: abspielstart == nil) { _, zu in
            if zu { session.standGeaendert() }
        }
        #endif
    }

    private func standNachreichen() async {
        #if !os(tvOS)
        guard let me = session.me, let server = session.aktiverServer else { return }
        await Downloads.shared.nachreichen(client: session.client, serverId: server.id,
                                           accountId: me.account.id)
        #endif
    }

    // MARK: - iPhone

    #if os(iOS)
    private var phoneLayout: some View {
        TabView(selection: $tab) {
            ForEach(Tab.telefon, id: \.self) { item in
                NavigationStack { screen(for: item) }
                    .tabItem { Label(item.title, systemImage: item.symbol) }
                    // Der Zähler der Neuigkeiten hängt an „Ich", wo sie
                    // jetzt stehen — nur die eigenen.
                    .badge(item == .ich ? ungelesen : 0)
                    .tag(item)
            }
        }
    }
    #endif

    // MARK: - iPad und Mac

    private var splitLayout: some View {
        NavigationSplitView {
            // `List(selection:)` will ein wahlfreies Binding — in einer
            // Liste kann nichts ausgewählt sein. `TabView(selection:)`
            // oben will das Gegenteil, denn ein Reiter ist immer aktiv.
            // Derselbe Zustand bedient beides, nur eben nicht unverändert.
            List(selection: Binding(
                get: { Optional(tab) },
                set: { if let neu = $0 { tab = neu } })) {
                Section {
                    ForEach(Tab.seitenleiste, id: \.self) { item in
                        Label(item.title, systemImage: item.symbol)
                            .badge(item == .news ? ungelesen : 0)
                            .tag(item)
                    }
                }
                Section {
                    // Besitzer und Mitverwalter — nicht nur der Besitzer.
                    // Nur am Mac: das iPad ist zum Schauen da. Ein echter
                    // Eintrag der Auswahl, damit er markiert bleibt und
                    // nicht über die Seitenleiste geschoben wird.
                    if session.verwaltungHier {
                        Label(Tab.verwaltung.title, systemImage: Tab.verwaltung.symbol).tag(Tab.verwaltung)
                    }
                    Label("Profil", systemImage: Tab.ich.symbol).tag(Tab.ich)
                }
            }
            #if os(macOS)
            .navigationTitle(String(localized: "Bobcine", bundle: .bobcine, locale: .bobcine))
            .listStyle(.sidebar)
            // Breit genug für „Neuigkeiten" samt Zähler — vorher „Neuigke…".
            .navigationSplitViewColumnWidth(min: 190, ideal: 210)
            #else
            // Wie im Browser: das Bobcine-Zeichen neben dem Namen, ein Tipp
            // führt zur Startseite.
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button { tab = .home } label: {
                        HStack(spacing: 9) {
                            Image("Zeichen")
                                .resizable()
                                .frame(width: 26, height: 26)
                                .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                            Text(verbatim: "Bobcine").font(.title3.weight(.bold))
                        }
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(Text("Bobcine – Startseite"))
                }
            }
            #endif
        } detail: {
            // Je Eintrag ein eigener Stapel: wer in „Filme" drei Titel tief
            // ist und zu „Serien" wechselt, landet oben in „Serien" — nicht
            // im Stapel des vorigen Eintrags.
            NavigationStack { screen(for: tab) }
                .id(tab)
        }
        // Kein Admin mehr (Rechte entzogen, Profil gewechselt): nicht in der
        // Verwaltung stehen bleiben.
        .onChange(of: session.verwaltungHier) { _, darf in
            if !darf, tab == .verwaltung { tab = .home }
        }
    }

    /// Wie viele Neuigkeiten noch ungelesen sind. 0 zeigt keinen Punkt.
    private var ungelesen: Int { session.me?.ungelesen ?? 0 }

    @ViewBuilder
    private func screen(for tab: Tab) -> some View {
        switch tab {
        case .home:      HomeView()
        case .movies:    BrowseView(kind: "movie", title: String(localized: "Filme", bundle: .bobcine, locale: .bobcine))
        case .series:    BrowseView(kind: "series", title: String(localized: "Serien", bundle: .bobcine, locale: .bobcine))
        case .search:    SuchenView()
        case .watchlist: WatchlistView()
        case .favorites: FavoritenView()
        case .collections: CollectionsView()
        case .playlists: PlaylistsView()
        case .wishes:    WishesView()
        case .news:      NeuigkeitenView()
        case .downloads: DownloadsView()
        case .ich:
            #if os(iOS)
            if UIDevice.current.userInterfaceIdiom == .phone { IchView() } else { SettingsView() }
            #else
            SettingsView()
            #endif
        case .verwaltung:
            if session.verwaltungHier { AdminView() } else { HomeView() }
        }
    }
}

// MARK: - Startseite

struct HomeView: View {
    /// So viele Filmreihen zeigt die Startseite — wie im Browser.
    static let reihenAnzahl = 12
    @Environment(Session.self) private var session
    @State private var rows: [HomeRow] = []
    @State private var reihen: [Reihe] = []
    @State private var loading = true
    @State private var error: String?
    /// Der Vorschlag oben (Startseite.vorschlag); nil: wie bisher der erste
    /// Titel der ersten Reihe.
    @State private var vorschlag: Startvorschlag?
    /// Der Hinweis unten nach „Aus „Weiterschauen“ entfernen" — mit
    /// „Rückgängig", wie der Toast im Browser.
    @State private var hinweis: WeiterHinweis?
    /// Kinderprofile: ist die Bildschirmzeit für heute aufgebraucht, steht
    /// oben ein Band — wie im Browser (bzBand).
    @State private var bildschirmzeit: Bildschirmzeit?

    var body: some View {
        // Gesucht wird unter „Suchen" — ein Feld, nicht eins je Seite.
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 30) {
                if let bz = bildschirmzeit, bz.aktiv, bz.erlaubt != true {
                    Label(bz.hauptzeile, systemImage: "moon")
                        .font(.body)
                        .padding(.horizontal, 16).padding(.vertical, 12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.fill))
                        .padding(.horizontal, 20)
                        .padding(.top, 12)
                }
                if let vorschlag {
                    HeroBanner(item: vorschlag.item, quelle: vorschlag.quelle)
                } else if let first = rows.first?.items.first {
                    HeroBanner(item: first)
                }
                // Wie im Browser: die erste Reihe des Servers, dann die
                // Filmreihen, dann der Rest („Für dich" bleibt unter
                // Weiterschauen).
                ForEach(rows.prefix(Startseite.vorDenFilmreihen(rows))) { row in
                    Rail(title: row.title, items: row.items, wide: row.isWide,
                         ausWeiterschauen: ausWeiterschauen(row))
                }
                if !reihen.isEmpty {
                    ReihenRail(reihen: Array(reihen.prefix(12)))
                }
                ForEach(rows.dropFirst(Startseite.vorDenFilmreihen(rows))) { row in
                    Rail(title: row.title, items: row.items, wide: row.isWide,
                         ausWeiterschauen: ausWeiterschauen(row))
                }
            }
            .padding(.bottom, 40)
        }
        .overlay {
            if !loading, error == nil, rows.isEmpty {
                ContentUnavailableView("Noch nichts da", systemImage: "film.stack",
                    description: Text(leerText))
            } else if rows.isEmpty {
                Loading(loading: loading, error: error, retry: load)
            }
        }
        .overlay(alignment: .bottom) {
            if let hinweis {
                WeiterHinweisLeiste(hinweis: hinweis) { id in
                    Task { await zurueckholen(id) }
                }
                .padding(.horizontal, 20).padding(.bottom, 16)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.easeOut(duration: 0.25), value: hinweis?.id)
        // Der Hinweis geht nach ein paar Sekunden von selbst.
        .task(id: hinweis?.id) {
            guard hinweis != nil else { return }
            try? await Task.sleep(for: .seconds(6))
            if Task.isCancelled { return }
            hinweis = nil
        }
        .navigationTitle(String(localized: "Startseite", bundle: .bobcine, locale: .bobcine))
        #if !os(macOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .task { await load() }
        .refreshable { await load() }
        // „Weiterschauen", Haken und Merkliste nach jeder Änderung sofort
        // stimmen lassen — auch wenn die Startseite gerade nicht vorn ist.
        .onChange(of: session.standAenderung) { Task { await load() } }
    }

    /// Was ein Admin tun kann, hängt vom Gerät ab: am Mac gibt es die
    /// Verwaltung, auf iPhone und iPad nicht.
    private var leerText: LocalizedStringKey {
        if session.verwaltungHier {
            return "Lege unter „Verwaltung“ eine Bibliothek an und zeige Bobcine, wo deine Filme liegen."
        }
        if session.isAdmin {
            return "Lege in der Mac-App oder im Browser eine Bibliothek an und zeige Bobcine, wo deine Filme liegen."
        }
        // Kinderprofil: Es gibt Filme, nur ist noch keiner für dieses Alter
        // freigegeben — „Noch nichts da" stimmte dann nicht (wie im Browser).
        if session.me?.account.isKid == true {
            return "Für dein Profil ist noch nichts freigegeben. Frag jemanden, der Bobcine verwaltet."
        }
        return "Sobald der Besitzer Filme hinzufügt, erscheinen sie hier."
    }

    /// Nur die Reihe „Weiterschauen" bekommt im Kontextmenü „Aus
    /// „Weiterschauen“ entfernen" — im Browser das × an der Karte.
    private func ausWeiterschauen(_ row: HomeRow) -> (@MainActor (Item) -> Void)? {
        guard row.key == "resume" else { return nil }
        return { item in Task { await ausblenden(item) } }
    }

    private func load() async {
        error = nil
        // Alle Reihen so, wie der Server sie schickt — keine fest
        // verdrahteten Schlüssel. Neue Reihen erscheinen ohne neue App.
        // Startseite und Filmreihen gleichzeitig. Die Reihe „Filmreihen"
        // braucht nur zwölf Reihen mit mindestens zwei Filmen (?limit=12) —
        // die Seite „Filmreihen" zeigt alle.
        let client = session.client
        async let filmreihen = try? client.collections(limit: Self.reihenAnzahl)
        do {
            rows = Startseite.aufbereitet(try await client.home().rows)
            // Der Vorschlag bleibt, solange er passt — auch über Neuladen
            // hinweg, bis die App neu startet (Session.startVorschlag).
            vorschlag = Startseite.vorschlag(rows, bisher: session.startVorschlag)
            if let vorschlag { session.startVorschlag = vorschlag.item.id }
        }
        catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        reihen = await filmreihen ?? []
        loading = false
        bildschirmzeit = await BildschirmzeitAbschnitt.laden(session)
        // Den Zähler der Neuigkeiten nebenbei auffrischen, wie im Browser —
        // sonst bliebe der Punkt bis zur nächsten Anmeldung alt.
        await session.refreshMe()
    }

    /// Einen Titel aus „Weiterschauen" nehmen. Bei einer Folge geht die
    /// Kennung der Folge an den Server; er nimmt die ganze Serie heraus.
    /// Stand und Haken bleiben.
    private func ausblenden(_ item: Item) async {
        do {
            try await session.client.weiterschauenAusblenden(item.id)
        } catch {
            if APIClient.istAbbruch(error) { return }
            hinweis = WeiterHinweis(text: Session.text(error), rueckgaengig: nil)
            return
        }
        let name = item.kind == "episode" ? (item.seriesTitle ?? item.title) : item.title
        hinweis = WeiterHinweis(
            text: String(localized: "„\(name)“ aus „Weiterschauen“ entfernt", bundle: .bobcine, locale: .bobcine),
            rueckgaengig: item.id)
        // Das grosse Bild oben kann genau diesen Titel zeigen: neu laden.
        await load()
    }

    private func zurueckholen(_ id: String) async {
        hinweis = nil
        do {
            try await session.client.weiterschauenAusblenden(id, ausblenden: false)
        } catch {
            if APIClient.istAbbruch(error) { return }
            hinweis = WeiterHinweis(text: Session.text(error), rueckgaengig: nil)
            return
        }
        await load()
    }
}

/// Was nach dem Ausblenden unten steht: der Text und, wenn es geklappt
/// hat, die Kennung zum Zurückholen.
struct WeiterHinweis: Identifiable {
    let id = UUID()
    let text: String
    let rueckgaengig: String?
}

/// Die Leiste unten mit dem Hinweis und „Rückgängig".
struct WeiterHinweisLeiste: View {
    let hinweis: WeiterHinweis
    let zurueck: (String) -> Void

    var body: some View {
        HStack(spacing: 14) {
            Text(hinweis.text)
                .font(.subheadline)
                .lineLimit(2)
            if let id = hinweis.rueckgaengig {
                Button("Rückgängig") { zurueck(id) }
                    .font(.subheadline.weight(.semibold))
                    .buttonStyle(.plain)
                    .foregroundStyle(Theme.label)
            }
        }
        .padding(.horizontal, 18).padding(.vertical, 12)
        .background(.regularMaterial, in: Capsule())
        .shadow(color: .black.opacity(0.25), radius: 12, y: 4)
        .accessibilityElement(children: .combine)
    }
}

/// Das grosse Bild oben. Mit `quelle` ist es der Vorschlag
/// (Startseite.vorschlag): darüber klein die Reihe, aus der er kommt, der
/// Schriftzug des Titels, wenn es einen gibt, und die Knöpfe „Ansehen" und
/// „Mehr Infos" — wie im Browser. Ohne `quelle` wie bisher der erste Titel
/// der ersten Reihe, als Ganzes ein Link zur Titelseite. Auf dem Mac
/// läuft nach einer Sekunde Zeiger darüber stumm ein Schnipsel aus dem
/// Film, wie im Browser; auf iPhone und iPad nicht — dort wäre es Akku
/// und Datenvolumen für nichts.
struct HeroBanner: View {
    @Environment(Session.self) private var session
    @Environment(\.abspielen) private var abspielen
    let item: Item
    var quelle: String? = nil
    @State private var url: URL?
    @State private var logo: URL?
    @State private var vorschau: URL?
    @State private var zeigerDrauf = false
    @Environment(\.dynamicTypeSize) private var schrift

    /// Die grössten Schriften der Bedienungshilfen: Über dem Bild (am
    /// iPhone gut 200 Punkte hoch) hätten Titel und Knöpfe keinen Platz —
    /// „Ansehen" stand als „Anse…" da. Dann steht alles unter dem Bild,
    /// die Knöpfe untereinander.
    private var gross: Bool { schrift.isAccessibilitySize }

    var body: some View {
        Group {
            if let quelle {
                if gross {
                    VStack(alignment: .leading, spacing: 0) {
                        NavigationLink { DetailView(itemId: item.id) } label: { bild }
                            .buttonStyle(.plain)
                        vorschlagInhalt(quelle)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color.black)
                    }
                } else {
                    mitKnoepfen(quelle)
                }
            } else {
                ganzAlsLink
            }
        }
        .titelMenue(item)
        #if os(macOS)
        .onHover { zeigerDrauf = $0 }
        .task(id: zeigerDrauf) {
            guard zeigerDrauf else { vorschau = nil; return }
            try? await Task.sleep(for: .seconds(1))
            if Task.isCancelled { return }
            vorschau = await session.client.vorschauURL(itemId: item.id)
        }
        #endif
        // Je Titel: der Vorschlag kann nach dem Neuladen ein anderer sein.
        .task(id: item.id) {
            vorschau = nil
            url = await session.client.artworkURL(for: item, wide: true, breite: Bildbreite.kopf)
            if quelle != nil {
                logo = await session.client.logoURL(for: item)
            } else {
                logo = nil
            }
        }
    }

    private var bild: some View {
        Artwork(url: url, title: "", corner: 0)
            .aspectRatio(16.0 / 9.0, contentMode: .fill)
            .frame(maxWidth: .infinity)
            .frame(maxHeight: 420)
            .overlay { if let vorschau { StummeVorschau(url: vorschau) } }
            .clipped()
            .scrim()
    }

    /// Wie bisher: das ganze Bild führt zur Titelseite.
    private var ganzAlsLink: some View {
        // Bei einer Folge die Serie — wie im Browser.
        NavigationLink { DetailView(itemId: Weiterschauen.titelseite(item)) } label: {
            if gross {
                VStack(alignment: .leading, spacing: 0) {
                    bild
                    linkInhalt
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.black)
                }
            } else {
                bild.overlay(alignment: .bottomLeading) { linkInhalt }
            }
        }
        .buttonStyle(.plain)
    }

    private var linkInhalt: some View {
        VStack(alignment: .leading, spacing: 8) {
            titelText
            angaben
            ansehenLabel.padding(.top, 6)
        }
        // Über dem Bild ist es immer dunkel — auch wenn die App hell
        // eingestellt ist (und darunter steht es auf Schwarz). Darum fest weiss.
        .foregroundStyle(.white)
        .padding(gross ? 20 : 24)
    }

    /// Der Vorschlag: das Bild führt zur Titelseite, darüber zwei Knöpfe.
    /// Die Schrift lässt Tipps zum Bild durch.
    private func mitKnoepfen(_ quelle: String) -> some View {
        NavigationLink { DetailView(itemId: item.id) } label: { bild }
            .buttonStyle(.plain)
            .overlay(alignment: .bottomLeading) { vorschlagInhalt(quelle) }
    }

    /// Reihe, Titel, Angaben und die zwei Knöpfe des Vorschlags — über dem
    /// Bild oder, bei den grössten Schriften, darunter.
    private func vorschlagInhalt(_ quelle: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            VStack(alignment: .leading, spacing: 8) {
                Text(quelle)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.white.opacity(0.85))
                if let logo {
                    TitelLogo(url: logo, titel: item.title, maxBreite: 360, maxHoehe: 110) { titelText }
                } else {
                    titelText
                }
                angaben
            }
            .allowsHitTesting(false)
            knoepfeLayout {
                if let abspielen {
                    Button { abspielen(Abspielstart(item: item)) } label: { ansehenLabel }
                        .buttonStyle(.plain)
                }
                NavigationLink { DetailView(itemId: item.id) } label: {
                    Text("Mehr Infos")
                        .font(.subheadline.weight(.semibold))
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.horizontal, 18).padding(.vertical, 9)
                        .background(Capsule().fill(.white.opacity(0.22)))
                }
                .buttonStyle(.plain)
            }
            .padding(.top, 6)
        }
        .foregroundStyle(.white)
        .padding(gross ? 20 : 24)
    }

    /// Die Knöpfe nebeneinander — bei den grössten Schriften untereinander.
    private var knoepfeLayout: AnyLayout {
        gross ? AnyLayout(VStackLayout(alignment: .leading, spacing: 10))
              : AnyLayout(HStackLayout(spacing: 12))
    }

    private var titelText: some View {
        Text(Weiterschauen.oben(item))
            .font(.largeTitle.weight(.bold))
            .lineLimit(gross ? 4 : 2)
            .minimumScaleFactor(0.7)
            .fixedSize(horizontal: false, vertical: gross)
    }

    @ViewBuilder
    private var angaben: some View {
        Text(heroZeile)
            .font(.subheadline).foregroundStyle(.white.opacity(0.72))
            .fixedSize(horizontal: false, vertical: true)
        // Die Inhaltsangabe nur bei gewöhnlichen Schriften: Bei den
        // grössten wäre sie zwei Zeilen mit drei Wörtern.
        if !gross, let overview = item.overview, !overview.isEmpty {
            Text(overview)
                .font(.callout).foregroundStyle(.white.opacity(0.72))
                .lineLimit(2).frame(maxWidth: 520, alignment: .leading)
        }
    }

    private var ansehenLabel: some View {
        Label("Ansehen", systemImage: "play.fill")
            .font(.subheadline.weight(.semibold))
            // Nie „Anse…": lieber umbrechen (oder darunter, siehe gross).
            .fixedSize(horizontal: !gross, vertical: true)
            .foregroundStyle(.black)
            .padding(.horizontal, 18).padding(.vertical, 9)
            .background(Capsule().fill(.white))
    }

    /// „2019 · 1 Std. 58 Min. · Drama · Mystery · ★ 7,8" — wie im Browser;
    /// bei einer Folge „S1 F6 · Folgentitel".
    private var heroZeile: String {
        if item.kind == "episode" { return Weiterschauen.folgenName(item) }
        var teile = [item.subtitleLine]
        if let note = Wertungen.kurz(item) { teile.append(note) }
        return teile.filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

/// Eine waagerechte Reihe. `hier` hebt einen Titel hervor — auf der
/// Titelseite eines Films den Film selbst in seiner Reihe.
struct Rail: View {
    let title: String
    let items: [Item]
    var wide = false
    var hier: String? = nil
    /// Nur in „Weiterschauen": nimmt einen Titel aus der Reihe.
    var ausWeiterschauen: (@MainActor (Item) -> Void)? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title).font(.title3.weight(.semibold)).padding(.horizontal, 20)
            RailInhalt(items: items, wide: wide, hier: hier, ausWeiterschauen: ausWeiterschauen)
        }
    }
}

/// Die Karten einer Reihe, ohne Überschrift — für Reihen, deren
/// Überschrift selbst ein Link ist.
struct RailInhalt: View {
    let items: [Item]
    var wide = false
    var hier: String? = nil
    /// Nur in „Weiterschauen": nimmt einen Titel aus der Reihe — im
    /// Kontextmenü der Karte (langer Druck, am Mac Rechtsklick).
    var ausWeiterschauen: (@MainActor (Item) -> Void)? = nil

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(alignment: .top, spacing: Theme.railSpacing) {
                ForEach(items) { item in
                    karte(item)
                }
            }
            .padding(.horizontal, 20)
        }
    }

    /// Weite Reihen („Weiterschauen") zeigen Poster, die abspielen — wie im
    /// Browser (weiterKarte). Alle anderen Karten führen zur Titelseite.
    @ViewBuilder
    private func karte(_ item: Item) -> some View {
        if wide {
            WeiterKarte(item: item, entfernen: entfernen(item))
        } else {
            NavigationLink { DetailView(itemId: item.id) } label: {
                PosterCard(item: item, hier: item.id == hier)
            }
            .buttonStyle(.plain)
            .titelMenue(item, ausWeiterschauen: entfernen(item))
        }
    }

    /// Der Menüeintrag „Aus „Weiterschauen“ entfernen" für eine Karte —
    /// nur in dieser Reihe. (Als eigene Funktion: Inline als Bedingung
    /// im Closure kam der Swift-Compiler damit nicht zurecht.)
    private func entfernen(_ item: Item) -> (@MainActor () -> Void)? {
        guard let ausWeiterschauen else { return nil }
        return { ausWeiterschauen(item) }
    }
}

/// Eine Karte in „Weiterschauen": das Poster des Films bzw. bei einer
/// Folge das der Serie, darunter Serie und „S1 F6 · Folgentitel · Weiter
/// bei 12:34" (`Weiterschauen`). Ein Tipp spielt an der gemerkten Stelle
/// weiter — dafür ist die Reihe da; zur Titelseite geht es über das
/// Info-Symbol oben rechts. Ein langer Druck bietet „Aus „Weiterschauen“
/// entfernen" an (im Browser das ×).
struct WeiterKarte: View {
    @Environment(Session.self) private var session
    @Environment(\.abspielen) private var abspielen
    let item: Item
    var entfernen: (@MainActor () -> Void)? = nil
    /// Breit, mit dem Standbild der Folge — für Folgen in der Suche, wo man
    /// die Folge sucht, nicht die Serie (wie im Browser: wideCard).
    var breit = false
    @State private var url: URL?

    private var oben: String { Weiterschauen.oben(item) }
    private var unten: String { Weiterschauen.unten(item) }
    private var breite: CGFloat { breit ? Theme.wideWidth : Theme.posterWidth }
    private var hoehe: CGFloat { breit ? Theme.wideWidth * 9 / 16 : Theme.posterWidth / Theme.posterRatio }

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            bild
                .overlay(alignment: .topTrailing) { infoKnopf }
            Text(oben).font(.subheadline).lineLimit(2, reservesSpace: true)
            Text(unten).font(.caption).foregroundStyle(Theme.label2).lineLimit(2)
        }
        .frame(width: breite, alignment: .leading)
        .titelMenue(item, ausWeiterschauen: entfernen)
        .task(id: item.id) {
            if breit {
                url = await session.client.artworkURL(for: item, wide: true, breite: Bildbreite.breiteKarte)
            } else if let pfad = Weiterschauen.serienPoster(item) {
                url = await session.client.pfadBildURL(pfad, breite: Bildbreite.karte)
            } else {
                url = await session.client.artworkURL(for: item, breite: Bildbreite.karte)
            }
        }
    }

    /// Das Poster spielt ab. Ohne Player (sollte nicht vorkommen) führt es
    /// zur Titelseite.
    @ViewBuilder
    private var bild: some View {
        if let abspielen {
            Button {
                abspielen(Abspielstart(item: item))
            } label: {
                posterInhalt
            }
            .buttonStyle(.plain)
            .accessibilityLabel(Text("\(oben), \(unten) ansehen"))
        } else {
            NavigationLink { DetailView(itemId: Weiterschauen.titelseite(item)) } label: { posterInhalt }
                .buttonStyle(.plain)
        }
    }

    private var posterInhalt: some View {
        Artwork(url: url, title: oben)
            .frame(width: breite, height: hoehe)
            .clipShape(RoundedRectangle(cornerRadius: Theme.corner, style: .continuous))
            .overlay {
                Image(systemName: "play.fill")
                    .font(.title2.weight(.semibold))
                    .foregroundStyle(.white)
                    .frame(width: 52, height: 52)
                    .background(Circle().fill(.black.opacity(0.45)))
            }
            .overlay(alignment: .bottom) {
                if item.percent > 1 && !item.isSeen { ProgressStripe(percent: item.percent) }
            }
            .contentShape(Rectangle())
    }

    private var infoKnopf: some View {
        NavigationLink { DetailView(itemId: Weiterschauen.titelseite(item)) } label: {
            Image(systemName: "info.circle")
                .font(.body.weight(.semibold))
                .foregroundStyle(.white)
                .frame(width: 32, height: 32)
                .background(Circle().fill(.ultraThinMaterial))
                .environment(\.colorScheme, .dark)
                .padding(6)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text("Mehr zu \(oben)"))
    }
}

/// Die Filmreihen als Reihe auf der Startseite. Die Überschrift führt zu
/// allen Reihen.
struct ReihenRail: View {
    let reihen: [Reihe]

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            NavigationLink { CollectionsView() } label: {
                HStack(spacing: 6) {
                    Text("Filmreihen").font(.title3.weight(.semibold))
                    Image(systemName: "chevron.right").font(.subheadline.weight(.bold))
                        .foregroundStyle(Theme.label2)
                }
            }
            .buttonStyle(.plain)
            .padding(.horizontal, 20)
            ScrollView(.horizontal, showsIndicators: false) {
                LazyHStack(alignment: .top, spacing: Theme.railSpacing) {
                    ForEach(reihen) { reihe in
                        NavigationLink {
                            CollectionView(reiheId: reihe.id, name: reihe.name)
                        } label: {
                            CollectionCard(reihe: reihe)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 20)
            }
        }
    }
}

/// Ein Poster mit Haken, Fortschritt und Abzeichen. Auf dem Mac läuft
/// nach einer knappen Sekunde Zeiger darüber eine stumme Vorschau im Bild.
struct PosterCard: View {
    @Environment(Session.self) private var session
    let item: Item
    var wide = false
    /// Der Titel, auf dessen Seite man gerade ist — hervorgehoben.
    var hier = false
    @State private var url: URL?
    @State private var vorschau: URL?
    @State private var zeigerDrauf = false
    @Environment(\.accessibilityReduceMotion) private var wenigBewegung

    /// Wie im Browser und bei den Filmreihen: Unter dem Zeiger hebt sich das
    /// Plakat ein wenig, der Schatten wird tiefer, und das Bild rückt im
    /// Rahmen sanft näher. Der Rahmen selbst wächst nicht.
    private var gehoben: Bool { zeigerDrauf && !wenigBewegung }

    private var width: CGFloat { wide ? Theme.wideWidth : Theme.posterWidth }
    private var height: CGFloat { wide ? Theme.wideWidth * 9 / 16 : Theme.posterWidth / Theme.posterRatio }

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            Artwork(url: url, title: item.title)
                .scaleEffect(gehoben ? 1.06 : 1)
                .brightness(gehoben ? 0.04 : 0)
                .frame(width: width, height: height)
                .clipShape(RoundedRectangle(cornerRadius: Theme.corner, style: .continuous))
                .overlay {
                    if let vorschau {
                        StummeVorschau(url: vorschau)
                            .clipShape(RoundedRectangle(cornerRadius: Theme.corner, style: .continuous))
                    }
                }
                .overlay(alignment: .top) { KartenAbzeichen(item: item) }
                .overlay(alignment: .bottomTrailing) { if item.isSeen { SeenBadge() } }
                .overlay(alignment: .bottom) {
                    // Bei Serien zählt der Balken die gesehenen Folgen.
                    if balken > 1 && !item.isSeen {
                        ProgressStripe(percent: balken)
                    }
                }
                .overlay {
                    if hier {
                        RoundedRectangle(cornerRadius: Theme.corner, style: .continuous)
                            .strokeBorder(Theme.label, lineWidth: 2.5)
                    }
                }
                .shadow(color: .black.opacity(gehoben ? 0.5 : 0), radius: gehoben ? 15 : 0, y: gehoben ? 14 : 0)
                .offset(y: gehoben ? -4 : 0)
                .animation(.easeOut(duration: 0.35), value: gehoben)
                .onHover { zeigerDrauf = $0 }
                #if os(macOS)
                .task(id: zeigerDrauf) {
                    guard zeigerDrauf else { vorschau = nil; return }
                    try? await Task.sleep(for: .milliseconds(900))
                    if Task.isCancelled { return }
                    vorschau = await session.client.vorschauURL(itemId: item.id)
                }
                #endif
            // Zwei Zeilen für den Titel, immer reserviert: „Der Herr der
            // Ringe: Die Gefährten" passt sonst nicht, und die Karten einer
            // Reihe stehen trotzdem auf gleicher Höhe.
            Text(item.title).font(.subheadline).lineLimit(2, reservesSpace: true)
            Text(subtitle).font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
        }
        .frame(width: width, alignment: .leading)
        .accessibilityLabel(zugaenglich)
        .task {
            url = await session.client.artworkURL(for: item, wide: wide,
                                                  breite: wide ? Bildbreite.breiteKarte : Bildbreite.karte)
        }
    }

    private var balken: Double {
        item.kind == "series" ? max(item.percent, item.folgenAnteil) : item.percent
    }

    private var zugaenglich: String {
        if item.isSeen { return String(localized: "\(item.title), gesehen", bundle: .bobcine, locale: .bobcine) }
        if let stand = item.folgenStand { return String(localized: "\(item.title), \(stand) gesehen", bundle: .bobcine, locale: .bobcine) }
        return item.title
    }

    /// „4 von 10 Folgen" bei Serien mit Stand; sonst Jahr und Wertung.
    private var subtitle: String {
        if let stand = item.folgenStand { return stand }
        if let kurz = item.folgenKurz { return kurz }
        var parts: [String] = []
        if let jahr = item.jahresText { parts.append(jahr) }
        if let note = Wertungen.kurz(item) { parts.append(note) }
        return parts.joined(separator: " · ")
    }
}

// MARK: - Mediathek und Merkliste

/// Ein Raster aus Postern — Filme, Serien, Merkliste, Suche, Person.
struct PosterRaster: View {
    let items: [Item]
    /// Wird für jede Karte gerufen, die erscheint — zum Nachladen.
    var erscheint: ((Item) -> Void)? = nil

    private var columns: [GridItem] {
        [GridItem(.adaptive(minimum: Theme.posterWidth, maximum: 220), spacing: 18)]
    }

    var body: some View {
        LazyVGrid(columns: columns, spacing: 24) {
            ForEach(items) { item in
                NavigationLink { DetailView(itemId: item.id) } label: { PosterCard(item: item) }
                    .buttonStyle(.plain)
                    .titelMenue(item)
                    .onAppear { erscheint?(item) }
            }
        }
    }
}

/// „Filme" und „Serien": oben die Genres des Servers als Knöpfe, darunter
/// das Raster, das beim Herunterscrollen nachlädt — wie im Browser.
///
/// Sortiert wird über das Menü oben rechts, wie in den Apps
/// von Apple; bei A–Z steht über dem Raster die Leiste der Buchstaben.
struct BrowseView: View {
    @Environment(Session.self) private var session
    let kind: String
    let title: String
    /// Ein Genre, das schon gewählt sein soll — aus der Suche.
    var startGenre: String? = nil

    @State private var raster: Raster?

    var body: some View {
        ScrollView {
            if let raster {
                VStack(alignment: .leading, spacing: 14) {
                    if raster.geladen {
                        Text(raster.zeile)
                            .font(.subheadline).foregroundStyle(Theme.label2)
                            .padding(.horizontal, 20)
                    }
                    if !raster.genres.isEmpty {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 8) {
                                Chip(label: String(localized: "Alle", bundle: .bobcine, locale: .bobcine), selected: raster.genre == nil) {
                                    Task { await raster.laden(genre: nil) }
                                }
                                ForEach(raster.genres, id: \.self) { g in
                                    Chip(label: g, selected: raster.genre == g) {
                                        Task { await raster.laden(genre: g) }
                                    }
                                }
                            }
                            .padding(.horizontal, 20)
                        }
                    }
                    if raster.zeigtBuchstaben {
                        BuchstabenLeiste(raster: raster)
                    }
                    PosterRaster(items: raster.items) { item in
                        Task { await raster.erscheint(item) }
                    }
                    .padding(.horizontal, 20)
                    .padding(.top, 6)
                    if raster.weiter {
                        ProgressView().frame(maxWidth: .infinity).padding(.vertical, 24)
                    }
                }
                .padding(.bottom, 40)
            }
        }
        .overlay {
            if let raster, raster.items.isEmpty {
                Loading(loading: !raster.geladen, error: raster.error, empty: raster.geladen,
                        retry: { await raster.neu() })
            }
        }
        .navigationTitle(title)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                if let raster { sortierMenue(raster) }
            }
        }
        .task {
            guard raster == nil else { return }
            let neu = Raster(client: session.client, kind: kind, genre: startGenre,
                             gemerkt: session.me?.prefs[Sortierung.prefSchluessel(kind: kind)],
                             speicher: .standard,
                             merken: { schluessel, wert in
                                 Task { await session.prefsSetzen([schluessel: wert]) }
                             })
            raster = neu
            await neu.laden(genre: startGenre)
        }
        .refreshable { await raster?.neu() }
    }

    /// Die Sortierungen als Auswahl mit Haken, darunter die Richtung —
    /// wie „Sortieren nach" in den Apps von Apple. Bei „Zufällig" steht
    /// dort „Neu mischen".
    private func sortierMenue(_ raster: Raster) -> some View {
        Menu {
            Picker("Sortieren", selection: Binding(
                get: { raster.sortierung },
                set: { neu in Task { await raster.sortieren(neu) } })) {
                ForEach(Sortierung.faelle(kind: kind)) { art in
                    Label(art.name(kind: kind), systemImage: art.symbol).tag(art)
                }
            }
            .pickerStyle(.inline)
            Section {
                if raster.sortierung == .zufall {
                    Button {
                        Task { await raster.richtungUmkehren() }
                    } label: {
                        Label("Neu mischen", systemImage: "shuffle")
                    }
                } else {
                    Picker("Richtung", selection: Binding(
                        get: { raster.absteigend },
                        set: { neu in if neu != raster.absteigend { Task { await raster.richtungUmkehren() } } })) {
                        Label(richtungName(absteigend: false), systemImage: "arrow.up").tag(false)
                        Label(richtungName(absteigend: true), systemImage: "arrow.down").tag(true)
                    }
                    .pickerStyle(.inline)
                }
            }
        } label: {
            Label("Sortieren", systemImage: "arrow.up.arrow.down")
        }
        .accessibilityLabel("Sortieren: \(raster.sortierung.name(kind: kind)), \(richtungName(absteigend: raster.absteigend))")
    }
}

/// „Alle # A B C … Z" — springt zu den Titeln mit diesem Anfang. Ein
/// Buchstabe ohne Titel bleibt grau und lässt sich nicht tippen. Waagerecht
/// zum Wischen statt eines Index am Rand: auf dem iPhone läge der sonst
/// genau dort, wo der Daumen das Raster scrollt.
struct BuchstabenLeiste: View {
    let raster: Raster

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 2) {
                knopf(nil, text: String(localized: "Alle", bundle: .bobcine, locale: .bobcine))
                ForEach(raster.buchstabenReihe, id: \.self) { b in
                    knopf(b, text: b)
                }
            }
            .padding(.horizontal, 20)
        }
    }

    private func knopf(_ buchstabe: String?, text: String) -> some View {
        let gewaehlt = raster.buchstabe == buchstabe
        let anzahl = buchstabe.map { raster.anzahl($0) } ?? raster.gesamt
        let leer = buchstabe != nil && anzahl == 0
        return Button {
            Task { await raster.springe(zu: buchstabe) }
        } label: {
            Text(text)
                .font(.footnote.weight(gewaehlt ? .bold : .medium))
                .foregroundStyle(gewaehlt ? Theme.background : (leer ? Theme.label3 : Theme.label))
                .frame(minWidth: 26, minHeight: 28)
                .padding(.horizontal, buchstabe == nil ? 8 : 0)
                .background(Capsule().fill(gewaehlt ? Theme.label : .clear))
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .disabled(leer)
        .accessibilityLabel(buchstabe.map { Buchstaben.vorlesen($0, anzahl: anzahl) } ?? String(localized: "Alle Buchstaben", bundle: .bobcine, locale: .bobcine))
        .accessibilityAddTraits(gewaehlt ? .isSelected : [])
    }
}

struct WatchlistView: View {
    @Environment(Session.self) private var session
    /// „merkliste" oder „gesehen" — wie die Reiter im Browser.
    @State private var liste = "merkliste"
    @State private var items: [Item] = []
    @State private var loading = true
    /// Ein Fehler ist nicht „noch nichts gemerkt" — er bekommt seine
    /// eigene Anzeige mit „Nochmal versuchen".
    @State private var error: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Picker("Liste", selection: $liste) {
                    Text("Merkliste").tag("merkliste")
                    Text("Gesehen").tag("gesehen")
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(maxWidth: 320)
                if !items.isEmpty {
                    Text(liste == "gesehen"
                         ? "Fertig geschaut, zuletzt Beendetes zuerst · nur du siehst das"
                         : "Nur du siehst diese Liste")
                        .font(.subheadline).foregroundStyle(Theme.label2)
                }
                PosterRaster(items: items)
            }
            .padding(20)
        }
        .overlay {
            if let error, items.isEmpty {
                Loading(loading: false, error: error, retry: load)
            } else if !loading && items.isEmpty {
                if liste == "gesehen" {
                    ContentUnavailableView("Noch nichts zu Ende geschaut",
                        systemImage: "checkmark.circle",
                        description: Text("Filme landen hier, wenn du sie fertig geschaut hast, Serien nach der letzten Folge."))
                } else {
                    ContentUnavailableView("Noch nichts gemerkt",
                        systemImage: "bookmark",
                        description: Text("Auf einer Titelseite legst du etwas hierher. Nur du siehst diese Liste."))
                }
            } else if loading {
                ProgressView().controlSize(.large)
            }
        }
        .navigationTitle(liste == "gesehen" ? String(localized: "Gesehen", bundle: .bobcine, locale: .bobcine)
                                                : String(localized: "Merkliste", bundle: .bobcine, locale: .bobcine))
        .task(id: liste) { await load() }
        .refreshable { await load() }
        // Gemerkt oder gesehen auf einer Titelseite: sofort hier.
        .onChange(of: session.standAenderung) { Task { await load() } }
    }

    /// Der Server liefert nur die eigene Liste — auch die Titel, die weit
    /// hinten in der Mediathek stehen.
    private func load() async {
        let gewollt = liste
        loading = true
        do {
            let seite = gewollt == "gesehen"
                ? try await session.client.gesehen()
                : try await session.client.merkliste()
            guard gewollt == liste else { return }
            items = seite.items
            error = nil
        } catch {
            guard gewollt == liste, !APIClient.istAbbruch(error) else { return }
            items = []
            self.error = Session.text(error)
        }
        loading = false
    }
}

/// Die Favoriten: was einem richtig gut gefallen hat, getrennt
/// nach Filmen und Serien — wie im Browser (app.js: viewFavorites). Nur
/// dieses Profil sieht sie.
struct FavoritenView: View {
    @Environment(Session.self) private var session
    @State private var art = "movie"
    @State private var items: [Item] = []
    @State private var loading = true
    @State private var geladen = false
    @State private var error: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Picker("Art", selection: $art) {
                    Text("Filme").tag("movie")
                    Text("Serien").tag("series")
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(maxWidth: 320)
                Text("Was dir besonders gefallen hat · nur du siehst das")
                    .font(.subheadline).foregroundStyle(Theme.label2)
                PosterRaster(items: items)
            }
            .padding(20)
        }
        .overlay {
            // Nur über einer leeren Seite — sonst lag die Meldung mitten
            // über den Postern.
            if let error, items.isEmpty {
                Loading(loading: false, error: error, retry: load)
            } else if loading && items.isEmpty {
                ProgressView().controlSize(.large)
            } else if items.isEmpty {
                ContentUnavailableView(art == "movie" ? "Noch keine Filme mit Herz" : "Noch keine Serien mit Herz",
                    systemImage: "heart",
                    description: Text("Auf einer Titelseite setzt du eins. Nur du siehst deine Favoriten."))
            }
        }
        .navigationTitle(String(localized: "Favoriten", bundle: .bobcine, locale: .bobcine))
        .task(id: art) { await load() }
        // Zurück von einer Titelseite: dort kann ein Herz dazugekommen
        // oder weggefallen sein.
        .onAppear { if geladen { Task { await load() } } }
        .refreshable { await load() }
        .onChange(of: session.standAenderung) { Task { await load() } }
    }

    private func load() async {
        let gewollt = art
        error = nil
        do {
            let seite = try await session.client.favoriten(kind: gewollt)
            // Inzwischen auf die andere Art gewechselt: diese Antwort nicht.
            guard gewollt == art else { return }
            items = seite.items
        } catch {
            guard gewollt == art, !APIClient.istAbbruch(error) else { return }
            self.error = Session.text(error)
        }
        loading = false
        geladen = true
    }
}

// MARK: - Kleinteile

struct Chip: View {
    let label: String
    let selected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(label)
                .font(.subheadline.weight(selected ? .semibold : .regular))
                .foregroundStyle(selected ? Theme.label : Theme.label2)
                .padding(.horizontal, 14).padding(.vertical, 7)
                .background(Capsule().fill(selected ? Theme.fill : .clear))
                .overlay(Capsule().strokeBorder(selected ? Color.clear : Theme.hairline, lineWidth: 1))
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

/// Lädt, Fehler oder nichts gefunden — an einer Stelle statt in jeder Ansicht.
struct Loading: View {
    let loading: Bool
    var error: String?
    var empty = false
    var retry: (() async -> Void)?

    var body: some View {
        if let error {
            ContentUnavailableView {
                Label("Das hat nicht geklappt", systemImage: "exclamationmark.triangle")
            } description: {
                Text(error)
            } actions: {
                if let retry {
                    Button("Nochmal versuchen") { Task { await retry() } }
                        .buttonStyle(QuietButtonStyle())
                }
            }
        } else if loading {
            ProgressView().controlSize(.large)
        } else if empty {
            ContentUnavailableView("Hier ist noch nichts", systemImage: "film.stack")
        }
    }
}
