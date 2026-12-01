// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import XCTest
@testable import BobcineKit

// Der erste Start der Mac-App in der App Sandbox: „bitte neu anmelden"
// genau dann, wenn ein Server bekannt ist, sein Token aber fehlt — und nur
// ein einziges Mal.

final class SandboxUebernahmeTests: XCTestCase {

    private func frisch() -> UserDefaults {
        UserDefaults(suiteName: "bobcine.test." + UUID().uuidString)!
    }

    func testOhneSandboxNie() {
        let defaults = frisch()
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        let e = ServerEintrag(name: "nas", adresse: URL(string: "http://192.168.1.20:8097")!)
        store.speichern(e)
        store.zuletztBenutzt = e.id
        XCTAssertFalse(SandboxUebernahme.anmeldungVerloren(store: store, defaults: defaults, imSandbox: false))
    }

    func testFrischeInstallationSchweigt() {
        let defaults = frisch()
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        XCTAssertFalse(SandboxUebernahme.anmeldungVerloren(store: store, defaults: defaults, imSandbox: true))
    }

    func testTokenNochDaSchweigt() {
        let defaults = frisch()
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        let e = ServerEintrag(name: "nas", adresse: URL(string: "http://192.168.1.20:8097")!)
        store.speichern(e)
        store.zuletztBenutzt = e.id
        store.setzeToken("t", fuer: e.id)
        XCTAssertFalse(SandboxUebernahme.anmeldungVerloren(store: store, defaults: defaults, imSandbox: true))
    }

    func testTokenWegMeldetGenauEinmal() {
        let defaults = frisch()
        let store = TokenStore(fach: SpeicherGeheimfach(), defaults: defaults)
        let e = ServerEintrag(name: "nas", adresse: URL(string: "http://192.168.1.20:8097")!)
        store.speichern(e)
        store.zuletztBenutzt = e.id
        XCTAssertTrue(SandboxUebernahme.anmeldungVerloren(store: store, defaults: defaults, imSandbox: true))
        XCTAssertFalse(SandboxUebernahme.anmeldungVerloren(store: store, defaults: defaults, imSandbox: true))
    }
}
