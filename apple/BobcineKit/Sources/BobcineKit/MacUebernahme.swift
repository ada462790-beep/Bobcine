// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import Foundation

/// Mac: Einstellungen und Downloads aus der Zeit, als Bobcine Bobine hiess.
///
/// Die Mac-App hat mit dem neuen Namen eine neue Kennung (org.bobcine.app
/// statt org.bobine.app) und damit einen eigenen, leeren Container in der
/// App Sandbox. In den alten Container darf sie nicht von selbst schauen.
/// Darum zwei Wege:
///
/// 1. Lief die Bobine-App noch ohne Sandbox, lagen ihre Einstellungen in
///    ~/Library/Preferences/org.bobine.app.plist und die Downloads in
///    ~/Library/Application Support/Bobine. Beides zieht macOS beim ersten
///    Start selbst in den neuen Container (Signierung/container-migration.plist);
///    die Einstellungen liegen dann dort unter ihrem alten Namen.
///    `ausEigenemContainer` übernimmt sie Schlüssel für Schlüssel.
/// 2. Lief sie schon in der Sandbox, liegt alles in
///    ~/Library/Containers/org.bobine.app/Data. Den Ordner wählt man einmal
///    im Öffnen-Dialog aus (die Berechtigung dafür hat die App ohnehin,
///    files.user-selected.read-only); `ausOrdner` liest daraus und kopiert.
///
/// Die Schlüssel heissen in beiden Apps gleich („bobine.…", siehe
/// TokenStore), der Downloads-Ordner auch (Application Support/Bobine). Die
/// Anmeldung (Token im Schlüsselbund) kommt nicht mit: Den Eintrag der
/// alten App darf eine App mit anderer Kennung nicht lesen. Man meldet sich
/// einmal neu an; Serverliste, Einstellungen und Downloads bleiben.
public enum MacUebernahme {

    /// Die Kennung der App unter ihrem alten Namen.
    public static let alteKennung = "org.bobine.app"

    /// Gesetzt, sobald übernommen wurde oder jemand „Nicht jetzt" sagte —
    /// dann fragt die App nicht mehr von selbst.
    public static let erledigtSchluessel = "bobine.uebernahme.erledigt"

    /// Diese Schlüssel kommen nicht mit: Sie beschreiben die alte App selbst
    /// (der Sandbox-Hinweis soll für die neue noch einmal prüfen).
    static let auslassen: Set<String> = [SandboxUebernahme.schluessel, erledigtSchluessel]

    /// Lohnt es sich, nach den alten Daten zu fragen? Nur, solange die App
    /// noch keinen Server kennt und niemand abgewinkt hat.
    public static func lohntSich(defaults: UserDefaults = .standard) -> Bool {
        !defaults.bool(forKey: erledigtSchluessel) && keineServer(defaults)
    }

    /// Einstellungen übernehmen: alle „bobine.…"-Schlüssel und die Sprache
    /// (AppleLanguages). Nur, wenn diese App noch keinen Server kennt — eine
    /// schon benutzte Bobcine-App wird nicht überschrieben. Gibt die Zahl
    /// der übernommenen Schlüssel zurück.
    @discardableResult
    public static func einstellungen(_ alt: [String: Any], nach defaults: UserDefaults) -> Int {
        guard keineServer(defaults), alteServerliste(alt) else { return 0 }
        var n = 0
        for (schluessel, wert) in alt
        where (schluessel.hasPrefix("bobine.") || schluessel == "AppleLanguages")
            && !auslassen.contains(schluessel) {
            defaults.set(wert, forKey: schluessel)
            n += 1
        }
        if n > 0 { defaults.set(true, forKey: erledigtSchluessel) }
        return n
    }

    /// Weg 1: Einstellungen, die macOS aus ~/Library/Preferences in den
    /// eigenen Container umgezogen hat. Beim Start rufen, bevor jemand die
    /// Serverliste liest. Ohne Sandbox (ein Bau ohne Signatur) ist die Datei
    /// der alten App die echte im Benutzerordner — dann eben die.
    @discardableResult
    public static func ausEigenemContainer(defaults: UserDefaults = .standard) -> Int {
        guard let alt = defaults.persistentDomain(forName: alteKennung) else { return 0 }
        return einstellungen(alt, nach: defaults)
    }

    /// Der Ordner, den der Öffnen-Dialog vorschlägt: der Container der
    /// alten App im echten Benutzerordner (NSHomeDirectory zeigt in der
    /// Sandbox auf den eigenen Container).
    public static var alterContainer: URL {
        var home = NSHomeDirectory()
        #if os(macOS)
        if let pw = getpwuid(getuid()), let dir = pw.pointee.pw_dir {
            home = String(cString: dir)
        }
        #endif
        return URL(fileURLWithPath: home, isDirectory: true)
            .appendingPathComponent("Library/Containers", isDirectory: true)
            .appendingPathComponent(alteKennung, isDirectory: true)
            .appendingPathComponent("Data", isDirectory: true)
    }

    /// Was `ausOrdner` geschafft hat.
    public struct Ergebnis: Sendable, Equatable {
        public var einstellungen = 0
        public var downloads = 0
    }

    public enum Fehler: Error, Equatable {
        /// Im gewählten Ordner liegen keine Einstellungen der Bobine-App.
        case keineDaten
        /// Diese App kennt schon Server — dann wird nichts überschrieben.
        case schonEingerichtet
    }

    /// Die Einstellungsdatei der alten App, ausgehend vom gewählten Ordner.
    /// Genommen wird der Ordner „Data" selbst oder der darüber
    /// („org.bobine.app").
    static func einstellungsDatei(in ordner: URL) -> URL? {
        let fm = FileManager.default
        for basis in [ordner, ordner.appendingPathComponent("Data", isDirectory: true)] {
            let datei = basis.appendingPathComponent("Library/Preferences/\(alteKennung).plist")
            if fm.fileExists(atPath: datei.path) { return datei }
        }
        return nil
    }

    /// Weg 2: aus dem gewählten Ordner der alten App. Kopiert, verschiebt
    /// nichts — die Berechtigung reicht nur zum Lesen, und die alte App
    /// bleibt so, wie sie war, bis man sie löscht. Kann bei vielen Downloads
    /// dauern: nicht auf dem Hauptfaden rufen.
    public static func ausOrdner(_ ordner: URL, defaults: UserDefaults = .standard,
                                 downloads ziel: URL) throws -> Ergebnis {
        let zugriff = ordner.startAccessingSecurityScopedResource()
        defer { if zugriff { ordner.stopAccessingSecurityScopedResource() } }

        guard let datei = einstellungsDatei(in: ordner),
              let daten = try? Data(contentsOf: datei),
              let alt = try? PropertyListSerialization.propertyList(from: daten, format: nil) as? [String: Any]
        else { throw Fehler.keineDaten }
        guard keineServer(defaults) else { throw Fehler.schonEingerichtet }

        var ergebnis = Ergebnis()
        // Erst die Downloads, dann die Einstellungen: Bricht das Kopieren ab,
        // fragt die App beim nächsten Mal noch einmal.
        let data = datei.deletingLastPathComponent()   // …/Library/Preferences
            .deletingLastPathComponent()               // …/Library
        let quelle = data.appendingPathComponent("Application Support/Bobine/Downloads", isDirectory: true)
        ergebnis.downloads = dateienKopieren(von: quelle, nach: ziel)
        ergebnis.einstellungen = einstellungen(alt, nach: defaults)
        return ergebnis
    }

    /// Kopiert, was im Ziel noch fehlt; gibt die Zahl der Videodateien
    /// zurück (der Katalog zählt nicht mit).
    static func dateienKopieren(von quelle: URL, nach ziel: URL) -> Int {
        let fm = FileManager.default
        guard let namen = try? fm.contentsOfDirectory(atPath: quelle.path) else { return 0 }
        try? fm.createDirectory(at: ziel, withIntermediateDirectories: true)
        var n = 0
        for name in namen.sorted() {
            let von = quelle.appendingPathComponent(name), nach = ziel.appendingPathComponent(name)
            guard !fm.fileExists(atPath: nach.path) else { continue }
            if (try? fm.copyItem(at: von, to: nach)) != nil, name != "katalog.json" { n += 1 }
        }
        return n
    }

    private static func keineServer(_ defaults: UserDefaults) -> Bool {
        guard let daten = defaults.data(forKey: TokenStore.schluesselListe),
              let liste = try? JSONSerialization.jsonObject(with: daten) as? [Any]
        else { return true }
        return liste.isEmpty
    }

    private static func alteServerliste(_ alt: [String: Any]) -> Bool {
        if let daten = alt[TokenStore.schluesselListe] as? Data,
           let liste = try? JSONSerialization.jsonObject(with: daten) as? [Any] {
            return !liste.isEmpty
        }
        // Ganz alte Fassung mit nur einem Server.
        return alt[TokenStore.alteAdresse] != nil
    }
}
