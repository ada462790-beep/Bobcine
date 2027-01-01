// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit
#if os(macOS)
import AppKit
import UniformTypeIdentifiers
#endif

// Was die Verwaltung am Mac mit dieser Runde dazubekommt, damit sie dem
// Browser nicht mehr hinterherhinkt (app.js: viewAdminUmwandlung,
// bildschirmzeit.js, bearbeiten.js, sammlungen.js, untertitel.js):
//
//   - Umwandeln: Hardware-Beschleunigung und was im Hintergrund vorbereitet
//     wird (nur der Besitzer);
//   - Bildschirmzeit eines Kinderprofils: Regel, „heute einmalig mehr";
//   - Metadaten eines Titels von Hand bearbeiten, Poster und Hintergrund;
//   - eigene Sammlungen anlegen, füllen, ordnen und entfernen;
//   - OpenSubtitles einrichten (ändern nur der Besitzer).
//
// Nur auf dem Mac — die Verwaltung gehört an den Schreibtisch. Auch hier
// gilt: Bobcine zeigt nicht, wer was schaut. Die Bildschirmzeit kommt vom
// Server ungefähr (Viertelstunden) und mit Verzögerung.

#if os(macOS)

/// Zwei Zeilen in einer Formularzeile: der Name und darunter klein, was
/// es damit auf sich hat.
private struct ZweiZeilen: View {
    let titel: Text
    let unter: String

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            titel
            if !unter.isEmpty {
                Text(unter).font(.caption).foregroundStyle(Theme.label2)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

/// Ein Bild von der Platte wählen: die Daten und ihre Art (image/jpeg …).
@MainActor
enum BildWahl {
    static func waehlen() -> (daten: Data, typ: String)? {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [.jpeg, .png, .webP]
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        guard panel.runModal() == .OK, let url = panel.url,
              let daten = try? Data(contentsOf: url) else { return nil }
        let art = UTType(filenameExtension: url.pathExtension)
        let typ = art?.preferredMIMEType ?? "image/jpeg"
        return (daten, typ)
    }
}

// MARK: - Umwandeln

/// Hardware-Beschleunigung und Vorbereitung (app.js: viewAdminUmwandlung).
/// Nur der Besitzer — der Server nimmt es von Mitverwaltern nicht an.
struct UmwandlungView: View {
    @Environment(Session.self) private var session
    @State private var stand: UmwandlungStand?
    @State private var loading = true
    @State private var error: String?
    @State private var meldung: String?
    @State private var arbeitet = false

    // Das Formular.
    @State private var hardware = "auto"
    @State private var trickplay = true
    @State private var untertitel = true
    @State private var vorspann = false
    @State private var vorspannNachts = true
    @State private var vob = false
    @State private var vobOriginal = true

    var body: some View {
        Form {
            if let meldung {
                Section { Label(meldung, systemImage: "info.circle") }
            }
            if let d = stand {
                Section {
                    Picker("Hardware-Beschleunigung", selection: $hardware) {
                        ForEach(UmwandlungStand.verfahren, id: \.self) { v in
                            Text(verbatim: verfahrenName(v, d)).tag(v)
                        }
                    }
                    .disabled(d.hardwareAusUmgebung == true)
                    HStack(alignment: .top, spacing: 12) {
                        Text(hardwareStand(d))
                            .font(.caption).foregroundStyle(Theme.label2)
                            .fixedSize(horizontal: false, vertical: true)
                        Spacer()
                        Button("Neu prüfen") { Task { await pruefen() } }
                            .controlSize(.small)
                            .disabled(arbeitet || d.hardware.pruefungLaeuft == true)
                    }
                } footer: {
                    if d.hardwareAusUmgebung == true {
                        Text("Das Verfahren ist in der Umgebung (BOBCINE_HARDWARE) festgelegt und lässt sich nur dort ändern.")
                    }
                }

                Section {
                    let vorrat = d.vorrat
                    let erkennung = d.vorspannErkennung
                    Toggle(isOn: $trickplay) {
                        ZweiZeilen(titel: Text("Vorschaubilder beim Spulen"),
                                   unter: String(localized: "Für \(vorrat?.trickplay ?? 0) Dateien vorbereitet.", bundle: .bobcine, locale: .bobcine))
                    }
                    Toggle(isOn: $untertitel) {
                        ZweiZeilen(titel: Text("Untertitel vorbereiten"),
                                   unter: String(localized: "\(vorrat?.untertitel ?? 0) Untertitelspuren liegen bereit.", bundle: .bobcine, locale: .bobcine))
                    }
                    Toggle(isOn: $vorspann) {
                        ZweiZeilen(titel: Text("Vorspann und Abspann erkennen"),
                                   unter: String(localized: "\(erkennung?.untersucht ?? 0) Folgen untersucht.", bundle: .bobcine, locale: .bobcine)
                                    + " " + String(localized: "Vorspann in \(erkennung?.mitVorspann ?? 0) erkannt.", bundle: .bobcine, locale: .bobcine))
                    }
                    Toggle(isOn: $vorspannNachts) {
                        ZweiZeilen(titel: Text("Nur nachts (1–7 Uhr)"),
                                   unter: String(localized: "Die Erkennung liest jede Folge an. Sie wartet ausserdem, solange etwas abgespielt wird.", bundle: .bobcine, locale: .bobcine))
                    }
                    .disabled(!vorspann)
                }

                if let liste = d.vorspannErkennung?.nichtLesbar, !liste.isEmpty {
                    Section {
                        ForEach(liste) { z in
                            HStack(alignment: .top, spacing: 12) {
                                VStack(alignment: .leading, spacing: 3) {
                                    Text(verbatim: "\(z.serie ?? "") · S\(zweistellig(z.staffel ?? 0))E\(zweistellig(z.folge ?? 0))")  // sprache: fest (Serie und Folgennummer)
                                    Text(verbatim: z.pfad ?? "")
                                        .font(.caption).foregroundStyle(Theme.label2)
                                        .textSelection(.enabled)
                                    Text(verbatim: grundText(z))
                                        .font(.caption).foregroundStyle(.red)
                                    Text(versucheText(z))
                                        .font(.caption).foregroundStyle(Theme.label2)
                                }
                                .fixedSize(horizontal: false, vertical: true)
                                Spacer()
                                Button("Erneut versuchen") { Task { await neuVersuchen(z.fileId) } }
                                    .controlSize(.small)
                                    .disabled(arbeitet)
                            }
                        }
                    } header: {
                        Text("Nicht lesbar für die Erkennung")
                    } footer: { Group {
                        Text("Nach \(d.vorspannErkennung?.hoechstVersuche ?? 3) Fehlschlägen versucht Bobcine es nicht mehr jede Nacht. Erneut versucht wird beim nächsten Durchgang der Erkennung.")
                    }.fussnote() }
                }

                Section {
                    Toggle(isOn: $vob) {
                        ZweiZeilen(titel: Text("VOB-Dateien automatisch in MKV umpacken"),
                                   unter: String(localized: "Nach jedem Einlesen werden einzelne VOB-Dateien mit einem ganzen Film ohne Neurechnen zu MKV – eine nach der anderen, mit niedriger Priorität. DVD-Ordner (VIDEO_TS) bleiben, wie sie sind.", bundle: .bobcine, locale: .bobcine))
                    }
                    Toggle(isOn: $vobOriginal) {
                        ZweiZeilen(titel: Text("Original aufbewahren"),
                                   unter: String(localized: "Das Original kommt in den versteckten Ordner „.lumen-original“ neben der Datei. Aus: Es wird gelöscht, sobald die MKV geprüft ist.", bundle: .bobcine, locale: .bobcine))
                    }
                    .disabled(!vob)
                }

                Section {
                    HStack {
                        Spacer()
                        Button(arbeitet ? "Speichert …" : "Speichern") { Task { await speichern() } }
                            .buttonStyle(.borderedProminent)
                            .keyboardShortcut(.defaultAction)
                            .disabled(arbeitet)
                    }
                } footer: {
                    Text(fussText(d))
                }
            }
        }
        .formStyle(.grouped)
        .overlay {
            if stand == nil { Loading(loading: loading, error: error, retry: load) }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Umwandeln", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
    }

    private func verfahrenName(_ v: String, _ d: UmwandlungStand) -> String {
        let name = UmwandlungStand.name(v)
        if v != "auto", v != "aus", !(d.hardware.verfuegbar ?? []).contains(v) {
            return name + " " + String(localized: "– nicht gefunden", bundle: .bobcine, locale: .bobcine)
        }
        return name
    }

    /// „Umgewandelt wird mit Intel Quick Sync. Gefunden: …" — wie im Browser.
    private func hardwareStand(_ d: UmwandlungStand) -> String {
        let hw = d.hardware
        var teile: [String] = []
        if hw.pruefungLaeuft == true {
            teile.append(String(localized: "Die Hardware wird gerade geprüft.", bundle: .bobcine, locale: .bobcine))
        } else if let aktiv = hw.aktiv, !aktiv.isEmpty {
            teile.append(String(localized: "Umgewandelt wird mit", bundle: .bobcine, locale: .bobcine) + " " + UmwandlungStand.name(aktiv) + ".")
        } else {
            teile.append(String(localized: "Umgewandelt wird in Software.", bundle: .bobcine, locale: .bobcine))
        }
        let gefunden = hw.verfuegbar ?? []
        if gefunden.isEmpty {
            teile.append(String(localized: "Keine Hardware-Beschleunigung gefunden.", bundle: .bobcine, locale: .bobcine))
        } else {
            teile.append(String(localized: "Gefunden:", bundle: .bobcine, locale: .bobcine) + " "
                         + gefunden.map(UmwandlungStand.name).joined(separator: ", ") + ".")
        }
        if let ruht = hw.ruht, !ruht.isEmpty {
            teile.append(String(localized: "Ruht nach Fehlern:", bundle: .bobcine, locale: .bobcine) + " "
                         + ruht.map(UmwandlungStand.name).joined(separator: ", ") + ".")
        }
        return teile.joined(separator: " ")
    }

    private func fussText(_ d: UmwandlungStand) -> String {
        var teile: [String] = []
        switch d.tonemapping {
        case "zscale": teile.append(String(localized: "HDR wird sauber auf SDR umgerechnet (zscale).", bundle: .bobcine, locale: .bobcine))
        case "colorspace": teile.append(String(localized: "HDR wird vereinfacht umgerechnet (colorspace) – zscale fehlt in diesem FFmpeg.", bundle: .bobcine, locale: .bobcine))
        case "keins": teile.append(String(localized: "Dieses FFmpeg kann HDR nicht umrechnen.", bundle: .bobcine, locale: .bobcine))
        default: break
        }
        let n: Int = d.maxUmwandlungen ?? 2
        teile.append(String(localized: "Höchstens \(n) Umwandlungen laufen gleichzeitig.", bundle: .bobcine, locale: .bobcine))
        teile.append(String(localized: "Vorbereitet wird mit niedrigster Priorität und nur, wenn gerade nichts umgewandelt wird.", bundle: .bobcine, locale: .bobcine))
        return teile.joined(separator: " ")
    }

    private func uebernehmen(_ d: UmwandlungStand) {
        stand = d
        hardware = d.hardware.wahl
        trickplay = d.trickplay ?? true
        untertitel = d.untertitelVorbereiten ?? true
        vorspann = d.vorspannErkennung?.an ?? false
        vorspannNachts = d.vorspannErkennung?.nurNachts ?? true
        vob = d.vobAutoUmpacken ?? false
        vobOriginal = d.vobOriginalBehalten ?? true
    }

    private func load() async {
        error = nil
        do {
            uebernehmen(try await session.verwaltet { try await session.client.adminUmwandlung() })
        } catch {
            if APIClient.istAbbruch(error) { return }
            if stand == nil { self.error = Session.text(error) } else { meldung = Session.text(error) }
        }
        loading = false
    }

    private func speichern() async {
        arbeitet = true
        defer { arbeitet = false }
        var e = UmwandlungAenderung(trickplay: trickplay, untertitelVorbereiten: untertitel,
                                    vorspannErkennen: vorspann, vorspannNurNachts: vorspannNachts,
                                    vobAutoUmpacken: vob, vobOriginalBehalten: vobOriginal)
        if stand?.hardwareAusUmgebung != true { e.hardware = hardware }
        let aenderung = e
        do {
            uebernehmen(try await session.verwaltet { try await session.client.adminUmwandlungSetzen(aenderung) })
            meldung = String(localized: "Gespeichert", bundle: .bobcine, locale: .bobcine)
        } catch {
            meldung = Session.text(error)
        }
    }

    private func zweistellig(_ n: Int) -> String { n < 10 ? "0\(n)" : "\(n)" }

    /// Was FFmpeg sagte — oder dass es zu lange dauerte.
    private func grundText(_ z: UmwandlungStand.NichtLesbar) -> String {
        switch z.grund ?? "" {
        case "": String(localized: "Unbekannter Fehler", bundle: .bobcine, locale: .bobcine)
        case "timeout": String(localized: "FFmpeg brauchte zu lange.", bundle: .bobcine, locale: .bobcine)
        default: z.grund ?? ""
        }
    }

    private func versucheText(_ z: UmwandlungStand.NichtLesbar) -> String {
        let n = z.versuche ?? 0
        if z.aufgegeben == true {
            return String(localized: "\(n) Versuche – wird erst wieder versucht, wenn sich die Datei ändert.", bundle: .bobcine, locale: .bobcine)
        }
        return String(localized: "\(n) Versuche – ein weiterer folgt.", bundle: .bobcine, locale: .bobcine)
    }

    /// „Erneut versuchen": beim nächsten Durchgang der Erkennung.
    private func neuVersuchen(_ fileId: String) async {
        arbeitet = true
        defer { arbeitet = false }
        do {
            try await session.verwaltet { try await session.client.adminVorspannNeu(fileId: fileId) }
            meldung = String(localized: "Wird beim nächsten Durchgang erneut versucht", bundle: .bobcine, locale: .bobcine)
            uebernehmen(try await session.verwaltet { try await session.client.adminUmwandlung() })
        } catch {
            meldung = Session.text(error)
        }
    }

    /// Die Hardware noch einmal ausprobieren; der Server prüft im
    /// Hintergrund, die Seite fragt ein paar Mal nach.
    private func pruefen() async {
        arbeitet = true
        defer { arbeitet = false }
        do {
            try await session.verwaltet { try await session.client.adminUmwandlungPruefen() }
            for _ in 0..<10 {
                try? await Task.sleep(for: .seconds(2))
                let d = try await session.verwaltet { try await session.client.adminUmwandlung() }
                stand = d
                if d.hardware.pruefungLaeuft != true { break }
            }
        } catch {
            meldung = Session.text(error)
        }
    }
}

// MARK: - OpenSubtitles

/// Damit alle im Haushalt Untertitel suchen können (untertitel.js:
/// untertitelVerwaltung). Lesen darf jede Verwaltung, ändern nur der
/// Besitzer; Schlüssel und Passwort kommen nie zurück.
struct UntertitelEinstellungenView: View {
    @Environment(Session.self) private var session
    @State private var stand: UntertitelEinstellungen?
    @State private var loading = true
    @State private var error: String?
    @State private var meldung: String?
    @State private var arbeitet = false

    @State private var apiKey = ""
    @State private var benutzer = ""
    @State private var passwort = ""
    @State private var auto = false
    @State private var sprachen = "de"
    @State private var tageslimit = 10

    private var darfAendern: Bool { stand?.darfAendern != false }

    var body: some View {
        Form {
            if let st = stand {
                Group {
                Section {
                    TextField("API-Schlüssel", text: $apiKey,
                              prompt: Text(st.configured ? "•••••••• — hinterlegt" : "Schlüssel einfügen"))
                        .font(.system(.body, design: .monospaced))
                    TextField("Benutzerkonto (optional)", text: $benutzer)
                    SecureField("Passwort", text: $passwort,
                                prompt: Text(st.passwort == true ? "•••••••• — hinterlegt" : ""))
                } header: {
                    Text("Zugang")
                } footer: { Group {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Kostenlos auf opensubtitles.com unter „API Consumers“ anlegen. Der Schlüssel verlässt den Server nie.")
                        Link("opensubtitles.com", destination: URL(string: "https://www.opensubtitles.com/consumers")!)
                        Text("Ohne Konto erlaubt OpenSubtitles nur wenige Downloads am Tag, mit kostenlosem Konto etwa 20.")
                    }
                }.fussnote() }
                Section {
                    Toggle("Einschalten", isOn: $auto)
                    TextField("Sprachen", text: $sprachen,
                              prompt: Text(verbatim: "de, en"))  // sprache: fest
                    Stepper(value: $tageslimit, in: 0...1000, step: 5) {
                        LabeledContent("Höchstens pro Tag", value: "\(tageslimit)")
                    }
                } header: {
                    Text("Fehlende Untertitel von selbst holen")
                } footer: { Group {
                    Text("Läuft im Hintergrund, nie während etwas umgewandelt wird, und nimmt nur, was sicher passt. Heute automatisch geholt: \(st.heuteGeholt ?? 0).")
                }.fussnote() }
                }
                // Mitverwalter sehen die Einstellungen nur.
                .disabled(!darfAendern)
                if let meldung {
                    Section { Label(meldung, systemImage: "info.circle") }
                }
                Section {
                    if darfAendern {
                        HStack {
                            Spacer()
                            Button(arbeitet ? "Prüft …" : "Speichern und prüfen") { Task { await speichern() } }
                                .buttonStyle(.borderedProminent)
                                .keyboardShortcut(.defaultAction)
                                .disabled(arbeitet)
                        }
                    } else {
                        Text("Diese Einstellungen ändert nur der Besitzer des Servers.")
                            .foregroundStyle(Theme.label2)
                    }
                } footer: { Group {
                    Text("Damit alle im Haushalt im Player und auf der Titelseite Untertitel suchen können. Gilt für alle Profile — niemand braucht ein eigenes Konto.")
                }.fussnote() }
            }
        }
        .formStyle(.grouped)
        .overlay {
            if stand == nil { Loading(loading: loading, error: error, retry: load) }
        }
        .seitenGrund()
        .navigationTitle(String(localized: "Untertitel von OpenSubtitles", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
    }

    private func uebernehmen(_ st: UntertitelEinstellungen) {
        stand = st
        benutzer = st.benutzer ?? ""
        auto = st.auto
        sprachen = (st.sprachen ?? []).joined(separator: ", ")
        tageslimit = st.tageslimit
        apiKey = ""
        passwort = ""
    }

    private func load() async {
        error = nil
        do {
            uebernehmen(try await session.verwaltet { try await session.client.adminUntertitel() })
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
    }

    private func speichern() async {
        let liste = sprachen
            .split(whereSeparator: { $0 == "," || $0 == " " })
            .map { $0.trimmingCharacters(in: .whitespaces).lowercased() }
            .filter { !$0.isEmpty }
        let muster = "^[a-z]{2,3}(-[a-z]{2})?$"  // sprache: fest (Muster)
        if liste.contains(where: { $0.range(of: muster, options: .regularExpression) == nil }) {
            meldung = String(localized: "Sprachen bitte als Kürzel, z. B. de, en, fr.", bundle: .bobcine, locale: .bobcine)
            return
        }
        arbeitet = true
        defer { arbeitet = false }
        let key = apiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        let pw = passwort
        let nutzer = benutzer.trimmingCharacters(in: .whitespacesAndNewlines)
        let an = auto, limit = tageslimit
        let pruefen = !key.isEmpty || stand?.configured == true
        do {
            let st = try await session.verwaltet {
                try await session.client.adminUntertitelSetzen(
                    apiKey: key.isEmpty ? nil : key, benutzer: nutzer,
                    passwort: pw.isEmpty ? nil : pw, auto: an, sprachen: liste,
                    tageslimit: limit, pruefen: pruefen)
            }
            uebernehmen(st)
            if st.geprueft == true {
                let rest: Int = st.rest ?? -1
                meldung = rest >= 0
                    ? String(localized: "Gespeichert. OpenSubtitles antwortet — heute noch \(rest) Downloads.", bundle: .bobcine, locale: .bobcine)
                    : String(localized: "Gespeichert. OpenSubtitles antwortet.", bundle: .bobcine, locale: .bobcine)
            } else {
                meldung = String(localized: "Gespeichert.", bundle: .bobcine, locale: .bobcine)
            }
        } catch {
            meldung = Session.text(error)
        }
    }
}

// MARK: - Bildschirmzeit

/// Die Bildschirmzeit eines Kinderprofils (bildschirmzeit.js: bzBearbeiten):
/// ein Zeitfenster und eine Tagesgrenze, getrennt für Schultage und
/// Wochenende, dazu „heute einmalig mehr". Die Minuten sieht die
/// Verwaltung nur ungefähr und mit Verzögerung.
struct BildschirmzeitBearbeitenView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let konto: KontoEintrag
    let fertig: @MainActor () async -> Void

    @State private var stand: BildschirmzeitVerwaltung
    @State private var regel: BildschirmzeitRegel
    @State private var meldung: String?
    @State private var fehler: String?
    @State private var arbeitet = false

    init(konto: KontoEintrag, stand: BildschirmzeitVerwaltung, fertig: @escaping @MainActor () async -> Void) {
        self.konto = konto
        self.fertig = fertig
        _stand = State(initialValue: stand)
        _regel = State(initialValue: stand.regel)
    }

    var body: some View {
        Form {
            Section {
                Toggle("Bildschirmzeit einschalten", isOn: $regel.aktiv)
            } footer: { Group {
                Text("Gezählt wird nur, solange ein Video läuft. Zwei Geräte gleichzeitig zählen einmal. Es gilt die Uhr des Servers; um Mitternacht beginnt ein neuer Tag — ausser mitten in einem Zeitfenster über Mitternacht, das zählt bis zu seinem Ende zum Vortag. Die Verwaltung sieht die Minuten nur ungefähr, in Viertelstunden, und erst eine Weile später. Mit einer Tagesgrenze gibt es keine Downloads.")
            }.fussnote() }
            tagesart(String(localized: "Schultage (Montag bis Freitag)", bundle: .bobcine, locale: .bobcine), $regel.schultage)
            tagesart(String(localized: "Wochenende (Samstag und Sonntag)", bundle: .bobcine, locale: .bobcine), $regel.wochenende)
            Section {
                Text(standZeile).foregroundStyle(Theme.label2)
                if stand.mehrMoeglich {
                    HStack(spacing: 8) {
                        Text("Heute einmalig mehr:").font(.caption).foregroundStyle(Theme.label2)
                        ForEach([15, 30, 60], id: \.self) { n in
                            Button(String(localized: "+\(n) Min.", bundle: .bobcine, locale: .bobcine)) {
                                Task { await mehr(n) }
                            }
                        }
                        if stand.geschenkt > 0 || !(stand.verlaengertBis ?? "").isEmpty {
                            Button("Rückgängig") { Task { await zurueck() } }
                        }
                    }
                    .controlSize(.small)
                    .disabled(arbeitet)
                }
                if let meldung {
                    Label(meldung, systemImage: "checkmark.circle").foregroundStyle(Theme.good)
                }
                if let fehler {
                    Text(fehler).foregroundStyle(Theme.bad)
                }
            } footer: {
                Text("Liegt „Bis“ vor „Ab“, geht die Zeit über Mitternacht.")
            }
            Section {
                HStack {
                    Spacer()
                    Button(arbeitet ? "Speichert …" : "Speichern") { Task { await speichern() } }
                        .buttonStyle(.borderedProminent)
                        .keyboardShortcut(.defaultAction)
                        .disabled(arbeitet)
                }
            }
        }
        .formStyle(.grouped)
        .seitenGrund()
        .navigationTitle(String(localized: "Bildschirmzeit für \(konto.name)", bundle: .bobcine, locale: .bobcine))
    }

    /// Der Stand — und solange der Haken noch nicht gespeichert ist, was
    /// beim Speichern geschieht.
    private var standZeile: String {
        if regel.aktiv != stand.regel.aktiv {
            return regel.aktiv
                ? String(localized: "Eingeschaltet — gilt, sobald du speicherst.", bundle: .bobcine, locale: .bobcine)
                : String(localized: "Ausgeschaltet, sobald du speicherst.", bundle: .bobcine, locale: .bobcine)
        }
        return stand.standText
    }

    @ViewBuilder
    private func tagesart(_ titel: String, _ r: Binding<Tagesregel>) -> some View {
        Section {
            Toggle("Den ganzen Tag", isOn: Binding(
                get: { r.wrappedValue.ganzerTag },
                set: { ganz in
                    if ganz {
                        r.wrappedValue.von = ""
                        r.wrappedValue.bis = ""
                    } else {
                        r.wrappedValue.von = "07:00"
                        r.wrappedValue.bis = "19:30"
                    }
                }))
            if !r.wrappedValue.ganzerTag {
                DatePicker("Ab", selection: Uhrzeit.bindung(r.von), displayedComponents: .hourAndMinute)
                // Ein Zeitfeld kennt kein „24:00": bis Mitternacht steht als
                // 00:00 da und geht als 24:00 zurück.
                DatePicker("Bis", selection: Uhrzeit.bindung(Binding(
                    get: { r.wrappedValue.bis == "24:00" ? "00:00" : r.wrappedValue.bis },
                    set: { r.wrappedValue.bis = $0 == "00:00" ? "24:00" : $0 })),
                           displayedComponents: .hourAndMinute)
            }
            Stepper(value: r.minuten, in: 0...1440, step: 15) {
                LabeledContent("Höchstens Minuten am Tag", value: "\(r.wrappedValue.minuten)")
            }
        } header: {
            Text(verbatim: titel)
        } footer: {
            Text("0 heisst: ohne Tagesgrenze.")
        }
    }

    private func speichern() async {
        arbeitet = true
        defer { arbeitet = false }
        fehler = nil
        let id = konto.id, r = regel
        do {
            stand = try await session.verwaltet { try await session.client.adminBildschirmzeit(id, regel: r) }
            regel = stand.regel
            await fertig()
            dismiss()
        } catch {
            fehler = Session.text(error)
        }
    }

    private func mehr(_ n: Int) async {
        arbeitet = true
        defer { arbeitet = false }
        fehler = nil
        let id = konto.id
        do {
            stand = try await session.verwaltet { try await session.client.adminBildschirmzeitGeschenk(id, minuten: n) }
            // Mit Tagesgrenze zählen die Minuten; ohne sagt das Fensterende,
            // wie lange es heute geht.
            if let bis = stand.verlaengertBis, !bis.isEmpty, stand.budgetMinuten == 0 {
                meldung = String(localized: "\(konto.name) darf heute bis \(bis) schauen.", bundle: .bobcine, locale: .bobcine)
            } else {
                meldung = String(localized: "\(konto.name) hat heute \(n) Minuten mehr.", bundle: .bobcine, locale: .bobcine)
            }
            await fertig()
        } catch {
            fehler = Session.text(error)
        }
    }

    private func zurueck() async {
        arbeitet = true
        defer { arbeitet = false }
        fehler = nil
        let id = konto.id
        do {
            stand = try await session.verwaltet { try await session.client.adminBildschirmzeitGeschenkZurueck(id) }
            meldung = String(localized: "Zurückgenommen – heute gilt wieder die Regel.", bundle: .bobcine, locale: .bobcine)
            await fertig()
        } catch {
            fehler = Session.text(error)
        }
    }
}

// MARK: - Metadaten von Hand

/// Titel, Beschreibung, Genres, Besetzung, Bilder — von Hand (bearbeiten.js).
/// Jedes geänderte Feld wird gesperrt: „Metadaten neu laden" und NFO-Dateien
/// lassen es danach in Ruhe. Geschickt wird nur, was sich geändert hat.
struct MetadatenBearbeitenView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let itemId: String
    let fertig: @MainActor () async -> Void

    @State private var stand: Bearbeitung?
    @State private var loading = true
    @State private var error: String?
    @State private var meldung: String?
    @State private var arbeitet = false

    // Das Formular, als Text — so lässt sich ein Feld auch leeren.
    @State private var titel = ""
    @State private var originaltitel = ""
    @State private var sortiertitel = ""
    @State private var jahr = ""
    @State private var beschreibung = ""
    @State private var genres = ""
    @State private var freigabe = ""
    @State private var erschienen = ""
    @State private var staffel = ""
    @State private var folge = ""
    @State private var besetzung = ""
    @State private var bildAdresse = ""

    var body: some View {
        NavigationStack {
            Form {
                if let b = stand {
                    felder(b)
                    bilder(b)
                    if let meldung {
                        Section { Label(meldung, systemImage: "info.circle") }
                    }
                }
            }
            .formStyle(.grouped)
            .overlay {
                if stand == nil { Loading(loading: loading, error: error, retry: load) }
            }
            .seitenGrund()
            .navigationTitle(String(localized: "Bearbeiten", bundle: .bobcine, locale: .bobcine))
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Abbrechen") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(arbeitet ? "Speichert …" : "Speichern") { Task { await speichern() } }
                        .disabled(arbeitet || stand == nil)
                }
            }
            .task { await load() }
        }
        .frame(minWidth: 560, minHeight: 620)
    }

    @ViewBuilder
    private func felder(_ b: Bearbeitung) -> some View {
        Section {
            if b.hat(Bearbeitung.Feld.titel) {
                feld(b, Bearbeitung.Feld.titel) { TextField("Titel", text: $titel) }
            }
            if b.hat(Bearbeitung.Feld.originaltitel) {
                feld(b, Bearbeitung.Feld.originaltitel) { TextField("Originaltitel", text: $originaltitel) }
            }
            if b.hat(Bearbeitung.Feld.sortiertitel) {
                feld(b, Bearbeitung.Feld.sortiertitel) {
                    TextField("Sortieren als", text: $sortiertitel, prompt: Text(verbatim: titel))
                }
            }
            if b.hat(Bearbeitung.Feld.jahr) {
                feld(b, Bearbeitung.Feld.jahr) { TextField("Jahr", text: $jahr) }
            }
            if b.hat(Bearbeitung.Feld.staffel) {
                feld(b, Bearbeitung.Feld.staffel) { TextField("Staffel", text: $staffel) }
            }
            if b.hat(Bearbeitung.Feld.folge) {
                feld(b, Bearbeitung.Feld.folge) { TextField("Folge", text: $folge) }
            }
            if b.hat(Bearbeitung.Feld.erschienen) {
                feld(b, Bearbeitung.Feld.erschienen) {
                    TextField("Erschienen", text: $erschienen, prompt: Text(verbatim: "JJJJ-MM-TT"))
                }
            }
            if b.hat(Bearbeitung.Feld.freigabe) {
                feld(b, Bearbeitung.Feld.freigabe) {
                    TextField("Altersfreigabe", text: $freigabe,
                              prompt: Text(verbatim: "FSK 12"))  // sprache: fest
                }
            }
            if b.hat(Bearbeitung.Feld.genres) {
                feld(b, Bearbeitung.Feld.genres) {
                    TextField("Genres", text: $genres, prompt: Text("durch Komma getrennt"))
                }
                let vorschlaege = (b.genreVorschlaege ?? []).filter { !genreListe.contains($0) }.prefix(12)
                if !vorschlaege.isEmpty {
                    HStack(spacing: 6) {
                        ForEach(Array(vorschlaege), id: \.self) { g in
                            Button(g) { genres = (genreListe + [g]).joined(separator: ", ") }
                                .controlSize(.small)
                        }
                    }
                }
            }
        } footer: {
            Text("Was du hier änderst, bleibt: „Metadaten neu laden“ und NFO-Dateien überschreiben es nicht mehr.")
        }
        if b.hat(Bearbeitung.Feld.beschreibung) {
            Section {
                TextEditor(text: $beschreibung)
                    .frame(minHeight: 110)
                sperre(b, Bearbeitung.Feld.beschreibung)
            } header: {
                Text("Beschreibung")
            }
        }
        if b.hat(Bearbeitung.Feld.besetzung) {
            Section {
                TextEditor(text: $besetzung)
                    .font(.system(.body, design: .monospaced))
                    .frame(minHeight: 110)
                sperre(b, Bearbeitung.Feld.besetzung)
            } header: {
                Text("Besetzung")
            } footer: {
                Text("Eine Person je Zeile, die Rolle nach einem Doppelpunkt: „Name: Rolle“.")
            }
        }
    }

    @ViewBuilder
    private func bilder(_ b: Bearbeitung) -> some View {
        let arten = [Bearbeitung.Feld.poster, Bearbeitung.Feld.hintergrund].filter { b.hat($0) }
        if !arten.isEmpty {
            Section {
                TextField("Bildadresse", text: $bildAdresse, prompt: Text(verbatim: "https://…"))
                ForEach(arten, id: \.self) { art in
                    HStack {
                        Text(art == Bearbeitung.Feld.poster ? "Poster" : "Hintergrund")
                        Spacer()
                        Button("Von der Adresse") { Task { await bildVonAdresse(art) } }
                            .disabled(arbeitet || bildAdresse.trimmingCharacters(in: .whitespaces).isEmpty)
                        Button("Datei wählen …") { Task { await bildAusDatei(art) } }
                            .disabled(arbeitet)
                        if b.gesperrt(art) {
                            Button("Wieder automatisch") { Task { await entsperren(art) } }
                                .disabled(arbeitet)
                        }
                    }
                    .controlSize(.small)
                }
            } header: {
                Text("Bilder")
            } footer: {
                Text("JPEG, PNG oder WebP, höchstens 20 MB. Bobcine verkleinert das Bild selbst.")
            }
        }
    }

    /// Ein Feld, und darunter — falls es von Hand gesetzt ist — der Weg
    /// zurück zur Automatik.
    @ViewBuilder
    private func feld<Inhalt: View>(_ b: Bearbeitung, _ name: String,
                                   @ViewBuilder _ inhalt: () -> Inhalt) -> some View {
        inhalt()
        sperre(b, name)
    }

    @ViewBuilder
    private func sperre(_ b: Bearbeitung, _ name: String) -> some View {
        if b.gesperrt(name) {
            HStack(spacing: 6) {
                Image(systemName: "lock.fill").font(.caption2)
                Text("von Hand gesetzt").font(.caption)
                Button("Wieder automatisch") { Task { await entsperren(name) } }
                    .buttonStyle(.link)
                    .font(.caption)
                    .disabled(arbeitet)
            }
            .foregroundStyle(Theme.label2)
        }
    }

    private var genreListe: [String] {
        genres.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
    }

    private static func besetzungText(_ leute: [Bearbeitung.Person]) -> String {
        leute.map { (p: Bearbeitung.Person) -> String in
            if let r = p.rolle, !r.isEmpty { return p.name + ": " + r }
            return p.name
        }.joined(separator: "\n")
    }

    private static func besetzungListe(_ text: String) -> [Bearbeitung.Person] {
        text.split(whereSeparator: \.isNewline).compactMap { (zeile: Substring) -> Bearbeitung.Person? in
            let teile = zeile.split(separator: ":", maxSplits: 1).map { $0.trimmingCharacters(in: .whitespaces) }
            guard let name = teile.first, !name.isEmpty else { return nil }
            let rolle = teile.count > 1 ? teile[1] : ""
            return Bearbeitung.Person(name: name, rolle: rolle.isEmpty ? nil : rolle)
        }
    }

    private func uebernehmen(_ b: Bearbeitung) {
        stand = b
        let i = b.item
        titel = i.title
        originaltitel = i.originalTitle ?? ""
        sortiertitel = i.sortTitle ?? ""
        jahr = i.year.map(String.init) ?? ""
        beschreibung = i.overview ?? ""
        genres = (i.genres ?? []).joined(separator: ", ")
        freigabe = i.ageRating ?? ""
        erschienen = i.premiered ?? ""
        staffel = i.seasonNo.map(String.init) ?? ""
        folge = i.episodeNo.map(String.init) ?? ""
        besetzung = Self.besetzungText(b.cast ?? [])
    }

    /// Nur, was sich geändert hat — sonst sperrte ein Speichern ohne
    /// Änderung alle Felder auf einmal.
    private func aenderung(_ b: Bearbeitung) -> BearbeitungAenderung? {
        let i = b.item
        var a = BearbeitungAenderung()
        let t = { (s: String) in s.trimmingCharacters(in: .whitespacesAndNewlines) }
        if b.hat(Bearbeitung.Feld.titel), t(titel) != i.title { a.title = t(titel) }
        if b.hat(Bearbeitung.Feld.originaltitel), t(originaltitel) != (i.originalTitle ?? "") { a.originalTitle = t(originaltitel) }
        if b.hat(Bearbeitung.Feld.sortiertitel), t(sortiertitel) != (i.sortTitle ?? "") { a.sortTitle = t(sortiertitel) }
        if b.hat(Bearbeitung.Feld.beschreibung), t(beschreibung) != t(i.overview ?? "") { a.overview = t(beschreibung) }
        if b.hat(Bearbeitung.Feld.freigabe), t(freigabe) != (i.ageRating ?? "") { a.ageRating = t(freigabe) }
        if b.hat(Bearbeitung.Feld.erschienen), t(erschienen) != (i.premiered ?? "") { a.premiered = t(erschienen) }
        if b.hat(Bearbeitung.Feld.genres), genreListe != (i.genres ?? []) { a.genres = genreListe }
        if b.hat(Bearbeitung.Feld.besetzung) {
            let neu = Self.besetzungListe(besetzung)
            if neu != (b.cast ?? []).map({ Bearbeitung.Person(name: $0.name, rolle: ($0.rolle ?? "").isEmpty ? nil : $0.rolle) }) {
                a.cast = neu
            }
        }
        // Zahlen: leer heisst 0 (löschen); was keine Zahl ist, meldet die Ansicht.
        func zahl(_ text: String) -> Int?? {
            let s = t(text)
            if s.isEmpty { return .some(0) }
            guard let n = Int(s) else { return .none }
            return .some(n)
        }
        if b.hat(Bearbeitung.Feld.jahr) {
            guard let n = zahl(jahr) else {
                meldung = String(localized: "Das Jahr sieht nicht richtig aus.", bundle: .bobcine, locale: .bobcine)
                return nil
            }
            if n != (i.year ?? 0) { a.year = n }
        }
        if b.hat(Bearbeitung.Feld.staffel) {
            guard let n = zahl(staffel) else {
                meldung = String(localized: "Die Staffelnummer sieht nicht richtig aus.", bundle: .bobcine, locale: .bobcine)
                return nil
            }
            if n != (i.seasonNo ?? 0) { a.seasonNo = n }
        }
        if b.hat(Bearbeitung.Feld.folge) {
            guard let n = zahl(folge) else {
                meldung = String(localized: "Die Folgennummer sieht nicht richtig aus.", bundle: .bobcine, locale: .bobcine)
                return nil
            }
            if n != (i.episodeNo ?? 0) { a.episodeNo = n }
        }
        return a
    }

    private func load() async {
        error = nil
        let id = itemId
        do {
            uebernehmen(try await session.verwaltet { try await session.client.adminBearbeitung(id) })
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
    }

    private func speichern() async {
        guard let b = stand else { return }
        meldung = nil
        guard let a = aenderung(b) else { return }
        if a.leer {
            dismiss()
            return
        }
        arbeitet = true
        defer { arbeitet = false }
        let id = itemId
        do {
            _ = try await session.verwaltet { try await session.client.adminBearbeitungSpeichern(id, a) }
            await fertig()
            dismiss()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func bildVonAdresse(_ art: String) async {
        let adresse = bildAdresse.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !adresse.isEmpty else { return }
        arbeitet = true
        defer { arbeitet = false }
        let id = itemId
        do {
            let b = try await session.verwaltet { try await session.client.adminBildVonAdresse(id, art: art, url: adresse) }
            stand = b
            bildAdresse = ""
            meldung = String(localized: "Bild gespeichert.", bundle: .bobcine, locale: .bobcine)
            await fertig()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func bildAusDatei(_ art: String) async {
        guard let datei = BildWahl.waehlen() else { return }
        arbeitet = true
        defer { arbeitet = false }
        let id = itemId
        do {
            let b = try await session.verwaltet {
                try await session.client.adminBildHochladen(id, art: art, daten: datei.daten, typ: datei.typ)
            }
            stand = b
            meldung = String(localized: "Bild gespeichert.", bundle: .bobcine, locale: .bobcine)
            await fertig()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func entsperren(_ feld: String) async {
        arbeitet = true
        defer { arbeitet = false }
        let id = itemId
        do {
            let b = try await session.verwaltet { try await session.client.adminFeldsperreAufheben(id, feld: feld) }
            stand = b
        } catch {
            meldung = Session.text(error)
        }
    }
}

// MARK: - Eigene Sammlungen

/// Alle eigenen Sammlungen (sammlungen.js): anlegen, öffnen, entfernen.
/// Gefüllt werden sie von Hand („Zu Sammlung hinzufügen" auf der
/// Titelseite) oder über eine Regel.
struct AdminSammlungenView: View {
    @Environment(Session.self) private var session
    @State private var zeilen: [SammlungZeile] = []
    @State private var loading = true
    @State private var error: String?
    @State private var neu = false

    var body: some View {
        List {
            Section {
                ForEach(zeilen) { z in
                    NavigationLink {
                        SammlungBearbeitenView(sammlungId: z.id) { await load() }
                    } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(z.name)
                            Text(zeile(z)).font(.caption).foregroundStyle(Theme.label2)
                        }
                        .padding(.vertical, 2)
                    }
                }
                Button("Neue Sammlung …") { neu = true }
            } footer: { Group {
                Text("Sammlungen stellt die Verwaltung zusammen — für alle sichtbar, aber jede Person sieht darin nur, was sie sehen darf.")
            }.fussnote() }
        }
        .overlay { if zeilen.isEmpty, loading || error != nil { Loading(loading: loading, error: error, retry: load) } }
        .seitenGrund()
        .navigationTitle(String(localized: "Sammlungen", bundle: .bobcine, locale: .bobcine))
        .task { await load() }
        .sheet(isPresented: $neu) {
            NavigationStack {
                SammlungBearbeitenView(sammlungId: nil) { await load() }
            }
            .frame(minWidth: 520, minHeight: 560)
            .environment(session)
        }
    }

    private func zeile(_ z: SammlungZeile) -> String {
        let n: Int = z.vonHand
        var teile = [String(localized: "\(n) von Hand", bundle: .bobcine, locale: .bobcine)]
        if z.regel { teile.append(String(localized: "mit Regel", bundle: .bobcine, locale: .bobcine)) }
        return teile.joined(separator: " · ")
    }

    private func load() async {
        error = nil
        do { zeilen = try await session.verwaltet { try await session.client.adminSammlungen() } }
        catch { if APIClient.istAbbruch(error) { return }; self.error = Session.text(error) }
        loading = false
    }
}

/// Eine Sammlung anlegen (`sammlungId` nil) oder bearbeiten: Name,
/// Beschreibung, Reihenfolge, Startseite, Regel, Bild — und die von Hand
/// hinzugefügten Titel entfernen oder verschieben.
struct SammlungBearbeitenView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let sammlungId: String?
    let fertig: @MainActor () async -> Void

    @State private var sammlung: Sammlung?
    @State private var loading = true
    @State private var error: String?
    @State private var meldung: String?
    @State private var arbeitet = false
    @State private var loeschenFrage = false

    @State private var name = ""
    @State private var beschreibung = ""
    @State private var sortierung = "hand"  // sprache: fest
    @State private var aufStart = false
    @State private var mitRegel = false
    @State private var genre = ""
    @State private var stichwort = ""
    @State private var jahrVon = ""
    @State private var jahrBis = ""
    @State private var art = ""

    var body: some View {
        Form {
            Section {
                TextField("Name", text: $name)
                TextField("Beschreibung", text: $beschreibung, axis: .vertical)
                    .lineLimit(2...5)
                Picker("Reihenfolge", selection: $sortierung) {
                    Text("Von Hand").tag("hand")
                    Text("Nach Jahr").tag("jahr")
                    Text("Nach Titel").tag("titel")
                }
                Toggle("Auf der Startseite zeigen", isOn: $aufStart)
            }
            Section {
                Toggle("Von selbst füllen", isOn: $mitRegel)
                if mitRegel {
                    TextField("Genre", text: $genre)
                    TextField("Stichwort", text: $stichwort)
                    HStack {
                        TextField("Jahr von", text: $jahrVon)
                        TextField("Jahr bis", text: $jahrBis)
                    }
                    Picker("Art", selection: $art) {
                        Text("Filme und Serien").tag("")
                        Text("Filme").tag("movie")
                        Text("Serien").tag("series")
                    }
                }
            } header: {
                Text("Regel")
            } footer: { Group {
                Text("Mit Regel kommen alle passenden Titel von selbst dazu; von Hand hinzugefügte bleiben zusätzlich drin.")
            }.fussnote() }
            if let s = sammlung {
                titelTeil(s)
                Section {
                    HStack {
                        Button("Eigenes Bild wählen …") { Task { await bildWaehlen() } }
                        if s.bild != nil {
                            Button("Eigenes Bild entfernen") { Task { await bildWeg() } }
                        }
                    }
                    .disabled(arbeitet)
                } header: {
                    Text("Bild")
                } footer: {
                    Text("Ohne eigenes Bild setzt Bobcine eines aus den Postern der ersten Titel zusammen.")
                }
            }
            if let meldung {
                Section { Text(meldung).foregroundStyle(Theme.label2) }
            }
            Section {
                HStack {
                    if sammlungId != nil {
                        Button("Sammlung entfernen", role: .destructive) { loeschenFrage = true }
                            .disabled(arbeitet)
                    }
                    Spacer()
                    if sammlungId == nil {
                        Button("Abbrechen") { dismiss() }
                    }
                    Button(arbeitet ? "Speichert …" : (sammlungId == nil ? "Anlegen" : "Speichern")) {
                        Task { await speichern() }
                    }
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.defaultAction)
                    .disabled(arbeitet || name.trimmingCharacters(in: .whitespaces).isEmpty)
                }
            }
        }
        .formStyle(.grouped)
        .overlay {
            if sammlungId != nil, sammlung == nil { Loading(loading: loading, error: error, retry: load) }
        }
        .seitenGrund()
        .navigationTitle(sammlungId == nil ? String(localized: "Neue Sammlung", bundle: .bobcine, locale: .bobcine) : name)
        .task { await load() }
        .confirmationDialog("Sammlung entfernen?", isPresented: $loeschenFrage, titleVisibility: .visible) {
            Button("Entfernen", role: .destructive) { Task { await loeschen() } }
        } message: {
            Text("Die Titel bleiben in der Mediathek.")
        }
    }

    /// Die Titel der Sammlung. Von Hand hinzugefügte lassen sich entfernen
    /// und (bei „Von Hand") verschieben; was über die Regel kommt, nicht.
    @ViewBuilder
    private func titelTeil(_ s: Sammlung) -> some View {
        let vonHand = s.vonHand ?? []
        Section {
            if s.items.isEmpty {
                Text("Noch leer. Titel kommen über „Zu Sammlung hinzufügen“ auf der Titelseite dazu.")
                    .foregroundStyle(Theme.label2)
            }
            ForEach(s.items) { item in
                HStack {
                    Text(item.title)
                    if let jahr = item.year, jahr > 0 {
                        Text(verbatim: String(jahr)).foregroundStyle(Theme.label2)
                    }
                    Spacer()
                    if vonHand.contains(item.id) {
                        if sortierung == "hand" {
                            Button { Task { await verschieben(item.id, um: -1) } } label: { Image(systemName: "chevron.up") }
                                .buttonStyle(.borderless)
                                .disabled(arbeitet || vonHand.first == item.id)
                                .help(Text("Nach oben"))
                            Button { Task { await verschieben(item.id, um: 1) } } label: { Image(systemName: "chevron.down") }
                                .buttonStyle(.borderless)
                                .disabled(arbeitet || vonHand.last == item.id)
                                .help(Text("Nach unten"))
                        }
                        Button("Entfernen") { Task { await entfernen(item.id) } }
                            .controlSize(.small)
                            .disabled(arbeitet)
                    } else {
                        Text("über die Regel").font(.caption).foregroundStyle(Theme.label2)
                    }
                }
            }
        } header: {
            Text(s.anzahlText)
        }
    }

    private func uebernehmen(_ s: Sammlung) {
        sammlung = s
        name = s.name
        beschreibung = s.beschreibung ?? ""
        sortierung = s.sortierung ?? "hand"  // sprache: fest
        aufStart = s.aufStart ?? false
        let r = s.regel
        mitRegel = r.map { !$0.leer } ?? false
        genre = r?.genre ?? ""
        stichwort = r?.stichwort ?? ""
        jahrVon = (r?.jahrVon ?? 0) > 0 ? String(r?.jahrVon ?? 0) : ""
        jahrBis = (r?.jahrBis ?? 0) > 0 ? String(r?.jahrBis ?? 0) : ""
        art = r?.art ?? ""
    }

    private func load() async {
        guard let id = sammlungId else { loading = false; return }
        error = nil
        do { uebernehmen(try await session.client.sammlung(id)) }
        catch { if APIClient.istAbbruch(error) { return }; self.error = Session.text(error) }
        loading = false
    }

    private var eingabe: SammlungEingabe {
        let regel: SammlungsRegel = mitRegel
            ? SammlungsRegel(genre: genre.trimmingCharacters(in: .whitespaces),
                             jahrVon: Int(jahrVon.trimmingCharacters(in: .whitespaces)) ?? 0,
                             jahrBis: Int(jahrBis.trimmingCharacters(in: .whitespaces)) ?? 0,
                             stichwort: stichwort.trimmingCharacters(in: .whitespaces),
                             art: art)
            // Eine leere Regel heisst: keine Regel.
            : SammlungsRegel(genre: "", jahrVon: 0, jahrBis: 0, stichwort: "", art: "")
        return SammlungEingabe(name: name.trimmingCharacters(in: .whitespaces),
                               beschreibung: beschreibung.trimmingCharacters(in: .whitespacesAndNewlines),
                               sortierung: sortierung, regel: regel, aufStart: aufStart)
    }

    private func speichern() async {
        arbeitet = true
        defer { arbeitet = false }
        meldung = nil
        let e = eingabe
        do {
            if let id = sammlungId {
                uebernehmen(try await session.verwaltet { try await session.client.adminSammlungAendern(id, e) })
                meldung = String(localized: "Gespeichert", bundle: .bobcine, locale: .bobcine)
                await fertig()
            } else {
                _ = try await session.verwaltet { try await session.client.adminSammlungAnlegen(e) }
                await fertig()
                dismiss()
            }
        } catch {
            meldung = Session.text(error)
        }
    }

    private func loeschen() async {
        guard let id = sammlungId else { return }
        arbeitet = true
        defer { arbeitet = false }
        do {
            try await session.verwaltet { try await session.client.adminSammlungLoeschen(id) }
            await fertig()
            dismiss()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func entfernen(_ itemId: String) async {
        guard let id = sammlungId else { return }
        arbeitet = true
        defer { arbeitet = false }
        do {
            try await session.verwaltet { try await session.client.adminSammlungTitelWeg(id, itemId: itemId) }
            await load()
            await fertig()
        } catch {
            meldung = Session.text(error)
        }
    }

    /// Einen von Hand hinzugefügten Titel um eine Stelle verschieben.
    private func verschieben(_ itemId: String, um schritt: Int) async {
        guard let id = sammlungId, var ids = sammlung?.vonHand,
              let i = ids.firstIndex(of: itemId) else { return }
        let j = i + schritt
        guard j >= 0, j < ids.count else { return }
        ids.swapAt(i, j)
        arbeitet = true
        defer { arbeitet = false }
        let neu = ids
        do {
            try await session.verwaltet { try await session.client.adminSammlungOrdnen(id, ids: neu) }
            await load()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func bildWaehlen() async {
        guard let id = sammlungId, let datei = BildWahl.waehlen() else { return }
        arbeitet = true
        defer { arbeitet = false }
        do {
            try await session.verwaltet {
                try await session.client.adminSammlungBildHochladen(id, daten: datei.daten, typ: datei.typ)
            }
            await load()
            await fertig()
        } catch {
            meldung = Session.text(error)
        }
    }

    private func bildWeg() async {
        guard let id = sammlungId else { return }
        arbeitet = true
        defer { arbeitet = false }
        do {
            try await session.verwaltet { try await session.client.adminSammlungBildWeg(id) }
            await load()
            await fertig()
        } catch {
            meldung = Session.text(error)
        }
    }
}

/// „Zu Sammlung hinzufügen" auf der Titelseite: jede Sammlung mit Haken,
/// ob der Titel drin ist — ein Klick nimmt ihn auf oder heraus. Unten
/// gleich eine neue Sammlung mit diesem Titel.
struct ZuSammlungView: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let itemId: String
    let titel: String

    @State private var zeilen: [SammlungZeile] = []
    @State private var loading = true
    @State private var error: String?
    @State private var neuName = ""
    @State private var arbeitet = false

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    if zeilen.isEmpty, !loading {
                        Text("Noch keine Sammlung.").foregroundStyle(Theme.label2)
                    }
                    ForEach(zeilen) { z in
                        Toggle(z.name, isOn: Binding(
                            get: { z.enthaelt },
                            set: { an in Task { await setzen(z, an: an) } }))
                            .disabled(arbeitet)
                    }
                } header: {
                    Text(verbatim: titel)
                }
                Section {
                    HStack {
                        TextField("Neue Sammlung", text: $neuName)
                        Button("Anlegen und hineinlegen") { Task { await neu() } }
                            .disabled(arbeitet || neuName.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                }
                if let error {
                    Section { Text(error).foregroundStyle(Theme.bad) }
                }
            }
            .formStyle(.grouped)
            .seitenGrund()
            .navigationTitle(String(localized: "Zu Sammlung hinzufügen", bundle: .bobcine, locale: .bobcine))
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Fertig") { dismiss() }
                }
            }
            .task { await load() }
        }
        .frame(minWidth: 460, minHeight: 420)
    }

    private func load() async {
        let id = itemId
        do {
            zeilen = try await session.verwaltet { try await session.client.adminSammlungen(item: id) }
            error = nil
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
        loading = false
    }

    private func setzen(_ z: SammlungZeile, an: Bool) async {
        arbeitet = true
        defer { arbeitet = false }
        let id = itemId
        do {
            try await session.verwaltet {
                if an {
                    try await session.client.adminSammlungTitelHinzu(z.id, itemId: id)
                } else {
                    try await session.client.adminSammlungTitelWeg(z.id, itemId: id)
                }
            }
        } catch {
            self.error = Session.text(error)
        }
        await load()
    }

    private func neu() async {
        let name = neuName.trimmingCharacters(in: .whitespaces)
        guard !name.isEmpty else { return }
        arbeitet = true
        defer { arbeitet = false }
        let id = itemId
        do {
            let s = try await session.verwaltet { try await session.client.adminSammlungAnlegen(SammlungEingabe(name: name)) }
            try await session.verwaltet { try await session.client.adminSammlungTitelHinzu(s.id, itemId: id) }
            neuName = ""
        } catch {
            self.error = Session.text(error)
        }
        await load()
    }
}

#endif
