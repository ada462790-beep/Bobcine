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

// Fire TV: `gradle :tv:assembleRelease -PfireTv=true`. Der Unterschied
// steht allein im Manifest: android.software.leanback ist dann keine
// Pflicht. Für Google Play bleibt es eine — sonst böte Play die
// Fernseher-App auch Handys an. Ein Berührungsbildschirm ist nie Pflicht.
// minSdk 26 passt für beide: Fire OS 7 (API 28) und Fire OS 8 (API 30)
// liegen darüber; nur Geräte, die noch auf Fire OS 6 (API 25) stehen,
// bleiben aussen vor.
val fireTv = (findProperty("fireTv") as String?)?.toBoolean() == true

android {
    namespace = "org.bobine.tv"
    compileSdk = 36

    defaultConfig {
        applicationId = "org.bobine.tv"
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
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"),
                          "proguard-rules.pro")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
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
    implementation(libs.androidx.media3.ui)

    implementation(libs.coil.compose)
    implementation(libs.androidx.security.crypto)

    coreLibraryDesugaring(libs.desugar.jdk.libs)
}
