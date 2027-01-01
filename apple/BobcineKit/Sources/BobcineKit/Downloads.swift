// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation
import Observation

// Downloads: einen Titel mitnehmen — in den Zug, ins Flugzeug, in die
// Ferienwohnung ohne Netz. Auf iPhone, iPad und Mac; der Fernseher steht
// zu Hause am Server und braucht das nicht.
//
// Drei Teile:
// - `DownloadEintrag` beschreibt einen Download — was, von welchem Server,
//   wie weit, und wo man offline stehen geblieben ist.
// - `DownloadKatalog` ist die reine Buchhaltung darüber, ohne Netz und ohne
//   Dateien: so lässt sie sich prüfen.
// - `Downloads` lädt im Hintergrund (eine URLSession, die weiterläuft, wenn
//   die App ruht), legt die Dateien ab und reicht den Stand nach.
//
// Was der Server dazu sagt — ob das Profil darf, welche Dateien es gibt —,
// steht in `DownloadInfo`. Kennt er den Weg nicht (404), gibt es keinen
// Download-Knopf.

/// Ein Download.
public struct DownloadEintrag: Codable, Identifiable, Hashable, Sendable {
    public enum Zustand: String, Codable, Sendable {
        /// `vorbereitung`: Der Server wandelt erst um (Vorbereiten.swift).
        case wartet, laeuft, fertig, fehler, vorbereitung
    }

    /// Die Datei auf dem Server — zugleich die Kennung des Downloads.
    public let fileId: String
    /// Der Titel, wie er beim Herunterladen war: zum Anzeigen und zum
    /// Abspielen ohne Server.
    public let item: Item
    /// Zu welchem Server und welchem Profil der Download gehört. Der Stand
    /// geht nur dorthin zurück — nie an ein anderes Profil.
    public let serverId: String
    public let accountId: String
    public let dateiname: String
    public let groesse: Int64
    public let hoehe: Int?
    public var zustand: Zustand
    public var geladen: Int64
    public var fehler: String?
    /// Der Name der Datei im Download-Ordner, sobald sie fertig ist.
    public var lokalerName: String?
    /// Wo offline zuletzt gestoppt wurde, und die Länge des Titels.
    public var stand: Double
    public var dauer: Double
    /// Der Stand ist offline entstanden und noch nicht beim Server.
    public var standOffen: Bool
    public let angelegt: Date
    /// Ein vorbereiteter Download: der Auftrag beim Server. Bleibt nach dem
    /// Laden stehen, bis der Server die Datei weggeräumt hat.
    public var auftragId: String?
    /// „original" oder die Stufe (720p …); nil bei älteren Einträgen.
    public var stufe: String?
    public var dringend: Bool?
    /// Wie weit der Server mit dem Umwandeln ist (0–100); nil = wartet noch.
    public var vorbereitet: Int?
    /// Der Server zeigt diesem Kinderprofil den Titel nicht mehr (die
    /// Altersgrenze ist strenger, die Bibliothek weg): Dann spielt ihn auch
    /// das Gerät nicht mehr. nil: nie danach gefragt.
    public var gesperrt: Bool?

    public var id: String { fileId }

    public init(fileId: String, item: Item, serverId: String, accountId: String,
                dateiname: String, groesse: Int64, hoehe: Int?, angelegt: Date = Date()) {
        self.fileId = fileId
        self.item = item
        self.serverId = serverId
        self.accountId = accountId
        self.dateiname = dateiname
        self.groesse = groesse
        self.hoehe = hoehe
        self.zustand = .wartet
        self.geladen = 0
        self.fehler = nil
        self.lokalerName = nil
        self.stand = item.resumeSeconds
        self.dauer = item.runtimeSeconds
        self.standOffen = false
        self.angelegt = angelegt
    }

    /// 0 bis 1 — für den Balken.
    public var anteil: Double {
        if zustand == .fertig { return 1 }
        if zustand == .vorbereitung { return Double(vorbereitet ?? 0) / 100 }
        guard groesse > 0 else { return 0 }
        return min(1, max(0, Double(geladen) / Double(groesse)))
    }

    /// „S1 F3 · Titel" bei Folgen, sonst der Titel.
    public var anzeige: String {
        if item.specialOhneNummer, let kurz = item.folgenKurz { return kurz + " · " + item.title }
        if item.kind == "episode", let s = item.seasonNo, let e = item.episodeNo {
            return String(localized: "S\(s) F\(e) · \(item.title)", bundle: .bobcineKit, locale: .bobcine)
        }
        return item.title
    }
}

/// Was in der Liste „Downloads" zusammensteht (`DownloadKatalog.gruppen`).
public struct DownloadGruppe: Identifiable, Hashable, Sendable {
    public let id: String
    public let eintraege: [DownloadEintrag]

    /// Der Name der Serie; nil bei einem Film.
    public var serie: String? {
        guard let item = eintraege.first?.item, item.kind == "episode",
              let name = item.seriesTitle, !name.isEmpty else { return nil }
        return name
    }

    /// „Dark · 3 Folgen"
    public var ueberschrift: String {
        guard let serie else { return eintraege.first?.anzeige ?? "" }
        return serie + " · " + String(localized: "\(eintraege.count) Folgen", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// Die Buchhaltung der Downloads — ohne Netz und ohne Dateien.
public struct DownloadKatalog: Codable, Sendable, Equatable {
    public private(set) var eintraege: [DownloadEintrag] = []

    public init(eintraege: [DownloadEintrag] = []) {
        self.eintraege = eintraege
    }

    public subscript(fileId: String) -> DownloadEintrag? {
        eintraege.first { $0.fileId == fileId }
    }

    /// Der Download einer Datei, wenn es ihn gibt — sonst der eines
    /// beliebigen Fassung desselben Titels.
    public func fuer(itemId: String) -> DownloadEintrag? {
        eintraege.first { $0.item.id == itemId && $0.zustand == .fertig }
            ?? eintraege.first { $0.item.id == itemId }
    }

    /// Dasselbe, aber nur die Downloads dieses Profils auf diesem Server:
    /// Was eine andere Person hier geladen hat, zeigt der Knopf nicht als
    /// eigenes — und lässt es sich auch nicht löschen.
    public func fuer(itemId: String, serverId: String, accountId: String) -> DownloadEintrag? {
        DownloadKatalog(eintraege: eigene(serverId: serverId, accountId: accountId)).fuer(itemId: itemId)
    }

    /// Die Downloads eines Profils auf einem Server, die jüngsten zuerst.
    public func eigene(serverId: String, accountId: String) -> [DownloadEintrag] {
        eintraege.filter { $0.serverId == serverId && $0.accountId == accountId }
            .sorted { $0.angelegt > $1.angelegt }
    }

    /// „3 Titel · 4,2 GB" — für die Zeile „Downloads"; „noch nichts
    /// geladen", solange es keine gibt. Was noch lädt, zählt mit.
    public static func kurz(_ eintraege: [DownloadEintrag]) -> String {
        guard !eintraege.isEmpty else {
            return String(localized: "noch nichts geladen", bundle: .bobcineKit, locale: .bobcine)
        }
        let titel = String(localized: "\(eintraege.count) Titel", bundle: .bobcineKit, locale: .bobcine)
        let bytes = eintraege.reduce(Int64(0)) { $0 + ($1.zustand == .fertig ? max($1.geladen, $1.groesse) : $1.geladen) }
        return bytes > 0 ? titel + " · " + Downloads.groesseText(bytes) : titel
    }

    /// Zuoberst auf der Seite: „3 Titel · 7 MB · 5.1 GB frei".
    public static func summe(_ eintraege: [DownloadEintrag], frei: Int64?) -> String {
        guard let frei else { return kurz(eintraege) }
        return kurz(eintraege) + " · "
            + String(localized: "\(Downloads.groesseText(frei)) frei", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Ein Film oder eine Serie mit ihren geladenen Folgen, die erste zuerst.
    /// Die Reihenfolge der Gruppen ist die der Liste.
    public static func gruppen(_ eintraege: [DownloadEintrag]) -> [DownloadGruppe] {
        var reihenfolge: [String] = []
        var teile: [String: [DownloadEintrag]] = [:]
        for e in eintraege {
            let serie = e.item.kind == "episode" ? (e.item.seriesId ?? e.item.seriesTitle) : nil
            let k = serie.map { "serie:" + $0 } ?? "titel:" + e.fileId // sprache: fest
            if teile[k] == nil { reihenfolge.append(k) }
            teile[k, default: []].append(e)
        }
        return reihenfolge.map { k in
            DownloadGruppe(id: k, eintraege: (teile[k] ?? []).sorted {
                ($0.item.seasonNo ?? 0, $0.item.episodeNo ?? 0) < ($1.item.seasonNo ?? 0, $1.item.episodeNo ?? 0)
            })
        }
    }

    /// Einen Download aufnehmen. Dieselbe Datei zweimal gibt es nicht —
    /// dann bleibt der vorhandene, ausser er war gescheitert.
    @discardableResult
    public mutating func aufnehmen(_ neu: DownloadEintrag) -> Bool {
        if let i = eintraege.firstIndex(where: { $0.fileId == neu.fileId }) {
            guard eintraege[i].zustand == .fehler else { return false }
            eintraege[i] = neu
            return true
        }
        eintraege.append(neu)
        return true
    }

    public mutating func entfernen(_ fileId: String) {
        eintraege.removeAll { $0.fileId == fileId }
    }

    public mutating func fortschritt(_ fileId: String, geladen: Int64) {
        aendern(fileId) {
            $0.zustand = .laeuft
            $0.geladen = geladen
            $0.fehler = nil
        }
    }

    public mutating func fertig(_ fileId: String, lokalerName: String, groesse: Int64?) {
        aendern(fileId) {
            $0.zustand = .fertig
            $0.lokalerName = lokalerName
            if let groesse { $0.geladen = groesse }
            $0.fehler = nil
        }
    }

    public mutating func gescheitert(_ fileId: String, fehler: String) {
        aendern(fileId) {
            $0.zustand = .fehler
            $0.fehler = fehler
        }
    }

    /// Was laut Katalog lädt, woran aber niemand mehr arbeitet: Die App wurde
    /// beendet (dann bricht das System auch die Hintergrund-Downloads ab)
    /// oder lud gerade im Vordergrund. `laufend`: die Dateien, an denen noch
    /// ein Auftrag des Systems hängt.
    public func unterbrochene(laufend: Set<String>) -> [DownloadEintrag] {
        eintraege.filter { ($0.zustand == .laeuft || $0.zustand == .wartet) && !laufend.contains($0.fileId) }
    }

    /// Downloads von Servern, die es auf diesem Gerät nicht mehr gibt — sie
    /// gehören niemandem mehr und liessen sich nie wieder abspielen.
    public func verwaiste(server: Set<String>) -> [DownloadEintrag] {
        eintraege.filter { !server.contains($0.serverId) }
    }

    /// Offline gespielt: der Stand bleibt hier, bis der Server erreichbar ist.
    public mutating func standOffline(_ itemId: String, position: Double, dauer: Double) {
        for i in eintraege.indices where eintraege[i].item.id == itemId {
            eintraege[i].stand = max(0, position)
            if dauer > 0 { eintraege[i].dauer = dauer }
            eintraege[i].standOffen = true
        }
    }

    /// Was der Server zuletzt dazu sagte, ob dieses Profil den Titel sehen darf.
    public mutating func sperre(_ fileId: String, _ gesperrt: Bool) {
        aendern(fileId) { $0.gesperrt = gesperrt }
    }

    /// Der Stand ist beim Server angekommen.
    public mutating func standGemeldet(_ itemId: String, position: Double) {
        for i in eintraege.indices where eintraege[i].item.id == itemId {
            // Inzwischen weitergeschaut? Dann bleibt der neuere Stand offen.
            if abs(eintraege[i].stand - position) < 1 { eintraege[i].standOffen = false }
        }
    }

    /// Was beim nächsten Kontakt mit diesem Server und Profil nachzureichen
    /// ist — je Titel einmal.
    public func offeneStaende(serverId: String, accountId: String) -> [DownloadEintrag] {
        var gesehen = Set<String>()
        return eintraege.filter {
            $0.standOffen && $0.serverId == serverId && $0.accountId == accountId
                && gesehen.insert($0.item.id).inserted
        }
    }

    /// Wie viel Platz die fertigen Downloads belegen.
    public var belegt: Int64 {
        eintraege.filter { $0.zustand == .fertig }.reduce(0) { $0 + max($1.geladen, $1.groesse) }
    }

    /// Wie viel die laufenden noch brauchen werden.
    public var nochNoetig: Int64 {
        eintraege.filter { $0.zustand == .wartet || $0.zustand == .laeuft || $0.zustand == .vorbereitung }
            .reduce(0) { $0 + max(0, $1.groesse - $1.geladen) }
    }

    /// Der Stand beim Server, solange er umwandelt.
    public mutating func vorbereitung(_ fileId: String, prozent: Int?) {
        aendern(fileId) {
            $0.zustand = .vorbereitung
            $0.vorbereitet = prozent
            $0.fehler = nil
        }
    }

    /// Der Server ist fertig; die Hintergrund-Sitzung lädt jetzt.
    public mutating func vorbereitet(_ fileId: String) {
        aendern(fileId) {
            $0.zustand = .wartet
            $0.vorbereitet = 100
        }
    }

    /// Der Server hat die Datei weggeräumt (oder es gab keinen Auftrag).
    public mutating func auftragErledigt(_ fileId: String) {
        aendern(fileId) { $0.auftragId = nil }
    }

    /// Was beim Server nachzufragen ist: vorbereitete Downloads dieses
    /// Profils, die noch umgewandelt werden oder fertig, aber noch nicht
    /// weggeräumt sind.
    public func offeneAuftraege(serverId: String, accountId: String) -> [DownloadEintrag] {
        eintraege.filter {
            $0.auftragId != nil && $0.serverId == serverId && $0.accountId == accountId
                && ($0.zustand == .vorbereitung || $0.zustand == .fertig || $0.zustand == .fehler)
        }
    }

    private mutating func aendern(_ fileId: String, _ f: (inout DownloadEintrag) -> Void) {
        guard let i = eintraege.firstIndex(where: { $0.fileId == fileId }) else { return }
        f(&eintraege[i])
    }

    /// Welche Datei ein Download nimmt, wenn es mehrere gibt und niemand
    /// gewählt hat: die mit der grössten Höhe, die noch aufs Gerät passt.
    /// Gibt es keine, die passt, nil.
    public static func vorschlag(_ dateien: [DownloadDatei], frei: Int64?) -> DownloadDatei? {
        let passend = dateien.filter { frei == nil || $0.groesse <= frei! }
        return passend.max { a, b in
            let ha = a.hoehe ?? 0, hb = b.hoehe ?? 0
            if ha != hb { return ha < hb }
            return a.groesse > b.groesse
        }
    }

    /// Eine Endung für die Datei auf dem Gerät — die des Servers, damit
    /// AVPlayer erkennt, was es ist.
    public static func lokalerName(fileId: String, dateiname: String) -> String {
        let endung = (dateiname as NSString).pathExtension.lowercased()
        let sauber = fileId.filter { $0.isLetter || $0.isNumber || $0 == "-" || $0 == "_" }
        return endung.isEmpty ? sauber : "\(sauber).\(endung)"
    }

    /// Das Poster daneben — nie derselbe Name wie der Film.
    public static func posterName(_ fileId: String) -> String {
        lokalerName(fileId: fileId, dateiname: "") + "-poster"
    }
}

/// Eine Staffel zum Mitnehmen (`Downloads.staffelVorbereiten`).
public struct StaffelDownload: Sendable, Equatable {
    public struct Folge: Sendable, Equatable {
        public let item: Item
        public let datei: DownloadDatei
        /// Das Original — oder eine Stufe, die der Server zuerst vorbereitet.
        public let stufe: DownloadStufe
        /// Alles, was sich von dieser Datei mitnehmen lässt.
        public let moeglich: [DownloadStufe]

        public init(item: Item, datei: DownloadDatei, stufe: DownloadStufe, moeglich: [DownloadStufe] = []) {
            self.item = item
            self.datei = datei
            self.stufe = stufe
            self.moeglich = moeglich
        }
    }

    /// false: Dieses Profil darf nicht herunterladen.
    public let erlaubt: Bool
    public let folgen: [Folge]

    public init(erlaubt: Bool, folgen: [Folge]) {
        self.erlaubt = erlaubt
        self.folgen = folgen
    }

    public var groesse: Int64 { groesse(nil) }

    /// Was sich für alle wählen lässt: „original" (je Folge das Beste) und
    /// die Auflösungen darunter, die höchste zuerst.
    public var qualitaeten: [String] {
        let kleiner = Set(folgen.flatMap { f in
            f.moeglich.filter { !$0.istOriginal && !$0.istUmgepackt }.map(\.id)
        })
        let hoehe = { (id: String) in Int(id.filter(\.isNumber)) ?? 0 }
        return [DownloadStufe.original] + kleiner.sorted { hoehe($0) > hoehe($1) }
    }

    /// Diese Folge in der gewählten Qualität — gibt es sie dort nicht, das Beste.
    public func stufe(_ f: Folge, _ wahl: String?) -> DownloadStufe {
        guard let wahl, wahl != DownloadStufe.original else { return f.stufe }
        return f.moeglich.first { $0.id == wahl } ?? f.stufe
    }

    public func groesse(_ wahl: String?) -> Int64 {
        folgen.reduce(0) { summe, f in
            let s = stufe(f, wahl)
            return summe + (s.istOriginal ? f.datei.groesse : s.erwartet)
        }
    }

    /// Muss der Server dafür zuerst etwas umwandeln? Dann gibt es „Wann?".
    public func umwandeln(_ wahl: String?) -> Bool { folgen.contains { !stufe($0, wahl).istOriginal } }
}

// MARK: - Herunterladen

/// Lädt im Hintergrund, hält den Katalog und reicht den offline
/// entstandenen Stand nach.
///
/// Eine einzige Instanz für die App (`Downloads.shared`): die Hintergrund-
/// Sitzung des Systems gibt es pro Kennung nur einmal.
@MainActor
@Observable
public final class Downloads {

    public static let shared = Downloads()

    /// Die Kennung der Hintergrund-Sitzung. Startet das System die App
    /// neu, um fertige Downloads abzuliefern, findet es sie darüber wieder.
    public nonisolated static let sitzungsKennung = "org.bobcine.downloads"

    public private(set) var katalog = DownloadKatalog()
    /// Eine Meldung, die die Ansicht einmal zeigen darf.
    public var meldung: String?

    @ObservationIgnored private var sitzung: URLSession?
    @ObservationIgnored private let empfaenger = DownloadEmpfaenger()
    @ObservationIgnored private var gelesen = false
    @ObservationIgnored private var bereit = false
    /// Der Ersatz, wenn der Übertragungsdienst des Systems nicht mitspielt —
    /// siehe `nochmalImVordergrund`.
    @ObservationIgnored private var vordergrund: [Int: URLSession] = [:]
    /// Die Anfragen der laufenden Downloads, für den zweiten Versuch. Nur im
    /// Speicher: Sie tragen das Token.
    @ObservationIgnored private var anfragen: [String: URLRequest] = [:]

    private init() {}

    // MARK: Ordner

    /// Wo die Dateien liegen: im Programmordner der App, nicht in den
    /// Dokumenten — dort sähe man sie in der Dateien-App, und eine Sicherung
    /// nähme Gigabytes mit, die der Server ohnehin hat.
    public nonisolated static var ordner: URL {
        let basis = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        // „Bobine" aus der Zeit, als Bobcine so hiess — der Name bleibt, damit
        // Downloads einer Bobine-Fassung am Mac ohne Umbenennen weiter gelten
        // (container-migration.plist, MacUebernahme).
        return basis.appendingPathComponent("Bobine", isDirectory: true)
            .appendingPathComponent("Downloads", isDirectory: true)
    }

    nonisolated static var katalogDatei: URL { ordner.appendingPathComponent("katalog.json") }

    public func lokaleDatei(_ eintrag: DownloadEintrag) -> URL? {
        guard eintrag.zustand == .fertig, let name = eintrag.lokalerName else { return nil }
        let url = Self.ordner.appendingPathComponent(name)
        return FileManager.default.fileExists(atPath: url.path) ? url : nil
    }

    /// Das Poster zu einem Download, neben der Datei: Ohne Server gäbe es in
    /// der Liste sonst nur graue Flächen.
    public nonisolated static func posterDatei(_ fileId: String) -> URL {
        ordner.appendingPathComponent(DownloadKatalog.posterName(fileId))
    }

    /// Das Poster holen, wenn es noch nicht da ist. Beiwerk: Klappt es nicht,
    /// fehlt das Bild, der Download nicht.
    public func posterSichern(_ e: DownloadEintrag, client: APIClient) async {
        let ziel = Self.posterDatei(e.fileId)
        guard !FileManager.default.fileExists(atPath: ziel.path) else { return }
        let url: URL?
        if let pfad = Weiterschauen.serienPoster(e.item) {
            url = await client.pfadBildURL(pfad, breite: Bildbreite.stufe(180))
        } else {
            url = await client.artworkURL(for: e.item, breite: Bildbreite.stufe(180))
        }
        guard let url else { return }
        guard let (daten, antwort) = try? await Leitung.daten(von: url),
              (antwort as? HTTPURLResponse)?.statusCode == 200, !daten.isEmpty,
              // Inzwischen gelöscht: kein Bild zurücklassen.
              katalog[e.fileId] != nil else { return }
        Self.ordnerAnlegen()
        try? daten.write(to: ziel, options: .atomic)
    }

    /// Freier Platz auf dem Gerät, soweit das System es sagt.
    public nonisolated static func freierPlatz() -> Int64? {
        // Auf tvOS gibt es keine Downloads (und keinen „wichtigen" Platz).
        #if canImport(Darwin) && !os(tvOS)
        let url = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        if let werte = try? url.resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey]),
           let frei = werte.volumeAvailableCapacityForImportantUsage {
            return frei
        }
        #endif
        return nil
    }

    // MARK: Start

    private func katalogLesen() {
        guard !gelesen else { return }
        gelesen = true
        if let daten = try? Data(contentsOf: Self.katalogDatei),
           let k = try? JSONDecoder().decode(DownloadKatalog.self, from: daten) {
            katalog = k
        }
    }

    /// Katalog lesen und die Hintergrund-Sitzung wieder aufnehmen. Das
    /// System liefert danach ab, was fertig wurde, während die App ruhte.
    public func vorbereiten() {
        guard !bereit else { return }
        bereit = true
        katalogLesen()
        // Was als fertig gilt, aber fehlt (von Hand gelöscht, Speicher
        // aufgeräumt), ist nicht mehr fertig.
        for e in katalog.eintraege where e.zustand == .fertig && lokaleDatei(e) == nil {
            katalog.gescheitert(e.fileId, fehler: String(localized: "Die Datei fehlt auf diesem Gerät.", bundle: .bobcineKit, locale: .bobcine))
        }
        empfaenger.downloads = self
        Self.ordnerAnlegen()
        // Downloads eines Servers, den dieses Gerät nicht mehr kennt. Nur mit
        // einer lesbaren Serverliste: Ist sie leer, weiss man es nicht.
        let server = Set(TokenStore.shared.server.map(\.id))
        if !server.isEmpty { for e in katalog.verwaiste(server: server) { loeschen(e.fileId) } }
        // Was lädt, muss einen Auftrag beim System haben. Fehlt er, stünde
        // der Eintrag für immer bei seinen Prozenten.
        let offen = katalog.unterbrochene(laufend: []).map(\.fileId)
        let jetzt = sitzungHolen()
        guard !offen.isEmpty else { return }
        jetzt.getAllTasks { [weak self] auftraege in
            let laufend = Set(auftraege.compactMap(\.taskDescription))
            Task { @MainActor in self?.unterbrocheneMelden(offen, laufend: laufend) }
        }
    }

    /// Nur, was schon beim Start offen war: Ein Download, der seither neu
    /// begann, steht nicht in der Liste der Aufträge von vorhin. Kommt die
    /// fertige Datei erst nach dieser Meldung an, gilt trotzdem sie.
    private func unterbrocheneMelden(_ offen: [String], laufend: Set<String>) {
        let weg = katalog.unterbrochene(laufend: laufend).filter { offen.contains($0.fileId) && anfragen[$0.fileId] == nil }
        guard !weg.isEmpty else { return }
        for e in weg { katalog.gescheitert(e.fileId, fehler: Self.unterbrochen) }
        speichern()
    }

    nonisolated static var unterbrochen: String {
        String(localized: "Der Download wurde unterbrochen, weil die App beendet wurde.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Den Ordner anlegen und aus der Sicherung des Geräts nehmen — samt
    /// Liste und Postern, nicht nur die Filme: Aus einer Sicherung kämen sie
    /// auf einem anderen Gerät ohne die Dateien an.
    @discardableResult
    nonisolated static func ordnerAnlegen(_ ziel: URL = Downloads.ordner) -> Bool {
        do {
            try FileManager.default.createDirectory(at: ziel, withIntermediateDirectories: true)
            #if canImport(Darwin)
            var ordner = ziel
            var werte = URLResourceValues()
            werte.isExcludedFromBackup = true
            try ordner.setResourceValues(werte)
            #endif
            return true
        } catch {
            return false
        }
    }

    private func sitzungHolen() -> URLSession {
        if let sitzung { return sitzung }
        #if canImport(Darwin)
        let aufbau = URLSessionConfiguration.background(withIdentifier: Self.sitzungsKennung)
        #else
        // Nur für die Prüfung von BobcineKit ausserhalb von Apple-Geräten.
        let aufbau = URLSessionConfiguration.default
        #endif
        #if os(iOS)
        // Grosse Dateien lieber dann, wenn das Gerät am Strom und im WLAN
        // hängt — aber nicht so lange warten, dass es nie losgeht.
        aufbau.isDiscretionary = false
        aufbau.sessionSendsLaunchEvents = true
        #endif
        aufbau.allowsCellularAccess = true
        let neu = URLSession(configuration: aufbau, delegate: empfaenger, delegateQueue: nil)
        sitzung = neu
        return neu
    }

    // MARK: Aufträge

    /// Dieselbe Datei liegt schon hier, aber von einem anderen Profil: Der
    /// Katalog kennt jede Datei nur einmal. Dann sagt es die App, statt dass
    /// ein Tipp auf „Laden" nichts tut.
    private func vonAnderemProfil(_ fileId: String, serverId: String, accountId: String) -> Bool {
        guard let da = katalog[fileId], da.serverId != serverId || da.accountId != accountId else { return false }
        meldung = String(localized: "Diesen Titel hat schon ein anderes Profil auf dieses Gerät geladen.", bundle: .bobcineKit, locale: .bobcine)
        return true
    }

    /// Was eine Staffel zum Mitnehmen braucht: je Folge die Datei. Folgen,
    /// die schon hier sind oder gerade laden, und solche ohne Datei fallen weg.
    public func staffelVorbereiten(_ folgen: [Item], client: APIClient, serverId: String,
                                   accountId: String) async throws -> StaffelDownload {
        vorbereiten()
        var offen: [StaffelDownload.Folge] = []
        for folge in folgen {
            try Task.checkCancellation()
            if let da = katalog.fuer(itemId: folge.id, serverId: serverId, accountId: accountId),
               da.zustand != .fehler { continue }
            let info = try await client.downloadInfo(itemId: folge.id)
            guard info.erlaubt else { return StaffelDownload(erlaubt: false, folgen: []) }
            // Mehrere Fassungen: die beste, die hier ohne Server läuft. Das
            // Original geht vor (notfalls umgepackt); sonst die höchste Stufe,
            // die der Server vorbereitet. Ob alles Platz hat, zeigt die Rückfrage.
            let brauchbar = info.dateien.filter { !$0.waehlbar(vorbereiten: info.vorbereiten).isEmpty }
            if let datei = DownloadKatalog.vorschlag(brauchbar, frei: nil),
               let stufe = datei.stufe(vorbereiten: info.vorbereiten) {
                offen.append(StaffelDownload.Folge(item: folge, datei: datei, stufe: stufe,
                                                   moeglich: datei.waehlbar(vorbereiten: info.vorbereiten)))
            }
        }
        return StaffelDownload(erlaubt: true, folgen: offen)
    }

    /// Einen Download beginnen. Gibt false zurück, wenn es ihn schon gibt.
    @discardableResult
    public func laden(item: Item, datei: DownloadDatei, client: APIClient,
                      serverId: String, accountId: String) async -> Bool {
        vorbereiten()
        if vonAnderemProfil(datei.fileId, serverId: serverId, accountId: accountId) { return false }
        if let frei = Self.freierPlatz(), datei.groesse > 0, datei.groesse + katalog.nochNoetig > frei {
            meldung = String(localized: "Auf diesem Gerät ist nicht genug Platz frei.", bundle: .bobcineKit, locale: .bobcine)
            return false
        }
        let eintrag = DownloadEintrag(fileId: datei.fileId, item: item, serverId: serverId,
                                      accountId: accountId, dateiname: datei.dateiname,
                                      groesse: datei.groesse, hoehe: datei.hoehe)
        guard katalog.aufnehmen(eintrag) else { return false }
        speichern()
        Task { await posterSichern(eintrag, client: client) }
        holen(datei.fileId, await client.downloadAnfrage(fileId: datei.fileId))
        return true
    }

    private func holen(_ fileId: String, _ anfrage: URLRequest) {
        anfragen[fileId] = anfrage
        if let url = anfrage.url, Leitung.noetig(url), Vertrauen.festgenagelt(url) {
            // Durch die `Leitung` geht es nur, solange die App läuft: Der
            // Dienst des Systems fände den Port nicht mehr, sobald iOS sie
            // schlafen legt. Bricht es darum ab, setzt `fortsetzen` fort.
            Task { _ = await nochmalImVordergrund(fileId) }
            return
        }
        let auftrag = sitzungHolen().downloadTask(with: anfrage)
        auftrag.taskDescription = fileId
        auftrag.resume()
    }

    /// Scheitert ein Download im Hintergrund, einmal im Vordergrund
    /// versuchen: Der Dienst des Systems, der im Hintergrund lädt, ist nicht
    /// immer zu haben (NSURLErrorBackgroundSession… und „unknown"), während
    /// der Server ganz normal antwortet. Läuft auch das nicht, gilt der Fehler.
    fileprivate func nochmalImVordergrund(_ fileId: String) async -> Bool {
        guard katalog[fileId] != nil, let roh = anfragen.removeValue(forKey: fileId) else { return false }
        let weg = await Leitung.weg(roh.url)
        // Unterdessen gelöscht?
        guard katalog[fileId] != nil else { return true }
        let auftrag = vordergrundHolen(weg).downloadTask(with: weg?.anfrage(roh) ?? roh)
        auftrag.taskDescription = fileId
        auftrag.resume()
        return true
    }

    private func vordergrundHolen(_ weg: Leitung.Weg? = nil) -> URLSession {
        let generation = weg?.generation ?? 0
        if let da = vordergrund[generation] { return da }
        let aufbau = URLSessionConfiguration.default
        weg?.einstellen(aufbau)
        let neu = URLSession(configuration: aufbau, delegate: empfaenger, delegateQueue: nil)
        // Eine durch die Leitung von vorhin findet den Vermittler nicht mehr.
        for (g, alt) in vordergrund where g != 0 && generation != 0 {
            alt.finishTasksAndInvalidate()
            vordergrund[g] = nil
        }
        vordergrund[generation] = neu
        return neu
    }

    /// Wie weit jeder Download beim letzten Abriss war, und wie oft es seither
    /// nicht weiterging.
    @ObservationIgnored private var abrisse: [String: (geladen: Int64, vergeblich: Int)] = [:]
    static let abrisseHoechstens = 4

    /// Im Vordergrund mittendrin abgerissen (die App schlief, das Netz
    /// wechselte): dort weitermachen, wo es aufhörte — solange es dabei
    /// vorangeht. false: der Fehler gilt.
    fileprivate func fortsetzen(_ fileId: String, _ rest: Data, von ursprung: URL?) -> Bool {
        guard let e = katalog[fileId] else { return true }
        let alt = abrisse[fileId]
        let vergeblich = (alt.map { e.geladen > $0.geladen } ?? true) ? 0 : (alt?.vergeblich ?? 0) + 1
        guard vergeblich < Self.abrisseHoechstens else { abrisse[fileId] = nil; return false }
        abrisse[fileId] = (e.geladen, vergeblich)
        Task {
            try? await Task.sleep(for: .seconds(1 + 3 * vergeblich))
            let weg = await Leitung.weg(ursprung)
            guard katalog[fileId] != nil else { return }
            let auftrag = vordergrundHolen(weg).downloadTask(withResumeData: rest)
            auftrag.taskDescription = fileId
            auftrag.resume()
        }
        return true
    }

    /// Einen gescheiterten Download noch einmal versuchen — dieselbe Datei,
    /// dieselbe Stufe. false: ging nicht, der Grund steht in `meldung`.
    @discardableResult
    public func erneut(_ e: DownloadEintrag, client: APIClient) async -> Bool {
        do {
            let info = try await client.downloadInfo(itemId: e.item.id)
            guard info.erlaubt, let datei = info.dateien.first(where: { $0.fileId == e.fileId }) ?? info.dateien.first,
                  // Dieselbe Stufe; gibt es sie nicht mehr, die beste, die hier läuft.
                  let stufe = datei.stufe(wunsch: e.stufe, vorbereiten: info.vorbereiten) else {
                meldung = String(localized: "Diesen Titel gibt der Server gerade nicht zum Laden frei.", bundle: .bobcineKit, locale: .bobcine)
                return false
            }
            // Liegt der Titel jetzt in einer anderen Datei, gilt der alte
            // Eintrag nicht mehr.
            if datei.fileId != e.fileId { loeschen(e.fileId) }
            return await bestellen(item: e.item, datei: datei, stufe: stufe, dringend: e.dringend ?? true,
                                   client: client, serverId: e.serverId, accountId: e.accountId)
        } catch {
            meldung = (error as? LocalizedError)?.errorDescription ?? error.localizedDescription
            return false
        }
    }

    /// Eine kleinere Stufe beim Server bestellen. Die Datei kommt, sobald
    /// der Server fertig ist und `nachsehen` es merkt. false bei einem Fehler
    /// (dann steht er in `meldung`) oder wenn es den Download schon gibt.
    @discardableResult
    public func bestellen(item: Item, datei: DownloadDatei, stufe: DownloadStufe, dringend: Bool,
                          client: APIClient, serverId: String, accountId: String) async -> Bool {
        if stufe.istOriginal {
            return await laden(item: item, datei: datei, client: client, serverId: serverId, accountId: accountId)
        }
        vorbereiten()
        if vonAnderemProfil(datei.fileId, serverId: serverId, accountId: accountId) { return false }
        if let frei = Self.freierPlatz(), stufe.erwartet > 0, stufe.erwartet + katalog.nochNoetig > frei {
            meldung = String(localized: "Auf diesem Gerät ist nicht genug Platz frei.", bundle: .bobcineKit, locale: .bobcine)
            return false
        }
        let auftrag: DownloadAuftrag
        do {
            auftrag = try await client.downloadBestellen(fileId: datei.fileId, stufe: stufe.id, dringend: dringend)
        } catch {
            meldung = (error as? LocalizedError)?.errorDescription ?? error.localizedDescription
            return false
        }
        var eintrag = DownloadEintrag(fileId: datei.fileId, item: item, serverId: serverId,
                                      accountId: accountId, dateiname: auftrag.dateiname,
                                      groesse: auftrag.groesse, hoehe: stufe.hoehe)
        eintrag.auftragId = auftrag.id
        eintrag.stufe = stufe.id
        eintrag.dringend = dringend
        eintrag.zustand = .vorbereitung
        eintrag.vorbereitet = auftrag.zustand == .laeuft ? auftrag.prozent : nil
        guard katalog.aufnehmen(eintrag) else { return false }
        speichern()
        Task { await posterSichern(eintrag, client: client) }
        await nachsehen(client: client, serverId: serverId, accountId: accountId)
        return true
    }

    /// Beim Server nachfragen, wie weit die vorbereiteten Downloads sind.
    /// Fertige werden geladen, geladene beim Server weggeräumt. Aufgerufen,
    /// solange eine Ansicht mit Downloads offen ist, und beim Öffnen der App
    /// — nie im Hintergrund: Der Server hält fertige Dateien drei Tage bereit.
    public func nachsehen(client: APIClient, serverId: String, accountId: String) async {
        vorbereiten()
        for e in katalog.offeneAuftraege(serverId: serverId, accountId: accountId) {
            guard let id = e.auftragId else { continue }
            if e.zustand == .fertig {
                // Geladen: die Datei beim Server wegräumen.
                if (try? await client.downloadAuftragLoeschen(id: id)) != nil { katalog.auftragErledigt(e.fileId) }
                continue
            }
            if e.zustand == .fehler { continue }
            let auftrag: DownloadAuftrag?
            do {
                auftrag = try await client.downloadAuftrag(id: id)
            } catch {
                break // kein Netz — später noch einmal
            }
            guard let auftrag else {
                katalog.gescheitert(e.fileId, fehler: String(localized: "Der Server hat den vorbereiteten Download nicht mehr. Bitte noch einmal laden.", bundle: .bobcineKit, locale: .bobcine))
                katalog.auftragErledigt(e.fileId)
                continue
            }
            switch auftrag.zustand {
            case .wartet:
                katalog.vorbereitung(e.fileId, prozent: nil)
            case .laeuft:
                katalog.vorbereitung(e.fileId, prozent: auftrag.prozent)
            case .fehler:
                katalog.gescheitert(e.fileId, fehler: String(localized: "Das Vorbereiten auf dem Server hat nicht geklappt.", bundle: .bobcineKit, locale: .bobcine))
            case .fertig:
                guard let anfrage = await client.vorbereitetAnfrage(auftrag) else { continue }
                katalog.vorbereitet(e.fileId)
                holen(e.fileId, anfrage)
            }
        }
        speichern()
    }

    /// Abbrechen oder löschen — die Datei ist danach weg. Mit `client` wird
    /// auch ein vorbereiteter Auftrag beim Server abgebrochen.
    public func loeschen(_ fileId: String, client: APIClient) {
        if let id = katalog[fileId]?.auftragId {
            Task { try? await client.downloadAuftragLoeschen(id: id) }
        }
        loeschen(fileId)
    }

    /// Alles, was für ein Konto auf diesem Gerät liegt, weg — nachdem es
    /// sich selbst gelöscht hat. Geladene Filme eines Kontos, das es nicht
    /// mehr gibt, liessen sich nie mehr abspielen und belegten nur Platz.
    public func kontoEntfernen(serverId: String, accountId: String) {
        vorbereiten()
        let weg = katalog.eintraege.filter { $0.serverId == serverId && $0.accountId == accountId }
        for e in weg { loeschen(e.fileId) }
    }

    /// Alles von einem Server, der von diesem Gerät entfernt wird. Wer ihn
    /// wieder hinzufügt, bekommt einen neuen Eintrag — zu den alten Dateien
    /// führte kein Weg mehr, sie belegten nur Platz.
    public func serverEntfernen(serverId: String) {
        katalogLesen()
        for e in katalog.eintraege where e.serverId == serverId { loeschen(e.fileId) }
    }

    /// Abbrechen oder löschen — die Datei ist danach weg.
    public func loeschen(_ fileId: String) {
        vorbereiten()
        if let e = katalog[fileId], let name = e.lokalerName {
            try? FileManager.default.removeItem(at: Self.ordner.appendingPathComponent(name))
        }
        try? FileManager.default.removeItem(at: Self.posterDatei(fileId))
        anfragen[fileId] = nil
        abrisse[fileId] = nil
        for s in [sitzung] + vordergrund.values.map(Optional.some) {
            s?.getAllTasks { auftraege in
                for a in auftraege where a.taskDescription == fileId { a.cancel() }
            }
        }
        katalog.entfernen(fileId)
        speichern()
    }

    // MARK: Offline-Stand

    /// Was `Playback` offline meldet, landet hier.
    public func standMelden(itemId: String, position: Double, dauer: Double) {
        katalog.standOffline(itemId, position: position, dauer: dauer)
        speichern()
    }

    /// Der Stand für `Playback.startOffline`.
    public var offlineMelder: Playback.Offline {
        Playback.Offline { [weak self] itemId, position, dauer in
            self?.standMelden(itemId: itemId, position: position, dauer: dauer)
        }
    }

    /// Den offline entstandenen Stand an den Server — für dieses Profil
    /// auf diesem Server. Was nicht klappt, bleibt für das nächste Mal.
    public func nachreichen(client: APIClient, serverId: String, accountId: String) async {
        vorbereiten()
        for e in katalog.offeneStaende(serverId: serverId, accountId: accountId) {
            do {
                try await client.saveProgress(itemId: e.item.id, position: e.stand, duration: e.dauer)
                if e.dauer > 0, e.stand / e.dauer >= Playback.finishedAt {
                    try? await client.markFinished(e.item.id)
                }
                katalog.standGemeldet(e.item.id, position: e.stand)
            } catch {
                // Server weg oder Anmeldung ungültig: später nochmals.
                break
            }
        }
        speichern()
    }

    /// Ob das Profil den Titel noch sehen darf — für die Zeit ohne Server.
    func sperren(_ fileId: String, _ gesperrt: Bool) {
        guard let da = katalog[fileId], (da.gesperrt ?? false) != gesperrt else { return }
        katalog.sperre(fileId, gesperrt)
        speichern()
    }

    // MARK: Vom Empfänger

    fileprivate func fortschritt(_ fileId: String, geladen: Int64) {
        guard katalog[fileId] != nil else { return }
        katalog.fortschritt(fileId, geladen: geladen)
        // Nicht bei jedem Häppchen auf die Platte — der Balken reicht.
    }

    fileprivate func fertig(_ fileId: String, lokalerName: String, groesse: Int64?) {
        guard katalog[fileId] != nil else {
            // Inzwischen gelöscht: die Datei gehört niemandem.
            try? FileManager.default.removeItem(at: Self.ordner.appendingPathComponent(lokalerName))
            return
        }
        anfragen[fileId] = nil
        abrisse[fileId] = nil
        katalog.fertig(fileId, lokalerName: lokalerName, groesse: groesse)
        speichern()
    }

    fileprivate func gescheitert(_ fileId: String, fehler: String) {
        guard let e = katalog[fileId], e.zustand != .fertig else { return }
        katalog.gescheitert(fileId, fehler: fehler)
        speichern()
    }

    /// Der Reihe nach, abseits des Hauptfadens: Zwei lose Aufgaben überholten
    /// sich, und der ältere Stand gewann — Gelöschtes kam nach dem nächsten
    /// Start wieder, Fertiges galt als unfertig.
    private nonisolated static let schreiber = DispatchQueue(label: "org.bobcine.downloads.katalog", qos: .utility)

    private func speichern() {
        Self.schreiben(katalog, nach: Self.katalogDatei)
    }

    nonisolated static func schreiben(_ k: DownloadKatalog, nach ziel: URL) {
        schreiber.async {
            ordnerAnlegen(ziel.deletingLastPathComponent())
            if let daten = try? JSONEncoder().encode(k) {
                try? daten.write(to: ziel, options: .atomic)
            }
        }
    }

    /// Warten, bis alles Geschriebene auf der Platte ist (für die Tests).
    nonisolated static func schreibenAbwarten() { schreiber.sync {} }

    /// „7.9 GB" — wie überall in Bobcine, in der Schreibweise der Sprache.
    public nonisolated static func groesseText(_ bytes: Int64) -> String {
        Fassungen.groesse(bytes) ?? "0 MB" // sprache: fest
    }
}

/// Der Empfänger der Hintergrund-Sitzung. Er läuft nicht auf dem
/// Hauptfaden; eine fertige Datei muss er sofort verschieben — das System
/// löscht sie, sobald diese Methode zurückkehrt.
final class DownloadEmpfaenger: NSObject, URLSessionDownloadDelegate, @unchecked Sendable {
    /// Gesetzt von `Downloads.vorbereiten`, vor dem ersten Auftrag.
    weak var downloads: Downloads?

    func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask,
                    didFinishDownloadingTo location: URL) {
        guard let fileId = downloadTask.taskDescription else { return }
        let status = (downloadTask.response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200...299).contains(status) else {
            let text = Self.fehlerText(status: status, datei: location)
            Task { @MainActor [ziel = downloads] in ziel?.gescheitert(fileId, fehler: text) }
            return
        }
        let name = DownloadKatalog.lokalerName(
            fileId: fileId,
            dateiname: downloadTask.response?.suggestedFilename ?? downloadTask.originalRequest?.url?.lastPathComponent ?? "")
        let ziel = Downloads.ordner.appendingPathComponent(name)
        do {
            Downloads.ordnerAnlegen()
            try? FileManager.default.removeItem(at: ziel)
            try FileManager.default.moveItem(at: location, to: ziel)
            #if canImport(Darwin)
            var ziel2 = ziel
            var werte = URLResourceValues()
            werte.isExcludedFromBackup = true
            try? ziel2.setResourceValues(werte)
            #endif
            let groesse = (try? FileManager.default.attributesOfItem(atPath: ziel.path)[.size] as? NSNumber)?.int64Value
            Task { @MainActor [ziel = downloads] in ziel?.fertig(fileId, lokalerName: name, groesse: groesse) }
        } catch {
            let text = error.localizedDescription
            Task { @MainActor [ziel = downloads] in ziel?.gescheitert(fileId, fehler: text) }
        }
    }

    /// Von unterwegs: das selbst ausgestellte Zertifikat des Servers gegen
    /// seinen Fingerabdruck prüfen (`Vertrauen`), sonst wie üblich.
    func urlSession(_ session: URLSession, didReceive challenge: URLAuthenticationChallenge,
                    completionHandler: @escaping @Sendable (URLSession.AuthChallengeDisposition,
                                                            URLCredential?) -> Void) {
        let (art, ausweis) = Vertrauen.antwort(auf: challenge)
        completionHandler(art, ausweis)
    }

    func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask,
                    didWriteData bytesWritten: Int64, totalBytesWritten: Int64,
                    totalBytesExpectedToWrite: Int64) {
        guard let fileId = downloadTask.taskDescription else { return }
        Task { @MainActor [ziel = downloads] in ziel?.fortschritt(fileId, geladen: totalBytesWritten) }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
        guard let error, let fileId = task.taskDescription else { return }
        if APIClient.istAbbruch(error) {
            // Abgebrochen heisst meist: gelöscht — dann gibt es nichts zu
            // melden. Bricht das System ab (App von Hand beendet,
            // Hintergrund-Aktualisierung aus), nennt es einen Grund.
            guard Self.vomSystemAbgebrochen(error) else { return }
            Task { @MainActor [ziel = downloads] in ziel?.gescheitert(fileId, fehler: Downloads.unterbrochen) }
            return
        }
        var text = BobcineError.unreachable(error).errorDescription ?? error.localizedDescription
        // Die Kennung dazu: „nicht erreichbar" allein sagt bei einem Dienst
        // des Systems nicht, woran es lag.
        if let nr = (error as? URLError)?.errorCode { text += " (\(nr))" }
        let warHintergrund = session.configuration.identifier != nil
        let rest = warHintergrund ? nil : Self.rest(error)
        let von = task.originalRequest?.url.map(Leitung.echt)
        Task { @MainActor [ziel = downloads, text] in
            if warHintergrund, await ziel?.nochmalImVordergrund(fileId) == true { return }
            if let rest, ziel?.fortsetzen(fileId, rest, von: von) == true { return }
            ziel?.gescheitert(fileId, fehler: text)
        }
    }

    /// Womit das System einen abgerissenen Download fortsetzt, wenn der
    /// Server es kann.
    private static func rest(_ error: any Error) -> Data? {
        #if canImport(Darwin)
        return (error as NSError).userInfo[NSURLSessionDownloadTaskResumeData] as? Data
        #else
        return nil
        #endif
    }

    static func vomSystemAbgebrochen(_ error: any Error) -> Bool {
        #if canImport(Darwin)
        return (error as NSError).userInfo[NSURLErrorBackgroundTaskCancelledReasonKey] != nil
        #else
        return false
        #endif
    }

    /// Was der Server statt der Datei schickte: seine Meldung, übersetzt
    /// nach der festen Kennung, wenn es eine gibt.
    static func fehlerText(status: Int, datei: URL) -> String {
        struct Rumpf: Decodable { let error: String?; let code: String? }
        let rumpf = (try? Data(contentsOf: datei)).flatMap { try? JSONDecoder().decode(Rumpf.self, from: $0) }
        if let code = rumpf?.code, APIClient.bekannteCodes.contains(code) {
            return BobcineError.abgelehnt(code: code, meldung: rumpf?.error ?? "", status: status)
                .errorDescription ?? ""
        }
        if let text = rumpf?.error, !text.isEmpty { return text }
        return String(localized: "Der Download hat nicht geklappt.", bundle: .bobcineKit, locale: .bobcine)
    }
}
