// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

#if DEBUG
import Foundation
import BobcineKit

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
/// Ohne diese Umgebung (also immer, ausser im Test) tut es nichts. In
/// einem Release-Bau gibt es den Code gar nicht.
enum TestAnmeldung {
    @MainActor
    static func versuchen(_ session: Session) async -> Bool {
        let roh = ProcessInfo.processInfo.environment
        func wert(_ name: String) -> String? { roh["BOBCINE_TEST_" + name] ?? roh["BOBINE_TEST_" + name] ?? roh["LUMEN_TEST_" + name] }
        guard let adresse = wert("SERVER"), !adresse.isEmpty else { return false }
        let name = wert("NAME") ?? "Admin"  // sprache: fest
        let geheim = wert("PASSWORT") ?? ""
        await session.useServer(address: adresse)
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
