// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Die Suche.
//
// Der Server deutet die Eingabe: „Komödie 90er" wird zu Genre und Jahren,
// „Filme mit Tom Hanks" zu einer Person. Die Seite zeigt oben Filmreihen
// und Sammlungen, deren Name passt, dann die Personen, die zur Eingabe passen, darunter Genres als Chips, darunter
// die Titel — und sagt, wie gesucht wurde („12 Treffer · mit Tom Hanks").
// Die Web-App macht es genauso (app.js: viewSearch, viewPerson).

/// Der Platzhalter im Suchfeld — überall derselbe.
let suchPlatzhalter: LocalizedStringKey = "Titel, Schauspieler, Genre, Jahr …"

/// Die Ergebnisse zu einer Eingabe. Steht in den Ansichten, die ein
/// Suchfeld haben, anstelle ihres gewöhnlichen Inhalts.
struct SuchErgebnisse: View {
    @Environment(Session.self) private var session
    let query: String
    /// „Meintest du …?" setzt die Eingabe neu.
    var neueSuche: ((String) -> Void)? = nil
    /// Ein Treffer wurde geöffnet: Dann zählt die Eingabe als Suche.
    var geoeffnet: (() -> Void)? = nil

    @State private var ergebnis: Suchergebnis?
    @State private var loading = false
    @State private var error: String?
    @State private var geladenFuer = ""
    /// Was gewünscht wurde — der Knopf wird danach zur Bestätigung.
    @State private var gewuenscht: String?
    @State private var wunschFehler: String?
    /// Die Rückmeldung des Servers: neu, schon eigen oder angeschlossen.
    @State private var wunschMeldung: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 22) {
            // Beim Tippen bleiben die letzten Treffer stehen, bis die neuen
            // da sind — statt bei jeder Taste eine Ladeanzeige (wie im
            // Browser). „Nichts gefunden" gilt nur für die aktuelle Eingabe.
            if let ergebnis, geladenFuer == query.trimmingCharacters(in: .whitespacesAndNewlines) || !ergebnis.leer {
                if ergebnis.hatReihenOderSammlungen {
                    ReihenUndSammlungenReihe(reihen: ergebnis.reihen ?? [], sammlungen: ergebnis.sammlungen ?? [],
                                             geoeffnet: geoeffnet)
                }
                if let personen = ergebnis.personen, !personen.isEmpty {
                    PersonenReihe(personen: personen, geoeffnet: geoeffnet)
                }
                if let genres = ergebnis.genres, !genres.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(genres, id: \.self) { genre in
                                NavigationLink {
                                    GenreView(kind: "movie", genre: genre).onAppear { geoeffnet?() }
                                } label: {
                                    Text(genre)
                                        .font(.subheadline.weight(.medium))
                                        .foregroundStyle(Theme.label)
                                        .padding(.horizontal, 14).padding(.vertical, 7)
                                        .background(Capsule().fill(Theme.fill))
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.horizontal, Theme.seitenRand)
                    }
                }
                // Kein genauer Treffer, aber ein naher: der Server hat mit
                // der nächsten Schreibweise gesucht und sagt, mit welcher.
                if let meintest = ergebnis.meintestText {
                    HStack(spacing: 4) {
                        Text("Meintest du")
                        Button {
                            neueSuche?(meintest)
                        } label: {
                            Text(verbatim: "„\(meintest)“?")
                        }
                        .buttonStyle(.plain)
                        .foregroundStyle(Theme.accent)
                        .disabled(neueSuche == nil)
                    }
                    .font(.body)
                    .padding(.horizontal, Theme.seitenRand)
                }
                if !ergebnis.items.isEmpty {
                    // „Filme und Serien · 2 Treffer" — wie im Browser.
                    (Text("Filme und Serien").font(.title3.weight(.semibold))
                     + Text(verbatim: " · " + ergebnis.trefferzeile).font(.subheadline).foregroundStyle(Theme.label2))
                        .accessibilityAddTraits(.isHeader)
                        .padding(.horizontal, Theme.seitenRand)
                    PosterRaster(items: ergebnis.items, geoeffnet: geoeffnet)
                        .padding(.horizontal, Theme.seitenRand)
                    folgenReihe(ergebnis.folgen ?? [])
                } else if !(ergebnis.folgen ?? []).isEmpty {
                    folgenReihe(ergebnis.folgen ?? [])
                } else if !ergebnis.leer {
                    Text(ergebnis.deutung?.gedeutet == true
                         ? "Kein Titel passt genau — gesucht wurde \(ergebnis.deutung?.beschreibung ?? "")."
                         : "Kein Titel passt genau — aber die Personen und Genres oben.")
                        .font(.callout).foregroundStyle(Theme.label2)
                        .padding(.horizontal, Theme.seitenRand)
                } else {
                    nichtsGefunden
                }
            } else if let error {
                ContentUnavailableView {
                    Label("Das hat nicht geklappt", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(error)
                }
            } else {
                ProgressView().controlSize(.large)
                    .frame(maxWidth: .infinity)
                    .padding(.top, 60)
            }
        }
        .padding(.bottom, 40)
        // Kurz warten, bis nicht mehr getippt wird — sonst geht jede Taste
        // als Anfrage an den Server.
        .task(id: query) {
            try? await Task.sleep(for: .milliseconds(300))
            if Task.isCancelled { return }
            await load()
        }
    }

    /// Folgen, deren Titel passt — als breite Karten; ein Tipp spielt ab.
    @ViewBuilder
    private func folgenReihe(_ folgen: [Item]) -> some View {
        if !folgen.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                Text("Folgen").font(.title3.weight(.semibold)).padding(.horizontal, Theme.seitenRand)
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: Theme.railSpacing) {
                        ForEach(folgen) { folge in
                            WeiterKarte(item: folge, breit: true, geoeffnet: geoeffnet)
                        }
                    }
                    .padding(.horizontal, Theme.seitenRand)
                }
            }
            .padding(.top, 8)
        }
    }

    /// Nichts gefunden: der Wunsch ist nur einen Tipp entfernt — wie im
    /// Browser geht er gleich an den Besitzer, ohne Umweg.
    private var nichtsGefunden: some View {
        let eingabe = query.trimmingCharacters(in: .whitespacesAndNewlines)
        return VStack(alignment: .leading, spacing: 10) {
            Text("Keine Treffer für „\(eingabe)“")
                .font(.title3.weight(.semibold))
            Text("Prüf die Schreibweise oder versuch es mit einem anderen Wort.")
                .font(.callout).foregroundStyle(Theme.label2)
            if gewuenscht == eingabe, let wunschMeldung {
                Label(wunschMeldung, systemImage: "checkmark.circle.fill")
                    .font(.callout.weight(.medium)).foregroundStyle(Theme.good)
            } else {
                Button("„\(eingabe)“ wünschen") { Task { await wuenschen(eingabe) } }
                    .buttonStyle(PrimaryButtonStyle())
            }
            Text("Der Besitzer sieht den Wunsch und sonst nichts.")
                .font(.caption).foregroundStyle(Theme.label2)
            if let wunschFehler {
                Text(wunschFehler).font(.caption).foregroundStyle(Theme.bad)
            }
        }
        .frame(maxWidth: 460, alignment: .leading)
        .padding(.horizontal, Theme.seitenRand)
    }

    private func wuenschen(_ titel: String) async {
        wunschFehler = nil
        do {
            let w = try await session.client.wish(title: titel)
            wunschMeldung = w.rueckmeldung
            gewuenscht = titel
        } catch {
            wunschFehler = Session.text(error)
        }
    }

    private func load() async {
        let eingabe = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !eingabe.isEmpty else { return }
        error = nil
        do {
            let neu = try await session.client.search(eingabe)
            if Task.isCancelled { return }
            ergebnis = neu
            geladenFuer = eingabe
        } catch {
            if Task.isCancelled { return }
            self.error = Session.text(error)
        }
    }
}

/// Die Personen oben in der Suche: rund, Bild oder Anfangsbuchstabe,
/// Name, „3 Titel". Ein Tipp öffnet „alles mit …".
struct PersonenReihe: View {
    let personen: [PersonTreffer]
    var geoeffnet: (() -> Void)? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Personen").font(.title3.weight(.semibold)).padding(.horizontal, Theme.seitenRand)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 16) {
                    ForEach(personen) { person in
                        NavigationLink { PersonView(name: person.name).onAppear { geoeffnet?() } } label: {
                            VStack(spacing: 6) {
                                PersonBild(person: person, size: 76)
                                Text(person.name)
                                    .font(.caption.weight(.medium))
                                    .lineLimit(1)
                                Text(person.anzahlText)
                                    .font(.caption2).foregroundStyle(Theme.label2)
                            }
                            .frame(width: 92)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, Theme.seitenRand)
            }
        }
    }
}

/// Das runde Bild einer Person — oder ihr Anfangsbuchstabe, wenn es
/// keins gibt. Das Bild kommt über die eigene Bilderroute des Servers.
struct PersonBild: View {
    @Environment(Session.self) private var session
    let person: PersonTreffer
    var size: CGFloat = 76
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
        .task {
            // `bild` ist ein Pfad wie /api/v1/art/{id}/cast03 — die Art
            // steht hinter dem letzten Schrägstrich.
            guard let bild = person.bild, let itemId = person.itemId,
                  let art = bild.split(separator: "/").last else { url = nil; return }
            url = await session.client.artworkURL(itemId: itemId, kind: String(art))
        }
    }
}

/// Die Personenseite: oben Foto, Lebensdaten, Biografie und
/// Quellen, darunter die Titel, in denen die Person mitspielt — soweit das
/// Profil sie sehen darf. Wie im Browser (app.js: viewPerson).
///
/// Kennt der Server die Person nicht (404) oder ist TMDb nicht
/// eingerichtet, bleibt es beim Namen und den Titeln — die Seite soll
/// deswegen nicht scheitern.
struct PersonView: View {
    @Environment(Session.self) private var session
    let name: String

    @State private var items: [Item] = []
    @State private var info: PersonInfo?
    @State private var bild: URL?
    @State private var bioGanz = false
    @State private var loading = true
    @State private var error: String?
    /// Weitere Filme und Serien (Issue #9) — nil, solange nichts da ist
    /// oder der Server den Aufruf nicht kennt.
    @State private var filmografie: Filmografie?
    @State private var alleWeiteren = false
    @State private var wuensche = FilmografieWuensche()
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var breite
    private var schmal: Bool { breite == .compact }
    #else
    private var schmal: Bool { false }
    #endif

    /// Ab dieser Länge wird die Biografie auf sechs Zeilen gekürzt — etwa
    /// so viel, wie auf dem iPhone in sechs Zeilen passt.
    private static let kurzBis = 320

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                if let info {
                    kopf(info)
                } else if !loading {
                    foto.padding(.horizontal, Theme.seitenRand)
                }
                if !weitere.isEmpty {
                    Text("In der Mediathek")
                        .font(.title3.weight(.semibold))
                        .padding(.horizontal, Theme.seitenRand)
                }
                Text(alleTitel.count == 1 ? "1 Titel in deiner Mediathek" : "\(alleTitel.count) Titel in deiner Mediathek")
                    .font(.subheadline).foregroundStyle(Theme.label2)
                    .padding(.horizontal, Theme.seitenRand)
                PosterRaster(items: alleTitel)
                    .padding(.horizontal, Theme.seitenRand)
                if !weitere.isEmpty { weitereBereich }
            }
            .padding(.top, 8)
            .padding(.bottom, 40)
        }
        .overlay { Loading(loading: loading, error: error, empty: items.isEmpty && info == nil, retry: load) }
        // Derselbe Grund wie Startseite und „Ich" — in „Hell" war diese Seite
        // weiss, die anderen hellgrau.
        .background(Theme.background)
        .navigationTitle(name)
        .kleinerTitel()
        .task { await load() }
    }

    /// Die Titel der Mediathek — dazu Titel der Filmografie, die da sind,
    /// bei denen die Person aber in der gespeicherten Besetzung fehlt.
    private var alleTitel: [Item] {
        let da = Set(items.map(\.id))
        var dazu: [Item] = []
        var schon = da
        for item in filmografie?.vorhanden ?? [] where !schon.contains(item.id) {
            schon.insert(item.id)
            dazu.append(item)
        }
        return items + dazu
    }

    /// Was laut TMDb fehlt — mit den Wünschen seit dem Laden.
    private var weitere: [FilmografieTitel] {
        (filmografie?.fehlend ?? []).map { t in wuensche.gewuenscht[t.id].map { t.mit(wunsch: $0) } ?? t }
    }

    /// Bei langen Filmografien zuerst so viele, darunter „Alle anzeigen".
    private static let weitereZuerst = 20

    private var weitereBereich: some View {
        let liste = weitere
        let gezeigt = alleWeiteren ? liste : Array(liste.prefix(Self.weitereZuerst))
        return VStack(alignment: .leading, spacing: 14) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Weitere Filme und Serien")
                    .font(.title3.weight(.semibold))
                Text("Laut TMDb — nicht in deiner Mediathek")
                    .font(.subheadline).foregroundStyle(Theme.label2)
            }
            if let fehler = wuensche.fehler {
                Text(fehler).font(.footnote).foregroundStyle(Theme.label2)
            }
            KartenRaster(daten: gezeigt) { titel, breite in
                FilmografieKarte(titel: titel, wuensche: wuensche, breite: breite)
            }
            if gezeigt.count < liste.count {
                Button("Alle \(liste.count) anzeigen") { alleWeiteren = true }
                    .buttonStyle(QuietButtonStyle())
            }
        }
        .padding(.horizontal, Theme.seitenRand)
        .padding(.top, 14)
    }

    /// Foto links, daneben Daten und Text; auf dem schmalen iPhone bricht
    /// es um, damit die Biografie nicht in einer Spalte von zwei Wörtern
    /// steht.
    private func kopf(_ info: PersonInfo) -> some View {
        let anordnung = schmal
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 16))
            : AnyLayout(HStackLayout(alignment: .top, spacing: 22))
        return anordnung {
            foto
            angaben(info).frame(maxWidth: 680, alignment: .leading)
        }
        .padding(.horizontal, Theme.seitenRand)
        .padding(.bottom, 8)
    }

    @ViewBuilder
    private var foto: some View {
        if let bild {
            Artwork(url: bild, title: "", corner: 16)
                .frame(width: 150, height: 200)
                .accessibilityHidden(true)
        } else {
            // Ohne Bild ein Kreis mit Initialen — wie bei der Besetzung und
            // im Browser („Leonardo DiCaprio" → „LD").
            ZStack {
                Circle().fill(Theme.fill)
                Text(verbatim: Self.initialen(name))
                    .font(.system(size: 44, weight: .medium))
                    .foregroundStyle(Theme.label2)
            }
            .frame(width: 120, height: 120)
            .accessibilityHidden(true)
        }
    }

    /// „Leonardo DiCaprio" → „LD", „Cher" → „C".
    static func initialen(_ name: String) -> String {
        let worte = name.split(whereSeparator: { $0.isWhitespace })
        guard let erstes = worte.first?.first else { return "?" }
        var text = String(erstes)
        if worte.count > 1, let letztes = worte.last?.first { text.append(letztes) }
        return text.uppercased()
    }

    private func angaben(_ info: PersonInfo) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            if !info.lebensdaten.isEmpty {
                Text(info.lebensdaten).font(.subheadline).foregroundStyle(Theme.label2)
            }
            if let bio = info.biografie {
                Text(bio)
                    .font(.body).lineSpacing(3)
                    .lineLimit(bioGanz ? nil : 6)
                    .textSelection(.enabled)
                if !bioGanz, bio.count > Self.kurzBis {
                    Button("Mehr lesen") { bioGanz = true }
                        .buttonStyle(.plain)
                        .font(.subheadline.weight(.medium))
                        .foregroundStyle(Theme.accent)
                }
            }
            if !info.quellenText.isEmpty || info.bioNichtDeutsch {
                Text(quellenZeile(info))
                    .font(.caption).foregroundStyle(Theme.label2)
                    .tint(Theme.accent)
            }
        }
    }

    /// „Quelle: TMDb, Wikipedia · Biografie nur auf Englisch verfügbar" —
    /// die Namen als Links, aber nur bei http und https (`PersonQuelle.link`).
    private func quellenZeile(_ info: PersonInfo) -> AttributedString {
        var zeile = AttributedString()
        let quellen = (info.quellen ?? []).filter { !$0.name.isEmpty }
        if !quellen.isEmpty {
            zeile += AttributedString("Quelle: ")
            for (i, q) in quellen.enumerated() {
                if i > 0 { zeile += AttributedString(", ") }
                var teil = AttributedString(q.name)
                if let link = q.link { teil.link = link }
                zeile += teil
            }
        }
        if info.bioNichtDeutsch {
            if !quellen.isEmpty { zeile += AttributedString(" · ") }
            zeile += AttributedString(String(localized: "Biografie nur auf Englisch verfügbar", bundle: .bobcine, locale: .bobcine))
        }
        return zeile
    }

    private func load() async {
        error = nil
        // Die Angaben zur Person sind Beiwerk: fehlen sie, zählen nur die
        // Titel. Beides zugleich holen; der Client ist ein Actor und darf
        // aus der Nebenaufgabe heraus benutzt werden.
        let client = session.client
        let wer = name
        async let angaben = try? client.person(wer)
        async let filmo = try? client.filmografie(wer)
        do { items = try await session.client.items(person: name, sort: "title", limit: 200) }
        catch { if !APIClient.istAbbruch(error) { self.error = Session.text(error) } }
        if let neu = await angaben {
            info = neu
            bild = await session.client.personBildURL(neu)
        }
        loading = false
        // Beim ersten Öffnen fragt der Server TMDb — das kann dauern; die
        // Titel stehen schon da.
        filmografie = await filmo
    }
}

/// Wünsche aus der Filmografie: angelegt (dann steht sofort „Gewünscht"
/// da), unterwegs oder gescheitert — je „art:kennung".
@MainActor @Observable
final class FilmografieWuensche {
    var gewuenscht: [String: WunschStand] = [:]
    var laeuft: Set<String> = []
    var fehler: String?

    func wuenschen(_ titel: FilmografieTitel, session: Session) async {
        guard !laeuft.contains(titel.id) else { return }
        laeuft.insert(titel.id)
        defer { laeuft.remove(titel.id) }
        fehler = nil
        do {
            let w = try await session.client.wish(filmografie: titel)
            gewuenscht[titel.id] = WunschStand(w)
        } catch {
            fehler = Session.text(error)
        }
    }
}

/// Ein fehlender Titel der Filmografie: blasses Poster wie bei einer
/// Reihe, Titel, Jahr, Rolle, darunter „Wünschen" oder der Stand des
/// Wunschs. Abspielen lässt er sich nicht.
struct FilmografieKarte: View {
    let titel: FilmografieTitel
    let wuensche: FilmografieWuensche
    /// So breit wie die Karten daneben im Raster.
    var breite: CGFloat = Theme.posterWidth
    @Environment(Session.self) private var session

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            FehlendPoster(film: titel.film, breite: breite,
                          hoehe: (breite / Theme.posterRatio).rounded())
            Text(titel.film.titel).font(.subheadline).foregroundStyle(Theme.label2).lineLimit(1)
            if !titel.film.jahrText.isEmpty {
                Text(titel.film.jahrText).font(.caption).foregroundStyle(Theme.label3).lineLimit(1)
            }
            if !titel.rollenZeile.isEmpty {
                Text(titel.rollenZeile).font(.caption).foregroundStyle(Theme.label3).lineLimit(1)
            }
            if let wunsch = titel.film.wunsch {
                Label(wunsch.text, systemImage: wunsch.abgelehnt ? "xmark.circle" : "checkmark.circle.fill")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(wunsch.abgelehnt ? Theme.label2 : Theme.good)
                    .lineLimit(1)
            } else {
                Button {
                    Task { await wuensche.wuenschen(titel, session: session) }
                } label: {
                    if wuensche.laeuft.contains(titel.id) {
                        ProgressView().controlSize(.small)
                    } else {
                        Label("Wünschen", systemImage: "plus")
                    }
                }
                .buttonStyle(QuietButtonStyle())
                .disabled(wuensche.laeuft.contains(titel.id))
            }
        }
        .frame(width: breite, alignment: .leading)
        .help(titel.film.beschreibung ?? "")
        .accessibilityElement(children: .contain)
    }
}

/// Alle Filme eines Genres — hinter den Chips in der Suche. Wie im
/// Browser das Raster „Filme" mit diesem Genre gewählt; die anderen
/// Genres stehen daneben zum Wechseln.
struct GenreView: View {
    let kind: String
    let genre: String

    var body: some View {
        BrowseView(kind: kind, title: kind == "series" ? String(localized: "Serien", bundle: .bobcine, locale: .bobcine) : String(localized: "Filme", bundle: .bobcine, locale: .bobcine), startGenre: genre)
    }
}

// MARK: - Die Suche als eigener Reiter

/// Der Reiter „Suchen": das Suchfeld, und solange nichts drinsteht, die
/// letzten Suchen und Empfehlungen.
/// Am Mac kommt man mit ⌘F hierher — dann soll man gleich tippen können.
/// Das Feld lässt sich erst ab macOS 15 und iOS 18 in den Fokus setzen;
/// davor bleibt es beim Wechsel zur Suche.
private struct SuchfeldFokus: ViewModifier {
    @FocusState private var fokus: Bool

    func body(content: Content) -> some View {
        #if os(macOS)
        if #available(macOS 15, *) {
            content
                .searchFocused($fokus)
                .onAppear { fokus = true }
                .onReceive(NotificationCenter.default.publisher(for: .bobcineSuchen)) { _ in fokus = true }
        } else {
            content
        }
        #else
        content
        #endif
    }
}

struct SuchenView: View {
    @Environment(Session.self) private var session
    @State private var search = ""
    @State private var verlauf = Suchverlauf()
    /// „Empfohlen" — aus den Reihen der Startseite.
    @State private var empfohlen: [Item] = []

    private var eingabe: String { search.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var sucht: Bool { !eingabe.isEmpty }

    var body: some View {
        ScrollView {
            if sucht {
                SuchErgebnisse(query: search, neueSuche: { search = $0 }, geoeffnet: merken)
                    .padding(.top, 8)
            } else {
                leer
            }
        }
        #if os(iOS)
        .scrollDismissesKeyboard(.immediately)
        #endif
        .searchable(text: $search, placement: suchfeldOrt, prompt: suchPlatzhalter)
        // Die Eingabetaste (am iPhone „Suchen") zählt als Suche.
        .onSubmit(of: .search) { merken() }
        .modifier(SuchfeldFokus())
        // Derselbe Grund wie Startseite und „Ich" — in „Hell" war diese Seite
        // weiss, die anderen hellgrau.
        .background(Theme.background)
        .navigationTitle(String(localized: "Suchen", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
        .task(id: session.me?.account.id) {
            verlaufLaden()
            await empfehlungenLaden()
        }
    }

    /// Solange nichts im Feld steht: was zuletzt gesucht wurde, Empfehlungen,
    /// und „Sitzung beitreten".
    private var leer: some View {
        VStack(alignment: .leading, spacing: 30) {
            // Was alles geht — immer gleich unter dem Feld.
            Text("Auch „Komödie 2019“, „Filme mit Tom Hanks“ oder „Thriller 80er“.")
                .font(.subheadline).foregroundStyle(Theme.label2)
                .fixedSize(horizontal: false, vertical: true)
            if !verlauf.leer {
                ZuletztGesucht(verlauf: verlauf, suchen: { search = $0 }, entfernen: entfernen, leeren: leeren)
            }
            if !empfohlen.isEmpty {
                EmpfohlenListe(items: empfohlen)
            }
            // Gemeinsam schauen: mit dem Code eines anderen Geräts (Zusammen.swift).
            ZusammenBeitretenKnopf()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, Theme.seitenRand)
        .padding(.top, 14)
        .padding(.bottom, 40)
    }

    // MARK: Verlauf

    private var konto: (server: String, konto: String)? {
        guard let server = session.aktiverServer?.id, let me = session.me else { return nil }
        return (server, me.account.id)
    }

    private func verlaufLaden() {
        guard let k = konto else { verlauf = Suchverlauf(); return }
        verlauf = SuchverlaufSpeicher.laden(serverId: k.server, accountId: k.konto)
    }

    private func sichern() {
        guard let k = konto else { return }
        SuchverlaufSpeicher.sichern(verlauf, serverId: k.server, accountId: k.konto)
    }

    private func merken() {
        guard sucht else { return }
        verlauf.merken(eingabe)
        sichern()
    }

    private func entfernen(_ text: String) {
        withAnimation { verlauf.entfernen(text) }
        sichern()
    }

    private func leeren() {
        withAnimation { verlauf.leeren() }
        sichern()
    }

    private func empfehlungenLaden() async {
        guard let rows = try? await session.client.home().rows else { return }
        empfohlen = Startseite.empfohlen(rows)
    }

    /// Auf iPhone und iPad steht das Feld fest oben, statt sich beim
    /// Scrollen wegzuschieben.
    private var suchfeldOrt: SearchFieldPlacement {
        #if os(iOS)
        .navigationBarDrawer(displayMode: .always)
        #else
        .automatic
        #endif
    }
}

/// „Zuletzt gesucht": ein Tipp sucht noch einmal, das × nimmt einen Eintrag
/// weg, „Verlauf löschen" alle. Bleibt auf diesem Gerät (Suchverlauf.swift).
private struct ZuletztGesucht: View {
    let verlauf: Suchverlauf
    let suchen: (String) -> Void
    let entfernen: (String) -> Void
    let leeren: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .firstTextBaseline) {
                Text("Zuletzt gesucht").font(.title3.weight(.semibold))
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: 12)
                Button(action: leeren) {
                    Text("Verlauf löschen")
                        .font(.subheadline)
                        .foregroundStyle(Theme.label2)
                        .frame(minHeight: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
            ForEach(verlauf.eintraege, id: \.self) { text in
                zeile(text)
                if text != verlauf.eintraege.last { Divider().overlay(Theme.hairline) }
            }
        }
        // Über die ganze Breite, wie das Suchfeld darüber und „Empfohlen"
        // darunter — an iPad und Mac endete die Liste sonst mitten auf der Seite.
    }

    private func zeile(_ text: String) -> some View {
        HStack(spacing: 0) {
            Button { suchen(text) } label: {
                HStack(spacing: 14) {
                    Image(systemName: "clock.arrow.circlepath")
                        .foregroundStyle(Theme.label2)
                        .accessibilityHidden(true)
                    Text(verbatim: text).lineLimit(1)
                    Spacer(minLength: 0)
                }
                .frame(minHeight: 46)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint("Noch einmal suchen")
            Button { entfernen(text) } label: {
                Image(systemName: "xmark")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.label2)
                    .frame(width: 44, height: 46)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .padding(.trailing, -14)
            .accessibilityLabel("\(text) aus dem Verlauf entfernen")
        }
    }
}

/// „Empfohlen": niedrige Zeilen mit Standbild und Titel — ein Tipp öffnet
/// die Titelseite, das Dreieck spielt gleich ab. Auf breiten Bildschirmen
/// zwei nebeneinander.
private struct EmpfohlenListe: View {
    let items: [Item]
    private let spalten = [GridItem(.adaptive(minimum: 320), spacing: 24, alignment: .top)]

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Empfohlen").font(.title3.weight(.semibold))
                .accessibilityAddTraits(.isHeader)
            LazyVGrid(columns: spalten, alignment: .leading, spacing: 10) {
                ForEach(items) { EmpfohlenZeile(item: $0) }
            }
        }
    }
}

private struct EmpfohlenZeile: View {
    @Environment(Session.self) private var session
    @Environment(\.abspielen) private var abspielen
    let item: Item
    @State private var url: URL?

    var body: some View {
        HStack(spacing: 4) {
            NavigationLink { DetailView(itemId: item.id) } label: {
                HStack(spacing: 14) {
                    Artwork(url: url, title: "", corner: 8, symbol: item.kind == "movie" ? "film" : "tv")
                        .frame(width: 124, height: 70)
                    VStack(alignment: .leading, spacing: 3) {
                        Text(item.title).font(.callout.weight(.medium)).lineLimit(2)
                        Text(verbatim: item.artUndJahr).font(.caption).foregroundStyle(Theme.label2)
                    }
                    Spacer(minLength: 0)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .titelMenue(item)
            if let abspielen {
                Button { abspielen(Abspielstart(item: item)) } label: {
                    Image(systemName: "play.circle")
                        .font(.title2)
                        .foregroundStyle(Theme.label)
                        .frame(width: 44, height: 70)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                // Der Kreis schliesst rechts mit dem Seitenrand ab, wie das ×
                // unter „Zuletzt gesucht".
                .padding(.trailing, -10)
                .accessibilityLabel("\(item.title) abspielen")
            }
        }
        .task(id: item.id) {
            url = await session.client.artworkURL(for: item, wide: true, breite: Bildbreite.stufe(372))
        }
    }
}
