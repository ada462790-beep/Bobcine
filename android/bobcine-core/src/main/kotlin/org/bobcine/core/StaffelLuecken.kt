// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/*
 * Fehlende Staffeln und Folgen einer Serie — wie im Browser (app.js,
 * staffelLeiste/staffelFehltInfo, wuensche.js). Der Server vergleicht die
 * Staffeln bei TMDb mit der Mediathek (serie_fehlend.go):
 *
 *  - GET /items/{serie} nennt fehlendeStaffeln (gesendet und kommend, nie
 *    Specials) und je vorhandener Staffel fehlendeFolgen;
 *  - die Wunsch-Vorschläge nennen bei einer Serie, die schon da ist,
 *    vorhandene, fehlende und kommende Staffeln;
 *  - POST /wishes mit staffel wünscht eine Staffel, mit staffel und folge
 *    eine fehlende Folge;
 *  - POST /items/{serie}/fehlende-wuenschen wünscht alles, was fehlt und
 *    schon gesendet ist (serie_fehlend_wuenschen.go).
 *
 * Ältere Server schicken nichts davon: dann bleibt alles wie bisher.
 * Wünschen ist keine Verwaltung — das geht auf Handy, Tablet und TV.
 */

/** Eine Staffel, die in der Mediathek fehlt (gesendet) oder noch kommt. */
data class FehlendeStaffel(
    val staffel: Int,
    val name: String = "",
    val folgen: Int = 0,
    // „2026-05-01" oder leer.
    val datum: String = "",
    val erschienen: Boolean = true,
    // Pfad beim Server (Auth wie andere Bilder) — oder null.
    val poster: String? = null,
    val wunsch: WunschStand? = null,
) {
    /** Der Kennung-Ersatz in der Staffel-Leiste: „fehlt:2". */
    val schluessel: String get() = StaffelLuecken.FEHLT + staffel

    /** „Staffel 2" — oder der Name von TMDb, wenn er mehr sagt („Das Finale"). */
    val titel: String get() = name.takeIf { it.isNotBlank() } ?: Texte.t(Tx.STAFFEL_N, staffel)

    /** „Nicht vorhanden · 8 Folgen · seit 1.5.2026" oder „Kommt am 1.1.2099". */
    val hinweis: String
        get() {
            val d = Titelseite.datum(datum)
            if (!erschienen) return d?.let { Texte.t(Tx.KOMMT_AM, it) } ?: Texte.t(Tx.NOCH_NICHT_AUSGESTRAHLT)
            return listOfNotNull(Texte.t(Tx.REIHE_NICHT_VORHANDEN),
                folgen.takeIf { it > 0 }?.let { Texte.n(TxN.FOLGEN_ANZAHL, it) },
                d?.let { Texte.t(Tx.SEIT_JAHR, it) }).joinToString(" · ")
        }

    /** „Staffel 2 – nicht vorhanden" (oder „– kommt noch") für Bildschirmleser. */
    val beschreibung: String
        get() = Texte.t(if (erschienen) Tx.STAFFEL_NICHT_VORHANDEN else Tx.STAFFEL_KOMMT_NOCH, Texte.t(Tx.STAFFEL_N, staffel))

    /** Der Satz unter der Info. */
    val satz: String get() = Texte.t(if (erschienen) Tx.STAFFEL_NICHT_IN_MEDIATHEK else Tx.STAFFEL_NOCH_NICHT_GESENDET)

    /** Ob sich die Staffel wünschen lässt: gesendet und noch nicht gewünscht. */
    val wuenschbar: Boolean get() = erschienen && wunsch == null

    companion object {
        fun from(j: JsonValue?) = FehlendeStaffel(
            staffel = j["staffel"].int ?: 0,
            name = j["name"].text ?: "",
            folgen = j["folgen"].int ?: 0,
            datum = j["datum"].text ?: "",
            erschienen = j["erschienen"].bool ?: true,
            poster = j["poster"].text?.takeIf { it.isNotBlank() },
            wunsch = j["wunsch"]?.let { w -> oderNullJson { WunschStand.from(w) } }?.takeIf { it.id.isNotEmpty() },
        )
    }
}

/**
 * Eine Folge, die in einer vorhandenen Staffel fehlt (oder noch kommt).
 * [wunsch]: der eigene Wunsch für sie — oder ein offener für ihre ganze Staffel.
 */
data class FehlendeFolge(
    val nr: Int,
    val titel: String = "",
    val datum: String = "",
    val erschienen: Boolean = true,
    val wunsch: WunschStand? = null,
) {
    /** Ob sich die Folge wünschen lässt: gesendet und noch nicht gewünscht. */
    val wuenschbar: Boolean get() = erschienen && wunsch == null

    /** „Folge 3", wenn TMDb keinen Titel kennt. */
    val name: String get() = titel.takeIf { it.isNotBlank() } ?: Texte.t(Tx.FOLGE_N, nr)

    /** „Nicht vorhanden · 11.6.2025" oder „Kommt am 1.2.2099". */
    val hinweis: String
        get() {
            val d = Titelseite.datum(datum)
            if (!erschienen) return d?.let { Texte.t(Tx.KOMMT_AM, it) } ?: Texte.t(Tx.NOCH_NICHT_AUSGESTRAHLT)
            return listOfNotNull(Texte.t(Tx.REIHE_NICHT_VORHANDEN), d).joinToString(" · ")
        }

    companion object {
        fun from(j: JsonValue?) = FehlendeFolge(
            nr = j["nr"].int ?: 0,
            titel = j["titel"].text ?: "",
            datum = j["datum"].text ?: "",
            erschienen = j["erschienen"].bool ?: true,
            wunsch = j["wunsch"]?.let { w -> oderNullJson { WunschStand.from(w) } }?.takeIf { it.id.isNotEmpty() },
        )
    }
}

/** Was „Fehlende Folgen wünschen" angelegt hat. */
data class FehlendeGewuenscht(val staffeln: Int = 0, val folgen: Int = 0, val schonGewuenscht: Int = 0) {
    /** „1 Staffel gewünscht · 12 Folgen gewünscht" oder „Schon alles gewünscht". */
    val satz: String
        get() = listOfNotNull(
            staffeln.takeIf { it > 0 }?.let { Texte.n(TxN.STAFFELN_GEWUENSCHT, it) },
            folgen.takeIf { it > 0 }?.let { Texte.n(TxN.FOLGEN_GEWUENSCHT, it) },
        ).joinToString(" · ").ifEmpty { Texte.t(Tx.SCHON_ALLES_GEWUENSCHT) }

    companion object {
        fun from(j: JsonValue?) = FehlendeGewuenscht(
            staffeln = j["staffeln"].int ?: 0,
            folgen = j["folgen"].int ?: 0,
            schonGewuenscht = j["schonGewuenscht"].int ?: 0,
        )
    }
}

/** Die fehlenden Folgen einer vorhandenen Staffel; [anzahl] zählt nur gesendete. */
data class FehlendeFolgen(val staffel: Int, val anzahl: Int, val folgen: List<FehlendeFolge>) {
    companion object {
        fun from(j: JsonValue?) = FehlendeFolgen(
            staffel = j["staffel"].int ?: 0,
            anzahl = j["anzahl"].int ?: 0,
            folgen = j["folgen"].list.mapNotNull { oderNullJson { FehlendeFolge.from(it) } }.filter { it.nr > 0 },
        )
    }
}

/** Eine Staffel in einem Wunsch-Vorschlag. */
data class WunschStaffel(
    val nr: Int,
    val name: String = "",
    val folgen: Int = 0,
    val datum: String = "",
    // Jemand hat sie schon gewünscht (wer, steht nicht da).
    val schonGewuenscht: Boolean = false,
    // Der eigene Wunsch dazu, wenn es einen gibt.
    val wunsch: WunschStand? = null,
) {
    companion object {
        fun from(j: JsonValue?) = WunschStaffel(
            nr = j["nr"].int ?: 0,
            name = j["name"].text ?: "",
            folgen = j["folgen"].int ?: 0,
            datum = j["datum"].text ?: "",
            schonGewuenscht = j["schonGewuenscht"].bool ?: false,
            wunsch = j["wunsch"]?.let { w -> oderNullJson { WunschStand.from(w) } }?.takeIf { it.id.isNotEmpty() },
        )
    }
}

/** Bei einer Serie, die schon da ist: welche Staffeln vorhanden sind, welche fehlen, welche noch kommen. */
data class WunschStaffeln(
    val vorhanden: List<Int> = emptyList(),
    val fehlend: List<WunschStaffel> = emptyList(),
    val kommend: List<WunschStaffel> = emptyList(),
) {
    /** „Staffel 1 da · Staffel 2 fehlt · Staffel 3 ab 1.3.2027" — wie im Browser. */
    val stand: String get() = StaffelLuecken.stand(this)

    /** Die fehlenden Staffeln, die dieses Profil noch nicht gewünscht hat. */
    val offen: List<WunschStaffel> get() = fehlend.filter { it.wunsch == null }

    companion object {
        fun from(j: JsonValue?) = WunschStaffeln(
            vorhanden = j["vorhanden"].list.mapNotNull { it.int },
            fehlend = j["fehlend"].list.mapNotNull { oderNullJson { WunschStaffel.from(it) } }.filter { it.nr > 0 },
            kommend = j["kommend"].list.mapNotNull { oderNullJson { WunschStaffel.from(it) } }.filter { it.nr > 0 },
        )
    }
}

/** Ein Knopf der Staffel-Leiste: eine vorhandene Staffel, eine fehlende — oder eine leere, die TMDb als fehlend nennt. */
data class StaffelEintrag(val id: String, val nr: Int, val staffel: Item?, val fehlt: FehlendeStaffel?) {
    /** „Staffel 2", „Specials" — in der kompakten Leiste nur die Zahl. */
    fun knopf(kompakt: Boolean): String = staffel?.let { AmStueck.staffelKnopf(it, kompakt) }
        ?: if (kompakt) nr.toString() else Texte.t(Tx.STAFFEL_N, nr)

    /** Für Bildschirmleser: „Staffel 2" oder „Staffel 2 – nicht vorhanden". */
    val beschreibung: String get() = fehlt?.beschreibung ?: staffel?.let { AmStueck.staffelName(it) } ?: Texte.t(Tx.STAFFEL_N, nr)
}

/** Eine Zeile der Folgenliste: eine vorhandene Folge oder eine fehlende an ihrem Platz. */
sealed interface FolgenZeile {
    val schluessel: String
    data class Da(val folge: Item) : FolgenZeile { override val schluessel get() = "folge:" + folge.id }
    data class Fehlt(val folge: FehlendeFolge) : FolgenZeile { override val schluessel get() = "fehlt:" + folge.nr }
}

object StaffelLuecken {
    /** Vorsatz der Kennung einer fehlenden Staffel in der Leiste. */
    const val FEHLT = "fehlt:"

    /**
     * Die Staffel-Leiste: vorhandene Staffeln (geordnet, Specials zuletzt)
     * und fehlende nach ihrer Nummer dazwischen — wie im Browser.
     */
    fun eintraege(staffeln: List<Item>, fehlend: List<FehlendeStaffel>): List<StaffelEintrag> {
        val geordnet = AmStueck.staffelnOrdnen(staffeln)
        val regulaer = geordnet.filterNot { AmStueck.istSpecials(it) }.map { s ->
            StaffelEintrag(s.id, s.seasonNo ?: 0, s, fehlend.firstOrNull { it.staffel == s.seasonNo })
        }
        val neu = fehlend.filter { f -> regulaer.none { it.nr == f.staffel } }
            .map { StaffelEintrag(it.schluessel, it.staffel, null, it) }
        val specials = geordnet.filter { AmStueck.istSpecials(it) }.map { StaffelEintrag(it.id, 0, it, null) }
        return (regulaer + neu).sortedBy { it.nr } + specials
    }

    /** Ob die Leiste nur noch Zahlen zeigt (ab sieben regulären Staffeln). */
    fun kompakt(eintraege: List<StaffelEintrag>): Boolean = eintraege.count { it.nr > 0 } >= AmStueck.STAFFEL_KOMPAKT_AB

    /** Die fehlende Staffel zu einer gewählten Kennung („fehlt:2" oder eine leere, als fehlend genannte Staffel). */
    fun fehltZu(d: ItemDetail, id: String?): FehlendeStaffel? {
        if (id == null) return null
        if (id.startsWith(FEHLT)) return d.fehlendeStaffeln.firstOrNull { it.schluessel == id }
        val s = d.seasons.firstOrNull { it.id == id } ?: return null
        return d.fehlendeStaffeln.firstOrNull { (s.seasonNo ?: 0) > 0 && it.staffel == s.seasonNo }
    }

    /** Ob die Kennung eine fehlende Staffel ohne Eintrag beim Server meint. */
    fun istFehlend(id: String?): Boolean = id?.startsWith(FEHLT) == true

    /**
     * Die Folgenliste einer Staffel mit den fehlenden Folgen an ihrem Platz
     * (nach Nummer zwischen den vorhandenen; Folgen ohne Nummer bleiben am Ende).
     */
    fun folgenMitLuecken(folgen: List<Item>, staffelNr: Int?, fehlend: List<FehlendeFolgen>): List<FolgenZeile> {
        val zeilen = folgen.map<Item, FolgenZeile> { FolgenZeile.Da(it) }.toMutableList()
        if (folgen.isEmpty() || staffelNr == null || staffelNr <= 0) return zeilen
        val nr = { z: FolgenZeile -> when (z) { is FolgenZeile.Da -> z.folge.episodeNo?.takeIf { it > 0 } ?: Int.MAX_VALUE; is FolgenZeile.Fehlt -> z.folge.nr } }
        for (f in fehlend.firstOrNull { it.staffel == staffelNr }?.folgen.orEmpty()) {
            val i = zeilen.indexOfFirst { nr(it) > f.nr }
            if (i < 0) zeilen.add(FolgenZeile.Fehlt(f)) else zeilen.add(i, FolgenZeile.Fehlt(f))
        }
        return zeilen
    }

    /** „S03E06" — so heisst eine gewünschte Folge in Listen, wie im Browser. */
    fun folgenName(staffel: Int, folge: Int): String =
        "S" + staffel.toString().padStart(2, '0') + "E" + folge.toString().padStart(2, '0')

    /**
     * Wie viel „Fehlende Folgen wünschen" anlegen würde: gesendete Staffeln,
     * die ganz fehlen, und gesendete Folgen in vorhandenen Staffeln — je
     * ohne Wunsch. 0: der Knopf bleibt weg.
     */
    fun offenZuWuenschen(d: ItemDetail): Int =
        if (d.tmdbId.isNullOrBlank()) 0
        else d.fehlendeStaffeln.count { it.wuenschbar } + d.fehlendeFolgen.sumOf { s -> s.folgen.count { it.wuenschbar } }

    /** Staffeln kurz: [1, 2, 3] → „1–3", [1, 3] → „1, 3" — wie im Browser. */
    fun liste(nummern: List<Int>): String {
        val n = nummern.sorted()
        val teile = mutableListOf<String>()
        var i = 0
        while (i < n.size) {
            var j = i
            while (j + 1 < n.size && n[j + 1] == n[j] + 1) j++
            teile += when {
                j > i + 1 -> "${n[i]}–${n[j]}"
                j == i + 1 -> "${n[i]}, ${n[j]}"
                else -> n[i].toString()
            }
            i = j + 1
        }
        return teile.joinToString(", ")
    }

    fun stand(st: WunschStaffeln): String {
        val teile = mutableListOf<String>()
        val da = st.vorhanden
        val fehlt = st.fehlend.map { it.nr }
        if (da.size == 1) teile += Texte.t(Tx.STAFFEL_DA, da[0])
        else if (da.isNotEmpty()) teile += Texte.t(Tx.STAFFELN_DA, liste(da))
        if (fehlt.size == 1) teile += Texte.t(Tx.STAFFEL_FEHLT, fehlt[0])
        else if (fehlt.isNotEmpty()) teile += Texte.t(Tx.STAFFELN_FEHLEN, liste(fehlt))
        st.kommend.firstOrNull()?.let { k ->
            teile += Titelseite.datum(k.datum)?.let { Texte.t(Tx.STAFFEL_AB, k.nr, it) } ?: Texte.t(Tx.STAFFEL_ANGEKUENDIGT, k.nr)
        }
        return teile.joinToString(" · ")
    }
}
