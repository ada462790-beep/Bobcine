// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren
//
// Veröffentlicht unter der GNU Affero General Public License v3.0.
// Der vollständige Text steht in der Datei LICENSE.
// SPDX-License-Identifier: AGPL-3.0-only

package org.bobcine.core

/**
 * Eine Qualität, in der sich eine Datei herunterladen lässt: „original"
 * (die Datei, wie sie ist) oder eine kleinere Stufe (1080p, 720p, 480p),
 * die der Server vorher umwandelt. Nie grösser als das Original.
 */
data class DownloadStufe(
    val id: String,
    val hoehe: Int,
    /** Geschätzt, in Bytes; 0, wenn unbekannt. */
    val groesse: Long,
    val groesseHevc: Long = 0,
) {
    val original: Boolean get() = id == ORIGINAL

    /** Die Grösse für dieses Gerät: mit HEVC kleiner, wenn es HEVC kann. */
    fun groesseFuer(hevc: Boolean): Long = if (hevc && groesseHevc > 0) groesseHevc else groesse

    companion object {
        const val ORIGINAL = "original"

        fun from(j: JsonValue?): DownloadStufe? {
            val id = j["id"].text ?: return null
            return DownloadStufe(id, j["hoehe"].int ?: 0, j["groesse"].long ?: 0L, j["groesseHevc"].long ?: 0L)
        }
    }
}

/**
 * Ein vorbereiteter Download beim Server (GET /downloads/{id}). Jedes
 * Profil sieht nur seine eigenen.
 */
data class DownloadAuftrag(
    val id: String,
    val fileId: String,
    val itemId: String,
    val stufe: String,
    val dringend: Boolean,
    /** wartet, laeuft, fertig, fehler */
    val zustand: String,
    val prozent: Int,
    val groesse: Long,
    val dateiname: String,
    /** Wo die fertige Datei liegt (Pfad ab dem Server, mit /api/v1). */
    val adresse: String?,
    val fehler: String?,
) {
    val fertig: Boolean get() = zustand == "fertig"
    val gescheitert: Boolean get() = zustand == "fehler"

    companion object {
        fun from(j: JsonValue?): DownloadAuftrag? {
            val id = j["id"].text ?: return null
            return DownloadAuftrag(
                id = id,
                fileId = j["fileId"].text ?: "",
                itemId = j["itemId"].text ?: "",
                stufe = j["stufe"].text ?: "",
                dringend = j["dringend"].bool ?: false,
                zustand = j["zustand"].text ?: "fehler",
                prozent = j["prozent"].int ?: 0,
                groesse = j["groesse"].long ?: 0L,
                dateiname = j["dateiname"].text ?: "",
                adresse = j["adresse"].text,
                fehler = j["fehler"].text,
            )
        }
    }
}
