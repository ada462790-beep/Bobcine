// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

extension View {
    /// Überschrift eines Abschnitts in einer Liste. Das Apple TV zeichnet sie
    /// von sich aus dunkelgrau auf Schwarz (unter 3:1) — dort heller. Auf
    /// iPhone, iPad und Mac ändert das nichts.
    @ViewBuilder func abschnittKopf() -> some View {
        #if os(tvOS)
        // Mit etwas Luft: Die Zeile im Fokus ist grösser als ihr Platz und
        // stiess an die Unterlängen des Titels darüber.
        textCase(nil).foregroundStyle(Theme.label2).padding(.bottom, 10)
        #else
        self
        #endif
    }

    /// Erklärung unter einem Abschnitt. Das Apple TV zeichnet sie weiss und
    /// so gross wie die Zeilen darüber — dort leiser und kleiner.
    @ViewBuilder func abschnittFuss() -> some View {
        #if os(tvOS)
        font(.caption).foregroundStyle(Theme.label2)
        #else
        self
        #endif
    }
}

extension View {
    /// Der Titel einer Seite mit Zeilen. Am Apple TV steht er selbst über
    /// der Liste: Den der Navigationsleiste zeichnet tvOS dunkelgrau auf
    /// Schwarz, kaum zu lesen. Überall sonst der übliche Titel.
    @ViewBuilder func seitenTitel(_ titel: String) -> some View {
        #if os(tvOS)
        VStack(alignment: .leading, spacing: 24) {
            Text(verbatim: titel).font(.system(size: 54, weight: .bold)).lineLimit(1)
                // So weit eingerückt wie die Schrift der Zeilen darunter.
                .padding(.leading, 20)
            self
        }
        .padding(.top, 40)
        #else
        navigationTitle(titel)
        #endif
    }
}

/// Das Aussehen. Dieselben Werte wie in der Web-App, damit sich Bobcine auf
/// jedem Gerät gleich anfühlt.
///
/// Auf Apple-Geräten kommt die Schrift vom System: San Francisco ist genau
/// die Schrift, der die Web-Fassung nacheifert. Nichts wird nachgeladen.
public enum Theme {

    // MARK: - Farben
    //
    // Dunkel ist die Voreinstellung — so sieht ein Kino aus. Wer in den
    // Einstellungen „Hell" oder „Wie das Gerät" wählt, bekommt dieselben
    // Flächen in Hell, wie im Browser (ds-shared.css, `.bobcine.light`). Auf dem
    // Fernseher bleibt es dunkel; dort ist alles über Bildern.

    public static let background = dynamisch(hell: (0.949, 0.949, 0.969, 1), dunkel: (0.020, 0.020, 0.027, 1))
    public static let surface    = dynamisch(hell: (0, 0, 0, 0.04), dunkel: (1, 1, 1, 0.06))
    public static let fill       = dynamisch(hell: (0.47, 0.47, 0.50, 0.10), dunkel: (1, 1, 1, 0.09))
    /// Eine Karte mit Zeilen (unter „Ich“): in „Hell“ weiss wie die Listen
    /// des Systems auf den Seiten daneben, nicht grau auf grau.
    public static let karte      = dynamisch(hell: (1, 1, 1, 1), dunkel: (1, 1, 1, 0.09))
    public static let hairline   = dynamisch(hell: (0.235, 0.235, 0.263, 0.16), dunkel: (1, 1, 1, 0.08))

    public static let label      = dynamisch(hell: (0, 0, 0, 0.88), dunkel: (1, 1, 1, 1))
    // Nebentexte wie im Browser (--label-2, --label-3) und auf Android:
    // auch die blasseste Stufe erreicht 4,5:1 auf dem Grund (WCAG AA).
    // Vorher lag sie dunkel bei 38 % Weiss, etwa 3,4:1 — Hinweise, Jahr und
    // Länge unter den Postern waren schlecht lesbar.
    public static let label2     = dynamisch(hell: (0.235, 0.235, 0.263, 0.84), dunkel: (0.922, 0.922, 0.961, 0.68))
    public static let label3     = dynamisch(hell: (0.235, 0.235, 0.263, 0.76), dunkel: (0.922, 0.922, 0.961, 0.56))

    /// Der Grund hinter einem fehlenden Bild — oben heller, unten dunkler.
    public static let platzhalterOben  = dynamisch(hell: (0.86, 0.86, 0.88, 1), dunkel: (0.11, 0.11, 0.11, 1))
    public static let platzhalterUnten = dynamisch(hell: (0.78, 0.78, 0.81, 1), dunkel: (0.05, 0.05, 0.05, 1))

    /// Eine Farbe, die sich nach Hell und Dunkel richtet. Je ein Tupel aus
    /// Rot, Grün, Blau und Deckkraft zwischen 0 und 1.
    public static func dynamisch(hell: (Double, Double, Double, Double),
                                 dunkel: (Double, Double, Double, Double)) -> Color {
        #if os(macOS)
        return Color(nsColor: NSColor(name: nil) { erscheinung in
            let istDunkel = erscheinung.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
            let w = istDunkel ? dunkel : hell
            return NSColor(srgbRed: w.0, green: w.1, blue: w.2, alpha: w.3)
        })
        #else
        return Color(uiColor: UIColor { merkmale in
            let w = merkmale.userInterfaceStyle == .light ? hell : dunkel
            return UIColor(red: w.0, green: w.1, blue: w.2, alpha: w.3)
        })
        #endif
    }

    /// Der Akzent färbt genau eine Hauptaktion pro Ansicht — mehr davon,
    /// und nichts sticht mehr hervor.
    public static let accent     = Color(red: 0.039, green: 0.518, blue: 1.0)
    public static let good       = Color(red: 0.188, green: 0.820, blue: 0.345)
    public static let warn       = Color(red: 1.0,   green: 0.624, blue: 0.039)
    public static let bad        = Color(red: 1.0,   green: 0.412, blue: 0.380)
    public static let star       = Color(red: 1.0,   green: 0.839, blue: 0.039)
    /// Das gefüllte Herz der Favoriten — dasselbe Rosa wie im Browser.
    public static let herz       = Color(red: 1.0,   green: 0.216, blue: 0.373)

    // MARK: - Masse

    /// Ein Poster im Raster. Auf einem schmalen iPhone (375 Punkte und
    /// weniger) so viel kleiner, dass zwei nebeneinander passen — mit 164
    /// stand dort nur eine Karte je Zeile.
    public static let posterWidth: CGFloat = {
        #if os(iOS)
        return MainActor.assumeIsolated {
            let schmal = min(UIScreen.main.bounds.width, UIScreen.main.bounds.height)
            // Zwei Karten, dazwischen 18, links und rechts 20.
            return min(164, ((schmal - 58) / 2).rounded(.down))
        }
        #else
        return 164
        #endif
    }()
    /// Der Rand zwischen Bildschirm und Inhalt — so viel, wie das System
    /// selbst lässt (grosse Titel, Suchfeld, Listen): 16 am iPhone, 20 an
    /// den breiten iPhones, am iPad und am Mac. Mit festen 20 stand der
    /// Inhalt am iPhone vier Punkte neben dem Seitentitel.
    public static let seitenRand: CGFloat = {
        #if os(iOS)
        return MainActor.assumeIsolated {
            guard UIDevice.current.userInterfaceIdiom == .phone else { return 20 }
            return min(UIScreen.main.bounds.width, UIScreen.main.bounds.height) >= 414 ? 20 : 16
        }
        #else
        return 20
        #endif
    }()
    public static let posterRatio: CGFloat = 2.0 / 3.0
    public static let wideWidth: CGFloat = 300
    public static let corner: CGFloat = 12
    /// Der Abstand der Karten einer Reihe. Am Handy enger — dort zählt jeder
    /// Punkt.
    public static let railSpacing: CGFloat = {
        #if os(iOS)
        return 12
        #else
        return 18
        #endif
    }()

    /// Wie breit ein Poster in einer Reihe ist — am iPhone einen Tick
    /// schmaler als im Raster (`posterWidth`): Dort passen so gut zweieinhalb
    /// Karten nebeneinander, und man sieht, dass es weitergeht.
    @MainActor public static var railWidth: CGFloat {
        #if os(iOS)
        return UIDevice.current.userInterfaceIdiom == .phone ? 136 : 150
        #else
        return posterWidth
        #endif
    }

    // MARK: - Profilbilder

    /// Die Farben der Profilkreise — dieselbe Reihe wie im Entwurf.
    public static func avatarColors(_ key: String) -> [Color] {
        switch key {
        case "av-b": [Color(red: 0.90, green: 0.49, blue: 0.33), Color(red: 0.78, green: 0.35, blue: 0.29)]
        case "av-c": [Color(red: 0.66, green: 0.52, blue: 0.91), Color(red: 0.51, green: 0.38, blue: 0.82)]
        case "av-d": [Color(red: 0.62, green: 0.83, blue: 0.85), Color(red: 0.25, green: 0.56, blue: 0.60)]
        case "av-k": [Color(red: 0.49, green: 0.78, blue: 0.53), Color(red: 0.33, green: 0.65, blue: 0.42)]
        default:     [Color(red: 0.42, green: 0.62, blue: 0.93), Color(red: 0.26, green: 0.47, blue: 0.86)]
        }
    }
}

// MARK: - Bausteine

/// Ein Kreis mit dem Anfangsbuchstaben — oder eine der eingebauten
/// Figuren, oder ein eigenes Bild (`bild`), wenn es eins gibt. Lädt das
/// Bild nicht, bleibt der Buchstabe stehen.
///
/// `colorKey` ist der Wert am Konto: „av-b", „fig-fuchs" oder „bild".
/// Wer ein eigenes Bild zeigen will, nimmt `ProfilAvatar` — der holt
/// die Adresse selbst.
public struct Avatar: View {
    let initial: String
    let colorKey: String
    var size: CGFloat = 40
    var bild: URL? = nil

    public init(initial: String, colorKey: String, size: CGFloat = 40, bild: URL? = nil) {
        self.initial = initial
        self.colorKey = colorKey
        self.size = size
        self.bild = bild
    }

    public var body: some View {
        ZStack {
            switch Profilbild(colorKey) {
            case .figur(let name):
                if let figur = Figuren.figur(name) {
                    FigurBild(figur: figur, size: size)
                } else {
                    buchstabe(Theme.avatarColors("av-a"))
                }
            case .bild:
                buchstabe([Color(white: 0.22), Color(white: 0.16)])
                if let bild {
                    MedienBild(url: bild)
                }
            case .farbe(let key):
                buchstabe(Theme.avatarColors(key))
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
    }

    private func buchstabe(_ farben: [Color]) -> some View {
        Circle()
            .fill(LinearGradient(colors: farben, startPoint: .topLeading, endPoint: .bottomTrailing))
            .overlay(
                Text(initial)
                    .font(.system(size: size * 0.42, weight: .medium))
                    .foregroundStyle(.white)
            )
    }
}

/// Ein Bild vom Server — Poster, Standbild, Profilbild, Gesicht aus der
/// Besetzung. Wie `AsyncImage`, nur mit einem zweiten Versuch: Schlägt das
/// Laden fehl, weil der Medienschlüssel in der Adresse nicht mehr gilt
/// (etwa nach einem Neustart des Servers), holt der Client einmal einen
/// neuen, und das Bild lädt mit ihm. Ein Bild, das es nicht gibt, bleibt
/// weg — dafür wird kein Schlüssel geholt (`APIClient.nachFehlschlag`).
///
/// Ohne Sitzung in der Umgebung (Vorschauen) bleibt es beim ersten Versuch.
public struct MedienBild: View {
    @Environment(Session.self) private var session: Session?
    let url: URL
    @State private var adresse: URL?
    @State private var versucht = false

    public init(url: URL) { self.url = url }

    public var body: some View {
        ServerBild(url: adresse ?? url) { phase in
            switch phase {
            case .success(let image):
                image.resizable().scaledToFill()
            case .failure:
                // Unsichtbar und ohne Platz — nur, damit der zweite Versuch
                // einen Ort hat, an dem er beginnt.
                Color.clear.frame(width: 0, height: 0)
                    .task { await nochEinmal() }
            default:
                EmptyView()
            }
        }
        // Der Server war weg und ist zurück: von vorn. Was noch an der alten
        // Verbindung hing, gibt damit auch die Leitung frei.
        .id(session?.wiederDa ?? 0)
        .onChange(of: session?.wiederDa) {
            adresse = nil
            versucht = false
        }
        .onChange(of: url) {
            adresse = nil
            versucht = false
        }
    }

    @MainActor
    private func nochEinmal() async {
        guard !versucht, let session else { return }
        versucht = true
        if let neu = await session.client.nachFehlschlag(adresse ?? url) {
            adresse = neu
        }
    }
}

/// Wie `AsyncImage`, aber auch für einen Server, der von unterwegs mit
/// festgenageltem Zertifikat erreicht wird: `AsyncImage` lädt über
/// `URLSession.shared`, und die lehnt dessen selbst ausgestelltes
/// Zertifikat ab — die Poster blieben leer. Für eine solche Gegenstelle
/// lädt das Bild über `Leitung.daten`, die genau dieses Zertifikat
/// zulässt; sonst bleibt es bei `AsyncImage`.
struct ServerBild<Inhalt: View>: View {
    let url: URL
    @ViewBuilder let inhalt: (AsyncImagePhase) -> Inhalt

    var body: some View {
        if Vertrauen.festgenagelt(url) {
            GepinntesBild(url: url, inhalt: inhalt)
        } else {
            AsyncImage(url: url, content: inhalt)
        }
    }
}

private struct GepinntesBild<Inhalt: View>: View {
    let url: URL
    let inhalt: (AsyncImagePhase) -> Inhalt
    @State private var phase: AsyncImagePhase = .empty

    var body: some View {
        ZStack {
            // `.task` braucht eine Ansicht, die da ist: Solange noch nichts
            // geladen ist, liefert `inhalt` oft eine leere, und dort begänne
            // sie nie.
            Color.clear.frame(width: 0, height: 0)
                .task(id: url) { await laden() }
            inhalt(phase)
        }
    }

    @MainActor
    private func laden() async {
        phase = .empty
        do {
            let (daten, antwort) = try await Leitung.daten(von: url)
            if let http = antwort as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
                throw URLError(.badServerResponse)
            }
            #if canImport(UIKit)
            guard let bild = UIImage(data: daten) else { throw URLError(.cannotDecodeContentData) }
            phase = .success(Image(uiImage: bild))
            #else
            guard let bild = NSImage(data: daten) else { throw URLError(.cannotDecodeContentData) }
            phase = .success(Image(nsImage: bild))
            #endif
        } catch {
            // Weggescrollt: kein Fehler, nur nicht mehr gebraucht.
            if !Task.isCancelled { phase = .failure(error) }
        }
    }
}

/// Das Bild eines Titels. Gibt es keins, steht der Titel selbst da — das
/// ist ehrlicher als ein graues Rechteck und hilft beim Wiederfinden.
public struct Artwork: View {
    let url: URL?
    let title: String
    var corner: CGFloat = Theme.corner
    /// Statt des Titels, wo der schon daneben steht: ein blasses Zeichen,
    /// damit ein Titel ohne Bild nicht als leeres Feld dasteht.
    var symbol: String?
    /// Der Titel steht unten statt in der Mitte — wo dort der Kreis zum
    /// Abspielen sitzt („Br▶g Bad").
    var titelUnten = false

    public init(url: URL?, title: String, corner: CGFloat = Theme.corner, symbol: String? = nil,
                titelUnten: Bool = false) {
        self.titelUnten = titelUnten
        self.url = url
        self.title = title
        self.corner = corner
        self.symbol = symbol
    }

    public var body: some View {
        // Die Fläche bestimmt die Grösse, nicht das Bild: ein Standbild im
        // Breitformat (scaledToFill) machte den ZStack breiter als die
        // Karte, der Zuschnitt griff am falschen Rand, und das Bild lag
        // über den Nachbarkarten (im Raster „Filme" am iPad gesehen).
        Color.clear
            .overlay { placeholder }
            .overlay {
                if let url {
                    MedienBild(url: url)
                }
            }
            .clipShape(RoundedRectangle(cornerRadius: corner, style: .continuous))
    }

    private var placeholder: some View {
        LinearGradient(colors: [Theme.platzhalterOben, Theme.platzhalterUnten],
                       startPoint: .topLeading, endPoint: .bottomTrailing)
            .overlay(alignment: titelUnten ? .bottom : .center) {
                Text(title)
                    .font(titelUnten ? .caption.weight(.semibold) : .footnote.weight(.semibold))
                    .foregroundStyle(Theme.label3)
                    .multilineTextAlignment(.center)
                    .lineLimit(titelUnten ? 1 : 4)
                    .padding(8)
            }
            .overlay {
                if let symbol {
                    Image(systemName: symbol).font(.title3).foregroundStyle(Theme.label3)
                        .accessibilityHidden(true)
                }
            }
    }
}

/// Der Fortschrittsbalken unten auf einem Poster.
public struct ProgressStripe: View {
    let percent: Double
    public init(percent: Double) { self.percent = percent }

    public var body: some View {
        GeometryReader { geo in
            ZStack(alignment: .leading) {
                Rectangle().fill(Color.black.opacity(0.45))
                Rectangle().fill(Color.white)
                    .frame(width: geo.size.width * min(1, max(0, percent / 100)))
            }
        }
        .frame(height: 3)
    }
}

/// Der Haken auf einem gesehenen Titel.
public struct SeenBadge: View {
    public init() {}
    public var body: some View {
        Image(systemName: "checkmark")
            .font(.bobcine(.caption2, tv: 10, weight: .bold))
            .foregroundStyle(.black)
            .frame(width: 20, height: 20)
            .background(Circle().fill(.white))
            .padding(7)
    }
}

/// Die eine Hauptaktion einer Ansicht: hell auf Dunkel, dunkel auf Hell.
public struct PrimaryButtonStyle: ButtonStyle {
    public init() {}
    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.bobcine(.callout, tv: 16, weight: .semibold))
            .foregroundStyle(Theme.background)
            .padding(.horizontal, 22)
            .padding(.vertical, 12)
            .background(Capsule().fill(Theme.label))
            .opacity(configuration.isPressed ? 0.8 : 1)
    }
}

/// Alle übrigen Aktionen — zurückhaltend, damit die Hauptaktion steht.
public struct QuietButtonStyle: ButtonStyle {
    public init() {}
    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.bobcine(.subheadline, tv: 15, weight: .medium))
            .foregroundStyle(Theme.label)
            .padding(.horizontal, 18)
            .padding(.vertical, 11)
            .background(Capsule().fill(Theme.fill))
            .opacity(configuration.isPressed ? 0.7 : 1)
    }
}

/// Eine Liste mit Karten. Am Mac zeichnet `List` nackte Zeilen mit Strichen
/// über die ganze Breite, in 11 bis 13 Punkt — ein Formular im Stil der
/// Systemeinstellungen hat dieselben Karten wie das iPad. Die Schrift in den
/// Zeilen: `Font.zeile`.
struct KartenListe<Inhalt: View>: View {
    @ViewBuilder let inhalt: () -> Inhalt

    var body: some View {
        #if os(macOS)
        Form { inhalt() }
            .font(.zeile(.body))
            .labelStyle(ZeilenLabel())
            .seitenGrund()
        #else
        List { inhalt() }
        #endif
    }
}

#if os(macOS)
/// Symbol und Text in einer Zeile: das Symbol in einer Spalte fester Breite,
/// damit alle Texte an einer Kante beginnen, und in der Akzentfarbe wie am iPad.
private struct ZeilenLabel: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        HStack(spacing: 10) {
            configuration.icon.foregroundStyle(Theme.accent).frame(width: 24)
            configuration.title
        }
    }
}
#endif

private struct SeitenrandSchluessel: EnvironmentKey {
    static let defaultValue = EdgeInsets(top: 0, leading: Theme.seitenRand, bottom: 0, trailing: Theme.seitenRand)
}

extension EnvironmentValues {
    /// Wie weit Überschriften und die erste Karte einer Reihe vom Rand
    /// stehen. Die Startseite läuft bis an den Bildschirmrand: Im
    /// Querformat kommt am iPhone der Platz neben der Kamera dazu, am iPad
    /// links die Seitenleiste.
    var seitenrand: EdgeInsets {
        get { self[SeitenrandSchluessel.self] }
        set { self[SeitenrandSchluessel.self] = newValue }
    }

    /// Wie breit die flachen Karten der ersten Reihe sind — am iPhone quer,
    /// je nach Höhe des Bildschirms (Seitenmass.flachBreite).
    var flachBreite: CGFloat {
        get { self[FlachBreiteSchluessel.self] }
        set { self[FlachBreiteSchluessel.self] = newValue }
    }
}

private struct FlachBreiteSchluessel: EnvironmentKey {
    static let defaultValue: CGFloat = 176
}

extension View {
    /// Der grosse Seitentitel, egal woher man kommt: Von der Startseite aus
    /// (ohne grossen Titel) stand „Downloads" klein in der Leiste, aus „Ich"
    /// dagegen gross.
    @ViewBuilder
    func grosserTitel() -> some View {
        #if os(iOS)
        navigationBarTitleDisplayMode(.large)
        #else
        self
        #endif
    }

    /// Listen und Formulare am Mac auf dem Grund der übrigen Seiten. Das
    /// System nahm sonst seinen eigenen: in „Hell" weiss statt hellgrau, in
    /// „Dunkel" ein helleres Grau — beim Öffnen einer Unterseite sprang der Ton.
    @ViewBuilder
    func seitenGrund() -> some View {
        #if os(macOS)
        // `.grouped`: Ein Formular ohne Stil stand am Mac mitten im Fenster,
        // links und rechts abgeschnitten (Verwaltungssperre). Listen betrifft
        // es nicht.
        formStyle(.grouped).scrollContentBackground(.hidden).background(Theme.background)
        #else
        self
        #endif
    }

    /// Eine längere Fusszeile einer Liste: Am Mac kürzt das System sie sonst
    /// auf eine Zeile („… der dein Gerät in der Han…").
    @ViewBuilder
    func fussnote() -> some View {
        #if os(macOS)
        lineLimit(nil).fixedSize(horizontal: false, vertical: true)
            .font(.zeile(.caption)).foregroundStyle(Theme.label2)
            // Vor macOS 26 stünde sie rechts.
            .frame(maxWidth: .infinity, alignment: .leading)
        #else
        self
        #endif
    }

    /// Seiten, die nach einem Namen heissen (Filmreihe, Sammlung, Person):
    /// Der Name steht immer klein in der Leiste — lange Namen passten gross
    /// nicht, und je nach Weg hierher stand er mal so, mal so.
    @ViewBuilder
    func kleinerTitel() -> some View {
        #if os(iOS)
        navigationBarTitleDisplayMode(.inline)
        #else
        self
        #endif
    }
}

extension View {
    /// Der dunkle Verlauf über einem Bild, damit Text darauf lesbar bleibt.
    public func scrim(_ strength: Double = 0.85) -> some View {
        overlay(
            LinearGradient(
                stops: [
                    .init(color: .black.opacity(strength), location: 0),
                    .init(color: .black.opacity(strength * 0.45), location: 0.35),
                    .init(color: .clear, location: 1),
                ],
                startPoint: .bottom, endPoint: .top)
        )
    }
}

/// Ein Schleier oben auf einem Bild, das bis unter die Statusleiste läuft:
/// dunkel, auf iPhone und iPad in „Hell" hell. Weisse Schrift wie im Browser
/// geht dort nicht: Die Farbe der Uhr folgt der Einstellung der App, nicht
/// dem Bild — schwarz auf einem dunklen Bild war sie nicht zu lesen.
private struct ObenSchleier: ViewModifier {
    @Environment(\.colorScheme) private var schema

    private var hell: Bool {
        #if os(iOS)
        return schema == .light
        #else
        return false
        #endif
    }

    /// Am iPad liegen Uhr und Leiste enger beisammen.
    private var hoehe: CGFloat {
        #if os(iOS)
        return hell && UIDevice.current.userInterfaceIdiom == .pad ? 120 : 170
        #else
        return 170
        #endif
    }

    func body(content: Content) -> some View {
        let farbe: Color = hell ? Theme.background : .black
        let kraft = hell ? 0.85 : 0.55
        content.overlay(alignment: .top) {
            // Vier Stufen, damit unten keine Kante zu sehen ist.
            LinearGradient(stops: [
                .init(color: farbe.opacity(kraft), location: 0),
                .init(color: farbe.opacity(kraft * 0.7), location: 0.4),
                .init(color: farbe.opacity(kraft * 0.2), location: 0.75),
                .init(color: farbe.opacity(0), location: 1),
            ], startPoint: .top, endPoint: .bottom)
                .frame(height: hoehe)
                .allowsHitTesting(false)
        }
    }
}

extension View {
    /// Unter der Navigationsleiste ein klarer Grund: In iOS 26 läuft der
    /// Inhalt sonst durchsichtig darunter, und der kleine Titel stand mitten
    /// auf einem Poster. Davor hat die Leiste ihn ohnehin.
    func leisteMitKante() -> some View { leistenKante(klar: false) }

    #if os(iOS)
    /// iOS 26 zeichnet unter der Leiste alles weich und blass — auch Titel und
    /// Knöpfe auf dem grossen Bild, am stärksten am iPhone quer.
    @ViewBuilder
    func ohneRandWeichzeichner(_ ohne: Bool) -> some View {
        #if compiler(>=6.2)
        if #available(iOS 26.0, *) {
            scrollEdgeEffectHidden(ohne, for: .top)
        } else {
            self
        }
        #else
        self
        #endif
    }
    #endif

    /// `klar`: über einem grossen Bild ohne Kante. Die harte Art legt auch dann
    /// einen Streifen in der Farbe der Seite darüber, wenn sie ausgeblendet ist.
    @ViewBuilder
    func leistenKante(klar: Bool) -> some View {
        #if compiler(>=6.2) && !os(tvOS)
        if #available(iOS 26.0, macOS 26.0, *) {
            scrollEdgeEffectStyle(klar ? .automatic : .hard, for: .top)
        } else {
            self
        }
        #else
        self
        #endif
    }

    func obenSchleier() -> some View { modifier(ObenSchleier()) }

    /// Unten läuft ein grosses Bild weich in den Grund der Seite aus, wie im
    /// Browser. In „Hell" endete es sonst mit einer harten schwarzen Kante.
    func untenAuslauf(_ hoehe: CGFloat = Auslauf.hoehe) -> some View { modifier(Auslauf(hoehe: hoehe)) }
}

/// Der helle Auslauf unter dem Kopfbild. In „Dunkel" ist der Schleier schon
/// so dunkel wie die Seite; dort braucht es ihn nicht.
struct Auslauf: ViewModifier {
    /// So viel Platz lassen Text und Knöpfe darunter frei.
    static let hoehe: CGFloat = 56
    @Environment(\.colorScheme) private var schema
    let hoehe: CGFloat

    /// Der Platz unter den Knöpfen: in „Hell" steht dort der Auslauf.
    static func platz(_ schema: ColorScheme, _ hoehe: CGFloat = Self.hoehe) -> CGFloat {
        schema == .light ? hoehe - 12 : 0
    }

    func body(content: Content) -> some View {
        content.overlay(alignment: .bottom) {
            if schema == .light {
                // Weich an beiden Enden, sonst sieht man den Beginn als Linie.
                LinearGradient(stops: [
                    .init(color: Theme.background.opacity(0), location: 0),
                    .init(color: Theme.background.opacity(0.1), location: 0.25),
                    .init(color: Theme.background.opacity(0.5), location: 0.55),
                    .init(color: Theme.background.opacity(0.9), location: 0.82),
                    .init(color: Theme.background, location: 1),
                ], startPoint: .top, endPoint: .bottom)
                    .frame(height: hoehe)
                    .allowsHitTesting(false)
            }
        }
    }
}

/// Die Leiste über einer Seite, die mit einem grossen Bild beginnt
/// (Startseite, Titelseite): durchsichtig, solange das Bild darunter liegt,
/// und mit einem Grund, sobald etwas anderes darunter rückt.
private struct LeisteUeberBild: ViewModifier {
    /// Das Bild (oder noch gar nichts) liegt unter der Leiste.
    let klar: Bool

    func body(content: Content) -> some View {
        #if os(macOS)
        // Ab macOS 26 deckte ein eigener Grund auch das obere Stück der
        // Seitenleiste zu. Dort übernimmt das System den Übergang.
        if #available(macOS 26.0, *) {
            content.leistenKante(klar: klar)
                .toolbarBackground(klar ? .hidden : .automatic, for: .windowToolbar)
        } else {
            content
                .toolbarBackground(Theme.background, for: .windowToolbar)
                .toolbarBackground(klar ? .hidden : .visible, for: .windowToolbar)
        }
        #elseif os(iOS)
        // In iOS 26 schien das Bild durch den Grund der Leiste, samt seinen
        // Knöpfen. Darum liegt der Grund dort deckend über dem Inhalt.
        if #available(iOS 26.0, *) {
            content
                .overlay(alignment: .top) {
                    Color.clear
                        .frame(maxWidth: .infinity)
                        .frame(height: 0)
                        .background(Theme.background, ignoresSafeAreaEdges: [.top, .horizontal])
                        .opacity(klar ? 0 : 1)
                        .allowsHitTesting(false)
                        .accessibilityHidden(true)
                }
                .ohneRandWeichzeichner(true)
                .toolbarBackground(.hidden, for: .navigationBar)
        } else {
            content
                .toolbarBackground(Theme.background.opacity(0.94), for: .navigationBar)
                .toolbarBackground(klar ? .hidden : .visible, for: .navigationBar)
        }
        #else
        content
        #endif
    }
}

extension View {
    func leisteUeberBild(klar: Bool) -> some View { modifier(LeisteUeberBild(klar: klar)) }
}

// MARK: - Schrift

extension Font {
    /// Schrift in Zeilen und Karten. Der Mac kennt keine einstellbare
    /// Schriftgrösse, und seine Textstile sind klein (Fliesstext 13, „caption"
    /// 10 Punkt) — neben Postern und Karten las sich das wie Kleingedrucktes.
    static func zeile(_ stil: Font.TextStyle, _ weight: Font.Weight = .regular) -> Font {
        #if os(macOS)
        let punkte: CGFloat
        switch stil {
        case .title3: punkte = 18
        case .body: punkte = 15
        case .callout: punkte = 15
        case .subheadline: punkte = 13
        default: punkte = 12
        }
        return .system(size: punkte, weight: weight)
        #else
        return .system(stil, weight: weight)
        #endif
    }

    /// Ein Textstil, der mit der eingestellten Schriftgrösse mitwächst —
    /// auf dem Fernseher dagegen eine feste Grösse. Dort gibt es keine
    /// dynamische Schrift, und die Textstile sind für drei Meter Abstand
    /// gedacht: ein „caption2" wäre dort doppelt so gross wie gemeint.
    static func bobcine(_ stil: Font.TextStyle, tv: CGFloat, weight: Font.Weight = .regular) -> Font {
        #if os(tvOS)
        return .system(size: tv, weight: weight)
        #else
        return .system(stil, weight: weight)
        #endif
    }
}
