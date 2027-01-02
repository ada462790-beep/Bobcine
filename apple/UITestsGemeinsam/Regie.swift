// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import XCTest
#if canImport(Darwin)
import Darwin
#endif

// Die Tür zur Regie (tools/simulator/regie.py): eine Leitung, die sich
// stören lässt, und der zweite Mensch im Haushalt. Nur in den eigenen
// Schritten von simulator.yml, die sie starten.

extension Rundgang {

    /// Ob dieser Lauf die Regie hat. Ohne sie überspringt sich der Test.
    func regieNoetig() throws {
        try XCTSkipIf(ProcessInfo.processInfo.environment["REGIE"] == nil, "nur im Regie-Schritt von simulator.yml")
        #if os(iOS)
        // Hochkant versteckt das iPad mit iOS 18 die Seitenleiste.
        if UIDevice.current.userInterfaceIdiom == .pad { XCUIDevice.shared.orientation = .landscapeLeft }
        #endif
    }

    /// Die App spricht über die Leitung (8095), nicht direkt mit dem Server.
    func ueberLeitung() {
        app.launchEnvironment["BOBCINE_TEST_SERVER"] = "http://127.0.0.1:8095"
        regie("/leitung?art=normal")
    }

    /// Ein Befehl an die Regie. Über einen einfachen Socket: Ob der
    /// Testläufer `http://` laden darf, hängt an seiner Info.plist, und die
    /// gehört Xcode.
    @discardableResult
    func regie(_ weg: String) -> [String: Any] {
        let s = socket(AF_INET, SOCK_STREAM, 0)
        guard s >= 0 else { XCTFail("Regie: kein Socket"); return [:] }
        defer { close(s) }
        // Die erste Anmeldung der Regie beim Server dauerte auf einem
        // ausgelasteten Mac schon länger als 40 Sekunden.
        var frist = timeval(tv_sec: 120, tv_usec: 0)
        setsockopt(s, SOL_SOCKET, SO_RCVTIMEO, &frist, socklen_t(MemoryLayout<timeval>.size))
        var ziel = sockaddr_in()
        ziel.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        ziel.sin_family = sa_family_t(AF_INET)
        ziel.sin_port = in_port_t(8098).bigEndian
        ziel.sin_addr.s_addr = inet_addr("127.0.0.1")
        let verbunden = withUnsafePointer(to: &ziel) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                connect(s, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
            }
        }
        guard verbunden == 0 else { XCTFail("Regie nicht erreichbar (\(errno)): \(weg)"); return [:] }
        let adresse = weg.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? weg
        let anfrage = Array("GET \(adresse) HTTP/1.0\r\nHost: 127.0.0.1\r\n\r\n".utf8)
        _ = anfrage.withUnsafeBytes { send(s, $0.baseAddress, $0.count, 0) }
        var daten = Data()
        var puffer = [UInt8](repeating: 0, count: 16384)
        while true {
            let n = recv(s, &puffer, puffer.count, 0)
            if n <= 0 { break }
            daten.append(contentsOf: puffer[0..<n])
        }
        guard let trenner = daten.range(of: Data("\r\n\r\n".utf8)),
              let antwort = try? JSONSerialization.jsonObject(with: daten[trenner.upperBound...]) as? [String: Any]
        else { XCTFail("Regie: keine Antwort auf \(weg)"); return [:] }
        if let fehler = antwort["fehler"] { XCTFail("Regie \(weg): \(fehler)") }
        print("[regie] \(weg) → \(antwort)")
        return antwort
    }

    /// Eine Behauptung mit Foto: Was nicht stimmt, ist ein Testfehler und
    /// steht mit seiner Notiz im Bericht.
    @discardableResult
    func pruefe(_ name: String, _ ok: Bool, _ notiz: String) -> Bool {
        foto(name, notiz, ok: ok)
        XCTAssertTrue(ok, "\(name): \(notiz)")
        return ok
    }

    /// Warten, bis etwas stimmt.
    func bis(_ sekunden: TimeInterval, alle takt: TimeInterval = 1, _ bedingung: () -> Bool) -> Bool {
        let ende = Date().addingTimeInterval(sekunden)
        while Date() < ende {
            if bedingung() { return true }
            Thread.sleep(forTimeInterval: takt)
        }
        return bedingung()
    }

    /// Von unterwegs, ohne etwas einzurichten: einmal zu Hause angemeldet,
    /// dann verschwinden dort die Pakete, und es bleibt nur
    /// `https://bobcine.example.org:8097` mit dem selbst ausgestellten
    /// Zertifikat des Servers. Ein öffentlicher Name, keine IP-Adresse: Nur
    /// dort greift App Transport Security (`Leitung` in BobcineKit). Der Name
    /// steht in /etc/hosts des Mac-Rechners (simulator.yml).
    @discardableResult
    func unterwegsStarten(erwartet: String) -> Bool {
        regie("/aussen?name=bobcine.example.org:8097")
        addTeardownBlock { [weak self] in
            self?.regie("/leitung?art=normal")
            self?.regie("/aussen?name=")
        }
        ueberLeitung()
        starten()
        guard warte(erwartet, 90) != nil else { return pruefe("zu-hause", false, "keine Startseite") }
        foto("zu-hause")
        /// Ein Kaltstart, schon angemeldet, und wie lange er dauert.
        func kaltstart() -> Double? {
            app.terminate()
            app.launchEnvironment = ["BOBCINE_TEST_STEUERUNG": "1"]
            app.launch()
            let beginn = Date()
            return bis(25, alle: 0.3) { element(erwartet) != nil } ? Date().timeIntervalSince(beginn) : nil
        }
        // Zum Vergleich erst zu Hause: Auf einem ausgelasteten Rechner braucht
        // der Simulator allein schon Sekunden.
        guard let daheim = kaltstart() else { return pruefe("zu-hause-wieder", false, "keine Startseite") }
        regie("/leitung?art=verworfen")
        let draussen = kaltstart()
        Thread.sleep(forTimeInterval: 4)
        return pruefe("unterwegs", draussen.map { $0 - daheim < 7 } ?? false,
                      String(format: "%.1f s bis zur Startseite, ohne Tipp (zu Hause %.1f s)", draussen ?? -1, daheim))
    }

    /// „Ohne erreichbaren Server lädt es die ganze Zeit": Kaltstart bei jeder
    /// Art von Ausfall, mit der Zeit bis zur klaren Seite, und danach geht es
    /// ohne einen Tipp hinein. `erwartet`: was nach der Rückkehr dasteht.
    func ohneServerDurchgehen(erwartet: String, zurueckInDerListe: () -> Void = {}) {
        let seite = "^(Dein Server ist nicht erreichbar|Your server can.t be reached)$"
        for (art, name) in [("weg", "abgelehnt"), ("verworfen", "verworfen"), ("stumm", "stumm"), ("langsam&kb=1", "extrem-langsam")] {
            app.terminate()
            regie("/leitung?art=\(art)")
            app.launchEnvironment = ["BOBCINE_TEST_STEUERUNG": "1"]
            app.launch()
            let beginn = Date()
            // Extrem langsam, aber da: Dann ist auch „drin" eine gute Antwort.
            let langsam = art.hasPrefix("langsam")
            // Wie oft nachgesehen, und wie lange die langsamste Abfrage
            // brauchte: Hängt der Simulator, steht es dabei.
            var abfragen = 0, laengste = 0.0
            let da = bis(25, alle: 0.3) {
                let vorher = Date()
                defer { abfragen += 1; laengste = max(laengste, Date().timeIntervalSince(vorher)) }
                return element(seite) != nil || (langsam && element(erwartet) != nil)
            }
            let dauer = Date().timeIntervalSince(beginn)
            // Die Messung enthält den Takt des Tests; fünf Sekunden sind das Ziel.
            pruefe("kalt-" + name, da && dauer < 9,
                   String(format: "%.1f s bis zur Seite (%d Abfragen, längste %.1f s)", dauer, abfragen, laengste))
            Thread.sleep(forTimeInterval: 3)
            foto("kalt-" + name + "-spaeter")
            regie("/leitung?art=normal")
            let zurueck = Date()
            let drin = bis(40, alle: 0.5) { element(erwartet) != nil }
            pruefe("zurueck-" + name, drin, String(format: "%.1f s bis zur Rückkehr, ohne Tipp", Date().timeIntervalSince(zurueck)))
        }
    }
}
