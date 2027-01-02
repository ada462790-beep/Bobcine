// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import CryptoKit
import Foundation

/// Zwei Wege zum selben Server: die Adresse im Heimnetz (oder über den
/// Vermittler) und die eigene Adresse von aussen, die der Besitzer in der
/// Verwaltung einträgt („https://name.synology.me" hinter einem
/// Reverse-Proxy). Der Server nennt sie zu Hause in /hello und beim
/// Anmelden als „adresseAussen". Wie `Aussenweg` in bobcine-core (Android).
///
/// Die Reihenfolge: zuerst die Adresse zu Hause, mit kurzer Frist
/// (`vorsprung`) und gleichzeitig die von aussen. Dabei gilt:
///
///  - Der festgenagelte Fingerabdruck gehört zur Adresse zu Hause. Unter
///    einer Adresse von aussen gilt die gewöhnliche Prüfung des Systems.
///    Erkennt es das Zertifikat nicht an (der Server stellt es selbst
///    aus), muss der Beweis dieses Zertifikat einschliessen (v2); danach
///    gilt genau dieses (`ausweisen`).
///  - Das Token geht erst dorthin, wenn /hello dort dieselbe Kennung nennt
///    wie zu Hause UND der Server dort bewiesen hat, dass er das Token
///    kennt (`beweisen`, POST /hello/beweis). Die Kennung allein ist
///    öffentlich — wer zu Hause ein falsches /hello unterschiebt, könnte
///    sonst eine eigene Adresse mit der echten Kennung eintragen lassen.
///    /hello und der Beweis gehen immer ohne Token.
///  - Ohne Token (nicht angemeldet) gibt es keinen Beweis — und darum auch
///    keinen Wechsel nach aussen: PIN, Passwort und Anmeldecodes gingen
///    sonst ungeprüft dorthin.
///  - Ein Server ohne den Beweis (404, zu alt) bekommt kein Token von
///    aussen (`BobcineError.serverZuAlt`), auch wenn die Kennung stimmt.
///  - Eine http://-Adresse nimmt die App aus der Liste nur, wo sie nicht
///    durchs Internet führt (`privat`); ein älterer Server konnte noch eine
///    nennen — die Verwaltung warnte den Besitzer davor deutlich.
///  - Ohne Adresse von aussen (ältere Server, nichts eingetragen) bleibt
///    alles wie bisher.
///  - Zu Hause unter http genügt die Kennung ebenso wenig: In einem fremden
///    WLAN mit derselben Adresse kann jemand die kopierte Kennung zeigen.
///    Hat der Server dort einmal bewiesen, dass er das Token kennt
///    (`heimPflicht`), verlangt die App den Beweis in jedem neuen Netz,
///    bevor das Token hingeht. Wo er nie gelingt (Docker-Bridge, ältere
///    Server), bleibt es wie bisher — niemand wird ausgesperrt.
public enum Aussenweg {
    /// So lange wartet die App aufs Heimnetz, bevor sie es von aussen versucht.
    public static let halloFrist: TimeInterval = 4
    /// Dasselbe, wenn es keine andere Adresse gibt, und von aussen. Länger,
    /// weil ein NAS erst aufwachen muss — aber nicht die 60 s, die das System
    /// sonst wartet. Die Seite „nicht erreichbar" steht schon vorher da
    /// (`Wacht.geduld`); so lange läuft nur der Versuch im Hintergrund.
    static let alleinFrist: TimeInterval = 10
    /// /hello und der Beweis unter einer gespeicherten Adresse von aussen. Ein
    /// kleines NAS braucht manchmal Sekunden für eine Antwort; mit vier kam
    /// die App dort nie hinein, auch nicht beim zehnten Versuch. Es kostet
    /// nichts: Die Seite „nicht erreichbar" steht trotzdem nach `Wacht.geduld`
    /// da, und die erste gute Antwort gewinnt sofort.
    static let aussenFrist: TimeInterval = 10
    static let beweisFrist: TimeInterval = 10
    /// Dasselbe im Hintergrund, während die Seite schon dasteht: Ein Server,
    /// der nur sehr langsam antwortet, soll irgendwann doch drankommen.
    static let langeFrist: TimeInterval = 20
    /// /hello unter einer getippten Adresse, wo mehrere Stellen in Frage kommen.
    static let suchFrist: TimeInterval = 4
    /// Dasselbe für einen Link: Hier gibt es nur diese eine Adresse, und es
    /// ist das erste Mal. Name, Verbindung und Zertifikat sind noch nirgends
    /// gemerkt, das Mobilnetz wacht erst auf, das NAS vielleicht auch.
    static let linkFrist: TimeInterval = 10
    /// So lange beginnt die App bei einem Link noch einen neuen Anlauf.
    static let linkGeduld: TimeInterval = 15
    /// Einlösen und Anmelden von unterwegs: nicht abbrechen, während der
    /// Server noch rechnet — die Einladung wäre dann verbraucht, und niemand
    /// wäre drin.
    static let einmalFrist: TimeInterval = 30
    /// So lange hat das Heimnetz den Vortritt, bevor auch von aussen
    /// gefragt wird — zu Hause geht so meist gar nichts hinaus.
    static let vorsprung: Duration = .milliseconds(300)
    /// Von aussen ist schon jemand da: So lange wartet die Wahl noch auf zu Hause.
    static let nachsicht: Duration = .milliseconds(600)

    /// Die Adressen aus `adressenAussen` in Normalform, höchstens sechs.
    /// `http` nur, wo die Leitung schon verschlüsselt ist (VPN) oder die
    /// Adresse gar nicht ins Internet führt.
    public static func sauberListe(_ roh: [String]) -> [URL] {
        var gut: [URL] = []
        for text in roh.prefix(6) {
            guard let url = saubern(text), url.scheme == "https" || privat(url.host ?? ""), !gut.contains(url) else { continue }
            gut.append(url)
        }
        return gut
    }

    /// Ein Host, zu dem http erlaubt ist: private Adressen, Tailscale/CGNAT
    /// (100.64/10) und `*.ts.net`.
    static func privat(_ host: String) -> Bool {
        let h = host.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if h.hasSuffix(".ts.net") { return true }
        if h.hasPrefix("fd"), h.contains(":") { return true }
        let t = h.split(separator: ".", omittingEmptySubsequences: false).map { UInt8($0) }
        guard t.count == 4, let a = t[0], let b = t[1], t[2] != nil, t[3] != nil else { return false }
        return a == 10 || (a == 172 && (16...31).contains(b)) || (a == 192 && b == 168) || (a == 100 && (64...127).contains(b))
    }

    /// Alle Wege von aussen, die die App benutzen darf — der zuletzt gute
    /// zuerst. Ein älterer Server nennt nur einen (`fuer`).
    public static func aussenwege(_ eintrag: ServerEintrag) -> [URL] {
        guard let liste = eintrag.adressenAussen else { return [fuer(eintrag)].compactMap { $0 } }
        guard !(eintrag.kennung ?? "").isEmpty else { return [] }
        var wege = liste.filter { $0 != eintrag.adresse }
        if let z = eintrag.zuletztAussen, let i = wege.firstIndex(of: z) { wege.insert(wege.remove(at: i), at: 0) }
        return wege
    }

    /// Was der Server als „adresseAussen" nennt, in Normalform — oder nil.
    /// Nur http und https, ein Name, kein Benutzer, kein Pfad.
    public static func saubern(_ roh: String?) -> URL? {
        var text = (roh ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        while text.hasSuffix("/") { text.removeLast() }
        guard !text.isEmpty, text.count <= 300,
              let teile = URLComponents(string: text),
              let schema = teile.scheme?.lowercased(), schema == "https" || schema == "http",
              let host = teile.host, !host.isEmpty,
              teile.user == nil, teile.password == nil,
              teile.path.isEmpty, teile.query == nil, teile.fragment == nil
        else { return nil }
        var neu = URLComponents()
        neu.scheme = schema
        neu.host = host.lowercased()
        neu.port = teile.port
        return neu.url
    }

    /// Die Adresse von aussen dieses Servers, wenn die App sie benutzen
    /// darf: bekannt, nicht dieselbe wie zu Hause, und mit einer Kennung,
    /// die sich dort prüfen lässt. Sonst nil — dann gibt es nur den Weg zu Hause.
    public static func fuer(_ eintrag: ServerEintrag) -> URL? {
        guard let a = eintrag.adresseAussen, !(eintrag.kennung ?? "").isEmpty else { return nil }
        if ServerEintrag.kurz(a).lowercased() == ServerEintrag.kurz(eintrag.adresse).lowercased(),
           a.scheme == eintrag.adresse.scheme { return nil }
        return a
    }

    /// Den Client auf die Adresse zu Hause stellen — samt ihrem Fingerabdruck.
    public static func zuHause(_ client: APIClient, _ eintrag: ServerEintrag) async {
        await client.setBaseURL(eintrag.adresse)
        await client.pinnen(eintrag.fingerabdruck)
    }

    /// Ob ein Fehler zu Hause heisst: lieber von aussen versuchen. Keine
    /// Antwort, oder eine, die nicht von Bobcine kommt (ein anderes Gerät
    /// unter derselben Adresse in einem fremden Netz). Ein Abbruch nicht.
    static func ausweichen(_ error: any Error) -> Bool {
        switch error as? BobcineError {
        case .unreachable?, .mismatch?, .server?, .heimNichtBewiesen?, .nurVerschluesselt?: true
        default: false
        }
    }

    /// Eine Adresse ohne Schrägstrich am Ende — zum Vergleichen.
    static func ohneSchraegstrich(_ url: URL) -> URL {
        URL(string: beweisAdresse(url)) ?? url
    }

    /// Ob der Beweis unter der Adresse zu Hause etwas bedeutet: http ohne
    /// festgenageltes Zertifikat (über https prüft schon das Zertifikat) und
    /// eine gemerkte Kennung. Der Server erbringt ihn dort nur für Anfragen,
    /// die nachweislich von zu Hause kommen — hinter einer Docker-Bridge
    /// etwa nie. Darum ist er erst Pflicht, wenn er einmal geklappt hat
    /// (`ServerEintrag.heimBeweis`, `heimPflicht`); vorher versucht die App
    /// ihn nur, um das zu lernen.
    public static func heimPruefbar(_ eintrag: ServerEintrag) -> Bool {
        eintrag.adresse.scheme?.lowercased() == "http" && Pinnen.saubern(eintrag.fingerabdruck) == nil
            && !(eintrag.kennung ?? "").isEmpty
    }

    /// Muss der Server unter der Adresse zu Hause den Beweis erbringen,
    /// bevor das Token hingeht? Ja, wenn er es dort schon einmal tat.
    public static func heimPflicht(_ eintrag: ServerEintrag) -> Bool {
        eintrag.heimBeweis && heimPruefbar(eintrag)
    }

    /// Nennt /hello zu Hause eine andere Kennung als gemerkt — ein anderer
    /// Bobcine-Server (ein fremdes Netz, oder der eigene, neu aufgesetzt)?
    public static func fremd(_ eintrag: ServerEintrag, _ hello: Hello) -> Bool {
        let alt = eintrag.kennung ?? "", neu = hello.kennung ?? ""
        return !alt.isEmpty && !neu.isEmpty && alt != neu
    }

    /// Der Beweis unter der Adresse zu Hause (`beweisen`); `hello` ist die
    /// Antwort auf /hello dort. nil heisst: erbracht. Sonst der Grund —
    /// `BobcineError.heimNichtBewiesen`, wenn dort etwas antwortet, das ihn
    /// nicht erbringt (keine oder eine andere Kennung, ein falscher Beweis,
    /// keiner (404), eine unlesbare Antwort), oder der Fehler der Leitung.
    /// Das Token geht dabei nicht über die Leitung.
    public static func heimBeweisen(_ client: APIClient, _ eintrag: ServerEintrag, hello: Hello,
                                    token: String) async -> (any Error)? {
        guard let k = eintrag.kennung, !k.isEmpty, hello.kennung == k else {
            return BobcineError.heimNichtBewiesen
        }
        do {
            try await beweisen(client, eintrag.adresse, token: token, kennung: k)
            return nil
        } catch let e as BobcineError where e.aussenAbgelehnt {
            return BobcineError.heimNichtBewiesen
        } catch {
            return error
        }
    }

    /// Darf das Token an die Adresse zu Hause, ausserhalb der Wegwahl —
    /// etwa zum Abmelden eines Servers, der gerade entfernt wird? Ja, wenn
    /// dort kein Beweis Pflicht ist (`heimPflicht`) oder er jetzt gelingt.
    /// Fragt mit einem eigenen Client, ohne Token.
    public static func heimSicher(_ eintrag: ServerEintrag, token: String) async -> Bool {
        guard heimPflicht(eintrag) else { return true }
        let client = APIClient(baseURL: eintrag.adresse)
        guard let h = try? await client.hello(unter: eintrag.adresse, abdruck: nil, frist: halloFrist) else {
            return false
        }
        return await heimBeweisen(client, eintrag, hello: h, token: token) == nil
    }

    /// Was die Wahl des Wegs ergab.
    public struct Weg: Sendable {
        public let hello: Hello
        public let aussen: Bool
        /// Der Server hat zu Hause eben den Beweis erbracht (dann merkt sich
        /// die Liste das, `TokenStore.heimBewiesen`).
        public let heimBewiesen: Bool
        public let adresse: URL
        /// Von aussen: das Zertifikat, mit dem er sich auswies — nil, wenn
        /// das System es anerkennt.
        public let zertifikat: String?
    }

    /// Was ein einzelner Weg ergab.
    private enum Fund: Sendable {
        case heim(Hello, bewiesen: Bool)
        case heimFremd(Hello)
        case heimNein(any Error)
        case aussen(URL, Hello, String?)
        case aussenNein(URL, any Error)
        case nachsichtUm
    }

    /// Der Weg zu Hause, mit seinen eigenen Regeln.
    private static func heimFragen(_ client: APIClient, _ eintrag: ServerEintrag, token: String, lange: Bool) async -> Fund {
        do {
            let h = try await client.hello(unter: eintrag.adresse, abdruck: eintrag.fingerabdruck,
                                           frist: lange ? alleinFrist : halloFrist)
            if !token.isEmpty, fremd(eintrag, h) { return .heimFremd(h) }
            guard !token.isEmpty, heimPruefbar(eintrag) else { return .heim(h, bewiesen: false) }
            guard let grund = await heimBeweisen(client, eintrag, hello: h, token: token) else {
                return .heim(h, bewiesen: true)
            }
            // Noch nie bewiesen (hinter einer Docker-Bridge, ein
            // älterer Server): wie bisher. Schon einmal, jetzt nicht:
            // Was hier antwortet, ist nicht dieser Server.
            return eintrag.heimBeweis ? .heimNein(grund) : .heim(h, bewiesen: false)
        } catch {
            return .heimNein(error)
        }
    }

    /// Den Weg wählen und den Client darauf einstellen.
    ///
    /// Zu Hause und alle Adressen von aussen laufen gleichzeitig, das
    /// Heimnetz mit `vorsprung`. Zu Hause gewinnt, wenn es antwortet und
    /// seine Regeln erfüllt; sonst die erste Adresse von aussen, unter der
    /// sich der Server ausweist (`ausweisen`). Ist die von aussen zuerst
    /// fertig, bekommt das Heimnetz noch `nachsicht`. Mit `aussenZuerst` (es
    /// ging in dieser Sitzung zuletzt von aussen, und das Netz hat seither
    /// nicht gewechselt) entfällt der Vorsprung.
    ///
    /// Gefragt wird, ohne den Client umzustellen; erst das Ergebnis stellt
    /// ihn — einmal, am Ende. Was gleichzeitig lädt, geht so nie mit dem
    /// Token an eine ungeprüfte Adresse. Zeigt der Client unterdessen auf
    /// einen anderen Server (die Person hat gewechselt), bleibt er dort, und
    /// es kommt `CancellationError`.
    ///
    /// Zu Hause unter http (`heimPruefbar`) verlangt die App mit Token auch
    /// dort den Beweis. Hat der Server ihn dort schon einmal erbracht
    /// (`heimPflicht`) und gelingt er jetzt nicht, gilt die Adresse zu Hause
    /// nicht: dann die von aussen, sonst `BobcineError.heimNichtBewiesen`.
    /// Nennt /hello zu Hause eine andere Kennung (`fremd`), kommt die
    /// Antwort zurück, und die Sitzung schickt das Token nicht hin.
    ///
    /// Antwortet keine, steht der Client auf der Adresse zu Hause, und der
    /// Fehler von dort kommt zurück — ausser unter einer Adresse von aussen
    /// antwortet ein anderer Server (`BobcineError.andererServer`) oder
    /// einer ohne Beweis (`BobcineError.serverZuAlt`).
    ///
    /// `token`: das Token, das danach mitgeht (Vorgabe: das des Clients) —
    /// für den Beweis. Ohne Token nur der Weg zu Hause, ohne Beweis.
    ///
    /// `geduldig`: im Hintergrund, während die Seite schon dasteht — dann hat
    /// auch das Heimnetz länger Zeit.
    ///
    /// `gescheitert` erfährt von jedem Weg, der nicht trug, und warum — für
    /// die Seite „nicht erreichbar".
    public static func waehlen(_ client: APIClient, _ eintrag: ServerEintrag,
                               aussenZuerst: Bool = false,
                               geduldig: Bool = false,
                               token: String? = nil,
                               gescheitert: ((_ adresse: URL, _ aussen: Bool, _ grund: any Error) -> Void)? = nil)
        async throws -> Weg {
        let mitToken: String?
        if let token { mitToken = token } else { mitToken = await client.token }
        let schluessel = mitToken ?? ""
        let wege = schluessel.isEmpty ? [] : aussenwege(eintrag)
        let erlaubt = [eintrag.adresse] + wege + [eintrag.adresseAussen].compactMap { $0 } + (eintrag.adressenAussen ?? [])
        /// Den Client stellen — nur, solange er noch zu diesem Server gehört.
        func stellen(_ url: URL, _ abdruck: String?) async throws {
            try Task.checkCancellation()
            guard await client.wegStellen(url, abdruck: abdruck, falls: erlaubt) else { throw CancellationError() }
        }

        let gefunden: Fund = try await withThrowingTaskGroup(of: Fund.self) { gruppe in
            defer { gruppe.cancelAll() }
            gruppe.addTask { await heimFragen(client, eintrag, token: schluessel, lange: wege.isEmpty || geduldig) }
            for url in wege {
                gruppe.addTask {
                    if !(aussenZuerst && (url == eintrag.zuletztAussen || wege.count == 1)) {
                        try await Task.sleep(for: vorsprung)
                    }
                    do {
                        let (h, z) = try await ausweisen(client, url, eintrag, token: schluessel, geduldig: geduldig)
                        return .aussen(url, h, z)
                    } catch is CancellationError {
                        throw CancellationError()
                    } catch {
                        return .aussenNein(url, error)
                    }
                }
            }
            var daheim: (any Error)?, fremdesHallo: Hello?
            var heimOffen = true, offen = wege.count, bester: Fund?
            var abgelehnt: (any Error)?
            while let f = try await gruppe.next() {
                switch f {
                case .heim:
                    return f
                case .heimFremd(let h):
                    fremdesHallo = h
                    heimOffen = false
                case .heimNein(let e):
                    try Task.checkCancellation()
                    if e is CancellationError { throw e }
                    gescheitert?(eintrag.adresse, false, e)
                    guard ausweichen(e) else { return f }
                    daheim = e
                    heimOffen = false
                case .aussen:
                    offen -= 1
                    guard bester == nil else { break }
                    bester = f
                    gruppe.addTask {
                        try await Task.sleep(for: nachsicht)
                        return .nachsichtUm
                    }
                case .aussenNein(let url, let e):
                    offen -= 1
                    gescheitert?(url, true, e)
                    if (e as? BobcineError)?.aussenAbgelehnt == true, abgelehnt == nil { abgelehnt = e }
                case .nachsichtUm:
                    heimOffen = false
                }
                if !heimOffen, let bester { return bester }
                if !heimOffen, offen == 0 { break }
            }
            if let fremdesHallo { return .heimFremd(fremdesHallo) }
            if let abgelehnt {
                // „Zu Hause antwortet etwas Falsches" ist das Wichtigere.
                if case .heimNichtBewiesen? = daheim as? BobcineError { return .heimNein(BobcineError.heimNichtBewiesen) }
                return .aussenNein(eintrag.adresse, abgelehnt)
            }
            return .heimNein(daheim ?? BobcineError.heimNichtBewiesen)
        }

        switch gefunden {
        case .heim(let h, let bewiesen):
            try await stellen(eintrag.adresse, eintrag.fingerabdruck)
            return Weg(hello: h, aussen: false, heimBewiesen: bewiesen, adresse: eintrag.adresse, zertifikat: nil)
        case .heimFremd(let h):
            try await stellen(eintrag.adresse, eintrag.fingerabdruck)
            return Weg(hello: h, aussen: false, heimBewiesen: false, adresse: eintrag.adresse, zertifikat: nil)
        case .aussen(let url, let h, let zertifikat):
            try await stellen(url, zertifikat)
            return Weg(hello: h, aussen: true, heimBewiesen: false, adresse: url, zertifikat: zertifikat)
        case .heimNein(let e), .aussenNein(_, let e):
            try await stellen(eintrag.adresse, eintrag.fingerabdruck)
            throw e
        case .nachsichtUm:
            throw CancellationError()
        }
    }

    /// Weist sich unter dieser Adresse von aussen der richtige Server aus?
    /// Zurück kommen /hello und das Zertifikat, auf das danach alles
    /// festgenagelt wird (nil: das System erkennt es an).
    ///
    /// Erkennt das System das Zertifikat an, genügt der gewöhnliche Beweis.
    /// Sonst — der Server stellt es selbst aus — wird die Verbindung nur für
    /// /hello und den Beweis zugelassen, ohne Token, und der Beweis muss das
    /// Zertifikat einschliessen, das hier zu sehen war (v2). Ohne das
    /// könnte jemand dazwischen den Beweis einfach weiterreichen.
    static func ausweisen(_ client: APIClient, _ aussen: URL, _ eintrag: ServerEintrag,
                          token: String, geduldig: Bool = false) async throws -> (Hello, String?) {
        let blick = try await client.schauen(aussen, frist: geduldig ? langeFrist : aussenFrist)
        let h = blick.hello, auge = blick.auge, leitung = blick.ueber
        defer { leitung.finishTasksAndInvalidate() }
        guard let k = h.kennung, !k.isEmpty, k == eintrag.kennung else { throw BobcineError.andererServer }
        let gesehen = auge.gesehen
        let adresse = beweisAdresse(aussen), schluessel = beweisSchluessel(token), geraet = beweisGeraet(schluessel)
        let nonce = SymmetricKey(size: .bits256).withUnsafeBytes { base64url(Data($0)) }
        let antwort: String
        do {
            antwort = gesehen == nil
                ? try await client.beweis1(unter: blick.basis, ueber: leitung, adresse: adresse, nonce: nonce, geraet: geraet)
                : try await client.beweis2(unter: blick.basis, ueber: leitung, adresse: adresse, nonce: nonce, geraet: geraet,
                                           frist: geduldig ? langeFrist : beweisFrist)
        } catch let e as BobcineError {
            switch e {
            case .server(_, 404), .server(_, 400): throw BobcineError.serverZuAlt
            case .mismatch: throw BobcineError.andererServer
            default: throw e
            }
        }
        // Dieselbe Leitung, dasselbe Zertifikat (ZertifikatAuge achtet darauf).
        guard auge.gesehen == gesehen,
              gleich(beweisRechnen(schluessel, nonce: nonce, kennung: k, adresse: adresse, gesehen: gesehen), antwort)
        else { throw BobcineError.andererServer }
        return (h, gesehen)
    }

    // MARK: - Beweis

    private static let beweisPraefix = "bobcine-beweis-v1|"

    static func base64url(_ d: Data) -> String {
        d.base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }

    /// Der Schlüssel des Beweises: SHA-256 über das Token — genau das, was
    /// der Server statt des Tokens speichert.
    public static func beweisSchluessel(_ token: String) -> Data {
        Data(SHA256.hash(data: Data(token.utf8)))
    }

    /// Unter diesem Namen findet der Server das Token: die ersten 8 Byte
    /// von SHA-256 über den Schlüssel, als Hex. Verrät den Schlüssel nicht.
    public static func beweisGeraet(_ schluessel: Data) -> String {
        Data(SHA256.hash(data: schluessel)).prefix(8).map { String(format: "%02x", $0) }.joined()
    }

    /// Der Beweis, wie der Server ihn rechnet (server/internal/api/hallo_beweis.go).
    ///
    /// Mit `gesehen` (v2) gehört das Zertifikat dazu, das auf dieser
    /// Verbindung zu sehen war.
    public static func beweisRechnen(_ schluessel: Data, nonce: String, kennung: String, adresse: String,
                                     gesehen: String? = nil) -> String {
        let text = gesehen.map { "bobcine-beweis-v2|" + nonce + "|" + kennung + "|" + adresse + "|" + $0 }
            ?? beweisPraefix + nonce + "|" + kennung + "|" + adresse
        let mac = HMAC<SHA256>.authenticationCode(for: Data(text.utf8),
                                                  using: SymmetricKey(data: schluessel))
        return base64url(Data(mac))
    }

    /// Die Adresse so, wie sie im Beweis steht: ohne Schrägstrich am Ende.
    static func beweisAdresse(_ basis: URL) -> String {
        var t = basis.absoluteString
        while t.hasSuffix("/") { t.removeLast() }
        return t
    }

    /// Gleich lang und gleich, Byte für Byte in konstanter Zeit verglichen.
    static func gleich(_ a: String, _ b: String) -> Bool {
        let x = Array(a.utf8), y = Array(b.utf8)
        guard x.count == y.count else { return false }
        var unterschied: UInt8 = 0
        for i in 0..<x.count { unterschied |= x[i] ^ y[i] }
        return unterschied == 0
    }

    /// Beweist der Server unter `aussen`, dass er das Token kennt? Eine
    /// frische Zufallszahl hin, der HMAC zurück, verglichen in konstanter
    /// Zeit. Das Token selbst geht dabei nicht über die Leitung.
    public static func beweisen(_ client: APIClient, _ aussen: URL, token: String, kennung: String) async throws {
        let adresse = beweisAdresse(aussen)
        let nonce = SymmetricKey(size: .bits256).withUnsafeBytes { base64url(Data($0)) }
        let schluessel = beweisSchluessel(token)
        let antwort: String
        do {
            antwort = try await client.beweis(unter: aussen, adresse: adresse, nonce: nonce,
                                              geraet: beweisGeraet(schluessel))
        } catch let e as BobcineError {
            switch e {
            case .server(_, 404): throw BobcineError.serverZuAlt
            case .mismatch: throw BobcineError.andererServer
            default: throw e
            }
        }
        guard gleich(beweisRechnen(schluessel, nonce: nonce, kennung: kennung, adresse: adresse), antwort) else {
            throw BobcineError.andererServer
        }
    }
}

// MARK: - Der Link aus der Verwaltung

/// `bobcine://verbinden?adresse=…&zertifikat=…&kennung=…&einladung=…` aus der
/// Verwaltung: Ein neues Gerät verbindet sich damit von überall, ohne dass
/// jemand etwas abtippt, und mit `einladung` entsteht danach gleich das
/// Profil. Ein Link kann von jedem kommen — die App fragt darum erst, und es
/// gilt nur, was genau so aussieht.
public struct Verbindungslink: Equatable, Sendable {
    public let adresse: URL
    /// nil: ein Zertifikat, das das System anerkennt.
    public let zertifikat: String?
    public let kennung: String?
    /// Der Code, mit dem nach dem Verbinden das Profil entsteht.
    public let einladung: String?

    public init?(_ url: URL) {
        guard url.scheme?.lowercased() == "bobcine", url.host?.lowercased() == "verbinden",
              let felder = Self.felder(url) else { return nil }
        guard let adresse = Aussenweg.saubern(felder["adresse"]), adresse.scheme == "https" else { return nil }
        self.adresse = adresse
        if let z = felder["zertifikat"], !z.isEmpty {
            guard let sauber = Pinnen.saubern(z) else { return nil }
            zertifikat = sauber
        } else {
            zertifikat = nil
        }
        if let k = felder["kennung"], !k.isEmpty {
            guard k.count <= 64, k.allSatisfy(\.isHexDigit) else { return nil }
            kennung = k.lowercased()
        } else {
            kennung = nil
        }
        if let e = felder["einladung"], !e.isEmpty {
            guard let code = Self.code(e) else { return nil }
            einladung = code
        } else {
            einladung = nil
        }
    }

    /// `https://name/?einladung=CODE`: die Einladung für den Browser. Sie nennt
    /// kein Zertifikat, also muss das System es anerkennen.
    private init?(browser url: URL) {
        guard url.scheme?.lowercased() == "https", let code = Self.code(Self.felder(url)?["einladung"]),
              var teile = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return nil }
        teile.query = nil
        guard let adresse = Aussenweg.saubern(teile.string) else { return nil }
        self.adresse = adresse
        zertifikat = nil
        kennung = nil
        einladung = code
    }

    /// Der Link in einer ganzen Nachricht, samt dem, was Messenger darum herum
    /// setzen (Datum, Name, Sternchen). Stehen mehrere darin, gilt der letzte:
    /// Das ist die neuste Einladung.
    public init?(nachricht: String) {
        guard nachricht.count <= 20_000 else { return nil }
        let ganz = NSRange(nachricht.startIndex..., in: nachricht)
        for fund in Self.stelle.matches(in: nachricht, range: ganz).reversed() {
            guard let bereich = Range(fund.range, in: nachricht) else { continue }
            var roh = nachricht[bereich]
            while let z = roh.last, ".,;:!?)]}*_~'’".contains(z) { roh.removeLast() }
            guard let url = URL(string: String(roh)), let link = Self(url) ?? Self(browser: url) else { continue }
            self = link
            return
        }
        return nil
    }

    /// Da steht ein Link von Bobcine, nur ist er nicht ganz.
    public static func angefangen(_ text: String) -> Bool {
        text.range(of: "bobcine://", options: .caseInsensitive) != nil
    }

    private static let stelle = try! NSRegularExpression(
        pattern: "(?:bobcine://verbinden/?\\?|https://[^\\s<>\"]+[?&]einladung=)[^\\s<>\"„“”«»]+", options: .caseInsensitive)

    /// Die Felder hinter dem Fragezeichen. nil: zu lang, oder eines steht
    /// zweimal da.
    private static func felder(_ url: URL) -> [String: String]? {
        guard url.absoluteString.count <= 900,
              let alle = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems else { return nil }
        var aus: [String: String] = [:]
        for f in alle {
            guard aus.updateValue(f.value ?? "", forKey: f.name) == nil else { return nil }
        }
        return aus
    }

    /// Was wie ein Einladungscode aussieht: Buchstaben, Ziffern, Bindestriche,
    /// höchstens 64 Zeichen. Auch das füllt nur das Feld aus.
    public static func code(_ roh: String?) -> String? {
        guard let c = roh?.trimmingCharacters(in: .whitespaces), !c.isEmpty, c.count <= 64,
              c.unicodeScalars.allSatisfy({ ("a"..."z").contains($0) || ("A"..."Z").contains($0) || ("0"..."9").contains($0) || $0 == "-" })
        else { return nil }
        return c
    }

    public var adresseKurz: String { ServerEintrag.kurz(adresse).replacingOccurrences(of: "https://", with: "") }
}

// MARK: - Eine eingetippte Adresse

/// Wo ein Server stecken kann, wenn jemand nur einen Namen eintippt — und wer
/// dort antwortet. Ohne Token: Es gibt noch nichts, womit sich der Server
/// ausweisen könnte.
enum Adresssuche {
    /// Ein Host im eigenen Netz: eine private Adresse, ein Name ohne Punkt,
    /// oder eine der Endungen, die nur zu Hause etwas bedeuten.
    static func heimisch(_ host: String) -> Bool {
        let h = host.lowercased()
        if Aussenweg.privat(h) && !h.hasSuffix(".ts.net") { return true }
        if !h.contains(".") { return true }
        return h == "127.0.0.1" || [".local", ".lan", ".home", ".internal", ".home.arpa", ".localdomain", ".fritz.box", ".intranet", ".private"]
            .contains { h.hasSuffix($0) }
    }

    /// Die Adressen, die zu dem Getippten passen, die beste zuerst.
    static func kandidaten(_ eingabe: String) -> [URL] {
        let roh = eingabe.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !roh.isEmpty, roh.count <= 300 else { return [] }
        let mitSchema = roh.contains("://")
        guard let teile = URLComponents(string: mitSchema ? roh : "http://" + roh),
              let host = teile.host, !host.isEmpty, teile.user == nil, teile.password == nil,
              let schema = teile.scheme?.lowercased(), schema == "http" || schema == "https" else { return [] }
        func url(_ s: String, _ port: Int?) -> URL? {
            var c = URLComponents()
            c.scheme = s
            c.host = host.lowercased()
            c.port = s == "https" && port == 443 ? nil : port
            return c.url
        }
        let http = url("http", teile.port ?? 8097), https = url("https", teile.port)
        let liste: [URL?]
        if mitSchema {
            liste = schema == "https" ? [https] + (teile.port == nil ? [url("https", 8097)] : []) + [http] : [http, url("https", teile.port ?? 8097)]
        } else if heimisch(host) {
            liste = [http, url("https", teile.port ?? 8097)]
        } else {
            // Auch http: zu Hause mit eigenem Namen — ob es sicher ist,
            // entscheidet die Antwort (`erlaubt`).
            liste = (teile.port == nil ? [url("https", 8097), https] : [https]) + [http]
        }
        var gut: [URL] = []
        for u in liste.compactMap({ $0 }) where !gut.contains(u) { gut.append(u) }
        return gut
    }

    /// Ein Server, der unter einer der Adressen antwortet.
    struct Fund: Sendable {
        let adresse: URL
        let hello: Hello
        /// Der Fingerabdruck eines Zertifikats, das das System nicht anerkennt.
        let zertifikat: String?
    }

    /// Darf man sich hier anmelden? Über http nur, wenn der Server uns als
    /// „zu Hause" sieht oder die Leitung nicht durchs Internet führt: PIN und
    /// Passwort gingen sonst im Klartext hinaus.
    static func erlaubt(_ url: URL, _ hello: Hello) -> Bool {
        guard url.scheme == "http" else { return true }
        let host = url.host ?? ""
        return heimisch(host) || Aussenweg.privat(host) || hello.unterwegs != true
    }

    /// Alle gleichzeitig fragen; es gewinnt die beste, die antwortet.
    static func suchen(_ client: APIClient, _ liste: [URL], frist: TimeInterval = Aussenweg.suchFrist) async throws -> Fund {
        try await withThrowingTaskGroup(of: (Int, Result<Fund, any Error>).self) { gruppe in
            defer { gruppe.cancelAll() }
            func fragen(_ nr: Int, _ url: URL) {
                gruppe.addTask {
                    do {
                        let blick = try await client.schauen(url, frist: frist), h = blick.hello
                        blick.ueber.finishTasksAndInvalidate()
                        guard erlaubt(url, h) else { throw BobcineError.nurVerschluesselt(nil, meldung: BobcineError.unverschluesselt) }
                        return (nr, .success(Fund(adresse: url, hello: h, zertifikat: blick.auge.gesehen)))
                    } catch {
                        return (nr, .failure(error))
                    }
                }
            }
            var gefragt = liste
            for (nr, url) in liste.enumerated() { fragen(nr, url) }
            var antworten: [Int: Result<Fund, any Error>] = [:]
            while let (nr, a) = try await gruppe.next() {
                try Task.checkCancellation()
                antworten[nr] = a
                // Der Server nennt selbst die verschlüsselte Adresse.
                if case .failure(let e) = a, case .nurVerschluesselt(let neu?, _)? = e as? BobcineError, !gefragt.contains(neu) {
                    gefragt.append(neu)
                    fragen(gefragt.count - 1, neu)
                }
                // Die beste steht fest, sobald alle vor ihr gescheitert sind.
                for i in gefragt.indices {
                    guard let b = antworten[i] else { break }
                    if case .success(let f) = b { return f }
                }
            }
            // Das Aussagekräftigste: eine Antwort vor „keine Antwort".
            let fehler = gefragt.indices.compactMap { i -> (any Error)? in
                if case .failure(let e)? = antworten[i] { return e } else { return nil }
            }
            throw fehler.first { !Session.unerreichbar($0) } ?? fehler.first ?? BobcineError.unreachable(URLError(.cannotFindHost))
        }
    }
}
