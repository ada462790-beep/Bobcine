// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Die Sprachen der beiden Apps an einer Stelle: die Übersetzungen der
// Sätze aus bobcine-core (kern_…), die Wahl der Sprache zur Laufzeit und
// was Telefon und Fernseher dafür gemeinsam brauchen.
//
// bobcine-core bleibt reines Kotlin ohne Android; es liefert Kennungen
// (Tx, TxN), und dieser Teil macht daraus Text aus strings.xml.

plugins {
    alias(libs.plugins.android.library)
}

android {
    namespace = "org.bobcine.texte"
    // Android 17 mit Nebenstufe 2 (Paket platforms;android-37.2) — nur zum
    // Übersetzen, ändert kein Laufzeitverhalten. Compose BOM 2026.12
    // verlangt mindestens 37.1, core 1.19 und mediarouter 1.9 mindestens 37
    // (AAR-Metadaten). targetSdk bleibt 36.
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        minSdk = 26
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
        isCoreLibraryDesugaringEnabled = true
    }

    lint {
        // Eine fehlende Übersetzung ist ein Fehler, keine Warnung.
        error += listOf("MissingTranslation", "ExtraTranslation", "StringFormatMatches",
                        "StringFormatCount", "MissingQuantity", "UnusedQuantity")
    }
}

// Kotlin baut AGP 9 selbst (eingebautes Kotlin) — das Plugin
// org.jetbrains.kotlin.android ist dort verboten. Die Ziel-JVM steht
// darum hier statt in android { kotlinOptions }.
kotlin {
    compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) }
}

dependencies {
    api(project(":bobcine-core"))
    implementation(libs.androidx.core.ktx)
    coreLibraryDesugaring(libs.desugar.jdk.libs)
}
