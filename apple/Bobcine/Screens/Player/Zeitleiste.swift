// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if os(iOS)
import SwiftUI
import BobcineKit

/// Die Zeitleiste der eigenen Steuerung: ziehbar, mit dem Vorschaubild
/// über dem Finger, wenn der Server Vorschaubilder hat (`Vorschaubilder`),
/// sonst nur mit der Zeit. Erst beim Loslassen springt der Film — wie im
/// Browser (`.pl-bar`). Ein Tipp auf die Leiste springt sofort.
struct Zeitleiste: View {
    let dauer: Double
    let stelle: Double
    let vorschau: Vorschaubilder?
    /// Wohin gerade gezogen wird (Sekunden); nil, solange niemand zieht.
    /// Liegt beim Player, damit die Steuerung dabei sichtbar bleibt.
    @Binding var ziel: Double?
    let springe: (Double) -> Void
    /// VoiceOver: hinauf/hinunter wischen springt 10 s.
    let schritt: (Double) -> Void

    private let hoehe: CGFloat = 32

    var body: some View {
        GeometryReader { geo in
            let breite = max(1, geo.size.width)
            let x = breite * anteil
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(Color.white.opacity(0.28))
                    .frame(height: dicke)
                Capsule()
                    .fill(Color.white)
                    .frame(width: max(dicke, x), height: dicke)
                Circle()
                    .fill(Color.white)
                    .frame(width: knopf, height: knopf)
                    .shadow(color: .black.opacity(0.35), radius: 3)
                    .offset(x: x - knopf / 2)
                if let ziel {
                    blase(bei: ziel)
                        .position(x: min(max(blasenBreite / 2, x), breite - blasenBreite / 2),
                                  y: blasenY)
                }
            }
            .frame(width: breite, height: hoehe)
            .contentShape(Rectangle())
            .gesture(ziehen(breite: breite))
            .animation(.easeOut(duration: 0.15), value: ziel == nil)
        }
        .frame(height: hoehe)
        .accessibilityElement()
        .accessibilityLabel(Text("Wiedergabeposition"))
        .accessibilityValue(Text(barrierefreiWert))
        .accessibilityAdjustableAction { richtung in
            switch richtung {
            case .increment: schritt(10)
            case .decrement: schritt(-10)
            @unknown default: break
            }
        }
        .accessibilityIdentifier("zeitleiste")
    }

    private var anteil: Double {
        guard dauer > 0 else { return 0 }
        let sekunden = ziel ?? stelle
        return min(1, max(0, sekunden / dauer))
    }

    private var dicke: CGFloat { ziel == nil ? 4 : 8 }
    private var knopf: CGFloat { ziel == nil ? 14 : 22 }
    private var blasenBreite: CGFloat { vorschau == nil ? 80 : 160 }
    /// Mitte der Blase über der Leiste.
    private var blasenY: CGFloat { vorschau == nil ? -18 : -66 }

    private var barrierefreiWert: String {
        let jetzt = Playback.clock(stelle)
        guard dauer > 0 else { return jetzt }
        let gesamt = Playback.clock(dauer)
        return String(localized: "\(jetzt) von \(gesamt)", bundle: .bobcine, locale: .bobcine)
    }

    private func ziehen(breite: CGFloat) -> some Gesture {
        DragGesture(minimumDistance: 0)
            .onChanged { wert in
                guard dauer > 0 else { return }
                if ziel == nil { vorschau?.vorladen(bei: stelle) }
                let teil = min(1, max(0, wert.location.x / breite))
                ziel = teil * dauer
            }
            .onEnded { _ in
                if let ziel { springe(ziel) }
                ziel = nil
            }
    }

    /// Über dem Finger: das Vorschaubild (wenn es welche gibt) und die Zeit.
    private func blase(bei sekunden: Double) -> some View {
        VStack(spacing: 6) {
            if let vorschau {
                vorschauBild(vorschau, bei: sekunden)
            }
            Text(verbatim: Playback.clock(sekunden))
                .font(.footnote.monospacedDigit().weight(.semibold))
                .foregroundStyle(.white)
                .padding(.horizontal, 8).padding(.vertical, 3)
                .background(Capsule().fill(.black.opacity(0.6)))
        }
        .allowsHitTesting(false)
        .transition(.opacity)
    }

    private func vorschauBild(_ vorschau: Vorschaubilder, bei sekunden: Double) -> some View {
        Group {
            if let bild = vorschau.bild(bei: sekunden) {
                Image(decorative: bild, scale: 1)
                    .resizable()
                    .aspectRatio(contentMode: .fit)
            } else {
                Color.black.opacity(0.6)
            }
        }
        .frame(width: 160, height: 90)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(Color.white.opacity(0.7)))
        .shadow(color: .black.opacity(0.5), radius: 8)
    }
}
#endif
