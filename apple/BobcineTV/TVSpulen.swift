// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import AVFoundation
import BobcineKit

// Spulen mit Vorschaubild auf dem Fernseher.
//
// Die Leiste von AVKit zeigt beim Spulen nur Bilder aus einer I-Frame-Liste
// im HLS-Strom; eigene Bilder nimmt sie nicht an. Bildlisten nach Art von
// Roku (EXT-X-IMAGES-ONLY mit Kacheln) kennt AVFoundation nicht, und eine
// I-Frame-Liste aus M-JPEG müsste der Server für jede Datei eigens als fMP4
// schreiben — bei einer direkt gespielten Datei gäbe es sie gar nicht.
// Darum eine eigene, schlanke Leiste mit den Vorschaubildern, die der Server
// ohnehin hat (Trickplay: ein Bild alle zehn Sekunden, je hundert auf einem
// Blatt) — dieselben wie auf iPhone, iPad und Mac (Vorschaubilder.swift).
//
// Geöffnet wird sie über „Spulen mit Vorschau" in der Leiste des Players.
// Bedienung mit der Siri Remote: links und rechts (Taste oder Wischen)
// zehn Sekunden, schnell hintereinander immer weiter; Klicken springt an
// die Stelle, Play/Pause springt und spielt, Zurück bricht ab.

struct TVSpulLeiste: View {
    let playback: Playback
    let vorschau: Vorschaubilder
    @Environment(\.dismiss) private var dismiss

    /// Wohin gespult wird, Sekunden in der laufenden Datei.
    @State private var ziel: Double = 0
    /// Wo der Film beim Öffnen stand — dorthin geht „Zurück".
    @State private var start: Double = 0
    @State private var spielteVorher = false
    /// Wie schnell gerade gespult wird: steigt, solange die Schritte rasch
    /// aufeinander folgen.
    @State private var tempo = 0
    @State private var letzterSchritt = Date.distantPast

    /// Die Schrittweiten in Sekunden, von langsam nach schnell.
    private static let schritte: [Double] = [10, 10, 20, 30, 60, 120, 300]

    var body: some View {
        Button {
            springen(abspielen: spielteVorher)
        } label: {
            inhalt
        }
        .buttonStyle(SpulKnopfStil())
        .onMoveCommand { richtung in
            switch richtung {
            case .left: schritt(-1)
            case .right: schritt(1)
            default: break
            }
        }
        .onPlayPauseCommand { springen(abspielen: true) }
        .onExitCommand { abbrechen() }
        .onAppear {
            start = max(0, playback.currentTime)
            ziel = start
            spielteVorher = playback.isPlaying
            playback.player?.pause()
            vorschau.vorladen(bei: start)
        }
        .presentationBackground(.clear)
    }

    private var inhalt: some View {
        ZStack(alignment: .bottom) {
            // Unten fast deckend: Titel, Knöpfe und Zeitleiste des Players
            // schienen sonst durch die eigene Leiste hindurch.
            LinearGradient(stops: [.init(color: .black.opacity(0.15), location: 0),
                                   .init(color: .black.opacity(0.5), location: 0.45),
                                   .init(color: .black.opacity(0.95), location: 0.68),
                                   .init(color: .black.opacity(0.97), location: 1)],
                           startPoint: .top, endPoint: .bottom)
                .ignoresSafeArea()
            VStack(spacing: 28) {
                bild
                leiste
                Text("Links und rechts spulen, Klicken springt, Zurück bricht ab.")
                    .font(.callout)
                    .foregroundStyle(Theme.label2)
            }
            .padding(.horizontal, 90)
            .padding(.bottom, 60)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Spulen")
        .accessibilityValue(Text(verbatim: "\(Playback.clock(ziel)) / \(Playback.clock(playback.duration))"))
    }

    /// Das Vorschaubild der Zielstelle, darunter die Zeit.
    private var bild: some View {
        VStack(spacing: 12) {
            Group {
                if let bild = vorschau.bild(bei: ziel) {
                    Image(decorative: bild, scale: 1)
                        .resizable()
                        .aspectRatio(contentMode: .fit)
                } else {
                    Color.black.opacity(0.6)
                }
            }
            .frame(width: 640, height: 360)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous)
                .strokeBorder(Color.white.opacity(0.7), lineWidth: 2))
            Text(verbatim: Playback.clock(ziel))
                .font(.title2.monospacedDigit().weight(.semibold))
                .foregroundStyle(.white)
        }
    }

    /// Die Zeitleiste: hell bis zur Zielstelle, ein Strich, wo der Film stand.
    private var leiste: some View {
        VStack(spacing: 10) {
            GeometryReader { geo in
                let breite = max(1, geo.size.width)
                ZStack(alignment: .leading) {
                    Capsule().fill(Color.white.opacity(0.25)).frame(height: 10)
                    Capsule().fill(Color.white).frame(width: breite * anteil(ziel), height: 10)
                    Rectangle().fill(Theme.accent)
                        .frame(width: 4, height: 24)
                        .offset(x: breite * anteil(start) - 2)
                }
                .frame(height: 24)
            }
            .frame(height: 24)
            HStack {
                Text(verbatim: Playback.clock(ziel))
                Spacer()
                Text(verbatim: "−" + Playback.clock(max(0, playback.duration - ziel)))
            }
            .font(.callout.monospacedDigit())
            .foregroundStyle(Theme.label2)
        }
    }

    private func anteil(_ sekunden: Double) -> Double {
        guard playback.duration > 0 else { return 0 }
        return min(1, max(0, sekunden / playback.duration))
    }

    // MARK: - Bedienung

    private func schritt(_ richtung: Double) {
        let jetzt = Date()
        tempo = jetzt.timeIntervalSince(letzterSchritt) < 0.45 ? min(tempo + 1, Self.schritte.count - 1) : 0
        letzterSchritt = jetzt
        let obergrenze = playback.duration > 1 ? playback.duration - 1 : max(ziel, 0)
        ziel = min(obergrenze, max(0, ziel + richtung * Self.schritte[tempo]))
        // Das Blatt der nächsten Stellen schon holen.
        vorschau.vorladen(bei: min(obergrenze, max(0, ziel + richtung * 100)))
    }

    private func springen(abspielen: Bool) {
        playback.seek(to: ziel)
        if abspielen { playback.player?.play() }
        dismiss()
    }

    private func abbrechen() {
        if spielteVorher { playback.player?.play() }
        dismiss()
    }
}

/// Die ganze Fläche ist der Knopf — ohne das Anheben und den Rahmen, den
/// tvOS fokussierten Knöpfen sonst gibt.
private struct SpulKnopfStil: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
    }
}
