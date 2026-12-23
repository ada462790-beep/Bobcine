// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

/// Lizenz (EULA) und die Liste der Drittsoftware samt Lizenzen. Sie hängen
/// an jeder Veröffentlichung im öffentlichen Release-Repository; „latest"
/// zeigt immer auf die neueste. Die Apps verlinken sie unter „Über
/// Bobcine" und fragen dort nie von selbst an.
public enum ReleaseDateien {
    /// Wo die Veröffentlichungen liegen — zum Anzeigen (tvOS hat keinen Browser).
    public static let ort = "github.com/ada462790-beep/Bobcine"

    static let basis = "https://" + ort + "/releases/latest/download/"

    public static let lizenz = URL(string: basis + "LICENSE.txt")!

    /// Deutsch für deutschsprachige Apps, sonst Englisch.
    public static var drittsoftware: URL {
        let deutsch = Locale.bobcine.identifier.hasPrefix("de")
        return URL(string: basis + (deutsch ? "DRITTSOFTWARE.md" : "THIRD_PARTY.md"))!
    }
}

/// Die Fassung dieser App, „0.1.67 (412)": Fassung und Build-Nummer, wie
/// TestFlight sie zeigt. Unter „Über Bobcine" neben der des Servers — wer
/// einen Fehler meldet, soll beide nennen können.
public enum AppFassung {
    public static var text: String {
        let info = Bundle.main.infoDictionary ?? [:]
        let fassung = info["CFBundleShortVersionString"] as? String ?? "?"
        guard let build = info["CFBundleVersion"] as? String, !build.isEmpty, build != fassung else { return fassung }
        return "\(fassung) (\(build))"
    }
}
