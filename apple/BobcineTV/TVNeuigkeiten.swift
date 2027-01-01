// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Neuigkeiten und Wünsche auf dem Fernseher.
//
// Beides gehört dem angemeldeten Profil: die Neuigkeiten kommen aus dem
// eigenen Stand, und ein Wunsch ist das, was jemand ausdrücklich äussert.
// Was jemand sonst schaut, steht hier nicht — und nirgends sonst.

// MARK: - Neuigkeiten

/// Neue Folgen deiner Serien, neue Filme deiner Reihen, neu
/// Dazugekommenes. Öffnen heisst gelesen, wie im Browser: erst wird die
/// Liste geholt (damit das Neue noch als neu markiert ist), dann gilt
/// alles bis jetzt als gesehen, und der Zähler in der Leiste verschwindet.
struct TVNeuigkeitenView: View {
    @Environment(Session.self) private var session
    @State private var daten: Neuigkeiten?
    @State private var error: String?
    /// Welcher „{n} neue Titel"-Eintrag aufgeklappt ist.
    @State private var auf: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 30) {
                TVSeitenkopf(titel: String(localized: "Neuigkeiten", bundle: .bobcine, locale: .bobcine),
                             zeile: String(localized: "Neue Folgen deiner Serien, neue Filme deiner Reihen, neu Dazugekommenes — nur für dich.", bundle: .bobcine, locale: .bobcine))
                    .padding(.top, 40)

                if let error {
                    TVFehler(text: error) { await load() }
                } else if let daten {
                    if daten.eintraege.isEmpty {
                        Text("Nichts Neues — Bobcine meldet sich, sobald eine Serie, die du schaust, neue Folgen bekommt.")
                            .font(.title3).foregroundStyle(Theme.label2)
                            .frame(maxWidth: 1200, alignment: .leading)
                    } else {
                        VStack(alignment: .leading, spacing: 16) {
                            ForEach(Array(daten.eintraege.enumerated()), id: \.offset) { _, n in
                                zeile(n, neu: n.istNeu(gelesenBis: daten.gelesenBis))
                            }
                        }
                        .frame(maxWidth: 1300, alignment: .leading)
                    }
                } else {
                    LadeRad().frame(maxWidth: .infinity).padding(.top, 80)
                }
            }
            .padding(.horizontal, 60)
            .padding(.bottom, 60)
        }
        .onAppear { Task { await load() } }
    }

    @ViewBuilder
    private func zeile(_ n: Neuigkeit, neu: Bool) -> some View {
        let inhalt = HStack(spacing: 24) {
            Image(systemName: n.symbol)
                .font(.system(size: 28, weight: .medium))
                .foregroundStyle(neu ? Theme.accent : Theme.label2)
                .frame(width: 64, height: 64)
                .background(RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .fill(neu ? Theme.accent.opacity(0.18) : Theme.fill))
            VStack(alignment: .leading, spacing: 4) {
                Text(n.titel).font(.body.weight(neu ? .semibold : .regular)).lineLimit(1)
                Text("\(n.text) · \(n.at.formatted(.dateTime.day().month(.abbreviated).locale(.bobcine)))")
                    .font(.callout).foregroundStyle(Theme.label2).lineLimit(1)
            }
            Spacer(minLength: 12)
            if neu {
                Circle().fill(Theme.bad).frame(width: 14, height: 14)
                    .accessibilityLabel("neu")
            }
        }
        .padding(.horizontal, 24)
        .padding(.vertical, 14)
        .frame(maxWidth: .infinity, alignment: .leading)

        if let itemId = n.itemId, !itemId.isEmpty {
            NavigationLink { TVDetailView(itemId: itemId) } label: { inhalt }
                .buttonStyle(.card)
        } else if n.klappbar {
            // „{n} neue Titel": OK klappt die Titel mit Poster auf — wie im
            // Browser. Mit der Fernbedienung nach unten in die Poster, nach
            // rechts durch die Titel; OK öffnet die Titelseite.
            Button {
                withAnimation { auf = auf == n.id ? nil : n.id }
            } label: {
                HStack(spacing: 0) {
                    inhalt
                    Image(systemName: auf == n.id ? "chevron.up" : "chevron.down")
                        .font(.callout.weight(.semibold))
                        .foregroundStyle(Theme.label2)
                        .padding(.trailing, 24)
                }
            }
            .buttonStyle(.card)
            if auf == n.id {
                VStack(alignment: .leading, spacing: 14) {
                    TVQuerReihe {
                        LazyHStack(alignment: .top, spacing: 40) {
                            ForEach(n.titelListe ?? []) { t in
                                TVCard(item: t, menu: { EmptyView() })
                            }
                        }
                        .padding(.vertical, 30)
                        .padding(.horizontal, 10)
                    }
                    if n.weitere > 0 {
                        Text("und \(n.weitere) weitere — alle unter „Filme“ und „Serien“, sortiert nach „Hinzugefügt“.")
                            .font(.callout).foregroundStyle(Theme.label2)
                    }
                }
            }
        } else {
            // Ohne Ziel trotzdem erreichbar, damit der Fokus nicht springt.
            Button {} label: { inhalt }
                .buttonStyle(.card)
        }
    }

    private func load() async {
        error = nil
        do {
            let neu = try await session.client.news()
            daten = neu
            if neu.ungelesen > 0 { await session.neuigkeitenGelesen() }
        } catch {
            if APIClient.istAbbruch(error) { return }
            self.error = Session.text(error)
        }
    }
}

// MARK: - Wünsche

/// Einen Titel wünschen und sehen, wie es um die eigenen Wünsche steht.
/// Angenommen und abgelehnt wird im Browser oder auf dem Mac.
struct TVWuenscheView: View {
    @Environment(Session.self) private var session
    /// Nach Titeln gebündelt, die eigenen zuerst — wie im Browser und am
    /// iPhone (BobcineKit/Wunschgruppen.swift). Als lose Zeilen, je Folge
    /// eine, fand in gut dreihundert Wünschen niemand etwas.
    @State private var meine: [WunschGruppe] = []
    @State private var andere: [WunschGruppe] = []
    @State private var titel = ""
    @State private var geladen = false
    @State private var meldung: String?
    @State private var fehler: String?
    /// Löschen oder austreten: erst nach einer Rückfrage.
    @State private var weg: WunschGruppe?
    /// Vorschläge von TMDb zur Eingabe. nil: gibt es auf diesem Server nicht.
    @State private var vorschlaege: [WunschVorschlag]? = []
    /// Nach „Fertig" auf der Tastatur: Fokus auf den ersten Vorschlag.
    @State private var nachEingabe = false
    @FocusState private var fokus: String?
    /// Der Wunsch stand schon in der Bibliothek (409 „schon_da").
    @State private var schonDa: (itemId: String, meldung: String)?

    private var sauber: String { titel.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 30) {
                TVSeitenkopf(titel: String(localized: "Wünsche", bundle: .bobcine, locale: .bobcine),
                             zeile: session.isAdmin ? String(localized: "Was sich der Haushalt wünscht", bundle: .bobcine, locale: .bobcine)
                                                    : String(localized: "Was du dir gewünscht hast, und wie es steht", bundle: .bobcine, locale: .bobcine))
                    .padding(.top, 40)

                HStack(spacing: 30) {
                    TextField("Titel wünschen …", text: $titel)
                        .frame(width: 900)
                        .onSubmit {
                            // Gibt es Vorschläge, wählt man dort den
                            // richtigen Titel; sonst geht der Text als Wunsch.
                            if vorschlaege == nil {
                                Task { await senden() }
                            } else if let erster = vorschlaege?.first {
                                zuVorschlag(erster.id)
                            } else {
                                nachEingabe = true
                            }
                        }
                    Button("Wünschen") { Task { await senden() } }
                        .disabled(sauber.isEmpty)
                }
                Text("Der Besitzer sieht den Titel und wer ihn gewünscht hat — sonst nichts.")
                    .font(.callout).foregroundStyle(Theme.label2)
                    .frame(maxWidth: 1300, alignment: .leading)
                if let schonDa {
                    TVSchonDaHinweis(itemId: schonDa.itemId, meldung: schonDa.meldung)
                } else if let meldung {
                    Label(meldung, systemImage: "checkmark.circle.fill").foregroundStyle(Theme.good)
                }
                if let fehler {
                    Text(fehler).foregroundStyle(Theme.bad)
                }
                if let liste = vorschlaege, !liste.isEmpty {
                    TVWunschVorschlagReihe(vorschlaege: liste, fokus: $fokus, staffelnWaehlen: { v, nummern in
                        Task { await wunschSchicken { try await session.client.wish(vorschlag: v, staffeln: nummern) } }
                    }) { v in
                        Task { await wuenschen(v) }
                    }
                }

                if geladen && meine.isEmpty && andere.isEmpty {
                    Text("Noch keine Wünsche.").font(.title3).foregroundStyle(Theme.label2)
                } else {
                    if !meine.isEmpty {
                        gruppenTeil(String(localized: "Meine Wünsche", bundle: .bobcine, locale: .bobcine), meine, mitNamen: false)
                    }
                    if !andere.isEmpty {
                        gruppenTeil(String(localized: "Von allen", bundle: .bobcine, locale: .bobcine), andere, mitNamen: true)
                    }
                }
            }
            // Über die ganze Breite, damit alles am linken Seitenrand steht.
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 60)
            .padding(.bottom, 60)
        }
        .onAppear { Task { await load() } }
        // Beim Tippen: kurz warten, ältere Anfragen verfallen (task(id:)).
        .task(id: sauber) {
            if !sauber.isEmpty { schonDa = nil }
            guard vorschlaege != nil else { return }
            guard sauber.count >= 2 else { vorschlaege = []; return }
            try? await Task.sleep(for: .milliseconds(300))
            if Task.isCancelled { return }
            let neu = await TVWunschVorschlaege.laden(session, sauber)
            if Task.isCancelled { return }
            vorschlaege = neu
            if nachEingabe, let erster = neu?.first { zuVorschlag(erster.id) }
            nachEingabe = false
        }
        .confirmationDialog(wegTitel, isPresented: Binding(
            get: { weg != nil },
            set: { if !$0 { weg = nil } }), titleVisibility: .visible, presenting: weg) { g in
            if nurAustreten(g) {
                Button("Nicht mehr wünschen") { Task { await loeschen(g) } }
            } else {
                Button("Löschen", role: .destructive) { Task { await loeschen(g) } }
            }
            Button("Abbrechen", role: .cancel) {}
        } message: { g in
            if g.weg.count > 1 {
                // „Hafenwache · S1: 1–24" — was alles verschwindet.
                Text(verbatim: [g.titel, Wunschgruppen.umfang(g.weg)].filter { !$0.isEmpty }.joined(separator: " · "))
            } else if nurAustreten(g) {
                Text("Du bist dann bei „\(g.weg.first?.name ?? g.titel)“ nicht mehr dabei. Der Wunsch der anderen bleibt.")
            } else {
                Text("„\(g.weg.first?.name ?? g.titel)“ verschwindet aus der Liste.")
            }
        }
    }

    /// Schliesst sich die Tastatur, gibt tvOS den Fokus dem Feld zurück —
    /// erst danach gilt der eigene.
    private func zuVorschlag(_ id: String) {
        Task {
            try? await Task.sleep(for: .milliseconds(700))
            fokus = id
        }
    }

    /// Nur ein angeschlossener Wunsch: verlassen statt löschen.
    private func nurAustreten(_ g: WunschGruppe) -> Bool {
        g.weg.count == 1 && g.weg.first?.wegArt == .austreten
    }

    private var wegTitel: String {
        guard let g = weg else { return "" }
        let liste = g.weg
        if liste.count > 1 {
            return String(localized: "\(liste.count) Wünsche entfernen?", bundle: .bobcine, locale: .bobcine)
        }
        return nurAustreten(g)
            ? String(localized: "Nicht mehr wünschen?", bundle: .bobcine, locale: .bobcine)
            : String(localized: "Wunsch löschen?", bundle: .bobcine, locale: .bobcine)
    }

    /// Ein Teil der Liste: Überschrift mit Anzahl, darunter je Titel eine Zeile.
    private func gruppenTeil(_ titel: String, _ gruppen: [WunschGruppe], mitNamen: Bool) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            // „Meine Wünsche · 3 Titel"
            HStack(alignment: .firstTextBaseline, spacing: 0) {
                Text(verbatim: titel).font(.title2.weight(.semibold))
                Text(verbatim: " · ").font(.title3).foregroundStyle(Theme.label2)
                Text("\(gruppen.count) Titel").font(.title3).foregroundStyle(Theme.label2)
            }
            ForEach(gruppen) { g in
                // Mit OK: Ist der Titel inzwischen da, zu ihm. Sonst die
                // eigenen offenen Wünsche dazu löschen oder einen
                // angeschlossenen verlassen. Ohne beides ein Knopf ohne
                // Wirkung, damit sich die Liste mit der Fernbedienung
                // durchblättern lässt.
                Group {
                    if let itemId = g.itemId, !itemId.isEmpty {
                        NavigationLink { TVDetailView(itemId: itemId) } label: { TVWunschZeile(gruppe: g, mitNamen: mitNamen, tut: tut(g)) }
                    } else {
                        Button {
                            if !g.weg.isEmpty { weg = g }
                        } label: { TVWunschZeile(gruppe: g, mitNamen: mitNamen, tut: tut(g)) }
                    }
                }
                .buttonStyle(.card)
            }
        }
        .frame(maxWidth: 1300, alignment: .leading)
    }

    /// Was OK auf der Zeile tut — nil, wenn nichts.
    private func tut(_ g: WunschGruppe) -> String? {
        if let itemId = g.itemId, !itemId.isEmpty { return String(localized: "Ansehen", bundle: .bobcine, locale: .bobcine) }
        if g.weg.isEmpty { return nil }
        return nurAustreten(g) ? String(localized: "Nicht mehr wünschen", bundle: .bobcine, locale: .bobcine)
                               : String(localized: "Löschen", bundle: .bobcine, locale: .bobcine)
    }

    private func load() async {
        do {
            let teile = Wunschgruppen.teilen(try await session.client.wishes())
            meine = teile.meine
            andere = teile.andere
        } catch {
            if APIClient.istAbbruch(error) { return }
            fehler = Session.text(error)
        }
        geladen = true
    }

    /// `DELETE /wishes/{id}`, für jeden Wunsch der Gruppe, der sich löschen
    /// oder verlassen lässt — bei 409 `nicht_offen` sagt der Satz des
    /// Servers, warum es nicht geht.
    private func loeschen(_ g: WunschGruppe) async {
        fehler = nil
        meldung = nil
        do {
            for w in g.weg { try await session.client.wunschLoeschen(w.id) }
        } catch {
            fehler = Session.text(error)
        }
        await load()
    }

    private func senden() async {
        let t = sauber
        guard !t.isEmpty else { return }
        await wunschSchicken { try await session.client.wish(title: t) }
    }

    /// Genau diesen Titel wünschen — mit TMDb-Kennung.
    private func wuenschen(_ v: WunschVorschlag) async {
        await wunschSchicken { try await session.client.wish(vorschlag: v) }
    }

    private func wunschSchicken(_ anfrage: () async throws -> Wish) async {
        fehler = nil
        meldung = nil
        schonDa = nil
        do {
            let w = try await anfrage()
            titel = ""
            if vorschlaege != nil { vorschlaege = [] }
            // Neu, schon eigen oder angeschlossen — wie im Browser.
            meldung = w.rueckmeldung
        } catch let e as BobcineError where e.schonDaItemId != nil {
            // Steht schon in der Bibliothek: „Ansehen" statt eines Fehlers.
            schonDa = (e.schonDaItemId ?? "", e.errorDescription ?? "")
        } catch {
            fehler = Session.text(error)
        }
        await load()
    }
}

/// Ein gewünschter Titel: Poster, Name, je eine Zeile für „2022 · Serie",
/// „S1: 4–24 · 21 Folgen" und von wem, rechts der Stand. Was OK tut
/// („Löschen", „Ansehen"), steht nur an der Zeile im Fokus — in jeder Zeile
/// las es sich wie ein zweiter Stand.
private struct TVWunschZeile: View {
    let gruppe: WunschGruppe
    let mitNamen: Bool
    let tut: String?
    @Environment(\.isFocused) private var imFokus

    private var istSerie: Bool {
        gruppe.art == "series" || gruppe.wuensche.contains { ($0.staffel ?? 0) > 0 }
    }

    var body: some View {
        HStack(spacing: 24) {
            TVWunschPoster(pfad: gruppe.poster, serie: istSerie)
            VStack(alignment: .leading, spacing: 4) {
                Text(verbatim: gruppe.titel).font(.body).lineLimit(1)
                ForEach(zeilen, id: \.self) { zeile in
                    Text(verbatim: zeile).font(.callout).foregroundStyle(Theme.label2).lineLimit(1)
                }
            }
            Spacer(minLength: 12)
            if imFokus, let tut {
                Text(verbatim: tut).font(.callout).foregroundStyle(Theme.label2).lineLimit(1)
            }
            Text(verbatim: gruppe.zustandText)
                .font(.callout.weight(.semibold))
                .foregroundStyle(farbe)
                .lineLimit(1)
                .padding(.horizontal, 16).padding(.vertical, 6)
                .background(Capsule().fill(farbe.opacity(0.16)))
        }
        .padding(.horizontal, 24)
        .padding(.vertical, 14)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var zeilen: [String] {
        var art = ""
        if istSerie { art = String(localized: "Serie", bundle: .bobcine, locale: .bobcine) }
        else if gruppe.art != nil { art = String(localized: "Film", bundle: .bobcine, locale: .bobcine) }
        let jahr = gruppe.jahr.flatMap { $0 > 0 ? String($0) : nil } ?? ""
        let folgen: Int = gruppe.folgen
        return [
            [jahr, art].filter { !$0.isEmpty }.joined(separator: " · "),
            [gruppe.umfang, folgen > 1 ? String(localized: "\(folgen) Folgen", bundle: .bobcine, locale: .bobcine) : ""]
                .filter { !$0.isEmpty }.joined(separator: " · "),
            mitNamen ? von : "",
        ].filter { !$0.isEmpty }
    }

    /// „von Mia, Tom" — jeder Name einmal.
    private var von: String {
        var namen: [String] = []
        for name in gruppe.wuensche.flatMap({ [$0.by] + ($0.auch ?? []) }) where !name.isEmpty && !namen.contains(name) {
            namen.append(name)
        }
        guard !namen.isEmpty else { return "" }
        return String(localized: "von \(namen.joined(separator: ", "))", bundle: .bobcine, locale: .bobcine)
    }

    private var farbe: Color {
        switch gruppe.zustand {
        case "working": Theme.accent
        case "done": Theme.good
        case "declined": Theme.bad
        default: Theme.label2
        }
    }
}

/// Das kleine Poster eines gewünschten Titels. Ohne Bild ein Film- oder
/// Fernseher-Symbol statt einer leeren Fläche.
struct TVWunschPoster: View {
    @Environment(Session.self) private var session
    let pfad: String?
    var serie = false
    var breite: CGFloat = 64
    @State private var url: URL?

    var body: some View {
        RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Theme.fill)
            .overlay { Image(systemName: serie ? "tv" : "film").font(.callout).foregroundStyle(Theme.label3) }
            .overlay { if let url { MedienBild(url: url) } }
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .frame(width: breite, height: breite * 1.5)
            .accessibilityHidden(true)
            .task(id: pfad) { url = await session.client.wunschPosterURL(pfad: pfad) }
    }
}
