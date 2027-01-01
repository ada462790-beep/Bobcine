// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Filmreihen und Listen auf dem Fernseher.
//
// Listen lassen sich hier anlegen, umbenennen, löschen und füllen
// — mit der Fernbedienung, über die grosse Tastatur des
// Systems. Das Umstellen der Reihenfolge bleibt dem iPhone, dem Mac und
// dem Browser: Ziehen gibt es auf dem Fernseher nicht, und eine Reihe
// „nach oben / nach unten"-Knöpfe stünde dem Fokus nur im Weg.
//
// Was jemand schaut, steht auch hier nirgends. Eine geteilte Liste zeigt
// ihre Titel und wem sie gehört, mehr nicht.

// MARK: - Reihen auf der Startseite

struct TVListenRail: View {
    @Environment(Session.self) private var session
    let listen: [Liste]

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("Listen").font(.title2.weight(.semibold))
            TVQuerReihe {
                LazyHStack(spacing: 40) {
                    ForEach(listen) { liste in
                        NavigationLink {
                            TVPlaylistView(listeId: liste.id, name: liste.name)
                        } label: {
                            TVStapelLabel(titel: liste.name, zeile: zeile(liste),
                                          bild: liste.vorschau?.first)
                        }
                        .buttonStyle(.card)
                    }
                    // Ganz hinten, nach den eigenen und geteilten Listen:
                    // eine neue. Vorn stünde sie jedem im Weg, der nur
                    // schauen will.
                    NavigationLink {
                        TVNameView(titel: String(localized: "Neue Liste", bundle: .bobcine, locale: .bobcine), vorgabe: "", knopf: String(localized: "Anlegen", bundle: .bobcine, locale: .bobcine)) { name in
                            _ = try await session.client.createPlaylist(name: name)
                        }
                    } label: {
                        TVNeuLabel(titel: String(localized: "Neue Liste", bundle: .bobcine, locale: .bobcine))
                    }
                    .buttonStyle(.card)
                }
                .padding(.vertical, 24)
            }
        }
        .focusSection()
    }

    /// Bei fremden Listen, wem sie gehört — sonst wüsste man nicht, warum
    /// sie hier steht.
    private func zeile(_ liste: Liste) -> String {
        liste.meine ? liste.anzahlText : String(localized: "\(liste.anzahlText) · von \(liste.von.name)", bundle: .bobcine, locale: .bobcine)
    }
}

struct TVReihenRail: View {
    let reihen: [Reihe]

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("Filmreihen").font(.title2.weight(.semibold))
            TVQuerReihe {
                LazyHStack(spacing: 40) {
                    ForEach(reihen) { reihe in
                        NavigationLink {
                            TVCollectionView(reiheId: reihe.id, name: reihe.name)
                        } label: {
                            TVStapelLabel(titel: reihe.name, zeile: reihe.anzahlText,
                                          bild: reihe.items.first, reihe: reihe)
                        }
                        .buttonStyle(.card)
                    }
                    // Am Ende: alle Filmreihen — die Startseite zeigt nur
                    // zwölf, und nur solche mit mindestens zwei Filmen.
                    NavigationLink {
                        TVFilmreihenView()
                    } label: {
                        TVAlleLabel(titel: String(localized: "Alle Filmreihen", bundle: .bobcine, locale: .bobcine))
                    }
                    .buttonStyle(.card)
                }
                .padding(.vertical, 24)
            }
        }
        .focusSection()
    }
}

/// Die letzte Karte einer Reihe: „Alle …" mit Pfeil.
struct TVAlleLabel: View {
    let titel: String
    @Environment(\.tvKartenBreite) private var breite

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(Theme.surface)
                .frame(width: breite, height: breite * 1.5)
                .overlay(
                    Image(systemName: "chevron.right")
                        .font(.system(size: 64, weight: .light))
                        .foregroundStyle(Theme.label2))
            Text(titel).font(.body).lineLimit(1)
                .tvKartenText(breite)
            Text(" ").font(.caption)
                .tvKartenText(breite)
        }
        .padding(.bottom, 14)
    }
}

/// Eine Karte für eine Reihe oder Liste: das Poster des ersten Titels,
/// darunter Name und Anzahl. So gross wie die Karten der Filme, damit die
/// Zeilen beim Durchblättern nicht springen. Bei einer Reihe zuerst ihr
/// eigenes Bild, sonst das des ersten Films.
struct TVStapelLabel: View {
    @Environment(Session.self) private var session
    let titel: String
    let zeile: String
    let bild: Item?
    var reihe: Reihe? = nil
    /// Bei einer eigenen Sammlung zuerst ihr eigenes Bild.
    var sammlung: Sammlung? = nil
    @Environment(\.tvKartenBreite) private var breite
    @State private var url: URL?

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Artwork(url: url, title: titel, corner: 10)
                .frame(width: breite, height: breite * 1.5)
            Text(titel).font(.body).lineLimit(1)
                .tvKartenText(breite)
            Text(zeile).font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
                .tvKartenText(breite)
        }
        .padding(.bottom, 14)
        .task(id: reihe?.id ?? sammlung?.id ?? bild?.id) {
            if let reihe {
                url = await session.client.reiheBildURL(reihe, breite: Bildbreite.karte)
                return
            }
            if let sammlung {
                url = await session.client.sammlungBildURL(sammlung, breite: Bildbreite.karte)
                return
            }
            guard let bild else { url = nil; return }
            url = await session.client.artworkURL(for: bild, breite: Bildbreite.karte)
        }
    }
}

/// Die Karte „Neue Liste": so gross wie die anderen, damit die Reihe
/// nicht springt, aber ohne Bild — ein Plus statt eines Posters.
struct TVNeuLabel: View {
    let titel: String
    @Environment(\.tvKartenBreite) private var breite

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(Theme.surface)
                .frame(width: breite, height: breite * 1.5)
                .overlay(
                    Image(systemName: "plus")
                        .font(.system(size: 64, weight: .light))
                        .foregroundStyle(Theme.label2))
            Text(titel).font(.body).lineLimit(1)
                .tvKartenText(breite)
            Text(" ").font(.caption)
                .tvKartenText(breite)
        }
        .padding(.bottom, 14)
    }
}

// MARK: - Einen Namen eingeben

/// Eine Seite für genau einen Namen: eine neue Liste anlegen oder eine
/// bestehende umbenennen. Das Feld öffnet die grosse Tastatur des
/// Fernsehers; „Anlegen" bzw. „Speichern" ruft `aktion` und geht zurück.
/// Scheitert sie, bleibt die Seite und zeigt, warum.
struct TVNameView: View {
    @Environment(\.dismiss) private var dismiss
    let titel: String
    let vorgabe: String
    let knopf: String
    let aktion: (String) async throws -> Void

    @State private var name = ""
    @State private var fehler: String?
    @State private var laeuft = false

    private var sauber: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        VStack(spacing: 30) {
            Text(titel).font(.system(size: 54, weight: .bold))
            TextField("Name", text: $name)
                .textFieldStyle(.plain)
                .frame(width: 620)
                .onSubmit { Task { await ausfuehren() } }
            if let fehler {
                Text(fehler).font(.callout).foregroundStyle(Theme.bad)
            }
            Button(knopf) { Task { await ausfuehren() } }
                .disabled(sauber.isEmpty || laeuft)
        }
        .padding(80)
        .onAppear { if name.isEmpty { name = vorgabe } }
    }

    private func ausfuehren() async {
        guard !sauber.isEmpty, !laeuft else { return }
        laeuft = true
        fehler = nil
        do {
            try await aktion(sauber)
            dismiss()
        } catch {
            fehler = Session.text(error)
        }
        laeuft = false
    }
}

// MARK: - Eine Filmreihe

/// Die Filme einer Reihe, in ihrer Reihenfolge. Ein Klick öffnet, wie auf
/// der Startseite auch, die Titelseite; ein langer Druck spielt sofort.
struct TVCollectionView: View {
    @Environment(Session.self) private var session
    let reiheId: String
    /// Der Name aus der Übersicht, damit der Titel nicht erst nach dem
    /// Laden erscheint.
    var name: String = ""

    @State private var reihe: Reihe?
    @State private var focused: Item?
    /// Ein fehlender Film hat den Fokus: dann steht oben seine Zeile.
    @State private var fokusFehlend: FehlenderFilm?
    @State private var playing: Abspielstart?
    @State private var error: String?
    @State private var wuensche = FehlendWuensche()

    var body: some View {
        ZStack(alignment: .topLeading) {
            TVBackdrop(item: focused ?? reihe?.items.first)

            ScrollView {
                VStack(alignment: .leading, spacing: 40) {
                    VStack(alignment: .leading, spacing: 12) {
                        Text(reihe?.name ?? name)
                            .font(.system(size: 62, weight: .bold)).lineLimit(2).minimumScaleFactor(0.7)
                        if let reihe {
                            // Eine Zeile: Mit der Herkunft („aus den NFO-Dateien
                            // (Sammlung aus Emby, Jellyfin oder Kodi)") brach sie
                            // um und liess „Kodi)" allein stehen — dann lieber
                            // etwas kleiner.
                            Text(reihe.unterzeile).font(.title3).foregroundStyle(Theme.label2)
                                .lineLimit(1).minimumScaleFactor(0.6)
                        }
                        if let overview = reihe?.overview, !overview.isEmpty {
                            Text(overview).font(.body).foregroundStyle(Theme.label2)
                                .lineLimit(4).frame(maxWidth: 1200, alignment: .leading)
                        }
                        if let fokusFehlend {
                            Text(zeile(fokusFehlend)).font(.title3).foregroundStyle(Theme.label2)
                                .lineLimit(1)
                        } else if let focused {
                            Text(zeile(focused)).font(.title3).foregroundStyle(Theme.label2)
                                .lineLimit(1)
                        }
                        if let schonDa = wuensche.schonDa {
                            TVSchonDaHinweis(itemId: schonDa.itemId, meldung: schonDa.meldung)
                        } else if let fehler = wuensche.fehler {
                            Text(fehler).foregroundStyle(Theme.bad)
                        }
                        if let error {
                            TVFehler(text: error) { await load() }
                        }
                    }
                    .padding(.top, 60)

                    // Wie im Browser: die Reihe von vorn, oder weiter mit
                    // dem ersten Film, der noch nicht gesehen ist.
                    if let reihe, let film = reihe.naechsterFilm {
                        Button {
                            playing = Abspielstart(item: film)
                        } label: {
                            Label(reihe.abspielText, systemImage: "play.fill")
                                .font(.title3.weight(.semibold))
                                .padding(.horizontal, 20)
                        }
                    }

                    // Alle Filme der Reihe, auch die fehlenden (blass, zu
                    // wünschen). Ein älterer Server schickt nur die vorhandenen.
                    if let reihe, !reihe.items.isEmpty || reihe.hatFehlende {
                        TVReiheFilme(eintraege: reihe.alleFilme(gewuenscht: wuensche.gewuenscht),
                                     wuensche: wuensche, focused: $focused,
                                     fokusFehlend: $fokusFehlend) { film in
                            tvKartenMenue(film, session: session) { playing = $0 }
                        }
                    }
                }
                .padding(.horizontal, 60)
                .padding(.bottom, 60)
            }
        }
        .task { await load() }
        .fullScreenCover(item: $playing) { s in
            TVPlayerView(item: s.item, vonVorn: s.vonVorn).environment(session)
        }
        // Zurück aus dem Player: Haken und „Weiter mit" auffrischen.
        .onChange(of: playing == nil) { _, zu in
            if zu { Task { await load() } }
        }
    }

    /// „Die Bucht 2 · 2022 · 1 Std. 58 Min." — welcher Film gerade den
    /// Fokus hat, denn die Überschrift ist die der Reihe.
    private func zeile(_ item: Item) -> String {
        [item.title, item.subtitleLine].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// „47 Ronin 2 · 2022 · Nicht vorhanden"
    private func zeile(_ film: FehlenderFilm) -> String {
        [film.titel, film.jahrText, film.hinweis].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    private func load() async {
        error = nil
        do { reihe = try await session.client.collection(reiheId) }
        catch { if !APIClient.istAbbruch(error) { self.error = Session.text(error) } }
    }
}

/// Die Filme einer Reihe auf dem Fernseher: vorhandene wie in jeder
/// Reihe, fehlende blass dazwischen — an ihrem Platz in der Reihenfolge.
/// Auch ein fehlender Film nimmt den Fokus an, damit man beim Durchblättern
/// nichts überspringt und oben liest, was mit ihm ist. Ein Klick wünscht
/// ihn; ist er schon gewünscht, tut der Klick nichts.
struct TVReiheFilme<Menu: View>: View {
    let eintraege: [ReihenEintrag]
    let wuensche: FehlendWuensche
    @Binding var focused: Item?
    @Binding var fokusFehlend: FehlenderFilm?
    @ViewBuilder var menu: (Item) -> Menu
    @Environment(Session.self) private var session
    @State private var fokusId: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("Filme").font(.title2.weight(.semibold))
            TVQuerReihe {
                LazyHStack(alignment: .top, spacing: 40) {
                    ForEach(eintraege) { eintrag in
                        karte(eintrag)
                            .onFocusChangeCompat { jetzt in
                                if jetzt {
                                    fokusId = eintrag.id
                                    switch eintrag {
                                    case .vorhanden(let item):
                                        focused = item
                                        fokusFehlend = nil
                                    case .fehlend(let film):
                                        fokusFehlend = film
                                    }
                                } else if fokusId == eintrag.id {
                                    fokusId = nil
                                    if fokusFehlend?.id == eintrag.id { fokusFehlend = nil }
                                }
                            }
                    }
                }
                .padding(.vertical, 24)
            }
        }
        .focusSection()
    }

    @ViewBuilder
    private func karte(_ eintrag: ReihenEintrag) -> some View {
        switch eintrag {
        case .vorhanden(let item):
            TVCard(item: item, vorschauAn: fokusId == item.id, menu: { menu(item) })
        case .fehlend(let film):
            Button {
                guard film.wunsch == nil else { return }
                Task { await wuensche.wuenschen(film, session: session) }
            } label: {
                TVFehlendLabel(film: film, laeuft: wuensche.laeuft.contains(film.tmdbId))
            }
            .buttonStyle(.card)
            .contextMenu {
                if film.wunsch == nil {
                    Button {
                        Task { await wuensche.wuenschen(film, session: session) }
                    } label: {
                        Label("Wünschen", systemImage: "plus")
                    }
                }
            }
        }
    }
}

/// Die Karte eines fehlenden Films: blasses Poster mit Hinweis, Titel und
/// darunter, was ein Klick tut („Wünschen") oder wie es um den Wunsch steht.
struct TVFehlendLabel: View {
    let film: FehlenderFilm
    let laeuft: Bool
    @Environment(\.tvKartenBreite) private var breite

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            FehlendPoster(film: film, breite: breite, hoehe: breite * 1.5, corner: 10)
            Text(film.titel).font(.body).foregroundStyle(Theme.label2).lineLimit(1)
                .tvKartenText(breite)
            Group {
                if let wunsch = film.wunsch {
                    Label(wunsch.text, systemImage: wunsch.abgelehnt ? "xmark.circle" : "checkmark.circle.fill")
                        .foregroundStyle(wunsch.abgelehnt ? Theme.label2 : Theme.good)
                } else if laeuft {
                    ProgressView()
                } else {
                    Label("Wünschen", systemImage: "plus.circle")
                        .foregroundStyle(Theme.label2)
                }
            }
            .font(.caption.weight(.medium))
            .lineLimit(1)
            .tvKartenText(breite)
        }
        .padding(.bottom, 14)
    }
}

// MARK: - Eine Sammlung

/// Eine eigene Sammlung: Name, Anzahl, Beschreibung, darunter ihre Titel
/// in der Reihenfolge, die die Verwaltung gewählt hat — Filme und Serien
/// gemischt. Zusammenstellen geht nur im Browser.
struct TVSammlungView: View {
    @Environment(Session.self) private var session
    let sammlungId: String
    /// Der Name aus der Übersicht, damit der Titel nicht erst nach dem
    /// Laden erscheint.
    var name: String = ""

    @State private var sammlung: Sammlung?
    @State private var focused: Item?
    @State private var playing: Abspielstart?
    @State private var error: String?

    var body: some View {
        ZStack(alignment: .topLeading) {
            TVBackdrop(item: focused ?? sammlung?.items.first)

            ScrollView {
                VStack(alignment: .leading, spacing: 40) {
                    VStack(alignment: .leading, spacing: 12) {
                        Text(sammlung?.name ?? name)
                            .font(.system(size: 62, weight: .bold)).lineLimit(2).minimumScaleFactor(0.7)
                        if let sammlung {
                            Text(sammlung.anzahlText).font(.title3).foregroundStyle(Theme.label2)
                        }
                        if let text = sammlung?.beschreibungText {
                            Text(text).font(.body).foregroundStyle(Theme.label2)
                                .lineLimit(4).frame(maxWidth: 900, alignment: .leading)
                        }
                        if let focused {
                            Text(zeile(focused)).font(.title3).foregroundStyle(Theme.label2)
                                .lineLimit(1)
                        }
                        if let error {
                            TVFehler(text: error) { await load() }
                        }
                    }
                    .padding(.top, 60)

                    if let sammlung, !sammlung.items.isEmpty {
                        TVRail(title: String(localized: "Titel", bundle: .bobcine, locale: .bobcine), items: sammlung.items, focused: $focused, menu: { titel in
                            tvKartenMenue(titel, session: session) { playing = $0 }
                        })
                    }
                }
                .padding(.horizontal, 60)
                .padding(.bottom, 60)
            }
        }
        .task { await load() }
        .fullScreenCover(item: $playing) { s in
            TVPlayerView(item: s.item, vonVorn: s.vonVorn).environment(session)
        }
        // Zurück aus dem Player: Haken auffrischen.
        .onChange(of: playing == nil) { _, zu in
            if zu { Task { await load() } }
        }
    }

    /// „Die Bucht 2 · 2022 · 1 Std. 58 Min." — welcher Titel gerade den
    /// Fokus hat, denn die Überschrift ist die der Sammlung.
    private func zeile(_ item: Item) -> String {
        [item.title, item.subtitleLine].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    private func load() async {
        error = nil
        do { sammlung = try await session.client.sammlung(sammlungId) }
        catch { if !APIClient.istAbbruch(error) { self.error = Session.text(error) } }
    }
}

// MARK: - Eine Liste

/// Was der Player bekommt, wenn eine Liste läuft. Eine eigene Kennung je
/// Start, damit derselbe Knopf auch zweimal hintereinander wirkt.
struct TVListenStart: Identifiable {
    let id = UUID()
    let items: [Item]
    let ab: Int
    let erstes: Item
}

/// Eine Liste: Name, wem sie gehört, ein grosses „Abspielen" und die
/// Titel. „Abspielen" spielt alles am Stück von vorn; ein Titel spielt
/// die Liste ab diesem Titel weiter. Ein langer Druck auf einen Titel
/// öffnet seine Seite oder nimmt ihn heraus.
///
/// Wem die Liste gehört, sieht darunter ihre Einstellungen: teilen,
/// umbenennen, löschen. Der Server prüft das ebenfalls — hier geht es nur
/// darum, niemandem Schalter zu zeigen, die nicht wirken.
struct TVPlaylistView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let listeId: String
    var name: String = ""

    @State private var liste: Liste?
    @State private var items: [Item] = []
    @State private var focused: Item?
    @State private var start: TVListenStart?
    @State private var zeige: Item?
    @State private var loading = true
    @State private var error: String?
    @State private var problem: String?
    @State private var confirmDelete = false

    private var darf: Bool { liste?.darfAendern == true }

    private var hatAbspielbares: Bool {
        items.contains { $0.kind == "movie" || $0.kind == "series" || $0.kind == "episode" }
    }

    var body: some View {
        ZStack(alignment: .topLeading) {
            TVBackdrop(item: focused ?? items.first)

            ScrollView {
                VStack(alignment: .leading, spacing: 40) {
                    VStack(alignment: .leading, spacing: 12) {
                        Text(liste?.name ?? name)
                            .font(.system(size: 62, weight: .bold)).lineLimit(2).minimumScaleFactor(0.7)
                        if let liste {
                            Text(subline(liste)).font(.title3).foregroundStyle(Theme.label2)
                        }
                        if let error {
                            TVFehler(text: error) { await load() }
                        } else if let problem {
                            Text(problem).foregroundStyle(Theme.bad)
                        } else if !loading && items.isEmpty {
                            Text("Diese Liste ist noch leer. Auf der Seite eines Titels legst du mit „Zur Liste“ etwas hierher.")
                                .font(.body).foregroundStyle(Theme.label2)
                                .frame(maxWidth: 900, alignment: .leading)
                        }
                    }
                    .padding(.top, 60)

                    if hatAbspielbares, let erstes = items.first {
                        Button {
                            start = TVListenStart(items: items, ab: 0, erstes: erstes)
                        } label: {
                            Label("Abspielen", systemImage: "play.fill")
                                .font(.title3.weight(.semibold))
                                .padding(.horizontal, 20)
                        }
                    }

                    if !items.isEmpty {
                        TVRail(title: String(localized: "Titel", bundle: .bobcine, locale: .bobcine), items: items, focused: $focused,
                               play: { item in starte(ab: item) }, ohneNeu: true,
                               menu: { item in
                            Button { zeige = item } label: {
                                Label("Titelseite", systemImage: "info.circle")
                            }
                            if darf {
                                Button(role: .destructive) {
                                    Task { await entfernen(item) }
                                } label: {
                                    Label("Aus der Liste nehmen", systemImage: "minus.circle")
                                }
                            }
                        })
                    }

                    if let liste, liste.meine {
                        einstellungen(liste)
                    }
                }
                .padding(.horizontal, 60)
                .padding(.bottom, 60)
            }
        }
        .task { await load() }
        // Zurück vom Umbenennen oder von einer Titelseite: der Name oder
        // die Titel können sich geändert haben.
        .onAppear { if !loading { Task { await load() } } }
        .fullScreenCover(item: $start) { s in
            TVPlayerView(item: s.erstes, liste: s.items, ab: s.ab).environment(session)
        }
        .navigationDestination(item: $zeige) { item in
            TVDetailView(itemId: item.id, vorschau: item)
        }
        .confirmationDialog("Liste löschen?", isPresented: $confirmDelete) {
            Button("Löschen", role: .destructive) { Task { await loeschen() } }
            Button("Abbrechen", role: .cancel) {}
        } message: {
            Text("Die Titel bleiben in der Mediathek. Nur die Liste verschwindet — auch für alle, die sie sehen.")
        }
    }

    // MARK: - Teile

    /// Nur für die Person, der die Liste gehört.
    private func einstellungen(_ liste: Liste) -> some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("Einstellungen").font(.title2.weight(.semibold))
            TVSchalterZeile(Text("Im Haushalt zeigen"), isOn: Binding(
                get: { liste.geteilt },
                // Wer die Liste wieder für sich behält, nimmt den anderen
                // auch das Mitschreiben — wie auf dem iPhone.
                set: { neu in Task { await aendern(geteilt: neu, gemeinsam: neu ? nil : false) } }))
            TVSchalterZeile(Text("Alle dürfen mitschreiben"), isOn: Binding(
                get: { liste.geteilt && liste.gemeinsam },
                set: { neu in Task { await aendern(geteilt: nil, gemeinsam: neu) } }))
            HStack(spacing: 24) {
                NavigationLink {
                    TVNameView(titel: String(localized: "Liste umbenennen", bundle: .bobcine, locale: .bobcine), vorgabe: liste.name, knopf: String(localized: "Speichern", bundle: .bobcine, locale: .bobcine)) { neu in
                        try await session.client.updatePlaylist(listeId, name: neu)
                    }
                } label: {
                    Label("Umbenennen", systemImage: "pencil")
                }
                Button(role: .destructive) {
                    confirmDelete = true
                } label: {
                    Label("Liste löschen", systemImage: "trash")
                }
            }
            Text("Im Haushalt sieht jedes Profil diese Liste — mit den Titeln, die es ohnehin sehen darf. Wer mitschreiben darf, kann Titel hinzufügen und herausnehmen.")
                .font(.caption).foregroundStyle(Theme.label2)
                .frame(maxWidth: 900, alignment: .leading)
        }
        .frame(maxWidth: 900, alignment: .leading)
    }

    private func subline(_ liste: Liste) -> String {
        if !liste.meine { return liste.anzahlText + " · " + String(localized: "von \(liste.von.name)", bundle: .bobcine, locale: .bobcine) }
        return liste.anzahlText + " · " + (liste.geteilt ? String(localized: "im Haushalt sichtbar", bundle: .bobcine, locale: .bobcine) : String(localized: "nur für dich", bundle: .bobcine, locale: .bobcine))
    }

    private func starte(ab item: Item) {
        guard let i = items.firstIndex(where: { $0.id == item.id }) else { return }
        start = TVListenStart(items: items, ab: i, erstes: item)
    }

    // MARK: - Laden und Ändern

    private func load() async {
        error = nil
        do {
            let fresh = try await session.client.playlist(listeId)
            liste = fresh
            items = fresh.items ?? []
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
    }

    private func entfernen(_ item: Item) async {
        problem = nil
        do { try await session.client.removeFromPlaylist(listeId, itemId: item.id) }
        catch { problem = Session.text(error) }
        await load()
    }

    private func aendern(geteilt: Bool?, gemeinsam: Bool?) async {
        problem = nil
        do { try await session.client.updatePlaylist(listeId, geteilt: geteilt, gemeinsam: gemeinsam) }
        catch { problem = Session.text(error) }
        await load()
    }

    private func loeschen() async {
        do {
            try await session.client.deletePlaylist(listeId)
            dismiss()
        } catch {
            problem = Session.text(error)
        }
    }
}
