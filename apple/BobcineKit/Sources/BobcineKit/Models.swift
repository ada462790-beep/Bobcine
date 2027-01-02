// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Die Datenmodelle. Jedes Feld heisst genau so wie im Server — geprüft wird
// das von tools/schnittstelle_pruefen.py, das die Go-Strukturen und diese
// Datei gegeneinanderhält. Ein Tippfehler hier wäre sonst erst im Betrieb
// aufgefallen, als leerer Bildschirm.

// MARK: - Konto

public struct Account: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let avatar: String
    public let isOwner: Bool
    public let isKid: Bool
    public let lockKind: String      // none | pin | password
    public let disabled: Bool
    public let createdAt: Date
    public let expiresAt: Date?
    /// Darf in die Verwaltung: der Besitzer immer, sonst über eine Gruppe
    /// mit „Verwaltung". Dieselbe Grenze wie für den Besitzer:
    /// auch ein Mitverwalter sieht nicht, wer was schaut.
    ///
    /// Wahlfrei, damit die App mit einem älteren Server redet, der das
    /// Feld noch nicht schickt — dann zählt wie früher nur `isOwner`.
    public let isAdmin: Bool?
    /// Womit diese Person ihre Verwaltung schützt: none | pin | password
    /// | totp. Der Server nennt sie nur ihr selbst.
    public let adminLock: String?
    /// Die Gruppe, in der das Konto steckt, falls eine.
    public let groupId: String?
    public let groupName: String?
    /// Über die Gruppe dieselben Rechte wie der Besitzer („Vollzugriff").
    /// `isOwner` bleibt dem einen echten Besitzer vorbehalten.
    public let vollzugriff: Bool?

    public var needsCode: Bool { lockKind != "none" }
    public var initial: String { String(name.prefix(1)).uppercased() }
    /// Ob die Verwaltung gezeigt wird. Nicht `isOwner`: Mitverwalter
    /// dürfen dasselbe wie der Besitzer, bis auf Gruppen und Updates.
    public var darfVerwalten: Bool { isAdmin ?? isOwner }
    /// Ob die Verwaltung erst entsperrt werden muss.
    public var hatVerwaltungssperre: Bool {
        guard let adminLock else { return false }
        return adminLock != "none" && !adminLock.isEmpty
    }
}

/// Was vor der Anmeldung über ein Profil sichtbar ist: Name, Bild, ob ein
/// Code nötig ist. Mehr gibt der Server an dieser Stelle nicht heraus.
public struct ProfileCard: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let avatar: String
    public let lockKind: String
    public let isKid: Bool

    public var needsCode: Bool { lockKind != "none" }
    public var initial: String { String(name.prefix(1)).uppercased() }
}

public struct Limits: Codable, Hashable, Sendable {
    public let maxAge: Int
    public let allowUnrated: Bool
    public let maxStreams: Int
    public let allowTranscode: Bool
    public let allowDownload: Bool
    public let maxDownloads: Int
    public let remoteQuality: String

    /// Zum Bearbeiten in der Verwaltung. Ersetzt den eingebauten
    /// Initialisierer (der wäre nur innerhalb von BobcineKit sichtbar).
    public init(maxAge: Int, allowUnrated: Bool, maxStreams: Int, allowTranscode: Bool,
                allowDownload: Bool, maxDownloads: Int, remoteQuality: String) {
        self.maxAge = maxAge
        self.allowUnrated = allowUnrated
        self.maxStreams = maxStreams
        self.allowTranscode = allowTranscode
        self.allowDownload = allowDownload
        self.maxDownloads = maxDownloads
        self.remoteQuality = remoteQuality
    }
}

extension Limits {
    /// Was der Server einem neuen Erwachsenen-Konto gibt (DefaultLimits).
    public static let vorgabe = Limits(maxAge: 18, allowUnrated: true, maxStreams: 2,
                                       allowTranscode: true, allowDownload: true,
                                       maxDownloads: 20, remoteQuality: "1080p")
}

public struct Me: Codable, Equatable, Sendable {
    public let account: Account
    public let limits: Limits
    public let prefs: [String: String]
    public let libraries: [String]
    /// Wie viele Neuigkeiten dieses Profil noch nicht gesehen hat — für
    /// den Punkt an „Neuigkeiten". Nur die eigenen; ein älterer Server
    /// schickt das Feld nicht.
    public let neuigkeiten: Int?
    /// Die Namen der eingebauten Figuren, die der Server als Profilbild
    /// annimmt („fuchs", „eule" …). Die Zeichnungen liegen in `Figuren`.
    public let figuren: [String]?
    /// Die Sprache, in der dieses Profil die Apps sieht („de-CH", „en-GB"
    /// …): die eigene Wahl, sonst die Vorgabe des Servers. Die eigene Wahl
    /// allein steht in `prefs["sprache"]` — leer heisst „wie der Server".
    /// Ein älterer Server schickt das Feld nicht.
    public let sprache: String?

    /// Die Zahl am Punkt, nie negativ.
    public var ungelesen: Int { max(0, neuigkeiten ?? 0) }
}

extension Me {
    private enum CodingKeys: String, CodingKey {
        case account, limits, prefs, libraries, neuigkeiten, figuren, sprache
    }

    /// Eigens geschrieben, weil der Server für ein Profil ohne eigene
    /// Bibliotheken `null` schicken kann — und `prefs` bei einem frischen
    /// Profil fehlen darf. Beides soll die Anmeldung nicht scheitern lassen.
    /// In einer Erweiterung, damit der gewöhnliche Initialisierer bleibt.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.init(
            account: try c.decode(Account.self, forKey: .account),
            limits: try c.decode(Limits.self, forKey: .limits),
            prefs: try c.decodeIfPresent([String: String].self, forKey: .prefs) ?? [:],
            libraries: try c.decodeIfPresent([String].self, forKey: .libraries) ?? [],
            neuigkeiten: try c.decodeIfPresent(Int.self, forKey: .neuigkeiten),
            figuren: try c.decodeIfPresent([String].self, forKey: .figuren),
            sprache: try c.decodeIfPresent(String.self, forKey: .sprache))
    }
}

/// GET /me/verbindung.
struct VerbindungsAngaben: Decodable, Sendable {
    let kennung: String?
    let adressenAussen: [String]?
}

public struct Hello: Codable, Sendable {
    /// „Lumen" bei allen Servern — auch nach den Umbenennungen, weil alte Apps
    /// genau diesen Wert erwarten könnten. Neue Server schicken zusätzlich
    /// `produkt: "Bobcine"` (eine Bobine-Fassung `produkt: "Bobine"`). Wahlfrei, damit ein Server, der das Feld eines
    /// Tages weglässt, die App nicht aussperrt.
    public let server: String?
    /// „Bobcine" (bzw. „Bobine" bei einer Bobine-Fassung), bei Servern vor der
    /// ersten Umbenennung nicht da.
    public let produkt: String?
    public let version: String
    public let setUp: Bool
    public let ffmpeg: Bool
    public let uptimeMs: Int64
    /// Die Lizenz als SPDX-Kennung. Wahlfrei, damit die App auch mit einem
    /// älteren Server redet, der das Feld noch nicht schickt. Bis v0.1.43
    /// kam daneben „sourceUrl" (AGPL §13); seit Bobcine proprietär ist,
    /// gibt es das nicht mehr.
    public let license: String?
    /// Der Name, den der Besitzer dem Server gegeben hat. Fehlt, wenn er
    /// keinen gesetzt hat — oder bei einem älteren Server.
    public let name: String?
    /// Die Sprache, die der Server für alle Profile vorgibt, die keine
    /// eigene gewählt haben — und die Sprachen, die er kennt. Vor der
    /// Anmeldung spricht die App die Vorgabe. Ein älterer Server schickt
    /// beides nicht; dann gilt die Sprache des Geräts.
    public let sprache: String?
    public let sprachen: [SprachAngebot]?
    /// Die eigene Adresse von aussen („https://name.synology.me") — nur zu
    /// Hause; ein älterer Server und jede Anfrage von unterwegs schicken
    /// sie nicht. Roh; `Aussenweg.saubern` prüft.
    public var adresseAussen: String? = nil
    /// Alle Adressen von aussen, die beste zuerst (ab 0.1.72). nil: ein
    /// älterer Server; leer: der Fernzugriff ist aus.
    public var adressenAussen: [String]? = nil
    /// Eine feste Zufallskennung des Servers. Unter der Adresse von aussen
    /// muss dieselbe kommen, bevor die App dort ihr Token schickt.
    public var kennung: String? = nil
    /// Der Server hält die Anfrage für eine von unterwegs.
    public var unterwegs: Bool? = nil

    /// Ob hier ein Bobcine-Server antwortet — ob alter („Lumen", „Bobine")
    /// oder neuer Name. Ein Server vor der ersten Umbenennung schickt nur
    /// `server: "Lumen"`, einer einer Bobine-Fassung zusätzlich
    /// `produkt: "Bobine"`, ein heutiger `produkt: "Bobcine"`.
    public var istBobcine: Bool {
        let s = server?.lowercased() ?? "", p = produkt?.lowercased() ?? ""
        return ["lumen", "bobine", "bobcine"].contains(s) || ["bobine", "bobcine"].contains(p)
    }
}

public struct SignIn: Codable, Sendable {
    public let token: String
    public let account: Account
    /// Die Adresse von aussen, die der Server beim Anmelden nennt — nil ohne.
    public var adresseAussen: String? = nil
    /// Alle Adressen von aussen, die beste zuerst (ab 0.1.72). nil: ein
    /// älterer Server; leer: der Fernzugriff ist aus.
    public var adressenAussen: [String]? = nil
}

/// Der Medienschlüssel für Bild-, Video- und Untertiteladressen
/// (GET /me/media-key). Er gilt 6 Stunden nach der letzten Benutzung,
/// höchstens 48 Stunden, und nach einem Neustart des Servers nicht mehr.
public struct Medienschluessel: Codable, Sendable {
    public let key: String
    public let gueltigBis: Date?
    public let gueltigSek: Int
    /// Der Bildschlüssel: nur für Bilder, eine Woche lang derselbe. Ein
    /// älterer Server schickt ihn nicht.
    public let bildKey: String?
    public let bildGueltigSek: Int?
}

// MARK: - Mediathek

public struct Item: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let libraryId: String
    public let kind: String          // movie | series | season | episode
    public let parentId: String?
    public let title: String
    public let originalTitle: String?
    public let year: Int?
    /// Bei Serien: das letzte Jahr und ob noch Folgen kommen.
    /// Fehlt `laeuftNoch`, weiss der Server es nicht — dann bleibt es beim
    /// blossen Startjahr, statt „seit 2014" über eine längst beendete
    /// Serie zu schreiben.
    public let endYear: Int?
    public let laeuftNoch: Bool?
    public let seasonNo: Int?
    public let episodeNo: Int?
    /// Der Server kann ein Special als solches kennzeichnen. Specials ohne
    /// eigene Nummer zählt er ab 1000 in Staffel 0 (store.SpecialOhneNummer).
    public let special: Bool?
    public let overview: String?
    public let ageRating: String?
    public let ageYears: Int?
    public let runtimeMs: Int64?
    public let premiered: String?
    public let imdbId: String?
    public let imdbRating: Double?
    public let imdbVotes: Int?
    /// Rotten Tomatoes: Anteil guter Kritiken in Prozent, wenn bekannt.
    public let rottenTomatoes: Int?
    /// TMDb: Nutzerwertung in Prozent (0–100) und wie viele abgestimmt haben.
    public let tmdbRating: Int?
    public let tmdbVotes: Int?
    public let matchState: String
    public let addedAt: Date
    public let genres: [String]?

    // Was dem angemeldeten Profil gehört. Der Server schickt das nur an
    // dieses eine Profil — niemand sonst sieht es, auch der Besitzer nicht.
    public var progress: Double?     // Prozent
    public var finished: Bool?
    /// Die eigene Bewertung 1–10 (seit Issue #10). `myRating` ist dieselbe
    /// in Sternen 1–5 — für ältere Apps; siehe `eigeneBewertung`.
    public var myRating10: Int?
    public var myRating: Int?
    public var onList: Bool?
    /// Das Herz. Fehlt bei Go, wenn es nicht gesetzt ist.
    public var favorite: Bool?
    public var resumeMs: Int64?

    public let poster: String?       // Pfad auf dem Server, ohne Token
    public let backdrop: String?
    /// Ein Standbild aus dem Film selbst. Der Server schickt es nur, wenn
    /// Poster oder Hintergrund fehlen — als Ersatz, damit nicht ein leeres
    /// Rechteck dasteht, wo es ein Bild gäbe.
    public let frame: String?
    /// Der Schriftzug des Titels (freigestellt, „logo.png" aus der Sammlung
    /// oder von TMDb). Der Vorschlag oben auf der Startseite zeigt ihn statt
    /// des Titels, wie im Browser. Ein älterer Server schickt ihn nicht.
    public let logo: String?

    /// Bei Folgen: die Serie, zu der sie gehören. Damit erkennt der
    /// Vorschlag oben auf der Startseite eine Serie, die schon unter
    /// „Weiterschauen" steht, und der Hinweis nach dem Ausblenden nennt
    /// die Serie statt der Folge.
    public let seriesId: String?
    public let seriesTitle: String?
    /// Bei Folgen: das Poster der Serie (Pfad auf dem Server, mit `?v=`).
    /// „Weiterschauen" zeigt es statt des Standbilds der Folge — wie im
    /// Browser (weiterKarte). Ein älterer Server schickt es nicht.
    public let seriesPoster: String?
    /// In „Weiterschauen": diese Folge ist die nächste (die davor ist
    /// fertig), nicht eine angefangene — dann „Nächste Folge" statt „Weiter bei".
    public let naechsteFolge: Bool?

    /// Wer einen Titel in eine geteilte Liste gelegt hat. Nur in den
    /// Einträgen einer Liste gesetzt, sonst immer nil.
    public let hinzugefuegtVon: String?

    /// Bei Serien: wie viele Folgen dieses Profil gesehen hat, von wie
    /// vielen. Nur die eigenen — der Server rechnet das je Konto, und
    /// niemand sonst bekommt es zu sehen.
    public let gesehen: Int?
    public let folgen: Int?

    /// Abzeichen auf der Karte: neu dazugekommen (sieben Tage), neue
    /// Folgen seit einer Woche, Qualität (SD/HD/4K), HDR-Art (HDR10, HLG,
    /// DV …) und die meisten Tonkanäle der besten Datei.
    public var neu: Bool?
    public let neueFolgen: Int?
    public let qualitaet: String?
    public let hdr: String?
    public let kanaele: Int?

    public var isSeen: Bool { finished == true }

    /// Ein Special ohne eigene Nummer („S08E00 - The Last Watch"): Der
    /// Server zählt es ab 1000 in Staffel 0 — die Nummer ist selbst
    /// vergeben, angezeigt wird „Special" statt „Folge 1001". Echte
    /// S00Exx (unter 1000) behalten ihre Nummer. Wie im Browser (ohneNummer).
    public var specialOhneNummer: Bool {
        guard kind == "episode", (seasonNo ?? 0) == 0 else { return false }
        if let e = episodeNo { return e >= Item.specialOhneNummerAb }
        return special == true
    }

    /// Ab dieser Nummer ist eine Folge in Staffel 0 ein Special ohne eigene Nummer.
    public static let specialOhneNummerAb = 1000

    /// Die Nummer einer Folge in Listen — leer bei Specials ohne Nummer.
    public var folgenNummer: String {
        if specialOhneNummer { return "" }
        return episodeNo.map(String.init) ?? ""
    }

    /// „3 Titel" in Folgenlisten, bei Specials ohne Nummer nur der Titel.
    public var folgenListenName: String {
        let nr = folgenNummer
        return nr.isEmpty ? title : nr + " " + title
    }

    /// „S1 F2" — oder „Special" bei Specials ohne eigene Nummer; nil ohne Nummern.
    public var folgenKurz: String? {
        guard kind == "episode" else { return nil }
        if specialOhneNummer { return String(localized: "Special", bundle: .bobcineKit, locale: .bobcine) }
        guard let staffel = seasonNo, let folge = episodeNo else { return nil }
        let s: Int = staffel, e: Int = folge
        return String(localized: "S\(s) F\(e)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „Folge 3: Titel" für VoiceOver, bei Specials ohne Nummer „Special: Titel".
    public var folgeBarrierefrei: String {
        if specialOhneNummer {
            return String(localized: "Special", bundle: .bobcineKit, locale: .bobcine) + ": " + title
        }
        let n: Int = episodeNo ?? 0
        return String(localized: "Folge \(n): \(title)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Das Abzeichen links oben: „Neu", „Neue Folge", „3 neue Folgen".
    /// Eine ganz neue Serie ist „Neu", nicht „12 neue Folgen" — wie im
    /// Browser (app.js: abzeichen). „Neu" nie auf einem Titel, den man schon
    /// gesehen oder angefangen hat.
    public var abzeichenNeu: String? {
        if neu == true, !isSeen, !istAngefangen { return String(localized: "Neu", bundle: .bobcineKit, locale: .bobcine) }
        // Einzahl und Mehrzahl („Neue Folge") stehen im Katalog.
        if let n = neueFolgen, n > 0 {
            // Einzahl im Code, nicht nur im Katalog: ohne übersetzten Katalog
            // (swift test, Quellsprache) stünde sonst „1 neue Folgen".
            return n == 1 ? String(localized: "Neue Folge", bundle: .bobcineKit, locale: .bobcine)
                : String(localized: "\(n) neue Folgen", bundle: .bobcineKit, locale: .bobcine)
        }
        return nil
    }

    /// Die Abzeichen rechts oben: 4K und die HDR-Art. HD und SD zeigt die
    /// Karte nicht — das ist der Normalfall und sagt nichts.
    public var abzeichenTechnik: [String] {
        var out: [String] = []
        if qualitaet == "4K" { out.append("4K") }
        if let name = Technik.hdrName(hdr) { out.append(name) }
        return out
    }

    /// „4 von 10 Folgen" oder „alle 10 Folgen gesehen" — die Zeile unter
    /// einer Serienkarte. nil, wenn es nichts zu sagen gibt: kein Stand,
    /// keine Folgen, kein Serien-Eintrag.
    public var folgenStand: String? {
        guard kind == "series", let folgen, folgen > 0, let gesehen, gesehen > 0 else { return nil }
        if gesehen >= folgen { return String(localized: "alle \(folgen) Folgen gesehen", bundle: .bobcineKit, locale: .bobcine) }
        return String(localized: "\(gesehen) von \(folgen) Folgen", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Der Anteil gesehener Folgen in Prozent, für den Balken auf der
    /// Serienkarte. 0, wenn nichts bekannt ist.
    public var folgenAnteil: Double {
        guard kind == "series", let folgen, folgen > 0, let gesehen else { return 0 }
        return min(100, Double(gesehen) / Double(folgen) * 100)
    }
    public var isOnList: Bool { onList == true }
    public var isFavorite: Bool { favorite == true }

    /// Das Jahr, wie es unter einem Titel steht: bei Serien
    /// „seit 2014", solange sie läuft, „2014–2020", wenn sie beendet ist —
    /// sonst nur das Jahr. Dieselbe Regel wie im Browser (app.js: jahre).
    /// nil, wenn der Titel kein Jahr hat.
    public var jahresText: String? {
        guard let year, year > 0 else { return nil }
        guard kind == "series", let laeuftNoch else { return String(year) }
        if laeuftNoch { return String(localized: "seit \(String(year))", bundle: .bobcineKit, locale: .bobcine) }
        // Ein Halbgeviertstrich, kein Bindestrich: so schreibt man Spannen.
        if let endYear, endYear > 0, endYear != year { return "\(year)–\(endYear)" }
        return String(year)
    }

    /// „Film · 2013", „Serie · seit 2015" — in „Empfohlen" unter der Suche.
    public var artUndJahr: String {
        let art = kind == "movie" ? String(localized: "Film", bundle: .bobcineKit, locale: .bobcine)
                                  : String(localized: "Serie", bundle: .bobcineKit, locale: .bobcine)
        return [art, jahresText].compactMap { $0 }.joined(separator: " · ")
    }

    /// Der Stand eines Bildes (`?v=` in der Adresse, die der Server am
    /// Titel schickt): „poster", „backdrop" oder „frame". nil ohne Stand.
    public func bildStand(_ art: String) -> String? {
        let pfad: String?
        switch art {
        case "poster": pfad = poster
        case "backdrop": pfad = backdrop
        case "frame": pfad = frame
        case "logo": pfad = logo
        default: pfad = nil
        }
        guard let pfad, let teile = URLComponents(string: pfad),
              let v = teile.queryItems?.first(where: { $0.name == "v" })?.value, !v.isEmpty
        else { return nil }
        return v
    }

    public var percent: Double { progress ?? 0 }
    /// Ein Teil ist schon geschaut — bei einer Serie eine Folge.
    public var istAngefangen: Bool { percent > 0 || resumeSeconds > 0 || (gesehen ?? 0) > 0 }
    public var resumeSeconds: Double { Double(resumeMs ?? 0) / 1000 }
    public var runtimeSeconds: Double { Double(runtimeMs ?? 0) / 1000 }

    /// Welches Bild als Poster dient: das Poster, sonst das Standbild.
    ///
    /// Fehlt beides, bleibt es beim Poster — dann antwortet der Server mit
    /// nichts, und `Artwork` zeigt den Titel. Ein älterer Server ohne
    /// `frame` verhält sich damit genau wie bisher.
    public var posterArt: String {
        if poster == nil, frame != nil { return "frame" }
        return "poster"
    }

    /// Welches Bild in die Breite geht: Hintergrund, Standbild, Poster.
    /// Ein Standbild ist breit wie der Film und passt dorthin besser als
    /// ein hochkant beschnittenes Poster.
    public var wideArt: String {
        if backdrop != nil { return "backdrop" }
        // Bei Folgen ist das Poster das breite Standbild von TMDb.
        if kind == "episode", poster != nil { return "poster" }
        if frame != nil { return "frame" }
        return "poster"
    }

    /// „2019 · 1 Std. 58 Min. · Drama“ — die Zeile unter dem Titel.
    public var subtitleLine: String {
        var parts: [String] = []
        if let jahr = jahresText { parts.append(jahr) }
        if let runtimeMs, runtimeMs > 0 { parts.append(Self.duration(ms: runtimeMs)) }
        if let ageYears { parts.append(String(localized: "ab \(ageYears)", bundle: .bobcineKit, locale: .bobcine)) }
        if let genres, !genres.isEmpty { parts.append(genres.prefix(2).joined(separator: " · ")) }
        return parts.joined(separator: " · ")
    }

    public static func duration(ms: Int64) -> String {
        let minutes = Int((Double(ms) / 60000).rounded())
        if minutes >= 60 {
            let stunden = minutes / 60, rest = minutes % 60
            return String(localized: "\(stunden) Std. \(rest) Min.", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "\(minutes) Min.", bundle: .bobcineKit, locale: .bobcine)
    }
}

public struct MediaFile: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let itemId: String
    public let path: String
    public let sizeBytes: Int64
    public let partNo: Int
    public let edition: String?
    public let container: String?
    public let durationMs: Int64?
    public let bitrate: Int?
    public let width: Int?
    public let height: Int?
    public let videoCodec: String?
    public let hdr: String?
    public let missing: Bool?
    /// Die Fassung, die jemand in der Verwaltung gewählt hat.
    /// Fehlt, wenn keine gewählt ist — dann nimmt Bobcine die grösste.
    public let preferred: Bool?
    /// Tonspuren und Untertitel, Kapitel — gefüllt, sobald der Server die
    /// Datei ausgemessen hat. Ein älterer Server schickt nichts davon.
    public let tracks: [Track]?
    public let chapters: [Chapter]?
    /// Defekt: Der Server konnte die Datei nicht ausmessen — „leer",
    /// „gesperrt" oder „kaputt". Sie lässt sich nicht abspielen (422
    /// datei_defekt) und wird weder als Fassung noch als Standard
    /// angeboten. Ein älterer Server schickt das Feld nicht. `var` mit
    /// Vorgabe, damit es dekodiert wird und der Initialisierer es nicht verlangt.
    public var defekt: String? = nil

    public var isMissing: Bool { missing == true }
    public var isPreferred: Bool { preferred == true }
    /// Ob sich die Datei abspielen lässt: vorhanden und nicht defekt.
    public var isDefekt: Bool { !(defekt ?? "").isEmpty }
    public var nutzbar: Bool { !isMissing && !isDefekt }

    /// „1080p · MKV · 4,2 GB" — Auflösung, Format, Grösse. Für das
    /// Aufräumen, wo man Fassungen nebeneinander vergleicht; der Codec
    /// hilft dort weniger als das Format.
    public var formatZeile: String {
        var parts: [String] = []
        if let height, height > 0 { parts.append("\(height)p") }
        if let container, !container.isEmpty { parts.append(container.uppercased()) }
        if sizeBytes > 0 { parts.append(Self.groesse(sizeBytes)) }
        return parts.joined(separator: " · ")
    }

    /// „4.2 GB" (in Deutschland „4,2 GB"), unter einem GB „830 MB".
    public static func groesse(_ bytes: Int64) -> String {
        let gb = Double(bytes) / 1_000_000_000
        if gb < 1 { return Sprache.zahl(Int((Double(bytes) / 1_000_000).rounded())) + " MB" }
        return gb.formatted(.number.precision(.fractionLength(1)).locale(.bobcine)) + " GB"
    }
    public var durationSeconds: Double { Double(durationMs ?? 0) / 1000 }

    /// Die Tonspuren, in der Reihenfolge der Datei.
    public var tonspuren: [Track] { (tracks ?? []).filter { $0.kind == "audio" } }
    /// Die Untertitel, die sich als Text ausliefern lassen. Bild-Untertitel
    /// (PGS, DVD) bleiben weg — die kann der Server nur einbrennen.
    public var textspuren: [Track] { (tracks ?? []).filter { $0.kind == "subtitle" && !$0.isBitmap } }

    /// „1080p · h264 · 4.2 GB“
    public var techLine: String {
        var parts: [String] = []
        if let height, height > 0 { parts.append("\(height)p") }
        if let videoCodec, !videoCodec.isEmpty { parts.append(videoCodec) }
        if let hdr, !hdr.isEmpty { parts.append(hdr) }
        if sizeBytes > 0 { parts.append(Self.groesse(sizeBytes)) }
        return parts.joined(separator: " · ")
    }
}

/// Eine Spur in einer Datei: Ton oder Untertitel. `index` ist die Nummer,
/// mit der der Server sie anspricht — `?spur=` am Strom für den Ton, der
/// Pfad `/subtitles/{index}.vtt` für Untertitel. Externe Untertitel
/// (.srt neben dem Film) zählen ab 1000.
public struct Track: Codable, Identifiable, Hashable, Sendable {
    public let index: Int
    public let kind: String          // audio | subtitle
    public let codec: String?
    public let language: String?     // zwei Buchstaben, oder „und"
    public let title: String?
    public let channels: Int?
    public let forced: Bool?
    public let hearingImpaired: Bool?
    public let external: Bool?
    public let bitmap: Bool?

    public var id: Int { index }
    public var isAudio: Bool { kind == "audio" }
    public var isSubtitle: Bool { kind == "subtitle" }
    public var isForced: Bool { forced == true }
    public var isHearingImpaired: Bool { hearingImpaired == true }
    public var isExternal: Bool { external == true }
    public var isBitmap: Bool { bitmap == true }

    /// Die Sprache als Kürzel, nie leer: „de", „en", sonst „und".
    public var sprache: String {
        guard let language, !language.isEmpty else { return "und" }
        return language
    }

    /// „Deutsch (5.1)", „Englisch (erzwungen)", „Unbekannt (Datei)" —
    /// derselbe Name wie im Browser und in der HLS-Liste des Servers.
    public var name: String { Spuren.name(self) }
}

/// Ein Kapitel in einer Datei. `kind` sagt, ob es der Vorspann oder der
/// Abspann ist; der Server leitet daraus `intro` und `creditsMs` ab.
public struct Chapter: Codable, Identifiable, Hashable, Sendable {
    public let index: Int
    public let startMs: Int64
    public let endMs: Int64
    public let title: String?
    public let kind: String          // intro | credits | normal

    public var id: Int { index }
}

/// Wo der Vorspann einer Folge liegt. `quelle` ist „kapitel", wenn die
/// Datei es selbst sagt, „serie", wenn jemand mit Zugang zur Verwaltung
/// ihn für die ganze Serie markiert hat.
public struct Vorspann: Codable, Hashable, Sendable {
    public let vonMs: Int64
    public let bisMs: Int64
    public let quelle: String

    public var von: Double { Double(vonMs) / 1000 }
    public var bis: Double { Double(bisMs) / 1000 }
    public var vonSerie: Bool { quelle == "serie" }

    /// Liegt diese Stelle im Vorspann? Mit etwas Luft an beiden Enden,
    /// damit der Knopf nicht schon in der ersten Sekunde aufspringt und
    /// nicht nach dem Sprung noch einmal.
    public func enthaelt(_ sekunden: Double) -> Bool {
        sekunden >= von + 0.5 && sekunden < bis - 1
    }
}

public struct SharedRating: Codable, Hashable, Sendable {
    public let name: String
    public let avatar: String
    /// Die Bewertung 1–10. Ein älterer Server schickt nur `stars` (1–5).
    public let rating: Int?
    public let stars: Int

    /// Die Bewertung 1–10, auch von einem älteren Server.
    public var wert: Int {
        if let r = rating {
            return r
        }
        return min(5, max(0, stars)) * 2
    }
}

extension Item {
    /// Die eigene Bewertung 1–10 (0 = keine). Ein älterer Server kennt nur
    /// `myRating` in Sternen 1–5 — die zählen doppelt.
    public var eigeneBewertung: Int {
        if let r = myRating10 {
            return r
        }
        return min(5, max(0, myRating ?? 0)) * 2
    }

    /// Setzt die eigene Bewertung (1–10, 0 löscht) samt den Sternen für
    /// ältere Ansichten.
    public mutating func bewertungSetzen(_ wert: Int) {
        if wert > 0 {
            myRating10 = wert
            myRating = min(5, (wert + 1) / 2)
        } else {
            myRating10 = nil
            myRating = nil
        }
    }
}

public struct ItemDetail: Codable, Sendable {
    public var item: Item
    public let files: [MediaFile]
    public let sharedRatings: [SharedRating]?
    public let seasons: [Item]?
    /// Die Filmreihe, zu der ein Film gehört. Nur bei Filmen, und nur
    /// wenn das Profil mindestens zwei Filme daraus sehen darf.
    public let collection: Reihe?
    /// Bei Folgen (und Filmen mit Kapiteln): wo der Vorspann liegt, wo der
    /// Abspann beginnt, zu welcher Serie die Folge gehört.
    public let intro: Vorspann?
    public let creditsMs: Int64?
    public let seriesId: String?
    /// Die Besetzung, mit Bildern über die eigene Bilderroute des Servers.
    public let cast: [Mitwirkender]?
    /// Titel, die zu diesem passen: dieselbe Reihe, geteilte Besetzung,
    /// gleiche Genres — nur aus dem, was dieses Profil sehen darf.
    public let similar: [Item]?
    /// Vorspann und Abspann je Fassung, nach der Kennung ihrer (ersten)
    /// Datei — nur, wenn es mehr als eine gibt. `intro` und `creditsMs`
    /// oben gelten für die erste vorhandene Datei.
    public let jeDatei: [String: VorspannDatei]?
    /// Links auf die Seite des Titels bei IMDb und TMDb — für die Wertungen.
    public let links: [TitelLink]?
    /// „nfo": Die Note stammt aus einer NFO ohne Quelle; sie steht dann
    /// neutral da, ohne IMDb-Schriftzug (`Wertungen.liste`).
    public let bewertungQuelle: String?
    /// Bei Serien mit TMDb-Kennung (StaffelLuecken.swift): die Kennung (zum
    /// Wünschen einer Staffel), die fehlenden Staffeln (gesendet und
    /// kommend) und je vorhandener Staffel die fehlenden Folgen. Ältere
    /// Server schicken nichts davon.
    public let tmdbId: String?
    public var fehlendeStaffeln: [FehlendeStaffel]?
    public let fehlendeFolgen: [FehlendeFolgen]?
    /// Bei einem Film in einer Reihe: der wievielte Teil er ist, und wie
    /// viele die Reihe zählt — wie auf der Seite der Reihe, also samt den
    /// Filmen, die fehlen, sobald der Server die Sammlung kennt.
    public let reiheTeil: ReiheTeil?
    /// Die Beschreibung ist maschinell übersetzt: welcher Dienst es war
    /// (leer oder fehlend: nicht übersetzt). Darunter steht dann ein Hinweis.
    public let overviewMaschinell: String?
    /// Was eine NFO-Datei neben dem Titel weiss und TMDb nicht liefert:
    /// Tagline, Regie, Drehbuch, Studio, Länder, Schlagworte (nfo_zusatz.go).
    public let nfo: NfoAngaben?

    /// Ob unter der Beschreibung „maschinell übersetzt" steht.
    public var beschreibungMaschinell: Bool {
        !(overviewMaschinell ?? "").isEmpty && !(item.overview ?? "").isEmpty
    }

    /// Die Wertungen unter dem Titel, wie im Browser.
    public var wertungen: [Wertung] {
        Wertungen.liste(item, links: links, neutral: bewertungQuelle == "nfo")
    }

    /// Die Datei, die „Ansehen" spielt: die erste Fassung (Teil 1,
    /// vorhanden, nicht defekt), sonst irgendeine abspielbare — wie im Browser.
    public var playable: MediaFile? {
        files.first { $0.nutzbar && $0.partNo <= 1 } ?? files.first { $0.nutzbar }
    }

    /// Vorspann und Abspann der Datei, die wirklich läuft: aus `jeDatei`,
    /// wenn der Server sie für diese Datei nennt, sonst die Angaben oben.
    public func marken(fuer fileId: String) -> (intro: Vorspann?, creditsMs: Int64?) {
        if let je = jeDatei?[fileId] { return (je.intro, je.creditsMs) }
        return (intro, creditsMs)
    }
}

/// Die Angaben aus der NFO-Datei auf der Titelseite (`ItemDetail.nfo`).
public struct NfoAngaben: Codable, Hashable, Sendable {
    public let tagline: String?
    public let regie: [String]?
    public let drehbuch: [String]?
    public let studios: [String]?
    public let tags: [String]?
    public let laender: [String]?

    public init(tagline: String? = nil, regie: [String]? = nil, drehbuch: [String]? = nil,
                studios: [String]? = nil, tags: [String]? = nil, laender: [String]? = nil) {
        self.tagline = tagline
        self.regie = regie
        self.drehbuch = drehbuch
        self.studios = studios
        self.tags = tags
        self.laender = laender
    }

    /// Die Tagline, falls es eine gibt.
    public var taglineText: String? {
        guard let t = tagline?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty else { return nil }
        return t
    }

    /// Die Zeilen unter der Beschreibung — „Regie: …", „Studio: …" — in
    /// derselben Reihenfolge wie im Browser (nfoAngaben); leere fallen weg.
    public var zeilen: [NfoZeile] {
        let roh: [(String, [String]?)] = [
            (String(localized: "Regie", bundle: .bobcineKit, locale: .bobcine), regie),
            (String(localized: "Drehbuch", bundle: .bobcineKit, locale: .bobcine), drehbuch),
            (String(localized: "Studio", bundle: .bobcineKit, locale: .bobcine), studios),
            (String(localized: "Land", bundle: .bobcineKit, locale: .bobcine), laender),
            (String(localized: "Schlagworte", bundle: .bobcineKit, locale: .bobcine), tags),
        ]
        return roh.compactMap { titel, werte in
            let liste = (werte ?? []).map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
            return liste.isEmpty ? nil : NfoZeile(titel: titel, wert: liste.joined(separator: ", "))
        }
    }
}

/// Eine Zeile der NFO-Angaben: „Regie" — „Christopher Nolan".
public struct NfoZeile: Hashable, Sendable, Identifiable {
    public let titel: String
    public let wert: String
    public var id: String { titel }
}

/// Der Platz eines Films in seiner Reihe (`ItemDetail.reiheTeil`).
public struct ReiheTeil: Codable, Hashable, Sendable {
    public let nummer: Int
    public let gesamt: Int

    public init(nummer: Int, gesamt: Int) {
        self.nummer = nummer
        self.gesamt = gesamt
    }

    /// „Teil 2 von 5" — nil, wenn die Angaben nicht zusammenpassen.
    public var text: String? {
        guard nummer >= 1, gesamt >= 2, nummer <= gesamt else { return nil }
        return String(localized: "Teil \(nummer) von \(gesamt)", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// Vorspann und Abspann einer bestimmten Datei (`ItemDetail.jeDatei`).
public struct VorspannDatei: Codable, Hashable, Sendable {
    public let intro: Vorspann?
    public let creditsMs: Int64?
}

/// Jemand aus der Besetzung eines Titels. `bild` ist ein Pfad wie
/// `/api/v1/art/{id}/cast03`, ohne Token.
public struct Mitwirkender: Codable, Identifiable, Hashable, Sendable {
    public let name: String
    public let rolle: String?
    public let bild: String?

    public var id: String { name }
    public var initial: String { String(name.prefix(1)).uppercased() }
    /// Die Bildart für die Bilderroute — „cast03" aus dem Pfad.
    public var bildArt: String? {
        guard let bild, let letzte = bild.split(separator: "/").last, !letzte.isEmpty else { return nil }
        return String(letzte)
    }
}

/// Die Startseite: Reihen, wie der Server sie zusammenstellt. Die App
/// kennt keinen Schlüssel fest — jede Reihe, die kommt, wird gezeigt
/// („Weiterschauen", „Noch nicht angefangen", je ein Genre, „Zufällig" …).
public struct HomeRow: Codable, Identifiable, Sendable {
    public let key: String
    public let title: String
    public let wide: Bool?
    public let items: [Item]

    public var id: String { key }
    public var isWide: Bool { wide == true }
}

public struct Home: Codable, Sendable {
    public let rows: [HomeRow]
}

/// Die Reihen der Startseite so, wie der Browser sie zeigt (app.js:
/// reihenOhneWiederholung, neuGedaempft):
///
/// - Bei kleiner Bibliothek zeigten „Neu", „Gut bewertet", „Drama" und
///   „Noch nicht angefangen" dieselben acht Titel. Eine Reihe, die zu über
///   70 % wiederholt, was weiter oben schon stand, und weniger als vier
///   eigene Titel hat, fällt weg. Weiterschauen und breite Reihen bleiben.
/// - „Neu" auf dem Poster sagt nur etwas, wenn es nicht auf allem steht:
///   in der Reihe „Neu dazugekommen" nicht, und nicht, wo mehr als ein
///   Drittel neu ist.
/// - Leere Reihen fallen weg.
public enum Startseite {
    public static func aufbereitet(_ rows: [HomeRow]) -> [HomeRow] {
        var schon = Set<String>()
        var out: [HomeRow] = []
        for r in rows where !r.items.isEmpty {
            if !(r.isWide || r.key == "resume") {
                let ids = r.items.map(\.id)
                let eigene = ids.filter { !schon.contains($0) }.count
                if Double(ids.count - eigene) / Double(ids.count) > 0.7 && eigene < 4 { continue }
                schon.formUnion(ids)
            }
            out.append(HomeRow(key: r.key, title: r.title, wide: r.wide, items: neuGedaempft(r)))
        }
        return out
    }

    /// Wie viele Reihen vor den Filmreihen stehen: die erste — und steht
    /// „Für dich" gleich unter „Weiterschauen", beide (app.js: vorDenFilmreihen).
    public static func vorDenFilmreihen(_ rows: [HomeRow]) -> Int {
        rows.count >= 2 && rows[0].key == "resume" && rows[1].key == "fuerdich" ? 2 : 1
    }

    public static func neuGedaempft(_ r: HomeRow) -> [Item] {
        let neu = r.items.filter { $0.neu == true && !$0.isSeen }.count
        guard r.key == "new" || Double(neu) > Double(r.items.count) / 3 else { return r.items }
        return r.items.map { titel in
            var x = titel
            if x.neu == true { x.neu = false }
            return x
        }
    }
}

// MARK: - Neuigkeiten

/// Eine Neuigkeit: neue Folgen einer Serie, die ich schaue oder gemerkt
/// habe, ein neuer Film in einer Reihe, aus der ich etwas gesehen habe,
/// oder was in der Woche dazukam. Alles aus dem eigenen Stand — niemand
/// sonst bekommt diese Liste zu sehen.
public struct Neuigkeit: Codable, Identifiable, Hashable, Sendable {
    public let art: String           // folgen | reihe | neu
    public let itemId: String?
    public let titel: String
    public let text: String
    public let at: Date
    public let anzahl: Int?
    /// Bei „{n} neue Titel" die Titel selbst (jüngste zuerst, höchstens so
    /// viele, wie der Server mitschickt) — damit die Zeile aufklappen
    /// kann, statt ins Leere zu führen. Ein älterer Server schickt nichts.
    public let titelListe: [Item]?

    public var id: String { "\(art)-\(itemId ?? "")-\(at.timeIntervalSince1970)" } // sprache: fest

    /// Ob die Zeile aufklappt: kein einzelner Titel, aber eine Liste — wie im Browser.
    public var klappbar: Bool { (itemId ?? "").isEmpty && !(titelListe ?? []).isEmpty }

    /// Wie viele neue Titel nicht in der Liste stehen („und 4 weitere …").
    public var weitere: Int { max(0, max(0, anzahl ?? 0) - (titelListe ?? []).count) }

    /// Ist sie jünger als das letzte Öffnen der Liste?
    public func istNeu(gelesenBis: Date?) -> Bool {
        guard let gelesenBis else { return true }
        return at > gelesenBis
    }

    /// Das Symbol dazu — Fernseher, Stapel, Film.
    public var symbol: String {
        switch art {
        case "folgen": "tv"
        case "reihe": "square.stack"
        default: "film"
        }
    }
}

extension Neuigkeit {
    private enum CodingKeys: String, CodingKey {
        case art, itemId, titel, text, at, anzahl, titelListe
    }

    /// Eigens geschrieben, damit ein Titel in `titelListe`, der sich nicht
    /// lesen lässt, nur sich selbst kostet — nicht die ganze Liste der
    /// Neuigkeiten. In einer Erweiterung, damit der gewöhnliche
    /// Initialisierer bleibt.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let liste = try c.decodeIfPresent([NachsichtigerTitel].self, forKey: .titelListe)
        self.init(
            art: try c.decode(String.self, forKey: .art),
            itemId: try c.decodeIfPresent(String.self, forKey: .itemId),
            titel: try c.decode(String.self, forKey: .titel),
            text: try c.decode(String.self, forKey: .text),
            at: try c.decode(Date.self, forKey: .at),
            anzahl: try c.decodeIfPresent(Int.self, forKey: .anzahl),
            titelListe: liste?.compactMap(\.item))
    }
}

/// Ein Titel, der beim Lesen nicht scheitert: unlesbar heisst `nil`.
private struct NachsichtigerTitel: Decodable {
    let item: Item?
    init(from decoder: Decoder) throws { item = try? Item(from: decoder) }
}

/// Die Antwort auf GET /news.
public struct Neuigkeiten: Codable, Sendable {
    public let eintraege: [Neuigkeit]
    public let ungelesen: Int
    /// Bis wann alles gelesen ist. Wer die Liste nie geöffnet hat, bekommt
    /// vom Server die Nullzeit von Go („0001-01-01T00:00:00Z") — die gilt
    /// hier als „nie", und ein unlesbarer Wert ebenso, statt die ganze
    /// Antwort scheitern zu lassen.
    public let gelesenBis: Date?

    private enum CodingKeys: String, CodingKey { case eintraege, ungelesen, gelesenBis }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        eintraege = try c.decodeIfPresent([Neuigkeit].self, forKey: .eintraege) ?? []
        ungelesen = try c.decodeIfPresent(Int.self, forKey: .ungelesen) ?? 0
        let bis = (try? c.decodeIfPresent(Date.self, forKey: .gelesenBis)) ?? nil
        // Vor 1971 heisst: die Nullzeit, also nie.
        gelesenBis = bis.flatMap { $0.timeIntervalSince1970 > 0 ? $0 : nil }
    }
}

// MARK: - Suche

/// Jemand aus der Besetzung, auf den die Suche passt — als Sprungbrett zu
/// „alles mit …". `bild` ist ein Pfad auf dem Server, ohne Token.
public struct PersonTreffer: Codable, Identifiable, Hashable, Sendable {
    public let name: String
    public let anzahl: Int
    public let itemId: String?
    public let bild: String?

    public var id: String { name }
    public var initial: String { String(name.prefix(1)).uppercased() }
    /// „3 Titel" — Filme und Serien gemischt.
    public var anzahlText: String { String(localized: "\(anzahl) Titel", bundle: .bobcineKit, locale: .bobcine) }
}

/// Woher die Angaben über eine Person stammen — „TMDb", „Wikipedia".
public struct PersonQuelle: Codable, Hashable, Sendable {
    public let name: String
    public let url: String

    /// Die Adresse, aber nur, wenn sie eine Web-Adresse ist. Was hier steht,
    /// kommt aus der Datenbank des Servers; ein „javascript:" oder eine
    /// fremde App-Adresse soll daraus kein Knopf werden — wie `nurHttp`
    /// im Browser.
    public var link: URL? { Session.sourceLink(url) }
}

/// Die Personenseite (GET /persons/{name}): Foto, Lebensdaten,
/// Biografie, Quellen. Alles ausser dem Namen kann fehlen — kennt TMDb die
/// Person nicht, bleibt es beim Namen und ihren Titeln.
///
/// `bild` ist ein Pfad wie `/api/v1/persons/Tom%20Hanks/bild`, ohne
/// Schlüssel; die Adresse dazu baut `APIClient.personBildURL`.
public struct PersonInfo: Codable, Hashable, Sendable {
    public let name: String
    public let bio: String?
    /// Die Sprache der Biografie — „de", sonst meist „en".
    public let bioSprache: String?
    /// JJJJ-MM-TT, so wie TMDb es schreibt.
    public let geboren: String?
    public let gestorben: String?
    public let geburtsort: String?
    public let quellen: [PersonQuelle]?
    public let bild: String?

    /// Die Biografie, falls es eine gibt — ohne Leerzeilen an den Enden.
    public var biografie: String? {
        guard let text = bio?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty else { return nil }
        return text
    }

    /// Steht die Biografie nicht auf Deutsch? Dann sagt die Seite es, statt
    /// stillschweigend Englisch zu zeigen.
    public var bioNichtDeutsch: Bool {
        guard biografie != nil, let sprache = bioSprache, !sprache.isEmpty else { return false }
        return sprache.lowercased() != "de"
    }

    /// „geboren 23.12.1968 in Queens · gestorben 1.2.2020" — leer, wenn
    /// nichts bekannt ist.
    public var lebensdaten: String {
        var teile: [String] = []
        if let geboren, !geboren.isEmpty {
            var text = String(localized: "geboren \(Self.datum(geboren))", bundle: .bobcineKit, locale: .bobcine)
            if let ort = geburtsort, !ort.isEmpty { text = String(localized: "geboren \(Self.datum(geboren)) in \(ort)", bundle: .bobcineKit, locale: .bobcine) }
            teile.append(text)
        }
        if let gestorben, !gestorben.isEmpty { teile.append(String(localized: "gestorben \(Self.datum(gestorben))", bundle: .bobcineKit, locale: .bobcine)) }
        return teile.joined(separator: " · ")
    }

    /// „TMDb, Wikipedia" — die Namen der Quellen.
    public var quellenText: String {
        (quellen ?? []).map(\.name).filter { !$0.isEmpty }.joined(separator: ", ")
    }

    /// „1968-12-23" → „23.12.1968", wie im Browser ohne führende Null —
    /// auf Englisch „12/23/1968" bzw. „23/12/1968". Nur ein Jahr bleibt
    /// ein Jahr; Unlesbares bleibt, wie es kam.
    public static func datum(_ text: String) -> String {
        let t = text.prefix(10).split(separator: "-")
        if t.count == 3, let j = Int(t[0]), let m = Int(t[1]), let d = Int(t[2]) {
            return Sprache.datum(jahr: j, monat: m, tag: d)
        }
        return text
    }
}

/// Wie der Server die Eingabe gedeutet hat: „Komödie 90er" wird zu Genre
/// Komödie und den Jahren 1990 bis 1999, „Filme mit Tom Hanks" zu einer
/// Person. Was übrig bleibt, steht in `text`.
public struct Deutung: Codable, Hashable, Sendable {
    public let text: String?
    public let genre: String?
    public let person: String?
    public let jahrVon: Int?
    public let jahrBis: Int?

    /// Ob mehr herauskam als blosser Text.
    public var gedeutet: Bool { person != nil || genre != nil || jahrVon != nil }

    /// „mit Tom Hanks · Komödie · 1990–1999" — die Zeile über den Treffern.
    public var beschreibung: String {
        var teile: [String] = []
        if let person, !person.isEmpty { teile.append(String(localized: "mit \(person)", bundle: .bobcineKit, locale: .bobcine)) }
        if let genre, !genre.isEmpty { teile.append(genre) }
        if let jahrVon {
            if let jahrBis, jahrBis != jahrVon { teile.append("\(jahrVon)–\(jahrBis)") }
            else { teile.append(String(jahrVon)) }
        }
        if let text, !text.isEmpty { teile.append("„\(text)“") }
        return teile.joined(separator: " · ")
    }
}

/// Die Antwort auf GET /search: Titel, dazu passende Personen und Genres,
/// und wie die Eingabe gedeutet wurde. Personen, Genres und Deutung fehlen
/// bei leerer Eingabe und bei einem älteren Server.
public struct Suchergebnis: Codable, Sendable {
    public let items: [Item]
    public let personen: [PersonTreffer]?
    public let genres: [String]?
    /// Filmreihen und eigene Sammlungen, deren Name zur Eingabe passt —
    /// „Harry Potter" findet die Reihe, nicht nur die einzelnen Filme.
    /// Fehlen bei einem älteren Server.
    public let reihen: [Reihe]?
    public let sammlungen: [Sammlung]?
    public let deutung: Deutung?
    /// Folgen, deren Titel passt („die Folge mit dem Bunker") — als breite
    /// Karten, ein Tipp spielt ab. Ein älterer Server schickt keine.
    public var folgen: [Item]? = nil
    /// Kein genauer Treffer, aber ein naher: mit dieser Schreibweise hat
    /// der Server gesucht („Meintest du „Matrix“?").
    public var meintest: String? = nil

    public var leer: Bool {
        items.isEmpty && (personen ?? []).isEmpty && (genres ?? []).isEmpty
            && (reihen ?? []).isEmpty && (sammlungen ?? []).isEmpty && (folgen ?? []).isEmpty
    }

    /// „Meintest du …" — nur, wenn es etwas zu sagen gibt.
    public var meintestText: String? {
        guard let m = meintest?.trimmingCharacters(in: .whitespacesAndNewlines), !m.isEmpty else { return nil }
        return m
    }

    /// Gibt es Filmreihen oder Sammlungen zu zeigen?
    public var hatReihenOderSammlungen: Bool {
        !(reihen ?? []).isEmpty || !(sammlungen ?? []).isEmpty
    }

    /// „12 Treffer · mit Tom Hanks · 1990–1999"
    public var trefferzeile: String {
        var zeile = String(localized: "\(items.count) Treffer", bundle: .bobcineKit, locale: .bobcine)
        if let deutung, deutung.gedeutet { zeile += " · " + deutung.beschreibung }
        return zeile
    }
}

extension Suchergebnis {
    private enum Schluessel: String, CodingKey {
        case items, personen, genres, reihen, sammlungen, deutung, folgen, meintest
    }

    /// Reihen und Sammlungen sind Beiwerk: passt dort etwas nicht, sollen
    /// die Titel trotzdem erscheinen — darum `try?` statt eines Fehlers,
    /// der die ganze Suche leer liesse.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Schluessel.self)
        self.init(items: try c.decodeIfPresent([Item].self, forKey: .items) ?? [],
                  personen: try c.decodeIfPresent([PersonTreffer].self, forKey: .personen),
                  genres: try c.decodeIfPresent([String].self, forKey: .genres),
                  reihen: try? c.decodeIfPresent([Reihe].self, forKey: .reihen),
                  sammlungen: try? c.decodeIfPresent([Sammlung].self, forKey: .sammlungen),
                  deutung: try? c.decodeIfPresent(Deutung.self, forKey: .deutung),
                  folgen: (try? c.decodeIfPresent([Nachsichtig<Item>].self, forKey: .folgen))?.compactMap(\.wert),
                  meintest: try? c.decodeIfPresent(String.self, forKey: .meintest))
    }
}

// MARK: - Raster

/// Eine Seite des Rasters „Filme" oder „Serien" (GET /items?seite=1):
/// die Titel ab `offset`, wie viele es insgesamt sind, ob es weitergeht,
/// und die Genres aller Titel dieser Art — für die Filterknöpfe. Im
/// Server ist die Antwort eine map, darum ohne Gegenstück im Prüfer.
public struct ItemSeite: Codable, Sendable {
    public let items: [Item]
    public let gesamt: Int
    public let offset: Int
    public let weiter: Bool
    /// Go schickt `null`, wenn kein Titel ein Genre hat.
    public let genres: [String]?
    /// Bei `sort=random`: der Samen dieser Mischung — fürs Nachladen.
    public let seed: Int64?
}

// MARK: - Filmreihen

/// Eine Filmreihe: Filme, die zusammengehören, in ihrer Reihenfolge.
///
/// `source` sagt, woher die Gruppierung stammt — „tmdb", wenn die
/// Metadaten sie kennen, „auto", wenn Bobcine sie selbst erkannt hat.
public struct Reihe: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let overview: String?
    public let source: String
    public let hidden: Bool?
    public let anzahl: Int
    /// Die Bilder der Reihe selbst (von TMDb), als Pfad auf dem Server.
    /// Fehlen sie, nehmen die Apps das Bild des ersten Films —
    /// `APIClient.reiheBildURL`.
    public let poster: String?
    public let backdrop: String?
    public let items: [Item]
    /// Die Reihenfolge der ganzen Reihe laut TMDb: vorhandene Filme mit
    /// ihrer Kennung, fehlende als „tmdb:<id>". Ein älterer Server (oder
    /// eine Reihe ohne TMDb-Sammlung) schickt das Feld nicht — dann zählt
    /// `items`, wie bisher. Zusammengeführt wird in `alleFilme`.
    public let reihenfolge: [String]?
    /// Filme der TMDb-Sammlung, die nicht in der Mediathek liegen (Issue #3).
    public let fehlend: [FehlenderFilm]?
    /// Vorhandene und fehlende Filme zusammen, sobald TMDb die Teile kennt
    /// („1 von 3 Filmen"); fehlt sonst. Gleich `anzahl`: vollständig.
    public let teileGesamt: Int?
    /// Wann zuletzt ein Film dazukam (Unix-Sekunden) — zum Sortieren.
    public let zuletztNeu: Int64?

    public var isHidden: Bool { hidden == true }

    /// Wie vollständig die Reihe ist (`ReihenAuswahl.stand`).
    public var stand: ReihenStand { ReihenStand(anzahl: anzahl, teileGesamt: teileGesamt) }

    /// „3 Filme" — gezählt wird, was dieses Profil sehen darf. Kennt der
    /// Server die Teile: „2 von 3 Filmen" oder „3 Filme · vollständig",
    /// wie im Browser (reiheAnzahlText).
    public var anzahlText: String {
        let st = stand
        if st.bekannt {
            if st.fehlt > 0 {
                return String(localized: "\(st.vorhanden) von \(st.gesamt) Filmen", bundle: .bobcineKit, locale: .bobcine)
            }
            return String(localized: "\(st.vorhanden) Filme · vollständig", bundle: .bobcineKit, locale: .bobcine)
        }
        return anzahl == 1 ? String(localized: "1 Film", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "\(anzahl) Filme", bundle: .bobcineKit, locale: .bobcine)
    }
}

extension Reihe {
    private enum CodingKeys: String, CodingKey {
        case id, name, overview, source, hidden, anzahl, poster, backdrop, items, reihenfolge, fehlend
        case teileGesamt, zuletztNeu
    }

    /// Eigens geschrieben, damit die neuen Felder nie die ganze Reihe
    /// kosten: passt `reihenfolge` oder `fehlend` nicht, bleibt es bei den
    /// vorhandenen Filmen. Ein einzelner unlesbarer fehlender Film fällt
    /// allein weg.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        overview = try c.decodeIfPresent(String.self, forKey: .overview)
        source = try c.decode(String.self, forKey: .source)
        hidden = try c.decodeIfPresent(Bool.self, forKey: .hidden)
        anzahl = try c.decode(Int.self, forKey: .anzahl)
        poster = try c.decodeIfPresent(String.self, forKey: .poster)
        backdrop = try c.decodeIfPresent(String.self, forKey: .backdrop)
        items = try c.decode([Item].self, forKey: .items)
        reihenfolge = (try? c.decodeIfPresent([String].self, forKey: .reihenfolge)) ?? nil
        let roh = (try? c.decodeIfPresent([Nachsichtig<FehlenderFilm>].self, forKey: .fehlend)) ?? nil
        fehlend = roh.map { $0.compactMap(\.wert) }
        teileGesamt = (try? c.decodeIfPresent(Int.self, forKey: .teileGesamt)) ?? nil
        zuletztNeu = (try? c.decodeIfPresent(Int64.self, forKey: .zuletztNeu)) ?? nil
    }
}

// MARK: - Eigene Sammlungen

/// Eine eigene Sammlung (GET /sammlungen, /sammlungen/{id}): von der
/// Verwaltung zusammengestellt — „Weihnachtsfilme", „Marvel in
/// Reihenfolge". Jedes Profil sieht darin nur, was es ohnehin sehen darf.
///
/// In der Übersicht und in der Suche stehen nur die ersten Titel in
/// `items` (für das Bild), `anzahl` zählt alle. `bild` ist ein eigenes
/// Bild der Sammlung als Pfad auf dem Server; fehlt es, nehmen die Apps
/// das Poster des ersten Titels — `APIClient.sammlungBildURL`.
public struct Sammlung: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let beschreibung: String?
    /// hand | jahr | titel — die Reihenfolge, in der `items` kommt.
    public let sortierung: String?
    public let aufStart: Bool?
    public let bild: String?
    public let anzahl: Int
    public let items: [Item]
    /// Wonach sie sich von selbst füllt — nil: nur von Hand.
    public let regel: SammlungsRegel?
    /// Nur für die Verwaltung: die von Hand hinzugefügten Titel. Was über
    /// die Regel kommt, lässt sich nicht einzeln entfernen oder verschieben.
    public let vonHand: [String]?

    private enum CodingKeys: String, CodingKey {
        case id, name, beschreibung, sortierung, aufStart, bild, anzahl, items, regel, vonHand
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        beschreibung = try c.decodeIfPresent(String.self, forKey: .beschreibung)
        sortierung = try c.decodeIfPresent(String.self, forKey: .sortierung)
        aufStart = try c.decodeIfPresent(Bool.self, forKey: .aufStart)
        bild = try c.decodeIfPresent(String.self, forKey: .bild)
        items = try c.decodeIfPresent([Item].self, forKey: .items) ?? []
        anzahl = try c.decodeIfPresent(Int.self, forKey: .anzahl) ?? items.count
        regel = try? c.decodeIfPresent(SammlungsRegel.self, forKey: .regel)
        vonHand = try? c.decodeIfPresent([String].self, forKey: .vonHand)
    }

    /// „5 Titel" — Filme und Serien gemischt.
    public var anzahlText: String { String(localized: "\(anzahl) Titel", bundle: .bobcineKit, locale: .bobcine) }

    /// Die Beschreibung, falls es eine gibt.
    public var beschreibungText: String? {
        guard let text = beschreibung?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty else { return nil }
        return text
    }
}

// MARK: - Bildschirmzeit

/// Wie es um die Bildschirmzeit des eigenen Profils steht
/// (GET /me/bildschirmzeit). `aktiv` ist nur bei Kinderprofilen mit einer
/// Regel wahr; alles andere fehlt dann. Durchgesetzt wird die Grenze vom
/// Server — die Apps zeigen nur, wie viel noch bleibt.
public struct Bildschirmzeit: Codable, Hashable, Sendable {
    public let aktiv: Bool
    public let erlaubt: Bool?
    public let genutztMinuten: Int?
    public let budgetMinuten: Int?
    public let restMinuten: Int?
    /// „16:00" bis „19:00" — das Fenster für heute, falls es eines gibt.
    public let von: String?
    public let bis: String?
    /// Der Satz des Servers, wenn es nicht (mehr) geht.
    public let meldung: String?
    public let weiterAb: String?

    private enum CodingKeys: String, CodingKey {
        case aktiv, erlaubt, genutztMinuten, budgetMinuten, restMinuten, von, bis, meldung, weiterAb
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        aktiv = try c.decodeIfPresent(Bool.self, forKey: .aktiv) ?? false
        erlaubt = try c.decodeIfPresent(Bool.self, forKey: .erlaubt)
        genutztMinuten = try c.decodeIfPresent(Int.self, forKey: .genutztMinuten)
        budgetMinuten = try c.decodeIfPresent(Int.self, forKey: .budgetMinuten)
        restMinuten = try c.decodeIfPresent(Int.self, forKey: .restMinuten)
        von = try c.decodeIfPresent(String.self, forKey: .von)
        bis = try c.decodeIfPresent(String.self, forKey: .bis)
        meldung = try c.decodeIfPresent(String.self, forKey: .meldung)
        weiterAb = try c.decodeIfPresent(String.self, forKey: .weiterAb)
    }

    /// „Heute noch 25 Min.", „Heute ohne Grenze" oder der Satz des
    /// Servers, wenn für heute Schluss ist — wie im Browser.
    public var hauptzeile: String {
        if erlaubt != true {
            if let meldung, !meldung.isEmpty { return meldung }
            return String(localized: "Für heute ist Schluss.", bundle: .bobcineKit, locale: .bobcine)
        }
        if let rest = restMinuten {
            return String(localized: "Heute noch \(rest) Min.", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "Heute ohne Grenze", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „35 von 60 Min. gebraucht · heute 16:00 bis 19:00" — leer, wenn es
    /// weder eine Grenze noch ein Fenster gibt.
    public var nebenzeile: String {
        var teile: [String] = []
        if let budget = budgetMinuten, budget > 0 {
            let genutzt = genutztMinuten ?? 0
            teile.append(String(localized: "\(genutzt) von \(budget) Min. gebraucht", bundle: .bobcineKit, locale: .bobcine))
        }
        let fensterAnfang: String = von ?? ""
        let fensterEnde: String = bis ?? ""
        if !fensterAnfang.isEmpty, !fensterEnde.isEmpty {
            teile.append(String(localized: "heute \(fensterAnfang) bis \(fensterEnde)", bundle: .bobcineKit, locale: .bobcine))
        }
        return teile.joined(separator: " · ")
    }
}

// MARK: - Listen

/// Wer eine Liste angelegt hat. Mehr als Name und Bild gibt es nicht —
/// eine Liste erzählt nichts darüber, was diese Person schaut.
public struct ListenPerson: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let avatar: String

    public var initial: String { String(name.prefix(1)).uppercased() }
}

/// Eine eigene Liste. Sie gehört der Person, die sie angelegt hat; ob der
/// Haushalt sie sieht (`geteilt`) und ob andere mitschreiben dürfen
/// (`gemeinsam`), entscheidet allein sie.
///
/// `enthaelt` steht nur da, wenn nach einem Titel gefragt wurde und er
/// drin ist. `vorschau` kommt mit der Übersicht, `items` nur mit einer
/// einzelnen Liste.
public struct Liste: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let von: ListenPerson
    public let meine: Bool
    public let geteilt: Bool
    public let gemeinsam: Bool
    public let darfAendern: Bool
    public let anzahl: Int
    public let erstelltAm: Date
    public let enthaelt: Bool?
    public let vorschau: [Item]?
    public let items: [Item]?

    public var hasItem: Bool { enthaelt == true }

    /// „5 Titel" — Filme und Serien gemischt, darum nicht „Filme".
    public var anzahlText: String { String(localized: "\(anzahl) Titel", bundle: .bobcineKit, locale: .bobcine) }
}

// MARK: - Wiedergabe

public struct PlaybackPlan: Codable, Sendable {
    public let direct: Bool
    public let reason: String?
    public let videoCodec: String
    public let audioCodec: String
    public let height: Int
    public let bitrate: Int
}

public struct PlanResponse: Codable, Sendable {
    public let plan: PlaybackPlan
    public let file: MediaFile
}

public struct SeekPoint: Codable, Sendable {
    public let requested: Double
    public let start: Double
    public let mode: String
}

// MARK: - Wünsche

public struct Wish: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let by: String
    public let avatar: String
    public let title: String
    public let year: Int?
    public let state: String         // open | working | done | declined
    public let note: String?
    public let createdAt: Date
    public let mine: Bool
    /// Dieses Profil hat sich einem fremden Wunsch angeschlossen; von wem
    /// er ist, steht dann nicht da.
    public let dabei: Bool?
    /// Nur in der Antwort aufs Wünschen: den Wunsch gab es schon (eigen
    /// oder angeschlossen) — es ist kein neuer entstanden.
    public let vorhanden: Bool?
    /// Der Wunsch gilt dieser Staffel einer Serie („Stick – Staffel 2");
    /// fehlt das Feld, gilt er dem ganzen Titel.
    public let staffel: Int?
    /// Der Wunsch gilt dieser einen Folge der Staffel („… – S03E06");
    /// fehlt das Feld, gilt er der ganzen Staffel.
    public let folge: Int?
    /// Mit einem Vorschlag von TMDb gewünscht: „movie" oder „series" und
    /// die Kennung dort — danach fasst `Wunschgruppen` zusammen. Bei einem
    /// Wunsch nur mit dem Namen fehlen beide.
    public let art: String?
    public let tmdbId: String?
    /// Das Poster über Bobcine („/api/v1/wishes/poster/w92/…").
    public let poster: String?
    public let originaltitel: String?
    /// Der Titel, der den Wunsch erfüllt hat — nur, wenn dieses Profil ihn sieht.
    public let itemId: String?
    /// Wer sich angeschlossen hat — nur in der Liste der Verwaltung.
    public let auch: [String]?

    private enum CodingKeys: String, CodingKey {
        case id, by, avatar, title, year, state, note, createdAt, mine, dabei, vorhanden
        case staffel, folge, art, tmdbId, poster, originaltitel, itemId, auch
    }

    /// Eigens geschrieben: Nur Kennung und Titel müssen da sein. Ein Feld,
    /// das fehlt oder anders kommt als erwartet, soll nicht die ganze Liste
    /// der Wünsche unlesbar machen.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        func text(_ k: CodingKeys) -> String? {
            guard let t = (try? c.decodeIfPresent(String.self, forKey: k)) ?? nil, !t.isEmpty else { return nil }
            return t
        }
        func zahl(_ k: CodingKeys) -> Int? {
            guard let n = (try? c.decodeIfPresent(Int.self, forKey: k)) ?? nil, n > 0 else { return nil }
            return n
        }
        func ja(_ k: CodingKeys) -> Bool? { (try? c.decodeIfPresent(Bool.self, forKey: k)) ?? nil }
        id = try c.decode(String.self, forKey: .id)
        title = try c.decode(String.self, forKey: .title)
        by = text(.by) ?? ""
        avatar = text(.avatar) ?? "av-a"
        year = zahl(.year)
        state = text(.state) ?? "open"
        note = text(.note)
        createdAt = (try? c.decode(Date.self, forKey: .createdAt)) ?? .distantPast
        mine = ja(.mine) ?? false
        dabei = ja(.dabei)
        vorhanden = ja(.vorhanden)
        staffel = zahl(.staffel)
        folge = zahl(.folge)
        art = text(.art)
        tmdbId = text(.tmdbId) ?? zahl(.tmdbId).map { String($0) }
        poster = text(.poster)
        originaltitel = text(.originaltitel)
        itemId = text(.itemId)
        auch = (try? c.decodeIfPresent([String].self, forKey: .auch)) ?? nil
    }

    /// „Stick – Staffel 2" bei einem Wunsch für eine Staffel, „9-1-1: Lone
    /// Star – S3 F6" bei einem für eine Folge, sonst der Titel.
    public var name: String {
        guard let staffel, staffel > 0 else { return title }
        if let folge, folge > 0 { return title + " – " + StaffelLuecken.folgenName(staffel: staffel, folge: folge) }
        return String(localized: "\(title) – Staffel \(staffel)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// In der Liste zu einem Titel, wo der Titel schon darüber steht:
    /// „S1 F4", „Staffel 2" — oder „Ganzer Titel".
    public var kurzname: String {
        guard let staffel, staffel > 0 else {
            return String(localized: "Ganzer Titel", bundle: .bobcineKit, locale: .bobcine)
        }
        if let folge, folge > 0 { return StaffelLuecken.folgenName(staffel: staffel, folge: folge) }
        return String(localized: "Staffel \(staffel)", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Was nach dem Wünschen gemeldet wird — wie im Browser (app.js,
    /// wunschVerhalten.gewuenscht): angeschlossen, schon eigen oder neu.
    public var rueckmeldung: String {
        if dabei == true {
            return String(localized: "Schon gewünscht – du bist jetzt mit dabei", bundle: .bobcineKit, locale: .bobcine)
        }
        if vorhanden == true {
            return String(localized: "Das hast du dir schon gewünscht", bundle: .bobcineKit, locale: .bobcine)
        }
        return String(localized: "Wunsch an den Besitzer geschickt", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Was sich mit dem Wunsch tun lässt: den eigenen offenen löschen,
    /// einen angeschlossenen verlassen — beides `DELETE /wishes/{id}`.
    public var wegArt: WunschWeg? {
        if dabei == true { return .austreten }
        if mine && state == "open" { return .loeschen }
        return nil
    }

    public var stateLabel: String {
        switch state {
        case "open": String(localized: "offen", bundle: .bobcineKit, locale: .bobcine)
        case "working": String(localized: "in Arbeit", bundle: .bobcineKit, locale: .bobcine)
        case "done": String(localized: "erfüllt", bundle: .bobcineKit, locale: .bobcine)
        case "declined": String(localized: "abgelehnt", bundle: .bobcineKit, locale: .bobcine)
        default: state
        }
    }
}

/// Löschen (eigener offener Wunsch) oder austreten (angeschlossen).
public enum WunschWeg: Sendable, Hashable {
    case loeschen
    case austreten
}

// MARK: - Verwaltungssperre

/// Wie es um die eigene Verwaltungssperre steht (GET /admin/lock).
public struct Verwaltungssperre: Codable, Hashable, Sendable {
    public let sperre: String        // none | pin | password | totp
    public let entsperrt: Bool
    /// Der Server lässt am Handy die kleine Verwaltung zu (ab v0.1.71);
    /// fehlt das Feld, ist er älter.
    public let kleineVerwaltung: Bool?
    /// Womit das eigene Profil geschützt ist: none | pin | password. Am
    /// Handy braucht die Verwaltung immer einen Code — ohne eigene Sperre
    /// den des Profils.
    public let profilSperre: String?

    public var aktiv: Bool { sperre != "none" && !sperre.isEmpty }

    /// „PIN", „Passwort", „Authenticator-App", „keine" — für Listen und
    /// Dialoge an einer Stelle, damit es überall gleich heisst.
    public static func name(_ sperre: String) -> String {
        switch sperre {
        case "pin": String(localized: "PIN", bundle: .bobcineKit, locale: .bobcine)
        case "password": String(localized: "Passwort", bundle: .bobcineKit, locale: .bobcine)
        case "totp": String(localized: "Authenticator-App", bundle: .bobcineKit, locale: .bobcine)
        default: String(localized: "keine", bundle: .bobcineKit, locale: .bobcine)
        }
    }
}

/// Die Antwort auf das Entsperren (POST /admin/unlock) und auf das Setzen
/// der Sperre (PUT /admin/lock): ein Token, das die nächsten Verwaltungs-
/// Anfragen als Kopfzeile `X-Lumen-Admin` mitnehmen. Es lebt nur im
/// Speicher — nach dem Beenden der App ist die Verwaltung wieder zu.
public struct Entsperrung: Codable, Hashable, Sendable {
    public let token: String
    /// Wie lange das Token ohne Verwaltung gilt — nur beim Entsperren.
    public let gueltigMin: Int?
    /// Die eben gesetzte Sperre — nur beim Setzen.
    public let sperre: String?
}

/// Der Anlauf zu einer Authenticator-App (POST /admin/lock/totp): das
/// Geheimnis als QR-Code und zum Abtippen. Gespeichert wird es erst, wenn
/// ein Code daraus stimmt.
public struct TOTPEinrichtung: Codable, Hashable, Sendable {
    public let geheimnis: String
    /// `data:image/png;base64,…` — ein fertiges Bild.
    public let qr: String
    /// Welche Apps gehen.
    public let app: String

    /// Das PNG aus der Daten-Adresse, zum Anzeigen.
    public var qrPNG: Data? {
        guard let komma = qr.firstIndex(of: ",") else { return nil }
        return Data(base64Encoded: String(qr[qr.index(after: komma)...]))
    }
}

// MARK: - Verwaltung (Besitzer und Mitverwalter)

public struct Library: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let kind: String
    public let path: String
    public let language: String
    public let scannedAt: Date?
    public let count: Int
    /// Läuft gerade ein Durchlauf — und wie weit ist er.
    public let scanning: Bool?
    public let stand: ScanFortschritt?
    /// Liegt der Ordner noch da? Eine Platte, die nicht eingehängt ist,
    /// sieht sonst aus wie eine leere Bibliothek.
    public let erreichbar: Bool?
    public let problem: String?
    /// Alle wie viele Minuten Bobcine von selbst nachsieht; 0 = nur auf
    /// Knopfdruck. Steht `scanAt`, gilt stattdessen täglich diese Uhrzeit.
    public let intervalMin: Int?
    /// „HH:MM" — täglich zu dieser Zeit nachsehen. Leer heisst: nach Takt.
    public let scanAt: String?
    /// Was der letzte Durchlauf ergab.
    public let lastResult: ScanErgebnis?
    /// Werden gerade Beschreibungen und Bilder geholt — und wie weit.
    public let metadaten: MetadatenStand?
    /// Angenommen, wartet aber, bis eine andere Arbeit fertig ist.
    public let wartet: Bool?

    /// Läuft hier gerade irgendetwas — Durchlauf, Warten oder Metadaten?
    /// Dann fragt die Verwaltung im Takt nach.
    public var beschaeftigt: Bool {
        stand?.laeuft == true || wartet == true || metadaten?.laeuft == true
    }

    /// Die Wahl im Menü „Von selbst nachsehen": die Minuten als Text, oder
    /// „zeit" für täglich zu einer festen Uhrzeit — wie im Browser.
    public var taktWahl: String {
        if let scanAt, !scanAt.isEmpty { return "zeit" }
        return String(intervalMin ?? 0)
    }
}

/// Was ein Durchlauf hinterlassen hat (store.ScanErgebnis).
public struct ScanErgebnis: Codable, Hashable, Sendable {
    public let at: Date
    public let added: Int
    public let updated: Int
    public let missing: Int
    public let unmatched: Int
    public let tookMs: Int64
    /// Von selbst, nicht auf Knopfdruck.
    public let auto: Bool

    /// „von selbst: 3 neu, 1 fehlt" oder „auf Knopfdruck: nichts Neues" —
    /// derselbe Satz wie im Browser.
    public var text: String {
        var teile: [String] = []
        if added > 0 { teile.append(String(localized: "\(added) neu", bundle: .bobcineKit, locale: .bobcine)) }
        if updated > 0 { teile.append(String(localized: "\(updated) geändert", bundle: .bobcineKit, locale: .bobcine)) }
        if missing > 0 {
            teile.append(missing == 1 ? String(localized: "1 fehlt", bundle: .bobcineKit, locale: .bobcine)
                : String(localized: "\(missing) fehlen", bundle: .bobcineKit, locale: .bobcine))
        }
        if unmatched > 0 { teile.append(String(localized: "\(unmatched) nicht erkannt", bundle: .bobcineKit, locale: .bobcine)) }
        let was = teile.isEmpty ? String(localized: "nichts Neues", bundle: .bobcineKit, locale: .bobcine) : teile.joined(separator: ", ")
        return auto ? String(localized: "von selbst: \(was)", bundle: .bobcineKit, locale: .bobcine) : String(localized: "auf Knopfdruck: \(was)", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// Wie weit das Holen der Metadaten ist (meta.Stand).
public struct MetadatenStand: Codable, Hashable, Sendable {
    public let laeuft: Bool
    public let library: String?
    public let gesamt: Int
    public let fertig: Int
    public let titel: String?

    public var anteil: Double {
        guard gesamt > 0 else { return 0 }
        return min(1, Double(fertig) / Double(gesamt))
    }
}

/// Die Antwort auf POST /admin/metadata/reload: wie viele Titel neu
/// geholt werden. Das Holen selbst läuft im Hintergrund weiter.
public struct MetadatenAuftrag: Codable, Sendable {
    public let status: String
    public let titel: Int
}

/// Ein Eintrag bei der Metadaten-Quelle, den man einem Titel zuweisen
/// kann (GET /admin/items/{id}/metadata/search). `poster` ist eine
/// Adresse bei der Quelle, nicht beim eigenen Server.
public struct TitelTreffer: Codable, Identifiable, Hashable, Sendable {
    public let sourceId: String
    public let title: String
    public let original: String?
    public let year: Int?
    public let overview: String?
    public let poster: String?

    public var id: String { sourceId }
}

/// Wie weit das Einlesen einer Bibliothek ist.
///
/// `gesamt` steht nach einem kurzen Vorlauf fest; `gefunden` wächst
/// mit. Nur mit `gesamt` lässt sich ein Anteil angeben.
public struct ScanFortschritt: Codable, Hashable, Sendable {
    public let laeuft: Bool
    public let gesamt: Int
    public let gefunden: Int
    public let fertig: Int
    public let datei: String
    public let seitMs: Int64

    public var anteil: Double? {
        guard gesamt > 0 else { return nil }
        return min(1, Double(fertig) / Double(gesamt))
    }
}

/// Was der Besitzer über eine laufende Wiedergabe sieht.
///
/// Nur die Last — kein Titel, keine Person, kein Gerät, kein Ort, keine
/// Startzeit. Der Server gibt nicht mehr heraus; diese Struktur hat deshalb
/// auch keine Felder dafür, und der Test im Server lässt genau diese zu.
/// Nur noch direkt oder umgewandelt: Gründe, Qualität und Bitrate machten
/// eine Wiedergabe mit den Grenzen je Konto einer Person zuordenbar. Die
/// Kennung gilt nur für die eine Abfrage (der Server vergibt bei jeder
/// Liste neue).
public struct LiveSession: Codable, Identifiable, Hashable, Sendable {
    /// Zufallskennung, nur für „Beenden". Der Server lässt sie künftig weg —
    /// dann gibt es den Knopf nicht, und die Zeile bekommt für die Liste
    /// eine eigene Kennung (`id`), die nie zum Server geht.
    private let rohKennung: String?
    public let mode: String          // direct | transcode
    public let id: String

    public var kennung: String? { rohKennung }

    private enum CodingKeys: String, CodingKey {
        case rohKennung = "id", mode
    }

    public init(kennung: String?, mode: String) {
        self.rohKennung = kennung
        self.mode = mode
        self.id = kennung ?? UUID().uuidString
    }

    /// Jedes Feld darf fehlen: die anonyme Liste wird serverseitig kleiner,
    /// und eine schmalere Antwort soll die Ansicht nicht leer lassen.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.init(
            kennung: try c.decodeIfPresent(String.self, forKey: .rohKennung),
            mode: try c.decodeIfPresent(String.self, forKey: .mode) ?? "")
    }

    /// Nur was der Server geschickt hat — die Kennung für die Liste nicht.
    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encodeIfPresent(rohKennung, forKey: .rohKennung)
        try c.encode(mode, forKey: .mode)
    }
}

/// Eine eigene laufende Wiedergabe — unter „Ich → Geräte", damit man einen
/// vergessenen Fernseher selbst beenden kann. Nur das eigene Profil sieht sie.
public struct EigeneWiedergabe: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let deviceName: String
    public let deviceKind: String
    public let mode: String
    public let detail: String
}

extension EigeneWiedergabe {
    /// „direkt" oder „wird umgewandelt" — wie in der Verwaltung.
    public var artText: String {
        mode == "direct" ? String(localized: "direkt", bundle: .bobcineKit, locale: .bobcine) : String(localized: "wird umgewandelt", bundle: .bobcineKit, locale: .bobcine)
    }

    /// „wird umgewandelt · 4K HEVC → 1080p H.264" — die technische Last,
    /// nie der Titel.
    public var zeile: String {
        [artText, detail].filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

public struct ServerLoad: Codable, Sendable {
    public let total: Int
    public let transcodes: Int
    /// Grob, wie sehr der Server rechnet: gering, mittel, hoch.
    public let last: String?
}

public struct Sessions: Codable, Sendable {
    public let sessions: [LiveSession]
    public let load: ServerLoad?
    public let note: String?

    private enum CodingKeys: String, CodingKey { case sessions, load, note }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        sessions = try c.decodeIfPresent([LiveSession].self, forKey: .sessions) ?? []
        load = try? c.decodeIfPresent(ServerLoad.self, forKey: .load)
        note = try c.decodeIfPresent(String.self, forKey: .note)
    }
}

public struct LogLine: Codable, Identifiable, Sendable {
    public let at: Date
    public let level: String
    public let area: String
    public let message: String

    public var id: String { "\(at.timeIntervalSince1970)-\(message)" }
}

// MARK: - Verwaltung: Aufräumen, Konten, Einladungen
//
// Nur auf dem Mac gezeigt — die Verwaltung gehört an den Schreibtisch.
// Auch hier steht nichts darüber, wer was schaut: ein Konto nennt seine
// Rechte und wie viele Geräte es hat, mehr nicht.

/// Ein Titel mit mehreren Dateien — mehrere Fassungen desselben Films.
public struct Duplikat: Codable, Identifiable, Hashable, Sendable {
    public let itemId: String
    public let title: String
    public let year: Int?
    public let files: [MediaFile]
    /// Was der Server darin sieht (store.Duplicate.Art): „teile" (a/b/c —
    /// zusammenführen), „verschieden" (Dateien verschiedener Filme an
    /// einem Eintrag — abtrennen), „identisch" (dieselbe Datei mehrfach —
    /// eine kann weg) oder „fassungen" (kein Aufräumfall). Ein älterer
    /// Server schickt nichts.
    public let art: String?
    /// Die Dateien, zu denen es im selben Eintrag eine gleiche Zwillingsdatei gibt.
    public let identisch: [String]?

    public var id: String { itemId }

    /// Dieselbe Datei mehrfach oder verschiedene Filme an einem Eintrag —
    /// die Fälle unter „Doppelt oder falsch zugeordnet", wie im Browser.
    public var doppeltOderFalsch: Bool { files.count > 1 && (art == "verschieden" || art == "identisch") }

    /// Hat diese Datei eine gleiche Zwillingsdatei im selben Eintrag?
    public func istDoppelt(_ f: MediaFile) -> Bool { (identisch ?? []).contains(f.id) }

    /// Die Dateien nach ihrer Teilnummer.
    public var dateienGeordnet: [MediaFile] {
        files.sorted { $0.partNo < $1.partNo }
    }

    /// Sind das Teile eines Films (Teil 1, 2, 3 … ohne Lücke) statt
    /// Fassungen? Dann gibt es nichts zu wählen und nichts abzutrennen,
    /// nur zusammenzuführen. Der Server prüft dasselbe noch einmal, bevor
    /// er etwas anfasst (fassungen.go: adminTeileZusammenfuehren).
    public var sindTeile: Bool {
        // Sagt der Server, was es ist, gilt das.
        if let art { return art == "teile" && files.count > 1 }
        let geordnet = dateienGeordnet
        guard geordnet.count > 1 else { return false }
        return geordnet.enumerated().allSatisfy { $0.element.partNo == $0.offset + 1 }
    }
}

/// Die Antwort auf einen Auftrag, der im Hintergrund weiterläuft (202) —
/// etwa das Zusammenführen von Teilen. `status` ist für Menschen geschrieben.
public struct Auftrag: Codable, Sendable {
    public let status: String
}

/// Die Antwort auf GET /admin/cleanup. Go schickt leere Listen als `null`.
public struct Aufraeumen: Codable, Sendable {
    public let duplicates: [Duplikat]?
    public let missing: [MediaFile]?
    public let unmatched: [Item]?
    public let pending: Int?
    /// Was der letzte Durchlauf je Bibliothek mit Absicht ausgelassen hat —
    /// darunter ISO-Dateien und DVD-/Blu-ray-Ordner (für „In MKV umwandeln").
    public let ausgelassen: [AuslassBibliothek]?
    /// ISO-Dateien, deren Hauptfilm schon als MKV daneben liegt.
    public let umgewandelt: [String]?

    /// ISO-Dateien und DVD-/Blu-ray-Ordner, die sich in MKV umwandeln
    /// lassen — wie im Browser (app.js: scheibeZeile).
    public var scheiben: [String] {
        var out: [String] = []
        for b in ausgelassen ?? [] {
            for a in b.liste where a.grund == "scheibe" || a.grund == "endung" {
                for pfad in a.pfade ?? [] where a.grund == "scheibe" || pfad.lowercased().hasSuffix(".iso") {
                    if !out.contains(pfad) { out.append(pfad) }
                }
            }
        }
        return out
    }
}

/// Die Auslassungen einer Bibliothek (GET /admin/cleanup, „ausgelassen").
public struct AuslassBibliothek: Codable, Hashable, Sendable {
    public let libraryId: String
    public let name: String
    public let liste: [Auslassung]
}

/// Was ausgelassen wurde und warum: „endung" (etwa .iso), „scheibe"
/// (DVD-/Blu-ray-Ordner), „defekt" …
public struct Auslassung: Codable, Hashable, Sendable {
    public let grund: String
    public let anzahl: Int
    public let pfade: [String]?
}

/// „In MKV umwandeln" für eine ISO-Datei oder einen Scheibenordner
/// (GET /admin/cleanup/umwandeln): ein Auftrag zur Zeit.
public struct ScheibenStand: Codable, Hashable, Sendable {
    public let laeuft: Bool
    public let pfad: String?
    public let ziel: String?
    /// vorbereiten, auspacken, umwandeln
    public let schritt: String?
    public let anteil: Double
    public let restSek: Int?
    /// fertig, fehler, abgebrochen
    public let ergebnis: String?
    public let fehler: String?
}

/// Ältere Dateiformate (GET /admin/cleanup/mkv): Zählung je Format,
/// die Dateien (höchstens 2000) und der Stand der Warteschlange.
public struct MkvListe: Codable, Sendable {
    public let formate: [MkvFormat]?
    public let dateien: [MkvDatei]?
    public let gesamt: Int
    public let ffmpeg: Bool
    public let stand: MkvStand?
}

public struct MkvFormat: Codable, Hashable, Sendable {
    /// „.avi"
    public let endung: String
    public let anzahl: Int
    public let bytes: Int64
    /// Gehört zu „Alle umwandeln" (MP4/M4V nicht — die laufen direkt).
    public let inAllen: Bool

    /// „AVI"
    public var name: String { endung.trimmingCharacters(in: CharacterSet(charactersIn: ".")).uppercased() }
}

public struct MkvDatei: Codable, Identifiable, Hashable, Sendable {
    public let fileId: String
    public let itemId: String
    public let pfad: String
    public let sizeBytes: Int64
    public let kind: String
    public let titel: String
    public let jahr: Int?
    public let serie: String?
    public let staffel: Int?
    public let folge: Int?
    public let endung: String
    public let inAllen: Bool

    public var id: String { fileId }

    /// „Serie · S01E02 – Titel" oder „Titel (1999)"
    public var anzeige: String {
        if kind == "episode" {
            let nr = String(format: "S%02dE%02d", staffel ?? 0, folge ?? 0)
            return [serie, "\(nr) – \(titel)"].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
        }
        if let jahr, jahr > 0 { return "\(titel) (\(jahr))" }
        return titel
    }

    /// „AVI"
    public var formatName: String { endung.trimmingCharacters(in: CharacterSet(charactersIn: ".")).uppercased() }
}

/// Die Warteschlange „In MKV umwandeln" (GET /admin/cleanup/mkv/stand).
public struct MkvStand: Codable, Hashable, Sendable {
    public let laeuft: Bool
    public let aktuell: MkvAuftrag?
    /// warten, pruefen, umpacken, kontrollieren, eintragen
    public let schritt: String?
    public let anteil: Double
    public let restSek: Int?
    public let wartend: [String]?
    public let fertig: Int
    public let gescheitert: Int
    public let ergebnisse: [MkvErgebnis]?

    public var offen: Int { (wartend ?? []).count + (aktuell == nil ? 0 : 1) }
}

public struct MkvAuftrag: Codable, Hashable, Sendable {
    public let fileId: String
    public let name: String
}

public struct MkvErgebnis: Codable, Hashable, Sendable {
    public let fileId: String
    /// fertig, fehler, abgebrochen
    public let ergebnis: String
    public let fehler: String?
}

/// Die Antwort auf POST /admin/cleanup/mkv.
public struct MkvEingereiht: Codable, Sendable {
    public let anzahl: Int?
    public let status: String
}

/// Ein Ordner auf dem Server (GET /admin/browse) — zum Anklicken beim
/// Anlegen einer Bibliothek, statt den Pfad blind zu tippen.
public struct OrdnerEintrag: Codable, Identifiable, Hashable, Sendable {
    public let name: String
    public let pfad: String
    public let leer: Bool
    public let filme: Int
    public let mehr: Bool?
    public let gesperrt: Bool?
    public let freigabe: Bool?

    public var id: String { pfad }
}

/// Eine Ebene im Ordnerwähler. Ohne `pfad` (leer): die Startpunkte.
public struct OrdnerListe: Codable, Sendable {
    public let pfad: String
    public let oben: String
    public let ordner: [OrdnerEintrag]?
    public let hier: Int?
    public let hierMehr: Bool?
    public let hinweis: String?
    public let imContainer: Bool?
}

/// Eine Filmreihe in der Liste der Verwaltung — auch die aufgelösten,
/// ohne ihre Filme.
public struct ReiheZeile: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let source: String
    public let hidden: Bool
    public let anzahl: Int
}

/// Ein Konto, wie die Verwaltung es sieht: wer, welche Rechte, wie viele
/// Geräte. Kein Verlauf, kein „zuletzt geschaut".
public struct KontoEintrag: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let avatar: String
    public let isOwner: Bool
    public let isKid: Bool
    public let isAdmin: Bool?
    public let groupId: String?
    public let groupName: String?
    public let limits: Limits
    public let libraries: [String]?
    public let devices: Int
    /// Über die Gruppe dieselben Rechte wie der Besitzer.
    public let vollzugriff: Bool?
    /// Nur bei Kinderprofilen: Regel und ungefähr heute verbrauchte Minuten.
    public let bildschirmzeit: BildschirmzeitVerwaltung?
    /// Ob das fragende Konto dieses ändern darf (Grenzen, PIN,
    /// Bildschirmzeit). Ein älterer Server schickt es nicht — dann ja.
    public let verwaltbar: Bool?

    /// „schauen", „verwalten" oder „voll" — wie der Server sie setzt.
    public var rolle: String {
        if vollzugriff == true { return "voll" }
        return isAdmin == true ? "verwalten" : "schauen"
    }
}

/// Eine frische Einladung: der Code, und bis wann er gilt.
public struct Einladung: Codable, Hashable, Sendable {
    public let code: String
    public let expiresAt: Date
    public let used: Bool
    /// Ein Link für jemanden ausserhalb, und die fertige Nachricht mit ihm
    /// darin. nil: kein Weg von aussen, oder ein Server vor 0.1.73.
    public let linkApp: String?
    public let nachricht: String?
}

/// Eine offene Einladung (GET /admin/invites) — ohne Code, nur das Ende
/// zum Wiedererkennen.
public struct OffeneEinladung: Codable, Identifiable, Hashable, Sendable {
    public let kennung: String
    /// Die letzten Zeichen des Codes.
    public let ende: String
    public let expiresAt: Date
    public let kinderprofil: Bool
    public let altersgrenze: Int?
    public let bibliotheken: Int
    /// Wer eingeladen hat (Besitzer und Vollzugriff sehen alle).
    public let von: String?

    public var id: String { kennung }
}

public struct Device: Codable, Hashable, Sendable {
    public let accountId: String
    public let name: String
    public let kind: String
    public let createdAt: Date
    public let lastSeen: Date
}

// MARK: - Sicherung und Übersicht der Verwaltung

/// Eine vorhandene Sicherung der Datenbank. Der Server nennt nur den Tag,
/// keine Uhrzeit — eine Uhrzeit sagte mehr darüber, wann jemand schaut,
/// als für das Wiederherstellen nötig ist.
public struct Sicherung: Codable, Identifiable, Hashable, Sendable {
    /// 1 ist die neueste, 2 die davor. Mehr gibt es nicht.
    public let nr: Int
    /// JJJJ-MM-TT, so wie der Server es schreibt.
    public let tag: String
    /// Ganze MB, abgerundet — eine kleine Datenbank ist dann 0.
    public let mb: Int64

    public var id: Int { nr }

    /// „Neueste" und „Davor" statt einer Nummer: wer wiederherstellt,
    /// denkt in „gestern" und „vorgestern", nicht in Generationen.
    public var name: String {
        switch nr {
        case 1: String(localized: "Neueste", bundle: .bobcineKit, locale: .bobcine)
        case 2: String(localized: "Davor", bundle: .bobcineKit, locale: .bobcine)
        default: String(localized: "Sicherung \(nr)", bundle: .bobcineKit, locale: .bobcine)
        }
    }

    /// Abgerundet auf ganze MB wäre eine frische Datenbank „0 MB" — das
    /// sähe aus, als wäre die Sicherung leer.
    public var groesse: String {
        mb < 1 ? String(localized: "unter 1 MB", bundle: .bobcineKit, locale: .bobcine) : Sprache.zahl(Int(mb)) + " MB"
    }

    public func tagText(heute: Date = .now) -> String { Self.tagText(tag, heute: heute) }

    /// „heute" oder TT.MM.JJJJ. Ein Tag, den wir nicht lesen können, bleibt
    /// so stehen, wie er kam — lieber roh als gar nicht.
    public static func tagText(_ tag: String, heute: Date = .now) -> String {
        let teile = tag.split(separator: "-")
        guard teile.count == 3 else { return tag }
        // Der Server rechnet den Tag in seiner Ortszeit; Mac und Server
        // stehen im selben Haushalt, also in derselben Zone.
        let formatierer = DateFormatter()
        formatierer.locale = Locale(identifier: "en_US_POSIX")
        formatierer.calendar = Calendar(identifier: .gregorian)
        formatierer.timeZone = .current
        formatierer.dateFormat = "yyyy-MM-dd"
        if formatierer.string(from: heute) == tag { return String(localized: "heute", bundle: .bobcineKit, locale: .bobcine) }
        if let j = Int(teile[0]), let m = Int(teile[1]), let d = Int(teile[2]) {
            return Sprache.datum(jahr: j, monat: m, tag: d, zweistellig: true)
        }
        return "\(teile[2]).\(teile[1]).\(teile[0])"
    }
}

/// Die Antwort auf GET und POST /admin/backups. Go schickt eine leere
/// Liste als `null`, darum ist sie optional.
public struct Sicherungen: Codable, Sendable {
    public let sicherungen: [Sicherung]?
    /// Der Tag der letzten Sicherung, leer, wenn es noch keine gab.
    public let zuletzt: String?
    /// Leer, wenn die letzte Sicherung geklappt hat.
    public let fehler: String?
    public let generationen: Int?
    public let hinweis: String?

    public var liste: [Sicherung] { (sicherungen ?? []).sorted { $0.nr < $1.nr } }
}

/// Die Antwort auf POST /admin/backups/{nr}/restore. Danach startet der
/// Server neu und ist ein paar Sekunden nicht erreichbar.
public struct Wiederherstellung: Codable, Sendable {
    public let status: String
}

/// Freier Platz auf dem Server, in ganzen MB: für die Datenbank und für
/// die Zwischendateien beim Umwandeln. Oft dieselbe Platte.
public struct FreierPlatz: Codable, Hashable, Sendable {
    public let datenMB: UInt64
    public let umwandlungMB: UInt64

    /// Unter 5 GB wird es eng: eine Umwandlung legt schnell ein paar
    /// GB Zwischendateien an, und eine volle Platte nimmt die Datenbank mit.
    public static let knappAbMB: UInt64 = 5120

    public var knapp: Bool { min(datenMB, umwandlungMB) < Self.knappAbMB }

    /// „12.4 GB" ab einem GB, darunter „830 MB" — in der Schreibweise der
    /// gewählten Sprache (Schweiz und Englisch mit Punkt, Deutschland und
    /// Österreich mit Komma).
    public static func text(_ mb: UInt64) -> String {
        guard mb >= 1024 else { return Sprache.zahl(Int(mb)) + " MB" }
        let gb = Double(mb) / 1024
        return gb.formatted(.number.precision(.fractionLength(1)).locale(.bobcine)) + " GB"
    }
}

/// Was die Mac-Verwaltung aus GET /admin/overview liest. Nur die Felder,
/// die sie zeigt — und alle optional, weil ein älterer Server sie noch
/// nicht schickt. Fehlt eins, fehlt die Zeile, nicht die ganze Seite.
public struct Uebersicht: Codable, Sendable {
    public let version: String?
    /// Wie lange der Server schon läuft.
    public let uptimeMs: Int64?
    /// Absichtlich grob: der Server friert die Zahl fünf Minuten ein und
    /// rundet ab (last_grob.go) — siehe `KleineVerwaltung.wiedergaben`.
    public let load: ServerLoad?
    public let platz: FreierPlatz?
    /// Tag der letzten Sicherung (JJJJ-MM-TT), leer, wenn es noch keine gab.
    public let sicherung: String?

    private enum CodingKeys: String, CodingKey { case version, uptimeMs, load, platz, sicherung }

    /// Eigens geschrieben: Die Übersicht ist Beiwerk — kommt ein Teil in
    /// anderer Gestalt (ältere Server), fehlt nur dieser.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        version = (try? c.decodeIfPresent(String.self, forKey: .version)) ?? nil
        uptimeMs = (try? c.decodeIfPresent(Int64.self, forKey: .uptimeMs)) ?? nil
        load = (try? c.decodeIfPresent(ServerLoad.self, forKey: .load)) ?? nil
        platz = (try? c.decodeIfPresent(FreierPlatz.self, forKey: .platz)) ?? nil
        sicherung = (try? c.decodeIfPresent(String.self, forKey: .sicherung)) ?? nil
    }
}

/// Die Warteschlange der vorbereiteten Downloads (GET /admin/downloads) —
/// nur Zahlen, keine Titel und keine Profile.
public struct DownloadWarteschlange: Codable, Sendable {
    public let wartenDringend: Int
    public let wartenHatZeit: Int
    public let laufend: Int
    public let fertig: Int
    public let belegtBytes: Int64
    public let grenzeBytes: Int64
    public let moeglich: Bool

    /// Was noch wartet oder gerade vorbereitet wird.
    public var offen: Int { wartenDringend &+ wartenHatZeit &+ laufend }
}

// MARK: - Updates (nur der Besitzer)

/// Was der Besitzer festlegt: täglich nachsehen, und ob Bobcine sich im
/// Zeitfenster von selbst aktualisiert. Uhrzeiten als „HH:MM".
public struct UpdateEinstellung: Codable, Hashable, Sendable {
    /// „aus" oder „taeglich".
    public let pruefen: String
    public let pruefZeit: String
    /// „aus" oder „fenster".
    public let auto: String
    public let fensterVon: String
    public let fensterBis: String
}

/// Eine Veröffentlichung auf GitHub.
public struct UpdateRelease: Codable, Hashable, Sendable {
    public let version: String
    public let tag: String
    /// Die Seite zum Lesen, was sich geändert hat.
    public let url: String
    public let published: Date?
    public let notizen: String?
}

/// Eine Zeile im Aktualisierungs-Protokoll.
public struct UpdateEintrag: Codable, Identifiable, Hashable, Sendable {
    public let at: Date
    public let von: String
    public let nach: String
    /// „ok", „fehler" oder „verschoben".
    public let ergebnis: String
    public let notiz: String?
    public let auto: Bool

    public var id: String { "\(at.timeIntervalSince1970)-\(nach)-\(ergebnis)" }

    /// Wie das Kästchen im Browser: eingesetzt, fehlgeschlagen, verschoben.
    public var ergebnisText: String {
        switch ergebnis {
        case "ok": String(localized: "eingesetzt", bundle: .bobcineKit, locale: .bobcine)
        case "fehler": String(localized: "fehlgeschlagen", bundle: .bobcineKit, locale: .bobcine)
        default: String(localized: "verschoben", bundle: .bobcineKit, locale: .bobcine)
        }
    }
}

/// Die Antwort auf GET /admin/update — im Server eine map. Was nur
/// manchmal dabei ist, ist optional.
public struct UpdateStand: Codable, Sendable {
    public let installiert: String
    /// Läuft Bobcine in einem Container? Dann tauscht man das Abbild von
    /// aussen, und `anleitung` sagt wie.
    public let container: Bool
    /// Läuft Bobcine als Paket (Synology), steht hier dessen Art — dann
    /// kommt die neue Fassung über das Paket-Zentrum.
    public let paket: String?
    public let einstellung: UpdateEinstellung
    public let protokoll: [UpdateEintrag]?
    /// Gerade wird eine neue Fassung eingesetzt.
    public let laeuft: Bool
    /// Nur die Zahl der laufenden Wiedergaben — keine Namen.
    public let wiedergaben: Int
    public let tokenGesetzt: Bool
    /// „umgebung" (BOBCINE_GITHUB_TOKEN), „verwaltung" oder leer.
    public let tokenQuelle: String
    public let tokenUngueltig: Bool
    public let releaseSeite: String
    public let geprueft: Date?
    public let fehler: String?
    public let neueste: UpdateRelease?
    public let neuer: Bool?
    public let verschoben: Date?
    public let anleitung: String?
    /// Updates per Knopfdruck im Container: der Aktualisierer ist
    /// eingerichtet (nur ob — Adresse und Token bleiben auf dem Server).
    public let aktualisierer: Bool?
    /// Halb eingerichtet: Adresse oder Token fehlt.
    public let aktualisiererHalb: Bool?
    /// Der letzte Auftrag an den Aktualisierer.
    public let aktualisiererStand: AktualisiererStand?
    /// Der Container läuft noch unter einem Abbild von früher (bobine,
    /// lumen-media) — und unter welchem (fehlt bei älteren Servern).
    public let altesAbbild: Bool?
    public let altesAbbildName: String?
    public let neuesAbbild: String?

    /// Im Container mit Aktualisierer: der Knopf „Jetzt aktualisieren".
    public var perAktualisierer: Bool { container && aktualisierer == true }

    /// Hat der Aktualisierer zuletzt einen Fehler gemeldet?
    public var aktualisiererFehler: String? {
        guard !laeuft, let c = aktualisiererStand?.code, !c.isEmpty, c != "ok" else { return nil }
        return c
    }

    public var gibtNeueres: Bool { neuer == true && neueste != nil }

    /// Die Zeile in der Übersicht, wie `updateKurz` im Browser.
    public var kurz: String {
        if gibtNeueres, let n = neueste { return String(localized: "\(n.version) verfügbar", bundle: .bobcineKit, locale: .bobcine) }
        if fehler != nil { return String(localized: "Prüfen klappte nicht", bundle: .bobcineKit, locale: .bobcine) }
        return String(localized: "\(installiert) · aktuell", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// Die Antwort auf POST /admin/update/run.
public struct UpdateLauf: Codable, Sendable {
    public let status: String
    public let nach: String
}

// MARK: - Gruppen (nur der Besitzer)

/// Eine Gruppe bündelt Bibliotheken und Grenzen; wer darin ist, bekommt
/// sie statt der eigenen Einträge. Mit `verwaltung` dürfen ihre Mitglieder
/// mitverwalten — sehen aber wie der Besitzer nicht, wer was schaut.
public struct Gruppe: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let verwaltung: Bool
    /// Verwaltung mit allen Rechten des Besitzers.
    public let vollzugriff: Bool?
    public let libraries: [String]?
    public let limits: Limits
    public let mitglieder: Int

    public var bibliotheken: [String] { libraries ?? [] }

    /// „2 Personen · 3 Bibliotheken · höchstens 2 gleichzeitig"
    public var zeile: String {
        let n = bibliotheken.count
        return (mitglieder == 1 ? String(localized: "1 Person", bundle: .bobcineKit, locale: .bobcine)
                : String(localized: "\(mitglieder) Personen", bundle: .bobcineKit, locale: .bobcine)) + " · "
            + (n == 1 ? String(localized: "1 Bibliothek", bundle: .bobcineKit, locale: .bobcine)
                : String(localized: "\(n) Bibliotheken", bundle: .bobcineKit, locale: .bobcine))
            + " · " + String(localized: "höchstens \(limits.maxStreams) gleichzeitig", bundle: .bobcineKit, locale: .bobcine)
    }
}

// MARK: - Bewertungen abgleichen

/// Eine Verbindung zu TMDb oder Trakt, wie das eigene Profil sie sieht
/// (GET /me/abgleich, api/abgleich.go). Tokens bleiben im Server — hierher
/// kommt nur, ob verbunden, mit welchem Namen und in welchem Modus.
public struct AbgleichDienst: Codable, Hashable, Sendable, Identifiable {
    public let dienst: String
    public let name: String
    public let verfuegbar: Bool
    /// Warum nicht verfügbar: „fehlt_schluessel" (TMDb) oder „fehlt_app" (Trakt).
    public let grund: String?
    public let verbunden: Bool
    public let konto: String?
    /// „beides", „senden" oder „holen".
    public let modus: String?
    /// Tag des letzten Holens, „2026-12-14".
    public let geholtAm: String?
    /// „abgemeldet" oder ein anderer Fehler beim letzten Abgleich.
    public let fehler: String?
    public let ausstehend: Int?
    public let laeuft: Bool?

    public var id: String { dienst }

    public init(dienst: String, name: String, verfuegbar: Bool, grund: String? = nil, verbunden: Bool,
                konto: String? = nil, modus: String? = nil, geholtAm: String? = nil, fehler: String? = nil,
                ausstehend: Int? = nil, laeuft: Bool? = nil) {
        self.dienst = dienst
        self.name = name
        self.verfuegbar = verfuegbar
        self.grund = grund
        self.verbunden = verbunden
        self.konto = konto
        self.modus = modus
        self.geholtAm = geholtAm
        self.fehler = fehler
        self.ausstehend = ausstehend
        self.laeuft = laeuft
    }
}

/// Die Antwort auf GET /me/abgleich: beide Dienste, und ob ein Kinderprofil fragt.
public struct AbgleichStand: Codable, Sendable {
    public let dienste: [AbgleichDienst]
    public let kind: Bool?

    public func dienst(_ name: String) -> AbgleichDienst? { dienste.first { $0.dienst == name } }
}

/// Der Beginn der Anmeldung (POST /me/abgleich/{dienst}/verbinden). TMDb:
/// nur `adresse` (dort bestätigen). Trakt: `code` auf `adresse` eingeben,
/// derweil alle `abstand` Sekunden nachfragen, höchstens `ablauf` Sekunden.
public struct AbgleichAnmeldung: Codable, Sendable {
    public let adresse: String?
    public let code: String?
    public let abstand: Int?
    public let ablauf: Int?

    public init(adresse: String? = nil, code: String? = nil, abstand: Int? = nil, ablauf: Int? = nil) {
        self.adresse = adresse
        self.code = code
        self.abstand = abstand
        self.ablauf = ablauf
    }
}

/// Die Antwort auf „pruefen": verbunden, oder noch warten.
public struct AbgleichPruefung: Codable, Sendable {
    public let verbunden: Bool?
    public let warten: Bool?
}

/// Was der Import des IMDb-Exports getan hat (POST /me/abgleich/imdb).
public struct ImdbErgebnis: Codable, Hashable, Sendable {
    public let zeilen: Int
    public let uebernommen: Int
    public let schonBewertet: Int
    public let nichtDa: Int
    public let alsWunsch: Int
    public let ungueltig: Int

    public init(zeilen: Int, uebernommen: Int, schonBewertet: Int, nichtDa: Int, alsWunsch: Int, ungueltig: Int) {
        self.zeilen = zeilen
        self.uebernommen = uebernommen
        self.schonBewertet = schonBewertet
        self.nichtDa = nichtDa
        self.alsWunsch = alsWunsch
        self.ungueltig = ungueltig
    }
}
