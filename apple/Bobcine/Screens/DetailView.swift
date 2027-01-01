// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// Die Titelseite: Bild, Beschreibung, abspielen, merken, bewerten.
/// Bei Serien darunter Staffeln und Folgen, bei Filmen einer Reihe die
/// übrigen Filme daraus — dieselben Teile wie im Browser (app.js:
/// viewDetail), angeordnet, wie es auf dem Gerät üblich ist.
struct DetailView: View {
    @Environment(Session.self) private var session
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var breite
    #endif
    @Environment(\.dynamicTypeSize) private var schrift
    @Environment(\.colorScheme) private var schema
    let itemId: String

    @State private var detail: ItemDetail?
    @State private var staffeln: [Item] = []
    @State private var staffel: String?
    @State private var episodes: [Item] = []
    @State private var loading = true
    @State private var error: String?
    @State private var backdrop: URL?
    /// Der Schriftzug des Titels (logo.png aus der Sammlung oder von TMDb) —
    /// statt des Titels in Schrift, wie im Browser.
    @State private var logo: URL?
    /// Bei Serien: die Folge, die „Weiterschauen" spielt (GET …/weiterschauen).
    @State private var weiterFolge: Item?
    @State private var start: Abspielstart?
    @State private var showLists = false
    /// Ob dieses Gerät die Datei direkt abspielt — für die Technik-Zeile.
    @State private var plan: PlaybackPlan?
    /// Was beim Merken, Gesehen-Markieren oder Bewerten schiefging — als
    /// Meldung, statt es zu verschlucken.
    @State private var aktionsFehler: String?
    /// Ob der Server „gesehen" für ganze Staffeln kennt. Antwortet er mit
    /// 404, verschwindet der Staffelknopf still. (Ein Server ganz ohne
    /// diese Runde liest `?staffel=` nicht und setzt den Haken nur an der
    /// Serie selbst — das lässt sich von hier aus nicht erkennen.)
    @State private var staffelGesehenGeht = true
    /// Wünsche nach fehlenden Staffeln (StaffelLuecken.swift).
    @State private var staffelWuensche = StaffelWuensche()
    /// Nach dem Haken an einer späten Folge: auch die davor? (wie im Browser)
    @State private var vorherFrage: Item?
    /// OpenSubtitles ist eingerichtet und dieses Profil darf holen.
    @State private var untertitelGeht = false
    @State private var untertitelSuche = false
    /// Dieses Profil darf nicht herunterladen — einmal für alle Folgen gefragt.
    @State private var ladenGesperrt = false
    /// Der grosse Titel ist unter die Navigationsleiste gescrollt. Erst dann
    /// steht er klein in der Leiste — vorher stünde er zweimal da.
    @State private var leiste = LeistenStand()
    #if os(macOS)
    /// Verwaltung am Titel: „Anderen Titel zuweisen" offen, und was zuletzt
    /// geschah („wird neu geholt …", „zugewiesen").
    @State private var zuweisen = false
    @State private var verwaltungsMeldung: String?
    @State private var holtNeu = false
    /// Metadaten von Hand bearbeiten, zu einer Sammlung hinzufügen.
    @State private var bearbeiten = false
    @State private var zuSammlung = false
    #endif

    private var item: Item? { detail?.item }

    /// Die Staffel-Leiste mit den fehlenden Staffeln dazwischen (ausgegraut).
    private var eintraege: [StaffelEintrag] {
        StaffelLuecken.eintraege(detail?.seasons ?? [], fehlend: detail?.fehlendeStaffeln ?? [])
    }

    var body: some View {
        ScrollView {
            if let item, let detail {
                VStack(alignment: .leading, spacing: 0) {
                    header(item, detail)
                    details(item, detail)
                    // Die Reihe steht ganz unten und in voller Breite: sie
                    // führt weg von diesem Titel, nicht tiefer hinein. Die
                    // Überschrift öffnet die ganze Reihe; der Film selbst
                    // ist darin hervorgehoben.
                    if let reihe = detail.collection, !reihe.items.isEmpty {
                        VStack(alignment: .leading, spacing: 12) {
                            NavigationLink {
                                CollectionView(reiheId: reihe.id, name: reihe.name)
                            } label: {
                                HStack(alignment: .firstTextBaseline, spacing: 8) {
                                    Text(reihe.name).font(.title3.weight(.semibold))
                                    Image(systemName: "chevron.right").font(.subheadline.weight(.bold))
                                        .foregroundStyle(Theme.label2)
                                    // „Teil 2 von 5", wenn der Server es weiss — sonst
                                    // wie viele Filme die Reihe hat.
                                    Text(detail.reiheTeil?.text ?? reihe.anzahlText)
                                        .font(.subheadline).foregroundStyle(Theme.label2)
                                }
                            }
                            .buttonStyle(.plain)
                            .padding(.horizontal, Theme.seitenRand)
                            RailInhalt(items: reihe.items, hier: item.id)
                        }
                        .padding(.bottom, 32)
                    }
                    // Ähnliche Titel: dieselbe Reihe, geteilte Besetzung,
                    // gleiche Genres — der Server wählt, nur aus dem, was
                    // dieses Profil sehen darf.
                    if let aehnlich = detail.similar, !aehnlich.isEmpty {
                        Rail(title: String(localized: "Ähnliche Titel", bundle: .bobcine, locale: .bobcine), items: aehnlich)
                            .padding(.bottom, 32)
                    }
                }
                .background { scrollMelder }
                .coordinateSpace(name: Self.inhalt)
            }
        }
        .coordinateSpace(name: Self.raum)
        .background(Theme.background)
        .overlay { Loading(loading: loading, error: error, retry: load) }
        .ignoresSafeArea(edges: .top)
        .modifier(LeistenTitel(titel: item?.title ?? "", stand: leiste))
        .task { await load() }
        .modifier(Umschaltgefuehl(item: item))
        // Eine gewünschte Staffel war inzwischen doch da: neu laden.
        .onChange(of: staffelWuensche.schonDa) { _, ja in
            guard ja else { return }
            staffelWuensche.schonDa = false
            Task { await load() }
        }
        .playerZeigen(item: $start) { s in
            PlayerAuftrag(item: s.item, vonVorn: s.vonVorn, datei: s.datei)
        }
        // Zurück aus dem Player: Stand, Haken und „Weiter bei" auffrischen.
        #if os(macOS)
        // Am Mac läuft der Player in einem eigenen Fenster; es meldet sich,
        // wenn es zugeht.
        .onReceive(NotificationCenter.default.publisher(for: .bobcinePlayerZu)) { _ in
            // Den Stand der übrigen Ansichten frischt LibraryShell auf.
            Task { await load() }
        }
        #else
        .onChange(of: start == nil) { _, zu in
            if zu {
                Task { await load() }
                session.standGeaendert()
            }
        }
        #endif
        .alert("Das hat nicht geklappt", isPresented: Binding(
            get: { aktionsFehler != nil }, set: { if !$0 { aktionsFehler = nil } })) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(aktionsFehler ?? "")
        }
        .confirmationDialog("Auch alle Folgen davor als gesehen markieren?", isPresented: Binding(
            get: { vorherFrage != nil }, set: { if !$0 { vorherFrage = nil } }),
            titleVisibility: .visible, presenting: vorherFrage) { folge in
            Button("Ja, alle davor") { Task { await bisHier(folge) } }
            Button("Nein", role: .cancel) {}
        }
        .sheet(isPresented: $showLists) {
            AddToPlaylistSheet(itemId: itemId, title: item?.title ?? "")
                .environment(session)
        }
        .sheet(isPresented: $untertitelSuche) {
            UntertitelSucheView(itemId: itemId, fileId: detail?.playable?.id, titel: item?.title ?? "") { _ in
                Task { await load() }
            }
            .environment(session)
        }
        .task { untertitelGeht = await UntertitelHolen.verfuegbar(session) }
        #if os(macOS)
        .sheet(isPresented: $bearbeiten) {
            MetadatenBearbeitenView(itemId: itemId) { await load() }
                .environment(session)
        }
        .sheet(isPresented: $zuSammlung) {
            ZuSammlungView(itemId: itemId, titel: item?.title ?? "")
                .environment(session)
        }
        #endif
    }

    // MARK: - Kopf

    /// Der Kopf: das breite Bild als Grund, darauf Titel, Angaben, die
    /// Technik-Zeile und die Knöpfe. Die Höhe richtet sich nach dem Inhalt
    /// — auf dem iPhone brechen die Knöpfe um, dann wächst das Bild mit.
    private func header(_ item: Item, _ detail: ItemDetail) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Group {
                if let logo {
                    TitelLogo(url: logo, titel: item.title, maxBreite: 340, maxHoehe: 120,
                              titelBeimWarten: true) { titelText(item) }
                } else {
                    titelText(item)
                }
            }
            .background { titelMelder }
            if let original = item.originalTitle, original != item.title, !original.isEmpty {
                Text(original).font(.subheadline).foregroundStyle(.white.opacity(0.72))
            }
            // Die Tagline aus der NFO, kursiv unter dem Titel.
            if let tagline = detail.nfo?.taglineText {
                Text(tagline).font(.subheadline).italic().foregroundStyle(.white.opacity(0.85))
            }
            // Die Wertungen eigens über der Eckdatenzeile, gut sichtbar — wie
            // im Browser. Vorher standen sie klein in der grauen Zeile.
            WertungsReihe(wertungen: detail.wertungen)
                .padding(.top, 2)
            Text(metaLine(item)).font(.subheadline).foregroundStyle(.white.opacity(0.72))
            // „Teil 2 von 5 · The Dark Knight Collection" — leise, wie im Browser.
            if let teil = detail.reiheTeil?.text, let reihe = detail.collection {
                Text(verbatim: "\(teil) · \(reihe.name)")
                    .font(.subheadline).foregroundStyle(.white.opacity(0.72))
            }
            // Ob dieses Gerät direkt abspielt, steht leise unter „Technische
            // Angaben" — als Abzeichen oben wirkte „Wird umgewandelt" wie ein
            // Mangel (wie im Browser).
            TechnikZeile(abzeichen: Technik.zeile(item: item, file: detail.playable, plan: nil,
                                                        fassungen: Fassungen.liste(detail.files),
                                                        ausgeschrieben: true))
                .padding(.top, 2)
            actions(item, detail)
        }
        // Über dem Bild immer hell auf dunkel, auch in „Hell".
        .foregroundStyle(.white)
        // 20 wie die Reihen darunter („Ähnliche Titel") — mit 22 standen die
        // Überschriften der Seite zwei Punkte daneben.
        .padding(.horizontal, Theme.seitenRand).padding(.vertical, 20)
        .padding(.top, 150)
        .padding(.bottom, Auslauf.platz(schema))
        .frame(maxWidth: .infinity, minHeight: 400, alignment: .bottomLeading)
        .background {
            Artwork(url: backdrop, title: "", corner: 0)
                .overlay { kopfSchleier }
                .untenAuslauf()
                .obenSchleier()
        }
        .clipped()
    }

    /// Der Schleier über dem Bild im Kopf. Titel und Angaben stehen über
    /// fast die ganze Höhe — darum bleibt er bis oben dunkel genug, dass
    /// weisse Schrift auch auf einem hellen Bild lesbar ist. Vorher war er
    /// in der Mitte fast durchsichtig: Auf hellem Grund verschwanden Jahr
    /// und Genre.
    private var kopfSchleier: some View {
        LinearGradient(stops: [
            .init(color: .black.opacity(0.92), location: 0),
            .init(color: .black.opacity(0.72), location: 0.45),
            .init(color: .black.opacity(0.5), location: 0.8),
            .init(color: .black.opacity(0.4), location: 1),
        ], startPoint: .bottom, endPoint: .top)
        .allowsHitTesting(false)
    }

    private static let raum = "titelseite" // sprache: fest

    /// Ab hier ist der grosse Titel verschwunden: Die Seite läuft unter die
    /// Leiste, am Mac unter die Titelleiste.
    private static let leistenKante: CGFloat = {
        #if os(macOS)
        return 52
        #else
        return 72
        #endif
    }()

    /// So weit darf das Bild rücken, bevor die Leiste ihren Grund bekommt.
    /// Danach stünden Titel und Knöpfe durchscheinend unter „Zurück".
    private static let klarBis: CGFloat = 40

    private static let inhalt = "titelseite-inhalt" // sprache: fest

    /// Merkt, wo im Inhalt der grosse Titel endet.
    private var titelMelder: some View {
        GeometryReader { geo in
            Color.clear
                .onChange(of: geo.frame(in: .named(Self.inhalt)).maxY, initial: true) { _, unten in
                    if abs(unten - leiste.titelUnten) > 0.5 { leiste.titelUnten = unten }
                }
        }
        .accessibilityHidden(true)
    }

    /// Meldet, sobald der grosse Titel oben aus dem Bild ist (seine
    /// Unterkante über der Navigationsleiste) — nur dieses Ja oder Nein,
    /// nicht jeden Punkt beim Scrollen. Hinter dem ganzen Inhalt, nicht am
    /// Titel selbst: Was aus dem Bild gescrollt ist, meldete iOS 26 nicht
    /// mehr, und der Titel in der Leiste blieb aus.
    private var scrollMelder: some View {
        GeometryReader { geo in
            Color.clear
                .onChange(of: leiste.titelUnten > 0
                          && geo.frame(in: .named(Self.raum)).minY + leiste.titelUnten < Self.leistenKante,
                          initial: true) { _, weg in
                    guard weg != leiste.sichtbar else { return }
                    withAnimation(.easeInOut(duration: 0.2)) { leiste.sichtbar = weg }
                }
                .onChange(of: geo.frame(in: .named(Self.raum)).minY < -Self.klarBis, initial: true) { _, weg in
                    guard weg != leiste.gescrollt else { return }
                    withAnimation(.easeInOut(duration: 0.2)) { leiste.gescrollt = weg }
                }
        }
        .accessibilityHidden(true)
    }

    /// Der Titel in Schrift — lange Titel etwas kleiner, höchstens drei Zeilen.
    private func titelText(_ item: Item) -> some View {
        Text(item.title)
            .font(item.title.count > 32 ? .title.weight(.bold) : .largeTitle.weight(.bold))
            .lineLimit(3)
            .minimumScaleFactor(0.8)
            .accessibilityAddTraits(.isHeader)
    }

    private func metaLine(_ item: Item) -> String {
        var parts: [String] = []
        if let jahr = item.jahresText { parts.append(jahr) }
        // Die Freigabe steht vorn bei den Abzeichen (Technik.zeile), wie im Browser.
        if let ms = item.runtimeMs, ms > 0 { parts.append(Item.duration(ms: ms)) }
        if let genres = item.genres, !genres.isEmpty { parts.append(genres.joined(separator: " · ")) }
        return parts.joined(separator: " · ")
    }

    /// Die Knöpfe im Kopf. Auf dem iPhone ist die Zeile schmal — dann
    /// bricht sie um, statt Knöpfe abzuschneiden.
    @ViewBuilder
    private func actions(_ item: Item, _ detail: ItemDetail) -> some View {
        // Mehrere Fassungen desselben Films (MKV in 1080p und AVI in 400p,
        // oder eine deutsche und eine englische Datei): „Ansehen" startet
        // gleich die Standard-Fassung, eine andere wählt man im Player
        // (Zahnrad) — gefragt wird vorher nicht mehr. Der kleine Hinweis
        // sagt, ob es Sprachen, Qualitäten oder Fassungen sind. Teile eines
        // Films (a/b/c) sind keine Fassungen; die laufen nacheinander.
        let hinweis = Fassungen.hinweis(Fassungen.liste(detail.files))
        FlussLayout(abstand: 10) {
            if detail.playable != nil {
                // Der Hinweis („2 Sprachen") leiser im Knopf, wie im
                // Browser — er sagt, was im Player zur Wahl steht.
                Button {
                    start = Abspielstart(item: item)
                } label: {
                    Label {
                        HStack(spacing: 5) {
                            Text(Titelseite.abspielen(item))
                            if let hinweis {
                                Text(hinweis).fontWeight(.medium).opacity(0.6)
                            }
                        }
                        .lineLimit(1)
                    } icon: {
                        Image(systemName: "play.fill")
                    }
                }
                .buttonStyle(KopfHauptknopf())
            }
            if detail.playable != nil, Titelseite.kannVonVorn(item) {
                Button {
                    start = Abspielstart(item: item, vonVorn: true)
                } label: {
                    Label("Von vorn", systemImage: "backward.end")
                }
                .buttonStyle(KopfKnopf())
            }
            // Eine Serie hat selbst keine Datei: ihre erste offene Folge.
            if item.kind == "series", !staffeln.isEmpty {
                Button {
                    start = Abspielstart(item: item)
                } label: {
                    Label(Titelseite.serienKnopf(item, weiter: weiterFolge), systemImage: "play.fill")
                }
                .buttonStyle(KopfHauptknopf())
            }
        }
        .padding(.top, 6)
        // Daneben runde Symbole mit kurzer Beschriftung — wie in der TV-App
        // von Apple und im Browser. Vorher standen sechs gleich grosse
        // Kapseln da, am iPhone auf drei Zeilen. Dort teilen sie sich die
        // Breite: Sonst rutschte der letzte — „Laden" — allein auf eine
        // zweite Zeile.
        symbolReihe {
            Button {
                Task { await toggleList(item) }
            } label: {
                Label(item.isOnList ? "Gemerkt" : "Merken",
                      systemImage: item.isOnList ? "bookmark.fill" : "bookmark")
            }
            .buttonStyle(RundKnopf(an: item.isOnList))
            .accessibilityLabel(item.isOnList ? "Aus der Merkliste" : "Merken")

            // Das Herz gleich neben „Merken": gemerkt ist, was man noch
            // sehen will, ein Favorit, was einem gefallen hat.
            if item.kind == "movie" || item.kind == "series" {
                Button {
                    Task { await toggleFavorit(item) }
                } label: {
                    Label("Favorit", systemImage: item.isFavorite ? "heart.fill" : "heart")
                }
                .buttonStyle(RundKnopf(an: item.isFavorite, farbe: item.isFavorite ? Theme.herz : nil))
                .accessibilityLabel(item.isFavorite ? "Aus den Favoriten" : "Zu den Favoriten")
                .accessibilityAddTraits(item.isFavorite ? .isSelected : [])
            }

            Button {
                Task { await toggleSeen(item) }
            } label: {
                Label("Gesehen", systemImage: item.isSeen ? "checkmark.circle.fill" : "checkmark")
            }
            .buttonStyle(RundKnopf(an: item.isSeen))
            .accessibilityLabel(gesehenText(item))
            .accessibilityAddTraits(item.isSeen ? .isSelected : [])

            // Listen nehmen nur Filme und Serien auf, keine einzelnen Folgen.
            if item.kind == "movie" || item.kind == "series" {
                Button {
                    showLists = true
                } label: {
                    Label("Zur Liste", systemImage: "text.badge.plus")
                }
                .buttonStyle(RundKnopf())
            }

            // Untertitel von OpenSubtitles — für alle, wenn eingerichtet
            // (wie im Browser: detailUntertitel).
            if untertitelGeht, item.kind == "movie" || item.kind == "episode", detail.playable != nil {
                Button {
                    untertitelSuche = true
                } label: {
                    Label("Untertitel", systemImage: "captions.bubble")
                }
                .buttonStyle(RundKnopf())
                .accessibilityLabel("Untertitel suchen")
            }

            // Mitnehmen. Der Knopf ist immer da; darf das Profil nicht
            // laden, sagt er warum (DownloadsView.swift).
            if item.kind == "movie" || item.kind == "episode" {
                DownloadKnopf(item: item, gesperrtMelden: { ladenGesperrt = $0 })
            }
        }
        .padding(.top, 6)
        // Der blasse Knopf allein sagt nicht, warum — wie auf Android steht
        // der Grund gleich darunter.
        if ladenGesperrt, item.kind == "movie" || item.kind == "episode" {
            Text("Für dieses Profil sind Downloads nicht freigegeben.")
                .font(.footnote)
                .foregroundStyle(.white.opacity(0.72))
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    /// Am iPhone hochkant gleich breit nebeneinander, sonst fliessend — auch
    /// bei sehr grosser Schrift, die sonst zusammengedrückt würde. Mit so
    /// viel Abstand, dass sich die Beschriftungen nicht berühren (an iPad
    /// und Mac standen „Gesehen" und „Zur Liste" fast aneinander).
    private var symbolReihe: AnyLayout {
        #if os(iOS)
        if breite == .compact, !schrift.isAccessibilitySize { return AnyLayout(GleichBreit()) }
        #endif
        return AnyLayout(FlussLayout(abstand: 14))
    }

    // MARK: - Rumpf

    @ViewBuilder
    private func details(_ item: Item, _ detail: ItemDetail) -> some View {
        VStack(alignment: .leading, spacing: 26) {
            #if os(macOS)
            if session.verwaltungHier, item.kind == "movie" || item.kind == "series" || item.kind == "episode" {
                verwaltung(item)
            }
            #endif
            if let overview = item.overview, !overview.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Text(overview).font(.body).lineSpacing(3).frame(maxWidth: 680, alignment: .leading)
                    // Wie im Browser: ein maschinell übersetzter Text sagt es.
                    if detail.beschreibungMaschinell {
                        Text("maschinell übersetzt").font(.caption).foregroundStyle(Theme.label2)
                    }
                }
            }

            // Regie, Drehbuch, Studio, Land, Schlagworte aus der NFO.
            if let zeilen = detail.nfo?.zeilen, !zeilen.isEmpty {
                NfoAngabenListe(zeilen: zeilen)
            }

            if let cast = detail.cast, !cast.isEmpty {
                BesetzungsReihe(itemId: item.id, leute: cast)
            }

            if !eintraege.isEmpty {
                staffelTeil
            }

            RatingBar(item: item, imHaushalt: session.me?.prefs["shareRatings"] == "1") { wert in
                await rate(item, wert: wert)
            }

            if let shared = detail.sharedRatings, !shared.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    Text("Im Haushalt").font(.headline)
                    ForEach(shared, id: \.name) { entry in
                        HStack(spacing: 10) {
                            // Nur Name und Bild-Art — ein eigenes Bild
                            // bleibt hier beim Buchstaben.
                            ProfilAvatar(name: entry.name, avatar: entry.avatar, size: 26)
                            Text(entry.name)
                            Spacer()
                            Text(verbatim: "★ \(entry.wert)/10")
                                .foregroundStyle(Theme.star)
                        }
                    }
                }
            }

            // Wie im Browser: „Technische Angaben" zum Aufklappen — je Datei
            // Bild, Ton, Untertitel und Datei, wie bei Emby unter „Medieninfo".
            if !detail.files.isEmpty {
                TechnischeAngaben(dateien: detail.files, plan: plan, offen: session.verwaltungHier)
            }

            // Links auf die Seite des Titels (IMDb, TMDb, Trakt) — nur https.
            if !links(detail).isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    Text("Links").font(.headline)
                    HStack(spacing: 16) {
                        ForEach(links(detail), id: \.url) { l in
                            if let adresse = l.adresse {
                                Link(destination: adresse) { Text(verbatim: l.name) }
                                    .tint(Theme.accent)
                            }
                        }
                    }
                }
            }
        }
        .padding(.horizontal, Theme.seitenRand).padding(.vertical, 20)
    }

    /// Staffeln als Reiter, darunter die Folgen der gewählten — wie im
    /// Browser. Offen ist die Staffel der nächsten Folge (load); Specials (Staffel 0 und
    /// Staffeln ohne Nummer) stehen hinten. Ab sieben Staffeln nur die
    /// Zahlen unter „Staffeln", ab sechzehn eine Auswahl (Staffelleiste).
    private var staffelTeil: some View {
        VStack(alignment: .leading, spacing: 12) {
            if eintraege.count > 1 {
                staffelWahl
            } else if let einzige = eintraege.first {
                Text(einzige.name).font(.headline)
            }
            if !episodes.isEmpty { staffelKnoepfe }
            if ladenGesperrt, !episodes.isEmpty {
                Text("Für dieses Profil sind Downloads nicht freigegeben.")
                    .font(.footnote).foregroundStyle(Theme.label2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            // Alles, was fehlt und schon gesendet ist, auf einmal wünschen.
            if let detail {
                FehlendeWuenschenKnopf(serie: detail, wuensche: staffelWuensche)
            }
            if episodes.isEmpty {
                // Eine fehlende Staffel ist gewählt: ihre Info mit „Wünschen".
                if let detail, let fehlt = StaffelLuecken.fehltZu(detail, staffel) {
                    StaffelFehltInfo(staffel: fehlt, serie: detail, wuensche: staffelWuensche)
                } else {
                    Text("In dieser Staffel liegt noch keine Folge.")
                        .font(.callout).foregroundStyle(Theme.label2)
                }
            } else {
                // Fehlende Folgen (nach TMDb) stehen blass an ihrem Platz.
                let nr = staffeln.first(where: { $0.id == staffel })?.seasonNo
                let zeilen = StaffelLuecken.folgenMitLuecken(episodes, staffel: nr, fehlend: detail?.fehlendeFolgen)
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(zeilen) { zeile in
                        switch zeile {
                        case .da(let episode):
                            EpisodeRow(episode: episode,
                                       play: { start = Abspielstart(item: episode) },
                                       gesehen: { Task { await folgeGesehen(episode) } },
                                       ladenGesperrt: ladenGesperrt)
                        case .fehlt(let folge):
                            FehlendeFolgeZeile(folge: folge, staffel: nr ?? 0, serie: detail, wuensche: staffelWuensche)
                        }
                        if zeile.id != zeilen.last?.id {
                            Divider().overlay(Theme.hairline)
                        }
                    }
                }
            }
        }
    }

    /// Für die ganze Staffel: als gesehen markieren, herunterladen.
    private var staffelKnoepfe: some View {
        FlussLayout(abstand: 10) {
            if staffelGesehenGeht, let gewaehlt = staffeln.first(where: { $0.id == staffel }),
               gewaehlt.seasonNo != nil {
                staffelGesehenKnopf(gewaehlt)
            }
            StaffelDownloadKnopf(folgen: episodes, gesperrt: ladenGesperrt)
        }
        // Je Staffel einmal fragen, ob dieses Profil laden darf — an der
        // ersten Folge; die Antwort gilt für alle.
        .task(id: episodes.first?.id) {
            guard let erste = episodes.first,
                  let info = try? await session.client.downloadInfo(itemId: erste.id) else { return }
            ladenGesperrt = !info.erlaubt
        }
    }

    private func staffelGesehenKnopf(_ gewaehlt: Item) -> some View {
        let alleGesehen = episodes.allSatisfy(\.isSeen)
        return Button {
            Task { await staffelGesehen(gewaehlt, gesehen: !alleGesehen) }
        } label: {
            Label(alleGesehen ? "Staffel nicht mehr als gesehen" : "Staffel als gesehen markieren",
                  systemImage: alleGesehen ? "checkmark.circle.fill" : "checkmark.circle")
        }
        .buttonStyle(QuietButtonStyle())
    }

    @ViewBuilder
    private var staffelWahl: some View {
        let art = StaffelLuecken.art(eintraege)
        if art == .auswahl {
            HStack(spacing: 12) {
                Text("Staffeln").font(.headline)
                Picker("Staffel wählen", selection: Binding(
                    get: { staffel ?? "" },
                    set: { id in
                        session.staffelMerken(serie: itemId, staffel: id)
                        Task { await zeigeStaffel(id) }
                    })) {
                    ForEach(eintraege) { st in Text(st.name).tag(st.id) }
                }
                .pickerStyle(.menu)
                .labelsHidden()
                Text(Staffelleiste.anzahl(staffeln)).font(.caption).foregroundStyle(Theme.label2)
            }
        } else {
            VStack(alignment: .leading, spacing: 8) {
                if art == .zahlen {
                    Text("Staffeln").font(.headline)
                }
                ScrollViewReader { leiste in
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(eintraege) { st in
                                // Fehlende Staffeln ausgegraut, wie fehlende Filme einer Reihe.
                                Chip(label: st.knopf(art: art), selected: staffel == st.id) {
                                    session.staffelMerken(serie: itemId, staffel: st.id)
                                    Task { await zeigeStaffel(st.id) }
                                }
                                .opacity(st.fehlt != nil && staffel != st.id ? 0.5 : 1)
                                .id(st.id)
                                .accessibilityLabel(st.name)
                            }
                        }
                        .padding(.horizontal, 1)
                    }
                    // Die gewählte Staffel rückt ins Sichtfeld — auch die
                    // zwölfte bei einer langen Serie.
                    .onAppear { if let staffel { leiste.scrollTo(staffel, anchor: .center) } }
                    .onChange(of: staffel) { _, neu in
                        if let neu { withAnimation { leiste.scrollTo(neu, anchor: .center) } }
                    }
                }
            }
        }
    }

    #if os(macOS)
    // MARK: - Verwaltung

    /// Nur für Besitzer und Mitverwalter, nur am Mac — wie im Browser unter
    /// den Knöpfen: Metadaten neu holen, oder Bobcine sagen, welcher Film es
    /// wirklich ist.
    private func verwaltung(_ item: Item) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 10) {
                Text("Verwaltung:").font(.caption).foregroundStyle(Theme.label2)
                Button("Bearbeiten …") { bearbeiten = true }
                if item.kind == "movie" || item.kind == "series" {
                    Button("Zu Sammlung hinzufügen …") { zuSammlung = true }
                    Button(holtNeu ? "Wird neu geholt …" : "Metadaten neu laden") {
                        Task { await metadatenNeu(item) }
                    }
                    .disabled(holtNeu)
                    Button("Anderen Titel zuweisen") { zuweisen.toggle() }
                }
                if item.matchState == "manual" {
                    Text("von Hand zugewiesen").font(.caption).foregroundStyle(Theme.label2)
                } else if item.matchState == "unmatched" {
                    Text("nicht erkannt — Bobcine war sich nicht sicher")
                        .font(.caption).foregroundStyle(Theme.warn)
                }
            }
            .controlSize(.small)
            if let verwaltungsMeldung {
                Text(verwaltungsMeldung).font(.caption).foregroundStyle(Theme.label2)
            }
            if zuweisen {
                TitelZuweisenPanel(itemId: item.id, suche: item.title,
                                   schliessen: { zuweisen = false },
                                   fertig: {
                                       zuweisen = false
                                       verwaltungsMeldung = "Zugewiesen."
                                       await load()
                                   })
                    .padding(.top, 6)
            }
        }
    }

    private func metadatenNeu(_ item: Item) async {
        holtNeu = true
        defer { holtNeu = false }
        do {
            try await session.verwaltet { try await session.client.adminItemReload(item.id) }
            verwaltungsMeldung = String(localized: "Neu geholt.", bundle: .bobcine, locale: .bobcine)
            await load()
        } catch {
            verwaltungsMeldung = Session.text(error)
        }
    }
    #endif

    private func links(_ detail: ItemDetail) -> [TitelLink] {
        (detail.links ?? []).filter { $0.adresse != nil }
    }

    // MARK: - Laden und Ändern

    private func load() async {
        error = nil
        do {
            let fresh = try await session.client.item(itemId)
            detail = fresh
            backdrop = await session.client.artworkURL(for: fresh.item, wide: true, breite: Bildbreite.kopf)
            logo = await session.client.logoURL(for: fresh.item)
            // Welche Folge „Weiterschauen" startet — für die Beschriftung
            // („Weiter mit S2 F3"), wie im Browser.
            if fresh.item.kind == "series" {
                weiterFolge = try? await session.client.weiterInSerie(itemId)
            }
            if let file = fresh.playable {
                plan = (try? await session.client.plan(fileId: file.id))?.plan
            }
            let geordnet = Titelseite.staffeln(fresh.seasons ?? [])
            staffeln = geordnet
            // Die gewählte Staffel bleibt beim Neuladen stehen. Beim ersten
            // Laden wie im Browser: die zuletzt gewählte dieser Serie, sonst
            // die der nächsten Folge, sonst die erste — nicht immer
            // Staffel 1, wenn man längst in Staffel 4 ist.
            var ziel = geordnet.first { $0.id == staffel }?.id
            // Eine fehlende Staffel bleibt gewählt, solange sie fehlt.
            if ziel == nil, StaffelLuecken.fehltZu(fresh, staffel) != nil { ziel = staffel }
            if ziel == nil, let gemerkt = session.gemerkteStaffel(serie: itemId),
               StaffelLuecken.istFehlend(gemerkt), StaffelLuecken.fehltZu(fresh, gemerkt) != nil {
                ziel = gemerkt
            }
            if ziel == nil, !geordnet.isEmpty {
                let gemerkt = session.gemerkteStaffel(serie: itemId)
                let weiter = gemerkt == nil ? weiterFolge : nil
                ziel = Titelseite.startStaffel(geordnet, weiterParentId: weiter?.parentId, gemerkt: gemerkt)?.id
            }
            if let ziel { await zeigeStaffel(ziel) }
        } catch where APIClient.istAbbruch(error) {
            // Die Seite ist weg (zurück, Profil gewechselt): nichts zu melden.
        } catch {
            if APIClient.istAbbruch(error) { return }
            // Steht die Seite schon da (Neuladen nach dem Player, einem
            // Wunsch …), bleibt sie stehen; der Fehler kommt als Hinweis.
            // Vorher lag „Das hat nicht geklappt" mitten über dem Inhalt.
            if detail == nil { self.error = Session.text(error) } else { aktionsFehler = Session.text(error) }
        }
        loading = false
    }

    private func zeigeStaffel(_ id: String) async {
        staffel = id
        // Eine fehlende Staffel hat beim Server keine Folgen: nur ihre Info.
        if StaffelLuecken.istFehlend(id) { episodes = []; return }
        let folgen = AmStueck.geordnet((try? await session.client.children(of: id)) ?? [])
        if staffel == id { episodes = folgen }
    }

    /// Den Knopf sofort umstellen, wie im Browser — nicht erst, wenn die
    /// ganze Seite neu geladen ist. Schlägt es fehl, lädt `load` den
    /// wahren Stand zurück.
    private func sofort(_ aendern: (inout Item) -> Void) {
        guard var d = detail else { return }
        aendern(&d.item)
        detail = d
    }

    private func toggleList(_ item: Item) async {
        let neu = !item.isOnList
        sofort { $0.onList = neu }
        do {
            if neu { try await session.client.addToWatchlist(item.id) }
            else { try await session.client.removeFromWatchlist(item.id) }
            session.standGeaendert()
        } catch {
            aktionsFehler = Session.text(error)
            await load()
        }
    }

    private func toggleFavorit(_ item: Item) async {
        let neu = !item.isFavorite
        sofort { $0.favorite = neu }
        do {
            if neu { try await session.client.addFavorite(item.id) }
            else { try await session.client.removeFavorite(item.id) }
            session.standGeaendert()
        } catch {
            aktionsFehler = Session.text(error)
            await load()
        }
    }

    /// Bei einer Serie heisst „gesehen": alle Folgen.
    private func gesehenText(_ item: Item) -> LocalizedStringKey {
        if item.kind == "series" {
            return item.isSeen ? "Serie nicht mehr als gesehen" : "Ganze Serie als gesehen markieren"
        }
        return item.isSeen ? "Nicht mehr als gesehen" : "Als gesehen markieren"
    }

    private func toggleSeen(_ item: Item) async {
        let neu = !item.isSeen
        sofort {
            $0.finished = neu
            if neu { $0.resumeMs = 0; $0.progress = 0 }
        }
        if item.kind == "series" {
            episodes = episodes.map { var f = $0; f.finished = neu; return f }
        }
        do {
            if neu { try await session.client.markFinished(item.id) }
            else { try await session.client.clearFinished(item.id) }
            session.standGeaendert()
        } catch {
            aktionsFehler = Session.text(error)
        }
        await load()
    }

    /// Eine ganze Staffel als gesehen markieren — oder den Haken an allen
    /// ihren Folgen wieder wegnehmen.
    private func staffelGesehen(_ staffel: Item, gesehen: Bool) async {
        guard let serie = item, let nr = staffel.seasonNo else { return }
        do {
            if gesehen { try await session.client.markFinished(serie.id, staffel: nr) }
            else { try await session.client.clearFinished(serie.id, staffel: nr) }
        } catch {
            if BobcineError.fehltAufServer(error) {
                staffelGesehenGeht = false
            } else {
                aktionsFehler = Session.text(error)
            }
        }
        await load()
    }

    private func folgeGesehen(_ folge: Item) async {
        let neu = !folge.isSeen
        if let i = episodes.firstIndex(where: { $0.id == folge.id }) {
            episodes[i].finished = neu
            if neu { episodes[i].progress = 0; episodes[i].resumeMs = 0 }
        }
        var davorOffen = false
        do {
            if neu { try await session.client.markFinished(folge.id) }
            else { try await session.client.clearFinished(folge.id) }
            session.standGeaendert()
            if neu { davorOffen = await nochOffenDavor(folge) }
        } catch {
            aktionsFehler = Session.text(error)
        }
        await load()
        // „Bis hier gesehen" ist der häufige Fall, wenn man eine Serie
        // anderswo angefangen hat — einmal nachfragen.
        if davorOffen { vorherFrage = folge }
    }

    /// Liegt vor `folge` noch Ungesehenes — in ihrer Staffel oder in einer
    /// früheren (ohne Specials)?
    private func nochOffenDavor(_ folge: Item) async -> Bool {
        if Titelseite.davorOffen(folge, in: episodes) { return true }
        guard let nr = folge.seasonNo, nr > 1 else { return false }
        for st in staffeln {
            guard let s = st.seasonNo, s > 0, s < nr else { continue }
            let folgen = (try? await session.client.children(of: st.id)) ?? []
            if folgen.contains(where: { !$0.isSeen }) { return true }
        }
        return false
    }

    private func bisHier(_ folge: Item) async {
        do {
            try await session.client.markFinishedBisHier(folge.id)
            session.standGeaendert()
        } catch {
            aktionsFehler = Session.text(error)
        }
        await load()
    }

    private func rate(_ item: Item, wert: Int) async {
        let shares = session.me?.prefs["shareRatings"] == "1"
        sofort { $0.bewertungSetzen(wert) }
        do {
            try await session.client.rate(item.id, rating: wert, shared: shares)
        } catch {
            aktionsFehler = Session.text(error)
            await load()
        }
    }
}

/// Der Hauptknopf über dem Bild: weiss, dunkle Schrift — unabhängig
/// davon, ob die App hell oder dunkel eingestellt ist.
struct KopfHauptknopf: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.callout.weight(.semibold))
            .foregroundStyle(.black)
            .padding(.horizontal, 20)
            .padding(.vertical, 11)
            .background(Capsule().fill(.white))
            .opacity(configuration.isPressed ? 0.8 : 1)
    }
}

/// Die runden Aktionen unter dem Hauptknopf: das Symbol im Glaskreis,
/// darunter ein kurzes Wort — wie in der TV-App von Apple und im Browser
/// (.aktion). `an` füllt den Kreis hell, `farbe` färbt das Symbol (Herz).
struct RundKnopf: ButtonStyle {
    var an = false
    var farbe: Color? = nil

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .labelStyle(AktionLabelStyle(an: an, farbe: farbe))
            .opacity(configuration.isPressed ? 0.7 : 1)
    }
}

/// Wie ein `Label` als runde Aktion aussieht — auch für Menüs (Download).
struct AktionLabelStyle: LabelStyle {
    var an = false
    var farbe: Color? = nil

    func makeBody(configuration: Configuration) -> some View {
        VStack(spacing: 6) {
            configuration.icon
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(symbolFarbe)
                .frame(width: 46, height: 46)
                .background(kreis)
            configuration.title
                .font(.caption.weight(.medium))
                .foregroundStyle(.white.opacity(0.9))
                .lineLimit(1)
                .minimumScaleFactor(0.8)
        }
        .frame(minWidth: 54)
        .contentShape(Rectangle())
    }

    private var symbolFarbe: Color {
        if let farbe { return farbe }
        return an ? .black : .white
    }

    @ViewBuilder
    private var kreis: some View {
        if an && farbe == nil {
            Circle().fill(.white)
        } else {
            Circle().fill(.ultraThinMaterial).environment(\.colorScheme, .dark)
        }
    }
}

/// Die übrigen Knöpfe über dem Bild: Glas, helle Schrift.
struct KopfKnopf: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.subheadline.weight(.medium))
            .foregroundStyle(.white)
            .padding(.horizontal, 16)
            .padding(.vertical, 10)
            .background(Capsule().fill(.ultraThinMaterial))
            .environment(\.colorScheme, .dark)
            .opacity(configuration.isPressed ? 0.7 : 1)
    }
}

// MARK: - Besetzung

/// Die Besetzung als Reihe runder Bilder. Ein Tipp öffnet „alles mit …" —
/// dieselbe Seite wie hinter den Personen in der Suche.
struct BesetzungsReihe: View {
    let itemId: String
    let leute: [Mitwirkender]

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Besetzung").font(.headline)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 14) {
                    ForEach(Array(leute.enumerated()), id: \.offset) { _, person in
                        NavigationLink { PersonView(name: person.name) } label: {
                            VStack(spacing: 6) {
                                MitwirkenderBild(itemId: itemId, person: person, size: 72)
                                Text(person.name)
                                    .font(.caption.weight(.medium))
                                    .lineLimit(1)
                                if let rolle = person.rolle, !rolle.isEmpty {
                                    Text(rolle).font(.caption2).foregroundStyle(Theme.label2).lineLimit(1)
                                }
                            }
                            .frame(width: 88)
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("Alles mit \(person.name)")
                    }
                }
            }
        }
    }
}

/// Das runde Bild einer Person aus der Besetzung, sonst ihr Anfangsbuchstabe.
struct MitwirkenderBild: View {
    @Environment(Session.self) private var session
    let itemId: String
    let person: Mitwirkender
    var size: CGFloat = 72
    @State private var url: URL?

    var body: some View {
        ZStack {
            Circle().fill(Theme.fill)
            Text(person.initial)
                .font(.system(size: size * 0.4, weight: .medium))
                .foregroundStyle(Theme.label2)
            if let url {
                MedienBild(url: url)
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .task(id: person.bild) {
            guard let art = person.bildArt else { url = nil; return }
            url = await session.client.artworkURL(itemId: itemId, kind: art, breite: Bildbreite.stufe(size * 3))
        }
    }
}

// MARK: - Folge

struct EpisodeRow: View {
    @Environment(Session.self) private var session
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var breite
    #endif
    let episode: Item
    let play: () -> Void
    /// Den Haken an dieser Folge setzen oder wegnehmen.
    var gesehen: (() -> Void)? = nil
    var ladenGesperrt = false
    @State private var thumb: URL?

    /// Auf dem iPhone (schmal) ohne eigenen Knopf „Ansehen": Bild und
    /// Text spielen die Folge. Daneben brach „Ansehen" in „Anse/hen" um,
    /// und für Titel und Inhalt blieb kaum Platz.
    private var schmal: Bool {
        #if os(iOS)
        return breite == .compact
        #else
        return false
        #endif
    }

    var body: some View {
        HStack(alignment: .top, spacing: schmal ? 12 : 14) {
            Artwork(url: thumb, title: "", corner: 8)
                .frame(width: schmal ? 112 : 128, height: schmal ? 63 : 72)
                .overlay(alignment: .bottom) {
                    if episode.percent > 1 && !episode.isSeen { ProgressStripe(percent: episode.percent) }
                }
                .overlay {
                    // Ein Tipp aufs Bild spielt die Folge, wie im Browser.
                    Button(action: play) {
                        Image(systemName: "play.fill")
                            .font(.title3.weight(.semibold))
                            .foregroundStyle(.white)
                            .shadow(color: .black.opacity(0.6), radius: 4)
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("\(episode.title) abspielen")
                }
            if schmal {
                Button(action: play) { text.contentShape(Rectangle()) }
                    .buttonStyle(.plain)
                    .accessibilityHint(Text(Titelseite.folge(episode)))
            } else {
                text
                Button(action: play) {
                    Text(Titelseite.folge(episode)).lineLimit(1).fixedSize()
                }
                .buttonStyle(QuietButtonStyle())
            }
            // Am iPhone untereinander: Nebeneinander blieb für Titel und
            // Inhalt kaum Platz.
            let seite = schmal ? AnyLayout(VStackLayout(spacing: 0)) : AnyLayout(HStackLayout(spacing: 0))
            seite {
                DownloadKnopf(item: episode, form: .zeile, gesperrt: ladenGesperrt)
                if let gesehen { hakenKnopf(gesehen) }
            }
            .padding(.trailing, -10)
        }
        .padding(.vertical, 8)
        .task {
            thumb = await session.client.artworkURL(for: episode, wide: true, breite: Bildbreite.stufe(256))
        }
    }

    private func hakenKnopf(_ gesehen: @escaping () -> Void) -> some View {
        Button(action: gesehen) {
            Image(systemName: episode.isSeen ? "checkmark.circle.fill" : "checkmark.circle")
                .font(.title3)
                .foregroundStyle(episode.isSeen ? Theme.label : Theme.label2)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(episode.isSeen ? "Nicht mehr als gesehen" : "Als gesehen markieren")
        .accessibilityLabel(episode.isSeen ? "Folge nicht mehr als gesehen" : "Folge als gesehen markieren")
    }

    private var text: some View {
        VStack(alignment: .leading, spacing: 3) {
            // Gesehen sagt der Haken rechts — hier stand er ein zweites Mal.
            Text(episode.folgenListenName)
                .font(.subheadline.weight(.medium))
                .lineLimit(2)
            // Länge und Ausstrahlung, wie im Browser: „47 Min. · 20.01.2008".
            if !Titelseite.folgenAngaben(episode).isEmpty {
                Text(Titelseite.folgenAngaben(episode)).font(.caption).foregroundStyle(Theme.label3)
            }
            if let overview = episode.overview, !overview.isEmpty {
                Text(overview).font(.caption).foregroundStyle(Theme.label2).lineLimit(schmal ? 3 : 2)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// MARK: - Bewertung

/// Bewertet wird von 1 bis 10 wie bei IMDb: zehn schmale Sterne, darunter
/// „★ 8/10".
struct RatingBar: View {
    let item: Item
    /// Bewertungen im Haushalt zeigen (Ich › Privatsphäre).
    var imHaushalt = false
    let rate: (Int) async -> Void

    private var wert: Int { item.eigeneBewertung }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Deine Bewertung").font(.headline)
            // Zehn Sterne in einer Zeile — wo die nicht passt (sehr grosse
            // Schrift), fünf und fünf. Vorher war die Zeile breiter als der
            // Bildschirm, und die ganze Seite verlor ihren Rand.
            ViewThatFits(in: .horizontal) {
                sterne(1...10)
                VStack(alignment: .leading, spacing: 4) {
                    sterne(1...5)
                    sterne(6...10)
                }
            }
            if wert > 0 {
                HStack(spacing: 8) {
                    Text(verbatim: "★ \(wert)/10")
                        .font(.subheadline)
                        .foregroundStyle(Theme.label2)
                    Button("Löschen") { Task { await rate(0) } }
                        .font(.caption).foregroundStyle(Theme.label2).buttonStyle(.plain)
                }
            } else {
                Text("Noch nicht bewertet").font(.subheadline).foregroundStyle(Theme.label2)
            }
            if imHaushalt {
                Text("Im Haushalt sichtbar, mit deinem Namen – abschalten unter „Ich“ › Privatsphäre.")
                    .font(.caption).foregroundStyle(Theme.label3)
            } else {
                Text("Nur für dich sichtbar.").font(.caption).foregroundStyle(Theme.label3)
            }
        }
    }

    private func sterne(_ bereich: ClosedRange<Int>) -> some View {
        HStack(spacing: 2) {
            ForEach(bereich, id: \.self) { n in
                sternKnopf(n)
            }
        }
    }

    private func sternKnopf(_ n: Int) -> some View {
        let an = wert >= n
        let farbe: Color = an ? Theme.star : Theme.label3
        let bild = an ? "star.fill" : "star"
        return Button {
            Task { await rate(n) }
        } label: {
            Image(systemName: bild)
                .font(.body)
                .foregroundStyle(farbe)
                .frame(minWidth: 28, minHeight: 32)
        }
        .buttonStyle(.plain)
        // Für VoiceOver: was der Knopf setzt, und welcher gilt.
        .accessibilityLabel(Text("\(n) von 10"))
        .accessibilityAddTraits(wert == n ? .isSelected : [])
    }
}

// MARK: - Angaben aus der NFO

/// „Regie  Christopher Nolan" — zwei Spalten, wie im Browser (nfoAngaben).
struct NfoAngabenListe: View {
    let zeilen: [NfoZeile]

    var body: some View {
        Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: 14, verticalSpacing: 4) {
            ForEach(zeilen) { zeile in
                GridRow {
                    Text(zeile.titel).foregroundStyle(Theme.label3)
                    Text(zeile.wert).foregroundStyle(Theme.label2)
                        .frame(maxWidth: 560, alignment: .leading)
                }
            }
        }
        .font(.subheadline)
    }
}

// MARK: - Technische Angaben

/// Je Datei, was drin ist: Bild, Ton, Untertitel, Laufzeit, Bitrate — wie
/// im Browser unter „Technische Angaben" (aufklappbar; für Verwalter offen).
struct TechnischeAngaben: View {
    let dateien: [MediaFile]
    let plan: PlaybackPlan?
    var offen = false
    @State private var auf: Bool?

    private var aufgeklappt: Binding<Bool> {
        Binding(get: { auf ?? offen }, set: { auf = $0 })
    }

    var body: some View {
        DisclosureGroup(isExpanded: aufgeklappt) {
            VStack(alignment: .leading, spacing: 14) {
                ForEach(dateien) { datei in
                    dateiBlock(datei)
                }
            }
            .padding(.top, 10)
        } label: {
            Text("Technische Angaben").font(.headline).foregroundStyle(Theme.label)
        }
        .tint(Theme.label2)
    }

    private func dateiBlock(_ f: MediaFile) -> some View {
        let ton = f.tonspuren.map { Medieninfo.spur($0) }.joined(separator: "\n")
        let ut = (f.tracks ?? []).filter(\.isSubtitle).map { Medieninfo.spur($0) }.joined(separator: "\n")
        let erste = dateien.first { !$0.isMissing }?.id == f.id
        return VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 6) {
                Text(Medieninfo.dateiname(f))
                    .font(.system(.caption, design: .monospaced))
                    .foregroundStyle(Theme.label2)
                    .lineLimit(2)
                    .textSelection(.enabled)
                if f.isMissing {
                    Text("fehlt").font(.caption).foregroundStyle(Theme.warn)
                }
            }
            Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: 12, verticalSpacing: 3) {
                zeile(Text("Bild"), Medieninfo.bild(f))
                zeile(Text("Ton"), ton)
                zeile(Text("Untertitel"), ut)
                if erste, let plan {
                    zeile(Text("Wiedergabe"), plan.direct ? String(localized: "direkt", bundle: .bobcine, locale: .bobcine)
                                                    : String(localized: "wird umgewandelt", bundle: .bobcine, locale: .bobcine))
                }
                zeile(Text("Datei"), Medieninfo.datei(f))
            }
            .font(.caption)
        }
    }

    @ViewBuilder
    private func zeile(_ titel: Text, _ wert: String) -> some View {
        if !wert.isEmpty {
            GridRow {
                titel.foregroundStyle(Theme.label3).frame(width: 82, alignment: .leading)
                Text(wert).foregroundStyle(Theme.label2).frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }
}

/// Ob der grosse Titel aus dem Bild gescrollt ist. Als eigenes Objekt: So
/// baut sich beim Scrollen nur die Leiste neu, nicht die ganze Seite.
@Observable
private final class LeistenStand {
    var sichtbar = false
    /// Das Kopfbild ist ein Stück unter die Leiste gerückt.
    var gescrollt = false
    /// Die Unterkante des grossen Titels, gemessen im Inhalt der Seite.
    var titelUnten: CGFloat = 0
}

/// Der Titel in der Navigationsleiste von iPhone und iPad: erst, wenn der
/// grosse Titel der Seite unter ihr verschwunden ist — vorher stand er
/// zweimal da, klein in der Leiste und gross gleich darunter. Die Seite
/// heisst weiter nach dem Titel (für „Zurück" der nächsten Seite und für
/// VoiceOver). Am Mac ebenso in der Titelleiste des Fensters (ab macOS 15).
private struct LeistenTitel: ViewModifier {
    @Environment(\.colorScheme) private var schema
    let titel: String
    let stand: LeistenStand

    func body(content: Content) -> some View {
        mitTitel(content)
            .leisteUeberBild(klar: !stand.gescrollt)
    }

    @ViewBuilder
    private func mitTitel(_ content: Content) -> some View {
        #if os(macOS)
        // Das Fenster heisst weiter nach dem Titel (Menü „Fenster",
        // VoiceOver); nur gezeigt wird er in der Titelleiste erst später.
        if #available(macOS 15.0, *) {
            content.navigationTitle(titel).toolbar(removing: stand.sichtbar ? nil : .title)
        } else {
            content.navigationTitle(titel)
        }
        #else
        content
            .navigationTitle(titel)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                // Solange der grosse Titel zu sehen ist, hält ein leeres
                // Stück den Platz in der Mitte frei; danach fällt es weg, und
                // das System zeigt den Titel selbst. Nur ein- und ausgeblendet
                // (Deckkraft) blieb der Text in iOS 26 unsichtbar stehen.
                if !stand.sichtbar {
                    ToolbarItem(placement: .principal) {
                        Color.clear.frame(width: 1, height: 1).accessibilityHidden(true)
                    }
                } else if #available(iOS 26.0, *) {
                    // Feste Farbe: Das System färbt den Titel sonst nach dem
                    // Bild, das unter dem Grund der Leiste liegt — in „Hell"
                    // stand er weiss auf hell.
                    ToolbarItem(placement: .principal) {
                        Text(verbatim: titel)
                            .font(.headline)
                            .lineLimit(1)
                            .foregroundStyle(schema == .light ? Color.black : Color.white)
                            .accessibilityAddTraits(.isHeader)
                    }
                }
            }
        #endif
    }
}

/// Ein kurzes Antippen in der Hand, wenn Merkliste, Favorit oder „gesehen"
/// umspringen — nicht beim ersten Laden der Seite. Eigens, damit der
/// Compiler die Titelseite noch in vernünftiger Zeit prüft.
private struct Umschaltgefuehl: ViewModifier {
    let item: Item?

    func body(content: Content) -> some View {
        let liste: Bool? = item?.isOnList
        let favorit: Bool? = item?.isFavorite
        let gesehen: Bool? = item?.isSeen
        return content
            .sensoryFeedback(.selection, trigger: liste, condition: Self.umgeschaltet)
            .sensoryFeedback(.selection, trigger: favorit, condition: Self.umgeschaltet)
            .sensoryFeedback(.success, trigger: gesehen, condition: Self.jetztGesehen)
    }

    /// Umgeschaltet, nicht erst geladen.
    private static func umgeschaltet(_ alt: Bool?, _ neu: Bool?) -> Bool {
        alt != nil && neu != nil
    }

    private static func jetztGesehen(_ alt: Bool?, _ neu: Bool?) -> Bool {
        alt == false && neu == true
    }
}
