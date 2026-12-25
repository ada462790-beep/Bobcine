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
/// (`halloFrist`). Antwortet sie nicht, die von aussen. Dabei gilt:
///
///  - Der festgenagelte Fingerabdruck gehört zur Adresse zu Hause. Unter
///    der Adresse von aussen gilt die gewöhnliche Prüfung des Systems
///    (Let's Encrypt über die Synology) — nie der des Vermittlers.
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
///  - Eine http://-Adresse nimmt die App nur, weil der Server sie genannt
///    hat — die Verwaltung warnt den Besitzer davor deutlich.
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
    public static let halloFrist: TimeInterval = 2.5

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
        case .unreachable?, .mismatch?, .server?: true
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

    /// Den Weg wählen und den Client darauf einstellen. Zurück kommen die
    /// Antwort auf /hello, ob sie von aussen kam, und ob der Server zu Hause
    /// eben den Beweis erbracht hat (dann merkt sich die Liste das,
    /// `TokenStore.heimBewiesen`). Mit `aussenZuerst` (es ging in dieser
    /// Sitzung zuletzt von aussen, und das Netz hat seither nicht
    /// gewechselt) kommt die Adresse von aussen zuerst dran.
    ///
    /// Gefragt wird mit `APIClient.hello(unter:)`, ohne den Client
    /// umzustellen; erst das Ergebnis stellt ihn — einmal, am Ende, und
    /// unter der Adresse von aussen erst nach passender Kennung. Was
    /// gleichzeitig lädt, geht so nie mit dem Token an eine ungeprüfte
    /// Adresse. Zeigt der Client unterdessen auf einen anderen Server (die
    /// Person hat gewechselt), bleibt er dort, und es kommt
    /// `CancellationError`.
    ///
    /// Zu Hause unter http (`heimPruefbar`) verlangt die App mit Token auch
    /// dort den Beweis. Hat der Server ihn dort schon einmal erbracht
    /// (`heimPflicht`) und gelingt er jetzt nicht, gilt die Adresse zu Hause
    /// nicht: dann die von aussen, sonst `BobcineError.heimNichtBewiesen`.
    /// Nennt /hello zu Hause eine andere Kennung (`fremd`), kommt die
    /// Antwort zurück, und die Sitzung schickt das Token nicht hin.
    ///
    /// Antwortet keine, steht der Client auf der Adresse zu Hause, und der
    /// Fehler von dort kommt zurück — ausser unter der Adresse von aussen
    /// antwortet ein anderer Server (`BobcineError.andererServer`) oder
    /// einer ohne Beweis (`BobcineError.serverZuAlt`).
    ///
    /// `token`: das Token, das danach mitgeht (Vorgabe: das des Clients) —
    /// für den Beweis. Ohne Token nur der Weg zu Hause, ohne Beweis.
    public static func waehlen(_ client: APIClient, _ eintrag: ServerEintrag,
                               aussenZuerst: Bool = false,
                               token: String? = nil) async throws -> (hello: Hello, aussen: Bool, heimBewiesen: Bool) {
        let mitToken: String?
        if let token { mitToken = token } else { mitToken = await client.token }
        let heimPruefen = !(mitToken ?? "").isEmpty && heimPruefbar(eintrag)
        let aussen = (mitToken ?? "").isEmpty ? nil : fuer(eintrag)
        guard let token = mitToken, !token.isEmpty, aussen != nil || heimPruefen else {
            // Nur ein Weg: wie bisher, aber auch hier nur für diesen Server.
            guard await client.wegStellen(eintrag.adresse, abdruck: eintrag.fingerabdruck,
                                          falls: [eintrag.adresse] + [eintrag.adresseAussen].compactMap { $0 })
            else { throw CancellationError() }
            return (try await client.hello(), false, false)
        }
        let wege = [eintrag.adresse] + [aussen].compactMap { $0 }
        /// Den Client stellen — nur, solange er noch zu diesem Server gehört.
        func stellen(_ vonAussen: Bool) async throws {
            try Task.checkCancellation()
            guard await client.wegStellen(vonAussen ? (aussen ?? eintrag.adresse) : eintrag.adresse,
                                          abdruck: vonAussen ? nil : eintrag.fingerabdruck,
                                          falls: wege + [eintrag.adresseAussen].compactMap { $0 })
            else { throw CancellationError() }
        }
        if aussenZuerst, let aussen {
            do {
                let h = try await vonAussen(client, eintrag, aussen, token)
                try await stellen(true)
                return (h, true, false)
            } catch let e as BobcineError where e.aussenAbgelehnt {
                try await stellen(false)
                throw e
            } catch is CancellationError {
                throw CancellationError()
            } catch {
                // Dann eben zu Hause — das Netz kann gewechselt haben.
            }
        }
        var daheim: any Error = BobcineError.heimNichtBewiesen
        do {
            let h = try await client.hello(unter: eintrag.adresse, abdruck: eintrag.fingerabdruck,
                                           frist: aussen != nil ? halloFrist : nil)
            if fremd(eintrag, h) {
                // Antwortet zu Hause ein anderer Server (ein fremdes WLAN mit
                // derselben Adresse), lieber von aussen, wenn es dort klappt.
                // Sonst gilt die Antwort zu Hause — auch für einen neu
                // aufgesetzten Server; das Token geht dort nicht hin.
                if !aussenZuerst, let aussen, let a = try? await vonAussen(client, eintrag, aussen, token) {
                    try await stellen(true)
                    return (a, true, false)
                }
                try await stellen(false)
                return (h, false, false)
            }
            guard heimPruefen else {
                try await stellen(false)
                return (h, false, false)
            }
            let grund = await heimBeweisen(client, eintrag, hello: h, token: token)
            if grund is CancellationError { throw CancellationError() }
            // Bewiesen — oder noch nie (hinter einer Docker-Bridge, ein
            // älterer Server): wie bisher.
            guard let grund, eintrag.heimBeweis else {
                try await stellen(false)
                return (h, false, grund == nil)
            }
            // Schon einmal bewiesen, jetzt nicht: Was hier antwortet, ist
            // nicht dieser Server — das Token geht nicht hin.
            daheim = grund
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            guard ausweichen(error) else {
                try await stellen(false)
                throw error
            }
            daheim = error
        }
        guard !aussenZuerst, let aussen else {
            try await stellen(false)
            throw daheim
        }
        do {
            let h = try await vonAussen(client, eintrag, aussen, token)
            try await stellen(true)
            return (h, true, false)
        } catch let e as BobcineError where e.aussenAbgelehnt {
            try await stellen(false)
            if case .heimNichtBewiesen? = daheim as? BobcineError { throw daheim }
            throw e
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            try await stellen(false)
            throw daheim
        }
    }

    /// /hello unter der Adresse von aussen: ohne Fingerabdruck und ohne
    /// Token, und ohne den Client umzustellen. Nur wenn die Kennung stimmt
    /// und der Server den Beweis erbringt, darf der Weg dorthin
    /// (`BobcineError.andererServer` oder `.serverZuAlt` sonst).
    private static func vonAussen(_ client: APIClient, _ eintrag: ServerEintrag, _ aussen: URL,
                                  _ token: String) async throws -> Hello {
        let h = try await client.hello(unter: aussen, abdruck: nil)
        guard let k = h.kennung, !k.isEmpty, k == eintrag.kennung else {
            throw BobcineError.andererServer
        }
        try await beweisen(client, aussen, token: token, kennung: k)
        return h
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
    public static func beweisRechnen(_ schluessel: Data, nonce: String, kennung: String, adresse: String) -> String {
        let mac = HMAC<SHA256>.authenticationCode(for: Data((beweisPraefix + nonce + "|" + kennung + "|" + adresse).utf8),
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
