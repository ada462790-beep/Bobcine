// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import PhotosUI
import UniformTypeIdentifiers
import BobcineKit
#if canImport(UIKit)
import UIKit
#endif

// Die Einstellungen in Bereichen — wie im Browser auf Handy und Tablet
// (app.js: viewSettings, TEILE). Vorher stand alles in einer Liste über
// mehrere Bildschirmlängen; jetzt öffnet jeder Bereich seine Einstellungen
// allein: Wiedergabe, Darstellung, Profil, Privatsphäre, Bewertungen,
// Geräte, Über Bobcine.

/// Ein Bereich der Einstellungen.
enum EinstellungsBereich: String, CaseIterable, Identifiable, Hashable {
    case wiedergabe, darstellung, profil, privat, geraete, ueber

    var id: String { rawValue }

    var titel: LocalizedStringKey {
        switch self {
        case .wiedergabe: "Wiedergabe"
        case .darstellung: "Darstellung"
        case .profil: "Profil"
        case .privat: "Privatsphäre"
        case .geraete: "Geräte"
        case .ueber: "Über Bobcine"
        }
    }

    /// Was darin steht — klein unter dem Namen, wie im Browser.
    var inhalt: LocalizedStringKey {
        switch self {
        case .wiedergabe: "Folgen, Ton, Untertitel"
        case .darstellung: "Hell oder dunkel, Sprache"
        case .profil: "Bild, PIN, Konto"
        case .privat: "Bewertungen, Verlauf"
        case .geraete: "Fernseher anmelden, abmelden"
        case .ueber: "Fassung, Lizenz, Datenquellen"
        }
    }

    var symbol: String {
        switch self {
        case .wiedergabe: "play.rectangle"
        case .darstellung: "circle.lefthalf.filled"
        case .profil: "person.crop.circle"
        case .privat: "hand.raised"
        case .geraete: "tv"
        case .ueber: "info.circle"
        }
    }
}

/// Die Bereiche als Abschnitt einer Liste — unter „Ich" (iPhone) und auf
/// der Seite „Profil" (iPad, Mac).
struct EinstellungsBereiche: View {
    /// Auf der eigenen Seite „Einstellungen" steht der Name schon oben.
    var mitTitel = true
    @Environment(\.dynamicTypeSize) private var schrift
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var breite
    #endif

    /// Am iPhone und bei den grössten Schriften steht die Beschreibung unter
    /// dem Namen: Daneben passte sie nicht — fünf von sechs endeten in „…".
    private var gestapelt: Bool {
        #if os(iOS)
        return schrift.isAccessibilitySize || breite == .compact
        #else
        return schrift.isAccessibilitySize
        #endif
    }

    var body: some View {
        Section {
            ForEach(EinstellungsBereich.allCases) { bereich in
                NavigationLink { EinstellungsSeite(bereich: bereich) } label: {
                    if gestapelt {
                        // Kein `Label`: Bei den grössten Schriften lief dessen
                        // Text unter dem Symbol weiter („… dunkel, / Sprache").
                        HStack(spacing: 14) {
                            Image(systemName: bereich.symbol)
                                .foregroundStyle(Theme.accent)
                                .frame(minWidth: 28)
                                .accessibilityHidden(true)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(bereich.titel)
                                Text(bereich.inhalt)
                                    .font(.caption)
                                    .foregroundStyle(Theme.label2)
                            }
                        }
                        .accessibilityElement(children: .combine)
                    } else {
                        HStack(spacing: 12) {
                            // Der Name zuerst: „Über Bobcine" brach sonst in zwei
                            // Zeilen um, während rechts noch die Beschreibung stand.
                            Label(bereich.titel, systemImage: bereich.symbol)
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(bereich.inhalt)
                                .font(.zeile(.subheadline))
                                .foregroundStyle(Theme.label2)
                                .lineLimit(1)
                        }
                    }
                }
            }
        } header: {
            if mitTitel { Text("Einstellungen") }
        }
    }
}

/// Ein Bereich als eigene Seite.
struct EinstellungsSeite: View {
    let bereich: EinstellungsBereich

    var body: some View {
        Group {
            switch bereich {
            case .wiedergabe: EinstWiedergabe()
            case .darstellung: EinstDarstellung()
            case .profil: EinstProfil()
            case .privat: EinstPrivat()
            case .geraete: EinstGeraete()
            case .ueber: EinstUeber()
            }
        }
        .seitenGrund()
        .navigationTitle(Text(bereich.titel))
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
    }
}

/// Schalter und Auswahlen, die sofort beim Server landen (Profil-Prefs).
@MainActor
struct ProfilPrefs {
    let session: Session
    var werte: [String: String] { session.me?.prefs ?? [:] }

    func schalter(_ key: String, vorgabe: Bool) -> Binding<Bool> {
        Binding(
            get: { werte[key].map { $0 == "1" } ?? vorgabe },
            set: { neu in
                Task {
                    _ = try? await session.client.updatePrefs([key: neu ? "1" : "0"])
                    await session.refreshMe()
                }
            })
    }

    /// Eine Sprachwahl. Kennt die Liste den gemerkten Wert nicht (etwa
    /// „und"), steht er trotzdem da.
    func sprache(_ key: String, leer: String) -> Binding<String> {
        Binding(
            get: {
                let wert = werte[key] ?? leer
                return wert.isEmpty ? leer : wert
            },
            set: { neu in Task { await session.prefsSetzen([key: neu]) } })
    }
}

// MARK: - Wiedergabe

struct EinstWiedergabe: View {
    @Environment(Session.self) private var session
    @AppStorage(CastEinstellung.schluessel) private var chromecast = false

    private var prefs: ProfilPrefs { ProfilPrefs(session: session) }

    /// Die Grösse der Untertitel — „klein", „normal" oder „gross" als Pref.
    private var untertitelGroesse: Binding<UntertitelStil.Groesse> {
        Binding(
            get: { UntertitelStil(prefs: prefs.werte).groesse },
            set: { neu in Task { await session.prefsSetzen([UntertitelStil.prefGroesse: neu.rawValue]) } })
    }

    var body: some View {
        KartenListe {
            Section {
                Toggle("Folgen automatisch weiter", isOn: prefs.schalter("autoplay", vorgabe: true))
                Toggle("Vorspann überspringen", isOn: prefs.schalter("skipIntro", vorgabe: false))
                if let limits = session.me?.limits {
                    LabeledContent("Qualität unterwegs", value: limits.remoteQuality == "original"
                        ? String(localized: "Original", bundle: .bobcine, locale: .bobcine) : limits.remoteQuality)
                    LabeledContent("Gleichzeitig schauen", value: String(localized: "\(limits.maxStreams) Geräte", bundle: .bobcine, locale: .bobcine))
                }
            }

            if CastEinstellung.moeglich {
                Section {
                    Toggle("Chromecast", isOn: $chromecast)
                        .onChange(of: chromecast) { _, an in CastEinstellung.geaendert(an) }
                } footer: { Group {
                    Text("Das Cast-Programm von Google steckt in der App, startet aber erst, wenn du Chromecast hier einschaltest, und sucht erst nach Geräten im Heimnetz, wenn du im Player auf das Cast-Symbol tippst. Es schickt Google Diagnosedaten und Angaben dazu, wie du es bedienst. Der Chromecast bekommt den Titel und eine Adresse, die nur diesen einen Titel öffnet.")
                }.fussnote() }
            }

            Section {
                // „Profilsprache" (Standard) oder „Originalton" — wie im
                // Browser; eine feste Sprache geht vor.
                Picker("Ton", selection: Binding(
                    get: { Sprachwahl.tonWert(prefs.werte) },
                    set: { neu in Task { await session.prefsSetzen(Sprachwahl.tonSetzen(neu)) } })) {
                    ForEach(Sprachwahl.ton) { w in Text(w.name).tag(w.wert) }
                }
                Picker("Untertitel", selection: prefs.sprache(Sprachwahl.prefUntertitel, leer: "aus")) {
                    ForEach(Sprachwahl.untertitel) { w in Text(w.name).tag(w.wert) }
                }
            } header: {
                Text("Sprachen")
            } footer: { Group {
                Text("Was beim Start vorgewählt ist. Wählst du im Player etwas anderes, merkt sich Bobcine das — im Browser und in allen Apps.")
            }.fussnote() }

            Section {
                Picker("Grösse", selection: untertitelGroesse) {
                    ForEach(UntertitelStil.Groesse.allCases, id: \.self) { g in
                        Text(g.name).tag(g)
                    }
                }
                .pickerStyle(.segmented)
                Toggle("Dunkler Hintergrund hinter dem Text",
                       isOn: prefs.schalter(UntertitelStil.prefHintergrund, vorgabe: true))
            } header: {
                Text("Untertitel")
            } footer: { Group {
                Text("Gilt im Browser und in den Apps.")
            }.fussnote() }
        }
    }
}

// MARK: - Darstellung

struct EinstDarstellung: View {
    @Environment(Session.self) private var session
    @AppStorage(Darstellung.schluessel) private var darstellung = Darstellung.dunkel.rawValue
    @State private var spracheFehler: String?

    /// Die Sprache des Profils: "" heisst „wie der Server". Die Wahl geht
    /// sofort an den Server; die App baut sich danach in ihr neu auf.
    private var appSprache: Binding<String> {
        Binding(
            get: { AppSprache.gewaehlt(session) },
            set: { neu in
                Task { spracheFehler = await session.spracheWaehlen(neu.isEmpty ? nil : neu) }
            })
    }

    var body: some View {
        KartenListe {
            Section {
                Picker("Darstellung", selection: $darstellung) {
                    ForEach(Darstellung.allCases) { d in Text(d.name).tag(d.rawValue) }
                }
                .pickerStyle(.segmented)
            } header: {
                Text("Erscheinungsbild")
            } footer: { Group {
                Text("Gilt für dieses Gerät.")
            }.fussnote() }

            Section {
                Picker("Sprache", selection: appSprache) {
                    ForEach(AppSprache.optionen(session)) { w in Text(verbatim: w.name).tag(w.wert) }
                }
                if let spracheFehler {
                    Text(spracheFehler).font(.caption).foregroundStyle(Theme.bad)
                }
            } header: {
                Text("Sprache")
            } footer: { Group {
                Text("Gilt für dein Profil — in allen Apps und im Browser.")
            }.fussnote() }
        }
    }
}

// MARK: - Profil

struct EinstProfil: View {
    @Environment(Session.self) private var session
    @State private var fotoWahl: PhotosPickerItem?
    @State private var bildMeldung: String?
    @State private var laedtBild = false
    @State private var bildschirmzeit: Bildschirmzeit?

    var body: some View {
        KartenListe {
            if let account = session.me?.account {
                profilbild(account)
                Section {
                    NavigationLink { ProfilSchutzView() } label: {
                        LabeledContent {
                            Text(Schutzart(account.lockKind).name)
                        } label: {
                            Label("Profil schützen", systemImage: "lock")
                        }
                    }
                } footer: { Group {
                    if account.darfVerwalten {
                        Text("Mit Zugang zur Verwaltung braucht dein Profil eine PIN oder ein Passwort.")
                    } else {
                        Text("Wer die PIN vergessen hat, kann sie von der Verwaltung zurücksetzen lassen.")
                    }
                }.fussnote() }
            }
            BildschirmzeitAbschnitt(stand: bildschirmzeit)
            // Zuletzt, wie im Browser: das eigene Konto löschen (KontoLoeschen.swift).
            KontoLoeschenAbschnitt()
        }
        .task { bildschirmzeit = await BildschirmzeitAbschnitt.laden(session) }
    }

    /// Eine Farbe, eine Figur oder ein eigenes Bild — wie im Browser. Das
    /// Bild verkleinert der Server auf 256 Pixel.
    @ViewBuilder
    private func profilbild(_ account: Account) -> some View {
        Section {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 46, maximum: 54), spacing: 10)], spacing: 10) {
                ForEach(Profilbild.farben, id: \.self) { farbe in
                    wahlKnopf(farbe, gewaehlt: account.avatar == farbe, name: String(localized: "Farbe \(String(farbe.dropFirst(3)))", bundle: .bobcine, locale: .bobcine)) {
                        Avatar(initial: account.initial, colorKey: farbe, size: 44)
                    }
                }
                ForEach(Figuren.geordnet, id: \.name) { figur in
                    wahlKnopf("fig-" + figur.name, gewaehlt: account.avatar == "fig-" + figur.name,
                              name: figur.name.capitalized) {
                        FigurBild(figur: figur, size: 44)
                    }
                }
                PhotosPicker(selection: $fotoWahl, matching: .images) {
                    eigenesBild(account)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Eigenes Bild hochladen")
                .disabled(laedtBild)
            }
            .padding(.vertical, 6)
            if let bildMeldung {
                Text(bildMeldung).font(.caption).foregroundStyle(Theme.bad)
            }
        } header: {
            Text("Profilbild")
        } footer: { Group {
            Text("Eine Farbe, eine Figur oder ein eigenes Bild — Bobcine verkleinert es auf 256 Pixel.")
        }.fussnote() }
        .onChange(of: fotoWahl) { _, neu in
            guard let neu else { return }
            Task { await hochladen(neu) }
        }
    }

    private func eigenesBild(_ account: Account) -> some View {
        ZStack {
            if account.avatar == "bild" {
                ProfilAvatar(name: account.name, avatar: "bild", accountId: account.id, size: 44)
            } else {
                Circle().fill(Theme.fill).frame(width: 44, height: 44)
                Image(systemName: laedtBild ? "hourglass" : "plus")
                    .font(.body.weight(.semibold))
                    .foregroundStyle(Theme.label2)
            }
        }
        .overlay(Circle().strokeBorder(account.avatar == "bild" ? Theme.accent : .clear, lineWidth: 2.5)
            .frame(width: 50, height: 50))
        .frame(width: 50, height: 50)
    }

    private func wahlKnopf<Inhalt: View>(_ wert: String, gewaehlt: Bool, name: String,
                                         @ViewBuilder inhalt: () -> Inhalt) -> some View {
        Button {
            Task { bildMeldung = await session.avatarSetzen(wert) }
        } label: {
            inhalt()
                .overlay(Circle().strokeBorder(gewaehlt ? Theme.accent : .clear, lineWidth: 2.5)
                    .frame(width: 50, height: 50))
                .frame(width: 50, height: 50)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(name)
        .accessibilityAddTraits(gewaehlt ? .isSelected : [])
    }

    /// Das gewählte Foto als JPEG hochladen. Fotos vom iPhone sind oft HEIC,
    /// das der Server nicht liest — darum hier umrechnen, und gleich auf
    /// höchstens 1024 Pixel, damit nicht ein 12-MB-Foto übers Netz geht.
    private func hochladen(_ auswahl: PhotosPickerItem) async {
        laedtBild = true
        defer { laedtBild = false; fotoWahl = nil }
        guard let roh = try? await auswahl.loadTransferable(type: Data.self),
              let jpeg = SettingsView.alsJPEG(roh, kante: 1024) else {
            bildMeldung = String(localized: "Dieses Bild liess sich nicht lesen.", bundle: .bobcine, locale: .bobcine)
            return
        }
        bildMeldung = await session.avatarHochladen(jpeg)
    }
}

// MARK: - Privatsphäre

struct EinstPrivat: View {
    @Environment(Session.self) private var session
    @State private var verlaufFrage = false
    @State private var meldung: String?

    private var prefs: ProfilPrefs { ProfilPrefs(session: session) }
    private var teilt: Bool { prefs.werte["shareRatings"] == "1" }

    var body: some View {
        KartenListe {
            Section {
                Toggle("Bewertungen im Haushalt zeigen", isOn: prefs.schalter("shareRatings", vorgabe: false))
            } footer: { Group {
                VStack(alignment: .leading, spacing: 6) {
                    Text("Dein Verlauf und deine Bewertungen gehören dir. Auch der Besitzer des Servers kann nicht sehen, wann oder wie lange du etwas schaust.")
                    if teilt {
                        Text("Deine Bewertungen sieht der Haushalt mit deinem Namen; ausschalten nimmt auch die bisherigen zurück.")
                    }
                    if session.me?.account.lockKind == "none" {
                        Text("Ohne PIN kann jede Person zu Hause dieses Profil öffnen und alles darin sehen.")
                    }
                }
            }.fussnote() }

            // Bewertungen von IMDb übernehmen, mit TMDb und Trakt abgleichen —
            // im Browser in demselben Bereich.
            BewertungenAbschnitt()

            Section {
                Button("Verlauf löschen", role: .destructive) { verlaufFrage = true }
                if let meldung {
                    Text(meldung).font(.caption).foregroundStyle(Theme.label2)
                }
            } header: {
                Text("Verlauf")
            } footer: { Group {
                Text("Entfernt alle Fortschritte und Haken. Die Dateien bleiben.")
            }.fussnote() }
        }
        .confirmationDialog("Verlauf löschen?", isPresented: $verlaufFrage) {
            Button("Löschen", role: .destructive) {
                Task {
                    do {
                        try await session.client.clearHistory()
                        session.standGeaendert()
                        meldung = String(localized: "Verlauf gelöscht.", bundle: .bobcine, locale: .bobcine)
                    } catch {
                        meldung = Session.text(error)
                    }
                }
            }
        } message: {
            Text("Alle Fortschritte und Haken werden entfernt. Die Dateien bleiben.")
        }
    }
}

// MARK: - Geräte

struct EinstGeraete: View {
    @Environment(Session.self) private var session
    @State private var devices: [Device] = []
    /// Was gerade in diesem Profil läuft — auf welchem Gerät, nicht was.
    @State private var wiedergaben: [EigeneWiedergabe] = []
    @State private var geraeteFehler: String?
    @State private var abmeldenFrage = false

    var body: some View {
        KartenListe {
            // Einen Fernseher mit dem eigenen Profil anmelden: er zeigt
            // einen Code, hier wird er eingegeben.
            Section {
                NavigationLink { FernseherAnmeldenView() } label: {
                    Label("Fernseher anmelden", systemImage: "tv")
                }
            } footer: { Group {
                Text("Zeigt ein Fernseher einen Code, meldest du ihn hier mit deinem Profil an.")
            }.fussnote() }

            // Ein Fernseher, der noch läuft, obwohl niemand mehr davor sitzt:
            // hier lässt er sich beenden. Nur, wenn überhaupt etwas läuft.
            if !wiedergaben.isEmpty {
                Section {
                    ForEach(wiedergaben) { w in
                        HStack(spacing: 12) {
                            VStack(alignment: .leading, spacing: 3) {
                                Text(w.deviceName)
                                Text(w.zeile).font(.caption).foregroundStyle(Theme.label2)
                            }
                            Spacer()
                            Button("Beenden", role: .destructive) {
                                Task { await beenden(w) }
                            }
                            .buttonStyle(QuietButtonStyle())
                        }
                    }
                } header: {
                    Text("Läuft gerade in deinem Profil")
                }
            }

            Section {
                ForEach(devices, id: \.self) { device in
                    LabeledContent(device.name, value: GeraeteText.art(device.kind))
                }
                if let geraeteFehler {
                    Text(geraeteFehler).font(.caption).foregroundStyle(Theme.bad)
                }
                Button("Überall abmelden", role: .destructive) { abmeldenFrage = true }
            } header: {
                Text("Geräte")
            } footer: { Group {
                Text("Zuletzt aktiv steht nur auf den Tag genau da — und nur hier, in deinem Profil.")
            }.fussnote() }
        }
        .task {
            do {
                devices = try await session.client.devices()
                geraeteFehler = nil
            } catch {
                if !APIClient.istAbbruch(error) { geraeteFehler = Session.text(error) }
            }
            await wiedergabenLaden()
        }
        .confirmationDialog("Überall abmelden?", isPresented: $abmeldenFrage) {
            Button("Abmelden", role: .destructive) {
                Task {
                    do {
                        try await session.client.signOutEverywhere()
                        await session.signOut()
                    } catch {
                        // Hat der Server es nicht getan, gelten die anderen
                        // Geräte noch — das soll man sehen.
                        geraeteFehler = Session.text(error)
                    }
                }
            }
        } message: {
            Text("Alle Geräte müssen sich neu anmelden — dieses auch.")
        }
    }

    private func wiedergabenLaden() async {
        wiedergaben = (try? await session.client.eigeneWiedergaben()) ?? []
    }

    /// Läuft sie schon nicht mehr (404), ist das Ziel auch erreicht.
    private func beenden(_ w: EigeneWiedergabe) async {
        try? await session.client.eigeneWiedergabeBeenden(w.id)
        await wiedergabenLaden()
    }
}

// MARK: - Über Bobcine

struct EinstUeber: View {
    @Environment(Session.self) private var session

    var body: some View {
        KartenListe {
            Section {
                LabeledContent("Fassung", value: session.serverVersion)
                LabeledContent("App-Fassung", value: AppFassung.text)
                // Lizenz (EULA) und Drittsoftware samt Lizenzen hängen an
                // jeder Veröffentlichung im öffentlichen Release-Repository.
                Link("Lizenz ansehen", destination: ReleaseDateien.lizenz)
                Link("Drittsoftware ansehen", destination: ReleaseDateien.drittsoftware)
                // Die Lizenztexte der eingebauten Pakete — in der App, nicht
                // nur als Link (Drittsoftware.swift).
                NavigationLink("Lizenzen der Drittsoftware") { DrittsoftwareView() }
                // Nur ein Link: Die App fragt bei der Webseite nie von selbst an.
                Link("Webseite ansehen", destination: URL(string: "https://bobcine.com")!)
            } footer: { Group {
                Text(String(localized: "Bobcine ist proprietäre Software: Du darfst die Programme für dich und deinen Haushalt benutzen, aber nicht kopieren, verändern oder weitergeben. Die genauen Bedingungen stehen in der Lizenz.", bundle: .bobcine, locale: .bobcine)
                     + (session.hasFFmpeg ? "" : "\n\n" + String(localized: "FFmpeg fehlt auf dem Server, darum kann er nicht umwandeln.", bundle: .bobcine, locale: .bobcine)))
            }.fussnote() }

            TMDbHinweis()
        }
    }
}

// MARK: - Bewertungen

/// Ich › Bewertungen: von IMDb übernehmen, mit TMDb und Trakt abgleichen —
/// wie im Browser (bewertungen.js). Kinderprofile sehen nur den Import.
struct BewertungenAbschnitt: View {
    @Environment(Session.self) private var session

    private var kind: Bool { session.me?.account.isKid == true }

    var body: some View {
            Section {
                NavigationLink { ImdbImportView() } label: {
                    zeile(Text("Bewertungen von IMDb übernehmen"), Text("Export „Your Ratings“ als CSV-Datei"))
                }
                if !kind {
                    NavigationLink { AbgleichDienstView(dienst: "tmdb", name: "TMDb") } label: {
                        zeile(Text("Mit TMDb abgleichen"), Text("Bewertungen senden und holen"))
                    }
                    NavigationLink { AbgleichDienstView(dienst: "trakt", name: "Trakt") } label: { // sprache: fest (Name)
                        zeile(Text("Mit Trakt abgleichen"), Text("Bewertungen senden und holen"))
                    }
                }
            } header: {
                Text("Bewertungen")
            } footer: { Group {
                if kind {
                    Text("Bewertet wird von 1 bis 10, wie bei IMDb.")
                } else {
                    Text("Bewertet wird von 1 bis 10, wie bei IMDb. TMDb und Trakt verbindest nur du selbst; die Verwaltung sieht höchstens, dass dein Profil verbunden ist.")
                }
            }.fussnote() }
    }

    private func zeile(_ titel: Text, _ unter: Text) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            titel
            unter.font(.caption).foregroundStyle(Theme.label2)
        }
        .padding(.vertical, 2)
    }
}

/// Den Export „Your Ratings" von IMDb hochladen. Zugeordnet wird über die
/// IMDb-Nummer (tt0133093), nicht über den Titel.
struct ImdbImportView: View {
    @Environment(Session.self) private var session
    @State private var ueberschreiben = false
    @State private var wuensche = false
    @State private var waehlen = false
    @State private var laeuft = false
    @State private var ergebnis: ImdbErgebnis?
    @State private var fehler: String?

    var body: some View {
        KartenListe {
            Section {
                Text("Auf imdb.com unter „Your Ratings“ über das Menü „⋯“ die Liste exportieren und die CSV-Datei hier auswählen. Zugeordnet wird über die IMDb-Nummer (etwa tt0133093), nicht über den Titel.")
                    .font(.callout).foregroundStyle(Theme.label2)
            }
            Section {
                Toggle(isOn: $ueberschreiben) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Bestehende Bewertungen überschreiben")
                        Text("Sonst bleibt, was du in Bobcine schon bewertet hast.")
                            .font(.caption).foregroundStyle(Theme.label2)
                    }
                }
                Toggle(isOn: $wuensche) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Fehlende Titel als Wunsch anlegen")
                        Text("Kommt der Titel später in die Mediathek, bekommt er deine Bewertung.")
                            .font(.caption).foregroundStyle(Theme.label2)
                    }
                }
            }
            Section {
                Button {
                    waehlen = true
                } label: {
                    HStack(spacing: 10) {
                        if laeuft {
                            ProgressView()
                            Text("Übernehme …")
                        } else {
                            Text("CSV-Datei wählen und übernehmen")
                        }
                    }
                }
                .disabled(laeuft)
                if let ergebnis {
                    Label(Abgleich.ergebnisText(ergebnis), systemImage: "checkmark.circle.fill")
                        .foregroundStyle(Theme.good)
                }
                if let fehler {
                    Text(fehler).font(.callout).foregroundStyle(Theme.bad)
                }
            }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Von IMDb übernehmen", bundle: .bobcine, locale: .bobcine))
        .fileImporter(isPresented: $waehlen, allowedContentTypes: [.commaSeparatedText, .plainText, .data]) { antwort in
            switch antwort {
            case .success(let url): Task { await hochladen(url) }
            case .failure(let error): fehler = error.localizedDescription
            }
        }
    }

    private func hochladen(_ url: URL) async {
        fehler = nil
        ergebnis = nil
        let freigegeben = url.startAccessingSecurityScopedResource()
        defer { if freigegeben { url.stopAccessingSecurityScopedResource() } }
        guard let daten = try? Data(contentsOf: url) else {
            fehler = String(localized: "Diese Datei liess sich nicht lesen.", bundle: .bobcine, locale: .bobcine)
            return
        }
        guard daten.count <= Abgleich.hoechstens else {
            fehler = String(localized: "Die Datei ist zu gross (höchstens 8 MB).", bundle: .bobcine, locale: .bobcine)
            return
        }
        laeuft = true
        defer { laeuft = false }
        do {
            let e = try await session.client.imdbHochladen(daten, ueberschreiben: ueberschreiben, wuensche: wuensche)
            ergebnis = e
            if e.uebernommen > 0 { session.standGeaendert() }
        } catch {
            fehler = Session.text(error)
        }
    }
}

/// Mit TMDb oder Trakt verbinden, abgleichen, trennen. Angemeldet wird auf
/// der Seite des Dienstes; Bobcine sieht das Passwort nie.
struct AbgleichDienstView: View {
    @Environment(Session.self) private var session
    @Environment(\.openURL) private var oeffnen
    let dienst: String
    let name: String

    @State private var stand: AbgleichDienst?
    @State private var kind = false
    @State private var laden = true
    @State private var fehler: String?
    @State private var info: String?
    /// Die laufende Anmeldung: TMDb mit Adresse, Trakt mit Code.
    @State private var anmeldung: AbgleichAnmeldung?
    @State private var beschaeftigt = false

    var body: some View {
        KartenListe {
            if laden && stand == nil {
                Section { ProgressView().frame(maxWidth: .infinity) }
            } else if kind {
                Section { Text("Kinderprofile können keine Dienste verbinden.") }
            } else if let anmeldung {
                anmeldungsSchritt(anmeldung)
            } else if let stand {
                inhalt(stand)
            }
            if let fehler {
                Section { Text(fehler).foregroundStyle(Theme.bad) }
            }
            if let info {
                Section { Text(info).foregroundStyle(Theme.label2) }
            }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Mit \(name) abgleichen", bundle: .bobcine, locale: .bobcine))
        .task { await neuLaden() }
        .refreshable { await neuLaden() }
        // Trakt: Bobcine fragt derweil selbst nach, ob bestätigt wurde.
        .task(id: anmeldung?.code) { await traktAbwarten() }
    }

    @ViewBuilder
    private func inhalt(_ d: AbgleichDienst) -> some View {
        if !d.verfuegbar {
            Section {
                Text(Abgleich.nichtVerfuegbarText(d))
                if d.verbunden { trennenKnopf }
            }
        } else if !d.verbunden {
            Section {
                Text("Bewertungen aus Bobcine kommen bei \(name) an, und was du dort bewertest, kommt nach Bobcine — nur für dein Profil.")
                Button {
                    Task { await verbinden() }
                } label: {
                    HStack(spacing: 10) {
                        if beschaeftigt { ProgressView() }
                        Text("Mit \(name) verbinden")
                    }
                }
                .disabled(beschaeftigt)
            } footer: {
                hinweisListe
            }
        } else {
            Section {
                VStack(alignment: .leading, spacing: 3) {
                    Text(Abgleich.verbundenText(d))
                    Text(Abgleich.standText(d)).font(.caption).foregroundStyle(Theme.label2)
                }
                if let f = Abgleich.fehlerText(d) {
                    Text(f).font(.callout).foregroundStyle(Theme.bad)
                }
            }
            Section {
                Picker("Richtung", selection: Binding(
                    get: { d.modus ?? "beides" }, // sprache: fest (Wert des Servers)
                    set: { neu in Task { await modus(neu) } })) {
                    ForEach(Abgleich.modi, id: \.self) { m in
                        Text(verbatim: Abgleich.modusName(m, dienst: name)).tag(m)
                    }
                }
            } footer: { Group {
                Text("Bewertest du in Bobcine, geht es sofort hinüber. Geholt wird einmal am Tag. Bei einem Widerspruch gewinnt die neuere Bewertung.")
            }.fussnote() }
            Section {
                Button("Jetzt abgleichen") { Task { await jetzt() } }
                    .disabled(beschaeftigt || d.laeuft == true)
                trennenKnopf
            } footer: {
                hinweisListe
            }
        }
    }

    private var trennenKnopf: some View {
        Button("Trennen", role: .destructive) { Task { await trennen() } }
            .disabled(beschaeftigt)
    }

    private var hinweisListe: some View {
        VStack(alignment: .leading, spacing: 6) {
            ForEach(Abgleich.hinweise(dienst: dienst, name: name), id: \.self) { h in
                Text(verbatim: "• " + h)
            }
        }
    }

    /// TMDb: dort bestätigen, dann „Ich habe bestätigt". Trakt: den Code
    /// auf trakt.tv eingeben; Bobcine fragt selbst nach.
    @ViewBuilder
    private func anmeldungsSchritt(_ a: AbgleichAnmeldung) -> some View {
        if let code = a.code {
            Section {
                Text("Öffne die Seite von Trakt und gib dort diesen Code ein:")
                Text(verbatim: code)
                    .font(.system(.title, design: .monospaced).weight(.bold))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.vertical, 6)
                if let adresse = Abgleich.sichereAdresse(a.adresse, ersatz: "https://trakt.tv/activate") {
                    Button("trakt.tv öffnen") { oeffnen(adresse) }
                }
                HStack(spacing: 10) {
                    ProgressView()
                    Text("Wartet auf die Bestätigung …").foregroundStyle(Theme.label2)
                }
            }
        } else {
            Section {
                Text("Bestätige auf themoviedb.org, dass Bobcine deine Bewertungen lesen und setzen darf. Danach hier weiter.")
                if let adresse = Abgleich.sichereAdresse(a.adresse, ersatz: "https://www.themoviedb.org") {
                    Button("Auf themoviedb.org bestätigen") { oeffnen(adresse) }
                }
                Button {
                    Task { await pruefen() }
                } label: {
                    HStack(spacing: 10) {
                        if beschaeftigt { ProgressView() }
                        Text("Ich habe bestätigt")
                    }
                }
                .disabled(beschaeftigt)
            }
        }
        Section {
            Button("Abbrechen", role: .cancel) { anmeldung = nil }
        }
    }

    private func neuLaden() async {
        laden = true
        defer { laden = false }
        do {
            let st = try await session.client.abgleichStand()
            kind = st.kind == true
            stand = st.dienst(dienst)
            fehler = nil
        } catch {
            if !APIClient.istAbbruch(error) { fehler = Session.text(error) }
        }
    }

    private func verbinden() async {
        beschaeftigt = true
        defer { beschaeftigt = false }
        fehler = nil
        info = nil
        do {
            let a = try await session.client.abgleichVerbinden(dienst)
            anmeldung = a
            // TMDb: gleich die Seite öffnen, wie ein Link im Browser.
            if a.code == nil, let adresse = Abgleich.sichereAdresse(a.adresse, ersatz: "https://www.themoviedb.org") {
                oeffnen(adresse)
            }
        } catch {
            fehler = Session.text(error)
        }
    }

    private func pruefen() async {
        beschaeftigt = true
        defer { beschaeftigt = false }
        fehler = nil
        do {
            let r = try await session.client.abgleichPruefen(dienst)
            if r.verbunden == true {
                anmeldung = nil
                info = String(localized: "Mit \(name) verbunden", bundle: .bobcine, locale: .bobcine)
                await neuLaden()
            } else {
                info = String(localized: "Noch nicht bestätigt. Bitte auf themoviedb.org erlauben und dann noch einmal.", bundle: .bobcine, locale: .bobcine)
            }
        } catch {
            fehler = Session.text(error)
        }
    }

    /// Trakt: alle `abstand` Sekunden nachfragen, bis bestätigt oder abgelaufen.
    private func traktAbwarten() async {
        guard let a = anmeldung, a.code != nil else { return }
        let abstand = max(2, a.abstand ?? 5)
        let bis = Date().addingTimeInterval(TimeInterval(a.ablauf ?? 600))
        while !Task.isCancelled {
            try? await Task.sleep(for: .seconds(abstand))
            if Task.isCancelled { return }
            if Date() > bis {
                anmeldung = nil
                fehler = String(localized: "Der Code ist abgelaufen. Bitte noch einmal verbinden.", bundle: .bobcine, locale: .bobcine)
                return
            }
            do {
                let r = try await session.client.abgleichPruefen(dienst)
                if r.verbunden == true {
                    anmeldung = nil
                    info = String(localized: "Mit \(name) verbunden", bundle: .bobcine, locale: .bobcine)
                    await neuLaden()
                    return
                }
            } catch {
                if APIClient.istAbbruch(error) { return }
                anmeldung = nil
                fehler = Session.text(error)
                return
            }
        }
    }

    private func modus(_ neu: String) async {
        fehler = nil
        do {
            try await session.client.abgleichModus(dienst, modus: neu)
            info = String(localized: "Gespeichert", bundle: .bobcine, locale: .bobcine)
            await neuLaden()
        } catch {
            fehler = Session.text(error)
        }
    }

    private func jetzt() async {
        beschaeftigt = true
        defer { beschaeftigt = false }
        fehler = nil
        do {
            try await session.client.abgleichJetzt(dienst)
            info = String(localized: "Abgleich läuft …", bundle: .bobcine, locale: .bobcine)
            // Der Abgleich läuft im Hintergrund; kurz danach den Stand zeigen.
            try? await Task.sleep(for: .seconds(2.5))
            await neuLaden()
        } catch {
            fehler = Session.text(error)
        }
    }

    private func trennen() async {
        beschaeftigt = true
        defer { beschaeftigt = false }
        fehler = nil
        do {
            try await session.client.abgleichTrennen(dienst)
            info = String(localized: "Von \(name) getrennt", bundle: .bobcine, locale: .bobcine)
            await neuLaden()
        } catch {
            fehler = Session.text(error)
        }
    }
}
