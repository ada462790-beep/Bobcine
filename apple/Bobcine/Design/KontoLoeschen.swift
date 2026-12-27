// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import SwiftUI
import BobcineKit

// Das eigene Konto löschen.
//
// Wer ein Konto in der App anlegen kann (Einladung, Einrichtung), muss es
// dort auch löschen können — App Store, Richtlinie 5.1.1(v). Bestätigt
// wird mit PIN oder Passwort; ein Profil ohne Schutz tippt das Wort
// „LÖSCHEN". Der Besitzer und Kinderprofile sehen den Knopf ausgegraut,
// mit dem Grund darunter — der Server lehnt beides ohnehin ab.
//
// Liegt bei den gemeinsamen Teilen: iPhone, iPad und Mac zeigen den
// Abschnitt unter Ich › Profil, Apple TV unter „Sicherheit".

struct KontoLoeschenAbschnitt: View {
    @Environment(Session.self) private var session
    @State private var fragen = false
    @State private var eingabe = ""
    @State private var fehler: String?
    @State private var loescht = false

    var body: some View {
        if let account = session.me?.account {
            let art = Schutzart(account.lockKind)
            Section {
                Button(role: .destructive) {
                    eingabe = ""
                    fehler = nil
                    fragen = true
                } label: {
                    if loescht {
                        Text("Einen Moment …")
                    } else {
                        Text("Konto löschen")
                    }
                }
                .disabled(account.isOwner || account.isKid || loescht)
                .alert("Konto löschen?", isPresented: $fragen) {
                    feld(art)
                    Button("Konto löschen", role: .destructive) { Task { await loeschen(art) } }
                    Button("Abbrechen", role: .cancel) {}
                } message: {
                    Text("Dein Profil verschwindet von allen Geräten, samt Verlauf, Merkliste, Favoriten, Bewertungen und eigenen Listen. Was du in geteilte Listen anderer gelegt hast, bleibt dort. Das lässt sich nicht rückgängig machen.")
                }
                if let fehler {
                    Text(fehler).font(.caption).foregroundStyle(Theme.bad)
                }
            } header: {
                Text("Konto").abschnittKopf()
            } footer: { Group {
                if account.isOwner {
                    Text("Das Konto des Besitzers gehört zum Server und lässt sich nicht löschen. Wer Bobcine nicht mehr betreiben will, entfernt den Server samt Datenordner.").abschnittFuss()
                } else if account.isKid {
                    Text("Ein Kinderprofil entfernt die Verwaltung.").abschnittFuss()
                } else {
                    Text("Löscht dein Profil auf diesem Server – mit Verlauf, Merkliste, Bewertungen und eigenen Listen.").abschnittFuss()
                }
            }.fussnote() }
        }
    }

    /// „Zur Bestätigung „LÖSCHEN“ eingeben" — das Wort in der Sprache der
    /// App (englisch „DELETE"; der Server nimmt beide).
    private var wortHinweis: String {
        let wort = String(localized: "LÖSCHEN", bundle: .bobcine, locale: .bobcine)
        return String(localized: "Zur Bestätigung „\(wort)“ eingeben", bundle: .bobcine, locale: .bobcine)
    }

    /// PIN oder Passwort verdeckt; ohne Schutz das Wort, offen und in
    /// Grossbuchstaben.
    @ViewBuilder
    private func feld(_ art: Schutzart) -> some View {
        switch art {
        case .none:
            TextField(wortHinweis, text: $eingabe)
                .autocorrectionDisabled()
                #if !os(macOS)
                .textInputAutocapitalization(.characters)
                #endif
        case .pin, .password:
            SecureField(art == .pin ? "Zur Bestätigung deine PIN" : "Zur Bestätigung dein Passwort", text: $eingabe)
                .kennwortFeld(neu: false)
        }
    }

    private func loeschen(_ art: Schutzart) async {
        let wert = eingabe
        eingabe = ""
        guard !wert.trimmingCharacters(in: .whitespaces).isEmpty else {
            // Leer bestätigt: sagen, was fehlt, statt still nichts zu tun.
            fehler = art == .none ? wortHinweis
                : art == .pin ? String(localized: "Zur Bestätigung deine PIN", bundle: .bobcine, locale: .bobcine)
                : String(localized: "Zur Bestätigung dein Passwort", bundle: .bobcine, locale: .bobcine)
            return
        }
        fehler = nil
        loescht = true
        defer { loescht = false }
        do {
            // Token, Downloads des Kontos und Anmeldung räumt die Sitzung ab.
            try await session.eigenesKontoLoeschen(code: art == .none ? "" : wert,
                                                   bestaetigen: art == .none ? wert : "")
        } catch {
            if BobcineError.fehltAufServer(error) {
                fehler = String(localized: "Dein Server kann das noch nicht. Nach dem nächsten Update geht es hier.", bundle: .bobcine, locale: .bobcine)
            } else if !APIClient.istAbbruch(error) {
                fehler = Session.text(error)
            }
        }
    }
}
