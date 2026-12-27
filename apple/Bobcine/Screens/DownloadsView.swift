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

/// Der Knopf auf der Titelseite (`rund`) und neben jeder Folge (`zeile`).
///
/// Er ist immer da: Früher hing das Nachfragen beim Server als `.task` an
/// einem `Group`, der leer war, solange die Antwort fehlte — und an Leerem
/// führt SwiftUI kein `.task` aus. Die Frage lief nie, der Knopf kam nie.
/// Darf das Profil nicht laden, ist er blass, und ein Tipp sagt, warum.
///
/// Neben einer Folge fragt er erst beim Tippen: Sonst ginge beim Öffnen
/// einer Staffel je Folge eine Anfrage hinaus.
struct DownloadKnopf: View {
    enum Form { case rund, zeile }

    @Environment(Session.self) private var session
    let item: Item
    var form: Form = .rund
    /// Schon bekannt, dass dieses Profil nicht laden darf (die Titelseite
    /// fragt einmal für alle Folgen).
    var gesperrt = false
    /// Die Titelseite erfährt, ob dieses Profil laden darf — sie schreibt
    /// den Grund unter die Knöpfe.
    var gesperrtMelden: ((Bool) -> Void)? = nil

    @State private var info: DownloadInfo?
    @State private var fragt = false
    @State private var wahl = false
    @State private var fehler: String?
    /// Die Datei, für die gerade Qualität und Dringlichkeit gewählt werden.
    @State private var qualitaetFuer: DownloadDatei?

    private var downloads: Downloads { Downloads.shared }
    private var eintrag: DownloadEintrag? {
        guard let k = session.downloadKonto else { return nil }
        return downloads.katalog.fuer(itemId: item.id, serverId: k.serverId, accountId: k.accountId)
    }

    /// Warum es nicht geht — nil: es geht, oder es ist noch nicht gefragt.
    private var grund: String? {
        if gesperrt { return Self.nichtErlaubt }
        guard let info else { return nil }
        if !info.erlaubt { return Self.nichtErlaubt }
        guard let erste = info.dateien.first else {
            return String(localized: "Zu diesem Titel gibt es gerade keine Datei zum Laden.", bundle: .bobcine, locale: .bobcine)
        }
        return brauchbar.isEmpty ? Self.spieltNicht(erste.format) : nil
    }

    /// Die Dateien, mit denen dieses Gerät ohne Server etwas anfangen kann.
    private var brauchbar: [DownloadDatei] {
        guard let info else { return [] }
        return info.dateien.filter { !$0.waehlbar(vorbereiten: info.vorbereiten).isEmpty }
    }

    static func spieltNicht(_ format: String) -> String {
        String(localized: "Ohne Server kann dieses Gerät diese Datei (\(format)) nicht abspielen, und der Server kann davon keine passende Fassung vorbereiten.", bundle: .bobcine, locale: .bobcine)
    }

    static var nichtErlaubt: String {
        String(localized: "Herunterladen ist für dein Profil nicht erlaubt. Wer Bobcine verwaltet, kann es freigeben.", bundle: .bobcine, locale: .bobcine)
    }

    var body: some View {
        stand
            .task(id: item.id) {
                // Auf der Titelseite gleich fragen: Ein Nein soll man sehen,
                // bevor man tippt.
                if form == .rund, eintrag == nil { _ = try? await infoHolen() }
            }
            // Solange der Server vorbereitet: ab und zu nachfragen, nur
            // solange die Titelseite offen ist.
            .task(id: eintrag?.zustand == .vorbereitung) { await vorbereitungBegleiten() }
            .sheet(item: $qualitaetFuer) { datei in
                QualitaetsWahl(datei: datei, stufen: datei.waehlbar(vorbereiten: info?.vorbereiten == true)) { stufe, dringend in
                    qualitaetFuer = nil
                    Task { await bestellen(datei, stufe: stufe, dringend: dringend) }
                }
            }
            .confirmationDialog("Welche Fassung laden?", isPresented: $wahl, titleVisibility: .visible) {
                ForEach(brauchbar) { d in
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

    // MARK: Zustände

    @ViewBuilder
    private var stand: some View {
        if let eintrag {
            switch eintrag.zustand {
            case .fertig: fertig(eintrag)
            case .vorbereitung: vorbereitung(eintrag)
            case .wartet, .laeuft: laedt(eintrag)
            case .fehler: gescheitert(eintrag)
            }
        } else {
            laden
        }
    }

    private var laden: some View {
        Button { Task { await tippen() } } label: {
            // „Download", nicht „Laden": Das las sich wie „lädt gerade".
            beschriftung(Text("Download")) {
                if fragt { ProgressView().controlSize(.small) } else { Image(systemName: "arrow.down.to.line") }
            }
        }
        .buttonStyle(.plain)
        .opacity(grund == nil ? 1 : 0.45)
        .disabled(fragt)
        .accessibilityLabel(form == .zeile ? "\(item.title) herunterladen" : "Herunterladen")
        .accessibilityHint(Text(verbatim: grund ?? ""))
    }

    private func fertig(_ e: DownloadEintrag) -> some View {
        Menu {
            Button("Download löschen", systemImage: "trash", role: .destructive) {
                downloads.loeschen(e.fileId, client: session.client)
            }
        } label: {
            beschriftung(Text("Geladen"), an: true) { Image(systemName: "arrow.down.circle.fill") }
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Heruntergeladen. Antippen zum Löschen.")
    }

    private func vorbereitung(_ e: DownloadEintrag) -> some View {
        Button { downloads.loeschen(e.fileId, client: session.client) } label: {
            beschriftung(e.vorbereitet.map { Text(verbatim: "\($0) %") } ?? Text("Wartet")) {
                Image(systemName: "hourglass")
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text("Wird auf dem Server vorbereitet. Antippen zum Abbrechen."))
    }

    private func laedt(_ e: DownloadEintrag) -> some View {
        let prozent = Int((e.anteil * 100).rounded())
        return Button { downloads.loeschen(e.fileId, client: session.client) } label: {
            beschriftung(Text(verbatim: "\(prozent) %")) { Ladering(anteil: e.anteil) }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text("Wird geladen, \(prozent) Prozent. Antippen zum Abbrechen."))
    }

    private func gescheitert(_ e: DownloadEintrag) -> some View {
        Button { Task { await tippen() } } label: {
            beschriftung(Text("Nochmal")) {
                if fragt { ProgressView().controlSize(.small) } else { Image(systemName: "exclamationmark.arrow.circlepath") }
            }
        }
        .buttonStyle(.plain)
        .disabled(fragt)
        .accessibilityLabel("Der Download hat nicht geklappt. Antippen, um es noch einmal zu versuchen.")
    }

    /// Dasselbe Symbol in beiden Formen: im Glaskreis mit Wort darunter,
    /// oder allein neben der Folge.
    @ViewBuilder
    private func beschriftung<Bild: View>(_ text: Text, an: Bool = false,
                                          @ViewBuilder bild: () -> Bild) -> some View {
        switch form {
        case .rund:
            Label { text.monospacedDigit() } icon: { bild() }
                .labelStyle(AktionLabelStyle(an: an))
        case .zeile:
            bild()
                .font(.title3)
                .foregroundStyle(an ? Theme.good : Theme.label2)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
    }

    // MARK: Tun

    /// Ein Tipp: fragen, was es gibt (oder gleich sagen, warum nicht), dann
    /// Fassung und Qualität wählen oder loslegen.
    private func tippen() async {
        if gesperrt { fehler = grund; return }
        fragt = true
        defer { fragt = false }
        do {
            try await infoHolen()
            if let grund { fehler = grund; return }
            if brauchbar.count > 1 { wahl = true } else if let d = brauchbar.first { waehlen(d) }
        } catch {
            if APIClient.istAbbruch(error) { return }
            fehler = BobcineError.fehltAufServer(error)
                ? String(localized: "Dieser Server kennt noch keine Downloads.", bundle: .bobcine, locale: .bobcine)
                : Session.text(error)
        }
    }

    private func vorbereitungBegleiten() async {
        while eintrag?.zustand == .vorbereitung, !Task.isCancelled {
            if let server = session.aktiverServer, let me = session.me {
                await downloads.nachsehen(client: session.client, serverId: server.id, accountId: me.account.id)
            }
            try? await Task.sleep(for: .seconds(5))
        }
    }

    @discardableResult
    private func infoHolen() async throws -> DownloadInfo {
        let neu = try await session.client.downloadInfo(itemId: item.id)
        info = neu
        gesperrtMelden?(!neu.erlaubt)
        return neu
    }

    /// Bietet der Server kleinere Stufen an, erst Qualität und Dringlichkeit
    /// wählen; sonst gleich die Originaldatei.
    private func waehlen(_ datei: DownloadDatei) {
        let stufen = datei.waehlbar(vorbereiten: info?.vorbereiten == true)
        if stufen.count == 1, stufen[0].istOriginal {
            Task { await laden(datei) }
        } else {
            qualitaetFuer = datei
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

/// Wie weit ein Download ist: ein Ring, der sich füllt, mit dem Quadrat zum
/// Abbrechen in der Mitte.
private struct Ladering: View {
    let anteil: Double

    var body: some View {
        ZStack {
            Circle().stroke(.primary.opacity(0.25), lineWidth: 2.5)
            Circle().trim(from: 0, to: max(0.03, anteil))
                .stroke(.primary, style: StrokeStyle(lineWidth: 2.5, lineCap: .round))
                .rotationEffect(.degrees(-90))
            RoundedRectangle(cornerRadius: 1.5).fill(.primary).frame(width: 7, height: 7)
        }
        .frame(width: 22, height: 22)
    }
}

/// „Staffel herunterladen": erst nachsehen, was fehlt und wie gross es ist,
/// dann fragen, dann eine Folge nach der anderen einreihen.
struct StaffelDownloadKnopf: View {
    @Environment(Session.self) private var session
    let folgen: [Item]
    var gesperrt = false
    @State private var fragt = false
    @State private var plan: StaffelDownload?
    @State private var meldung: String?

    /// Alles schon hier oder unterwegs.
    private var alleDa: Bool {
        guard let k = session.downloadKonto, !folgen.isEmpty else { return false }
        return folgen.allSatisfy { f in
            let e = Downloads.shared.katalog.fuer(itemId: f.id, serverId: k.serverId, accountId: k.accountId)
            return e != nil && e?.zustand != .fehler
        }
    }

    var body: some View {
        Button { Task { await nachsehen() } } label: {
            Label {
                Text(alleDa ? "Staffel geladen" : "Staffel herunterladen")
            } icon: {
                if fragt { ProgressView().controlSize(.small) } else {
                    Image(systemName: alleDa ? "arrow.down.circle.fill" : "arrow.down.to.line")
                }
            }
        }
        .buttonStyle(QuietButtonStyle())
        .disabled(fragt || alleDa)
        .opacity(gesperrt ? 0.45 : 1)
        .confirmationDialog("Staffel herunterladen?", isPresented: Binding(
            get: { plan != nil }, set: { if !$0 { plan = nil } }), titleVisibility: .visible, presenting: plan) { p in
            Button("Herunterladen") { Task { await laden(p) } }
            Button("Abbrechen", role: .cancel) {}
        } message: { p in
            Text(verbatim: umfang(p))
        }
        .alert("Download", isPresented: Binding(
            get: { meldung != nil }, set: { if !$0 { meldung = nil } })) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(meldung ?? "")
        }
    }

    private func umfang(_ p: StaffelDownload) -> String {
        let zahl = String(localized: "\(p.folgen.count) Folgen, \(Downloads.groesseText(p.groesse))", bundle: .bobcine, locale: .bobcine)
        guard let frei = Downloads.freierPlatz() else { return zahl }
        return zahl + "\n" + String(localized: "Frei auf diesem Gerät: \(Downloads.groesseText(frei))", bundle: .bobcine, locale: .bobcine)
    }

    private func nachsehen() async {
        if gesperrt { meldung = DownloadKnopf.nichtErlaubt; return }
        guard let k = session.downloadKonto else { return }
        fragt = true
        defer { fragt = false }
        do {
            let p = try await Downloads.shared.staffelVorbereiten(folgen, client: session.client,
                                                                  serverId: k.serverId, accountId: k.accountId)
            if !p.erlaubt {
                meldung = DownloadKnopf.nichtErlaubt
            } else if p.folgen.isEmpty {
                meldung = String(localized: "Zu diesen Folgen gibt es gerade nichts, was dieses Gerät ohne Server abspielen kann.", bundle: .bobcine, locale: .bobcine)
            } else {
                plan = p
            }
        } catch {
            if APIClient.istAbbruch(error) { return }
            meldung = Session.text(error)
        }
    }

    private func laden(_ p: StaffelDownload) async {
        guard let k = session.downloadKonto else { return }
        for f in p.folgen {
            let ok = await Downloads.shared.bestellen(item: f.item, datei: f.datei, stufe: f.stufe, dringend: true,
                                                      client: session.client, serverId: k.serverId, accountId: k.accountId)
            // Kein Platz mehr oder schon von jemand anderem: sagen und aufhören.
            if !ok, let text = Downloads.shared.meldung {
                Downloads.shared.meldung = nil
                meldung = text
                return
            }
        }
    }
}

/// Alle Downloads dieses Profils: was läuft, was fertig ist, wie viel Platz
/// es braucht. Geht auch ohne Server — dann mit den Downloads des Profils,
/// das auf diesem Gerät angemeldet blieb.
struct DownloadsView: View {
    @Environment(Session.self) private var session
    @State private var abspielen: DownloadEintrag?
    @State private var problem: String?

    private var downloads: Downloads { Downloads.shared }
    private var eintraege: [DownloadEintrag] {
        guard let k = session.downloadKonto else { return [] }
        return downloads.katalog.eigene(serverId: k.serverId, accountId: k.accountId)
    }

    var body: some View {
        // Leer gibt es nichts zu listen: nur, wie man etwas lädt.
        Group {
            if eintraege.isEmpty {
                ContentUnavailableView("Noch nichts geladen", systemImage: "arrow.down.circle",
                    description: Text("Auf der Titelseite eines Films oder neben einer Folge tippst du auf „Download“. Danach läuft der Titel auch ohne Netz."))
                    .frame(maxWidth: 440)
            } else {
                liste
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .navigationTitle(String(localized: "Downloads", bundle: .bobcine, locale: .bobcine))
        .grosserTitel()
        // In „Hell“ war die leere Seite weiss, die anderen hellgrau.
        .background(Theme.background)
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
        .problemAlert($problem)
    }

    private var liste: some View {
        List {
            let gescheitert = eintraege.filter { $0.zustand == .fehler }
            if !gescheitert.isEmpty {
                Section("Hat nicht geklappt") {
                    ForEach(gescheitert) { e in zeile(e) }
                        .onDelete { stellen in loeschen(stellen, aus: gescheitert) }
                }
            }
            let laufend = eintraege.filter { $0.zustand != .fertig && $0.zustand != .fehler }
            if !laufend.isEmpty {
                Section("Wird geladen") {
                    ForEach(laufend) { e in zeile(e) }
                        .onDelete { stellen in loeschen(stellen, aus: laufend) }
                }
            }
            let fertig = eintraege.filter { $0.zustand == .fertig }
            if !fertig.isEmpty {
                Section("Auf diesem Gerät") {
                    ForEach(fertig) { e in zeile(e) }
                        .onDelete { stellen in loeschen(stellen, aus: fertig) }
                }
            }
            Section {
                LabeledContent("Belegt", value: Downloads.groesseText(DownloadKatalog(eintraege: eintraege).belegt))
                if DownloadKatalog(eintraege: eintraege).nochNoetig > 0 {
                    LabeledContent("Kommt noch dazu", value: Downloads.groesseText(DownloadKatalog(eintraege: eintraege).nochNoetig))
                }
                if let frei = Downloads.freierPlatz() {
                    LabeledContent("Frei auf diesem Gerät", value: Downloads.groesseText(frei))
                }
            } footer: {
                Text("Geladene Titel spielen auch ohne Netz. Wo du stehen bleibst, geht an den Server, sobald er wieder erreichbar ist.")
            }
        }
    }

    private func zeile(_ e: DownloadEintrag) -> some View {
        DownloadZeile(eintrag: e, unterzeile: unterzeile(e),
                      tippen: { tippen(e) },
                      loeschen: { downloads.loeschen(e.fileId, client: session.client) })
    }

    /// Fertig: abspielen. Gescheitert: noch einmal versuchen.
    private func tippen(_ e: DownloadEintrag) {
        switch e.zustand {
        case .fertig:
            abspielen = e
        case .fehler:
            Task {
                if await !downloads.erneut(e, client: session.client) {
                    problem = downloads.meldung
                    downloads.meldung = nil
                }
            }
        default:
            break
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
        return teile.joined(separator: " · ")
    }

    private func loeschen(_ stellen: IndexSet, aus liste: [DownloadEintrag]) {
        for i in stellen where liste.indices.contains(i) {
            downloads.loeschen(liste[i].fileId, client: session.client)
        }
    }
}

/// Ein Download: Poster, Titel, Grösse oder Stand — ein Tipp spielt ihn ab,
/// rechts lässt er sich löschen oder abbrechen.
private struct DownloadZeile: View {
    @Environment(Session.self) private var session
    let eintrag: DownloadEintrag
    let unterzeile: String
    let tippen: () -> Void
    let loeschen: () -> Void
    @State private var poster: URL?
    @State private var frage = false

    private var fertig: Bool { eintrag.zustand == .fertig }
    private var gescheitert: Bool { eintrag.zustand == .fehler }

    var body: some View {
        HStack(spacing: 4) {
            // Nicht `disabled`, solange er lädt: Das liesse die Zeile blass
            // aussehen, als wäre etwas falsch.
            Button(action: tippen) { inhalt.contentShape(Rectangle()) }
                .buttonStyle(.plain)
                .allowsHitTesting(fertig || gescheitert)
                .accessibilityHint(fertig ? Text("Abspielen") : gescheitert ? Text("Noch einmal versuchen") : Text(verbatim: ""))
            Button { frage = true } label: {
                Image(systemName: fertig ? "trash" : "xmark")
                    .font(.body)
                    .foregroundStyle(Theme.label2)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(fertig || gescheitert ? "\(eintrag.anzeige) löschen" : "\(eintrag.anzeige) abbrechen")
        }
        .padding(.vertical, 4)
        .confirmationDialog(fertig || gescheitert ? "Download löschen?" : "Download abbrechen?", isPresented: $frage,
                            titleVisibility: .visible) {
            Button(fertig || gescheitert ? "Löschen" : "Download abbrechen", role: .destructive, action: loeschen)
            Button("Behalten", role: .cancel) {}
        } message: {
            Text(verbatim: eintrag.anzeige)
        }
        .task(id: eintrag.fileId) {
            // Vom Gerät, wenn es dort liegt — auch ohne Server.
            await Downloads.shared.posterSichern(eintrag, client: session.client)
            let lokal = Downloads.posterDatei(eintrag.fileId)
            if FileManager.default.fileExists(atPath: lokal.path) { poster = lokal; return }
            let item = eintrag.item
            if let pfad = Weiterschauen.serienPoster(item) {
                poster = await session.client.pfadBildURL(pfad, breite: Bildbreite.stufe(180))
            } else {
                poster = await session.client.artworkURL(for: item, breite: Bildbreite.stufe(180))
            }
        }
    }

    private var inhalt: some View {
        HStack(spacing: 14) {
            Artwork(url: poster, title: "", corner: 6)
                .frame(width: 48, height: 72)
                .overlay {
                    if fertig || gescheitert {
                        Image(systemName: fertig ? "play.fill" : "arrow.clockwise").font(.footnote.weight(.semibold))
                            .foregroundStyle(.white)
                            .frame(width: 28, height: 28)
                            .background(Circle().fill(.black.opacity(0.55)))
                    }
                }
            VStack(alignment: .leading, spacing: 4) {
                if let serie = eintrag.item.seriesTitle, eintrag.item.kind == "episode" {
                    Text(verbatim: serie).font(.callout.weight(.medium)).lineLimit(1)
                    Text(verbatim: eintrag.anzeige).font(.subheadline).foregroundStyle(Theme.label2).lineLimit(1)
                } else {
                    Text(verbatim: eintrag.anzeige).font(.callout.weight(.medium)).lineLimit(2)
                }
                Text(verbatim: unterzeile).font(.caption).foregroundStyle(Theme.label2)
                if !fertig, eintrag.zustand != .fehler {
                    ProgressView(value: eintrag.anteil)
                }
                if eintrag.zustand == .fehler, let f = eintrag.fehler {
                    Text(verbatim: f).font(.caption).foregroundStyle(Theme.bad)
                }
            }
            Spacer(minLength: 0)
        }
        .accessibilityElement(children: .combine)
    }
}

/// Qualität und Dringlichkeit: das Original sofort, oder eine kleinere
/// Stufe, die der Server „dringend" (sofort) oder „hat Zeit" (nachts)
/// vorbereitet. Der Server bietet nur Stufen bis zum Original an.
struct QualitaetsWahl: View {
    let datei: DownloadDatei
    let stufen: [DownloadStufe]
    let los: (DownloadStufe, Bool) -> Void
    @Environment(\.dismiss) private var schliessen
    @State private var stufeId = ""
    @State private var dringend = true

    private var gewaehlt: DownloadStufe? { stufen.first { $0.id == stufeId } }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker("Qualität", selection: $stufeId) {
                        ForEach(stufen) { s in
                            VStack(alignment: .leading) {
                                if s.istOriginal || s.istUmgepackt { Text("Original") } else { Text(verbatim: s.id) }
                                Text(zusatz(s)).font(.caption).foregroundStyle(.secondary)
                            }
                            .tag(s.id)
                        }
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                } header: {
                    Text("Qualität")
                } footer: {
                    if gewaehlt?.istUmgepackt == true {
                        Text("Der Server bereitet die Datei zuerst für dieses Gerät vor. Die Auflösung bleibt, wie sie ist.")
                    } else if !datei.originalSpielbar {
                        Text("Die Originaldatei (\(datei.format)) spielt dieses Gerät nicht ohne Server. Darum wandelt der Server sie vorher um.")
                    }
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
            .formStyle(.grouped)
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
