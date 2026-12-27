// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import UIKit
import BobcineKit

// Gemeinsam schauen auf dem Apple TV (BobcineKit/Zusammen.swift).
//
// Im Player ein Eintrag in der Leiste: Code erzeugen und gross zeigen,
// Teilnehmer, beenden. In der Suche „Sitzung beitreten" mit einem
// Ziffernfeld, das sich mit der Fernbedienung bedienen lässt — die
// Bildschirmtastatur von tvOS braucht für sechs Ziffern viel zu viele Wege.

@MainActor private var hier: ZusammenHier { .geteilt }

extension View {
    /// Den Player der Wiedergabe an eine laufende Sitzung hängen, samt
    /// Tafel und Meldung am Ende. `wechseln` startet einen Titel, zu dem ein
    /// anderes Gerät die Sitzung gebracht hat (die nächste Folge).
    @MainActor func tvZusammen(_ playback: Playback?, tafel: Binding<Bool>,
                               wechseln: @escaping @MainActor (Item) async -> Void) -> some View {
        modifier(TVZusammenAbgleich(playback: playback, tafel: tafel, wechseln: wechseln))
    }
}

/// Der Eintrag in der Leiste des Players — nur, wenn der Server die
/// Funktion anbietet und ein Film oder eine Folge läuft.
@MainActor
func tvZusammenMenue(_ playback: Playback, oeffnen: @escaping () -> Void) -> UIMenuElement? {
    guard let item = playback.item, item.kind == "movie" || item.kind == "episode",
          hier.an == true || hier.sitzung != nil else { return nil }
    let aktiv = hier.sitzung?.itemId == item.id
    return UIAction(title: String(localized: "Gemeinsam schauen", bundle: .bobcine, locale: .bobcine),
                    image: UIImage(systemName: aktiv ? "person.2.fill" : "person.2")) { _ in oeffnen() }
}

@MainActor
private struct TVZusammenAbgleich: ViewModifier {
    @Environment(Session.self) private var session
    let playback: Playback?
    @Binding var tafel: Bool
    let wechseln: @MainActor (Item) async -> Void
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
            .task { await hier.anFragen(session.client) }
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
            .sheet(isPresented: $tafel) {
                if let playback { TVZusammenTafel(playback: playback).environment(session) }
            }
            .alert(Text("Gemeinsam schauen"), isPresented: Binding(
                get: { hier.endeGrund != nil },
                set: { if !$0 { hier.endeGrund = nil } })) {
                Button("OK") { hier.endeGrund = nil }
            } message: {
                Text(tvZusammenEndeText(hier.endeGrund))
            }
    }
}

private func tvZusammenEndeText(_ grund: String?) -> LocalizedStringKey {
    switch grund {
    case "aus": return "Gemeinsam schauen wurde ausgeschaltet."
    case "gastgeber": return "Die Sitzung ist beendet: Wer sie gestartet hat, schaut nicht mehr."
    case "kein_zugriff": return "Die Sitzung schaut jetzt einen Titel, den dein Profil nicht sehen darf. Du bist nicht mehr dabei."
    case "titel_abgelehnt": return "Wer die Sitzung gestartet hat, darf diesen Titel nicht sehen. Du schaust ihn allein weiter."
    default: return "Die gemeinsame Sitzung ist beendet."
    }
}

@MainActor
private struct TVZusammenTafel: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let playback: Playback
    @State private var fehler: String?
    @State private var laeuft = false

    private var sitzung: ZusammenSitzung? {
        hier.sitzung.flatMap { $0.itemId == playback.item?.id ? $0 : nil }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 24) {
            Text("Gemeinsam schauen").font(.title.weight(.semibold))
            if let s = sitzung {
                if s.gastgeber {
                    if s.codeGueltig {
                        Text("Auf dem anderen Gerät unter „Sitzung beitreten“ eingeben:")
                            .foregroundStyle(Theme.label2)
                        Text(verbatim: ZusammenSitzung.codeAnzeige(s.code))
                            .font(.system(size: 96, weight: .bold, design: .rounded)).monospacedDigit()
                        Text("Der Code gilt 15 Minuten.").font(.callout).foregroundStyle(Theme.label2)
                    } else {
                        Text("Der Code ist abgelaufen.").foregroundStyle(Theme.label2)
                    }
                }
                Text("Dabei").font(.title3.weight(.semibold))
                if s.teilnehmer.isEmpty { Text("Verbindet …").foregroundStyle(Theme.label2) }
                ForEach(s.teilnehmer) { t in
                    HStack(spacing: 10) {
                        Text(verbatim: t.name)
                        if t.gastgeber { Text("hat gestartet").foregroundStyle(Theme.label2) }
                        if t.gastgeber && t.ich { Text(verbatim: "·").foregroundStyle(Theme.label2) }
                        if t.ich { Text("du").foregroundStyle(Theme.label2) }
                    }
                }
                HStack(spacing: 30) {
                    Button("Zurück") { dismiss() }
                    if s.gastgeber && !s.codeGueltig {
                        Button("Neuen Code zeigen") { s.codeAnfordern() }
                    }
                    Button(s.gastgeber ? "Sitzung beenden" : "Sitzung verlassen") {
                        hier.verlassen()
                        dismiss()
                    }
                }
            } else {
                Text("Schaut zusammen, jeder an seinem Gerät: Abspielen, Pause und Spulen gelten für alle.")
                    .foregroundStyle(Theme.label2).frame(maxWidth: 900, alignment: .leading)
                    // Über einem Film knapst tvOS sonst an der Höhe: „… Spul…“.
                    .fixedSize(horizontal: false, vertical: true)
                if let fehler { Text(verbatim: fehler).foregroundStyle(Theme.bad) }
                HStack(spacing: 30) {
                    Button("Code erzeugen") { Task { await anlegen() } }.disabled(laeuft)
                    Button("Abbrechen") { dismiss() }
                }
            }
        }
        .padding(60)
        .task(id: sitzung.map { ObjectIdentifier($0) }) {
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
            fehler = Session.text(error)
        }
    }
}

/// „Sitzung beitreten" — auf der Suchseite. `abspielen` startet den Titel.
@MainActor
struct TVZusammenBeitretenKnopf: View {
    @Environment(Session.self) private var session
    let abspielen: (Item) -> Void
    @State private var offen = false
    @State private var titel: Item?

    var body: some View {
        // Nicht `Group`: An einem leeren Group hängt SwiftUI kein `.task` —
        // die Frage an den Server liefe nie, und der Knopf käme nie.
        ZStack {
            Color.clear.frame(width: 0, height: 0)
            if hier.an == true {
                Button { offen = true } label: {
                    Label("Sitzung beitreten", systemImage: "person.2")
                }
                .fullScreenCover(isPresented: $offen, onDismiss: {
                    // Wo der Film gerade steht, übernimmt der Abgleich gleich nach dem Start.
                    if let t = titel { abspielen(t) }
                    titel = nil
                }) {
                    TVZusammenBeitreten { titel = $0 }.environment(session)
                }
            }
        }
        .task { await hier.anFragen(session.client) }
    }
}

@MainActor
private struct TVZusammenBeitreten: View {
    @Environment(Session.self) private var session
    @Environment(\.dismiss) private var dismiss
    let beigetreten: (Item) -> Void
    @State private var ziffern = ""
    @State private var fehler: String?
    @State private var laeuft = false

    private let reihen = [["1", "2", "3"], ["4", "5", "6"], ["7", "8", "9"]]

    var body: some View {
        VStack(spacing: 28) {
            Text("Sitzung beitreten").font(.title.weight(.semibold))
            let anzeige = ziffern.padding(toLength: 6, withPad: "·", startingAt: 0)
            Text(verbatim: String(anzeige.prefix(3)) + " " + String(anzeige.suffix(3)))
                .font(.system(size: 88, weight: .bold, design: .rounded)).monospacedDigit()
                .accessibilityLabel(Text(verbatim: ziffern))
            Text("Den Code zeigt das Gerät, auf dem der Film läuft, unter „Gemeinsam schauen“.")
                .foregroundStyle(Theme.label2)
            if let fehler { Text(verbatim: fehler).foregroundStyle(Theme.bad) }
            VStack(spacing: 20) {
                ForEach(reihen, id: \.self) { reihe in
                    HStack(spacing: 20) {
                        ForEach(reihe, id: \.self) { z in
                            Button { taste(z) } label: { Text(verbatim: z).font(.title2).frame(width: 90) }
                        }
                    }
                }
                HStack(spacing: 20) {
                    Button { ziffern = String(ziffern.dropLast()); fehler = nil } label: {
                        Image(systemName: "delete.left").font(.title2).frame(width: 90)
                    }
                    .accessibilityLabel(Text("Löschen"))
                    Button { taste("0") } label: { Text(verbatim: "0").font(.title2).frame(width: 90) }
                    Button { dismiss() } label: {
                        Image(systemName: "xmark").font(.title2).frame(width: 90)
                    }
                    .accessibilityLabel(Text("Abbrechen"))
                }
            }
            .disabled(laeuft)
        }
        .padding(60)
        .tvEigeneSeite()
        .onExitCommand { dismiss() }
    }

    private func taste(_ z: String) {
        fehler = nil
        guard ziffern.count < 6 else { return }
        ziffern += z
        if ziffern.count == 6 { Task { await beitreten() } }
    }

    private func beitreten() async {
        laeuft = true
        defer { laeuft = false }
        do {
            let a = try await session.client.zusammenBeitreten(code: ziffern)
            let titel = try await session.client.item(a.itemId).item
            hier.starten(client: session.client, antwort: a, gastgeber: false)
            beigetreten(titel)
            dismiss()
        } catch {
            fehler = Session.text(error)
            ziffern = ""
        }
    }
}
