// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Die Titelseite auf dem Fernseher.
//
// Bisher spielte ein Klick auf eine Karte sofort. Das war schnell, liess
// aber keinen Platz für alles andere: zur Liste legen, merken, als
// gesehen markieren. Jetzt öffnet ein Klick diese Seite; „Abspielen"
// steht als Erstes und hat den Fokus, der schnelle Weg ist also einen
// Klick länger — und der lange Druck auf eine Karte spielt weiterhin
// sofort.
//
// Was hier steht, gehört dem angemeldeten Profil: Fortschritt, Haken,
// Merkliste. Niemand sonst sieht es, auch der Besitzer nicht.

// MARK: - Titelseite

struct TVDetailView: View {
    @Environment(Session.self) private var session
    let itemId: String
    /// Was die Karte schon wusste — damit die Seite nicht leer beginnt.
    var vorschau: Item? = nil

    @State private var detail: ItemDetail?
    @State private var error: String?
    @State private var playing: Abspielstart?
    @State private var nebenFokus: Item?
    /// Ob der Fernseher die Datei direkt abspielt — für die Technik-Zeile.
    @State private var plan: PlaybackPlan?
    /// Staffeln (Specials hinten), die gezeigte und ihre Folgen.
    @State private var staffeln: [Item] = []
    @State private var staffel: String?
    @State private var folgen: [Item] = []
    /// Bei einer Serie die Folge, die „Weiterschauen" startet (der Server
    /// weiss sie): ihre Staffel ist offen, sie steht in der Leiste im Bild,
    /// und wer hinunter in die Folgen geht, landet auf ihr.
    @State private var weiter: Item?
    /// Fokus in den Staffeln und Folgen — für den Startpunkt beim Hineingehen.
    @FocusState private var staffelFokus: String?
    @FocusState private var folgenFokus: String?
    /// Ob der Server „gesehen" für eine Staffel kennt — sonst kein Knopf.
    @State private var staffelGesehenGeht = true
    /// Wünsche nach fehlenden Staffeln (StaffelLuecken.swift).
    @State private var staffelWuensche = StaffelWuensche()
    /// Nach dem Haken an einer späten Folge: auch die davor?
    @State private var vorherFrage: Item?
    /// OpenSubtitles ist eingerichtet und dieses Profil darf holen.
    @State private var untertitelGeht = false
    @State private var untertitelSuche = false
    /// Welcher der Knöpfe oben den Fokus hat — für die Zeile darunter.
    @FocusState private var knopfFokus: Knopf?

    private var item: Item? { detail?.item ?? vorschau }

    /// Die Staffel-Leiste mit den fehlenden Staffeln dazwischen (ausgegraut).
    private var eintraege: [StaffelEintrag] {
        StaffelLuecken.eintraege(detail?.seasons ?? [], fehlend: detail?.fehlendeStaffeln ?? [])
    }

    /// Die Folge, auf der der Fokus beim Hineingehen landet: die nächste,
    /// wenn ihre Staffel offen ist.
    private var naechsteFolge: String? {
        guard let weiter, weiter.parentId == staffel, folgen.contains(where: { $0.id == weiter.id }) else { return nil }
        return weiter.id
    }

    var body: some View {
        ZStack(alignment: .topLeading) {
            TVBackdrop(item: item)

            ScrollView {
                VStack(alignment: .leading, spacing: 40) {
                    if let item {
                        kopf(item)
                        knoepfe(item)

                        if let cast = detail?.cast, !cast.isEmpty {
                            besetzung(item, cast)
                        }

                        if !eintraege.isEmpty {
                            staffelTeil
                        }

                        bewertung(item)

                        // Die Reihe, in der ein Film steht — sie führt weg
                        // von diesem Titel, darum weiter unten. Der Knopf
                        // darüber öffnet die ganze Reihe.
                        if let reihe = detail?.collection, !reihe.items.isEmpty {
                            VStack(alignment: .leading, spacing: 10) {
                                NavigationLink {
                                    TVCollectionView(reiheId: reihe.id, name: reihe.name)
                                } label: {
                                    // „Teil 2 von 5", wenn der Server es weiss.
                                    Label("\(reihe.name) · \(reiheZusatz(reihe))", systemImage: "square.stack")
                                }
                                TVRail(title: String(localized: "Aus dieser Reihe", bundle: .bobcine, locale: .bobcine), items: reihe.items, focused: $nebenFokus,
                                       menu: { film in tvKartenMenue(film, session: session) { playing = $0 } })
                            }
                        }

                        // Ähnliche Titel — der Server wählt, aus dem, was
                        // dieses Profil sehen darf.
                        if let aehnlich = detail?.similar, !aehnlich.isEmpty {
                            TVRail(title: String(localized: "Ähnliche Titel", bundle: .bobcine, locale: .bobcine), items: aehnlich, focused: $nebenFokus,
                                   menu: { titel in tvKartenMenue(titel, session: session) { playing = $0 } })
                        }
                    } else if error == nil {
                        ProgressView().padding(.top, 200)
                    } else if let error {
                        TVFehler(text: error) { await load() }.padding(.top, 200)
                    }
                }
                .padding(.horizontal, 60)
                .padding(.bottom, 60)
            }
        }
        .task { await load() }
        // Eine gewünschte Staffel war inzwischen doch da: neu laden.
        .onChange(of: staffelWuensche.schonDa) { _, ja in
            guard ja else { return }
            staffelWuensche.schonDa = false
            Task { await load() }
        }
        .task { untertitelGeht = await UntertitelHolen.verfuegbar(session) }
        .sheet(isPresented: $untertitelSuche) {
            UntertitelSucheView(itemId: itemId, fileId: detail?.playable?.id, titel: detail?.item.title ?? "") { _ in
                Task { await load() }
            }
            .environment(session)
        }
        .fullScreenCover(item: $playing) { s in
            TVPlayerView(item: s.item, vonVorn: s.vonVorn, datei: s.datei).environment(session)
        }
        .confirmationDialog("Auch alle Folgen davor als gesehen markieren?", isPresented: Binding(
            get: { vorherFrage != nil }, set: { if !$0 { vorherFrage = nil } }),
            titleVisibility: .visible, presenting: vorherFrage) { folge in
            Button("Ja, alle davor") {
                Task { await aendern { try await session.client.markFinishedBisHier(folge.id) } }
            }
            Button("Nein", role: .cancel) {}
        }
        // Zurück aus dem Player: Stand, Haken und „Weiter bei" auffrischen.
        .onChange(of: playing == nil) { _, zu in
            if zu {
                Task { await load() }
                session.standGeaendert()
            }
        }
    }

    // MARK: Kopf

    private func kopf(_ item: Item) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(item.title)
                .font(.system(size: 62, weight: .bold)).lineLimit(2)
                .minimumScaleFactor(0.7)
            if let original = item.originalTitle,
               original != item.title, !original.isEmpty {
                Text(original).font(.title3).foregroundStyle(Theme.label2)
            }
            // Die Wertungen gross und eigens, wie im Browser — vorher klein
            // in der grauen Zeile.
            WertungsReihe(wertungen: detail?.wertungen ?? Wertungen.liste(item), gross: true)
            Text(zeile(item)).font(.title3).foregroundStyle(Theme.label2)
            // 4K, Dolby Vision, 5.1, Sprachen, Untertitel —
            // kleine umrandete Abzeichen wie im Player.
            TechnikZeile(abzeichen: Technik.zeile(item: item, file: detail?.playable, plan: plan,
                                                 fassungen: Fassungen.liste(detail?.files ?? [])),
                         gross: true)
                .padding(.top, 4)
            if let overview = item.overview, !overview.isEmpty {
                Text(overview).font(.body).foregroundStyle(Theme.label2)
                    .lineLimit(6).frame(maxWidth: 1200, alignment: .leading)
                if detail?.beschreibungMaschinell == true {
                    Text("maschinell übersetzt").font(.caption).foregroundStyle(Theme.label3)
                }
            }
            if let error {
                Text(error).foregroundStyle(Theme.bad)
            }
        }
        .padding(.top, 60)
    }

    /// Neben dem Namen der Reihe: der wievielte Teil, sonst die Anzahl Filme.
    private func reiheZusatz(_ reihe: Reihe) -> String {
        detail?.reiheTeil?.text ?? reihe.anzahlText
    }

    /// „2019 · 1 Std. 58 Min. · ab 16 · Drama"
    private func zeile(_ item: Item) -> String { item.subtitleLine }

    /// Abspielen, von vorn, zur Liste, merken, gesehen. Alles in einer
    /// Zeile, damit der Fokus nur nach rechts und links muss.
    ///
    /// Wie in der TV-App von Apple: Abspielen mit Text, der Rest als runde
    /// Symbole — mit Text brachen „Merken" und „Ganze Serie gesehen" auf
    /// drei Meter Abstand in zwei Zeilen um. Was ein Symbol tut, steht
    /// darunter, sobald es den Fokus hat; „2 Sprachen" steht dort, solange
    /// Abspielen ihn hat.
    @ViewBuilder
    private func knoepfe(_ item: Item) -> some View {
        let hinweis = detail.flatMap { Fassungen.hinweis(Fassungen.liste($0.files)) }
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 24) {
                // Eine Serie hat selbst keine Datei — der Player sucht ihre
                // erste offene Folge. Ein Film braucht eine, die da ist.
                if item.kind == "series" {
                    Button {
                        playing = Abspielstart(item: item)
                    } label: {
                        Label(Titelseite.serieAbspielen(item), systemImage: "play.fill")
                            .lineLimit(1).fixedSize()
                    }
                    .focused($knopfFokus, equals: .abspielen)
                } else if let detail, detail.playable != nil {
                    // Mehrere Fassungen (Sprachen, Qualitäten): „Abspielen"
                    // spielt gleich die erste, gewählt wird im Player.
                    Button {
                        playing = Abspielstart(item: item)
                    } label: {
                        Label(Titelseite.abspielen(item), systemImage: "play.fill")
                            .lineLimit(1).fixedSize()
                    }
                    .focused($knopfFokus, equals: .abspielen)
                    .accessibilityHint(hinweis ?? "")
                    if Titelseite.kannVonVorn(item) {
                        symbolKnopf(String(localized: "Von vorn", bundle: .bobcine, locale: .bobcine),
                                    symbol: "backward.end", fokus: .vonVorn) {
                            playing = Abspielstart(item: item, vonVorn: true)
                        }
                    }
                }

                // Listen nehmen Filme und Serien auf, keine einzelnen Folgen.
                if item.kind == "movie" || item.kind == "series" {
                    NavigationLink {
                        TVListenwahlView(itemId: item.id, title: item.title)
                    } label: {
                        symbolBild("text.badge.plus")
                    }
                    // Rund wie die Symbolknöpfe daneben — ohne das war es
                    // als einziger eine breite Kapsel.
                    .buttonBorderShape(.circle)
                    .focused($knopfFokus, equals: .liste)
                    .accessibilityLabel(Text("Zur Liste"))
                }

                symbolKnopf(item.isOnList ? String(localized: "Aus der Merkliste", bundle: .bobcine, locale: .bobcine)
                                          : String(localized: "Merken", bundle: .bobcine, locale: .bobcine),
                            symbol: item.isOnList ? "bookmark.fill" : "bookmark", fokus: .merken,
                            gewaehlt: item.isOnList) {
                    Task { await merken(item) }
                }

                // Das Herz: was einem gefallen hat — anders als die
                // Merkliste, die sammelt, was man noch sehen will.
                if item.kind == "movie" || item.kind == "series" {
                    symbolKnopf(item.isFavorite ? String(localized: "Aus den Favoriten", bundle: .bobcine, locale: .bobcine)
                                                : String(localized: "Zu den Favoriten", bundle: .bobcine, locale: .bobcine),
                                symbol: item.isFavorite ? "heart.fill" : "heart", fokus: .favorit,
                                gewaehlt: item.isFavorite) {
                        Task { await favorit(item) }
                    }
                }

                // Bei einer Serie heisst „gesehen": alle Folgen.
                symbolKnopf(item.kind == "series"
                                ? (item.isSeen ? String(localized: "Serie nicht gesehen", bundle: .bobcine, locale: .bobcine)
                                               : String(localized: "Ganze Serie gesehen", bundle: .bobcine, locale: .bobcine))
                                : (item.isSeen ? String(localized: "Nicht gesehen", bundle: .bobcine, locale: .bobcine)
                                               : String(localized: "Gesehen", bundle: .bobcine, locale: .bobcine)),
                            symbol: item.isSeen ? "checkmark.circle.fill" : "checkmark.circle", fokus: .gesehen,
                            gewaehlt: item.isSeen) {
                    Task { await gesehen(item) }
                }

                // Untertitel von OpenSubtitles — für alle, wenn eingerichtet.
                if untertitelGeht, item.kind == "movie" || item.kind == "episode", detail?.playable != nil {
                    symbolKnopf(String(localized: "Untertitel suchen", bundle: .bobcine, locale: .bobcine),
                                symbol: "captions.bubble", fokus: .untertitel) {
                        untertitelSuche = true
                    }
                }
            }
            .font(.title3.weight(.semibold))
            .focusSection()

            // Der Name des Symbols im Fokus — eine Zeile, immer reserviert,
            // damit darunter nichts springt.
            Text(knopfText(item, hinweis: hinweis) ?? " ")
                .font(.callout)
                .foregroundStyle(Theme.label2)
                .lineLimit(1)
                .accessibilityHidden(true)
        }
    }

    /// Welcher Knopf der Titelseite den Fokus hat.
    enum Knopf: Hashable { case abspielen, vonVorn, liste, merken, favorit, gesehen, untertitel }

    /// Was unter der Zeile der Knöpfe steht.
    private func knopfText(_ item: Item, hinweis: String?) -> String? {
        switch knopfFokus {
        case .abspielen?: return hinweis.map { String(localized: "\($0) – wählbar im Player", bundle: .bobcine, locale: .bobcine) }
        case .vonVorn?: return String(localized: "Von vorn", bundle: .bobcine, locale: .bobcine)
        case .liste?: return String(localized: "Zur Liste", bundle: .bobcine, locale: .bobcine)
        case .merken?: return item.isOnList ? String(localized: "Aus der Merkliste", bundle: .bobcine, locale: .bobcine)
                                            : String(localized: "Merken", bundle: .bobcine, locale: .bobcine)
        case .favorit?: return item.isFavorite ? String(localized: "Aus den Favoriten", bundle: .bobcine, locale: .bobcine)
                                               : String(localized: "Zu den Favoriten", bundle: .bobcine, locale: .bobcine)
        case .gesehen?:
            if item.kind == "series" {
                return item.isSeen ? String(localized: "Serie nicht gesehen", bundle: .bobcine, locale: .bobcine)
                                   : String(localized: "Ganze Serie gesehen", bundle: .bobcine, locale: .bobcine)
            }
            return item.isSeen ? String(localized: "Nicht gesehen", bundle: .bobcine, locale: .bobcine)
                               : String(localized: "Gesehen", bundle: .bobcine, locale: .bobcine)
        case .untertitel?: return String(localized: "Untertitel suchen", bundle: .bobcine, locale: .bobcine)
        case nil: return hinweis
        }
    }

    private func symbolBild(_ symbol: String) -> some View {
        Image(systemName: symbol)
            .font(.title3.weight(.semibold))
            .frame(width: 44, height: 44)
    }

    /// Ein runder Knopf nur mit Symbol; der Name gilt für VoiceOver und
    /// steht im Fokus unter der Zeile.
    private func symbolKnopf(_ name: String, symbol: String, fokus: Knopf, gewaehlt: Bool = false,
                             aktion: @escaping () -> Void) -> some View {
        Button(action: aktion) { symbolBild(symbol) }
            .buttonBorderShape(.circle)
            .focused($knopfFokus, equals: fokus)
            .accessibilityLabel(Text(name))
            .accessibilityAddTraits(gewaehlt ? .isSelected : [])
    }

    // MARK: Besetzung

    /// Die Besetzung als Reihe runder Bilder. Ein Klick öffnet „alles mit …".
    private func besetzung(_ item: Item, _ leute: [Mitwirkender]) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Besetzung").font(.title2.weight(.semibold))
            TVQuerReihe {
                LazyHStack(alignment: .top, spacing: 16) {
                    ForEach(leute) { p in
                        TVPersonKarte(name: p.name, zeile: p.rolle, itemId: item.id, art: p.bildArt)
                    }
                }
                .padding(.vertical, 20)
                // Das runde Bild ist schmaler als sein Platz: ein Stück nach
                // links, damit es näher am Seitenrand steht.
                .padding(.leading, -24)
            }
        }
    }

    // MARK: Staffeln und Folgen

    /// Staffeln als Knöpfe, darunter die Folgen der gewählten als breite
    /// Karten mit Bild, Nummer, Haken und Balken. Ein Klick spielt.
    private var staffelTeil: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Folgen").font(.title2.weight(.semibold))
            if eintraege.count > 1 {
                // Viele Staffeln: nur die Zahlen, Specials mit Namen — wie im
                // Browser. Die gewählte rückt ins Bild; die Reihe ist ein
                // eigener Fokus-Bereich, damit „nach unten" in die Folgen führt.
                // Fehlende Staffeln stehen ausgegraut dazwischen.
                let art = StaffelLuecken.art(eintraege)
                ScrollViewReader { leiste in
                        TVQuerReihe {
                            HStack(spacing: 20) {
                                ForEach(eintraege) { st in
                                    Button {
                                        session.staffelMerken(serie: itemId, staffel: st.id)
                                        Task { await zeigeStaffel(st.id) }
                                    } label: {
                                        HStack(spacing: 10) {
                                            if staffel == st.id { Image(systemName: "checkmark") }
                                            Text(st.knopf(art: art))
                                        }
                                        .font(.callout.weight(staffel == st.id ? .semibold : .regular))
                                        .opacity(st.fehlt != nil ? 0.5 : 1)
                                    }
                                    .id(st.id)
                                    .focused($staffelFokus, equals: st.id)
                                    .accessibilityLabel(st.name)
                                    .accessibilityAddTraits(staffel == st.id ? .isSelected : [])
                                }
                            }
                            .padding(.vertical, 16)
                        }
                        .onAppear { if let staffel { leiste.scrollTo(staffel, anchor: .center) } }
                }
                .focusSection()
                // Von den Knöpfen hinunter: auf die gewählte Staffel.
                .defaultFocus($staffelFokus, staffel, priority: .userInitiated)
            }
            // Alles, was fehlt und schon gesendet ist, auf einmal wünschen.
            if let detail, staffelWuensche.nochOffen(detail) || staffelWuensche.alleMeldung != nil {
                FehlendeWuenschenKnopf(serie: detail, wuensche: staffelWuensche)
                    .focusSection()
            }
            if folgen.isEmpty {
                // Eine fehlende Staffel ist gewählt: ihre Info mit „Wünschen".
                if let detail, let fehlt = StaffelLuecken.fehltZu(detail, staffel) {
                    StaffelFehltInfo(staffel: fehlt, serie: detail, wuensche: staffelWuensche, posterBreite: 160)
                        .focusSection()
                } else {
                    Text("In dieser Staffel liegt noch keine Folge.")
                        .font(.callout).foregroundStyle(Theme.label2)
                }
            } else {
                if staffelGesehenGeht, let gewaehlt = staffeln.first(where: { $0.id == staffel }),
                   gewaehlt.seasonNo != nil {
                    let alle = folgen.allSatisfy(\.isSeen)
                    Button {
                        Task { await staffelGesehen(gewaehlt, gesehen: !alle) }
                    } label: {
                        Label(alle ? "Staffel nicht gesehen" : "Staffel gesehen",
                              systemImage: alle ? "checkmark.circle.fill" : "checkmark.circle")
                    }
                    .font(.callout.weight(.semibold))
                }
                ScrollViewReader { leiste in
                    TVQuerReihe {
                        LazyHStack(alignment: .top, spacing: 40) {
                            ForEach(StaffelLuecken.folgenMitLuecken(folgen, staffel: staffeln.first(where: { $0.id == staffel })?.seasonNo,
                                                                    fehlend: detail?.fehlendeFolgen)) { zeile in
                              switch zeile {
                              case .fehlt(let fehlend):
                                // Fehlende Folgen (nach TMDb): blass, fokussierbar zum
                                // Blättern; OK wünscht eine gesendete.
                                TVFehlendeFolgeKarte(folge: fehlend,
                                                     staffel: staffeln.first(where: { $0.id == staffel })?.seasonNo ?? 0,
                                                     serie: detail, wuensche: staffelWuensche)
                              case .da(let f):
                                // Ein langer Druck: die Folge als gesehen
                                // markieren, ohne sie abzuspielen.
                                TVFolgenKarte(folge: f) { playing = Abspielstart(item: f) }
                                    .id(f.id)
                                    .focused($folgenFokus, equals: f.id)
                                    .contextMenu {
                                        Button {
                                            Task { await gesehen(f) }
                                        } label: {
                                            Label(f.isSeen ? "Nicht gesehen" : "Gesehen",
                                                  systemImage: f.isSeen ? "checkmark.circle.fill" : "checkmark.circle")
                                        }
                                    }
                              }
                            }
                        }
                        .padding(.vertical, 24)
                    }
                    // Die nächste Folge rückt ins Bild — der Fokus bleibt oben
                    // auf „Abspielen", bis man hinuntergeht.
                    .onAppear { if let id = naechsteFolge { leiste.scrollTo(id, anchor: .leading) } }
                    .onChange(of: naechsteFolge) { _, id in if let id { leiste.scrollTo(id, anchor: .leading) } }
                }
                .focusSection()
                .defaultFocus($folgenFokus, naechsteFolge, priority: .userInitiated)
            }
        }
    }

    // MARK: Bewertung

    /// Von 1 bis 10 wie bei IMDb, nur für dieses Profil — und darunter, was
    /// andere im Haushalt vergeben haben, sofern sie es zeigen.
    private func bewertung(_ item: Item) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Deine Bewertung").font(.title2.weight(.semibold))
            HStack(spacing: 8) {
                ForEach(1...10, id: \.self) { n in
                    sternKnopf(item, n)
                }
                if item.eigeneBewertung > 0 {
                    Text(verbatim: "\(item.eigeneBewertung)/10").foregroundStyle(Theme.label2)
                    Button("Löschen") { Task { await bewerten(item, wert: 0) } }
                }
            }
            Text("Nur für dich sichtbar.").font(.callout).foregroundStyle(Theme.label2)

            if let geteilt = detail?.sharedRatings, !geteilt.isEmpty {
                Text("Im Haushalt").font(.title3.weight(.semibold)).padding(.top, 10)
                ForEach(geteilt, id: \.name) { r in
                    HStack(spacing: 16) {
                        ProfilAvatar(name: r.name, avatar: r.avatar, size: 44)
                        Text(r.name)
                        Text(verbatim: "★ \(r.wert)/10").foregroundStyle(Theme.star)
                    }
                }
            }
        }
    }

    // MARK: Laden und Ändern

    private func load() async {
        error = nil
        do {
            let neu = try await session.client.item(itemId)
            detail = neu
            if plan == nil, let file = neu.playable {
                plan = (try? await session.client.plan(fileId: file.id))?.plan
            }
            let geordnet = Titelseite.staffeln(neu.seasons ?? [])
            staffeln = geordnet
            if neu.item.kind == "series", !geordnet.isEmpty {
                weiter = try? await session.client.weiterInSerie(itemId)
            }
            // Die gewählte Staffel bleibt beim Neuladen stehen. Beim ersten
            // Laden wie im Browser: die zuletzt gewählte dieser Serie, sonst
            // die der nächsten Folge, sonst die erste — nicht immer Staffel 1.
            // Eine fehlende Staffel bleibt gewählt, solange sie fehlt.
            let gemerkt = session.gemerkteStaffel(serie: itemId)
            let fehlend = [staffel, gemerkt].compactMap { $0 }
                .first { StaffelLuecken.istFehlend($0) && StaffelLuecken.fehltZu(neu, $0) != nil }
            let ziel = geordnet.first { $0.id == staffel }?.id ?? fehlend
                ?? Titelseite.startStaffel(geordnet, weiterParentId: weiter?.parentId, gemerkt: gemerkt)?.id
            if let ziel { await zeigeStaffel(ziel) }
        } catch { if !APIClient.istAbbruch(error) { self.error = Session.text(error) } }
    }

    private func zeigeStaffel(_ id: String) async {
        staffel = id
        // Eine fehlende Staffel hat beim Server keine Folgen: nur ihre Info.
        if StaffelLuecken.istFehlend(id) { folgen = []; return }
        let neu = AmStueck.geordnet((try? await session.client.children(of: id)) ?? [])
        if staffel == id { folgen = neu }
    }

    /// Eine Änderung an den Server — und was schiefging, steht danach im
    /// Kopf der Seite, statt verschluckt zu werden.
    private func aendern(_ arbeit: () async throws -> Void) async {
        do {
            try await arbeit()
        } catch {
            await load()
            self.error = Session.text(error)
            return
        }
        // Startseite und Merkliste ziehen nach.
        session.standGeaendert()
        await load()
    }

    /// Den Knopf sofort umstellen, wie im Browser; `aendern` lädt danach
    /// den wahren Stand.
    private func sofort(_ aendern: (inout Item) -> Void) {
        guard var d = detail else { return }
        aendern(&d.item)
        detail = d
    }

    private func merken(_ item: Item) async {
        TVMerker.shared.vergessen(item.id)
        let neu = !item.isOnList
        sofort { $0.onList = neu }
        await aendern {
            if neu { try await session.client.addToWatchlist(item.id) }
            else { try await session.client.removeFromWatchlist(item.id) }
        }
    }

    private func favorit(_ item: Item) async {
        let neu = !item.isFavorite
        sofort { $0.favorite = neu }
        await aendern {
            if neu { try await session.client.addFavorite(item.id) }
            else { try await session.client.removeFavorite(item.id) }
        }
    }

    /// Für den Titel selbst und für eine Folge aus der Liste darunter.
    private func gesehen(_ item: Item) async {
        let neu = !item.isSeen
        if item.id == detail?.item.id {
            sofort { $0.finished = neu }
        } else if let i = folgen.firstIndex(where: { $0.id == item.id }) {
            folgen[i].finished = neu
        }
        let davorOffen = neu && item.kind == "episode" && Titelseite.davorOffen(item, in: folgen)
        await aendern {
            if neu { try await session.client.markFinished(item.id) }
            else { try await session.client.clearFinished(item.id) }
        }
        if davorOffen { vorherFrage = item }
    }

    /// Eine ganze Staffel. Kennt der Server das noch nicht (404), fällt
    /// der Knopf still weg.
    private func staffelGesehen(_ staffel: Item, gesehen: Bool) async {
        guard let serie = detail?.item, let nr = staffel.seasonNo else { return }
        do {
            if gesehen { try await session.client.markFinished(serie.id, staffel: nr) }
            else { try await session.client.clearFinished(serie.id, staffel: nr) }
            await load()
        } catch {
            if BobcineError.fehltAufServer(error) {
                staffelGesehenGeht = false
                await load()
            } else {
                await load()
                self.error = Session.text(error)
            }
        }
    }

    private func sternKnopf(_ item: Item, _ n: Int) -> some View {
        let an = item.eigeneBewertung >= n
        let farbe: Color = an ? Theme.star : Theme.label2
        let bild = an ? "star.fill" : "star"
        return Button {
            Task { await bewerten(item, wert: n) }
        } label: {
            Image(systemName: bild).foregroundStyle(farbe)
        }
        .accessibilityLabel(Text("\(n) von 10"))
    }

    private func bewerten(_ item: Item, wert: Int) async {
        let teilen = session.me?.prefs["shareRatings"] == "1"
        sofort { $0.bewertungSetzen(wert) }
        await aendern { try await session.client.rate(item.id, rating: wert, shared: teilen) }
    }
}

/// Eine Folge als breite Karte: Standbild mit Balken und Haken, darunter
/// Nummer und Name, Länge oder „Weiter".
struct TVFolgenKarte: View {
    @Environment(Session.self) private var session
    let folge: Item
    let spielen: () -> Void
    @State private var bild: URL?

    var body: some View {
        Button(action: spielen) {
            VStack(alignment: .leading, spacing: 10) {
                Artwork(url: bild, title: folge.title, corner: 10)
                    .frame(width: 400, height: 225)
                    .overlay(alignment: .bottomTrailing) { if folge.isSeen { TVGesehenMarke() } }
                    .overlay(alignment: .bottom) {
                        if folge.percent > 1 && !folge.isSeen { TVBalken(prozent: folge.percent) }
                    }
                Text(folge.folgenListenName)
                    .font(.body).lineLimit(1)
                    .tvKartenText(400)
                Text(unterzeile)
                    .font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
                    .tvKartenText(400)
            }
            .padding(.bottom, 14)
        }
        .buttonStyle(.card)
        .accessibilityLabel(folge.isSeen
                            ? folge.folgeBarrierefrei + ", " + String(localized: "gesehen", bundle: .bobcine, locale: .bobcine)
                            : folge.folgeBarrierefrei)
        .task(id: folge.id) {
            bild = await session.client.artworkURL(for: folge, wide: true, breite: Bildbreite.breiteKarte)
        }
    }

    private var unterzeile: String {
        var teile: [String] = []
        // Dieselbe Bedingung wie `Titelseite.folge` — nicht deren Text
        // vergleichen, der ist übersetzt.
        if folge.percent > 1 && !folge.isSeen { teile.append(String(localized: "Weiter", bundle: .bobcine, locale: .bobcine)) }
        if let ms = folge.runtimeMs, ms > 0 { teile.append(Item.duration(ms: ms)) }
        if let tag = folge.premiered, !tag.isEmpty {
            // „2024-03-07" → „7.3.2024", auf Englisch „3/7/2024" bzw. „7/3/2024".
            let t = tag.prefix(10).split(separator: "-")
            if t.count == 3, let j = Int(t[0]), let m = Int(t[1]), let d = Int(t[2]) {
                teile.append(Sprache.datum(jahr: j, monat: m, tag: d))
            }
        }
        return teile.joined(separator: " · ")
    }
}

// MARK: - Zur Liste

/// In welche Listen dieser Titel gehört — die eigenen und die geteilten,
/// bei denen alle mitschreiben. Ein Klick legt hinein oder nimmt heraus;
/// der Haken sagt, was gilt. Ganz unten lässt sich eine neue Liste anlegen,
/// der Titel landet gleich darin.
///
/// Die Rechnung dahinter ist `Listenwahl` in BobcineKit, dieselbe wie auf dem
/// iPhone. Hier steht nur die Oberfläche für die Fernbedienung.
struct TVListenwahlView: View {
    @Environment(Session.self) private var session
    let itemId: String
    let title: String

    @State private var wahl: Listenwahl?
    @State private var neuerName = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 24) {
            // Die Zeilen der Liste darunter sind 20 Punkte eingerückt —
            // Titel und Zeilen stehen so am selben linken Rand.
            Text("Zur Liste").font(.system(size: 54, weight: .bold)).padding(.leading, 20)
            Text("„\(title)“ in eine Liste legen oder herausnehmen.")
                .font(.title3).foregroundStyle(Theme.label2).padding(.leading, 20)

            if let wahl {
                if let fehler = wahl.error ?? wahl.problem {
                    Text(fehler).foregroundStyle(Theme.bad).padding(.leading, 20)
                }
                List {
                    Section {
                        ForEach(wahl.listen) { liste in
                            Button {
                                Task { await wahl.toggle(liste) }
                            } label: {
                                HStack {
                                    VStack(alignment: .leading, spacing: 4) {
                                        Text(liste.name)
                                        if !liste.meine {
                                            Text("von \(liste.von.name) · alle schreiben mit")
                                                .font(.caption).foregroundStyle(Theme.label2)
                                        }
                                    }
                                    Spacer()
                                    if wahl.busy == liste.id {
                                        ProgressView()
                                    } else if liste.hasItem {
                                        Image(systemName: "checkmark")
                                            .font(.body.weight(.semibold))
                                    }
                                }
                            }
                            .disabled(wahl.isBusy)
                        }
                        if !wahl.loading, wahl.listen.isEmpty {
                            Text("Du hast noch keine Liste. Lege unten eine an.")
                                .foregroundStyle(Theme.label2)
                        }
                    } header: {
                        Text("Listen").abschnittKopf()
                    }

                    Section {
                        TextField("Name der neuen Liste", text: $neuerName)
                        Button("Anlegen und hineinlegen") {
                            Task {
                                await wahl.createAndAdd(name: neuerName)
                                neuerName = ""
                            }
                        }
                        .disabled(wahl.isBusy
                                  || neuerName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    } header: {
                        Text("Neue Liste").abschnittKopf()
                    } footer: {
                        Text("Deine Listen sieht nur du — ausser du zeigst eine davon im Haushalt. Das stellst du auf der Seite der Liste ein.").abschnittFuss()
                    }
                }
            } else {
                ProgressView()
            }
        }
        .padding(60)
        .task {
            let neu = Listenwahl(client: session.client, itemId: itemId)
            wahl = neu
            await neu.load()
        }
    }
}
