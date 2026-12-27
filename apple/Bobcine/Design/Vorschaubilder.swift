// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import ImageIO
import BobcineKit

// Vorschaubilder beim Spulen (Trickplay).
//
// Der Server legt je Datei ein paar Blätter an, auf jedem ein Raster aus
// kleinen Bildern — eins alle zehn Sekunden. Wer spult, sieht so, wo er
// landet, bevor er loslässt. Welches Bild an welcher Stelle liegt, rechnet
// `Trickplay.kachel` in BobcineKit aus; hier werden die Blätter geladen und
// die Kachel ausgeschnitten.
//
// Auf iPhone, iPad und Mac zeigt die Zeitleiste der eigenen Steuerung das Bild
// über dem Finger oder Zeiger (Screens/Player/Zeitleiste.swift). Auf dem
// Fernseher eine eigene Spulleiste für die Siri Remote (BobcineTV/TVSpulen.swift).

/// Lädt die Blätter einer Datei und schneidet Kacheln daraus.
@MainActor
@Observable
final class Vorschaubilder {
    let info: Trickplay
    private let client: APIClient
    private let fileId: String
    private(set) var blaetter: [Int: CGImage] = [:]
    @ObservationIgnored private var laufend: Set<Int> = []

    init(client: APIClient, fileId: String, info: Trickplay) {
        self.client = client
        self.fileId = fileId
        self.info = info
    }

    /// Das Bild für diese Stelle. Ist sein Blatt noch nicht da, wird es
    /// geholt, und bis dahin gibt es keins.
    func bild(bei sekunden: Double) -> CGImage? {
        guard let k = info.kachel(bei: sekunden) else { return nil }
        guard let blatt = blaetter[k.blatt] else {
            laden(k.blatt)
            return nil
        }
        return blatt.cropping(to: CGRect(x: k.x, y: k.y, width: k.breite, height: k.hoehe))
    }

    /// Die Blätter um diese Stelle schon einmal holen — beim Öffnen der
    /// Leiste, damit das erste Bild nicht auf sich warten lässt.
    func vorladen(bei sekunden: Double) {
        guard let k = info.kachel(bei: sekunden) else { return }
        laden(k.blatt)
    }

    private func laden(_ nr: Int) {
        guard blaetter[nr] == nil, !laufend.contains(nr) else { return }
        laufend.insert(nr)
        Task { [weak self, client, fileId] in
            let daten = try? await client.trickplayBlatt(fileId: fileId, nr: nr)
            guard let self else { return }
            self.laufend.remove(nr)
            if let daten, let bild = Self.bild(aus: daten) { self.blaetter[nr] = bild }
        }
    }

    nonisolated static func bild(aus daten: Data) -> CGImage? {
        guard let quelle = CGImageSourceCreateWithData(daten as CFData, nil) else { return nil }
        return CGImageSourceCreateImageAtIndex(quelle, 0, nil)
    }
}


