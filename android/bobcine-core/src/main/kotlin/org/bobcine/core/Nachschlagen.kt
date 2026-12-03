// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/*
 * Zwei Dinge, die der Server für ein Profil woanders nachschlägt — bei
 * TMDb und bei OpenSubtitles. Die Geräte fragen dort nie selbst: alles
 * läuft über Bobcine, auch die kleinen Poster.
 *
 *  - Wunsch-Vorschläge beim Tippen (GET /wishes/vorschlaege?q=…), wie im
 *    Browser (wuensche.js).
 *  - Untertitel suchen und holen (GET /items/{id}/untertitel/suche,
 *    POST /items/{id}/untertitel), wie im Browser (untertitel.js). Das
 *    Einrichten des Schlüssels gehört zur Verwaltung und bleibt am Computer.
 */

/** Ein Vorschlag von TMDb zum Wünschen. */
data class WunschVorschlag(
    val art: String,             // movie | series
    val titel: String,
    val originaltitel: String?,
    val jahr: Int,
    val tmdbId: String,
    val imdbId: String?,
    // Pfad bei Bobcine („/api/v1/wishes/poster/w92/abc.jpg") — die Adresse
    // samt Schlüssel baut [ApiClient.bildUrl].
    val poster: String?,
    // Steht schon in einer Bibliothek, die dieses Profil sieht: „Ansehen".
    val schonDa: Boolean,
    val itemId: String?,
    // Jemand hat ihn schon gewünscht (wer, steht nicht da): wünschen heisst anschliessen.
    val schonGewuenscht: Boolean,
    // Bei einer Serie, die schon da ist: vorhandene, fehlende und kommende
    // Staffeln (StaffelLuecken.kt) — sonst null.
    val staffeln: WunschStaffeln? = null,
) {
    val istSerie: Boolean get() = art == "series"

    companion object {
        fun from(j: JsonValue?) = WunschVorschlag(
            art = j["art"].text ?: "movie",
            titel = j.requiredText("titel"),
            originaltitel = j["originaltitel"].text?.takeIf { it.isNotBlank() },
            jahr = j["jahr"].int ?: 0,
            tmdbId = j["tmdbId"].text ?: j["tmdbId"].long?.toString() ?: "",
            imdbId = j["imdbId"].text?.takeIf { it.isNotBlank() },
            poster = j["poster"].text?.takeIf { it.isNotBlank() },
            schonDa = j["schonDa"].bool ?: false,
            itemId = j["itemId"].text?.takeIf { it.isNotBlank() },
            schonGewuenscht = j["schonGewuenscht"].bool ?: false,
            staffeln = j["staffeln"]?.let { s -> oderNullJson { WunschStaffeln.from(s) } },
        )
    }
}

/**
 * Die Antwort auf eine Vorschlagssuche. [ohneSchluessel]: der Server hat
 * keinen TMDb-Schlüssel — dann gar nicht mehr fragen, gewünscht wird mit
 * dem Namen allein. [nichtErreichbar]: TMDb antwortet gerade nicht.
 */
data class WunschVorschlaege(
    val liste: List<WunschVorschlag>,
    val ohneSchluessel: Boolean = false,
    val nichtErreichbar: Boolean = false,
) {
    companion object {
        fun from(j: JsonValue?) = WunschVorschlaege(
            liste = j["vorschlaege"].list.mapNotNull {
                try { WunschVorschlag.from(it) } catch (e: JsonException) { null }
            }
                .filter { it.tmdbId.isNotEmpty() },
            ohneSchluessel = j["ohneSchluessel"].bool ?: false,
            nichtErreichbar = j["nichtErreichbar"].bool ?: false,
        )

        /** Wie im Browser: erst ab zwei Zeichen fragen, und 300 ms nach dem letzten Tastendruck. */
        const val MINDEST_ZEICHEN = 2
        const val WARTEN_MS = 300L

        /** Ob sich zu [eingabe] das Fragen lohnt. */
        fun fragen(eingabe: String): Boolean = eingabe.trim().length >= MINDEST_ZEICHEN
    }
}

/** Ob OpenSubtitles eingerichtet ist, und welche Sprachen das Profil zuerst sucht. */
data class UntertitelStand(val verfuegbar: Boolean, val sprachen: List<String>) {
    companion object {
        fun from(j: JsonValue?) = UntertitelStand(
            verfuegbar = j["verfuegbar"].bool ?: false,
            sprachen = j["sprachen"].strings(),
        )
    }
}

/** Ein Treffer bei OpenSubtitles. */
data class UntertitelTreffer(
    val dateiId: Int,
    val dateiname: String?,
    val sprache: String,
    val downloads: Int,
    val hashTreffer: Boolean,
    val hoergeschaedigt: Boolean,
    val erzwungen: Boolean,
    val maschinell: Boolean,
    val release: String?,
    val titel: String?,
) {
    /** Was in der Liste steht: der Release-Name, sonst der Dateiname, sonst der Titel. */
    val name: String get() = release ?: dateiname ?: titel ?: ""

    companion object {
        fun from(j: JsonValue?) = UntertitelTreffer(
            dateiId = j["dateiId"].int ?: 0,
            dateiname = j["dateiname"].text?.takeIf { it.isNotBlank() },
            sprache = j["sprache"].text ?: "",
            downloads = j["downloads"].int ?: 0,
            hashTreffer = j["hashTreffer"].bool ?: false,
            hoergeschaedigt = j["hoergeschaedigt"].bool ?: false,
            erzwungen = j["erzwungen"].bool ?: false,
            maschinell = j["maschinell"].bool ?: false,
            release = j["release"].text?.takeIf { it.isNotBlank() },
            titel = j["titel"].text?.takeIf { it.isNotBlank() },
        )
    }
}

/**
 * Das Ergebnis einer Untertitelsuche. [datei]: für welche Datei gesucht
 * wurde — mit ihr wird geholt. [hash]: ob über die Datei selbst gesucht
 * wurde; sonst gelten die Treffer für den Titel, nicht genau diese Fassung.
 */
data class UntertitelSuche(val treffer: List<UntertitelTreffer>, val datei: String, val hash: Boolean) {
    companion object {
        fun from(j: JsonValue?) = UntertitelSuche(
            // Passende zuerst, dann die meistgeladenen — die Reihenfolge des
            // Servers bleibt innerhalb gleich.
            treffer = j["treffer"].list.map { UntertitelTreffer.from(it) }
                .filter { it.dateiId > 0 && it.sprache.isNotBlank() }
                .sortedByDescending { it.hashTreffer },
            datei = j["datei"].text ?: "",
            hash = j["hash"].bool ?: false,
        )
    }
}

/**
 * Nach dem Holen: die neuen Spuren der Datei, welche davon die geholte ist
 * ([neu], -1 wenn unbekannt) und wie viele Downloads OpenSubtitles heute
 * noch erlaubt ([rest], -1 wenn unbekannt).
 */
data class UntertitelGeholt(val tracks: List<Track>, val neu: Int, val rest: Int) {
    /** Die geholte Spur, sofern der Server sie nennt. */
    val spur: Track? get() = tracks.firstOrNull { it.index == neu && neu >= 0 }

    companion object {
        fun from(j: JsonValue?) = UntertitelGeholt(
            tracks = j["tracks"].list.map { Track.from(it) },
            neu = j["neu"].int ?: -1,
            rest = j["rest"].int ?: -1,
        )
    }
}
