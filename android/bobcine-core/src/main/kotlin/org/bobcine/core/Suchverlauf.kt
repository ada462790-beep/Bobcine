// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package org.bobcine.core

/**
 * Was auf diesem Gerät zuletzt gesucht wurde — die letzten zehn Suchen
 * eines Profils, die neueste zuerst.
 *
 * Bleibt auf dem Gerät: Der Verlauf geht nie an den Server und steht in
 * keinem Protokoll. Hier nur die Regeln; abgelegt wird er in der
 * [Serverliste], je Server und Profil, und mit dem Abmelden, dem Entfernen
 * des Servers oder dem Löschen des Kontos ist er weg.
 */
object Suchverlauf {
    const val HOECHSTENS = 10

    /** Eine Suche ist höchstens so lang — längeres gehört nicht in eine Zeile. */
    private const val LAENGE = 100

    /** Eine Eingabe, wie sie im Verlauf steht: ohne doppelte Leerzeichen. */
    fun saubern(suche: String): String = suche.trim().replace(Regex("\\s+"), " ").take(LAENGE)

    /**
     * [suche] nach vorn. Stand sie schon da (Gross und klein zählt nicht),
     * rückt sie nach vorn, statt zweimal dazustehen. Leeres ändert nichts.
     */
    fun dazu(verlauf: List<String>, suche: String): List<String> {
        val neu = saubern(suche)
        if (neu.isEmpty()) return verlauf
        return (listOf(neu) + verlauf.filterNot { it.equals(neu, ignoreCase = true) }).take(HOECHSTENS)
    }

    fun ohne(verlauf: List<String>, suche: String): List<String> =
        verlauf.filterNot { it.equals(suche, ignoreCase = true) }

    /** Die Verläufe aller Profile eines Servers als Text (JSON: Konto → Suchen). */
    fun alsText(verlaeufe: Map<String, List<String>>): String =
        JsonWriter.obj(*verlaeufe.filterValues { it.isNotEmpty() }.map { it.key to it.value }.toTypedArray())

    /** Unlesbares heisst: kein Verlauf. */
    fun ausText(text: String?): Map<String, List<String>> = try {
        (Json.parse(text ?: "{}") as? JsonValue.Obj)?.fields
            ?.mapValues { (_, v) -> v.strings().map { saubern(it) }.filter { it.isNotEmpty() }.take(HOECHSTENS) }
            ?.filterValues { it.isNotEmpty() } ?: emptyMap()
    } catch (e: JsonException) {
        emptyMap()
    }
}

/** „Empfohlen" auf der leeren Suchseite — aus den Reihen der Startseite, ohne eigene Abfrage. */
object Suchempfehlung {
    /** In dieser Reihenfolge: für dich, sonst gut bewertet, sonst neu. */
    val QUELLEN = listOf("fuerdich", "top", "new")
    const val ANZAHL = 12

    fun aus(rows: List<HomeRow>, anzahl: Int = ANZAHL): List<Item> =
        QUELLEN.flatMap { key -> rows.firstOrNull { it.key == key }?.items.orEmpty() }
            .distinctBy { it.id }.take(anzahl)
}
