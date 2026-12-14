// swift-tools-version: 6.0
//
// Diese Zeile muss die allererste der Datei sein (siehe BobcineKit/Package.swift).
//
// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

import PackageDescription

// Die iPhone- und iPad-App als Swift-Paket — nur für den Bau ohne Mac mit
// xtool (Linux oder Windows über WSL, siehe OhneMac/LIESMICH.md). Mit Xcode
// baut man weiter über project.yml; dieses Paket stört dort nicht.
//
// xtool verlangt genau ein Bibliotheks-Produkt: das ist die App selbst, mit
// `@main` in Bobcine/BobcineApp.swift.
//
// Chromecast ist hier aus: Das Cast-SDK kommt als fertiges Framework, und
// xtool bettet es (Stand 12/2026) nicht zuverlässig ein. Der Code fragt
// überall `canImport(GoogleCast)` ab und baut ohne. Wer es versuchen will:
// BOBCINE_MIT_CAST=1 OhneMac/bauen.sh

let mitCast = Context.environment["BOBCINE_MIT_CAST"] != nil

var abhaengigkeiten: [Package.Dependency] = [
    .package(path: "BobcineKit"),
]
var zielAbhaengigkeiten: [Target.Dependency] = [
    .product(name: "BobcineKit", package: "BobcineKit"),
]
if mitCast {
    abhaengigkeiten.append(
        .package(url: "https://github.com/googlecast/google-cast-ios-sdk", exact: "4.8.6"))
    zielAbhaengigkeiten.append(
        .product(name: "GoogleCastDynamic", package: "google-cast-ios-sdk"))
}

let package = Package(
    name: "Bobcine",
    platforms: [.iOS(.v17), .macOS(.v14)],
    products: [
        .library(name: "Bobcine", targets: ["Bobcine"]),
    ],
    dependencies: abhaengigkeiten,
    targets: [
        .target(
            name: "Bobcine",
            dependencies: zielAbhaengigkeiten,
            path: "Bobcine",
            // Den Bildkatalog kann nur Xcode übersetzen; Symbol und
            // TMDb-Logo legt xtool.yml als einzelne Bilder ins Bündel.
            exclude: ["Assets.xcassets"],
            // Wie SWIFT_VERSION 5.9 in project.yml.
            swiftSettings: [.swiftLanguageMode(.v5)]),
    ]
)
