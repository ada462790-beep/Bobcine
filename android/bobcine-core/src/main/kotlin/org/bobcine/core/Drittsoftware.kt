// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * „Lizenzen der Drittsoftware": was in der App steckt, mit Lizenztexten
 * und NOTICE-Dateien. Das Asset „drittsoftware.json" entsteht beim Bauen
 * (android/drittsoftware.gradle.kts) aus den Gradle-Abhängigkeiten; hier
 * wird es nur gelesen. Handy und TV zeigen dasselbe.
 */
data class Drittsoftware(
    val bibliotheken: List<Bibliothek>,
    /** Volle Lizenztexte nach Schlüssel („Apache-2.0") — je einmal. */
    val lizenztexte: Map<String, String>,
) {
    data class Lizenz(val name: String, val url: String, val texte: List<String>) {
        /** Die Adresse, wenn sie als Link taugt (nur https/http). */
        val sichereUrl: String? get() = Quelle(name, url).sichereUrl
    }

    /** Eine Datei aus der Bibliothek selbst (NOTICE, LICENSE, third_party_licenses). */
    data class Hinweis(val datei: String, val text: String)

    data class Bibliothek(
        val gruppe: String,
        val artefakt: String,
        val fassung: String,
        val name: String,
        val url: String,
        val lizenzen: List<Lizenz>,
        val hinweise: List<Hinweis>,
    ) {
        /** „androidx.core:core 1.15.0" */
        val kennung: String get() = "$gruppe:$artefakt $fassung"

        /** Die Namen der Lizenzen, kurz für die Liste. */
        val lizenzNamen: String get() = lizenzen.map { it.name }.filter { it.isNotBlank() }.distinct().joinToString(", ")

        /** Die vollen Texte, die zu dieser Bibliothek gehören — in der Reihenfolge der Lizenzen. */
        fun texte(alle: Map<String, String>): List<Pair<String, String>> =
            lizenzen.flatMap { it.texte }.distinct().mapNotNull { k -> alle[k]?.let { k to it } }
    }

    companion object {
        val LEER = Drittsoftware(emptyList(), emptyMap())

        fun from(j: JsonValue?): Drittsoftware {
            val hinweistexte = j["hinweistexte"].map()
            val bibliotheken = j["bibliotheken"].list.map { b ->
                Bibliothek(
                    gruppe = b["gruppe"].text ?: "",
                    artefakt = b["artefakt"].text ?: "",
                    fassung = b["fassung"].text ?: "",
                    name = b["name"].text?.takeIf { it.isNotBlank() } ?: b["artefakt"].text ?: "",
                    url = b["url"].text ?: "",
                    lizenzen = b["lizenzen"].list.map { l ->
                        Lizenz(l["name"].text ?: "", l["url"].text ?: "", l["texte"].strings())
                    },
                    hinweise = b["hinweise"].list.mapNotNull { h ->
                        val k = h["text"].text ?: return@mapNotNull null
                        // Der Text steht einmal unter hinweistexte; ältere
                        // Fassungen des Assets hatten ihn direkt hier.
                        Hinweis(h["datei"].text ?: "", hinweistexte[k] ?: k)
                    },
                )
            }.sortedWith(compareBy({ it.name.lowercase() }, { it.kennung }))
            return Drittsoftware(bibliotheken, j["lizenztexte"].map())
        }

        /** Liest das Asset; ein kaputtes oder fehlendes ergibt eine leere Liste. */
        fun lesen(text: String?): Drittsoftware =
            if (text.isNullOrBlank()) LEER else oderNullJson { from(Json.parse(text)) } ?: LEER
    }
}
