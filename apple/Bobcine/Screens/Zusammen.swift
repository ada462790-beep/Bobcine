// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Gemeinsam schauen auf iPhone, iPad und Mac (BobcineKit/Zusammen.swift).
//
// Im Player ein Knopf: Code erzeugen, Code und Teilnehmer sehen, beenden.
// In der Suche „Sitzung beitreten". `zusammenAbgleich` hängt den Player an
// die Sitzung — Abspielen, Pause und Sprünge gehen dann an alle. Die
// nächste Folge nimmt die Sitzung mit; startet sie ein anderes Gerät,
// öffnet `wechseln` sie auch hier.

@MainActor private var hier: ZusammenHier { .geteilt }

extension View {
    /// Den Player der Wiedergabe an eine laufende Sitzung hängen.
    /// `wechseln` startet einen Titel, zu dem ein anderes Gerät die Sitzung
    /// gebracht hat.
    @MainActor func zusammenAbgleich(_ playback: Playback?,
                                     wechseln: @escaping @MainActor (Item) async -> Void) -> some View {
        modifier(ZusammenAbgleich(playback: playback, wechseln: wechseln))
    }
}

@MainActor
private struct ZusammenAbgleich: ViewModifier {
    @Environment(Session.self) private var session
    let playback: Playback?
    let wechseln: @MainActor (Item) async -> Void
    /// Für welchen Titel dieser Player als offen gemeldet ist.
    @State private var gemeldet: String?
    /// Der Titel eines anderen Geräts, der hier gerade startet.
    @State private var gestartet: String?

    private struct Kennung: Equatable {
        let item: String?
        let player: ObjectIdentifier?
        let sitzung: ObjectIdentifier?
        let titel: String?
        let ziel: String?
    }

    func body(content: Content) -> some View {
        content
            .task(id: Kennung(item: playback?.item?.id,
                              player: playback?.player.map { ObjectIdentifier($0) },
                              sitzung: hier.sitzung.map { ObjectIdentifier($0) },
                              titel: hier.sitzung?.itemId,
                              ziel: hier.sitzung?.wechselZiel)) {
                let itemId = playback?.item?.id
                if gemeldet != itemId {
                    if let alt = gemeldet { hier.playerZu(alt) }
                    if let itemId { hier.playerOffen(itemId) }
                    gemeldet = itemId
                }
                guard let s = hier.sitzung, let item = playback?.item, let itemId else { return }
                if let ziel = s.wechselZiel {
                    if ziel == itemId {
                        s.titelGeoeffnet(ziel)
                    } else {
                        // Ein anderes Gerät hat die Sitzung zum nächsten
                        // Titel gebracht: hier mit. Nicht in dieser Aufgabe —
                        // die bricht ab, sobald sich die Kennung ändert.
                        guard gestartet != ziel else { return }
                        gestartet = ziel
                        let client = session.client
                        Task { @MainActor in
                            guard let neu = try? await client.item(ziel).item,
                                  hier.sitzung === s, s.wechselZiel == ziel else {
                                gestartet = nil
                                return
                            }
                            await wechseln(neu)
                        }
                        return
                    }
                } else if s.itemId != itemId {
                    // Hier startet ein anderer Titel (die nächste Folge): Die
                    // Sitzung geht mit — ausser zu einem Trailer oder Extra.
                    guard item.kind == "movie" || item.kind == "episode" else { hier.verlassen(); return }
                    s.titelWechseln(itemId: itemId, positionMs: Int64((item.resumeSeconds * 1000).rounded()), pausiert: false)
                }
                gestartet = nil
                s.anbinden(playback)
            }
            .onDisappear {
                if let g = gemeldet { hier.playerZu(g) }
                gemeldet = nil
            }
            .alert(Text("Gemeinsam schauen"), isPresented: Binding(
                get: { hier.endeGrund != nil },
                set: { if !$0 { hier.endeGrund = nil } })) {
                Button("OK") { hier.endeGrund = nil }
            } message: {
                Text(zusammenEndeText(hier.endeGrund))
            }
    }
}

/// Warum eine Sitzung endete, in Worten.
func zusammenEndeText(_ grund: String?) -> LocalizedStringKey {
    switch grund {
    case "aus": return "Gemeinsam schauen wurde ausgeschaltet."
    case "gastgeber": return "Die Sitzung ist beendet: Wer sie gestartet hat, schaut nicht mehr."
    case "kein_zugriff": return "Die Sitzung schaut jetzt einen Titel, den dein Profil nicht sehen darf. Du bist nicht mehr dabei."
    case "titel_abgelehnt": return "Wer die Sitzung gestartet hat, darf diesen Titel nicht sehen. Du schaust ihn allein weiter."
    default: return "Die gemeinsame Sitzung ist beendet."
    }
}

/// Der Knopf im Player.
@MainActor
struct ZusammenKnopf: View {
    @Environment(Session.self) private var session
    let playback: Playback
    /// Gehört dem Player: Solange die Tafel offen ist, bleibt die Steuerung
    /// stehen. Sonst ginge sie nach ein paar Sekunden mit ihr wieder zu, und
    /// niemand könnte den Code ablesen.
    @Binding var tafel: Bool

    var body: some View {
        // Nicht `Group`: An einem leeren Group hängt SwiftUI kein `.task` —
        // die Frage an den Server liefe nie, und der Knopf käme nie.
        ZStack {
            Color.clear.frame(width: 0, height: 0)
            if let item = playback.item, item.kind == "movie" || item.kind == "episode",
               hier.an == true || hier.sitzung != nil {
                let aktiv = hier.sitzung?.itemId == item.id
                Button { tafel = true } label: {
                    Image(systemName: aktiv ? "person.2.fill" : "person.2")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(aktiv ? Theme.accent : .white)
                        .frame(width: 42, height: 42)
                        .background(Circle().fill(.black.opacity(0.45)))
                }
                .buttonStyle(.plain)
                .accessibilityLabel(Text("Gemeinsam schauen"))
                .sheet(isPresented: $tafel) {
                    ZusammenTafel(playback: playback).environment(session)
                }
            }
        }
        .task { await hier.anFragen(session.client) }
    }
}

/// Code, Teilnehmer, beenden.
@MainActor
private struct ZusammenTafel: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let playback: Playback
    @State private var fehler: String?
    @State private var laeuft = false

    private var sitzung: ZusammenSitzung? {
        hier.sitzung.flatMap { $0.itemId == playback.item?.id ? $0 : nil }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Gemeinsam schauen").font(.title2.weight(.semibold))
            if let s = sitzung {
                if s.gastgeber {
                    if s.codeGueltig {
                        Text("Auf dem anderen Gerät unter „Sitzung beitreten“ eingeben:")
                            .font(.callout).foregroundStyle(Theme.label2)
                        Text(verbatim: ZusammenSitzung.codeAnzeige(s.code))
                            .font(.system(size: 44, weight: .bold, design: .rounded)).monospacedDigit()
                            .accessibilityLabel(Text(verbatim: (s.code ?? "").map(String.init).joined(separator: " ")))
                        Text("Der Code gilt 15 Minuten.").font(.caption).foregroundStyle(Theme.label2)
                    } else {
                        Text("Der Code ist abgelaufen.").foregroundStyle(Theme.label2)
                        Button("Neuen Code zeigen") { s.codeAnfordern() }
                    }
                }
                Text("Dabei").font(.headline)
                if s.teilnehmer.isEmpty {
                    Text("Verbindet …").foregroundStyle(Theme.label2)
                }
                ForEach(s.teilnehmer) { t in
                    HStack(spacing: 6) {
                        Text(verbatim: t.name)
                        if t.gastgeber { Text("hat gestartet").foregroundStyle(Theme.label2) }
                        if t.ich { Text("du").foregroundStyle(Theme.label2) }
                    }
                }
                HStack {
                    Button("Zurück") { dismiss() }.buttonStyle(QuietButtonStyle())
                    Button(s.gastgeber ? "Sitzung beenden" : "Sitzung verlassen") {
                        hier.verlassen()
                        dismiss()
                    }
                    .buttonStyle(QuietButtonStyle())
                }
            } else {
                Text("Schaut zusammen, jeder an seinem Gerät: Abspielen, Pause und Spulen gelten für alle.")
                    .foregroundStyle(Theme.label2)
                if let fehler { Text(verbatim: fehler).foregroundStyle(Theme.bad) }
                HStack {
                    Button("Abbrechen") { dismiss() }.buttonStyle(QuietButtonStyle())
                    Button("Code erzeugen") { Task { await anlegen() } }
                        .buttonStyle(QuietButtonStyle())
                        .disabled(laeuft)
                }
            }
        }
        .padding(28)
        .frame(minWidth: 320, maxWidth: 480, alignment: .leading)
        .task(id: sitzung.map { ObjectIdentifier($0) }) {
            // Als Gastgeber: einen frischen Code holen, falls der alte abgelaufen ist.
            if let s = sitzung, s.gastgeber { s.codeAnfordern() }
        }
    }

    private func anlegen() async {
        guard let item = playback.item else { return }
        laeuft = true
        defer { laeuft = false }
        let pos = Int64((playback.currentTime * 1000).rounded())
        do {
            let a = try await session.client.zusammenAnlegen(itemId: item.id, positionMs: max(0, pos),
                                                             pausiert: !playback.isPlaying)
            hier.starten(client: session.client, antwort: a, gastgeber: true)
            hier.sitzung?.anbinden(playback)
            fehler = nil
        } catch {
            fehler = error.localizedDescription
        }
    }
}

/// „Sitzung beitreten" — auf der Seite „Suchen".
@MainActor
struct ZusammenBeitretenKnopf: View {
    @Environment(Session.self) private var session
    @Environment(\.abspielen) private var abspielen
    @State private var offen = false
    /// Der Titel der Sitzung — abgespielt, sobald das Blatt zu ist.
    @State private var titel: Item?

    var body: some View {
        // Kein `Group` — siehe ZusammenKnopf.
        ZStack {
            Color.clear.frame(width: 0, height: 0)
            if hier.an == true {
                Button("Sitzung beitreten") { offen = true }
                    .buttonStyle(QuietButtonStyle())
                    .sheet(isPresented: $offen, onDismiss: {
                        // Wo der Film gerade steht, übernimmt der Abgleich gleich nach dem Start.
                        if let t = titel { abspielen?(Abspielstart(item: t)) }
                        titel = nil
                    }) {
                        ZusammenBeitreten { titel = $0 }.environment(session)
                    }
            }
        }
        .task { await hier.anFragen(session.client) }
    }
}

@MainActor
private struct ZusammenBeitreten: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let beigetreten: (Item) -> Void
    @State private var code = ""
    @State private var fehler: String?
    @State private var laeuft = false

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Sitzung beitreten").font(.title2.weight(.semibold))
            TextField("Code", text: $code)
                .font(.system(size: 30, weight: .semibold, design: .rounded)).monospacedDigit()
                #if os(iOS)
                .textContentType(.oneTimeCode)
                .keyboardType(.numberPad)
                #endif
                // Ohne Lücke in der Mitte: Sie nachträglich einzusetzen
                // verschluckte beim schnellen Tippen die Ziffern danach.
                .onChange(of: code) { _, neu in
                    let z = String(neu.filter(\.isNumber).prefix(6))
                    if z != neu { code = z }
                }
                .onSubmit { Task { await beitreten() } }
            Text("Den Code zeigt das Gerät, auf dem der Film läuft, unter „Gemeinsam schauen“.")
                .font(.footnote).foregroundStyle(Theme.label2)
            if let fehler { Text(verbatim: fehler).foregroundStyle(Theme.bad) }
            HStack {
                Button("Abbrechen") { dismiss() }.buttonStyle(QuietButtonStyle())
                Button("Beitreten") { Task { await beitreten() } }
                    .buttonStyle(QuietButtonStyle())
                    .disabled(laeuft)
            }
        }
        .padding(28)
        .frame(minWidth: 320, maxWidth: 480, alignment: .leading)
    }

    private func beitreten() async {
        let ziffern = code.filter(\.isNumber)
        guard ziffern.count == 6 else {
            fehler = String(localized: "Der Code hat sechs Ziffern.", bundle: .bobcine, locale: .bobcine)
            return
        }
        laeuft = true
        defer { laeuft = false }
        do {
            let a = try await session.client.zusammenBeitreten(code: ziffern)
            let titel = try await session.client.item(a.itemId).item
            hier.starten(client: session.client, antwort: a, gastgeber: false)
            beigetreten(titel)
            dismiss()
        } catch {
            fehler = error.localizedDescription
        }
    }
}

#if os(macOS)
/// Verwaltung am Mac: „Gemeinsam schauen" erlauben oder abschalten. Nur
/// der Besitzer (und wer Vollzugriff hat) darf es ändern.
@MainActor
struct ZusammenVerwaltungAbschnitt: View {
    @Environment(Session.self) private var session
    @State private var stand: ZusammenVerwaltung?
    @State private var meldung: String?

    var body: some View {
        Section {
            if let stand {
                Toggle("Gemeinsam schauen erlauben", isOn: Binding(
                    get: { stand.an },
                    set: { neu in Task { await setzen(neu) } }))
                if let meldung { Text(verbatim: meldung).font(.caption).foregroundStyle(Theme.bad) }
            } else if let meldung {
                Text(verbatim: meldung).font(.caption).foregroundStyle(Theme.bad)
                Button("Nochmal versuchen") { Task { await holen() } }
            } else {
                ProgressView()
            }
        } header: {
            Text("Gemeinsam schauen")
        } footer: {
            Text("Mit einem Code schauen mehrere Profile denselben Titel gleichzeitig. Bobcine merkt sich danach nichts davon. Ausschalten beendet laufende Sitzungen.")
        }
        .task { await holen() }
        .wennWiederDa { if stand == nil { await holen() } }
    }

    private func holen() async {
        do {
            stand = try await session.verwaltet { try await session.client.adminZusammen() }
            meldung = nil
        } catch {
            if APIClient.istAbbruch(error) { return }
            meldung = Session.text(error)
        }
    }

    private func setzen(_ an: Bool) async {
        do {
            stand = try await session.verwaltet { try await session.client.adminZusammenSetzen(an: an) }
            hier.an = stand?.an
            meldung = nil
        } catch {
            meldung = error.localizedDescription
        }
    }
}
#endif
