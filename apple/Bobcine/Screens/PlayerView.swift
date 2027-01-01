// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import AVKit
import BobcineKit

/// Der Player.
///
/// Auf iPhone und iPad zeichnet Bobcine die ganze Steuerung selbst
/// (Screens/Player/PlayerSteuerung.swift), wie im Browser: oben Schliessen,
/// Titel, AirPlay, Chromecast und Bild-in-Bild; in der Mitte 10 s zurück,
/// Abspielen/Pause, 10 s vor; unten die Knöpfe für Folgen, Untertitel, Ton,
/// Qualität und Tempo, darunter die Zeitleiste mit Vorschaubildern. Die
/// Steuerung tritt nach ein paar Sekunden zurück, solange der Film läuft.
/// Das Bild selbst liegt in einer `AVPlayerLayer` (Screens/Player/PlayerBild.swift),
/// nicht mehr in `AVPlayerViewController`: dessen Steuerung lag über oder
/// unter den eigenen Einblendungen, und man konnte weder spulen noch
/// sonst etwas einstellen. Bild-in-Bild kommt jetzt von
/// `AVPictureInPictureController`, Sperrbildschirm und Kontrollzentrum
/// von `JetztLaeuft` — beides hatte vorher AVKit erledigt.
///
/// Auf dem Mac dieselbe Steuerung: Die von AVKit sprang 15 s statt 10 und
/// zeigte die ganze Länge statt der Restzeit. Über dem Bild liegen ausserdem
///
/// - „Vorspann überspringen", solange die Stelle im Vorspann liegt;
/// - „Als Nächstes" im Abspann und nach dem Ende;
/// - die Untertitel selbst, als Text unten im Bild — die direkte Datei hat
///   keine, und so sehen HLS und direkt gleich aus.
///
/// Ton bei Stummschalter, Weiterspielen im Bild-in-Bild und die Steuerung
/// auf dem Sperrbildschirm brauchen die Audio-Sitzung `.playback`, die
/// `Playback` vor dem Abspielen setzt.
///
/// Mit `liste` spielt er eine ganze Liste am Stück; sonst den einen Titel,
/// und bei einer Folge danach die nächste, wenn „Folgen automatisch
/// weiter" an ist. Was als Nächstes kommt, entscheidet `Abspielfolge` in
/// BobcineKit — hier steht nur, wie es aussieht.
struct PlayerView: View {
    @Environment(Session.self) var session
    @Environment(\.dismiss) private var dismiss
    @Environment(\.scenePhase) private var scenePhase
    let item: Item
    var liste: [Item]? = nil
    var ab: Int = 0
    /// „Von vorn": der erste Titel beginnt am Anfang, nicht am Stand.
    var vonVorn = false
    /// Die gewählte Fassung; nil heisst die erste.
    var datei: String? = nil
    /// Ein heruntergeladener Titel: die Datei dieses Downloads, ohne Server.
    var offlineDatei: String? = nil
    /// Die Vorschaubilder fürs Spulen, sobald der Server welche hat.
    @State var vorschau: Vorschaubilder?
    /// Schon geschlossen — ein zweites Schliessen (Knopf und Fenster
    /// zugleich) soll nichts doppelt tun.
    @State private var geschlossen = false

    @State var folge: Abspielfolge?
    /// Ob die Steuerung zu sehen ist.
    @State var showInfo = true
    @State var feld: SpurenFeld.Art?
    @State private var hinweis: String?
    /// Staffeln und Folgen fürs Folgen-Feld — geladen beim ersten Öffnen.
    @State var folgenwahl: Folgenwahl?
    /// Ein Download, der fehlt — dann gibt es nichts abzuspielen.
    @State private var hinweisOffline: String?
    /// OpenSubtitles ist eingerichtet und dieses Profil darf holen: im
    /// Untertitel-Feld steht dann „Untertitel suchen …".
    @State private var untertitelGeht = false
    @State var untertitelSuche = false
    /// Die Tafel von „Gemeinsam schauen" mit dem Code.
    @State var zusammenTafel = false
    /// Wohin der Chromecast soll — oder warum es nicht geht (Chromecast.swift).
    /// nil, solange Chromecast aus ist.
    @State var castBasis: CastAdresse.Ergebnis?

    // Für die eigene Steuerung (Screens/Player/PlayerSteuerung.swift).
    @Environment(\.accessibilityVoiceOverEnabled) var voiceOver
    /// Spielt, wartet, Stelle — was AVPlayer gerade tut.
    @State var takt = PlayerTakt()
    @State var bildImBild = BildImBild()
    /// Sperrbildschirm und Kontrollzentrum.
    @State var jetztLaeuft = JetztLaeuft()
    /// Das Wiedergabetempo; gilt auch für die nächste Folge.
    @State var tempo: Float = 1
    /// Wohin auf der Zeitleiste gerade gezogen wird (Sekunden) — nil,
    /// solange niemand zieht.
    @State var ziel: Double?
    /// Die kurze Anzeige nach einem Doppeltipp („−20 s").
    @State var sprung: Sprung?
    /// Zählt jede Berührung der Steuerung — das Ausblenden beginnt dann neu.
    @State var beruehrt = 0
    /// Bild füllt den Bildschirm (mit zwei Fingern aufgezogen).
    @State var fuellen = false
    #if os(macOS)
    /// Die Lautstärke dieses Players; gilt auch für die nächste Folge.
    @State var laut: Float = 1
    /// Wie laut es vor „Stumm" war.
    @State var lautVorher: Float = 1
    /// Wo der Zeiger zuletzt war, und wann er die Steuerung zuletzt holte.
    @State var zeigerOrt = CGPoint.zero
    @State var zeigerZeit = Date.distantPast
    #endif

    var playback: Playback? { folge?.playback }

    // In Schritten: Am Stück brauchte der Compiler für die Typen am Mac zu lange.
    var body: some View {
        mitAblauf
        #if os(macOS)
        // Für das Menü: Leertaste und Pfeile wirken auf diesen Player,
        // solange sein Fenster vorne ist.
        .focusedSceneValue(\.bobcineWiedergabe, playback)
        .navigationTitle(fensterTitel)
        .navigationSubtitle(fensterZeile)
        #endif
        // Die Verwaltungssperre: antwortet der Server beim Markieren des
        // Vorspanns mit „gesperrt", erscheint der Entsperr-Dialog hier,
        // über dem Player — der im Gerüst darunter käme nicht nach oben.
        .sheet(isPresented: Binding(
            get: { session.adminSperre != nil },
            set: { if !$0 { session.adminEntsperrenAbbrechen() } })) {
            AdminUnlockView().environment(session)
        }
        #if os(iOS)
        .statusBarHidden()
        .persistentSystemOverlays(.hidden)
        #endif
        // Der Player ist immer dunkel — auch wenn die App hell eingestellt ist.
        .preferredColorScheme(.dark)
    }

    /// Bild, Steuerung, Meldungen.
    private var inhalt: some View {
        ZStack {
            Color.black.ignoresSafeArea()

            if let playback, let player = playback.player {
                #if os(iOS)
                PlayerBild(player: player, bildImBild: bildImBild, fuellen: fuellen)
                    .ignoresSafeArea()
                    .accessibilityHidden(true)
                #else
                PlayerBild(player: player, bildImBild: bildImBild)
                    .ignoresSafeArea(edges: [.horizontal, .bottom])
                    .accessibilityHidden(true)
                #endif
            } else if folge?.naechster == nil, (hinweisOffline ?? folge?.hinweis ?? playback?.error) == nil {
                // Nicht unter einer Meldung: Der Titel stand sonst hinter
                // ihrem Knopf „Zurück“.
                VStack(spacing: 16) {
                    ProgressView().controlSize(.large)
                    Text(folge?.aktuell?.title ?? item.title)
                        .font(.headline).foregroundStyle(Theme.label2)
                }
            }

            if let playback, playback.laeuft {
                steuerung(playback)
            }

            if let error = hinweisOffline ?? folge?.hinweis ?? playback?.error {
                VStack(spacing: 16) {
                    Text("Das lässt sich nicht abspielen").font(.headline)
                    Text(error).font(.callout).foregroundStyle(Theme.label2)
                        .multilineTextAlignment(.center).frame(maxWidth: 420)
                    HStack(spacing: 10) {
                        if folge?.kannUeberspringen == true, folge?.hinweis == nil {
                            Button("Überspringen") {
                                Task { await folge?.ueberspringen() }
                            }
                            .buttonStyle(QuietButtonStyle())
                        }
                        Button("Zurück") { close() }.buttonStyle(QuietButtonStyle())
                    }
                }
                .padding(40)
                .background(.black.opacity(0.75))
            }

            #if canImport(GoogleCast) && os(iOS)
            // Läuft dieser Titel auf dem Chromecast, liegt die Fernbedienung
            // über dem angehaltenen Bild.
            if let playback, let laufend = Chromecast.shared.laufend,
               laufend.itemId == playback.item?.id, laufend.fileId == playback.file?.id {
                CastFernbedienung(cast: Chromecast.shared,
                                  hierWeiter: { hierWeiterschauen(playback) },
                                  beenden: { castBeenden(playback) })
                    .transition(.opacity)
            }
            #endif

            if let folge, folge.naechster != nil, !folge.imAbspann {
                UpNextCard(folge: folge, kompakt: false)
                    .padding(24)
                    .transition(.opacity)
            }
        }
    }

    /// Dazu, was beim Öffnen geschieht und darüber erscheint.
    private var mitStart: some View {
        inhalt
        .overlay(alignment: .topLeading) { closeButton }
        .zusammenAbgleich(playback) { await folge?.springe(zu: $0) }
        .overlay(alignment: .top) { hinweisZeile }
        .overlay(alignment: .top) { if playback?.suchtServer == true { ohneServerZeile } }
        // VoiceOver: das Wischen mit zwei Fingern (Z) schliesst, auch wenn
        // der Knopf gerade ausgeblendet ist.
        .accessibilityAction(.escape) { close() }
        .task { await begin() }
        .task { if offlineDatei == nil { untertitelGeht = await UntertitelHolen.verfuegbar(session) } }
        #if canImport(GoogleCast) && os(iOS)
        // Chromecast: einmal je Player ermitteln, ob und wie der Chromecast
        // den Server erreicht (ein Name wird dafür aufgelöst).
        .task(id: Chromecast.shared.aktiv) { await castBasisErmitteln() }
        // Eben im Player einen Chromecast gewählt: den Titel gleich schicken.
        .onChange(of: Chromecast.shared.verbunden) { _, jetzt in
            if jetzt, Chromecast.shared.laufend == nil, let playback, playback.laeuft {
                Task { await aufChromecast(playback) }
            }
        }
        #endif
        .sheet(isPresented: $untertitelSuche) {
            if let playback, let laufend = playback.item {
                UntertitelSucheView(itemId: laufend.id, fileId: playback.file?.id,
                                    titel: laufend.title) { geholt in
                    playback.untertitelGeholt(spuren: geholt.tracks, neu: geholt.neu)
                }
                .environment(session)
            }
        }
    }

    /// Dazu, was die Wiedergabe begleitet.
    private var mitAblauf: some View {
        mitStart
        // Die Steuerung tritt zurück, wenn eine Weile niemand etwas tut
        // (PlayerSteuerung.swift) …
        .task(id: ausblendeStand) { await vielleichtAusblenden() }
        // … ein neuer Player (Tonspur, Qualität, nächste Folge) bekommt
        // Beobachter, Tempo und Sperrbildschirm.
        .task(id: playback?.player.map { ObjectIdentifier($0) }) { playerUebernehmen() }
        .task(id: playback?.item?.id) { await jetztLaeuftAngaben() }
        .onChange(of: playback?.duration) { _, _ in jetztLaeuft.aktualisieren() }
        .task(id: sprung?.nr) { await sprungAusblenden() }
        .task(id: playback?.trickplay) {
            if let info = playback?.trickplay, let fileId = playback?.file?.id {
                vorschau = Vorschaubilder(client: session.client, fileId: fileId, info: info)
            } else {
                vorschau = nil
            }
        }
        // In den Hintergrund: Stand jetzt sichern. Ob die App zurückkommt,
        // weiss niemand — und iOS lässt ihr dafür nur Sekunden.
        .onChange(of: scenePhase) { _, phase in
            if phase == .background { standImHintergrundSichern() }
        }
        .onChange(of: folge?.fertig ?? false) { _, done in
            if done { close() }
        }
        // Ein Film in Teilen: bei jedem Teil kurz „Teil 2 von 3" oben im Bild.
        .onChange(of: playback?.file?.id) { _, _ in
            if let teil = playback?.teilBeschriftung { Task { await melde(teil) } }
        }
        .onDisappear {
            steuerungAbbauen()
            Task { await folge?.stop() }
            #if os(macOS)
            NotificationCenter.default.post(name: .bobcinePlayerZu, object: nil)
            #endif
        }
    }

    #if os(macOS)
    /// Wie das Fenster heisst: „S1 F3 · Name", darunter die Serie.
    private var fensterTitel: String {
        if let playback { return titelZeile(playback) }
        return folge?.aktuell?.title ?? item.title
    }

    private var fensterZeile: String {
        guard let playback else { return "" }
        return unterZeile(playback) ?? ""
    }
    #endif

    // MARK: - Über dem Bild

    /// „Untertitel suchen …" gibt es bei Filmen und Folgen, nicht offline.
    func untertitelSuchbar(_ playback: Playback) -> Bool {
        guard untertitelGeht, !playback.spieltOffline, let kind = playback.item?.kind else { return false }
        return kind == "movie" || kind == "episode"
    }

    /// Was „Untertitel suchen …" tut — nil, wenn es das hier nicht gibt.
    func untertitelSuchAktion(_ playback: Playback) -> (() -> Void)? {
        guard untertitelSuchbar(playback) else { return nil }
        return {
            // Das Video hält an, solange gesucht wird.
            playback.player?.pause()
            untertitelSuche = true
        }
    }

    func symbol(_ name: String, hilfe: String, aktiv: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: name)
                .font(.zeile(.callout, .semibold))
                .foregroundStyle(.white)
                .frame(width: 40, height: 40)
                .background(Circle().fill(aktiv ? Theme.accent.opacity(0.75) : .black.opacity(0.5)))
        }
        .buttonStyle(.plain)
        .help(hilfe)
        .accessibilityLabel(hilfe)
    }

    /// Das Folgen-Feld öffnen und dabei die Staffel der laufenden Folge laden.
    func folgenOeffnen(_ playback: Playback) {
        let wahl = folgenwahl ?? Folgenwahl(client: session.client)
        folgenwahl = wahl
        if let jetzt = playback.item {
            Task { await wahl.laden(fuer: jetzt, serieId: playback.seriesId) }
        }
        oeffne(.folgen)
    }

    func naechsteFolge() async {
        guard let folge else { return }
        if !(await folge.naechsteFolge()) {
            await melde(String(localized: "Das war die letzte Folge.", bundle: .bobcine, locale: .bobcine))
        }
    }

    func oeffne(_ art: SpurenFeld.Art) {
        withAnimation(.easeOut(duration: 0.18)) { feld = feld == art ? nil : art }
    }

    @ViewBuilder
    private var closeButton: some View {
        if closeSichtbar {
            Button(action: close) {
                Image(systemName: "chevron.down")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.white)
                    .frame(width: 42, height: 42)
                    .background(Circle().fill(.black.opacity(0.45)))
            }
            .buttonStyle(.plain)
            .padding(18)
            .accessibilityLabel("Player schliessen")
            .transition(.opacity)
        }
    }

    /// Ohne laufendes Bild gibt es keine Steuerung, die zurückführt — dann
    /// steht der Knopf da. Sonst steht das Schliessen in der Steuerung, am Mac
    /// in der Titelleiste des Fensters.
    private var closeSichtbar: Bool { playback?.player == nil }

    /// Eine kurze Meldung oben — etwa „Vorspann markiert".
    @ViewBuilder
    private var hinweisZeile: some View {
        if let hinweis {
            Text(hinweis)
                .font(.callout.weight(.medium))
                .foregroundStyle(.white)
                .padding(.horizontal, 14).padding(.vertical, 8)
                .background(Capsule().fill(.black.opacity(0.6)))
                .padding(.top, 24)
                .transition(.opacity)
        }
    }

    /// Mitten im Film fehlt der Server: Das Rad allein sagte nicht, warum.
    private var ohneServerZeile: some View {
        Label("Server nicht erreichbar – Bobcine verbindet sich von selbst", systemImage: "wifi.slash")
            .font(.callout.weight(.medium))
            .foregroundStyle(.white)
            .padding(.horizontal, 16).padding(.vertical, 10)
            .background(Capsule().fill(.black.opacity(0.75)))
            .padding(.top, 72).padding(.horizontal, 16)
            .accessibilityIdentifier("ohne-server")
    }

    // MARK: - Ablauf

    private func begin() async {
        let coordinator: Abspielfolge
        let prefs = session.me?.prefs ?? [:]
        #if !os(tvOS)
        if let offlineDatei {
            let downloads = Downloads.shared
            downloads.vorbereiten()
            guard let eintrag = downloads.katalog[offlineDatei], let datei = downloads.lokaleDatei(eintrag) else {
                hinweisOffline = String(localized: "Dieser Download ist nicht mehr auf dem Gerät.", bundle: .bobcine, locale: .bobcine)
                return
            }
            let ab = eintrag.stand > 0 ? eintrag.stand : eintrag.item.resumeSeconds
            coordinator = Abspielfolge(
                client: session.client, item: eintrag.item,
                offline: .init(datei: datei, ab: ab, dauer: eintrag.dauer, melder: downloads.offlineMelder),
                prefs: prefs, vonVorn: vonVorn)
            folge = coordinator
            await coordinator.beginne()
            return
        }
        #endif
        if let liste {
            coordinator = Abspielfolge(client: session.client, liste: liste, ab: ab, prefs: prefs)
        } else {
            coordinator = Abspielfolge(client: session.client, item: item,
                                       weiter: AmStueck.weiterAn(prefs), prefs: prefs,
                                       vonVorn: vonVorn, datei: datei)
        }
        folge = coordinator
        await coordinator.beginne()
    }

    /// Den Stand sichern, wenn die App in den Hintergrund geht. Auf dem
    /// iPhone mit einer Hintergrund-Aufgabe: ohne sie friert iOS die App
    /// womöglich ein, bevor die Anfrage beim Server ist.
    private func standImHintergrundSichern() {
        guard let playback else { return }
        #if os(iOS)
        let aufgabe = UIApplication.shared.beginBackgroundTask(withName: "Bobcine: Stand sichern")
        Task {
            await playback.standSichern()
            if aufgabe != .invalid { UIApplication.shared.endBackgroundTask(aufgabe) }
        }
        #else
        Task { await playback.standSichern() }
        #endif
    }

    /// Eine Verwaltungs-Aktion aus dem Feld: über die Sperre der Sitzung,
    /// mit Rückmeldung oben im Bild.
    func verwaltet(_ arbeit: @escaping () async throws -> String) async {
        do {
            let meldung = try await session.verwaltet { try await arbeit() }
            await melde(meldung)
        } catch {
            await melde(Session.text(error))
        }
    }

    func melde(_ text: String) async {
        withAnimation { hinweis = text }
        try? await Task.sleep(for: .seconds(3))
        if hinweis == text { withAnimation { hinweis = nil } }
    }

    func close() {
        guard !geschlossen else { return }
        geschlossen = true
        #if canImport(GoogleCast) && os(iOS)
        // Läuft der Titel auf dem Chromecast weiter, soll das Schliessen hier
        // nicht die alte Stelle des angehaltenen Bildes als Stand melden.
        if let playback, let laufend = Chromecast.shared.laufend,
           laufend.itemId == playback.item?.id, laufend.fileId == playback.file?.id {
            playback.seek(to: Chromecast.shared.stelle)
        }
        #endif
        Task {
            // Ohne Server nicht auf ihn warten: Der Player soll zugehen.
            await warteHoechstens(.seconds(2)) {
                await folge?.stop()
                // Sprachen und Markierungen können sich geändert haben.
                await session.refreshMe()
            }
            dismiss()
        }
    }
}

#if canImport(GoogleCast) && os(iOS)
// MARK: - Chromecast

extension PlayerView {
    /// Das Cast-Symbol in der Reihe rechts unten: der Knopf des SDK, wenn
    /// der Chromecast den Server erreicht — sonst ausgegraut, und ein Tipp
    /// sagt, warum nicht. Offline gibt es nichts zu schicken.
    @ViewBuilder
    func castSymbol(_ playback: Playback) -> some View {
        if Chromecast.shared.aktiv, !playback.spieltOffline, let castBasis {
            switch castBasis {
            case .im:
                CastKnopf()
                    .frame(width: 24, height: 24)
                    .frame(width: 40, height: 40)
                    .background(Circle().fill(Chromecast.shared.verbunden ? Theme.accent.opacity(0.75) : .black.opacity(0.45)))
                    .accessibilityLabel("Auf Chromecast abspielen")
            case .nicht(let grund):
                symbol("tv", hilfe: String(localized: "Chromecast hier nicht verfügbar", bundle: .bobcine, locale: .bobcine), aktiv: false) {
                    Task { await melde(grund) }
                }
                .opacity(0.6)
            }
        }
    }

    fileprivate func castBasisErmitteln() async {
        guard Chromecast.shared.aktiv, offlineDatei == nil, let eintrag = session.aktiverServer else {
            castBasis = nil
            return
        }
        // Die Adresse, über die gerade gesprochen wird — zu Hause oder von
        // aussen; der Fingerabdruck gilt nur für die zu Hause.
        let adresse = await session.client.baseURL
        let unterwegs = (eintrag.vonUnterwegs && !session.ueberAussen) || Vertrauen.festgenagelt(adresse)
        castBasis = await Task.detached {
            CastAdresse.fuer(server: adresse, vonUnterwegs: unterwegs, aufloesen: CastNetz.ipv4)
        }.value
    }

    /// Den laufenden Titel auf den verbundenen Chromecast schicken und hier anhalten.
    func aufChromecast(_ playback: Playback) async {
        guard case .im(let basis)? = castBasis, playback.laeuft, !playback.spieltOffline else { return }
        let server = await session.client.baseURL
        if let fehler = await Chromecast.shared.abspielen(playback, client: session.client, server: server, basis: basis) {
            await melde(fehler)
        } else {
            playback.player?.pause()
        }
    }

    /// „Hier weiterschauen": Cast beenden, hier an derselben Stelle weiter.
    fileprivate func hierWeiterschauen(_ playback: Playback) {
        let sek = Chromecast.shared.beenden()
        playback.seek(to: sek)
        playback.player?.play()
    }

    /// „Beenden": Cast beenden; hier steht das Bild angehalten an der Stelle.
    fileprivate func castBeenden(_ playback: Playback) {
        let sek = Chromecast.shared.beenden()
        playback.seek(to: sek)
    }
}
#endif

extension PlayerView {
    /// Aus einem Auftrag — so starten Vollbild (iPhone, iPad) und Fenster
    /// (Mac) denselben Player.
    init(auftrag: PlayerAuftrag) {
        self.init(item: auftrag.item, liste: auftrag.liste, ab: auftrag.ab,
                  vonVorn: auftrag.vonVorn, datei: auftrag.datei, offlineDatei: auftrag.offlineDatei)
    }
}

// MARK: - Untertitel im Bild

/// Der Untertitel-Text unten im Bild: weiss mit dunklem Rand, wie ihn
/// jeder Fernseher zeigt, damit er auf hellen Szenen lesbar bleibt.
/// Grösse und Hintergrund kommen aus den Prefs (`UntertitelStil`) —
/// dieselbe Einstellung wie im Browser.
struct UntertitelText: View {
    let text: String
    var stil = UntertitelStil()

    var body: some View {
        Text(text)
            .font(.system(size: schrift * stil.groesse.faktor, weight: .medium))
            .multilineTextAlignment(.center)
            .foregroundStyle(.white)
            .shadow(color: .black, radius: 1.5, x: 0, y: 0)
            .shadow(color: .black.opacity(0.9), radius: stil.hintergrund ? 4 : 6, x: 0, y: 1)
            .padding(.horizontal, 12).padding(.vertical, 6)
            .background(RoundedRectangle(cornerRadius: 6, style: .continuous)
                .fill(.black.opacity(stil.hintergrund ? 0.55 : 0)))
            .frame(maxWidth: 820)
            .accessibilityLabel("Untertitel: \(text)")
    }

    private var schrift: CGFloat {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .phone ? 17 : 24
        #else
        22
        #endif
    }
}

// MARK: - Das Feld für Ton, Untertitel und Vorspann

/// Das dunkle Feld am rechten Rand, wie es der Player des Apple TV zeigt:
/// eine Überschrift in Grossbuchstaben, darunter die Einträge, der Haken
/// rechts am gewählten, und der gewählte Eintrag als heller Balken mit
/// dunkler Schrift.
struct SpurenFeld: View {
    enum Art: Equatable { case ton, untertitel, vorspann, folgen, qualitaet, tempo }

    let art: Art
    let playback: Playback
    let istAdmin: Bool
    let schliessen: () -> Void
    /// Eine Verwaltungs-Aktion ausführen; sie gibt die Meldung zurück,
    /// die danach kurz im Bild steht.
    let verwaltet: (@escaping () async throws -> String) async -> Void
    /// „Untertitel suchen …" unter den Untertiteln — nil: gibt es nicht.
    var untertitelSuchen: (() -> Void)? = nil
    /// Das Tempo und was eine Wahl tut — nur im Feld „Tempo".
    var tempo: Float = 1
    var tempoWaehlen: ((Float) -> Void)? = nil

    var body: some View {
        // Passt das Feld nicht in die Höhe (iPhone quer), lässt es sich
        // rollen.
        ViewThatFits(in: .vertical) {
            inhalt
            ScrollView { inhalt }
        }
        .frame(width: 300)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(Color(white: 0.11).opacity(0.92))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .strokeBorder(Color.white.opacity(0.08))
        )
        .shadow(color: .black.opacity(0.4), radius: 20, x: 0, y: 8)
    }

    private var inhalt: some View {
        VStack(alignment: .leading, spacing: 0) {
            switch art {
            case .ton:
                ueberschrift(String(localized: "Tonspur", bundle: .bobcine, locale: .bobcine))
                ForEach(playback.tonspuren) { spur in
                    zeile(spur.name, gewaehlt: playback.tonspurAktiv == spur.index) {
                        schliessen()
                        Task { await playback.waehleTon(spur.index) }
                    }
                }
            case .untertitel:
                ueberschrift(String(localized: "Untertitel", bundle: .bobcine, locale: .bobcine))
                zeile(String(localized: "Aus", bundle: .bobcine, locale: .bobcine), gewaehlt: playback.untertitelSpur == nil) {
                    playback.waehleUntertitel(nil)
                    schliessen()
                }
                ForEach(playback.textspuren) { spur in
                    zeile(spur.name, gewaehlt: playback.untertitelSpur == spur.index) {
                        playback.waehleUntertitel(spur.index)
                        schliessen()
                    }
                }
                if let untertitelSuchen {
                    zeile(String(localized: "Untertitel suchen …", bundle: .bobcine, locale: .bobcine), gewaehlt: false) {
                        schliessen()
                        untertitelSuchen()
                    }
                }
            case .vorspann:
                vorspann
            case .qualitaet:
                qualitaet
            case .tempo:
                ueberschrift(String(localized: "Tempo", bundle: .bobcine, locale: .bobcine))
                ForEach(Wiedergabetempo.stufen, id: \.self) { stufe in
                    zeile(Wiedergabetempo.name(stufe), gewaehlt: tempo == stufe) {
                        tempoWaehlen?(stufe)
                        schliessen()
                    }
                }
            case .folgen:
                // Steht in einem eigenen Feld (`FolgenFeld`).
                EmptyView()
            }
        }
        .padding(.vertical, 10)
    }

    /// „Qualität" wie im Browser (qualitaetPanel): oben die Fassungen des
    /// Titels, darunter die Stufen fürs Umwandeln, für die Verwaltung
    /// „Diese Fassung als Standard nehmen".
    @ViewBuilder
    private var qualitaet: some View {
        let fassungen = playback.fassungen
        let standard = playback.standardId
        if fassungen.count > 1 {
            let namen = Fassungen.namen(fassungen)
            ueberschrift(String(localized: "Fassung", bundle: .bobcine, locale: .bobcine))
            ForEach(Array(fassungen.enumerated()), id: \.element.id) { i, f in
                zeile(f.id == standard ? namen[i] + " · " + String(localized: "Standard", bundle: .bobcine, locale: .bobcine) : namen[i],
                      gewaehlt: playback.fassungId == f.id) {
                    schliessen()
                    Task { await playback.waehleFassung(f.id) }
                }
            }
        }
        let quelle = playback.file?.height
        let jetzt = playback.stufeWirksam
        ueberschrift(String(localized: "Qualität", bundle: .bobcine, locale: .bobcine))
        zeile(Qualitaet.name(Qualitaet.original) + (Fassungen.aufloesung(quelle).map { " · " + $0 } ?? ""),
              gewaehlt: jetzt == Qualitaet.original) {
            schliessen()
            Task { await playback.waehleQualitaet(Qualitaet.original) }
        }
        ForEach(Qualitaet.stufen(fuer: quelle)) { st in
            zeile(Qualitaet.name(st.id), gewaehlt: jetzt == st.id) {
                schliessen()
                Task { await playback.waehleQualitaet(st.id) }
            }
        }
        zeile(Qualitaet.name(Qualitaet.auto), gewaehlt: jetzt == Qualitaet.auto) {
            schliessen()
            Task { await playback.waehleQualitaet(Qualitaet.auto) }
        }
        if istAdmin, fassungen.count > 1 {
            ueberschrift(String(localized: "Für alle", bundle: .bobcine, locale: .bobcine))
            if playback.fassungId == standard {
                hinweis(String(localized: "Diese Fassung ist der Standard.", bundle: .bobcine, locale: .bobcine))
            } else {
                zeile(String(localized: "Diese Fassung als Standard nehmen", bundle: .bobcine, locale: .bobcine), gewaehlt: false) {
                    schliessen()
                    Task {
                        await verwaltet {
                            try await playback.fassungAlsStandard()
                            return String(localized: "Gilt jetzt für alle", bundle: .bobcine, locale: .bobcine)
                        }
                    }
                }
            }
        }
    }

    /// Der Vorspann einer Serie, für alle: zwei Schritte — Beginn merken,
    /// Ende setzen —, und falls schon markiert, entfernen.
    @ViewBuilder
    private var vorspann: some View {
        ueberschrift(String(localized: "Vorspann (für alle)", bundle: .bobcine, locale: .bobcine))
        if let intro = playback.intro {
            hinweis(intro.vonSerie
                ? String(localized: "markiert: \(Playback.clock(intro.von))–\(Playback.clock(intro.bis))", bundle: .bobcine, locale: .bobcine)
                : String(localized: "aus den Kapiteln der Datei: \(Playback.clock(intro.von))–\(Playback.clock(intro.bis))", bundle: .bobcine, locale: .bobcine))
        }
        if let marke = playback.introMarke {
            hinweis(String(localized: "Beginn bei \(Playback.clock(marke)) gemerkt", bundle: .bobcine, locale: .bobcine))
            zeile(String(localized: "… und endet hier", bundle: .bobcine, locale: .bobcine), gewaehlt: false) {
                schliessen()
                Task {
                    await verwaltet {
                        try await playback.vorspannEndetHier()
                        return String(localized: "Vorspann für die Serie markiert.", bundle: .bobcine, locale: .bobcine)
                    }
                }
            }
            zeile(String(localized: "Abbrechen", bundle: .bobcine, locale: .bobcine), gewaehlt: false) {
                playback.vorspannMarkeVerwerfen()
                schliessen()
            }
        } else {
            zeile(String(localized: "Vorspann beginnt hier", bundle: .bobcine, locale: .bobcine), gewaehlt: false) {
                playback.vorspannBeginntHier()
                schliessen()
            }
        }
        if playback.intro?.vonSerie == true {
            zeile(String(localized: "Markierung entfernen", bundle: .bobcine, locale: .bobcine), gewaehlt: false) {
                schliessen()
                Task {
                    await verwaltet {
                        try await playback.vorspannEntfernen()
                        return String(localized: "Markierung entfernt.", bundle: .bobcine, locale: .bobcine)
                    }
                }
            }
        }
    }

    private func ueberschrift(_ text: String) -> some View {
        Text(text.uppercased())
            .font(.caption.weight(.semibold))
            .tracking(0.8)
            .foregroundStyle(Theme.label2)
            .padding(.horizontal, 22)
            .padding(.top, 8)
            .padding(.bottom, 10)
    }

    private func hinweis(_ text: String) -> some View {
        Text(text)
            .font(.footnote)
            .foregroundStyle(Theme.label2)
            .padding(.horizontal, 22)
            .padding(.bottom, 8)
    }

    /// Ein Eintrag: Name links, Haken rechts; gewählt als heller Balken.
    private func zeile(_ name: String, gewaehlt: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 12) {
                Text(name)
                    .font(.subheadline.weight(gewaehlt ? .semibold : .regular))
                    .lineLimit(1)
                Spacer(minLength: 8)
                if gewaehlt {
                    Image(systemName: "checkmark")
                        .font(.footnote.weight(.bold))
                }
            }
            .foregroundStyle(gewaehlt ? Color.black : Color.white)
            .padding(.horizontal, 16)
            .padding(.vertical, 11)
            .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(gewaehlt ? Color.white : Color.clear)
            )
            .padding(.horizontal, 8)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}

// MARK: - Das Feld für die Folgen

/// Die Folgen im Player, im Stil des Spurenfelds: oben die Staffeln, darunter
/// die Folgen mit Bild, Nummer, Haken und Balken. Die laufende ist hell
/// hinterlegt; ein Tipp auf eine andere startet sie sofort.
struct FolgenFeld: View {
    let wahl: Folgenwahl
    let laufend: String?
    let schliessen: () -> Void
    let waehle: (Item) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("FOLGEN")
                .font(.caption.weight(.semibold))
                .tracking(0.8)
                .foregroundStyle(Theme.label2)
                .padding(.horizontal, 22)
                .padding(.top, 8)
                .padding(.bottom, 10)

            if wahl.staffeln.count > 1 {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(wahl.staffeln) { st in
                            let an = wahl.staffel == st.id
                            Button {
                                Task { await wahl.waehleStaffel(st.id) }
                            } label: {
                                Text(Folgenwahl.name(st))
                                    .font(.footnote.weight(an ? .semibold : .regular))
                                    .foregroundStyle(an ? Color.black : Color.white)
                                    .padding(.horizontal, 12).padding(.vertical, 6)
                                    .background(Capsule().fill(an ? Color.white : Color.white.opacity(0.12)))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 16)
                }
                .padding(.bottom, 8)
            }

            if wahl.folgen.isEmpty {
                Group {
                    if wahl.laedt { ProgressView() } else {
                        Text("Keine Folgen").font(.footnote).foregroundStyle(Theme.label2)
                    }
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            } else {
                ScrollViewReader { leser in
                    ScrollView {
                        VStack(spacing: 2) {
                            ForEach(wahl.folgen) { f in
                                FolgenZeile(folge: f, aktuell: f.id == laufend) {
                                    if f.id != laufend {
                                        schliessen()
                                        waehle(f)
                                    }
                                }
                                .id(f.id)
                            }
                        }
                        .padding(.horizontal, 8)
                    }
                    .onAppear { if let laufend { leser.scrollTo(laufend, anchor: .center) } }
                    .onChange(of: wahl.folgen.count) { _, _ in
                        if let laufend { leser.scrollTo(laufend, anchor: .center) }
                    }
                }
            }
        }
        .padding(.vertical, 10)
        // Schmaler, wo der Platz fehlt (iPhone hochkant).
        .frame(maxWidth: 380)
        .frame(maxHeight: 560)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(Color(white: 0.11).opacity(0.92))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .strokeBorder(Color.white.opacity(0.08))
        )
        .shadow(color: .black.opacity(0.4), radius: 20, x: 0, y: 8)
    }
}

/// Eine Folge im Folgen-Feld.
struct FolgenZeile: View {
    @Environment(Session.self) private var session
    let folge: Item
    let aktuell: Bool
    let action: () -> Void
    @State private var bild: URL?

    var body: some View {
        Button(action: action) {
            HStack(spacing: 12) {
                Artwork(url: bild, title: folge.title, corner: 6)
                    .frame(width: 104, height: 58)
                    .overlay(alignment: .bottom) {
                        if folge.percent > 1 && !folge.isSeen { ProgressStripe(percent: folge.percent) }
                    }
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(folge.folgenNummer).monospacedDigit().opacity(0.6)
                        Text(folge.title).lineLimit(1)
                        if folge.isSeen {
                            Image(systemName: "checkmark").font(.caption2.weight(.bold))
                        }
                    }
                    .font(.subheadline.weight(aktuell ? .semibold : .regular))
                    Text(aktuell ? String(localized: "läuft", bundle: .bobcine, locale: .bobcine) : (folge.runtimeMs.map { Item.duration(ms: $0) } ?? ""))
                        .font(.caption)
                        .opacity(0.6)
                }
                Spacer(minLength: 0)
            }
            .foregroundStyle(aktuell ? Color.black : Color.white)
            .padding(8)
            .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(aktuell ? Color.white : Color.clear)
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(folge.folgeBarrierefrei
                            + (folge.isSeen ? ", " + String(localized: "gesehen", bundle: .bobcine, locale: .bobcine) : "")
                            + (aktuell ? ", " + String(localized: "läuft", bundle: .bobcine, locale: .bobcine) : ""))
        .task(id: folge.id) {
            bild = await session.client.artworkURL(for: folge, wide: true, breite: Bildbreite.stufe(400))
        }
    }
}

// MARK: - Als Nächstes

/// „Als Nächstes" — klein rechts unten, solange der Abspann läuft, und
/// gross mitten auf dem Schwarz, wenn der Titel schon zu Ende ist.
struct UpNextCard: View {
    @Environment(Session.self) private var session
    let folge: Abspielfolge
    let kompakt: Bool
    @State private var bild: URL?

    var body: some View {
        HStack(alignment: .center, spacing: 14) {
            if let naechster = folge.naechster {
                Artwork(url: bild, title: naechster.title, corner: 10)
                    .frame(width: kompakt ? 128 : 200, height: kompakt ? 72 : 112)
            }
            VStack(alignment: .leading, spacing: 6) {
                Text("Als Nächstes · in \(folge.sekunden) s")
                    .monospacedDigit()
                    .font(.caption.weight(.medium))
                    .foregroundStyle(Theme.label2)
                Text(folge.naechsterTitel)
                    .font(kompakt ? .subheadline.weight(.semibold) : .title3.weight(.semibold))
                    .lineLimit(2)
                HStack(spacing: 8) {
                    Button {
                        Task { await folge.jetzt() }
                    } label: {
                        Label("Jetzt", systemImage: "play.fill")
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(.black)
                            .padding(.horizontal, 14).padding(.vertical, 8)
                            .background(Capsule().fill(.white))
                    }
                    .buttonStyle(.plain)
                    Button {
                        folge.abbrechen()
                    } label: {
                        Text("Abbrechen")
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(.white)
                            .padding(.horizontal, 14).padding(.vertical, 8)
                            .background(Capsule().fill(Color.white.opacity(0.14)))
                    }
                    .buttonStyle(.plain)
                }
                .padding(.top, 2)
            }
        }
        .padding(kompakt ? 14 : 22)
        .frame(maxWidth: kompakt ? 420 : 560, alignment: .leading)
        .background(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .fill(Color(white: 0.11).opacity(0.92))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .strokeBorder(Color.white.opacity(0.08))
        )
        .task(id: folge.naechster?.id) {
            guard let naechster = folge.naechster else { bild = nil; return }
            // Ein Standbild aus der Folge selbst, nicht das Poster der Serie.
            bild = await session.client.artworkURL(itemId: naechster.id, kind: "frame", breite: Bildbreite.stufe(600))
        }
    }
}

// MARK: - Tempo

/// Die Stufen fürs Wiedergabetempo, wie im Browser (TEMPI in app.js).
enum Wiedergabetempo {
    static let stufen: [Float] = [0.5, 0.75, 1, 1.25, 1.5, 2]

    /// „1,5×" bzw. „1.5×" — mit dem Dezimalzeichen der Sprache.
    static func zahl(_ tempo: Float) -> String {
        let format = FloatingPointFormatStyle<Float>.number
            .precision(.fractionLength(0...2))
            .locale(.bobcine)
        return tempo.formatted(format) + "×"
    }

    /// „Normal" für 1, sonst die Zahl.
    static func name(_ tempo: Float) -> String {
        if tempo == 1 { return String(localized: "Normal", bundle: .bobcine, locale: .bobcine) }
        return zahl(tempo)
    }
}
