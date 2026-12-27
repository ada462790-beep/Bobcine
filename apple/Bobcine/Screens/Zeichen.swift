// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI

/// Das Bobcine-Zeichen als Form: die Filmspule mit fünf Löchern und dem
/// kleinen Dreieck in der Mitte — einfarbig und ohne Kachel dahinter, wie auf
/// Android (`bobcine_zeichen`) und im Browser. Oben links auf der Startseite
/// und in der Seitenleiste; die Farbe kommt von aussen (`fill`), damit es in
/// „Hell" dunkel und in „Dunkel" weiss ist wie die Symbole daneben.
///
/// Gefüllt wird mit `FillStyle(eoFill: true)`: Löcher und Dreieck sind dann
/// ausgespart.
struct BobcineZeichen: Shape {
    func path(in rect: CGRect) -> Path {
        // Gezeichnet auf einem Feld von 24 × 24, mittig eingepasst.
        let s = min(rect.width, rect.height) / 24
        let x0 = rect.midX - 12 * s
        let y0 = rect.midY - 12 * s
        func kreis(_ x: CGFloat, _ y: CGFloat, _ r: CGFloat) -> CGRect {
            CGRect(x: x0 + (x - r) * s, y: y0 + (y - r) * s, width: 2 * r * s, height: 2 * r * s)
        }
        func punkt(_ x: CGFloat, _ y: CGFloat) -> CGPoint {
            CGPoint(x: x0 + x * s, y: y0 + y * s)
        }
        var p = Path()
        p.addEllipse(in: kreis(12, 12, 10.5))
        let loecher: [(CGFloat, CGFloat)] = [(12, 6.17), (17.54, 10.2), (15.43, 16.71), (8.57, 16.71), (6.46, 10.2)]
        for (x, y) in loecher {
            p.addEllipse(in: kreis(x, y, 2.57))
        }
        p.move(to: punkt(11.2, 10.65))
        p.addLine(to: punkt(13.65, 12))
        p.addLine(to: punkt(11.2, 13.35))
        p.closeSubpath()
        return p
    }
}
