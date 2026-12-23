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

// Fire TV: `gradle :tv:assembleRelease -PfireTv=true`. Der Unterschied
// steht allein im Manifest: android.software.leanback ist dann keine
// Pflicht. Für Google Play bleibt es eine — sonst böte Play die
// Fernseher-App auch Handys an. Ein Berührungsbildschirm ist nie Pflicht.
// minSdk 26 passt für beide: Fire OS 7 (API 28) und Fire OS 8 (API 30)
// liegen darüber; nur Geräte, die noch auf Fire OS 6 (API 25) stehen,
// bleiben aussen vor.
val fireTv = (findProperty("fireTv") as String?)?.toBoolean() == true

android {
    namespace = "org.bobcine.tv"
    // Android 17 mit Nebenstufe 2 (Paket platforms;android-37.2) — nur zum
    // Übersetzen, ändert kein Laufzeitverhalten. Compose BOM 2026.12
    // verlangt mindestens 37.1, core 1.19 und mediarouter 1.9 mindestens 37
    // (AAR-Metadaten). targetSdk bleibt 36.
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        applicationId = "org.bobcine.tv"
        minSdk = 26
        // Für Fernseher verlangt Google Play weniger; 36 wie beim Handy,
        // damit beide Apps dasselbe Verhalten von Android erwarten.
        targetSdk = 36
        // Aus dem Versions-Tag, siehe build.gradle.kts im Wurzelverzeichnis.
        versionCode = rootProject.extra["fassungCode"] as Int
        versionName = rootProject.extra["fassungName"] as String
        manifestPlaceholders["leanbackPflicht"] = (!fireTv).toString()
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
            // Wie auf dem Handy: ungenutzte Ressourcen fallen weg.
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"),
                          "proguard-rules.pro")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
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
    implementation(libs.androidx.activity.compose)

    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.ui)
    implementation(libs.androidx.material3)

    // Eigene Bausteine für den Fernseher: auf dem Sofa gibt es keinen
    // Zeiger, sondern einen Fokus, der springt.
    implementation(libs.androidx.tv.foundation)
    implementation(libs.androidx.tv.material)

    implementation(libs.androidx.media3.exoplayer)
    implementation(libs.androidx.media3.exoplayer.hls)
    implementation(libs.androidx.media3.datasource.okhttp)
    implementation(libs.androidx.media3.ui)

    implementation(libs.coil.compose)
    implementation(libs.androidx.security.crypto)

    coreLibraryDesugaring(libs.desugar.jdk.libs)
}
