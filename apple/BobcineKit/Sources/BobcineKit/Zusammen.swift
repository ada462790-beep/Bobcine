// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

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
// müsste. Pause und Abspielen gleicht es immer an, die Stelle mit einem
// stillen Sprung, wenn sie mehr als eine Sekunde daneben liegt. Den Fortschritt schreibt jedes Gerät wie immer für sein eigenes
// Profil — dafür sorgt `Playback`, hier geschieht dazu nichts.
//
// Die Sitzung überdauert den nächsten Titel: Startet hier die nächste
// Folge, meldet `titelWechseln` sie an alle. Kommt der Wechsel von einem
// anderen Gerät, steht der neue Titel in `wechselZiel`, und die App öffnet
// ihn. Wer ihn nicht sehen darf, bekommt vom Server „ende" mit dem Grund
// „kein_zugriff". Stellen sind immer Gesamtstellen über alle Teile eines
// Films (wie `Playback` sie an den Server meldet), nicht die im Teil.
//
// Dieselbe Logik wie in bobcine-core (Zusammen.kt) und web/zusammen.js.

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
    let itemId: String?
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
        // Nach einem Netzwechsel kann die Anfrage an einer toten Leitung
        // hängen — dann soll der nächste Versuch bald kommen.
        let daten = try await request("POST", "/zusammen/ticket", body: Body(sitzung: sitzung), frist: 10)
        return try decode(ZusammenTicketAntwort.self, from: daten, path: "/zusammen/ticket").ticket
    }

    /// Der Schalter in der Verwaltung (Mac).
    public func adminZusammen() async throws -> ZusammenVerwaltung { try await get("/admin/zusammen") }

    public func adminZusammenSetzen(an: Bool) async throws -> ZusammenVerwaltung {
        struct Body: Encodable { let an: Bool }
        return try await send("PUT", "/admin/zusammen", body: Body(an: an))
    }
}

/// Der Unterschied der Uhren, geschätzt aus der Zeit in den Nachrichten des
/// Servers. Jede kommt mit der Verzögerung der Leitung an, und die schwankt:
/// Lädt der Film auf einer langsamen Leitung, sind es schnell ein, zwei
/// Sekunden. Verspätung macht den Wert nur kleiner — also gilt der grösste
/// der letzten paar. Sonst spränge der Film dort dauernd vor und zurück.
struct Uhrversatz {
    private var letzte: [Int64] = []

    mutating func neu(_ ms: Int64) -> Int64 {
        letzte.append(ms)
        if letzte.count > 12 { letzte.removeFirst() }
        return letzte.max() ?? ms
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
    /// Der Titel der Sitzung — wechselt mit der nächsten Folge.
    public private(set) var itemId: String
    /// Ein Titel, zu dem ein anderes Gerät die Sitzung gebracht hat und den
    /// die App noch öffnen muss (`titelGeoeffnet`).
    public private(set) var wechselZiel: String?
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
    @ObservationIgnored private var uhr = Uhrversatz()
    /// Eine Antwort des Servers steht aus.
    @ObservationIgnored private var wartet = false
    /// Der eigene Wechsel zum nächsten Titel, solange der Server ihn nicht bestätigt hat.
    @ObservationIgnored private var titelNachricht: String?
    /// Auf dieser Verbindung kam noch kein Stand.
    @ObservationIgnored private var frisch = true
    /// Bis dahin gilt nach einem Sprung eine grössere Toleranz — sonst
    /// spränge ein Gerät, das zum Laden etwas braucht, im Kreis.
    @ObservationIgnored private var ruhigBis = Date.distantPast
    /// Ein Sprung, den der Abgleich selbst angestossen hat: Ziel und bis wann
    /// sein Echo vom Player erwartet wird. Nur dieses Echo geht nicht hinaus.
    @ObservationIgnored private var eigenerSprungMs: Int64 = -1
    @ObservationIgnored private var eigenerSprungBis = Date.distantPast
    /// Erst nach dem ersten Abgleich meldet dieses Gerät eigene Aktionen —
    /// sonst schickte ein Gast beim Start seinen eigenen Stand an alle.
    @ObservationIgnored private var angeglichen = false
    @ObservationIgnored private var task: URLSessionWebSocketTask?
    @ObservationIgnored private var lauf: Task<Void, Never>?
    @ObservationIgnored private var puls: Task<Void, Never>?
    @ObservationIgnored private var drift: Task<Void, Never>?
    @ObservationIgnored private var aus = false
    #if canImport(AVFoundation)
    @ObservationIgnored private weak var playback: Playback?
    /// Bis dahin startet ein anderer Teil des Films — kein zweiter Start.
    @ObservationIgnored private var teilWechselBis = Date.distantPast
    @ObservationIgnored private weak var player: AVPlayer?
    @ObservationIgnored private var rateBeobachter: NSKeyValueObservation?
    @ObservationIgnored private var sprungBeobachter: NSObjectProtocol?
    @ObservationIgnored private var bereitBeobachter: NSKeyValueObservation?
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
        self.versatzMs = uhr.neu(ZusammenSitzung.begrenzt(antwort.jetztMs) - ZusammenSitzung.jetztMs())
        let ticket = antwort.ticket
        lauf = Task { [weak self] in await self?.laufen(ticket: ticket) }
        // Alle 25 Sekunden ein Lebenszeichen — der Server legt nach 75
        // Sekunden Stille auf. Bleibt die Antwort aus (auch auf eine Pause
        // oder einen Sprung), ist die Verbindung tot: Nach einem
        // Netzwechsel merkt es das Gerät sonst lange nicht.
        puls = Task { [weak self] in
            // In Takten gezählt, nicht an der Uhr: War das Gerät selbst
            // beschäftigt, liegt die Antwort vielleicht schon bereit und
            // kam nur noch nicht dran.
            var takte = 0, still = 0
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard let self else { return }
                takte += 1
                still = self.wartet ? still + 1 : 0
                if still > Self.antwortTakte {
                    still = 0
                    self.wartet = false
                    await self.client.neueVerbindungen()
                    self.task?.cancel()
                }
                if takte % 25 == 0 { self.verbindungPruefen() }
            }
        }
    }

    /// So lange darf der Server auf Ping, Pause oder Sprung schweigen. Auf
    /// einer vollen Leitung kommt eine Antwort auch zehn Sekunden zu spät.
    nonisolated static let antwortTakte = 15
    /// So lange versucht ein Gerät, nach einem Abriss zurückzukommen.
    nonisolated static let zurueckFrist = Duration.seconds(300)

    /// Nachsehen, ob die Verbindung noch trägt — auch gleich nach einem
    /// Netzwechsel (`Session.netzGewechselt`).
    public func verbindungPruefen() {
        antwortErwarten(ZusammenSitzung.text(["art": "ping"]))  // sprache: fest (Kennung des Servers)
    }

    /// Senden, worauf der Server immer antwortet.
    private func antwortErwarten(_ text: String?) {
        guard task != nil else { return }
        wartet = true
        Task { await senden(text) }
    }

    // MARK: Melden

    /// Der Player hat angefangen oder aufgehört zu spielen. Stimmt das mit
    /// dem Stand überein, war es der Abgleich selbst (oder es ist ohnehin
    /// so) — sonst hat jemand hier gedrückt, und es geht an alle.
    public func lokalGespielt(_ spielt: Bool, positionMs: Int64) {
        guard angeglichen else { return }
        if let st = stand, st.pausiert == !spielt { return }
        melden(spielt ? "play" : "pause", positionMs: positionMs)  // sprache: fest (Kennung des Servers)
    }

    /// Der Player ist gesprungen: Ausser dem Echo eines eigenen Abgleichs
    /// hat jemand hier gespult.
    public func lokalGesprungen(positionMs: Int64) {
        guard angeglichen else { return }
        if Date() < eigenerSprungBis, abs(positionMs - eigenerSprungMs) < 500 {
            eigenerSprungBis = .distantPast
            return
        }
        ruhigBis = Date().addingTimeInterval(3)
        melden("seek", positionMs: positionMs)  // sprache: fest (Kennung des Servers)
    }

    private func melden(_ art: String, positionMs: Int64) {
        let pos = max(0, positionMs)
        // Bis die Antwort des Servers da ist, gilt die eigene Aktion schon
        // hier — sonst holte der nächste Abgleich den alten Stand zurück.
        let pausiert = art == "pause" ? true : art == "play" ? false : (stand?.pausiert ?? false)  // sprache: fest (Kennung des Servers)
        stand = ZusammenStand(positionMs: pos, pausiert: pausiert, zeitMs: ZusammenSitzung.jetztMs() + versatzMs)
        antwortErwarten(ZusammenSitzung.text(["art": art, "positionMs": pos]))  // sprache: fest (Kennung des Servers)
    }

    /// Hier startet ein anderer Titel (die nächste Folge): Die Sitzung geht
    /// mit. Der Server prüft, wer ihn sehen darf; die anderen öffnen ihn.
    public func titelWechseln(itemId neu: String, positionMs: Int64, pausiert: Bool) {
        let pos = max(0, positionMs)
        itemId = neu
        wechselZiel = nil
        angeglichen = false
        stand = ZusammenStand(positionMs: pos, pausiert: pausiert, zeitMs: ZusammenSitzung.jetztMs() + versatzMs)
        let text = ZusammenSitzung.text(["art": "titel", "itemId": neu, "positionMs": pos, "pausiert": pausiert])  // sprache: fest (Kennung des Servers)
        titelNachricht = text
        Task { await senden(text) }
    }

    /// Die App hat den Titel aus `wechselZiel` geöffnet.
    public func titelGeoeffnet(_ id: String) {
        if wechselZiel == id { wechselZiel = nil }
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
        var wegSeit: ContinuousClock.Instant?
        while !aus, endeGrund == nil, !Task.isCancelled {
            if ticket == nil {
                do {
                    ticket = try await client.zusammenTicket(sitzung: sitzung)
                } catch BobcineError.server(_, let status) where status == 404 || status == 401 {
                    // Nur der Server weiss, ob es die Sitzung noch gibt.
                    beenden("vorbei")  // sprache: fest (Kennung des Servers)
                    return
                } catch {
                    ticket = nil
                }
            }
            if let t = ticket {
                ticket = nil
                let ws = await client.webSocket("/zusammen/verbindung", ["ticket": t])
                wartet = true  // auch der Handschlag darf nicht ewig dauern
                frisch = true
                task = ws
                ws.resume()
                NSLog("PROBE ws-los: %@ host=%@", ws.originalRequest?.url?.host ?? "-", ws.originalRequest?.value(forHTTPHeaderField: "Host") ?? "-")
                do {
                    while !aus {
                        let m = try await ws.receive()
                        NSLog("PROBE ws-nachricht")
                        versuche = 0
                        wegSeit = nil
                        wartet = false
                        if case .string(let text) = m, verarbeiten(text) {
                            ws.cancel(with: .normalClosure, reason: nil)
                            task = nil
                            return
                        }
                    }
                } catch {
                    NSLog("PROBE ws-ende: %@ antwort=%@ zu=%d", String(describing: error as NSError), String(describing: ws.response), ws.closeCode.rawValue)
                }
                task = nil
            }
            if aus || endeGrund != nil { return }
            // Kurz weg (Netzwechsel): Auf den Gastgeber wartet der Server eine
            // Minute; ein Gast findet die Sitzung auch später noch.
            versuche += 1
            let seit = wegSeit ?? .now
            wegSeit = seit
            if ContinuousClock.now - seit > Self.zurueckFrist { beenden("verbindung"); return }  // sprache: fest (Kennung des Servers)
            try? await Task.sleep(for: .seconds(min(versuche, 5)))
        }
    }

    /// Eine Nachricht des Servers. true: die Sitzung ist zu Ende.
    private func verarbeiten(_ text: String) -> Bool {
        guard let n = try? JSONDecoder().decode(ZusammenNachricht.self, from: Data(text.utf8)) else { return false }
        if let j = n.jetztMs { versatzMs = uhr.neu(ZusammenSitzung.begrenzt(j) - ZusammenSitzung.jetztMs()) }
        switch n.art {
        case "stand":
            let erster = frisch
            frisch = false
            if let id = n.itemId, id != itemId {
                // Nach einem Abriss: Unser Wechsel kam nicht an — oder die
                // Sitzung schaut inzwischen einen anderen Titel. Sonst ist es
                // ein Stand des vorigen Titels und gilt nicht mehr.
                if erster, let meiner = titelNachricht { Task { await senden(meiner) } }
                else if erster, !id.isEmpty { titelGekommen(id, n) }
                break
            }
            titelNachricht = nil
            if let st = n.stand { stand = st }
            abgleichen()
        case "titel":  // sprache: fest (Kennung des Servers)
            guard let id = n.itemId, !id.isEmpty else { break }
            titelGekommen(id, n)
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

    /// Die Sitzung schaut `id` — ein anderes Gerät hat gewechselt, oder der
    /// Server bestätigt den eigenen Wechsel.
    private func titelGekommen(_ id: String, _ n: ZusammenNachricht) {
        titelNachricht = nil
        stand = n.stand ?? ZusammenStand(positionMs: 0, pausiert: false, zeitMs: n.jetztMs ?? ZusammenSitzung.jetztMs())
        if id != itemId {
            itemId = id
            wechselZiel = id
            angeglichen = false
        } else {
            abgleichen()
        }
    }

    private func beenden(_ grund: String) {
        guard endeGrund == nil else { return }
        endeGrund = grund
        aufhoeren()
        if !aus { beiEnde?(self) }
    }

    // MARK: Player

    #if canImport(AVFoundation)
    /// Die Wiedergabe anbinden. Ein neuer Player (andere Fassung, nächster
    /// Teil) ersetzt den alten.
    public func anbinden(_ wiedergabe: Playback?) {
        playback = wiedergabe
        anbinden(player: wiedergabe?.player)
    }

    /// Was vor dem laufenden Teil liegt, in Millisekunden — bei einer
    /// einzelnen Datei 0.
    private var vorherMs: Int64 {
        guard let pb = playback, let teile = pb.teile else { return 0 }
        return ZusammenSitzung.ms(teile.vorher(pb.teil))
    }

    private func anbinden(player neu: AVPlayer?) {
        guard neu !== player else { return }
        loesen()
        player = neu
        angeglichen = false
        guard let neu, !beendet else { return }
        rateBeobachter = neu.observe(\.rate, options: [.new]) { [weak self] p, _ in
            let spielt = p.rate > 0
            let pos = ZusammenSitzung.ms(p.currentTime().seconds)
            let melden: @MainActor @Sendable () -> Void = {
                guard let self else { return }
                self.lokalGespielt(spielt, positionMs: pos + self.vorherMs)
            }
            // Gleich, nicht erst im nächsten Durchgang: Lief dazwischen der
            // Abgleich, spielte er weiter, was jemand eben angehalten hat.
            if Thread.isMainThread { MainActor.assumeIsolated(melden) } else { Task(operation: melden) }
        }
        sprungBeobachter = NotificationCenter.default.addObserver(
            forName: AVPlayerItem.timeJumpedNotification, object: nil, queue: .main
        ) { [weak self, weak neu] n in
            guard let neu, let eintrag = n.object as? AVPlayerItem, eintrag === neu.currentItem else { return }
            let pos = ZusammenSitzung.ms(neu.currentTime().seconds)
            Task { @MainActor in
                guard let self else { return }
                self.lokalGesprungen(positionMs: pos + self.vorherMs)
            }
        }
        // Fertig geladen: den letzten Stand anwenden, auch einen, der
        // während des Ladens kam.
        bereitBeobachter = neu.observe(\.currentItem?.status, options: [.new]) { [weak self] p, _ in
            guard p.currentItem?.status == .readyToPlay else { return }
            Task { @MainActor in self?.abgleichen() }
        }
        drift?.cancel()
        drift = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                self?.abgleichen()
            }
        }
        abgleichen()
    }

    private func loesen() {
        rateBeobachter?.invalidate()
        rateBeobachter = nil
        if let b = sprungBeobachter { NotificationCenter.default.removeObserver(b) }
        sprungBeobachter = nil
        bereitBeobachter?.invalidate()
        bereitBeobachter = nil
        drift?.cancel()
        drift = nil
        player = nil
    }

    /// Den Stand des Servers auf den Player übertragen — bei jedem neuen
    /// Stand, wenn der Player bereit wird, und jede Sekunde. Pause und
    /// Abspielen immer (auch während der Player lädt), die Stelle, sobald er
    /// bereit ist.
    public func abgleichen() {
        guard let p = player, let st = stand else { return }
        // Hier läuft (noch) ein anderer Titel als der der Sitzung.
        if let pb = playback, pb.item?.id != itemId { return }
        let vorher = vorherMs
        let bereit = p.currentItem?.status == .readyToPlay
        let a = ZusammenSitzung.abgleich(st, versatzMs: versatzMs, istMs: ZusammenSitzung.ms(p.currentTime().seconds) + vorher,
                              spielt: p.rate > 0, bereit: bereit, nachSprung: Date() < ruhigBis,
                              jetztMs: ZusammenSitzung.jetztMs())
        if let ms = a.springenMs {
            ruhigBis = Date().addingTimeInterval(3)
            if let imTeil = ZusammenSitzung.imTeil(ms, vorherMs: vorher, teilMs: ZusammenSitzung.ms(playback?.duration ?? 0),
                                                    mehrereTeile: playback?.teile?.mehrere ?? false) {
                eigenerSprungMs = ms
                eigenerSprungBis = Date().addingTimeInterval(3)
                p.seek(to: CMTime(value: imTeil, timescale: 1000), toleranceBefore: .zero, toleranceAfter: .zero)
            } else if Date() >= teilWechselBis, let pb = playback, let item = pb.item {
                // Die Stelle liegt in einem anderen Teil: ihn dort starten,
                // wie der Browser (filmSprung). Der neue Player wird danach
                // angebunden und gleicht sich an.
                teilWechselBis = Date().addingTimeInterval(8)
                let fassung = pb.fassungId
                Task { await pb.start(item: item, from: Double(ms) / 1000, datei: fassung) }
            }
        }
        if let spielen = a.spielen {
            if spielen { p.play() } else { p.pause() }
        }
        if bereit { angeglichen = true }
    }
    #endif

    // MARK: Rechnen

    nonisolated static func jetztMs() -> Int64 { Int64((Date().timeIntervalSince1970 * 1000).rounded()) }

    nonisolated static func ms(_ sekunden: Double) -> Int64 {
        sekunden.isFinite ? Int64((max(-1e9, min(sekunden, 1e9)) * 1000).rounded()) : 0
    }

    /// Eine Zeit aus einer Nachricht, so begrenzt, dass das Rechnen damit nie
    /// überläuft (das brächte die App zum Absturz). Echte Werte berührt es nicht.
    nonisolated static func begrenzt(_ ms: Int64) -> Int64 { max(-1 << 52, min(ms, 1 << 52)) }

    /// Wo der Film laut Server zu `jetztMs` (eigene Uhr) steht.
    public nonisolated static func sollMs(_ st: ZusammenStand, versatzMs: Int64, jetztMs: Int64) -> Int64 {
        begrenzt(st.positionMs) + (st.pausiert ? 0 : max(0, jetztMs + begrenzt(versatzMs) - begrenzt(st.zeitMs)))
    }

    /// Der reine Abgleich, ohne Zustand — so lässt er sich prüfen. Pause und
    /// Abspielen gelten immer; die Stelle nur, wenn der Player `bereit` ist,
    /// und kurz nach einem Sprung (`nachSprung`) erst ab 2,5 Sekunden.
    public nonisolated static func abgleich(_ st: ZusammenStand, versatzMs: Int64, istMs: Int64, spielt: Bool,
                                            bereit: Bool, nachSprung: Bool, jetztMs: Int64) -> ZusammenAbgleich {
        let spielen: Bool?
        if st.pausiert && spielt {
            spielen = false
        } else if !st.pausiert && !spielt {
            spielen = true
        } else {
            spielen = nil
        }
        guard bereit else { return ZusammenAbgleich(springenMs: nil, spielen: spielen) }
        let soll = sollMs(st, versatzMs: versatzMs, jetztMs: jetztMs)
        let grenze: Int64 = nachSprung ? 2500 : 1000
        let springen: Int64? = abs(soll - istMs) > grenze ? soll : nil
        return ZusammenAbgleich(springenMs: springen, spielen: spielen)
    }

    /// Eine Gesamtstelle (über alle Teile) als Stelle im laufenden Teil —
    /// nil, wenn sie in einem anderen Teil liegt. Bei einer einzelnen Datei
    /// ist die Gesamtstelle die Stelle.
    public nonisolated static func imTeil(_ gesamtMs: Int64, vorherMs: Int64, teilMs: Int64, mehrereTeile: Bool) -> Int64? {
        guard mehrereTeile else { return max(0, gesamtMs) }
        let ms = gesamtMs - vorherMs
        if ms < 0 || (teilMs > 0 && ms >= teilMs) { return nil }
        return ms
    }

    /// „482913" → „482 913" zum Anzeigen.
    public nonisolated static func codeAnzeige(_ code: String?) -> String {
        guard let code, code.count == 6 else { return code ?? "" }
        return String(code.prefix(3)) + " " + String(code.suffix(3))
    }
}
