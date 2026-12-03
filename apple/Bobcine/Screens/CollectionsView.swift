// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// MARK: - Alle Filmreihen

/// Die Filmreihen als Raster: je ein Poster, Name und Anzahl.
///
/// Welche Filme zu einer Reihe gehören, weiss der Server. Er schickt nur
/// Reihen, aus denen dieses Profil mindestens zwei Filme sehen darf —
/// darum muss hier nichts mehr gefiltert werden.
struct CollectionsView: View {
    @Environment(Session.self) private var session
    @State private var reihen: [Reihe] = []
    /// Die eigenen Sammlungen — oben umschaltbar, wie im Browser. Ein
    /// älterer Server kennt sie nicht; dann bleibt es bei den Reihen.
    @State private var sammlungen: [Sammlung] = []
    @State private var zeigtSammlungen = false
    @State private var loading = true
    @State private var error: String?

    private var columns: [GridItem] {
        [GridItem(.adaptive(minimum: Theme.posterWidth, maximum: 220), spacing: 18)]
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                if !sammlungen.isEmpty {
                    Picker("Filmreihen oder Sammlungen", selection: $zeigtSammlungen) {
                        Text("Filmreihen").tag(false)
                        Text("Sammlungen").tag(true)
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    .frame(maxWidth: 360)
                }
                if zeigtSammlungen {
                    SammlungenRaster(sammlungen: sammlungen)
                } else {
                    LazyVGrid(columns: columns, spacing: 24) {
                        ForEach(reihen) { reihe in
                            NavigationLink {
                                CollectionView(reiheId: reihe.id, name: reihe.name)
                            } label: {
                                CollectionCard(reihe: reihe)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }
            .padding(20)
        }
        .overlay {
            if !loading && error == nil && reihen.isEmpty && sammlungen.isEmpty {
                ContentUnavailableView("Noch keine Filmreihen",
                    systemImage: "square.stack",
                    description: Text("Sobald zwei Filme einer Reihe in der Mediathek liegen, erscheinen sie hier."))
            } else {
                Loading(loading: loading, error: error, retry: load)
            }
        }
        .navigationTitle(zeigtSammlungen ? String(localized: "Sammlungen", bundle: .bobcine, locale: .bobcine)
                                         : String(localized: "Filmreihen", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        error = nil
        do { reihen = try await session.client.collections() }
        catch { self.error = Session.text(error) }
        // Beiwerk: fehlen die Sammlungen (älterer Server), bleibt es still.
        sammlungen = (try? await session.client.sammlungen()) ?? []
        if sammlungen.isEmpty { zeigtSammlungen = false }
        else if reihen.isEmpty { zeigtSammlungen = true }
        loading = false
    }
}

/// Eine Reihe im Raster. Als Bild dient das Poster der Reihe selbst, sonst
/// das des ersten Films — das ist meist das, woran man sie wiedererkennt.
struct CollectionCard: View {
    @Environment(Session.self) private var session
    let reihe: Reihe
    @State private var url: URL?

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            Artwork(url: url, title: reihe.name)
                .frame(width: Theme.posterWidth, height: Theme.posterWidth / Theme.posterRatio)
            Text(reihe.name).font(.subheadline).lineLimit(1)
            Text(reihe.anzahlText).font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
        }
        .frame(width: Theme.posterWidth, alignment: .leading)
        .task(id: reihe.id) {
            url = await session.client.reiheBildURL(reihe, breite: Bildbreite.karte)
        }
    }
}

// MARK: - Ein fehlender Film

/// Ein Film der Reihe, der nicht in der Mediathek liegt: blasses Poster
/// mit Hinweis, Titel und Jahr, darunter „Wünschen" — oder, wenn schon
/// gewünscht, wie es um den Wunsch steht. Abspielen lässt er sich nicht,
/// und eine Titelseite hat er nicht.
struct FehlendKarte: View {
    let film: FehlenderFilm
    let wuensche: FehlendWuensche
    @Environment(Session.self) private var session

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            FehlendPoster(film: film, breite: Theme.posterWidth,
                          hoehe: Theme.posterWidth / Theme.posterRatio)
            Text(film.titel).font(.subheadline).foregroundStyle(Theme.label2).lineLimit(1)
            if !film.jahrText.isEmpty {
                Text(film.jahrText).font(.caption).foregroundStyle(Theme.label3).lineLimit(1)
            }
            if let wunsch = film.wunsch {
                Label(wunsch.text, systemImage: wunsch.abgelehnt ? "xmark.circle" : "checkmark.circle.fill")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(wunsch.abgelehnt ? Theme.label2 : Theme.good)
                    .lineLimit(1)
            } else {
                Button {
                    Task { await wuensche.wuenschen(film, session: session) }
                } label: {
                    if wuensche.laeuft.contains(film.tmdbId) {
                        ProgressView().controlSize(.small)
                    } else {
                        Label("Wünschen", systemImage: "plus")
                    }
                }
                .buttonStyle(QuietButtonStyle())
                .disabled(wuensche.laeuft.contains(film.tmdbId))
            }
        }
        .frame(width: Theme.posterWidth, alignment: .leading)
        .help(film.beschreibung ?? "")
        .accessibilityElement(children: .contain)
    }
}

// MARK: - Eine Filmreihe

/// Die Filme einer Reihe, in ihrer Reihenfolge. Ein Tipp öffnet die
/// gewohnte Titelseite.
struct CollectionView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    @Environment(\.abspielen) private var abspielen
    let reiheId: String
    /// Der Name aus der Übersicht, damit der Titel nicht erst nach dem
    /// Laden erscheint.
    var name: String = ""

    @State private var reihe: Reihe?
    @State private var loading = true
    @State private var error: String?
    @State private var confirmDissolve = false
    @State private var wuensche = FehlendWuensche()

    private var columns: [GridItem] {
        [GridItem(.adaptive(minimum: Theme.posterWidth, maximum: 220), spacing: 18)]
    }

    /// Nach einem Wunsch: „schon da" mit „Ansehen" oder ein Fehler.
    @ViewBuilder
    private var wunschMeldung: some View {
        if let schonDa = wuensche.schonDa {
            NavigationLink { DetailView(itemId: schonDa.itemId) } label: {
                HStack(spacing: 12) {
                    Label(schonDa.meldung, systemImage: "checkmark.circle.fill")
                        .font(.callout).foregroundStyle(Theme.good)
                    Text("Ansehen").font(.callout.weight(.medium)).foregroundStyle(Theme.accent)
                }
            }
            .buttonStyle(.plain)
        } else if let fehler = wuensche.fehler {
            Text(fehler).font(.callout).foregroundStyle(Theme.bad)
        }
    }

    var body: some View {
        ScrollView {
            if let reihe {
                VStack(alignment: .leading, spacing: 18) {
                    Text(reihe.unterzeile).font(.subheadline).foregroundStyle(Theme.label2)
                    // Wie im Browser: die Reihe von vorn, oder weiter mit
                    // dem ersten Film, der noch nicht gesehen ist.
                    if let film = reihe.naechsterFilm, let abspielen {
                        Button {
                            abspielen(Abspielstart(item: film))
                        } label: {
                            Label(reihe.abspielText, systemImage: "play.fill")
                        }
                        .buttonStyle(PrimaryButtonStyle())
                    }
                    if let overview = reihe.overview, !overview.isEmpty {
                        Text(overview).font(.body).lineSpacing(3)
                            .frame(maxWidth: 680, alignment: .leading)
                    }
                    wunschMeldung
                    // Alle Filme der Reihe in der Reihenfolge von TMDb —
                    // auch die, die nicht in der Mediathek liegen (blass,
                    // nicht abspielbar, aber zu wünschen). Ein älterer
                    // Server schickt nur die vorhandenen.
                    LazyVGrid(columns: columns, spacing: 24) {
                        ForEach(reihe.alleFilme(gewuenscht: wuensche.gewuenscht)) { eintrag in
                            switch eintrag {
                            case .vorhanden(let item):
                                NavigationLink { DetailView(itemId: item.id) } label: { PosterCard(item: item) }
                                    .buttonStyle(.plain)
                                    .titelMenue(item)
                            case .fehlend(let film):
                                FehlendKarte(film: film, wuensche: wuensche)
                            }
                        }
                    }
                }
                .padding(20)
            }
        }
        .overlay { Loading(loading: loading, error: error, retry: load) }
        .navigationTitle(reihe?.name ?? name)
        .toolbar {
            // Auflösen dürfen Besitzer und Mitverwalter — sie pflegen die
            // Mediathek. Das gehört zur Verwaltung, also nur am Mac; für
            // alle anderen bleibt der Platz leer.
            // Das `if` steht ausserhalb des ToolbarItem: ein leeres Item in
            // der Leiste liess am iPhone die Navigationsleiste beim Öffnen
            // der Reihe endlos neu auslegen (Hauptfaden voll, Rundgang im
            // Simulator lief in die Zeitüberschreitung).
            if session.verwaltungHier {
                ToolbarItem(placement: .primaryAction) {
                    Menu {
                        Button("Reihe auflösen", role: .destructive) { confirmDissolve = true }
                    } label: {
                        Label("Mehr", systemImage: "ellipsis.circle")
                    }
                }
            }
        }
        .confirmationDialog("Reihe auflösen?", isPresented: $confirmDissolve) {
            Button("Auflösen", role: .destructive) {
                Task { await dissolve() }
            }
        } message: {
            Text("Die Filme bleiben in der Mediathek. Es verschwindet nur die Gruppierung.")
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        error = nil
        do { reihe = try await session.client.collection(reiheId) }
        catch { self.error = Session.text(error) }
        loading = false
    }

    private func dissolve() async {
        do {
            // Über `verwaltet`: ist die Verwaltung gesperrt, kommt erst
            // der Entsperr-Dialog, dann läuft es weiter.
            try await session.verwaltet { try await session.client.adminDissolveCollection(reiheId) }
            dismiss()
        } catch {
            self.error = Session.text(error)
        }
    }
}
