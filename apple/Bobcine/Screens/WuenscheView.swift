// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Wünsche: oben eintippen und wünschen, darunter zuerst die eigenen, dann
// die der anderen (soweit der Server sie diesem Profil zeigt). Je Titel eine
// Zeile — die Regeln stehen in BobcineKit/Wunschgruppen.swift. Ein Tipp
// zeigt die einzelnen Wünsche dahinter, zum Löschen oder Verlassen.

struct WishesView: View {
    @Environment(Session.self) private var session
    @State private var meine: [WunschGruppe] = []
    @State private var andere: [WunschGruppe] = []
    @State private var geladen = false
    @State private var newTitle = ""
    /// Was nach dem Wünschen gemeldet wird: neu, schon eigen, angeschlossen.
    @State private var hinweis: String?
    /// Fehler beim Laden — an der Stelle der Liste, mit „Nochmal versuchen".
    @State private var ladeFehler: String?
    /// Fehler beim Wünschen — als Meldung.
    @State private var problem: String?
    /// Vorschläge von TMDb zur Eingabe — wie im Browser.
    @State private var vorschlaege: [WunschVorschlag] = []
    /// Der Server hat keinen TMDb-Schlüssel, oder TMDb antwortet nicht.
    @State private var ohneVorschlaege = false
    /// Der Wunsch stand schon in der Bibliothek (409 „schon_da").
    @State private var schonDa: (itemId: String, meldung: String)?
    /// Welcher Vorschlag gerade unterwegs ist, und welche es geschafft haben
    /// — die Zeile selbst sagt es, dort, wo der Finger war.
    @State private var laeuft: String?
    @State private var gewuenscht: Set<String> = []
    @State private var alleZeigen = false
    @FocusState private var tippt: Bool

    /// So viele Titel der anderen zuerst; der Rest auf Knopfdruck.
    private static let zuerst = 20

    var body: some View {
        KartenListe {
            eingabe
            if !vorschlaege.isEmpty { vorschlagsTeil }
            if geladen {
                meineTeil
                if !andere.isEmpty { andereTeil }
            }
        }
        #if os(iOS)
        .scrollDismissesKeyboard(.immediately)
        #endif
        .overlay {
            if !geladen { Loading(loading: ladeFehler == nil, error: ladeFehler, retry: load) }
        }
        .navigationTitle(String(localized: "Wünsche", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
        .problemAlert($problem)
        .task { await load() }
        .refreshable { await load() }
        // Beim Tippen: kurz warten, ältere Anfragen verfallen (task(id:)).
        .task(id: newTitle) { await vorschlaegeHolen() }
    }

    // MARK: - Eingabe

    private var eingabe: some View {
        Section {
            HStack(spacing: 12) {
                Image(systemName: "plus").foregroundStyle(Theme.label2)
                    .accessibilityHidden(true)
                // Am Mac stünde der Name des Felds sonst links daneben.
                TextField(text: $newTitle, prompt: Text("Titel wünschen …")) { Text("Titel wünschen …") }
                    .labelsHidden()
                    .textFieldStyle(.plain)
                    .submitLabel(.done)
                    .autocorrectionDisabled()
                    .focused($tippt)
                    .onSubmit { Task { await namenWuenschen() } }
                if laeuft == "" {
                    ProgressView().controlSize(.small)
                } else {
                    Button { Task { await namenWuenschen() } } label: {
                        Text("Wünschen")
                            .font(.zeile(.subheadline, .semibold))
                            .foregroundStyle(eingegeben.isEmpty ? Theme.label2 : Theme.label)
                            .padding(.horizontal, 14).padding(.vertical, 7)
                            .background(Capsule().fill(Theme.fill))
                            .contentShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .disabled(eingegeben.isEmpty || laeuft != nil)
                }
            }
            .frame(minHeight: 34)
            // Sonst beginnt die Linie darunter erst beim Knopf.
            .alignmentGuide(.listRowSeparatorLeading) { _ in 0 }
            rueckmeldung
        } footer: { Group {
            if ohneVorschlaege {
                Text("Vorschläge gibt es gerade nicht. Schreib den Titel aus, am besten mit Jahr, und tippe auf „Wünschen“.")
            } else {
                Text("Der Besitzer sieht den Titel und wer ihn gewünscht hat — sonst nichts.")
            }
        }.fussnote() }
    }

    @ViewBuilder
    private var rueckmeldung: some View {
        if let schonDa {
            NavigationLink { DetailView(itemId: schonDa.itemId) } label: {
                HStack {
                    Label(schonDa.meldung, systemImage: "checkmark.circle.fill")
                        .font(.callout).foregroundStyle(Theme.good)
                    Spacer()
                    Text("Ansehen").font(.callout.weight(.medium)).foregroundStyle(Theme.accent)
                }
            }
        } else if let hinweis {
            Label(hinweis, systemImage: "checkmark.circle.fill")
                .font(.callout).foregroundStyle(Theme.good)
        }
    }

    private var eingegeben: String { newTitle.trimmingCharacters(in: .whitespacesAndNewlines) }

    // MARK: - Vorschläge

    private var vorschlagsTeil: some View {
        Section("Vorschläge") {
            ForEach(vorschlaege) { v in
                VorschlagZeile(vorschlag: v, laeuft: laeuft == v.id, gewuenscht: gewuenscht.contains(v.id)) {
                    Task { await wuenschen(v) }
                }
                // Bei einer Serie, die schon da ist: je fehlender Staffel
                // „Staffel 2 wünschen", bei mehreren auch alle.
                if v.schonDa, let st = v.staffeln {
                    ForEach(st.fehlend ?? []) { f in staffelZeile(v, f) }
                    if (st.fehlend ?? []).count > 1, st.offen.count > 1 {
                        plusZeile(String(localized: "Alle fehlenden Staffeln wünschen", bundle: .bobcine, locale: .bobcine),
                                  st.offenZeile, schluessel: v.id + ":alle") {
                            await staffelnWuenschen(v, st.offen.map(\.nr), schluessel: v.id + ":alle")
                        }
                    }
                }
            }
        }
    }

    /// „+ Staffel 2 wünschen" unter einer Serie, die schon da ist — oder der
    /// Stand, wenn sie schon gewünscht ist.
    @ViewBuilder
    private func staffelZeile(_ v: WunschVorschlag, _ f: WunschStaffel) -> some View {
        let k = v.id + ":" + String(f.nr)
        if let stand = f.wunsch?.text ?? (f.schonGewuenscht == true
            ? String(localized: "Schon gewünscht", bundle: .bobcine, locale: .bobcine) : nil) {
            HStack {
                Text(f.knopf).foregroundStyle(Theme.label2)
                Spacer(minLength: 8)
                Text(verbatim: stand).font(.caption.weight(.medium)).foregroundStyle(Theme.label2)
            }
            .padding(.leading, 58)
        } else {
            plusZeile(f.knopf, f.zeile, schluessel: k) { await staffelnWuenschen(v, [f.nr], schluessel: k) }
        }
    }

    /// Eine Zeile, die beim Tippen wünscht — überall auf der Zeile.
    private func plusZeile(_ titel: String, _ unten: String, schluessel: String,
                           _ tun: @escaping () async -> Void) -> some View {
        Button { Task { await tun() } } label: {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: titel).foregroundStyle(Theme.accent)
                    if !unten.isEmpty {
                        Text(verbatim: unten).font(.caption).foregroundStyle(Theme.label2)
                    }
                }
                Spacer(minLength: 8)
                WunschZeichen(laeuft: laeuft == schluessel, gewuenscht: gewuenscht.contains(schluessel))
            }
            .padding(.leading, 58)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(laeuft != nil || gewuenscht.contains(schluessel))
    }

    private func vorschlaegeHolen() async {
        let text = eingegeben
        guard text.count >= 2 else { vorschlaege = []; return }
        // Neu getippt: die Meldung zum letzten Wunsch gehört nicht mehr dazu.
        hinweis = nil
        schonDa = nil
        try? await Task.sleep(for: .milliseconds(300))
        if Task.isCancelled { return }
        let antwort = try? await session.client.wunschVorschlaege(text)
        if Task.isCancelled { return }
        vorschlaege = Array((antwort?.vorschlaege ?? []).prefix(8))
        ohneVorschlaege = antwort == nil || antwort?.ohneSchluessel == true || antwort?.nichtErreichbar == true
    }

    // MARK: - Listen

    private var meineTeil: some View {
        Section {
            if meine.isEmpty {
                Text("Du hast dir noch nichts gewünscht. Tippe oben einen Titel ein.")
                    .font(.zeile(.callout)).foregroundStyle(Theme.label2)
                    .padding(.vertical, 6)
            }
            ForEach(meine) { g in gruppenLink(g, eigene: true) }
        } header: {
            kopf(String(localized: "Meine Wünsche", bundle: .bobcine, locale: .bobcine), meine.count)
        }
    }

    private var andereTeil: some View {
        Section {
            ForEach(alleZeigen ? andere : Array(andere.prefix(Self.zuerst))) { g in
                gruppenLink(g, eigene: false)
            }
            if !alleZeigen, andere.count > Self.zuerst {
                Button("Alle \(andere.count) anzeigen") { alleZeigen = true }
            }
        } header: {
            kopf(String(localized: "Von allen", bundle: .bobcine, locale: .bobcine), andere.count)
        }
    }

    /// „Von allen · 65 Titel" — bei hundert Titeln die einzige Orientierung.
    private func kopf(_ name: String, _ zahl: Int) -> some View {
        Text(verbatim: zahl == 0 ? name
             : name + " · " + String(localized: "\(zahl) Titel", bundle: .bobcine, locale: .bobcine))
            .textCase(nil)
    }

    private func gruppenLink(_ g: WunschGruppe, eigene: Bool) -> some View {
        NavigationLink {
            WunschDetailView(gruppe: g, eigene: eigene) {
                // „Gewünscht" von vorhin passt nicht mehr, wenn es eben gelöscht wurde.
                hinweis = nil
                await load()
            }
        } label: {
            WunschGruppenZeile(gruppe: g, von: eigene ? nil : g.von)
        }
    }

    // MARK: - Laden und Wünschen

    private func load() async {
        do {
            let teile = Wunschgruppen.teilen(try await session.client.wishes())
            meine = teile.meine
            andere = teile.andere
            geladen = true
            ladeFehler = nil
        } catch {
            if APIClient.istAbbruch(error) { return }
            // Steht die Liste schon da, bleibt sie; der Fehler kommt als Meldung.
            if geladen { problem = Session.text(error) } else { ladeFehler = Session.text(error) }
        }
    }

    /// Nur mit dem Namen, so wie er im Feld steht.
    private func namenWuenschen() async {
        let titel = eingegeben
        guard !titel.isEmpty else { return }
        await senden("") { try await session.client.wish(title: titel) }
    }

    private func wuenschen(_ v: WunschVorschlag) async {
        await senden(v.id) { try await session.client.wish(vorschlag: v) }
    }

    /// Fehlende Staffeln — eine nach der anderen, jede ist ein eigener
    /// Wunsch (wie im Browser).
    private func staffelnWuenschen(_ v: WunschVorschlag, _ nummern: [Int], schluessel: String) async {
        await senden(schluessel) { try await session.client.wish(vorschlag: v, staffeln: nummern) }
        if gewuenscht.contains(schluessel), nummern.count > 1 {
            hinweis = String(localized: "\(nummern.count) Staffeln gewünscht", bundle: .bobcine, locale: .bobcine)
        }
    }

    /// Ein Wunsch geht hinaus: Kreisel auf der Zeile, dann „Gewünscht", dann
    /// steht er unter „Meine Wünsche".
    private func senden(_ schluessel: String, _ tun: () async throws -> Wish) async {
        guard laeuft == nil else { return }
        laeuft = schluessel
        hinweis = nil
        schonDa = nil
        var geklappt = false
        do {
            hinweis = try await tun().rueckmeldung
            geklappt = true
        } catch let e as BobcineError where e.schonDaItemId != nil {
            // Steht schon in der Bibliothek: „Ansehen" statt eines Fehlers.
            schonDa = (e.schonDaItemId ?? "", e.errorDescription ?? "")
        } catch {
            // Der Titel bleibt im Feld.
            if !APIClient.istAbbruch(error) { problem = Session.text(error) }
        }
        laeuft = nil
        if geklappt { withAnimation { _ = gewuenscht.insert(schluessel) } }
        await load()
        guard geklappt else { return }
        // „Gewünscht" einen Moment stehen lassen, dann das Feld leeren —
        // darunter steht der neue Wunsch zuoberst.
        let text = newTitle
        try? await Task.sleep(for: .seconds(1.4))
        gewuenscht.remove(schluessel)
        guard text == newTitle else { return }
        tippt = false
        withAnimation {
            newTitle = ""
            vorschlaege = []
        }
    }
}

/// Ein Vorschlag: Poster, Titel, „2021 · Film", rechts was ein Tipp tut. Die
/// ganze Zeile reagiert — ein `Spacer` in einem schlichten Knopf nimmt
/// ohne `contentShape` keine Tipps an, und genau dort tippt man.
private struct VorschlagZeile: View {
    let vorschlag: WunschVorschlag
    let laeuft: Bool
    let gewuenscht: Bool
    let wuenschen: () -> Void

    var body: some View {
        if vorschlag.schonDa, let itemId = vorschlag.itemId {
            NavigationLink { DetailView(itemId: itemId) } label: { inhalt }
        } else {
            Button(action: wuenschen) { inhalt.contentShape(Rectangle()) }
                .buttonStyle(.plain)
                // Nicht `disabled`: Das machte die Zeile blass, gerade wenn
                // dort „Gewünscht" steht.
                .allowsHitTesting(!laeuft && !gewuenscht)
                .accessibilityHint("Wünschen")
        }
    }

    private var inhalt: some View {
        HStack(spacing: 14) {
            WunschPoster(pfad: vorschlag.poster)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: vorschlag.titel).font(.zeile(.callout, .medium)).lineLimit(2)
                Text(verbatim: vorschlag.zeile).font(.zeile(.caption)).foregroundStyle(Theme.label2)
                // „Staffel 1 da · Staffel 2 fehlt" bei einer Serie, die schon da ist.
                if vorschlag.schonDa, let stand = vorschlag.staffeln?.stand, !stand.isEmpty {
                    Text(verbatim: stand).font(.caption)
                }
            }
            Spacer(minLength: 8)
            if vorschlag.schonDa {
                Text("Schon da").font(.caption.weight(.medium)).foregroundStyle(Theme.good)
            } else {
                // Schon von jemandem gewünscht: Ein Tipp schliesst sich an.
                if vorschlag.schonGewuenscht, !gewuenscht, !laeuft {
                    Text("Schon gewünscht").font(.caption.weight(.medium)).foregroundStyle(Theme.label2)
                }
                WunschZeichen(laeuft: laeuft, gewuenscht: gewuenscht)
            }
        }
        .padding(.vertical, 2)
        // Die Linie immer unter dem Text, auch wenn rechts „Gewünscht" steht.
        .alignmentGuide(.listRowSeparatorLeading) { _ in 58 }
        .accessibilityElement(children: .combine)
    }
}

/// Rechts auf der Zeile: Plus, Kreisel oder „Gewünscht".
private struct WunschZeichen: View {
    let laeuft: Bool
    let gewuenscht: Bool

    var body: some View {
        if gewuenscht {
            Label("Gewünscht", systemImage: "checkmark")
                .font(.caption.weight(.semibold)).foregroundStyle(Theme.good)
        } else if laeuft {
            ProgressView().controlSize(.small).frame(width: 30)
        } else {
            Image(systemName: "plus.circle").font(.title3).foregroundStyle(Theme.accent)
                .frame(width: 30)
        }
    }
}

/// Eine Zeile je Titel: Poster, Titel, „2021 · Serie", „S1: 4–24 · 21 Folgen", rechts der
/// Stand als Pille.
struct WunschGruppenZeile: View {
    @Environment(\.dynamicTypeSize) private var schrift
    let gruppe: WunschGruppe
    /// In der Verwaltung: wer es sich wünscht.
    var von: String? = nil

    var body: some View {
        HStack(spacing: 14) {
            WunschPoster(pfad: gruppe.poster, serie: gruppe.art == "series" || !gruppe.umfang.isEmpty)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: gruppe.titel).font(.zeile(.callout, .medium)).lineLimit(3)
                // „2022 · Serie", darunter „S1: 1–3, 7 · 4 Folgen", „von Nina".
                if !gruppe.artZeile.isEmpty {
                    Text(verbatim: gruppe.artZeile).font(.zeile(.caption)).foregroundStyle(Theme.label2).lineLimit(1)
                }
                if !gruppe.umfangZeile.isEmpty {
                    Text(verbatim: gruppe.umfangZeile).font(.zeile(.caption)).foregroundStyle(Theme.label).lineLimit(2)
                }
                if let von, !von.isEmpty {
                    Text(verbatim: von).font(.zeile(.caption)).foregroundStyle(Theme.label2).lineLimit(1)
                }
                // Sehr grosse Schrift: darunter, sonst bleibt dem Titel kein Platz.
                if schrift.isAccessibilitySize { pille }
            }
            Spacer(minLength: 0)
            if !schrift.isAccessibilitySize { pille }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }

    private var pille: some View {
        WunschStandPille(stand: gruppe.zustand, text: gruppe.zustandKurz)
            .accessibilityLabel(Text(verbatim: gruppe.zustandText))
    }
}

/// „offen", „in Arbeit", „erfüllt", „abgelehnt" — wie im Browser, auf
/// Android und am Apple TV.
struct WunschStandPille: View {
    let stand: String
    let text: String

    var body: some View {
        Text(verbatim: text)
            .font(.zeile(.caption, .semibold))
            .foregroundStyle(WunschFarbe.farbe(stand))
            .lineLimit(1)
            .fixedSize()
            .padding(.horizontal, 10).padding(.vertical, 4)
            .background(Capsule().fill(WunschFarbe.farbe(stand).opacity(0.16)))
    }
}

extension Wish {
    /// „von Nina · 27.12.2026", bei eigenen „von Admin (du) · 27.12.2026".
    var vonUndWann: String {
        var teile: [String] = []
        if !by.isEmpty {
            teile.append(mine ? String(localized: "von \(by) (du)", bundle: .bobcine, locale: .bobcine)
                              : String(localized: "von \(by)", bundle: .bobcine, locale: .bobcine))
        }
        if !mine, dabei == true { teile.append(String(localized: "du bist dabei", bundle: .bobcine, locale: .bobcine)) }
        teile.append(Sprache.tag(createdAt))
        return teile.joined(separator: " · ")
    }
}

extension WunschGruppe {
    /// „von Mia, Tom" — jeder Name einmal, auch wer sich angeschlossen hat.
    var von: String {
        var namen: [String] = []
        for name in wuensche.flatMap({ [$0.by] + ($0.auch ?? []) }) where !name.isEmpty && !namen.contains(name) {
            namen.append(name)
        }
        guard !namen.isEmpty else { return "" }
        return String(localized: "von \(namen.joined(separator: ", "))", bundle: .bobcine, locale: .bobcine)
    }
}

enum WunschFarbe {
    static func farbe(_ zustand: String) -> Color {
        switch zustand {
        case "working": Theme.accent
        case "done": Theme.good
        case "declined": Theme.bad
        default: Theme.label2
        }
    }
}

/// Das kleine Poster eines Wunschs oder Vorschlags. Ohne Bild ein Symbol
/// statt einer leeren Fläche.
struct WunschPoster: View {
    @Environment(Session.self) private var session
    let pfad: String?
    var breite: CGFloat = 44
    /// Eine Serie: ein Fernseher statt des Filmstreifens.
    var serie = false
    @State private var url: URL?

    var body: some View {
        // Das Symbol liegt unter dem Bild: So bleibt es auch stehen, wenn das
        // Poster nicht lädt.
        RoundedRectangle(cornerRadius: 6, style: .continuous).fill(Theme.fill)
            .overlay { Image(systemName: serie ? "tv" : "film").font(.body).foregroundStyle(Theme.label3) }
            .overlay { if let url { MedienBild(url: url) } }
            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
            .frame(width: breite, height: breite * 1.5)
            .accessibilityHidden(true)
            .task(id: pfad) { url = await session.client.wunschPosterURL(pfad: pfad) }
    }
}

// MARK: - Ein Titel

/// Die einzelnen Wünsche hinter einer Zeile. Eigene offene lassen sich
/// löschen, angeschlossene verlassen — einzeln oder alle auf einmal.
struct WunschDetailView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var schliessen
    @State var gruppe: WunschGruppe
    let eigene: Bool
    /// Danach die Liste davor auffrischen.
    let geaendert: () async -> Void
    /// Löschen oder austreten: erst nach einer Rückfrage. Mehrere: alle.
    @State private var weg: [Wish] = []
    /// Ob gerade gefragt wird. Getrennt von `weg`: Beim Schliessen der Frage
    /// muss noch feststehen, worum es ging.
    @State private var fragt = false
    @State private var arbeitet = false
    @State private var problem: String?

    var body: some View {
        KartenListe {
            Section { kopf }
            if let itemId = gruppe.itemId {
                Section {
                    NavigationLink { DetailView(itemId: itemId) } label: {
                        Label("In der Mediathek ansehen", systemImage: "play.rectangle")
                    }
                }
            }
            Section {
                ForEach(gruppe.wuensche) { w in zeile(w) }
            } header: {
                Text("Einzelne Wünsche")
            }
            if gruppe.weg.count > 1 {
                Section {
                    Button(role: .destructive) { weg = gruppe.weg; fragt = true } label: {
                        Text("Alle \(gruppe.weg.count) löschen").foregroundStyle(Theme.bad)
                    }
                    .modifier(rueckfrage(hier: weg.count > 1))
                }
            }
        }
        .disabled(arbeitet)
        .overlay { if arbeitet { ProgressView().controlSize(.large) } }
        .navigationTitle(gruppe.titel)
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .problemAlert($problem)
    }

    private var kopf: some View {
        HStack(alignment: .top, spacing: 16) {
            WunschPoster(pfad: gruppe.poster, breite: 76, serie: gruppe.art == "series" || !gruppe.umfang.isEmpty)
            VStack(alignment: .leading, spacing: 5) {
                Text(verbatim: gruppe.titel).font(.zeile(.title3, .semibold))
                if !gruppe.artZeile.isEmpty {
                    Text(verbatim: gruppe.artZeile).font(.zeile(.subheadline)).foregroundStyle(Theme.label2)
                }
                if !gruppe.umfangZeile.isEmpty {
                    Text(verbatim: gruppe.umfangZeile).font(.zeile(.subheadline))
                }
                WunschStandPille(stand: gruppe.zustand, text: gruppe.zustandText)
                    .padding(.top, 2)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }

    private func zeile(_ w: Wish) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: w.kurzname)
                Text(verbatim: w.vonUndWann).font(.zeile(.caption)).foregroundStyle(Theme.label2)
                if let note = w.note, !note.isEmpty {
                    Text("Notiz: \(note)").font(.zeile(.caption)).foregroundStyle(Theme.label2)
                }
            }
            Spacer(minLength: 8)
            WunschStandPille(stand: w.state, text: w.stateLabel)
            if let art = w.wegArt {
                Button { weg = [w]; fragt = true } label: {
                    Image(systemName: art == .austreten ? "person.badge.minus" : "trash")
                        .foregroundStyle(Theme.bad)
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(art == .austreten ? "\(w.name) nicht mehr wünschen" : "\(w.name) löschen")
                .modifier(rueckfrage(hier: weg.count == 1 && weg.first?.id == w.id))
            }
        }
        .frame(minHeight: 44)
    }

    /// Die Frage hängt an dem Knopf, der fragt: iOS 26 zeigt sie als
    /// Sprechblase, und die soll auf ihn zeigen.
    private func rueckfrage(hier: Bool) -> WunschRueckfrage {
        WunschRueckfrage(frage: frage, name: gruppe.titel, nurAustreten: nurAustreten,
                         offen: Binding(get: { fragt && hier }, set: { if !$0 { fragt = false } })) {
            Task { await entfernen(weg) }
        }
    }

    private var nurAustreten: Bool { weg.allSatisfy { $0.wegArt == .austreten } }

    private var frage: String {
        if weg.count > 1 {
            return String(localized: "\(weg.count) Wünsche löschen?", bundle: .bobcine, locale: .bobcine)
        }
        return nurAustreten ? String(localized: "Nicht mehr wünschen?", bundle: .bobcine, locale: .bobcine)
                            : String(localized: "Wunsch löschen?", bundle: .bobcine, locale: .bobcine)
    }

    /// `DELETE /wishes/{id}`, einer nach dem anderen — bei 409 `nicht_offen`
    /// sagt der Satz des Servers, warum es nicht geht. Danach der frische
    /// Stand; ist nichts mehr übrig, zurück zur Liste.
    private func entfernen(_ liste: [Wish]) async {
        arbeitet = true
        defer { arbeitet = false }
        do {
            for w in liste { try await session.client.wunschLoeschen(w.id) }
        } catch {
            problem = Session.text(error)
        }
        if let alle = try? await session.client.wishes() {
            let teile = Wunschgruppen.teilen(alle)
            if let neu = (eigene ? teile.meine : teile.andere).first(where: { $0.id == gruppe.id }) {
                gruppe = neu
            } else if problem == nil {
                schliessen()
            }
        }
        await geaendert()
    }
}

/// „Wunsch löschen?" — an dem Knopf, der fragt.
private struct WunschRueckfrage: ViewModifier {
    let frage: String
    let name: String
    let nurAustreten: Bool
    @Binding var offen: Bool
    let ja: () -> Void

    func body(content: Content) -> some View {
        content.confirmationDialog(frage, isPresented: $offen, titleVisibility: .visible) {
            Button(nurAustreten ? "Nicht mehr wünschen" : "Löschen", role: .destructive, action: ja)
            Button("Abbrechen", role: .cancel) {}
        } message: {
            if nurAustreten {
                Text("Der Wunsch der anderen bleibt.")
            } else {
                Text("„\(name)“ verschwindet aus der Liste.")
            }
        }
    }
}
