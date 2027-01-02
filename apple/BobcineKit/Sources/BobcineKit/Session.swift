// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import Foundation
import Network
import Observation

/// Der Zustand der App: welcher Server, wer angemeldet ist, was zu sehen ist.
///
/// Eine einzige Stelle, an der das steht — die Ansichten lesen daraus und
/// rufen die Methoden auf, mehr nicht.
@MainActor
@Observable
public final class Session {

    public enum Stage: Equatable {
        case startingUp
        case needsServer(String?)       // noch kein Server, ggf. mit Fehlermeldung
        /// Der gespeicherte Server antwortet nicht. Die App versucht es von
        /// selbst weiter und geht hinein, sobald er es tut.
        case unerreichbar(Unerreichbar)
        case choosingServer             // mehrere gespeichert: welcher?
        case needsSetup                 // Server läuft, aber niemand hat ihn eingerichtet
        case choosingProfile([ProfileCard])
        case unlocking(ProfileCard)
        /// Von unterwegs: keine Profilauswahl, sondern Profilname und PIN
        /// oder Passwort — oder ein Code von einem angemeldeten Gerät.
        case unterwegs
        case signedIn(Me)
    }

    public private(set) var stage: Stage = .startingUp
    public private(set) var serverVersion: String = ""
    public private(set) var hasFFmpeg = true
    /// Die Lizenz, wie der Server sie nennt (SPDX-Kennung).
    public private(set) var license: String = ""
    public var lastError: String?
    /// Mac: Beim ersten Start in der App Sandbox liess sich die gespeicherte
    /// Anmeldung nicht übernehmen (`SandboxUebernahme`). Die App sagt dann
    /// einmal „bitte neu anmelden", statt still vor der Profilauswahl zu stehen.
    public var anmeldungNachSandboxVerloren = false

    // MARK: Sprache

    /// Die Sprache, in der die App gerade spricht („de-CH" … „en-GB") —
    /// die des Profils, vor der Anmeldung die des Servers. Die Ansichten
    /// lesen sie für `.environment(\.locale, …)` und bauen sich neu auf,
    /// wenn sie wechselt. Siehe `Sprache`.
    public private(set) var sprache: String = Sprache.aktuell
    /// Was der Server vorgibt (GET /hello → `sprache`); nil bei einem
    /// älteren Server, der keine Sprache kennt.
    public private(set) var serverSprache: String?
    /// Die Sprachen, die der Server anbietet — sonst die fünf der App.
    public private(set) var sprachen: [SprachAngebot] = Sprache.alle

    /// Die Locale zur Sprache — für `.environment(\.locale, …)`.
    public var locale: Locale { Locale(identifier: sprache) }

    /// Ein Einladungscode, der über einen Link hereinkam, bis die Ansicht
    /// ihn abholt.
    public var pendingInvite: String?
    /// Ein Link „Neues Gerät" oder eine Einladung, die noch bestätigt werden
    /// muss.
    public var verbindungslink: Verbindungslink?
    /// Ein Link zu einem Server, bei dem dieses Gerät schon angemeldet ist:
    /// Das sagt die App, statt still nichts zu tun.
    public var linkSchonAngemeldet = false
    /// Mit welchem Server sich die App nach einem Link gerade verbindet —
    /// das darf unterwegs ein paar Sekunden dauern, und man soll es sehen.
    public private(set) var linkVerbindet: String?

    /// Kennt die App den Server aus dem Link schon?
    public func bekannt(_ link: Verbindungslink) -> Bool {
        link.kennung.map { k in server.contains { $0.kennung == k } } ?? false
    }

    /// Mit dem Server aus dem Link verbinden — nach der Rückfrage. Trägt der
    /// Link eine Einladung, geht danach ihr Formular auf, aber nur bei diesem
    /// Server: Scheitert das Verbinden, ist der Code vergessen.
    public func linkVerbinden(_ link: Verbindungslink) async {
        verbindungslink = nil
        pendingInvite = nil
        linkSchonAngemeldet = false
        linkVerbindet = link.adresseKurz
        Spur.sagen("Link: bestätigt, mit Einladung \(link.einladung != nil)")
        defer {
            linkVerbindet = nil
            Spur.sagen("Link: fertig, Einladung wartet \(pendingInvite != nil), schon angemeldet \(linkSchonAngemeldet)")
        }
        // Hier schon angemeldet: Die Adresse kommt dazu, und der Server beweist
        // sich wie jeder Weg von aussen. Nicht erst dort anklopfen — im eigenen
        // WLAN führt der Name von aussen oft nirgendwohin, und die App stünde
        // danach ohne Anmeldung vor dem Adressfeld.
        if let k = link.kennung, let drin = await angemeldetBei(kennung: k) {
            let wege = [link.adresse] + Aussenweg.aussenwege(drin).filter { $0 != link.adresse }
            store.aussenListeVomServer(id: drin.id, adressen: wege.map(\.absoluteString), leeren: false)
            listeAuffrischen()
            await serverWaehlen(server.first { $0.id == drin.id } ?? drin)
        } else {
            await useServer(address: link.adresse.absoluteString, fingerabdruck: link.zertifikat, kennung: link.kennung, link: link)
        }
        switch stage {
        case .signedIn:
            if let code = link.einladung { pendingInvite = code } else { linkSchonAngemeldet = true }
        case .choosingProfile, .unlocking, .unterwegs:
            pendingInvite = link.einladung
        case .startingUp, .needsServer, .unerreichbar, .choosingServer, .needsSetup:
            break
        }
    }

    private func angemeldetBei(kennung: String) async -> ServerEintrag? {
        for s in server where s.kennung == kennung {
            if await tokenLesen(s.id) != nil { return s }
        }
        return nil
    }

    /// Was zu einem Link zu sagen ist, mit dem das Verbinden nicht ging.
    nonisolated static func linkText(_ error: any Error, _ link: Verbindungslink) -> String {
        switch error as? BobcineError {
        case .unreachable?:
            String(localized: "Der Server \(link.adresseKurz) antwortet gerade nicht. Ist er eingeschaltet, und hat dein Gerät Internet? Bist du im selben WLAN wie er, schalte das WLAN kurz aus und versuch es noch einmal.", bundle: .bobcineKit, locale: .bobcine)
        case .unbekanntesGeraet?:
            String(localized: "Verbunden wurde nichts: Der Server weist sich anders aus, als es im Link steht. Vielleicht wurde er neu eingerichtet – lass dir einen neuen Link schicken.", bundle: .bobcineKit, locale: .bobcine)
        case .andererServer?:
            String(localized: "Verbunden wurde nichts: Unter dieser Adresse antwortet ein anderer Server als der im Link. Lass dir einen neuen Link schicken.", bundle: .bobcineKit, locale: .bobcine)
        default: text(error)
        }
    }

    public private(set) var client: APIClient
    private let store: TokenStore

    /// Die gespeicherten Server, wie der Bildschirm „Server" sie zeigt.
    public private(set) var server: [ServerEintrag] = []
    /// Mit welchem davon die App gerade redet.
    public private(set) var aktiverServer: ServerEintrag?
    /// Ob die App gerade über die Adresse von aussen spricht (`Aussenweg`)
    /// — sonst über die im Heimnetz. Gilt für `aktiverServer`.
    public private(set) var ueberAussen = false
    /// Bei welchem Server es in dieser Sitzung zuletzt von aussen ging —
    /// dort kommt beim nächsten Verbinden zuerst dieser Weg dran, bis das
    /// Netz wechselt (`netzGewechselt`).
    @ObservationIgnored private var zuletztAussen: String?
    /// Meldet, wenn das Netz wechselt (WLAN ↔ mobil).
    @ObservationIgnored private var netzWaechter: NWPathMonitor?
    @ObservationIgnored private var netzArbeit: Task<Void, Never>?

    /// Die Adresse, über die gerade gesprochen wird — ohne http://.
    public var aktiveAdresseKurz: String? {
        guard let s = aktiverServer else { return nil }
        return ueberAussen ? (s.zuletztAussen.map(ServerEintrag.kurz) ?? s.adresseAussenKurz ?? s.adresseKurz) : s.adresseKurz
    }
    /// Für welche Server dieses Gerät ein Token hat — die Liste zeigt dort
    /// „angemeldet". Wer damit angemeldet ist, steht hier nicht.
    public private(set) var angemeldeteServer: Set<String> = []
    /// Die Adresse, die beim Scheitern schon im Feld stehen soll — damit
    /// „nicht erreichbar" nicht heisst, alles neu zu tippen.
    public private(set) var adressVorschlag: String?

    /// `netz`: in Tests eine Sitzung mit Attrappe.
    public init(store: TokenStore = .shared, netz: URLSession = .shared) {
        self.store = store
        let liste = store.server
        let letzter = store.zuletztBenutzt.flatMap { id in liste.first { $0.id == id } }
        let url = letzter?.adresse ?? URL(string: "http://bobcine.local:8097")!
        // Ohne Token: das liest `start` → `verbinden` aus dem Schlüsselbund,
        // abseits des Hauptfadens. Ein gesperrter Schlüsselbund soll den
        // ersten Bildschirm nicht aufhalten.
        let client = APIClient(baseURL: url, session: netz)
        self.client = client
        self.server = liste
        self.aktiverServer = letzter
        Task { [weak self] in
            await client.setAbmeldeHandler { [weak self] in
                Task { @MainActor in await self?.anmeldungAbgelaufen() }
            }
            await client.setErreichbarkeit { [weak self] da in
                Task { @MainActor in self?.erreichbarkeitGemeldet(da) }
            }
        }
    }

    // MARK: - Der Server antwortet nicht

    /// Angemeldet, aber der Server antwortet gerade nicht. Die Apps sagen es
    /// oben auf der Seite; die Sitzung versucht es von selbst weiter.
    public private(set) var ohneServer = false
    /// Zählt jede Rückkehr des Servers — Seiten, die nicht laden konnten,
    /// laden daran neu.
    public private(set) var wiederDa = 0
    /// Sucht den Server, bis er wieder antwortet.
    @ObservationIgnored private var suche: Task<Void, Never>?
    /// Zeigt nach `Wacht.geduld` die Seite statt des Rads.
    @ObservationIgnored private var geduld: Task<Void, Never>?
    /// Was die Wege zum Server beim letzten Versuch ergaben.
    @ObservationIgnored private var gescheitert: [Unerreichbar.Versuch] = []
    @ObservationIgnored private var lokalGesperrt = false

    /// Der Client hat gemerkt, dass der Server nicht mehr antwortet — oder
    /// wieder.
    private func erreichbarkeitGemeldet(_ da: Bool) {
        guard case .signedIn = stage else { return }
        if da {
            if ohneServer, suche == nil { zurueckgekehrt() }
        } else if !ohneServer {
            ohneServer = true
            suchen()
        }
    }

    private func zurueckgekehrt() {
        ohneServer = false
        wiederDa &+= 1
    }

    /// In Abständen wieder versuchen, bis der Server antwortet. `gleich`:
    /// der erste Versuch ohne Pause (jemand hat getippt, das Netz ist neu).
    private func suchen(gleich: Bool = false) {
        suche?.cancel()
        suche = Task { [weak self] in
            var versuch = 0
            while !Task.isCancelled {
                if !(gleich && versuch == 0) {
                    try? await Task.sleep(for: .seconds(Wacht.pause(versuch)))
                }
                versuch += 1
                guard !Task.isCancelled, let self else { return }
                switch self.stage {
                case .signedIn:
                    guard self.ohneServer else { return self.suche = nil }
                    guard await self.wegNeuWaehlen() else { continue }
                    guard !Task.isCancelled else { return }
                    self.suche = nil
                    self.zurueckgekehrt()
                    await self.refreshMe()
                    return
                case .unerreichbar(var u):
                    u.sucht = true
                    self.stage = .unerreichbar(u)
                    await self.connect(still: true)
                    guard !Task.isCancelled else { return }
                    if case .unerreichbar = self.stage { continue }
                    self.suche = nil
                    return
                default:
                    self.suche = nil
                    return
                }
            }
        }
    }

    /// „Erneut versuchen" — oder die App kommt nach vorn: nicht auf die
    /// nächste Runde warten.
    public func erneutVerbinden() {
        switch stage {
        case .unerreichbar(var u):
            u.sucht = true
            stage = .unerreichbar(u)
            suchen(gleich: true)
        case .signedIn:
            if ohneServer { suchen(gleich: true) }
        default: break
        }
    }

    /// Die App ist wieder vorn. War sie länger weg, steht womöglich eine
    /// Seite da, deren Server inzwischen fehlt.
    public func wiederVorn() {
        erneutVerbinden()
        guard case .signedIn = stage, !ohneServer else { return }
        Task { [client] in
            let da = await client.istDa()
            await client.erreichbarkeitMelden(da)
        }
    }

    private func suchenAufhoeren() {
        suche?.cancel()
        suche = nil
        geduld?.cancel()
        geduld = nil
        ohneServer = false
    }

    /// Dreht sich das Rad beim Verbinden zu lange, kommt die Seite — der
    /// Versuch läuft weiter und führt noch hinein, wenn er gelingt.
    private func geduldBeginnen() {
        geduld?.cancel()
        geduld = Task { [weak self] in
            try? await Task.sleep(for: .seconds(Wacht.geduld))
            guard !Task.isCancelled, let self, case .startingUp = self.stage, self.aktiverServer != nil else { return }
            self.stage = .unerreichbar(self.standDerSuche(sucht: true))
        }
    }

    private func standDerSuche(sucht: Bool) -> Unerreichbar {
        let e = aktiverServer
        var versuche: [Unerreichbar.Versuch] = []
        if let e {
            let wege: [(URL, Bool)] = [(e.adresse, false)]
                // Ohne Anmeldung geht es nie nach aussen (Aussenweg.waehlen).
                + (angemeldeteServer.contains(e.id) ? Aussenweg.aussenwege(e).map { ($0, true) } : [])
            for (url, aussen) in wege {
                let adresse = ServerEintrag.kurz(url)
                versuche.append(gescheitert.last { $0.aussen == aussen && $0.adresse == adresse }
                    ?? .init(adresse: adresse, aussen: aussen, grund: nil))
            }
        }
        let ohneNetz = netzWaechter.map { $0.currentPath.status == .unsatisfied } ?? false
        var stand = Unerreichbar(name: e?.name ?? "", versuche: versuche, ohneNetz: ohneNetz, sucht: sucht)
        stand.lokalGesperrt = lokalGesperrt
        return stand
    }

    /// Fehler, bei denen es lohnt, es von selbst wieder zu versuchen: keine
    /// Antwort, oder der Server ist gerade überlastet.
    nonisolated static func vorbeigehend(_ error: any Error) -> Bool {
        switch error as? BobcineError {
        case .unreachable?: return true
        case .server(_, let status)?: return status == 429 || status >= 500
        default: return false
        }
    }

    /// Ein Versuch ist gescheitert: die Seite dazu, und weiter suchen.
    private func nichtErreichbar(_ error: any Error) {
        geduld?.cancel()
        geduld = nil
        adressVorschlag = aktiverServer?.adresseKurz
        // Auch ein abgebrochener Versuch sagt nichts gegen den Server: weiter
        // suchen, statt vor dem Adressfeld zu enden.
        guard aktiverServer != nil, Self.vorbeigehend(error) || APIClient.istAbbruch(error) else {
            suche = nil
            stage = .needsServer(Self.text(error))
            return
        }
        if gescheitert.isEmpty, let e = aktiverServer {
            // /hello kam an, erst danach riss es ab.
            gescheitert = [.init(adresse: ueberAussen ? ServerEintrag.kurz(e.zuletztAussen ?? e.adresseAussen ?? e.adresse) : e.adresseKurz,
                                 aussen: ueberAussen, grund: Unerreichbar.grund(error))]
        }
        stage = .unerreichbar(standDerSuche(sucht: false))
        if suche == nil { suchen() }
    }

    public var me: Me? {
        if case .signedIn(let me) = stage { return me }
        return nil
    }

    /// Besitzerrechte — der Besitzer selbst oder jemand mit Vollzugriff —
    /// für das, was der Server nur ihnen erlaubt (Gruppen, Updates,
    /// Sicherungen). Die Verwaltung an sich fragt `isAdmin`.
    public var isOwner: Bool { me?.account.isOwner == true || me?.account.vollzugriff == true }

    /// Besitzer oder Mitverwalter: wer die Verwaltung sieht.
    public var isAdmin: Bool { me?.account.darfVerwalten == true }

    // MARK: - Verwaltungssperre

    /// Die Sperre, die gerade im Weg steht — pin, password oder totp.
    /// Solange sie gesetzt ist, zeigen die Apps den Entsperr-Dialog.
    /// nil heisst: nichts zu tun.
    public private(set) var adminSperre: String?

    /// Wer auf das Entsperren wartet, um seine Anfrage zu wiederholen.
    @ObservationIgnored private var entsperrWarter: [CheckedContinuation<Bool, Never>] = []

    /// Eine Verwaltungs-Anfrage, die bei gesperrter Verwaltung (423) den
    /// Entsperr-Dialog aufruft und danach von selbst noch einmal läuft.
    ///
    ///     let libs = try await session.verwaltet { try await session.client.adminLibraries() }
    ///
    /// Bricht die Person den Dialog ab, kommt der Fehler `locked` zurück,
    /// und die Ansicht zeigt ihn wie jeden anderen.
    ///
    /// Dasselbe für die Bestätigung (Rechte ändern): sagt der Server
    /// „bestaetigen", fragt der Bestätigungs-Dialog nach PIN, Passwort oder
    /// Code, und die Anfrage läuft mit dem Code noch einmal — bei „stimmt
    /// nicht" so oft, bis es stimmt oder die Person abbricht.
    public func verwaltet<T>(_ arbeit: () async throws -> T) async throws -> T {
        var code: String?
        var entsperrt = false
        // Der Bestätigungs-Dialog bleibt offen, solange geprüft wird, und
        // schliesst sich erst hier: nach Erfolg oder einem anderen Fehler.
        // Bei „stimmt nicht" bleibt er stehen und fragt noch einmal.
        defer { if code != nil { bestaetigungFertig() } }
        while true {
            do {
                guard let code else { return try await arbeit() }
                return try await APIClient.bestaetigung.withValue(code) { try await arbeit() }
            } catch BobcineError.locked(let art) {
                // Nur einmal entsperren: wer danach wieder „gesperrt" hört,
                // soll den Fehler sehen und nicht im Kreis laufen.
                guard !entsperrt, await entsperrenAbwarten(art) else { throw BobcineError.locked(art) }
                entsperrt = true
            } catch BobcineError.bestaetigen(let falsch) {
                guard let neu = await bestaetigungAbwarten(falsch: falsch) else {
                    code = nil
                    throw BobcineError.server(String(localized: "Abgebrochen.", bundle: .bobcineKit, locale: .bobcine), 0)
                }
                code = neu
            }
        }
    }

    // MARK: - Bestätigung

    /// Ob gerade nach der Bestätigung gefragt wird. Dann zeigt die Mac-App
    /// den Dialog „Rechte ändern".
    public private(set) var bestaetigungOffen = false
    /// Ob der letzte Code nicht stimmte — der Dialog sagt es dann.
    public private(set) var bestaetigungFalsch = false
    /// Ob der eingegebene Code gerade beim Server geprüft wird. Der Dialog
    /// bleibt dabei offen und zeigt, dass es arbeitet.
    public private(set) var bestaetigungPrueft = false
    /// Zählt jeden abgelehnten Versuch — der Dialog leert daran sein Feld.
    public private(set) var bestaetigungVersuch = 0

    @ObservationIgnored private var bestaetigungWarter: [CheckedContinuation<String?, Never>] = []

    private func bestaetigungAbwarten(falsch: Bool) async -> String? {
        bestaetigungFalsch = falsch
        bestaetigungPrueft = false
        if falsch { bestaetigungVersuch &+= 1 }
        bestaetigungOffen = true
        return await withCheckedContinuation { fortsetzung in
            bestaetigungWarter.append(fortsetzung)
        }
    }

    /// Der Code aus dem Dialog: die wartende Anfrage läuft damit weiter.
    /// Der Dialog bleibt offen, bis der Server geantwortet hat.
    public func bestaetigen(code: String) {
        guard !bestaetigungWarter.isEmpty else {
            // Niemand wartet mehr (etwa nach einem Serverwechsel): dann
            // gibt es nichts zu bestätigen, und der Dialog geht zu.
            bestaetigungFertig()
            return
        }
        bestaetigungPrueft = true
        weckeBestaetigung(code)
    }

    /// Abgebrochen: die wartende Anfrage scheitert mit „Abgebrochen.".
    public func bestaetigenAbbrechen() {
        bestaetigungFertig()
        weckeBestaetigung(nil)
    }

    /// Der Dialog geht zu — nach Erfolg, Abbruch oder einem anderen Fehler.
    private func bestaetigungFertig() {
        bestaetigungOffen = false
        bestaetigungPrueft = false
        bestaetigungFalsch = false
    }

    private func weckeBestaetigung(_ code: String?) {
        let warter = bestaetigungWarter
        bestaetigungWarter = []
        for w in warter { w.resume(returning: code) }
    }

    /// Den Dialog aufrufen und warten, bis entsperrt (true) oder
    /// abgebrochen (false) wurde. Mehrere Anfragen zugleich warten auf
    /// denselben Dialog.
    private func entsperrenAbwarten(_ art: String) async -> Bool {
        adminSperre = art
        return await withCheckedContinuation { fortsetzung in
            entsperrWarter.append(fortsetzung)
        }
    }

    /// Der Code aus dem Dialog. nil heisst: entsperrt, die wartenden
    /// Anfragen laufen weiter. Sonst die Meldung des Servers — „das stimmt
    /// nicht" (403) oder „zu viele Versuche" (429) —, und der Dialog bleibt.
    public func adminEntsperren(code: String) async -> String? {
        do {
            _ = try await client.adminUnlock(code: code)
        } catch {
            return Self.text(error)
        }
        adminSperre = nil
        wecke(entsperrt: true)
        return nil
    }

    /// Der Dialog wurde weggewischt: die wartenden Anfragen scheitern.
    public func adminEntsperrenAbbrechen() {
        adminSperre = nil
        wecke(entsperrt: false)
    }

    /// Die Verwaltung wieder zusperren. Fehlschläge sind egal: das Token
    /// ist danach hier auf jeden Fall weg.
    public func adminSperren() async {
        try? await client.adminRelock()
        await client.setAdminToken(nil)
    }

    /// Zählt, wie oft die Verwaltung von selbst zuging. Offene Seiten der
    /// Verwaltung leeren sich daran: Ohne Token kämen zwar keine neuen
    /// Daten, die alten (Protokoll, Wünsche) blieben aber stehen.
    public private(set) var verwaltungZu = 0

    /// Die App war länger im Hintergrund: die Verwaltung zu, ohne den Server
    /// zu fragen — das Token gibt es nur im Speicher.
    public func adminVergessen() {
        verwaltungZu &+= 1
        let client = self.client
        Task { await client.setAdminToken(nil) }
    }

    private func wecke(entsperrt: Bool) {
        let warter = entsperrWarter
        entsperrWarter = []
        for w in warter { w.resume(returning: entsperrt) }
    }

    // MARK: - Start

    /// Beim Start: welcher Server? Erreichbar? Eingerichtet? Token noch gültig?
    ///
    /// Der zuletzt benutzte Server kommt ohne Frage. Gibt es keinen
    /// solchen und mehr als einen gespeicherten, zeigt die App die Liste.
    public func start() async {
        #if os(macOS)
        // Der Schlüsselbund antwortet nicht immer sofort — abseits des Hauptfadens.
        let store = self.store
        if await Task.detached(operation: { SandboxUebernahme.anmeldungVerloren(store: store) }).value {
            anmeldungNachSandboxVerloren = true
        }
        #endif
        netzBeobachten()
        listeAuffrischen()
        if let id = store.zuletztBenutzt, let letzter = server.first(where: { $0.id == id }) {
            await verbinden(letzter)
            return
        }
        switch server.count {
        case 0: stage = .needsServer(nil)
        case 1: await verbinden(server[0])
        default: stage = .choosingServer
        }
    }

    /// Einen Server eintragen. Erreichbarkeit wird sofort geprüft — eine
    /// Adresse, die erst beim nächsten Schritt scheitert, hilft niemandem.
    ///
    /// `fingerabdruck` gehört dazu, wenn der Server von unterwegs über
    /// https erreicht wird und sein Zertifikat selbst ausgestellt hat. Im
    /// Heimnetz bleibt er leer.
    ///
    /// Ist die Adresse schon gespeichert, gilt dieser Eintrag — samt
    /// Fingerabdruck und Token. Sonst kommt ein neuer in die Liste.
    ///
    /// `kennung`: aus dem Link „Neues Gerät" — dann muss genau dieser Server
    /// antworten.
    ///
    /// `link`: Die Adresse stammt aus einem Link. Dann gilt genau diese, und
    /// nie http.
    public func useServer(address: String, fingerabdruck: String? = nil, kennung: String? = nil,
                          link: Verbindungslink? = nil) async {
        let kandidaten = link.map { [$0.adresse] } ?? Adresssuche.kandidaten(address)
        guard let erste = kandidaten.first else {
            adressVorschlag = address
            stage = .needsServer(String(localized: "Das sieht nicht nach einer Adresse aus.", bundle: .bobcineKit, locale: .bobcine))
            return
        }
        suchenAufhoeren()
        // Aus dem Adressfeld heraus bleibt es stehen: Dort dreht sich das
        // Rad im Knopf, und wer sich vertippt hat, sieht es gleich.
        if case .needsServer = stage {} else { stage = .startingUp }
        netzArbeit?.cancel()
        netzArbeit = nil
        // Das Token des bisherigen Servers geht keinen anderen etwas an.
        await client.setToken(nil)
        client.zurueckhalten(nil)
        do {
            let fund = link == nil
                ? try await mitGeduldImHeimnetz(erste) { [client] in try await Adresssuche.suchen(client, kandidaten) }
                : try await mitGeduldBeimLink { [client] in try await Adresssuche.suchen(client, kandidaten, frist: Aussenweg.linkFrist) }
            let url = fund.adresse, hello = fund.hello
            if let kennung, hello.kennung != kennung { throw BobcineError.andererServer }
            // Dieses Gerät kennt den Server schon, nur unter einer anderen
            // Adresse: Dort liegt das Token, mit dem er sich ausweist. Nur
            // für eine Adresse von unterwegs — sie kommt als Weg dazu. Eine
            // neue zu Hause (die Box bekam eine andere IP) ist die, die
            // jetzt gilt: Führte sie zum alten Eintrag, suchte die App den
            // Server weiter dort, wo er nicht mehr ist.
            if url.scheme == "https", let k = hello.kennung, !k.isEmpty,
               let bekannt = server.first(where: { $0.kennung == k && $0.adresse != url }), await tokenLesen(bekannt.id) != nil {
                if !Aussenweg.aussenwege(bekannt).contains(url) {
                    store.aussenListeVomServer(id: bekannt.id,
                                               adressen: [url.absoluteString] + Aussenweg.aussenwege(bekannt).map(\.absoluteString),
                                               leeren: false)
                    listeAuffrischen()
                }
                stage = .startingUp
                await verbinden(server.first { $0.id == bekannt.id } ?? bekannt)
                return
            }
            let vorhanden = server.first { $0.adresse == url }
            let abdruck = Pinnen.saubern(fingerabdruck) ?? vorhanden?.fingerabdruck
            if let gesehen = fund.zertifikat {
                // Selbst ausgestellt: Nur mit dem passenden Fingerabdruck ist
                // es der richtige — sonst geht nichts Geheimes dorthin.
                guard let abdruck, Pinnen.gleichLang(abdruck, gesehen) else { throw BobcineError.unbekanntesGeraet }
            } else if link?.zertifikat != nil {
                // Der Link verlangt genau ein Zertifikat; hier liegt ein anderes,
                // wenn auch ein anerkanntes (der Besitzer hat es gewechselt).
                throw BobcineError.unbekanntesGeraet
            }
            await client.setBaseURL(url)
            await client.pinnen(abdruck)
            var eintrag = vorhanden ?? ServerEintrag(
                name: ServerEintrag.vorschlag(fuer: url, name: hello.name), adresse: url)
            eintrag.fingerabdruck = abdruck
            store.speichern(eintrag)
            aktivieren(eintrag)
            ueberAussen = false
            zuletztAussen = nil
            // Antwortet unter einer gespeicherten Adresse ein anderer Server
            // als zuletzt, bekommt er das Token des früheren nicht, und
            // dessen Kennung bleibt, bis sich hier jemand anmeldet (wie in
            // `hallo`).
            let fremd = Aussenweg.fremd(eintrag, hello)
            var token: String? = nil
            if fremd {
                kennungNachAnmeldung = (eintrag.id, hello.kennung ?? "")
            } else {
                kennungNachAnmeldung = nil
                vonZuHause(eintrag.id, hello)
                token = await tokenLesen(eintrag.id)
                // Unter http erst nach dem Beweis, wenn der Server ihn hier
                // schon einmal erbracht hat (Aussenweg.heimPflicht).
                let jetzt = store.server.first { $0.id == eintrag.id } ?? eintrag
                if let t = token, Aussenweg.heimPruefbar(jetzt) {
                    if let grund = await Aussenweg.heimBeweisen(client, jetzt, hello: hello, token: t) {
                        if jetzt.heimBeweis { throw grund }
                    } else {
                        store.heimBewiesen(id: jetzt.id)
                    }
                }
            }
            listeAuffrischen()
            adressVorschlag = nil
            await client.setToken(token)
            await nachHallo(hello, link: link != nil)
        } catch {
            // Das Getippte bleibt im Feld stehen.
            adressVorschlag = link == nil ? address : nil
            var text = link.map { Self.linkText(error, $0) } ?? Self.text(error)
            #if os(iOS) || os(macOS)
            if case .unreachable? = error as? BobcineError, Self.imHeimnetz(erste) {
                text += "\n" + Unerreichbar.lokalHinweis
            }
            #endif
            stage = .needsServer(text)
        }
    }

    /// Die erste Verbindung ins Heimnetz lässt iPhone, iPad und Mac fragen,
    /// ob Bobcine dort suchen darf — und bis die Frage beantwortet ist,
    /// lehnt das System jede Verbindung sofort ab. Darum: Scheitert ein
    /// Versuch zu einer Adresse im Heimnetz gleich, noch ein paar Mal
    /// nachfassen, statt „nicht erreichbar" zu melden, während die Frage
    /// noch auf dem Bildschirm steht. Ein Server, der wirklich fehlt, meldet
    /// sich so höchstens zwölf Sekunden später.
    private func mitGeduldImHeimnetz<T>(_ url: URL, _ versuch: () async throws -> T) async throws -> T {
        #if os(iOS) || os(macOS)
        guard Self.imHeimnetz(url) else { return try await versuch() }
        var uebrig = 6
        while true {
            let beginn = Date()
            do {
                return try await versuch()
            } catch {
                guard case .unreachable? = error as? BobcineError, uebrig > 0,
                      Date().timeIntervalSince(beginn) < 1.5, !Task.isCancelled else { throw error }
                uebrig -= 1
                try await Task.sleep(for: .seconds(2))
            }
        }
        #else
        return try await versuch()
        #endif
    }

    /// Ein Link gilt genau einer Adresse: Antwortet dort niemand, versucht es
    /// die App noch einmal, statt beim ersten Aussetzer aufzugeben. Nur dann:
    /// Ein falsches Zertifikat oder ein anderer Server bleibt ein Nein.
    private func mitGeduldBeimLink<T>(_ versuch: () async throws -> T) async throws -> T {
        let beginn = Date()
        while true {
            do {
                return try await versuch()
            } catch {
                guard case .unreachable? = error as? BobcineError, !Task.isCancelled,
                      Date().timeIntervalSince(beginn) < Aussenweg.linkGeduld else { throw error }
                Spur.sagen("Link: noch ein Anlauf nach \(Spur.ms(beginn)) ms")
                try await Task.sleep(for: .seconds(1.5))
            }
        }
    }

    /// Eine Adresse im Heimnetz: private IPv4, „….local" oder ein Name ohne Punkt.
    nonisolated static func imHeimnetz(_ url: URL) -> Bool {
        guard let host = url.host?.lowercased(), !host.isEmpty else { return false }
        if CastAdresse.istIPv4(host) { return CastAdresse.imHeimnetz(host) }
        if host.hasPrefix("fe80:") || host.hasPrefix("fd") || host.hasPrefix("fc") { return host.contains(":") }
        return host.hasSuffix(".local") || !host.contains(".")
    }

    // MARK: - Mehrere Server

    /// Mit einem gespeicherten Server verbinden — mit seinem Token, wenn
    /// dieses Gerät dort schon angemeldet ist.
    public func serverWaehlen(_ eintrag: ServerEintrag) async {
        lastError = nil
        suchenAufhoeren()
        stage = .startingUp
        await verbinden(eintrag)
    }

    /// Zur Liste der Server. Abgemeldet wird dabei nicht: das Token bleibt,
    /// und wer zurückwechselt, ist gleich wieder drin.
    public func serverWechseln() {
        if adminSperre != nil { adminEntsperrenAbbrechen() }
        if bestaetigungOffen || !bestaetigungWarter.isEmpty { bestaetigenAbbrechen() }
        listeAuffrischen()
        lastError = nil
        suchenAufhoeren()
        stage = server.isEmpty ? .needsServer(nil) : .choosingServer
    }

    /// Die Adress-Eingabe für einen weiteren Server.
    public func serverHinzufuegen() {
        suchenAufhoeren()
        lastError = nil
        adressVorschlag = nil
        stage = .needsServer(nil)
    }

    /// Von der Adress-Eingabe zurück zur Liste, ohne etwas einzutragen.
    public func zurueckZurServerliste() {
        listeAuffrischen()
        guard !server.isEmpty else { return }
        lastError = nil
        stage = .choosingServer
    }

    public func serverUmbenennen(_ eintrag: ServerEintrag, in name: String) {
        store.umbenennen(id: eintrag.id, name: name)
        listeAuffrischen()
    }

    /// Den Server vergessen, samt Token auf diesem Gerät. Vorher meldet
    /// sich das Gerät dort ab (DELETE /me/device) — klappt das nicht, weil
    /// der Server gerade fehlt, wird trotzdem vergessen.
    public func serverEntfernen(_ eintrag: ServerEintrag) async {
        // Muss der Server zu Hause den Beweis erbringen, erst dann: Wer ihn
        // in einem fremden Netz entfernt, schickte das Token sonst dem, der
        // dort unter derselben Adresse antwortet.
        let aktiv = aktiverServer?.id == eintrag.id
        let token = await tokenLesen(eintrag.id)
        var sicher = aktiv && ueberAussen
        if !sicher, let token {
            sicher = await Aussenweg.heimSicher(store.server.first { $0.id == eintrag.id } ?? eintrag, token: token)
        }
        if let token, sicher {
            if aktiv {
                if !ueberAussen { client.zurueckhalten(nil) }
                try? await client.diesesGeraetAbmelden()
            } else {
                let fremd = APIClient(baseURL: eintrag.adresse, token: token)
                await fremd.pinnen(eintrag.fingerabdruck)
                try? await fremd.diesesGeraetAbmelden()
            }
        }
        store.entfernen(id: eintrag.id)
        kontoVergessen(eintrag.id)
        #if !os(tvOS)
        Downloads.shared.serverEntfernen(serverId: eintrag.id)
        #endif
        if aktiverServer?.id == eintrag.id {
            aktiverServer = nil
            await client.setToken(nil)
        }
        listeAuffrischen()
        if server.isEmpty {
            stage = .needsServer(nil)
        } else if aktiverServer == nil {
            stage = .choosingServer
        }
    }

    private func verbinden(_ eintrag: ServerEintrag) async {
        gescheitert = []
        geduldBeginnen()
        // Erst das alte Token weg, dann die Adresse wechseln: keine
        // Anfrage soll mit dem Token des einen Servers beim anderen landen.
        await client.setToken(nil)
        aktivieren(eintrag)
        ueberAussen = false
        await client.setBaseURL(eintrag.adresse)
        await client.pinnen(eintrag.fingerabdruck)
        // Muss der Server zu Hause den Beweis erbringen, geht bis dahin
        // kein Token an die Adresse (`hallo` gibt sie frei).
        client.zurueckhalten(Aussenweg.heimPflicht(eintrag) ? eintrag.adresse : nil)
        kennungNachAnmeldung = nil
        await client.setToken(await tokenLesen(eintrag.id))
        await connect()
    }

    // MARK: - Zwei Wege

    /// /hello beim gewählten Server — zu Hause oder, wenn dort niemand
    /// antwortet, über die Adresse von aussen (`Aussenweg.waehlen`). Was der
    /// Server dabei über sich sagt (Adresse von aussen, Kennung), kommt in
    /// die Liste.
    private func hallo(geduldig: Bool = false) async throws -> Hello {
        guard let eintrag = aktiverServer else {
            ueberAussen = false
            return try await client.hello()
        }
        let weg: Aussenweg.Weg
        do {
            gescheitert = []
            weg = try await Aussenweg.waehlen(client, eintrag, aussenZuerst: zuletztAussen == eintrag.id, geduldig: geduldig) {
                [weak self] url, aussen, grund in
                let netzDa = self?.netzWaechter.map { $0.currentPath.status == .satisfied } ?? false
                if !aussen { self?.lokalGesperrt = Unerreichbar.nichtErlaubt(grund, url, netzDa: netzDa) }
                self?.gescheitert.append(.init(adresse: ServerEintrag.kurz(url), aussen: aussen,
                                               grund: Unerreichbar.grund(grund)))
            }
        } catch is CancellationError {
            // Unterdessen ein anderer Server (oder abgebrochen): dessen
            // Stand gilt, nicht der dieser Wahl.
            throw CancellationError()
        } catch {
            ueberAussen = false
            throw error
        }
        // Eine Wahl, die ein Wechsel des Servers überholt hat, zählt nicht.
        guard aktiverServer?.id == eintrag.id else { throw CancellationError() }
        ueberAussen = weg.aussen
        zuletztAussen = weg.aussen ? eintrag.id : nil
        if weg.aussen {
            if store.aussenBewiesen(id: eintrag.id, adresse: weg.adresse, zertifikat: weg.zertifikat) { listeAuffrischen() }
            verbindungAuffrischen(eintrag.id)
        }
        if !weg.aussen {
            let neu = weg.hello.kennung ?? ""
            if let alt = eintrag.kennung, !alt.isEmpty, !neu.isEmpty, neu != alt {
                // Unter der Adresse zu Hause antwortet ein anderer
                // Bobcine-Server — ein fremdes Netz mit derselben Adresse,
                // oder der eigene, neu aufgesetzt (dann gilt das alte Token
                // dort ohnehin nicht mehr). Das Token geht nicht hin, und
                // Kennung und Adresse von aussen bleiben, bis sich hier
                // jemand neu anmeldet.
                await client.setToken(nil)
                kennungNachAnmeldung = (eintrag.id, neu)
            } else {
                kennungNachAnmeldung = nil
                if weg.heimBewiesen {
                    if store.heimBewiesen(id: eintrag.id) { listeAuffrischen() }
                    client.zurueckhalten(nil)
                }
                vonZuHause(eintrag.id, weg.hello)
                // In Docker sieht der Server oft nicht, dass dieses Gerät zu
                // Hause ist, und nennt in /hello keine Adresse von aussen.
                // Angemeldet sagt er sie.
                if weg.hello.unterwegs == true { verbindungAuffrischen(eintrag.id) }
            }
        }
        return weg.hello
    }

    /// Hängt das Gerät am Mobilnetz und nicht am WLAN?
    private var amMobilnetz: Bool {
        #if os(iOS)
        guard let weg = netzWaechter?.currentPath else { return false }
        return weg.usesInterfaceType(.cellular) && !weg.usesInterfaceType(.wifi) && !weg.usesInterfaceType(.other)
        #else
        return false
        #endif
    }

    /// Von unterwegs verbunden, oder der Server hält uns dafür: einmal
    /// nachfragen, unter welchen Adressen der
    /// Server jetzt zu finden ist — eine geänderte kommt so auch an, bevor
    /// dieses Gerät wieder zu Hause war. Ein älterer Server kennt das nicht.
    private func verbindungAuffrischen(_ id: String) {
        Task { [weak self, client] in
            let mobil = self?.amMobilnetz ?? false
            guard await client.token != nil else { return }
            guard let v = try? await client.verbindung(mobil: mobil), let adressen = v.adressenAussen,
                  let self, self.aktiverServer?.id == id else { return }
            if self.store.aussenListeVomServer(id: id, adressen: adressen, leeren: false) { self.listeAuffrischen() }
        }
    }

    /// Die Kennung eines Servers, der zu Hause anders hiess als gemerkt —
    /// sie gilt erst, wenn sich jemand dort angemeldet hat.
    @ObservationIgnored private var kennungNachAnmeldung: (id: String, kennung: String)?

    /// Eine Antwort auf /hello unter der Adresse zu Hause: Kennung und
    /// Adresse von aussen merken. Von unterwegs (über den Vermittler) nennt
    /// der Server keine Adresse — dann bleibt die gemerkte.
    private func vonZuHause(_ id: String, _ hello: Hello) {
        var geaendert = store.kennungVomServer(id: id, kennung: hello.kennung)
        if hello.unterwegs != true || hello.adresseAussen != nil {
            geaendert = store.aussenVomServer(id: id, adresse: hello.adresseAussen) || geaendert
            if let liste = hello.adressenAussen {
                geaendert = store.aussenListeVomServer(id: id, adressen: liste, leeren: true) || geaendert
            }
        }
        if geaendert { listeAuffrischen() }
    }

    /// Nach dem Anmelden: die Adresse von aussen, die der Server dabei nannte.
    private func aussenNachAnmeldung() async {
        guard let id = aktiverServer?.id else { return }
        var geaendert = false
        if let neu = kennungNachAnmeldung, neu.id == id {
            // Angemeldet: Das ist jetzt der Server unter dieser Adresse —
            // mit neuer Kennung, und was der frühere bewiesen hat, gilt
            // nicht mehr (TokenStore.kennungVomServer).
            geaendert = store.kennungVomServer(id: id, kennung: neu.kennung)
            kennungNachAnmeldung = nil
        }
        // Das neue Token stammt von dem, der hier eben geantwortet hat.
        if !ueberAussen { client.zurueckhalten(nil) }
        if store.aussenVomServer(id: id, adresse: await client.adresseAussenGemeldet) { geaendert = true }
        if let liste = await client.adressenAussenGemeldet {
            if store.aussenListeVomServer(id: id, adressen: liste, leeren: !ueberAussen) { geaendert = true }
        }
        if geaendert { listeAuffrischen() }
    }

    /// Das Netz beobachten — einmal je Sitzung. Ein Wechsel (WLAN ↔ mobil,
    /// ein anderes WLAN) heisst: zuerst wieder das Heimnetz.
    private func netzBeobachten() {
        guard netzWaechter == nil else { return }
        let waechter = NWPathMonitor()
        let stand = NetzwechselStand()
        waechter.pathUpdateHandler = { [weak self] pfad in
            // Was trägt: Art der Verbindung und ob überhaupt. Die erste
            // Meldung nennt nur den Stand; ein Wechsel ist erst die nächste,
            // die anders aussieht.
            let jetzt = "\(pfad.status == .satisfied)|" + pfad.availableInterfaces.map { "\($0.type)" }.joined(separator: ",")
            guard stand.wechsel(zu: jetzt) else { return }
            Task { @MainActor [weak self] in self?.netzGewechselt() }
        }
        waechter.start(queue: DispatchQueue(label: "bobcine.netz"))
        netzWaechter = waechter
    }

    /// Das Netz hat gewechselt: zuerst wieder das Heimnetz. Ist jemand
    /// angemeldet und gibt es eine Adresse von aussen, wird der Weg nach
    /// einem Moment neu gewählt — still, die Ansicht bleibt. Antwortet
    /// keine Adresse, bleibt es bei der zu Hause; die nächste Anfrage
    /// meldet sich dann wie bisher.
    public func netzGewechselt() {
        netzWechselBeginnt()
        ZusammenHier.geteilt.sitzung?.verbindungPruefen()
        zuletztAussen = nil
        netzArbeit?.cancel()
        netzArbeit = Task { [weak self] in
            // Das neue Netz braucht einen Moment, bis es wirklich trägt.
            try? await Task.sleep(for: .seconds(1.5))
            guard !Task.isCancelled, let self else { return }
            await self.client.neueVerbindungen()
            switch self.stage {
            case .signedIn:
                // War der Server gerade in diesem Moment nicht zu erreichen,
                // blieb es früher dabei bis zum nächsten Netzwechsel.
                if await self.wegNeuWaehlen() {
                    guard !Task.isCancelled else { return }
                    if self.ohneServer {
                        self.suche?.cancel()
                        self.suche = nil
                        self.zurueckgekehrt()
                    }
                } else if !Task.isCancelled, case .signedIn = self.stage {
                    self.ohneServer = true
                    self.suchen()
                }
            case .unerreichbar: self.erneutVerbinden()
            default: break
            }
        }
    }

    /// Gemeldet, wenn der Weg zum aktiven Server nach einem Netzwechsel
    /// ein anderer ist — Adressen, die vorher gebaut wurden, tragen nicht mehr.
    public static let wegGewechselt = Notification.Name("org.bobcine.wegGewechselt")

    /// Sofort beim Netzwechsel, noch vor der kurzen Pause, bis das neue
    /// Netz trägt: Muss der Server zu Hause den Beweis erbringen, geht bis
    /// zum neuen Beweis kein Token mehr an die Adresse dort
    /// (`APIClient.zurueckhalten`) — in einem fremden WLAN mit derselben
    /// Adresse antwortet sonst jemand anderes auf Bilder und Listen.
    func netzWechselBeginnt() {
        guard case .signedIn = stage, let eintrag = aktiverServer, Aussenweg.heimPflicht(eintrag) else { return }
        client.zurueckhalten(eintrag.adresse)
    }

    /// Den Weg neu wählen, angemeldet und mit Adresse von aussen — oder
    /// unter http zu Hause, wo der Beweis gelernt oder verlangt wird.
    ///
    /// true, wenn der Server jetzt antwortet.
    @discardableResult
    func wegNeuWaehlen() async -> Bool {
        guard case .signedIn = stage, let eintrag = aktiverServer else { return false }
        guard !Aussenweg.aussenwege(eintrag).isEmpty || Aussenweg.heimPruefbar(eintrag) else { return await client.istDa() }
        var da = false
        let vorher = await client.baseURL
        let gehalten = client.zurueckgehalten != nil
        // Muss der Beweis zu Hause her, ein paar Versuche: Das neue Netz
        // trägt nicht immer gleich, und bis zum Beweis geht kein Token an
        // die Adresse zu Hause.
        let versuche = Aussenweg.heimPflicht(eintrag) ? 3 : 1
        for versuch in 1...versuche {
            do {
                _ = try await hallo(geduldig: ohneServer)
                da = true
                break
            } catch BobcineError.heimNichtBewiesen {
                // Unter der Adresse zu Hause antwortet etwas, das sich nicht
                // als dieser Server ausweist: die Meldung statt der Ansicht;
                // das Token bleibt gespeichert und geht nicht hin.
                guard !Task.isCancelled, aktiverServer?.id == eintrag.id else { return false }
                adressVorschlag = eintrag.adresseKurz
                suchenAufhoeren()
                stage = .needsServer(Self.text(BobcineError.heimNichtBewiesen))
                return false
            } catch {
                guard !Task.isCancelled else { return false }
                if versuch < versuche { try? await Task.sleep(for: .seconds(1.5)) }
            }
        }
        guard !Task.isCancelled else { return false }
        // Zu Hause meldete sich ein anderer Server: dessen Profilwahl statt
        // einer Ansicht, deren Anfragen nun ohne Anmeldung laufen.
        if await client.token == nil, case .signedIn = stage {
            await profilwahlZeigen()
            return false
        }
        // Eine neue Adresse: der Medienschlüssel galt für die alte nicht
        // weiter (APIClient vergisst ihn) — gleich einen holen.
        if await client.baseURL != vorher {
            try? await client.medienSchluesselHolen(erzwingen: true)
            // Ein laufender Film spielt über die neue Adresse weiter (Playback).
            NotificationCenter.default.post(name: Self.wegGewechselt, object: nil)
        } else if gehalten && client.zurueckgehalten == nil {
            // Beim Zurückhalten vergessen: gleich wieder einen holen.
            try? await client.medienSchluesselHolen(erzwingen: true)
        }
        return da
    }

    private func aktivieren(_ eintrag: ServerEintrag) {
        // Eine Wahl des Wegs, die noch für den bisherigen Server läuft, ist hinfällig.
        netzArbeit?.cancel()
        netzArbeit = nil
        aktiverServer = eintrag
        store.zuletztBenutzt = eintrag.id
    }

    private func listeAuffrischen() {
        server = store.server
        if let id = aktiverServer?.id {
            aktiverServer = server.first { $0.id == id }
        }
        // Welche Server ein Token haben, steht im Schlüsselbund — und der
        // antwortet nicht immer sofort (gesperrt, iCloud-Abgleich). Darum
        // abseits des Hauptfadens; die Liste zeigt „angemeldet" gleich danach.
        angemeldetStand &+= 1
        let stand = angemeldetStand
        let ids = server.map(\.id)
        let store = self.store
        Task { [weak self] in
            let mitToken = await Task.detached {
                Set(ids.filter { store.token(fuer: $0) != nil })
            }.value
            guard let self, self.angemeldetStand == stand else { return }
            self.angemeldeteServer = mitToken
        }
    }

    /// Zählt jedes Nachsehen und jede Änderung: eine Antwort, die eine
    /// spätere Änderung überholt hat, gilt nicht mehr.
    @ObservationIgnored private var angemeldetStand = 0

    /// Das Token eines Servers aus dem Schlüsselbund — abseits des
    /// Hauptfadens.
    private func tokenLesen(_ id: String) async -> String? {
        let store = self.store
        return await Task.detached { store.token(fuer: id) }.value
    }

    /// Das Token des gerade aktiven Servers merken — oder vergessen.
    private func speichereToken(_ token: String?) {
        guard let id = aktiverServer?.id else { return }
        store.setzeToken(token, fuer: id)
        angemeldetStand &+= 1
        if token == nil { angemeldeteServer.remove(id) } else { angemeldeteServer.insert(id) }
    }

    private func noteLicense(_ hello: Hello) {
        license = hello.license ?? ""
    }

    /// Eine Adresse vom Server, aber nur wenn sie eine Web-Adresse ist.
    ///
    /// Was der Server schickt (etwa die Quelle einer Personenseite), kommt
    /// aus seiner Datenbank und ist nicht zwangsläufig eine Adresse. Alles
    /// andere gibt nil, statt einen Knopf anzubieten, der etwas
    /// Unerwartetes öffnet.
    nonisolated public static func sourceLink(_ raw: String?) -> URL? {
        guard let raw = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
              !raw.isEmpty,
              let url = URL(string: raw),
              let scheme = url.scheme?.lowercased(),
              scheme == "https" || scheme == "http",
              let host = url.host, !host.isEmpty
        else { return nil }
        return url
    }

    /// `still`: aus der Suche — dann gilt ein Abbruch nicht als Fehler, die
    /// nächste Suche läuft schon.
    private func connect(still: Bool = false) async {
        let id = aktiverServer?.id
        do {
            let hello = try await hallo(geduldig: still)
            await nachHallo(hello)
            if case .unerreichbar = stage {} else { geduld?.cancel(); geduld = nil }
        } catch is CancellationError where still || aktiverServer?.id != id {
            // Unterdessen ein anderer Server: dessen Verbinden zeigt den Stand.
            return
        } catch {
            // Ein zweiter Versuch („Erneut versuchen") war schneller drin.
            guard aktiverServer?.id == id, me == nil else { return }
            nichtErreichbar(error)
        }
    }

    /// Der Server hat geantwortet: einrichten, Profil wählen oder gleich hinein.
    /// `link`: Die Adresse kam aus einem Link.
    private func nachHallo(_ hello: Hello, link: Bool = false) async {
        serverVersion = hello.version
        serverSprache = Sprache.bekannt(hello.sprache)
        if let angebot = hello.sprachen?.filter({ Sprache.bekannt($0.id) != nil }), !angebot.isEmpty {
            sprachen = angebot
        } else {
            sprachen = Sprache.alle
        }
        spracheAnwenden()
        hasFFmpeg = hello.ffmpeg
        noteLicense(hello)
        // Hat der Besitzer den Server benannt, steht das in der Liste —
        // ausser der Nutzer hat ihn hier selbst umbenannt.
        if let id = aktiverServer?.id, store.nameVomServer(id: id, name: hello.name) {
            listeAuffrischen()
        }

        guard hello.setUp else { stage = .needsSetup; return }

        if await client.token != nil {
            do {
                try await hinein()
                return
            } catch BobcineError.signedOut {
                // Token abgelaufen oder zurückgezogen — zurück zur Auswahl.
                await signOutLocally()
            } catch {
                // Alles andere — Server überlastet (5xx, 429), eine Antwort,
                // die diese App nicht lesen kann — sagt nichts über die
                // Anmeldung. Das Token bleibt; „Nochmal versuchen" auf dem
                // Adress-Bildschirm kommt mit ihm wieder hinein.
                if APIClient.istAbbruch(error) || me != nil { return }
                nichtErreichbar(error)
                return
            }
        }
        // Von unterwegs gibt es keine Profilauswahl, das sagt schon /hello. Noch
        // einmal danach zu fragen hiesse, auf einer zähen Leitung noch einmal
        // scheitern zu können, mit der Einladung in der Hand.
        if link, hello.unterwegs == true { stage = .unterwegs } else { await profilwahlZeigen() }
    }

    /// Die Profilauswahl — oder, von unterwegs, wo der Server keine Liste
    /// herausgibt, die Anmeldung mit Profilname und PIN.
    private func profilwahlZeigen() async {
        do {
            stage = .choosingProfile(try await client.profiles())
        } catch BobcineError.unterwegs {
            stage = .unterwegs
        } catch {
            if APIClient.istAbbruch(error) { return }
            nichtErreichbar(error)
        }
    }

    /// Angemeldet: erst prüfen, ob das Token gilt, dann den Medienschlüssel
    /// holen — vor der Mediathek, damit schon die ersten Bilder eine
    /// Adresse haben. Klappt nur der Schlüssel nicht, geht es trotzdem
    /// hinein; die Bilder fehlen dann, und vor jeder Wiedergabe wird ohnehin
    /// neu geholt.
    private func hinein() async throws {
        let me = try await client.me()
        try? await client.medienSchluesselHolen(erzwingen: true)
        angemeldet(me)
        await zeitregelMerken(me)
    }

    // MARK: - Anmelden

    public func chooseProfile(_ card: ProfileCard) async {
        if card.needsCode {
            stage = .unlocking(card)
        } else {
            await unlock(card, secret: "")
        }
    }

    public func unlock(_ card: ProfileCard, secret: String) async {
        lastError = nil
        await anmeldenMitSchutz(wer: card.id, secret: secret) { client, geheim, neu, neuArt in
            _ = try await client.unlock(profileId: card.id, secret: geheim,
                                        deviceName: DeviceProfile.current.name,
                                        neu: neu, neuArt: neuArt)
        }
    }

    /// Nach einem Zurücksetzen durch die Verwaltung: Mit dem Einmal-Code
    /// gibt es erst eine Anmeldung, wenn die Person ihren eigenen Schutz
    /// festlegt. Der Server sagt das mit 409 („neue_pin_noetig") und nennt
    /// die Art. Dann fragt das Eingabefeld zweimal — „Neue PIN festlegen",
    /// „Noch einmal" —, damit ein Tippfehler niemanden aussperrt; erst bei
    /// gleichen Eingaben geht die Anmeldung mit dem neuen Schutz noch
    /// einmal. Die Ansicht zeigt `neuerSchutz?.titel` und leert das Feld
    /// nach jedem Schritt.
    public private(set) var neuerSchutz: NeuerSchutz?

    /// Das Festlegen abbrechen — etwa beim Zurück zur Profilauswahl.
    public func neuenSchutzAbbrechen() { neuerSchutz = nil }

    private func anmeldenMitSchutz(
        wer: String, secret: String,
        senden: (APIClient, String, String?, String) async throws -> Void
    ) async {
        let laufend = neuerSchutz?.wer == wer ? neuerSchutz : nil
        if laufend == nil { neuerSchutz = nil }
        if var schritt = laufend, schritt.erste == nil {
            // Erste Eingabe des neuen Schutzes: noch nichts schicken.
            schritt.erste = secret
            neuerSchutz = schritt
            return
        }
        if var schritt = laufend, schritt.erste != secret {
            schritt.erste = nil
            neuerSchutz = schritt
            lastError = String(localized: "Die beiden Eingaben stimmen nicht überein.", bundle: .bobcineKit, locale: .bobcine)
            return
        }
        do {
            if let schritt = laufend {
                try await senden(client, schritt.code, secret, schritt.art)
            } else {
                try await senden(client, secret, nil, "pin")
            }
            neuerSchutz = nil
            let neu = await client.token
            speichereToken(neu)
            await aussenNachAnmeldung()
            try await hinein()
        } catch {
            let fehler = error as? BobcineError
            if case .neuerSchutzNoetig(let art, _)? = fehler {
                // Der Server will den eigenen Schutz — auch nach einem
                // zweiten Versuch mit dem Einmal-Code als neuer PIN.
                neuerSchutz = NeuerSchutz(wer: wer, code: laufend?.code ?? secret, art: art)
            } else if var schritt = laufend, fehler?.status == 400 {
                // Die Wahl passte nicht (zu kurz …): von vorn, mit der
                // Meldung des Servers.
                schritt.erste = nil
                neuerSchutz = schritt
            } else {
                // Abgelaufen, zu viele Versuche, kein Netz: zurück zum
                // gewöhnlichen Feld; die Meldung bleibt stehen.
                neuerSchutz = nil
            }
            lastError = Self.text(error)
        }
    }

    /// Von unterwegs anmelden: mit Profilname und PIN oder Passwort. Was
    /// der Server dazu sagt — falsch, zu viele Versuche („bitte N Minuten
    /// warten"), Profil ohne PIN —, steht danach unverändert in `lastError`.
    public func unlockUnterwegs(name: String, secret: String) async {
        lastError = nil
        let wer = "name:" + name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        await anmeldenMitSchutz(wer: wer, secret: secret) { client, geheim, neu, neuArt in
            _ = try await client.unlock(name: name, secret: geheim,
                                        deviceName: DeviceProfile.current.name,
                                        neu: neu, neuArt: neuArt)
        }
    }

    public func setUpOwner(name: String, password: String) async {
        lastError = nil
        do {
            _ = try await client.setUpOwner(name: name, password: password,
                                            deviceName: DeviceProfile.current.name)
            let neu = await client.token
            speichereToken(neu)
            if !ueberAussen { client.zurueckhalten(nil) }
            try await hinein()
        } catch {
            lastError = Self.text(error)
        }
    }

    public func redeemInvite(code: String, name: String, pin: String) async {
        lastError = nil
        do {
            _ = try await client.redeemInvite(
                code: code, name: name,
                lockKind: pin.isEmpty ? "none" : "pin", secret: pin)
        } catch {
            lastError = Self.text(error)
            return
        }
        // Ab hier ist die Einladung eingelöst und dieses Gerät angemeldet. Reisst
        // es jetzt ab, geht es später von selbst weiter: Ein Fehler im Formular
        // hiesse noch einmal tippen, und dann „schon benutzt".
        let neu = await client.token
        speichereToken(neu)
        await aussenNachAnmeldung()
        do {
            try await hinein()
        } catch {
            if !APIClient.istAbbruch(error) { nichtErreichbar(error) }
        }
    }

    /// Abmelden: erst beim Server (dieses Token gilt danach nicht mehr),
    /// dann hier. Ein Fehler dort hält das Abmelden hier nicht auf.
    public func signOut() async {
        if adminSperre != nil { adminEntsperrenAbbrechen() }
        if bestaetigungOffen || !bestaetigungWarter.isEmpty { bestaetigenAbbrechen() }
        if await client.token != nil {
            try? await client.diesesGeraetAbmelden()
        }
        await signOutLocally()
        await profilwahlZeigen()
    }

    /// Das eigene Konto löschen (DELETE /me, App Store 5.1.1(v)) — mit PIN
    /// oder Passwort in `code`, ohne Schutz mit dem Wort in `bestaetigen`.
    /// Danach ist auf diesem Gerät nichts mehr davon: das Token aus dem
    /// Schlüsselbund, die Downloads des Kontos. Der Server bleibt in der
    /// Liste — er gehört dem Haushalt, nicht dem Konto — und die
    /// Profilauswahl kommt.
    public func eigenesKontoLoeschen(code: String, bestaetigen: String) async throws {
        let serverId = aktiverServer?.id
        let accountId = me?.account.id
        try await client.kontoLoeschen(code: code, bestaetigen: bestaetigen)
        // Das Token gilt nicht mehr: erst vergessen, dann abmelden — sonst
        // zeigte das Abmelden dem Server noch ein totes Token.
        await client.setToken(nil)
        #if !os(tvOS)
        if let serverId, let accountId {
            Downloads.shared.kontoEntfernen(serverId: serverId, accountId: accountId)
        }
        #endif
        await signOut()
    }

    private func signOutLocally() async {
        suchenAufhoeren()
        neuerSchutz = nil
        if let id = aktiverServer?.id { kontoVergessen(id) }
        speichereToken(nil)
        await client.setToken(nil)
        // Ohne Profil gilt wieder, was der Server vorgibt.
        spracheAnwenden(mitProfil: false)
    }

    // MARK: - Ohne Server

    /// Wer auf diesem Gerät bei welchem Server angemeldet ist — damit die
    /// App ohne Netz weiss, wessen Downloads sie zeigen darf. Nur die
    /// Kennung, kein Name.
    private static func kontoSchluessel(_ serverId: String) -> String { "bobcine.konto." + serverId }

    /// Nach dem Abmelden bleibt nichts zurück: weder wer angemeldet war noch
    /// wonach gesucht wurde.
    private func kontoVergessen(_ serverId: String) {
        UserDefaults.standard.removeObject(forKey: Self.kontoSchluessel(serverId))
        UserDefaults.standard.removeObject(forKey: Self.zeitSchluessel(serverId))
        SuchverlaufSpeicher.vergessen(serverId: serverId)
    }

    /// Das Profil, dessen Downloads gerade gelten: das angemeldete — oder,
    /// wenn der Server nicht antwortet, das, das auf diesem Gerät angemeldet
    /// blieb. nil: niemand.
    public var downloadKonto: (serverId: String, accountId: String)? {
        guard let server = aktiverServer?.id else { return nil }
        if let me { return (server, me.account.id) }
        switch stage {
        case .needsServer, .unerreichbar: break
        default: return nil
        }
        guard let konto = UserDefaults.standard.string(forKey: Self.kontoSchluessel(server)) else { return nil }
        return (server, konto)
    }

    // MARK: - Downloads eines Kinderprofils

    /// Ob für das angemeldete Profil eine Bildschirmzeit gilt — gemerkt für
    /// die Zeit ohne Server.
    private static func zeitSchluessel(_ serverId: String) -> String { "bobcine.bildschirmzeit." + serverId }

    /// Nach dem Anmelden und mit jedem frischen Stand. Nur Kinderprofile
    /// haben eine Bildschirmzeit; bis der Server geantwortet hat, gilt sie
    /// für sie als eingeschaltet.
    private func zeitregelMerken(_ me: Me) async {
        guard let id = aktiverServer?.id else { return }
        let k = Self.zeitSchluessel(id), ablage = UserDefaults.standard
        guard me.account.isKid else { ablage.removeObject(forKey: k); return }
        if ablage.object(forKey: k) == nil { ablage.set(true, forKey: k) }
        do {
            let zeit = try await client.bildschirmzeit()
            guard self.me?.account.id == me.account.id, aktiverServer?.id == id else { return }
            ablage.set(zeit.aktiv, forKey: k)
        } catch where BobcineError.fehltAufServer(error) {
            ablage.set(false, forKey: k)
        } catch {
            // Nicht zu erfahren: Es bleibt beim letzten Stand.
        }
    }

    /// Wie ein Download gespielt wird.
    public enum DownloadWeg: Equatable, Sendable {
        case vomGeraet
        /// Über den Server, obwohl die Datei hier liegt: Nur er zählt die
        /// Bildschirmzeit und hält an, wenn sie um ist.
        case vomServer
        case gesperrt(String)
    }

    public nonisolated static var ohneServerGesperrt: String {
        String(localized: "Für dein Profil gilt eine Bildschirmzeit. Downloads spielen darum nur, wenn der Server erreichbar ist.", bundle: .bobcineKit, locale: .bobcine)
    }

    public nonisolated static var titelGesperrt: String {
        String(localized: "Dieser Titel ist für dein Profil nicht mehr freigegeben.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Die Entscheidung ohne Netz: `angemeldet`, ob der Server gerade
    /// antwortet; `gesperrt`, was er zuletzt zu diesem Titel sagte.
    public nonisolated static func downloadWeg(zeitregel: Bool, angemeldet: Bool, gesperrt: Bool) -> DownloadWeg {
        if gesperrt { return .gesperrt(titelGesperrt) }
        guard zeitregel else { return .vomGeraet }
        return angemeldet ? .vomServer : .gesperrt(ohneServerGesperrt)
    }

    #if !os(tvOS)
    /// Darf dieser Download jetzt laufen, und woher? Die Regeln des Servers
    /// gelten auch für das, was schon auf dem Gerät liegt.
    public func downloadWeg(_ e: DownloadEintrag) async -> DownloadWeg {
        // Frisch fragen: Die Bildschirmzeit kann eben erst eingeschaltet
        // worden sein, während die App offen war.
        if let me, me.account.isKid { await zeitregelMerken(me) }
        let zeitregel = UserDefaults.standard.bool(forKey: Self.zeitSchluessel(e.serverId))
        var gesperrt = e.gesperrt == true
        if let me, me.account.isKid, let frisch = await istGesperrt(e.item.id) {
            gesperrt = frisch
            Downloads.shared.sperren(e.fileId, frisch)
        }
        return Self.downloadWeg(zeitregel: zeitregel, angemeldet: me != nil && !ohneServer, gesperrt: gesperrt)
    }

    /// Beim Hineinkommen für jeden Download eines Kinderprofils nachsehen,
    /// ob es den Titel noch sehen darf — damit es auch ohne Server gilt.
    public func downloadsPruefen() async {
        guard let me, me.account.isKid, let server = aktiverServer?.id else { return }
        let da = Downloads.shared.katalog.eigene(serverId: server, accountId: me.account.id).filter { $0.zustand == .fertig }
        for e in da {
            guard !Task.isCancelled, self.me?.account.id == me.account.id else { return }
            if let gesperrt = await istGesperrt(e.item.id) { Downloads.shared.sperren(e.fileId, gesperrt) }
        }
    }

    /// nil: nicht zu erfahren (kein Netz, Server beschäftigt).
    private func istGesperrt(_ id: String) async -> Bool? {
        do {
            _ = try await client.request("GET", "/items/\(id)", frist: 5)
            return false
        } catch {
            switch (error as? BobcineError)?.status {
            case 403?, 404?: return true
            default: return nil
            }
        }
    }
    #endif

    /// Angemeldet, mit frischem Stand des Profils — und dessen Sprache.
    private func angemeldet(_ me: Me) {
        if let id = aktiverServer?.id {
            UserDefaults.standard.set(me.account.id, forKey: Self.kontoSchluessel(id))
        }
        stage = .signedIn(me)
        spracheAnwenden()
    }

    /// Die wirksame Sprache neu bestimmen: Profil, sonst Server, sonst
    /// Gerät. Ändert sie sich, merkt `Sprache` sie sich für den nächsten
    /// Start, und die Ansichten bauen sich in der neuen Sprache auf.
    private func spracheAnwenden(mitProfil: Bool = true) {
        // Ein Profil ohne eigene Wahl hat in /me die Vorgabe des Servers;
        // ein älterer Server schickt nur die Prefs.
        let profil = mitProfil ? me.flatMap { $0.sprache ?? $0.prefs["sprache"] } : nil
        let neu = Sprache.wirksam(profil: profil, server: serverSprache)
        // Nur merken, was Profil oder Server sagen. Die Sprache des Geräts
        // als Notlösung festzuhalten hiesse, einen späteren Wechsel am
        // Gerät zu überhören.
        Sprache.setzen(neu, merken: Sprache.bekannt(profil) != nil || serverSprache != nil)
        if sprache != neu { sprache = neu }
    }

    /// Die eigene Sprache wählen: eine der fünf, oder nil für „wie der
    /// Server". Gibt die Meldung des Servers zurück, wenn es nicht klappt.
    @discardableResult
    public func spracheWaehlen(_ id: String?) async -> String? {
        await prefsSetzen(["sprache": id.flatMap(Sprache.bekannt) ?? ""])
    }

    /// Die eigene Wahl des Profils („" = wie der Server), wie sie in den
    /// Prefs steht.
    public var eigeneSprache: String? {
        Sprache.bekannt(me?.prefs["sprache"])
    }

    /// Die Sprache des Servers setzen (nur Mac, Besitzer oder Vollzugriff).
    /// Danach gilt sie für alle Profile ohne eigene Wahl — auch für dieses,
    /// darum wird /me neu geholt.
    public func serverSpracheSetzen(_ id: String) async throws {
        guard let id = Sprache.bekannt(id) else { return }
        try await verwaltet { try await client.adminSpracheSetzen(id) }
        serverSprache = id
        await refreshMe()
        spracheAnwenden()
    }

    /// Der Server hat das Token mitten in der Sitzung zurückgewiesen —
    /// etwa nach „Überall abmelden" auf einem anderen Gerät. Offene Dialoge
    /// gehen zu, damit keine Anfrage für immer wartet, und die App wechselt
    /// zur Anmeldung.
    func anmeldungAbgelaufen() async {
        guard case .signedIn = stage else { return }
        if adminSperre != nil { adminEntsperrenAbbrechen() }
        if bestaetigungOffen || !bestaetigungWarter.isEmpty { bestaetigenAbbrechen() }
        await signOutLocally()
        await profilwahlZeigen()
        lastError = String(localized: "Deine Anmeldung gilt nicht mehr. Bitte melde dich neu an.", bundle: .bobcineKit, locale: .bobcine)
    }

    /// Ein anderes Gerät hat den Code freigegeben (siehe `CodeAnmeldung`):
    /// das Token gehört jetzt diesem Gerät, für den aktiven Server.
    public func mitCodeAnmelden(token: String) async {
        lastError = nil
        await client.setToken(token)
        speichereToken(token)
        await aussenNachAnmeldung()
        do {
            try await hinein()
        } catch {
            lastError = Self.text(error)
        }
    }

    /// Nach einer Änderung an den eigenen Einstellungen neu laden.
    public func refreshMe() async {
        guard case .signedIn = stage else { return }
        if let fresh = try? await client.me() {
            angemeldet(fresh)
            await zeitregelMerken(fresh)
        }
        // Nebenbei: Läuft der Medienschlüssel bald ab (App lange offen,
        // Fernseher über Nacht an), gibt es hier einen neuen.
        try? await client.medienSchluesselHolen()
    }

    /// Einstellungen des Profils ändern — Sprachen, Untertitel, Schalter.
    /// Der Server antwortet mit dem frischen Stand, der gleich gilt. Gibt
    /// die Meldung des Servers zurück, wenn es nicht klappt.
    @discardableResult
    public func prefsSetzen(_ werte: [String: String]) async -> String? {
        guard case .signedIn = stage else { return nil }
        do {
            angemeldet(try await client.updatePrefs(werte))
            return nil
        } catch {
            return Self.text(error)
        }
    }

    // MARK: - Eigener Stand

    /// Zählt hoch, sobald sich am eigenen Stand etwas geändert hat: eine
    /// Wiedergabe ging zu, ein Haken, die Merkliste, ein Favorit. Startseite
    /// („Weiterschauen"), Merkliste und Favoriten laden dann neu — wie im
    /// Browser, wo sie nach jeder Änderung sofort stimmen. Vorher blieben
    /// sie stehen, bis man sie von Hand auffrischte.
    public private(set) var standAenderung = 0

    public func standGeaendert() { standAenderung &+= 1 }

    // MARK: - Vorschlag der Startseite

    /// Der Titel, der oben auf der Startseite vorgeschlagen wurde, solange
    /// die App läuft — wie im Browser (heldGewaehlt): Neu laden behält ihn,
    /// solange er noch passt (`Startseite.vorschlag`); beim nächsten Start
    /// kommt ein anderer.
    @ObservationIgnored public var startVorschlag: String?

    // MARK: - Gewählte Staffel

    /// Die zuletzt gewählte Staffel einer Serie, solange die App läuft —
    /// wie im Browser (S.staffelWahl) nur für eine Serie: Wer Staffel 3
    /// wählt, zurückgeht und die Serie wieder öffnet, sieht Staffel 3.
    /// Siehe `Titelseite.startStaffel`.
    @ObservationIgnored private var staffelWahl: (serie: String, staffel: String)?

    public func staffelMerken(serie: String, staffel: String) { staffelWahl = (serie, staffel) }

    public func gemerkteStaffel(serie: String) -> String? {
        guard let w = staffelWahl, w.serie == serie else { return nil }
        return w.staffel
    }

    // MARK: - Profilbild und Neuigkeiten

    /// Zählt hoch, sobald ein eigenes Bild hochgeladen wurde — es hängt als
    /// `?v=` an der Bildadresse, damit nirgends das alte stehen bleibt.
    public private(set) var avatarStand = 0

    /// Die Adresse des eigenen Bilds eines Kontos, mit dem Stand.
    public func avatarURL(accountId: String) async -> URL {
        await client.avatarURL(accountId: accountId, stand: avatarStand)
    }

    /// Eine Farbe oder Figur wählen. Gibt die Meldung des Servers zurück,
    /// wenn es nicht klappt.
    public func avatarSetzen(_ wert: String) async -> String? {
        do {
            angemeldet(try await client.setAvatar(wert))
            return nil
        } catch {
            return Self.text(error)
        }
    }

    /// Ein eigenes Bild hochladen (JPEG). Der Server verkleinert es.
    public func avatarHochladen(_ jpeg: Data) async -> String? {
        do {
            let me = try await client.uploadAvatar(jpeg, art: "image/jpeg")
            avatarStand += 1
            angemeldet(me)
            return nil
        } catch {
            return Self.text(error)
        }
    }

    /// Die Liste der Neuigkeiten wurde geöffnet: alles bis jetzt gilt als
    /// gelesen, der Punkt verschwindet.
    public func neuigkeitenGelesen() async {
        try? await client.newsSeen()
        await refreshMe()
    }

    // MARK: - Hilfen

    /// „192.168.1.20“, „bobcine.local:8097“, „http://…“ — alles soll gehen.
    ///
    /// nonisolated, weil es nur rechnet: so lässt es sich aus jedem
    /// Zusammenhang aufrufen, auch aus einem Test.
    public nonisolated static func normalize(_ input: String) -> URL? {
        var text = input.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return nil }
        if !text.contains("://") { text = "http://" + text }
        guard var comps = URLComponents(string: text), let host = comps.host, !host.isEmpty
        else { return nil }
        if comps.port == nil && comps.scheme == "http" { comps.port = 8097 }
        comps.path = ""
        comps.query = nil
        return comps.url
    }

    nonisolated static func unerreichbar(_ error: any Error) -> Bool {
        if case .unreachable? = error as? BobcineError { return true }
        return false
    }

    /// Was in einer Meldung steht. Eine Meldung beginnt gross — auch eine
    /// ältere, kleingeschriebene vom Server („nicht gefunden"), wie im
    /// Browser (toast).
    public nonisolated static func text(_ error: any Error) -> String {
        // „Swift.CancellationError-Fehler 1" hilft niemandem: Wer das zu
        // sehen bekommt, wartete auf eine Antwort, die nicht kam.
        let echt: any Error = APIClient.istAbbruch(error) ? BobcineError.unreachable(URLError(.timedOut)) : error
        return grossAnfang((echt as? BobcineError)?.errorDescription ?? echt.localizedDescription)
    }

    public nonisolated static func grossAnfang(_ text: String) -> String {
        guard let erstes = text.first else { return text }
        return erstes.uppercased() + text.dropFirst()
    }
}

/// Der Schritt beim Festlegen des eigenen Schutzes nach einem Zurücksetzen
/// (Session.neuerSchutz). `wer`: die Kennung des Profils oder „name:…" von
/// unterwegs; `erste`: die erste Eingabe, nil solange sie fehlt.
public struct NeuerSchutz: Equatable, Sendable {
    public let wer: String
    let code: String
    /// pin oder password — wie der Server es nennt.
    public let art: String
    var erste: String?

    /// Kommt gerade die zweite Eingabe?
    public var zweiteEingabe: Bool { erste != nil }

    /// Die Überschrift über dem Eingabefeld.
    public var titel: String {
        if erste != nil {
            return String(localized: "Noch einmal", bundle: .bobcineKit, locale: .bobcine)
        }
        return art == "password"
            ? String(localized: "Neues Passwort festlegen", bundle: .bobcineKit, locale: .bobcine)
            : String(localized: "Neue PIN festlegen", bundle: .bobcineKit, locale: .bobcine)
    }
}

/// Der zuletzt gesehene Stand des Netzes — vom Wächter auf seiner eigenen
/// Warteschlange gelesen und geschrieben, darum mit Schloss.
private final class NetzwechselStand: @unchecked Sendable {
    private let lock = NSLock()
    private var zuletzt: String?

    /// true, wenn es vorher einen anderen Stand gab.
    func wechsel(zu jetzt: String) -> Bool {
        lock.lock(); defer { lock.unlock() }
        let vorher = zuletzt
        zuletzt = jetzt
        return vorher != nil && vorher != jetzt
    }
}
