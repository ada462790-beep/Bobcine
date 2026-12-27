// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if canImport(UIKit)
import UIKit
private typealias SystemBild = UIImage
#else
import AppKit
private typealias SystemBild = NSImage
#endif
import AVFoundation
import MediaPlayer
import BobcineKit

/// Sperrbildschirm, Kontrollzentrum, Kopfhörer und Uhr: was läuft, wie
/// weit, und die Tasten dafür.
///
/// Vorher erledigte das `AVPlayerViewController` von selbst
/// (`updatesNowPlayingInfoCenter`). Mit der eigenen Steuerung auf einer
/// `AVPlayerLayer` meldet Bobcine es selbst: Titel, Serie, Bild, Dauer,
/// Stelle und Tempo an `MPNowPlayingInfoCenter`, und die Befehle von
/// `MPRemoteCommandCenter` (Abspielen, Pause, 10 s, Spulen) gehen an
/// `Playback`. Die Stelle rechnet das System aus Tempo und letzter Meldung
/// selbst weiter — gemeldet wird darum nur, wenn sich Tempo oder Stelle
/// sprunghaft ändern, und sonst alle paar Sekunden.
@MainActor
final class JetztLaeuft {
    private weak var playback: Playback?
    private var player: AVPlayer?
    private var titel = ""
    private var untertitel: String?
    private var bild: MPMediaItemArtwork?
    private var ziele: [(befehl: MPRemoteCommand, ziel: Any)] = []
    private var beobachter: NSKeyValueObservation?
    private var sprungBeobachter: NSObjectProtocol?
    private var zeitBeobachter: Any?

    /// Die Befehle annehmen — einmal je Player-Ansicht.
    func befehleAn(_ playback: Playback) {
        self.playback = playback
        guard ziele.isEmpty else { return }
        let zentrale = MPRemoteCommandCenter.shared()
        ziel(zentrale.playCommand) { $0.playback?.player?.play() }
        ziel(zentrale.pauseCommand) { $0.playback?.player?.pause() }
        ziel(zentrale.togglePlayPauseCommand) { $0.playback?.togglePlay() }
        zentrale.skipForwardCommand.preferredIntervals = [10]
        zentrale.skipBackwardCommand.preferredIntervals = [10]
        ziel(zentrale.skipForwardCommand) { $0.playback?.skip(10) }
        ziel(zentrale.skipBackwardCommand) { $0.playback?.skip(-10) }
        let spulen = zentrale.changePlaybackPositionCommand
        spulen.isEnabled = true
        // Die Befehle kommen auf dem Hauptthread an.
        let marke = spulen.addTarget { [weak self] ereignis in
            let stelle = (ereignis as? MPChangePlaybackPositionCommandEvent)?.positionTime
            return MainActor.assumeIsolated { () -> MPRemoteCommandHandlerStatus in
                guard let self, let stelle else { return .commandFailed }
                self.playback?.seek(to: stelle)
                self.aktualisieren()
                return .success
            }
        }
        ziele.append((spulen, marke))
    }

    private func ziel(_ befehl: MPRemoteCommand, _ tun: @escaping @MainActor (JetztLaeuft) -> Void) {
        befehl.isEnabled = true
        let marke = befehl.addTarget { [weak self] _ in
            MainActor.assumeIsolated { () -> MPRemoteCommandHandlerStatus in
                guard let self, self.playback?.player != nil else { return .noActionableNowPlayingItem }
                tun(self)
                self.aktualisieren()
                return .success
            }
        }
        ziele.append((befehl, marke))
    }

    /// Ein neuer Player: dessen Tempo und Sprünge beobachten.
    func binde(_ neu: AVPlayer?) {
        guard neu !== player else { return }
        beobachterEntfernen()
        player = neu
        guard let neu else { return }
        beobachter = neu.observe(\.rate, options: [.new]) { [weak self] _, _ in
            Task { @MainActor in self?.aktualisieren() }
        }
        sprungBeobachter = NotificationCenter.default.addObserver(
            forName: AVPlayerItem.timeJumpedNotification, object: neu.currentItem, queue: .main
        ) { [weak self] _ in
            Task { @MainActor in self?.aktualisieren() }
        }
        // Zur Sicherheit alle paar Sekunden — etwa wenn die Dauer erst
        // später feststeht.
        zeitBeobachter = neu.addPeriodicTimeObserver(
            forInterval: CMTime(seconds: 5, preferredTimescale: 600), queue: .main
        ) { [weak self] _ in
            Task { @MainActor in self?.aktualisieren() }
        }
        aktualisieren()
    }

    /// Titel und Untertitel (bei Folgen die Serie) des laufenden Titels.
    func angaben(titel: String, untertitel: String?) {
        self.titel = titel
        self.untertitel = untertitel
        bild = nil
        aktualisieren()
    }

    /// Das Bild für den Sperrbildschirm holen.
    func bildLaden(_ adresse: URL?) async {
        let fuer = titel
        guard let adresse,
              let antwort = try? await Vertrauen.sitzung.data(from: adresse),
              let geladen = SystemBild(data: antwort.0),
              // Inzwischen läuft schon die nächste Folge: deren Bild kommt selbst.
              titel == fuer else { return }
        bild = Self.kunstwerk(geladen)
        aktualisieren()
    }

    /// Ausserhalb des Haupt-Akteurs: das System fragt das Bild auf einem
    /// beliebigen Thread ab.
    private nonisolated static func kunstwerk(_ bild: SystemBild) -> MPMediaItemArtwork {
        MPMediaItemArtwork(boundsSize: bild.size) { _ in bild }
    }

    func aktualisieren() {
        guard let player, let playback, !titel.isEmpty else { return }
        var info: [String: Any] = [
            MPMediaItemPropertyTitle: titel,
            MPNowPlayingInfoPropertyMediaType: MPNowPlayingInfoMediaType.video.rawValue,
            MPNowPlayingInfoPropertyPlaybackRate: Double(player.rate),
            MPNowPlayingInfoPropertyDefaultPlaybackRate: Double(player.defaultRate),
        ]
        if let untertitel { info[MPMediaItemPropertyArtist] = untertitel }
        if playback.duration > 0 { info[MPMediaItemPropertyPlaybackDuration] = playback.duration }
        let stelle = player.currentTime().seconds
        if stelle.isFinite, stelle >= 0 { info[MPNowPlayingInfoPropertyElapsedPlaybackTime] = stelle }
        if let bild { info[MPMediaItemPropertyArtwork] = bild }
        MPNowPlayingInfoCenter.default().nowPlayingInfo = info
        #if os(macOS)
        // Der Mac liest den Zustand nicht aus dem Tempo.
        MPNowPlayingInfoCenter.default().playbackState = player.rate == 0 ? .paused : .playing
        #endif
    }

    /// Player zu: Befehle abmelden, Anzeige leeren.
    func ende() {
        beobachterEntfernen()
        player = nil
        for (befehl, ziel) in ziele { befehl.removeTarget(ziel) }
        ziele = []
        MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
        #if os(macOS)
        MPNowPlayingInfoCenter.default().playbackState = .stopped
        #endif
    }

    private func beobachterEntfernen() {
        beobachter?.invalidate()
        beobachter = nil
        if let sprungBeobachter { NotificationCenter.default.removeObserver(sprungBeobachter) }
        sprungBeobachter = nil
        if let zeitBeobachter, let player { player.removeTimeObserver(zeitBeobachter) }
        zeitBeobachter = nil
    }
}
