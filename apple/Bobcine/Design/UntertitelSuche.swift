// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Untertitel von OpenSubtitles suchen und holen — für jedes Profil ausser
// Kinderprofilen, sobald die Verwaltung OpenSubtitles eingerichtet hat.
// Wie im Browser (untertitel.js: untertitelSuchen): Sprachen wählen,
// optional einen eigenen Suchbegriff, dann „Holen". Die geholte Datei liegt
// auf dem Server und ist sofort eine Spur; `nachher` bekommt die neue
// Spurenliste (der Player schaltet die neue Spur gleich ein).
//
// Auf iPhone, iPad, Mac und Apple TV dieselbe Ansicht; der Fernseher zeigt
// die Sprachen als Schalter untereinander, weil sich dort kein Raster aus
// kleinen Knöpfen bequem mit der Fernbedienung abfahren lässt.

/// Fragt einmal, ob OpenSubtitles eingerichtet ist und dieses Profil holen
/// darf. Ein älterer Server kennt den Weg nicht — dann nein.
enum UntertitelHolen {
    @MainActor
    static func verfuegbar(_ session: Session) async -> Bool {
        guard session.me?.account.isKid != true else { return false }
        return (try? await session.client.untertitelVerfuegbar())?.verfuegbar ?? false
    }
}

struct UntertitelSucheView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let itemId: String
    let titel: String
    var nachher: ((UntertitelGeholt) -> Void)? = nil

    /// Die Fassung, für die gesucht wird (leer: die erste).
    @State private var datei: String
    @State private var sprachen: [String] = []
    @State private var begriff = ""
    @State private var suche: UntertitelSuche?
    @State private var sucht = false
    /// Der Treffer, der gerade geholt wird.
    @State private var holt: String?
    @State private var geholt: Set<String> = []
    @State private var meldung: String?
    @State private var fehler: String?
    @State private var bereit = false

    /// Die Sprachen, die OpenSubtitles anbietet — wie im Browser.
    static let alleSprachen = ["de", "en", "fr", "it", "es", "pt", "nl", "pl", "tr", "sv", "da", "ru", "ja"]

    init(itemId: String, fileId: String?, titel: String,
         nachher: ((UntertitelGeholt) -> Void)? = nil) {
        self.itemId = itemId
        self.titel = titel
        self.nachher = nachher
        _datei = State(initialValue: fileId ?? "")
    }

    var body: some View {
        NavigationStack {
            Form {
                if !titel.isEmpty {
                    Section {
                        Text(titel).foregroundStyle(Theme.label2)
                    }
                }
                Section("Sprachen") {
                    sprachwahl
                }
                Section {
                    TextField("Suchbegriff (optional)", text: $begriff,
                              prompt: Text("Leer lassen: Bobcine sucht über die Datei und den Titel"))
                        .onSubmit { Task { await suchen() } }
                    Button(sucht ? "Sucht …" : "Suchen") { Task { await suchen() } }
                        .disabled(sucht || !bereit)
                }
                if let fehler {
                    Section { Text(fehler).foregroundStyle(Theme.bad) }
                }
                if let meldung {
                    Section {
                        Label(meldung, systemImage: "checkmark.circle").foregroundStyle(Theme.good)
                    }
                }
                if sucht, suche == nil {
                    Section {
                        HStack(spacing: 10) {
                            ProgressView()
                            Text("Suche bei OpenSubtitles …").foregroundStyle(Theme.label2)
                        }
                    }
                }
                if let suche {
                    Section {
                        if suche.treffer.isEmpty {
                            Text("Nichts gefunden. Eine andere Sprache wählen oder einen Suchbegriff eingeben — etwa den Originaltitel.")
                                .foregroundStyle(Theme.label2)
                        }
                        ForEach(suche.treffer) { t in zeile(t) }
                    } header: {
                        Text("Treffer").abschnittKopf()
                    } footer: {
                        if suche.hash == false, !suche.treffer.isEmpty {
                            Text("Die Datei ist zu klein für einen genauen Abgleich — die Treffer gelten für den Titel, nicht für genau diese Fassung.").abschnittFuss()
                        }
                    }
                }
            }
            #if os(macOS)
            .formStyle(.grouped)
            .frame(minWidth: 520, minHeight: 520)
            #endif
            .navigationTitle(String(localized: "Untertitel suchen", bundle: .bobcine, locale: .bobcine))
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Fertig") { dismiss() }
                }
            }
            .task { await beginnen() }
        }
    }

    // MARK: - Teile

    @ViewBuilder
    private var sprachwahl: some View {
        #if os(tvOS)
        ForEach(Self.alleSprachen, id: \.self) { l in
            Toggle(Spuren.sprachName(l), isOn: gewaehlt(l))
        }
        #else
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 110), spacing: 8)], alignment: .leading, spacing: 8) {
            ForEach(Self.alleSprachen, id: \.self) { l in
                Toggle(Spuren.sprachName(l), isOn: gewaehlt(l))
                    .toggleStyle(.button)
                    .lineLimit(1)
            }
        }
        .padding(.vertical, 4)
        #endif
    }

    private func zeile(_ t: UntertitelTreffer) -> some View {
        HStack(alignment: .center, spacing: 12) {
            Text(verbatim: t.sprache.uppercased())
                .font(.caption.weight(.semibold).monospaced())
                .foregroundStyle(Theme.label2)
                .frame(minWidth: 28)
            VStack(alignment: .leading, spacing: 3) {
                Text(verbatim: t.name).lineLimit(2)
                Text(merkmale(t)).font(.caption).foregroundStyle(Theme.label2)
            }
            Spacer(minLength: 8)
            Button(knopfText(t)) { Task { await holen(t) } }
                .disabled(holt != nil || geholt.contains(t.id))
        }
        .padding(.vertical, 2)
    }

    /// „passt genau · maschinell · 1 234 Downloads"
    private func merkmale(_ t: UntertitelTreffer) -> String {
        var teile: [String] = []
        if t.hashTreffer == true { teile.append(String(localized: "passt genau", bundle: .bobcine, locale: .bobcine)) }
        if t.maschinell == true { teile.append(String(localized: "maschinell", bundle: .bobcine, locale: .bobcine)) }
        if t.hoergeschaedigt == true { teile.append(String(localized: "für Hörgeschädigte", bundle: .bobcine, locale: .bobcine)) }
        if t.erzwungen == true { teile.append(String(localized: "nur fremdsprachige Stellen", bundle: .bobcine, locale: .bobcine)) }
        let n: Int = t.downloads ?? 0
        teile.append(String(localized: "\(n) Downloads", bundle: .bobcine, locale: .bobcine))
        return teile.joined(separator: " · ")
    }

    private func knopfText(_ t: UntertitelTreffer) -> String {
        if geholt.contains(t.id) { return String(localized: "Geholt", bundle: .bobcine, locale: .bobcine) }
        if holt == t.id { return String(localized: "Holt …", bundle: .bobcine, locale: .bobcine) }
        return String(localized: "Holen", bundle: .bobcine, locale: .bobcine)
    }

    /// Höchstens fünf Sprachen, wie im Browser — die älteste fällt heraus.
    private func gewaehlt(_ l: String) -> Binding<Bool> {
        Binding(
            get: { sprachen.contains(l) },
            set: { an in
                if an {
                    if !sprachen.contains(l) { sprachen = Array((sprachen + [l]).suffix(5)) }
                } else {
                    sprachen.removeAll { $0 == l }
                }
            })
    }

    // MARK: - Ablauf

    private func beginnen() async {
        guard !bereit else { return }
        let stand = try? await session.client.untertitelVerfuegbar()
        sprachen = Array((stand?.sprachen ?? ["de", "en"]).prefix(3))
        bereit = true
        await suchen()
    }

    private func suchen() async {
        guard !sucht else { return }
        guard !sprachen.isEmpty else {
            fehler = String(localized: "Bitte mindestens eine Sprache wählen.", bundle: .bobcine, locale: .bobcine)
            return
        }
        fehler = nil
        meldung = nil
        sucht = true
        defer { sucht = false }
        let id = itemId, l = sprachen, d = datei, b = begriff
        do {
            let r = try await session.client.untertitelSuchen(itemId: id, sprachen: l, datei: d, name: b)
            if !r.datei.isEmpty { datei = r.datei }
            suche = r
        } catch {
            if APIClient.istAbbruch(error) { return }
            suche = nil
            fehler = Session.text(error)
        }
    }

    private func holen(_ t: UntertitelTreffer) async {
        guard holt == nil else { return }
        fehler = nil
        meldung = nil
        holt = t.id
        defer { holt = nil }
        let id = itemId, d = datei
        do {
            let r = try await session.client.untertitelHolen(itemId: id, datei: d, treffer: t)
            geholt.insert(t.id)
            let sprache = Spuren.sprachName(t.sprache)
            var text = String(localized: "Gespeichert — die Untertitel (\(sprache)) sind jetzt als Spur da.", bundle: .bobcine, locale: .bobcine)
            if r.rest >= 0 {
                let rest: Int = r.rest
                text += " " + String(localized: "Heute noch \(rest) Downloads bei OpenSubtitles.", bundle: .bobcine, locale: .bobcine)
            }
            meldung = text
            nachher?(r)
        } catch {
            if APIClient.istAbbruch(error) { return }
            fehler = Session.text(error)
        }
    }
}
