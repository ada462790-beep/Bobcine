// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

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

    /// Etwas nach unten gescrollt: Dann liegt die Leiste nicht mehr über dem
    /// grossen Bild, sondern über Karten, und bekommt einen Grund.
    @State private var gescrollt = false

    /// Der Titel für das grosse Bild: der Vorschlag, sonst der erste Titel
    /// der ersten Reihe.
    private var held: Item? { vorschlag?.item ?? rows.first?.items.first }

    var body: some View {
        // Die Masse des ganzen Bildschirms: Das grosse Bild läuft unter die
        // Statusleiste und an beide Ränder; nur Text und Knöpfe halten Abstand.
        GeometryReader { geo in
            seite(Seitenmass(geo))
        }
        .background(Theme.background)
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
        // Solange noch geladen wird, bleibt die Leiste ohne Grund — sonst
        // stand über dem Laderad ein grauer Balken.
        .modifier(Startleiste(ueberBild: (held != nil || rows.isEmpty) && !gescrollt, bild: held != nil,
                              ungelesen: session.me?.ungelesen ?? 0))
        .task { await load() }
        // „Weiterschauen", Haken und Merkliste nach jeder Änderung sofort
        // stimmen lassen — auch wenn die Startseite gerade nicht vorn ist.
        .onChange(of: session.standAenderung) { Task { await load() } }
    }

    private func seite(_ mass: Seitenmass) -> some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 28) {
                if let held {
                    HeroBanner(item: held, mass: mass)
                        .padding(.bottom, mass.flach ? (mass.niedrig ? -18 : -10) : 0)
                }
                if let bz = bildschirmzeit, bz.aktiv, bz.erlaubt != true {
                    Label(bz.hauptzeile, systemImage: "moon")
                        .font(.body)
                        .padding(.horizontal, 16).padding(.vertical, 12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.fill))
                        .padding(mass.rand)
                }
                reihenTeil(flach: mass.flach && held != nil)
            }
            .padding(.bottom, 40)
            .background(alignment: .top) { scrollMelder }
        }
        .coordinateSpace(name: Self.raum)
        .environment(\.seitenrand, mass.rand)
        .environment(\.flachBreite, mass.flachBreite)
        .refreshable { await load() }
        .ignoresSafeArea(edges: held == nil ? [] : Seitenmass.unterlaufen)
    }

    /// Wie im Browser: die erste Reihe des Servers, dann die Filmreihen,
    /// dann der Rest („Für dich" bleibt unter Weiterschauen).
    ///
    /// `flach`: das iPhone quer. Dort ist unter dem grossen Bild nur Platz
    /// für niedrige Karten — die erste Reihe zeigt darum breite Bilder, damit
    /// Bild und Titel ganz über der Leiste unten stehen.
    @ViewBuilder
    private func reihenTeil(flach: Bool) -> some View {
        let vorn = Startseite.vorDenFilmreihen(rows)
        ForEach(rows.prefix(vorn)) { row in
            Rail(title: row.title, items: row.items, wide: row.isWide,
                 flach: flach && row.id == rows.first?.id,
                 ausWeiterschauen: ausWeiterschauen(row))
        }
        if !reihen.isEmpty {
            ReihenRail(reihen: Array(reihen.prefix(12)))
        }
        ForEach(rows.dropFirst(vorn)) { row in
            Rail(title: row.title, items: row.items, wide: row.isWide,
                 ausWeiterschauen: ausWeiterschauen(row))
        }
    }

    private static let raum = "startseite" // sprache: fest

    /// Merkt nur, ob gescrollt ist — nicht, wie weit: Sonst baute sich die
    /// Seite bei jedem Punkt neu auf.
    private var scrollMelder: some View {
        GeometryReader { geo in
            Color.clear
                .onChange(of: geo.frame(in: .named(Self.raum)).minY < -60, initial: true) { _, neu in
                    guard neu != gescrollt else { return }
                    withAnimation(.easeInOut(duration: 0.2)) { gescrollt = neu }
                }
        }
        .accessibilityHidden(true)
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

/// Die Masse der Startseite: der ganze Bildschirm, was davon frei ist (am
/// iPad ohne die Seitenleiste), und der Rand, den Text und Karten halten.
struct Seitenmass: Equatable {
    let breite: CGFloat
    let hoehe: CGFloat
    /// Wie breit Text höchstens sein kann.
    let frei: CGFloat
    /// Abstand vom Bildschirmrand, links und rechts eigens: Quer liegt am
    /// iPhone die Kamera daneben, am iPad links die Seitenleiste darüber.
    let rand: EdgeInsets
    /// Was unten verdeckt ist — am iPhone die Leiste mit den Reitern.
    let unten: CGFloat

    init(_ geo: GeometryProxy) {
        // Am Mac läuft die Seite nicht unter die Seitenleiste: Sie liegt schon
        // daneben. Ihren Rand noch einmal dazuzuzählen, rückte den ganzen
        // Inhalt um die Breite der Seitenleiste nach rechts.
        // Oben dagegen läuft das grosse Bild unter die Titelleiste.
        #if os(macOS)
        let innen = EdgeInsets(top: geo.safeAreaInsets.top, leading: 0, bottom: 0, trailing: 0)
        #else
        let innen = geo.safeAreaInsets
        #endif
        breite = geo.size.width + innen.leading + innen.trailing
        hoehe = geo.size.height + innen.top + innen.bottom
        frei = geo.size.width - 2 * Theme.seitenRand
        rand = EdgeInsets(top: 0, leading: Theme.seitenRand + innen.leading, bottom: 0,
                          trailing: Theme.seitenRand + innen.trailing)
        unten = innen.bottom
    }

    /// Wohin die Seite unter die Leisten läuft — am Mac unter die
    /// durchsichtige Titelleiste, wie im Browser bis an den oberen Rand.
    static var unterlaufen: Edge.Set {
        #if os(macOS)
        return .top
        #else
        return [.top, .horizontal]
        #endif
    }

    var hochkant: Bool { hoehe >= breite }

    /// Das iPhone quer: Der Bildschirm ist nur 375 bis 440 Punkte hoch. Das
    /// grosse Bild wird zum Band, die erste Reihe zeigt flache Karten.
    @MainActor var flach: Bool {
        #if os(iOS)
        return UIDevice.current.userInterfaceIdiom == .phone && !hochkant
        #else
        return false
        #endif
    }

    /// So breit sind die flachen Karten der ersten Reihe (16:9). Am kleinen
    /// iPhone (quer nur 375 Punkte hoch) schmaler — sonst lag die Titelzeile
    /// unter der Leiste.
    var flachBreite: CGFloat { niedrig ? 150 : 176 }
    /// Der Bildschirm ist kaum höher als 375 Punkte — das kleine iPhone quer.
    var niedrig: Bool { hoehe < 385 }

    /// Wie hoch das grosse Bild ist: hochkant am iPhone gut die Hälfte des
    /// Bildschirms. Quer so viel, dass die erste Reihe mit Bild und Titel
    /// ganz über der Leiste unten steht — vorher nahm das Bild zwei Drittel,
    /// und von den Karten schaute nur ein Streifen hervor.
    @MainActor var bildhoehe: CGFloat {
        #if os(iOS)
        if UIDevice.current.userInterfaceIdiom == .phone {
            if hochkant { return (hoehe * 0.58).rounded() }
            // Die Leiste unten: mindestens 60 — die schwebende von iOS 26
            // meldet sich nicht als Rand, verdeckt aber so viel.
            let sichtbar = hoehe - max(unten, 60)
            // Abstand, Überschrift, Bild, Titelzeile der ersten Reihe.
            let reihe = 28 + 34 + flachBreite * 9 / 16 + 5 + 20
            return min(max(niedrig ? 134 : 150, sichtbar - reihe - 4), hoehe * 0.55).rounded()
        }
        return (hochkant ? hoehe * 0.46 : hoehe * 0.58).rounded()
        #else
        return min(max(hoehe * 0.6, 360), 660).rounded()
        #endif
    }
}

/// Die Leiste über der Startseite: links das Zeichen, rechts Chromecast
/// (wenn eingeschaltet), Downloads und Neuigkeiten. Ohne Titel — wo man ist,
/// sagt die Leiste unten. Über dem grossen Bild durchsichtig (lesbar macht
/// sie der Schleier, `obenSchleier`); beim Scrollen kommt ein weicher Grund
/// dazu.
private struct Startleiste: ViewModifier {
    @Environment(\.colorScheme) private var schema
    let ueberBild: Bool
    let bild: Bool
    let ungelesen: Int
    /// Weisse Symbole: in „Dunkel" immer, in „Hell" über dem grossen Bild.
    private var weiss: Bool {
        #if os(iOS)
        return schema == .dark || (ueberBild && bild && telefon)
        #else
        return true
        #endif
    }

    func body(content: Content) -> some View {
        #if os(iOS)
        content
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                zeichenPlatz
                // Statt des Titels: unsichtbar, aber eine Überschrift für VoiceOver.
                ToolbarItem(placement: .principal) {
                    Text("Startseite")
                        .font(.caption2)
                        .foregroundStyle(.clear)
                        .accessibilityAddTraits(.isHeader)
                }
                ToolbarItem(placement: .topBarTrailing) { knoepfe }
            }
            .leisteUeberBild(klar: ueberBild, bild: bild)
        #elseif os(macOS)
        // Ohne Titel und immer ohne Grund: Die Leiste ist hier leer, die Karten
        // laufen beim Scrollen bis an den oberen Rand. Wo man ist, sagt die
        // Seitenleiste. Das Fenster heisst
        // weiter „Startseite" (Menü „Fenster", VoiceOver).
        if #available(macOS 15.0, *) {
            content.toolbar(removing: .title).leisteUeberBild(klar: true, bild: bild)
        } else {
            content.navigationTitle(Text(verbatim: "")).leisteUeberBild(klar: true, bild: bild)
        }
        #else
        content
        #endif
    }

    #if os(iOS)
    private var telefon: Bool { UIDevice.current.userInterfaceIdiom == .phone }

    /// Ohne den Glaskreis, den iOS 26 um alles in der Leiste legt: Das
    /// Zeichen ist kein Knopf.
    @ToolbarContentBuilder
    private var zeichenPlatz: some ToolbarContent {
        #if compiler(>=6.2)
        if #available(iOS 26.0, *) {
            ToolbarItem(placement: .topBarLeading) { zeichen }
                .sharedBackgroundVisibility(.hidden)
        } else {
            ToolbarItem(placement: .topBarLeading) { zeichen }
        }
        #else
        ToolbarItem(placement: .topBarLeading) { zeichen }
        #endif
    }

    /// Das schlichte Spulenzeichen, so gross wie die Symbole rechts und in
    /// ihrer Farbe — ohne Kachel dahinter, wie auf Android und im Browser.
    /// Bündig mit dem Inhalt darunter (Theme.seitenRand): Die Leiste beginnt
    /// bei 16.
    /// Am iPad steht das Zeichen schon in der Seitenleiste.
    @ViewBuilder
    private var zeichen: some View {
        if telefon {
            BobcineZeichen()
                .fill(weiss ? Color.white : Color.black.opacity(0.88), style: FillStyle(eoFill: true))
                .frame(width: 25, height: 25)
                // Fest die Farbe der Seite: In „Hell“ kehrte iOS 26 sie beim
                // Scrollen um — das Zeichen wurde weiss, die Symbole rechts
                // blieben schwarz.
                .padding(.leading, Theme.seitenRand - 16)
                .accessibilityElement()
                .accessibilityLabel(Text(verbatim: "Bobcine"))
        }
    }

    private var knoepfe: some View {
        HStack(spacing: 0) {
            #if canImport(GoogleCast)
            if Chromecast.shared.aktiv {
                CastKnopf(farbe: weiss ? .white : .label)
                    .frame(width: 44, height: 44)
            }
            #endif
            NavigationLink { DownloadsView() } label: { symbol("arrow.down.circle") }
                .accessibilityLabel("Downloads")
            NavigationLink { NeuigkeitenView() } label: {
                symbol("bell").overlay(alignment: .topTrailing) { zaehler }
            }
            .accessibilityLabel(ungelesen > 0 ? "Neuigkeiten, \(ungelesen) ungelesen" : "Neuigkeiten")
        }
        .buttonStyle(.plain)
    }

    private func symbol(_ name: String) -> some View {
        Image(systemName: name)
            .font(.system(size: 21, weight: .medium))
            .foregroundStyle(weiss ? Color.white : Color.black.opacity(0.88))
            .frame(width: 44, height: 44)
            .contentShape(Rectangle())
    }

    @ViewBuilder
    private var zaehler: some View {
        if ungelesen > 0 {
            Text(verbatim: ungelesen > 99 ? "99+" : String(ungelesen))
                .font(.system(size: 11, weight: .bold))
                .monospacedDigit()
                .foregroundStyle(.white)
                .padding(.horizontal, 5)
                .frame(minWidth: 18, minHeight: 18)
                .background(Capsule().fill(Color(red: 0.86, green: 0.15, blue: 0.13)))
                .offset(x: -3, y: 4)
        }
    }
    #endif
}

/// Das grosse Bild oben: der Vorschlag (Startseite.vorschlag) mit Schriftzug
/// oder Titel, einer Zeile Angaben und zwei Knöpfen — wie auf Android. Das Bild läuft bis an die Ränder und unter die Statusleiste.
/// Hochkant steht der Text unten über die ganze Breite, quer links.
///
/// Auf dem Mac läuft nach einer Sekunde Zeiger darüber stumm ein Schnipsel
/// aus dem Film, wie im Browser; auf iPhone und iPad nicht — dort wäre es
/// Akku und Datenvolumen für nichts.
struct HeroBanner: View {
    @Environment(Session.self) private var session
    @Environment(\.abspielen) private var abspielen
    @Environment(\.colorScheme) private var schema
    @Environment(\.dynamicTypeSize) private var schrift
    let item: Item
    let mass: Seitenmass
    @State private var url: URL?
    @State private var logo: URL?
    @State private var vorschau: URL?
    @State private var zeigerDrauf = false

    /// Die grössten Schriften der Bedienungshilfen: Über dem Bild hätten
    /// Titel und Knöpfe keinen Platz. Dann steht alles unter dem Bild, die
    /// Knöpfe untereinander.
    private var gross: Bool { schrift.isAccessibilitySize }

    /// Bei einer Folge die Serie — wie im Browser.
    private var ziel: String { Weiterschauen.titelseite(item) }

    var body: some View {
        Group {
            if gross {
                VStack(alignment: .leading, spacing: 0) {
                    bildLink(hoehe: (mass.bildhoehe * 0.6).rounded())
                    inhalt.background(Color.black).untenAuslauf(auslauf)
                }
            } else {
                bildLink(hoehe: mass.bildhoehe + Auslauf.platz(schema, auslauf))
                    .overlay(alignment: .bottomLeading) { inhalt }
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
            logo = await session.client.logoURL(for: item)
        }
    }

    /// Wie hoch der helle Auslauf unten ist. Am iPhone quer zählt jeder Punkt.
    private var auslauf: CGFloat { mass.flach ? 26 : Auslauf.hoehe }

    // MARK: Bild

    private func bildLink(hoehe: CGFloat) -> some View {
        NavigationLink { DetailView(itemId: ziel) } label: { bild(hoehe: hoehe) }
            .buttonStyle(.plain)
            .accessibilityLabel(Text("Mehr zu \(Weiterschauen.oben(item))"))
    }

    private func bild(hoehe: CGFloat) -> some View {
        Artwork(url: url, title: "", corner: 0)
            .frame(maxWidth: .infinity)
            .frame(height: hoehe)
            .overlay { if let vorschau { StummeVorschau(url: vorschau) } }
            .overlay { verlauf }
            .untenAuslauf(gross ? 0 : auslauf)
            .obenSchleier()
            .clipped()
            .contentShape(Rectangle())
    }

    /// Nach unten wird das Bild dunkel, damit Text und Knöpfe lesbar sind;
    /// in „Hell" läuft es darunter in den Seitengrund aus (`untenAuslauf`).
    private var verlauf: some View {
        let grund: Color = schema == .dark ? Theme.background : .black
        return ZStack {
            LinearGradient(stops: [
                .init(color: grund.opacity(schema == .dark ? 1 : 0.9), location: 0),
                .init(color: grund.opacity(0.82), location: 0.2),
                .init(color: grund.opacity(0.4), location: 0.45),
                .init(color: .clear, location: 0.75),
            ], startPoint: .bottom, endPoint: .top)
            if !mass.hochkant {
                LinearGradient(colors: [grund.opacity(0.75), .clear], startPoint: .leading,
                               endPoint: UnitPoint(x: 0.7, y: 0.5))
            }
        }
        .allowsHitTesting(false)
    }

    // MARK: Text

    private var inhalt: some View {
        Group {
            if band {
                // Text links, die Knöpfe rechts daneben: Untereinander
                // bräuchten sie mehr Höhe, als das Band hat.
                HStack(alignment: .center, spacing: 16) {
                    text
                    Spacer(minLength: 0)
                    knoepfe.fixedSize()
                }
            } else {
                VStack(alignment: .leading, spacing: 0) {
                    text
                    knoepfe.padding(.top, mass.hochkant ? 16 : 12)
                }
                .frame(maxWidth: mass.hochkant || gross ? .infinity : max(300, mass.frei * 0.7), alignment: .leading)
            }
        }
        // Über dem Bild ist es immer dunkel — auch wenn die App hell
        // eingestellt ist. Darum fest weiss.
        .foregroundStyle(.white)
        .padding(mass.rand)
        .padding(.top, gross ? 20 : 0)
        // Am kleinen iPhone quer tiefer: Der Titel lag sonst mit der Oberkante
        // im Schatten der Leiste.
        .padding(.bottom, (mass.hochkant ? 18 : (mass.flach && mass.niedrig ? 4 : 14)) + Auslauf.platz(schema, auslauf))
    }

    /// Das iPhone quer (ausser bei den grössten Schriften): Das Bild ist nur
    /// ein Band über die Breite.
    private var band: Bool { mass.flach && !gross }

    private var text: some View {
        VStack(alignment: .leading, spacing: mass.hochkant ? 8 : 5) {
            titel
            Text(zeile)
                .font(.subheadline).foregroundStyle(.white.opacity(0.85))
                .lineLimit(gross ? nil : 1)
                .fixedSize(horizontal: false, vertical: gross)
        }
        // Tipps auf die Schrift gehen durch zum Bild.
        .allowsHitTesting(false)
    }

    @ViewBuilder
    private var titel: some View {
        if let logo {
            TitelLogo(url: logo, titel: item.title,
                      maxBreite: min(mass.hochkant ? 300 : 280, mass.frei),
                      maxHoehe: band ? 46 : (flach ? 64 : 100), titelBeimWarten: true) { titelText }
        } else {
            titelText
        }
    }

    /// Wenig Höhe (das iPhone quer): kleinere Schrift.
    private var flach: Bool { mass.bildhoehe < 330 }

    private var titelText: some View {
        Text(Weiterschauen.oben(item))
            .font((flach ? Font.title : .largeTitle).weight(.bold))
            .lineLimit(gross ? 4 : (band ? 1 : 2))
            .minimumScaleFactor(0.7)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityAddTraits(.isHeader)
    }

    /// „2019 · 1 Std. 58 Min. · Drama · ★ 7,8" — wie im Browser; bei einer
    /// Folge „S1 F6 · Folgentitel".
    private var zeile: String {
        if item.kind == "episode" { return Weiterschauen.folgenName(item) }
        var teile = [item.subtitleLine]
        if let note = Wertungen.kurz(item) { teile.append(note) }
        return teile.filter { !$0.isEmpty }.joined(separator: " · ")
    }

    // MARK: Knöpfe

    private var knoepfe: some View {
        knoepfeLayout {
            if let abspielen {
                Button { abspielen(Abspielstart(item: item)) } label: {
                    knopf(Label("Ansehen", systemImage: "play.fill"))
                        .foregroundStyle(.black)
                        .background(Capsule().fill(.white))
                }
                .buttonStyle(.plain)
            }
            NavigationLink { DetailView(itemId: ziel) } label: {
                knopf(Text("Mehr Infos"))
                    .background(Capsule().fill(.white.opacity(0.24)))
            }
            .buttonStyle(.plain)
        }
        .frame(maxWidth: 420, alignment: .leading)
    }

    /// Hochkant am Handy füllen die zwei Knöpfe die Breite, sonst sind sie
    /// so breit wie ihr Text.
    private func knopf(_ text: some View) -> some View {
        text
            .font(.callout.weight(.semibold))
            .lineLimit(gross ? nil : 1)
            .minimumScaleFactor(0.85)
            .padding(.horizontal, 20).padding(.vertical, 6)
            .frame(maxWidth: mass.hochkant ? .infinity : nil, minHeight: 46)
            .contentShape(Capsule())
    }

    /// Die Knöpfe nebeneinander — bei den grössten Schriften untereinander.
    private var knoepfeLayout: AnyLayout {
        gross ? AnyLayout(VStackLayout(alignment: .leading, spacing: 10))
              : AnyLayout(HStackLayout(spacing: 10))
    }
}
