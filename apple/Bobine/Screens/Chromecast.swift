// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import SwiftUI
import BobineKit
#if canImport(GoogleCast) && os(iOS)
import GoogleCast
#endif

// Chromecast auf iPhone und iPad (Google Cast SDK).
//
// Wie im Browser (web/cast.js) und auf Android (Cast.kt): der Standard-
// Empfänger von Google (Default Media Receiver, CC1AD845). Ein eigener
// Empfänger bräuchte eine Anmeldung bei Google und einen Server im Internet.
// Der Chromecast holt den Film selbst beim Server — als HLS mit dem Profil
// des Chromecasts und einem eigenen Cast-Schlüssel nur für diese eine Datei
// (GET /me/cast-key), nie mit dem Token oder dem Medienschlüssel.
//
// Datenschutz: Das Cast-Programm von Google steckt zwar in der App, startet
// aber erst, wenn jemand Chromecast unter Ich › Einstellungen › Wiedergabe
// einschaltet (Standard: aus, gilt für dieses Gerät). Auch dann sucht es
// erst im Heimnetz nach Geräten, wenn jemand im Player auf das Cast-Symbol
// tippt (`startDiscoveryAfterFirstTapOnCastButton`), und die Diagnose-
// Meldungen an Google sind abgeschaltet (`disableAnalyticsLogging`).
//
// Das SDK gibt es nur für iOS. Der Mac (dasselbe App-Ziel) und der Fernseher
// bauen ohne: alles hinter `canImport(GoogleCast) && os(iOS)`.

/// Die Einstellung „Chromecast" — für dieses Gerät, nicht fürs Profil.
enum CastEinstellung {
    static let schluessel = "bobine.chromecast"

    static var an: Bool { UserDefaults.standard.bool(forKey: schluessel) }

    /// Gibt es Chromecast in diesem Bau? Nur auf iPhone und iPad mit SDK.
    static var moeglich: Bool {
        #if canImport(GoogleCast) && os(iOS)
        true
        #else
        false
        #endif
    }

    /// Nach dem Umschalten in den Einstellungen.
    @MainActor
    static func geaendert(_ an: Bool) {
        #if canImport(GoogleCast) && os(iOS)
        if an { Chromecast.shared.einrichten() } else { Chromecast.shared.ausschalten() }
        #endif
    }

    /// Beim Start der App: war Chromecast schon an, gleich einrichten —
    /// sonst fände die App eine laufende Sitzung nicht wieder.
    @MainActor
    static func beimStart() {
        #if canImport(GoogleCast) && os(iOS)
        if an { Chromecast.shared.einrichten() }
        #endif
    }
}

/// Einen Namen im Heimnetz („nas.local") in eine IPv4-Adresse auflösen —
/// der Chromecast kennt keine solchen Namen. Blockiert: nicht auf dem
/// Hauptfaden rufen.
enum CastNetz {
    static func ipv4(_ name: String) -> String? {
        var hinweis = addrinfo()
        hinweis.ai_family = AF_INET
        hinweis.ai_socktype = SOCK_STREAM
        var ergebnis: UnsafeMutablePointer<addrinfo>?
        guard getaddrinfo(name, nil, &hinweis, &ergebnis) == 0, let erstes = ergebnis else { return nil }
        defer { freeaddrinfo(erstes) }
        var zeiger: UnsafeMutablePointer<addrinfo>? = erstes
        while let eintrag = zeiger {
            if eintrag.pointee.ai_family == AF_INET, let adresse = eintrag.pointee.ai_addr {
                var puffer = [CChar](repeating: 0, count: Int(INET_ADDRSTRLEN))
                let gelungen = adresse.withMemoryRebound(to: sockaddr_in.self, capacity: 1) { sin -> Bool in
                    var ip = sin.pointee.sin_addr
                    return inet_ntop(AF_INET, &ip, &puffer, socklen_t(INET_ADDRSTRLEN)) != nil
                }
                if gelungen {
                    let bytes = puffer.prefix { $0 != 0 }.map { UInt8(bitPattern: $0) }
                    return String(decoding: bytes, as: UTF8.self)
                }
            }
            zeiger = eintrag.pointee.ai_next
        }
        return nil
    }
}

#if canImport(GoogleCast) && os(iOS)

/// Alles rund um den Chromecast an einer Stelle: das SDK einrichten, die
/// Sitzung beobachten, einen Titel schicken, den Stand melden.
@MainActor
@Observable
final class Chromecast {

    static let shared = Chromecast()

    /// Das SDK ist eingerichtet und Chromecast eingeschaltet.
    private(set) var aktiv = false
    /// Ein Chromecast ist verbunden (die Sitzung läuft).
    private(set) var verbunden = false
    /// Wie das verbundene Gerät heisst — „Wohnzimmer".
    private(set) var geraet: String?
    /// Was gerade auf dem Chromecast läuft. nil: nichts von Bobine.
    private(set) var laufend: Laufend?
    /// Stelle und Länge auf dem Chromecast, Sekunden — einmal je Sekunde abgelesen.
    private(set) var stelle: Double = 0
    private(set) var laenge: Double = 0
    private(set) var spielt = false

    struct Laufend: Equatable {
        let itemId: String
        let fileId: String
        let titel: String
        /// Die Dauer der Teile davor (Film in Teilen) und die Gesamtdauer —
        /// wie `Playback` sie meldet.
        let vorher: Double
        let ganzeDauer: Double
        let letzterTeil: Bool
        let creditsMs: Int64?
    }

    @ObservationIgnored private var eingerichtet = false
    /// Meldet jede Änderung des Cast-Zustands (kein Gerät, verbunden …).
    @ObservationIgnored private var beobachter: NSObjectProtocol?
    @ObservationIgnored private var takt: Task<Void, Never>?
    @ObservationIgnored private var client: APIClient?
    @ObservationIgnored private var gemeldet = Date.distantPast
    @ObservationIgnored private var gesehenGemeldet = false
    /// Hat der Chromecast den Titel schon angenommen? Vorher zeigt sein
    /// Status womöglich noch den vorigen — „fertig" hiesse da nichts.
    @ObservationIgnored private var angenommen = false

    private init() {}

    private var kontext: GCKCastContext? {
        GCKCastContext.isSharedInstanceInitialized() ? GCKCastContext.sharedInstance() : nil
    }

    private var medien: GCKRemoteMediaClient? {
        kontext?.sessionManager.currentCastSession?.remoteMediaClient
    }

    // MARK: Ein- und ausschalten

    /// Das SDK einrichten — erst hier, wenn die Einstellung an ist. Vorher
    /// läuft kein Code von Google.
    func einrichten() {
        guard CastEinstellung.an else { return }
        if !eingerichtet {
            if !GCKCastContext.isSharedInstanceInitialized() {
                let kriterien = GCKDiscoveryCriteria(applicationID: kGCKDefaultMediaReceiverApplicationID)
                let optionen = GCKCastOptions(discoveryCriteria: kriterien)
                // Erst suchen, wenn jemand auf das Cast-Symbol tippt; das SDK
                // erklärt dann selbst, warum es das lokale Netz braucht.
                optionen.startDiscoveryAfterFirstTapOnCastButton = true
                // Keine Diagnose-Meldungen zur Gerätesuche an Google.
                optionen.disableAnalyticsLogging = true
                optionen.physicalVolumeButtonsWillControlDeviceVolume = true
                GCKCastContext.setSharedInstanceWith(optionen)
            }
            // Die Benachrichtigung statt eines GCKSessionManagerListener: Dessen
            // Methoden sind optional, und ein falsch übersetzter Swift-Name
            // fiele nie auf. Das SDK meldet auf dem Hauptfaden.
            beobachter = NotificationCenter.default.addObserver(
                forName: NSNotification.Name(kGCKCastStateDidChangeNotification),
                object: nil, queue: .main) { _ in
                MainActor.assumeIsolated { Chromecast.shared.zustandGeaendert() }
            }
            eingerichtet = true
        } else {
            // Wieder eingeschaltet: weitersuchen, wie vor dem Ausschalten.
            GCKCastContext.sharedInstance().discoveryManager.startDiscovery()
        }
        aktiv = true
        sitzungGeaendert()
    }

    /// Ausgeschaltet: was läuft, beenden, und nicht mehr suchen. Ganz
    /// beenden lässt sich das SDK nicht — beim nächsten Start der App bleibt
    /// es aus.
    func ausschalten() {
        guard eingerichtet else { aktiv = false; return }
        if laufend != nil { beenden() } else if verbunden {
            kontext?.sessionManager.endSessionAndStopCasting(true)
        }
        kontext?.discoveryManager.stopDiscovery()
        aktiv = false
    }

    // MARK: Sitzung

    private func zustandGeaendert() {
        guard let manager = kontext?.sessionManager else { return }
        if verbunden, !manager.hasConnectedCastSession() {
            sitzungBeendet()
        } else {
            sitzungGeaendert()
        }
    }

    private func sitzungGeaendert() {
        guard let manager = kontext?.sessionManager else { return }
        verbunden = manager.hasConnectedCastSession()
        geraet = manager.currentCastSession?.device.friendlyName
    }

    /// Die Sitzung ist vorbei — am Fernseher beendet, das WLAN weg …
    private func sitzungBeendet() {
        if laufend != nil, stelle > 0 { melden(stelle) }
        loslassen()
        verbunden = false
        geraet = nil
    }

    private func loslassen() {
        takt?.cancel()
        takt = nil
        laufend = nil
        spielt = false
    }

    // MARK: Abspielen

    /// Den Titel, der in `playback` läuft, auf den verbundenen Chromecast
    /// schicken — ab der Stelle, an der er hier steht. Gibt nil zurück, wenn
    /// es klappt, sonst in einem Satz, warum nicht.
    ///
    /// `server` ist die Adresse, unter der dieses Gerät den Server kennt,
    /// `basis` die für den Chromecast (`CastAdresse`).
    func abspielen(_ playback: Playback, client: APIClient, server: URL, basis: URL) async -> String? {
        guard let medien else {
            return String(localized: "Kein Chromecast verbunden.", bundle: .bobine, locale: .bobine)
        }
        guard let item = playback.item, let file = playback.file else { return nil }

        // Ein eigener Schlüssel nur für diese eine Datei.
        let schluessel: String
        do {
            schluessel = try await client.castSchluessel(datei: file.id)
        } catch {
            return Session.text(error)
        }
        let strom = CastAdresse.umschreiben(
            await client.castStromURL(fileId: file.id, spur: playback.tonspurAktiv, schluessel: schluessel),
            server: server, basis: basis)

        // Nur der Titel — kein Bild, keine Beschreibung: so wenig wie nötig
        // an Googles Empfänger.
        let meta = GCKMediaMetadata(metadataType: item.kind == "episode" ? .tvShow : .movie)
        meta.setString(item.title, forKey: kGCKMetadataKeyTitle)

        // Der gewählte Text-Untertitel als WebVTT. Bild-Untertitel kann der
        // Empfänger nicht (`textspuren` enthält sie gar nicht erst).
        var spuren: [GCKMediaTrack] = []
        if let nr = playback.untertitelSpur, let ut = playback.textspuren.first(where: { $0.index == nr }) {
            let adresse = CastAdresse.umschreiben(
                await client.castUntertitelURL(fileId: file.id, spur: ut.index, schluessel: schluessel),
                server: server, basis: basis)
            let sprache = ut.language.flatMap { $0.isEmpty || $0 == "und" ? nil : $0 }
            if let spur = GCKMediaTrack(identifier: 1, contentIdentifier: adresse.absoluteString,
                                        contentType: "text/vtt", type: .text, textSubtype: .subtitles,
                                        name: ut.name, languageCode: sprache, customData: nil) {
                spuren.append(spur)
            }
        }

        let info = GCKMediaInformationBuilder(contentURL: strom)
        info.contentID = strom.absoluteString
        info.streamType = .buffered
        info.contentType = "application/x-mpegURL"
        info.metadata = meta
        if !spuren.isEmpty { info.mediaTracks = spuren }

        var ab = playback.currentTime
        if !ab.isFinite || ab < 0 { ab = 0 }
        if playback.duration > 0, ab > playback.duration - 5 { ab = 0 }

        let anfrage = GCKMediaLoadRequestDataBuilder()
        anfrage.mediaInformation = info.build()
        anfrage.autoplay = NSNumber(value: true)
        anfrage.startTime = ab
        if !spuren.isEmpty { anfrage.activeTrackIDs = [NSNumber(value: 1)] }

        loslassen()
        self.client = client
        laufend = Laufend(itemId: item.id, fileId: file.id, titel: item.title,
                          vorher: playback.vorherSekunden, ganzeDauer: playback.gesamtSekunden,
                          letzterTeil: playback.letzterTeil, creditsMs: playback.creditsMs)
        stelle = ab
        laenge = playback.duration
        spielt = true
        gemeldet = Date()
        gesehenGemeldet = false
        angenommen = false
        medien.loadMedia(with: anfrage.build())
        verfolgen()
        return nil
    }

    /// Anhalten oder weiterspielen.
    func abspielenOderPause() {
        guard let medien else { return }
        if spielt { medien.pause() } else { medien.play() }
        spielt.toggle()
    }

    /// Auf dem Chromecast an diese Stelle springen.
    func springen(zu sekunden: Double) {
        guard let medien else { return }
        let optionen = GCKMediaSeekOptions()
        optionen.interval = max(0, sekunden)
        medien.seek(with: optionen)
        stelle = max(0, sekunden)
    }

    /// Schluss mit Cast: den Stand melden, den Chromecast anhalten. Gibt die
    /// letzte Stelle zurück — für „Hier weiterschauen".
    @discardableResult
    func beenden() -> Double {
        let sek = stelle
        if laufend != nil, sek > 0 { melden(sek) }
        loslassen()
        kontext?.sessionManager.endSessionAndStopCasting(true)
        return sek
    }

    // MARK: Stand

    /// Einmal je Sekunde ablesen, was der Chromecast tut; alle zehn Sekunden
    /// den Stand melden — wie im Browser und auf Android.
    private func verfolgen() {
        takt?.cancel()
        takt = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard let self, !Task.isCancelled else { return }
                self.ablesen()
            }
        }
    }

    private func ablesen() {
        guard laufend != nil, let medien, let status = medien.mediaStatus else { return }
        switch status.playerState {
        case .playing, .buffering, .paused, .loading:
            angenommen = true
        default:
            break
        }
        guard angenommen else { return }
        let jetzt = medien.approximateStreamPosition()
        if jetzt.isFinite, jetzt >= 0 { stelle = jetzt }
        if let dauer = status.mediaInformation?.streamDuration, dauer.isFinite, dauer > 0 { laenge = dauer }
        spielt = status.playerState == .playing || status.playerState == .buffering
        if status.playerState == .idle, status.idleReason == .finished {
            // Zu Ende geschaut.
            melden(laenge > 0 ? laenge : stelle)
            loslassen()
            return
        }
        if Date().timeIntervalSince(gemeldet) >= 10, stelle > 0 { melden(stelle) }
    }

    private func melden(_ sek: Double) {
        guard let l = laufend, let client else { return }
        gemeldet = Date()
        let ganzeDauer = l.ganzeDauer > 0 ? l.ganzeDauer : laenge
        guard ganzeDauer > 0 else { return }
        if istGesehen(l, sek: sek, ganzeDauer: ganzeDauer) {
            guard !gesehenGemeldet else { return }
            gesehenGemeldet = true
            Task { try? await client.markFinished(l.itemId) }
            return
        }
        let position = l.vorher + sek
        Task { try? await client.saveProgress(itemId: l.itemId, position: position, duration: ganzeDauer) }
    }

    private func istGesehen(_ l: Laufend, sek: Double, ganzeDauer: Double) -> Bool {
        guard l.letzterTeil else { return false }
        if let ms = l.creditsMs, ms > 0, sek >= Double(ms) / 1000 { return true }
        return (l.vorher + sek) / ganzeDauer >= Playback.finishedAt
    }
}

/// Der Cast-Knopf des SDK: öffnet die Geräteauswahl, bei verbundenem Gerät
/// dessen Steuerung.
struct CastKnopf: UIViewRepresentable {
    func makeUIView(context: Context) -> GCKUICastButton {
        let knopf = GCKUICastButton(frame: CGRect(x: 0, y: 0, width: 24, height: 24))
        knopf.tintColor = .white
        return knopf
    }

    func updateUIView(_ knopf: GCKUICastButton, context: Context) {}
}

/// Die Fernbedienung, solange ein Titel auf dem Chromecast läuft: was, wo,
/// Spulen, Pause, „Hier weiterschauen" und „Beenden". Liegt über dem Bild
/// des Players, das so lange angehalten ist.
struct CastFernbedienung: View {
    let cast: Chromecast
    let hierWeiter: () -> Void
    let beenden: () -> Void
    /// Wohin gerade gezogen wird — nil, solange niemand zieht.
    @State private var ziel: Double?

    var body: some View {
        VStack(spacing: 18) {
            Image(systemName: "tv")
                .font(.system(size: 44, weight: .regular))
                .foregroundStyle(Theme.label2)
            Text(verbatim: cast.laufend?.titel ?? "")
                .font(.title2.weight(.bold))
                .multilineTextAlignment(.center)
            Text("Läuft auf \(cast.geraet ?? String(localized: "Chromecast", bundle: .bobine, locale: .bobine))")
                .foregroundStyle(Theme.label2)
            if cast.laenge > 0 {
                VStack(spacing: 6) {
                    Slider(value: Binding(get: { min(ziel ?? cast.stelle, cast.laenge) },
                                          set: { ziel = $0 }),
                           in: 0...cast.laenge,
                           onEditingChanged: { zieht in
                               if !zieht, let z = ziel {
                                   cast.springen(zu: z)
                                   ziel = nil
                               }
                           })
                    .tint(.white)
                    .accessibilityLabel("Spulen")
                    HStack {
                        Text(verbatim: Playback.clock(ziel ?? cast.stelle))
                        Spacer()
                        Text(verbatim: Playback.clock(cast.laenge))
                    }
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(Theme.label2)
                }
                .frame(maxWidth: 520)
            }
            Button {
                cast.abspielenOderPause()
            } label: {
                Image(systemName: cast.spielt ? "pause.fill" : "play.fill")
                    .font(.system(size: 40))
                    .foregroundStyle(.white)
                    .frame(width: 72, height: 72)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(cast.spielt ? Text("Pause") : Text("Abspielen"))
            HStack(spacing: 12) {
                Button("Hier weiterschauen", action: hierWeiter)
                    .buttonStyle(QuietButtonStyle())
                Button("Beenden", action: beenden)
                    .buttonStyle(QuietButtonStyle())
            }
        }
        .padding(28)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.black.ignoresSafeArea())
    }
}

#endif
