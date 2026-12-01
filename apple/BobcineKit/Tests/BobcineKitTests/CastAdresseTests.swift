// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import XCTest
@testable import BobcineKit

// Wohin der Chromecast soll — dieselben Regeln wie web/cast.js und
// bobcine-core/CastAdresse auf Android.

final class CastAdresseTests: XCTestCase {

    private let nieAufloesen: (String) -> String? = { _ in nil }

    func testHeimIPBleibt() {
        let r = CastAdresse.fuer(server: URL(string: "http://192.168.1.20:8097")!, vonUnterwegs: false, aufloesen: nieAufloesen)
        XCTAssertEqual(r, .im(URL(string: "http://192.168.1.20:8097")!))
    }

    func testFremdeIPNicht() {
        let r = CastAdresse.fuer(server: URL(string: "http://8.8.8.8:8097")!, vonUnterwegs: false, aufloesen: nieAufloesen)
        XCTAssertEqual(r, .nicht(CastAdresse.nichtImNetz))
    }

    func testUnterwegsNie() {
        let r = CastAdresse.fuer(server: URL(string: "https://10.0.0.5:8097")!, vonUnterwegs: true, aufloesen: nieAufloesen)
        XCTAssertEqual(r, .nicht(CastAdresse.unterwegs))
    }

    func testLokalerNameWirdIP() {
        let r = CastAdresse.fuer(server: URL(string: "http://nas.local:8097")!, vonUnterwegs: false,
                                 aufloesen: { $0 == "nas.local" ? "10.0.0.7" : nil })
        XCTAssertEqual(r, .im(URL(string: "http://10.0.0.7:8097")!))
    }

    func testLokalerNameAusserhalbNicht() {
        let r = CastAdresse.fuer(server: URL(string: "http://bobcine:8097")!, vonUnterwegs: false,
                                 aufloesen: { _ in "100.64.0.3" })
        XCTAssertEqual(r, .nicht(CastAdresse.nichtImNetz))
    }

    func testHttpsMitRichtigemNamenBleibt() {
        let r = CastAdresse.fuer(server: URL(string: "https://kino.example.org")!, vonUnterwegs: false, aufloesen: nieAufloesen)
        XCTAssertEqual(r, .im(URL(string: "https://kino.example.org")!))
    }

    func testHttpsMitLokalemNamenNicht() {
        // Das Zertifikat gilt für den Namen — auf die IP umschreiben geht nicht.
        let r = CastAdresse.fuer(server: URL(string: "https://nas.local:8097")!, vonUnterwegs: false,
                                 aufloesen: { _ in "192.168.1.20" })
        XCTAssertEqual(r, .nicht(CastAdresse.nichtImNetz))
    }

    func testHeimnetze() {
        XCTAssertTrue(CastAdresse.imHeimnetz("10.1.2.3"))
        XCTAssertTrue(CastAdresse.imHeimnetz("172.16.0.1"))
        XCTAssertTrue(CastAdresse.imHeimnetz("172.31.255.255"))
        XCTAssertFalse(CastAdresse.imHeimnetz("172.32.0.1"))
        XCTAssertTrue(CastAdresse.imHeimnetz("192.168.0.1"))
        XCTAssertTrue(CastAdresse.imHeimnetz("169.254.3.4"))
        XCTAssertFalse(CastAdresse.imHeimnetz("8.8.8.8"))
        XCTAssertFalse(CastAdresse.istIPv4("1.2.3"))
        XCTAssertFalse(CastAdresse.istIPv4("1.2.3.256"))
    }

    func testUmschreiben() {
        let server = URL(string: "http://nas.local:8097")!
        let basis = URL(string: "http://10.0.0.7:8097")!
        let a = URL(string: "http://nas.local:8097/api/v1/stream/f1/hls/master.m3u8?key=k")!
        XCTAssertEqual(CastAdresse.umschreiben(a, server: server, basis: basis).absoluteString,
                       "http://10.0.0.7:8097/api/v1/stream/f1/hls/master.m3u8?key=k")
    }

    func testCastAdressenTragenNurDenCastSchluessel() async {
        let client = APIClient(baseURL: URL(string: "http://192.168.1.20:8097")!)
        let strom = await client.castStromURL(fileId: "f1", spur: 2, schluessel: "c.abc")
        let teile = URLComponents(url: strom, resolvingAgainstBaseURL: false)!
        let q = Dictionary(uniqueKeysWithValues: (teile.queryItems ?? []).map { ($0.name, $0.value ?? "") })
        XCTAssertEqual(teile.path, "/api/v1/stream/f1/hls/master.m3u8")
        XCTAssertEqual(q["key"], "c.abc")
        XCTAssertEqual(q["spur"], "2")
        XCTAssertEqual(q["codecs"], "h264")
        XCTAssertEqual(q["maxHeight"], "1080")
        let ut = await client.castUntertitelURL(fileId: "f1", spur: 3, schluessel: "c.abc")
        XCTAssertEqual(ut.absoluteString, "http://192.168.1.20:8097/api/v1/stream/f1/subtitles/3.vtt?key=c.abc")
    }
}
