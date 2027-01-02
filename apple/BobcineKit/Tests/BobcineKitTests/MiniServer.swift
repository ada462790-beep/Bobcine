// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation
#if canImport(Glibc)
import Glibc
#endif

/// Ein winziger Server auf 127.0.0.1, der auf jede Art ausfallen kann. Mit
/// einer echten Leitung statt einer Attrappe für URLSession: Nur so zeigt
/// sich, wie lange das System wirklich wartet.
final class MiniServer: @unchecked Sendable {
    enum Art: Equatable {
        case gesund
        /// Jede Antwort ausser auf /hello braucht so viele Sekunden.
        case langsam(Double)
        /// Jede Antwort braucht so viele Sekunden, auch die auf /hello: eine
        /// zähe Leitung, oder ein kleiner Server, der gerade rechnet.
        case zaeh(Double)
        /// Nimmt an und antwortet nie.
        case stumm
        /// /hello geht, alles andere bleibt stumm.
        case nurHallo
        /// Nur /me bleibt stumm: Die Leitung reisst gleich nach dem Anmelden.
        case ohneMe
        /// Ein Byte je Sekunde.
        case troepfelt
        /// Nimmt keine Verbindung an: Pakete verschwinden.
        case verwirft
    }

    let port: UInt16
    private let lauscher: Int32
    private let schloss = NSLock()
    private var _art: Art
    private var offen: [Int32] = []
    private var zu = false

    var art: Art {
        get { schloss.withLock { _art } }
        set { schloss.withLock { _art = newValue } }
    }

    struct Fehler: Error { let wo: String }

    init(_ art: Art) throws {
        _art = art
        lauscher = Self.buchse()
        port = try Self.binden(lauscher)
        guard listen(lauscher, art == .verwirft ? 0 : 64) == 0 else { throw Fehler(wo: "listen") }
        if art == .verwirft {
            // Die Warteschlange füllen: Danach verwirft der Kern jedes
            // weitere Paket — wie eine Firewall, die nicht antwortet.
            for _ in 0..<12 {
                let s = Self.buchse()
                _ = fcntl(s, F_SETFL, O_NONBLOCK)
                Self.mitAdresse(port) { _ = connect(s, $0, $1) }
                offen.append(s)
            }
            usleep(100_000)
        } else {
            Thread.detachNewThread { [self] in annehmen() }
        }
    }

    static func freierPort() throws -> UInt16 {
        let s = buchse()
        defer { close(s) }
        return try binden(s)
    }

    func aufhoeren() {
        let alle = schloss.withLock { () -> [Int32] in
            zu = true
            defer { offen = [] }
            return offen
        }
        for s in alle { close(s) }
        shutdown(lauscher, 2)
        close(lauscher)
    }

    // MARK: Leitung

    private static func buchse() -> Int32 {
        #if canImport(Glibc)
        return socket(AF_INET, Int32(SOCK_STREAM.rawValue), 0)
        #else
        let s = socket(AF_INET, SOCK_STREAM, 0)
        var an: Int32 = 1
        setsockopt(s, SOL_SOCKET, SO_NOSIGPIPE, &an, socklen_t(MemoryLayout<Int32>.size))
        return s
        #endif
    }

    @discardableResult
    private static func mitAdresse<T>(_ port: UInt16, _ tun: (UnsafePointer<sockaddr>, socklen_t) -> T) -> T {
        var a = sockaddr_in()
        a.sin_family = sa_family_t(AF_INET)
        a.sin_port = port.bigEndian
        a.sin_addr.s_addr = inet_addr("127.0.0.1")
        let n = socklen_t(MemoryLayout<sockaddr_in>.size)
        return withUnsafePointer(to: &a) { $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { tun($0, n) } }
    }

    private static func binden(_ s: Int32) throws -> UInt16 {
        guard mitAdresse(0, { bind(s, $0, $1) }) == 0 else { throw Fehler(wo: "bind") }
        var a = sockaddr_in()
        var n = socklen_t(MemoryLayout<sockaddr_in>.size)
        let ok = withUnsafeMutablePointer(to: &a) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { getsockname(s, $0, &n) }
        }
        guard ok == 0 else { throw Fehler(wo: "getsockname") }
        return UInt16(bigEndian: a.sin_port)
    }

    private func annehmen() {
        while true {
            let s = accept(lauscher, nil, nil)
            guard s >= 0 else { return }
            let weiter = schloss.withLock { () -> Bool in
                if zu { return false }
                offen.append(s)
                return true
            }
            guard weiter else { close(s); return }
            Thread.detachNewThread { [self] in bedienen(s) }
        }
    }

    private func bedienen(_ s: Int32) {
        var puffer = [UInt8](repeating: 0, count: 8192)
        var gelesen = Data()
        while true {
            while gelesen.range(of: Data("\r\n\r\n".utf8)) == nil {
                let n = recv(s, &puffer, puffer.count, 0)
                if n <= 0 { return }
                gelesen.append(contentsOf: puffer[0..<n])
            }
            let zeile = String(decoding: gelesen.prefix { $0 != 13 }, as: UTF8.self)
            gelesen = Data()
            let weg = zeile.split(separator: " ").dropFirst().first.map(String.init) ?? ""
            let pfad = String(weg.split(separator: "?").first ?? "").replacingOccurrences(of: "/api/v1", with: "")
            switch art {
            case .stumm, .verwirft: continue
            case .nurHallo where pfad != "/hello": continue
            case .ohneMe where pfad == "/me": continue
            case .langsam(let sek) where pfad != "/hello": Thread.sleep(forTimeInterval: sek)
            case .zaeh(let sek): Thread.sleep(forTimeInterval: sek)
            default: break
            }
            let (status, text) = Self.antwort(pfad)
            let alles = Array("HTTP/1.1 \(status) X\r\nContent-Type: application/json\r\nContent-Length: \(text.utf8.count)\r\n\r\n\(text)".utf8)
            if art == .troepfelt {
                for b in alles {
                    guard schicken(s, [b]) else { return }
                    Thread.sleep(forTimeInterval: 1)
                }
            } else if !schicken(s, alles) { return }
        }
    }

    private func schicken(_ s: Int32, _ b: [UInt8]) -> Bool {
        #if canImport(Glibc)
        return send(s, b, b.count, Int32(MSG_NOSIGNAL)) == b.count
        #else
        return send(s, b, b.count, 0) == b.count
        #endif
    }

    private static func antwort(_ pfad: String) -> (Int, String) {
        switch pfad {
        case "/hello":
            return (200, #"{"server":"Lumen","version":"1","setUp":true,"ffmpeg":true,"uptimeMs":1,"kennung":"k-1"}"#)
        case "/me":
            return (200, #"{"account":{"id":"a1","name":"Mara","avatar":"av-a","isOwner":false,"isKid":false,"lockKind":"pin","disabled":false,"createdAt":"2026-10-23T13:35:52+02:00"},"limits":{"maxAge":0,"allowUnrated":true,"maxStreams":2,"allowTranscode":true,"allowDownload":false,"maxDownloads":0,"remoteQuality":"1080p"},"prefs":{},"libraries":[]}"#)
        case "/invite/redeem", "/unlock":
            return (200, #"{"token":"T","account":{"id":"a1","name":"Mara","avatar":"av-a","isOwner":false,"isKid":false,"lockKind":"pin","disabled":false,"createdAt":"2026-10-23T13:35:52+02:00"}}"#)
        case "/items":
            return (200, "[]")
        case "/profiles":
            return (200, "[]")
        default:
            return (404, #"{"error":"nicht gefunden"}"#)
        }
    }
}
