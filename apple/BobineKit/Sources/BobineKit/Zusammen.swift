// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import Foundation
#if canImport(AVFoundation)
import AVFoundation
#endif

// Gemeinsam schauen (Server: api/zusammen.go).
//
// Wer schaut, legt eine Sitzung an und bekommt einen Code aus sechs
// Ziffern; andere treten mit dem Code bei — wenn ihr Profil den Titel sehen
// darf. Danach geht alles über einen WebSocket: Abspielen, Pause und Sprünge
// an alle, die letzte Aktion beim Server gilt. Der Server stempelt jeden
// Stand mit seiner Uhr; daraus rechnet jedes Gerät, wo der Film jetzt sein
// müsste, und springt still nach, wenn es mehr als eine Sekunde daneben
// liegt. Den Fortschritt schreibt jedes Gerät wie immer für sein eigenes
// Profil — dafür sorgt `Playback`, hier geschieht dazu nichts.
//
// Dieselbe Logik wie in bobine-core (Zusammen.kt) und web/zusammen.js.

// MARK: - Modelle

/// Wo der Film steht. `zeitMs` ist die Uhr des Servers, zu der `positionMs` galt.
public struct ZusammenStand: Codable, Sendable, Equatable {
    public let positionMs: Int64
    public let pausiert: Bool
    public let zeitMs: Int64
    public let von: String?

    public init(positionMs: Int64, pausiert: Bool, zeitMs: Int64, von: String? = nil) {
        self.positionMs = positionMs
        self.pausiert = pausiert
        self.zeitMs = zeitMs
        self.von = von
    }
}

public struct ZusammenTeilnehmer: Codable, Sendable, Equatable, Identifiable {
    public let name: String
    public let gastgeber: Bool
    public let ich: Bool
    public var id: String { name + (gastgeber ? "#g" : "") + (ich ? "#i" : "") }
}

/// Die Antwort auf Anlegen und Beitreten.
public struct ZusammenAntwort: Codable, Sendable {
    public let sitzung: String
    public let itemId: String
    public let ticket: String
    public let code: String?
    public let bisMs: Int64?
    public let stand: ZusammenStand?
    public let jetztMs: Int64
}

/// Der Schalter der Verwaltung: an oder aus, und wie viele Sitzungen laufen
/// (nur die Zahl — nie, wer mit wem was schaut).
public struct ZusammenVerwaltung: Codable, Sendable {
    public let an: Bool
    public let laufend: Int?
}

/// Was der Player tun soll, damit er beim Stand der Sitzung ist.
public struct ZusammenAbgleich: Equatable, Sendable {
    public let springenMs: Int64?
    public let spielen: Bool?
    public var nichts: Bool { springenMs == nil && spielen == nil }
}

private struct ZusammenNachricht: Decodable {
    let art: String
    let stand: ZusammenStand?
    let teilnehmer: [ZusammenTeilnehmer]?
    let code: String?
    let bisMs: Int64?
    let grund: String?
    let jetztMs: Int64?
}

private struct ZusammenAnAntwort: Decodable { let an: Bool }
private struct ZusammenTicketAntwort: Decodable { let ticket: String }

// MARK: - Schnittstelle

extension APIClient {
    /// Ob der Server „Gemeinsam schauen" anbietet (die Verwaltung kann es abschalten).
    public func zusammenAn() async throws -> Bool {
        let a: ZusammenAnAntwort = try await get("/zusammen")
        return a.an
    }

    /// Eine Sitzung für den Titel, der gerade läuft.
    public func zusammenAnlegen(itemId: String, positionMs: Int64, pausiert: Bool) async throws -> ZusammenAntwort {
        struct Body: Encodable { let itemId: String; let positionMs: Int64; let pausiert: Bool }
        return try await send("POST", "/zusammen", body: Body(itemId: itemId, positionMs: positionMs, pausiert: pausiert))
    }

    /// Mit dem Code beitreten. Darf das Profil den Titel nicht sehen,
    /// antwortet der Server mit 403 und einer Meldung, die man zeigen kann.
    public func zusammenBeitreten(code: String) async throws -> ZusammenAntwort {
        struct Body: Encodable { let code: String }
        let ziffern = String(code.filter(\.isNumber).prefix(6))
        return try await send("POST", "/zusammen/beitreten", body: Body(code: ziffern))
    }

    /// Ein neues Ticket für den WebSocket, nach einem Abriss.
    public func zusammenTicket(sitzung: String) async throws -> String {
        struct Body: Encodable { let sitzung: String }
        let a: ZusammenTicketAntwort = try await send("POST", "/zusammen/ticket", body: Body(sitzung: sitzung))
        return a.ticket
    }

    /// Der Schalter in der Verwaltung (Mac).
    public func adminZusammen() async throws -> ZusammenVerwaltung { try await get("/admin/zusammen") }

    public func adminZusammenSetzen(an: Bool) async throws -> ZusammenVerwaltung {
        struct Body: Encodable { let an: Bool }
        return try await send("PUT", "/admin/zusammen", body: Body(an: an))
    }
}

// MARK: - Die Sitzung dieses Geräts

/// Hält höchstens eine Sitzung — für alle Ansichten dieselbe.
@MainActor
@Observable
public final class ZusammenHier {
    public static let geteilt = ZusammenHier()

    public private(set) var sitzung: ZusammenSitzung?
    /// Ob der Server die Funktion anbietet; nil: noch nicht gefragt.
    public var an: Bool?
    /// Warum die letzte Sitzung von aussen endete („gastgeber", „aus" …).
    /// Die App sagt es in ihren Worten und setzt es danach zurück.
    public var endeGrund: String?
    @ObservationIgnored private var offen: [String: Int] = [:]

    public func starten(client: APIClient, antwort: ZusammenAntwort, gastgeber: Bool) {
        sitzung?.verlassen()
        let s = ZusammenSitzung(client: client, antwort: antwort, gastgeber: gastgeber)
        s.beiEnde = { [weak self] s in
            guard let self, self.sitzung === s else { return }
            // Wer selbst beendet hat, braucht keine Meldung.
            self.endeGrund = s.gastgeber && s.endeGrund == "gastgeber" ? nil : s.endeGrund  // sprache: fest (Kennung des Servers)
            self.sitzung = nil
        }
        sitzung = s
    }

    public func verlassen() {
        sitzung?.verlassen()
        sitzung = nil
    }

    public func anFragen(_ client: APIClient) async {
        guard an == nil else { return }
        an = (try? await client.zusammenAn()) ?? false
    }

    /// Ein Player für `itemId` ist offen.
    public func playerOffen(_ itemId: String) { offen[itemId, default: 0] += 1 }

    /// Ein Player für `itemId` schliesst. Kommt nicht gleich ein neuer für
    /// denselben Titel (eine andere Fassung, der nächste Teil), endet die
    /// Teilnahme — als Gastgeber für alle.
    public func playerZu(_ itemId: String) {
        offen[itemId, default: 1] -= 1
        Task { @MainActor [weak self] in
            try? await Task.sleep(for: .seconds(2))
            guard let self, (self.offen[itemId] ?? 0) <= 0, self.sitzung?.itemId == itemId else { return }
            self.verlassen()
        }
    }
}

@MainActor
@Observable
public final class ZusammenSitzung {
    public let sitzung: String
    public let itemId: String
    public let gastgeber: Bool
    public private(set) var stand: ZusammenStand?
    public private(set) var code: String?
    public private(set) var bisMs: Int64
    public private(set) var teilnehmer: [ZusammenTeilnehmer] = []
    /// Gesetzt, sobald die Sitzung vorbei ist: gastgeber, leerlauf, aus, verbindung …
    public private(set) var endeGrund: String?

    @ObservationIgnored var beiEnde: ((ZusammenSitzung) -> Void)?
    @ObservationIgnored private let client: APIClient
    /// Uhr des Servers minus eigene Uhr, in Millisekunden.
    @ObservationIgnored private var versatzMs: Int64
    /// Bis dahin sind Ereignisse des Players Folgen des eigenen Abgleichs.
    @ObservationIgnored private var ruheBis = Date.distantPast
    @ObservationIgnored private var letzterSprung = Date.distantPast
    /// Eben selbst gesendet: Der neue Stand ist unterwegs, der alte gilt nicht mehr.
    @ObservationIgnored private var gesendetBis = Date.distantPast
    /// Erst nach dem ersten Abgleich meldet dieses Gerät eigene Aktionen —
    /// sonst schickte ein Gast beim Start seinen eigenen Stand an alle.
    @ObservationIgnored private var angeglichen = false
    @ObservationIgnored private var task: URLSessionWebSocketTask?
    @ObservationIgnored private var lauf: Task<Void, Never>?
    @ObservationIgnored private var puls: Task<Void, Never>?
    @ObservationIgnored private var drift: Task<Void, Never>?
    @ObservationIgnored private var aus = false
    #if canImport(AVFoundation)
    @ObservationIgnored private weak var player: AVPlayer?
    @ObservationIgnored private var rateBeobachter: NSKeyValueObservation?
    @ObservationIgnored private var sprungBeobachter: NSObjectProtocol?
    #endif

    public var beendet: Bool { endeGrund != nil }

    /// Ob der Code noch zum Beitreten taugt.
    public var codeGueltig: Bool {
        guard code != nil else { return false }
        return bisMs > ZusammenSitzung.jetztMs() + versatzMs
    }

    init(client: APIClient, antwort: ZusammenAntwort, gastgeber: Bool) {
        self.client = client
        self.sitzung = antwort.sitzung
        self.itemId = antwort.itemId
        self.gastgeber = gastgeber
        self.stand = antwort.stand
        self.code = antwort.code
        self.bisMs = antwort.bisMs ?? 0
        self.versatzMs = antwort.jetztMs - ZusammenSitzung.jetztMs()
        let ticket = antwort.ticket
        lauf = Task { [weak self] in await self?.laufen(ticket: ticket) }
        // Alle 25 Sekunden ein Lebenszeichen — der Server legt nach 75
        // Sekunden Stille auf.
        puls = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(25))
                await self?.senden(ZusammenSitzung.text(["art": "ping"]))  // sprache: fest (Kennung des Servers)
            }
        }
    }

    // MARK: Melden

    /// Der Player hat angefangen oder aufgehört zu spielen — durch jemanden hier.
    public func lokalGespielt(_ spielt: Bool, positionMs: Int64) {
        guard angeglichen, Date() >= ruheBis else { return }
        if let st = stand, st.pausiert == !spielt { return }
        gesendetBis = Date().addingTimeInterval(1)
        let text = ZusammenSitzung.text(["art": spielt ? "play" : "pause", "positionMs": max(0, positionMs)])  // sprache: fest (Kennung des Servers)
        Task { await senden(text) }
    }

    /// Jemand hier hat gespult.
    public func lokalGesprungen(positionMs: Int64) {
        guard angeglichen, Date() >= ruheBis else { return }
        gesendetBis = Date().addingTimeInterval(1)
        let text = ZusammenSitzung.text(["art": "seek", "positionMs": max(0, positionMs)])  // sprache: fest (Kennung des Servers)
        Task { await senden(text) }
    }

    /// Einen frischen Code holen (nur der Gastgeber).
    public func codeAnfordern() {
        let text = ZusammenSitzung.text(["art": "code"])  // sprache: fest (Kennung des Servers)
        Task { await senden(text) }
    }

    /// Verlassen — für den Gastgeber heisst das: für alle beenden.
    public func verlassen() {
        guard !aus else { return }
        aus = true
        let t = task
        let text = ZusammenSitzung.text(["art": "ende"])  // sprache: fest (Kennung des Servers)
        Task {
            if let t, let text { try? await t.send(.string(text)) }
            t?.cancel(with: .normalClosure, reason: nil)
        }
        aufhoeren()
        if endeGrund == nil { endeGrund = "verlassen" }  // sprache: fest (Kennung des Servers)
    }

    private func aufhoeren() {
        lauf?.cancel()
        puls?.cancel()
        drift?.cancel()
        #if canImport(AVFoundation)
        loesen()
        #endif
    }

    private func senden(_ text: String?) async {
        guard let task, let text else { return }
        try? await task.send(.string(text))
    }

    /// Eine Nachricht als JSON-Text.
    nonisolated static func text(_ werte: [String: Any]) -> String? {
        guard let d = try? JSONSerialization.data(withJSONObject: werte) else { return nil }
        return String(decoding: d, as: UTF8.self)
    }

    // MARK: Verbindung

    private func laufen(ticket erstes: String) async {
        var ticket: String? = erstes
        var versuche = 0
        while !aus, endeGrund == nil, !Task.isCancelled {
            if ticket == nil {
                do {
                    ticket = try await client.zusammenTicket(sitzung: sitzung)
                } catch BobineError.server(_, let status) where status == 404 {
                    beenden("vorbei")  // sprache: fest (Kennung des Servers)
                    return
                } catch {
                    ticket = nil
                }
            }
            if let t = ticket {
                ticket = nil
                let ws = await client.webSocket("/zusammen/verbindung", ["ticket": t])
                task = ws
                ws.resume()
                do {
                    while !aus {
                        let m = try await ws.receive()
                        versuche = 0
                        if case .string(let text) = m, verarbeiten(text) {
                            ws.cancel(with: .normalClosure, reason: nil)
                            task = nil
                            return
                        }
                    }
                } catch {
                    // weiter unten: neu versuchen
                }
                task = nil
            }
            if aus || endeGrund != nil { return }
            // Kurz weg (Netzwechsel): Der Server wartet eine Minute.
            versuche += 1
            if versuche > 6 { beenden("verbindung"); return }  // sprache: fest (Kennung des Servers)
            try? await Task.sleep(for: .milliseconds(1500 * versuche))
        }
    }

    /// Eine Nachricht des Servers. true: die Sitzung ist zu Ende.
    private func verarbeiten(_ text: String) -> Bool {
        guard let n = try? JSONDecoder().decode(ZusammenNachricht.self, from: Data(text.utf8)) else { return false }
        if let j = n.jetztMs { versatzMs = j - ZusammenSitzung.jetztMs() }
        switch n.art {
        case "stand":
            if let st = n.stand { stand = st }
            abgleichen()
        case "teilnehmer":
            teilnehmer = n.teilnehmer ?? []
        case "code":  // sprache: fest (Kennung des Servers)
            code = n.code
            bisMs = n.bisMs ?? 0
        case "ende":  // sprache: fest (Kennung des Servers)
            beenden(n.grund ?? "vorbei")  // sprache: fest (Kennung des Servers)
            return true
        default:
            break
        }
        return false
    }

    private func beenden(_ grund: String) {
        guard endeGrund == nil else { return }
        endeGrund = grund
        aufhoeren()
        if !aus { beiEnde?(self) }
    }

    // MARK: Player

    #if canImport(AVFoundation)
    /// Den Player der Wiedergabe anbinden. Ein neuer Player (andere
    /// Fassung) ersetzt den alten.
    public func anbinden(_ neu: AVPlayer?) {
        guard neu !== player else { return }
        loesen()
        player = neu
        angeglichen = false
        guard let neu, !beendet else { return }
        rateBeobachter = neu.observe(\.rate, options: [.new]) { [weak self] p, _ in
            let spielt = p.rate > 0
            let pos = ZusammenSitzung.ms(p.currentTime().seconds)
            Task { @MainActor in self?.lokalGespielt(spielt, positionMs: pos) }
        }
        sprungBeobachter = NotificationCenter.default.addObserver(
            forName: AVPlayerItem.timeJumpedNotification, object: nil, queue: .main
        ) { [weak self, weak neu] n in
            guard let neu, let eintrag = n.object as? AVPlayerItem, eintrag === neu.currentItem else { return }
            let pos = ZusammenSitzung.ms(neu.currentTime().seconds)
            Task { @MainActor in self?.lokalGesprungen(positionMs: pos) }
        }
        drift?.cancel()
        drift = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(2))
                self?.abgleichen(nurDrift: true)
            }
        }
        abgleichen()
    }

    private func loesen() {
        rateBeobachter?.invalidate()
        rateBeobachter = nil
        if let b = sprungBeobachter { NotificationCenter.default.removeObserver(b) }
        sprungBeobachter = nil
        drift?.cancel()
        drift = nil
        player = nil
    }

    /// Den Stand des Servers auf den Player übertragen. `nurDrift`: der
    /// regelmässige Blick, ob der Film noch mitläuft — dann nur springen,
    /// und nicht öfter als alle fünf Sekunden.
    public func abgleichen(nurDrift: Bool = false) {
        guard let p = player, let st = stand, p.currentItem?.status == .readyToPlay else { return }
        if nurDrift && Date() < gesendetBis { return }
        let jetzt = ZusammenSitzung.jetztMs()
        let a = ZusammenSitzung.abgleich(st, versatzMs: versatzMs, istMs: ZusammenSitzung.ms(p.currentTime().seconds),
                              spielt: p.rate > 0, nurDrift: nurDrift, jetztMs: jetzt)
        if nurDrift, a.springenMs != nil, Date().timeIntervalSince(letzterSprung) < 5 { return }
        if !a.nichts { ruheBis = Date().addingTimeInterval(1.5) }
        if let ms = a.springenMs {
            letzterSprung = Date()
            p.seek(to: CMTime(value: ms, timescale: 1000), toleranceBefore: .zero, toleranceAfter: .zero)
        }
        if let spielen = a.spielen {
            if spielen { p.play() } else { p.pause() }
        }
        angeglichen = true
    }
    #endif

    // MARK: Rechnen

    nonisolated static func jetztMs() -> Int64 { Int64((Date().timeIntervalSince1970 * 1000).rounded()) }

    nonisolated static func ms(_ sekunden: Double) -> Int64 {
        sekunden.isFinite ? Int64((sekunden * 1000).rounded()) : 0
    }

    /// Wo der Film laut Server zu `jetztMs` (eigene Uhr) steht.
    public nonisolated static func sollMs(_ st: ZusammenStand, versatzMs: Int64, jetztMs: Int64) -> Int64 {
        st.positionMs + (st.pausiert ? 0 : max(0, jetztMs + versatzMs - st.zeitMs))
    }

    /// Der reine Abgleich, ohne Zustand — so lässt er sich prüfen.
    public nonisolated static func abgleich(_ st: ZusammenStand, versatzMs: Int64, istMs: Int64, spielt: Bool,
                                            nurDrift: Bool, jetztMs: Int64) -> ZusammenAbgleich {
        if nurDrift && (st.pausiert || !spielt) { return ZusammenAbgleich(springenMs: nil, spielen: nil) }
        let soll = sollMs(st, versatzMs: versatzMs, jetztMs: jetztMs)
        let springen: Int64? = abs(soll - istMs) > 1000 ? soll : nil
        let spielen: Bool?
        if nurDrift {
            spielen = nil
        } else if st.pausiert && spielt {
            spielen = false
        } else if !st.pausiert && !spielt {
            spielen = true
        } else {
            spielen = nil
        }
        return ZusammenAbgleich(springenMs: springen, spielen: spielen)
    }

    /// „482913" → „482 913" zum Anzeigen.
    public nonisolated static func codeAnzeige(_ code: String?) -> String {
        guard let code, code.count == 6 else { return code ?? "" }
        return String(code.prefix(3)) + " " + String(code.suffix(3))
    }
}
