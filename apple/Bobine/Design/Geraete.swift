// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import SwiftUI
import BobineKit

/// Wie ein Gerät in der Liste der eigenen Geräte heisst. Der Server
/// schickt die Art als Kennung („phone", „tv" …), nicht als Wort.
enum GeraeteText {
    static func art(_ kind: String) -> String {
        switch kind {
        case "phone": String(localized: "Telefon", bundle: .bobine, locale: .bobine)
        case "tablet": String(localized: "Tablet", bundle: .bobine, locale: .bobine)
        case "desktop": String(localized: "Computer", bundle: .bobine, locale: .bobine)
        case "tv": String(localized: "Fernseher", bundle: .bobine, locale: .bobine)
        case "browser", "web": String(localized: "Browser", bundle: .bobine, locale: .bobine)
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
