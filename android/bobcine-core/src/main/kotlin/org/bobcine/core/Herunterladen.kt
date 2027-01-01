// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * Was GET /items/{id}/download/info sagt: ob diese Person den Titel
 * herunterladen darf, und welche Dateien es gibt — bei mehreren Fassungen
 * mehrere, mit Grösse und Bildhöhe, damit man wählen kann.
 */
data class DownloadInfo(
    val erlaubt: Boolean,
    val dateien: List<DownloadDatei>,
    /** Der Server kann kleinere Stufen vorbereiten (siehe [DownloadStufe]). */
    val vorbereiten: Boolean = false,
) {
    companion object {
        fun from(j: JsonValue?) = DownloadInfo(
            erlaubt = j["erlaubt"].bool ?: false,
            dateien = j["dateien"].list.mapNotNull { DownloadDatei.from(it) },
            vorbereiten = j["vorbereiten"].bool ?: false,
        )
    }
}

data class DownloadDatei(
    val fileId: String,
    val dateiname: String,
    /** In Bytes; 0, wenn der Server es nicht weiss. */
    val groesse: Long,
    /** Bildhöhe in Pixeln; 0, wenn unbekannt. */
    val hoehe: Int,
    /** Original und kleinere Stufen; leer bei einem älteren Server. */
    val stufen: List<DownloadStufe> = emptyList(),
) {
    /** „1080p · 4,2 GB" — für die Wahl zwischen Fassungen. */
    val beschriftung: String
        get() = listOfNotNull(
            hoehe.takeIf { it > 0 }?.let { "${it}p" },
            groesse.takeIf { it > 0 }?.let { Herunterladen.groesse(it) },
        ).joinToString(" · ").ifEmpty { dateiname }

    companion object {
        fun from(j: JsonValue?): DownloadDatei? {
            val id = j["fileId"].text ?: return null
            return DownloadDatei(
                fileId = id,
                dateiname = j["dateiname"].text ?: id,
                groesse = j["groesse"].long ?: 0L,
                hoehe = j["hoehe"].int ?: 0,
                stufen = j["stufen"].list.mapNotNull { DownloadStufe.from(it) },
            )
        }
    }
}

/**
 * Was ein heruntergeladener Titel über sich weiss — ohne Server. Liegt
 * neben der Datei als kleine JSON-Datei, damit die Liste der Downloads auch
 * im Flugzeug steht und der Stand später zum Server kann.
 */
data class Heruntergeladen(
    val itemId: String,
    val fileId: String,
    val titel: String,
    /** „Staffel 1, Folge 3" oder Jahr — die zweite Zeile in der Liste. */
    val unterzeile: String,
    val dateiname: String,
    val groesse: Long,
    /** fertig, laedt, fehler */
    val zustand: String,
    val geladen: Long = 0,
    val fehler: String? = null,
    /** Der Stand beim Offline-Schauen, in Sekunden. */
    val stelle: Double = 0.0,
    val dauer: Double = 0.0,
    /** Ob [stelle] seit dem letzten Abgleich verändert wurde. */
    val stelleOffen: Boolean = false,
    /** Wer heruntergeladen hat — Downloads gehören zu einem Profil. */
    val kontoId: String = "",
    val serverId: String = "",
    /** Ein vorbereiteter Download: der Auftrag beim Server, sonst leer. */
    val auftragId: String = "",
    /** „original" oder die Stufe (720p …). */
    val stufe: String = "",
    val dringend: Boolean = false,
    /** Wie weit der Server mit dem Vorbereiten ist, in Prozent. */
    val vorbereitet: Int = 0,
    /** Bei einer Folge: Staffel und Nummer, und wie die Folge heisst. Fehlt bei älteren Einträgen. */
    val staffel: Int? = null,
    val folge: Int? = null,
    val folgenTitel: String = "",
    /** Bildhöhe der Originaldatei in Pixeln; 0, wenn unbekannt. */
    val hoehe: Int = 0,
    /** Welche Stelle der Server beim letzten Abgleich kannte, in Sekunden. */
    val basis: Double = 0.0,
    /** Der Server zeigt diesem Kinderprofil den Titel nicht mehr. */
    val gesperrt: Boolean = false,
) {
    /** Wo es weitergeht; fertig Geschautes beginnt von vorn, statt gleich am Ende zu stehen. */
    val startStelle: Double get() =
        if (dauer > 0 && stelle / dauer >= SessionController.FINISHED_AT) 0.0 else stelle

    /** Eine Folge: [titel] ist dann die Serie. Ältere Einträge nennen sie nur als Satz („Staffel 1, Folge 3 · Titel"). */
    val alsFolge: Folge? get() {
        if (staffel != null && folge != null) return Folge(staffel, folge, folgenTitel)
        val m = ALTE_FOLGE.find(unterzeile) ?: return null
        return Folge(m.groupValues[1].toInt(), m.groupValues[2].toInt(), m.groupValues[3])
    }

    data class Folge(val staffel: Int, val folge: Int, val titel: String)

    /** „720p" — die geladene Stufe, beim Original die Höhe der Datei; null, wenn unbekannt. */
    val qualitaet: String? get() =
        stufe.takeIf { it.isNotEmpty() && it != DownloadStufe.ORIGINAL } ?: hoehe.takeIf { it > 0 }?.let { "${it}p" }

    val fertig: Boolean get() = zustand == FERTIG

    /** Wie weit, in Prozent; 0, solange die Grösse unbekannt ist. */
    val prozent: Int get() = if (groesse > 0) ((geladen * 100) / groesse).toInt().coerceIn(0, 100) else 0

    fun alsJson(): String = JsonWriter.obj(
        "itemId" to itemId, "fileId" to fileId, "titel" to titel, "unterzeile" to unterzeile,
        "dateiname" to dateiname, "groesse" to groesse, "zustand" to zustand, "geladen" to geladen,
        "fehler" to fehler, "stelle" to stelle, "dauer" to dauer, "stelleOffen" to stelleOffen,
        "kontoId" to kontoId, "serverId" to serverId, "auftragId" to auftragId, "stufe" to stufe,
        "dringend" to dringend, "vorbereitet" to vorbereitet,
        "staffel" to staffel, "folge" to folge, "folgenTitel" to folgenTitel, "hoehe" to hoehe,
        "basis" to basis, "gesperrt" to gesperrt)

    companion object {
        private val ALTE_FOLGE = Regex("""^\p{L}+ (\d+), \p{L}+ (\d+)(?: · (.*))?$""")

        const val FERTIG = "fertig"
        const val LAEDT = "laedt"
        const val FEHLER = "fehler"
        /** Beim Server in der Warteschlange. */
        const val WARTET = "wartet"
        /** Der Server wandelt gerade um ([vorbereitet] Prozent). */
        const val VORBEREITEN = "vorbereiten"

        fun aus(text: String): Heruntergeladen? = try {
            val j = Json.parse(text)
            Heruntergeladen(
                itemId = j.requiredText("itemId"),
                fileId = j.requiredText("fileId"),
                titel = j["titel"].text ?: "",
                unterzeile = j["unterzeile"].text ?: "",
                dateiname = j["dateiname"].text ?: "",
                groesse = j["groesse"].long ?: 0L,
                zustand = j["zustand"].text ?: FEHLER,
                geladen = j["geladen"].long ?: 0L,
                fehler = j["fehler"].text,
                stelle = j["stelle"].double ?: 0.0,
                dauer = j["dauer"].double ?: 0.0,
                stelleOffen = j["stelleOffen"].bool ?: false,
                kontoId = j["kontoId"].text ?: "",
                serverId = j["serverId"].text ?: "",
                auftragId = j["auftragId"].text ?: "",
                stufe = j["stufe"].text ?: "",
                dringend = j["dringend"].bool ?: false,
                vorbereitet = j["vorbereitet"].int ?: 0,
                staffel = j["staffel"].int,
                folge = j["folge"].int,
                folgenTitel = j["folgenTitel"].text ?: "",
                hoehe = j["hoehe"].int ?: 0,
                basis = j["basis"].double ?: 0.0,
                gesperrt = j["gesperrt"].bool ?: false,
            )
        } catch (e: JsonException) {
            null
        }
    }
}

/** Was auf der Seite „Downloads" untereinander steht: ein Titel für sich, oder eine Serie mit ihren Folgen. */
data class DownloadGruppe(val titel: String, val eintraege: List<Heruntergeladen>, val serie: Boolean)

/** Ob ein Profil einen Download jetzt schauen darf ([SessionController.schauzeit]). */
sealed interface Schauzeit {
    /** [restMinuten]: wie viel heute noch bleibt; null ohne Grenze. [gilt]: Es
     *  gibt eine Regel — dann beim Schauen immer wieder fragen. */
    data class Frei(val restMinuten: Int? = null, val gilt: Boolean = false) : Schauzeit
    data class Schluss(val text: String) : Schauzeit
    /** Es gilt eine Bildschirmzeit, und der Server, der sie kennt, antwortet nicht. */
    data class OhneServer(val text: String) : Schauzeit
}

/** Kleine Rechnungen rund ums Herunterladen — ohne Android prüfbar. */
object Herunterladen {
    /**
     * Die ganze Grösse der Datei. Bei einer Fortsetzung (206) steht sie in
     * „Content-Range: bytes 100-999/1000" hinter dem Schrägstrich; sonst
     * ist es die Länge der Antwort plus das, was schon da war.
     */
    fun gesamtGroesse(contentRange: String?, laenge: Long, schon: Long): Long {
        val hinten = contentRange?.substringAfterLast('/', "")?.trim()
        hinten?.toLongOrNull()?.let { if (it > 0) return it }
        return if (laenge > 0) laenge + schon else 0L
    }

    /**
     * Die Folgen einer Serie zusammen, in ihrer Reihenfolge — wie auf der
     * Seite in Windows. Die Gruppen selbst bleiben, wie sie kommen.
     */
    fun gruppen(alle: List<Heruntergeladen>): List<DownloadGruppe> =
        alle.groupBy { d -> if (d.alsFolge != null) "s:" + d.titel else "t:" + d.itemId }.map { (_, l) ->
            DownloadGruppe(l.first().titel, l.sortedWith(compareBy({ it.alsFolge?.staffel ?: 0 }, { it.alsFolge?.folge ?: 0 })),
                           l.first().alsFolge != null)
        }

    /** „850 MB", „4,2 GB" — mit dem Dezimalzeichen der Sprache. */
    fun groesse(bytes: Long): String {
        val mb = bytes / 1_000_000.0
        return if (mb < 1000) "${Math.round(mb)} MB"
        else Titelseite.komma(mb / 1000) + " GB"
    }

    /**
     * Ein Dateiname, der auf jedem Dateisystem geht: ohne Pfadtrenner und
     * Sonderzeichen, nicht zu lang. Die Endung bleibt.
     */
    fun sichererName(name: String): String {
        val sauber = name.replace(Regex("[^A-Za-z0-9._ -]"), "_").trim().trimStart('.')
        val endung = sauber.substringAfterLast('.', "").take(5)
        val stamm = sauber.substringBeforeLast('.').take(80).ifEmpty { "film" }
        return if (endung.isEmpty()) stamm else "$stamm.$endung"
    }

    /**
     * Einen fertigen Download mit dem Server abgleichen; zurück kommt der
     * Eintrag, wie er danach gilt. Ohne Netz Geschautes geht hin — ausser
     * anderswo (am Fernseher) wurde inzwischen weitergeschaut: Dann gilt der
     * Stand von dort. [kind]: ein Kinderprofil; sieht es den Titel nicht
     * mehr (404), ist der Download gesperrt. Blockiert.
     */
    fun abgleichen(client: ApiClient, d: Heruntergeladen, kind: Boolean): Heruntergeladen {
        val dort = try {
            client.item(d.itemId).item
        } catch (e: BobcineException.Server) {
            if (e.status != 404) throw e
            // Beim Server gelöscht: Der Film auf dem Gerät bleibt.
            return if (kind) d.copy(gesperrt = true) else d.copy(stelleOffen = false)
        }
        val unveraendert = kotlin.math.abs(dort.resumeSeconds - d.basis) < 1.0
        if (d.stelleOffen && d.dauer > 0 && (unveraendert || (!dort.finished && d.stelle > dort.resumeSeconds))) {
            client.saveProgress(d.itemId, d.stelle, d.dauer)
            val gesehen = d.stelle / d.dauer >= SessionController.FINISHED_AT
            if (gesehen) client.markFinished(d.itemId)
            return d.copy(stelleOffen = false, gesperrt = false, basis = if (gesehen) 0.0 else d.stelle)
        }
        return d.copy(stelleOffen = false, gesperrt = false, stelle = dort.resumeSeconds, basis = dort.resumeSeconds)
    }

    /** Die Meldung zu einem abgelehnten Download — vom Code des Servers. */
    fun meldung(e: BobcineException): String = when ((e as? BobcineException.Server)?.code) {
        "kein_download" -> Texte.t(Tx.DOWNLOAD_NICHT_FREIGEGEBEN)
        "zu_viele_downloads" -> Texte.t(Tx.DOWNLOAD_ZU_VIELE)
        else -> e.message ?: Texte.t(Tx.DOWNLOAD_FEHLER)
    }
}
