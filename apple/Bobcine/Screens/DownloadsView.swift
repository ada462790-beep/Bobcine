// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Downloads auf iPhone, iPad und Mac: der Knopf auf der Titelseite und
// die Liste unter „Ich" (Mac und iPad: in der Seitenleiste). Die Arbeit
// macht `Downloads` in BobcineKit; hier steht nur, wie es aussieht.

/// Der Knopf auf der Titelseite. Fragt den Server, ob dieses Profil den
/// Titel laden darf; kennt der Server den Weg nicht oder sagt er nein, gibt
/// es keinen Knopf.
struct DownloadKnopf: View {
    @Environment(Session.self) private var session
    let item: Item

    @State private var info: DownloadInfo?
    @State private var wahl = false
    @State private var fehler: String?
    /// Die Datei, für die gerade Qualität und Dringlichkeit gewählt werden.
    @State private var qualitaetFuer: DownloadDatei?

    private var downloads: Downloads { Downloads.shared }
    private var eintrag: DownloadEintrag? { downloads.katalog.fuer(itemId: item.id) }

    var body: some View {
        Group {
            if let eintrag {
                vorhanden(eintrag)
            } else if let info, info.erlaubt, !info.dateien.isEmpty {
                Button {
                    if info.dateien.count > 1 { wahl = true } else { waehlen(info.dateien[0]) }
                } label: {
                    Label("Laden", systemImage: "arrow.down.circle")
                }
                .buttonStyle(RundKnopf())
                .accessibilityLabel("Herunterladen")
            }
        }
        .task(id: item.id) { await infoHolen() }
        // Solange der Server vorbereitet: ab und zu nachfragen, nur solange
        // die Titelseite offen ist.
        .task(id: eintrag?.zustand == .vorbereitung) {
            while eintrag?.zustand == .vorbereitung, !Task.isCancelled {
                if let server = session.aktiverServer, let me = session.me {
                    await downloads.nachsehen(client: session.client, serverId: server.id, accountId: me.account.id)
                }
                try? await Task.sleep(for: .seconds(5))
            }
        }
        .sheet(item: $qualitaetFuer) { datei in
            QualitaetsWahl(datei: datei) { stufe, dringend in
                qualitaetFuer = nil
                Task { await bestellen(datei, stufe: stufe, dringend: dringend) }
            }
        }
        .confirmationDialog("Welche Fassung laden?", isPresented: $wahl, titleVisibility: .visible) {
            ForEach(info?.dateien ?? []) { d in
                Button(d.beschriftung) { waehlen(d) }
            }
            Button("Abbrechen", role: .cancel) {}
        } message: {
            if let frei = Downloads.freierPlatz() {
                Text("Frei auf diesem Gerät: \(Downloads.groesseText(frei))")
            }
        }
        .alert("Download", isPresented: Binding(
            get: { fehler != nil }, set: { if !$0 { fehler = nil } })) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(fehler ?? "")
        }
    }

    @ViewBuilder
    private func vorhanden(_ e: DownloadEintrag) -> some View {
        switch e.zustand {
        case .fertig:
            Menu {
                Button("Download löschen", systemImage: "trash", role: .destructive) {
                    downloads.loeschen(e.fileId)
                }
            } label: {
                Label("Geladen", systemImage: "checkmark.circle.fill")
                    .labelStyle(AktionLabelStyle(an: true))
            }
            .buttonStyle(RundKnopf(an: true))
            .accessibilityLabel("Heruntergeladen. Antippen zum Löschen.")
        case .vorbereitung:
            Button {
                downloads.loeschen(e.fileId, client: session.client)
            } label: {
                Label {
                    if let p = e.vorbereitet {
                        Text(verbatim: "\(p) %").monospacedDigit()
                    } else {
                        Text("In Warteschlange")
                    }
                } icon: {
                    Image(systemName: "hourglass")
                }
            }
            .buttonStyle(RundKnopf())
            .accessibilityLabel(Text("Wird auf dem Server vorbereitet. Antippen zum Abbrechen."))
        case .wartet, .laeuft:
            Button {
                downloads.loeschen(e.fileId)
            } label: {
                Label {
                    Text(verbatim: "\(Int((e.anteil * 100).rounded())) %")
                        .monospacedDigit()
                } icon: {
                    ProgressView(value: e.anteil)
                        .progressViewStyle(.circular)
                        .controlSize(.mini)
                }
            }
            .buttonStyle(RundKnopf())
            .accessibilityLabel(Text("Wird geladen, \(Int((e.anteil * 100).rounded())) Prozent. Antippen zum Abbrechen."))
        case .fehler:
            Button {
                if let d = info?.dateien.first(where: { $0.fileId == e.fileId }) ?? info?.dateien.first {
                    Task { await laden(d) }
                } else {
                    fehler = e.fehler
                }
            } label: {
                Label("Erneut laden", systemImage: "exclamationmark.arrow.circlepath")
            }
            .buttonStyle(RundKnopf())
        }
    }

    private func infoHolen() async {
        do {
            info = try await session.client.downloadInfo(itemId: item.id)
        } catch {
            // 404 (Server ohne Downloads), kein Netz, nicht erlaubt: kein
            // Knopf. Ein Fehler hier wäre nur Lärm auf der Titelseite.
            info = nil
        }
    }

    /// Bietet der Server kleinere Stufen an, erst Qualität und Dringlichkeit
    /// wählen; sonst gleich die Originaldatei.
    private func waehlen(_ datei: DownloadDatei) {
        if info?.vorbereiten == true, (datei.stufen ?? []).count > 1 {
            qualitaetFuer = datei
        } else {
            Task { await laden(datei) }
        }
    }

    private func bestellen(_ datei: DownloadDatei, stufe: DownloadStufe, dringend: Bool) async {
        guard let server = session.aktiverServer, let me = session.me else { return }
        let ok = await downloads.bestellen(item: item, datei: datei, stufe: stufe, dringend: dringend,
                                           client: session.client, serverId: server.id, accountId: me.account.id)
        if !ok, let meldung = downloads.meldung {
            fehler = meldung
            downloads.meldung = nil
        }
    }

    private func laden(_ datei: DownloadDatei) async {
        guard let server = session.aktiverServer, let me = session.me else { return }
        let ok = await downloads.laden(item: item, datei: datei, client: session.client,
                                       serverId: server.id, accountId: me.account.id)
        if !ok, let meldung = downloads.meldung {
            fehler = meldung
            downloads.meldung = nil
        }
    }
}

/// Alle Downloads: was läuft, was fertig ist, wie viel Platz es braucht.
struct DownloadsView: View {
    @Environment(Session.self) private var session
    @State private var abspielen: DownloadEintrag?

    private var downloads: Downloads { Downloads.shared }
    private var eintraege: [DownloadEintrag] {
        downloads.katalog.eintraege.sorted { $0.angelegt > $1.angelegt }
    }

    var body: some View {
        List {
            Section {
                LabeledContent("Belegt", value: Downloads.groesseText(downloads.katalog.belegt))
                if downloads.katalog.nochNoetig > 0 {
                    LabeledContent("Kommt noch dazu", value: Downloads.groesseText(downloads.katalog.nochNoetig))
                }
                if let frei = Downloads.freierPlatz() {
                    LabeledContent("Frei auf diesem Gerät", value: Downloads.groesseText(frei))
                }
            } footer: {
                Text("Geladene Titel spielen auch ohne Netz. Wo du stehen bleibst, geht an den Server, sobald er wieder erreichbar ist.")
            }

            let laufend = eintraege.filter { $0.zustand != .fertig }
            if !laufend.isEmpty {
                Section("Wird geladen") {
                    ForEach(laufend) { e in zeile(e) }
                        .onDelete { stellen in loeschen(stellen, aus: laufend) }
                }
            }
            let fertig = eintraege.filter { $0.zustand == .fertig }
            if !fertig.isEmpty {
                Section("Auf diesem Gerät") {
                    ForEach(fertig) { e in
                        Button { abspielen = e } label: { zeile(e) }
                            .buttonStyle(.plain)
                            .contextMenu {
                                Button("Löschen", systemImage: "trash", role: .destructive) {
                                    downloads.loeschen(e.fileId, client: session.client)
                                }
                            }
                    }
                    .onDelete { stellen in loeschen(stellen, aus: fertig) }
                }
            }
        }
        .overlay {
            if eintraege.isEmpty {
                ContentUnavailableView("Noch nichts geladen", systemImage: "arrow.down.circle",
                    description: Text("Auf der Titelseite eines Films oder einer Folge lädst du ihn für unterwegs."))
            }
        }
        .navigationTitle(String(localized: "Downloads", bundle: .bobcine, locale: .bobcine))
        .onAppear { downloads.vorbereiten() }
        // Vorbereitete Downloads: beim Server nachfragen, solange die Liste offen ist.
        .task {
            while !Task.isCancelled {
                if let server = session.aktiverServer, let me = session.me,
                   !downloads.katalog.offeneAuftraege(serverId: server.id, accountId: me.account.id).isEmpty {
                    await downloads.nachsehen(client: session.client, serverId: server.id, accountId: me.account.id)
                }
                try? await Task.sleep(for: .seconds(5))
            }
        }
        .playerZeigen(item: $abspielen) { e in
            PlayerAuftrag(item: e.item, offlineDatei: e.fileId)
        }
    }

    private func zeile(_ e: DownloadEintrag) -> some View {
        HStack(spacing: 12) {
            Image(systemName: symbol(e))
                .font(.title3)
                .foregroundStyle(e.zustand == .fehler ? Theme.bad : Theme.label2)
                .frame(width: 28)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 4) {
                Text(e.anzeige).font(.body).lineLimit(2)
                Text(unterzeile(e)).font(.caption).foregroundStyle(Theme.label2)
                if e.zustand == .laeuft || e.zustand == .wartet || e.zustand == .vorbereitung {
                    ProgressView(value: e.anteil)
                }
                if e.zustand == .fehler, let f = e.fehler {
                    Text(f).font(.caption).foregroundStyle(Theme.bad)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, 4)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }

    private func symbol(_ e: DownloadEintrag) -> String {
        switch e.zustand {
        case .fertig: "play.circle"
        case .laeuft, .wartet: "arrow.down.circle"
        case .vorbereitung: "hourglass" // sprache: fest
        case .fehler: "exclamationmark.triangle"
        }
    }

    private func unterzeile(_ e: DownloadEintrag) -> String {
        var teile: [String] = []
        if let a = Fassungen.aufloesung(e.hoehe) { teile.append(a) }
        teile.append(Downloads.groesseText(max(e.groesse, e.geladen)))
        if e.zustand == .vorbereitung {
            teile.append(e.vorbereitet.map { String(localized: "Wird vorbereitet", bundle: .bobcine, locale: .bobcine) + " · \($0) %" } // sprache: fest
                ?? String(localized: "In Warteschlange", bundle: .bobcine, locale: .bobcine))
        }
        if e.zustand == .fertig, e.dauer > 0, e.stand > 1 {
            teile.append(String(localized: "noch \(Playback.clock(max(0, e.dauer - e.stand)))", bundle: .bobcine, locale: .bobcine))
        }
        if session.aktiverServer?.id != e.serverId {
            teile.append(String(localized: "von einem anderen Server", bundle: .bobcine, locale: .bobcine))
        }
        return teile.joined(separator: " · ")
    }

    private func loeschen(_ stellen: IndexSet, aus liste: [DownloadEintrag]) {
        for i in stellen where liste.indices.contains(i) {
            downloads.loeschen(liste[i].fileId, client: session.client)
        }
    }
}

/// Qualität und Dringlichkeit: das Original sofort, oder eine kleinere
/// Stufe, die der Server „dringend" (sofort) oder „hat Zeit" (nachts)
/// vorbereitet. Der Server bietet nur Stufen bis zum Original an.
struct QualitaetsWahl: View {
    let datei: DownloadDatei
    let los: (DownloadStufe, Bool) -> Void
    @Environment(\.dismiss) private var schliessen
    @State private var stufeId = ""
    @State private var dringend = true

    private var stufen: [DownloadStufe] { datei.stufen ?? [] }
    private var gewaehlt: DownloadStufe? { stufen.first { $0.id == stufeId } }

    var body: some View {
        NavigationStack {
            Form {
                Section("Qualität") {
                    Picker("Qualität", selection: $stufeId) {
                        ForEach(stufen) { s in
                            VStack(alignment: .leading) {
                                if s.istOriginal { Text("Original") } else { Text(verbatim: s.id) }
                                Text(zusatz(s)).font(.caption).foregroundStyle(.secondary)
                            }
                            .tag(s.id)
                        }
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                }
                if gewaehlt?.istOriginal == false {
                    Section {
                        Picker("Wann?", selection: $dringend) {
                            Text("Dringend").tag(true)
                            Text("Hat Zeit").tag(false)
                        }
                        .pickerStyle(.segmented)
                    } header: {
                        Text("Wann?")
                    } footer: {
                        if dringend {
                            Text("Sofort vorbereiten")
                        } else {
                            Text("Nachts vorbereiten, wenn der Server sonst nichts zu tun hat")
                        }
                    }
                }
            }
            .navigationTitle(Text("Herunterladen"))
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Abbrechen") { schliessen() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Herunterladen") {
                        if let g = gewaehlt { los(g, dringend) }
                    }
                    .disabled(gewaehlt == nil)
                }
            }
            .onAppear {
                if stufeId.isEmpty { stufeId = stufen.first { !$0.istOriginal }?.id ?? stufen.first?.id ?? "" }
            }
        }
        .presentationDetents([.medium, .large])
    }

    private func zusatz(_ s: DownloadStufe) -> String {
        var teile: [String] = []
        if s.istOriginal { teile.append(String(localized: "Originaldatei, sofort", bundle: .bobcine, locale: .bobcine)) }
        if s.erwartet > 0 {
            teile.append(String(localized: "etwa \(Downloads.groesseText(s.erwartet))", bundle: .bobcine, locale: .bobcine))
        }
        return teile.joined(separator: " · ")
    }
}
