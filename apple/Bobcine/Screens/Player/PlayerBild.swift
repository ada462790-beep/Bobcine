// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import AVKit
import MediaPlayer

// Das Bild und die Technik unter der eigenen Steuerung auf iPhone, iPad und
// Mac.
//
// Warum `AVPlayerLayer` und nicht `AVPlayerViewController` ohne Steuerung
// (`showsPlaybackControls = false`): Bild-in-Bild gäbe es dort nur von
// selbst beim Verlassen der App — einen eigenen Knopf dafür bietet
// `AVPlayerViewController` nicht an. Mit `AVPictureInPictureController`
// an der eigenen Schicht geht beides: der Knopf oben rechts und der
// automatische Wechsel ins kleine Fenster. Den Sperrbildschirm, den AVKit
// vorher mitbrachte, übernimmt `JetztLaeuft`; AirPlay kann AVPlayer selbst
// (`allowsExternalPlayback`), gewählt wird es mit `RoutenKnopf`.

#if os(macOS)
/// Die Fläche, auf der das Video läuft: eine Ansicht, deren Schicht eine
/// `AVPlayerLayer` ist.
final class BildFlaeche: NSView {
    let schicht = AVPlayerLayer()

    override init(frame: NSRect) {
        super.init(frame: frame)
        // Erst die Schicht, dann `wantsLayer`: So ist sie die der Ansicht.
        layer = schicht
        wantsLayer = true
        schicht.backgroundColor = NSColor.black.cgColor
    }

    required init?(coder: NSCoder) { fatalError("nicht aus einer Datei") } // sprache: fest
}

/// Das Video als SwiftUI-Ansicht, ohne jede Steuerung des Systems.
struct PlayerBild: NSViewRepresentable {
    let player: AVPlayer
    let bildImBild: BildImBild

    func makeNSView(context: Context) -> BildFlaeche {
        let flaeche = BildFlaeche(frame: .zero)
        flaeche.schicht.player = player
        flaeche.schicht.videoGravity = .resizeAspect
        bildImBild.einrichten(flaeche.schicht)
        return flaeche
    }

    func updateNSView(_ flaeche: BildFlaeche, context: Context) {
        // Ein neuer Player (Tonspur gewechselt, nächste Folge): übernehmen.
        if flaeche.schicht.player !== player { flaeche.schicht.player = player }
    }

    static func dismantleNSView(_ flaeche: BildFlaeche, coordinator: ()) {
        flaeche.schicht.player = nil
    }
}
#else
/// Die Fläche, auf der das Video läuft: eine Ansicht, deren Schicht eine
/// `AVPlayerLayer` ist.
final class BildFlaeche: UIView {
    override class var layerClass: AnyClass { AVPlayerLayer.self }
    // Die Schicht ist durch `layerClass` immer eine AVPlayerLayer.
    var schicht: AVPlayerLayer { layer as! AVPlayerLayer }
}

/// Das Video als SwiftUI-Ansicht, ohne jede Steuerung des Systems.
struct PlayerBild: UIViewRepresentable {
    let player: AVPlayer
    let bildImBild: BildImBild
    /// Bildschirm füllen (Ränder abschneiden) statt das ganze Bild zeigen.
    var fuellen = false

    func makeUIView(context: Context) -> BildFlaeche {
        let flaeche = BildFlaeche()
        flaeche.backgroundColor = .black
        flaeche.schicht.player = player
        flaeche.schicht.videoGravity = schwerkraft
        bildImBild.einrichten(flaeche.schicht)
        return flaeche
    }

    func updateUIView(_ flaeche: BildFlaeche, context: Context) {
        // Ein neuer Player (Tonspur gewechselt, nächste Folge): übernehmen.
        // Die Schicht bleibt — und mit ihr das Bild-in-Bild.
        if flaeche.schicht.player !== player { flaeche.schicht.player = player }
        if flaeche.schicht.videoGravity != schwerkraft { flaeche.schicht.videoGravity = schwerkraft }
    }

    static func dismantleUIView(_ flaeche: BildFlaeche, coordinator: ()) {
        flaeche.schicht.player = nil
    }

    private var schwerkraft: AVLayerVideoGravity { fuellen ? .resizeAspectFill : .resizeAspect }
}
#endif

// MARK: - Bild-in-Bild

/// Bild-in-Bild an der eigenen Schicht: der Knopf in der Steuerung und der
/// automatische Wechsel ins kleine Fenster, wenn man die App verlässt.
@MainActor
@Observable
final class BildImBild {
    /// Ob es gerade geht — erst, wenn das Bild läuft.
    private(set) var moeglich = false
    private(set) var aktiv = false
    @ObservationIgnored private var steuerung: AVPictureInPictureController?
    @ObservationIgnored private var vermittler = BildImBildVermittler()
    @ObservationIgnored private var beobachter: [NSKeyValueObservation] = []

    /// Nach einer anderen Tonspur oder der nächsten Folge steht eine neue
    /// Fläche da; die Steuerung der alten meldete für immer „nicht möglich",
    /// und der Knopf fehlte. Erst nach dem Aufbau der Ansicht: Der setzt
    /// keinen Zustand.
    func einrichten(_ schicht: AVPlayerLayer) {
        Task { @MainActor in verbinden(schicht) }
    }

    private func verbinden(_ schicht: AVPlayerLayer) {
        if let steuerung {
            if steuerung.playerLayer === schicht { return }
            abbauen()
        }
        // Schon wieder zu (der Player ging weg, bevor wir dran waren)?
        guard schicht.player != nil, AVPictureInPictureController.isPictureInPictureSupported(),
              let neu = AVPictureInPictureController(playerLayer: schicht) else { return }
        // Wer die App verlässt, während der Film läuft, sieht ihn im
        // kleinen Fenster weiter — wie vorher mit AVPlayerViewController.
        #if os(iOS)
        neu.canStartPictureInPictureAutomaticallyFromInline = true
        #endif
        neu.delegate = vermittler
        beobachter.append(neu.observe(\.isPictureInPicturePossible, options: [.initial, .new]) { [weak self] s, _ in
            let wert = s.isPictureInPicturePossible
            Task { @MainActor in self?.moeglich = wert }
        })
        beobachter.append(neu.observe(\.isPictureInPictureActive, options: [.initial, .new]) { [weak self] s, _ in
            let wert = s.isPictureInPictureActive
            Task { @MainActor in self?.aktiv = wert }
        })
        steuerung = neu
    }

    func umschalten() {
        guard let steuerung else { return }
        if steuerung.isPictureInPictureActive {
            steuerung.stopPictureInPicture()
        } else {
            steuerung.startPictureInPicture()
        }
    }

    func abbauen() {
        beobachter.forEach { $0.invalidate() }
        beobachter = []
        steuerung?.delegate = nil
        steuerung = nil
        moeglich = false
        aktiv = false
    }
}

/// Der Delegierte fürs Bild-in-Bild: Zurück aus dem kleinen Fenster heisst
/// zurück in den Player, der noch offen ist.
final class BildImBildVermittler: NSObject, AVPictureInPictureControllerDelegate {
    func pictureInPictureController(
        _ pictureInPictureController: AVPictureInPictureController,
        restoreUserInterfaceForPictureInPictureStopWithCompletionHandler completionHandler: @escaping (Bool) -> Void
    ) {
        completionHandler(true)
    }
}

// MARK: - Was der Player gerade tut

/// Spielt er, wartet er auf Daten, wo steht er, läuft er über AirPlay —
/// beobachtbar für die Steuerung. `Playback` kennt die Stelle nur auf
/// Nachfrage (`currentTime`); hier kommt sie zweimal die Sekunde.
@MainActor
@Observable
final class PlayerTakt {
    /// Abspielen ist gewünscht (auch wenn er gerade auf Daten wartet).
    private(set) var spielt = false
    private(set) var wartet = false
    private(set) var stelle: Double = 0
    /// Das Bild läuft über AirPlay auf einem anderen Gerät.
    private(set) var extern = false
    /// Der Ton geht an ein AirPlay-Gerät.
    private(set) var tonUeberAirPlay = false
    @ObservationIgnored private var player: AVPlayer?
    @ObservationIgnored private var beobachter: [NSKeyValueObservation] = []
    @ObservationIgnored private var zeitBeobachter: Any?

    func binde(_ neu: AVPlayer?) {
        guard neu !== player else { return }
        loesen()
        guard let neu else { return }
        player = neu
        beobachter.append(neu.observe(\.timeControlStatus, options: [.initial, .new]) { [weak self] p, _ in
            let status = p.timeControlStatus
            Task { @MainActor in
                self?.spielt = status != .paused
                self?.wartet = status == .waitingToPlayAtSpecifiedRate
            }
        })
        beobachter.append(neu.observe(\.isExternalPlaybackActive, options: [.initial, .new]) { [weak self] p, _ in
            let wert = p.isExternalPlaybackActive
            Task { @MainActor in self?.extern = wert }
        })
        #if os(iOS)
        tonwegLesen()
        tonweg = NotificationCenter.default.addObserver(forName: AVAudioSession.routeChangeNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in self?.tonwegLesen() }
        }
        #endif
        zeitBeobachter = neu.addPeriodicTimeObserver(
            forInterval: CMTime(seconds: 0.5, preferredTimescale: 600), queue: .main
        ) { [weak self] zeit in
            let sekunden = zeit.seconds
            Task { @MainActor in
                if sekunden.isFinite, sekunden >= 0 { self?.stelle = sekunden }
            }
        }
    }

    #if os(iOS)
    @ObservationIgnored private var tonweg: (any NSObjectProtocol)?

    private func tonwegLesen() {
        tonUeberAirPlay = AVAudioSession.sharedInstance().currentRoute.outputs.contains { $0.portType == .airPlay }
    }
    #endif

    func loesen() {
        #if os(iOS)
        if let tonweg { NotificationCenter.default.removeObserver(tonweg) }
        tonweg = nil
        #endif
        beobachter.forEach { $0.invalidate() }
        beobachter = []
        if let zeitBeobachter, let player { player.removeTimeObserver(zeitBeobachter) }
        zeitBeobachter = nil
        player = nil
        spielt = false
        wartet = false
        extern = false
    }
}

// MARK: - AirPlay und Lautstärke

#if os(macOS)
/// Der AirPlay-Knopf des Systems.
struct RoutenKnopf: NSViewRepresentable {
    let player: AVPlayer?

    func makeNSView(context: Context) -> AVRoutePickerView {
        let knopf = AVRoutePickerView()
        knopf.isRoutePickerButtonBordered = false
        knopf.setRoutePickerButtonColor(.white, for: .normal)
        knopf.setRoutePickerButtonColor(NSColor(Theme.accent), for: .active)
        knopf.player = player
        return knopf
    }

    func updateNSView(_ knopf: AVRoutePickerView, context: Context) {
        if knopf.player !== player { knopf.player = player }
    }
}
#else
/// Der AirPlay-Knopf des Systems (`AVRoutePickerView`).
struct RoutenKnopf: UIViewRepresentable {
    func makeUIView(context: Context) -> AVRoutePickerView {
        let knopf = AVRoutePickerView()
        knopf.tintColor = .white
        knopf.activeTintColor = UIColor(Theme.accent)
        knopf.prioritizesVideoDevices = true
        return knopf
    }

    func updateUIView(_ knopf: AVRoutePickerView, context: Context) {}
}

/// Der Lautstärkeregler des Systems. Die Systemlautstärke lässt sich auf
/// iOS nur über `MPVolumeView` stellen; die Tasten am Gerät gehen ohnehin.
/// Im Simulator bleibt er leer.
struct LautstaerkeRegler: UIViewRepresentable {
    func makeUIView(context: Context) -> MPVolumeView {
        let regler = MPVolumeView(frame: CGRect(x: 0, y: 0, width: 140, height: 34))
        regler.tintColor = .white
        // AirPlay hat seinen eigenen Knopf oben (`RoutenKnopf`). Veraltet,
        // aber ohne würde der Regler je nach iOS einen zweiten zeigen.
        regler.showsRouteButton = false
        regler.setVolumeThumbImage(Self.knopfBild, for: .normal)
        return regler
    }

    func updateUIView(_ regler: MPVolumeView, context: Context) {}

    /// Ein kleiner weisser Knopf statt des grossen des Systems.
    private static let knopfBild: UIImage = {
        let groesse = CGSize(width: 14, height: 14)
        return UIGraphicsImageRenderer(size: groesse).image { _ in
            UIColor.white.setFill()
            UIBezierPath(ovalIn: CGRect(origin: .zero, size: groesse)).fill()
        }
    }()
}
#endif
