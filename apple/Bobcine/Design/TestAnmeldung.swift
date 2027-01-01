// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

#if DEBUG
import Foundation
import BobcineKit
#if os(iOS)
import UIKit
#endif

/// Nur in Debug-Bauten und nur für die UI-Tests des Simulator-Ablaufs
/// (.github/workflows/simulator.yml): Stehen Server, Name und Passwort in
/// der Umgebung, meldet sich die App beim Start selbst an — am Apple TV
/// liesse sich die Adresse sonst nur mühsam mit der Fernbedienung tippen.
///
///     BOBCINE_TEST_SERVER=http://127.0.0.1:8097
///     BOBCINE_TEST_NAME=Admin
///     BOBCINE_TEST_PASSWORT=…
///
/// Die alten Namen `BOBINE_TEST_…` und `LUMEN_TEST_…` gelten weiter.
///
/// Für den ersten Start (Server, Profilwahl, Code am Fernseher) dazu:
///
///     BOBCINE_TEST_ERSTSTART=1                    — nicht anmelden, abgemeldet bei der Profilwahl
///     BOBCINE_TEST_AUSSEN=https://kino.example.ch — eine Adresse von aussen für die Serverliste
///
/// Ohne Anmeldung, nur damit die Steuerung des Players länger stehen
/// bleibt (PlayerSteuerung.swift):
///
///     BOBCINE_TEST_STEUERUNG=1
///
/// Ohne diese Umgebung (also immer, ausser im Test) tut es nichts. In
/// einem Release-Bau gibt es den Code gar nicht.
enum TestAnmeldung {
    @MainActor
    static func versuchen(_ session: Session) async -> Bool {
        let roh = ProcessInfo.processInfo.environment
        func wert(_ name: String) -> String? { roh["BOBCINE_TEST_" + name] ?? roh["BOBINE_TEST_" + name] ?? roh["LUMEN_TEST_" + name] }
        guard let adresse = wert("SERVER"), !adresse.isEmpty else { return false }
        #if os(iOS)
        // Im Rundgang ohne Übergangsanimationen: Auf dem Intel-Mac der CI
        // rechnet der Simulator alles ohne Grafikkarte, jede Animation
        // hielt den Hauptfaden zusätzlich besetzt, und XCTest wartete nach
        // jedem Tipp auf ihr Ende.
        UIView.setAnimationsEnabled(false)
        #endif
        let name = wert("NAME") ?? "Admin"  // sprache: fest
        let geheim = wert("PASSWORT") ?? ""
        await session.useServer(address: adresse)
        if let aussen = wert("AUSSEN"), !aussen.isEmpty, let id = session.aktiverServer?.id {
            // Nur für das Bild der Serverliste („Zu Hause" und „Unterwegs");
            // zu Hause antwortet der Testserver, also bleibt es dort.
            TokenStore.shared.aussenVomServer(id: id, adresse: aussen)
        }
        if wert("ERSTSTART") == "1" {
            // Abgemeldet bei der Profilwahl, wie nach dem ersten Verbinden.
            if session.me != nil { await session.signOut() }
            return true
        }
        // Vom vorigen Rundgang noch mit einem anderen Profil angemeldet.
        if let ich = session.me?.account.name, ich != name { await session.signOut() }
        switch session.stage {
        case .choosingProfile(let karten):
            if let karte = karten.first(where: { $0.name == name }) {
                await session.unlock(karte, secret: geheim)
            }
        case .unlocking(let karte):
            await session.unlock(karte, secret: geheim)
        case .unterwegs:
            await session.unlockUnterwegs(name: name, secret: geheim)
        default:
            break
        }
        return true
    }
}
#endif
