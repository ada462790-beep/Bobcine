// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import SwiftUI
import BobcineKit

/// Wie ein Gerät in der Liste der eigenen Geräte heisst. Der Server
/// schickt die Art als Kennung („phone", „tv" …), nicht als Wort.
enum GeraeteText {
    static func art(_ kind: String) -> String {
        switch kind {
        case "phone": String(localized: "Telefon", bundle: .bobcine, locale: .bobcine)
        case "tablet": String(localized: "Tablet", bundle: .bobcine, locale: .bobcine)
        case "desktop": String(localized: "Computer", bundle: .bobcine, locale: .bobcine)
        case "tv": String(localized: "Fernseher", bundle: .bobcine, locale: .bobcine)
        case "browser", "web": String(localized: "Browser", bundle: .bobcine, locale: .bobcine)
        default: kind
        }
    }

    static func symbol(_ kind: String) -> String {
        switch kind {
        case "phone": "iphone"
        case "tablet": "ipad"
        case "desktop": "desktopcomputer"
        case "tv": "tv"
        default: "globe"
        }
    }
}
