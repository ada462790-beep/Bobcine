// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

// Bobcine für Android.
//
// Vier Teile:
//   bobcine-core   reines Kotlin ohne Android — Verbindung, Modelle, Logik.
//                Lässt sich mit `kotlinc` übersetzen und mit `java -jar`
//                testen, ohne Gerät und ohne Gradle.
//   bobcine-texte  die Übersetzungen der Sätze aus bobcine-core und die Wahl
//                der Sprache — für beide Apps (siehe BEGRIFFE.md)
//   app          Handy und Tablet
//   tv           Android TV und Fire TV
//
// bobcine-core hat bewusst keine einzige Abhängigkeit: eigener JSON-Leser,
// HTTP über das JDK. Das hält es prüfbar und klein.

plugins {
    alias(libs.plugins.android.application) apply false
    alias(libs.plugins.android.library) apply false
    alias(libs.plugins.kotlin.android) apply false
    alias(libs.plugins.kotlin.jvm) apply false
    alias(libs.plugins.compose.compiler) apply false
}

// Fassungsnummer der beiden Apps aus dem Versions-Tag.
//
//     gradle :app:bundleRelease -PbobcineFassung=v1.2.3
//     BOBCINE_FASSUNG=v1.2.3 gradle :app:bundleRelease
//
// Die CI reicht den Tag durch (release.yml, apps.yml). Aus vX.Y.Z wird
// versionCode X*10000 + Y*100 + Z und versionName X.Y.Z — so steigt der
// versionCode mit jeder Fassung, wie Google Play es verlangt. Ohne Angabe
// (lokal) gilt versionCode 1; eine Fassung, die nicht so aussieht, bricht
// den Bau ab, statt still eine falsche Nummer auszuliefern.
val fassungAngabe: String = providers.gradleProperty("bobcineFassung")
    .orElse(providers.environmentVariable("BOBCINE_FASSUNG"))
    .getOrElse("")
    .trim()

val fassungTeile: List<Int>? = if (fassungAngabe.isEmpty()) null else {
    val treffer = Regex("""^v?(\d{1,5})\.(\d{1,2})\.(\d{1,2})$""").matchEntire(fassungAngabe)
        ?: throw GradleException(
            "Fassung \"$fassungAngabe\" muss so aussehen: v1.2.3 (Neben- und Flicknummer je höchstens 99)")
    treffer.groupValues.drop(1).map { it.toInt() }
}
val fassungCode: Int = fassungTeile?.let { it[0] * 10000 + it[1] * 100 + it[2] } ?: 1
val fassungName: String = fassungTeile?.joinToString(".") ?: "0.0.1-lokal"
// Google Play nimmt nur 1 bis 2100000000.
if (fassungCode !in 1..2_100_000_000) {
    throw GradleException("Fassung \"$fassungAngabe\" ergibt keinen gültigen versionCode ($fassungCode)")
}

extra["fassungCode"] = fassungCode
extra["fassungName"] = fassungName
