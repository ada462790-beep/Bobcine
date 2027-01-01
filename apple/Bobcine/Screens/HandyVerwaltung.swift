// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if os(iOS)
import SwiftUI
import BobcineKit

// Die kleine Verwaltung am iPhone, für Besitzer und Mitverwalter: wie es dem
// Server geht, aktualisieren, die Mediathek prüfen, ins Protokoll schauen,
// Wünsche beantworten. Nichts, was löscht oder umbaut — das bleibt am
// Computer. Der Server lässt am Handy nur diese Wege zu und fragt immer nach
// dem Code (Entsperr-Dialog, Session.verwaltet).
//
// Was ohne Oberfläche zu entscheiden ist, steht in BobcineKit/KleineVerwaltung.

struct HandyVerwaltungView: View {
    @Environment(Session.self) private var session

    private enum Zustand: Equatable {
        case laedt, da, zuAlt, ohneSchutz, gesperrt, fehler(String)
    }

    @State private var zustand: Zustand = .laedt
    @State private var uebersicht: Uebersicht?
    @State private var bibliotheken: [Library] = []
    /// Wie viele Titel noch offen oder in Arbeit sind.
    @State private var offeneWuensche: Int?
    @State private var pruefungFehler: String?
    @State private var startet = false

    private var laeuft: Bool { bibliotheken.contains { $0.beschaeftigt } }

    var body: some View {
        Group {
            if zustand == .da { inhalt } else { hinweis }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .navigationTitle(String(localized: "Verwaltung", bundle: .bobcine, locale: .bobcine))
        .sichtschutz()
        .onChange(of: session.verwaltungZu) { sperren() }
        .task { await laden() }
        // Solange geprüft wird, alle zwei Sekunden nachsehen — nur, solange
        // die Seite offen ist (der Task endet mit ihr).
        .task(id: laeuft) {
            while laeuft, !Task.isCancelled {
                try? await Task.sleep(for: .seconds(2))
                if Task.isCancelled { return }
                await bibliothekenLaden()
            }
        }
    }

    // MARK: - Inhalt

    private var inhalt: some View {
        List {
            zustandTeil
            // Aktualisieren darf nur, wer Besitzerrechte hat; Mitverwaltern
            // antwortet der Server dort mit „nicht gefunden".
            if session.isOwner { HandyUpdateAbschnitt() }
            mediathekTeil
            Section {
                NavigationLink { HandyWuenscheView() } label: {
                    LabeledContent {
                        if let offeneWuensche { Text("\(offeneWuensche) offen") }
                    } label: {
                        Label("Wünsche der Familie", systemImage: "plus.circle")
                    }
                }
                NavigationLink { HandyProtokollView() } label: {
                    Label("Protokoll", systemImage: "list.bullet.rectangle")
                }
            } footer: {
                Text("Alles Weitere am Computer: im Browser unter „Verwaltung“.")
                    .padding(.top, 8)
            }
        }
        .refreshable { await laden() }
    }

    private var zustandTeil: some View {
        Section {
            LabeledContent("Server") {
                HStack(spacing: 6) {
                    Image(systemName: "checkmark.circle.fill")
                    Text("erreichbar")
                }
                .foregroundStyle(Theme.good)
            }
            if let v = uebersicht?.version, !v.isEmpty { LabeledContent("Fassung", value: v) }
            if let ms = uebersicht?.uptimeMs, let text = Self.laufzeit(ms) { LabeledContent("Läuft seit", value: text) }
            if let load = uebersicht?.load {
                LabeledContent("Laufende Wiedergaben", value: KleineVerwaltung.wiedergaben(load.total))
            }
            if let p = uebersicht?.platz, p.datenMB > 0 {
                LabeledContent("Freier Platz") {
                    Text(verbatim: FreierPlatz.text(p.datenMB)).foregroundStyle(p.knapp ? Theme.warn : Theme.label2)
                }
            }
        } header: {
            Text("Zustand")
        }
    }

    private var mediathekTeil: some View {
        Section {
            ForEach(bibliotheken) { b in
                LabeledContent {
                    Text("\(b.count) Titel")
                } label: {
                    Text(verbatim: b.name)
                }
            }
            LabeledContent("Letzte Prüfung") {
                Text(verbatim: KleineVerwaltung.letztePruefung(bibliotheken).map(Self.wann)
                     ?? String(localized: "noch nie", bundle: .bobcine, locale: .bobcine))
            }
            if laeuft {
                VStack(alignment: .leading, spacing: 8) {
                    Text("Sucht nach neuen Dateien …")
                    if let anteil = KleineVerwaltung.anteil(bibliotheken) {
                        ProgressView(value: anteil)
                    } else {
                        ProgressView().progressViewStyle(.linear)
                    }
                }
                .padding(.vertical, 4)
            } else {
                Button { Task { await pruefen() } } label: {
                    HStack {
                        Label("Mediathek prüfen", systemImage: "arrow.triangle.2.circlepath")
                        Spacer()
                        if startet { ProgressView() }
                    }
                }
                .disabled(startet || bibliotheken.isEmpty)
            }
            if let pruefungFehler {
                Label(pruefungFehler, systemImage: "exclamationmark.triangle")
                    .font(.footnote).foregroundStyle(Theme.warn)
            }
        } header: {
            Text("Mediathek")
        }
    }

    // MARK: - Statt des Inhalts

    @ViewBuilder
    private var hinweis: some View {
        switch zustand {
        case .laedt, .da:
            ProgressView().controlSize(.large)
        case .zuAlt:
            ContentUnavailableView("Der Server ist zu alt", systemImage: "arrow.up.circle",
                description: Text("Dafür braucht der Server Bobcine \(KleineVerwaltung.abVersion) oder neuer."))
        case .ohneSchutz:
            ContentUnavailableView {
                Label("Schütze dein Profil zuerst mit einer PIN", systemImage: "lock.shield")
            } description: {
                Text("Ohne PIN oder Passwort könnte jede Person mit deinem Handy am Server etwas ändern.")
            } actions: {
                NavigationLink("Zu den Einstellungen") { EinstellungsSeite(bereich: .profil) }
                    .buttonStyle(QuietButtonStyle())
            }
        case .gesperrt:
            ContentUnavailableView {
                Label("Gesperrt", systemImage: "lock")
            } description: {
                Text("Am Handy fragt die Verwaltung immer nach deinem Code.")
            } actions: {
                Button("Entsperren") { Task { await laden() } }.buttonStyle(PrimaryButtonStyle())
            }
        case .fehler(let text):
            Loading(loading: false, error: text, retry: laden)
        }
    }

    // MARK: - Laden

    /// Die Verwaltung ging von selbst zu: nichts davon stehen lassen.
    private func sperren() {
        guard zustand == .da else { return }
        zustand = .gesperrt
        uebersicht = nil
        bibliotheken = []
        offeneWuensche = nil
        pruefungFehler = nil
    }

    private func laden() async {
        do {
            let sperre = try await session.client.adminLock()
            guard sperre.kleineVerwaltung == true else { zustand = .zuAlt; return }
            if sperre.profilSperre == "none" || sperre.profilSperre == "" { zustand = .ohneSchutz; return }
            uebersicht = try await session.verwaltet { try await session.client.adminOverview() }
            bibliotheken = try await session.verwaltet { try await session.client.adminLibraries() }
            zustand = .da
            // Beiwerk: Ohne die Zahl steht die Zeile eben ohne sie da.
            if let alle = try? await session.verwaltet({ try await session.client.adminWuensche() }) {
                offeneWuensche = Wunschgruppen.gruppieren(alle).filter(\.offen).count
            }
        } catch {
            if let neu = Self.zustand(fuer: error) { zustand = neu }
        }
    }

    private static func zustand(fuer error: any Error) -> Zustand? {
        if APIClient.istAbbruch(error) { return nil }
        if case BobcineError.locked = error { return .gesperrt }
        if KleineVerwaltung.fehlt(error) { return .zuAlt }
        if KleineVerwaltung.brauchtSchutz(error) { return .ohneSchutz }
        return .fehler(Session.text(error))
    }

    private func bibliothekenLaden() async {
        do {
            bibliotheken = try await session.verwaltet { try await session.client.adminLibraries() }
        } catch {
            if let neu = Self.zustand(fuer: error) { zustand = neu }
        }
    }

    /// Eine Bibliothek nach der anderen; der Server reiht sie ein.
    private func pruefen() async {
        startet = true
        defer { startet = false }
        pruefungFehler = nil
        for lib in bibliotheken where !lib.beschaeftigt {
            do {
                try await session.verwaltet { try await session.client.adminScan(libraryId: lib.id) }
            } catch {
                if APIClient.istAbbruch(error) { return }
                if case BobcineError.locked = error { zustand = .gesperrt; return }
                // 409: läuft schon — oder der Ordner ist nicht erreichbar;
                // der Satz des Servers sagt es. Mit den übrigen weiter.
                pruefungFehler = lib.name + ": " + Session.text(error)
            }
        }
        await bibliothekenLaden()
    }

    // MARK: - Texte

    static func wann(_ d: Date) -> String {
        Sprache.zeitpunkt(d)
    }

    /// „3 Tagen", „5 Stunden" — die zwei grössten Einheiten genügen.
    static func laufzeit(_ ms: Int64) -> String? {
        guard ms >= 60_000 else { return nil }
        let form = DateComponentsFormatter()
        form.allowedUnits = [.day, .hour, .minute]
        form.maximumUnitCount = 2
        form.unitsStyle = .short
        var kalender = Calendar.current
        kalender.locale = .bobcine
        form.calendar = kalender
        return form.string(from: Double(ms) / 1000)
    }
}

// MARK: - Aktualisieren

/// Installierte und neue Fassung, „Jetzt aktualisieren" mit Rückfrage, dann
/// warten, bis der Server mit der neuen Fassung wieder da ist.
private struct HandyUpdateAbschnitt: View {
    @Environment(Session.self) private var session
    @State private var stand: UpdateStand?
    @State private var fehler: String?
    @State private var erfolg: String?
    @State private var frage = false
    /// Es laufen Wiedergaben: Der Neustart bräche sie ab.
    @State private var trotzdemFrage = false
    @State private var arbeitet = false
    @State private var wartetSeit: Date?
    @State private var dauertLange = false

    var body: some View {
        Section {
            if let stand {
                zeilen(stand)
            } else if fehler == nil {
                HStack { Text("Fassung wird geprüft …").foregroundStyle(Theme.label2); Spacer(); ProgressView() }
            }
            if let erfolg {
                Label(erfolg, systemImage: "checkmark.circle.fill").foregroundStyle(Theme.good)
            }
            if let fehler {
                Label(fehler, systemImage: "exclamationmark.triangle").font(.footnote).foregroundStyle(Theme.warn)
            }
        } header: {
            Text("Update")
        }
        .task { await laden() }
    }

    @ViewBuilder
    private func zeilen(_ u: UpdateStand) -> some View {
        LabeledContent("Installiert", value: u.installiert)
        if wartetSeit != nil {
            warten
        } else if u.gibtNeueres, let neu = u.neueste {
            LabeledContent("Neu") { Text(verbatim: neu.version).fontWeight(.semibold).foregroundStyle(Theme.label) }
            if u.weg == .vonHand {
                Text(verbatim: u.anleitung ?? "").font(.footnote).foregroundStyle(Theme.label2)
            } else {
                aktualisierenKnopf
            }
        } else {
            LabeledContent("Zuletzt gesucht (Update)") {
                Text(verbatim: u.geprueft.map(HandyVerwaltungView.wann)
                     ?? String(localized: "noch nie", bundle: .bobcine, locale: .bobcine))
            }
            // Der Server schickt hier seinen rohen Fehlertext (Netzwerk,
            // GitHub): Der steht im Protokoll; hier genügt, was los ist.
            if let text = u.fehler, !text.isEmpty {
                Text("Die Suche nach Updates hat nicht geklappt. Versuch es später noch einmal.")
                    .font(.footnote).foregroundStyle(Theme.warn)
            }
            Button { Task { await nachsehen() } } label: {
                HStack {
                    Label("Nach Updates suchen", systemImage: "arrow.clockwise")
                    Spacer()
                    if arbeitet { ProgressView() }
                }
            }
            .disabled(arbeitet)
        }
    }

    /// Die Rückfragen hängen am Knopf: iOS 26 zeigt sie als Sprechblase dort.
    private var aktualisierenKnopf: some View {
        Button { frage = true } label: {
            HStack {
                Label("Jetzt aktualisieren", systemImage: "arrow.down.circle").fontWeight(.semibold)
                Spacer()
                if arbeitet { ProgressView() }
            }
        }
        .disabled(arbeitet)
        .confirmationDialog("Bobcine wird aktualisiert und ist kurz nicht erreichbar.", isPresented: $frage,
                            titleVisibility: .visible) {
            Button("Jetzt aktualisieren") { Task { await aktualisieren(trotzdem: false) } }
            Button("Abbrechen", role: .cancel) {}
        }
        .confirmationDialog("Es laufen Wiedergaben", isPresented: $trotzdemFrage, titleVisibility: .visible) {
            Button("Trotzdem aktualisieren", role: .destructive) { Task { await aktualisieren(trotzdem: true) } }
            Button("Lieber später", role: .cancel) {}
        } message: {
            Text("Beim Neustart brechen sie ab.")
        }
    }

    private var warten: some View {
        HStack(alignment: .top, spacing: 14) {
            ProgressView()
            VStack(alignment: .leading, spacing: 4) {
                // Dieselben Sätze wie auf Android.
                if dauertLange {
                    Text("Der Server meldet sich nicht mit der neuen Fassung. Schau am Computer nach, ob er läuft.")
                        .foregroundStyle(Theme.warn)
                } else {
                    Text("Das Update läuft. Der Server startet dabei neu und ist kurz nicht erreichbar.")
                }
            }
        }
        .padding(.vertical, 4)
    }

    // MARK: Tun

    private func laden() async {
        do {
            let u = try await session.verwaltet { try await session.client.adminUpdate() }
            stand = u
            fehler = nil
            // Schon unterwegs — von hier oder vom Computer aus: mitwarten.
            if u.laeuft, wartetSeit == nil { Task { await aufNeueFassungWarten(von: u.installiert) } }
        } catch {
            if !APIClient.istAbbruch(error), stand == nil { fehler = Session.text(error) }
        }
    }

    private func nachsehen() async {
        arbeitet = true
        defer { arbeitet = false }
        fehler = nil
        erfolg = nil
        do {
            stand = try await session.verwaltet { try await session.client.adminUpdateCheck() }
        } catch {
            if !APIClient.istAbbruch(error) { fehler = Session.text(error) }
        }
    }

    private func aktualisieren(trotzdem: Bool) async {
        guard let u = stand, u.weg != .vonHand else { return }
        arbeitet = true
        defer { arbeitet = false }
        fehler = nil
        erfolg = nil
        do {
            // Im Container verlangt der Server den Code noch einmal
            // (Bestätigungs-Dialog, Session.verwaltet).
            _ = try await session.verwaltet {
                u.weg == .container ? try await session.client.adminUpdateContainer(trotzdem: trotzdem)
                                    : try await session.client.adminUpdateRun(trotzdem: trotzdem)
            }
            Task { await aufNeueFassungWarten(von: u.installiert) }
        } catch BobcineError.server(_, 409) {
            // Läuft schon — oder es laufen Wiedergaben: der Stand sagt es.
            await laden()
            if stand?.laeuft != true { trotzdemFrage = true }
        } catch {
            if !APIClient.istAbbruch(error) { fehler = Session.text(error) }
        }
    }

    /// Alle drei Sekunden /hello, bis eine andere Fassung antwortet. Dass
    /// der Server dazwischen nicht erreichbar ist, gehört dazu. Den Stand
    /// fragt es ohne Entsperr-Dialog: Nach dem Neustart ist die Verwaltung
    /// wieder zu, und mitten im Warten soll niemand nach dem Code gefragt
    /// werden.
    private func aufNeueFassungWarten(von: String) async {
        guard wartetSeit == nil else { return }
        let seit = Date()
        wartetSeit = seit
        dauertLange = false
        defer { wartetSeit = nil }
        while Date().timeIntervalSince(seit) < 30 * 60 {
            try? await Task.sleep(for: .seconds(3))
            if Task.isCancelled { return }
            if let v = (try? await session.client.hello())?.version, !v.isEmpty {
                if v != von {
                    erfolg = String(localized: "Bobcine \(v) läuft.", bundle: .bobcine, locale: .bobcine)
                    wartetSeit = nil
                    await laden()
                    return
                }
                if let u = try? await session.client.adminUpdate(), let grund = u.fehlgeschlagen(seit: seit) {
                    stand = u
                    // Was der Aktualisierer meldet, ist schon ein Satz; die
                    // Notiz des Servers dagegen ist roher Text.
                    fehler = u.aktualisiererFehler != nil ? grund : Self.klartext
                    return
                }
            }
            dauertLange = Date().timeIntervalSince(seit) > 10 * 60
        }
    }
}

extension HandyUpdateAbschnitt {
    /// Warum das Update scheiterte, in Worten. Der Server notiert rohen Text
    /// („für darwin/amd64 gibt es in v9.9.9 kein Paket") — der gehört
    /// ins Protokoll. Derselbe Satz wie auf Android.
    static var klartext: String {
        String(localized: "Das Update hat nicht geklappt. Bobcine läuft mit der bisherigen Fassung weiter.", bundle: .bobcine, locale: .bobcine)
            + "\n" + String(localized: "Einzelheiten stehen unten im Protokoll.", bundle: .bobcine, locale: .bobcine)
    }
}

// MARK: - Protokoll

/// Die neuesten Einträge, die jüngsten zuerst, zum Filtern und Teilen.
private struct HandyProtokollView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var zurueck
    @State private var stufe = "all"
    @State private var zeilen: [LogLine] = []
    @State private var laedt = true
    @State private var fehler: String?
    /// Dieselben Zeilen als Textdatei — zum Teilen oder Sichern.
    @State private var datei: URL?

    var body: some View {
        List {
            Section {
                ForEach(Array(zeilen.enumerated()), id: \.offset) { _, z in zeile(z) }
            } header: {
                Picker("Stufe", selection: $stufe) {
                    Text("Alle").tag("all")
                    Text("Warnungen").tag("warn")
                    Text("Fehler").tag("error")
                }
                .pickerStyle(.segmented)
                .textCase(nil)
                .padding(.bottom, 10)
            }
        }
        .overlay {
            if let fehler {
                Loading(loading: false, error: fehler, retry: laden)
            } else if laedt, zeilen.isEmpty {
                ProgressView().controlSize(.large)
            } else if zeilen.isEmpty {
                ContentUnavailableView("Keine Einträge", systemImage: "checkmark.circle")
            }
        }
        .navigationTitle(String(localized: "Protokoll", bundle: .bobcine, locale: .bobcine))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                if let datei, !zeilen.isEmpty {
                    ShareLink(item: datei) { Label("Teilen", systemImage: "square.and.arrow.up") }
                }
            }
        }
        .sichtschutz()
        .onChange(of: session.verwaltungZu) { zurueck() }
        .task(id: stufe) { await laden() }
        .refreshable { await laden() }
        .onDisappear { if let datei { try? FileManager.default.removeItem(at: datei) } }
    }

    private func zeile(_ z: LogLine) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 6) {
                if let marke = marke(z.level) {
                    Text(marke.text).font(.caption.weight(.semibold)).foregroundStyle(marke.farbe)
                }
                Text(verbatim: [z.area, HandyVerwaltungView.wann(z.at)].filter { !$0.isEmpty }.joined(separator: " · "))
                    .font(.caption).foregroundStyle(Theme.label2)
            }
            Text(verbatim: z.message).font(.subheadline)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
        }
        .padding(.vertical, 2)
    }

    private func marke(_ stufe: String) -> (text: LocalizedStringKey, farbe: Color)? {
        switch stufe {
        case "error": (LocalizedStringKey("Fehler"), Theme.bad)
        case "warn": (LocalizedStringKey("Warnung"), Theme.warn)
        default: nil
        }
    }

    private func laden() async {
        laedt = true
        defer { laedt = false }
        let gewollt = stufe
        do {
            let neu = try await session.verwaltet { try await session.client.adminLog(level: gewollt) }
            guard gewollt == stufe else { return }
            zeilen = neu
            fehler = nil
            let ziel = FileManager.default.temporaryDirectory.appendingPathComponent("Bobcine-Protokoll.txt")
            // Bei gesperrtem Gerät nicht lesbar; die App räumt sie beim
            // Verlassen der Seite wieder weg.
            try? Data(KleineVerwaltung.protokollText(neu).utf8).write(to: ziel, options: [.atomic, .completeFileProtection])
            datei = ziel
        } catch {
            if !APIClient.istAbbruch(error) { fehler = Session.text(error) }
        }
    }
}

// MARK: - Wünsche der Familie

/// Je Titel eine Zeile; ein Tipp öffnet das Menü mit dem neuen Stand. Der
/// gilt für alle Wünsche zu diesem Titel. Entfernen geht nur am Computer.
private struct HandyWuenscheView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var zurueck
    @State private var gruppen: [WunschGruppe] = []
    @State private var stand = "open"
    @State private var laedt = true
    @State private var fehler: String?
    @State private var problem: String?
    /// Welcher Titel gerade geändert wird.
    @State private var arbeitet: String?

    private var gezeigt: [WunschGruppe] {
        gruppen.filter { g in
            stand == "done" ? g.zustand == "done" || g.zustand == "declined" : g.zustand == stand
        }
    }

    var body: some View {
        List {
            Section {
                ForEach(gezeigt) { g in zeile(g) }
            } header: {
                Picker("Stand", selection: $stand) {
                    Text("Offen").tag("open")
                    Text("In Arbeit").tag("working")
                    Text("Erledigt").tag("done")
                }
                .pickerStyle(.segmented)
                .textCase(nil)
                .padding(.bottom, 10)
            }
        }
        .overlay {
            if let fehler {
                Loading(loading: false, error: fehler, retry: laden)
            } else if laedt, gruppen.isEmpty {
                ProgressView().controlSize(.large)
            } else if gezeigt.isEmpty {
                ContentUnavailableView("Hier ist nichts", systemImage: "checkmark.circle")
            }
        }
        .navigationTitle(String(localized: "Wünsche der Familie", bundle: .bobcine, locale: .bobcine))
        .navigationBarTitleDisplayMode(.inline)
        .problemAlert($problem)
        .sichtschutz()
        .onChange(of: session.verwaltungZu) { zurueck() }
        .task { await laden() }
        .refreshable { await laden() }
    }

    private func zeile(_ g: WunschGruppe) -> some View {
        Menu {
            Section(g.titel) {
                knopf(g, "working", LocalizedStringKey("In Arbeit"), "hammer")
                knopf(g, "done", LocalizedStringKey("Erfüllt"), "checkmark.circle")
                knopf(g, "declined", LocalizedStringKey("Ablehnen"), "xmark.circle")
                knopf(g, "open", LocalizedStringKey("Wieder offen"), "arrow.uturn.backward")
            }
        } label: {
            HStack(spacing: 8) {
                WunschGruppenZeile(gruppe: g, von: g.von)
                if arbeitet == g.id {
                    ProgressView()
                } else {
                    Image(systemName: "ellipsis.circle").font(.title3).foregroundStyle(Theme.label2)
                        .accessibilityHidden(true)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(arbeitet != nil)
        .accessibilityHint("Stand ändern")
    }

    /// Den Stand, den schon alle haben, bietet das Menü nicht an.
    @ViewBuilder
    private func knopf(_ g: WunschGruppe, _ zu: String, _ text: LocalizedStringKey, _ symbol: String) -> some View {
        if g.wuensche.contains(where: { $0.state != zu }) {
            Button { Task { await aendern(g, zu: zu) } } label: { Label(text, systemImage: symbol) }
        }
    }

    /// Ein Wunsch nach dem anderen, nur die, deren Stand sich ändert. Beim
    /// ersten Fehler aufhören und den wahren Stand zeigen.
    private func aendern(_ g: WunschGruppe, zu: String) async {
        arbeitet = g.id
        defer { arbeitet = nil }
        do {
            for w in g.wuensche where w.state != zu {
                try await session.verwaltet { try await session.client.adminSetWishState(w.id, state: zu) }
            }
        } catch {
            if !APIClient.istAbbruch(error) { problem = Session.text(error) }
        }
        await laden()
    }

    private func laden() async {
        laedt = true
        defer { laedt = false }
        do {
            gruppen = Wunschgruppen.gruppieren(
                try await session.verwaltet { try await session.client.adminWuensche() })
            fehler = nil
        } catch {
            if !APIClient.istAbbruch(error) { fehler = Session.text(error) }
        }
    }
}
#endif
