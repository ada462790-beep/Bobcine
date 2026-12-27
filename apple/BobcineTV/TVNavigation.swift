// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Die Leiste oben, wie in der TV-App von Apple: ein Reiter je Bereich,
// dieselben wie in der Seitenleiste des Browsers. Jeder Reiter hat seinen
// eigenen Stapel — die Menü-Taste führt darin zurück und, ganz oben
// angekommen, in die Leiste.
//
// Bewusst die klassische Leiste und nicht die Seitenleiste von tvOS 18:
// Bobcine läuft ab tvOS 17, und die Leiste oben kennt jeder vom Apple TV.
// Eine Verwaltung gibt es auf dem Fernseher nicht — die steht im Browser
// und auf dem Mac.

struct TVShell: View {
    @Environment(Session.self) private var session
    @State private var reiter: Reiter = TVShell.zuletzt

    /// Der zuletzt offene Reiter — damit ein Sprachwechsel, nach dem sich
    /// die App neu aufbaut, nicht auf die Startseite zurückspringt.
    private static var zuletzt: Reiter = .home
    private var merker: TVMerker { TVMerker.shared }

    // Sechs Punkte, nicht elf: eine Leiste, die breiter ist als der
    // Bildschirm, kennt auf dem Apple TV niemand, und der Fokus müsste
    // weit wandern. Was seltener gebraucht wird — Favoriten, Filmreihen,
    // Listen, Neuigkeiten, Wünsche, Geräte —, steht unter dem eigenen
    // Namen ganz rechts.
    enum Reiter: Hashable {
        case home, filme, serien, merkliste, suche, ich
    }

    var body: some View {
        TabView(selection: $reiter) {
            NavigationStack { TVHomeView() }
                .tabItem { Text("Startseite") }
                .tag(Reiter.home)
            NavigationStack { TVRasterView(kind: "movie", title: String(localized: "Filme", bundle: .bobcine, locale: .bobcine)) }
                .tabItem { Text("Filme") }
                .tag(Reiter.filme)
            NavigationStack { TVRasterView(kind: "series", title: String(localized: "Serien", bundle: .bobcine, locale: .bobcine)) }
                .tabItem { Text("Serien") }
                .tag(Reiter.serien)
            NavigationStack { TVMerklisteView() }
                .tabItem { Text("Merkliste") }
                .tag(Reiter.merkliste)
            NavigationStack { TVSucheView() }
                .tabItem { Label("Suchen", systemImage: "magnifyingglass") }
                .tag(Reiter.suche)
            NavigationStack { TVProfilView() }
                // „Ich" wie im Browser und auf Android, mit einem Punkt für
                // die eigenen ungelesenen Neuigkeiten — vorher stand hier
                // der Name mit „· 1", etwa „Admin · 1".
                // Ein Zähler (`badge`) kennt die Leiste des Apple TV nicht —
                // der Punkt am Symbol sagt dasselbe.
                .tabItem {
                    Label("Ich", systemImage: ungelesen > 0 ? "person.crop.circle.badge" : "person.crop.circle")
                        .accessibilityValue(ungelesen > 0 ? Text("\(ungelesen) ungelesen") : Text(""))
                }
                .tag(Reiter.ich)
        }
        .onChange(of: reiter) { Self.zuletzt = reiter }
        // Merken aus dem Menü einer Karte: klappt es nicht, steht es hier.
        .alert("Das hat nicht geklappt", isPresented: Binding(
            get: { merker.meldung != nil }, set: { if !$0 { merker.meldung = nil } })) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(merker.meldung ?? "")
        }
    }

    /// Ungelesene eigene Neuigkeiten. 0 zeigt kein Abzeichen.
    private var ungelesen: Int { session.me?.ungelesen ?? 0 }
}

// MARK: - Seitenkopf

/// Die grosse Überschrift einer Seite, darunter eine Zeile in Grau.
struct TVSeitenkopf: View {
    let titel: String
    var zeile: String? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(titel).font(.system(size: 62, weight: .bold)).lineLimit(2).minimumScaleFactor(0.7)
            if let zeile, !zeile.isEmpty {
                Text(zeile).font(.title3).foregroundStyle(Theme.label2)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// MARK: - Reihen und Karten

/// Eine Reihe zum Durchblättern mit links und rechts. Sie schneidet nichts
/// ab: Die Karte im Fokus wird grösser als ihr Platz — an einer
/// beschnittenen Reihe verlor die erste links ihre Kante und der Titel
/// seinen ersten Buchstaben („he Dark Knight"). Und die Reihe läuft bis an
/// den Bildrand, statt am Seitenrand mitten in einer Karte zu enden.
struct TVQuerReihe<Inhalt: View>: View {
    @ViewBuilder var inhalt: () -> Inhalt

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) { inhalt() }
            .scrollClipDisabled()
    }
}

/// Die Raster: sechs Karten nebeneinander, etwas schmaler als in den Reihen
/// (dort 260) — wie auf Android TV. Vorher fünf mit 85 Punkten Lücke. Die
/// Karten stehen links in ihrer Zelle: mittig begann die erste Spalte
/// 10 Punkte rechts vom Seitenrand.
enum TVRaster {
    static let karte: CGFloat = 236
    static let spalten = [GridItem(.adaptive(minimum: karte, maximum: karte + 8), spacing: 36, alignment: .topLeading)]
}

private struct TVKartenBreite: EnvironmentKey {
    static let defaultValue: CGFloat = 260
}

extension EnvironmentValues {
    /// Wie breit die Poster-Karten hier sind: 260 in den Reihen, in den
    /// Rastern `TVRaster.karte`.
    var tvKartenBreite: CGFloat {
        get { self[TVKartenBreite.self] }
        set { self[TVKartenBreite.self] = newValue }
    }
}

extension View {
    /// Eine Textzeile unter dem Bild einer Karte: so breit wie das Bild,
    /// mit Abstand zum Rand der Kartenfläche — bündig stiess die Schrift in
    /// deren runde Ecke.
    func tvKartenText(_ breite: CGFloat) -> some View {
        padding(.horizontal, 14).frame(width: breite, alignment: .leading)
    }
}

/// Der Haken auf einem gesehenen Titel, gross genug für drei Meter Abstand.
struct TVGesehenMarke: View {
    var body: some View {
        Image(systemName: "checkmark")
            .font(.system(size: 20, weight: .bold))
            .foregroundStyle(.black)
            .frame(width: 40, height: 40)
            .background(Circle().fill(.white))
            .padding(12)
            .accessibilityHidden(true)
    }
}

/// Der Balken unten im Bild: wie weit ein Titel geschaut ist.
struct TVBalken: View {
    let prozent: Double

    var body: some View {
        GeometryReader { geo in
            ZStack(alignment: .leading) {
                Rectangle().fill(Color.black.opacity(0.45))
                Rectangle().fill(Color.white)
                    .frame(width: geo.size.width * min(1, max(0, prozent / 100)))
            }
        }
        .frame(height: 6)
        .accessibilityHidden(true)
    }
}

// MARK: - Das Menü an einer Karte

/// Was ein langer Druck auf eine Karte anbietet: abspielen, von vorn,
/// merken — im Browser die Karte, die beim Drüberfahren aufklappt.
@MainActor
@ViewBuilder
func tvKartenMenue(_ item: Item, session: Session,
                   abspielen: @escaping (Abspielstart) -> Void) -> some View {
    if ["movie", "series", "episode"].contains(item.kind) {
        Button {
            abspielen(Abspielstart(item: item))
        } label: {
            Label(item.kind == "series" ? Titelseite.serieAbspielen(item) : Titelseite.abspielen(item),
                  systemImage: "play.fill")
        }
        if item.kind != "series", Titelseite.kannVonVorn(item) {
            Button {
                abspielen(Abspielstart(item: item, vonVorn: true))
            } label: {
                Label("Von vorn", systemImage: "backward.end")
            }
        }
    }
    if item.kind == "movie" || item.kind == "series" {
        // Über `TVMerker`: so heisst der Eintrag beim nächsten Öffnen
        // richtig, und ein Fehler wird gezeigt statt verschluckt.
        let gemerkt = TVMerker.shared.istGemerkt(item)
        Button {
            Task { await TVMerker.shared.umschalten(item, client: session.client) }
        } label: {
            Label(gemerkt ? "Aus der Merkliste" : "Merken",
                  systemImage: gemerkt ? "bookmark.fill" : "bookmark")
        }
    }
}

// MARK: - Raster aus Karten

/// Karten in Spalten, für Filme, Serien, Merkliste, Suche und Personen.
/// Ein Klick öffnet die Titelseite, ein langer Druck das Menü. Die Karte
/// im Fokus zeigt nach einer Sekunde ihre bewegte Vorschau.
struct TVPosterGrid: View {
    @Environment(Session.self) private var session
    let items: [Item]
    /// Wird für jede Karte gerufen, die erscheint — zum Nachladen.
    var erscheint: ((Item) -> Void)? = nil
    /// Ohne „Neu": Merkliste, Favoriten, Gesehen.
    var ohneNeu = false
    let abspielen: (Abspielstart) -> Void
    @State private var fokusId: String?

    private let spalten = TVRaster.spalten

    var body: some View {
        LazyVGrid(columns: spalten, alignment: .leading, spacing: 50) {
            ForEach(items) { item in
                TVCard(item: item, vorschauAn: fokusId == item.id, ohneNeu: ohneNeu,
                       menu: { tvKartenMenue(item, session: session, abspielen: abspielen) })
                    .onFocusChangeCompat { jetzt in
                        if jetzt { fokusId = item.id } else if fokusId == item.id { fokusId = nil }
                    }
                    .onAppear { erscheint?(item) }
            }
        }
        .environment(\.tvKartenBreite, TVRaster.karte)
    }
}

// MARK: - Runde Bilder für Personen

/// Ein rundes Bild über die eigene Bilderroute des Servers, sonst der
/// Anfangsbuchstabe — für die Besetzung und die Personen in der Suche.
struct TVRundBild: View {
    @Environment(Session.self) private var session
    let name: String
    /// Der Titel, an dem das Bild hängt, und die Bildart („cast03").
    let itemId: String?
    let art: String?
    var size: CGFloat = 150
    @State private var url: URL?

    var body: some View {
        ZStack {
            Circle().fill(Theme.fill)
            Text(String(name.prefix(1)).uppercased())
                .font(.system(size: size * 0.4, weight: .medium))
                .foregroundStyle(Theme.label2)
            if let url {
                MedienBild(url: url)
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .task(id: "\(itemId ?? "")|\(art ?? "")") {
            guard let itemId, let art else { url = nil; return }
            url = await session.client.artworkURL(itemId: itemId, kind: art)
        }
    }
}

/// Eine Person als Karte: rundes Bild, Name, darunter Rolle oder Anzahl.
/// Ein Klick öffnet „alles mit …".
struct TVPersonKarte: View {
    let name: String
    let zeile: String?
    let itemId: String?
    let art: String?

    var body: some View {
        NavigationLink {
            TVPersonView(name: name)
        } label: {
            VStack(spacing: 12) {
                TVRundBild(name: name, itemId: itemId, art: art, size: 150)
                // Zwei Zeilen: „Darsteller Z…" nach zwölf Zeichen sagte
                // niemandem, wer gemeint ist.
                Text(name).font(.callout.weight(.medium)).lineLimit(2)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                if let zeile, !zeile.isEmpty {
                    Text(zeile).font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
                }
            }
            .frame(width: 230)
            .padding(.vertical, 12)
        }
        .buttonStyle(.borderless)
        .accessibilityLabel("Alles mit \(name)")
    }
}

/// Die Bildart aus einem Pfad wie /api/v1/art/{id}/cast03.
func tvBildArt(_ pfad: String?) -> String? {
    guard let pfad, let letzte = pfad.split(separator: "/").last, !letzte.isEmpty else { return nil }
    return String(letzte)
}
