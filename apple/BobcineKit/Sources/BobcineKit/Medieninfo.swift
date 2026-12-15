// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

/// Was in einer Datei steckt — die „Technischen Angaben" der Titelseite,
/// wie im Browser (app.js: viewDetail, fileRows) und bei Emby unter
/// „Medieninfo": Bild, Ton, Untertitel, Datei.
public enum Medieninfo {
    /// „1920×1080 · H.264 · HDR10".
    public static func bild(_ f: MediaFile) -> String {
        var teile: [String] = []
        if let w = f.width, let h = f.height, w > 0, h > 0 {
            teile.append("\(w)×\(h)")
        } else if let h = f.height, h > 0 {
            teile.append("\(h)p")
        }
        if let c = f.videoCodec, !c.isEmpty { teile.append(codec(c)) }
        if let hdr = f.hdr, !hdr.isEmpty { teile.append(hdr) }
        return teile.joined(separator: " · ")
    }

    /// „Englisch · Dolby Digital · 5.1 · erzwungen · „Kommentar“".
    public static func spur(_ t: Track) -> String {
        var teile: [String] = []
        if let s = sprachName(t.language) { teile.append(s) }
        if let c = t.codec, !c.isEmpty { teile.append(codec(c)) }
        if t.isAudio, let k = kanaele(t.channels) { teile.append(k) }
        if t.isForced { teile.append(String(localized: "erzwungen", bundle: .bobcineKit, locale: .bobcine)) }
        if t.isHearingImpaired { teile.append(String(localized: "für Hörgeschädigte", bundle: .bobcineKit, locale: .bobcine)) }
        if t.isExternal { teile.append(String(localized: "eigene Datei", bundle: .bobcineKit, locale: .bobcine)) }
        if let titel = t.title?.trimmingCharacters(in: .whitespaces), !titel.isEmpty,
           !["stereo", "surround", "5.1", "2.0"].contains(titel.lowercased()) {
            teile.append("„" + titel + "“")
        }
        return teile.joined(separator: " · ")
    }

    /// „MKV · 4.2 GB · 12.5 Mbit/s · 2:28:01".
    public static func datei(_ f: MediaFile) -> String {
        var teile: [String] = []
        if let c = f.container, !c.isEmpty { teile.append(c.uppercased()) }
        if f.sizeBytes > 0 { teile.append(MediaFile.groesse(f.sizeBytes)) }
        if let b = f.bitrate, b > 0 {
            let mbit = Sprache.zahl(Double(b) / 1_000_000, stellen: 1)
            teile.append(String(localized: "\(mbit) Mbit/s", bundle: .bobcineKit, locale: .bobcine))
        }
        if let ms = f.durationMs, ms > 0 { teile.append(Playback.clock(Double(ms) / 1000)) }
        return teile.joined(separator: " · ")
    }

    /// Der Dateiname ohne Ordner.
    public static func dateiname(_ f: MediaFile) -> String {
        f.path.split(separator: "/").last.map(String.init) ?? f.path
    }

    /// Mono, Stereo, 5.1, 7.1 — sonst „6 Kanäle"; nil ohne Angabe.
    public static func kanaele(_ n: Int?) -> String? {
        guard let n, n > 0 else { return nil }
        switch n {
        case 1: return String(localized: "Mono", bundle: .bobcineKit, locale: .bobcine)
        case 2: return String(localized: "Stereo", bundle: .bobcineKit, locale: .bobcine)
        case 6: return "5.1"
        case 8: return "7.1"
        default: return String(localized: "\(n) Kanäle", bundle: .bobcineKit, locale: .bobcine)
        }
    }

    /// Die Sprache ausgeschrieben, in der Sprache des Profils; nil bei „und".
    public static func sprachName(_ code: String?) -> String? {
        guard let code, !code.isEmpty, code != "und" else { return nil }
        if let name = Locale.bobcine.localizedString(forLanguageCode: code) {
            return name.prefix(1).uppercased() + name.dropFirst()
        }
        return code
    }

    /// Ein Codec, wie man ihn kennt: „H.264", „HEVC", „Dolby Digital".
    public static func codec(_ c: String) -> String {
        switch c.lowercased() {
        case "h264": return "H.264"
        case "hevc", "h265": return "HEVC"
        case "mpeg4": return "MPEG-4"
        case "av1": return "AV1"
        case "vp9": return "VP9"
        case "mpeg2video": return "MPEG-2"
        case "aac": return "AAC"
        case "ac3": return String(localized: "Dolby Digital", bundle: .bobcineKit, locale: .bobcine)
        case "eac3": return String(localized: "Dolby Digital Plus", bundle: .bobcineKit, locale: .bobcine)
        case "truehd": return String(localized: "Dolby TrueHD", bundle: .bobcineKit, locale: .bobcine)
        case "dts": return "DTS"
        case "mp3": return "MP3"
        case "flac": return "FLAC"
        case "opus": return "Opus" // sprache: fest (Name)
        case "subrip": return "SRT"
        case "ass": return "ASS"
        case "mov_text": return String(localized: "Text", bundle: .bobcineKit, locale: .bobcine)
        case "webvtt": return "WebVTT"
        case "hdmv_pgs_subtitle": return String(localized: "PGS (Bild)", bundle: .bobcineKit, locale: .bobcine)
        case "dvd_subtitle": return String(localized: "DVD (Bild)", bundle: .bobcineKit, locale: .bobcine)
        default: return c.uppercased()
        }
    }
}

extension Titelseite {
    /// Der Knopf einer Serie, wie im Browser: „Ansehen", „Weiter mit S2 F3",
    /// „Weiter bei 12:34 · S2 F3" oder „Nochmal ansehen", wenn alles gesehen ist.
    /// `weiter` ist die Folge, die der Server für „Weiterschauen" nennt.
    public static func serienKnopf(_ serie: Item, weiter: Item?) -> String {
        guard let w = weiter else { return serieAbspielen(serie) }
        if serie.isSeen && w.resumeSeconds <= 0 {
            return String(localized: "Nochmal ansehen", bundle: .bobcineKit, locale: .bobcine)
        }
        if w.resumeSeconds > 0 {
            let stelle = Playback.clock(w.resumeSeconds)
            if let kurz = w.folgenKurz {
                return String(localized: "Weiter bei \(stelle)", bundle: .bobcineKit, locale: .bobcine) + " · " + kurz
            }
            return String(localized: "Weiter bei \(stelle)", bundle: .bobcineKit, locale: .bobcine)
        }
        if (serie.gesehen ?? 0) > 0 {
            if w.specialOhneNummer || w.special == true {
                return String(localized: "Weiter mit dem Special", bundle: .bobcineKit, locale: .bobcine)
            }
            if let staffel = w.seasonNo, let folge = w.episodeNo {
                let s: Int = staffel, e: Int = folge
                return String(localized: "Weiter mit S\(s) F\(e)", bundle: .bobcineKit, locale: .bobcine)
            }
            return String(localized: "Weiterschauen", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "Ansehen", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „47 Min. · 20.01.2008" unter dem Namen einer Folge — Länge und
    /// Ausstrahlung, soweit bekannt.
    public static func folgenAngaben(_ folge: Item) -> String {
        var teile: [String] = []
        if let ms = folge.runtimeMs, ms > 0 { teile.append(Item.duration(ms: ms)) }
        if let tag = folge.premiered, tag.count >= 10 {
            let z = tag.prefix(10).split(separator: "-").compactMap { Int($0) }
            if z.count == 3, z[0] > 1800 { teile.append(Sprache.datum(jahr: z[0], monat: z[1], tag: z[2])) }
        }
        return teile.joined(separator: " · ")
    }
}
