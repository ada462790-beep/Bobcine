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

    #if os(iOS)
    @Environment(\.scenePhase) private var phase
    /// Seit wann die App im Hintergrund liegt.
    @State private var hintergrundSeit: Date?
    /// Danach ist die Verwaltung wieder zu — wer das Handy später in die Hand
    /// bekommt, braucht den Code.
    private static var verwaltungZuNach: TimeInterval {
        #if DEBUG
        // Nur im Rundgang des Simulators: nicht drei Minuten warten.
        if let s = ProcessInfo.processInfo.environment["BOBCINE_TEST_SPERRE"].flatMap(Double.init) { return s }
        #endif
        return 3 * 60
    }
    #endif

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

    /// Über den Reitern des iPhones, sonst über dem unteren Rand.
    private var balkenRand: CGFloat {
        #if os(iOS)
        if UIDevice.current.userInterfaceIdiom == .phone { return 64 }
        #endif
        return 20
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
        .overlay(alignment: .bottom) {
            OhneServerBalken().padding(.bottom, balkenRand)
        }
        .animation(.easeOut(duration: 0.25), value: session.ohneServer)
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
        #if os(iOS)
        .onChange(of: phase) { _, neu in
            if neu == .background {
                hintergrundSeit = Date()
            } else if neu == .active {
                if let seit = hintergrundSeit, Date().timeIntervalSince(seit) > Self.verwaltungZuNach {
                    session.adminVergessen()
                }
                hintergrundSeit = nil
            }
        }
        #endif
        #endif
    }

    private func standNachreichen() async {
        #if !os(tvOS)
        guard let me = session.me, let server = session.aktiverServer else { return }
        await Downloads.shared.nachreichen(client: session.client, serverId: server.id,
                                           accountId: me.account.id)
        await session.downloadsPruefen()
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
                    // Mit Bild und Namen, wie im Browser.
                    if let account = session.me?.account {
                        Label {
                            Text(verbatim: account.name).lineLimit(1)
                        } icon: {
                            ProfilAvatar(name: account.name, avatar: account.avatar, accountId: account.id, size: 22)
                        }
                        .tag(Tab.ich)
                    }
                }
            }
            #if os(macOS)
            .id(session.sprache)
            .navigationTitle(String(localized: "Bobcine", bundle: .bobcine, locale: .bobcine))
            .listStyle(.sidebar)
            // Breit genug für „Neuigkeiten" samt Zähler — vorher „Neuigke…".
            .navigationSplitViewColumnWidth(min: 190, ideal: 210)
            #else
            .modifier(SeitenleistenGrund())
            // Das Bobcine-Zeichen, ein Tipp führt zur Startseite.
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button { tab = .home } label: {
                        // Ohne den Namen: iOS 26 gibt dem Platz hier nur
                        // wenige Punkte, vom Wort blieb ein Strich übrig.
                        BobcineZeichen()
                            .fill(Theme.label, style: FillStyle(eoFill: true))
                            .frame(width: 24, height: 24)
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
                #if os(macOS)
                .id(session.sprache)
                // Listen (Neuigkeiten, Wünsche, Verwaltung …) auf demselben
                // Grund wie Startseite und Raster — in „Hell" waren sie weiss.
                .scrollContentBackground(.hidden)
                .background(Theme.background)
                .modifier(TitelleistenGrund())
                #endif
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

#if os(macOS)
/// Die Titelleiste in der Farbe der Seite, wo das System ihr einen eigenen
/// Grund gibt. Ab macOS 26 hat sie keinen: Dort deckte die Farbe das obere
/// Stück der schwebenden Seitenleiste zu.
private struct TitelleistenGrund: ViewModifier {
    func body(content: Content) -> some View {
        if #available(macOS 26.0, *) {
            content
        } else {
            content.toolbarBackground(Theme.background, for: .windowToolbar)
        }
    }
}
#else
/// iPad in „Hell": Die Seitenleiste schwebt über dem grossen Bild der
/// Startseite. Durchscheinend war sie oben grau und darunter weiss, mit
/// einer Kante mitten durch die Liste — darum hier deckend.
private struct SeitenleistenGrund: ViewModifier {
    @Environment(\.colorScheme) private var schema

    func body(content: Content) -> some View {
        if schema == .light {
            content.scrollContentBackground(.hidden)
                .background(Color(white: 0.985), ignoresSafeAreaEdges: .all)
        } else {
            content
        }
    }
}
#endif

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

/// Eine waagerechte Reihe. `hier` hebt einen Titel hervor — auf der
/// Titelseite eines Films den Film selbst in seiner Reihe.
struct Rail: View {
    let title: String
    let items: [Item]
    var wide = false
    var hier: String? = nil
    /// Niedrige Karten mit breitem Bild — die erste Reihe der Startseite am
    /// iPhone quer (Seitenmass.flach).
    var flach = false
    /// Nur in „Weiterschauen": nimmt einen Titel aus der Reihe.
    var ausWeiterschauen: (@MainActor (Item) -> Void)? = nil
    @Environment(\.seitenrand) private var rand

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title).font(.title3.weight(.semibold)).padding(rand)
                .accessibilityAddTraits(.isHeader)
            RailInhalt(items: items, wide: wide, hier: hier, flach: flach, ausWeiterschauen: ausWeiterschauen)
        }
    }
}

/// Die Karten einer Reihe, ohne Überschrift — für Reihen, deren
/// Überschrift selbst ein Link ist.
struct RailInhalt: View {
    let items: [Item]
    var wide = false
    var hier: String? = nil
    /// Niedrige Karten mit breitem Bild (16:9) statt der Poster.
    var flach = false
    /// Nur in „Weiterschauen": nimmt einen Titel aus der Reihe — im
    /// Kontextmenü der Karte (langer Druck, am Mac Rechtsklick).
    var ausWeiterschauen: (@MainActor (Item) -> Void)? = nil
    @Environment(\.seitenrand) private var rand

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(alignment: .top, spacing: Theme.railSpacing) {
                ForEach(items) { item in
                    karte(item)
                }
            }
            .padding(rand)
        }
    }

    /// Weite Reihen („Weiterschauen") zeigen Poster, die abspielen — wie im
    /// Browser (weiterKarte). Alle anderen Karten führen zur Titelseite.
    @ViewBuilder
    private func karte(_ item: Item) -> some View {
        if wide {
            WeiterKarte(item: item, entfernen: entfernen(item), breit: flach, breitBreite: flachBreite,
                        posterBreite: Theme.railWidth)
        } else {
            NavigationLink { DetailView(itemId: item.id) } label: {
                PosterCard(item: item, wide: flach, hier: item.id == hier, posterBreite: Theme.railWidth,
                           inReihe: true, breitBreite: flachBreite)
            }
            .buttonStyle(.plain)
            .titelMenue(item, ausWeiterschauen: entfernen(item))
        }
    }

    @Environment(\.flachBreite) private var schmal
    private var flachBreite: CGFloat { flach ? schmal : Theme.wideWidth }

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
    /// Wie breit die breite Karte ist — am iPhone quer schmaler.
    var breitBreite: CGFloat = Theme.wideWidth
    /// In einer Reihe etwas schmaler als im Raster.
    var posterBreite: CGFloat = Theme.posterWidth
    /// Ganz klein, wie unter „Ich": ohne Info-Symbol, mit kürzerem Text —
    /// zur Titelseite geht es dort über „Alle".
    var klein = false
    /// Abgespielt oder geöffnet — für „Zuletzt gesucht".
    var geoeffnet: (() -> Void)? = nil
    @State private var url: URL?

    private var oben: String { Weiterschauen.oben(item) }
    private var unten: String { Weiterschauen.unten(item) }
    private var breite: CGFloat { breit ? breitBreite : posterBreite }
    private var hoehe: CGFloat { breit ? (breitBreite * 9 / 16).rounded() : posterBreite / Theme.posterRatio }

    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            bild
                .overlay(alignment: .topTrailing) { if !klein { infoKnopf } }
                .padding(.bottom, 5)
            Text(oben).font(.subheadline.weight(.medium)).lineLimit(1)
            unterzeile
        }
        .frame(width: breite, alignment: .leading)
        .titelMenue(item, ausWeiterschauen: entfernen)
        // Auch beim Drehen neu: Quer zeigt die Karte ein anderes Bild.
        .task(id: "\(item.id) \(breit)") {
            if breit {
                url = await session.client.artworkURL(for: item, wide: true, breite: Bildbreite.breiteKarte)
            } else if let pfad = Weiterschauen.serienPoster(item) {
                url = await session.client.pfadBildURL(pfad, breite: Bildbreite.karte)
            } else {
                url = await session.client.artworkURL(for: item, breite: Bildbreite.karte)
            }
        }
    }

    /// Immer eine Zeile, damit die Karten gleich hoch sind. Passt sie nicht
    /// ganz, entfällt der Name der Folge: „S1 F2 · Weiter bei 0:12".
    private var unterzeile: some View {
        ViewThatFits(in: .horizontal) {
            Text(unten).lineLimit(1)
            Text(Weiterschauen.untenKurz(item)).lineLimit(1).minimumScaleFactor(klein ? 0.75 : 0.85)
        }
        .font(.caption)
        .foregroundStyle(Theme.label2)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(unten))
    }

    /// Das Poster spielt ab. Ohne Player (sollte nicht vorkommen) führt es
    /// zur Titelseite.
    @ViewBuilder
    private var bild: some View {
        if let abspielen {
            Button {
                geoeffnet?()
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
        Artwork(url: url, title: oben, titelUnten: true)
            .frame(width: breite, height: hoehe)
            .clipShape(RoundedRectangle(cornerRadius: Theme.corner, style: .continuous))
            .overlay {
                Image(systemName: "play.fill")
                    .font(.title3.weight(.semibold))
                    .foregroundStyle(.white)
                    .frame(width: klein ? 36 : 46, height: klein ? 36 : 46)
                    .background(Circle().fill(.black.opacity(0.45)))
            }
            .overlay(alignment: .bottom) {
                if item.percent > 1 && !item.isSeen { ProgressStripe(percent: item.percent) }
            }
            .contentShape(Rectangle())
    }

    private var infoKnopf: some View {
        NavigationLink {
            DetailView(itemId: Weiterschauen.titelseite(item)).onAppear { geoeffnet?() }
        } label: {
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
    @Environment(\.seitenrand) private var rand

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            NavigationLink { CollectionsView() } label: {
                HStack(spacing: 6) {
                    Text("Filmreihen").font(.title3.weight(.semibold))
                    Image(systemName: "chevron.right").font(.subheadline.weight(.bold))
                        .foregroundStyle(Theme.label2)
                }
                .accessibilityElement(children: .combine)
                .accessibilityAddTraits(.isHeader)
            }
            .buttonStyle(.plain)
            .padding(rand)
            ScrollView(.horizontal, showsIndicators: false) {
                LazyHStack(alignment: .top, spacing: Theme.railSpacing) {
                    ForEach(reihen) { reihe in
                        NavigationLink {
                            CollectionView(reiheId: reihe.id, name: reihe.name)
                        } label: {
                            CollectionCard(reihe: reihe, breite: Theme.railWidth, inReihe: true)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(rand)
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
    /// In einer Reihe etwas schmaler als im Raster, und mit einer Zeile für
    /// den Titel statt zwei.
    var posterBreite: CGFloat = Theme.posterWidth
    var inReihe = false
    /// Ganz klein, wie unter „Ich": ohne die Zeile mit Jahr und Wertung.
    var nurTitel = false
    /// In persönlichen Listen (Merkliste, Favoriten …) kein „Neu".
    var ohneNeu = false
    /// Wie breit die Karte mit breitem Bild ist — am iPhone quer schmaler.
    var breitBreite: CGFloat = Theme.wideWidth
    @State private var url: URL?
    @State private var vorschau: URL?
    @State private var zeigerDrauf = false
    @Environment(\.accessibilityReduceMotion) private var wenigBewegung

    /// Wie im Browser und bei den Filmreihen: Unter dem Zeiger hebt sich das
    /// Plakat ein wenig, der Schatten wird tiefer, und das Bild rückt im
    /// Rahmen sanft näher. Der Rahmen selbst wächst nicht.
    private var gehoben: Bool { zeigerDrauf && !wenigBewegung }

    private var width: CGFloat { wide ? breitBreite : posterBreite }
    private var height: CGFloat { wide ? (breitBreite * 9 / 16).rounded() : posterBreite / Theme.posterRatio }

    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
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
                .overlay(alignment: .top) { if !nurTitel { KartenAbzeichen(item: item, ohneNeu: ohneNeu) } }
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
                .padding(.bottom, 5)
            // Oben bündig und ohne reservierte Zeile: Vorher blieb unter
            // einem kurzen Titel ein Loch, bevor Jahr und Wertung kamen.
            Text(item.title).font(.subheadline.weight(.medium)).lineLimit(inReihe ? 1 : 2)
            if !nurTitel {
                Text(subtitle).font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
            }
        }
        .frame(width: width, alignment: .leading)
        // Ein Element für VoiceOver. Ohne das ersetzte der Text unten jede
        // Zeile der Karte einzeln — vorgelesen wurde der Titel dreimal, Jahr
        // und Wertung gar nicht.
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(zugaenglich)
        // Auch beim Drehen neu: Quer zeigt die Karte ein anderes Bild.
        .task(id: wide) {
            url = await session.client.artworkURL(for: item, wide: wide,
                                                  breite: wide ? Bildbreite.breiteKarte : Bildbreite.karte)
        }
    }

    private var balken: Double {
        item.kind == "series" ? max(item.percent, item.folgenAnteil) : item.percent
    }

    /// „Inception, gesehen, 2010 · ★ 8,8" — Titel, Stand, dann die Zeile
    /// darunter.
    private var zugaenglich: String {
        var teile: [String]
        if item.isSeen {
            teile = [String(localized: "\(item.title), gesehen", bundle: .bobcine, locale: .bobcine)]
        } else if let stand = item.folgenStand {
            return String(localized: "\(item.title), \(stand) gesehen", bundle: .bobcine, locale: .bobcine)
        } else {
            teile = [item.title]
        }
        if !nurTitel, !subtitle.isEmpty { teile.append(subtitle) }
        return teile.joined(separator: ", ")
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
    /// Eine persönliche Liste: dort steht kein „Neu".
    var ohneNeu = false
    /// Wird für jede Karte gerufen, die erscheint — zum Nachladen.
    var erscheint: ((Item) -> Void)? = nil
    /// Eine Titelseite wurde wirklich geöffnet — für „Zuletzt gesucht".
    var geoeffnet: (() -> Void)? = nil

    var body: some View {
        KartenRaster(daten: items) { item, breite in
            NavigationLink {
                DetailView(itemId: item.id).onAppear { geoeffnet?() }
            } label: { PosterCard(item: item, posterBreite: breite, ohneNeu: ohneNeu) }
                .buttonStyle(.plain)
                .titelMenue(item)
                .onAppear { erscheint?(item) }
        }
    }
}

/// Ein Raster aus Karten, links und rechts bündig mit dem Seitenrand: so
/// viele Spalten, wie mit der kleinsten Kartenbreite passen, und die Karten
/// so breit, dass sie die Zeile genau füllen. Die Breite bekommt jede Karte
/// mit.
///
/// Vorher standen die Karten mit fester Breite mittig in breiteren Zellen —
/// das Raster begann am iPad zehn Punkte rechts der Überschrift und der
/// Knöpfe darüber, am iPhone vier.
struct KartenRaster<Daten: RandomAccessCollection, Karte: View>: View where Daten.Element: Identifiable {
    let daten: Daten
    @ViewBuilder let karte: (Daten.Element, CGFloat) -> Karte
    /// Wie breit das Raster ist — 0, solange es noch nicht gemessen ist.
    @State private var breite: CGFloat = 0

    private static var abstand: CGFloat { 18 }

    private var anzahl: Int {
        max(1, Int((breite + Self.abstand) / (Theme.posterWidth + Self.abstand)))
    }

    private var kartenBreite: CGFloat {
        guard breite > 0 else { return Theme.posterWidth }
        return ((breite - CGFloat(anzahl - 1) * Self.abstand) / CGFloat(anzahl)).rounded(.down)
    }

    private var spalten: [GridItem] {
        // Vor dem ersten Messen wie bisher: so viele, wie eben passen.
        guard breite > 0 else {
            return [GridItem(.adaptive(minimum: Theme.posterWidth, maximum: 220), spacing: Self.abstand, alignment: .top)]
        }
        return Array(repeating: GridItem(.fixed(kartenBreite), spacing: Self.abstand, alignment: .top), count: anzahl)
    }

    var body: some View {
        LazyVGrid(columns: spalten, alignment: .leading, spacing: 24) {
            ForEach(daten) { eintrag in
                karte(eintrag, kartenBreite)
            }
        }
        // `minWidth: 0`: Sonst wird das Raster nie schmaler, als seine Karten
        // schon sind — nach dem Drehen oder mit eingeblendeter Seitenleiste
        // stand es links und rechts über den Rand hinaus.
        .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading)
        .background {
            GeometryReader { geo in
                Color.clear
                    .onChange(of: geo.size.width, initial: true) { _, neu in
                        if abs(neu - breite) > 0.5 { breite = neu }
                    }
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
                    if raster.geladen, raster.error == nil || !raster.items.isEmpty {
                        Text(raster.zeile)
                            .font(.subheadline).foregroundStyle(Theme.label2)
                            .padding(.horizontal, Theme.seitenRand)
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
                            .padding(.horizontal, Theme.seitenRand)
                        }
                    }
                    if raster.zeigtBuchstaben {
                        BuchstabenLeiste(raster: raster)
                    }
                    PosterRaster(items: raster.items) { item in
                        Task { await raster.erscheint(item) }
                    }
                    .padding(.horizontal, Theme.seitenRand)
                    .padding(.top, 6)
                    if raster.weiter {
                        if let fehler = raster.mehrFehler {
                            VStack(spacing: 12) {
                                Text(fehler).font(.footnote).foregroundStyle(Theme.label2)
                                    .multilineTextAlignment(.center)
                                Button("Nochmal versuchen") { Task { await raster.mehr() } }
                                    .buttonStyle(QuietButtonStyle())
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.horizontal, Theme.seitenRand).padding(.vertical, 24)
                            .wennWiederDa { await raster.mehr() }
                        } else {
                            ProgressView().frame(maxWidth: .infinity).padding(.vertical, 24)
                        }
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
        // Derselbe Grund wie Startseite und „Ich" — in „Hell" war diese Seite
        // weiss, die anderen hellgrau.
        .background(Theme.background)
        .navigationTitle(title)
        .grosserTitel()
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                if let raster { sortierMenue(raster) }
            }
        }
        .task {
            if let raster {
                // Zu gegangen, bevor etwas kam: jetzt laden.
                if !raster.geladen { await raster.neu() }
                return
            }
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
            .padding(.horizontal, Theme.seitenRand)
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
    @State private var liste: String

    init(start: String = "merkliste") { _liste = State(initialValue: start) }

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
                .frame(maxWidth: 420, alignment: .leading)
                if !items.isEmpty {
                    Text(liste == "gesehen"
                         ? "Fertig geschaut, zuletzt Beendetes zuerst · nur du siehst das"
                         : "Nur du siehst diese Liste")
                        .font(.subheadline).foregroundStyle(Theme.label2)
                }
                PosterRaster(items: items, ohneNeu: true)
            }
            .padding(.horizontal, Theme.seitenRand).padding(.vertical, 20)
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
                LadeRad()
            }
        }
        // Derselbe Grund wie Startseite und „Ich" — in „Hell" war diese Seite
        // weiss, die anderen hellgrau.
        .background(Theme.background)
        .navigationTitle(liste == "gesehen" ? String(localized: "Gesehen", bundle: .bobcine, locale: .bobcine)
                                                : String(localized: "Merkliste", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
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
                .frame(maxWidth: 420, alignment: .leading)
                Text("Was dir besonders gefallen hat · nur du siehst das")
                    .font(.subheadline).foregroundStyle(Theme.label2)
                PosterRaster(items: items, ohneNeu: true)
            }
            .padding(.horizontal, Theme.seitenRand).padding(.vertical, 20)
        }
        .overlay {
            // Nur über einer leeren Seite — sonst lag die Meldung mitten
            // über den Postern.
            if let error, items.isEmpty {
                Loading(loading: false, error: error, retry: load)
            } else if loading && items.isEmpty {
                LadeRad()
            } else if items.isEmpty {
                ContentUnavailableView(art == "movie" ? "Noch keine Filme mit Herz" : "Noch keine Serien mit Herz",
                    systemImage: "heart",
                    description: Text("Auf einer Titelseite setzt du eins. Nur du siehst deine Favoriten."))
            }
        }
        // Derselbe Grund wie Startseite und „Ich" — in „Hell" war diese Seite
        // weiss, die anderen hellgrau.
        .background(Theme.background)
        .navigationTitle(String(localized: "Favoriten", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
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
            .wennWiederDa { await retry?() }
        } else if loading {
            LadeRad()
        } else if empty {
            ContentUnavailableView("Hier ist noch nichts", systemImage: "film.stack")
        }
    }
}
