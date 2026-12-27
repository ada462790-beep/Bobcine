// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

/// „Ich" auf dem iPhone: alles, was dem eigenen Profil gehört und nicht in
/// die fünf Reiter passt. Von oben nach unten, was man am ehesten sucht:
/// Neuigkeiten, Downloads und Wünsche, dann als Reihen Weiterschauen,
/// Merkliste, Favoriten und zuletzt Gesehenes, dann Filmreihen und Listen, die
/// kleine Verwaltung (nur, wer verwalten darf) und zuunterst Einstellungen
/// und Server.
///
/// Eine leere Reihe fehlt — ausser die Merkliste: Dort steht, wie etwas
/// hineinkommt.
struct IchView: View {
    @Environment(Session.self) private var session
    /// Wie viel Bildschirmzeit heute bleibt — nur bei Kinderprofilen.
    @State private var bildschirmzeit: Bildschirmzeit?
    @State private var weiter: [Item] = []
    /// nil: noch nicht geladen — dann steht auch kein „leer" da.
    @State private var merkliste: [Item]?
    @State private var favoriten: [Item] = []
    @State private var gesehen: [Item] = []
    @State private var offeneWuensche = 0

    /// So viele Karten zeigt eine Reihe; „Alle" führt zur ganzen Liste.
    private static let jeReihe = 20

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 28) {
                if let account = session.me?.account {
                    IchKopf(account: account).padding(.horizontal, Theme.seitenRand)
                }
                if let bz = bildschirmzeit, bz.aktiv { bildschirmzeitKarte(bz) }
                oben
                reihen
                mitte
                #if os(iOS)
                if session.kleineVerwaltungHier { verwaltung }
                #endif
                unten
            }
            .padding(.top, 8)
            .padding(.bottom, 40)
        }
        .background(Theme.background)
        .leisteMitKante()
        .navigationTitle(String(localized: "Ich", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
        .task { await laden() }
        .refreshable { await laden() }
        .onChange(of: session.standAenderung) { Task { await laden() } }
    }

    // MARK: - Abschnitte

    private func bildschirmzeitKarte(_ bz: Bildschirmzeit) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Label(bz.hauptzeile, systemImage: "hourglass")
            if !bz.nebenzeile.isEmpty {
                Text(bz.nebenzeile).font(.caption).foregroundStyle(Theme.label2)
            }
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.karte))
        .padding(.horizontal, Theme.seitenRand)
    }

    private var oben: some View {
        ZeilenKarte {
            KartenLink("Neuigkeiten", symbol: "bell", wert: neuigkeitenText, hervor: ungelesen > 0) { NeuigkeitenView() }
            KartenTrenner()
            KartenLink("Downloads", symbol: "arrow.down.circle", wert: downloadText) { DownloadsView() }
            KartenTrenner()
            KartenLink("Wünsche", symbol: "plus.circle", wert: wunschText) { WishesView() }
        }
    }

    @ViewBuilder
    private var reihen: some View {
        if !weiter.isEmpty {
            KleineReihe(titel: "Weiterschauen", items: weiter, weiter: true) { WeiterschauenSeite() }
        }
        if let merkliste {
            if merkliste.isEmpty {
                merklisteLeer
            } else {
                KleineReihe(titel: "Merkliste", items: merkliste) { WatchlistView() }
            }
        }
        if !favoriten.isEmpty {
            KleineReihe(titel: "Favoriten", items: favoriten) { FavoritenView() }
        }
        if !gesehen.isEmpty {
            KleineReihe(titel: "Zuletzt gesehen", items: gesehen) { WatchlistView(start: "gesehen") }
        }
    }

    private var merklisteLeer: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Merkliste").font(.title3.weight(.semibold)).accessibilityAddTraits(.isHeader)
            HStack(spacing: 14) {
                Image(systemName: "bookmark").font(.title3).foregroundStyle(Theme.label2)
                    .accessibilityHidden(true)
                Text("Noch nichts gemerkt. Tippe auf einer Titelseite auf „Merken“, dann steht der Film oder die Serie hier.")
                    .font(.subheadline).foregroundStyle(Theme.label2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.karte))
        }
        .padding(.horizontal, Theme.seitenRand)
    }

    private var mitte: some View {
        ZeilenKarte {
            KartenLink("Filmreihen", symbol: "square.stack") { CollectionsView() }
            KartenTrenner()
            KartenLink("Listen", symbol: "list.bullet.rectangle") { PlaylistsView() }
        }
    }

    #if os(iOS)
    private var verwaltung: some View {
        ZeilenKarte {
            KartenLink("Verwaltung", symbol: "server.rack",
                       wert: String(localized: "Server und Updates", bundle: .bobcine, locale: .bobcine)) {
                HandyVerwaltungView()
            }
        }
    }
    #endif

    private var unten: some View {
        ZeilenKarte {
            KartenLink("Einstellungen", symbol: "gearshape") { EinstellungenSeite() }
            KartenTrenner()
            KartenLink("Server", symbol: "externaldrive.connected.to.line.below",
                       wert: session.aktiverServer?.name ?? "") { ServerSeite() }
        }
    }

    // MARK: - Werte

    private var ungelesen: Int { session.me?.ungelesen ?? 0 }

    private var neuigkeitenText: String {
        ungelesen > 0 ? String(localized: "\(ungelesen) ungelesen", bundle: .bobcine, locale: .bobcine)
                      : String(localized: "alles gelesen", bundle: .bobcine, locale: .bobcine)
    }

    private var downloadText: String {
        guard let k = session.downloadKonto else { return "" }
        return DownloadKatalog.kurz(Downloads.shared.katalog.eigene(serverId: k.serverId, accountId: k.accountId))
    }

    private var wunschText: String {
        offeneWuensche > 0 ? String(localized: "\(offeneWuensche) offen", bundle: .bobcine, locale: .bobcine) : ""
    }

    /// Alles nebeneinander holen. Was nicht klappt, bleibt, wie es war —
    /// die Seite soll wegen einer Reihe nicht scheitern.
    private func laden() async {
        let client = session.client
        async let start = try? client.home().rows
        async let gemerkt = try? client.merkliste(limit: Self.jeReihe).items
        async let filme = try? client.favoriten(kind: "movie", limit: Self.jeReihe).items
        async let serien = try? client.favoriten(kind: "series", limit: Self.jeReihe).items
        async let fertig = try? client.gesehen(limit: Self.jeReihe).items
        async let wuensche = try? client.wishes()
        if let rows = await start { weiter = rows.first { $0.key == "resume" }?.items ?? [] }
        if let neu = await gemerkt { merkliste = neu }
        let herz = (await filme, await serien)
        if herz.0 != nil || herz.1 != nil {
            favoriten = Array(((herz.0 ?? []) + (herz.1 ?? [])).prefix(Self.jeReihe))
        }
        if let neu = await fertig { gesehen = neu }
        if let neu = await wuensche { offeneWuensche = Wunschgruppen.eigeneOffen(neu) }
        bildschirmzeit = await BildschirmzeitAbschnitt.laden(session)
        await session.refreshMe()
    }
}

/// Bild, Name, Rolle und „Profil wechseln".
private struct IchKopf: View {
    @Environment(Session.self) private var session
    @Environment(\.dynamicTypeSize) private var schrift
    let account: Account

    var body: some View {
        if schrift.isAccessibilitySize {
            gestapelt
        } else {
            // Nebeneinander, wenn Name und Rolle je in einer Zeile neben den
            // Knopf passen — sonst der Knopf darunter. Vorher brach „Besitzer
            // dieses Servers" neben dem Knopf auf zwei Zeilen um.
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 0) {
                    person(einzeilig: true)
                    Spacer(minLength: 10)
                    wechseln
                }
                gestapelt
            }
        }
    }

    private var gestapelt: some View {
        VStack(alignment: .leading, spacing: 14) {
            person(einzeilig: false)
            wechseln
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func person(einzeilig: Bool) -> some View {
        HStack(spacing: 12) {
            ProfilAvatar(name: account.name, avatar: account.avatar, accountId: account.id, size: 54)
            VStack(alignment: .leading, spacing: 2) {
                Text(account.name).font(.title3.weight(.semibold)).lineLimit(einzeilig ? 1 : 2)
                Text(ProfilKopf.rolle(account)).font(.caption).foregroundStyle(Theme.label2)
                    .lineLimit(einzeilig ? 1 : 2)
            }
        }
        .accessibilityElement(children: .combine)
    }

    /// Etwas kleiner als die Knöpfe sonst: So passt er auch am kleinen
    /// iPhone neben Name und Rolle. Die Fläche zum Tippen bleibt 44 hoch.
    private var wechseln: some View {
        Button { Task { await session.signOut() } } label: {
            Text("Profil wechseln")
                .font(.footnote.weight(.medium))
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

// MARK: - Bausteine

/// Zeilen, die zusammengehören, auf einer Fläche.
private struct ZeilenKarte<Inhalt: View>: View {
    @ViewBuilder let inhalt: () -> Inhalt

    var body: some View {
        VStack(spacing: 0) { inhalt() }
            .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.karte))
            .padding(.horizontal, Theme.seitenRand)
    }
}

private struct KartenTrenner: View {
    var body: some View {
        Divider().overlay(Theme.hairline).padding(.leading, 54)
    }
}

/// Eine Zeile, die weiterführt: Symbol, Name, rechts der Wert. Bei sehr
/// grosser Schrift steht der Wert unter dem Namen.
private struct KartenLink<Ziel: View>: View {
    let titel: LocalizedStringKey
    let symbol: String
    let wert: String
    let hervor: Bool
    @ViewBuilder let ziel: () -> Ziel
    @Environment(\.dynamicTypeSize) private var schrift

    init(_ titel: LocalizedStringKey, symbol: String, wert: String = "", hervor: Bool = false,
         @ViewBuilder ziel: @escaping () -> Ziel) {
        self.titel = titel
        self.symbol = symbol
        self.wert = wert
        self.hervor = hervor
        self.ziel = ziel
    }

    var body: some View {
        NavigationLink { ziel() } label: {
            HStack(spacing: 14) {
                Image(systemName: symbol)
                    .font(.system(size: 19))
                    .foregroundStyle(Theme.accent)
                    .frame(width: 26)
                    .accessibilityHidden(true)
                if schrift.isAccessibilitySize {
                    VStack(alignment: .leading, spacing: 2) { name; wertText }
                    Spacer(minLength: 8)
                } else {
                    name.lineLimit(1).layoutPriority(1)
                    Spacer(minLength: 8)
                    // Auf dem kleinen iPhone lieber etwas kleiner als mit „…".
                    wertText.lineLimit(1).minimumScaleFactor(0.8)
                }
                Image(systemName: "chevron.right")
                    .font(.footnote.weight(.semibold)).foregroundStyle(Theme.label3)
                    .accessibilityHidden(true)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .frame(minHeight: 52)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private var name: some View { Text(titel).font(.body) }

    @ViewBuilder
    private var wertText: some View {
        if !wert.isEmpty {
            Text(verbatim: wert)
                .font(.subheadline.weight(hervor ? .semibold : .regular))
                .foregroundStyle(hervor ? Theme.label : Theme.label2)
        }
    }
}

/// Eine Reihe kleiner Karten mit Überschrift und „Alle".
private struct KleineReihe<Ziel: View>: View {
    let titel: LocalizedStringKey
    let items: [Item]
    /// Weiterschauen: Ein Tipp spielt ab, statt die Titelseite zu öffnen.
    var weiter = false
    @ViewBuilder let alle: () -> Ziel

    private static var breite: CGFloat { 104 }

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            NavigationLink { alle() } label: {
                HStack(alignment: .firstTextBaseline) {
                    Text(titel).font(.title3.weight(.semibold))
                    Spacer()
                    Text("Alle").font(.subheadline).foregroundStyle(Theme.label2)
                    Image(systemName: "chevron.right").font(.footnote.weight(.semibold))
                        .foregroundStyle(Theme.label3)
                }
                .frame(minHeight: 44)
                .contentShape(Rectangle())
                .accessibilityElement(children: .combine)
                .accessibilityAddTraits(.isHeader)
            }
            .buttonStyle(.plain)
            .padding(.horizontal, Theme.seitenRand)
            ScrollView(.horizontal, showsIndicators: false) {
                LazyHStack(alignment: .top, spacing: 10) {
                    ForEach(items) { item in karte(item) }
                }
                .padding(.horizontal, Theme.seitenRand)
            }
        }
    }

    @ViewBuilder
    private func karte(_ item: Item) -> some View {
        if weiter {
            WeiterKarte(item: item, posterBreite: Self.breite, klein: true)
        } else {
            NavigationLink { DetailView(itemId: item.id) } label: {
                PosterCard(item: item, posterBreite: Self.breite, inReihe: true, nurTitel: true)
            }
            .buttonStyle(.plain)
            .titelMenue(item)
        }
    }
}

// MARK: - Die Seiten dahinter

/// „Weiterschauen" ganz — dieselben Karten wie auf der Startseite, im Raster.
struct WeiterschauenSeite: View {
    @Environment(Session.self) private var session
    @State private var items: [Item] = []
    @State private var loading = true
    @State private var error: String?

    var body: some View {
        ScrollView {
            KartenRaster(daten: items) { item, breite in
                WeiterKarte(item: item, entfernen: { Task { await ausblenden(item) } }, posterBreite: breite)
            }
            .padding(.horizontal, Theme.seitenRand).padding(.vertical, 20)
        }
        .overlay {
            if items.isEmpty { Loading(loading: loading, error: error, empty: !loading, retry: laden) }
        }
        // Derselbe Grund wie Startseite und „Ich" — in „Hell" war diese Seite
        // weiss, die anderen hellgrau.
        .background(Theme.background)
        .navigationTitle(String(localized: "Weiterschauen", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
        .task { await laden() }
        .refreshable { await laden() }
        .onChange(of: session.standAenderung) { Task { await laden() } }
    }

    private func laden() async {
        do {
            items = try await session.client.home().rows.first { $0.key == "resume" }?.items ?? []
            error = nil
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
    }

    private func ausblenden(_ item: Item) async {
        do {
            try await session.client.weiterschauenAusblenden(item.id)
            session.standGeaendert()
        } catch {
            if !APIClient.istAbbruch(error) { self.error = Session.text(error) }
        }
    }
}

/// Die Bereiche der Einstellungen als eigene Seite.
struct EinstellungenSeite: View {
    var body: some View {
        List { EinstellungsBereiche(mitTitel: false) }
            .navigationTitle(String(localized: "Einstellungen", bundle: .bobcine, locale: .bobcine))
    }
}

/// Mit welchem Server verbunden, und zu einem anderen wechseln.
struct ServerSeite: View {
    var body: some View {
        List { ServerAbschnitt() }
            .navigationTitle(String(localized: "Server", bundle: .bobcine, locale: .bobcine))
    }
}
