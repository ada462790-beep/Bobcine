// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import AVKit
import BobcineKit

// Die eigene Steuerung des Players auf iPhone, iPad und Mac — Aufbau, Verhalten
// und Texte wie im Browser (viewPlayer, showChrome in app.js):
//
// - oben: Schliessen, Titel (bei Folgen „S1 F3 · Name", darunter die
//   Serie), rechts Gemeinsam schauen, Chromecast, AirPlay, Bild-in-Bild;
// - in der Mitte: 10 s zurück, Abspielen/Pause, 10 s vor;
// - unten: im Querformat die Lautstärke, rechts Nächste Folge, Folgen,
//   Untertitel, Ton, Qualität, Tempo; darunter die Zeitleiste und die
//   verstrichene und verbleibende Zeit.
//
// Ein Tipp aufs Bild blendet sie ein oder aus, ein Doppeltipp links oder
// rechts springt 10 s. Solange der Film läuft, tritt sie nach dreieinhalb
// Sekunden ohne Berührung zurück — nicht bei Pause, offenem Feld, beim
// Ziehen der Zeitleiste und nicht mit VoiceOver. „Vorspann überspringen",
// „Als Nächstes" und die Untertitel bleiben auch ohne Steuerung im Bild;
// die Untertitel rücken hoch, solange die Steuerung da ist.
//
// Am Mac holt der Zeiger die Steuerung, ein Klick auch; Titel und Schliessen
// hat dort das Fenster, die Lautstärke gilt nur für diesen Player.

/// Wovon das Ausblenden abhängt — ändert sich etwas, beginnt es neu.
struct AusblendeStand: Equatable {
    let an: Bool
    let spielt: Bool
    let feldOffen: Bool
    let zieht: Bool
    let beruehrt: Int
    let voiceOver: Bool
}

/// Die Anzeige nach einem Doppeltipp: wie weit insgesamt gesprungen wurde.
struct Sprung: Equatable {
    /// Von wo aus gezählt wird — die Stelle beim ersten Tipp.
    let basis: Double
    let betrag: Double
    /// Zählt die Tipps; die Anzeige verschwindet kurz nach dem letzten.
    let nr: Int
}

extension PlayerView {

    // MARK: - Masse

    /// Wie hoch die untere Leiste über dem sicheren Rand reicht.
    private var untenHoehe: CGFloat { 104 }

    // MARK: - Aufbau

    @ViewBuilder
    func steuerung(_ playback: Playback) -> some View {
        ZStack {
            tippFlaeche
            GeometryReader { geo in
                let breit = geo.size.width > geo.size.height
                ZStack {
                    untertitel(playback)
                    if takt.extern {
                        airPlayHinweis
                    }
                    // Ausgeblendet ist die Steuerung ganz weg — auch für
                    // VoiceOver (mit VoiceOver blendet sie gar nicht aus).
                    if showInfo {
                        abdunkeln
                            .transition(.opacity)
                        leisten(playback, breit: breit)
                            .transition(.opacity)
                            .simultaneousGesture(TapGesture().onEnded { beruehrt += 1 })
                        if playback.durchgereicht, takt.tonUeberAirPlay {
                            nurTonHinweis
                        }
                    }
                    sprungAnzeige
                    if feld == nil {
                        rechtsUnten(playback)
                    }
                    if let art = feld {
                        feldAnzeige(art, playback: playback, breit: breit)
                    }
                }
            }
        }
        #if os(macOS)
        .onContinuousHover { zustand in
            if case .active(let ort) = zustand { zeigerBewegt(ort) }
        }
        #endif
        .animation(.easeInOut(duration: 0.25), value: showInfo)
        .animation(.easeInOut(duration: 0.2), value: playback.imVorspann)
    }

    /// Unter allem: Tipp und Doppeltipp aufs Bild, zwei Finger zum Füllen.
    private var tippFlaeche: some View {
        GeometryReader { geo in
            Color.clear
                .contentShape(Rectangle())
                #if os(macOS)
                .onTapGesture { klick() }
                #else
                .onTapGesture(count: 2) { ort in
                    doppeltipp(bei: ort.x, breite: geo.size.width)
                }
                .onTapGesture(count: 1) { _ in
                    steuerungUmschalten()
                }
                .gesture(MagnifyGesture().onEnded { wert in
                    withAnimation(.easeInOut(duration: 0.25)) { fuellen = wert.magnification > 1 }
                })
                #endif
        }
        .ignoresSafeArea()
        .accessibilityHidden(true)
    }

    /// Oben und unten dunkler, damit die weisse Schrift auf hellem Bild lesbar bleibt.
    private var abdunkeln: some View {
        VStack(spacing: 0) {
            LinearGradient(colors: [.black.opacity(0.75), .black.opacity(0.35), .clear],
                           startPoint: .top, endPoint: .bottom)
                // Höchstens so hoch — im Querformat am iPhone (390 pt) wären
                // beide Verläufe zusammen sonst höher als der Bildschirm, und
                // die Steuerung rutschte unten hinaus.
                .frame(maxHeight: 170)
                .layoutPriority(1)
            Spacer(minLength: 0)
            LinearGradient(colors: [.clear, .black.opacity(0.45), .black.opacity(0.85)],
                           startPoint: .top, endPoint: .bottom)
                .frame(maxHeight: 260)
                .layoutPriority(1)
        }
        .ignoresSafeArea()
        .allowsHitTesting(false)
    }

    private func leisten(_ playback: Playback, breit: Bool) -> some View {
        VStack(spacing: 0) {
            obereLeiste(playback)
                .opacity(nichtBeimZiehen)
            Spacer(minLength: 0)
            mitte(breit: breit)
                .opacity(nichtBeimZiehen)
            Spacer(minLength: 0)
            untereLeiste(playback, breit: breit)
        }
        .animation(.easeOut(duration: 0.15), value: ziel == nil)
        .foregroundStyle(.white)
        // Grössere Schrift ja, aber nicht so gross, dass die Knöpfe
        // übereinanderliegen.
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }

    // MARK: Oben

    /// Beim Ziehen der Zeitleiste tritt alles andere zurück — das
    /// Vorschaubild soll frei stehen.
    private var nichtBeimZiehen: Double { ziel == nil ? 1 : 0 }

    private func obereLeiste(_ playback: Playback) -> some View {
        HStack(spacing: 10) {
            #if os(macOS)
            if playback.isTranscoding { umgewandelt }
            #else
            symbol("xmark", hilfe: String(localized: "Player schliessen", bundle: .bobcine, locale: .bobcine),
                   aktiv: false) { close() }
                .accessibilityIdentifier("player-schliessen")
            titelBlock(playback)
            #endif
            Spacer(minLength: 4)
            ZusammenKnopf(playback: playback, tafel: $zusammenTafel)
            #if canImport(GoogleCast)
            castSymbol(playback)
            #endif
            routenKnopf
                .frame(width: 40, height: 40)
                .background(Circle().fill(.black.opacity(0.45)))
            if bildImBild.moeglich || bildImBild.aktiv {
                symbol(bildImBildSymbol, hilfe: String(localized: "Bild im Bild", bundle: .bobcine, locale: .bobcine),
                       aktiv: bildImBild.aktiv) { bildImBild.umschalten() }
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 8)
    }

    private var routenKnopf: RoutenKnopf {
        #if os(macOS)
        RoutenKnopf(player: playback?.player)
        #else
        RoutenKnopf()
        #endif
    }

    private var umgewandelt: some View {
        Text("wird umgewandelt")
            .font(.caption.weight(.medium))
            .foregroundStyle(Theme.accent)
            .lineLimit(1)
    }

    private var bildImBildSymbol: String { bildImBild.aktiv ? "pip.exit" : "pip.enter" }

    private func titelBlock(_ playback: Playback) -> some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(verbatim: titelZeile(playback))
                .font(.headline)
                .lineLimit(1)
            if let unter = unterZeile(playback) {
                Text(verbatim: unter)
                    .font(.subheadline)
                    .foregroundStyle(.white.opacity(0.72))
                    .lineLimit(1)
            }
            if playback.isTranscoding { umgewandelt }
        }
        .accessibilityElement(children: .combine)
    }

    /// „S1 F3 · Name" bei Folgen, sonst der Titel.
    func titelZeile(_ playback: Playback) -> String {
        let laufend = playback.item ?? item
        if laufend.kind == "episode", let kurz = laufend.folgenKurz {
            return kurz + " · " + laufend.title
        }
        return laufend.title
    }

    /// Bei Folgen die Serie, bei einem Film in Teilen „Teil 2 von 3".
    func unterZeile(_ playback: Playback) -> String? {
        let laufend = playback.item ?? item
        if laufend.kind == "episode", let serie = laufend.seriesTitle, !serie.isEmpty {
            return serie
        }
        return playback.teilBeschriftung
    }

    // MARK: Mitte

    private func mitte(breit: Bool) -> some View {
        HStack(spacing: breit ? 64 : 40) {
            grosserKnopf("gobackward.10", groesse: 58,
                         hilfe: String(localized: "10 Sekunden zurück", bundle: .bobcine, locale: .bobcine)) {
                playback?.skip(-10)
            }
            abspielKnopf
            grosserKnopf("goforward.10", groesse: 58,
                         hilfe: String(localized: "10 Sekunden vor", bundle: .bobcine, locale: .bobcine)) {
                playback?.skip(10)
            }
        }
    }

    private var abspielKnopf: some View {
        Button {
            playback?.togglePlay()
        } label: {
            ZStack {
                // Fest und dunkel, nicht Material: das nähme die Farbe des
                // Bildes an und wäre über hellen Szenen kaum lesbar.
                Circle().fill(Color.black.opacity(0.55))
                Circle().strokeBorder(Color.white.opacity(0.18))
                if takt.wartet {
                    ProgressView().controlSize(.large).tint(.white)
                } else {
                    Image(systemName: abspielSymbol)
                        .font(.system(size: 32, weight: .semibold))
                        .foregroundStyle(.white)
                }
            }
            .frame(width: 78, height: 78)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text(abspielName))
        .accessibilityIdentifier("player-abspielen")
    }

    private var abspielSymbol: String { takt.spielt ? "pause.fill" : "play.fill" }

    private var abspielName: String {
        if takt.spielt { return String(localized: "Pause", bundle: .bobcine, locale: .bobcine) }
        return String(localized: "Abspielen", bundle: .bobcine, locale: .bobcine)
    }

    private func grosserKnopf(_ name: String, groesse: CGFloat, hilfe: String,
                              action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: name)
                .font(.system(size: 24, weight: .semibold))
                .foregroundStyle(.white)
                .frame(width: groesse, height: groesse)
                .background(Circle().fill(.black.opacity(0.5)))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text(hilfe))
        .accessibilityIdentifier(name == "goforward.10" ? "player-vor" : "player-zurueck")
    }

    // MARK: Unten

    private func untereLeiste(_ playback: Playback, breit: Bool) -> some View {
        VStack(spacing: 4) {
            HStack(spacing: 10) {
                if breit {
                    lautstaerke
                }
                Spacer(minLength: 0)
                knoepfe(playback, breit: breit)
            }
            .opacity(nichtBeimZiehen)
            Zeitleiste(dauer: playback.duration, stelle: takt.stelle, vorschau: vorschau,
                       ziel: $ziel,
                       springe: { playback.seek(to: $0) },
                       schritt: { playback.skip($0) })
            zeiten(playback)
        }
        .padding(.horizontal, breit ? 24 : 16)
        .padding(.bottom, 6)
    }

    #if os(macOS)
    /// Links unten: stumm und lauter oder leiser — für diesen Player.
    private var lautstaerke: some View {
        HStack(spacing: 8) {
            symbol(laut == 0 ? "speaker.slash.fill" : "speaker.wave.2.fill",
                   hilfe: laut == 0 ? String(localized: "Ton an", bundle: .bobcine, locale: .bobcine)
                                    : String(localized: "Stumm", bundle: .bobcine, locale: .bobcine),
                   aktiv: false) {
                if laut == 0 { laut = lautVorher } else { lautVorher = laut; laut = 0 }
            }
            Slider(value: $laut, in: 0...1)
                .controlSize(.small)
                .tint(.white)
                .frame(width: 110)
                .accessibilityLabel(Text("Lautstärke"))
        }
        .onChange(of: laut) { _, neu in playback?.player?.volume = neu }
    }
    #else
    /// Im Querformat links unten: Lautsprecher und der Regler des Systems.
    private var lautstaerke: some View {
        HStack(spacing: 8) {
            Image(systemName: "speaker.wave.2.fill")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.white.opacity(0.85))
                .accessibilityHidden(true)
            LautstaerkeRegler()
                .frame(width: 140, height: 34)
                .accessibilityLabel(Text("Lautstärke"))
        }
    }
    #endif

    private func zeiten(_ playback: Playback) -> some View {
        let jetzt = ziel ?? takt.stelle
        let rest = max(0, playback.duration - jetzt)
        return HStack {
            Text(verbatim: Playback.clock(jetzt))
            Spacer()
            if playback.duration > 0 {
                Text(verbatim: "−" + Playback.clock(rest))
            }
        }
        .font(.zeile(.footnote, .medium).monospacedDigit())
        .foregroundStyle(.white.opacity(0.85))
        .accessibilityHidden(true)
    }

    /// Die Knöpfe rechts über der Zeitleiste, in der Reihenfolge des Browsers.
    private func knoepfe(_ playback: Playback, breit: Bool) -> some View {
        HStack(spacing: 10) {
            // Bei Folgen: „Nächste Folge" und das Folgen-Feld. Offline weiss
            // nur der Server, welche Folge danach kommt.
            if playback.item?.kind == "episode", !playback.spieltOffline {
                naechsteFolgeKnopf(breit: breit)
                symbol("list.bullet", hilfe: String(localized: "Folgen", bundle: .bobcine, locale: .bobcine),
                       aktiv: feld == .folgen) {
                    folgenOeffnen(playback)
                }
                .accessibilityIdentifier("player-folgen")
            }
            if session.verwaltungHier, playback.kannVorspannMarkieren {
                symbol("scissors", hilfe: String(localized: "Vorspann markieren", bundle: .bobcine, locale: .bobcine),
                       aktiv: playback.introMarke != nil) {
                    oeffne(.vorspann)
                }
            }
            if !playback.textspuren.isEmpty || untertitelSuchbar(playback) {
                symbol("captions.bubble", hilfe: String(localized: "Untertitel", bundle: .bobcine, locale: .bobcine),
                       aktiv: playback.untertitelSpur != nil || feld == .untertitel) {
                    oeffne(.untertitel)
                }
                .accessibilityIdentifier("player-untertitel")
            }
            if playback.tonspuren.count > 1 {
                symbol("waveform", hilfe: String(localized: "Ton", bundle: .bobcine, locale: .bobcine),
                       aktiv: feld == .ton) {
                    oeffne(.ton)
                }
                .accessibilityIdentifier("player-ton")
            }
            // Offline spielt die Datei, wie sie ist.
            if !playback.spieltOffline {
                symbol("gearshape", hilfe: String(localized: "Qualität", bundle: .bobcine, locale: .bobcine),
                       aktiv: playback.stufeWirksam != Qualitaet.auto || feld == .qualitaet) {
                    oeffne(.qualitaet)
                }
                .accessibilityIdentifier("player-qualitaet")
            }
            tempoKnopf
        }
    }

    @ViewBuilder
    private func naechsteFolgeKnopf(breit: Bool) -> some View {
        let name = String(localized: "Nächste Folge", bundle: .bobcine, locale: .bobcine)
        if breit {
            Button {
                Task { await naechsteFolge() }
            } label: {
                Label(name, systemImage: "forward.end.fill")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.white)
                    .lineLimit(1)
                    .padding(.horizontal, 14)
                    .frame(height: 40)
                    .background(Capsule().fill(.black.opacity(0.45)))
            }
            .buttonStyle(.plain)
        } else {
            symbol("forward.end.fill", hilfe: name, aktiv: false) {
                Task { await naechsteFolge() }
            }
        }
    }

    private var tempoKnopf: some View {
        let name = String(localized: "Wiedergabetempo: \(Wiedergabetempo.name(tempo))", bundle: .bobcine, locale: .bobcine)
        return Button {
            oeffne(.tempo)
        } label: {
            Text(verbatim: Wiedergabetempo.zahl(tempo))
                .font(.subheadline.weight(.semibold).monospacedDigit())
                .foregroundStyle(.white)
                .lineLimit(1)
                .padding(.horizontal, 10)
                .frame(minWidth: 40, minHeight: 40)
                .background(Capsule().fill(tempoHintergrund))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text(name))
        .accessibilityIdentifier("player-tempo")
    }

    private var tempoHintergrund: Color {
        if tempo != 1 || feld == .tempo { return Theme.accent.opacity(0.75) }
        return .black.opacity(0.5)
    }

    // MARK: - Über dem Bild, auch ohne Steuerung

    /// Die Untertitel: immer im Bild, über der Steuerung, wenn sie da ist.
    @ViewBuilder
    private func untertitel(_ playback: Playback) -> some View {
        if let text = playback.untertitelText {
            VStack {
                Spacer()
                UntertitelText(text: text, stil: UntertitelStil(prefs: session.me?.prefs))
                    .padding(.bottom, untertitelAbstand)
                    .padding(.horizontal, 40)
            }
            .allowsHitTesting(false)
        }
    }

    private var untertitelAbstand: CGFloat { showInfo ? untenHoehe + 8 : 20 }

    /// Rechts unten: „Als Nächstes" im Abspann, „Vorspann überspringen" und
    /// das Angebot, auf dem verbundenen Chromecast weiterzuschauen.
    private func rechtsUnten(_ playback: Playback) -> some View {
        VStack(alignment: .trailing, spacing: 12) {
            Spacer()
            if let folge, folge.imAbspann, folge.naechster != nil {
                UpNextCard(folge: folge, kompakt: true)
            }
            if playback.imVorspann {
                Button {
                    playback.vorspannUeberspringen()
                } label: {
                    Label("Vorspann überspringen", systemImage: "forward.fill")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(.black)
                        .padding(.horizontal, 16).padding(.vertical, 10)
                        .background(Capsule().fill(.white))
                }
                .buttonStyle(.plain)
                .transition(.opacity)
            }
            #if canImport(GoogleCast)
            castAngebot(playback)
            #endif
        }
        .padding(.trailing, 20)
        .padding(.bottom, rechtsUntenAbstand)
        .frame(maxWidth: .infinity, alignment: .trailing)
    }

    private var rechtsUntenAbstand: CGFloat { showInfo ? untenHoehe + 12 : 24 }

    #if canImport(GoogleCast)
    /// Schon mit einem Chromecast verbunden, als der Player aufging.
    @ViewBuilder
    private func castAngebot(_ playback: Playback) -> some View {
        if Chromecast.shared.verbunden, Chromecast.shared.laufend == nil,
           case .im? = castBasis, !playback.spieltOffline {
            Button {
                Task { await aufChromecast(playback) }
            } label: {
                Label("Auf \(Chromecast.shared.geraet ?? String(localized: "Chromecast", bundle: .bobcine, locale: .bobcine)) abspielen",
                      systemImage: "tv")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.black)
                    .padding(.horizontal, 16).padding(.vertical, 10)
                    .background(Capsule().fill(.white))
            }
            .buttonStyle(.plain)
            .transition(.opacity)
        }
    }
    #endif

    /// Läuft das Bild über AirPlay, bleibt hier nur ein Hinweis.
    private var airPlayHinweis: some View {
        VStack(spacing: 12) {
            Image(systemName: "airplayvideo")
                .font(.system(size: 44, weight: .regular))
            Text("Läuft über AirPlay")
                .font(.headline)
        }
        .foregroundStyle(.white.opacity(0.8))
        .offset(y: -90)
        .allowsHitTesting(false)
    }

    /// Über die Durchreiche (`Playback.durchgereicht`) findet ein Fernseher
    /// den Film nicht; das Bild bleibt auf diesem Gerät.
    private var nurTonHinweis: some View {
        Text("Von unterwegs kommt über AirPlay nur der Ton. Fürs Bild den Bildschirm synchronisieren (Kontrollzentrum).")
            .font(.footnote.weight(.medium))
            .multilineTextAlignment(.center)
            .foregroundStyle(.white)
            .padding(.horizontal, 14).padding(.vertical, 9)
            .background(RoundedRectangle(cornerRadius: 10).fill(.black.opacity(0.6)))
            .frame(maxWidth: 420)
            .offset(y: 92)
            .allowsHitTesting(false)
    }

    /// Nach einem Doppeltipp: „−20 s" links bzw. „+20 s" rechts.
    @ViewBuilder
    private var sprungAnzeige: some View {
        if let sprung {
            HStack {
                if sprung.betrag > 0 { Spacer() }
                sprungBlase(sprung)
                if sprung.betrag < 0 { Spacer() }
            }
            .padding(.horizontal, 48)
            .allowsHitTesting(false)
            .transition(.opacity)
        }
    }

    private func sprungBlase(_ sprung: Sprung) -> some View {
        let zurueck = sprung.betrag < 0
        let vorzeichen = zurueck ? "−" : "+"
        let zahl = Int(abs(sprung.betrag))
        return VStack(spacing: 4) {
            Image(systemName: zurueck ? "gobackward" : "goforward")
                .font(.system(size: 26, weight: .semibold))
            Text(verbatim: "\(vorzeichen)\(zahl) s")
                .font(.subheadline.weight(.semibold).monospacedDigit())
        }
        .foregroundStyle(.white)
        .frame(width: 96, height: 96)
        .background(Circle().fill(.black.opacity(0.45)))
    }

    // MARK: - Die Felder

    /// Ein offenes Feld (Untertitel, Ton, Qualität, Tempo, Folgen, Vorspann):
    /// hochkant über der unteren Leiste, quer am rechten Rand. Ein Tipp
    /// daneben schliesst es.
    @ViewBuilder
    private func feldAnzeige(_ art: SpurenFeld.Art, playback: Playback, breit: Bool) -> some View {
        Color.black.opacity(0.001)
            .ignoresSafeArea()
            .onTapGesture { feldZu() }
        VStack {
            if breit {
                Spacer(minLength: 0)
            } else {
                Spacer(minLength: 60)
            }
            HStack {
                Spacer(minLength: 0)
                feldInhalt(art, playback: playback)
            }
            if breit {
                Spacer(minLength: 0)
            }
        }
        .padding(.trailing, 16)
        .padding(.leading, 16)
        .padding(.top, 12)
        .padding(.bottom, breit ? 12 : untenHoehe + 6)
        .transition(.move(edge: .trailing).combined(with: .opacity))
    }

    @ViewBuilder
    private func feldInhalt(_ art: SpurenFeld.Art, playback: Playback) -> some View {
        if art == .folgen, let folgenwahl, let folge {
            FolgenFeld(wahl: folgenwahl, laufend: playback.item?.id,
                       schliessen: { feldZu() },
                       waehle: { ziel in Task { await folge.springe(zu: ziel) } })
        } else {
            SpurenFeld(art: art, playback: playback, istAdmin: session.verwaltungHier,
                       schliessen: { feldZu() },
                       verwaltet: { arbeit in await verwaltet(arbeit) },
                       untertitelSuchen: untertitelSuchAktion(playback),
                       tempo: tempo,
                       tempoWaehlen: { tempoSetzen($0) })
        }
    }

    private func feldZu() {
        withAnimation(.easeOut(duration: 0.15)) { feld = nil }
    }

    // MARK: - Verhalten

    #if os(macOS)
    /// Der Zeiger bewegt sich: Steuerung zeigen und stehen lassen. Höchstens
    /// zweimal in der Sekunde — jede Bewegung einzeln wäre Arbeit für nichts.
    private func zeigerBewegt(_ ort: CGPoint) {
        guard ort != zeigerOrt else { return }
        zeigerOrt = ort
        let jetzt = Date()
        guard jetzt.timeIntervalSince(zeigerZeit) > 0.5 else { return }
        zeigerZeit = jetzt
        klick(nurZeigen: true)
    }

    /// Ein Klick ins Bild: ein offenes Feld schliessen, sonst die Steuerung holen.
    private func klick(nurZeigen: Bool = false) {
        if !nurZeigen, feld != nil { feldZu(); return }
        if !showInfo { withAnimation(.easeOut(duration: 0.15)) { showInfo = true } }
        beruehrt += 1
    }
    #endif

    func steuerungUmschalten() {
        if feld != nil {
            feldZu()
            return
        }
        withAnimation(.easeInOut(duration: 0.2)) { showInfo.toggle() }
        beruehrt += 1
    }

    /// Doppeltipp: links 10 s zurück, rechts 10 s vor — mehrmals hintereinander
    /// zählt zusammen. In der Mitte wie ein einfacher Tipp.
    func doppeltipp(bei x: CGFloat, breite: CGFloat) {
        guard let playback, breite > 0 else { return }
        let richtung: Double
        if x < breite * 0.38 {
            richtung = -10
        } else if x > breite * 0.62 {
            richtung = 10
        } else {
            steuerungUmschalten()
            return
        }
        var basis = takt.stelle
        var summe = richtung
        if let alt = sprung, (alt.betrag < 0) == (richtung < 0) {
            basis = alt.basis
            summe = alt.betrag + richtung
        }
        let nr = (sprung?.nr ?? 0) + 1
        playback.seek(to: basis + summe)
        withAnimation(.easeOut(duration: 0.12)) {
            sprung = Sprung(basis: basis, betrag: summe, nr: nr)
        }
        beruehrt += 1
    }

    func sprungAusblenden() async {
        guard let nr = sprung?.nr else { return }
        try? await Task.sleep(for: .milliseconds(900))
        if Task.isCancelled || sprung?.nr != nr { return }
        withAnimation(.easeOut(duration: 0.25)) { sprung = nil }
    }

    var ausblendeStand: AusblendeStand {
        AusblendeStand(an: showInfo, spielt: takt.spielt, feldOffen: feld != nil || untertitelSuche || zusammenTafel,
                       zieht: ziel != nil, beruehrt: beruehrt, voiceOver: voiceOver)
    }

    /// Nach dreieinhalb Sekunden ohne Berührung tritt die Steuerung zurück —
    /// nur, solange der Film läuft und nichts offen ist.
    func vielleichtAusblenden() async {
        let stand = ausblendeStand
        guard stand.an, stand.spielt, !stand.feldOffen, !stand.zieht, !stand.voiceOver else { return }
        try? await Task.sleep(for: .milliseconds(ausblendenNach))
        if Task.isCancelled { return }
        withAnimation(.easeOut(duration: 0.35)) { showInfo = false }
        #if os(macOS)
        // Auch der Zeiger verschwindet, bis er sich wieder bewegt.
        NSCursor.setHiddenUntilMouseMoves(true)
        #endif
    }

    /// Wie lange die Steuerung ohne Berührung stehen bleibt: 3,5 s. Im
    /// UI-Test des Simulators (Debug-Bau mit BOBCINE_TEST_SERVER, ohne
    /// Anmeldung mit BOBCINE_TEST_STEUERUNG) 20 s — dort wartet jeder
    /// Schritt, bis die App ruht, oft zehn Sekunden und mehr, und der Tipp
    /// auf einen Knopf landete sonst auf dem leeren Bild.
    private var ausblendenNach: Int {
        #if DEBUG
        let umgebung = ProcessInfo.processInfo.environment
        if umgebung["BOBCINE_TEST_SERVER"] != nil || umgebung["BOBCINE_TEST_STEUERUNG"] != nil { return 20_000 }
        #endif
        return 3500
    }

    func tempoSetzen(_ neu: Float) {
        tempo = neu
        guard let player = playback?.player else { return }
        player.defaultRate = neu
        if player.rate != 0 { player.rate = neu }
        jetztLaeuft.aktualisieren()
    }

    /// Ein neuer Player: beobachten, Tempo übernehmen, Sperrbildschirm.
    func playerUebernehmen() {
        let player = playback?.player
        takt.binde(player)
        jetztLaeuft.binde(player)
        guard let player, let playback else { return }
        #if os(macOS)
        player.volume = laut
        #endif
        player.defaultRate = tempo
        if player.rate != 0, player.rate != tempo { player.rate = tempo }
        jetztLaeuft.befehleAn(playback)
    }

    /// Titel, Serie und Bild für den Sperrbildschirm.
    func jetztLaeuftAngaben() async {
        guard let playback, let laufend = playback.item else { return }
        jetztLaeuft.angaben(titel: titelZeile(playback), untertitel: unterZeile(playback))
        let adresse = await session.client.artworkURL(for: laufend, wide: true, breite: Bildbreite.stufe(600))
        await jetztLaeuft.bildLaden(adresse)
    }

    func steuerungAbbauen() {
        takt.loesen()
        jetztLaeuft.ende()
        bildImBild.abbauen()
    }
}
