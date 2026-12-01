// Bobine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.compose.compiler)
}

// Feste Release-Signatur — nur, wenn die Umgebung sie mitbringt (in der CI
// aus den Geheimnissen des Repositorys, siehe .github/workflows/apps.yml):
//
//   BOBINE_KEYSTORE           Pfad zur Schlüsseldatei (.jks)
//   BOBINE_KEYSTORE_PASSWORT  Passwort der Schlüsseldatei
//   BOBINE_KEY_ALIAS          Name des Schlüssels darin
//   BOBINE_KEY_PASSWORT       Passwort des Schlüssels
//
// Fehlt eine davon, baut Gradle wie bisher: Debug signiert mit dem
// Debug-Schlüssel, Release bleibt unsigniert. Kein Schlüssel und kein
// Passwort steht je im Quelltext.
val releaseSignatur: Map<String, String>? = listOf(
    "BOBINE_KEYSTORE", "BOBINE_KEYSTORE_PASSWORT", "BOBINE_KEY_ALIAS", "BOBINE_KEY_PASSWORT",
).associateWith { System.getenv(it).orEmpty() }
    .takeIf { werte -> werte.values.all { it.isNotBlank() } && file(werte.getValue("BOBINE_KEYSTORE")).isFile }

android {
    namespace = "org.bobine.app"
    compileSdk = 36

    defaultConfig {
        applicationId = "org.bobine.app"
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
                storeFile = file(s.getValue("BOBINE_KEYSTORE"))
                storePassword = s.getValue("BOBINE_KEYSTORE_PASSWORT")
                keyAlias = s.getValue("BOBINE_KEY_ALIAS")
                keyPassword = s.getValue("BOBINE_KEY_PASSWORT")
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
        // bobine-core nutzt java.net.http; auf älteren Android-Fassungen
        // bringt die Entzuckerung die nötigen Klassen mit.
        isCoreLibraryDesugaringEnabled = true
    }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { compose = true }

    sourceSets["main"].kotlin.srcDirs("src/main/kotlin")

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

dependencies {
    implementation(project(":bobine-core"))
    implementation(project(":bobine-texte"))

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
