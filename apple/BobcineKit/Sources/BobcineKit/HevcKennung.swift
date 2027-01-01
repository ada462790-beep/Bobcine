// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

/// HEVC in einer MP4-Datei trägt eine von zwei Kennungen: „hvc1" (die
/// Parameter des Bilds stehen im Kopf der Datei) oder „hev1" (sie dürfen auch
/// im Strom stehen). AVPlayer zeigt nur „hvc1" — bei „hev1" läuft der Ton, und
/// das Bild bleibt schwarz. Viele Dateien heissen nur „hev1", weil das die
/// Vorgabe der Werkzeuge ist; die Parameter stehen trotzdem im Kopf.
///
/// Beim Streamen hilft der Server (HLS mit „hvc1"). Eine heruntergeladene
/// Datei gehört diesem Gerät: Dort genügt es, die vier Buchstaben zu ändern —
/// dasselbe, was FFmpeg mit `-c copy -tag:v hvc1` täte.
enum HevcKennung {
    /// „hev1" als Zahl, wie CoreMedia sie nennt.
    static let hev1: UInt32 = 0x6865_7631

    /// Die Kennung in dieser Datei ändern, wenn es nötig und möglich ist.
    @discardableResult
    static func richten(_ datei: URL) -> Bool {
        guard let griff = try? FileHandle(forUpdating: datei) else { return false }
        defer { try? griff.close() }
        guard let ende = try? griff.seekToEnd() else { return false }
        let stellen = stellen(ende: ende) { ab, anzahl in
            try? griff.seek(toOffset: ab)
            return try? griff.read(upToCount: anzahl)
        }
        for stelle in stellen {
            do {
                try griff.seek(toOffset: stelle)
                try griff.write(contentsOf: Data("hvc1".utf8))
            } catch {
                return false
            }
        }
        return !stellen.isEmpty
    }

    /// Wo in der Datei „hev1" steht und „hvc1" stehen darf. `lesen` liefert
    /// Bytes ab einer Stelle; alles, was nicht wie MP4 aussieht, ergibt nichts.
    static func stellen(ende: UInt64, lesen: (UInt64, Int) -> Data?) -> [UInt64] {
        var treffer: [UInt64] = []
        // Mehr Kästen hat keine ehrliche Datei; eine kaputte soll nicht
        // endlos lesen lassen.
        var schritte = 20_000

        func kaesten(_ ab: UInt64, _ bis: UInt64, _ tun: (String, UInt64, UInt64, UInt64) -> Void) {
            var ort = ab
            while ort < bis, bis - ort >= 8, schritte > 0 {
                schritte -= 1
                guard let kopf = lesen(ort, 16), kopf.count >= 8 else { return }
                let b = [UInt8](kopf)
                var laenge = zahl(b, 0, 4), rand: UInt64 = 8
                if laenge == 1 {
                    guard b.count >= 16 else { return }
                    laenge = zahl(b, 8, 8)
                    rand = 16
                } else if laenge == 0 {
                    laenge = bis - ort
                }
                guard laenge >= rand, laenge <= bis - ort else { return }
                tun(String(decoding: b[4..<8], as: UTF8.self), ort, ort + rand, ort + laenge)
                ort += laenge
            }
        }

        func hinein(_ pfad: ArraySlice<String>, _ ab: UInt64, _ bis: UInt64) {
            guard let naechster = pfad.first else {
                // Im Verzeichnis der Formate: nach Fassung und Anzahl die Einträge.
                guard bis - ab > 8 else { return }
                kaesten(ab + 8, bis) { art, ort, inhalt, schluss in
                    // Die festen Felder eines Bildeintrags: 78 Bytes.
                    guard art == "hev1", schluss - inhalt > 78 else { return }
                    var gut = false
                    kaesten(inhalt + 78, schluss) { kind, _, von, bis in
                        if kind == "hvcC", bis - von >= 23, let c = lesen(von, 23), c.count == 23 {
                            // Wie viele Gruppen von Parametern im Kopf stehen:
                            // VPS, SPS und PPS. Fehlen sie, hilft Umbenennen nicht.
                            gut = [UInt8](c)[22] >= 3
                        }
                    }
                    if gut { treffer.append(ort + 4) }
                }
                return
            }
            kaesten(ab, bis) { art, _, inhalt, schluss in
                if art == naechster { hinein(pfad.dropFirst(), inhalt, schluss) }
            }
        }

        hinein(["moov", "trak", "mdia", "minf", "stbl", "stsd"], 0, ende)
        return treffer
    }

    private static func zahl(_ b: [UInt8], _ ab: Int, _ n: Int) -> UInt64 {
        b[ab..<ab + n].reduce(0) { $0 << 8 | UInt64($1) }
    }
}
