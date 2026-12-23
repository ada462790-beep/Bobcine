// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.compose.compiler)
}

// „Lizenzen der Drittsoftware" (Einstellungen › Über): sammelt beim Bauen
// Lizenzen und NOTICE-Dateien aller Abhängigkeiten als Asset.
apply(from = rootProject.file("drittsoftware.gradle.kts"))

androidComponents {
    onVariants { v ->
        @Suppress("UNCHECKED_CAST")
        val sammeln = (extra["drittsoftwareTask"] as (String, Configuration) -> TaskProvider<Task>)(
            v.name, v.runtimeConfiguration)
        v.sources.assets?.addGeneratedSourceDirectory(sammeln) { it.property("ausgabe") as DirectoryProperty }
    }
}

// Feste Release-Signatur — nur, wenn die Umgebung sie mitbringt (in der CI
// aus den Geheimnissen des Repositorys, siehe .github/workflows/apps.yml):
//
//   BOBCINE_KEYSTORE           Pfad zur Schlüsseldatei (.jks)
//   BOBCINE_KEYSTORE_PASSWORT  Passwort der Schlüsseldatei
//   BOBCINE_KEY_ALIAS          Name des Schlüssels darin
//   BOBCINE_KEY_PASSWORT       Passwort des Schlüssels
//
// Fehlt eine davon, baut Gradle wie bisher: Debug signiert mit dem
// Debug-Schlüssel, Release bleibt unsigniert. Kein Schlüssel und kein
// Passwort steht je im Quelltext.
val releaseSignatur: Map<String, String>? = listOf(
    "BOBCINE_KEYSTORE", "BOBCINE_KEYSTORE_PASSWORT", "BOBCINE_KEY_ALIAS", "BOBCINE_KEY_PASSWORT",
).associateWith { name ->
    // Wie früher gesetzte BOBINE_… gelten weiter (Bobcine hiess Bobine).
    System.getenv(name)?.takeIf { it.isNotBlank() }
        ?: System.getenv(name.replace("BOBCINE_", "BOBINE_")).orEmpty()
}
    .takeIf { werte -> werte.values.all { it.isNotBlank() } && file(werte.getValue("BOBCINE_KEYSTORE")).isFile }

android {
    namespace = "org.bobcine.app"
    // Android 17 mit Nebenstufe 2 (Paket platforms;android-37.2) — nur zum
    // Übersetzen, ändert kein Laufzeitverhalten. Compose BOM 2026.12
    // verlangt mindestens 37.1, core 1.19 und mediarouter 1.9 mindestens 37
    // (AAR-Metadaten). targetSdk bleibt 36.
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        applicationId = "org.bobcine.app"
        minSdk = 26          // Android 8 — deckt praktisch jedes Gerät im Umlauf ab
        // Google Play verlangt seit dem 31.8.2026 für neue Apps und Updates
        // targetSdk 36 (Android 16). Das braucht AGP 8.9.1 oder neuer.
        targetSdk = 36
        // Aus dem Versions-Tag, siehe build.gradle.kts im Wurzelverzeichnis.
        versionCode = rootProject.extra["fassungCode"] as Int
        versionName = rootProject.extra["fassungName"] as String
    }

    signingConfigs {
        releaseSignatur?.let { s ->
            create("release") {
                storeFile = file(s.getValue("BOBCINE_KEYSTORE"))
                storePassword = s.getValue("BOBCINE_KEYSTORE_PASSWORT")
                keyAlias = s.getValue("BOBCINE_KEY_ALIAS")
                keyPassword = s.getValue("BOBCINE_KEY_PASSWORT")
            }
        }
    }

    buildTypes {
        release {
            // Ausdrücklich: eine Release-Fassung lässt sich nicht von aussen
            // untersuchen (Play lehnt debuggable ohnehin ab).
            isDebuggable = false
            signingConfigs.findByName("release")?.let { signingConfig = it }
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"),
                          "proguard-rules.pro")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
        // bobcine-core nutzt java.net.http; auf älteren Android-Fassungen
        // bringt die Entzuckerung die nötigen Klassen mit.
        isCoreLibraryDesugaringEnabled = true
    }
    buildFeatures { compose = true }

    // Die Sprache wechselt zur Laufzeit mit dem Profil, nicht mit dem
    // Gerät. Ein App Bundle darf darum keine Sprachen weglassen — sonst
    // fehlten genau die, die jemand im Profil wählt.
    bundle {
        language { enableSplit = false }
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
    implementation(project(":bobcine-core"))
    implementation(project(":bobcine-texte"))

    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.activity.compose)

    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.ui)
    implementation(libs.androidx.ui.graphics)
    implementation(libs.androidx.ui.tooling.preview)
    implementation(libs.androidx.material3)
    implementation(libs.androidx.material.icons)
    debugImplementation(libs.androidx.ui.tooling)

    implementation(libs.androidx.media3.exoplayer)
    implementation(libs.androidx.media3.exoplayer.hls)
    implementation(libs.androidx.media3.datasource.okhttp)
    implementation(libs.androidx.media3.ui)
    implementation(libs.androidx.media3.session)

    implementation(libs.coil.compose)
    implementation(libs.androidx.security.crypto)

    // Offline-Downloads: laufen im Hintergrund weiter, auch wenn die App zu ist.
    implementation(libs.androidx.work.runtime.ktx)

    // Chromecast: Knopf, Geräteauswahl und die Sitzung zum Fernseher.
    implementation(libs.play.services.cast.framework)
    implementation(libs.androidx.mediarouter)

    coreLibraryDesugaring(libs.desugar.jdk.libs)
}
