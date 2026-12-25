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

    /// Den Weg wählen und den Client darauf einstellen. Zurück kommen die
    /// Antwort auf /hello und ob sie von aussen kam. Mit `aussenZuerst` (es
    /// ging in dieser Sitzung zuletzt von aussen, und das Netz hat seither
    /// nicht gewechselt) kommt die Adresse von aussen zuerst dran.
    ///
    /// Gefragt wird mit `APIClient.hello(unter:)`, ohne den Client
    /// umzustellen; erst das Ergebnis stellt ihn — einmal, am Ende, und
    /// unter der Adresse von aussen erst nach passender Kennung. Was
    /// gleichzeitig lädt, geht so nie mit dem Token an eine ungeprüfte
    /// Adresse. Zeigt der Client unterdessen auf einen anderen Server (die
    /// Person hat gewechselt), bleibt er dort, und es kommt
    /// `CancellationError`.
    ///
    /// Antwortet keine, steht der Client auf der Adresse zu Hause, und der
    /// Fehler von dort kommt zurück — ausser unter der Adresse von aussen
    /// antwortet ein anderer Server (`BobcineError.andererServer`) oder
    /// einer ohne Beweis (`BobcineError.serverZuAlt`).
    ///
    /// `token`: das Token, das danach mitgeht (Vorgabe: das des Clients) —
    /// für den Beweis. Ohne Token nur der Weg zu Hause.
    public static func waehlen(_ client: APIClient, _ eintrag: ServerEintrag,
                               aussenZuerst: Bool = false,
                               token: String? = nil) async throws -> (hello: Hello, aussen: Bool) {
        let mitToken: String?
        if let token { mitToken = token } else { mitToken = await client.token }
        guard let aussen = fuer(eintrag), let token = mitToken, !token.isEmpty else {
            // Nur ein Weg: wie bisher, aber auch hier nur für diesen Server.
            guard await client.wegStellen(eintrag.adresse, abdruck: eintrag.fingerabdruck,
                                          falls: [eintrag.adresse] + [eintrag.adresseAussen].compactMap { $0 })
            else { throw CancellationError() }
            return (try await client.hello(), false)
        }
        let wege = [eintrag.adresse, aussen]
        /// Den Client stellen — nur, solange er noch zu diesem Server gehört.
        func stellen(_ vonAussen: Bool) async throws {
            try Task.checkCancellation()
            guard await client.wegStellen(vonAussen ? aussen : eintrag.adresse,
                                          abdruck: vonAussen ? nil : eintrag.fingerabdruck,
                                          falls: wege)
            else { throw CancellationError() }
        }
        if aussenZuerst {
            do {
                let h = try await vonAussen(client, eintrag, aussen, token)
                try await stellen(true)
                return (h, true)
            } catch let e as BobcineError where e.aussenAbgelehnt {
                try await stellen(false)
                throw e
            } catch is CancellationError {
                throw CancellationError()
            } catch {
                // Dann eben zu Hause — das Netz kann gewechselt haben.
            }
        }
        let daheim: any Error
        do {
            let h = try await client.hello(unter: eintrag.adresse, abdruck: eintrag.fingerabdruck,
                                           frist: halloFrist)
            // Antwortet zu Hause ein anderer Server (ein fremdes WLAN mit
            // derselben Adresse), lieber von aussen, wenn es dort klappt.
            // Sonst gilt die Antwort zu Hause — auch für einen neu
            // aufgesetzten Server, dessen Kennung sich geändert hat.
            let k = h.kennung ?? ""
            if !k.isEmpty, k != eintrag.kennung, !aussenZuerst,
               let a = try? await vonAussen(client, eintrag, aussen, token) {
                try await stellen(true)
                return (a, true)
            }
            try await stellen(false)
            return (h, false)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            guard ausweichen(error) else {
                try await stellen(false)
                throw error
            }
            daheim = error
        }
        if aussenZuerst {
            try await stellen(false)
            throw daheim
        }
        do {
            let h = try await vonAussen(client, eintrag, aussen, token)
            try await stellen(true)
            return (h, true)
        } catch let e as BobcineError where e.aussenAbgelehnt {
            try await stellen(false)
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
