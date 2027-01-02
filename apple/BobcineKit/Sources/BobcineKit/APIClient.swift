// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation

/// Alles, was die Apps vom Server wissen, geht durch diese Klasse.
///
/// Sie kennt genau einen Server und genau ein Token. Wechselt das Profil,
/// wechselt das Token — mehr Zustand gibt es hier nicht.
public actor APIClient {
    public private(set) var baseURL: URL
    public private(set) var token: String?

    /// Das Entsperr-Token der Verwaltung. Nur im Speicher, nie
    /// im Schlüsselbund: wer die App neu startet, entsperrt neu — so ist
    /// die Sperre gemeint. Es geht als `X-Lumen-Admin` an jede
    /// Verwaltungs-Anfrage mit; der Server verlängert es bei jeder.
    public private(set) var adminToken: String?

    /// Der Medienschlüssel: was in Bild-, Video- und Untertiteladressen
    /// steht, statt des Tokens. Ein Player kann keine Kopfzeile mitschicken,
    /// und eine Adresse landet im Protokoll jedes Reverse-Proxys davor —
    /// das Token darf darum nie in einer Adresse stehen. Der Schlüssel
    /// öffnet nur Medien, läuft ab und führt zu niemandem.
    ///
    /// Nur im Speicher, nie im Schlüsselbund: Der Server vergisst ihn bei
    /// jedem Neustart ohnehin, und nach einem Start der App holt die
    /// Sitzung einen frischen.
    public private(set) var medienSchluessel: String?
    /// Bis wann er nach unserer Rechnung sicher gilt. Der Server verlängert
    /// ihn bei jeder Benutzung (bis zu 48 Stunden) — hier steht also eher
    /// zu wenig als zu viel, und das ist die richtige Seite zum Irren.
    public private(set) var medienSchluesselBis: Date?
    /// Der Bildschlüssel (`bildKey` aus /me/media-key): gilt nur für Bilder
    /// und bleibt eine Woche lang derselbe — auch über einen Neustart des
    /// Servers. Mit ihm behalten Poster dieselbe Adresse, und der
    /// Zwischenspeicher des Geräts (URLCache) liefert sie beim nächsten
    /// Öffnen, statt alle neu zu laden. Vorher trug jede Bildadresse den
    /// Medienschlüssel, der mit jedem Abruf wechselt. Ein älterer Server
    /// schickt keinen; dann gilt der Medienschlüssel wie bisher.
    public private(set) var bildSchluessel: String?
    private var bildSchluesselBis: Date?
    /// Ein Abruf, der gerade läuft. Viele Bilder zugleich sollen nicht
    /// viele Schlüssel holen.
    private var schluesselAbruf: Task<Void, Error>?

    /// Wird gerufen, wenn der Server das Token mitten in der Sitzung
    /// zurückweist (401) — etwa nach „Überall abmelden" auf einem anderen
    /// Gerät. Die Sitzung wechselt dann zur Anmeldung, statt jede Ansicht
    /// einzeln „Die Anmeldung gilt nicht mehr" sagen zu lassen.
    private var beiAbmeldung: (@Sendable () -> Void)?

    public func setAbmeldeHandler(_ handler: (@Sendable () -> Void)?) {
        beiAbmeldung = handler
    }

    /// Unter dieser Restzeit holt die App einen neuen Schlüssel. Eine
    /// Stunde reicht für alles, was ohne Wiedergabe-Start lädt; vor jeder
    /// Wiedergabe wird ohnehin neu geholt.
    public static let schluesselVorlauf: TimeInterval = 3600

    /// Die laufende Frage, ob der Server da ist (`istDa`) — eine für alle.
    var pruefung: Task<Bool, Never>?
    private var probenLeitung: URLSession?

    /// Ob die letzte Anfrage eine Antwort bekam. Meldet nur den Wechsel.
    private var antwortete: Bool?
    private var beiErreichbarkeit: (@Sendable (Bool) -> Void)?

    /// Erfährt, wenn der Server aufhört zu antworten (false) und wenn er es
    /// wieder tut (true).
    public func setErreichbarkeit(_ handler: (@Sendable (Bool) -> Void)?) {
        beiErreichbarkeit = handler
    }

    func erreichbarkeitMelden(_ da: Bool) {
        guard antwortete != da else { return }
        antwortete = da
        beiErreichbarkeit?(da)
    }

    /// Die nächsten Anfragen gehen über neue Verbindungen. Nach einem
    /// Netzwechsel hingen sie sonst nacheinander an jeder der offenen, die
    /// inzwischen tot sind, bis zu ihrer Frist.
    /// Eine neue Sitzung, nicht `flush`: Über HTTP/2 teilen sich alle
    /// Anfragen eine Verbindung, und solange daran noch etwas wartet, hält
    /// die alte Sitzung an ihr fest.
    func neueVerbindungen() {
        let alt = session
        session = URLSession(configuration: alt.configuration, delegate: alt.delegate, delegateQueue: nil)
        if eigeneSitzung { alt.finishTasksAndInvalidate() }
        eigeneSitzung = true
        Leitung.neueVerbindungen()
    }
    /// `session` stammt von `neueVerbindungen` und gehört nur diesem Client.
    private var eigeneSitzung = false

    /// Eine eigene Sitzung für `istDa`, mit derselben Prüfung des
    /// Zertifikats wie die gewöhnliche.
    func probenSitzung() -> URLSession {
        if let probenLeitung { return probenLeitung }
        // Die gewöhnliche Sitzung ist `.shared`, oder in Tests eine mit
        // Attrappe — deren Aufbau gilt auch hier.
        let aufbau = session.configuration
        aufbau.urlCache = nil
        aufbau.waitsForConnectivity = false
        let neu = URLSession(configuration: aufbau, delegate: session.delegate, delegateQueue: nil)
        probenLeitung = neu
        return neu
    }

    private var session: URLSession
    /// Die Sitzung ohne festgenageltes Zertifikat — die gewöhnliche Prüfung
    /// des Systems (in Tests eine mit Attrappe).
    private let grundSession: URLSession
    private let decoder: JSONDecoder
    private let encoder: JSONEncoder

    /// Die Kopfzeile, in der das Entsperr-Token reist — derselbe Name wie
    /// `kopfVerwaltung` im Server.
    public static let adminHeader = "X-Lumen-Admin"

    /// Die Kopfzeile, in der die Bestätigung reist — derselbe Name wie
    /// `kopfBestaetigung` im Server. Rechte ändern (Gruppen, Grenzen eines
    /// Kontos) verlangt PIN, Passwort oder Code noch einmal.
    public static let bestaetigungHeader = "X-Lumen-Bestaetigung"

    /// Der Code für die Bestätigung, solange eine Anfrage ihn braucht.
    /// An die laufende Aufgabe gebunden statt an den Client: so geht er
    /// genau mit der Anfrage mit, die nach ihm gefragt hat, und mit keiner
    /// anderen, die zufällig gleichzeitig läuft. `Session.verwaltet` setzt
    /// ihn, wenn der Server „bestaetigen" sagt, und wiederholt die Anfrage.
    public static let bestaetigung = TaskLocal<String?>(wrappedValue: nil)

    public init(baseURL: URL, token: String? = nil, session: URLSession = .shared) {
        self.baseURL = baseURL
        self.token = token
        self.session = session
        self.grundSession = session
        self.decoder = JSONDecoder.bobcine
        self.encoder = JSONEncoder()
    }

    /// Eine Adresse, an die gerade kein Token geht: die zu Hause eines
    /// Servers, der sie schon einmal bewiesen hat (`Aussenweg.heimPflicht`),
    /// solange der Beweis in diesem Netz noch aussteht. Nach einem
    /// Netzwechsel (ein fremdes WLAN mit derselben Adresse) liefen Bilder
    /// und Listen sonst weiter mit dem Token dorthin, bis die Wahl des Wegs
    /// fertig ist. Solche Anfragen scheitern sofort als „nicht erreichbar",
    /// ohne etwas zu senden. Ausserhalb des Actors lesbar und setzbar, damit
    /// die Sitzung sie beim Netzwechsel sofort setzen kann.
    public nonisolated var zurueckgehalten: URL? { halt.adresse }
    private let halt = Halt()

    /// Siehe `zurueckgehalten`. Eine neue Adresse vergisst auch den
    /// Medien- und den Bildschlüssel — sie gingen sonst in Adressen dorthin.
    public nonisolated func zurueckhalten(_ adresse: URL?) {
        guard halt.setzen(adresse), let gehalten = halt.adresse else { return }
        Task { await self.schluesselVergessen(wennGehalten: gehalten) }
    }

    /// Die Schlüssel vergessen — nur, wenn die Adresse noch zurückgehalten
    /// wird (sonst kam der Beweis schon, und ein neuer Schlüssel gilt).
    private func schluesselVergessen(wennGehalten adresse: URL) {
        if halt.adresse == adresse { schluesselVergessen() }
    }

    /// Hält `zurueckgehalten` — unter einem Schloss, weil sie ohne den
    /// Actor gesetzt wird.
    private final class Halt: @unchecked Sendable {
        private let lock = NSLock()
        private var wert: URL?
        var adresse: URL? {
            lock.lock(); defer { lock.unlock() }
            return wert
        }
        /// Setzt und sagt, ob es eine neue, gesetzte Adresse war.
        func setzen(_ neu: URL?) -> Bool {
            lock.lock(); defer { lock.unlock() }
            let vorher = wert
            wert = neu.map(Aussenweg.ohneSchraegstrich)
            return wert != nil && wert != vorher
        }
    }

    /// Ein neues Anmelde-Token heisst eine andere Person — oder niemand.
    /// Das Entsperr-Token der vorigen fällt damit weg.
    public func setToken(_ value: String?) {
        token = value
        adminToken = nil
        schluesselVergessen()
    }
    /// Ein anderer Server kennt den Schlüssel des einen nicht.
    public func setBaseURL(_ value: URL) {
        if value != baseURL { schluesselVergessen() }
        baseURL = value
    }
    public func setAdminToken(_ value: String?) { adminToken = value }

    /// Das Zertifikat des Servers festnageln.
    ///
    /// Von unterwegs läuft alles über TLS, und ein Heimserver stellt sein
    /// Zertifikat meist selbst aus — dem traut kein Gerät von sich aus.
    /// Statt die Prüfung abzuschalten wird genau eines zugelassen; den
    /// Fingerabdruck zeigt der Server in der Verwaltung an.
    ///
    /// nil heisst: zurück zur gewöhnlichen Prüfung des Systems.
    public func pinnen(_ fingerabdruck: String?) {
        // Bilder, Film und Downloads laden nicht über diesen Client; sie
        // fragen bei `Vertrauen` nach, welches Zertifikat hier gilt.
        Vertrauen.setzen(fingerabdruck, fuer: baseURL)
        // Die Sitzung der Proben hat ihren Prüfer vom Fingerabdruck von vorher.
        probenLeitung?.finishTasksAndInvalidate()
        probenLeitung = nil
        guard let sauber = Pinnen.saubern(fingerabdruck) else {
            session = grundSession
            eigeneSitzung = false
            return
        }
        let aufbau = URLSessionConfiguration.ephemeral
        aufbau.waitsForConnectivity = false
        eigeneSitzung = false
        session = URLSession(configuration: aufbau,
                             delegate: Zertifikatspruefer(erwartet: sauber),
                             delegateQueue: nil)
    }

    // MARK: - Medienschlüssel

    /// Für Tests: einen Bildschlüssel von Hand setzen.
    public func setBildSchluessel(_ key: String?, gueltigBis: Date? = nil) {
        bildSchluessel = key
        bildSchluesselBis = key == nil ? nil : (gueltigBis ?? Date().addingTimeInterval(7 * 24 * 3600))
    }

    /// Für Tests und für die Sitzung: einen Schlüssel von Hand setzen.
    public func setMedienSchluessel(_ key: String?, gueltigBis: Date? = nil) {
        medienSchluessel = key
        medienSchluesselBis = key == nil ? nil : (gueltigBis ?? Date().addingTimeInterval(6 * 3600))
    }

    private func schluesselVergessen() {
        medienSchluessel = nil
        medienSchluesselBis = nil
        bildSchluessel = nil
        bildSchluesselBis = nil
        schluesselAbruf = nil
    }

    /// Ob der Schlüssel fehlt oder in weniger als einer Stunde abläuft.
    public var medienSchluesselBaldFaellig: Bool {
        guard medienSchluessel != nil, let bis = medienSchluesselBis else { return true }
        return bis.timeIntervalSinceNow < Self.schluesselVorlauf
    }

    /// Den Medienschlüssel holen, wenn keiner da ist oder er bald abläuft —
    /// mit `erzwingen` in jedem Fall. Ohne Token gibt es keinen.
    ///
    /// Vor jeder Wiedergabe mit `erzwingen`: Ein Film dauert Stunden, und
    /// der Schlüssel in der Adresse, die AVPlayer bekommt, muss bis zum
    /// letzten Segment halten. Der Server verlängert ihn mit jedem Segment.
    public func medienSchluesselHolen(erzwingen: Bool = false) async throws {
        guard let tokenJetzt = token, !tokenJetzt.isEmpty else {
            schluesselVergessen()
            return
        }
        if !erzwingen, !medienSchluesselBaldFaellig { return }
        // Läuft schon ein Abruf, ist dessen Ergebnis frisch genug — auch
        // für den, der erzwingen wollte.
        if let laufend = schluesselAbruf {
            try await laufend.value
            return
        }
        let abruf = Task { () async throws -> Void in
            let antwort: Medienschluessel = try await self.get("/me/media-key")
            self.schluesselUebernehmen(antwort, fuer: tokenJetzt)
        }
        schluesselAbruf = abruf
        defer { if schluesselAbruf == abruf { schluesselAbruf = nil } }
        try await abruf.value
    }

    /// Nur übernehmen, wenn das Token noch dasselbe ist: Wer sich während
    /// des Abrufs abgemeldet hat, soll keinen Schlüssel der vorigen Person
    /// behalten.
    private func schluesselUebernehmen(_ antwort: Medienschluessel, fuer tokenBeimAbruf: String) {
        guard token == tokenBeimAbruf, !antwort.key.isEmpty else { return }
        medienSchluessel = antwort.key
        // Mit der eigenen Uhr rechnen, nicht mit `gueltigBis`: Die Uhr des
        // NAS und die des Geräts gehen selten gleich.
        let sek = antwort.gueltigSek > 0 ? antwort.gueltigSek : 6 * 3600
        medienSchluesselBis = Date().addingTimeInterval(TimeInterval(sek))
        if let bild = antwort.bildKey, !bild.isEmpty, let bildSek = antwort.bildGueltigSek, bildSek > 0 {
            bildSchluessel = bild
            bildSchluesselBis = Date().addingTimeInterval(TimeInterval(bildSek))
        }
    }

    /// Läuft der Schlüssel bald ab, holt das einen neuen im Hintergrund.
    /// Für die Adressen, die gleich gebraucht werden, gilt der alte noch.
    private func schluesselNachsehen() {
        guard token != nil, schluesselAbruf == nil, medienSchluesselBaldFaellig else { return }
        Task { try? await self.medienSchluesselHolen() }
    }

    /// Eine Medienadresse hat nicht geladen. War es ein abgelaufener
    /// Schlüssel (401 — etwa nach einem Neustart des Servers), gibt es
    /// einmal einen neuen und dieselbe Adresse mit ihm; sonst nil (ein Bild,
    /// das es nicht gibt, bleibt weg, ohne dass dafür Schlüssel geholt
    /// werden).
    ///
    /// Nachgesehen wird mit HEAD: Der Server beantwortet es auf denselben
    /// Wegen, aber ohne das Bild noch einmal zu schicken.
    public func nachFehlschlag(_ adresse: URL) async -> URL? {
        guard token != nil,
              let teile = URLComponents(url: adresse, resolvingAgainstBaseURL: false),
              let alt = teile.queryItems?.first(where: { $0.name == "key" })?.value
        else { return nil }
        // Gebaut, als die App noch über die andere Adresse desselben Servers
        // sprach (zu Hause ↔ von aussen, nach einem Netzwechsel): dieselbe
        // Adresse über die jetzige — die alte trägt nicht mehr.
        if let neu = Self.ueberJetzigeAdresse(teile, basis: baseURL) { return neu }
        let bild = Self.istBildWeg(teile.path)
        // Hat inzwischen schon jemand einen neuen geholt, reicht der.
        if let neu = bild ? gueltigerBildSchluessel ?? medienSchluessel : medienSchluessel, neu != alt {
            return Self.tauscheSchluessel(in: teile, gegen: neu)
        }
        var probe = URLRequest(url: adresse)
        probe.httpMethod = "HEAD"
        guard let ergebnis = try? await Leitung.laden(probe, ueber: session),
              (ergebnis.1 as? HTTPURLResponse)?.statusCode == 401
        else { return nil }
        do {
            try await medienSchluesselHolen(erzwingen: true)
        } catch {
            return nil
        }
        guard let neu = bild ? gueltigerBildSchluessel ?? medienSchluessel : medienSchluessel, neu != alt
        else { return nil }
        return Self.tauscheSchluessel(in: teile, gegen: neu)
    }

    /// Eine Medienadresse unter einer anderen Gegenstelle als `basis` —
    /// auf `basis` umgeschrieben (Schema, Name, Port), sonst nil. Nur für
    /// Adressen ohne eigenen Pfadvorsatz, wie sie dieser Client baut.
    static func ueberJetzigeAdresse(_ teile: URLComponents, basis: URL) -> URL? {
        guard let jetzt = URLComponents(url: basis, resolvingAgainstBaseURL: false),
              jetzt.path.isEmpty || jetzt.path == "/",
              teile.path.hasPrefix("/api/v1/"),
              jetzt.scheme?.lowercased() != teile.scheme?.lowercased()
                || jetzt.host?.lowercased() != teile.host?.lowercased()
                || jetzt.port != teile.port
        else { return nil }
        var neu = teile
        neu.scheme = jetzt.scheme
        neu.host = jetzt.host
        neu.port = jetzt.port
        return neu.url
    }

    /// Wege, auf denen der Bildschlüssel gilt — wie `bildWeg` im Server. Die
    /// Poster von Wünschen gehören nicht dazu: Dort nimmt der Server nur den
    /// Medienschlüssel an, mit dem Bildschlüssel blieben sie leer (401).
    static func istBildWeg(_ pfad: String) -> Bool {
        pfad.contains("/api/v1/art/") || pfad.contains("/api/v1/avatar/")
            || (pfad.contains("/api/v1/collections/") && pfad.contains("/fehlend/") && pfad.hasSuffix("/poster"))
            || (pfad.contains("/api/v1/persons/") && pfad.hasSuffix("/bild"))
    }

    /// Der Bildschlüssel, solange er noch mindestens eine Stunde gilt.
    private var gueltigerBildSchluessel: String? {
        guard let bildSchluessel, let bis = bildSchluesselBis,
              bis.timeIntervalSinceNow > Self.schluesselVorlauf else { return nil }
        return bildSchluessel
    }

    /// Die Abfrage für eine Bildadresse: der Bildschlüssel, wenn es einen
    /// gibt, sonst der Medienschlüssel.
    private func mitBildSchluessel(_ query: [String: String] = [:]) -> [String: String]? {
        schluesselNachsehen()
        guard let key = gueltigerBildSchluessel else { return mitSchluessel(query) }
        var q = query
        q["key"] = key
        return q
    }

    private static func tauscheSchluessel(in teile: URLComponents, gegen neu: String) -> URL? {
        var teile = teile
        teile.queryItems = teile.queryItems?.map {
            $0.name == "key" ? URLQueryItem(name: "key", value: neu) : $0
        }
        return teile.url
    }

    /// Die Abfrage für eine Medienadresse: der Schlüssel, nie das Token.
    private func mitSchluessel(_ query: [String: String] = [:]) -> [String: String]? {
        // Auch wenn noch keiner da ist (der erste Abruf scheiterte etwa,
        // weil das Netz kurz weg war): dann kommt er für die nächsten.
        schluesselNachsehen()
        guard let key = medienSchluessel else { return nil }
        var q = query
        q["key"] = key
        return q
    }

    // MARK: - Grundlage

    func url(_ path: String, _ query: [String: String] = [:], basis: URL? = nil) -> URL {
        var comps = URLComponents(
            url: (basis ?? baseURL).appendingPathComponent("api/v1"), resolvingAgainstBaseURL: false)!
        // Ein Pfad mit „%" ist schon kodiert (`pfadTeil`) — etwa ein Name
        // mit Schrägstrich wie „AC/DC", der sonst zwei Pfadteile ergäbe.
        // Alle anderen Pfade bestehen aus Kennungen und bleiben, wie sie sind.
        if path.contains("%") {
            comps.percentEncodedPath = comps.percentEncodedPath + path
        } else {
            comps.path = comps.path + path
        }
        if !query.isEmpty {
            comps.queryItems = query
                .sorted { $0.key < $1.key }
                .map { URLQueryItem(name: $0.key, value: $0.value) }
        }
        return comps.url!
    }

    /// Ein WebSocket über dieselbe Verbindung wie alle Anfragen — samt
    /// festgenageltem Zertifikat. Für „Gemeinsam schauen" (Zusammen.swift).
    func webSocket(_ path: String, _ query: [String: String] = [:]) async -> URLSessionWebSocketTask {
        var comps = URLComponents(url: url(path, query), resolvingAgainstBaseURL: false)!
        comps.scheme = comps.scheme == "https" ? "wss" : "ws"  // sprache: fest (Schema)
        let anfrage = URLRequest(url: comps.url!)
        guard let weg = await Leitung.weg(anfrage.url) else { return session.webSocketTask(with: anfrage) }
        return Leitung.sitzung(.anfragen, weg).webSocketTask(with: weg.anfrage(anfrage))
    }

    /// `roh` schickt Bytes so, wie sie sind, mit ihrer Art — für das
    /// Profilbild, das der Server selbst verkleinert. Sonst geht `body`
    /// als JSON.
    func request(_ method: String, _ path: String,
                         query: [String: String] = [:],
                         body: (any Encodable)? = nil,
                         roh: (daten: Data, art: String)? = nil,
                         frist: TimeInterval? = nil,
                         ohneToken: Bool = false,
                         probe: (basis: URL, ueber: URLSession)? = nil) async throws -> Data {
        var req = URLRequest(url: url(path, query, basis: probe?.basis))
        req.httpMethod = method
        if let frist { req.timeoutInterval = frist }
        // Das Token, mit dem diese Anfrage losgeht — kommt 401 zurück,
        // während inzwischen schon ein anderes gilt, betrifft es das neue nicht.
        // Eine Probe unter einer anderen Adresse (`hello(unter:)`) geht nie
        // mit Token, Entsperr-Token oder Bestätigung.
        let gesendet = ohneToken || probe != nil ? nil : token
        let hadToken = !(gesendet ?? "").isEmpty
        if hadToken, let halt = halt.adresse, Aussenweg.ohneSchraegstrich(baseURL) == halt {
            throw BobcineError.unreachable(URLError(.notConnectedToInternet))
        }
        if let gesendet { req.setValue("Bearer \(gesendet)", forHTTPHeaderField: "Authorization") }
        if probe == nil, let adminToken, path.hasPrefix("/admin/") {
            req.setValue(adminToken, forHTTPHeaderField: Self.adminHeader)
        }
        // Die Sprache der App: Meldungen des Servers kommen nach der
        // Anmeldung ohnehin in der des Profils, davor hilft das hier.
        req.setValue(Sprache.aktuell, forHTTPHeaderField: "Accept-Language")
        if probe == nil, let code = Self.bestaetigung.get(), !code.isEmpty {
            req.setValue(code, forHTTPHeaderField: Self.bestaetigungHeader)
        }
        if let roh {
            req.setValue(roh.art, forHTTPHeaderField: "Content-Type")
            req.httpBody = roh.daten
        } else if let body {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try encoder.encode(AnyEncodable(body))
        }

        let data: Data
        let response: URLResponse
        do {
            // Mit eigener Frist, beim Hochladen und bei /hello selbst ohne Wacht.
            if probe == nil, frist == nil, roh == nil, path != "/hello" {
                (data, response) = try await bewacht(req, ueber: session)
            } else {
                (data, response) = try await Self.begrenzt(req, ueber: probe?.ueber ?? session, frist: frist, direkt: probe != nil)
            }
        } catch {
            // Eine abgebrochene Anfrage (die Ansicht ist weg, die Aufgabe
            // beendet) ist kein Netzproblem — „nicht erreichbar" wäre falsch
            // und schickte die Sitzung zur Adresseingabe.
            if Self.istAbbruch(error) || Task.isCancelled { throw CancellationError() }
            if probe == nil { erreichbarkeitMelden(false) }
            throw BobcineError.unreachable(probe == nil ? error : Leitung.fehler(error, req.url))
        }
        if let status = (response as? HTTPURLResponse)?.statusCode, Self.nurDavor(status, data) {
            if probe == nil { erreichbarkeitMelden(false) }
            throw BobcineError.unreachable(URLError(.cannotConnectToHost))
        }
        if probe == nil { erreichbarkeitMelden(true) }
        guard let http = response as? HTTPURLResponse else {
            throw BobcineError.server(String(localized: "Unerwartete Antwort.", bundle: .bobcineKit, locale: .bobcine), 0)
        }

        switch http.statusCode {
        case 200...299:
            return data
        case 423:
            // Die Verwaltung ist gesperrt — der Server sagt, womit. Ein
            // altes Token taugt dann auch nicht mehr; weg damit, sonst
            // ginge es mit ihm bei jeder Anfrage wieder von vorn los.
            // Steht vor dem 401-Fall, weil der mit `fallthrough` in den
            // nächsten Fall springt — und das soll `default` sein.
            adminToken = nil
            throw BobcineError.locked(Self.sperre(from: data))
        case 401 where hadToken:
            // Mit Token heisst 401: die Anmeldung gilt nicht mehr — und
            // mit ihr der Medienschlüssel. Die Sitzung erfährt es über
            // `beiAbmeldung` und zeigt die Anmeldung.
            if token == gesendet {
                token = nil
                adminToken = nil
                schluesselVergessen()
                beiAbmeldung?()
            }
            throw BobcineError.signedOut
        case 428 where Self.code(from: data) == "bestaetigen":
            // Rechte ändern verlangt eine Bestätigung — die Ansicht fragt
            // nach dem Code und schickt die Anfrage noch einmal.
            throw BobcineError.bestaetigen(falsch: false)
        case 403 where Self.code(from: data) == "bestaetigen":
            // Der mitgeschickte Code stimmte nicht.
            throw BobcineError.bestaetigen(falsch: true)
        case 409 where Self.code(from: data) == "neue_pin_noetig":
            // Nach einem Zurücksetzen: Erst den eigenen Schutz festlegen.
            // Der Server nennt die Art (pin oder password).
            throw BobcineError.neuerSchutzNoetig(art: Self.art(from: data), meldung: Self.message(from: data))
        case 409 where Self.code(from: data) == "schon_da":
            // Gewünscht wurde, was schon in der Bibliothek steht: die App
            // zeigt „Schon da" und öffnet auf Wunsch den Titel.
            throw BobcineError.schonDa(itemId: Self.itemId(from: data) ?? "", meldung: Self.message(from: data))
        case 403 where Self.code(from: data) == "nur_verschluesselt":
            // Unverschlüsselt aus dem Internet: Der Server nennt die
            // verschlüsselte Adresse. Das Token geht nie über http dorthin.
            throw BobcineError.nurVerschluesselt(Self.adresse(from: data), meldung: Self.message(from: data))
        case 403 where Self.code(from: data) == "unterwegs":
            // Von unterwegs gibt es keine Profilauswahl. Die App zeigt dann
            // die Anmeldung mit Profilname und PIN.
            throw BobcineError.unterwegs(Self.message(from: data))
        case 400...599 where Self.code(from: data).map { Self.bekannteCodes.contains($0) } ?? false:
            // Antworten mit fester Kennung, nach der sich die App richtet
            // (PIN falsch, Downloads aus, zu viele Downloads …).
            throw BobcineError.abgelehnt(code: Self.code(from: data) ?? "",
                                       meldung: Self.message(from: data),
                                       status: http.statusCode)
        case 401:
            // Ohne Token weist der Server gerade das zurück, was wir ihm
            // eben gegeben haben — einen falschen PIN etwa. Wer beides
            // vermengt, sagt beim Vertippen „Deine Anmeldung ist abgelaufen".
            fallthrough
        default:
            throw BobcineError.server(Self.message(from: data), http.statusCode)
        }
    }

    /// Die Kennungen, die als `BobcineError.abgelehnt` ankommen. Andere
    /// bleiben `server` — deren Fänger (etwa 409 beim Update) sollen sich
    /// nicht ändern.
    static let bekannteCodes: Set<String> = [
        "falsch", "verwaltung_braucht_sperre", "kein_download", "zu_viele_downloads",
        "neue_pin_ungueltig", "einmalcode_abgelaufen",
        "wird_vorbereitet",  // = untertitelWirdVorbereitet
        "bildschirmzeit",    // = bildschirmzeit
        "plus_noetig", "pro_noetig",  // Bobcine Plus/Pro fehlt (402, Lizenz.swift)
        "verwaltung_nur_desktop", "profil_sperre_fehlt",  // die kleine Verwaltung am iPhone
    ]

    /// Die Bildschirmzeit des Kinderprofils ist um (HTTP 403). Die Meldung
    /// des Servers sagt, ab wann es weitergeht — die App zeigt sie, wie sie ist.
    public static let bildschirmzeit = "bildschirmzeit"  // sprache: fest (Kennung des Servers)

    /// Die Untertitelspur wird noch aus der Datei gezogen (202, bei HLS 503).
    public static let untertitelWirdVorbereitet = "wird_vorbereitet"

    /// Abgebrochen, nicht gescheitert: URLError.cancelled oder eine
    /// abgebrochene Aufgabe.
    public nonisolated static func istAbbruch(_ error: any Error) -> Bool {
        if error is CancellationError { return true }
        if let u = error as? URLError, u.code == .cancelled { return true }
        return false
    }

    /// Der Server legt seine Meldungen als `{"error": "…"}` ab — und sie
    /// sind für Menschen geschrieben, also werden sie unverändert gezeigt.
    private static func message(from data: Data) -> String {
        struct Body: Decodable { let error: String }
        if let b = try? JSONDecoder().decode(Body.self, from: data), !b.error.isEmpty {
            return b.error
        }
        return String(localized: "Das hat nicht geklappt.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Manche Antworten tragen neben dem Text eine feste Kennung, nach der
    /// sich die App richtet — `{"error": "…", "code": "unterwegs"}`.
    private static func code(from data: Data) -> String? {
        struct Body: Decodable { let code: String? }
        return (try? JSONDecoder().decode(Body.self, from: data))?.code
    }

    /// Bei „neue_pin_noetig" steht im Rumpf, womit das Profil geschützt
    /// wird: `{"art": "pin"}` oder `"password"`. Ältere Server sagen es
    /// nicht — dann PIN.
    private static func art(from data: Data) -> String {
        struct Body: Decodable { let art: String? }
        return (try? JSONDecoder().decode(Body.self, from: data))?.art == "password" ? "password" : "pin"
    }

    /// Bei „nur_verschluesselt" die Adresse, unter der es verschlüsselt geht.
    private static func adresse(from data: Data) -> URL? {
        struct Body: Decodable { let adresse: String? }
        let url = Aussenweg.saubern((try? JSONDecoder().decode(Body.self, from: data))?.adresse)
        return url?.scheme == "https" ? url : nil
    }

    /// Bei „schon_da" steht im Rumpf, welcher Titel es ist: `{"itemId": "…"}`.
    private static func itemId(from data: Data) -> String? {
        struct Body: Decodable { let itemId: String? }
        return (try? JSONDecoder().decode(Body.self, from: data))?.itemId.flatMap { $0.isEmpty ? nil : $0 }
    }

    /// Bei 423 steht im Rumpf `{"error": "…", "sperre": "pin"}`.
    private static func sperre(from data: Data) -> String {
        struct Body: Decodable { let sperre: String? }
        return (try? JSONDecoder().decode(Body.self, from: data))?.sperre ?? "password"
    }

    func get<T: Decodable>(_ path: String, _ query: [String: String] = [:]) async throws -> T {
        let data = try await request("GET", path, query: query)
        return try decode(T.self, from: data, path: path)
    }

    func send<T: Decodable>(_ method: String, _ path: String,
                                    query: [String: String] = [:],
                                    body: (any Encodable)? = nil,
                                    frist: TimeInterval? = nil) async throws -> T {
        let data = try await request(method, path, query: query, body: body, frist: frist)
        return try decode(T.self, from: data, path: path)
    }

    func decode<T: Decodable>(_ type: T.Type, from data: Data, path: String) throws -> T {
        do {
            return try decoder.decode(type, from: data)
        } catch {
            // Eine unlesbare Antwort heisst fast immer: App und Server
            // passen nicht zusammen. Das soll man dem Fehler ansehen.
            throw BobcineError.mismatch(path: path, underlying: error)
        }
    }

    // MARK: - Vor der Anmeldung

    /// GET /hello — immer ohne Token: Der Server braucht keines, und unter
    /// der Adresse von aussen soll es erst hin, wenn die Kennung stimmt
    /// (`Aussenweg`). `frist`: wie lange höchstens gewartet wird.
    public func hello(frist: TimeInterval? = nil) async throws -> Hello {
        let data = try await request("GET", "/hello", frist: frist, ohneToken: true)
        return try decode(Hello.self, from: data, path: "/hello")
    }

    /// GET /hello unter einer anderen Adresse, ohne den Client umzustellen:
    /// ohne Token, mit `abdruck` genau dieses Zertifikat, sonst die
    /// gewöhnliche Prüfung des Systems. Für `Aussenweg` — so landet keine
    /// Anfrage, die gleichzeitig läuft (Bilder, Listen), mit dem Token bei
    /// einer Adresse, deren Kennung noch niemand geprüft hat.
    public func hello(unter basis: URL, abdruck: String?, frist: TimeInterval? = nil) async throws -> Hello {
        let weg = Pinnen.saubern(abdruck) != nil && Leitung.noetig(basis) ? await Leitung.durch(basis) : nil
        let ueber = eigeneLeitung(abdruck, weg)
        defer { ueber.finishTasksAndInvalidate() }
        let basis = weg?.url ?? basis
        let data = try await request("GET", "/hello", frist: frist, ohneToken: true,
                                     probe: (basis: basis, ueber: ueber))
        return try decode(Hello.self, from: data, path: "/hello")
    }

    /// POST /hello/beweis unter einer anderen Adresse, ohne den Client
    /// umzustellen: ohne Token, mit der gewöhnlichen Prüfung des Systems
    /// (`Aussenweg.beweisen`). Zurück kommt der Beweis des Servers, wie er kam.
    public func beweis(unter basis: URL, adresse: String, nonce: String, geraet: String) async throws -> String {
        let ueber = eigeneLeitung(nil)
        defer { ueber.finishTasksAndInvalidate() }
        struct Body: Encodable { let nonce: String, geraet: String, adresse: String }
        struct Antwort: Decodable { let beweis: String }
        let data = try await request("POST", "/hello/beweis",
                                     body: Body(nonce: nonce, geraet: geraet, adresse: adresse),
                                     frist: Aussenweg.beweisFrist, ohneToken: true, probe: (basis: basis, ueber: ueber))
        return try decode(Antwort.self, from: data, path: "/hello/beweis").beweis
    }

    /// Dasselbe über eine Leitung, deren Zertifikat das System nicht
    /// anerkennt: Der Server rechnet mit ein, welches Zertifikat er auf
    /// dieser Verbindung zeigte (v2) — niemand dazwischen kann den Beweis
    /// weiterreichen. `ueber`: genau die Leitung, auf der /hello lief.
    func beweis2(unter basis: URL, ueber: URLSession, adresse: String, nonce: String, geraet: String,
                 frist: TimeInterval = Aussenweg.beweisFrist) async throws -> String {
        struct Body: Encodable { let nonce: String, geraet: String, adresse: String, v = 2 }
        struct Antwort: Decodable { let beweis: String }
        let data = try await request("POST", "/hello/beweis",
                                     body: Body(nonce: nonce, geraet: geraet, adresse: adresse),
                                     frist: frist, ohneToken: true, probe: (basis: basis, ueber: ueber))
        return try decode(Antwort.self, from: data, path: "/hello/beweis").beweis
    }

    func beweis1(unter basis: URL, ueber: URLSession, adresse: String, nonce: String, geraet: String) async throws -> String {
        struct Body: Encodable { let nonce: String, geraet: String, adresse: String }
        struct Antwort: Decodable { let beweis: String }
        let data = try await request("POST", "/hello/beweis",
                                     body: Body(nonce: nonce, geraet: geraet, adresse: adresse),
                                     frist: Aussenweg.beweisFrist, ohneToken: true, probe: (basis: basis, ueber: ueber))
        return try decode(Antwort.self, from: data, path: "/hello/beweis").beweis
    }

    /// /hello über eine eigene Leitung, die sich merkt, welches Zertifikat
    /// sie sah.
    func hello(unter basis: URL, ueber: URLSession, frist: TimeInterval) async throws -> Hello {
        let data = try await request("GET", "/hello", frist: frist, ohneToken: true, probe: (basis: basis, ueber: ueber))
        return try decode(Hello.self, from: data, path: "/hello")
    }

    /// Wer antwortet unter einer Adresse, und mit welchem Zertifikat?
    struct Blick: Sendable {
        let hello: Hello
        /// Worüber weitergefragt wird: dieselbe Sitzung, dasselbe Zertifikat.
        let basis: URL
        let ueber: URLSession
        let auge: ZertifikatAuge
    }

    /// /hello unter `url`, ohne Token. Erst auf dem gewöhnlichen Weg; lehnt das
    /// System ein selbst ausgestelltes Zertifikat ab, noch einmal durch die
    /// `Leitung` — mit genau dem Zertifikat, das eben zu sehen war. Wer das
    /// bekommt, räumt `ueber` weg.
    func schauen(_ url: URL, frist: TimeInterval) async throws -> Blick {
        let auge = ZertifikatAuge(), ueber = schauLeitung(auge)
        var beginn = Date()
        do {
            return Blick(hello: try await hello(unter: url, ueber: ueber, frist: frist), basis: url, ueber: ueber, auge: auge)
        } catch {
            ueber.finishTasksAndInvalidate()
            Spur.sagen("gewöhnlich: \(Spur.ms(beginn)) ms, Zertifikat gesehen \(auge.gesehen != nil), \(Self.spurText(error))")
            guard let gesehen = auge.gesehen, Leitung.noetig(url), !(error is CancellationError),
                  let durch = await Leitung.durch(url) else { throw error }
            let auge = ZertifikatAuge(muss: gesehen), ueber = schauLeitung(auge, durch)
            beginn = Date()
            do {
                let h = try await hello(unter: durch.url, ueber: ueber, frist: frist)
                Spur.sagen("durch die Leitung: \(Spur.ms(beginn)) ms, da")
                return Blick(hello: h, basis: durch.url, ueber: ueber, auge: auge)
            } catch {
                ueber.finishTasksAndInvalidate()
                Spur.sagen("durch die Leitung: \(Spur.ms(beginn)) ms, \(Self.spurText(error))")
                throw error
            }
        }
    }

    /// Nur Bereich und Nummer eines Fehlers, ohne Adresse (`Spur`).
    nonisolated static func spurText(_ error: any Error) -> String {
        var e = error as NSError
        if case .unreachable(let innen)? = error as? BobcineError { e = innen as NSError }
        let unten = (e.userInfo[NSUnderlyingErrorKey] as? NSError).map { " (\($0.domain) \($0.code))" } ?? ""
        return "\(e.domain) \(e.code)\(unten)"
    }

    /// Eine eigene Leitung, nur für eine Frage: Hinter Bildern und Listen,
    /// die an einem verschwundenen Server hängen, stünde sie sonst selbst an —
    /// das System lässt je Gegenstelle nur wenige Verbindungen zu.
    private func eigeneLeitung(_ abdruck: String?, _ weg: Leitung.Weg? = nil) -> URLSession {
        let aufbau = grundSession.configuration
        aufbau.waitsForConnectivity = false
        aufbau.urlCache = nil
        aufbau.requestCachePolicy = .reloadIgnoringLocalCacheData
        weg?.einstellen(aufbau)
        return URLSession(configuration: aufbau, delegate: Zertifikatspruefer(erwartet: abdruck), delegateQueue: nil)
    }

    /// Eine eigene Leitung für die Prüfung einer Adresse von aussen.
    func schauLeitung(_ auge: ZertifikatAuge, _ weg: Leitung.Weg? = nil) -> URLSession {
        let aufbau = grundSession.configuration
        aufbau.waitsForConnectivity = false
        aufbau.urlCache = nil
        aufbau.httpCookieStorage = nil
        aufbau.urlCredentialStorage = nil
        aufbau.requestCachePolicy = .reloadIgnoringLocalCacheData
        weg?.einstellen(aufbau)
        return URLSession(configuration: aufbau, delegate: auge, delegateQueue: nil)
    }

    /// Die Adressen von aussen, wie der Server sie jetzt nennt (ab 0.1.72).
    /// Mit Token, von überall: So kommt eine geänderte auch unterwegs an.
    /// `mobil`: Das Gerät hängt am Mobilnetz und nicht am WLAN. Der Server
    /// sieht das in Docker nicht, und seine Ampel „Von unterwegs schauen" will
    /// es genau wissen.
    func verbindung(mobil: Bool = false) async throws -> VerbindungsAngaben {
        try await get("/me/verbindung", mobil ? ["netz": "mobil"] : [:])
    }

    /// Auf eine Adresse umstellen, samt Fingerabdruck (nil: die gewöhnliche
    /// Prüfung) — aber nur, wenn der Client noch auf eine von `falls`
    /// zeigt. Wechselt die Person unterdessen den Server, bleibt der neue:
    /// Eine verspätete Wahl für den alten soll dessen Adresse nicht mit
    /// dem Token des neuen verbinden. Gibt false, wenn nichts umgestellt wurde.
    public func wegStellen(_ basis: URL, abdruck: String?, falls: [URL]) -> Bool {
        guard falls.contains(baseURL) else { return false }
        // Derselbe Server unter einer anderen Adresse: Der Medienschlüssel
        // gilt weiter — sonst fehlten bis zum nächsten Abruf die Bilder.
        baseURL = basis
        pinnen(abdruck)
        return true
    }

    /// Die Adresse von aussen, wie sie die letzte Anmeldung nannte (Profil
    /// entsperren, Einladung, Code vom Fernseher) — roh, nil ohne. Die
    /// Sitzung merkt sie sich zum Server.
    public private(set) var adresseAussenGemeldet: String?
    /// Dasselbe als Liste (ab 0.1.72); nil bei älteren Servern.
    public private(set) var adressenAussenGemeldet: [String]?

    public func profiles() async throws -> [ProfileCard] { try await get("/profiles") }

    public func setUpOwner(name: String, password: String,
                           deviceName: String) async throws -> SignIn {
        struct Body: Encodable {
            let name: String, password: String, deviceName: String, deviceKind: String
        }
        let result: SignIn = try await send("POST", "/setup", body: Body(
            name: name, password: password, deviceName: deviceName,
            deviceKind: DeviceProfile.current.kind))
        setToken(result.token)
        return result
    }

    /// `neu`: Nach einem Zurücksetzen durch die Verwaltung antwortet der
    /// Server auf den Einmal-Code mit 409 („neue_pin_noetig"). Dann geht
    /// die Anmeldung noch einmal: der Einmal-Code als `secret`, der eigene
    /// neue Schutz als `neu`, von der Art `neuArt`, die der Server nannte.
    public func unlock(profileId: String, secret: String,
                       deviceName: String, neu: String? = nil,
                       neuArt: String = "pin") async throws -> SignIn {
        struct Body: Encodable {
            let profileId: String, secret: String, deviceName: String, deviceKind: String
            let neu: String?, neuArt: String?
        }
        let result: SignIn = try await send("POST", "/unlock", body: Body(
            profileId: profileId, secret: secret, deviceName: deviceName,
            deviceKind: DeviceProfile.current.kind,
            neu: neu, neuArt: neu == nil ? nil : neuArt))
        setToken(result.token)
        adresseAussenGemeldet = result.adresseAussen
        adressenAussenGemeldet = result.adressenAussen
        return result
    }

    /// Von unterwegs: Es gibt keine Profilauswahl (sie verriete die Namen
    /// im Haushalt), also meldet man sich mit Profilname und PIN oder
    /// Passwort an. Ein Profil ohne PIN öffnet sich von aussen nicht — die
    /// Meldung des Servers sagt das, und die App zeigt sie unverändert.
    public func unlock(name: String, secret: String,
                       deviceName: String, neu: String? = nil,
                       neuArt: String = "pin") async throws -> SignIn {
        struct Body: Encodable {
            let name: String, secret: String, deviceName: String, deviceKind: String
            let neu: String?, neuArt: String?
        }
        let result: SignIn = try await send("POST", "/unlock", body: Body(
            name: name.trimmingCharacters(in: .whitespacesAndNewlines),
            secret: secret, deviceName: deviceName,
            deviceKind: DeviceProfile.current.kind,
            neu: neu, neuArt: neu == nil ? nil : neuArt), frist: Aussenweg.einmalFrist)
        setToken(result.token)
        adresseAussenGemeldet = result.adresseAussen
        adressenAussenGemeldet = result.adressenAussen
        return result
    }

    public func redeemInvite(code: String, name: String,
                             lockKind: String, secret: String) async throws -> SignIn {
        // Name und Art des Geräts wie beim Entsperren: Ohne sie galt das
        // iPhone beim Server als Browser — in der Geräteliste und bei der
        // Frage, was die Verwaltung von hier aus darf.
        struct Body: Encodable {
            let code: String, name: String, lockKind: String, secret: String
            let deviceName: String, deviceKind: String
        }
        let result: SignIn = try await send("POST", "/invite/redeem", body: Body(
            code: code, name: name, lockKind: lockKind, secret: secret,
            deviceName: DeviceProfile.current.name, deviceKind: DeviceProfile.current.kind), frist: Aussenweg.einmalFrist)
        setToken(result.token)
        adresseAussenGemeldet = result.adresseAussen
        adressenAussenGemeldet = result.adressenAussen
        return result
    }

    // MARK: - Anmelden mit Code

    /// Einen Code anfragen, den jemand an einem anderen Gerät freigibt.
    /// Ohne Anmeldung; das Geheimnis bleibt hier, nur der Code wird gezeigt.
    public func codeStarten() async throws -> CodeStart {
        struct Body: Encodable { let deviceName: String, deviceKind: String }
        return try await send("POST", "/code/start", body: Body(
            deviceName: DeviceProfile.current.name,
            deviceKind: DeviceProfile.current.kind))
    }

    /// Nachfragen, ob der Code freigegeben ist. Der Server antwortet mit
    /// 202 und `status`, solange er wartet, mit 200 und dem Token, sobald
    /// freigegeben, und mit 410, wenn der Code abgelaufen ist — das kommt
    /// als `BobcineError.server(_, 410)`.
    ///
    /// Das Token wird hier nicht übernommen: das entscheidet die Sitzung,
    /// die es auch für den richtigen Server speichert.
    public func codeAbfragen(geheim: String) async throws -> CodeStand {
        let stand: CodeStand = try await get("/code/\(geheim)")
        if stand.token != nil {
            adresseAussenGemeldet = stand.adresseAussen
            adressenAussenGemeldet = stand.adressenAussen
        }
        return stand
    }

    /// Einen Code, den ein anderes Gerät zeigt, für das eigene Profil
    /// freigeben. Gibt den Namen des Geräts zurück.
    public func codeFreigeben(_ code: String) async throws -> CodeFreigabe {
        struct Body: Encodable { let code: String }
        return try await send("POST", "/code/approve", body: Body(code: code))
    }

    // MARK: - Ich

    public func me() async throws -> Me { try await get("/me") }

    public func updatePrefs(_ prefs: [String: String]) async throws -> Me {
        struct Body: Encodable { let prefs: [String: String] }
        return try await send("PATCH", "/me", body: Body(prefs: prefs))
    }

    /// Das Profilbild setzen: eine Farbe („av-b"), eine Figur
    /// („fig-fuchs") oder „bild", wenn schon ein eigenes hochgeladen ist.
    public func setAvatar(_ wert: String) async throws -> Me {
        struct Body: Encodable { let avatar: String }
        return try await send("PATCH", "/me", body: Body(avatar: wert))
    }

    /// Ein eigenes Bild hochladen — JPEG, PNG oder GIF, roh im Rumpf. Der
    /// Server schneidet die Mitte aus und verkleinert auf 256 × 256; danach
    /// ist das Profilbild „bild".
    public func uploadAvatar(_ daten: Data, art: String = "image/jpeg") async throws -> Me {
        let data = try await request("POST", "/me/avatar", roh: (daten: daten, art: art))
        return try decode(Me.self, from: data, path: "/me/avatar")
    }

    /// Das eigene Bild eines Kontos. Zu Hause auch ohne Anmeldung: die
    /// Profilauswahl zeigt es, bevor jemand angemeldet ist. Von unterwegs
    /// nur angemeldet — dann mit dem Medienschlüssel. `stand` hängt als
    /// `?v=` daran, damit nach dem Hochladen nicht das alte aus dem
    /// Zwischenspeicher kommt.
    public func avatarURL(accountId: String, stand: Int = 0) -> URL {
        var q: [String: String] = stand > 0 ? ["v": String(stand)] : [:]
        if let mit = mitBildSchluessel(q) { q = mit }
        return url("/avatar/\(accountId)", q)
    }

    public func devices() async throws -> [Device] { try await get("/me/devices") }

    // MARK: - Bewertungen abgleichen

    /// Wie es um TMDb und Trakt steht (api/abgleich.go) — nur das eigene Profil.
    public func abgleichStand() async throws -> AbgleichStand { try await get("/me/abgleich") }

    /// Die Anmeldung beim Dienst beginnen: TMDb gibt eine Adresse zum
    /// Bestätigen, Trakt einen Code für trakt.tv/activate.
    public func abgleichVerbinden(_ dienst: String) async throws -> AbgleichAnmeldung {
        try await send("POST", "/me/abgleich/\(dienst)/verbinden")
    }

    /// Nachfragen, ob beim Dienst bestätigt wurde.
    public func abgleichPruefen(_ dienst: String) async throws -> AbgleichPruefung {
        try await send("POST", "/me/abgleich/\(dienst)/pruefen")
    }

    /// Jetzt abgleichen; der Server tut es im Hintergrund (202).
    public func abgleichJetzt(_ dienst: String) async throws {
        _ = try await request("POST", "/me/abgleich/\(dienst)/jetzt")
    }

    /// Die Richtung: „beides", „senden" oder „holen".
    public func abgleichModus(_ dienst: String, modus: String) async throws {
        struct Body: Encodable { let modus: String }
        _ = try await request("PUT", "/me/abgleich/\(dienst)", body: Body(modus: modus))
    }

    /// Die Verbindung trennen; das Token verlässt den Server dabei nicht.
    public func abgleichTrennen(_ dienst: String) async throws {
        _ = try await request("DELETE", "/me/abgleich/\(dienst)")
    }

    /// Den Export „Your Ratings" von IMDb (CSV) roh hochladen.
    public func imdbHochladen(_ csv: Data, ueberschreiben: Bool, wuensche: Bool) async throws -> ImdbErgebnis {
        var q: [String: String] = [:]
        if ueberschreiben { q["ueberschreiben"] = "1" }
        if wuensche { q["wuensche"] = "1" }
        let data = try await request("POST", "/me/abgleich/imdb", query: q, roh: (daten: csv, art: "text/csv"))
        return try decode(ImdbErgebnis.self, from: data, path: "/me/abgleich/imdb")
    }

    /// Die eigenen laufenden Wiedergaben — damit man einen vergessenen
    /// Fernseher selbst beenden kann. Nur die des eigenen Profils.
    public func eigeneWiedergaben() async throws -> [EigeneWiedergabe] {
        try await get("/me/playbacks")
    }

    /// Eine eigene Wiedergabe beenden. Läuft sie schon nicht mehr, kommt
    /// 404 mit „diese wiedergabe läuft nicht mehr".
    public func eigeneWiedergabeBeenden(_ id: String) async throws {
        _ = try await request("DELETE", "/me/playbacks/\(id)")
    }

    // MARK: - Neuigkeiten

    /// Neue Folgen meiner Serien, neue Filme meiner Reihen, neu
    /// Dazugekommenes — nur aus dem eigenen Stand.
    public func news() async throws -> Neuigkeiten { try await get("/news") }

    /// Alles bis jetzt gilt als gelesen.
    public func newsSeen() async throws {
        _ = try await request("POST", "/news/seen")
    }

    /// Genau dieses Gerät beim Server abmelden: sein Token gilt danach
    /// nicht mehr.
    public func diesesGeraetAbmelden() async throws {
        // Kurz: Das Abmelden hier wartet darauf, und ohne Server wäre das
        // eine Minute lang ein Knopf, der nichts tut.
        _ = try await request("DELETE", "/me/device", frist: 6)
    }

    public func signOutEverywhere() async throws {
        _ = try await request("POST", "/me/sign-out-everywhere")
    }

    public func clearHistory() async throws {
        _ = try await request("DELETE", "/me/progress")
    }

    // MARK: - Mediathek

    public func home() async throws -> Home { try await get("/home") }

    public func items(kind: String? = nil, search: String? = nil, genre: String? = nil,
                      person: String? = nil, sort: String? = nil, limit: Int = 120) async throws -> [Item] {
        var q: [String: String] = ["limit": String(limit)]
        if let kind { q["kind"] = kind }
        if let search, !search.isEmpty { q["q"] = search }
        if let genre { q["genre"] = genre }
        if let person, !person.isEmpty { q["person"] = person }
        if let sort { q["sort"] = sort }
        return try await get("/items", q)
    }

    /// Eine Seite des Rasters „Filme" oder „Serien": Titel ab `offset`,
    /// die Gesamtzahl, ob es weitergeht, und die Genres für die Knöpfe —
    /// dieselbe Anfrage wie im Browser (api.js: seite). Ohne `genre` alle.
    ///
    /// `sort` ist eine `Sortierung` (title, added, premiered, rating,
    /// runtime, lastwatched, unwatched, random), `dir` asc oder desc (nil:
    /// die übliche Richtung), `seed` der Samen von „random" aus der ersten
    /// Seite; nil lässt den Server wählen — bei einer Liste die
    /// Reihenfolge, in der gemerkt wurde. `buchstabe` springt zu den Titeln mit diesem Anfang („A" …
    /// „Z", die Raute für Zahlen und Zeichen). `liste` ist merkliste oder
    /// favoriten: dann nur die eigenen.
    public func seite(kind: String?, genre: String? = nil, sort: String? = "title",
                      dir: String? = nil, seed: Int64? = nil,
                      buchstabe: String? = nil, liste: String? = nil,
                      limit: Int = 60, offset: Int = 0) async throws -> ItemSeite {
        var q: [String: String] = [
            "seite": "1", "limit": String(limit), "offset": String(offset),
        ]
        if let kind, !kind.isEmpty { q["kind"] = kind }
        if let sort, !sort.isEmpty { q["sort"] = sort }
        if let dir, !dir.isEmpty { q["dir"] = dir }
        if let seed, seed > 0 { q["seed"] = String(seed) }
        if let genre, !genre.isEmpty { q["genre"] = genre }
        // Die Raute kodiert URLComponents selbst als %23 — roh stünde es für den
        // Anker der Adresse, und der Server bekäme gar nichts.
        if let buchstabe, !buchstabe.isEmpty { q["buchstabe"] = buchstabe }
        if let liste, !liste.isEmpty { q["liste"] = liste }
        return try await get("/items", q)
    }

    /// Wie viele Titel mit welchem Buchstaben anfangen — `{"A": 12, "B": 3}`, die Raute für Zahlen.
    /// Ein Buchstabe, der fehlt, hat keine Titel; sein Knopf bleibt grau.
    public func buchstaben(kind: String, genre: String? = nil) async throws -> [String: Int] {
        var q: [String: String] = ["kind": kind]
        if let genre, !genre.isEmpty { q["genre"] = genre }
        return try await get("/items/letters", q)
    }

    /// Die eigene Merkliste, zuletzt Gemerktes zuerst. Früher holte die App
    /// die ersten Titel der Mediathek und siebte — wer mehr hatte, sah
    /// gemerkte Titel weiter hinten nie.
    public func merkliste(limit: Int = 200) async throws -> ItemSeite {
        try await seite(kind: nil, sort: nil, liste: "merkliste", limit: limit)
    }

    /// Was dieses Profil fertig geschaut hat, zuletzt Beendetes zuerst —
    /// Serien, sobald alle Folgen gesehen sind. Nur das eigene Profil.
    public func gesehen(limit: Int = 500) async throws -> ItemSeite {
        try await seite(kind: nil, sort: nil, liste: "gesehen", limit: limit)
    }

    /// Die eigenen Favoriten einer Art (movie | series).
    public func favoriten(kind: String, limit: Int = 200) async throws -> ItemSeite {
        try await seite(kind: kind, sort: nil, liste: "favoriten", limit: limit)
    }

    /// Die Suche: Titel, dazu passende Personen und Genres, und wie der
    /// Server die Eingabe gedeutet hat („Komödie 90er"). Eine leere Eingabe
    /// gibt ein leeres Ergebnis, ohne Anfrage.
    public func search(_ text: String, limit: Int = 60) async throws -> Suchergebnis {
        let eingabe = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !eingabe.isEmpty else {
            return Suchergebnis(items: [], personen: [], genres: [], reihen: [], sammlungen: [], deutung: nil,
                                folgen: [], meintest: nil)
        }
        return try await get("/search", ["q": eingabe, "limit": String(limit)])
    }

    public func item(_ id: String) async throws -> ItemDetail {
        // Mit den Fähigkeiten des Geräts: Der Server stellt dann die Fassung
        // nach vorn, die hier ohne Umwandeln läuft (fassung_geraet.go).
        try await get("/items/\(id)", DeviceProfile.current.query())
    }

    public func children(of id: String) async throws -> [Item] {
        try await get("/items/\(id)/children")
    }

    /// Einen Titel aus „Weiterschauen" nehmen (`ausblenden: true`) oder
    /// zurückholen (`false`) — wie das × im Browser (weiter_aus.go). Bei
    /// einer Folge genügt ihre Kennung: der Server blendet die ganze Serie
    /// aus. Stand und Haken bleiben; schaut man wieder, ist er wieder da.
    public func weiterschauenAusblenden(_ id: String, ausblenden: Bool = true) async throws {
        _ = try await request(ausblenden ? "POST" : "DELETE", "/items/\(id)/weiter-aus")
    }

    /// Welche Folge „Weiterschauen" auf der Seite einer Serie startet: die
    /// angefangene oder die nächste ungesehene (ohne Specials), und wenn
    /// alles gesehen ist, die erste. nil, wenn die Serie keine reguläre
    /// Folge hat oder der Server die Frage nicht kennt.
    public func weiterInSerie(_ serieId: String) async throws -> Item? {
        struct Antwort: Decodable { let item: Item? }
        do {
            let a: Antwort = try await get("/items/\(serieId)/weiterschauen")
            return a.item
        } catch {
            if BobcineError.fehltAufServer(error) || (error as? BobcineError)?.status == 400 { return nil }
            throw error
        }
    }

    // MARK: - Personen

    /// Ein Name als einzelner Pfadteil: alles ausser Buchstaben, Ziffern
    /// und `-._~` wird kodiert — auch der Schrägstrich in „AC/DC" und
    /// Umlaute. Was herauskommt, enthält darum nur ASCII.
    static func pfadTeil(_ text: String) -> String {
        let erlaubt = CharacterSet(charactersIn:
            "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~")
        return text.addingPercentEncoding(withAllowedCharacters: erlaubt) ?? text
    }

    /// Foto, Lebensdaten und Biografie einer Person. 404, wenn
    /// sie in keinem Titel steht, den dieses Profil sehen darf.
    public func person(_ name: String) async throws -> PersonInfo {
        let teil = Self.pfadTeil(name)
        return try await get("/persons/\(teil)")
    }

    /// Weitere Filme und Serien einer Person laut TMDb (Issue #9). 404,
    /// wenn sie in keinem Titel steht, den dieses Profil sehen darf — oder
    /// wenn der Server den Aufruf noch nicht kennt.
    public func filmografie(_ name: String) async throws -> Filmografie {
        let teil = Self.pfadTeil(name)
        return try await get("/persons/\(teil)/filmografie")
    }

    /// Einen fehlenden Titel der Filmografie wünschen — derselbe Aufruf
    /// wie bei einer Reihe, mit der Art (Film oder Serie). Liegt er
    /// inzwischen doch in der Mediathek, kommt `BobcineError.schonDa`.
    public func wish(filmografie t: FilmografieTitel) async throws -> Wish {
        struct Body: Encodable {
            let title: String, year: Int, art: String, tmdbId: String, imdbId: String, originaltitel: String
        }
        return try await send("POST", "/wishes", body: Body(
            title: t.film.titel, year: t.film.wunschJahr, art: t.art, tmdbId: String(t.film.tmdbId),
            imdbId: "", originaltitel: t.film.originaltitel ?? ""))
    }

    /// Das Foto zur Personenseite, mit dem Medienschlüssel. nil, wenn der
    /// Server keins hat (`bild` fehlt) oder niemand angemeldet ist.
    public func personBildURL(_ info: PersonInfo) -> URL? {
        guard info.bild != nil, token != nil, let q = mitBildSchluessel() else { return nil }
        let teil = Self.pfadTeil(info.name)
        return url("/persons/\(teil)/bild", q)
    }

    // MARK: - Filmreihen

    /// Alle Filmreihen (Seite „Filmreihen") — auch solche aus NFO oder Emby
    /// mit nur einem Film. Mit `limit` (Startseite) nur so viele, und nur
    /// Reihen mit mindestens zwei sichtbaren Filmen: ein einzelner Film
    /// wirkt in einem Band von Reihen wie ein Fehler. Vorher kamen auf der
    /// Startseite alle Reihen samt allen Filmen über die Leitung.
    public func collections(limit: Int? = nil, mindestens: Int? = nil) async throws -> [Reihe] {
        var q: [String: String] = [:]
        if let limit, limit > 0 { q["limit"] = String(limit) }
        if let mindestens, mindestens > 0 { q["mindestens"] = String(mindestens) }
        return try await get("/collections", q)
    }

    public func collection(_ id: String) async throws -> Reihe {
        try await get("/collections/\(id)")
    }

    /// Das Bild einer Filmreihe: ihr eigenes (von TMDb), sonst das des
    /// ersten Films — wie `reiheBildUrl` auf Android. Das eigene liegt
    /// unter derselben Bilderroute wie die eines Titels, mit der Kennung
    /// der Reihe.
    public func reiheBildURL(_ reihe: Reihe, wide: Bool = false, breite: Int? = nil) -> URL? {
        if (wide ? reihe.backdrop : reihe.poster) != nil {
            return artworkURL(itemId: reihe.id, kind: wide ? "backdrop" : "poster", breite: breite)
        }
        guard let erster = reihe.items.first else { return nil }
        return artworkURL(for: erster, wide: wide, breite: breite)
    }

    // MARK: - Eigene Sammlungen

    /// Alle Sammlungen, aus denen dieses Profil etwas sehen darf — je mit
    /// den ersten Titeln fürs Bild. Ein älterer Server kennt sie nicht
    /// (404); die Ansichten zeigen dann einfach keine.
    public func sammlungen() async throws -> [Sammlung] { try await get("/sammlungen") }

    /// Eine Sammlung mit allen Titeln, die dieses Profil sehen darf.
    public func sammlung(_ id: String) async throws -> Sammlung {
        try await get("/sammlungen/\(id)")
    }

    /// Das Bild einer Sammlung: ihr eigenes, sonst das Poster des ersten
    /// Titels. Das eigene liegt wie bei den Filmreihen unter der
    /// Bilderroute der Titel, mit der Kennung der Sammlung.
    public func sammlungBildURL(_ sammlung: Sammlung, breite: Int? = nil) -> URL? {
        if sammlung.bild != nil {
            return artworkURL(itemId: sammlung.id, kind: "poster", breite: breite)
        }
        guard let erster = sammlung.items.first else { return nil }
        return artworkURL(for: erster, breite: breite)
    }

    // MARK: - Bildschirmzeit

    /// Wie viel Bildschirmzeit dem eigenen Profil heute bleibt. Bei
    /// Profilen ohne Regel `aktiv == false`.
    public func bildschirmzeit() async throws -> Bildschirmzeit {
        try await get("/me/bildschirmzeit")
    }

    // MARK: - Listen

    /// Alle Listen, die dieses Profil sehen darf: die eigenen und die, die
    /// andere im Haushalt geteilt haben. Mit `itemId` steht an jeder Liste
    /// zusätzlich, ob dieser Titel schon drin ist.
    public func playlists(itemId: String? = nil) async throws -> [Liste] {
        var q: [String: String] = [:]
        if let itemId { q["item"] = itemId }
        return try await get("/playlists", q)
    }

    public func playlist(_ id: String) async throws -> Liste {
        try await get("/playlists/\(id)")
    }

    public func createPlaylist(name: String) async throws -> Liste {
        struct Body: Encodable { let name: String }
        return try await send("POST", "/playlists", body: Body(name: name))
    }

    /// Nur was nicht nil ist, geht mit — der Server lässt den Rest, wie er
    /// ist. `gemeinsam: true` macht die Liste dort zugleich geteilt.
    public func updatePlaylist(_ id: String, name: String? = nil,
                               geteilt: Bool? = nil, gemeinsam: Bool? = nil) async throws {
        struct Body: Encodable { let name: String?, geteilt: Bool?, gemeinsam: Bool? }
        _ = try await request("POST", "/playlists/\(id)", body: Body(
            name: name, geteilt: geteilt, gemeinsam: gemeinsam))
    }

    public func deletePlaylist(_ id: String) async throws {
        _ = try await request("DELETE", "/playlists/\(id)")
    }

    public func addToPlaylist(_ id: String, itemId: String) async throws {
        struct Body: Encodable { let itemId: String }
        _ = try await request("POST", "/playlists/\(id)/items", body: Body(itemId: itemId))
    }

    public func removeFromPlaylist(_ id: String, itemId: String) async throws {
        _ = try await request("DELETE", "/playlists/\(id)/items/\(itemId)")
    }

    /// Die ganze neue Reihenfolge auf einmal — nicht einzelne Schritte, die
    /// sich mit jemand anderem überkreuzen könnten.
    public func orderPlaylist(_ id: String, itemIds: [String]) async throws {
        struct Body: Encodable { let itemIds: [String] }
        _ = try await request("POST", "/playlists/\(id)/order", body: Body(itemIds: itemIds))
    }

    // MARK: - Mein Stand

    public func saveProgress(itemId: String, position: Double, duration: Double,
                             frist: TimeInterval? = nil) async throws {
        struct Body: Encodable { let positionMs: Int64, durationMs: Int64 }
        _ = try await request("POST", "/items/\(itemId)/progress", body: Body(
            positionMs: Self.millisekunden(position), durationMs: Self.millisekunden(duration)),
            frist: frist)
    }

    /// Sekunden als Millisekunden. Ein Player ohne bekannte Länge meldet
    /// „keine Zahl" oder unendlich — die Umrechnung brächte die App zum Absturz.
    static func millisekunden(_ sekunden: Double) -> Int64 {
        guard sekunden.isFinite else { return 0 }
        return Int64(max(0, min(sekunden, 1e9)) * 1000)
    }

    public func markFinished(_ id: String) async throws {
        _ = try await request("POST", "/items/\(id)/finished")
    }

    public func clearFinished(_ id: String) async throws {
        _ = try await request("DELETE", "/items/\(id)/finished")
    }

    /// Bewertung 1–10; 0 löscht sie.
    public func rate(_ id: String, rating: Int, shared: Bool) async throws {
        struct Body: Encodable { let rating: Int, shared: Bool }
        _ = try await request("PUT", "/items/\(id)/rating", body: Body(rating: rating, shared: shared))
    }

    public func addToWatchlist(_ id: String) async throws {
        _ = try await request("PUT", "/watchlist/\(id)")
    }

    public func removeFromWatchlist(_ id: String) async throws {
        _ = try await request("DELETE", "/watchlist/\(id)")
    }

    /// Das Herz setzen — anders als die Merkliste nicht „will
    /// ich noch sehen", sondern „hat mir richtig gefallen".
    public func addFavorite(_ id: String) async throws {
        _ = try await request("PUT", "/favorites/\(id)")
    }

    public func removeFavorite(_ id: String) async throws {
        _ = try await request("DELETE", "/favorites/\(id)")
    }

    // MARK: - Wünsche

    /// Die Wünsche, die dieses Profil sieht. Ein einzelner Eintrag, den die
    /// App nicht lesen kann, fällt weg — die übrigen bleiben.
    public func wishes() async throws -> [Wish] {
        let liste: [Nachsichtig<Wish>]? = try await get("/wishes")
        return (liste ?? []).compactMap(\.wert)
    }

    public func wish(title: String, year: Int = 0) async throws -> Wish {
        struct Body: Encodable { let title: String, year: Int }
        return try await send("POST", "/wishes", body: Body(title: title, year: year))
    }

    /// Vorschläge von TMDb zu einer Eingabe (ab zwei Zeichen) — wie im
    /// Browser beim Wünschen. Ein älterer Server kennt den Weg nicht (404).
    public func wunschVorschlaege(_ text: String) async throws -> WunschVorschlaege {
        try await get("/wishes/vorschlaege", ["q": text])
    }

    /// Genau diesen Titel wünschen: mit TMDb- und IMDb-Kennung, damit der
    /// Besitzer weiss, welcher gemeint ist, und Doppel erkannt werden.
    public func wish(vorschlag v: WunschVorschlag) async throws -> Wish {
        struct Body: Encodable {
            let title: String, year: Int, art: String, tmdbId: String, imdbId: String, originaltitel: String
        }
        return try await send("POST", "/wishes", body: Body(
            title: v.titel, year: v.jahr ?? 0, art: v.art, tmdbId: v.tmdbId,
            imdbId: v.imdbId ?? "", originaltitel: v.originaltitel ?? ""))
    }

    /// Eine fehlende Staffel einer Serie wünschen, die schon da ist
    /// (StaffelLuecken.swift) — aus den Vorschlägen. Steht die Staffel
    /// inzwischen doch da, kommt `BobcineError.schonDa`.
    public func wish(vorschlag v: WunschVorschlag, staffel: Int) async throws -> Wish {
        struct Body: Encodable { let title: String, year: Int, art: String, tmdbId: String, staffel: Int }
        return try await send("POST", "/wishes", body: Body(
            title: v.titel, year: v.jahr ?? 0, art: "series", tmdbId: v.tmdbId, staffel: staffel))
    }

    /// Mehrere fehlende Staffeln wünschen — eine nach der anderen, jede ist
    /// ein eigener Wunsch. Zurück kommt der letzte; der erste Fehler bricht ab.
    public func wish(vorschlag v: WunschVorschlag, staffeln: [Int]) async throws -> Wish {
        var letzter: Wish?
        for nr in staffeln { letzter = try await wish(vorschlag: v, staffel: nr) }
        guard let letzter else {
            throw BobcineError.server(String(localized: "Das hat nicht geklappt.", bundle: .bobcineKit, locale: .bobcine), 400)
        }
        return letzter
    }

    /// Eine fehlende Staffel wünschen — von der Seite der Serie, mit ihrer
    /// TMDb-Kennung. Ein älterer Server schickt keine Kennung: dann geht es nicht.
    public func wish(serie d: ItemDetail, staffel: Int) async throws -> Wish {
        struct Body: Encodable { let title: String, year: Int, art: String, tmdbId: String, staffel: Int }
        guard let kennung = d.tmdbId, !kennung.isEmpty else {
            throw BobcineError.server(String(localized: "Das hat nicht geklappt.", bundle: .bobcineKit, locale: .bobcine), 400)
        }
        return try await send("POST", "/wishes", body: Body(
            title: d.item.title, year: d.item.year ?? 0, art: "series", tmdbId: kennung, staffel: staffel))
    }

    /// Eine fehlende Folge einer vorhandenen Staffel wünschen — wie im
    /// Browser (folgeWuenschen). Deckt ein offener Wunsch für die ganze
    /// Staffel sie schon, kommt dieser zurück.
    public func wish(serie d: ItemDetail, staffel: Int, folge: Int) async throws -> Wish {
        struct Body: Encodable { let title: String, year: Int, art: String, tmdbId: String, staffel: Int, folge: Int }
        guard let kennung = d.tmdbId, !kennung.isEmpty else {
            throw BobcineError.server(String(localized: "Das hat nicht geklappt.", bundle: .bobcineKit, locale: .bobcine), 400)
        }
        return try await send("POST", "/wishes", body: Body(
            title: d.item.title, year: d.item.year ?? 0, art: "series", tmdbId: kennung, staffel: staffel, folge: folge))
    }

    /// Alle fehlenden, schon gesendeten Staffeln und Folgen einer Serie auf
    /// einmal wünschen (POST /items/{id}/fehlende-wuenschen) — was schon
    /// gewünscht ist, bleibt.
    public func fehlendeWuenschen(serie id: String) async throws -> FehlendeGewuenscht {
        try await send("POST", "/items/\(id)/fehlende-wuenschen")
    }

    /// Das Poster einer fehlenden Staffel über Bobcine.
    public func staffelPosterURL(_ f: FehlendeStaffel) -> URL? { wunschPosterURL(pfad: f.poster) }

    /// Einen fehlenden Film einer Filmreihe wünschen (Issue #3) — derselbe
    /// Aufruf wie für einen Vorschlag, mit der TMDb-Kennung als Film. Liegt
    /// er inzwischen doch in der Mediathek, kommt `BobcineError.schonDa`.
    public func wish(fehlend f: FehlenderFilm) async throws -> Wish {
        struct Body: Encodable {
            let title: String, year: Int, art: String, tmdbId: String, imdbId: String, originaltitel: String
        }
        return try await send("POST", "/wishes", body: Body(
            title: f.titel, year: f.wunschJahr, art: "movie", tmdbId: String(f.tmdbId),
            imdbId: "", originaltitel: f.originaltitel ?? ""))
    }

    /// Das Poster eines fehlenden Films über Bobcine (der Server holt es von
    /// TMDb und bewahrt es auf), mit dem Bildschlüssel und `?w=` wie die
    /// anderen Bilder. Ohne Poster nil.
    /// Ein Bild, dessen Pfad der Server schon mitschickt („/api/v1/art/…/poster?v=3",
    /// etwa `Item.seriesPoster`) — mit dem Bildschlüssel und `?w=`; der
    /// Stand (`v`) bleibt erhalten.
    public func pfadBildURL(_ pfad: String?, breite: Int? = nil) -> URL? {
        guard let pfad, pfad.hasPrefix("/api/v1/"), token != nil,
              let teile = URLComponents(string: pfad) else { return nil }
        var q: [String: String] = [:]
        for item in teile.queryItems ?? [] where item.name == "v" {
            if let v = item.value, !v.isEmpty { q["v"] = v }
        }
        if let breite, breite > 0 { q["w"] = String(breite) }
        guard let mit = mitBildSchluessel(q) else { return nil }
        return url(String(teile.path.dropFirst("/api/v1".count)), mit)
    }

    public func fehlendPosterURL(_ f: FehlenderFilm, breite: Int? = nil) -> URL? {
        guard let pfad = f.poster, pfad.hasPrefix("/api/v1/"), token != nil else { return nil }
        var q: [String: String] = [:]
        if let breite, breite > 0 { q["w"] = String(breite) }
        guard let mit = mitBildSchluessel(q) else { return nil }
        return url(String(pfad.dropFirst("/api/v1".count)), mit)
    }

    /// Das Poster eines Vorschlags über Bobcine (der Server holt es von TMDb
    /// und bewahrt es auf).
    public func wunschPosterURL(_ v: WunschVorschlag) -> URL? { wunschPosterURL(pfad: v.poster) }

    /// Das Poster eines Wunschs über Bobcine, mit dem Schlüssel, den der
    /// Server auf diesem Weg nimmt (`istBildWeg`). Ohne Poster nil.
    public func wunschPosterURL(pfad: String?) -> URL? {
        guard let pfad, pfad.hasPrefix("/api/v1/"), token != nil,
              let q = Self.istBildWeg(pfad) ? mitBildSchluessel() : mitSchluessel() else { return nil }
        return url(String(pfad.dropFirst("/api/v1".count)), q)
    }

    /// Den eigenen offenen Wunsch löschen oder einen angeschlossenen
    /// verlassen (204). Ist der eigene schon in Arbeit oder erledigt,
    /// antwortet der Server mit 409 `nicht_offen` und einem Satz dazu.
    public func wunschLoeschen(_ id: String) async throws {
        _ = try await request("DELETE", "/wishes/\(id)")
    }

    // MARK: - Wiedergabe

    /// Der Plan für eine Datei. `profil` trägt die Grenzen der Stufe unter
    /// „Qualität" (`Qualitaet.profil`); ohne gilt das Gerät, wie es ist.
    public func plan(fileId: String, profil: DeviceProfile = .current) async throws -> PlanResponse {
        try await get("/stream/\(fileId)/plan", profil.query())
    }

    public func seekPoint(fileId: String, seconds: Double, profil: DeviceProfile = .current) async throws -> SeekPoint {
        var q = profil.query()
        q["t"] = String(Self.millisekunden(seconds) / 1000)
        return try await get("/stream/\(fileId)/seek", q)
    }

    /// Die Adresse, die AVPlayer bekommt.
    ///
    /// Der Medienschlüssel hängt als Abfrageparameter dran, nicht als
    /// Kopfzeile: AVPlayer lädt Segmente selbst nach, und dafür eigene
    /// Kopfzeilen mitzugeben, geht nur über nicht öffentliche
    /// Schnittstellen. Das Token selbst steht nie in der Adresse. Vor dem
    /// Aufruf `medienSchluesselHolen(erzwingen: true)` — das macht
    /// `Playback`.
    ///
    /// `spur` ist der Index einer Tonspur, wenn nicht die erste laufen
    /// soll. Die direkte Datei kennt den Parameter nicht — der Ton steckt
    /// im Strom —, darum geht es dann über HLS, das den Ton neu zusammen-
    /// setzt und nebenbei die Text-Untertitel als Spurgruppe mitbringt.
    /// `ohneDirekt`: Die Datei selbst liess sich nicht öffnen — über HLS
    /// packt der Server sie neu, und so geht sie meist doch.
    public func streamURL(for file: MediaFile, plan: PlaybackPlan,
                          startingAt seconds: Double = 0, spur: Int? = nil,
                          profil: DeviceProfile = .current, ohneDirekt: Bool = false) -> URL {
        var q = profil.query()
        if let mit = mitSchluessel(q) { q = mit }
        if let spur, spur >= 0 { q["spur"] = String(spur) }

        if !ohneDirekt, spur == nil, plan.direct, DeviceProfile.playsDirectly(container: file.container) {
            return url("/stream/\(file.id)", q)
        }
        // Sonst HLS — das kann jedes Apple-Gerät von Haus aus, samt Springen.
        return url("/stream/\(file.id)/hls/master.m3u8", q)
    }

    // MARK: - Chromecast

    /// Ein eigener Schlüssel nur für eine Datei (GET /me/cast-key?datei=):
    /// Die Adressen gehen an Googles Empfänger und sollen nicht die ganze
    /// Mediathek öffnen. Er öffnet nur Strom und Untertitel dieser Datei.
    public func castSchluessel(datei: String) async throws -> String {
        struct Antwort: Decodable { let key: String }
        let antwort: Antwort = try await get("/me/cast-key", ["datei": datei])
        return antwort.key
    }

    /// Die Adresse für den Chromecast: immer HLS (der Default Media
    /// Receiver kennt kein MKV, und HLS lässt ihn springen), mit dem Profil
    /// des Chromecasts und dem Cast-Schlüssel — nie mit dem Medienschlüssel.
    /// Noch mit der Serveradresse dieses Geräts; `CastAdresse.umschreiben`
    /// macht daraus die für den Chromecast.
    public func castStromURL(fileId: String, spur: Int?, schluessel: String) -> URL {
        var q = DeviceProfile.chromecast.query()
        q["key"] = schluessel
        if let spur, spur >= 0 { q["spur"] = String(spur) }
        return url("/stream/\(fileId)/hls/master.m3u8", q)
    }

    /// Eine Text-Untertitelspur als WebVTT für den Chromecast.
    public func castUntertitelURL(fileId: String, spur: Int, schluessel: String) -> URL {
        let datei = "\(spur).vtt"
        return url("/stream/\(fileId)/subtitles/\(datei)", ["key": schluessel])
    }

    /// Läuft diese Adresse über HLS? Danach richtet sich, ob der Player
    /// seine eigene Spurwahl für Untertitel anbieten kann.
    public static func istHLS(_ url: URL) -> Bool {
        url.path.hasSuffix("/hls/master.m3u8")
    }

    /// Eine Untertitelspur als WebVTT, mit dem Token als Kopfzeile. Die
    /// Zeiten darin gelten für die ganze Datei — der Player legt sie
    /// selbst über das Bild (`Untertitel.lesen`).
    ///
    /// Eingebettete Spuren zieht der Server erst aus der Datei; solange
    /// antwortet er 202 mit `{"code": "wird_vorbereitet"}` (und
    /// Retry-After: 3). Das ist JSON, kein WebVTT — dann kommt
    /// `BobcineError.abgelehnt` mit `untertitelWirdVorbereitet`, und der Player
    /// fragt etwas später noch einmal.
    public func untertitel(fileId: String, spur: Int) async throws -> String {
        let datei = "\(spur).vtt"
        let data = try await request("GET", "/stream/\(fileId)/subtitles/\(datei)")
        if Self.code(from: data) == Self.untertitelWirdVorbereitet {
            throw BobcineError.abgelehnt(code: Self.untertitelWirdVorbereitet, meldung: "", status: 202)
        }
        guard let text = String(data: data, encoding: .utf8) else {
            throw BobcineError.server(String(localized: "Diese Untertitel lassen sich nicht lesen.", bundle: .bobcineKit, locale: .bobcine), 422)
        }
        return text
    }

    /// Ohne Medienschlüssel nil: Die Sitzung holt ihn, bevor die
    /// Mediathek erscheint, also heisst das „nicht angemeldet".
    ///
    /// `stand`: der Stand des Bildes (`?v=` aus der Adresse, die der Server
    /// am Titel schickt) — mit ihm darf das Gerät das Bild ein Jahr lang
    /// aufbewahren; ein neues Bild hat einen anderen Stand. `breite`: wie
    /// viele Pixel breit das Bild höchstens gebraucht wird; der Server
    /// rechnet es einmal herunter (bildgroesse.go), statt für eine Kachel
    /// ein Poster von einem Megabyte zu schicken.
    public func artworkURL(itemId: String, kind: String = "poster",
                           stand: String? = nil, breite: Int? = nil) -> URL? {
        guard token != nil else { return nil }
        var q: [String: String] = [:]
        if let stand, !stand.isEmpty { q["v"] = stand }
        if let breite, breite > 0 { q["w"] = String(breite) }
        // Die bewegte Vorschau ist kein Bild: dort gilt nur der Medienschlüssel.
        guard let mit = kind == "vorschau" ? mitSchluessel(q) : mitBildSchluessel(q) else { return nil }
        return url("/art/\(itemId)/\(kind)", mit)
    }

    /// Die bewegte Vorschau: zwölf stumme Sekunden aus dem Film als MP4
    /// (H.264). Der Server schneidet sie beim ersten Abruf; gibt es keine,
    /// antwortet er mit 404, und das Bild bleibt stehen.
    public func vorschauURL(itemId: String) -> URL? {
        artworkURL(itemId: itemId, kind: "vorschau")
    }

    /// Das passende Bild zu einem Titel, mit Ersatz, wenn eins fehlt:
    /// hochkant Poster vor Standbild, breit Hintergrund vor Standbild vor
    /// Poster. Die Wahl steht am Titel (`posterArt`, `wideArt`), damit sie
    /// sich ohne Netz prüfen lässt.
    public func artworkURL(for item: Item, wide: Bool = false, breite: Int? = nil) -> URL? {
        let art = wide ? item.wideArt : item.posterArt
        return artworkURL(itemId: item.id, kind: art, stand: item.bildStand(art), breite: breite)
    }

    // MARK: - Verwaltung

    public func adminLibraries() async throws -> [Library] { try await get("/admin/libraries") }

    public func adminScan(libraryId: String) async throws {
        _ = try await request("POST", "/admin/libraries/\(libraryId)/scan")
    }

    /// Entfernt eine Bibliothek aus Bobcine. Die Dateien auf der Platte
    /// bleiben liegen — gelöscht wird nur, was Bobcine darüber weiss.
    public func adminDeleteLibrary(_ id: String) async throws {
        _ = try await request("DELETE", "/admin/libraries/\(id)")
    }

    /// Eine Filmreihe auflösen. Die Filme bleiben in der Mediathek; es
    /// verschwindet nur die Gruppierung.
    public func adminDissolveCollection(_ id: String) async throws {
        struct Body: Encodable { let aufgeloest: Bool }
        _ = try await request("POST", "/admin/collections/\(id)", body: Body(aufgeloest: true))
    }

    /// Den Vorspann einer Serie markieren — für alle, die sie schauen.
    /// Der Server verlangt zwischen einer Sekunde und zehn Minuten.
    public func adminSetIntro(seriesId: String, vonMs: Int64, bisMs: Int64) async throws {
        struct Body: Encodable { let vonMs: Int64, bisMs: Int64 }
        _ = try await request("PUT", "/admin/items/\(seriesId)/intro", body: Body(vonMs: vonMs, bisMs: bisMs))
    }

    /// Die Markierung wieder entfernen. Kapitel in den Dateien bleiben
    /// davon unberührt.
    public func adminClearIntro(seriesId: String) async throws {
        _ = try await request("DELETE", "/admin/items/\(seriesId)/intro")
    }

    /// Einen Wunsch annehmen (working), erfüllen (done), ablehnen
    /// (declined) oder wieder öffnen (open).
    public func adminSetWishState(_ id: String, state: String, note: String = "") async throws {
        struct Body: Encodable { let state: String, note: String }
        _ = try await request("PUT", "/admin/wishes/\(id)", body: Body(state: state, note: note))
    }

    /// Einen Wunsch ganz entfernen — jeden, auch einen erledigten (wie im
    /// Browser unter Verwaltung › Wünsche). Mitverwalter nur in ihrem Bereich.
    public func adminWunschLoeschen(_ id: String) async throws {
        _ = try await request("DELETE", "/admin/wishes/\(id)")
    }

    /// Zu Hause oder unterwegs, und warum — für Verwaltung › Dieses Gerät.
    /// Ein älterer Server kennt den Weg nicht (404).
    public func adminNetz() async throws -> NetzStand { try await get("/admin/netz") }

    /// Doppelte Titel, fehlende Dateien, nicht erkannte Titel.
    public func adminCleanup() async throws -> Aufraeumen { try await get("/admin/cleanup") }

    /// Bei mehreren Fassungen eines Titels: diese Datei soll gelten.
    public func adminFassungWaehlen(itemId: String, fileId: String) async throws {
        struct Body: Encodable { let fileId: String }
        _ = try await request("PUT", "/admin/items/\(itemId)/fassung", body: Body(fileId: fileId))
    }

    /// Eine Datei, die in Wahrheit ein anderer Film ist, wird ein eigener
    /// Titel — mit dem, was ihr Name hergibt, und eigenen Angaben danach.
    public func adminDateiAbtrennen(_ fileId: String) async throws {
        _ = try await request("POST", "/admin/files/\(fileId)/abtrennen")
    }

    /// Teile eines Films (Teil 1, 2, 3 …) zu einer Datei zusammenführen.
    /// Nur der Besitzer. Der Server antwortet gleich (202) und arbeitet im
    /// Hintergrund; die Teile legt er beiseite, statt sie zu löschen.
    public func adminTeileZusammenfuehren(_ itemId: String) async throws -> Auftrag {
        try await send("POST", "/admin/items/\(itemId)/teile-zusammenfuehren")
    }

    /// Alle Filmreihen, auch die aufgelösten — ohne ihre Filme.
    public func adminCollections() async throws -> [ReiheZeile] { try await get("/admin/collections") }

    /// Eine aufgelöste Filmreihe zurückholen.
    public func adminRestoreCollection(_ id: String) async throws {
        struct Body: Encodable { let aufgeloest: Bool }
        _ = try await request("POST", "/admin/collections/\(id)", body: Body(aufgeloest: false))
    }

    public func adminAccounts() async throws -> [KontoEintrag] { try await get("/admin/accounts") }

    /// Eine Einladung, die sieben Tage und einmal gilt — mit diesen
    /// Bibliotheken. Die Grenzen bleiben, wie der Server sie voreinstellt,
    /// genau wie beim Knopf im Browser. Für ein Kinderprofil mit
    /// `altersgrenze` (0, 6, 12, 16): Kinder-Vorgaben, keine ungeprüften
    /// Titel, kein Herunterladen — das setzt der Server.
    public func adminCreateInvite(libraries: [String], days: Int = 7,
                                  kinderprofil: Bool = false, altersgrenze: Int? = nil) async throws -> Einladung {
        struct Body: Encodable {
            let libraries: [String], limits: [String: String], days: Int
            let kinderprofil: Bool, altersgrenze: Int?
        }
        return try await send("POST", "/admin/invites", body: Body(
            libraries: libraries, limits: [:], days: days,
            kinderprofil: kinderprofil, altersgrenze: kinderprofil ? altersgrenze : nil))
    }

    /// Die offenen Einladungen — ohne Code. Mitverwalter sehen nur die eigenen.
    public func adminInvites() async throws -> [OffeneEinladung] {
        let liste: [OffeneEinladung]? = try await get("/admin/invites")
        return liste ?? []
    }

    /// Eine Einladung zurückziehen: Sie lässt sich danach nicht mehr einlösen.
    public func adminInviteZurueckziehen(_ kennung: String) async throws {
        _ = try await request("DELETE", "/admin/invites/\(kennung)")
    }

    /// Ein Profil entfernen — samt Verlauf, Merkliste, Bewertungen und
    /// eigenen Listen. Nur Besitzer und Vollzugriff; der Server verlangt
    /// die Bestätigung (Code der Verwaltungssperre), `Session.verwaltet`
    /// fragt danach.
    public func adminDeleteAccount(_ id: String) async throws {
        _ = try await request("DELETE", "/admin/accounts/\(id)")
    }

    // MARK: - Bibliotheken anlegen

    /// Die Unterordner eines Ordners auf dem Server — leer: die Startpunkte.
    /// Nur Besitzer und Vollzugriff. Es sind Ordner des Servers, nicht des
    /// Macs: Der Server liest die Filme, also wählt man dort.
    public func adminBrowse(pfad: String = "") async throws -> OrdnerListe {
        try await get("/admin/browse", pfad.isEmpty ? [:] : ["pfad": pfad])
    }

    /// Eine Bibliothek anlegen: `kind` ist „movie" oder „series". Der Server
    /// prüft den Ordner und lehnt einen ab, der schon zu einer anderen
    /// Bibliothek gehört.
    public func adminCreateLibrary(name: String, kind: String, path: String, language: String) async throws -> Library {
        struct Body: Encodable { let name: String, kind: String, path: String, language: String }
        return try await send("POST", "/admin/libraries", body: Body(name: name, kind: kind, path: path, language: language))
    }

    // MARK: - In MKV umwandeln

    /// ISO-Datei oder DVD-/Blu-ray-Ordner: Stand des einen Auftrags.
    public func adminScheibeStand() async throws -> ScheibenStand { try await get("/admin/cleanup/umwandeln") }

    /// Den Hauptfilm einer ISO-Datei oder eines Scheibenordners als MKV
    /// daneben legen. Der Pfad stammt aus der Liste des Servers (Aufräumen).
    public func adminScheibeUmwandeln(pfad: String) async throws -> Auftrag {
        struct Body: Encodable { let pfad: String }
        return try await send("POST", "/admin/cleanup/umwandeln", body: Body(pfad: pfad))
    }

    public func adminScheibeAbbrechen() async throws {
        _ = try await request("DELETE", "/admin/cleanup/umwandeln")
    }

    /// Ältere Dateiformate (AVI, WMV, MPG …), die sich in MKV umpacken lassen.
    public func adminMkvListe() async throws -> MkvListe { try await get("/admin/cleanup/mkv") }

    public func adminMkvStand() async throws -> MkvStand { try await get("/admin/cleanup/mkv/stand") }

    /// Dateien in die Warteschlange: bestimmte (`fileIds`) oder „alle"
    /// (ohne MP4/M4V). `originalBehalten`: das Original wandert in den
    /// Unterordner „.lumen-original" statt gelöscht zu werden.
    public func adminMkvUmwandeln(fileIds: [String] = [], alle: Bool = false,
                                  originalBehalten: Bool) async throws -> MkvEingereiht {
        struct Body: Encodable { let fileIds: [String]?, alle: Bool, original: String }
        return try await send("POST", "/admin/cleanup/mkv", body: Body(
            fileIds: fileIds.isEmpty ? nil : fileIds, alle: alle,
            original: originalBehalten ? "behalten" : "loeschen"))  // sprache: fest (Werte der Schnittstelle)
    }

    /// Die laufende Datei abbrechen und die Warteschlange leeren.
    public func adminMkvAbbrechen() async throws {
        _ = try await request("DELETE", "/admin/cleanup/mkv")
    }

    public func adminSessions() async throws -> Sessions { try await get("/admin/sessions") }

    public func adminStopSession(_ id: String) async throws {
        _ = try await request("DELETE", "/admin/sessions/\(id)")
    }

    public func adminLog(level: String = "all") async throws -> [LogLine] {
        let zeilen: [LogLine]? = try await get("/admin/log", level == "all" ? [:] : ["level": level])
        return zeilen ?? []
    }

    // MARK: - Bibliotheken: Takt und Metadaten

    /// Wie oft Bobcine von selbst nachsieht: alle `intervalMin` Minuten (0 =
    /// nur auf Knopfdruck), oder mit `scanAt` („HH:MM") täglich um diese Zeit.
    public func adminSetLibraryTakt(_ id: String, intervalMin: Int, scanAt: String) async throws {
        struct Body: Encodable { let intervalMin: Int, scanAt: String }
        _ = try await request("POST", "/admin/libraries/\(id)", body: Body(intervalMin: intervalMin, scanAt: scanAt))
    }

    /// Beschreibungen, Besetzung und Bilder einer Bibliothek (oder mit nil
    /// aller) noch einmal holen. Von Hand zugewiesene bleiben. Der Server
    /// antwortet gleich und holt im Hintergrund.
    public func adminMetadataReload(libraryId: String? = nil) async throws -> MetadatenAuftrag {
        var query: [String: String] = [:]
        if let libraryId, !libraryId.isEmpty { query["library"] = libraryId }
        return try await send("POST", "/admin/metadata/reload", query: query)
    }

    /// Die Metadaten eines einzelnen Titels noch einmal holen.
    public func adminItemReload(_ id: String) async throws {
        _ = try await request("POST", "/admin/items/\(id)/metadata/reload")
    }

    /// Was die Quelle zu einem Suchwort findet — auch ein Link von TMDb
    /// oder IMDb geht. Leeres Suchwort heisst: nach dem Titel suchen.
    public func adminItemSearch(_ id: String, query text: String, year: String = "") async throws -> [TitelTreffer] {
        var query: [String: String] = [:]
        let q = text.trimmingCharacters(in: .whitespacesAndNewlines)
        let jahr = year.trimmingCharacters(in: .whitespacesAndNewlines)
        if !q.isEmpty { query["q"] = q }
        if !jahr.isEmpty { query["year"] = jahr }
        return try await get("/admin/items/\(id)/metadata/search", query)
    }

    /// Einen Titel an den gewählten Eintrag der Quelle hängen.
    public func adminItemAssign(_ id: String, sourceId: String) async throws {
        struct Body: Encodable { let sourceId: String }
        _ = try await request("POST", "/admin/items/\(id)/metadata/assign", body: Body(sourceId: sourceId))
    }

    // MARK: - Gruppen und Rechte (Bestätigung nötig)

    /// Gruppen darf nur der Besitzer sehen und ändern. Jede Änderung hier
    /// verlangt eine Bestätigung — darum immer über `session.verwaltet`.
    public func adminGroups() async throws -> [Gruppe] { try await get("/admin/groups") }

    public func adminCreateGroup(name: String, verwaltung: Bool, vollzugriff: Bool = false,
                                 libraries: [String], limits: Limits) async throws -> Gruppe {
        try await send("POST", "/admin/groups", body: GruppenRumpf(
            name: name, verwaltung: verwaltung || vollzugriff, vollzugriff: vollzugriff,
            libraries: libraries, limits: limits))
    }

    public func adminUpdateGroup(_ id: String, name: String, verwaltung: Bool, vollzugriff: Bool = false,
                                 libraries: [String], limits: Limits) async throws -> Gruppe {
        try await send("PUT", "/admin/groups/\(id)", body: GruppenRumpf(
            name: name, verwaltung: verwaltung || vollzugriff, vollzugriff: vollzugriff,
            libraries: libraries, limits: limits))
    }

    /// Rechte direkt am Konto: "schauen", "verwalten" oder "voll"
    /// (Vollzugriff — alles wie der Besitzer). Verlangt eine Bestätigung.
    public func adminSetRolle(_ accountId: String, rolle: String) async throws {
        struct Body: Encodable { let rolle: String }
        _ = try await request("PUT", "/admin/accounts/\(accountId)/rolle", body: Body(rolle: rolle))
    }

    /// Eine Gruppe auflösen. Die Konten behalten ihre eigenen Einträge.
    public func adminDeleteGroup(_ id: String) async throws {
        _ = try await request("DELETE", "/admin/groups/\(id)")
    }

    /// Ein Konto in eine Gruppe stecken — leer heisst: aus der Gruppe nehmen.
    public func adminSetAccountGroup(_ accountId: String, groupId: String) async throws {
        struct Body: Encodable { let groupId: String }
        _ = try await request("PUT", "/admin/accounts/\(accountId)/group", body: Body(groupId: groupId))
    }

    /// Die eigenen Grenzen und Bibliotheken eines Kontos. In einer Gruppe
    /// ruhen sie, solange es drin ist.
    public func adminSetAccountLimits(_ accountId: String, limits: Limits, libraries: [String]) async throws {
        struct Body: Encodable { let limits: Limits, libraries: [String] }
        _ = try await request("PUT", "/admin/accounts/\(accountId)/limits",
                              body: Body(limits: limits, libraries: libraries))
    }

    // MARK: - Updates (nur der Besitzer)

    public func adminUpdate() async throws -> UpdateStand { try await get("/admin/update") }

    /// Jetzt bei GitHub nachsehen. Die Antwort ist der neue Stand.
    public func adminUpdateCheck() async throws -> UpdateStand { try await send("POST", "/admin/update/check") }

    /// Einstellungen speichern. `token` nil lässt das Token, wie es ist;
    /// leer entfernt es; sonst ersetzt es das alte.
    public func adminUpdateSettings(pruefen: String, pruefZeit: String, auto: String,
                                    fensterVon: String, fensterBis: String,
                                    token: String? = nil) async throws -> UpdateStand {
        struct Body: Encodable {
            let pruefen: String, pruefZeit: String, auto: String
            let fensterVon: String, fensterBis: String
            let token: String?
        }
        return try await send("POST", "/admin/update/settings", body: Body(
            pruefen: pruefen, pruefZeit: pruefZeit, auto: auto,
            fensterVon: fensterVon, fensterBis: fensterBis, token: token))
    }

    /// Die neueste Fassung einsetzen. Laufen Wiedergaben, antwortet der
    /// Server mit 409 — erst mit `trotzdem` setzt er sie dann ein.
    public func adminUpdateRun(trotzdem: Bool = false) async throws -> UpdateLauf {
        try await send("POST", "/admin/update/run", query: trotzdem ? ["trotzdem": "1"] : [:])
    }

    /// Version, freier Platz, letzte Sicherung. Darf jeder, der verwaltet.
    public func adminOverview() async throws -> Uebersicht { try await get("/admin/overview") }
    public func adminDownloads() async throws -> DownloadWarteschlange { try await get("/admin/downloads") }

    // MARK: - Sicherung (nur der Besitzer)

    /// Die vorhandenen Sicherungen, wann zuletzt gesichert wurde und ob
    /// das geklappt hat.
    public func adminBackups() async throws -> Sicherungen { try await get("/admin/backups") }

    /// Jetzt sichern statt erst nachts. Die Antwort ist dieselbe wie bei
    /// `adminBackups`, schon mit der neuen Sicherung.
    public func adminBackupNow() async throws -> Sicherungen { try await send("POST", "/admin/backups") }

    /// Sicherung `nr` zurückholen. Der Server antwortet noch, legt sie
    /// bereit und startet dann neu — eine Sekunde später ist er für eine
    /// Weile nicht erreichbar.
    public func adminRestoreBackup(_ nr: Int) async throws -> Wiederherstellung {
        try await send("POST", "/admin/backups/\(nr)/restore")
    }

    // MARK: - Verwaltungssperre

    /// Welche Sperre diese Person hat und ob sie gerade offen ist. Geht
    /// auch gesperrt — sonst käme niemand je hinein.
    public func adminLock() async throws -> Verwaltungssperre { try await get("/admin/lock") }

    /// PIN, Passwort oder Code aus der Authenticator-App. Stimmt er, hält
    /// der Client das Token und schickt es von nun an mit. Stimmt er nicht,
    /// antwortet der Server mit 403 „das stimmt nicht", nach zu vielen
    /// Versuchen mit 429.
    public func adminUnlock(code: String) async throws -> Entsperrung {
        struct Body: Encodable { let code: String }
        let result: Entsperrung = try await send("POST", "/admin/unlock", body: Body(code: code))
        adminToken = result.token
        return result
    }

    /// Die Verwaltung wieder zusperren — auf dem Server und hier.
    public func adminRelock() async throws {
        _ = try await request("POST", "/admin/relock")
        adminToken = nil
    }

    /// Den Anlauf zu einer Authenticator-App holen: QR-Code und Geheimnis.
    /// Gilt erst, wenn `adminSetLock(kind: "totp", code:)` einen Code daraus
    /// bestätigt.
    public func adminLockTOTPBegin() async throws -> TOTPEinrichtung {
        try await send("POST", "/admin/lock/totp")
    }

    /// Die eigene Sperre setzen: `none` (mit leerem `secret`), `pin` oder
    /// `password` mit dem Geheimnis, `totp` mit einem Code aus der eben
    /// eingerichteten App. Die Antwort bringt ein frisches Token mit, damit
    /// die Person nicht gleich ausgesperrt ist.
    /// Die Sprache des Servers setzen: die Vorgabe für alle Profile ohne
    /// eigene Wahl und für den Bildschirm vor der Anmeldung. Nur für den
    /// Besitzer und wer Vollzugriff hat; nur auf dem Mac angeboten.
    public func adminSpracheSetzen(_ sprache: String) async throws {
        struct Body: Encodable { let sprache: String }
        _ = try await request("PUT", "/admin/sprache", body: Body(sprache: sprache))
    }

    public func adminSetLock(kind: String, secret: String = "", code: String = "") async throws -> Entsperrung {
        struct Body: Encodable { let kind: String, secret: String, code: String }
        let result: Entsperrung = try await send("PUT", "/admin/lock", body: Body(
            kind: kind, secret: secret, code: code))
        adminToken = result.token
        return result
    }
}

// MARK: - Fehler

public enum BobcineError: Error, LocalizedError, Sendable {
    case unreachable(any Error)
    case signedOut
    case server(String, Int)
    case mismatch(path: String, underlying: any Error)
    /// Die Verwaltung ist gesperrt (HTTP 423). Dabei steht, womit:
    /// pin, password oder totp — danach richtet sich der Entsperr-Dialog.
    case locked(String)
    /// Von unterwegs gibt es keine Profilauswahl (HTTP 403 mit `code`
    /// „unterwegs"). Dabei steht die Meldung des Servers.
    case unterwegs(String)
    /// Unverschlüsselt aus dem Internet (HTTP 403 mit `code`
    /// „nur_verschluesselt"): Der Server nennt die Adresse, unter der es geht.
    case nurVerschluesselt(URL?, meldung: String)
    /// Von aussen mit einem Zertifikat, das dieses Gerät nicht kennt, und
    /// ohne etwas, womit der Server sich ausweisen könnte (noch nie
    /// angemeldet): Es geht nichts Geheimes dorthin.
    case unbekanntesGeraet
    /// Rechte ändern verlangt PIN, Passwort oder Code noch einmal (HTTP
    /// 428 mit `code` „bestaetigen"); `falsch`: der mitgeschickte stimmte
    /// nicht (HTTP 403).
    case bestaetigen(falsch: Bool)
    /// Eine Antwort mit fester Kennung (`APIClient.bekannteCodes`): die App
    /// sagt dazu einen eigenen, übersetzbaren Satz.
    case abgelehnt(code: String, meldung: String, status: Int)
    /// Nach einem Zurücksetzen durch die Verwaltung (HTTP 409 mit `code`
    /// „neue_pin_noetig"): Mit dem Einmal-Code gibt es erst eine Anmeldung,
    /// wenn die Person ihren eigenen Schutz festlegt — `art`: pin oder
    /// password. Dabei steht die Meldung des Servers.
    case neuerSchutzNoetig(art: String, meldung: String)
    /// Ein Wunsch nach etwas, das schon in der Bibliothek steht (HTTP 409
    /// mit `code` „schon_da"): `itemId` ist der Titel, den die App dann
    /// zum Ansehen öffnet; dabei der Satz des Servers.
    case schonDa(itemId: String, meldung: String)
    /// Unter der Adresse von aussen antwortet ein anderer Server als zu
    /// Hause (die Kennung in /hello passt nicht, oder er kann nicht
    /// beweisen, dass er das Token kennt). Das Token geht dort nicht hin.
    case andererServer
    /// Der Server unter der Adresse von aussen kennt den Beweis nicht (älter
    /// als die App). Die Kennung allein reicht nicht — kein Token dorthin.
    case serverZuAlt
    /// Unter der Adresse zu Hause antwortet etwas, das den Beweis nicht
    /// erbringt — bei einem Server, der ihn dort schon einmal erbracht hat
    /// (`ServerEintrag.heimBeweis`). Ein fremdes Netz mit derselben
    /// Adresse: Das Token geht nicht hin.
    case heimNichtBewiesen

    /// Die Adresse von aussen wird nicht benutzt (`Aussenweg`): ein anderer
    /// Server oder einer ohne Beweis.
    public var aussenAbgelehnt: Bool {
        switch self {
        case .andererServer, .serverZuAlt: true
        default: false
        }
    }

    /// Der Titel bei „schon da" — sonst nil.
    public var schonDaItemId: String? {
        if case .schonDa(let id, _) = self, !id.isEmpty { return id }
        return nil
    }

    /// Der HTTP-Status, falls der Server geantwortet hat.
    public var status: Int? {
        switch self {
        case .server(_, let s): s
        case .abgelehnt(_, _, let s): s
        case .neuerSchutzNoetig, .schonDa: 409
        case .signedOut: 401
        case .locked: 423
        default: nil
        }
    }

    /// Die feste Kennung einer Antwort, falls es eine gab.
    public var code: String? {
        if case .abgelehnt(let code, _, _) = self { return code }
        if case .neuerSchutzNoetig = self { return "neue_pin_noetig" }
        if case .schonDa = self { return "schon_da" }
        return nil
    }

    /// Kennt der Server diesen Weg noch nicht? Dann blendet die App die
    /// Funktion still aus, statt einen Fehler zu zeigen — der Server und
    /// die Apps werden nicht immer gleichzeitig aktualisiert.
    public static func fehltAufServer(_ error: any Error) -> Bool {
        guard let s = (error as? BobcineError)?.status else { return false }
        return s == 404 || s == 405 || s == 501
    }

    /// Über http käme alles im Klartext durchs Internet.
    static var unverschluesselt: String {
        String(localized: "Unter dieser Adresse geht es nur unverschlüsselt. Bobcine schickt deine Anmeldung nicht so durchs Internet.", bundle: .bobcineKit, locale: .bobcine)
    }

    public var errorDescription: String? {
        switch self {
        case .unreachable:
            String(localized: "Der Server ist nicht erreichbar. Läuft er, und ist dieses Gerät im gleichen Netz?",
                   bundle: .bobcineKit, locale: .bobcine)
        case .signedOut:
            String(localized: "Die Anmeldung gilt nicht mehr.", bundle: .bobcineKit, locale: .bobcine)
        case .server(let message, _):
            message
        case .mismatch(let path, _):
            String(localized: "Die Antwort von \(path) war nicht lesbar. Vermutlich passen App und Server nicht zusammen.",
                   bundle: .bobcineKit, locale: .bobcine)
        case .locked:
            String(localized: "Die Verwaltung ist gesperrt.", bundle: .bobcineKit, locale: .bobcine)
        case .unterwegs(let message):
            message
        case .neuerSchutzNoetig(_, let meldung), .schonDa(_, let meldung), .nurVerschluesselt(_, let meldung):
            meldung
        case .unbekanntesGeraet:
            String(localized: "Dieses Gerät kennt deinen Server noch nicht. Melde dich einmal zu Hause im WLAN an – danach geht es auch unterwegs. Oder öffne den Link „Neues Gerät“ aus der Verwaltung.", bundle: .bobcineKit, locale: .bobcine)
        case .andererServer:
            String(localized: "Unter deiner Adresse für unterwegs antwortet ein anderer Server. Bobcine schickt deine Anmeldung nicht dorthin — prüf die eigene Adresse unter „Von aussen erreichbar“.",
                   bundle: .bobcineKit, locale: .bobcine)
        case .serverZuAlt:
            String(localized: "Server zu alt für den Wechsel nach unterwegs — Bobcine auf dem Server aktualisieren.",
                   bundle: .bobcineKit, locale: .bobcine)
        case .heimNichtBewiesen:
            String(localized: "Unter der Heimadresse antwortet ein Gerät, das sich nicht als dein Server ausweisen kann — Anmeldung nicht gesendet. Das kommt auch vor, wenn dieses Gerät anderswo abgemeldet wurde (etwa nach einer PIN-Änderung) oder der Server neu aufgesetzt oder anders eingerichtet ist. Bist du zu Hause in deinem eigenen WLAN, entferne ihn aus der Serverliste und füge ihn neu hinzu.",
                   bundle: .bobcineKit, locale: .bobcine)
        case .bestaetigen(let falsch):
            falsch ? String(localized: "Das stimmt nicht.", bundle: .bobcineKit, locale: .bobcine)
                : String(localized: "Zur Sicherheit braucht es noch einmal deinen PIN, dein Passwort oder den Code aus der Authenticator-App.", bundle: .bobcineKit, locale: .bobcine)
        case .abgelehnt(let code, let meldung, _):
            switch code {
            case "falsch":
                String(localized: "Das stimmt nicht.", bundle: .bobcineKit, locale: .bobcine)
            case "verwaltung_braucht_sperre":
                String(localized: "Wer verwalten darf, braucht einen PIN oder ein Passwort. Ohne geht es bei diesem Profil nicht.", bundle: .bobcineKit, locale: .bobcine)
            case "kein_download":
                String(localized: "Für dein Profil sind Downloads ausgeschaltet.", bundle: .bobcineKit, locale: .bobcine)
            case "zu_viele_downloads":
                String(localized: "Du hast schon so viele Titel heruntergeladen, wie dein Profil darf. Lösche zuerst einen.", bundle: .bobcineKit, locale: .bobcine)
            // Bobcine Plus/Pro: ein neutraler Satz, kein Preis, kein Link
            // (App-Store-Regeln, siehe Lizenz.swift).
            case "plus_noetig":
                String(localized: "Diese Funktion gehört zu Bobcine Plus – der Besitzer kann sie freischalten.", bundle: .bobcineKit, locale: .bobcine)
            case "pro_noetig":
                String(localized: "Diese Funktion gehört zu Bobcine Pro – der Besitzer kann sie freischalten.", bundle: .bobcineKit, locale: .bobcine)
            default:
                meldung
            }
        }
    }
}

// MARK: - Datum

extension JSONDecoder {
    /// Go schreibt Zeiten als RFC 3339 — mal mit Bruchteilen von Sekunden,
    /// mal ohne. Die eingebaute `.iso8601`-Behandlung kann nur eine der
    /// beiden Formen; beide zu können ist hier keine Feinheit, sondern der
    /// Unterschied zwischen „läuft“ und „jede Antwort unlesbar“.
    public static var bobcine: JSONDecoder {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { decoder in
            let text = try decoder.singleValueContainer().decode(String.self)
            if let date = rfc3339WithFraction.date(from: text) { return date }
            if let date = rfc3339Plain.date(from: text) { return date }
            throw DecodingError.dataCorrupted(.init(
                codingPath: decoder.codingPath,
                debugDescription: "Unbekanntes Zeitformat: \(text)"))
        }
        return d
    }

    private static let rfc3339WithFraction: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let rfc3339Plain: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()
}

/// Was eine Gruppe ausmacht — beim Anlegen und beim Ändern derselbe Rumpf.
private struct GruppenRumpf: Encodable {
    let name: String
    let verwaltung: Bool
    var vollzugriff = false
    let libraries: [String]
    let limits: Limits
}

/// Kleiner Umschlag, damit `request` einen beliebigen Rumpf nehmen kann.
private struct AnyEncodable: Encodable {
    private let encodeIt: (Encoder) throws -> Void
    init(_ wrapped: any Encodable) { encodeIt = wrapped.encode(to:) }
    func encode(to encoder: Encoder) throws { try encodeIt(encoder) }
}
