// swift-tools-version: 5.9
//
// Diese Zeile muss die allererste der Datei sein — SwiftPM liest sie,
// bevor es irgendetwas anderes anschaut. Stand sie weiter unten, galt
// das Paket als uralt und `platforms:` als unbekannt. Die Lizenzkopfzeile
// steht deshalb darunter statt wie überall sonst darüber.
//
// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

import PackageDescription

// BobcineKit ist alles, was keine Oberfläche ist: die Verbindung zum Server,
// die Datenmodelle, die Anmeldung und die Entscheidung, wie ein Film
// abgespielt wird.
//
// Dass das ein eigenes Paket ist, hat einen Grund: iPhone, iPad, Mac und
// Apple TV teilen sich denselben Code, und er lässt sich ohne Oberfläche
// testen — `swift test` im Ordner apple/BobcineKit genügt.

let package = Package(
    name: "BobcineKit",
    // Die Texte im Code sind Schweizer Hochdeutsch („ss"); alle fünf
    // Sprachen stehen im Katalog Resources/Localizable.xcstrings. „en" als
    // Quellsprache, weil Xcode nur Übersetzungen (nicht die Quellsprache) mit
    // eigenen Mehrzahlregeln ablegt — sonst hiesse es „1 Filme".
    defaultLocalization: "en",
    platforms: [.iOS(.v17), .macOS(.v14), .tvOS(.v17)],
    products: [
        .library(name: "BobcineKit", targets: ["BobcineKit"]),
    ],
    targets: [
        .target(
            name: "BobcineKit",
            // Fehlermeldungen und Zeilen wie „3 neue Folgen" entstehen hier,
            // nicht in einer Ansicht — darum hat BobcineKit einen eigenen
            // Katalog. Nachgeschlagen wird er über `Bundle.bobcineKit`.
            resources: [.process("Resources")]),
        .testTarget(name: "BobcineKitTests", dependencies: ["BobcineKit"]),
    ]
)
