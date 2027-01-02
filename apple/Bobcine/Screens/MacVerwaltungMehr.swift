// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Was der Mac-Verwaltung gegenüber dem Browser noch fehlte: Bibliotheken
// mit dem Ordnerwähler des Servers anlegen, offene Einladungen (auch für
// Kinderprofile) und Zurückziehen, Profile entfernen und „In MKV
// umwandeln" für ISO-Dateien, DVD-/Blu-ray-Ordner und ältere Formate.
//
// App Sandbox: Nichts davon fasst Dateien des Macs an. Die Ordner im Wähler
// sind Ordner des Servers (GET /admin/browse) — der Server liest die Filme,
// also wählt man dort; ein Finder-Dialog zeigte die falsche Platte. Auch das
// Umwandeln läuft ganz auf dem Server; die App fragt nur den Stand ab,
// solange die Seite offen ist.

#if os(macOS)

// MARK: - Ordnerwähler (Ordner auf dem Server)

/// Wie im Browser (app.js: bibWaehler): die Startpunkte, dann hinein,
/// höher, „Diesen nehmen". Daneben steht, wie viele Videos ungefähr darin
/// liegen — und ob Bobcine überhaupt hinein darf.
struct ServerOrdnerWaehler: View {
    @Environment(Session.self) private var session
    let nehmen: (String) -> Void

    @State private var liste: OrdnerListe?
    @State private var fehler: String?
    @State private var laedt = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                if let pfad = liste?.pfad, !pfad.isEmpty {
                    Text(verbatim: pfad).font(.system(.caption, design: .monospaced))
                        .foregroundStyle(Theme.label2).lineLimit(1).truncationMode(.head)
                        .textSelection(.enabled)
                } else {
                    Text("Wo möchtest du anfangen?").font(.caption).foregroundStyle(Theme.label2)
                }
                Spacer(minLength: 8)
                if let l = liste, !l.pfad.isEmpty {
                    Button("Höher") { Task { await laden(l.oben) } }
                    Button("Diesen nehmen") { nehmen(l.pfad) }
                        .buttonStyle(.borderedProminent)
                }
            }
            .controlSize(.small)
            .padding(10)
            .background(Theme.fill)

            if let fehler {
                Label(fehler, systemImage: "exclamationmark.triangle")
                    .font(.caption).foregroundStyle(Theme.warn)
                    .padding(10)
            }
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 0) {
                    ForEach(liste?.ordner ?? []) { o in
                        Button { Task { await laden(o.pfad) } } label: { zeile(o) }
                            .buttonStyle(.plain)
                        Divider()
                    }
                    if let l = liste, (l.ordner ?? []).isEmpty, !laedt {
                        Text("Hier liegen keine Unterordner.").font(.caption).foregroundStyle(Theme.label2)
                            .padding(10)
                    }
                }
            }
            .frame(minHeight: 160, maxHeight: 260)
            if let l = liste, l.pfad.isEmpty, l.imContainer == true {
                Text("Bobcine läuft in einem Container und sieht vom NAS nur die Ordner, die ihm in der docker-compose.yml unter „volumes“ freigegeben sind. Fehlt einer, dort eintragen und den Container neu starten.")
                    .font(.caption).foregroundStyle(Theme.label2).padding(10)
            }
            if let hier = liste?.hier, hier > 0 {
                Text(hierText(hier, mehr: liste?.hierMehr == true))
                    .font(.caption).foregroundStyle(Theme.label2).padding(10)
            }
        }
        .overlay { if laedt && liste == nil { ProgressView() } }
        .background(RoundedRectangle(cornerRadius: 8).strokeBorder(Theme.hairline))
        .task { await laden("") }
    }

    private func zeile(_ o: OrdnerEintrag) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "folder").foregroundStyle(Theme.label2)
            VStack(alignment: .leading, spacing: 1) {
                Text(verbatim: o.name).lineLimit(1)
                if o.freigabe == true {
                    Text("für Bobcine freigegeben").font(.caption).foregroundStyle(Theme.label2)
                }
            }
            Spacer(minLength: 8)
            if o.gesperrt == true {
                Text("kein Zugriff").font(.caption).foregroundStyle(Theme.warn)
            } else if o.filme > 0 {
                Text(videosText(o)).font(.caption.weight(.medium)).foregroundStyle(Theme.accent)
            } else {
                Text("keine Videos").font(.caption).foregroundStyle(Theme.label3)
            }
            Image(systemName: "chevron.right").font(.caption).foregroundStyle(Theme.label3)
        }
        .padding(.horizontal, 10).padding(.vertical, 7)
        .contentShape(Rectangle())
    }

    /// Gezählt wird mit Deckel (bibliothek.go) — „mindestens", wenn
    /// abgeschnitten.
    private func videosText(_ o: OrdnerEintrag) -> String {
        if o.filme >= 200 { return String(localized: "über 200 Videos", bundle: .bobcine, locale: .bobcine) }
        let n = o.filme
        return o.mehr == true ? String(localized: "mindestens \(n) Videos", bundle: .bobcine, locale: .bobcine)
            : String(localized: "\(n) Videos", bundle: .bobcine, locale: .bobcine)
    }

    private func hierText(_ n: Int, mehr: Bool) -> String {
        if n >= 200 { return String(localized: "Hier und in den Unterordnern liegen über 200 Videodateien.", bundle: .bobcine, locale: .bobcine) }
        return mehr ? String(localized: "Hier und in den Unterordnern liegen mindestens \(n) Videodateien.", bundle: .bobcine, locale: .bobcine)
            : String(localized: "Hier und in den Unterordnern liegen \(n) Videodateien.", bundle: .bobcine, locale: .bobcine)
    }

    private func laden(_ pfad: String) async {
        laedt = true
        defer { laedt = false }
        do {
            liste = try await session.verwaltet { try await session.client.adminBrowse(pfad: pfad) }
            fehler = nil
        } catch {
            if APIClient.istAbbruch(error) { return }
            fehler = Session.text(error)
        }
    }
}

// MARK: - Bibliothek anlegen

/// Name, Art, Ordner auf dem Server — dann anlegen und gleich prüfen,
/// wie im Browser („Anlegen und prüfen").
struct BibliothekAnlegenView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let fertig: @MainActor (Library) async -> Void

    @State private var name = ""
    @State private var art = "movie"
    @State private var pfad = ""
    @State private var waehlerOffen = false
    @State private var fehler: String?
    @State private var laeuft = false

    private var bereit: Bool {
        !name.trimmingCharacters(in: .whitespaces).isEmpty && !pfad.trimmingCharacters(in: .whitespaces).isEmpty
    }

    var body: some View {
        Form {
            Section {
                TextField("Name", text: $name, prompt: Text("Filme"))
                Picker("Art", selection: $art) {
                    Text("Filme").tag("movie")
                    Text("Serien").tag("series")
                }
            } footer: { Group {
                Text("Bei Filmen und Serien nur eine Angabe darüber, was hier liegt. Folgen erkennt Bobcine am Namen (S01E02) oder am Staffelordner darüber — auch wenn hier „Filme“ steht.")
                    .font(.caption)
            }.fussnote() }
            Section {
                HStack {
                    TextField("Ordner auf dem Server", text: $pfad, prompt: Text(verbatim: "/volume1/video/Filme"))
                        .font(.system(.body, design: .monospaced))
                    Button(waehlerOffen ? "Schliessen" : "Durchsuchen …") { waehlerOffen.toggle() }
                }
                if waehlerOffen {
                    ServerOrdnerWaehler { gewaehlt in
                        pfad = gewaehlt
                        if name.isEmpty { name = URL(fileURLWithPath: gewaehlt).lastPathComponent }
                        waehlerOffen = false
                    }
                }
            } footer: { Group {
                Text("Der Pfad, unter dem der Server die Dateien sieht — bei Docker der Pfad im Container. Unterordner werden mitgelesen.")
                    .font(.caption)
            }.fussnote() }
            if let fehler {
                Section { Text(fehler).foregroundStyle(Theme.bad) }
            }
        }
        .formStyle(.grouped)
        .frame(minWidth: 520, minHeight: waehlerOffen ? 560 : 340)
        .seitenGrund()
        .navigationTitle(String(localized: "Neue Bibliothek", bundle: .bobcine, locale: .bobcine))
        .toolbar {
            ToolbarItem(placement: .cancellationAction) {
                Button("Abbrechen") { dismiss() }
            }
            ToolbarItem(placement: .confirmationAction) {
                Button(laeuft ? "Einen Moment …" : "Anlegen und prüfen") { Task { await anlegen() } }
                    .disabled(!bereit || laeuft)
            }
        }
    }

    private func anlegen() async {
        laeuft = true
        defer { laeuft = false }
        let n = name.trimmingCharacters(in: .whitespaces)
        let p = pfad.trimmingCharacters(in: .whitespaces)
        let a = art
        do {
            let lib = try await session.verwaltet {
                try await session.client.adminCreateLibrary(name: n, kind: a, path: p, language: "de")
            }
            try? await session.verwaltet { try await session.client.adminScan(libraryId: lib.id) }
            await fertig(lib)
            dismiss()
        } catch {
            fehler = Session.text(error)
        }
    }
}

// MARK: - Einladen und offene Einladungen

/// „Jemanden einladen" wie im Browser (schutz.js: einladungsFormular):
/// erwachsenes Profil oder Kinderprofil mit Altersgrenze, welche
/// Bibliotheken — danach Link und Code. Darunter die offenen Einladungen
/// mit „Zurückziehen".
struct EinladenAbschnitt: View {
    @Environment(Session.self) private var session

    @State private var bibliotheken: [Library] = []
    @State private var auswahl: Set<String> = []
    @State private var kind = false
    @State private var alter = 12
    @State private var link: String?
    @State private var code: String?
    /// Zum Weiterschicken an jemanden ausserhalb, wie im Browser.
    @State private var nachricht: String?
    @State private var laeuft = false
    @State private var fehler: String?
    @State private var offen: [OffeneEinladung] = []
    @State private var zurueckziehen: OffeneEinladung?

    /// Wie im Browser: die Stufen für Kinder (KINDERSTUFEN in schutz.js).
    static let kinderStufen = [0, 6, 12, 16]

    var body: some View {
        Section {
            Picker("Art des Profils", selection: $kind) {
                Text("Erwachsenes Profil").tag(false)
                Text("Kinderprofil").tag(true)
            }
            .pickerStyle(.segmented)
            if kind {
                Picker("Altersgrenze", selection: $alter) {
                    ForEach(Self.kinderStufen, id: \.self) { n in
                        Text("bis FSK \(n)").tag(n)
                    }
                }
                Text("Ein Kinderprofil sieht nur Titel mit passender Freigabe – ungeprüfte Titel bleiben verborgen, Herunterladen ist aus.")
                    .font(.caption).foregroundStyle(Theme.label2)
            }
            if bibliotheken.isEmpty {
                Text("Noch keine Bibliotheken.").foregroundStyle(Theme.label2)
            }
            ForEach(bibliotheken) { l in
                Toggle(l.name, isOn: Binding(
                    get: { auswahl.contains(l.id) },
                    set: { an in if an { auswahl.insert(l.id) } else { auswahl.remove(l.id) } }))
            }
            Button(laeuft ? "Einen Moment …" : "Einladungslink erzeugen") { Task { await einladen() } }
                .disabled(laeuft)
            if let nachricht {
                VStack(alignment: .leading, spacing: 8) {
                    Text("Diese Nachricht weiterschicken")
                    Text(verbatim: nachricht).font(.callout).textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(12)
                        .background(RoundedRectangle(cornerRadius: 10).fill(Theme.fill))
                    HStack {
                        ShareLink(item: nachricht) { Text("Teilen") }
                        Button("Nachricht kopieren") { kopieren(nachricht) }
                    }
                    Text("Geht von überall, auch wenn jemand noch nie bei dir zu Hause war. Schick sie nur der Person, die du meinst.")
                        .font(.caption).foregroundStyle(Theme.label2)
                }
            }
            if let link {
                LabeledContent(nachricht == nil ? "Link" : "Link für den Browser, nur im Heimnetz") {
                    HStack {
                        Text(verbatim: link).font(.system(.caption, design: .monospaced)).textSelection(.enabled)
                        Button("Kopieren") { kopieren(link) }
                    }
                }
            }
            if let code {
                LabeledContent("Oder nur der Code") {
                    HStack {
                        Text(verbatim: Self.gruppen(code)).font(.system(.body, design: .monospaced)).textSelection(.enabled)
                        Button("Kopieren") { kopieren(code) }
                    }
                }
            }
            if let fehler {
                Text(fehler).foregroundStyle(Theme.bad)
            }
        } header: {
            Text("Jemanden einladen")
        } footer: { Group {
            Text("Gilt sieben Tage und nur einmal. Was jemand sehen darf, stellst du danach am Konto ein — oder für mehrere zusammen unter „Gruppen“.")
        }.fussnote() }
        .task { await laden() }

        if !offen.isEmpty {
            Section {
                ForEach(offen) { e in
                    HStack(spacing: 12) {
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Text(artText(e))
                                Text(verbatim: "…" + e.ende).font(.system(.caption, design: .monospaced))
                                    .foregroundStyle(Theme.label2)
                            }
                            Text(zeile(e)).font(.caption).foregroundStyle(Theme.label2)
                        }
                        Spacer()
                        Button("Zurückziehen") { zurueckziehen = e }
                    }
                }
            } header: {
                Text("Offene Einladungen")
            } footer: {
                Text("Eine zurückgezogene Einladung lässt sich nicht mehr einlösen.")
            }
            .confirmationDialog("Einladung zurückziehen?",
                                isPresented: Binding(get: { zurueckziehen != nil },
                                                     set: { if !$0 { zurueckziehen = nil } }),
                                presenting: zurueckziehen) { e in
                Button("Zurückziehen", role: .destructive) { Task { await einladungZurueckziehen(e) } }
                Button("Abbrechen", role: .cancel) {}
            } message: { _ in
                Text("Eine zurückgezogene Einladung lässt sich nicht mehr einlösen.")
            }
        }
    }

    /// „Kinderprofil · bis FSK 12" oder „Erwachsenes Profil"
    private func artText(_ e: OffeneEinladung) -> String {
        guard e.kinderprofil else { return String(localized: "Erwachsenes Profil", bundle: .bobcine, locale: .bobcine) }
        guard let grenze: Int = e.altersgrenze else { return String(localized: "Kinderprofil", bundle: .bobcine, locale: .bobcine) }
        return String(localized: "Kinderprofil · bis FSK \(grenze)", bundle: .bobcine, locale: .bobcine)
    }

    /// „gilt bis 9. Dezember, 14:00 · 2 Bibliotheken · von Anna"
    private func zeile(_ e: OffeneEinladung) -> String {
        let wann = Sprache.zeitpunkt(e.expiresAt)
        var teile = [String(localized: "gilt bis \(wann)", bundle: .bobcine, locale: .bobcine),
                     String(localized: "\(e.bibliotheken) Bibliotheken", bundle: .bobcine, locale: .bobcine)]
        if let von = e.von, !von.isEmpty { teile.append(String(localized: "von \(von)", bundle: .bobcine, locale: .bobcine)) }
        return teile.joined(separator: " · ")
    }

    /// „2IH44II3V7DNNZNY" → „2IH4-4II3-V7DN-NZNY", wie im Browser.
    static func gruppen(_ code: String) -> String {
        var out = ""
        for (i, z) in code.enumerated() {
            if i > 0 && i % 4 == 0 { out.append("-") }
            out.append(z)
        }
        return out
    }

    private func laden() async {
        let libs = (try? await session.verwaltet { try await session.client.adminLibraries() }) ?? []
        if bibliotheken.isEmpty { auswahl = Set(libs.map(\.id)) }
        bibliotheken = libs
        offen = (try? await session.verwaltet { try await session.client.adminInvites() }) ?? []
    }

    private func einladen() async {
        laeuft = true
        defer { laeuft = false }
        let libs = bibliotheken.map(\.id).filter { auswahl.contains($0) }
        let istKind = kind, grenze = alter
        do {
            let inv = try await session.verwaltet {
                try await session.client.adminCreateInvite(libraries: libs, kinderprofil: istKind, altersgrenze: grenze)
            }
            code = inv.code
            nachricht = inv.nachricht
            let basis = await session.client.baseURL
            var teile = URLComponents(url: basis, resolvingAgainstBaseURL: false)
            teile?.path = "/"
            teile?.queryItems = [URLQueryItem(name: "einladung", value: inv.code)]
            link = teile?.url?.absoluteString
            fehler = nil
            offen = (try? await session.verwaltet { try await session.client.adminInvites() }) ?? offen
        } catch {
            fehler = Session.text(error)
        }
    }

    private func einladungZurueckziehen(_ e: OffeneEinladung) async {
        do {
            try await session.verwaltet { try await session.client.adminInviteZurueckziehen(e.kennung) }
            fehler = nil
        } catch {
            fehler = Session.text(error)
        }
        zurueckziehen = nil
        offen = (try? await session.verwaltet { try await session.client.adminInvites() }) ?? []
    }

    private func kopieren(_ text: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }
}

// MARK: - Profil entfernen

/// „Profil entfernen …" am Konto — nur Besitzer und Vollzugriff, nie der
/// Besitzer selbst und nie das eigene Profil. Unumkehrbar: rote Rückfrage.
struct KontoEntfernenAbschnitt: View {
    @Environment(Session.self) private var session
    let konto: KontoEintrag
    let entfernt: @MainActor () async -> Void

    @State private var fragen = false
    @State private var fehler: String?

    @MainActor static func erlaubt(_ konto: KontoEintrag, session: Session) -> Bool {
        session.isOwner && !konto.isOwner && konto.id != session.me?.account.id
    }

    var body: some View {
        Section {
            Button("Profil entfernen …", role: .destructive) { fragen = true }
            if let fehler {
                Text(fehler).foregroundStyle(Theme.bad)
            }
        }
        .confirmationDialog("\(konto.name) entfernen?", isPresented: $fragen, titleVisibility: .visible) {
            Button("Entfernen", role: .destructive) { Task { await entfernen() } }
            Button("Abbrechen", role: .cancel) {}
        } message: {
            Text("Das Profil verschwindet von allen Geräten, samt Verlauf, Merkliste, Bewertungen und eigenen Listen. Was \(konto.name) in geteilte Listen anderer gelegt hat, bleibt dort. Das lässt sich nicht rückgängig machen.")
        }
    }

    private func entfernen() async {
        let id = konto.id
        do {
            try await session.verwaltet { try await session.client.adminDeleteAccount(id) }
            fehler = nil
            await entfernt()
        } catch {
            fehler = Session.text(error)
        }
    }
}

// MARK: - In MKV umwandeln

/// Wie im Browser unter Aufräumen: ISO-Dateien und DVD-/Blu-ray-Ordner
/// (der Hauptfilm als MKV daneben) und ältere Dateiformate (AVI, WMV, MPG
/// …, ohne Neurechnen in MKV umgepackt). Nur Besitzer und Vollzugriff —
/// es schreibt in die Medienordner.
struct InMkvUmwandelnView: View {
    @Environment(Session.self) private var session

    @State private var scheiben: [String] = []
    @State private var umgewandelt: Set<String> = []
    @State private var scheibe: ScheibenStand?
    @State private var mkv: MkvListe?
    @State private var stand: MkvStand?
    @State private var loading = true
    @State private var error: String?
    @State private var meldung: String?
    /// Die Rückfrage vor dem Umpacken: welche Dateien (leer: alle).
    @State private var frage: MkvFrage?
    @State private var originalBehalten = false
    @State private var takt: Task<Void, Never>?

    struct MkvFrage: Identifiable {
        let id = UUID()
        let fileIds: [String]
        let titel: String
    }

    private var alt: [MkvDatei] { (mkv?.dateien ?? []).filter(\.inAllen) }
    private var mp4: [MkvDatei] { (mkv?.dateien ?? []).filter { !$0.inAllen } }
    private var zahlAlle: Int { (mkv?.formate ?? []).filter(\.inAllen).reduce(0) { $0 + $1.anzahl } }

    var body: some View {
        List {
            if let meldung {
                Section { Label(meldung, systemImage: "info.circle") }
            }
            if !scheiben.isEmpty {
                Section {
                    ForEach(scheiben, id: \.self) { pfad in scheibenZeile(pfad) }
                } header: {
                    Text("ISO-Dateien und DVD-/Blu-ray-Ordner · \(scheiben.count)")
                } footer: { Group {
                    Text("Der Hauptfilm wird ohne Qualitätsverlust als MKV daneben gelegt — mit allen Ton- und Untertitelspuren und den Kapiteln. Die ISO bzw. der Ordner bleibt. Eine Umwandlung zur Zeit.")
                }.fussnote() }
            }
            if let m = mkv, !(m.dateien ?? []).isEmpty {
                Section {
                    mkvKopf(m)
                    ForEach(alt) { d in mkvZeile(d) }
                    if !mp4.isEmpty {
                        DisclosureGroup {
                            ForEach(mp4) { d in mkvZeile(d) }
                        } label: {
                            LabeledContent {
                                Text(verbatim: "\(mp4.count)").foregroundStyle(Theme.label2)
                            } label: {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("MP4 und M4V")
                                    Text("meist schon gut – nicht bei „Alle umwandeln“")
                                        .font(.caption).foregroundStyle(Theme.label2)
                                }
                            }
                        }
                    }
                } header: {
                    Text("Ältere Dateiformate · \(m.gesamt)")
                } footer: { Group {
                    Text("Packt Bild, Ton, Untertitel und Kapitel ohne Neurechnen in eine MKV – nichts geht an Qualität verloren. Bobcine schreibt erst eine vorläufige Datei, prüft sie und ersetzt das Original nur, wenn alles stimmt. Stand, Gesehen und Vorschaubilder bleiben am Titel.")
                }.fussnote() }
            }
        }
        .overlay {
            if !loading, error == nil, scheiben.isEmpty, (mkv?.dateien ?? []).isEmpty {
                ContentUnavailableView("Nichts umzuwandeln", systemImage: "checkmark.circle",
                    description: Text("Keine ISO-Dateien, keine DVD- oder Blu-ray-Ordner und keine älteren Dateiformate."))
            } else {
                Loading(loading: loading, error: error, retry: laden)
            }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "In MKV umwandeln", bundle: .bobcine, locale: .bobcine))
        .task { await laden() }
        .onDisappear { takt?.cancel(); takt = nil }
        .sheet(item: $frage) { f in frageBlatt(f) }
    }

    // MARK: Scheiben

    @ViewBuilder
    private func scheibenZeile(_ pfad: String) -> some View {
        let meins = scheibe?.pfad == pfad ? scheibe : nil
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: pfad).font(.system(.caption, design: .monospaced))
                .lineLimit(2).truncationMode(.middle).textSelection(.enabled)
            if let s = meins, s.laeuft {
                ProgressView(value: s.anteil)
                HStack {
                    Text(scheibeSchritt(s)).font(.caption).foregroundStyle(Theme.label2)
                    Spacer()
                    Button("Abbrechen") { Task { await scheibeAbbrechen() } }
                }
            } else {
                if let s = meins, s.ergebnis == "fertig" {
                    Text("Fertig – der Film erscheint nach dem nächsten Durchlauf.").font(.caption).foregroundStyle(Theme.good)
                } else if umgewandelt.contains(pfad) {
                    Text("Schon umgewandelt – die MKV liegt daneben.").font(.caption).foregroundStyle(Theme.label2)
                } else {
                    if let s = meins, s.ergebnis == "fehler" {
                        Text(s.fehler ?? String(localized: "Das Umwandeln ist gescheitert.", bundle: .bobcine, locale: .bobcine))
                            .font(.caption).foregroundStyle(Theme.bad)
                    } else if let s = meins, s.ergebnis == "abgebrochen" {
                        Text("Abgebrochen.").font(.caption).foregroundStyle(Theme.label2)
                    }
                    Button("In MKV umwandeln") { Task { await scheibeStarten(pfad) } }
                        .disabled(scheibe?.laeuft == true || stand?.laeuft == true)
                }
            }
        }
        .controlSize(.small)
        .padding(.vertical, 3)
    }

    private func scheibeSchritt(_ s: ScheibenStand) -> String {
        let p = Int((s.anteil * 100).rounded())
        let was: String = switch s.schritt ?? "" {
        case "auspacken": String(localized: "Wird ausgepackt … \(p) %", bundle: .bobcine, locale: .bobcine)
        case "umwandeln": String(localized: "Wird umgewandelt … \(p) %", bundle: .bobcine, locale: .bobcine)
        default: String(localized: "Wird vorbereitet …", bundle: .bobcine, locale: .bobcine)
        }
        return was + restText(s.restSek)
    }

    // MARK: Ältere Formate

    private func mkvKopf(_ m: MkvListe) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text((m.formate ?? []).map { "\($0.name) · \($0.anzahl) · \(groesse($0.bytes))" }.joined(separator: "   "))
                .font(.caption).foregroundStyle(Theme.label2)
            HStack {
                if let s = stand, s.laeuft {
                    Text(warteschlangeText(s)).font(.caption).foregroundStyle(Theme.label2)
                    Spacer()
                    Button("Abbrechen") { Task { await mkvAbbrechen() } }
                } else if zahlAlle > 0 {
                    Button("Alle umwandeln (\(zahlAlle))") {
                        frage = MkvFrage(fileIds: [], titel: String(localized: "Alle umwandeln (\(zahlAlle))", bundle: .bobcine, locale: .bobcine))
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(m.ffmpeg == false || scheibe?.laeuft == true)
                }
            }
            if !m.ffmpeg {
                Text("FFmpeg fehlt auf dem Server, darum kann er nicht umwandeln.").font(.caption).foregroundStyle(Theme.warn)
            }
            if m.gesamt > (m.dateien ?? []).count {
                let n = (m.dateien ?? []).count
                Text("Gezeigt werden die ersten \(n); „Alle umwandeln“ nimmt alle.").font(.caption).foregroundStyle(Theme.label2)
            }
        }
        .controlSize(.small)
    }

    @ViewBuilder
    private func mkvZeile(_ d: MkvDatei) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text(verbatim: d.anzeige).lineLimit(1)
                Spacer(minLength: 8)
                Text(verbatim: d.formatName).font(.caption2.weight(.semibold))
                    .padding(.horizontal, 6).padding(.vertical, 2)
                    .background(Capsule().fill(Theme.fill))
                Text(groesse(d.sizeBytes)).font(.caption.monospacedDigit()).foregroundStyle(Theme.label2)
            }
            Text(verbatim: d.pfad).font(.system(.caption2, design: .monospaced)).foregroundStyle(Theme.label3)
                .lineLimit(1).truncationMode(.head).help(d.pfad)
            mkvTat(d)
        }
        .controlSize(.small)
        .padding(.vertical, 3)
    }

    @ViewBuilder
    private func mkvTat(_ d: MkvDatei) -> some View {
        if let s = stand, s.aktuell?.fileId == d.fileId {
            ProgressView(value: s.anteil)
            Text(mkvSchritt(s)).font(.caption).foregroundStyle(Theme.label2)
        } else if (stand?.wartend ?? []).contains(d.fileId) {
            Text("In der Warteschlange").font(.caption).foregroundStyle(Theme.label2)
        } else if let e = stand?.ergebnisse?.first(where: { $0.fileId == d.fileId }), e.ergebnis == "fertig" {
            Text("Fertig – jetzt als MKV in der Mediathek.").font(.caption).foregroundStyle(Theme.good)
        } else {
            if let e = stand?.ergebnisse?.first(where: { $0.fileId == d.fileId }) {
                if e.ergebnis == "fehler" {
                    Text(e.fehler ?? String(localized: "Das Umwandeln ist gescheitert.", bundle: .bobcine, locale: .bobcine))
                        .font(.caption).foregroundStyle(Theme.bad)
                } else if e.ergebnis == "abgebrochen" {
                    Text("Abgebrochen.").font(.caption).foregroundStyle(Theme.label2)
                }
            }
            Button("In MKV umwandeln") { frage = MkvFrage(fileIds: [d.fileId], titel: d.anzeige) }
                .disabled(mkv?.ffmpeg == false || scheibe?.laeuft == true)
        }
    }

    private func mkvSchritt(_ s: MkvStand) -> String {
        let p = Int((s.anteil * 100).rounded())
        switch s.schritt ?? "" {
        case "umpacken": return String(localized: "Wird umgewandelt … \(p) %", bundle: .bobcine, locale: .bobcine) + restText(s.restSek)
        case "kontrollieren": return String(localized: "Wird geprüft …", bundle: .bobcine, locale: .bobcine)
        case "eintragen": return String(localized: "Wird eingetragen …", bundle: .bobcine, locale: .bobcine)
        case "warten": return String(localized: "Wartet, bis die andere Umwandlung fertig ist …", bundle: .bobcine, locale: .bobcine)
        default: return String(localized: "Wird vorbereitet …", bundle: .bobcine, locale: .bobcine)
        }
    }

    private func warteschlangeText(_ s: MkvStand) -> String {
        var t = String(localized: "\(s.fertig) fertig, \(s.offen) warten", bundle: .bobcine, locale: .bobcine)
        if s.gescheitert > 0 { t += " · " + String(localized: "\(s.gescheitert) gescheitert", bundle: .bobcine, locale: .bobcine) }
        return t
    }

    /// Rückfrage wie im Browser (mkvFrage): was passiert, und was mit dem
    /// Original geschehen soll — Standard: löschen, nachdem die MKV geprüft ist.
    private func frageBlatt(_ f: MkvFrage) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(verbatim: f.titel).font(.title3.weight(.semibold))
            Text("Bild, Ton, Untertitel und Kapitel kommen ohne Neurechnen in eine MKV. Das Original wird erst ersetzt, wenn die MKV geprüft ist.")
                .foregroundStyle(Theme.label2)
            Picker("Was mit dem Original geschieht", selection: $originalBehalten) {
                Text("Original löschen — erst, wenn die MKV geprüft ist.").tag(false)
                Text("Original behalten — es wandert in den Unterordner „.lumen-original“, den Bobcine nicht einliest.").tag(true)
            }
            .pickerStyle(.radioGroup)
            HStack {
                Spacer()
                Button("Abbrechen", role: .cancel) { frage = nil }
                    .keyboardShortcut(.cancelAction)
                Button("Umwandeln") { Task { await mkvStarten(f) } }
                    .buttonStyle(.borderedProminent)
            }
        }
        .padding(22)
        .frame(width: 480)
    }

    // MARK: Hilfen

    private func restText(_ sek: Int?) -> String {
        guard let sek, sek > 0 else { return "" }
        if sek < 90 { return " · " + String(localized: "noch knapp eine Minute", bundle: .bobcine, locale: .bobcine) }
        let min = Int((Double(sek) / 60).rounded())
        return " · " + String(localized: "noch etwa \(min) Min.", bundle: .bobcine, locale: .bobcine)
    }

    private func groesse(_ bytes: Int64) -> String {
        ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file)
    }

    // MARK: Laden und Aufträge

    private func laden() async {
        error = nil
        do {
            let a = try await session.verwaltet { try await session.client.adminCleanup() }
            scheiben = a.scheiben
            umgewandelt = Set(a.umgewandelt ?? [])
            mkv = try? await session.verwaltet { try await session.client.adminMkvListe() }
            stand = mkv?.stand
            if !scheiben.isEmpty {
                scheibe = try? await session.verwaltet { try await session.client.adminScheibeStand() }
            }
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
        taktSetzen()
    }

    /// Solange etwas läuft, alle anderthalb Sekunden den Stand holen — nur,
    /// solange die Seite offen ist; sonst gar nicht.
    private func taktSetzen() {
        takt?.cancel()
        takt = nil
        guard scheibe?.laeuft == true || stand?.laeuft == true else { return }
        takt = Task {
            try? await Task.sleep(for: .milliseconds(1500))
            if Task.isCancelled { return }
            await standHolen()
        }
    }

    private func standHolen() async {
        let scheibeVorher = scheibe?.laeuft == true, mkvVorher = stand?.laeuft == true
        if scheibeVorher {
            scheibe = try? await session.verwaltet { try await session.client.adminScheibeStand() }
        }
        if mkvVorher {
            stand = try? await session.verwaltet { try await session.client.adminMkvStand() }
        }
        if mkvVorher, stand?.laeuft != true {
            meldung = (stand?.gescheitert ?? 0) > 0
                ? String(localized: "Umwandeln beendet – \(stand?.gescheitert ?? 0) Dateien gescheitert.", bundle: .bobcine, locale: .bobcine)
                : String(localized: "Fertig umgewandelt.", bundle: .bobcine, locale: .bobcine)
            // Die umgewandelten Dateien sind jetzt MKV und fallen heraus;
            // Fehler bleiben an ihrer Zeile stehen.
            if (stand?.gescheitert ?? 0) == 0 {
                mkv = try? await session.verwaltet { try await session.client.adminMkvListe() }
            }
        }
        taktSetzen()
    }

    private func scheibeStarten(_ pfad: String) async {
        do {
            let auftrag = try await session.verwaltet { try await session.client.adminScheibeUmwandeln(pfad: pfad) }
            meldung = auftrag.status
            scheibe = try? await session.verwaltet { try await session.client.adminScheibeStand() }
        } catch {
            meldung = Session.text(error)
        }
        taktSetzen()
    }

    private func scheibeAbbrechen() async {
        do { try await session.verwaltet { try await session.client.adminScheibeAbbrechen() } }
        catch { meldung = Session.text(error) }
        scheibe = try? await session.verwaltet { try await session.client.adminScheibeStand() }
        taktSetzen()
    }

    private func mkvStarten(_ f: MkvFrage) async {
        frage = nil
        let behalten = originalBehalten
        do {
            let r = try await session.verwaltet {
                try await session.client.adminMkvUmwandeln(fileIds: f.fileIds, alle: f.fileIds.isEmpty,
                                                          originalBehalten: behalten)
            }
            meldung = r.status
            stand = try? await session.verwaltet { try await session.client.adminMkvStand() }
        } catch {
            meldung = Session.text(error)
        }
        taktSetzen()
    }

    private func mkvAbbrechen() async {
        do { try await session.verwaltet { try await session.client.adminMkvAbbrechen() } }
        catch { meldung = Session.text(error) }
        stand = try? await session.verwaltet { try await session.client.adminMkvStand() }
        taktSetzen()
    }
}

#endif
