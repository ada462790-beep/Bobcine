// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit
#if os(macOS)
import AppKit
#endif

// Was die Verwaltung auf dem Mac zusätzlich kann: Wünsche bearbeiten,
// aufräumen, Konten und ihre Rechte, Gruppen, Updates, Sicherung und einen
// Titel neu zuweisen — dieselben Seiten wie im Browser (app.js:
// viewAdminWishes, viewCleanup, viewAccounts, viewAdminGroups,
// viewAdminUpdate, viewAdminBackups, zuweisenPanel). Nur auf dem Mac: die
// Verwaltung gehört an den Schreibtisch, auf iPhone, iPad und Fernseher
// nicht.
//
// Was hier NICHT steht: wer wann was geschaut hat. Ein Wunsch ist, was
// jemand ausdrücklich äussert; ein Konto nennt seine Rechte und wie viele
// Geräte es hat. Alles andere bleibt bei der Person.

#if os(macOS)

// MARK: - Wünsche

/// Je Titel eine Zeile, wie im Browser (app.js: viewAdminWishes) und am
/// iPhone (HandyWuenscheView). Die Knöpfe daran gelten für alle Wünsche zu
/// diesem Titel; aufgeklappt stehen die einzelnen mit ihren eigenen.
struct AdminWuenscheView: View {
    @Environment(Session.self) private var session
    @State private var gruppen: [WunschGruppe] = []
    @State private var loading = true
    @State private var error: String?
    /// Fehler beim Ändern — als Meldung, die Liste bleibt stehen.
    @State private var problem: String?
    @State private var offen: Set<String> = []
    /// Welcher Titel gerade geändert wird.
    @State private var arbeitet: String?
    /// Löschen nur nach einer Rückfrage — wie im Browser. Getrennt davon, ob
    /// gerade gefragt wird: Beim Schliessen muss noch feststehen, worum es ging.
    @State private var weg: [Wish] = []
    @State private var fragt = false

    var body: some View {
        KartenListe {
            teil(String(localized: "Offen", bundle: .bobcine, locale: .bobcine), ["open"])
            teil(String(localized: "In Arbeit", bundle: .bobcine, locale: .bobcine), ["working"])
            teil(String(localized: "Erledigt", bundle: .bobcine, locale: .bobcine), ["done", "declined"])
            Section {
                EmptyView()
            } footer: {
                Label("Ein Wunsch ist das, was jemand dir ausdrücklich sagt. Was er sonst schaut, steht hier nicht — und nirgends sonst.", systemImage: "lock")
                    .font(.caption)
            }
        }
        // Neu, sobald die Daten da sind — siehe AufraeumenView.
        .id(loading)
        .overlay {
            if !loading && error == nil && gruppen.isEmpty {
                ContentUnavailableView("Noch hat sich niemand etwas gewünscht", systemImage: "plus.circle")
            } else {
                Loading(loading: loading, error: error, retry: load)
            }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Wünsche", bundle: .bobcine, locale: .bobcine))
        .problemAlert($problem)
        .task { await load() }
        .confirmationDialog(frage, isPresented: $fragt, titleVisibility: .visible) {
            Button("Löschen", role: .destructive) { Task { await loeschen(weg) } }
            Button("Abbrechen", role: .cancel) {}
        } message: {
            Text(verbatim: wegSatz)
        }
    }

    private var frage: String {
        weg.count > 1 ? String(localized: "\(weg.count) Wünsche löschen?", bundle: .bobcine, locale: .bobcine)
                      : String(localized: "Wunsch löschen?", bundle: .bobcine, locale: .bobcine)
    }

    /// „Hafenwache · S1: 1–24" — was alles verschwindet.
    private var wegName: String {
        guard let erster = weg.first else { return "" }
        guard weg.count > 1 else { return erster.name }
        return [Wunschgruppen.titel(erster), Wunschgruppen.umfang(weg)].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// Haben mehrere den Titel gewünscht, steht das dabei: Dann ist er für
    /// alle weg — wie im Browser (wuensche.js: loeschen).
    private var wegSatz: String {
        let satz = String(localized: "„\(wegName)“ verschwindet aus der Liste.", bundle: .bobcine, locale: .bobcine)
        let leute = Set(weg.flatMap { [$0.by] + ($0.auch ?? []) }.filter { !$0.isEmpty })
        guard leute.count > 1 else { return satz }
        return satz + " " + String(localized: "Das gilt für alle, die sich den Titel gewünscht haben (\(leute.count) Personen).", bundle: .bobcine, locale: .bobcine)
    }

    @ViewBuilder
    private func teil(_ titel: String, _ zustaende: [String]) -> some View {
        let teil = gruppen.filter { zustaende.contains($0.zustand) }
        if !teil.isEmpty {
            Section {
                ForEach(teil) { g in gruppe(g) }
            } header: {
                Text(verbatim: titel + " · " + anzahl(teil))
            }
        }
    }

    /// „104 Titel, 320 Wünsche"
    private func anzahl(_ teil: [WunschGruppe]) -> String {
        let titel = String(localized: "\(teil.count) Titel", bundle: .bobcine, locale: .bobcine)
        let summe: Int = teil.reduce(0) { $0 + $1.wuensche.count }
        guard summe > teil.count else { return titel }
        return titel + ", " + String(localized: "\(summe) Wünsche", bundle: .bobcine, locale: .bobcine)
    }

    /// Von Hand statt mit `DisclosureGroup`: Die fasst am Mac ihre ganze
    /// Zeile für Bildschirmleser zu einem Text zusammen — die Knöpfe darin
    /// gab es dort nicht. Und hier klappt die ganze Zeile auf.
    @ViewBuilder
    private func gruppe(_ g: WunschGruppe) -> some View {
        let auf = offen.contains(g.id)
        HStack(spacing: 8) {
            Button {
                withAnimation { if auf { offen.remove(g.id) } else { offen.insert(g.id) } }
            } label: {
                HStack(spacing: 10) {
                    Image(systemName: "chevron.right")
                        .font(.caption.weight(.semibold)).foregroundStyle(Theme.label2)
                        .rotationEffect(.degrees(auf ? 90 : 0))
                        .frame(width: 10)
                        .accessibilityHidden(true)
                    WunschGruppenZeile(gruppe: g, von: g.von)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint("Einzelne Wünsche")
            knoepfe(g.wuensche, in: g, name: g.titel)
        }
        if auf {
            ForEach(g.wuensche) { w in einzeln(w, in: g) }
        }
    }

    private func einzeln(_ w: Wish, in g: WunschGruppe) -> some View {
        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: w.kurzname)
                Text(verbatim: w.vonUndWann)
                    .font(.caption).foregroundStyle(Theme.label2)
                if let note = w.note, !note.isEmpty {
                    Text("Notiz: \(note)").font(.caption).foregroundStyle(Theme.label2)
                }
            }
            Spacer(minLength: 8)
            WunschStandPille(stand: w.state, text: w.stateLabel)
            knoepfe([w], in: g, name: w.name)
        }
        .padding(.vertical, 2)
        // Unter dem Titel: Pfeil (10 + 10) und Poster (44 + 14) daneben.
        .padding(.leading, 78)
    }

    /// Welche Knöpfe passen — dieselben wie im Browser (wuensche.js:
    /// gruppenKnoepfe).
    @ViewBuilder
    private func knoepfe(_ liste: [Wish], in g: WunschGruppe, name: String) -> some View {
        let neu = liste.contains { $0.state == "open" }
        let unerledigt = neu || liste.contains { $0.state == "working" }
        Group {
            if neu { knopf(liste, g, "working", String(localized: "In Arbeit", bundle: .bobcine, locale: .bobcine), name) }
            if unerledigt {
                knopf(liste, g, "done", String(localized: "Erfüllt", bundle: .bobcine, locale: .bobcine), name)
                knopf(liste, g, "declined", String(localized: "Ablehnen", bundle: .bobcine, locale: .bobcine), name)
            } else {
                knopf(liste, g, "open", String(localized: "Wieder offen", bundle: .bobcine, locale: .bobcine), name)
            }
            Button { weg = liste; fragt = true } label: { Image(systemName: "trash") }
                .buttonStyle(.borderless)
                .foregroundStyle(Theme.bad)
                .help("Löschen")
                .accessibilityLabel("\(name) löschen")
        }
        .disabled(arbeitet != nil)
        .opacity(arbeitet == g.id ? 0.4 : 1)
    }

    private func knopf(_ liste: [Wish], _ g: WunschGruppe, _ zu: String, _ text: String, _ name: String) -> some View {
        Button(text) { Task { await aendern(liste, in: g, zu: zu) } }
            .controlSize(.small)
            .accessibilityLabel(Text(verbatim: name + ": " + text))
    }

    /// Für wen ein Knopf gilt (wuensche.js: wuenscheFuerStand): „In Arbeit" nur
    /// für offene, „Erfüllt" und „Ablehnen" für alles Unerledigte, „Wieder
    /// offen" für das Erledigte.
    private static func betroffen(_ liste: [Wish], _ zu: String) -> [Wish] {
        let von: [String]
        switch zu {
        case "working": von = ["open"]
        case "open": von = ["done", "declined"]
        default: von = ["open", "working"]
        }
        return liste.filter { von.contains($0.state) }
    }

    /// Ein Wunsch nach dem anderen. Beim ersten Fehler aufhören und den
    /// wahren Stand zeigen.
    private func aendern(_ liste: [Wish], in g: WunschGruppe, zu: String) async {
        arbeitet = g.id
        defer { arbeitet = nil }
        do {
            for w in Self.betroffen(liste, zu) {
                try await session.verwaltet { try await session.client.adminSetWishState(w.id, state: zu) }
            }
        } catch {
            if !APIClient.istAbbruch(error) { problem = Session.text(error) }
        }
        await load()
    }

    private func loeschen(_ liste: [Wish]) async {
        guard let erster = liste.first else { return }
        arbeitet = Wunschgruppen.schluessel(erster)
        defer { arbeitet = nil }
        do {
            for w in liste {
                try await session.verwaltet { try await session.client.adminWunschLoeschen(w.id) }
            }
        } catch {
            if !APIClient.istAbbruch(error) { problem = Session.text(error) }
        }
        await load()
    }

    private func load() async {
        do {
            gruppen = Wunschgruppen.gruppieren(
                try await session.verwaltet { try await session.client.adminWuensche() })
            error = nil
        } catch {
            if APIClient.istAbbruch(error) { return }
            // Steht die Liste schon da, bleibt sie; der Fehler kommt als Meldung.
            if gruppen.isEmpty { self.error = Session.text(error) } else { problem = Session.text(error) }
        }
        loading = false
    }
}

// MARK: - Aufräumen

/// Wie im Browser (app.js: viewCleanup): Filme in Teilen, dieselbe Datei
/// mehrfach oder verschiedene Filme an einem Eintrag, fehlende Dateien,
/// nicht erkannte Titel und aufgelöste Filmreihen. Echte Fassungen —
/// derselbe Film in zwei Qualitäten — stehen hier nicht: die wählt man im
/// Player unter „Qualität".
struct AufraeumenView: View {
    @Environment(Session.self) private var session
    @State private var daten: Aufraeumen?
    @State private var reihen: [ReiheZeile] = []
    @State private var loading = true
    @State private var error: String?
    /// Was der Server zu einer Aktion gesagt hat — etwa „läuft — das kann
    /// ein paar Minuten dauern" beim Zusammenführen.
    @State private var meldung: String?
    /// Der Titel, an dem gerade gearbeitet wird.
    @State private var beschaeftigt: String?

    private var aufgeloest: [ReiheZeile] { reihen.filter(\.hidden) }
    /// Nur Filme in Teilen (a/b/c, CD1/CD2) — Teil 1, 2, 3 ohne Lücke.
    private var teile: [Duplikat] { (daten?.duplicates ?? []).filter(\.sindTeile) }
    /// Dieselbe Datei mehrfach oder verschiedene Filme an einem Eintrag.
    private var doppelt: [Duplikat] { (daten?.duplicates ?? []).filter(\.doppeltOderFalsch) }

    var body: some View {
        List {
            if let meldung {
                Section {
                    Label(meldung, systemImage: "info.circle")
                }
            }
            if let d = daten {
                if !teile.isEmpty {
                    Section {
                        ForEach(teile) { x in teileZeile(x) }
                        // Als Zeile, nicht als Fusszeile: Die ist am Mac höchstens zwei
                        // Zeilen hoch, der Rest war abgeschnitten.
                        Text("Ein Film, auf mehrere Dateien verteilt (a/b/c, CD1/CD2). Die Teile laufen nacheinander; zusammengeführt läuft der Film überall am Stück. Zusammenführen hängt die Teile ohne Neurechnen aneinander; die Teile wandern in den Ordner „.lumen-teile“.")
                            .font(.caption).foregroundStyle(Theme.label2)
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(.vertical, 3)
                    } header: {
                        Text("Filme in Teilen · \(teile.count)")
                    }
                }
                if !doppelt.isEmpty {
                    Section {
                        ForEach(doppelt) { x in doppeltZeile(x) }
                        Text("„Dieselbe Datei mehrfach“: gleiche Grösse und Laufzeit in zwei Ordnern – eine Kopie kann weg (Bobcine löscht keine Dateien). „Verschiedene Filme“: Die Dateien heissen nach verschiedenen Filmen – trenne die falsche ab. Echte Fassungen (Sprache, Qualität) stehen hier nicht; man wählt sie im Player unter „Qualität“.")
                            .font(.caption).foregroundStyle(Theme.label2)
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(.vertical, 3)
                    } header: {
                        Text("Doppelt oder falsch zugeordnet · \(doppelt.count)")
                    }
                }
                if let fehlt = d.missing, !fehlt.isEmpty {
                    Section {
                        ForEach(fehlt) { f in
                            Label(f.path, systemImage: "exclamationmark.triangle")
                                .font(.system(.caption, design: .monospaced))
                                .foregroundStyle(Theme.label2)
                                .textSelection(.enabled)
                        }
                    } header: {
                        Text("Fehlende Dateien · \(fehlt.count)")
                    } footer: { Group {
                        Text("Die Titel bleiben stehen — eine abgehängte Platte soll die Mediathek nicht leeren.")
                    }.fussnote() }
                }
                if let offen = d.unmatched, !offen.isEmpty {
                    Section {
                        ForEach(offen) { i in
                            // Zum Titel: dort unter „Anderen Titel zuweisen"
                            // suchen oder einen Link einfügen.
                            NavigationLink { DetailView(itemId: i.id) } label: {
                                HStack {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(i.title)
                                        Text("\(i.year.map(String.init) ?? "ohne Jahr") · \(artName(i.kind))")
                                            .font(.caption).foregroundStyle(Theme.label2)
                                    }
                                    Spacer()
                                    Text("Zuordnen").font(.caption).foregroundStyle(Theme.accent)
                                }
                            }
                        }
                    } header: {
                        Text("Nicht erkannt · \(offen.count)")
                    } footer: { Group {
                        Text("Hier war die Zuordnung zu unsicher. Lieber nichts als der falsche Film. Auf der Titelseite unter „Anderen Titel zuweisen“ suchen — oder den Link von TMDb oder IMDb einfügen.")
                    }.fussnote() }
                }
                if !aufgeloest.isEmpty {
                    Section {
                        ForEach(aufgeloest) { r in
                            HStack {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(r.name)
                                    Text(r.anzahl == 1 ? "1 Film" : "\(r.anzahl) Filme")
                                        .font(.caption).foregroundStyle(Theme.label2)
                                }
                                Spacer()
                                Button("Wiederherstellen") { Task { await zurueckholen(r) } }
                            }
                        }
                    } header: {
                        Text("Aufgelöste Filmreihen · \(aufgeloest.count)")
                    } footer: { Group {
                        Text("Bobcine bildet sie nicht wieder, bis du sie zurückholst.")
                    }.fussnote() }
                }
            }
        }
        // Neu, sobald die Daten da sind: Das System mass die erste Zeile
        // sonst an der leeren Liste — ihre zweite Zeile und der Knopf
        // daneben waren abgeschnitten.
        .id(daten == nil)
        .overlay {
            if !loading, error == nil, alleLeer {
                ContentUnavailableView("Hier ist alles in Ordnung", systemImage: "checkmark.circle")
            } else {
                Loading(loading: loading, error: error, retry: load)
            }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Aufräumen", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
    }

    private func artName(_ kind: String) -> String {
        switch kind {
        case "movie": String(localized: "Film", bundle: .bobcine, locale: .bobcine)
        case "series": String(localized: "Serie", bundle: .bobcine, locale: .bobcine)
        default: kind
        }
    }

    /// Ein Film in Teilen: jede Datei mit vollem Pfad, Teilnummer, Format
    /// und Grösse. Zusammenführen darf nur der Besitzer, weil es Dateien
    /// auf der Platte anlegt und verschiebt.
    private func teileZeile(_ x: Duplikat) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                Text(x.title + ((x.year ?? 0) > 0 ? " (\(x.year ?? 0))" : "")).font(.headline)
                Text("\(x.files.count) Teile eines Films")
                    .font(.caption).foregroundStyle(Theme.label2)
                Spacer()
                if session.isOwner {
                    Button(beschaeftigt == x.itemId ? "Einen Moment …" : "Zu einer Datei zusammenführen") {
                        Task { await zusammenfuehren(x) }
                    }
                    .disabled(beschaeftigt != nil)
                }
            }
            ForEach(x.dateienGeordnet) { f in
                VStack(alignment: .leading, spacing: 2) {
                    Text(f.path)
                        .font(.system(.caption, design: .monospaced))
                        .foregroundStyle(Theme.label)
                        .lineLimit(2).truncationMode(.middle)
                        .textSelection(.enabled)
                    Text(dateiZeile(f))
                        .font(.caption).foregroundStyle(Theme.label2)
                }
            }
        }
        .controlSize(.small)
        .padding(.vertical, 4)
    }

    /// Dieselbe Datei mehrfach oder verschiedene Filme an einem Eintrag —
    /// wie im Browser (app.js, doppelZeile): je Datei Pfad und Format, bei
    /// Zwillingen „doppelt — eine kann weg", dazu „Diese nehmen" (nicht bei
    /// verschiedenen Filmen) und „Abtrennen" (nicht bei Zwillingen).
    private func doppeltZeile(_ x: Duplikat) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                Text(x.title + ((x.year ?? 0) > 0 ? " (\(x.year ?? 0))" : "")).font(.headline)
                Text(x.art == "verschieden"
                     ? String(localized: "· verschiedene Filme an einem Eintrag", bundle: .bobcine, locale: .bobcine)
                     : String(localized: "· dieselbe Datei mehrfach", bundle: .bobcine, locale: .bobcine))
                    .font(.caption).foregroundStyle(Theme.label2)
                Spacer()
            }
            ForEach(x.files) { f in
                HStack(alignment: .center, spacing: 10) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(f.path)
                            .font(.system(.caption, design: .monospaced))
                            .foregroundStyle(Theme.label)
                            .lineLimit(2).truncationMode(.middle)
                            .textSelection(.enabled)
                        Text(f.formatZeile)
                            .font(.caption).foregroundStyle(Theme.label2)
                    }
                    Spacer(minLength: 8)
                    if x.istDoppelt(f) {
                        Text("doppelt — eine kann weg")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(Theme.bad)
                    }
                    if x.art != "verschieden" {
                        if f.isPreferred {
                            Text("gewählt").font(.caption.weight(.medium)).foregroundStyle(Theme.good)
                        } else {
                            Button("Diese nehmen") { Task { await nehmen(x, f) } }
                                .disabled(beschaeftigt != nil)
                        }
                    }
                    if x.art != "identisch" {
                        Button("Abtrennen") { Task { await abtrennen(f) } }
                            .disabled(beschaeftigt != nil)
                            .help(String(localized: "Ist ein anderer Film — als eigenen Titel führen", bundle: .bobcine, locale: .bobcine))
                    }
                }
            }
        }
        .controlSize(.small)
        .padding(.vertical, 4)
    }

    /// „Diese nehmen": die Datei für alle zum Standard des Titels machen.
    private func nehmen(_ x: Duplikat, _ f: MediaFile) async {
        beschaeftigt = x.itemId
        defer { beschaeftigt = nil }
        do {
            try await session.verwaltet { try await session.client.adminFassungWaehlen(itemId: x.itemId, fileId: f.id) }
            error = nil
        } catch {
            meldung = Session.text(error)
            return
        }
        await load()
    }

    /// „Abtrennen": die Datei wird ein eigener Titel, mit dem Namen, den
    /// ihr Dateiname hergibt.
    private func abtrennen(_ f: MediaFile) async {
        beschaeftigt = f.itemId
        defer { beschaeftigt = nil }
        do {
            try await session.verwaltet { try await session.client.adminDateiAbtrennen(f.id) }
            error = nil
        } catch {
            meldung = Session.text(error)
            return
        }
        await load()
    }

    /// „Teil 2 · 1080p · MKV · 4,2 GB", bei fehlender Datei mit „fehlt".
    private func dateiZeile(_ f: MediaFile) -> String {
        var teile = [String(localized: "Teil \(f.partNo)", bundle: .bobcine, locale: .bobcine)]
        if !f.formatZeile.isEmpty { teile.append(f.formatZeile) }
        if f.isMissing { teile.append(String(localized: "fehlt", bundle: .bobcine, locale: .bobcine)) }
        return teile.joined(separator: " · ")
    }

    private func zusammenfuehren(_ x: Duplikat) async {
        beschaeftigt = x.itemId
        defer { beschaeftigt = nil }
        do {
            let auftrag = try await session.verwaltet { try await session.client.adminTeileZusammenfuehren(x.itemId) }
            meldung = auftrag.status
            error = nil
        } catch {
            meldung = Session.text(error)
            return
        }
        await load()
    }

    private var alleLeer: Bool {
        guard let d = daten else { return true }
        return teile.isEmpty && doppelt.isEmpty && (d.missing ?? []).isEmpty
            && (d.unmatched ?? []).isEmpty && aufgeloest.isEmpty
    }

    private func load() async {
        error = nil
        do {
            daten = try await session.verwaltet { try await session.client.adminCleanup() }
            reihen = (try? await session.verwaltet { try await session.client.adminCollections() }) ?? []
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
    }

    private func zurueckholen(_ r: ReiheZeile) async {
        do {
            try await session.verwaltet { try await session.client.adminRestoreCollection(r.id) }
            await load()
        } catch {
            self.error = Session.text(error)
        }
    }
}

// MARK: - Konten und Einladungen

struct KontenView: View {
    @Environment(Session.self) private var session
    @State private var konten: [KontoEintrag] = []
    @State private var loading = true
    @State private var error: String?
    /// Das Profil, für das „entfernen?" gerade gefragt wird.
    @State private var zuEntfernen: KontoEintrag?

    var body: some View {
        List {
            Section {
                ForEach(konten) { k in
                    // Der Besitzer hat keine Grenzen; alle anderen lassen
                    // sich öffnen: Bibliotheken und Grenzen am Konto.
                    if k.isOwner {
                        kontoZeile(k)
                    } else {
                        NavigationLink {
                            KontoRechteView(konto: k) { await load() }
                        } label: {
                            kontoZeile(k)
                        }
                        .contextMenu {
                            if KontoEntfernenAbschnitt.erlaubt(k, session: session) {
                                Button("Profil entfernen …", role: .destructive) { zuEntfernen = k }
                            }
                        }
                    }
                }
            } footer: {
                Label("Du legst fest, was jemand sehen darf. Was er davon schaut, siehst du nicht.",
                      systemImage: "lock")
                    .font(.caption)
            }

            // Einladen (auch Kinderprofile) und die offenen Einladungen
            // mit „Zurückziehen" — MacVerwaltungMehr.swift.
            EinladenAbschnitt()
        }
        .overlay { if konten.isEmpty { Loading(loading: loading, error: error, retry: load) } }
        .seitenGrund()
        .navigationTitle(String(localized: "Konten und Rechte", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
        .confirmationDialog(Text(zuEntfernen.map { String(localized: "\($0.name) entfernen?", bundle: .bobcine, locale: .bobcine) } ?? ""),
                            isPresented: Binding(get: { zuEntfernen != nil }, set: { if !$0 { zuEntfernen = nil } }),
                            titleVisibility: .visible, presenting: zuEntfernen) { k in
            Button("Entfernen", role: .destructive) { Task { await entfernen(k) } }
            Button("Abbrechen", role: .cancel) {}
        } message: { k in
            Text("Das Profil verschwindet von allen Geräten, samt Verlauf, Merkliste, Bewertungen und eigenen Listen. Was \(k.name) in geteilte Listen anderer gelegt hat, bleibt dort. Das lässt sich nicht rückgängig machen.")
        }
    }

    /// „Profil entfernen …" aus dem Kontextmenü der Zeile.
    private func entfernen(_ k: KontoEintrag) async {
        let id = k.id
        do {
            try await session.verwaltet { try await session.client.adminDeleteAccount(id) }
        } catch {
            self.error = Session.text(error)
        }
        zuEntfernen = nil
        await load()
    }

    private func kontoZeile(_ k: KontoEintrag) -> some View {
        HStack(spacing: 12) {
            ProfilAvatar(name: k.name, avatar: k.avatar, accountId: k.id, size: 32)
            VStack(alignment: .leading, spacing: 2) {
                Text(k.name)
                Text(zeile(k)).font(.caption).foregroundStyle(Theme.label2)
            }
        }
        .padding(.vertical, 3)
    }

    /// „Haushalt · Gruppe „Familie" · 2 Bibliotheken · 3 Geräte · höchstens 2 gleichzeitig"
    private func zeile(_ k: KontoEintrag) -> String {
        var teile = [k.isOwner ? String(localized: "Besitzer", bundle: .bobcine, locale: .bobcine) : k.isKid ? String(localized: "Kinderprofil", bundle: .bobcine, locale: .bobcine) : String(localized: "Haushalt", bundle: .bobcine, locale: .bobcine)]
        if let g = k.groupName, !g.isEmpty {
            teile.append(k.isAdmin == true ? String(localized: "Gruppe „\(g)“ (verwaltet mit)", bundle: .bobcine, locale: .bobcine) : String(localized: "Gruppe „\(g)“", bundle: .bobcine, locale: .bobcine))
        }
        // Einzahl und Mehrzahl stehen im Katalog.
        let libs = (k.libraries ?? []).count
        teile.append(String(localized: "\(libs) Bibliotheken", bundle: .bobcine, locale: .bobcine))
        teile.append(String(localized: "\(k.devices) Geräte", bundle: .bobcine, locale: .bobcine))
        teile.append(String(localized: "höchstens \(k.limits.maxStreams) gleichzeitig", bundle: .bobcine, locale: .bobcine))
        if let bz = k.bildschirmzeit?.kontoText { teile.append(bz) }
        return teile.joined(separator: " · ")
    }

    private func load() async {
        error = nil
        do { konten = try await session.verwaltet { try await session.client.adminAccounts() } }
        catch { if APIClient.istAbbruch(error) { return }; self.error = Session.text(error) }
        loading = false
    }

}

// MARK: - Sicherung

/// Die zwei Sicherungen der Datenbank (sicherung.go): ansehen, jetzt
/// sichern, eine zurückholen. Nur für den Besitzer — der Server lässt
/// Mitverwalter hier gar nicht erst hinein, wie bei den Updates.
///
/// Wiederherstellen ersetzt den ganzen Stand: Konten, Listen, wo jemand im
/// Film steht. Darum die Rückfrage, und darum startet der Server danach
/// neu. Die Ansicht wartet das ab, statt in der Zwischenzeit „nicht
/// erreichbar" zu melden.
struct SicherungView: View {
    @Environment(Session.self) private var session
    @State private var daten: Sicherungen?
    @State private var loading = true
    @State private var error: String?
    @State private var sichertGerade = false
    /// Die Sicherung, für die gerade die Rückfrage offen ist.
    @State private var zuWiederherstellen: Sicherung?
    /// Was der Server zum Wiederherstellen sagt, und danach, ob er zurück ist.
    @State private var status: String?
    @State private var neustart: Task<Void, Never>?

    private var startetNeu: Bool { neustart != nil }

    var body: some View {
        List {
            if let status {
                Section {
                    HStack(spacing: 10) {
                        if startetNeu { ProgressView().controlSize(.small) }
                        Text(status)
                    }
                }
            }

            if let d = daten {
                Section {
                    if d.liste.isEmpty {
                        Text("Noch keine Sicherung. Bobcine sichert jede Nacht nach halb fünf — oder jetzt, mit dem Knopf unten.")
                            .foregroundStyle(Theme.label2)
                    }
                    ForEach(d.liste) { s in
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(s.name)
                                Text("\(s.tagText()) · \(s.groesse)")
                                    .font(.caption).foregroundStyle(Theme.label2)
                            }
                            Spacer()
                            Button("Wiederherstellen") { zuWiederherstellen = s }
                                .disabled(startetNeu || sichertGerade)
                        }
                        .padding(.vertical, 3)
                    }
                } header: {
                    Text("Sicherungen")
                } footer: { Group {
                    if let h = d.hinweis, !h.isEmpty { Text(h) }
                }.fussnote() }

                Section {
                    if let f = d.fehler, !f.isEmpty {
                        Label("Die letzte Sicherung ist gescheitert: \(f)",
                              systemImage: "exclamationmark.triangle")
                            .foregroundStyle(Theme.bad)
                    }
                    if let z = d.zuletzt, !z.isEmpty {
                        LabeledContent("Zuletzt gesichert", value: Sicherung.tagText(z))
                    }
                    Button(sichertGerade ? "Sichert …" : "Jetzt sichern") {
                        Task { await jetztSichern() }
                    }
                    .disabled(sichertGerade || startetNeu)
                }
            }
        }
        // Neu, sobald die Daten da sind: Das System mass die erste Zeile
        // sonst an der leeren Liste — ihre zweite Zeile und der Knopf
        // daneben waren abgeschnitten.
        .id(daten == nil)
        .overlay {
            if daten == nil { Loading(loading: loading, error: error, retry: load) }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Sicherung", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
        // Den Neustart nicht weiter abwarten, wenn niemand mehr hinschaut.
        // Der Server startet trotzdem; beim nächsten Öffnen ist er da.
        .onDisappear { neustart?.cancel(); neustart = nil }
        .confirmationDialog("Sicherung wiederherstellen?",
                            isPresented: Binding(get: { zuWiederherstellen != nil },
                                                 set: { if !$0 { zuWiederherstellen = nil } }),
                            presenting: zuWiederherstellen) { s in
            Button("Stand vom \(s.tagText()) wiederherstellen", role: .destructive) {
                zuWiederherstellen = nil
                Task { await wiederherstellen(s) }
            }
            Button("Abbrechen", role: .cancel) { zuWiederherstellen = nil }
        } message: { s in
            Text("Bobcine startet dafür neu und ist ein paar Sekunden nicht erreichbar. Der jetzige Stand wird durch den vom \(s.tagText()) ersetzt — was seitdem dazukam (Konten, Listen, wo jemand im Film steht), ist danach weg. Laufende Wiedergaben brechen ab.")
        }
    }

    private func load() async {
        error = nil
        do { daten = try await session.verwaltet { try await session.client.adminBackups() } }
        catch { if APIClient.istAbbruch(error) { return }; self.error = Session.text(error) }
        loading = false
    }

    private func jetztSichern() async {
        sichertGerade = true
        defer { sichertGerade = false }
        do {
            daten = try await session.verwaltet { try await session.client.adminBackupNow() }
        } catch {
            // Scheitert die Sicherung, antwortet der Server mit 500 und
            // merkt sich den Fehler. Neu laden zeigt ihn in der roten Zeile,
            // und ist er nicht erreichbar, sagt der Status es.
            status = Session.text(error)
            await load()
        }
    }

    private func wiederherstellen(_ s: Sicherung) async {
        do {
            let antwort = try await session.verwaltet { try await session.client.adminRestoreBackup(s.nr) }
            status = antwort.status
        } catch {
            status = Session.text(error)
            return
        }
        neustart = Task { await neustartAbwarten() }
    }

    /// Der Server antwortet, wartet eine Sekunde und startet neu. Erst
    /// abwarten, bis er weg ist — sonst hielte die App den alten Prozess
    /// für den neuen —, dann, bis er wieder da ist. `hello` braucht weder
    /// Anmeldung noch Verwaltungssperre und eignet sich darum zum Klopfen.
    private func neustartAbwarten() async {
        let client = session.client
        // Höchstens acht Sekunden auf das Verschwinden warten. Wer schneller
        // neu startet, als wir klopfen, ist danach einfach gleich wieder da.
        for _ in 0..<16 {
            if Task.isCancelled { return }
            if (try? await client.hello()) == nil { break }
            try? await Task.sleep(for: .milliseconds(500))
        }
        // Dann bis zu anderthalb Minuten auf das Zurückkommen. Eine grosse
        // Datenbank prüft der Server beim Start, das kann dauern.
        var zurueck = false
        for _ in 0..<60 {
            if Task.isCancelled { return }
            if (try? await client.hello()) != nil { zurueck = true; break }
            try? await Task.sleep(for: .milliseconds(1500))
        }
        if Task.isCancelled { return }
        neustart = nil
        if zurueck {
            status = String(localized: "Bobcine ist wieder da und arbeitet mit der Sicherung.", bundle: .bobcine, locale: .bobcine)
            // Nach dem Neustart kann die Verwaltungssperre wieder gelten —
            // dann fragt `verwaltet` beim Laden ganz normal nach dem Code.
            await load()
        } else {
            status = String(localized: "Bobcine antwortet noch nicht. Läuft der Server? Öffne die Seite in einer Minute noch einmal.", bundle: .bobcine, locale: .bobcine)
        }
    }
}

// MARK: - Uhrzeiten

/// Der Server schreibt Uhrzeiten als „HH:MM"; ein DatePicker will ein
/// Datum. Nur Stunde und Minute zählen — der Tag ist heute und egal.
enum Uhrzeit {
    static func datum(_ text: String) -> Date {
        let teile = text.split(separator: ":").compactMap { Int($0) }
        let stunde = teile.count > 0 ? teile[0] : 4
        let minute = teile.count > 1 ? teile[1] : 0
        return Calendar.current.date(bySettingHour: min(max(stunde, 0), 23),
                                     minute: min(max(minute, 0), 59),
                                     second: 0, of: Date()) ?? Date()
    }

    static func text(_ datum: Date) -> String {
        let z = Calendar.current.dateComponents([.hour, .minute], from: datum)
        return String(format: "%02d:%02d", z.hour ?? 0, z.minute ?? 0)
    }

    /// Ein „HH:MM"-Feld als Datum für einen DatePicker.
    static func bindung(_ wert: Binding<String>) -> Binding<Date> {
        Binding(get: { datum(wert.wrappedValue) }, set: { wert.wrappedValue = text($0) })
    }
}

/// „12. Okt. 2026, 04:01" — oder ein Strich, wenn es noch nichts gibt.
private func zeitText(_ datum: Date?) -> String {
    datum.map(Sprache.zeitpunkt) ?? "–"
}

// MARK: - Grenzen

/// Die Grenzen eines Kontos oder einer Gruppe zum Bearbeiten.
struct GrenzenEntwurf: Equatable {
    var maxStreams = 2
    var maxAge = 18
    var maxDownloads = 20
    var allowUnrated = true
    var allowTranscode = true
    var allowDownload = true
    /// Wird nicht hier eingestellt, aber beim Speichern mitgeschickt.
    var remoteQuality = "1080p"

    init() {}

    init(_ l: Limits) {
        maxStreams = l.maxStreams
        maxAge = l.maxAge
        maxDownloads = l.maxDownloads
        allowUnrated = l.allowUnrated
        allowTranscode = l.allowTranscode
        allowDownload = l.allowDownload
        remoteQuality = l.remoteQuality.isEmpty ? "1080p" : l.remoteQuality
    }

    var limits: Limits {
        Limits(maxAge: maxAge, allowUnrated: allowUnrated, maxStreams: maxStreams,
               allowTranscode: allowTranscode, allowDownload: allowDownload,
               maxDownloads: maxDownloads, remoteQuality: remoteQuality)
    }
}

/// Dieselben Felder wie im Browser: gleichzeitig, Altersfreigabe,
/// Downloads, und was jemand darf.
struct GrenzenFelder: View {
    @Binding var entwurf: GrenzenEntwurf

    var body: some View {
        Stepper("Gleichzeitig: \(entwurf.maxStreams)", value: $entwurf.maxStreams, in: 1...20)
        // -1 heisst „ohne Grenze"; 0 ist „nur FSK 0" (früher hiess 0 „alle").
        Picker("Bis Altersfreigabe", selection: $entwurf.maxAge) {
            ForEach([-1, 0, 6, 12, 16, 18], id: \.self) { n in
                Text(n < 0 ? "ohne Grenze" : "bis FSK \(n)").tag(n)
            }
        }
        Stepper("Downloads: \(entwurf.maxDownloads)", value: $entwurf.maxDownloads, in: 0...500, step: 5)
        Toggle("Ungeprüfte Titel", isOn: $entwurf.allowUnrated)
        Toggle("Umwandeln", isOn: $entwurf.allowTranscode)
        Toggle("Herunterladen", isOn: $entwurf.allowDownload)
    }
}

// MARK: - Rechte eines Kontos

/// Bibliotheken und Grenzen eines einzelnen Kontos. Steckt es in einer
/// Gruppe, ruhen diese Einträge, solange es drin ist. Speichern verlangt
/// eine Bestätigung — der Dialog dazu kommt von selbst.
struct KontoRechteView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let konto: KontoEintrag
    let fertig: @MainActor () async -> Void

    @State private var bibliotheken: [Library] = []
    @State private var auswahl: Set<String>
    @State private var grenzen: GrenzenEntwurf
    @State private var fehler: String?
    @State private var speichert = false
    @State private var rolle: String

    init(konto: KontoEintrag, fertig: @escaping @MainActor () async -> Void) {
        self.konto = konto
        self.fertig = fertig
        _rolle = State(initialValue: konto.rolle)
        _auswahl = State(initialValue: Set(konto.libraries ?? []))
        _grenzen = State(initialValue: GrenzenEntwurf(konto.limits))
    }

    var body: some View {
        Form {
            if session.isOwner {
                Section {
                    Picker("Rechte", selection: $rolle) {
                        Text("Nur schauen").tag("schauen")
                        Text("Verwaltet mit").tag("verwalten")
                        Text("Vollzugriff").tag("voll")
                    }
                    .onChange(of: rolle) { _, neu in
                        guard neu != konto.rolle else { return }
                        Task {
                            do {
                                _ = try await session.verwaltet {
                                    try await session.client.adminSetRolle(konto.id, rolle: neu)
                                }
                                await fertig()
                            } catch {
                                fehler = Session.text(error)
                                rolle = konto.rolle
                            }
                        }
                    }
                } footer: { Group {
                    Text("Verwaltet mit: Bibliotheken prüfen, Konten ohne Verwaltung, Wünsche, Protokoll. Vollzugriff: alles wie der Besitzer — auch Gruppen, Rechte, Updates und Sicherungen. Wer was schaut, sieht niemand.")
                        .font(.caption)
                }.fussnote() }
            }
            if let g = konto.groupName, !g.isEmpty {
                Section {
                    Label("Steckt in der Gruppe „\(g)“. Solange gelten deren Bibliotheken und Grenzen; was hier steht, ruht.", systemImage: "person.3")
                        .foregroundStyle(Theme.label2)
                }
            }
            Section("Bibliotheken") {
                if bibliotheken.isEmpty {
                    Text("Noch keine Bibliotheken.").foregroundStyle(Theme.label2)
                }
                ForEach(bibliotheken) { l in
                    Toggle(l.name, isOn: Binding(
                        get: { auswahl.contains(l.id) },
                        set: { an in if an { auswahl.insert(l.id) } else { auswahl.remove(l.id) } }))
                }
            }
            Section("Grenzen") {
                GrenzenFelder(entwurf: $grenzen)
            }
            // Kinderprofile: Zeitfenster und Tagesgrenze (bildschirmzeit.js).
            if konto.isKid, konto.verwaltbar != false, let bz = konto.bildschirmzeit {
                Section {
                    NavigationLink {
                        BildschirmzeitBearbeitenView(konto: konto, stand: bz) { await fertig() }
                    } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(bz.regel.aktiv ? "Eingeschaltet" : "Aus")
                            Text(bz.standText).font(.caption).foregroundStyle(Theme.label2)
                        }
                    }
                } header: {
                    Text("Bildschirmzeit")
                }
            }
            // Den eigenen Schutz ändert jede Person selbst (Profil →
            // Profil schützen); der des Besitzers lässt sich hier nicht
            // zurücksetzen.
            if !konto.isOwner, konto.id != session.me?.account.id {
                SperreZuruecksetzen(konto: konto)
            }
            if KontoEntfernenAbschnitt.erlaubt(konto, session: session) {
                KontoEntfernenAbschnitt(konto: konto) {
                    await fertig()
                    dismiss()
                }
            }
            if let fehler {
                Section { Text(fehler).foregroundStyle(Theme.bad) }
            }
            Section {
                HStack {
                    Spacer()
                    Button(speichert ? "Speichert …" : "Speichern") { Task { await speichern() } }
                        .buttonStyle(.borderedProminent)
                        .keyboardShortcut(.defaultAction)
                        .disabled(speichert)
                }
            } footer: {
                Label("Du legst fest, was \(konto.name) sehen darf. Was davon geschaut wird, siehst du nicht.",
                      systemImage: "lock")
                    .font(.caption)
            }
        }
        .formStyle(.grouped)
        .seitenGrund()
        .navigationTitle(konto.name)
        .task {
            bibliotheken = (try? await session.verwaltet { try await session.client.adminLibraries() }) ?? []
        }
    }

    private func speichern() async {
        speichert = true
        defer { speichert = false }
        // In der Reihenfolge der Bibliotheken, nicht in der der Klicks.
        let libs = bibliotheken.map(\.id).filter { auswahl.contains($0) }
        let limits = grenzen.limits
        let id = konto.id
        do {
            try await session.verwaltet {
                try await session.client.adminSetAccountLimits(id, limits: limits, libraries: libs)
            }
            fehler = nil
            await fertig()
            dismiss()
        } catch {
            fehler = Session.text(error)
        }
    }
}

// MARK: - Gruppen

/// Gruppen bündeln Rechte (app.js: viewAdminGroups). Nur der Besitzer.
/// Anlegen, Ändern, Auflösen und Zuordnen verlangen eine Bestätigung —
/// PIN, Passwort oder Code noch einmal; den Dialog bringt
/// `session.verwaltet` von selbst.
struct GruppenView: View {
    @Environment(Session.self) private var session
    @State private var gruppen: [Gruppe] = []
    @State private var bibliotheken: [Library] = []
    @State private var konten: [KontoEintrag] = []
    @State private var loading = true
    @State private var error: String?
    @State private var meldung: String?

    /// Die Gruppe, die gerade bearbeitet wird — nil: eine neue.
    @State private var bearbeitet: Gruppe?
    @State private var name = ""
    /// "schauen", "verwalten" oder "voll".
    @State private var rechte = "schauen"
    @State private var auswahl: Set<String> = []
    @State private var grenzen = GrenzenEntwurf()
    @State private var speichert = false
    /// Was im Menü einer Person gewählt ist, bis der Server es bestätigt.
    @State private var zuordnung: [String: String] = [:]

    private var andere: [KontoEintrag] { konten.filter { !$0.isOwner } }

    var body: some View {
        Form {
            Section {
                Label("Wer in einer Gruppe ist, bekommt deren Bibliotheken und Grenzen; die eigenen Einträge am Konto ruhen solange. Was jemand schaut, sieht keine Gruppe — auch keine mit Verwaltung.", systemImage: "lock")
                    .font(.callout)
                    .foregroundStyle(Theme.label2)
            }
            if let meldung {
                Section { Label(meldung, systemImage: "info.circle") }
            }
            Section("Gruppen") {
                if gruppen.isEmpty {
                    Text("Noch keine Gruppe.").foregroundStyle(Theme.label2)
                }
                ForEach(gruppen) { g in gruppenZeile(g) }
            }
            formular
            if !andere.isEmpty {
                Section("Wer gehört wohin") {
                    ForEach(andere) { k in zuordnungZeile(k) }
                }
            }
        }
        .formStyle(.grouped)
        .overlay {
            if gruppen.isEmpty && konten.isEmpty {
                Loading(loading: loading, error: error, retry: load)
            }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Gruppen", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
    }

    private func gruppenZeile(_ g: Gruppe) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 8) {
                    Text(g.name)
                    if g.vollzugriff == true {
                        Text("Vollzugriff")
                            .font(.caption2.weight(.medium))
                            .foregroundStyle(.orange)
                            .padding(.horizontal, 7).padding(.vertical, 2)
                            .background(Capsule().fill(Color.orange.opacity(0.18)))
                    } else if g.verwaltung {
                        Text("Verwaltung")
                            .font(.caption2.weight(.medium))
                            .foregroundStyle(Theme.accent)
                            .padding(.horizontal, 7).padding(.vertical, 2)
                            .background(Capsule().fill(Theme.accent.opacity(0.16)))
                    }
                }
                Text(g.zeile).font(.caption).foregroundStyle(Theme.label2)
            }
            Spacer()
            Button("Bearbeiten") { bearbeiten(g) }
            Button("Auflösen", role: .destructive) { Task { await aufloesen(g) } }
        }
        .controlSize(.small)
        .padding(.vertical, 3)
    }

    @ViewBuilder
    private var formular: some View {
        Section {
            TextField("Name", text: $name, prompt: Text("z. B. Familie, Gäste, Mitverwalter"))
            Picker("Rechte in der Verwaltung", selection: $rechte) {
                Text("Keine — nur schauen").tag("schauen")
                Text("Verwaltet mit — alles ausser Gruppen, Rechten, Updates").tag("verwalten")
                Text("Vollzugriff — alles wie der Besitzer").tag("voll")
            }
            Text("Wer was schaut, sieht auch mit Vollzugriff niemand.")
                .font(.caption).foregroundStyle(Theme.label2)
        } header: {
            Text(bearbeitet.map { String(localized: "„\($0.name)“ bearbeiten", bundle: .bobcine, locale: .bobcine) } ?? String(localized: "Neue Gruppe", bundle: .bobcine, locale: .bobcine))
        }
        Section("Bibliotheken") {
            if bibliotheken.isEmpty {
                Text("Noch keine Bibliotheken.").foregroundStyle(Theme.label2)
            }
            ForEach(bibliotheken) { l in
                Toggle(l.name, isOn: Binding(
                    get: { auswahl.contains(l.id) },
                    set: { an in if an { auswahl.insert(l.id) } else { auswahl.remove(l.id) } }))
            }
        }
        Section("Grenzen") {
            GrenzenFelder(entwurf: $grenzen)
        }
        Section {
            HStack {
                Spacer()
                if bearbeitet != nil {
                    Button("Abbrechen") { neu() }
                }
                Button(speichert ? "Speichert …" : bearbeitet == nil ? "Anlegen" : "Speichern") {
                    Task { await speichern() }
                }
                .buttonStyle(.borderedProminent)
                .disabled(speichert || name.trimmingCharacters(in: .whitespaces).isEmpty)
            }
        }
    }

    private func zuordnungZeile(_ k: KontoEintrag) -> some View {
        let wahl = Binding<String>(
            get: { zuordnung[k.id] ?? k.groupId ?? "" },
            set: { neu in
                zuordnung[k.id] = neu
                Task { await zuordnen(k, neu) }
            })
        return Picker(selection: wahl) {
            Text("keine Gruppe").tag("")
            ForEach(gruppen) { g in
                Text(g.name).tag(g.id)
            }
        } label: {
            HStack(spacing: 10) {
                ProfilAvatar(name: k.name, avatar: k.avatar, accountId: k.id, size: 26)
                Text(k.name)
            }
        }
    }

    private func bearbeiten(_ g: Gruppe) {
        bearbeitet = g
        name = g.name
        rechte = g.vollzugriff == true ? "voll" : g.verwaltung ? "verwalten" : "schauen"
        auswahl = Set(g.bibliotheken)
        grenzen = GrenzenEntwurf(g.limits)
    }

    /// Das Formular leeren — für eine neue Gruppe.
    private func neu() {
        bearbeitet = nil
        name = ""
        rechte = "schauen"
        auswahl = []
        grenzen = GrenzenEntwurf()
    }

    private func speichern() async {
        let n = name.trimmingCharacters(in: .whitespaces)
        guard !n.isEmpty else { return }
        speichert = true
        defer { speichert = false }
        let libs = bibliotheken.map(\.id).filter { auswahl.contains($0) }
        let limits = grenzen.limits
        let verw = rechte != "schauen"
        let voll = rechte == "voll"
        let id = bearbeitet?.id
        do {
            if let id {
                _ = try await session.verwaltet {
                    try await session.client.adminUpdateGroup(id, name: n, verwaltung: verw, vollzugriff: voll,
                                                              libraries: libs, limits: limits)
                }
            } else {
                _ = try await session.verwaltet {
                    try await session.client.adminCreateGroup(name: n, verwaltung: verw, vollzugriff: voll,
                                                              libraries: libs, limits: limits)
                }
            }
            meldung = "Gespeichert."
            neu()
            await load()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func aufloesen(_ g: Gruppe) async {
        do {
            try await session.verwaltet { try await session.client.adminDeleteGroup(g.id) }
            meldung = String(localized: "Gruppe aufgelöst — die Konten behalten ihre eigenen Einträge.", bundle: .bobcine, locale: .bobcine)
            if bearbeitet?.id == g.id { neu() }
            await load()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func zuordnen(_ k: KontoEintrag, _ gruppe: String) async {
        do {
            try await session.verwaltet { try await session.client.adminSetAccountGroup(k.id, groupId: gruppe) }
            meldung = gruppe.isEmpty ? String(localized: "\(k.name) ist aus der Gruppe genommen.", bundle: .bobcine, locale: .bobcine) : String(localized: "\(k.name) ist zugeordnet.", bundle: .bobcine, locale: .bobcine)
        } catch {
            meldung = Session.text(error)
        }
        // Abgebrochen oder geklappt: was gilt, sagt der Server.
        await load()
        zuordnung[k.id] = nil
    }

    private func load() async {
        error = nil
        do {
            gruppen = try await session.verwaltet { try await session.client.adminGroups() }
            bibliotheken = try await session.verwaltet { try await session.client.adminLibraries() }
            konten = try await session.verwaltet { try await session.client.adminAccounts() }
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
    }
}

// MARK: - Updates

/// Neue Fassungen von Bobcine — nachsehen, einsetzen, planen (app.js:
/// viewAdminUpdate). Nur der Besitzer. Von den Wiedergaben
/// zählt nur die Zahl, keine Namen.
struct UpdatesView: View {
    @Environment(Session.self) private var session
    @State private var stand: UpdateStand?
    @State private var loading = true
    @State private var error: String?
    @State private var meldung: String?
    @State private var arbeitet = false
    /// Laufen Wiedergaben, fragt die Ansicht vor dem Aktualisieren nach.
    @State private var trotzdemFrage = false
    /// Der Aktualisierer holt gerade das neue Abbild: seit wann, und von
    /// welcher Fassung aus. Die Ansicht fragt solange /hello, bis eine
    /// andere Fassung antwortet — oder der Aktualisierer einen Fehler meldet.
    @State private var wartetSeit: Date?
    @State private var wartetVon = ""
    @State private var wartetLange = false

    // Die Einstellungen, wie sie im Formular stehen.
    @State private var pruefen = "taeglich"
    @State private var pruefZeit = "04:00"
    @State private var auto = "aus"
    @State private var fensterVon = "03:00"
    @State private var fensterBis = "05:00"
    @State private var token = ""

    var body: some View {
        Form {
            if let meldung {
                Section { Label(meldung, systemImage: "info.circle") }
            }
            if let u = stand {
                Section("Stand") {
                    if wartetSeit != nil {
                        wartenZeile(u)
                    } else {
                        standZeile(u)
                    }
                    if u.altesAbbild == true {
                        VStack(alignment: .leading, spacing: 4) {
                            Text("Neuer Name des Abbilds")
                            Text("Dieser Container läuft noch unter dem früheren Abbild \(u.altesAbbildName ?? "ghcr.io/ada462790-beep/bobine"). Updates kommen dort weiter an. Zum Umstellen in der docker-compose.yml bei „image:“ \(u.neuesAbbild ?? "ghcr.io/ada462790-beep/bobcine"):latest eintragen und das Projekt neu erstellen (Container Manager: Projekt › Aktion › Erstellen) — Daten und Einstellungen bleiben.")
                                .font(.caption).foregroundStyle(Theme.label2)
                                .textSelection(.enabled)
                        }
                    }
                    HStack(spacing: 10) {
                        Button("Jetzt prüfen") { Task { await pruefenJetzt() } }
                            .disabled(arbeitet)
                        if let url = URL(string: u.releaseSeite) {
                            Link("Alle Veröffentlichungen", destination: url)
                        }
                        Spacer()
                        Text(wiedergabenText(u.wiedergaben))
                            .font(.caption).foregroundStyle(Theme.label2)
                    }
                    .controlSize(.small)
                }

                Section {
                    HStack {
                        Picker("Täglich nachsehen", selection: $pruefen) {
                            Text("aus").tag("aus")
                            Text("täglich um").tag("taeglich")
                        }
                        DatePicker("Uhrzeit", selection: Uhrzeit.bindung($pruefZeit),
                                   displayedComponents: .hourAndMinute)
                            .labelsHidden()
                            .fixedSize()
                            .disabled(pruefen == "aus")
                    }
                    HStack {
                        Picker("Von selbst aktualisieren", selection: $auto) {
                            Text("aus").tag("aus")
                            Text("nur im Zeitfenster").tag("fenster")
                        }
                        Text("von").foregroundStyle(Theme.label2)
                        DatePicker("von", selection: Uhrzeit.bindung($fensterVon),
                                   displayedComponents: .hourAndMinute)
                            .labelsHidden()
                            .fixedSize()
                        Text("bis").foregroundStyle(Theme.label2)
                        DatePicker("bis", selection: Uhrzeit.bindung($fensterBis),
                                   displayedComponents: .hourAndMinute)
                            .labelsHidden()
                            .fixedSize()
                    }
                    .disabled(u.container && !u.perAktualisierer)
                } header: {
                    Text("Von selbst")
                } footer: { Group {
                    if u.perAktualisierer {
                        Text("Läuft im Fenster eine Wiedergabe, wartet Bobcine und versucht es später nochmal. Im Container bittet Bobcine dafür den Aktualisierer.")
                    } else if u.container {
                        Text("Läuft im Fenster eine Wiedergabe, wartet Bobcine und versucht es später nochmal. Im Container geht das nur mit dem Aktualisierer — siehe oben.")
                    } else {
                        Text("Läuft im Fenster eine Wiedergabe, wartet Bobcine und versucht es später nochmal.")
                    }
                }.fussnote() }

                Section {
                    if u.tokenUngueltig {
                        Text("GitHub nimmt das Token nicht an — meist ist es abgelaufen. Trag hier ein neues ein, dann kommen die Updates wieder durch. Bist du nicht Besitzer des Repositorys, nimm ein klassisches Token mit dem Bereich „repo“ — feingranulare gelten nur für eigene Repositories.")
                            .foregroundStyle(Theme.bad)
                    }
                    SecureField("GitHub-Token", text: $token,
                                prompt: Text(u.tokenGesetzt ? "neues Token, ghp_… oder github_pat_…"
                                                            : "ghp_… oder github_pat_…"))
                    Text(tokenHinweis(u)).font(.caption).foregroundStyle(Theme.label2)
                    if u.tokenQuelle == "verwaltung" {
                        Button("Token entfernen", role: .destructive) {
                            Task { await speichern(token: "") }
                        }
                        .disabled(arbeitet)
                    }
                } header: {
                    Text("Zugang")
                }

                Section {
                    HStack {
                        Spacer()
                        Button("Speichern") {
                            let t = token.trimmingCharacters(in: .whitespacesAndNewlines)
                            Task { await speichern(token: t.isEmpty ? nil : t) }
                        }
                        .buttonStyle(.borderedProminent)
                        .disabled(arbeitet)
                    }
                }

                Section("Protokoll") {
                    let protokoll = u.protokoll ?? []
                    if protokoll.isEmpty {
                        Text("Noch keine Aktualisierung.").foregroundStyle(Theme.label2)
                    }
                    ForEach(protokoll) { p in protokollZeile(p) }
                }
            }
        }
        .formStyle(.grouped)
        .overlay {
            if stand == nil { Loading(loading: loading, error: error, retry: load) }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Updates", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
        .confirmationDialog(wiedergabenFrage, isPresented: $trotzdemFrage, titleVisibility: .visible) {
            Button("Trotzdem") { Task { await aktualisieren(trotzdem: true) } }
            Button("Lieber später", role: .cancel) {}
        } message: {
            Text("Beim Neustart bricht sie ab. Trotzdem jetzt aktualisieren?")
        }
    }

    @ViewBuilder
    private func standZeile(_ u: UpdateStand) -> some View {
        if u.gibtNeueres, let n = u.neueste {
            HStack(alignment: .top, spacing: 12) {
                Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(Theme.warn)
                VStack(alignment: .leading, spacing: 4) {
                    Text("Bobcine \(n.version) ist da — du hast \(u.installiert)")
                    HStack(spacing: 6) {
                        Text("veröffentlicht \(zeitText(n.published))")
                        if let url = URL(string: n.url) {
                            Link("Was sich geändert hat", destination: url)
                        }
                    }
                    .font(.caption).foregroundStyle(Theme.label2)
                    if u.container, !u.perAktualisierer {
                        ohneAktualisierer(u)
                    }
                    if let code = u.aktualisiererFehler {
                        Text(AktualisiererStand.fehlerText(code))
                            .font(.caption).foregroundStyle(Theme.bad)
                    }
                }
                Spacer()
                // Im Container ohne Aktualisierer tauscht man das Abbild von
                // aussen; die Anleitung steht links.
                if !u.container || u.perAktualisierer {
                    Button(u.laeuft ? "Läuft …" : "Jetzt aktualisieren") {
                        Task { await aktualisieren(trotzdem: false) }
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(u.laeuft || arbeitet)
                }
            }
        } else {
            HStack(alignment: .top, spacing: 12) {
                Image(systemName: u.fehler != nil ? "exclamationmark.triangle.fill" : "checkmark.circle.fill")
                    .foregroundStyle(u.fehler != nil ? Theme.bad : Theme.good)
                VStack(alignment: .leading, spacing: 4) {
                    Text(standText(u))
                    Text(u.fehler ?? String(localized: "zuletzt geprüft \(zeitText(u.geprueft))", bundle: .bobcine, locale: .bobcine))
                        .font(.caption).foregroundStyle(Theme.label2)
                }
            }
        }
    }

    /// Im Container ohne Aktualisierer: wie man ihn einrichtet, und wie es
    /// ohne ihn geht (app.js: ohneAkt).
    @ViewBuilder
    private func ohneAktualisierer(_ u: UpdateStand) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("Im Container tauscht man das Abbild als Ganzes. Mit dem Aktualisierer — einmal in der docker-compose.yml eingerichtet — gibt es hier den Knopf „Jetzt aktualisieren“.")
            if let url = anleitungsSeite(u) {
                Link("So geht’s", destination: url)
            }
            if u.aktualisiererHalb == true {
                Text("BOBCINE_AKTUALISIERER_URL (als http://…) und BOBCINE_AKTUALISIERER_TOKEN müssen beide gesetzt sein.")
                    .foregroundStyle(Theme.warn)
            }
            Text("Ohne ihn: im Container Manager Projekt › Aktion › Erstellen (mit „pull_policy: always“), sonst docker compose pull && docker compose up -d.")
        }
        .font(.caption).foregroundStyle(Theme.label2)
        .textSelection(.enabled)
    }

    /// Die Anleitung im README — auf Englisch die englische Fassung.
    private func anleitungsSeite(_ u: UpdateStand) -> URL? {
        var repo = u.releaseSeite
        if repo.hasSuffix("/releases") { repo = String(repo.dropLast("/releases".count)) }
        guard !repo.isEmpty else { return nil }
        let englisch = Locale.bobcine.identifier.hasPrefix("en")
        return URL(string: englisch ? repo + "/blob/main/README.en.md#one-click-updates" : repo + "#updates-per-knopfdruck")
    }

    /// Während der Aktualisierer arbeitet: Kreisel und ein Satz; nach zehn
    /// Minuten ohne neue Fassung ein Hinweis, wo man nachsieht.
    private func wartenZeile(_ u: UpdateStand) -> some View {
        HStack(alignment: .top, spacing: 12) {
            ProgressView().controlSize(.small)
            VStack(alignment: .leading, spacing: 4) {
                Text("Wird aktualisiert — Bobcine startet gleich neu")
                Text("Der Aktualisierer holt das neue Abbild. Diese Seite meldet sich, sobald Bobcine wieder da ist.")
                    .font(.caption).foregroundStyle(Theme.label2)
                if wartetLange {
                    Text("Nach zehn Minuten läuft noch immer \(wartetVon). Ist der Aktualisierer erreichbar, und gibt es das neue Abbild schon? Näheres im Protokoll unten und im Container Manager.")
                        .font(.caption).foregroundStyle(Theme.warn)
                }
            }
        }
    }

    private func standText(_ u: UpdateStand) -> String {
        guard u.fehler == nil, let n = u.neueste else { return "Bobcine \(u.installiert)" } // sprache: fest
        if u.installiert == "dev" {
            return String(localized: "Bobcine dev — aus dem Quelltext gebaut, neueste Veröffentlichung ist \(n.version)", bundle: .bobcine, locale: .bobcine)
        }
        return String(localized: "Bobcine \(u.installiert) — auf dem neuesten Stand", bundle: .bobcine, locale: .bobcine)
    }

    private func tokenHinweis(_ u: UpdateStand) -> String {
        if u.tokenQuelle == "umgebung" {
            return String(localized: "Kommt aus BOBCINE_GITHUB_TOKEN (docker-compose.yml). Ein Token hier hat Vorrang — so lässt sich ein abgelaufenes ersetzen, ohne den Container anzufassen.", bundle: .bobcine, locale: .bobcine)
        }
        if u.tokenGesetzt {
            return String(localized: "Ist eingetragen. Ein neues ersetzt das alte; es wird gespeichert, aber nie wieder angezeigt.", bundle: .bobcine, locale: .bobcine)
        }
        return String(localized: "Optional — nur nötig, wenn die Updates aus einem privaten Repository kommen. Wird gespeichert, aber nie wieder angezeigt.", bundle: .bobcine, locale: .bobcine)
    }

    private func protokollZeile(_ p: UpdateEintrag) -> some View {
        let farbe: Color = p.ergebnis == "ok" ? Theme.good : p.ergebnis == "fehler" ? Theme.bad : Theme.label2
        return VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 10) {
                Text(zeitText(p.at))
                    .font(.caption).monospacedDigit().foregroundStyle(Theme.label2)
                    .frame(width: 140, alignment: .leading)
                Text("\(p.von) → \(p.nach)")
                if p.auto {
                    Text("von selbst").font(.caption).foregroundStyle(Theme.label2)
                }
                Spacer()
                Text(p.ergebnisText)
                    .font(.caption2.weight(.medium))
                    .foregroundStyle(farbe)
                    .padding(.horizontal, 7).padding(.vertical, 3)
                    .background(Capsule().fill(farbe.opacity(0.16)))
            }
            if let notiz = p.notiz, !notiz.isEmpty {
                Text(notiz).font(.caption).foregroundStyle(Theme.label2)
                    .padding(.leading, 150)
            }
        }
        .padding(.vertical, 2)
    }

    private func wiedergabenText(_ n: Int) -> String {
        switch n {
        case 0: String(localized: "gerade schaut niemand", bundle: .bobcine, locale: .bobcine)
        // Grob gezählt (der Server rundet und frischt selten auf) — darum
        // „mindestens", wie im Browser.
        default: String(localized: "mindestens \(n) Wiedergaben laufen", bundle: .bobcine, locale: .bobcine)
        }
    }

    private var wiedergabenFrage: String {
        let n = stand?.wiedergaben ?? 0
        return n >= 1 ? String(localized: "\(n) Wiedergaben laufen gerade", bundle: .bobcine, locale: .bobcine) : String(localized: "Es laufen Wiedergaben", bundle: .bobcine, locale: .bobcine)
    }

    /// Den Stand zeigen und das Formular damit füllen.
    private func uebernehmen(_ u: UpdateStand) {
        stand = u
        pruefen = u.einstellung.pruefen
        pruefZeit = u.einstellung.pruefZeit
        auto = u.einstellung.auto
        fensterVon = u.einstellung.fensterVon
        fensterBis = u.einstellung.fensterBis
    }

    private func load() async {
        error = nil
        do {
            let u = try await session.verwaltet { try await session.client.adminUpdate() }
            uebernehmen(u)
            // Ein Auftrag an den Aktualisierer läuft schon (von hier oder
            // aus dem Browser): mitwarten.
            if u.perAktualisierer, u.laeuft, u.aktualisiererStand != nil, wartetSeit == nil {
                Task { await aufNeueFassungWarten(von: u.installiert) }
            }
        } catch {
            if APIClient.istAbbruch(error) { return }
            // Steht schon ein Stand da, bleibt er — etwa während Bobcine nach
            // dem Aktualisieren neu startet.
            if stand == nil { self.error = Session.text(error) } else { meldung = Session.text(error) }
        }
        loading = false
    }

    private func pruefenJetzt() async {
        arbeitet = true
        defer { arbeitet = false }
        meldung = String(localized: "Sieht bei GitHub nach …", bundle: .bobcine, locale: .bobcine)
        do {
            uebernehmen(try await session.verwaltet { try await session.client.adminUpdateCheck() })
            meldung = nil
        } catch {
            meldung = Session.text(error)
        }
    }

    /// `token`: nil lässt es, wie es ist; leer entfernt es.
    private func speichern(token neu: String?) async {
        arbeitet = true
        defer { arbeitet = false }
        let p = pruefen, pz = pruefZeit, a = auto, von = fensterVon, bis = fensterBis
        do {
            let u = try await session.verwaltet {
                try await session.client.adminUpdateSettings(pruefen: p, pruefZeit: pz, auto: a,
                                                             fensterVon: von, fensterBis: bis, token: neu)
            }
            uebernehmen(u)
            token = ""
            meldung = neu == "" ? String(localized: "Token entfernt.", bundle: .bobcine, locale: .bobcine) : "Gespeichert."
        } catch {
            meldung = Session.text(error)
        }
    }

    private func aktualisieren(trotzdem: Bool) async {
        if stand?.perAktualisierer == true {
            await perAktualisierer(trotzdem: trotzdem)
            return
        }
        arbeitet = true
        defer { arbeitet = false }
        do {
            let lauf = try await session.verwaltet { try await session.client.adminUpdateRun(trotzdem: trotzdem) }
            meldung = String(localized: "Bobcine \(lauf.nach) wird eingesetzt — gleich startet es neu.", bundle: .bobcine, locale: .bobcine)
            try? await Task.sleep(for: .seconds(8))
            await load()
        } catch BobcineError.server(_, 409) {
            // Es laufen Wiedergaben: die frische Zahl holen, dann fragen.
            await load()
            trotzdemFrage = true
        } catch {
            meldung = Session.text(error)
        }
    }

    /// Im Container: den Aktualisierer bitten (POST /admin/update/container).
    /// Bobcine startet dabei neu; die Seite wartet auf die neue Fassung.
    private func perAktualisierer(trotzdem: Bool) async {
        arbeitet = true
        defer { arbeitet = false }
        let von = stand?.installiert ?? ""
        do {
            _ = try await session.verwaltet { try await session.client.adminUpdateContainer(trotzdem: trotzdem) }
            meldung = nil
            Task { await aufNeueFassungWarten(von: von) }
        } catch BobcineError.server(_, 409) {
            await load()
            trotzdemFrage = true
        } catch {
            meldung = Session.text(error)
        }
    }

    /// Fragt alle drei Sekunden /hello, bis eine andere Fassung antwortet —
    /// oder der Aktualisierer einen Fehler gemeldet hat (app.js:
    /// aktualisiererWarten). Nach zehn Minuten ein Hinweis; nach einer
    /// halben Stunde gibt die Seite auf.
    private func aufNeueFassungWarten(von: String) async {
        guard wartetSeit == nil else { return }
        let seit = Date()
        wartetSeit = seit
        wartetVon = von
        wartetLange = false
        defer { wartetSeit = nil }
        try? await Task.sleep(for: .seconds(2))
        while !Task.isCancelled, Date().timeIntervalSince(seit) < 30 * 60 {
            let hallo = try? await session.client.hello()
            if let v = hallo?.version, !v.isEmpty, v != von {
                meldung = String(localized: "Bobcine läuft wieder — jetzt mit \(v)", bundle: .bobcine, locale: .bobcine)
                wartetSeit = nil
                await load()
                return
            }
            if hallo != nil, let u = try? await session.verwaltet({ try await session.client.adminUpdate() }) {
                if let code = u.aktualisiererFehler {
                    uebernehmen(u)
                    meldung = AktualisiererStand.fehlerText(code)
                    return
                }
            }
            if Date().timeIntervalSince(seit) > 10 * 60 { wartetLange = true }
            try? await Task.sleep(for: .seconds(3))
        }
    }
}

// MARK: - Anderen Titel zuweisen

/// Wenn Bobcine danebenlag: bei der Quelle suchen und den richtigen Eintrag
/// wählen (app.js: zuweisenPanel). Die Suche versteht auch einen Link von
/// TMDb oder IMDb. Klappt auf der Titelseite unter den Knöpfen auf, statt
/// als Blatt — über einem Blatt käme der Entsperr-Dialog nicht hoch.
struct TitelZuweisenPanel: View {
    @Environment(Session.self) private var session
    let itemId: String
    let schliessen: @MainActor () -> Void
    let fertig: @MainActor () async -> Void

    @State private var suche: String
    @State private var jahr = ""
    @State private var treffer: [TitelTreffer] = []
    @State private var sucht = true
    @State private var fehler: String?
    @State private var weist = false

    init(itemId: String, suche: String,
         schliessen: @escaping @MainActor () -> Void,
         fertig: @escaping @MainActor () async -> Void) {
        self.itemId = itemId
        self.schliessen = schliessen
        self.fertig = fertig
        _suche = State(initialValue: suche)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass").foregroundStyle(Theme.label2)
                TextField("Titel suchen, oder Link von TMDb/IMDb einfügen …", text: $suche)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit { Task { await suchen() } }
                TextField("Jahr", text: $jahr)
                    .textFieldStyle(.roundedBorder)
                    .frame(width: 64)
                    .onSubmit { Task { await suchen() } }
                Button("Suchen") { Task { await suchen() } }
                Button("Zu") { schliessen() }
            }
            .controlSize(.small)
            .padding(12)
            Divider().overlay(Theme.hairline)

            if sucht {
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    Text("Suche …").font(.callout).foregroundStyle(Theme.label2)
                }
                .padding(12)
            } else if let fehler {
                Text(fehler).font(.callout).foregroundStyle(Theme.label2).padding(12)
            } else if treffer.isEmpty {
                Text("Nichts gefunden. Anders schreiben, oder das Jahr weglassen.")
                    .font(.callout).foregroundStyle(Theme.label2).padding(12)
            } else {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(treffer) { t in
                        Button { Task { await nehmen(t) } } label: { trefferZeile(t) }
                            .buttonStyle(.plain)
                            .disabled(weist)
                        if t.id != treffer.last?.id {
                            Divider().overlay(Theme.hairline)
                        }
                    }
                }
            }
        }
        .frame(maxWidth: 640, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.surface))
        .task { await suchen() }
    }

    private func trefferZeile(_ t: TitelTreffer) -> some View {
        HStack(spacing: 12) {
            AsyncImage(url: t.poster.flatMap { URL(string: $0) }) { bild in
                bild.resizable().scaledToFill()
            } placeholder: {
                Theme.fill
            }
            .frame(width: 40, height: 60)
            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    Text(t.title).lineLimit(1)
                    if let y = t.year, y > 0 {
                        Text("(\(String(y)))").foregroundStyle(Theme.label2)
                    }
                    if let o = t.original, !o.isEmpty, o != t.title {
                        Text("· \(o)").font(.caption).foregroundStyle(Theme.label2).lineLimit(1)
                    }
                }
                if let ueber = t.overview, !ueber.isEmpty {
                    Text(ueber).font(.caption).foregroundStyle(Theme.label2).lineLimit(2)
                }
            }
            Spacer()
            Text("Nehmen").font(.caption).foregroundStyle(Theme.accent)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .contentShape(Rectangle())
    }

    private func suchen() async {
        sucht = true
        fehler = nil
        let q = suche, j = jahr, id = itemId
        do {
            treffer = try await session.verwaltet { try await session.client.adminItemSearch(id, query: q, year: j) }
        } catch {
            if APIClient.istAbbruch(error) { return }
            fehler = Session.text(error)
        }
        sucht = false
    }

    private func nehmen(_ t: TitelTreffer) async {
        weist = true
        defer { weist = false }
        let id = itemId
        do {
            try await session.verwaltet { try await session.client.adminItemAssign(id, sourceId: t.sourceId) }
            await fertig()
        } catch {
            fehler = Session.text(error)
        }
    }
}

#endif
