// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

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
///    wie zu Hause. /hello selbst geht immer ohne Token.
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
    /// Antwortet keine, steht der Client wieder auf der Adresse zu Hause,
    /// und der Fehler von dort kommt zurück — ausser unter der Adresse von
    /// aussen antwortet ein anderer Server (`BobcineError.andererServer`).
    public static func waehlen(_ client: APIClient, _ eintrag: ServerEintrag,
                               aussenZuerst: Bool = false) async throws -> (hello: Hello, aussen: Bool) {
        guard let aussen = fuer(eintrag) else {
            await zuHause(client, eintrag)
            return (try await client.hello(), false)
        }
        if aussenZuerst {
            do {
                return (try await vonAussen(client, eintrag, aussen), true)
            } catch BobcineError.andererServer {
                throw BobcineError.andererServer
            } catch {
                // Dann eben zu Hause — das Netz kann gewechselt haben.
            }
        }
        await zuHause(client, eintrag)
        let daheim: any Error
        do {
            let h = try await client.hello(frist: halloFrist)
            // Antwortet zu Hause ein anderer Server (ein fremdes WLAN mit
            // derselben Adresse), lieber von aussen, wenn es dort klappt.
            // Sonst gilt die Antwort zu Hause — auch für einen neu
            // aufgesetzten Server, dessen Kennung sich geändert hat.
            let k = h.kennung ?? ""
            if k.isEmpty || k == eintrag.kennung || aussenZuerst { return (h, false) }
            if let a = try? await vonAussen(client, eintrag, aussen) { return (a, true) }
            await zuHause(client, eintrag)
            return (h, false)
        } catch {
            guard ausweichen(error) else { throw error }
            daheim = error
        }
        if aussenZuerst { throw daheim }
        do {
            return (try await vonAussen(client, eintrag, aussen), true)
        } catch BobcineError.andererServer {
            throw BobcineError.andererServer
        } catch {
            throw daheim
        }
    }

    /// /hello unter der Adresse von aussen: ohne Fingerabdruck und ohne
    /// Token. Nur wenn die Kennung stimmt, bleibt der Client dort.
    private static func vonAussen(_ client: APIClient, _ eintrag: ServerEintrag, _ aussen: URL) async throws -> Hello {
        await client.setBaseURL(aussen)
        await client.pinnen(nil)
        let h: Hello
        do {
            h = try await client.hello()
        } catch {
            await zuHause(client, eintrag)
            throw error
        }
        guard let k = h.kennung, !k.isEmpty, k == eintrag.kennung else {
            await zuHause(client, eintrag)
            throw BobcineError.andererServer
        }
        return h
    }
}
