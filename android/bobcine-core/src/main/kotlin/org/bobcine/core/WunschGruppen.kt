// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * Wünsche, nach Titeln gebündelt.
 *
 * Auf einem echten Server liegen schnell dreihundert Wünsche für hundert
 * Titel — eine Serie allein mit dreissig Folgen. Als lose Zeilen findet
 * darin niemand mehr etwas. Derselbe Titel heisst überall gleich (Browser,
 * iPhone, Android): Art und TMDb-Kennung, sonst Name und Jahr.
 */
data class WunschGruppe(
    val schluessel: String,
    val titel: String,
    val jahr: Int?,
    val art: String?,
    /** Pfad bei Bobcine, siehe [ApiClient.bildUrl]. */
    val poster: String?,
    val originaltitel: String?,
    /** Der Titel, der den Wunsch erfüllt hat — dann führt „Ansehen" dorthin. */
    val itemId: String?,
    /** Die einzelnen Wünsche, nach Staffel und Folge. */
    val wuensche: List<Wish>,
) {
    val istSerie: Boolean get() = art == "series" || wuensche.any { it.staffel > 0 }

    /** „S1: 4–24 · S2" — leer, wenn der ganze Titel gewünscht ist. */
    val umfang: String get() = WunschGruppen.umfang(wuensche)

    /** Wie viele einzelne Folgen gewünscht sind. */
    val folgen: Int get() = wuensche.filter { it.folge > 0 }.distinctBy { it.staffel to it.folge }.size

    /**
     * Unter dem Titel: „S1: 4–24 · 21 Folgen", sonst „2021 · Film" — das Jahr
     * steht wie auf dem iPhone hier und nicht im Titel. [artName]: „Film"
     * oder „Serie" in der Sprache der App, leer, wenn die Art nicht feststeht.
     */
    fun zeile(artName: String): String = when {
        umfang.isEmpty() -> listOf(jahr?.toString().orEmpty(), artName)
        folgen > 1 -> listOf(umfang, Texte.n(TxN.FOLGEN_ANZAHL, folgen))
        else -> listOf(umfang)
    }.filter { it.isNotEmpty() }.joinToString(" · ")

    /** Der Stand, wenn er für alle gleich ist — sonst null. */
    val stand: String? get() = wuensche.map { it.state }.distinct().singleOrNull()

    /** „offen" oder, gemischt, „3 offen · 1 in Arbeit". */
    val standText: String
        get() {
            stand?.let { return wuensche.first().stateLabel }
            return WunschGruppen.STAENDE.mapNotNull { s ->
                wuensche.filter { it.state == s }.takeIf { it.isNotEmpty() }?.let { "${it.size} ${it.first().stateLabel}" }
            }.joinToString(" · ")
        }

    /** Noch nicht erledigt oder abgelehnt. */
    val offen: Boolean get() = wuensche.any { it.state == "open" || it.state == "working" }

    /** Wer sich das wünscht — jeder Name einmal. */
    val namen: List<String> get() = wuensche.map { it.by }.filter { it.isNotBlank() }.distinct()

    /** Die eigenen, die sich noch löschen oder verlassen lassen. */
    val loeschbar: List<Wish> get() = wuensche.filter { it.wegArt != null }
}

object WunschGruppen {
    /** Die Reihenfolge, in der gemischte Stände genannt werden. */
    val STAENDE = listOf("open", "working", "done", "declined")

    /** „Stick – Staffel 2", „Stick – S02E05": der Zusatz gehört nicht in die Überschrift. */
    private val ZUSATZ = Regex("""\s+[–-]\s+(?:S\d+\s?[EF]\d+|(?:Staffel|Season|Series)\s+\d+)$""", RegexOption.IGNORE_CASE)

    fun titelVon(w: Wish): String =
        if (w.staffel > 0) w.title.replace(ZUSATZ, "").trim().ifEmpty { w.title } else w.title.trim()

    /** Derselbe Titel: Art und TMDb-Kennung, sonst kleingeschriebener Name und Jahr. */
    fun schluessel(w: Wish): String =
        if (!w.art.isNullOrBlank() && !w.tmdbId.isNullOrBlank()) "${w.art}:${w.tmdbId}"
        else "t:${titelVon(w).lowercase()}:${w.year ?: 0}"

    /**
     * Bündeln. Die Reihenfolge bleibt die des Servers (das Neueste zuerst),
     * nur steht, was noch offen ist, vor dem Erledigten.
     */
    fun buendeln(wuensche: List<Wish>): List<WunschGruppe> =
        wuensche.groupBy { schluessel(it) }.map { (k, l) ->
            WunschGruppe(
                schluessel = k,
                titel = titelVon(l.first()),
                jahr = l.firstNotNullOfOrNull { w -> w.year?.takeIf { it > 0 } },
                art = l.firstNotNullOfOrNull { it.art },
                poster = l.firstNotNullOfOrNull { it.poster },
                originaltitel = l.firstNotNullOfOrNull { it.originaltitel },
                itemId = l.firstNotNullOfOrNull { it.itemId },
                wuensche = l.sortedWith(compareBy({ it.staffel }, { it.folge })),
            )
        }.sortedBy { if (it.offen) 0 else 1 }

    /** Meine (auch die, denen ich mich angeschlossen habe) und die der anderen. */
    fun teilen(wuensche: List<Wish>): Pair<List<WunschGruppe>, List<WunschGruppe>> {
        val (meine, andere) = wuensche.partition { it.mine || it.dabei }
        return buendeln(meine) to buendeln(andere)
    }

    /** Wie viele eigene Titel noch offen oder in Arbeit sind — die Zahl unter „Ich". */
    fun eigeneOffene(wuensche: List<Wish>): Int = teilen(wuensche).first.count { it.offen }

    /**
     * Staffeln und Folgen, zusammengefasst: „S1: 4–24 · S2 · S3: 1, 5–6".
     * Eine ganze Staffel steht ohne Folgen; ist der ganze Titel gewünscht,
     * bleibt es leer.
     */
    fun umfang(wuensche: List<Wish>): String =
        wuensche.filter { it.staffel > 0 }.groupBy { it.staffel }.toSortedMap().map { (staffel, l) ->
            val folgen = l.map { it.folge }.filter { it > 0 }
            if (l.any { it.folge <= 0 }) "S$staffel" else "S$staffel: ${bereiche(folgen)}"
        }.joinToString(" · ")

    /** 4, 5, 6, 9 → „4–6, 9" */
    fun bereiche(nummern: List<Int>): String {
        val n = nummern.distinct().sorted()
        val teile = mutableListOf<String>()
        var i = 0
        while (i < n.size) {
            var j = i
            while (j + 1 < n.size && n[j + 1] == n[j] + 1) j++
            teile += if (j == i) "${n[i]}" else "${n[i]}–${n[j]}"
            i = j + 1
        }
        return teile.joinToString(", ")
    }
}
