// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

// Wege, die der Browser schon länger kennt und die Apple-Apps mit dieser
// Runde dazubekommen:
//
//   - Untertitel von OpenSubtitles suchen und holen — für alle Profile
//     ausser Kinderprofilen (api/untertitel_suche.go);
//   - in der Verwaltung am Mac: Umwandeln und Hardware, Bildschirmzeit der
//     Kinderprofile, Metadaten von Hand, eigene Sammlungen, die
//     OpenSubtitles-Einstellungen und das Update per Aktualisierer im
//     Container.
//
// Wie in Schnittstellen.swift: kennt ein älterer Server einen Weg nicht
// (404, `BobcineError.fehltAufServer`), blendet die App die Funktion aus.

extension APIClient {

    // MARK: - Untertitel suchen und holen

    /// Ob OpenSubtitles eingerichtet ist und dieses Profil holen darf
    /// (Kinderprofile nicht), dazu die vorgewählten Sprachen.
    public func untertitelVerfuegbar() async throws -> UntertitelVerfuegbarkeit {
        try await get("/untertitel/verfuegbar")
    }

    /// Bei OpenSubtitles suchen. `datei` ist die Fassung (leer: die erste),
    /// `name` ein eigener Suchbegriff (leer: über Datei und Titel). Die
    /// Sprachen merkt sich der Server im Profil fürs nächste Mal.
    public func untertitelSuchen(itemId: String, sprachen: [String],
                                 datei: String?, name: String?) async throws -> UntertitelSuche {
        var q: [String: String] = ["sprachen": sprachen.joined(separator: ",")]
        if let datei, !datei.isEmpty { q["datei"] = datei }
        let begriff = (name ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if !begriff.isEmpty { q["name"] = begriff }
        return try await get("/items/\(itemId)/untertitel/suche", q)
    }

    /// Einen Treffer holen. Er liegt danach auf dem Server und ist sofort
    /// eine Spur der Datei; die Antwort bringt die neue Spurenliste.
    public func untertitelHolen(itemId: String, datei: String,
                                treffer: UntertitelTreffer) async throws -> UntertitelGeholt {
        struct Body: Encodable {
            let datei: String, dateiId: Int, sprache: String
            let hoergeschaedigt: Bool, erzwungen: Bool
        }
        return try await send("POST", "/items/\(itemId)/untertitel", body: Body(
            datei: datei, dateiId: treffer.dateiId, sprache: treffer.sprache,
            hoergeschaedigt: treffer.hoergeschaedigt == true, erzwungen: treffer.erzwungen == true))
    }

    // MARK: - Verwaltung: OpenSubtitles

    /// Die Einstellungen — ohne Schlüssel und Passwort, Mitverwalter auch
    /// ohne den Benutzernamen.
    public func adminUntertitel() async throws -> UntertitelEinstellungen {
        try await get("/admin/untertitel")
    }

    /// Ändern (nur der Besitzer). Was nil ist, bleibt. Mit `pruefen` fragt
    /// der Server gleich bei OpenSubtitles an.
    public func adminUntertitelSetzen(apiKey: String?, benutzer: String?, passwort: String?,
                                      auto: Bool, sprachen: [String], tageslimit: Int,
                                      pruefen: Bool) async throws -> UntertitelEinstellungen {
        struct Body: Encodable {
            let apiKey: String?, benutzer: String?, passwort: String?
            let auto: Bool, sprachen: [String], tageslimit: Int, pruefen: Bool
        }
        return try await send("PUT", "/admin/untertitel", body: Body(
            apiKey: apiKey, benutzer: benutzer, passwort: passwort, auto: auto,
            sprachen: sprachen, tageslimit: tageslimit, pruefen: pruefen))
    }

    // MARK: - Verwaltung: Umwandeln

    /// Hardware, Vorschaubilder, Untertitel vorbereiten, Vorspann erkennen,
    /// VOB umpacken (nur der Besitzer).
    public func adminUmwandlung() async throws -> UmwandlungStand {
        try await get("/admin/umwandlung")
    }

    /// Nur, was nicht nil ist, ändert sich. Die Antwort ist der neue Stand.
    public func adminUmwandlungSetzen(_ e: UmwandlungAenderung) async throws -> UmwandlungStand {
        try await send("PUT", "/admin/umwandlung", body: e)
    }

    /// Die Hardware noch einmal ausprobieren — läuft im Hintergrund (202).
    public func adminUmwandlungPruefen() async throws {
        _ = try await request("POST", "/admin/umwandlung/pruefen")
    }

    /// Vorspann-Erkennung: eine nicht lesbare Datei beim nächsten Durchgang
    /// erneut versuchen.
    public func adminVorspannNeu(fileId: String) async throws {
        struct Rumpf: Encodable { let fileId: String }
        _ = try await request("POST", "/admin/umwandlung/vorspann/neu", body: Rumpf(fileId: fileId))
    }

    // MARK: - Verwaltung: Bildschirmzeit

    /// Die Regel eines Kinderprofils speichern. Verlangt die Bestätigung,
    /// darum über `Session.verwaltet`.
    public func adminBildschirmzeit(_ accountId: String,
                                    regel: BildschirmzeitRegel) async throws -> BildschirmzeitVerwaltung {
        try await send("PUT", "/admin/accounts/\(accountId)/bildschirmzeit", body: regel)
    }

    /// „Heute einmalig mehr" — verlängert Tagesgrenze und Zeitfenster.
    public func adminBildschirmzeitGeschenk(_ accountId: String,
                                            minuten: Int) async throws -> BildschirmzeitVerwaltung {
        struct Body: Encodable { let minuten: Int }
        return try await send("POST", "/admin/accounts/\(accountId)/bildschirmzeit/geschenk",
                              body: Body(minuten: minuten))
    }

    /// Nimmt zurück, was heute dazugegeben wurde.
    public func adminBildschirmzeitGeschenkZurueck(_ accountId: String) async throws -> BildschirmzeitVerwaltung {
        try await send("DELETE", "/admin/accounts/\(accountId)/bildschirmzeit/geschenk")
    }

    // MARK: - Verwaltung: Metadaten von Hand

    /// Was sich an einem Titel bearbeiten lässt, samt gesperrten Feldern.
    public func adminBearbeitung(_ itemId: String) async throws -> Bearbeitung {
        try await get("/admin/items/\(itemId)/metadata")
    }

    /// Nur die geänderten Felder schicken — jedes geschickte wird gesperrt.
    public func adminBearbeitungSpeichern(_ itemId: String,
                                          _ aenderung: BearbeitungAenderung) async throws -> Bearbeitung {
        try await send("PATCH", "/admin/items/\(itemId)/metadata", body: aenderung)
    }

    /// Poster oder Hintergrund (`art`: „poster" oder „backdrop") von einer
    /// Adresse im Internet; der Server holt und verkleinert es.
    public func adminBildVonAdresse(_ itemId: String, art: String, url: String) async throws -> Bearbeitung {
        struct Body: Encodable { let url: String }
        return try await send("POST", "/admin/items/\(itemId)/artwork/\(art)", body: Body(url: url))
    }

    /// Poster oder Hintergrund aus einer Datei (JPEG, PNG, WebP).
    public func adminBildHochladen(_ itemId: String, art: String,
                                   daten: Data, typ: String) async throws -> Bearbeitung {
        let data = try await request("POST", "/admin/items/\(itemId)/artwork/\(art)",
                                     roh: (daten: daten, art: typ))
        return try decode(Bearbeitung.self, from: data, path: "/admin/items/artwork")
    }

    /// Die Sperre eines Feldes aufheben: „Metadaten neu laden" darf es
    /// danach wieder überschreiben.
    public func adminFeldsperreAufheben(_ itemId: String, feld: String) async throws -> Bearbeitung {
        try await send("DELETE", "/admin/items/\(itemId)/lock/\(feld)")
    }

    // MARK: - Verwaltung: eigene Sammlungen

    /// Alle Sammlungen; mit `item`, ob dieser Titel jeweils drin ist.
    public func adminSammlungen(item: String? = nil) async throws -> [SammlungZeile] {
        var q: [String: String] = [:]
        if let item, !item.isEmpty { q["item"] = item }
        return try await get("/admin/sammlungen", q)
    }

    public func adminSammlungAnlegen(_ e: SammlungEingabe) async throws -> Sammlung {
        try await send("POST", "/admin/sammlungen", body: e)
    }

    /// Nur, was nicht nil ist, ändert sich. Die Antwort ist die Sammlung.
    public func adminSammlungAendern(_ id: String, _ e: SammlungEingabe) async throws -> Sammlung {
        try await send("POST", "/admin/sammlungen/\(id)", body: e)
    }

    public func adminSammlungLoeschen(_ id: String) async throws {
        _ = try await request("DELETE", "/admin/sammlungen/\(id)")
    }

    public func adminSammlungTitelHinzu(_ id: String, itemId: String) async throws {
        struct Body: Encodable { let itemId: String }
        _ = try await request("POST", "/admin/sammlungen/\(id)/titel", body: Body(itemId: itemId))
    }

    public func adminSammlungTitelWeg(_ id: String, itemId: String) async throws {
        _ = try await request("DELETE", "/admin/sammlungen/\(id)/titel/\(itemId)")
    }

    /// Die von Hand hinzugefügten Titel in dieser Reihenfolge.
    public func adminSammlungOrdnen(_ id: String, ids: [String]) async throws {
        struct Body: Encodable { let ids: [String] }
        _ = try await request("POST", "/admin/sammlungen/\(id)/reihenfolge", body: Body(ids: ids))
    }

    /// Ein eigenes Bild für die Sammlung (sonst setzen die Apps eines aus
    /// den Postern zusammen).
    public func adminSammlungBildHochladen(_ id: String, daten: Data, typ: String) async throws {
        _ = try await request("POST", "/admin/sammlungen/\(id)/bild", roh: (daten: daten, art: typ))
    }

    public func adminSammlungBildWeg(_ id: String) async throws {
        _ = try await request("DELETE", "/admin/sammlungen/\(id)/bild")
    }

    // MARK: - Verwaltung: Update im Container

    /// Den Aktualisierer (Watchtower) bitten, das neue Abbild zu holen. Wie
    /// `adminUpdateRun`: laufen Wiedergaben, kommt 409 und erst mit
    /// `trotzdem` geht es los. Verlangt die Bestätigung.
    public func adminUpdateContainer(trotzdem: Bool = false) async throws -> UpdateLauf {
        try await send("POST", "/admin/update/container", query: trotzdem ? ["trotzdem": "1"] : [:])
    }
}

// MARK: - Modelle: Untertitel

/// GET /untertitel/verfuegbar
public struct UntertitelVerfuegbarkeit: Codable, Sendable, Equatable {
    public let verfuegbar: Bool
    public let sprachen: [String]?
}

/// Ein Treffer bei OpenSubtitles (untertitel.Treffer im Server).
public struct UntertitelTreffer: Codable, Sendable, Hashable, Identifiable {
    public let id: String
    public let dateiId: Int
    public let dateiname: String?
    public let sprache: String
    public let downloads: Int?
    public let hashTreffer: Bool?
    public let hoergeschaedigt: Bool?
    public let erzwungen: Bool?
    public let maschinell: Bool?
    public let release: String?
    public let bewertung: Double?
    public let titel: String?
    public let jahr: Int?

    /// Was in der Liste steht: der Release-Name, sonst Datei oder Titel.
    public var name: String {
        for kandidat in [release, dateiname, titel] {
            if let k = kandidat?.trimmingCharacters(in: .whitespacesAndNewlines), !k.isEmpty { return k }
        }
        return String(localized: "Untertitel", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// GET /items/{id}/untertitel/suche
public struct UntertitelSuche: Codable, Sendable {
    public let treffer: [UntertitelTreffer]
    /// Die Datei, für die gesucht wurde — beim Holen mitschicken.
    public let datei: String
    public let sprachen: [String]?
    /// false: die Datei war zu klein für den genauen Abgleich.
    public let hash: Bool?

    private enum CodingKeys: String, CodingKey { case treffer, datei, sprachen, hash }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        treffer = try c.decodeIfPresent([UntertitelTreffer].self, forKey: .treffer) ?? []
        datei = try c.decodeIfPresent(String.self, forKey: .datei) ?? ""
        sprachen = try c.decodeIfPresent([String].self, forKey: .sprachen)
        hash = try c.decodeIfPresent(Bool.self, forKey: .hash)
    }
}

/// POST /items/{id}/untertitel — die neue Spurenliste, welche Spur neu
/// ist (-1: unbekannt) und wie viele Downloads heute noch gehen (-1:
/// OpenSubtitles sagt es nicht).
public struct UntertitelGeholt: Codable, Sendable {
    public let tracks: [Track]
    public let neu: Int
    public let rest: Int

    private enum CodingKeys: String, CodingKey { case tracks, neu, rest }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        tracks = try c.decodeIfPresent([Track].self, forKey: .tracks) ?? []
        neu = try c.decodeIfPresent(Int.self, forKey: .neu) ?? -1
        rest = try c.decodeIfPresent(Int.self, forKey: .rest) ?? -1
    }
}

/// GET/PUT /admin/untertitel
public struct UntertitelEinstellungen: Codable, Sendable, Equatable {
    public let configured: Bool
    /// Fehlt bei Mitverwaltern — der Benutzername gehört dem Besitzer.
    public let benutzer: String?
    /// Ob ein Passwort hinterlegt ist (nie das Passwort selbst).
    public let passwort: Bool?
    public let auto: Bool
    public let sprachen: [String]?
    public let tageslimit: Int
    public let heuteGeholt: Int?
    /// false: nur lesen (Mitverwalter).
    public let darfAendern: Bool?
    /// Nach „Speichern und prüfen": OpenSubtitles hat geantwortet.
    public let geprueft: Bool?
    /// Downloads, die heute noch gehen; -1: unbekannt.
    public let rest: Int?
}

// MARK: - Modelle: Umwandeln

/// GET /admin/umwandlung
public struct UmwandlungStand: Codable, Sendable, Equatable {
    public struct Hardware: Codable, Sendable, Equatable {
        /// auto | aus | vaapi | qsv | nvenc
        public let wahl: String
        /// Leer: Software.
        public let aktiv: String?
        public let verfuegbar: [String]?
        public let geprueft: Bool?
        public let pruefungLaeuft: Bool?
        public let geraet: String?
        /// Verfahren, die nach Fehlern eine Weile ruhen.
        public let ruht: [String]?
    }
    public struct Vorrat: Codable, Sendable, Equatable {
        public let trickplay: Int?
        public let untertitel: Int?
    }
    public struct Erkennung: Codable, Sendable, Equatable {
        public let an: Bool?
        public let nurNachts: Bool?
        public let untersucht: Int?
        public let mitVorspann: Int?
        public let mitAbspann: Int?
        public let offen: Int?
        /// Dateien, die sich nicht untersuchen liessen, mit dem Grund
        /// (was FFmpeg sagte). Nach `hoechstVersuche` Fehlschlägen versucht
        /// der Server es erst wieder, wenn sich die Datei ändert.
        public let nichtLesbar: [NichtLesbar]?
        public let hoechstVersuche: Int?
    }
    public struct NichtLesbar: Codable, Sendable, Equatable, Identifiable {
        public let fileId: String
        public let serie: String?
        public let staffel: Int?
        public let folge: Int?
        public let pfad: String?
        public let versuche: Int?
        /// Die Meldung von FFmpeg, ohne Pfad; „timeout", wenn es zu lange dauerte.
        public let grund: String?
        public let aufgegeben: Bool?
        public var id: String { fileId }
    }

    public let hardware: Hardware
    /// BOBCINE_HARDWARE ist gesetzt — dann lässt sich das Verfahren hier
    /// nicht ändern.
    public let hardwareAusUmgebung: Bool?
    /// zscale | colorspace | keins
    public let tonemapping: String?
    public let maxUmwandlungen: Int?
    public let maxAusUmgebung: Bool?
    public let trickplay: Bool?
    public let untertitelVorbereiten: Bool?
    public let vorrat: Vorrat?
    public let vorspannErkennung: Erkennung?
    public let vobAutoUmpacken: Bool?
    public let vobOriginalBehalten: Bool?

    /// Die Verfahren in der Reihenfolge des Browsers.
    public static let verfahren = ["auto", "aus", "vaapi", "qsv", "nvenc"]

    /// „Intel Quick Sync" statt „qsv" — wie im Browser (HW_NAMEN).
    public static func name(_ verfahren: String) -> String {
        switch verfahren {
        case "auto": String(localized: "Automatisch", bundle: .bobcineKit, locale: .bobcine)
        case "aus": String(localized: "Aus (nur Software)", bundle: .bobcineKit, locale: .bobcine)
        case "vaapi": "VAAPI (Intel, AMD)"  // sprache: fest (Name)
        case "qsv": "Intel Quick Sync"  // sprache: fest (Name)
        case "nvenc": "NVIDIA NVENC"  // sprache: fest (Name)
        default: verfahren
        }
    }
}

/// PUT /admin/umwandlung — nur, was nicht nil ist.
public struct UmwandlungAenderung: Encodable, Sendable {
    public var hardware: String?
    public var trickplay: Bool?
    public var untertitelVorbereiten: Bool?
    public var vorspannErkennen: Bool?
    public var vorspannNurNachts: Bool?
    public var vobAutoUmpacken: Bool?
    public var vobOriginalBehalten: Bool?

    public init(hardware: String? = nil, trickplay: Bool? = nil, untertitelVorbereiten: Bool? = nil,
                vorspannErkennen: Bool? = nil, vorspannNurNachts: Bool? = nil,
                vobAutoUmpacken: Bool? = nil, vobOriginalBehalten: Bool? = nil) {
        self.hardware = hardware
        self.trickplay = trickplay
        self.untertitelVorbereiten = untertitelVorbereiten
        self.vorspannErkennen = vorspannErkennen
        self.vorspannNurNachts = vorspannNurNachts
        self.vobAutoUmpacken = vobAutoUmpacken
        self.vobOriginalBehalten = vobOriginalBehalten
    }
}

// MARK: - Modelle: Bildschirmzeit (Verwaltung)

/// Die Regel für einen Tagestyp: ein Zeitfenster („HH:MM", beide leer: den
/// ganzen Tag; „24:00" heisst bis Mitternacht) und höchstens so viele
/// Minuten (0: ohne Tagesgrenze).
public struct Tagesregel: Codable, Sendable, Hashable {
    public var von: String
    public var bis: String
    public var minuten: Int

    public init(von: String, bis: String, minuten: Int) {
        self.von = von
        self.bis = bis
        self.minuten = minuten
    }

    public var ganzerTag: Bool { von.isEmpty }
}

/// store.Bildschirmzeit
public struct BildschirmzeitRegel: Codable, Sendable, Hashable {
    public var aktiv: Bool
    /// Montag bis Freitag.
    public var schultage: Tagesregel
    /// Samstag und Sonntag.
    public var wochenende: Tagesregel

    public init(aktiv: Bool, schultage: Tagesregel, wochenende: Tagesregel) {
        self.aktiv = aktiv
        self.schultage = schultage
        self.wochenende = wochenende
    }
}

/// Was die Verwaltung über die Bildschirmzeit eines Kinderprofils sieht:
/// die Regel und ungefähr, wie viel heute zusammenkam — auf Viertelstunden
/// abgerundet und mit Verzögerung. Was lief, steht nirgends.
public struct BildschirmzeitVerwaltung: Codable, Sendable, Hashable {
    public let regel: BildschirmzeitRegel
    public let genutztMinuten: Int
    public let genutztStufe: Int?
    /// Heute samt Geschenktem; 0: keine Tagesgrenze.
    public let budgetMinuten: Int
    public let geschenkt: Int
    /// Das Zeitfenster ist heute bis dahin verlängert („HH:MM").
    public let verlaengertBis: String?
    /// Heute gilt ein Zeitfenster.
    public let fensterHeute: Bool?

    /// Ob sich heute etwas dazugeben lässt — nur mit Grenze oder Fenster.
    public var mehrMoeglich: Bool { regel.aktiv && (budgetMinuten > 0 || fensterHeute == true) }

    /// Die Zeile unter dem Namen in der Kontenliste (bildschirmzeit.js: bzKontoText).
    public var kontoText: String? {
        guard regel.aktiv else { return nil }
        let text = budgetMinuten > 0
            ? String(localized: "Bildschirmzeit heute: ungefähr \(genutztMinuten) von \(budgetMinuten) Min.", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "Bildschirmzeit heute: ungefähr \(genutztMinuten) Min.", bundle: .bobcineKit, locale: .bobcine)
        if let bis = verlaengertBis, !bis.isEmpty {
            return text + " · " + String(localized: "heute verlängert bis \(bis)", bundle: .bobcineKit, locale: .bobcine)
        }
        return text
    }

    /// Der Stand im Bearbeiten-Fenster (bildschirmzeit.js: standText).
    public var standText: String {
        guard regel.aktiv else {
            return String(localized: "Ausgeschaltet — es gilt keine Bildschirmzeit.", bundle: .bobcineKit, locale: .bobcine)
        }
        var teile = [budgetMinuten > 0
            ? String(localized: "Heute genutzt: ungefähr \(genutztMinuten) von \(budgetMinuten) Min. (in Viertelstunden abgerundet, Stand vor einer Weile)", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "Heute genutzt: ungefähr \(genutztMinuten) Min. (in Viertelstunden abgerundet, Stand vor einer Weile)", bundle: .bobcineKit, locale: .bobcine)]
        if geschenkt > 0 {
            teile.append(String(localized: "Heute \(geschenkt) Min. dazugegeben.", bundle: .bobcineKit, locale: .bobcine))
        }
        if let bis = verlaengertBis, !bis.isEmpty {
            teile.append(String(localized: "Zeitfenster heute verlängert bis \(bis).", bundle: .bobcineKit, locale: .bobcine))
        }
        return teile.joined(separator: " ")
    }
}

// MARK: - Modelle: Metadaten von Hand

/// GET /admin/items/{id}/metadata
public struct Bearbeitung: Codable, Sendable, Equatable {
    public struct Eintrag: Codable, Sendable, Equatable {
        public let id: String
        public let kind: String
        public let title: String
        public let originalTitle: String?
        public let sortTitle: String?
        public let year: Int?
        public let overview: String?
        public let genres: [String]?
        public let ageRating: String?
        public let ageYears: Int?
        public let premiered: String?
        public let seasonNo: Int?
        public let episodeNo: Int?
        public let matchState: String?
    }
    public struct Person: Codable, Sendable, Hashable {
        public var name: String
        public var rolle: String?

        public init(name: String, rolle: String?) {
            self.name = name
            self.rolle = rolle
        }
    }

    public let item: Eintrag
    public let cast: [Person]?
    public let poster: String?
    public let backdrop: String?
    /// Von Hand geänderte Felder: „Metadaten neu laden" lässt sie in Ruhe.
    public let locks: [String]?
    /// Welche Felder es bei dieser Art gibt.
    public let felder: [String]?
    /// Genres, die es in der Mediathek schon gibt.
    public let genreVorschlaege: [String]?

    public func hat(_ feld: String) -> Bool { (felder ?? []).contains(feld) }
    public func gesperrt(_ feld: String) -> Bool { (locks ?? []).contains(feld) }

    /// Die Feldnamen des Servers (store/sperren.go).
    public enum Feld {
        public static let titel = "title"  // sprache: fest (Feldname des Servers)
        public static let originaltitel = "originalTitle"  // sprache: fest (Feldname des Servers)
        public static let sortiertitel = "sortTitle"  // sprache: fest (Feldname des Servers)
        public static let jahr = "year"  // sprache: fest (Feldname des Servers)
        public static let beschreibung = "overview"  // sprache: fest (Feldname des Servers)
        public static let genres = "genres"  // sprache: fest (Feldname des Servers)
        public static let freigabe = "ageRating"  // sprache: fest (Feldname des Servers)
        public static let erschienen = "premiered"  // sprache: fest (Feldname des Servers)
        public static let besetzung = "cast"  // sprache: fest (Feldname des Servers)
        public static let poster = "poster"  // sprache: fest (Feldname des Servers)
        public static let hintergrund = "backdrop"  // sprache: fest (Feldname des Servers)
        public static let staffel = "seasonNo"  // sprache: fest (Feldname des Servers)
        public static let folge = "episodeNo"  // sprache: fest (Feldname des Servers)
    }
}

/// PATCH /admin/items/{id}/metadata — nur, was sich geändert hat.
public struct BearbeitungAenderung: Encodable, Sendable {
    public var title: String?
    public var originalTitle: String?
    public var sortTitle: String?
    /// 0 löscht das Jahr.
    public var year: Int?
    public var overview: String?
    public var genres: [String]?
    public var ageRating: String?
    public var premiered: String?
    public var cast: [Bearbeitung.Person]?
    public var seasonNo: Int?
    public var episodeNo: Int?

    public init() {}

    public var leer: Bool {
        title == nil && originalTitle == nil && sortTitle == nil && year == nil && overview == nil
            && genres == nil && ageRating == nil && premiered == nil && cast == nil
            && seasonNo == nil && episodeNo == nil
    }
}

// MARK: - Modelle: eigene Sammlungen (Verwaltung)

/// Wonach sich eine Sammlung von selbst füllt. Alles leer: keine Regel.
public struct SammlungsRegel: Codable, Sendable, Hashable {
    public var genre: String?
    public var jahrVon: Int?
    public var jahrBis: Int?
    public var stichwort: String?
    /// „movie", „series" oder leer für beides.
    public var art: String?

    public init(genre: String? = nil, jahrVon: Int? = nil, jahrBis: Int? = nil,
                stichwort: String? = nil, art: String? = nil) {
        self.genre = genre
        self.jahrVon = jahrVon
        self.jahrBis = jahrBis
        self.stichwort = stichwort
        self.art = art
    }

    public var leer: Bool {
        (genre ?? "").isEmpty && (jahrVon ?? 0) == 0 && (jahrBis ?? 0) == 0
            && (stichwort ?? "").trimmingCharacters(in: .whitespaces).isEmpty
    }
}

/// Eine Zeile aus GET /admin/sammlungen.
public struct SammlungZeile: Codable, Sendable, Hashable, Identifiable {
    public let id: String
    public let name: String
    /// So viele Titel stehen von Hand darin.
    public let vonHand: Int
    /// Füllt sie sich (auch) über eine Regel?
    public let regel: Bool
    /// Mit `?item=`: ob dieser Titel drin ist.
    public let enthaelt: Bool
}

/// POST /admin/sammlungen(/{id}) — nur, was nicht nil ist.
public struct SammlungEingabe: Encodable, Sendable {
    public var name: String?
    public var beschreibung: String?
    /// hand | jahr | titel
    public var sortierung: String?
    public var regel: SammlungsRegel?
    public var aufStart: Bool?

    public init(name: String? = nil, beschreibung: String? = nil, sortierung: String? = nil,
                regel: SammlungsRegel? = nil, aufStart: Bool? = nil) {
        self.name = name
        self.beschreibung = beschreibung
        self.sortierung = sortierung
        self.regel = regel
        self.aufStart = aufStart
    }
}

// MARK: - Modelle: Update per Aktualisierer

/// Wie der letzte Auftrag an den Aktualisierer steht (aktStand im Server).
public struct AktualisiererStand: Codable, Sendable, Equatable {
    public let seit: Date
    public let nach: String
    /// Leer, solange die Antwort aussteht; „ok" oder eine Fehlerkennung.
    public let code: String?

    /// Ein Satz zur Fehlerkennung — wie im Browser (aktFehlerText).
    public static func fehlerText(_ code: String) -> String {
        switch code {
        case "token_falsch":
            String(localized: "Der Aktualisierer lehnt das Token ab. BOBCINE_AKTUALISIERER_TOKEN und WATCHTOWER_HTTP_API_TOKEN müssen gleich sein.", bundle: .bobcineKit, locale: .bobcine)
        case "nicht_erreichbar":
            String(localized: "Der Aktualisierer ist nicht erreichbar. Läuft er im selben Projekt, und stimmt BOBCINE_AKTUALISIERER_URL?", bundle: .bobcineKit, locale: .bobcine)
        case "beschaeftigt":
            String(localized: "Der Aktualisierer ist gerade mit einem anderen Update beschäftigt. Bitte in ein paar Minuten nochmal.", bundle: .bobcineKit, locale: .bobcine)
        case "zeit_um":
            String(localized: "Der Aktualisierer hat nicht rechtzeitig geantwortet.", bundle: .bobcineKit, locale: .bobcine)
        case "nichts_neues":
            String(localized: "Der Aktualisierer fand kein neueres Abbild — vielleicht wird es gerade noch gebaut. Später nochmal versuchen.", bundle: .bobcineKit, locale: .bobcine)
        case "fehlgeschlagen":
            String(localized: "Der Aktualisierer konnte das Abbild nicht tauschen. Näheres in seinem Protokoll im Container Manager.", bundle: .bobcineKit, locale: .bobcine)
        case "antwort_falsch":
            String(localized: "Der Aktualisierer antwortet unerwartet. Zeigt BOBCINE_AKTUALISIERER_URL auf Watchtower?", bundle: .bobcineKit, locale: .bobcine)
        default:
            String(localized: "Das hat nicht geklappt.", bundle: .bobcineKit, locale: .bobcine)
        }
    }
}

// MARK: - Warten mit Frist

/// Auf eine Arbeit warten, aber höchstens so lange. Danach geht es hier
/// weiter; die Arbeit läuft im Hintergrund zu Ende.
///
/// Für das Schliessen des Players: Der Stand soll beim Server sein, bevor die
/// Titelseite neu lädt — ist der Server aber weg (das Haus verlassen, das
/// Gerät aus), wartete „Schliessen" sonst Minuten auf seine Antwort.
@MainActor
public func warteHoechstens(_ dauer: Duration, auf arbeit: @escaping @MainActor () async -> Void) async {
    await withCheckedContinuation { (weiter: CheckedContinuation<Void, Never>) in
        let einmal = Einmal(weiter)
        Task { @MainActor in
            await arbeit()
            einmal.los()
        }
        Task { @MainActor in
            try? await Task.sleep(for: dauer)
            einmal.los()
        }
    }
}

@MainActor
private final class Einmal {
    private var weiter: CheckedContinuation<Void, Never>?
    init(_ weiter: CheckedContinuation<Void, Never>) { self.weiter = weiter }
    func los() {
        weiter?.resume()
        weiter = nil
    }
}
