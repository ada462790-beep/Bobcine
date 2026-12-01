// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import Foundation

/// Mac: der erste Start in der App Sandbox.
///
/// Einstellungen und Downloads zieht macOS selbst in den Container um
/// (apple/Signierung/container-migration.plist). Die Anmeldung nicht: das
/// Token liegt im Schlüsselbund. Ob die App es dort nach dem Umzug noch
/// lesen darf, hängt von der Signatur ab — mit derselben Team-Kennung ja,
/// bei einem Bau ohne Team (oder mit einer anderen Signatur als vorher) nicht.
/// Dann stünde die App ohne Erklärung vor der Profilauswahl. Darum sieht
/// sie beim ersten Start in der Sandbox einmal nach und sagt, wenn nötig,
/// „bitte neu anmelden".
public enum SandboxUebernahme {

    /// Unter diesem Schlüssel steht, dass schon nachgesehen wurde.
    static let schluessel = "bobcine.sandbox.geprueft"

    /// Läuft die App in der Sandbox? macOS setzt diese Umgebungsvariable
    /// in jedem Prozess, der in einem Container läuft.
    public static var imSandbox: Bool {
        ProcessInfo.processInfo.environment["APP_SANDBOX_CONTAINER_ID"] != nil
    }

    /// Genau einmal, beim ersten Start in der Sandbox: true, wenn die App
    /// einen zuletzt benutzten Server kennt (die Einstellungen sind also
    /// umgezogen), sein Token aber nicht mehr lesen kann.
    ///
    /// Eine frische Installation kennt keinen Server — dann gibt es nichts
    /// zu sagen. Liest den Schlüsselbund: nicht auf dem Hauptfaden rufen.
    public static func anmeldungVerloren(store: TokenStore,
                                         defaults: UserDefaults = .standard,
                                         imSandbox: Bool = SandboxUebernahme.imSandbox) -> Bool {
        guard imSandbox, !defaults.bool(forKey: schluessel) else { return false }
        defaults.set(true, forKey: schluessel)
        guard let id = store.zuletztBenutzt, store.server.contains(where: { $0.id == id }) else {
            return false
        }
        return store.token(fuer: id) == nil
    }
}
